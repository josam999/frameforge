<p align="center">
  <img src="web/logo.svg" alt="FrameForge logo" width="112">
</p>

<h1 align="center">FrameForge</h1>

<p align="center">
  <b>From a script to a finished short video, on your own machine or phone.</b><br>
  One Go binary. No database. ffmpeg renders. Arabic-first dashboard with correct RTL captions.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> &middot;
  <a href="#run-it-on-your-phone-or-another-device">Phone (Termux)</a> &middot;
  <a href="#the-play_farm-shortcut-termux">play_farm</a> &middot;
  <a href="#verified-quick-start-what-was-actually-tested">What was tested</a> &middot;
  <a href="#features">Features</a>
</p>

## Screenshots

Taken from the running app with a test project (a 3 scene Arabic script, stock footage from Pixabay, free Google voice). No API keys or personal data are visible. Headless Chrome cannot play H.264, so the video boxes show real frames taken from the rendered `output.mp4`.

<p align="center">
  <img width="860" src="docs/screenshots/project.svg" alt="A finished project: scenes, keywords and the video preview"><br>
  <sub>Project page: run, preview, download the video and SRT, edit every scene</sub>
</p>

<table>
  <tr>
    <td align="center"><img width="420" src="docs/screenshots/new-project.svg" alt="New project: write a script or give an idea"><br><sub>New project: paste a script, or give an idea or an article link</sub></td>
    <td align="center"><img width="420" src="docs/screenshots/settings.svg" alt="Settings: API key fields (empty)"><br><sub>Settings: where the API keys go (shown empty)</sub></td>
  </tr>
</table>

<p align="center">
  <img width="300" src="docs/screenshots/mobile.svg" alt="The same project at phone width"><br>
  <sub>The same project at phone width (390 px)</sub>
</p>

## Features

- Scene planning from a script, with keywords per scene
- Script generation from an idea or an article link
- Stock footage from Pexels/Pixabay, or your own video/image per scene
- Narration with ElevenLabs, per-scene voice, free fallback voice
- Transitions, whoosh sound effects, background music library with ducking
- Captions are the main feature. Dashboard controls for style (karaoke, word-by-word, box, classic), font (installed, one-click downloads, or upload your own), size, colors (text, active word, outline, box), outline width, box opacity, position (top/middle/bottom), animation (pop, fade, slide), bold and uppercase, with a live preview and a real ffmpeg preview frame. Set them globally in Settings, or override them for one video on its project page. Arabic is shaped correctly through libass.
- Video templates (reels, shorts, explainer, square) and saved style presets
- Fast silent preview (360p) for one scene or the whole video
- Edit, add, delete and reorder scenes; rename, cancel, delete projects
- Batch queue: many scripts, one after another
- `.srt` export
- Direct upload to YouTube (private by default) and TikTok (sent to your app inbox as a draft)
- Performance profiles: auto, low, high, and **phone** (480p, 20 fps, ultrafast, ffmpeg capped to 2 threads) for Termux or low-memory devices
- Staged, resumable rendering: scene clips and narration are cached per scene, so a stopped render continues where it stopped and editing one scene re-renders only that scene. Per-stage progress (with how many came from the cache) shows in the dashboard
- Optional hardware video encoding (Settings > Performance): tested on your device, falls back to the normal encoder if it fails. It is not supported everywhere
- Voice picker and ElevenLabs voice cloning, with a default voice per language (narration language only, there is no translation feature)
- Music that follows the scene mood (tag each track, the bed crossfades by mood)
- Script analysis: scores the hook in the first 3 seconds and suggests a scene split
- Branding: logo watermark plus a fixed intro/outro on every video, off per project if you want
- Watch folder: drop a `.txt`/`.md` script in a folder and it queues itself (done/ and failed/ subfolders)
- Per-video report: duration, which services were used, rough cost per service

## Quick start

Requirements: Go 1.23 or newer (to build), and ffmpeg and ffprobe on PATH (for styled captions ffmpeg needs libass).

```
go build -o frameforge ./cmd/frameforge
./frameforge                      # http://127.0.0.1:8080
./frameforge -addr 0.0.0.0:8080   # open from another device
./frameforge -data mydata         # data directory (default ./data)
./frameforge -demo                # seed a demo project
```

Or without building: `go run ./cmd/frameforge`. On start it checks that ffmpeg and ffprobe work and says so if not. On Termux the packages are `pkg install golang ffmpeg`.

## Run it on your phone or another device

Two ways. Pick one.

### A. On the phone itself (Android, Termux)

Install Termux from F-Droid (the Play Store version is outdated and breaks package installs). Then open Termux and run these steps in order.

