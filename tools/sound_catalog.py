"""Writes internal/sounds/catalog.json: the recorded instruments of Muse.

Run it only to add or change an instrument:

    python -I tools/sound_catalog.py <folder for downloads>

It needs numpy, and downloads every file once (about 0.9 GB) to record its size and
SHA-256 sum. The orchestra gets new SFZ files: the original ones leave some notes silent,
and some notes are 20 dB louder or 0.2 s later than others.
Read docs/design/10-audio-tools.md first for the rules about licences.
"""
import hashlib
import json
import os
import re
import sys
import time
import wave
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor

import numpy as np

# Exact commits, so the files can never change.
SOURCES = {
    "vsco": ("sgossner/VSCO-2-CE", "6dd651d55dde97fd4028699be9d4481f26917891", {
        "name": "VSCO 2 Community Edition", "author": "Versilian Studios and Sam Gossner",
        "licence": "CC0 1.0", "page": "https://github.com/sgossner/VSCO-2-CE",
        "changes": "new SFZ files with even loudness, tuning and timing, and every note of the range"}),
    "salamander": ("sfzinstruments/SalamanderGrandPiano", "3382bf9496bba2486f5ab0de55a264d1dfc38404", {
        "name": "Salamander Grand Piano V3", "author": "Alexander Holm",
        "licence": "CC BY 3.0", "page": "https://github.com/sfzinstruments/SalamanderGrandPiano",
        "changes": "5 of the 16 loudness layers, a simpler SFZ file, and no pedal or key noises"}),
    "guitar": ("freepats/spanish-classical-guitar", "6f4eb1b092acc88f5448cea1a0001bd07b971af8", {
        "name": "Spanish Classical Guitar", "author": "Roberto, for the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/spanish-classical-guitar"}),
    "bass": ("freepats/electric-bass-YR", "8dcb7ea9116f417273ef8c030d15e7b3aa654301", {
        "name": "Finger Bass YR", "author": "Andrea Biasior, for the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/electric-bass-YR"}),
}

# One held sound for each instrument, and a gain that makes all of them equally loud.
INSTRUMENTS = {
    "Violin": ("vsco", "SViolinVib.sfz", 2),
    "Viola": ("vsco", "ViolaEnsSusVib.sfz", 2),
    "Cello": ("vsco", "CelloEnsSusVib.sfz", 2),
    "Contrabass": ("vsco", "ContrabassSusVB.sfz", 2),
    "Harp": ("vsco", "Harp.sfz", 2),
    "Flute": ("vsco", "FluteSusVib.sfz", 2),
    "Oboe": ("vsco", "OboeSusVib.sfz", 2),
    "Clarinet": ("vsco", "ClarinetSus.sfz", 2),
    "Bassoon": ("vsco", "BassoonSus.sfz", 2),
    "Horn": ("vsco", "FHornSus.sfz", 2),
    "Trumpet": ("vsco", "TrumpetSus.sfz", 2),
    "Trombone": ("vsco", "TromboneSus.sfz", 2),
    "Tuba": ("vsco", "TubaSus.sfz", 1.35),
    "Timpani": ("vsco", "Timpani.sfz", 2),
    "Piano": ("salamander", "", 1.3),
    "Guitar": ("guitar", "SpanishClassicalGuitar-20190618.sfz", 0.75),
    "BassGuitar": ("bass", "FingerBassYR 20190930.sfz", 0.66),
}

LAYERS = [(3, 1, 36), (6, 37, 58), (9, 59, 80), (12, 81, 104), (15, 105, 127)]  # layer, softest, loudest

folder = sys.argv[1]


def get(source, path):
    place = os.path.join(folder, source, *path.split("/"))
    if os.path.exists(place):
        with open(place, "rb") as f:
            return f.read()
    repo, commit, _ = SOURCES[source]
    for attempt in range(4):
        try:
            address = f"https://raw.githubusercontent.com/{repo}/{commit}/" + urllib.parse.quote(path)
            data = urllib.request.urlopen(address, timeout=60).read()
            break
        except OSError:
            if attempt == 3:
                raise
            time.sleep(2)
    os.makedirs(os.path.dirname(place), exist_ok=True)
    with open(place, "wb") as f:
        f.write(data)
    return data


