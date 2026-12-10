#!/usr/bin/env bash
# Drives the built tk binary's `tk az` commands against scripts/fakeaz, a fake
# Azure DevOps REST server, with a fake `az` first on PATH that prints a token
# and a temp AZURE_CONFIG_DIR whose defaults point at the fake server.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
fake_pid=
trap '[[ -n $fake_pid ]] && kill $fake_pid 2>/dev/null; rm -rf "$work"' EXIT
tk="$work/tk"
(cd "$root" && go build -o "$tk" ./cmd/tk && go build -o "$work/fakeaz" ./scripts/fakeaz)
"$work/fakeaz" -url-file "$work/url" >/dev/null &
fake_pid=$!
for _ in $(seq 50); do [[ -s $work/url ]] && break; sleep 0.1; done
api=$(cat "$work/url")

mkdir -p "$work/bin" "$work/azure/azuredevops"
cat >"$work/bin/az" <<SH
#!/bin/sh
echo "\$PPID \$*" >>"$work/az.log"
echo fake-token
SH
cat >"$work/browser" <<SH
#!/bin/sh
echo "\$1" >>"$work/opened"
SH
# The editor runs whatever edit.sh holds at the time, on the file tk opens.
cat >"$work/editor" <<SH
#!/bin/sh
bash "$work/edit.sh" "\$1"
SH
chmod +x "$work/bin/az" "$work/browser" "$work/editor"
printf '[defaults]\norganization = %s/acme\nproject = Shop\n' "$api" >"$work/azure/azuredevops/config"
export PATH="$work/bin:$PATH" AZURE_CONFIG_DIR="$work/azure" BROWSER="$work/browser"
export TK_DIR="$work/data" XDG_CONFIG_HOME="$work/config" NO_COLOR=1 VISUAL="$work/editor"
mkdir -p "$XDG_CONFIG_HOME/tk" && printf '[ui]\nicons = "plain"\n' >"$XDG_CONFIG_HOME/tk/config.toml"
jsonl="$TK_DIR/tk.jsonl"
fails=0
cd "$work"

check() { # name, actual, expected
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; echo "  want: $3"; echo "  got:  $2"; fails=$((fails + 1)); fi
}
# az runs tk az, keeps its output for the id check at the end, and squeezes
# column padding so expectations do not depend on title widths.
az() { "$tk" az "$@" 2>&1 | tee -a "$work/az-out" | sed -E 's/ {2,}/  /g; s/ +$//'; }
item() { curl -sf -X PUT "$api/__items/$1" -d "$2" >/dev/null; }
edit() { curl -sf -X PATCH "$api/__items/$1" -d "$2" >/dev/null; }
field() { curl -sf "$api/__items/$1" | jq -r ".$2"; }
patches() { curl -sf "$api/__log" | jq '[.[] | select(.method == "PATCH")] | length'; }
file() { cat "$TK_DIR/tasks/$(id_of "$1").md"; }
# tkedit runs tk edit with the editor doing $2 to the file, a sed script.
tkedit() { printf 'sed -i %q "$1"\n' "$2" >"$work/edit.sh"; "$tk" edit "$1" >/dev/null; }
id_of() { jq -r --arg t "$1" 'select(.table == "tasks" and .title == $t) | .id' "$jsonl"; }
tfield() { jq -r --arg t "$1" --arg f "$2" 'select(.table == "tasks" and .title == $t) | .[$f]' "$jsonl"; }

