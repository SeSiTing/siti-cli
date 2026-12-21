from hashlib import sha256
from contextlib import redirect_stdout
import base64
import io
import json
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

        self.assertEqual(verify(), {"version": "2.0.45", "tagged": "false", "tap": "true"})
        self.assertEqual(verify(tags="v2.0.45")["tagged"], "true")
        self.assertEqual(verify("v2.0.45", "v2.0.45\nv2.0.46")["tap"], "false")
        self.assertEqual(verify("v2.0.45", "v2.0.45")["tagged"], "true")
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
                        for path in ("siti", "completions/_siti", "completions/siti.bash", "completions/siti.fish"):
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

    def test_native_smoke(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(release.platform, "system", return_value="Linux"), \
                patch.object(release.platform, "machine", return_value="x86_64"), \
                patch.dict(os.environ, {"GH_TOKEN": "secret-fixture"}):
            archive = Path(tmp) / "siti-cli_2.0.46_linux_amd64.tar.gz"
            for v in ("2.0.46", "2.0.45"):
                data = f'#!/bin/sh\n[ -z "$GH_TOKEN" ] || exit 9\necho "siti version {v}"\n'.encode()
                with tarfile.open(archive, "w:gz") as tar:
                    member = tarfile.TarInfo("siti")
                    member.size = len(data)
                    tar.addfile(member, io.BytesIO(data))
                if v == "2.0.46":
                    release.smoke("2.0.46", Path(tmp))
                else:
                    with self.assertRaisesRegex(ValueError, "version mismatch"):
                        release.smoke("2.0.46", Path(tmp))

    def test_published_release_identity_and_tap(self):
        version = "2.0.46"
        metadata = {"tagName": "v" + version, "isDraft": False, "isPrerelease": False}
        remote = base64.b64encode(b"verified\n").decode()

        def gh(*args):
            if args[:2] == ("release", "view"):
                return json.dumps(metadata)
            if args[:2] == ("release", "download"):
                return ""
            if args[0] == "api":
                return remote
            raise AssertionError(args)

        with patch.object(release, "git", return_value="head") as git, patch.object(release, "gh", gh), \
                patch.object(release, "render", return_value="verified\n"), patch.object(release, "smoke") as smoke, \
                redirect_stdout(io.StringIO()) as output:
            release.published(version, False)
            self.assertEqual(output.getvalue(), "verified\n")
            release.published(version, True)
            self.assertEqual(smoke.call_count, 2)
            remote = base64.b64encode(b"stale").decode()
            with self.assertRaisesRegex(ValueError, "Formula"):
                release.published(version, True)
            metadata["isDraft"] = True
            with self.assertRaisesRegex(ValueError, "stable release"):
                release.published(version, False)
            git.side_effect = ["other", "head"]
            with self.assertRaisesRegex(ValueError, "released commit"):
                release.published(version, False)


if __name__ == "__main__":
    unittest.main()
