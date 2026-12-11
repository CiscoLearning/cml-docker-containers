#!/usr/bin/env python3
"""Synchronize and verify service schema copies."""

from __future__ import annotations

import argparse
import difflib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CONTENT_INDENT = "          "


def paths(service: str):
    return (ROOT / f"containers/{service}-ng/schema.json",
            ROOT / f"tools/service-provisioner/internal/schema/{service}.json",
            ROOT / f"containers/{service}-ng/node-definition")


def node_schema(text: str, node_definition: Path) -> str:
    start_marker = "      - name: schema.json\n        editable: false\n        content: |\n"
    end_marker = "      - name: provision.json\n"
    try:
        start = text.index(start_marker) + len(start_marker)
        end = text.index(end_marker, start)
    except ValueError as exc:
        raise SystemExit(f"cannot locate schema.json entry in {node_definition}") from exc
    lines = text[start:end].splitlines()
    if any(not line.startswith(CONTENT_INDENT) for line in lines if line.strip()):
        raise SystemExit("schema.json content has unexpected indentation")
    return "\n".join(line[len(CONTENT_INDENT) :] for line in lines).rstrip("\n") + "\n"


def synced_node_schema(canonical: str, text: str) -> str:
    start_marker = "      - name: schema.json\n        editable: false\n        content: |\n"
    end_marker = "      - name: provision.json\n"
    start = text.index(start_marker) + len(start_marker)
    end = text.index(end_marker, start)
    indented = "".join(f"{CONTENT_INDENT}{line}\n" for line in canonical.rstrip("\n").splitlines())
    return text[:start] + indented + text[end:]


def check(canonical: str, embed: str, node: str, canonical_path: Path, embed_path: Path, node_path: Path) -> bool:
    copies = {str(canonical_path): canonical, str(embed_path): embed, str(node_path): node_schema(node, node_path)}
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
    parser.add_argument("service", nargs="?", default="dnsmasq")
    args = parser.parse_args()
    canonical_path, embed_path, node_path = paths(args.service)
    canonical = canonical_path.read_text()
    embed = embed_path.read_text()
    node = node_path.read_text()
    if args.action == "sync":
        embed_path.write_text(canonical)
        node_path.write_text(synced_node_schema(canonical, node))
        return 0
    return 0 if check(canonical, embed, node, canonical_path, embed_path, node_path) else 1


if __name__ == "__main__":
    raise SystemExit(main())
