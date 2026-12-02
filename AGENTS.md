# Worktree Launcher

## Where changes belong

- [`apps/cli/`](apps/cli/) contains the Go executable and command dispatch.
- [`packages/worktree/`](packages/worktree/) owns shared Git discovery, worktree planning and creation, and agent arguments.
- [`apps/herdr/`](apps/herdr/) owns Herdr Core integration and the desktop mod in `mod/`.
- [`apps/rex/`](apps/rex/) owns the Lua palette actions, the Go helper API, the macOS SwiftUI panel, and the Linux Fyne panel.

Keep session and UI behavior in each integration. In Rex, preserve the distinction between automatic checkout lookup and explicit selection. That distinction affects project labels even when both routes resolve to the same checkout. See [`TestRexCheckoutSelection`](apps/rex/api_test.go).

## Build and verify

- Use `mise install` from the checkout. Tool versions are locked in `mise.lock`. Use mise tasks for project commands.
- Run `mise run lint:check` and `mise run test` for code changes. Use `mise run lint` when Go module metadata needs updating. `mise run validate` runs the full local check, audit, test, and build sequence.
- Run `mise run typecheck:swift` with the macOS 26 SDK or newer when changing the SwiftUI panel. For integration changes, use `mise run smoke:rex` or `mise run smoke:herdr` to test against disposable checkouts and a temporary server. See [native smoke-test prerequisites](docs/development.md#run-native-smoke-tests).
- Use `mise run package` and `mise run test:package` for installer and archive changes. Release versions come from `package.json` with matching notes in `CHANGELOG.md`. GitHub releases contain source archives. See the [release procedure](docs/development.md#release).

## Screenshot and movie capture

Use the shared `screenshot-capture` skill when available. Run `mise run screenshots:rex` or `mise run screenshots:herdr` for launcher panels. Run `mise -E capture run screenshots:palette:rex` or `mise -E capture run screenshots:palette:herdr` for command palettes. Append `-- --record` to a palette task to save an MP4 alongside the PNG.

Use the disposable app and server from the task. Keep palette capture in the background unless the user asks to bring the demo forward. The panel tasks activate a sample window. Run these desktop capture tasks locally on macOS. See [capture onboarding and output paths](docs/development.md#capture-launcher-screenshots).
