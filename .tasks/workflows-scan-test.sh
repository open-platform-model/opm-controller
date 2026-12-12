#!/usr/bin/env bash
# Scenario test of the workflow scan (task workflows:scan), the scanner
# install (task workflows:scan:install), the scanner config
# .github/zizmor.yml and the scanner steps of the Lint job.
#
# The scan cases run the task on the fixture trees under
# .tasks/workflows-scan/testdata/ (one tree for each case, each with its own
# .github/ folder), which the scan reads under the config of this repository.
# The install cases put a stand-in for curl on PATH that hands over a
# prepared archive. The file cases read the files with mikefarah yq.
#
# Offline. It needs the pinned zizmor on PATH. Prints one line for each case,
# "ok   <case>" or "FAIL <case>: <reason>", runs every case, and exits 1 when
# any case failed.
#
# Usage: bash .tasks/workflows-scan-test.sh
set -uo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$repo" || exit 2
fixtures=.tasks/workflows-scan/testdata
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Nothing from the caller's environment steers the tasks: Task reads an
# environment variable as a variable of the same name.
unset DIR ZIZMOR_VERSION ZIZMOR_SHA256

failed=0
count=0
ok() { echo "ok   $1"; }
# fail CASE REASON [OUTPUT]
fail() {
  echo "FAIL $1: $2"
  if [ -n "${3:-}" ]; then printf '%s\n' "$3" | tail -n 15 | sed 's/^/    /'; fi
  failed=$((failed + 1))
}

# plain: the output without color codes, so that a case reads plain text.
plain() { sed 's/\x1b\[[0-9;]*[A-Za-z]//g'; }

# scan_refused CASE AUDIT FILE: task workflows:scan on the fixture tree CASE
# fails, and its output names the audit in square brackets and FILE (a path
# inside the tree).
scan_refused() {
  local name=$1 audit=$2 file=$3 out rc=0
  count=$((count + 1))
  out=$(task workflows:scan DIR="$fixtures/$name" 2>&1) || rc=$?
  out=$(printf '%s\n' "$out" | plain)
  if [ "$rc" -eq 0 ]; then fail "$name" "exit 0, want a failure" "$out"; return; fi
  if ! grep -Fq -- "[$audit]" <<<"$out"; then fail "$name" "exit $rc, output lacks [$audit]" "$out"; return; fi
  if ! grep -Fq -- "$name/$file" <<<"$out"; then fail "$name" "output lacks $file" "$out"; return; fi
  ok "$name"
}

# scan_accepted CASE: task workflows:scan on the fixture tree CASE passes.
scan_accepted() {
  local name=$1 out rc=0
  count=$((count + 1))
  out=$(task workflows:scan DIR="$fixtures/$name" 2>&1) || rc=$?
  out=$(printf '%s\n' "$out" | plain)
  if [ "$rc" -ne 0 ]; then fail "$name" "exit $rc, want 0" "$out"; return; fi
  ok "$name"
}

# The rules of the scanner refuse each unsafe form.
scan_refused tag-pinned-action unpinned-uses .github/workflows/tag-pinned.yml
scan_refused dangerous-trigger dangerous-triggers .github/workflows/pr-target.yml
scan_refused dependabot-no-cooldown dependabot-cooldown .github/dependabot.yml
scan_refused stored-credential artipacked .github/workflows/stored-credential.yml
scan_refused app-token-no-permission github-app .github/workflows/app-token.yml
scan_refused expression-in-script template-injection .github/workflows/script-text.yml

# The two exceptions of the config hold.
scan_accepted docs-kit-tag
scan_accepted cascade-gates-trigger

# scan_other_version CASE VERSION: with a scanner on PATH that reports
# VERSION, task workflows:scan fails before it scans, and its message names
# the install task. The stand-in records every call other than the version
# question, and passes it.
scan_other_version() {
  local name=$1 version=$2 bin=$work/$1 out rc=0
  count=$((count + 1))
  mkdir -p "$bin"
  cat >"$bin/zizmor" <<STUB
#!/bin/sh
case "\$1" in --version|-V) echo "zizmor $version"; exit 0 ;; esac
echo "\$*" >>"$bin/scans"
exit 0
STUB
  chmod +x "$bin/zizmor"
  out=$(PATH="$bin:$PATH" task workflows:scan 2>&1) || rc=$?
  out=$(printf '%s\n' "$out" | plain)
  if [ "$rc" -eq 0 ]; then fail "$name" "exit 0, want a failure" "$out"; return; fi
  if [ -e "$bin/scans" ]; then fail "$name" "the scanner was run: $(cat "$bin/scans")" "$out"; return; fi
  if ! grep -Fq -- "task workflows:scan:install" <<<"$out"; then
    fail "$name" "exit $rc, message lacks 'task workflows:scan:install'" "$out"; return
  fi
  ok "$name"
}

scan_other_version other-scanner-version 1.32.0
# A version that starts with the pinned one is still another version.
scan_other_version other-scanner-version-same-prefix 1.33.10

