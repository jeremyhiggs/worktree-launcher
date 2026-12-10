import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { test } from 'node:test';
import { checkNotes, releasePlan } from './release-plan.mjs';

test('release planning ignores unchanged and decreased versions', () => {
  assert.equal(releasePlan('0.2.0', '0.2.0'), undefined);
  assert.equal(releasePlan('0.10.0', '0.9.9'), undefined);
});

test('a strict version increase provides the exact version and tag', () => {
  assert.deepEqual(releasePlan(null, '0.1.0'), { version: '0.1.0', tag: 'v0.1.0' });
  assert.deepEqual(releasePlan('0.2.9', '0.2.10'), { version: '0.2.10', tag: 'v0.2.10' });
  assert.deepEqual(releasePlan('0.9.10', '1.0.0'), { version: '1.0.0', tag: 'v1.0.0' });
});

test('release planning requires stable versions and nonempty action notes', () => {
  assert.throws(() => releasePlan('0.1.0', '0.2.0-alpha'), /Expected a stable version/);
  assert.throws(() => releasePlan('0.1.0-beta', '0.2.0'), /Expected a stable version/);
  assert.throws(() => checkNotes(' \n', '0.2.0', '0.2.0'), /Empty changelog entry/);
  assert.throws(() => checkNotes(undefined, '0.2.0', '0.2.0'), /Empty changelog entry/);
  assert.throws(() => checkNotes('- Update.', '0.2.0', '0.2.1'), /Changelog version does not match/);
  checkNotes('- Update.\n', '0.2.0', '0.2.0');
});

test('release detection uses the event base, including an existing base without a version file', (t) => {
  const root = mkdtempSync(join(tmpdir(), 'release-plan-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const gitEnv = { ...process.env };
  for (const name of execFileSync('git', ['rev-parse', '--local-env-vars'], { encoding: 'utf8' }).trim().split('\n')) {
    delete gitEnv[name];
  }
  Object.assign(gitEnv, {
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_AUTHOR_NAME: 'Release Fixture',
    GIT_AUTHOR_EMAIL: 'fixture@example.invalid',
    GIT_COMMITTER_NAME: 'Release Fixture',
    GIT_COMMITTER_EMAIL: 'fixture@example.invalid',
  });
  const git = (...args) => execFileSync('git', args, { cwd: root, env: gitEnv, encoding: 'utf8' }).trim();
  git('init', '-q');
  const commit = (message) => {
    git('add', '.');
    git('commit', '-q', '--no-gpg-sign', '--allow-empty', '-m', message);
    return git('rev-parse', 'HEAD');
  };
  const emptyBase = commit('Initial commit');
  const file = join(root, 'package.json');
  writeFileSync(file, '{"version":"0.1.0"}');
  const firstVersion = commit('First version');
  commit('Unrelated work');
  writeFileSync(file, '{"version":"0.2.0"}');
  const currentVersion = commit('Version increase');
  const output = join(root, 'github-output');
  const detect = (base) => {
    writeFileSync(output, '');
    execFileSync(process.execPath, [resolve(import.meta.dirname, 'release-plan.mjs')], {
      cwd: root,
      env: { ...gitEnv, BEFORE_SHA: base, GITHUB_OUTPUT: output },
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    return readFileSync(output, 'utf8');
  };
  assert.equal(detect(emptyBase), 'version=0.2.0\ntag=v0.2.0\n');
  assert.equal(detect(firstVersion), 'version=0.2.0\ntag=v0.2.0\n');
  assert.equal(detect(currentVersion), '');
  assert.equal(detect('0'.repeat(40)), '');
  assert.equal(detect('0'.repeat(64)), '');
  assert.throws(() => detect('f'.repeat(40)));
  writeFileSync(file, '{"version":null}');
  const malformed = commit('Malformed version');
  writeFileSync(file, '{"version":"0.3.0"}');
  assert.throws(() => detect(malformed), /Expected a stable version/);
});
