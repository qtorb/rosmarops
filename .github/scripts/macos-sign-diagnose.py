#!/usr/bin/env python3
"""Diagnoses how two Mach-O binaries differ, for the Mac signing comparison.

Usage: macos-sign-diagnose.py <label> <file A> <file B>

Prints the SHA-256 of both and whether they are identical byte for byte. If
they are not: the first offset that differs and the ranges that differ, each
placed in the Mach-O header and load commands, a section, a segment or the
code signature of each file; the size of __LINKEDIT and LC_CODE_SIGNATURE in
each; whether every difference falls inside __LINKEDIT or the signature; and,
for __TEXT, __DATA and __DATA_CONST, whether their bytes are identical
(__TEXT also without the header and load commands, which it holds).

Only reads the two files. Standard library only.
"""
import hashlib
import struct
import sys

LC_SEGMENT_64 = 0x19
LC_CODE_SIGNATURE = 0x1D
LC_NAMES = {
    0x2: "LC_SYMTAB", 0xB: "LC_DYSYMTAB", 0x19: "LC_SEGMENT_64", 0x1D: "LC_CODE_SIGNATURE",
    0x26: "LC_FUNCTION_STARTS", 0x29: "LC_DATA_IN_CODE", 0x1B: "LC_UUID", 0x32: "LC_BUILD_VERSION",
    0x24: "LC_VERSION_MIN_MACOSX", 0x80000028: "LC_MAIN", 0xC: "LC_LOAD_DYLIB", 0xE: "LC_LOAD_DYLINKER",
    0x80000022: "LC_DYLD_INFO_ONLY", 0x80000033: "LC_DYLD_EXPORTS_TRIE", 0x80000034: "LC_DYLD_CHAINED_FIXUPS",
}


class MachO:
    def __init__(self, data):
        self.data = data
        magic, _, _, _, ncmds, sizeofcmds, _, _ = struct.unpack_from("<IiiIIIII", data, 0)
        if magic != 0xFEEDFACF:
            raise SystemExit("not a 64-bit Mach-O file")
        self.ncmds, self.sizeofcmds = ncmds, sizeofcmds
        self.header_end = 32 + sizeofcmds
        self.cmds = []  # (offset, cmd, cmdsize)
        self.segments = {}  # name -> dict
        self.sections = []  # (segname, sectname, offset, size)
        self.signature = None  # (dataoff, datasize)
        off = 32
        for _ in range(ncmds):
            cmd, size = struct.unpack_from("<II", data, off)
            self.cmds.append((off, cmd, size))
            if cmd == LC_SEGMENT_64:
                name = data[off + 8:off + 24].rstrip(b"\0").decode()
                vmaddr, vmsize, fileoff, filesize = struct.unpack_from("<QQQQ", data, off + 24)
                nsects, = struct.unpack_from("<I", data, off + 64)
                self.segments[name] = {"vmsize": vmsize, "fileoff": fileoff, "filesize": filesize, "cmd": off}
                s = off + 72
                for _ in range(nsects):
                    sect = data[s:s + 16].rstrip(b"\0").decode()
                    _, ssize, soff = struct.unpack_from("<QQI", data, s + 32)
                    flags, = struct.unpack_from("<I", data, s + 64)
                    if soff and (flags & 0xFF) not in (0x1, 0xC, 0x12):  # not zerofill
                        self.sections.append((name, sect, soff, ssize))
                    s += 80
            elif cmd == LC_CODE_SIGNATURE:
                self.signature = struct.unpack_from("<II", data, off + 8)
            off += size

    def where(self, o):
        if o >= len(self.data):
            return "beyond the end of this file"
        if o < self.header_end:
            for coff, cmd, size in self.cmds:
                if coff <= o < coff + size:
                    name = LC_NAMES.get(cmd, hex(cmd))
                    if cmd == LC_SEGMENT_64:
                        name += " " + self.data[coff + 8:coff + 24].rstrip(b"\0").decode()
                    return f"header and load commands: {name} (load command at {coff}, byte {o - coff} of it)"
            return "header and load commands: Mach-O header or padding after the load commands"
        if self.signature and self.signature[0] <= o < self.signature[0] + self.signature[1]:
            return f"code signature (LC_CODE_SIGNATURE data, byte {o - self.signature[0]} of it)"
        for seg, sect, soff, ssize in self.sections:
            if soff <= o < soff + ssize:
                return f"section {seg},{sect}"
        for name, s in self.segments.items():
            if s["fileoff"] <= o < s["fileoff"] + s["filesize"]:
                return f"segment {name}, outside its sections"
        return "outside every segment"

    def in_linkedit_or_signature(self, o):
        le = self.segments.get("__LINKEDIT")
        if le and le["fileoff"] <= o < le["fileoff"] + le["filesize"]:
            return True
        if self.signature and self.signature[0] <= o < self.signature[0] + self.signature[1]:
            return True
        return False

    def segment_bytes(self, name, skip_header=False):
        s = self.segments.get(name)
        if not s:
            return None
        start = s["fileoff"]
        if skip_header:
            start = max(start, self.header_end)
        return self.data[start:s["fileoff"] + s["filesize"]]


