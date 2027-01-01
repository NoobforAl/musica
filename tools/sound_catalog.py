"""Writes internal/sounds/catalog.json: the recorded instruments of Muse.

Run it only to add or change an instrument:

    python -I tools/sound_catalog.py <folder for downloads> [instruments to renew, or all]
    python -I tools/sound_catalog.py <folder for downloads> loops [instruments]

The second one only looks for the loops of held notes again.

It needs numpy and the program ffmpeg, and downloads every file once (about 4 GB) to record its size and
SHA-256 sum. The orchestra gets new SFZ files: the original ones leave some notes silent,
and some notes are 20 dB louder or 0.2 s later than others.
Read docs/design/10-audio-tools.md first for the rules about licences.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
import threading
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
        "changes": "5 of the 16 loudness layers (all of them in the large one), and a simpler SFZ file, derived from the one by kinwie on that page"}),
    "guitar": ("freepats/spanish-classical-guitar", "6f4eb1b092acc88f5448cea1a0001bd07b971af8", {
        "name": "Spanish Classical Guitar", "author": "Roberto, for the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/spanish-classical-guitar"}),
    "eguitar": ("freepats/electric-guitar-FSBS-clean", "192cf0d9bf2c4ba6ead8e3524ba3f78818e4fe91", {
        "name": "Electric Guitar FSBS, clean", "author": "the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/electric-guitar-FSBS-clean",
        "changes": "a new SFZ file with even loudness, tuning and timing"}),
    "ukulele": ("freepats/ukulele1", "86d345f6f7b79a106ace98eca0da19b087786dba", {
        "name": "Ukulele", "author": "Mateusz Dąbrowski, for the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/ukulele1",
        "changes": "a new SFZ file with even loudness, tuning and timing"}),
    "accordion": ("freepats/button-accordion-HN", "d70d16456fd99305d1c24c612b205ab38846eb0f", {
        "name": "Button Accordion HN", "author": "Jeff Stauffer and michael02022, for the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/button-accordion-HN"}),
    "banjo": ("sfzinstruments/ganjo", "ccff5cd5cd3b513873a48994c07724d9d3c39e1c", {
        "name": "Ganjo, a banjo with six strings", "author": "itsclipping",
        "licence": "CC0 1.0", "page": "https://github.com/sfzinstruments/ganjo",
        "changes": "a new SFZ file with even loudness, tuning and timing"}),
    "basses": ("sfzinstruments/karoryfer.black-and-blue-basses", "6e7d674cdb41be7a54dbccb15472401ad01099b9", {
        "name": "Black And Blue Basses", "author": "Karoryfer Samples",
        "licence": "CC0 1.0", "page": "https://github.com/sfzinstruments/karoryfer.black-and-blue-basses",
        "changes": "only the black bass, 2 of the 4 recordings of each note, and a new SFZ file with even loudness, tuning and timing"}),
    "bass": ("freepats/electric-bass-YR", "8dcb7ea9116f417273ef8c030d15e7b3aa654301", {
        "name": "Finger Bass YR", "author": "Andrea Biasior, for the FreePats project",
        "licence": "CC0 1.0", "page": "https://github.com/freepats/electric-bass-YR"}),
    "vcsl": ("sgossner/VCSL", "c1ea7bcc3c7309650ab0da9d15c9cd1fbc4a4c7e", {
        "name": "Versilian Community Sample Library", "author": "Versilian Studios and contributors",
        "licence": "CC0 1.0", "page": "https://github.com/sgossner/VCSL",
        "changes": "new SFZ files with even loudness, tuning and timing, and every note of the range"}),
    "sax": ("sfzinstruments/MTG.SoloSax", "b494d256549b3d088fdec176ce82867f8a1f58b2", {
        "name": "MTG Solo Saxophones", "author": "Music Technology Group, Universitat Pompeu Fabra; SFZ version by kinwie",
        "licence": "CC BY 4.0", "page": "https://github.com/sfzinstruments/MTG.SoloSax",
        "changes": "new SFZ files with even loudness, tuning and timing, and no breath or key noises"}),
    "drums": ("sfzinstruments/virtuosity_drums", "9f04cf9a734527edfbb0a4eee1f674e45bbf71bc", {
        "name": "Virtuosity Drums", "author": "Versilian Studios, Karoryfer Samples and Austin McMahon",
        "licence": "CC0 1.0", "page": "https://github.com/sfzinstruments/virtuosity_drums",
        "changes": "one microphone for each drum, fewer loudness layers, and a new SFZ file"}),
    "steel": ("sfzinstruments/jlearman.SteelDrum", "dc15a36ad69a43b0d240fcbd0cc78fbc61b2b47e", {
        "name": "jSteelDrum", "author": "Jeff Learman",
        "licence": "The Unlicense (public domain)", "page": "https://github.com/sfzinstruments/jlearman.SteelDrum",
        "changes": "a new SFZ file with even loudness, tuning and timing"}),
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
    "Piccolo": ("vsco", "PiccoloSus.sfz", 2),
    "UprightPiano": ("vsco", "UprightPiano.sfz", 2),
    "SopranoRecorder": ("vcsl", "", 2),
    "AltoRecorder": ("vcsl", "", 2),
    "SopranoSax": ("sax", "sop", 2),
    "AltoSax": ("sax", "alt", 2),
    "TenorSax": ("sax", "ten", 2),
    "BaritoneSax": ("sax", "bar", 2),
    "Harpsichord": ("vcsl", "", 2),
    "ElectricPiano": ("vcsl", "", 2),
    "Marimba": ("vcsl", "", 2),
    "Vibraphone": ("vcsl", "", 2),
    "Xylophone": ("vcsl", "", 2),
    "Glockenspiel": ("vcsl", "", 2),
    "TubularBells": ("vcsl", "", 2),
    "SteelDrum": ("steel", "jSteelDrum.sfz", 2),
    "DrumKit": ("drums", "", 2),
    "OrchestralPercussion": ("vcsl", "", 2),
    "LatinPercussion": ("vcsl", "", 2),
    "HandDrums": ("vcsl", "", 2),
    "Piano": ("salamander", "", 1.3),
    "Guitar": ("guitar", "SpanishClassicalGuitar-20190618.sfz", 0.75),
    "BassGuitar": ("basses", "", 2),
    "ElectricGuitar": ("eguitar", "", 1.5),
    "Ukulele": ("ukulele", "", 2),
    "Banjo": ("banjo", "", 2),
    "Accordion": ("accordion", "PRESET Button Accordion HN tuned.sfz", 0.35),
}

# Other ways to play, with recordings of their own.
STYLES = {
    "Violin": {"short": "SViolinSpic.sfz", "pluck": "SViolinPizz.sfz", "tremolo": "SViolinTrem.sfz"},
    "Violins": {"short": "ViolinEnsSpic.sfz", "pluck": "ViolinEnsPizz.sfz", "tremolo": "ViolinEnsTrem.sfz"},
    "Viola": {"short": "ViolaEnsSpic.sfz", "pluck": "ViolaEnsPizz.sfz", "tremolo": "ViolaEnsTrem.sfz"},
    "Cello": {"short": "CelloEnsSpic.sfz", "pluck": "CelloEnsPizz.sfz", "tremolo": "CelloEnsTrem.sfz"},
    "Contrabass": {"short": "ContrabassSpic.sfz", "pluck": "ContrabassPizz.sfz", "tremolo": "ContrabassTrem.sfz"},
    "Piccolo": {"short": "PiccoloStac.sfz"},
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
# Recordings that are found by their names: the pattern of the path, with the note, its loudness
# and its turn, then the loudness words from soft to loud, and the release in seconds.
# These libraries count octaves from another number: their C3 is the middle C, our C4.
NAMED = {
    "BassGuitar": {
        "": (r"Samples/darkblack/reg/darkblack_(?P<note>[a-g]b?\d)_(?P<loud>\w+)_rr(?P<turn>[12]).wav", "p mp mf f", 0.15),
        "short": (r"Samples/darkblack/stac/darkblack_(?P<note>[a-g]b?\d)_stac_rr(?P<turn>\d).wav", "", 0.1)},
    "ElectricGuitar": {"": (r"samples/bridge/(?P<note>[A-G]#?\d)_s\d(?P<loud>|_soft)_0(?P<turn>\d).flac", "_soft |", 0.25)},
    "Ukulele": {"": (r"samples/(?P<note>[A-G]#?\d).flac", "", 0.35)},
    "Banjo": {"": (r"Common/Banjo_Common - (?P<note>[A-G]#?\d)(_(?P<turn>[2-4]))?.wav", "", 0.25)},
    "SopranoRecorder": {
        "": (r".*/Baroque Soprano Recorder/Sustain/SopRecorder_Sus_(?P<note>[A-G]#?\d)_rr1_Main.wav", "", 0.4),
        "short": (r".*/Baroque Soprano Recorder/Staccato/SopRecorder_Stac_(?P<note>[A-G]#?\d)_rr1_Main.wav", "", 0.4)},
    "AltoRecorder": {
        "": (r".*/Baroque Alto Recorder/SusVib/AltRecorder_SusVib_(?P<note>[A-G]#?\d)_rr1_Main.wav", "", 0.4),
        "short": (r".*/Baroque Alto Recorder/Staccato/AltRecorder_Stac_(?P<note>[A-G]#?\d)_rr1_Main.wav", "", 0.4)},
    "Harpsichord": {"": (r".*/Harpsichord, Flemish/Sustains/Low/HarpsiRH_Low_Far_(?P<note>[A-G]#?\d)_rr1.wav", "", 0.2)},
    "ElectricPiano": {"": (r".*/FM Piano/FMPiano_(?P<note>[A-G]#?\d)_vl(?P<loud>\d).wav", "1 2 3", 0.3)},
    "Marimba": {"": (r".*/Marimba/Marimba_hit_Outrigger_(?P<note>[A-G]#?\d)_(?P<loud>\w+)_01.wav", "soft med loud", 1.5)},
    "Vibraphone": {"": (r".*/Vibraphone/Soft Mallets/Vibes_soft_(?P<note>[A-G]#?\d)_v(?P<loud>\d)_rr\d_Main.wav", "1 2", 1)},
    "Xylophone": {"": (r".*/Xylophone/Medium Mallets/Xylo_Medium_(?P<note>[A-G]#?\d)_(?P<loud>\w+)_01_far.wav", "pp ff", 1)},
    "Glockenspiel": {"": (r".*/Struck Idiophones/Glockenspiel/glock_(?P<loud>\w+)_(?P<note>[A-G]#?\d)_\d+.wav", "soft medium loud", 3)},
    "TubularBells": {"": (r".*/Tubular Bells 1/chimes_(?P<note>[A-G]#?\d)_(?P<loud>\w+)_rr\d.wav", "pp|p f|ff|fff", 4)},
}
HIT = r"Idiophones/Struck Idiophones/"
SKIN = r"Membranophones/Struck Membranophones/"
# The key of each drum (see drumKeys in internal/instrument), its recordings, and how much
# louder it is than the others in dB. In a pattern, "loud" is how hard it was struck.
DRUMS = {
    "DrumKit": {
        36: (r"Samples/kickmic/kick/kickmic_kick_snon_vl(?P<loud>\d+)_rr(?P<turn>\d).flac", 2),
        38: (r"Samples/mid/snare/mid_snare_center_vl(?P<loud>\d+).flac", 0),
        37: (r"Samples/mid/snare/mid_snare_crossstick_vl(?P<loud>\d+).flac", -5),
        48: (r"Samples/mid/htom/mid_htom_center_vl(?P<loud>\d+).flac", 0),
        45: (r"Samples/mid/htom/mid_htom_offcenter_vl(?P<loud>\d+).flac", 0, -350),  # there are two toms only
        41: (r"Samples/mid/ltom/mid_ltom_center_vl(?P<loud>\d+).flac", 0),
        42: (r"Samples/mid/hh/mid_hh_closed_vl(?P<loud>\d+)_rr(?P<turn>\d).flac", -9),
        46: (r"Samples/mid/hh/mid_hh_open_vl(?P<loud>\d+)_rr(?P<turn>\d).flac", -8),
        51: (r"Samples/oh/ride/oh_ride_ride_vl(?P<loud>\d+)_rr(?P<turn>\d).flac", -8),
        49: (r"Samples/oh/crash/oh_crash_crash_vl(?P<loud>\d+)_rr(?P<turn>\d).flac", -3)},
    "OrchestralPercussion": {
        38: (SKIN + r"Snare Drum, Modern 1/Snare2_HitSN_v(?P<loud>\d)_rr(?P<turn>\d)_Mid.wav", 0),
        35: (SKIN + r"Bass Drum 1/BDrumNew_hit_v(?P<loud>\d)_rr(?P<turn>\d)_Sum.wav", 2),
        57: (HIT + r"Clash Cymbals 1/cymbal_crash1_(?P<loud>pp|mp|mf|ff)(?P<turn>\d).wav", 0),
        49: (HIT + r"Suspended Cymbal 1/susCymb1_hit_(?P<loud>pp|mp|f|fff)1.wav", -3),
        52: (HIT + r"Gong 1/gong_(?P<loud>p|mf|f|fff).wav", 0),
        81: (HIT + r"Triangles/Triangle1_Hit_v(?P<loud>\d)_rr(?P<turn>\d)_Mid.wav", -9),
        54: (HIT + r"Tambourine 1/Tamb1_Hit_v(?P<loud>\d)_rr1_Mid.wav", -5),
        83: (HIT + r"Sleigh Bells/Sleighbells_Hit_rr(?P<turn>\d)_Mid.wav", -8),
        39: (HIT + r"Slapstick/slapstick_rr(?P<turn>\d).wav", -2),
        76: (HIT + r"Woodblock/wood_click_(?P<loud>pp|mp|f|ff)(_rr(?P<turn>\d))?.wav", -5)},
    "LatinPercussion": {
        63: (SKIN + r"Conga/Conga_HitN_v(?P<loud>\d)_rr(?P<turn>\d)_Sum.wav", 0),
        64: (SKIN + r"Conga/Tumba_HitN_v(?P<loud>\d)_rr(?P<turn>\d)_Sum.wav", 0),
        60: (SKIN + r"Bongos/BongoH_Hit1_v(?P<loud>\d)_rr(?P<turn>\d)_Mid.wav", -2),
        61: (SKIN + r"Bongos/BongoL_Hit1_v(?P<loud>\d)_rr(?P<turn>\d)_Mid.wav", -2),
        75: (HIT + r"Claves/Claves1_Hit_v(?P<loud>\d)_rr1_Mid.wav", -6),
        73: (HIT + r"Guiro/Guiro_Med_rr1_Mid.wav", -8),
        56: (HIT + r"Cowbells/Cowbell1_Normal_v(?P<loud>\d)_rr1_Mid.wav", -5),
        69: (HIT + r"Cabasa/Cabasa1_Rub_v(?P<loud>\d)_rr(?P<turn>\d)_Mid.wav", -9),
        70: (HIT + r"Shaker, Large/LShaker_Shake1D_rr(?P<turn>\d)_Mid.wav", -9),
        67: (HIT + r"Agogo Bells/Agogo_High_v(?P<loud>\d)_rr1_Mid.wav", -7),
        68: (HIT + r"Agogo Bells/Agogo_Low_v(?P<loud>\d)_rr1_Mid.wav", -7)},
    "HandDrums": {
        36: (HIT + r"Cajon/Cajon_hit1_(?P<loud>mp|f|fff)_rr(?P<turn>\d).wav", 1),
        38: (HIT + r"Cajon/Cajon_hit3_(?P<loud>pp|mp|f|fff)_rr(?P<turn>\d).wav", -2),
        64: (SKIN + r"Darbuka/Darbuka_1_hit_vl(?P<loud>\d)_rr(?P<turn>\d).wav", 0),
        62: (SKIN + r"Darbuka/Darbuka_3_hit_vl(?P<loud>\d)_rr(?P<turn>\d).wav", -4),
        41: (SKIN + r"Frame Drum/HDrumL_Hit_v(?P<loud>\d)_rr(?P<turn>\d)_Sum.wav", 0)},
}
LARGE = {"Piano"}  # these also have a version with many more recordings
LOUDNESS = "ppp pp p mp mf f ff fff".split()

# Soft notes use another recording: the quiet stops of the organ.
SOFT = {"OrganLoud.sfz": "OrganQuiet.sfz"}
VOWELS = ["ah", "eh", "ee", "oh", "oo"]

LAYERS = [(3, 1, 36), (6, 37, 58), (9, 59, 80), (12, 81, 104), (15, 105, 127)]  # layer, softest, loudest
# Every layer, for people who want the large piano. The middle of each one above stays where it is.
ALL_LAYERS = [(n, low, high) for n, (low, high) in enumerate([
    (1, 10), (11, 19), (20, 27), (28, 34), (35, 41), (42, 48), (49, 55), (56, 62), (63, 70), (71, 78), (79, 86),
    (87, 94), (95, 102), (103, 110), (111, 119), (120, 127)], 1)]

folder = sys.argv[1]
listing = threading.Lock()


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
    with listing:  # several instruments ask at the same time
        if not os.path.exists(place):
            address = f"https://api.github.com/repos/{repo}/git/trees/{commit}?recursive=1"
            data = urllib.request.urlopen(address, timeout=60).read()
            with open(place, "wb") as f:
                f.write(data)
    with open(place, encoding="utf8") as f:
        return {x["path"].lower(): x["path"] for x in json.load(f)["tree"] if x["type"] == "blob"}


def piano(layers):
    """A plain SFZ file for the Salamander piano, made from its own lists."""
    keys = re.findall(r"lokey=(\d+) hikey=(\d+) pitch_keycenter=(\d+) sample=(\S+?)\$VEL", get("salamander", "Data/region.txt").decode())
    out = ["// Salamander Grand Piano V3 by Alexander Holm, CC BY 3.0. Changed for Musica.",
           "// Made from the SFZ file by kinwie: https://github.com/sfzinstruments/SalamanderGrandPiano",
           "<global> ampeg_attack=0.001 amp_veltrack=73"]
    for layer, low, high in layers:
        silence = re.findall(r"\$OFF\d+ (\d+)", get("salamander", f"Data/vel_{layer:02}.txt").decode())
        out.append(f"<group> lovel={low} hivel={high}")
        for (lokey, hikey, center, name), skip in zip(keys, silence, strict=True):
            # The highest strings of a piano have no dampers, so they ring on.
            release = 0.4 if int(center) < 90 else 4
            out.append(f"<region> sample=Samples/{name}v{layer}.flac lokey={lokey} hikey={hikey} "
                       f"pitch_keycenter={center} offset={skip} ampeg_release={release}")
    return "\n".join(out + released("str_res") + released("hammer") + PEDAL) + "\n"


# The noise of the pedal, 6 dB louder than in the original: so loud was the version that was chosen by
# listening. The engine starts it with this controller.
# What is heard when it goes down ends when it goes up.
PEDAL = ["<global> trigger=attack hikey=-1 loop_mode=one_shot seq_length=2 amp_veltrack=0",
         "<group> volume=-14 on_locc300=64 on_hicc300=127 group=6 off_by=7 off_time=0.1",
         "<region> seq_position=1 sample=Samples/pedalD1.flac", "<region> seq_position=2 sample=Samples/pedalD2.flac",
         "<group> volume=-13 on_locc300=0 on_hicc300=63 group=7",
         "<region> seq_position=1 sample=Samples/pedalU1.flac", "<region> seq_position=2 sample=Samples/pedalU2.flac"]


def released(name):
    """What is heard when a key of the piano goes up: the strings ring on a little, and the key
    makes a small noise. Loudness and keys are those of the original. A note that was held long
    has faded, so this is softer then (rt_decay, dB for each second)."""
    text = re.sub(r"//.*", "", get("salamander", f"Data/{name}.txt").decode()).replace("$EXT", "flac")
    top = re.search(r"^group=\d+", text, re.M)[0]
    out = [f"<global> trigger=release note_polyphony=1 off_time=0.5 {top}"]
    for line in re.sub(r"(<group>)\s*", r"\1 ", text).splitlines():
        if line.startswith("<group>"):
            out.append(line)
        elif line.startswith("<region>"):
            out.append(line.replace("sample=", "sample=Samples/"))
        elif out[-1].startswith("<group>") and line.strip():
            out[-1] += " " + line.strip()
    return [" ".join(re.sub(r"\b(group|region)_label=\S+", "", line).split()) for line in out]


def load(source, path):
    """Both sides of a recording mixed, and its sample rate."""
    get(source, path)
    place = os.path.join(folder, source, *path.split("/"))
    with open(place, "rb") as f:
        whole = f.read(4096).find(b"fmt ")
        f.seek(whole + 8)
        numbers = whole > 0 and f.read(2) == b"\x01\x00"  # not a FLAC file, and not one with fractions
    if not numbers:
        plain = place + ".plain.wav"
        if not os.path.exists(plain):
            subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", place, "-c:a", "pcm_s24le", plain], check=True, stdin=subprocess.DEVNULL)
        place = plain
    with wave.open(place) as f:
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


# The other tones of drums and bars are not multiples of their note. In a bell, not even the
# note itself is there: people hear it from the others. Those bells keep their own tuning.
OVERTONES = {"Timpani": 1, "Marimba": 1, "Vibraphone": 1, "Xylophone": 1, "Glockenspiel": 1, "SteelDrum": 1, "TubularBells": 0}


# Octaves from the note in the name of a recording to the one that is heard: the piccolo is
# named as written.
OCTAVE = {"Piccolo": 1, "ElectricPiano": -1, "BassGuitar": -2, "ElectricGuitar": -1, "Ukulele": -1, "Banjo": -2}


# How far a tone must have grown, next to its full loudness, where Muse begins to play it.
# Singers and string sections grow slowly, and would seem late.
GROWN = {"Soprano": 0.6, "Alto": 0.6, "Tenor": 0.6, "Bass": 0.6,
         "Organ": 0.5, "Violins": 0.35, "Viola": 0.35, "Cello": 0.35, "Contrabass": 0.35}


# Struck and plucked strings die away by themselves. The pipes of an organ stop at once.
RING = {"Harp": 12, "Timpani": 12, "Organ": 0.3, "pluck": 2, "SteelDrum": 2,
        "Marimba": 12, "Vibraphone": 12, "Xylophone": 12, "Glockenspiel": 12, "TubularBells": 12}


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
    return skip, 20 * np.log10(level), round(float(np.median(cents))) if cents else 0


# A plucked string that is played again must not sound like the same recording.
TURNS = {"BassGuitar", "ElectricGuitar", "Banjo"}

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
    regions = [(path, key + 12 * OCTAVE.get(name, 0), *rest) for path, key, *rest in regions]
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
    turns = max(r[4] for r in regions) if short or name in TURNS else 1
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


# These play a note as long as the music wants. The saxophones and the accordion have loops already.
HELD = {"Violin", "Violins", "Viola", "Cello", "Contrabass", "Piccolo", "Flute", "Oboe", "Clarinet", "Bassoon",
        "SopranoRecorder", "AltoRecorder", "Horn", "Trumpet", "Trombone", "Tuba", "Organ", "Soprano", "Alto", "Tenor", "Bass"}


def loop(source, path, skip):
    """The part of a held note that can be repeated without being noticed: its first and last
    sample, the length of the crossfade in seconds, and how alike both ends are, up to 1."""
    sound, rate = load(source, path)
    hop = rate // 100
    level = 20 * np.log10(rms(sound, rate // 5)[::hop] + 1e-9)  # over 0.2 s, 100 times in a second
    first = skip // hop + 60  # after the beginning of the note
    usual = np.median(level[first : max(first + 1, int(len(level) * 0.7))])
    away = np.flatnonzero(np.abs(level[first:] - usual) > 5)
    # The steady part ends where the player begins to stop.
    last = (first + away[0] if len(away) and away[0] > 100 else len(level)) - 25
    if last - first < 100:
        return None
    size = int(0.12 * rate)
    best = None
    ends = np.arange((first + max(80, (last - first) // 2)) * hop, last * hop)
    zone = sound[ends[0] - size : ends[-1]]
    energy = np.sqrt(np.maximum(np.convolve(zone**2, np.ones(size), "valid"), 1e-12)) if len(zone) < 4096 else rms(zone, size) * np.sqrt(size)
    length = 1 << int(np.ceil(np.log2(len(zone) + size)))
    spectrum = np.fft.rfft(zone, length)
    for start in np.linspace(first * hop + size, (first + (last - first) // 3) * hop + size, 24).astype(int):
        piece = sound[start - size : start]
        alike = np.fft.irfft(spectrum * np.conj(np.fft.rfft(piece, length)), length)[: len(energy)] / (energy * np.sqrt((piece**2).sum()) + 1e-12)
        where = np.arange(len(energy)) + ends[0]
        step = np.abs(level[np.minimum(where // hop, len(level) - 1)] - level[min(start // hop, len(level) - 1)])
        # Alike, equally loud, and long, so that the ear does not learn it.
        score = alike - 0.12 * step + 0.03 * np.minimum((where - start) / rate, 5)
        k = int(np.argmax(score))
        if best is None or score[k] > best[0]:
            best = (score[k], start, int(where[k]), float(alike[k]))
    _, start, end, alike = best
    # Many players together are never quite alike, so they need a longer crossfade.
    fade = 0.1 if alike > 0.9 else 0.25 if alike > 0.7 else 0.45
    return start, end, min(fade, (start - skip) / rate * 0.8, (end - start) / rate * 0.45), alike


def looped(name, source, text):
    """Adds loops to the held notes of an SFZ file."""
    text = re.sub(r" loop_\w+=\S+", "", text)
    regions = sorted(set(re.findall(r"sample=(.*?) lokey=.*? offset=(\d+)", text)))
    with ThreadPoolExecutor(8) as pool:
        found = dict(zip(regions, pool.map(lambda r: loop(source, r[0], int(r[1])), regions), strict=True))
    good = [x for x in found.values() if x]
    print(name, "loops", len(good), "of", len(regions), "alike", " ".join(f"{x[3]:.2f}" for x in sorted(good, key=lambda x: x[3])[:: max(1, len(good) // 8)]),
          "seconds", " ".join(f"{(x[1] - x[0]) / 48000:.1f}" for x in sorted(good, key=lambda x: x[1] - x[0])[:: max(1, len(good) // 5)]), file=sys.stderr)

    def add(m):
        x = found[m[1], m[2]]
        return m[0] + (f" loop_mode=loop_continuous loop_start={x[0]} loop_end={x[1] - 1} loop_crossfade={x[2]:.2f}" if x else "")
    return re.sub(r"sample=(.*?) lokey=.*? offset=(\d+)", add, text)


def named(name, source, style):
    """Recordings found by their names, like regions_of."""
    pattern, words, release = NAMED[name][style]
    words, out = [w.split("|") for w in words.split()], []
    for path in sorted(names(source).values()):
        if found := re.fullmatch(pattern, path):
            parts = found.groupdict()
            note, octave = parts["note"][:-1], int(parts["note"][-1])
            key = 12 * (octave + 2) + "C D EF G A B".index(note[0].upper()) + note.count("#") - note[1:].count("b")
            layer = [parts["loud"] in w for w in words].index(True) if words else 0
            of = len(words) or 1
            out.append((path, key, 127 * layer // of + 1, 127 * (layer + 1) // of, int(parts.get("turn") or 1)))
    return out, release


def saxophone(kind):
    """Each saxophone has a soft and a loud recording of every note."""
    out = []
    for word, soft, loud in ("p", 1, 80), ("f", 81, 127):
        text = get("sax", f"MTG Solo Saxophones/Data/{kind}_{word}_rr1.txt").decode("latin1")
        for key, path in re.findall(r"\bkey=(\d+) sample=(\S+)\.\$EXT", text):
            out.append((f"MTG Solo Saxophones/Samples/{path}.flac", int(key), soft, loud, 1))
    return out, 0.4


def steel(sfz):
    out = []
    for group in get("steel", sfz).decode("latin1").split("<group>")[1:]:
        soft, loud = (int((re.search(rf"\b{word}=(\d+)", group) or [0, usual])[1]) for word, usual in (("lovel", 1), ("hivel", 127)))
        for path, key in re.findall(r"sample=(\S*?_(\d{3})_\S+\.flac)", group):
            if int(key) not in {k for _, k, s, _, _ in out if s == soft}:
                out.append((f"flac/{path}", int(key), soft, loud, 1))
    return out, 3


def drums(name, source):
    """A new SFZ file for drums: one key for each drum, equally loud but for the wanted
    difference, and with several recordings in turn, so that a roll does not sound like a machine."""
    about = SOURCES[source][2]
    out = [f"// {name}: {about['name']}, {about['licence']}, {about['page']}", "// SFZ file made for Muse.",
           "<global> loop_mode=one_shot ampeg_attack=0"]
    everything = sorted(set(names(source).values()))
    for key, (pattern, louder, *tune) in DRUMS[name].items():
        layers = {}
        for path in everything:
            if found := re.fullmatch(pattern, path):
                loud = found.groupdict().get("loud") or "1"
                layers.setdefault(LOUDNESS.index(loud) if loud in LOUDNESS else int(loud), []).append(path)
        layers = [layers[k] for k in sorted(layers)]
        if len(layers) > 9:  # many single strokes: 4 layers of 3 recordings that are nearly alike
            layers = [[p for x in part for p in x][-3:] for part in np.array_split(np.array(layers, object), 4)]
        if not layers:
            raise ValueError(f"{name} has no recording for {key}")
        for n, paths in enumerate(layers):
            low, high = 127 * n // len(layers) + 1, 127 * (n + 1) // len(layers)
            for turn, path in enumerate(paths, 1):
                sound, rate = load(source, path)
                level = rms(sound[: 2 * rate], int(0.05 * rate)).max()
                begins = np.argmax(rms(sound, int(0.002 * rate)) > level * 0.2)
                order = f" seq_length={len(paths)} seq_position={turn}" if len(paths) > 1 else ""
                # Closing the hi-hat ends its open sound.
                choke = {42: " group=1", 46: " group=2 off_by=1 off_mode=normal ampeg_release=0.05"}.get(key, "") if name == "DrumKit" else ""
                out.append(f"<region> sample={path} lokey={key} hikey={key} pitch_keycenter={key} lovel={low} hivel={high}{order}{choke} "
                           f"offset={max(0, int(begins - 0.001 * rate))} volume={LEVEL + 4 + louder - 20 * np.log10(level):.1f} tune={tune[0] if tune else 0}")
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
    if name in NAMED:
        return {style: even(name, source, *named(name, source, style), style == "short", RING.get(name, 0.5)) for style in NAMED[name]}
    if name in DRUMS:
        return {"": drums(name, source)}
    if source == "sax":
        return {"": even(name, source, *saxophone(sfz))}
    if source == "steel":
        return {"": even(name, source, *steel(sfz), ring=RING[name])}
    if source == "choir":
        out = {vowel: even(name, source, *choir(sfz, vowel)) for vowel in VOWELS}
        return {"": out.pop("ah")} | out
    return {"": piano(ALL_LAYERS if sfz == "large" else LAYERS) if source == "salamander" else stretched(get(source, sfz).decode("latin1"))}


def instrument(name, source, sfz, gain):
    """What the catalog says about one instrument."""
    own, paths, styles = [], set(), {}
    for style, text in texts(name, source, sfz).items():
        paths |= {path.strip() for path in re.findall(r"sample=(.*?)(?=\s+\w+=|\s*$)", text, re.M)}
        if name in HELD and style not in ("short", "pluck"):
            text = looped(name, source, text)
        text = "<control> default_path=../\n" + text  # the file is in the folder "muse"
        styles[style] = f"muse/{name}{'-large' * (sfz == 'large')}{'-' if style else ''}{style}.sfz"
        own.append(entry(styles[style], text.encode()) | {"text": text})
    if source == "choir":
        paths.add("ATTRIBUTION.txt")
        with zipfile.ZipFile(os.path.join(folder, "choir", f"epic-choir-v1.0-{sfz}.zip")) as z:
            rest = [packed(z, path) for path in sorted(paths)]
    else:
        known = names(source)
        paths = {known[path.lower()] for path in paths}
        paths.add(next(known[x] for x in ("license", "license.txt", "license.md") if x in known))
        with ThreadPoolExecutor(12) as pool:
            rest = list(pool.map(lambda p: entry(p, get(source, p)), sorted(paths)))
    item = {"source": source, "sfz": styles.pop(""), "gain": gain}
    large = {"large": instrument(name, source, "large", gain)} if name in LARGE and sfz != "large" else {}
    return item | ({"styles": styles} if styles else {}) | {"files": own + rest} | large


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


target = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "sounds", "catalog.json")
with open(target, encoding="utf8") as f:
    before = json.load(f)["instruments"]
wanted = sys.argv[2:] or list(INSTRUMENTS)
if wanted[0] == "loops":
    for name in [n for n in INSTRUMENTS if n in HELD and n in (wanted[1:] or HELD)]:
        item = before[name]
        for f in item["files"]:
            if "text" in f and not f["path"].endswith(("-short.sfz", "-pluck.sfz")):
                f |= entry(f["path"], (text := looped(name, item["source"], f["text"])).encode()) | {"text": text}
    wanted = [""]
with ThreadPoolExecutor(4) as several:
    made = list(several.map(lambda x: instrument(x[0], *x[1]) if x[0] in wanted else before[x[0]], INSTRUMENTS.items()))
catalog = {
    "sources": {key: about | {"files": home(key)} for key, (_, _, about) in SOURCES.items()},
    "instruments": dict(zip(INSTRUMENTS, made, strict=True)),
}
with open(target, "w", encoding="utf8", newline="\n") as f:
    # One line for each file keeps changes easy to read.
    text = json.dumps(catalog, indent=1, ensure_ascii=False)
    text = re.sub(r'\{\s+("path".*?)\s+\}', lambda m: "{" + re.sub(r"\s*\n\s*", " ", m[1]) + "}", text, flags=re.S)
    f.write(text + "\n")
for name, item in catalog["instruments"].items():
    print(f"{name:12} {len(item['files']):4} files {sum(x['size'] for x in item['files']) / 1e6:6.1f} MB")
