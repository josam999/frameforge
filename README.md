<p align="center">
  <img src="logo.svg" width="96" height="96" alt="FrameForge logo">
</p>

<h1 align="center">FrameForge</h1>

<p align="center">
  <b>Turn a written script into a finished, narrated video — one Go binary, no timeline, no editor.</b>
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Single binary" src="https://img.shields.io/badge/deploy-single%20binary-2ea44f">
  <img alt="Platforms" src="https://img.shields.io/badge/runs%20on-Termux%20%C2%B7%20Linux%20%C2%B7%20macOS%20%C2%B7%20Windows-6f42c1">
  <img alt="ffmpeg" src="https://img.shields.io/badge/renders%20with-ffmpeg-007808">
  <img alt="Dashboard" src="https://img.shields.io/badge/UI-embedded%20web%20dashboard-e36209">
</p>

---

FrameForge is a script-to-video generator built entirely in Go. You paste a script into its web dashboard and it plans the scenes, finds matching footage, voices the narration, and renders the final cut with ffmpeg. The dashboard is embedded in the binary, so there is nothing to install besides Go and ffmpeg — and it runs just as well on an Android phone through Termux as on a laptop.

```text
script  →  scenes  →  footage  →  narration  →  edit  →  video.mp4
```

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="https://github.com/user-attachments/assets/17888a31-d164-4fa8-8fb6-b4c7dd618419" alt="Projects list"><br><sub><b>Projects</b> — every video with its live status and first-scene thumbnail.</sub></td>
    <td width="50%"><img src="https://github.com/user-attachments/assets/1b5dd277-058a-46d3-b639-2f6126cdf93a" alt="Project view"><br><sub><b>Project</b> — scene-by-scene plan, footage, run log, preview and download.</sub></td>
  </tr>
  <tr>
    <td colspan="2"><img src="https://github.com/user-attachments/assets/44013bba-3805-42e6-ba57-be79f9febb60" alt="Settings page"><br><sub><b>Settings</b> — API keys, sources, editing and performance, with an on/off switch for every feature.</sub></td>
  </tr>
</table>

The interface is Arabic and right-to-left by design; the pipeline itself is language-agnostic and keeps the script's original language for narration and captions.

## What it does

| Stage | Engine | What happens |
| --- | --- | --- |
| **Plan** | Gemini (`gemini-2.0-flash` by default) | Splits the script into 4–10 scenes and returns English stock-footage keywords per scene. Without a key (or with Gemini switched off) each non-empty line becomes a scene and keywords are extracted locally with a bilingual stop-word list. |
| **Footage** | Pexels, Pixabay | Searches videos first, then photos, for each scene's keywords. Long clips are never played in full: the middle segment is trimmed to the narration length. When nothing matches, a generated colour card keeps the pipeline moving. |
| **Narration** | ElevenLabs, Google TTS | One MP3 per scene. With no ElevenLabs key the free Google TTS fallback takes over; with the fallback off, timed silence keeps the render valid. |
| **Edit** | ffmpeg | Per-scene clip at the target frame size, `xfade` transitions, a synthesized whoosh on every cut, burned-in captions, optional music bed with side-chain ducking, and `loudnorm` on the final mix. |
| **Serve** | Go `net/http` | The dashboard, JSON API and rendered files are all served by the same process. |

## Features

