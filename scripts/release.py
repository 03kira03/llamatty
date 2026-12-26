# Copyright (c) 2026 LlamaTTY contributors
# SPDX-License-Identifier: AGPL-3.0-only

"""Build portable binaries and the matching source archive on macOS."""
import hashlib
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
TARGETS = {"darwin": "macos", "linux": "linux", "windows": "windows"}
DOCS = ("README.md", "docs/guide.ru.md", "LICENSE", "docs/NOTICE", "docs/menu.svg", "docs/compatibility.svg",
        "docs/server.svg", "docs/setup.svg", "docs/generation.svg",
        "docs/server.example.json", "docs/advanced.md",
        "docs/CONTRIBUTING.md", "docs/CHANGELOG.md", "docs/SECURITY.md")


def go(*args):
    return subprocess.check_output(["go", *args], cwd=ROOT, text=True).strip()


def licenses():
    # The program itself is covered by LICENSE. Include the Go runtime and
    # every module used by a release binary, including OS-specific imports.
    modules = {}
    for gos in TARGETS:
        env = dict(os.environ, GOOS=gos, CGO_ENABLED="1" if gos == "darwin" else "0")
        deps = subprocess.check_output(
            ["go", "list", "-mod=readonly", "-deps", "-f",
             "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}@{{.Module.Version}} {{.Module.Dir}}{{end}}{{end}}",
             "."], cwd=ROOT, env=env, text=True)
        for line in deps.splitlines():
            if line:
                name, directory = line.split(" ", 1)
                modules[name] = Path(directory)
    modules["Go " + go("env", "GOVERSION")] = Path(go("env", "GOROOT"))
    sections = []
    for name, directory in sorted(modules.items()):
        files = [directory / f for f in ("LICENSE", "LICENSE.txt", "NOTICE", "NOTICE.txt")]
        if not any(f.is_file() for f in files[:2]):
            raise RuntimeError(f"Missing license for {name}")
        sections.append(name + "\n" + "=" * len(name))
        sections.extend(f.read_text(encoding="utf-8").strip() for f in files if f.is_file())
    return "\n\n".join(sections) + "\n"


def package_source(work, version):
    """Include the build inputs and the dependency sources for offline builds."""
    root = f"llamatty-{version}"
    out = work / f"{root}-source.zip"
    vendor = work / "vendor"
    print(f"Building {out.name}", flush=True)
    go("mod", "vendor", "-o", str(vendor))
    with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as z:
        for name in (*DOCS, "THIRD_PARTY_NOTICES.txt"):
            z.write(work / name, f"{root}/{name}")
        for name in ("go.mod", "go.sum", "scripts/release.py", "main.go", ".github/workflows/ci.yml",
                     ".github/workflows/gguf.yml", ".gitignore", ".gitattributes"):
            z.write(ROOT / name, f"{root}/{name}")
        for src in sorted((ROOT / "internal").rglob("*.go")):
            z.write(src, f"{root}/{src.relative_to(ROOT).as_posix()}")
        for src in sorted(vendor.rglob("*")):
            if src.is_file():
                z.write(src, f"{root}/{src.relative_to(work)}")
    return out


def package(work, version, gos, arch):
    windows = gos == "windows"
    binary = "llamatty.exe" if windows else "llamatty"
    name = f"llamatty-{version}-{TARGETS[gos]}-{arch}"
    out = work / (name + (".zip" if windows else ".tar.gz"))
    print(f"Building {out.name}", flush=True)
    env = dict(os.environ, GOOS=gos, GOARCH=arch, CGO_ENABLED="0")
    if gos == "darwin":
        # Set the compiler flags explicitly so cached cgo objects share the target.
        env.update(CGO_ENABLED="1", CC="clang", MACOSX_DEPLOYMENT_TARGET="13.0",
                   CGO_CFLAGS="-O2 -mmacosx-version-min=13.0",
                   CGO_LDFLAGS="-mmacosx-version-min=13.0")
    subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
                    "-ldflags=-s -w", "-o", str(work / binary), "."],
                   cwd=ROOT, env=env, check=True)
    files = [binary, *DOCS, "THIRD_PARTY_NOTICES.txt"]
    if windows:
        with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as z:
            for file in files:
                z.write(work / file, file)
    else:
        with tarfile.open(out, "w:gz", format=tarfile.GNU_FORMAT) as tar:
            for file in files:
                info = tar.gettarinfo(str(work / file), arcname=file)
                info.uid = info.gid = 0
                info.uname = info.gname = "root"
                info.mode = 0o755 if file == binary else 0o644
                with (work / file).open("rb") as src:
                    tar.addfile(info, src)
    return out


def main():
    if sys.platform != "darwin":
        raise SystemExit("Run on macOS to include the native Shift+Enter helper.")
    version = re.search(r'^const version = "([0-9]+\.[0-9]+\.[0-9]+)"$',
                        (ROOT / "internal/tui/cli.go").read_text(), re.M).group(1)
    if os.getenv("RELEASE_TAG", "v" + version) != "v" + version:
        raise SystemExit("Release tag must match the version in internal/tui/cli.go.")
    DIST.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=DIST) as temp:
        work = Path(temp)
        for file in DOCS:
            (work / file).parent.mkdir(exist_ok=True)
            shutil.copyfile(ROOT / file, work / file)
        (work / "THIRD_PARTY_NOTICES.txt").write_text(licenses(), encoding="utf-8")
        archives = [package(work, version, gos, arch) for gos in TARGETS
                    for arch in ("amd64", "arm64")]
        archives.append(package_source(work, version))
        checksums = []
        for archive in archives:
            digest = hashlib.sha256(archive.read_bytes()).hexdigest()
            checksums.append(f"{digest}  {archive.name}\n")
            archive.replace(DIST / archive.name)
        (DIST / "SHA256SUMS").write_text("".join(checksums), encoding="utf-8")
    print("Release files are in dist/")


if __name__ == "__main__":
    main()
