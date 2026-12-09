local terminal = "com.superlogical.terminal"
local shell = terminal .. ".shell"
local picker_limit = 2000
-- A colon cannot occur in a Git ref or remote name.
local back = ":back"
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
        if block.host_id == host_id and block.creator_name == terminal then blocks[#blocks + 1] = block.block_id end
      end
    end
  end
  return blocks
end

local function terminal_directory(session_id, block_id)
  local process = rex.call(terminal .. ".process", {
    session_id = session_id,
    block_id = block_id,
    args = {},
  })
  if process and not process.last_exit and process.foreground then return process.foreground.cwd end
end

local function terminal_palette(ctx)
  if not ctx.block_id then return nil end
  local result = rex.call(terminal .. ".format", {
    session_id = ctx.session_id,
    block_id = ctx.block_id,
    args = { format = "vt", extra_palette = true, max_bytes = 2048 },
  })
  if not result or not result.content then return nil end
  -- Rex writes ANSI codes before they hit the screen. Pass only color values.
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
  if
    not info
    or not principal
    or client.connection_state == "lost"
    or principal.kind ~= "peer"
    or principal.transport ~= "unix"
    or (info.kind ~= "app" and info.kind ~= "cli")
  then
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
    "/usr/bin/osascript",
    "-e",
    "on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run",
    "--",
    body,
    title,
  }, opts)
  if
    not process and (os.getenv("DBUS_SESSION_BUS_ADDRESS") or os.getenv("DISPLAY") or os.getenv("WAYLAND_DISPLAY"))
  then
    rex.exec.start({ "notify-send", "--app-name", launcher_title, "--", title, body }, opts)
  end
end

