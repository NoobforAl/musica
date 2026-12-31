"""Finds out whether the judge of musica compare can be trusted.

It plays every example, spoils the sound on purpose, and counts how often musica-judge
gives the clean version the higher score. A scale that is right in fewer than 80 of 100 pairs is
not shown to people. The rule was fixed before the first run, with four kinds of damage: noise, tuning,
clipping and dull sound. Clicks are counted apart. Write the result to docs/judge.md.

    python -I tools/judge_check.py <musica> <musica-judge> <model.onnx> <folder for sounds> [pieces]

It needs numpy. The model comes from: musica models get judge
"""
import json
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import numpy as np

RATE = 48000
SECONDS = 20
SCALES = ["enjoyment", "usefulness", "complexity", "quality"]
LEAST = 0.8


def read(path):
    data = path.read_bytes()
    at, kind, bits = 12, 0, 0
    while at < len(data):
        name, size = data[at:at + 4], int.from_bytes(data[at + 4:at + 8], "little")
        body = data[at + 8:at + 8 + size]
        if name == b"fmt ":
            kind, bits = int.from_bytes(body[:2], "little"), int.from_bytes(body[14:16], "little")
            assert int.from_bytes(body[2:4], "little") == 2 and int.from_bytes(body[4:8], "little") == RATE
            if kind == 0xFFFE:
                kind = int.from_bytes(body[24:26], "little")
        if name == b"data":
            if kind == 3 and bits == 32:
                return np.frombuffer(body, "<f4").reshape(-1, 2).astype(float)
            assert kind == 1 and bits == 24, (kind, bits)
            raw = np.frombuffer(body, np.uint8).reshape(-1, 3).astype(np.int32)
            whole = (raw[:, 0] << 8 | raw[:, 1] << 16 | raw[:, 2] << 24) >> 8
            return whole.reshape(-1, 2) / 2**23
        at += 8 + size + size % 2
    raise ValueError(path)


def write(path, x):
    body = x.astype("<f4").tobytes()
    head = b"RIFF" + (36 + len(body)).to_bytes(4, "little") + b"WAVEfmt " + (16).to_bytes(4, "little")
    head += (3).to_bytes(2, "little") + (2).to_bytes(2, "little") + RATE.to_bytes(4, "little")
    head += (RATE * 8).to_bytes(4, "little") + (8).to_bytes(2, "little") + (32).to_bytes(2, "little")
    path.write_bytes(head + b"data" + len(body).to_bytes(4, "little") + body)


def rms(x):
    return np.sqrt(np.mean(x**2)) + 1e-12


def wobble(x, cents):
    """The pitch slowly goes up and down, 0.7 times a second. The notes stay in time."""
    t = np.arange(len(x)) / RATE
    turn = 2 * np.pi * 0.7
    late = (2 ** (cents / 1200) - 1) / turn * RATE * np.sin(turn * t)
    return np.stack([np.interp(np.arange(len(x)) + late, np.arange(len(x)), x[:, c]) for c in (0, 1)], 1)


def dull(x, hz):
    f = np.fft.rfftfreq(len(x), 1 / RATE)
    return np.fft.irfft(np.fft.rfft(x, axis=0) * (1 / np.sqrt(1 + (f / hz) ** 8))[:, None], len(x), axis=0)


def clipped(x, decibels):
    x = x / np.abs(x).max() * 10 ** (decibels / 20)
    return np.clip(x, -1, 1)


def versions(players):
    """Every version of a piece. The players are {name: sound}, and together they are the piece."""
    random = np.random.default_rng(1)
    clean = sum(players.values())
    pitched = {n: p for n, p in players.items() if "drum" not in n.lower()} or players
    name = max(pitched, key=lambda n: rms(pitched[n]))
    rest = clean - players[name]
    hiss = random.normal(size=clean.shape)
    hiss *= rms(clean) / rms(hiss)
    out = {("clean", 0): clean}
    for strength, (below, cents, over, hz) in enumerate([(35, 25, 9, 3000), (20, 60, 18, 1200)], 1):
        out["noise", strength] = clean + hiss * 10 ** (-below / 20)
        out["tuning", strength] = rest + wobble(players[name], cents)
        out["clipping", strength] = clipped(clean, over)
        out["dull", strength] = dull(clean, hz)
    ticks = clean.copy()
    ticks[random.integers(RATE, len(clean) - RATE, 10)] += 4 * rms(clean)
    out["clicks", 1] = ticks
    return out


