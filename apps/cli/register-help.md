Register the launcher
=====================

    worktree-launcher register herdr|rex|rex-server [options]

Start the app or server. Run from your home directory so a project cannot
override the mise version. Choose one command on the host.

    mise x -- worktree-launcher register herdr       Herdr desktop mod.
    mise x -- worktree-launcher register rex         Rex pickers and panel if supported.
    mise x -- worktree-launcher register rex-server  Rex pickers only (remote or headless).

If you do not use mise, omit "mise x --".
Add --project-root /path/to/projects to browse projects.

Find Worktree Launcher in the app's command palette. Run register again
after each upgrade. You do not need to download the UI on its own.

Each checkout host needs Git. To create worktrees, you also need Worktrunk (wt).
Herdr needs hc. For desktop setup, you also need herdr-app.
Rex needs a live server and the rex CLI. Herdr Core-only hosts can skip
registration. Rex CLI hosts need registered actions.

Run register TARGET --help for options. Use --skill for remote setup.
