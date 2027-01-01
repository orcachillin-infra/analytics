#!/usr/bin/env python3
"""Insert `import analytics` at the top of every site block in sites/*.caddy.

Idempotent: a block whose first directive is already `import analytics`
is left alone. Files are backed up to <file>.bak when changed.

usage: ensure-analytics.py /path/to/caddy/config/sites
"""
import re
import shutil
import sys
from pathlib import Path

# top-level server blocks only: named snippets `(name) {` are imported
# into site blocks, so patching them redefines the snippet's matchers
# whenever a snippet is imported more than once.
BLOCK = re.compile(r"^[^(\s#].*\{\s*$")


def patch(path: Path) -> bool:
    lines = path.read_text().splitlines(keepends=True)
    out: list[str] = []
    changed = False
    i = 0
    while i < len(lines):
        out.append(lines[i])
        if BLOCK.match(lines[i].rstrip("\n")):
            # look at the next meaningful line
            j = i + 1
            while j < len(lines) and (not lines[j].strip() or lines[j].strip().startswith("#")):
                j += 1
            if j < len(lines) and lines[j].strip() == "import analytics":
                pass
            else:
                out.append("\timport analytics\n")
                changed = True
        i += 1
    if changed:
        shutil.copyfile(path, str(path) + ".bak")
        path.write_text("".join(out))
    return changed


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print(f"usage: {argv[0]} /path/to/caddy/config/sites", file=sys.stderr)
        return 2
    sites = Path(argv[1])
    snippet = sites.parent / "analytics.caddy"
    if not snippet.is_file():
        print(f"error: {snippet} not found - copy analytics/caddy/analytics.caddy "
              f"into the caddy config dir first", file=sys.stderr)
        return 1
    for path in sorted(sites.glob("*.caddy")):
        if patch(path):
            print(f"patched: {path} (backup: {path}.bak)")
        else:
            print(f"ok: {path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
