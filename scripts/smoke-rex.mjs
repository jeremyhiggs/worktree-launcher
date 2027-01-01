import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { once } from 'node:events';
import {
  access,
  chmod,
  copyFile,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  readlink,
  realpath,
  rm,
  stat,
  symlink,
  writeFile,
} from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, isAbsolute, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { promisify } from 'node:util';
import { withRexTestClient } from './rex-test-client.mjs';
import { clearGitEnvironment, goCacheEnvironment } from './sample-cli.mjs';

const execute = promisify(execFile);
const repository = fileURLToPath(new URL('..', import.meta.url));
const capture = process.argv.includes('--capture-block') ? await import('./capture-rex-block.mjs') : null;
const captureTools = capture?.checkCaptureTools();
const amber = process.env.WLR_AMBER_LUA;
if (amber && !isAbsolute(amber)) throw new Error('Set WLR_AMBER_LUA to the absolute path of amber.lua.');
let binary = 'rex';
try {
  await execute(binary, ['--autostart=false', 'version']);
} catch (error) {
  if (error.code !== 'ENOENT' || process.platform !== 'darwin') throw error;
  binary = join(
    homedir(),
    'Library/Application Support/com.superlogical.rex/RexServer/Versions/Current/Rex Server.app/Contents/MacOS/rex',
  );
  await execute(binary, ['--autostart=false', 'version']);
}

// Keep the Unix socket path short on macOS.
const root = await realpath(await mkdtemp('/tmp/wlr-'));
const socket = join(root, 'rex.sock');
const endpoint = pathToFileURL(socket).href.replace(/^file:/, 'unix:');
const config = join(root, 'init.lua');
const remoteSocket = join(root, 'remote.sock');
const remoteEndpoint = pathToFileURL(remoteSocket).href.replace(/^file:/, 'unix:');
const remoteConfig = join(root, 'remote-config', 'rex', 'init.lua');
const remoteDotfile = join(root, 'remote-dotfile.lua');
const remoteProjects = join(root, 'remote-projects');
const remoteProject = join(remoteProjects, 'remote-demo');
const remoteWorktrees = join(root, 'remote-worktrees');
const remoteBranch = 'smoke/remote-launcher';
const blockBranch = 'smoke/block-created';
const origin = join(root, 'origin', basename(repository));
const project = join(root, 'demo');
const worktrees = join(root, 'worktrees');
const helper = join(root, 'worktree-launcher');
const bin = join(root, 'bin');
const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('REX_')));
env.HOME = join(root, 'home');
env.ZDOTDIR = env.HOME;
env.XDG_CONFIG_HOME = join(root, 'config');
env.XDG_CACHE_HOME = join(root, 'cache');
env.XDG_DATA_HOME = join(root, 'data');
env.XDG_STATE_HOME = join(root, 'xdg-state');
env.XDG_RUNTIME_DIR = join(root, 'runtime');
const run = async (command, args, timeout = 30000) =>
  (await execute(command, args, { cwd: root, env, timeout })).stdout;
