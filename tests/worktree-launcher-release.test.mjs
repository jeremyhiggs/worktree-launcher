import assert from 'node:assert/strict';
import { test } from 'node:test';
import { releasePlan } from '../scripts/release-plan.mjs';

test('release planning ignores unchanged and decreased versions', () => {
  assert.equal(releasePlan('0.2.0', '0.2.0', ''), undefined);
  assert.equal(releasePlan('0.10.0', '0.9.9', ''), undefined);
});

test('a version bump selects its exact changelog section', () => {
  const changelog =
    '# Changelog\n\n## 0.2.100\nOther\n\n## 0.2.10\n\n- Update.\n\n### Upgrade\nUse the installer.\n\n## 0.2.9\nOld.';
  assert.deepEqual(releasePlan('0.2.9', '0.2.10', changelog), {
    tag: 'v0.2.10',
    notes: '- Update.\n\n### Upgrade\nUse the installer.',
  });
});

test('a version bump requires matching notes and a stable version', () => {
  assert.throws(() => releasePlan('0.1.0', '0.2.0', '## 0.3.0\nOther'), /Missing changelog entry for 0.2.0/);
  assert.throws(() => releasePlan('0.1.0', '0.2.0', '## 0.2.0\n\n## 0.1.0\nOld'), /Empty changelog entry for 0.2.0/);
  assert.throws(() => releasePlan('0.1.0', '0.2.0-alpha', ''), /Expected a stable version/);
});
