package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// nativeMenuSupport reports whether the platform keeps the application menu
// outside the window.
//
// Wails v3 draws a GTK popover menu bar above the WebView on Linux whenever the
// window can see a menu: linuxWebviewWindow.run falls back to
// globalApplication.applicationMenu (webview_window_linux.go), sets w.gtkmenu
// from it, and windowNew prepends the bar with create_menu_bar_from_model
// (linux_cgo.go). MenuManager.Set assigns exactly that field, while
// linuxApp.setApplicationMenu is a no-op (application_linux.go), so on Linux
// the call installs no native menu and only adds the in-window bar.
// Only macOS owns a real global menu, so only macOS gets one.
func nativeMenuSupport(goos string) bool {
	return goos == "darwin"
}

// installMenu installs the global menu where the platform has one and returns
// the About item whose label follows the renderer language.
//
// A platform without a global menu installs nothing and returns nil; the About
// entry stays reachable as the 关于 tab of the in-app settings page, and
// App.SetPresentation skips the label update when the item is nil.
func installMenu(app *application.App, english bool) *application.MenuItem {
	if !nativeMenuSupport(runtime.GOOS) {
		return nil
	}
	menu, about := aboutToSettingsMenu(app, english)
	app.Menu.Set(menu)
	return about
}

// aboutToSettingsMenu builds the macOS application menu and routes its About
// item to the in-app settings tab.
func aboutToSettingsMenu(app *application.App, english bool) (*application.Menu, *application.MenuItem) {
	menu := application.NewMenu()
	appMenu := menu.AddSubmenu("akproxy")
	label := "关于 akproxy"
	if english {
		label = "About akproxy"
	}
	about := appMenu.Add(label)
	about.OnClick(func(*application.Context) {
		app.Event.Emit("app:about")
	})
	appMenu.AddSeparator()
	appMenu.AddRole(application.ServicesMenu)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.UnHide)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	menu.AddRole(application.HelpMenu)
	return menu, about
}
