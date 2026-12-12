#!/usr/bin/env bash
# test-bot-pr.sh: offline test of hack/controller-module/bot-pr.sh against a
# scratch bare origin and a stub gh. Cases: create the branch and the PR; a
# second run with the same change pushes nothing; a bot-only branch is rebuilt
# from main with a lease; a branch with a human commit is extended, never
# rewritten; a change outside modules/opm_controller/ is refused; a symlink, a
# hard link and a mode change under the module are refused. Needs git; no
# network. Prints PASS/FAIL per case, exits 1 on any FAIL.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BOTPR=$here/bot-pr.sh
F=modules/opm_controller/controller/controller.cue

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
# A push target from the caller's environment would steer every case.
unset PUSH_REMOTE REMOTE
export GIT_AUTHOR_NAME=human GIT_AUTHOR_EMAIL=human@invalid GIT_COMMITTER_NAME=human GIT_COMMITTER_EMAIL=human@invalid
export GH_REPO=example/opm-controller BOT_NAME='release-app[bot]' BOT_EMAIL='1+release-app[bot]@users.noreply.github.com'
export GH=$TMP/gh GH_LOG=$TMP/gh.log GH_PR=$TMP/gh.pr
# Stub gh: "pr list" prints the number in $GH_PR (if any); "pr create" writes 7 there.
cat >"$GH" <<'EOF'
#!/bin/sh
echo "gh $*" >>"$GH_LOG"
case "$1 $2" in
"pr list") [ -f "$GH_PR" ] && cat "$GH_PR"; exit 0 ;;
"pr create") echo 7 >"$GH_PR" ;;
esac
EOF
chmod +x "$GH"

gitq() { git -c commit.gpgsign=false -c init.defaultBranch=main "$@"; }
printf 'body\n' >"$TMP/body.md"

gitq init -q --bare "$TMP/origin.git"
gitq clone -q "$TMP/origin.git" "$TMP/seed" 2>/dev/null
mkdir -p "$TMP/seed/modules/opm_controller/controller"
printf 'Version: "1.0.0-beta.1"\n' >"$TMP/seed/$F"
printf 'x\n' >"$TMP/seed/README.md"
(cd "$TMP/seed" && gitq add -A && gitq commit -q -m base && gitq push -q origin HEAD:main)

FAILED=0
pass() { printf 'PASS %s\n' "$1"; }
fail() { printf 'FAIL %s: %s\n' "$1" "$2"; [ -z "${3:-}" ] || sed 's/^/    /' "$TMP/$3.log"; FAILED=1; }
# work NAME VERSION: a fresh clone of main with controller.cue set to VERSION.
work() {
  rm -rf "${TMP:?}/$1"
  gitq clone -q "$TMP/origin.git" "$TMP/$1" 2>/dev/null
  printf 'Version: "%s"\n' "$2" >"$TMP/$1/$F"
}
botpr() { (cd "$TMP/$1" && "$BOTPR" module/controller-image "$2" "$TMP/body.md") >"$TMP/$1.log" 2>&1; }
tip() { git -C "$TMP/origin.git" rev-parse "refs/heads/module/controller-image" 2>/dev/null || true; }

# create
work c1 1.0.0-beta.2
if ! botpr c1 "fix(deps): deploy controller v1.0.0-beta.2 from the controller module"; then
  fail create "exit non-zero" c1
elif [ "$(git -C "$TMP/origin.git" show "module/controller-image:$F")" != 'Version: "1.0.0-beta.2"' ] ||
  ! grep -q "^gh pr create --repo example/opm-controller --base main --head module/controller-image" "$GH_LOG"; then
  fail create "branch content or pr create call wrong" c1
else
  pass create
fi

# same change again: no push, PR edited
before=$(tip)
work c2 1.0.0-beta.2
if ! botpr c2 "fix(deps): deploy controller v1.0.0-beta.2 from the controller module"; then
  fail no-op "exit non-zero" c2
elif [ "$(tip)" != "$before" ] || ! grep -q "^gh pr edit 7 --repo example/opm-controller" "$GH_LOG"; then
  fail no-op "the branch moved, or the open PR was not edited" c2
else
  pass no-op
fi

# main moves; a bot-only branch is rebuilt from the new main with a lease
(cd "$TMP/seed" && printf 'y\n' >README.md && gitq commit -q -am "main moves" && gitq push -q origin HEAD:main)
work c3 1.0.0-beta.3
if ! botpr c3 "fix(deps): deploy controller v1.0.0-beta.3 from the controller module"; then
  fail rebuild "exit non-zero" c3
