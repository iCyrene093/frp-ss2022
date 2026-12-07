import gzip
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import zipfile

root = Path(os.environ["FRP_RELEASE_ROOT"]).resolve()
repository = Path(os.environ["FRP_RELEASE_REPOSITORY"]).resolve()
tag = os.environ["FRP_RELEASE_TAG"]
go_root = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
source = root / "src"
output = root / "assets"
output.mkdir(exist_ok=True)
revision = subprocess.check_output(
    ["git", "rev-parse", f"{tag}^{{commit}}"], cwd=repository, text=True
).strip()
timestamp = int(subprocess.check_output(
    ["git", "show", "-s", "--format=%ct", revision], cwd=repository, text=True
).strip())
licenses = root / "LICENSES"
licenses.mkdir(exist_ok=True)

for label, directory in [("go-modules", source / "vendor"), ("npm", source / "web/node_modules")]:
    for current, directories, filenames in os.walk(directory):
        for name in filenames:
            if not name.lower().startswith(("license", "licence", "copying", "notice")):
                continue
            original = Path(current) / name
            if not original.is_file():
                continue
            destination = licenses / label / original.relative_to(directory)
            destination.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(original, destination)

(licenses / "go").mkdir(exist_ok=True)
shutil.copyfile(go_root / "LICENSE", licenses / "go/LICENSE")
(licenses / "README.txt").write_text(
    "The frpc and frps binaries include GPL-3.0-or-later components from sing and "
    "sing-shadowsocks. Their license texts are included under go-modules/.\n"
    "Corresponding application and vendored Go dependency source is included in "
    "frp_0.72.0_source.tar.gz attached to this release.\n"
    "The original frp source license is included as LICENSE at the archive root.\n"
)

def normalize(directory):
    for current, directories, filenames in os.walk(directory):
        os.chmod(current, 0o755)
        for name in filenames:
            path = Path(current) / name
            os.chmod(path, 0o755 if name in ("frpc", "frps", "frpc.exe", "frps.exe") else 0o644)
            os.utime(path, (timestamp, timestamp))

def tar_filter(info):
    info.uid = 0
    info.gid = 0
    info.uname = ""
    info.gname = ""
    info.mtime = timestamp
    return info

def compress_tar(path, directory, name, exclude=None):
    with path.open("wb") as raw:
        with gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=timestamp) as compressed:
            with tarfile.open(fileobj=compressed, mode="w") as archive:
                def select(info):
                    relative = Path(info.name).relative_to(name)
                    if exclude and exclude(relative):
                        return None
                    return tar_filter(info)
                archive.add(directory, arcname=name, filter=select)

matrix = next(line.split("=", 1)[1].split()
              for line in (source / "Makefile.cross-compiles").read_text().splitlines()
              if line.startswith("os-archs="))
archives = []
for target in matrix:
    target_os, arch, *flags = target.split(":")
    suffix = f"{target_os}_{arch}"
    if target_os == "linux" and arch == "arm" and flags == ["7"]:
        suffix += "_hf"
    extension = ".exe" if target_os == "windows" else ""
    folder = f"frp_0.72.0_{suffix}"
    directory = root / "packages" / folder
    directory.mkdir(parents=True, exist_ok=False)
    for binary in ("frpc", "frps"):
        original = source / "release" / f"{binary}_{suffix}{extension}"
        if not original.is_file() or original.stat().st_size < 1_000_000:
            raise RuntimeError(f"Missing release binary for {target}: {original}")
        shutil.copyfile(original, directory / f"{binary}{extension}")
    for name in ("LICENSE", "README.md", "README_zh.md", "Release.md"):
        shutil.copyfile(source / name, directory / name)
    for name in ("frpc.toml", "frps.toml"):
        shutil.copyfile(source / "conf" / name, directory / name)
    shutil.copytree(licenses, directory / "LICENSES")
    (directory / "BUILD.txt").write_text(f"Version 0.72.0\nSource commit {revision}\nGo 1.26.0\nTarget {target}\n")
    normalize(directory)
    if target_os == "windows":
        path = output / f"{folder}.zip"
        with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
            for file in sorted(directory.rglob("*")):
                if file.is_file():
                    archive.write(file, f"{folder}/{file.relative_to(directory)}")
    else:
        path = output / f"{folder}.tar.gz"
        compress_tar(path, directory, folder)
    archives.append(path)
    print(f"Packaged {target}: {path.stat().st_size:,} bytes", flush=True)
    shutil.rmtree(directory)

for app in ("frpc", "frps"):
    for name in ("auto-imports.d.ts", "components.d.ts"):
        relative = f"web/{app}/{name}"
        content = subprocess.check_output(["git", "show", f"{revision}:{relative}"], cwd=repository)
        (source / relative).write_bytes(content)
shutil.copytree(licenses, source / "LICENSES")
(source / "BUILDING.md").write_text(
    f"# Building version 0.72.0\n\nSource commit {revision}.\n\n"
    "Use Go 1.26.0 or newer. Vendored Go dependencies and prebuilt dashboard assets are included.\n\n"
    "    GOFLAGS=-buildvcs=false make build\n\n"
    "To rebuild the dashboards, use a supported Node.js release and run make web-ci.\n"
    "Run make -f Makefile.cross-compiles to build the repository's platform matrix.\n"
)
path = output / "frp_0.72.0_source.tar.gz"
source_files = {
    Path(name.decode())
    for name in subprocess.check_output(
        ["git", "ls-tree", "-rz", "--name-only", revision], cwd=repository
    ).split(b"\x00") if name
}
source_directories = {Path(".")}
for filename in source_files:
    source_directories.update(filename.parents)
source_extras = [
    Path("vendor"), Path("web/frps/dist"), Path("web/frpc/dist"),
    Path("LICENSES"), Path("BUILDING.md"),
]
for extra in source_extras:
    source_directories.update(extra.parents)

def exclude(relative):
    if relative in source_files or relative in source_directories:
        return False
    return not any(relative == extra or extra in relative.parents for extra in source_extras)

compress_tar(path, source, "frp_0.72.0_source", exclude)
archives.append(path)
print(f"Packaged source: {path.stat().st_size:,} bytes", flush=True)
checksum = output / "frp_0.72.0_sha256_checksums.txt"
checksum.write_text("".join(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n" for path in sorted(archives)))
assert len(archives) == 18
print(f"Created {len(archives)} archives and checksum manifest", flush=True)
