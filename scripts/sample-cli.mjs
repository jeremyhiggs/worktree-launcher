import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

export async function clearGitEnvironment(env) {
  const { stdout } = await promisify(execFile)('git', ['rev-parse', '--local-env-vars'], { env });
  for (const key of stdout.trim().split('\n')) delete env[key];
}
