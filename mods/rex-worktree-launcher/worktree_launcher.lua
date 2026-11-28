local terminal = "com.superlogical.terminal"
local shell = terminal .. ".shell"
local picker_limit = 2000
local launcher_title = "Worktree Launcher"

local function checked(value, err)
  if value == nil then error(err or "Worktree Launcher request failed.", 0) end
  return value
end

local function answer(value, reason, detail)
  if value == nil and reason ~= "cancelled" then
    error("Rex could not complete the prompt: " .. (detail or reason or "unknown error"), 0)
  end
  return value
end

local function local_terminals(view, host_id)
  local blocks = {}
  for _, window in ipairs(view.windows or {}) do
    for _, layer in ipairs(window.layers or {}) do
      for _, block in ipairs(layer.blocks or {}) do
        if block.host_id == host_id and block.creator_name == terminal then
          blocks[#blocks + 1] = block.block_id
        end
      end
    end
  end
  return blocks
end

local function terminal_directory(session_id, block_id)
  local process = rex.call(terminal .. ".process", {
    session_id = session_id, block_id = block_id, args = {},
  })
  if process and not process.last_exit and process.foreground then
    return process.foreground.cwd
  end
end

local function terminal_palette(ctx)
  if not ctx.block_id then return nil end
  local result = rex.call(terminal .. ".format", {
    session_id = ctx.session_id, block_id = ctx.block_id,
    args = { format = "vt", extra_palette = true, max_bytes = 2048 },
  })
  if not result or not result.content then return nil end
  -- Rex serializes ANSI colors before the screen. Forward only color values.
  local names = { ["0"] = "dark", ["4"] = "accent", ["7"] = "light", ["15"] = "bright" }
  local palette = {}
  for index, r, g, b in result.content:gmatch("\27%]4;(%d+);rgb:(%x%x)/(%x%x)/(%x%x)") do
    if names[index] then palette[names[index]] = r .. g .. b end
  end
  if palette.dark and palette.light and palette.accent then return palette end
end

local function can_open_desktop_panel(ctx)
  if not ctx.client_id then return false end
  local result = rex.call("client.inspect", { client_id = ctx.client_id })
  local client = result and result.client
  local info = client and client.info
  local principal = client and client.principal
  if not info or not principal or client.connection_state == "lost"
    or principal.kind ~= "peer" or principal.transport ~= "unix"
    or (info.kind ~= "app" and info.kind ~= "cli") then
    return false
  end
  if info.platform == "macos" then return true end
  if info.platform == "linux" or info.platform == "freebsd" then
    return (os.getenv("DISPLAY") or "") ~= "" or (os.getenv("WAYLAND_DISPLAY") or "") ~= ""
  end
  return false
end

local function session_label(project, branch)
  local label = project.label .. " · " .. branch
  local last = 128
  while label:byte(last + 1) and label:byte(last + 1) >= 128 and label:byte(last + 1) < 192 do
    last = last - 1
  end
  return label:sub(1, last)
end

local function notify_worktree_created(request)
  local title = "Worktree created"
  local body = request.project.label .. " · " .. request.name
  local opts = { detach = true, timeout = 3, stdout = false, stderr = false }
  local process = rex.exec.start({
    "/usr/bin/osascript", "-e",
    "on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run",
    "--", body, title,
  }, opts)
  if not process and (os.getenv("DBUS_SESSION_BUS_ADDRESS") or os.getenv("DISPLAY") or os.getenv("WAYLAND_DISPLAY")) then
    rex.exec.start({ "notify-send", "--app-name", launcher_title, "--", title, body }, opts)
  end
end

return function(config)
  config = config or {}
  for _, field in ipairs({ "helper", "panel_app", "panel_helper", "project_root", "worktree_root" }) do
    local value = config[field]
    if value ~= nil and (type(value) ~= "string" or value:sub(1, 1) ~= "/") then
      error("Worktree Launcher: " .. field .. " must be an absolute path.", 0)
    end
  end
  if config.path ~= nil and (type(config.path) ~= "string" or config.path == "") then
    error("Worktree Launcher: path must be a nonempty list of tool directories.", 0)
  end
  local helper = config.helper or "worktree-launcher"
  local opening = {}

  local function request_command(operation, args)
    args = args or {}
    args.operation = operation
    args.config = { project_root = config.project_root, worktree_root = config.worktree_root }
    local env
    if config.path then
      local path = os.getenv("PATH")
      env = { PATH = path and config.path .. ":" .. path or config.path }
    end
    return { helper, "rex-api", "--request", "-" }, {
      stdin = checked(rex.json.encode(args)), env = env, timeout = 23,
    }
  end

  local function response(result, err)
    if not result then return nil, "Cannot run the Worktree Launcher helper: " .. (err or helper) end
    if result.timed_out then return nil, "The Worktree Launcher helper timed out." end
    local value = rex.json.decode(result.stdout)
    if result.ok and value ~= nil then return value end
    if value and value.error then return nil, value.error.message end
    if result.stderr ~= "" then return nil, result.stderr end
    return nil, "The Worktree Launcher helper returned an invalid response. Build the helper from this checkout."
  end

  local function request(operation, args)
    return response(rex.exec(request_command(operation, args)))
  end

  local function current_directory(ctx, host_id)
    if not ctx.session_id or not ctx.block_id then return nil end
    local view = rex.session.view{ session_id = ctx.session_id }
    if not view then return nil end
    for _, block_id in ipairs(local_terminals(view, host_id)) do
      if block_id == ctx.block_id then
        local path = terminal_directory(ctx.session_id, block_id)
        -- A newly opened tab may not have a foreground process yet.
        for _ = 1, 5 do
          if path then break end
          rex.exec({ "/bin/sleep", "0.1" }, { timeout = 1 })
          path = terminal_directory(ctx.session_id, block_id)
        end
        return path
      end
    end
  end

  local function current_selection(ctx, host_id)
    local cwd = current_directory(ctx, host_id)
    if not cwd then return nil end
    local selected = request("selection", { path = cwd })
    if selected or not config.project_root then return selected end
    return request("selection", { path = cwd, explicit = true })
  end

  local function enter_checkout()
    local path = answer(rex.ui.input{ title = "Checkout path", placeholder = "/path/to/checkout", confirm = "Use checkout" })
    if path == nil then return nil end
    local selected = checked(request("selection", { path = path, explicit = true }))
    return selected.project, selected.ref
  end

  local function next_project_picker(options)
    local id, reason, detail = rex.ui.pick(options)
    if reason == "busy" then
      -- After a timeout Rex may still be dismissing the previous picker.
      rex.exec({ "/bin/sleep", "0.15" }, { timeout = 1 })
      return rex.ui.pick(options)
    end
    return id, reason, detail
  end

  local function pick_project(ctx, host_id)
    local projects, discovery_error, current
    local path_item = { id = "path", title = "Enter checkout path…", icon = "folder" }
    if config.project_root then
      local argv, opts = request_command("discover")
      local payload = opts.stdin
      opts.stdin = true
      local scan, err = rex.exec.start(argv, opts)
      if scan then
        local written
        written, err = scan:write(payload)
        scan:close_stdin()
        if written then
          if scan:running() then
            local loading_items = {
              { id = "browse", title = "Browse projects…", icon = "folder" },
              path_item,
            }
            if ctx.block_id then
              table.insert(loading_items, 2, { id = "current", title = "Use focused checkout", icon = "folder" })
            end
            local id, reason, detail = rex.ui.pick{
              title = launcher_title .. ": Choose project source",
              placeholder = "Project discovery runs in the background",
              items = loading_items,
            }
            if id == nil or id == "path" then
              if scan:running() then scan:kill() end
              if id == "path" then return enter_checkout() end
              return answer(id, reason, detail)
            end
            if id == "current" then
              current = current_selection(ctx, host_id)
              if current then
                if scan:running() then scan:kill() end
                return current.project, current.ref
              end
            end
            while scan:running() do
              local _, loading_reason, loading_detail = next_project_picker{
                title = launcher_title .. ": Scanning projects…",
                placeholder = "Press Esc to cancel",
                items = {},
                timeout = 1,
              }
              if loading_reason ~= "timeout" then
                if scan:running() then scan:kill() end
                return answer(nil, loading_reason, loading_detail)
              end
            end
          end
          projects, err = response(scan:wait())
        elseif scan:running() then
          scan:kill()
        end
      end
      if not projects then discovery_error = err end
    end
    current = current or current_selection(ctx, host_id)
    local items, by_id = {}, {}
    if current then
      local project = current.project
      items[1] = { id = project.id, title = project.label, subtitle = project.path, detail = "Current checkout", icon = "folder" }
      by_id[project.id] = project
    end
    for _, project in ipairs(projects or {}) do
      if #items >= picker_limit - 1 then break end
      if not by_id[project.id] then
        items[#items + 1] = { id = project.id, title = project.label, subtitle = project.path, icon = "folder" }
        by_id[project.id] = project
      end
    end
    path_item.subtitle = discovery_error
    items[#items + 1] = path_item
    local id = answer(next_project_picker{ title = launcher_title .. ": Choose project", placeholder = "Filter projects", items = items })
    if id == nil then return nil end
    if id == "path" then return enter_checkout() end
    return by_id[id], current and current.project.id == id and current.ref or nil
  end

  local function fetch_refs(project)
    local remotes = checked(request("remotes", { project = project }))
    local items = {}
    for _, remote in ipairs(remotes) do
      if #items >= picker_limit then break end
      items[#items + 1] = { id = remote.name, title = remote.label, icon = "globe" }
    end
    if #items == 0 then error("This project has no configured Git remotes.", 0) end
    local remote = answer(rex.ui.pick{ title = "Fetch Git remote", items = items })
    if remote == nil then return nil end
    return checked(request("fetch", { project = project, remote = remote }))
  end

  local function pick_ref(project, default_ref, intent)
    local refs = checked(request("choices", { project = project }))
    local title = ({ new = "Choose starting branch", existing = "Choose branch to open" })[intent] or "Choose branch or starting point"
    while true do
      local items, by_ref = {}, {}
      for _, ref in ipairs(refs) do
        by_ref[ref.ref] = ref
        if #items < picker_limit - 1 then
          local item = {
            id = ref.ref, title = ref.label, subtitle = ref.checkout or ref.ref,
            detail = ref.ref == default_ref and "Current branch" or nil, icon = "branch",
          }
          if ref.ref == default_ref then table.insert(items, 1, item) else items[#items + 1] = item end
        end
      end
      items[#items + 1] = { id = "fetch", title = "Fetch remote branches…", icon = "globe" }
      local id = answer(rex.ui.pick{
        title = title,
        placeholder = "Filter branches or enter a full Git ref", items = items, allow_other = true,
      })
      if id == nil then return nil end
      if type(id) == "table" then return by_ref[id.text] or { ref = id.text } end
      if id ~= "fetch" then return by_ref[id] end
      refs = fetch_refs(project) or refs
    end
  end

  local function pick_intent(ref)
    return answer(rex.ui.pick{ title = "What do you want to open?", items = {
      { id = "existing", title = "Use existing branch", subtitle = ref.reason ~= "" and ref.reason or ref.checkout or ref.ref, icon = "branch" },
      { id = "new", title = "Create new branch", subtitle = "Start from " .. ref.ref, icon = "plus" },
    } })
  end

  local function pick_program()
    local programs = checked(request("programs"))
    local items = {}
    for _, program in ipairs(programs) do
      if program.installed then
        items[#items + 1] = { id = program.key, title = program.name, icon = program.key == "shell" and "terminal" or "code" }
      end
    end
    local program = answer(rex.ui.pick{ title = "Open with", items = items })
    if program == nil then return nil end
    local launch = { key = program }
    if program ~= "shell" then
      launch.prompt = answer(rex.ui.input{ title = "Initial prompt (optional)", confirm = "Continue" })
      if launch.prompt == nil then return nil end
    end
    return launch
  end

  local function matching_session(ctx, host_id, plan)
    local listed, err = rex.call("session.list", {})
    if not listed then return nil, err end
    local scoped = false
    local paths, candidates = {}, {}
    for _, session in ipairs(listed.sessions or {}) do
      local view, view_err = rex.session.view{ session_id = session.session_id }
      if not view and not scoped then
        -- Scripts run from the CLI may start without a session attachment.
        local attached, attach_err = rex.call("session.attach_all", { event_scope = "session" })
        if not attached then return nil, attach_err end
        scoped = true
        view, view_err = rex.session.view{ session_id = session.session_id }
      end
      if not view then return nil, view_err end
      for _, block_id in ipairs(local_terminals(view, host_id)) do
        local path = terminal_directory(session.session_id, block_id)
        if path then
          if not candidates[path] then
            paths[#paths + 1] = path
            candidates[path] = {}
          end
          candidates[path][session.session_id] = session.label
        end
      end
    end
    if #paths == 0 then return nil end
    local identities, identity_err = request("identities", { paths = paths })
    if not identities then return nil, identity_err end
    local matches = {}
    for path, identity in pairs(identities) do
      if identity.top == plan.path and identity.id == plan.project.id then
        for id, label in pairs(candidates[path]) do matches[id] = label end
      end
    end
    if ctx.session_id and matches[ctx.session_id] then return ctx.session_id end
    local id = next(matches)
    if id and next(matches, id) then
      return nil, "More than one Rex session is open for this checkout. Focus the intended session and use New Tab in Current Checkout."
    end
    return id
  end

  local function open_checkout(ctx, host_id, plan, argv, program, session_id)
    local err
    if not session_id then session_id, err = matching_session(ctx, host_id, plan) end
    if err then return nil, err end
    local options = { cwd = plan.path }
    if #argv > 0 then options.shell, options.command = "none", argv end
    local window = {
      window_label = program == "shell" and "Shell" or program,
      layout = rex.layout.block{ flavor = shell, options = options },
    }
    local opened, reused = nil, session_id ~= nil
    if reused then
      window.session_id = session_id
      opened, err = rex.session.new_window(window)
    else
      local created
      created, err = rex.call("session.create", {
        label = session_label(plan.project, plan.name), initial_windows = { window },
      })
      if created then session_id, opened = created.session_id, created.initial_windows[1] end
    end
    if not opened then return nil, err end
    return {
      session_id = session_id, window_id = opened.window_id, block_id = opened.block_ids[1],
      reused_session = reused, path = plan.path, branch = plan.name, program = program,
    }
  end

  local function finish(ctx, host_id, plan, launch, spec, session_id)
    if opening[plan.path] and opening[plan.path] > os.time() then
      error("This checkout is already being opened: " .. plan.path, 0)
    end
    opening[plan.path] = os.time() + 35
    local result, err
    if session_id then
      local identities, identity_err = request("identities", { paths = { plan.path } })
      local id = identities and identities[plan.path]
      if not id or id.top ~= plan.path or id.id ~= plan.project.id then
        opening[plan.path] = nil
        error(identity_err or "The checkout changed or is unavailable at " .. plan.path, 0)
      end
    else
      result, err = request("create", { request = plan, launch = launch })
      if result and result.worktree_created then notify_worktree_created(result.request) end
      if result and (result.kind ~= "created" or result.error) then err = result.error end
      if not result or result.kind ~= "created" or err then
        opening[plan.path] = nil
        error((err or "Git creation could not be verified.") .. " Destination: " .. plan.path, 0)
      end
    end
    local opened, open_err = open_checkout(ctx, host_id, plan, spec.argv, spec.program, session_id)
    opening[plan.path] = nil
    if not opened then error("Checkout available at " .. plan.path .. ". " .. (open_err or "Rex could not open it."), 0) end
    if ctx.client_id and (ctx.origin == "palette" or ctx.origin == "key") then
      rex.client.queue("session.select", { session_id = opened.session_id, window_id = opened.window_id })
    end
    return opened
  end

  local function interactive(ctx, host_id, intent)
    local project, current_ref = pick_project(ctx, host_id)
    if project == nil then return nil end
    local ref = pick_ref(project, current_ref, intent)
    if ref == nil then return nil end
    intent = intent or pick_intent(ref)
    if intent == nil then return nil end
    local name
    if intent == "new" then
      name = answer(rex.ui.input{ title = "New branch name", placeholder = "feature/…", confirm = "Continue" })
      if name == nil then return nil end
    end
    local plan = checked(request("plan", { project = project, action = intent, ref = ref.ref, name = name, checkout = ref.checkout }))
    local launch = pick_program()
    if launch == nil then return nil end
    local confirmed = answer(rex.ui.pick{ title = "Confirm worktree launch", items = { {
      id = "open", title = (plan.reuse and "Open " or "Create and open ") .. plan.name,
      subtitle = plan.path, detail = launch.key, icon = "terminal",
    } } })
    if confirmed then
      local spec = checked(request("launch", { launch = launch }))
      return finish(ctx, host_id, plan, launch, spec)
    end
  end

  local function automate(ctx, host_id, intent, args)
    local launch = { key = args.execute, prompt = args.prompt }
    if args.prepared then
      if args.dry_run or args.fetch or args.prepared.action ~= intent or type(args.prepared.path) ~= "string" then
        error("Invalid prepared worktree.", 0)
      end
      local spec = checked(request("launch", { launch = launch }))
      return finish(ctx, host_id, args.prepared, launch, spec)
    end
    if not args.branch or args.branch == "" then error("Supply branch=<branch name or ref>.", 0) end
    local path = args.checkout or current_directory(ctx, host_id)
    if not path then error("Supply checkout=<absolute path to a Git checkout>.", 0) end
    local spec = checked(request("launch", { launch = launch }))
    if args.fetch and not args.dry_run then
      local project = checked(request("project", { path = path }))
      checked(request("fetch", { project = project, remote = args.fetch }))
    end
    local ref = args.branch
    if intent == "new" then ref = args.base end
    local plan = checked(request("plan", { path = path, action = intent, ref = ref, name = args.branch, remote = args.fetch }))
    if args.dry_run then
      return {
        dry_run = true, path = plan.path, branch = plan.name, ref = plan.ref, commit = plan.commit,
        worktree_action = plan.reuse and "reuse" or "create", program = spec.program, fetch = args.fetch,
        session_action = "fresh_tab_in_matching_or_new_session",
      }
    end
    return finish(ctx, host_id, plan, launch, spec)
  end

  local function register(name, title, description, args, run)
    rex.action{
      name = "worktrees_" .. name, title = launcher_title .. ": " .. title, category = launcher_title,
      description = description, keywords = "git worktree project branch", args = args,
      run = function(ctx, parameters)
        local server = checked(rex.call("server.status", {}))
        return run(ctx, server.host_id, parameters, server)
      end,
    }
  end

  local function branch_args(base)
    return {
      checkout = "string?", branch = "string?", execute = "string?", prompt = "string?",
      fetch = "string?", dry_run = "boolean?", base = base and "string?" or nil, prepared = "object?",
    }
  end

  register("create", "Create Branch…", "Create a worktree from a local or fetched branch.", branch_args(true), function(ctx, host_id, args)
    if next(args) then return automate(ctx, host_id, "new", args) end
    return interactive(ctx, host_id, "new")
  end)
  register("launch", "Launch…", "Choose a project, branch, and terminal or agent.", nil, function(ctx, host_id)
    return interactive(ctx, host_id)
  end)
  local panel_description = config.panel == "graphical"
    and "Open the graphical form on the Rex server's local desktop." or "Open the floating worktree form."
  register("launch_panel", "Launch Panel…", panel_description, nil, function(ctx, host_id, _, server)
    if config.panel == "graphical" and not can_open_desktop_panel(ctx) then
      error("Launch Panel is available on the Rex server's local desktop. Use Worktree Launcher: Launch… on this device.", 0)
    end
    if not ctx.session_id then error("Open a Rex session first.", 0) end
    local function panel_args(cwd, palette)
      return checked(rex.json.encode{
        project_root = config.project_root, worktree_root = config.worktree_root, path = config.path,
        current = cwd, rex = config.rex, instance_id = server.instance_id,
        session_id = ctx.session_id, client_id = ctx.client_id, palette = palette,
      })
    end
    if config.panel == "graphical" then
      local args = panel_args(current_directory(ctx, host_id), terminal_palette(ctx))
      if config.panel_app then
        -- Launch Services activates the bundle. A detached executable can ask
        -- for activation, but macOS can leave the existing app in front.
        local result = checked(rex.exec({
          "/usr/bin/open", "-n", "-a", config.panel_app, "--args", "rex-panel", "--request", args,
        }, { timeout = 10 }))
        if not result.ok then
          error(result.stderr ~= "" and result.stderr or "The Worktree Launcher window could not open.", 0)
        end
        return { opened = true }
      end
      local command = { config.panel_helper or helper, "rex-panel", "--request", args }
      local process = checked(rex.exec.start(command, { detach = true }))
      local result = process:wait(0.3)
      if result and not result.ok then
        error(result.stderr ~= "" and result.stderr or "The Worktree Launcher window could not open.", 0)
      end
      return { pid = process.pid }
    end
    local view = checked(rex.session.view{ session_id = ctx.session_id })
    local window_id
    for _, window in ipairs(view.windows or {}) do
      for _, layer in ipairs(window.layers or {}) do
        for _, block in ipairs(layer.blocks or {}) do
          if block.block_id == ctx.block_id then window_id = window.window_id end
          if layer.kind == "floating" and window.window_id == view.active_window_id
            and block.host_id == host_id and block.creator_name == terminal and block.label == launcher_title then
            return checked(rex.session.focus_block{ session_id = ctx.session_id, block_id = block.block_id })
          end
        end
      end
    end
    local cwd = current_directory(ctx, host_id)
    return checked(rex.session.new_layer{
      session_id = ctx.session_id, window_id = window_id, bounds = { 0.07, 0.07, 0.86, 0.86 }, focus = true,
      layout = rex.layout.block{
        flavor = shell, label = launcher_title,
        options = { cwd = cwd, shell = "none", command = { helper, "rex-panel", "--request", panel_args(cwd) } },
      },
    })
  end)
  register("new_tab", "New Tab in Current Checkout…", "Open a fresh terminal or agent in the focused checkout.",
    { execute = "string?", prompt = "string?" }, function(ctx, host_id, args)
      local cwd = current_directory(ctx, host_id)
      if not cwd then error("Focus a running terminal on this Rex server and wait for its shell or agent to start.", 0) end
      local selected = checked(request("selection", { path = cwd, explicit = true }))
      local launch
      if next(args) then launch = { key = args.execute, prompt = args.prompt } else launch = pick_program() end
      if launch == nil then return nil end
      local spec = checked(request("launch", { launch = launch }))
      local plan = {
        path = selected.checkout, project = selected.project,
        name = selected.ref ~= "" and selected.ref:sub(12) or "detached HEAD",
      }
      return finish(ctx, host_id, plan, launch, spec, ctx.session_id)
    end)
  register("open", "Open Branch…", "Open a branch in its existing or a new worktree.", branch_args(false), function(ctx, host_id, args)
    if next(args) then return automate(ctx, host_id, "existing", args) end
    return interactive(ctx, host_id, "existing")
  end)

  if config.shortcut then rex.bind(config.shortcut, "worktrees_launch") end
end
