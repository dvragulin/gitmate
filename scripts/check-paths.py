"""Scan the working tree for machine-specific paths and private hosts."""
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

def check():
    files = subprocess.check_output(["git", "ls-files", "-co", "--exclude-standard", "-z"])
    failures = 0
    for name in files.split(b"\0"):
        if not name:
            continue
        path = Path(name.decode())
        if path.is_symlink() or not path.is_file():
            continue
        data = path.read_bytes()
        if b"\0" in data and path.suffix.lower() not in {".yaml", ".yml", ".md", ".go", ".txt", ".json"}:
            continue
        for rule, pattern in RULES.items():
            match = re.search(pattern, data, re.I)
            if match:
                failures += 1
                print(f"{path}:{data[:match.start()].count(bytes([10]))+1}: {rule}", file=sys.stderr)
    return int(bool(failures))

if __name__ == "__main__":
    sys.exit(check())
