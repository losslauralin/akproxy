# Linux build shell for the GTK4/WebKitGTK desktop app.
#
#   nix-shell build/linux-devshell.nix --run 'wails3 task build VERSION=dev'
#
# macOS builds use Apple's clang instead (see AGENTS.md). The Wails v3 CLI is not
# packaged here; install it once with
#   go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.24
# and put $HOME/go/bin (or $GOBIN) on PATH. Taskfile.yml exports GOFLAGS=-mod=mod
# for the go builds it runs; vendor/ in this repo is a skill submodule, not a Go
# vendor tree.
{ pkgs ? import <nixpkgs> { } }:

if !pkgs.stdenv.hostPlatform.isLinux then
  throw "build/linux-devshell.nix is the Linux build shell; macOS builds use Apple's clang"

else
  pkgs.mkShell {
    nativeBuildInputs = with pkgs; [
      pkg-config
      go_1_26
      nodejs_24
      pnpm
    ];

    buildInputs = with pkgs; [
      gtk4
      webkitgtk_6_0
    ];

    shellHook = ''
      export CGO_ENABLED=1
    '';
  }
