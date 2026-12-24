# Prints the version a local build reports: the nearest tag without its
# leading v, with git describe's distance and dirty mark after it, or
# 0.0.0+<commit> when no tag reaches HEAD. Release CI never runs this; it
# passes the pushed tag itself.
set -eu
v=$(git describe --tags --always --dirty 2>/dev/null || echo unknown)
v=${v#v}
case "$v" in
[0-9]*) ;;
*) v="0.0.0+$v" ;;
esac
printf '%s\n' "$v"
