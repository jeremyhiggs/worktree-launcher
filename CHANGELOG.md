# Changelog

## 0.3.1

- Publish verified release archives for macOS and Linux (ARM64 and AMD64) with SHA256 checksums. Install the shared CLI with mise; no Go or Node installation is needed.
- Show first-time setup steps in `worktree-launcher register --help` and `--help`, including exact registration commands and where to open the launcher.
- Register the bundled UI with `worktree-launcher register herdr`, `worktree-launcher register rex` (native pickers and optional desktop panel), or `worktree-launcher register rex-server` (native pickers only). Repeat registration after upgrading.
- Check desktop-panel availability before registering it in Rex; fall back to native pickers when unavailable. Report missing Git and Worktrunk on the target server.
- Show target-host installation commands when Rex cannot reach a compatible launcher. Include agent-assisted remote installation with mise or a verified release archive in `worktree-launcher --skill`.
- Keep the CLI free of desktop graphics dependencies. The optional Rex desktop panel is a separate executable bundled in the release archive.
- Go back one step in the Rex launcher with **← Back** in the pickers or Escape in text-entry prompts, without restarting the workflow.
- Cache project discovery per host and project root for 24 hours. Refresh the project list manually to pick up newly added, renamed, or removed repositories sooner.
- Show **Fetch remote branches…** in Rex only when the repository has configured Git remotes. Local branches with commits remain available as starting points without a remote.
- Explain that an initial commit is required when a newly initialized repository has no available branches or remotes.

## 0.3.0

- Choose any connected Rex host with a compatible Worktree Launcher from the command palette. Browse its projects, fetch branches, select installed agents, and create or reopen worktrees on that host.
- See whether each connected host has a compatible launcher, Git, Worktrunk, and available coding agents before selecting it.
- Open a new tab in the focused checkout on a remote Rex host. Confirm the destination device before creating or reopening a worktree; unavailable or changed hosts stop the launch instead of falling back locally.
- Keep the device picker available when a host is slow, and retrieve a slow remote launch's result without repeating worktree creation.
- Install the Rex launcher without desktop graphics dependencies using `mise run install:rex -- --headless`.
- Add Lua formatting, linting, routing regression tests, and a two-server Rex smoke test.

## 0.2.0

- Launch worktrees from Rex with keyboard-driven palette commands or a graphical panel. The palette offers the current checkout, manual path entry, and project discovery. The macOS panel uses SwiftUI and follows Rex's appearance.
- Fetch remote branches from the Rex checkout picker or near the top of the branch picker.
- Open a new worktree with Google Antigravity (`agy`) in either launcher or from the CLI.
- Open the existing Herdr panel from the **Worktree Launcher: Launch Panel…** command palette entry.
- Get a notification when a worktree is created. Herdr shows an in-app toast. Rex sends a desktop notification on the server host.
- Install the CLI as `worktree-launcher`. Update scripts that invoke `herdr-worktree-launcher` to use `worktree-launcher`.
- Run `new` and `open` from either Herdr or Rex. The CLI detects the current multiplexer, accepts a `--target` override, and asks for a target when the terminal context is missing or ambiguous.
- Install Herdr, Rex, or the CLI from the source archive on GitHub Releases.

## 0.1.0

- Initial Herdr desktop launcher and standalone CLI for creating and reopening worktrees, choosing a shell or coding agent, and opening a fresh terminal in the matching space.
