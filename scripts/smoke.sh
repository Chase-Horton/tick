#!/usr/bin/env bash
# Drives the built tk binary on a scratch data folder and checks output, files and tk.jsonl.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tk="$work/tk"
(cd "$root" && go build -o "$tk" ./cmd/tk)
export TK_DIR="$work/data" XDG_CONFIG_HOME="$work/config" NO_COLOR=1
unset VISUAL EDITOR
jsonl="$TK_DIR/tk.jsonl"
today=$(date +%F)
fails=0
cd "$work"

check() { # name, actual, expected
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; echo "  want: $3"; echo "  got:  $2"; fails=$((fails + 1)); fi
}
match() { # name, actual, regex
  if [[ "$2" =~ $3 ]]; then echo "ok   $1"; else echo "FAIL $1"; echo "  want /$3/"; echo "  got:  $2"; fails=$((fails + 1)); fi
}
id_of() { jq -r --arg t "$1" 'select(.table == "tasks" and .title == $t) | .id' "$jsonl"; }
task() { jq -c --arg t "$1" 'select(.table == "tasks" and .title == $t) | del(.table, .id, .project, .parent, .created, .position)' "$jsonl"; }
clock() { jq -r 'select(.table == "events" and (.kind == "start" or .kind == "stop")) | "\(.kind) \(.task)"' "$jsonl"; }
lastclock() { clock | tail -n 1; }
nclock() { clock | wc -l | tr -d ' '; }
lastevent() { jq -r --arg k "$1" 'select(.table == "events" and .kind == $k) | "\(.kind) \(.task) \(.detail)"' "$jsonl" | tail -n 1; }

check "config prints TK_DIR" "$("$tk" config)" "$TK_DIR"
match "version" "$("$tk" --version)" '^tk [0-9]'

check "add with inline tokens" "$("$tk" add Fix token refresh race -p acme-api '!h' due:2026-12-10 @tomorrow '#backend')" "added Fix token refresh race (acme-api)"
check "add stores the tokens" "$(task 'Fix token refresh race')" \
  "{\"sequential\":0,\"title\":\"Fix token refresh race\",\"status\":\"open\",\"priority\":\"h\",\"due\":\"2026-12-10\",\"planned\":\"$(date -d tomorrow +%F)\",\"tags\":\"backend\"}"
a=$(id_of 'Fix token refresh race')
check "add writes the task file" "$(cat "$TK_DIR/tasks/$a.md")" "# Fix token refresh race"
check "add defaults to inbox" "$("$tk" add write standup notes)" "added write standup notes (inbox)"
b=$(id_of 'write standup notes')
"$tk" add review standup slides >/dev/null

check "ls lists open tasks without ids" "$("$tk" ls)" "acme-api
  ☐ Fix token refresh race  !h  due 2026-12-10  @$(date -d tomorrow +%F)  #backend
inbox
  ☐ write standup notes
  ☐ review standup slides"
check "tk alone is ls" "$("$tk")" "$("$tk" ls)"

check "start by query" "$("$tk" start token)" "started Fix token refresh race (acme-api)"
check "start writes one event" "$(lastclock)" "start $a"
check "status --short" "$("$tk" status --short)" "Fix token refr… 0:00"
n=$(nclock)
"$tk" start "$a" >/dev/null
check "start twice writes nothing" "$(nclock)" "$n"
match "ls marks the running task" "$("$tk" ls acme-api | sed -n 2p)" '^  ▶ Fix token refresh race' 

check "pause" "$("$tk" pause)" "stopped Fix token refresh race after 0:00"
check "pause writes stop" "$(lastclock)" "stop $a"
check "status --short when idle is empty" "$("$tk" status --short)" ""
check "pause while idle" "$("$tk" pause)" "idle"
check "pause while idle writes nothing" "$(nclock)" "$((n + 1))"
check "resume" "$("$tk" resume)" "started Fix token refresh race"
check "resume writes start" "$(lastclock)" "start $a"

check "picker chooses from stdin" "$(echo 1 | "$tk" start standup 2>/dev/null)" "started write standup notes (inbox)"
check "picker shows titles, not ids" "$(echo 1 | "$tk" start standup 2>&1 >/dev/null | head -n 2)" "  1  write standup notes  inbox
  2  review standup slides  inbox"
