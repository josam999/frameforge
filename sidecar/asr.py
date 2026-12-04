#!/usr/bin/env python3
"""ClipForge ASR sidecar.

Transcribes a 16 kHz mono wav with faster-whisper and writes word-level timings as JSON:

    {"language": "ar", "duration": 46.1, "model": "small",
     "words": [{"text": "...", "start": 0.0, "end": 0.4}, ...]}

Run it with a Python that has faster-whisper installed. The Go CLI only depends on the
JSON contract, so the engine can be swapped without touching the rest of the pipeline.
"""
import argparse
import json
import sys


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--wav", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--model", default="small")
    ap.add_argument("--lang", default="ar")
    ap.add_argument("--beam", type=int, default=1)
    a = ap.parse_args()

    try:
        from faster_whisper import WhisperModel
    except ImportError:
        sys.exit("faster-whisper is not installed in this Python: pip install faster-whisper")

    model = WhisperModel(a.model, device="cpu", compute_type="int8")
    segments, info = model.transcribe(
        a.wav, language=a.lang, word_timestamps=True,
        vad_filter=True, beam_size=a.beam, condition_on_previous_text=False)

    words = []
    for seg in segments:
        for w in (seg.words or []):
            text = w.word.strip()
            if text:
                words.append({"text": text, "start": round(w.start, 3), "end": round(w.end, 3)})

    with open(a.out, "w", encoding="utf-8") as f:
        json.dump({"language": info.language, "duration": round(info.duration, 2),
                   "model": a.model, "words": words}, f, ensure_ascii=False)


if __name__ == "__main__":
    main()
