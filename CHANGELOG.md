# Changelog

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
