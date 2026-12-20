package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

const (
	defaultFlushInterval = 500 * time.Millisecond
	persistTimeout       = 5 * time.Second
	maxConcurrentTools   = 8
)

type Run struct {
	manager       *RunManager
	convID        domain.ConversationID
	assistantMsg  domain.Message
	prefixBranch  []domain.Message
	trigger       Trigger
	model         domain.ModelRef
	options       RunOptions
	reqSkills     []domain.SkillName
	approvals     []ApprovalReply
	maxSteps      int
	flushInterval time.Duration
	adapter       provider.Adapter
	toolbox       *runToolbox
	policies      map[string]domain.ApprovalMode
	assembler     *stream.Assembler
	usage         domain.Usage
	knownToReason bool

	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	runWGOnce sync.Once

	stateMu sync.RWMutex
	state   domain.RunState
	runErr  error

	subMu  sync.Mutex
	chunks []stream.Chunk
	closed bool
	notify chan struct{}

	// emitMu orders everything that reads or changes the assembled message:
	// the run itself, and thought summaries that arrive from other goroutines.
	emitMu    sync.Mutex
	sealed    bool
	lastFlush time.Time
	// The reply works from startedAt until endedAt, on top of the time its earlier runs worked.
	startedAt time.Time
	endedAt   time.Time

	thoughts *thoughtWatcher
}

func (r *Run) ConversationID() domain.ConversationID {
	return r.convID
}

func (r *Run) MessageID() domain.MessageID {
	return r.assistantMsg.ID
}

func (r *Run) State() domain.RunState {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	return r.state
}

func (r *Run) Done() <-chan struct{} {
	return r.done
}

func (r *Run) Err() error {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	return r.runErr
}

func (r *Run) Attach(from int) (<-chan stream.Chunk, func()) {
	if from < 0 {
		from = 0
	}
	out := make(chan stream.Chunk, 32)
	stopCh := make(chan struct{})
	var stopOnce sync.Once
	cancel := func() {
		stopOnce.Do(func() {
			close(stopCh)
		})
	}

	go func() {
		defer close(out)
		idx := from
		for {
			r.subMu.Lock()
			for idx >= len(r.chunks) && !r.closed {
				waitCh := r.notify
				r.subMu.Unlock()
				select {
				case <-waitCh:
				case <-stopCh:
					return
				}
				r.subMu.Lock()
			}
			if idx >= len(r.chunks) && r.closed {
				r.subMu.Unlock()
				return
			}
			batch := slices.Clone(r.chunks[idx:])
			r.subMu.Unlock()

			for _, chunk := range batch {
				select {
				case out <- chunk:
					idx++
				case <-stopCh:
					return
				}
			}
		}
	}()

	return out, cancel
}

func (r *Run) stop() {
	r.cancel()
}

func (r *Run) setState(next domain.RunState) {
	r.stateMu.Lock()
	changed := r.state != next
	r.state = next
	r.stateMu.Unlock()
	if changed && r.manager.onRunState != nil {
		r.manager.onRunState(r.convID, next)
	}
}

func (r *Run) setErr(err error) {
	r.stateMu.Lock()
	r.runErr = err
	r.stateMu.Unlock()
}

func (r *Run) emit(c stream.Chunk) error {
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	return r.emitLocked(c)
}

// parts is the message as assembled so far.
func (r *Run) parts() []domain.Part {
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	return r.assembler.Parts()
}

func (r *Run) emitLocked(c stream.Chunk) error {
	if r.sealed {
		return nil
	}
	if err := r.assembler.Apply(c); err != nil {
		return err
	}
	r.subMu.Lock()
	r.chunks = append(r.chunks, c)
	close(r.notify)
	r.notify = make(chan struct{})
	r.subMu.Unlock()

	if isToolStateChangeChunk(c) {
		r.flushLocked(domain.StatusStreaming, "")
	} else if isStreamingContentChunk(c) && time.Since(r.lastFlush) >= r.flushInterval {
		r.flushLocked(domain.StatusStreaming, "")
	}
	if r.thoughts != nil {
		for _, extra := range r.thoughts.observe(c) {
			_ = r.emitLocked(extra)
		}
	}
	return nil
}

