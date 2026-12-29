#!/bin/bash
# run.sh TIME [NAME]: random use of the page in a browser, such as run.sh 5m.
# Everything runs without a network and without the user's home. RESULTS is
# where the trace goes, BOMBADIL a directory with node_modules, PLANT a script
# that changes the copied page first, STOP=1 ends at the first broken rule.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) top=$(cd "$here/../.." && pwd)
limit=$1 name=${2:-run}
work=$(mktemp -d "${TMPDIR:-/tmp}/browser.XXXX"); trap 'rm -rf "$work"' EXIT
results=${RESULTS:-$work/results}; mkdir -p "$results" "$work/wails" "$work/home" "$work/tmp"
cp -r "$top/design" "$work/"; cp -r "$top/wails/frontend" "$work/wails/" 2> /dev/null || true
rm -rf "$work/wails/frontend/"{node_modules,dist}; ln -s "$(realpath "$top/wails/frontend/node_modules")" "$work/wails/frontend/node_modules"
cp "$here/core.js" "$work/wails/frontend/src/core.js"
[ -z "${PLANT:-}" ] || (cd "$work/wails/frontend/src" && bash -c "$PLANT")
(cd "$work/wails/frontend" && npx vite build --logLevel warn)
(cd "$top" && go build -o "$work/browser" ./tests/browser)
cp "$here/rules.ts" "$work/"; ln -s "$BOMBADIL/node_modules" "$work/node_modules"
cat > "$work/inside.sh" <<'INSIDE'
cd "$WORK"
./browser -page wails/frontend/dist -root "$WORK/world" > log 2>&1 &
for _ in $(seq 200); do grep -q ready log && break; sleep .1; done
code=0
npx bombadil browser test --headless --no-sandbox --no-screenshots --width 1200 --height 760 --time-limit "$LIMIT" ${STOP:+--exit-on-violation} \
  --output-path "$RESULTS/$NAME.bin" --output-path-overwrite http://127.0.0.1:18990/ rules.ts > "$RESULTS/$NAME.log" 2>&1 || code=$?
python3 - "$RESULTS/$NAME.used" <<'PY'
import json, sys, urllib.request
used = json.load(urllib.request.urlopen("http://127.0.0.1:18990/used", timeout=5))
open(sys.argv[1], "w").write("".join(f"{n:6} {name}\n" for name, n in sorted(used.items(), key=lambda one: -one[1])))
PY
kill %1; wait %1 || true
cp log "$RESULTS/$NAME.world"
exit $code
INSIDE
code=0
bwrap --ro-bind / / --dev /dev --proc /proc --tmpfs /run --tmpfs /tmp --bind "$work" "$work" --bind "$results" "$results" \
  --unshare-net --unshare-pid --die-with-parent --setenv HOME "$work/home" --setenv XDG_CONFIG_HOME "$work/home/config" \
  --setenv TMPDIR "$work/tmp" --unsetenv STHOMEDIR --unsetenv STCONFDIR \
  --setenv WORK "$work" --setenv RESULTS "$results" --setenv NAME "$name" --setenv LIMIT "$limit" bash "$work/inside.sh" || code=$?
echo "$name: exit $code, $(grep -oE '[A-Za-z0-9_]+ was violated' "$results/$name.log" | sort | uniq -c | tr '\n' ';')"
exit $code
