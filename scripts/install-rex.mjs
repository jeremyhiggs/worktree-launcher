import { execFile } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { constants } from 'node:fs';
import { access, chmod, link, lstat, mkdir, mkdtemp, readFile, rename, rm, stat, writeFile } from 'node:fs/promises';
import { homedir, tmpdir } from 'node:os';
import { dirname, isAbsolute, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs, promisify } from 'node:util';

const execute = promisify(execFile);
const root = fileURLToPath(new URL('../', import.meta.url));
const firstLine = '-- BEGIN Worktree Launcher for Rex';
const lastLine = '-- END Worktree Launcher for Rex';
const actions = [
  'worktrees_launch',
  'worktrees_launch_panel',
  'worktrees_create',
  'worktrees_open',
  'worktrees_new_tab',
];
const settings = ['project-root', 'worktree-root', 'path'];

async function readRegular(path) {
  try {
    const entry = await lstat(path);
    if (!entry.isFile()) throw new Error(`Expected a regular file at ${path}`);
    return { bytes: await readFile(path), mode: entry.mode & 0o777 };
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
    return null;
  }
}

function registration(text) {
  const opening = /^-- BEGIN Worktree Launcher for Rex$/m;
  const closing = /^-- END Worktree Launcher for Rex$/m;
  const start = text.search(opening);
  const end = text.search(closing);
  if (start === -1 && end === -1) return { before: '', after: text, previous: null };
  if (start < 0 || end < start)
    throw new Error('The Worktree Launcher registration in init.lua has incomplete markers.');
  const comments = text.slice(start, end).split('\n');
  const options = /^-- Settings: (\{.*\})$/.exec(comments[1]);
  const after = text.slice(end + lastLine.length);
  if (!options || !after.startsWith('\n') || opening.test(after) || closing.test(after))
    throw new Error('The Worktree Launcher registration in init.lua has unexpected content.');
  return { before: text.slice(0, start), after: after.slice(1), previous: JSON.parse(options[1]) };
}

// Rex runs Lua 5.1. Long strings carry paths and JSON without Lua escapes.
function luaString(value) {
  let delimiter = '=';
  while (value.includes(`]${delimiter}]`)) delimiter += '=';
  return `[${delimiter}[${value}]${delimiter}]`;
}

async function rexCommand(binary, args) {
  const { stdout } = await execute(binary, ['--autostart=false', ...args], { timeout: 15000 });
  return stdout.trim() ? JSON.parse(stdout) : null;
}

async function runningRex(explicit) {
  let binary = explicit ?? 'rex';
  let server;
  try {
    server = await rexCommand(binary, ['whoami', '--json']);
  } catch (error) {
    if (explicit || process.platform !== 'darwin' || error.code !== 'ENOENT') throw error;
    binary = join(
      homedir(),
      'Library/Application Support/com.superlogical.rex/RexServer/Versions/Current/Rex Server.app/Contents/MacOS/rex',
    );
    server = await rexCommand(binary, ['whoami', '--json']);
  }
  if (server?.principal?.kind !== 'peer' || !server.endpoint?.startsWith('unix:///'))
    throw new Error('Run the installer on the machine hosting your local Rex server.');
  return { binary, call: (args) => rexCommand(binary, ['--server', server.endpoint, ...args]) };
}

