import { execFile } from 'node:child_process';
import { copyFile, mkdir, rm, rmdir, stat, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const bridge = join(homedir(), 'Library/Application Support/Peekaboo/bridge.sock');
const search = 'Worktree Launcher';

function peekaboo(...args) {
  return peekabooWithSignal(undefined, ...args);
}

async function peekabooWithSignal(signal, ...args) {
  const { stdout } = await execute('peekaboo', [...args, '--bridge-socket', bridge, '--json'], {
    timeout: 15000,
    signal,
    maxBuffer: 4 * 1024 * 1024,
  }).catch((error) => {
    if (error.stdout?.trim().startsWith('{')) return error;
    throw error;
  });
  const result = JSON.parse(stdout);
  if (!result.success) throw new Error(result.error?.message ?? 'Peekaboo could not complete the request.');
  return result.data;
}

export async function acquireCaptureDesktop() {
  if (process.platform !== 'darwin' || process.env.CI) {
    throw new Error('Palette capture runs only on a logged-in macOS desktop outside CI.');
  }
  if (!(await stat(bridge).catch(() => null))?.isSocket()) {
    throw new Error('Install and open the signed Peekaboo.app for capture onboarding. See docs/development.md.');
  }
  const status = await peekaboo('permissions', 'status');
  if (status.source !== 'bridge') throw new Error('Capture requires the Peekaboo.app Bridge.');
  const missing = status.permissions.filter((permission) => permission.isRequired && !permission.isGranted);
  if (missing.length) throw new Error(`Grant ${missing.map(({ name }) => name).join(', ')} to Peekaboo.app.`);

  const lock = `/private/tmp/multiplexer-capture-${process.getuid()}.lock`;
  try {
    await mkdir(lock, { mode: 0o700 });
  } catch (error) {
    if (error.code !== 'EEXIST') throw error;
    throw new Error(`Another capture owns the desktop (${lock}).`);
  }
  return {
    release: () => rmdir(lock),
    canType: status.permissions.some(({ name, isGranted }) => name === 'Event Synthesizing' && isGranted),
  };
}

export async function copyCaptureApp(installed, destination, bundleIdentifier, foreground) {
  await execute('/usr/bin/ditto', [installed, destination]);
  const plist = join(destination, 'Contents/Info.plist');
  const settings = JSON.parse((await execute('/usr/bin/plutil', ['-convert', 'json', '-o', '-', plist])).stdout);
  for (const key of ['CFBundleURLTypes', 'NSServices', 'NSDockTilePlugIn', 'NSUserActivityTypes']) delete settings[key];
  settings.CFBundleIdentifier = bundleIdentifier;
  if (!foreground) settings.LSUIElement = true;
  settings.SUEnableAutomaticChecks = false;
  await writeFile(plist, JSON.stringify(settings));
  await execute('/usr/bin/plutil', ['-convert', 'xml1', plist]);
  await execute('/usr/bin/codesign', ['--force', '--sign', '-', destination]);
  return join(destination, 'Contents/MacOS', settings.CFBundleExecutable);
}

async function waitForWindow(app, subrole, foreground, excludeWindowID) {
  const pid = String(app.pid);
  const deadline = Date.now() + 12000;
  let inventory;
  while (Date.now() < deadline) {
    if (app.exitCode !== null || app.signalCode !== null) throw new Error('The disposable app exited.');
    inventory = await peekaboo('window', 'list', '--pid', pid);
    const windows = inventory.windows.filter(
      (window) =>
        window.is_on_screen && window.window_id !== excludeWindowID && (!window.subrole || window.subrole === subrole),
    );
    if (windows.length > 1) throw new Error(`Expected one disposable window of type ${subrole}.`);
    if (windows.length === 1 && inventory.target_application_info?.pid === app.pid) return windows[0];
    await delay(250);
  }
  const roles = inventory?.windows.map(
    ({ subrole, is_on_screen }) => `${subrole ?? 'Window'} (${is_on_screen ? 'visible' : 'hidden'})`,
  );
  const retry = foreground ? '' : ' Pass --foreground if you can let the demo app take focus.';
  throw new Error(
    `The disposable app did not open a visible ${subrole} window. Windows: ${roles?.join(', ')}.${retry}`,
  );
}

async function recordPalette({ app, main, root, output, name, capture, windowOrder, window }) {
  const getWindows = async () => JSON.parse((await execute(windowOrder, [], { timeout: 3000 })).stdout);
  const initial = await getWindows();
  const original = initial.windows.find((window) => window.id === main.window_id && window.pid === app.pid);
  if (!original) throw new Error('The disposable window is not visible to the native recorder.');
  const { x, y, width, height } = original;
  const left = Math.ceil(x + 8);
  const top = Math.ceil(y + 8);
  const right = Math.floor(x + width - 8);
  const bottom = Math.floor(y + height - 8);
  const region = [left, top, right - left, bottom - top];
  if (!region.every(Number.isFinite) || region[2] <= 0 || region[3] <= 0) {
    throw new Error('The disposable window has invalid screen bounds.');
  }

  async function checkWindow() {
    const { frontmost, windows } = await getWindows();
    const index = windows.findIndex((window) => window.id === main.window_id && window.pid === app.pid);
    if (index < 0 || frontmost !== app.pid) {
      throw new Error('The disposable app lost focus. Keep it in front until recording ends.');
    }
    const current = windows[index];
    if (current.x !== x || current.y !== y || current.width !== width || current.height !== height) {
      throw new Error('The disposable window moved or resized during recording.');
    }
    if (window.window_id !== main.window_id) {
      const popup = windows.find((w) => w.id === window.window_id && w.pid === app.pid);
      if (
        popup &&
        (popup.x < left || popup.y < top || popup.x + popup.width > right || popup.y + popup.height > bottom)
      ) {
        throw new Error('A popup extends outside the recorded window.');
      }
    }
    for (const w of windows.slice(0, index)) {
      const overlaps = w.x < right && w.y < bottom && w.x + w.width > left && w.y + w.height > top;
      if (w.pid !== app.pid && overlaps) throw new Error('Another app covers the recording area.');
      if (
        w.pid === app.pid &&
        overlaps &&
        (w.x < left || w.y < top || w.x + w.width > right || w.y + w.height > bottom)
      ) {
        throw new Error('A popup extends outside the recorded window.');
      }
    }
  }

  await checkWindow();
  const raw = join(root, 'live.mov');
  const video = join(root, `${name}.mp4`);
  const duration = 25;
  const controller = new AbortController();
  let settled = false;
  let guardError;
  const started = Date.now();
  const recording = execute('/usr/sbin/screencapture', ['-v', `-V${duration}`, `-R${region.join(',')}`, '-x', raw], {
    signal: controller.signal,
    timeout: (duration + 10) * 1000,
  })
    .then(
      () => null,
      (error) => error,
    )
    .finally(() => {
      settled = true;
    });
  const monitor = (async () => {
    try {
      while (!settled) {
        await checkWindow();
        await delay(200);
      }
    } catch (error) {
      guardError = error;
      controller.abort();
    }
  })();

  try {
    await delay(1800, undefined, { signal: controller.signal });
    if (settled || guardError)
      throw guardError ?? new Error('Native recording did not start. Check Screen Recording access.');
    console.log(`Recording the isolated ${name} window. Keep it in front until the task ends.`);
    const probe = await capture({
      signal: controller.signal,
      check: async () => {
        if (guardError) throw guardError;
        if (settled) throw new Error('The recording ended before the demo.');
        await checkWindow();
      },
    });
    if (guardError) throw guardError;
    console.log('You can navigate the demo palette for the next 9 seconds. Keep the demo in front.');
    await delay(9000, undefined, { signal: controller.signal });
    await checkWindow();
    const elapsed = (Date.now() - started) / 1000;
    if (elapsed >= duration) throw new Error('The demo outlasted the recording.');
    const error = await recording;
    await monitor;
    if (guardError) throw guardError;
    if (error) throw new Error('Native recording failed. Check Screen Recording access.', { cause: error });
    await execute(
      'ffmpeg',
      [
        '-loglevel',
        'error',
        '-nostdin',
        '-y',
        '-ss',
        '1',
        '-i',
        raw,
        '-t',
        (elapsed - 1).toFixed(2),
        '-vf',
        "fps=30,scale='min(1280,iw)':-2,pad=ceil(iw/2)*2:ceil(ih/2)*2",
        '-c:v',
        'libx264',
        '-pix_fmt',
        'yuv420p',
        '-movflags',
        '+faststart',
        '-an',
        video,
      ],
      { timeout: 30000 },
    );
    await mkdir(output, { recursive: true });
    const destination = join(output, basename(video));
    await copyFile(video, destination);
    await copyFile(probe, join(output, basename(probe)));
    console.log(destination);
  } catch (error) {
    throw guardError ?? error;
  } finally {
    if (!settled) controller.abort();
    await recording;
    await monitor;
    await rm(raw, { force: true });
    await rm(video, { force: true });
  }
}

export async function capturePalette({ app, root, output, name, foreground, record, open, dialog = false, canType }) {
  if (record && !foreground) throw new Error('--record requires --foreground for live capture.');
  const pid = String(app.pid);
  let windowOrder;
  if (record) {
    windowOrder = join(root, 'capture-window-order');
    await execute(
      'xcrun',
      ['swiftc', join(import.meta.dirname, 'fixtures/capture-window-order.swift'), '-o', windowOrder],
      { timeout: 60000 },
    );
  }
  let main = await waitForWindow(app, 'AXStandardWindow', foreground);
  if (foreground) await peekaboo('window', 'focus', '--pid', pid, '--window-id', String(main.window_id), '--verify');
  if (record) main = await waitForWindow(app, 'AXStandardWindow', foreground);
  await open();
  const window = dialog ? await waitForWindow(app, 'AXSystemDialog', foreground, main.window_id) : main;
  const target = ['--pid', pid, '--window-id', String(window.window_id)];
  const probe = join(root, `${name}.png`);
  const state =
    record && canType
      ? null
      : await peekaboo('see', ...target, '--tree', '--no-screenshot').catch((error) => {
          if (foreground || !error.message.includes('AX tree incomplete')) throw error;
          return null;
        });
  const searchField = state?.ui_elements?.find(
    (field) => field.is_value_settable && field.role === 'textField' && /search|command/i.test(field.label ?? ''),
  );
  if (record && !searchField && !canType)
    throw new Error('Live recording needs Accessibility input or Event Synthesizing.');
  const capture = async (recording) => {
    const read = (...args) => peekabooWithSignal(recording?.signal, ...args);
    const screenshot = () => read('see', ...target, '--capture-engine', 'modern', '--retina', '--ocr', '--path', probe);
    const paletteVisible = (observation) => {
      const labels = JSON.stringify(observation.ui_elements ?? []);
      return /Worktree Launcher/i.test(labels) && /Launch Panel/i.test(labels);
    };
    await recording?.check();
    if (searchField && state.snapshot_id) {
      await read(
        'set-value',
        search,
        '--on',
        searchField.id,
        '--snapshot',
        state.snapshot_id,
        '--input-strategy',
        'actionOnly',
      );
    } else if (canType) {
      await read('type', search, ...target, '--accept-dispatched', ...(recording ? ['--delay', '80ms'] : []));
    } else {
      console.log(`Type “${search}” in the isolated app’s command palette (PID ${pid}).`);
    }
    await recording?.check();
    const deadline = Date.now() + (searchField || canType ? 5000 : 60000);
    for (let observation = await screenshot(); !paletteVisible(observation); observation = await screenshot()) {
      if (Date.now() >= deadline) {
        await writeFile(join(root, 'palette-observation.json'), JSON.stringify(observation, null, 2));
        throw new Error('The capture does not show the Worktree Launcher command palette.');
      }
      await recording?.check();
      await delay(500, undefined, { signal: recording?.signal });
    }
    return probe;
  };
  if (record) await recordPalette({ app, main, root, output, name, capture, windowOrder, window });
  else {
    await capture();
    await mkdir(output, { recursive: true });
    const destination = join(output, basename(probe));
    await copyFile(probe, destination);
    console.log(destination);
  }
}

// Capture a local-only picker from the actual Rex action.
export async function captureRexPicker({ scene, app, root, output, foreground, open }) {
  const filename = scene === 'branch' ? 'local-only-base-branch.png' : 'local-only-checkout.png';
  const required =
    scene === 'branch' ? ['Choose starting branch', 'main', 'Back'] : ['Use current checkout', 'Refresh projects'];
  const pid = String(app.pid);
  await waitForWindow(app, 'AXStandardWindow', foreground);
  // A newly connected client can still be creating or resizing its window.
  await delay(1300);
  for (let attempt = 0; attempt < 4; attempt++) {
    let main = await waitForWindow(app, 'AXStandardWindow', foreground);
    if (foreground) {
      for (let tries = 0; tries < 3; tries++) {
        main = await waitForWindow(app, 'AXStandardWindow', foreground);
        try {
          await peekaboo('window', 'focus', '--pid', pid, '--window-id', String(main.window_id), '--verify');
          break;
        } catch (error) {
          if (tries === 2) {
            // No keyboard or mouse input follows. The action targets the private
            // Rex server, and the screenshot still verifies the exact app PID.
            console.warn(`Could not verify focus: ${error.message}`);
          } else {
            await delay(400);
          }
        }
      }
    }
    // The Rex action waits for the user's picker choice. Capture during that
    // wait. Do not pick a checkout or create a worktree in this scene.
    let finished = false;
    let actionError;
    void open()
      .catch((error) => {
        actionError = error;
      })
      .finally(() => {
        finished = true;
      });
    const deadline = Date.now() + 10000;
    while (Date.now() < deadline) {
      const inventory = await peekaboo('window', 'list', '--pid', pid);
      if (inventory.target_application_info?.pid !== app.pid) throw new Error('Disposable Rex app identity changed.');
      for (const window of inventory.windows.filter((w) => w.is_on_screen && w.window_id !== main.window_id)) {
        const path = join(root, filename);
        let observation;
        try {
          observation = await peekaboo(
            'see',
            '--pid',
            pid,
            '--window-id',
            String(window.window_id),
            '--capture-engine',
            'modern',
            '--retina',
            '--ocr',
            '--path',
            path,
          );
        } catch {
          // A popup can close or resize after we list it and before we capture it.
          continue;
        }
        const labels = JSON.stringify(observation.ui_elements ?? []);
        if (!required.every((label) => labels.includes(label))) continue;
        if (/Fetch remote branches/i.test(labels))
          throw new Error('Local-only repository must not offer remote fetch.');
        await mkdir(output, { recursive: true });
        const destination = join(output, basename(path));
        await copyFile(path, destination);
        console.log(destination);
        return;
      }
      if (finished) break;
      await delay(100);
    }
    if (actionError) throw actionError;
    if (!finished) throw new Error('The picker stayed open but could not be captured.');
    await delay(500);
  }
  throw new Error('The disposable Rex picker dismissed before capture. Try --foreground with the display unlocked.');
}
