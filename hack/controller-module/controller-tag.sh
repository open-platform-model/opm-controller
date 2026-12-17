#!/usr/bin/env bash
# controller-tag.sh [controller.cue]: print v<Version>, the tag of the controller
# release that the module's controller package deploys
# (modules/opm_controller/controller/controller.cue by default, read from the
# current directory). The Version line is read as manifest-image.sh reads it.
# Exit 1 when Version is no release version (SemVer, with an optional
# prerelease), 2 when the file is missing or the usage is wrong.
set -euo pipefail
[ $# -le 1 ] || { echo "usage: $0 [controller.cue]" >&2; exit 2; }
F=${1:-modules/opm_controller/controller/controller.cue}
[ -f "$F" ] || { echo "$0: no $F" >&2; exit 2; }

version=$(sed -nE 's/^[[:space:]]*Version:[[:space:]]*"([^"]+)".*/\1/p' "$F" | head -n1)
semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'
[[ $version =~ $semver ]] || { echo "$0: $F: Version \"$version\" is no release version" >&2; exit 1; }
echo "v$version"
