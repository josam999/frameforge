# ClipForge (experimental)

`clipforge` turns a long recording into short vertical clips with burned Arabic captions.

It is a separate command in this repository so it can reuse the ffmpeg and caption work already here.

## How it works

1. `ffmpeg` extracts a 16 kHz mono wav.
2. A small Python sidecar (`sidecar/asr.py`) transcribes it with faster-whisper and writes
   word-level timings as JSON.
3. Runs of the same word longer than two are collapsed first: whisper's decoder sometimes loops on one
   word, and a loop would otherwise fill a caption chunk with the same word.
4. Words are split at pauses and packed into candidate windows between `-min` and `-max` seconds.
   Candidates are scored on speech density and length, then the best non-overlapping ones are picked.
5. Each clip is cropped to 9:16 (or, with `-fit`, kept whole over a blurred background), scaled to
   1080x1920, and captioned with ASS subtitles:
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
| `-fit` | `false` | keep the whole frame over a blurred background instead of centre-cropping |

The command prints a JSON report (clip times, word counts, sizes, transcript excerpt) on stdout.
Transcription is cached in `<out>/work/words.json`, so re-running only re-renders.

## Framing

The default crop takes a 9:16 window out of the middle of the frame, which is right for wide footage
with the subject in the centre. On a 1080p talking-head video it is wrong: the window is 607 px wide out
of 1920, upscaled 1.78x, so a medium close-up becomes half a face with the eyes cut off. `-fit` keeps the
whole frame between blurred bands instead, which is what a landscape interview or vlog needs.

Both were checked on frames from a real 147 s single-speaker video (Wikimedia Commons, CC BY-SA 4.0):
the default crop cut the top of the head, `-fit` showed the full frame with the captions still legible.
A 28.7 s clip with `-fit` rendered in 30 s on one core.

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

## Measured numbers

All timings on a 1 vCPU / 2 GB machine, which is weaker than a normal laptop.

| input | stages | wall clock |
| --- | --- | --- |
| 120 s talking-head video, one clip | transcribe + render | 67 s |
| 600 s lecture, three clips | transcribe 166 s + segment and render 92 s | about 4 min 20 s |

| 147 s talking-head video, one 31.7 s clip | transcribe + render | 25 s |
| 78 s vertical video from FrameForge, one 31.7 s clip | transcribe + render | 25 s |

Transcription speed depends on whether word timestamps are on, and the sidecar always asks for them.
Measured on this box: 612 s of broadcast audio in 364 s without word timestamps (0.6x), but 37 s of clean
speech in 37.5 s with them (1.0x), and 150 s in 37 s on another file (0.25x). The spread is wide enough
that a single multiplier would be a guess; treat transcription as roughly realtime on one weak core and
measure on your own hardware. Rendering adds about 1x the length of the clips produced.

## Arabic accuracy by content type

Word error rate measured against reference transcripts, `small` model, VAD on:

- Clean studio MSA (Quran recitation with known text): 12-17 %.
- Egyptian colloquial broadcast audio (24 clips from MGB-3, 1136 reference words): **77.9 % pooled**.
  Per clip the spread is 43 % to 142 %, and the number is not stable: the same clip, model and settings
  transcribed four times scored 65 %, 86 %, 58 % and 70 %.

Read those numbers with two caveats. The references drop unintelligible speech, which inflates strict WER;
one clip that measured 22 % differed from its reference in about 10 places out of 49 words when read by eye.
And the broadcast material has music and overlapping speakers, which is harder than one person talking to
a camera.

Practical reading: clear MSA or a single speaker with clean audio is usable. Egyptian colloquial broadcast
audio is not usable with `small`.

## Engine comparison, three runs per condition

The same 24 Egyptian clips, 1136 reference words per full run, int8, one core, identical decode settings,
three runs each so run-to-run noise cancels out:

| engine | run 1 | run 2 | run 3 | mean | decode per run |
| --- | --- | --- | --- | --- | --- |
| `small` | 76.6 % | 76.4 % | 77.6 % | **76.9 %** | 364 s |
| `large-v3-turbo` Arabic fine-tune | 67.6 % | 69.0 % | 70.0 % | **68.9 %** | 627 s |

On broadcast dialect material the fine-tune wins by about 8 points and the ranges do not overlap, at
1.7x the decode time and 814 MB against 39 MB.

That result does not carry over to the case this tool is for. On a clean single-speaker
talking-to-camera video with English words mixed in, the fine-tune was clearly worse: its output was
largely unreadable, it invented a loop of its own, and it took 108 s for 37 s of audio against 37.5 s for
`small`. So engine choice depends on the material, and `small` stays the default. Do not read the
broadcast comparison as a reason to switch for interviews and vlogs.

## Model options

- `-model small` (default): the smallest model that is usable for Arabic at all. `tiny` and `base` measured
  45-76 % WER.
- Larger models need RAM. `medium` int8 did not run on a 2 GB machine (it needs about 1.5 GB for weights).
- `Omar10lfc/whisper-large-v3-turbo-arabic-ct2-int8` (814 MB) did run in 1.6 GB peak and transcribes about
  19 s of audio in 28 s on one core. It ships without `preprocessor_config.json`, so faster-whisper defaults
  to 80 mel bins and crashes with a shape error; add a `preprocessor_config.json` containing
  `{"feature_size": 128, "sampling_rate": 16000, "hop_length": 160, "chunk_length": 30, "n_fft": 400, "padding_value": 0.0}`
  next to the model files.

## What was tried and did not help

- `initial_prompt` with domain vocabulary: mean WER 66.2 % without it, 70.1 % with it.
- Audio denoising (`highpass`, `afftdn`) before transcription: 65.4 % raw against 82.1 % processed.
- `loudnorm` alone: 66.7 %, no gain.
- Turning VAD off: 83.9 % against 79.2 % with it.
- `beam_size=5`: 74.1 % against 73.7 % with beam 1, and 1.5x slower.
- Correcting out-of-vocabulary words against a 50k Arabic frequency list: 77.9 % before, 79.8 % after.
  The list is MSA, so it rewrites correct Egyptian words into MSA ones.
- Ranking moments by ASR confidence: Spearman -0.36 against WER, and the worst clip sat above median
  confidence. Repeated 3-grams scored 0.36 on the same clips. Neither is good enough to rank on.

## Known limits

- Dialect accuracy as above. A larger model is not a reliable fix: it helped on broadcast audio and hurt on
  clean single-speaker audio. Only a language-model correction pass looks likely to move it.
- Captions come from the transcript, so proper nouns are whatever the model heard ("FrameForge" can come
  out as a different word).
- Sources below 720p look soft after upscaling to 1080x1920.
- The crop is centered; there is no face tracking. Use `-fit` for talking-head footage.
- Moment selection is a heuristic (speech density and length near 30 s).
