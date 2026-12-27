#!/usr/bin/env python3
"""Sync Hugo markdown documentation into a flat GitHub Wiki structure."""

from __future__ import annotations

import argparse
import os
import re
import sys
from dataclasses import dataclass

FRONTMATTER_RE = re.compile(r"^---\r?\n(.*?)\r?\n---\r?\n?", re.DOTALL)
TITLE_RE = re.compile(r'^title:\s*["\']?(.*?)["\']?$', re.MULTILINE)
WEIGHT_RE = re.compile(r"^weight:\s*(\d+)$", re.MULTILINE)


@dataclass
class Page:
    title: str
    section: str
    weight: int
    rel_path: str
    wiki_name: str
    content: str


def to_title(s: str) -> str:
    words = s.split()
    return " ".join(w[0].upper() + w[1:] if w else "" for w in words)


def clean_section_name(dir_rel: str) -> str:
    first = dir_rel.split(os.sep)[0]
    return to_title(first.replace("-", " "))


def to_wiki_name(file_name: str, section: str) -> str:
    if file_name == "_index.md":
        if section == "":
            return "Home"
        return section.replace(" ", "-")
    name = file_name.removesuffix(".md").replace("-", " ")
    return to_title(name).replace(" ", "-")


def parse_markdown(raw: str, file_name: str) -> tuple[str, str, int]:
    title = file_name.removesuffix(".md")
    weight = 99
    cleaned = raw

    match = FRONTMATTER_RE.match(raw)
    if match:
        fm = match.group(1)
        cleaned = raw[match.end() :]

        tm = TITLE_RE.search(fm)
        if tm:
            title = tm.group(1).strip("\"'")

        wm = WEIGHT_RE.search(fm)
        if wm:
            weight = int(wm.group(1))

    return cleaned, title, weight


def scan_content(root: str) -> tuple[list[Page], list[str]]:
    pages: list[Page] = []
    sections_set: set[str] = set()
    section_weights: dict[str, int] = {}
    section_titles: dict[str, str] = {}

    for dirpath, dirnames, filenames in os.walk(root):
        dirnames.sort()
        for file_name in sorted(filenames):
            if not file_name.endswith(".md"):
                continue
            path = os.path.join(dirpath, file_name)
            with open(path, encoding="utf-8") as fh:
                raw = fh.read()

            rel = os.path.relpath(path, root)
            clean_content, title, weight = parse_markdown(raw, file_name)

            section = ""
            dir_rel = os.path.dirname(rel)
            if dir_rel not in ("", "."):
                section = dir_rel
                sections_set.add(section)
                if file_name == "_index.md":
                    section_weights[section] = weight
                    if title not in ("", "_index"):
                        section_titles[section] = title

            wiki_name = to_wiki_name(file_name, section)
            pages.append(
                Page(
                    title=title,
                    section=section,
                    weight=weight,
                    rel_path=rel,
                    wiki_name=wiki_name,
                    content=clean_content,
                )
            )

    sections = sorted(
        sections_set,
        key=lambda sec: (section_weights.get(sec, 99), sec),
    )

    final_sections: list[str] = []
    for sec in sections:
        display_title = section_titles.get(sec) or clean_section_name(sec)
        final_sections.append(display_title)
        for p in pages:
            if p.section == sec:
                p.section = display_title

    return pages, final_sections


def generate_sidebar(pages: list[Page], sections: list[str]) -> str:
    lines = ["### [Overview](Home)", ""]

    for sec in sections:
        lines.append(f"### {sec}")
        sec_pages = sorted(
            (p for p in pages if p.section == sec and not p.rel_path.endswith("_index.md")),
            key=lambda p: (p.weight, p.title),
        )
        for p in sec_pages:
            lines.append(f"- [{p.title}]({p.wiki_name})")
        lines.append("")

    return "\n".join(lines).strip() + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description="Sync Hugo docs to GitHub Wiki.")
    parser.add_argument("--content", default="docs/content", help="path to hugo content directory")
    parser.add_argument("--target", default="", help="path to cloned wiki git repository")
    parser.add_argument("--dry-run", action="store_true", help="dry run without writing files")
    args = parser.parse_args()

    if not args.target and not args.dry_run:
        print("error: target directory required (or use --dry-run)")
        return 1

    pages, sections = scan_content(args.content)
    sidebar_content = generate_sidebar(pages, sections)

    if args.dry_run:
        print(f"scanned {len(pages)} pages across {len(sections)} sections")
        print("\n--- generated _Sidebar.md ---")
        print(sidebar_content)
        return 0

    os.makedirs(args.target, exist_ok=True)
    for p in pages:
        dest_path = os.path.join(args.target, f"{p.wiki_name}.md")
        with open(dest_path, "w", encoding="utf-8") as fh:
            fh.write(p.content)
        print(f"synced: {p.rel_path} -> {p.wiki_name}.md")

    sidebar_path = os.path.join(args.target, "_Sidebar.md")
    with open(sidebar_path, "w", encoding="utf-8") as fh:
        fh.write(sidebar_content)
    print("synced: _Sidebar.md")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