func (r *Run) closeSubscribers() {
	r.subMu.Lock()
	if !r.closed {
		r.closed = true
		close(r.notify)
	}
	r.subMu.Unlock()
}

func (r *Run) flush(status domain.MessageStatus, errorText string) {
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	r.flushLocked(status, errorText)
}

func (r *Run) flushLocked(status domain.MessageStatus, errorText string) {
	msg := r.assistantMsg
	msg.Parts = r.assembler.Parts()
	msg.Status = status
	msg.ErrorText = errorText
	if !r.startedAt.IsZero() {
		end := r.endedAt
		if end.IsZero() {
			end = time.Now()
		}
		msg.DurationMs += end.Sub(r.startedAt).Milliseconds()
	}
	if r.usage.InputTokens > 0 || r.usage.OutputTokens > 0 {
		u := r.usage
		msg.Usage = &u
	}

	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	_ = r.manager.store.UpdateMessage(ctx, msg)
	r.lastFlush = time.Now()
}

func (r *Run) markRunDone() {
	r.runWGOnce.Do(func() {
		r.manager.runWG.Done()
	})
}

func (r *Run) finalize(status domain.MessageStatus, runState domain.RunState, errorText string, err error) {
	if err != nil {
		r.setErr(err)
	}
	// The reply stops working now; waiting for summaries is not its time.
	r.emitMu.Lock()
	r.endedAt = time.Now()
	r.emitMu.Unlock()
	// Let summaries of the last thoughts land, then take no more chunks.
	if r.thoughts != nil {
		r.thoughts.wait(thoughtSettleTimeout)
	}
	r.emitMu.Lock()
	r.sealed = true
	r.flushLocked(status, errorText)
	parts := r.assembler.Parts()
	r.emitMu.Unlock()

	if !r.knownToReason {
		r.manager.learnReasoning(r.model, parts)
	}

	if status == domain.StatusComplete {
		userText := extractFirstUserText(r.prefixBranch)
		assistantText := joinTextParts(parts)
		r.manager.maybeGenerateTitle(r.convID, r.model, userText, assistantText)
	}

	r.stateMu.Lock()
	r.state = runState
	r.stateMu.Unlock()

	r.manager.removeRun(r.convID, r)
	r.markRunDone()

	if r.manager.onRunState != nil {
		r.manager.onRunState(r.convID, runState)
	}
	r.closeSubscribers()
}

