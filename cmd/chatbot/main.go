package main

import (
	"log"

	appservice "github.com/IMCurie/ai-chatbot/app"
	"github.com/egoist/mygo"
)

const appVersion = "0.1.0-dev"

func main() {
	a := mygo.App
	// SetName must run first because it determines the user data directory.
	a.SetName("AI Chatbot")

	mygo.Bind(appservice.NewHealthService(appVersion))

	a.WhenReady(func() {
		a.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "File", Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleClose},
			}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleViewMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		openMainWindow()
	})

	a.OnWindowAllClosed(func() {})
	a.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			openMainWindow()
		}
	})

	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}

func openMainWindow() {
	mygo.NewWindow(mygo.WindowOptions{
		Title:           "AI Chatbot",
		Width:           1120,
		Height:          760,
		MinWidth:        720,
		MinHeight:       520,
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  44,
		BackgroundColor: "light-dark(#ffffff, #1c1c1e)",
		URL:             "/",
	})
}
