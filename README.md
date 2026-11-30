# Worktree Launcher

Create or reopen a Git worktree and start a shell or coding agent in **Herdr** or **Rex**. Both integrations use Git and Worktrunk on the machine that holds the checkout.

Choose a project and a new or existing branch. You can refresh a Git remote, review the destination, and give an agent an initial prompt. The launcher preserves the primary checkout and reuses a worktree already checked out for that branch.

| Use it with | Install from source | Open |
| --- | --- | --- |
| [Herdr](docs/herdr-worktree-launcher.md) | `mise run install:cli` and `mise run install:herdr` | **⌘⇧P** → **Worktree Launcher: Launch Panel…**, or **⌘⇧G** |
| [Rex](docs/rex-worktree-launcher.md) | `mise run install:rex` on the Rex server host | **⌘⇧P** → **Worktree Launcher: Launch…** or **Launch Panel…** |
| [Terminal](docs/herdr-worktree-launcher.md#use-the-terminal-cli) | `mise run install:cli` | `worktree-launcher --help` for Herdr session commands. For Rex, use the [named Rex actions](docs/rex-worktree-launcher.md#automate-from-a-terminal). |

**GitHub releases are source-only to avoid code-signing issues with prebuilt macOS executables.** Download the release’s **Source code** archive or check out its Git tag. Run `mise trust` and `mise install` in the source directory, then run the installer for your integration. See the [changelog](CHANGELOG.md) for release notes.

## Herdr

Open the panel in Herdr to select a local or connected machine, create a worktree, and open a tab in the matching Herdr space. Herdr shows an in-app toast when a worktree is created. The [Herdr guide](docs/herdr-worktree-launcher.md) covers installation, the CLI, remote machines, and keyboard controls.

![Herdr panel creating feature/rate-limits from main in a sample project](docs/screenshots/herdr/new-branch.png)

## Rex

Use **Launch…** for keyboard-driven pickers, including from compatible mobile clients. Use **Launch Panel…** for the graphical form on the server's local desktop. The panel opens the selected checkout in Rex. Creation sends a desktop notification on the server host. The [Rex guide](docs/rex-worktree-launcher.md) covers installation, server settings, the panel, and automation.

![Rex macOS panel showing project, branch, action, and launch program for a sample repository](docs/screenshots/rex/rex-launcher.png)

## Development

See [development and releases](docs/development.md) and the [validation report](docs/validation/worktree-launcher.md). The screenshots use disposable sample repositories.

License [MIT](LICENSE).
