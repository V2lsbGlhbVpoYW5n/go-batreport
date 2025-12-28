{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go_1_25
            gopls
            delve
            golangci-lint
            gotools
          ];

          shellHook = ''
            export GOPATH="$PWD/.go"
            export GOCACHE="$PWD/.cache/go-build"
            export GOMODCACHE="$GOPATH/pkg/mod"
            export PATH="$GOPATH/bin:$PATH"

            mkdir -p "$GOCACHE" "$GOMODCACHE"
            
            echo "Go $(go version) development environment loaded"
          '';
        };
      });
    };
}
