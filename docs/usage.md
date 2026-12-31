# Use Worktree Launcher

A worktree is a separate checkout of the same Git repository. Create one to work on another branch without switching branches or stashing your changes.

[Install the launcher](../README.md#install) first. Then choose a task.

| I want to…                    | Start here                                                                                                    |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------- |
| Work on another project       | [Find a repository](#find-a-repository) or [switch machines](#work-on-another-machine)                        |
| Start a change                | [Create a branch](#create-a-worktree-for-a-new-branch) or [open an existing branch](#open-an-existing-branch) |
| Check out a teammate's branch | [Fetch a missing branch](#fetch-a-branch-you-cant-see)                                                        |
| Continue earlier work         | [Resume a pane or open a new tab](#return-to-a-worktree)                                                      |
| Give an agent a task          | [Launch an agent with a prompt](#start-a-coding-agent)                                                        |
| Work from the keyboard        | [Keyboard shortcuts](#keyboard-shortcuts) or [terminal commands](#use-the-terminal)                           |
| Recover after an error        | [Check what Git created](#recover-after-a-failed-launch)                                                      |

## Find a repository

**Rex** — Press **Ctrl+Shift+G** or choose **Worktree Launcher…** from the command palette. Rex opens the worktree list for the focused checkout. Press **Esc** to choose another repository. Type part of its name or path, then press **Enter**. You can also enter an absolute checkout path.

To browse your projects, set a root on the Rex server. Use the path to a folder that holds your repos.

```sh
mise x -- worktree-launcher register rex --project-root "$HOME/code"
```

**Herdr** — Press **⌘⇧G** or choose **Worktree Launcher: Launch Panel…**. Check the machine and project. If the project field is empty, use **Browse…** to choose the folder that contains your repositories, select **Save**, then pick a project.

If you just cloned a repository, press **Ctrl+R** in the Rex repository list or select **Refresh** in Herdr. This rescans the project directory. To update the branch list, [fetch from Git](#fetch-a-branch-you-cant-see).

## Create a worktree for a new branch

1. In Rex, choose **New Worktree…**. In Herdr, choose **New branch**.
2. Choose the starting branch. Use `main` for its local commit or [fetch](#fetch-a-branch-you-cant-see) and choose `origin/main` for the latest remote commit.
3. Enter a new name such as `feature/search`. Choose **Shell** or [a coding agent](#start-a-coding-agent).
4. Check the host and destination. In Rex, press **Enter** on the launch preview. In Herdr, select **Create**.

Choose a name that no local or fetched remote branch uses. The new branch starts at the selected commit without an upstream. The default worktree root is `~/.rex/worktrees` in Rex and `~/.herdr/worktrees` in Herdr. To change it, see [Rex registration options](rex-worktree-launcher.md#configuration) or [Herdr destination settings](worktree-launcher.md#configure-the-worktree-root).

[Watch Rex create a branch from a remote base on macOS](demos/rex-macos-create-worktree.mp4). The Mac demos show an older footer. See [keyboard shortcuts](#keyboard-shortcuts) for the current keys.

![Herdr showing the base branch, new branch name and destination](screenshots/herdr/new-branch.png)

## Open an existing branch

**Rex** — If the branch appears in the worktree list, [select that worktree](#return-to-a-worktree). Otherwise choose **Open Existing Branch…**, filter by branch name and press **Enter**. Choose a program and confirm the destination.

**Herdr** — Choose **Existing branch** and select the branch. Check the path in the preview, choose a program and open the worktree.

If you select a remote branch such as `origin/feature/search`, the launcher creates a local branch named `feature/search` that tracks it. If the local branch exists, select it instead.

## Fetch a branch you can't see

Suppose the worktree list shows only `main`, but a teammate has pushed `pagination` to `origin`.

### Fetch in Rex

1. Choose **Open Existing Branch…** and press **Ctrl+R**. If the repository has more than one remote, choose **origin**.
2. In the branch picker, type `pagination` and select **origin/pagination**.
3. Press **Enter**, choose a program and confirm the new worktree.

In either branch picker, **Ctrl+R** fetches without clearing your filter. The worktree list refreshes local data only. Clear the filter to see all branches and the **Fetch Branches…** menu entry.

![Native Rex branch picker with origin/pagination selected after a fetch](screenshots/rex/fetch-remote.png)

### Fetch in Herdr

Choose **Existing branch**, set **Git remote** to **origin** and select **Fetch**. Pick **origin/pagination** in the [updated branch list](screenshots/herdr/fetch-remote.png).

Fetch updates remote branches without merging into your checkout. If you see no fetch option, run `git remote -v` in that repository on the selected host to check which remotes Git knows about.

## Return to a worktree

| Goal                                     | Rex                                                                                                                   | Herdr                                                                         |
| ---------------------------------------- | --------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| Continue in a running terminal           | Select the worktree. If it has two or more linked panes, choose one.                                                  | Select the existing tab in the worktree's space.                              |
| Start another terminal                   | Choose **New Tab…** at the end of the list. It appears when the launcher can link the original pane to that checkout. | Choose **Existing branch**, select the checkout and choose **Open worktree**. |
| Open a checkout with no running terminal | Select the worktree, choose a program and confirm.                                                                    | Open the existing branch. Herdr creates a space if it needs one.              |

Rex shows uncommitted changes and the number of linked panes. Press **Ctrl+R** here to refresh those details. Rex keeps the selected worktree if it still exists. Restore a minimized pane in Rex before selecting it. Herdr groups worktrees under their primary project and keeps existing tabs running.

[Watch Rex resume a pane on macOS](demos/rex-macos-workspaces.mp4) · [See a new tab in Herdr](screenshots/herdr/fresh-tab.png)

## Start a coding agent

Install the agent on the machine that holds the checkout. Choose it in **Choose what to launch** in Rex or **Open with** in Herdr. The launcher supports Codex, Claude Code, Pi, OpenCode and Antigravity.

Enter an optional initial prompt such as “Find the tests for search pagination and run them.” In Rex, press **Enter** to review the launch. In Herdr, **Enter** adds a line and **⌘Enter** starts the agent. [See the Herdr prompt field](screenshots/herdr/initial-prompt.png).

## Work on another machine

Install the same launcher version, Git, Worktrunk and any agents on the machine that holds the repository. Paths and Git credentials belong to that machine.

- **Rex** — Register the launcher on each Rex server. Enable **Remote Control** in the client. From the worktree list, press **Esc**, choose **Change Host…** and select a connected server. Choose **This device** to return to the local server. [Configure Rex hosts](rex-worktree-launcher.md#configuration).
- **Herdr** — Connect the machine in Herdr and make sure its Core runs. Select the machine in the panel, browse to its project root and select **Save**. Herdr remembers a separate root for each machine. [Configure project roots](worktree-launcher.md#project-roots).

## Keyboard shortcuts

### Rex

| Keys         | Action                                                                                                    |
| ------------ | --------------------------------------------------------------------------------------------------------- |
| Ctrl+Shift+G | Open Worktree Launcher                                                                                    |
| ↑ / ↓        | Move through a list                                                                                       |
| ← / →        | Move the cursor in a text field                                                                           |
| Enter        | Select, continue or confirm the launch                                                                    |
| Esc          | Go back one step. From the repository list, dismiss the launcher or clear the search in a persistent tab. |
| Ctrl+Q       | Dismiss the overlay, default iOS launcher tab or temporary host launcher from any step                    |
| Ctrl+R       | Refresh the repository or worktree list in place. In either branch picker, fetch from Git.                |

**Ctrl+Q** leaves persistent tabs open. During a launch, wait for the result or press **Enter** to check its status. On iOS, Rex returns to the original pane when the client allows it.

### Herdr

| Keys            | Action                                                                                                 |
| --------------- | ------------------------------------------------------------------------------------------------------ |
| ⌘⇧G             | Open the panel with the default binding                                                                |
| Tab / Shift+Tab | Move to the next or previous control                                                                   |
| ↑ / ↓           | Move through an open list                                                                              |
| Enter           | Choose an item, save a project root, activate Fetch or submit a ready form. In the prompt, add a line. |
| ⌘Enter          | Create or open the worktree. In Project root, save the root. In Git remote, fetch.                     |
| Esc             | Close the panel when no operation is running                                                           |

[Change the Rex binding](rex-worktree-launcher.md#configuration) · [Change the Herdr binding](herdr-worktree-launcher.md#choose-a-different-shortcut)

### If Ctrl+Shift+G does nothing on Mac

Use **Control** (⌃), **Shift** (⇧) and **G**. Open **Worktree Launcher…** from the command palette if the shortcut fails.

Run `rex --autostart=false keymap` on the server and look for `worktrees_menu`. Older versions can show the palette entry without a shortcut. If the binding is missing, [register the 0.5.0 launcher](rex-worktree-launcher.md#install) or [update the Amber plugin](rex-worktree-launcher.md#install-with-amber) on that host.

## Use the terminal

Run these commands inside a checkout on its host. Use `--checkout /path/to/repo` to choose a different checkout.

### Preview and create a branch

```sh
worktree-launcher new feature/search --base main --dry-run
worktree-launcher new feature/search --base main
```

A dry run uses local refs. It skips fetching, creating worktrees and opening tabs. If you omit `--base`, the launcher uses the current branch. Supply a base for a detached checkout.

### Open a remote branch and start Codex

```sh
worktree-launcher open origin/pagination --fetch origin \
  --execute codex --prompt "Run the pagination tests."
```

For later runs, use `worktree-launcher open pagination`. The CLI opens a fresh terminal even when the checkout exists. To resume a running Rex pane, use the [worktree list](#return-to-a-worktree).

### Choose a session for a script

The CLI detects Herdr through `HC_SOCKET` or `HC_SESSION` and Rex through `REX_BLOCK`. If both or neither apply, pass `--target`. Replace the example session or socket with yours.

```sh
worktree-launcher open feature/search --target herdr:default --json
worktree-launcher open feature/search --target 'rex:unix:///path/to/rex.sock#SESSION_ID' --json
```

Use `--json` to read the result in a script. See [Rex automation](rex-worktree-launcher.md#automate-from-a-terminal) or [Herdr CLI options](herdr-worktree-launcher.md#use-the-terminal-cli). Run `worktree-launcher --skill` for agent instructions.

## Recover after a failed launch

Run `git worktree list` on the selected machine. If the branch has a checkout, reuse it with `worktree-launcher open BRANCH`. In Herdr, choose **Open created worktree**.

Unsure if the launch went through? Check the [Rex receipt](rex-worktree-launcher.md#recovery) or [Herdr record](worktree-launcher.md#recovery-after-an-interrupted-operation) before you try again.
