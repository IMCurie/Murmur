package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const skillFilename = "SKILL.md"

var (
	ErrPathEscape     = errors.New("skills: path escapes skill directory")
	ErrInvalidSkill   = errors.New("skills: invalid skill")
	ErrSkillExists    = errors.New("skills: skill already installed")
	ErrInvalidArchive = errors.New("skills: invalid skill archive")
)

type SkillContent struct {
	Name  domain.SkillName `json:"name"`
	Dir   string           `json:"dir"`
	Body  string           `json:"body"`
	Files []string         `json:"files"`
}

type frontmatter struct {
	Name          string `yaml:"name"`
	Description   string `yaml:"description"`
	Compatibility string `yaml:"compatibility"`
}

func ParseSkillDir(dir string, source domain.SkillSource) (domain.Skill, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return domain.Skill{}, fmt.Errorf("%w: resolve path: %v", ErrInvalidSkill, err)
	}
	absDir = filepath.Clean(absDir)

	raw, err := os.ReadFile(filepath.Join(absDir, skillFilename))
	if err != nil {
		return domain.Skill{}, fmt.Errorf("%w: read %s: %v", ErrInvalidSkill, skillFilename, err)
	}

	fmRaw, _, ok := splitFrontmatter(raw)
	if !ok {
		return domain.Skill{}, fmt.Errorf("%w: missing YAML frontmatter", ErrInvalidSkill)
	}

	var fm frontmatter
	if err := yaml.Unmarshal(fmRaw, &fm); err != nil {
		return domain.Skill{}, fmt.Errorf("%w: parse YAML frontmatter: %v", ErrInvalidSkill, err)
	}

	desc := strings.TrimSpace(fm.Description)
	if desc == "" {
		return domain.Skill{}, fmt.Errorf("%w: description is required", ErrInvalidSkill)
	}

	dirBase := filepath.Base(absDir)
	name := strings.TrimSpace(fm.Name)
	var warnings []string

	if name == "" {
		name = dirBase
		warnings = append(warnings, fmt.Sprintf("missing name in frontmatter; using directory name %q", dirBase))
	}
	if _, err := domain.ParseSkillName(name); err != nil {
		warnings = append(warnings, fmt.Sprintf("invalid skill name %q: must be 1-64 lowercase letters, digits, or single hyphens", name))
	}
	if name != dirBase {
		warnings = append(warnings, fmt.Sprintf("skill name %q does not match directory name %q", name, dirBase))
	}

	return domain.Skill{
		Name:          domain.SkillName(name),
		Description:   desc,
		Dir:           absDir,
		Source:        source,
		Enabled:       source == domain.SkillSourceInstalled,
		Compatibility: strings.TrimSpace(fm.Compatibility),
		HasScripts:    hasScripts(absDir),
		Warnings:      warnings,
		Origin:        readOrigin(absDir),
	}, nil
}

// originFilename marks a skill installed from a remote source. It is
// Murmur's bookkeeping, not part of the skill, so file listings skip it.
const originFilename = ".murmur-source.json"

func readOrigin(dir string) *domain.SkillOrigin {
	raw, err := os.ReadFile(filepath.Join(dir, originFilename))
	if err != nil {
		return nil
	}
	var o domain.SkillOrigin
	if json.Unmarshal(raw, &o) != nil || o.URL == "" {
		return nil
	}
	return &o
}

// WriteOrigin records where the skill in dir was installed from.
func WriteOrigin(dir string, o domain.SkillOrigin) error {
	raw, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, originFilename), append(raw, '\n'), 0o644)
}

func LoadBody(skill domain.Skill) (SkillContent, error) {
	absDir, err := filepath.Abs(skill.Dir)
	if err != nil {
		return SkillContent{}, fmt.Errorf("skills: resolve skill dir: %w", err)
	}
	absDir = filepath.Clean(absDir)

	raw, err := os.ReadFile(filepath.Join(absDir, skillFilename))
	if err != nil {
		return SkillContent{}, fmt.Errorf("skills: read %s: %w", skillFilename, err)
	}

	_, body, ok := splitFrontmatter(raw)
	if !ok {
		return SkillContent{}, fmt.Errorf("%w: missing YAML frontmatter", ErrInvalidSkill)
	}

	files, err := listSkillFiles(absDir)
	if err != nil {
		return SkillContent{}, err
	}

	return SkillContent{
		Name:  skill.Name,
		Dir:   absDir,
		Body:  body,
		Files: files,
	}, nil
}