func (r *Run) execute() {
	defer r.markRunDone()
	defer close(r.done)
	defer r.cancel()

	r.lastFlush = time.Now()
	_ = r.emit(stream.StartChunk{MessageID: string(r.assistantMsg.ID)})

	if r.trigger == TriggerSubmit && len(r.reqSkills) > 0 {
		if r.ctx.Err() != nil {
			r.abort()
			return
		}
		r.synthesizeSkillLoads()
		if r.ctx.Err() != nil {
			r.abort()
			return
		}
	}

	if r.trigger == TriggerContinue {
		if !r.applyApprovalContinuation() {
			return
		}
	}

	startStep := countSteps(r.parts())
	if startStep >= r.maxSteps {
		r.emitMaxStepsNote()
		_ = r.emit(stream.FinishChunk{FinishReason: string(provider.FinishStop)})
		r.finalize(domain.StatusComplete, domain.RunComplete, "", nil)
		return
	}

	for step := startStep; step < r.maxSteps; step++ {
		if r.ctx.Err() != nil {
			r.abort()
			return
		}

		r.setState(domain.RunStreaming)
		stepReq := r.buildStepRequest()
		_ = r.emit(stream.StartStepChunk{})

		stepRes, err := r.adapter.Step(r.ctx, stepReq, func(c stream.Chunk) error {
			if r.ctx.Err() != nil {
				return r.ctx.Err()
			}
			return r.emit(c)
		})

		r.usage.InputTokens += stepRes.Usage.InputTokens
		r.usage.OutputTokens += stepRes.Usage.OutputTokens

		if r.ctx.Err() != nil {
			r.abort()
			return
		}
		if err != nil {
			_ = r.emit(stream.ErrorChunk{ErrorText: err.Error()})
			r.finalize(domain.StatusError, domain.RunError, err.Error(), err)
			return
		}

		_ = r.emit(stream.FinishStepChunk{})
		r.flush(domain.StatusStreaming, "")

		pending := pendingToolCalls(r.parts())
		if len(pending) == 0 {
			_ = r.emit(stream.FinishChunk{FinishReason: finishReasonOrStop(stepRes.Finish)})
			r.finalize(domain.StatusComplete, domain.RunComplete, "", nil)
			return
		}

		if step == r.maxSteps-1 {
			for _, call := range pending {
				_ = r.emit(stream.ToolOutputErrorChunk{
					ToolCallID: call.ToolCallID,
					ErrorText:  fmt.Sprintf("Skipped: reached maximum limit of %d tool steps.", r.maxSteps),
				})
			}
			r.emitMaxStepsNote()
			_ = r.emit(stream.FinishChunk{FinishReason: string(provider.FinishStop)})
			r.finalize(domain.StatusComplete, domain.RunComplete, "", nil)
			return
		}

		needApproval := r.findToolsNeedingApproval(pending)
		if len(needApproval) > 0 {
			for _, call := range needApproval {
				_ = r.emit(stream.ToolApprovalRequestChunk{
					ApprovalID: uuid.NewString(),
					ToolCallID: call.ToolCallID,
				})
			}
			// The calls that need no leave run now. The client continues once
			// every call of the step has an answer or a decision, so one left
			// waiting beside an approval would hold the reply forever.
			if free := withoutCalls(pending, needApproval); len(free) > 0 {
				r.setState(domain.RunRunningTools)
				r.executeTools(free)
				if r.ctx.Err() != nil {
					r.abort()
					return
				}
			}
			_ = r.emit(stream.FinishChunk{FinishReason: string(provider.FinishToolCalls)})
			r.finalize(domain.StatusAwaitingApproval, domain.RunAwaitingApproval, "", nil)
			return
		}

		r.setState(domain.RunRunningTools)
		r.executeTools(pending)
		if r.ctx.Err() != nil {
			r.abort()
			return
		}
		r.flush(domain.StatusStreaming, "")
	}
}

func (r *Run) abort() {
	_ = r.emit(stream.AbortChunk{Reason: "aborted"})
	r.finalize(domain.StatusAborted, domain.RunAborted, "", r.ctx.Err())
}

func (r *Run) synthesizeSkillLoads() {
	if r.toolbox.loadSkill == nil || r.toolbox.skillsSnap == nil {
		return
	}
	seen := make(map[domain.SkillName]struct{}, len(r.reqSkills))
	changed := false
	for _, name := range r.reqSkills {
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}

		sk, ok := r.toolbox.skillsSnap.Get(name)
		if !ok || !sk.Enabled {
			continue
		}

		inputJSON, err := json.Marshal(struct {
			Name domain.SkillName `json:"name"`
		}{Name: sk.Name})
		if err != nil {
			continue
		}

		callID := "skill-" + uuid.NewString()
		_ = r.emit(stream.ToolInputAvailableChunk{
			ToolCallID: callID,
			ToolName:   tools.NameLoadSkill,
			Input:      inputJSON,
		})

		out, err := r.toolbox.loadSkill.Call(r.ctx, inputJSON, nil)
		if err != nil {
			_ = r.emit(stream.ToolOutputErrorChunk{
				ToolCallID: callID,
				ErrorText:  err.Error(),
			})
		} else {
			out, _ = tools.TruncateOutput(out, tools.MaxOutputBytes)
			_ = r.emit(stream.ToolOutputAvailableChunk{
				ToolCallID: callID,
				Output:     out,
			})
		}
		changed = true
	}
	if changed {
		r.flush(domain.StatusStreaming, "")
	}
}

