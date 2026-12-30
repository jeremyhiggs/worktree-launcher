# Worktree Launcher for Rex

Worktree Launcher for Rex requires **Rex Server 1.1 or later** with API revision 65 or later and block plugin support. Registration and CLI automation check the server version before they run.

Rex Server 1.1 is currently available on the [Preview channel](https://www.superlogical.com/rex/changelog?platform=server).

## Install

Install on the Rex server host. Start Rex first. See the [package guide](packages.md) for prerequisites and manual installation.

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.5.0
mise x -- worktree-launcher register rex
```

`register rex` adds the custom block and CLI actions. It works on local and remote Rex servers. It checks the server version, API revision, and plugin support before it adds the block. Run `rex --autostart=false whoami --json` to see the connected server's `rex_version` and `api_revision`. Registration also checks for Git and Worktrunk.

If Rex lacks the plugin API when it loads the config, it skips the Worktree Launcher registration.

### Configuration

Update older scripts to use `register rex`. For help with remote setup, run `worktree-launcher --skill`.

You can add these options to registration:

| Option                | Purpose                                                                                                     |
| --------------------- | ----------------------------------------------------------------------------------------------------------- |
| `--project-root DIR`  | Browse projects under an existing absolute directory. Without it, use the current checkout or enter a path. |
| `--worktree-root DIR` | Existing absolute destination root; defaults to `~/.rex/worktrees`.                                         |
| `--path DIRECTORIES`  | Override the captured shell PATH for Git, Worktrunk and agents.                                             |
| `--rex FILE`          | Use a specific local Rex CLI.                                                                               |

Run `register` again after you upgrade. Saved settings stay in place unless you change them. To use another shortcut, bind `worktrees_menu` in `init.lua`.

To remove the integration, remove the managed Worktree Launcher block from `init.lua` and reload Rex. Worktrees and sessions remain.

## Open the worktree block

Choose **Worktree Launcher…** from the Rex command palette or press **Ctrl+Shift+G**. On desktop, the block opens over the current tab. On iOS, the launcher opens in its own tab. The overlay and the default iOS launcher tab close after you open or resume a workspace.

The launcher starts in the focused repo and selects **New Worktree…**. Choose **Open Existing Branch…** or pick a worktree to resume it. The launcher opens the repo list if it can't find a checkout.

To keep the launcher in its own tab, bind `worktrees_menu` with `{ overlay = false }`.

Set `--project-root` to browse repos on the server. Type to search by name or path, or enter an absolute checkout path. The launcher loads the list the first time you visit it. Press Tab in the repo list to scan for changes.

Pick a repo to see its worktrees, uncommitted changes, and linked panes. Select a worktree to resume its pane. If more than one pane matches, choose one. Restore a minimized pane in Rex before resuming it.

![Rex worktree list with an existing pane and uncommitted changes on feature/search](screenshots/rex/workspace-resume.png)

On Linux, when Rex can’t read the working directory, the launcher can recover it from a local Codex resume thread. For the interactive `codex resume` picker, the saved path must match the shell’s Git worktree.

Choose **New Worktree…**, select a base branch, then enter the new branch name. The picker preselects the current branch when available. The new worktree starts at the base branch's last commit.

Choose **Open Existing Branch…** to create a worktree for a branch that has no checkout. In either branch picker, use **Fetch Branches…** or press Tab to fetch from a configured remote.

Choose **Shell** or an installed agent and review the destination path and host before launching. For an agent, you can also enter an initial prompt. To open another tab in the focused checkout, highlight it in the worktree list and press **Ctrl+N**.

The launcher runs Worktrunk and selected agents with automatic mise installs disabled. A current mise shim skips untrusted repo config and can use an installed global version. You can also put the installed binaries on the launcher's PATH.

The launcher opens on the server that owns the focused session. Enable **Remote Control** in your Rex client to let the block switch sessions. From the repo list, choose **Change Host…** or press **Ctrl+H**. Pick a connected server or choose **This device** for the local server. Rex opens a temporary launcher there.

### Keyboard navigation

- Press **Esc** to cancel the current step and go back. From the worktree list, it returns to the repo list.
- In the repo list, **Esc** closes the overlay, the default iOS launcher tab, or a temporary host launcher. On iOS, dismissing the default launcher tab this way returns focus to the original pane when the client allows it. In a persistent launcher tab, **Esc** clears the search instead.
- Use **Left** and **Right** to move the cursor in text fields. The footer shows the launcher keys available on the current screen.
- To close a pane through Rex, find **Close Pane** in the command palette. The launcher leaves the client shortcut out of its footer because the block can't read the assigned key.

## Automate from a terminal

The CLI runs on the checkout host. In a Rex terminal, `REX_BLOCK` selects the current pane. Otherwise, find the local endpoint with `rex --autostart=false whoami --json` and use `--target rex:ENDPOINT`. Append `#SESSION_ID` to target a specific session (`rex --autostart=false --server ENDPOINT session ls --json`).

```sh
worktree-launcher new feature/search --base main --execute codex
worktree-launcher open feature/search --target rex:unix:///path/to/rex.sock --checkout /projects/api --json
```

You can also pass your own arguments to Rex actions:

```sh
rex do worktrees_menu --json --args '{"operation":"create","input":{"checkout":"/projects/api","branch":"feature/search","base":"main","dry_run":true}}'
rex do worktrees_menu --json --args '{"operation":"open","input":{"checkout":"/projects/api","branch":"feature/search","execute":"codex","prompt":"Implement search pagination."}}'
rex do worktrees_menu operation=new_tab --json
```

Omit `checkout` inside a Git checkout. New branches default to its current branch; `execute` defaults to `shell`. Agent keys: `codex`, `claude`, `pi`, `opencode`, `agy`. `fetch=origin` fetches that remote before launch. Dry runs use local refs and a running Rex server, without fetching, creating Git worktrees or opening tabs. JSON launch results include path, session, window and block IDs.

### Recovery

- If creation succeeds but opening fails, use the block or `worktree-launcher open` on the preserved checkout.
- If fetch times out, fetch from a terminal on that host and reopen the worktree block.
- A timed-out `new_tab` action on a connected host can report an operation ID. If the error includes an ID, query the receipt on the selected host. Get `host_id` and `instance_id` from `rex do worktrees_menu operation=capabilities --json`:

```sh
rex do worktrees_menu --json --args '{"operation":"launch_status","input":{"operation_id":"OPERATION_ID"},"host_id":"HOST_ID","instance_id":"INSTANCE_ID"}'
```

Receipts last five minutes while the server and config stay up. If no receipt exists, check `git worktree list`, the reported path, and Rex sessions on that host before you try again.
