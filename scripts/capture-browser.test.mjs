import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { delimiter, join } from 'node:path';
import { test } from 'node:test';
import { findBrowser } from '../skills/rex-block-capture/scripts/record-rex-viewport.mjs';

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), 'wlr-browser-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  return root;
}

test('capture prefers Chromium across PATH and falls back to Chrome', (t) => {
  const bin = fixture(t);
  const other = join(bin, 'other');
  mkdirSync(other);
  const chrome = join(bin, 'google-chrome');
  const chromium = join(other, 'chromium-browser');
  writeFileSync(chrome, '', { mode: 0o700 });
  const env = { PATH: [bin, other].join(delimiter) };
  assert.equal(findBrowser({ env, platform: 'linux' }), chrome);
  writeFileSync(chromium, '', { mode: 0o700 });
  assert.equal(findBrowser({ env, platform: 'linux' }), chromium);
  assert.equal(findBrowser({ env: { ...env, REX_CAPTURE_CHROME: chrome }, platform: 'linux' }), chrome);
  assert.equal(
    findBrowser({
      env: { ...env, REX_CAPTURE_CHROMIUM: 'chromium-browser', REX_CAPTURE_CHROME: chrome },
      platform: 'linux',
    }),
    chromium,
  );
  assert.throws(
    () => findBrowser({ env: { ...env, REX_CAPTURE_CHROMIUM: 'missing' } }),
    /Cannot run the configured browser/,
  );
});

test('capture resolves a Mac browser symlink to the app bundle executable', (t) => {
  const bin = fixture(t);
  const macos = join(bin, 'Chromium.app', 'Contents', 'MacOS');
  mkdirSync(macos, { recursive: true });
  const executable = join(macos, 'Chromium');
  writeFileSync(executable, '', { mode: 0o700 });
  symlinkSync(executable, join(bin, 'chromium'));
  assert.equal(findBrowser({ env: { PATH: bin }, platform: 'darwin' }), realpathSync(executable));
});

test('capture fails for missing browser and FFmpeg before invoking Rex', (t) => {
  const bin = fixture(t);
  writeFileSync(join(bin, 'rex'), '#!/bin/sh\nprintf "unexpected Rex launch\\n" >&2\nexit 1\n', { mode: 0o700 });
  const demo = join(import.meta.dirname, 'smoke-rex.mjs');
  const run = () =>
    spawnSync(process.execPath, [demo, '--capture-block'], { env: { PATH: bin }, encoding: 'utf8', timeout: 10000 });
  let result = run();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /No Chromium or Chrome executable found on PATH/);
  assert.doesNotMatch(result.stderr, /unexpected Rex launch/);
  writeFileSync(join(bin, 'chromium'), '', { mode: 0o700 });
  result = run();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Cannot run ffmpeg/);
  assert.doesNotMatch(result.stderr, /unexpected Rex launch/);
});
