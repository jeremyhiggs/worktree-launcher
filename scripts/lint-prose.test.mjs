import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { test } from 'node:test';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const runner = resolve(import.meta.dirname, 'lint-prose.mjs');

test('prose gate fails on warnings in docs and source comments, not code strings', async (t) => {
  const root = await mkdtemp(join(tmpdir(), 'worktree-prose-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const fixtures = {
    'readme.md': 'PROSE\n',
    'sample.go': '// PROSE\npackage sample\nvar message = "Git is required."\n',
    'sample.lua': '-- PROSE\nlocal message = "Git is required."\n',
    'sample.mjs': '// PROSE\nconst message = "Git is required.";\n',
    'sample.yml': '# PROSE\nmessage: "Git is required."\n',
    'sample.toml': '# PROSE\nmessage = "Git is required."\n',
  };
  const paths = Object.keys(fixtures);
  const write = (prose) =>
    Promise.all(
      Object.entries(fixtures).map(([file, content]) => writeFile(join(root, file), content.replace('PROSE', prose))),
    );
  await write('Git is required.');
  await assert.rejects(execute(process.execPath, [runner, ...paths], { cwd: root }), (error) => {
    assert.equal(error.code, 1);
    for (const file of Object.keys(fixtures)) {
      assert.ok(error.stderr.includes(`${file}:1:`), `Missing warning for ${file}`);
    }
    assert.match(error.stdout, /Vale: 6 finding\(s\)/);
    return true;
  });
  await write('You need Git.');
  const { stdout } = await execute(process.execPath, [runner, ...paths], { cwd: root });
  assert.match(stdout, /Vale: 0 finding\(s\)/);
});
