#!/usr/bin/env python3
"""Generate structured Keep-a-Changelog release notes from git tag ranges."""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from dataclasses import dataclass, field

DEFAULT_API_URL = "https://models.github.ai/inference/chat/completions"
DEFAULT_MODEL = "openai/gpt-4o-mini"

SECTION_ORDER = (
    "Breaking Changes",
    "Added",
    "Changed",
    "Fixed",
    "Removed",
    "Documentation",
    "Maintenance",
)

TYPE_TO_SECTION = {
    "feat": "Added",
    "fix": "Fixed",
    "perf": "Changed",
    "refactor": "Changed",
    "style": "Changed",
    "revert": "Removed",
    "docs": "Documentation",
    "build": "Maintenance",
    "ci": "Maintenance",
    "chore": "Maintenance",
    "test": "Maintenance",
}

CONVENTIONAL_RE = re.compile(
    r"^(?P<type>[a-zA-Z]+)(?:\((?P<scope>[^)]+)\))?(?P<bang>!)?:\s*(?P<desc>.+)$"
)
BACKTICK_CANDIDATE_RE = re.compile(
    r"(?<!`)\b("
    r"v\d+\.\d+\.\d+(?:-[\w.]+)?"
    r"|[A-Z][a-zA-Z0-9]+(?:\.[A-Z][a-zA-Z0-9]+)+(?:\(\))?"
    r"|[A-Z][a-z]+[A-Z][A-Za-z0-9]*(?:\(\))?"
    r"|[a-z][A-Za-z0-9_]*\(\)"
    r"|[a-z]+_[a-z0-9_]+"
    r"|[a-z]+\.[a-z0-9_.-]+(?:/[\w.-]+)+"
    r")(?:\b|(?<=\)))(?!`)"
)


@dataclass
class CommitInfo:
    sha: str
    subject: str
    body: str = ""
    added_symbols: list[str] = field(default_factory=list)


def run_git(args: list[str], cwd: str | None = None) -> str:
    proc = subprocess.run(
        ["git", *args],
        cwd=cwd,
        check=True,
        capture_output=True,
        text=True,
    )
    return proc.stdout.strip()


def find_previous_tag(tag: str, cwd: str | None = None) -> str:
    try:
        return run_git(["describe", "--tags", "--abbrev=0", f"{tag}^"], cwd=cwd)
    except subprocess.CalledProcessError:
        return ""


def collect_commits(tag_range: str, cwd: str | None = None) -> list[CommitInfo]:
    fmt = "%h%x1f%s%x1f%b%x1e"
    try:
        raw = run_git(["log", tag_range, "--no-merges", f"--pretty=format:{fmt}"], cwd=cwd)
    except subprocess.CalledProcessError:
        return []

    commits: list[CommitInfo] = []
    for record in raw.split("\x1e"):
        record = record.strip()
        if not record:
            continue
        parts = record.split("\x1f", 2)
        sha = parts[0].strip()
        subject = parts[1].strip() if len(parts) > 1 else ""
        body = parts[2].strip() if len(parts) > 2 else ""
        if subject:
            commits.append(CommitInfo(sha=sha, subject=subject, body=body))
    return commits


def extract_added_go_symbols(diff_text: str, limit: int = 40) -> list[str]:
    symbols: list[str] = []
    seen: set[str] = set()
    pattern = re.compile(r"^\+(?:type|func(?:\s*\([^)]+\))?|const)\s+([A-Z][A-Za-z0-9_]+)")
    for line in diff_text.splitlines():
        if line.startswith(("+++", "---")):
            continue
        match = pattern.match(line)
        if not match:
            continue
        sym = match.group(1)
        if sym not in seen:
            seen.add(sym)
            symbols.append(sym)
            if len(symbols) >= limit:
                break
    return symbols


