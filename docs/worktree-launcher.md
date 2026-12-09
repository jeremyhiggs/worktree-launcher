# Herdr settings and troubleshooting

For installation and your first worktree, start with the [Herdr guide](herdr-worktree-launcher.md).

## Project roots

The **Project root** field defines where the launcher searches for repositories. Use an absolute path on the selected machine.

Use **Browse…** to select a local or remote directory, then **Save**. Remote browsing starts at the entered path or remote home.

The launcher saves roots in `<app-home>/data/worktree-launcher-config.json`:

```json
{
  "project_root": "/absolute/projects",
  "remote_project_roots": {
    "devbox": "/srv/projects"
  }
}
```

The default app home is `$HOME/.config/herdr-app`. For a custom app home, set `HERDR_APP_HOME` when you run the installer and Herdr.

Paths in the settings file must be absolute. The launcher does not expand `~` or environment variables in this file.

To set the local root during installation, run:

```sh
mise x -- worktree-launcher register herdr --project-root /work/projects
```

An update preserves roots unless you supply `--project-root` again.

Older installations can store settings in `mods/worktree-launcher/config.json`. The installer migrates these settings. The launcher also reads them until its first save to the new location.

## Discovery and branches

The launcher searches below the saved root and uses root-relative project names. Linked Git worktrees share one project entry.

Project scans skip ignored repos, bare repos, and native JJ-only workspaces. They also skip common build folders. Those skipped names include `node_modules`, `vendor`, `target`, `build`, `dist`, `.next`, and `coverage`.

When you pass a checkout path to the CLI, it uses that exact path. This works even for folders that scans skip.

The launcher caches project lists per host and root for 24 hours. **Refresh** forces a new scan. A failed or truncated scan reports an error instead of a partial list.

The branch picker shows local and fetched remote branches. It hides symbolic remote `HEAD` entries. The launcher never fetches on its own.

After you select a project, choose a **Git remote** and select **Fetch**. The UI defaults to `origin` if it exists. Otherwise, it selects the first remote.

Fetch updates that remote's branch refs on the selected machine. It leaves your local branch, index, files, and existing worktrees intact. Select `origin/main` as the base to use its refreshed remote tip.

Fetch keeps the chosen branch if its ref still exists. It uses Git's auth and refspecs. It skips auto tag and submodule fetches. If fetch fails, check the Git error and try again.

For **Existing branch**, a checked-out local branch opens its existing folder with **Open worktree**. The launcher preserves its files, branch, and tracking settings.

The folder can be outside the standard worktree store. That includes the primary checkout. You cannot pick missing or invalid checkouts. You cannot pick a remote branch when a local branch has that name.

Selecting a remote branch for **Existing branch** creates a local branch that tracks that specific remote. **New branch** creates a branch without an upstream, including from a remote base.

The launcher rechecks the repo, branch state, and target path before creating a worktree. It does not touch changes in the primary checkout. Worktrunk creates the worktree. The launcher skips Worktrunk project hooks. Run trusted setup steps yourself. Native Git hooks use your Git config.

## Worktree destinations

The target path is `~/.herdr/worktrees/<repository-name>/<branch-slug>` on the chosen machine. The `~` prefix points to that machine's home folder.

### Configure the worktree root

The UI and CLI read the same target-machine setting. Create `~/.config/worktree-launcher/config.json` on the machine where you make worktrees:

```json
{
  "worktree_root": "/absolute/worktrees"
}
```

Pick an absolute path to a folder that exists. It can be outside your home folder. New worktrees use `<worktree_root>/<repository-name>/<branch-slug>`.

When `XDG_CONFIG_HOME` has a value, put the file at `$XDG_CONFIG_HOME/worktree-launcher/config.json` instead.

The launcher still reads an existing `herdr-worktree-launcher/config.json` when the new path is absent.

The `HERDR_WORKTREE_ROOT` env var overrides the file. Without either one, the default is `~/.herdr/worktrees`. Invalid settings stop new worktrees before Git makes changes. Existing worktrees keep their paths, even after you change the root.

This path setting is separate from the desktop app's saved project roots. Set it on each target machine. That includes remote machines.

### Repository and branch folders

The repository name comes from the `origin` URL without `.git`. Without an origin, the launcher checks these sources in order:

1. The selected project's root `package.json` name.
2. Literal `[project].name` or `[tool.poetry].name` strings in its root `pyproject.toml`.
3. The selected project folder.

Scoped npm names use their package component: `@team/sample-api` becomes `sample-api`. Names must contain letters, digits, dots, underscores, or hyphens and start with a letter or digit.

The launcher skips manifest files over 64 KiB. Unsupported Python metadata falls back to the folder name. No package scripts or Python build backends run.

For a layout such as `team/sample-api/main`, checkouts named `main`, `master`, or `trunk` use the enclosing `sample-api` folder. That folder must be inside the configured project root. A checkout directly under the root keeps its own folder name.

The folder fallback does not depend on the current branch name. If manifest names change, Refresh and reselect the project. Existing worktree folders keep their paths.

The branch slug allows ASCII letters, digits, dots, underscores, and hyphens. Runs of other characters turn into one hyphen. The launcher trims hyphens at both ends.

