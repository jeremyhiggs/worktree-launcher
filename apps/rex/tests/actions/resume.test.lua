local actions = {}
local project = { id = "/repo/.git", path = "/repo", label = "repo" }
local target = "/worktrees/feature"
local subdir = target .. "/src"
local directories = { source = project.path, first = target, second = subdir }
local codex_directories = {}
local identities = {
  [project.path] = { id = project.id, top = project.path },
  [target] = { id = project.id, top = target },
  [subdir] = { id = project.id, top = target },
}
local workspaces = {
  host = "devbox",
  checkouts = {
    { path = project.path, branch = "main", status = "Clean" },
    { path = target, branch = "feature", status = "Dirty" },
  },
}
local function pane(id, host)
  return { block_id = id, host_id = host or "local", creator_name = "com.superlogical.terminal", label = id }
end
local function view(id, ...) return { windows = { { window_id = id, label = id, layers = { { blocks = { ... } } } } } } end
local views = {
  source_session = view("source_tab", pane("source")),
  target_session = view("first_tab", pane("first"), pane("remote", "another-host")),
  second_session = view("second_tab", pane("second")),
}
local focused, queued, selected, closed
local ios, refusal
local allow_select, plugin_available = true, false
local api_revision = 69
local directory_after_identity_check, missing_client
local source_pid = 1
local source_shell, resume_records, codex_request
local mock_rex = {
  action = function(action) actions[action.name] = action.run end,
  call = function(method, args)
    if method == "client.inspect" then
      if missing_client then return {} end
      return {
        client = { info = { platform = ios and "ios" or "macos" } },
        actions = allow_select and { { name = "session.select" } } or {},
      }
    end
    if method == "block_creator.list" then
      return {
        creators = plugin_available
            and {
              { plugin = "worktree-launcher", flavors = { { flavor = "com.jeremyhiggs.worktrees.launcher" } } },
            }
          or {},
      }
    end
    if method == "server.status" then
      return { host_id = "local", instance_id = "instance", api_revision = api_revision }
    end
    if method == "session.list" then
      return {
        sessions = {
          { session_id = "source_session", label = "Source" },
          { session_id = "target_session", label = "Feature" },
          { session_id = "second_session", label = "Also working" },
        },
      }
    end
    if method == "session.new_layer" then
      assert(args.session_id == "source_session" and args.window_id == "source_tab" and args.focus)
      assert(args.layout.options.dismissible)
      assert(args.layout.options.current == directories.source)
      return { layer_id = "launcher_layer", block_ids = { "overlay_block" } }
    end
    if method == "block.close" then
      closed = args
      return {}
    end
    if method == "com.superlogical.terminal.process" then
      assert(args.block_id ~= "remote")
      return {
        foreground = { cwd = directories[args.block_id], pid = source_pid, name = "codex", user_id = 1000 },
        child = args.block_id == "second" and source_shell or nil,
      }
    end
    if method == "com.superlogical.terminal.program_resume_records" then
      assert(args.block_id == "second")
      return { records = resume_records }
    end
    assert(method == "session.focus_block", method)
    focused = args
    return {}
  end,
  layout = { block = function(options) return options end },
  session = {
    view = function(args) return assert(views[args.session_id]) end,
    describe_block = function(args)
      assert(args.session_id == "source_session" and args.block_id == "source")
      return { block = { window_id = "source_tab" } }
    end,
    new_window = function(args)
      assert(args.session_id == "source_session" and args.layout.options.current == project.path)
      assert(args.layout.flavor == "com.jeremyhiggs.worktrees.launcher")
      return { window_id = "launcher_tab", block_ids = { "launcher_block" } }
    end,
  },
  client = {
    perform = function(args)
      assert(args.client_id == "client" and args.action == "session.select")
      assert(args.session_id == focused.session_id and args.block_id == focused.block_id)
      assert(args.args.session_id == focused.session_id)
      if ios then assert(args.timeout_ms == 1500) end
      selected = args.args
      if refusal then return nil, refusal end
      return {}
    end,
    queue = function(action, args)
      assert(action == "session.select")
      queued = args
    end,
  },
  exec = function(argv, opts)
    if argv[1] == "/bin/sleep" then return { ok = true } end
    assert(argv[2] == "rex-api")
    local args = opts.stdin
    if args.operation == "codex_cwd" then
      codex_request = args
      local directory = args.reported_thread == "chosen-thread" and subdir or codex_directories[args.pid]
      return { ok = true, stdout = { cwd = directory or "" } }
    end
    local values = {
      selection = { project = project, checkout = args.path, ref = "refs/heads/main" },
      workspaces = workspaces,
      remotes = {},
      identities = {},
    }
    for _, path in ipairs(args.paths or {}) do
      values.identities[path] = identities[path]
    end
    if args.operation == "identities" and directory_after_identity_check then
      directories.second = directory_after_identity_check
      directory_after_identity_check = nil
    end
    return { ok = true, stdout = assert(values[args.operation], args.operation) }
  end,
  json = { encode = function(value) return value end, decode = function(value) return value end },
}

