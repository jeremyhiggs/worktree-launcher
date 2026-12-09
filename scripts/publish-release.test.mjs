import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { execFile } from 'node:child_process';
import { mkdtemp, mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { test } from 'node:test';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const publisher = resolve(import.meta.dirname, 'publish-release.sh');
const targets = ['darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64'];
const sha = (data) => createHash('sha256').update(data).digest('hex');
async function fixture(t) {
  const root = await mkdtemp(join(tmpdir(), 'worktree-release-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const bin = join(root, 'bin');
  const state = join(root, 'state.json');
  await mkdir(bin);
  await writeFile(state, JSON.stringify({ tag: '', draft: null, assets: [], events: [] }));
  for (const target of targets) {
    const dir = join(root, `worktree-launcher-package-${target}`);
    const name = `worktree-launcher-${target}.tar.gz`;
    await mkdir(dir);
    await writeFile(join(dir, name), target);
    await writeFile(join(dir, 'SHA256SUMS'), `${sha(target)}  ${name}\n`);
  }
  const stub = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const file = process.env.WL_STATE;
const state = JSON.parse(fs.readFileSync(file,'utf8'));
const args = process.argv.slice(2);
const save = () => fs.writeFileSync(file, JSON.stringify(state));
if (path.basename(process.argv[1]) === 'git') {
  if(args[0] === 'ls-remote') {
    if(state.tag) console.log(state.tag + '\\trefs/tags/v0.3.1');
    process.exit(0);
  }
  if(args[0] !== 'push') process.exit(2);
  state.tag = args[2].split(':')[0]; state.events.push('tag'); save(); process.exit(0);
}
if (args[0] !== 'release') process.exit(2);
switch(args[1]) {
case 'view': {
  if(state.draft === null) process.exit(1);
  const query = args[args.indexOf('--jq')+1];
  if(query === '.assets[].name') console.log(state.assets.join('\\n'));
  else if(query === '.isDraft') console.log(state.draft);
  else if(query.includes('if .isDraft')) console.log(state.draft ? 'draft' : 'immutable');
  else if(query.includes('.isImmutable and')) console.log(!state.draft);
  else process.exit(3);
  break;
}
case 'create':
  if(!args.includes('--draft')) process.exit(3);
  state.draft = true; state.events.push('draft'); save(); break;
case 'upload': {
  if(!state.draft) process.exit(3);
  const files = args.slice(args.indexOf('--clobber')+1);
  state.assets = files.map(f=>path.basename(f));
  state.manifest = fs.readFileSync(files.find(f=>path.basename(f)==='SHA256SUMS'),'utf8');
  state.events.push('upload'); save(); break;
}
case 'edit':
  if(!state.draft || !args.includes('--draft=false')) process.exit(3);
  state.draft = false; state.events.push('publish'); save(); break;
default: process.exit(2);
}
`;
  for (const command of ['git', 'gh']) await writeFile(join(bin, command), stub, { mode: 0o700 });
  const env = {
    ...process.env,
    PATH: `${bin}:${process.env.PATH}`,
    WL_STATE: state,
    GITHUB_SHA: 'fixture-commit',
    GITHUB_REPOSITORY: 'fixture/repository',
    RELEASE_TAG: 'v0.3.1',
    RELEASE_NOTES: 'Fixture notes',
  };
  return {
    root,
    read: async () => JSON.parse(await readFile(state, 'utf8')),
    run: (...args) => execute('bash', [publisher, root, ...args], { env, timeout: 30000 }),
  };
}

test('publisher uses the four verified native archives, attaches checksums before publishing and leaves immutable releases alone', async (t) => {
  const f = await fixture(t);
  await f.run();
  const published = await f.read();
  assert.deepEqual(published.events, ['tag', 'draft', 'upload', 'publish']);
  assert.equal(published.draft, false);
  assert.deepEqual(
    published.assets.sort(),
    [...targets.map((target) => `worktree-launcher-${target}.tar.gz`), 'SHA256SUMS'].sort(),
  );
  assert.equal(published.manifest.trim().split('\n').length, 4);
  await f.run();
  assert.deepEqual((await f.read()).events, published.events);
});

test('publisher refuses a corrupt native archive before creating any release state', async (t) => {
  const f = await fixture(t);
  await writeFile(
    join(f.root, 'worktree-launcher-package-linux-amd64/worktree-launcher-linux-amd64.tar.gz'),
    'corrupt',
  );
  await assert.rejects(f.run());
  assert.deepEqual((await f.read()).events, []);
});

test('verification-only mode checks all archives without creating release state', async (t) => {
  const f = await fixture(t);
  const { stdout } = await f.run('--verify-only');
  assert.match(stdout, /Verified all four release archives and combined SHA256SUMS/);
  assert.deepEqual((await f.read()).events, []);
  await writeFile(
    join(f.root, 'worktree-launcher-package-darwin-arm64/worktree-launcher-darwin-arm64.tar.gz'),
    'corrupt',
  );
  await assert.rejects(f.run('--verify-only'));
  assert.deepEqual((await f.read()).events, []);
});
