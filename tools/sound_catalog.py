"""Writes internal/sounds/catalog.json: the recorded instruments of Muse.

Run it only to add or change an instrument:

    python -I tools/sound_catalog.py <folder for downloads>

It needs numpy, and downloads every file once (about 2 GB) to record its size and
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
import zipfile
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
    # No commit: the recordings are in the zip files of a release.
    "choir": ("thepok/epic-choir", "", {
        "name": "epic-choir, made from VocalSet", "author": "thepok, and Wilkins, Seetharaman, Wahl and Pardo (2018)",
        "licence": "CC BY 4.0", "page": "https://github.com/thepok/epic-choir",
        "changes": "new SFZ files with even loudness, tuning and timing, and every note of the range",
        "files": "https://github.com/thepok/epic-choir/releases/download/v1.0/"}),
}

# The held sound of each instrument, and a gain that makes all of them equally loud.
INSTRUMENTS = {
    "Violin": ("vsco", "SViolinVib.sfz", 2),
    "Violins": ("vsco", "ViolinEnsSusVib.sfz", 2),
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
    "Organ": ("vsco", "OrganLoud.sfz", 2),
    "Soprano": ("choir", "S", 2.8),
    "Alto": ("choir", "A", 2.8),
    "Tenor": ("choir", "T", 2.8),
    "Bass": ("choir", "B", 2.8),
    "Piano": ("salamander", "", 1.3),
    "Guitar": ("guitar", "SpanishClassicalGuitar-20190618.sfz", 0.75),
    "BassGuitar": ("bass", "FingerBassYR 20190930.sfz", 0.66),
}

# Other ways to play, with recordings of their own.
STYLES = {
    "Violin": {"short": "SViolinSpic.sfz", "pluck": "SViolinPizz.sfz", "tremolo": "SViolinTrem.sfz"},
    "Violins": {"short": "ViolinEnsSpic.sfz", "pluck": "ViolinEnsPizz.sfz", "tremolo": "ViolinEnsTrem.sfz"},
    "Viola": {"short": "ViolaEnsSpic.sfz", "pluck": "ViolaEnsPizz.sfz", "tremolo": "ViolaEnsTrem.sfz"},
    "Cello": {"short": "CelloEnsSpic.sfz", "pluck": "CelloEnsPizz.sfz", "tremolo": "CelloEnsTrem.sfz"},
    "Contrabass": {"short": "ContrabassSpic.sfz", "pluck": "ContrabassPizz.sfz", "tremolo": "ContrabassTrem.sfz"},
    "Flute": {"short": "FluteStac.sfz"},
    "Oboe": {"short": "OboeStac.sfz"},
    "Clarinet": {"short": "ClarinetStac.sfz"},
    "Bassoon": {"short": "BassoonStac.sfz"},
    "Horn": {"short": "FHornStac.sfz"},
    "Trumpet": {"short": "TrumpetStac.sfz"},
    "Trombone": {"short": "TromboneStac.sfz"},
    "Tuba": {"short": "TubaStac.sfz"},
    "Timpani": {"tremolo": "TimpaniRolls.sfz"},
}
# Soft notes use another recording: the quiet stops of the organ.
SOFT = {"OrganLoud.sfz": "OrganQuiet.sfz"}
VOWELS = ["ah", "eh", "ee", "oh", "oo"]

LAYERS = [(3, 1, 36), (6, 37, 58), (9, 59, 80), (12, 81, 104), (15, 105, 127)]  # layer, softest, loudest

folder = sys.argv[1]


def home(source):
    """The address of the folder with the files of a source."""
    repo, commit, about = SOURCES[source]
    return about.get("files", f"https://raw.githubusercontent.com/{repo}/{commit}/")


def archive(path):
    """The zip file of the choir that a recording is in."""
    name = f"epic-choir-v1.0-{path.split('/')[1]}.zip"
    get("choir", name)
    return os.path.join(folder, "choir", name)


def get(source, path):
    place = os.path.join(folder, source, *path.split("/"))
    if os.path.exists(place):
        with open(place, "rb") as f:
            return f.read()
    if source == "choir" and not path.endswith(".zip"):
        packed = archive(path)
        os.makedirs(os.path.dirname(place), exist_ok=True)
        with zipfile.ZipFile(packed) as z, open(place, "wb") as f:
            f.write(z.read(path))
        return get(source, path)
    for attempt in range(4):
        try:
            address = home(source) + urllib.parse.quote(path)
            data = urllib.request.urlopen(address, timeout=300).read()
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


def load(source, path):
    """Both sides of a recording mixed, and its sample rate."""
    get(source, path)
    with wave.open(os.path.join(folder, source, *path.split("/"))) as f:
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


# How far a tone must have grown, next to its full loudness, where Muse begins to play it.
# Singers and string sections grow slowly, and would seem late.
GROWN = {"Soprano": 0.6, "Alto": 0.6, "Tenor": 0.6, "Bass": 0.6,
         "Organ": 0.5, "Violins": 0.35, "Viola": 0.35, "Cello": 0.35, "Contrabass": 0.35}


# Struck and plucked strings die away by themselves. The pipes of an organ stop at once.
RING = {"Harp": 12, "Timpani": 12, "Organ": 0.3, "pluck": 2}


def measure(source, path, key, overtones, short, grown):
    """Where a recording really starts, how loud it is, and how far out of tune."""
    sound, rate = load(source, path)
    level = rms(sound[: 2 * rate], int((0.1 if short else 0.3) * rate)).max()
    # With a slow tone, one vibration must not count as its loudness.
    begins = np.argmax(rms(sound, int((0.005 if short or grown <= 0.1 else 0.03) * rate)) > level * grown)
    skip = max(0, int(begins - 0.005 * rate))
    held = sound[skip + int((0.03 if short else 0.2) * rate) : skip + int((0.5 if short else 1.5) * rate)]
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
SHORTER = 2.5  # dB less for short notes, which follow each other closely


def regions_of(sfz, soft=None):
    """The recordings of a VSCO sound file: path, key, softest, loudest, and which of several
    recordings of the same note it is, counted from 1."""
    text = re.sub(r"//.*", "", get("vsco", sfz).decode("latin1").replace("\r", ""))
    base = re.search(r"default_path=(.*)", text)[1].strip().replace("\\", "/")
    release = re.search(r"ampeg_release=(\S+)", text)[1]
    known, out = names("vsco"), []
    for group in text.split("<group>")[1:]:
        turn = int((re.search(r"seq_position=(\d+)", group) or [0, 1])[1])
        if float((re.search(r"lorand=([\d.]+)", group) or [0, 0])[1]) > 0:
            turn = 2
        for region in group.split("<region>")[1:]:
            item = dict(re.findall(r"(\w+)=(.*?)\s*(?=\n|$)", region))
            path = known[(base + item["sample"].replace("\\", "/")).lower()]
            low, high = (0, 127) if soft is None else (0, 62) if soft else (63, 127)
            out.append((path, int(item["pitch_keycenter"]), max(low, int(item["lovel"])), min(high, int(item["hivel"])), turn))
    return out, release


def choir(part, vowel):
    """The recordings of one vowel: soft, middle and loud."""
    get("choir", f"epic-choir-v1.0-{part}.zip")
    out = []
    with zipfile.ZipFile(os.path.join(folder, "choir", f"epic-choir-v1.0-{part}.zip")) as z:
        for path in sorted(z.namelist()):
            found = re.fullmatch(rf"samples/{part}/{part}_{vowel}_(p|mf|f)_([A-G])(s?)(\d)\.wav", path)
            if found:
                loud, letter, sharp, octave = found.groups()
                key = 12 * (int(octave) + 1) + "C D EF G A B".index(letter) + len(sharp)
                out.append((path, key, *{"p": (0, 55), "mf": (56, 84), "f": (85, 127)}[loud], 1))
    return out, "0.3"


def even(name, source, regions, release, short=False, ring=0.5):
    """A new SFZ file in which all recordings are equally loud, in tune and on time.

    ring is the longest time in seconds that a note may sound after its end. More would cover
    the next notes."""
    with ThreadPoolExecutor(6) as pool:
        grown = GROWN.get(name, 0.2 if short else 0.1)
        found = dict(zip([r[0] for r in regions], pool.map(
            lambda r: measure(source, r[0], r[1], OVERTONES.get(name, 3), short, grown), regions), strict=True))
    release = min(float(release), ring)
    about = SOURCES[source][2]
    out = [f"// {name}: {about['name']}, {about['licence']}, {about['page']}",
           "// SFZ file made for Muse.",
           f"<global> ampeg_attack={0.04 if grown > 0.5 else 0.02 if grown > 0.1 and not short else 0.003} ampeg_release={release}"]
    edges = sorted({r[2] for r in regions if r[2] > 1} | {1}) + [128]
    # Only short sounds are repeated so fast that hearing one recording again would stand out.
    turns = max(r[4] for r in regions) if short else 1
    for low, high in zip(edges, edges[1:]):
        for turn in range(1, turns + 1):
            order = f" seq_length={turns} seq_position={turn}" if turns > 1 else ""
            out.append(f"<group> lovel={low} hivel={high - 1}{order}")
            # One recording for each pitch: the one made for this loudness, or the nearest.
            best = {}
            for path, key, soft, loud, which in regions:
                away = (max(soft - low, low - loud, 0), which != turn)
                if (turns > 1 or which == 1) and (key not in best or away < best[key][0]):
                    best[key] = (away, path)
            keys = sorted(best)
            tops = [(a + b) // 2 for a, b in zip(keys, keys[1:])] + [127]
            for key, bottom, top in zip(keys, [0] + [t + 1 for t in tops], tops):
                path = best[key][1]
                skip, level, cents = found[path]
                out.append(f"<region> sample={path} lokey={bottom} hikey={top} pitch_keycenter={key} "
                           f"offset={skip} volume={LEVEL - SHORTER * short - level:.1f} tune={-cents}")
    print(name, "keys", min(r[1] for r in regions), "to", max(r[1] for r in regions),
          "tuned by", sorted(-found[r[0]][2] for r in regions), file=sys.stderr)
    return "\n".join(out) + "\n"


def stretched(text):
    """Lets the lowest and highest recordings of an SFZ file play what is beyond them."""
    text = re.sub(r"\bkey=(\d+)", r"lokey=\1 hikey=\1 pitch_keycenter=\1", text.replace("\r", ""))
    low = min(map(int, re.findall(r"lokey=(\d+)", text)))
    high = max(map(int, re.findall(r"hikey=(\d+)", text)))
    return text.replace(f"lokey={low}", "lokey=0").replace(f"hikey={high}", "hikey=127")


def texts(name, source, sfz):
    """The sound files of one instrument, by style. The first one is for held notes."""
    if source == "vsco":
        regions, release = regions_of(sfz, False if sfz in SOFT else None)
        if sfz in SOFT:
            regions += regions_of(SOFT[sfz], True)[0]
        out = {"": even(name, source, regions, release, ring=RING.get(name, 0.5))}
        for style, other in STYLES.get(name, {}).items():
            out[style] = even(name, source, *regions_of(other), style != "tremolo", RING.get(style, 0.5))
        return out
    if source == "choir":
        out = {vowel: even(name, source, *choir(sfz, vowel)) for vowel in VOWELS}
        return {"": out.pop("ah")} | out
    return {"": piano() if source == "salamander" else stretched(get(source, sfz).decode("latin1"))}


def instrument(name, source, sfz, gain):
    """What the catalog says about one instrument."""
    own, paths, styles = [], set(), {}
    for style, text in texts(name, source, sfz).items():
        paths |= {path.strip() for path in re.findall(r"sample=(.*?)(?=\s+\w+=|\s*$)", text, re.M)}
        text = "<control> default_path=../\n" + text  # the file is in the folder "muse"
        styles[style] = f"muse/{name}{'-' if style else ''}{style}.sfz"
        own.append(entry(styles[style], text.encode()) | {"text": text})
    if source == "choir":
        paths.add("ATTRIBUTION.txt")
        with zipfile.ZipFile(os.path.join(folder, "choir", f"epic-choir-v1.0-{sfz}.zip")) as z:
            rest = [packed(z, path) for path in sorted(paths)]
    else:
        known = names(source)
        paths = {known[path.lower()] for path in paths}
        paths.add(known.get("license") or known["license.txt"])
        with ThreadPoolExecutor(12) as pool:
            rest = list(pool.map(lambda p: entry(p, get(source, p)), sorted(paths)))
    item = {"source": source, "sfz": styles.pop(""), "gain": gain}
    return item | ({"styles": styles} if styles else {}) | {"files": own + rest}


def entry(path, data):
    return {"path": path, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}


def packed(z, path):
    """A file inside a zip file, and where it is there, so that Muse downloads only that part."""
    info = z.getinfo(path)
    if info.compress_type != zipfile.ZIP_DEFLATED:
        raise ValueError(f"{path} is packed in another way")
    with open(z.filename, "rb") as f:
        f.seek(info.header_offset + 26)
        name, extra = np.frombuffer(f.read(4), "<u2")
    return entry(path, z.read(path)) | {
        "zip": os.path.basename(z.filename), "at": info.header_offset + 30 + int(name) + int(extra), "packed": info.compress_size}


with ThreadPoolExecutor(4) as several:
    made = list(several.map(lambda x: instrument(x[0], *x[1]), INSTRUMENTS.items()))
catalog = {
    "sources": {key: about | {"files": home(key)} for key, (_, _, about) in SOURCES.items()},
    "instruments": dict(zip(INSTRUMENTS, made, strict=True)),
}
target = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "sounds", "catalog.json")
with open(target, "w", encoding="utf8", newline="\n") as f:
    # One line for each file keeps changes easy to read.
    text = json.dumps(catalog, indent=1, ensure_ascii=False)
    text = re.sub(r'\{\s+("path".*?)\s+\}', lambda m: "{" + re.sub(r"\s*\n\s*", " ", m[1]) + "}", text, flags=re.S)
    f.write(text + "\n")
for name, item in catalog["instruments"].items():
    print(f"{name:12} {len(item['files']):4} files {sum(x['size'] for x in item['files']) / 1e6:6.1f} MB")
