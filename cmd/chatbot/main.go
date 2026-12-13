package main

import (
	"context"
	"log"
	"os"

	appservice "github.com/IMCurie/ai-chatbot/app"
	"github.com/egoist/mygo"
)

const appVersion = "0.1.0-dev"

func main() {
	a := mygo.App
	a.SetName(appservice.AppName)
	a.SetVersion(appVersion)

	if os.Getenv("MYGO_GENERATE") != "" {
		appservice.NewPlaceholderRuntime(appVersion).BindAll()
		if err := a.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	opts := appservice.RuntimeOptions{
		Version: appVersion,
	}
	if os.Getenv("CHATBOT_FIXTURE_MODE") == "1" {
		opts.AdapterFactory = appservice.FixtureAdapterFactory
	}

	rt, err := appservice.OpenRuntime(context.Background(), opts)
	if err != nil {
		log.Fatal(err)
	}
	rt.BindAll()

	desktop := appservice.NewDesktop(rt, appservice.DesktopOptions{})
	desktop.InstallLifecycleHooks()

	a.WhenReady(func() {
		_ = a.RegisterURLScheme("aichatbot")
		go func() {
			_ = rt.StartMCP(context.Background())
		}()
		_ = rt.StartSkillWatchers(context.Background())
		a.SetMenu(desktop.BuildMenu())
		desktop.EnsureMainWindow()
		go desktop.CheckForUpdates(context.Background())
	})

	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}
