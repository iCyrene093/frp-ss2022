import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile

root = Path(os.environ["FRP_RELEASE_ROOT"]).resolve()
repository = os.environ["GITHUB_REPOSITORY"]
tag = os.environ["FRP_RELEASE_TAG"]
revision = os.environ["FRP_RELEASE_COMMIT"]
release_id = os.environ["FRP_RELEASE_ID"]
assert repository == "iCyrene093/frp-ss2022"
assets = root / "assets"
expected = {
    path.name: {
        "size": path.stat().st_size,
        "digest": "sha256:" + hashlib.sha256(path.read_bytes()).hexdigest(),
    }
    for path in assets.iterdir() if path.is_file()
}
assert len(expected) == 19

def github(path, payload=None):
    command = ["gh", "api", path]
    data = None
    if payload is not None:
        command += ["--method", "PATCH", "--input", "-"]
        data = json.dumps(payload).encode()
    return json.loads(subprocess.check_output(command, input=data))

endpoint = f"repos/{repository}/releases/{release_id}"
release = github(endpoint)
assert release["draft"], "The release must remain a draft until assets are verified"
assert not ({asset["name"] for asset in release["assets"]} - expected.keys())
subprocess.run(
    ["gh", "release", "upload", tag, "--repo", repository, "--clobber",
     *[str(assets / name) for name in sorted(expected)]], check=True
)
release = github(endpoint)
assert len(release["assets"]) == len(expected)
assert {asset["name"] for asset in release["assets"]} == expected.keys()
for asset in release["assets"]:
    local = expected[asset["name"]]
    assert asset["state"] == "uploaded"
    assert asset["size"] == local["size"], asset["name"]
    digest = asset.get("digest")
    if not digest:
        with tempfile.TemporaryFile() as download:
            subprocess.run(
                ["gh", "api", "-H", "Accept: application/octet-stream",
                 f"repos/{repository}/releases/assets/{asset['id']}"],
                stdout=download, check=True
            )
            download.seek(0)
            digest = "sha256:" + hashlib.file_digest(download, "sha256").hexdigest()
    assert digest == local["digest"], asset["name"]

notes = (root / "src/Release.md").read_text()
notes += (
    "\n## Release validation\n\n"
    "- Built and inspected all 17 platform packages and both dashboards.\n"
    "- Standard end-to-end suite passed with 285 passing specs and 2 existing skips.\n"
    "- Compatibility checks passed against 9 baselines from 0.61.0 through 0.72.0.\n"
    "- Verified archive checksums and binary platform metadata.\n"
    "- Rebuilt Linux binaries offline from the bundled source with identical output.\n"
)
release = github(endpoint, {
    "tag_name": tag,
    "target_commitish": revision,
    "name": "0.72.0",
    "body": notes,
    "draft": False,
    "prerelease": False,
    "make_latest": "true",
})
assert not release["draft"]
assert release["tag_name"] == tag
print(release["html_url"], flush=True)