Two repositories with the same name can share a destination. Different branch names can also produce the same slug. An occupied destination stops creation.

The launcher rejects symlinks in existing worktree-store ancestors. The home directory itself can resolve through a symlink. Existing worktrees keep their paths.

## Machines and agents

All Git commands run on the selected machine; a disconnected machine never falls back to local execution. Each host needs the launcher, Git, Worktrunk and `hc` on PATH.

If an agent is missing from **Open with**, check its installation and Herdr's detection on that machine, then select **Refresh**. Shell remains available when agent detection fails.

Matching spaces use the exact checkout path and live core terminals. The launcher cannot detect an empty app-only space. A new operation opens a fresh tab. A retry may reuse its own tab. A custom sidebar may not group worktrees under their project.

## Troubleshooting

### The shortcut does not open the launcher

Try the direct command:

```sh
herdr-app do mod.open --name worktree-launcher
```

If the command works, check `<app-home>/keys.json` for this entry under `global`:

```json
{
  "global": {
    "cmd-shift-g": "mod.open:worktree-launcher"
  }
}
```

Preserve other entries. If that key already has another action, assign a different key or use the direct command.

### The CLI or Worktrunk is unavailable

Install `worktree-launcher` and `wt` on the chosen machine. Make sure Herdr's process can find both on `PATH`. A passing native module check does not test runtime dependencies.

### Herdr context is missing or the core is unavailable

Standalone commands detect `HC_SOCKET` or `HC_SESSION`. If the CLI asks for a target, enter `herdr:SESSION` or `herdr:/path/to/core.sock` for the intended running core. Use `--target` with the same value in scripts. The desktop UI gets the running core's ID through `hc` on the selected machine and passes it to the CLI. The launcher only uses an already running core.

You can still browse projects read-only without core context. Create and open actions fail before any change when context is missing. They also fail if the chosen core is offline or its ID changes. If the connection changes, select **Refresh**.

### The project root is unavailable

Check the machine and the full absolute path. Remote paths must exist on the remote machine.

If the folder is on your local Mac, open System Settings → Privacy & Security → Files and Folders. Turn on access to that folder for Herdr. Then select **Refresh**.

The CLI gets the same access rights as the Herdr process that runs it. Those rights can differ from your terminal. Check access from that same run context.

If Herdr shows a pending update, finish your work and fully quit and reopen Herdr. Then retry discovery.

### Projects are missing or discovery fails

Check the root and the [discovery exclusions](#discovery-and-branches). If an ignore rule fails, check the shown repo path and Git error. Fix its file access or Git metadata. Then select **Refresh**.

Herdr limits each external command to 30 seconds and 8 MiB of output. For a command-limit error, select a narrower project root.

### The worktree exists but its space did not open

Select **Open created worktree**. This action retries app opening without repeating Git creation. You can change **Open with** before the retry.

You can also close and reopen the launcher to select another project. A completed Git operation does not block later launches. The worktree and its running tabs stay unchanged.

Opening waits up to ten seconds for the correct checkout, selected program, and focus. A timeout preserves the worktree and offers an opening retry in the current window.

## Recovery after an interrupted operation

The UI saves each run in `<app-home>/data/worktree-launcher-operation.json`. Each record lists the machine, repo, branch, target path, and chosen program. Once the UI checks that Git made the worktree, it clears the record. That happens before it opens or picks a session. The CLI keeps no recovery state between runs.

A Git run may still finish after the window closes. On the next matching request, the UI checks records that clash on that machine. A clash means the same target path, or the same repo and branch. Other requests still work.

If Git finds a valid checkout or no leftover state, the UI clears only the matching record. If the branch exists, select **Existing branch**. Unfinished runs keep the checkout, branch, and record for you to check by hand. They never change the chosen machine.

Run the same request again on that machine. If the connection fails, connect again and select **Refresh**.

If a run does not finish:

1. Wait for the original Git operation to finish.
2. On the reported machine, inspect the project with `git worktree list --porcelain` and `git branch -vv`.
3. Repair any incomplete artifact manually.
4. Back up the operation record after you understand the Git outcome.
5. Remove only the repaired operation from `operations`, identified by machine, repository, branch, and destination. Preserve all other entries. For a legacy single-operation record, move the file aside instead.
6. Open the launcher again.

Closing the window does not roll back Git.

## Manual installation

Install the standalone CLI from the [package guide](packages.md), then run `worktree-launcher register herdr`. It unpacks the built-in UI, keeps other settings, and runs the native mod check. For a manual gallery-style install, copy the files from `apps/herdr/mod/` into your app-home `mods/worktree-launcher/` and merge the shortcut. The source mod uses the CLI on `PATH`.

The native check tests that the module loads at startup. It does not test live discovery or grant folder access.

## Remove

1. Resolve any pending operation first.
2. Back up legacy settings from `mods/worktree-launcher/config.json`, if present.
3. Remove the installed `mods/worktree-launcher` directory.
4. Remove its shortcut from the app-home `keys.json`.

Settings in `data/worktree-launcher-config.json` remain. Worktrees, branches, Herdr spaces, and unrelated app files remain.
