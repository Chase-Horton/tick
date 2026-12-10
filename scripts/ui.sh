#!/usr/bin/env bash
# Drives `tk ui` in a private tmux server with send-keys, captures the pane after
# each step into $out (default bin/ui), and checks the database.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
out=${out:-$root/bin/ui}
sock=tkui$$
tmux() { command tmux -L "$sock" -f /dev/null "$@"; }
trap 'tmux kill-server 2>/dev/null || true; rm -rf "$work"' EXIT
tk="$work/tk"
(cd "$root" && go build -o "$tk" ./cmd/tk)
export TK_DIR="$work/data" XDG_CONFIG_HOME="$work/config"
mkdir -p "$out" "$XDG_CONFIG_HOME/tk"
rm -f "$out"/*.txt
printf '[ui]\nicons = "plain"\n' >"$XDG_CONFIG_HOME/tk/config.toml"
fails=0
step=0

check() { # name, actual, expected
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; echo "  want: $3"; echo "  got:  $2"; fails=$((fails + 1)); fi
}
keys() { tmux send-keys -t ui "$@"; sleep 0.25; }
text() { tmux send-keys -t ui -l "$1"; sleep 0.25; }
snap() { # name: saves the plain pane
  step=$((step + 1))
  tmux capture-pane -p -t ui >"$out/$(printf %02d $step)-$1.txt"
}
pane() { tmux capture-pane -p -t ui; }
# cursor prints the plain text of the row drawn in the accent background.
cursor() { tmux capture-pane -p -e -t ui | grep -F $'48;2;250;179;135m' | head -n 1 | LC_ALL=C.UTF-8 sed -E 's/\x1b\[[0-9;]*m//g; s/^.*(├─|╰─) //; s/│.*//; s/ +$//'; }
field() { "$tk" export | jq -r --arg t "$1" --arg f "$2" 'select(.table == "tasks" and .title == $t) | .[$f]'; }

"$tk" add First task -p acme-api '!h' due:tomorrow >/dev/null
"$tk" add Second task -p acme-api '#docs' >/dev/null
"$tk" add Third task -p acme-api est:1h >/dev/null
"$tk" add Backend -p acme-api >/dev/null
"$tk" add Login -u Backend >/dev/null
"$tk" add Signup -u Backend >/dev/null
"$tk" add Book dentist >/dev/null
printf '# First task\n\nSome **bold** text and `code`.\n\n- item one\n- item two\n' >"$TK_DIR/tasks/$("$tk" export | jq -r 'select(.title == "First task") | .id').md"
cat >"$work/editor" <<'SH'
#!/bin/sh
echo "edited by the test editor" >>"$1"
SH
cat >"$work/browser" <<SH
#!/bin/sh
echo "\$1" >>"$work/opened"
SH
chmod +x "$work/editor" "$work/browser"
# Link Login to Azure Boards card #4310 through tk.jsonl and tk restore, so the
# panel needs no Azure server.
login=$("$tk" export | jq -r 'select(.table == "tasks" and .title == "Login") | .id')
card="{\"table\":\"az_links\",\"task\":\"$login\",\"org\":\"https://dev.azure.com/acme\",\"project\":\"Shop\",\"card\":4310,\"url\":\"https://dev.azure.com/acme/Shop/_workitems/edit/4310\",\"base_rev\":1,\"base_state\":\"Active\",\"base_title\":\"Login\",\"synced_at\":\"2026-12-09T10:00:00Z\",\"base_desc\":\"\",\"base_body\":\"\"}"
"$tk" export | awk -v row="$card" '/^\{"table":"events"/ && !done { print row; done = 1 } { print }' >"$work/linked.jsonl"
mv "$work/linked.jsonl" "$TK_DIR/tk.jsonl" && "$tk" restore >/dev/null

tmux new-session -d -s ui -x 120 -y 24 "env TK_DIR=$TK_DIR XDG_CONFIG_HOME=$XDG_CONFIG_HOME VISUAL=$work/editor EDITOR=$work/editor BROWSER=$work/browser $tk ui"
sleep 0.8
snap start
check "starts on the first task" "$(cursor)" "○ First task  ⇈  tomorrow  ≣"
check "projects pane open outside a linked folder" "$(pane | grep -c 'projects (2)')" "1"

keys j; snap j
check "j moves down" "$(cursor)" "○ Second task  # docs"
keys k; snap k
check "k moves up" "$(cursor)" "○ First task  ⇈  tomorrow  ≣"

