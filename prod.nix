let
    # nixos-26.05 (picked at 2026-07-09)
    nixpkgs = fetchTarball "https://github.com/NixOS/nixpkgs/archive/0ad6f47ea4fe188f4bc8f0380f93ae8523337c6c.tar.gz";
    pkgs = import nixpkgs { config = {}; overlays = []; };
    buildBaseImage = import ./base.nix;
    name = "team-support_prod";

    app = pkgs.callPackage ./src/default.nix {};
in

buildBaseImage {
    inherit pkgs name;
    tag = "latest";
    includeStorePaths = true; 
    extraContents = [
        app
        pkgs.tzdata
        pkgs.gnumake
        (pkgs.go-migrate.overrideAttrs (oldAttrs: {
            tags = [ "postgres" ];
        }))
    ];
    configCmd = [ "${app}/bin/server" ];
    enableDebugTools = true;
    extraFakeRootCommands = ''
        mkdir -p /srv/app/images
        mkdir -p /srv/app/uploads/garantias
        chown runner:runner /srv/app/images
        chown -R runner:runner /srv/app/uploads
    '';
}
