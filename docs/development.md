# Development

For user instructions, see the [README](../README.md). The [validation report](validation/worktree-launcher.md) records coverage and remaining manual checks.

## Set up

`mise.toml` declares Go, Worktrunk, Node, Lua, and the other validation tools. `mise.lock` records the resolved versions and available artifact checksums for macOS and Linux on x64 and arm64. Plain `mise install` enforces the project lockfile. This setup is verified with mise 2026.11.14.

Use the existing Git and zsh on macOS. The mise Lua installer also needs a C compiler and `make`. On Ubuntu, install `git`, `zsh`, `build-essential`, `pkg-config`, and `libreadline-dev` before installing the tools. Install the [Fyne graphics development packages](https://docs.fyne.io/started/quick/) to build and audit the Linux Rex panel. With mise activated, install the declared tools:

```sh
mise trust
mise install
```

When changing a tool version in `mise.toml`, refresh the lockfile with `mise lock` and verify it with `mise lock --check`. Keep `.nvmrc` on the same version as the mise Node pin.

Run development and installation commands through `mise run`. Project tools apply inside this checkout. An installed launcher still needs Git, `wt`, and `hc` on PATH wherever it runs. Personal global defaults are optional if these commands are already available.

Mise accepts version prefixes and `latest`, but not `>=` tool-version ranges. These pins are the tested development baseline. Herdr.app and Herdr Core remain separate installations.

Use the existing `hc` from PATH. The project does not manage a second Herdr Core installation or change its updater. Automated session tests use protocol fixtures; native checks use an explicitly selected isolated core.

## Check changes

Use the commands below. GitHub workflows call the same underlying validation scripts:

| Command | Checks or output |
| --- | --- |
| `mise run build` | Build the standalone CLI and the Rex panel for the current host |
| `mise run build:cli` | Standalone CLI with both adapters and the shared worktree package in `dist/worktree-launcher` |
| `mise run build:rex` | Native Rex panel in `dist/libexec/`. Builds a SwiftUI app bundle with the macOS 26 SDK or newer, or the separate Fyne `WorktreeLauncherPanel` executable on Linux. The CLI and Rex helper never link Fyne or require CGO. |
| `mise run register:herdr` | Build the local CLI and register the embedded Herdr mod |
| `mise run register:rex-server` | Build the local CLI and register the native Rex pickers only |
| `mise run register:rex` | Build the local CLI and native panel, then register Rex with desktop-runtime detection |
| `mise run format` | Format JavaScript, TypeScript, and JSON with Biome, Go with gofmt, Lua with StyLua, and shell scripts with shfmt |
| `mise run format:check` | Reject formatting drift without changing files |
| `mise run lint` | Run `go mod tidy` to synchronize `go.mod` and `go.sum`, then run the lint checks |
| `mise run lint:check` | Check formatting, Go module consistency, Go vet, Biome lint, JavaScript and Rex Lua syntax, Lua Language Server diagnostics, ShellCheck, actionlint, and Swift types on macOS |
| `mise run typecheck:swift` | Type-check the Rex SwiftUI panel and its screenshot build (macOS 26 SDK or newer) |
| `mise run audit:deps` | Scan Go code and dependencies with govulncheck, including the Fyne build on Linux |
| `mise run audit` | Redacted Gitleaks scan of committed history, then dependency checks |
| `mise run test` | All automated tests across the workspace. Runs Go tests with the race detector, then Node tests, including CLI integration tests, and Lua palette tests. |
| `mise run test:lua` | Run only the Rex Lua palette tests using the pinned Lua runtime |
| `mise run validate` | Run `lint:check`, audit, test, and build for the current host |
| `mise run package` | One host-platform release archive and SHA256SUMS in `dist/packages/` |
| `mise run test:package` | Verify archive checksums, signatures on macOS, and extracted CLI registration against disposable fixtures |
| `mise run test:release` | Test version detection, artifact checks and release guards without publishing |

Packaging supports `--output DIRECTORY`. It includes only distribution files; personal configuration, recovery records, generated API files, and screenshot fixtures are excluded.

If `lint:check` prints a diff for `go.mod` or `go.sum`, run `mise run lint` and review the changes.

CI runs `mise run validate` on Ubuntu 24.04 and macOS 26 for pushes, pull requests, and manual runs. Both runners check formatting, lint, secrets, dependencies, and tests, and build the CLI and the host's Rex panel. macOS also type-checks the SwiftUI screenshot build. Linux also audits the Fyne build for reachable vulnerabilities.

On nonscheduled events, four native package runners build and verify the platform archives (macOS/Linux, ARM64/AMD64), including the native Rex panel and extracted CLI registration. They upload separate artifacts and checksums.

CI uses full-history checkouts without retained credentials. Daily validation and dependency vulnerability audits start at 00:00 UTC. All workflow actions use full commit SHA pins. Lua, StyLua, Lua Language Server, Biome, shfmt, ShellCheck, actionlint, Gitleaks, and govulncheck have exact versions in `mise.toml`.

Missing tools and scanner errors fail validation. Gitleaks findings fail the scan, with matched secrets redacted. It scans committed history, including the code checked out by CI. It does not scan uncommitted files.

Govulncheck fails for vulnerabilities reachable from this code; module-only advisories can be informational. It needs access to the Go vulnerability database. Neither scanner is a CLI runtime dependency.

For complete local validation, run:

```sh
mise run validate
```

`mise run test` needs Go, Node, Git, Worktrunk, Lua, and zsh on PATH. The Node tests live in `apps/cli/tests/` and `apps/herdr/tests/`. The Rex palette routing tests live in `apps/rex/tests/`. The release planner has a test alongside it in `scripts/`. The JavaScript code uses Node built-ins and has no npm dependencies to install. StyLua formats the Rex Lua files, and Lua Language Server checks them for diagnostics with the Lua 5.1 runtime.

For the tested worktree cases and CI limits, see the [scenario matrix](validation/worktree-launcher.md#automated-worktree-scenarios).

For package contents and installation, see [Install a package](packages.md).

`package.json` is the version source. Go embeds it at build time, so `worktree-launcher --version` needs no source files or Node runtime. Generated CLI and mod package manifests copy the same version. To change the version, edit `package.json` and rebuild.

Tests use disposable Git repositories, real Worktrunk, and core/app protocol fixtures. They need no live Herdr instance. Native mod loading remains a separate macOS check:

```sh
herdr-app check apps/herdr/mod
```

That check validates initial loading, not the full interactive workflow. Biome checks JavaScript and TypeScript syntax and lint rules. There are no handwritten TypeScript sources or a separate type checker. Generated declaration files are excluded from formatting and linting.

## Run native smoke tests

```sh
mise run smoke:rex
mise run smoke:herdr
```

Both tasks build the current CLI and use disposable Git checkouts. They verify worktree creation and reopening in a fresh tab in the same session or space.

- **Rex** requires the Rex CLI or the macOS app with its server installed. It checks the launcher actions and separate host routing on two temporary Rex servers (including a headless installation), then stops both servers.
- **Herdr** requires `herdr-app` and `hc` on PATH. It opens the launcher panel in an isolated desktop window and verifies that Herdr adopts both tabs. It closes the test app and core afterward, and keeps the test directory and log if a check fails.

## Open an isolated test app

```sh
mise run build:cli
mise run test:app
```

This command copies the current mod and creates two sample projects, `demo` and `other-demo`. It opens the launcher automatically.

The app uses temporary settings, core storage, worktrees, and XDG directories. Its zsh terminals load your normal startup files and use your normal shell history and cache.

For a new branch, select `demo`, choose base `available`, and enter `test/new`. For an existing branch, choose local `available` or remote `origin/remote-only`.

The command prints a stop command with the temporary directory:

```sh
mise run test:app -- stop /path/printed/by/the/launcher
```

This stops only the test app and core. It preserves files and logs for inspection.

## Test a connected machine

Install the CLI and Worktrunk on the connected machine. Use the desktop launcher's machine picker to exercise remote discovery, fetch, creation, and session opening with disposable projects. This native remote check is separate from CI's local fixtures.

## Project discovery cache

The launcher stores project lists in the host’s user cache directory, keyed by hostname and resolved project root. The first project discovery and the first discovery after 24 hours scan the directory. Select **Refresh projects…** in the Rex palette, the refresh control next to the Rex panel’s Project field, or **Refresh** in Herdr to scan immediately. Branches and repository identity are always checked live. No background service is needed.

## Capture launcher screenshots

Run these tasks on macOS:

```sh
mise run screenshots:herdr
mise run screenshots:rex
```

The tasks build the CLI from this checkout and save the PNGs in `.artifacts/screenshots/herdr/` and `.artifacts/screenshots/rex/`. Pass `-- --output DIRECTORY` to select another destination. Keep documentation images in `docs/screenshots/herdr/` or `docs/screenshots/rex/`.

### Command palette capture onboarding

**Install and open the signed [Peekaboo.app](https://github.com/openclaw/Peekaboo/releases/tag/v4.9.10) before running a palette capture.** The app handles macOS permission onboarding and hosts the Bridge used by the scripts. `mise -E capture install` installs the matching CLI and the FFmpeg movie encoder.

Grant Screen Recording and Accessibility to Peekaboo.app. Open the app before capturing and quit it when finished. Run the capture tasks from the checkout with the Mac display unlocked.

To check permissions from the terminal, run `mise run capture:permissions`. This uses the version pinned by the project.

```sh
mise -E capture install
mise run screenshots:palette:herdr
mise run screenshots:palette:rex
mise run screenshots:palette:rex -- --scene checkout --output docs/screenshots/rex
```

Add `-- --output DIRECTORY` to change where the PNG files are saved. The macOS-only palette tasks load the pinned capture environment internally and do not run in CI. The palette tasks launch disposable app copies in the background and leave the active window alone. If an app needs focus to open its palette, run the task with `-- --foreground` when you can switch away from your current window.

The default Rex scene (`--scene commands`) captures the command palette. `--scene checkout` initializes a local-only sample repository and captures its checkout picker, including **Refresh projects…**, without creating a worktree. `--scene branch` preselects that sample checkout and captures the starting branch picker with the Back row.

Add `-- --record` to the command palette scene for a silent MP4 alongside the PNG. The clip shows the unfiltered palette followed by the filtered results. Start navigating those results when the task says it is recording, and keep the demo palette open for the rest of the clip. Each frame comes from the same window, even when Rex resizes the palette.

Rex's palette search supports Accessibility input. If a palette field does not support it, the task uses Event Synthesizing when Peekaboo has that optional grant. Otherwise it waits for you to enter `Worktree Launcher` in the isolated app window.

The Herdr task starts a fresh app profile, a private Herdr Core socket, and sample checkouts. The Rex task launches a separate app copy in the same macOS login with its own configuration, state, and server socket. It verifies the app PID on that server before opening the palette. Both tasks require the signed Peekaboo.app Bridge and target the disposable window by process and window ID. Run one capture at a time.

### Herdr

Install `herdr-app` and `hc` before capturing. The task creates a separate app profile and Core server with sample repositories and a clean shell profile. A sample driver selects fields in the launcher and captures new branches, remote fetch, existing branches, fresh tabs, available programs, and the resulting shell space. It uses the CLI built for that run.

A fetch scene discovers a branch that exists only in the sample bare remote. It exports `fetch-remote.png` for the README.

The last scene creates a real sample branch and worktree through the launcher. Agent menus reflect detected programs. The script does not start an agent.

An additional scene opens a pre-existing checkout in its custom folder and checks that Git's worktree list stays unchanged. Its first screenshot remains in the sample directory.

Reopening that checkout must add a fresh terminal tab to the same space. The capture checks the space, tab count, and terminal identity. It exports this second opening as `fresh-tab.png`.

After creation, the capture opens a tab for the new worktree inside the primary project's space. It reopens the launcher and verifies automatic project and base-branch selection before exporting `current-space.png`. This catches stale lookups of the space's starting folder.

The script stops its app and core and prints the sample directory for inspection. It activates the sample window and skips the welcome screen and release notes.

`mise run screenshots` writes directly to `docs/screenshots/herdr/`. Use it to refresh the Herdr README images:

```sh
mise run screenshots
```

### Rex

The panel task requires the macOS 26 SDK or newer. It builds the SwiftUI launcher and opens it with a sample repository, first on `main` and then in a linked worktree on `feature/pagination`. The test build captures its own window after the project and branch appear. It saves `rex-launcher.png` and `current-checkout.png`, then closes the windows and removes the fixtures. Follow the [palette capture onboarding](#command-palette-capture-onboarding) to capture Rex's command palette.

Review every image before committing. Check the form, menu contents, sidebar, terminal, and visible paths. Screenshots demonstrate rendering and programmatic integration, not physical keyboard routing.

## Source layout

| File | Responsibility |
| --- | --- |
| `apps/herdr/mod/main.js` | Native overlay and keyboard controls |
| `apps/herdr/mod/model.js` | Form state, opening, and recovery |
| `apps/herdr/mod/cli.js` | JSON client; UI routing to the selected machine |
| `apps/cli/` | Go executable, argument parsing, and command dispatch |
| `apps/herdr/` | Herdr CLI workflow, Core integration, and desktop mod |
| `apps/rex/` | Rex Lua actions, Go adapter, and SwiftUI and Fyne panels |
| `apps/rex/build.mjs` | Build the host's Rex panel for development and installation |
| `apps/rex/macos/build-panel.mjs` | Compile or type-check the SwiftUI panel and its screenshot variant |
| `packages/worktree/` | Shared Git discovery, planning, Worktrunk creation, and agent arguments |
| `scripts/build-cli.sh` | Build the standalone Go CLI |
| `scripts/install-cli.sh` | Install the standalone binary, or build it with Go first |
| `apps/herdr/mod/config.js` | Saved project roots |
| `apps/herdr/mod/journal.js` | Recovery records, conflict matching, and stale-write protection |
| `apps/herdr/install.go` | Embedded Herdr mod registration, native check, and shortcut merge |
| `apps/rex/install.go` | Embedded Lua registration, configuration validation and reload |
| `scripts/test-app.mjs` | Interactive sample app |
| `scripts/capture-screenshots.mjs` | Herdr screenshots in a disposable app profile |
| `scripts/capture-rex-screenshots.mjs` | Rex panel screenshots with sample Git checkouts |

The installer distributes the mod's README with its code. Keep that guide self-contained. Repository-only images and guides belong in the root README.

## Release

**General principle: GitHub manages releases, mise manages binaries, and the application manages only its integration.** Keep the CLI self-contained. Do not introduce custom package managers, release shell installers, or separate agent-skill installations.

1. Maintain a single manually updated version in `package.json`, exposed through `worktree-launcher --version`, and a matching nonempty `## VERSION` section in [CHANGELOG.md](../CHANGELOG.md).
2. Run formatting, linting, tests, security/dependency audits and a native smoke test for affected integrations. Merge the version bump and notes to `main`.
3. CI detects a version increase against the commit immediately before a push to `main`. On other branches, CI compares against `main` or the PR base. [Changelog Reader](https://github.com/mindsers/changelog-reader-action) reads the matching notes; missing or empty notes fail CI. Fresh GitHub-hosted native Linux and macOS ARM64/AMD64 runners build the standalone CLI and optional Rex panel using pinned mise tooling, verify the platform archive, and upload it with its SHA256 checksum. Windows is not supported by this project.
4. CI downloads all four verified platform artifacts and checks their combined `SHA256SUMS` on every non-scheduled run. Only a version increase on a push to `main` permits publication. `mise run release:prepare` verifies the artifacts and exact tag, then [GH Release](https://github.com/softprops/action-gh-release) uploads the archives and checksum to a draft and publishes it. CI verifies the immutable release and exact asset set. GitHub also supplies source ZIP and tar.gz downloads. Never attach local builds as official release assets.

Enable immutable releases under **Settings → General → Releases** and security/Dependabot alerts without automated Dependabot update PRs. Daily dependency checks run at 00:00 UTC. If publication fails, rerun the original version-bump workflow. It can resume a matching draft but never changes a published release. If new code merges instead, increase the version again. See `mise run test:release` for the local safety tests.

For installations, prefer `mise use -g github:jeremyhiggs/worktree-launcher@VERSION`; manual verified downloads are supported without mise. Registration is a separate command using the current executable: `worktree-launcher register herdr|rex|rex-server`. It validates proposed configuration, preserves unrelated settings, is idempotent, and reloads the application where supported. Repeat registration after any version upgrade. The embedded agent guide is `worktree-launcher --skill`.

On remote hosts, install the same pinned version on the actual execution machine. If mise or release access is unavailable, transfer the verified platform archive and register there. See [package installation and dependencies](packages.md).

## CLI builds

The default CLI build uses the Go standard library. Herdr and Rex both call this executable. The optional Fyne panel build uses the version pinned in `go.mod`.

For a CLI-only build, run `mise install go` and then `mise run build:cli`. No C compiler or graphical SDK is needed. The output is `dist/worktree-launcher`. It needs no Go or Node runtime. Git operations use `git` and `wt`. Session commands use `hc` for Herdr or `rex` and the installed actions for Rex.

For another platform, set Go's build variables:

```sh
GOOS=linux GOARCH=amd64 mise run build:cli -- --output dist/worktree-launcher-linux-amd64
```

Build outputs are ignored. Node remains a development tool for UI tests, panel builds, and packaging fixtures; registration uses Go only. CLI tests build the actual Go executable and use real Git/Worktrunk with a core protocol fixture. Go tests cover Git safety and core session matching.

Standalone Herdr commands use `HC_SOCKET` or `HC_SESSION`. The Herdr UI reads `core_id` from the context API and supplies it in creation and opening requests. The CLI checks that the running core still has that ID, including when environment selectors are absent. A mismatched ID fails before mutation. Standalone Rex commands use the current `REX_BLOCK` or a verified local endpoint supplied via `--target`.

The launcher never starts a core. Tests use isolated environments. Worktrunk project hooks are disabled for backend calls.

Use `worktree-launcher --skill` for JSON operations and response shapes. API requests use one argument containing JSON, without shell interpolation. The UI only selects and focuses the returned terminal; it does not create sessions itself.