check "switching task stops the other" "$(clock | tail -n 2 | tr '\n' ,)" "stop $a,start $b,"

# A sequence group: Backend -> API endpoints, Auth, Deploy.
"$tk" add Backend -p acme-api >/dev/null
for t in "API endpoints" Auth Deploy; do "$tk" add "$t" -u Backend >/dev/null; done
check "seq on" "$("$tk" seq Backend)" "sequence on: Backend"
check "seq stored" "$(task Backend | jq .sequential)" "1"
check "start on a sequence starts its current step" "$("$tk" start Backend)" "started API endpoints (acme-api)"
check "block with reason" "$("$tk" block "$(id_of 'API endpoints')" waiting on bob)" "stopped API endpoints after 0:00
blocked API endpoints: waiting on bob"
check "block event holds the reason" "$(lastevent block)" "block $(id_of 'API endpoints') waiting on bob"
check "blocked step makes the group red, later steps wait" "$("$tk" ls acme-api | tail -n 4)" "  ☐ Backend seq  blocked 0d
    ☐ API endpoints  blocked 0d
    ⧗ Auth
    ⧗ Deploy"
check "start on a waiting step warns" "$("$tk" start Auth 2>&1 >/dev/null)" "tk: warning: Auth is waiting on an earlier step"
check "unblock" "$("$tk" unblock "$(id_of 'API endpoints')")" "unblocked API endpoints"
check "unblock stored" "$(task 'API endpoints' | jq -r .status)" "open"
check "seq off" "$("$tk" seq Backend)" "sequence off: Backend"

set +e
err=$("$tk" done Backend 2>&1 </dev/null); code=$?
set -e
check "done on a parent without -y off a TTY exits 1" "$code:$err" '1:tk: "Backend" has 3 open subtasks; pass -y to complete them too'
check "done on a parent with -y stops the timer" "$("$tk" done Backend -y)" "stopped Auth after 0:00
done Backend"
check "done completes the subtasks" "$(jq -r 'select(.table == "tasks" and .project == "'"$(jq -r 'select(.table=="projects" and .name=="acme-api") | .id' "$jsonl")"'") | .status' "$jsonl" | sort | uniq -c | tr -s ' ')" " 4 done
 1 open"
check "done today stays listed" "$("$tk" ls acme-api | tail -n 4)" "  ✔ Backend
    ✔ API endpoints
    ✔ Auth
    ✔ Deploy"
check "done by id" "$("$tk" done "$a")" "done Fix token refresh race"

# tk edit: an editor that rewrites the heading renames the task.
cat >"$work/editor" <<'SH'
#!/bin/sh
sed -i '1s/.*/# write the standup notes/' "$1"
printf 'notes body\n' >>"$1"
SH
chmod +x "$work/editor"
check "edit renames from the heading" "$(EDITOR="$work/editor" "$tk" edit "$b")" "renamed write standup notes to write the standup notes"
check "edit: db title" "$(jq -r --arg id "$b" 'select(.table == "tasks" and .id == $id) | .title' "$jsonl")" "write the standup notes"
check "edit: renamed event keeps the old title" "$(lastevent renamed)" "renamed $b write standup notes"
check "edit: file keeps the body" "$(cat "$TK_DIR/tasks/$b.md")" "# write the standup notes
notes body"
rm "$TK_DIR/tasks/$b.md"
check "edit recreates a missing file" "$(EDITOR=true "$tk" edit "$b"; cat "$TK_DIR/tasks/$b.md")" "# write the standup notes"
check "edit with no argument opens the running task" "$("$tk" start "$b" >/dev/null; EDITOR=echo "$tk" edit; "$tk" stop >/dev/null)" "$TK_DIR/tasks/$b.md"

check "project add" "$("$tk" project add side)" "added project side"
"$tk" add read paper -p side >/dev/null
check "project rename" "$("$tk" project rename side reading)" "renamed project side to reading"
check "project rename moves tasks" "$("$tk" ls reading)" "reading
  ☐ read paper"
