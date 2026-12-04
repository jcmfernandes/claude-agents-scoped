{
  description = "claude agents, scoped to one repository and its worktrees";

  inputs.nixpkgs.url = "github:nixos/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      forAllSystems = nixpkgs.lib.genAttrs [
        "x86_64-linux"
        "aarch64-linux"
      ];
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        rec {
          default = claude-agents-scoped;
          claude-agents-scoped = pkgs.buildGoModule {
            pname = "claude-agents-scoped";
            version = "0.1.0";
            src = self;
            vendorHash = "sha256-9G416JnyZmlTG7jC5KBnzu2dKJcVKd9uYgF0Ib9Pj/w=";
            nativeBuildInputs = [ pkgs.makeWrapper ];
            postInstall = ''
              mkdir -p $out/libexec/claude-agents-scoped
              mv $out/bin/view $out/bin/proxy $out/libexec/claude-agents-scoped/
              install -Dm755 bin/claude-agents-scoped $out/bin/claude-agents-scoped
              substituteInPlace $out/bin/claude-agents-scoped \
                --replace-fail @view@ $out/libexec/claude-agents-scoped/view \
                --replace-fail @proxy@ $out/libexec/claude-agents-scoped/proxy
              # Suffix, not prefix: fusermount3 must stay the system's setuid
              # wrapper, and `claude` the user's own.
              wrapProgram $out/bin/claude-agents-scoped \
                --suffix PATH : ${
                  pkgs.lib.makeBinPath [
                    pkgs.coreutils
                    pkgs.git
                    pkgs.util-linux
                  ]
                }
            '';
            meta = {
              description = "claude agents, scoped to one repository and its worktrees";
              license = pkgs.lib.licenses.gpl3Only;
              platforms = pkgs.lib.platforms.linux;
              mainProgram = "claude-agents-scoped";
            };
          };
        }
      );
    };
}
