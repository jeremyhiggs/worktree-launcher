# Release binaries and installation

Every GitHub release from v0.3.1 contains one platform archive for each supported system plus `SHA256SUMS`. The CLI embeds the Herdr JavaScript mod, Rex Lua module and agent instructions; the same archive contains the optional native Rex panel under `libexec/`. The panel is not launched or registered on headless hosts.

| Archive | Platform |
| --- | --- |
| `worktree-launcher-darwin-arm64.tar.gz` | Apple Silicon Mac |
| `worktree-launcher-darwin-amd64.tar.gz` | Intel Mac |
| `worktree-launcher-linux-arm64.tar.gz` | ARM64 Linux |
| `worktree-launcher-linux-amd64.tar.gz` | AMD64 Linux |

## Install and register

Install the CLI with [mise](https://mise.jdx.dev/getting-started.html):

```sh
mise use -g github:jeremyhiggs/worktree-launcher@0.3.1
```

Run `mise x -- worktree-launcher register --help` for first-time setup instructions. Choose the registration command for the installed version, if needed:

| Target | Command | What it does |
| --- | --- | --- |
| CLI only (Herdr) | None | Use the executable with a running Herdr Core; Rex requires registration |
| Herdr | `mise x -- worktree-launcher register herdr` | Copy the embedded native mod; validate with `herdr-app check`; register the palette entry and shortcut |
| Rex | `mise x -- worktree-launcher register rex` | Register the Lua actions and the bundled desktop panel if its executable and runtime are available; otherwise register the palette only |
| Rex server | `mise x -- worktree-launcher register rex-server` | Register the embedded Lua actions; validate and reload Rex without checking or registering a graphical panel |

Register on the actual machine running Herdr or the Rex server. A remote Herdr Core host only needs the CLI and runtime tools, not the desktop mod. A remote Rex host normally needs `register rex-server`, even if the connected client has a graphical desktop. Registration pins the currently installed version's absolute executable path, preserves unrelated configuration, and is idempotent. Upgrade with `mise use -g github:jeremyhiggs/worktree-launcher@NEW_VERSION`, then repeat the appropriate registration before removing the previous version.

Git must be available on the checkout host; Worktrunk (`wt`) is needed to create worktrees. Herdr also needs its running Core (`hc`); Herdr registration requires `herdr-app`. Rex requires a running local server and its `rex` command. Coding agents are optional and separately installed. For missing Worktrunk, use `mise use -g worktrunk@latest`. Rex registration captures the installing shell's PATH unless an explicit `--path` is configured, then checks the registered helper for Git and Worktrunk availability. It reports missing tools without installing system packages.

The CLI and both embedded integrations need **no Go, Node, Lua interpreter, compiler or graphical SDK** on the target. Rex's Lua runs inside the server, and Herdr renders the mod. Only the optional Rex desktop panel needs a graphical desktop: macOS 15 or later, or Linux with a compatible glibc, OpenGL and display runtime (built on Ubuntu 24.04). Linux desktop development headers are only needed to build from source.

## Manual installation without mise

Download the matching archive and `SHA256SUMS` from the [release](https://github.com/jeremyhiggs/worktree-launcher/releases). Verify the selected archive against its manifest entry, then extract it:

- Linux: `sha256sum --check --ignore-missing SHA256SUMS`
- macOS: `shasum -a 256 -c --ignore-missing SHA256SUMS`

Keep the extracted directory in a stable location and add it to your PATH. Run `worktree-launcher --version` and then the appropriate `worktree-launcher register ...` command directly. Keep `libexec/` adjacent to the CLI if using the Rex desktop panel. Registration does not copy or manage the CLI binary. The embedded agent guide is available with `worktree-launcher --skill`.

For hosts without release access, transfer the same verified platform archive to the checkout host, extract it, and register there.

macOS release executables and the app bundle are ad-hoc signed by CI, not Developer ID-signed or Apple-notarized. Gatekeeper may block downloaded code. Use a local source build if your system does not allow the release; do not disable system security checks.

## Build from source

Check out the release tag and use the locked mise toolchain. The CLI needs Go only; the optional panel additionally needs Node for its build script, plus Xcode or Command Line Tools with the macOS 26 SDK, or the Linux Fyne development libraries.

```sh
mise trust
mise install go
mise run build:cli
# Optional, for Rex desktop:
mise install node
mise run build:rex
```

The output is `dist/worktree-launcher` with the optional panel in `dist/libexec/`. Keep these together, place the directory on PATH, and run the chosen registration command. For local development the tasks `mise run register:herdr`, `mise run register:rex-server` and `mise run register:rex` build and register from the checkout. These tasks are not release package managers.

## Test packaging

Run `mise run package` on the host platform. It builds the CLI and native Rex panel, creates a platform archive, and writes its checksum in `dist/packages/`. Run `mise run test:package` to verify and execute the extracted binary against disposable integration fixtures. To use a fresh output directory, run `mise run package -- --output dist/releases/vVERSION` and `mise run test:package -- dist/releases/vVERSION`.

Official release assets are built only by GitHub CI. See the [release procedure](development.md#release).
