package app

import (
	"context"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/egoist/mygo/apptest"
)

func TestDesktopSingletonWindowsAndMenu(t *testing.T) {
	rt, _ := newTestRuntime(t, nil)
	desktop := NewDesktop(rt, DesktopOptions{})

	w1 := desktop.EnsureMainWindow()
	w2 := desktop.EnsureMainWindow()
	if w1 != w2 {
		t.Fatalf("EnsureMainWindow should reuse open window, got %p vs %p", w1, w2)
	}

	s1 := desktop.EnsureSettingsWindow()
	s2 := desktop.EnsureSettingsWindow()
	if s1 != s2 {
		t.Fatalf("EnsureSettingsWindow should reuse open window, got %p vs %p", s1, s2)
	}
	if err := rt.Settings.OpenSettingsWindow(); err != nil {
		t.Fatalf("OpenSettingsWindow: %v", err)
	}
	if len(apptest.Windows()) != 2 {
		t.Fatalf("expected exactly 2 windows (main + settings), got %d", len(apptest.Windows()))
	}

	s1.Close()
	s3 := desktop.EnsureSettingsWindow()
	if s3 == s1 || s3.IsDestroyed() {
		t.Fatalf("expected fresh settings window after close")
	}

	menu := desktop.BuildMenu()
	for _, id := range []string{"app.settings", "file.new-chat", "file.new-temporary-chat", "file.export-chat", "view.command-palette", "view.toggle-sidebar", "view.toggle-artifact"} {
		if menu.ItemByID(id) == nil {
			t.Fatalf("expected menu item %q to exist", id)
		}
	}
}

func TestIsAllowedNavigationURL(t *testing.T) {
	allowed := []struct {
		url    string
		devURL string
	}{
		{"mygo://localhost/", ""},
		{"mygo://localhost/settings", ""},
		{"http://localhost:5173/", "http://localhost:5173"},
		{"http://localhost:5173/settings", "http://localhost:5173"},
		{"http://127.0.0.1:5173/", "http://127.0.0.1:5173"},
	}
	for _, tc := range allowed {
		if !IsAllowedNavigationURL(tc.url, tc.devURL) {
			t.Errorf("IsAllowedNavigationURL(%q, %q) = false, want true", tc.url, tc.devURL)
		}
	}

	blocked := []struct {
		url    string
		devURL string
	}{
		{"", ""},
		{"https://evil.com", ""},
		{"https://evil.com", "http://localhost:5173"},
		{"http://localhost:5173/", ""},
		{"http://localhost:9999/", "http://localhost:5173"},
		{"file:///etc/passwd", ""},
		{"javascript:alert(1)", ""},
		{"data:text/html,<script>alert(1)</script>", ""},
		{"mygo://evil.com/", ""},
		{"https://evil.com/", "https://evil.com"},
	}
	for _, tc := range blocked {
		if IsAllowedNavigationURL(tc.url, tc.devURL) {
			t.Errorf("IsAllowedNavigationURL(%q, %q) = true, want false", tc.url, tc.devURL)
		}
	}
}

func TestDesktopBackgroundNotificationAndClickReopensWindow(t *testing.T) {
	rt, capture := newTestRuntime(t, nil)
	desktop := NewDesktop(rt, DesktopOptions{})
	cleanup := desktop.InstallLifecycleHooks()
	t.Cleanup(cleanup)

	convID := domain.NewConversationID()
	if _, err := rt.store.CreateConversation(context.Background(), domain.Conversation{
		ID:    convID,
		Title: "Quarterly Report",
	}); err != nil {
		t.Fatal(err)
	}

	desktop.HandleRunState(convID, domain.RunComplete)
	shown := apptest.Notifications()
	if len(shown) != 1 || shown[0].ID != "conv:"+string(convID) || shown[0].Title != "Quarterly Report" || shown[0].Body != "Response ready" {
		t.Fatalf("unexpected notifications after RunComplete: %+v", shown)
	}

	desktop.HandleRunState(convID, domain.RunAwaitingApproval)
	shown = apptest.Notifications()
	if len(shown) != 1 || shown[0].Body != "Tool approval required" {
		t.Fatalf("unexpected notifications after RunAwaitingApproval: %+v", shown)
	}

	apptest.ClickNotification("conv:" + string(convID))
	if desktop.MainWindow() == nil || desktop.MainWindow().IsDestroyed() {
		t.Fatalf("expected notification click to reopen main window")
	}
	actions := capture.snapshotUIActions()
	if len(actions) != 1 || actions[0].Action != "open-conversation" || actions[0].ConversationID != string(convID) {
		t.Fatalf("expected open-conversation ui.action, got %+v", actions)
	}
}