def names(source):
    """All file names of a source, by lower case: some SFZ files use other capitals."""
    repo, commit, _ = SOURCES[source]
    place = os.path.join(folder, source + ".json")
    if not os.path.exists(place):
        address = f"https://api.github.com/repos/{repo}/git/trees/{commit}?recursive=1"
        with open(place, "wb") as f:
            f.write(urllib.request.urlopen(address, timeout=60).read())
    with open(place, encoding="utf8") as f:
        return {x["path"].lower(): x["path"] for x in json.load(f)["tree"] if x["type"] == "blob"}


def piano():
    """A plain SFZ file for the Salamander piano, made from its own lists."""
    keys = re.findall(r"lokey=(\d+) hikey=(\d+) pitch_keycenter=(\d+) sample=(\S+?)\$VEL", get("salamander", "Data/region.txt").decode())
    out = ["// Salamander Grand Piano V3 by Alexander Holm, CC BY 3.0. Shortened for Muse.",
           "<global> ampeg_attack=0.001 amp_veltrack=73"]
    for layer, low, high in LAYERS:
        silence = re.findall(r"\$OFF\d+ (\d+)", get("salamander", f"Data/vel_{layer:02}.txt").decode())
        out.append(f"<group> lovel={low} hivel={high}")
        for (lokey, hikey, center, name), skip in zip(keys, silence, strict=True):
            # The highest strings of a piano have no dampers, so they ring on.
            release = 0.4 if int(center) < 90 else 4
            out.append(f"<region> sample=Samples/{name}v{layer}.flac lokey={lokey} hikey={hikey} "
                       f"pitch_keycenter={center} offset={skip} ampeg_release={release}")
    return "\n".join(out) + "\n"


def load(path):
    """Both sides of a recording mixed, and its sample rate."""
    get("vsco", path)
    with wave.open(os.path.join(folder, "vsco", *path.split("/"))) as f:
        width, sides, rate = f.getsampwidth(), f.getnchannels(), f.getframerate()
        raw = np.frombuffer(f.readframes(f.getnframes()), np.uint8).reshape(-1, sides, width)
    whole = np.zeros(raw.shape[:2], np.int32)
    for k in range(width):
        whole |= raw[:, :, k].astype(np.int32) << (8 * (4 - width + k))
    return whole.mean(axis=1) / 2**31, rate


def rms(sound, window):
    """Loudness over time: the root mean square of a moving window."""
    total = np.concatenate([[0], np.cumsum(sound**2)])
    return np.sqrt(np.maximum(total[window:] - total[:-window], 0) / window)


OVERTONES = {"Timpani": 1}  # the other tones of a drum are not multiples of its note


def measure(path, key, overtones):
    """Where a recording really starts, how loud it is, and how far out of tune."""
    sound, rate = load(path)
    level = rms(sound[: 2 * rate], int(0.3 * rate)).max()
    begins = np.argmax(rms(sound, int(0.005 * rate)) > level / 10)
    skip = max(0, int(begins - 0.005 * rate))
    held = sound[skip + int(0.2 * rate) : skip + int(1.5 * rate)]
    size = 1 << 19
    strength = np.abs(np.fft.rfft(held * np.hanning(len(held)), size))
    hertz = 440 * 2 ** ((key - 69) / 12)
    # The average pitch near each overtone. The strongest one would be wrong with vibrato.
    cents, around = [], np.arange(-90, 91)
    for h in range(1, overtones + 1):
        power = strength[np.round(hertz * h * 2 ** (around / 1200) * size / rate).astype(int)] ** 2
        cents.append((power * around).sum() / power.sum())
    return skip, 20 * np.log10(level), round(float(np.median(cents)))


LEVEL = -20  # dB of the loudest notes


