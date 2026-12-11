# Worktree Launcher

`worktree-launcher new` and `worktree-launcher open` detect Herdr from
`HC_SOCKET` or `HC_SESSION` and Rex from `REX_BLOCK`. Set `--target` to pick
a core or server directly. If neither or both contexts exist, an interactive
run asks for a target. Pass `--target` in scripts or with `--json` when the
context is missing or unclear.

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

A Rex device may report that Worktree Launcher is missing or the wrong version.
Check the target host and its session first. Do not install on the client
instead of the checkout host.

```sh
rex hosts check --json
rex --autostart=false -S HOST ls --json
rex --autostart=false -S HOST actions --json
```

If the host has `worktrees_launch` and `worktrees_backend` on file and the
helper is compatible, use that setup. If the host has the binary but not those
entries, register that binary. Get approval before you install, upgrade, or
register on the target. Pick a published release (`VERSION`), and match the
local `worktree-launcher --version` when you can. Check that the release exists
with `gh release view vVERSION --repo jeremyhiggs/worktree-launcher`. Do not
use an unreleased build without approval.

### Install with mise (preferred)

Find the full home path on the target host (`REMOTE_HOME`). Check its Rex
session. Run from the home folder so project mise settings do not take over:

```sh
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- mise use -g github:jeremyhiggs/worktree-launcher@VERSION
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- mise x github:jeremyhiggs/worktree-launcher@VERSION -- worktree-launcher register rex-server
```

Use `register rex` only when the user wants the local graphical panel on that
host. Pass `--project-root` only after you check that the directory exists. If
Git or Worktrunk is missing, report it. Get approval before you install those
tools. Do not forward client credentials into a remote terminal.

### Install from a verified release archive (fallback)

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

If you cannot verify the asset, check its SHA256 sum. Match the exact file
name in `SHA256SUMS`. Stop if the sums differ or the entry is missing.

Unpack the archive on this device. On the target, pick a new full path for this
version (`REMOTE_VERSION_DIR`). Do not write over a prior install. Keep
`libexec/` next to the binary.

```sh
rex --autostart=false -S HOST cp -s SESSION -r DOWNLOAD_DIR/worktree-launcher-linux-amd64 :REMOTE_VERSION_DIR/
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- REMOTE_VERSION_DIR/worktree-launcher-linux-amd64/worktree-launcher --version
rex --autostart=false -S HOST run -s SESSION --cwd REMOTE_HOME --focus=false --wait -- REMOTE_VERSION_DIR/worktree-launcher-linux-amd64/worktree-launcher register rex-server
```

Replace each placeholder with a path you checked. Add the unpacked folder to
`PATH` if you need to. Keep the old version until the check passes. You do not
need a compiler or `sudo`.

After either method, verify `--version` on that host, check `worktrees_launch`
and `worktrees_backend` in `rex --autostart=false -S HOST actions --json`, and
check the registered helper's Git and Worktrunk readiness:

```sh
rex --autostart=false -S HOST api call client.action '{"action":"worktrees_backend","args":{"operation":"capabilities"}}'
```

Resume the original launch on the same device only after that device meets all
requirements. Do not fall back to the local device.

## Herdr CLI and API

Run on the checkout host with `git`, `wt`, and `hc`. Use `--target herdr:SESSION`
or `--target herdr:/path/to/core.sock` to pick a running local core directly.
If `wt` is missing, get approval before you install it.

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
- `--prompt TEXT` needs an interactive agent (`claude|pi|opencode|codex|agy`).
  API callers set `request.launch.prompt`, not extra `launch.argv` options.
  The prompt is one literal argument, never shell code. Check `initial_prompt:true`
  in context. Dry-run includes the prompt in `argv`.
- `--fetch REMOTE` fetches only that configured remote before resolving refs.
  Failure stops creation. API callers use fetch before prepare/create.
- `--dry-run --json` validates refs, names, paths, programs and dependencies
  without mutation or fetching. Plan fields include checkout, project, action,
  branch, ref, commit, path, worktree_action (create/reuse), program, argv, fetch
  and session_action. An explicit Herdr target needs no running core
  (`core_checked:false`); Rex needs its server. Actual refs may change after
  fetch. Invalid plans exit nonzero. API previews use prepare, not --dry-run.

## Herdr API

The API takes `{operation,...arguments}`. You can call `context`, `validateRoot`
(`config.project_root`), `directories` (`path`), and `discover` (`config`). You
can also call `project` and `identity` (`path`), `selection` (`path`), and
`identities` (`paths`). Other calls are `choices` and `remotes` (`project`),
`fetch` (`project,remote`), and `destination` (`project,name`). Launch calls are
`prepare` (`project,action,ref,name,checkout`), `create`, `inspect`, and `open`
(`request`), plus `programs` (optional `agents`).

Pass `recover:true` to inspect interrupted runs. The `prepare` call returns a
request. The `create` call returns `{kind,path,request,worktree_created,error?}`
with `kind` set to `created`, `partial`, or `absent`. `worktree_created` is true
when Worktrunk created the checkout and the Git check passed. The `open` call
returns `{path,terminal,space,tab,program}`. Errors return
`{error:{kind,message,hint}}` with a nonzero exit code.

The `selection` call returns `{project,ref}` for a checkout or subfolder. The
`project` field names the primary checkout. The `ref` field gives the chosen
checkout branch, or an empty string for detached HEAD. Pass
`config.project_root` with `selection` to scope and label the current project
without scanning other repos. Discovery exclude rules still apply.

The `context` response includes `core_id` when `hc server status` shows a
running core. Desktop API clients pass this value as `request.core_id` on
`create`, `open`, and retries. `hc` picks its connection from its env, config,
and defaults. Before any change, the CLI checks the live core ID against
`request.core_id`. It rejects any mismatch. Refresh `context` after a
connection change. Standalone commands use `--target`, `HC_SOCKET`, or
`HC_SESSION`.

To create a worktree, the CLI runs `wt switch --path ... --no-cd --no-hooks --format=json`.
The backend skips Worktrunk project hooks by default for safety. Run trusted
setup steps by hand. The primary checkout does not change. The CLI never
deletes, resets, rebases, cleans up, or clobbers on its own. A failed open
keeps the checkout. Check and fix partial runs by hand. The CLI keeps no
recovery journal.

Each launch opens a fresh terminal and tab in the matching space when it can.
Setting `request.attempt` lets an in-window retry reuse only that attempt's
terminal. The CLI ignores remote terminal addresses. It does no machine routing
and does not focus the desktop on its own. Before it opens a linked checkout,
it makes sure the primary checkout has a live shell space. The CLI reuses a
matching primary space when one exists. The chosen agent runs only in the
target checkout. Use the printed `hc attach` command, or `--attach`, to work in
the foreground.
