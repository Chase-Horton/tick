#!/usr/bin/env bash
# Drives the `tk add` form in tmux and checks the database and task files.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
session=tkform$$
trap 'tmux kill-session -t $session 2>/dev/null; rm -rf "$work"' EXIT
tk="$work/tk"
(cd "$root" && go build -o "$tk" ./cmd/tk)
export TK_DIR="$work/data" XDG_CONFIG_HOME="$work/config"
fails=0

check() { # name, actual, expected
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; echo "  want: $3"; echo "  got:  $2"; fails=$((fails + 1)); fi
}
keys() { tmux send-keys -t "$session" "$@"; sleep 0.15; }
text() { tmux send-keys -t "$session" -l "$1"; sleep 0.15; }
pane() { tmux capture-pane -p -t "$session" | sed '/^$/d'; }
tasks() { "$tk" export | jq -c 'select(.table == "tasks") | {title, status, priority, due, estimate}'; }
file_of() { cat "$TK_DIR/tasks/$("$tk" export | jq -r --arg t "$1" 'select(.table == "tasks" and .title == $t) | .id').md"; }
form() { # starts a fresh form
  tmux kill-session -t "$session" 2>/dev/null || true
  tmux new-session -d -s "$session" -x 100 -y 20 "env TK_DIR=$TK_DIR XDG_CONFIG_HOME=$XDG_CONFIG_HOME bash --norc --noprofile"
  sleep 0.3
  keys "PS1='$ '; clear" Enter
  keys "$tk add" Enter
  sleep 0.5
}

"$tk" project add acme-api >/dev/null
fri=$(date -d 'next fri' +%F)

echo "# full flow: Enter through every field, Tab completes the project"
form
text "Write release notes"; keys Enter
text "ac"; keys Tab; keys Enter
text "cover the sqlite move"; keys Enter
keys h; keys Enter
text "fri"; keys Enter
text "1h30"
pane
check "estimate echoes as h:mm" "$(pane | grep '^estimate' | tr -s ' ')" "estimate 1h30 → 1:30"
keys Enter; sleep 0.4
pane
check "confirmation line" "$(pane | tail -n 2 | head -n 1)" "added Write release notes (acme-api)"
check "row" "$(tasks | tail -n 1)" "{\"title\":\"Write release notes\",\"status\":\"open\",\"priority\":\"h\",\"due\":\"$fri\",\"estimate\":90}"
check "file holds heading and description" "$(file_of 'Write release notes')" "# Write release notes

cover the sqlite move"

echo "# Ctrl+S on the first field saves at once, into the default project"
form
text "Quick one"; keys C-s; sleep 0.4
check "confirmation line" "$(pane | tail -n 2 | head -n 1)" "added Quick one (inbox)"
check "file" "$(file_of 'Quick one')" "# Quick one"

echo "# Esc cancels"
n=$(tasks | wc -l)
form
text "never saved"; keys Escape; sleep 0.4
check "no task created" "$(tasks | wc -l)" "$n"
check "back at the prompt, nothing printed" "$(pane | tail -n 2 | tr "\n" "|")" "$ $tk add|$|"

echo "# empty name blocks saving"
form
keys C-s
pane
check "inline message" "$(pane | grep -c 'a name is needed')" "1"
check "still no task" "$(tasks | wc -l)" "$n"
echo "# an unparseable due date blocks saving"
text "Has bad date"; keys Enter; keys Enter; keys Enter; keys Enter
text "someday"
check "dim ? beside the input" "$(pane | grep '^due' | tr -s ' ')" "due someday ?"
keys C-s
check "inline message" "$(pane | grep -c 'due date not understood')" "1"
check "still no task" "$(tasks | wc -l)" "$n"
keys Escape

if ((fails)); then echo "$fails checks failed"; exit 1; fi
echo "all checks passed"