def orchestra(name, sfz):
    """A new SFZ file for a VSCO instrument, made from the recordings in the original one."""
    text = re.sub(r"//.*", "", get("vsco", sfz).decode("latin1").replace("\r", ""))
    base = re.search(r"default_path=(.*)", text)[1].strip().replace("\\", "/")
    release = re.search(r"ampeg_release=(\S+)", text)[1]
    known, regions = names("vsco"), []
    for group in text.split("<group>")[1:]:
        if re.search(r"seq_position=([2-9])", group):
            continue  # another recording of the same note, to vary repeated notes
        for region in group.split("<region>")[1:]:
            item = dict(re.findall(r"(\w+)=(.*?)\s*(?=\n|$)", region))
            path = known[(base + item["sample"].replace("\\", "/")).lower()]
            regions.append((path, int(item["pitch_keycenter"]), int(item["lovel"]), int(item["hivel"])))
    with ThreadPoolExecutor(6) as pool:
        found = dict(zip([r[0] for r in regions], pool.map(
            lambda r: measure(r[0], r[1], OVERTONES.get(name, 3)), regions), strict=True))
    out = [f"// {name} from VSCO 2 Community Edition by Versilian Studios, CC0. SFZ file made for Muse.",
           f"<global> ampeg_attack=0.003 ampeg_release={release}"]
    edges = sorted({r[2] for r in regions if r[2] > 1} | {1}) + [128]
    for low, high in zip(edges, edges[1:]):
        out.append(f"<group> lovel={low} hivel={high - 1}")
        # One recording for each pitch: the one made for this loudness, or the nearest.
        best = {}
        for path, key, soft, loud in regions:
            away = max(soft - low, low - loud, 0)
            if key not in best or away < best[key][0]:
                best[key] = (away, path)
        keys = sorted(best)
        tops = [(a + b) // 2 for a, b in zip(keys, keys[1:])] + [127]
        for key, bottom, top in zip(keys, [0] + [t + 1 for t in tops], tops):
            path = best[key][1]
            skip, level, cents = found[path]
            out.append(f"<region> sample={path} lokey={bottom} hikey={top} pitch_keycenter={key} "
                       f"offset={skip} volume={LEVEL - level:.1f} tune={-cents}")
    print(name, "keys", min(r[1] for r in regions), "to", max(r[1] for r in regions),
          "tuned by", sorted(-found[r[0]][2] for r in regions), file=sys.stderr)
    return "\n".join(out) + "\n"


def stretched(text):
    """Lets the lowest and highest recordings of an SFZ file play what is beyond them."""
    text = re.sub(r"\bkey=(\d+)", r"lokey=\1 hikey=\1 pitch_keycenter=\1", text.replace("\r", ""))
    low = min(map(int, re.findall(r"lokey=(\d+)", text)))
    high = max(map(int, re.findall(r"hikey=(\d+)", text)))
    return text.replace(f"lokey={low}", "lokey=0").replace(f"hikey={high}", "hikey=127")


def files(name, source, sfz):
    """The files of one instrument: the sound file, its recordings, and the licence."""
    if source == "vsco":
        text = orchestra(name, sfz)
    elif source == "salamander":
        text = piano()
    else:
        text = stretched(get(source, sfz).decode("latin1"))
    known = names(source)
    paths = {known[path.strip().lower()] for path in re.findall(r"sample=(.*?)(?=\s+\w+=|\s*$)", text, re.M)}
    paths.add(known.get("license") or known["license.txt"])
    text = "<control> default_path=../\n" + text  # the file is in the folder "muse"
    with ThreadPoolExecutor(12) as pool:
        return [entry(f"muse/{name}.sfz", text.encode()) | {"text": text}] + list(
            pool.map(lambda p: entry(p, get(source, p)), sorted(paths)))


def entry(path, data):
    return {"path": path, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}


catalog = {
    "sources": {
        key: about | {"files": f"https://raw.githubusercontent.com/{repo}/{commit}/"}
        for key, (repo, commit, about) in SOURCES.items()
    },
    "instruments": {
        name: {"source": source, "sfz": f"muse/{name}.sfz", "gain": gain, "files": files(name, source, sfz)}
        for name, (source, sfz, gain) in INSTRUMENTS.items()
    },
}
target = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "sounds", "catalog.json")
with open(target, "w", encoding="utf8", newline="\n") as f:
    # One line for each file keeps changes easy to read.
    text = json.dumps(catalog, indent=1, ensure_ascii=False)
    text = re.sub(r'\{\s+("path".*?)\s+\}', lambda m: "{" + re.sub(r"\s*\n\s*", " ", m[1]) + "}", text, flags=re.S)
    f.write(text + "\n")
for name, item in catalog["instruments"].items():
    print(f"{name:12} {len(item['files']):4} files {sum(x['size'] for x in item['files']) / 1e6:6.1f} MB")
