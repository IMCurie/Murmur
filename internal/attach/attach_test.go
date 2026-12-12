package attach_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/attach"
)

func openTestAttachStore(t *testing.T) *attach.Store {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "attachments")
	s, err := attach.New(dir)
	if err != nil {
		t.Fatalf("attach.New: %v", err)
	}
	return s
}

func TestPutBytesDeduplicationAndRead(t *testing.T) {
	ctx := context.Background()
	s := openTestAttachStore(t)

	payload := []byte("hello attachment store")
	wantSum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(wantSum[:])
	wantURL := attach.URLPrefix + wantHash

	part1, err := s.PutBytes(ctx, "notes.txt", "text/plain", payload)
	if err != nil {
		t.Fatalf("PutBytes 1: %v", err)
	}
	if part1.URL != wantURL || part1.Filename != "notes.txt" || part1.MediaType != "text/plain" {
		t.Fatalf("part1 = %+v, want url=%q filename=notes.txt mediaType=text/plain", part1, wantURL)
	}

	part2, err := s.PutBytes(ctx, "../../copy-of-notes.txt", "", payload)
	if err != nil {
		t.Fatalf("PutBytes 2: %v", err)
	}
	if part2.URL != wantURL {
		t.Fatalf("dedup URL = %q, want %q", part2.URL, wantURL)
	}
	if part2.Filename != "copy-of-notes.txt" {
		t.Fatalf("sanitized Filename = %q, want copy-of-notes.txt", part2.Filename)
	}
	if part2.MediaType != "text/plain" {
		t.Fatalf("auto-detected MediaType = %q, want text/plain", part2.MediaType)
	}

	entries, err := os.ReadDir(s.Dir())
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != wantHash {
		t.Fatalf("expected 1 deduplicated file %q in store dir, got %d entries", wantHash, len(entries))
	}

	path, err := s.Path(wantHash)
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	if path != filepath.Join(s.Dir(), wantHash) {
		t.Fatalf("Path = %q, want %q", path, filepath.Join(s.Dir(), wantHash))
	}

	got, err := s.Read(wantHash)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("Read = %q, want %q", got, payload)
	}
}

func TestPutFileAndDeduplication(t *testing.T) {
	ctx := context.Background()
	s := openTestAttachStore(t)

	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "report.pdf")
	content := []byte("%PDF-1.7\nhello world\n")
	if err := os.WriteFile(srcPath, content, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	part, err := s.PutFile(ctx, srcPath, "")
	if err != nil {
		t.Fatalf("PutFile: %v", err)
	}
	hash, err := attach.ParseURL(part.URL)
	if err != nil {
		t.Fatalf("ParseURL(%q): %v", part.URL, err)
	}
	if part.Filename != "report.pdf" || part.MediaType != "application/pdf" {
		t.Fatalf("PutFile part = %+v, want report.pdf / application/pdf", part)
	}

	part2, err := s.PutBytes(ctx, "same.pdf", "application/pdf", content)
	if err != nil {
		t.Fatalf("PutBytes matching file: %v", err)
	}
	if part2.URL != part.URL {
		t.Fatalf("PutFile and PutBytes URL mismatch: %q vs %q", part.URL, part2.URL)
	}

	data, err := s.Read(hash)
	if err != nil || !bytes.Equal(data, content) {
		t.Fatalf("Read(%s) = (%q, %v), want %q", hash, data, err, content)
	}

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.PutFile(cancelledCtx, srcPath, "application/pdf"); !errors.Is(err, context.Canceled) {
		t.Fatalf("PutFile cancelled err = %v, want context.Canceled", err)
	}
	if _, err := s.PutFile(ctx, srcDir, ""); err == nil {
		t.Fatal("PutFile on directory should fail")
	}
}

