package app

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/egoist/mygo"
)

const (
	appDisplayName        = AppName
	notificationConvPref  = "conv:"
	oauthCallbackScheme   = "aichatbot"
	oauthCallbackHost     = "oauth"
	oauthCallbackPath     = "/callback"
	defaultDevFrontendURL = "http://localhost:5173"
)

type DesktopOptions struct {
	DevURL string
}

type Desktop struct {
	rt     *Runtime
	devURL string

	mu          sync.Mutex
	mainWin     *mygo.Window
	settingsWin *mygo.Window
}

func NewDesktop(rt *Runtime, opts DesktopOptions) *Desktop {
	devURL := strings.TrimSpace(opts.DevURL)
	if devURL == "" && mygo.IsDev() {
		devURL = strings.TrimSpace(os.Getenv("MYGO_DEV_URL"))
		if devURL == "" {
			devURL = defaultDevFrontendURL
		}
	}
	d := &Desktop{
		rt:     rt,
		devURL: devURL,
	}
	if rt != nil {
		rt.SetDesktopHooks(
			func() { d.EnsureSettingsWindow() },
			d.HandleRunState,
		)
	}
	return d
}

func (d *Desktop) EnsureMainWindow() *mygo.Window {
	d.mu.Lock()
	if d.mainWin != nil && !d.mainWin.IsDestroyed() {
		win := d.mainWin
		d.mu.Unlock()
		win.Show()
		win.Focus()
		return win
	}
	d.mu.Unlock()

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                appDisplayName,
		Width:                1180,
		Height:               780,
		MinWidth:             760,
		MinHeight:            540,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 15},
		TitleBarHeight:       44,
		Transparent:          true,
		Vibrancy:             mygo.VibrancySidebar,
		BackgroundColor:      "light-dark(#ffffff, #212121)",
		StateKey:             "main",
		URL:                  "/",
	})
	d.attachNavigationGuard(win)
	win.OnClosed(func() {
		d.mu.Lock()
		if d.mainWin == win {
			d.mainWin = nil
		}
		d.mu.Unlock()
	})

	d.mu.Lock()
	d.mainWin = win
	d.mu.Unlock()
	return win
}

func (d *Desktop) EnsureSettingsWindow() *mygo.Window {
	d.mu.Lock()
	if d.settingsWin != nil && !d.settingsWin.IsDestroyed() {
		win := d.settingsWin
		d.mu.Unlock()
		win.Show()
		win.Focus()
		return win
	}
	d.mu.Unlock()

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                "Settings",
		Width:                780,
		Height:               580,
		MinWidth:             640,
		MinHeight:            480,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 15},
		TitleBarHeight:       44,
		BackgroundColor:      "light-dark(#f9f9f9, #181818)",
		StateKey:             "settings",
		URL:                  "/settings",
	})
	d.attachNavigationGuard(win)
	win.OnClosed(func() {
		d.mu.Lock()
		if d.settingsWin == win {
			d.settingsWin = nil
		}
		d.mu.Unlock()
	})

	d.mu.Lock()
	d.settingsWin = win
	d.mu.Unlock()
	return win
}

func (d *Desktop) MainWindow() *mygo.Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mainWin != nil && d.mainWin.IsDestroyed() {
		d.mainWin = nil
	}
	return d.mainWin
}

func (d *Desktop) SettingsWindow() *mygo.Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.settingsWin != nil && d.settingsWin.IsDestroyed() {
		d.settingsWin = nil
	}
	return d.settingsWin
}