local module = assert(loadfile("apps/rex/rex/worktree_launcher/actions.lua"))
setfenv(module, setmetatable({ rex = mock_rex }, { __index = _G }))
local ctx = { client_id = "client", origin = "palette", session_id = "source_session", block_id = "source" }
module()({ workspace_module = "fixture.workspace_block" })
assert(next(actions) == nil)
actions = {}
mock_rex.plugin = setmetatable({}, {
  __call = function(_, spec) assert(spec.module == "fixture.workspace_block") end,
})
module()({ workspace_module = "fixture.workspace_block" })
local ok, err = pcall(actions.worktrees_menu, ctx)
assert(not ok and err:find("block is unavailable", 1, true))
plugin_available = true
allow_select = false
ok, err = pcall(actions.worktrees_menu, ctx)
assert(not ok and err:find("supports session selection", 1, true))
allow_select = true
api_revision = 64
ok, err = pcall(actions.worktrees_menu, ctx)
assert(not ok and err:find("Rex Server 1.1", 1, true) and not queued)
api_revision = 69
assert(actions.worktrees_menu(ctx, { overlay = false }).window_id == "launcher_tab")
assert(queued and queued.window_id == "launcher_tab")
assert(not actions.worktrees_launch and not actions.worktrees_resume)
assert(not actions.worktrees_backend and not actions.worktrees_create and not actions.worktrees_launch_panel)

local function backend(operation, input)
  return actions.worktrees_menu({ origin = "api" }, {
    operation = operation,
    input = input,
    host_id = "local",
    instance_id = "instance",
  })
end
queued = nil
ios = true
assert(actions.worktrees_menu(ctx).window_id == "launcher_tab")
assert(focused.session_id == "source_session" and focused.block_id == "launcher_block")
assert(selected.window_id == "launcher_tab" and not queued)
backend("block_dismiss", { launcher_id = "launcher_block", restore = true })
assert(closed.block_id == "launcher_block" and focused.block_id == "source" and selected.window_id == "source_tab")

refusal = "Remote Control is off"
assert(actions.worktrees_menu(ctx).window_id == "launcher_tab")
assert(focused.block_id == "launcher_block" and selected.window_id == "launcher_tab" and queued)
assert(queued.session_id == selected.session_id and queued.window_id == selected.window_id)
backend("block_dismiss", { launcher_id = "launcher_block" })
assert(focused.block_id == "launcher_block" and selected.window_id == "launcher_tab")

local previous_queue = queued
allow_select, refusal = false, "not_supported"
assert(actions.worktrees_menu(ctx).window_id == "launcher_tab")
assert(focused.block_id == "launcher_block" and queued ~= previous_queue and queued.window_id == "launcher_tab")
backend("block_dismiss", { launcher_id = "launcher_block", restore = true })
assert(focused.block_id == "source" and selected.window_id == "launcher_tab")
ios, refusal, queued, allow_select = nil, nil, nil, true

