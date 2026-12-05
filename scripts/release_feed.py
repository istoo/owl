#!/usr/bin/env python3
"""Write latest.json and notes.json for a Owl release.

The app reads them as release assets of the newest release:

    https://github.com/istoo/owl/releases/latest/download/latest.json
    https://github.com/istoo/owl/releases/latest/download/notes.json

latest.json describes the release: its version, notes, page, and every
asset with its size and SHA-256. notes.json keeps every release's notes
this file has seen, newest first, so What's new still lists the ones
before an update.
"""

import argparse
import base64
import hashlib
import json
import os
import subprocess
import tempfile


def digest(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def sign_sums(version, sums_text, priv_b64):
    """Sign 'owl release <version>\\n<SHA256SUMS>' with an Ed25519 key (raw 32-byte seed or 64-byte Go key, base64).

    Uses Go's standard library crypto/ed25519 (portable across macOS LibreSSL and Linux OpenSSL without extra Python packages).
    """
    raw = base64.b64decode(priv_b64.strip())
    if len(raw) not in (32, 64):
        raise ValueError(f"UPDATE_SIGNING_KEY must decode to 32 or 64 bytes, got {len(raw)}")
    msg = f"owl release {version}\n{sums_text}".encode("utf-8")
    go_prog = (
        'package main\n'
        'import ("crypto/ed25519"; "encoding/base64"; "fmt"; "io"; "os"; "strings")\n'
        'func main() {\n'
        '  raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("_OWL_SIGN_KEY")))\n'
        '  if err != nil { panic(err) }\n'
        '  var priv ed25519.PrivateKey\n'
        '  if len(raw) == 32 { priv = ed25519.NewKeyFromSeed(raw) } else { priv = ed25519.PrivateKey(raw) }\n'
        '  msg, err := io.ReadAll(os.Stdin)\n'
        '  if err != nil { panic(err) }\n'
        '  fmt.Print(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, msg)))\n'
        '}\n'
    )
    with tempfile.TemporaryDirectory() as td:
        src = os.path.join(td, "sign.go")
        with open(src, "w", encoding="utf-8") as f:
            f.write(go_prog)
        env = dict(os.environ, _OWL_SIGN_KEY=priv_b64.strip())
        res = subprocess.run(["go", "run", src], input=msg, stdout=subprocess.PIPE, check=True, env=env)
        return res.stdout.decode("ascii").strip()


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--repo", required=True, help="owner/name")
    p.add_argument("--version", required=True, help="0.1.2892, no v")
    p.add_argument("--notes", required=True, help="markdown file")
    p.add_argument("--out", default="dist")
    p.add_argument("--previous", help="notes.json of the last release")
    p.add_argument("--signing-key-env", default="UPDATE_SIGNING_KEY", help="env var holding base64 Ed25519 private key")
    p.add_argument("assets", nargs="*")
    a = p.parse_args()

    version = a.version.lstrip("v")
    tag = "v" + version
    page = f"https://github.com/{a.repo}/releases/tag/{tag}"
    notes = open(a.notes, encoding="utf-8").read()

    assets = {}
    sums_lines = []
    for path in sorted(a.assets, key=lambda x: os.path.basename(x)):
        name = os.path.basename(path)
        sha = digest(path)
        assets[name] = {
            "url": f"https://github.com/{a.repo}/releases/download/{tag}/{name}",
            "size": os.path.getsize(path),
            "sha256": sha,
        }
        sums_lines.append(f"{sha}  {name}\n")

    sums_text = "".join(sums_lines)
    feed = {
        "version": version,
        "notes": notes,
        "url": page,
        "assets": assets,
    }
    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "SHA256SUMS"), "w", encoding="utf-8") as f:
        f.write(sums_text)

    priv_b64 = os.environ.get(a.signing_key_env, "").strip()
    if priv_b64:
        sig_b64 = sign_sums(version, sums_text, priv_b64)
        feed["signed"] = {"sums": sums_text, "sig": sig_b64}
        with open(os.path.join(a.out, "SHA256SUMS.sig"), "w", encoding="utf-8") as f:
            f.write(sig_b64 + "\n")

    # one line: install.sh reads an asset's url and hash out of it with
    # sed, which can't follow a pretty-printed object across lines
    with open(os.path.join(a.out, "latest.json"), "w", encoding="utf-8") as f:
        json.dump(feed, f, ensure_ascii=False, separators=(",", ":"))

    releases = []
    if a.previous and os.path.exists(a.previous):
        try:
            old = json.load(open(a.previous, encoding="utf-8"))
            releases = [
                r for r in old.get("releases", [])
                if r.get("version") != feed["version"]
            ]
        except (ValueError, OSError):
            releases = []
    releases.insert(0, {"version": feed["version"], "notes": notes, "url": page})
    with open(os.path.join(a.out, "notes.json"), "w", encoding="utf-8") as f:
        json.dump({"releases": releases}, f, ensure_ascii=False, indent=2)

    print(f"latest.json: {feed['version']}, {len(assets)} assets, signed={'signed' in feed}")
    print(f"notes.json: {len(releases)} releases")


if __name__ == "__main__":
    main()