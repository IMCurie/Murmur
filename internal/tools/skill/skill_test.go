package skill_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/skills"
	skilltool "github.com/IMCurie/ai-chatbot/internal/tools/skill"
)

func setupSkillCatalog(t *testing.T) (*skills.Snapshot, string) {
	t.Helper()
	base := t.TempDir()
	installed := filepath.Join(base, "installed")
	linked := filepath.Join(base, "linked")

	writeSkill := func(root, name, desc, body string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(dir, "references"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		md := "---\nname: " + name + "\ndescription: " + desc + "\n---\n\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
			t.Fatalf("write SKILL.md: %v", err)
		}
		return dir
	}

	pdfDir := writeSkill(installed, "pdf-tools", "Handle PDFs", "Use scripts/extract.py.")
	_ = os.WriteFile(filepath.Join(pdfDir, "references", "usage.md"), []byte("PDF reference docs"), 0o644)
	_ = writeSkill(installed, "csv-tools", "Handle CSVs", "Parse CSVs cleanly.")
	_ = writeSkill(linked, "disabled-skill", "Disabled by default", "Hidden.")

	cat := skills.NewCatalog(installed, []string{linked})
	snap, err := cat.Rescan(nil)
	if err != nil {
		t.Fatalf("Rescan: %v", err)
	}
	return snap, base
}

func TestLoadSkillDynamicEnumWrappingAndDedup(t *testing.T) {
	snap, _ := setupSkillCatalog(t)

	history := []domain.Message{
		{
			Role: domain.RoleAssistant,
			Parts: []domain.Part{
				domain.ToolPart{
					ToolName: "load_skill",
					State:    domain.ToolOutputAvailable,
					Input:    json.RawMessage(`{"name":"csv-tools"}`),
				},
			},
		},
	}
	loadedMap := skilltool.LoadedFromMessages(history)

	tool := skilltool.NewLoadTool(skilltool.LoadOptions{
		Snapshot: snap,
		IsLoaded: func(name domain.SkillName) bool { return loadedMap[name] },
	})

	var schema struct {
		Properties struct {
			Name struct {
				Enum []string `json:"enum"`
			} `json:"name"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(tool.Spec().InputSchema, &schema); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	if strings.Join(schema.Properties.Name.Enum, ",") != "csv-tools,pdf-tools" {
		t.Fatalf("unexpected dynamic enum: %v", schema.Properties.Name.Enum)
	}

	out1, err := tool.Call(context.Background(), json.RawMessage(`{"name":"pdf-tools"}`), nil)
	if err != nil {
		t.Fatalf("load pdf-tools: %v", err)
	}
	var res1 struct {
		Name          string   `json:"name"`
		Dir           string   `json:"dir"`
		Files         []string `json:"files"`
		Content       string   `json:"content"`
		AlreadyLoaded bool     `json:"alreadyLoaded"`
	}
	if err := json.Unmarshal(out1, &res1); err != nil {
		t.Fatalf("unmarshal res1: %v", err)
	}
	if res1.AlreadyLoaded {
		t.Fatal("first load should not report alreadyLoaded")
	}
	if !strings.HasPrefix(res1.Content, `<skill_content name="pdf-tools">`) || !strings.HasSuffix(res1.Content, "</skill_content>") {
		t.Fatalf("content not wrapped in <skill_content>: %q", res1.Content)
	}
	if !strings.Contains(res1.Content, "Use scripts/extract.py.") || !strings.Contains(res1.Content, "references/usage.md") {
		t.Fatalf("missing body or file list in content: %q", res1.Content)
	}

	out2, err := tool.Call(context.Background(), json.RawMessage(`{"name":"pdf-tools"}`), nil)
	if err != nil {
		t.Fatalf("second load pdf-tools: %v", err)
	}
	var res2 struct {
		AlreadyLoaded bool   `json:"alreadyLoaded"`
		Content       string `json:"content"`
	}
	if err := json.Unmarshal(out2, &res2); err != nil || !res2.AlreadyLoaded || !strings.Contains(res2.Content, "already loaded") {
		t.Fatalf("expected already loaded message on repeat load, got %s err=%v", out2, err)
	}

	outCSV, err := tool.Call(context.Background(), json.RawMessage(`{"name":"csv-tools"}`), nil)
	if err != nil {
		t.Fatalf("load csv-tools: %v", err)
	}
	var resCSV struct {
		AlreadyLoaded bool `json:"alreadyLoaded"`
	}
	if err := json.Unmarshal(outCSV, &resCSV); err != nil || !resCSV.AlreadyLoaded {
		t.Fatalf("expected csv-tools to be deduplicated via history, got %s", outCSV)
	}

	if _, err := tool.Call(context.Background(), json.RawMessage(`{"name":"disabled-skill"}`), nil); err == nil {
		t.Fatal("expected disabled skill to be rejected")
	}
}

func TestReadSkillFileDelegatesPathSafety(t *testing.T) {
	snap, base := setupSkillCatalog(t)
	outside := filepath.Join(base, "secret.txt")
	if err := os.WriteFile(outside, []byte("SECRET"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	pdfSkill, _ := snap.Get("pdf-tools")
	if err := os.Symlink(outside, filepath.Join(pdfSkill.Dir, "references", "evil.txt")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	readTool := skilltool.NewReadFileTool(snap)
	out, err := readTool.Call(context.Background(), json.RawMessage(`{"name":"pdf-tools","path":"references/usage.md"}`), nil)
	if err != nil {
		t.Fatalf("read valid file: %v", err)
	}
	var parsed struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || parsed.Content != "PDF reference docs" {
		t.Fatalf("unexpected content: %s err=%v", out, err)
	}

	if _, err := readTool.Call(context.Background(), json.RawMessage(`{"name":"pdf-tools","path":"../secret.txt"}`), nil); !errors.Is(err, skills.ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for .., got %v", err)
	}
	if _, err := readTool.Call(context.Background(), json.RawMessage(`{"name":"pdf-tools","path":"references/evil.txt"}`), nil); !errors.Is(err, skills.ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for symlink escape, got %v", err)
	}
}
