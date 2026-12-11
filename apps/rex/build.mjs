import { execFile } from 'node:child_process';
import { copyFile, mkdir } from 'node:fs/promises';
import { resolve } from 'node:path';
import { parseArgs, promisify } from 'node:util';
import { compilePanel } from './macos/build-panel.mjs';

export async function buildRex(directory) {
  if (process.platform === 'darwin') {
    const bundle = resolve(directory, 'Worktree Launcher.app');
    const contents = resolve(bundle, 'Contents');
    const bin = resolve(contents, 'MacOS');
    await mkdir(bin, { recursive: true });
    await compilePanel({ output: resolve(bin, 'WorktreeLauncherPanel') });
    await copyFile(resolve(import.meta.dirname, 'Info.plist'), resolve(contents, 'Info.plist'));
    return bundle;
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
  try {
    const { values } = parseArgs({ options: { output: { type: 'string' }, help: { type: 'boolean' } } });
    if (values.help) console.log('Usage: mise run build:rex -- [--output DIRECTORY]');
    else console.log(await buildRex(resolve(values.output ?? resolve(import.meta.dirname, '../../dist/libexec'))));
  } catch (error) {
    console.error(error.stderr?.trim() || error.message);
    process.exitCode = typeof error.code === 'number' ? error.code : 1;
  }
}
