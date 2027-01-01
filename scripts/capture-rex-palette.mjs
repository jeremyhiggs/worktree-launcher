import assert from 'node:assert/strict';
import { execFile, spawn } from 'node:child_process';
import { once } from 'node:events';
import { copyFile, mkdir, mkdtemp, open, realpath, rm, stat, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseArgs, promisify } from 'node:util';
import { findFFmpeg, waitFor } from '../skills/rex-block-capture/scripts/record-rex-viewport.mjs';
import { acquireCaptureDesktop, captureNativeBlock, capturePalette, copyCaptureApp } from './peekaboo-capture.mjs';
import { clearGitEnvironment, goCacheEnvironment } from './sample-cli.mjs';

const { values } = parseArgs({
  options: {
    output: { type: 'string' },
    foreground: { type: 'boolean' },
    record: { type: 'boolean' },
    block: { type: 'boolean' },
    help: { type: 'boolean' },
  },
});
if (values.help) {
  console.log('Usage: mise run screenshots:palette:rex -- [--output DIRECTORY] [--foreground] [--record]');
  console.log('       mise run capture:rex:native -- [--output DIRECTORY]');
  process.exit(0);
}
if (values.record && !values.foreground) throw new Error('--record requires --foreground for live capture.');
if (values.block && !values.record) throw new Error('--block requires --foreground and --record.');
const repository = fileURLToPath(new URL('..', import.meta.url));
const output = resolve(
  values.output ?? join(repository, values.block ? 'dist/rex-block-capture' : '.artifacts/screenshots/rex'),
);
const installed = '/Applications/Rex.app';
const rex = values.block ? 'rex' : join(installed, 'Contents/Helpers/Rex Server.rex/Contents/MacOS/rex');
const execute = promisify(execFile);

async function stop(child) {
  if (!child?.pid || child.exitCode !== null || child.signalCode !== null) return;
  const closed = once(child, 'exit');
  child.kill('SIGTERM');
  const timeout = setTimeout(() => child.kill('SIGKILL'), 3000);
  try {
    await closed;
  } finally {
    clearTimeout(timeout);
  }
}

