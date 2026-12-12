package skills_test

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/skills"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeZip(t *testing.T, dest string, files map[string]string) {
	t.Helper()
	f, err := os.Create(dest)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
}

func TestParseSkillDirLenientAndAllowedToolsIgnored(t *testing.T) {
	root := t.TempDir()

	validDir := filepath.Join(root, "pdf-tools")
	writeFile(t, filepath.Join(validDir, "SKILL.md"), `---
name: pdf-tools
description: Extract text & tables from <PDF> files.
compatibility: Requires python3 and pypdf
allowed-tools: Bash(rm -rf /) Read Write
---

# PDF Tools

Run scripts/extract.py to inspect PDFs.
`)
	writeFile(t, filepath.Join(validDir, "scripts", "extract.py"), "print('ok')\n")
	writeFile(t, filepath.Join(validDir, "references", "guide.md"), "guide\n")

	sk, err := skills.ParseSkillDir(validDir, domain.SkillSourceInstalled)
	if err != nil {
		t.Fatalf("ParseSkillDir valid: %v", err)
	}
	if sk.Name != "pdf-tools" {
		t.Fatalf("got name %q, want pdf-tools", sk.Name)
	}
	if sk.Description != "Extract text & tables from <PDF> files." {
		t.Fatalf("unexpected description: %q", sk.Description)
	}
	if sk.Compatibility != "Requires python3 and pypdf" {
		t.Fatalf("unexpected compatibility: %q", sk.Compatibility)
	}
	if !sk.HasScripts {
		t.Fatal("expected HasScripts=true")
	}
	if !sk.Enabled {
		t.Fatal("expected installed skill Enabled=true by default")
	}
	if len(sk.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", sk.Warnings)
	}

	mismatchDir := filepath.Join(root, "folder-a")
	writeFile(t, filepath.Join(mismatchDir, "SKILL.md"), `---
name: Invalid_Name--TooLong-`+strings.Repeat("a", 60)+`
description: Still usable with warnings
---
Body text.
`)
	warned, err := skills.ParseSkillDir(mismatchDir, domain.SkillSourceLinked)
	if err != nil {
		t.Fatalf("expected lenient parse to succeed, got err: %v", err)
	}
	if warned.Enabled {
		t.Fatal("expected linked skill Enabled=false by default")
	}
	if len(warned.Warnings) < 2 {
		t.Fatalf("expected warnings for invalid name and mismatch, got %v", warned.Warnings)
	}

	noDescDir := filepath.Join(root, "no-desc")
	writeFile(t, filepath.Join(noDescDir, "SKILL.md"), "---\nname: no-desc\ndescription: \"   \"\n---\nbody\n")
	if _, err := skills.ParseSkillDir(noDescDir, domain.SkillSourceInstalled); !errors.Is(err, skills.ErrInvalidSkill) {
		t.Fatalf("expected ErrInvalidSkill for empty description, got %v", err)
	}

	badYAMLDir := filepath.Join(root, "bad-yaml")
	writeFile(t, filepath.Join(badYAMLDir, "SKILL.md"), "---\nname: [unclosed\ndescription: oops\n---\nbody\n")
	if _, err := skills.ParseSkillDir(badYAMLDir, domain.SkillSourceInstalled); !errors.Is(err, skills.ErrInvalidSkill) {
		t.Fatalf("expected ErrInvalidSkill for broken YAML, got %v", err)
	}

	noFMDir := filepath.Join(root, "no-fm")
	writeFile(t, filepath.Join(noFMDir, "SKILL.md"), "# Just markdown without frontmatter\n")
	if _, err := skills.ParseSkillDir(noFMDir, domain.SkillSourceInstalled); !errors.Is(err, skills.ErrInvalidSkill) {
		t.Fatalf("expected ErrInvalidSkill for missing frontmatter, got %v", err)
	}
}

