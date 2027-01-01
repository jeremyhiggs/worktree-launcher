local actions, requests, queued = {}, {}, {}
local project = { id = "remote-project", path = "/remote/project", label = "project" }
local ref = { ref = "refs/heads/main", label = "main" }
local opened = { session_id = "remote-session", window_id = "remote-window" }
local ctx =
  { client_id = "client", origin = "palette", server = "devbox", session_id = "remote-session", block_id = "pane" }
local capabilities = { protocol = 1, host_id = "remote-id", instance_id = "instance" }
local fail, status_calls = nil, 0
local on_target = false
local exec_handler = function(argv, options)
  if on_target then
    assert(argv[2] == "rex-api" and options.stdin.operation == "codex_cwd" and options.stdin.pid == 123)
    return { ok = true, stdout = { cwd = project.path } }
  end
  assert(argv[1] == "/bin/sleep")
  return { ok = true, stdout = "" }
end
local mock_rex = {
  plugin = function() end,
  action = function(action) actions[action.name] = action.run end,
  server = function(label)
    assert(label == "devbox")
    return {
      call = function(method, input)
        assert(method == "client.action" and input.action == "worktrees_menu")
        local args = input.args
        requests[#requests + 1] = args
        if args.operation == "capabilities" then return { result = capabilities } end
        assert(args.host_id == "remote-id" and args.instance_id == "instance")
        if fail then return nil, fail end
        if args.operation == "terminal_directory" then
          assert(input.session_id == ctx.session_id and input.block_id == ctx.block_id)
          on_target = true
          local result = actions.worktrees_menu({
            origin = "api",
            session_id = input.session_id,
            block_id = input.block_id,
          }, args)
          on_target = false
          return { result = result }
        end
        if args.operation == "selection" then
          assert(args.input.path == project.path and args.input.explicit)
          return { result = { project = project, ref = ref.ref, checkout = project.path } }
        end
        if args.operation == "launch_status" then
          assert(args.input.operation_id == "fixture")
          status_calls = status_calls + 1
          return { result = status_calls == 1 and { pending = true } or { opened = opened } }
        end
        assert(args.input.current_checkout_only and args.input.session_id == ctx.session_id)
        assert(args.input.plan.path == project.path and args.input.launch.key == "shell")
        if args.operation == "start_launch" then return { result = { operation_id = "fixture" } } end
        error("Unexpected remote operation: " .. args.operation)
      end,
    }
  end,
  call = function(method, input)
    if method == "server.status" then
      if on_target then return { host_id = "remote-id", instance_id = "instance", api_revision = 69 } end
      assert(not ctx.server)
      return { host_id = "local-id", instance_id = "local-instance", api_revision = 69 }
    end
    if method == "client.inspect" then
      return {
        client = { info = { kind = "app", platform = "linux" }, principal = { kind = "peer", transport = "unix" } },
      }
    end
    assert(on_target and method == "com.superlogical.terminal.process")
    assert(input.session_id == ctx.session_id and input.block_id == ctx.block_id)
    return { foreground = { name = "codex", pid = 123 } }
  end,
  session = {
    view = function()
      assert(on_target)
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
  client = {
    queue = function(action, args)
      assert(action == "session.select")
      queued[#queued + 1] = args
    end,
  },
}
local chunk = assert(loadfile("apps/rex/rex/worktree_launcher/actions.lua"))
setfenv(chunk, setmetatable({ rex = mock_rex, os = setmetatable({}, { __index = os }) }, { __index = _G }))
local function setup(config)
  config.workspace_module = "fixture.workspace_block"
  chunk()(config)
end
local function run(operation, context, input)
  return actions.worktrees_menu(context, { operation = operation, input = input })
end
setup({})

assert(run("new_tab", ctx, { execute = "shell" }) == opened)
assert(requests[4].operation == "start_launch" and status_calls == 2 and #queued == 1)
assert(queued[1].window_id == opened.window_id)

fail, queued = "remote checkout unavailable", {}
local ok, err = pcall(run, "new_tab", ctx, { execute = "shell" })
assert(not ok and err:find(fail, 1, true) and #queued == 0)

ctx.server, ctx.block_id = nil, nil
local local_project = { id = "local-project", path = "/local/project", label = "project" }
local local_plan = { path = "/local/worktrees/main", name = "main", project = local_project, reuse = true }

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
  run(
    "create",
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
assert(actions.worktrees_menu({ origin = "api" }, {
  operation = "fetch",
  input = { project = local_project, remote = "origin" },
  host_id = "local-id",
  instance_id = "local-instance",
})[1] == ref)

print("Rex Lua automation tests passed")
