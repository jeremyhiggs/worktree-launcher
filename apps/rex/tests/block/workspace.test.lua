local block, ctx
local path = "/projects/repo"
local unavailable, selection, creation, status_error, timer, cancelled, timer_refused
local poll_count = 0
local dismissed, left_hosts
local rex_mock = {
  block_type = function(spec) block = spec end,
  every = function(_, fn)
    timer = fn
    return { cancel = function() cancelled = true end }
  end,
  call = function(method, request)
    if method == "server.status" then
      if status_error then return nil, status_error end
      return { host_id = "local", instance_id = "fixture" }
    end
    if method == "block.method" then
      assert(request.session_id == "fixture-session" and request.block_id == "fixture-block")
      assert(request.method == "poll_launch")
      if timer_refused then return nil, "stream is not attached to session" end
      return block.methods.poll_launch.run(ctx)
    end
    assert(method == "client.action" and request.action == "worktrees_menu")
    local operation = request.args.operation
    if operation == "capabilities" then return { result = { git = true, worktrunk = true } } end
    if operation == "block_repositories" then
      if request.args.input.refresh then return { result = { { label = "updated", path = path } } } end
      return { result = { { label = "repo", path = path } } }
    end
    if operation == "block_host_mode" then
      left_hosts = request.args.input.leave
      return { result = {} }
    end
    if operation == "block_dismiss" then
      dismissed = request.args.input
      return { result = {} }
    end
    if operation == "block_branches" then
      return {
        result = {
          remotes = { { name = "origin", label = "origin" } },
          refs = {
            { ref = "refs/remotes/origin/release", kind = "remote", reason = "" },
            { ref = "refs/heads/main", checkout = path, reason = "" },
          },
        },
      }
    end
    if operation == "block_fetch" then
      assert(request.args.input.remote == "origin" and request.args.input.path == path)
      return { result = { { ref = "refs/remotes/origin/latest", kind = "remote", reason = "" } } }
    end
    if operation == "block_plan" then return { result = { path = "/worktrees/fix", name = "fix" } } end
    if operation == "block_launch" then
      assert(not creation)
      creation = request.args.input
      return { result = { operation_id = "job", session_id = "fixture-session" } }
    end
    if operation == "block_launch_status" then
      assert(request.args.input.operation_id == "job")
      poll_count = poll_count + 1
      if poll_count == 1 then return { result = { pending = true } } end
      return { result = { warning = "Checkout available at /worktrees/fix." } }
    end
    if operation == "programs" then
      return {
        result = {
          { key = "shell", name = "Shell", installed = true },
          { key = "codex", name = "Codex", installed = true },
          { key = "pi", name = "Pi", installed = false },
        },
      }
    end
    assert(operation == "block_worktrees")
    if unavailable then return nil, "Checkout is unavailable." end
    selection = request.args.input
    return {
      result = {
        project = "repo",
        host = "fixture",
        ref = "refs/heads/main",
        checkouts = {
          {
            path = path,
            branch = "main",
            status = "Clean",
            panes = {
              { label = "Shell", window_label = "Shell", session_label = "repo", block_id = "pane-first001" },
              { label = "Shell", window_label = "Shell", session_label = "repo", block_id = "pane-other002" },
            },
          },
        },
      },
    }
  end,
  text = { width = function(text) return #text end },
  tui = {
    style = function()
      return function(text) return text end
    end,
    field = function()
      return {
        text = "",
        key = function(self, event)
          self.text = self.text .. event.key
          return true
        end,
      }
    end,
  },
  settings = { helper = "fixture" },
  exec = function() return { ok = true, stdout = { 1 } } end,
  json = { encode = function(input) return input end, decode = function(output) return output end },
}
local module = assert(loadfile("apps/rex/rex/worktree_launcher/block.lua"))
setfenv(module, setmetatable({ rex = rex_mock }, { __index = _G }))
module()
ctx = { id = "fixture-block", cache = {}, options = { browse = true } }
local function keys(...)
  for _, key in ipairs({ ... }) do
    block.key(ctx, { key = key })
  end
end
local function draw(width, height)
  local rows = {}
  block.draw(ctx, {
    height = height or 20,
    width = width or 90,
    print = function(_, x, row, ...) rows[row] = (x == 1 and "" or rows[row] .. "  ") .. table.concat({ ... }) end,
    cut_top = function()
      return nil, { field = function() end }
    end,
  })
  return rows
end
ctx.cache = { page = "repositories", rows = {}, index = 1, loading = true, readiness = "Search" }
local tiny = draw(50, 6)
assert(tiny[4] == "Loading repositories…" and tiny[5] == string.rep("─", 50))
ctx.cache.loading = false
assert(draw(50, 6)[4] == "No repositories match.")
ctx.cache = {}
block.create(ctx)
assert(draw(50, 6)[4]:find(ctx.cache.rows[1].label, 1, true))
keys("enter", "enter")
assert(ctx.cache.page == "branches" and selection.path == path and not selection.explicit)
assert(ctx.cache.rows[1].label == "main" and ctx.cache.rows[1].detail == "Current branch")
keys("r", "e", "l", "enter")
assert(ctx.cache.page == "branch" and ctx.cache.base.label == "origin/release")
keys("f", "i", "x", "esc", "enter", "enter")
assert(ctx.cache.page == "programs" and #ctx.cache.rows == 2 and not creation)
keys("down", "enter")
assert(ctx.cache.page == "prompt" and not creation)
keys("H", "i", "enter")
assert(ctx.cache.page == "confirm" and not creation)
keys("up", "esc")
assert(ctx.cache.page == "prompt" and ctx.cache.rows[ctx.cache.index].key == "codex")
keys("enter")
keys("enter")
assert(creation.name == "fix" and creation.ref == "refs/remotes/origin/release")
assert(creation.execute == "codex" and creation.prompt == "Hi")
keys("enter")
assert(ctx.cache.page == "confirm" and ctx.cache.message == "Opening checkout…")
assert(poll_count == 1 and draw()[20]:find("Check status", 1, true))
timer_refused = true
timer()
assert(cancelled and ctx.cache.launch_id == "job")
keys("enter")
assert(not ctx.cache.launch_id)
assert(ctx.cache.page == "worktrees")
assert(ctx.cache.message == "Checkout available at /worktrees/fix.")
keys("enter")
unavailable = true
keys("esc")
assert(ctx.cache.page == "repositories" and ctx.cache.message == "Checkout is unavailable.")

unavailable = false
keys("enter", "down", "down", "enter")
assert(ctx.cache.page == "panes")
local panes = draw()
assert(panes[5]:find("first001", 1, true) and panes[6]:find("other002", 1, true))
assert(panes[18] == "pane-first001")
unavailable = true
keys("esc")
assert(ctx.cache.page == "repositories" and ctx.cache.message == "Checkout is unavailable.")

unavailable = false
for char in path:gmatch(".") do
  keys(char)
end
assert(#ctx.cache.rows == 1 and ctx.cache.rows[1].label == "Use entered path")
keys("enter")
assert(ctx.cache.page == "worktrees" and selection.path == path and selection.explicit)

ctx = { cache = {}, options = { browse = true, current = path } }
block.create(ctx)
assert(ctx.cache.page == "worktrees" and selection.path == path and not selection.explicit)
assert(ctx.cache.rows[ctx.cache.index].label == "New Worktree…")
assert(draw()[19] == string.rep("─", 90) and draw()[20]:find("Ctrl+R Refresh", 1, true))
keys("down", "down")
local previous = ctx.cache.inventory
keys("ctrl+r")
assert(ctx.cache.page == "worktrees" and ctx.cache.inventory ~= previous)
assert(ctx.cache.rows[ctx.cache.index].path == path)
unavailable = true
keys("ctrl+r")
assert(ctx.cache.page == "worktrees" and draw()[18] == "Checkout is unavailable.")
assert(draw()[19] == string.rep("─", 90))
local short = draw(50, 8)
assert(short[5]:find(ctx.cache.rows[ctx.cache.index].label, 1, true))
assert(short[6] == "Checkout is unavailable." and short[7] == string.rep("─", 50))
assert(short[8]:find("Ctrl+R Refresh", 1, true))
unavailable = false
keys("up", "enter")
assert(draw()[20]:find("Ctrl+R Fetch from origin", 1, true))
assert(draw(50)[19] == string.rep("─", 50))
assert(draw(50)[20]:find("Ctrl+R Fetch", 1, true))
keys("l", "a", "t", "ctrl+r")
assert(ctx.cache.page == "branches" and ctx.cache.ref_field.text == "lat")
keys("enter")
assert(draw()[2] == "refs/remotes/origin/latest")
keys("esc")
ctx.cache.remotes[2] = { name = "upstream", label = "upstream" }
keys("ctrl+r")
assert(ctx.cache.page == "remotes" and draw()[6]:find("upstream"))
keys("enter")
assert(ctx.cache.rows[1].label == "origin/latest")
ctx.cache.remotes = {}
assert(not draw()[20]:find("Ctrl+R", 1, true))
keys("esc")
keys("down", "enter", "enter")
assert(ctx.cache.page == "programs")
assert(draw()[2] == "refs/remotes/origin/release")
keys("esc", "esc")
keys("esc")
assert(ctx.cache.page == "repositories" and ctx.cache.rows[2].path == path)
assert(draw()[20]:find("Ctrl+R Refresh", 1, true))
assert(not draw()[20]:find("Ctrl+Q", 1, true))
keys("ctrl+q")
assert(not dismissed)
assert(ctx.cache.rows[2].label == "repo")
keys("ctrl+r")
assert(ctx.cache.rows[2].label == "updated")

unavailable = true
ctx = { cache = {}, options = { browse = true, current = path } }
block.create(ctx)
assert(ctx.cache.page == "repositories" and ctx.cache.message == "Checkout is unavailable.")
assert(#ctx.cache.rows == 1 and ctx.cache.rows[1].label == "repo")

unavailable = false
ctx = { cache = {}, options = { current = path, initial_intent = "new" } }
block.create(ctx)
local bases = draw()
assert(bases[1] == "Choose a base branch" and bases[5]:find("› main", 1, true))
keys("esc")
assert(draw()[2] == "Choose a worktree")

ctx = { cache = {}, options = { browse = true, initial_intent = "existing", hosts = { { label = "Another host" } } } }
block.create(ctx)
assert(draw()[1] == "Find a repository")
keys("down", "enter")
assert(block.methods.host_picker.run(ctx, {}).initial_intent == "existing")
keys("esc", "enter")
local branches = draw()
assert(branches[1] == "Choose an existing branch")
assert(branches[5]:find("› origin/release", 1, true) and #ctx.cache.rows == 2)
assert(branches[6]:find("Fetch Branches…", 1, true))
keys("enter")
assert(draw()[1] == "Choose what to launch")

ctx = { cache = {}, options = { current = path, source_block = "pane-first001" } }
block.create(ctx)
keys("down", "down")
assert(draw()[20]:find("Enter Choose pane", 1, true))
keys("down")
assert(draw()[8]:find("› New Tab…", 1, true))
keys("enter")
assert(ctx.cache.page == "programs" and ctx.cache.launch.input.fresh_tab and ctx.cache.launch.input.checkout == path)

ctx = { id = "overlay", cache = {}, options = { current = path, dismissible = true, hosts = { { label = "host" } } } }
block.create(ctx)
keys("enter", "enter")
assert(ctx.cache.page == "branch" and draw()[20]:find("Ctrl+Q Dismiss", 1, true))
keys("ctrl+q")
assert(dismissed.launcher_id == "overlay" and dismissed.restore and ctx.cache.branch_field.text == "")
dismissed = nil
keys("esc", "esc", "esc", "down", "enter")
assert(ctx.cache.page == "hosts")
keys("ctrl+q")
assert(left_hosts and dismissed)

status_error = "Rex server status is unavailable."
ctx = { cache = {}, options = { browse = true } }
block.create(ctx)
assert(draw()[18] == status_error)

print("Rex workspace block tests passed")
