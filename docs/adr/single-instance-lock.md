# Linux 单实例锁与窗口激活通道

状态：已接受

## 背景

akproxy 是 Wails v3 桌面应用，CLIProxyAPI 网关内嵌在桌面进程内（`internal/desktop/runtime.go`），没有独立的 systemd 或 launchd service 层。所有实例共享用户配置目录 `~/.config/akproxy/`（`config.yaml`、`app.json`、`presets.json`、`auths/`）以及默认监听端口 `127.0.0.1:8317`。

Linux 会话存在 `org.kde.StatusNotifierWatcher` 时，关闭或最小化窗口只会把窗口隐藏进系统托盘，进程与网关继续运行（见 `docs/adr/tray-hide-to-system-tray.md`）。此时用户再次点击桌面图标或从启动器启动 `akproxy`，会拉起第二个进程：

- 第二个进程进入 `NewRuntime` / `Ensure` 与热重载链路后，会与已有进程争用同一份 `config.yaml` 与 `auths/`。
- 第二个进程点击「启动」会与已有进程争用同一个监听端口（默认 8317）。
- 用户本意往往是把已经隐藏在托盘里的主窗口唤回前台，而不是再开一个窗口。

## 决定

1. **只在 Linux 启用**：在 `internal/desktop` 中用一处 `runtime.GOOS == "linux"` 判定（与 `tray.go` 的 `trayLifecycleAvailable` 风格一致）。macOS 和 Windows 提前返回、行为保持不变。底层 `flock` 系统调用通过 `//go:build linux` 与 `//go:build !linux` 极小文件隔离，确保非 Linux 平台无条件通过编译与 `go vet`。
2. **锁文件与 `flock` 语义**：在 `<Paths.Root>/instance.lock` 上以 `O_CREATE|O_RDWR`（权限 `0600`）打开文件并执行非阻塞排他锁 `flock(LOCK_EX | LOCK_NB)`。
   - 进程正常退出、异常崩溃或被 `SIGKILL` 终止时，内核自动释放锁，不留需要手工清理的 stale 状态。
   - 释放锁时只解锁并关闭文件描述符，**不删除 `instance.lock`**，避免经典「unlink + 重新创建不同 inode」的竞态。
3. **尽早获取，第二个实例绝不触碰配置与账号**：在根 `main.go` 入口最开始、`application.New`、`configureUpdates` 以及 `desktop.NewRuntime`（`Ensure`）之前获取锁。锁已被占用时，第二个实例不创建或写入 `config.yaml`、`app.json`、`presets.json`、`auths/`，也不执行 CLI 安装同步。
4. **激活通道选择 `<Paths.Root>/instance.sock`（Filesystem Unix Domain Socket）**：
   - 不依赖 D-Bus 会话总线，不新增第三方依赖，不新增 systemd 单元或独立常驻进程。
   - 仅由**已持有 `instance.lock` 排他锁**的首个实例先清理可能残留的旧 `instance.sock` 再 `net.Listen("unix", sockPath)`（权限 `0600`，位于 `0700` 的 `<Paths.Root>` 目录内，天然隔离其他本机用户）；退出时在持有锁的前提下先关闭监听、删除 `instance.sock`，最后才释放 `flock`。因此不存在删除活跃实例 socket 或残留 stale socket 阻塞新实例的问题。
   - 协议保持极简：第二个实例连接 socket 后发送 `activate\n`，等待首个实例回复 `ok\n`；连接失败（例如首个实例刚拿锁尚未完成 bind）时在 500 ms 内以 25 ms 间隔重试。
   - 首个实例收到激活请求后，在 `ApplicationStarted` 就绪后通过既有 `showMainWindow(window)`（`Show` + `Restore` + `Focus`，见 `tray.go`）把窗口唤回前台；若激活请求早于 `ApplicationStarted` 到达，则记录待处理标记并在窗口就绪后立即补调一次。
5. **第二个实例的退出码**：统一以退出码 **`0`** 退出。桌面环境启动器、快捷方式与脚本会将非零退出码视为启动失败或崩溃；用户再次点击应用图标唤回已有窗口属于正常交互，应返回 `0`（与 Wails `SingleInstanceOptions.ExitCode` 默认值一致）。
6. **开发多开环境变量**：设置 `AKPROXY_ALLOW_MULTIPLE=1`（或 `true`、`yes`，不区分大小写）时跳过单实例锁与激活 socket，允许开发调试期间同时运行多个实例，且不干扰已运行实例的锁与 socket。

## 备选与后果