func (r *Run) applyApprovalContinuation() bool {
	replyByID := make(map[string]ApprovalReply, len(r.approvals))
	for _, rep := range r.approvals {
		replyByID[rep.ApprovalID] = rep
	}

	parts := r.parts()
	for _, p := range parts {
		tp, ok := p.(domain.ToolPart)
		if !ok || tp.State != domain.ToolApprovalRequested || tp.Approval == nil {
			continue
		}
		rep, ok := replyByID[tp.Approval.ID]
		if !ok {
			continue
		}
		_ = r.emit(stream.ToolApprovalResponseChunk{
			ApprovalID: rep.ApprovalID,
			Approved:   rep.Approved,
			Reason:     rep.Reason,
		})
		if rep.Approved && rep.AllowSession {
			if !tools.NeedsApproval(tp.ToolName, tp.Input, nil, map[string]bool{tp.ToolName: true}) {
				r.manager.allowToolForSession(r.convID, tp.ToolName)
			}
		}
		if !rep.Approved {
			_ = r.emit(stream.ToolOutputDeniedChunk{
				ToolCallID: tp.ToolCallID,
			})
		}
	}
	r.flush(domain.StatusStreaming, "")

	toExecute := readyToolCallsAfterApproval(r.parts())
	if len(toExecute) > 0 {
		r.setState(domain.RunRunningTools)
		r.executeTools(toExecute)
		if r.ctx.Err() != nil {
			r.abort()
			return false
		}
		r.flush(domain.StatusStreaming, "")
	}
	return true
}

func (r *Run) buildStepRequest() provider.StepRequest {
	parts := r.parts()
	history := make([]domain.Message, 0, len(r.prefixBranch)+1)
	history = append(history, r.prefixBranch...)
	if len(parts) > 0 {
		cur := r.assistantMsg
		cur.Parts = parts
		history = append(history, cur)
	}

	return provider.StepRequest{
		Model:       r.model.Model,
		System:      r.toolbox.systemPrompt,
		History:     history,
		Tools:       r.toolbox.specs,
		NativeTools: r.toolbox.nativeTools,
		Options: provider.ModelOptions{
			ReasoningEffort: r.options.ReasoningEffort,
			Temperature:     r.options.Temperature,
			MaxTokens:       r.options.MaxTokens,
		},
		LoadAttachment: r.manager.loadAttachment,
	}
}

func (r *Run) findToolsNeedingApproval(calls []domain.ToolPart) []domain.ToolPart {
	sessionAllowed := r.manager.snapshotSessionAllowed(r.convID)
	var need []domain.ToolPart
	for _, call := range calls {
		if tools.NeedsApproval(call.ToolName, call.Input, r.policies, sessionAllowed) {
			need = append(need, call)
		}
	}
	return need
}

type toolExecResult struct {
	output     json.RawMessage
	err        error
	sideChunks []stream.Chunk
}

func (r *Run) executeTools(calls []domain.ToolPart) {
	results := make([]toolExecResult, len(calls))
	sem := make(chan struct{}, maxConcurrentTools)
	var wg sync.WaitGroup

	for i, call := range calls {
		wg.Add(1)
		go func(idx int, tp domain.ToolPart) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-r.ctx.Done():
				results[idx] = toolExecResult{err: r.ctx.Err()}
				return
			}
			defer func() { <-sem }()

			if err := r.ctx.Err(); err != nil {
				results[idx] = toolExecResult{err: err}
				return
			}

			t, ok := r.toolbox.registry.Get(tp.ToolName)
			if !ok {
				results[idx] = toolExecResult{
					err: fmt.Errorf("%w: %s", tools.ErrToolNotFound, tp.ToolName),
				}
				return
			}

			var side []stream.Chunk
			out, err := t.Call(r.ctx, tp.Input, func(c stream.Chunk) error {
				side = append(side, c)
				return nil
			})
			results[idx] = toolExecResult{
				output:     out,
				err:        err,
				sideChunks: side,
			}
		}(i, call)
	}

	wg.Wait()

	if r.ctx.Err() != nil {
		return
	}

	for i, call := range calls {
		res := results[i]
		for _, sc := range res.sideChunks {
			_ = r.emit(sc)
		}
		if res.err != nil {
			_ = r.emit(stream.ToolOutputErrorChunk{
				ToolCallID: call.ToolCallID,
				ErrorText:  res.err.Error(),
			})
			continue
		}
		out := bytes.TrimSpace(res.output)
		if len(out) == 0 {
			out = json.RawMessage(`{}`)
		} else if !json.Valid(out) {
			encoded, err := json.Marshal(string(out))
			if err != nil {
				out = json.RawMessage(`{}`)
			} else {
				out = encoded
			}
		}
		out, _ = tools.TruncateOutput(out, tools.MaxOutputBytes)
		_ = r.emit(stream.ToolOutputAvailableChunk{
			ToolCallID: call.ToolCallID,
			Output:     out,
		})
	}
}

