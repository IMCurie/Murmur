package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/attach"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/mcp"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/IMCurie/ai-chatbot/internal/store"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
	"github.com/IMCurie/ai-chatbot/internal/tools/artifact"
	"github.com/IMCurie/ai-chatbot/internal/tools/command"
	"github.com/IMCurie/ai-chatbot/internal/tools/skill"
	"github.com/IMCurie/ai-chatbot/internal/tools/webfetch"
	"github.com/IMCurie/ai-chatbot/internal/tools/websearch"
)

// mathGuide tells every model how the app shows math. Left to themselves,
// models write \( \) or bare LaTeX such as ord_{s=1} in plain text, which
// nothing can tell from prose.
const mathGuide = "Write mathematics in LaTeX between dollar signs: $E(\\mathbb{Q})$ inline, and $$...$$ on lines of their own for display. " +
	"Keep every LaTeX command, subscript and superscript inside them, and do not use \\( \\) or \\[ \\]."

type runToolbox struct {
	registry     *tools.Registry
	specs        []provider.ToolSpec
	nativeTools  []provider.NativeTool
	systemPrompt string
	skillsSnap   *skills.Snapshot
	loadSkill    *skill.LoadTool
}

func (m *RunManager) buildToolbox(
	conv domain.Conversation,
	assistantMsgID domain.MessageID,
	prefixBranch []domain.Message,
	existingParts []domain.Part,
	modelCaps domain.ModelCaps,
	settings domain.AppSettings,
	opts RunOptions,
) (*runToolbox, error) {
	reg, err := tools.NewRegistry()
	if err != nil {
		return nil, err
	}

	tb := &runToolbox{
		registry:     reg,
		systemPrompt: strings.TrimSpace(strings.TrimSpace(conv.SystemPrompt) + "\n\n" + mathGuide),
	}

	if opts.WebSearch && modelCaps.NativeWebSearch {
		tb.nativeTools = append(tb.nativeTools, provider.NativeTool{Kind: provider.NativeWebSearch})
	}

	if !modelCaps.Tools {
		return tb, nil
	}

	if opts.WebSearch && !modelCaps.NativeWebSearch {
		if wsTool := m.buildWebSearchTool(settings.SearchBackend); wsTool != nil {
			_ = reg.Register(wsTool)
		}
	}

	_ = reg.Register(webfetch.New(webfetch.Config{}))

	artStore := storeArtifactAdapter{store: m.store}
	_ = reg.Register(artifact.NewCreateTool(artStore, conv.ID, assistantMsgID))
	_ = reg.Register(artifact.NewUpdateTool(artStore, conv.ID, assistantMsgID))

	var allowedSkillDirs []string
	if m.skills != nil {
		snap := m.skills.Snapshot()
		enabled := snap.EnabledSkills()
		if len(enabled) > 0 {
			tb.skillsSnap = snap
			if xmlCatalog := snap.BuildSystemPromptXML(); xmlCatalog != "" {
				if tb.systemPrompt != "" {
					tb.systemPrompt += "\n\n" + xmlCatalog
				} else {
					tb.systemPrompt = xmlCatalog
				}
			}

			historyForSkills := make([]domain.Message, 0, len(prefixBranch)+1)
			historyForSkills = append(historyForSkills, prefixBranch...)
			if len(existingParts) > 0 {
				historyForSkills = append(historyForSkills, domain.Message{
					Role:  domain.RoleAssistant,
					Parts: existingParts,
				})
			}
			loadedMap := skill.LoadedFromMessages(historyForSkills)
			loadedNames := make([]domain.SkillName, 0, len(loadedMap))
			for name := range loadedMap {
				loadedNames = append(loadedNames, name)
			}

			loadTool := skill.NewLoadTool(skill.LoadOptions{
				Snapshot: snap,
				Loaded:   loadedNames,
			})
			tb.loadSkill = loadTool
			_ = reg.Register(loadTool)
			_ = reg.Register(skill.NewReadFileTool(snap))

			for _, sk := range enabled {
				if sk.Dir != "" {
					allowedSkillDirs = append(allowedSkillDirs, sk.Dir)
				}
			}
		}
	}

	if settings.RunCommandEnabled {
		wsDir := m.WorkspaceDir(conv.ID)
		if wsDir != "" {
			cmdTool, err := command.New(command.Config{
				WorkspaceDir:     wsDir,
				AppDataDir:       m.appDataDir,
				HomeDir:          m.homeDir,
				AllowedSkillDirs: allowedSkillDirs,
				ExtraReadDirs:    settings.AllowedReadPaths,
				Env:              m.baseEnv,
				PrepareInputs:    m.makePrepareInputs(prefixBranch),
			})
			if err != nil {
				return nil, fmt.Errorf("chat: init run_command tool: %w", err)
			}
			_ = reg.Register(cmdTool)
		}
	}

	if m.mcp != nil {
		disabled := make(map[domain.ServerID]bool, len(opts.DisabledMCPServers))
		for _, id := range opts.DisabledMCPServers {
			disabled[domain.ServerID(id)] = true
		}
		for _, ti := range m.mcp.ToolsSnapshot() {
			if disabled[ti.ServerID] {
				continue
			}
			_ = reg.Register(&mcpTool{
				manager: m.mcp,
				info:    ti,
			})
		}
	}

	rawSpecs := reg.Specs()
	tb.specs = make([]provider.ToolSpec, len(rawSpecs))
	for i, s := range rawSpecs {
		tb.specs[i] = provider.ToolSpec{
			Name:        s.Name,
			Description: s.Description,
			InputSchema: s.InputSchema,
		}
	}

	return tb, nil
}