elif [ "$(git -C "$TMP/origin.git" rev-list --count main..module/controller-image)" != 1 ] ||
  ! git -C "$TMP/origin.git" merge-base --is-ancestor main module/controller-image ||
  ! grep -q "(rebuild)" "$TMP/c3.log"; then
  fail rebuild "the branch is not one bot commit on the new main" c3
else
  pass rebuild
fi

# a human commits on the branch: the next run extends it and keeps that commit
rm -rf "$TMP/h" && gitq clone -q -b module/controller-image "$TMP/origin.git" "$TMP/h" 2>/dev/null
(cd "$TMP/h" && printf 'note\n' >modules/opm_controller/NOTE && gitq add -A && gitq commit -q -m "human fix" && gitq push -q origin HEAD:module/controller-image)
human=$(tip)
work c4 1.0.0-beta.4
if ! botpr c4 "fix(deps): deploy controller v1.0.0-beta.4 from the controller module"; then
  fail extend "exit non-zero" c4
elif ! git -C "$TMP/origin.git" merge-base --is-ancestor "$human" module/controller-image ||
  [ "$(git -C "$TMP/origin.git" show "module/controller-image:$F")" != 'Version: "1.0.0-beta.4"' ] ||
  ! grep -q "(extend)" "$TMP/c4.log"; then
  fail extend "the human commit was rewritten, or the change is missing" c4
else
  pass extend
fi

# a change outside the module is refused before anything is pushed
before=$(tip)
work c5 1.0.0-beta.5
printf 'z\n' >"$TMP/c5/README.md"
if botpr c5 "fix(deps): x"; then
  fail outside "exit 0" c5
elif ! grep -qF "refusing a change outside modules/opm_controller/: README.md" "$TMP/c5.log" || [ "$(tip)" != "$before" ]; then
  fail outside "not refused by name, or the branch moved" c5
else
  pass outside
fi

# refused NAME MESSAGE: bot-pr fails in clone NAME, names MESSAGE, and pushes nothing.
refused() {
  local before
  before=$(tip)
  if botpr "$1" "fix(deps): x"; then
    fail "$1" "exit 0" "$1"
  elif ! grep -qF "$2" "$TMP/$1.log" || [ "$(tip)" != "$before" ]; then
    fail "$1" "not refused with '$2', or the branch moved" "$1"
  else
    pass "$1"
  fi
}

# a symlink under the module would commit another file's content
work symlink 1.0.0-beta.5
ln -s ../../.git/config "$TMP/symlink/modules/opm_controller/leak"
refused symlink "refusing a symlink: modules/opm_controller/leak"

# so would a hard link
work hardlink 1.0.0-beta.5
ln "$TMP/hardlink/README.md" "$TMP/hardlink/modules/opm_controller/leak"
refused hardlink "refusing a hard link: modules/opm_controller/leak"

# a mode change is refused
work mode 1.0.0-beta.5
chmod +x "$TMP/mode/$F"
refused mode "refusing a mode change 100644 -> 100755"

# The push target (PUSH_REMOTE). In CI the checkout stores no credential, so
# the fetch remote can be read but not pushed to, and the step hands the
# script an address that carries the token. Here the fetch remote of a clone
# refuses a push through a push address that does not exist, and the push
# target is the scratch origin itself. Each case uses a branch of its own.
# botpr_on NAME BRANCH [VAR=value...]: bot-pr in clone NAME for BRANCH, with
# the given variables set for that run only.
botpr_on() {
  local name=$1 branch=$2
  shift 2
  (cd "$TMP/$name" && env "$@" "$BOTPR" "$branch" "fix(deps): push target case $name" "$TMP/body.md") >"$TMP/$name.log" 2>&1
}
# tip_of REPO BRANCH: the commit of BRANCH in the bare repository REPO, or "".
tip_of() { git -C "$1" rev-parse --verify -q "refs/heads/$2" 2>/dev/null || true; }
# no_push NAME: the fetch remote of clone NAME refuses every push.
no_push() {
  git -C "$TMP/$1" remote set-url --push origin "$TMP/no-such-push-url.git"
  if git -C "$TMP/$1" push -q --dry-run origin HEAD:refs/heads/module/probe 2>/dev/null; then
    echo "test setup: the fetch remote of $1 still takes a push" >&2
    exit 1
  fi
}
# gh_pr_calls_since LINE: the pr create and pr edit calls the stub gh logged
# after line LINE of its log.
gh_pr_calls_since() { tail -n "+$(($1 + 1))" "$GH_LOG" | grep -E '^gh pr (create|edit)' || true; }

# push-target-create: a new branch goes to the push target
work ptc 1.0.0-beta.6
no_push ptc
if ! botpr_on ptc module/push-target-new PUSH_REMOTE="$TMP/origin.git"; then
  fail push-target-create "exit non-zero" ptc
