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

# Every step of a workflow that uses actions/checkout sets
# persist-credentials: false, so no later step finds a token in .git/config.
count=$((count + 1))
shopt -s nullglob
workflow_files=(.github/workflows/*.yml .github/workflows/*.yaml)
shopt -u nullglob
checkouts=0 stored=''
for f in "${workflow_files[@]}"; do
  n=$(yq '[.jobs[] | (.steps // [])[] | select((.uses // "") | test("^actions/checkout(@|$)"))] | length' "$f")
  checkouts=$((checkouts + n))
  # The value is compared as text: a YAML false and the string "false" both
  # reach the action as the input "false".
  s=$(FILE=$f yq '.jobs | to_entries | .[] | .key as $job | (.value.steps // []) | to_entries | .[]
    | select((.value.uses // "") | test("^actions/checkout(@|$)"))
    | select((.value.with."persist-credentials" | tostring) != "false")
    | strenv(FILE) + ": job " + $job + ", step " + (.key | tostring) + " (" + (.value.name // "no name") + ")"' "$f")
  if [ -n "$s" ]; then stored+=$s$'\n'; fi
done
stored=${stored%$'\n'}
if [ "$checkouts" -eq 0 ]; then
  fail no-stored-credential "no step under .github/workflows/ uses actions/checkout"
elif [ -n "$stored" ]; then
  fail no-stored-credential "$(wc -l <<<"$stored") of $checkouts checkout steps lack persist-credentials: false" "$stored"
else
  ok no-stored-credential
fi

# bot_job_push_target FILE: in the publish job of FILE, no checkout step holds
# a token input, the release App token reaches only the step that runs
# bot-pr.sh, and that step sets GH_TOKEN to the token and PUSH_REMOTE to
# https://x-access-token:<the App token>@github.com/<the repository>.git.
bot_job_push_target() {
  local file=.github/workflows/$1 name="bot-job-push-target:$1" id n i bot=-1 step push gh with_token=''
  count=$((count + 1))
  if [ ! -f "$file" ]; then fail "$name" "$file is missing"; return; fi
  id=$(yq '[.jobs.publish.steps[] | select((.uses // "") | test("^actions/create-github-app-token@"))][0].id // ""' "$file")
  if [ -z "$id" ]; then fail "$name" "the publish job has no App token step with an id"; return; fi
  with_token=$(yq '.jobs.publish.steps | to_entries | .[]
    | select((.value.uses // "") | test("^actions/checkout(@|$)"))
    | select((.value.with // {}) | has("token"))
    | "step " + (.key | tostring) + " (" + (.value.name // "no name") + "): token: " + (.value.with.token | tostring)' "$file")
  if [ -n "$with_token" ]; then fail "$name" "a checkout step of the publish job holds a token input" "$with_token"; return; fi
  n=$(yq '.jobs.publish.steps | length' "$file")
  local token_re="\\\$\\{\\{ *steps\\.$id\\.outputs\\.token *\\}\\}" others=''
  for ((i = 0; i < n; i++)); do
    step=$(yq -o=json ".jobs.publish.steps[$i]" "$file")
    if grep -Fq 'hack/controller-module/bot-pr.sh' <<<"$(yq ".jobs.publish.steps[$i].run // \"\"" "$file")"; then
      if [ "$bot" -ge 0 ]; then fail "$name" "steps $bot and $i both run bot-pr.sh"; return; fi
      bot=$i
    elif grep -Eq "$token_re" <<<"$step"; then
      others+="step $i ($(yq ".jobs.publish.steps[$i].name // \"no name\"" "$file")) "
    fi
  done
  if [ "$bot" -lt 0 ]; then fail "$name" "no step of the publish job runs hack/controller-module/bot-pr.sh"; return; fi
  if [ -n "$others" ]; then fail "$name" "the App token reaches a step that does not run bot-pr.sh: $others"; return; fi
  gh=$(yq ".jobs.publish.steps[$bot].env.GH_TOKEN // \"\"" "$file")
  if ! grep -Eq "^${token_re}\$" <<<"$gh"; then
    fail "$name" "GH_TOKEN of the bot-pr.sh step is '$gh', want the output token of step $id"; return
  fi
  push=$(yq ".jobs.publish.steps[$bot].env.PUSH_REMOTE // \"\"" "$file")
  if ! grep -Eq "^https://x-access-token:${token_re}@github\\.com/\\\$\\{\\{ *github\\.repository *\\}\\}\\.git\$" <<<"$push"; then
    fail "$name" "PUSH_REMOTE of the bot-pr.sh step is '$push', want https://x-access-token:\${{ steps.$id.outputs.token }}@github.com/\${{ github.repository }}.git"
    return
  fi
  ok "$name"
}

bot_job_push_target module-image.yml
bot_job_push_target module-deps.yml

# app_token_steps EXPR: for each step under .github/workflows/ that uses
# actions/create-github-app-token, one line "<file> <job>:" followed by the
# text of the yq expression EXPR on that step. The job name is copied into
# the step as .job: a yq variable alone ignores an empty input, so the text
# must start from the step. Lines are sorted.
app_token_steps() {
  local f
  for f in "${workflow_files[@]}"; do
    FILE=${f#.github/workflows/} yq '.jobs | to_entries | .[] | .key as $job | (.value.steps // []) | .[]
      | select((.uses // "") | test("^actions/create-github-app-token(@|$)")) | .job = $job
      | strenv(FILE) + " " + .job + ":" + ('"$1"')' "$f"
  done | LC_ALL=C sort
}

# Each App token names the permissions of its job and no other: contents and
# pull requests for release-please and the two bot jobs, contents alone for
# the job that advances the module identity. There are four such steps.
count=$((count + 1))
want='module-deps.yml publish: permission-contents=write permission-pull-requests=write
module-image.yml publish: permission-contents=write permission-pull-requests=write
release.yml module-identity-advance: permission-contents=write
release.yml release-please: permission-contents=write permission-pull-requests=write'
got=$(app_token_steps '[(.with // {}) | to_entries | .[] | select(.key | test("^permission-")) | " " + .key + "=" + (.value | tostring)] | sort | join("")')
if [ "$got" != "$want" ]; then
  fail app-token-permissions "the App token steps and their permission- inputs differ" "$(printf 'got:\n%s\nwant:\n%s' "$got" "$want")"
else
  ok app-token-permissions
fi

# No App token step names an owner or repositories input, so each token is
# for this repository only.
count=$((count + 1))
got=$(app_token_steps '[(.with // {}) | to_entries | .[] | select(.key == "owner" or .key == "repositories") | " " + .key + "=" + (.value | tostring)] | join("")')
if [ -z "$got" ]; then
  fail app-token-this-repository "no step under .github/workflows/ uses actions/create-github-app-token"
elif hits=$(grep -E ':.+' <<<"$got"); then
  fail app-token-this-repository "$(wc -l <<<"$hits") App token steps name an owner or repositories input" "$hits"
else
  ok app-token-this-repository
fi

# A scan of the repository reports no artipacked finding. Other audits may
# still report here; this case looks for the stored credential only. The
# summary line of the scanner shows that the scan ran.
count=$((count + 1))
rc=0
out=$(task workflows:scan 2>&1) || rc=$?
out=$(printf '%s\n' "$out" | plain)
if ! grep -Eq '[0-9]+ findings|No findings to report' <<<"$out"; then
  fail repository-no-artipacked "exit $rc, and the output holds no summary line of the scanner" "$out"
elif hits=$(grep -F '[artipacked]' <<<"$out"); then
  fail repository-no-artipacked "the scan of the repository reports $(wc -l <<<"$hits") artipacked findings" "$(grep -F -A3 '[artipacked]' <<<"$out")"
else
  ok repository-no-artipacked
fi

# A scan of the repository reports no github-app finding. As above, other
# audits may still report here; this case looks for the App token audit only.
count=$((count + 1))
rc=0
out=$(task workflows:scan 2>&1) || rc=$?
out=$(printf '%s\n' "$out" | plain)
if ! grep -Eq '[0-9]+ findings|No findings to report' <<<"$out"; then
  fail repository-no-github-app "exit $rc, and the output holds no summary line of the scanner" "$out"
elif hits=$(grep -F '[github-app]' <<<"$out"); then
  fail repository-no-github-app "the scan of the repository reports $(wc -l <<<"$hits") github-app findings" "$(grep -F -A3 '[github-app]' <<<"$out")"
else
  ok repository-no-github-app
fi

if [ "$failed" -gt 0 ]; then
  echo "workflows-scan test: $failed of $count failed"
  exit 1
fi
echo "workflows-scan test: $count passed"
