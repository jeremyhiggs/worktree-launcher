import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { once } from 'node:events';
import { access, copyFile, mkdir, mkdtemp, realpath, rm, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, join } from 'node:path';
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
const project = join(root, 'demo');
const worktrees = join(root, 'worktrees');
const helper = join(root, 'worktree-launcher');
const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('REX_')));
env.HOME = join(root, 'home');
env.ZDOTDIR = env.HOME;
env.XDG_CONFIG_HOME = join(root, 'config');
env.XDG_DATA_HOME = join(root, 'data');
env.XDG_STATE_HOME = join(root, 'xdg-state');
const run = async (command, args, timeout = 30000) =>
  (await execute(command, args, { cwd: root, env, timeout })).stdout;
const rex = (...args) => run(binary, ['--autostart=false', '--server', endpoint, ...args]);
const git = (folder, ...args) => run('git', ['-C', folder, ...args]);
let server;
try {
  await clearGitEnvironment(env);
  await mkdir(env.HOME);
  await mkdir(worktrees);
  await run(join(repository, 'scripts/build-cli.sh'), ['--output', helper], 60000);
  await run('git', ['clone', '--quiet', '--no-hardlinks', repository, project]);
  const base = (await git(project, 'symbolic-ref', 'HEAD')).trim();
  const module = join(root, 'worktree_launcher.lua');
  await copyFile(join(repository, 'mods/rex-worktree-launcher/worktree_launcher.lua'), module);
  await writeFile(
    config,
    `dofile(${JSON.stringify(module)}){helper=${JSON.stringify(helper)}, worktree_root=${JSON.stringify(worktrees)}}\n`,
  );
  server = spawn(
    binary,
    [
      'server',
      'run',
      '--listen',
      endpoint,
      '--state-dir',
      join(root, 'state'),
      '--config',
      config,
      '--restore=false',
      '--log-level',
      'error',
    ],
    { env, cwd: root, stdio: 'inherit' },
  );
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
  assert.equal(JSON.parse(await rex('whoami', '--json')).endpoint, endpoint);
  const { actions } = JSON.parse(await rex('actions', '--json'));
  assert.deepEqual(
    actions
      .map(({ name }) => name)
      .filter((name) => name.startsWith('worktrees_'))
      .sort(),
    ['worktrees_create', 'worktrees_launch', 'worktrees_launch_panel', 'worktrees_new_tab', 'worktrees_open'],
  );

  const branch = 'smoke/launcher';
  const launch = async (action, ...args) =>
    JSON.parse(await rex('do', action, `checkout=${project}`, `branch=${branch}`, 'execute=shell', ...args, '--json'));
  const created = await launch('worktrees_create', `base=${base}`);
  assert.equal(created.path, join(worktrees, basename(repository), 'smoke-launcher'));
  assert.equal((await git(created.path, 'symbolic-ref', 'HEAD')).trim(), `refs/heads/${branch}`);
  assert.equal((await git(project, 'symbolic-ref', 'HEAD')).trim(), base);

  // Rex starts terminals asynchronously. Wait for the checkout to be visible to the reuse logic.
  const terminalDeadline = Date.now() + 10000;
  for (;;) {
    const process = JSON.parse(
      await rex(
        'api',
        'call',
        'com.superlogical.terminal.process',
        JSON.stringify({ session_id: created.session_id, block_id: created.block_id }),
      ),
    );
    if (process.foreground?.cwd === created.path) break;
    if (process.last_exit) throw new Error(`The first Rex terminal exited early: ${JSON.stringify(process.last_exit)}`);
    if (Date.now() >= terminalDeadline)
      throw new Error(
        `The first Rex terminal did not reach the worktree. Reported cwd: ${process.foreground?.cwd ?? 'none'}.`,
      );
    await delay(100);
  }
  const reopened = await launch('worktrees_open');
  assert.equal(reopened.path, created.path);
  assert.equal(reopened.session_id, created.session_id);
  assert.equal(reopened.reused_session, true);
  assert.notEqual(reopened.window_id, created.window_id);
  assert.notEqual(reopened.block_id, created.block_id);
  console.log('Rex smoke passed: registered actions, worktree creation, and session reuse with a fresh tab.');
} finally {
  if (server?.pid && server.exitCode === null && server.signalCode === null) {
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
