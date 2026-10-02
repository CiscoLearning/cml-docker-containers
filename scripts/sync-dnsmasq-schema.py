#!/usr/bin/env python3
"""Synchronize and verify dnsmasq's three schema copies."""

from __future__ import annotations

import argparse
import difflib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CANONICAL = ROOT / "containers/dnsmasq/schema.json"
EMBED = ROOT / "tools/service-provisioner/internal/schema/dnsmasq.json"
NODE_DEFINITION = ROOT / "containers/dnsmasq/node-definition"
START = "      - name: schema.json\n        editable: false\n        content: |\n"
END = "      - name: provision.json\n"
CONTENT_INDENT = "          "


def node_schema(text: str) -> str:
    try:
        start = text.index(START) + len(START)
        end = text.index(END, start)
    except ValueError as exc:
        raise SystemExit(f"cannot locate schema.json entry in {NODE_DEFINITION}") from exc
    lines = text[start:end].splitlines()
    if any(not line.startswith(CONTENT_INDENT) for line in lines if line.strip()):
        raise SystemExit("schema.json content has unexpected indentation")
    return "\n".join(line[len(CONTENT_INDENT) :] for line in lines).rstrip("\n") + "\n"


def synced_node_schema(canonical: str, text: str) -> str:
    start = text.index(START) + len(START)
    end = text.index(END, start)
    indented = "".join(f"{CONTENT_INDENT}{line}\n" for line in canonical.rstrip("\n").splitlines())
    return text[:start] + indented + text[end:]


def check(canonical: str, embed: str, node: str) -> bool:
    copies = {str(CANONICAL): canonical, str(EMBED): embed, str(NODE_DEFINITION): node_schema(node)}
    first_name, first = next(iter(copies.items()))
    for name, value in copies.items():
        if value != first:
            print(f"schema drift: {first_name} != {name}")
            for line in difflib.unified_diff(first.splitlines(), value.splitlines(), fromfile=first_name, tofile=name, lineterm=""):
                print(line)
            return False
    return True


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("sync", "check"))
    args = parser.parse_args()
    canonical = CANONICAL.read_text()
    embed = EMBED.read_text()
    node = NODE_DEFINITION.read_text()
    if args.action == "sync":
        EMBED.write_text(canonical)
        NODE_DEFINITION.write_text(synced_node_schema(canonical, node))
        return 0
    return 0 if check(canonical, embed, node) else 1


if __name__ == "__main__":
    raise SystemExit(main())
