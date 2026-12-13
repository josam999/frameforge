# Architecture

FrameForge is one Go binary. It serves a dashboard, and it turns a written
script into a narrated video with ffmpeg. There is no database and no build
step for the front end: the dashboard files are embedded into the binary.

```
cmd/frameforge/     the main function: flags, store, server, listen
cmd/clipforge/      the experimental long-video-to-clips command (needs Python)
internal/app/       everything the product does (one package)
internal/clips/     clipforge's segmentation, caption and render code
internal/ffx/       outside-world helpers: ffmpeg, HTTP, files
web/                dashboard assets, embedded into the binary
sidecar/asr.py      the Whisper sidecar clipforge calls
docs/               this file, the FAQ, clipforge and the Windows guide
```

## cmd/frameforge

`main.go` only wires things up: parse `-addr`, `-data`, `-demo`, open the
store, warn about missing ffmpeg, start the HTTP server. Every behaviour lives
in `internal/app`, so the entry point stays readable.

## internal/app

One package, many files, each file one responsibility. They all share the same
`Store`, so a feature can call another feature without import gymnastics.

### State

| File | What it owns |
| --- | --- |
| `store.go` | `Store`, `Project`, `Scene`; loading and saving `data/projects/<id>/project.json`; per-project folders; scene logs |
| `settings.go` | `Settings`: defaults, normalization, masked view for the API, secret merging on save |
| `queue.go` | the worker: one project at a time, in order |
| `manage.go` | editing a project while it is not running: cancel, delete, scene edits |
| `demo.go` | the `-demo` seed project |

### Render pipeline

`pipeline.go` is the orchestrator: plan → assets → voice → render → done.
Each stage is its own file.

| File | Stage |
| --- | --- |
| `gemini.go` | scene planning with Gemini, or one scene per line without a key |
| `visuals.go` | stock footage from Pexels/Pixabay, the cache, colour cards, per-scene uploads |
| `voice.go` | narration per scene: ElevenLabs, Google TTS fallback, or timed silence |
| `captions.go` | caption styles (classic, karaoke, word, box) and the ASS builder: position, animation, colors, outline, box |
| `srt.go` | subtitle file building |
| `length.go` | per-scene minimum on-screen length |
| `music.go` | background music, ducking under speech |
| `moodmusic.go` | music that changes by scene mood |
| `branding.go` | logo watermark, intro and outro |
| `stages.go` | stage cache keys (`<file>.key` sidecars) and per-stage progress |
| `hwenc.go` | hardware H.264 encoder test and software fallback |
| `brandfast.go` | cached intro/outro segments joined by stream copy |
| `preview.go` | fast low-res preview of a scene or the whole video |
| `report.go` | per-video usage counters and the rough cost report |

#### Staged, resumable rendering

Each product of a run is written to `*.tmp.*`, renamed into place, and stamped
with a sidecar `<file>.key`. The key hashes everything that affects the file.
A later run recomputes the key and reuses the file when it matches.

| Stage | File | Key covers |
| --- | --- | --- |
| voice | `narr_NNN.mp3` | text, provider, voice, language |
| clips | `clip_NNN.mp4` | media file (size, mtime), kind, length, size, fps, crf, preset, encoder, caption mode and text |
| mix | `output.mp4` (or `main.mp4` with intro/outro) | the whole ffmpeg command, every input file, the ASS script |
| brand | `output.mp4` | main key, intro/outro files, size, profile, encoder |

So a killed run resumes from the last finished file (`OpenStore` only marks the
project draft, it never deletes stage files), and editing one scene re-renders
that scene plus the one main pass. The logo is drawn inside the main pass;
intro and outro are encoded once into `data/cache/seg_*.mp4` in the main
video's format and joined with `-c copy` (the old full re-encode remains as a
fallback if the copy fails). Progress per stage is stored on the project
(`progress`) and returned by the API as `stages` and `percent`.

Hardware encoding (`hw_encode` setting, off by default): the first working of
nvenc, videotoolbox, qsv, amf, vaapi is found by a real test encode
(`/api/encoders`, `/api/encoders/test`). A failure in a real render logs it and
finishes the run with libx264.

### HTTP and the dashboard

| File | What it serves |
| --- | --- |
| `server.go` | every core route (`/api/projects`, scenes, settings, publish) and the view structs |
| `extras.go` | the extension point: features register routes from `init()`, and their `ui_*.js` files are served together as `/static/ui.js` |
| `upload.go` | per-scene media uploads |
| `style_routes.go` | templates and saved style presets |
| `fonts_routes.go` | font install, upload, delete |
| `httpx.go` | `CheckTools`, the one startup check the entry point needs |

### Features

| File | Feature |
| --- | --- |
| `analyze.go` | hook strength and scene split suggestions |
| `lang.go` | narration languages and the voice chosen per language (no translation) |
| `capcfg.go` | caption look: global fields, per-project override (`CaptionCfg`), template extras |
| `caproutes.go` | per-project caption override routes and the still preview frame |
| `voices.go` | ElevenLabs voice list, preview, cloning |
| `scriptgen.go` | script generation from an idea or an article link |
| `style.go` | templates and presets as data |
| `fonts.go` | font discovery and the recommended Arabic fonts |
| `publish.go` | YouTube and TikTok upload |
| `watch.go` | watch folder: drop a script, it queues itself |

Tests sit next to the code they test (`*_test.go`), and they use the same
helpers as production code: `newTestServer` starts a real store in a temp dir
with the real routes, so a test exercises the HTTP path, not a mock.

## internal/ffx

Everything that touches the outside world, with no knowledge of projects or
scenes: `Run` (ffmpeg with a timeout and a stderr tail), `ProbeDuration`,
`HTTPDo` (retries on 429 and 5xx), `Download`, `CopyFile`,
`WriteFileAtomic`, `RandID`, `CheckTools`. Keeping it separate means the
pipeline can be read as intent, not process plumbing, and the helpers can be
tested on their own.

## web

`dashboard.html`, `style.css`, `app.js`, `logo.svg` and one `ui_<feature>.js`
per extra feature. `web/assets.go` embeds them (`//go:embed`), so
`go build` produces a binary that carries its own dashboard. `app.js` renders
the pages and talks to the JSON API; each `ui_*.js` adds one feature's
controls to an existing view and is wrapped in its own function scope by
`extras.go` so names cannot collide.

## Data on disk

```
data/
  settings.json     keys and defaults (0600)
  projects/<id>/project.json   one file per project: title, script, scenes, log, usage
  projects/<id>/    media, narration, clips, captions, output.mp4, *.key stage stamps
  brand/            logo, intro, outro
  music/            music library
  fonts/            uploaded fonts
  cache/            downloaded stock footage
```

Nothing outside `data/` is written at runtime.