me=me@example.com
item 4301 "{\"type\":\"Task\",\"title\":\"Fix token race\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4302 "{\"type\":\"Bug\",\"title\":\"Load test checkout\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4305 "{\"type\":\"Task\",\"title\":\"Write ADR\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4310 "{\"type\":\"User Story\",\"title\":\"Login\",\"state\":\"Active\",\"assignedTo\":\"$me\",\"description\":\"<div>Sign in with a password.</div>\"}"
item 4311 "{\"type\":\"User Story\",\"title\":\"Signup\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4312 "{\"type\":\"Task\",\"title\":\"Deploy\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4313 "{\"type\":\"Bug\",\"title\":\"Cache bust\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4314 "{\"type\":\"Task\",\"title\":\"Old spike\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4320 "{\"type\":\"User Story\",\"title\":\"Rate limit docs\",\"state\":\"New\",\"assignedTo\":\"$me\",\"description\":\"<div>Document the <b>429</b> &amp; retry headers.</div><ul><li>per key</li><li>per IP</li></ul>\"}"
item 4330 "{\"type\":\"Task\",\"title\":\"Handover\",\"state\":\"Active\",\"assignedTo\":\"$me\"}"
item 4340 "{\"type\":\"Task\",\"title\":\"Old closed\",\"state\":\"Closed\",\"assignedTo\":\"$me\"}"
item 4345 "{\"type\":\"Task\",\"title\":\"Bob's card\",\"state\":\"Active\",\"assignedTo\":\"bob@example.com\"}"
item 4360 "{\"type\":\"Task\",\"title\":\"Retired\",\"state\":\"New\",\"assignedTo\":\"$me\"}"

check "ls lists my open cards" "$(az ls)" "◈ #4301 Fix token race  Active · Task
◈ #4302 Load test checkout  Active · Bug
◈ #4305 Write ADR  Active · Task
◈ #4310 Login  Active · User Story
◈ #4311 Signup  Active · User Story
◈ #4312 Deploy  Active · Task
◈ #4313 Cache bust  Active · Bug
◈ #4314 Old spike  Active · Task
◈ #4320 Rate limit docs  New · User Story
◈ #4330 Handover  Active · Task
◈ #4360 Retired  New · Task"
check "  signing in ran az once" "$(cut -d" " -f2- az.log)" "account get-access-token --resource 499b84ac-1321-427f-aa17-267ca6975798 --query accessToken --output tsv"

check "new with -p" "$(az new 4320 -p acme-api)" "added Rate limit docs (acme-api) from #4320"
check "  the card's description is the file body, as markdown" "$(file 'Rate limit docs')" "# Rate limit docs

Document the **429** & retry headers.

- per key
- per IP"
mkdir -p repo && (cd repo && "$tk" link acme-api >/dev/null)
check "new in a linked folder" "$(cd repo && az new '#4301' 4312 4313 4314)" "added Fix token race (acme-api) from #4301
added Deploy (acme-api) from #4312
added Cache bust (acme-api) from #4313
added Old spike (acme-api) from #4314"
check "new asks for the project elsewhere" "$(printf 'web\n' | az new 4310 4311)" "projects: acme-api
project [inbox]: added Login (web) from #4310
added Signup (web) from #4311"
check "new refuses a linked card" "$(az new 4310 -p web)" "tk: #4310: card #4310 is linked to \"Login\": already linked"
"$tk" add Load test -p acme-api >/dev/null
"$tk" add Architecture decision record -p acme-api >/dev/null
"$tk" add Handover notes -p web >/dev/null
"$tk" add Retired work -p web >/dev/null
check "link an existing task" "$(az link 4302 load test)" "linked Load test to #4302 Load test checkout"
az link 4305 architecture >/dev/null
az link 4330 handover >/dev/null
az link 4360 retired >/dev/null
check "link refuses a second card for a task" "$(az link 4345 load test)" "tk: that task is linked to card #4302: already linked"
check "ls marks linked cards" "$(az ls | grep -E '#4302|#4320')" "◈ #4302 Load test checkout  Active · Bug  linked: Load test
◈ #4320 Rate limit docs  New · User Story  linked: Rate limit docs"
check "a linked task takes the card's title" "$(az status)" "Azure: acme/Shop · 11 linked · last sync just now

Changes to pull:
  ↓ #4302 Load test checkout  title
  ↓ #4305 Write ADR  title
  ↓ #4330 Handover  title
  ↓ #4360 Retired  title"
check "  sync" "$(az sync)" "↓ #4302 Load test checkout  title
↓ #4305 Write ADR  title
↓ #4330 Handover  title
↓ #4360 Retired  title
synced 4 cards"
check "status with nothing changed" "$(az status)" "Azure: acme/Shop · 11 linked · last sync just now
nothing to sync"

# Change both sides. tk: done, blocked, a rename, a file edit and time logged.
# Azure: a rename, a description edit, Closed, Blocked and Removed, a
# reassignment, a deletion, a new card, and a conflicting state.
tkedit 'Fix token race' 's/^# Fix token race$/# Fix the token race/'
"$tk" done Fix the token race >/dev/null
"$tk" block "Load test" waiting on infra >/dev/null
"$tk" done Deploy >/dev/null
tkedit 'Write ADR' '$a\
\
Decide between **Kafka** and SQS.\
\
- cost\
- ops load'
"$tk" add Signup form -u Signup >/dev/null
"$tk" start Write ADR >/dev/null
"$tk" stop >/dev/null
edit 4310 '{"title":"Login with SSO","description":"<div>Sign in with <b>SSO</b>.</div><div>Keep the password form for admins.</div>"}'
edit 4311 '{"state":"Closed"}'
edit 4313 '{"state":"Blocked"}'
edit 4314 '{"state":"Removed"}'
edit 4330 '{"assignedTo":"bob@example.com"}'
edit 4312 '{"state":"New","title":"Deploy v2"}'
curl -sf -X DELETE "$api/__items/4360"
item 4350 "{\"type\":\"Task\",\"title\":\"Rate limit alerts\",\"state\":\"New\",\"assignedTo\":\"$me\"}"

check "status shows every section" "$(az status)" "Azure: acme/Shop · 11 linked · last sync just now

Changes to push (tk az sync):
  ↑ #4301 Fix the token race  title, state Active → Closed
  ↑ #4302 Load test checkout  state Active → Blocked
  ↑ #4305 Write ADR  description (+4 −0)
Changes to pull:
  ↓ #4310 Login with SSO  title, description (+3 −1)
  ↓ #4311 Signup  state Active → Closed  1 subtask still open
  ↓ #4312 Deploy v2  title
  ↓ #4313 Cache bust  state Active → Blocked
  ↓ #4314 Old spike  state Active → Removed
  ↓ #4330 Handover  assigned to someone else in Azure, tk task left alone
  ↓ #4360 Retired  deleted in Azure  tk az unlink to drop the link
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4312 Deploy v2  state (tk: done · Azure: New)
Untracked cards assigned to you (tk az new <card#>):
  #4350 Rate limit alerts  New · Task"

check "sync --dry-run lists the writes" "$(az sync --dry-run)" "↑ #4301 Fix the token race  title, state Active → Closed
↑ #4302 Load test checkout  state Active → Blocked
↑ #4305 Write ADR  description (+4 −0)
↓ #4310 Login with SSO  title, description (+3 −1)
↓ #4311 Signup  state Active → Closed  1 subtask still open
↓ #4312 Deploy v2  title
↓ #4313 Cache bust  state Active → Blocked
↓ #4314 Old spike  state Active → Removed
dry run: 8 cards to sync, nothing written
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4312 Deploy v2  state (tk: done · Azure: New)"
check "  and writes nothing" "$(patches) $(tfield Login title)" "0 Login"

check "sync" "$(az sync)" "↑ #4301 Fix the token race  title, state Active → Closed
↑ #4302 Load test checkout  state Active → Blocked
↑ #4305 Write ADR  description (+4 −0)
↓ #4310 Login with SSO  title, description (+3 −1)
↓ #4311 Signup  state Active → Closed  1 subtask still open
↓ #4312 Deploy v2  title
↓ #4313 Cache bust  state Active → Blocked
↓ #4314 Old spike  state Active → Removed
synced 8 cards
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4312 Deploy v2  state (tk: done · Azure: New)"
check "  pushed the tk rename and states" "$(field 4301 title) / $(field 4301 state) / $(field 4302 state)" "Fix the token race / Closed / Blocked"
check "  posted the block reason" "$(field 4302 'comments[0]')" "Blocked in tk: waiting on infra"
check "  pushed the edited file as the description" "$(field 4305 description)" "<div><p>Decide between <strong>Kafka</strong> and SQS.</p>
<ul>
<li>cost</li>
<li>ops load</li>
</ul></div>"
check "  never sent Completed Work" "$(curl -sf "$api/__log" | grep -c CompletedWork || true)" "0"
check "  every write tested the revision" "$(curl -sf "$api/__log" | jq -r '[.[] | select(.method == "PATCH") | .body | fromjson | .[0] | "\(.op) \(.path)"] | unique | .[]')" "test /rev"
login=$(id_of 'Login with SSO')
check "  renamed the tk task and rewrote its body under the heading" "$(file 'Login with SSO') / $(jq -r --arg id "$login" 'select(.table == "events" and .task == $id and .kind == "renamed") | .detail' "$jsonl")" "# Login with SSO

Sign in with **SSO**.

Keep the password form for admins. / Login"
check "  renamed the conflicting card's task, and left its state alone" "$(tfield 'Deploy v2' status) $(field 4312 state)" "done New"
check "  closed Signup and left its subtask open" "$(tfield Signup status) $(tfield 'Signup form' status)" "done open"
check "  blocked Cache bust" "$(tfield 'Cache bust' status) / $("$tk" blocked | grep -o 'blocked in Azure')" "blocked / blocked in Azure"
check "  cancelled Old spike with an event" "$(tfield 'Old spike' status) $(jq -r --arg id "$(id_of 'Old spike')" 'select(.table == "events" and .task == $id) | .kind' "$jsonl" | tail -n1)" "cancelled cancelled"
check "  left the reassigned task alone" "$(tfield Handover status)" "open"
check "  kept the conflicting state's base" "$(jq -r 'select(.table == "az_links" and .card == 4312) | "\(.base_state) \(.base_title)"' "$jsonl")" "Active Deploy v2"

n=$(patches)
after_sync=$(az status)
check "status right after sync" "$after_sync" "Azure: acme/Shop · 11 linked · last sync just now

Changes to pull:
  ↓ #4330 Handover  assigned to someone else in Azure, tk task left alone
  ↓ #4360 Retired  deleted in Azure  tk az unlink to drop the link
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4312 Deploy v2  state (tk: done · Azure: New)
Untracked cards assigned to you (tk az new <card#>):
  #4350 Rate limit alerts  New · Task"
check "sync again has nothing to do" "$(az sync)" "nothing to sync
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4312 Deploy v2  state (tk: done · Azure: New)"
check "  and writes nothing" "$(patches)" "$n"

check "sync --ours pushes tk's state" "$(az sync --ours)" "↑ #4312 Deploy v2  state New → Closed
synced 1 card"
check "  to Azure" "$(field 4312 state)" "Closed"

# A conflict on title and description, with the state changed in Azure only.
tkedit 'Rate limit docs' 's/^# Rate limit docs$/# Rate limit headers/; s/^- per IP$/- per IP\n- per user/'
edit 4320 '{"title":"Rate limit docs v2","state":"Active","description":"<div>Document the <b>429</b> response.</div>"}'
check "per-field conflict" "$(az status | grep -E '^[A-Z]|#4320')" "Azure: acme/Shop · 11 linked · last sync just now
Changes to pull:
  ↓ #4320 Rate limit docs v2  state New → Active
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4320 Rate limit docs v2  title (tk: \"Rate limit headers\" · Azure: \"Rate limit docs v2\"), description (edited on both sides)
Untracked cards assigned to you (tk az new <card#>):"
check "  sync writes the other field" "$(az sync)" "↓ #4320 Rate limit docs v2  state New → Active
synced 1 card
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4320 Rate limit docs v2  title (tk: \"Rate limit headers\" · Azure: \"Rate limit docs v2\"), description (edited on both sides)"
check "  and neither conflicting one" "$(field 4320 title) / $(tfield 'Rate limit headers' title) / $(field 4320 description)" "Rate limit docs v2 / Rate limit headers / <div>Document the <b>429</b> response.</div>"
check "sync --ours=title --theirs=desc" "$(az sync --ours=title --theirs=desc)" "↑ #4320 Rate limit headers  title
↓ #4320 Rate limit headers  description (+1 −5)
synced 1 card"
check "  pushed the title and pulled the description" "$(field 4320 title) / $(file 'Rate limit headers')" "Rate limit headers / # Rate limit headers

Document the **429** response."
check "  then nothing is left to sync" "$(az sync)" "nothing to sync"
check "sync refuses an unknown field" "$(az sync --ours=estimate)" "tk: unknown field \"estimate\": use title, state or desc"

# A state conflict settled the other way: done in tk, back to Active in Azure.
"$tk" done Load test >/dev/null
edit 4302 '{"state":"Active"}'
check "state conflict" "$(az status | grep '!')" "  ! #4302 Load test checkout  state (tk: done · Azure: Active)"
check "sync --theirs takes Azure's state" "$(az sync --theirs)" "↓ #4302 Load test checkout  state Blocked → Active
synced 1 card"
check "  and reopens the tk task" "$(tfield 'Load test checkout' status) $(field 4302 state)" "open Active"
check "  then nothing is left to sync" "$(az sync)" "nothing to sync"

# Azure reopens a cancelled task and closes it again.
edit 4314 '{"state":"New"}'
az sync >/dev/null
check "Proposed in Azure reopens a cancelled task" "$(tfield 'Old spike' status)" "open"
edit 4313 '{"state":"Active"}'
az sync >/dev/null
check "In Progress in Azure unblocks a task" "$(tfield 'Cache bust' status)" "open"
check "  and the next sync is empty" "$(az sync)" "nothing to sync"

check "open a named task's card" "$(az open nothing here; az open write adr)" "tk: no open task matches \"nothing here\"
opened #4305 Write ADR"
"$tk" start Write ADR >/dev/null
check "open with no task opens the running task's card" "$(az open)" "opened #4305 Write ADR"
"$tk" stop >/dev/null
check "  through BROWSER" "$(cat opened)" "$api/acme/Shop/_workitems/edit/4305
$api/acme/Shop/_workitems/edit/4305"
check "open an unlinked task" "$(az open handover; az unlink handover; az open handover)" "opened #4330 Handover
unlinked Handover from #4330
tk: Handover is not linked to a card"

check "unlink drops the deleted card from status" "$(az unlink retired; az status | grep -c '#4360' || true)" "unlinked Retired from #4360
0"

before=$("$tk" export)
check "export holds the links" "$(echo "$before" | jq -r 'select(.table == "az_links") | .card' | sort -n | paste -sd' ')" "4301 4302 4305 4310 4311 4312 4313 4314 4320"
check "restore rebuilds them" "$("$tk" restore)" "rebuilt tk.db from tk.jsonl; the old database is tk.db.bak"
check "  byte for byte" "$("$tk" export)" "$before"
check "  and status reads them" "$(az status | head -n1)" "Azure: acme/Shop · 9 linked · last sync just now"

# Take the data back to schema 4 as the installed phase 13 tk left it: links
# with base_pushed and no text bases, events without the cancelled kind, and
# tk.jsonl to match. The next tk run migrates it.
v4=$(mktemp -d "$work/v4.XXXX")
cp -r "$TK_DIR/." "$v4" && rm -f "$v4"/tk.db-wal "$v4"/tk.db-shm
python3 -I - "$v4/tk.db" <<'PY'
import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
db.executescript("""
CREATE TABLE az_v4 (
  task        TEXT PRIMARY KEY REFERENCES tasks(id),
  org         TEXT NOT NULL,
  project     TEXT NOT NULL,
  card        INTEGER NOT NULL,
  url         TEXT NOT NULL,
  base_rev    INTEGER NOT NULL,
  base_state  TEXT NOT NULL,
  base_title  TEXT NOT NULL,
  base_pushed INTEGER NOT NULL DEFAULT 0,
  synced_at   TEXT NOT NULL,
  UNIQUE (org, card)
);
INSERT INTO az_v4 SELECT task, org, project, card, url, base_rev, base_state, base_title, 5400, synced_at FROM az_links;
DROP TABLE az_links;
ALTER TABLE az_v4 RENAME TO az_links;
CREATE TABLE ev_v4 (
  seq    INTEGER PRIMARY KEY,
  task   TEXT NOT NULL,
  at     TEXT NOT NULL,
  kind   TEXT NOT NULL CHECK (kind IN ('created','renamed','moved','start','stop',
                                       'block','unblock','done','reopened')),
  detail TEXT NOT NULL DEFAULT ''
);
INSERT INTO ev_v4 SELECT * FROM events WHERE kind != 'cancelled';
DROP TABLE events;
ALTER TABLE ev_v4 RENAME TO events;
CREATE INDEX events_kind ON events (kind, seq);
PRAGMA user_version = 4;
""")
db.commit()
PY
jq -c 'if .table == "az_links" then del(.base_desc, .base_body) + {base_pushed: 5400} else . end | select(.kind != "cancelled")' "$jsonl" >"$v4/tk.jsonl"
check "a schema 4 database" "$(grep -c base_pushed "$v4/tk.jsonl")" "9"
# Both sides hold the same text, so the empty text base needs no write.
check "  migrates and keeps its links" "$(TK_DIR=$v4 az status)" "Azure: acme/Shop · 9 linked · last sync just now

Untracked cards assigned to you (tk az new <card#>):
  #4350 Rate limit alerts  New · Task"
check "  rewrites tk.jsonl without base_pushed" "$(grep -c base_pushed "$v4/tk.jsonl" || true) $(jq -s '[.[] | select(.table == "az_links" and .base_desc == "" and .base_body == "")] | length' "$v4/tk.jsonl")" "0 9"
check "  sync writes nothing and fills the text bases" "$(TK_DIR=$v4 az sync) / $(jq -s '[.[] | select(.table == "az_links" and .base_desc != "")] | length' "$v4/tk.jsonl")" "nothing to sync / 3"
check "  and restores from it" "$(TK_DIR=$v4 "$tk" restore)" "rebuilt tk.db from tk.jsonl; the old database is tk.db.bak"

ids=$(jq -r 'select(.table == "tasks") | .id' "$jsonl")
leaked=$(grep -owF -f <(echo "$ids") "$work/az-out" | sort -u | paste -sd' ' || true)
check "no tk id in any tk az output" "$leaked" ""
check "  card numbers are" "$(grep -o '#43[0-9][0-9]' "$work/az-out" | sort -u | paste -sd' ')" "#4301 #4302 #4305 #4310 #4311 #4312 #4313 #4314 #4320 #4330 #4350 #4360"
check "each tk az process ran az at most once" "$(cut -d' ' -f1 az.log | sort | uniq -d)" ""

if [[ $fails -gt 0 ]]; then
  echo "$fails failed"
  exit 1
fi
echo "all passed"