p=$(id_of 'read paper')
set +e
err=$("$tk" project rm reading 2>&1 </dev/null); code=$?
set -e
check "project rm with open tasks needs -y" "$code:$err" "1:tk: project reading has 1 open tasks; pass -y to delete it"
check "project rm -y" "$("$tk" project rm reading -y)" "removed project reading; 1 task files moved to trash/"
check "project rm keeps the text in trash" "$(cat "$TK_DIR/trash/$p.md")" "# read paper"

match "time by project" "$("$tk" time)" "total"
match "time by task names tasks" "$("$tk" time --week --by task)" "total"
match "time by day" "$("$tk" time --month --by day)" "total"

# Links: a folder linked to acme-api shows it in full and the others as one line.
mkdir -p "$work/repo/sub"
cd "$work/repo"
check "link" "$("$tk" link acme-api)" "linked $work/repo to acme-api"
cd sub
check "add in a linked folder lands in the project" "$("$tk" add linked thing)" "added linked thing (acme-api)"
check "tk in a linked folder" "$("$tk")" "acme-api
  ✔ Fix token refresh race  !h  due 2026-12-10  @$(date -d tomorrow +%F)  #backend
  ✔ Backend
    ✔ API endpoints
    ✔ Auth
    ✔ Deploy
  ☐ linked thing
inbox [2/2]"
match "tk -A shows every project in full" "$("$tk" -A)" $'\ninbox\n  ☐ write the standup notes'
check "unlink from a subfolder is a no-op" "$("$tk" unlink)" "$work/repo/sub has no link"
cd ..
check "unlink" "$("$tk" unlink)" "unlinked $work/repo"
check "add after unlink goes to inbox" "$("$tk" add after unlink)" "added after unlink (inbox)"
cd "$work"

set +e
err=$("$tk" add bad due:someday 2>&1 >/dev/null); code=$?
set -e
check "bad date exits 1" "$code" "1"
check "bad date message on stderr" "$err" 'tk: bad date "due:someday", want YYYY-MM-DD, today, tomorrow, a weekday or +Nd'

# Two shells race start, stop and resume 100 times each.
race() {
  for i in $(seq 100); do
    case $((RANDOM % 3)) in
      0) "$tk" start "$1" ;;
      1) "$tk" stop ;;
      2) "$tk" resume ;;
    esac >/dev/null 2>>"$work/race.err" || echo "exit $? on op $i" >>"$work/race.err"
  done
}
c=$(id_of 'review standup slides')
race "$b" & race "$c" & wait
check "raced commands all succeed" "$(cat "$work/race.err" 2>/dev/null)" ""
# Sessions overlap if a start lands while another runs or a stop names the wrong
# task, or if time goes backwards from one clock event to the next.
overlaps() {
  awk '{ cmd = "date -d " $3 " +%s"; cmd | getline t; close(cmd)
         if (t < prev) bad++; prev = t
         if ($1 == "start") { if (run != "") bad++; run = $2 } else { if (run != $2) bad++; run = "" } }
       END { print bad + 0 }'
}
check "overlap check catches a start while running" "$(printf 'start a 2026-12-09T09:00:00Z\nstart b 2026-12-09T09:01:00Z\n' | overlaps)" "1"
check "overlap check catches time going backwards" "$(printf 'start a 2026-12-09T09:00:00Z\nstop a 2026-12-09T08:59:00Z\n' | overlaps)" "1"
overlap=$(jq -r 'select(.table == "events" and (.kind == "start" or .kind == "stop")) | "\(.kind) \(.task) \(.at)"' "$jsonl" | overlaps)
check "raced sessions do not overlap ($(nclock) clock events)" "$overlap" "0"
check "tk.jsonl parses" "$(jq -e . "$jsonl" >/dev/null && echo yes)" "yes"
check "tk.jsonl matches a fresh export" "$("$tk" export | cmp - "$jsonl" && echo same)" "same"

cp "$jsonl" "$work/before.jsonl"
check "restore" "$("$tk" restore)" "rebuilt tk.db from tk.jsonl; the old database is tk.db.bak"
check "restored database exports the same bytes" "$("$tk" export | cmp - "$work/before.jsonl" && echo same)" "same"
check "restored database lists the same tasks" "$("$tk" ls inbox | head -n 1)" "inbox"

if ((fails)); then echo "$fails checks failed"; exit 1; fi
echo "all checks passed"
