#!/usr/bin/env bash
# Check on the throwaway copy: with an origin that cannot be pushed to, the bot
# script fails without PUSH_REMOTE and succeeds with it, and a bot-only branch
# is rebuilt through PUSH_REMOTE too. Usage: push-remote-check.sh <copy of the tree>
set -uo pipefail
BOTPR=$1/hack/controller-module/bot-pr.sh
F=modules/opm_controller/controller/controller.cue
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
export GIT_AUTHOR_NAME=h GIT_AUTHOR_EMAIL=h@invalid GIT_COMMITTER_NAME=h GIT_COMMITTER_EMAIL=h@invalid
gitq() { git -c commit.gpgsign=false -c init.defaultBranch=main "$@"; }
printf '#!/bin/sh\nexit 0\n' >"$T/gh" && chmod +x "$T/gh"
printf 'b\n' >"$T/body"
gitq init -q --bare "$T/o.git"
gitq clone -q "$T/o.git" "$T/s" 2>/dev/null
mkdir -p "$T/s/modules/opm_controller/controller"
echo 'Version: "1"' >"$T/s/$F"
(cd "$T/s" && gitq add -A && gitq commit -q -m base && gitq push -q origin HEAD:main)
work() {
  gitq clone -q "$T/o.git" "$T/$1" 2>/dev/null
  git -C "$T/$1" remote set-url --push origin /nonexistent/x.git
  echo "Version: \"$2\"" >"$T/$1/$F"
}
run() { (cd "$T/$1" && shift && GH=$T/gh GH_REPO=e/x BOT_NAME=bot BOT_EMAIL=bot@invalid "$@" "$BOTPR" module/deps "t" "$T/body") >"$T/$1.log" 2>&1; }

work w1 2
run w1 env
echo "origin cannot be pushed to, no PUSH_REMOTE: exit $?"
work w2 2
run w2 env PUSH_REMOTE="$T/o.git"
echo "the same, with PUSH_REMOTE: exit $?; branch holds: $(git -C "$T/o.git" show "module/deps:$F")"
(cd "$T/s" && echo y >README.md && gitq add -A && gitq commit -q -m "main moves" && gitq push -q origin HEAD:main)
work w3 3
run w3 env PUSH_REMOTE="$T/o.git"
echo "rebuild of a bot-only branch through PUSH_REMOTE: exit $?; $(grep -o '(rebuild)' "$T/w3.log"); branch holds: $(git -C "$T/o.git" show "module/deps:$F"); commits over main: $(git -C "$T/o.git" rev-list --count main..module/deps)"
