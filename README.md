<p align="center">
  <img src="docs/assets/logo.svg" alt="FrameForge" width="420">
</p>

# FrameForge

Turn a script (or just an idea) into a finished short video on your own machine or phone. One Go binary, no database, ffmpeg does the rendering. The dashboard is Arabic (RTL).

## Requirements

- Go 1.23 or newer (to build)
- ffmpeg and ffprobe on PATH. For styled captions ffmpeg needs libass.

On Termux: `pkg install golang ffmpeg`.

## Run

```
go build -o frameforge ./cmd/frameforge
./frameforge                      # http://127.0.0.1:8080
./frameforge -addr 0.0.0.0:8080   # open from another device
./frameforge -data mydata         # data directory (default ./data)
./frameforge -demo                # seed a demo project
```

Or without building: `go run ./cmd/frameforge`.

On start it checks that ffmpeg and ffprobe work and says so if not.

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

### B. On a computer, use it from the phone or any other device

1. Start it so it listens on your network:
   ```
   ./frameforge -addr 0.0.0.0:8080
   ```
2. Find the computer's local IP (for example `192.168.1.20`).
3. On the phone or tablet (same Wi-Fi), open `http://192.168.1.20:8080`.

Only do this on a network you trust. The dashboard has no login, and anyone who can reach the port can use your saved API keys.

## Project layout

```
cmd/frameforge/     main: flags, store, server, listen
internal/app/       the product: store, pipeline, features, HTTP routes
internal/ffx/       ffmpeg, HTTP and file helpers (no domain knowledge)
web/                dashboard HTML, CSS, JS — embedded into the binary
docs/ARCHITECTURE.md  what each file does and how a render flows
```

Tests live next to the code they cover. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the full map.

## API keys

Nothing is read from environment variables or the code. Open **Settings** in the dashboard and paste the keys. They are saved in `data/settings.json` (mode 0600) and the API only ever returns them masked. The app also works with no keys at all (colour-card visuals and the free Google voice).

| Key | Used for |
| --- | --- |
| Gemini | scene planning and script generation |
| Pexels, Pixabay | stock video and photos |
| ElevenLabs | narration (falls back to Google TTS) |
| YouTube client id/secret | direct upload (optional) |
| TikTok client key/secret | direct upload as draft (optional) |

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
