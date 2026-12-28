import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readdir, realpath, rm, writeFile } from 'node:fs/promises';
import { cpus, tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { parseArgs } from 'node:util';
import { clearGitEnvironment } from './sample-cli.mjs';

const { values } = parseArgs({
  options: {
    repos: { type: 'string', default: '100' },
    worktrees: { type: 'string', default: '10' },
    runs: { type: 'string', default: '5' },
  },
});
const repos = Number(values.repos);
const worktrees = Number(values.worktrees);
const runs = Number(values.runs);
assert.ok(Number.isSafeInteger(repos) && repos > 0, '--repos must be a positive integer');
assert.ok(Number.isSafeInteger(worktrees) && worktrees > 0, '--worktrees must be a positive integer');
assert.ok(Number.isSafeInteger(runs) && runs > 0, '--runs must be a positive integer');
const root = await realpath(await mkdtemp(join(tmpdir(), 'worktree-discovery-benchmark-')));
const projectRoot = join(root, 'projects');
const checkout = join(root, 'workspace');
const home = join(root, 'home');
const cacheHome = join(root, 'cache');
const cache = join(process.platform === 'darwin' ? join(home, 'Library/Caches') : cacheHome, 'worktree-launcher');
const cli = join(root, 'worktree-launcher');
const env = { ...process.env, HOME: home, XDG_CACHE_HOME: cacheHome, XDG_CONFIG_HOME: join(home, '.config') };
const repository = resolve(import.meta.dirname, '..');
const samples = { cold: [], cached: [], refresh: [], search: [], worktreeStatus: [], checkoutIdentity: [] };
const git = (...args) => execFileSync('git', args, { cwd: root, env, stdio: 'inherit' });

function query(request, times) {
  const input = JSON.stringify(request);
  const start = performance.now();
  const result = spawnSync(cli, ['rex-api', '--request', '-'], {
    cwd: root,
    env,
    input,
    encoding: 'utf8',
    maxBuffer: 16 * 1024 * 1024,
    timeout: 120000,
  });
  const elapsed = performance.now() - start;
  if (result.error) throw result.error;
  assert.equal(result.status, 0, result.stderr || result.stdout);
  times.push(elapsed);
  return JSON.parse(result.stdout);
}

const discovery = { operation: 'discover', config: { project_root: projectRoot } };

function median(values) {
  const sorted = values.toSorted((a, b) => a - b);
  const middle = Math.floor(sorted.length / 2);
  return sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2;
}

try {
  await clearGitEnvironment(env);
  Object.assign(env, { GIT_CONFIG_GLOBAL: join(home, '.gitconfig'), GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_COUNT: '0' });
  await mkdir(home);
  execFileSync(join(repository, 'scripts/build-cli.sh'), ['--output', cli], { stdio: 'inherit' });
  for (let i = 0; i < repos; i++) {
    const name = `project-${String(i).padStart(4, '0')}`;
    const path = join(projectRoot, `group-${Math.floor(i / 10)}`, name);
    await mkdir(join(path, 'src/lib'), { recursive: true });
    git('init', '--quiet', '-b', 'main', path);
    await writeFile(join(path, 'package.json'), JSON.stringify({ name }));
  }
  git('init', '--quiet', '-b', 'main', checkout);
  git(
    '-C',
    checkout,
    '-c',
    'user.name=Benchmark',
    '-c',
    'user.email=benchmark@example.invalid',
    '-c',
    'commit.gpgsign=false',
    'commit',
    '--quiet',
    '--allow-empty',
    '-m',
    'Benchmark fixture',
  );
  await writeFile(join(checkout, 'dirty.txt'), 'untracked\n');
  const checkouts = [checkout];
  for (let i = 1; i < worktrees; i++) {
    const branch = `branch-${i}`;
    const path = join(root, branch);
    git('-C', checkout, 'worktree', 'add', '--quiet', '-b', branch, path);
    checkouts.push(path);
  }
  const directories = checkouts.map((path) => join(path, 'src'));
  await Promise.all(directories.map((directory) => mkdir(directory)));
  for (let i = 0; i < runs; i++) {
    await rm(cache, { recursive: true, force: true });
    const cold = query(discovery, samples.cold);
    assert.equal(cold.length, repos);
    assert.equal((await readdir(join(cache, 'projects-v1'))).length, 1, 'Expected one project cache');
    assert.deepEqual(query(discovery, samples.cached), cold);
    assert.deepEqual(query({ ...discovery, refresh: true }, samples.refresh), cold);
    const candidates = cold.map(({ label, path }) => `${label}\t${path}`);
    const matches = query({ operation: 'match_repositories', query: 'prj', candidates }, samples.search);
    assert.deepEqual(
      matches.toSorted((a, b) => a - b),
      candidates.map((_, index) => index + 1),
    );
    const inventory = query({ operation: 'workspaces', path: checkout }, samples.worktreeStatus);
    assert.deepEqual(inventory.checkouts.map(({ path }) => path).toSorted(), checkouts.toSorted());
    for (const row of inventory.checkouts) assert.equal(row.status, row.path === checkout ? 'Dirty' : 'Clean');
    const identities = query({ operation: 'identities', paths: directories }, samples.checkoutIdentity);
    assert.deepEqual(
      directories.map((directory) => identities[directory]?.top),
      checkouts,
    );
  }
  console.log(
    `${repos} Git repos, ${worktrees} worktrees, ${runs} runs per mode. ${process.platform}/${process.arch} (${cpus()[0]?.model})`,
  );
  console.table(
    Object.fromEntries(
      Object.entries(samples).map(([name, times]) => [
        name,
        {
          'median (ms)': median(times).toFixed(2),
          'min (ms)': Math.min(...times).toFixed(2),
          'max (ms)': Math.max(...times).toFixed(2),
        },
      ]),
    ),
  );
  console.log(`Cache hit: ${(median(samples.cold) / median(samples.cached)).toFixed(1)}x faster than cold discovery.`);
} finally {
  await rm(root, { recursive: true, force: true });
}
