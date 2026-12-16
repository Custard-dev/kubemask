import hashlib
from pathlib import Path
import tempfile
import unittest
import zipfile

from verify_sources import check_files, signed_tree
from verify_dist import APP, check_binary


class VerificationTests(unittest.TestCase):
    def setUp(self):
        self.module = "github.com/example/unit"
        self.pin = dict(version="v1.0.0", commit="a" * 40, sum="sum", modsum="mod")
        self.ref = {"type": "commit", "sha": self.pin["commit"]}
        self.signature = {"verified": True, "reason": "valid"}

    def api(self, path):
        if "/ref/" in path:
            return {"object": self.ref}
        if "/commits/" in path:
            return {"sha": self.pin["commit"], "verification": self.signature, "tree": {"sha": "tree"}}
        return {"sha": "tree", "truncated": False, "tree": []}

    def test_require_verified_commit(self):
        signed_tree(self.module, self.pin, self.api)
        self.signature.update(verified=False, reason="unsigned")
        with self.assertRaisesRegex(ValueError, "signature"):
            signed_tree(self.module, self.pin, self.api)

    def test_tag_cannot_move(self):
        self.ref["sha"] = "b" * 40
        with self.assertRaisesRegex(ValueError, "tag moved"):
            signed_tree(self.module, self.pin, self.api)

    def test_modified_source_rejected_even_with_matching_metadata(self):
        with tempfile.TemporaryDirectory() as work:
            z = Path(work) / "src.zip"
            mod = Path(work) / "go.mod"
            mod.write_bytes(b"test")
            with zipfile.ZipFile(z, "w") as archive:
                archive.writestr(self.module + "@v1.0.0/go.mod", b"test")
                archive.writestr(self.module + "@v1.0.0/unit.go", b"test")
            result = dict(Path=self.module, Version="v1.0.0", Sum="sum",
                          GoModSum="mod", Zip=z, GoMod=mod)
            blob = hashlib.sha1(b"blob 4\0test").hexdigest()
            tree = {"go.mod": blob, "unit.go": blob}
            self.assertEqual(check_files(self.module, self.pin, result, tree), 2)
            tree["unit.go"] = "0" * 40
            with self.assertRaisesRegex(ValueError, "source mismatch"):
                check_files(self.module, self.pin, result, tree)

    def test_reject_modified_binary_metadata(self):
        fields = {"GOOS": "darwin", "GOARCH": "arm64", "CGO_ENABLED": "0",
                  "vcs": "git", "vcs.revision": "rev", "vcs.modified": "false"}
        dep = dict(Path=self.module, Version="v1.0.0", Sum="sum")
        info = dict(Path=APP+"/cmd/kubemask", Main={"Path": APP}, GoVersion="go1.27.5",
                    Settings=[dict(Key=k, Value=v) for k, v in fields.items()], Deps=[dep])
        args = (info, {self.module: self.pin}, ("darwin", "arm64"), "rev", "go1.27.5")
        check_binary(*args)
        for override in ({"Sum": "bad"}, {"Replace": {}}, {"Path": "unverified"},
                         {"Version": "v1.0.1"}):
            info["Deps"] = [{**dep, **override}]
            with self.assertRaises(ValueError):
                check_binary(*args)
        info["Deps"] = [dep]
        info["Settings"][-1]["Value"] = "true"
        with self.assertRaisesRegex(ValueError, "vcs.modified"):
            check_binary(*args)
