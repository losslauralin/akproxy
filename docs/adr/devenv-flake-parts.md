# 包与开发环境分开：flake 只输出包，devenv.nix 独立管理开发环境

状态：已接受。取代本文件上一版「使用 devenv + flake-parts 管理 Linux 开发环境与标准 Flake 产物」。文件名沿用上一版以免破坏已有链接，但本方案不再使用 flake-parts。

## 背景

- 旧方案把 `inputs.devenv.flakeModule` 导入 `flake.nix`，`devShells.default` 由 `devenv.shells.default` 生成。
- 这份集成把开发环境的输入树绑到对外契约上：下游把本仓库当 flake input 时，整棵 devenv 输入树（`ghostty`、`nixd`、`crate2nix`、`rust-overlay`、`treefmt-nix` 等）会一起锁进下游的 `flake.lock`。改动前的 `flake.lock` 是 386 行 / 19 节点：devenv 链路 236 行、模板专属 input 47 行、重复 pin 的 nixpkgs 36 行，真正必需的是 `root` + `nixpkgs` + `nixpkgs-src` 三个节点。
- 开发环境本身只用了 devenv 的 `packages` 与 `env` 两个选项（原 `nix/devshell.nix` 全文 23 行），没有 `processes`、`tasks`、`languages`、`scripts`。
- 下游只消费 `packages` 与 `overlays`，不消费 `devShells`。把两者的生命周期绑在一起没有收益。

## 决定

1. **`flake.nix` 只依赖 nixpkgs**：唯一 input 是 `nixpkgs = github:cachix/devenv-nixpkgs/rolling`（与旧方案同源；本步不引入「换源之后 nixpkgs 有没有 `go_1_26`」这个新变量）。输出 `packages.<system>.akproxy`、`packages.<system>.default` 与 `overlays.default`；不输出 `devShells`，不导入 `inputs.devenv.flakeModule`，不再声明 `devenv-root`、`flake-parts`、`nix2container`、`mk-shell-bin` 四个 input，也不再声明 `devenv.cachix.org` 的 `nixConfig`。`systems` 仍为 `x86_64-linux` 与 `aarch64-linux`。
2. **开发环境搬到仓库根 `devenv.nix`**：先用 `devenv init` 生成官方骨架（`{ pkgs, lib, config, inputs, ... }:`），正文换成原 `nix/devshell.nix` 的 6 个包（`pkg-config`、`go_1_26`、`nodejs_24`、`pnpm_10`、`gtk4`、`webkitgtk_6_0`）与两个环境变量（`CGO_ENABLED=1`、`GOFLAGS=-mod=mod`）。不换大版本，不用 `languages.*` 模块，不引入 `processes`/`tasks`/`scripts`。删除 `nix/devshell.nix`。
3. **`devenv.yaml` 用 `selfflake` 跟随 `flake.lock` 的 nixpkgs**：`devenv init` 的官方模板只写 `inputs.nixpkgs.url`，这里改成 `selfflake.url = git+file:.`（本仓库）与 `nixpkgs.follows = selfflake/nixpkgs`，`devenv.lock` 由 `devenv update selfflake` 生成后入库。输入名不用 `root`：`devenv.lock` 里的 `root` 是 devenv 自己合成的根节点，重名有歧义。URL 用 `git+file:.` 而不是 `path:.`，否则未跟踪的 `.devenv/` 会被拷进 store。
4. **`.envrc` 用 devenv 官方 direnv 集成**：`eval "$(devenv direnvrc)"` 之后 `use devenv`（`devenv init` 2.4.0 不生成 `.envrc`，这一段来自 devenv 的 direnv 文档）。入口是 `devenv shell -- <cmd>`，或在 `direnv allow` 之后进目录自动加载。
5. **`.gitignore` 采用 `devenv init` 生成的段落**（`.devenv*`、`devenv.local.nix`、`devenv.local.yaml`、`.direnv`），保留仓库原有的构建产物与 Netlify 条目；官方模板里的 `.pre-commit-config.yaml` 没有照抄，因为本仓库没有使用 devenv 的 git-hooks。
6. **`nix/package.nix` 的构建逻辑不动**：`src = self`、前端两段构建、`subPackages = [ "." ]`、`postInstall` 另编 `akproxy-cli`、不注入 `main.version`，全部保持原样。

## 备选与后果

