#!/usr/bin/env python3
"""Validate the image-only oracle lock and, optionally, Docker preflight facts."""
from __future__ import annotations

import argparse
import json
import math
import os
import signal
import re
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / "reference/runtime.lock.json"
SOURCE_LOCK = ROOT / "reference/frappe.lock.json"
COMPONENTS = {
    "golang": ("1.27.5", r"golang:1\.27\.5-trixie"),
    "python": ("3.14.11", r"python:3\.14\.11-slim-trixie"),
    "node": ("24.24.0", r"node:24\.24\.0-trixie-slim"),
    "postgres": ("18.7", r"postgres:18\.7-trixie"),
    "redis": ("8.12.2", r"redis:8\.12\.2-trixie"),
}
REPO = re.compile(r"docker\.io/library/([a-z0-9]+)@sha256:([0-9a-f]{64})\Z")
DIGEST = re.compile(r"sha256:[0-9a-f]{64}\Z")
HEX40 = re.compile(r"[0-9a-f]{40}\Z")
HEX64 = re.compile(r"[0-9a-f]{64}\Z")


class DuplicateKey(ValueError):
    pass


# Decode JSON object pairs while rejecting duplicate keys before validation.
def _pairs(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise DuplicateKey("duplicate JSON key")
        result[key] = value
    return result


# Reject nonstandard JSON constants in a lock file.
def _reject_constant(_value):
    raise ValueError("nonstandard JSON constant")


# Load a lock as strict JSON with duplicate-key detection.
def _read_json(path):
    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_pairs, parse_constant=_reject_constant)


# Raise a validation failure with the message for the violated contract.
def _need(condition, message):
    if not condition:
        raise ValueError(message)


# Check the immutable platform images and their relationship to the pinned Frappe source.
def validate(lock_path=LOCK, source_path=SOURCE_LOCK):
    lock = _read_json(lock_path)
    source = _read_json(source_path)
    _need(type(lock) is dict, "lock must be an object")
    required = {"format_version", "kind", "runtime_pinned", "images_pinned", "oracle_ready", "completeness", "source", "platform", "images"}
    _need(required <= lock.keys(), "lock is missing required fields")
    _need(type(lock["format_version"]) is int and lock["format_version"] == 1, "unsupported format_version")
    _need(lock["kind"] == "oracle_image_lock", "kind must be oracle_image_lock")
    _need(lock["runtime_pinned"] is False and lock["images_pinned"] is True and lock["oracle_ready"] is False, "lock must pin images only and remain not oracle-ready")
    _need(lock["platform"] == "linux/amd64", "unsupported image platform")
    comp = lock["completeness"]
    _need(type(comp) is dict and set(comp) == {"application_dependencies", "settings", "fixtures", "startup_contract", "system_packages"}, "invalid completeness fields")
    _need(all(v is False for v in comp.values()), "image lock must not claim oracle completeness")
    src = lock["source"]
    _need(type(src) is dict and set(src) == {"lock", "name", "version", "commit", "archive_sha256"}, "invalid source pin")
    _need(src["lock"] == "reference/frappe.lock.json", "source lock path mismatch")
    _need(type(source) is dict, "source lock must be an object")
    framework = source.get("framework")
    snapshot = source.get("snapshot")
    _need(type(framework) is dict and type(snapshot) is dict, "source lock malformed")
    _need(src["name"] == framework.get("name") == "frappe", "source name mismatch")
    _need(src["version"] == framework.get("version") == "16.61.0", "source version mismatch")
    _need(type(src["commit"]) is str and HEX40.fullmatch(src["commit"]) and src["commit"] == framework.get("commit"), "source commit mismatch")
    _need(type(src["archive_sha256"]) is str and HEX64.fullmatch(src["archive_sha256"]) and src["archive_sha256"] == snapshot.get("sha256"), "source archive digest mismatch")
    images = lock["images"]
    _need(type(images) is list, "images must be a list")
    by_name = {}
    for image in images:
        _need(type(image) is dict, "image entry must be an object")
        fields = {"component", "version", "tag", "index_digest", "platform", "image_ref", "digest"}
        _need(set(image) == fields, "image entry has missing or unknown fields")
        name = image["component"]
        _need(type(name) is str and name in COMPONENTS, "unknown image component")
        _need(name not in by_name, "duplicate image component")
        version, tag_pattern = COMPONENTS[name]
        _need(image["version"] == version, f"{name} version mismatch")
        _need(type(image["tag"]) is str and re.fullmatch(r"docker\.io/library/" + tag_pattern, image["tag"]), f"{name} tag mismatch")
        _need(image["platform"] == lock["platform"], f"{name} platform mismatch")
        _need(type(image["index_digest"]) is str and DIGEST.fullmatch(image["index_digest"]), f"{name} index digest invalid")
        _need(type(image["digest"]) is str and DIGEST.fullmatch(image["digest"]), f"{name} child digest invalid")
        match = REPO.fullmatch(image["image_ref"]) if type(image["image_ref"]) is str else None
        _need(match is not None and match.group(1) == name and "sha256:" + match.group(2) == image["digest"], f"{name} immutable image reference invalid")
        by_name[name] = image
    _need(set(by_name) == set(COMPONENTS), "required image components are missing")
    return lock


