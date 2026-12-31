---
name: rex-block-capture
description: Record and verify live Worktree Launcher blocks at mobile and desktop sizes.
---

# Capture Rex Blocks

Use sample checkouts on a disposable Rex server. Drive real keys and check that Rex returns focus to the original pane. Play the video and check that you can read the labels. Close the demo sessions and check the server's session list.

## Dependencies

- Run `mise install` to set up the capture tools. Mise pins Node.js 24.22.2 and FFmpeg 9.1.0. The [recorder](scripts/record-rex-viewport.mjs) uses Node's built-in APIs.
- Install Rex Server and CLI 1.1 or later with Lua block support. The disposable launcher fixture also uses Git, Go, and Worktrunk from the development environment.
- Install Chromium or Chrome for browser capture. Lookup tries `chromium` and `chromium-browser` before Chrome. Set `REX_CAPTURE_CHROMIUM` to choose an executable. The older `REX_CAPTURE_CHROME` override still works. On macOS, the recorder follows symlinks to the app bundle executable.
- Set `REX_CAPTURE_FFMPEG` to choose another FFmpeg executable with `libx264`.
- For native macOS capture, use Rex.app and the signed Peekaboo.app Bridge. Follow the [macOS capture onboarding](../../docs/development.md#command-palette-capture-onboarding) for permissions and tool setup.

## Capture the launcher

Run `mise run capture:rex:block` for the sample repository search and focus restoration flow. It saves a PNG and a silent MP4 in `dist/rex-block-capture/` for each browser viewport:

| Target           | Capture source                               |
| ---------------- | -------------------------------------------- |
| iPhone portrait  | Live Rex launcher tab at 430 × 932 in Chrome |
| iPhone landscape | Live Rex launcher tab at 932 × 430           |
| Linux desktop    | Live Rex launcher overlay at 1280 × 800      |

Run `mise run capture:rex:native` on a Mac for the same flow in Rex.app. See the [Rex capture matrix](../../docs/development.md#rex-block-demos). Label each clip with its source and note any gaps.

## Record another flow

Import `findBrowser`, `findFFmpeg`, and `recordViewport` from the [recorder](scripts/record-rex-viewport.mjs). Look up the tools before starting Rex and pass their paths as `chrome` and `ffmpeg`. Set `video`, `width`, `height`, and `mobile` for the target. The callback receives the measured block and terminal grid, `render(html, overlay)`, and `captureStill(file)`.

Resize the Rex blocks to the measured grid before driving the workflow. Use `rex block capture -b BLOCK --format html --trim` from the disposable server. Set `overlay` when the launcher is frontmost. Save a still separately from the video. Pass an abort signal so the recorder stops Chrome and FFmpeg when interrupted.

Adapted from the [Quick Open capture skill](https://github.com/jeremyhiggs/rex-quick-open/tree/ad5ec6897254ef03822f701fb138a53518be6cbda202beccf5f7c25844bd69f7/skills/rex-block-capture).