func TestParseURLAndPathTraversalRejection(t *testing.T) {
	s := openTestAttachStore(t)
	validHash := strings.Repeat("a", 64)

	got, err := attach.ParseURL(attach.URLPrefix + validHash)
	if err != nil || got != validHash {
		t.Fatalf("ParseURL valid = (%q, %v), want %q", got, err, validHash)
	}

	invalidURLs := []string{
		"",
		validHash,
		"file://" + validHash,
		"https://example.com/" + validHash,
		attach.URLPrefix + strings.Repeat("A", 64),
		attach.URLPrefix + strings.Repeat("a", 63),
		attach.URLPrefix + strings.Repeat("a", 65),
		attach.URLPrefix + strings.Repeat("g", 64),
		attach.URLPrefix + "../../../etc/passwd",
		attach.URLPrefix + validHash + "/../secret",
		attach.URLPrefix + validHash + "?raw=1",
		attach.URLPrefix + validHash + "#frag",
		attach.URLPrefix + validHash + "\x00",
	}
	for _, raw := range invalidURLs {
		if _, err := attach.ParseURL(raw); !errors.Is(err, attach.ErrInvalidURL) {
			t.Errorf("ParseURL(%q) err = %v, want ErrInvalidURL", raw, err)
		}
	}

	invalidHashes := []string{
		"",
		"../secret",
		"../../etc/passwd",
		strings.Repeat("A", 64),
		validHash + "/foo",
	}
	for _, h := range invalidHashes {
		if _, err := s.Path(h); !errors.Is(err, attach.ErrInvalidHash) {
			t.Errorf("Path(%q) err = %v, want ErrInvalidHash", h, err)
		}
		if _, err := s.Read(h); !errors.Is(err, attach.ErrInvalidHash) {
			t.Errorf("Read(%q) err = %v, want ErrInvalidHash", h, err)
		}
		if err := s.CloneInto(h, filepath.Join(t.TempDir(), "out")); !errors.Is(err, attach.ErrInvalidHash) {
			t.Errorf("CloneInto(%q) err = %v, want ErrInvalidHash", h, err)
		}
	}

	if _, err := s.Read(validHash); !errors.Is(err, attach.ErrNotFound) {
		t.Fatalf("Read missing hash err = %v, want ErrNotFound", err)
	}
}

func TestCloneInto(t *testing.T) {
	ctx := context.Background()
	s := openTestAttachStore(t)

	original := bytes.Repeat([]byte("apfs-clone-data-"), 512)
	part, err := s.PutBytes(ctx, "dataset.csv", "text/csv", original)
	if err != nil {
		t.Fatalf("PutBytes: %v", err)
	}
	hash, err := attach.ParseURL(part.URL)
	if err != nil {
		t.Fatalf("ParseURL: %v", err)
	}

	destPath := filepath.Join(t.TempDir(), "workspaces", "conv-1", "inputs", "dataset.csv")
	if err := s.CloneInto(hash, destPath); err != nil {
		t.Fatalf("CloneInto: %v", err)
	}

	cloned, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatalf("ReadFile cloned: %v", err)
	}
	if !bytes.Equal(cloned, original) {
		t.Fatal("cloned content does not match original")
	}

	if err := os.WriteFile(destPath, []byte("mutated in sandbox"), 0o600); err != nil {
		t.Fatalf("mutate cloned file: %v", err)
	}
	stillOriginal, err := s.Read(hash)
	if err != nil {
		t.Fatalf("Read original after mutating clone: %v", err)
	}
	if !bytes.Equal(stillOriginal, original) {
		t.Fatal("mutating cloned file corrupted attachment store blob")
	}

	if err := s.CloneInto(hash, destPath); err != nil {
		t.Fatalf("idempotent CloneInto overwrite: %v", err)
	}
	restored, err := os.ReadFile(destPath)
	if err != nil || !bytes.Equal(restored, original) {
		t.Fatalf("CloneInto overwrite did not restore content: err=%v", err)
	}

	missingHash := strings.Repeat("b", 64)
	if err := s.CloneInto(missingHash, destPath); !errors.Is(err, attach.ErrNotFound) {
		t.Fatalf("CloneInto missing hash err = %v, want ErrNotFound", err)
	}
}

func TestConcurrentPutBytes(t *testing.T) {
	ctx := context.Background()
	s := openTestAttachStore(t)

	payload := []byte("shared concurrent attachment payload")
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			part, err := s.PutBytes(ctx, "same.bin", "application/octet-stream", payload)
			if err != nil {
				errs <- err
				return
			}
			hash, err := attach.ParseURL(part.URL)
			if err != nil {
				errs <- err
				return
			}
			data, err := s.Read(hash)
			if err != nil {
				errs <- err
				return
			}
			if !bytes.Equal(data, payload) {
				errs <- errors.New("payload mismatch")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent PutBytes failed: %v", err)
	}
}
