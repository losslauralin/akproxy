# 应用菜单只在 macOS 安装

状态：已接受

## 背景

桌面入口原来不分平台调用 `app.Menu.Set`，装上的是 macOS 全局菜单：`akproxy`（含「关于 akproxy」）、`Edit`、`Window`、`Help`。Wails v3 在 Linux 上没有全局菜单：`linuxApp.setApplicationMenu` 是空实现（`application_linux.go`）。但 `linuxWebviewWindow.run` 在窗口没有自己的菜单时回退到全局字段 `globalApplication.applicationMenu`（`webview_window_linux.go`），把它交给 `windowNew`，由 `create_menu_bar_from_model` 在 WebView 上方插入一条 `GtkPopoverMenuBar`（`linux_cgo.go`）。结果 Linux 窗口顶部多出一条 `akproxy / Edit / Window / Help` 横条，占掉 WebView 高度。

## 决定

- 应用菜单只在 `darwin` 安装。`installMenu` 在其它平台返回 nil 并且不调用 `app.Menu.Set`，窗口拿不到菜单，布局里不会建那一层。
- 菜单内容不变：「关于 akproxy」仍发 `app:about` 事件跳设置页的「关于」标签，其余由系统角色提供。
- 其它平台的「关于」入口是设置页最后一个标签（`frontend/src/features/pages.tsx`）。`App.SetPresentation` 已有 nil 判空，语言切换不会写空菜单项。
- 不用 GTK 主题隐藏那条菜单栏：GTK4 主题改不掉 `display`，只能换配色。

## 备选与后果

- 用 `//go:build darwin` 拆分文件更贴近平台边界，但 macOS 分支在本机不参与编译，改坏也发现不了。`runtime.GOOS` 判断让两条分支都被 `go build` 和 `go vet` 覆盖，代价是运行时分支而不是构建期分支。
- 在 Linux 上保留菜单但换成别的形态：Wails v3 只提供 `GtkPopoverMenuBar`（`LinuxMenuStyle` 的另一种形态是 `GtkHeaderBar`），两者都占窗口高度。
- 后果：Linux 上失去菜单里的 Quit、Hide 等系统项。关闭窗口仍走 `WindowClosing` 到 `app.Quit`（`main.go`）。文本编辑快捷键（Ctrl+C/V/X/A）由 WebKitGTK 自带，不经过菜单。
- `setApplicationMenu` 在 Linux 空实现、窗口又回退到全局菜单字段，是 Wails v3.0.0-beta.24 的行为。应用侧按平台不调用即可，不修改模块源码。

## 验证

- `go test .` 覆盖 `nativeMenuSupport` 的平台判定。
- Linux 侧需在真实窗口确认顶部没有菜单栏、WebView 占满窗口、Ctrl+C/V/X/A 在输入框有效、「关于」标签可达。
- macOS 侧需实机确认全局菜单仍在（本机无法验证）。
