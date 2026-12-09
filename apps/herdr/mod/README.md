# Worktree Launcher

A native Herdr overlay for Git worktrees on local and connected Linux or macOS machines.

## Install or update

Install the shared CLI on macOS or Linux, then register the Herdr UI:

```sh
cd "$HOME"
mise use -g github:jeremyhiggs/worktree-launcher@0.3.1
mise x -- worktree-launcher register herdr
```

Registration requires `herdr-app`, preserves settings and adds **⌘⇧G** unless already occupied. Add `--no-shortcut` to keep a custom binding. Avoid editing settings during registration. Repeat registration after each upgrade.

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

Roots are saved separately per machine. The project list loads when needed and is cached for 24 hours. Select **Refresh** to rescan.

The UI uses the selected running core automatically. Standalone commands require `--target herdr:SESSION`, `HC_SOCKET`, or `HC_SESSION`.

## Branches and programs

Select a **Git remote** and **Fetch** to refresh its refs. The launcher never fetches automatically; repositories without remotes disable fetch. Fetch preserves uncommitted work. Select `origin/main` for the remote tip or `main` for the local commit.

Existing checkouts open unchanged in a fresh tab, or a new space. Opening a fetched remote branch creates a tracking branch; new branches have no upstream. The standard Herdr sidebar groups worktrees under their primary project.

**Open with** lists Shell and installed agents. The UI uses Herdr's agent settings. The stock Codex command uses `codex --no-daemon`; custom commands keep their options. Select an agent to enter an optional initial prompt.

## Controls

| Key | Action |
| --- | --- |
| ↑ / ↓ | Move through an open choice list |
| Enter | Select a choice, or create/open when the form is ready |
| Enter in Project root | Save the root |
| Enter in Initial prompt | Add a new line (⌘Enter creates/opens) |
| Enter on Fetch / ⌘Enter in Git remote | Fetch the selected remote |
| ⌘Enter | Create/open directly, or save when Project root has focus |
| Tab / Shift+Tab | Move between controls |
| Esc | Close when no operation is in progress |

## Paths and settings

Worktrees go to `~/.herdr/worktrees/<repository-name>/<branch-slug>` on the selected machine. The repository name comes from `origin`.

To change the worktree root, create `~/.config/worktree-launcher/config.json` on that machine with `{"worktree_root":"/absolute/worktrees"}`. If `XDG_CONFIG_HOME` is set, use its `worktree-launcher/config.json` instead. If the new path is absent, the launcher still reads an existing `herdr-worktree-launcher/config.json`. The custom root must be an existing directory. `HERDR_WORKTREE_ROOT` overrides the file. Existing checkouts keep their folders.

Without an origin, the launcher checks the selected project's root `package.json` name, then `pyproject.toml` names under `[project]` or `[tool.poetry]`. An npm scope is removed. Missing or unusable names fall back to the selected project folder.

For a layout such as `sample-api/main`, checkouts named `main`, `master`, or `trunk` use the enclosing `sample-api` folder. That folder must be inside the configured project root. Ordinary checkouts keep their folder names.

For example, branch `feature/search` in `sample-api` uses `~/.herdr/worktrees/sample-api/feature-search`. An occupied destination stops creation. Existing worktrees keep their paths.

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

Discovery excludes ignored repositories, build directories, bare repositories, native JJ-only workspaces, and duplicate linked worktrees.

## Troubleshooting and recovery

If projects are missing, check the machine and root, then select **Refresh**. For local folder-access errors, check Herdr's Files and Folders permissions in macOS System Settings.

If Git succeeds but app opening fails, select **Open created worktree**. This retries opening without repeating Git creation.

An interrupted Git operation may finish after the window closes. The UI stores records in `<app-home>/data/worktree-launcher-operation.json`. The app home defaults to `~/.config/herdr-app` or `HERDR_APP_HOME`.

On retry, it inspects only records that match the machine and destination, or the machine, repository and branch. A verified checkout or no artifacts clears the matching record. Incomplete operations block only conflicting requests.

For an incomplete operation:

1. Wait for the original Git operation to finish.
2. On the reported machine, inspect the project with `git worktree list --porcelain` and `git branch -vv`.
3. Repair any incomplete artifact manually.
4. Back up the operation record after you understand the Git outcome.
5. Remove only the repaired operation from `operations`, identified by machine, repository, branch, and destination. Preserve all other entries. For a legacy single-operation record, move the file aside instead.
6. Open the launcher again.

The CLI uses Worktrunk for creation and skips Worktrunk project hooks. Run trusted setup manually. Missing `wt` or Herdr context stops creation.

The launcher never removes branches or worktrees automatically. Closing the window does not roll back Git.

## Remove

Resolve pending operations first. Back up any legacy `mods/worktree-launcher/config.json`, then remove the installed mod directory and its shortcut.

Settings under `data/`, Git worktrees, branches, and Herdr spaces remain.

For more detail, see the [Herdr settings guide](https://github.com/jeremyhiggs/worktree-launcher/blob/main/docs/worktree-launcher.md).
