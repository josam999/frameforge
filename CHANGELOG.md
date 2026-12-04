# Changelog

## v0.1.0: first public release (December 2026)

First tagged release. Everything below works end to end on Linux; the "What was actually tested" section of the README lists what has not been run yet (a real phone, YouTube and TikTok upload, hardware encoding, voice cloning).

- Script to finished video: Gemini scene planning, Pexels/Pixabay footage, ElevenLabs / Edge / Google narration, ffmpeg edit, `.srt` export
- Arabic-first captions: shaped RTL, timed word by word, four styles, full style controls, live preview and a real preview frame
- One Go binary with a local dashboard: no database, no Docker, no Python; phone/Termux performance profile
- Staged, resumable rendering; multi-shot scenes; Ken Burns on stills; templates and saved presets; batch queue; watch folder
- Optional smart director, multi-key failover, script integrity guard, trends card
- Hardening pass: 1 MB request cap, batch cap of 200, scene cap of 500, cancel that actually stops the render

## Development history (internal PR log)

The entries below are the project's own build log, kept as they were written at the time. They are not release notes.

PRs are stacked. Merge in order, 1 to 23.

1. SRT export, per-scene ElevenLabs voice, re-run keeps scenes
2. Batch queue and worker
3. Per-scene minimum on-screen length
4. Music library, ducking presets
5. Robustness: ffmpeg timeouts and stderr tail, HTTP retries, startup checks, faststart
6. Manage projects and scenes (rename, delete, cancel, edit, add, move), masked keys, atomic writes
7. Video templates and saved style presets
8. Animated captions (karaoke, word, box), Arabic fonts
9. Use your own video or image per scene
10. Script generation from an idea or a link
11. Fast low-res preview (scene or whole video)
12. Direct upload to YouTube and TikTok (needs OAuth keys in Settings)
13. UI polish: stage progress bar, clearer error box, this changelog
14. Phone/Termux profile (480p, thread cap), mobile layout fixes found in a browser check, README rewrite
15. Multi-language output: translated copies per language (script, voice, captions)
16. Voice picker in Settings, ElevenLabs voice cloning, default voice per language
17. Music that changes by scene mood (mood-tagged tracks, crossfaded bed)
18. Script analysis: hook strength in the first 3 seconds, scene split suggestions
19. Branding: logo watermark plus fixed intro/outro on every video, per-project switch
20. Watch folder: drop a .txt/.md script and it queues itself, done/failed folders
21. Per-video report: duration, services used, rough cost per service
22. Full dashboard redesign: design system (tokens, type scale, spacing, icons), cleaner project/scene/settings pages, loading skeletons, empty states, collapsible log, RTL-safe layout, phone layout
23. Repo restructure: cmd/frameforge entry point, internal/app, internal/ffx, web/ for dashboard assets, docs/ARCHITECTURE.md, README layout section (no behaviour change)
24. Translation removed (endpoint, UI, free-translate and Gemini paths). Captions are now the main feature: a Caption settings section in the dashboard (font, size, colors, outline, box, position, animation, bold, uppercase), per-video override on the project page, live preview plus a real ffmpeg preview frame, three more recommended fonts

Entry 25 (at the end of this file) is GitHub PR #26. The entries below use their GitHub pull request numbers.

27. README: logo and run-on-phone / other-device guide
28. Termux steps fixed (update first, ZIP for the private repository), demo project no longer stuck at "assets"
29. Real-run fixes: retired Gemini model replaced with a fallback list, Gemini errors shown instead of hidden, Gemini key sent in a header, ElevenLabs free-plan voice, missing Arabic font
30. README: dashboard logo, screenshots, verified quick start, `play_farm` shortcut for Termux
31. README review: screenshot layout, update and troubleshooting section, changelog brought up to date

All API keys are entered in the Settings page and stored in data/settings.json (0600).
25. Staged, resumable rendering for weak devices: every scene clip and narration file is a cached stage keyed by its inputs (an interrupted run resumes, editing one scene re-renders only that scene), the main video pass is cached as a whole, branding no longer re-encodes the video (logo drawn in the main pass, intro/outro encoded once and joined by stream copy), optional hardware H.264 encoding with automatic software fallback (tested on the device, not universal), and per-stage progress with counts and cache hits in the dashboard
