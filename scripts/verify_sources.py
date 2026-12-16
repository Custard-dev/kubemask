"""Verify the complete declared Go module set before running project code.

Requires Go, Python 3 and an authenticated GitHub CLI. Standard library only.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / "scripts" / "sources.json"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def command(*args, **kwargs):
    return subprocess.check_output(args, text=True, **kwargs).strip()


def github(path):
    return json.loads(command("gh", "api", "--hostname", "github.com", path))


def policy():
    pins = json.loads(LOCK.read_text())
    manifest = json.loads(command("go", "mod", "edit", "-json", cwd=ROOT))
    require(not manifest.get("Replace") and not manifest.get("Exclude"),
            "module replacements and exclusions are not allowed")
    require(not (ROOT / "vendor").exists(), "unexpected vendored code")
    declared = {m["Path"]: m["Version"] for m in manifest["Require"]}
    require(declared == {p: m["version"] for p, m in pins.items()},
            "all dependencies must match scripts/sources.json")
    sums = {}
    for line in (ROOT / "go.sum").read_text().splitlines():
        path, version, digest = line.split()
        require((path, version) not in sums, f"duplicate checksum for {path}")
        sums[path, version] = digest
    for path, pin in pins.items():
        require(re.fullmatch(r"github\.com/[a-z0-9-]+/[a-z0-9-]+", path)
                and re.fullmatch(r"v\d+\.\d+\.\d+", pin["version"])
                and re.fullmatch("[a-f0-9]{40}", pin["commit"]),
                f"unsupported source pin for {path}")
        pin["sum"] = sums[path, pin["version"]]
        pin["modsum"] = sums[path, pin["version"] + "/go.mod"]
    return pins


def signed_tree(path, pin, api=github):
    base = "repos/" + path.removeprefix("github.com/") + "/git/"
    sha = pin["commit"]
    ref = api(base + "ref/tags/" + pin["version"])["object"]
    if ref["type"] == "tag":
        ref = api(base + "tags/" + ref["sha"])["object"]
    require(ref["type"] == "commit" and ref["sha"] == sha, f"{path}: tag moved")
    commit = api(base + "commits/" + sha)
    verify = commit["verification"]
    require(commit["sha"] == sha and verify["verified"] is True and verify["reason"] == "valid",
            f"{path}: no verified upstream commit signature")
    tree = api(base + "trees/" + commit["tree"]["sha"] + "?recursive=1")
    require(not tree["truncated"] and tree["sha"] == commit["tree"]["sha"],
            f"{path}: incomplete Git tree")
    return {f["path"]: f["sha"] for f in tree["tree"]
            if f["type"] == "blob" and f["mode"] in ("100644", "100755")}


def check_files(path, pin, result, tree):
    require(result["Path"] == path and result["Version"] == pin["version"]
            and result["Sum"] == pin["sum"] and result["GoModSum"] == pin["modsum"],
            f"{path}: Go checksum mismatch")
    prefix = f"{path}@{pin['version']}/"
    seen = set()
    with zipfile.ZipFile(result["Zip"]) as archive:
        for entry in archive.infolist():
            if entry.is_dir():
                continue
            name = entry.filename.removeprefix(prefix)
            require(name != entry.filename and name not in seen and name in tree,
                    f"{path}: unexpected module file {name}")
            seen.add(name)
            data = archive.read(entry)
            # Git identifies the exact bytes with a length-prefixed blob digest.
            blob = hashlib.sha1(f"blob {len(data)}\0".encode() + data).hexdigest()
            require(blob == tree[name], f"{path}: Git source mismatch for {name}")
            if name == "go.mod":
                require(data == Path(result["GoMod"]).read_bytes(), f"{path}: go.mod mismatch")
    require("go.mod" in seen and any(n.endswith(".go") for n in seen),
            f"{path}: missing module sources")
    return len(seen)


def main():
    pins = policy()
    # With no project go.sum and an empty cache, Go must authenticate the
    # downloads against its signed public checksum log on every verification.
    go = Path(command("go", "env", "GOROOT", cwd=ROOT)) / "bin/go"
    with tempfile.TemporaryDirectory() as work:
        env = dict(os.environ, GOENV="off", GOWORK="off", GOTOOLCHAIN="local",
                   GOMODCACHE=work + "/modules", GOFLAGS="-modcacherw",
                   GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org",
                   GOPRIVATE="", GONOPROXY="", GONOSUMDB="", GOINSECURE="")
        for path, pin in pins.items():
            tree = signed_tree(path, pin)
            result = json.loads(command(go, "mod", "download", "-json",
                                        path + "@" + pin["version"], cwd=work, env=env))
            count = check_files(path, pin, result, tree)
            print(f"{path} {pin['version']} {pin['commit']} verified ({count} files)", flush=True)


if __name__ == "__main__":
    main()