keys j; keys j; keys x; snap jjx
check "j j x completes the third task" "$(field 'Third task' status)" "done"
check "  it stays listed as done today" "$(cursor)" "✔ Third task  ◷ 0:00/1:00  today"

keys o; text "Inline added"; snap o-typing
check "o shows an inline input below the cursor" "$(pane | grep -c '› Inline added')" "1"
keys Enter; snap o-saved
check "o adds a task" "$(field 'Inline added' status)" "open"
check "  after the cursor's task" "$("$tk" export | jq -r 'select(.table == "tasks" and .parent == null and .title != "Book dentist") | "\(.position) \(.title)"' | sort -n | cut -d' ' -f2- | paste -sd,)" "First task,Second task,Third task,Inline added,Backend"
check "  and the cursor is on it" "$(cursor)" "○ Inline added"

id=$("$tk" export | jq -r 'select(.title == "Inline added") | .id')
keys d; keys d; snap dd
check "dd deletes without asking" "$(field 'Inline added' status)" ""
check "  the file goes to trash" "$(ls "$TK_DIR/trash")" "$id.md"
keys u; snap u
check "u restores it" "$(field 'Inline added' status) $(field 'Inline added' id)" "open $id"
check "  with its file" "$(cat "$TK_DIR/tasks/$id.md")" "# Inline added"

keys '\'; snap swap
check "\\ hides the projects pane" "$(pane | grep -c 'projects (2)')" "0"
check "  and shows the preview" "$(pane | grep -c '# Inline added')" "1"
keys '\'; snap swap-back
check "\\ again brings projects back" "$(pane | grep -c 'projects (2)')" "1"
keys p; snap preview-on
check "p shows the preview" "$(pane | grep -c '# Inline added')" "1"
keys p; snap preview-off
check "p hides it" "$(pane | grep -c '# Inline added')" "0"

before=$(cursor)
keys e; sleep 0.5; snap after-editor
check "e runs the editor on the file" "$(tail -n 1 "$TK_DIR/tasks/$id.md")" "edited by the test editor"
check "  and returns to the same cursor" "$(cursor | cut -d' ' -f1-3)" "$(cut -d' ' -f1-3 <<<"$before")"

keys k; keys k; snap on-second
check "cursor on Second task" "$(cursor)" "○ Second task  # docs"
keys b; text "waiting on bob"; snap block-prompt
check "b asks for a reason" "$(pane | tail -n 1 | grep -o 'blocked because: waiting on bob')" "blocked because: waiting on bob"
keys Enter; snap blocked
check "b blocks" "$(field 'Second task' status)" "blocked"
check "  with the reason in the event" "$("$tk" export | jq -r 'select(.table == "events" and .kind == "block") | .detail')" "waiting on bob"
check "  and the row shows it" "$(cursor)" "⊘ Second task  blocked 0d · waiting on bob"

keys G; keys k; keys k; snap on-backend
check "cursor on Backend" "$(cursor)" "☰ Backend ○ 0/2"
keys '='; snap seq
check "= turns sequence on" "$(field Backend sequential)" "1"
check "  later steps wait" "$(pane | grep -o '⧗ Signup  after step 1')" "⧗ Signup  after step 1"

# Another shell starts a timer; the panel polls data_version once a second.
"$tk" start Login >/dev/null
t0=$(date +%s%N)
seen=""
while (( ($(date +%s%N) - t0) / 1000000 < 2000 )); do
  if pane | grep -q '▶ Login'; then seen=$(( ($(date +%s%N) - t0) / 1000000 )); break; fi
  sleep 0.05
done
snap external-start
check "tk start from another shell shows within 2 s (${seen:-never} ms)" "$([[ -n $seen ]] && echo yes)" "yes"

keys p; snap wide
check "at 120 columns projects and preview both show" "$(pane | head -n 1 | grep -o '│' | wc -l | tr -d ' ')" "2"
tmux resize-window -t ui -x 80 -y 24; sleep 0.4; snap 80-columns
check "at 80 columns the preview gives way" "$(pane | head -n 1 | grep -o '│' | wc -l | tr -d ' ')" "1"
widest=$(pane | LC_ALL=C.UTF-8 wc -L | tr -d ' ')
check "  and no line wraps (widest $widest)" "$((widest < 80))" "1"
tmux resize-window -t ui -x 50 -y 24; sleep 0.4; snap 50-columns
check "below 60 columns only the tree shows" "$(pane | head -n 1 | grep -c '│')" "0"

