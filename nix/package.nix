{
  lib,
  stdenv,
  buildGo126Module,
  pkg-config,
  gtk4,
  webkitgtk_6_0,
  nodejs_24,
  pnpm_10,
  fetchPnpmDeps,
  pnpmConfigHook,
  src,
  version ? "dev",
}:
let
  frontend = stdenv.mkDerivation (finalAttrs: {
    pname = "akproxy-frontend";
    inherit version;
    src = "${src}/frontend";

    pnpmDeps = fetchPnpmDeps {
      inherit (finalAttrs) pname version src;
      pnpm = pnpm_10;
      fetcherVersion = 5;
      pnpmInstallFlags = [ "--registry=https://registry.npmmirror.com" ];
      hash = "sha256-6qW/JdZPlA+E82BiR5K9va5npCKPgBJgjIMwa2jK6ms=";
    };

    nativeBuildInputs = [
      nodejs_24
      pnpm_10
      pnpmConfigHook
    ];

    buildPhase = ''
      runHook preBuild
      pnpm run build
      runHook postBuild
    '';

    installPhase = ''
      runHook preInstall
      cp -r dist "$out"
      runHook postInstall
    '';
  });
in
buildGo126Module {
  pname = "akproxy";
  inherit version src;

  vendorHash = "sha256-eliM/mCFmJAqgzuFHD57CtOHTGNOCvQ3wusojHsnFSE=";

  # vendor/ is a design-skill git submodule mountpoint, not a Go vendor tree.
  postPatch = ''
    rm -rf vendor
  '';

  preBuild = ''
    rm -rf frontend/dist
    cp -r ${frontend} frontend/dist
  '';

  nativeBuildInputs = [
    pkg-config
  ];

  buildInputs = [
    gtk4
    webkitgtk_6_0
  ];

  tags = [ "production" ];
  subPackages = [ "." ];

  # Do not inject main.version: keep the default "dev" so the self-updater
  # skips trying to replace the read-only /nix/store binary.
  ldflags = [
    "-s"
    "-w"
  ];

  preCheck = ''
    export HOME=$(mktemp -d)
  '';

  postInstall = ''
    go build -trimpath -ldflags "-s -w -buildid=" -o "$out/bin/akproxy-cli" ./cmd/akproxy

    install -Dm644 build/appicon.png "$out/share/icons/hicolor/512x512/apps/akproxy.png"

    install -d "$out/share/applications"
    cat > "$out/share/applications/akproxy.desktop" <<EOF
    [Desktop Entry]
    Type=Application
    Name=akproxy
    Comment=Desktop UI and CLI for CLIProxyAPI
    Exec=$out/bin/akproxy
    TryExec=$out/bin/akproxy
    Icon=akproxy
    Terminal=false
    Categories=Network;Utility;
    StartupWMClass=akproxy
    EOF

    test -f "$out/bin/akproxy"
    test -f "$out/bin/akproxy-cli"
    test -f "$out/share/icons/hicolor/512x512/apps/akproxy.png"
    ldd "$out/bin/akproxy" | grep -q libgtk-4
    grep -qx "Exec=$out/bin/akproxy" "$out/share/applications/akproxy.desktop"
  '';

  passthru = {
    inherit frontend;
  };

  meta = {
    description = "Desktop UI and CLI for CLIProxyAPI";
    homepage = "https://github.com/aghub-app/akproxy";
    mainProgram = "akproxy";
    platforms = lib.platforms.linux;
  };
}
