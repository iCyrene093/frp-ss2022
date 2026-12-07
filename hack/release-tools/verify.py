import hashlib
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import zipfile

root = Path(os.environ["FRP_RELEASE_ROOT"]).resolve()
assets = root / "assets"
go = str(Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()) / "bin/go")
manifest = {}
for line in (assets / "frp_0.72.0_sha256_checksums.txt").read_text().splitlines():
    digest, name = line.split("  ", 1)
    manifest[name] = digest
assert len(manifest) == 18
assert len(list(assets.iterdir())) == 19
for name, digest in manifest.items():
    archive_path = assets / name
    assert hashlib.sha256(archive_path.read_bytes()).hexdigest() == digest, name
    with tempfile.TemporaryDirectory(prefix="frp-release-check-", dir=root) as temporary:
        directory = Path(temporary)
        if name.endswith(".zip"):
            with zipfile.ZipFile(archive_path) as archive:
                assert archive.testzip() is None
                archive.extractall(directory)
        else:
            with tarfile.open(archive_path) as archive:
                archive.extractall(directory, filter="data")
        folders = list(directory.iterdir())
        assert len(folders) == 1, name
        package = folders[0]
        assert (package / "LICENSES/go-modules/github.com/sagernet/sing-shadowsocks/LICENSE").is_file(), name
        if name.endswith("_source.tar.gz"):
            assert (package / "vendor/github.com/sagernet/sing-shadowsocks/shadowaead_2022/protocol.go").is_file()
            assert (package / "web/frps/dist/index.html").is_file()
            assert (package / "web/frpc/dist/index.html").is_file()
            assert not (package / "web/node_modules").exists()
            assert not list(package.rglob(".autogen_ssh_key")), "Generated SSH keys must not enter the source archive"
            environment = os.environ.copy()
            environment.update({
                "GOPATH": subprocess.check_output([go, "env", "GOPATH"], text=True).strip(),
                "GOCACHE": subprocess.check_output([go, "env", "GOCACHE"], text=True).strip(),
                "GOFLAGS": "-mod=vendor -buildvcs=false",
                "GOTOOLCHAIN": "local",
                "GOPROXY": "off",
                "CGO_ENABLED": "0",
            })
            for binary in ("frpc", "frps"):
                output = package / "bin" / binary
                subprocess.run(
                    [go, "build", "-trimpath", "-ldflags", "-s -w", "-tags", binary,
                     "-o", output, f"./cmd/{binary}"],
                    cwd=package, env=environment, check=True, capture_output=True
                )
                expected = root / "src/release" / f"{binary}_linux_amd64"
                assert output.read_bytes() == expected.read_bytes(), f"Source reproducibility: {binary}"
            print("PASS source archive builds offline and reproduces Linux binaries", flush=True)
            continue
        build_lines = (package / "BUILD.txt").read_text().splitlines()
        target = next(line.removeprefix("Target ") for line in build_lines if line.startswith("Target "))
        target_os, arch, *flags = target.split(":")
        extension = ".exe" if target_os == "windows" else ""
        for binary in ("frpc", "frps"):
            path = package / (binary + extension)
            metadata = subprocess.check_output([go, "version", "-m", path], text=True)
            assert f"GOOS={target_os}" in metadata, (name, binary, metadata)
            assert f"GOARCH={arch}" in metadata, (name, binary, metadata)
            assert f"github.com/fatedier/frp/cmd/{binary}" in metadata, name
            assert "github.com/sagernet/sing-shadowsocks" in metadata, name
            if flags and arch == "arm":
                assert f"GOARM={flags[0]}" in metadata, name
            if target_os == "linux" and arch == "amd64":
                os.chmod(path, 0o755)
                assert subprocess.check_output([path, "--version"], text=True).strip() == "0.72.0"
        for binary in ("frpc", "frps"):
            config = (package / f"{binary}.toml").read_text()
            assert 'ss2022Method = "2022-blake3-aes-256-gcm"' in config
            assert "FRP_SS2022_PASSWORD" in config
        print(f"PASS {target} archive, architecture, configuration and checksum", flush=True)
print("PASS all 19 release assets verified", flush=True)
