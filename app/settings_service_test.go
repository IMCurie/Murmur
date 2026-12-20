package app

import (
	"context"
	"strings"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

func TestSettingsUpdateNormalizesAccentAndTellsEveryWindow(t *testing.T) {
	rt, capture := newTestRuntime(t, nil)
	ctx := context.Background()

	for _, tc := range []struct{ in, want string }{
		{" Blue ", "blue"},
		{"#3B82F6", "#3b82f6"},
		{"system", "system"},
		{"", ""},
	} {
		settings := domain.DefaultAppSettings()
		settings.Accent = tc.in
		res, err := rt.Settings.Update(ctx, UpdateSettingsInput{Settings: settings})
		if err != nil {
			t.Fatalf("Update(accent %q): %v", tc.in, err)
		}
		if res.Settings.Accent != tc.want {
			t.Fatalf("Update(accent %q) saved %q, want %q", tc.in, res.Settings.Accent, tc.want)
		}
		got, err := rt.Settings.Get(ctx)
		if err != nil || got.Settings.Accent != tc.want {
			t.Fatalf("Get after accent %q = %q, err = %v; want %q", tc.in, got.Settings.Accent, err, tc.want)
		}
	}
	if n := capture.snapshotSettingsCount(); n != 4 {
		t.Fatalf("settings.changed sent %d times for 4 saves, want 4", n)
	}

	for _, bad := range []string{"chartreuse", "#3b82f", "#3b82f6ff", "rgb(0,0,0)", "#gggggg"} {
		settings := domain.DefaultAppSettings()
		settings.Accent = bad
		if _, err := rt.Settings.Update(ctx, UpdateSettingsInput{Settings: settings}); err == nil || !strings.Contains(err.Error(), "accent") {
			t.Fatalf("Update(accent %q) err = %v, want an accent error", bad, err)
		}
	}
	if n := capture.snapshotSettingsCount(); n != 4 {
		t.Fatalf("a refused save sent settings.changed: %d events, want 4", n)
	}
	got, err := rt.Settings.Get(ctx)
	if err != nil || got.Settings.Accent != "" {
		t.Fatalf("a refused accent changed the saved one: %q, err = %v", got.Settings.Accent, err)
	}
}
