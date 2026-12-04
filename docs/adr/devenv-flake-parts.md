# 使用 devenv + flake-parts 管理 Linux 开发环境与标准 Flake 产物

状态：已接受

## 背景

原有 Linux 开发环境只有一个独立的 `build/linux-devshell.nix`，通过 `import <nixpkgs> { }` 依赖宿主机通道：依赖版本不随仓库锁定，无法复现；也没有标准 flake 入口供下游 Nix/NixOS 仓库直接消费本仓库源码构建的 `akproxy` 桌面应用与 CLI。

同时，macOS 侧需要 Apple SDK 与 clang 工具链（`CC=/usr/bin/clang`、`CXX=/usr/bin/clang++`），不走 Nix。

## 决定

1. **按官方 `flake-parts` 结构建立仓库根 `flake.nix` 与 `flake.lock`**：
   - 使用 `devenv` 官方 `flake-parts` 模板的 inputs 与 `follows`（`devenv-root`、`nixpkgs` 指向 `github:cachix/devenv-nixpkgs/rolling`、`flake-parts`、`devenv`、`nix2container`、`mk-shell-bin`），并在 `nixConfig` 中声明 `devenv.cachix.org` 缓存配置。
   - `systems` 显式限定为 `x86_64-linux` 与 `aarch64-linux`，不将 `darwin` 纳入 Nix；macOS 继续沿用 Apple clang。
   - 仓库根新增官方模板 `.envrc`，并将 `.direnv/`、`.devenv/`、`.devenv.flake.nix`、`result`、`result-*` 加入 `.gitignore`，不提交运行时目录。
2. **Linux 开发环境迁入 `nix/devshell.nix`，删除 `build/linux-devshell.nix`**：
   - 按 devenv 官方指南（Import a devenv module），模块文件命名为 `nix/devshell.nix`（而非 `devenv.nix`），由 `perSystem.devenv.shells.default.imports` 引入并产出 `devShells.<system>.default`。
   - 保持与旧 shell 一致的工具大版本与环境变量：`pkg-config`、`go_1_26`、`nodejs_24`、`pnpm_10`、`gtk4`、`webkitgtk_6_0` 及 `CGO_ENABLED=1`；同时导出 `GOFLAGS=-mod=mod`（与 `Taskfile.yml` 一致），避免 `vendor/` 子模块目录触发 Go 默认 `-mod=vendor` 校验失败。
3. **由仓库自身源码构建标准 `packages` 与 `overlays.default`（`nix/package.nix`）**：
   - `perSystem.packages.akproxy`、`perSystem.packages.default` 与 `flake.overlays.default` 共享同一份 `nix/package.nix`，`src` 直接取 flake 自身的 `self`，不通过 `fetchFromGitHub` 二次拉取源码。
   - 前端作为 `passthru.frontend` 独立构建（`nodejs_24` + `pnpm_10` + `fetchPnpmDeps` / `pnpmConfigHook`），在 Go `preBuild` 阶段拷入 `frontend/dist`，满足 `main.go` 的 `//go:embed all:frontend/dist`。
   - Go 侧使用 `buildGo126Module`：
     - `postPatch` 删除 `vendor/`（仓库里的 `vendor/` 是 design-skill 子模块挂载点，不是 Go vendor 目录）。
     - `tags = [ "production" ]`、`subPackages = [ "." ]`、`ldflags = [ "-s" "-w" ]`、`preCheck` 导出 `HOME=$(mktemp -d)`。
     - 不注入 `main.version`，保留默认 `"dev"`，使面向 GitHub Release 的自替换更新逻辑跳过只读 `/nix/store` 产物。
     - `postInstall` 用 `-trimpath -ldflags "-s -w -buildid="` 单独构建 `./cmd/akproxy` 为 `$out/bin/akproxy-cli`（避免与根包同名覆盖，并避免 `checkPhase` 清除 `GOFLAGS` 中的 `-trimpath` 后残留 Go 工具链 store 引用），安装 `share/icons/hicolor/512x512/apps/akproxy.png` 图标并生成指向 store 绝对路径的 `share/applications/akproxy.desktop`，最后执行二进制存在性、`ldd | grep -q libgtk-4`、`grep -qx Exec=` 三项自检。

## 备选与后果

