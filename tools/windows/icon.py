"""Puts the icon and the name of Musica into a file that Go adds to musica.exe.

Go has no compiler for Windows resources, so the result is kept in the project. Run this again
after a change of musica.rc or musica.ico. It needs llvm-rc, which comes with LLVM:

    python tools/windows/icon.py
"""

import struct
import subprocess
import tempfile
from pathlib import Path

HERE = Path(__file__).parent
OUT = HERE / "../../cmd/musica/icon_windows_amd64.syso"
LANGUAGE = 0x409


def read(data):
    """Gives type, number and contents of everything in a .res file."""
    at = 0
    while at < len(data):
        size, head = struct.unpack_from("<II", data, at)
        mark, kind, mark2, number = struct.unpack_from("<4H", data, at + 8)
        assert mark == mark2 == 0xFFFF, "only numbers are used as names"
        if size:
            yield kind, number, data[at + head : at + head + size]
        at = (at + head + size + 3) & ~3


def section(found):
    """Gives the resource section and the places in it that the linker must correct."""
    kinds = {}
    for kind, number, data in found:
        kinds.setdefault(kind, {})[number] = data
    count = sum(len(k) for k in kinds.values())
    # Three levels of folders (type, number, language), then one entry for each resource.
    second = 16 + 8 * len(kinds)
    third = second + sum(16 + 8 * len(k) for k in kinds.values())
    entries = third + count * 24
    start = entries + count * 16

    def folder(n):
        return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, n)

    one, two, three, four, body, fix = folder(len(kinds)), b"", b"", b"", b"", []
    for kind in sorted(kinds):
        one += struct.pack("<II", kind, 0x80000000 | second + len(two))
        two += folder(len(kinds[kind]))
        for number in sorted(kinds[kind]):
            data = kinds[kind][number]
            two += struct.pack("<II", number, 0x80000000 | third + len(three))
            three += folder(1) + struct.pack("<II", LANGUAGE, entries + len(four))
            fix.append(entries + len(four))
            four += struct.pack("<IIII", start + len(body), len(data), 0, 0)
            body += data + b"\0" * (-len(data) % 8)
    return one + two + three + four + body, fix


def coff(raw, fix):
    begin = 20 + 40
    relocations = begin + len(raw)
    symbols = relocations + 10 * len(fix)
    out = struct.pack("<HHIIIHH", 0x8664, 1, 0, symbols, 1, 0, 0)
    out += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(raw), begin, relocations, 0, len(fix), 0, 0x40000040)
    out += raw
    for place in fix:
        out += struct.pack("<IIH", place, 0, 3)  # an address relative to the start of the program
    out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    return out + struct.pack("<I", 4)  # no long names


with tempfile.TemporaryDirectory() as folder:
    res = Path(folder) / "musica.res"
    subprocess.run(["llvm-rc", "/FO", str(res), "musica.rc"], cwd=HERE, check=True)
    OUT.write_bytes(coff(*section(read(res.read_bytes()))))
print("Wrote", OUT.resolve())