1. Update Termux first. Skipping this is the usual cause of the ffmpeg "link error":
   ```
   pkg update && pkg upgrade -y
   ```
   If it asks a question about config files, press Enter to keep the default.
2. Install the tools:
   ```
   pkg install -y golang ffmpeg unzip
   ```
3. Give Termux access to your phone storage (tap Allow when asked):
   ```
   termux-setup-storage
   ```
4. Get the code. This repository is private, so `git clone` asks for a password and GitHub rejects your normal password. Use the ZIP instead:
   - In the phone browser, sign in to GitHub and open https://github.com/josam999/frameforge
   - Tap **Code** > **Download ZIP** (on a phone, if you do not see it, switch the browser to "Desktop site").
   - Back in Termux:
     ```
     cp ~/storage/downloads/frameforge-main.zip ~/
     unzip -o ~/frameforge-main.zip
     cd ~/frameforge-main
     ```
   If the file has another name (for example `frameforge-main (1).zip`), run `ls ~/storage/downloads` and use that name.
5. Build and run:
   ```
   go build -o frameforge ./cmd/frameforge
   ./frameforge
   ```
6. Open `http://127.0.0.1:8080` in the phone browser.
7. In Settings > Performance choose **phone** (480p, 20 fps, light on memory).

Tip: run `termux-wake-lock` so Android does not stop a long render when the screen turns off.

Alternative to the ZIP: `git clone` works if you use a GitHub personal access token as the password (GitHub > Settings > Developer settings > Fine-grained tokens, read access to Contents for this repository). Type it only in Termux, never share it in chat. To update later, download the ZIP again.

Untested: these Termux steps were written from the project's flags and Termux's standard commands and have not been run on a real phone by the author of this PR. The first build downloads nothing (no external Go modules) but can take a few minutes on a phone. If a step fails, the error text of that step is what to look at.

### The play_farm shortcut (Termux)

After the one-time setup below, typing `play_farm` in Termux does this:

1. finds the project folder (the one you set it up from),
2. if FrameForge already answers on the port, it just opens the dashboard,
3. if an old FrameForge process is stuck and does not answer, it stops it first,
4. builds the binary if it is missing or the code changed,
5. starts the server in the background (log in `frameforge.log` inside the project folder),
6. waits until the server answers (up to 40 seconds), then opens the dashboard in the phone browser.

One-time setup, from the project folder (after you unzip it, as in the steps above):

```
cd ~/frameforge-main
bash scripts/install-play-farm.sh
```

It creates a `play_farm` command in Termux's `bin` folder. If it says `bin` is not in your PATH, run the `echo ... >> ~/.bashrc` line it prints, then open a new Termux session.

Use it:

```
play_farm          # start (or reopen) FrameForge
play_farm stop     # stop it
FF_PORT=8081 play_farm   # use another port if 8080 is taken
```

If you unzip a newer copy into a different folder, run `bash scripts/install-play-farm.sh` again from that folder. If the old folder was deleted, `play_farm` says so and tells you what to do.

Checked on Linux: start, reopen when already running, a stuck (frozen) process being replaced, stop, a different program already holding the port (clear message, nothing killed), a missing project folder, a build error (shows the error and stops), and running without `pgrep`/`pkill`. Not tested on a phone: `am start` opening the browser (if it fails the script prints the address instead), `termux-wake-lock`, and the install script inside Termux.

### B. On a computer, use it from the phone or any other device

1. Start it so it listens on your network:
   ```
   ./frameforge -addr 0.0.0.0:8080
   ```
2. Find the computer's local IP (for example `192.168.1.20`).
3. On the phone or tablet (same Wi-Fi), open `http://192.168.1.20:8080`.

Only do this on a network you trust. The dashboard has no login, and anyone who can reach the port can use your saved API keys.

## Verified quick start (what was actually tested)

This is the exact path that was run end to end, on Linux (Go 1.26, a Linux build of ffmpeg, a fresh copy of the repository), with real Gemini, Pixabay and ElevenLabs keys and the **phone** performance profile.

1. Build and run:
   ```
   go build -o frameforge ./cmd/frameforge
   ./frameforge
   ```
   It prints `FrameForge dashboard: http://127.0.0.1:8080`. The dashboard and its CSS, JS and logo load with HTTP 200.
