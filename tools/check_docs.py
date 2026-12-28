#!/usr/bin/env python3
"""Check local Markdown links, heading fragments, and required page indexes."""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit

LINK_RE = re.compile(r"\[(?:[^\]]|\n)*?\]\((?:<([^>]+)>|([^\s)]+))(?:\s+[^)]*)?\)")
HEADING_RE = re.compile(r"^#{1,6}\s+(.+?)\s*#*\s*$")
INDEXES = {
    "docs/gates": "docs/PLAN.md",
    "docs/compatibility": "docs/COMPATIBILITY.md",
    "docs/workflow": "docs/AGENT_WORKFLOW.md",
}


def markdown_files(root: Path) -> list[Path]:
    """Return repository Markdown files, including nonignored untracked files."""
    result = subprocess.run(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "*.md", "**/*.md"],
        cwd=root, check=True, capture_output=True,
    )
    paths = (root / item.decode() for item in result.stdout.split(b"\0") if item)
    return sorted(path for path in paths if path.is_file())


def visible_lines(text: str, *, keep_inline_code: bool = False) -> list[str]:
    """Mask fenced blocks and optionally retain inline code for heading slugs."""
    output: list[str] = []
    fence: tuple[str, int] | None = None
    for line in text.splitlines():
        match = re.match(r"^\s*(`{3,}|~{3,})", line)
        if fence:
            if match and match.group(1)[0] == fence[0] and len(match.group(1)) >= fence[1]:
                fence = None
            output.append("")
            continue
        if match:
            fence = (match.group(1)[0], len(match.group(1)))
            output.append("")
            continue
        output.append(line if keep_inline_code else re.sub(r"(`+)(.*?)\1", "", line))
    return output


def slug(text: str) -> str:
    """Build the GitHub-style heading fragment for a heading."""
    text = re.sub(r"<[^>]*>", "", text)
    text = text.lower()
    text = re.sub(r"[^\w\- ]", "", text)
    return text.strip().replace(" ", "-")


def headings(path: Path) -> set[str]:
    """Return unique heading fragments, adding GitHub duplicate suffixes."""
    found: set[str] = set()
    counts: dict[str, int] = {}
    for line in visible_lines(path.read_text(encoding="utf-8"), keep_inline_code=True):
        match = HEADING_RE.match(line)
        if match:
            base = slug(match.group(1))
            number = counts.get(base, 0)
            counts[base] = number + 1
            found.add(base if number == 0 else f"{base}-{number}")
    return found


def check(root: Path) -> list[str]:
    """Validate local links and required incoming index links."""
    files = markdown_files(root)
    known = {p.resolve(): p for p in files}
    errors: list[str] = []
    incoming: dict[str, set[str]] = {key: set() for key in INDEXES}
    for source in files:
        rel = source.relative_to(root).as_posix()
        visible = "\n".join(visible_lines(source.read_text(encoding="utf-8")))
        for match in LINK_RE.finditer(visible):
            number = visible.count("\n", 0, match.start()) + 1
            target = match.group(1) or match.group(2)
            parsed = urlsplit(target)
            if parsed.scheme or parsed.netloc:
                continue
            path_part = unquote(parsed.path)
            destination = (source.parent / path_part).resolve() if path_part else source.resolve()
            target_rel = destination.relative_to(root.resolve()).as_posix() if destination.is_relative_to(root.resolve()) else ""
            if target_rel and rel in INDEXES.values():
                for directory, index in INDEXES.items():
                    if rel == index and target_rel.startswith(directory + "/"):
                        incoming[directory].add(target_rel)
            if not destination.exists():
                errors.append(f"{rel}:{number}: missing file {path_part or rel}")
            elif parsed.fragment:
                if destination not in known or destination.suffix.lower() != ".md":
                    continue
                if unquote(parsed.fragment) not in headings(destination):
                    errors.append(f"{rel}:{number}: missing heading #{unquote(parsed.fragment)} in {target_rel}")
    for directory, index in INDEXES.items():
        pages = {p.relative_to(root).as_posix() for p in files if p.relative_to(root).as_posix().startswith(directory + "/")}
        for page in sorted(pages - incoming[directory]):
            errors.append(f"{index}: missing incoming link to {page}")
    return errors


def main() -> int:
    """Run the repository documentation checks."""
    root = Path.cwd()
    try:
        errors = check(root)
    except (OSError, subprocess.CalledProcessError) as exc:
        print(f"check_docs: {exc}", file=sys.stderr)
        return 2
    if errors:
        print("\n".join(errors))
        return 1
    print("Markdown links and index coverage are valid.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
