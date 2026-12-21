"""Validate release identity and produce the existing binary Homebrew Formula."""
from hashlib import sha256
from pathlib import Path
import base64
import json
import os
import platform
import re
import subprocess
import sys
import tarfile
import tempfile

REPO = "SeSiTing/siti-cli"

NUMBER = r"(?:0|[1-9][0-9]*)"
VERSION = rf"{NUMBER}\.{NUMBER}\.{NUMBER}"


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def version_tuple(value):
    if not re.fullmatch(VERSION, value):
        raise ValueError("invalid release number")
    return tuple(map(int, value.split(".")))


def validate_bump(old, new, message):
    x, y, z = version_tuple(old)
    a, b, c = version_tuple(new)
    if (a, b) == (x, y) and c == z + 1:
        return
    if a == x and b == y + 1 and c == 0 and "[minor-bump]" in message:
        return
    if a == x + 1 and (b, c) == (0, 0) and "[major-bump]" in message:
        return
    raise ValueError(f"invalid bump {old} -> {new}. Use the next patch or an authorized minor/major reset.")


def verify():
    matches = re.findall(rf'^var version = "({VERSION})"$', Path("version.go").read_text(), re.M)
    if len(matches) != 1:
        raise ValueError("expected exactly one numeric version.go declaration")
    version = matches[0]
    tag = "v" + version
    manual = os.getenv("RELEASE_TAG", "")
    tags = [s for s in git("tag", "--list", "v*").splitlines() if re.fullmatch("v" + VERSION, s)]
    old = max((s[1:] for s in tags), key=version_tuple, default=None)
    existing = tag in tags
    if existing and git("rev-parse", f"refs/tags/{tag}^{{commit}}") != git("rev-parse", "HEAD"):
        raise ValueError("tag resolves to a different commit")
    if manual:
        if manual != tag or not existing:
            raise ValueError("requested tag must match version.go and HEAD")
    elif not existing:
        if old:
            validate_bump(old, version, git("log", "-1", "--format=%B"))
        changes = Path("CHANGELOG.md").read_text()
        if not re.search(r"^## \d{4}-\d\d-\d\d — " + re.escape(tag) + r"$", changes, re.M):
            raise ValueError("missing dated changelog entry")
    print(f"version={version}")
    print(f"tagged={'true' if existing else 'false'}")
    print(f"tap={'true' if not old or version_tuple(old) <= version_tuple(version) else 'false'}")


def render(version, directory):
    version_tuple(version)
    entries = {}
    for line in (directory / "checksums.txt").read_text().splitlines():
        digest, name = line.split()
        if not re.fullmatch("[0-9a-f]{64}", digest) or name in entries:
            raise ValueError("invalid checksums.txt")
        entries[name] = digest
    lines = [
        "# Generated from the verified GitHub Release archives.",
        "class SitiCli < Formula",
        '  desc "个人命令行工具集"',
        '  homepage "https://github.com/SeSiTing/siti-cli"',
        f'  version "{version}"',
        '  license "MIT"',
    ]
    for platform, condition in (("darwin", "macos"), ("linux", "linux")):
        lines += ["", f"  on_{condition} do"]
        for arch, cpu in (("arm64", "arm"), ("amd64", "intel")):
            name = f"siti-cli_{version}_{platform}_{arch}.tar.gz"
            artifact = directory / name
            digest = sha256(artifact.read_bytes()).hexdigest()
            if entries.get(name) != digest:
                raise ValueError(f"missing or mismatched digest for {name}")
            with tarfile.open(artifact) as archive:
                files = {m.name for m in archive if m.isfile()}
                required = {"siti", "completions/_siti", "completions/siti.bash"}
                if version_tuple(version) >= (2, 0, 45):
                    required.add("completions/siti.fish")
                if not required.issubset(files):
                    raise ValueError(f"unexpected contents in {name}")
            lines += [
                f"    if Hardware::CPU.{cpu}? && Hardware::CPU.is_64_bit?",
                f'      url "https://github.com/SeSiTing/siti-cli/releases/download/v{version}/{name}"',
                f'      sha256 "{digest}"',
                "    end",
            ]
        lines.append("  end")
    lines += [
        "",
        "  def install",
        '    bin.install "siti"',
        '    zsh_completion.install "completions/_siti"',
        '    bash_completion.install "completions/siti.bash" => "siti"',
        '    fish_completion.install "completions/siti.fish" if File.exist?("completions/siti.fish")',
        "  end",
        "",
        "  def caveats",
        '    "首次安装后运行 siti init zsh --auto 并重新加载 shell 配置。"',
        "  end",
        "",
        "  test do",
        '    assert_match version.to_s, shell_output("#{bin}/siti --version")',
        "  end",
        "end",
    ]
    return "\n".join(lines) + "\n"


def gh(*args):
    return subprocess.check_output(["gh", *args], text=True).strip()


def smoke(version, directory):
    system = platform.system().lower()
    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(platform.machine(), platform.machine())
    name = f"siti-cli_{version}_{system}_{arch}.tar.gz"
    binary = directory / "siti"
    with tarfile.open(directory / name) as archive:
        member = archive.getmember("siti")
        if not member.isfile():
            raise ValueError("expected a regular siti executable")
        binary.write_bytes(archive.extractfile(member).read())
    binary.chmod(0o700)
    # The downloaded executable must not inherit publishing credentials.
    env = {"HOME": str(directory), "PATH": "/usr/bin:/bin"}
    result = subprocess.check_output([binary, "--version"], cwd=directory, env=env, text=True, timeout=15)
    if result.strip() != f"siti version {version}":
        raise ValueError("published binary version mismatch")


def published(version, check_tap):
    version_tuple(version)
    tag = "v" + version
    if git("rev-parse", f"refs/tags/{tag}^{{commit}}") != git("rev-parse", "HEAD"):
        raise ValueError("check out the released commit and fetch its tag first")
    metadata = json.loads(gh("release", "view", tag, "--repo", REPO, "--json", "tagName,isDraft,isPrerelease"))
    if metadata["tagName"] != tag or metadata["isDraft"] or metadata["isPrerelease"]:
        raise ValueError("expected a published stable release")
    with tempfile.TemporaryDirectory() as tmp:
        directory = Path(tmp)
        gh("release", "download", tag, "--repo", REPO, "--dir", tmp,
           "--pattern", "checksums.txt", "--pattern", f"siti-cli_{version}_*.tar.gz")
        formula = render(version, directory)
        smoke(version, directory)
    if check_tap:
        remote = gh("api", "repos/SeSiTing/homebrew-tap/contents/Formula/siti-cli.rb", "--jq", ".content")
        if base64.b64decode(remote) != formula.encode():
            raise ValueError("Homebrew Formula does not match the published archives")
        print(f"Verified {tag}: four archives, native binary and Homebrew Formula")
    else:
        print(formula, end="")


if __name__ == "__main__":
    if sys.argv[1:] == ["verify"]:
        verify()
    elif len(sys.argv) == 4 and sys.argv[1] == "formula":
        print(render(sys.argv[2], Path(sys.argv[3])), end="")
    elif len(sys.argv) >= 3 and sys.argv[1] == "published" and sys.argv[3:] in ([], ["--tap"]):
        published(sys.argv[2], "--tap" in sys.argv)
    else:
        raise SystemExit("usage: release.py verify | formula VERSION DIST | published VERSION [--tap]")