def collect_diff_context(tag_range: str, cwd: str | None = None, max_chars: int = 12000) -> str:
    sections: list[str] = []
    try:
        stat = run_git(["diff", "--stat", tag_range], cwd=cwd)
        if stat:
            sections.append("### Diff Stat\n" + stat)
    except subprocess.CalledProcessError:
        pass

    try:
        go_diff = run_git(
            ["diff", "--unified=0", tag_range, "--", "*.go", ":!*_test.go"],
            cwd=cwd,
        )
        added = extract_added_go_symbols(go_diff, limit=50)
        if added:
            sections.append("### Exported Go Declarations Added/Modified\n" + ", ".join(added))

        snippets: list[str] = []
        current_file = ""
        for line in go_diff.splitlines():
            if line.startswith("diff --git "):
                current_file = line.split(" b/")[-1]
                if not current_file.endswith(".go"):
                    current_file = ""
            elif line.startswith(("+func ", "+type ", "+const ")) and current_file:
                snippets.append(f"[{current_file}] {line[1:].rstrip(' {')}")
        if snippets:
            sections.append("### Go API Signatures\n" + "\n".join(snippets[:60]))
    except subprocess.CalledProcessError:
        pass

    text = "\n\n".join(sections)
    if len(text) > max_chars:
        return text[:max_chars] + "\n... (truncated)"
    return text


def build_llm_messages(
    tag: str,
    prev_tag: str,
    commits: list[CommitInfo],
    diff_context: str,
) -> list[dict[str, str]]:
    commit_lines: list[str] = []
    for c in commits:
        entry = f"- {c.sha} {c.subject}"
        if c.body:
            indented_body = "\n".join(f"  {ln}" for ln in c.body.splitlines() if ln.strip())
            entry += f"\n{indented_body}"
        commit_lines.append(entry)

    range_label = f"{prev_tag}..{tag}" if prev_tag else tag
    system_prompt = (
        "You write concise, publication-grade GitHub Release notes in Keep a Changelog Markdown.\n"
        "Output rules:\n"
        "- Use only relevant `###` sections in this order: `### Breaking Changes`, `### Added`, "
        "`### Changed`, `### Fixed`, `### Removed`, `### Documentation`, `### Maintenance`.\n"
        "- Omit empty sections and do not output a top-level `#` title.\n"
        "- Never copy raw conventional commit prefixes like `feat(scope):` or commit SHAs.\n"
        "- Synthesize concrete, user-facing bullets explaining what changed using the exact "
        "symbol, option, endpoint, and dependency names provided in the input.\n"
        "- Wrap Go identifiers, endpoints, CLI flags, package paths, and semver versions in backticks.\n"
        "- Merge minor related chore/example/dependency sync items into concise bullets.\n"
        "- End each bullet with a period. Do not invent any symbol, benchmark, or detail not present in the input."
    )
    user_prompt = (
        f"Generate release notes for Wumpkit {tag} covering commit range `{range_label}`.\n\n"
        f"### Commits\n{chr(10).join(commit_lines)}\n\n"
        f"{diff_context}"
    )
    return [
        {"role": "system", "content": system_prompt},
        {"role": "user", "content": user_prompt},
    ]


def validate_generated_notes(notes: str) -> str:
    cleaned = notes.strip()
    if cleaned.startswith("```"):
        lines = cleaned.splitlines()
        if len(lines) >= 2 and lines[-1].strip() == "```":
            cleaned = "\n".join(lines[1:-1]).strip()
    if not cleaned or "### " not in cleaned:
        raise ValueError("generated release notes missing structured markdown headings")
    return cleaned + "\n"


def generate_with_github_models(
    tag: str,
    prev_tag: str,
    commits: list[CommitInfo],
    diff_context: str,
    token: str,
    api_url: str = DEFAULT_API_URL,
    model: str = DEFAULT_MODEL,
) -> str:
    payload = {
        "model": model,
        "messages": build_llm_messages(tag, prev_tag, commits, diff_context),
        "temperature": 0.2,
        "max_tokens": 1200,
    }
    req = urllib.request.Request(
        api_url,
        data=json.dumps(payload).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
            "Accept": "application/json",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=30) as resp:
        body = json.loads(resp.read().decode("utf-8"))
    content = body["choices"][0]["message"]["content"]
    return validate_generated_notes(content)


