#!/bin/sh
# Print the changelog section for a version: scripts/notes.sh VERSION
set -eu
version=${1:?usage: scripts/notes.sh VERSION}
notes=$(awk -v heading="## $version" '$0 == heading {on = 1; next} /^## / {on = 0} on' "$(dirname "$0")/../CHANGELOG.md")
if [ -z "$notes" ]; then
  echo "CHANGELOG.md has no section for $version" >&2
  exit 1
fi
printf '%s\n' "$notes"