const { release, canType } = await acquireCaptureDesktop();
let root;
let server;
let desktop;
let saved = false;
try {
  const ffmpeg = values.block ? findFFmpeg() : undefined;
  root = await realpath(await mkdtemp('/private/tmp/wlrui-'));
  const app = join(root, 'Rex Capture Demo.app');
  const socket = join(root, 'runtime/rex/server.sock');
  const endpoint = pathToFileURL(socket).href.replace(/^file:/, 'unix:');
  const config = join(root, 'init.lua');
  const profile = join(root, 'desktop.sb');
  const project = join(root, 'sample-api');
  const helper = join(root, 'worktree-launcher');
  const module = join(root, 'worktree_launcher.lua');
  const worktrees = join(root, 'worktrees');
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('REX_')));
  Object.assign(env, await goCacheEnvironment(), {
    HOME: join(root, 'home'),
    CFFIXED_USER_HOME: join(root, 'home'),
    ZDOTDIR: join(root, 'home'),
    TMPDIR: root,
    XDG_CONFIG_HOME: join(root, 'config'),
    XDG_DATA_HOME: join(root, 'data'),
    XDG_STATE_HOME: join(root, 'state'),
    XDG_CACHE_HOME: join(root, 'cache'),
    XDG_RUNTIME_DIR: join(root, 'runtime'),
  });
  const run = async (binary, args, timeout = 15000) =>
    (await execute(binary, args, { cwd: root, env, timeout })).stdout;
  const rexctl = (...args) => run(rex, ['--autostart=false', '--server', endpoint, ...args]);
  const request = async (...args) => JSON.parse(await rexctl(...args, '--json'));

  await clearGitEnvironment(env);
  await Promise.all([env.HOME, worktrees, join(root, 'runtime/rex')].map((path) => mkdir(path, { recursive: true })));
  await run(join(repository, 'scripts/build-cli.sh'), ['--output', helper], 120000);
  if (values.record) {
    await mkdir(project);
    await run('git', ['-C', project, 'init', '-b', 'main']);
    await run('git', [
      '-C',
      project,
      '-c',
      'user.name=Sample',
      '-c',
      'user.email=sample@example.invalid',
      '-c',
      'commit.gpgsign=false',
      'commit',
      '--allow-empty',
      '-m',
      'Initial commit',
    ]);
  } else {
    await run('git', ['clone', '--quiet', '--no-local', '--depth=1', '--single-branch', repository, project]);
  }
  await copyFile(join(repository, 'apps/rex/rex/worktree_launcher/actions.lua'), module);
  await copyFile(join(repository, 'apps/rex/rex/worktree_launcher/block.lua'), join(root, 'workspace_block.lua'));
  await writeFile(
    config,
    `dofile(${JSON.stringify(module)}){helper=${JSON.stringify(helper)}, project_root=${JSON.stringify(root)}, worktree_root=${JSON.stringify(worktrees)}, workspace_module="workspace_block"}\n`,
  );

  const appBinary = await copyCaptureApp(installed, app, 'org.worktree-launcher.rex-demo', values.foreground);

  // Rex.app resolves its default socket through XDG_RUNTIME_DIR. Only permit Unix
  // connections inside the fixture and prevent it from launching any server job.
  await writeFile(
    profile,
    [
      '(version 1)',
      '(allow default)',
      '(deny network-outbound)',
      `(allow network-outbound (remote unix-socket (subpath ${JSON.stringify(root)})))`,
      '(deny process-exec (literal "/bin/launchctl"))',
      `(deny file-write* (subpath ${JSON.stringify(homedir())}))`,
      '',
    ].join('\n'),
  );

  async function launch(binary, args, logName) {
    const log = await open(join(root, logName), 'a');
    try {
      const child = spawn(binary, args, { cwd: root, env, stdio: ['ignore', log.fd, log.fd] });
      await once(child, 'spawn');
      return child;
    } finally {
      await log.close();
    }
  }

  server = await launch(
    rex,
    [
      'server',
      'run',
      '--listen',
      endpoint,
      '--state-dir',
      join(root, 'server-state'),
      '--config',
      config,
      '--restore=false',
    ],
    'server.log',
  );
  const deadline = Date.now() + 10000;
  while (!(await stat(socket).catch(() => null))?.isSocket()) {
    if (Date.now() >= deadline || server.exitCode !== null) throw new Error('The disposable Rex socket did not open.');
    await delay(100);
  }
  const identity = await request('whoami');
  if (identity.pid !== server.pid || identity.endpoint !== endpoint)
    throw new Error('Rex server identity did not match.');

  // The private server is already up before the app starts and holds only this sample session.
  const checkout = values.block ? join(worktrees, 'review') : project;
  if (values.block) {
    const origin = join(root, 'origin.git');
    await run('git', ['clone', '--bare', project, origin]);
    await run('git', ['-C', origin, 'branch', 'pagination']);
    await run('git', ['-C', project, 'remote', 'add', 'origin', origin]);
    await run('git', ['-C', project, 'worktree', 'add', '-b', 'review/health-check', checkout]);
    await writeFile(join(checkout, 'review.md'), 'Review the health check.');
  }
  const source = JSON.parse(
    await rexctl(
      'new',
      'Sample API',
      '--cwd',
      checkout,
      '--shell=none',
      '--json',
      '--',
      '/bin/sh',
      '-c',
      'printf "Sample API workspace\\n"; exec /bin/sleep 120',
    ),
  );
  desktop = await launch(
    '/usr/bin/sandbox-exec',
    [
      '-f',
      profile,
      appBinary,
      '-NSQuitAlwaysKeepsWindows',
      'NO',
      '-ApplePersistenceIgnoreState',
      'YES',
      '-rex.client.remoteControl',
      'YES',
    ],
    'app.log',
  );
  const clientDeadline = Date.now() + 15000;
  let client;
  while (!client) {
    const { clients } = await request('client', 'ls');
    client = clients.find(
      (client) => client.principal?.pid === desktop.pid && (client.info?.kind ?? client.kind) === 'app',
    );
    if (client) break;
    if (Date.now() >= clientDeadline || desktop.exitCode !== null) {
      await writeFile(join(root, 'clients.json'), JSON.stringify(clients, null, 2));
      throw new Error('The disposable Rex app did not connect to its own server.');
    }
    await delay(200);
  }
  if (values.block) {
    await waitFor(
      async () =>
        (await request('block', 'types')).creators.some(({ flavors }) =>
          flavors.some(({ flavor }) => flavor === 'com.jeremyhiggs.worktrees.launcher'),
        ),
      'the launcher block plugin',
    );
    const session = source.session_id;
    const {
      window_id: originWindow,
      block_ids: [origin],
    } = source.initial_windows[0];
    const view = () => request('session', 'inspect', session);
    await rexctl('-C', client.client_id, 'do', 'session.select', `session_id=${session}`, `window_id=${originWindow}`);
    await captureNativeBlock({
      app: desktop,
      root,
      output,
      ffmpeg,
      drive: async (still) => {
        const opened = await waitFor(async () => {
          const state = await view();
          return state.windows[0].layers.some((layer) => layer.kind === 'floating') && state;
        }, 'the launcher overlay');
        assert.equal(opened.active_window_id, originWindow);
        const block = opened.windows[0].focused_block_id;
        assert.notEqual(block, origin);
        const scope = ['-s', session, '-b', block];
        const key = (...keys) => rexctl('send-key', ...scope, '--action=press', ...keys);
        const shown = (text) => waitFor(async () => (await rexctl('capture', ...scope, '--trim')).includes(text), text);
        await key('up');
        await shown('Choose a worktree');
        await delay(750);
        await key('esc');
        await shown('Find a repository');
        for (const letter of 'smp') {
          await key(letter);
          await delay(150);
        }
        await shown('› sample-api');
        await still('launcher');
        await key('enter');
        await shown('Choose a worktree');
        await shown('Ctrl+R Refresh');
        await delay(750);
        await still('worktrees');
        await key('down', 'ctrl+r');
        await shown('› Open Existing Branch…');
        await delay(500);
        await key('enter');
        await shown('Ctrl+R Fetch from origin');
        await delay(750);
        await key('ctrl+r');
        await shown('› origin/pagination');
        await delay(750);
        await still('fetch');
        await key('enter');
        await shown('refs/remotes/origin/pagination');
        await delay(750);
        await still('programs');
        await key('enter');
        await shown('Create worktree for pagination');
        await delay(750);
        await still('preview');
        await key('esc', 'esc', 'esc');
        await shown('Choose a worktree');
        await key('down', 'down', 'down');
        await shown('› review/health-check');
        await shown('Enter Resume pane');
        await delay(750);
        await shown('Ctrl+Q Dismiss');
        await still('resume');
        await key('ctrl+q');
        const restored = await waitFor(async () => {
          const state = await view();
          return state.windows[0].focused_block_id === origin && state;
        }, 'the original linked pane');
        assert.equal(restored.active_window_id, originWindow);
        assert.equal(restored.windows.length, 1);
        assert.equal(restored.windows[0].focused_block_id, origin);
        assert.ok(restored.windows[0].layers.every((layer) => layer.kind !== 'floating'));
      },
    });
    await rexctl('kill', session);
    assert.ok((await request('ls')).sessions.every(({ session_id }) => session_id !== session));
    console.log(`Native Rex captures: ${output}`);
  } else {
    await capturePalette({
      app: desktop,
      root,
      output,
      name: 'rex-command-palette',
      foreground: values.foreground,
      record: values.record,
      canType,
      dialog: true,
      entries: [/^Worktree Launcher(?:…|\.{3})(?:\s+\(.*\))?$/i],
      open: () => rexctl('-C', client.client_id, 'do', 'client.palette.toggle'),
    });
  }
  saved = true;
} catch (error) {
  if (root) console.error(`Rex capture fixture and logs: ${root}`);
  throw error;
} finally {
  try {
    await stop(desktop);
    await stop(server);
    if (saved) await rm(root, { recursive: true, force: true });
  } finally {
    await release();
  }
}
