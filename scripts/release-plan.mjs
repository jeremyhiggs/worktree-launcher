import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { appendFileSync, readFileSync } from 'node:fs';

function versionParts(version) {
  assert.match(version, /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/, 'Expected a stable version in package.json');
  return version.split('.').map(BigInt);
}

export function releasePlan(before, after) {
  const next = versionParts(after);
  if (before !== null) {
    const previous = versionParts(before);
    const change = next.findIndex((part, index) => part !== previous[index]);
    if (change === -1 || next[change] < previous[change]) return;
  }
  return { version: after, tag: `v${after}` };
}

export function checkNotes(notes, expected, actual) {
  versionParts(expected);
  assert.equal(actual, expected, 'Changelog version does not match release version');
  assert.ok(notes?.trim(), 'Empty changelog entry');
}

if (import.meta.main) {
  if (process.argv[2] === 'notes') {
    checkNotes(process.env.RELEASE_NOTES, process.env.EXPECTED_VERSION, process.env.CHANGELOG_VERSION);
  } else {
    const before =
      process.env.BEFORE_SHA || execFileSync('git', ['rev-parse', 'origin/main'], { encoding: 'utf8' }).trim();
    assert.match(before, /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/, 'Expected a full base commit SHA');
    if (!/^0+$/.test(before)) {
      execFileSync('git', ['cat-file', '-e', `${before}^{commit}`]);
      const hasVersionFile = execFileSync('git', ['ls-tree', '--name-only', before, '--', 'package.json'], {
        encoding: 'utf8',
      }).trim();
      const previous = hasVersionFile
        ? JSON.parse(execFileSync('git', ['show', `${before}:package.json`], { encoding: 'utf8' })).version
        : null;
      if (hasVersionFile) versionParts(previous);
      const current = JSON.parse(readFileSync('package.json', 'utf8'));
      const plan = releasePlan(previous, current.version);
      if (plan) {
        const output = process.env.GITHUB_OUTPUT;
        assert.ok(output, 'GITHUB_OUTPUT is required');
        appendFileSync(output, `version=${plan.version}\ntag=${plan.tag}\n`);
      }
    }
  }
}
