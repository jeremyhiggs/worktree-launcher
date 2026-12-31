import { spawnSync } from 'node:child_process';
import { join, resolve } from 'node:path';

const root = resolve(import.meta.dirname, '..');
const config = join(root, '.vale.ini');
const paths = process.argv.slice(2).map((path) => resolve(path));
const scope = [
  'AGENTS.md',
  'README.md',
  'CHANGELOG.md',
  'RECIPE.md',
  'docs',
  'apps',
  'packages',
  'scripts',
  'skills',
  '.github',
  'version.go',
  'mise.toml',
  'mise.capture.toml',
  '.stylua.toml',
  '.golangci.yml',
  '.markdownlint-cli2.yaml',
  '.vale/styles/config/views/SourceComments.yml',
];
const sync = spawnSync('vale', ['--no-global', '--config', config, 'sync', '--if-needed'], {
  cwd: root,
  stdio: 'inherit',
});
if (sync.error) throw sync.error;
if (sync.status !== 0) process.exit(sync.status ?? 1);

const result = spawnSync(
  'vale',
  ['--no-global', '--config', config, '--no-exit', '--output=JSON', ...(paths.length ? paths : scope)],
  {
    cwd: root,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'inherit'],
    maxBuffer: 16 * 1024 * 1024,
  },
);
if (result.error) throw result.error;
if (result.status !== 0) process.exit(result.status ?? 1);
const files = JSON.parse(result.stdout);
let count = 0;
for (const [path, alerts] of Object.entries(files)) {
  for (const alert of alerts) {
    console.error(`${path}:${alert.Line}:${alert.Span[0]}: ${alert.Severity} ${alert.Check}: ${alert.Message}`);
    count++;
  }
}
console.log(`Vale: ${count} finding(s).`);
process.exitCode = count ? 1 : 0;
