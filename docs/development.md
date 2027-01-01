# Development

See the [README](../README.md) for how to use the launcher. The [validation report](validation/worktree-launcher.md) lists what tests cover. It also tracks the manual checks left to run.

## Set up

`mise.toml` declares Go, Worktrunk, Node, Lua, and the other validation tools. `mise.lock` records the resolved versions and available artifact checksums for macOS and Linux on x64 and arm64. Plain `mise install` enforces the project lockfile. We verified this setup with mise 2026.11.14.

Use the existing Git and zsh on macOS. The mise Lua installer also needs a C compiler and `make`. On Ubuntu, install `git`, `zsh`, `build-essential`, `pkg-config`, and `libreadline-dev` before installing the tools. With mise activated, install the declared tools:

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

| Command                     | Checks or output                                                                                                                                                                |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mise run build`            | Build the standalone CLI for the current host                                                                                                                                   |
| `mise run build:cli`        | Standalone CLI with both adapters and the shared worktree package in `dist/worktree-launcher`                                                                                   |
| `mise run register:herdr`   | Build the local CLI and register the embedded Herdr mod                                                                                                                         |
| `mise run register:rex`     | Build the local CLI and register the Rex block and CLI actions                                                                                                                  |
| `mise run format`           | Format JavaScript, TypeScript, and JSON with Biome, Go with gofmt, Lua with StyLua, and shell scripts with shfmt                                                                |
| `mise run format:check`     | Reject formatting drift without changing files                                                                                                                                  |
| `mise run lint`             | Run `go mod tidy` to synchronize `go.mod` and `go.sum`, then run the lint checks                                                                                                |
| `mise run lint:check`       | Check formatting, Go module consistency, Go vet, GolangCI-Lint, Biome, Lua Language Server, ShellCheck, actionlint, zizmor, Taplo, Markdown lint, Vale and Go complexity checks |
| `mise run audit:deps`       | Scan Go code and dependencies with govulncheck                                                                                                                                  |
| `mise run audit:host-tools` | Check project tool versions against OSV                                                                                                                                         |
| `mise run audit`            | Scan committed history with Gitleaks, then run the Go dependency checks                                                                                                         |
| `mise run test`             | All automated tests across the workspace. Runs Go tests with the race detector, then Node tests, including CLI integration tests, and Rex Lua tests.                            |
| `mise run test:lua`         | Run each Rex Lua suite in its own process using the pinned Lua runtime                                                                                                          |
| `mise run validate`         | Run `lint:check`, audit, test, and build for the current host                                                                                                                   |
| `mise run package`          | One host-platform release archive and SHA256SUMS in `dist/packages/`                                                                                                            |
| `mise run test:package`     | Verify archive checksums, signatures on macOS, and extracted CLI registration against disposable fixtures                                                                       |
| `mise run test:release`     | Test version detection, artifact checks and release guards without publishing                                                                                                   |
| `mise run lint:prose`       | Check docs and source comments with Vale                                                                                                                                        |
| `mise run lint:smells`      | Report Go complexity and code duplication (advisory)                                                                                                                            |

You can pass `--output DIRECTORY` when you pack a build. A package holds only the files you ship. It leaves out personal config and recovery records. It skips generated API files and screenshot fixtures.

If `lint:check` prints a diff for `go.mod` or `go.sum`, run `mise run lint` and review the changes.

CI runs `mise run validate` on Ubuntu 24.04 AMD64 and Intel macOS 26 for pushes to `main`, pull requests, manual runs, and the daily schedule. Both runners check formatting, lint, secrets, dependencies, and tests, and build the CLI.

### Pre-merge verification

Every PR waits for one approval before CI builds and tests its packages. The version can stay the same.

1. Wait for routine validation and the release plan to pass. The release plan checks the changelog if the version increases.
2. Open the latest **CI** run. Review the commit and any workflow changes. Choose **Review deployments**, select **pre-merge-verification**, and choose **Approve and deploy** to start native package verification.
3. Four fresh runners build the archives with the mise action cache off. Each runner checks the checksum, unpacks the CLI and tests Herdr and Rex registration. Both Mac runners verify the ad hoc signature. CI then checks the complete archive set and its combined checksum manifest.
4. Wait for `merge-readiness`. It requires success from routine validation, the release plan, approval, every package job, and archive-set verification. A new push cancels the previous PR run and requires fresh approval.

| Native package runner | AMD64            | ARM64              |
| --------------------- | ---------------- | ------------------ |
| Linux                 | `ubuntu-24.04`   | `ubuntu-24.04-arm` |
| macOS                 | `macos-26-intel` | `macos-26`         |

Manual runs can test packages. Only the PR run reports `merge-readiness`. Scheduled runs skip packaging.

#### Repository settings

- Before pushing this workflow, configure the `pre-merge-verification` environment with a required maintainer reviewer. Allow the maintainer to review their own run, disable administrator bypass, and leave the environment free of secrets.
- Require the GitHub Actions `merge-readiness` check on `main`. Use strict checks so PRs must be up to date. Preserve the existing PR rules and leave the bypass list empty.
- Enable the required check only after the workflow can report it on every open PR targeting `main`. Check the current runs before changing branch rules.

### Validation tools

CI checks out full history and does not keep credentials. Keep inline CI scripts to five nonblank lines; use named Mise tasks for longer logic. Vale checks docs and comments in Go, Lua, JavaScript, YAML and TOML. Daily validation and dependency vulnerability audits start at 00:00 UTC. All workflow actions use full commit SHA pins. Lua, StyLua, Lua Language Server, Biome, shfmt, ShellCheck, actionlint, Gitleaks, and govulncheck have exact versions in `mise.toml`.

Missing tools and scanner errors fail validation. Gitleaks findings fail the scan, with matched secrets redacted. It scans committed history, including the code checked out by CI. It does not scan uncommitted files.

`govulncheck` fails when this code can reach a known security flaw. Alerts at the module level can stay info only. It needs access to the Go vulnerability database.

Run `mise run audit:host-tools` to check the tools this project uses. Use mise 2026.12.5 (the CI version) or later for `--no-global`. The task skips global tools and lists those it can't check. It fails if OSV flags a known flaw. Run it apart from `mise run validate`.

For full local checks, run:

```sh
mise run validate
```

`mise run test` needs Go, Node, Git, Worktrunk, Lua, and zsh on PATH. See the [test placement rules](../AGENTS.md#test-placement) for Go and Lua. The suites under [`apps/rex/tests/`](../apps/rex/tests/) cover actions, Amber registration, and the block UI. StyLua and Lua Language Server check the suites and runtime modules with Lua 5.1.

The Node tests live in `apps/cli/tests/` and `apps/herdr/tests/`. The release planner has a test alongside it in `scripts/`. The JavaScript code uses Node built-ins and has no npm dependencies to install.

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

- **Rex** requires the Rex CLI or the macOS app with its server installed. It checks registration, the block, and host routing on two short-lived Rex servers. The test stops both servers.
- **Herdr** requires `herdr-app` and `hc` on PATH. It opens the launcher panel in an isolated desktop window and verifies that Herdr adopts both tabs. It closes the test app and core afterward, and keeps the test directory and log if a check fails.

To exercise the Rex smoke test with Amber 0.2.5, set `WLR_AMBER_LUA` to the absolute path of that version's `amber.lua` and run `mise run smoke:rex`. The test first checks standalone registration, then switches the target server to Amber and runs the picker and host routing checks. It uses the current worktree as a local Amber plugin and needs no downloads.

Amber loads `apps/rex/rex/worktree_launcher.lua`. The CLI embeds the shared actions and block from `apps/rex/rex/worktree_launcher/`.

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

The launcher caches each project list by hostname and resolved project root. It scans on the first request and on the next request after the cache reaches 24 hours. The Rex block keeps the list while you search. Press Ctrl+R in the repo list to scan now. In Herdr, click **Refresh**. The launcher checks worktree status and checkout identity when you use those features.

Run the discovery and worktree benchmark from the checkout:

```sh
mise run benchmark:discovery -- --repos 100 --worktrees 10 --runs 5
```

The task builds the CLI and creates sample Git repos with a separate cache. It measures discovery on a cache miss, a cache hit, and a manual refresh. It also measures a fuzzy search that matches every sample repo. A separate fixture measures Git status for the worktree list and resolves one sample terminal directory per worktree. The task reports the median and range in milliseconds. It removes its fixtures and cache when done.

Results from Linux x64 on an AMD Ryzen 5 3550H on 2026-12-27. Times are medians of five runs in milliseconds.

| Repos | Cold     | Cache hit | Manual refresh | Fuzzy search |
| ----- | -------- | --------- | -------------- | ------------ |
| 25    | 65.23    | 6.68      | 67.98          | 7.62         |
| 100   | 206.01   | 8.05      | 205.75         | 7.10         |
| 500   | 1,129.66 | 10.77     | 1,161.80       | 10.06        |

| Worktrees | Worktree status | Checkout lookup |
| --------- | --------------- | --------------- |
| 1         | 20.42           | 10.68           |
| 10        | 87.53           | 38.29           |
| 50        | 437.35          | 187.27          |

The sample repos have nested folders and package manifests. Cold means no launcher cache. The OS file cache stays warm between runs. Times include CLI startup and JSON output. They exclude build time, setup, Rex session queries, UI rendering, and remote relay time.

## Capture launcher screenshots

Run this task on macOS:

```sh
mise run screenshots:herdr
```

The task builds the CLI from this checkout and saves the PNGs in `.artifacts/screenshots/herdr/`. Pass `-- --output DIRECTORY` to select another destination. Keep documentation images under `docs/screenshots/`.

### Command palette capture onboarding

**Install and open the signed [Peekaboo.app](https://github.com/openclaw/Peekaboo/releases/tag/v4.9.10) before running a native capture.** The app handles macOS permissions and hosts the Bridge. `mise -E capture install` adds the matching Peekaboo CLI. The project's default Mise tools include Node.js and FFmpeg.

Grant Screen Recording and Accessibility to Peekaboo.app. Open the app before capturing and quit it when finished. Run the capture tasks from the checkout with the Mac display unlocked.

To check permissions from the terminal, run `mise run capture:permissions`. This uses the version pinned by the project.

```sh
mise -E capture install
mise run screenshots:palette:herdr
mise run screenshots:palette:rex
```

Add `-- --output DIRECTORY` to change where the task saves the PNG files. The macOS-only palette tasks load the pinned capture environment internally and do not run in CI. The palette tasks launch disposable app copies in the background and leave the active window alone. If an app needs focus to open its palette, run the task with `-- --foreground` when you can switch away from your current window.

The Rex task captures the command palette with **Worktree Launcher…** in the results.

Add `-- --foreground --record` to try Peekaboo's window-only live capture. It uses the signed Bridge and needs no other permission grants. Keep the demo in front. Review the clip before sharing. The current Bridge can reject a popup when it resizes or return bad colours. Use still images and a labelled storyboard when live capture fails. To build a storyboard from the checked documentation images, run `mise run screenshots:storyboard`. It writes an MP4 under `.artifacts/screenshots/`.

Rex's palette search works with Accessibility input. If a palette field lacks it, the task uses Event Synthesizing. That needs Peekaboo's optional grant. If neither works, a PNG-only task waits for you to type `Worktree Launcher` in the demo window. Live recording needs one of these input methods.

The Herdr task starts a fresh app profile, a private Herdr Core socket, and sample checkouts. The Rex task launches a separate app copy in the same macOS login with its own configuration, state, and server socket. It verifies the app PID on that server before opening the palette. Both tasks require the signed Peekaboo.app Bridge and target the disposable window by process and window ID. Run one capture at a time.

### Herdr

Install `herdr-app` and `hc` before capturing. The task creates a separate app profile and Core server with sample repositories and a clean shell profile. A sample driver selects fields in the launcher and captures new branches, remote fetch, existing branches, fresh tabs, available programs, and the resulting shell space. It uses the CLI built for that run.

A fetch scene discovers a branch that exists only in the sample bare remote. It exports `fetch-remote.png` for the usage guide.

The last scene creates a real sample branch and worktree through the launcher. Agent menus reflect detected programs. The script does not start an agent.

One more scene opens a pre-existing checkout in its custom folder and checks that Git's worktree list stays unchanged. Its first screenshot stays in the sample directory.

Reopening that checkout must add a fresh terminal tab to the same space. The capture checks the space, tab count, and terminal identity. It exports this second opening as `fresh-tab.png`.

After creating the worktree, the capture opens a tab for it in the primary project's space. Next, it reopens the launcher. It checks that the launcher picks the project and base branch on its own before saving `current-space.png`. This catches stale lookups of the space's starting folder.

The script stops its app and core and prints the sample directory for inspection. It activates the sample window and skips the welcome screen and release notes.

`mise run screenshots` writes directly to `docs/screenshots/herdr/`. Use it to refresh the Herdr README images:

```sh
mise run screenshots
```

### Rex block demos

Use the [Rex Block Capture skill](../skills/rex-block-capture/SKILL.md) with a disposable Rex server and sample repos. Show the same changed workflow on the first three targets. Save a screenshot and a short recording for each target you cover.

| Target           | Capture source                              | Flows to show                                                      |
| ---------------- | ------------------------------------------- | ------------------------------------------------------------------ |
| macOS desktop    | Native Rex.app window                       | Check the overlay, native window controls, and pane focus          |
| Linux desktop    | Live Rex block in a 1280 × 800 browser view | Check the desktop overlay and keyboard navigation                  |
| iPhone portrait  | iPhone or simulated 430 × 932 viewport      | Check the launcher tab, mobile layout, and exact focus restoration |
| iPhone landscape | iPhone or simulated 932 × 430 viewport      | Repeat the mobile checks for changes to focus or layout            |

For pane resume, confirm Rex brings forward the original pane without creating a duplicate. For branch launch, show how to open an existing branch or fetch and select a base. Show the new worktree and use an agent fixture that labels the prompt it receives.

Use `rex block capture -b BLOCK --format html --trim` for the browser view. Resize the live block to match each viewport before driving the flow. Label browser renders and simulated mobile captures. Report missing targets, and verify native focus and keyboard behavior in a real client.

Install Chromium or Chrome to record the sample launcher flow. Run the task from the checkout:

```sh
mise install
mise run capture:rex:block
```

The task records live blocks in the browser and saves PNG and silent MP4 pairs under `dist/rex-block-capture/`. It covers desktop and both simulated iPhone orientations. Each demo searches for a repo and refreshes the worktree list. It then opens the branch picker, fetches with Ctrl+R and selects the new remote branch. The skill lists the host prerequisites and tool overrides.

On macOS, run `mise run capture:rex:native` after [native capture setup](#command-palette-capture-onboarding). Grant Screen Recording access for `screencapture` in your terminal. The task brings a disposable Rex.app window forward and records that region. Keep the demo window in front until recording ends. The task uses Rex Server 1.1 or later from `PATH` and sends Ctrl+Shift+G through Peekaboo. It saves `launcher-native.mp4` and a `*-native.png` for each step in the same output folder.

Play each exported clip and confirm that all steps are visible and the text is legible. Check that any hostnames and paths belong to the demo fixture. Report live capture as blocked if you can only save stills. Close each disposable session after capture.

Use one PR disclosure per topic. Put the native and preview variants together under that disclosure. With `gh pr edit --body-file`, put `![](PATH/TO/VIDEO.mp4)` on its own line and pass the matching file with `--attach`. Check that GitHub renders each video as a player inside its disclosure. Use ordinary links in the README when it points to demo files.

## Source layout

| File                              | Responsibility                                                          |
| --------------------------------- | ----------------------------------------------------------------------- |
| `apps/herdr/mod/main.js`          | Native overlay and keyboard controls                                    |
| `apps/herdr/mod/model.js`         | Form state, opening, and recovery                                       |
| `apps/herdr/mod/cli.js`           | JSON client; UI routing to the selected machine                         |
| `apps/cli/`                       | Go executable, argument parsing, and command dispatch                   |
| `apps/herdr/`                     | Herdr CLI workflow, Core integration, and desktop mod                   |
| `apps/rex/`                       | Rex custom block, Lua actions, and Go adapter                           |
| `packages/worktree/`              | Shared Git discovery, planning, Worktrunk creation, and agent arguments |
| `scripts/build-cli.sh`            | Build the standalone Go CLI                                             |
| `scripts/install-cli.sh`          | Install the standalone binary, or build it with Go first                |
| `apps/herdr/mod/config.js`        | Saved project roots                                                     |
| `apps/herdr/mod/journal.js`       | Recovery records, conflict matching, and stale-write protection         |
| `apps/herdr/install.go`           | Embedded Herdr mod registration, native check, and shortcut merge       |
| `apps/rex/install.go`             | Embedded Lua registration, configuration validation and reload          |
| `scripts/test-app.mjs`            | Interactive sample app                                                  |
| `scripts/capture-screenshots.mjs` | Herdr screenshots in a disposable app profile                           |

The installer distributes the mod's README with its code. Keep that guide self-contained. Repository-only images and guides belong in the root README.

## Release

**Core rule. GitHub owns the releases. `mise` owns the binaries. The app owns only its own integration.** Keep the CLI self-contained. Do not add custom package managers or release shell install scripts. Do not add separate installs for agent skills.

1. Set the version in `package.json`. Check it with `worktree-launcher --version`. Write the release notes in a matching `## [VERSION]` section in [CHANGELOG.md](../CHANGELOG.md). Leave the date off while the release is in review. Use `## [VERSION] - YYYY-MM-DD` once you know the release date.
2. Run formatting, linting, tests, security/dependency audits and a native smoke test for affected integrations. Merge the version bump and notes to `main`.
3. CI compares versions against the base of a push to `main` or a PR. The first version on an existing base can start a release. No release starts for a new Git branch with no base commit, a decrease or an unchanged version. [Changelog Reader](https://github.com/mindsers/changelog-reader-action) checks Keep a Changelog format and reads the matching notes. A version bump needs nonempty notes. For a patch bump, use only the Fixed or Security sections. Other PRs do not need a new version or notes. Fresh GitHub-hosted native runners build the standalone CLI with pinned mise tooling. They run on Linux and macOS for ARM64 and AMD64. Each runner checks the archive and runs the native CLI. It uploads the archive with its SHA256 sum. This project does not support Windows.
4. A version increase on a push to `main` starts fresh native packaging and verification of the merged commit. CI uses the archives from that run. The combined `SHA256SUMS` must match all four nonempty archives byte for byte. `mise run release:prepare` checks the archives and pushes the exact tag without force. Then [GH Release](https://github.com/softprops/action-gh-release) uploads the archives and checksum to a draft and publishes it. CI checks the tag, immutable release, asset names and signed release attestation with the pinned GitHub CLI. After a new release, it checks each asset against the files from CI. GitHub also supplies source ZIP and tar.gz downloads. Never attach local builds as official release assets.

Go to **Settings → General → Releases** and turn on immutable releases. Turn on security and Dependabot alerts. Leave auto update PRs off. Checks for dependencies run each day at 00:00 UTC. If a publish fails, rerun the same version-bump workflow. It can resume a matching draft. It will never change a published release. If new code merges instead, bump the version again. See `mise run test:release` for the local safety tests.

To install, prefer `mise use -g github:jeremyhiggs/worktree-launcher@VERSION`. Without `mise`, you can still use a manual verified download. Run `worktree-launcher register herdr|rex` as a separate step with the current binary. That command checks the new config first. It keeps all other settings intact. You can run it more than once with the same result. It also reloads the app when the app supports it. Run the register command again after any version upgrade. Read the built-in agent guide with `worktree-launcher --skill`.

On remote hosts, install the same pinned version on the host that runs it. If that host has no `mise` or release access, copy the verified platform archive to it. Then register it there. See [package installation and dependencies](packages.md).

## CLI builds

Herdr and Rex both use the standalone CLI. It builds with CGO disabled.

For a CLI-only build, run `mise install go` and then `mise run build:cli`. The build needs no C compiler or graphical SDK. The output is `dist/worktree-launcher`. It needs no Go or Node runtime. Git operations use `git` and `wt`. Session commands use `hc` for Herdr or `rex` and the installed actions for Rex.

To build for other platforms, set Go's build variables:

```sh
GOOS=linux GOARCH=amd64 mise run build:cli -- --output dist/worktree-launcher-linux-amd64
```

Git ignores build outputs. Node runs the UI tests, captures, and package checks. Registration uses Go only. CLI tests build the actual Go executable and use real Git/Worktrunk with a core protocol fixture. Go tests cover Git safety and core session matching.

Standalone Herdr commands use `HC_SOCKET` or `HC_SESSION`. The Herdr UI reads `core_id` from the context API and supplies it in creation and opening requests. The CLI checks that the running core still has that ID, including when environment selectors are absent. A mismatched ID fails before mutation. Standalone Rex commands use the current `REX_BLOCK` or a verified local endpoint supplied via `--target`.

The launcher never starts a core. Tests use isolated environments. Backend calls turn off Worktrunk project hooks.

Use `worktree-launcher --skill` to see JSON actions and response shapes. Each API call takes one JSON argument with no shell interpolation. The UI only selects and focuses the terminal it gets back. It does not create sessions itself.
