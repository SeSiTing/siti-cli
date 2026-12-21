from hashlib import sha256
from contextlib import redirect_stdout
import io
import os
from unittest.mock import patch
from pathlib import Path
import tarfile
import tempfile
import unittest

import release


class ReleaseTest(unittest.TestCase):
    def test_bumps(self):
        for tag, msg in [("2.0.45", ""), ("2.1.0", "[minor-bump]"), ("3.0.0", "[major-bump]")]:
            release.validate_bump("2.0.44", tag, msg)
        for tag in ["1.9.0", "2.0.43", "2.0.44", "2.0.46", "2.1.1", "2.0.045", "3.2.0"]:
            with self.assertRaises(ValueError):
                release.validate_bump("2.0.44", tag, "[major-bump][minor-bump]")
        with self.assertRaises(ValueError):
            release.validate_bump("2.0.44", "3.0.0", "")

    def test_release_identity(self):
        def verify(manual="", tags="v2.0.44", tag_commit="head", changes="## 2026-12-21 — v2.0.45"):
            def git(*args):
                if args[0] == "tag":
                    return tags
                if args[0] == "rev-parse":
                    return "head" if args[1] == "HEAD" else tag_commit
                if args[0] == "log":
                    return "feat: deliver"
                raise AssertionError(args)

            def read(path):
                return 'var version = "2.0.45"' if path.name == "version.go" else changes

            result = io.StringIO()
            with patch.object(release, "git", git), patch.object(Path, "read_text", read), \
                    patch.dict(os.environ, {"RELEASE_TAG": manual}), redirect_stdout(result):
                release.verify()
            return dict(line.split("=", 1) for line in result.getvalue().splitlines())

        self.assertEqual(verify(), {"version": "2.0.45", "skip": "false", "tap": "true"})
        self.assertEqual(verify(tags="v2.0.45")["skip"], "true")
        self.assertEqual(verify("v2.0.45", "v2.0.45\nv2.0.46")["tap"], "false")
        self.assertEqual(verify("v2.0.45", "v2.0.45")["skip"], "false")
        with self.assertRaises(ValueError):
            verify("v2.0.44")
        with self.assertRaises(ValueError):
            verify(tags="v2.0.45", tag_commit="other")
        with self.assertRaises(ValueError):
            verify(changes="## Missing entry")

    def test_formula(self):
        with tempfile.TemporaryDirectory() as tmp:
            dist = Path(tmp)
            entries = []
            for os_name in ["darwin", "linux"]:
                for arch in ["arm64", "amd64"]:
                    name = f"siti-cli_2.0.45_{os_name}_{arch}.tar.gz"
                    artifact = dist / name
                    with tarfile.open(artifact, "w:gz") as archive:
                        for path in ("siti", "completions/_siti", "completions/siti.bash"):
                            member = tarfile.TarInfo(path)
                            member.size = 1
                            archive.addfile(member, io.BytesIO(b"x"))
                    entries.append(sha256(artifact.read_bytes()).hexdigest() + "  " + name)
            (dist / "checksums.txt").write_text("\n".join(entries))
            formula = release.render("2.0.45", dist)
            self.assertEqual(formula.count('sha256 "'), 4)
            self.assertIn('homepage "https://github.com/SeSiTing/siti-cli"', formula)
            artifact.write_bytes(b"changed")
            with self.assertRaises(ValueError):
                release.render("2.0.45", dist)


if __name__ == "__main__":
    unittest.main()
