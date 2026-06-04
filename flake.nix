{
  description = "gstash — stash files in GitHub repos with client-side encryption";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
      in
      {
        packages.default = pkgs.buildGoModule {
          pname = "gstash";
          version = "0.1.0";
          src = ./.;

          # No C dependencies — avoid needing gcc at build time
          env = { CGO_ENABLED = "0"; };

          ldflags = [ "-s" "-w" ];
          subPackages = [ "cmd/main" ];

          postInstall = ''
            mv $out/bin/main $out/bin/gstash
          '';

          # vendorHash must be set; set to empty string first, build once, then replace with actual hash
          vendorHash = "sha256-dET1NaaZOJDwSYyR35tA80WSEK+tYMjgAH/QDrTytHY=";

          meta = {
            description = "A CLI tool for stashing files in GitHub repositories with encryption";
            homepage = "https://github.com/localhost5173/gstash";
            license = nixpkgs.lib.licenses.mit;
            mainProgram = "gstash";
            platforms = nixpkgs.lib.platforms.linux;
          };
        };

        devShells.default = pkgs.mkShell {
          packages = [
            pkgs.go
            pkgs.gopls
            pkgs.gotools
          ];
        };
      }
    );
}
