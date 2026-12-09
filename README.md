# Worktree Launcher

Create or reopen Git worktrees in **Herdr** or **Rex**, locally or on a connected host. Choose a project, branch, shell or coding agent, and an optional initial prompt. Existing worktrees keep their paths and the primary checkout stays unchanged.

## Install

Install the CLI on each checkout host (macOS or Linux, ARM64 or AMD64). Run setup from your home directory so project-level mise configuration does not override the installed version:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.3.1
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

For CLI-only Herdr Core hosts, skip registration. Rex CLI launches require either Rex registration. Open the app's command palette and search for **Worktree Launcher**. Repeat registration after upgrades.

See [installation details](docs/packages.md) for what you need, manual downloads, upgrades, and source builds. Run `mise x -- worktree-launcher register --help` for setup help. Run `mise x -- worktree-launcher --skill` for agent guides.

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
