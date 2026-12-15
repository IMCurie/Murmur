package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSource(t *testing.T) {
	cases := []struct {
		in   string
		want Source
	}{
		{"vercel-labs/agent-skills", Source{Owner: "vercel-labs", Repo: "agent-skills"}},
		{"  vercel-labs/agent-skills@vercel-react-best-practices ", Source{Owner: "vercel-labs", Repo: "agent-skills", Skill: "vercel-react-best-practices"}},
		{"anthropics/skills/skills/pdf", Source{Owner: "anthropics", Repo: "skills", Subpath: "skills/pdf"}},
		{"npx skills add owner/repo", Source{Owner: "owner", Repo: "repo"}},
		{"https://github.com/owner/repo.git", Source{Owner: "owner", Repo: "repo"}},
		{"github.com/owner/repo/tree/main/skills/x", Source{Owner: "owner", Repo: "repo", Ref: "main", Subpath: "skills/x"}},
		{"https://github.com/owner/repo/blob/v1.2/skills/x/SKILL.md", Source{Owner: "owner", Repo: "repo", Ref: "v1.2", Subpath: "skills/x"}},
		{"https://skills.sh/vercel-labs/agent-skills/vercel-react-best-practices", Source{Owner: "vercel-labs", Repo: "agent-skills", Skill: "vercel-react-best-practices"}},
		{"https://www.skills.sh/owner/repo", Source{Owner: "owner", Repo: "repo"}},
	}
	for _, tc := range cases {
		got, err := ParseSource(tc.in)
		if err != nil {
			t.Errorf("ParseSource(%q) error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseSource(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}

	for _, bad := range []string{
		"",
		"just-a-name",
		"https://gitlab.com/owner/repo",
		"https://github.com/owner/repo/issues/1",
		"owner/repo/../../etc",
		"own er/repo",
		"owner/repo@bad skill",
		"github.com/owner/repo/tree/a..b/x",
	} {
		if _, err := ParseSource(bad); !errors.Is(err, ErrInvalidSource) {
			t.Errorf("ParseSource(%q) err = %v, want ErrInvalidSource", bad, err)
		}
	}

	src := Source{Owner: "o", Repo: "r", Subpath: "skills/x"}
	if got := src.WebURL(); got != "https://github.com/o/r/tree/HEAD/skills/x" {
		t.Errorf("WebURL = %q", got)
	}
	if got := (Source{Owner: "o", Repo: "r", Skill: "x"}).String(); got != "o/r@x" {
		t.Errorf("String = %q", got)
	}
}

type tarEntry struct {
	name, body, link string
	typ              byte
	mode             int64
}

const testCommit = "18e8440f8e9eebe072fe1617bf19af957e942a97"

func buildTarGz(t *testing.T, commit string, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if commit != "" {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": commit}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link}
		if hdr.Typeflag == 0 {
			hdr.Typeflag = tar.TypeReg
		}
		if hdr.Mode == 0 {
			hdr.Mode = 0o644
		}
		if hdr.Typeflag == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func skillMD(name string) string {
	return "---\nname: " + name + "\ndescription: Does " + name + " things.\n---\nBody.\n"
}

func TestFetchDiscoverAndPin(t *testing.T) {
	archive := buildTarGz(t, testCommit, []tarEntry{
		{name: "repo-HEAD/", typ: tar.TypeDir},
		{name: "repo-HEAD/README.md", body: "# repo"},
		{name: "repo-HEAD/skills/alpha/SKILL.md", body: skillMD("alpha")},
		{name: "repo-HEAD/skills/alpha/scripts/run.sh", body: "#!/bin/sh\necho hi\n", mode: 0o755},
		{name: "repo-HEAD/skills/beta-dir/SKILL.md", body: skillMD("vendor-beta")},
		{name: "repo-HEAD/skills/broken/SKILL.md", body: "no frontmatter"},
		{name: "repo-HEAD/skills/alpha/link", typ: tar.TypeSymlink, link: "../../../../etc/passwd"},
		{name: "repo-HEAD/.git/config", body: "x"},
	})
	var gotPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.Path)
		if r.Header.Get("User-Agent") != "Murmur" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		if strings.Contains(r.URL.Path, "/missing/") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(archive)
	}))
	defer srv.Close()
	f := Fetcher{Client: srv.Client(), CodeloadURL: srv.URL}
	ctx := context.Background()

	root, commit, cleanup, err := f.Fetch(ctx, Source{Owner: "o", Repo: "repo"})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer cleanup()
	if commit != testCommit {
		t.Fatalf("commit = %q", commit)
	}
	if gotPaths[0] != "/o/repo/tar.gz/HEAD" {
		t.Fatalf("requested %q", gotPaths[0])
	}
	if _, err := os.Lstat(filepath.Join(root, "skills", "alpha", "link")); !os.IsNotExist(err) {
		t.Fatalf("symlink should be skipped, lstat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatalf(".git should be skipped")
	}
	if st, err := os.Stat(filepath.Join(root, "skills", "alpha", "scripts", "run.sh")); err != nil || st.Mode().Perm()&0o100 == 0 {
		t.Fatalf("script should stay executable: %v %v", st, err)
	}

	all, err := Discover(root, Source{Owner: "o", Repo: "repo"})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	byPath := map[string]Candidate{}
	for _, c := range all {
		byPath[c.RelPath] = c
	}
	if len(all) != 3 || byPath["skills/alpha"].Preview.Skill.Name != "alpha" || !byPath["skills/alpha"].Preview.HasScripts {
		t.Fatalf("candidates = %+v", all)
	}
	if byPath["skills/broken"].Error == "" {
		t.Fatalf("broken skill should carry an error: %+v", byPath["skills/broken"])
	}

	// Filter by skill name, or by folder name when they differ.
	for _, filter := range []string{"vendor-beta", "beta-dir"} {
		one, err := Discover(root, Source{Owner: "o", Repo: "repo", Skill: filter})
		if err != nil || len(one) != 1 || one[0].RelPath != "skills/beta-dir" {
			t.Fatalf("filter %q = %+v, %v", filter, one, err)
		}
	}
	sub, err := Discover(root, Source{Owner: "o", Repo: "repo", Subpath: "skills/alpha"})
	if err != nil || len(sub) != 1 || sub[0].RelPath != "skills/alpha" {
		t.Fatalf("subpath = %+v, %v", sub, err)
	}
	if _, err := Discover(root, Source{Owner: "o", Repo: "repo", Skill: "nope"}); !errors.Is(err, ErrInvalidSkill) {
		t.Fatalf("missing skill err = %v", err)
	}
	if _, err := Discover(root, Source{Owner: "o", Repo: "repo", Subpath: "no/such"}); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("missing subpath err = %v", err)
	}

	// Installing re-fetches the commit that was previewed.
	if _, _, c2, err := f.Fetch(ctx, Source{Owner: "o", Repo: "repo", Ref: commit}); err != nil {
		t.Fatalf("pinned fetch: %v", err)
	} else {
		c2()
	}
	if last := gotPaths[len(gotPaths)-1]; last != "/o/repo/tar.gz/"+testCommit {
		t.Fatalf("pinned request = %q", last)
	}

	if _, _, _, err := f.Fetch(ctx, Source{Owner: "o", Repo: "missing"}); !errors.Is(err, ErrRemoteFetch) || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("404 err = %v", err)
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	for name, entries := range map[string][]tarEntry{
		"dotdot":   {{name: "repo-HEAD/../../evil.txt", body: "x"}},
		"absolute": {{name: "/etc/evil", body: "x"}},
	} {
		dir := t.TempDir()
		_, err := extractTarGzSafe(bytes.NewReader(buildTarGz(t, "", entries)), dir)
		if !errors.Is(err, ErrPathEscape) {
			t.Errorf("%s: err = %v, want ErrPathEscape", name, err)
		}
	}
	if _, err := extractTarGzSafe(strings.NewReader("not gzip"), t.TempDir()); !errors.Is(err, ErrInvalidArchive) {
		t.Errorf("garbage err = %v", err)
	}
}

func TestSearchSkillsSh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/search" || r.URL.Query().Get("q") != "react native" {
			t.Errorf("request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"query":"react native","skills":[
			{"id":"vercel-labs/agent-skills/vercel-react-native-skills","source":"vercel-labs/agent-skills","skillId":"vercel-react-native-skills","name":"vercel-react-native-skills","installs":311616},
			{"id":"bad","source":"not a repo","name":"x","installs":1}
		]}`))
	}))
	defer srv.Close()

	got, err := SearchSkillsSh(context.Background(), srv.Client(), srv.URL, " react native ")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "vercel-react-native-skills" || got[0].Source != "vercel-labs/agent-skills" || got[0].Installs != 311616 {
		t.Fatalf("results = %+v", got)
	}
	if short, err := SearchSkillsSh(context.Background(), srv.Client(), srv.URL, "r"); err != nil || len(short) != 0 {
		t.Fatalf("short query = %+v, %v", short, err)
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer down.Close()
	if _, err := SearchSkillsSh(context.Background(), down.Client(), down.URL, "react"); !errors.Is(err, ErrRemoteFetch) {
		t.Fatalf("502 err = %v", err)
	}
}