2. Open the dashboard, go to **الإعدادات (Settings)** and paste your keys, then press **حفظ الإعدادات (Save)**:

   | Field in Settings | What it needs |
   | --- | --- |
   | Gemini API Key | a key from https://aistudio.google.com (keys do not always start with `AIza`) |
   | Pixabay API Key | the key shown at https://pixabay.com/api/docs when you are signed in |
   | ElevenLabs API Key | optional. Free plans can only use premade voices (the default voice is one) |

   Keys are saved only in `data/settings.json` on your device (mode 0600) and are never part of the repository. Never paste a key into an issue, a chat or this README.
3. In Settings > **الأداء (Performance)** choose **phone** (480p, 20 fps, ultrafast encoder, ffmpeg limited to 2 threads).
4. Create a project: paste an Arabic or English script (or use the idea box to generate one), then press run.
5. Expected result for a 4 to 7 scene script on this setup:
   - the project log shows `Gemini planned N scenes`, one `video for "..."` line per scene, `narration ready`, `rendered scene i/N`, `subtitles: output.srt`, `done: output.mp4`;
   - `data/projects/<id>/output.mp4` (H.264 video 480x854 at 20 fps plus AAC audio) and `output.srt`;
   - measured: a 16 second video took about 33 seconds in total on a Linux machine and the file was about 3.4 MB; the same script with the free Google voice instead of ElevenLabs finished in about 25 seconds.
6. Run the same project again and unchanged scenes come from the cache (a rerun took about 1 second).

Checked on Linux: build, `go vet`, `go test`, the run above, cancel, rerun, restart in the middle of a render (the project goes back to draft and can be run again), delete, the watch folder, Google voice without an ElevenLabs key, Arabic captions drawn on real footage.

Not tested on a phone: the Termux steps, the dashboard in a phone browser, and render speed on phone hardware. The Settings page was opened and screenshotted in desktop Chrome (headless); the keys themselves were applied to the test server through its API, not typed into the form. YouTube and TikTok upload, hardware encoding, music and branding uploads and voice cloning were not tested at all.

If something fails, open the project page and read its log: it now names the failing service (for example the Gemini model that returned an error, or an ElevenLabs plan limit).

## API keys

Nothing is read from environment variables or the code. Open **Settings** in the dashboard and paste the keys. They are saved in `data/settings.json` (mode 0600) and the API only ever returns them masked. The app also works with no keys at all (colour-card visuals and the free Google voice).

| Key | Used for |
| --- | --- |
| Gemini | scene planning and script generation |
| Pexels, Pixabay | stock video and photos |
| ElevenLabs | narration (falls back to Google TTS) |
| YouTube client id/secret | direct upload (optional) |
| TikTok client key/secret | direct upload as draft (optional) |

## Update and troubleshooting

**Updating.** Your settings and projects live in the `data` folder next to the program (`./data` by default). When you download a new ZIP and unzip it into a new folder, copy the old `data` folder into the new one first, or you start with empty settings and have to paste the keys again. Then run `bash scripts/install-play-farm.sh` from the new folder so `play_farm` points at it. (From the code's defaults, not tried on a phone.)

| Symptom | Cause and fix |
| --- | --- |
| Termux `ffmpeg` "link error" | Termux packages are out of date. Run `pkg update && pkg upgrade -y`, then install again. |
| Port 8080 already in use | Another copy is running. `play_farm stop`, or start on another port: `FF_PORT=8081 play_farm`. |
| Demo project stays on "assets" and Run says already running | Old build (fixed in this repository). Rebuild from the current ZIP. |
| Scenes are plain colour cards and the script looks canned | No Gemini or Pixabay/Pexels key saved, or the Gemini model returned an error. Open the project page and read its log: it names the failing service and model. |
| ElevenLabs voice error on a free plan | Library voices need a paid plan. Use a premade voice (the default is one) or leave the key empty for the free Google voice. |
| `git clone` asks for a password and fails | The repository is private. Use the ZIP download (see the Termux steps). |

## Project layout

```
cmd/frameforge/     main: flags, store, server, listen
internal/app/       the product: store, pipeline, features, HTTP routes
internal/ffx/       ffmpeg, HTTP and file helpers (no domain knowledge)
web/                dashboard HTML, CSS, JS — embedded into the binary
docs/ARCHITECTURE.md  what each file does and how a render flows
```

Tests live next to the code they cover. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the full map.

## Direct upload setup

1. YouTube: create an OAuth client (Web application) in Google Cloud with the YouTube Data API v3 enabled. TikTok: create an app in TikTok for Developers with the `video.upload` scope.
2. In Settings, paste the client id and secret, and save.
3. Add the Redirect URI shown in Settings to the app.
4. Press the connect button once, then use the upload buttons on a finished project.

## Tests

```
go vet ./... && go test ./...
```

See `CHANGELOG.md` for the PR history.
