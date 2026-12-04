# ClipForge (experimental)

`clipforge` turns a long recording into short vertical clips with burned Arabic captions.

It is a separate command in this repository so it can reuse the ffmpeg and caption work already here.

## How it works

1. `ffmpeg` extracts a 16 kHz mono wav.
2. A small Python sidecar (`sidecar/asr.py`) transcribes it with faster-whisper and writes
   word-level timings as JSON.
3. Words are split at pauses and packed into candidate windows between `-min` and `-max` seconds.
   Candidates are scored on speech density and length, then the best non-overlapping ones are picked.
4. Each clip is cropped to 9:16, scaled to 1080x1920, and captioned with ASS subtitles:
   one static Dialogue event per two-word chunk, no karaoke sweep (Arabic shaping and bidi order
   stay correct that way).

## Requirements

- Go 1.23+ and `ffmpeg` on PATH.
- Python 3.10+ with `faster-whisper` installed (`pip install faster-whisper`) for the sidecar.
- An Arabic font that libass can find. The default style asks for `Noto Sans Arabic`.

## Usage

```sh
go build -o clipforge ./cmd/clipforge
./clipforge -input lecture.mp4 -out clips -clips 3
```

Flags:

| flag | default | meaning |
| --- | --- | --- |
| `-input` | (required) | source video or audio |
| `-out` | `clips` | output directory |
| `-clips` | `3` | how many clips to produce |
| `-min` / `-max` | `18` / `45` | clip length bounds in seconds |
| `-gap` | `0.55` | pause length that splits a candidate |
| `-chunk-words` | `2` | words per caption event |
| `-python` | `python3` | interpreter that has faster-whisper |
| `-sidecar` | `sidecar/asr.py` | path to the ASR script |
| `-model` | `small` | whisper model size |
| `-lang` | `ar` | spoken language |
| `-refresh` | `false` | re-transcribe even when `work/words.json` exists |

The command prints a JSON report (clip times, word counts, sizes, transcript excerpt) on stdout.
Transcription is cached in `<out>/work/words.json`, so re-running only re-renders.

## Measured on a 1 vCPU / 2 GB box

- 120 s input, one 26.6 s clip: 67 s wall clock including model load.
- 237 s input: transcription plus one 39.5 s clip inside two minutes.

## Known limits

- The model is `small`; tiny and base are unusable for Arabic (45-76 % word error rate in testing).
  On clean studio MSA, `small` measured 12-17 % WER. On a room recording it was 42-77 %, so audio
  quality matters more than any setting here.
- Sources below 720p look soft after upscaling to 1080x1920.
- The crop is centered. There is no face tracking yet.
- Moment selection is a heuristic. There is no LLM in the loop yet.
