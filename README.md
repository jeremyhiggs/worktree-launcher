# Worktree Launcher

Create or reopen a Git worktree and start a shell or coding agent in **Herdr** or **Rex**. Both integrations use Git and Worktrunk on the machine that holds the checkout.

Choose a project and a new or existing branch. You can refresh a Git remote, review the destination, and give an agent an initial prompt. The launcher preserves the primary checkout and reuses a worktree already checked out for that branch.

| Use it with | Install from source | Open |
| --- | --- | --- |
| [Herdr](docs/herdr-worktree-launcher.md) | `mise run install:cli` and `mise run install:herdr` | **⌘⇧P** → **Worktree Launcher: Launch Panel…**, or **⌘⇧G** |
| [Rex desktop](docs/rex-worktree-launcher.md) | `mise run install:rex` on the Rex server host | **⌘⇧P** → **Worktree Launcher: Launch…** or **Launch Panel…** |
| [Rex headless](docs/rex-worktree-launcher.md#remote-and-headless-hosts) | `mise run install:rex-headless` on the Rex server host | **Worktree Launcher: Launch…** from a connected Rex client |
| Terminal | `mise run install:cli` | `worktree-launcher new BRANCH` or `worktree-launcher open BRANCH` |

**GitHub releases are source-only to avoid code-signing issues with prebuilt macOS executables.** Download the release’s **Source code** archive or check out its Git tag. Run `mise trust` and `mise install` in the source directory, then run the installer for your integration. For a headless Rex host, follow the [minimal installation steps](docs/rex-worktree-launcher.md#remote-and-headless-hosts) instead. See the [changelog](CHANGELOG.md) for release notes.

## Choose a terminal launch target

`new` and `open` detect Herdr from `HC_SOCKET` or `HC_SESSION` and Rex from `REX_BLOCK`. If neither or both are set, the launcher asks for a target before changing Git. For scripts and `--json`, pass `--target` when the context is missing or ambiguous. An explicit target also overrides the current terminal context.

```sh
worktree-launcher new feature/search --target herdr:default
worktree-launcher open feature/search --target 'rex:unix:///path/to/rex.sock#SESSION_ID'
```

Use the name or absolute socket path of a running Herdr core. For Rex, supply the local server socket and optionally add `#SESSION_ID` to open a tab in that session. [Herdr CLI guide](docs/herdr-worktree-launcher.md#use-the-terminal-cli) · [Rex CLI guide](docs/rex-worktree-launcher.md#automate-from-a-terminal)

## Herdr

Open the panel in Herdr to select a local or connected machine, create a worktree, and open a tab in the matching Herdr space. Herdr shows an in-app toast when a worktree is created. The [Herdr guide](docs/herdr-worktree-launcher.md) covers installation, the CLI, remote machines, and keyboard controls.

![Herdr panel creating feature/rate-limits from main in a sample project](docs/screenshots/herdr/new-branch.png)

## Rex

Use **Launch…** for keyboard-driven pickers, including from compatible mobile clients. Choose a connected Rex host that has Worktree Launcher installed to browse its projects and launch there. Use **Launch Panel…** for the graphical form on the server's local desktop. Creation sends a desktop notification on the selected server host. The [Rex guide](docs/rex-worktree-launcher.md) covers installation, server settings, the panel, and automation.

![Rex macOS panel showing project, branch, action, and launch program for a sample repository](docs/screenshots/rex/rex-launcher.png)

## Development

See [development and releases](docs/development.md) and the [validation report](docs/validation/worktree-launcher.md). The screenshots use disposable sample repositories.

License [MIT](LICENSE).
