# Worktree Launcher

`worktree-launcher new` and `worktree-launcher open` detect Herdr from
`HC_SOCKET` or `HC_SESSION` and Rex from `REX_BLOCK`. Set `--target` to select
a core or server explicitly. If neither or both contexts are set, an interactive
run asks for a target. Supply `--target` in scripts or with `--json` when the
context is missing or ambiguous.

For Rex, register the embedded launcher actions on the server host with `worktree-launcher register rex-server` or `worktree-launcher register rex`. From a Rex terminal,
the launcher targets the current pane. From another terminal, get the intended
local socket endpoint from `rex --autostart=false whoami --json`, then pass
`--target rex:ENDPOINT`. Append `#SESSION_ID` to open the worktree as a tab in
that session:

```sh
worktree-launcher new feature/example --checkout /code/project --base main --json
worktree-launcher open feature/example --target rex:unix:///path/to/rex.sock --checkout /code/project --json
```

## Set up a remote Rex host

If a selected Rex device reports that Worktree Launcher is unavailable or
incompatible, check the intended host and its session first. Do not install on
the client instead of the checkout host.

```sh
rex hosts check --json
rex --autostart=false -S HOST ls --json
rex --autostart=false -S HOST actions --json
```

If `worktrees_launch` and `worktrees_backend` are registered and the installed
helper is compatible, use the existing installation. If the binary is installed
but not registered, register that binary. Obtain authorization before installing,
upgrading or registering on the target. Select a published release version
(`VERSION`, preferably the version reported by the local `worktree-launcher
--version`); verify the release exists with
`gh release view vVERSION --repo jeremyhiggs/worktree-launcher`. Do not substitute
an unreleased build without authorization.

### Preferred: mise

Confirm the remote absolute home directory (REMOTE_HOME) and session. Run from
that directory to avoid project-level mise version overrides:

```sh
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- mise use -g github:jeremyhiggs/worktree-launcher@VERSION
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- mise x github:jeremyhiggs/worktree-launcher@VERSION -- worktree-launcher register rex-server
```

Use `register rex` instead only when the user wants the local graphical panel
on that host. Supply `--project-root` only for a verified existing directory.
If Git or Worktrunk is missing, report it; obtain authorization before installing
those tools. Do not forward client credentials into a remote terminal.

### Fallback: verified release archive

If mise or release access is unavailable on the target, determine its OS and
architecture (`uname -sm`). Download the matching release archive and
`SHA256SUMS` on a machine with release access. Supported archives are
`worktree-launcher-darwin-arm64.tar.gz`, `worktree-launcher-darwin-amd64.tar.gz`,
`worktree-launcher-linux-arm64.tar.gz` and `worktree-launcher-linux-amd64.tar.gz`.
For example, for a Linux AMD64 target:

```sh
gh release download vVERSION --repo jeremyhiggs/worktree-launcher --pattern worktree-launcher-linux-amd64.tar.gz --pattern SHA256SUMS --dir DOWNLOAD_DIR
gh release verify-asset vVERSION DOWNLOAD_DIR/worktree-launcher-linux-amd64.tar.gz --repo jeremyhiggs/worktree-launcher
```

If asset verification is unavailable, compare the archive's SHA256 digest
with its exact entry in `SHA256SUMS`. Stop if verification fails. Extract locally.
On the target, create a new absolute version-specific directory
(`REMOTE_VERSION_DIR`); do not overwrite an existing installation. Keep
`libexec/` beside the executable.

```sh
rex --autostart=false -S HOST cp -s SESSION -r DOWNLOAD_DIR/worktree-launcher-linux-amd64 :REMOTE_VERSION_DIR/
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- REMOTE_VERSION_DIR/worktree-launcher-linux-amd64/worktree-launcher --version
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- REMOTE_VERSION_DIR/worktree-launcher-linux-amd64/worktree-launcher register rex-server
```

Replace placeholders with verified paths. Add the extracted directory to PATH
if needed. Keep the previous version until verification succeeds. No compiler
or sudo is required.

After either method, verify `--version` on that host, check `worktrees_launch`
and `worktrees_backend` in `rex --autostart=false -S HOST actions --json`, and
check the registered helper's Git and Worktrunk readiness:

```sh
rex --autostart=false -S HOST api call client.action '{"action":"worktrees_backend","args":{"operation":"capabilities"}}'
```

Resume the original launch on the same device only after the requirements for
that launch are met. Do not fall back to the local device.

## Herdr CLI and API

Run on the checkout host with `git`, `wt` and `hc`. Use `--target herdr:SESSION`
or `--target herdr:/path/to/core.sock` to select an already running local core
explicitly. If `wt` is missing, obtain authorization before installing it.

## Discover the running core