func (r *Run) emitMaxStepsNote() {
	id := "max-steps-" + uuid.NewString()
	note := fmt.Sprintf("Stopped after reaching the maximum limit of %d tool steps.", r.maxSteps)
	_ = r.emit(stream.TextStartChunk{ID: id})
	_ = r.emit(stream.TextDeltaChunk{ID: id, Delta: note})
	_ = r.emit(stream.TextEndChunk{ID: id})
}

func pendingToolCalls(parts []domain.Part) []domain.ToolPart {
	var calls []domain.ToolPart
	for _, p := range parts {
		tp, ok := p.(domain.ToolPart)
		if !ok || tp.ProviderExecuted {
			continue
		}
		if tp.State == domain.ToolInputAvailable {
			calls = append(calls, tp)
		}
	}
	return calls
}

// withoutCalls is calls less those in drop.
func withoutCalls(calls, drop []domain.ToolPart) []domain.ToolPart {
	var out []domain.ToolPart
	for _, c := range calls {
		if !slices.ContainsFunc(drop, func(d domain.ToolPart) bool { return d.ToolCallID == c.ToolCallID }) {
			out = append(out, c)
		}
	}
	return out
}

func readyToolCallsAfterApproval(parts []domain.Part) []domain.ToolPart {
	var calls []domain.ToolPart
	for _, p := range parts {
		tp, ok := p.(domain.ToolPart)
		if !ok || tp.ProviderExecuted {
			continue
		}
		if tp.State == domain.ToolInputAvailable {
			calls = append(calls, tp)
			continue
		}
		if tp.State == domain.ToolApprovalResponded &&
			tp.Approval != nil && tp.Approval.Approved != nil && *tp.Approval.Approved {
			calls = append(calls, tp)
		}
	}
	return calls
}

func countSteps(parts []domain.Part) int {
	n := 0
	for _, p := range parts {
		if _, ok := p.(domain.StepStartPart); ok {
			n++
		}
	}
	return n
}

func finishReasonOrStop(reason provider.FinishReason) string {
	if reason == "" {
		return string(provider.FinishStop)
	}
	return string(reason)
}

func isToolStateChangeChunk(c stream.Chunk) bool {
	switch c.(type) {
	case stream.ToolInputAvailableChunk,
		stream.ToolInputErrorChunk,
		stream.ToolApprovalResponseChunk,
		stream.ToolOutputAvailableChunk,
		stream.ToolOutputErrorChunk,
		stream.ToolOutputDeniedChunk:
		return true
	default:
		return false
	}
}

func isStreamingContentChunk(c stream.Chunk) bool {
	switch c.(type) {
	case stream.TextStartChunk,
		stream.TextDeltaChunk,
		stream.TextEndChunk,
		stream.ReasoningStartChunk,
		stream.ReasoningDeltaChunk,
		stream.ReasoningEndChunk,
		stream.ToolInputStartChunk,
		stream.ToolInputDeltaChunk,
		stream.SourceURLChunk,
		stream.FileChunk,
		stream.DataArtifactChunk,
		stream.DataThoughtChunk:
		return true
	default:
		return false
	}
}