# The install. The stand-in for curl logs its call and hands over the
# prepared archive: to the file after -o or --output, else to stdout. The
# archive holds the binary at its root, as the release archive does.
mkdir -p "$work/curl-bin" "$work/archive-src"
printf '#!/bin/sh\necho "zizmor from the prepared archive"\n' >"$work/archive-src/zizmor"
chmod +x "$work/archive-src/zizmor"
tar -czf "$work/archive.tar.gz" -C "$work/archive-src" zizmor
archive_sha256=$(sha256sum "$work/archive.tar.gz" | cut -d' ' -f1)
cat >"$work/curl-bin/curl" <<STUB
#!/bin/sh
echo "\$*" >>"$work/curl.log"
while [ \$# -gt 0 ]; do
  case "\$1" in -o|--output) cp "$work/archive.tar.gz" "\$2"; exit 0 ;; esac
  shift
done
cat "$work/archive.tar.gz"
STUB
chmod +x "$work/curl-bin/curl"

# An archive whose sha256 equals the pin (the pin given for this call, as a
# value of ZIZMOR_SHA256 on the command line) leaves its binary in DIR.
count=$((count + 1))
rm -f "$work/curl.log"
rc=0
out=$(PATH="$work/curl-bin:$PATH" task workflows:scan:install DIR="$work/good" ZIZMOR_SHA256="$archive_sha256" 2>&1) || rc=$?
if [ "$rc" -ne 0 ]; then
  fail archive-matches-pin "exit $rc, want 0" "$out"
elif [ ! -x "$work/good/zizmor" ]; then
  fail archive-matches-pin "DIR holds no executable zizmor" "$out"
elif ! cmp -s "$work/archive-src/zizmor" "$work/good/zizmor"; then
  fail archive-matches-pin "DIR/zizmor is not the binary of the archive" "$out"
else
  ok archive-matches-pin
fi

# The same archive against the pin of the task file, which it does not
# match: the task fails and extracts nothing.
count=$((count + 1))
rm -f "$work/curl.log"
rc=0
out=$(PATH="$work/curl-bin:$PATH" task workflows:scan:install DIR="$work/bad" 2>&1) || rc=$?
if [ "$rc" -eq 0 ]; then
  fail archive-differs-from-pin "exit 0, want a failure" "$out"
elif [ ! -s "$work/curl.log" ]; then
  fail archive-differs-from-pin "exit $rc, but the task got no archive from the stand-in for curl" "$out"
elif [ -e "$work/bad/zizmor" ]; then
  fail archive-differs-from-pin "DIR holds zizmor: the archive was extracted" "$out"
else
  ok archive-differs-from-pin
fi

# The config holds the two exceptions and no other rule.
count=$((count + 1))
config=.github/zizmor.yml
want='{"dangerous-triggers":{"ignore":["cascade-gates.yml"]},"unpinned-uses":{"config":{"policies":{"open-platform-model/docs-kit/*":"ref-pin"}}}}'
if [ ! -f "$config" ]; then
  fail config-exceptions "$config is missing"
elif ! got=$(yq -o=json -I=0 '.rules | sort_keys(..)' "$config" 2>&1); then
  fail config-exceptions "$config does not parse" "$got"
elif [ "$got" != "$want" ]; then
  fail config-exceptions "the rules of $config are $got, want $want"
else
  ok config-exceptions
fi

# No workflow carries an ignore comment of the scanner.
count=$((count + 1))
if hits=$(grep -rnE 'zizmor:[[:space:]]*ignore' .github/workflows/); then
  fail no-ignore-comment "an ignore comment of the scanner in a workflow" "$hits"
else
  ok no-ignore-comment
fi

# runs SCRIPT COMMAND: a line of SCRIPT runs COMMAND, alone or with arguments.
runs() { grep -Eq "^[[:space:]]*$2([[:space:]]|$)" <<<"$1"; }

# The lint job: after the step "Verify the cascade wiring", a step that runs
# the install, and after that one, a step that runs the scanner tests.
count=$((count + 1))
lint=.github/workflows/lint.yml
n=$(yq '.jobs.lint.steps | length' "$lint")
wiring=-1 install=-1 tests=-1
for ((i = 0; i < n; i++)); do
  name=$(yq ".jobs.lint.steps[$i].name // \"\"" "$lint")
  script=$(yq ".jobs.lint.steps[$i].run // \"\"" "$lint")
  if [ "$wiring" -lt 0 ] && [ "$name" = "Verify the cascade wiring" ]; then wiring=$i; continue; fi
  if [ "$wiring" -ge 0 ] && [ "$install" -lt 0 ] && runs "$script" "task workflows:scan:install"; then install=$i; continue; fi
  if [ "$install" -ge 0 ] && [ "$tests" -lt 0 ] && runs "$script" "task workflows:scan:test"; then tests=$i; fi
done
if [ "$wiring" -lt 0 ]; then
  fail lint-job-scanner-steps "the lint job has no step 'Verify the cascade wiring'"
elif [ "$install" -lt 0 ]; then
  fail lint-job-scanner-steps "no step after 'Verify the cascade wiring' runs 'task workflows:scan:install'"
elif [ "$tests" -lt 0 ]; then
  fail lint-job-scanner-steps "no step after the install step runs 'task workflows:scan:test'"
else
  ok lint-job-scanner-steps
fi

if [ "$failed" -gt 0 ]; then
  echo "workflows-scan test: $failed of $count failed"
  exit 1
fi
echo "workflows-scan test: $count passed"
