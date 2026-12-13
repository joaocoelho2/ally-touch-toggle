#!/usr/bin/env python3
"""Generate the original Ally Touch Toggle icon and x64 Win32 resources.

Optional build-maintainer tool; Python is not needed to build or run the app.
Run from the root with: python3 tools/generate_resources.py
"""
from itertools import product
from pathlib import Path
from struct import pack
from zlib import compress, crc32

ROOT = Path(__file__).resolve().parents[1]
SIZES = (16, 20, 24, 32, 48, 64, 128, 256)


def rounded(x, y, x1, y1, x2, y2, r):
    dx = max(x1 + r - x, 0, x - x2 + r)
    dy = max(y1 + r - y, 0, y - y2 + r)
    return dx * dx + dy * dy <= r * r


def pixel(x, y):
    if not rounded(x, y, 0.035, 0.035, 0.965, 0.965, 0.225):
        return 0, 0, 0, 0
    # App badge: arctic-blue screen bezel and mint touch point. The simple
    # two-colour silhouette remains distinct from system icons at 16 px.
    if rounded(x, y, 0.17, 0.27, 0.83, 0.69, 0.105) and not rounded(
        x, y, 0.235, 0.335, 0.765, 0.625, 0.043
    ):
        return 187, 214, 249, 255
    if (x - 0.5) ** 2 + (y - 0.48) ** 2 <= 0.102**2:
        return 109, 255, 184, 255
    if rounded(x, y, 0.369, 0.745, 0.631, 0.802, 0.0285):
        return 109, 255, 184, 255
    return 17, 27 + int(12 * (1 - y)), 49 + int(15 * (1 - y)), 255


def chunk(kind, data):
    return pack(">I", len(data)) + kind + data + pack(">I", crc32(kind + data))


def png(n):
    rows = bytearray()
    for y in range(n):
        rows.append(0)
        for x in range(n):
            px = [
                pixel((x + (sx + 0.5) / 4) / n, (y + (sy + 0.5) / 4) / n)
                for sx, sy in product(range(4), repeat=2)
            ]
            a = sum(p[3] for p in px)
            rows.extend(
                [sum(p[j] * p[3] for p in px) // a if a else 0 for j in range(3)]
                + [a // 16]
            )
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", pack(">IIBBBBB", n, n, 8, 6, 0, 0, 0))
        + chunk(b"IDAT", compress(rows, 9))
        + chunk(b"IEND", b"")
    )


def icons():
    images = [png(n) for n in SIZES]
    header = pack("<HHH", 0, 1, len(images))
    ico, group = bytearray(header), bytearray(header)
    offset = len(ico) + 16 * len(images)
    for i, (n, data) in enumerate(zip(SIZES, images), start=1):
        common = pack("<BBBBHHI", n % 256, n % 256, 0, 0, 1, 32, len(data))
        ico.extend(common + pack("<I", offset))
        group.extend(common + pack("<H", i))
        offset += len(data)
    for image in images:
        ico.extend(image)
    return ico, group, images


def coff(resources):
    """Emit a single COFF .rsrc with AMD64 image-relative relocations."""
    section = bytearray()
    relocations = []

    def alloc(size):
        offset = len(section)
        section.extend(b"\0" * ((size + 3) & ~3))
        return offset

    def write(offset, data):
        section[offset : offset + len(data)] = data

    def directory(entries):
        offset = alloc(16 + 8 * len(entries))
        write(offset, pack("<IIHHHH", 0, 0, 0, 0, 0, len(entries)))
        for i, (key, value) in enumerate(sorted(entries.items())):
            if isinstance(value, dict):
                child = directory(value) | 0x80000000
            else:
                child = alloc(16)
                pos = alloc(len(value))
                write(pos, value)
                write(child, pack("<IIII", pos, len(value), 0, 0))
                # VirtualAddress, SymbolTableIndex, IMAGE_REL_AMD64_ADDR32NB
                relocations.append(pack("<IIH", child, 0, 3))
            write(offset + 16 + 8 * i, pack("<II", key, child))
        return offset

    directory(resources)
    raw = 20 + 40
    relocs = b"".join(relocations)
    sym = raw + len(section) + len(relocs)
    name = b".rsrc\0\0\0"
    header = pack("<HHIIIHH", 0x8664, 1, 0, sym, 1, 0, 0)
    sh = pack(
        "<8sIIIIIIHHI", name, 0, 0, len(section), raw, raw + len(section), 0,
        len(relocations), 0, 0x40300040,
    )
    symbol = pack("<8sIhHBB", name, 0, 1, 0, 3, 0)
    return header + sh + section + relocs + symbol + pack("<I", 4)


def main():
    ico, group, images = icons()
    (ROOT / "assets" / "app.ico").write_bytes(ico)
    manifest = (ROOT / "assets" / "app.manifest").read_bytes()
    (ROOT / "app_windows_amd64.syso").write_bytes(coff({
        3: {i: {1033: data} for i, data in enumerate(images, start=1)},
        14: {101: {1033: group}},
        24: {1: {1033: manifest}},
    }))


if __name__ == "__main__":
    main()
