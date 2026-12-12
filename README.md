<p align="center">
  <img src="web/logo.svg" alt="FrameForge logo" width="120">
</p>

<h1 align="center">FrameForge</h1>

<p align="center">
  <b>Type a script. Get a finished short video. On your own machine, or on your phone.</b><br>
  One Go binary. No database, no Docker, no Python. ffmpeg does the rendering.<br>
  Arabic-first dashboard with RTL captions that are actually shaped correctly.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green.svg"></a>
  <img alt="Go 1.23+" src="https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg">
  <img alt="Platforms" src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Termux-lightgrey.svg">
  <img alt="Requires ffmpeg" src="https://img.shields.io/badge/needs-ffmpeg%20%2B%20libass-orange.svg">
  <a href="https://github.com/josam999/frameforge/stargazers"><img alt="GitHub stars" src="https://img.shields.io/github/stars/josam999/frameforge.svg?style=social"></a>
</p>

<p align="center">
  <img src="https://github.com/user-attachments/assets/3ad936a8-3d9e-4a3a-95fc-9f76d8c0a17f" alt="FrameForge turning a two-line Arabic script into a vertical video with large word-by-word Arabic captions" width="280"><br>
  <sub>Three scenes from an 11-second video FrameForge made on its own from a two-line Arabic script: type, press, publish.<br>
  Pixabay footage, the free Google voice, Arabic captions word by word. No hand editing.</sub>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> &middot;
  <a href="#run-it-on-your-phone-termux">Phone (Termux)</a> &middot;
  <a href="#how-it-compares">How it compares</a> &middot;
  <a href="#what-was-actually-tested">What was tested</a> &middot;
  <a href="#features">Features</a> &middot;
  <a href="docs/FAQ.md">FAQ</a> &middot;
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

## Why this exists

Most script-to-video tools assume you have a developer machine: Python, Docker, 4+ cores, a few GB of RAM. FrameForge was built for the case where you do not. It is a single Go binary that opens a local dashboard, and it runs on a phone inside Termux.

- **Runs where you are.** One binary, ~13 MB of RAM idle, no external Go modules to download at build time. A 16-second video rendered in about 33 seconds on a single Linux core.
- **Arabic is the first language, not a translation.** Right-to-left captions are shaped through libass, timed word by word against the narration, and can be karaoke, word-by-word, boxed or classic. Tajawal and Amiri ship with one-click font downloads.
- **Your keys, your machine.** Nothing is uploaded anywhere except the APIs you choose. Keys live in `data/settings.json` (mode 0600) and the dashboard only ever shows them masked.
- **Every option is a switch.** Heavy or paid features are off by default and turn on from the dashboard, with a note on weak devices.

## How it compares

