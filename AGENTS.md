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
- Use `mise run package` and `mise run test:package` for installer and archive changes. Release versions come from `package.json` with matching notes in `CHANGELOG.md`. CI builds and verifies all supported platform binaries and publishes immutable releases with SHA256SUMS using pinned Changelog Reader and GH Release actions. Use `mise run test:release` for release guard tests. Only the original version-bump push to main can publish; rerun that workflow after failure or bump the version again for new code. Never publish a local build. See the [release procedure](docs/development.md#release).

## Distribution and registration

GitHub manages releases, mise manages binaries, and the application only registers its own integration. Prefer a version-pinned `mise use -g github:jeremyhiggs/worktree-launcher@VERSION` and a separate `worktree-launcher register herdr|rex|rex-server`. Register the currently installed executable, validate proposed configuration, preserve unrelated settings, make registration idempotent, and reload where supported. Embed UI integration source and agent instructions in the CLI; do not add runtime/build tool dependencies or separate shell installers for release downloads. Use the same pinned version on remote execution hosts. Run dependency audits daily at 00:00 UTC.

## Screenshot and movie capture

Use the user-level `screen-capture` skill for general Peekaboo capture guidance. Run the launcher’s documented macOS capture tasks (`mise run screenshots:rex`, `mise run screenshots:herdr`, or `mise run screenshots:palette:rex` / `mise run screenshots:palette:herdr`). See [capture onboarding, arguments, and output paths](docs/development.md#capture-launcher-screenshots). The panel tasks briefly activate a disposable window.