- **Wails `application.Options.SingleInstance`**：其 Linux 实现（`pkg/application/single_instance_linux.go`）完全依赖 `dbus.ConnectSessionBus()` 抢占会话总线名字，且 `application.go` 在初始化失败时直接调用 `result.fatal(...)` 终止进程。在无会话总线 D-Bus 的极简桌面、容器或远程会话里会导致 akproxy 无法启动，故不采用。
- **PID 文件（`instance.pid` + `kill(pid, 0)`）**：进程崩溃后留下 stale pidfile，且在 PID 回绕或容器环境下可能误判其他无关进程；无法提供内核级的自动释放保证，故不采用。
- **纯 D-Bus 名字（自行实现 `RequestName`）**：同样在没有会话总线 D-Bus 时失效，不满足「不依赖 D-Bus」的要求。
- **抽象命名空间 Unix Socket（`@akproxy-...`）**：不受 `sun_path` 108 字节长度限制，但不受文件系统权限保护，需要额外通过 `SO_PEERCRED` 校验对端 UID，且作用域绑定网络命名空间而非配置目录。文件系统 Unix socket 放在 `0700` 的 `<Paths.Root>` 下更简单直接，权限语义清晰。
- **锁文件旁的命令文件 + `fsnotify` / 轮询**：实现额外文件监控与截断协议，且无法给第二个实例返回明确的送达确认（`ok\n`），不如 Unix socket 简洁可靠。
- **后果**：单用户 Linux 桌面上，无论是否有托盘宿主、无论窗口隐藏在托盘还是被其他窗口遮挡，再次启动 `akproxy` 都只会把已有窗口带到前台并立刻退出。命令行入口 `cmd/akproxy` 不走桌面 `main.go`，不受此锁影响。

## 失败边界

- **`flock` 返回非占用错误（如 `ENOLCK`、`EOPNOTSUPP`、`ENOSYS`）**：不中止启动；记录警告日志后降级为无单实例锁继续运行。即便此时起了第二个进程，网关启动前的端口归属校验仍会阻止假的「运行中」状态。
- **激活通道不可用**：
  - 首个实例绑定 `instance.sock` 失败（如 `XDG_CONFIG_HOME` 路径过长超过 Linux `sun_path` 108 字节限制，或底层文件系统不支持 Unix socket）：首个实例记录警告但**保留 `instance.lock`** 并继续运行，仍阻止双实例争用配置与端口。
  - 第二个实例在 500 ms 重试窗口内仍无法连接 `instance.sock`（首个实例未建出 socket、已卡死或跨主机共享家目录）：第二个实例记录警告后仍以退出码 `0` 退出，绝不继续启动第二个网关或写入配置。
- **家目录位于 NFS**：
  - NFSv4 或启用了 `lockd`/`rpc.statd` 的 NFSv3 上，`flock` 正常工作；若两台不同主机挂载同一份 NFS 家目录，第二台主机可能被第一台主机的锁挡住且本地连接 `instance.sock` 会返回 `ECONNREFUSED`，用户可通过 `AKPROXY_ALLOW_MULTIPLE=1` 或分别指定 `XDG_CONFIG_HOME` 避开。
  - `nolock` 挂载的 NFS 上，`flock` 仅在本机生效，单机多开防护正常。
  - 未启动 `lockd` 且未加 `nolock` 的 NFSv3 上，`flock` 返回 `ENOLCK`，按上述降级路径记录警告后允许启动。
- **只读家目录 / 只读配置目录（`EROFS`、`EACCES`）**：创建 `<Paths.Root>` 或打开 `instance.lock` 失败时，不因锁初始化直接崩溃；记录警告后进入常规启动流程，由后续配置读取/创建逻辑向用户呈现明确错误。

## 验证

- `CGO_ENABLED=0 GOFLAGS=-mod=mod go vet ./internal/... ./cmd/...`
- `CGO_ENABLED=0 GOFLAGS=-mod=mod go test ./internal/... ./cmd/... -count=1`：
  - 锁已被占用时第二次获取返回 `ErrAlreadyRunning` 并通过临时目录下的 `instance.sock` 触发已有实例的激活回调。
  - 首个实例释放锁后，再次获取成功并可继续激活。
  - 非 Linux 平台判定返回未启用且不触碰目录；设置 `AKPROXY_ALLOW_MULTIPLE=1` 时跳过锁。
  - 激活通道不可用时，第二个实例仍返回 `ErrAlreadyRunning` 并在超时内退出。
- 真机验证：在 Linux 桌面启动首个 `akproxy` 后最小化或关窗进托盘，再次运行 `akproxy`，已有窗口被拉回前台且第二个进程以退出码 `0` 退出。
