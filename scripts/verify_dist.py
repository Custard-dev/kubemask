"""Audit the packaged executables and emit their common CycloneDX inventory."""
from itertools import product
import json
from pathlib import Path
import sys
import tarfile

from verify_sources import command, policy, require


APP = "github.com/wonderg/kubemask"
WINDOWS_ONLY = "github.com/inconshreveable/mousetrap"


def check_binary(info, pins, target, revision, toolchain):
    require(info["Path"] == APP + "/cmd/kubemask" and info["Main"]["Path"] == APP,
            "unexpected entry point")
    require(info["GoVersion"] == toolchain, "unexpected toolchain")
    settings = {s["Key"]: s["Value"] for s in info["Settings"]}
    for key, expected in {
        "GOOS": target[0], "GOARCH": target[1], "CGO_ENABLED": "0",
        "vcs": "git", "vcs.revision": revision, "vcs.modified": "false",
    }.items():
        require(settings.get(key) == expected, f"incorrect build setting {key}")
    linked = {}
    for dep in info["Deps"]:
        name = dep["Path"]
        require(name not in linked and "Replace" not in dep and name in pins,
                f"unexpected or replaced module {name}")
        pin = pins[name]
        require((dep["Version"], dep["Sum"]) == (pin["version"], pin["sum"]),
                f"incorrect version or checksum for {name}")
        linked[name] = pin
    require(set(linked) == set(pins) - {WINDOWS_ONLY}, "unexpected linked module set")
    return linked


def sbom(version, revision, toolchain, linked):
    components = []
    for path, pin in sorted(linked.items()):
        components.append({
            "type": "library", "name": path, "version": pin["version"],
            "purl": f"pkg:golang/{path}@{pin['version']}",
            "externalReferences": [{"type": "vcs", "url": f"https://{path}/commit/{pin['commit']}"}],
            "properties": [{"name": "go:module:sum", "value": pin["sum"]}],
        })
    return {
        "bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
        "metadata": {"component": {
            "type": "application", "name": APP, "version": version,
            "externalReferences": [{"type": "vcs", "url": f"https://{APP}/commit/{revision}"}],
            "properties": [{"name": "go:toolchain", "value": toolchain}],
        }},
        "components": components,
    }


def main(dest, version):
    pins = policy()
    revision = command("git", "rev-parse", "HEAD")
    toolchain = "go" + json.loads(command("go", "mod", "edit", "-json"))["Go"]
    for target in product(("darwin", "linux"), ("arm64", "amd64")):
        name = f"kubemask_{version}_{target[0]}_{target[1]}"
        binary = dest / "bin" / name
        info = json.loads(command("go", "version", "-m", "-json", binary))
        linked = check_binary(info, pins, target, revision, toolchain)
        with tarfile.open(dest / (name + ".tar.gz"), "r:gz") as archive:
            require(archive.getnames().count("kubemask") == 1
                    and archive.getmember("kubemask").isfile()
                    and archive.extractfile("kubemask").read() == binary.read_bytes(),
                    "packaged executable differs from verified binary")
        print(f"{name}: verified {len(linked)} linked modules and source revision")
    # All four binaries must have exactly the same pinned Go dependencies.
    (dest / "sbom.cdx.json").write_text(
        json.dumps(sbom(version, revision, toolchain, linked), indent=2) + "\n")


if __name__ == "__main__":
    main(Path(sys.argv[1]), sys.argv[2])
