local configure = require("worktree_launcher.actions")

local function absolute(path) return type(path) == "string" and path:sub(1, 1) == "/" and not path:find("%c") end

local function local_socket(endpoint)
  return type(endpoint) == "string" and endpoint:sub(1, 8) == "unix:///" and #endpoint > 8 and not endpoint:find("%c")
end

local function checkout_version(ctx)
  if type(ctx) ~= "table" or not absolute(ctx.dir) then
    error("Worktree Launcher: Amber did not supply an absolute checkout directory.", 0)
  end
  local manifest = assert(io.open(ctx.dir .. "/package.json", "r"))
  local source = manifest:read("*a")
  manifest:close()
  local package_info = rex.json.decode(source)
  if type(package_info) ~= "table" or type(package_info.version) ~= "string" or package_info.version == "" then
    error("Worktree Launcher: cannot read the version from the Amber checkout.", 0)
  end
  return package_info.version
end

local function inspect_helper(helper, rex_path, version)
  local argv = { helper, "rex-plugin-info" }
  if rex_path then
    argv[3], argv[4] = "--rex", rex_path
  end
  local result, err = rex.exec(argv, {
    timeout = 2,
    env = { MISE_AUTO_INSTALL = "0", MISE_SHIMS_UNTRUSTED_CONFIG = "skip" },
  })
  if not result then return nil, err end
  if result.timed_out then error("Worktree Launcher: the executable version check timed out.", 0) end
  if not result.ok then
    local detail = result.stderr and result.stderr:match("^%s*(.-)%s*$") or ""
    local message = "Worktree Launcher: the executable failed its plugin-info check (exit "
      .. tostring(result.code)
      .. ")."
    error(message .. (detail ~= "" and " " .. detail or ""), 0)
  end
  local info = rex.json.decode(result.stdout)
  if
    type(info) ~= "table"
    or not absolute(info.helper)
    or type(info.version) ~= "string"
    or info.version == ""
    or type(info.platform) ~= "string"
    or not info.platform:match("^[a-z0-9]+%-[a-z0-9]+$")
    or (info.rex ~= nil and not absolute(info.rex))
  then
    error("Worktree Launcher: the executable returned invalid plugin metadata.", 0)
  end
  if info.version ~= version then
    error(
      "Worktree Launcher: Amber checkout "
        .. version
        .. " requires the matching executable, found "
        .. info.version
        .. ".",
      0
    )
  end
  return info
end

return {
  setup = function(opts, ctx)
    if not rex.plugin then error("Worktree Launcher requires Rex Server 1.1 or later with block plugin support.", 0) end
    if opts == nil then opts = {} end
    if type(opts) ~= "table" then error("Worktree Launcher: Amber options must be a table.", 0) end
    local version = checkout_version(ctx)
    for _, key in ipairs({ "helper", "rex", "project_root", "worktree_root" }) do
      if opts[key] ~= nil and not absolute(opts[key]) then
        error("Worktree Launcher: opts." .. key .. " must be an absolute path.", 0)
      end
    end
    if opts.path ~= nil and (type(opts.path) ~= "string" or opts.path == "" or opts.path:find("%c")) then
      error("Worktree Launcher: opts.path must be a nonempty list of tool directories.", 0)
    end
    if opts.endpoint ~= nil and not local_socket(opts.endpoint) then
      error("Worktree Launcher: opts.endpoint must be this Rex server's local Unix socket URL.", 0)
    end
    local helper = opts.helper or "worktree-launcher"
    local info, err = inspect_helper(helper, opts.rex, version)
    if not info then
      error(
        "Worktree Launcher: cannot start "
          .. helper
          .. (err and " (" .. err .. ")" or "")
          .. ". Install executable "
          .. version
          .. " on the Rex server PATH or set opts.helper to its absolute path.",
        0
      )
    end
    if not info.rex then
      local hint = opts.rex and "Check opts.rex at " .. opts.rex
        or "Put rex on the Rex server PATH or set opts.rex to its absolute path"
      error("Worktree Launcher: cannot find the Rex CLI. " .. hint .. ".", 0)
    end
    local endpoint = opts.endpoint or os.getenv("REX_SERVER")
    configure({
      helper = info.helper,
      rex = info.rex,
      endpoint = local_socket(endpoint) and endpoint or nil,
      workspace_module = "worktree_launcher.picker",
      project_root = opts.project_root,
      worktree_root = opts.worktree_root,
      path = opts.path,
    })
  end,
}
