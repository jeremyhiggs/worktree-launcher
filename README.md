# Worktree Launcher

Create or reopen Git worktrees in **Herdr** or **Rex**, locally or on a connected host. Choose a project, branch, shell or coding agent, and an optional initial prompt. Existing worktrees keep their paths and the primary checkout stays unchanged.

## Install

Install the CLI on each checkout host (macOS or Linux, ARM64 or AMD64). Set it up from your home directory to avoid project mise overrides:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.4.0
```

You need Git. To create worktrees, install [Worktrunk](https://worktrunk.dev/) (`wt`) if you do not have it:

```sh
mise use -g worktrunk@latest
```

Start the app or server. Register the integration on its host:

| Integration         | Registration                                      |
| ------------------- | ------------------------------------------------- |
| Herdr desktop       | `mise x -- worktree-launcher register herdr`      |
| Rex desktop         | `mise x -- worktree-launcher register rex`        |
| Rex remote/headless | `mise x -- worktree-launcher register rex-server` |

Skip registration on Herdr Core-only hosts. Rex CLI launches still need one of the Rex registrations. Search the app’s command palette for **Worktree Launcher**. Register again after each upgrade.

See [the package guide](docs/packages.md) for requirements, downloads, upgrades and source builds.

For setup help, run `mise x -- worktree-launcher register --help`. For agent instructions, run `mise x -- worktree-launcher --skill`.

[Watch the 0.4.0 feature storyboard (20 s)](docs/screenshots/worktree-launcher-storyboard.mp4). This clip uses still images.

## Herdr

Open **Worktree Launcher: Launch Panel…** to select a machine and checkout. Reopening an existing worktree adds a new tab in its space. See the [Herdr guide](docs/herdr-worktree-launcher.md).

![Herdr panel creating a branch in a sample project](docs/screenshots/herdr/new-branch.png)

## Rex

Use **Worktree Launcher: Launch…** for native pickers on local or remote servers, including mobile clients. Use **Launch Panel…** for the graphical form on the server's local desktop. See the [Rex guide](docs/rex-worktree-launcher.md).

![Rex macOS launcher](docs/screenshots/rex/rex-launcher.png)

## Terminal CLI

`new` and `open` detect Herdr from `HC_SOCKET`/`HC_SESSION` and Rex from `REX_BLOCK`. Use `--target` to override or resolve ambiguous context:

```sh
worktree-launcher new feature/search --target herdr:default
worktree-launcher open feature/search --target 'rex:unix:///path/to/rex.sock#SESSION_ID'
```

Run on the checkout host. See [Herdr CLI](docs/herdr-worktree-launcher.md#use-the-terminal-cli) or [Rex CLI](docs/rex-worktree-launcher.md#automate-from-a-terminal).

- [Changelog](CHANGELOG.md)
- [Development and release process](docs/development.md)
- [Validation](docs/validation/worktree-launcher.md)
- [MIT license](LICENSE)
