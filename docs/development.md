# Development

See the [README](../README.md) for how to use the launcher. The [validation report](validation/worktree-launcher.md) lists what tests cover. It also tracks the manual checks left to run.

## Set up

`mise.toml` declares Go, Worktrunk, Node, Lua, and the other validation tools. `mise.lock` records the resolved versions and available artifact checksums for macOS and Linux on x64 and arm64. Plain `mise install` enforces the project lockfile. We verified this setup with mise 2026.11.14.

Use the existing Git and zsh on macOS. The mise Lua installer also needs a C compiler and `make`. On Ubuntu, install `git`, `zsh`, `build-essential`, `pkg-config`, and `libreadline-dev` before installing the tools. Install the [Fyne graphics development packages](https://docs.fyne.io/started/quick/) to build and audit the Linux Rex panel. With mise activated, install the declared tools:

```sh
mise trust
mise install
```

When changing a tool version in `mise.toml`, refresh the lockfile with `mise lock` and verify it with `mise lock --check`. Keep `.nvmrc` on the same version as the mise Node pin.

Run dev and install commands through `mise run`. Project tools apply inside this checkout. An installed launcher still needs Git, `wt`, and `hc` on PATH wherever it runs. You can skip personal global defaults if those commands already work.

Mise takes version prefixes and `latest`, but not `>=` tool version ranges. These pins are the tested dev baseline. `Herdr.app` and Herdr Core stay separate installs.

Use `hc` from your `PATH`. This project does not manage a second Herdr Core install. It does not change the Herdr Core updater. Automated session tests use protocol fixtures. Native checks use an isolated core that you pick yourself.

## Check changes

Use the commands below. GitHub workflows call the same underlying validation scripts:

| Command                        | Checks or output                                                                                                                                                                                                          |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mise run build`               | Build the standalone CLI and the Rex panel for the current host                                                                                                                                                           |
| `mise run build:cli`           | Standalone CLI with both adapters and the shared worktree package in `dist/worktree-launcher`                                                                                                                             |
| `mise run build:rex`           | Native Rex panel in `dist/libexec/`. Builds a SwiftUI app bundle with the macOS 26 SDK or newer, or the separate Fyne `WorktreeLauncherPanel` executable on Linux. The CLI and Rex helper never link Fyne or require CGO. |
| `mise run register:herdr`      | Build the local CLI and register the embedded Herdr mod                                                                                                                                                                   |
| `mise run register:rex-server` | Build the local CLI and register the native Rex pickers only                                                                                                                                                              |
| `mise run register:rex`        | Build the local CLI and native panel, then register Rex with desktop-runtime detection                                                                                                                                    |
| `mise run format`              | Format JavaScript, TypeScript, and JSON with Biome, Go with gofmt, Lua with StyLua, and shell scripts with shfmt                                                                                                          |
| `mise run format:check`        | Reject formatting drift without changing files                                                                                                                                                                            |
| `mise run lint`                | Run `go mod tidy` to synchronize `go.mod` and `go.sum`, then run the lint checks                                                                                                                                          |
| `mise run lint:check`          | Check formatting, Go module consistency, Go vet, GolangCI-Lint, Biome, Lua Language Server, ShellCheck, actionlint, zizmor, Taplo, Markdown lint, Vale and Swift types on macOS                                           |
| `mise run typecheck:swift`     | Type-check the Rex SwiftUI panel and its screenshot build (macOS 26 SDK or newer)                                                                                                                                         |
| `mise run audit:deps`          | Scan Go code and dependencies with govulncheck, including the Fyne build on Linux                                                                                                                                         |
| `mise run audit`               | Redacted Gitleaks scan of committed history, then dependency checks                                                                                                                                                       |
| `mise run test`                | All automated tests across the workspace. Runs Go tests with the race detector, then Node tests, including CLI integration tests, and Lua palette tests.                                                                  |
| `mise run test:lua`            | Run only the Rex Lua palette tests using the pinned Lua runtime                                                                                                                                                           |
| `mise run validate`            | Run `lint:check`, audit, test, and build for the current host                                                                                                                                                             |
| `mise run package`             | One host-platform release archive and SHA256SUMS in `dist/packages/`                                                                                                                                                      |
| `mise run test:package`        | Verify archive checksums, signatures on macOS, and extracted CLI registration against disposable fixtures                                                                                                                 |
| `mise run test:release`        | Test version detection, artifact checks and release guards without publishing                                                                                                                                             |
| `mise run lint:prose`          | Check docs and source comments with Vale                                                                                                                                                                                  |
| `mise run lint:smells`         | Report Go complexity and code duplication (advisory)                                                                                                                                                                      |

You can pass `--output DIRECTORY` when you pack a build. A package holds only the files you ship. It leaves out personal config and recovery records. It skips generated API files and screenshot fixtures.

If `lint:check` prints a diff for `go.mod` or `go.sum`, run `mise run lint` and review the changes.

CI runs `mise run validate` on Ubuntu 24.04 and macOS 26 for pushes, pull requests, and manual runs. Both runners check formatting, lint, secrets, dependencies, and tests, and build the CLI and the host's Rex panel. macOS also type-checks the SwiftUI screenshot build. Linux also audits the Fyne build for reachable vulnerabilities.

Outside scheduled runs, four native runners build and check the platform archives. They cover macOS and Linux on ARM64 and AMD64. Each job checks the native Rex panel. It also checks that the unpacked CLI registers. Each job uploads its own artifacts and checksums.

CI checks out full history and does not keep credentials. Keep inline CI scripts to five nonblank lines; use named Mise tasks for longer logic. Vale checks docs and comments in Go, Lua, JavaScript, YAML and TOML. Daily validation and dependency vulnerability audits start at 00:00 UTC. All workflow actions use full commit SHA pins. Lua, StyLua, Lua Language Server, Biome, shfmt, ShellCheck, actionlint, Gitleaks, and govulncheck have exact versions in `mise.toml`.

Missing tools and scanner errors fail validation. Gitleaks findings fail the scan, with matched secrets redacted. It scans committed history, including the code checked out by CI. It does not scan uncommitted files.

`govulncheck` fails when this code can reach a known security flaw. Alerts at the module level can stay info only. It needs access to the Go vulnerability database. The CLI does not need either scanner when it runs.

For full local checks, run:

```sh
mise run validate
```

`mise run test` needs Go, Node, Git, Worktrunk, Lua, and zsh on PATH. The Node tests live in `apps/cli/tests/` and `apps/herdr/tests/`. The Rex palette routing tests live in `apps/rex/tests/`. The release planner has a test alongside it in `scripts/`. The JavaScript code uses Node built-ins and has no npm dependencies to install. StyLua formats the Rex Lua files, and Lua Language Server checks them for diagnostics with the Lua 5.1 runtime.

For the tested worktree cases and CI limits, see the [scenario matrix](validation/worktree-launcher.md#automated-worktree-scenarios).

See [Install a package](packages.md) for what a package holds and how to install it.

`package.json` is the version source. Go embeds it at build time, so `worktree-launcher --version` needs no source files or Node runtime. Generated CLI and mod package manifests copy the same version. To change the version, edit `package.json` and rebuild.

Tests use disposable Git repositories, real Worktrunk, and core/app protocol fixtures. They need no live Herdr instance. Native mod loading remains a separate macOS check:

```sh
herdr-app check apps/herdr/mod
```

That check tests first load, not the full interactive flow. Biome checks JavaScript and TypeScript syntax and lint rules. The project has no handwritten TypeScript source files. It also has no separate type checker. Format and lint checks skip generated declaration files.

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

The command prints a stop command with the temp folder:

```sh
mise run test:app -- stop /path/printed/by/the/launcher
```

This stops only the test app and core. It preserves files and logs for inspection.

## Test a connected machine

Install the CLI and Worktrunk on the connected machine. Pick it in the desktop launcher's machine picker. Test remote discovery, fetch, and create with scratch projects. Then open a session. This native remote check is not part of CI's local fixtures.

## Project discovery cache

The launcher stores project lists in the host’s user cache directory, keyed by hostname and resolved project root. The first project discovery and the first discovery after 24 hours scan the directory. Select **Refresh projects…** in the Rex palette, the refresh control next to the Rex panel’s Project field, or **Refresh** in Herdr to scan immediately. The launcher always checks branches and repository identity live. It needs no background service.

Run the discovery benchmark from the checkout:

```sh
mise run benchmark:discovery -- --repos 100 --runs 5
```

The task builds the CLI and creates a sample Git tree with a separate cache. It times the Rex API subprocess on a cache miss, a cache hit, and a manual refresh. Each mode returns the same list of projects. It reports the median and range in milliseconds. It removes the test tree and cache when done. Your projects and cache stay untouched.

Results from an Apple M3 Pro Mac on 2026-12-10 (median of five runs, milliseconds):

| Repos | Cold     | Cache hit | Manual refresh | Speedup |
| ----- | -------- | --------- | -------------- | ------- |
| 25    | 94.24    | 3.31      | 94.13          | 28.5×   |
| 100   | 348.67   | 3.61      | 329.61         | 96.6×   |
| 500   | 1,526.26 | 4.21      | 1,506.20       | 362.3×  |

The sample repos have nested folders and package manifests. Cold means no launcher cache. The task does not clear the OS file cache. Times include CLI startup and JSON output. They exclude build time, setup, UI rendering, and remote relay time.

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

Add `-- --output DIRECTORY` to change where the task saves the PNG files. The macOS-only palette tasks load the pinned capture environment internally and do not run in CI. The palette tasks launch disposable app copies in the background and leave the active window alone. If an app needs focus to open its palette, run the task with `-- --foreground` when you can switch away from your current window.

The default Rex scene (`--scene commands`) captures the command palette. `--scene checkout` sets up a local-only sample repo and captures its checkout picker. The scene shows **Refresh projects…** and does not make a worktree. `--scene branch` picks that sample checkout first. It then captures the starting branch picker with the Back row.

Add `-- --foreground --record` to try Peekaboo's window-only live capture. It uses the signed Bridge and needs no other permission grants. Keep the demo in front. Review the clip before sharing. The current Bridge can reject a popup when it resizes or return bad colours. Use still images and a labelled storyboard when live capture fails. To build a storyboard from the checked documentation images, run `mise run screenshots:storyboard`. It writes an MP4 under `.artifacts/screenshots/`.

Rex's palette search works with Accessibility input. If a palette field lacks it, the task uses Event Synthesizing. That needs Peekaboo's optional grant. If neither works, a PNG-only task waits for you to type `Worktree Launcher` in the demo window. Live recording needs one of these input methods.

The Herdr task starts a fresh app profile, a private Herdr Core socket, and sample checkouts. The Rex task launches a separate app copy in the same macOS login with its own configuration, state, and server socket. It verifies the app PID on that server before opening the palette. Both tasks require the signed Peekaboo.app Bridge and target the disposable window by process and window ID. Run one capture at a time.

### Herdr

Install `herdr-app` and `hc` before capturing. The task creates a separate app profile and Core server with sample repositories and a clean shell profile. A sample driver selects fields in the launcher and captures new branches, remote fetch, existing branches, fresh tabs, available programs, and the resulting shell space. It uses the CLI built for that run.

A fetch scene discovers a branch that exists only in the sample bare remote. It exports `fetch-remote.png` for the README.

The last scene creates a real sample branch and worktree through the launcher. Agent menus reflect detected programs. The script does not start an agent.

One more scene opens a pre-existing checkout in its custom folder and checks that Git's worktree list stays unchanged. Its first screenshot stays in the sample directory.

Reopening that checkout must add a fresh terminal tab to the same space. The capture checks the space, tab count, and terminal identity. It exports this second opening as `fresh-tab.png`.

After creating the worktree, the capture opens a tab for it in the primary project's space. Next, it reopens the launcher. It checks that the launcher picks the project and base branch on its own before saving `current-space.png`. This catches stale lookups of the space's starting folder.

The script stops its app and core and prints the sample directory for inspection. It activates the sample window and skips the welcome screen and release notes.

`mise run screenshots` writes directly to `docs/screenshots/herdr/`. Use it to refresh the Herdr README images:

```sh
mise run screenshots
```

### Rex

The panel task requires the macOS 26 SDK or newer. It builds the SwiftUI launcher and opens it with a sample repository, first on `main` and then in a linked worktree on `feature/pagination`. The test build captures its own window after the project and branch appear. It saves `rex-launcher.png` and `current-checkout.png`, then closes the windows and removes the fixtures. Follow the [palette capture onboarding](#command-palette-capture-onboarding) to capture Rex's command palette.

Review each image before you commit. Check the form, menu contents, sidebar, terminal, and visible paths. Screenshots show how the UI draws and integrates through code. They do not test physical keyboard routing.

## Source layout

| File                                  | Responsibility                                                          |
| ------------------------------------- | ----------------------------------------------------------------------- |
| `apps/herdr/mod/main.js`              | Native overlay and keyboard controls                                    |
| `apps/herdr/mod/model.js`             | Form state, opening, and recovery                                       |
| `apps/herdr/mod/cli.js`               | JSON client; UI routing to the selected machine                         |
| `apps/cli/`                           | Go executable, argument parsing, and command dispatch                   |
| `apps/herdr/`                         | Herdr CLI workflow, Core integration, and desktop mod                   |
| `apps/rex/`                           | Rex Lua actions, Go adapter, and SwiftUI and Fyne panels                |
| `apps/rex/build.mjs`                  | Build the host's Rex panel for development and installation             |
| `apps/rex/macos/build-panel.mjs`      | Compile or type-check the SwiftUI panel and its screenshot variant      |
| `packages/worktree/`                  | Shared Git discovery, planning, Worktrunk creation, and agent arguments |
| `scripts/build-cli.sh`                | Build the standalone Go CLI                                             |
| `scripts/install-cli.sh`              | Install the standalone binary, or build it with Go first                |
| `apps/herdr/mod/config.js`            | Saved project roots                                                     |
| `apps/herdr/mod/journal.js`           | Recovery records, conflict matching, and stale-write protection         |
| `apps/herdr/install.go`               | Embedded Herdr mod registration, native check, and shortcut merge       |
| `apps/rex/install.go`                 | Embedded Lua registration, configuration validation and reload          |
| `scripts/test-app.mjs`                | Interactive sample app                                                  |
| `scripts/capture-screenshots.mjs`     | Herdr screenshots in a disposable app profile                           |
| `scripts/capture-rex-screenshots.mjs` | Rex panel screenshots with sample Git checkouts                         |

The installer distributes the mod's README with its code. Keep that guide self-contained. Repository-only images and guides belong in the root README.

## Release

**Core rule. GitHub owns the releases. `mise` owns the binaries. The app owns only its own integration.** Keep the CLI self-contained. Do not add custom package managers or release shell install scripts. Do not add separate installs for agent skills.

1. Maintain a single manually updated version in `package.json`, exposed through `worktree-launcher --version`, and a matching nonempty `## [VERSION] - YYYY-MM-DD` section in [CHANGELOG.md](../CHANGELOG.md).
2. Run formatting, linting, tests, security/dependency audits and a native smoke test for affected integrations. Merge the version bump and notes to `main`.
3. CI compares versions against the base of a push to `main` or a PR. It also tests branch pushes against `main`. The first version on an existing base can start a release. No release starts for a new Git branch with no base commit, a decrease or an unchanged version. [Changelog Reader](https://github.com/mindsers/changelog-reader-action) checks Keep a Changelog format and reads the matching notes. A version bump needs nonempty notes. For a patch bump, use only the Fixed or Security sections. Other PRs do not need a new version or notes. Fresh GitHub-hosted native runners build the standalone CLI and optional Rex panel with pinned mise tooling. They run on Linux and macOS for ARM64 and AMD64. Each runner checks the archive and runs the native CLI. It uploads the archive with its SHA256 sum. This project does not support Windows.
4. CI downloads all four verified platform artifacts. The combined `SHA256SUMS` must match those four nonempty archives byte for byte. Only a version increase on a push to `main` permits publication. `mise run release:prepare` checks the archives and pushes the exact tag without force. Then [GH Release](https://github.com/softprops/action-gh-release) uploads the archives and checksum to a draft and publishes it. CI checks the tag, immutable release, asset names and signed release attestation with the pinned GitHub CLI. After a new release, it checks each asset against the files from CI. GitHub also supplies source ZIP and tar.gz downloads. Never attach local builds as official release assets.

Go to **Settings → General → Releases** and turn on immutable releases. Turn on security and Dependabot alerts. Leave auto update PRs off. Checks for dependencies run each day at 00:00 UTC. If a publish fails, rerun the same version-bump workflow. It can resume a matching draft. It will never change a published release. If new code merges instead, bump the version again. See `mise run test:release` for the local safety tests.

To install, prefer `mise use -g github:jeremyhiggs/worktree-launcher@VERSION`. Without `mise`, you can still use a manual verified download. Run `worktree-launcher register herdr|rex|rex-server` as a separate step with the current binary. That command checks the new config first. It keeps all other settings intact. You can run it more than once with the same result. It also reloads the app when the app supports it. Run the register command again after any version upgrade. Read the built-in agent guide with `worktree-launcher --skill`.

On remote hosts, install the same pinned version on the host that runs it. If that host has no `mise` or release access, copy the verified platform archive to it. Then register it there. See [package installation and dependencies](packages.md).

## CLI builds

The default CLI build uses the Go standard library. Herdr and Rex both call this executable. The optional Fyne panel build uses the version pinned in `go.mod`.

For a CLI-only build, run `mise install go` and then `mise run build:cli`. The build needs no C compiler or graphical SDK. The output is `dist/worktree-launcher`. It needs no Go or Node runtime. Git operations use `git` and `wt`. Session commands use `hc` for Herdr or `rex` and the installed actions for Rex.

To build for other platforms, set Go's build variables:

```sh
GOOS=linux GOARCH=amd64 mise run build:cli -- --output dist/worktree-launcher-linux-amd64
```

Git ignores build outputs. Node remains a development tool for UI tests, panel builds, and packaging fixtures. Registration uses Go only. CLI tests build the actual Go executable and use real Git/Worktrunk with a core protocol fixture. Go tests cover Git safety and core session matching.

Standalone Herdr commands use `HC_SOCKET` or `HC_SESSION`. The Herdr UI reads `core_id` from the context API and supplies it in creation and opening requests. The CLI checks that the running core still has that ID, including when environment selectors are absent. A mismatched ID fails before mutation. Standalone Rex commands use the current `REX_BLOCK` or a verified local endpoint supplied via `--target`.

The launcher never starts a core. Tests use isolated environments. Backend calls turn off Worktrunk project hooks.

Use `worktree-launcher --skill` to see JSON actions and response shapes. Each API call takes one JSON argument with no shell interpolation. The UI only selects and focuses the terminal it gets back. It does not create sessions itself.