[MoneyPrinterTurbo](https://github.com/harry0703/MoneyPrinterTurbo) is the project people usually find first, and it is good: 147k stars, many LLM and TTS providers, more knobs. If you have a 4-core / 4 GB machine and want the biggest provider list, use it. FrameForge is for the other case.

| | FrameForge | MoneyPrinterTurbo |
| --- | --- | --- |
| Runtime | Go, one static binary | Python, pip or Docker |
| Minimum hardware (from its README) | a single core, ~13 MB idle; runs in Termux on a phone | 4 cores / 4 GB RAM (recommended) |
| Install | `go build`, then run | Docker image, or a Python environment |
| Dashboard | local web UI, Arabic only, RTL | Streamlit web UI |
| Arabic captions | shaped RTL, timed word by word, four caption styles | see its docs |
| Provider list | Gemini (or any OpenAI-compatible endpoint), Pexels/Pixabay, ElevenLabs / Edge / Google TTS | much larger |
| Your data | stays on your device | stays on your device |

FrameForge is newer and smaller. It has fewer integrations and has not been through a public bug hunt yet. What it does have is a working Arabic pipeline on hardware that fits in your pocket.

## Screenshots

Taken from the running app with a test project (a 3-scene Arabic script, Pixabay footage, the free Google voice). No API keys or personal data are visible. Headless Chrome cannot play H.264, so the video boxes show real frames taken from the rendered `output.mp4`.

<p align="center">
  <img width="860" src="docs/screenshots/project.svg" alt="A finished project: scenes, keywords and the video preview"><br>
  <sub>Project page: run, preview, download the video and the SRT, edit every scene</sub>
</p>

<table>
  <tr>
    <td align="center"><img width="420" src="docs/screenshots/new-project.svg" alt="New project: write a script or give an idea"><br><sub>New project: paste a script, or give an idea or an article link</sub></td>
    <td align="center"><img width="420" src="docs/screenshots/settings.svg" alt="Settings: API key fields, shown empty"><br><sub>Settings: where the API keys go (shown empty)</sub></td>
  </tr>
</table>

<p align="center">
  <img width="300" src="docs/screenshots/mobile.svg" alt="The same project at phone width"><br>
  <sub>The same project at phone width (390 px)</sub>
</p>

## Quick start

Requirements: **Go 1.23+** to build, and **ffmpeg + ffprobe** on your `PATH` (styled captions need ffmpeg built with libass, which the usual package builds are).

```bash
git clone https://github.com/josam999/frameforge
cd frameforge
go build -o frameforge ./cmd/frameforge
./frameforge                      # http://127.0.0.1:8080
```

Useful flags:

```bash
./frameforge -addr 0.0.0.0:8080   # open it from your phone or another device on the same network
./frameforge -data mydata         # data directory (default ./data)
./frameforge -demo                # seed a demo project so you can click around first
```

Or without building: `go run ./cmd/frameforge`. On start it checks that ffmpeg and ffprobe work and tells you if they do not. It also works with **no API keys at all**: colour-card visuals and the free Google voice.

## Run it on your phone (Termux)

Two ways to use it on a phone. Pick one.

### A. On the phone itself (Android, Termux)

Install Termux from **F-Droid** (the Play Store build is outdated and breaks package installs), then run these in order.

1. Update Termux first. Skipping this is the usual cause of the ffmpeg "link error":
   ```bash
   pkg update && pkg upgrade -y
   ```
   If it asks about config files, press Enter to keep the defaults.
2. Install the tools:
   ```bash
   pkg install -y golang ffmpeg git
   ```
3. Give Termux access to phone storage (tap Allow):
   ```bash
   termux-setup-storage
   ```
4. Get the code:
   ```bash
   git clone https://github.com/josam999/frameforge
   cd frameforge
   ```
   If you would rather not use git, download the ZIP: open the repository in the phone browser, tap **Code > Download ZIP** (switch the browser to "Desktop site" if you cannot see it), then `cp ~/storage/downloads/frameforge-main.zip ~/ && unzip -o ~/frameforge-main.zip && cd ~/frameforge-main`.
5. Build and run:
   ```bash
   go build -o frameforge ./cmd/frameforge
   ./frameforge
   ```
6. Open `http://127.0.0.1:8080` in the phone browser.
7. In **Settings > Performance** choose **phone** (480p, 20 fps, ultrafast, ffmpeg limited to 2 threads).

Tip: run `termux-wake-lock` so Android does not stop a long render when the screen turns off.

### The `play_farm` shortcut (Termux)

One command to start, or reopen, FrameForge from anywhere in Termux. It finds the project folder, opens the dashboard if the server is already answering, replaces a stuck process, rebuilds the binary if the code changed, starts the server in the background (log in `frameforge.log`), waits until it answers (up to 40 s) and opens the browser.

One-time setup, from the project folder:

```bash
bash scripts/install-play-farm.sh
```

```bash
play_farm                 # start or reopen
play_farm stop            # stop it
FF_PORT=8081 play_farm    # another port if 8080 is taken
```

If it says `bin` is not in your `PATH`, run the `echo ... >> ~/.bashrc` line it prints and open a new Termux session.

**Honest note:** the Termux steps and `play_farm` were written from the project's flags and Termux's standard commands. `play_farm` was exercised on Linux (start, reopen, replace a frozen process, stop, port already in use, missing folder, build error). None of it has been run on a real phone yet. If a step fails, the error text of that step is what to look at, and please open an issue with it.

### B. On a computer, used from your phone

```bash
./frameforge -addr 0.0.0.0:8080
```

Then, on the phone (same Wi-Fi), open `http://<computer-ip>:8080`.

Only do this on a network you trust. The dashboard has no login, and anyone who can reach the port can use your saved API keys. There is no plan to add remote access.

## Features

**Planning and script**
- Scene planning from a script, with keywords per scene
- Optional smart director: chooses a caption style and rhythm per scene, on by default, one switch back to the plain behaviour
- Script generation from an idea or an article link, hook analysis that scores your first 3 seconds and suggests a scene split
- Trend card: live trends for your country with a "write a script about this" button

**Footage and sound**
- Stock video and photos from Pexels and Pixabay, or your own video/image per scene
- Multi-shot scenes (a new cut every 2-3 s) and slow zoom (Ken Burns) on stills
- Narration with ElevenLabs (per-scene voice, cloning), free Edge or Google voice as fallback, one default voice per language
- Music library with ducking, and a music bed that follows the scene mood
- Transitions and whoosh sound effects

**Captions (the main feature)**
- Styles: karaoke, word by word, box, classic
- Font: installed fonts, one-click downloads (Tajawal, Amiri) or upload your own; size, text/active-word/outline/box colours, outline width, box opacity, position, animation (pop, fade, slide), bold, uppercase
- Live preview in the browser, plus a real ffmpeg preview frame before you commit
- Arabic shaped correctly through libass; punctuation stripped from timed words
- `.srt` export

**Production and output**
- Video templates (reels, shorts, explainer, square) and saved style presets
- Fast silent 360p preview of one scene or the whole video
- Staged, resumable rendering: scene clips and narration are cached per scene, so a stopped render continues where it stopped and editing one scene re-renders only that scene
- Performance profiles: auto, low, high, and **phone**; optional hardware encoding with a fallback if the device refuses it
- Publish pack per video: title, description, hashtags, thumbnail
- Direct upload to YouTube (private by default) and TikTok (sent to your app inbox as a draft)
- Multi-aspect output (9:16, 1:1, 16:9) as an opt-in toggle
- Branding: logo watermark plus intro/outro on every video, switchable per project
- Watch folder: drop a `.txt`/`.md` script in a folder and it queues itself (`done/` and `failed/` subfolders)
- Batch queue: many scripts, one after another
- Per-video report: duration, which services were used, rough cost per service

## API keys

Nothing is read from environment variables or from the code. Open **Settings** in the dashboard and paste the keys; they are saved in `data/settings.json` (mode 0600) and the API only ever returns them masked. Several keys can go in one field, separated by commas or new lines: if one is refused, the next is tried.

| Key | Used for | Required? |
| --- | --- | --- |
| Gemini | scene planning and script generation | no, but strongly recommended |
| Pexels, Pixabay | stock video and photos | no, but without them you get colour cards |
| ElevenLabs | narration | no, free Edge and Google voices work |
| OpenAI-compatible endpoint | alternative script provider (MiniMax and others) | no |
| YouTube client id/secret | direct upload | no |
| TikTok client key/secret | direct upload as draft | no |

Keys are never part of this repository. Never paste a key into an issue, a chat or a pull request.

## What was actually tested

Run end to end on Linux (Go 1.26, a Linux build of ffmpeg, a fresh copy of the repository) with real Gemini, Pixabay and ElevenLabs keys and the **phone** performance profile.

Measured:
- A 16-second video took about 33 seconds in total; the same script with the free Google voice took about 25 seconds; the file was about 3.4 MB.
- Running the same project again took about a second, because unchanged scenes and unchanged narration come from the cache (that includes the free voice, not only the paid one).
- 20 projects created at the same time all completed; API responses stayed under 3 ms; no data races under `-race`.
- Idle memory about 13 MB; a 1 MB request body is rejected instead of inflating it.

Checked: build, `go vet`, `go test`, the run above, cancel, rerun, restart in the middle of a render (the project goes back to draft and can be run again), delete, the watch folder, Google voice with no ElevenLabs key, Arabic captions drawn on real footage, path traversal and SSRF probes, key masking.

**Not tested:** the Termux steps and `play_farm` on a real phone, the dashboard in a phone browser, render speed on phone hardware, YouTube and TikTok upload, hardware encoding, voice cloning, music and branding uploads, Instagram Reels publishing, MiniMax video.

If something fails, open the project page and read its log. It names the failing service, for example the Gemini model that returned an error or an ElevenLabs plan limit.

## Troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| Termux `ffmpeg` "link error" | Termux packages are out of date. `pkg update && pkg upgrade -y`, then install again. |
| Port 8080 already in use | Another copy is running. `play_farm stop`, or start on another port: `FF_PORT=8081 play_farm`, or `./frameforge -addr 127.0.0.1:8081`. |
| Scenes are plain colour cards and the script looks canned | No Gemini or Pixabay/Pexels key saved, or the Gemini model returned an error. The project log names the failing service. |
| ElevenLabs voice error on a free plan | Library voices need a paid plan. Use a premade voice (the default is one) or leave the key empty for the free voice. |
| Captions show as boxes or disconnected letters | ffmpeg was built without libass, or the font has no Arabic glyphs. Install a build with libass, or use the one-click Tajawal download in Settings. |
| `go build` fails on an old Go | Go 1.23 or newer is required. |
| A render stops when the screen turns off (phone) | `termux-wake-lock` before starting it. |

More in the [FAQ](docs/FAQ.md), the [Windows guide (Arabic)](docs/install-windows-ar.md) and, for the separate long-video-to-clips command, [clipforge](docs/clipforge.md).

## Updating

Your settings and projects live in the `data` folder next to the program (`./data` by default). To update, get the new code, copy your old `data` folder into the new one, and rebuild. Then run `bash scripts/install-play-farm.sh` from the new folder so `play_farm` points at it. On a phone, use `git pull` inside the folder instead of unzipping a new copy.

## Direct upload setup (optional)

1. YouTube: create an OAuth client (Web application) in Google Cloud with the YouTube Data API v3 enabled. TikTok: create an app in TikTok for Developers with the `video.upload` scope.
2. In Settings, paste the client id and secret, and save.
3. Add the Redirect URI shown in Settings to the app.
4. Press the connect button once, then use the upload buttons on a finished project.

## Tests

```bash
go vet ./... && go test ./...
```

## Project layout

```
cmd/frameforge/       main: flags, store, server, listen
cmd/clipforge/        the experimental long-video-to-clips command (needs Python)
internal/app/         the product: store, pipeline, features, HTTP routes
internal/clips/       clipforge: segmentation, ASS captions, rendering
internal/ffx/         ffmpeg, HTTP and file helpers (no domain knowledge)
web/                  dashboard HTML, CSS, JS, embedded into the binary
sidecar/asr.py        the Whisper transcription sidecar clipforge calls
docs/ARCHITECTURE.md  what each file does and how a render flows
docs/FAQ.md           questions people actually ask
docs/clipforge.md     the clipforge command (experimental, needs Python)
docs/install-windows-ar.md  Windows setup, in Arabic
scripts/              install-play-farm.sh, play_farm.sh
```

Tests live next to the code they cover. [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) has the full map and the render flow.

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first: it covers how to build, run the tests, and what makes a good bug report. If you are not sure something is a bug, open an issue and paste the project log.

## Keywords

script to video · text to video · faceless video generator · YouTube Shorts, TikTok and Reels generator · Arabic captions word by word · ffmpeg · Go · self-hosted · runs on a phone with Termux · free TTS (Edge) · Gemini scene planning · Pexels and Pixabay footage

## More projects by the same developer

Everything here is free, runs in the browser or on your own machine, and is built by [josam999](https://github.com/josam999).

| Project | What it does | Try it |
| --- | --- | --- |
| **FrameForge** | Type a script, get a finished short video. One Go binary, runs on a phone in Termux. | [repo](https://github.com/josam999/frameforge) |
| **CVForge** | Free ATS-friendly CV builder: 24 templates, ATS score, job-ad keyword match, Word and PDF. | [live](https://josam999.github.io/cvforge/) |
| **FileForge** | Converts files inside the browser: PDF, Word, Excel, images, OCR, PDF tools. Nothing is uploaded. | [live](https://josam999.github.io/fileforge/) |
| **EngForge** | English course from zero to C2 for Arabic speakers, offline in the browser. | [live](https://josam999.github.io/EngForge/) |
| **FrenForge** | French course from zero to C2 for Arabic speakers, with recorded audio. | [live](https://josam999.github.io/FrenForge/) |
| **DownloadForge** | Paste a video link, get the file in any quality or audio only, with the real size of every option. | [live](https://josam999.github.io/DownloadForge/) |

## License

MIT. Use it, sell what you make with it, fork it. Attribution is nice but not required.

---

## بالعربي

**فريم فورج** بيحوّل سكريبت مكتوب لفيديو كامل متعمول: يختار اللقطات، يسجّل الصوت، ويرسم الكابشن العربي كلمة كلمة بشكل صحيح. برنامج واحد مكتوب بـ Go، من غير داتابيز ولا Docker، وبيشتغل على الموبايل جوّه Termux.

**أسرع طريقة:**

```bash
pkg install -y golang ffmpeg git
git clone https://github.com/josam999/frameforge
cd frameforge && go build -o frameforge ./cmd/frameforge && ./frameforge
```

افتح `http://127.0.0.1:8080` في المتصفح، وحط مفاتيحك من صفحة **الإعدادات** (Gemini للتخطيط، Pixabay أو Pexels للقطات، ElevenLabs للصوت، وكلهم اختياريين). اختار **phone** في إعدادات الأداء لو بتشتغل على موبايل. التفاصيل الكاملة في [docs/FAQ.md](docs/FAQ.md) وفي قسم Termux فوق.
