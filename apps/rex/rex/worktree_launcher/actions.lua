local terminal = "com.superlogical.terminal"
local shell = terminal .. ".shell"
local launcher_title = "Worktree Launcher"
local workspace_flavor = "com.jeremyhiggs.worktrees.launcher"
local host_mode = "worktree-launcher-hosts"
local workspace_requirement =
  "The worktree block requires Rex Server 1.1 or later with API revision 65 or later. Run registration again after upgrading."

local function checked(value, err)
  if value == nil then error(err or "Worktree Launcher request failed.", 0) end
  return value
end

local function supported_server()
  local server = checked(rex.call("server.status", {}))
  if (server.api_revision or 0) < 65 then error(workspace_requirement, 0) end
  return server
end

local function call_launcher(call, args, target)
  return call("client.action", {
    action = "worktrees_menu",
    args = args,
    origin = target and target.origin,
    session_id = target and target.session_id,
    block_id = target and target.block_id,
  })
end

local function local_terminals(view, host_id, block_id)
  local blocks = {}
  for _, window in ipairs(view.windows or {}) do
    for _, layer in ipairs(window.layers or {}) do
      for _, block in ipairs(layer.blocks or {}) do
        if
          block.host_id == host_id
          and block.creator_name == terminal
          and (not block_id or block.block_id == block_id)
        then
          blocks[#blocks + 1] = {
            block_id = block.block_id,
            label = block.label,
            window_id = window.window_id,
            window_label = window.label,
            minimized = layer.state == "minimized",
          }
          if block_id then return blocks end
        end
      end
    end
  end
  return blocks
end

local function chosen_codex_thread(session_id, block_id, foreground)
  local reported = rex.call(terminal .. ".program_resume_records", {
    session_id = session_id,
    block_id = block_id,
    args = {},
  })
  for _, record in ipairs(reported and reported.records or {}) do
    local owner = record.owner
    if
      record.chosen
      and record.program == "codex"
      and owner
      and owner.pid == foreground.pid
      and owner.name == foreground.name
    then
      local command = record.reported_command or record.command
      if command and command[2] == "resume" then return command[3] end
    end
  end
end

local function session_label(project, branch)
  local label = project.label .. " · " .. branch
  local last = 128
  while label:byte(last + 1) and label:byte(last + 1) >= 128 and label:byte(last + 1) < 192 do
    last = last - 1
  end
  return label:sub(1, last)
end

