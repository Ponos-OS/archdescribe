"""
Wraps the binaries GoReleaser built into one platform wheel each.

python packaging/pypi/build_wheels.py --version 0.1.0 --dist dist --out dist/wheels
"""

import argparse
import base64
import hashlib
import json
import zipfile
from pathlib import Path

SUMMARY = "Describes the architecture of a repository from its code and short comments"
ROOT = Path(__file__).resolve().parents[2]

# Go 1.26 needs macOS 12. The binaries are static, so they run on glibc and musl.
PLATFORM_TAGS = {
    (
        "linux",
        "amd64",
    ): "manylinux_2_17_x86_64.manylinux2014_x86_64.musllinux_1_1_x86_64",
    (
        "linux",
        "arm64",
    ): "manylinux_2_17_aarch64.manylinux2014_aarch64.musllinux_1_1_aarch64",
    ("darwin", "amd64"): "macosx_12_0_x86_64",
    ("darwin", "arm64"): "macosx_12_0_arm64",
    ("windows", "amd64"): "win_amd64",
}

FIXED_TIME = (1980, 1, 1, 0, 0, 0)


def record_line(path: str, data: bytes) -> str:
    digest = (
        base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
    )
    return f"{path},sha256={digest},{len(data)}"


def build_wheel(
    name: str, version: str, binary: Path, goos: str, goarch: str, out: Path
) -> Path:
    tag = PLATFORM_TAGS[(goos, goarch)]
    dist_info = f"{name}-{version}.dist-info"
    script = f"{name}-{version}.data/scripts/{binary.name}"
    license_text = (ROOT / "LICENSE").read_bytes()
    readme = (ROOT / ".github" / "README.md").read_text()

    metadata = (
        "Metadata-Version: 2.4\n"
        f"Name: {name}\n"
        f"Version: {version}\n"
        f"Summary: {SUMMARY}\n"
        "License-Expression: Apache-2.0\n"
        "License-File: LICENSE\n"
        "Requires-Python: >=3.8\n"
        "Description-Content-Type: text/markdown\n"
        "\n"
        f"{readme}"
    ).encode()
    wheel = (
        "Wheel-Version: 1.0\n"
        "Generator: archdescribe build_wheels\n"
        "Root-Is-Purelib: false\n"
        f"Tag: py3-none-{tag}\n"
    ).encode()

    files = [
        (script, binary.read_bytes(), 0o755),
        (f"{dist_info}/METADATA", metadata, 0o644),
        (f"{dist_info}/WHEEL", wheel, 0o644),
        (f"{dist_info}/licenses/LICENSE", license_text, 0o644),
    ]
    record = "".join(record_line(path, data) + "\n" for path, data, _ in files)
    record += f"{dist_info}/RECORD,,\n"
    files.append((f"{dist_info}/RECORD", record.encode(), 0o644))

    out.mkdir(parents=True, exist_ok=True)
    wheel_path = out / f"{name}-{version}-py3-none-{tag}.whl"
    with zipfile.ZipFile(wheel_path, "w", zipfile.ZIP_DEFLATED) as archive:
        for path, data, mode in files:
            info = zipfile.ZipInfo(path, FIXED_TIME)
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = (0o100000 | mode) << 16
            archive.writestr(info, data)
    return wheel_path


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--dist", type=Path, default=Path("dist"))
    parser.add_argument("--out", type=Path, default=Path("dist/wheels"))
    args = parser.parse_args()

    name = json.loads((args.dist / "metadata.json").read_text())["project_name"]
    artifacts = json.loads((args.dist / "artifacts.json").read_text())
    binaries = [a for a in artifacts if a["type"] == "Binary"]
    built = set()
    for artifact in binaries:
        key = (artifact["goos"], artifact["goarch"])
        if key not in PLATFORM_TAGS:
            raise SystemExit(f"no wheel platform tag for {key[0]}/{key[1]}")
        wheel_path = build_wheel(
            name, args.version, Path(artifact["path"]), *key, args.out
        )
        built.add(key)
        print(wheel_path)
    missing = set(PLATFORM_TAGS) - built
    if missing:
        raise SystemExit(f"no binary built for {sorted(missing)}")


if __name__ == "__main__":
    main()
