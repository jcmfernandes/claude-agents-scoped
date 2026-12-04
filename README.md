# claude-agents-scoped

`claude agents` (Claude Code's agent view), listing only one repository's
sessions: its main checkout and the worktrees beside it.

`claude agents --cwd <dir>` filters on one directory. Worktrees kept beside the
repository (`<repo>--worktrees/<name>`) fall outside it.

## Usage

```sh
claude-agents-scoped [--worktrees-suffix SUFFIX] DIR [claude agents args...]
```

DIR may be the repository, any directory in it, or one of its worktrees.
Sessions under `<repo>` and `<repo>SUFFIX` (default `--worktrees`) are listed.

## How

Claude Code keeps sessions in `~/.claude/jobs/<id>/state.json` and
`~/.claude/sessions/<pid>.json`, each with a `cwd`. A FUSE view of each
directory hides the entries whose `cwd` is outside the repository and passes
everything else through. Live sessions come from the Claude daemon's control
socket instead; a proxy drops the same entries from its replies. `claude
agents` runs in a private mount namespace with the views and the proxy bound
over the real ones; nothing else sees them. It needs the daemon already
running.

This depends on Claude Code's undocumented state layout and can break on any
update.

## Requirements

Linux with unprivileged user namespaces and a setuid `fusermount3` on `PATH`
(NixOS: `/run/wrappers/bin`).

## Install

```nix
# flake inputs
claude-agents-scoped.url = "github:jcmfernandes/claude-agents-scoped";

# packages
inputs.claude-agents-scoped.packages.${system}.default
```
