{
  description = "Desktop UI and CLI for CLIProxyAPI";

  inputs.nixpkgs.url = "github:cachix/devenv-nixpkgs/rolling";

  outputs =
    {
      self,
      nixpkgs,
    }:
    let
      version = "0-unstable-${self.shortRev or self.dirtyShortRev or "dirty"}";
      mkPackage =
        pkgs:
        pkgs.callPackage ./nix/package.nix {
          src = self;
          inherit version;
        };

      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
    in
    {
      packages = nixpkgs.lib.genAttrs systems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          akproxy = mkPackage pkgs;
          default = mkPackage pkgs;
        }
      );

      overlays.default = final: _prev: {
        akproxy = mkPackage final;
      };
    };
}