local function current_checkout_plan(selected)
  return {
    path = selected.checkout,
    project = selected.project,
    name = selected.ref ~= "" and selected.ref:sub(12) or "detached HEAD",
  }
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
  for _, field in ipairs({ "helper", "project_root", "worktree_root" }) do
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
  local block_clients = {}
  if not rex.plugin or not config.workspace_module then return end
  local env
  if config.path then
    local path = os.getenv("PATH")
    env = { PATH = path and config.path .. ":" .. path or config.path }
  end
  rex.plugin({
    name = "worktree-launcher",
    module = config.workspace_module,
    settings = { helper = helper, env = env },
  })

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

  local function request(operation, args, timeout)
    args = args or {}
    args.operation = operation
    args.config = { project_root = config.project_root, worktree_root = config.worktree_root }
    return response(rex.exec({ helper, "rex-api", "--request", "-" }, {
      stdin = checked(rex.json.encode(args)),
      env = env,
      timeout = timeout or 23,
    }))
  end

  local function local_rex_command(server, ...)
    if not config.rex then return end
    for _, listener in ipairs(server and server.listeners or {}) do
      if listener.transport == "unix" and listener.admission == "peer_credentials" then
        return { config.rex, "--autostart=false", "--server", listener.endpoint, ... }
      end
    end
    local endpoint = config.endpoint
    if endpoint and endpoint:sub(1, 8) == "unix:///" then
      return { config.rex, "--autostart=false", "--server", endpoint, ... }
    end
  end

  local function terminal_directory(session_id, block_id)
    local process = rex.call(terminal .. ".process", { session_id = session_id, block_id = block_id, args = {} })
    local foreground = process and not process.last_exit and process.foreground
    if not foreground then return nil, false end
    local cwd = foreground.cwd
    if cwd and cwd ~= "" then return cwd, true end
    if foreground.name == "codex" and foreground.pid then
      local input = { pid = foreground.pid }
      local child = process.child
      if child and child.cwd and foreground.user_id ~= nil and child.user_id == foreground.user_id then
        input.reported_thread = chosen_codex_thread(session_id, block_id, foreground)
        if input.reported_thread then input.shell_cwd = child.cwd end
      end
      local context = request("codex_cwd", input, 2)
      if context and context.cwd and context.cwd ~= "" then return context.cwd, true end
    end
    return nil, true
  end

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
    local block = focused and local_terminals(view, host_id, focused)[1]
    if block then
      local path, running = terminal_directory(ctx.session_id, focused)
      -- A newly opened tab may not have a foreground process yet.
      for _ = 1, 5 do
        if running then break end
        rex.exec({ "/bin/sleep", "0.1" }, { timeout = 1 })
        path, running = terminal_directory(ctx.session_id, focused)
      end
      return path, block.window_id, focused
    end
    return nil, view.active_window_id
  end

  local function checkout_panes(host_id)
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
      for _, pane in ipairs(local_terminals(view, host_id)) do
        local path = terminal_directory(session.session_id, pane.block_id)
        if path then
          if not candidates[path] then
            paths[#paths + 1] = path
            candidates[path] = {}
          end
          pane.session_id, pane.session_label = session.session_id, session.label
          candidates[path][#candidates[path] + 1] = pane
        end
      end
    end
    if #paths == 0 then return {} end
    local identities, identity_err = request("identities", { paths = paths })
    if not identities then return nil, identity_err end
    local checkouts = {}
    for _, path in ipairs(paths) do
      local identity = identities[path]
      if identity then
        local checkout = checkouts[identity.top] or { id = identity.id, panes = {} }
        for _, pane in ipairs(candidates[path]) do
          checkout.panes[#checkout.panes + 1] = pane
        end
        checkouts[identity.top] = checkout
      end
    end
    return checkouts
  end

  local function matching_session(preferred_session, host_id, plan)
    local checkouts, err = checkout_panes(host_id)
    if not checkouts then return nil, err end
    local checkout = checkouts[plan.path]
    if not checkout or checkout.id ~= plan.project.id then return nil end
    local matches = {}
    for _, pane in ipairs(checkout.panes) do
      matches[pane.session_id] = true
    end
    if preferred_session and matches[preferred_session] then return preferred_session end
    local id = next(matches)
    if id and next(matches, id) then
      return nil,
        "More than one Rex session is open for this checkout. Focus the intended session and use New tab in Worktree Launcher."
    end
    return id
  end

  local function open_checkout(preferred_session, host_id, plan, spec, session_id, require_new_session)
    local err
    if not session_id then
      session_id, err = matching_session(preferred_session, host_id, plan)
    end
    if err then return nil, err end
    if session_id and require_new_session then return nil, "A Rex pane already exists. Refresh the worktree list." end
    local options = { cwd = plan.path }
    if #spec.argv > 0 then
      -- Use installed tools when mise skips an untrusted config.
      local command = { "/usr/bin/env", "MISE_SHIMS_UNTRUSTED_CONFIG=skip", "MISE_AUTO_INSTALL=0" }
      for _, arg in ipairs(spec.argv) do
        command[#command + 1] = arg
      end
      options.shell, options.login, options.command = "none", false, command
    end
    local window = {
      window_label = spec.program == "shell" and "Shell" or spec.program,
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
      program = spec.program,
    }
  end

  local function finish_request(ctx, host_id, input, spec)
    spec = spec or checked(request("launch", { launch = input.launch }))
    local plan, session_id = input.plan, input.session_id
    if session_id and session_id ~= ctx.session_id and not rex.session.view({ session_id = session_id }) then
      checked(rex.call("session.attach", { session_id = session_id }))
    end
    if opening[plan.path] and opening[plan.path] > os.time() then
      return nil, "This checkout is already being opened: " .. plan.path
    end
    opening[plan.path] = os.time() + 35
    if input.current_checkout_only then
      local identities, identity_err = request("identities", { paths = { plan.path } })
      local id = identities and identities[plan.path]
      if not id or id.top ~= plan.path or id.id ~= plan.project.id then
        opening[plan.path] = nil
        return nil, identity_err or ("The checkout changed or is unavailable at " .. plan.path)
      end
    else
      local result, err = request("create", { request = plan, launch = input.launch })
      if result and result.worktree_created then notify_worktree_created(result.request) end
      if result and (result.kind ~= "created" or result.error) then err = result.error end
      if not result or result.kind ~= "created" or err then
        opening[plan.path] = nil
        return nil,
          (err or "Git creation could not be verified.") .. " Destination: " .. plan.path,
          result and result.kind ~= "absent"
      end
    end
    local preferred = input.preferred_session or ctx.session_id
    local opened, open_err = open_checkout(preferred, host_id, plan, spec, session_id, input.require_new_session)
    opening[plan.path] = nil
    if not opened then
      return nil, "Checkout available at " .. plan.path .. ". " .. (open_err or "Rex could not open it."), true
    end
    return opened
  end

  local function select_opened(ctx, opened)
    if opened.window_id and ctx.client_id and (ctx.origin == "palette" or ctx.origin == "key") then
      rex.client.queue("session.select", { session_id = opened.session_id, window_id = opened.window_id })
    end
    return opened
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
      local command = local_rex_command(parameters, "--timeout", "25s", "do", "worktrees_menu", "--args", "-", "--json")
      if not command then error("Worktree Launcher needs the Rex CLI and a local Rex Unix socket to launch.", 0) end
      local stdin = checked(rex.json.encode({
        operation = "finish",
        input = input,
        host_id = parameters.host_id,
        instance_id = parameters.instance_id,
      }))
      local process = checked(rex.exec.start(command, { stdin = stdin, timeout = 27, detach = true }))
      local id = tostring(process.pid) .. ":" .. tostring(now)
      launch_jobs[id] = {
        process = process,
        path = input.plan.path,
        launcher_id = input.launcher_id,
        expires = now + 300,
      }
      return { operation_id = id }
    end
    local job = launch_jobs[input.operation_id]
    if not job or job.launcher_id ~= input.launcher_id then
      error("Launch operation is unknown or expired. Check the checkout and Rex session before retrying.", 0)
    end
    if job.process then
      if job.process:running() then return { pending = true } end
      local result, err = job.process:wait()
      local opened, failure = response(result, err, "local Rex command")
      if not opened and job.launcher_id then
        failure = (failure or "Could not open the checkout.")
          .. " Check the worktree list for "
          .. job.path
          .. " before retrying."
      end
      job.receipt = { opened = opened, error = failure }
      job.process = nil
    end
    return job.receipt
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

  local function selection_client(inspected)
    for _, action in ipairs(inspected and inspected.actions or {}) do
      if action.name == "session.select" then return inspected.client end
    end
  end

  local function is_ios(client) return client and client.info and client.info.platform == "ios" end

  local function session_selection_client(ctx)
    if not ctx.client_id or (ctx.origin ~= "palette" and ctx.origin ~= "key") then return nil end
    local args = { client_id = ctx.client_id }
    local inspected
    if ctx.server then
      inspected = rex.client.inspect(args)
    else
      inspected = rex.call("client.inspect", args)
    end
    local client = inspected and inspected.client
    return is_ios(client) and client or selection_client(inspected)
  end

  local function perform_selection(client_id, target, timeout)
    return rex.client.perform({
      client_id = client_id,
      action = "session.select",
      args = { session_id = target.session_id, window_id = target.window_id },
      session_id = target.session_id,
      block_id = target.block_id,
      timeout_ms = timeout,
    })
  end

  local function select_launcher(ctx, opened, ios)
    if opened.layer_id then return opened end
    if ios == nil then ios = is_ios(session_selection_client(ctx)) end
    if ios then
      local target = { session_id = opened.session_id, window_id = opened.window_id, block_id = opened.block_ids[1] }
      local ok, selected = pcall(perform_selection, ctx.client_id, target, 1500)
      if ok and selected then return opened end
    end
    return select_opened(ctx, opened)
  end

  local function pane_checkout(session_id, block_id, path, project_id)
    local cwd = terminal_directory(session_id, block_id)
    local identities = cwd and checked(request("identities", { paths = { cwd } }))
    local identity = identities and identities[cwd]
    if identity and identity.top == path and identity.id == project_id then return cwd end
  end

  local function focus_pane(host_id, project, path, pane)
    if
      type(path) ~= "string"
      or path == ""
      or type(pane) ~= "table"
      or type(pane.session_id) ~= "string"
      or pane.session_id == ""
      or type(pane.block_id) ~= "string"
      or pane.block_id == ""
    then
      error("The Rex pane selection is incomplete. Refresh the worktree list.", 0)
    end
    local view = checked(rex.session.view({ session_id = pane.session_id }))
    local block = local_terminals(view, host_id, pane.block_id)[1]
    if not block then error("The Rex pane is no longer visible on this host. Reopen Worktree Launcher.", 0) end
    if block.minimized then error("Restore the Rex pane before resuming it.", 0) end
    local cwd = pane_checkout(pane.session_id, pane.block_id, path, project.id)
    if not cwd or terminal_directory(pane.session_id, pane.block_id) ~= cwd then
      error("The Rex pane moved or closed. Reopen Worktree Launcher.", 0)
    end
    checked(rex.call("session.focus_block", { session_id = pane.session_id, block_id = pane.block_id }))
    return { session_id = pane.session_id, window_id = block.window_id, block_id = pane.block_id, path = path }
  end

  local function workspace_inventory(current, host_id)
    local inventory = checked(request("workspaces", { path = current.checkout }))
    inventory.project = current.project.label
    inventory.ref = current.ref
    inventory.remotes = checked(request("remotes", { project = current.project }))
    local linked = checked(checkout_panes(host_id))
    for _, checkout in ipairs(inventory.checkouts) do
      local match = linked[checkout.path]
      checkout.panes = match and match.id == current.project.id and match.panes or {}
    end
    return inventory
  end

  local function select_workspace_client(client_id, opened)
    local result, err = perform_selection(client_id, opened)
    if not result then
      opened.warning = "Rex could not select its tab. Workspace available at " .. opened.path .. "."
      if err then opened.warning = opened.warning .. " " .. err end
    end
    return opened
  end

  local function close_launcher(id, launcher)
    local closed, err = rex.call("block.close", { session_id = launcher.session_id, block_id = id })
    if not closed then return nil, err end
    block_clients[id] = nil
    if launcher.temporary then
      local target = { session_id = launcher.session_id }
      if rex.call("session.attach", target) then
        local listed = rex.call("session.list_blocks", target)
        if listed and #(listed.blocks or {}) == 0 then
          rex.call("session.destroy", { session_id = launcher.session_id, undoable_for_secs = 30 })
        end
      end
    end
    return {}
  end

  local function restore_launcher_source(launcher)
    if not launcher.return_block then return end
    local target = { session_id = launcher.session_id, block_id = launcher.return_block }
    if not rex.call("session.focus_block", target) then return end
    local client = selection_client(rex.call("client.inspect", { client_id = launcher.client_id }))
    if not client then return end
    local info = rex.session.describe_block(target)
    if info and info.block and info.block.window_id then
      target.window_id = info.block.window_id
      perform_selection(launcher.client_id, target, 1500)
    end
  end

  local function select_checkout(current, path)
    local selected = checked(request("selection", { path = path, explicit = true }))
    if selected.project.id ~= current.project.id or selected.checkout ~= path then
      error("The selected worktree changed. Refresh the worktree list.", 0)
    end
    return selected
  end

  local function block_plan(current, input)
    if input.checkout then
      local plan = current_checkout_plan(select_checkout(current, input.checkout))
      plan.project = current.project
      return plan
    end
    if type(input.ref) ~= "string" or input.ref == "" then error("Choose a branch first.", 0) end
    local plan = checked(request("plan", {
      project = current.project,
      action = input.action,
      ref = input.ref,
      name = input.name,
    }))
    if plan.reuse then error("A worktree already exists for this branch. Go back to the worktree list.", 0) end
    return plan
  end

  local function block_request(server, operation, input)
    if operation == "block_repositories" then
      if not config.project_root then return {} end
      return checked(request("discover", { refresh = input.refresh }))
    end
    local launcher = block_clients[input.launcher_id]
    if operation == "block_launch_status" then
      if not launcher then error("Reopen Worktree Launcher and check the worktree list.", 0) end
      local receipt = launch_job("launch_status", input)
      if receipt.pending then return receipt end
      local opened = checked(receipt.opened, receipt.error)
      if not opened.warning and not receipt.selected then
        receipt.selected = true
        select_workspace_client(launcher.client_id, opened)
      end
      return receipt.opened
    end
    if operation == "block_dismiss" then
      if not launcher then error("The launcher lost its state. Close this pane and reopen Worktree Launcher.", 0) end
      if not launcher.dismissible then return {} end
      local closed = checked(close_launcher(input.launcher_id, launcher))
      if input.restore then restore_launcher_source(launcher) end
      return closed
    end
    if operation == "block_host_mode" then
      if not launcher then error("Reopen Worktree Launcher to change hosts.", 0) end
      checked(rex.call("client.perform", {
        client_id = launcher.client_id,
        action = input.leave and "client.mode.exit" or "client.mode.enter",
        args = not input.leave and { name = host_mode } or nil,
      }))
      return {}
    end
    local current = checked(request("selection", { path = input.path, explicit = input.explicit }))
    if operation == "block_worktrees" then return workspace_inventory(current, server.host_id) end
    if operation == "block_branches" then
      return {
        refs = checked(request("choices", { project = current.project })),
      }
    end
    if operation == "block_fetch" then
      return checked(request("fetch", { project = current.project, remote = input.remote }))
    end
    if operation == "block_plan" then
      local plan = block_plan(current, input)
      checked(request("launch", { launch = { key = input.execute, prompt = input.prompt } }))
      return { path = plan.path, name = plan.name, commit = plan.commit, ref = plan.ref }
    end
    local client = launcher and launcher.client_id
    local inspected = client and rex.call("client.inspect", { client_id = client })
    local connection = inspected and inspected.client
    if not connection or connection.connection_state == "lost" then
      error("Reopen Worktree Launcher from the command palette.", 0)
    end
    if operation == "block_resume" then
      return select_workspace_client(client, focus_pane(server.host_id, current.project, input.checkout, input.pane))
    end
    if operation ~= "block_launch" then error("Unsupported workspace block operation: " .. operation, 0) end

    local plan = block_plan(current, input)
    local reviewed = input.reviewed
    if
      type(reviewed) ~= "table"
      or plan.path ~= reviewed.path
      or plan.commit ~= reviewed.commit
      or plan.name ~= reviewed.name
      or plan.ref ~= reviewed.ref
    then
      error("The worktree plan changed. Go back and review the new destination.", 0)
    end
    local session_id
    if input.fresh_tab then
      if
        not launcher.source_block
        or not pane_checkout(launcher.session_id, launcher.source_block, plan.path, current.project.id)
      then
        error("The original pane moved or closed. Reopen Worktree Launcher from the checkout.", 0)
      end
      session_id = launcher.session_id
    end
    local started = launch_job("start_launch", {
      launcher_id = input.launcher_id,
      plan = plan,
      current_checkout_only = input.checkout ~= nil,
      require_new_session = input.checkout ~= nil and not input.fresh_tab,
      session_id = session_id,
      launch = { key = input.execute, prompt = input.prompt },
    }, server)
    started.session_id = launcher.session_id
    return started
  end

  local function backend_request(ctx, parameters)
    if ctx.server then error("The launcher backend must run on its own Rex server.", 0) end
    local server = supported_server()
    local operation, input = parameters.operation, parameters.input or {}
    -- The client relay times out after 10 seconds. Give Git time to finish
    -- reconciling a worktree after a timeout.
    local relayed = ctx.origin == "api"
    local timeout = relayed and 9 or nil
    if operation == "capabilities" then
      local capabilities = checked(request("capabilities", nil, 3))
      if capabilities.protocol ~= 1 then error("Incompatible launcher helper.", 0) end
      capabilities.host_id = server.host_id
      capabilities.instance_id = server.instance_id
      capabilities.browse = config.project_root ~= nil
      return capabilities
    end
    if parameters.host_id ~= server.host_id or parameters.instance_id ~= server.instance_id then
      error("The selected Rex host changed. Reopen Worktree Launcher.", 0)
    end
    if operation == "terminal_directory" then return { path = current_directory(ctx, server.host_id) } end
    if operation:sub(1, 6) == "block_" then return block_request(server, operation, input) end
    if operation == "finish" then
      local opened, err, refresh = finish_request(input.launcher_id and {} or ctx, server.host_id, input)
      if input.launcher_id and refresh then return { warning = err } end
      return checked(opened, err)
    end
    if operation == "start_launch" or operation == "launch_status" then return launch_job(operation, input, server) end
    local allowed =
      { selection = true, discover = true, choices = true, remotes = true, fetch = true, plan = true, programs = true }
    if not allowed[operation] then error("Unsupported launcher backend operation: " .. tostring(operation), 0) end
    return checked(request(relayed and operation == "fetch" and "relay_fetch" or operation, input, timeout))
  end

  local function automate(ctx, intent, args)
    if ctx.server then error("Run this action directly on the Rex server that owns the session.", 0) end
    local host_id = supported_server().host_id
    local launch = { key = args.execute, prompt = args.prompt }
    if args.target_session and args.target_session ~= ctx.session_id then
      error("Rex could not select the requested session. Supply its full session ID.", 0)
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
    return select_opened(
      ctx,
      checked(finish_request(ctx, host_id, { plan = plan, launch = launch, session_id = args.target_session }, spec))
    )
  end

  local function workspace_available()
    local creators = checked(rex.call("block_creator.list", {}))
    for _, creator in ipairs(creators.creators or {}) do
      if creator.plugin == "worktree-launcher" and not creator.availability then
        for _, flavor in ipairs(creator.flavors or {}) do
          if flavor.flavor == workspace_flavor then return true end
        end
      end
    end
    return false
  end

  local function host_choices(active)
    local rows = { { label = "This device", local_server = true, current = not active } }
    for _, name in ipairs(rex.servers and rex.servers() or {}) do
      rows[#rows + 1] = { label = name, name = name, current = active == name }
    end
    return #rows > 1 and rows or nil
  end

  local function call_local_host(method, input)
    local command = local_rex_command(nil, "api", "call", method, "-")
    if not command then return nil, "Register Worktree Launcher on this device before switching to it." end
    -- The action runs here, but rex.call follows its focused remote session.
    local result, err = rex.exec(command, { stdin = checked(rex.json.encode(input)), timeout = 5 })
    return response(result, err, "local Rex command")
  end

  local function place_workspace_block(ctx, args, temporary)
    local client = session_selection_client(ctx)
    if not client then
      error("Open Worktree Launcher from the command palette of a Rex client that supports session selection.", 0)
    end
    local current, window_id, source_block
    if not ctx.server then
      local server = supported_server()
      if not workspace_available() then
        error("The Worktree Launcher block is unavailable on this Rex server. Check the Rex server's plugin status.", 0)
      end
      if not temporary then
        current, window_id, source_block = current_directory(ctx, server.host_id)
      end
    end
    local ios = is_ios(client) == true
    local overlay = window_id ~= nil and args.overlay ~= false and not ios
    local dismissible = overlay or temporary or (ios and args.overlay ~= false)
    local layout = rex.layout.block({
      flavor = workspace_flavor,
      label = launcher_title,
      options = {
        current = current,
        browse = config.project_root ~= nil,
        dismissible = dismissible,
        source_block = source_block,
        hosts = args.hosts,
        initial_intent = args.initial_intent,
      },
    })
    local opened, session_id = nil, ctx.session_id
    if temporary then
      local input = {
        label = launcher_title,
        initial_windows = { { window_label = launcher_title, layout = layout } },
      }
      local created, err
      if ctx.server then
        created, err = call_local_host("session.create", input)
      else
        created, err = rex.call("session.create", input)
      end
      if not created then return nil, err end
      opened, session_id = created.initial_windows[1], created.session_id
    elseif overlay then
      opened = checked(rex.call("session.new_layer", {
        session_id = session_id,
        window_id = window_id,
        bounds = { 0.08, 0.08, 0.84, 0.84 },
        layout = layout,
        focus = true,
      }))
      opened.window_id = window_id
    else
      opened =
        checked(rex.session.new_window({ session_id = session_id, window_label = launcher_title, layout = layout }))
    end
    local block_id = opened.block_ids[1]
    if ios then
      local focus = ctx.server and call_local_host or rex.call
      checked(focus("session.focus_block", { session_id = session_id, block_id = block_id }))
    end
    block_clients[block_id] = {
      client_id = ctx.client_id,
      dismissible = dismissible,
      temporary = temporary,
      session_id = session_id,
      source_block = source_block,
      return_block = ios and dismissible and not temporary and (ctx.block_id or source_block) or nil,
    }
    opened.session_id = session_id
    return opened, nil, ios
  end

  local function open_workspace_block(ctx, args)
    if not ctx.session_id then error("Open a Rex session before using Worktree Launcher.", 0) end
    args = args or {}
    local opened, ios
    if ctx.server then
      local destination = {
        operation = "place_launcher",
        input = { overlay = args.overlay, hosts = host_choices(ctx.server), initial_intent = args.initial_intent },
      }
      local reply, err = call_launcher(rex.server(ctx.server).call, destination, ctx)
      if not reply then
        error("Could not open Worktree Launcher on " .. ctx.server .. ". " .. (err or "Check its registration."), 0)
      end
      opened = checked(reply.result)
    else
      args.hosts = args.hosts or host_choices()
      local err
      opened, err, ios = place_workspace_block(ctx, args, false)
      checked(opened, err)
    end
    return select_launcher(ctx, opened, ios)
  end

  local function close_switched_launcher(ctx)
    local launcher = block_clients[ctx.block_id]
    if launcher and launcher.client_id == ctx.client_id and launcher.session_id == ctx.session_id then
      return close_launcher(ctx.block_id, launcher)
    end
  end

  local function change_host(ctx, cancel)
    if not ctx.session_id or not ctx.block_id then
      rex.client.queue("client.mode.exit")
      return
    end
    local source = rex.call
    if ctx.server then
      local ok, server = pcall(rex.server, ctx.server)
      if not ok then
        rex.client.queue("client.mode.exit")
        return
      end
      source = server.call
    end
    local function picker(args)
      return source("block.method", {
        session_id = ctx.session_id,
        block_id = ctx.block_id,
        method = "host_picker",
        args = args,
      })
    end
    local function leave_picker()
      picker({ cancel = true })
      rex.client.queue("client.mode.exit")
    end
    if cancel then return leave_picker() end
    local choice = picker({})
    if choice and choice.current then return leave_picker() end
    if not choice or not choice.active then
      rex.client.queue("client.mode.exit")
      return
    end
    local opened, ios
    if choice.local_server then
      local options = { hosts = host_choices(), initial_intent = choice.initial_intent }
      local ok, result, err, placed_ios = pcall(place_workspace_block, ctx, options, true)
      if not ok or not result then
        picker({ message = (ok and err or result) or "Could not open Worktree Launcher on this device." })
        return
      end
      opened, ios = result, placed_ios
    else
      local hosts = host_choices(choice.name) or {}
      local connected = false
      for _, row in ipairs(hosts) do
        if row.name and row.name == choice.name then connected = true end
      end
      if not connected then
        picker({ message = "That Rex host is no longer connected." })
        return
      end
      local args = { operation = "host_open", input = { hosts = hosts, initial_intent = choice.initial_intent } }
      local reply, err = call_launcher(rex.server(choice.name).call, args, { origin = ctx.origin })
      if not reply or not reply.result then
        picker({
          message = "Could not open Worktree Launcher on " .. choice.name .. ". " .. (err or "Check its registration."),
        })
        return
      end
      opened = reply.result
    end
    leave_picker()
    select_launcher(ctx, opened, ios)
    if ctx.server then
      call_launcher(source, { operation = "host_close" }, { session_id = ctx.session_id, block_id = ctx.block_id })
    else
      close_switched_launcher(ctx)
    end
    return opened
  end

  local function new_tab(ctx, args)
    local host, query, remote, cwd
    if ctx.server then
      remote = checked(rex.server(ctx.server))
      local function relay(operation, input, identity, target)
        local reply, err = call_launcher(remote.call, {
          operation = operation,
          input = input,
          host_id = identity and identity.host_id,
          instance_id = identity and identity.instance_id,
        }, target)
        return reply and reply.result, err
      end
      host = checked(relay("capabilities"))
      if host.protocol ~= 1 then error("Incompatible Worktree Launcher on " .. ctx.server .. ".", 0) end
      query = function(operation, input) return relay(operation, input, host) end
      cwd = checked(relay("terminal_directory", {}, host, ctx)).path
    else
      host, query = supported_server(), request
      cwd = current_directory(ctx, host.host_id)
    end
    if not cwd then
      error("Focus a running terminal on this Rex server and wait for its shell or agent to start.", 0)
    end
    local selected = checked(query("selection", { path = cwd, explicit = true }))
    local input = {
      plan = current_checkout_plan(selected),
      launch = { key = args.execute, prompt = args.prompt },
      session_id = ctx.session_id,
      current_checkout_only = true,
    }
    local opened
    if remote then
      opened = checked(wait_for_launch(query, input))
    else
      opened = checked(finish_request(ctx, host.host_id, input))
    end
    return select_opened(ctx, opened)
  end

  local automation = {
    registration = function()
      return { module = config.workspace_module, helper = helper, config = config.config_entry }
    end,
    create = function(ctx, args) return automate(ctx, "new", args) end,
    open = function(ctx, args) return automate(ctx, "existing", args) end,
    new_tab = new_tab,
    place_launcher = function(ctx, args) return checked(place_workspace_block(ctx, args, false)) end,
    host_open = function(ctx, args) return checked(place_workspace_block(ctx, args, true)) end,
    host_close = close_switched_launcher,
    host_confirm = function(ctx) return change_host(ctx, false) end,
    host_cancel = function(ctx) return change_host(ctx, true) end,
  }
  rex.action({
    name = "worktrees_menu",
    title = launcher_title .. "…",
    category = launcher_title,
    keywords = "git worktree project branch resume",
    args = {
      overlay = "boolean?",
      hosts = "array?",
      operation = "string?",
      input = "object?",
      host_id = "string?",
      instance_id = "string?",
    },
    run = function(ctx, args)
      if not args or not args.operation then return open_workspace_block(ctx, args) end
      local run = automation[args.operation]
      if run then return run(ctx, args.input or {}) end
      return backend_request(ctx, args)
    end,
  })
  for _, shortcut in ipairs({
    { name = "worktrees_open_branch", title = "Open Branch in New Worktree…", intent = "existing" },
    { name = "worktrees_new_worktree", title = "New Worktree…", intent = "new" },
  }) do
    rex.action({
      name = shortcut.name,
      title = shortcut.title,
      category = launcher_title,
      keywords = "git worktree branch",
      args = { overlay = "boolean?" },
      run = function(ctx, args)
        return open_workspace_block(ctx, { overlay = args and args.overlay, initial_intent = shortcut.intent })
      end,
    })
  end
  if rex.bind then
    rex.bind("ctrl+shift+g", "worktrees_menu")
    rex.bind(host_mode .. "/enter", "worktrees_menu", { operation = "host_confirm" })
    rex.bind(host_mode .. "/esc", "worktrees_menu", { operation = "host_cancel" })
  end
end
