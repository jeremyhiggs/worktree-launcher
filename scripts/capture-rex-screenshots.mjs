import { execFile } from 'node:child_process';
import { copyFile, mkdir, mkdtemp, realpath, rm } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs, promisify } from 'node:util';
import { compilePanel } from '../apps/rex/macos/build-panel.mjs';
import { clearGitEnvironment } from './sample-cli.mjs';

if (process.platform !== 'darwin') throw new Error('Capturing the Rex SwiftUI launcher requires macOS.');

const repository = fileURLToPath(new URL('..', import.meta.url));
const execute = promisify(execFile);
const { values } = parseArgs({ options: { output: { type: 'string' } } });
const output = resolve(values.output ?? join(repository, '.artifacts/screenshots/rex'));
const root = await realpath(await mkdtemp('/tmp/wl-rex-shot-'));
const projects = join(root, 'projects');
const project = join(projects, 'sample-api');
const worktrees = join(root, 'worktrees');
const checkout = join(worktrees, 'sample-api-pagination');
const contents = join(root, 'Worktree Launcher.app/Contents');
const binaries = join(contents, 'MacOS');
const panel = join(binaries, 'WorktreeLauncherPanel');
const module = join(repository, 'apps/rex');
const env = { ...process.env, HOME: join(root, 'home'), XDG_CACHE_HOME: join(root, 'cache') };
const run = (command, args, timeout = 30000, environment = env) =>
  execute(command, args, { cwd: root, env: environment, timeout });

try {
  await clearGitEnvironment(env);
  await mkdir(binaries, { recursive: true });
  await compilePanel({ output: panel, screenshots: true });
  await Promise.all([projects, worktrees, output, env.HOME].map((path) => mkdir(path, { recursive: true })));
  await run('git', ['clone', '--quiet', '--single-branch', '--no-tags', '--no-hardlinks', repository, project]);
  await run('git', ['-C', project, 'switch', '--quiet', '-C', 'main']);
  await run('git', ['-C', project, 'worktree', 'add', '--quiet', '-b', 'feature/pagination', checkout, 'main']);
  await copyFile(join(module, 'Info.plist'), join(contents, 'Info.plist'));
  await run(join(repository, 'scripts/build-cli.sh'), ['--output', join(binaries, 'worktree-launcher')], 120000);

  for (const [file, current, branch] of [
    ['rex-launcher.png', project, 'refs/heads/main'],
    ['current-checkout.png', checkout, 'refs/heads/feature/pagination'],
  ]) {
    const path = join(output, file);
    const request = {
      project_root: projects,
      worktree_root: worktrees,
      current,
      instance_id: 'screenshot',
      session_id: 'screenshot',
    };
    await run(panel, ['rex-panel', '--request', JSON.stringify(request)], 25000, {
      ...env,
      WORKTREE_LAUNCHER_SCREENSHOT_FILE: path,
      WORKTREE_LAUNCHER_SCREENSHOT_BRANCH: branch,
    });
    console.log(path);
  }
} catch (error) {
  console.error(error.stderr?.trim() || error.message);
  process.exitCode = 1;
} finally {
  await rm(root, { recursive: true, force: true });
}
