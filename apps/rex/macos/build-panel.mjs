import { execFile } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const sourcePath = (path) => fileURLToPath(new URL(path, import.meta.url));

export async function compilePanel({ output, screenshots = false } = {}) {
  if (process.platform !== 'darwin') throw new Error('The Rex SwiftUI panel requires macOS.');
  const { stdout: sdk } = await execute('xcrun', ['--sdk', 'macosx', '--show-sdk-version']);
  if (!(Number.parseInt(sdk, 10) >= 26))
    throw new Error('The Rex SwiftUI panel requires Xcode or Command Line Tools with the macOS 26 SDK or newer.');

  const arch = process.arch === 'x64' ? 'x86_64' : process.arch;
  const sources = ['WorktreeLauncherApp.swift', 'LauncherPanel.swift', 'RexBackend.swift'].map(sourcePath);
  const fixture = ['-D', 'WORKTREE_LAUNCHER_SCREENSHOTS', sourcePath('../../../scripts/fixtures/rex-screenshot.swift')];
  const compile = async (args) => {
    const { stderr } = await execute(
      'xcrun',
      ['--sdk', 'macosx', 'swiftc', '-swift-version', '6', '-target', `${arch}-apple-macos15.0`, ...sources, ...args],
      { timeout: 120000 },
    );
    if (stderr) process.stderr.write(stderr);
  };

  if (output) {
    await compile(['-O', '-o', output, ...(screenshots ? fixture : [])]);
    return;
  }
  const typecheck = ['-typecheck', '-module-cache-path', sourcePath('../../../dist/swift-module-cache')];
  await compile(typecheck);
  await compile([...typecheck, ...fixture]);
}

if (import.meta.main) {
  try {
    await compilePanel();
  } catch (error) {
    console.error(error.stderr?.trim() || error.message);
    process.exitCode = typeof error.code === 'number' ? error.code : 1;
  }
}
