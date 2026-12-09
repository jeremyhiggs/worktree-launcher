import assert from 'node:assert/strict';
import { test } from 'node:test';
import { checkNotes, releasePlan } from './release-plan.mjs';

test('release planning ignores unchanged and decreased versions', () => {
  assert.equal(releasePlan('0.2.0', '0.2.0'), undefined);
  assert.equal(releasePlan('0.10.0', '0.9.9'), undefined);
});

test('a strict version increase provides the exact version and tag', () => {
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
