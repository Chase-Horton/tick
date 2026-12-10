#!/usr/bin/env bash
# Runs tk tree and tk agenda in tmux at 60, 80 and 120 columns, in both icon
# sets, and checks that no line wraps. Captures land in $out (default bin/widths).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
out=${out:-$root/bin/widths}
session=tkw$$
tmux() { command tmux -L "$session" -f /dev/null "$@"; }
trap 'tmux kill-server 2>/dev/null || true; rm -rf "$work"' EXIT
tk="$work/tk"
(cd "$root" && go build -o "$tk" ./cmd/tk)
export TK_DIR="$work/data" XDG_CONFIG_HOME="$work/config"
mkdir -p "$out" "$XDG_CONFIG_HOME/tk"
fails=0

"$tk" add Backend -p website-launch >/dev/null
"$tk" add Rate limiter -u Backend est:2h >/dev/null
"$tk" add API endpoints for the public pricing page and the partner portal -u Backend '!h' >/dev/null
"$tk" add Frontend -p website-launch >/dev/null
"$tk" add Wireframes for every screen in the new onboarding flow -u Frontend '!m' est:3h >/dev/null
"$tk" add Build pages -u Frontend >/dev/null
"$tk" seq Frontend >/dev/null
"$tk" add Write launch email to every customer on the beta list -p website-launch '!l' due:$(date -d yesterday +%F) '#comms' '#marketing' >/dev/null
"$tk" add Review analytics plan -p website-launch due:today '#data' >/dev/null
"$tk" add Fix token refresh race in the mobile client -p a-project-with-a-rather-long-name '!h' due:tomorrow '#backend' >/dev/null
"$tk" add Load test checkout -p a-project-with-a-rather-long-name >/dev/null
"$tk" block 'API endpoints' waiting on business sign-off from the pricing committee >/dev/null
"$tk" start Wireframes >/dev/null

for icons in plain nerd; do
  printf '[ui]\nicons = "%s"\n' "$icons" >"$XDG_CONFIG_HOME/tk/config.toml"
  for w in 60 80 120; do
    for layout in tree agenda; do
      tmux kill-session -t "$session" 2>/dev/null || true
      tmux new-session -d -s "$session" -x "$w" -y 50 "env TK_DIR=$TK_DIR XDG_CONFIG_HOME=$XDG_CONFIG_HOME $tk $layout; sleep 5"
      sleep 0.4
      f="$out/$layout-$icons-$w.txt"
      tmux capture-pane -p -J -t "$session" | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}' >"$f"
      widest=$(LC_ALL=C.UTF-8 wc -L <"$f")
      if ((widest > w)); then
        echo "FAIL $layout $icons at $w columns: a line is $widest wide"; fails=$((fails + 1))
      else
        echo "ok   $layout $icons at $w columns: widest line $widest, $(wc -l <"$f") lines"
      fi
    done
  done
done
if ((fails)); then exit 1; fi
echo "all widths fit"