- **继续使用 `build/linux-devshell.nix`**：零额外输入，但无法锁定版本，也无法向外部仓库提供标准 `packages` / `overlays` 输出；放弃。
- **新增 inputs 与 `devenv-nixpkgs/rolling` 的代价**：
  - 依赖版本来源从宿主 `<nixpkgs>` 变为仓库内锁定的 `cachix/devenv-nixpkgs/rolling`，更新工具链需要更新 `flake.lock`（以及在依赖变动时同步 `pnpmDeps` / `vendorHash`）。
  - `devenv-nixpkgs/rolling` 通过补丁 derivation 产出 nixpkgs（IFD），因此 `nix flake show` 默认会在部分属性下提示 `omitted due to use of import from derivation`；评估构建本身不受影响。
  - `devenv-nixpkgs/rolling` 中默认 `pkgs.pnpm` 已推进至 12.x，与仓库前端锁文件及既有开发环境（10.x）不同，因此 `nix/devshell.nix` 与 `nix/package.nix` 显式选用 `pnpm_10` 维持大版本一致。
- **与下游自有 `nixpkgs` 组合**：
  - 推荐下游使用 `overlays.default` 将 `akproxy` 叠加到下游自己的 `pkgs`，使 GTK4、WebKitGTK、glibc 等运行时库与下游系统统一，避免引入两套依赖闭包；前提是下游 `nixpkgs` 需提供 `buildGo126Module`、`nodejs_24`、`pnpm_10`、`fetchPnpmDeps`（`fetcherVersion = 5`）、`pnpmConfigHook`、`gtk4`、`webkitgtk_6_0`。
  - 若下游 `nixpkgs` 较旧或不愿对齐版本，可直接消费 `packages.<system>.default`（或 `packages.<system>.akproxy`），以额外闭包体积换取与本仓 `flake.lock` 完全一致的构建环境。
  - 不建议下游盲目对本仓设置 `inputs.akproxy.inputs.nixpkgs.follows` 指向过旧的 nixpkgs，否则会触发上述构建依赖或 `fetchPnpmDeps` 版本不兼容。

## 失败边界

- **无网络 / 无二进制缓存**：首次拉取 flake inputs、未命中本地 store 的固定输出依赖（`pnpmDeps` 走 `registry.npmmirror.com`，`goModules` 走 Go 模块代理）或未缓存的系统库时构建失败。`nixConfig` 声明了 `devenv.cachix.org`，若调用方未传 `--accept-flake-config` 或未在系统级信任该缓存，Nix 会忽略该设置并回退到默认 substituter 或源码构建。
- **非 Linux 平台**：`systems` 仅含 `x86_64-linux` 与 `aarch64-linux`，`meta.platforms` 为 `lib.platforms.linux`。在 macOS 等非 Linux 平台上执行 `nix develop` / `nix build` 会因无匹配系统属性而失败；macOS 构建继续走 Apple clang 与 `Taskfile.yml`。
- **脏工作树时的 `version` 标识**：Nix derivation 的 `version` 取 `0-unstable-${self.shortRev or self.dirtyShortRev or "dirty"}`。工作区存在未提交改动时，store 路径名带 `-dirty`（无 Git 修订信息时回退为 `0-unstable-dirty`）。该版本号仅用于区分 Nix 产物，不注入 Go 的 `main.version`（二进制内部版本仍为 `"dev"`）。
- **devenv shell 内的 `go vet` 范围**：`devenv` shell 默认不引入 C 编译器（`no-cc`），且仓库 `vendor/` 含非 Go 子模块，因此在 shell 内执行 `go vet ./...` 会因缺少 `gcc`（根包依赖 Wails CGO）及 `vendor/` 目录而失败；纯 Go 静态检查应对 `./internal/... ./cmd/...` 执行，完整 Linux 编译与测试通过 `nix build .#akproxy` 完成。

## 验证

- `nix flake show` 列出 `packages.<system>.default`、`packages.<system>.akproxy`、`devShells.<system>.default`、`overlays.default`。
- `nix develop --no-pure-eval . -c sh -c 'go version; pnpm --version; pkg-config --modversion gtk4; echo CGO=$CGO_ENABLED'` 输出 Go 1.26.x、pnpm 10.x、GTK4 4.x、`CGO=1`。
- `nix build .#akproxy` 与 `nix build .` 产出 `result/bin/akproxy`、`result/bin/akproxy-cli`、512×512 hicolor 图标与 `result/share/applications/akproxy.desktop`，且通过 `ldd result/bin/akproxy | grep -q libgtk-4` 与 `grep -x "Exec=.*/bin/akproxy" result/share/applications/akproxy.desktop`。
- 在 devenv shell 内运行 `go vet ./internal/... ./cmd/...` 退出码为 0。
