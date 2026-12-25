"""Reads sentences aloud for the app. One JSON object per line comes in, one goes out. It never uses the network."""
import json
import os
import sys
import wave
from pathlib import Path

answers = os.fdopen(os.dup(1), "w", encoding="utf-8")
os.dup2(2, 1)  # whatever a package prints must not mix with the answers

import numpy as np  # noqa: E402
import vieneu  # noqa: E402
from vieneu._v3_turbo_engine.onnx_runtime_lite import OnnxV3LiteEngine  # noqa: E402
from vieneu_utils.core_utils import gaps_to_silence, join_audio_chunks  # noqa: E402
from vieneu_utils.phonemize_text import normalize_to_chunks_v3_with_gaps, phonemize_with_dict  # noqa: E402


def answer(**what):
    answers.write(json.dumps(what, ensure_ascii=False) + "\n")
    answers.flush()


def read(engine, voices, ask):
    voice = voices[ask["voice"]]
    anchor = np.asarray(voice["speaker_emb"], dtype=np.float32)
    codes = np.asarray(voice["codes"], dtype=np.int64)
    chunks, gaps = normalize_to_chunks_v3_with_gaps(ask["text"], max_chars=256, text_overrides=ask.get("words") or None)
    waves = [engine.infer(phonemes=phonemize_with_dict(c, skip_normalize=True), ref_codes=codes, speaker_emb=anchor) for c in chunks]
    sound = join_audio_chunks(waves, engine.SAMPLE_RATE, silence_ps=gaps_to_silence(gaps)) if waves else np.zeros(0)
    with wave.open(ask["out"], "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(engine.SAMPLE_RATE)
        w.writeframes((np.clip(sound, -1, 1) * 32767).astype("<i2").tobytes())
    return len(sound) / engine.SAMPLE_RATE


def main():
    models, threads = sys.argv[1], int(sys.argv[2])
    engine = OnnxV3LiteEngine(onnx_dir=models, codec_dir=models, threads=threads)
    presets = Path(vieneu.__file__).parent / "assets" / "voices_v3_turbo.json"
    voices = json.loads(presets.read_text(encoding="utf-8"))["presets"]
    answer(ready=True)
    for line in sys.stdin:
        try:
            answer(ok=True, seconds=read(engine, voices, json.loads(line)))
        except Exception as e:  # one bad sentence must not end the program
            print(repr(e), file=sys.stderr)
            answer(ok=False)


main()
