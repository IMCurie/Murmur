package skill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

type LoadOptions struct {
	Snapshot *skills.Snapshot
	Loaded   []domain.SkillName
	IsLoaded func(domain.SkillName) bool
}

type LoadTool struct {
	snap     *skills.Snapshot
	isLoaded func(domain.SkillName) bool

	mu     sync.Mutex
	loaded map[domain.SkillName]bool
}

func NewLoadTool(opts LoadOptions) *LoadTool {
	loaded := make(map[domain.SkillName]bool, len(opts.Loaded))
	for _, name := range opts.Loaded {
		if name != "" {
			loaded[name] = true
		}
	}
	return &LoadTool{
		snap:     opts.Snapshot,
		isLoaded: opts.IsLoaded,
		loaded:   loaded,
	}
}

func (t *LoadTool) Spec() tools.Spec {
	names := enabledSkillNames(t.snap)
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{
				"type":        "string",
				"description": "Name of the enabled skill to load",
				"enum":        names,
			},
		},
		"required":             []string{"name"},
		"additionalProperties": false,
	})
	return tools.Spec{
		Name:        tools.NameLoadSkill,
		Description: "Load the full instructions and file listing for an enabled skill.",
		InputSchema: schema,
	}
}

func (t *LoadTool) Call(_ context.Context, input json.RawMessage, _ func(stream.Chunk) error) (json.RawMessage, error) {
	var args struct {
		Name domain.SkillName `json:"name"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("skill: invalid load_skill input: %w", err)
	}
	if args.Name == "" {
		return nil, errors.New("skill: name is required")
	}

	sk, ok := t.snap.Get(args.Name)
	if !ok || !sk.Enabled {
		return nil, fmt.Errorf("skill: %q is not an enabled skill", args.Name)
	}

	if t.alreadyLoaded(args.Name) {
		return json.Marshal(struct {
			Name          domain.SkillName `json:"name"`
			AlreadyLoaded bool             `json:"alreadyLoaded"`
			Content       string           `json:"content"`
		}{
			Name:          sk.Name,
			AlreadyLoaded: true,
			Content:       fmt.Sprintf("Skill %q is already loaded in this conversation.", sk.Name),
		})
	}

	body, err := skills.LoadBody(sk)
	if err != nil {
		return nil, fmt.Errorf("skill: load body for %q: %w", sk.Name, err)
	}

	t.markLoaded(sk.Name)

	wrapped := formatSkillContent(body)
	return json.Marshal(struct {
		Name    domain.SkillName `json:"name"`
		Dir     string           `json:"dir"`
		Files   []string         `json:"files,omitempty"`
		Content string           `json:"content"`
	}{
		Name:    body.Name,
		Dir:     body.Dir,
		Files:   body.Files,
		Content: wrapped,
	})
}

func (t *LoadTool) alreadyLoaded(name domain.SkillName) bool {
	if t.isLoaded != nil && t.isLoaded(name) {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.loaded[name]
}

func (t *LoadTool) markLoaded(name domain.SkillName) {
	t.mu.Lock()
	t.loaded[name] = true
	t.mu.Unlock()
}

func formatSkillContent(sc skills.SkillContent) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<skill_content name=%q>\n", sc.Name)
	b.WriteString(strings.TrimRight(sc.Body, "\n"))
	b.WriteString("\n\nSkill directory: ")
	b.WriteString(sc.Dir)
	if len(sc.Files) > 0 {
		b.WriteString("\nFiles:")
		for _, f := range sc.Files {
			b.WriteString("\n- ")
			b.WriteString(f)
		}
	}
	b.WriteString("\n</skill_content>")
	return b.String()
}

func LoadedFromMessages(messages []domain.Message) map[domain.SkillName]bool {
	loaded := make(map[domain.SkillName]bool)
	for _, msg := range messages {
		for _, part := range msg.Parts {
			tp, ok := part.(domain.ToolPart)
			if !ok || tp.ToolName != tools.NameLoadSkill || tp.State != domain.ToolOutputAvailable {
				continue
			}
			var args struct {
				Name domain.SkillName `json:"name"`
			}
			if err := json.Unmarshal(tp.Input, &args); err == nil && args.Name != "" {
				loaded[args.Name] = true
			}
		}
	}
	return loaded
}

type ReadFileTool struct {
	snap *skills.Snapshot
}

func NewReadFileTool(snap *skills.Snapshot) *ReadFileTool {
	return &ReadFileTool{snap: snap}
}

func (t *ReadFileTool) Spec() tools.Spec {
	names := enabledSkillNames(t.snap)
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{
				"type":        "string",
				"description": "Name of the enabled skill",
				"enum":        names,
			},
			"path": map[string]any{
				"type":        "string",
				"description": "Relative file path inside the skill directory",
			},
		},
		"required":             []string{"name", "path"},
		"additionalProperties": false,
	})
	return tools.Spec{
		Name:        tools.NameReadSkillFile,
		Description: "Read a reference or asset file inside an enabled skill directory.",
		InputSchema: schema,
	}
}

func (t *ReadFileTool) Call(_ context.Context, input json.RawMessage, _ func(stream.Chunk) error) (json.RawMessage, error) {
	var args struct {
		Name domain.SkillName `json:"name"`
		Path string           `json:"path"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("skill: invalid read_skill_file input: %w", err)
	}
	if args.Name == "" || args.Path == "" {
		return nil, errors.New("skill: name and path are required")
	}

	sk, ok := t.snap.Get(args.Name)
	if !ok || !sk.Enabled {
		return nil, fmt.Errorf("skill: %q is not an enabled skill", args.Name)
	}

	data, err := skills.ReadFile(sk, args.Path)
	if err != nil {
		return nil, err
	}

	content, truncated := tools.TruncateString(string(data), tools.MaxOutputBytes)
	return json.Marshal(struct {
		Name      domain.SkillName `json:"name"`
		Path      string           `json:"path"`
		Content   string           `json:"content"`
		Truncated bool             `json:"truncated,omitempty"`
	}{
		Name:      sk.Name,
		Path:      args.Path,
		Content:   content,
		Truncated: truncated,
	})
}

func enabledSkillNames(snap *skills.Snapshot) []string {
	enabled := snap.EnabledSkills()
	names := make([]string, 0, len(enabled))
	for _, sk := range enabled {
		names = append(names, string(sk.Name))
	}
	slices.Sort(names)
	return names
}