# Check the local Docker and Compose capabilities using bounded read-only commands.
def docker_preflight(timeout):
    if not shutil.which("docker"):
        raise ValueError("Docker CLI is unavailable")
    # Run a read-only Docker probe and stop its process group if it exceeds the timeout.
    def run(args):
        try:
            p = subprocess.Popen(["docker", *args], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                             stderr=subprocess.DEVNULL, start_new_session=True)
            try:
                stdout, _ = p.communicate(timeout=timeout)
            except subprocess.TimeoutExpired:
                try:
                    os.killpg(p.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                p.communicate()
                raise ValueError("Docker preflight command timed out") from None
        except OSError:
            raise ValueError("Docker preflight command could not run") from None
        if p.returncode:
            raise ValueError("Docker preflight command failed")
        try:
            return stdout.decode("utf-8").strip()
        except UnicodeDecodeError:
            raise ValueError("Docker preflight output could not be decoded") from None
    compose = run(["compose", "version", "--short"])
    _need(bool(re.fullmatch(r"v?\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?", compose)), "Docker Compose version could not be parsed")
    arch = run(["info", "--format", "{{.OSType}}/{{.Architecture}}"])
    arch = arch.replace("x86_64", "amd64")
    _need(arch == "linux/amd64", "Docker daemon platform does not match linux/amd64")
    return {"compose_version": compose, "daemon_platform": arch}


# Parse the offline lock and Docker preflight options and report validation results.
def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lock-only", action="store_true", help="validate lock files without Docker checks")
    parser.add_argument("--lock", type=Path, default=LOCK, help=argparse.SUPPRESS)
    parser.add_argument("--source-lock", type=Path, default=SOURCE_LOCK, help=argparse.SUPPRESS)
    parser.add_argument("--timeout", type=float, default=10.0, help="Per-command timeout in seconds (must be >0 and <=60)")
    args = parser.parse_args(argv)
    try:
        if not math.isfinite(args.timeout) or args.timeout <= 0 or args.timeout > 60:
            raise ValueError("timeout must be finite and greater than 0 and at most 60 seconds")
        lock = validate(args.lock, args.source_lock)
        result = {"status": "PASS", "lock": "valid", "image_metadata_only": True, "images_pinned": True,
                  "runtime_pinned": False, "oracle_ready": False, "images_checked": len(lock["images"]), "executed_images": False}
        if not args.lock_only:
            result["docker"] = docker_preflight(args.timeout)
        print(json.dumps(result, sort_keys=True))
        return 0
    except (OSError, ValueError, json.JSONDecodeError, TypeError) as exc:
        # Errors deliberately contain only fixed validation text, never tool output.
        print(json.dumps({"status": "FAIL", "error": str(exc)}, sort_keys=True))
        return 1


if __name__ == "__main__":
    sys.exit(main())
