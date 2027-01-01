# Worktree Launcher

Open a Git branch in its own directory and start a shell or coding agent there. Your current checkout and its uncommitted changes stay in place. Use **Rex** or **Herdr** on your machine or a connected host.

[Create a worktree](docs/usage.md#create-a-worktree-for-a-new-branch) · [Fetch a missing branch](docs/usage.md#fetch-a-branch-you-cant-see) · [Resume work](docs/usage.md#return-to-a-worktree) · [Keyboard shortcuts](docs/usage.md#keyboard-shortcuts)

## Install

On each Mac or Linux host that holds your repositories, install Git and [mise](https://mise.jdx.dev/). You need [Worktrunk](https://worktrunk.dev/) (`wt`) to create worktrees. Skip its install command if you have it.

Run setup outside projects that pin a different version in mise. Use the same folder for both install and registration.

```sh
mise use -g worktrunk@latest
mise use -g github:jeremyhiggs/worktree-launcher@latest
```

Start your app or server. Run the command for your setup after each install or upgrade. The Rex shortcut needs Worktree Launcher 0.5.0 or later. Check the installed release with `mise x -- worktree-launcher --version`.

| Where                                   | Command                                      | Open the launcher           |
| --------------------------------------- | -------------------------------------------- | --------------------------- |
| Rex server                              | `mise x -- worktree-launcher register rex`   | Ctrl+Shift+G                |
| Herdr desktop                           | `mise x -- worktree-launcher register herdr` | ⌘⇧G                         |
| Herdr Core host without the desktop app | Skip registration                            | Select the machine in Herdr |

Rex requires **Rex Server 1.1 or later**, API revision 65 or later and block plugin support. Check the running server with `rex --autostart=false whoami --json`. Herdr needs a running Core (`hc`) on each checkout host.

See how to [install by hand](docs/packages.md), [use Amber](docs/rex-worktree-launcher.md#install-with-amber) or [set up a remote host](docs/usage.md#work-on-another-machine).

## Open your first worktree

Open **Worktree Launcher** from the command palette in a Git checkout. Choose **New Worktree…** in Rex or **New branch** in Herdr. Pick a base such as `main`, name the branch and choose **Shell**. Check the destination before you confirm.

Prefer the terminal? Run `worktree-launcher new feature/search --base main` in a Rex or Herdr terminal inside your repository.

Read the [usage guide](docs/usage.md) to open an existing branch, start an agent or work on another host.

[What changed](CHANGELOG.md) · [Build and release](docs/development.md) · [Past test results](docs/validation/worktree-launcher.md) · [MIT license](LICENSE)
