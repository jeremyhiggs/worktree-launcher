# Changelog

We use [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) for this file. We use [Semantic Versioning](https://semver.org/) for each release.

## [0.5.0]

### Added

- Open the new Rex block with **Worktree Launcher…** or **Ctrl+Shift+G**. It starts in the focused repo.
- Jump to the branch picker or base branch picker with **Open Branch in New Worktree…** and **New Worktree…** in the Rex palette.
- Press **Esc** in the worktree list to search other repos by name or path with the built-in fzf matcher. Use **Change Host…** to browse a connected Rex server.
- Press **Ctrl+R** to refresh the Rex worktree list in place or fetch from a remote in either branch picker.
- Press **Ctrl+Q** to dismiss the Rex overlay or temporary launcher tab. Choose **New Tab…** to start another program in the focused checkout.
- See each worktree's branch, uncommitted changes, and linked panes. Select a linked worktree to focus its existing pane.
- Read bundled third-party notices with `worktree-launcher --licenses`.
- Manage the Rex Lua integration with Amber while installing the matching Worktree Launcher executable from the release.

### Changed

- Rex now requires Rex Server 1.1 or later with API revision 65 or later and block plugin support. Set up each Rex host with `worktree-launcher register rex` or Amber. Update scripts that call `register rex-server`.
- The custom block replaces the standalone Rex panels. It opens over the focused tab on desktop and in its own tab on iOS. The release archive ships the CLI with the embedded integrations.
- Fetch branches, open an existing branch in a new worktree, or create a branch from a selected base. Choose a shell or agent. Agents can receive an initial prompt.
- Standalone Rex registration uses versioned Lua modules beside `init.lua`. Re-register to migrate the old loader and keep your saved settings.

### Fixed

- On Linux, recover the working directory for explicit Codex resumes and for interactive resumes with a confirmed worktree match.
- On iOS, bring the launcher tab to the front and restore the original pane when you dismiss it.
- Preserve the executable name when Rex starts an agent. This fixes Codex and Antigravity launches through mise shims.
- Let the Worktrunk shim use an existing global version when mise skips untrusted project config.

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

[0.5.0]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.5.0
[0.4.1]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.4.1
[0.3.0]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.3.0
[0.2.0]: https://github.com/jeremyhiggs/worktree-launcher/releases/tag/v0.2.0
[0.1.0]: https://github.com/jeremyhiggs/worktree-launcher/commit/564b956
