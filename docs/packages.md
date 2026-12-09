# Release binaries and installation

Each release from v0.3.1 contains a portable CLI, embedded Herdr and Rex integrations, the optional Rex panel under `libexec/`, and SHA256 checksums.

## Install and register

Run setup on the host from its home directory:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.3.1
```

Start the app or server, then choose one registration command:

| Target | Command |
| --- | --- |
| Herdr desktop | `mise x -- worktree-launcher register herdr` |
| Rex desktop | `mise x -- worktree-launcher register rex` |
| Rex remote/headless | `mise x -- worktree-launcher register rex-server` |
| Herdr Core only | No registration |

Registration uses the installed executable, preserves unrelated configuration and is idempotent. Open **Worktree Launcher** from the app's command palette. Repeat registration after upgrading to a new version, before removing the old one. For project-level mise overrides, explicitly select the intended release with `mise x github:jeremyhiggs/worktree-launcher@VERSION -- worktree-launcher register TARGET`.

### Requirements

- On each checkout host: Git and, for creation, Worktrunk (`wt`). Install Worktrunk with `mise use -g worktrunk@latest` if missing.
- Herdr: running Core (`hc`); desktop registration also needs `herdr-app`. Remote Core hosts need the CLI, not the mod.
- Rex: running server and `rex`. `register rex` enables the bundled panel when its runtime check passes (macOS 15+ or Linux with compatible glibc, OpenGL and display libraries (built on Ubuntu 24.04)). `register rex-server` skips panel checks. The CLI has no graphics dependencies.

No Go, Node, Lua interpreter or compiler is needed. Install coding agents separately. Rex reports missing Git and Worktrunk; it captures the registering shell's PATH unless `--path` is supplied. Run registration from the home directory, not a project directory.

## Manual installation without mise

Download the matching archive and `SHA256SUMS` from [GitHub Releases](https://github.com/jeremyhiggs/worktree-launcher/releases):

| Archive | Platform |
| --- | --- |
| `worktree-launcher-darwin-arm64.tar.gz` | Apple Silicon Mac |
| `worktree-launcher-darwin-amd64.tar.gz` | Intel Mac |
| `worktree-launcher-linux-arm64.tar.gz` | ARM64 Linux |
| `worktree-launcher-linux-amd64.tar.gz` | AMD64 Linux |

1. Compute the archive's digest with `sha256sum ARCHIVE` (Linux) or `shasum -a 256 ARCHIVE` (macOS). Compare it with the exact archive entry in `SHA256SUMS`. Stop if it is missing or differs.
2. Extract into a new version-specific directory, such as `~/.local/share/worktree-launcher/0.3.1`. Keep `libexec/` next to the executable.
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

The panel build requires the macOS 26 SDK or Linux Fyne development libraries. The executable and panel are in `dist/worktree-launcher` and `dist/libexec/`. Register the built executable directly.

Only GitHub CI produces official release assets. See the [release procedure](development.md#release).
