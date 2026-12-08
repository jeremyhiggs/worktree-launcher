# Worktree Launcher for Rex

Open a Git branch in a Rex session or start a fresh tab in an existing checkout. Use Rex's native pickers or open the whole form in a desktop window. Both use the same Git and Rex launch code.

## Install

Start Rex, then use the repository's mise toolchain to install the Lua module and its helper. Run the installer on the machine hosting the Rex server. Rex needs custom UI support, Git, and Worktrunk (`wt`).

```sh
mise trust
mise install
mise run install:rex -- --project-root /path/to/projects
```

The installer builds and copies the helper, adds a managed registration to Rex's `init.lua`, and reloads Rex. Open the command palette with **⇧⌘P** and search for **Worktree Launcher**.

### Remote and headless hosts

Open a terminal on the target Rex host and obtain the same release's source archive or Git tag. With Git, mise, and a running Rex server installed, enter the source directory and install only the tools needed for a headless build:

```sh
mise trust
mise install go node worktrunk
mise run install:rex-headless -- \
  --project-root "$HOME/projects" \
  --path "$(dirname "$(mise which wt)"):$HOME/.local/bin"
```

Replace `$HOME/projects` with an existing repository directory on that host. The `--path` option makes the pinned Worktrunk executable available even if the Rex server was started outside a mise-managed shell. Add directories containing other installed agents if needed. No graphical SDK, Lua development tools, or separate standalone CLI installation is required for the headless palette.

Rerun `mise run install:rex-headless` when updating a headless installation. Install or update the launcher on each host you want to use; the desktop and host must support the same launcher backend protocol. Connect to the host from Rex and open **Worktree Launcher: Launch…**. Its device row shows **Ready** when the required tools are available.

`--project-root` enables project discovery. You can also launch from the focused checkout or type an absolute checkout path. Use `--worktree-root` to place new worktrees under another existing directory. The default is `~/.rex/worktrees`. Each server uses its own configuration and filesystem.

Use `--path` to prepend a colon-separated list of tool directories to the Rex server's `PATH`. Git, `wt`, and the agents need to be visible to the helper. Use `--rex FILE` to select a Rex CLI outside its usual locations, or `--binary FILE` to use a prebuilt helper from a compatible launcher build.

Rerun `mise run install:rex` (desktop) or `mise run install:rex-headless` to update the module and helper. It retains its previous settings unless you pass new options. To bind a shortcut, add a separate `rex.bind` for `worktrees_launch` in your Rex config. Rex uses **⇧⌘G** for **Go to Directory** by default.

### Graphical panel

`mise run install:rex` installs a SwiftUI window on macOS and a Fyne window on other supported systems. The local Rex server needs access to your desktop. **Launch…** still uses Rex’s command palette.

**Launch Panel…** is available on the Rex server's local desktop. Rex lists the same actions on all clients, so the panel entry also appears on mobile, remote connections, and headless hosts. On those devices it directs you to **Launch…**, which uses the native picker. Rex sends picker prompts to connected apps that support them.

On macOS, the panel reads Rex’s appearance and built-in theme colors each time it opens. The unified toolbar holds the launch action and remote fetch menu. On macOS 26 and later, the primary action uses Liquid Glass. If the selected theme is unavailable from the Rex app bundle, the panel uses the focused pane’s ANSI accent when available. The Fyne panel combines the pane’s palette with the system appearance.

![Rex macOS panel showing project, branch, action, and launch program for a sample repository](screenshots/rex/rex-launcher.png)