-- Keep the desktop tab around for the worktree resume tests.
assert(actions.worktrees_menu(ctx, { overlay = false }).window_id == "launcher_tab")
queued = nil
assert(actions.worktrees_menu(ctx).layer_id == "launcher_layer")
assert(not queued)
backend("block_dismiss", { launcher_id = "overlay_block" })
assert(closed.session_id == "source_session" and closed.block_id == "overlay_block")
local dismissed, dismiss_error = pcall(backend, "block_dismiss", { launcher_id = "stale_overlay" })
assert(not dismissed and dismiss_error:find("Close this pane", 1, true))

local inventory = backend("block_worktrees", { path = project.path })
local checkout = inventory.checkouts[2]
assert(inventory.host == "devbox" and checkout.branch == "feature" and checkout.status == "Dirty")
assert(#checkout.panes == 2 and checkout.panes[2].window_label == "second_tab")
local input = { path = project.path, checkout = target, pane = checkout.panes[2], launcher_id = "launcher_block" }
assert(backend("block_resume", input).block_id == "second")
assert(focused.session_id == "second_session" and focused.block_id == "second")
assert(selected.session_id == "second_session" and selected.window_id == "second_tab")

focused, selected = nil, nil
views.second_session.windows[1].layers[1].state = "minimized"
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 2 and inventory.checkouts[2].panes[2].minimized)
ok, err = pcall(backend, "block_resume", input)
assert(not ok and err:find("Restore the Rex pane", 1, true))
assert(not focused and not selected)
views.second_session.windows[1].layers[1].state = nil

directories.second = project.path
ok, err = pcall(backend, "block_resume", input)
assert(not ok and err:find("pane moved or closed", 1, true))
assert(not focused and not selected)

directories.second = subdir
directory_after_identity_check = project.path
ok, err = pcall(backend, "block_resume", input)
assert(not ok and err:find("pane moved or closed", 1, true))
assert(not focused and not selected)

ok, err = pcall(backend, "block_resume", { path = project.path, checkout = target, launcher_id = "launcher_block" })
assert(not ok and err:find("pane selection is incomplete", 1, true))
assert(not focused and not selected)

directories.second = ""
codex_directories[source_pid] = subdir
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 2 and inventory.checkouts[2].panes[2].block_id == "second")
assert(backend("block_resume", input).block_id == "second")
codex_directories[source_pid] = nil
focused, selected = nil, nil

directories.second = subdir
assert(actions.worktrees_menu(ctx).layer_id == "launcher_layer")
missing_client = true
input.launcher_id = "overlay_block"
ok, err = pcall(backend, "block_resume", input)
assert(not ok and err == "Reopen Worktree Launcher from the command palette.")
assert(not focused and not selected)
local previous_close = closed
backend("block_dismiss", { launcher_id = "overlay_block" })
assert(closed ~= previous_close and closed and closed.block_id == "overlay_block")

missing_client = false
directories.second = nil
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 1)
input.launcher_id = "launcher_block"
ok, err = pcall(backend, "block_resume", input)
assert(not ok and err:find("pane moved or closed", 1, true))

source_shell = { cwd = target, user_id = 1000 }
resume_records = {
  {
    chosen = true,
    program = "codex",
    owner = { pid = source_pid + 1, name = "codex" },
    command = { "codex", "resume", "wrong-owner" },
  },
  { program = "codex", owner = { pid = source_pid, name = "codex" }, command = { "codex", "resume", "unchosen" } },
}
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 1 and not codex_request.reported_thread)
resume_records[3] = {
  chosen = true,
  program = "codex",
  owner = { pid = source_pid, name = "codex" },
  untrusted_reason = "program_differs",
  cwd = project.path,
  command = { "codex", "resume", "chosen-thread" },
}
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 2 and codex_request.reported_thread == "chosen-thread")
assert(codex_request.shell_cwd == target)
assert(backend("block_resume", input).block_id == "second")

source_shell.user_id = 1001
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 1 and not codex_request.reported_thread)

source_shell.user_id = 1000
directories.second = project.path
codex_request = nil
inventory = backend("block_worktrees", { path = project.path })
assert(#inventory.checkouts[2].panes == 1 and not codex_request)

print("Rex workspace resume tests passed")
