# Build and test packages locally

Worktree Launcher releases contain source code. Start with the [installation commands](https://github.com/jeremyhiggs/worktree-launcher#readme) for your integration.

For local package testing, run `mise run package`. It builds four standalone CLI archives, a Herdr mod archive, and `SHA256SUMS` in `dist/packages/`. From that directory, run `sha256sum -c SHA256SUMS` on Linux, or `shasum -a 256 -c SHA256SUMS` on macOS, before extracting the archives.

When preparing a release, use a fresh output directory to avoid mixing archives from different versions. For example, run `mise run package -- --output dist/releases/vVERSION`, then `mise run test:package -- dist/releases/vVERSION`, replacing `VERSION` with the release version.

## CLI

Choose `darwin` for macOS or `linux` for Linux. Choose `arm64` for Apple Silicon or ARM Linux, and `amd64` for Intel or AMD machines.

Extract the archive and enter its directory. Then run:

```sh
mise trust
mise run install:cli
```

The installer detects the bundled executable. It needs no Go installation. It installs the command in `~/.local/bin`; add that directory to PATH. Run the same command again to update it. An unrelated existing command is preserved.

The archive also includes `./scripts/install-cli.sh` for shells without mise or Node.

Use `worktree-launcher` in scripts. Reinstalling removes the symlink created by earlier installers for `herdr-worktree-launcher`. The executable needs no Go or Node runtime. It uses Git and Worktrunk (`wt`). Herdr session commands also need Herdr Core (`hc`) on PATH. The Rex installer bundles its own copy of the helper.

If Worktrunk is not already on PATH, [mise](https://mise.jdx.dev/getting-started.html) can supply a personal default:

```sh
mise use --global worktrunk@latest
```

No global change is needed if `wt` already works. Activate mise in the shell used by Herdr to use a mise-managed default. Git is already available on macOS. Use your existing `hc`, or obtain it through Herdr's installer. Mise's `herdr` registry entry installs the separate TUI, not `hc`.

The CLI detects Herdr from `HC_SOCKET` or `HC_SESSION` and Rex from `REX_BLOCK`. Pass `--target` to choose a core or server explicitly. If neither or both contexts are set, the CLI asks for a target in an interactive terminal. Scripts and `--json` require `--target` in that case. Rex launches require the installed [Rex actions](https://github.com/jeremyhiggs/worktree-launcher/blob/main/docs/rex-worktree-launcher.md#automate-from-a-terminal).

```sh
worktree-launcher --help
worktree-launcher --skill
```

`new` and `open` infer the repository from your current directory. Use `--checkout PATH` to select a checkout explicitly or run from elsewhere. Add `--fetch origin` (or another configured remote) to refresh branches before creation or opening. Fetch failure stops the command. `USAGE.txt` lists commands and options.

## Rex launcher

Use the release source archive or Git tag to install the Rex actions and their bundled helper on each Rex server. A headless host does not need the graphical panel or the standalone CLI; follow the [remote and headless installation steps](https://github.com/jeremyhiggs/worktree-launcher/blob/main/docs/rex-worktree-launcher.md#remote-and-headless-hosts).

## Herdr desktop mod

Install the CLI and its dependencies on each target machine first. Extract `worktree-launcher-mod.tar.gz` and enter its directory.

With Node 24 or newer and `herdr-app` on PATH, run:

```sh
mise trust
mise run install:herdr
```

To provide Node through mise for a single installation, run `mise exec node@24 -- node scripts/install-mod.mjs`. The mod archive contains the installer and source files.

Run the same command again to update the mod. Saved roots and existing settings are preserved. The installer checks native loading before replacing installed code or settings and assigns Command+Shift+G. Use `--no-shortcut` to preserve a different binding.

Avoid editing project roots or keybindings while installation is running. Concurrent edits to existing settings files can be overwritten because the conflict check and write are separate.

You can also run `node scripts/install-mod.mjs` directly with Node 24 or newer.

Node is required only for this installer. The running mod calls the standalone CLI. The mod supplies a verified running core ID automatically. No manual core environment export is required for the desktop UI.

The installed mod's README describes project roots, branch selection, remote fetch, agents, and recovery. Packages contain no personal settings or saved operation records.
