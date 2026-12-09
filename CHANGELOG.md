# Changelog

## 0.3.1

- Publish verified macOS and Linux ARM64/AMD64 archives with SHA256 checksums. Install one graphics-free CLI using mise; the optional Rex panel is bundled separately.
- Register Herdr, Rex desktop or Rex server with `worktree-launcher register herdr|rex|rex-server`. Use `register --help` for setup and repeat registration after upgrades. Rex checks the desktop runtime and falls back to native pickers if unavailable.
- Report missing Git and Worktrunk on Rex hosts. Show installation commands for missing or incompatible launchers; `worktree-launcher --skill` documents remote setup with mise or verified archives.
- Return to the previous Rex picker with **← Back** or Escape in text-entry prompts.
- Cache projects per host and root for 24 hours. Refresh manually to detect added, renamed or removed repositories sooner.
- Offer remote fetch only when a Git remote exists. Show local branches without a remote and explain when a repository needs its first commit.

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
