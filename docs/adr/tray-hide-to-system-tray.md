# Linux 主窗口收进系统托盘

状态：已接受

## 背景

Wails v3.0.0-beta.24 在 Linux 上自带系统托盘实现（`pkg/application/systemtray_linux.go`）：通过 `dbus.SessionBus()` 导出 `/StatusNotifierItem` 和 `/StatusNotifierMenu`，向 `org.kde.StatusNotifierWatcher` 注册 `org.kde.StatusNotifierItem-<pid>-1`，图标以 `IconPixmap` 属性给出，菜单用 `com.canonical.dbusmenu` 描述。整条路径只走 D-Bus，不依赖 GTK 托盘控件，也不需要 AppIndicator 库。

关闭语义：GTK4 的 `close-request` 由 `handleCloseRequest` 接住并返回 TRUE（`linux_cgo.c`），GTK 自己不会销毁窗口；它只发出 `events.Linux.WindowDeleteEvent`。`DefaultWindowEventMapping` 把这个事件映射成 `Common.WindowClosing`（`pkg/events/defaults.go`），而 `NewWindow` 在创建窗口时注册的默认监听器无条件调用 `impl.close()` 并把窗口从 WindowManager 移除（`webview_window.go`）。所以只挂 `OnWindowEvent(WindowClosing)` 改不掉关闭语义。

钩子可以先于监听器运行：`RegisterHook` 注册的回调在监听器之前执行，`WindowEvent.Cancel()` 让 `HandleWindowEvent` 直接返回，任何监听器都不再运行（`webview_window.go`）。取消 `events.Linux.WindowDeleteEvent` 就能把窗口留在进程里。

最小化：GTK4 surface 的 `notify::state` 变成 `GDK_TOPLEVEL_STATE_MINIMIZED` 时，`handleSurfaceStateChanged` 发出 `Common.WindowMinimise`（`webview_window_linux.go`）。取消这个事件同样只影响监听器，窗口此刻已被合成器最小化，随后隐藏即可。

## 决定

1. 只接管 Linux。`installTrayLifecycle`（`tray.go`）用 `runtime.GOOS` 判断平台，非 Linux 直接返回 false；`main.go` 在返回 false 时保留原有的 `WindowClosing` → `app.Quit` 监听器。macOS 与 Windows 行为不变。用运行时判断而不是 `//go:build linux`，与 `menu.go` 的平台判定一致：两个分支都参与编译和 `go vet`，本机也能发现写坏的另一条。
2. 关闭：`RegisterHook(events.Linux.WindowDeleteEvent)` 取消事件并隐藏窗口。
3. 最小化：`RegisterHook(events.Common.WindowMinimise)` 取消事件并隐藏窗口。取消后前端收不到 `WindowMinimise`，渲染层没有用到它。
4. 唤回：`Show()` → `Restore()` → `Focus()`。先显示再解除最小化：隐藏时 surface 可能仍报告 `GDK_TOPLEVEL_STATE_MINIMIZED`，`Restore` 走 `present()`，由合成器还原并抬到前台。`app.go` 里登录成功后的 `presentMainWindow` 走同一条路径。
5. 退出：托盘菜单项调用 `app.Quit()`，与今天关闭窗口的退出路径相同：`ServiceShutdown` → `desktop.Shutdown()` 停服务、释放端口。
6. 图标：复用 `build/appicon.png`（`appIcon`，1024×1024），缩放成 128×128 再交给托盘。`setIcon` 内部仍用 `iconToPX` 解码 PNG，失败只记日志。

   帧尺寸取 128 而不是面板常用的 32：StatusNotifierItem 只带一帧，缩放由宿主做。实跑本机 Noctalia 的 bar（`thickness = 40`、`scale = 0.95`）把 32×32 放大到约 55px 显示，画面发糊。多帧或按面板缩放取图做不到：`app.Screen.GetAll()` 在托盘创建时和 `ApplicationStarted` 时都是空，`GDK_SCALE=2` 下实测仍是 32×32。所以直接把单帧提到 128×128（65,536 字节 ARGB）。参照 nix-config 里的 piliplus：包内只装一张 512×512 `hicolor` 图标，托盘帧交给宿主缩放，没有 16/24/32/48 多档，也没有 `@2x`。
7. 文案跟随界面语言：`App.SetPresentation` 里与「关于」项一起调用 `MenuItem.SetLabel`。Linux 上这会更新 dbusmenu 的 `label` 并发出 `LayoutUpdated`。
8. 没有托盘宿主就不接管：用 `org.freedesktop.DBus.NameHasOwner` 查 `org.kde.StatusNotifierWatcher`，只在宿主存在时创建托盘并接管关闭与最小化。这条分支让「托盘不可用」退回到今天的行为，而不是制造一个唤不回来的进程。

## 备选与后果

- 只在 `WindowClosing` 监听器里隐藏窗口：做不到，默认监听器无条件关窗。
- 禁用关闭按钮（`SetCloseButtonState(ButtonDisabled)`）：语义更保守，但用户失去关闭按钮，也没有实现「关闭收进托盘」。
- 托盘宿主探测放在每次点关闭时：可以在 waybar 重启后改变判断，但每次关闭都要发一次同步 D-Bus 调用，且状态与启动时的托盘注册不一致。只在启动时探测一次，后果写在失败边界里。
- 自己引 `fyne.io/systray` 或手写 SNI：beta.24 已经带 Linux 实现，不重复实现。
- 依赖变化：`github.com/godbus/dbus/v5` 从 indirect 变成 direct（版本仍是 v5.2.2）。它本来就被 Wails 的 Linux 托盘实现链接进二进制，没有新增模块，也没有新增系统库。
- Wayland 与 X11 没有区别：托盘走 D-Bus，与显示服务器无关；也没有 XEmbed/legacy tray 回退。
- 构建所需的系统库不变：`gtk4`、`webkitgtk_6_0`（`nix/devshell.nix`、`nix/package.nix`）。托盘不需要额外的 AppIndicator 或 libdbusmenu 库。

## 失败边界

- D-Bus 会话总线不可用：当作没有托盘宿主，不接管关闭与最小化。
- 图标解码失败：托盘仍注册，宿主用默认图标。
- 宿主不实现 `com.canonical.dbusmenu`：图标在，菜单出不来，窗口收进托盘后只能用重新启动的方式恢复。应用不实现替代菜单。
- 启动时没有宿主、之后才起：本次进程按「关闭即退出」运行，直到重启应用。

## 验证

- `go test .`：`trayLifecycleAvailable` 的平台与宿主判定、`trayLabels` 的语言文案、`trayIcon` 输出 128×128（65,536 字节 ARGB）的帧。
- `go vet ./...`、`go test ./...`。
- 本机实跑：`busctl --user list` 出现 `org.kde.StatusNotifierItem-<pid>-1`；`com.canonical.dbusmenu.GetLayout` 读出两项菜单文案；通过 `com.canonical.dbusmenu.Event` 触发「退出 akproxy」后进程结束、8317 释放。
- 需要用户在自己机器上点验的：点最小化、点关闭按钮后窗口消失，从托盘图标与菜单把窗口唤回。