return function(config)
  config = config or {}
  for _, field in ipairs({ "helper", "panel", "panel_app", "project_root", "worktree_root" }) do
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

  local function request_command(operation, args, timeout)
    args = args or {}
    args.operation = operation
    args.config = { project_root = config.project_root, worktree_root = config.worktree_root }
    local env
    if config.path then
      local path = os.getenv("PATH")
      env = { PATH = path and config.path .. ":" .. path or config.path }
    end
    return { helper, "rex-api", "--request", "-" }, {
      stdin = checked(rex.json.encode(args)),
      env = env,
      timeout = timeout or 23,
    }
  end

  local function response(result, err, subject)
    local description = subject or "Worktree Launcher helper"
    if not result then
      return nil, "Cannot run the " .. description .. ": " .. (err or (subject and config.rex or helper))
    end
    if result.timed_out then return nil, "The " .. description .. " timed out." end
    local value = rex.json.decode(result.stdout)
    if result.ok and value ~= nil then return value end
    if value and value.error then return nil, value.error.message end
    if result.stderr ~= "" then return nil, result.stderr end
    local message = "The " .. description .. " returned an invalid response."
    return nil, subject and message or (message .. " Build the helper from this checkout.")
  end

  local function request(operation, args, timeout) return response(rex.exec(request_command(operation, args, timeout))) end

  local function current_directory(ctx, host_id)
    if not ctx.session_id then return nil end
    local view = rex.session.view({ session_id = ctx.session_id })
    if not view then return nil end
    local focused = ctx.block_id
    if not focused then
      for _, window in ipairs(view.windows or {}) do
        if window.window_id == view.active_window_id then
          focused = window.focused_block_id
          break
        end
      end
    end
    for _, block_id in ipairs(local_terminals(view, host_id)) do
      if block_id == focused then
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

  local function current_selection(ctx, host_id, query)
    local cwd = current_directory(ctx, host_id)
    if not cwd then return nil end
    return query("selection", { path = cwd })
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

  local function pick(options, can_back)
    if can_back then table.insert(options.items, 1, { id = back, title = "← Back" }) end
    return answer(next_project_picker(options))
  end

  -- Each screen closes over the choices made before it. Revisiting a screen
  -- doesn't replay a downstream fetch or commit a stale launch plan.
  local function run_steps(first)
    local steps = { first }
    while #steps > 0 do
      local result, replace = steps[#steps](#steps > 1)
      if result == back then
        steps[#steps] = nil
      elseif type(result) == "function" then
        if replace then
          steps[#steps] = result
        else
          steps[#steps + 1] = result
        end
      else
        return result
      end
    end
  end

  local function input_step(options, submit)
    return function()
      local value = answer(rex.ui.input(options))
      -- Native text prompts have no list rows; Escape returns to the previous screen.
      if value == nil then return back end
      options.value = value
      return submit(value)
    end
  end

  local function enter_checkout_step(query, select_project)
    return input_step({
      title = "Checkout path",
      placeholder = "/path/to/checkout (Esc to go back)",
      confirm = "Use checkout",
    }, function(path)
      local selected = checked(query("selection", { path = path, explicit = true }))
      return select_project(selected.project, selected.ref)
    end)
  end

  local function fetch_step(query, project, remotes, fetched, cancel_back)
    return function(can_back)
      local items = {}
      for _, remote in ipairs(remotes) do
        if #items >= picker_limit - 1 then break end
        items[#items + 1] = { id = remote.name, title = remote.label, icon = "globe" }
      end
      local remote = pick({ title = "Fetch Git remote", items = items }, can_back)
      if remote == nil then return cancel_back and back or nil end
      if remote == back then return back end
      return fetched(checked(query("fetch", { project = project, remote = remote })))
    end
  end

  local function discover_projects(backend, refresh)
    local projects, err
    if not backend.local_context then
      projects, err = backend.query("discover", { refresh = refresh })
    else
      local argv, opts = request_command("discover", { refresh = refresh })
      local payload = opts.stdin
      opts.stdin = true
      local scan
      scan, err = rex.exec.start(argv, opts)
      if scan then
        local written
        written, err = scan:write(payload)
        scan:close_stdin()
        if written then
          -- A cached scan often ends before the app needs the loading picker.
          local result, wait_err = scan:wait(0.1)
          -- Show feedback once. Do not open a timed picker again. That toggles the iOS keyboard each time.
          if not result and wait_err == "timeout" then
            local id, reason, detail = next_project_picker({
              title = launcher_title,
              placeholder = "Press Esc to cancel",
              items = {
                {
                  id = "loading",
                  title = "Loading projects…",
                  subtitle = "Project list opens automatically",
                  icon = "clock",
                },
              },
              timeout = 1,
            })
            if id == nil and reason ~= "timeout" then
              if scan:running() then scan:kill() end
              answer(nil, reason, detail)
              return nil, nil, true
            end
            result, wait_err = scan:wait()
          end
          projects, err = response(result, wait_err)
        elseif scan:running() then
          scan:kill()
        end
      end
    end
    return projects, err
  end

  local function project_list_step(query, current, projects, err, select_project)
    return function(can_back)
      local items, by_id = {}, {}
      if current then
        local project = current.project
        items[1] = {
          id = project.id,
          title = project.label,
          subtitle = project.path,
          detail = "Current checkout",
          icon = "folder",
        }
        by_id[project.id] = project
      end
      for _, project in ipairs(projects or {}) do
        if #items >= picker_limit - 2 then break end
        if not by_id[project.id] then
          items[#items + 1] = { id = project.id, title = project.label, subtitle = project.path, icon = "folder" }
          by_id[project.id] = project
        end
      end
      items[#items + 1] = {
        id = "path",
        title = "Enter checkout path…",
        icon = "folder",
        subtitle = not projects and err or nil,
      }
      local id = pick({
        title = launcher_title .. ": Choose project",
        placeholder = "Filter projects",
        items = items,
      }, can_back)
      if id == nil or id == back then return id end
      if id == "path" then return enter_checkout_step(query, select_project) end
      return select_project(by_id[id], current and current.project.id == id and current.ref or nil)
    end
  end

  local function checkout_step(ctx, backend, select_project)
    local query = backend.query
    return function(can_back)
      local current = backend.focused and current_selection(ctx, backend.host_id, query) or nil
      local sources = {}
      local remotes
      if current then
        sources[#sources + 1] =
          { id = "current", title = "Use current checkout", subtitle = current.checkout, icon = "folder" }
        remotes = checked(query("remotes", { project = current.project }))
        if #remotes > 0 then
          sources[#sources + 1] =
            { id = "fetch_current", title = "Fetch remote branches…", subtitle = current.checkout, icon = "globe" }
        end
      end
      if backend.browse then
        sources[#sources + 1] = { id = "browse", title = "Load projects…", icon = "folder" }
        sources[#sources + 1] = { id = "refresh", title = "Refresh projects…", icon = "folder" }
      end
      sources[#sources + 1] = { id = "path", title = "Enter checkout path…", icon = "folder" }
      local source = pick({ title = launcher_title .. ": Choose checkout", items = sources }, can_back)
      if source == nil or source == back then return source end
      if source == "current" and current then return select_project(current.project, current.ref) end
      if source == "fetch_current" and current then
        return fetch_step(
          query,
          current.project,
          remotes,
          function(refs) return select_project(current.project, current.ref, refs) end
        )
      end
      if source == "path" then return enter_checkout_step(query, select_project) end
      local projects, err, cancelled = discover_projects(backend, source == "refresh")
      if cancelled then return nil end
      return project_list_step(query, current, projects, err, select_project)
    end
  end

  local function ref_step(query, project, default_ref, intent, refs, select_ref)
    local title = ({ new = "Choose starting branch", existing = "Choose branch to open" })[intent]
      or "Choose branch or starting point"
    return function(can_back)
      refs = refs or checked(query("choices", { project = project }))
      local remotes = checked(query("remotes", { project = project }))
      local can_fetch = #remotes > 0
      if #refs == 0 and not can_fetch then
        error("No branches with commits are available. Create an initial commit before creating a worktree.", 0)
      end
      local items, by_ref = {}, {}
      for _, ref in ipairs(refs) do
        by_ref[ref.ref] = ref
        if #items < picker_limit - 1 - (can_fetch and 1 or 0) then
          local item = {
            id = ref.ref,
            title = ref.label,
            subtitle = ref.checkout or ref.ref,
            detail = ref.ref == default_ref and "Current branch" or nil,
            icon = "branch",
          }
          if ref.ref == default_ref then
            table.insert(items, 1, item)
          else
            items[#items + 1] = item
          end
        end
      end
      if can_fetch then
        table.insert(
          items,
          math.min(2, #items + 1),
          { id = "fetch", title = "Fetch remote branches…", icon = "globe" }
        )
      end
      local id = pick({
        title = title,
        placeholder = "Filter branches or enter a full Git ref",
        items = items,
        allow_other = true,
      }, can_back)
      if id == nil or id == back then return id end
      if id == "fetch" then
        return fetch_step(query, project, remotes, function(fetched)
          refs = fetched
          return back -- Return to the same branch picker with the newly fetched refs.
        end, true)
      end
      if type(id) == "table" then return select_ref(by_ref[id.text] or { ref = id.text }) end
      return select_ref(by_ref[id])
    end
  end

  local function intent_step(ref, select_intent)
    return function(can_back)
      local intent = pick({
        title = "What do you want to open?",
        items = {
          {
            id = "existing",
            title = "Use existing branch",
            subtitle = ref.reason ~= "" and ref.reason or ref.checkout or ref.ref,
            icon = "branch",
          },
          { id = "new", title = "Create new branch", subtitle = "Start from " .. ref.ref, icon = "plus" },
        },
      }, can_back)
      if intent == nil or intent == back then return intent end
      return select_intent(intent)
    end
  end

  local function program_step(query, select_launch)
    return function(can_back)
      local programs = checked(query("programs"))
      local items = {}
      for _, program in ipairs(programs) do
        if program.installed then
          items[#items + 1] =
            { id = program.key, title = program.name, icon = program.key == "shell" and "terminal" or "code" }
        end
      end
      local program = pick({ title = "Open with", items = items }, can_back)
      if program == nil or program == back then return program end
      if program == "shell" then return select_launch({ key = program }) end
      return input_step({
        title = "Initial prompt (optional)",
        placeholder = "Esc to go back",
        confirm = "Continue",
      }, function(prompt) return select_launch({ key = program, prompt = prompt }) end)
    end
  end

  local function matching_session(ctx, host_id, plan)
    local listed, err = rex.call("session.list", {})
    if not listed then return nil, err end
    local scoped = false
    local paths, candidates = {}, {}
    for _, session in ipairs(listed.sessions or {}) do
      local view, view_err = rex.session.view({ session_id = session.session_id })
      if not view and not scoped then
        -- Scripts run from the CLI may start without a session attachment.
        local attached, attach_err = rex.call("session.attach_all", { event_scope = "session" })
        if not attached then return nil, attach_err end
        scoped = true
        view, view_err = rex.session.view({ session_id = session.session_id })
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
        for id, label in pairs(candidates[path]) do
          matches[id] = label
        end
      end
    end
    if ctx.session_id and matches[ctx.session_id] then return ctx.session_id end
    local id = next(matches)
    if id and next(matches, id) then
      return nil,
        "More than one Rex session is open for this checkout. Focus the intended session and use New Tab in Current Checkout."
    end
    return id
  end

  local function open_checkout(ctx, host_id, plan, argv, program, session_id)
    local err
    if not session_id then
      session_id, err = matching_session(ctx, host_id, plan)
    end
    if err then return nil, err end
    local options = { cwd = plan.path }
    if #argv > 0 then
      options.shell, options.command = "none", argv
    end
    local window = {
      window_label = program == "shell" and "Shell" or program,
      layout = rex.layout.block({ flavor = shell, options = options }),
    }
    local opened, reused = nil, session_id ~= nil
    if reused then
      window.session_id = session_id
      opened, err = rex.session.new_window(window)
    else
      local created
      created, err = rex.call("session.create", {
        label = session_label(plan.project, plan.name),
        initial_windows = { window },
      })
      if created then
        session_id, opened = created.session_id, created.initial_windows[1]
      end
    end
    if not opened then return nil, err end
    return {
      session_id = session_id,
      window_id = opened.window_id,
      block_id = opened.block_ids[1],
      reused_session = reused,
      path = plan.path,
      branch = plan.name,
      program = program,
    }
  end

  local function finish(ctx, host_id, plan, launch, spec, session_id, current_checkout_only)
    if opening[plan.path] and opening[plan.path] > os.time() then
      error("This checkout is already being opened: " .. plan.path, 0)
    end
    opening[plan.path] = os.time() + 35
    local result, err
    if current_checkout_only then
      local identities, identity_err = request("identities", { paths = { plan.path } })
      local id = identities and identities[plan.path]
      if not id or id.top ~= plan.path or id.id ~= plan.project.id then
        opening[plan.path] = nil
        error(identity_err or ("The checkout changed or is unavailable at " .. plan.path), 0)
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
    if not opened then
      error("Checkout available at " .. plan.path .. ". " .. (open_err or "Rex could not open it."), 0)
    end
    return opened
  end

  local function select_opened(ctx, opened)
    if opened.window_id and ctx.client_id and (ctx.origin == "palette" or ctx.origin == "key") then
      rex.client.queue("session.select", { session_id = opened.session_id, window_id = opened.window_id })
    end
    return opened
  end

  local function finish_request(ctx, host_id, input)
    local spec = checked(request("launch", { launch = input.launch }))
    if
      input.session_id
      and input.session_id ~= ctx.session_id
      and not rex.session.view({ session_id = input.session_id })
    then
      checked(rex.call("session.attach", { session_id = input.session_id }))
    end
    return finish(
      { session_id = input.preferred_session or ctx.session_id },
      host_id,
      input.plan,
      input.launch,
      spec,
      input.session_id,
      input.current_checkout_only
    )
  end

  local function backend_command(parameters)
    if not config.rex or not config.endpoint or config.endpoint:sub(1, 8) ~= "unix:///" then
      return nil, "Update the local Worktree Launcher installation."
    end
    local checking = parameters.operation == "capabilities"
    return {
      config.rex,
      "--autostart=false",
      "--server",
      config.endpoint,
      "--timeout",
      checking and "4s" or "25s",
      "do",
      "worktrees_backend",
      "--args",
      "-",
      "--json",
    }, { stdin = checked(rex.json.encode(parameters)), timeout = checking and 5 or 27 }
  end

  -- Detached Rex CLI calls use the target's own endpoint and existing finish
  -- action. Keep their receipts on that server. Then a relay can retry a reply
  -- without making a second worktree or tab.
  local launch_jobs = {}
  local function launch_job(operation, input, parameters)
    local now = os.time()
    for id, job in pairs(launch_jobs) do
      if job.expires < now then launch_jobs[id] = nil end
    end
    if operation == "start_launch" then
      if type(input.plan) ~= "table" or type(input.plan.path) ~= "string" then error("Invalid launch plan.", 0) end
      for id, job in pairs(launch_jobs) do
        if job.path == input.plan.path and job.process and job.process:running() then
          error(
            "A launch is already running for this checkout (operation " .. id .. "). Check its status before retrying.",
            0
          )
        end
      end
      local argv, opts = backend_command({
        operation = "finish",
        input = input,
        host_id = parameters.host_id,
        instance_id = parameters.instance_id,
      })
      if not argv then error(opts, 0) end
      opts.detach = true
      local process = checked(rex.exec.start(argv, opts))
      local id = tostring(process.pid) .. ":" .. tostring(now)
      launch_jobs[id] = { process = process, path = input.plan.path, expires = now + 300 }
      return { operation_id = id }
    end
    local job = launch_jobs[input.operation_id]
    if not job then
      error("Launch operation is unknown or expired. Check the checkout and Rex session before retrying.", 0)
    end
    if job.process then
      local result, err = job.process:wait(0.1)
      if not result and err == "timeout" then return { pending = true } end
      local opened, failure = response(result, err, "local Rex command")
      job.receipt = { opened = opened, error = failure }
      job.process = nil
    end
    return job.receipt
  end

  -- This action runs on the chosen server. It does not run on the desktop that
  -- draws the picker. Never accept install paths, a binary, or env vars from
  -- the caller.
  local function backend_request(ctx, parameters)
    if ctx.server then error("The launcher backend must run on its own Rex server.", 0) end
    local server = checked(rex.call("server.status", {}))
    local operation, input = parameters.operation, parameters.input or {}
    -- The client relay waits 10 seconds. Bound non-creation operations before
    -- it expires, but let creation finish its Git reconciliation if the caller times out.
    local relayed = ctx.origin == "api"
    local timeout = relayed and 9 or nil
    if operation == "capabilities" then
      local capabilities = checked(request("capabilities", nil, 3))
      if capabilities.protocol ~= 1 then error("Incompatible launcher helper.", 0) end
      capabilities.host_id = server.host_id
      capabilities.instance_id = server.instance_id
      capabilities.browse = config.project_root ~= nil
      capabilities.async_launch = config.rex ~= nil
        and config.endpoint ~= nil
        and config.endpoint:sub(1, 8) == "unix:///"
      return capabilities
    end
    if parameters.host_id ~= server.host_id or parameters.instance_id ~= server.instance_id then
      error("The selected Rex host changed. Reopen Worktree Launcher.", 0)
    end
    if operation == "finish" then return finish_request(ctx, server.host_id, input) end
    if operation == "start_launch" or operation == "launch_status" then
      return launch_job(operation, input, parameters)
    end
    local allowed =
      { selection = true, discover = true, choices = true, remotes = true, fetch = true, plan = true, programs = true }
    if not allowed[operation] then error("Unsupported launcher backend operation: " .. tostring(operation), 0) end
    return checked(request(relayed and operation == "fetch" and "relay_fetch" or operation, input, timeout))
  end

  rex.action({
    name = "worktrees_backend",
    title = "Worktree Launcher Backend (automation)",
    category = "Automation",
    args = { operation = "string", input = "object?", host_id = "string?", instance_id = "string?" },
    run = backend_request,
  })

  local function call_remote(label, method, arguments)
    local ok, remote = pcall(rex.server, label)
    if not ok then return nil, remote end
    return remote.call(method, arguments)
  end

  local function call_backend(label, parameters)
    if label then
      local result, err = call_remote(label, "client.action", { action = "worktrees_backend", args = parameters })
      return result and result.result, err
    end
    -- If the focused session is remote, default Rex API calls go there.
    -- Do not use that host. Use the verified local endpoint from the installer.
    local argv, opts = backend_command(parameters)
    if not argv then return nil, opts end
    local result, err = rex.exec(argv, opts)
    return response(result, err, "local Rex command")
  end

  local function wait_for_launch(call, input)
    local started, err = call("start_launch", input)
    if not started then return nil, err end
    local id = started.operation_id
    if type(id) ~= "string" then return nil, "The host returned an invalid launch receipt." end
    local deadline = os.time() + 20
    repeat
      local receipt
      receipt, err = call("launch_status", { operation_id = id })
      if receipt and not receipt.pending then return receipt.opened, receipt.error end
      if os.time() >= deadline then break end
      rex.exec({ "/bin/sleep", "0.25" }, { timeout = 1 })
    until false
    return nil,
      "Launch operation " .. id .. " could not be verified yet. " .. (err or "Check its status before retrying.")
  end

  local function host_capabilities(ctx, label)
    if not label and not ctx.server then return request("capabilities", nil, 3) end
    return call_backend(label, { operation = "capabilities" })
  end

  local function describe_host(ctx, item, label, deadline)
    local function expired()
      if os.time() < deadline then return false end
      item.detail, item.subtitle = "Not checked", "Select to check this host"
      return true
    end
    if expired() then return nil end
    -- A registered action matters more than a standalone executable. The Rex
    -- installer bundles its helper, so do not ask a remote shell to probe PATH.
    if label then
      local keymap = call_remote(label, "client.keymap", {})
      if not keymap then
        item.detail, item.subtitle = "Unavailable", "Cannot reach this Rex host"
        return
      end
      local registered, older = false, false
      for _, action in ipairs(keymap.actions or {}) do
        if action.name == "worktrees_backend" then registered = true end
        if action.name == "worktrees_launch" then older = true end
      end
      if not registered then
        item.detail = older and "Update launcher" or "Launcher not configured"
        item.subtitle = "Select for installation instructions"
        return
      end
    end
    if expired() then return nil end
    local capabilities = host_capabilities(ctx, label)
    if not capabilities or capabilities.protocol ~= 1 then
      item.detail, item.subtitle = "Launcher not ready", "Select for installation instructions"
    elseif capabilities.git == false then
      item.detail, item.subtitle = "Missing Git", "Install Git on this host"
    elseif capabilities.worktrunk == false then
      item.detail, item.subtitle = "Missing Worktrunk", "Existing checkouts only"
    elseif capabilities.git == nil or capabilities.worktrunk == nil then
      item.detail, item.subtitle = "Tools unverified", "Update the launcher for dependency status"
    else
      item.detail = "Ready"
      local agents = capabilities.agents or {}
      item.subtitle = #agents > 0 and ("Agents: " .. table.concat(agents, ", ")) or "Shell only"
    end
    if capabilities then return { host_id = capabilities.host_id, instance_id = capabilities.instance_id } end
  end

  local function choose_backend(ctx, choose, intent)
    local focused = ctx.server and ("remote:" .. ctx.server) or "local"
    local selected = focused
    local items = { { id = "local", title = "This device", icon = "desktop" } }
    for _, label in ipairs(rex.servers and rex.servers() or {}) do
      local item = { id = "remote:" .. label, title = label, icon = "server" }
      if item.id == selected then
        table.insert(items, 1, item)
      else
        items[#items + 1] = item
      end
    end
    local picking = choose and #items > 1
    local probed = {}
    if picking then
      -- A single Rex relay can take ten seconds. Stop starting probes after
      -- four seconds so one slow host cannot consume the full action budget.
      local deadline = os.time() + 4
      for _, item in ipairs(items) do
        local remote_label = item.id ~= "local" and item.title or nil
        probed[item.id] = describe_host(ctx, item, remote_label, deadline)
      end
      selected = answer(rex.ui.pick({ title = launcher_title .. ": Choose device", items = items }))
      if selected == nil then return nil end
    end
    local remote_label = selected ~= "local" and selected:sub(8) or nil
    local label = remote_label and ("Remote host: " .. remote_label) or "Local device"
    local local_context = not remote_label and not ctx.server
    local capabilities
    -- Preserve the local-only fast path. In a multi-device picker, recheck
    -- the chosen host so its readiness cannot become stale during selection.
    if picking or not local_context then
      local err
      capabilities, err = host_capabilities(ctx, remote_label)
      if not capabilities or capabilities.protocol ~= 1 then
        local target = remote_label and "rex-server" or "rex"
        local version = config.version
        if type(version) ~= "string" or version == "" then version = "latest" end
        local tool = "github:jeremyhiggs/worktree-launcher@" .. version
        error(
          label
            .. ": Worktree Launcher is unavailable or incompatible.\n"
            .. 'Check the connection. To install or update, run on this host:\ncd "$HOME"\n'
            .. "mise use -g "
            .. tool
            .. "\nmise x "
            .. tool
            .. " -- worktree-launcher register "
            .. target
            .. "\nOr ask your agent to run worktree-launcher --skill on an installed device to set up this host."
            .. " The skill includes installation without mise."
            .. (err and err ~= "" and ("\nDetails: " .. err) or ""),
          0
        )
      end
      local previous = probed[selected]
      if
        previous and (previous.host_id ~= capabilities.host_id or previous.instance_id ~= capabilities.instance_id)
      then
        error(label .. ": The selected Rex host changed. Reopen Worktree Launcher.", 0)
      end
      if capabilities.git == false then error(label .. ": Git is not installed or not on the launcher's PATH.", 0) end
      if intent == "new" and capabilities.worktrunk == false then
        error(label .. ": Worktrunk (wt) is required to create a worktree.", 0)
      end
    end
    if local_context then
      local host_id = checked(rex.call("server.status", {})).host_id
      return {
        label = label,
        host_id = host_id,
        browse = config.project_root ~= nil,
        focused = true,
        local_context = true,
        worktrunk = capabilities and capabilities.worktrunk,
        query = function(operation, input)
          if operation == "finish" then return finish_request(ctx, host_id, input) end
          return request(operation, input)
        end,
      },
        picking
    end
    local function call(operation, input)
      return call_backend(
        remote_label,
        { operation = operation, input = input, host_id = capabilities.host_id, instance_id = capabilities.instance_id }
      )
    end
    return {
      label = label,
      host_id = capabilities.host_id,
      browse = capabilities.browse,
      focused = selected == focused,
      worktrunk = capabilities.worktrunk,
      query = function(operation, input)
        local result, request_err
        if operation == "finish" and remote_label and capabilities.async_launch then
          result, request_err = wait_for_launch(call, input)
        else
          result, request_err = call(operation, input)
        end
        if result == nil then
          local message = label .. ": " .. (request_err or "Launcher request failed.")
          if operation == "finish" then
            message = message .. " Check the destination before retrying: " .. input.plan.path
          end
          return nil, message
        end
        return result
      end,
    },
      picking
  end

  local function confirm_step(ctx, backend, plan, launch)
    return function(can_back)
      local confirmed = pick({
        title = "Confirm worktree launch on " .. backend.label,
        items = {
          {
            id = "open",
            title = (plan.reuse and "Open " or "Create and open ") .. plan.name,
            subtitle = plan.path,
            detail = launch.key,
            icon = "terminal",
          },
        },
      }, can_back)
      if confirmed ~= "open" then return confirmed end
      return select_opened(
        ctx,
        checked(
          backend.query(
            "finish",
            { plan = plan, launch = launch, preferred_session = backend.focused and ctx.session_id or nil }
          )
        )
      )
    end
  end

  local function launch_step(ctx, backend, project, ref, intent)
    local function select_name(name)
      local plan = checked(backend.query("plan", {
        project = project,
        action = intent,
        ref = ref.ref,
        name = name,
        checkout = ref.checkout,
      }))
      if not plan.reuse and backend.worktrunk == false then
        error(backend.label .. ": Worktrunk (wt) is required to create a worktree.", 0)
      end
      return program_step(backend.query, function(launch) return confirm_step(ctx, backend, plan, launch) end)
    end
    if intent == "new" then
      return input_step(
        { title = "New branch name", placeholder = "feature/… (Esc to go back)", confirm = "Continue" },
        select_name
      )
    end
    return select_name(nil)
  end

  local function interactive(ctx, fixed_intent)
    local function choose_device()
      local backend, picking = choose_backend(ctx, true, fixed_intent)
      if not backend then return nil end
      local function select_project(project, current_ref, refs)
        local function select_ref(ref)
          local function select_intent(intent) return launch_step(ctx, backend, project, ref, intent) end
          if fixed_intent then return select_intent(fixed_intent) end
          return intent_step(ref, select_intent)
        end
        return ref_step(backend.query, project, current_ref, fixed_intent, refs, select_ref)
      end
      -- With one device, the launcher skips the device screen, so checkout is the root.
      return checkout_step(ctx, backend, select_project), not picking
    end
    return run_steps(choose_device)
  end

  local function automate(ctx, intent, args)
    if ctx.server then
      error("Run this action directly on the selected Rex host, or use the interactive launcher.", 0)
    end
    local host_id = checked(rex.call("server.status", {})).host_id
    local launch = { key = args.execute, prompt = args.prompt }
    if args.target_session and args.target_session ~= ctx.session_id then
      error("Rex could not select the requested session. Supply its full session ID.", 0)
    end
    if args.prepared then
      if args.dry_run or args.fetch or args.prepared.action ~= intent or type(args.prepared.path) ~= "string" then
        error("Invalid prepared worktree.", 0)
      end
      local spec = checked(request("launch", { launch = launch }))
      return select_opened(ctx, finish(ctx, host_id, args.prepared, launch, spec, args.target_session))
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
    local plan =
      checked(request("plan", { path = path, action = intent, ref = ref, name = args.branch, remote = args.fetch }))
    if args.dry_run then
      return {
        dry_run = true,
        path = plan.path,
        branch = plan.name,
        ref = plan.ref,
        commit = plan.commit,
        worktree_action = plan.reuse and "reuse" or "create",
        program = spec.program,
        fetch = args.fetch,
        session_id = args.target_session,
        session_action = args.target_session and "fresh_tab_in_target_session"
          or "fresh_tab_in_matching_or_new_session",
      }
    end
    return select_opened(ctx, finish(ctx, host_id, plan, launch, spec, args.target_session))
  end

  local function register(name, title, description, args, run)
    rex.action({
      name = "worktrees_" .. name,
      title = launcher_title .. ": " .. title,
      category = launcher_title,
      description = description,
      keywords = "git worktree project branch",
      args = args,
      run = run,
    })
  end

  local function branch_args(base)
    return {
      checkout = "string?",
      branch = "string?",
      execute = "string?",
      prompt = "string?",
      fetch = "string?",
      dry_run = "boolean?",
      base = base and "string?" or nil,
      prepared = "object?",
      target_session = "string?",
    }
  end

  register(
    "create",
    "Create Branch…",
    "Create a worktree from a local or fetched branch.",
    branch_args(true),
    function(ctx, args)
      if next(args) then return automate(ctx, "new", args) end
      return interactive(ctx, "new")
    end
  )
  register(
    "launch",
    "Launch…",
    "Choose a project, branch, and terminal or agent.",
    nil,
    function(ctx) return interactive(ctx) end
  )
  register(
    "launch_panel",
    "Launch Panel…",
    "Open the graphical form on the Rex server's local desktop.",
    nil,
    function(ctx)
      if
        config.headless
        or (not config.panel and not config.panel_app)
        or ctx.server
        or not can_open_desktop_panel(ctx)
      then
        error(
          "Launch Panel is available on the Rex server's local desktop. Use Worktree Launcher: Launch… on this device.",
          0
        )
      end
      if not ctx.session_id then error("Open a Rex session first.", 0) end
      local server = checked(rex.call("server.status", {}))
      local args = checked(rex.json.encode({
        project_root = config.project_root,
        worktree_root = config.worktree_root,
        path = config.path,
        current = current_directory(ctx, server.host_id),
        rex = config.rex,
        helper = helper,
        instance_id = server.instance_id,
        session_id = ctx.session_id,
        client_id = ctx.client_id,
        palette = terminal_palette(ctx),
      }))
      if config.panel_app then
        -- Launch Services brings the bundle to the front. A detached process
        -- can ask for focus, but macOS can leave the current app in front.
        local result = checked(rex.exec({
          "/usr/bin/open",
          "-n",
          "-a",
          config.panel_app,
          "--args",
          "rex-panel",
          "--request",
          args,
        }, { timeout = 10 }))
        if not result.ok then
          error(result.stderr ~= "" and result.stderr or "The Worktree Launcher window could not open.", 0)
        end
        return { opened = true }
      end
      local process = checked(rex.exec.start({ config.panel, "rex-panel", "--request", args }, { detach = true }))
      local result = process:wait(0.3)
      if result and not result.ok then
        error(result.stderr ~= "" and result.stderr or "The Worktree Launcher window could not open.", 0)
      end
      return { pid = process.pid }
    end
  )
  register(
    "new_tab",
    "New Tab in Current Checkout…",
    "Open a fresh terminal or agent in the focused checkout.",
    { execute = "string?", prompt = "string?" },
    function(ctx, args)
      local backend = choose_backend(ctx, false)
      if not backend then return nil end
      local cwd = current_directory(ctx, backend.host_id)
      if not cwd then
        error("Focus a running terminal on this Rex server and wait for its shell or agent to start.", 0)
      end
      local selected = checked(backend.query("selection", { path = cwd, explicit = true }))
      local launch
      if next(args) then
        launch = { key = args.execute, prompt = args.prompt }
      else
        launch = run_steps(program_step(backend.query, function(value) return value end))
      end
      if launch == nil then return nil end
      local plan = {
        path = selected.checkout,
        project = selected.project,
        name = selected.ref ~= "" and selected.ref:sub(12) or "detached HEAD",
      }
      return select_opened(
        ctx,
        checked(
          backend.query(
            "finish",
            { plan = plan, launch = launch, session_id = ctx.session_id, current_checkout_only = true }
          )
        )
      )
    end
  )
  register(
    "open",
    "Open Branch…",
    "Open a branch in its existing or a new worktree.",
    branch_args(false),
    function(ctx, args)
      if next(args) then return automate(ctx, "existing", args) end
      return interactive(ctx, "existing")
    end
  )
end