def ranges(a, b):
    """Contiguous ranges [start, end) where a and b differ, the tail included."""
    out, start = [], None
    n = min(len(a), len(b))
    for i in range(n):
        if a[i] != b[i]:
            if start is None:
                start = i
        elif start is not None:
            out.append((start, i))
            start = None
    if start is not None:
        out.append((start, n))
    if len(a) != len(b):
        out.append((n, max(len(a), len(b))))
    return out


def describe(label, m):
    le = m.segments.get("__LINKEDIT", {})
    sig = m.signature
    print(f"  {label}: file {len(m.data)} bytes; ncmds {m.ncmds}, sizeofcmds {m.sizeofcmds}; "
          f"__LINKEDIT fileoff {le.get('fileoff')} filesize {le.get('filesize')} vmsize {le.get('vmsize')}; "
          + (f"LC_CODE_SIGNATURE dataoff {sig[0]} datasize {sig[1]}" if sig else "no LC_CODE_SIGNATURE"))


def main():
    label, pa, pb = sys.argv[1:4]
    a, b = open(pa, "rb").read(), open(pb, "rb").read()
    ha, hb = hashlib.sha256(a).hexdigest(), hashlib.sha256(b).hexdigest()
    print(f"### {label}")
    print(f"  A {pa}: {ha}")
    print(f"  B {pb}: {hb}")
    if a == b:
        print("  identical byte for byte")
    else:
        print("  NOT identical")
    ma, mb = MachO(a), MachO(b)
    describe("A", ma)
    describe("B", mb)
    if a != b:
        rs = ranges(a, b)
        total = sum(e - s for s, e in rs)
        print(f"  first differing offset: {rs[0][0]} (A: {ma.where(rs[0][0])}; B: {mb.where(rs[0][0])})")
        print(f"  {len(rs)} differing ranges, {total} bytes in all:")
        for s, e in rs[:60]:
            print(f"    [{s}, {e}) {e - s} bytes; A: {ma.where(s)}; B: {mb.where(s)}")
        if len(rs) > 60:
            print(f"    ... {len(rs) - 60} more ranges")
        def inside_both(o):
            return ((o >= len(a) or ma.in_linkedit_or_signature(o))
                    and (o >= len(b) or mb.in_linkedit_or_signature(o)))
        inside = all(inside_both(s) and inside_both(e - 1) for s, e in rs)
        header = [r for r in rs if r[0] < max(ma.header_end, mb.header_end)]
        print(f"  every difference inside __LINKEDIT or the signature: {'yes' if inside and not header else 'no'}"
              + (f" ({len(header)} ranges in the header and load commands)" if header else ""))
    for seg in ("__TEXT", "__DATA", "__DATA_CONST"):
        sa, sb = ma.segment_bytes(seg), mb.segment_bytes(seg)
        if sa is None and sb is None:
            print(f"  {seg}: not in either file")
            continue
        same = sa == sb
        line = f"  {seg}: {'identical' if same else 'DIFFERENT'} ({len(sa or b'')} and {len(sb or b'')} bytes)"
        if seg == "__TEXT":
            same2 = ma.segment_bytes(seg, True) == mb.segment_bytes(seg, True)
            line += f"; without the header and load commands: {'identical' if same2 else 'DIFFERENT'}"
        print(line)
    print()


if __name__ == "__main__":
    main()
