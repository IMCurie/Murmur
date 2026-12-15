package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const remoteTestCommit = "0123456789abcdef0123456789abcdef01234567"

func remoteSkillArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": remoteTestCommit}}))
	for name, body := range map[string]string{
		"kit-HEAD/skills/pdf-tools/SKILL.md":   "---\nname: pdf-tools\ndescription: Work with PDFs.\n---\nBody.\n",
		"kit-HEAD/skills/pdf-tools/ref.md":     "notes",
		"kit-HEAD/skills/hello-skill/SKILL.md": "---\nname: hello-skill\ndescription: Says hi.\n---\nHi.\n",
	} {
		must(tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}))
		_, err := tw.Write([]byte(body))
		must(err)
	}
	must(tw.Close())
	must(gz.Close())
	return buf.Bytes()
}

func TestSkillServiceRemoteInstallPinsCommitAndRecordsOrigin(t *testing.T) {
	archive := remoteSkillArchive(t)
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/api/search" {
			_, _ = w.Write([]byte(`{"skills":[{"id":"acme/kit/pdf-tools","name":"pdf-tools","source":"acme/kit","installs":42}]}`))
			return
		}
		_, _ = w.Write(archive)
	}))
	defer srv.Close()

	rt, capture := newTestRuntime(t, func(o *RuntimeOptions) {
		o.HTTPClient = srv.Client()
		o.SkillsCodeloadURL = srv.URL
		o.SkillsSearchURL = srv.URL
	})
	ctx := context.Background()

	hits, err := rt.Skill.SearchSkillsSh(ctx, "pdf")
	if err != nil || len(hits) != 1 || hits[0].Source != "acme/kit" {
		t.Fatalf("SearchSkillsSh = %+v, %v", hits, err)
	}

	// Install hello-skill first so the preview flags it as already installed.
	preview, err := rt.Skill.PreviewRemote(ctx, "https://github.com/acme/kit")
	if err != nil {
		t.Fatalf("PreviewRemote: %v", err)
	}
	if preview.Source != "acme/kit" || preview.Commit != remoteTestCommit || len(preview.Candidates) != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	res, err := rt.Skill.InstallRemote(ctx, preview.Source, preview.Commit, []string{"skills/hello-skill"})
	if err != nil || len(res.Installed) != 1 {
		t.Fatalf("InstallRemote(hello) = %+v, %v", res, err)
	}

	preview, err = rt.Skill.PreviewRemote(ctx, "acme/kit@pdf-tools")
	if err != nil || len(preview.Candidates) != 1 || preview.Candidates[0].Installed {
		t.Fatalf("filtered preview = %+v, %v", preview, err)
	}
	again, err := rt.Skill.PreviewRemote(ctx, "acme/kit")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range again.Candidates {
		if want := c.RelPath == "skills/hello-skill"; c.Installed != want {
			t.Fatalf("candidate %s installed = %v, want %v", c.RelPath, c.Installed, want)
		}
	}

	before := capture.snapshotSkillsCount()
	res, err = rt.Skill.InstallRemote(ctx, "acme/kit", remoteTestCommit, []string{"skills/pdf-tools", "skills/hello-skill", "../../etc"})
	if err != nil {
		t.Fatalf("InstallRemote: %v", err)
	}
	if len(res.Installed) != 1 || res.Installed[0].Name != "pdf-tools" || len(res.Failed) != 2 {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains(res.Failed[0].Error, "already installed") {
		t.Fatalf("duplicate failure = %q", res.Failed[0].Error)
	}
	if capture.snapshotSkillsCount() <= before {
		t.Fatalf("expected skills.changed broadcast")
	}

	mu.Lock()
	last := paths[len(paths)-1]
	mu.Unlock()
	if last != "/acme/kit/tar.gz/"+remoteTestCommit {
		t.Fatalf("install fetched %q, want the previewed commit", last)
	}

	listed, err := rt.Skill.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, sk := range listed.Skills {
		if sk.Name != "pdf-tools" {
			continue
		}
		found = true
		if sk.Origin == nil || sk.Origin.Source != "acme/kit/skills/pdf-tools" || sk.Origin.Commit != remoteTestCommit ||
			sk.Origin.URL != "https://github.com/acme/kit/tree/"+remoteTestCommit+"/skills/pdf-tools" {
			t.Fatalf("origin = %+v", sk.Origin)
		}
		if _, err := os.Stat(filepath.Join(sk.Dir, "ref.md")); err != nil {
			t.Fatalf("skill files not copied: %v", err)
		}
	}
	if !found {
		t.Fatalf("pdf-tools not listed: %+v", listed.Skills)
	}

	if _, err := rt.Skill.InstallRemote(ctx, "acme/kit", remoteTestCommit, nil); err == nil {
		t.Fatalf("empty selection should fail")
	}
}
