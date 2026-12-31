# Worktree Launcher

## Where changes belong

- [`apps/cli/`](apps/cli/) contains the Go executable and command dispatch.
- [`packages/worktree/`](packages/worktree/) owns shared Git discovery, worktree planning and creation, and agent arguments.
- [`apps/herdr/`](apps/herdr/) owns Herdr Core integration and the desktop mod in `mod/`.
- [`apps/rex/`](apps/rex/) owns the custom Rex block, its Lua actions, and the Go helper API.

Keep session and UI behavior in each integration. In Rex, keep auto checkout lookup distinct from an explicit pick. Both routes can point to the same checkout. Even then, that split changes project labels. See [`TestRexCheckoutSelection`](apps/rex/api_test.go).

## Test placement

- Keep Go tests and benchmarks in `*_test.go` files beside the package they exercise. Match the platform constraints of the code under test with filename suffixes or build tags. Use the same package for tests that access unexported symbols.
- Keep Rex Lua suites in `apps/rex/tests/<component>/*.test.lua`, outside the runtime module tree at `apps/rex/rex/`. The standard `mise run test` task runs each suite in a fresh Lua process. Use `mise run test:lua` to run just those suites.

## Build and verify

- Use `mise install` from the checkout. `mise.lock` locks tool versions. Use mise tasks for project commands.
- Run `mise run lint:check` and `mise run test` for code changes. Use `mise run lint` when Go module metadata needs updating. `mise run validate` runs the full local check, audit, test, and build sequence.
- For integration changes, use `mise run smoke:rex` or `mise run smoke:herdr` to test against disposable checkouts and a temporary server. See [native smoke-test prerequisites](docs/development.md#run-native-smoke-tests).
- Use `mise run package` and `mise run test:package` for installer and archive changes. Release versions come from `package.json` with matching notes in `CHANGELOG.md`. CI builds and verifies all supported platform binaries and publishes immutable releases with SHA256SUMS using pinned Changelog Reader and GH Release actions. Use `mise run test:release` for release guard tests. Only the original version-bump push to main can publish; rerun that workflow after failure or bump the version again for new code. Never publish a local build. See the [release procedure](docs/development.md#release).

## Quality checks

Keep CI YAML declarative. Limit each inline run step to five nonblank lines. Put longer logic in a script and give it a Mise task.

Use the pinned format and lint tools for each language:

| Files               | Format   | Lint                             |
| ------------------- | -------- | -------------------------------- |
| Go                  | gofmt    | go vet, GolangCI-Lint            |
| JavaScript and JSON | Biome    | Biome, Node syntax check         |
| Lua                 | StyLua   | Lua language server              |
| Shell               | shfmt    | ShellCheck                       |
| TOML                | Taplo    | Taplo                            |
| YAML                | Prettier | actionlint, zizmor for workflows |
| Markdown            | Prettier | markdownlint, Vale               |

Run `mise run lint:smells` to review Go complexity and repeated code. These metrics are advisory; do not change sound code to lower a score. Run `mise run lint:prose` to check docs and supported source comments. Fix all prose findings. Vale uses Voices, Direct and write-good, with the adverb rule off. Keep technical terms if they explain the code. Vale checks Go, Lua, JavaScript, YAML and TOML comments. It skips shell and Swift comments.

## Distribution and registration

GitHub hosts releases, and mise handles binaries. The app only registers its own integration. Prefer a pinned `mise use -g github:jeremyhiggs/worktree-launcher@VERSION` install. Then run `worktree-launcher register herdr|rex` on its own. Register the installed binary. Check the proposed config first. Leave other settings as they are. Make each run idempotent. Reload when the host supports it. Embed UI source for each integration in the CLI. Put agent instructions there too. Release users must not need build tools or language runtimes. Do not add extra shell installers for release downloads. Pin the same version on remote execution hosts. Run dependency audits each day at 00:00 UTC.

## Screenshot and movie capture

Use the user-level `screen-capture` skill for general Peekaboo capture tips. Run the launcher’s macOS capture tasks (`mise run screenshots:herdr` or `mise run screenshots:palette:rex` / `mise run screenshots:palette:herdr`). See [capture onboarding, arguments, and output paths](docs/development.md#capture-launcher-screenshots). The Herdr window capture briefly brings a throwaway window to the front.

For Rex block UI changes, use the [Rex Block Capture skill](skills/rex-block-capture/SKILL.md) and follow the [Rex capture matrix](docs/development.md#rex-block-demos). Show the same workflow at iPhone size, on a Linux desktop, and in native Rex.app on macOS. Check both mobile orientations when focus or layout changes. Embed PR videos under one disclosure per topic and report any capture you could not verify.
