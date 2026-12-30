import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { constants } from 'node:fs';
import { createHash } from 'node:crypto';
import {
  access,
  chmod,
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
const bytes = await readFile(join(packages, archive));
assert.ok(bytes.length > 0, 'Package archive is empty');
const digest = createHash('sha256').update(bytes).digest('hex');
assert.equal(
  await readFile(join(packages, 'SHA256SUMS'), 'utf8'),
  `${digest}  ${archive}\n`,
  'Package checksum mismatch',
);
let cli;
const root = await mkdtemp(join(tmpdir(), 'worktree-launcher-package-install-'));
const bin = join(root, 'bin');
const configHome = join(root, 'config');
const configDir = join(configHome, 'rex');
const config = join(configDir, 'init.lua');
const reloadLog = `${config}.reloads`;
const home = join(root, 'home');
const app = join(root, 'herdr');
const env = {
  ...process.env,
  HOME: home,
  PATH: `${bin}:${process.env.PATH}`,
  XDG_CONFIG_HOME: configHome,
  HERDR_APP_HOME: app,
  WL_CONFIG: config,
};
delete env.REX_CONFIG;
delete env.REX_SERVER;
const run = (target, args = [], extra = {}) =>
  execute(cli, ['register', target, ...args], { cwd: root, env: { ...env, ...extra }, timeout: 30000 });
const actions = ['worktrees_menu', 'worktrees_open_branch', 'worktrees_new_worktree'];
try {
  await execute('tar', ['-xzf', join(packages, archive), '-C', root]);
  cli = await realpath(join(root, name, 'worktree-launcher'));
  await access(cli, constants.X_OK);
  assert.deepEqual((await readdir(join(root, name))).sort(), [
    'LICENSE',
    'README.md',
    'third-party-notices.txt',
    'worktree-launcher',
  ]);
  if (process.platform === 'darwin') await execute('codesign', ['--verify', '--strict', cli]);
  const emptyPath = { ...process.env, PATH: join(root, 'empty') };
  const help = (await execute(cli, ['--help'], { env: emptyPath })).stdout;
  const setup = (await execute(cli, ['register', '--help'], { env: emptyPath })).stdout;
  assert.equal(
    (await execute(cli, ['--licenses'], { env: emptyPath })).stdout,
    await readFile(join(root, name, 'third-party-notices.txt'), 'utf8'),
  );
  assert.equal((await execute(cli, ['register'], { env: emptyPath })).stdout, setup);
  for (const target of ['herdr', 'rex']) {
    assert.ok(setup.includes(`mise x -- worktree-launcher register ${target}`));
    assert.ok(help.includes(`mise x -- worktree-launcher register ${target}`));
  }
  assert.match(setup, /command palette/);
  assert.match(setup, /Worktrunk/);
  assert.match((await execute(cli, ['--skill'], { env: emptyPath })).stdout, /Set up a remote Rex host/);
  for (const target of ['herdr', 'rex']) await execute(cli, ['register', target, '--help'], { env: emptyPath });
  const { version } = JSON.parse(await readFile(join(repository, 'package.json'), 'utf8'));
  assert.equal((await execute(cli, ['--version'], { env: emptyPath })).stdout.trim(), `worktree-launcher ${version}`);
  const { stdout: pluginInfo } = await execute(cli, ['rex-plugin-info'], { env: emptyPath });
  const plugin = JSON.parse(pluginInfo);
  assert.equal(plugin.version, version);
  assert.equal(plugin.platform, `${process.platform}-${arch}`);
  assert.equal(plugin.helper, cli);
  const helperLink = join(root, 'launcher-link');
  await symlink(cli, helperLink);
  const { stdout: linkedInfo } = await execute(helperLink, ['rex-plugin-info'], { env: emptyPath });
  assert.equal(JSON.parse(linkedInfo).helper, cli);
  await Promise.all([bin, home, configDir, app].map((dir) => mkdir(dir, { recursive: true })));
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
    String.raw`#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2).filter(a => a !== '--autostart=false' && a !== '--json');
const config = process.env.WL_CONFIG;
const endpoint = 'unix:///disposable-rex.sock';
const reply = (result) => { console.log(JSON.stringify(result)); process.exit(0); };
const version = { rex_version:'1.1.0-preview.4', api_revision:69 };
if(args[0] === '--server') {
  args.shift();
  if(args.shift() !== endpoint) process.exit(2);
}
if(args[0] === 'whoami') reply({ ...version, endpoint, instance_id:'fixture', principal:{kind:'peer'} });
if(args[0] === 'version') reply(version);
if(args[0] === 'config' && args[1] === 'check' && !args[2]) reply({path:config});
if(args[0] === 'config' && args[1] === 'reload') {
  if(process.env.WL_FAIL_RELOAD && !fs.existsSync(config+'.failed')) {
    fs.writeFileSync(config+'.failed', ''); console.error('injected reload failure'); process.exit(1);
  }
  fs.appendFileSync(config+'.reloads', 'reload\n');
  reply({});
}
const sourcePath = args[0] === 'config' && args[1] === 'check' ? args[2] : config;
const source = fs.existsSync(sourcePath) ? fs.readFileSync(sourcePath, 'utf8') : '';
const moduleName = source.match(/require\("([^"]+)"\)\.setup\(/)?.[1];
const actions = moduleName || source.includes('name = "worktrees_menu"') ? ${JSON.stringify(actions)}.map(name=>({name})) : [];
const modulePath = moduleName && path.join(path.dirname(sourcePath), moduleName.replaceAll('.', '/') + '.lua');
const moduleSource = modulePath ? fs.readFileSync(modulePath, 'utf8') : '';
const defaults = JSON.parse(moduleSource.match(/rex\.json\.decode\(\[=\[(.*?)\]=\]\)/)?.[1] || '{}');
const picker = source.match(/workspace_module = "([^"]+)"/)?.[1] || defaults.workspace_module;
const plugins = picker && fs.existsSync(path.join(path.dirname(sourcePath), picker.replaceAll('.', '/') + '.lua'))
  ? [{name:'worktree-launcher',module:picker,enabled:true}] : [];
if(args[0] === 'config' && args[1] === 'check') {
  if(moduleName && process.env.WL_FAIL_VALIDATE) { console.error('injected config check failure'); process.exit(1); }
  reply({path:sourcePath,actions,diagnostics:[],plugins});
}
if(args[0] === 'actions') reply({actions});
if(args[0] === 'api' && args[1] === 'call') {
  if(args[2] === 'block_creator.list') {
    if(process.env.WL_DELAY_CREATOR && !fs.existsSync(config+'.creator-probed')) {
      fs.writeFileSync(config+'.creator-probed', '');
      reply({creators:[]});
    }
    const creators = process.env.WL_NO_CREATOR ? [] : [
      {plugin:'worktree-launcher',flavors:[{flavor:'com.jeremyhiggs.worktrees.launcher'}]},
    ];
    reply({creators});
  }
  if(JSON.parse(args[3]).args.operation === 'registration') {
    reply({result:{module:picker,helper:defaults.helper,config:defaults.config_entry}});
  }
  reply({result:{protocol:1,git:!process.env.WL_NO_GIT,worktrunk:!process.env.WL_NO_WT}});
}
process.exit(2);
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
  const dotfile = join(root, 'dotfiles.lua');
  await writeFile(dotfile, unrelated);
  await chmod(dotfile, 0o640);
  await symlink(dotfile, config);
  const suffix = version.replaceAll('.', '_');
  const actionsPath = join(configDir, `worktree_launcher_${suffix}.lua`);
  const pickerPath = join(configDir, `worktree_launcher_picker_${suffix}.lua`);
  await writeFile(pickerPath, '-- user-owned Lua\n');
  await assert.rejects(run('rex'), /Refusing to replace a file/);
  assert.equal(await readFile(pickerPath, 'utf8'), '-- user-owned Lua\n');
  assert.equal(await readFile(config, 'utf8'), unrelated);
  await assert.rejects(access(actionsPath), { code: 'ENOENT' });
  await rm(pickerPath);
  await assert.rejects(run('rex', [], { WL_FAIL_VALIDATE: '1' }), /injected config check failure/);
  await assert.rejects(access(actionsPath), { code: 'ENOENT' });
  await assert.rejects(access(pickerPath), { code: 'ENOENT' });
  assert.equal(await readFile(config, 'utf8'), unrelated);
  await assert.rejects(access(reloadLog), { code: 'ENOENT' });

  const detected = await run('rex', ['--project-root', root], {
    XDG_CONFIG_HOME: 'relative-config',
    WL_DELAY_CREATOR: '1',
    WL_NO_WT: '1',
  });
  assert.match(detected.stdout, /Git: available/);
  assert.match(detected.stderr, /Worktrunk .*missing/);
  const palette = await readFile(config, 'utf8');
  assert.equal(await readlink(config), dotfile);
  assert.equal((await stat(dotfile)).mode & 0o777, 0o640);
  assert.ok(palette.includes(unrelated));
  assert.equal(palette.match(/-- BEGIN Worktree Launcher for Rex/g).length, 1);
  assert.ok(palette.includes(`require("worktree_launcher_${suffix}").setup()`));
  assert.ok(!palette.includes(cli));
  const options = (source) => JSON.parse(source.match(/rex\.json\.decode\(\[=\[(.*?)\]=\]\)/)[1]);
  const actionsSource = await readFile(actionsPath, 'utf8');
  const pickerSource = await readFile(pickerPath, 'utf8');
  assert.equal(options(actionsSource).helper, cli);
  assert.equal(options(actionsSource).project_root, root);
  const unchanged = (await stat(actionsPath)).ino;
  await run('rex');
  assert.equal(await readFile(config, 'utf8'), palette);
  assert.equal((await stat(actionsPath)).ino, unchanged);
  await assert.rejects(access(join(root, 'relative-config')), { code: 'ENOENT' });

  await writeFile(actionsPath, `${actionsSource}-- stale same-version contents\n`);
  const stalePicker = `${pickerSource}-- stale same-version contents\n`;
  await writeFile(pickerPath, stalePicker);
  await chmod(pickerPath, 0o640);
  await run('rex');
  assert.equal(await readFile(actionsPath, 'utf8'), actionsSource);
  assert.equal(await readFile(pickerPath, 'utf8'), pickerSource);
  assert.equal((await stat(pickerPath)).mode & 0o777, 0o640);

  const olderSuffix = '0_0_1';
  const olderActions = actionsSource.replace(
    `worktree_launcher_picker_${suffix}`,
    `worktree_launcher_picker_${olderSuffix}`,
  );
  const olderActionsPath = join(configDir, `worktree_launcher_${olderSuffix}.lua`);
  await writeFile(olderActionsPath, olderActions);
  await writeFile(join(configDir, `worktree_launcher_picker_${olderSuffix}.lua`), pickerSource);
  await writeFile(dotfile, palette.replace(`worktree_launcher_${suffix}`, `worktree_launcher_${olderSuffix}`));
  await rm(actionsPath);
  await run('rex');
  assert.equal(await readFile(config, 'utf8'), palette);
  assert.equal(await readFile(olderActionsPath, 'utf8'), olderActions);
  assert.equal(options(await readFile(actionsPath, 'utf8')).project_root, root);

  const legacy = `${unrelated}-- BEGIN Worktree Launcher for Rex\n-- Settings: ${JSON.stringify({
    project_root: root,
    worktree_root: home,
    headless: true,
  })}\ndo\n  dofile("/legacy/worktree_launcher.lua")(rex.json.decode("{}"))\nend\n-- END Worktree Launcher for Rex\n-- user footer\n`;
  await writeFile(dotfile, legacy);
  await run('rex');
  const migrated = await readFile(config, 'utf8');
  assert.ok(migrated.startsWith(unrelated));
  assert.ok(migrated.endsWith('-- user footer\n'));
  assert.doesNotMatch(migrated, /dofile|Settings|headless/);
  assert.equal(options(await readFile(actionsPath, 'utf8')).worktree_root, home);
  assert.equal(options(await readFile(actionsPath, 'utf8')).headless, undefined);

  const reloads = await readFile(reloadLog, 'utf8');
  const alternate = join(configDir, 'alternate.lua');
  const alternateActions = join(configDir, `worktree_launcher_config_alternate_${suffix}.lua`);
  const alternateEndpoint = 'unix:///disposable-alternate-rex.sock';
  const migratedActions = await readFile(actionsPath, 'utf8');
  const staged = await run('rex', ['--config', alternate, '--project-root', home], { REX_SERVER: alternateEndpoint });
  assert.match(staged.stdout, /Reload skipped/);
  assert.match(await readFile(alternate, 'utf8'), /worktree_launcher_config_alternate/);
  const priorAlternate = (await readFile(alternateActions, 'utf8')).replace(/^-- Settings: (.*)$/m, (_line, json) => {
    const settings = JSON.parse(json);
    delete settings.endpoint;
    return `-- Settings: ${JSON.stringify(settings)}`;
  });
  assert.equal(options(priorAlternate).endpoint, alternateEndpoint);
  await writeFile(alternateActions, priorAlternate);
  await run('rex', ['--config', alternate]);
  assert.equal(options(await readFile(alternateActions, 'utf8')).endpoint, alternateEndpoint);
  assert.equal(
    JSON.parse((await readFile(alternateActions, 'utf8')).match(/^-- Settings: (.*)$/m)[1]).endpoint,
    alternateEndpoint,
  );
  assert.equal(await readFile(reloadLog, 'utf8'), reloads);
  assert.equal(await readFile(config, 'utf8'), migrated);
  assert.equal(await readFile(actionsPath, 'utf8'), migratedActions);
  const alias = join(configDir, 'alias.lua');
  await symlink(config, alias);
  await assert.rejects(run('rex', ['--config', alias]), /default Rex configuration/);
  assert.equal(await readlink(alias), config);
  await assert.rejects(run('rex', [], { REX_CONFIG: config }), /default Rex configuration/);
  await assert.rejects(run('rex', ['--config', actionsPath]), /generated Worktree Launcher module/);
  assert.equal(await readFile(actionsPath, 'utf8'), migratedActions);
  const parentAlias = join(root, 'linked-config');
  await symlink(configDir, parentAlias);
  const envAlternate = join(parentAlias, 'env-profile.lua');
  const envRegistration = await run('rex', [], { REX_CONFIG: envAlternate });
  assert.doesNotMatch(envRegistration.stdout, /points to/);
  assert.match(await readFile(envAlternate, 'utf8'), /worktree_launcher_config_env_profile/);
  assert.equal(await readFile(reloadLog, 'utf8'), reloads);

  await writeFile(pickerPath, stalePicker);
  await assert.rejects(run('rex', ['--project-root', home], { WL_FAIL_RELOAD: '1' }), /injected reload failure/);
  assert.equal(await readFile(config, 'utf8'), migrated);
  assert.equal(await readFile(actionsPath, 'utf8'), migratedActions);
  assert.equal(await readFile(pickerPath, 'utf8'), stalePicker);
  await assert.rejects(
    run('rex', ['--project-root', home], { WL_NO_CREATOR: '1' }),
    /did not make the .* block available/,
  );
  assert.equal(await readFile(config, 'utf8'), migrated);
  assert.equal(await readFile(actionsPath, 'utf8'), migratedActions);
  await run('rex');
  assert.equal(await readFile(config, 'utf8'), migrated);
  await assert.rejects(run('rex-server'), /Choose herdr or rex/);
  assert.equal(await readFile(config, 'utf8'), migrated);
  const missingGit = await run('rex', [], { WL_NO_GIT: '1' });
  assert.match(missingGit.stderr, /Git: missing/);
  console.log(
    'Extracted CLI registered Herdr and Rex. Rex repeat, migration, alternate config, conflict and rollback checks passed.',
  );
} finally {
  await rm(root, { recursive: true, force: true });
}
