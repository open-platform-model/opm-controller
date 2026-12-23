#!/usr/bin/env bash
# hack/fixtures-test.sh: tests the changed-implies-bumped rule of
# `hack/fixtures.sh check` against a throwaway repo, offline. `cue` and `opm`
# are stubs: the registry is a folder of published modules.
#
# IDENTICAL COPY in cli/hack/ and opm-controller/hack/, like the script.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/fixtures.sh"
work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/published" "$work/repo"
export PUBLISHED="$work/published" CALLS="$work/calls"

# cue eval ./identity --out text -e <field>: read the field from the tree.
# cue eval <path>/identity@<tag> ...: load the published module into the cache,
# read-only, as cue does. An unknown version fails.
cat >"$work/bin/cue" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
[ "$1" = eval ] || exit 9
case "$2" in
  ./identity)
    field=$6
    sed -n "s/^$field: \"\(.*\)\"$/\1/p" identity/identity.cue ;;
  *)
    echo "$2" >>"$CALLS"
    mod=${2%/identity@*} tag=${2##*@}
    [ -d "$PUBLISHED/$mod@$tag" ] || { echo "cannot find module providing package $2" >&2; exit 1; }
    to="$CUE_CACHE_DIR/mod/extract/$mod@$tag"
    mkdir -p "$(dirname "$to")"
    cp -R "$PUBLISHED/$mod@$tag" "$to"
    chmod -R a-w "$to" ;;
esac
STUB
# opm module publish --dry-run <dir>: refuse a version the registry holds.
cat >"$work/bin/opm" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
dir=$4
ver=$(sed -n 's/^Version: "\(.*\)"$/\1/p' "$dir/identity/identity.cue")
if [ -f "$HELD/$ver" ]; then
  echo "REFUSED: 1 refusal"
  echo "refused: testing.opmodel.dev/modules/x/app@v0 already holds v$ver"
  exit 2
fi
echo "GO v$ver"
STUB
chmod +x "$work/bin/cue" "$work/bin/opm"
export PATH="$work/bin:$PATH" HELD="$work/held"
mkdir -p "$HELD"

cd "$work/repo"
git init -q -b main .
git config user.email test@example.com
git config user.name test
app=tests/fixtures/modules/app

# app <version> <content>: write the fixture.
app() {
  mkdir -p "$app/identity"
  printf 'package identity\nModulePath: "testing.opmodel.dev/modules/x/app@v0"\nVersion: "%s"\n' "$1" >"$app/identity/identity.cue"
  printf '%s\n' "$2" >"$app/app.cue"
}
# publish <version>: the registry holds the fixture as the tree has it now.
publish() {
  mkdir -p "$PUBLISHED/testing.opmodel.dev/modules/x"
  cp -R "$app" "$PUBLISHED/testing.opmodel.dev/modules/x/app@v$1"
  touch "$HELD/$1"
}

passed=0 failed=0
# expect <name> <exit> <text>
expect() {
  local out rc=0
  : >"$CALLS"
  out=$(BASE_REF=main "$script" check 2>&1) || rc=$?
  if [ "$rc" = "$2" ] && grep -qF -- "$3" <<<"$out"; then
    passed=$((passed + 1))
  else
    failed=$((failed + 1))
    printf 'FAIL %s: want exit %s and "%s", got exit %s:\n%s\n' "$1" "$2" "$3" "$rc" "$out" >&2
  fi
}

app 0.1.0 one
publish 0.1.0
git add -A && git commit -qm base

expect "unchanged at a published version" 0 "unchanged since main; ok"
[ ! -s "$CALLS" ] || { echo "FAIL an unchanged fixture is fetched" >&2; failed=$((failed + 1)); }

app 0.1.1 two
expect "changed at a new version" 0 "GO v0.1.1"

app 0.1.0 two
expect "changed at a published version with other content" 1 "bump it (opm module version set <semver> $app)"

app 0.1.1 two
publish 0.1.1
expect "changed at a version published with the same content" 0 "already published with the same content; ok"

echo extra >"$app/extra.cue"
expect "a file that the published version lacks" 1 "Only in"
rm "$app/extra.cue"

app 0.1.2 three
touch "$HELD/0.1.2"
expect "a published version that cannot be read" 1 "cannot read the published v0.1.2"

echo "fixtures: $passed passed, $failed failed"
[ "$failed" -eq 0 ]