func (d *Desktop) BuildMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: appDisplayName,
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				mygo.Separator(),
				{
					ID:          "app.settings",
					Label:       "Settings…",
					Accelerator: "CmdOrCtrl+,",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.EnsureSettingsWindow()
					},
				},
				{
					ID:    "app.check-updates",
					Label: "Check for Updates…",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						go d.CheckForUpdates(context.Background())
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{
			Label: "File",
			Submenu: []*mygo.MenuItem{
				{
					ID:          "file.new-chat",
					Label:       "New Chat",
					Accelerator: "CmdOrCtrl+N",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.EnsureMainWindow()
						d.rt.broadcastUIAction(UIActionEvent{Action: "new-chat"})
					},
				},
				{
					ID:          "file.new-temporary-chat",
					Label:       "New Temporary Chat",
					Accelerator: "CmdOrCtrl+Shift+N",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.EnsureMainWindow()
						d.rt.broadcastUIAction(UIActionEvent{Action: "new-temporary-chat"})
					},
				},
				mygo.Separator(),
				{
					ID:          "file.export-chat",
					Label:       "Export Chat as Markdown…",
					Accelerator: "CmdOrCtrl+Shift+E",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.rt.broadcastUIAction(UIActionEvent{Action: "export-chat"})
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleClose},
			},
		},
		{Role: mygo.RoleEditMenu},
		{
			Label: "View",
			Submenu: []*mygo.MenuItem{
				{
					ID:          "view.command-palette",
					Label:       "Command Palette…",
					Accelerator: "CmdOrCtrl+K",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.EnsureMainWindow()
						d.rt.broadcastUIAction(UIActionEvent{Action: "command-palette"})
					},
				},
				mygo.Separator(),
				{
					ID:          "view.toggle-sidebar",
					Label:       "Toggle Sidebar",
					Accelerator: `CmdOrCtrl+\`,
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.rt.broadcastUIAction(UIActionEvent{Action: "toggle-sidebar"})
					},
				},
				{
					ID:          "view.toggle-artifact",
					Label:       "Toggle Artifact Panel",
					Accelerator: `CmdOrCtrl+Shift+\`,
					Click: func(*mygo.MenuItem, *mygo.Window) {
						d.rt.broadcastUIAction(UIActionEvent{Action: "toggle-artifact"})
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleReload},
				{Role: mygo.RoleForceReload},
				{Role: mygo.RoleToggleDevTools},
				mygo.Separator(),
				{Role: mygo.RoleResetZoom},
				{Role: mygo.RoleZoomIn},
				{Role: mygo.RoleZoomOut},
				mygo.Separator(),
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		{Role: mygo.RoleWindowMenu},
	})
}

func (d *Desktop) InstallLifecycleHooks() func() {
	offs := []func(){
		mygo.App.OnWindowAllClosed(func() {}),
		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if !hasVisibleWindows {
				d.EnsureMainWindow()
			}
		}),
		mygo.App.OnOpenURL(func(rawURL string) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = d.HandleOpenURL(ctx, rawURL)
			}()
		}),
		mygo.App.OnNotificationClick(func(id string) {
			d.HandleNotificationClick(id)
		}),
		mygo.App.OnQuit(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = d.rt.Close(ctx)
		}),
	}
	return func() {
		for _, off := range offs {
			if off != nil {
				off()
			}
		}
	}
}

func (d *Desktop) HandleOpenURL(ctx context.Context, rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("desktop: parse deep link: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, oauthCallbackScheme) {
		return nil
	}
	if !strings.EqualFold(parsed.Host, oauthCallbackHost) || parsed.Path != oauthCallbackPath {
		return nil
	}
	if d.rt == nil || d.rt.mcp == nil {
		return nil
	}
	_, err = d.rt.mcp.HandleOAuthCallback(ctx, rawURL)
	return err
}

func (d *Desktop) HandleRunState(convID domain.ConversationID, state domain.RunState) {
	if state != domain.RunComplete && state != domain.RunAwaitingApproval {
		return
	}
	win := d.MainWindow()
	if win != nil && win.IsVisible() && win.IsFocused() {
		return
	}

	title := appDisplayName
	if d.rt != nil && d.rt.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		conv, err := d.rt.store.GetConversation(ctx, convID)
		cancel()
		if err == nil && strings.TrimSpace(conv.Title) != "" {
			title = conv.Title
		}
	}

	body := "Response ready"
	if state == domain.RunAwaitingApproval {
		body = "Tool approval required"
	}

	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    notificationConvPref + string(convID),
		Title: title,
		Body:  body,
	})
	_ = n.Show()
}

func (d *Desktop) HandleNotificationClick(id string) {
	convID, ok := strings.CutPrefix(id, notificationConvPref)
	if !ok || strings.TrimSpace(convID) == "" {
		return
	}
	d.EnsureMainWindow()
	if d.rt != nil {
		d.rt.broadcastUIAction(UIActionEvent{
			Action:         "open-conversation",
			ConversationID: convID,
		})
	}
}

func (d *Desktop) CheckForUpdates(ctx context.Context) {
	if !mygo.Updater.Enabled() {
		return
	}
	update, err := mygo.Updater.Check(ctx)
	if err != nil || update == nil || strings.TrimSpace(update.Version) == "" {
		return
	}
	if d.rt != nil {
		d.rt.broadcastUpdateAvailable(update.Version)
	}
}

func (d *Desktop) attachNavigationGuard(win *mygo.Window) {
	page := win.Page()
	if page == nil {
		return
	}
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if IsAllowedNavigationURL(e.URL, d.devURL) {
			return
		}
		e.PreventDefault()
		if e.UserInitiated && isExternalHTTPURL(e.URL) && d.rt != nil {
			_ = d.rt.openExternal(e.URL)
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if req.UserInitiated && isExternalHTTPURL(req.URL) && d.rt != nil {
			_ = d.rt.openExternal(req.URL)
		}
		return nil
	})
	// A right-click must not offer the web view's page navigation: an app window has no
	// Back or Forward, and Reload would drop a reply mid-stream. Copy, Look Up, Translate,
	// spelling and Services stay. Reload stays in dev builds, where it is the dev loop.
	page.OnContextMenu(func(e *mygo.ContextMenuEvent) {
		e.Menu.Remove(mygo.ContextMenuBack, mygo.ContextMenuForward)
		if d.devURL == "" {
			e.Menu.Remove(mygo.ContextMenuReload)
		}
	})
}

func IsAllowedNavigationURL(rawURL string, devURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if strings.EqualFold(parsed.Scheme, "mygo") && strings.EqualFold(parsed.Host, "localhost") {
		return true
	}
	if strings.TrimSpace(devURL) != "" {
		devParsed, err := url.Parse(strings.TrimSpace(devURL))
		if err == nil &&
			(strings.EqualFold(devParsed.Scheme, "http") || strings.EqualFold(devParsed.Scheme, "https")) &&
			isLoopbackHostname(devParsed.Hostname()) &&
			strings.EqualFold(parsed.Scheme, devParsed.Scheme) &&
			strings.EqualFold(parsed.Host, devParsed.Host) {
			return true
		}
	}
	return false
}

func isExternalHTTPURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return (strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https")) && parsed.Host != ""
}

func isLoopbackHostname(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