- Preserve inherited `HC_SOCKET` and `HC_SESSION`; verify the core with
  `hc server status --json`.
- Without a selector, run the same read-only command. Record the intended
  `core.id`. Verify a candidate selector (e.g. `HC_SESSION=default hc server
  status --json`) returns that ID. If available, verify the current terminal
  with `hc get <terminal> --json` using the same selector.
- Use the verified session name or socket path, never the core ID as
  `HC_SESSION`. Do not guess or hardcode device-specific values. Stop if no
  core is running; never start or restart one. Ask if identity is ambiguous.

## Launch examples

```sh
worktree-launcher new feature/example --checkout /code/project --base main --json
worktree-launcher open origin/feature/example --checkout /code/project --fetch origin --execute codex --json
worktree-launcher new fix/example --checkout /code/project --execute codex --prompt 'Fix the failing tests.' --json
worktree-launcher api --request '{"operation":"context"}'
worktree-launcher api --request '{"operation":"project","path":"/code/project"}'
```

- `--checkout PATH` selects a Git checkout, otherwise the current directory.
  Linked worktrees share primary repository identity. New branches default to
  the selected checkout's branch; use `--base` for detached HEAD or an override.
  Existing checkouts keep their paths.
- Names derive from origin, root package.json name, pyproject project/Poetry
  name, then folder. Herdr defaults to `~/.herdr/worktrees/<repository>/<branch-slug>`.
  `HERDR_WORKTREE_ROOT` overrides `worktree_root` in
  `${XDG_CONFIG_HOME:-$HOME/.config}/worktree-launcher/config.json`.
  Rex uses its registered root. Custom roots must be existing absolute directories.
- `--prompt TEXT` requires an interactive agent (`claude|pi|opencode|codex|agy`).
  API callers set `request.launch.prompt`, not additional `launch.argv` options.
  The prompt is one literal argument, never shell code. Check `initial_prompt:true`
  in context. Dry-run includes the prompt in argv.
- `--fetch REMOTE` fetches only that configured remote before resolving refs.
  Failure stops creation. API callers use fetch before prepare/create.
- `--dry-run --json` validates refs, names, paths, programs and dependencies
  without mutation or fetching. Plan fields include checkout, project, action,
  branch, ref, commit, path, worktree_action (create/reuse), program, argv, fetch
  and session_action. An explicit Herdr target needs no running core
  (`core_checked:false`); Rex needs its server. Actual refs may change after
  fetch. Invalid plans exit nonzero. API previews use prepare, not --dry-run.

## Herdr API

The API accepts `{operation,...arguments}`. Operations: context, validateRoot
(`config.project_root`), directories (`path`), discover (`config`), project and
identity (`path`), selection (`path`), identities (`paths`), choices/remotes (`project`), fetch
(`project,remote`), destination (`project,name`), prepare
(`project,action,ref,name,checkout`), create/inspect/open (`request`), programs
(`agents` optional). Pass `recover:true` to inspect interrupted operations.
Prepare returns a request. Create returns `{kind,path,request,worktree_created,error?}`
with kind created, partial, or absent. `worktree_created` is true when Worktrunk
created the checkout and Git verification passed. Open returns
`{path,terminal,space,tab,program}`.
Errors use `{error:{kind,message,hint}}` with nonzero exit status.

Selection returns `{project,ref}` for a checkout or subdirectory. The project identifies the primary checkout;
`ref` identifies the requested checkout's branch, or an empty string for detached HEAD.
Pass `config.project_root` with selection to scope and label the current project
without scanning other repositories; discovery exclusions still apply.

The context response includes `core_id` when `hc server status` proves that a
core is already running. Desktop API clients pass this value as `request.core_id`
on create/open, including retries. `hc` resolves its connection using its
environment, configuration, and defaults. The CLI compares the running core's ID
with `request.core_id` before mutation and rejects a mismatch. Refresh context
after a connection change. Standalone commands use `--target`, `HC_SOCKET`, or `HC_SESSION`.

Creation uses `wt switch --path ... --no-cd --no-hooks --format=json`. Worktrunk
project hooks are skipped as a backend safety default; run trusted setup manually. The primary checkout stays unchanged. No automatic deletion, reset,
rebase, cleanup, or clobber occurs. A failed open preserves the checkout. Inspect
and repair partial operations manually. The CLI keeps no recovery journal.

Each launch opens a fresh terminal and tab in the matching space if possible. An explicit request.attempt permits only
that attempt's terminal to be reused for an in-window retry. Remote terminal
addresses are ignored. There is no machine routing or automatic desktop focus.
Opening a linked checkout first ensures a live shell space for its primary
checkout. Existing matching primary spaces are reused; the selected agent runs
only in the target checkout.
Use the printed `hc attach` command, or `--attach`, for foreground interaction.
