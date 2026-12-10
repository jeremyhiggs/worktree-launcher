import { execFile, spawn } from 'node:child_process';
import { once } from 'node:events';
import { copyFile, mkdir, mkdtemp, open, realpath, rm, stat, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseArgs, promisify } from 'node:util';
import { acquireCaptureDesktop, capturePalette, captureRexPicker, copyCaptureApp } from './peekaboo-capture.mjs';
import { clearGitEnvironment } from './sample-cli.mjs';

const { values } = parseArgs({
  options: {
    output: { type: 'string' },
    foreground: { type: 'boolean' },
    record: { type: 'boolean' },
    scene: { type: 'string', default: 'commands' },
    help: { type: 'boolean' },
  },
});
if (values.help) {
  console.log(
    'Usage: mise run screenshots:palette:rex -- [--scene commands|checkout|branch] [--output DIRECTORY] [--foreground] [--record]',
  );
  process.exit(0);
}
if (!['commands', 'checkout', 'branch'].includes(values.scene))
  throw new Error('Choose --scene commands, checkout or branch.');
if (values.scene !== 'commands' && values.record) throw new Error('--record is supported for the commands scene only.');
if (values.record && !values.foreground) throw new Error('--record requires --foreground for live capture.');
const repository = fileURLToPath(new URL('..', import.meta.url));
const output = resolve(values.output ?? join(repository, '.artifacts/screenshots/rex'));
const installed = '/Applications/Rex.app';
const rex = join(installed, 'Contents/Helpers/Rex Server.rex/Contents/MacOS/rex');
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
  Object.assign(env, {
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
  const request = async (...args) =>
    JSON.parse(await run(rex, ['--autostart=false', '--server', endpoint, ...args, '--json']));

  await clearGitEnvironment(env);
  await Promise.all([env.HOME, worktrees, join(root, 'runtime/rex')].map((path) => mkdir(path, { recursive: true })));
  await run(join(repository, 'scripts/build-cli.sh'), ['--output', helper], 120000);
  if (values.scene !== 'commands' || values.record) {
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
    await run('git', ['clone', '--quiet', '--no-hardlinks', '--single-branch', repository, project]);
  }
  await copyFile(join(repository, 'apps/rex/worktree_launcher.lua'), module);
  // The branch scene starts one step later in the real action. Preselect the
  // current checkout only in this disposable server; every later picker is native.
  const preselect =
    values.scene === 'branch'
      ? `
local native_pick = rex.ui.pick
rex.ui.pick = function(options)
  if options.title == "Worktree Launcher: Choose checkout" then
    for _, item in ipairs(options.items) do
      if item.id == "current" then return item.id end
    end
    error("The sample checkout was not offered")
  end
  return native_pick(options)
end
`
      : '';
  await writeFile(
    config,
    preselect +
      `dofile(${JSON.stringify(module)}){helper=${JSON.stringify(helper)}, project_root=${JSON.stringify(root)}, worktree_root=${JSON.stringify(worktrees)}}\n`,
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
  const session = (
    await run(rex, [
      '--autostart=false',
      '--server',
      endpoint,
      'new',
      'Sample API',
      '--cwd',
      project,
      '--shell=none',
      '--',
      '/bin/sh',
      '-c',
      'printf "Sample API workspace\\n"; exec /bin/sleep 120',
    ])
  ).trim();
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
  if (values.scene !== 'commands') {
    await captureRexPicker({
      scene: values.scene,
      app: desktop,
      root,
      output,
      foreground: values.foreground,
      open: () =>
        run(
          rex,
          [
            '--autostart=false',
            '--server',
            endpoint,
            '-C',
            client.client_id,
            '--timeout',
            '45s',
            'do',
            '-s',
            session,
            '--origin',
            'palette',
            'worktrees_create',
          ],
          50000,
        ),
    });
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
      open: () =>
        run(rex, ['--autostart=false', '--server', endpoint, '-C', client.client_id, 'do', 'client.palette.toggle']),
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
