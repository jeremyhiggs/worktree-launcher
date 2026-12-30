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

Rex loads Worktree Launcher's actions and picker from two versioned Lua files next to its configuration entry. The CLI embeds both files. A standard installation of 0.5.0 looks like this:

```text
~/.config/rex/
├── init.lua
├── worktree_launcher_0_5_0.lua
└── worktree_launcher_picker_0_5_0.lua
```

Registration adds these lines to `init.lua`:

```lua
-- BEGIN Worktree Launcher for Rex
if rex.plugin then
  require("worktree_launcher_0_5_0").setup()
end
-- END Worktree Launcher for Rex
```

The actions module stores the binary paths and launcher settings. Change those settings with the registration flags. Files outside the managed section stay in place. If `init.lua` is a symlink, registration updates its target and keeps the Lua modules next to the symlink, where Rex looks for them.

### Configuration

Update older scripts to use `register rex`. For help with remote setup, run `worktree-launcher --skill`.

You can add these options to registration:

| Option                | Purpose                                                                                                     |
| --------------------- | ----------------------------------------------------------------------------------------------------------- |
| `--project-root DIR`  | Browse projects under an existing absolute directory. Without it, use the current checkout or enter a path. |
| `--worktree-root DIR` | Existing absolute destination root; defaults to `~/.rex/worktrees`.                                         |
| `--path DIRECTORIES`  | Override the captured shell PATH for Git, Worktrunk and agents.                                             |
| `--rex FILE`          | Use a specific local Rex CLI.                                                                               |
| `--config FILE`       | Install into an alternate configuration and skip reload.                                                    |

Run `register` again after you upgrade. It keeps your saved settings and replaces the old loader. It leaves old versions on disk and updates the files for the version you run.

If you sync `init.lua` to a new host, run `register` there to add its own Lua modules. If the old actions file is missing, registration warns you and uses the flags you pass and the defaults.

Registration asks Rex to check the draft. It then writes the files and reloads the default config. It lists the files it wrote. If reload fails or the launcher does not load, it restores the old files.

Use `--config FILE` or `REX_CONFIG` to set up a separate Rex profile. This checks the files and skips reload. Set `REX_SERVER` to the profile's local Unix endpoint to enable host switching. The launcher saves that endpoint for later runs of `register`. Reload that server with `rex --autostart=false --server ENDPOINT config reload`.

To use another shortcut, bind `worktrees_menu` in `init.lua`.

To remove the integration, remove the managed Worktree Launcher block from `init.lua` and reload Rex. Worktrees and sessions remain.

## Install with Amber

[Amber](https://github.com/rawnly/amber) 0.2.5 can manage the launcher's Lua modules on each Rex server. Install the matching Worktree Launcher executable separately with mise or from a verified [GitHub release archive](packages.md#manual-installation-without-mise). The executable includes everything the helper needs from the release. Amber checks out the Git tag and leaves release downloads to you.

Use a release that includes Amber support. In your existing `amber.setup` configuration, add this entry to `plugins`. Here the `v0.5.0` Git tag pairs with the `0.5.0` executable.

```lua
{
  "jeremyhiggs/worktree-launcher",
  main = "worktree_launcher",
  subdir = "apps/rex",
  version = "v0.5.0",
  opts = {
    -- Set helper when Rex cannot find worktree-launcher on its PATH.
    helper = "/absolute/path/to/worktree-launcher",
    -- Use the local socket of this Rex instance for host switching.
    endpoint = "unix:///absolute/path/to/rex.sock",
  },
}
```

Set `opts.helper` to the installed executable's absolute path or omit it to use the Rex server's PATH. If the launcher cannot find the Rex CLI, setup reports an error. Make `rex` available to the server or set `opts.rex` to the CLI's absolute path. The launcher checks the executable's version against the Amber checkout before it registers actions or the block. Run `worktree-launcher rex-plugin-info` to inspect the version, platform and resolved paths.

Use `opts.project_root`, `opts.worktree_root`, and `opts.path` for the same settings as the registration flags. For connected-host switching, supply the local socket as `opts.endpoint` or set `REX_SERVER` to that socket in the Rex server's environment. Find the socket by running `rex --autostart=false whoami --json` against that local server and reading `endpoint`. Repeat the setup on each host that runs the launcher.

If you already use standalone registration, copy the settings you want to keep from the generated actions module beside `init.lua`. For an older inline registration, read the settings from the managed section. Then remove the section from `-- BEGIN Worktree Launcher for Rex` through `-- END Worktree Launcher for Rex` and add the Amber entry with those settings. The old generated modules can stay on disk. Use one registration method per Rex configuration.

Reload Rex so Amber reads the new entry, then install it:

```sh
rex --autostart=false config reload
amber install jeremyhiggs/worktree-launcher@apps/rex
```

For an upgrade, install the new executable beside the old one. Update the tag and any versioned helper path in the Amber entry together. Reload Rex so Amber reads the new pin, then run `amber update jeremyhiggs/worktree-launcher@apps/rex`. Amber reloads Rex automatically after a successful install or update.

The launcher can be unavailable between the first reload and the update. If you still see a mismatch afterward, compare the version from `rex-plugin-info` on the selected executable with the tag in `amber list`. Correct the helper path or finish the Amber update, then reload Rex. Check that the palette offers **Worktree Launcher…**, **Open Branch in New Worktree…**, and **New Worktree…**.

## Open the worktree block

Choose **Worktree Launcher…** from the Rex command palette or press **Ctrl+Shift+G**. On desktop, the block opens over the current tab. On iOS, the launcher opens in its own tab. The overlay and the default iOS launcher tab close after you open or resume a workspace.

The launcher starts in the focused repo and selects **New Worktree…**. Choose **Open Existing Branch…** or pick a worktree to resume it. The launcher opens the repo list if it can't find a checkout.

The Rex palette also offers two shortcuts into the block:

- **Open Branch in New Worktree…** opens the branch picker. You can fetch branches there.
- **New Worktree…** opens the base branch picker and preselects the current branch when available.

Both use the focused repo when Rex can find it. Otherwise, choose a repo first. Press **Esc** from either branch picker to see the worktree list.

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