def format_bullet_text(text: str, scope: str = "") -> str:
    text = text.strip()
    if not text:
        return ""
    text = text[0].upper() + text[1:]
    text = BACKTICK_CANDIDATE_RE.sub(r"`\1`", text)
    if not text.endswith((".", "!", "?")):
        text += "."
    if scope:
        clean_scope = scope.strip().replace("-", " ").title()
        return f"**{clean_scope}:** {text}"
    return text


def format_deterministic_notes(commits: list[CommitInfo]) -> str:
    buckets: dict[str, list[str]] = {sec: [] for sec in SECTION_ORDER}

    for commit in commits:
        subject = commit.subject
        body_lines = [ln.strip() for ln in commit.body.splitlines() if ln.strip()]

        breaking_lines = [ln for ln in body_lines if ln.upper().startswith("BREAKING CHANGE:")]
        match = CONVENTIONAL_RE.match(subject)
        if match:
            ctype = match.group("type").lower()
            scope = match.group("scope") or ""
            is_bang = bool(match.group("bang"))
            desc = match.group("desc").strip()
            section = TYPE_TO_SECTION.get(ctype, "Maintenance")
            bullet = format_bullet_text(desc, scope)
            if bullet:
                buckets[section].append(bullet)
            if is_bang and bullet:
                buckets["Breaking Changes"].append(bullet)
        else:
            bullet = format_bullet_text(subject)
            if bullet:
                buckets["Maintenance"].append(bullet)

        for bline in breaking_lines:
            detail = bline.split(":", 1)[1].strip()
            if detail:
                buckets["Breaking Changes"].append(format_bullet_text(detail))

    rendered_sections: list[str] = []
    for section in SECTION_ORDER:
        items = buckets[section]
        if not items:
            continue
        lines = [f"### {section}"]
        lines.extend(f"- {item}" for item in items)
        rendered_sections.append("\n".join(lines))

    if not rendered_sections:
        return "### Maintenance\n- Release maintenance and internal updates.\n"
    return "\n\n".join(rendered_sections) + "\n"


def build_release_notes(
    tag: str,
    token: str = "",
    prev_tag: str = "",
    cwd: str | None = None,
    api_url: str = DEFAULT_API_URL,
    model: str = DEFAULT_MODEL,
) -> tuple[str, str]:
    resolved_prev = prev_tag or find_previous_tag(tag, cwd=cwd)
    tag_range = f"{resolved_prev}..{tag}" if resolved_prev else tag
    commits = collect_commits(tag_range, cwd=cwd)
    diff_context = collect_diff_context(tag_range, cwd=cwd)

    if token and commits:
        try:
            notes = generate_with_github_models(
                tag=tag,
                prev_tag=resolved_prev,
                commits=commits,
                diff_context=diff_context,
                token=token,
                api_url=api_url,
                model=model,
            )
            return notes, "github-models"
        except (urllib.error.URLError, TimeoutError, KeyError, IndexError, ValueError) as exc:
            print(
                f"GitHub Models generation unavailable ({exc}); using deterministic formatter",
                file=sys.stderr,
            )

    return format_deterministic_notes(commits), "deterministic"


def main() -> int:
    parser = argparse.ArgumentParser(description="Build GitHub release notes from tag commits.")
    parser.add_argument("--tag", default=os.environ.get("RELEASE_TAG", ""), help="Release tag name")
    parser.add_argument("--prev-tag", default=os.environ.get("PREV_TAG", ""), help="Previous tag")
    parser.add_argument("--output", default="release_notes.md", help="Output markdown path")
    args = parser.parse_args()

    if not args.tag:
        print("error: --tag or RELEASE_TAG is required", file=sys.stderr)
        return 1

    token = os.environ.get("GITHUB_TOKEN", "")
    api_url = os.environ.get("GITHUB_MODELS_URL", DEFAULT_API_URL)
    model = os.environ.get("RELEASE_MODEL", DEFAULT_MODEL)

    notes, source = build_release_notes(
        tag=args.tag,
        token=token,
        prev_tag=args.prev_tag,
        api_url=api_url,
        model=model,
    )
    with open(args.output, "w", encoding="utf-8") as fh:
        fh.write(notes)

    print(f"Generated {args.output} using {source} generator", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