The shared helper uses the Go version pinned in `mise.toml` and builds without CGO or graphics libraries. The desktop panel is a separate executable on both platforms. On macOS, install Xcode or Command Line Tools with the macOS 26 SDK or later to build the SwiftUI window. It runs on macOS 15 and later. Only the Linux Fyne panel build needs the platform C compiler and graphics SDK; its Fyne version is pinned in `go.mod`. See the [Fyne build requirements](https://docs.fyne.io/started/quick/) for the Fyne panel.

To remove the actions, remove the managed Worktree Launcher block from `init.lua` and reload Rex. Your worktrees and Rex sessions remain available.

## Use the command palette

![Rex command palette filtered to Worktree Launcher commands, including Launch, Open Branch, Launch Panel, and Create Branch](screenshots/rex/rex-command-palette.png)

[Watch the Rex command palette create and open a new worktree (21 seconds)](screenshots/rex/rex-command-palette.mp4).

| Command | What it opens |
| --- | --- |
| **Worktree Launcher: Create Branch…** | Pick a project and a starting branch, then name the new branch. |
| **Worktree Launcher: Launch…** | Use the native pickers to choose a project, branch, and launch program. |
| **Worktree Launcher: Launch Panel…** | Open a graphical window with the worktree form. |
| **Worktree Launcher: New Tab in Current Checkout…** | Start a shell or agent in the focused terminal's Git checkout and Rex session. |
| **Worktree Launcher: Open Branch…** | Open a local or remote-tracking branch. Reuse its Git worktree if it already exists. |

**Launch…** offers **Use current checkout** when the focused terminal is in a Git checkout on the selected host. Choose **Enter checkout path…** to type a path or **Load projects…** to browse the configured project root. Project lists are cached per host and project root for 24 hours from the last scan. Choose **Refresh projects…** to scan immediately when repositories have changed. During a longer local scan, **Loading projects…** appears briefly, and the results open automatically.

When Rex exposes other connected hosts to the palette, **Launch…**, **Create Branch…**, and **Open Branch…** first ask which device to use. The focused terminal's host appears first. Discovery, branch and agent choices, Git operations, notifications, and session creation all run on the selected host with its own paths and installed programs. **New Tab in Current Checkout…** uses the focused terminal's host directly. The confirmation names the destination device. If the selected host is unavailable or does not have a compatible launcher, the action stops rather than running on another host. If a remote call times out during creation, check that host for the worktree and session before retrying. The graphical panel remains local.

Choose **← Back** in a picker to return to the previous step. In a text-entry prompt (checkout path, branch name or initial prompt), press Escape to return to the previous picker. Escape in a main list picker cancels the launch; in the branch picker’s remote-fetch prompt, Escape returns to the branch list. Going back does not repeat a fetch or create a worktree; only the final confirmation starts the launch.

The device picker checks connected hosts within a short probe budget. **Ready** lists the installed coding agents, or **Shell only** when none are present. **Launcher not configured**, **Update launcher**, **Launcher not ready**, or **Unavailable** identify hosts that need attention. A host without Git cannot launch. A host without Worktrunk can still open an existing checkout, but cannot create a new worktree. Older compatible launchers that do not report dependency status show **Tools unverified**. Hosts skipped when a probe is slow show **Not checked** and can still be selected. The selected host is checked again before proceeding; if its previously checked server identity changed, reopen the picker. No separate CLI installation is needed for the palette because the Rex installer bundles its helper.

In the graphical panel, use the refresh button next to **Project** to rescan the project root. Click a field or use Tab and Shift+Tab to move. Type to filter the project or branch choices. Choose **Use existing branch** or **Create new branch**, then review the destination.

A new worktree sends a desktop notification on the Rex server host. A phone can start the picker flow while the host receives the notification.

When Git remotes are configured, choose **Fetch remote branches…** in the checkout picker to fetch for the current checkout and continue to the refreshed branch list. The same option appears in the branch picker only for projects with remotes. Local branches with a commit can be used without a remote; a newly initialized repository without commits needs an initial commit before a worktree can be created. Choose Shell or an installed agent, optionally enter an initial prompt, and confirm the destination. Fetch updates remote refs before launch confirmation.

The launcher skips Worktrunk hooks and leaves the primary checkout’s files, index, and checked-out branch in place. It matches Rex sessions using the Git identity of a live terminal’s checkout. If several sessions match, it prefers the focused session. Focus the intended session and use **New Tab in Current Checkout…** if Rex reports multiple matches. When no session matches, the launcher creates one with a `project · branch` label. If the graphical panel can't switch to it, select the new session or tab from the Rex sidebar.

## Automate from a terminal

Install the optional standalone CLI with `mise run install:cli` on the Rex server host. When updating, rerun `mise run install:cli` and the appropriate Rex installer (`mise run install:rex` or `mise run install:rex-headless`) to update the executable and actions together. From a Rex terminal, `worktree-launcher new` and `worktree-launcher open` use `REX_BLOCK` to target that pane and use your current directory as the checkout.

Use `rex --autostart=false whoami --json` to find the intended local server's socket endpoint, then pass `--target rex:ENDPOINT` to select it explicitly. Append `#SESSION_ID` to open a new tab in that session. Get the full session ID with `rex --autostart=false --server ENDPOINT session ls --json`. Use `--checkout` to select another checkout. The CLI uses an existing Rex server, including for dry-run previews.

```sh
worktree-launcher new feature/search --base main --execute codex
worktree-launcher open feature/search --target rex:unix:///path/to/rex.sock --checkout /projects/api --json
```

Use the named Rex actions with explicit arguments and `--json`. Rex returns the path and the session, window, and block IDs on a successful launch.

```sh
rex do worktrees_create --json checkout=/projects/api branch=feature/search base=refs/heads/main dry_run=true
rex do worktrees_create --json checkout=/projects/api branch=feature/search base=refs/heads/main execute=codex prompt='Implement search pagination.'
rex do worktrees_open --json checkout=/projects/api branch=refs/heads/feature/search execute=shell
rex do worktrees_new_tab --json execute=shell
```

From a Rex Git terminal, you can omit `checkout`. A new branch defaults to the selected checkout’s current branch when you omit `base`. `execute` defaults to `shell`. Agent keys are `codex`, `claude`, `pi`, `opencode`, and `agy` (Antigravity). `fetch=origin` refreshes that remote before an actual launch. A dry run uses current refs and reports the planned destination without fetching, creating a worktree, or opening a Rex tab.

If creation succeeds and Rex reports an opening error, use **Worktree Launcher: Open Branch…** or `worktrees_open` to open the preserved checkout. If a fetch times out, fetch from a terminal on that host and reopen the branch picker. Remote palette requests have a shorter deadline to fit Rex's 10-second relay budget. With an updated host backend, a launch returns an operation ID immediately and the palette polls its result on that host, so a slow Git operation can finish without a second launch request.

If the palette reports an operation ID but cannot verify the result, check that operation from a terminal on the selected host. Obtain the current `host_id` and `instance_id` with `rex do worktrees_backend operation=capabilities --json`, then query the receipt, replacing the placeholders:

```sh
rex do worktrees_backend --json --args '{"operation":"launch_status","input":{"operation_id":"OPERATION_ID"},"host_id":"HOST_ID","instance_id":"INSTANCE_ID"}'
```

Receipts are retained for five minutes while the server and its launcher configuration remain running. If the receipt is unavailable, a timed-out worktree creation can still leave Git artifacts. Check `git worktree list`, the reported path, and Rex sessions on the selected host before retrying.
