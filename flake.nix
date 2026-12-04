{
  description = "Desktop UI and CLI for CLIProxyAPI";

  inputs = {
    devenv-root = {
      url = "file+file:///dev/null";
      flake = false;
    };
    nixpkgs.url = "github:cachix/devenv-nixpkgs/rolling";
    flake-parts.url = "github:hercules-ci/flake-parts";
    flake-parts.inputs.nixpkgs-lib.follows = "nixpkgs";
    devenv.url = "github:cachix/devenv";
    nix2container.url = "github:nlewo/nix2container";
    nix2container.inputs.nixpkgs.follows = "nixpkgs";
    mk-shell-bin.url = "github:rrbutani/nix-mk-shell-bin";
  };

  nixConfig = {
    extra-trusted-public-keys = "devenv.cachix.org-1:w1cLUi8dv3hnoSPGAuibQv+f9TZLr6cv/Hm9XgU50cw=";
    extra-substituters = "https://devenv.cachix.org";
  };

  outputs =
    inputs@{
      self,
      flake-parts,
      ...
    }:
    let
      version = "0-unstable-${self.shortRev or self.dirtyShortRev or "dirty"}";
      mkPackage =
        pkgs:
        pkgs.callPackage ./nix/package.nix {
          src = self;
          inherit version;
        };
    in
    flake-parts.lib.mkFlake { inherit inputs; } {
      imports = [
        inputs.devenv.flakeModule
      ];

      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];

      perSystem =
        { config, pkgs, ... }:
        {
          packages = {
            akproxy = mkPackage pkgs;
            default = config.packages.akproxy;
          };

          devenv.shells.default = {
            name = "akproxy";

            imports = [
              ./nix/devshell.nix
            ];
          };
        };

      flake = {
        overlays.default = final: _prev: {
          akproxy = mkPackage final;
        };
      };
    };
}
