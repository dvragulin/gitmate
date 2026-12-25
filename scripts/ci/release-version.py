"""Plan a stable GitMate tag, then recheck it before pushing the tested commit."""

import os
import re
import subprocess
import sys

NUMBER = r"(0|[1-9][0-9]*)"
STABLE = re.compile(rf"v{NUMBER}\.{NUMBER}\.{NUMBER}")


def git(*args):
    return subprocess.check_output(["git", *args], text=True).rstrip("\n")


def version(tag):
    match = STABLE.fullmatch(tag)
    if not match:
        raise ValueError("Expected a stable version such as 0.2.0 or v0.2.0")
    return tuple(map(int, match.groups()))


def requested_tag(value):
    tag = value.strip()
    if not tag.startswith("v"):
        tag = "v" + tag
    version(tag)
    return tag


def from_push(before):
    message = git("log", "-1", "--format=%B")
    author = git("log", "-1", "--format=%an")
    if os.environ.get("GITHUB_ACTOR", "").endswith("[bot]") or author == "github-actions[bot]":
        return None
    if "[skip release]" in message.lower():
        return None
    overrides = re.findall(r"^Release-As[ \t]*:(.*)$", message, re.I | re.M)
    if len(overrides) > 1:
        raise ValueError("Only one Release-As line is allowed on the pushed commit")
    if overrides:
        return requested_tag(overrides[0])

    # Inspect the whole push, including code followed by a documentation commit.
    if before and before.strip("0") and subprocess.run(
        ["git", "cat-file", "-e", before + "^{commit}"], stderr=subprocess.DEVNULL,
    ).returncode:
        # A force push can leave the old tip unreachable even with fetch-depth: 0.
        # HEAD^ alone would miss code changes followed by a docs-only commit.
        tags = git("tag", "--merged", "HEAD", "--list", "v*").splitlines()
        before = max((t for t in tags if STABLE.fullmatch(t)), key=version, default=None)
        if before and git("rev-parse", before + "^{commit}") == git("rev-parse", "HEAD"):
            return "patch"  # Let plan() validate and reuse this tag on retry.
        print("::warning::Previous push tip unavailable. Comparing with "
              + (before or "the empty tree") + ".")
    if before and before.strip("0"):
        paths = git("diff", "--no-renames", "--name-only", "-z", before, "HEAD", "--")
    else:
        paths = git("ls-tree", "-r", "--name-only", "-z", "HEAD")
    if not any(p and not p.startswith(("docs/", ".media/")) and not p.endswith(".md")
               and p != "Casks/gitmate.rb" for p in paths.split("\0")):
        return None
    return "patch"


def plan():
    ref = os.environ["GITHUB_REF"]
    event = os.environ["GITHUB_EVENT_NAME"]
    if event == "workflow_dispatch":
        if ref != "refs/heads/master":
            raise ValueError("Run Release from master")
        requested = requested_tag(os.environ["REQUESTED_VERSION"])
    elif event == "push" and ref == "refs/heads/master":
        requested = from_push(os.environ.get("BASE"))
        if requested is None:
            return ""
    elif event == "push" and ref.startswith("refs/tags/"):
        requested = ref.removeprefix("refs/tags/")
        version(requested)
        if git("rev-parse", ref + "^{commit}") != git("rev-parse", "HEAD"):
            raise ValueError("The pushed tag does not match the checkout")
    else:
        raise ValueError("Unexpected release trigger")

    # The runner has the full history, including annotated and lightweight tags.
    subprocess.run(["git", "merge-base", "--is-ancestor", "HEAD", "origin/master"], check=True)
    tags = [t for t in git("tag", "--list", "v*").splitlines() if STABLE.fullmatch(t)]
    latest = max(tags, key=version, default=None)
    here = [t for t in git("tag", "--points-at", "HEAD").splitlines() if STABLE.fullmatch(t)]
    if here:
        if here != [latest] or requested not in ("patch", latest):
            raise ValueError("This commit already has a different or superseded release tag")
        return latest  # Retry the same release, including a failed draft or tap update.

    if latest:
        # Never turn a rerun of an old push into a new release of older code.
        subprocess.run(["git", "merge-base", "--is-ancestor", latest, "HEAD"], check=True)
    if requested == "patch":
        major, minor, patch = version(latest) if latest else (0, 0, 0)
        return f"v{major}.{minor}.{patch + 1}"
    if latest and version(requested) <= version(latest):
        raise ValueError(f"Release version must be newer than {latest}")
    return requested


def main():
    tag = plan()
    if sys.argv[1:] == ["--push"]:
        if not tag or tag != os.environ["RELEASE_TAG"]:
            raise ValueError("The release plan changed during CI. Run the workflow again.")
        if not git("tag", "--list", tag):
            git("tag", "--no-sign", tag, "HEAD")
            git("push", "origin", f"refs/tags/{tag}")
        return
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        print(f"tag={tag}", file=out)
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        print(f"Planned release: **{tag}**" if tag else "CI only. No release requested.", file=summary)


if __name__ == "__main__":
    try:
        main()
    except ValueError as exc:
        sys.exit(str(exc))