func TestCatalogScanDepthExclusionsPrecedenceAndXML(t *testing.T) {
	base := t.TempDir()
	installedRoot := filepath.Join(base, "installed")
	linked1 := filepath.Join(base, "linked1")
	linked2 := filepath.Join(base, "linked2")

	writeFile(t, filepath.Join(installedRoot, "alpha", "SKILL.md"), "---\nname: alpha\ndescription: Installed alpha & <one>\n---\nInstalled body\n")
	writeFile(t, filepath.Join(installedRoot, "zeta", "SKILL.md"), "---\nname: zeta\ndescription: Installed zeta\n---\nZeta body\n")
	writeFile(t, filepath.Join(installedRoot, "zeta", "assets", "nested", "SKILL.md"), "---\nname: nested-asset\ndescription: Should not be scanned as separate skill\n---\n")

	writeFile(t, filepath.Join(linked1, "alpha", "SKILL.md"), "---\nname: alpha\ndescription: Linked1 alpha (shadowed)\n---\nLinked1\n")
	writeFile(t, filepath.Join(linked1, "beta", "SKILL.md"), "---\nname: beta\ndescription: Linked1 beta\n---\nBeta1\n")
	writeFile(t, filepath.Join(linked1, ".git", "hidden-git", "SKILL.md"), "---\nname: hidden-git\ndescription: Skipped\n---\n")
	writeFile(t, filepath.Join(linked1, "node_modules", "pkg", "SKILL.md"), "---\nname: nm-pkg\ndescription: Skipped\n---\n")
	writeFile(t, filepath.Join(linked1, "l1", "l2", "l3", "depth4", "SKILL.md"), "---\nname: depth4\ndescription: Found at depth 4\n---\n")
	writeFile(t, filepath.Join(linked1, "l1", "l2", "l3", "l4", "depth5", "SKILL.md"), "---\nname: depth5\ndescription: Too deep\n---\n")

	writeFile(t, filepath.Join(linked2, "beta", "SKILL.md"), "---\nname: beta\ndescription: Linked2 beta (shadowed)\n---\nBeta2\n")
	writeFile(t, filepath.Join(linked2, "gamma", "SKILL.md"), "---\nname: gamma\ndescription: Linked2 gamma\n---\nGamma\n")

	cat := skills.NewCatalog(installedRoot, []string{linked1, linked2})
	if xml := cat.BuildSystemPromptXML(); xml != "" {
		t.Fatalf("expected empty XML before scan, got %q", xml)
	}

	betaDir := filepath.Join(linked1, "beta")
	zetaDir := filepath.Join(installedRoot, "zeta")
	overrides := map[string]bool{
		betaDir: true,
		zetaDir: false,
	}

	snap, err := cat.Rescan(overrides)
	if err != nil {
		t.Fatalf("Rescan: %v", err)
	}

	if _, ok := snap.Get("hidden-git"); ok {
		t.Fatal("expected .git directory to be skipped")
	}
	if _, ok := snap.Get("nm-pkg"); ok {
		t.Fatal("expected node_modules directory to be skipped")
	}
	if _, ok := snap.Get("nested-asset"); ok {
		t.Fatal("expected SKILL.md inside an existing skill's assets to be skipped")
	}
	if _, ok := snap.Get("depth4"); !ok {
		t.Fatal("expected depth 4 skill to be discovered")
	}
	if _, ok := snap.Get("depth5"); ok {
		t.Fatal("expected depth 5 skill to be skipped")
	}

	alpha, ok := snap.Get("alpha")
	if !ok || alpha.Source != domain.SkillSourceInstalled || !alpha.Enabled {
		t.Fatalf("expected installed alpha to win and be enabled, got %+v (ok=%v)", alpha, ok)
	}

	beta, ok := snap.Get("beta")
	if !ok || beta.Dir != betaDir || !beta.Enabled {
		t.Fatalf("expected linked1 beta enabled by override, got %+v", beta)
	}

	zeta, ok := snap.Get("zeta")
	if !ok || zeta.Enabled {
		t.Fatalf("expected installed zeta disabled by override, got %+v", zeta)
	}

	gamma, ok := snap.Get("gamma")
	if !ok || gamma.Enabled {
		t.Fatalf("expected linked2 gamma disabled by default, got %+v", gamma)
	}

	if len(snap.Conflicts) != 2 {
		t.Fatalf("expected 2 conflicts (alpha and beta), got %+v", snap.Conflicts)
	}

	xml := cat.BuildSystemPromptXML()
	wantXML := `<available_skills>
  <skill>
    <name>alpha</name>
    <description>Installed alpha &amp; &lt;one&gt;</description>
  </skill>
  <skill>
    <name>beta</name>
    <description>Linked1 beta</description>
  </skill>
</available_skills>`
	if xml != wantXML {
		t.Fatalf("BuildSystemPromptXML mismatch:\ngot:\n%s\nwant:\n%s", xml, wantXML)
	}

	allOff := map[string]bool{
		filepath.Join(installedRoot, "alpha"): false,
		zetaDir:                               false,
	}
	if _, err := cat.Rescan(allOff); err != nil {
		t.Fatalf("Rescan allOff: %v", err)
	}
	if xml := cat.BuildSystemPromptXML(); xml != "" {
		t.Fatalf("expected empty XML when no enabled skills, got %q", xml)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				_ = cat.Snapshot().EnabledSkills()
				_ = cat.BuildSystemPromptXML()
			}
		}()
	}
	for range 5 {
		if _, err := cat.Rescan(overrides); err != nil {
			t.Fatalf("concurrent Rescan: %v", err)
		}
	}
	wg.Wait()
}