elif [ "$(git -C "$TMP/origin.git" show "module/push-target-new:$F" 2>/dev/null)" != 'Version: "1.0.0-beta.6"' ]; then
  fail push-target-create "the push target does not hold module/push-target-new with the change" ptc
else
  pass push-target-create
fi

# push-target-rebuild: a branch of bot commits only, on an older main, is
# rebuilt through the push target as one bot commit on the new main
rm -rf "$TMP/ptr-seed" && gitq clone -q "$TMP/origin.git" "$TMP/ptr-seed" 2>/dev/null
(cd "$TMP/ptr-seed" && printf 'Version: "1.0.0-beta.6"\n' >"$F" &&
  GIT_AUTHOR_NAME=$BOT_NAME GIT_AUTHOR_EMAIL=$BOT_EMAIL GIT_COMMITTER_NAME=$BOT_NAME GIT_COMMITTER_EMAIL=$BOT_EMAIL \
    gitq commit -q -am "fix(deps): an older bot commit" &&
  gitq push -q origin HEAD:refs/heads/module/push-target-rebuild)
older=$(tip_of "$TMP/origin.git" module/push-target-rebuild)
(cd "$TMP/seed" && gitq pull -q --ff-only origin main && printf 'w\n' >README.md && gitq commit -q -am "main moves again" && gitq push -q origin HEAD:main)
work ptr 1.0.0-beta.7
no_push ptr
if ! botpr_on ptr module/push-target-rebuild PUSH_REMOTE="$TMP/origin.git"; then
  fail push-target-rebuild "exit non-zero" ptr
elif [ "$(git -C "$TMP/origin.git" rev-list --count main..module/push-target-rebuild)" != 1 ] ||
  ! git -C "$TMP/origin.git" merge-base --is-ancestor main module/push-target-rebuild ||
  git -C "$TMP/origin.git" merge-base --is-ancestor "$older" module/push-target-rebuild ||
  [ "$(git -C "$TMP/origin.git" log -1 --format=%ae module/push-target-rebuild)" != "$BOT_EMAIL" ] ||
  [ "$(git -C "$TMP/origin.git" show "module/push-target-rebuild:$F")" != 'Version: "1.0.0-beta.7"' ] ||
  ! grep -q "(rebuild)" "$TMP/ptr.log"; then
  fail push-target-rebuild "the branch at the push target is not one bot commit with the change on the new main" ptr
else
  pass push-target-rebuild
fi

# no-push-target: with no PUSH_REMOTE the script pushes to its fetch remote,
# here a remote that is not named origin (the clone has no origin)
work npt 1.0.0-beta.8
git -C "$TMP/npt" remote rename origin src
if ! botpr_on npt module/no-push-target REMOTE=src; then
  fail no-push-target "exit non-zero" npt
elif [ "$(git -C "$TMP/origin.git" show "module/no-push-target:$F" 2>/dev/null)" != 'Version: "1.0.0-beta.8"' ]; then
  fail no-push-target "the fetch remote does not hold module/no-push-target with the change" npt
else
  pass no-push-target
fi

# push-target-refused: a push target that refuses the push fails the script,
# and no pull request is opened or edited. The target can be read; its
# pre-receive hook refuses every push with a message of its own. The fetch
# remote takes a push, and must not get the branch.
gitq clone -q --bare "$TMP/origin.git" "$TMP/refusing.git"
printf '#!/bin/sh\necho "the push target refuses this push"\nexit 1\n' >"$TMP/refusing.git/hooks/pre-receive"
chmod +x "$TMP/refusing.git/hooks/pre-receive"
git -C "$TMP/refusing.git" config core.hooksPath "$TMP/refusing.git/hooks"
work ptx 1.0.0-beta.9
gh_lines=$(wc -l <"$GH_LOG")
if botpr_on ptx module/push-target-refused PUSH_REMOTE="$TMP/refusing.git"; then
  fail push-target-refused "exit 0" ptx
elif ! grep -qF "the push target refuses this push" "$TMP/ptx.log"; then
  fail push-target-refused "exit non-zero, but not from a push to the push target" ptx
elif [ -n "$(gh_pr_calls_since "$gh_lines")" ]; then
  fail push-target-refused "a pull request call after the failed push: $(gh_pr_calls_since "$gh_lines")" ptx
elif [ -n "$(tip_of "$TMP/origin.git" module/push-target-refused)" ] || [ -n "$(tip_of "$TMP/refusing.git" module/push-target-refused)" ]; then
  fail push-target-refused "the branch reached a repository" ptx
else
  pass push-target-refused
fi

exit "$FAILED"
