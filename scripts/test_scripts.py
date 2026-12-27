#!/usr/bin/env python3
"""Unit tests for scripts/release_notes.py and scripts/sync_wiki.py."""

from __future__ import annotations

import http.server
import json
import os
import sys
import tempfile
import threading
import unittest

sys.path.insert(0, os.path.dirname(__file__))

import release_notes as rn
import sync_wiki as sw


class TestReleaseNotes(unittest.TestCase):
    def test_extract_added_go_symbols(self) -> None:
        diff = "\n".join(
            [
                "diff --git a/channel.go b/channel.go",
                "+++ b/channel.go",
                "+const ChannelFlagObfuscated ChannelFlags = 1 << 17",
                "+type ChannelPinsPage struct {",
                "+func (f ChannelFlags) IsObfuscated() bool {",
                "+func IsChannelObfuscated(ch Channel) bool {",
                "+func unexportedHelper() {}",
            ]
        )
        self.assertEqual(
            rn.extract_added_go_symbols(diff),
            [
                "ChannelFlagObfuscated",
                "ChannelPinsPage",
                "IsObfuscated",
                "IsChannelObfuscated",
            ],
        )

    def test_deterministic_notes_groups_and_cleans_commits(self) -> None:
        commits = [
            rn.CommitInfo("1111111", "feat(channel): add ChannelFlagObfuscated and IsChannelObfuscated"),
            rn.CommitInfo("2222222", "fix(cache): avoid nil panic on deleted member"),
            rn.CommitInfo("3333333", "refactor(dispatcher): remove automatic recover() from event handlers"),
            rn.CommitInfo(
                "4444444",
                "feat(rest)!: paginate pins endpoint",
                body="BREAKING CHANGE: FetchPinnedMessages now queries /channels/{id}/messages/pins",
            ),
            rn.CommitInfo("5555555", "docs(gateway): document handler recovery pattern"),
            rn.CommitInfo("6666666", "chore(examples): update examples for v1.2.0"),
        ]
        rendered = rn.format_deterministic_notes(commits)

        for expected in (
            "### Breaking Changes",
            "### Added",
            "### Changed",
            "### Fixed",
            "### Documentation",
            "### Maintenance",
            "`ChannelFlagObfuscated`",
            "`recover()`",
            "`v1.2.0`",
        ):
            self.assertIn(expected, rendered)
        self.assertNotIn("### Removed", rendered)
        self.assertNotIn("feat(channel):", rendered)

    def test_github_models_generation_and_fallback(self) -> None:
        captured: dict[str, object] = {}

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_POST(self) -> None:  # noqa: N802
                length = int(self.headers.get("Content-Length", "0"))
                captured["payload"] = json.loads(self.rfile.read(length).decode("utf-8"))
                captured["auth"] = self.headers.get("Authorization")
                response = {
                    "choices": [
                        {
                            "message": {
                                "content": (
                                    "```markdown\n"
                                    "### Added\n"
                                    "- Added `ChannelFlagObfuscated` helper.\n"
                                    "```"
                                )
                            }
                        }
                    ]
                }
                raw = json.dumps(response).encode("utf-8")
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

            def log_message(self, format: str, *args: object) -> None:
                return

        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            url = f"http://127.0.0.1:{server.server_port}/chat/completions"
            notes = rn.generate_with_github_models(
                tag="v1.2.0",
                prev_tag="v1.1.1",
                commits=[rn.CommitInfo("abc1234", "feat(channel): add obfuscation helpers")],
                diff_context="### Diff Stat\n channel.go | 45 ++",
                token="test-token",
                api_url=url,
            )
            self.assertEqual(notes, "### Added\n- Added `ChannelFlagObfuscated` helper.\n")
            self.assertEqual(captured["auth"], "Bearer test-token")

            repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
            fallback_notes, mode = rn.build_release_notes(
                tag="v1.2.0",
                prev_tag="v1.1.1",
                token="test-token",
                cwd=repo_root,
                api_url="http://127.0.0.1:1/unreachable",
            )
            self.assertEqual(mode, "deterministic")
            self.assertIn("### Added", fallback_notes)
            self.assertIn("### Changed", fallback_notes)
            self.assertNotIn("feat(channel):", fallback_notes)
        finally:
            server.shutdown()
            server.server_close()


class TestSyncWiki(unittest.TestCase):
    def test_scan_and_sidebar(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            sec_dir = os.path.join(tmpdir, "getting-started")
            os.makedirs(sec_dir)
            with open(os.path.join(tmpdir, "_index.md"), "w", encoding="utf-8") as fh:
                fh.write("---\ntitle: \"Home\"\n---\n# Welcome\n")
            with open(os.path.join(sec_dir, "_index.md"), "w", encoding="utf-8") as fh:
                fh.write("---\ntitle: \"Getting Started\"\nweight: 1\n---\nIntro\n")
            with open(os.path.join(sec_dir, "client-options.md"), "w", encoding="utf-8") as fh:
                fh.write("---\ntitle: \"Client Options\"\nweight: 2\n---\nBody\n")

            pages, sections = sw.scan_content(tmpdir)
            self.assertEqual(sections, ["Getting Started"])
            self.assertEqual([p.wiki_name for p in pages], ["Home", "getting-started", "Client-Options"])

            sidebar = sw.generate_sidebar(pages, sections)
            self.assertIn("### [Overview](Home)", sidebar)
            self.assertIn("### Getting Started\n- [Client Options](Client-Options)", sidebar)


if __name__ == "__main__":
    unittest.main()
