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

Run these commands on the target host, using its confirmed Rex session:

```sh
rex --autostart=false -S HOST run -s SESSION --focus=false --wait -- mise use -g github:jeremyhiggs/worktree-launcher@VERSION
rex --autostart=false -S HOST run -s SESSION --focus=false --wait -- mise x github:jeremyhiggs/worktree-launcher@VERSION -- worktree-launcher register rex-server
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

If `gh release verify-asset` is unavailable, verify the selected archive against
its exact entry in `SHA256SUMS` using `sha256sum` or `shasum -a 256`. Stop if
verification fails. Extract the archive in a temporary local directory and
copy the extracted directory with `rex cp -r` to a stable absolute per-user
location on the selected host. Check whether the destination exists; overwrite
only for an authorized upgrade. Keep `libexec/` adjacent to the executable.
Run registration using the transferred executable, for example:

```sh
rex --autostart=false -S HOST cp -s SESSION -r DOWNLOAD_DIR/worktree-launcher-linux-amd64 :REMOTE_INSTALL_PARENT/
rex --autostart=false -S HOST run -s SESSION --focus=false --wait -- REMOTE_INSTALL_PARENT/worktree-launcher-linux-amd64/worktree-launcher register rex-server
```

Replace the placeholders with existing, verified directories. Add the extracted
directory to the target's PATH if direct CLI access is needed. No compiler,
custom installer or sudo is required for Worktree Launcher.

After either method, verify `--version` on that host, check `worktrees_launch`
and `worktrees_backend` in `rex --autostart=false -S HOST actions --json`, and
check the registered helper's Git and Worktrunk readiness:

```sh
rex --autostart=false -S HOST api call client.action '{"action":"worktrees_backend","args":{"operation":"capabilities"}}'
```

Resume the original launch on the same device only after the requirements for
that launch are met. Do not fall back to the local device.

## Herdr CLI and API

Use the standalone `worktree-launcher` binary locally. It requires only
`git`, Worktrunk's `wt`, and `hc` at runtime. Use `--target herdr:SESSION`
or `--target herdr:/path/to/core.sock` to select an already running local core
explicitly. Install Worktrunk if `wt` is missing.

## Discover the running core

Preserve inherited `HC_SOCKET` and `HC_SESSION` values. Verify their selected
core with `hc server status --json` before launching.

When neither variable is set, use `hc server status --json` without a selector
for read-only discovery. If it resolves the intended running core, record its
`core.id`. Test a candidate selector, for example:

```sh
HC_SESSION=default hc server status --json
```

Compare the returned `core.id` with the intended core's ID. When the current
terminal address is available, also verify that `hc get <terminal> --json`
resolves that terminal using the same selector. Do not choose `default` blindly.
For a custom session name or socket path, verify it the same way. If no core is
running, stop; never start or restart a core during discovery. Ask the user only
if the intended core remains ambiguous.

`core.id` is a comparison identity, not a valid `HC_SESSION` value.
`HC_SESSION` is a session name; `HC_SOCKET` is a socket path. Do not hardcode
device-specific paths or IDs. After verifying the running `default` core, pass
its name via `--target`.

```sh
worktree-launcher open fix/example --target herdr:default --checkout /code/project --execute codex --json
```

`--dry-run` reports `core_checked:false` and does not verify runtime core context.

## Launch examples

```sh
worktree-launcher new feature/example --checkout /code/project --base main --json
worktree-launcher open origin/feature/example --checkout /code/project --fetch origin --execute codex --json
worktree-launcher new fix/example --checkout /code/project --execute codex --prompt 'Fix the failing tests.' --json
worktree-launcher api --request '{"operation":"context"}'
worktree-launcher api --request '{"operation":"project","path":"/code/project"}'
```

`--checkout PATH` overrides the Git checkout inferred from the current directory.
Interactive mode offers the current directory and lets the user change it.
No environment-variable repository default is used. Linked checkouts resolve to the primary checkout for repository identity.
Without `--base`, new branches use the selected checkout's current branch, including a linked checkout or subdirectory.
An explicit `--base` overrides that branch. A detached checkout requires `--base`. Naming uses
origin's repository name, root package.json name, pyproject project/Poetry name,
then folder name. New paths use `~/.herdr/worktrees/<repository>/<branch-slug>`.
Existing branches reuse their actual checkout path.

Use `--prompt TEXT` with `--execute claude|pi|opencode|codex|agy` to send an initial
message and keep the agent interactive. It is rejected for Shell. The API uses
`request.launch.prompt`; keep `launch.argv` as the agent command and its normal
options, without appending the prompt yourself. Prompt text is passed as an
argument, never evaluated as shell code. Dry-run includes it in the planned argv.
The context response advertises `initial_prompt:true` when this feature is supported.

Destination configuration is local to the target machine. Read `worktree_root`
from `${XDG_CONFIG_HOME:-$HOME/.config}/worktree-launcher/config.json`.
`HERDR_WORKTREE_ROOT` overrides that file; otherwise the default is
`~/.herdr/worktrees`. A custom root must be an existing absolute directory.
Malformed configuration fails before creation. Existing checkouts keep their paths.

Use `--dry-run` with `new` or `open` to validate and print the plan without mutation.
Add `--json` for fields including checkout, project, action, branch, ref, commit,
path, worktree_action (create/reuse), program, argv, fetch, and session_action.
The plan uses local refs and reports `core_checked:false`. It needs runtime
dependencies on PATH, but no running core or HC selector. It never calls `wt`,
`hc`, the selected program, or Git fetch. With `--fetch`, the plan lists that
remote without contacting it; the actual run resolves refs again after fetching.
Unknown or ambiguous refs, invalid or duplicate branch names, occupied destinations,
unavailable checkouts, and missing programs fail with nonzero status in both modes.
The API rejects `--dry-run`; use the read-only prepare operation for an API preview.

For human commands, `--fetch REMOTE` fetches only that configured remote before
resolving branch choices and invoking Worktrunk. Fetch failure stops creation.
Without the flag, refs are not fetched. API callers use the existing fetch
operation before prepare/create.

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
after a connection change. Standalone human
commands still require `HC_SOCKET` or `HC_SESSION`.

Creation uses `wt switch --path ... --no-cd --no-hooks --format=json`. Worktrunk
project hooks are skipped as a backend safety default; run trusted setup manually. The canonical
checkout's HEAD, index and files stay in place. No automatic deletion, reset,
rebase, cleanup, or clobber occurs. A failed open preserves the checkout. Inspect
and repair partial operations manually. The CLI keeps no recovery journal.

Every invocation opens a fresh terminal and tab, sharing an existing matching
checkout's space label where possible. An explicit request.attempt permits only
that attempt's terminal to be reused for an in-window retry. Remote terminal
addresses are ignored. There is no machine routing or automatic desktop focus.
Opening a linked checkout first ensures a live shell space for its primary
checkout. Existing matching primary spaces are reused; the selected agent runs
only in the target checkout.
Use the printed `hc attach` command, or `--attach`, for foreground interaction.
