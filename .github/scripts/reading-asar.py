#!/usr/bin/env python3
# One-off reading helper (not part of the product).
import json,struct,sys,zipfile,io
# Lists names (and sizes) inside an app.asar header that match a word, never
# the integrity hashes and never any file's content.
def walk(node, path, out):
    for name, n in node.get("files", {}).items():
        p = path + "/" + name
        if "files" in n: walk(n, p, out)
        else: out.append((p, n.get("size"), "unpacked" if n.get("unpacked") else "packed"))
def header(data):
    (_, size) = struct.unpack("<II", data[:8]); (_, slen) = struct.unpack("<II", data[8:16])
    return json.loads(data[16:16+slen])
data = open(sys.argv[1], "rb").read(64*1024*1024) if not sys.argv[1].endswith(".nupkg") else None
if data is None:
    z = zipfile.ZipFile(sys.argv[1]); names=[n for n in z.namelist() if n.endswith("resources/app.asar")]
    print("app.asar in package:", names); data = z.open(names[0]).read(64*1024*1024) if names else b""
if data:
    out=[]; walk(header(data), "", out)
    print("files in app.asar:", len(out))
    for p,s,k in out:
        if "umber" in p.lower() or "finch" in p.lower(): print("  match:", p, s, k)

