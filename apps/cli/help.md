Create or open a worktree
=========================

    worktree-launcher new|open BRANCH [--target TARGET] [options]

    new feature/name --checkout /code/project --base main
    open origin/feature/name --checkout /code/project --fetch origin --execute codex

With a Herdr target and no arguments, the CLI asks for a checkout, action,
branch and program.

Options
-------

    --target TARGET   Choose a core or server.
                      herdr:SESSION
                      herdr:/path/to/core.sock
                      rex:unix:///path/to/rex.sock[#SESSION_ID]
    --checkout PATH   Pick a checkout by path.
    --base REF        Base for new. Defaults to the checkout branch.
    --fetch REMOTE    Fetch a configured remote before choosing a branch and running wt.
    --execute NAME    Run shell, claude, pi, opencode, codex or agy. Defaults to shell.
    --prompt TEXT     First message for an agent (not shell).
    --dry-run         Check and show the plan. Leave Git and sessions unchanged.
    --json            Show session details as JSON.
    --attach          Attach stdin to the new Herdr session in the foreground (without --json).
    --skill           Show agent instructions.
    --help            Show help without checking tools.
    --version         Show the version.
    --licenses        Show third-party license notices.

Run on the checkout host. You need Git and Worktrunk (wt). Herdr needs
a live core and hc. Rex needs a live server, rex CLI and registered actions.

The CLI reads HC_SOCKET or HC_SESSION for Herdr, and REX_BLOCK for Rex.
Use --target in scripts if the context is missing or unclear. To find the
Rex endpoint, run rex --autostart=false whoami --json.

New branches start from the chosen checkout's branch by default. For detached
HEAD, pass --base. Existing checkouts keep their paths.

Herdr stores new worktrees in ~/.herdr/worktrees by default.
HERDR_WORKTREE_ROOT overrides worktree_root in the config file. Rex uses
~/.rex/worktrees by default. Set a new root when you register. Custom roots
must exist.

The launcher skips Worktrunk hooks. It never deletes worktrees or branches.
If the session fails to start after you create a worktree, retry with open BRANCH.

Dry runs use local refs and check for the tools. They do not fetch, create
worktrees or open sessions. To preview a Herdr plan without a live core,
pass --target. Rex needs its server. A bad plan returns a nonzero exit code.
With --fetch, the refs may change after the preview. A failed fetch stops
creation. Use --dry-run --json to get the plan as JSON.

Call the JSON API with this command.

    worktree-launcher api --request '{"operation":"context"}'

The API returns raw JSON on success. On failure, it returns an error object.

    {"error":{"kind":"example","message":"Something went wrong.","hint":"Check the request."}}
