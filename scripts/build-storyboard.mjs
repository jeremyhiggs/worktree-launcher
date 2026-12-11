import { execFileSync } from 'node:child_process';
import { mkdir } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { parseArgs } from 'node:util';

const root = resolve(import.meta.dirname, '..');
const { values } = parseArgs({ options: { output: { type: 'string' } } });
const destination = resolve(values.output ?? join(root, '.artifacts/screenshots/worktree-launcher-storyboard.mp4'));
const screenshots = join(root, 'docs/screenshots');
const scenes = [
  ['rex/rex-command-palette.png', 'Open Worktree Launcher from the Rex palette'],
  ['rex/local-only-checkout.png', 'Reuse the daily project cache or refresh on demand'],
  ['rex/local-only-base-branch.png', 'Choose local main without a remote — go back with Back'],
  ['rex/rex-launcher.png', 'Refresh projects from the Rex desktop panel'],
  ['herdr/new-branch.png', 'Herdr uses the same daily project cache'],
];
const args = ['-hide_banner', '-loglevel', 'error', '-nostdin', '-y'];
const filters = [];
const font = '/System/Library/Fonts/Supplemental/Arial.ttf';
for (const [index, [file, caption]] of scenes.entries()) {
  args.push('-loop', '1', '-framerate', '30', '-t', '4', '-i', join(screenshots, file));
  filters.push(
    `[${index}:v]scale=1120:740:force_original_aspect_ratio=decrease,pad=1280:900:(ow-iw)/2:(oh-ih)/2:color=0x151924,setsar=1,` +
      `drawtext=fontfile='${font}':text='WORKTREE LAUNCHER  |  SCREENSHOT STORYBOARD':fontsize=26:fontcolor=white:x=(w-tw)/2:y=24,` +
      `drawtext=fontfile='${font}':text='${caption}':fontsize=30:fontcolor=white:x=(w-tw)/2:y=h-48[v${index}]`,
  );
}
filters.push(`${scenes.map((_, index) => `[v${index}]`).join('')}concat=n=${scenes.length}:v=1:a=0[out]`);
await mkdir(dirname(destination), { recursive: true });
execFileSync(
  'ffmpeg',
  [
    ...args,
    '-filter_complex_threads',
    '1',
    '-filter_complex',
    filters.join(';'),
    '-map',
    '[out]',
    '-c:v',
    'libx264',
    '-pix_fmt',
    'yuv420p',
    '-movflags',
    '+faststart',
    '-an',
    destination,
  ],
  { stdio: 'inherit' },
);
console.log(destination);
