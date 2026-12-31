# Worktree Launcher

Create or reopen Git worktrees in **Herdr** or **Rex**, locally or on a connected host. Choose a project, branch, shell or coding agent, and an optional initial prompt. Existing worktrees keep their paths and the primary checkout stays unchanged.

## Install

> [!IMPORTANT]
> The Rex integration requires **Rex Server 1.1 or later** with API revision 65 or later and block plugin support on each Rex host. Check the connected server with `rex --autostart=false whoami --json`.
> Rex Server 1.1 is currently available on the [Preview channel](https://www.superlogical.com/rex/changelog?platform=server).

Install the CLI on each checkout host (macOS or Linux, ARM64 or AMD64). Set it up from your home directory to avoid project mise overrides:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.5.0
```

You need Git. To create worktrees, install [Worktrunk](https://worktrunk.dev/) (`wt`) if you do not have it:

```sh
mise use -g worktrunk@latest
```

Start the app or server. Register the integration on its host:

| Integration   | Registration                                 |
| ------------- | -------------------------------------------- |
| Herdr desktop | `mise x -- worktree-launcher register herdr` |
| Rex server    | `mise x -- worktree-launcher register rex`   |

Skip registration on Herdr Core-only hosts. For Rex, use the command above or [register with Amber](docs/rex-worktree-launcher.md#install-with-amber) on each server. Search the app’s command palette for **Worktree Launcher**. If you register with the CLI, run it again after each upgrade.

See [the package guide](docs/packages.md) for requirements, downloads, upgrades and source builds.

For setup help, run `mise x -- worktree-launcher register --help`. For agent instructions, run `mise x -- worktree-launcher --skill`.

## Herdr

Open **Worktree Launcher: Launch Panel…** to select a machine and checkout. Reopening an existing worktree adds a new tab in its space. See the [Herdr guide](docs/herdr-worktree-launcher.md).

![Herdr panel creating a branch in a sample project](docs/screenshots/herdr/new-branch.png)

## Rex

Choose **Worktree Launcher…** in Rex to search repos and resume worktrees. See the [Rex guide](docs/rex-worktree-launcher.md).

- [macOS demo of repo search and pane resume](docs/demos/rex-macos-workspaces.mp4)
- [macOS demo of fetching a branch and creating a worktree](docs/demos/rex-macos-create-worktree.mp4)

To record launcher demos from a checkout, see the [Rex Block Capture skill](skills/rex-block-capture/SKILL.md).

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