func ReadFile(skill domain.Skill, relPath string) ([]byte, error) {
	if relPath == "" || strings.ContainsRune(relPath, 0) || strings.ContainsRune(relPath, '\\') {
		return nil, ErrPathEscape
	}
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") {
		return nil, ErrPathEscape
	}

	clean := filepath.Clean(relPath)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return nil, ErrPathEscape
	}

	rootReal, err := filepath.EvalSymlinks(skill.Dir)
	if err != nil {
		return nil, fmt.Errorf("skills: resolve skill dir: %w", err)
	}

	candidate := filepath.Join(rootReal, clean)
	targetReal, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, fmt.Errorf("skills: resolve file path: %w", err)
	}

	if !isWithinDir(rootReal, targetReal) {
		return nil, ErrPathEscape
	}

	info, err := os.Stat(targetReal)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("skills: %q is a directory", relPath)
	}

	return os.ReadFile(targetReal)
}

func splitFrontmatter(raw []byte) (fm []byte, body string, ok bool) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	normalized := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))

	firstLine, rest, found := bytes.Cut(normalized, []byte("\n"))
	if !found || strings.TrimRight(string(firstLine), " \t") != "---" {
		return nil, "", false
	}

	var fmLines [][]byte
	pos := 0
	for pos <= len(rest) {
		line, next, hasNL := bytes.Cut(rest[pos:], []byte("\n"))
		trimmed := strings.TrimRight(string(line), " \t")
		if trimmed == "---" || trimmed == "..." {
			var bodyBytes []byte
			if hasNL {
				bodyBytes = next
			}
			bodyStr := strings.TrimLeft(string(bodyBytes), "\n")
			return bytes.Join(fmLines, []byte("\n")), bodyStr, true
		}
		fmLines = append(fmLines, line)
		if !hasNL {
			break
		}
		pos += len(line) + 1
	}

	return nil, "", false
}

func hasScripts(skillDir string) bool {
	scriptsDir := filepath.Join(skillDir, "scripts")
	info, err := os.Stat(scriptsDir)
	if err != nil || !info.IsDir() {
		return false
	}
	rootReal, err := filepath.EvalSymlinks(skillDir)
	if err != nil {
		return false
	}

	found := false
	_ = filepath.WalkDir(scriptsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			realTarget, err := filepath.EvalSymlinks(path)
			if err != nil || !isWithinDir(rootReal, realTarget) {
				return nil
			}
			st, err := os.Stat(realTarget)
			if err != nil || st.IsDir() {
				return nil
			}
		}
		found = true
		return fs.SkipAll
	})
	return found
}

func listSkillFiles(skillDir string) ([]string, error) {
	rootReal, err := filepath.EvalSymlinks(skillDir)
	if err != nil {
		return nil, fmt.Errorf("skills: resolve skill dir: %w", err)
	}

	var files []string
	err = filepath.WalkDir(rootReal, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == rootReal {
			return nil
		}
		if d.IsDir() {
			if shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			realTarget, err := filepath.EvalSymlinks(path)
			if err != nil || !isWithinDir(rootReal, realTarget) {
				return nil
			}
			st, err := os.Stat(realTarget)
			if err != nil || st.IsDir() {
				return nil
			}
		}
		rel, err := filepath.Rel(rootReal, path)
		if err != nil || rel == skillFilename || rel == originFilename {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("skills: list files: %w", err)
	}

	slices.Sort(files)
	return files, nil
}

func isWithinDir(rootReal, targetReal string) bool {
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func shouldSkipDir(name string) bool {
	return name == ".git" || name == "node_modules"
}