async function installBundle(configDir, module, helper, panel, metadata) {
  const digest = createHash('sha256')
    .update(module)
    .update(helper)
    .update(panel ?? '')
    .update(metadata ?? '')
    .digest('hex')
    .slice(0, 24);
  const storage = join(configDir, 'worktree-launcher');
  const bundle = join(storage, digest);
  const modulePath = join(bundle, 'worktree_launcher.lua');
  const appBundle = join(bundle, 'Worktree Launcher.app');
  const contents = join(appBundle, 'Contents');
  const executableDir = metadata ? join(contents, 'MacOS') : bundle;
  const helperPath = join(executableDir, 'herdr-worktree-launcher');
  const panelPath = panel ? join(executableDir, 'WorktreeLauncherPanel') : undefined;
  const directories = metadata ? [storage, bundle, appBundle, contents, executableDir] : [storage, bundle];
  for (const directory of directories) {
    await mkdir(directory, { mode: 0o700 }).catch((error) => {
      if (error.code !== 'EEXIST') throw error;
    });
    if (!(await lstat(directory)).isDirectory()) throw new Error(`Expected a directory at ${directory}`);
  }
  const files = [
    [modulePath, module, 0o600],
    [helperPath, helper, 0o700],
  ];
  if (metadata) files.push([join(contents, 'Info.plist'), metadata, 0o600]);
  if (panelPath) files.push([panelPath, panel, 0o700]);
  for (const [target, bytes, mode] of files) {
    const existing = await readRegular(target);
    if (existing === null) await writeFile(target, bytes, { flag: 'wx', mode });
    else if (!existing.bytes.equals(bytes))
      throw new Error(`An installed launcher file differs from its bundle at ${target}`);
  }
  await access(helperPath, constants.X_OK);
  if (panelPath) await access(panelPath, constants.X_OK);
  return { modulePath, helperPath, panelApp: panelPath ? appBundle : undefined };
}

async function buildBundle(configDir, prebuilt) {
  const source = join(root, 'mods/rex-worktree-launcher');
  const mac = process.platform === 'darwin';
  const build = await mkdtemp(join(tmpdir(), 'worktree-launcher-rex-'));
  try {
    const binary = prebuilt ? resolve(prebuilt) : join(build, 'herdr-worktree-launcher');
    if (!prebuilt) {
      const args = mac ? [] : ['--rex-graphical'];
      await execute(join(root, 'scripts/build-cli.sh'), [...args, '--output', binary], { cwd: root });
    }
    await access(binary, constants.X_OK);
    let panel = null;
    let metadata = null;
    if (mac) {
      const sdk = 'macosx';
      const { stdout } = await execute('xcrun', ['--sdk', sdk, '--show-sdk-version']);
      if (!(Number.parseInt(stdout, 10) >= 26))
        throw new Error(
          'Building the SwiftUI panel requires Xcode or Command Line Tools with the macOS 26 SDK or later.',
        );
      const arch = process.arch === 'x64' ? 'x86_64' : process.arch;
      const executable = join(build, 'WorktreeLauncherPanel');
      const files = ['WorktreeLauncherApp.swift', 'LauncherPanel.swift', 'RexBackend.swift'].map((file) =>
        join(source, 'macos', file),
      );
      await execute('xcrun', [
        '--sdk',
        sdk,
        'swiftc',
        '-swift-version',
        '6',
        '-O',
        '-target',
        `${arch}-apple-macos15.0`,
        '-o',
        executable,
        ...files,
      ]);
      [panel, metadata] = await Promise.all([readFile(executable), readFile(join(source, 'Info.plist'))]);
    }
    const [module, helper] = await Promise.all([readFile(join(source, 'worktree_launcher.lua')), readFile(binary)]);
    return await installBundle(configDir, module, helper, panel, metadata);
  } finally {
    await rm(build, { force: true, recursive: true });
  }
}

function verifyActions(config) {
  for (const name of actions) {
    if (config?.actions?.filter((action) => action.name === name).length !== 1)
      throw new Error(`Rex did not register exactly one ${name} action.`);
  }
}

async function verifySnapshot(path, expected) {
  const current = await readRegular(path);
  if (expected === null ? current !== null : !current?.bytes.equals(expected.bytes) || current.mode !== expected.mode)
    throw new Error('Rex init.lua changed while installing. The current file was preserved.');
}