- **三种组合**：纯 `devenv.nix`（flake 完全不提供开发环境）／flake 与 devenv 分离（本决定）／devenv 嵌入 flake-parts（旧方案）。第一种也能进 shell，但对仓库外没有差别，而 `flake.nix` 里没有开发环境入口可读；选第二种的理由是它把「对外契约」与「本机开发便利」解耦，且 `devenv.nix` 仍是仓库根一份可读的文件。
- **保留 flake-parts 但自己写 `devShells.default`**：等于用 `mkShell` 重造 devenv 的 shell，还留着 flake-parts 这个额外 input；放弃。
- **代价一：`nix develop` 不再可用**。`flake.nix` 没有 `devShells`，`nix develop .` 会报缺少该属性。入口改为 `devenv shell -- <cmd>` 或 direnv；`AGENTS.md`、`build/README.md`、本文件的验证命令都已按新入口重写。
- **代价二：两把锁仍要两条命令更新**。`nixpkgs` 通过 `selfflake/nixpkgs` 跟随 `flake.lock` 之后，两边 rev 相等（见「验证」），版本漂移的问题消掉了；但 **每次 `nix flake update` 之后要再跑一次 `devenv update selfflake`**，否则 `devenv.lock` 里记的还是旧 rev，`devenv shell` 会用旧 nixpkgs。这是唯一的手工步骤。

## 失败边界

- **无网络 / 无二进制缓存**：首次 `devenv shell` 要拉 `cachix/devenv` 的模块与工具链闭包，`nix build` 要拉 `pnpmDeps`（`registry.npmmirror.com`）与 Go 模块；任一不可达即失败。
- **非 Linux 平台**：`systems` 只含 `x86_64-linux` 与 `aarch64-linux`，`meta.platforms` 仍是 `lib.platforms.linux`；macOS 继续走 Apple clang 与 `Taskfile.yml`，不纳入 Nix。
- **脏工作树**：`version` 仍取 `0-unstable-${self.shortRev or self.dirtyShortRev or "dirty"}`，不注入 Go 的 `main.version`（二进制内部版本仍是 `"dev"`，自替换更新逻辑因此跳过只读 `/nix/store` 产物）。
- **devenv shell 内的 `go vet` 范围**：devenv 默认不引入 C 编译器（`no-cc`），且仓库 `vendor/` 是非 Go 子模块挂载点，整仓 `go vet ./...` 会失败；静态检查限定 `./internal/... ./cmd/...`，完整 Linux 编译走 `nix build .#akproxy`。
- **`devenv.lock` 的 `selfflake` 节点随工作树状态变**：干净工作树时 `devenv shell` 把 `selfflake` 解析成 `"ref": "refs/heads/eta/task-59"`（当前分支）写进锁；工作树有未提交改动时只写 `{"type":"git","url":"file:."}`。所以入库的锁取干净树下的形态（带 ref）：提交之后再跑两次 `devenv shell`，`devenv.lock` 的 sha256 不变、`git status --porcelain` 为空。反过来，在脏树（比如刚跑完 `devenv update`）里取到的无 ref 形态会被下一次 shell 改写，别用那个形态提交。合并到 main 后第一次 `devenv shell` 会把 ref 从 `refs/heads/eta/task-59` 改成当时的分支（未实测），提交那一次改动即可。
- **`devenv init` 不能重复跑**：已有 `devenv.nix` 且非交互终端时它会拒绝覆盖（`already exists and differs from the template, but there is no terminal to confirm overwriting it`）。模板更新要手工对齐。

## 验证

- `nix flake metadata .`：inputs 只有 `nixpkgs → nixpkgs-src`；`flake.lock` 47 行、3 节点。
- `nix flake show .`：列出 `overlays.default` 与 `packages.{x86_64-linux,aarch64-linux}.{akproxy,default}`，没有 `devShells`；`x86_64-linux` 的两个包显示 `omitted due to use of import from derivation`（`devenv-nixpkgs/rolling` 的 IFD 行为，与改动前一致）。
- `nix build .#akproxy`：产出 `result/bin/akproxy`（65,346,728 字节）与 `result/bin/akproxy-cli`（31,832,736 字节），`ldd result/bin/akproxy | grep libgtk-4` 命中 `libgtk-4.so.1 => /nix/store/...-gtk4-4.22.4/lib/libgtk-4.so.1`。
- `devenv update selfflake`：只改 `devenv.lock` 的 `nixpkgs`、`nixpkgs-src` 并新增 `selfflake` 节点，`devenv` 节点不动（仍是 `a025877`）；没有触发 gtk4 / webkitgtk 的本地编译。
- 跟随之后 shell 与构建同源：`devenv shell -- sh -c 'go version; pnpm --version; pkg-config --modversion gtk4; pkg-config --modversion webkitgtk-6.0'` → `go version go1.26.10 linux/amd64`、`10.34.7`、`4.22.4`、`2.54.1`（gtk4 从 4.24.0 降到与 `nix build` 一致的 4.22.4，go 从 1.26.11 变成 1.26.10），`CGO=1`、`GOFLAGS=-mod=mod`。
