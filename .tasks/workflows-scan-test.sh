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

# The lint job: after the step that runs the scanner tests, a step whose
# script is task workflows:scan alone, so that the job scans the repository
# and a finding fails it. A scan step that may be skipped (an if) or whose
# failure does not fail the job (continue-on-error) does not count, nor does
# one under an env DIR, which Task reads as the tree to scan. The job itself
# holds no if and no continue-on-error for the same reason.
count=$((count + 1))
n=$(yq '.jobs.lint.steps | length' "$lint")
tests=-1 scan=-1 weak='' problems=''
for ((i = 0; i < n; i++)); do
  script=$(yq ".jobs.lint.steps[$i].run // \"\"" "$lint")
  if [ "$tests" -lt 0 ]; then
    if runs "$script" "task workflows:scan:test"; then tests=$i; fi
    continue
  fi
  # The script without blank lines and comment lines.
  cmd=$(grep -Ev '^[[:space:]]*(#|$)' <<<"$script")
  [[ $cmd =~ ^[[:space:]]*task[[:space:]]+workflows:scan[[:space:]]*$ ]] || continue
  why=''
  if [ "$(yq ".jobs.lint.steps[$i] | has(\"if\")" "$lint")" = true ]; then
    why+="if: $(yq ".jobs.lint.steps[$i].if | tostring" "$lint"); "
  fi
  coe=$(yq ".jobs.lint.steps[$i].\"continue-on-error\" // false | tostring" "$lint")
  [ "$coe" = false ] || why+="continue-on-error: $coe; "
  if [ "$(yq ".jobs.lint.steps[$i].env // {} | has(\"DIR\")" "$lint")" = true ]; then why+="env DIR; "; fi
  if [ -z "$why" ]; then scan=$i; break; fi
  weak+="step $i (${why%; }) "
done
if [ "$(yq '.jobs.lint | has("if")' "$lint")" = true ]; then
  problems+="the lint job holds if: $(yq '.jobs.lint.if | tostring' "$lint")"$'\n'
fi
coe=$(yq '.jobs.lint."continue-on-error" // false | tostring' "$lint")
[ "$coe" = false ] || problems+="the lint job holds continue-on-error: $coe"$'\n'
for e in '.env' '.jobs.lint.env'; do
  if [ "$(yq "$e // {} | has(\"DIR\")" "$lint")" = true ]; then problems+="$e of $lint names DIR"$'\n'; fi
done
problems=${problems%$'\n'}
if [ "$tests" -lt 0 ]; then
  fail lint-job-scans-repository "the lint job has no step that runs 'task workflows:scan:test'"
elif [ "$scan" -lt 0 ] && [ -n "$weak" ]; then
  fail lint-job-scans-repository "the steps after the scanner tests that run 'task workflows:scan' cannot fail the job or scan another tree: ${weak% }"
elif [ "$scan" -lt 0 ]; then
  fail lint-job-scans-repository "no step after the scanner tests (step $tests) runs 'task workflows:scan' alone"
elif [ -n "$problems" ]; then
  fail lint-job-scans-repository "the scan step $scan cannot hold the repository" "$problems"
else
  ok lint-job-scans-repository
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

# The release run starts the module image workflow by dispatch: the cases
# below read release.yml, module-image.yml and every workflow that names the
# release App key. GitHub gives a called job no Environment secret that its
# caller does not pass, so no job that reads the key may be reached through
# a reusable call.
release=.github/workflows/release.yml
image=.github/workflows/module-image.yml

# triggers FILE: the trigger names of the workflow FILE as a JSON list, for
# each form of on: (a map, a list or one name).
triggers() {
  yq -o=json -I=0 '[.on | ((select(tag == "!!map") | keys | .[]), (select(tag == "!!seq") | .[]), select(tag == "!!str"))]' "$1"
}

# trim: the text without the white space at its start and at its end.
trim() { sed -e '1s/^[[:space:]]*//' -e '$s/[[:space:]]*$//'; }

# The job module-image-pr of release.yml calls no workflow and passes no
# secrets.
count=$((count + 1))
if [ "$(yq '.jobs | has("module-image-pr")' "$release")" != true ]; then
  fail module-image-pr-no-call "$release has no job module-image-pr"
elif keys=$(yq -o=json -I=0 '[.jobs["module-image-pr"] | keys | .[] | select(. == "uses" or . == "secrets")]' "$release") && [ "$keys" != '[]' ]; then
  fail module-image-pr-no-call "the job module-image-pr of $release holds the keys $keys, want neither uses nor secrets"
else
  ok module-image-pr-no-call
fi

# No job of any workflow names module-image.yml in a uses: no workflow calls
# it.
count=$((count + 1))
calls=''
for f in "${workflow_files[@]}"; do
  c=$(yq '.jobs // {} | .. | select(tag == "!!str") | select((path | .[-1] | tostring) == "uses")
    | select(test("(^|/)module-image\\.yml(@|$)")) | "job " + (path | .[1] | tostring) + ": uses: " + .' "$f")
  if [ -n "$c" ]; then calls+="$f: ${c//$'\n'/$'\n'$f: }"$'\n'; fi
done
calls=${calls%$'\n'}
if [ "${#workflow_files[@]}" -eq 0 ]; then
  fail module-image-not-called "no workflow under .github/workflows/"
elif [ -n "$calls" ]; then
  fail module-image-not-called "$(wc -l <<<"$calls") uses name module-image.yml" "$calls"
else
  ok module-image-not-called
fi

# module-image.yml runs only on workflow_dispatch, whose input tag is
# required: it cannot be called as a reusable workflow.
count=$((count + 1))
got=$(triggers "$image" 2>&1)
required=$(yq -o=json -I=0 '.on.workflow_dispatch.inputs.tag.required' "$image" 2>&1)
if [ ! -f "$image" ]; then
  fail module-image-dispatch-only "$image is missing"
elif [ "$got" != '["workflow_dispatch"]' ]; then
  fail module-image-dispatch-only "the triggers of $image are $got, want [\"workflow_dispatch\"]"
elif [ "$required" != true ]; then
  fail module-image-dispatch-only "on.workflow_dispatch.inputs.tag.required of $image is $required, want true"
else
  ok module-image-dispatch-only
fi

# The jobs that read the release App key read it themselves, and none waits
# for a key that a caller must pass: they are the four jobs that the
# requirement names, and no workflow that names the key declares a
# workflow_call trigger. GitHub matches secret names in any case.
count=$((count + 1))
want='module-deps.yml publish
module-image.yml publish
release.yml module-identity-advance
release.yml release-please'
readers=$(for f in "${workflow_files[@]}"; do
  yq '.jobs // {} | .. | select(tag == "!!str") | select(test("(?i)secrets\\s*\\.\\s*release_app_private_key")) | path | .[1] | tostring' "$f" \
    | sed "s|^|${f#.github/workflows/} |"
done | LC_ALL=C sort -u)
callable=''
for f in "${workflow_files[@]}"; do
  if grep -qi 'RELEASE_APP_PRIVATE_KEY' "$f" && grep -Fq '"workflow_call"' <<<"$(triggers "$f")"; then
    callable+="$f "
  fi
done
problems=''
if [ "$readers" != "$want" ]; then
  problems+=$(printf 'the jobs that read the key are:\n%s\nwant:\n%s' "$readers" "$want")$'\n'
fi
if [ -n "$callable" ]; then
  problems+="workflows that name the key and declare workflow_call: ${callable% }"$'\n'
fi
problems=${problems%$'\n'}
if [ -n "$problems" ]; then
  fail key-readers-not-callable "a job that reads the key can wait for a key that its caller must pass" "$problems"
else
  ok key-readers-not-callable
fi

# The release run reaches the module image pull request: one step of
# release.yml starts module-image.yml on the branch that released, with the
# field tag; the publish job of module-image.yml runs on main and v1 only,
# mints the release App token, and runs bot-pr.sh into that branch with that
# token, from module/controller-image on main and module/controller-image-v1
# on v1.
count=$((count + 1))
problems=''
starts=$(yq '.jobs // {} | to_entries | .[] | .key as $job | (.value.steps // []) | .[]
  | select((.run // "") | test("(^|\\s)gh\\s+workflow\\s+run\\s+module-image\\.yml(\\s|$)")) | .job = $job | .job' "$release")
if [ "$starts" != module-image-pr ]; then
  problems+="the jobs of steps in $release that run 'gh workflow run module-image.yml' are '${starts//$'\n'/ }', want one step, in module-image-pr"$'\n'
else
  cmd=$(yq '[.jobs["module-image-pr"].steps[] | select((.run // "") | test("gh\\s+workflow\\s+run\\s+module-image\\.yml"))][0].run' "$release")
  if ! grep -Eq -- '(^|[[:space:]])--ref[[:space:]]+"\$\{GITHUB_REF_NAME\}"([[:space:]]|$)' <<<"$cmd"; then
    problems+="the dispatch '$cmd' does not name --ref \"\${GITHUB_REF_NAME}\""$'\n'
  fi
  if ! grep -Eq -- '(^|[[:space:]])-f[[:space:]]+"?tag=' <<<"$cmd"; then
    problems+="the dispatch '$cmd' does not pass the field tag"$'\n'
  fi
  repo=$(yq '[.jobs["module-image-pr"].steps[] | select((.run // "") | test("gh\\s+workflow\\s+run\\s+module-image\\.yml"))][0].env.GH_REPO // ""' "$release")
  if ! grep -Eq '^\$\{\{ *github\.repository *\}\}$' <<<"$repo"; then
    problems+="GH_REPO of the dispatch step is '$repo', want \${{ github.repository }}: a job with no checkout names its repository there"$'\n'
  fi
fi
cond=$(yq '.jobs.publish.if // ""' "$image")
if ! grep -Fq "(github.ref == 'refs/heads/main' || github.ref == 'refs/heads/v1')" <<<"$cond"; then
  problems+="the if of the publish job of $image is '$cond', want a condition on github.ref being refs/heads/main or refs/heads/v1"$'\n'
fi
id=$(yq '[.jobs.publish.steps[] | select((.uses // "") | test("^actions/create-github-app-token@"))][0].id // ""' "$image")
cid=$(yq '[.jobs.publish.steps[] | select((.uses // "") | test("^actions/create-github-app-token@"))][0].with.client-id // ""' "$image")
key=$(yq '[.jobs.publish.steps[] | select((.uses // "") | test("^actions/create-github-app-token@"))][0].with.private-key // ""' "$image")
if [ -z "$id" ]; then
  problems+="the publish job of $image has no App token step with an id"$'\n'
else
  if ! grep -Eq '^\$\{\{ *vars\.RELEASE_APP_CLIENT_ID *\}\}$' <<<"$cid"; then
    problems+="client-id of the App token step is '$cid', want \${{ vars.RELEASE_APP_CLIENT_ID }}"$'\n'
  fi
  if ! grep -Eq '^\$\{\{ *secrets\.RELEASE_APP_PRIVATE_KEY *\}\}$' <<<"$key"; then
    problems+="private-key of the App token step is '$key', want \${{ secrets.RELEASE_APP_PRIVATE_KEY }}"$'\n'
  fi
  sel='[.jobs.publish.steps[] | select((.run // "") | test("hack/controller-module/bot-pr\\.sh\\s+\"\\$\\{BOT_BRANCH\\}\"(\\s|$)"))]'
  bot=$(yq "$sel | length" "$image")
  gh=$(yq "$sel"'[0].env.GH_TOKEN // ""' "$image")
  if [ "$bot" != 1 ]; then
    problems+="$bot steps of the publish job run bot-pr.sh on \${BOT_BRANCH}, want 1"$'\n'
  elif ! grep -Eq "^\\\$\\{\\{ *steps\\.$id\\.outputs\\.token *\\}\\}\$" <<<"$gh"; then
    problems+="GH_TOKEN of the bot-pr.sh step is '$gh', want the output token of step $id"$'\n'
  else
    got=$(yq "$sel"'[0].env.BOT_BRANCH // ""' "$image")
    want="\${{ github.ref_name == 'v1' && 'module/controller-image-v1' || 'module/controller-image' }}"
    if [ "$got" != "$want" ]; then
      problems+="BOT_BRANCH of the bot-pr.sh step is '$got', want '$want'"$'\n'
    fi
    got=$(yq "$sel"'[0].env.BASE // ""' "$image")
    if ! grep -Eq '^\$\{\{ *github\.ref_name *\}\}$' <<<"$got"; then
      problems+="BASE of the bot-pr.sh step is '$got', want \${{ github.ref_name }}"$'\n'
    fi
  fi
fi
problems=${problems%$'\n'}
if [ -n "$problems" ]; then
  fail release-dispatch-opens-image-pr "the release run does not reach the module image pull request" "$problems"
else
  ok release-dispatch-opens-image-pr
fi

# The job module-image-pr of release.yml: it needs release-please and
# publish-release, runs only when a release was created, holds the grant
# actions: write and nothing else, no workflow call, no secret but the
# workflow token, no Environment, and one step with no uses that runs the
# dispatch with TAG from the tag of the release and GH_TOKEN from the
# workflow token. Every problem is listed.
count=$((count + 1))
problems=''
j='.jobs["module-image-pr"]'
if [ "$(yq '.jobs | has("module-image-pr")' "$release")" != true ]; then
  problems+="$release has no job module-image-pr"$'\n'
else
  got=$(yq -o=json -I=0 "[$j.needs | ((select(tag == \"!!seq\") | .[]), select(tag == \"!!str\"))] | sort" "$release")
  if [ "$got" != '["publish-release","release-please"]' ]; then
    problems+="needs is $got, want [\"publish-release\",\"release-please\"]"$'\n'
  fi
  got=$(yq "$j.if // \"\" | tostring" "$release" | sed -E -e 's/^[[:space:]]*\$\{\{//' -e 's/\}\}[[:space:]]*$//' | trim)
  if [ "$got" != "needs.release-please.outputs.release_created == 'true'" ]; then
    problems+="if is '$got', want needs.release-please.outputs.release_created == 'true'"$'\n'
  fi
  got=$(yq -o=json -I=0 "$j.permissions" "$release")
  if [ "$got" != '{"actions":"write"}' ]; then
    problems+="permissions are $got, want {\"actions\":\"write\"}"$'\n'
  fi
  got=$(yq -o=json -I=0 "[$j | keys | .[] | select(. == \"uses\" or . == \"secrets\" or . == \"environment\")]" "$release")
  if [ "$got" != '[]' ]; then
    problems+="the job holds the keys $got, want none of uses, secrets and environment"$'\n'
  fi
  # Every expression of the job, the if included: none names the secrets
  # context but for the workflow token.
  got=$(yq "$j | ([.. | select(tag == \"!!str\") | match(\"(?s)\\\\\$\\\\{\\\\{.*?\\\\}\\\\}\"; \"g\") | .string] + [.if // \"\" | tostring]) | .[]" "$release" \
    | sed -E 's/secrets[[:space:]]*\.[[:space:]]*GITHUB_TOKEN//Ig' | grep -Ei '(^|[^[:alnum:]_.])secrets([^[:alnum:]_]|$)')
  if [ -n "$got" ]; then
    problems+="an expression of the job names a secret other than the workflow token: ${got//$'\n'/ }"$'\n'
  fi
  n=$(yq "$j.steps | length" "$release")
  if [ "$n" != 1 ]; then
    problems+="the job has $n steps, want 1"$'\n'
  else
    if [ "$(yq "$j.steps[0] | has(\"uses\")" "$release")" != false ]; then
      problems+="the step holds uses: $(yq "$j.steps[0].uses" "$release"), want no uses"$'\n'
    fi
    got=$(yq "$j.steps[0].run // \"\"" "$release" | trim)
    # shellcheck disable=SC2016 # ${TAG} is text of the step, expanded by its shell
    if [ "$got" != 'gh workflow run module-image.yml --ref "${GITHUB_REF_NAME}" -f "tag=${TAG}"' ]; then
      problems+="the step runs '$got', want 'gh workflow run module-image.yml --ref \"\${GITHUB_REF_NAME}\" -f \"tag=\${TAG}\"'"$'\n'
    fi
    got=$(yq "$j.steps[0].env.TAG // \"\"" "$release")
    if ! grep -Eq '^\$\{\{ *needs\.release-please\.outputs\.tag_name *\}\}$' <<<"$got"; then
      problems+="TAG of the step is '$got', want \${{ needs.release-please.outputs.tag_name }}"$'\n'
    fi
    got=$(yq "$j.steps[0].env.GH_TOKEN // \"\"" "$release")
    if ! grep -Eq '^\$\{\{ *(github\.token|secrets\.GITHUB_TOKEN) *\}\}$' <<<"$got"; then
      problems+="GH_TOKEN of the step is '$got', want \${{ github.token }} or \${{ secrets.GITHUB_TOKEN }}"$'\n'
    fi
  fi
fi
problems=${problems%$'\n'}
if [ -n "$problems" ]; then
  fail module-image-pr-starts-run "the job module-image-pr of $release differs from the job that starts the module image run" "$problems"
else
  ok module-image-pr-starts-run
fi

# image_form IMAGE: IMAGE has the form <name>:<tag>@sha256:<64 hex digits>.
# The tag is the part after the last colon before the @ and holds no slash,
# so the port of a registry host (localhost:5000/name) is not a tag. A
# digest is lower case, as the OCI image spec writes it.
image_form() {
  local re='^[A-Za-z0-9][^@[:space:]]*:[A-Za-z0-9_][A-Za-z0-9_.-]*@sha256:[0-9a-f]{64}$'
  [[ $1 =~ $re ]]
}

# Each image of a services or container entry of a job holds a tag and a
# digest, and there is at least one such image. A service or a container is
# a map with an image key or the image name alone.
count=$((count + 1))
images=''
for f in "${workflow_files[@]}"; do
  i=$(FILE=$f yq '.jobs // {} | to_entries | .[] | .key as $job | .value
    | ((.services // {} | to_entries | .[] | strenv(FILE) + ": job " + $job + ", services." + .key + "\t" + ((.value.image // .value) | tostring)),
       (select(has("container")) | strenv(FILE) + ": job " + $job + ", container" + "\t" + ((.container.image // .container) | tostring)))' "$f")
  if [ -n "$i" ]; then images+=$i$'\n'; fi
done
images=${images%$'\n'}
bad=''
if [ -n "$images" ]; then
  while IFS=$'\t' read -r where image; do
    image_form "$image" || bad+="$where: $image"$'\n'
  done <<<"$images"
fi
bad=${bad%$'\n'}
if [ -z "$images" ]; then
  fail workflow-image-digest "no services or container entry under .github/workflows/ names an image"
elif [ -n "$bad" ]; then
  fail workflow-image-digest "$(wc -l <<<"$bad") of $(wc -l <<<"$images") workflow images lack the form <name>:<tag>@sha256:<64 hex digits>" "$bad"
else
  ok workflow-image-digest
fi

# Each FROM line of the Dockerfile names its image with a tag and a digest,
# and there is at least one. The line is read as docker reads it: flags such
# as --platform=$BUILDPLATFORM stand before the image, and AS <stage> may
# follow it. A FROM that names an earlier stage of the same file names no
# image of a registry: docker builds it from that stage, whose own FROM line
# is checked, so it is not counted and not held to a digest.
count=$((count + 1))
dockerfile=Dockerfile
problems='' from_images=0 stages=' '
if [ ! -f "$dockerfile" ]; then
  problems="$dockerfile is missing"
else
  while IFS= read -r line; do
    read -r -a words <<<"$line"
    i=1
    while [ "$i" -lt "${#words[@]}" ] && [[ ${words[i]} == --* ]]; do i=$((i + 1)); done
    image=${words[i]:-}
    if [ -n "$image" ] && [[ $stages == *" ${image,,} "* ]]; then
      :
    else
      from_images=$((from_images + 1))
      image_form "$image" || problems+="$line"$'\n'
    fi
    if [ "${words[i + 1]:-}" != "" ] && [ "${words[i + 1],,}" = as ] && [ -n "${words[i + 2]:-}" ]; then
      stages+="${words[i + 2],,} "
    fi
  done < <(grep -Ei '^[[:space:]]*FROM[[:space:]]' "$dockerfile")
  problems=${problems%$'\n'}
  if [ "$from_images" -eq 0 ] && [ -z "$problems" ]; then problems="$dockerfile has no FROM line that names an image"; fi
fi
if [ -n "$problems" ]; then
  fail dockerfile-image-digest "the images of the FROM lines of $dockerfile lack the form <name>:<tag>@sha256:<64 hex digits>" "$problems"
else
  ok dockerfile-image-digest
fi

# Dependabot keeps the Dockerfile images up to date: one docker entry, for
# the root folder, weekly, with a cooldown of seven days and the commit
# prefix build, so that a move of a base image releases nothing by itself.
# Every problem is listed.
count=$((count + 1))
dependabot=.github/dependabot.yml
problems=''
if [ ! -f "$dependabot" ]; then
  problems="$dependabot is missing"
else
  n=$(yq '[.updates[] | select(.["package-ecosystem"] == "docker")] | length' "$dependabot")
  if [ "$n" != 1 ]; then
    problems="$dependabot holds $n docker entries, want 1"
  else
    e='[.updates[] | select(.["package-ecosystem"] == "docker")][0]'
    got=$(yq -o=json -I=0 "$e.directory" "$dependabot")
    [ "$got" = '"/"' ] || problems+="directory is $got, want \"/\""$'\n'
    got=$(yq -o=json -I=0 "$e.schedule.interval" "$dependabot")
    [ "$got" = '"weekly"' ] || problems+="schedule.interval is $got, want \"weekly\""$'\n'
    got=$(yq -o=json -I=0 "$e.cooldown.\"default-days\"" "$dependabot")
    [ "$got" = 7 ] || problems+="cooldown.default-days is $got, want the number 7"$'\n'
    got=$(yq -o=json -I=0 "$e.\"commit-message\".prefix" "$dependabot")
    [ "$got" = '"build"' ] || problems+="commit-message.prefix is $got, want \"build\""$'\n'
    problems=${problems%$'\n'}
  fi
fi
if [ -n "$problems" ]; then
  fail dependabot-docker-entry "the docker entry of $dependabot differs from the one that keeps the Dockerfile images up to date" "$problems"
else
  ok dependabot-docker-entry
fi

# The image of the devcontainer is golang: followed by the version of the go
# line of go.mod. The devcontainer file may hold comments: whole comment
# lines and one-line block comments are dropped, and the rest is read as
# YAML, which also takes a trailing comma.
count=$((count + 1))
devcontainer=.devcontainer/devcontainer.json
go_version=$(awk '$1 == "go" && NF == 2 { print $2; exit }' go.mod)
if [ ! -f "$devcontainer" ]; then
  fail devcontainer-go-version "$devcontainer is missing"
elif [ -z "$go_version" ]; then
  fail devcontainer-go-version "go.mod has no go line"
elif ! got=$(sed -e 's|/\*.*\*/||g' -e '/^[[:space:]]*\/\//d' "$devcontainer" | yq -p=yaml -o=json -I=0 '.image' 2>&1); then
  fail devcontainer-go-version "$devcontainer does not parse" "$got"
elif [ "$got" != "\"golang:$go_version\"" ]; then
  fail devcontainer-go-version "the image of $devcontainer is $got, want \"golang:$go_version\" from the go line of go.mod"
else
  ok devcontainer-go-version
fi

# A registry login gets its token, its user and its registry from the
# environment: no run: script under .github/workflows/ that calls docker
# login holds an expression, which the runner would paste into the script as
# text. A call counts anywhere in the script: after a pipe, on any line of a
# script of several lines, and with global options of docker before login.
# There is at least one such script.
count=$((count + 1))
logins=''
for f in "${workflow_files[@]}"; do
  l=$(FILE=$f yq '.jobs // {} | to_entries | .[] | .key as $job | (.value.steps // []) | to_entries | .[]
    | select((.value.run // "") | test("(^|[^\\w-])docker(\\s+-\\S+(\\s+[^-\\s]\\S*)?)*\\s+login(\\s|$)"))
    | strenv(FILE) + ": job " + $job + ", step " + (.key | tostring) + " (" + (.value.name // "no name") + ")\t" + (.value.run | contains("${{") | tostring)' "$f")
  if [ -n "$l" ]; then logins+=$l$'\n'; fi
done
logins=${logins%$'\n'}
with_expr=$(awk -F'\t' '$2 == "true" { print $1 }' <<<"$logins")
if [ -z "$logins" ]; then
  fail login-script-no-expression "no run: step under .github/workflows/ calls docker login"
elif [ -n "$with_expr" ]; then
  fail login-script-no-expression "$(wc -l <<<"$with_expr") of $(wc -l <<<"$logins") docker login scripts hold \${{" "$with_expr"
else
  ok login-script-no-expression
fi

# Dependabot waits seven days before it proposes a new Go module release:
# there is a gomod entry, and each gomod entry holds cooldown.default-days as
# the number 7.
count=$((count + 1))
got=$(yq -o=json -I=0 '[.updates[] | select(.["package-ecosystem"] == "gomod") | .cooldown."default-days"]' "$dependabot" 2>&1)
if [ "$got" = '[]' ]; then
  fail dependabot-gomod-cooldown "$dependabot holds no gomod entry"
elif ! [[ $got =~ ^\[7(,7)*\]$ ]]; then
  fail dependabot-gomod-cooldown "cooldown.default-days of the gomod entries of $dependabot is $got, want the number 7 in each"
else
  ok dependabot-gomod-cooldown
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

# A scan of the repository reports no self-repository finding: no workflow
# calls a workflow of this repository by a local path. As above, other
# audits may still report here; this case looks for that audit only.
count=$((count + 1))
rc=0
out=$(task workflows:scan 2>&1) || rc=$?
out=$(printf '%s\n' "$out" | plain)
if ! grep -Eq '[0-9]+ findings|No findings to report' <<<"$out"; then
  fail repository-no-self-repository "exit $rc, and the output holds no summary line of the scanner" "$out"
elif hits=$(grep -F '[self-repository]' <<<"$out"); then
  fail repository-no-self-repository "the scan of the repository reports $(wc -l <<<"$hits") self-repository findings" "$(grep -F -A3 '[self-repository]' <<<"$out")"
else
  ok repository-no-self-repository
fi

# A scan of the repository through the task passes: the scanner ran, at the
# pinned version, and reported no finding of any audit. A missing scanner, a
# scan that stops early or an empty output fails here: the task exits 0 and
# the scanner's line for a clean scan is in the output.
count=$((count + 1))
rc=0
out=$(task workflows:scan 2>&1) || rc=$?
out=$(printf '%s\n' "$out" | plain)
findings=$(grep -E '^[a-z]+\[[a-z0-9-]+\]:|^ *--> |[0-9]+ findings|^task: ' <<<"$out")
if [ "$rc" -ne 0 ]; then
  fail repository-no-finding "exit $rc, want 0" "${findings:-$out}"
elif ! grep -Fq 'No findings to report' <<<"$out"; then
  fail repository-no-finding "exit 0, but the output holds no line 'No findings to report' of the scanner" "$out"
else
  ok repository-no-finding
fi

if [ "$failed" -gt 0 ]; then
  echo "workflows-scan test: $failed of $count failed"
  exit 1
fi
echo "workflows-scan test: $count passed"
