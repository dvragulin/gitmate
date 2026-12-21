"""Check the English documentation index and optionally validate config examples."""

import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path


def check_examples(binary, examples):
    with tempfile.TemporaryDirectory() as temp:
        home = Path(temp).resolve()
        config = home / "gitmate" / "config.yaml"
        config.parent.mkdir()
        env = dict(os.environ, HOME=str(home), XDG_CONFIG_HOME=str(home))
        for name, yaml in examples:
            config.write_text(yaml, encoding="utf-8")
            result = subprocess.run([binary, "check-config"], env=env, capture_output=True)
            if result.returncode:
                raise SystemExit(f"Invalid GitMate configuration in {name}")
    print(f"Checked {len(examples)} configuration examples")


root = Path("docs/en")
index = root / "README.md"
navigation = index.read_text(encoding="utf-8")
examples = [
    (path, path.read_text(encoding="utf-8"))
    for path in [Path("configs/config.example.yaml"), *sorted(Path("examples").glob("*.yaml"))]
]
pages = sorted(root.rglob("*.md"))
for page in pages:
    body = page.read_text(encoding="utf-8")
    if page != index and f"({page.relative_to(root)})" not in navigation:
        raise SystemExit(f"Page missing from {index}: {page}")
    if len(re.findall(r"^# .+", body, re.MULTILINE)) != 1:
        raise SystemExit(f"Expected one page title in {page}")
    if len(re.findall(r"^```", body, re.MULTILINE)) % 2:
        raise SystemExit(f"Unclosed code block in {page}")
    for snippet in re.findall(r"^```yaml\n(.*?)^```", body, re.MULTILINE | re.DOTALL):
        # These blocks document separate TUI files, not config.yaml.
        if not snippet.startswith(("views:", "aliases:", "hotKeys:")):
            examples.append((page, snippet))
print(f"Checked navigation and Markdown structure for {len(pages)} pages")
if len(sys.argv) > 1:
    check_examples(sys.argv[1], examples)
