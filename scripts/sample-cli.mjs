import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const execute = promisify(execFile);

export async function clearGitEnvironment(env) {
  const { stdout } = await execute('git', ['rev-parse', '--local-env-vars'], { env });
  for (const key of stdout.trim().split('\n')) delete env[key];
}

export async function goCacheEnvironment() {
  const { stdout } = await execute('go', ['env', '-json', 'GOCACHE', 'GOMODCACHE']);
  return JSON.parse(stdout);
}