- **Script → video in one run.** Press *Run* and the pipeline moves through `planning → assets → voice → rendering → done`, streaming its log to the project page.
- **Scene-level control.** Every scene shows its text, keywords and footage. Rewrite a scene's keywords and only that scene's footage is re-fetched.
- **Every feature has a switch.** Gemini, Pexels, Pixabay, the free voice fallback and the media cache can each be turned off in Settings.
- **Transitions.** 17 `xfade` styles (fade, dissolve, wipes, slides, circle, radial, smooth…) with a configurable duration.
- **Format for the platform.** Vertical (Reels/Shorts/TikTok), horizontal (YouTube) or square.
- **Captions.** Word-wrapped, centred, size-adjustable, burned into the video; the renderer falls back to no captions if the ffmpeg build lacks fonts.
- **Sound design.** Auto-generated transition whoosh at a chosen volume, plus a music file with ducking under the narration.
- **Performance profile.** `auto` picks a profile from the CPU count; `high` and `low` pin it. Drives resolution, fps, CRF and x264 preset.
- **Local-first.** Keys and projects live in `data/` on the device (`settings.json` is written `0600`). Nothing is sent anywhere except the API calls the pipeline itself makes.
- **Demo mode.** `-demo` seeds a finished sample project so the dashboard is explorable before any key exists.

## Install

Requirements: **Go 1.23+** and **ffmpeg** (with `ffprobe`; `drawtext`/libfreetype for captions).

### Android (Termux)

```bash
pkg update && pkg install golang ffmpeg git
git clone https://github.com/josam999/frameforge.git
cd frameforge
go build -o frameforge .
./frameforge
```

### Linux / macOS

```bash
# Debian/Ubuntu: sudo apt install golang ffmpeg
# macOS:        brew install go ffmpeg
git clone https://github.com/josam999/frameforge.git
cd frameforge
go build -o frameforge .
./frameforge
```

### Windows (PowerShell)

```powershell
winget install GoLang.Go
winget install Gyan.FFmpeg
git clone https://github.com/josam999/frameforge.git
cd frameforge
go build -o frameforge.exe .
.\frameforge.exe
```

Then open **http://127.0.0.1:8080**.

## First video

1. Open the dashboard and go to **الإعدادات / Settings**.
2. Paste the API keys you have. Any key can be left empty — the related stage degrades gracefully.
3. Go to **مشروع جديد / New project**, paste the script, press **إنشاء وتشغيل**.
4. Watch the status and log on the project page; the finished file appears as a download link and in `data/projects/<id>/`.

## Flags

| Flag | Default | Purpose |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Listen address. Use `0.0.0.0:8080` to open the dashboard from another device on the same network. |
| `-data` | `data` | Data directory: settings, projects, media cache. |
| `-demo` | `false` | Seed a demo project (Arabic sample, generated cards) if there are no projects yet. |

## Settings reference

**API keys** — stored in `data/settings.json`, never logged, never sent anywhere except the provider itself.

| Setting | Used for |
| --- | --- |
| Gemini API key + model | Scene planning and English footage keywords |
| Pexels API key | Stock video and photos |
| Pixabay API key | Stock video and photos (used when Pexels returns nothing) |
| ElevenLabs API key + voice ID | Narration (default voice `21m00Tcm4TlvDq8ikWAM`) |

**Sources** — `Gemini يقسم السكريبت`, `Pexels`, `Pixabay`, `Google TTS` (free fallback), `الكاش` (media cache keyed by a SHA-1 of the keywords, shared across projects).

**Editing** — transition style and duration, orientation (vertical / horizontal / square), captions on/off and font size, whoosh on/off and volume, music file path, music volume, ducking on/off.

**Performance** — `auto`, `high`, `low`:

| Profile | Frame | FPS | x264 preset | CRF |
| --- | --- | --- | --- | --- |
| `high` | 1080×1920 / 1920×1080 | 30 | `medium` | 20 |
| `low` | 720×1280 / 1280×720 | 24 | `veryfast` | 26 |
| `auto` | `high` when the CPU has 6+ cores, otherwise `low` | | | |

## Project layout

```text
main.go        flags, store, HTTP server bootstrap
server.go      routes, JSON views, embedded dashboard assets
store.go       projects, scenes, persistence, run log
settings.go    settings model, defaults, performance profiles
gemini.go      scene planning (Gemini, with a local line-splitter fallback)
visuals.go     Pexels/Pixabay search, download, cache, colour-card fallback
voice.go       ElevenLabs TTS, Google TTS fallback, silence fallback
pipeline.go    the job: plan → assets → voice → render (ffmpeg)
demo.go        -demo seed project
dashboard.html embedded UI (Arabic, RTL)
app.js         hash-routed front end: #projects, #new, #project=<id>, #settings
style.css      styles
logo.svg       logo
sample-script.txt  a short script to try the pipeline with
```

