"""Exercise the release workflow against local Git repositories only."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("release-version.py").resolve()


class ReleaseVersionTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.env = dict(
            os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
            GIT_ALLOW_PROTOCOL="file", GITHUB_ACTOR="developer", GITHUB_EVENT_NAME="push",
            GITHUB_REF="refs/heads/master", GITHUB_OUTPUT=str(self.root / "output"),
            GITHUB_STEP_SUMMARY=str(self.root / "summary"),
        )
        self.git("init", "-q", "-b", "master")
        self.git("init", "-q", "--bare", "remote.git")
        self.git("remote", "add", "origin", str(self.root / "remote.git"))
        self.commit("First release")
        self.git("tag", "-a", "v0.1.9", "-m", "GitMate")
        self.git("tag", "v0.1.10")
        self.git("tag", "v2.0.0-rc.1")
        self.env["BASE"] = self.git("rev-parse", "HEAD")

    def git(self, *args):
        return subprocess.check_output(
            ["git", "-c", "user.name=Developer", "-c", "user.email=dev@example.org", *args],
            cwd=self.root, env=self.env, text=True,
        ).strip()

    def commit(self, message, filename="main.go"):
        if filename:
            path = self.root / filename
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(message)
            self.git("add", "--", filename)
        self.git("commit", "-qm", message, "--allow-empty")
        self.git("update-ref", "refs/remotes/origin/master", "HEAD")

    def check(self, expected, *, push=False):
        output = Path(self.env["GITHUB_OUTPUT"])
        output.write_text("")
        result = subprocess.run(
            [sys.executable, SCRIPT, *(["--push"] if push else [])],
            cwd=self.root, env=self.env, capture_output=True, text=True,
        )
        if expected is None:
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(output.read_text(), "")
        else:
            self.assertEqual(result.returncode, 0, result.stderr)
            if not push:
                self.assertEqual(output.read_text(), f"tag={expected}\n")

    def test_patch_and_retry(self):
        self.commit("Fix a bug")
        self.commit("Explain the fix", "README.md")
        self.check("v0.1.11")
        self.assertEqual(self.git("tag", "--points-at", "HEAD"), "")
        self.env["RELEASE_TAG"] = "v0.1.11"
        self.check("v0.1.11", push=True)
        self.check("v0.1.11")
        self.check("v0.1.11", push=True)
        self.assertEqual(self.git("ls-remote", "--tags", "origin").split(),
                         [self.git("rev-parse", "HEAD"), "refs/tags/v0.1.11"])
        self.commit("Next fix")
        self.check("v0.1.12")

    def test_unreachable_push_base(self):
        self.env["BASE"] = "f" * 40
        self.commit("Update tap", "Casks/gitmate.rb")
        self.commit("Update guide", "docs/guide.txt")
        self.check("")
        self.commit("Add catalog commands")
        self.commit("Document commands", "README.md")
        self.check("v0.1.11")
        self.env["RELEASE_TAG"] = "v0.1.11"
        self.check("v0.1.11", push=True)
        self.check("v0.1.11")
        self.check("v0.1.11", push=True)

    def test_unreachable_push_base_without_stable_tags(self):
        self.git("tag", "-d", "v0.1.9", "v0.1.10")
        self.env["BASE"] = "f" * 40
        self.check("v0.0.1")

    def test_override_on_tip(self):
        self.commit("Add workspaces\n\nRelease-As: 0.2.0")
        self.check("v0.2.0")
        self.git("tag", "-a", "v0.2.0", "-m", "GitMate")
        self.check("v0.2.0")
        self.commit("Another fix")
        self.check("v0.2.1")
        self.commit("Release\n\nRelease-As: v1.0.0", None)
        self.env["BASE"] = self.git("rev-parse", "HEAD^")
        self.check("v1.0.0")

    def test_skip(self):
        for path in ["docs/guide.txt", ".media/sample.png", "README.md", "Casks/gitmate.rb"]:
            self.commit("Update " + path, path)
            self.check("")
        self.commit("Internal refactor [skip release]")
        self.check("")
        self.commit("Automated update")
        self.env["GITHUB_ACTOR"] = "github-actions[bot]"
        self.check("")

    def test_invalid_override(self):
        for value in ["0.1.10", "0.1.8", "01.2.3", "1.0.0-alpha", "", "1.0.0\nRelease-As: 2.0.0"]:
            with self.subTest(value=value):
                self.commit("Release\n\nRelease-As: " + value)
                self.check(None)

    def test_manual(self):
        self.commit("Manual release")
        self.env.update(GITHUB_EVENT_NAME="workflow_dispatch", REQUESTED_VERSION="0.3.0")
        self.check("v0.3.0")
        self.env["GITHUB_REF"] = "refs/heads/topic"
        self.check(None)
        self.git("tag", "-a", "v0.3.0", "-m", "GitMate")
        self.env.update(GITHUB_EVENT_NAME="push", GITHUB_REF="refs/tags/v0.3.0")
        self.check("v0.3.0")
        self.env["GITHUB_REF"] = "refs/tags/v0.1.10"
        self.check(None)

    def test_recheck_before_push(self):
        self.commit("First fix")
        self.check("v0.1.11")
        self.env["RELEASE_TAG"] = "v0.1.11"
        self.git("tag", "v0.1.11", "HEAD^")
        self.check(None, push=True)
        self.assertEqual(self.git("ls-remote", "--tags", "origin"), "")
        self.git("update-ref", "refs/remotes/origin/master", "HEAD^")
        self.check(None)


if __name__ == "__main__":
    unittest.main()
