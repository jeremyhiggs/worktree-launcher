import { execFile } from 'node:child_process';
import { mkdir } from 'node:fs/promises';
import { resolve } from 'node:path';
import { promisify } from 'node:util';
import { compilePanel } from './macos/build-panel.mjs';

export async function buildRex(directory) {
  if (process.platform === 'darwin') {
    const output = resolve(directory, 'WorktreeLauncherPanel');
    await mkdir(directory, { recursive: true });
    await compilePanel({ output });
    return output;
  }

  const output = resolve(directory, 'WorktreeLauncherPanel');
  await mkdir(directory, { recursive: true });
  await promisify(execFile)(
    'go',
    ['build', '-tags', 'rex_gui', '-trimpath', '-ldflags=-s -w', '-o', output, './apps/rex/panel'],
    { cwd: resolve(import.meta.dirname, '../..'), env: { ...process.env, CGO_ENABLED: '1' } },
  );
  return output;
}

if (import.meta.main) {
  const [argument] = process.argv.slice(2);
  if (argument) {
    console.error('Usage: mise run build:rex');
    process.exitCode = argument === '--help' && process.argv.length === 3 ? 0 : 1;
  } else {
    try {
      console.log(await buildRex(resolve(import.meta.dirname, '../../dist/rex')));
    } catch (error) {
      console.error(error.stderr?.trim() || error.message);
      process.exitCode = typeof error.code === 'number' ? error.code : 1;
    }
  }
}