## HTTP API

All routes are served by the same binary.

| Method | Route | Purpose |
| --- | --- | --- |
| `GET` | `/` | Dashboard |
| `GET` | `/api/settings` · `POST /api/settings` | Read / write settings |
| `GET` | `/api/projects` | Project summaries (status, scene count, thumbnail) |
| `POST` | `/api/projects` | Create a project from `{title, script}` |
| `GET` | `/api/projects/{id}` | Project detail: scenes, log, output URL |
| `POST` | `/api/projects/{id}/run` | Start the pipeline |
| `POST` | `/api/projects/{id}/scenes/{i}/keywords` | Rewrite one scene's keywords and re-fetch its footage |
| `GET` | `/files/{id}/{name}` | Rendered video, clips, thumbnails |

## Data and privacy

- Everything is local: `data/settings.json` (mode `0600`), `data/projects/<id>/` (script, clips, narration, output), `data/cache/` (shared media).
- API keys never leave the device except in the request to the provider that needs them.
- The dashboard binds to `127.0.0.1` by default. Binding to `0.0.0.0` exposes it to your network — only do that on a network you trust.

## Troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| `ffmpeg: executable file not found` | Install ffmpeg; make sure `ffprobe` is on `PATH` too. |
| Captions missing, log says "captions failed (fonts?)" | Your ffmpeg build lacks `drawtext`/libfreetype. Install a full build, or switch captions off. |
| Render is slow on a phone | Set the performance profile to `low`, or `auto`. Vertical 720p renders fastest. |
| No footage, colour cards instead | Check the Pexels/Pixabay keys and that the sources are switched on; adjust the scene keywords. |
| Narration is robotic | Add an ElevenLabs key and voice ID; the free fallback is intentionally lower quality. |
| Scenes don't match the script | Gemini is off or the key is missing — the pipeline then splits by line. Add the key for real planning. |

## Roadmap

- [ ] Background music library with automatic ducking presets
- [ ] Multiple voice tracks and per-scene voice selection
- [ ] Subtitle file (`.srt`) export alongside burned-in captions
- [ ] B-roll length control per scene
- [ ] Batch queue for several scripts at once

---

## بالعربي — نظرة سريعة

FrameForge بيحوّل السكريبت المكتوب لفيديو كامل بمجرد ضغطة: Gemini يقسّم السكريبت لمشاهد ويطلع كلمات بحث بالإنجليزي، وبعدها بيجيب فيديوهات وصور من Pexels وPixabay ويقصّها على طول التعليق، وElevenLabs بيسجل الصوت (ولو مفيش مفتاح بيستخدم صوت مجاني)، وffmpeg يعمل المونتاج بالانتقالات والكابشن والموسيقى وتوحيد الصوت.

- **برنامج واحد** مكتوب بـ Go بالكامل، بيشتغل على الموبايل (Termux) والكمبيوتر، والواجهة جواه مش محتاجة أي تنصيب تاني.
- **كل حاجة ليها مفتاح تشغيل ووقف** من صفحة الإعدادات: Gemini، Pexels، Pixabay، الصوت المجاني، الكاش.
- **ملف أداء الجهاز**: تلقائي / جهاز قوي / جهاز ضعيف.
- **مفاتيح الـ API بتتخزن على جهازك بس** في `data/settings.json`، ومش بتتبعت لأي حد غير الخدمة اللي محتاجاها.

```bash
pkg install golang ffmpeg     # على Termux
go build -o frameforge . && ./frameforge
# افتح http://127.0.0.1:8080
```
