package app

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMigrateLegacyDataDirMovesEverythingOnce(t *testing.T) {
	for _, suffix := range []string{"", " Dev"} {
		t.Run("suffix="+suffix, func(t *testing.T) {
			root := t.TempDir()
			legacy := filepath.Join(root, legacyAppName+suffix)
			dir := filepath.Join(root, AppName+suffix)
			write(t, filepath.Join(legacy, dbFileName), "db")
			write(t, filepath.Join(legacy, dbFileName+"-wal"), "wal")
			write(t, filepath.Join(legacy, "attachments", "a.png"), "png")
			if err := os.MkdirAll(dir, 0o755); err != nil { // MyGo creates it on first use
				t.Fatal(err)
			}

			if err := migrateLegacyDataDir(dir); err != nil {
				t.Fatal(err)
			}
			if got := read(t, filepath.Join(dir, dbFileName)); got != "db" {
				t.Fatalf("db = %q", got)
			}
			if got := read(t, filepath.Join(dir, "attachments", "a.png")); got != "png" {
				t.Fatalf("attachment = %q", got)
			}
			if exists(legacy) {
				t.Fatal("legacy dir should be removed once empty")
			}

			write(t, filepath.Join(dir, dbFileName), "newer")
			if err := migrateLegacyDataDir(dir); err != nil {
				t.Fatal(err)
			}
			if got := read(t, filepath.Join(dir, dbFileName)); got != "newer" {
				t.Fatalf("second run changed the db: %q", got)
			}
		})
	}
}

func TestMigrateLegacyDataDirKeepsExistingData(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, legacyAppName)
	dir := filepath.Join(root, AppName)
	write(t, filepath.Join(legacy, dbFileName), "old")
	write(t, filepath.Join(dir, dbFileName), "current")

	if err := migrateLegacyDataDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, dbFileName)); got != "current" {
		t.Fatalf("db = %q", got)
	}
	if got := read(t, filepath.Join(legacy, dbFileName)); got != "old" {
		t.Fatalf("legacy db = %q", got)
	}
}

func TestMigrateLegacyDataDirFinishesAPartialMove(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, legacyAppName)
	dir := filepath.Join(root, AppName)
	write(t, filepath.Join(legacy, dbFileName), "db")
	write(t, filepath.Join(dir, "attachments", "a.png"), "moved before a crash")

	if err := migrateLegacyDataDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, dbFileName)); got != "db" {
		t.Fatalf("db = %q", got)
	}
}
