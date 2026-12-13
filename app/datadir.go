package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AppName is the name users see. MyGo also names the data directory after it
// (~/Library/Application Support/<Name>), so it cannot change without moving
// that directory; see migrateLegacyDataDir.
const AppName = "Murmur"

// legacyAppName is the name the app shipped under before Murmur. The bundle
// identifier and URL scheme kept their old values, so Keychain items and OAuth
// callbacks need no migration; only the data directory does.
const legacyAppName = "AI Chatbot"

const dbFileName = "chatbot.db"

// migrateLegacyDataDir moves the data of the app's former name into dir, the
// user data directory, when dir holds no database yet. dir's suffix after
// AppName (" Dev" for `mygo dev`) picks the matching legacy directory.
//
// It never overwrites an entry and moves the database last, so a run that
// fails partway is finished by the next launch and a finished one is a no-op.
func migrateLegacyDataDir(dir string) error {
	base := filepath.Base(dir)
	if !strings.HasPrefix(base, AppName) {
		return nil
	}
	legacy := filepath.Join(filepath.Dir(dir), legacyAppName+strings.TrimPrefix(base, AppName))
	if exists(filepath.Join(dir, dbFileName)) || !exists(filepath.Join(legacy, dbFileName)) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("app: create data dir: %w", err)
	}
	entries, err := os.ReadDir(legacy)
	if err != nil {
		return fmt.Errorf("app: read legacy data dir: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Name() != dbFileName {
			names = append(names, e.Name())
		}
	}
	names = append(names, dbFileName)
	for _, name := range names {
		dst := filepath.Join(dir, name)
		if exists(dst) {
			continue
		}
		if err := os.Rename(filepath.Join(legacy, name), dst); err != nil {
			return fmt.Errorf("app: move %s from %s: %w", name, legacy, err)
		}
	}
	_ = os.Remove(legacy) // succeeds only once it is empty
	return nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
