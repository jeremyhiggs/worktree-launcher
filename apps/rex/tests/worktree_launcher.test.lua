-- Test the palette's host dispatch without a desktop client. The native smoke
-- separately exercises the backend through two real Rex servers.
local actions, picks, requests, queued = {}, {}, {}, {}
local remote_project = { id = "remote-project", path = "/remote/project", label = "project" }
local ref = { ref = "refs/heads/main", label = "main" }
local plan = { path = "/remote/worktrees/main", name = "main", project = remote_project, reuse = true }
local opened = { session_id = "remote-session", window_id = "remote-window" }
local remote_available = true
local remote_reachable, remote_older, remote_helper_ready = true, false, true
local on_device_pick
local clock, slow_keymap, extra_host = 100, false, false
local confirmation_title
local status_calls = 0
local remote_capabilities = {
  protocol = 1,
  host_id = "remote-id",
  instance_id = "instance",
  browse = true,
  git = true,
  worktrunk = true,
  agents = { "Codex" },
}
local device_items, picker_items = {}, {}
local remote_refs, remote_remotes = { ref }, {}
local shell_program = { key = "shell", name = "Shell", installed = true }
local remote_programs = { shell_program }
local input_options = {}
local ctx = { client_id = "client", origin = "palette" }

local function backend(args)
  requests[#requests + 1] = args
  if not remote_available then return nil, "action not found" end
  if not remote_helper_ready then return nil, "helper unavailable" end
  if args.operation == "capabilities" then return { result = remote_capabilities } end
  assert(args.host_id == "remote-id" and args.instance_id == "instance")
  if args.operation == "start_launch" then
    status_calls = 0
    return { result = { operation_id = "test-launch" } }
  end
  if args.operation == "launch_status" then
    assert(args.input.operation_id == "test-launch")
    status_calls = status_calls + 1
    if status_calls == 1 then return { result = { pending = true } } end
    return { result = { opened = opened } }
  end
  local values = {
    discover = { remote_project },
    selection = { project = remote_project, ref = ref.ref, checkout = remote_project.path },
    choices = remote_refs,
    remotes = remote_remotes,
    fetch = remote_refs,
    plan = plan,
    programs = remote_programs,
    finish = opened,
  }
  assert(values[args.operation], "unexpected operation " .. args.operation)
  return { result = values[args.operation] }
end

local exec_handler = function(...)
  local argv, options = ...
  if argv[1] == "/bin/sleep" then return { ok = true, stdout = "" } end
  assert(argv[2] == "rex-api" and options.stdin.operation == "capabilities" and options.timeout == 3)
  return { ok = true, stdout = { protocol = 1, git = true, worktrunk = true, agents = {} } }
end
local mock_rex = {
  action = function(action) actions[action.name] = action.run end,
  servers = function() return extra_host and { "devbox", "other" } or { "devbox" } end,
  server = function(label)
    assert(label == "devbox")
    return {
      call = function(method, input)
        if method == "client.keymap" then
          if slow_keymap then clock = clock + 11 end
          if not remote_reachable then return nil, "unreachable" end
          return {
            actions = remote_available and { { name = "worktrees_backend" } }
              or (remote_older and { { name = "worktrees_launch" } } or {}),
          }
        end
        assert(method == "client.action" and input.action == "worktrees_backend")
        return backend(input.args)
      end,
    }
  end,
  call = function(method, input)
    assert(ctx.server == "devbox" and method == "com.superlogical.terminal.process")
    assert(input.session_id == ctx.session_id and input.block_id == ctx.block_id)
    return { foreground = { cwd = remote_project.path } }
  end,
  session = {
    view = function()
      assert(ctx.server == "devbox")
      return {
        windows = {
          {
            layers = {
              {
                blocks = {
                  { host_id = "remote-id", creator_name = "com.superlogical.terminal", block_id = ctx.block_id },
                },
              },
            },
          },
        },
      }
    end,
  },
  exec = function(...) return exec_handler(...) end,
  json = { encode = function(value) return value end, decode = function(value) return value end },
  ui = {
    input = function(options)
      input_options[#input_options + 1] = { title = options.title, value = options.value }
      local value = table.remove(picks, 1)
      if not value then return nil, "cancelled" end
      return value
    end,
    pick = function(options)
      picker_items[options.title] = {}
      for _, item in ipairs(options.items) do
        picker_items[options.title][item.id] = item
      end
      if picker_items[options.title][":back"] then assert(options.items[1].id == ":back") end
      if options.title == "Worktree Launcher: Choose device" then
        device_items = picker_items[options.title]
        if on_device_pick then on_device_pick() end
      end
      if options.title:find("Confirm worktree launch on", 1, true) then confirmation_title = options.title end
      local choice = table.remove(picks, 1)
      if not choice then return nil, "cancelled" end
      for _, item in ipairs(options.items) do
        if item.id == choice then return choice end
      end
      error("missing picker option: " .. choice)
    end,
  },
  client = {
    queue = function(action, args)
      assert(action == "session.select")
      queued[#queued + 1] = args
    end,
  },
}
local chunk = assert(loadfile("apps/rex/worktree_launcher.lua"))
setfenv(
  chunk,
  setmetatable(
    { rex = mock_rex, os = setmetatable({ time = function() return clock end }, { __index = os }) },
    { __index = _G }
  )
)
local setup_config = { version = "0.3.1" }
chunk()(setup_config)

-- Selecting DevBox while focused on the Mac only probes local readiness;
-- it never consults local Git paths or performs local launch operations.
picks = { "remote:devbox", "browse", remote_project.id, ref.ref, "existing", "shell", "open" }
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(#picks == 0 and #queued == 1)
assert(requests[#requests].operation == "finish")
assert(requests[#requests].input.plan == plan)
assert(requests[#requests].input.preferred_session == nil)
assert(queued[1].session_id == opened.session_id)
assert(device_items["local"].detail == "Ready")
assert(device_items["remote:devbox"].detail == "Ready" and device_items["remote:devbox"].subtitle == "Agents: Codex")
assert(requests[1].operation == "capabilities" and requests[2].operation == "capabilities")
assert(confirmation_title == "Confirm worktree launch on Remote host: devbox")

-- Browsing reads the selected server's daily cache; explicit refresh bypasses it.
local function discovery_request()
  for _, request in ipairs(requests) do
    if request.operation == "discover" then return request end
  end
  error("No discovery request")
end
assert(discovery_request().input.refresh == false)
picks, requests, queued =
  { "remote:devbox", "refresh", remote_project.id, ref.ref, "existing", "shell", "open" }, {}, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(discovery_request().input.refresh == true)
assert(discovery_request().host_id == "remote-id")

-- The new backend returns a receipt promptly and the picker polls its status
-- instead of repeating the mutating launch call.
remote_capabilities.async_launch = true
picks, requests, queued = { "remote:devbox", "browse", remote_project.id, ref.ref, "existing", "shell", "open" }, {}, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(requests[#requests - 2].operation == "start_launch" and requests[#requests - 2].input.plan == plan)
assert(requests[#requests - 1].operation == "launch_status" and requests[#requests].operation == "launch_status")
assert(status_calls == 2 and #queued == 1)
remote_capabilities.async_launch = nil

-- A focused remote terminal is the only host used for New Tab.
ctx.server, ctx.session_id, ctx.block_id = "devbox", "remote-session", "remote-block"
requests, queued = {}, {}
assert(actions.worktrees_new_tab(ctx, { execute = "shell" }) == opened)
assert(requests[2].operation == "selection" and requests[2].input.path == remote_project.path)
assert(requests[3].input.session_id == ctx.session_id and requests[3].input.current_checkout_only)
assert(#queued == 1)

-- A local-only project with an initial commit offers the checked-out branch,
-- never a fetch action, at either the checkout or branch picker.
picks, picker_items = { "remote:devbox", "current", ref.ref, "existing", "shell", "open" }, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(picker_items["Worktree Launcher: Choose checkout"].current)
assert(not picker_items["Worktree Launcher: Choose checkout"].fetch_current, "fetch offered without remotes")
assert(picker_items["Choose branch or starting point"][ref.ref])
assert(not picker_items["Choose branch or starting point"].fetch, "fetch offered without remotes")

-- Before the initial commit, symbolic HEAD still names main but there are
-- no usable refs; explain why instead of offering an impossible fetch.
remote_refs = {}
picks, picker_items = { "remote:devbox", "current" }, {}
local empty_ok, empty_error = pcall(actions.worktrees_create, ctx, {})
assert(not empty_ok and empty_error:find("initial commit", 1, true))
remote_refs = { ref }

-- Configured remotes retain both fetch routes.
remote_remotes = { { name = "upstream", label = "upstream" } }
picks, picker_items =
  { "remote:devbox", "fetch_current", "upstream", "fetch", "upstream", ref.ref, "existing", "shell", "open" }, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(picker_items["Worktree Launcher: Choose checkout"].fetch_current)
assert(picker_items["Choose branch or starting point"].fetch)
remote_remotes = {}

-- Returning through confirmation, program, intent and branch choices reopens
-- each previous screen and keeps the original project list without rescanning.
local function operations(operation)
  local matches = {}
  for _, request in ipairs(requests) do
    if request.operation == operation then matches[#matches + 1] = request end
  end
  return matches
end
local back = ":back"
picks, requests, queued =
  {
    "remote:devbox",
    "browse",
    remote_project.id,
    ref.ref,
    "existing",
    "shell",
    back,
    back,
    back,
    back,
    remote_project.id,
    ref.ref,
    "existing",
    "shell",
    "open",
  }, {}, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(#picks == 0 and #queued == 1)
assert(#operations("discover") == 1 and #operations("finish") == 1)
assert(#operations("plan") == 2)
assert(not picker_items["Worktree Launcher: Choose device"][back])

-- A checkout-source back action returns to device selection, which checks
-- the chosen host again. An explicit Back from a project list does not scan.
picks, requests, queued =
  {
    "remote:devbox",
    "browse",
    back,
    back,
    "remote:devbox",
    "current",
    ref.ref,
    "existing",
    "shell",
    "open",
  }, {}, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(#operations("discover") == 1 and #operations("finish") == 1)
assert(#operations("capabilities") >= 4)

-- Returning to a remote picker never automatically fetches again; cancelling
-- a branch-level fetch returns to the branch choices without side effects.
remote_remotes = { { name = "upstream", label = "upstream" } }
picks, requests, queued =
  {
    "remote:devbox",
    "fetch_current",
    "upstream",
    back,
    back,
    "current",
    "fetch",
    back,
    ref.ref,
    "existing",
    "shell",
    "open",
  }, {}, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(#operations("fetch") == 1 and #operations("finish") == 1)
remote_remotes = {}

-- Text-entry steps use Escape to go back. Reopening a previously submitted
-- name/prompt restores its value, while a changed name is planned again.
remote_programs = { shell_program, { key = "codex", name = "Codex", installed = true } }
picks, requests, queued, input_options =
  {
    "remote:devbox",
    "browse",
    remote_project.id,
    ref.ref,
    "new",
    false,
    "new",
    "feature/first",
    "shell",
    back,
    back,
    "feature/changed",
    "codex",
    false,
    "codex",
    "first prompt",
    back,
    "changed prompt",
    "open",
  }, {}, {}, {}
assert(actions.worktrees_launch(ctx, {}) == opened)
assert(#picks == 0 and #queued == 1 and #operations("finish") == 1)
assert(operations("plan")[1].input.name == "feature/first")
assert(operations("plan")[2].input.name == "feature/changed")
assert(input_options[3].title == "New branch name" and input_options[3].value == "feature/first")
assert(input_options[6].title == "Initial prompt (optional)" and input_options[6].value == "first prompt")
assert(operations("finish")[1].input.launch.prompt == "changed prompt")

-- Cancelling text entry when opening a tab in the focused checkout returns to
-- its program picker instead of opening a stale agent prompt.
picks, requests, queued = { "codex", false, "shell" }, {}, {}
assert(actions.worktrees_new_tab(ctx, {}) == opened)
assert(#operations("finish") == 1 and operations("finish")[1].input.launch.key == "shell")
remote_programs = { shell_program }

-- Missing Git is shown before selection and blocks launching; missing Worktrunk
-- still permits reusing an existing checkout, but not creating a new one.
ctx.server, ctx.session_id, ctx.block_id = nil, nil, nil
remote_capabilities.git = false
picks, requests, queued = { "remote:devbox" }, {}, {}
local ok, err = pcall(actions.worktrees_launch, ctx, {})
assert(not ok and err:find("Git is not installed", 1, true))
assert(device_items["remote:devbox"].detail == "Missing Git" and #queued == 0)
remote_capabilities.git, remote_capabilities.worktrunk = true, false
picks, requests = { "remote:devbox" }, {}
ok, err = pcall(actions.worktrees_create, ctx, {})
assert(not ok and err:find("Worktrunk", 1, true))
assert(device_items["remote:devbox"].detail == "Missing Worktrunk" and #queued == 0)
plan.reuse = false
picks = { "remote:devbox", "browse", remote_project.id, ref.ref, "existing" }
ok, err = pcall(actions.worktrees_launch, ctx, {})
assert(not ok and err:find("Worktrunk", 1, true) and #queued == 0)
plan.reuse = true
picks = { "remote:devbox", "browse", remote_project.id, ref.ref, "existing", "shell", "open" }
assert(actions.worktrees_launch(ctx, {}) == opened)
remote_capabilities.worktrunk = nil
picks, requests, queued = {}, {}, {}
assert(actions.worktrees_launch(ctx, {}) == nil)
assert(device_items["remote:devbox"].detail == "Tools unverified")
remote_capabilities.worktrunk = true

-- Readiness may change while the picker is open: recheck the selected host.
picks, requests, queued = { "remote:devbox" }, {}, {}
on_device_pick = function() remote_capabilities.git = false end
ok, err = pcall(actions.worktrees_launch, ctx, {})
on_device_pick = nil
assert(device_items["remote:devbox"].detail == "Ready" and not ok and err:find("Git is not installed", 1, true))
assert(#queued == 0)
remote_capabilities.git = true

-- A reconnected host must not replace the previously displayed instance.
picks, requests, queued = { "remote:devbox" }, {}, {}
on_device_pick = function() remote_capabilities.instance_id = "replacement" end
ok, err = pcall(actions.worktrees_launch, ctx, {})
on_device_pick = nil
assert(not ok and err:find("host changed", 1, true) and #requests == 2 and #queued == 0)
remote_capabilities.instance_id = "instance"

-- One slow relay consumes the probe budget; remaining hosts still appear and
-- can be selected, but must not be probed while building the picker.
slow_keymap, extra_host = true, true
picks, requests, queued = {}, {}, {}
assert(actions.worktrees_launch(ctx, {}) == nil)
assert(device_items["remote:devbox"].detail == "Not checked" and device_items["remote:other"].detail == "Not checked")
assert(#requests == 0 and #queued == 0)
slow_keymap, extra_host = false, false

-- Cancelling the host picker only runs read-only readiness probes.
requests, queued = {}, {}
assert(actions.worktrees_launch(ctx, {}) == nil)
assert(#requests == 1 and requests[1].operation == "capabilities" and #queued == 0)

-- A missing launcher fails on the chosen host rather than falling back.
remote_available = false
picks, requests = { "remote:devbox" }, {}
ok, err = pcall(actions.worktrees_launch, ctx, {})
assert(not ok and err:find("Remote host: devbox", 1, true))
assert(err:find("mise use -g github:jeremyhiggs/worktree-launcher@0.3.1", 1, true))
assert(err:find("mise x github:jeremyhiggs/worktree-launcher@0.3.1 -- worktree-launcher register rex-server", 1, true))
assert(err:find('cd "$HOME"', 1, true))
assert(err:find("worktree-launcher --skill", 1, true))
assert(err:find("installation without mise", 1, true))
assert(#requests == 1 and #queued == 0)
assert(device_items["remote:devbox"].detail == "Launcher not configured")
assert(device_items["remote:devbox"].subtitle == "Select for installation instructions")

setup_config.version = ""
picks, requests = { "remote:devbox" }, {}
ok, err = pcall(actions.worktrees_launch, ctx, {})
assert(not ok and err:find("worktree-launcher@latest", 1, true) and #queued == 0)
setup_config.version = "0.3.1"

remote_older = true
picks, requests = {}, {}
assert(actions.worktrees_launch(ctx, {}) == nil)
assert(device_items["remote:devbox"].detail == "Update launcher" and #requests == 0)
remote_older, remote_reachable = false, false
assert(actions.worktrees_launch(ctx, {}) == nil)
assert(device_items["remote:devbox"].detail == "Unavailable" and #requests == 0)
remote_reachable, remote_available, remote_helper_ready = true, true, false
assert(actions.worktrees_launch(ctx, {}) == nil)
assert(device_items["remote:devbox"].detail == "Launcher not ready")
remote_available, remote_helper_ready = false, true

-- Choosing the local device while a remote terminal is focused uses the
-- installer's local endpoint, not the focused terminal's API connection.
local local_project = { id = "local-project", path = "/local/project", label = "project" }
local local_plan = { path = "/local/worktrees/main", name = "main", project = local_project, reuse = true }
local local_opened = { session_id = "local-session", window_id = "local-window" }
local local_requests = {}
ctx.server, ctx.session_id, ctx.block_id = "devbox", "remote-session", "remote-block"
mock_rex.ui.input = function() return local_project.path end
exec_handler = function(argv, options)
  assert(argv[1] == "local-rex" and argv[3] == "--server" and argv[4] == "unix:///local.sock")
  local args = options.stdin
  local_requests[#local_requests + 1] = args
  local values = {
    capabilities = {
      protocol = 1,
      host_id = "local-id",
      instance_id = "local-instance",
      browse = false,
      git = true,
      worktrunk = true,
      agents = {},
    },
    selection = { project = local_project, ref = ref.ref },
    choices = { ref },
    remotes = {},
    plan = local_plan,
    programs = { { key = "shell", name = "Shell", installed = true } },
    finish = local_opened,
  }
  if args.operation ~= "capabilities" then
    assert(args.host_id == "local-id" and args.instance_id == "local-instance")
  end
  return { ok = true, stdout = values[args.operation] }
end
chunk()({ rex = "local-rex", endpoint = "unix:///local.sock" })
requests, queued = {}, {}
picks = { "local", "path", ref.ref, "existing", "shell", "open" }
assert(actions.worktrees_launch(ctx, {}) == local_opened)
assert(#requests == 0 and #queued == 1 and #picks == 0)
assert(local_requests[#local_requests].input.plan == local_plan)
assert(queued[1].session_id == local_opened.session_id)
assert(confirmation_title == "Confirm worktree launch on Local device")

exec_handler = function() return nil, "unavailable" end
picks = { "local" }
ok, err = pcall(actions.worktrees_launch, ctx, {})
assert(not ok and err:find("local Rex command", 1, true))

-- A local-only picker does not start a helper merely to show the checkout list.
ctx.server, ctx.session_id, ctx.block_id = nil, nil, nil
mock_rex.servers = function() return {} end
mock_rex.call = function(method)
  if method == "client.inspect" then
    return {
      client = { info = { kind = "app", platform = "linux" }, principal = { kind = "peer", transport = "unix" } },
    }
  end
  assert(method == "server.status")
  return { host_id = "local-id", instance_id = "local-instance" }
end
exec_handler = function() error("local-only picker started an unnecessary helper") end
picks, queued = {}, {}
assert(actions.worktrees_launch(ctx, {}) == nil)

-- A warm local discovery finishes during the short wait without opening the
-- one-second loading picker; both local source options reach the helper.
local local_scans = {}
local proxy_exec = setmetatable({
  start = function(argv, options)
    assert(argv[2] == "rex-api" and options.stdin == true)
    return {
      write = function(_, payload)
        assert(payload.operation == "discover")
        local_scans[#local_scans + 1] = payload.refresh
        return true
      end,
      close_stdin = function() end,
      wait = function(_, timeout)
        assert(timeout == 0.1)
        return { ok = true, stdout = { local_project } }
      end,
    }
  end,
}, { __call = function(_, ...) return exec_handler(...) end })
local direct_exec = mock_rex.exec
mock_rex.exec = proxy_exec
chunk()({ project_root = "/local" })
for _, source in ipairs({ "browse", "refresh" }) do
  picks, picker_items = { source }, {}
  assert(actions.worktrees_launch(ctx, {}) == nil)
  assert(picker_items["Worktree Launcher: Choose checkout"].refresh.icon == "folder")
  assert(not picker_items["Worktree Launcher: Choose checkout"][back])
  assert(picker_items["Worktree Launcher: Choose project"][local_project.id])
  assert(not picker_items["Worktree Launcher"])
end
assert(local_scans[1] == false and local_scans[2] == true)
mock_rex.exec = direct_exec
chunk()({ rex = "local-rex", endpoint = "unix:///local.sock" })

-- Even palette/key automation with an explicit session must not focus it on dry run.
ctx.session_id = "local-session"
exec_handler = function(_, options)
  local operation = options.stdin.operation
  assert(options.timeout == 23)
  if operation == "launch" then return { ok = true, stdout = { program = "shell", argv = {} } } end
  assert(operation == "plan")
  return { ok = true, stdout = local_plan }
end
assert(
  actions.worktrees_create(
    ctx,
    { checkout = local_project.path, branch = "main", dry_run = true, target_session = ctx.session_id }
  ).dry_run
)
assert(#queued == 0)

-- A relayed query uses the shorter deadline and the Git fetch path which
-- cancels its child before the relay's ten-second budget expires.
exec_handler = function(_, options)
  assert(options.timeout == 9 and options.stdin.operation == "relay_fetch")
  return { ok = true, stdout = { ref } }
end
assert(actions.worktrees_backend({ origin = "api" }, {
  operation = "fetch",
  input = { project = local_project, remote = "origin" },
  host_id = "local-id",
  instance_id = "local-instance",
})[1] == ref)
-- The desktop panel is a separate executable. Palette-only installations
-- must never try to launch the CLI as a graphical application.
mock_rex.session.view = function() return nil end
getfenv(chunk).os.getenv = function(key)
  if key == "DISPLAY" then return ":0" end
  return os.getenv(key)
end
local panel_starts = 0
mock_rex.exec = setmetatable({
  start = function(argv, options)
    assert(argv[1] == "/bundle/WorktreeLauncherPanel" and argv[2] == "rex-panel" and argv[3] == "--request")
    assert(argv[4].session_id == ctx.session_id and options.detach)
    panel_starts = panel_starts + 1
    return { pid = 42, wait = function() return nil end }
  end,
}, { __call = function() error("unexpected invocation") end })
chunk()({ helper = "/bundle/worktree-launcher", panel = "/bundle/WorktreeLauncherPanel" })
assert(actions.worktrees_launch_panel(ctx, {}).pid == 42)
assert(panel_starts == 1)
for _, config in ipairs({
  { helper = "/bundle/worktree-launcher", headless = true },
  { helper = "/bundle/worktree-launcher" },
}) do
  chunk()(config)
  local ok, err = pcall(actions.worktrees_launch_panel, ctx, {})
  assert(not ok and err:find("Use Worktree Launcher: Launch", 1, true))
end
assert(panel_starts == 1)
print("Rex Lua palette routing tests passed")
