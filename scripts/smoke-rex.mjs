import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { once } from 'node:events';
import { access, copyFile, mkdir, mkdtemp, readFile, realpath, rm, symlink, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, isAbsolute, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { promisify } from 'node:util';
import { clearGitEnvironment } from './sample-cli.mjs';

const execute = promisify(execFile);
const repository = fileURLToPath(new URL('..', import.meta.url));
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
const remoteProjects = join(root, 'remote-projects');
const remoteProject = join(remoteProjects, 'remote-demo');
const remoteWorktrees = join(root, 'remote-worktrees');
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
const run = async (command, args, timeout = 30000) =>
  (await execute(command, args, { cwd: root, env, timeout })).stdout;
const rex = (...args) => run(binary, ['--autostart=false', '--server', endpoint, ...args]);
const remoteRexCall = (...args) => run(binary, ['--autostart=false', '--server', remoteEndpoint, ...args]);
const git = (folder, ...args) => run('git', ['-C', folder, ...args]);
const servers = [];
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
  await clearGitEnvironment(env);
  await mkdir(env.HOME);
  await mkdir(worktrees);
  await mkdir(remoteWorktrees);
  await mkdir(remoteProjects);
  if (isAbsolute(binary)) {
    await mkdir(bin);
    await symlink(binary, join(bin, 'rex'));
    env.PATH = `${bin}:${env.PATH}`;
  }
  await run(join(repository, 'scripts/build-cli.sh'), ['--output', helper], 60000);
  await run('git', ['clone', '--quiet', '--no-hardlinks', repository, project]);
  await run('git', ['clone', '--quiet', '--no-hardlinks', repository, remoteProject]);
  const base = (await git(project, 'symbolic-ref', 'HEAD')).trim();
  const module = join(root, 'worktree_launcher.lua');
  await copyFile(join(repository, 'apps/rex/worktree_launcher.lua'), module);
  await writeFile(
    config,
    `rex.host{label="remote", endpoint=${JSON.stringify(remoteEndpoint)}}\ndofile(${JSON.stringify(module)}){helper=${JSON.stringify(helper)}, worktree_root=${JSON.stringify(worktrees)}}\n`,
  );
  await mkdir(join(root, 'remote-config', 'rex'), { recursive: true });
  await writeFile(remoteConfig, '-- disposable headless server\n');
  const remoteEnv = {
    ...env,
    HOME: join(root, 'remote-home'),
    XDG_CONFIG_HOME: join(root, 'remote-config'),
    XDG_CACHE_HOME: join(root, 'remote-cache'),
    XDG_STATE_HOME: join(root, 'remote-xdg-state'),
    XDG_DATA_HOME: join(root, 'remote-data'),
  };
  remoteEnv.ZDOTDIR = remoteEnv.HOME;
  await mkdir(remoteEnv.HOME);
  // Model a real worktree creation that exceeds Rex's ten-second relay limit.
  const remoteBin = join(root, 'remote-bin');
  const realWt = (await run('sh', ['-c', 'command -v wt'])).trim();
  await mkdir(remoteBin);
  await writeFile(join(remoteBin, 'wt'), `#!/bin/sh\nsleep 11\nexec ${JSON.stringify(realWt)} "$@"\n`, { mode: 0o700 });
  remoteEnv.PATH = `${remoteBin}:${env.PATH}`;
  await startServer(remoteConfig, remoteEndpoint, remoteSocket, join(root, 'remote-state'), remoteEnv);
  // Pin the installer to the disposable remote server, not the live Rex socket.
  const installerBin = join(root, 'remote-installer-bin');
  await mkdir(installerBin);
  const remoteRex = join(installerBin, 'rex');
  const realRex = isAbsolute(binary) ? binary : (await run('sh', ['-c', 'command -v rex'])).trim();
  await writeFile(
    remoteRex,
    `#!/bin/sh\nexec ${JSON.stringify(realRex)} --server ${JSON.stringify(remoteEndpoint)} "$@"\n`,
    { mode: 0o700 },
  );
  const remoteConfigCheck = await execute(remoteRex, ['config', 'check', '--json'], { env: remoteEnv, cwd: root });
  assert.equal(JSON.parse(remoteConfigCheck.stdout).path, remoteConfig);
  const { stdout: registered } = await execute(
    helper,
    ['register', 'rex-server', '--project-root', remoteProjects, '--worktree-root', remoteWorktrees],
    {
      env: { ...remoteEnv, PATH: `${installerBin}:${remoteEnv.PATH}` },
      cwd: root,
      timeout: 30000,
    },
  );
  assert.match(registered, /Git: available/);
  assert.match(registered, /Worktrunk \(wt\): available/);
  // The worker must use the installed binary path. It must still work without the installer's `PATH`.
  const registration = await readFile(remoteConfig, 'utf8');
  assert.ok(registration.includes(remoteRex));
  assert.match(registration, /"headless":true/);
  assert.doesNotMatch(registration, /"panel_app":|"panel":/);
  await execute(helper, ['register', 'rex-server'], {
    env: { ...remoteEnv, PATH: `${installerBin}:${remoteEnv.PATH}` },
    cwd: root,
    timeout: 30000,
  });
  assert.equal(await readFile(remoteConfig, 'utf8'), registration);
  await startServer(config, endpoint, socket, join(root, 'state'), env);
  assert.equal(JSON.parse(await rex('whoami', '--json')).endpoint, endpoint);
  const { actions } = JSON.parse(await rex('actions', '--json'));
  assert.deepEqual(
    actions
      .map(({ name }) => name)
      .filter((name) => name.startsWith('worktrees_'))
      .sort(),
    [
      'worktrees_backend',
      'worktrees_create',
      'worktrees_launch',
      'worktrees_launch_panel',
      'worktrees_new_tab',
      'worktrees_open',
    ],
  );

  // Exercise the same backend method sent by rex.server(label).call in the palette.
  const remote = async (operation, input, identity = {}) =>
    JSON.parse(
      await remoteRexCall(
        'api',
        'call',
        'client.action',
        JSON.stringify({ action: 'worktrees_backend', args: { operation, input, ...identity } }),
      ),
    ).result;
  const capabilities = await remote('capabilities');
  assert.equal(capabilities.protocol, 1);
  assert.equal(capabilities.browse, true);
  assert.equal(capabilities.git, true);
  assert.equal(capabilities.worktrunk, true);
  assert.equal(capabilities.async_launch, true);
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
  const remoteBranch = 'smoke/remote-launcher';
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
  console.log(
    'Rex smoke passed: local CLI preview and creation, session reuse, explicit session target, and headless remote installation, discovery, identity check, creation and new tab.',
  );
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
