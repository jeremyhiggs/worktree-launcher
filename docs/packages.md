# Release binaries and installation

Each release from v0.4.1 on ships a portable CLI and SHA256 checksums. It also bundles built-in Herdr and Rex support. The optional Rex panel sits under `libexec/`.

## Install and register

Run setup on the host from its home directory:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.4.1
```

Start the app or server, then choose one registration command:

| Target              | Command                                           |
| ------------------- | ------------------------------------------------- |
| Herdr desktop       | `mise x -- worktree-launcher register herdr`      |
| Rex desktop         | `mise x -- worktree-launcher register rex`        |
| Rex remote/headless | `mise x -- worktree-launcher register rex-server` |
| Herdr Core only     | No registration                                   |

The `register` command uses the installed binary. It leaves other settings alone, and you can run it again safely. Open **Worktree Launcher** from the app's command palette. Run `register` again after you upgrade, before you remove the old one. If a project overrides mise, pick the release you want with `mise x github:jeremyhiggs/worktree-launcher@VERSION -- worktree-launcher register TARGET`.

### Requirements

- On each checkout host: Git and, for creation, Worktrunk (`wt`). Install Worktrunk with `mise use -g worktrunk@latest` if missing.
- Herdr needs a running Core (`hc`), and desktop setup also needs `herdr-app`. Remote Core hosts need the CLI, not the mod.
- Rex needs a running server and `rex`. `register rex` turns on the bundled panel when its runtime check passes. The panel needs macOS 15+, or Linux with compatible glibc, OpenGL, and display libraries (built on Ubuntu 24.04). `register rex-server` skips panel checks. The CLI needs no graphics libraries.

You do not need Go, Node, Lua, or a compiler. Install coding agents on their own. Rex reports missing Git and Worktrunk. It saves your shell's `PATH` unless you pass `--path`. Run `register` from your home directory, not inside a project.

## Manual installation without mise

Download the matching archive and `SHA256SUMS` from [GitHub Releases](https://github.com/jeremyhiggs/worktree-launcher/releases):

| Archive                                 | Platform          |
| --------------------------------------- | ----------------- |
| `worktree-launcher-darwin-arm64.tar.gz` | Apple Silicon Mac |
| `worktree-launcher-darwin-amd64.tar.gz` | Intel Mac         |
| `worktree-launcher-linux-arm64.tar.gz`  | ARM64 Linux       |
| `worktree-launcher-linux-amd64.tar.gz`  | AMD64 Linux       |

1. Compute the archive's digest with `sha256sum ARCHIVE` (Linux) or `shasum -a 256 ARCHIVE` (macOS). Compare it with the exact archive entry in `SHA256SUMS`. Stop if the entry is missing or does not match.
2. Extract into a new version-specific directory, such as `~/.local/share/worktree-launcher/0.4.1`. Keep `libexec/` next to the executable.
3. From your home directory, run the new executable by its absolute path with `--version` and `register TARGET`. If you use Herdr Core without the desktop mod, skip registration.
4. Add the new executable's directory to PATH. On upgrade, keep the old installation until registration and verification succeed.

For offline hosts, transfer the verified archive. Run `worktree-launcher --skill` on an installed device for agent-assisted remote setup.

CI ad-hoc signs the macOS binaries; they are not Developer ID-signed or notarized. If Gatekeeper blocks them, build from source. Do not disable system security checks.

## Build from source

Check out the release tag and use the locked mise toolchain:

```sh
mise trust
mise install go
mise run build:cli
# Optional Rex panel:
mise install node
mise run build:rex
```

To build the panel, you need the macOS 26 SDK or Linux Fyne dev libraries. The build puts the CLI in `dist/worktree-launcher` and the panel in `dist/libexec/`. You can register that binary directly.

Only GitHub CI builds official release files. Read the [release procedure](development.md#release) to see how it works.
