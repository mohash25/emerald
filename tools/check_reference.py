"""Verify the pinned archive and extracted source without importing Frappe."""

import argparse
import hashlib
import json
from pathlib import Path
import sys
import tarfile


ROOT = Path(__file__).resolve().parents[1]


# Compute the SHA-256 digest of a reference file in bounded chunks.
def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


# Verify the frozen source archive and extracted files against the source lock.
def verify(extract=False):
    lock = json.loads((ROOT / "reference/frappe.lock.json").read_text())
    archive = ROOT / lock["snapshot"]["archive"]
    target = ROOT / lock["snapshot"]["source"]
    if not archive.is_file():
        raise ValueError("Missing source archive; see reference/README.md")
    if digest(archive) != lock["snapshot"]["sha256"]:
        raise ValueError("Archive SHA-256 differs from the pinned reference")
    with tarfile.open(archive, "r:gz") as tar:
        if extract:
            if target.exists():
                raise ValueError("Extraction target already exists; verify it instead")
            target.mkdir(parents=True)
            tar.extractall(target, filter="data")
        if not target.is_dir():
            raise ValueError("Missing source directory; run with --extract")
        expected = set()
        count = 0
        for member in tar.getmembers():
            path = target / member.name
            if member.isdir():
                if path.is_symlink() or not path.is_dir():
                    raise ValueError(f"Missing or changed directory: {member.name}")
                continue
            expected.add(member.name)
            if member.issym():
                if not path.is_symlink() or str(path.readlink()) != member.linkname:
                    raise ValueError(f"Changed symlink: {member.name}")
            elif member.isfile():
                if path.is_symlink() or not path.is_file():
                    raise ValueError(f"Missing or changed file: {member.name}")
                with tar.extractfile(member) as stream:
                    original = hashlib.file_digest(stream, "sha256").hexdigest()
                if digest(path) != original:
                    raise ValueError(f"Changed reference file: {member.name}")
            else:
                raise ValueError(f"Unsupported archive member: {member.name}")
            count += 1
        actual = {
            str(path.relative_to(target))
            for path in target.rglob("*")
            if path.is_symlink() or not path.is_dir()
        }
        if actual != expected:
            raise ValueError(f"Unexpected reference files: {sorted(actual - expected)[:5]}")
    print(f"Verified Frappe {lock['framework']['version']} "
          f"at {lock['framework']['commit']}: archive and {count} source files")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--extract", action="store_true")
    args = parser.parse_args()
    try:
        verify(extract=args.extract)
    except (ValueError, OSError, tarfile.TarError) as error:
        print(f"Reference check failed: {error}", file=sys.stderr)
        sys.exit(1)
