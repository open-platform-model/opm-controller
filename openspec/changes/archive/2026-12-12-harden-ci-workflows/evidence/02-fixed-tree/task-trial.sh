#!/usr/bin/env bash
# Trial on the throwaway copy: the three tasks from an included task file.
# Usage: task-trial.sh <copy of the tree> <folder that holds the zizmor binary>
set -uo pipefail
cd "$1" || exit 2
ZDIR=$2
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT

task --version
echo "== the scan task with the pinned scanner on PATH"
PATH="$ZDIR:$PATH" task workflows:scan >/dev/null 2>&1
echo "scan of the copy: exit $?"

echo "== the scan task with a scanner of another version on PATH"
mkdir "$T/fake"
printf '#!/bin/sh\necho "zizmor 0.0.1"\n' >"$T/fake/zizmor"
chmod +x "$T/fake/zizmor"
PATH="$T/fake:$PATH" task workflows:scan 2>&1 | tail -2
echo "exit ${PIPESTATUS[0]}"

echo "== the scan task on a fixture tree"
mkdir -p "$T/fx/.github/workflows"
printf 'name: ci\non: pull_request_target\npermissions: {}\njobs:\n  a:\n    runs-on: ubuntu-latest\n    permissions: {}\n    steps:\n      - run: echo ok\n' >"$T/fx/.github/workflows/other.yml"
mkdir -p .tasks/workflows-scan/testdata/x && cp -r "$T/fx/.github" .tasks/workflows-scan/testdata/x/
PATH="$ZDIR:$PATH" task workflows:scan DIR=.tasks/workflows-scan/testdata/x 2>&1 | grep -oE '^(error|warning|help)\[[a-z-]+\]' | sort -u
echo "exit ${PIPESTATUS[0]}"
rm -rf .tasks/workflows-scan

echo "== the install task with a stand-in for curl"
mkdir "$T/bin" "$T/src"
printf '#!/bin/sh\necho "zizmor 1.33.1"\n' >"$T/src/zizmor"
chmod +x "$T/src/zizmor"
tar -czf "$T/archive.tar.gz" -C "$T/src" zizmor
# The stand-in writes the prepared archive to the path after -o.
printf '#!/bin/sh\nwhile [ $# -gt 0 ]; do if [ "$1" = "-o" ]; then cp "%s" "$2"; exit 0; fi; shift; done\nexit 1\n' "$T/archive.tar.gz" >"$T/bin/curl"
chmod +x "$T/bin/curl"
sum=$(sha256sum "$T/archive.tar.gz" | cut -d' ' -f1)
PATH="$T/bin:$PATH" task workflows:scan:install DIR="$T/good" ZIZMOR_SHA256="$sum" >/dev/null 2>&1
echo "matching archive: exit $?; binary present: $([ -x "$T/good/zizmor" ] && echo yes || echo no)"
PATH="$T/bin:$PATH" task workflows:scan:install DIR="$T/bad" >/dev/null 2>&1
echo "archive that differs from the pin: exit $?; binary present: $([ -e "$T/bad/zizmor" ] && echo yes || echo no)"
