import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { resolve } from 'node:path';
import { test } from 'node:test';
import { promisify } from 'node:util';
import { paletteEntriesVisible } from './peekaboo-capture.mjs';

const execute = promisify(execFile);

test('the Rex palette capture requires the launcher result', () => {
  const entries = [/^Worktree Launcher…$/];
  const search = { role: 'textField', value: 'Worktree Launcher…' };
  assert.equal(paletteEntriesVisible({ ui_elements: [search] }, entries), false);
  const result = { role: 'staticText', label: 'Worktree Launcher…' };
  assert.equal(paletteEntriesVisible({ ui_elements: [search, result] }, entries), true);
});

test('live recording requires explicit foreground consent before launch', async () => {
  for (const [script, ...args] of [
    ['capture-rex-palette.mjs', '--record'],
    ['capture-screenshots.mjs', '--palette', '--record'],
  ]) {
    await assert.rejects(
      execute(process.execPath, [resolve(import.meta.dirname, script), ...args]),
      /--record requires --foreground for live capture/,
    );
  }
});