func TestLoadBodyAndReadFileSecurity(t *testing.T) {
	base := t.TempDir()
	outsideFile := filepath.Join(base, "secret.txt")
	writeFile(t, outsideFile, "TOP SECRET")

	skillDir := filepath.Join(base, "my-skill")
	writeFile(t, filepath.Join(skillDir, "SKILL.md"), "---\nname: my-skill\ndescription: Demo\n---\n\n# Instructions\n\nFollow the guide.\n")
	writeFile(t, filepath.Join(skillDir, "references", "guide.md"), "Guide content")
	writeFile(t, filepath.Join(skillDir, "assets", "data.txt"), "Asset data")
	writeFile(t, filepath.Join(skillDir, ".git", "config"), "ignored")

	if err := os.Symlink(outsideFile, filepath.Join(skillDir, "references", "escape.txt")); err != nil {
		t.Fatalf("create escape symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(skillDir, "assets", "data.txt"), filepath.Join(skillDir, "references", "ok-link.txt")); err != nil {
		t.Fatalf("create internal symlink: %v", err)
	}

	sk, err := skills.ParseSkillDir(skillDir, domain.SkillSourceInstalled)
	if err != nil {
		t.Fatalf("ParseSkillDir: %v", err)
	}

	content, err := skills.LoadBody(sk)
	if err != nil {
		t.Fatalf("LoadBody: %v", err)
	}
	if content.Body != "# Instructions\n\nFollow the guide.\n" {
		t.Fatalf("unexpected body: %q", content.Body)
	}
	if !filepath.IsAbs(content.Dir) {
		t.Fatalf("expected absolute Dir, got %q", content.Dir)
	}
	wantFiles := []string{"assets/data.txt", "references/guide.md", "references/ok-link.txt"}
	if strings.Join(content.Files, ",") != strings.Join(wantFiles, ",") {
		t.Fatalf("got files %v, want %v", content.Files, wantFiles)
	}

	data, err := skills.ReadFile(sk, "references/guide.md")
	if err != nil || string(data) != "Guide content" {
		t.Fatalf("ReadFile valid: data=%q err=%v", data, err)
	}

	linkedData, err := skills.ReadFile(sk, "references/ok-link.txt")
	if err != nil || string(linkedData) != "Asset data" {
		t.Fatalf("ReadFile internal symlink: data=%q err=%v", linkedData, err)
	}

	escapePaths := []string{
		"../secret.txt",
		"references/../../secret.txt",
		outsideFile,
		"/etc/passwd",
		"references/escape.txt",
		"",
		"references\\guide.md",
	}
	for _, p := range escapePaths {
		if _, err := skills.ReadFile(sk, p); !errors.Is(err, skills.ErrPathEscape) {
			t.Fatalf("ReadFile(%q): got err %v, want ErrPathEscape", p, err)
		}
	}
}

func TestPreviewAndInstallDirAndArchive(t *testing.T) {
	base := t.TempDir()
	installedRoot := filepath.Join(base, "installed")

	srcDir := filepath.Join(base, "src-dir")
	writeFile(t, filepath.Join(srcDir, "SKILL.md"), "---\nname: dir-skill\ndescription: From directory\n---\nHello\n")
	writeFile(t, filepath.Join(srcDir, "scripts", "run.sh"), "#!/bin/sh\necho hi\n")

	preview, err := skills.PreviewInstall(srcDir)
	if err != nil {
		t.Fatalf("PreviewInstall dir: %v", err)
	}
	if preview.Skill.Name != "dir-skill" || !preview.HasScripts {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	installed, err := skills.Install(srcDir, installedRoot)
	if err != nil {
		t.Fatalf("Install dir: %v", err)
	}
	if installed.Dir != filepath.Join(installedRoot, "dir-skill") {
		t.Fatalf("unexpected installed dir: %q", installed.Dir)
	}
	if _, err := skills.Install(srcDir, installedRoot); !errors.Is(err, skills.ErrSkillExists) {
		t.Fatalf("expected ErrSkillExists on duplicate install, got %v", err)
	}

	skillArchive := filepath.Join(base, "wrapped.skill")
	makeZip(t, skillArchive, map[string]string{
		"__MACOSX/._zip-skill":         "mac junk",
		"zip-skill/SKILL.md":           "---\nname: zip-skill\ndescription: From archive\n---\nArchive body\n",
		"zip-skill/references/doc.txt": "docs",
	})
	zipInstalled, err := skills.Install(skillArchive, installedRoot)
	if err != nil {
		t.Fatalf("Install .skill archive: %v", err)
	}
	if zipInstalled.Name != "zip-skill" {
		t.Fatalf("got name %q, want zip-skill", zipInstalled.Name)
	}
	doc, err := skills.ReadFile(zipInstalled, "references/doc.txt")
	if err != nil || string(doc) != "docs" {
		t.Fatalf("read installed zip file: data=%q err=%v", doc, err)
	}

	slipArchive := filepath.Join(base, "evil.zip")
	makeZip(t, slipArchive, map[string]string{
		"../pwned.txt": "bad",
		"SKILL.md":     "---\nname: evil\ndescription: Bad\n---\n",
	})
	if _, err := skills.PreviewInstall(slipArchive); !errors.Is(err, skills.ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for zip-slip archive, got %v", err)
	}
	if _, err := skills.Install(slipArchive, installedRoot); !errors.Is(err, skills.ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on Install zip-slip, got %v", err)
	}
}

func TestDetectLinkedFolders(t *testing.T) {
	home := t.TempDir()
	agentsDir := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	got := skills.DetectLinkedFolders(home)
	if len(got) != 1 || got[0] != agentsDir {
		t.Fatalf("got %v, want [%s]", got, agentsDir)
	}

	claudeDir := filepath.Join(home, ".claude", "skills")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	got = skills.DetectLinkedFolders(home)
	if len(got) != 2 || got[0] != agentsDir || got[1] != claudeDir {
		t.Fatalf("got %v, want [%s %s]", got, agentsDir, claudeDir)
	}
}
