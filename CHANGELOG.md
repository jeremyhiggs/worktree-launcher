# Changelog

We use [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) for this file. We use [Semantic Versioning](https://semver.org/) for each release.

## [0.4.1] - 2026-12-11

### Added

- Return to the previous Rex picker with **← Back** or Escape in text-entry prompts.
- Cache projects per host and root for 24 hours. Refresh manually to find changes sooner.
- Measure project discovery and cache performance with `mise run benchmark:discovery`.

### Changed

- Publish verified macOS and Linux ARM64/AMD64 archives with SHA256 checksums. Install one CLI with mise. The CLI needs no graphics libraries; the optional Rex panel comes in its own bundle.
- Register Herdr, Rex desktop or Rex server with `worktree-launcher register herdr|rex|rex-server`. Use `register --help` for setup. Repeat registration after upgrades. Rex checks the desktop runtime and falls back to native pickers if the panel cannot run.
- Report missing Git and Worktrunk on Rex hosts. Show install commands for missing or incompatible launchers. Run `worktree-launcher --skill` for remote setup with mise or verified archives.

### Fixed

- Offer remote fetch only when a Git remote exists. Show local branches without a remote and explain when a repository needs its first commit.
- Update `golang.org/x/net` to address three dependency alerts.
- Build with Go 1.27.5 to fix a [standard library security issue](https://pkg.go.dev/vuln/GO-2026-7038).

## [0.3.0] - 2026-12-07

### Added

- Choose any connected Rex host with a compatible Worktree Launcher from the command palette. Browse its projects, fetch branches, select installed agents, and create or reopen worktrees on that host.
- See whether each connected host has a compatible launcher, Git, Worktrunk, and available coding agents before selecting it.
- Open a new tab in the focused checkout on a remote Rex host. Confirm the destination device before creating or reopening a worktree; unavailable or changed hosts stop the launch instead of falling back locally.
- Keep the device picker available when a host is slow, and retrieve a slow remote launch's result without repeating worktree creation.
- Install the Rex launcher without desktop graphics dependencies using `mise run install:rex -- --headless`.
- Add Lua formatting, linting, routing regression tests, and a two-server Rex smoke test.

## [0.2.0] - 2026-12-02

### Added

- Launch worktrees from Rex with keyboard-driven palette commands or a graphical panel. The palette offers the current checkout, manual path entry, and project discovery. The macOS panel uses SwiftUI and follows Rex's appearance.
- Fetch remote branches from the Rex checkout picker or near the top of the branch picker.
- Open a new worktree with Google Antigravity (`agy`) in either launcher or from the CLI.
- Open the existing Herdr panel from the **Worktree Launcher: Launch Panel…** command palette entry.
- Get a notification when you create a worktree. Herdr shows an in-app toast. Rex sends a desktop notification on the server host.
- Install the CLI as `worktree-launcher`. Update scripts that invoke `herdr-worktree-launcher` to use `worktree-launcher`.
- Run `new` and `open` from either Herdr or Rex. The CLI detects the current multiplexer, accepts a `--target` override, and asks for a target when the terminal context is missing or ambiguous.
- Install Herdr, Rex, or the CLI from the source archive on GitHub Releases.

## [0.1.0] - 2026-11-28

### Added

- First Herdr desktop launcher and standalone CLI. Use it to create and reopen worktrees and pick a shell or coding agent. It opens a fresh terminal in the matching space.

[0.4.1]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.4.1
[0.3.0]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.3.0
[0.2.0]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.2.0
[0.1.0]: https://github.com/jeremyhiggs/worktree-launcher/commit/564b956
