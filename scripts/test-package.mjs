import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { constants } from 'node:fs';
import { createHash } from 'node:crypto';
import { access, mkdir, mkdtemp, readFile, realpath, rename, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const repository = resolve(import.meta.dirname, '..');
if (process.argv.length > 3) throw new Error('Usage: mise run test:package -- [DIRECTORY]');
const packages = resolve(process.argv[2] ?? join(repository, 'dist/packages'));
const arch = { arm64: 'arm64', x64: 'amd64' }[process.arch];
assert.ok(arch && ['darwin', 'linux'].includes(process.platform), 'Unsupported package platform');
const name = `worktree-launcher-${process.platform}-${arch}`;
const archive = `${name}.tar.gz`;
const [digest, filename, ...rest] = (await readFile(join(packages, 'SHA256SUMS'), 'utf8')).trim().split(/\s+/);
assert.equal(filename, archive);
assert.equal(rest.length, 0);
assert.equal(
  createHash('sha256')
    .update(await readFile(join(packages, archive)))
    .digest('hex'),
  digest,
  'Package checksum mismatch',
);
let cli;
const root = await mkdtemp(join(tmpdir(), 'worktree-launcher-package-install-'));
const bin = join(root, 'bin');
const config = join(root, 'rex', 'init.lua');
const home = join(root, 'home');
const app = join(root, 'herdr');
const env = {
  ...process.env,
  HOME: home,
  PATH: `${bin}:${process.env.PATH}`,
  HERDR_APP_HOME: app,
  WL_CONFIG: config,
};
const run = (target, args = [], extra = {}) =>
  execute(cli, ['register', target, ...args], { cwd: root, env: { ...env, ...extra }, timeout: 30000 });
const actions = [
  'worktrees_launch',
  'worktrees_launch_panel',
  'worktrees_create',
  'worktrees_open',
  'worktrees_new_tab',
  'worktrees_backend',
];
try {
  await execute('tar', ['-xzf', join(packages, archive), '-C', root]);
  cli = await realpath(join(root, name, 'worktree-launcher'));
  const panel =
    process.platform === 'darwin'
      ? join(root, name, 'libexec/Worktree Launcher.app')
      : join(root, name, 'libexec/WorktreeLauncherPanel');
  if (process.platform === 'darwin') {
    await execute('codesign', ['--verify', '--strict', cli]);
    await execute('codesign', ['--verify', '--strict', panel]);
    await access(join(panel, 'Contents/MacOS/WorktreeLauncherPanel'), constants.X_OK);
  } else {
    await access(panel, constants.X_OK);
  }
  const emptyPath = { ...process.env, PATH: join(root, 'empty') };
  const help = (await execute(cli, ['--help'], { env: emptyPath })).stdout;
  const setup = (await execute(cli, ['register', '--help'], { env: emptyPath })).stdout;
  assert.equal((await execute(cli, ['register'], { env: emptyPath })).stdout, setup);
  for (const target of ['herdr', 'rex', 'rex-server']) {
    assert.ok(setup.includes(`mise x -- worktree-launcher register ${target}`));
    assert.ok(help.includes(`mise x -- worktree-launcher register ${target}`));
  }
  assert.match(setup, /command palette/);
  assert.match(setup, /Worktrunk/);
  assert.match((await execute(cli, ['--skill'], { env: emptyPath })).stdout, /Set up a remote Rex host/);
  for (const target of ['herdr', 'rex', 'rex-server'])
    await execute(cli, ['register', target, '--help'], { env: emptyPath });
  const { version } = JSON.parse(await readFile(join(repository, 'package.json'), 'utf8'));
  assert.equal((await execute(cli, ['--version'], { env: emptyPath })).stdout.trim(), `worktree-launcher ${version}`);
  await Promise.all([bin, home, join(root, 'rex'), app].map((dir) => mkdir(dir)));
  await writeFile(
    join(bin, 'herdr-app'),
    `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
if(args[0] === 'check' && !fs.existsSync(path.join(args[1], 'main.js'))) process.exit(1);
if(!['--version', 'check'].includes(args[0])) process.exit(2);
`,
    { mode: 0o700 },
  );
  await writeFile(
    join(bin, 'rex'),
    `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2).filter(a => a !== '--autostart=false' && a !== '--json');
const config = process.env.WL_CONFIG;
const endpoint = 'unix:///disposable-rex.sock';
if(args[0] === 'whoami') {
  console.log(JSON.stringify({endpoint, principal:{kind:'peer'}})); process.exit(0);
}
if(args.shift() !== '--server' || args.shift() !== endpoint) process.exit(2);
if(args[0] === 'config' && args[1] === 'reload') {
  if(process.env.WL_FAIL_RELOAD && !fs.existsSync(config+'.failed')) {
    fs.writeFileSync(config+'.failed', ''); console.error('injected reload failure'); process.exit(1);
  }
  console.log('{}'); process.exit(0);
}
if(args[0] === 'api' && args[1] === 'call') {
  console.log(JSON.stringify({result:{protocol:1,git:!process.env.WL_NO_GIT,worktrunk:!process.env.WL_NO_WT}})); process.exit(0);
}
const path = args[0] === 'config' && args[1] === 'check' ? (args[2] || config) : config;
const source = fs.readFileSync(path,'utf8');
const actions = source.includes('-- BEGIN Worktree Launcher for Rex') ? ${JSON.stringify(actions)}.map(name=>({name})) : [];
console.log(JSON.stringify({path:config,actions,diagnostics:[]}));
`,
    { mode: 0o700 },
  );
  await run('herdr', ['--project-root', root]);
  const installedMod = join(app, 'mods/worktree-launcher');
  assert.ok(
    (await readFile(join(installedMod, 'cli.js'), 'utf8')).includes(`const localCLI = ${JSON.stringify(cli)};`),
  );
  assert.equal(JSON.parse(await readFile(join(app, 'data/worktree-launcher-config.json'))).project_root, root);
  await run('herdr');
  await assert.rejects(access(join(home, '.local/bin/worktree-launcher')), { code: 'ENOENT' });
  const unrelated = '-- preserve user settings\n';
  await writeFile(config, unrelated);
  const detected = await run('rex-server', ['--project-root', root], { WL_NO_WT: '1' });
  assert.match(detected.stdout, /Git: available/);
  assert.match(detected.stderr, /Worktrunk .*missing/);
  const palette = await readFile(config, 'utf8');
  assert.ok(palette.includes(unrelated));
  assert.equal(palette.match(/-- BEGIN Worktree Launcher for Rex/g).length, 1);
  const options = (source) => JSON.parse(source.match(/rex\.json\.decode\(\[=\[(.*?)\]=\]\)/)[1]);
  assert.equal(options(palette).helper, cli);
  assert.equal(options(palette).version, version);
  assert.equal(options(palette).headless, true);
  assert.equal(options(palette).panel_app ?? options(palette).panel, undefined);
  const module = palette.match(/dofile\(\[=\[(.*?)\]=\]\)/)[1];
  assert.match(await readFile(module, 'utf8'), /worktrees_/);
  await run('rex-server');
  assert.equal(await readFile(config, 'utf8'), palette);
  await assert.rejects(run('rex', [], { WL_FAIL_RELOAD: '1' }), /injected reload failure/);
  assert.equal(await readFile(config, 'utf8'), palette);
  await run('rex');
  const desktop = await readFile(config, 'utf8');
  const desktopOptions = options(desktop);
  assert.equal(desktopOptions.helper, cli);
  assert.equal(desktopOptions.headless, false);
  assert.equal(desktopOptions.project_root, root);
  assert.ok(desktop.includes(unrelated));
  if (process.platform === 'darwin') {
    assert.equal(desktopOptions.panel_app, join(cli, '..', 'libexec/Worktree Launcher.app'));
    await access(join(desktopOptions.panel_app, 'Contents/MacOS/WorktreeLauncherPanel'));
  } else {
    assert.equal(desktopOptions.panel, join(cli, '..', 'libexec/WorktreeLauncherPanel'));
    await access(desktopOptions.panel);
  }
  await run('rex');
  assert.equal(await readFile(config, 'utf8'), desktop);
  await run('rex-server');
  assert.equal(await readFile(config, 'utf8'), palette);
  await rename(panel, `${panel}.unavailable`);
  const fallback = await run('rex');
  assert.match(fallback.stderr, /desktop panel unavailable/);
  assert.equal(await readFile(config, 'utf8'), palette);
  await rename(`${panel}.unavailable`, panel);
  await assert.rejects(run('rex', ['--panel', join(root, 'missing')]), /Supplied Rex desktop panel is unavailable/);
  assert.equal(await readFile(config, 'utf8'), palette);
  const missingGit = await run('rex-server', [], { WL_NO_GIT: '1' });
  assert.match(missingGit.stderr, /Git: missing/);
  console.log(
    'Extracted CLI registered Herdr, Rex palette, and Rex desktop without copying the CLI; repeat and rollback checks passed.',
  );
} finally {
  await rm(root, { recursive: true, force: true });
}