const rex = (...args) => run(binary, ['--autostart=false', '--server', endpoint, ...args]);
const remoteRexCall = (...args) => run(binary, ['--autostart=false', '--server', remoteEndpoint, ...args]);
const git = (folder, ...args) => run('git', ['-C', folder, ...args]);
const servers = [];
const unsupportedRex = Symbol('Verified unsupported Rex');
const finishedCapture = Symbol('Finished Rex block capture');
async function startServer(config, endpoint, socket, state, serverEnv) {
  const server = spawn(
    binary,
    [
      'server',
      'run',
      '--listen',
      endpoint,
      '--state-dir',
      state,
      '--config',
      config,
      '--restore=false',
      '--log-level',
      'error',
    ],
    { env: serverEnv, cwd: root, stdio: 'inherit' },
  );
  servers.push(server);
  await once(server, 'spawn');
  const deadline = Date.now() + 10000;
  for (;;) {
    try {
      await access(socket);
      break;
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
      if (server.exitCode !== null || server.signalCode !== null || Date.now() >= deadline)
        throw new Error('The isolated Rex server did not open its socket.');
      await delay(100);
    }
  }
}
// Rex starts terminals asynchronously. Wait for the checkout to be visible to the reuse logic.
async function waitForCheckout(call, opened) {
  const terminalDeadline = Date.now() + 10000;
  for (;;) {
    const process = JSON.parse(
      await call(
        'api',
        'call',
        'com.superlogical.terminal.process',
        JSON.stringify({ session_id: opened.session_id, block_id: opened.block_id }),
      ),
    );
    if (process.foreground?.cwd === opened.path) break;
    if (process.last_exit) throw new Error(`The first Rex terminal exited early: ${JSON.stringify(process.last_exit)}`);
    if (Date.now() >= terminalDeadline)
      throw new Error(
        `The first Rex terminal did not reach the worktree. Reported cwd: ${process.foreground?.cwd ?? 'none'}.`,
      );
    await delay(100);
  }
}
try {
  Object.assign(env, await goCacheEnvironment());
  await clearGitEnvironment(env);
  await mkdir(env.HOME);
  await mkdir(env.XDG_RUNTIME_DIR, { mode: 0o700 });
  await mkdir(worktrees);
  await mkdir(remoteWorktrees);
  await mkdir(remoteProjects);
  if (isAbsolute(binary)) {
    await mkdir(bin);
    await symlink(binary, join(bin, 'rex'));
    env.PATH = `${bin}:${env.PATH}`;
  }
  await run(join(repository, 'scripts/build-cli.sh'), ['--output', helper], 60000);
  await run('git', ['init', '--quiet', '-b', 'main', origin]);
  const commitFixture = (message) =>
    git(
      origin,
      '-c',
      'user.name=Rex Smoke',
      '-c',
      'user.email=rex-smoke@example.invalid',
      '-c',
      'commit.gpgsign=false',
      '-c',
      'core.hooksPath=/dev/null',
      'commit',
      '--quiet',
      '--allow-empty',
      '-m',
      message,
    );
  await commitFixture('Smoke fixture');
  await run('git', ['clone', '--quiet', '--no-hardlinks', origin, project]);
  await run('git', ['clone', '--quiet', '--no-hardlinks', origin, remoteProject]);
  const base = (await git(project, 'symbolic-ref', 'HEAD')).trim();
  await git(origin, 'switch', '--quiet', '-c', 'release');
  await commitFixture('Release base for worktree creation');
  const module = join(root, 'worktree_launcher.lua');
  await copyFile(join(repository, 'apps/rex/rex/worktree_launcher/actions.lua'), module);
  const configureLocal = (options) =>
    writeFile(
      config,
      `rex.host{label="remote", endpoint=${JSON.stringify(remoteEndpoint)}}\ndofile(${JSON.stringify(module)})(rex.json.decode(${JSON.stringify(JSON.stringify({ helper, worktree_root: worktrees, ...options }))}))\n`,
    );
  await copyFile(join(repository, 'apps/rex/rex/worktree_launcher/block.lua'), join(root, 'workspace_block.lua'));
  await configureLocal({ workspace_module: 'workspace_block', project_root: root, rex: binary, endpoint });
  await mkdir(join(root, 'remote-config', 'rex'), { recursive: true });
  await writeFile(remoteDotfile, '-- disposable Rex server\n');
  await chmod(remoteDotfile, 0o640);
  await symlink(remoteDotfile, remoteConfig);
  const remoteEnv = {
    ...env,
    HOME: join(root, 'remote-home'),
    XDG_CONFIG_HOME: join(root, 'remote-config'),
    XDG_CACHE_HOME: join(root, 'remote-cache'),
    XDG_STATE_HOME: join(root, 'remote-xdg-state'),
    XDG_DATA_HOME: join(root, 'remote-data'),
    XDG_RUNTIME_DIR: join(root, 'remote-runtime'),
  };
  remoteEnv.ZDOTDIR = remoteEnv.HOME;
  await mkdir(remoteEnv.HOME);
  await mkdir(remoteEnv.XDG_RUNTIME_DIR, { mode: 0o700 });
  // Model a real worktree creation that exceeds Rex's ten-second relay limit.
  const remoteBin = join(root, 'remote-bin');
  const realWt = (await run('sh', ['-c', 'command -v wt'])).trim();
  await mkdir(remoteBin);
  await writeFile(
    join(remoteBin, 'wt'),
    `#!/bin/sh\nfor arg in "$@"; do\n  case "$arg" in\n    '${remoteBranch}') sleep 11; break ;;\n    '${blockBranch}') sleep 2; break ;;\n  esac\ndone\nexec ${JSON.stringify(realWt)} "$@"\n`,
    { mode: 0o700 },
  );
  await writeFile(join(remoteBin, 'fzf'), '#!/bin/sh\nexit 99\n', { mode: 0o700 });
  const agentSource = join(root, 'smoke-agent.go');
  // A shell script would hide the original argv[0] supplied by Rex.
  await writeFile(
    agentSource,
    `package main

import (
    "os"
    "path/filepath"
    "strings"
    "time"
)

func main() {
    if os.Getenv("MISE_SHIMS_UNTRUSTED_CONFIG") != "skip" || os.Getenv("MISE_AUTO_INSTALL") != "0" {
        panic("missing mise launch policy")
    }
    args := append([]string{filepath.Base(os.Args[0])}, os.Args[1:]...)
    if err := os.WriteFile(".smoke-agent-args", []byte(strings.Join(args, "\\n")+"\\n"), 0600); err != nil {
        panic(err)
    }
    time.Sleep(30 * time.Second)
}
`,
  );
  await run('go', ['build', '-o', join(remoteBin, 'codex'), agentSource], 60000);
  remoteEnv.PATH = `${remoteBin}:${env.PATH}`;
  await startServer(remoteConfig, remoteEndpoint, remoteSocket, join(root, 'remote-state'), remoteEnv);
  // Pin the installer to the disposable remote server, not the live Rex socket.
  const installerBin = join(root, 'remote-installer-bin');
  await mkdir(installerBin);
  const remoteRex = join(installerBin, 'rex');
  const realRex = isAbsolute(binary) ? binary : (await run('sh', ['-c', 'command -v rex'])).trim();
  await writeFile(
    remoteRex,
    `#!/bin/sh
case "$*" in
  *'"operation":"registration"'*)
    case "$WLR_SMOKE_IDENTITY" in
      missing) exit 1 ;;
      other-config) printf '%s\\n' '${JSON.stringify({ result: { config: remoteConfig } })}'; exit 0 ;;
    esac ;;
esac
exec ${JSON.stringify(realRex)} --server ${JSON.stringify(remoteEndpoint)} "$@"
`,
    { mode: 0o700 },
  );
  const remoteConfigCheck = await execute(remoteRex, ['config', 'check', '--json'], { env: remoteEnv, cwd: root });
  assert.equal(JSON.parse(remoteConfigCheck.stdout).path, remoteConfig);
  const remoteServer = JSON.parse(await remoteRexCall('whoami', '--json'));
  const registerWithEnv = (extra, ...args) =>
    execute(helper, ['register', 'rex', ...args], {
      env: { ...remoteEnv, PATH: `${installerBin}:${remoteEnv.PATH}`, ...extra },
      cwd: root,
      timeout: 30000,
    });
  const register = (...args) => registerWithEnv({}, ...args);
  if (remoteServer.api_revision < 65) {
    const prior = await readFile(remoteConfig, 'utf8');
    await assert.rejects(register(), /requires Rex Server 1\.1 or later/);
    assert.equal(await readFile(remoteConfig, 'utf8'), prior);
    assert.deepEqual(await readdir(join(root, 'remote-config', 'rex')), ['init.lua']);
    await assert.rejects(
      run(helper, [
        'new',
        'smoke/unsupported',
        '--target',
        `rex:${remoteEndpoint}`,
        '--checkout',
        remoteProject,
        '--dry-run',
      ]),
      /requires Rex Server 1\.1 or later/,
    );
    console.log('Rex rejected registration and CLI use below the block API requirement without changing the config.');
    throw unsupportedRex;
  }
  const configStatus = async () => JSON.parse(await remoteRexCall('api', 'call', 'server.status')).config;
  const wrongDir = join(remoteEnv.HOME, '.config', 'rex');
  const wrongConfig = join(wrongDir, 'init.lua');
  await mkdir(wrongDir, { recursive: true });
  await writeFile(wrongConfig, '-- unused Rex configuration\n');
  const beforeMismatch = await configStatus();
  await assert.rejects(
    registerWithEnv({ XDG_CONFIG_HOME: 'relative-config', WLR_SMOKE_IDENTITY: 'other-config' }),
    /did not load this Worktree Launcher/,
  );
  assert.equal((await configStatus()).generation, beforeMismatch.generation + 1);
  assert.equal(await readFile(wrongConfig, 'utf8'), '-- unused Rex configuration\n');
  assert.deepEqual(await readdir(wrongDir), ['init.lua']);
  await assert.rejects(access(join(root, 'relative-config')), { code: 'ENOENT' });

  const canBrowse = async () =>
    JSON.parse(
      await remoteRexCall(
        'api',
        'call',
        'client.action',
        '{"action":"worktrees_menu","args":{"operation":"capabilities"}}',
      ),
    ).result.browse;
  await register('--worktree-root', remoteWorktrees);
  assert.equal(await canBrowse(), false);
  const { stdout: registered } = await register('--project-root', remoteProjects);
  assert.equal(await canBrowse(), true);
  assert.match(registered, /Git: available/);
  assert.match(registered, /Worktrunk \(wt\): available/);
  // The worker must use the installed binary path. It must still work without the installer's `PATH`.
  const registration = await readFile(remoteConfig, 'utf8');
  const actionModule = registration.match(/require\("([^"]+)"\)\.setup\(\)/)[1];
  const actionFile = join(root, 'remote-config', 'rex', `${actionModule}.lua`);
  const actionSource = await readFile(actionFile, 'utf8');
  assert.ok(actionSource.includes(remoteRex));
  assert.ok(!registration.includes(remoteRex));
  assert.equal(await readlink(remoteConfig), remoteDotfile);
  assert.equal((await stat(remoteDotfile)).mode & 0o777, 0o640);
  const beforeFailedIdentity = await configStatus();
  await assert.rejects(
    registerWithEnv({ WLR_SMOKE_IDENTITY: 'missing' }, '--project-root', root),
    /Previous Rex files restored/,
  );
  const afterFailedIdentity = await configStatus();
  assert.equal(afterFailedIdentity.generation, beforeFailedIdentity.generation + 2);
  assert.equal(afterFailedIdentity.hash, beforeFailedIdentity.hash);
  assert.equal(await readFile(remoteConfig, 'utf8'), registration);
  assert.equal(await readFile(actionFile, 'utf8'), actionSource);
  const legacySettings = JSON.stringify({
    project_root: remoteProjects,
    worktree_root: remoteWorktrees,
    workspace_block: false,
    headless: false,
    panel: '/old/panel',
    panel_app: '/old/app',
  });
  await writeFile(
    remoteDotfile,
    `-- BEGIN Worktree Launcher for Rex\n-- Settings: ${legacySettings}\ndo\n  dofile("/retired-bundle/worktree_launcher.lua")({})\nend\n-- END Worktree Launcher for Rex\n-- disposable Rex server\n`,
  );
  await register();
  assert.equal(await readFile(remoteConfig, 'utf8'), registration);
  assert.equal(await readFile(actionFile, 'utf8'), actionSource);
  await writeFile(actionFile, `${actionSource}-- stale generated file\n`);
  assert.match((await register()).stdout, /Wrote .*worktree_launcher_/);
  assert.equal(await readFile(actionFile, 'utf8'), actionSource);
  await rm(actionFile);
  const recovered = await register('--project-root', remoteProjects, '--worktree-root', remoteWorktrees);
  assert.match(recovered.stderr, /Previous Worktree Launcher settings are missing/);
  assert.equal(await readFile(actionFile, 'utf8'), actionSource);
  const beforeAlternate = await configStatus();
  const invalidConfig = `${registration}local = invalid\n`;
  await writeFile(remoteDotfile, invalidConfig);
  await assert.rejects(register(), /Rex configuration validation failed/);
  assert.equal(await readFile(remoteDotfile, 'utf8'), invalidConfig);
  assert.equal(await readFile(actionFile, 'utf8'), actionSource);
  await writeFile(remoteDotfile, registration);
  const alternate = join(root, 'remote-config', 'rex', 'alternate.lua');
  assert.match((await register('--config', alternate)).stdout, /Reload skipped/);
  assert.equal(await readFile(remoteConfig, 'utf8'), registration);
  assert.deepEqual(await configStatus(), beforeAlternate);
  const alternateCheck = JSON.parse(await remoteRexCall('config', 'check', alternate, '--json'));
  assert.match(alternateCheck.plugins.find(({ enabled }) => enabled).module, /_config_alternate_/);
  console.log('Rex registration passed: symlinks, migration, recovery, same-version settings, and profile isolation.');
  if (amber) {
    const luaPath = (path) => (path ? JSON.stringify(path) : 'nil');
    const amberConfig = (helperPath, rexPath = remoteRex) => `dofile(${JSON.stringify(amber)}).setup({
  plugins = { {
    "jeremyhiggs/worktree-launcher", path = ${JSON.stringify(repository)},
    main = "worktree_launcher", subdir = "apps/rex",
    opts = {
      helper = ${luaPath(helperPath)}, rex = ${luaPath(rexPath)},
      project_root = ${JSON.stringify(remoteProjects)},
      worktree_root = ${JSON.stringify(remoteWorktrees)},
    },
  } },
})
`;
    const missingHelper = join(root, 'missing-helper');
    const mismatchedHelper = join(root, 'old-helper');
    await writeFile(
      mismatchedHelper,
      `#!/bin/sh
printf '%s\\n' '${JSON.stringify({ version: '0.0.0', helper: mismatchedHelper, platform: 'linux-amd64' })}'
`,
      { mode: 0o700 },
    );
    for (const helperPath of [missingHelper, mismatchedHelper]) {
      await writeFile(remoteDotfile, amberConfig(helperPath));
      const checked = JSON.parse(await remoteRexCall('config', 'check', remoteConfig, '--json'));
      assert.ok(checked.actions.every(({ name }) => !name.startsWith('worktrees_')));
      assert.ok(checked.plugins.every(({ name }) => name !== 'worktree-launcher'));
    }
    const emptyPath = join(root, 'empty-path');
    const loginShell = join(root, 'test-login-shell');
    const shellTrace = join(root, 'login-shell-ran');
    await mkdir(emptyPath);
    await writeFile(loginShell, `#!/bin/sh\n: > ${JSON.stringify(shellTrace)}\n`, { mode: 0o700 });
    for (const rexPath of [null, realRex]) {
      await writeFile(remoteDotfile, amberConfig(helper, rexPath));
      const check = await execute(realRex, ['--autostart=false', 'config', 'check', remoteConfig, '--json'], {
        env: { ...remoteEnv, PATH: emptyPath, SHELL: loginShell },
      });
      const { plugins } = JSON.parse(check.stdout);
      assert.equal(
        plugins.find(({ name }) => name === 'worktree-launcher')?.module,
        rexPath ? 'worktree_launcher.block' : undefined,
      );
    }
    await assert.rejects(access(shellTrace), { code: 'ENOENT' });
    await writeFile(join(root, 'remote-config', 'rex', 'workspace_block.lua'), 'error("Unrelated workspace block")\n');
    const candidate = amberConfig(helper);
    await writeFile(remoteDotfile, candidate);
    await remoteRexCall('config', 'reload');
    assert.equal(await readFile(remoteDotfile, 'utf8'), candidate);
    const loaded = JSON.parse(
      await remoteRexCall(
        'api',
        'call',
        'client.action',
        '{"action":"worktrees_menu","args":{"operation":"registration"}}',
      ),
    );
    assert.equal(loaded.result.module, 'worktree_launcher.block');
    console.log(
      'Amber passed: missing and mismatched helpers, restricted PATH, and migration without duplicate registration.',
    );
  }
  if (capture) {
    const checkout = join(remoteWorktrees, 'review');
    await git(remoteProject, 'worktree', 'add', '--quiet', '-b', 'review/health-check', checkout);
    const branches = ['pagination', 'metrics', 'health'];
    await capture.captureRexBlock(remoteRexCall, remoteSocket, checkout, captureTools, async () => {
      const branch = branches.shift();
      await git(origin, 'branch', branch, 'release');
      return branch;
    });
    throw finishedCapture;
  }
  await startServer(config, endpoint, socket, join(root, 'state'), env);
  assert.equal(JSON.parse(await rex('whoami', '--json')).endpoint, endpoint);
  const matches = await rex(
    'do',
    '-e',
    `local candidates = {}
for i = 1, 4096 do candidates[i] = string.rep("a", 256) end
candidates[4097] = "unique repository"
local result = assert(rex.exec({ ${JSON.stringify(helper)}, "rex-match-repositories", "--request", "-" }, {
  stdin = rex.json.encode({ query = "unique", candidates = candidates }),
  timeout = 2,
}))
assert(result.ok, result.stderr)
return rex.json.decode(result.stdout)`,
    '--json',
  );
  assert.deepEqual(JSON.parse(matches), [4097]);
  const { actions } = JSON.parse(await rex('actions', '--json'));
  assert.deepEqual(
    actions
      .map(({ name }) => name)
      .filter((name) => name.startsWith('worktrees_'))
      .sort(),
    ['worktrees_menu', 'worktrees_new_worktree', 'worktrees_open_branch'],
  );

  // Exercise the backend on the remote Rex server.
  const remote = async (operation, input, identity = {}) =>
    JSON.parse(
      await remoteRexCall(
        'api',
        'call',
        'client.action',
        JSON.stringify({ action: 'worktrees_menu', args: { operation, input, ...identity } }),
      ),
    ).result;
  const capabilities = await remote('capabilities');
  assert.equal(capabilities.protocol, 1);
  assert.equal(capabilities.browse, true);
  assert.equal(capabilities.git, true);
  assert.equal(capabilities.worktrunk, true);
  assert.ok(Array.isArray(capabilities.agents));
  assert.equal(capabilities.instance_id, JSON.parse(await remoteRexCall('whoami', '--json')).instance_id);
  const identity = { host_id: capabilities.host_id, instance_id: capabilities.instance_id };
  const projects = await remote('discover', {}, identity);
  assert.deepEqual(
    projects.map((p) => p.path),
    [remoteProject],
  );
  assert.ok(
    (await remote('fetch', { project: projects[0], remote: 'origin' }, identity)).some((ref) => ref.ref === base),
  );
  const plan = await remote('plan', { project: projects[0], action: 'new', ref: base, name: remoteBranch }, identity);
  assert.equal(plan.path.startsWith(`${remoteWorktrees}/`), true);
  await assert.rejects(access(plan.path), { code: 'ENOENT' });
  await assert.rejects(
    remote('start_launch', { plan, launch: { key: 'shell' } }, { ...identity, instance_id: 'stale' }),
    /changed/,
  );
  assert.equal(await git(remoteProject, 'branch', '--list', remoteBranch), '');
  const begin = Date.now();
  const launchInput = { plan, launch: { key: 'shell' } };
  const started = await remote('start_launch', launchInput, identity);
  assert.ok(started.operation_id);
  assert.ok(Date.now() - begin < 10000, 'remote start must return within the relay budget');
  const statusInput = { operation_id: started.operation_id };
  assert.equal((await remote('launch_status', statusInput, identity)).pending, true);
  await assert.rejects(remote('start_launch', launchInput, identity), /already running/);
  async function waitForRemoteLaunch(id) {
    const deadline = Date.now() + 25000;
    while (Date.now() < deadline) {
      const receipt = await remote('launch_status', { operation_id: id }, identity);
      if (!receipt.pending) {
        assert.ok(receipt.opened, receipt.error);
        return receipt.opened;
      }
      await delay(250);
    }
    throw new Error('Remote launch did not finish');
  }
  const remoteOpened = await waitForRemoteLaunch(started.operation_id);
  assert.ok(Date.now() - begin >= 10000, 'slow remote launch must outlast the relay');
  assert.deepEqual((await remote('launch_status', statusInput, identity)).opened, remoteOpened);
  assert.equal(remoteOpened.path, plan.path);
  assert.equal((await git(plan.path, 'symbolic-ref', 'HEAD')).trim(), `refs/heads/${remoteBranch}`);
  assert.equal(await git(project, 'branch', '--list', remoteBranch), '');
  const remoteSessions = JSON.parse(await remoteRexCall('ls', '--json'));
  assert.equal(
    remoteSessions.sessions.some((s) => s.session_id === remoteOpened.session_id),
    true,
  );
  assert.equal(JSON.parse(await rex('ls', '--json')).sessions.length, 0);
  await waitForCheckout(remoteRexCall, remoteOpened);
  const remoteExisting = await remote(
    'plan',
    { project: projects[0], action: 'existing', ref: `refs/heads/${remoteBranch}` },
    identity,
  );
  assert.equal(remoteExisting.reuse, true);
  const remoteFinish = async (input) =>
    waitForRemoteLaunch((await remote('start_launch', input, identity)).operation_id);
  const remoteReopened = await remoteFinish({ plan: remoteExisting, launch: { key: 'shell' } });
  assert.equal(remoteReopened.session_id, remoteOpened.session_id);
  assert.equal(remoteReopened.reused_session, true);
  assert.notEqual(remoteReopened.window_id, remoteOpened.window_id);
  const remoteCheckout = await remote('selection', { path: plan.path, explicit: true }, identity);
  assert.equal(remoteCheckout.checkout, plan.path);
  const remoteTab = await remoteFinish({
    plan: { path: plan.path, name: remoteBranch, project: remoteCheckout.project },
    launch: { key: 'shell' },
    session_id: remoteOpened.session_id,
    current_checkout_only: true,
  });
  assert.equal(remoteTab.session_id, remoteOpened.session_id);
  assert.notEqual(remoteTab.window_id, remoteOpened.window_id);

  const branch = 'smoke/launcher';
  const launch = async (action, branch, target, ...args) =>
    JSON.parse(
      await run(helper, [action, branch, '--target', `rex:${target}`, '--checkout', project, '--json', ...args]),
    );
  const preview = await launch('new', branch, endpoint, '--base', base, '--dry-run');
  assert.equal(preview.worktree_action, 'create');
  await assert.rejects(access(preview.path), { code: 'ENOENT' });
  const created = await launch('new', branch, endpoint, '--base', base);
  assert.equal(created.path, preview.path);
  assert.equal(created.path, join(worktrees, basename(repository), 'smoke-launcher'));
  assert.equal((await git(created.path, 'symbolic-ref', 'HEAD')).trim(), `refs/heads/${branch}`);
  assert.equal((await git(project, 'symbolic-ref', 'HEAD')).trim(), base);

  await waitForCheckout(rex, created);
  const reopened = await launch('open', branch, endpoint);
  assert.equal(reopened.path, created.path);
  assert.equal(reopened.session_id, created.session_id);
  assert.equal(reopened.reused_session, true);
  assert.notEqual(reopened.window_id, created.window_id);
  assert.notEqual(reopened.block_id, created.block_id);
  await assert.rejects(launch('new', 'smoke/missing-session', `${endpoint}#missing`, '--base', base));
  assert.equal(await git(project, 'branch', '--list', 'smoke/missing-session'), '');
  const targeted = await launch('new', 'smoke/target-session', `${endpoint}#${created.session_id}`, '--base', base);
  assert.equal(targeted.session_id, created.session_id);
  assert.equal((await git(targeted.path, 'symbolic-ref', 'HEAD')).trim(), 'refs/heads/smoke/target-session');
  assert.notEqual(targeted.window_id, reopened.window_id);

  {
    assert.match(registered, /Registered Worktree Launcher for Rex\./);
    const palette = JSON.parse(await remoteRexCall('actions', '--json')).actions;
    assert.deepEqual(
      Object.fromEntries(
        palette.filter(({ name }) => name.startsWith('worktrees_')).map(({ name, title }) => [name, title]),
      ),
      {
        worktrees_menu: 'Worktree Launcher…',
        worktrees_open_branch: 'Open Branch in New Worktree…',
        worktrees_new_worktree: 'New Worktree…',
      },
    );
    assert.match(registration, /if rex\.plugin then\n\s+require\(/);
    const withoutPlugin = join(root, 'config-without-plugins.lua');
    await writeFile(
      withoutPlugin,
      `local api = rex\nlocal rex = setmetatable({}, { __index = function(_, key)\n  if key ~= "plugin" then return api[key] end\nend })\n${registration}`,
    );
    const checked = JSON.parse(await remoteRexCall('config', 'check', withoutPlugin, '--json'));
    assert.ok(checked.actions.every(({ name }) => !name.startsWith('worktrees_')));
    assert.ok(checked.plugins.every(({ name }) => name !== 'worktree-launcher'));
    const modernPreview = await launch(
      'new',
      'smoke/modern-cli',
      remoteEndpoint,
      '--checkout',
      remoteProject,
      '--dry-run',
    );
    assert.equal(modernPreview.worktree_action, 'create');
    assert.equal(modernPreview.path, join(remoteWorktrees, projects[0].basename, 'smoke-modern-cli'));
    const flavor = 'com.jeremyhiggs.worktrees.launcher';
    const deadline = Date.now() + 10000;
    for (;;) {
      const types = JSON.parse(await remoteRexCall('block', 'types', '--json'));
      if (types.creators.some((creator) => creator.flavors.some((choice) => choice.flavor === flavor))) break;
      if (Date.now() >= deadline) throw new Error('The workspace block did not become available.');
      await delay(100);
    }
    await waitForCheckout(remoteRexCall, remoteReopened);
    await waitForCheckout(remoteRexCall, remoteTab);
    await writeFile(join(remoteOpened.path, 'smoke-dirty.txt'), 'dirty\n');
    const source = JSON.parse(await remoteRexCall('new', 'source', '--cwd', remoteOpened.path, '--json'));
    await waitForCheckout(remoteRexCall, {
      session_id: source.session_id,
      block_id: source.initial_windows[0].block_ids[0],
      path: remoteOpened.path,
    });
    const sessions = async () => JSON.parse(await remoteRexCall('ls', '--json')).sessions;
    await withRexTestClient(remoteSocket, async (call, nextSelection) => {
      await call('session.bootstrap', { event_scope: 'session', attach_session_ids: [source.session_id] });
      const keymap = await call('client.keymap', {
        actions: [
          { name: 'session.select', args: { session_id: 'string', window_id: 'string?' } },
          { name: 'client.mode.enter', args: { name: 'string' } },
          { name: 'client.mode.exit', args: {} },
        ],
      });
      const openLauncher = (args, action = 'worktrees_menu', blockId) =>
        withRexTestClient(
          socket,
          (callLocal) =>
            callLocal('client.action', {
              action,
              args,
              origin: 'palette',
              session_id: source.session_id,
              block_id: blockId,
              server: 'remote',
              servers: [{ name: 'remote', id: 'remote' }],
            }),
          (event) => {
            assert.equal(event.server, 'remote');
            assert.equal(event.method, 'client.action');
            return call(event.method, event.args);
          },
        );
      async function waitFor(read, accepts, message) {
        const deadline = Date.now() + 5000;
        for (;;) {
          const value = await read();
          if (accepts(value)) return value;
          if (Date.now() >= deadline) throw new Error(`${message}: ${JSON.stringify(value)}`);
          await delay(100);
        }
      }
      const capture = (id, text) =>
        waitFor(
          () => remoteRexCall('block', 'capture', '-b', id, '--trim'),
          (screen) => screen.includes(text),
          `Expected ${text} in the workspace block`,
        );
      const view = () => call('session.view', { session_id: source.session_id });
      const shortcut = keymap.bindings.find(({ keys }) => keys[0] === 'ctrl+shift+g');
      assert.equal(shortcut?.action, 'worktrees_menu');
      assert.equal(shortcut.args, undefined);
      const { result: overlay, client_actions: overlayActions } = await openLauncher();
      const [overlayBlock] = overlay.block_ids;
      assert.equal(overlay.window_id, source.initial_windows[0].window_id);
      assert.equal(overlayActions?.length ?? 0, 0);
      const overlayView = await view();
      const [overlayWindow] = overlayView.windows;
      assert.equal(overlayView.windows.length, 1);
      assert.equal(overlayWindow.focused_block_id, overlayBlock);
      assert.equal(overlayWindow.layers.find((layer) => layer.layer_id === overlay.layer_id)?.kind, 'floating');
      await remoteRexCall('block', 'call', '-b', overlayBlock, 'resize', '{"columns":170,"rows":24}');
      await remoteRexCall('block', 'send-key', '-b', overlayBlock, 'up');
      await capture(overlayBlock, '› New Worktree…');
      await remoteRexCall('block', 'send-key', '-b', overlayBlock, '--action=press', 'down', 'ctrl+r');
      const refreshedList = await capture(overlayBlock, '› Open Existing Branch…');
      assert.match(refreshedList, /Enter Select .*Ctrl\+R Refresh .*Esc Repos/);
      await remoteRexCall('block', 'send-key', '-b', overlayBlock, '--action=press', 'esc');
      await capture(overlayBlock, 'Esc Close');
      const styled = await remoteRexCall('block', 'capture', '-b', overlayBlock, '--format', 'vt', '--trim');
      const bold = styled
        .split('\x1b[1m')
        .slice(1)
        .map((span) => span.split('\x1b[0m')[0]);
      assert.ok(bold.some((span) => span.endsWith('Find a repository')));
      assert.ok(bold.some((span) => span.endsWith('Ctrl+R')));
      assert.ok(!bold.some((span) => span.includes('Refresh')));
      assert.match(styled, /48[;:]2[;:]/);
      await remoteRexCall('block', 'send-key', '-b', overlayBlock, '--action=press', 'esc');
      await waitFor(
        view,
        (current) =>
          current.windows.every((window) => window.layers.every((layer) => layer.layer_id !== overlay.layer_id)),
        'Expected Escape to close the workspace overlay',
      );

      const [sourceBlock] = source.initial_windows[0].block_ids;
      const sourceWindow = overlay.window_id;
      const {
        block_ids: [otherBlock],
      } = JSON.parse(await remoteRexCall('split', '-b', sourceBlock, '--cwd', root, '--focus=false', '--json'));
      await waitForCheckout(remoteRexCall, { session_id: source.session_id, block_id: otherBlock, path: root });
      const { result: branchOverlay } = await openLauncher(undefined, 'worktrees_open_branch', otherBlock);
      const [branchBlock] = branchOverlay.block_ids;
      const branchKeys = (...keys) => remoteRexCall('block', 'send-key', '-b', branchBlock, ...keys);
      await remoteRexCall('block', 'call', '-b', branchBlock, 'resize', '{"columns":130,"rows":24}');
      await branchKeys('up');
      await capture(branchBlock, 'Find a repository');
      await branchKeys(...'remote-demo');
      await capture(branchBlock, '› remote-demo');
      await branchKeys('enter');
      await capture(branchBlock, 'Choose an existing branch');
      await capture(branchBlock, 'Ctrl+Q Dismiss');
      await branchKeys('--action=press', 'ctrl+q');
      await waitFor(
        view,
        (current) =>
          current.windows.every((window) => window.layers.every((layer) => layer.layer_id !== branchOverlay.layer_id)),
        'Expected Ctrl+Q to close the branch shortcut overlay',
      );
      const ownerView = () => remoteRexCall('session', 'inspect', source.session_id, '--json').then(JSON.parse);
      async function assertMobileSelection(event, window, block) {
        assert.equal(event.action, 'session.select');
        assert.equal(event.session_id, source.session_id);
        assert.equal(event.block_id, block);
        assert.deepEqual(event.args, { session_id: source.session_id, window_id: window });
        const state = await ownerView();
        assert.equal(state.active_window_id, window);
        assert.equal(state.windows.find(({ window_id }) => window_id === window)?.focused_block_id, block);
      }
      for (const test of ['direct', 'relay', 'refused']) {
        const relayed = test !== 'direct';
        const refused = test === 'refused';
        let selection;
        const select = async (event) => {
          assert.equal(selection, undefined);
          selection = event;
          await assertMobileSelection(event, event.args.window_id, event.block_id);
          return refused ? { error: { code: 'refused', message: 'Remote Control is off' } } : { result: {} };
        };
        await withRexTestClient(
          remoteSocket,
          async (callMobile, nextReturn) => {
            await callMobile('session.attach', { session_id: source.session_id });
            const mobileKeymap = {
              actions: [{ name: 'session.select', args: { session_id: 'string', window_id: 'string?' } }],
            };
            await callMobile('client.keymap', mobileKeymap);
            const action = {
              action:
                test === 'direct'
                  ? 'worktrees_new_worktree'
                  : test === 'relay'
                    ? 'worktrees_open_branch'
                    : 'worktrees_menu',
              origin: 'palette',
              session_id: source.session_id,
              block_id: sourceBlock,
            };
            const { result: mobile, client_actions: mobileActions } = relayed
              ? await withRexTestClient(
                  socket,
                  async (callOrigin) => {
                    await callOrigin('client.keymap', mobileKeymap);
                    return callOrigin('client.action', {
                      ...action,
                      server: 'remote',
                      servers: [{ name: 'remote', id: 'remote' }],
                    });
                  },
                  (event) => {
                    assert.equal(event.server, 'remote');
                    assert.equal(event.method, 'client.action');
                    return callMobile(event.method, event.args);
                  },
                  'ios',
                  select,
                )
              : await callMobile('client.action', action);
            assert.equal(mobile.layer_id, undefined);
            const [mobileBlock] = mobile.block_ids;
            assert.notEqual(mobile.window_id, sourceWindow);
            await assertMobileSelection(selection, mobile.window_id, mobileBlock);
            assert.deepEqual(
              mobileActions,
              refused
                ? [{ action: 'session.select', args: { session_id: source.session_id, window_id: mobile.window_id } }]
                : [],
            );
            const size = test === 'relay' ? { columns: 100, rows: 18 } : { columns: 56, rows: 26 };
            await remoteRexCall('block', 'call', '-b', mobileBlock, 'resize', JSON.stringify(size));
            if (!refused) {
              await remoteRexCall('block', 'send-key', '-b', mobileBlock, 'up');
              await capture(mobileBlock, relayed ? 'Choose an existing branch' : 'Choose a base branch');
              await remoteRexCall('block', 'send-key', '-b', mobileBlock, '--action=press', 'esc');
            }
            await remoteRexCall('block', 'send-key', '-b', mobileBlock, 'up');
            await capture(mobileBlock, '› New Worktree…');
            await remoteRexCall('block', 'send-key', '-b', mobileBlock, '--action=press', 'esc');
            await capture(mobileBlock, 'Find a repository');
            await remoteRexCall('focus', '-s', source.session_id, otherBlock);
            await remoteRexCall('focus', '-s', source.session_id, mobileBlock);
            await Promise.all([
              remoteRexCall('block', 'send-key', '-b', mobileBlock, '--action=press', 'esc'),
              nextReturn().then(async (event) => {
                await assertMobileSelection(event, sourceWindow, sourceBlock);
                await callMobile('client.reply', { call_id: event.call_id, result: {} });
              }),
            ]);
            await waitFor(
              view,
              ({ windows }) => windows.length === 1 && windows[0].window_id === sourceWindow,
              'Expected Escape to close only the iOS launcher tab',
            );
          },
          undefined,
          'ios',
          relayed ? undefined : select,
        );
      }
      console.log('Rex palette shortcuts passed: repo choice in a desktop overlay and direct and relayed iOS tabs.');
      await remoteRexCall('block', 'close', otherBlock, '-s', source.session_id);

      const { result, client_actions } = await openLauncher({ overlay: false });
      const [block] = result.block_ids;
      assert.deepEqual(client_actions, [
        { action: 'session.select', args: { session_id: source.session_id, window_id: result.window_id } },
      ]);
      const placement = JSON.parse(await remoteRexCall('block', 'inspect', block, '--json'));
      assert.equal(placement.block.flavor, flavor);
      await call('block.method', {
        session_id: source.session_id,
        block_id: block,
        method: 'resize',
        args: { columns: 170, rows: 24 },
      });
      const send = (...keys) => remoteRexCall('block', 'send-key', '-b', block, ...keys);
      const screenWith = (text) => capture(block, text);
      function selectAfter(trigger, reply = { result: {} }) {
        return Promise.all([
          nextSelection().then(async ({ call_id, args }) => {
            await call('client.reply', { call_id, ...reply });
            return args;
          }),
          trigger(),
        ]);
      }
      const label = projects[0].label;
      await send('up');
      await screenWith('› New Worktree…');
      await send('--action=press', 'esc');
      await send('r', 'm', 't', 'd', 'm');
      await screenWith('› remote-demo');
      await send('enter');
      assert.ok((await screenWith(`${remoteBranch}   Uncommitted changes`)).startsWith(`${label}  ·  `));
      const beforeResume = (await sessions()).map(({ session_id }) => session_id);
      await send('down', 'down', 'down', 'enter');
      await screenWith(`Choose pane for ${remoteBranch}`);
      const expectedTab = { session_id: remoteOpened.session_id, window_id: remoteOpened.window_id };
      const [resumedTab] = await selectAfter(() => send('enter'));
      assert.deepEqual(resumedTab, expectedTab);
      const [detachedTab, detachedResume] = await selectAfter(() =>
        withRexTestClient(remoteSocket, (call) =>
          call('client.action', {
            action: 'worktrees_menu',
            args: {
              operation: 'block_resume',
              input: {
                path: remoteProject,
                checkout: remoteOpened.path,
                pane: { session_id: remoteOpened.session_id, block_id: remoteOpened.block_id },
                launcher_id: block,
              },
              ...identity,
            },
          }),
        ),
      );
      assert.deepEqual(detachedTab, expectedTab);
      assert.equal(detachedResume.result.block_id, remoteOpened.block_id);
      assert.deepEqual(
        (await sessions()).map(({ session_id }) => session_id),
        beforeResume,
      );

      await send('esc', 'enter');
      const bases = await screenWith('Choose a base branch');
      assert.ok(bases.includes('› main   Current branch'));
      assert.doesNotMatch(bases, /Uncommitted changes/);
      await send(...'release');
      await screenWith('› origin/release');
      await send('enter');
      await screenWith('New worktree from origin/release');
      await send(...blockBranch);
      await send('enter');
      await screenWith('Choose what to launch');
      const programs = (await remote('programs', {}, identity)).filter(({ installed }) => installed);
      const codexIndex = programs.findIndex(({ key }) => key === 'codex');
      assert.ok(codexIndex > 0);
      await send(...Array(codexIndex).fill('down'));
      await screenWith('› Codex');
      await send('enter');
      await screenWith('Initial prompt (optional)');
      const prompt = 'review fixture';
      await send(...Array.from(prompt, (char) => (char === ' ' ? 'space' : char)));
      await send('enter');
      await screenWith(`Create worktree for ${blockBranch}`);
      await screenWith(join(remoteWorktrees, projects[0].basename, 'smoke-block-created'));
      assert.equal(await git(remoteProject, 'branch', '--list', blockBranch), '');
      const [createdTab] = await selectAfter(
        async () => {
          await send('enter', 'enter');
          await screenWith('Opening checkout…');
        },
        {
          error: { code: 'conflict', message: 'Smoke test declined tab selection.' },
        },
      );
      assert.equal(
        (await sessions()).find((s) => s.session_id === createdTab.session_id)?.label,
        `${label} · ${blockBranch}`,
      );
      assert.ok(
        (await git(remoteProject, 'worktree', 'list', '--porcelain')).includes(`branch refs/heads/${blockBranch}\n`),
      );
      assert.equal(await git(remoteProject, 'rev-parse', blockBranch), await git(origin, 'rev-parse', 'release'));
      assert.notEqual(
        await git(remoteProject, 'rev-parse', blockBranch),
        await git(remoteProject, 'rev-parse', 'main'),
      );
      const launchedArgs = join(remoteWorktrees, projects[0].basename, 'smoke-block-created', '.smoke-agent-args');
      await waitFor(
        () => readFile(launchedArgs, 'utf8').catch(() => ''),
        (contents) => contents === `codex\n--no-daemon\n--\n${prompt}\n`,
        'Expected Rex to preserve the agent executable name and prompt argument',
      );
      const refreshed = await screenWith('Rex could not select its tab.');
      assert.ok(refreshed.includes('Choose a worktree') && refreshed.includes(blockBranch), refreshed);

      await send('esc', 'esc');
      await screenWith('› Current checkout');
      await send('enter');
      await screenWith('Choose a worktree');
      await send('down', 'down');
      const beforeOpen = await git(remoteProject, 'worktree', 'list', '--porcelain');
      await send('enter');
      await screenWith('Choose what to launch');
      await send('enter');
      await screenWith('Open main');
      const [existingTab] = await selectAfter(() => send('enter'));
      const baseBranch = base.replace(/^refs\/heads\//, '');
      assert.equal(
        (await sessions()).find((s) => s.session_id === existingTab.session_id)?.label,
        `${label} · ${baseBranch}`,
      );
      assert.equal(await git(remoteProject, 'worktree', 'list', '--porcelain'), beforeOpen);

      // A ref published after discovery requires a fetch from the block.
      await git(origin, 'branch', 'ready-to-open', 'release');
      await send('down', 'enter');
      const beforeFetch = await screenWith('Choose an existing branch');
      assert.doesNotMatch(beforeFetch, /ready-to-open/);
      await send('ctrl+r', ...'ready');
      await screenWith('› origin/ready-to-open');
      await send('enter');
      await screenWith('Choose what to launch');
      await screenWith('refs/remotes/origin/ready-to-open');
      await send('enter');
      const previewExisting = await screenWith('Create worktree for ready-to-open');
      const existingPath = join(remoteWorktrees, projects[0].basename, 'ready-to-open');
      assert.ok(previewExisting.includes(existingPath));
      await assert.rejects(access(existingPath), { code: 'ENOENT' });
      await selectAfter(() => send('enter'));
      assert.equal((await git(existingPath, 'symbolic-ref', '--short', 'HEAD')).trim(), 'ready-to-open');
      assert.equal(await git(existingPath, 'rev-parse', 'HEAD'), await git(origin, 'rev-parse', 'release'));

      for (let i = 0; i < 8; i++) {
        if ((await screenWith('Choose a worktree')).includes('› New Tab…')) break;
        await send('down');
      }
      await screenWith(`› New Tab…   ${remoteBranch}`);
      await send('enter');
      await screenWith('Choose what to launch');
      await send('enter');
      await screenWith(`Open ${remoteBranch}`);
      const [freshTab] = await selectAfter(() => send('enter'));
      assert.equal(freshTab.session_id, source.session_id);
      assert.notEqual(freshTab.window_id, source.initial_windows[0].window_id);

      await send('esc', 'esc', ...'/tmp/wlr-');
      await screenWith('› Use entered path');
      await screenWith('  remote-demo');
      await send('esc');
      await screenWith('Change Host…');

      await withRexTestClient(
        socket,
        async (callLocal, nextLocalSelection) => {
          const connected = [{ name: 'remote', id: 'remote' }];
          const context = {
            origin: 'key',
            server: 'remote',
            session_id: source.session_id,
            block_id: block,
            servers: connected,
          };
          const modeAfter = async (trigger, client, next, action) => {
            const [, request] = await Promise.all([
              trigger(),
              next(action).then(async (event) => {
                await client('client.reply', { call_id: event.call_id, result: {} });
                return event;
              }),
            ]);
            return request;
          };
          const enterMode = async (keys, client, next) => {
            await keys(...Array(8).fill('down'));
            return (await modeAfter(() => keys('enter'), client, next, 'client.mode.enter')).args.name;
          };
          const mode = await enterMode(send, call, nextSelection);
          await screenWith('› remote   Current host');
          const keymap = await callLocal('client.keymap', {
            actions: [
              { name: 'session.select', args: { session_id: 'string', window_id: 'string?' } },
              { name: 'client.mode.enter', args: { name: 'string' } },
              { name: 'client.mode.exit', args: {} },
            ],
          });
          const modeKey = (key, context) => {
            const binding = keymap.bindings.find((item) => item.mode === mode && item.keys[0] === key);
            assert.ok(binding);
            return callLocal('client.action', { ...context, action: binding.action, args: binding.args });
          };
          const canceled = await modeKey('esc', context);
          assert.deepEqual(canceled.client_actions, [{ action: 'client.mode.exit' }]);
          await screenWith('Find a repository');

          await enterMode(send, call, nextSelection);
          await modeAfter(() => send('--action=press', 'esc'), call, nextSelection, 'client.mode.exit');
          await screenWith('Find a repository');

          assert.equal(await enterMode(send, call, nextSelection), mode);
          await send('up');
          await screenWith('› This device');
          const switched = await modeKey('enter', context);
          const destination = switched.result;
          assert.deepEqual(switched.client_actions, [
            { action: 'client.mode.exit' },
            {
              action: 'session.select',
              args: { session_id: destination.session_id, window_id: destination.window_id },
            },
          ]);
          await waitFor(
            view,
            ({ windows }) => windows.every(({ window_id }) => window_id !== result.window_id),
            'Expected the old launcher tab to close after switching',
          );
          const [localBlock] = destination.block_ids;
          await rex('block', 'call', '-b', localBlock, 'resize', '{"columns":130,"rows":24}');
          const sendLocal = (...keys) => rex('block', 'send-key', '-b', localBlock, ...keys);
          const localScreen = (expected) =>
            waitFor(
              () => rex('block', 'capture', '-b', localBlock, '--trim'),
              (text) => text.includes(expected),
              `Expected ${expected} on the selected host`,
            );
          await sendLocal('d', 'e', 'm', 'o');
          await localScreen('› demo');
          await sendLocal('enter');
          await localScreen('Choose a worktree');
          await sendLocal('enter', 'enter');
          await localScreen('Branch name');
          await sendLocal(...'smoke/selected-host', 'enter', 'enter');
          const localPath = join(worktrees, basename(repository), 'smoke-selected-host');
          await localScreen(localPath);
          const [selection] = await Promise.all([
            nextLocalSelection().then(async ({ call_id, args }) => {
              await callLocal('client.reply', { call_id, result: {} });
              return args;
            }),
            sendLocal('--action=press', 'enter'),
          ]);
          assert.notEqual(selection.session_id, destination.session_id);
          assert.equal((await git(localPath, 'symbolic-ref', '--short', 'HEAD')).trim(), 'smoke/selected-host');
          assert.equal(await git(remoteProject, 'branch', '--list', 'smoke/selected-host'), '');
          await waitFor(
            () => rex('ls', '--json').then(JSON.parse),
            ({ sessions }) => sessions.every(({ session_id }) => session_id !== destination.session_id),
            'Expected the temporary host-switch session to close',
          );

          await callLocal('session.attach', { session_id: selection.session_id });
          const worktreeSession = await callLocal('session.view', { session_id: selection.session_id });
          const worktreeWindow = worktreeSession.windows.find(({ window_id }) => window_id === selection.window_id);
          await waitForCheckout(rex, { ...selection, block_id: worktreeWindow.focused_block_id, path: localPath });
          const { result: localLauncher } = await callLocal('client.action', {
            action: 'worktrees_menu',
            origin: 'palette',
            session_id: selection.session_id,
            servers: connected,
          });
          const [switchBack] = localLauncher.block_ids;
          const localKeys = (...keys) => rex('block', 'send-key', '-b', switchBack, ...keys);
          await rex('block', 'call', '-b', switchBack, 'resize', '{"columns":130,"rows":24}');
          const captureBack = (text) =>
            waitFor(
              () => rex('block', 'capture', '-b', switchBack, '--trim'),
              (screen) => screen.includes(text),
              `Expected ${text} in the local launcher`,
            );
          await localKeys('up');
          await captureBack('› New Worktree…');
          await localKeys('--action=press', 'esc');
          await captureBack('Change Host…');
          assert.equal(await enterMode(localKeys, callLocal, nextLocalSelection), mode);
          await captureBack('› This device   Current host');
          await localKeys('down');
          await captureBack('› remote');
          const localContext = { origin: 'key', session_id: selection.session_id, block_id: switchBack };
          const beforeSwitch = await sessions();
          const unavailable = await modeKey('enter', { ...localContext, servers: [] });
          assert.equal(unavailable.client_actions?.length ?? 0, 0);
          await captureBack('That Rex host is no longer connected.');
          assert.deepEqual(await sessions(), beforeSwitch);
          const returned = await modeKey('enter', { ...localContext, servers: connected });
          const remoteLauncher = returned.result;
          assert.deepEqual(returned.client_actions, [
            { action: 'client.mode.exit' },
            {
              action: 'session.select',
              args: { session_id: remoteLauncher.session_id, window_id: remoteLauncher.window_id },
            },
          ]);
          const [returnedBlock] = remoteLauncher.block_ids;
          await remoteRexCall('block', 'call', '-b', returnedBlock, 'resize', '{"columns":130,"rows":24}');
          await remoteRexCall('block', 'send-key', '-b', returnedBlock, 'up');
          await capture(returnedBlock, 'remote-demo');
          await remoteRexCall('block', 'send-key', '-b', returnedBlock, '--action=press', 'esc');
          await waitFor(
            sessions,
            (current) => current.every(({ session_id }) => session_id !== remoteLauncher.session_id),
            'Expected Escape to close the temporary remote session',
          );
        },
        (event) => {
          assert.equal(event.server, 'remote');
          return call(event.method, event.args);
        },
      );
    });
    console.log(
      'Rex block passed: desktop overlay, selected iOS tab, current repo by default, fuzzy search, same-host resume, selected base branch creation, unlinked checkouts, and connected host switching.',
    );
  }

  console.log(
    'Rex smoke passed: local CLI preview and creation, session reuse, explicit session target, and remote registration, discovery, identity check, creation and new tab.',
  );
} catch (error) {
  if (error === unsupportedRex && capture) throw new Error('Block capture requires Rex Server 1.1 with block support.');
  if (error !== unsupportedRex && error !== finishedCapture) throw error;
} finally {
  for (const server of servers.reverse()) {
    if (!server.pid || server.exitCode !== null || server.signalCode !== null) continue;
    const exited = once(server, 'exit');
    server.kill();
    const kill = setTimeout(() => server.kill('SIGKILL'), 5000);
    try {
      await exited;
    } finally {
      clearTimeout(kill);
    }
  }
  await rm(root, { recursive: true, force: true });
}
