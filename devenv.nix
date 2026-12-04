{
  pkgs,
  lib,
  config,
  inputs,
  ...
}:

{
  # Linux development environment for the GTK4/WebKitGTK desktop app.
  # macOS builds use Apple's clang instead (see AGENTS.md).
  #
  # The Wails v3 CLI is not packaged here; install it once with:
  #   go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.24
  # and put $HOME/go/bin (or $GOBIN) on PATH.

  # https://devenv.sh/packages/
  packages = with pkgs; [
    pkg-config
    go_1_26
    nodejs_24
    pnpm_10
    gtk4
    webkitgtk_6_0
  ];

  # https://devenv.sh/basics/
  env = {
    CGO_ENABLED = "1";
    # vendor/ is a design-skill submodule mountpoint, not a Go vendor tree.
    GOFLAGS = "-mod=mod";
  };

  # See full reference at https://devenv.sh/reference/options/
}
