# Worktree Launcher

Create or reopen a Git worktree and start a shell or coding agent in **Herdr** or **Rex**. Both integrations use Git and Worktrunk on the machine that holds the checkout.

Choose a project and a new or existing branch. You can refresh a Git remote, review the destination, and give an agent an initial prompt. The launcher preserves the primary checkout and reuses a worktree already checked out for that branch.

## Install

Install the same version of the CLI on each machine that will run Worktree Launcher (macOS or Linux, ARM64 or AMD64). The examples use v0.3.1; select the release you want:

```sh
mise use -g github:jeremyhiggs/worktree-launcher@0.3.1
```

Mise selects and verifies the platform archive. Git must be available on each checkout host; [Worktrunk](https://worktrunk.dev/) (`wt`) is needed for creation. If needed, install Worktrunk with `mise use -g worktrunk@latest`.

Choose one optional integration after installing the CLI:

| Use it with | Registration | Additional requirements |
| --- | --- | --- |
| Terminal only | None | Running Herdr Core (`hc`) or Rex server for session launching; Rex requires palette registration |
| [Herdr desktop](docs/herdr-worktree-launcher.md) | `mise x -- worktree-launcher register herdr` | Herdr app (`herdr-app`) and Core (`hc`) |
| [Rex](docs/rex-worktree-launcher.md) | `mise x -- worktree-launcher register rex` | Running local Rex server and `rex`; enables the desktop panel when its runtime check passes |
| [Rex server](docs/rex-worktree-launcher.md#remote-and-headless-hosts) | `mise x -- worktree-launcher register rex-server` | Running local Rex server and `rex`; native palette only, no desktop requirements |

Registration uses the already installed executable, validates and updates only its integration, and reloads configuration where supported. Repeat it after installing a new CLI version. Open Worktree Launcher from the application’s command palette; no Node, Go, compiler, or graphics SDK is needed to install release binaries. Only the optional Linux panel needs system graphics runtime libraries. Rex registration checks Git and Worktrunk on the server and reports missing tools; desktop registration falls back to the native palette if the panel cannot run.

For manual downloads, checksums, macOS signing limitations, and source builds, see the [package guide](docs/packages.md). See the [changelog](CHANGELOG.md) for changes.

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
