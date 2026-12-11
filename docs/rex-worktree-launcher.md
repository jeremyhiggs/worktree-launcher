# Worktree Launcher for Rex

You can use native pickers in a local or remote Rex session. The optional GUI panel runs on the server's local desktop.

## Install

Install on the Rex server host. Start Rex first. See the [package guide](packages.md) for prerequisites and manual installation.

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.4.1
mise x -- worktree-launcher register rex
```

`register rex` turns on native pickers and the bundled panel when the runtime check passes. If that check fails, it sets up only the pickers. It then checks and reloads Rex's config. It reports missing Git and Worktrunk, and it never installs system packages.

### Remote and headless hosts

On each remote server, run the same install command from its home directory. Then register with no desktop checks:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.4.1
mise x -- worktree-launcher register rex-server
```

If a remote host has no working launcher, the picker shows setup commands. On a device that has the tool, ask an agent to run `worktree-launcher --skill`. That skill sets up the remote host with mise or a verified archive. The picker never installs software on its own.

### Configuration

You can add these options to either `register` command:

| Option                | Purpose                                                                                                     |
| --------------------- | ----------------------------------------------------------------------------------------------------------- |
| `--project-root DIR`  | Browse projects under an existing absolute directory. Without it, use the current checkout or enter a path. |
| `--worktree-root DIR` | Existing absolute destination root; defaults to `~/.rex/worktrees`.                                         |
| `--path DIRECTORIES`  | Override the captured shell PATH for Git, Worktrunk and agents.                                             |
| `--rex FILE`          | Use a specific local Rex CLI.                                                                               |

Run `register` again after you upgrade. Saved settings stay in place unless you change them. To add a shortcut, use `rex.bind` for `worktrees_launch` in `init.lua`. Rex already uses **⇧⌘G** for **Go to Directory**.

To remove the integration, remove the managed Worktree Launcher block from `init.lua` and reload Rex. Worktrees and sessions remain.

## Use the command palette

Open **⇧⌘P** and search for **Worktree Launcher**.

![Rex command palette](screenshots/rex/rex-command-palette.png)

[Watch the earlier live palette search (10 s)](screenshots/rex/rex-command-palette-live.mp4).

[Watch the launch steps (21 s)](screenshots/rex/rex-command-palette.mp4). This clip uses still images.

| Command                          | Action                                                     |
| -------------------------------- | ---------------------------------------------------------- |
| **Launch…**                      | Choose a project, branch and program.                      |
| **Create Branch…**               | Create a new branch and worktree.                          |
| **Open Branch…**                 | Open a local or remote-tracking branch.                    |
| **New Tab in Current Checkout…** | Open a shell or agent in the focused checkout and session. |
| **Launch Panel…**                | Open the graphical form on the server's local desktop.     |

Choose **Use current checkout**, **Enter checkout path…**, or **Load projects…**. The launcher caches project lists per host and root for 24 hours. Choose **Refresh projects…** to rescan now.

![Checkout picker with manual project refresh](screenshots/rex/local-only-checkout.png)

Choose a local branch, or **Fetch remote branches…** if the repository has a remote. Fetch updates remote refs before final confirmation. Local branches need no remote; a new repository needs its first commit. Select a shell or installed agent, enter an optional initial prompt, and confirm the destination.

![Starting branch without a Git remote](screenshots/rex/local-only-base-branch.png)

**← Back** returns to the previous picker without repeating a fetch. Escape in a text prompt or remote-fetch prompt returns to the previous picker. Escape in a main picker cancels the launch.

The launcher skips Worktrunk project hooks and preserves the primary checkout. If a matching Rex session exists, it prefers the focused session and opens a fresh tab. Otherwise, it creates a `project · branch` session. If more than one session matches, focus the one you want and use **New Tab in Current Checkout…**. New worktrees send a notification on the selected host.

### Connected hosts

**Launch…**, **Create Branch…**, and **Open Branch…** ask which device to use when Rex has other hosts online. The focused host appears first. All discovery, Git, and launch operations stay on the selected host. The confirmation names that device. **New Tab in Current Checkout…** uses the focused host directly.

| Status                                                                     | Meaning                                                                |
| -------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| **Ready** / **Shell only**                                                 | Compatible launcher and tools; lists available agents.                 |
| **Missing Git** / **Missing Worktrunk**                                    | You need Git; without Worktrunk, you can open only existing checkouts. |
| **Launcher not configured** / **Update launcher** / **Launcher not ready** | Select the device for setup instructions.                              |
| **Unavailable** / **Not checked** / **Tools unverified**                   | Connection or readiness is not verified. Select to check again.        |

The launch stops if the chosen host goes offline, is not compatible, or changes its ID. It never falls back to another device. Reopen the picker after a connection change.

### Graphical panel

**Launch Panel…** requires a connected local desktop. On a remote, mobile or headless device, use **Launch…**. Use the refresh button beside **Project** to rescan. Type to filter choices, or move between fields with Tab and Shift+Tab. Review the destination before opening or creating.

![Rex graphical launcher](screenshots/rex/rex-launcher.png)

## Automate from a terminal

The CLI runs on the checkout host. In a Rex terminal, `REX_BLOCK` selects the current pane. Otherwise, find the local endpoint with `rex --autostart=false whoami --json` and use `--target rex:ENDPOINT`. Append `#SESSION_ID` to target a specific session (`rex --autostart=false --server ENDPOINT session ls --json`).

```sh
worktree-launcher new feature/search --base main --execute codex
worktree-launcher open feature/search --target rex:unix:///path/to/rex.sock --checkout /projects/api --json
```

You can also pass your own arguments to Rex actions:

```sh
rex do worktrees_create --json checkout=/projects/api branch=feature/search base=refs/heads/main dry_run=true
rex do worktrees_create --json checkout=/projects/api branch=feature/search base=refs/heads/main execute=codex prompt='Implement search pagination.'
rex do worktrees_open --json checkout=/projects/api branch=refs/heads/feature/search execute=shell
rex do worktrees_new_tab --json execute=shell
```

Omit `checkout` inside a Git checkout. New branches default to its current branch; `execute` defaults to `shell`. Agent keys: `codex`, `claude`, `pi`, `opencode`, `agy`. `fetch=origin` fetches that remote before launch. Dry runs use local refs and a running Rex server, without fetching, creating Git worktrees or opening tabs. JSON launch results include path, session, window and block IDs.

### Recovery

- If creation succeeds but opening fails, use **Open Branch…** or `worktrees_open` on the preserved checkout.
- If fetch times out, fetch from a terminal on that host and reopen the picker.
- Slow remote launches return an operation ID. If the palette cannot verify the result, query that receipt on the selected host. Get `host_id` and `instance_id` from `rex do worktrees_backend operation=capabilities --json`:

```sh
rex do worktrees_backend --json --args '{"operation":"launch_status","input":{"operation_id":"OPERATION_ID"},"host_id":"HOST_ID","instance_id":"INSTANCE_ID"}'
```

Receipts last five minutes while the server and config stay up. If no receipt exists, check `git worktree list`, the reported path, and Rex sessions on that host before you try again.
