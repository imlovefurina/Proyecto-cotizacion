{
    lib,
    buildGoModule,
    pkg-config,
    gnumake,
    templ,
    esbuild,
    tailwindcss_3,
}:

buildGoModule rec {
    pname = "team-support-app";
    version = "1.0.0";

    src = ./.;

    vendorHash = "sha256-eKj9rL1aibQ0s22ld4sSndgHt/+f2cyTr5Ehm05b8OM="; 

    nativeBuildInputs = [
        pkg-config
        gnumake
        templ
        esbuild
        tailwindcss_3
    ];

    env.CGO_ENABLED = "1";

    buildPhase = ''
        runHook preBuild

        make clean
        make ./build/server
        make ./build/seeder

        runHook postBuild
    '';

    installPhase = ''
        runHook preInstall

        mkdir -p $out/bin
        cp ./build/server $out/bin/server
        cp ./build/seeder $out/bin/seeder

        mkdir -p $out/src/db
        cp -r ./db $out/src/
        cp ./Makefile $out/src/

        runHook postInstall
    '';
}
