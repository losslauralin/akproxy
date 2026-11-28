package main

import (
	"bytes"
	"image/png"
	"log"
	"runtime"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// trayIconSize is the side of the single frame the tray publishes over D-Bus.
//
// A StatusNotifierItem carries one bitmap and the host scales it to its own
// panel: Noctalia's bar is 40px high at scale 0.95, so a 32px frame is drawn
// larger than it was and looks soft. There is no screen to ask for a scale
// here (app.Screen.GetAll() is empty while the tray is created), so the frame
// is sized for a large panel: 128x128, 65,536 ARGB bytes per frame.
const trayIconSize = 128

// statusNotifierWatcher is the D-Bus name every StatusNotifierItem host owns,
// whether it is Noctalia, waybar's tray module or KDE's own tray.
const statusNotifierWatcher = "org.kde.StatusNotifierWatcher"

// trayMenu is the tray icon's menu, kept so a language change can relabel it.
type trayMenu struct {
	show *application.MenuItem
	quit *application.MenuItem
}

// trayLifecycleAvailable reports whether hiding the window keeps the process
// reachable.
//
// Linux only: the close and minimise interception below relies on the GTK
// signals Wails reports as events.Linux.WindowDeleteEvent and
// Common.WindowMinimise. Without a StatusNotifierWatcher on the session bus
// nobody draws the icon, so a hidden window could never be brought back; the
// desktop shell then keeps the close-to-quit behaviour.
func trayLifecycleAvailable(goos string, trayHost bool) bool {
	return goos == "linux" && trayHost
}

// trayLabels returns the tray menu labels for the renderer language.
func trayLabels(english bool) (show, quit string) {
	if english {
		return "Show main window", "Quit akproxy"
	}
	return "显示主窗口", "退出 akproxy"
}

// setLanguage relabels the menu; a nil menu means the session has no tray.
func (t *trayMenu) setLanguage(english bool) {
	if t == nil {
		return
	}
	show, quit := trayLabels(english)
	t.show.SetLabel(show)
	t.quit.SetLabel(quit)
}

// trayIcon shrinks the application icon to the frame the tray publishes, so the
// IconPixmap over D-Bus stays 128x128 instead of the 1024x1024 source.
func trayIcon(pngBytes []byte) []byte {
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return pngBytes
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaleNRGBA(toNRGBA(src), trayIconSize, trayIconSize)); err != nil {
		return pngBytes
	}
	return buf.Bytes()
}

// installTrayLifecycle gives the app a tray icon, treats closing and minimising
// the main window as "hide into the tray", and returns the menu so a language
// change can reach it. It returns false and installs nothing when the window
// must keep closing the application.
func installTrayLifecycle(app *application.App, window *application.WebviewWindow, english bool) (*trayMenu, bool) {
	host := false
	if runtime.GOOS == "linux" {
		host = hasStatusNotifierHost()
		if !host {
			log.Print("akproxy: no StatusNotifierWatcher on the session bus; closing the window still quits")
		}
	}
	if !trayLifecycleAvailable(runtime.GOOS, host) {
		return nil, false
	}

	show, quit := trayLabels(english)
	items := application.NewMenu()
	menu := &trayMenu{}
	menu.show = items.Add(show)
	menu.show.OnClick(func(*application.Context) {
		showMainWindow(window)
	})
	items.AddSeparator()
	menu.quit = items.Add(quit)
	menu.quit.OnClick(func(*application.Context) {
		app.Quit()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon(appIcon))
	tray.SetLabel("akproxy")
	tray.SetMenu(items)
	// A StatusNotifierItem without a window attached gets a plain left click, so
	// the icon shows the window instead of toggling it.
	tray.OnClick(func() {
		showMainWindow(window)
	})
	interceptWindowClose(window)
	return menu, true
}

// hasStatusNotifierHost reports whether a system tray host owns the
// StatusNotifierWatcher name on the session bus.
func hasStatusNotifierHost() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	call := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, statusNotifierWatcher)
	if call.Err != nil {
		return false
	}
	owner, ok := call.Body[0].(bool)
	return ok && owner
}

// interceptWindowClose keeps the window alive when the user closes or minimises
// it, and hides it instead.
//
// Replacing the window's default close listener does not work: Wails closes the
// window from a listener it registers when it creates the window. A hook runs
// before the listeners and Cancel() stops them, so the GTK window survives; the
// Linux close-request handler already returns TRUE and never destroys it itself.
func interceptWindowClose(window *application.WebviewWindow) {
	window.RegisterHook(events.Linux.WindowDeleteEvent, func(event *application.WindowEvent) {
		event.Cancel()
		hideMainWindow(window)
	})
	// The compositor has already minimised the surface when this fires; hiding
	// it takes the window off the task bar entirely.
	window.RegisterHook(events.Common.WindowMinimise, func(event *application.WindowEvent) {
		event.Cancel()
		hideMainWindow(window)
	})
}

// showMainWindow brings the window back from the tray: show it, drop the
// minimised state the compositor may still report, then raise and focus it.
func showMainWindow(window *application.WebviewWindow) {
	window.Show()
	window.Restore()
	window.Focus()
}

// hideMainWindow takes the window off the screen while the process keeps running.
func hideMainWindow(window *application.WebviewWindow) {
	window.Hide()
}
