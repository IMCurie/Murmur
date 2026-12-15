package skills

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

// Remote installs fetch GitHub repositories as tarballs from codeload, which
// needs no git binary and no API token, and pin the commit they previewed.
const (
	maxRemoteBytes = 50 * 1024 * 1024
	maxRemoteFiles = 5000
	userAgent      = "Murmur"
)

var (
	ErrInvalidSource = errors.New("skills: invalid skill source")
	ErrRemoteFetch   = errors.New("skills: fetch failed")

	ghNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	shaPattern    = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Source names skills in a GitHub repository: the whole repo, a folder in
// it, or one skill by name.
type Source struct {
	Owner   string `json:"owner"`
	Repo    string `json:"repo"`
	Ref     string `json:"ref,omitempty"`
	Subpath string `json:"subpath,omitempty"`
	// Skill keeps only the skill with this name or directory name.
	Skill string `json:"skill,omitempty"`
}

// String is the canonical "owner/repo[/subpath][@skill]" spelling.
func (s Source) String() string {
	out := s.Owner + "/" + s.Repo
	if s.Subpath != "" {
		out += "/" + s.Subpath
	}
	if s.Skill != "" {
		out += "@" + s.Skill
	}
	return out
}

// WebURL is where the source can be browsed on GitHub.
func (s Source) WebURL() string {
	u := "https://github.com/" + s.Owner + "/" + s.Repo
	if s.Subpath != "" || (s.Ref != "" && !shaPattern.MatchString(s.Ref)) {
		ref := s.Ref
		if ref == "" {
			ref = "HEAD"
		}
		u += "/tree/" + ref
		if s.Subpath != "" {
			u += "/" + s.Subpath
		}
	}
	return u
}

// ParseSource accepts "owner/repo", "owner/repo@skill", "owner/repo/sub/path",
// GitHub URLs (including /tree/<ref>/<path> and /blob/<ref>/<path>/SKILL.md),
// and skills.sh pages ("https://skills.sh/owner/repo/skill").
func ParseSource(raw string) (Source, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Source{}, fmt.Errorf("%w: empty", ErrInvalidSource)
	}
	// "npx skills add owner/repo" pasted from a README.
	for _, prefix := range []string{"npx skills add ", "skills add "} {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			s = strings.TrimSpace(rest)
		}
	}

	host := ""
	if strings.Contains(s, "://") || strings.HasPrefix(s, "github.com/") || strings.HasPrefix(s, "skills.sh/") || strings.HasPrefix(s, "www.") {
		if !strings.Contains(s, "://") {
			s = "https://" + s
		}
		u, err := url.Parse(s)
		if err != nil {
			return Source{}, fmt.Errorf("%w: %v", ErrInvalidSource, err)
		}
		host = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		if host != "github.com" && host != "skills.sh" {
			return Source{}, fmt.Errorf("%w: only github.com and skills.sh links are supported", ErrInvalidSource)
		}
		s = strings.Trim(u.Path, "/")
	}

	var src Source
	if at := strings.LastIndex(s, "@"); at > 0 && host == "" {
		src.Skill = strings.TrimSpace(s[at+1:])
		s = s[:at]
	}
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) < 2 {
		return Source{}, fmt.Errorf("%w: expected owner/repo", ErrInvalidSource)
	}
	src.Owner = parts[0]
	src.Repo = strings.TrimSuffix(parts[1], ".git")
	rest := parts[2:]

	switch host {
	case "skills.sh":
		if len(rest) > 0 {
			src.Skill = rest[0]
		}
		rest = nil
	case "github.com":
		if len(rest) >= 2 && (rest[0] == "tree" || rest[0] == "blob") {
			src.Ref = rest[1]
			rest = rest[2:]
			if n := len(rest); n > 0 && strings.EqualFold(rest[n-1], skillFilename) {
				rest = rest[:n-1]
			}
		} else if len(rest) > 0 {
			return Source{}, fmt.Errorf("%w: unsupported GitHub link; use the repository or a /tree/ link", ErrInvalidSource)
		}
	}
	src.Subpath = path.Clean(strings.Join(rest, "/"))
	if src.Subpath == "." {
		src.Subpath = ""
	}

	if !ghNamePattern.MatchString(src.Owner) || !ghNamePattern.MatchString(src.Repo) || src.Repo == "." || src.Repo == ".." {
		return Source{}, fmt.Errorf("%w: %q is not a GitHub owner/repo", ErrInvalidSource, src.Owner+"/"+src.Repo)
	}
	if src.Subpath == ".." || strings.HasPrefix(src.Subpath, "../") || strings.HasPrefix(src.Subpath, "/") {
		return Source{}, fmt.Errorf("%w: path escapes the repository", ErrInvalidSource)
	}
	if src.Ref != "" && (strings.Contains(src.Ref, "..") || strings.ContainsAny(src.Ref, " \\?#")) {
		return Source{}, fmt.Errorf("%w: invalid ref %q", ErrInvalidSource, src.Ref)
	}
	if src.Skill != "" && !ghNamePattern.MatchString(src.Skill) {
		return Source{}, fmt.Errorf("%w: invalid skill name %q", ErrInvalidSource, src.Skill)
	}
	return src, nil
}

