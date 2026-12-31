import assert from 'node:assert/strict';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import {
  findBrowser,
  findFFmpeg,
  recordViewport,
  waitFor,
} from '../skills/rex-block-capture/scripts/record-rex-viewport.mjs';
import { withRexTestClient } from './rex-test-client.mjs';

const output = fileURLToPath(new URL('../dist/rex-block-capture/', import.meta.url));
const viewports = [
  { name: 'iphone', platform: 'ios', width: 430, height: 932, mobile: true, bounds: [0, 0, 1, 1] },
  { name: 'iphone-landscape', platform: 'ios', width: 932, height: 430, mobile: true, bounds: [0, 0, 1, 1] },
  { name: 'desktop', platform: 'linux', width: 1280, height: 800, mobile: false, bounds: [0.1, 0.1, 0.8, 0.66] },
];

export function checkCaptureTools() {
  return { chrome: findBrowser(), ffmpeg: findFFmpeg() };
}

export async function captureRexBlock(rex, socket, checkout, tools, publishBranch) {
  const abort = new AbortController();
  const { signal } = abort;
  const interrupt = () => abort.abort();
  process.on('SIGINT', interrupt);
  process.on('SIGTERM', interrupt);
  let session;
  try {
    const source = JSON.parse(
      await rex(
        'new',
        'Capture workspace',
        '--cwd',
        checkout,
        '--shell=none',
        '--json',
        '--',
        '/bin/sh',
        '-c',
        "printf 'Sample workspace\n'; exec sleep 120",
      ),
    );
    session = source.session_id;
    const {
      window_id: originWindow,
      block_ids: [origin],
    } = source.initial_windows[0];
    const scope = (block) => ['-s', session, '-b', block];
    const screen = (block, format = 'text') => rex('block', 'capture', ...scope(block), '--trim', '--format', format);
    const resize = (block, columns, rows) =>
      rex('block', 'call', ...scope(block), 'resize', JSON.stringify({ columns, rows }));
    const key = (block, ...keys) => rex('block', 'send-key', ...scope(block), '--action=press', ...keys);
    const pause = () => delay(750, undefined, { signal });
    const shown = (block, text) => waitFor(async () => (await screen(block)).includes(text), text, signal);
    const view = () => rex('session', 'inspect', session, '--json').then(JSON.parse);

    await shown(origin, 'Sample workspace');
    for (const { name, platform, ...viewport } of viewports) {
      let selected;
      await withRexTestClient(
        socket,
        async (call, nextSelection) => {
          await call('session.attach', { session_id: session });
          await call('client.keymap', {
            actions: [{ name: 'session.select', args: { session_id: 'string', window_id: 'string?' } }],
          });
          const options = {
            ...viewport,
            ...tools,
            signal,
            video: join(output, `launcher-${name}.mp4`),
            sessionTitle: 'Sample workspace',
            blockTitle: 'Worktree Launcher',
          };
          await recordViewport(options, async ({ columns, rows, originColumns, originRows }, render, captureStill) => {
            await resize(origin, originColumns, originRows);
            await render(await screen(origin, 'html'), false);
            await pause();

            const { result } = await call('client.action', {
              action: 'worktrees_menu',
              origin: 'palette',
              session_id: session,
              block_id: origin,
            });
            const [block] = result.block_ids;
            const opened = await view();
            assert.equal(opened.active_window_id, result.window_id);
            assert.equal(
              opened.windows.find(({ window_id }) => window_id === result.window_id)?.focused_block_id,
              block,
            );
            if (viewport.mobile) {
              assert.notEqual(result.window_id, originWindow);
              assert.equal(selected?.block_id, block);
              assert.deepEqual(selected?.args, { session_id: session, window_id: result.window_id });
            } else {
              assert.equal(result.window_id, originWindow);
              assert.ok(result.layer_id);
            }
            await key(block, 'up');
            await shown(block, 'Choose a worktree');
            // A short-lived CLI connection can lose the negotiated grid when it detaches.
            await call('block.method', {
              session_id: session,
              block_id: block,
              method: 'resize',
              args: { columns, rows },
            });
            await waitFor(
              async () => (await screen(block)).trimEnd().split('\n').length === rows,
              `the ${columns} × ${rows} launcher grid`,
              signal,
            );
            await render(await screen(block, 'html'), true);
            await pause();

            await key(block, 'esc');
            await shown(block, 'Find a repository');
            for (const char of 'rmtdm') {
              await key(block, char);
              await render(await screen(block, 'html'), true);
              await delay(100, undefined, { signal });
            }
            await shown(block, '› remote-demo');
            await render(await screen(block, 'html'), true);
            await captureStill(join(output, `launcher-${name}.png`));
            await pause();

            await key(block, 'enter');
            await shown(block, 'Choose a worktree');
            await shown(block, 'Ctrl+R Refresh');
            await render(await screen(block, 'html'), true);
            await captureStill(join(output, `worktrees-${name}.png`));
            await pause();
            const branch = await publishBranch();
            await key(block, 'down', 'ctrl+r');
            await shown(block, '› Open Existing Branch…');
            await render(await screen(block, 'html'), true);
            await pause();
            await key(block, 'enter');
            await shown(block, 'Ctrl+R Fetch');
            await render(await screen(block, 'html'), true);
            await pause();
            await key(block, 'ctrl+r');
            await shown(block, `origin/${branch}`);
            await render(await screen(block, 'html'), true);
            await pause();
            await key(block, ...branch);
            await shown(block, `› origin/${branch}`);
            await render(await screen(block, 'html'), true);
            await captureStill(join(output, `fetch-${name}.png`));
            await pause();
            await key(block, 'enter');
            await shown(block, `refs/remotes/origin/${branch}`);
            await render(await screen(block, 'html'), true);
            await pause();
            await shown(block, 'Ctrl+Q Dismiss');
            if (viewport.mobile) {
              await Promise.all([
                key(block, 'ctrl+q'),
                nextSelection().then(async (event) => {
                  assert.equal(event.block_id, origin);
                  assert.deepEqual(event.args, { session_id: session, window_id: originWindow });
                  await call('client.reply', { call_id: event.call_id, result: {} });
                }),
              ]);
            } else {
              await key(block, 'ctrl+q');
            }
            const restored = await view();
            assert.equal(restored.active_window_id, originWindow);
            assert.equal(restored.windows.length, 1);
            assert.equal(restored.windows[0].focused_block_id, origin);
            assert.ok(restored.windows[0].layers.every(({ layer_id }) => layer_id !== result.layer_id));
            await render(await screen(origin, 'html'), false);
            await pause();
          });
        },
        undefined,
        platform,
        (event) => {
          selected = event;
          return { result: {} };
        },
      );
    }
    console.log(`Rex block captures: ${output}`);
  } finally {
    process.off('SIGINT', interrupt);
    process.off('SIGTERM', interrupt);
    if (session) {
      await rex('kill', session);
      const { sessions } = JSON.parse(await rex('ls', '--json'));
      assert.ok(sessions.every(({ session_id }) => session_id !== session));
    }
  }
}