async function activate(rex, configPath, original, contents) {
  if (original?.bytes.equals(contents)) {
    await rex(['config', 'reload', '--json']);
    verifyActions(await rex(['actions', '--json']));
    return;
  }
  const draft = join(dirname(configPath), `.worktree-launcher-${randomUUID()}.lua`);
  const mode = original?.mode ?? 0o600;
  try {
    await writeFile(draft, contents, { flag: 'wx', mode });
    await chmod(draft, mode);
    const checked = await rex(['config', 'check', draft, '--json']);
    verifyActions(checked);
    if (checked.diagnostics?.some((item) => actions.includes(item.action)))
      throw new Error('Rex reported an action conflict while checking the launcher.');
    await verifySnapshot(configPath, original);
    if (original) await rename(draft, configPath);
    else await link(draft, configPath);
    try {
      await rex(['config', 'reload', '--json']);
      verifyActions(await rex(['actions', '--json']));
    } catch (error) {
      await verifySnapshot(configPath, { bytes: contents, mode });
      if (original) {
        await writeFile(draft, original.bytes, { flag: 'wx', mode });
        await chmod(draft, mode);
        await rename(draft, configPath);
      } else {
        await rm(configPath);
      }
      await rex(['config', 'reload', '--json']);
      throw error;
    }
  } finally {
    await rm(draft, { force: true });
  }
}

async function main() {
  const { values } = parseArgs({
    options: {
      'project-root': { type: 'string' },
      'worktree-root': { type: 'string' },
      path: { type: 'string' },
      rex: { type: 'string' },
      binary: { type: 'string' },
      help: { type: 'boolean' },
    },
  });
  if (values.help) {
    console.log(
      'Usage: pnpm run install:rex [--project-root DIR] [--worktree-root DIR] [--path DIRECTORIES] [--rex FILE] [--binary FILE]',
    );
    return;
  }
  const { binary: rexBinary, call: rex } = await runningRex(values.rex);
  const current = await rex(['config', 'check', '--json']);
  const configPath = current?.path;
  if (!configPath || !isAbsolute(configPath)) throw new Error('Rex did not report an absolute config path.');
  const original = await readRegular(configPath);
  const text = original?.bytes.toString('utf8') ?? '';
  if (original && !original.bytes.equals(Buffer.from(text))) throw new Error('Rex init.lua must contain valid UTF-8.');
  const { before, after, previous } = registration(text);
  if (previous === null && current.actions?.some(({ name }) => actions.includes(name)))
    throw new Error(
      'Rex already loads a manually registered Worktree Launcher. Remove that registration before installing.',
    );
  const options = { ...previous };
  delete options.panel;
  for (const setting of settings) {
    const value = values[setting];
    if (value === undefined) continue;
    if (!value || /\p{Cc}/u.test(value)) throw new Error(`Invalid --${setting} value.`);
    if (setting !== 'path') {
      if (!isAbsolute(value) || !(await stat(value)).isDirectory())
        throw new Error(`Supply --${setting} with an existing absolute directory.`);
      await access(value, constants.R_OK | constants.X_OK);
    }
    options[setting.replace('-', '_')] = value;
  }
  const configDir = dirname(configPath);
  await mkdir(configDir, { recursive: true, mode: 0o700 });
  const { modulePath, helperPath, panelApp } = await buildBundle(configDir, values.binary);
  const luaOptions = { ...options, helper: helperPath, panel_app: panelApp, rex: rexBinary, panel: 'graphical' };
  const install = [
    firstLine,
    `-- Settings: ${JSON.stringify(options)}`,
    'do',
    `  dofile(${luaString(modulePath)})(rex.json.decode(${luaString(JSON.stringify(luaOptions))}))`,
    'end',
    lastLine,
    '',
  ].join('\n');
  await activate(rex, configPath, original, Buffer.from(before + install + after));
  console.log('Installed Worktree Launcher for Rex. Open the command palette and search for Worktree Launcher.');
}

try {
  await main();
} catch (error) {
  console.error(error.stderr?.trim() || error.stdout?.trim() || error.message);
  process.exitCode = 1;
}