// Fetcher downloads repository snapshots.
type Fetcher struct {
	Client *http.Client
	// CodeloadURL defaults to https://codeload.github.com; tests point it elsewhere.
	CodeloadURL string
}

// Fetch downloads and safely extracts src's repository at src.Ref (or the
// default branch) into a temp dir. It returns the repository root, the commit
// it resolved to (empty if the archive didn't say), and a cleanup func.
func (f Fetcher) Fetch(ctx context.Context, src Source) (root, commit string, cleanup func(), err error) {
	base := strings.TrimRight(f.CodeloadURL, "/")
	if base == "" {
		base = "https://codeload.github.com"
	}
	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	ref := src.Ref
	if ref == "" {
		ref = "HEAD"
	}

	endpoint := fmt.Sprintf("%s/%s/%s/tar.gz/%s", base, url.PathEscape(src.Owner), url.PathEscape(src.Repo), url.PathEscape(ref))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", nil, fmt.Errorf("%w: %v", ErrRemoteFetch, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", "", nil, fmt.Errorf("%w: github.com/%s/%s not found (private repositories aren't supported)", ErrRemoteFetch, src.Owner, src.Repo)
	case resp.StatusCode != http.StatusOK:
		return "", "", nil, fmt.Errorf("%w: GitHub answered %s", ErrRemoteFetch, resp.Status)
	}

	dir, err := os.MkdirTemp("", "murmur-skill-remote-*")
	if err != nil {
		return "", "", nil, err
	}
	clean := func() { _ = os.RemoveAll(dir) }
	commit, err = extractTarGzSafe(resp.Body, dir)
	if err != nil {
		clean()
		return "", "", nil, err
	}
	return dir, commit, clean, nil
}

// extractTarGzSafe writes a GitHub archive into dest, dropping its single
// top-level folder. Links, devices and paths that escape dest are refused or
// skipped; size and file count are capped. The commit comes from the pax
// global header that git-archive writes.
func extractTarGzSafe(r io.Reader, dest string) (commit string, err error) {
	gz, err := gzip.NewReader(io.LimitReader(r, maxRemoteBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: not a gzip archive: %v", ErrInvalidArchive, err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	absDest, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	var total int64
	files := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return commit, nil
		}
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrInvalidArchive, err)
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			if c := hdr.PAXRecords["comment"]; shaPattern.MatchString(c) {
				commit = c
			}
			continue
		}

		name := hdr.Name
		if strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') || strings.HasPrefix(name, "/") {
			return "", fmt.Errorf("%w: unsafe entry path %q", ErrPathEscape, name)
		}
		// Drop the "repo-<ref>/" folder every GitHub archive wraps itself in.
		_, rel, _ := strings.Cut(strings.TrimPrefix(name, "./"), "/")
		rel = path.Clean(rel)
		if rel == "." || rel == "" {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return "", fmt.Errorf("%w: traversal entry path %q", ErrPathEscape, name)
		}
		target := filepath.Join(absDest, filepath.FromSlash(rel))
		if !isWithinDir(absDest, target) {
			return "", fmt.Errorf("%w: entry %q escapes destination", ErrPathEscape, name)
		}
		if slices.Contains(strings.Split(rel, "/"), ".git") {
			continue
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
		case tar.TypeReg:
			files++
			if files > maxRemoteFiles {
				return "", fmt.Errorf("%w: repository has more than %d files", ErrInvalidArchive, maxRemoteFiles)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return "", err
			}
			mode := os.FileMode(0o644)
			if hdr.Mode&0o111 != 0 {
				mode = 0o755
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return "", err
			}
			n, copyErr := io.Copy(out, io.LimitReader(tr, maxRemoteBytes-total+1))
			closeErr := out.Close()
			if copyErr != nil {
				return "", fmt.Errorf("%w: %v", ErrInvalidArchive, copyErr)
			}
			if closeErr != nil {
				return "", closeErr
			}
			total += n
			if total > maxRemoteBytes {
				return "", fmt.Errorf("%w: repository is larger than %d MB", ErrInvalidArchive, maxRemoteBytes>>20)
			}
		default:
			// Symlinks and other special files are skipped: a skill must not
			// point outside its own folder.
		}
	}
}

