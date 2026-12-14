"""Compare two folders of generated CRDs with every description removed.

Usage: python3 compare.py <folder before> <folder after>

It loads each YAML file of both folders, deletes every key named
`description` at any depth, and compares what is left. It prints one line
for each file and exits 1 when a file differs in more than descriptions,
or when the two folders do not hold the same file names.
"""
import os
import sys

import yaml


def strip(node):
    if isinstance(node, dict):
        return {k: strip(v) for k, v in node.items() if k != "description"}
    if isinstance(node, list):
        return [strip(v) for v in node]
    return node


def load(path):
    with open(path, encoding="utf-8") as f:
        return [strip(d) for d in yaml.safe_load_all(f)]


def main():
    before, after = sys.argv[1], sys.argv[2]
    names_before = sorted(n for n in os.listdir(before) if n.endswith(".yaml"))
    names_after = sorted(n for n in os.listdir(after) if n.endswith(".yaml"))
    if names_before != names_after:
        print("DIFFERENT FILE NAMES", names_before, names_after)
        return 1
    rc = 0
    for name in names_before:
        same = load(os.path.join(before, name)) == load(os.path.join(after, name))
        print(("equal apart from descriptions: " if same else "DIFFERS in more than descriptions: ") + name)
        if not same:
            rc = 1
    return rc


if __name__ == "__main__":
    sys.exit(main())
