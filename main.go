package main

import (
	"embed"
	"log"
	"os"

	"akproxy/internal/desktop"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func windowBackground(dark bool) application.RGBA {
	if dark {
		return application.NewRGB(15, 15, 15)
	}
	return application.NewRGB(255, 255, 255)
}

func main() {
	instanceLock, err := desktop.AcquireSingleInstance()
	if exit, msg := desktop.HandleSingleInstanceError(err); exit {
		if msg != "" {
			log.Print(msg)
		}
		os.Exit(0)
	} else if msg != "" {
		log.Print(msg)
	}
	if instanceLock != nil {
		defer func() { _ = instanceLock.Close() }()
	}

	service := NewApp()
	app := application.New(application.Options{
		Name:     "akproxy",
		Services: []application.Service{application.NewService(service)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	if instanceLock != nil {
		app.OnShutdown(func() {
			_ = instanceLock.Close()
		})
	}
	if err := configureUpdates(app); err != nil {
		log.Fatal(err)
	}
	prefs := scheduler.Status().Prefs
	service.aboutMenu = installMenu(app, prefs.Language == "en")
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                  "main",
		Title:                 "akproxy",
		Width:                 1120,
		Height:                760,
		DisableResize:         true,
		MaximiseButtonState:   application.ButtonDisabled,
		FullscreenButtonState: application.ButtonDisabled,
		Mac:                   application.MacWindow{CollectionBehavior: application.MacWindowCollectionBehaviorFullScreenNone},
		BackgroundColour:      windowBackground(darkForTheme(prefs.Theme, app.Env.IsDarkMode())),
		URL:                   "/",
	})
	// On Linux with a tray host, closing or minimising the window hides it and
	// the proxy keeps running; quitting moves to the tray menu. Everywhere else
	// the window closing still ends the process.
	tray, hideToTray := installTrayLifecycle(app, window, prefs.Language == "en")
	service.tray = tray
	if !hideToTray {
		window.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) { app.Quit() })
	}
	app.Event.OnApplicationEvent(events.Common.ThemeChanged, func(_ *application.ApplicationEvent) {
		window.SetBackgroundColour(windowBackground(darkForTheme(scheduler.Status().Prefs.Theme, app.Env.IsDarkMode())))
	})
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
		if instanceLock != nil {
			instanceLock.OnActivate(func() {
				showMainWindow(window)
			})
		}
		// The Dock caches bundle icons aggressively; set the icon at runtime so a
		// new build shows up without flushing the icon cache.
		icon := appIcon
		if app.Env.Info().OS == "darwin" {
			icon = dockIcon(appIcon)
		}
		app.SetIcon(icon)
		if version != "dev" {
			go func() {
				// The scheduler no-ops this when auto-check is off.
				scheduler.tick()
			}()
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func darkForTheme(theme string, systemDark bool) bool {
	return theme == "dark" || theme == "system" && systemDark
}