// Candidate is one skill found in a fetched repository.
type Candidate struct {
	// RelPath is the skill folder relative to the repository root ("" for a
	// repository that is itself a skill), with forward slashes.
	RelPath string         `json:"relPath"`
	Preview InstallPreview `json:"preview"`
	// Error explains why this folder can't be installed; Preview is then partial.
	Error string `json:"error,omitempty"`
}

// Discover lists the skills under root/src.Subpath, keeping only src.Skill
// when it is set (matched against the skill's name or its folder's name).
func Discover(root string, src Source) ([]Candidate, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(absRoot, filepath.FromSlash(src.Subpath))
	if !isWithinDir(absRoot, base) && base != absRoot {
		return nil, fmt.Errorf("%w: path escapes the repository", ErrInvalidSource)
	}
	if st, err := os.Stat(base); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("%w: %s has no folder %q", ErrInvalidSource, src.Owner+"/"+src.Repo, src.Subpath)
	}

	var dirs []string
	if st, err := os.Stat(filepath.Join(base, skillFilename)); err == nil && !st.IsDir() {
		dirs = []string{base}
	} else {
		dirs = scanSourceDir(base)
	}

	var out []Candidate
	for _, dir := range dirs {
		rel, err := filepath.Rel(absRoot, dir)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			rel = ""
		}
		c := Candidate{RelPath: rel}
		preview, perr := PreviewInstall(dir)
		if perr != nil {
			c.Error = perr.Error()
			c.Preview.Skill.Name = domain.SkillName(filepath.Base(dir))
		} else {
			c.Preview = preview
		}
		if src.Skill != "" && string(c.Preview.Skill.Name) != src.Skill && filepath.Base(dir) != src.Skill {
			continue
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		if src.Skill != "" {
			return nil, fmt.Errorf("%w: no skill named %q in %s", ErrInvalidSkill, src.Skill, src.Owner+"/"+src.Repo)
		}
		return nil, fmt.Errorf("%w: no %s found in %s", ErrInvalidSkill, skillFilename, src.String())
	}
	return out, nil
}

// InstallFromRepo installs the skill at relPath inside a fetched repository
// root, refusing paths that leave the repository.
func InstallFromRepo(root, relPath, installedRoot string, origin domain.SkillOrigin) (domain.Skill, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return domain.Skill{}, err
	}
	dir := filepath.Join(absRoot, filepath.FromSlash(relPath))
	if dir != absRoot && !isWithinDir(absRoot, dir) {
		return domain.Skill{}, fmt.Errorf("%w: %q leaves the repository", ErrPathEscape, relPath)
	}
	sk, err := Install(dir, installedRoot)
	if err != nil {
		return domain.Skill{}, err
	}
	if err := WriteOrigin(sk.Dir, origin); err != nil {
		return domain.Skill{}, fmt.Errorf("skills: record origin: %w", err)
	}
	sk.Origin = &origin
	return sk, nil
}

// SkillsShResult is one hit from the skills.sh directory.
type SkillsShResult struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Source   string `json:"source"`
	Installs int    `json:"installs"`
}

// SearchSkillsSh queries skills.sh's public search, the endpoint the
// official `skills` CLI uses. It is undocumented, so callers should treat
// failure as "search unavailable" rather than fatal.
func SearchSkillsSh(ctx context.Context, client *http.Client, baseURL, query string) ([]SkillsShResult, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return []SkillsShResult{}, nil
	}
	if baseURL == "" {
		baseURL = "https://skills.sh"
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/search?"+url.Values{"q": {q}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: skills.sh: %v", ErrRemoteFetch, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: skills.sh answered %s", ErrRemoteFetch, resp.Status)
	}
	var body struct {
		Skills []SkillsShResult `json:"skills"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: skills.sh: unexpected response: %v", ErrRemoteFetch, err)
	}
	out := body.Skills[:0]
	for _, r := range body.Skills {
		if _, err := ParseSource(r.Source); err == nil && r.Name != "" {
			out = append(out, r)
		}
	}
	if out == nil {
		out = []SkillsShResult{}
	}
	return out, nil
}
