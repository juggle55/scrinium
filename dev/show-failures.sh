#!/bin/sh
# Runs a command with tests of Node, and shows at the run on GitHub which of them failed and why, because its logs can only
# be read with a login. Without GitHub, it only runs the command.
log=$(mktemp)
trap 'rm -f "$log"' EXIT
{ "$@" 2>&1; echo $? > "$log.status"; } | tee "$log"
status=$(cat "$log.status")
rm -f "$log.status"
if [ "$status" != 0 ] && [ -n "$GITHUB_ACTIONS" ]; then
  # One message with everything, because GitHub shows only ten.
  sed -n '/failing tests:/,$p' "$log" | grep -vE '^ *at |node:internal|^ *$' | cut -c1-400 | head -n 150 | sed 's/%/%25/g' | awk '{ printf "%s%%0A", $0 }' | sed 's/^/::error::/'
  echo
fi
exit "$status"
