"""Scan the working tree for machine-specific paths and private hosts."""
import itertools
import re
import subprocess
import sys
from pathlib import Path

RULES = {
    "personal path": rb"(?:(?:(?<![\w/])|(?<=file://))/(?:Users|home|Volumes|var/folders|private/var/folders)/[\w.-]+/|[A-Z]:[\\/]+Users[\\/]+[\w.-]+)",
    "internal host": rb"(?<![\w.])(?:[a-z0-9-]+\.){1,}(?:internal|corp|intranet|lan|localdomain)(?=[\s/:\"\x27,)]|$)",
    "private URL": rb"(?:https?://|ssh://|git@)[\w.-]+\.(?:private|local|home\.arpa)\b",
    "private IP": rb"\b(?:10\.\d+|192\.168|172\.(?:1[6-9]|2\d|3[01]))\.\d+\.\d+\b",
    "credential": rb"""(?im)^\s*(?:password|passwd|api[_-]?key|access[_-]?token|client[_-]?secret)\s*[:=]\s*['"]?[a-z0-9_+./=-]{6,}""",
}

# Two immutable, pre-CI test blobs use a synthetic macOS home directory.
# Always enforce every rule on the working tree and on new revisions.
HISTORICAL_FIXTURES = {
    "094a581b15fb26335268948bfb170a3b791beb20",
    "3c69ab436cbb9a82fea71beb19a92b97ea873dba",
}


def history():
    # Visit each distinct blob once. Never print historical content.
    objects = subprocess.check_output(["git", "rev-list", "--objects", "--no-object-names", "HEAD"])
    info = subprocess.check_output(["git", "cat-file", "--batch-check"], input=objects)
    blobs = [line.split()[0] for line in info.splitlines() if line.split()[1] == b"blob"]
    with subprocess.Popen(["git", "cat-file", "--batch"], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        for oid in blobs:
            proc.stdin.write(oid + b"\n")
            proc.stdin.flush()
            size = int(proc.stdout.readline().split()[2])
            data = proc.stdout.read(size)
            if proc.stdout.read(1) != b"\n":
                raise RuntimeError("truncated git object")
            if b"\0" not in data:
                yield oid.decode(), data
        proc.stdin.close()
        if proc.wait():
            raise RuntimeError("git cat-file failed")


def working_tree():
    files = subprocess.check_output(["git", "ls-files", "-co", "--exclude-standard", "-z"])
    for name in files.split(b"\0"):
        if not name:
            continue
        path = Path(name.decode())
        if path.is_symlink() or not path.is_file():
            continue
        data = path.read_bytes()
        if b"\0" in data and path.suffix.lower() not in {".yaml", ".yml", ".md", ".go", ".txt", ".json"}:
            continue
        yield path, data


def check():
    failures = 0
    sources = [working_tree()]
    if "--history" in sys.argv:
        sources.append(history())
    for path, data in itertools.chain.from_iterable(sources):
        for rule, pattern in RULES.items():
            if rule == "personal path" and path in HISTORICAL_FIXTURES:
                continue
            match = re.search(pattern, data, re.I)
            if match:
                failures += 1
                print(f"{path}:{data[:match.start()].count(bytes([10]))+1}: {rule}", file=sys.stderr)
    return int(bool(failures))

if __name__ == "__main__":
    sys.exit(check())
