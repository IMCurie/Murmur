package skills

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const maxScanDepth = 4

type Conflict struct {
	Name           domain.SkillName   `json:"name"`
	WinnerDir      string             `json:"winnerDir"`
	WinnerSource   domain.SkillSource `json:"winnerSource"`
	ShadowedDir    string             `json:"shadowedDir"`
	ShadowedSource domain.SkillSource `json:"shadowedSource"`
}

type Snapshot struct {
	Skills    []domain.Skill
	ByName    map[domain.SkillName]domain.Skill
	ByDir     map[string]domain.Skill
	Conflicts []Conflict
}

func emptySnapshot() *Snapshot {
	return &Snapshot{
		ByName: make(map[domain.SkillName]domain.Skill),
		ByDir:  make(map[string]domain.Skill),
	}
}

func (s *Snapshot) Get(name domain.SkillName) (domain.Skill, bool) {
	if s == nil {
		return domain.Skill{}, false
	}
	sk, ok := s.ByName[name]
	return sk, ok
}

func (s *Snapshot) EnabledSkills() []domain.Skill {
	if s == nil || len(s.Skills) == 0 {
		return nil
	}
	out := make([]domain.Skill, 0, len(s.Skills))
	for _, sk := range s.Skills {
		if sk.Enabled {
			out = append(out, sk)
		}
	}
	return out
}

func (s *Snapshot) BuildSystemPromptXML() string {
	enabled := s.EnabledSkills()
	if len(enabled) == 0 {
		return ""
	}
	slices.SortFunc(enabled, func(a, b domain.Skill) int {
		return strings.Compare(string(a.Name), string(b.Name))
	})

	var buf bytes.Buffer
	buf.WriteString("<available_skills>\n")
	for _, sk := range enabled {
		buf.WriteString("  <skill>\n    <name>")
		_ = xml.EscapeText(&buf, []byte(sk.Name))
		buf.WriteString("</name>\n    <description>")
		_ = xml.EscapeText(&buf, []byte(sk.Description))
		buf.WriteString("</description>\n  </skill>\n")
	}
	buf.WriteString("</available_skills>")
	return buf.String()
}

type Catalog struct {
	mu           sync.Mutex
	installedDir string
	linkedDirs   []string
	snap         atomic.Pointer[Snapshot]
}

func NewCatalog(installedDir string, linkedDirs []string) *Catalog {
	c := &Catalog{
		installedDir: installedDir,
		linkedDirs:   slices.Clone(linkedDirs),
	}
	c.snap.Store(emptySnapshot())
	return c
}

func (c *Catalog) SetLinkedDirs(dirs []string) {
	c.mu.Lock()
	c.linkedDirs = slices.Clone(dirs)
	c.mu.Unlock()
}

func (c *Catalog) Rescan(overrides map[string]bool) (*Snapshot, error) {
	c.mu.Lock()
	installedDir := c.installedDir
	linkedDirs := slices.Clone(c.linkedDirs)
	c.mu.Unlock()

	type sourceEntry struct {
		dir    string
		source domain.SkillSource
	}

	sources := make([]sourceEntry, 0, 1+len(linkedDirs))
	if installedDir != "" {
		sources = append(sources, sourceEntry{dir: installedDir, source: domain.SkillSourceInstalled})
	}
	for _, d := range linkedDirs {
		if d != "" {
			sources = append(sources, sourceEntry{dir: d, source: domain.SkillSourceLinked})
		}
	}

	byName := make(map[domain.SkillName]domain.Skill)
	byDir := make(map[string]domain.Skill)
	var conflicts []Conflict
	seenDirs := make(map[string]struct{})

	for _, src := range sources {
		skillDirs := scanSourceDir(src.dir)
		for _, dir := range skillDirs {
			if _, dup := seenDirs[dir]; dup {
				continue
			}
			seenDirs[dir] = struct{}{}

			sk, err := ParseSkillDir(dir, src.source)
			if err != nil {
				continue
			}
			if enabled, ok := overrides[sk.Dir]; ok {
				sk.Enabled = enabled
			}

			if winner, exists := byName[sk.Name]; exists {
				conflicts = append(conflicts, Conflict{
					Name:           sk.Name,
					WinnerDir:      winner.Dir,
					WinnerSource:   winner.Source,
					ShadowedDir:    sk.Dir,
					ShadowedSource: sk.Source,
				})
				continue
			}

			byName[sk.Name] = sk
			byDir[sk.Dir] = sk
		}
	}

	skillsList := make([]domain.Skill, 0, len(byName))
	for _, sk := range byName {
		skillsList = append(skillsList, sk)
	}
	slices.SortFunc(skillsList, func(a, b domain.Skill) int {
		return strings.Compare(string(a.Name), string(b.Name))
	})

	snap := &Snapshot{
		Skills:    skillsList,
		ByName:    byName,
		ByDir:     byDir,
		Conflicts: conflicts,
	}
	c.snap.Store(snap)
	return snap, nil
}

func (c *Catalog) Snapshot() *Snapshot {
	snap := c.snap.Load()
	if snap == nil {
		return emptySnapshot()
	}
	return snap
}

func (c *Catalog) Get(name domain.SkillName) (domain.Skill, bool) {
	return c.Snapshot().Get(name)
}

func (c *Catalog) EnabledSkills() []domain.Skill {
	return c.Snapshot().EnabledSkills()
}

func (c *Catalog) BuildSystemPromptXML() string {
	return c.Snapshot().BuildSystemPromptXML()
}

func DetectLinkedFolders(homeDir string) []string {
	if homeDir == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(homeDir, ".agents", "skills"),
		filepath.Join(homeDir, ".claude", "skills"),
	}
	var found []string
	for _, dir := range candidates {
		info, err := os.Stat(dir)
		if err == nil && info.IsDir() {
			found = append(found, dir)
		}
	}
	return found
}

func scanSourceDir(root string) []string {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		return nil
	}

	visited := make(map[string]struct{})
	if realRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		visited[realRoot] = struct{}{}
	}

	var found []string
	walkSkillDirs(absRoot, 0, visited, &found)
	slices.Sort(found)
	return found
}

func walkSkillDirs(dir string, depth int, visited map[string]struct{}, found *[]string) {
	if depth >= maxScanDepth {
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		name := entry.Name()
		if shouldSkipDir(name) {
			continue
		}

		childPath := filepath.Join(dir, name)
		isDir := entry.IsDir()
		if !isDir && entry.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(childPath); err == nil && st.IsDir() {
				isDir = true
			}
		}
		if !isDir {
			continue
		}

		realChild, err := filepath.EvalSymlinks(childPath)
		if err == nil {
			if _, seen := visited[realChild]; seen {
				continue
			}
			visited[realChild] = struct{}{}
		}

		if st, err := os.Stat(filepath.Join(childPath, skillFilename)); err == nil && !st.IsDir() {
			*found = append(*found, filepath.Clean(childPath))
			continue
		}

		walkSkillDirs(childPath, depth+1, visited, found)
	}
}
