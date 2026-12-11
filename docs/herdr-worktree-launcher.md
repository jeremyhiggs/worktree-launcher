# Worktree Launcher for Herdr

Open worktrees from Herdr's command palette or from a terminal. The panel opens the selected checkout in a Herdr space on the chosen machine.

## Install the desktop launcher

Install [Herdr](https://herdr.dev/download/) and start it. On the desktop:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.4.0
mise x -- worktree-launcher register herdr
```

Each checkout host needs Git, Worktrunk (`wt`), and a running Herdr Core (`hc`). If needed, install Worktrunk with `mise use -g worktrunk@latest`. Remote Core hosts need the same launcher binary, not the desktop mod. Mise's `herdr` package is the TUI, not Herdr Core.

Open **Worktree Launcher: Launch Panel…** from Herdr's command palette (**⌘⇧P**), press **⌘⇧G**, or run:

```sh
herdr-app do mod.open --name worktree-launcher
```

Registering keeps your settings and key bindings. Do not edit them while it runs. If another action uses **⌘⇧G**, add `--no-shortcut`. See the [package guide](packages.md) to install by hand.

![Herdr command palette filtered to Worktree Launcher](screenshots/herdr/herdr-command-palette.png)

### Choose a different shortcut

1. Open Herdr's `keys.json`, normally at `~/.config/herdr-app/keys.json`.
2. In `global`, add an unused key combination, such as **⌘⌥G** (Command+Option+G):

   ```json
   {
     "global": {
       "cmd-alt-g": "mod.open:worktree-launcher"
     }
   }
   ```

   Merge this entry into the existing `global` object. Keep the other bindings and sections.

3. If present, remove the old `"cmd-shift-g": "mod.open:worktree-launcher"` entry to replace the default shortcut.
4. Save the file, then press your new shortcut.

Herdr picks up key binding changes right away. You do not need to restart. If you set `HERDR_APP_HOME`, edit `keys.json` in that folder instead.

Key names use `cmd`, `ctrl`, `alt` (Option), and `shift`, joined with hyphens. Bindings in `terminal` or `layout:<name>` override the same combination in `global`.

To install without the default shortcut, use `mise x -- worktree-launcher register herdr --no-shortcut`. For later updates, use:

```sh
mise x -- worktree-launcher register herdr --no-shortcut
```

This preserves your custom binding and prevents the installer from adding **⌘⇧G** again.

## Use the terminal CLI

Run the CLI on the checkout host (macOS or Linux). The desktop app can stay closed. Select a running core through `HC_SOCKET`, `HC_SESSION`, or an explicit `--target herdr:SESSION` or `--target herdr:/path/to/core.sock`. The launcher never starts a core.

```sh
worktree-launcher new feature/rate-limits --checkout /work/projects/sample-api --base main
worktree-launcher open feature/rate-limits --execute codex
worktree-launcher new feature/payment-tests --dry-run --json
```

Without arguments, the Herdr CLI prompts for checkout, branch and program.

- `--checkout PATH` selects one Git checkout; otherwise use the current directory.
- `new` defaults to that checkout's current branch, including linked worktrees. For detached HEAD, supply `--base`.
- `open` reuses an existing checkout or creates one for a local or fetched remote branch.
- `--fetch REMOTE` fetches one configured remote first. Fetch failure stops creation. Without it, use local refs.
- `--execute` selects an installed program: `shell` (default), `claude`, `pi`, `opencode`, `codex`, or `agy`. CLI launch commands do not use desktop overrides.
- `--prompt 'Describe the task'` passes one literal initial message to an interactive agent, not Shell.
- `--attach` enters the new terminal. Otherwise, use the printed `hc attach` command. `--json` returns checkout and session IDs.

Use `--dry-run` to preview the target path, commit, program, and session action with no changes. It checks local refs and needed tools. It does not fetch. When you target Herdr directly, it does not need a running core. A real run can still fail. Unknown refs, name clashes, paths in use, or missing tools stop the launch.

Use `--help` for flags and `--skill` for agent instructions. The launcher skips Worktrunk project hooks. Run trusted setup by hand. If session startup fails after Git works, retry with `open`.

## Create your first worktree

1. Open the launcher and choose **Local** or a connected machine.
2. If needed, browse to the directory containing your projects and select **Save**.
3. Select a project, **New branch**, and a base branch.
4. Enter a branch name and choose **Open with** (Shell or an available agent).
5. Check the destination and select **Create**.

![New branch form with destination preview](screenshots/herdr/new-branch.png)

### Start from the current space

The launcher preselects the project and branch from the focused terminal's live directory, including linked worktrees. A detached checkout leaves the base blank. You can change the suggestions.

With a saved project root, the checkout must be inside it and pass discovery exclusions. The full project list loads when you open the picker. If not, it loads when you pick a project by hand. The launcher caches lists per host and root for 24 hours. Select **Refresh** to rescan.

![Current worktree supplies project and base branch](screenshots/herdr/current-space.png)

### Use an existing branch

Choose **Existing branch** and select a local or fetched remote branch. Existing checkouts show their paths and open without changing files or tracking settings. A fetched remote branch creates a tracking branch; a new branch has no upstream.

![Existing branch picker and worktree path](screenshots/herdr/existing-branch.png)

### Fetch the latest remote branches

Choose a **Git remote** and select **Fetch**. The default is `origin`, or the first available remote. Repositories without remotes disable fetch. Fetching updates branch refs without pulling or merging into the current checkout. Choose `origin/main` for the refreshed remote tip, or local `main` for its local commit.

![Fetch reveals a branch that was only on the server](screenshots/herdr/fetch-remote.png)

### Start a fresh tab

**Open worktree** adds a fresh tab to a matching space for the exact checkout on that machine, or creates a space. Existing tabs keep running.

![Existing worktree with a new second tab](screenshots/herdr/fresh-tab.png)

### Open a coding agent

**Open with** lists Shell plus any installed Claude Code, Pi, OpenCode, Codex, and Antigravity tools. The UI uses Herdr's launch settings. Custom commands keep their options. The stock Codex command runs `codex --no-daemon`.

![Available programs](screenshots/herdr/open-with.png)

Select an agent to enter an optional **Initial prompt**. Enter adds a line; ⌘Enter launches.

![Codex with an initial prompt](screenshots/herdr/initial-prompt.png)

### Find the result

The worktree opens in a Herdr space. The standard sidebar groups it under the primary project. If needed, the launcher creates a shell space for the primary checkout. You do not need a grouping mod.

![Worktree grouped beneath its primary project](screenshots/herdr/worktree-opened.png)

New worktrees default to `~/.herdr/worktrees/<repository-name>/<branch-slug>`. See [destination settings](worktree-launcher.md#configure-the-worktree-root) to change the root.

## Work on a remote machine

Add the machine in Herdr and install the matching launcher binary and dependencies there. Then select that machine in the launcher. Browse or enter an absolute remote project root and save it. Each machine keeps its own saved root. All project scans, Git tasks, and agent launches run on the selected host.

## Keyboard controls

| Key                                   | Action                                                       |
| ------------------------------------- | ------------------------------------------------------------ |
| ⌘⇧G (default)                         | Open the launcher                                            |
| ↑ / ↓                                 | Move through an open choice list                             |
| Enter                                 | Select an open choice, or create/open when the form is ready |
| Enter in Project root                 | Save the root                                                |
| Enter in Initial prompt               | Add a new line (⌘Enter creates/opens)                        |
| Enter on Fetch / ⌘Enter in Git remote | Fetch the selected remote                                    |
| ⌘Enter                                | Create/open directly, or save when Project root has focus    |
| Tab / Shift+Tab                       | Move between controls                                        |
| Esc                                   | Close the launcher when no operation is in progress          |

Herdr shows a success toast after creating a worktree. Reopening a worktree adds a tab without another creation toast.

The UI follows Herdr's light or dark theme, including system appearance when Herdr uses it. Destination paths and error messages support text selection.

## Update

Install the new version with mise. Then register it again:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@NEW_VERSION
mise x -- worktree-launcher register herdr
```

If you use a custom shortcut, add `--no-shortcut` to preserve it without restoring the default binding.

Updates preserve saved roots and recovery records. Installation does not restart Herdr or its core.

## Need help?

- If the launcher cannot find the CLI, install the matching version and Worktrunk on that host. On the local desktop, register it again after you upgrade. On remote hosts, put the CLI on `PATH`.
- If the CLI lacks Herdr context, enter `herdr:SESSION` or `herdr:/path/to/core.sock` at the prompt, or pass that value with `--target`. The desktop launcher sends its verified core ID on its own. If the desktop core connection changes, select **Refresh**.
- If no projects show up, check the selected machine and root, then select **Refresh**.
- If Herdr fails to read a local folder, check its access. Go to System Settings → Privacy & Security → Files and Folders. Make sure Herdr has access there.
- If Git worked but the space did not open, select **Open created worktree**. This tries again without making a new checkout.

The next launcher run starts fresh after verified creation. An uncertain Git outcome blocks conflicting operations on the same machine. A conflict means the same destination, or the same branch in the same repository.

The launcher keeps failed checkouts so you can inspect them. It never deletes worktrees or branches on its own.

Read [settings and troubleshooting](worktree-launcher.md) to install by hand. That page also shows how to recover or remove the tool.
