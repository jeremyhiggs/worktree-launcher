local ink = { light = "#192437", dark = "#e6edf7" }
local soft = { light = "#526685", dark = "#92acd7" }
local tint = { light = "#e1ebfb", dark = "#243554" }
local heading = rex.tui.style({ fg = ink, bold = true })
local muted = rex.tui.style({ fg = soft })
local divider = rex.tui.style({ fg = { light = "#bcc8db", dark = "#465267" } })
local highlight = rex.tui.style({ fg = ink, bg = tint, bold = true })
local selected_detail = rex.tui.style({ fg = { light = "#355684", dark = "#abc9f5" }, bg = tint })
local accent = rex.tui.style({ fg = { light = "#215da9", dark = "#89bbff" } })
local dirty = rex.tui.style({ fg = { light = "#965400", dark = "#f3be72" } })
local warning = rex.tui.style({ fg = "#ffe2a1", bg = "#493413", bold = true })

local function backend(cache, operation, input)
  local reply, err = rex.call("client.action", {
    action = "worktrees_menu",
    args = { operation = operation, input = input, host_id = cache.host_id, instance_id = cache.instance_id },
  })
  if not reply then return nil, err or "The launcher request failed." end
  return reply.result
end

local function filter_repositories(cache)
  local query = cache.repo_field.text
  cache.rows, cache.index = {}, 1
  if query == "" then
    cache.rows = cache.repositories or {}
    return
  end
  local absolute = query:sub(1, 1) == "/"
  if absolute then cache.rows[1] = { label = "Use entered path", path = query, explicit = true } end
  if not cache.candidates or #cache.candidates == 0 then return end
  local result = rex.exec({ rex.settings.helper, "rex-match-repositories", "--request", "-" }, {
    stdin = rex.json.encode({ query = query, candidates = cache.candidates }),
    env = rex.settings.env,
    timeout = 2,
  })
  local indexes = result and result.ok and rex.json.decode(result.stdout)
  if not indexes then
    cache.message = "Could not search repositories. Try an absolute checkout path."
    return
  end
  for _, index in ipairs(indexes) do
    local repo = cache.repositories[index]
    if not absolute or repo.path ~= query then cache.rows[#cache.rows + 1] = repo end
  end
end

local function show_repositories(cache, refresh)
  cache.page = "repositories"
  if cache.repositories and not refresh then return filter_repositories(cache) end
  cache.repositories = {}
  if cache.current then cache.repositories[1] = { label = "Current checkout", path = cache.current } end
  if cache.browse then
    local repos, err = backend(cache, "block_repositories", { refresh = refresh })
    if not repos then cache.message = err end
    for _, repo in ipairs(repos or {}) do
      cache.repositories[#cache.repositories + 1] = repo
    end
  end
  if cache.hosts then cache.repositories[#cache.repositories + 1] = { label = "Change Host…", change_host = true } end
  cache.candidates = {}
  for i, repo in ipairs(cache.repositories) do
    if repo.path then cache.candidates[i] = repo.label .. "\t" .. repo.path end
  end
  filter_repositories(cache)
end

local function leave_hosts(cache)
  cache.page = "repositories"
  filter_repositories(cache)
end

local function show_hosts(cache)
  cache.page, cache.rows, cache.index = "hosts", cache.hosts, 1
  for i, host in ipairs(cache.rows) do
    if host.current then cache.index = i end
  end
  local entered, err = backend(cache, "block_host_mode", { launcher_id = cache.id })
  if not entered then
    leave_hosts(cache)
    cache.message = err
  end
end

local function has_source_pane(cache, row)
  for _, pane in ipairs(row and row.panes or {}) do
    if pane.block_id == cache.source_block then return true end
  end
  return false
end

local function show_worktrees(cache, repo)
  local inventory, err = backend(cache, "block_worktrees", { path = repo.path, explicit = repo.explicit == true })
  if not inventory then
    cache.message = err
    return false
  end
  cache.page, cache.repo, cache.inventory = "worktrees", repo, inventory
  cache.rows, cache.index =
    {
      { label = "New Worktree…", action = "new" },
      { label = "Open Existing Branch…", action = "existing" },
    }, 1
  local source
  for _, checkout in ipairs(inventory.checkouts) do
    if has_source_pane(cache, checkout) then source = checkout end
    checkout.label = checkout.branch
    local count = #checkout.panes
    checkout.detail = count == 0 and "No linked pane" or count .. (count == 1 and " pane" or " panes")
    if checkout.status == "Dirty" then
      checkout.detail = "Uncommitted changes · " .. checkout.detail
    elseif checkout.status ~= "Clean" then
      checkout.detail = checkout.status .. " · " .. checkout.detail
    end
    cache.rows[#cache.rows + 1] = checkout
  end
  if source then
    cache.rows[#cache.rows + 1] = { label = "New Tab…", detail = source.branch, path = source.path, fresh_tab = true }
  end
  return true
end

local function show_programs(cache, input)
  local programs, err = backend(cache, "programs")
  if not programs then
    cache.message = err
    return
  end
  cache.launch = { input = input, page = cache.page, rows = cache.rows, index = cache.index }
  cache.page, cache.rows, cache.index = "programs", {}, 1
  cache.prompt_field = rex.tui.field({})
  for _, program in ipairs(programs) do
    if program.installed then cache.rows[#cache.rows + 1] = { label = program.name, key = program.key } end
  end
end

local function filter_branches(cache)
  local query = cache.ref_field.text:lower()
  cache.rows, cache.index = {}, 1
  for _, ref in ipairs(cache.refs) do
    if ref.label:lower():find(query, 1, true) then cache.rows[#cache.rows + 1] = ref end
  end
  if query == "" and #cache.remotes > 0 then
    cache.rows[#cache.rows + 1] = { label = "Fetch Branches…", fetch = true }
  end
end

local function set_refs(cache, refs)
  cache.refs = {}
  for _, ref in ipairs(refs) do
    if cache.intent == "new" or (not ref.checkout and ref.reason == "") then
      local label = ref.ref:gsub("^refs/heads/", ""):gsub("^refs/remotes/", "")
      local row = { label = label, ref = ref.ref, detail = ref.kind == "remote" and "Remote" or nil }
      if ref.ref == cache.inventory.ref then
        row.detail = "Current branch"
        table.insert(cache.refs, 1, row)
      else
        cache.refs[#cache.refs + 1] = row
      end
    end
  end
  cache.page = "branches"
  filter_branches(cache)
end

local function checkout_request(cache, operation, input)
  input.path, input.explicit = cache.repo.path, cache.repo.explicit == true
  input.launcher_id = cache.id
  return backend(cache, operation, input)
end

local function show_branches(cache, intent)
  local inventory, err = checkout_request(cache, "block_branches", {})
  if not inventory then
    cache.message = err
    return
  end
  cache.intent, cache.remotes = intent, inventory.remotes
  cache.ref_field, cache.branch_field = rex.tui.field({}), rex.tui.field({})
  set_refs(cache, inventory.refs)
end

local function open_repository(cache, repo)
  if not show_worktrees(cache, repo) then return false end
  if cache.initial_intent then
    local intent = cache.initial_intent
    cache.initial_intent = nil
    show_branches(cache, intent)
  end
  return true
end

local function fetch_branches(cache, remote)
  local refs, err = checkout_request(cache, "block_fetch", { remote = remote.name })
  if not refs then
    cache.message = err
    return
  end
  set_refs(cache, refs)
end

local function choose_remote(cache)
  if #cache.remotes == 1 then return fetch_branches(cache, cache.remotes[1]) end
  cache.page, cache.rows, cache.index = "remotes", cache.remotes, 1
end

local function return_to_worktrees(cache)
  if show_worktrees(cache, cache.repo) then return end
  local err = cache.message
  show_repositories(cache, false)
  cache.message = err
end

local function dismiss_launcher(cache, restore)
  local _, err = backend(cache, "block_dismiss", { launcher_id = cache.id, restore = restore })
  cache.message = err
end

local function show_opened(cache, operation, opened, err)
  if not opened then
    cache.message = err
    return
  end
  if cache.dismissible and not opened.warning then return dismiss_launcher(cache) end
  if operation ~= "block_resume" then
    return_to_worktrees(cache)
    if opened.warning then cache.message = opened.warning end
  else
    cache.message = opened.warning or ("Opened " .. opened.path)
  end
end

local function poll_launch(cache)
  if not cache.launch_id then return {} end
  local opened, err = backend(cache, "block_launch_status", {
    launcher_id = cache.id,
    operation_id = cache.launch_id,
  })
  if opened and opened.pending then return opened end
  cache.launch_id = nil
  show_opened(cache, "block_launch", opened, err)
  return {}
end

local function choose(cache, operation, input)
  local opened, err = checkout_request(cache, operation, input)
  if operation == "block_launch" and opened then
    cache.launch_id, cache.message = opened.operation_id, "Opening checkout…"
    -- A block method redraws the screen after updating its cache.
    local timer
    timer = rex.every(0.25, function()
      local reply = rex.call("block.method", {
        session_id = opened.session_id,
        block_id = cache.id,
        method = "poll_launch",
        args = {},
      })
      if not reply or not reply.pending then timer:cancel() end
    end)
  else
    show_opened(cache, operation, opened, err)
  end
end

local function review_launch(cache, program)
  local input = cache.launch.input
  input.execute = program.key
  input.prompt = program.key ~= "shell" and cache.prompt_field.text or nil
  local preview, err = checkout_request(cache, "block_plan", input)
  if not preview then
    cache.message = err
    return
  end
  input.reviewed, cache.launch.program = preview, program.label
  cache.launch.review_from, cache.page = cache.page, "confirm"
end

local function submit(cache)
  local row = cache.rows[cache.index]
  if cache.page == "repositories" then
    if row and row.change_host then
      show_hosts(cache)
    elseif row then
      open_repository(cache, row)
    end
  elseif cache.page == "branches" and row then
    if row.fetch then
      choose_remote(cache)
    elseif cache.intent == "new" then
      cache.page, cache.base = "branch", row
    else
      show_programs(cache, { action = "existing", ref = row.ref })
    end
  elseif cache.page == "remotes" and row then
    fetch_branches(cache, row)
  elseif cache.page == "branch" then
    if cache.branch_field.text ~= "" then
      show_programs(cache, { action = "new", name = cache.branch_field.text, ref = cache.base.ref })
    end
  elseif cache.page == "programs" and row then
    if row.key == "shell" then
      review_launch(cache, row)
    else
      cache.page = "prompt"
    end
  elseif cache.page == "prompt" then
    review_launch(cache, row)
  elseif cache.page == "confirm" then
    choose(cache, "block_launch", cache.launch.input)
  elseif cache.page == "panes" and row then
    choose(cache, "block_resume", { checkout = cache.checkout.path, pane = row })
  elseif cache.page == "worktrees" and row then
    if row.action then
      show_branches(cache, row.action)
    elseif row.fresh_tab then
      show_programs(cache, { checkout = row.path, fresh_tab = true })
    elseif #row.panes == 0 then
      show_programs(cache, { checkout = row.path })
    elseif #row.panes == 1 then
      choose(cache, "block_resume", { checkout = row.path, pane = row.panes[1] })
    else
      cache.page, cache.checkout, cache.rows, cache.index = "panes", row, row.panes, 1
    end
  end
end

local function keys(cache, ev)
  local key = ev.key
  local dismiss = key == "ctrl+q"
  if dismiss and not cache.dismissible then return end
  if cache.page == "hosts" then
    if dismiss or key == "esc" or key == "escape" then
      leave_hosts(cache)
      backend(cache, "block_host_mode", { launcher_id = cache.id, leave = true })
      if not dismiss then return end
    elseif key == "enter" then
      return
    end
  end
  if dismiss then
    dismiss_launcher(cache, true)
  elseif key == "enter" then
    submit(cache)
  elseif key == "esc" or key == "escape" then
    if cache.page == "branch" then
      cache.page = "branches"
    elseif cache.page == "remotes" then
      cache.page = "branches"
      filter_branches(cache)
    elseif cache.page == "confirm" then
      cache.page = cache.launch.review_from
    elseif cache.page == "prompt" then
      cache.page = "programs"
    elseif cache.page == "programs" then
      cache.page, cache.rows, cache.index = cache.launch.page, cache.launch.rows, cache.launch.index
    elseif cache.page == "panes" or cache.page == "branches" then
      return_to_worktrees(cache)
    elseif cache.page == "worktrees" then
      show_repositories(cache, false)
    elseif cache.dismissible then
      dismiss_launcher(cache, true)
    else
      cache.repo_field = rex.tui.field({})
      filter_repositories(cache)
    end
  elseif key == "ctrl+r" and cache.page == "repositories" then
    show_repositories(cache, true)
  elseif key == "ctrl+r" and cache.page == "worktrees" then
    local selected = cache.rows[cache.index]
    if not show_worktrees(cache, cache.repo) then return end
    for i, row in ipairs(cache.rows) do
      if row.action == selected.action and row.path == selected.path and row.fresh_tab == selected.fresh_tab then
        cache.index = i
        break
      end
    end
  elseif key == "ctrl+r" and cache.page == "branches" and #cache.remotes > 0 then
    choose_remote(cache)
  elseif cache.page == "confirm" then
    return
  elseif cache.page == "branch" then
    cache.branch_field:key(ev)
  elseif cache.page == "prompt" then
    cache.prompt_field:key(ev)
  elseif key == "up" then
    cache.index = math.max(1, cache.index - 1)
  elseif key == "down" then
    cache.index = math.min(math.max(1, #cache.rows), cache.index + 1)
  elseif cache.page == "repositories" then
    if cache.repo_field:key(ev) then filter_repositories(cache) end
  elseif cache.page == "branches" then
    if cache.ref_field:key(ev) then filter_branches(cache) end
  end
end

local function line(frame, row, text, style)
  if row < 1 or row > frame.height then return end
  local printable = text:gsub("%c", " ")
  frame:print(1, row, style and style(printable) or printable)
end

local function draw_footer(cache, frame)
  line(frame, frame.height - 1, string.rep("─", frame.width), divider)
  local x = 1
  local compact = frame.width < 64
  local function hint(key, action)
    local size = rex.text.width(key) + 1 + rex.text.width(action)
    if x + size - 1 > frame.width then return end
    frame:print(x, frame.height, heading(key), muted(" " .. action))
    x = x + size + (compact and 1 or 2)
  end
  if cache.launch_id then return hint("Enter", "Check status") end
  local enter = "Select"
  local selected = cache.rows[cache.index]
  if cache.page == "branch" then
    enter = "Continue"
  elseif cache.page == "confirm" then
    enter = "Launch"
  elseif cache.page == "prompt" or cache.page == "programs" then
    enter = "Continue"
  elseif cache.page == "panes" then
    enter = selected and selected.minimized and "Pane minimized" or "Resume pane"
  elseif cache.page == "worktrees" and selected and selected.panes then
    local count = #selected.panes
    if count == 0 then
      enter = "Choose program"
    elseif count == 1 then
      enter = selected.panes[1].minimized and "Pane minimized" or "Resume pane"
    else
      enter = "Choose pane"
    end
  end
  if enter == "Pane minimized" then
    hint("", enter)
  else
    hint(compact and "↵" or "Enter", enter)
  end
  local list = cache.page ~= "branch" and cache.page ~= "prompt" and cache.page ~= "confirm"
  local fetch = cache.page == "branches" and #cache.remotes > 0
  local refresh = cache.page == "worktrees" or (cache.page == "repositories" and cache.browse)
  if list and (not compact or not (fetch or refresh)) then hint("↑↓", "Move") end
  if refresh then
    hint("Ctrl+R", "Refresh")
  elseif fetch then
    local target = #cache.remotes == 1 and cache.remotes[1].name or "remote…"
    local action = "Fetch from " .. target:gsub("%c", " ")
    local suffix = cache.dismissible and "  Esc Back  Ctrl+Q Dismiss" or "  Esc Back"
    local fits = x - 1 + rex.text.width("Ctrl+R " .. action .. suffix) <= frame.width
    hint("Ctrl+R", fits and action or "Fetch")
  end
  if cache.page == "repositories" then
    if cache.dismissible then hint("Esc", "Close") end
  else
    hint("Esc", cache.page == "worktrees" and "Repos" or "Back")
  end
  if cache.dismissible then hint("Ctrl+Q", "Dismiss") end
end

local function draw(ctx, frame)
  local cache = ctx.cache
  local field
  if cache.page == "branch" then
    line(frame, 1, "New worktree from " .. cache.base.label, heading)
    line(frame, 2, "Branch name", muted)
    field = cache.branch_field
  elseif cache.page == "programs" then
    local input = cache.launch.input
    line(frame, 1, "Choose what to launch", heading)
    line(frame, 2, input.name or input.checkout or input.ref, muted)
  elseif cache.page == "prompt" then
    line(frame, 1, "Launch " .. cache.rows[cache.index].label, heading)
    line(frame, 2, "Initial prompt (optional)", muted)
    field = cache.prompt_field
  elseif cache.page == "confirm" then
    local launch = cache.launch
    local action = launch.input.checkout and "Open" or "Create worktree for"
    line(frame, 1, action .. " " .. launch.input.reviewed.name, heading)
    line(frame, 2, cache.inventory.host .. "  ·  " .. launch.program, muted)
    line(frame, 4, launch.input.reviewed.path, accent)
  elseif cache.page == "branches" then
    line(frame, 1, cache.intent == "new" and "Choose a base branch" or "Choose an existing branch", heading)
    line(frame, 2, "Filter local and fetched remote branches", muted)
    field = cache.ref_field
  elseif cache.page == "remotes" then
    line(frame, 1, "Fetch branches from", heading)
    line(frame, 2, cache.inventory.project .. "  ·  " .. cache.inventory.host, muted)
  elseif cache.page == "repositories" then
    line(frame, 1, "Find a repository", heading)
    line(frame, 2, cache.readiness, muted)
    field = cache.repo_field
  elseif cache.page == "hosts" then
    line(frame, 1, "Change Host", heading)
    line(frame, 2, "Choose a connected Rex host", muted)
  else
    line(frame, 1, cache.inventory.project .. "  ·  " .. cache.inventory.host, heading)
    line(
      frame,
      2,
      cache.page == "panes" and ("Choose pane for " .. cache.checkout.branch) or "Choose a worktree",
      muted
    )
  end
  if frame.height >= 3 and field then
    local _, body = frame:cut_top(2)
    body:field(field)
  end
  if cache.page ~= "branch" and cache.page ~= "prompt" and cache.page ~= "confirm" then
    local detail_row = frame.height - (cache.message and 3 or 2)
    local first = detail_row < 5 and 4 or 5
    local height = detail_row == first and 1 or math.max(0, detail_row - first)
    local offset = math.max(0, cache.index - height)
    for i = offset + 1, math.min(offset + height, #cache.rows) do
      local item = cache.rows[i]
      local selected = i == cache.index
      local prefix = selected and "› " or "  "
      local title = item.label or item.block_id
      local detail = item.detail
      if cache.page == "hosts" and item.current then detail = "Current host" end
      if cache.page == "panes" then
        title = item.label and (item.label .. " [" .. item.block_id:sub(-8) .. "]") or item.block_id
        detail = (item.session_label or item.session_id) .. " · " .. (item.window_label or item.window_id)
        if item.minimized then detail = "Minimized · " .. detail end
      end
      local row = first + i - offset - 1
      if selected then line(frame, row, string.rep(" ", frame.width), highlight) end
      local label = (prefix .. title):gsub("%c", " ")
      local style = item.status == "Dirty" and dirty or muted
      if detail then
        frame:print(
          1,
          row,
          selected and highlight(label) or label,
          (selected and selected_detail or style)("   " .. detail:gsub("%c", " "))
        )
      else
        line(frame, row, label, selected and highlight or nil)
      end
    end
    local row = cache.rows[cache.index]
    if row then
      local detail = cache.page == "panes" and row.block_id or row.path
      if detail and detail_row > 5 then line(frame, detail_row, detail, accent) end
    elseif cache.page == "repositories" then
      line(frame, first, cache.loading and "Loading repositories…" or "No repositories match.", muted)
    elseif cache.page == "branches" then
      line(frame, first, #cache.refs == 0 and "No eligible branches." or "No branches match.", muted)
    end
  end
  if cache.message then line(frame, frame.height - 2, cache.message, warning) end
  draw_footer(cache, frame)
end

rex.block_type({
  name = "com.jeremyhiggs.worktrees.launcher",
  title = "Worktree Launcher",
  create = function(ctx)
    local cache = ctx.cache
    cache.id, cache.current, cache.browse = ctx.id, ctx.options.current, ctx.options.browse
    cache.dismissible = ctx.options.dismissible
    cache.hosts = ctx.options.hosts
    cache.source_block = ctx.options.source_block
    cache.initial_intent = ctx.options.initial_intent
    cache.repo_field = rex.tui.field({})
    cache.page, cache.rows, cache.index = "repositories", {}, 1
    local search = cache.browse and "Search by name or path" or "Enter an absolute checkout path"
    cache.readiness = search
    cache.loading = true
    local host, err = rex.call("server.status", {})
    if not host then
      cache.message, cache.loading = err or "Could not read Rex server status.", false
      return
    end
    cache.host_id, cache.instance_id = host.host_id, host.instance_id
    local ready = backend(cache, "capabilities")
    if ready then
      local tools = not ready.git and "Git unavailable" or (not ready.worktrunk and "Existing worktrees only")
      cache.readiness = (ready.host and ready.host ~= "" and ready.host .. "  ·  " or "") .. (tools or search)
    end
    if not (cache.current and open_repository(cache, { path = cache.current })) then
      cache.current = nil
      show_repositories(cache, false)
    end
    cache.loading = false
  end,
  draw = draw,
  methods = {
    poll_launch = {
      description = "Update the launcher with the result of the current launch.",
      args = {},
      run = function(ctx) return poll_launch(ctx.cache) end,
    },
    host_picker = {
      description = "Read or cancel the launcher host selection.",
      args = { cancel = "boolean?", message = "string?" },
      run = function(ctx, args)
        local cache = ctx.cache
        if cache.page ~= "hosts" then return {} end
        if args.cancel then
          leave_hosts(cache)
          return {}
        end
        cache.message = args.message
        local choice = cache.rows[cache.index]
        if not choice then return {} end
        return {
          active = true,
          current = choice.current,
          name = choice.name,
          local_server = choice.local_server,
          initial_intent = cache.initial_intent,
        }
      end,
    },
  },
  key = function(ctx, ev)
    local cache = ctx.cache
    if cache.loading then return true end
    if cache.launch_id then
      if ev.key == "enter" and ev.action ~= "release" then poll_launch(cache) end
      return true
    end
    cache.message = nil
    keys(cache, ev)
    return true
  end,
})
