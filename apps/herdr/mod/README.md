# Worktree Launcher

A native Herdr overlay for Git worktrees on local and connected Linux or macOS machines.

## Install or update

Install the shared CLI on macOS or Linux, then register the Herdr UI. Run both commands outside projects that pin a different version in mise.

```sh
mise use -g github:jeremyhiggs/worktree-launcher@latest
mise x -- worktree-launcher register herdr
```

To register, you need `herdr-app`. This step keeps your settings and adds **⌘⇧G** if that key is free. Pass `--no-shortcut` to keep your own shortcut. Do not edit settings while it runs. Register again after each upgrade.

Each checkout host needs Git, Worktrunk (`wt`), and a running Herdr Core (`hc`). If needed, install Worktrunk with `mise use -g worktrunk@latest`. Remote hosts need the CLI, not the mod.

Open with **⌘⇧G**, choose **Worktree Launcher: Launch Panel…** in Herdr's command palette (**⌘⇧P**), or run:

```sh
herdr-app do mod.open --name worktree-launcher
```

## First use

The launcher preselects the project and branch from the active terminal when possible. A detached checkout leaves the base blank.

1. Select **Local** or a connected machine.
2. Browse to an absolute project root and select **Save**.
3. Choose a project, **New branch** or **Existing branch**, then a branch.
4. For a new branch, enter its name.
5. Select Shell or an agent in **Open with**, check the destination and launch.

Each machine saves its own roots. The project list loads when you need it and stays in cache for 24 hours. Select **Refresh** to rescan.

The UI uses your chosen running core on its own. Commands outside the UI need `--target herdr:SESSION`, `HC_SOCKET`, or `HC_SESSION`.

## Branches and programs

Pick a **Git remote** and **Fetch** to update its refs. The launcher never fetches on its own. Repos with no remotes disable fetch. Fetch keeps uncommitted work. Pick `origin/main` for the remote tip or `main` for the local commit.

Existing checkouts open unchanged in a fresh tab, or a new space. Opening a fetched remote branch creates a tracking branch; new branches have no upstream. The standard Herdr sidebar groups worktrees under their primary project.

**Open with** lists Shell and installed agents. The UI uses Herdr's agent settings. The stock Codex command uses `codex --no-daemon`; custom commands keep their options. Select an agent to enter an optional initial prompt.

## Controls

| Key                                   | Action                                                    |
| ------------------------------------- | --------------------------------------------------------- |
| ↑ / ↓                                 | Move through an open choice list                          |
| Enter                                 | Select a choice, or create/open when the form is ready    |
| Enter in Project root                 | Save the root                                             |
| Enter in Initial prompt               | Add a new line (⌘Enter creates/opens)                     |
| Enter on Fetch / ⌘Enter in Git remote | Fetch the selected remote                                 |
| ⌘Enter                                | Create/open directly, or save when Project root has focus |
| Tab / Shift+Tab                       | Move between controls                                     |
| Esc                                   | Close when no operation is in progress                    |

## Paths and settings

Worktrees go to `~/.herdr/worktrees/<repository-name>/<branch-slug>` on the selected machine. The repository name comes from `origin`.

To change the worktree root, create `~/.config/worktree-launcher/config.json` on that machine with `{"worktree_root":"/absolute/worktrees"}`. If you set `XDG_CONFIG_HOME`, use its `worktree-launcher/config.json` instead. If the new path is absent, the launcher still reads an existing `herdr-worktree-launcher/config.json`. The custom root must be an existing directory. `HERDR_WORKTREE_ROOT` overrides the file. Existing checkouts keep their folders.

With no origin, the launcher checks the root `package.json` name in the chosen project. Next, it checks `pyproject.toml` names under `[project]` or `[tool.poetry]`. It strips any npm scope. Missing or invalid names fall back to the project folder.

For a layout such as `sample-api/main`, checkouts named `main`, `master`, or `trunk` use the enclosing `sample-api` folder. That folder must be inside the configured project root. Ordinary checkouts keep their folder names.

For example, branch `feature/search` in `sample-api` uses `~/.herdr/worktrees/sample-api/feature-search`. If that path exists, the launcher stops and makes no new worktree. Existing worktrees keep their paths.

Roots live in `<app-home>/data/worktree-launcher-config.json`:

```json
{
  "project_root": "/absolute/projects",
  "remote_project_roots": {
    "devbox": "/srv/projects"
  }
}
```

Paths must be absolute. The launcher does not expand `~` or environment variables in this file. Old `mods/worktree-launcher/config.json` settings migrate on save or installation.

The scan skips ignored repos, build folders, and bare repos. It does not list native JJ-only workspaces. It skips duplicate linked worktrees too.

## Troubleshooting and recovery

If projects are missing, check the machine and root, then select **Refresh**. For local folder-access errors, check Herdr's Files and Folders permissions in macOS System Settings.

If Git works but the app fails to open, pick **Open created worktree**. This tries again and does not run Git a second time.

An interrupted Git operation may finish after the window closes. The UI stores records in `<app-home>/data/worktree-launcher-operation.json`. The app home defaults to `~/.config/herdr-app` or `HERDR_APP_HOME`.

On retry, it checks only matching records. A record matches on the machine and target path, or on the machine, repo, and branch. It clears the record when it finds a valid checkout or no artifacts. Unfinished runs block only requests that clash.

When a run does not finish:

1. Wait for the original Git operation to finish.
2. On the reported machine, inspect the project with `git worktree list --porcelain` and `git branch -vv`.
3. Repair any incomplete artifact manually.
4. Back up the operation record after you understand the Git outcome.
5. Remove only the repaired operation from `operations`, identified by machine, repository, branch, and destination. Preserve all other entries. For a legacy single-operation record, move the file aside instead.
6. Open the launcher again.

The CLI uses Worktrunk for creation and skips Worktrunk project hooks. Run trusted setup manually. Missing `wt` or Herdr context stops creation.

The launcher never removes branches or worktrees automatically. Closing the window does not roll back Git.

## Remove

Finish or clear any pending runs first. Back up any old `mods/worktree-launcher/config.json` file. Then remove the installed mod folder and its shortcut.

Settings under `data/`, Git worktrees, branches, and Herdr spaces remain.

For more detail, see the [Herdr settings guide](https://github.com/jeremyhiggs/worktree-launcher/blob/main/docs/worktree-launcher.md).
