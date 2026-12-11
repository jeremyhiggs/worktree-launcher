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
const assets = [...targets.map((target) => `worktree-launcher-${target}.tar.gz`), 'SHA256SUMS'];
const sha = (data) => createHash('sha256').update(data).digest('hex');

async function fixture(t, initial = {}) {
  const root = await mkdtemp(join(tmpdir(), 'worktree-release-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const bin = join(root, 'bin');
  const state = join(root, 'state.json');
  const output = join(root, 'dist');
  const githubOutput = join(root, 'github-output');
  await mkdir(bin);
  await writeFile(state, JSON.stringify({ tag: '', release: null, assets: [], events: [], ...initial }));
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
const failure = (status) => { console.error('gh: Failed (HTTP ' + status + ')'); process.exit(1); };
if (path.basename(process.argv[1]) === 'git') {
  if (args[0] === 'rev-parse') {
    if (!args.includes('--verify') || args.at(-1) !== process.env.GITHUB_SHA + '^{commit}') process.exit(2);
    console.log(state.localCommit || process.env.GITHUB_SHA);
    process.exit(0);
  }
  const lookup = args.indexOf('ls-remote');
  if (lookup >= 0) {
    if (!args.includes('--exit-code') || args.at(-1) !== 'refs/tags/v0.3.1') process.exit(2);
    if (state.lookupStatus) process.exit(state.lookupStatus);
    if (!state.tag) process.exit(2);
    console.log((state.tagObject || state.tag) + '\t' + args.at(-1));
    process.exit(0);
  }
  const push = args.indexOf('push');
  if (push < 0 || args.includes('--force') || !args.includes('--no-follow-tags')) process.exit(2);
  if (state.tagStatus) failure(state.tagStatus);
  const ref = args[push + 3];
  const [commit, dest] = ref.split(':');
  if (dest !== 'refs/tags/v0.3.1') process.exit(2);
  if (state.tagObject) process.exit(1);
  if (state.tag && state.tag !== commit) {
    console.error('Tag points to ' + state.tag + ', expected ' + commit);
    process.exit(1);
  }
  if (!state.tag) { state.tag = commit; state.events.push('tag'); save(); }
} else if (args[0] === 'api') {
  if (args[1].includes('/commits/tags/')) {
    if (state.tagStatus) failure(state.tagStatus);
    if (!state.tag) failure(404);
    console.log(state.tag);
  } else if (args[1] === '--paginate' && args[2].endsWith('/releases')) {
    if (state.releaseStatus) failure(state.releaseStatus);
    if (args.at(-1).includes('.assets[].name')) {
      if (state.release === 'draft') console.log(state.assets.join('\\n'));
    } else if (state.release) console.log(state.release);
  } else process.exit(2);
} else if(args[0] === 'release' && args[1] === 'verify-asset') {
  if(state.assetStatus) failure(state.assetStatus);
  if (!fs.existsSync(args[3])) process.exit(3);
  state.verifiedAssets = [...(state.verifiedAssets || []), path.basename(args[3])]; save();
} else if(args[0] === 'release' && args[1] === 'verify') {
  if(state.attestationStatus) failure(state.attestationStatus);
  if(state.release !== 'immutable') process.exit(3);
} else if(args[0] === 'release' && args[1] === 'view') {
  if(!state.release || (state.release === 'draft' && !state.tag)) failure(404);
  const query = args[args.indexOf('--jq')+1];
  if(query === '.assets[].name') console.log(state.assets.join('\\n'));
  else if(query.includes('.isImmutable and')) console.log(state.release === 'immutable');
  else process.exit(3);
  if(state.verifyStatus) failure(state.verifyStatus);
} else process.exit(2);
`;
  for (const command of ['gh', 'git']) await writeFile(join(bin, command), stub, { mode: 0o700 });
  const env = {
    ...process.env,
    PATH: `${bin}:${process.env.PATH}`,
    WL_STATE: state,
    GITHUB_SHA: 'fixture-commit',
    GITHUB_REPOSITORY: 'fixture/repository',
    GITHUB_OUTPUT: githubOutput,
    GITHUB_EVENT_NAME: 'push',
    GITHUB_REF: 'refs/heads/main',
    RELEASE_TAG: 'v0.3.1',
  };
  return {
    root,
    output,
    read: async () => JSON.parse(await readFile(state, 'utf8')),
    update: async (patch) => {
      const current = JSON.parse(await readFile(state, 'utf8'));
      await writeFile(state, JSON.stringify({ ...current, ...patch }));
    },
    run: async (mode, overrides = {}) => {
      await writeFile(githubOutput, '');
      const args = mode === 'verify' ? [publisher, mode, output] : [publisher, mode, root, output];
      const result = await execute('/bin/bash', args, {
        env: { ...env, ...overrides },
        timeout: 30000,
      });
      return { ...result, githubOutput: await readFile(githubOutput, 'utf8') };
    },
  };
}

test('prepare verifies all four native packages and creates the exact tag before allowing publication', async (t) => {
  const f = await fixture(t);
  const result = await f.run('prepare');
  assert.equal(result.githubOutput, 'publish=true\n');
  const prepared = await f.read();
  assert.deepEqual(prepared.events, ['tag']);
  assert.equal(prepared.tag, 'fixture-commit');
  assert.equal((await readFile(join(f.output, 'SHA256SUMS'), 'utf8')).trim().split('\n').length, 4);
  for (const target of targets)
    assert.equal(await readFile(join(f.output, `worktree-launcher-${target}.tar.gz`), 'utf8'), target);
  // The pinned release action owns the publish step. Mock the immutable release it makes when done.
  await f.update({ release: 'immutable', assets });
  await f.run('verify', { VERIFY_RELEASE_ASSETS: 'true' });
  assert.deepEqual((await f.read()).verifiedAssets.sort(), assets.slice().sort());
  assert.equal((await f.run('prepare')).githubOutput, '');
  assert.equal((await f.read()).verifiedAssets.length, assets.length);
  assert.deepEqual((await f.read()).events, ['tag']);
});

test('prepare reuses a matching annotated remote tag and fails closed on lookup errors', async (t) => {
  const f = await fixture(t, { tag: 'fixture-commit', tagObject: 'annotated-tag-object' });
  assert.equal((await f.run('prepare')).githubOutput, 'publish=true\n');
  assert.deepEqual((await f.read()).events, []);
  await f.update({ lookupStatus: 128 });
  await assert.rejects(f.run('prepare'), /Could not check the remote tag/);
  assert.deepEqual((await f.read()).events, []);
});

test('prepare refuses a corrupt native archive before creating any release state', async (t) => {
  const f = await fixture(t);
  await writeFile(
    join(f.root, 'worktree-launcher-package-linux-amd64/worktree-launcher-linux-amd64.tar.gz'),
    'corrupt',
  );
  await assert.rejects(f.run('prepare'));
  assert.deepEqual((await f.read()).events, []);
});

test('verification-only mode checks all archives without creating release state', async (t) => {
  const f = await fixture(t);
  const { stdout } = await f.run('artifacts');
  assert.match(stdout, /Verified all four release archives and combined SHA256SUMS/);
  assert.deepEqual((await f.read()).events, []);
  await writeFile(
    join(f.root, 'worktree-launcher-package-darwin-arm64/worktree-launcher-darwin-arm64.tar.gz'),
    'corrupt',
  );
  await assert.rejects(f.run('artifacts'));
  assert.deepEqual((await f.read()).events, []);
});

test('prepare rejects other refs and events before creating tags', async (t) => {
  const f = await fixture(t);
  await assert.rejects(f.run('prepare', { GITHUB_REF: 'refs/heads/feature' }), /requires a push to main/);
  await assert.rejects(f.run('prepare', { GITHUB_EVENT_NAME: 'pull_request' }), /requires a push to main/);
  await assert.rejects(f.run('prepare', { RELEASE_TAG: 'v00.3.1' }), /Invalid release tag/);
  assert.deepEqual((await f.read()).events, []);
});

test('prepare refuses tag drift and API failures, but permits resuming the matching draft', async (t) => {
  const f = await fixture(t, { tag: 'other-commit' });
  await assert.rejects(f.run('prepare'), /points to other-commit/);
  await f.update({ tag: 'fixture-commit', tagStatus: 403 });
  await assert.rejects(f.run('prepare'), /HTTP 403/);
  await f.update({ tag: '', tagStatus: null, releaseStatus: 503 });
  await assert.rejects(f.run('prepare'), /HTTP 503/);
  await f.update({ tag: 'fixture-commit', releaseStatus: null, release: 'draft', assets: [assets[0]] });
  assert.equal((await f.run('prepare')).githubOutput, 'publish=true\n');
  await f.update({ tag: '' });
  assert.equal((await f.run('prepare')).githubOutput, 'publish=true\n');
  assert.equal((await f.read()).tag, 'fixture-commit');
  await f.update({ tag: '', assets: ['unknown.tar.gz'] });
  await assert.rejects(f.run('prepare'), /Unexpected draft asset/);
  assert.deepEqual((await f.read()).events, ['tag']);
});

test('prepare and verify reject missing assets and published mutable releases', async (t) => {
  const f = await fixture(t, { tag: 'fixture-commit', release: 'immutable', assets: [assets[0]] });
  await assert.rejects(f.run('prepare'), /Unexpected released asset set/);
  await assert.rejects(f.run('verify'), /Unexpected released asset set/);
  await f.update({ assets, assetStatus: 422 });
  await assert.rejects(f.run('verify', { VERIFY_RELEASE_ASSETS: 'true' }), /HTTP 422/);
  await f.update({ assetStatus: null, attestationStatus: 404 });
  await assert.rejects(f.run('verify'), /HTTP 404/);
  await f.update({ attestationStatus: null, verifyStatus: 503 });
  await assert.rejects(f.run('verify'), /HTTP 503/);
  await f.update({ release: 'published', verifyStatus: null });
  await assert.rejects(f.run('prepare'), /Refusing to modify/);
  await assert.rejects(f.run('verify'), /Expected an immutable published release/);
  assert.deepEqual((await f.read()).events, []);
});

test('artifact verification rejects empty archives and noncanonical checksums', async (t) => {
  const f = await fixture(t);
  const dir = join(f.root, 'worktree-launcher-package-linux-amd64');
  const name = 'worktree-launcher-linux-amd64.tar.gz';
  await writeFile(join(dir, name), '');
  await writeFile(join(dir, 'SHA256SUMS'), `${sha('')}  ${name}\n`);
  await assert.rejects(f.run('artifacts'), /Missing or empty archive/);
  await writeFile(join(dir, name), 'linux-amd64');
  await writeFile(join(dir, 'SHA256SUMS'), `${sha('linux-amd64')} ${name}\n`);
  await assert.rejects(f.run('prepare'), /Release checksum manifest/);
  assert.deepEqual((await f.read()).events, []);
});

test('prepare refuses to tag a different local commit', async (t) => {
  const f = await fixture(t, { localCommit: 'different-commit' });
  await assert.rejects(f.run('prepare'), /Release commit does not match GITHUB_SHA/);
  assert.deepEqual((await f.read()).events, []);
});