def render(musica, piece, folder):
    folder.mkdir(parents=True, exist_ok=True)
    subprocess.run([musica, "render", piece, folder / "all.wav", "--players"], check=True, capture_output=True)
    files = [f for f in sorted(folder.glob("*.wav")) if f.name != "all.wav"]
    players = {f.stem: read(f) for f in files} or {"all": read(folder / "all.wav")}
    size = min(len(p) for p in players.values())
    whole = sum(p[:size] for p in players.values())
    # The loudest 20 seconds, so that no piece is judged by its rests.
    power = np.concatenate([[0], np.cumsum(np.sum(whole**2, 1))])
    long = min(size, SECONDS * RATE)
    at = int(np.argmax(power[long:] - power[:-long])) if size > long else 0
    return {n: p[at:at + long] for n, p in players.items()}


def main():
    musica, judge, model, folder = sys.argv[1:5]
    musica, judge, model, folder = (Path(p).resolve() for p in (musica, judge, model, folder))
    pieces = [Path(p) for p in sys.argv[5:]] or sorted(Path("examples").glob("*.muse"))
    runtime = judge.parent
    kept = folder / "results.json"
    assert len({p.stem for p in pieces}) == len(pieces), "two pieces have the same name"
    results = {}

    def prepare(piece):
        place = folder / piece.stem
        made = versions(render(musica, piece.resolve(), place / "players"))
        files = {}
        for (kind, strength), sound in made.items():
            files[kind, strength] = place / f"{kind}-{strength}.wav"
            write(files[kind, strength], sound)
        return files

    with ThreadPoolExecutor(3) as pool:
        ready = list(pool.map(prepare, pieces))
    for piece, files in zip(pieces, ready):
        said = subprocess.run([judge, runtime, model, *files.values()], check=True, capture_output=True, text=True)
        results[piece.stem] = {f"{k}-{s}": r for (k, s), r in zip(files, json.loads(said.stdout)["files"])}
        kept.write_text(json.dumps(results, indent=1))
        print(piece.stem, " ".join(f"{k}:{r['scores']['quality']:.1f}" for k, r in results[piece.stem].items()), flush=True)

    kinds = [k for k in next(iter(results.values())) if k != "clean-0"]
    print("\nHow often the clean version gets the higher score:\n")
    print("| Spoiled by | " + " | ".join(SCALES) + " |\n|---|" + "---|" * len(SCALES))
    total = dict.fromkeys(SCALES, 0)
    for kind in kinds:
        row = []
        for scale in SCALES:
            right = sum(r["clean-0"]["scores"][scale] > r[kind]["scores"][scale] for r in results.values())
            total[scale] += right if kind != "clicks-1" else 0
            row.append(f"{right}/{len(results)}")
        print(f"| {kind} | " + " | ".join(row) + " |")
    pairs = (len(kinds) - 1) * len(results)
    print("| **all without clicks** | " + " | ".join(f"**{100 * total[s] / pairs:.0f}%**" for s in SCALES) + " |")
    print("\nshown:", [s for s in SCALES if total[s] >= LEAST * pairs])

    def seen(kind, better):
        return f"{sum(better(r['clean-0'], r[kind]) for r in results.values())}/{len(results)}"

    print("\nWhat the plain measurements notice:")
    for kind in ("noise-1", "noise-2"):
        print(kind, "more noise by 3 dB:", seen(kind, lambda a, b: b["noise"] > a["noise"] + 3))
    for kind in ("dull-1", "dull-2"):
        print(kind, "less bright by a tenth:", seen(kind, lambda a, b: b["brightness"] < 0.9 * a["brightness"]))
    print("clicks-1, at least 5 of 10 found:", seen("clicks-1", lambda a, b: b["clicks"] >= a["clicks"] + 5))
    print("clicks in the clean versions:", {n: r["clean-0"]["clicks"] for n, r in results.items() if r["clean-0"]["clicks"]})


if __name__ == "__main__":
    main()
