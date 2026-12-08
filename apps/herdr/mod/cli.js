// Execution stays on the selected machine. The executable never routes between hosts.
async function call(exec, machine, command, operation, args = {}) {
  const options = { on: machine };
  if (operation === 'fetch' || operation === 'create') options.timeout = 600000;
  const result = await exec(command, ['api', '--request', JSON.stringify({ operation, ...args })], options);
  let value;
  try {
    value = JSON.parse(result.stdout);
  } catch {
    throw new Error(
      [
        result.stderr?.trim(),
        'Worktree Launcher CLI is unavailable. Install worktree-launcher on the selected machine and ensure it is on PATH.',
      ]
        .filter(Boolean)
        .join(' '),
    );
  }
  if (value?.error && typeof value.error === 'object') {
    const error = new Error([value.error.message, value.error.hint].filter(Boolean).join(' '));
    error.kind = value.error.kind;
    throw error;
  }
  if (result.code !== 0) throw new Error(result.stderr?.trim() || 'Worktree Launcher CLI failed.');
  return value;
}

const localCLI = 'worktree-launcher';

async function withAvailableCLI(probe, machine) {
  try {
    return await probe(machine ? 'worktree-launcher' : localCLI);
  } catch (error) {
    if (error.kind || (!machine && localCLI !== 'worktree-launcher')) throw error;
    return probe('herdr-worktree-launcher').catch(() => {
      throw error;
    });
  }
}

export const listCLIPrograms = (exec, machine, agents) =>
  withAvailableCLI((command) => call(exec, machine, command, 'programs', { agents }), machine);

export async function connectCLI(exec, machine = null) {
  const { context, invoke } = await withAvailableCLI(async (command) => {
    const invoke = (operation, args) => call(exec, machine, command, operation, args);
    return { context: await invoke('context'), invoke };
  }, machine);
  const opening = new Map();
  function open(request) {
    if (!request.attempt) return invoke('open', { request });
    const current = opening.get(request.attempt),
      program = JSON.stringify(request.launch);
    if (current)
      return current.program === program
        ? current.promise
        : current.promise.then(
            () => open(request),
            () => open(request),
          );
    const promise = invoke('open', { request }).finally(() => opening.delete(request.attempt));
    opening.set(request.attempt, { program, promise });
    return promise;
  }
  if (context.protocol !== 1)
    throw new Error('Update worktree-launcher on the selected machine: unsupported API version.');
  const project = (value) => ({ ...value, machine });
  const request = (value) => {
    if (value.launch?.prompt && !context.initial_prompt)
      throw Object.assign(new Error('Update worktree-launcher on the selected machine to use initial prompts.'), {
        kind: 'launch_invalid',
      });
    return { ...value, core_id: context.core_id, machine, project: project(value.project) };
  };
  const result = (value) => ({ ...value, request: request(value.request) });
  return {
    machine,
    userHome: context.userHome,
    validateRoot: (config) => invoke('validateRoot', { config }),
    directories: (path) => invoke('directories', { path }),
    discover: async (config, refresh = false) => (await invoke('discover', { config, refresh })).map(project),
    project: async (path) => project(await invoke('project', { path })),
    selection: async (path, config = {}) => {
      const value = await invoke('selection', { path, config });
      return { ...value, project: project(value.project) };
    },
    choices: (project) => invoke('choices', { project }),
    remotes: (project) => invoke('remotes', { project }),
    fetch: (project, remote) => invoke('fetch', { project, remote }),
    destination: (project, name) => invoke('destination', { project, name }),
    prepare: async (args) => request(await invoke('prepare', args)),
    create: async (value) => result(await invoke('create', { request: request(value) })),
    inspect: async (request, options = {}) => result(await invoke('inspect', { request, ...options })),
    open: (value) => open(request(value)),
  };
}