func (m *RunManager) buildWebSearchTool(backendName string) *websearch.Tool {
	backend := websearch.Backend(strings.ToLower(strings.TrimSpace(backendName)))
	if backend == "" || m.secrets == nil {
		return nil
	}
	secretKey := secrets.SearchKey(string(backend))
	raw, err := m.secrets.Get(secretKey)
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return nil
	}
	t, err := websearch.New(websearch.Config{
		Backend: backend,
		KeyFunc: func() (string, error) {
			b, err := m.secrets.Get(secretKey)
			if err != nil {
				return "", err
			}
			return strings.TrimSpace(string(b)), nil
		},
	})
	if err != nil {
		return nil
	}
	return t
}

func (m *RunManager) makePrepareInputs(branch []domain.Message) func(ctx context.Context, inputsDir string) error {
	if m.attach == nil {
		return nil
	}
	type attachmentRef struct {
		hash     string
		filename string
	}
	var refs []attachmentRef
	seenHash := make(map[string]struct{})
	for _, msg := range branch {
		for _, part := range msg.Parts {
			fp, ok := part.(domain.FilePart)
			if !ok {
				continue
			}
			hash, err := attach.ParseURL(fp.URL)
			if err != nil {
				continue
			}
			if _, dup := seenHash[hash]; dup {
				continue
			}
			seenHash[hash] = struct{}{}
			refs = append(refs, attachmentRef{
				hash:     hash,
				filename: fp.Filename,
			})
		}
	}
	if len(refs) == 0 {
		return nil
	}
	return func(ctx context.Context, inputsDir string) error {
		usedNames := make(map[string]int, len(refs))
		for _, ref := range refs {
			if err := ctx.Err(); err != nil {
				return err
			}
			base := safeInputFilename(ref.filename, ref.hash)
			name := deduplicateFilename(base, usedNames)
			dest := filepath.Join(inputsDir, name)
			if err := m.attach.CloneInto(ref.hash, dest); err != nil {
				return err
			}
		}
		return nil
	}
}

func safeInputFilename(filename, hash string) string {
	cleaned := strings.TrimSpace(filename)
	if cleaned != "" {
		base := filepath.Base(cleaned)
		if base != "" && base != "." && base != "/" && base != string(filepath.Separator) {
			return base
		}
	}
	if len(hash) >= 12 {
		return hash[:12]
	}
	return "input"
}

func deduplicateFilename(name string, used map[string]int) string {
	count := used[name]
	used[name] = count + 1
	if count == 0 {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	return fmt.Sprintf("%s-%d%s", stem, count+1, ext)
}

func (m *RunManager) loadAttachment(rawURL string) (string, []byte, error) {
	if m.attach == nil {
		return "", nil, errors.New("chat: attachment store is not configured")
	}
	hash, err := attach.ParseURL(rawURL)
	if err != nil {
		return "", nil, err
	}
	data, err := m.attach.Read(hash)
	if err != nil {
		return "", nil, err
	}
	return "", data, nil
}

type storeArtifactAdapter struct {
	store *store.Store
}

func (a storeArtifactAdapter) CreateArtifact(ctx context.Context, art domain.Artifact, version domain.ArtifactVersion) error {
	_, err := a.store.CreateArtifact(ctx, art, version)
	return err
}

func (a storeArtifactAdapter) GetLatestArtifact(ctx context.Context, id domain.ArtifactID) (domain.Artifact, domain.ArtifactVersion, error) {
	return a.store.GetArtifact(ctx, id, 0)
}

func (a storeArtifactAdapter) CreateArtifactVersion(ctx context.Context, version domain.ArtifactVersion) error {
	_, err := a.store.AddArtifactVersion(ctx, version)
	return err
}

type mcpTool struct {
	manager *mcp.Manager
	info    mcp.ToolInfo
}

func (t *mcpTool) Spec() tools.Spec {
	return tools.Spec{
		Name:        t.info.QualifiedName,
		Description: t.info.Description,
		InputSchema: t.info.InputSchema,
	}
}

func (t *mcpTool) Call(ctx context.Context, input json.RawMessage, _ func(stream.Chunk) error) (json.RawMessage, error) {
	return t.manager.CallQualifiedTool(ctx, t.info.QualifiedName, input)
}
