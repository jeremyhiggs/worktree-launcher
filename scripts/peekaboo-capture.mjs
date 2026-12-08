import { execFile } from 'node:child_process';
import { copyFile, mkdir, readFile, rmdir, stat, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const bridge = join(homedir(), 'Library/Application Support/Peekaboo/bridge.sock');
const search = 'Worktree Launcher';

async function peekaboo(...args) {
  const { stdout } = await execute('peekaboo', [...args, '--bridge-socket', bridge, '--json'], {
    timeout: 15000,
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

function captureFrame(target, path) {
  return peekaboo('see', ...target, '--no-elements', '--capture-engine', 'modern', '--retina', '--path', path);
}

async function saveMovie({ root, output, name, target, firstFrame }) {
  // Each frame resolves the same PID and window ID at its current bounds. Rex's
  // popup can resize or be excluded from Peekaboo's live-window inventory.
  const frames = [{ file: firstFrame, time: 0 }];
  const start = performance.now();
  const preroll = 1000;
  console.log(`Recording the isolated ${name} window for 9 seconds.`);
  while (performance.now() - start < 9000) {
    const sample = performance.now();
    const file = `movie-frame-${frames.length}.png`;
    try {
      await captureFrame(target, join(root, file));
      frames.push({ file, time: sample - start + preroll });
    } catch (error) {
      if (!error.message.includes('target changed owner, process generation, or bounds')) throw error;
    }
    await delay(Math.max(0, 250 - (performance.now() - sample)));
  }
  if (frames.length === 1) throw new Error('Peekaboo could not capture the filtered palette for the movie.');

  let width = 0;
  let height = 0;
  const manifest = ['ffconcat version 1.0'];
  for (const [index, { file, time }] of frames.entries()) {
    const png = await readFile(join(root, file));
    width = Math.max(width, png.readUInt32BE(16));
    height = Math.max(height, png.readUInt32BE(20));
    const end = frames[index + 1]?.time ?? 10000;
    manifest.push(`file '${file}'`, `duration ${((end - time) / 1000).toFixed(3)}`);
  }
  manifest.push(`file '${frames.at(-1).file}'`);
  await writeFile(join(root, 'movie.ffconcat'), `${manifest.join('\n')}\n`);

  const canvas = `pad=${width + (width % 2)}:${height + (height % 2)}:(ow-iw)/2:(oh-ih)/2`;
  const video = `${name}.mp4`;
  await execute(
    'ffmpeg',
    [
      '-loglevel',
      'error',
      '-f',
      'concat',
      '-i',
      'movie.ffconcat',
      '-vf',
      canvas,
      '-r',
      '24',
      '-c:v',
      'libx264',
      '-pix_fmt',
      'yuv420p',
      '-movflags',
      '+faststart',
      '-an',
      video,
    ],
    { cwd: root, timeout: 30000 },
  );
  const destination = join(output, video);
  await copyFile(join(root, video), destination);
  console.log(destination);
}

export async function capturePalette({ app, root, output, name, foreground, record, open, dialog = false, canType }) {
  const pid = String(app.pid);
  const main = await waitForWindow(app, 'AXStandardWindow', foreground);
  if (foreground) await peekaboo('window', 'focus', '--pid', pid, '--window-id', String(main.window_id), '--verify');
  await open();
  const window = dialog ? await waitForWindow(app, 'AXSystemDialog', foreground, main.window_id) : main;
  const target = ['--pid', pid, '--window-id', String(window.window_id)];
  const firstFrame = 'movie-frame-0.png';
  if (record) await captureFrame(target, join(root, firstFrame));
  const probe = join(root, `${name}.png`);
  const screenshot = () =>
    peekaboo('see', ...target, '--capture-engine', 'modern', '--retina', '--ocr', '--path', probe);
  const paletteVisible = (observation) => {
    const labels = JSON.stringify(observation.ui_elements ?? []);
    return /Worktree Launcher/i.test(labels) && /Launch Panel/i.test(labels);
  };

  const state = await peekaboo('see', ...target, '--tree', '--no-screenshot').catch((error) => {
    if (foreground || !error.message.includes('AX tree incomplete')) throw error;
    return null;
  });
  const searchField = state?.ui_elements?.find(
    (field) => field.is_value_settable && field.role === 'textField' && /search|command/i.test(field.label ?? ''),
  );
  if (searchField && state.snapshot_id) {
    await peekaboo(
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
    await peekaboo('type', search, ...target, '--accept-dispatched');
  } else {
    console.log(`Type “${search}” in the isolated app’s command palette (PID ${pid}).`);
  }

  const deadline = Date.now() + (searchField || canType ? 5000 : 60000);
  for (let observation = await screenshot(); !paletteVisible(observation); observation = await screenshot()) {
    if (Date.now() >= deadline) {
      await writeFile(join(root, 'palette-observation.json'), JSON.stringify(observation, null, 2));
      throw new Error('The capture does not show the Worktree Launcher command palette.');
    }
    await delay(500);
  }
  await mkdir(output, { recursive: true });
  const destination = join(output, basename(probe));
  await copyFile(probe, destination);
  console.log(destination);

  if (record) await saveMovie({ root, output, name, target, firstFrame });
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
    // The Rex action waits for the user's picker choice. Capture while it is
    // pending; do not select a checkout or create a worktree in this scene.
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
          // A popup can disappear or resize between enumeration and capture.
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