# The rest of the keymap, back at full width.
tmux resize-window -t ui -x 120 -y 24; sleep 0.4
parent_of() { local p; p=$(field "$1" parent); [[ $p == null || -z $p ]] && echo top || "$tk" export | jq -r --arg id "$p" 'select(.id == $id) | .title'; }
keys g; keys g; snap gg
check "gg goes to the top" "$(cursor)" "○ First task  ⇈  tomorrow  ≣"
keys c; keys C-u; text "Renamed first"; keys Enter; snap c
check "c renames inline" "$(field 'Renamed first' status)" "open"
check "  and rewrites the heading" "$(head -n 1 "$TK_DIR/tasks/$(field 'Renamed first' id).md")" "# Renamed first"
keys J; snap J
check "J moves down" "$(field 'Renamed first' position)" "1"
keys '>'; snap indent
check "> indents under the task above" "$(parent_of 'Renamed first')" "Second task"
keys '<'; snap outdent
check "< outdents" "$(parent_of 'Renamed first') $(field 'Renamed first' position)" "top 1"
keys K; snap K
check "K moves up" "$(field 'Renamed first' position)" "0"
keys s; snap start
check "s starts the timer" "$("$tk" status | cut -d' ' -f1-3)" "Renamed first (acme-api)"
keys s; snap stop
check "s again stops it" "$("$tk" status)" "idle"
keys i; keys Enter; keys Enter; keys Enter; keys Enter; keys Enter; text "45m"; snap i-form
check "i opens the form with the estimate field" "$(pane | grep -o 'estimate *45m *→ 0:45' | tr -s ' ')" "estimate 45m → 0:45"
keys Enter; snap i-saved
check "  saving sets the estimate" "$(field 'Renamed first' estimate)" "45"
keys /; text "Signup"; keys Enter; snap search
check "/ finds a task" "$(cursor)" "② ⧗ Signup  after step 1"
keys f; snap fold
check "f folds the parent" "$(pane | grep -c '⧗ Signup')" "0"
check "  and the cursor moves to it" "$(tmux capture-pane -p -e -t ui | grep -F $'48;2;250;179;135m' | sed -E 's/\x1b\[[0-9;]*m//g' | grep -o '▸≡ Backend')" "▸≡ Backend"
keys f; snap unfold
check "f again unfolds" "$(pane | grep -c '⧗ Signup')" "1"
keys Escape; keys /; text "Third"; keys Enter; keys m; text "inbox"; keys Enter; snap moved
check "m moves a task to another project" "$("$tk" export | jq -r --arg p "$(field 'Third task' project)" 'select(.table == "projects" and .id == $p) | .name')" "inbox"
check "  with a moved event" "$("$tk" export | jq -r 'select(.table == "events" and .kind == "moved") | .kind')" "moved"
keys /; keys C-u; text "Login"; keys Enter; snap on-login
check "a linked task shows its card" "$(cursor)" "① ○ Login  ◈ #4310"
check "  and the detail line too" "$(pane | tail -n 2 | head -n 1 | grep -o '◈ #4310')" "◈ #4310"
keys g; keys x; snap gx
check "gx opens the card in the browser" "$(cat "$work/opened")" "https://dev.azure.com/acme/Shop/_workitems/edit/4310"
check "  and says so" "$(pane | tail -n 1 | grep -o 'opened #4310')" "opened #4310"
keys Tab; snap notes
check "tab shows the notes tree" "$(pane | grep -c 'no notes: o writes one')" "1"
keys o; sleep 0.5; snap note-written
check "o in notes writes a note in the editor" "$("$tk" export | jq -r 'select(.table == "notes") | .title')" "edited by the test editor"
keys Tab
keys h; keys o; text "side"; keys Enter; snap project-added
check "projects pane: o adds a project" "$(pane | grep -c '◆ side *0/0 │')" "1"
keys '?'; snap help
check "? shows the keys" "$(pane | grep -c 'tk ui keys')" "1"
keys x; keys q; sleep 0.3
check "q quits" "$(tmux has-session -t ui 2>/dev/null && echo running || echo gone)" "gone"
check "no capture shows an id" "$(grep -lwE "$("$tk" export | jq -r 'select(.id) | .id' | paste -sd'|')" "$out"/*.txt || true)" ""

if ((fails)); then echo "$fails checks failed"; exit 1; fi
echo "all checks passed"
