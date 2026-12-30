local config
local calls = {}
local result
local manifest = { version = "0.5.0" }
package.loaded["worktree_launcher.actions"] = function(options) config = options end
local mock_rex = {
  plugin = {},
  exec = function(argv, options)
    calls[#calls + 1] = argv
    assert(options.timeout == 2)
    assert(options.env.MISE_AUTO_INSTALL == "0" and options.env.MISE_SHIMS_UNTRUSTED_CONFIG == "skip")
    assert(argv[2] == "rex-plugin-info")
    assert(options.env.PATH == nil)
    return result, "fixture path missing"
  end,
  json = {
    decode = function(source)
      if type(source) == "table" then return source end
      if source:find('"worktree%-launcher"') then return manifest end
    end,
  },
}
local entry = assert(loadfile("apps/rex/lua/worktree_launcher/init.lua"))
setfenv(entry, setmetatable({ rex = mock_rex }, { __index = _G }))
local setup = entry().setup
local ctx = { dir = assert(os.getenv("PWD")) }

local function fails(opts, expected)
  config, calls = nil, {}
  local ok, message = pcall(setup, opts, ctx)
  assert(not ok and tostring(message):find(expected, 1, true), tostring(message))
  assert(config == nil, "An invalid helper must not register the launcher")
end

mock_rex.plugin = nil
fails({}, "requires Rex Server 1.1")
assert(#calls == 0)
mock_rex.plugin = {}

fails({}, "Install executable 0.5.0")
assert(#calls == 1 and calls[1][1] == "worktree-launcher")
fails({ helper = "/missing/worktree-launcher" }, "fixture path missing")
assert(#calls == 1 and calls[1][1] == "/missing/worktree-launcher")
result = { timed_out = true }
fails({}, "executable version check timed out")
assert(#calls == 1)
result = { ok = false, code = 1, stderr = "fixture command failure\n" }
fails({}, "failed its plugin-info check (exit 1). fixture command failure")
result = { ok = true, stdout = "invalid JSON" }
fails({}, "returned invalid plugin metadata")
local info = { version = "0.4.1", platform = "linux-amd64", helper = "/installed/worktree-launcher" }
result.stdout = info
fails({}, "requires the matching executable, found 0.4.1")
info.version = manifest.version
fails({ helper = "./worktree-launcher" }, "opts.helper must be an absolute path")
assert(#calls == 0)
fails({ rex = "rex" }, "opts.rex must be an absolute path")
fails({ worktree_root = "worktrees" }, "opts.worktree_root must be an absolute path")
fails({ path = 19 }, "opts.path must be a nonempty list")
fails({ endpoint = "tcp://other.example:9000" }, "opts.endpoint must be this Rex server's local Unix socket URL")
fails({ helper = "/installed/worktree-launcher" }, "cannot find the Rex CLI. Put rex on the Rex server PATH")
assert(#calls == 1 and calls[1][1] == "/installed/worktree-launcher")
fails({ rex = "/missing/rex" }, "cannot find the Rex CLI. Check opts.rex at /missing/rex")
assert(#calls == 1 and calls[1][4] == "/missing/rex")

calls = {}
info.rex = "/selected/rex"
setup({
  helper = "/selected/worktree-launcher",
  rex = "/selected/rex",
  endpoint = "unix:///profile/rex.sock",
  project_root = "/projects",
  worktree_root = "/worktrees",
  path = "/tools/bin",
}, ctx)
assert(#calls == 1 and calls[1][1] == "/selected/worktree-launcher" and calls[1][4] == "/selected/rex")
assert(config.helper == "/installed/worktree-launcher" and config.rex == "/selected/rex")
assert(config.endpoint == "unix:///profile/rex.sock" and config.path == "/tools/bin")
assert(config.project_root == "/projects" and config.worktree_root == "/worktrees")
assert(config.workspace_module == "worktree_launcher.picker")
print("Amber helper discovery, diagnostics, version checks, and configuration passed")
