#!/usr/bin/env bash
# Every test: the Go ones, then the ones that need a running server.
#
#   just test live
#
# The second half is here because an API rule is not a function you can call.
# Everything runs against a throwaway data directory on its own port.
#
# What it is really guarding: nothing supplies the workspace boundary any more, so
# every collection is insecure until its rule says which workspace it belongs to.
# The >>> lines are the ones that would be security bugs rather than wrong answers.
#
# These want to be Go tests eventually — PocketBase ships a `tests` package for
# exactly this. Some have moved: the checks for the reshape (flow log, forge
# webhooks, cycles and flow, thread templates, feature tiers, the instance
# language) now live in internal/apitest as Go tests through the real router.
# The rest are curl until somebody moves them.
set -uo pipefail
cd "$(dirname "$0")/.."

echo "==> simulated fury gateway"
PYTHONDONTWRITEBYTECODE=1 python3 scripts/lab/test_fury_receiver.py || exit 1

echo "==> go test"
# 60m: internal/bubble and apitest each take ~30m under -race (every test boots
# PocketBase through all the migrations), past go's default of 10m and the old 30m.
go test -race -timeout 60m ./... || exit 1

echo "==> live"
# The port, and with it the data directory.
#
# A fixed one was enough while this only ran on the author's machine. On a
# shared runner — a VM serving several repositories — two suites on the same
# port step on each other, and the failure looks like the code's. Whoever shares
# a machine sets `BUBBLE_TEST_PORT` and gets their own port and their own directory.
PORT=${BUBBLE_TEST_PORT:-8099}
D=${TMPDIR:-/tmp}/bubble-test-data-$PORT
B=./dist/bubble
API=http://127.0.0.1:$PORT
R=${TMPDIR:-/tmp}/bubble-test-repos-$PORT

# Kill only OUR leftover, matched by the test port — never a bare
# `pkill -f "bubble serve"`.
#
# That pattern matches every server on the machine, including the one somebody is
# looking at in a browser. It ran at the start AND in the trap, so every
# `just test` took down a running `just dev` twice. The tests are supposed to be
# invisible to whoever is working.
pkill -f "bubble serve.*$PORT" 2>/dev/null; sleep 0.3
rm -rf "$D" "$R"
[[ -x "$B" ]] || scripts/build.sh

pass=0; fail=0
ok(){ echo "  PASS  $1"; pass=$((pass+1)); }
no(){ echo "  FAIL  $1  -> $2"; fail=$((fail+1)); }
chk(){ if [ "$2" = "$3" ]; then ok "$1"; else no "$1" "expected $3, got $2"; fi; }

"$B" superuser upsert root@bubble.test rootrootroot --dir "$D" >/dev/null 2>&1
BUBBLE_REPOS="$R" "$B" serve --http 127.0.0.1:$PORT --dir "$D" >/tmp/bubble-test-$PORT.log 2>&1 &
SRV=$!
# By PID: the only process this script is entitled to end is the one it started.
trap 'kill "$SRV" 2>/dev/null' EXIT
for i in $(seq 1 60); do curl -sf "$API/api/health" >/dev/null 2>&1 && break; sleep 0.25; done
if ! curl -sf "$API/api/health" >/dev/null 2>&1; then
  echo "  the server did not start — see /tmp/bubble-test-$PORT.log" >&2; exit 1
fi

j(){ python3 -c 'import sys,json
try:
    d=json.load(sys.stdin); exec("v=d"+sys.argv[1]); print(v)
except Exception: print("")' "$1"; }
code(){ curl -s -o /dev/null -w '%{http_code}' "$@"; }
JS='Content-Type: application/json'
post(){ curl -s -X POST "$API/api/collections/$1/records" -H "Authorization: $2" -H "$JS" -d "$3"; }
pcode(){ code -X POST "$API/api/collections/$1/records" -H "Authorization: $2" -H "$JS" -d "$3"; }
list(){ curl -s "$API/api/collections/$1/records" -H "Authorization: $2"; }
# The MCP door. Defined here, with the other helpers, so any check can use it.
# The transport is SSE: `event: message` and then `data: {json}`. We extract the
# last JSON object in the response.
mcp(){ # $1 token, $2 method, $3 params-json -> prints the result as json
  curl -s -X POST "$API/mcp" -H "Authorization: $1" -H "$JS" \
    -H 'Accept: application/json, text/event-stream' \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$2\",\"params\":$3}" \
  | python3 -c 'import sys,json,re
raw=sys.stdin.read()
objs=re.findall(r"^data: (.*)$", raw, re.M) or [raw]
try: print(json.dumps(json.loads(objs[-1])))
except Exception: print("{}")'
}
mcptool(){ mcp "$1" "tools/call" "{\"name\":\"$2\",\"arguments\":$3}"; }
# the text a tool returns
mcptext(){ mcptool "$1" "$2" "$3" | python3 -c 'import sys,json
d=json.load(sys.stdin)
r=d.get("result",{})
c=r.get("content") or []
print(c[0]["text"] if c else json.dumps(d))'; }

# ---------------------------------------------------------------- phase 0 ----
SU=$(curl -s -X POST "$API/api/collections/_superusers/auth-with-password" -H "$JS" \
  -d '{"identity":"root@bubble.test","password":"rootrootroot"}' | j "['token']")
[ -n "$SU" ] && ok "superuser authenticates" || { no "superuser authenticates" "no token"; exit 1; }
# A fresh instance starts in English (internal/apitest). This suite reads its
# answers in Spanish: switching the instance to Spanish makes every Spanish
# assertion below a check that its message is still translated, word for word.
code -X PATCH "$API/api/collections/features/records/$(curl -s "$API/api/collections/features/records" -H "Authorization: $SU" | j "['items'][0]['id']")" \
  -H "Authorization: $SU" -H "$JS" -d '{"language":"es"}' >/dev/null
# The team the migration creates for everything that already existed.
TI=$(curl -s "$API/api/collections/teams/records" -H "Authorization: $SU" | j "['items'][0]['id']")
chk ">>> everything is born in a team: TI" "$(curl -s "$API/api/collections/teams/records" -H "Authorization: $SU" | j "['items'][0]['name']")" TI

# Guard against talking to somebody else's server on this port. A leftover process
# from an earlier run answers every request with an OLDER database, which does not
# fail — it passes, against data this run never created. Chasing that once was
# enough: a wrong-server is now loud.
FRESH=$(curl -s "$API/api/collections/workspaces/records" -H "Authorization: $SU" | j "['totalItems']")
if [ "$FRESH" != "0" ]; then
  echo "  the server at $API is not ours (it already has data: workspaces=$FRESH)" >&2
  echo "  kill whatever is listening there and run again" >&2
  exit 1
fi
ok "the server is ours and empty"

mkuser(){ post users "$SU" "{\"email\":\"$1\",\"password\":\"passwordpass\",\"passwordConfirm\":\"passwordpass\",\"display_name\":\"$2\",\"role\":\"${3:-member}\",\"verified\":true}"; }
login(){ curl -s -X POST "$API/api/collections/users/auth-with-password" -H "$JS" \
  -d "{\"identity\":\"$1\",\"password\":\"passwordpass\"}" | j "['token']"; }

AID=$(mkuser alice@bubble.test Alice | j "['id']")
BID=$(mkuser bob@bubble.test Bob     | j "['id']")
CID=$(mkuser carol@bubble.test Carol lead | j "['id']")   # GLOBAL lead, of no workspace
if [ -n "$AID" ] && [ -n "$BID" ] && [ -n "$CID" ]; then ok "users accepts display_name and role"; else no "create users" "$AID/$BID/$CID"; fi
A=$(login alice@bubble.test); B=$(login bob@bubble.test); C=$(login carol@bubble.test)
if [ -n "$A" ] && [ -n "$B" ] && [ -n "$C" ]; then ok "alice, bob and carol authenticate"; else no "login" "empty"; fi

# Reapplying the SAME password must touch nothing: `SetPassword` rotates the
# `tokenKey`, which is part of what signs that person's tokens, and
# `just dev` runs this on every start. Without this care, every restart logged
# the operator out of their browser and killed whatever token their agent was
# using, with nothing having changed.
# `$B` is no longer the binary at this point in the file — it is bob's token.
./dist/bubble person alice@bubble.test passwordpass member --dir "$D" >/dev/null 2>&1
chk ">>> reapplying the same password does NOT invalidate live tokens" \
  "$(code "$API/api/collections/workspaces/records" -H "Authorization: $A")" 200

ALPHA=$(post workspaces "$A" '{"name":"Alpha","slug":"alpha"}' | j "['id']")
BETA=$(post  workspaces "$B" '{"name":"Beta","slug":"beta"}'   | j "['id']")
if [ -n "$ALPHA" ] && [ -n "$BETA" ]; then ok "alice and bob create a workspace"; else no "create workspace" "$ALPHA/$BETA"; fi

# A freshly founded workspace can already work: without states, no thread
# could ever be completed, and "Finish" would have nowhere to point.
WSS=$(curl -s "$API/api/collections/states/records?perPage=50&filter=(workspace='$ALPHA')" -H "Authorization: $A")
chk ">>> founding a workspace gives it its workflow" "$(echo "$WSS" | j "['totalItems']")" 5
chk "...with one as the default" \
  "$(echo "$WSS" | python3 -c 'import sys,json;print(sum(1 for x in json.load(sys.stdin)["items"] if x["is_default"]))')" 1
chk "...and one that DOES complete" \
  "$(echo "$WSS" | python3 -c 'import sys,json;print(sum(1 for x in json.load(sys.stdin)["items"] if x["group"]=="completed"))')" 1

MS=$(curl -s "$API/api/collections/memberships/records?filter=(workspace='$ALPHA')" -H "Authorization: $SU")
if [ "$(echo "$MS"|j "['totalItems']")" = "1" ] && [ "$(echo "$MS"|j "['items'][0]['role']")" = "lead" ] \
   && [ "$(echo "$MS"|j "['items'][0]['user']")" = "$AID" ]; then
  ok "founding membership: 1 row, role=lead, user=the creator"
else no "founding membership" "$(echo "$MS"|head -c 200)"; fi

WA=$(list workspaces "$A"); WB=$(list workspaces "$B")
if [ "$(echo "$WA"|j "['totalItems']")" = "1" ] && [ "$(echo "$WA"|j "['items'][0]['slug']")" = "alpha" ] \
   && [ "$(echo "$WB"|j "['items'][0]['slug']")" = "beta" ]; then
  ok "each one lists ONLY their own workspace"
else no "list isolation" "A=$(echo "$WA"|j "['totalItems']") B=$(echo "$WB"|j "['totalItems']")"; fi

chk "alice does not see beta by id" "$(code "$API/api/collections/workspaces/records/$BETA" -H "Authorization: $A")" 404
chk "anonymous lists 0 workspaces" "$(curl -s "$API/api/collections/workspaces/records" | j "['totalItems']")" 0

INV=$(pcode memberships "$A" "{\"workspace\":\"$ALPHA\",\"user\":\"$BID\",\"role\":\"member\"}")
chk ">>> alice (workspace lead) CAN invite" "$INV" 200
chk "bob (member) now sees alpha and beta" "$(list workspaces "$B" | j "['totalItems']")" 2
ARG="{\"workspace\":\"$ALPHA\",\"user\":\"$CID\",\"role\":\"member\"}"
chk ">>> bob (plain member) can NOT invite" \
  "$(pcode memberships "$B" "$ARG")" 400

echo
chk ">>> bob (member) can NOT edit alpha  [both ?= bind to the SAME row]" \
  "$(code -X PATCH "$API/api/collections/workspaces/records/$ALPHA" -H "Authorization: $B" -H "$JS" -d '{"name":"Secuestrado"}')" 404
chk ">>> alice (lead) CAN edit alpha" \
  "$(code -X PATCH "$API/api/collections/workspaces/records/$ALPHA" -H "Authorization: $A" -H "$JS" -d '{"name":"Alpha renombrado"}')" 200
echo

chk "alice sees alpha's roster (2), not beta's" "$(list memberships "$A" | j "['totalItems']")" 2
ARG="{\"workspace\":\"$ALPHA\",\"user\":\"$BID\",\"role\":\"lead\"}"
chk "duplicate membership rejected (unique index)" "$(pcode memberships "$A" "$ARG")" 400
chk "duplicate slug rejected" "$(pcode workspaces "$A" '{"name":"Otro","slug":"alpha"}')" 400
chk "slug with spaces/uppercase rejected" "$(pcode workspaces "$A" '{"name":"Otro","slug":"Con Espacios"}')" 400

# --------------------------------------------------------------- phase 1a ----
echo
# Founding a workspace already left Por hacer / Comprometido / En curso /
# En revisión / Hecho, and (workspace, name) is unique: a name of its own.
ST_A=$(post states "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Bloqueado\",\"group\":\"started\",\"position\":6}" | j "['id']")
LB_A=$(post labels "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"bug\",\"color\":\"#f00\"}" | j "['id']")
BU_A=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Primera burbuja\",\"outcome\":\"algo cambió\"}" | j "['id']")
BU_B=$(post bubbles "$B" "{\"workspace\":\"$BETA\",\"name\":\"Burbuja de beta\"}" | j "['id']")
if [ -n "$ST_A" ] && [ -n "$LB_A" ] && [ -n "$BU_A" ] && [ -n "$BU_B" ]; then
  ok "state, label and bubbles created"; else no "create structure" "$ST_A/$LB_A/$BU_A/$BU_B"; fi

T1=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"bubble\":\"$BU_A\",\"name\":\"Primer thread\",\"state\":\"$ST_A\",\"labels\":[\"$LB_A\"],\"impact\":\"high\",\"urgency\":\"high\"}")
T2=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"bubble\":\"$BU_A\",\"name\":\"Segundo\"}")
T3=$(post threads "$B" "{\"workspace\":\"$BETA\",\"bubble\":\"$BU_B\",\"name\":\"Primero de beta\"}")
T1ID=$(echo "$T1"|j "['id']")
if [ "$(echo "$T1"|j "['seq']")" = "1" ] && [ "$(echo "$T2"|j "['seq']")" = "2" ]; then
  ok "seq is assigned on the server: 1, 2"; else no "seq" "$(echo "$T1"|j "['seq']")/$(echo "$T2"|j "['seq']")"; fi
chk "seq restarts per workspace (beta starts at 1)" "$(echo "$T3"|j "['seq']")" 1
T4=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Con seq falso\",\"seq\":99}")
chk "the client cannot impose its own seq" "$(echo "$T4" | j "['seq']")" 3
chk "a new thread is carried by whoever creates it" "$(echo "$T2" | j "['assignees']") $(echo "$T3" | j "['assignees']")" "['$AID'] ['$BID']"
chk "a new bubble is owned by whoever creates it" "$(curl -s "$API/api/collections/bubbles/records/$BU_A" -H "Authorization: $A" | j "['owners']")" "['$AID']"

echo
ARG="{\"workspace\":\"$BETA\",\"bubble\":\"$BU_A\",\"name\":\"Colado\"}"
chk ">>> a beta thread with an ALPHA bubble is rejected" \
  "$(pcode threads "$B" "$ARG")" 400
ARG="{\"workspace\":\"$ALPHA\",\"name\":\"Colado\",\"group\":\"backlog\"}"
chk ">>> bob (member) can NOT create a state in alpha (config = lead)" \
  "$(pcode states "$B" "$ARG")" 400
ARG="{\"workspace\":\"$ALPHA\",\"name\":\"chore\"}"
chk ">>> bob (member) CAN create a label in alpha" \
  "$(pcode labels "$B" "$ARG")" 200
chk ">>> bob (member) can NOT delete an alpha bubble (lead)" \
  "$(code -X DELETE "$API/api/collections/bubbles/records/$BU_A" -H "Authorization: $B")" 404
echo

# alice is not a member of beta: nothing of beta exists for her
chk "alice does not see beta's bubbles" "$(list bubbles "$A" | j "['totalItems']")" 1
chk "alice does not see beta's threads" "$(list threads "$A" | j "['totalItems']")" 3
chk "alice does not see beta's bubble by id" \
  "$(code "$API/api/collections/bubbles/records/$BU_B" -H "Authorization: $B")" 200
chk "...and alice does get a 404 for that same one" \
  "$(code "$API/api/collections/bubbles/records/$BU_B" -H "Authorization: $A")" 404
chk "anonymous does not see threads" "$(curl -s "$API/api/collections/threads/records" | j "['totalItems']")" 0

chk ">>> a member cannot post new thread comments" \
  "$(pcode comments "$B" "{\"thread\":\"$T1ID\",\"body\":\"removed feature\"}")" 404
chk ">>> the comments collection no longer exists" \
  "$(code "$API/api/collections/comments/records" -H "Authorization: $A")" 404

L1=$(post thread_links "$B" "{\"thread\":\"$T1ID\",\"url\":\"https://example.com/pr/1\",\"title\":\"PR\",\"added_by\":\"$AID\"}")
chk "the link is credited to whoever added it, not to whoever it claimed" "$(echo "$L1"|j "['added_by']")" "$BID"

R1=$(pcode thread_relations "$A" "{\"thread\":\"$T1ID\",\"type\":\"blocking\",\"related\":\"$(echo "$T2"|j "['id']")\"}")
chk "relation created" "$R1" 200
chk "duplicate relation rejected (unique index)" \
  "$(pcode thread_relations "$A" "{\"thread\":\"$T1ID\",\"type\":\"blocking\",\"related\":\"$(echo "$T2"|j "['id']")\"}")" 400

# deleting a bubble must NOT take its threads' writing with it
curl -s -X DELETE "$API/api/collections/bubbles/records/$BU_A" -H "Authorization: $A" >/dev/null
chk ">>> deleting the bubble leaves its threads alive" "$(list threads "$A" | j "['totalItems']")" 3
chk "...and the thread is left without a bubble" \
  "$(curl -s "$API/api/collections/threads/records/$T1ID" -H "Authorization: $A" | j "['bubble']")" ""


# ------------------------------------------------------- global lead ----
echo
chk ">>> carol (global lead) sees BOTH workspaces without being a member" "$(list workspaces "$C" | j "['totalItems']")" 2
chk ">>> ...and a plain member still does NOT cross over (bob sees 2 because he is in both)" "$(list workspaces "$B" | j "['totalItems']")" 2
DAVE=$(mkuser dave@bubble.test Dave | j "['id']")
DV=$(login dave@bubble.test)
chk ">>> dave, with no memberships, sees 0 workspaces  [the prefix did not open everything]" "$(list workspaces "$DV" | j "['totalItems']")" 0
chk ">>> dave sees 0 threads" "$(list threads "$DV" | j "['totalItems']")" 0
chk "carol (global lead) sees the threads of both" "$(list threads "$C" | j "['totalItems']")" 4
chk "carol can rename a workspace she is not a member of" \
  "$(code -X PATCH "$API/api/collections/workspaces/records/$BETA" -H "Authorization: $C" -H "$JS" -d '{"name":"Beta por carol"}')" 200
chk "anyone logged in can list people (so they can invite)" \
  "$([ "$(list users "$DV" | j "['totalItems']")" -ge 4 ] && echo si || echo no)" si

echo
# 404 and not 400: the rule FILTERS, it does not reject — for dave that record stops
# existing as soon as the body carries `role`. Invisible instead of forbidden.
chk ">>> dave can NOT promote himself to global lead" \
  "$(code -X PATCH "$API/api/collections/users/records/$DAVE" -H "Authorization: $DV" -H "$JS" -d '{"role":"lead"}')" 404
chk "dave can edit his own name" \
  "$(code -X PATCH "$API/api/collections/users/records/$DAVE" -H "Authorization: $DV" -H "$JS" -d '{"display_name":"Dave B"}')" 200
chk "carol (global lead) can promote dave" \
  "$(code -X PATCH "$API/api/collections/users/records/$DAVE" -H "Authorization: $C" -H "$JS" -d '{"role":"lead"}')" 200

# ------------------------------------------------------ last lead ----
echo
MA=$(curl -s "$API/api/collections/memberships/records?filter=(workspace=%27$ALPHA%27)" -H "Authorization: $SU")
LEADROW=$(echo "$MA" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print(next((i["id"] for i in d["items"] if i["role"]=="lead"), ""))')
chk ">>> the LAST lead cannot demote themselves" \
  "$(code -X PATCH "$API/api/collections/memberships/records/$LEADROW" -H "Authorization: $A" -H "$JS" -d '{"role":"member"}')" 400
chk ">>> the LAST lead cannot delete their membership" \
  "$(code -X DELETE "$API/api/collections/memberships/records/$LEADROW" -H "Authorization: $A")" 400
BOBROW=$(echo "$MA" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print(next((i["id"] for i in d["items"] if i["role"]=="member"), ""))')
chk "alice promotes bob to lead" \
  "$(code -X PATCH "$API/api/collections/memberships/records/$BOBROW" -H "Authorization: $A" -H "$JS" -d '{"role":"lead"}')" 200
chk "with two leads, alice CAN now demote herself" \
  "$(code -X PATCH "$API/api/collections/memberships/records/$LEADROW" -H "Authorization: $A" -H "$JS" -d '{"role":"member"}')" 200


# ------------------------------------------- documents: the markdown tree ----
#
# Requests that MUTATE are built in a variable and called directly, never
# inside $( ) as an argument of chk. Three times in this session such a call
# did not happen and the assertion passed anyway — with the body reaching curl
# empty, which the server answers with 200 without writing anything. A test that
# silently does not run is worse than one that fails.
echo
GETDOC="$API/api/threads/$T1ID/document"
getdoc(){ curl -s "$GETDOC" -H "Authorization: $1"; }
patchdoc(){ # $1 token, $2 body -> prints the code; the body lands in /tmp/bubble-put.json
  curl -s -o /tmp/bubble-put.json -w '%{http_code}' -X PATCH "$GETDOC" \
    -H "Authorization: $1" -H "$JS" -d "$2"; }

WSA=$(curl -s "$API/api/collections/workspaces/records/$ALPHA" -H "Authorization: $SU")
chk "the workspace has a repo_path" "$(echo "$WSA" | j "['repo_path']")" "alpha"
TH1=$(curl -s "$API/api/collections/threads/records/$T1ID" -H "Authorization: $SU")
chk "the thread has a doc_path derived from seq and name" \
  "$(echo "$TH1" | j "['doc_path']")" "threads/1-primer-thread.md"

D0=$(getdoc "$A")
chk "a document that does not exist reads as empty" "$(echo "$D0" | j "['content']")" ""
H0=$(echo "$D0" | j "['hash']")

BODY="{\"content\":\"# Uno\\n\\n- [ ] algo\\n\",\"base\":\"$H0\",\"message\":\"born: uno\"}"
CODE=$(patchdoc "$A" "$BODY")
chk "first write with the hash of empty" "$CODE" 200
D1=$(getdoc "$A")
chk "and it reads back" "$(echo "$D1" | j "['content']" | head -c 5)" "# Uno"
# Reading and writing answer with the same shape: the web redraws with what the
# write returned, so a field that only appears in one of the two gets lost.
chk "the read carries the server's html" "$(echo "$D1" | j "['html']" | head -c 7)" "<h1 id="
chk "...and the count of ticked boxes" "$(echo "$D1" | j "['done']")" "0"
H1=$(echo "$D1" | j "['hash']")

BODY="{\"content\":\"pisado\",\"base\":\"$H0\"}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> writing with a stale base is a CONFLICT, not an overwrite" "$CODE" 409
chk "...and the content stays intact" "$(getdoc "$A" | j "['content']" | head -c 5)" "# Uno"

BODY="{\"content\":\"# Uno\\n\\n- [x] algo\\n\",\"base\":\"$H1\",\"message\":\"tick\"}"
CODE=$(patchdoc "$A" "$BODY")
chk "with the right base it does write" "$CODE" 200
H2=$(python3 -c 'import json;print(json.load(open("/tmp/bubble-put.json"))["hash"])')

# --- the single PATCH: three shapes, one endpoint ---
echo
BODY="{\"base\":\"$H2\",\"edits\":[{\"old\":\"# Uno\",\"new\":\"# Uno editado\"}]}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> edits: patch by context" "$CODE" 200
chk "...applied" "$(getdoc "$A" | j "['content']" | head -c 13)" "# Uno editado"
H3=$(python3 -c 'import json;print(json.load(open("/tmp/bubble-put.json"))["hash"])')

BODY="{\"base\":\"$H3\",\"edits\":[{\"old\":\"no existe en el documento\",\"new\":\"x\"}]}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> an edit that cannot find its text is rejected" "$CODE" 400
chk "...with an actionable message" \
  "$(python3 -c 'import json;print("si" if "not in this section" in json.load(open("/tmp/bubble-put.json"))["message"] else "no")')" si

BODY="{\"base\":\"$H3\",\"edits\":[{\"old\":\"o\",\"new\":\"0\"}]}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> an ambiguous edit is rejected instead of guessing" "$CODE" 400
chk "...and says to quote more" \
  "$(python3 -c 'import json;print("si" if "quote more" in json.load(open("/tmp/bubble-put.json"))["message"] else "no")')" si

# The box comes ticked from the previous write, so unticking it is what
# really changes the file. Ticking what is already ticked changes nothing and so
# produces no commit — that is checked separately, below.
BODY="{\"base\":\"$H3\",\"todo\":{\"index\":0,\"done\":false}}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> todo: untick a box by index" "$CODE" 200
chk "...and returns how many are done" \
  "$(python3 -c 'import json;print(json.load(open("/tmp/bubble-put.json"))["done"])')" 0
H4=$(python3 -c 'import json;print(json.load(open("/tmp/bubble-put.json"))["hash"])')

BODY="{\"base\":\"$H4\",\"todo\":{\"index\":0,\"text\":\"otra cosa\",\"done\":false}}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> ...but not if the quoted text no longer matches" "$CODE" 400

BODY="{\"base\":\"$H4\",\"todo\":{\"index\":0,\"done\":false}}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> a write that changes nothing answers 200" "$CODE" 200

BODY="{\"base\":\"$H4\",\"content\":\"x\",\"edits\":[{\"old\":\"a\",\"new\":\"b\"}]}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> two shapes at once are rejected" "$CODE" 400
BODY="{\"base\":\"$H4\"}"
CODE=$(patchdoc "$A" "$BODY")
chk ">>> so is no shape at all" "$CODE" 400

# erin: freshly created, no memberships and not promoted. dave IS already a global
# lead by now — carol promoted him above — so he is no good for this test.
ERIN=$(mkuser erin@bubble.test Erin | j "['id']")
ER=$(login erin@bubble.test)
echo
chk ">>> erin (no membership) cannot reach the document" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$GETDOC" -H "Authorization: $ER")" 404
BODY='{"content":"x","base":""}'
CODE=$(patchdoc "$ER" "$BODY")
chk ">>> erin cannot write it either" "$CODE" 404
chk "anonymous neither" "$(curl -s -o /dev/null -w '%{http_code}' "$GETDOC")" 401
chk "carol (global lead) does read it without being a member" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$GETDOC" -H "Authorization: $C")" 200

echo
NCOM=$(curl -s "$API/api/threads/$T1ID/history" -H "Authorization: $A" | python3 -c 'import sys,json
d=json.load(sys.stdin).get("commits") or []; print(len(d))')
# 4 writes that changed something: the first, the one with the right base, the
# context patch and the untick. The one that changed nothing does NOT count.
chk ">>> every write that changes something is a commit (4)" "$NCOM" 4
WHO=$(curl -s "$API/api/threads/$T1ID/history" -H "Authorization: $A" | python3 -c 'import sys,json
c=json.load(sys.stdin).get("commits") or [""]; print("si" if "alice@bubble.test" in c[0] else "no")')
chk ">>> and it is signed by whoever wrote it" "$WHO" si

curl -s -X PATCH "$API/api/collections/threads/records/$T1ID" -H "Authorization: $A" -H "$JS" \
  -d '{"name":"Renombrado"}' >/dev/null
TH2=$(curl -s "$API/api/collections/threads/records/$T1ID" -H "Authorization: $SU")
chk ">>> on rename, the file moves with the thread" \
  "$(echo "$TH2" | j "['doc_path']")" "threads/1-renombrado.md"
chk "...the content survives the move" "$(getdoc "$A" | j "['content']" | head -c 5)" "# Uno"
NC2=$(curl -s "$API/api/threads/$T1ID/history" -H "Authorization: $A" | python3 -c 'import sys,json
c=json.load(sys.stdin).get("commits") or []; print("si" if len(c)>=3 else "no")')
chk ">>> ...and the history follows it (git mv, not copy and delete)" "$NC2" si


# ------------------------------------- the wiki: docs/ and the workspace tree ----
echo
WSDOC="$API/api/workspaces/$ALPHA/document"
wpatch(){ curl -s -o /tmp/bubble-put.json -w '%{http_code}' -X PATCH "$WSDOC" \
  -H "Authorization: $1" -H "$JS" -d "$2"; }
E0=$(python3 -c 'import hashlib;print(hashlib.sha256(b"").hexdigest()[:32])')

BODY="{\"path\":\"docs/onboarding.md\",\"base\":\"$E0\",\"content\":\"# Onboarding\\n\"}"
CODE=$(wpatch "$A" "$BODY")
chk ">>> a docs/ page is born without creating any thread" "$CODE" 200
BODY="{\"path\":\"docs/guias/estilo.md\",\"base\":\"$E0\",\"content\":\"# Estilo\\n\"}"
CODE=$(wpatch "$A" "$BODY")
chk ">>> docs/ nests" "$CODE" 200
BODY="{\"path\":\"README.md\",\"base\":\"$E0\",\"content\":\"# Alpha\\n\"}"
CODE=$(wpatch "$A" "$BODY")
chk "README.md at the root" "$CODE" 200
BODY="{\"path\":\"docs/diagrama.excalidraw\",\"base\":\"$E0\",\"content\":\"{}\"}"
CODE=$(wpatch "$A" "$BODY")
chk "excalidraw is accepted" "$CODE" 200

BODY="{\"path\":\"threads/uno/dos/tres.md\",\"base\":\"$E0\",\"content\":\"x\"}"
CODE=$(wpatch "$A" "$BODY")
chk ">>> threads/ nests ONE level, not two" "$CODE" 400
BODY="{\"path\":\"suelto.md\",\"base\":\"$E0\",\"content\":\"x\"}"
CODE=$(wpatch "$A" "$BODY")
chk ">>> only README goes at the root" "$CODE" 400
BODY="{\"path\":\"docs/foto.png\",\"base\":\"$E0\",\"content\":\"x\"}"
CODE=$(wpatch "$A" "$BODY")
chk ">>> a binary is rejected (it wants another door)" "$CODE" 400
BODY="{\"path\":\"../fuera.md\",\"base\":\"$E0\",\"content\":\"x\"}"
CODE=$(wpatch "$A" "$BODY")
chk ">>> a path that escapes is rejected" "$CODE" 400

ARG="{\"path\":\"docs/de-bob.md\",\"base\":\"$E0\",\"content\":\"# Bob\\n\"}"
chk "a plain member writes the wiki too" \
  "$(wpatch "$B" "$ARG")" 200
ARG="{\"path\":\"docs/colado.md\",\"base\":\"$E0\",\"content\":\"x\"}"
chk ">>> erin (no membership) does not write the wiki" \
  "$(wpatch "$ER" "$ARG")" 404

TREE=$(curl -s "$API/api/workspaces/$ALPHA/tree" -H "Authorization: $A")
chk ">>> the tree lists docs, threads and README" \
  "$(echo "$TREE" | python3 -c 'import sys,json
p={e["path"] for e in json.load(sys.stdin)["entries"]}
need={"README.md","threads","docs","docs/onboarding.md","docs/guias","docs/guias/estilo.md"}
print("si" if need <= p else "faltan "+str(need-p))')" si
chk "...a file's title is its name" \
  "$(echo "$TREE" | python3 -c 'import sys,json
print(next(e["title"] for e in json.load(sys.stdin)["entries"] if e["path"]=="docs/onboarding.md"))')" onboarding
chk "...and .git does not leak" \
  "$(echo "$TREE" | python3 -c 'import sys,json
print("si" if not any(e["path"].startswith(".git") for e in json.load(sys.stdin)["entries"]) else "no")')" si
chk "erin does not see the tree" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$API/api/workspaces/$ALPHA/tree" -H "Authorization: $ER")" 404

chk "delete a docs/ page" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$WSDOC?path=docs/de-bob.md" -H "Authorization: $A")" 200
chk ">>> but not a thread's document through that door" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$WSDOC?path=threads/1-renombrado.md" -H "Authorization: $A")" 400

# How much changed, in lines. Nobody computes it twice: every write is a
# commit, so git already has the answer.
echo
CH=$(curl -s "$API/api/workspaces/$ALPHA/changes" -H "Authorization: $A")
chk ">>> the heat window says how much was written in each file" \
  "$(echo "$CH" | python3 -c 'import sys,json
d=json.load(sys.stdin)["changes"]
c=next((x for x in d if x["path"].startswith("threads/")), None)
print("si" if c and c["added"] > 0 else d)')" si
chk ">>> ...and a document's diff comes from git itself" \
  "$(curl -s "$API/api/workspaces/$ALPHA/diff?path=docs/onboarding.md" -H "Authorization: $A" | python3 -c 'import sys,json
print("si" if "+# Onboarding" in json.load(sys.stdin)["diff"] else "no")')" si
chk ">>> ...and \"last change\" answers even when the heat window is empty" \
  "$(curl -s "$API/api/workspaces/$ALPHA/diff?path=docs/onboarding.md&since=last" -H "Authorization: $A" | python3 -c 'import sys,json
print("si" if json.load(sys.stdin)["diff"] else "no")')" si
chk ">>> ...and it carries BOTH sides, which is what a diff view needs" \
  "$(curl -s "$API/api/workspaces/$ALPHA/diff?path=docs/onboarding.md&since=last" -H "Authorization: $A" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print("si" if "after" in d and "before" in d and d["after"] else d)')" si
chk ">>> erin does not see what changed in a workspace she cannot reach" \
  "$(code "$API/api/workspaces/$ALPHA/changes" -H "Authorization: $ER")" 404

chk "the workspace repo is a real git repo" "$([ -d "$R/alpha/.git" ] && echo si || echo no)" si
chk "and the tree stays clean after the writes" \
  "$(cd "$R/alpha" && git status --porcelain | wc -l | tr -d ' ')" 0


# ---------------------------------------------------- the evidence (phase 2) ----
echo
EV(){ curl -s "$API/api/collections/events/records?perPage=200&filter=$1" -H "Authorization: $2"; }
evcount(){ EV "$1" "$SU" | j "['totalItems']"; }

chk ">>> creating a thread leaves evidence" \
  "$(evcount "(target='$T1ID'%26%26kind='thread-created')")" 1
chk ">>> every write that changed something left evidence (4)" \
  "$(evcount "(target='$T1ID'%26%26kind='document-changed')")" 4
chk ">>> the write that changed NOTHING left no evidence" \
  "$(evcount "(target='$T1ID'%26%26kind='document-changed')")" 4
chk ">>> a link leaves evidence" \
  "$(evcount "(target='$T1ID'%26%26kind='link-added')")" 1
chk ">>> the rejected comment recorded no pulse" \
  "$(evcount "(target='$T1ID'%26%26kind='comment')")" 0
chk ">>> the wiki is recorded at workspace grain" \
  "$([ "$(evcount "(kind='doc-changed')")" -ge 4 ] && echo si || echo no)" si
chk ">>> ...and NEVER at thread grain" \
  "$(evcount "(kind='doc-changed'%26%26target_type='thread')")" 0

chk "the evidence is signed by whoever produced it" \
  "$(EV "(target='$T1ID'%26%26kind='thread-created')" "$SU" | j "['items'][0]['actor']")" "$AID"

# A thread writes more than one file when the work calls for it: they live in ITS
# folder, they are its own (the evidence goes to the thread, not the workspace) and
# they are deleted like any other document.
PG="threads/1-renombrado/notas.md"
BODY="{\"path\":\"$PG\",\"base\":\"$E0\",\"content\":\"# Notas\\n\"}"
chk ">>> a thread can have another document beside it" "$(wpatch "$A" "$BODY")" 200
chk ">>> ...and that write warms the THREAD, not the workspace" \
  "$(curl -s "$API/api/collections/events/records?perPage=1&sort=-at&filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"kind='document-changed'\"))")" \
     -H "Authorization: $SU" | j "['items'][0]['target_type']")" thread
# Renaming: a wiki page to another docs/ path, and a thread's file inside its
# folder. Without overwriting anyone or touching what is not being renamed.
mv(){ curl -s -o /tmp/bubble-mv.json -w '%{http_code}' -X POST "$API/api/workspaces/$ALPHA/document/move" -H "Authorization: $1" -H "$JS" -d "$2"; }
chk ">>> a thread's file is renamed inside its folder" \
  "$(mv "$A" "{\"from\":\"$PG\",\"to\":\"apuntes\"}") $(j "['path']" </tmp/bubble-mv.json)" "200 threads/1-renombrado/apuntes.md"
chk "...and its text is still there, under the new name" \
  "$(mcptext "$A" document_read "{\"project\":\"$ALPHA\",\"path\":\"threads/1-renombrado/apuntes.md\"}" | grep -c '# Notas')" 1
chk ">>> ...but it does not leave its folder" "$(mv "$A" '{"from":"threads/1-renombrado/apuntes.md","to":"docs/apuntes.md"}')" 400
chk ">>> a thread's document is not renamed here (it follows the thread)" "$(mv "$A" '{"from":"threads/1-renombrado.md","to":"otro"}')" 400
PG="threads/1-renombrado/apuntes.md"
WP="{\"path\":\"docs/guia.md\",\"base\":\"$E0\",\"content\":\"# Guía\\n\"}"
wpatch "$A" "$WP" >/dev/null
WP2="{\"path\":\"docs/otra.md\",\"base\":\"$E0\",\"content\":\"# Otra\\n\"}"
wpatch "$A" "$WP2" >/dev/null
chk "a wiki page is renamed, into a folder too" \
  "$(mv "$A" '{"from":"docs/guia.md","to":"manuales/guia-de-uso"}') $(j "['path']" </tmp/bubble-mv.json) $(curl -s "$API/api/workspaces/$ALPHA/tree" -H "Authorization: $A" | grep -c '"docs/guia.md"')" "200 docs/manuales/guia-de-uso.md 0"
chk ">>> ...without overwriting one that already exists" "$(mv "$A" '{"from":"docs/manuales/guia-de-uso.md","to":"docs/otra.md"}')" 400
chk ">>> ...or changing its extension" "$(mv "$A" '{"from":"docs/otra.md","to":"docs/otra.excalidraw"}')" 400
chk ">>> the README is not renamed" "$(mv "$A" '{"from":"README.md","to":"docs/portada.md"}')" 400
chk ">>> whoever cannot see the project cannot rename in it" "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/workspaces/$BETA/document/move" -H "Authorization: $A" -H "$JS" -d '{"from":"docs/x.md","to":"docs/y.md"}')" 404
chk ">>> ...and it is deleted like any other document" \
  "$(code -X DELETE "$API/api/workspaces/$ALPHA/document?path=$PG" -H "Authorization: $A")" 200


# completing a thread is a state TRANSITION, not a field
curl -s -X PATCH "$API/api/collections/threads/records/$T1ID" -H "Authorization: $A" -H "$JS" \
  -d "{\"state\":\"$ST_A\"}" >/dev/null
chk "moving to a state that is not completed completes nothing" \
  "$(evcount "(target='$T1ID'%26%26kind='thread-completed')")" 0
# carol, not alice: alice was demoted to member above and creating states is for leads.
ST_DONE=$(post states "$C" "{\"workspace\":\"$ALPHA\",\"name\":\"Cerrado\",\"group\":\"completed\"}" | j "['id']")
curl -s -X PATCH "$API/api/collections/threads/records/$T1ID" -H "Authorization: $A" -H "$JS" \
  -d "{\"state\":\"$ST_DONE\"}" >/dev/null
chk ">>> reaching a completed state does" \
  "$(evcount "(target='$T1ID'%26%26kind='thread-completed')")" 1
# The flow log through REST and forge webhooks: internal/apitest.
curl -s -X PATCH "$API/api/collections/threads/records/$T1ID" -H "Authorization: $A" -H "$JS" \
  -d '{"name":"Renombrado otra vez"}' >/dev/null
chk ">>> saving an already completed thread does not complete it again" \
  "$(evcount "(target='$T1ID'%26%26kind='thread-completed')")" 1

echo
# The body in a VARIABLE, not inside "$( … )" as an argument of chk. It is the
# rule this file had already set for itself, and skipping it here cost five
# assertions that passed on macOS and failed on the CI runner: the SAME call
# gave 400 in one place and 403 in the other. With the body in a variable it gives 403
# in both, which is what is right — the rule of `events` is nil, and in
# PocketBase a nil rule means "superusers only".
#
# What was learned is not the exact shell mechanism: it is that an assertion that
# only says "4xx" cannot tell "the rule rejected it" from "the request never even
# reached the rule", and green by accident is worse than no assertion.
EVBODY="{\"workspace\":\"$ALPHA\",\"target_type\":\"thread\",\"target\":\"$T1ID\",\"kind\":\"document-changed\",\"at\":\"2026-01-01 00:00:00.000Z\"}"
EVCODE=$(pcode events "$A" "$EVBODY")
chk ">>> nobody writes evidence from a client" "$EVCODE" 403
EVCODE=$(pcode events "$C" "$EVBODY")
chk ">>> not even the global lead" "$EVCODE" 403
chk "erin does not see alpha's evidence" \
  "$(EV "(workspace='$ALPHA')" "$ER" | j "['totalItems']")" 0
chk "a member does see it" \
  "$([ "$(EV "(workspace='$ALPHA')" "$A" | j "['totalItems']")" -gt 5 ] && echo si || echo no)" si


# --------------------------------------- the two derived axes (phase 2) ----
echo
# Priority belongs to the BUBBLE. Whoever orchestrates decides it, and whoever
# executes already has their own way of ordering the day inside a body of work.
PRI(){ curl -s "$API/api/collections/bubble_priority/records?perPage=100&filter=$1" -H "Authorization: $2"; }
B5=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Critica\",\"impact\":\"high\",\"urgency\":\"high\"}" | j "['id']")
B6=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Backlog\",\"impact\":\"low\",\"urgency\":\"low\"}" | j "['id']")
B7=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Media\",\"impact\":\"mid\",\"urgency\":\"high\"}" | j "['id']")
T5=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"bubble\":\"$B5\",\"name\":\"Critico\"}" | j "['id']")
chk ">>> derived priority: high x high = P1" "$(PRI "(id='$B5')" "$A" | j "['items'][0]['priority']")" P1
chk ">>> low x low = P4" "$(PRI "(id='$B6')" "$A" | j "['items'][0]['priority']")" P4
chk ">>> mid x high = P2" "$(PRI "(id='$B7')" "$A" | j "['items'][0]['priority']")" P2
chk ">>> no impact and no urgency, no priority" "$(PRI "(id='$BU_B')" "$B" | j "['items'][0]['priority']")" ""
chk ">>> priority is NOT a column of bubbles" \
  "$(curl -s "$API/api/collections/bubbles/records/$B5" -H "Authorization: $SU" | python3 -c 'import sys,json;print("si" if "priority" not in json.load(sys.stdin) else "NO, es columna")')" si
chk ">>> ...a thread carries no impact, urgency or objective: those belong to its bubble" \
  "$(curl -s "$API/api/collections/threads/records/$T5" -H "Authorization: $SU" | python3 -c 'import sys,json;d=json.load(sys.stdin);print("si" if not any(k in d for k in ("impact","urgency","objective")) else sorted(d))')" si
chk "...but it does carry its OWN priority, empty until the lead sets it" \
  "$(curl -s "$API/api/collections/threads/records/$T5" -H "Authorization: $SU" | j "['priority']")" ""
chk "priority can be filtered like any field" \
  "$(PRI "(priority='P1')" "$A" | j "['totalItems']")" 1
chk "erin does not see alpha's priorities" "$(PRI "(workspace='$ALPHA')" "$ER" | j "['totalItems']")" 0

# ----------------------------------------- the planner: phase 5 (server) ----
#
# The planner belongs to the DEPARTMENT, not to a workspace. The objectives that
# show up when someone says them out loud —customers, profitability, ISO
# 9001— don't belong to a project: projects are what hangs from them. And a
# note lands in the inbox before anyone knows which project it belongs to; deciding
# that is exactly what triage does.
#
# What there is NOT here is a card. A planner with its own cards is a
# second inventory of the work next to the threads. The columns are the
# `states` the workspace already defines, and what moves is a THREAD.
echo
OBJ=$(post objectives "$C" "{\"name\":\"Cerrar el trimestre en verde\",\"outcome\":\"todo el ingreso facturado\"}" | j "['id']")
chk ">>> the GLOBAL lead defines the objective" "$([ -n "$OBJ" ] && echo si || echo no)" si
ARG="{\"name\":\"Mio\"}"
chk ">>> a workspace lead does NOT define it: objectives belong to the team's leads" \
  "$(pcode objectives "$B" "$ARG")" 403
ARG="{\"name\":\"Cerrar el trimestre en verde\"}"
chk "the same name twice is rejected" \
  "$(pcode objectives "$C" "$ARG")" 400
chk ">>> the plan is READ by the global lead, and nobody else" \
  "$(curl -s "$API/api/collections/objectives/records" -H "Authorization: $C" | j "['totalItems']")" 1
chk "...not even a workspace lead" \
  "$(curl -s "$API/api/collections/objectives/records" -H "Authorization: $A" | j "['totalItems']")" 0
chk "...nor erin, who belongs to no workspace" \
  "$(curl -s "$API/api/collections/objectives/records" -H "Authorization: $ER" | j "['totalItems']")" 0
chk "anonymous can't either" \
  "$(curl -s "$API/api/collections/objectives/records" | j "['totalItems']")" 0

# An objective spans projects, and that's what makes it worth having. Now with
# bubbles: a bubble belongs to one workspace, and the objective brings them together.
BU_O1=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Bajo objetivo\",\"objective\":\"$OBJ\"}" | j "['id']")
BU_O2=$(post bubbles "$B" "{\"workspace\":\"$BETA\",\"name\":\"Beta bajo el mismo objetivo\",\"objective\":\"$OBJ\"}" | j "['id']")
chk ">>> bubbles from TWO workspaces hang from the same objective" \
  "$([ -n "$BU_O1" ] && [ -n "$BU_O2" ] && echo si || echo no)" si
chk "deleting the objective does NOT take the work done under it" \
  "$(code -X DELETE "$API/api/collections/objectives/records/$OBJ" -H "Authorization: $C")" 204
chk "...and the bubble is still there, with no objective" \
  "$(curl -s "$API/api/collections/bubbles/records/$BU_O1" -H "Authorization: $A" | j "['objective']")" ""

echo
IN1=$(post dump_items "$B" "{\"note\":\"revisar el rate limit del portal\"}")
IN1ID=$(echo "$IN1" | j "['id']")
chk ">>> anyone captures into the Dump" "$([ -n "$IN1ID" ] && echo si || echo no)" si
chk ">>> and it's signed by whoever captured, not whoever said it" \
  "$(echo "$IN1" | j "['captured_by']")" "$BID"
chk ">>> capturing is NOT evidence: it warms nothing" \
  "$(evcount "(kind='inbox-captured')")" 0
chk ">>> anonymous doesn't capture" \
  "$(code -X POST "$API/api/collections/dump_items/records" -H "$JS" -d '{"note":"hola"}')" 400
SUPBODY="{\"note\":\"suplantada\",\"captured_by\":\"$BID\"}"
SUP=$(post dump_items "$A" "$SUPBODY")
chk "nobody can sign a note as someone else" "$(echo "$SUP" | j "['captured_by']")" "$AID"

# What's written in a note gets saved. The panel let you edit the title and the text,
# changed them in the list object and nobody sent them to the server: reloading
# wiped them. It's one of the worst ways to lose something, because while the
# screen is open it looks saved.
chk ">>> a note can be rewritten, and with a body" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" -H "$JS" \
     -d '{"note":"revisar el rate limit del portal","body":"# Qué pidió\n\nQue no tire 429 en la hora pico."}')" 200
chk ">>> ...and comes back whole" \
  "$(curl -s "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" | grep -c '429 en la hora pico')" 1

# The thread engine draws, and an ```excalidraw block is the whole scene
# in JSON: a dozen boxes already goes past 30000 characters. The old cap (20000)
# rejected the whole PATCH — title included — right when a diagram was pasted.
BIGBODY=${TMPDIR:-/tmp}/nota-grande.json
python3 -c "import json,sys;json.dump({'body':'# Diagrama\n\n\u0060\u0060\u0060excalidraw\n'+('{\"type\":\"rectangle\"},'*3000)+'\n\u0060\u0060\u0060\n'},open(sys.argv[1],'w'))" "$BIGBODY"
chk ">>> a long diagram fits in a note's body" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" -H "$JS" -d @"$BIGBODY")" 200
chk "...and comes back whole" \
  "$(curl -s "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" | python3 -c "import json,sys;print(len(json.load(sys.stdin)['body'])>60000)")" True

# The caps, stated BEFORE saving. The screen saves on its own —when you stop
# typing, when you leave a field— and a 400 at that moment had nowhere to
# show up: what was written was lost on reload. They come from the schema, not a copy.
LIM=$(curl -s "$API/api/limits" -H "Authorization: $B")
chk ">>> each field's caps can be asked for" \
  "$(echo "$LIM" | j "['fields']['dump_items.body']")" 2000000
chk "...each one its own" \
  "$(echo "$LIM" | j "['fields']['workspaces.name']")" 100
chk "...and none for comments, which are gone" \
  "$(echo "$LIM" | python3 -c 'import sys,json;print("comments.body" in json.load(sys.stdin)["fields"])')" False
chk "...with a session" "$(code "$API/api/limits")" 401
# What can be UPLOADED, through the same door. Published, not copied in the client:
# a file dialog that filters by a guessed list ends up greying out something
# the server does accept, and nobody finds out it was allowed.
chk ">>> ...and which files are accepted, for the file dialog" \
  "$(echo "$LIM" | python3 -c 'import sys,json;print(",".join(json.load(sys.stdin)["accept"]))')" \
  ".avif,.csv,.gif,.jpeg,.jpg,.json,.pdf,.png,.svg,.txt,.webp"
chk "...and the per-file cap" "$(echo "$LIM" | j "['bytes']")" 5242880

# A note carries images, and since it has no workspace they go in the record itself.
# `files+` APPENDS: without the `+` each paste would wipe the previous image and the note
# would cite files that no longer exist.
PNG1=${TMPDIR:-/tmp}/nota-1.png; PNG2=${TMPDIR:-/tmp}/nota-2.png
python3 -c "import base64,sys;open(sys.argv[1],'wb').write(base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='))" "$PNG1"
cp "$PNG1" "$PNG2"
curl -s -o /dev/null -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" -F "files+=@$PNG1"
UP2=$(curl -s -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" -F "files+=@$PNG2")
chk ">>> a note keeps the images pasted into it" \
  "$(echo "$UP2" | python3 -c 'import sys,json;print(len(json.load(sys.stdin).get("files",[])))')" 2
chk ">>> ...and someone else can't paste anything into it" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $A" -F "files+=@$PNG1")" 404
# An SVG is a document that can run code, and served from our
# own origin it would do so with the session of whoever views it.
printf '<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>' > ${TMPDIR:-/tmp}/nota.svg
chk ">>> an SVG doesn't get in: it could run code on our origin" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $B" -F "files+=@${TMPDIR:-/tmp}/nota.svg;type=image/svg+xml")" 400

# Triage: the note becomes a thread —and that's where its workspace is decided—
# and keeps pointing at what it became.
T9=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Rate limit del portal\"}" | j "['id']")
ARG="{\"thread\":\"$T9\"}"
chk ">>> the global lead triages the note into a thread" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $C" -H "$JS" -d "$ARG")" 200
chk "...and the note keeps where it went" \
  "$(curl -s "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $C" | j "['thread']")" "$T9"

IN2ID=$(post dump_items "$A" "{\"note\":\"la de alice\"}" | j "['id']")
chk ">>> whoever wrote it edits it" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN2ID" -H "Authorization: $A" -H "$JS" -d '{"note":"la de alice, corregida"}')" 200
chk ">>> someone else does NOT edit it, even as a lead of their workspace" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN2ID" -H "Authorization: $B" -H "$JS" -d '{"note":"secuestrada"}')" 404
chk ">>> the global lead does (triaging is their job)" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$IN2ID" -H "Authorization: $C" -H "$JS" -d '{"note":"triada"}')" 200

# A member reads (and edits) what they captured; the team's leads, the whole
# Dump: it is what they plan from.
chk ">>> whoever captured reads their own note" \
  "$(curl -s "$API/api/collections/dump_items/records/$IN2ID" -H "Authorization: $A" | j "['id']")" "$IN2ID"
chk ">>> but not a teammate's: that is theirs and the leads'" \
  "$(code "$API/api/collections/dump_items/records/$IN1ID" -H "Authorization: $A")" 404
# Three notes: bob's, alice's, and the one alice tried to sign as bob that
# ended up signed as hers.
chk ">>> the global lead sees the whole Dump" \
  "$(curl -s "$API/api/collections/dump_items/records" -H "Authorization: $C" | j "['totalItems']")" 3
chk "...and alice, a member, her own two" \
  "$(curl -s "$API/api/collections/dump_items/records" -H "Authorization: $A" | j "['totalItems']")" 2
chk "...and erin, who captured nothing, none" \
  "$(curl -s "$API/api/collections/dump_items/records" -H "Authorization: $ER" | j "['totalItems']")" 0

echo
BOARD=$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A")
chk ">>> the board computes heat without storing it" \
  "$(echo "$BOARD" | python3 -c 'import sys,json
d=json.load(sys.stdin); print("si" if d["threads"] and "lifecycle" in d["threads"][0]["heat"] else "no")')" si
chk ">>> a completed thread comes out closed, not hot" \
  "$(echo "$BOARD" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print(next(t["heat"]["lifecycle"] for t in d["threads"] if t["id"]=="'"$T1ID"'"))')" closed
chk ">>> a newborn thread with no evidence is NOT dormant" \
  "$(echo "$BOARD" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print(next(t["heat"]["lifecycle"] for t in d["threads"] if t["id"]=="'"$T5"'"))')" hot
# The two scales live side by side on the BUBBLE, and never mixed: the band is derived
# from its threads' evidence, the priority is decided by whoever orchestrates.
BU_P=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Con prioridad\",\"impact\":\"high\",\"urgency\":\"high\"}" | j "['id']")
chk ">>> the board brings the two scales separately" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c 'import sys,json
d=json.load(sys.stdin)
b=next(b for b in d["bubbles"] if b["id"]=="'"$BU_P"'")
print("si" if b["priority"]=="P1" and b["heat"]["lifecycle"] in ("hot","dormant","rip") else b)')" si
chk ">>> ...and a thread no longer carries priority: it's not its own" \
  "$(echo "$BOARD" | python3 -c 'import sys,json
d=json.load(sys.stdin)
t=next(t for t in d["threads"] if t["id"]=="'"$T5"'")
print("priority" in t)')" False
chk "the board says which calibration it classified against" \
  "$(echo "$BOARD" | python3 -c 'import sys,json;print(int(json.load(sys.stdin)["tuning"]["cycle_hours"]))')" 168
chk "erin doesn't see the board" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$API/api/workspaces/$ALPHA/board" -H "Authorization: $ER")" 404

# All: the bubbles of every workspace someone can reach, in a single board.
# The SERVER aggregates it — one clock and one calibration — because heat is a function
# of time and two rows measured against two different "nows" aren't comparable, which is
# exactly the one thing this screen exists to do.
echo
ALL_B=$(curl -s "$API/api/board" -H "Authorization: $B")
chk ">>> the ALL board gathers the viewer's workspaces" \
  "$(echo "$ALL_B" | python3 -c 'import sys,json
print(len(json.load(sys.stdin)["workspaces"]))')" 2
chk ">>> ...and each row says which workspace it's from" \
  "$(echo "$ALL_B" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print("si" if d["bubbles"] and all(b.get("workspace") for b in d["bubbles"]) else "no")')" si
chk ">>> ...with the slug, which is what the address is made of" \
  "$(echo "$ALL_B" | python3 -c 'import sys,json
print("si" if all(w.get("slug") for w in json.load(sys.stdin)["workspaces"]) else "no")')" si
chk ">>> ...sorted by band across projects, not grouped by project" \
  "$(echo "$ALL_B" | python3 -c 'import sys,json
band={"hot":3,"dormant":2,"rip":1,"closed":0}
v=[band[b["heat"]["lifecycle"]] for b in json.load(sys.stdin)["bubbles"]]
print("si" if v==sorted(v,reverse=True) else v)')" si
chk ">>> alice only sees hers: the all board does NOT cross the boundary" \
  "$(curl -s "$API/api/board" -H "Authorization: $A" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print("si" if [w["slug"] for w in d["workspaces"]]==["alpha"] else d["workspaces"])')" si
chk ">>> carol (global lead) sees them all without being a member" \
  "$(curl -s "$API/api/board" -H "Authorization: $C" | python3 -c 'import sys,json
print(len(json.load(sys.stdin)["workspaces"]))')" 2
chk ">>> erin, who belongs to none, gets an empty board and not an error" \
  "$(curl -s "$API/api/board" -H "Authorization: $ER" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print("si" if d["workspaces"]==[] and d["bubbles"]==[] else d)')" si
chk ">>> anonymous doesn't see the all board" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$API/api/board")" 401

# Closing a bubble is a dated DECISION, not a deletion: it drops to the band
# of closed ones, says how it ended, and can be reopened. And who's in charge is a
# LIST, because shared work is the norm and the 🪦 band only asks whether
# there's anyone.
echo
BU_X=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Se cierra\"}" | j "['id']")
onbubble(){ curl -s -o /dev/null -w '%{http_code}' -X PATCH "$API/api/collections/bubbles/records/$BU_X" -H "Authorization: $1" -H "$JS" -d "$2"; }
bubbleon(){ curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c "import sys,json
d=json.load(sys.stdin); b=next(x for x in d['bubbles'] if x['id']=='$BU_X'); print($1)"; }

chk ">>> a freshly created bubble isn't closed" "$(bubbleon "b['closed']")" False
chk ">>> closed, the board puts it in the closed band" \
  "$(onbubble "$A" '{"closed_at":"2026-01-02 03:04:05.000Z","closure":"se resolvió por otro lado"}' >/dev/null; bubbleon "b['heat']['lifecycle']")" closed
chk ">>> ...and carries the sentence of whoever closed it" "$(bubbleon "b.get('closure','')")" "se resolvió por otro lado"
chk ">>> reopening puts it back in a live band" "$(onbubble "$A" '{"closed_at":"","closure":""}')" 200
chk "...and the board no longer counts it as closed" "$(bubbleon "b['closed']")" False

# The body goes in a variable, like the rest of the file: written inline
# inside "$( ... )" the shell eats the quote escapes and the JSON arrives
# broken, which is a generic 400 and a wasted afternoon.
DOS="{\"owners\":[\"$BID\",\"$AID\"]}"
chk ">>> in charge is a LIST: two people fit in the same bubble" "$(onbubble "$B" "$DOS")" 200
chk "...and the board returns both" "$(bubbleon "len(b.get('owners',[]))")" 2
chk ">>> emptying the list is a valid answer: nobody in charge" "$(onbubble "$B" '{"owners":[]}')" 200
chk ">>> the board says when something happened in each thread, so the age can be shown" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c 'import sys,json
d=json.load(sys.stdin); print("si" if all(t.get("at") for t in d["threads"]) else "no")')" si
# Presence: a heartbeat, and nothing more. It's not evidence, it warms nothing, and it's not
# written from a client — the clock belongs to the server.
echo
chk ">>> a heartbeat creates the row of whoever beats" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/presence" -H "Authorization: $A")" 200
chk "...and beating again updates it instead of duplicating it" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/presence" -H "Authorization: $A" >/dev/null
     curl -s "$API/api/collections/presence/records" -H "Authorization: $A" | j "['totalItems']")" 1
chk ">>> anyone who works here sees who's around" \
  "$(curl -s "$API/api/collections/presence/records" -H "Authorization: $ER" | j "['totalItems']")" 1
chk ">>> anonymous doesn't beat" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/presence")" 401
chk ">>> anonymous doesn't see who's around either" \
  "$(curl -s "$API/api/collections/presence/records" | j "['totalItems']")" 0
PRBODY="{\"user\":\"$AID\",\"at\":\"2030-01-01 00:00:00.000Z\"}"
PRCODE=$(pcode presence "$A" "$PRBODY")
chk ">>> nobody writes presence from a client: the clock belongs to the server" "$PRCODE" 403
chk ">>> a heartbeat is NOT evidence: it leaves no event" \
  "$(curl -s "$API/api/collections/events/records?filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"kind='presence'\"))")" \
     -H "Authorization: $SU" | j "['totalItems']")" 0

chk ">>> a new person is nameable: their email is visible to their colleagues" \
  "$(curl -s "$API/api/collections/users/records/$AID" -H "Authorization: $B" | j "['email']")" alice@bubble.test
chk "...and the workspace roster is read expanded, so you can pick who" \
  "$(curl -s "$API/api/collections/memberships/records?expand=user&filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"workspace='$ALPHA'\"))")" \
     -H "Authorization: $A" | python3 -c 'import sys,json
d=json.load(sys.stdin); print("si" if d["items"] and d["items"][0].get("expand",{}).get("user",{}).get("display_name") else "no")')" si

echo
chk ">>> recalibrating changes the verdict with no migration or backfill" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$API/api/collections/tuning/records/$(curl -s "$API/api/collections/tuning/records" -H "Authorization: $C" | j "['items'][0]['id']")" \
     -H "Authorization: $C" -H "$JS" -d '{"cycle_hours":1}')" 200
chk "...and a plain member can't recalibrate" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$API/api/collections/tuning/records/$(curl -s "$API/api/collections/tuning/records" -H "Authorization: $C" | j "['items'][0]['id']")" \
     -H "Authorization: $B" -H "$JS" -d '{"cycle_hours":72}')" 404


# --------------------------------------------------- the MCP (phase 3) ----
echo
# (mcp, mcptool and mcptext are defined with the other helpers, at the top.)

# What's running here. No session and no database access: it's the container's
# health check and what the updater looks at before and after swapping
# the image.
# Self-update. What's tested here are the BOUNDARIES —who can
# ask for it and what it answers when it can't— not the download: pulling a real
# release would make this suite one that fails when GitHub has a bad day.
#
# The supervised boot is tested in Go (`internal/boot`), which is where the
# table of what to do when the child dies lives.
chk ">>> updating belongs to the department lead, not to a member" \
  "$(code -X POST "$API/api/update" -H "Authorization: $A" -H "$JS" -d '{}')" 403
chk ">>> ...nor to an anonymous user" \
  "$(code -X POST "$API/api/update" -H "$JS" -d '{}')" 403
# This suite starts with `serve`, not `boot`: there's nobody to roll back an
# update, and the server has to SAY so instead of accepting it.
chk ">>> without a supervised boot it's rejected, and explained" \
  "$(code -X POST "$API/api/update" -H "Authorization: $C" -H "$JS" -d '{}')" 409
chk ">>> ...and /api/version says so, so the UI doesn't offer an inert button" \
  "$(curl -s "$API/api/version" | j "['boot']")" False

chk ">>> /api/version answers without a session" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$API/api/version")" 200
chk ">>> ...and says which version it is" \
  "$(curl -s "$API/api/version" | python3 -c 'import sys,json;print(bool(json.load(sys.stdin).get("version")))')" True

# Feature tiers (which tools are listed, what the guide explains): internal/apitest.
# Switch on Code, which later checks use (repos); the views and artifacts have
# no switch.
code -X PATCH "$API/api/collections/features/records/$(curl -s "$API/api/collections/features/records" -H "Authorization: $SU" | j "['items'][0]['id']")" \
  -H "Authorization: $SU" -H "$JS" -d '{"code":true}' >/dev/null
chk ">>> each tool says whether it only reads (MCP annotations)" \
  "$(mcp "$A" "tools/list" "{}" | python3 -c 'import sys,json
t={x["name"]:x.get("annotations",{}) for x in json.load(sys.stdin)["result"]["tools"]}
print(t["document_read"].get("readOnlyHint"), t["document_delete"].get("destructiveHint"), t["document_edit"].get("destructiveHint"), bool(t["thread_create"].get("title")))')" "True True False True"
# The template a person copies to set up their assistant; it carries inside
# the short section the agent installs for itself. Served markdown, not strings inside
# the code.
chk ">>> the connect prompt comes out NOT filled in: the client fills the gaps" \
  "$(curl -s "$API/api/connect" | grep -c '{{token}}')" 1
chk ">>> ...and carries the section an agent installs, with the project gap" \
  "$(curl -s "$API/api/connect" | grep -c '<SLUG>')" 2
chk ">>> ...and asks permission to install the project section" \
  "$(curl -s "$API/api/connect" | grep -c 'Pregunta antes de añadir o reemplazar esta sección')" 1
# The section carries its version, set by the server; the same one goes in a
# header for the per-harness commands.
CONNV=$(curl -s -D - -o /dev/null "$API/api/connect" | tr -d '\r' | sed -nE 's/^[Xx]-[Bb]ubble-[Cc]onnect-[Vv]ersion: (.*)$/\1/p')
chk ">>> the connect prompt states its version in a header" "${#CONNV}" 16
chk "...and stamps it on the section that gets installed" \
  "$(curl -s "$API/api/connect" | grep -c "^Versión de esta sección: \`bubble-work connect $CONNV\`.$")" 1
chk "...and asks for it to be sent in X-Bubble-Connect" \
  "$(curl -s "$API/api/connect" | grep -c "X-Bubble-Connect: $CONNV")" 1
chk "...without leaving the version gap" \
  "$(curl -s "$API/api/connect" | grep -c '{{version}}')" 0
chk ">>> house_rules no longer exists: it was a second copy" \
  "$(curl -s "$API/api/house-rules" | grep -c '<SLUG>')" 0

# ---- the department's AGENTS.md: the lead writes it, every agent reads it ----
chk ">>> with no versions, agents_md inherits the shared defaults" \
  "$(mcptext "$A" agents_md '{}' | head -1 | sed -E 's/release [0-9a-f]{16}/release R/')" \
  "AGENTS.md (operators) · release R · reglas compartidas por defecto"
chk "...without installing or replacing a local section" \
  "$(mcptext "$A" agents_md '{}' | grep -c 'bubble-work connect')" 0
ARG="{\"role\":\"operators\",\"content\":\"x\",\"author\":\"$AID\"}"
chk ">>> a member does NOT create a version" \
  "$(pcode agents_md "$A" "$ARG")" 400
ARG="{\"role\":\"operators\",\"content\":\"x\",\"author\":\"$AID\"}"
chk ">>> the global lead does NOT sign a version in someone else's name" \
  "$(pcode agents_md "$C" "$ARG")" 400
ARG="{\"role\":\"operators\",\"content\":\"# WoW v1\",\"author\":\"$CID\"}"
chk ">>> the global lead does create their own" \
  "$(pcode agents_md "$C" "$ARG")" 200
post agents_md "$C" "{\"role\":\"operators\",\"content\":\"# WoW v2\",\"author\":\"$CID\"}" >/dev/null
post agents_md "$C" "{\"role\":\"planner\",\"content\":\"# Plan v1\",\"author\":\"$CID\"}" >/dev/null
# The department's way of working goes AT THE END, after the guide: the
# last thing the agent reads is what rules.
lastdept(){ sed -n '/^# Forma de trabajar del departamento/,$p' | sed -n 3p; }
chk ">>> a member gets the CURRENT operators one" \
  "$(mcptext "$A" agents_md '{}' | lastdept)" "# WoW v2"
chk "...with the author in the header" \
  "$(mcptext "$A" agents_md '{}' | head -1 | grep -c 'por Carol')" 1
chk ">>> the lead gets the planner one" \
  "$(mcptext "$C" agents_md '{}' | lastdept)" "# Plan v1"
chk "...and can read the operators one" \
  "$(mcptext "$C" agents_md '{"role":"operators"}' | lastdept)" "# WoW v2"
chk ">>> agents_md carries a short orientation" \
  "$(mcptext "$A" agents_md '{}' | sed -n 3p)" "# Bubble Work"
chk ">>> ...without the tool table or artifact protocol" \
  "$(mcptext "$A" agents_md '{}' | grep -cE '^## Tools por categoría|^# Protocolo de interrogatorio privado')" 0
AGV=$(list agents_md "$C" | j "['items'][0]['id']")
chk ">>> a version isn't edited" \
  "$(code -X PATCH "$API/api/collections/agents_md/records/$AGV" -H "Authorization: $C" -H "$JS" -d '{"content":"otra"}')" 403
chk ">>> nor deleted" \
  "$(code -X DELETE "$API/api/collections/agents_md/records/$AGV" -H "Authorization: $C")" 403

chk ">>> the guide is a prompt AND a tool (not every client lists prompts)" \
  "$(mcp "$A" "prompts/list" "{}" | python3 -c 'import sys,json
print(",".join(p["name"] for p in json.load(sys.stdin)["result"]["prompts"]))')" bubble-work
chk "/api/guide serves the on-demand agent reference" \
  "$(curl -s "$API/api/guide" | head -1)" "# Bubble Work — referencia para agentes"
chk "without a token, /mcp doesn't answer" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/mcp" -H "$JS" -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}')" 401

chk ">>> project_list respects the boundary: erin sees none" \
  "$(mcptext "$ER" project_list '{}' | python3 -c 'import sys,json
try: print(len(json.loads(sys.stdin.read()) or []))
except Exception: print(0)')" 0

# ---- an agent's full loop, by slug ----
echo
NT=$(mcptext "$A" thread_create '{"project":"alpha","name":"Trabajo del agente"}')
NTID=$(echo "$NT" | j "['id']")
chk ">>> an agent creates a thread by SLUG, without knowing ids" "$([ -n "$NTID" ] && echo si || echo no)" si
chk "...and the server gave it a number and a path" "$(echo "$NT" | j "['doc_path']")" "threads/$(echo "$NT" | j "['seq']")-trabajo-del-agente.md"

# `read` and `edit` answer in MARKDOWN, with a two-line header in front. The
# hash is taken from there — which is exactly what an agent will do.
hashof(){ echo "$1" | sed -nE 's/.*· hash ([a-f0-9]+).*/\1/p' | head -1; }

RD=$(mcptext "$A" document_read "{\"thread\":\"$NTID\"}")
H=$(hashof "$RD")
chk "read returns the hash the write needs" "$([ -n "$H" ] && echo si || echo no)" si
chk ">>> ...and says it must be sent back when writing" \
  "$(echo "$RD" | grep -c 'base')" 1
chk ">>> an empty document is said, not kept quiet" \
  "$(echo "$RD" | grep -c 'vacío')" 1

W1=$(mcptext "$A" document_replace "{\"thread\":\"$NTID\",\"base\":\"$H\",\"content\":\"# Trabajo\\n\\n- [ ] investigar el rate limit\\n\"}")
chk ">>> writes the document" "$(echo "$W1" | grep -c 'investigar el rate limit')" 1
chk ">>> ...and comes back as real markdown, without escaped \\n" \
  "$(echo "$W1" | grep -c '^# Trabajo$')" 1
H2=$(hashof "$W1")
chk ">>> ...with the NEW hash, to chain another change without rereading" \
  "$([ -n "$H2" ] && [ "$H2" != "$H" ] && echo si || echo no)" si
ARG="{\"thread\":\"$NTID\",\"base\":\"$H\",\"content\":\"pisado\"}"
chk ">>> writing with the old base is rejected over MCP too" \
  "$(mcptext "$A" document_replace "$ARG" | grep -c "changed since you read it")" 1
ARG="{\"thread\":\"$NTID\",\"base\":\"$H2\",\"edits\":[]}"
chk ">>> document_edit with no edits is rejected instead of writing nothing" \
  "$(mcptext "$A" document_edit "$ARG" | grep -c 'está vacío')" 1
W2=$(mcptext "$A" checkbox_toggle "{\"thread\":\"$NTID\",\"base\":\"$H2\",\"index\":0,\"done\":true}")
chk ">>> ticks the checkbox and returns the count" "$(echo "$W2" | grep -c '1 hechas')" 1
# The html exists for the web app, which asks for it through the API. Through this door
# it doubled the size without any agent ever reading it.
chk ">>> and the html does NOT travel over MCP" "$(echo "$W2" | grep -c '<h1>')" 0

# A thread's other files: `thread` + `path` reaches one of them (relative to the
# thread's folder), never its document in its place; a path out of the folder
# is refused, not redirected.
PGW=$(mcptext "$A" document_replace "{\"thread\":\"$NTID\",\"path\":\"apuntes.md\",\"base\":\"$E0\",\"content\":\"# Apuntes del agente\\n\"}")
chk ">>> thread + path writes one of the thread's files, not its document" "$(echo "$PGW" | head -1 | grep -c '/apuntes.md · hash ')" 1
chk "...and the thread's document is untouched" "$(mcptext "$A" document_read "{\"thread\":\"$NTID\"}" | grep -c 'Apuntes del agente')" 0
chk "...which now says what other files the thread has" "$(mcptext "$A" document_read "{\"thread\":\"$NTID\"}" | head -1 | grep -c 'apuntes.md')" 1
chk ">>> thread_get lists them as pages" "$(mcptext "$A" thread_get "{\"thread\":\"$NTID\"}" | j "['pages']")" "['apuntes.md']"
chk ">>> a path out of the thread's folder is refused, not redirected" \
  "$(mcptext "$A" document_read "{\"thread\":\"$NTID\",\"path\":\"../otro.md\"}" | grep -c 'no es un archivo de este hilo')" 1

# Reading a CHUNK. A 38 KB document is ten thousand tokens every time someone
# wants to fix one line; `search` says which line it's on and `read` fetches it.
#
# On a separate page, not in the thread's document: a test that overwrites what
# the previous one wrote leaves the following ones checking something else.
LONG=$(python3 -c "print('\\\\n'.join('linea %d' % i for i in range(1, 61)))")
ARG="{\"project\":\"alpha\",\"path\":\"docs/largo.md\",\"base\":\"$E0\",\"content\":\"$LONG\"}"
W3=$(mcptext "$A" document_replace "$ARG")
H3=$(hashof "$W3")
RD2=$(mcptext "$A" document_read '{"project":"alpha","path":"docs/largo.md","from":30,"lines":3}')
chk ">>> read brings only the chunk that was asked for" "$(echo "$RD2" | grep -c '^linea 3[012]$')" 3
chk ">>> ...and NOT what's outside it" "$(echo "$RD2" | grep -c '^linea 29$')" 0
chk ">>> ...saying which chunk it is and out of how many lines" \
  "$(echo "$RD2" | grep -c 'líneas 30–32 de 60')" 1
chk ">>> ...and how to ask for the rest" "$(echo "$RD2" | grep -c 'from: 33')" 1
chk ">>> the hash is the WHOLE document's, or a partial write would be false" \
  "$(hashof "$RD2")" "$H3"
chk ">>> asking past the end returns what there is, not an error" \
  "$(mcptext "$A" document_read '{"project":"alpha","path":"docs/largo.md","from":900,"lines":5}' | grep -c '^linea 60$')" 1
chk ">>> search says which line, so only that part can be read" \
  "$(mcptext "$A" document_search '{"project":"alpha","query":"linea 42"}' | j "[0]['line']")" 42
chk ">>> ...and with around it brings the context to quote it in an edit" \
  "$(mcptext "$A" document_search '{"project":"alpha","query":"linea 42","around":1}' | j "[0]['around']" | grep -c 'linea 41')" 1
chk ">>> ...and without asking it doesn't come" \
  "$(mcptext "$A" document_search '{"project":"alpha","query":"linea 42"}' | grep -c 'around')" 0

chk ">>> search finds what was just written" \
  "$(mcptext "$A" document_search '{"project":"alpha","query":"rate limit"}' | python3 -c 'import sys,json
h=json.loads(sys.stdin.read()) or []
print("si" if any("trabajo-del-agente" in x["path"] for x in h) else "no")')" si
ARG="{\"thread\":\"$NTID\",\"url\":\"https://example.com/pr/9\",\"title\":\"PR\"}"
chk ">>> link: external evidence" \
  "$(mcptext "$A" evidence_add "$ARG" | j "['url']")" "https://example.com/pr/9"

chk ">>> and the bubble warms because of it: the thread comes out hot" \
  "$(mcptext "$A" project_board '{"project":"alpha"}' | python3 -c 'import sys,json
d=json.loads(sys.stdin.read())
print(next(t["heat"]["lifecycle"] for t in d["threads"] if t["id"]=="'"$NTID"'"))')" hot
chk "...and the priority lives in its bubble, not in it" \
  "$(mcptext "$A" project_board '{"project":"alpha"}' | python3 -c 'import sys,json
d=json.loads(sys.stdin.read())
print(next(b["priority"] for b in d["bubbles"] if b["id"]=="'"$BU_P"'"))')" P1
ARG="{\"thread\":\"$NTID\"}"
chk ">>> completing is a state change, not an exam" \
  "$(mcptext "$A" thread_complete "$ARG" | j "['id']")" "$NTID"
chk "...and the board reflects it" \
  "$(mcptext "$A" project_board '{"project":"alpha"}' | python3 -c 'import sys,json
d=json.loads(sys.stdin.read())
print(next(t["heat"]["lifecycle"] for t in d["threads"] if t["id"]=="'"$NTID"'"))')" closed

ARG="{\"thread\":\"$NTID\"}"
chk ">>> erin can't reach the thread over MCP" \
  "$(mcptext "$ER" document_read "$ARG" | grep -c "not found")" 1

# The other half of the surface: an agent that only writes the document
# works blind — it can't say what the work is for, when it's due, who
# answers for the bubble that holds it, or read what was already done.
#
# Each body goes in a VARIABLE. Written inline inside "$( ... )" the shell
# eats the quote escapes and the JSON arrives broken; the server answers
# "malformed payload" and the test seems to pass against nothing.
echo
# Founding through MCP has to do EVERYTHING founding means: repository,
# the founder's membership, and the workflow. The hooks that do that on
# the web hang off the REQUEST, and this door doesn't go through one.
ARG="{\"name\":\"Laboratorio\"}"
NWS=$(mcptext "$B" project_create "$ARG" | j "['slug']")
chk ">>> an agent founds a workspace" "$NWS" laboratorio
chk ">>> ...and stays as its lead" \
  "$(curl -s "$API/api/collections/memberships/records?filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"workspace.slug='laboratorio'\"))")" \
     -H "Authorization: $B" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["items"][0]["role"] if d["items"] else "sin membresía")')" lead
chk ">>> ...with its workflow, or a thread would have nowhere to be" \
  "$(curl -s "$API/api/collections/states/records?filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"workspace.slug='laboratorio'\"))")" \
     -H "Authorization: $B" | j "['totalItems']")" 5
ARG="{\"project\":\"laboratorio\"}"
chk ">>> ...and alice doesn't see it: founding doesn't make it everyone's" \
  "$(mcptext "$A" document_list "$ARG" | grep -c "not found")" 1

ARG="{\"project\":\"alpha\",\"name\":\"Portal\",\"outcome\":\"la gente entra sin pedir ayuda\"}"
NBUB=$(mcptext "$A" bubble_create "$ARG" | j "['id']")
chk ">>> an agent creates a bubble with its outcome" "$([ -n "$NBUB" ] && echo si || echo no)" si

ARG="{\"bubble\":\"$NBUB\",\"owners\":[\"$AID\"]}"
chk ">>> ...and says who answers for it" \
  "$(mcptext "$A" bubble_update "$ARG" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)["owners"]))')" 1

ARG="{\"bubble\":\"$NBUB\",\"closure\":\"\"}"
chk ">>> closing without saying how it ended is rejected" \
  "$(mcptext "$A" bubble_close "$ARG" | grep -c 'di cómo terminó')" 1
ARG="{\"bubble\":\"$NBUB\",\"closure\":\"se resolvió en soporte\"}"
chk ">>> closing is a decision with a sentence, not a deletion" \
  "$(mcptext "$A" bubble_close "$ARG" | j "['closed']")" True
ARG="{\"bubble\":\"$NBUB\"}"
chk ">>> ...and it's reopened" "$(mcptext "$A" bubble_reopen "$ARG" | j "['closed']")" False

ARG="{\"thread\":\"$NTID\",\"bubble\":\"$NBUB\"}"
chk ">>> the thread moves to that bubble" "$(mcptext "$A" thread_update "$ARG" | j "['bubble']")" "$NBUB"
# Priority belongs to the BUBBLE: whoever orchestrates decides it, and the operator already has
# their own way of ordering their day.
ARG="{\"bubble\":\"$NBUB\",\"impact\":\"high\",\"urgency\":\"mid\"}"
chk ">>> the priority is set on the bubble" \
  "$(mcptext "$A" bubble_update "$ARG" | j "['impact']")" high
chk ">>> ...and the server derives it from impact x urgency" \
  "$(curl -s "$API/api/collections/bubble_priority/records/$NBUB" -H "Authorization: $A" | j "['priority']")" P2
# The date also belongs to the bubble: when that body of work has to be
# done. How it's split among its threads is up to whoever executes.
ARG="{\"bubble\":\"$NBUB\",\"due\":\"2026-12-31\"}"
chk ">>> the date is set on the bubble" \
  "$(mcptext "$A" bubble_update "$ARG" | j "['due_date'][:10]")" 2026-12-31
chk ">>> ...and the calendar reads it from there" \
  "$(curl -s "$API/api/collections/bubbles/records/$NBUB" -H "Authorization: $A" | j "['due_date'][:10]")" 2026-12-31
ARG="{\"bubble\":\"$NBUB\",\"due\":\"31/12/2026\"}"
chk ">>> a malformed date is rejected instead of being stored oddly" \
  "$(mcptext "$A" bubble_update "$ARG" | grep -c "a due date is a day")" 1
# The BUBBLE's date is the commitment; the task's is how it's split, and
# they're independent on purpose. With five tasks inside a bubble that's
# due on the 30th, all five look due on the 30th and the one blocking the others on
# Tuesday can't be told apart.
chk ">>> a task gets its own date again" \
  "$(curl -s -X PATCH "$API/api/collections/threads/records/$NTID" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d '{"due_date":"2026-12-24 00:00:00.000Z"}' \
     | python3 -c 'import sys,json;print(json.load(sys.stdin)["due_date"][:10])')" 2026-12-24
chk ">>> ...and does NOT touch its bubble's: one is the commitment, the other the split" \
  "$(curl -s "$API/api/collections/bubbles/records/$NBUB" -H "Authorization: $A" \
     | python3 -c 'import sys,json;print(json.load(sys.stdin)["due_date"][:10])')" 2026-12-31

chk ">>> the board carries the thread's own deadline to the calendar" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c "import sys,json;print(next(t.get('due_date','') for t in json.load(sys.stdin)['threads'] if t['id']=='$NTID'))")" 2026-12-24
chk ">>> the aggregated board also keeps that deadline" \
  "$(curl -s "$API/api/board" -H "Authorization: $A" | python3 -c "import sys,json;print(next(t.get('due_date','') for t in json.load(sys.stdin)['threads'] if t['id']=='$NTID'))")" 2026-12-24

# The inbox belongs to PEOPLE: it's captured and triaged in the app. An agent
# working from the inbox works outside the piece someone took on, so
# the door doesn't exist — neither for writing nor for reading.
ARG="{\"note\":\"el portal tarda en cargar\"}"
chk ">>> an agent does NOT capture: the tool doesn't exist" \
  "$(mcptext "$B" capture "$ARG" | python3 -c 'import sys,json
d=json.load(sys.stdin); print("error" if "error" in d or not d.get("result",{}).get("content") else "creada")')" error

ARG="{\"name\":\"Soporte sin fricción\",\"outcome\":\"nadie escribe dos veces\"}"
chk ">>> the global lead creates an objective" \
  "$(mcptext "$C" objective_create "$ARG" | python3 -c 'import sys,json;print("si" if json.load(sys.stdin).get("id") else "no")')" si
ARG="{\"name\":\"Mío\"}"
chk ">>> and a workspace lead does NOT: the strategic layer belongs to the department" \
  "$(mcptext "$A" objective_create "$ARG" | grep -c "not found")" 1

chk ">>> the plan: objectives belong to the global lead" \
  "$(mcptext "$C" objective_list "{}" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)["objectives"]) >= 1)')" True
chk ">>> ...whoever isn't one sees the plan with no objectives" \
  "$(mcptext "$A" objective_list "{}" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)["objectives"]))')" 0
chk ">>> ...and the inbox does NOT cross MCP, not even their own" \
  "$(mcptext "$B" objective_list "{}" | python3 -c 'import sys,json;print("inbox" in json.load(sys.stdin))')" False

ARG="{\"thread\":\"$NTID\"}"
chk ">>> timeline: what happened to the thread and when" \
  "$(mcptext "$A" thread_history "$ARG" | python3 -c 'import sys,json
ks=[m["kind"] for m in json.load(sys.stdin)]
print("si" if "thread-created" in ks and "document-changed" in ks else ks)')" si
chk ">>> erin doesn't see the timeline of a thread she can't reach" \
  "$(mcptext "$ER" thread_history "$ARG" | grep -c "not found")" 1

ARG="{\"project\":\"alpha\",\"path\":\"docs/agente.md\",\"base\":\"$E0\",\"content\":\"# Del agente\\n\"}"
chk ">>> an agent writes a wiki page" \
  "$(mcptext "$A" document_replace "$ARG" | grep -c '^docs/agente.md · hash ')" 1
ARG="{\"project\":\"alpha\",\"path\":\"docs/agente.md\"}"
chk "...and deletes it" "$(mcptext "$A" document_delete "$ARG" | j "['deleted']")" True
ARG="{\"project\":\"alpha\",\"path\":\"threads/1-renombrado.md\"}"
chk ">>> but a thread's own document isn't deleted through that door" \
  "$(mcptext "$A" document_delete "$ARG" | grep -c "goes when the thread does")" 1

# ------------------------------- the AI: ideas, My space, pins, card… ----
# What an agent can do besides writing documents. The same rules as the
# application, checked here, because `app.Save` doesn't know them.
echo
chk ">>> people_list says who is who, and which one I am, without emails" \
  "$(mcptext "$A" people_list '{}' | python3 -c 'import sys,json
d=json.load(sys.stdin); me=[p for p in d if p.get("me")]
print(len(me), me[0]["id"]=="'"$AID"'", any("email" in p for p in d))')" "1 True False"

EV_IDEA=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
IDEA=$(mcptext "$B" dump_capture '{"note":"Probar un modo oscuro en el portal","body":"lo pidió un cliente"}')
IDEAID=$(echo "$IDEA" | j "['id']")
chk ">>> an agent captures an IDEA in its person's Dump" "$(echo "$IDEA" | j "['source']")" app
chk "...signed by its person" \
  "$(curl -s "$API/api/collections/dump_items/records/$IDEAID" -H "Authorization: $B" | j "['captured_by']")" "$BID"
chk "...and an idea is NOT work: no event" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$EV_IDEA"
WAIDEA=$(curl -s -X POST "$API/api/collections/dump_items/records" -H "Authorization: $SU" -H "$JS" \
  -d "{\"note\":\"¿Hay demo el jueves?\",\"body\":\"¿Hay demo el jueves?\\nLo pregunta el cliente\",\"captured_by\":\"$BID\",\"team\":\"$TI\",\"source\":\"whatsapp\",\"source_ref\":\"t-ai-1\",\"source_from\":\"Ana Ventas\"}" | j "['id']")
chk ">>> what arrives via WhatsApp shows up as an idea, with who sent it" \
  "$(mcptext "$B" dump_list '{"source":"whatsapp"}' | python3 -c 'import sys,json
d=[x for x in json.load(sys.stdin) if x["id"]=="'"$WAIDEA"'"]; print(d[0]["from"], d[0]["source"], d[0]["decided"])')" "Ana Ventas whatsapp False"
ARG="{\"idea\":\"$WAIDEA\"}"
chk "...and its full message can be read" \
  "$(mcptext "$B" dump_read "$ARG" | j "['body']" | grep -c 'Lo pregunta el cliente')" 1
ARG="{\"idea\":\"$WAIDEA\"}"
chk ">>> alice does not read bob's captures" \
  "$(mcptext "$A" dump_read "$ARG" | grep -c 'not found')" 1
chk "...nor are they in her list" \
  "$(mcptext "$A" dump_list '{}' | python3 -c 'import sys,json;print(any(x["id"]=="'"$IDEAID"'" for x in json.load(sys.stdin)))')" False
chk ">>> a lead of the team reads them, and who sent a WhatsApp message" \
  "$(curl -s "$API/api/collections/dump_items/records/$WAIDEA" -H "Authorization: $C" | j "['source_from']")" "Ana Ventas"
chk ">>> the old tool names still answer, for one release" \
  "$(mcptext "$B" inbox_list '{}' | python3 -c 'import sys,json;print(any(x["id"]=="'"$IDEAID"'" for x in json.load(sys.stdin)))')" True
chk ">>> the global lead sees them all" \
  "$(mcptext "$C" dump_list '{}' | python3 -c 'import sys,json;print(any(x["id"]=="'"$IDEAID"'" for x in json.load(sys.stdin)))')" True
chk ">>> the tool says an idea is not work" \
  "$(mcp "$A" "tools/list" "{}" | python3 -c 'import sys,json
print([t for t in json.load(sys.stdin)["result"]["tools"] if t["name"]=="dump_list"][0]["description"].count("no trabajo"))')" 1
ARG="{\"idea\":\"$IDEAID\",\"note\":\"Modo oscuro en el portal\"}"
chk ">>> correct an idea" \
  "$(mcptext "$B" dump_update "$ARG" | j "['note']")" "Modo oscuro en el portal"
ARG="{\"idea\":\"$IDEAID\",\"thread\":\"zzzzzzzzzzzzzzz\"}"
chk ">>> recording where it went requires work that exists" \
  "$(mcptext "$B" dump_triage "$ARG" | grep -c 'not found')" 1
ARG="{\"idea\":\"$IDEAID\",\"thread\":\"$NTID\"}"
chk "...and then it is decided, pointing at the thread" \
  "$(mcptext "$B" dump_triage "$ARG" | j "['decided']")" True
chk "...and stops showing up among the ones nobody has decided" \
  "$(mcptext "$B" dump_list '{}' | python3 -c 'import sys,json;print(any(x["id"]=="'"$IDEAID"'" for x in json.load(sys.stdin)))')" False
ARG="{\"idea\":\"$WAIDEA\"}"
chk ">>> discard an idea" "$(mcptext "$B" dump_delete "$ARG" | j "['deleted']")" True

N1=$(mcptext "$A" space_note_create '{"title":"Ideas sueltas","color":"menta"}')
N1ID=$(echo "$N1" | j "['id']")
chk ">>> an agent sticks a note on My space, with a color by name" "$(echo "$N1" | j "['color']")" "#bcebd9"
N2=$(mcptext "$A" space_note_create '{"title":"Otra"}')
N2ID=$(echo "$N2" | j "['id']")
chk "...with no position, it lands to the right of the existing ones" \
  "$(python3 -c "print($(echo "$N2" | j "['x']") > $(echo "$N1" | j "['x']"))")" True
ARG="{\"notes\":[{\"note\":\"$N1ID\",\"x\":0,\"y\":0},{\"note\":\"$N2ID\",\"x\":0,\"y\":300,\"w\":5000}]}"
chk ">>> arrange several at once" \
  "$(mcptext "$A" space_note_arrange "$ARG" | python3 -c 'import sys,json
d=json.load(sys.stdin); print(len(d), d[1]["y"], d[1]["w"])')" "2 300 1200"
ARG="{\"notes\":[{\"note\":\"$N1ID\",\"x\":10,\"y\":10},{\"note\":\"zzzzzzzzzzzzzzz\",\"x\":0,\"y\":0}]}"
chk ">>> ...all or nothing" \
  "$(mcptext "$A" space_note_arrange "$ARG" | grep -c 'not found')" 1
chk "...and the first one didn't move" \
  "$(mcptext "$A" space_note_list '{}' | python3 -c 'import sys,json;print([n["x"] for n in json.load(sys.stdin) if n["id"]=="'"$N1ID"'"][0])')" 0
ARG="{\"note\":\"$N1ID\",\"color\":\"verde chillón\"}"
chk ">>> a color not in the palette is rejected" \
  "$(mcptext "$A" space_note_update "$ARG" | grep -c 'paleta')" 1
ARG="{\"note\":\"$N1ID\",\"title\":\"mía\"}"
chk ">>> nobody else touches My space, not even the global lead" \
  "$(mcptext "$C" space_note_update "$ARG" | grep -c 'not found')" 1
chk "...nor sees it in their list" \
  "$(mcptext "$C" space_note_list '{}' | python3 -c 'import sys,json;print(any(n["id"]=="'"$N1ID"'" for n in json.load(sys.stdin)))')" False
ARG="{\"note\":\"$N2ID\"}"
chk ">>> delete a note" "$(mcptext "$A" space_note_delete "$ARG" | j "['deleted']")" True

pins_of(){ python3 -c 'import sys,json;print(sum(1 for p in json.load(sys.stdin) if p["thread"]=="'"$NTID"'"))'; }
ARG="{\"thread\":\"$NTID\"}"
chk ">>> pin a thread" "$(mcptext "$A" pin_add "$ARG" | pins_of)" 1
ARG="{\"thread\":\"$NTID\"}"
chk "...twice doesn't duplicate it" "$(mcptext "$A" pin_add "$ARG" | pins_of)" 1
ARG="{\"thread\":\"$NTID\"}"
chk "...and the card says so" "$(mcptext "$A" thread_get "$ARG" | j "['pinned']")" True
ARG="{\"thread\":\"$NTID\"}"
chk ">>> erin doesn't pin what she can't reach" "$(mcptext "$ER" pin_add "$ARG" | grep -c 'not found')" 1
ARG="{\"thread\":\"$NTID\"}"
chk ">>> unpin it" "$(mcptext "$A" pin_remove "$ARG" | pins_of)" 0
PREFROW=$(curl -s "$API/api/collections/prefs/records" -H "Authorization: $A" | j "['items'][0]['id']")
curl -s -o /dev/null -X DELETE "$API/api/collections/prefs/records/$PREFROW" -H "Authorization: $SU"

TG=$(mcptext "$A" thread_get "{\"thread\":\"$NTID\"}")
chk ">>> thread_get brings the card: possible states with their group" \
  "$(echo "$TG" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["state_group"], any(s["group"]=="completed" for s in d["states"]))')" "completed True"
OPEN_STATE=$(echo "$TG" | python3 -c 'import sys,json;print([s["name"] for s in json.load(sys.stdin)["states"] if s["group"]!="completed"][0])')
DONE_STATE=$(echo "$TG" | python3 -c 'import sys,json;print([s["name"] for s in json.load(sys.stdin)["states"] if s["group"]=="completed"][0])')
ARG="{\"thread\":\"$NTID\",\"assignees\":[\"$BID\"],\"due\":\"2026-11-30\",\"labels\":[\"cliente\",\"portal\"],\"state\":\"$OPEN_STATE\"}"
mcptext "$A" thread_update "$ARG" >/dev/null
ARG="{\"thread\":\"$NTID\"}"
chk ">>> assign, due date, labels (created if missing) and reopen, in one call" \
  "$(mcptext "$A" thread_get "$ARG" | python3 -c 'import sys,json
d=json.load(sys.stdin); print(d["assignees"][0]["id"]=="'"$BID"'", d["due_date"], ",".join(sorted(d["labels"])), d["state_group"]!="completed")')" "True 2026-11-30 cliente,portal True"
ARG="{\"thread\":\"$NTID\",\"assignees\":[\"zzzzzzzzzzzzzzz\"]}"
chk ">>> a person who doesn't exist is rejected" \
  "$(mcptext "$A" thread_update "$ARG" | grep -c 'people_list')" 1
ARG="{\"thread\":\"$NTID\",\"state\":\"Nada\"}"
chk ">>> a state that doesn't exist says which ones there are" \
  "$(mcptext "$A" thread_update "$ARG" | grep -c 'tiene:')" 1
mcptext "$A" thread_update "{\"thread\":\"$NTID\",\"state\":\"$DONE_STATE\"}" >/dev/null
chk ">>> moving it to a completed state IS finishing it: the event stays" \
  "$(mcptext "$A" change_list '{"project":"alpha"}' | python3 -c 'import sys,json
print(sum(1 for c in json.load(sys.stdin) if c.get("thread")=="'"$NTID"'" and c["kind"]=="thread-completed"))')" 2

T2=$(mcptext "$A" thread_create '{"project":"alpha","name":"Depende del agente"}' | j "['id']")
REL=$(mcptext "$A" thread_relate "{\"thread\":\"$NTID\",\"related\":\"$T2\",\"type\":\"blocking\"}" | j "['id']")
ARG="{\"thread\":\"$T2\"}"
chk ">>> relate: a dependency is said with a relation" \
  "$(mcptext "$A" thread_get "$ARG" | python3 -c 'import sys,json
r=json.load(sys.stdin)["relations"][0]; print(r["type"], r["thread"]=="'"$NTID"'")')" "blocked_by True"
ARG="{\"thread\":\"$T2\",\"related\":\"$NTID\",\"type\":\"relates_to\"}"
chk "...not twice" \
  "$(mcptext "$A" thread_relate "$ARG" | grep -c 'ya están relacionados')" 1
ARG="{\"relation\":\"$REL\"}"
chk "...and it is removed" "$(mcptext "$A" thread_unrelate "$ARG" | j "['deleted']")" True
ARG="{\"thread\":\"$NTID\",\"related\":\"$T2\",\"type\":\"relates_to\"}"
chk ">>> erin doesn't relate what she can't reach" \
  "$(mcptext "$ER" thread_relate "$ARG" | grep -c 'not found')" 1

chk ">>> change_list: what happened, with names and whether it warmed" \
  "$(mcptext "$A" change_list '{}' | python3 -c 'import sys,json
c=[x for x in json.load(sys.stdin) if x.get("thread")=="'"$T2"'" and x["kind"]=="thread-created"][0]; print(c["name"], c["warms"], c["project"])')" "Depende del agente True alpha"
chk ">>> erin doesn't see alpha's changes" "$(mcptext "$ER" change_list '{"project":"alpha"}' | grep -c 'not found')" 1
chk "...nor in the total" "$(mcptext "$ER" change_list '{}')" "[]"
chk ">>> a malformed since is rejected" "$(mcptext "$A" change_list '{"since":"ayer"}' | grep -c 'RFC 3339')" 1

ARG="{\"thread\":\"$T2\",\"sequence\":30}"
chk ">>> only a team lead orders the sequence" \
  "$(mcptext "$A" sequence_set "$ARG" | grep -c 'lead del equipo')" 1
ARG="{\"thread\":\"$T2\",\"sequence\":30}"
chk "...the lead does" "$(mcptext "$C" sequence_set "$ARG" | j "['sequence']")" 30
mcptext "$C" sequence_set "{\"thread\":\"$T2\",\"sequence\":0}" >/dev/null
T2SEQ=$(curl -s "$API/api/collections/threads/records/$T2" -H "Authorization: $SU" | j "['seq']")
curl -s -X DELETE "$API/api/collections/threads/records/$T2" -H "Authorization: $A" >/dev/null

# E1, per-project counter: with MAX(seq)+1, deleting the last thread gave its
# number (and its URL /w/alpha/t/N) away to the next one.
NUM1=$(mcptext "$A" thread_create '{"project":"alpha","name":"Después del borrado"}')
chk ">>> deleting the last thread doesn't free its number (MCP)" "$(echo "$NUM1" | j "['seq']")" "$((T2SEQ + 1))"
NUMID=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Otro después\"}")
chk "...nor via REST, which uses the same counter" "$(echo "$NUMID" | j "['seq']")" "$((T2SEQ + 2))"
curl -s -X DELETE "$API/api/collections/threads/records/$(echo "$NUMID" | j "['id']")" -H "Authorization: $A" >/dev/null
NUM3=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Tercero\"}")
chk "...nor after deleting the one created via REST" "$(echo "$NUM3" | j "['seq']")" "$((T2SEQ + 3))"
rm -f /tmp/bubble-par-*.json
# Only these curls: a `wait` with no pids would also wait for the test server.
PAR=""
for i in 1 2 3 4 5 6 7 8; do
  curl -s -o "/tmp/bubble-par-$i.json" -X POST "$API/api/collections/threads/records" -H "Authorization: $A" -H "$JS" \
    -d "{\"workspace\":\"$ALPHA\",\"name\":\"Paralelo $i\"}" &
  PAR="$PAR $!"
done
# shellcheck disable=SC2086
wait $PAR
chk ">>> eight creates at once: eight threads, eight distinct consecutive numbers" \
  "$(python3 -c 'import json,glob
r=[json.load(open(f)) for f in glob.glob("/tmp/bubble-par-*.json")]
s=sorted(x.get("seq",0) for x in r)
print(len(r), len(set(s)), s[-1]-s[0] if s else -1, all(x.get("id") for x in r))')" "8 8 7 True"
for f in /tmp/bubble-par-*.json; do
  curl -s -X DELETE "$API/api/collections/threads/records/$(j "['id']" < "$f")" -H "Authorization: $A" >/dev/null
done
rm -f /tmp/bubble-par-*.json
for x in "$NUM1" "$NUM3"; do
  curl -s -X DELETE "$API/api/collections/threads/records/$(echo "$x" | j "['id']")" -H "Authorization: $A" >/dev/null
done
chk ">>> the counter is internal: there is no collection to read" \
  "$(code "$API/api/collections/thread_counters/records" -H "Authorization: $SU")" 404

# By this point bob is alpha's lead and alice a member (the membership tests
# above swapped them).
chk ">>> someone not in the project doesn't link repositories" \
  "$(mcptext "$ER" repo_link '{"project":"alpha","url":"github.com/cuby/portal"}' | grep -c 'not found')" 1
chk ">>> a member who isn't lead doesn't either" \
  "$(mcptext "$A" repo_link '{"project":"alpha","url":"github.com/cuby/portal"}' | grep -c 'sólo un lead')" 1
RP=$(mcptext "$B" repo_link '{"project":"alpha","url":"github.com/cuby/portal","name":"portal"}')
RPID=$(echo "$RP" | j "['id']")
chk ">>> the project lead does, and the URL is completed" "$(echo "$RP" | j "['url']")" "https://github.com/cuby/portal"
chk "...and repo_list brings its id to remove it" \
  "$(mcptext "$A" repo_list '{"project":"alpha"}' | python3 -c 'import sys,json;print(any(r["id"]=="'"$RPID"'" for r in json.load(sys.stdin)))')" True
chk ">>> a URL that isn't a repository's is rejected" \
  "$(mcptext "$B" repo_link '{"project":"alpha","url":"github.com"}' | grep -c 'no es la URL')" 1
ARG="{\"repo\":\"$RPID\"}"
chk ">>> a member doesn't remove it" "$(mcptext "$A" repo_unlink "$ARG" | grep -c 'sólo un lead')" 1
ARG="{\"repo\":\"$RPID\"}"
chk ">>> the lead does" "$(mcptext "$B" repo_unlink "$ARG" | j "['deleted']")" True

ART=$(mcptext "$A" artifact_create '{"kind":"markdown","topic":"Para listar"}' | j "['id']")
chk ">>> artifact_list: my artifacts, to resume them in another session" \
  "$(mcptext "$A" artifact_list '{}' | python3 -c 'import sys,json;print([a["status"] for a in json.load(sys.stdin) if a["id"]=="'"$ART"'"][0])')" open
ARG="{\"id\":\"$ART\",\"pinned\":true}"
chk "...pin one" "$(mcptext "$A" artifact_pin "$ARG" | j "['pinned']")" True
chk "...and nobody lists anyone else's, not even the global lead" "$(mcptext "$C" artifact_list '{}' | grep -c "$ART")" 0
ARG="{\"id\":\"$ART\"}"
chk ">>> bob doesn't delete alice's" "$(mcptext "$B" artifact_delete "$ARG" | grep -c 'not found')" 1
ARG="{\"id\":\"$ART\"}"
chk ">>> delete it" "$(mcptext "$A" artifact_delete "$ARG" | j "['deleted']")" True

chk ">>> administration stays in the application: there are no tools" \
  "$(mcp "$C" "tools/list" "{}" | python3 -c 'import sys,json
n=[t["name"] for t in json.load(sys.stdin)["result"]["tools"]]
print(sum(1 for x in n if x.startswith(("person_","people_create","token_","membership_","channel_","prompt_","inventory_access"))))')" 0

# ------------------------------------------------------ no kanban ----
#
# The kanban was removed entirely (PLAN.md): no columns, no «where is it in the
# plan» and no manual ordering inside a column.
echo
chk ">>> there are no module columns anymore" "$(code "$API/api/collections/stages/records" -H "Authorization: $C")" 404
chk "...nor task ones" "$(code "$API/api/collections/thread_stages/records" -H "Authorization: $C")" 404
chk ">>> a bubble no longer carries a stage or rank" \
  "$(curl -s "$API/api/collections/bubbles/records/$BU_P" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);print("stage" in d or "rank" in d)')" False

# ------------------------------------------------------ bubble brief ----
#
# The long part of the plan goes in `brief`, not in the outcome: the outcome is
# the one-sentence contract, and stretching it into the plan's notebook would
# have made it unreadable on the board.
echo
LONGBRIEF=$(python3 -c "print('# Plan\\\\n\\\\n' + 'contexto. ' * 120)")
ARG="{\"brief\":\"$LONGBRIEF\"}"
chk ">>> a bubble carries a long brief, with markdown" \
  "$(code -X PATCH "$API/api/collections/bubbles/records/$BU_P" -H "Authorization: $A" -H "$JS" -d "$ARG")" 200
ARG="{\"outcome\":\"$LONGBRIEF\"}"
chk ">>> ...and the outcome is still one sentence: 500 at most" \
  "$(code -X PATCH "$API/api/collections/bubbles/records/$BU_P" -H "Authorization: $A" -H "$JS" -d "$ARG")" 400

# --------------------------------------------------- bubble objective ----
#
# An objective says WHAT a body of work is FOR, and the body of work is the
# bubble. Hung on each thread, it forced the same answer to be repeated on
# every piece and let two pieces of the same thing contradict each other.
echo
OBJ2=$(post objectives "$C" '{"name":"Que el portal aguante la hora pico"}' | j "['id']")
ARG="{\"objective\":\"$OBJ2\"}"
chk ">>> a bubble hangs from a department objective" \
  "$(code -X PATCH "$API/api/collections/bubbles/records/$BU_P" -H "Authorization: $A" -H "$JS" -d "$ARG")" 200
chk ">>> ...and the plan counts them per objective, not per thread" \
  "$(mcptext "$C" objective_list '{}' | python3 -c 'import sys,json
d=json.loads(sys.stdin.read())
print(sum(o["bubbles"] for o in d["objectives"]))')" 1
chk ">>> a thread no longer has its own objective" \
  "$(curl -s "$API/api/collections/threads/records/$T5" -H "Authorization: $A" | grep -c '"objective"')" 0

# ---------------------------------------------------------- inventory ----
#
# Where what makes all this work lives. SEEING it is assigned, and assigned with
# a row: that is how belonging is said in all the rest of this model.
echo
GRP=$(post inventory_groups "$C" '{"name":"VPS","note":"máquinas que sostienen esto"}' | j "['id']")
chk ">>> the global lead sets up an inventory group" "$([ -n "$GRP" ] && echo si || echo no)" si
chk ">>> ...and a workspace lead does NOT: the inventory belongs to the department" \
  "$(pcode inventory_groups "$A" '{"name":"Mío"}')" 400
ITM=$(post inventory_items "$C" "{\"group\":\"$GRP\",\"name\":\"vps-01\",\"provider\":\"Hetzner\",\"cost\":\"6 EUR/mes\",\"renews_at\":\"2027-01-01 00:00:00.000Z\"}" | j "['id']")
chk ">>> ...and an item inside, with its provider and its renewal" "$([ -n "$ITM" ] && echo si || echo no)" si

chk ">>> without an assignment it is NOT visible: not the groups" \
  "$(list inventory_groups "$A" | j "['totalItems']")" 0
chk ">>> ...nor what's inside" \
  "$(list inventory_items "$A" | j "['totalItems']")" 0
# With zero access rows, "empty ?= empty" was true and the inventory could be
# seen from an anonymous session — empty, which is exactly when nobody would notice.
chk ">>> nor anonymous, not even with the inventory just created" \
  "$(curl -s "$API/api/collections/inventory_groups/records" | j "['totalItems']")" 0

ARG="{\"user\":\"$AID\"}"
chk ">>> assigning access is writing a ROW" \
  "$(pcode inventory_access "$C" "$ARG")" 200
chk ">>> ...and with it alice now sees it" \
  "$(list inventory_groups "$A" | j "['totalItems']")" 1
chk ">>> ...but bob still doesn't" \
  "$(list inventory_groups "$B" | j "['totalItems']")" 0
ARG="{\"user\":\"$BID\"}"
chk ">>> nobody assigns themselves" \
  "$(pcode inventory_access "$B" "$ARG")" 400
chk ">>> a viewer only sees THEIR own assignment, so they can ask whether it applies to them" \
  "$(list inventory_access "$A" | j "['totalItems']")" 1
ARG="{\"group\":\"$GRP\",\"name\":\"mío\"}"
chk ">>> and with access it is READ, but not written: the cupboard is the lead's" \
  "$(pcode inventory_items "$A" "$ARG")" 400
# Over MCP it is READ, with the same key: the access row. The cupboard is still
# the lead's, and `vault` is a link — this server keeps no secrets, so it can't
# hand one out through any door.
chk ">>> an agent with access reads the inventory" \
  "$(mcptext "$A" inventory_list '{}' | grep -c 'vps-01')" 1
chk ">>> ...and gets where the password is, never what it is" \
  "$(mcptext "$A" inventory_list '{}' | grep -c 'password')" 0
# `ErrDenied` says "not found", the same answer the application gives: whoever
# can't reach something doesn't learn that it exists.
chk ">>> without an assignment, the agent can't either: bob doesn't read it" \
  "$(mcptext "$B" inventory_list '{}' | grep -c 'not found')" 1
chk ">>> who sees the inventory is assigned by hand: there is no tool for that" \
  "$(mcp "$A" "tools/list" "{}" | grep -c 'inventory_access')" 0

ARG="{\"group\":\"$GRP\",\"name\":\"colado\"}"
chk ">>> writing the inventory belongs to the global lead" \
  "$(mcptext "$A" inventory_item_create "$ARG" | grep -c 'lead global')" 1
G2=$(mcptext "$C" inventory_group_create '{"name":"Dominios"}' | j "['id']")
IT=$(mcptext "$C" inventory_item_create "{\"group\":\"$G2\",\"name\":\"cuby.mx\",\"provider\":\"Cloudflare\",\"vault\":\"https://vault.example/cuby-mx\",\"renews_at\":\"2027-01-15\",\"notes\":\"DNS en Cloudflare\"}" | j "['id']")
chk ">>> the global lead registers a domain" "$([ -n "$IT" ] && echo si || echo no)" si
chk "...and whoever has access sees it, with its group and its note" \
  "$(mcptext "$A" inventory_list '{}' | python3 -c 'import sys,json
d=json.load(sys.stdin); i=[x for x in d["items"] if x["id"]=="'"$IT"'"][0]
print(i["group"], i["group_id"]=="'"$G2"'", i["renews_at"], i["note"], any(g["id"]=="'"$G2"'" for g in d["groups"]))')" "Dominios True 2027-01-15 DNS en Cloudflare True"
ARG="{\"item\":\"$IT\",\"vault\":\"hunter2\"}"
chk ">>> a vault that isn't a link is rejected: never a credential" \
  "$(mcptext "$C" inventory_item_update "$ARG" | grep -c 'enlace http')" 1
ARG="{\"group\":\"$G2\"}"
chk ">>> a group with items isn't deleted" \
  "$(mcptext "$C" inventory_group_delete "$ARG" | grep -c 'muévelas')" 1
ARG="{\"item\":\"$IT\"}"
chk "...the item is deleted" "$(mcptext "$C" inventory_item_delete "$ARG" | j "['deleted']")" True
ARG="{\"group\":\"$G2\"}"
chk "...and then the empty group" "$(mcptext "$C" inventory_group_delete "$ARG" | j "['deleted']")" True

curl -s -o /dev/null -X DELETE "$API/api/collections/inventory_groups/records/$GRP" -H "Authorization: $C"
chk ">>> deleting a group takes what was inside with it" \
  "$(list inventory_items "$C" | j "['totalItems']")" 0

# ------------------------------------------------------- releasing ----
#
# The two scripts that decide the version and write its notes. They are tested
# by their EXIT CODE because that is how CI uses them, and that is how the first
# release failed: `notes.sh` ended in `[[ -n "$last" ]] && echo …`, and on the
# first version —which has no previous one— that test is false, the script
# exited 1 and the workflow died without tagging anything.
echo
scripts/release/version.sh >/dev/null 2>&1
chk ">>> version.sh exits fine even when there is nothing to release" "$?" 0
scripts/release/notes.sh >/dev/null 2>&1
chk ">>> notes.sh exits fine even when a section is empty" "$?" 0
# And that it SAYS something: this repository has used `feat:` for many
# commits, so notes without a single section would be a sed that stopped
# recognizing the convention.
chk ">>> ...and the notes bring at least one section" \
  "$([ "$(scripts/release/notes.sh | grep -c '^### ')" -ge 1 ] && echo si || echo no)" si

# ------------------------------------------------------------- repos ----
#
# Where the CODE lives. One row per repository, belonging to the workspace: its
# members see it and its lead writes it — the same sentence that governs
# everything else that belongs to a workspace.
#
# At this point in the script alpha's lead is BOB: alice promoted him and
# demoted herself a few sections above. The roles here are the ones at this
# point in the story, not the ones at the start.
echo
REPO=$(post workspace_repos "$B" "{\"workspace\":\"$ALPHA\",\"url\":\"https://github.com/cuby/bubble-work\"}" | j "['id']")
chk ">>> the workspace lead links a repository" "$([ -n "$REPO" ] && echo si || echo no)" si
chk ">>> ...a member SEES it" \
  "$(list workspace_repos "$A" | j "['totalItems']")" 1
ARG="{\"workspace\":\"$ALPHA\",\"url\":\"https://github.com/alice/suyo\"}"
chk ">>> ...but doesn't link any" \
  "$(pcode workspace_repos "$A" "$ARG")" 400
ARG="{\"workspace\":\"$ALPHA\",\"url\":\"https://github.com/cuby/bubble-work\"}"
chk ">>> the same repository twice is rejected (unique index)" \
  "$(pcode workspace_repos "$B" "$ARG")" 400
ARG="{\"workspace\":\"$ALPHA\",\"url\":\"https://github.com/cuby/otro\"}"
chk ">>> the global lead links too, as in everything else" \
  "$(pcode workspace_repos "$C" "$ARG")" 200
chk ">>> someone not in the workspace doesn't see where the code is" \
  "$(list workspace_repos "$ER" | j "['totalItems']")" 0
chk ">>> nor anonymous" \
  "$(curl -s "$API/api/collections/workspace_repos/records" | j "['totalItems']")" 0
ARG='{"project":"alpha"}'
chk ">>> an agent asks where the code lives" \
  "$(mcptext "$B" repo_list "$ARG" | grep -c 'cuby/bubble-work')" 1
chk ">>> ...and can't link any: the tool doesn't exist" \
  "$(mcp "$B" "tools/list" "{}" | grep -c 'add_repo\|link_repo')" 0
chk ">>> erin doesn't reach the workspace, not through that door either" \
  "$(mcptext "$ER" repo_list "$ARG" | grep -c 'not found')" 1

chk ">>> removing a repository is the lead's, not the member's" \
  "$(code -X DELETE "$API/api/collections/workspace_repos/records/$REPO" -H "Authorization: $A")" 404
chk ">>> ...and the lead does remove it" \
  "$(code -X DELETE "$API/api/collections/workspace_repos/records/$REPO" -H "Authorization: $B")" 204

# ------------------------------------------------------------ images ----
echo
PNG=/tmp/bubble-test.png
printf '\x89PNG\r\n\x1a\n' > "$PNG"; head -c 300 /dev/urandom >> "$PNG"
UP=$(curl -s -X POST "$API/api/workspaces/$ALPHA/asset" -H "Authorization: $A" \
  -F "file=@$PNG" -F "name=Mi Diagrama.png")
chk ">>> an image is uploaded and lands in assets/" "$(echo "$UP" | j "['path']")" "assets/mi-diagrama.png"
chk "...and returns the url to embed it" \
  "$(echo "$UP" | j "['url']")" "/api/workspaces/$ALPHA/file?path=assets/mi-diagrama.png"

FILEURL="$API/api/workspaces/$ALPHA/file?path=assets/mi-diagrama.png"
chk ">>> it is served with its content-type" \
  "$(curl -s -o /dev/null -w '%{content_type}' "$FILEURL" -H "Authorization: $A")" "image/png"
chk ">>> and with the policy that stops an svg from executing anything" \
  "$(curl -s -D - -o /dev/null "$FILEURL" -H "Authorization: $A" | grep -ci "content-security-policy: default-src 'none'; sandbox")" 1
chk "...and with nosniff" \
  "$(curl -s -D - -o /dev/null "$FILEURL" -H "Authorization: $A" | grep -ci "x-content-type-options: nosniff")" 1
chk ">>> the bytes come back identical" \
  "$(curl -s "$FILEURL" -H "Authorization: $A" | cmp -s - "$PNG" && echo si || echo no)" si

# Everything pasted from the clipboard arrives as `image.png`. Overwriting the
# file changed the image in every document that already cited it.
chk ">>> the same bytes with the same name reuse the path, no copy" \
  "$(curl -s -X POST "$API/api/workspaces/$ALPHA/asset" -H "Authorization: $A" \
     -F "file=@$PNG" -F "name=Mi Diagrama.png" | j "['path']")" "assets/mi-diagrama.png"
PNG2=/tmp/bubble-test-2.png
printf '\x89PNG\r\n\x1a\n' > "$PNG2"; head -c 300 /dev/urandom >> "$PNG2"
chk ">>> another image with the same name does NOT overwrite the previous one" \
  "$(curl -s -X POST "$API/api/workspaces/$ALPHA/asset" -H "Authorization: $A" \
     -F "file=@$PNG2" -F "name=Mi Diagrama.png" | j "['path']")" "assets/mi-diagrama-2.png"
chk "...and the first one keeps its bytes" \
  "$(curl -s "$FILEURL" -H "Authorization: $A" | cmp -s - "$PNG" && echo si || echo no)" si

chk ">>> an image is as private as the writing: erin doesn't see it" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$FILEURL" -H "Authorization: $ER")" 404
chk "nor anonymous" "$(curl -s -o /dev/null -w '%{http_code}' "$FILEURL")" 401

chk ">>> a document doesn't go into assets/" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/workspaces/$ALPHA/asset" \
     -H "Authorization: $A" -F "file=@$PNG" -F "name=notas.md")" 400
BIG=/tmp/bubble-big.png; head -c 200000 /dev/urandom > "$BIG"
chk "an image within the limit passes" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/workspaces/$ALPHA/asset" \
     -H "Authorization: $A" -F "file=@$BIG" -F "name=grande.png")" 200

# assets/ holds what is ATTACHED to a piece of work, not only what is seen. The
# list is an allowlist and short on purpose: git keeps every version of every
# byte forever, so what gets in decides how much the repository grows. Markdown
# does NOT get in —it already has a home in docs/ or next to its thread— and
# the assertion above pins that.
PDF=/tmp/bubble-informe.pdf; printf '%%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%%%EOF\n' > "$PDF"
PDFUP=$(curl -s -X POST "$API/api/workspaces/$ALPHA/asset" -H "Authorization: $A" \
  -F "file=@$PDF" -F "name=Informe Q3.pdf")
chk ">>> a PDF does get in, and lands in assets/" "$(echo "$PDFUP" | j "['path']")" "assets/informe-q3.pdf"
chk ">>> ...and the server says it is NOT an image, to link it instead of embedding it" \
  "$(echo "$PDFUP" | j "['image']")" "False"
chk ">>> ...while for an image it says yes" \
  "$(curl -s -X POST "$API/api/workspaces/$ALPHA/asset" -H "Authorization: $A" \
     -F "file=@$PNG" -F "name=mi-diagrama.png" | j "['image']")" "True"
PDFURL="$API/api/workspaces/$ALPHA/file?path=assets/informe-q3.pdf"
chk ">>> it is served with its name, not with file?path=…" \
  "$(curl -s -o /dev/null -D - "$PDFURL" -H "Authorization: $A" \
     | tr -d '\r' | grep -i '^content-disposition:' | tr -d ' ')" \
  'Content-Disposition:inline;filename="informe-q3.pdf"'
chk ">>> the attachment's bytes come back identical" \
  "$(curl -s "$PDFURL" -H "Authorization: $A" | cmp -s - "$PDF" && echo si || echo no)" si
chk ">>> an attachment is as private as the writing: erin doesn't see it" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$PDFURL" -H "Authorization: $ER")" 404
chk ">>> an archive does NOT get in: git would store it whole in every version" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/workspaces/$ALPHA/asset" \
     -H "Authorization: $A" -F "file=@$PDF" -F "name=cosas.zip")" 400
chk ">>> nor an executable" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/api/workspaces/$ALPHA/asset" \
     -H "Authorization: $A" -F "file=@$PDF" -F "name=malo.sh")" 400
rm -f "$PDF"
# The document keeps the SHORT path and the server resolves it when rendering: a
# markdown with `/api/workspaces/<id>/file?path=…` inside is a markdown that
# doesn't survive a move nor reads from a git clone.
IMGDOC="{\"path\":\"docs/con-imagen.md\",\"base\":\"$E0\",\"content\":\"# Con imagen\\n\\n![d](assets/mi-diagrama.png)\\n\"}"
wpatch "$A" "$IMGDOC" >/dev/null
PAGE=$(curl -s "$WSDOC?path=docs/con-imagen.md" -H "Authorization: $A")
chk ">>> the markdown keeps assets/… as is" \
  "$(echo "$PAGE" | python3 -c 'import sys,json;print("si" if "(assets/mi-diagrama.png)" in json.load(sys.stdin)["content"] else "no")')" si
chk ">>> ...and the html comes out pointing at the path that does serve it" \
  "$(echo "$PAGE" | python3 -c 'import sys,json;print("si" if "/api/workspaces/'"$ALPHA"'/file?path=assets/mi-diagrama.png" in json.load(sys.stdin)["html"] else "no")')" si

# `/api/markdown` rewrites ONLY if told which workspace it belongs to. Whoever
# calls it without a workspace —a comment, for example— gets the short path
# untouched, and the browser asks for something that doesn't exist. It is a
# contract, not a detail: it is tested both ways.
MDBODY='{"content":"![d](assets/mi-diagrama.png)","workspace":"'"$ALPHA"'"}'
chk ">>> /api/markdown with a workspace resolves the image" \
  "$(curl -s -X POST "$API/api/markdown" -H "Authorization: $A" -H 'Content-Type: application/json' \
     -d "$MDBODY" | python3 -c 'import sys,json;print("si" if "/api/workspaces/'"$ALPHA"'/file?path=assets/mi-diagrama.png" in json.load(sys.stdin)["html"] else "no")')" si
chk ">>> ...and without a workspace leaves it short, which is why it must be sent" \
  "$(curl -s -X POST "$API/api/markdown" -H "Authorization: $A" -H 'Content-Type: application/json' \
     -d '{"content":"![d](assets/mi-diagrama.png)"}' | python3 -c 'import sys,json;print("si" if "\"assets/mi-diagrama.png\"" in json.load(sys.stdin)["html"] else "no")')" si

chk ">>> the tree lists the image" \
  "$(curl -s "$API/api/workspaces/$ALPHA/tree" -H "Authorization: $A" | python3 -c 'import sys,json
e=json.load(sys.stdin)["entries"]
print(next((x["area"] for x in e if x["path"]=="assets/mi-diagrama.png"), "falta"))')" asset
chk "and it was committed like everything else" \
  "$(cd "$R/alpha" && git log --oneline -- assets/mi-diagrama.png | wc -l | tr -d ' ')" 1
rm -f "$PNG" "$BIG"

# ------------------------------------------------- attachments for the agent ----
echo
# A real (decodable) image and a text.
APNG=/tmp/bubble-attach-$$.png
python3 -c 'import zlib,struct,sys
def ch(t,d): return struct.pack(">I",len(d))+t+d+struct.pack(">I",zlib.crc32(t+d)&0xffffffff)
raw=b"".join(b"\x00"+b"\xff\x00\x00"*4 for _ in range(4))
sys.stdout.buffer.write(b"\x89PNG\r\n\x1a\n"+ch(b"IHDR",struct.pack(">IIBBBBB",4,4,8,2,0,0,0))+ch(b"IDAT",zlib.compress(raw))+ch(b"IEND",b""))' > "$APNG"
ATXT=/tmp/bubble-attach-$$.csv; printf 'a,b\n1,2\n' > "$ATXT"
akey(){ python3 -c 'import sys,re;m=re.search(r"/api/attachments/([A-Za-z0-9]+)",sys.stdin.read());print(m.group(1) if m else "")'; }
ctype(){ python3 -c 'import sys,json;d=json.load(sys.stdin);r=d.get("result",{});print(",".join(c["type"] for c in r.get("content",[]))+("!" if r.get("isError") else ""))'; }
ARG='{"project":"beta","name":"captura.png"}'
UPKEY=$(mcptext "$B" attachment_upload "$ARG" | akey)
chk ">>> the agent asks where to upload, and is given a link" "$([ -n "$UPKEY" ] && echo si || echo no)" si
UPOUT=$(curl -s -F "file=@$APNG" "$API/api/attachments/$UPKEY")
chk "...uploads with curl and lands in assets/" "$(echo "$UPOUT" | j "['path']")" "assets/captura.png"
chk "...with the markdown to cite it" "$(echo "$UPOUT" | j "['markdown']")" "![captura.png](assets/captura.png)"
chk "...and the link doesn't work twice" "$(code -F "file=@$APNG" "$API/api/attachments/$UPKEY")" 404
ARG='{"project":"beta","path":"assets/captura.png"}'
chk ">>> the agent SEES the image: text with the download, and the image" "$(mcptool "$B" attachment_read "$ARG" | ctype)" "text,image"
DLKEY=$(mcptext "$B" attachment_read "$ARG" | akey)
curl -s -o "$APNG.dl" "$API/api/attachments/$DLKEY"
chk "...the download brings the same bytes" "$(cmp -s "$APNG" "$APNG.dl" && echo si || echo no)" si
chk "...only once" "$(code "$API/api/attachments/$DLKEY")" 404
chk ">>> whoever can't see the project can't see its attachment" "$(mcptool "$A" attachment_read "$ARG" | ctype)" "text!"
ARG='{"project":"beta"}'
TXKEY=$(mcptext "$B" attachment_upload "$ARG" | akey)
curl -s -F "file=@$ATXT;filename=datos.csv" "$API/api/attachments/$TXKEY" >/dev/null
ARG='{"project":"beta","path":"assets/datos.csv"}'
chk ">>> a csv arrives as text" "$(mcptext "$B" attachment_read "$ARG" | grep -c '^1,2$')" 1
ARG='{"where":"project","id":"beta"}'
chk "...and the project's list has both" "$(mcptext "$B" attachment_list "$ARG" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)))')" 2
ARG="{\"idea\":\"$IDEAID\"}"
IKEY=$(mcptext "$B" attachment_upload "$ARG" | akey)
IFILE=$(curl -s -F "file=@$APNG" "$API/api/attachments/$IKEY" | j "['file']")
chk ">>> an image is uploaded to an inbox idea" "$([ -n "$IFILE" ] && echo si || echo no)" si
ARG="{\"idea\":\"$IDEAID\",\"file\":\"$IFILE\"}"
chk "...and the agent sees it" "$(mcptool "$B" attachment_read "$ARG" | ctype)" "text,image"
ARG='{"space":true}'
SKEY=$(mcptext "$A" attachment_upload "$ARG" | akey)
SPID=$(curl -s -F "file=@$APNG;filename=boceto.png" "$API/api/attachments/$SKEY" | j "['space']")
ARG="{\"space\":\"$SPID\"}"
chk ">>> My space: its owner uploads and sees her file" "$(mcptool "$A" attachment_read "$ARG" | ctype)" "text,image"
chk "...and nobody else, not even the global lead" "$(mcptool "$C" attachment_read "$ARG" | ctype)" "text!"
ARG='{"where":"inventory"}'
chk ">>> the inventory: alice, who is assigned to it, lists it" \
  "$(mcptool "$A" attachment_list "$ARG" | python3 -c 'import sys,json;print("no" if json.load(sys.stdin)["result"].get("isError") else "si")')" si
chk "...and bob, who isn't, doesn't" \
  "$(mcptool "$B" attachment_list "$ARG" | python3 -c 'import sys,json;print("si" if json.load(sys.stdin)["result"].get("isError") else "no")')" si
rm -f "$APNG" "$APNG.dl" "$ATXT"

# ------------------------------------------------- agent tokens ----
echo
tpost(){ curl -s -X POST "$API/api/tokens$2" -H "Authorization: $1" -H "$JS" -d "$3"; }
tcode(){ code -X POST "$API/api/tokens$2" -H "Authorization: $1" -H "$JS" -d "$3"; }
NEWTOK=$(tpost "$A" "" '{"name":"agente de alice","days":0,"profile":"lean"}')
TOK=$(echo "$NEWTOK" | j "['token']")
TOKID=$(echo "$NEWTOK" | j "['id']")
chk ">>> alice generates an agent token, and it is shown to her once" "${TOK:0:3}" "bw_"
chk "...with no expiry if asked that way" "$(echo "$NEWTOK" | j "['expires_at']")" ""
chk ">>> with it, an agent enters the MCP as alice" \
  "$(mcptext "Bearer $TOK" project_list '{}' | grep -c '"alpha"')" 1
chk "...and the token keeps the requested lean profile" "$(echo "$NEWTOK" | j "['profile']")" lean
chk "...so it lists only the lean tools" \
  "$(curl -s -X POST "$API/mcp" -H "Authorization: Bearer $TOK" -H "$JS" -H 'Accept: application/json, text/event-stream' \
     -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | sed -nE 's/^data: (.*)$/\1/p' | tail -1 \
     | python3 -c 'import sys,json;print(",".join(sorted(t["name"] for t in json.load(sys.stdin)["result"]["tools"])))')" \
  "agents_md,checkout_get,checkout_set,cycle_cut,cycle_summary,document_read,document_search,dump_capture,for_you,project_board,project_list,sequence_next,team_list,thread_get,todo_list"

# Releases: what each agent has (this token is lean: it reads the short
# guide, whose release is `operators_lean`). `initialize` brings `instructions` with the
# current release; the server records its client, which prompt version it was
# installed with and which agents_md release it was handed.
tokrec(){ curl -s "$API/api/collections/agent_tokens/records/$TOKID" -H "Authorization: $A" | j "['$1']"; }
INIT=$(curl -s -X POST "$API/mcp" -H "Authorization: Bearer $TOK" -H "X-Bubble-Connect: $CONNV" -H "$JS" \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"claude-code","version":"2.1.2"}}}' \
  | sed -nE 's/^data: (.*)$/\1/p' | tail -1)
INS=$(echo "$INIT" | python3 -c 'import sys,json;print(json.load(sys.stdin)["result"].get("instructions",""))')
REL=$(echo "$INS" | head -1 | sed -nE 's/.*release ([0-9a-f]{16}).*/\1/p')
chk ">>> initialize brings instructions with the current release" "${#REL}" 16
chk "...which fit in what Claude Code delivers" \
  "$(echo "$INIT" | python3 -c 'import sys,json;s=json.load(sys.stdin)["result"]["instructions"];print(len(s.encode("utf-16-le"))//2<=2048)')" True
chk "...and point to agents_md and identify the setup version" \
  "$(echo "$INS" | grep -c -e '`agents_md`' -e "sección de conexión $CONNV")" 2
chk "...the same release /api/agents/release reports" \
  "$(curl -s "$API/api/agents/release" -H "Authorization: $A" | j "['operators_lean']")" "$REL"
chk ">>> the server records the agent's client" "$(tokrec client)" "claude-code 2.1.2"
chk "...and which prompt version it was installed with" "$(tokrec connect_version)" "$CONNV"
chk "...and it hasn't read agents_md yet" "$(tokrec release_read)" ""
chk ">>> agents_md states the same release in its header" \
  "$(mcptext "Bearer $TOK" agents_md '{}' | head -1 | grep -c "release $REL")" 1
chk "...and it is recorded that it was handed over" "$(tokrec release_read)/$(tokrec release_role)" "$REL/operators"
chk "...with its time" "$([ -n "$(tokrec release_read_at)" ] && echo si || echo no)" si
chk ">>> a garbage version header is ignored" \
  "$(curl -s -o /dev/null -X POST "$API/mcp" -H "Authorization: Bearer $TOK" -H 'X-Bubble-Connect: <b>x</b>' -H "$JS" \
     -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'; tokrec connect_version)" "$CONNV"
chk ">>> the browser session records nothing on any token" \
  "$(mcptext "$A" agents_md '{}' >/dev/null; tokrec release_read)" "$REL"
# The lead publishes another way of working: the release changes, and the agent
# that read the previous one stays behind until its next read.
post agents_md "$C" "{\"role\":\"operators\",\"content\":\"# WoW v3\",\"author\":\"$CID\"}" >/dev/null
REL2=$(curl -s "$API/api/agents/release" -H "Authorization: $A" | j "['operators_lean']")
chk ">>> publishing the AGENTS.md changes the release" "$([ "$REL2" != "$REL" ] && [ ${#REL2} = 16 ] && echo si || echo no)" si
chk "...and the agent stays on the previous one" "$(tokrec release_read)" "$REL"
chk "...until it reads again" \
  "$(mcptext "Bearer $TOK" agents_md '{}' >/dev/null; tokrec release_read)" "$REL2"
chk ">>> the release is the content's: reading it again doesn't change it" \
  "$(curl -s "$API/api/agents/release" -H "Authorization: $A" | j "['operators_lean']")" "$REL2"
chk ">>> releases are for whoever has a session" "$(code "$API/api/agents/release")" 401
chk ">>> the hash never leaves through the API" \
  "$(list agent_tokens "$A" | python3 -c 'import sys,json;d=json.load(sys.stdin);print("si" if d["totalItems"]==1 and "hash" not in d["items"][0] else "no")')" si
chk ">>> bob doesn't see alice's token" "$(list agent_tokens "$B" | j "['totalItems']")" 0
chk "...the global lead does, so they can revoke it" "$(list agent_tokens "$C" | j "['totalItems']")" 1
chk ">>> the token opens the MCP and nothing else: the REST API doesn't accept it" \
  "$(code "$API/api/limits" -H "Authorization: Bearer $TOK")" 401
ARG="{\"owner\":\"$AID\",\"name\":\"x\",\"hash\":\"abc\"}"
chk ">>> nobody creates a token through the records API: the server computes the hash" \
  "$(pcode agent_tokens "$A" "$ARG")" 403
chk ">>> a negative expiry is rejected" "$(tcode "$A" "" '{"name":"x","days":-1}')" 400
chk ">>> bob doesn't extend alice's token" "$(tcode "$B" "/$TOKID/extend" '{"days":30}')" 404
chk ">>> alice extends it 30 days" \
  "$(tpost "$A" "/$TOKID/extend" '{"days":30}' | python3 -c 'import sys,json;print("si" if json.load(sys.stdin)["expires_at"] else "no")')" si
chk "...and removes the expiry with 0" "$(tpost "$A" "/$TOKID/extend" '{"days":0}' | j "['expires_at']")" ""
chk ">>> and renames it" "$(tpost "$A" "/$TOKID/rename" '{"name":"claude de alice"}' | j "['name']")" "claude de alice"
chk ">>> bob doesn't revoke it" "$(tcode "$B" "/$TOKID/revoke" '{}')" 404
chk ">>> the global lead does" \
  "$(tpost "$C" "/$TOKID/revoke" '{}' | python3 -c 'import sys,json;print("si" if json.load(sys.stdin)["revoked_at"] else "no")')" si
chk "...and once revoked it no longer enters the MCP" "$(code -X POST "$API/mcp" -H "Authorization: Bearer $TOK" -H "$JS" \
  -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}')" 401
chk "...nor is extended: generate another one" "$(tcode "$A" "/$TOKID/extend" '{"days":30}')" 400
chk ">>> a made-up token doesn't get in either" "$(code -X POST "$API/mcp" -H "Authorization: Bearer bw_inventado" -H "$JS" \
  -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}')" 401
# Cleanup: a revoked token stays visible for a week and is then deleted. The
# job is run by hand (superuser); `revoked_at` is moved back so we don't wait.
runjob(){ code -X POST "$API/api/crons/$1" -H "Authorization: $SU"; }
chk ">>> cleaning up revoked tokens is a job" "$(runjob bubbleTokensPurge)" 204
sleep 1
chk "...and it keeps a just-revoked token" "$(code "$API/api/collections/agent_tokens/records/$TOKID" -H "Authorization: $C")" 200
ARG='{"revoked_at":"2020-01-01 00:00:00.000Z"}'
code -X PATCH "$API/api/collections/agent_tokens/records/$TOKID" -H "Authorization: $SU" -H "$JS" -d "$ARG" >/dev/null
LIVETOK=$(tpost "$A" "" '{"name":"sigue vivo","days":0}' | j "['id']")
runjob bubbleTokensPurge >/dev/null; sleep 1
chk ">>> one revoked more than a week ago is deleted" "$(code "$API/api/collections/agent_tokens/records/$TOKID" -H "Authorization: $C")" 404
chk "...and a current one isn't touched" "$(code "$API/api/collections/agent_tokens/records/$LIVETOK" -H "Authorization: $A")" 200

# ------------------------------------------ people: sign-up and soft delete ----
echo
ppost(){ curl -s -X POST "$API/api/people$2" -H "Authorization: $1" -H "$JS" -d "$3"; }
pplcode(){ code -X POST "$API/api/people$2" -H "Authorization: $1" -H "$JS" -d "$3"; }
chk ">>> a member signs nobody up" \
  "$(pplcode "$A" "" '{"email":"frank@bubble.test","password":"passwordpass"}')" 403
FRANK=$(ppost "$C" "" '{"email":"frank@bubble.test","name":"Frank","password":"passwordpass","role":"member"}' | j "['id']")
chk ">>> the global lead signs frank up" "$([ -n "$FRANK" ] && echo si || echo no)" si
FR=$(login frank@bubble.test)
chk "...and frank logs in" "$([ -n "$FR" ] && echo si || echo no)" si
chk "...the same email twice, no" \
  "$(pplcode "$C" "" '{"email":"frank@bubble.test","password":"passwordpass"}')" 400
FTOK=$(tpost "$FR" "" '{"name":"agente de frank","days":90}' | j "['token']")
chk "frank has an agent" "$(mcp "Bearer $FTOK" tools/list '{}' | grep -q '"project_list"' && echo si || echo no)" si
chk ">>> nobody gets marked deleted by editing a user" \
  "$(code -X PATCH "$API/api/collections/users/records/$FRANK" -H "Authorization: $C" -H "$JS" -d '{"deleted_at":"2026-01-01 00:00:00.000Z"}')" 404
chk ">>> nor really deleted through the API" \
  "$(code -X DELETE "$API/api/collections/users/records/$AID" -H "Authorization: $A")" 403
chk ">>> a member deletes nobody" "$(pplcode "$A" "/$FRANK/delete" '{}')" 403
chk ">>> the global lead does not delete themselves" "$(pplcode "$C" "/$CID/delete" '{}')" 400
chk ">>> the global lead deletes frank" \
  "$(ppost "$C" "/$FRANK/delete" '{}' | python3 -c 'import sys,json;print("si" if json.load(sys.stdin)["deleted_at"] else "no")')" si
chk "...frank can no longer log in" "$(code -X POST "$API/api/collections/users/auth-with-password" -H "$JS" \
  -d '{"identity":"frank@bubble.test","password":"passwordpass"}')" 403
chk "...his open session died" "$(code "$API/api/limits" -H "Authorization: $FR")" 401
chk "...and his agent can't get in either" "$(code -X POST "$API/mcp" -H "Authorization: Bearer $FTOK" -H "$JS" \
  -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}')" 401
chk ">>> restoring him brings him back" "$(ppost "$C" "/$FRANK/restore" '{}' | j "['deleted_at']")" ""
chk "...frank logs in again" "$([ -n "$(login frank@bubble.test)" ] && echo si || echo no)" si
chk "...and so does his agent" "$(mcp "Bearer $FTOK" tools/list '{}' | grep -q '"project_list"' && echo si || echo no)" si
chk ">>> the global lead does not remove their own role" \
  "$(code -X PATCH "$API/api/collections/users/records/$CID" -H "Authorization: $C" -H "$JS" -d '{"role":"member"}')" 400
chk ">>> with two leads, one removes the other's role" \
  "$(code -X PATCH "$API/api/collections/users/records/$DAVE" -H "Authorization: $C" -H "$JS" -d '{"role":"member"}')" 200
chk ">>> and nobody removes it from the last one, not even a superuser" \
  "$(code -X PATCH "$API/api/collections/users/records/$CID" -H "Authorization: $SU" -H "$JS" -d '{"role":"member"}')" 400
chk ">>> a person sets their avatar" \
  "$(printf '\x89PNG\r\n\x1a\n' > /tmp/bubble-avatar.png; head -c 200 /dev/urandom >> /tmp/bubble-avatar.png
     code -X PATCH "$API/api/collections/users/records/$AID" -H "Authorization: $A" -F "avatar=@/tmp/bubble-avatar.png;type=image/png")" 200
chk "...but not someone else's" \
  "$(code -X PATCH "$API/api/collections/users/records/$BID" -H "Authorization: $A" -F "avatar=@/tmp/bubble-avatar.png;type=image/png")" 404
rm -f /tmp/bubble-avatar.png

# The purge: 30 days after being deleted, a person loses their personal data and
# their account stays, as a signature. The job is run by hand; `deleted_at` is
# moved back (superuser) so we don't have to wait.
PGID=$(ppost "$C" "" '{"email":"purga@bubble.test","name":"Purga","password":"passwordpass","role":"member"}' | j "['id']")
PG=$(login purga@bubble.test)
tpost "$PG" "" '{"name":"agente de purga","days":0}' >/dev/null
ARG="{\"user\":\"$PGID\",\"value\":{\"week_start\":0}}"
post prefs "$PG" "$ARG" >/dev/null
sucount(){ curl -s "$API/api/collections/$1/records?filter=$(python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1]))' "$2")" -H "Authorization: $SU" | j "['totalItems']"; }
chk "purga has a token, preferences and a team" \
  "$(sucount agent_tokens "owner='$PGID'")$(sucount prefs "user='$PGID'")$(sucount team_members "user='$PGID'")" 111
ppost "$C" "/$PGID/delete" '{}' >/dev/null
chk ">>> purging deleted people is a job" "$(code -X POST "$API/api/crons/bubblePeoplePurge" -H "Authorization: $SU")" 204
sleep 1
chk "...and it leaves alone whoever was deleted recently" "$(sucount agent_tokens "owner='$PGID'")" 1
ARG='{"deleted_at":"2020-01-01 00:00:00.000Z"}'
code -X PATCH "$API/api/collections/users/records/$PGID" -H "Authorization: $SU" -H "$JS" -d "$ARG" >/dev/null
code -X POST "$API/api/crons/bubblePeoplePurge" -H "Authorization: $SU" >/dev/null; sleep 1
chk ">>> after 30 days their personal data is gone" \
  "$(sucount agent_tokens "owner='$PGID'")$(sucount prefs "user='$PGID'")$(sucount team_members "user='$PGID'")" 000
chk "...and their account stays, with their name, as a signature" \
  "$(curl -s "$API/api/collections/users/records/$PGID" -H "Authorization: $SU" | j "['display_name']")" Purga
chk "...marked as purged" \
  "$(curl -s "$API/api/collections/users/records/$PGID" -H "Authorization: $SU" | python3 -c 'import sys,json;print("si" if json.load(sys.stdin)["purged_at"] else "no")')" si
chk ">>> it leaves alone whoever is still active" "$(sucount agent_tokens "owner='$AID' && revoked_at=''")" 1

# ------------------------------- thread priority and execution sequence ----
echo
# No bubble: alpha's was deleted further up, and what is tested here is the thread.
SQ1=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Paso uno\"}" | j "['id']")
SQ2=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Paso uno bis\"}" | j "['id']")
SQ3=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Paso dos\",\"assignees\":[\"$AID\"]}" | j "['id']")
tpatch(){ code -X PATCH "$API/api/collections/threads/records/$2" -H "Authorization: $1" -H "$JS" -d "$3"; }
# A new thread is its creator's: steps one and one-bis are left unassigned on purpose.
tpatch "$A" "$SQ1" '{"assignees":[]}' >/dev/null; tpatch "$A" "$SQ2" '{"assignees":[]}' >/dev/null
FEAT=$(list features "$A" | j "['items'][0]['id']")
chk ">>> a member does not switch a department feature" \
  "$(code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $A" -H "$JS" -d '{"grillme":true}')" 404
chk ">>> the global lead does, and back" \
  "$(code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $C" -H "$JS" -d '{"grillme":true}')$(code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $C" -H "$JS" -d '{"grillme":false}')" 200200
chk ">>> a member does not set a thread's priority" "$(tpatch "$A" "$SQ1" '{"priority":"P1"}')" 404
chk ">>> nor puts it in the sequence" "$(tpatch "$A" "$SQ1" '{"sequence":10}')" 404
chk "...but can still rename it" "$(tpatch "$A" "$SQ1" '{"name":"Paso uno"}')" 200
ARG="{\"workspace\":\"$ALPHA\",\"name\":\"colado\",\"priority\":\"P1\"}"
chk ">>> a member can't create an already-prioritized thread either" \
  "$(pcode threads "$A" "$ARG")" 400
chk ">>> the global lead sets the thread's priority" "$(tpatch "$C" "$SQ1" '{"priority":"P1"}')" 200
chk "...which lives apart from its bubble's" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c "import sys,json;d=json.load(sys.stdin);print(next(t['priority'] for t in d['threads'] if t['id']=='$SQ1'))")" P1
ARG="{\"thread\":\"$SQ2\",\"priority\":\"P2\"}"
chk ">>> over MCP, a member does not set it" \
  "$(mcptext "$A" thread_update "$ARG" | grep -c "only a lead of the project's team")" 1
ARG="{\"thread\":\"$SQ2\",\"priority\":\"P2\"}"
chk "...the global lead does" "$(mcptext "$C" thread_update "$ARG" | j "['priority']")" P2
ARG="{\"thread\":\"$SQ2\",\"priority\":\"P9\"}"
chk ">>> a priority that does not exist is rejected" \
  "$(mcptext "$C" thread_update "$ARG" | grep -c 'P1, P2, P3 or P4')" 1
tpatch "$C" "$SQ1" '{"sequence":10}' >/dev/null
tpatch "$C" "$SQ2" '{"sequence":10}' >/dev/null
tpatch "$C" "$SQ3" '{"sequence":20}' >/dev/null
chk ">>> the lead builds the sequence, and the board returns it" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c "import sys,json;d=json.load(sys.stdin);print(next(t['sequence'] for t in d['threads'] if t['id']=='$SQ3'))")" 20
NEXT=$(mcptext "$A" sequence_next '{}')
chk ">>> next: now two threads run in parallel" "$(echo "$NEXT" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)["now"]["threads"]))')" 2
chk "...then step two" "$(echo "$NEXT" | python3 -c 'import sys,json;print(json.load(sys.stdin)["then"]["threads"][0]["name"])')" "Paso dos"
chk "...and mine is step two" "$(echo "$NEXT" | python3 -c 'import sys,json;print(json.load(sys.stdin)["mine"]["name"])')" "Paso dos"
chk ">>> erin does not see the sequence of a project she can't reach" \
  "$(mcptext "$ER" sequence_next '{}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["now"])')" None
OWNB=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"De bob\",\"owners\":[\"$BID\"]}" | j "['id']")
SQ4=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"bubble\":\"$OWNB\",\"name\":\"Sin asignar de bob\"}" | j "['id']")
tpatch "$A" "$SQ4" '{"assignees":[]}' >/dev/null
tpatch "$C" "$SQ4" '{"sequence":30}' >/dev/null
chk ">>> mine includes the unassigned work of a bubble I'm in charge of" \
  "$(mcptext "$B" sequence_next '{}' | python3 -c 'import sys,json;print((json.load(sys.stdin)["mine"] or {}).get("name"))')" "Sin asignar de bob"
chk "...but not for someone who isn't accountable for it" \
  "$(mcptext "$A" sequence_next '{}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["mine"]["name"])')" "Paso dos"
chk ">>> completing a thread over REST" "$(code -X POST "$API/api/threads/$SQ1/complete" -H "Authorization: $A")" 200
chk "...with one of the two still open, the step is still now" \
  "$(mcptext "$A" sequence_next '{}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["now"]["sequence"])')" 10
code -X POST "$API/api/threads/$SQ2/complete" -H "Authorization: $A" >/dev/null
chk ">>> once the step is done, the sequence moves along on its own" \
  "$(mcptext "$A" sequence_next '{}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["now"]["threads"][0]["name"])')" "Paso dos"
chk ">>> the board says which live step each thread is on: the one left is now 1" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c "import sys,json;d=json.load(sys.stdin);print(next(t.get('step',0) for t in d['threads'] if t['id']=='$SQ3'))")" 1
chk "...and a completed one no longer has a step" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c "import sys,json;d=json.load(sys.stdin);print(next(t.get('step',0) for t in d['threads'] if t['id']=='$SQ1'))")" 0

# ------------------------------------------------------- AI fury ----
# Derived (internal/fury): never stored, fixing the cause turns it off. The
# rules belong to the global lead; the feature starts off.
echo
FT=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Pago urgente\"}" | j "['id']")
code -X PATCH "$API/api/collections/threads/records/$FT" -H "Authorization: $A" -H "$JS" -d '{"assignees":[]}' >/dev/null
tpatch "$C" "$FT" '{"priority":"P1","due_date":"2020-01-01 00:00:00.000Z"}' >/dev/null
ftget(){ mcptext "${2:-$A}" thread_get "{\"thread\":\"$FT\"}" | python3 -c 'import sys,json;f=json.load(sys.stdin).get("fury");print("none" if not f else str(f["level"])+" "+",".join(r["rule"] for r in f["reasons"]))'; }
frules(){ curl -s -X POST "$API/api/fury/rules" -H "Authorization: $1" -H "$JS" -d "$2"; }
frulesc(){ code -X POST "$API/api/fury/rules" -H "Authorization: $1" -H "$JS" -d "$2"; }
chk ">>> fury starts off" "$(list features "$A" | j "['items'][0]['fury']")" False
chk "...and while off, an overdue P1 thread carries no fury" "$(ftget)" none
chk "...nor on the board" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(any("fury" in x for x in d["threads"]+d["bubbles"]))')" False
chk ">>> anyone reads the rules" "$(curl -s "$API/api/fury/rules" -H "Authorization: $A" | j "['rules']['overdue']['level']")" 2
chk ">>> a member does not write them" "$(frulesc "$A" '{"reset":true}')" 403
chk "...nor does anyone through the records API" "$(pcode fury_rules "$C" '{"rules":{}}')" 403
RULES=$(curl -s "$API/api/fury/rules" -H "Authorization: $C" | python3 -c 'import sys,json;r=json.load(sys.stdin)["rules"];r["overdue"]["late_level"]=5;print(json.dumps({"rules":r}))')
chk ">>> a level outside 0–3 is rejected" "$(frulesc "$C" "$RULES")" 400
chk ">>> the preview belongs to the global lead" "$(code -X POST "$API/api/fury/preview" -H "Authorization: $A" -H "$JS" -d '{}')" 403
chk "...and it computes with the feature off, for calibrating" \
  "$(curl -s -X POST "$API/api/fury/preview" -H "Authorization: $C" -H "$JS" -d '{}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(next(i["fury"]["level"] for i in d["items"] if i["id"]=="'"$FT"'"))')" 3
code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $C" -H "$JS" -d '{"fury":true}' >/dev/null
chk ">>> on: P1 overdue for years and with no assignees is 🔥 3" "$(ftget)" "3 overdue,ownerless"
mefury(){ curl -s "$API/api/fury/me" -H "Authorization: $1" | python3 -c 'import sys,json;d=json.load(sys.stdin);its=[i["id"] for i in d["items"]];print(d["on"],d["level"]["level"],"'"$FT"'" in its, (its or [""])[0]=="'"$FT"'")'; }
chk ">>> unassigned, it is not alice's: it is not in hers" "$(mefury "$A" | cut -d" " -f1,3)" "True False"
chk "...with its name, its color and that it blinks" \
  "$(mcptext "$A" thread_get "{\"thread\":\"$FT\"}" | python3 -c 'import sys,json;f=json.load(sys.stdin)["fury"];print(f["name"],f["color"],f["blink"])')" "Desatada red True"
FB=$(post bubbles "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Cobros\"}" | j "['id']")
code -X PATCH "$API/api/collections/bubbles/records/$FB" -H "Authorization: $A" -H "$JS" -d '{"owners":[]}' >/dev/null
tpatch "$A" "$FT" "{\"bubble\":\"$FB\"}" >/dev/null
chk ">>> the bubble takes the fury of its open thread, and says which one it comes from" \
  "$(mcptext "$A" project_board '{"project":"alpha"}' | python3 -c 'import sys,json;b=[x for x in json.load(sys.stdin)["bubbles"] if x["id"]=="'"$FB"'"][0]["fury"];print(b["level"],b["reasons"][0]["thread_name"])')" "3 Pago urgente"
tpatch "$C" "$FT" '{"sequence":1}' >/dev/null
chk ">>> sequence_next carries the thread's fury" \
  "$(mcptext "$A" sequence_next '{}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(next(t["fury"]["level"] for t in d["now"]["threads"] if t["id"]=="'"$FT"'"))')" 3
tpatch "$A" "$FT" "{\"assignees\":[\"$AID\"]}" >/dev/null
chk ">>> assigning it turns off «ownerless», and overdue remains" "$(ftget)" "3 overdue"
chk ">>> and now it is alice's: her head is unleashed, by that thread first" "$(mefury "$A")" "True 3 True True"
chk "...and it is not in bob's" "$(mefury "$B" | cut -d" " -f3)" "False"

# The traffic-light webhook: it notifies a real receiver, signed.
HOOKPORT=$((PORT + 7)); HOOKLOG=$(mktemp)
hookc(){ code -X POST "$API/api/fury/hook$2" -H "Authorization: $1" -H "$JS" -d "$3"; }
chk ">>> the webhook belongs to the global lead" "$(code "$API/api/fury/hook" -H "Authorization: $A")" 403
chk "...nor does a member configure it" "$(hookc "$A" "" '{"url":"http://127.0.0.1:1/x"}')" 403
HOOK=$(curl -s -X POST "$API/api/fury/hook" -H "Authorization: $C" -H "$JS" -d "{\"url\":\"http://127.0.0.1:$HOOKPORT/fury\"}")
SECRET=$(echo "$HOOK" | j "['secret']")
chk ">>> when it is configured, the secret is shown once" "${SECRET:0:4}" "bfs_"
chk "...and never shown again" "$(curl -s "$API/api/fury/hook" -H "Authorization: $C" | python3 -c 'import sys,json;d=json.load(sys.stdin);print("secret" in d, d["has_secret"])')" "False True"
BUBBLE_FURY_SECRET="$SECRET" python3 scripts/lab/fury_receiver.py "$HOOKPORT" --log "$HOOKLOG" >/dev/null 2>&1 &
HOOKPID=$!; sleep 0.6
hooklast(){ python3 -c 'import sys,json
rows=[json.loads(l) for l in open(sys.argv[1]) if l.strip()]
m=[r for r in rows if r["body"].get("email")==sys.argv[2]]
r=m[-1] if m else {}
print(r.get("valid"), r.get("event"), r.get("body",{}).get("level"), r.get("body",{}).get("color"), r.get("body",{}).get("blink"))' "$HOOKLOG" "$1"; }
chk ">>> a heartbeat notifies everyone, signed" \
  "$(curl -s -X POST "$API/api/fury/hook/test" -H "Authorization: $C" -H "$JS" -d '{}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["sent"]>=3, d["failed"])')" "True 0"
chk "...and alice's light is red and blinks (her thread is unleashed)" "$(hooklast alice@bubble.test)" "True fury.changed 3 red True"
chk "...and bob's, green" "$(hooklast bob@bubble.test)" "True fury.changed 0 green False"
chk ">>> the second heartbeat with no changes is a heartbeat" \
  "$(curl -s -X POST "$API/api/fury/hook/test" -H "Authorization: $C" -H "$JS" -d '{}' >/dev/null; hooklast alice@bubble.test)" "True fury.heartbeat 3 red True"
RULES=$(curl -s "$API/api/fury/rules" -H "Authorization: $C" | python3 -c 'import sys,json;r=json.load(sys.stdin)["rules"];r["overdue"]["on"]=False;print(json.dumps({"rules":r}))')
chk ">>> the global lead turns a rule off" "$(frules "$C" "$RULES" | j "['rules']['overdue']['on']")" False
chk "...and it stops firing" "$(ftget)" none
chk ">>> back to the defaults" "$(frules "$C" '{"reset":true}' | j "['rules']['overdue']['on']")" True
code -X POST "$API/api/threads/$FT/complete" -H "Authorization: $A" >/dev/null
chk ">>> completed, there is no fury" "$(ftget)" none
sleep 3
# She still has «Portal», a dormant P2 bubble she is accountable for: from red and
# blinking to yellow, without waiting for the heartbeat.
chk ">>> completing the thread lowers alice's light right away" "$(hooklast alice@bubble.test)" "True fury.changed 1 yellow False"
OLD=$(wc -l < "$HOOKLOG")
curl -s -X POST "$API/api/fury/hook" -H "Authorization: $C" -H "$JS" -d '{"rotate":true}' >/dev/null
curl -s -X POST "$API/api/fury/hook/test" -H "Authorization: $C" -H "$JS" -d '{}' >/dev/null
chk ">>> with the secret rotated, the old receiver rejects the signature" "$(hooklast alice@bubble.test | cut -d" " -f1)" False
chk "...and Bubble counts it as a failure" "$(curl -s "$API/api/fury/hook" -H "Authorization: $C" | j "['last_status']" | grep -c 'fallaron')" 1
kill "$HOOKPID" 2>/dev/null; rm -f "$HOOKLOG"
curl -s -X POST "$API/api/fury/hook" -H "Authorization: $C" -H "$JS" -d '{"url":""}' >/dev/null
chk "...and the bubble calms down" \
  "$(mcptext "$A" project_board '{"project":"alpha"}' | python3 -c 'import sys,json;print("fury" in [x for x in json.load(sys.stdin)["bubbles"] if x["id"]=="'"$FB"'"][0])')" False
code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $C" -H "$JS" -d '{"fury":false}' >/dev/null
chk ">>> turned off, the head is not drawn" "$(mefury "$A")" "False 0 False False"
tpatch "$C" "$FT" '{"sequence":0}' >/dev/null

# ------------------- the sequence's two side columns, paginated ----
#
# What is off the line and what is already done grow without a ceiling, so
# they are requested by pages. Done work is asked by STATE and not by
# `completed_at`: that column exists in the schema and nobody writes it.
Q="$API/api/queue"
echo
chk ">>> the queue requires a valid kind" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$Q?kind=cosas&state=open" -H "Authorization: $A")" 400
chk ">>> ...and a valid state" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$Q?kind=threads&state=quizá" -H "Authorization: $A")" 400
chk ">>> anonymous can't read it" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$Q?kind=threads&state=open")" 401
chk ">>> erin, who is in no project, gets an empty page and not an error" \
  "$(curl -s "$Q?kind=threads&state=open" -H "Authorization: $ER" | j "['items']")" "[]"
chk ">>> the open queue carries threads off the line" \
  "$(curl -s "$Q?kind=threads&state=open" -H "Authorization: $C" | python3 -c 'import sys,json
d=json.load(sys.stdin)
print("si" if d["items"] and all(not i.get("sequence") for i in d["items"]) else "no")')" si
chk ">>> ...most recent first" \
  "$(curl -s "$Q?kind=threads&state=open" -H "Authorization: $C" | python3 -c 'import sys,json
c=[i["created"] for i in json.load(sys.stdin)["items"]]
print("si" if c == sorted(c, reverse=True) else "no")')" si
chk ">>> ...and with just enough to draw the card" \
  "$(curl -s "$Q?kind=threads&state=open" -H "Authorization: $C" | python3 -c 'import sys,json
i=json.load(sys.stdin)["items"][0]
print("si" if {"id","name","workspace","created"} <= set(i) else "no")')" si
chk ">>> a page of one says there is more" \
  "$(curl -s "$Q?kind=threads&state=open&perPage=1" -H "Authorization: $C" | j "['more']")" True
P1=$(curl -s "$Q?kind=threads&state=open&perPage=1" -H "Authorization: $C" | j "['items'][0]['id']")
P2=$(curl -s "$Q?kind=threads&state=open&perPage=1&page=2" -H "Authorization: $C" | j "['items'][0]['id']")
chk ">>> ...and the second page does not repeat the first" \
  "$([ -n "$P1" ] && [ -n "$P2" ] && [ "$P1" != "$P2" ] && echo si || echo no)" si
QDONE=$(post threads "$C" "{\"workspace\":\"$ALPHA\",\"name\":\"Terminado sin paso\"}" | j "['id']")
tpatch "$C" "$QDONE" "{\"state\":\"$ST_DONE\"}" >/dev/null
chk ">>> done work does not show in the open queue, even without a step" \
  "$(curl -s "$Q?kind=threads&state=open" -H "Authorization: $C" | python3 -c 'import sys,json
print("si" if any(i["id"]=="'"$QDONE"'" for i in json.load(sys.stdin)["items"]) else "no")')" no
chk "...but it does in the done one" \
  "$(curl -s "$Q?kind=threads&state=done" -H "Authorization: $C" | python3 -c 'import sys,json
print("si" if any(i["id"]=="'"$QDONE"'" for i in json.load(sys.stdin)["items"]) else "no")')" si
chk ">>> the module queue exists too" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$Q?kind=bubbles&state=done" -H "Authorization: $C")" 200
chk ">>> a page too far is rejected instead of scanning the table" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$Q?kind=threads&state=open&page=9999" -H "Authorization: $C")" 400

# ----------------------------------- reviewed: done work already looked at ----
#
# Between «done» and «deleted», the gesture of someone who looks at the done work
# and says it is fine was missing. It is what turns the sequence's right column
# into a queue —it empties— instead of a history that only grows.
DONEQ="$Q?kind=bubbles&state=done"
echo
RVB=$(curl -s -X POST "$API/api/collections/bubbles/records" -H "Authorization: $C" \
  -H 'Content-Type: application/json' \
  -d "{\"workspace\":\"$ALPHA\",\"name\":\"Para revisar\",\"closed_at\":\"2026-09-01 00:00:00.000Z\"}" | j "['id']")
chk ">>> closed work shows in the done queue" \
  "$(curl -s "$DONEQ" -H "Authorization: $C" | python3 -c 'import sys,json
print("si" if any(i["id"]=="'"$RVB"'" for i in json.load(sys.stdin)["items"]) else "no")')" si
chk ">>> marking it reviewed is editing the row, not a separate role" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$API/api/collections/bubbles/records/$RVB" \
     -H "Authorization: $A" -H 'Content-Type: application/json' \
     -d '{"reviewed_at":"2026-09-02 00:00:00.000Z"}')" 200
chk ">>> ...and then it leaves the queue: the column empties" \
  "$(curl -s "$DONEQ" -H "Authorization: $C" | python3 -c 'import sys,json
print("si" if any(i["id"]=="'"$RVB"'" for i in json.load(sys.stdin)["items"]) else "no")')" no
chk ">>> unmarking it brings it back" \
  "$(curl -s -X PATCH "$API/api/collections/bubbles/records/$RVB" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d '{"reviewed_at":""}' >/dev/null; \
     curl -s "$DONEQ" -H "Authorization: $C" | python3 -c 'import sys,json
print("si" if any(i["id"]=="'"$RVB"'" for i in json.load(sys.stdin)["items"]) else "no")')" si
chk ">>> reopening a module takes it out of done" \
  "$(curl -s -X PATCH "$API/api/collections/bubbles/records/$RVB" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d '{"closed_at":"","closure":""}' >/dev/null; \
     curl -s "$DONEQ" -H "Authorization: $C" | python3 -c 'import sys,json
print("si" if any(i["id"]=="'"$RVB"'" for i in json.load(sys.stdin)["items"]) else "no")')" no

# ----------------------------- the MODULE line, sibling of the thread line ----
#
# Two independent lines on purpose: one answers «which body of work do we
# tackle first?» and the other «which piece gets done first?». And `next` is
# still about threads: what an agent can start and finish is a piece.
BUBS="$API/api/collections/bubbles/records"
echo
# The pair that proves the guard: alice DOES reach this bubble —she proves it
# by editing its outcome— and still can't write its step. Without the first
# line, the second's 404 could just mean she can't see it.
chk ">>> a workspace lead reaches the bubble" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$BUBS/$NBUB" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d '{"outcome":"nadie escribe dos veces"}')" 200
# 404 and not 403: with `sequence` in the body the row stops passing its own
# rule, so for the requester it does not exist. That is how the rest of the API answers.
chk ">>> ...and still can't order the module line: it spans projects" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$BUBS/$NBUB" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d '{"sequence":10}')" 404
chk ">>> the global lead does" \
  "$(curl -s -X PATCH "$BUBS/$NBUB" -H "Authorization: $C" -H 'Content-Type: application/json' \
     -d '{"sequence":10}' | j "['sequence']")" 10
chk ">>> ...and the board returns it" \
  "$(curl -s "$API/api/board" -H "Authorization: $C" | python3 -c 'import sys,json
b=json.load(sys.stdin)["bubbles"]
print(next((x.get("sequence",0) for x in b if x["id"]=="'"$NBUB"'"), "falta"))')" 10
# Independence, pinned: the module's step is NOT its threads' step.
chk ">>> the two lines are independent: the thread keeps its own" \
  "$(curl -s "$API/api/collections/threads/records/$NTID" -H "Authorization: $A" | j "['sequence']")" 0

# ------------------- what happens on a date and is NOT work ----
#
# A meeting is not completed, produces no evidence and does NOT warm. That is why
# it is a row of its own and not a dated thread: a thread reborn every Monday would
# emit `thread-created` every week and keep a bubble hot without anybody
# working.
CEV="$API/api/collections/calendar_events/records"
echo
chk ">>> a workspace lead does NOT set a date on the team calendar" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$CEV" -H "Authorization: $A" \
     -H 'Content-Type: application/json' \
     -d '{"name":"Junta","start":"2026-10-05 00:00:00.000Z","repeat":"weekly"}')" 403
EVBEFORE=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
CEID=$(curl -s -X POST "$CEV" -H "Authorization: $C" -H 'Content-Type: application/json' \
  -d '{"name":"Junta semanal","start":"2026-10-05 00:00:00.000Z","repeat":"weekly"}' | j "['id']")
chk ">>> the global lead does, with its repetition" \
  "$(curl -s "$CEV/$CEID" -H "Authorization: $A" | j "['repeat']")" weekly
chk ">>> ...and anyone who works here sees it" \
  "$(curl -s "$CEV/$CEID" -H "Authorization: $B" | j "['name']")" "Junta semanal"
chk ">>> anonymous does not" "$(curl -s "$CEV?perPage=1" | j "['totalItems']")" 0
chk ">>> a repetition that is not on the menu is rejected" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$CEV" -H "Authorization: $C" \
     -H 'Content-Type: application/json' \
     -d '{"name":"Cada tercer jueves","start":"2026-10-05 00:00:00.000Z","repeat":"rrule"}')" 400
# The assertion the whole argument rests on.
chk ">>> creating a date leaves NO evidence: it warms nothing" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$EVBEFORE"
# 404 and not 403: the delete rule does not reach him, so for him that row does
# not exist as something deletable. That is how the rest of the API answers.
chk ">>> a member does not delete it" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$CEV/$CEID" -H "Authorization: $B")" 404
chk ">>> the global lead does" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$CEV/$CEID" -H "Authorization: $C")" 204

# ------------------------------------- the viewer's preferences ----
#
# Almost everything about the view stays in the browser. This is for what has to
# follow the person across devices, and that is why it is a row — with the rule
# that makes it THEIRS.
PREFS="$API/api/collections/prefs/records"
echo
chk ">>> no row, no preferences, and that is not an error" \
  "$(curl -s "$PREFS?perPage=1" -H "Authorization: $A" | j "['totalItems']")" 0
PREFID=$(curl -s -X POST "$PREFS" -H "Authorization: $A" -H 'Content-Type: application/json' \
  -d "{\"user\":\"$AID\",\"value\":{\"planner\":\"tasks\"}}" | j "['id']")
chk ">>> alice saves how she wants to see the planner" "$(test -n "$PREFID" && echo si || echo no)" si
chk ">>> ...and reads it back" \
  "$(curl -s "$PREFS?perPage=1" -H "Authorization: $A" | j "['items'][0]['value']['planner']")" tasks
chk ">>> bob does NOT see alice's row" \
  "$(curl -s "$PREFS?perPage=1" -H "Authorization: $B" | j "['totalItems']")" 0
chk ">>> ...not even by id" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$PREFS/$PREFID" -H "Authorization: $B")" 404
chk ">>> nor the global lead: there is no reason to read someone else's view" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$PREFS/$PREFID" -H "Authorization: $C")" 404
ARG="{\"user\":\"$AID\",\"value\":{}}"
chk ">>> bob does not write alice's preferences" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$PREFS" -H "Authorization: $B" \
     -H 'Content-Type: application/json' -d "$ARG")" 400
# 404 and not 403: after the change the row would no longer pass its own rule, so
# for the requester it stops existing. It is the same way the rest of the API
# answers «that is not yours».
ARG="{\"user\":\"$BID\"}"
chk ">>> ...and alice does not give hers away by changing its owner" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$PREFS/$PREFID" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d "$ARG")" 404
ARG="{\"user\":\"$AID\",\"value\":{}}"
chk ">>> a second row for the same person is rejected" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$PREFS" -H "Authorization: $A" \
     -H 'Content-Type: application/json' -d "$ARG")" 400
chk ">>> saving again overwrites the bag" \
  "$(curl -s -X PATCH "$PREFS/$PREFID" -H "Authorization: $A" -H 'Content-Type: application/json' \
     -d '{"value":{"planner":"bubbles"}}' | j "['value']['planner']")" bubbles
PINID=$(echo "$T1" | j "['id']")
PINPATCH=$(curl -s -X PATCH "$PREFS/$PREFID" -H "Authorization: $A" -H 'Content-Type: application/json' \
    -d "{\"value\":{\"planner\":\"bubbles\",\"thread_pins\":[\"$PINID\"]}}")
chk ">>> a thread pin is saved in the personal preferences" \
  "$(echo "$PINPATCH" | j "['value']['thread_pins'][0]")" "$PINID"
PINREAD=$(curl -s "$PREFS/$PREFID" -H "Authorization: $A")
PINSAVED=$(echo "$PINREAD" | j "['value']['thread_pins'][0]")
if [ "$PINSAVED" != "$PINID" ]; then echo "  pin read response: $PINREAD"; fi
chk "...and it persists when read again" "$PINSAVED" "$PINID"
chk ">>> alice's pins are not exposed, not even to the global lead" \
  "$(code "$PREFS/$PREFID" -H "Authorization: $C")" 404
# 403 and not 404: the row exists and can be seen; what does not exist is the door.
chk ">>> nobody deletes a preferences row: it is overwritten" \
  "$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$PREFS/$PREFID" -H "Authorization: $A")" 403
chk ">>> anonymous does not see them" \
  "$(curl -s "$PREFS?perPage=1" | j "['totalItems']")" 0

# ------------------------------------------------- Dump channels ----
echo
chk ">>> a member does not see the channels" "$(code "$API/api/channels" -H "Authorization: $A")" 403
chk ">>> the global lead does, and WhatsApp comes turned off" \
  "$(curl -s "$API/api/channels" -H "Authorization: $C" | python3 -c 'import sys,json;d={x["kind"]:x for x in json.load(sys.stdin)};print(d["whatsapp"]["state"])')" disabled
chk ">>> a member does not turn it on" "$(code -X POST "$API/api/channels/whatsapp/enable" -H "Authorization: $A")" 403
chk ">>> turned on with no linked account, it asks to link one" \
  "$(curl -s -X POST "$API/api/channels/whatsapp/enable" -H "Authorization: $C" | j "['state']")" unlinked
chk "...with no QR to scan yet" "$(code "$API/api/channels/whatsapp/qr.png" -H "Authorization: $C")" 404
chk "...and without an account there are no groups to choose" \
  "$(curl -s -X POST "$API/api/channels/whatsapp/groups" -H "Authorization: $C" | j "['message']" | grep -ci 'vincula')" 1
chk ">>> a channel the binary does not ship does not exist" "$(code -X POST "$API/api/channels/telegrama/enable" -H "Authorization: $C")" 404
chk ">>> nobody reads the channels table through the API" "$(code "$API/api/collections/channels/records" -H "Authorization: $C")" 403
chk ">>> turning it off" "$(curl -s -X POST "$API/api/channels/whatsapp/disable" -H "Authorization: $C" | j "['state']")" disabled


# ------------------------------- ephemeral artifacts: the grill ----
# What gets thought through before the work exists. It lives in its creator's
# Brain: the server writes it, only whoever opened it sees it (not even the
# global lead), it puts nothing in the Dump, and it warms nothing. An agent asks in rounds; the person answers in the app.
echo
EV0=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
GR=$(mcptext "$A" artifact_create '{"kind":"grill","topic":"Facturación por cliente"}')
GID=$(echo "$GR" | j "['id']")
chk ">>> an agent opens a grill on a topic" "$(echo "$GR" | j "['status']")" open
chk "...and hangs from nothing in the Dump" "$(echo "$GR" | grep -c inbox_item)" 0
chk "...and returns the address where it is answered" "$(echo "$GR" | j "['url']" | grep -c "/artifact/$GID")" 1
chk ">>> a kind that does not exist is rejected" \
  "$(mcptext "$A" artifact_create '{"kind":"brainstorm","topic":"x"}' | grep -c 'no artifact kind')" 1

R1='{"id":"'$GID'","entries":[
 {"type":"question","data":{"id":"Q1","round":1,"title":"¿Por cliente?","body":"…","recommendation":"sí"}},
 {"type":"question","data":{"id":"Q2","round":1,"title":"¿Moneda?","body":"…","recommendation":"MXN"}},
 {"type":"question","data":{"id":"Q3","round":2,"title":"¿Plantilla?","body":"…","recommendation":"una","depends_on":["Q1","Q2"]}}]}'
AP1=$(mcptext "$A" artifact_append "$R1")
chk ">>> the agent publishes a whole round at once" "$(echo "$AP1" | j "['appended']")" 3
WC=$(echo "$AP1" | j "['watch_command']")
chk "...and gets the command that waits for the person" "$(echo "$WC" | grep -c "/api/artifacts/$GID/wait?key=")" 1
WKEY=$(echo "$WC" | sed 's/.*key=\([A-Za-z0-9]*\).*/\1/')
chk ">>> the key does not come out through the records API" \
  "$(curl -s "$API/api/collections/artifacts/records/$GID" -H "Authorization: $A" | grep -c watch_key)" 0
chk ">>> without the key, the wait does not exist" "$(code "$API/api/artifacts/$GID/wait?key=nope")" 404
chk ">>> with no new answers, the wait times out empty (204)" "$(code "$API/api/artifacts/$GID/wait?key=$WKEY&since=3&timeout=1")" 204
chk ">>> artifact_wait over MCP says it is still waiting" \
  "$(mcptext "$A" artifact_wait '{"id":"'$GID'","since":3,"timeout":1}' | j "['waiting']")" True
chk ">>> a question is not rewritten" \
  "$(mcptext "$A" artifact_append '{"id":"'$GID'","entries":[{"type":"question","data":{"id":"Q1","round":1,"title":"t","body":"b"}}]}' | grep -c 'already exists')" 1
chk ">>> depending on something never asked is rejected" \
  "$(mcptext "$A" artifact_append '{"id":"'$GID'","entries":[{"type":"question","data":{"id":"Q9","round":2,"title":"t","body":"b","depends_on":["Q7"]}}]}' | grep -c 'never asked')" 1
chk ">>> the frontier is derived: what depends on something open waits" \
  "$(mcptext "$A" artifact_read '{"id":"'$GID'"}' | python3 -c 'import sys,json;print(",".join(q["state"] for q in json.load(sys.stdin)["questions"]))')" "frontier,frontier,blocked"

chk ">>> the app gets each question rendered with the documents' engine" \
  "$(curl -s "$API/api/artifacts/$GID" -H "Authorization: $A" | python3 -c 'import sys,json;print(json.load(sys.stdin)["questions"][0]["body_html"].startswith("<p>"))')" True
chk "...and the agent gets its markdown, with no HTML copy" \
  "$(mcptext "$A" artifact_read '{"id":"'$GID'"}' | grep -c '_html')" 0
chk ">>> bob does not see alice's grill" "$(code "$API/api/artifacts/$GID" -H "Authorization: $B")" 404
chk "...nor through the records API" "$(code "$API/api/collections/artifacts/records/$GID" -H "Authorization: $B")" 404
chk "...nor over MCP" "$(mcptext "$B" artifact_read '{"id":"'$GID'"}' | grep -c 'not found')" 1
chk ">>> not even the global lead: it is alice's Brain" "$(code "$API/api/artifacts/$GID" -H "Authorization: $C")" 404
chk ">>> nobody writes an entry through the records API" \
  "$(pcode artifact_entries "$A" '{"artifact":"'$GID'","seq":99,"type":"answer","author":"'$AID'","via":"app"}')" 403

# What is picked and not sent yet is kept on the server, for its person only,
# and goes once it is sent. It is not an answer: the agent does not hear of it.
GDRAFT='{"drafts":{"Q1":{"verdict":"accepted","text":""},"Q2":{"verdict":"override","text":"USD"}}}'
chk ">>> unsent picks are kept on the server" \
  "$(code -X PUT "$API/api/artifacts/$GID/draft" -H "Authorization: $A" -H "$JS" -d "$GDRAFT")" 200
chk "...and come back in another browser" \
  "$(curl -s "$API/api/artifacts/$GID/draft" -H "Authorization: $A" | j "['drafts']['Q2']['text']")" USD
chk "...only to their person" "$(code "$API/api/artifacts/$GID/draft" -H "Authorization: $B")" 404
chk "...not even the global lead" "$(code "$API/api/artifacts/$GID/draft" -H "Authorization: $C")" 404
chk "...nor through the records API" "$(code "$API/api/collections/grill_drafts/records" -H "Authorization: $A")" 403
chk "...and they are not answers" \
  "$(mcptext "$A" artifact_read '{"id":"'$GID'"}' | j "['answered']")" 0

# The real script, in the background, as an agent would run it.
WOUT=$(mktemp); bash -c "$WC" > "$WOUT" 2>&1 & WPID=$!
sleep 1.5
chk ">>> while the script waits, the app says the agent is waiting" \
  "$(curl -s "$API/api/artifacts/$GID" -H "Authorization: $A" | j "['watched']")" True
ANS=$(curl -s -X POST "$API/api/artifacts/$GID/answers" -H "Authorization: $A" -H "$JS" \
  -d '{"answers":[{"question":"Q1","verdict":"accepted"},{"question":"Q2","verdict":"override","text":"USD también"}]}')
chk ">>> the person answers in the app" "$(echo "$ANS" | j "['answered']")" 2
chk "...and what was sent is no longer kept as unsent" \
  "$(curl -s "$API/api/artifacts/$GID/draft" -H "Authorization: $A" | j "['drafts']")" ""
sleep 2
chk ">>> the agent's script finds out: ONE line, with what was answered" \
  "$(grep -c '^respondidas Q1,Q2 .*seq=5$' "$WOUT")" 1
chk "...and what depended on it moves to the frontier" \
  "$(echo "$ANS" | python3 -c 'import sys,json;print([q["state"] for q in json.load(sys.stdin)["questions"] if q["id"]=="Q3"][0])')" frontier
chk "...with its text when the recommendation is not accepted" \
  "$(echo "$ANS" | python3 -c 'import sys,json;print([q["answer"]["text"] for q in json.load(sys.stdin)["questions"] if q["id"]=="Q2"][0])')" "USD también"
chk ">>> the app only answers: asking belongs to the agent" \
  "$(code -X POST "$API/api/artifacts/$GID/answers" -H "Authorization: $A" -H "$JS" -d '{"answers":[{"question":"Q1","verdict":"maybe"}]}')" 400
chk ">>> what was answered in the terminal is recorded by the agent" \
  "$(mcptext "$A" artifact_append '{"id":"'$GID'","entries":[{"type":"answer","data":{"question":"Q3","verdict":"accepted"}}]}' | j "['appended']")" 1
chk "...marked as such" \
  "$(mcptext "$A" artifact_read '{"id":"'$GID'"}' | python3 -c 'import sys,json;print([q["answer"]["via"] for q in json.load(sys.stdin)["questions"] if q["id"]=="Q3"][0])')" harness

LIST=$(curl -s "$API/api/artifacts" -H "Authorization: $A")
chk ">>> the box lists mine, with their progress" "$(echo "$LIST" | j "['artifacts'][0]['answered']")" 3
chk "...and says whether my agent is connected" "$(echo "$LIST" | j "['agent']['live']")" False
chk "...and bob sees none" "$(curl -s "$API/api/artifacts" -H "Authorization: $B" | j "['artifacts']")" "[]"
chk ">>> no scope opens the team's artifacts to a lead: each list is its owner's" \
  "$(curl -s "$API/api/artifacts?scope=inbox" -H "Authorization: $C" | j "['artifacts']")" "[]"
chk "...it expires after 30 days unless someone pins it" "$(echo "$LIST" | j "['artifacts'][0]['expires_at']" | grep -c .)" 1
TUNID=$(curl -s "$API/api/collections/tuning/records" -H "Authorization: $C" | j "['items'][0]['id']")
artdays(){ curl -s "$API/api/artifacts" -H "Authorization: $A" | python3 -c 'import sys,json,datetime as d
a=json.load(sys.stdin)["artifacts"][0]; e=d.datetime.fromisoformat(a["expires_at"].replace("Z","+00:00"))
print(round((e-d.datetime.now(d.timezone.utc)).total_seconds()/86400))'; }
chk "...today in ~30 days" "$(artdays)" 30
ARG='{"artifact_days":7}'
chk ">>> the duration is configurable: the global lead lowers it to 7 days" \
  "$(code -X PATCH "$API/api/collections/tuning/records/$TUNID" -H "Authorization: $C" -H "$JS" -d "$ARG")" 200
chk "...and the artifact expires in ~7" "$(artdays)" 7
chk "...a member does not change it" \
  "$(code -X PATCH "$API/api/collections/tuning/records/$TUNID" -H "Authorization: $B" -H "$JS" -d "$ARG")" 404
ARG='{"artifact_days":30}'
code -X PATCH "$API/api/collections/tuning/records/$TUNID" -H "Authorization: $C" -H "$JS" -d "$ARG" >/dev/null
chk ">>> pinning it removes the expiry" \
  "$(curl -s -X POST "$API/api/artifacts/$GID/pin" -H "Authorization: $A" -H "$JS" -d '{"pinned":true}' | j "['expires_at']")" ""
chk ">>> bob does not pin it" "$(code -X POST "$API/api/artifacts/$GID/pin" -H "Authorization: $B" -H "$JS" -d '{"pinned":true}')" 404

chk ">>> the handoff needs where the work went" \
  "$(mcptext "$A" artifact_handoff '{"id":"'$GID'","targets":[]}' | grep -c 'at least one')" 1
HO=$(mcptext "$A" artifact_handoff '{"id":"'$GID'","targets":[{"kind":"thread","id":"'$T1ID'"}]}')
chk ">>> the handoff closes it" "$(echo "$HO" | j "['status']")" handed_off
sleep 2
chk ">>> ...and the agent's script ends on its own" "$(kill -0 $WPID 2>/dev/null && echo vivo || echo terminó)" terminó
chk "...saying fin" "$(tail -1 "$WOUT" | cut -c1-3)" fin
kill $WPID 2>/dev/null; rm -f "$WOUT"
chk ">>> handed off, it is no longer written" \
  "$(mcptext "$A" artifact_append '{"id":"'$GID'","entries":[{"type":"note","data":{"text":"x"}}]}' | grep -c 'read-only')" 1
chk ">>> grilling warms NOTHING: no event" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$EV0"
chk ">>> the on-demand Markdown prompt teaches paragraphs without hard-wrap" \
  "$(curl -s "$API/api/prompt?key=markdown" -H "Authorization: $A" | j "['content']" | grep -c 'no hagas hard-wrap')" 1
chk ">>> the grill protocol arrives when one is created" \
  "$(mcptool "$A" artifact_create '{"kind":"grill","topic":"protocolo"}' | python3 -c 'import sys,json
c=json.load(sys.stdin)["result"]["content"]
print(len(c), c[1]["text"].splitlines()[0], "url" in json.loads(c[0]["text"]))')" "2 # Protocolo de interrogatorio privado True"

NOTE2=$(mcptext "$A" dump_capture '{"note":"Cobrar por adelantado"}' | j "['id']")
GR2=$(mcptext "$A" artifact_create '{"kind":"grill","idea":"'$NOTE2'"}')
chk ">>> a grill about a Dump idea takes its text as the title" "$(echo "$GR2" | j "['title']")" "Cobrar por adelantado"
curl -s -X DELETE "$API/api/collections/dump_items/records/$NOTE2" -H "Authorization: $A" >/dev/null
chk "...and outlives it: it never hung from it" "$(code "$API/api/artifacts/$(echo "$GR2" | j "['id']")" -H "Authorization: $A")" 200

# A grill addressed to another person: in their Brain too, to read and answer
# in the app, while the creator's agent waits as usual. Nobody else sees it,
# and the records API shows it to its creator only. What waits on a person
# comes out of `for_you`, over REST and MCP (a lean token too: BubbleBar's).
BTOK=$(tpost "$B" "" '{"name":"barra de bob","days":0,"profile":"lean"}' | j "['token']")
EV1=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
GF=$(mcptext "$A" artifact_create '{"kind":"grill","topic":"Turnos de guardia","for":"bob@bubble.test"}')
GFID=$(echo "$GF" | j "['id']")
chk ">>> alice's agent addresses a grill to bob" "$(echo "$GF" | j "['for']['id']") $(echo "$GF" | j "['from']['id']")" "$BID $AID"
chk "...only a grill is addressed" \
  "$(mcptext "$A" artifact_create '{"kind":"markdown","topic":"x","for":"bob@bubble.test"}' | grep -c 'interrogatorio se dirige')" 1
chk "...nor to someone who is not there" \
  "$(mcptext "$A" artifact_create '{"kind":"grill","topic":"x","for":"nadie@bubble.test"}' | grep -c 'no hay nadie llamado')" 1
mcptext "$A" artifact_append '{"id":"'$GFID'","entries":[
 {"type":"question","data":{"id":"Q1","round":1,"title":"¿Quién?","body":"…","recommendation":"bob"}},
 {"type":"question","data":{"id":"Q2","round":1,"title":"¿Cuándo?","body":"…","recommendation":"lunes"}}]}' >/dev/null
chk ">>> bob reads it in the app, from alice" "$(curl -s "$API/api/artifacts/$GFID" -H "Authorization: $B" | j "['from']['name']")" Alice
chk "...and it is in his Brain" \
  "$(curl -s "$API/api/artifacts" -H "Authorization: $B" | python3 -c 'import sys,json;print([a["id"] for a in json.load(sys.stdin)["artifacts"]].count("'$GFID'"))')" 1
chk "...another member does not see it" "$(code "$API/api/artifacts/$GFID" -H "Authorization: $DV")" 404
chk "...nor the global lead" "$(code "$API/api/artifacts/$GFID" -H "Authorization: $C")" 404
chk "...nor bob through the records API" "$(code "$API/api/collections/artifacts/records/$GFID" -H "Authorization: $B")" 404
chk ">>> bob answers it, but does not ask in it, pin it or delete it" \
  "$(mcptext "$B" artifact_append '{"id":"'$GFID'","entries":[{"type":"note","data":{"text":"x"}}]}' | grep -c 'tú lo contestas') $(code -X POST "$API/api/artifacts/$GFID/pin" -H "Authorization: $B" -H "$JS" -d '{"pinned":true}') $(code -X DELETE "$API/api/artifacts/$GFID" -H "Authorization: $B")" "1 403 403"
foryou(){ curl -s "$API/api/for-you" -H "Authorization: $1" | python3 -c 'import sys,json
d=[x for x in json.load(sys.stdin) if x["id"]==sys.argv[1]]
print(" ".join(str(v) for v in [d[0]["kind"], d[0]["unanswered"], d[0]["total"], (d[0]["from"] or {}).get("id")]) if d else "none")' "$2"; }
chk ">>> it waits on bob, from alice: for_you over REST" "$(foryou "$B" "$GFID")" "grill 2 2 $AID"
chk "...not on alice" "$(foryou "$A" "$GFID")" none
chk "...and over MCP, with a lean token" \
  "$(mcptext "Bearer $BTOK" for_you '{}' | python3 -c 'import sys,json;print([x["id"] for x in json.load(sys.stdin)].count("'$GFID'"))')" 1
chk ">>> bob answers in the app" \
  "$(curl -s -X POST "$API/api/artifacts/$GFID/answers" -H "Authorization: $B" -H "$JS" \
     -d '{"answers":[{"question":"Q1","verdict":"accepted"},{"question":"Q2","verdict":"override","text":"martes"}]}' | j "['answered']")" 2
chk "...and alice's agent hears of it" \
  "$(mcptext "$A" artifact_wait '{"id":"'$GFID'","since":2,"timeout":2}' | j "['answered']")" "['Q1', 'Q2']"
chk "...and nothing of it waits on bob any more" "$(foryou "$B" "$GFID")" none
chk ">>> addressing, answering and for_you warm NOTHING: no event" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$EV1"


# --------------------------------------- markdown artifacts / read plan ----
echo
MDART=$(mcptext "$A" artifact_create '{"kind":"markdown","topic":"Informe temporal"}')
MDID=$(echo "$MDART" | j "['id']")
chk ">>> the agent opens an ephemeral Markdown" "$(echo "$MDART" | j "['kind']")" markdown
chk "...it proposes no watcher: it expects no answers" "$(echo "$MDART" | j "['watch_command']")" ""
MDEV=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
chk ">>> publishes the first revision" \
  "$(mcptext "$A" artifact_append '{"id":"'$MDID'","entries":[{"type":"document","data":{"filename":"informe.md","markdown":"# Informe\n\n- [ ] ejemplo\n","base":0}}]}' | j "['appended']")" 1
chk ">>> the web uses the shared renderer" \
  "$(curl -s "$API/api/artifacts/$MDID" -H "Authorization: $A" | python3 -c 'import json,sys;d=json.load(sys.stdin);print("<h1" in d["document"]["html"] and "checkbox" in d["document"]["html"])')" True
chk "...MCP gets the current source even when since brings no entries" \
  "$(mcptext "$A" artifact_read '{"id":"'$MDID'","since":99}' | j "['document']['seq']")" 1
chk ">>> an overwrite with a stale base is not accepted" \
  "$(mcptext "$A" artifact_append '{"id":"'$MDID'","entries":[{"type":"document","data":{"filename":"informe.md","markdown":"pisado","base":0}}]}' | grep -c 'document changed')" 1
chk ">>> publishing from the web is not allowed" \
  "$(code -X POST "$API/api/artifacts/$MDID/answers" -H "Authorization: $A" -H "$JS" -d '{"answers":[{"question":"Q1","verdict":"accepted"}]}')" 404
chk ">>> nobody publishes revisions through the records API" \
  "$(pcode artifact_entries "$A" '{"artifact":"'$MDID'","seq":99,"type":"document","author":"'$AID'","via":"harness"}')" 403
chk ">>> a new revision uses its current base" \
  "$(mcptext "$A" artifact_append '{"id":"'$MDID'","entries":[{"type":"document","data":{"filename":"informe.md","markdown":"## Definitivo\nTexto nuevo","base":1}}]}' | j "['appended']")" 1
chk ">>> a batch with an invalid second base rolls back the first" \
  "$(mcptext "$A" artifact_append '{"id":"'$MDID'","entries":[{"type":"document","data":{"filename":"informe.md","markdown":"provisional","base":2}},{"type":"document","data":{"filename":"informe.md","markdown":"incorrecto","base":2}}]}' | grep -c 'document changed')" 1
chk "...still at revision 2" "$(mcptext "$A" artifact_read '{"id":"'$MDID'"}' | j "['document']['seq']")" 2
chk ">>> bob does not read someone else's Markdown either" "$(code "$API/api/artifacts/$MDID" -H "Authorization: $B")" 404
chk "...it is in the creator's read-only planner" \
  "$(curl -s "$API/api/planner/read" -H "Authorization: $A" | python3 -c 'import json,sys;d=json.load(sys.stdin);print(any(a["id"]=="'$MDID'" for a in d["artifacts"]))')" True
# bob's earlier capture became work: give him one still undecided.
mcptext "$B" dump_capture '{"note":"Una idea de bob, sin decidir"}' >/dev/null
chk ">>> the read-only planner shows only one's own artifacts and captures" \
  "$(curl -s "$API/api/planner/read" -H "Authorization: $B" | python3 -c 'import json,sys;d=json.load(sys.stdin);print(all(a["creator"]=="'$BID'" for a in d["artifacts"]) and len(d["dump"])>0 and all(n["captured_by"]=="'$BID'" for n in d["dump"]))')" True
mcptext "$A" artifact_handoff '{"id":"'$MDID'","targets":[{"kind":"thread","id":"'$T1ID'"}]}' >/dev/null
chk ">>> publishing revisions produces no heat" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$MDEV"
chk ">>> the documents protocol arrives when one is created" \
  "$(mcptool "$A" artifact_create '{"kind":"markdown","topic":"protocolo md"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["result"]["content"][1]["text"].splitlines()[0])')" "# Documentos Markdown efímeros"

# ------------------------------------------ the Dump's bucket, the Brain ----
# The global lead dumps what still has to find its team into the global bucket;
# nobody else sees it until it is moved to a team. The Brain is each person's
# private scratchpad: what an agent keeps there no planning reads.
echo
BKT=$(mcptext "$C" dump_capture '{"team":"global","note":"Un portal para proveedores"}')
BKTID=$(echo "$BKT" | j "['id']")
chk ">>> the global lead dumps into the global bucket" "$(echo "$BKT" | j "['team']")" ""
chk "...a member does not" \
  "$(mcptext "$A" dump_capture '{"team":"global","note":"x"}' | grep -c 'lead global')" 1
chk "...nor sees what is in it" "$(code "$API/api/collections/dump_items/records/$BKTID" -H "Authorization: $A")" 404
ARG="{\"idea\":\"$BKTID\",\"team\":\"$TI\"}"
chk ">>> the global lead moves it to a team" "$(mcptext "$C" dump_update "$ARG" | j "['team']")" "$TI"
chk "...a member does not: it is not theirs" "$(code "$API/api/collections/dump_items/records/$BKTID" -H "Authorization: $A")" 404
ARG='{"team":""}'
chk "...a member does not send it back to the bucket" \
  "$(code -X PATCH "$API/api/collections/dump_items/records/$BKTID" -H "Authorization: $A" -H "$JS" -d "$ARG")" 404
chk ">>> the global lead's empty team, through the collection, is the bucket" \
  "$(post dump_items "$C" '{"note":"Otra idea sin equipo"}' | j "['team']")" ""
chk "...a member's is their default team" \
  "$(post dump_items "$A" '{"note":"Una de alice"}' | j "['team']")" "$TI"
BKT2=$(mcptext "$C" dump_capture '{"team":"global","note":"Facturas en PDF"}' | j "['id']")
ARG="{\"idea\":\"$BKT2\",\"thread\":\"$T1ID\"}"
chk ">>> a bucket idea that becomes work takes the team of that work" \
  "$(mcptext "$C" dump_triage "$ARG" | j "['team']")" "$TI"
chk ">>> image links from before the rename are redirected" \
  "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$API/api/files/inbox_items/abc/x.png?thumb=1" | sed "s#$API##")" "301 /api/files/dump_items/abc/x.png?thumb=1"

# Voice notes: the AI's voice model is the global lead's to set, and a note
# carries its audio for the team to play.
ARG='{"transcribe_model":"whisper-1"}'
chk ">>> the global lead sets the voice model" \
  "$(curl -s -X POST "$API/api/ai/config" -H "Authorization: $C" -H "$JS" -d "$ARG" | j "['transcribe_model']")" whisper-1
chk "...which a member does not read" \
  "$(curl -s "$API/api/ai/config" -H "Authorization: $A" | python3 -c 'import sys,json;print("transcribe_model" in json.load(sys.stdin))')" False
OGG=${TMPDIR:-/tmp}/voz.ogg
python3 -c "import sys;open(sys.argv[1],'wb').write(b'OggS'+bytes(24)+b'OpusHead\x01\x01\x38\x01\x80\xbb'+bytes(5))" "$OGG"
VN=$(post dump_items "$A" '{"note":"Nota de voz de prueba"}' | j "['id']")
chk ">>> a note carries a voice note" \
  "$(curl -s -X PATCH "$API/api/collections/dump_items/records/$VN" -H "Authorization: $A" -F "audio=@$OGG" | python3 -c 'import sys,json;print(json.load(sys.stdin)["audio"].endswith(".ogg"))')" True
chk "...which the Dump reads say" "$(mcptext "$A" dump_read '{"idea":"'$VN'"}' | j "['audio']" | grep -c '.ogg')" 1
ARG='{"transcribe_model":""}'
curl -s -o /dev/null -X POST "$API/api/ai/config" -H "Authorization: $C" -H "$JS" -d "$ARG"

BRN=$(mcptext "$A" brain_capture '{"text":"Algo sólo mío\nque no es del equipo"}')
BRNID=$(echo "$BRN" | j "['id']")
chk ">>> an agent keeps something in its person's Brain" "$(echo "$BRN" | j "['title']")" "Algo sólo mío"
chk "...a quick dump, off the My space canvas" \
  "$(mcptext "$A" space_note_list '{}' | python3 -c 'import sys,json;print(any(n["id"]=="'$BRNID'" for n in json.load(sys.stdin)))')" False
chk "...that nobody else reads, not even the global lead" "$(code "$API/api/collections/personal_notes/records/$BRNID" -H "Authorization: $C")" 404
chk "...and that is not in the Dump" \
  "$(mcptext "$A" dump_list '{}' | grep -c 'Algo sólo mío')" 0
code -X DELETE "$API/api/collections/personal_notes/records/$BRNID" -H "Authorization: $A" >/dev/null

# ------------------------------------- pitches, the table, the Inbox ----
# A team's leads shape pitches and bet on them for a cycle: a bet is a bubble
# carrying its pitch, owned by people of the team, in their Inbox. A draft is
# the leads'; the team reads it once it is at the table. No tool bets.
echo
PT=$(mcptext "$C" pitch_write '{"team":"'$TI'","title":"Cobro en cuotas"}')
PTID=$(echo "$PT" | j "['id']")
chk ">>> a lead shapes a pitch: a draft with the five ingredients" \
  "$(echo "$PT" | python3 -c 'import sys,json;p=json.load(sys.stdin);print(p["status"], "## Madrigueras" in p["body"])')" "draft True"
chk "...a member does not" "$(mcptext "$A" pitch_write '{"title":"x"}' | grep -c 'leads del equipo')" 1
chk ">>> the team does not read a draft" "$(code "$API/api/collections/pitches/records/$PTID" -H "Authorization: $A")" 404
chk "...nor through the REST door" "$(code "$API/api/pitches/$PTID" -H "Authorization: $A")" 404
ARG='{"pitch":"'$PTID'","status":"ready","appetite":"small"}'
chk ">>> to the betting table" "$(mcptext "$C" pitch_write "$ARG" | j "['status']")" ready
chk "...where the team reads it" "$(curl -s "$API/api/pitches/$PTID" -H "Authorization: $A" | j "['appetite']")" small
chk ">>> a member does not bet (403: not theirs to do)" \
  "$(code -X POST "$API/api/pitches/$PTID/bet" -H "Authorization: $A" -H "$JS" -d '{"workspace":"'$ALPHA'","owners":["'$AID'"]}')" 403
BET=$(curl -s -X POST "$API/api/pitches/$PTID/bet" -H "Authorization: $C" -H "$JS" -d '{"workspace":"'$ALPHA'","owners":["'$AID'"]}')
BETB=$(echo "$BET" | j "['bubble']")
chk ">>> the lead bets: the pitch carries its bubble" "$(echo "$BET" | j "['status']")" bet
chk "...a bubble with its pitch, its cycle and its appetite" \
  "$(curl -s "$API/api/collections/bubbles/records/$BETB" -H "Authorization: $A" | python3 -c 'import sys,json;b=json.load(sys.stdin);print(b["pitch"]=="'$PTID'", b["bet_cycle"]>0, b["appetite"], b["owners"]==["'$AID'"], bool(b["due_date"]))')" "True True small True True"
chk ">>> it lands in its owner's Inbox" \
  "$(curl -s "$API/api/inbox" -H "Authorization: $A" | python3 -c 'import sys,json;d=[b for b in json.load(sys.stdin)["bets"] if b["bubble"]=="'$BETB'"];print(len(d), d[0]["mine"], d[0]["over_appetite"])')" "1 True False"
chk "...and not in the Inbox of someone who neither owns it nor leads the team" \
  "$(curl -s "$API/api/inbox" -H "Authorization: $ER" | python3 -c 'import sys,json;print(any(b["bubble"]=="'$BETB'" for b in json.load(sys.stdin)["bets"]))')" False
chk ">>> nobody rewrites a bubble's bet through the records API" \
  "$(code -X PATCH "$API/api/collections/bubbles/records/$BETB" -H "Authorization: $C" -H "$JS" -d '{"bet_cycle":99}')" 403
chk ">>> a bet pitch is not deleted" "$(code -X DELETE "$API/api/pitches/$PTID" -H "Authorization: $C")" 400
PT2=$(mcptext "$C" pitch_write '{"team":"'$TI'","title":"Portal de proveedores","status":"ready"}' | j "['id']")
chk ">>> passing sends it back to draft: nothing waits in a queue" \
  "$(curl -s -X POST "$API/api/pitches/$PT2/pass" -H "Authorization: $C" | python3 -c 'import sys,json;p=json.load(sys.stdin);print(p["status"], bool(p["passed_at"]))')" "draft True"
chk ">>> there is no tool to bet (bet_lookup only reads)" \
  "$(mcp "$C" "tools/list" "{}" | python3 -c 'import sys,json;print(any("bet" in t["name"] and t["name"] != "bet_lookup" for t in json.load(sys.stdin)["result"]["tools"]))')" False
chk ">>> a member does not craft the hand (403)" \
  "$(code -X POST "$API/api/pitches/craft" -H "Authorization: $A" -H "$JS" -d '{"team":"'$TI'"}')" 403
chk ">>> the lead crafts it: at most 10 drafts, the ones a person wrote kept" \
  "$(curl -s -X POST "$API/api/pitches/craft" -H "Authorization: $C" -H "$JS" -d '{"team":"'$TI'"}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(len(d["hand"])<=10, "'$PT2'" in [p["id"] for p in d["hand"]], d["thrown"]==[])')" "True True True"

# ----------------------------------------------- my space: private ----
# Personal notes and files. Private even from the global lead, and outside
# heat: it is not department work.
PEV=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
PN=$(post personal_notes "$A" '{"owner":"'$AID'","title":"Pendientes","body":"- [ ] uno","color":"#bcecf5","workspace":"'$ALPHA'"}')
PNID=$(echo "$PN" | j "['id']")
chk ">>> alice creates a note in her space" "$(echo "$PN" | j "['title']")" Pendientes
chk ">>> nobody creates notes in someone else's name" \
  "$(pcode personal_notes "$B" '{"owner":"'$AID'","title":"x"}')" 400
chk ">>> nor links them to a project they are not part of" \
  "$(pcode personal_notes "$A" '{"owner":"'$AID'","title":"x","workspace":"'$BETA'"}')" 400
chk ">>> a color that is not #rrggbb is rejected" \
  "$(pcode personal_notes "$A" '{"owner":"'$AID'","title":"x","color":"red; x"}')" 400
chk ">>> bob does not see it" "$(code "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $B")" 404
chk ">>> neither does the global lead" "$(code "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $C")" 404
chk "...nor in the listing" "$(list personal_notes "$C" | j "['totalItems']")" 0
chk ">>> the global lead does not edit it" \
  "$(code -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $C" -H "$JS" -d '{"title":"mía"}')" 404
chk ">>> alice does not give it away by changing the owner" \
  "$(code -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A" -H "$JS" -d '{"owner":"'$BID'"}')" 404
chk ">>> alice ticks her checkbox" \
  "$(curl -s -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A" -H "$JS" -d '{"body":"- [x] uno"}' | j "['body']")" "- [x] uno"
chk ">>> the sticky note keeps its place on the canvas" \
  "$(curl -s -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A" -H "$JS" -d '{"x":-420,"y":135,"w":300}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["x"],d["y"],d["w"])')" "-420 135 300"
chk "...and its size: width up to 1200 and a chosen height" \
  "$(curl -s -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A" -H "$JS" -d '{"w":1000,"h":420}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["w"],d["h"])')" "1000 420"
chk "...an out-of-range height is rejected" \
  "$(code -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A" -H "$JS" -d '{"h":5000}')" 400
chk "...an out-of-range width is rejected" \
  "$(code -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A" -H "$JS" -d '{"w":5000}')" 400
chk "...and the global lead does not move it for her" \
  "$(code -X PATCH "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $C" -H "$JS" -d '{"x":0}')" 404
PFILE=$(mktemp); printf 'secreto personal' > "$PFILE"
PA=$(curl -s -X POST "$API/api/collections/personal_assets/records" -H "Authorization: $A" \
  -F "owner=$AID" -F "note=$PNID" -F "name=plan.txt" -F "file=@$PFILE;filename=plan.txt")
PAID=$(echo "$PA" | j "['id']"); PAFILE=$(echo "$PA" | j "['file']")
chk ">>> alice attaches a file to her note" "$(echo "$PA" | j "['name']")" plan.txt
chk ">>> nobody attaches to someone else's note" \
  "$(code -X POST "$API/api/collections/personal_assets/records" -H "Authorization: $B" -F "owner=$BID" -F "note=$PNID" -F "name=x" -F "file=@$PFILE;filename=x.txt")" 400
chk ">>> the file does not download without a token" "$(code "$API/api/files/personal_assets/$PAID/$PAFILE")" 404
TOKA=$(curl -s -X POST "$API/api/files/token" -H "Authorization: $A" | j "['token']")
TOKC=$(curl -s -X POST "$API/api/files/token" -H "Authorization: $C" | j "['token']")
chk "...with alice's token it does" "$(curl -s "$API/api/files/personal_assets/$PAID/$PAFILE?token=$TOKA")" "secreto personal"
chk "...with the global lead's it does not" "$(code "$API/api/files/personal_assets/$PAID/$PAFILE?token=$TOKC")" 404
chk ">>> the space produces no heat and no events" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$PEV"
chk ">>> deleting the note takes its files with it" \
  "$(code -X DELETE "$API/api/collections/personal_notes/records/$PNID" -H "Authorization: $A"; code "$API/api/collections/personal_assets/records/$PAID" -H "Authorization: $A")" 204404
rm -f "$PFILE"
PREFROW=$(curl -s "$API/api/collections/prefs/records?perPage=1" -H "Authorization: $A" | j "['items'][0]['id']")
chk ">>> project colors live in the personal preferences" \
  "$(curl -s -X PATCH "$API/api/collections/prefs/records/$PREFROW" -H "Authorization: $A" -H "$JS" \
     -d "$(curl -s "$API/api/collections/prefs/records/$PREFROW" -H "Authorization: $A" | python3 -c 'import sys,json;v=json.load(sys.stdin)["value"] or {};v["project_colors"]={sys.argv[1]:"#bcecf5"};print(json.dumps({"value":v}))' "$ALPHA")" \
     | j "['value']['project_colors']['$ALPHA']")" "#bcecf5"
chk ">>> the shared markdown underlines with ++text++" \
  "$(curl -s -X POST "$API/api/markdown" -H "Authorization: $A" -H "$JS" -d '{"content":"un ++dato++"}' | j "['html']" | grep -c '<u>dato</u>')" 1

# --------------------------------------- deleting only the ephemeral ----
chk ">>> deleting an artifact requires a session" "$(code -X DELETE "$API/api/artifacts/$MDID")" 401
chk ">>> bob does not delete alice's artifacts" "$(code -X DELETE "$API/api/artifacts/$MDID" -H "Authorization: $B")" 404
chk "...and the document stays published" "$(code "$API/api/artifacts/$MDID" -H "Authorization: $A")" 200
chk ">>> deleting a nonexistent one leaks no information either" "$(code -X DELETE "$API/api/artifacts/xxxxxxxxxxxxxxx" -H "Authorization: $A")" 404
chk ">>> raw records still have no delete door" \
  "$(code -X DELETE "$API/api/collections/artifacts/records/$MDID" -H "Authorization: $A")" 403
DELEV=$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")
DELDOC=$(curl -s "$API/api/threads/$T1ID/document" -H "Authorization: $A" | j "['hash']")
curl -s -X POST "$API/api/artifacts/$MDID/pin" -H "Authorization: $A" -H "$JS" -d '{"pinned":true}' >/dev/null
chk ">>> not even the global lead deletes someone else's Markdown: it is their Brain" \
  "$(code -X DELETE "$API/api/artifacts/$MDID" -H "Authorization: $C")" 404
chk ">>> its creator does, pinned and handed off" \
  "$(code -X DELETE "$API/api/artifacts/$MDID" -H "Authorization: $A")" 204
chk "...it can no longer be read" "$(code "$API/api/artifacts/$MDID" -H "Authorization: $A")" 404
chk "...no orphan revisions remain" \
  "$(curl -sG "$API/api/collections/artifact_entries/records" -H "Authorization: $SU" --data-urlencode "filter=artifact=\"$MDID\"" | j "['totalItems']")" 0
chk "...the durable document stays intact" \
  "$(curl -s "$API/api/threads/$T1ID/document" -H "Authorization: $A" | j "['hash']")" "$DELDOC"
chk ">>> the creator also deletes a handed-off grill" \
  "$(code -X DELETE "$API/api/artifacts/$GID" -H "Authorization: $A")" 204

DELGR=$(mcptext "$A" artifact_create '{"kind":"grill","topic":"Grill descartable"}')
DELID=$(echo "$DELGR" | j "['id']")
DELAP=$(mcptext "$A" artifact_append '{"id":"'$DELID'","entries":[{"type":"question","data":{"id":"Q1","round":1,"title":"¿Seguir?","body":"Prueba","recommendation":"sí"}}]}')
DELWC=$(echo "$DELAP" | j "['watch_command']")
DELOUT=$(mktemp); bash -c "$DELWC" > "$DELOUT" 2>&1 & DELPID=$!
sleep 0.3
chk ">>> the creator deletes an open grill" "$(code -X DELETE "$API/api/artifacts/$DELID" -H "Authorization: $A")" 204
for _ in {1..30}; do kill -0 "$DELPID" 2>/dev/null || break; sleep 0.1; done
chk "...the watcher ends, it does not retry forever" "$(kill -0 "$DELPID" 2>/dev/null && echo running || echo stopped)" stopped
chk "...and says fin only once" "$(grep -c '^fin:' "$DELOUT")" 1
kill "$DELPID" 2>/dev/null; wait "$DELPID" 2>/dev/null; rm -f "$DELOUT"
chk "...its questions were deleted" \
  "$(curl -sG "$API/api/collections/artifact_entries/records" -H "Authorization: $SU" --data-urlencode "filter=artifact=\"$DELID\"" | j "['totalItems']")" 0
chk ">>> deleting artifacts produces no heat and no events" \
  "$(curl -s "$API/api/collections/events/records?perPage=1" -H "Authorization: $SU" | j "['totalItems']")" "$DELEV"

RP_OWN=$(post bubbles "$C" '{"workspace":"'$ALPHA'","name":"RP own","owners":["'$BID'"],"due_date":"2026-12-20"}' | j "['id']")
RP_ASSIGNED=$(post bubbles "$C" '{"workspace":"'$ALPHA'","name":"RP assigned","owners":["'$AID'"]}' | j "['id']")
RP_HIDE=$(post bubbles "$C" '{"workspace":"'$ALPHA'","name":"RP hidden","owners":["'$AID'"]}' | j "['id']")
RP_CHILD=$(post threads "$C" '{"workspace":"'$ALPHA'","bubble":"'$RP_OWN'","name":"RP owned child","assignees":["'$AID'"]}' | j "['id']")
RP_MINE=$(post threads "$C" '{"workspace":"'$ALPHA'","bubble":"'$RP_ASSIGNED'","name":"RP assigned child","assignees":["'$BID'"]}' | j "['id']")
RP_SIBLING=$(post threads "$C" '{"workspace":"'$ALPHA'","bubble":"'$RP_ASSIGNED'","name":"RP hidden sibling","assignees":["'$AID'"]}' | j "['id']")
RP_STAND=$(post threads "$C" '{"workspace":"'$ALPHA'","name":"RP standalone","assignees":["'$BID'"]}' | j "['id']")
chk "a thread created for someone named is theirs, not its creator's" "$(curl -s "$API/api/collections/threads/records/$RP_STAND" -H "Authorization: $C" | j "['assignees']")" "['$BID']"
# An assignment must never bypass the outer workspace-membership boundary.
RP_OTHER_WS=$(post workspaces "$C" '{"name":"RP inaccessible","slug":"rp-inaccessible"}' | j "['id']")
# Assigned by the superuser, who invites nobody: a thread with bob assigned in a
# project bob is NOT a member of (through the application's door, assigning him
# would have added him to the project).
RP_OTHER=$(post threads "$SU" '{"workspace":"'$RP_OTHER_WS'","name":"RP outside membership","assignees":["'$BID'"]}' | j "['id']")
RP_READ=$(curl -s "$API/api/planner/read" -H "Authorization: $B")
chk ">>> owner or assignee sees their bubbles, not the others in the same workspace" \
  "$(echo "$RP_READ" | python3 -c 'import json,sys;d=json.load(sys.stdin);ids={b["id"] for b in d["board"]["bubbles"]};print("'$RP_OWN'" in ids and "'$RP_ASSIGNED'" in ids and "'$RP_HIDE'" not in ids)')" True
chk ">>> sees children of their own module, assigned and loose ones; not other people's siblings" \
  "$(echo "$RP_READ" | python3 -c 'import json,sys;d=json.load(sys.stdin);ids={t["id"] for t in d["board"]["threads"]};print(all(i in ids for i in ["'$RP_CHILD'","'$RP_MINE'","'$RP_STAND'"]) and "'$RP_SIBLING'" not in ids and "'$RP_OTHER'" not in ids)')" True
chk ">>> nor exposes names of projects out of reach" \
  "$(echo "$RP_READ" | python3 -c 'import json,sys;d=json.load(sys.stdin);print(not any(w["id"]=="'$RP_OTHER_WS'" for w in d["board"]["workspaces"]))')" True
chk "...includes the due date of the module they take part in" \
  "$(echo "$RP_READ" | python3 -c 'import json,sys;d=json.load(sys.stdin);print(next(b for b in d["board"]["bubbles"] if b["id"]=="'$RP_OWN'")["due_date"][:10])')" 2026-12-20
chk ">>> the lead keeps department-wide reach" \
  "$(curl -s "$API/api/planner/read" -H "Authorization: $C" | python3 -c 'import json,sys;d=json.load(sys.stdin);print(any(b["id"]=="'$RP_HIDE'" for b in d["board"]["bubbles"]))')" True
chk ">>> the read planner requires a session" "$(code "$API/api/planner/read")" 401

# ------------------------------------------------------------- prompts ----
# Everything the AI is told, editable by the lead: the AGENTS.md files, the
# binary's documents and each tool's description. What's embedded stays as
# the original.
echo
chk ">>> the list brings the AGENTS.md files, the system and the tools" \
  "$(curl -s "$API/api/prompts" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);g={x["group"] for x in d};print(sorted(g), any(x["key"]=="tool/document_edit" for x in d), any(x["key"] in ("guide","house_rules") for x in d))')" "['agentes', 'in_app', 'sistema', 'skills', 'tools'] True False"
chk ">>> a member reads them" "$(code "$API/api/prompt?key=agents_guide" -H "Authorization: $A")" 200
chk "...except the planner's AGENTS.md, which belongs to the lead" "$(code "$API/api/prompt?key=agents/planner" -H "Authorization: $A")" 404
chk "...but doesn't edit them" \
  "$(code -X POST "$API/api/prompt" -H "Authorization: $A" -H "$JS" -d '{"key":"agents_guide","content":"x"}')" 403
chk ">>> Prompts is read-only even for the global lead" \
  "$(code -X POST "$API/api/prompt" -H "Authorization: $C" -H "$JS" -d '{"key":"tool/thread_history","content":"EDITADA"}')" 403
chk ">>> a tool page includes a request and response example" \
  "$(curl -s "$API/api/prompt?key=tool/work_open" -H "Authorization: $A" | j "['tool_spec']['arguments']['thread']")" "moon-library#7"
chk ">>> nobody writes a version through the records API" \
  "$(pcode prompt_versions "$C" '{"key":"agents_guide","content":"x","author":"'$CID'"}')" 403


# --------------------------------- the superuser: runs the box, doesn't work ----
echo
# The checkbox is addressed by its source position, not by visual order.
# A fenced example doesn't produce an input, but takes an index in the current engine.
INLINEID=$(post threads "$A" "{\"workspace\":\"$ALPHA\",\"name\":\"Inline checkbox regression\"}" | j "['id']")
INLINEURL="$API/api/threads/$INLINEID/document"
INLINEBASE=$(curl -s "$INLINEURL" -H "Authorization: $A" | j "['hash']")
INLINEWRITE=$(curl -s -X PATCH "$INLINEURL" -H "Authorization: $A" -H "$JS" \
  -d "{\"base\":\"$INLINEBASE\",\"content\":\"\u0060\u0060\u0060md\\n- [ ] ejemplo\\n\u0060\u0060\u0060\\n\\n- [ ] real\\n\"}")
chk ">>> the render addresses the real checkbox after the example" \
  "$(echo "$INLINEWRITE" | j "['html']" | grep -c 'data-todo-index=\"1\"')" 1
INLINEBASE=$(echo "$INLINEWRITE" | j "['hash']")
INLINEWRITE=$(curl -s -X PATCH "$INLINEURL" -H "Authorization: $A" -H "$JS" \
  -d "{\"base\":\"$INLINEBASE\",\"todo\":{\"index\":1,\"done\":true}}")
chk ">>> ticking from the render persists and doesn't change the example" \
  "$(curl -s "$INLINEURL" -H "Authorization: $A" | j "['content']" | python3 -c 'import sys;s=sys.stdin.read();print("si" if "- [ ] ejemplo" in s and "- [x] real" in s else "no")')" si
curl -s -X DELETE "$API/api/collections/threads/records/$INLINEID" -H "Authorization: $A" >/dev/null

# ------------------------------------------------ teams: isolated contexts ----
# A second global lead with their PERSONAL team. What's in TI both see; each
# one's personal stuff, only its owner. Inviting someone to a PROJECT shows them
# that project and nothing else of the team.
echo
GINA=$(ppost "$C" "" '{"email":"gina@bubble.test","name":"Gina","password":"passwordpass","role":"lead"}' | j "['id']")
GI=$(login gina@bubble.test)
chk ">>> a new person joins TI as a member" \
  "$(curl -s "$API/api/collections/team_members/records?filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"user='$GINA'\"))")" -H "Authorization: $SU" | j "['items'][0]['team']")" "$TI"
chk ">>> a global lead is an implicit lead of TI" \
  "$(curl -s "$API/api/teams" -H "Authorization: $GI" | python3 -c 'import sys,json;t=[x for x in json.load(sys.stdin)["teams"] if x["id"]=="'"$TI"'"][0];print(t["role"])')" lead
chk ">>> a member doesn't create a personal team" \
  "$(code -X POST "$API/api/teams/personal" -H "Authorization: $A" -H "$JS" -d '{}')" 403
GP=$(curl -s "$API/api/teams" -H "Authorization: $GI" | python3 -c 'import sys,json;print(next((t["id"] for t in json.load(sys.stdin)["teams"] if t["personal"]),""))')
chk ">>> a new global lead is born with their personal team" "$([ -n "$GP" ] && echo si || echo no)" si
chk "...in their name" "$(curl -s "$API/api/teams" -H "Authorization: $GI" | python3 -c 'import sys,json;print([t["name"] for t in json.load(sys.stdin)["teams"] if t["personal"]][0])')" "Personal · Gina"
chk "...just one" "$(code -X POST "$API/api/teams/personal" -H "Authorization: $GI" -H "$JS" -d '{}')" 400
chk ">>> their default team is still the shared one" "$(curl -s "$API/api/teams" -H "Authorization: $GI" | j "['default']")" "$TI"
HANK=$(ppost "$C" "" '{"email":"hank@bubble.test","name":"Hank","password":"passwordpass","role":"member"}' | j "['id']")
HK=$(login hank@bubble.test)
chk ">>> a new member has no personal team" \
  "$(curl -s "$API/api/collections/teams/records?filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"owner='$HANK'\"))")" -H "Authorization: $SU" | j "['totalItems']")" 0
ARG='{"role":"lead"}'
curl -s -o /dev/null -X PATCH "$API/api/collections/users/records/$HANK" -H "Authorization: $C" -H "$JS" -d "$ARG"
chk ">>> when promoted to global lead they get their own" \
  "$(curl -s "$API/api/collections/teams/records?filter=$(python3 -c "import urllib.parse;print(urllib.parse.quote(\"owner='$HANK' && personal=true\"))")" -H "Authorization: $SU" | j "['totalItems']")" 1
chk ">>> carol, also a global lead, does NOT see gina's personal team" \
  "$(curl -s "$API/api/teams" -H "Authorization: $C" | python3 -c 'import sys,json;print(any(t["id"]=="'"$GP"'" for t in json.load(sys.stdin)["teams"]))')" False
chk "...nor through the collection" "$(code "$API/api/collections/teams/records/$GP" -H "Authorization: $C")" 404
ARG="{\"name\":\"Plan de dirección\",\"team\":\"$GP\"}"
GWS=$(mcptext "$GI" project_create "$ARG" | j "['id']")
chk ">>> gina creates a project in her personal team" \
  "$(curl -s "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $GI" | j "['team']")" "$GP"
ARG="{\"project\":\"$GWS\",\"name\":\"Presupuesto 2027\"}"
GT=$(mcptext "$GI" thread_create "$ARG" | j "['id']")
chk ">>> carol doesn't see the project: not in the list" \
  "$(curl -s "$API/api/collections/workspaces/records?perPage=200" -H "Authorization: $C" | python3 -c 'import sys,json;print(any(w["id"]=="'"$GWS"'" for w in json.load(sys.stdin)["items"]))')" False
chk "...nor by id" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $C")" 404
chk "...nor its board" "$(code "$API/api/workspaces/$GWS/board" -H "Authorization: $C")" 404
chk "...nor its threads" "$(code "$API/api/collections/threads/records/$GT" -H "Authorization: $C")" 404
chk "...nor the document" "$(code "$API/api/threads/$GT/document" -H "Authorization: $C")" 404
chk "...nor on the everything board" \
  "$(curl -s "$API/api/board" -H "Authorization: $C" | python3 -c 'import sys,json;print(any(w["id"]=="'"$GWS"'" for w in json.load(sys.stdin)["workspaces"]))')" False
# «All teams» gathers the shared teams and leaves out the personal ones,
# their own too. Without scope, their board stays the same.
chk ">>> gina sees her personal project on her everything board" \
  "$(curl -s "$API/api/board" -H "Authorization: $GI" | python3 -c 'import sys,json;print(any(w["id"]=="'"$GWS"'" for w in json.load(sys.stdin)["workspaces"]))')" True
chk "...but not in All teams: neither the project nor its threads" \
  "$(curl -s "$API/api/board?scope=shared" -H "Authorization: $GI" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(any(w["id"]=="'"$GWS"'" for w in d["workspaces"]), any(t["workspace"]=="'"$GWS"'" for t in d["threads"]), any(b["workspace"]=="'"$GWS"'" for b in d["bubbles"]))')" "False False False"
chk "...and she does see TI, with carol's stuff" \
  "$(curl -s "$API/api/board?scope=shared" -H "Authorization: $GI" | python3 -c 'import sys,json;print(any(w["id"]=="'"$ALPHA"'" for w in json.load(sys.stdin)["workspaces"]))')" True
chk "...without a single project from a personal team" \
  "$(curl -s "$API/api/board?scope=shared" -H "Authorization: $GI" | python3 -c 'import sys,json;print(sum(1 for w in json.load(sys.stdin)["workspaces"] if w.get("team")=="'"$GP"'"))')" 0
chk ">>> a member gets All teams too, with only their own projects" \
  "$(curl -s "$API/api/board" -H "Authorization: $A" | python3 -c 'import sys,json;print(sorted(w["id"] for w in json.load(sys.stdin)["workspaces"]))')" \
  "$(curl -s "$API/api/board?scope=shared" -H "Authorization: $A" | python3 -c 'import sys,json;print(sorted(w["id"] for w in json.load(sys.stdin)["workspaces"]))')"
chk ">>> an unknown scope is rejected" "$(code "$API/api/board?scope=todo" -H "Authorization: $GI")" 400
ARG="{\"thread\":\"$GT\"}"
chk "...nor through MCP" "$(mcptext "$C" thread_get "$ARG" | grep -c 'not found')" 1
chk "...nor in what changed" \
  "$(mcptext "$C" change_list '{}' | python3 -c 'import sys,json;print(any(c.get("thread")=="'"$GT"'" for c in json.load(sys.stdin)))')" False
chk ">>> gina does see TI, with carol's stuff" \
  "$(curl -s "$API/api/collections/workspaces/records/$ALPHA" -H "Authorization: $GI" | j "['id']")" "$ALPHA"
ARG="{\"name\":\"Colado\",\"team\":\"$GP\"}"
chk ">>> carol can't put a project in gina's personal team" \
  "$(mcptext "$C" project_create "$ARG" | grep -c 'no ves ningún equipo')" 1

GWSM=$(curl -s -X POST "$API/api/collections/memberships/records" -H "Authorization: $GI" -H "$JS" \
  -d "{\"workspace\":\"$GWS\",\"user\":\"$BID\",\"role\":\"member\"}" | j "['id']")
chk ">>> gina invites bob to HER project" "$([ -n "$GWSM" ] && echo si || echo no)" si
chk "...and bob sees it" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $B")" 200
chk "...but not the personal team" \
  "$(curl -s "$API/api/teams" -H "Authorization: $B" | python3 -c 'import sys,json;print(any(t["id"]=="'"$GP"'" for t in json.load(sys.stdin)["teams"]))')" False
ARG="{\"team\":\"$GP\",\"note\":\"colada\"}"
chk "...and can't put ideas in it" \
  "$(mcptext "$B" dump_capture "$ARG" | grep -c 'no ves ningún equipo')" 1
ARG="{\"user\":\"$BID\",\"role\":\"member\"}"
chk ">>> nobody gets added to a personal team" \
  "$(curl -s -X POST "$API/api/teams/$GP/members" -H "Authorization: $GI" -H "$JS" -d "$ARG" | j "['message']" | grep -c 'invita a la persona a un PROYECTO')" 1

ARG="{\"team\":\"$GP\",\"note\":\"Reestructurar el área\"}"
GIDEA=$(mcptext "$GI" inbox_capture "$ARG" | j "['id']")
chk ">>> gina's ideas in her personal team: carol doesn't see them" \
  "$(mcptext "$C" dump_list '{}' | python3 -c 'import sys,json;print(any(x["id"]=="'"$GIDEA"'" for x in json.load(sys.stdin)))')" False
chk "...nor through the collection" "$(code "$API/api/collections/dump_items/records/$GIDEA" -H "Authorization: $C")" 404
CIDEA=$(mcptext "$C" dump_capture '{"note":"Idea de TI"}' | j "['id']")
ARG="{\"team\":\"$TI\"}"
chk ">>> a TI idea is seen by both TI leads" \
  "$(mcptext "$GI" inbox_list "$ARG" | python3 -c 'import sys,json;print(any(x["id"]=="'"$CIDEA"'" for x in json.load(sys.stdin)))')" True
ARG="{\"idea\":\"$CIDEA\",\"thread\":\"$GT\"}"
chk ">>> a TI idea doesn't become work in another team's project" \
  "$(mcptext "$GI" inbox_triage "$ARG" | grep -c 'de otro equipo')" 1
curl -s -o /dev/null -X DELETE "$API/api/collections/dump_items/records/$CIDEA" -H "Authorization: $C"

ARG="{\"team\":\"$GP\",\"name\":\"Rentabilidad del área\"}"
GOBJ=$(mcptext "$GI" objective_create "$ARG" | j "['id']")
chk ">>> objectives belong to the team: carol doesn't see gina's" \
  "$(mcptext "$C" objective_list '{}' | python3 -c 'import sys,json;print(any(o["id"]=="'"$GOBJ"'" for o in json.load(sys.stdin)["objectives"]))')" False
TIB=$(mcptext "$C" bubble_create '{"project":"alpha","name":"Módulo de TI"}' | j "['id']")
ARG="{\"bubble\":\"$TIB\",\"objective\":\"$GOBJ\"}"
chk ">>> a TI module doesn't hang from another team's objective" \
  "$(mcptext "$GI" bubble_update "$ARG" | grep -c 'del equipo de su proyecto')" 1
curl -s -o /dev/null -X DELETE "$API/api/collections/bubbles/records/$TIB" -H "Authorization: $C"

ARG="{\"thread\":\"$GT\",\"sequence\":10}"
chk ">>> each team orders its own sequence: carol doesn't touch gina's" \
  "$(mcptext "$C" sequence_set "$ARG" | grep -c 'not found')" 1
ARG="{\"thread\":\"$GT\",\"sequence\":10}"
chk "...gina does" "$(mcptext "$GI" sequence_set "$ARG" | j "['sequence']")" 10
ARG="{\"team\":\"$GP\"}"
chk ">>> and her team's sequence_next brings it" \
  "$(mcptext "$GI" sequence_next "$ARG" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["team"]["id"]=="'"$GP"'", d["now"]["threads"][0]["id"]=="'"$GT"'")')" "True True"
ARG="{\"team\":\"$TI\"}"
chk "...but not TI's line" \
  "$(mcptext "$GI" sequence_next "$ARG" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(any(t["id"]=="'"$GT"'" for s in (d.get("now"),d.get("then")) if s for t in s["threads"]))')" False
# Iterations, the flow view and thread templates: internal/apitest.

# Per-team features (features.go): whatever the team says; if it says nothing,
# the department. Only Code and the experimental ones are switched; Code is on
# in the department here. Whether gina's sessions list Code's tools follows it.
feat(){ curl -s -X POST "$API/api/teams/$2/features" -H "Authorization: $1" -H "$JS" -d "$3"; }
featc(){ code -X POST "$API/api/teams/$2/features" -H "Authorization: $1" -H "$JS" -d "$3"; }
hasrepo(){ mcp "$1" "tools/list" "{}" | grep -c '"repo_list"'; }
chk ">>> a team is born inheriting the department's features" \
  "$(curl -s "$API/api/teams" -H "Authorization: $GI" | python3 -c 'import sys,json;t=[x for x in json.load(sys.stdin)["teams"] if x["id"]=="'"$GP"'"][0];print(sorted(t["features"].items()))')" \
  "[('betting', ''), ('code', ''), ('dumper', ''), ('fury', ''), ('grillme', ''), ('watcher', '')]"
chk ">>> a member doesn't decide their team's features" "$(featc "$A" "$TI" '{"key":"code","value":"off"}')" 403
chk "...nor does a global lead decide those of someone else's personal team" "$(featc "$C" "$GP" '{"key":"code","value":"off"}')" 403
chk ">>> a view is not a team's switch" "$(featc "$GI" "$GP" '{"key":"sequence","value":"off"}')" 400
chk ">>> an odd value is rejected" "$(featc "$GI" "$GP" '{"key":"code","value":"maybe"}')" 400
chk ">>> gina turns off her team's Code" \
  "$(feat "$GI" "$GP" '{"key":"code","value":"off"}' | j "['features']['code']")" off
chk "...and GET /api/teams reports it" \
  "$(curl -s "$API/api/teams" -H "Authorization: $GI" | python3 -c 'import sys,json;print([x for x in json.load(sys.stdin)["teams"] if x["id"]=="'"$GP"'"][0]["features"]["code"])')" off
chk ">>> empty goes back to inheriting" \
  "$(feat "$GI" "$GP" '{"key":"code","value":""}' | j "['features']['code']")" ""
# The other way around: the department turns it off and a team wants it.
code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $C" -H "$JS" -d '{"code":false}' >/dev/null
chk ">>> with the department off, gina's sessions do not list Code's tools" "$(hasrepo "$GI")" 0
feat "$GI" "$GP" '{"key":"code","value":"on"}' >/dev/null
chk "...until her team turns it on for itself" "$(hasrepo "$GI")" 1
feat "$GI" "$GP" '{"key":"code","value":""}' >/dev/null
code -X PATCH "$API/api/collections/features/records/$FEAT" -H "Authorization: $C" -H "$JS" -d '{"code":true}' >/dev/null
chk ">>> nobody writes team_features through the records API" \
  "$(pcode team_features "$GI" "{\"team\":\"$GP\",\"code\":\"on\"}")" 403
chk ">>> a team's queue only brings its projects" \
  "$(curl -s "$API/api/queue?kind=threads&state=open&team=$TI" -H "Authorization: $GI" | python3 -c 'import sys,json;print(all(c["workspace"]!="'"$GWS"'" for c in json.load(sys.stdin)["items"]))')" True

chk ">>> a personal team's channel belongs only to its owner" \
  "$(code "$API/api/channels?team=$GP" -H "Authorization: $C")" 403
chk "...gina does see it" "$(code "$API/api/channels?team=$GP" -H "Authorization: $GI")" 200
chk ">>> a member doesn't connect their team's channel" "$(code "$API/api/channels?team=$TI" -H "Authorization: $A")" 403

# What the AI reads states its context, and doesn't assign to someone who can't see the work.
ARG="{\"thread\":\"$GT\"}"
chk ">>> thread_get states the thread's team" \
  "$(mcptext "$GI" thread_get "$ARG" | python3 -c 'import sys,json;t=json.load(sys.stdin)["team"];print(t["name"], t["personal"])')" "Personal · Gina True"
chk ">>> project_list states each project's team, with its name" \
  "$(mcptext "$GI" project_list '{}' | python3 -c 'import sys,json;print([p["team"]["name"] for p in json.load(sys.stdin) if p["id"]=="'"$GWS"'"][0])')" "Personal · Gina"
chk ">>> change_list states each change's team" \
  "$(mcptext "$GI" change_list '{}' | python3 -c 'import sys,json;print([c["team"] for c in json.load(sys.stdin) if c.get("thread")=="'"$GT"'"][0])')" "Personal · Gina"
ARG="{\"project\":\"$GWS\"}"
chk ">>> people_list(project): only those who see the project" \
  "$(mcptext "$GI" people_list "$ARG" | python3 -c 'import sys,json;ids={p["id"] for p in json.load(sys.stdin)};print("'"$GINA"'" in ids, "'"$BID"'" in ids, "'"$CID"'" in ids, "'"$AID"'" in ids)')" "True True False False"
ARG="{\"team\":\"$TI\"}"
chk ">>> people_list(team): those in the team" \
  "$(mcptext "$C" people_list "$ARG" | python3 -c 'import sys,json;print("'"$AID"'" in {p["id"] for p in json.load(sys.stdin)})')" True
# Assigning is inviting: whoever doesn't see the project joins it, if the assigner
# can invite (lead of the project or of its team).
ARG="{\"thread\":\"$GT\",\"assignees\":[\"$BID\"]}"
chk ">>> assigning someone who already sees the project (bob, invited); the response states the team" \
  "$(mcptext "$GI" thread_update "$ARG" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["team"]["name"])')" "Personal · Gina"
ARG="{\"thread\":\"$GT\",\"assignees\":[\"$BID\",\"$AID\"]}"
chk ">>> a member (bob) doesn't add anyone by assigning them" \
  "$(mcptext "$B" thread_update "$ARG" | grep -c 'pídele que lo invite')" 1
chk "...and alice still doesn't see the project" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $A")" 404
chk ">>> gina (lead) assigns alice: she's invited to the project" \
  "$(mcptext "$GI" thread_update "$ARG" | python3 -c 'import sys,json;print(len(json.load(sys.stdin).get("team",{})) > 0)')" True
chk "...and alice now sees it" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $A")" 200
chk "...but not gina's personal team" \
  "$(curl -s "$API/api/teams" -H "Authorization: $A" | python3 -c 'import sys,json;print(any(t["id"]=="'"$GP"'" for t in json.load(sys.stdin)["teams"]))')" False
ARG="{\"project\":\"$GWS\",\"name\":\"Módulo de dirección\"}"
GB=$(mcptext "$GI" bubble_create "$ARG")
GBID=$(echo "$GB" | j "['id']")
chk ">>> bubble_create states the module's team" "$(echo "$GB" | j "['team']['name']")" "Personal · Gina"
ARG="{\"bubble\":\"$GBID\",\"owners\":[\"$CID\"]}"
chk ">>> making someone owner of a module also invites (carol, the other global lead)" \
  "$(mcptext "$GI" bubble_update "$ARG" | j "['team']['personal']")" True
chk "...carol sees THAT project" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $C")" 200
chk "...and nothing else of the personal team" \
  "$(curl -s "$API/api/teams" -H "Authorization: $C" | python3 -c 'import sys,json;print(any(t["id"]=="'"$GP"'" for t in json.load(sys.stdin)["teams"]))')" False
# Through the REST API (the UI, also from «All») the same holds.
ARG="{\"owners\":[\"$GINA\",\"$HANK\"]}"
chk ">>> via REST, a member doesn't invite by assigning" \
  "$(code -X PATCH "$API/api/collections/bubbles/records/$GBID" -H "Authorization: $A" -H "$JS" -d "$ARG")" 400
chk "...and hank still doesn't see it" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $HK")" 404
chk ">>> via REST, the project lead does: hank is invited" \
  "$(code -X PATCH "$API/api/collections/bubbles/records/$GBID" -H "Authorization: $GI" -H "$JS" -d "$ARG")" 200
chk "...and sees it" "$(code "$API/api/collections/workspaces/records/$GWS" -H "Authorization: $HK")" 200
OPS=$(curl -s -X POST "$API/api/teams" -H "Authorization: $C" -H "$JS" -d '{"name":"Operaciones"}' | j "['id']")
chk ">>> a global lead creates a shared team" "$([ -n "$OPS" ] && echo si || echo no)" si
chk "...a member doesn't" "$(code -X POST "$API/api/teams" -H "Authorization: $A" -H "$JS" -d '{"name":"Mío"}')" 403
chk "...and the other global lead sees it" \
  "$(curl -s "$API/api/teams" -H "Authorization: $GI" | python3 -c 'import sys,json;print(any(t["id"]=="'"$OPS"'" for t in json.load(sys.stdin)["teams"]))')" True
ARG="{\"user\":\"$AID\",\"role\":\"lead\"}"
chk ">>> carol makes alice lead of Operaciones" \
  "$(curl -s -X POST "$API/api/teams/$OPS/members" -H "Authorization: $C" -H "$JS" -d "$ARG" | python3 -c 'import sys,json;print([m["role"] for m in json.load(sys.stdin)["members"] if m["user"]=="'"$AID"'"][0])')" lead
ARG="{\"name\":\"Almacén\",\"team\":\"Operaciones\"}"
OWS=$(mcptext "$A" project_create "$ARG" | j "['id']")
chk "...and alice creates a project there, by team name" \
  "$(curl -s "$API/api/collections/workspaces/records/$OWS" -H "Authorization: $C" | j "['team']")" "$OPS"
# E1: the server derives a thread's team from its project's.
ARG="{\"workspace\":\"$OWS\",\"name\":\"Inventario\",\"team\":\"$GP\"}"
OTH=$(post threads "$A" "$ARG" | j "['id']")
chk ">>> a thread belongs to its project's team, even if the client says otherwise" \
  "$(curl -s "$API/api/collections/threads/records/$OTH" -H "Authorization: $SU" | j "['team']")" "$OPS"
ARG="{\"project\":\"$OWS\",\"name\":\"Conteo\"}"
OTM=$(mcptext "$A" thread_create "$ARG" | j "['id']")
chk "...also the one created through MCP" \
  "$(curl -s "$API/api/collections/threads/records/$OTM" -H "Authorization: $SU" | j "['team']")" "$OPS"
ARG="{\"team\":\"$GP\"}"
curl -s -o /dev/null -X PATCH "$API/api/collections/threads/records/$OTH" -H "Authorization: $A" -H "$JS" -d "$ARG"
chk "...and it can't be changed by hand" \
  "$(curl -s "$API/api/collections/threads/records/$OTH" -H "Authorization: $SU" | j "['team']")" "$OPS"
ARG="{\"team\":\"$TI\"}"
chk ">>> alice doesn't move the project to TI: she isn't a global lead" \
  "$(code -X PATCH "$API/api/collections/workspaces/records/$OWS" -H "Authorization: $A" -H "$JS" -d "$ARG")" 403
ARG="{\"team\":\"$GP\"}"
chk ">>> carol doesn't move it to gina's personal team" \
  "$(code -X PATCH "$API/api/collections/workspaces/records/$OWS" -H "Authorization: $C" -H "$JS" -d "$ARG")" 403
ARG="{\"team\":\"$TI\"}"
chk ">>> carol does move it to TI: she leads both" \
  "$(curl -s -X PATCH "$API/api/collections/workspaces/records/$OWS" -H "Authorization: $C" -H "$JS" -d "$ARG" | j "['team']")" "$TI"
chk "...and its threads go with it" \
  "$(sucount threads "workspace = '$OWS' && team = '$TI'")/$(sucount threads "workspace = '$OWS' && team != '$TI'")" "2/0"
chk ">>> no thread with a project is without a team" "$(sucount threads "workspace != '' && team = ''")" 0
chk ">>> a team with projects can't be deleted" \
  "$(code -X DELETE "$API/api/teams/$GP" -H "Authorization: $GI")" 400
chk ">>> an empty one can" "$(code -X DELETE "$API/api/teams/$OPS" -H "Authorization: $C")" 204
chk ">>> team_list: the teams and the role in each" \
  "$(mcptext "$GI" team_list '{}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(sorted((t["name"],t["role"],t["personal"]) for t in d["teams"]))')" "[('Personal · Gina', 'lead', True), ('TI', 'lead', False)]"

# ------------------------------------------------ no contexts ----
# Removed (Oct 20): the blobs view groups by the frontmatter tags.
echo
chk ">>> there's no contexts collection anymore" "$(code "$API/api/collections/contexts/records" -H "Authorization: $SU")" 404
chk "...nor a context field on the board" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $C" | python3 -c 'import sys,json;print(any("context" in b for b in json.load(sys.stdin)["bubbles"]))')" False

# ------------------------------------------------ frontmatter tags ----
# The source is the thread's document; `threads.tags` is an index the server
# writes. Changing only the tags classifies: it neither warms nor gives pulse.
TG=$(mcptext "$C" thread_create '{"project":"alpha","name":"Con tags"}' | j "['id']")
H=$(hashof "$(mcptext "$C" document_read "{\"thread\":\"$TG\"}")")
ARG=$(python3 -c 'import json,sys;print(json.dumps({"thread":sys.argv[1],"base":sys.argv[2],"content":"---\ntags: [Pagos, \"#cliente/ACME\", pagos]\n---\n# Plan\n\n- [ ] cobrar\n"}))' "$TG" "$H")
mcptext "$C" document_replace "$ARG" >/dev/null
chk ">>> tags come from the frontmatter, normalized and deduplicated" \
  "$(mcptext "$C" thread_get "{\"thread\":\"$TG\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["tags"])')" "['pagos', 'cliente/acme']"
chk "...and the board brings them" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $C" | python3 -c 'import sys,json;print([t.get("tags") for t in json.load(sys.stdin)["threads"] if t["id"]=="'"$TG"'"][0])')" "['pagos', 'cliente/acme']"
chk "...the frontmatter isn't rendered" \
  "$(curl -s "$API/api/threads/$TG/document" -H "Authorization: $C" | python3 -c 'import sys,json;h=json.load(sys.stdin)["html"];print("tags:" in h, "cobrar" in h)')" "False True"
EVW() { curl -s "$API/api/collections/thread_evidence/records/$TG" -H "Authorization: $SU" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["warm_count"], d["last_warm_at"], d["last_any_at"])'; }
BEFORE=$(EVW)
sleep 1
H=$(hashof "$(mcptext "$C" document_read "{\"thread\":\"$TG\"}")")
ARG=$(python3 -c 'import json,sys;print(json.dumps({"thread":sys.argv[1],"base":sys.argv[2],"content":"---\ntags: [infra]\n---\n# Plan\n\n- [ ] cobrar\n"}))' "$TG" "$H")
mcptext "$C" document_replace "$ARG" >/dev/null
chk ">>> changing only the tags is recorded as classification" \
  "$(EV "target='$TG'%20%26%26%20kind='document-classified'" "$SU" | j "['totalItems']")" 1
chk "...doesn't warm or count as pulse" "$(EVW)" "$BEFORE"
chk "...and the index follows the document" \
  "$(mcptext "$C" thread_get "{\"thread\":\"$TG\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["tags"])')" "['infra']"
H=$(hashof "$(mcptext "$C" document_read "{\"thread\":\"$TG\"}")")
ARG=$(python3 -c 'import json,sys;print(json.dumps({"thread":sys.argv[1],"base":sys.argv[2],"content":"---\ntags: [infra]\n---\n# Plan\n\n- [x] cobrar\n"}))' "$TG" "$H")
mcptext "$C" document_replace "$ARG" >/dev/null
chk ">>> changing the body is evidence, as always" \
  "$(EV "target='$TG'%20%26%26%20kind='document-changed'" "$SU" | j "['totalItems']")" 2
chk ">>> a client doesn't write the index" \
  "$(code -X PATCH "$API/api/collections/threads/records/$TG" -H "Authorization: $C" -H "$JS" -d '{"tags":["falso"]}')/$(mcptext "$C" thread_get "{\"thread\":\"$TG\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["tags"])')" "200/['infra']"
# What's written: Markdown words (without frontmatter) and files (pages plus
# cited images, deduplicated). A server index, like the tags.
WF() { curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $C" | python3 -c 'import sys,json;t=[t for t in json.load(sys.stdin)["threads"] if t["id"]=="'"$TG"'"][0];print(t.get("words",0), t.get("files",0))'; }
H=$(hashof "$(mcptext "$C" document_read "{\"thread\":\"$TG\"}")")
ARG=$(python3 -c 'import json,sys;print(json.dumps({"thread":sys.argv[1],"base":sys.argv[2],"content":"---\ntags: [infra]\n---\n# Plan\n\nuno dos tres\n\n![foto](assets/foto.png)\n"}))' "$TG" "$H")
mcptext "$C" document_replace "$ARG" >/dev/null
chk ">>> what's written is measured: words without frontmatter and cited images" "$(WF)" "6 1"
TGDIR=$(curl -s "$API/api/collections/threads/records/$TG" -H "Authorization: $SU" | j "['doc_path']" | sed 's/\.md$//')
ARG=$(python3 -c 'import json,sys;print(json.dumps({"project":"alpha","path":sys.argv[1]+"/notas.md","base":sys.argv[2],"content":"cuatro cinco ![otra](assets/foto.png) ![b](assets/b.png)\n"}))' "$TGDIR" "$E0")
mcptext "$C" document_replace "$ARG" >/dev/null
chk "...a page adds its text, itself and what it cites, without repeats" "$(WF)" "10 3"
ARG=$(python3 -c 'import json,sys;print(json.dumps({"project":"alpha","path":sys.argv[1]+"/notas.md"}))' "$TGDIR")
mcptext "$C" document_delete "$ARG" >/dev/null
chk "...and deleting it subtracts it" "$(WF)" "6 1"
chk ">>> a client doesn't write the written count" \
  "$(code -X PATCH "$API/api/collections/threads/records/$TG" -H "Authorization: $C" -H "$JS" -d '{"doc_words":999,"doc_files":9}')/$(WF)" "200/6 1"
curl -s -X DELETE "$API/api/collections/threads/records/$TG" -H "Authorization: $C" >/dev/null

# The graph's edges: declared relations, with both ends visible and
# in the same team.
LA=$(mcptext "$C" thread_create '{"project":"alpha","name":"Antes"}' | j "['id']")
LB=$(mcptext "$C" thread_create '{"project":"alpha","name":"Después"}' | j "['id']")
ARG="{\"thread\":\"$LB\",\"related\":\"$LA\",\"type\":\"blocked_by\"}"
mcptext "$C" thread_relate "$ARG" >/dev/null
chk ">>> the board brings the dependency, from what goes first to what waits" \
  "$(curl -s "$API/api/workspaces/$ALPHA/board" -H "Authorization: $C" | python3 -c 'import sys,json;print(any((l["from"]=="'"$LA"'" and l["to"]=="'"$LB"'" and l["kind"]=="dependency") for l in json.load(sys.stdin)["links"]))')" True
chk "...and the everything board too" \
  "$(curl -s "$API/api/board" -H "Authorization: $C" | python3 -c 'import sys,json;print(sum(1 for l in json.load(sys.stdin)["links"] if l["from"]=="'"$LA"'" and l["to"]=="'"$LB"'"))')" 1
post thread_relations "$GI" "{\"thread\":\"$GT\",\"type\":\"relates_to\",\"related\":\"$LA\"}" >/dev/null
chk ">>> a relation between teams isn't an edge, not even for someone who sees both" \
  "$(curl -s "$API/api/board" -H "Authorization: $GI" | python3 -c 'import sys,json;print(any("'"$GT"'" in (l["from"],l["to"]) for l in json.load(sys.stdin)["links"]))')" False
chk "...and someone who doesn't see one end doesn't get its id" \
  "$(curl -s "$API/api/board" -H "Authorization: $C" | python3 -c 'import sys,json;print("'"$GT"'" in json.dumps(json.load(sys.stdin)["links"]))')" False
chk ">>> on a member's read board, only edges between their own things" \
  "$(curl -s "$API/api/planner/read" -H "Authorization: $B" | python3 -c 'import sys,json;b=json.load(sys.stdin)["board"];ids={t["id"] for t in b["threads"]};print(all(l["from"] in ids and l["to"] in ids for l in b["links"]))')" True

chk ">>> the superuser DOES see the board (it skips the rules everywhere or nowhere)" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$API/api/workspaces/$ALPHA/board" -H "Authorization: $SU")" 200
chk ">>> and a thread's document" \
  "$(curl -s -o /dev/null -w '%{http_code}' "$GETDOC" -H "Authorization: $SU")" 200
SUH=$(getdoc "$SU" | j "['hash']")
BODY="{\"base\":\"$SUH\",\"content\":\"escrito por nadie\"}"
CODE=$(patchdoc "$SU" "$BODY")
chk ">>> but does NOT write: there's nobody to attribute the write to" "$CODE" 400
chk "...and says so, instead of a mysterious 404" \
  "$(python3 -c 'import json;print("si" if "attributed to a person" in json.load(open("/tmp/bubble-put.json"))["message"] else "no")')" si
chk "the content stayed intact" "$(getdoc "$A" | j "['content']" | head -c 5)" "# Uno"

# the same person can have both accounts, with the same email
chk ">>> the same email exists in users and in _superusers at once" \
  "$(pcode users "$SU" '{"email":"root@bubble.test","password":"passwordpass","passwordConfirm":"passwordpass","role":"member","verified":true}')" 200
chk "...and authenticates as a person" \
  "$(curl -s -X POST "$API/api/collections/users/auth-with-password" -H "$JS" \
     -d '{"identity":"root@bubble.test","password":"passwordpass"}' | j "['record']['email']")" "root@bubble.test"
chk "...while still authenticating as superuser" \
  "$(curl -s -X POST "$API/api/collections/_superusers/auth-with-password" -H "$JS" \
     -d '{"identity":"root@bubble.test","password":"rootrootroot"}' | j "['record']['email']")" "root@bubble.test"

# ------------------- integrations and webhooks (cuby.work) --------------------
#
# Another system leaves work here with a normal agent token, idempotently,
# and learns through a signed webhook when it finished.
ITOK=$(curl -s -X POST "$API/api/tokens" -H "Authorization: $C" -H "$JS" -d '{"name":"cuby.work","days":0}' | j "['token']")
IA="Bearer $ITOK"
iidea(){ curl -s -X POST "$API/api/integrations/ideas" -H "Authorization: $1" -H "$JS" -d "$2"; }
iwork(){ curl -s -X POST "$API/api/integrations/work" -H "Authorization: $1" -H "$JS" -d "$2"; }
chk ">>> an integration gets in with its account's agent token" \
  "$(code -X POST "$API/api/integrations/ideas" -H "Authorization: $IA" -H "$JS" -d '{"source":"cuby","ref":"task:1","note":"Probar la impresora USB","from":"Ana (almacén)"}')" 201
chk "...repeating it doesn't create another: the same idea" \
  "$(iidea "$IA" '{"source":"cuby","ref":"task:1","note":"Probar la impresora USB del almacén","from":"Ana (almacén)"}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["created"],d["idea"]["source"],d["idea"]["from"])')" "False cuby Ana (almacén)"
chk "...and it's signed by the integration's account" \
  "$(list dump_items "$C" | python3 -c 'import sys,json;r=[i for i in json.load(sys.stdin)["items"] if i["source_ref"]=="task:1"];print(len(r), r[0]["captured_by"]=="'"$CID"'")')" "1 True"
chk ">>> the agent token does NOT open the rest of the REST API" \
  "$(code "$API/api/workspaces/$ALPHA/board" -H "Authorization: $IA")" 401
chk ">>> a source with an odd name is rejected" \
  "$(code -X POST "$API/api/integrations/ideas" -H "Authorization: $IA" -H "$JS" -d '{"source":"Cuby Work!","ref":"x","note":"n"}')" 400
WORK='{"source":"cuby","ref":"task:1","idea":"task:1","project":{"ref":"area:almacen","name":"Almacén (cuby)","slug":"cuby-almacen"},"bubble":{"ref":"spec:7","name":"Impresión en almacén","outcome":"Las etiquetas salen solas"},"thread":{"name":"Probar la impresora USB","body":"# Probar la impresora USB\n\n- [x] Conectarla\n- [ ] Imprimir una etiqueta\n","assignees":["alice@bubble.test","nadie@bubble.test"]}}'
W1=$(iwork "$IA" "$WORK")
ITH=$(echo "$W1" | j "['thread']['id']")
chk ">>> a formal task ensures project, bubble and thread" \
  "$(echo "$W1" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["project"]["created"],d["project"]["slug"],d["bubble"]["created"],d["thread"]["created"],"/w/cuby-almacen/t/" in d["thread"]["url"])')" "True cuby-almacen True True True"
chk "...says which emails belong to nobody here" "$(echo "$W1" | j "['unknown'][0]")" "nadie@bubble.test"
chk "...the idea ends up pointing at its thread" \
  "$(list dump_items "$C" | python3 -c 'import sys,json;print([i["thread"] for i in json.load(sys.stdin)["items"] if i["source_ref"]=="task:1"][0]=="'"$ITH"'")')" True
chk "...the initial document is written" \
  "$(mcptext "$A" document_read "{\"thread\":\"$ITH\"}" | grep -c 'Imprimir una etiqueta')" 1
chk "...and alice, assigned, sees the thread" "$(code "$API/api/threads/$ITH/document" -H "Authorization: $A")" 200
chk ">>> repeating it duplicates nothing" \
  "$(iwork "$IA" "$WORK" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["project"]["created"],d["bubble"]["created"],d["thread"]["created"],d["thread"]["id"]=="'"$ITH"'")')" "False False False True"
chk "...and a member who doesn't see that project doesn't write in it" \
  "$(code -X POST "$API/api/integrations/work" -H "Authorization: $B" -H "$JS" -d '{"source":"cuby","ref":"task:9","project":{"ref":"area:almacen"},"thread":{"name":"x"}}')" 404

HOOK2PORT=$((PORT + 9)); HOOK2LOG=$(mktemp)
chk ">>> webhooks belong to the global lead" "$(code "$API/api/webhooks" -H "Authorization: $A")" 403
WH=$(curl -s -X POST "$API/api/webhooks" -H "Authorization: $C" -H "$JS" \
  -d "{\"name\":\"cuby.work\",\"url\":\"http://127.0.0.1:$HOOK2PORT/bubble\",\"events\":[\"thread.completed\"],\"skip_actor\":\"carol@bubble.test\"}")
WHID=$(echo "$WH" | j "['id']"); WHSECRET=$(echo "$WH" | j "['secret']")
chk ">>> on creation, the secret comes out once" "${WHSECRET:0:4}" "bfs_"
chk "...and never comes out again" "$(curl -s "$API/api/webhooks" -H "Authorization: $C" | python3 -c 'import sys,json;w=json.load(sys.stdin)["webhooks"][0];print("secret" in w, w["has_secret"], w["skip_actor"])')" "False True carol@bubble.test"
chk ">>> an event that doesn't exist is rejected" \
  "$(code -X POST "$API/api/webhooks/$WHID" -H "Authorization: $C" -H "$JS" -d '{"events":["thread.exploded"]}')" 400
BUBBLE_WEBHOOK_SECRET="$WHSECRET" python3 scripts/lab/webhook_receiver.py "$HOOK2PORT" --log "$HOOK2LOG" >/dev/null 2>&1 &
HOOK2PID=$!; sleep 0.6
chk ">>> the ping arrives signed" "$(curl -s -X POST "$API/api/webhooks/$WHID/test" -H "Authorization: $C" -H "$JS" -d '{}' | j "['ok']")" True
code -X POST "$API/api/threads/$ITH/complete" -H "Authorization: $A" >/dev/null
sleep 4
hook2(){ python3 -c 'import sys,json
rows=[json.loads(l) for l in open(sys.argv[1]) if l.strip()]
m=[r for r in rows if r["event"]=="thread.completed" and r["body"].get("thread",{}).get("id")==sys.argv[2]]
if not m: print("nada"); sys.exit()
r=m[-1]; b=r["body"]; t=b["thread"]
print(r["valid"], len(m), t["refs"][0]["source"]+":"+t["refs"][0]["ref"], t["checks"]["done"], t["checks"]["total"], b["actor"]["email"], "Probar la impresora" in t["summary"])' "$HOOK2LOG" "$1"; }
chk ">>> completing the thread notifies, signed, with its cuby ref" "$(hook2 "$ITH")" "True 1 cuby:task:1 1 2 alice@bubble.test True"
W2=$(iwork "$IA" '{"source":"cuby","ref":"task:2","project":{"ref":"area:almacen"},"thread":{"name":"Otra cosa"}}')
ITH2=$(echo "$W2" | j "['thread']['id']")
code -X POST "$API/api/threads/$ITH2/complete" -H "Authorization: $C" >/dev/null
sleep 3
chk ">>> what the integration's account completes isn't sent back to it" "$(hook2 "$ITH2")" "nada"
kill "$HOOK2PID" 2>/dev/null
W3=$(iwork "$IA" '{"source":"cuby","ref":"task:3","project":{"ref":"area:almacen"},"thread":{"name":"Una más","assignees":["alice@bubble.test"]}}')
ITH3=$(echo "$W3" | j "['thread']['id']")
code -X POST "$API/api/threads/$ITH3/complete" -H "Authorization: $A" >/dev/null
sleep 3
chk ">>> with the receiver down, the notice stays pending for retry" \
  "$(curl -s "$API/api/webhooks" -H "Authorization: $C" | python3 -c 'import sys,json;w=json.load(sys.stdin)["webhooks"][0];print(w["pending"], "sin respuesta" in w["last_status"])')" "1 True"
rm -f "$HOOK2LOG"
chk ">>> deleting the webhook takes its queue with it" "$(code -X DELETE "$API/api/webhooks/$WHID" -H "Authorization: $C")" 204

# ------------------------------ Grill Me --------------------------------------
#
# An AI that runs ON the server, through an OpenAI-compatible proxy (a fake
# one here: scripts/lab/ai_proxy_fake.py). It reads with the MCP read tools
# AS the person, leaves a proposal in boxes, and only the person creates it.
AIPORT=$((PORT + 3)); AILOG=${TMPDIR:-/tmp}/bubble-ai-$PORT.jsonl; rm -f "$AILOG"
PYTHONDONTWRITEBYTECODE=1 python3 scripts/lab/ai_proxy_fake.py "$AIPORT" --log "$AILOG" >/dev/null 2>&1 &
AIPID=$!; sleep 0.6
gm(){ curl -s "$@" -H "$JS"; }
chk "unconfigured, the AI says it isn't there" "$(gm "$API/api/ai/config" -H "Authorization: $A" | j "['configured']")" False
chk ">>> only the global lead configures the AI" \
  "$(code -X POST "$API/api/ai/config" -H "Authorization: $A" -H "$JS" -d '{"base_url":"http://x","api_key":"k","model":"m"}')" 403
chk ">>> the team must opt in before the API opens a session" \
  "$(code -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -H "$JS" -d "{\"team\":\"$TI\",\"text\":\"hola\"}")" 403
chk "a lead enables Grill Me for the team" "$(featc "$C" "$TI" '{"key":"grillme","value":"on"}')" 200
chk "...and without AI no session opens" \
  "$(code -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -H "$JS" -d "{\"team\":\"$TI\",\"text\":\"hola\"}")" 400
chk "testing with a bad key gives the proxy's phrase" \
  "$(gm -X POST "$API/api/ai/test" -H "Authorization: $C" -d "{\"base_url\":\"http://127.0.0.1:$AIPORT/v1\",\"api_key\":\"mala\"}" | python3 -c 'import sys,json;print("invalid api key" in json.load(sys.stdin)["message"])')" True
chk "testing lists the proxy's models" \
  "$(gm -X POST "$API/api/ai/test" -H "Authorization: $C" -d "{\"base_url\":\"http://127.0.0.1:$AIPORT/v1\",\"api_key\":\"test-key\"}" | j "['models']")" "['another-model', 'fake-model']"
CFG=$(gm -X POST "$API/api/ai/config" -H "Authorization: $C" -d "{\"base_url\":\"http://127.0.0.1:$AIPORT/v1/\",\"api_key\":\"test-key\",\"model\":\"fake-model\"}")
chk ">>> the key doesn't come back: only its last four" "$(echo "$CFG" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["configured"], d["key_hint"], "api_key" in d, "test-key" in json.dumps(d))')" "True ••••-key False False"
chk "...saving without a key keeps the existing one" \
  "$(gm -X POST "$API/api/ai/config" -H "Authorization: $C" -d '{"model":"fake-model","api_key":""}' | j "['key_hint']")" "••••-key"
chk ">>> the AI row can't be read through the records API" \
  "$(code "$API/api/collections/ai_config/records" -H "Authorization: $C")" 403
chk "...and someone who isn't a global lead only knows whether there's AI and which" \
  "$(gm "$API/api/ai/config" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["configured"], d["model"], "base_url" in d, "key_hint" in d)')" "True fake-model False False"

gmwait(){ for _ in $(seq 1 60); do st=$(gm "$API/api/grillme/sessions/$1" -H "Authorization: $2" | j "['session']['status']"); [ "$st" != "thinking" ] && break; sleep 0.25; done; echo "$st"; }
GEV0=$(list events "$C" | j "['totalItems']")
GS=$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"mode\":\"plan\",\"text\":\"Quiero planear la infra de la IA\\n\\ncon detalle\"}")
GSID=$(echo "$GS" | j "['id']")
chk "opening a session titles it with the first line" "$(echo "$GS" | j "['title']")" "Quiero planear la infra de la IA"
chk "the turn ends" "$(gmwait "$GSID" "$A")" idle
gmtitle(){ for _ in $(seq 1 40); do t=$(gm "$API/api/grillme/sessions/$1" -H "Authorization: $2" | j "['session']['title']"); [ "$t" != "$3" ] && break; sleep 0.25; done; echo "$t"; }
chk "after its first answer the AI names the chat" "$(gmtitle "$GSID" "$A" "Quiero planear la infra de la IA")" "Plan: Quiero planear la"
GD=$(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A")
chk "the conversation follows the model's order" \
  "$(echo "$GD" | python3 -c 'import sys,json;print(" ".join(m["role"] for m in json.load(sys.stdin)["messages"]))')" "user assistant tool assistant tool assistant"
chk ">>> the AI reads AS the person: sees alpha and not beta" \
  "$(echo "$GD" | python3 -c 'import sys,json;t=json.load(sys.stdin)["messages"][-1]["content"];s=t[4:].split(",");print("alpha" in s, "beta" in s)')" "True False"
chk ">>> the inner AI is only offered reads" \
  "$(python3 -c 'import sys,json
rows=[json.loads(l) for l in open(sys.argv[1])]
t=set(rows[0]["tools"])
print("project_board" in t, "plan_propose" in t, any(x in t for x in ["thread_create","document_replace","project_create","sequence_set","dump_delete","inbox_delete","artifact_wait"]))' "$AILOG")" "True True False"
chk "the prompt states the team and the person" \
  "$(python3 -c 'import sys,json;s=json.loads(open(sys.argv[1]).readline())["system"];print("Alice" in s, sys.argv[2] in s)' "$AILOG" "$TI")" "True True"
chk "what a tool read isn't sent to the screen" "$(echo "$GD" | python3 -c 'import sys,json;print(all(m["content"]=="" for m in json.load(sys.stdin)["messages"] if m["role"]=="tool"))')" True
chk "the proposal stays in the session, with the names of what already exists" \
  "$(echo "$GD" | python3 -c 'import sys,json;d=json.load(sys.stdin);b=d["board"]["boxes"][0];print(len(d["board"]["boxes"]), b["items"][0]["title"], d["names"][b["project"]["id"]], "<strong>infra</strong>" in d["summary_html"])')" \
  "1 Montar el proxy de IA $(curl -s "$API/api/collections/workspaces/records/$ALPHA" -H "Authorization: $A" | j "['name']") True"
chk "the person corrects the proposal's summary by hand" \
  "$(gm -X PUT "$API/api/grillme/sessions/$GSID/summary" -H "Authorization: $A" -d '{"markdown":"Primero **infra**; corregido a mano."}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print("corregido a mano" in d["summary"], "<strong>infra</strong>" in d["summary_html"])') $(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" | python3 -c 'import sys,json;b=json.load(sys.stdin)["board"];print(b["edited"], len(b["boxes"]))')" "True True True 1"
chk ">>> bob doesn't correct alice's proposal" "$(code -X PUT "$API/api/grillme/sessions/$GSID/summary" -H "Authorization: $B" -H "$JS" -d '{"markdown":"x"}')" 404
chk ">>> a conversation neither warms nor creates anything" \
  "$(list events "$C" | j "['totalItems']") $(curl -s -G "$API/api/collections/threads/records" --data-urlencode "filter=name='Montar el proxy de IA'" -H "Authorization: $A" | j "['totalItems']")" "$GEV0 0"
chk ">>> bob doesn't see alice's session" "$(code "$API/api/grillme/sessions/$GSID" -H "Authorization: $B")" 404
chk "...nor through the records API" "$(list grillme_sessions "$B" | j "['totalItems']")$(list grillme_messages "$B" | j "['totalItems']")" 00
chk "...nor the global lead: it's a private conversation" "$(list grillme_sessions "$C" | j "['totalItems']")" 0
chk "alice does read it live through the records API" "$(list grillme_messages "$A" | j "['totalItems']")" 6
chk ">>> nobody writes messages through the records API" \
  "$(pcode grillme_messages "$A" "{\"session\":\"$GSID\",\"role\":\"user\",\"content\":\"x\",\"n\":99}")" 403
chk "the history lists the session" "$(gm "$API/api/grillme/sessions?team=$TI" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(len(d["sessions"]), d["sessions"][0]["boxes"], d["configured"])')" "1 1 True"
chk "a person pins their chat, and unpins it" \
  "$(gm -X PATCH "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" -d '{"pinned":true}' | j "['pinned']") $(gm "$API/api/grillme/sessions?team=$TI" -H "Authorization: $A" | j "['sessions'][0]['pinned']") $(gm -X PATCH "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" -d '{"pinned":false}' | j "['pinned']")" "True True False"
chk ">>> bob doesn't pin alice's chat" "$(code -X PATCH "$API/api/grillme/sessions/$GSID" -H "Authorization: $B" -H "$JS" -d '{"pinned":true}')" 404

GB=$(gm -X POST "$API/api/grillme/sessions/$GSID/bubble" -H "Authorization: $A" -d '{}')
GTH=$(echo "$GB" | j "['threads']['infra-1']")
chk "bubbling creates the module and the thread in alpha" \
  "$(echo "$GB" | python3 -c 'import sys,json;l=json.load(sys.stdin)["log"];print(" ".join(x["kind"]+":"+x["did"] for x in l))')" "bubble:created thread:created sequence:skipped"
chk "...the thread is born with its document and its checkboxes" \
  "$(mcptext "$A" document_read "{\"thread\":\"$GTH\"}" | python3 -c 'import sys;t=sys.stdin.read();print("- [ ] paso uno" in t, "## Siguiente acción" in t)')" "True True"
chk "...in the new module, with its impact and urgency" \
  "$(curl -s "$API/api/collections/bubbles/records/$(echo "$GB" | j "['bubbles']['infra']")" -H "Authorization: $A" | python3 -c 'import sys,json;b=json.load(sys.stdin);print(b["name"], b["impact"], b["urgency"])')" "Infra de Grill Me high mid"
chk "...and doesn't order the sequence of a team it doesn't lead" \
  "$(echo "$GB" | python3 -c 'import sys,json;print([x["note"] for x in json.load(sys.stdin)["log"] if x["kind"]=="sequence"][0])')" "sólo un lead del equipo ordena su secuencia"
chk "...and the session links each card to its thread" \
  "$(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" | python3 -c 'import sys,json;l=json.load(sys.stdin)["links"];print(l["infra-1"].startswith("/w/alpha/t/"))')" True
chk "bubbling again duplicates nothing" \
  "$(gm -X POST "$API/api/grillme/sessions/$GSID/bubble" -H "Authorization: $A" -d '{}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(len(d["log"]), d["threads"]["infra-1"]=="'"$GTH"'")')" "1 True"
chk ">>> bob doesn't bubble alice's session" "$(code -X POST "$API/api/grillme/sessions/$GSID/bubble" -H "Authorization: $B" -H "$JS" -d '{}')" 404

code -X POST "$API/api/grillme/sessions/$GSID/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"hazme una pregunta"}' >/dev/null
chk "ask_user ends the turn: it's the person's move" "$(gmwait "$GSID" "$A")" idle
chk "...with the round of questions as the last call" \
  "$(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" | python3 -c 'import sys,json;m=json.load(sys.stdin)["messages"];a=[x for x in m if x["role"]=="assistant"][-1];print(m[-1]["role"], a["data"]["tool_calls"][0]["function"]["name"])')" "tool ask_user"
chk "...and each question's body arrives rendered, so it can carry diagrams" \
  "$(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" | python3 -c 'import sys,json;m=json.load(sys.stdin)["messages"];a=[x for x in m if x["role"]=="assistant"][-1];q=a["data"].get("q_html",{});print(q.get("Q1","").startswith("<p>Infra desbloquea"), "Q2" in q)')" "True False"
chk ">>> for_you says the round waits on alice" \
  "$(curl -s "$API/api/for-you" -H "Authorization: $A" | python3 -c 'import sys,json
d=[x for x in json.load(sys.stdin) if x["id"]=="'$GSID'"]
print(d[0]["kind"], d[0]["unanswered"], d[0]["from"], d[0]["url"].endswith("/chats/'$GSID'"))')" "grillme 2 None True"
chk "...and on nobody else" "$(curl -s "$API/api/for-you" -H "Authorization: $B" | grep -c "$GSID")" 0
chk "...and the prompt asks it to draw with mermaid" \
  "$(tail -1 "$AILOG" | python3 -c 'import sys,json;d=json.load(sys.stdin);print("sequenceDiagram" in d["system"], "Muestra un diagrama cuando ayude" in d["system"])')" "True True"

# ---- a new project, with its README ----
GN=$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"mode\":\"plan\",\"text\":\"quiero un proyecto nuevo de comandas\"}" | j "['id']")
gmwait "$GN" "$A" >/dev/null
chk "the plan can propose a new project, with its README rendered" \
  "$(gm "$API/api/grillme/sessions/$GN" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);b=d["board"];print(b["projects"][0]["name"], b["boxes"][0]["project"]["key"], "<h2" in d["readme_html"]["comandas"])')" "Comandas de prueba comandas True"
chk "...and its README is corrected by hand before creating it" \
  "$(gm -X PUT "$API/api/grillme/sessions/$GN/projects/comandas/readme" -H "Authorization: $A" -d '{"markdown":"# Comandas de prueba\n\nCorregido a mano."}' | python3 -c 'import sys,json;print("Corregido a mano." in json.load(sys.stdin)["readme_html"])') $(gm "$API/api/grillme/sessions/$GN" -H "Authorization: $A" | python3 -c 'import sys,json;print(json.load(sys.stdin)["board"]["projects"][0]["edited"])')" "True True"
chk ">>> a project that isn't in the proposal can't be corrected" \
  "$(code -X PUT "$API/api/grillme/sessions/$GN/projects/otro/readme" -H "Authorization: $A" -H "$JS" -d '{"markdown":"x"}')" 404
chk ">>> nor does bob correct alice's README" \
  "$(code -X PUT "$API/api/grillme/sessions/$GN/projects/comandas/readme" -H "Authorization: $B" -H "$JS" -d '{"markdown":"x"}')" 404
GNB=$(gm -X POST "$API/api/grillme/sessions/$GN/bubble" -H "Authorization: $A" -d '{}')
GNW=$(echo "$GNB" | j "['new_projects']['comandas']")
chk "bubbling creates the project, writes its README and the box goes in it" \
  "$(echo "$GNB" | python3 -c 'import sys,json;l=json.load(sys.stdin)["log"];print(" ".join(x["kind"]+":"+x["did"] for x in l))')" "project:created readme:written bubble:created thread:created"
chk "...with the corrected README, and whoever creates it is its lead" \
  "$(mcptext "$A" document_read "{\"project\":\"$GNW\",\"path\":\"README.md\"}" | python3 -c 'import sys;print("Corregido a mano." in sys.stdin.read())') $(curl -s -G "$API/api/collections/memberships/records" --data-urlencode "filter=workspace='$GNW'" -H "Authorization: $A" | python3 -c 'import sys,json;print([m["role"] for m in json.load(sys.stdin)["items"]])')" "True ['lead']"
chk "...and the new module is in that project" \
  "$(curl -s "$API/api/collections/bubbles/records/$(echo "$GNB" | j "['bubbles']['cap']")" -H "Authorization: $A" | j "['workspace']")" "$GNW"
chk "bubbling again doesn't create another project or rewrite the README" \
  "$(gm -X POST "$API/api/grillme/sessions/$GN/bubble" -H "Authorization: $A" -d '{}' | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["new_projects"]["comandas"]=="'"$GNW"'", [x["kind"] for x in (d["log"] or []) if x["did"]=="created" or x["did"]=="written"])')" "True []"
chk ">>> a README already created can't be corrected from the session" \
  "$(code -X PUT "$API/api/grillme/sessions/$GN/projects/comandas/readme" -H "Authorization: $A" -H "$JS" -d '{"markdown":"x"}')" 409
chk "a comment can be on a new project's README" \
  "$(code -X POST "$API/api/grillme/sessions/$GN/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"","comments":[{"on":"readme:comandas","quote":"Corregido","note":"di más"}]}')" 202
gmwait "$GN" "$A" >/dev/null
code -X POST "$API/api/grillme/sessions/$GN/messages" -H "Authorization: $A" -H "$JS" \
  -d '{"text":"","comments":[{"on":"map","quote":"«Pantalla de captura» (hilo cap-1, área «Captura»)","note":"va antes"},{"on":"map","quote":"","note":"falta cocina"}]}' >/dev/null
gmwait "$GN" "$A" >/dev/null
chk "a comment on a map thread, or the whole map, reaches the AI" \
  "$(tail -1 "$AILOG" | python3 -c 'import sys,json;t=json.load(sys.stdin)["user_text"];print("el mapa de tu propuesta" in t, "> «Pantalla de captura» (hilo cap-1" in t, "En general:\nComentario: falta cocina" in t)')" "True True True"

# ---- the project's specification, in the wiki ----
GW=$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"mode\":\"plan\",\"text\":\"especificacion $ALPHA\"}" | j "['id']")
gmwait "$GW" "$A" >/dev/null
chk "the plan can propose only the specification, as a wiki page" \
  "$(gm "$API/api/grillme/sessions/$GW" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);x=d["board"]["docs"][0];print(x["path"], len(d["board"]["boxes"] or []), "<h2" in d["doc_html"]["spec"])')" "docs/especificacion-grill.md 0 True"
chk "...which is corrected by hand before writing it" \
  "$(gm -X PUT "$API/api/grillme/sessions/$GW/docs/spec" -H "Authorization: $A" -d '{"markdown":"# Especificación de prueba\n\nCorregida a mano."}' | python3 -c 'import sys,json;print("Corregida a mano." in json.load(sys.stdin)["html"])')" True
chk ">>> nor empty" "$(code -X PUT "$API/api/grillme/sessions/$GW/docs/spec" -H "Authorization: $A" -H "$JS" -d '{"markdown":"  "}')" 400
GWB=$(gm -X POST "$API/api/grillme/sessions/$GW/bubble" -H "Authorization: $A" -d '{}')
chk "bubbling writes it to the project's wiki, corrected" \
  "$(echo "$GWB" | python3 -c 'import sys,json;print([x["kind"]+":"+x["did"] for x in json.load(sys.stdin)["log"]])') $(mcptext "$A" document_read "{\"project\":\"$ALPHA\",\"path\":\"docs/especificacion-grill.md\"}" | python3 -c 'import sys;print("Corregida a mano." in sys.stdin.read())')" "['doc:written'] True"
chk "...and the session links to its page" \
  "$(gm "$API/api/grillme/sessions/$GW" -H "Authorization: $A" | python3 -c 'import sys,json;print(json.load(sys.stdin)["doc_links"]["spec"])')" "/w/$(curl -s "$API/api/collections/workspaces/records/$ALPHA" -H "Authorization: $A" | j "['slug']")/wiki/docs/especificacion-grill.md"
chk "bubbling again doesn't rewrite it" \
  "$(gm -X POST "$API/api/grillme/sessions/$GW/bubble" -H "Authorization: $A" -d '{}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["log"] or [])')" "[]"
chk ">>> once written, it can't be corrected from the session" \
  "$(code -X PUT "$API/api/grillme/sessions/$GW/docs/spec" -H "Authorization: $A" -H "$JS" -d '{"markdown":"x"}')" 409
GW2=$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"mode\":\"plan\",\"text\":\"especificacion $ALPHA\"}" | j "['id']")
gmwait "$GW2" "$A" >/dev/null
chk ">>> a page that already exists at that path isn't overwritten" \
  "$(gm -X POST "$API/api/grillme/sessions/$GW2/bubble" -H "Authorization: $A" -d '{}' | python3 -c 'import sys,json;l=json.load(sys.stdin)["log"][0];print(l["kind"], l["did"], "ya hay una página" in l["note"])') $(mcptext "$A" document_read "{\"project\":\"$ALPHA\",\"path\":\"docs/especificacion-grill.md\"}" | python3 -c 'import sys;print("Corregida a mano." in sys.stdin.read())')" "doc failed True True"
chk "a comment can be on a proposed wiki page" \
  "$(code -X POST "$API/api/grillme/sessions/$GW2/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"","comments":[{"on":"doc:spec","quote":"Vender","note":"y cobrar"}]}')" 202
gmwait "$GW2" "$A" >/dev/null
chk "...and the AI knows which page it's about" \
  "$(tail -1 "$AILOG" | python3 -c 'import sys,json;print("la página de la wiki `spec`" in json.load(sys.stdin)["user_text"])')" True
chk "the prompt offers it a choice between the map and the specification" \
  "$(tail -1 "$AILOG" | python3 -c 'import sys,json;t=json.load(sys.stdin)["system"];print("Qué sale de aquí" in t, "Descomponer una especificación" in t)')" "True True"

# ---- modes, files, @ and spec ----
lastlog(){ tail -1 "$AILOG" | python3 -c "import sys,json;d=json.load(sys.stdin);$1"; }
lastmsg(){ gm "$API/api/grillme/sessions/$1" -H "Authorization: $A" | python3 -c 'import sys,json;m=[x for x in json.load(sys.stdin)["messages"] if x["role"]=="assistant"];print(m[-1]["content"])'; }
chk "a mode that doesn't exist doesn't open a session" \
  "$(code -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -H "$JS" -d "{\"team\":\"$TI\",\"mode\":\"magia\",\"text\":\"hola\"}")" 400
GC=$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"text\":\"hola, qué hay\"}" | j "['id']")
chk "without a mode, the session is for chatting" "$(gmwait "$GC" "$A") $(gm "$API/api/grillme/sessions/$GC" -H "Authorization: $A" | j "['session']['mode']")" "idle chat"
chk ">>> in chat mode it isn't offered proposing or questioning" \
  "$(lastlog 't=set(d["tools"]);print("plan_propose" in t, "ask_user" in t, "spec_propose" in t, "project_board" in t)')" "False False False True"
chk "...and if it calls a tool from another mode, it isn't run" \
  "$(gm "$API/api/grillme/sessions/$GC" -H "Authorization: $A" | python3 -c 'import sys,json;d=json.load(sys.stdin);print([m["data"].get("failed") for m in d["messages"] if m["role"]=="tool" and m["data"]["name"]=="plan_propose"], d["board"]["boxes"] or [])')" "[True] []"

PNG=${TMPDIR:-/tmp}/bubble-gm-$PORT.png
python3 -c 'import zlib,struct,sys
def ch(t,d): return struct.pack(">I",len(d))+t+d+struct.pack(">I",zlib.crc32(t+d)&0xffffffff)
raw=b"".join(b"\x00"+b"\xff\x00\x00"*4 for _ in range(4))
open(sys.argv[1],"wb").write(b"\x89PNG\r\n\x1a\n"+ch(b"IHDR",struct.pack(">IIBBBBB",4,4,8,2,0,0,0))+ch(b"IDAT",zlib.compress(raw))+ch(b"IEND",b""))' "$PNG"
gup(){ curl -s -X POST "$API/api/grillme/files" -H "Authorization: $1" "${@:2}"; }
IMG=$(gup "$A" -F "file=@$PNG;type=image/png;filename=pizarron.png" | j "['id']")
chk "an image is uploaded on its own, before the message" "$(list grillme_files "$A" | python3 -c 'import sys,json;print([(i["kind"],i["session"]) for i in json.load(sys.stdin)["items"]])')" "[('image', '')]"
chk ">>> bob doesn't see alice's image" "$(code "$API/api/collections/grillme_files/records/$IMG" -H "Authorization: $B")" 404
chk "only images and audio" "$(code -X POST "$API/api/grillme/files" -H "Authorization: $A" -F "file=@$PNG;type=text/plain;filename=x.txt")" 400
AUD=$(gup "$A" -F "file=@$PNG;type=audio/webm;filename=nota.webm" | j "['id']")
chk "an audio not yet transcribed isn't sent" \
  "$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"mode\":\"spec\",\"text\":\"spec nuevo\",\"files\":[\"$AUD\"]}" | python3 -c 'import sys,json;print("transcribiendo" in json.load(sys.stdin)["message"])')" True
chk "...and that session isn't left half-done" "$(list grillme_sessions "$A" | python3 -c 'import sys,json;print(sum(1 for s in json.load(sys.stdin)["items"] if s["mode"]=="spec"))')" 0
code -X PATCH "$API/api/grillme/files/$AUD" -H "Authorization: $A" -H "$JS" -d '{"transcript":"el cliente quiere comandas por mesa"}' >/dev/null
GP=$(gm -X POST "$API/api/grillme/sessions" -H "Authorization: $A" -d "{\"team\":\"$TI\",\"mode\":\"spec\",\"text\":\"spec nuevo de comandas\",\"files\":[\"$IMG\",\"$AUD\"],\"refs\":[{\"kind\":\"thread\",\"id\":\"$GTH\",\"label\":\"#1 Montar\"}]}" | j "['id']")
chk "the spec turn ends" "$(gmwait "$GP" "$A")" idle
chk "the image reaches the model as an image" "$(lastlog 'print(d["user_image"])')" True
chk "...the voice note, with its transcription" "$(lastlog 'print("comandas por mesa" in d["user_text"])')" True
chk "...and what's cited with @, with its document" "$(lastlog 'print("paso uno" in d["user_text"], "Montar el proxy de IA" in d["user_text"])')" "True True"
chk "in spec mode it's offered spec_propose and not the map" "$(lastlog 't=set(d["tools"]);print("spec_propose" in t, "ask_user" in t, "plan_propose" in t)')" "True True False"
chk "the files stay in the session" "$(list grillme_files "$A" | python3 -c 'import sys,json;print(sorted(i["session"]=="'"$GP"'" for i in json.load(sys.stdin)["items"]))')" "[True, True]"
chk "a file from one session isn't sent in another" \
  "$(gm -X POST "$API/api/grillme/sessions/$GC/messages" -H "Authorization: $A" -d "{\"text\":\"mira\",\"files\":[\"$IMG\"]}" | python3 -c 'import sys,json;print("otra sesión" in json.load(sys.stdin)["message"])')" True
code -X POST "$API/api/grillme/sessions/$GC/messages" -H "Authorization: $A" -H "$JS" -d "{\"text\":\"mira\",\"refs\":[{\"kind\":\"project\",\"id\":\"$BETA\"}]}" >/dev/null
gmwait "$GC" "$A" >/dev/null
chk ">>> @ doesn't cite what you don't see: bob's project doesn't reach the AI" "$(lastlog 'print("Beta" in d["user_text"])')" False
chk "...nor is it saved as a citation in the message" \
  "$(gm "$API/api/grillme/sessions/$GC" -H "Authorization: $A" | python3 -c 'import sys,json;m=[x for x in json.load(sys.stdin)["messages"] if x["role"]=="user"][-1];print((m.get("data") or {}).get("refs"))')" None
GPD=$(gm "$API/api/grillme/sessions/$GP" -H "Authorization: $A")
chk "the new thread's spec stays proposed, without creating anything" \
  "$(echo "$GPD" | python3 -c 'import sys,json;s=json.load(sys.stdin)["spec"];print(s["title"], "<h2" in s["html"], "thread" in s)') $(curl -s -G "$API/api/collections/threads/records" --data-urlencode "filter=name='Spec de prueba'" -H "Authorization: $A" | j "['totalItems']")" "Spec de prueba True False 0"
GPB=$(gm -X POST "$API/api/grillme/sessions/$GP/bubble" -H "Authorization: $A" -d '{}')
SPT=$(echo "$GPB" | j "['threads']['spec']")
chk "bubbling creates the thread with the spec" "$(mcptext "$A" document_read "{\"thread\":\"$SPT\"}" | python3 -c 'import sys;t=sys.stdin.read();print("Algo pasa." in t, "- [ ] uno" in t)')" "True True"
# Comments on what's proposed (as in Antigravity): they travel with the message.
chk ">>> an empty comment isn't sent" \
  "$(code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"","comments":[{"on":"spec","quote":"Algo pasa.","note":"  "}]}')" 400
chk ">>> a comment goes on the spec or the summary, nothing else" \
  "$(code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"","comments":[{"on":"hilo","quote":"x","note":"y"}]}')" 400
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" \
  -d '{"text":"","comments":[{"on":"spec","quote":"Algo pasa.","note":"di qué pasa y a quién"},{"on":"spec","quote":"uno","note":"falta el paso dos"}]}' >/dev/null
gmwait "$GP" "$A" >/dev/null
chk "the comments, without text, reach the AI with what they cite" \
  "$(tail -1 "$AILOG" | python3 -c 'import sys,json;d=json.load(sys.stdin);t=d["user_text"];print("1. Sobre este pedazo:\n> Algo pasa.\nComentario: di qué pasa y a quién" in t, "2. Sobre este pedazo:\n> uno\nComentario: falta el paso dos" in t)')" "True True"
chk "...and they stay in the history, with their citation" \
  "$(gm "$API/api/grillme/sessions/$GP" -H "Authorization: $A" | python3 -c 'import sys,json;m=[x for x in json.load(sys.stdin)["messages"] if x["role"]=="user"][-1];c=m["data"]["comments"];print(len(c), c[0]["quote"], m["content"]=="")')" "2 Algo pasa. True"
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"spec nuevo otra vez"}' >/dev/null; gmwait "$GP" "$A" >/dev/null
chk "...and what follows are edits on that thread, not another thread" "$(lastmsg "$GP" | python3 -c 'import sys;print("ya está en el hilo" in sys.stdin.read())')" True
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d "{\"text\":\"spec reemplazar $SPT\"}" >/dev/null; gmwait "$GP" "$A" >/dev/null
chk ">>> a thread that already exists isn't replaced whole" "$(lastmsg "$GP" | python3 -c 'import sys;print("no se reemplaza entero" in sys.stdin.read())')" True
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d "{\"text\":\"spec malo $SPT\"}" >/dev/null; gmwait "$GP" "$A" >/dev/null
chk "an edit that isn't in the document is rejected when proposed" "$(lastmsg "$GP" | python3 -c 'import sys;print("cita más texto" in sys.stdin.read())')" True
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d "{\"text\":\"spec editar $SPT\"}" >/dev/null; gmwait "$GP" "$A" >/dev/null
chk "edits are shown as before and after" \
  "$(gm "$API/api/grillme/sessions/$GP" -H "Authorization: $A" | python3 -c 'import sys,json;s=json.load(sys.stdin)["spec"];print(s["thread"]=="'"$SPT"'", "Agregado" in s["after"], "Agregado" in s["before"], s["applied"])')" "True True False False"
AFTER=$(gm "$API/api/grillme/sessions/$GP" -H "Authorization: $A" | python3 -c 'import sys,json;print(json.dumps(json.load(sys.stdin)["spec"]["markdown"]+"\n\nCorrección a mano."))')
chk "the person corrects the spec by hand" \
  "$(gm -X PUT "$API/api/grillme/sessions/$GP/spec" -H "Authorization: $A" -d "{\"markdown\":$AFTER}" | python3 -c 'import sys,json;s=json.load(sys.stdin);print(s["manual"], "Corrección a mano." in s["markdown"], "Corrección a mano." in s["html"])')" "True True True"
chk ">>> bob doesn't correct alice's spec" "$(code -X PUT "$API/api/grillme/sessions/$GP/spec" -H "Authorization: $B" -H "$JS" -d '{"markdown":"x"}')" 404
chk "...nor can a spec that doesn't exist be corrected" "$(code -X PUT "$API/api/grillme/sessions/$GC/spec" -H "Authorization: $A" -H "$JS" -d '{"markdown":"x"}')" 400
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d "{\"text\":\"spec editar $SPT\"}" >/dev/null; gmwait "$GP" "$A" >/dev/null
chk "the AI knows it was corrected by hand and edits ON TOP of the correction" \
  "$(lastlog 'print("EDITÓ este spec a mano" in d["system"])') $(gm "$API/api/grillme/sessions/$GP" -H "Authorization: $A" | python3 -c 'import sys,json;s=json.load(sys.stdin)["spec"];print("Corrección a mano." in s["markdown"], s["markdown"].count("Agregado por la IA."))')" "True True 2"
gm -X POST "$API/api/grillme/sessions/$GP/bubble" -H "Authorization: $A" -d '{}' >/dev/null
chk "bubbling writes what was proposed and what was corrected without touching the rest" "$(mcptext "$A" document_read "{\"thread\":\"$SPT\"}" | python3 -c 'import sys;t=sys.stdin.read();print("Agregado por la IA." in t, "Corrección a mano." in t, "Algo pasa." in t, "- [ ] uno" in t)')" "True True True True"
code -X POST "$API/api/grillme/sessions/$GP/messages" -H "Authorization: $A" -H "$JS" -d "{\"text\":\"spec editar $SPT\"}" >/dev/null; gmwait "$GP" "$A" >/dev/null
H=$(mcptext "$A" document_read "{\"thread\":\"$SPT\"}" | python3 -c 'import sys;print(sys.stdin.readline().split("· hash ")[1].split()[0])')
mcptext "$A" document_edit "{\"thread\":\"$SPT\",\"base\":\"$H\",\"edits\":[{\"old\":\"Algo pasa.\",\"new\":\"Algo pasa, y alguien lo cambió.\"}]}" >/dev/null
chk ">>> old edits don't overwrite a document that changed" \
  "$(gm -X POST "$API/api/grillme/sessions/$GP/bubble" -H "Authorization: $A" -d '{}' | python3 -c 'import sys,json;print("cambió" in json.load(sys.stdin)["message"])') $(mcptext "$A" document_read "{\"thread\":\"$SPT\"}" | python3 -c 'import sys;print("alguien lo cambió" in sys.stdin.read())')" "True True"

GR=$(gm "$API/api/grillme/refs?team=$TI" -H "Authorization: $A")
chk "the @ menu starts with the projects you see" "$(echo "$GR" | python3 -c 'import sys,json;r=json.load(sys.stdin);print(all(x["kind"]=="project" for x in r), any(x["id"]=="'"$ALPHA"'" for x in r), any(x["id"]=="'"$BETA"'" for x in r))')" "True True False"
chk "...it navigates down to a thread's files" "$(gm "$API/api/grillme/refs?kind=thread&id=$SPT" -H "Authorization: $A" | python3 -c 'import sys,json;r=json.load(sys.stdin);print(r[0]["kind"], r[0]["path"].startswith("threads/"))')" "file True"
chk "...and it searches by name, ignoring accents" "$(gm "$API/api/grillme/refs?team=$TI&q=spec%20de%20PRUEBA" -H "Authorization: $A" | python3 -c 'import sys,json;r=json.load(sys.stdin);print(r[0]["kind"], r[0]["id"]=="'"$SPT"'")')" "thread True"
chk ">>> alice doesn't navigate bob's project" "$(code "$API/api/grillme/refs?kind=project&id=$BETA" -H "Authorization: $A")" 404
for x in "$GC" "$GP"; do code -X DELETE "$API/api/grillme/sessions/$x" -H "Authorization: $A" >/dev/null; done
for x in $(list grillme_sessions "$B" | python3 -c 'import sys,json;print(" ".join(s["id"] for s in json.load(sys.stdin)["items"]))'); do code -X DELETE "$API/api/grillme/sessions/$x" -H "Authorization: $B" >/dev/null; done
chk "deleting the sessions takes their files with them" "$(list grillme_files "$A" | j "['totalItems']")" 0
rm -f "$PNG"

# ------------------------------ the Watcher -----------------------------------
#
# The AI that wraps up each stretch of a team's work (internal/watcher). Same
# fake proxy: it answers the forced `team_summary` with everyone it was given
# and a made-up thread, which the server must drop.
chk "anybody reads how the Watcher runs" "$(gm "$API/api/watcher/config" -H "Authorization: $A" | j "['config']['every_days']")" 1
chk ">>> only the global lead configures the Watcher" \
  "$(code -X POST "$API/api/watcher/config" -H "Authorization: $A" -H "$JS" -d '{"config":{"every_days":1,"at":"18:00","strictness":3}}')" 403
chk ">>> a schedule it cannot run is refused" \
  "$(code -X POST "$API/api/watcher/config" -H "Authorization: $C" -H "$JS" -d '{"config":{"every_days":3,"at":"18:00","strictness":3}}')" 400
chk "the global lead sets it" \
  "$(gm -X POST "$API/api/watcher/config" -H "Authorization: $C" -d '{"config":{"every_days":2,"at":"09:30","strictness":4,"lead_summary":true}}' | j "['config']['at']")" "09:30"
chk ">>> nobody reads its rows through the records API" \
  "$(code "$API/api/collections/watch_reports/records" -H "Authorization: $C")$(code "$API/api/collections/watch_runs/records" -H "Authorization: $C")$(pcode watcher_config "$C" '{"every_days":7}')" 403403403
chk ">>> the Watcher does not go on without the team's AI fury" "$(featc "$C" "$TI" '{"key":"watcher","value":"on"}')" 400
feat "$C" "$TI" '{"key":"fury","value":"on"}' >/dev/null
chk "...with it, it does" "$(feat "$C" "$TI" '{"key":"watcher","value":"on"}' | j "['features']['watcher']")" on
chk ">>> a member does not wrap up by hand" "$(code -X POST "$API/api/watcher/run" -H "Authorization: $A" -H "$JS" -d "{\"team\":\"$TI\"}")" 403
chk ">>> ...nor reads the runs" "$(code "$API/api/watcher/runs" -H "Authorization: $A")" 403
chk "the personality catalogue, in the reader's language, with the default first" \
  "$(gm "$API/api/watcher/souls" -H "Authorization: $A" | python3 -c 'import sys,json;r=json.load(sys.stdin);print(len(r["souls"]), r["default"], r["souls"][0]["name"], r["max_chars"])')" "14 concise Directo 2000"
# alice picks the pirate: her prefs, which only she reads.
prefsset(){ curl -s "$API/api/collections/prefs/records" -H "Authorization: $1" | python3 -c '
import sys,json,subprocess
items=json.load(sys.stdin)["items"]; patch=json.loads(sys.argv[1])
if items:
  v=items[0].get("value") or {}; v.update(patch); print("PATCH", items[0]["id"], json.dumps({"value":v}))
else: print("POST", "", json.dumps({"value":patch}))' "$2"; }
read -r PM PIDX PBODY <<<"$(prefsset "$A" '{"watcher":{"style":"pirate"}}')"
if [ "$PM" = PATCH ]; then code -X PATCH "$API/api/collections/prefs/records/$PIDX" -H "Authorization: $A" -H "$JS" -d "$PBODY" >/dev/null
else code -X POST "$API/api/collections/prefs/records" -H "Authorization: $A" -H "$JS" -d "$(echo "$PBODY" | python3 -c 'import sys,json;d=json.load(sys.stdin);d["user"]="'"$AID"'";print(json.dumps(d))')" >/dev/null; fi
wruns(){ gm "$API/api/watcher/runs?team=$TI" -H "Authorization: $C"; }
wwait(){ for _ in $(seq 1 60); do
  s=$(wruns | python3 -c 'import sys,json;r=[x for x in json.load(sys.stdin)["runs"] if x["manual"]];print(r[0]["status"] if r else "")')
  case "$s" in done|failed|skipped) echo "$s"; return;; esac; sleep 0.25; done; echo timeout; }
chk "the global lead wraps up a team by hand, in the background" "$(code -X POST "$API/api/watcher/run" -H "Authorization: $C" -H "$JS" -d "{\"team\":\"$TI\"}")" 202
chk "...the run finishes: the wrap-up, the assessment and one message per person" \
  "$(wwait) $(wruns | python3 -c 'import sys,json;r=[x for x in json.load(sys.stdin)["runs"] if x["manual"]][0];print(r["calls"] == 2 + len(r["people"]), r.get("error",""))')" "done True "
chk "...the two team steps forced their tools, with the proxy's model" \
  "$(grep -E 'team_summary|team_assessment' "$AILOG" | tail -2 | python3 -c 'import sys,json;d=[json.loads(l) for l in sys.stdin];print([x["tools"] for x in d], d[0]["model"], all("Vigilante" in x["system"] for x in d), "4 de 5 (exigente)" in d[1]["system"])')" \
  "[['team_summary'], ['team_assessment']] fake-model True True"
chk "...alice's message, in her pirate style, for her alone" \
  "$(gm "$API/api/watcher/me" -H "Authorization: $A" | python3 -c 'import sys,json;m=json.load(sys.stdin)["message"];print(m["body"], m["teams"])')" "Tu resumen del Vigilante. ¡Arrr! ['TI']"
chk "...the Watcher raises alice's head one level, and tells her why" \
  "$(gm "$API/api/fury/me" -H "Authorization: $A" | python3 -c 'import sys,json;r=json.load(sys.stdin);w=r.get("watcher") or {};print(w.get("factor"), w.get("reason"), len(w.get("threads",[]))>0, r["level"]["level"]>=1)')" \
  "1 El plan se desvía True True"
chk "...and kept only what the work backs: no made-up thread, no made-up finding" \
  "$(wruns | python3 -c 'import sys,json;r=[x for x in json.load(sys.stdin)["runs"] if x["manual"]][0];p=r["people"];print(r["summary"].startswith("Resumen falso"), len(p)>0, all("nada#999" not in x["refs"] and not x["findings"] for x in p))')" "True True True"
chk ">>> anyone in the team reads what the Watcher is doing, for its avatar" \
  "$(gm "$API/api/watcher/status?team=$TI" -H "Authorization: $A" | python3 -c 'import sys,json;s=json.load(sys.stdin);print(s["on"], s["working"], s["last_status"] in ("done", "skipped"))')" "True False True"
chk "...someone signed out does not" "$(code "$API/api/watcher/status?team=$TI")" 401
chk ">>> a member does not read the lead summaries" "$(code "$API/api/watcher/leads?team=$TI" -H "Authorization: $A")" 403
chk "...the global lead does: one per stretch, newest first" \
  "$(gm "$API/api/watcher/leads?team=$TI" -H "Authorization: $C" | j "['summaries'][0]['body']")" "Resumen para leads."
chk "...and without a team, the newest of each team they lead" \
  "$(gm "$API/api/watcher/leads" -H "Authorization: $C" | python3 -c 'import sys,json;print([s["team"] for s in json.load(sys.stdin)["summaries"]]==["'"$TI"'"])')" True
feat "$C" "$TI" '{"key":"watcher","value":""}' >/dev/null; feat "$C" "$TI" '{"key":"fury","value":""}' >/dev/null
chk ">>> with the Watcher off, no wrap-up by hand" "$(code -X POST "$API/api/watcher/run" -H "Authorization: $C" -H "$JS" -d "{\"team\":\"$TI\"}")" 400

# ------------------------------ the Dumper ------------------------------------
#
# The AI that labels what lands in a team's Dump (internal/dumper). Same fake
# proxy: an item of a topic seen before is a repeat; else it gets that topic's
# theme, or a new one. Vectors come from the proxy's /embeddings.
chk ">>> only the global lead configures the Dumper" \
  "$(code -X POST "$API/api/dumper/config" -H "Authorization: $A" -H "$JS" -d '{"config":{"at":"06:00","embed_model":"e","embed_dims":4}}')" 403
chk "the global lead sets it, with an embedding model" \
  "$(gm -X POST "$API/api/dumper/config" -H "Authorization: $C" -d '{"config":{"at":"06:00","embed_model":"emb","embed_dims":4}}' | j "['config']['embed_model']")" emb
chk ">>> nobody writes its rows through the records API" \
  "$(pcode dump_themes "$C" '{"team":"'$TI'","label":"x"}')$(code "$API/api/collections/dump_vectors/records" -H "Authorization: $C")" 403403
chk "a lead turns it on for the team" "$(feat "$C" "$TI" '{"key":"dumper","value":"on"}' | j "['features']['dumper']")" on
dwait(){ for _ in $(seq 1 60); do
  t=$(gm "$API/api/dump/labels?team=$TI" -H "Authorization: $A" | python3 -c 'import sys,json;r=[x for x in json.load(sys.stdin)["items"] if x["id"]=="'"$1"'"];print(r[0].get("title","") if r else "")')
  [ -n "$t" ] && { echo "$t"; return; }; sleep 0.25; done; echo timeout; }
D1=$(mcptext "$A" dump_capture '{"note":"El export a PDF tarda muchísimo"}' | j "['id']")
chk ">>> a capture is labelled in the background" "$(dwait "$D1")" "Sobre export"
D2=$(mcptext "$B" dump_capture '{"note":"otra vez el export lento"}' | j "['id']")
dwait "$D2" >/dev/null
chk "...the same thing said again is one signal: a repeat of the first" \
  "$(mcptext "$C" dump_read '{"idea":"'$D2'"}' | python3 -c 'import sys,json;i=json.load(sys.stdin);print(i["signal"]=="'$D1'", i["theme_label"], i["kind"])')" "True export bug"
chk "...and the first says how often it came back, even to its author" "$(mcptext "$A" dump_read '{"idea":"'$D1'"}' | j "['repeats']")" 1
THEME=$(gm "$API/api/dump/themes?team=$TI" -H "Authorization: $A" | python3 -c 'import sys,json;t=[x for x in json.load(sys.stdin)["themes"] if x["label"]=="export"][0];print(t["id"], t["items"], t["signals"])')
chk ">>> the theme counts two items, one signal" "$(echo "$THEME" | cut -d' ' -f2-)" "2 1"
THID=$(echo "$THEME" | cut -d' ' -f1)
chk ">>> a member does not rename a theme" "$(code -X PATCH "$API/api/dump/themes/$THID" -H "Authorization: $A" -H "$JS" -d '{"label":"x"}')" 403
chk "...a lead does, and it becomes a person's" \
  "$(gm -X PATCH "$API/api/dump/themes/$THID" -H "Authorization: $C" -d '{"label":"Exportar"}' | j "['label']")" Exportar
chk "...nobody signed out does" "$(code -X PATCH "$API/api/dump/themes/$THID" -H "$JS" -d '{"label":"x"}')" 401
chk ">>> a person says what an item is: the Dumper leaves it alone" \
  "$(gm -X POST "$API/api/dump/items/$D2/label" -H "Authorization: $B" -d '{"kind":"request","unrepeat":true}' >/dev/null; mcptext "$B" dump_read '{"idea":"'$D2'"}' | python3 -c 'import sys,json;i=json.load(sys.stdin);print(i["kind"], i.get("signal",""), i["label_human"])')" "request  True"
chk "...on their own capture: not on someone else's" "$(code -X POST "$API/api/dump/items/$D2/label" -H "Authorization: $A" -H "$JS" -d '{"kind":"idea"}')" 404
PTH=$(gm -X POST "$API/api/pitches" -H "Authorization: $C" -d '{"theme":"'$THID'"}')
chk ">>> a lead shapes a pitch from a whole theme: each signal once (the one marked not a repeat is its own)" \
  "$(echo "$PTH" | python3 -c 'import sys,json;p=json.load(sys.stdin);print(p["title"], p["status"], len(p["ideas"]), p["body"].count("> - "))')" "Exportar draft 2 2"
code -X DELETE "$API/api/pitches/$(echo "$PTH" | j "['id']")" -H "Authorization: $C" >/dev/null
chk ">>> one forced label_item call per capture" "$(grep -c '"tools": \["label_item"\]' "$AILOG")" 2
chk ">>> the Dumper's status says what its avatar shows: nothing under way, no error" \
  "$(gm "$API/api/dumper/status?team=$TI" -H "Authorization: $A" | python3 -c 'import sys,json;s=json.load(sys.stdin);print(s["on"], s["working"], "error" in s)')" "True 0 False"
chk ">>> a member does not tidy by hand" "$(code -X POST "$API/api/dumper/run" -H "Authorization: $A" -H "$JS" -d '{"team":"'$TI'"}')" 403
chk "...a lead does, in the background" "$(code -X POST "$API/api/dumper/run" -H "Authorization: $C" -H "$JS" -d '{"team":"'$TI'"}')" 202
feat "$C" "$TI" '{"key":"dumper","value":""}' >/dev/null
chk ">>> with the Dumper off, no tidying by hand" "$(code -X POST "$API/api/dumper/run" -H "Authorization: $C" -H "$JS" -d '{"team":"'$TI'"}')" 400

# POSTs: an unknown GET is the app's index.html (the SPA fallback), not a 404.
chk ">>> without \`just dev\`, the demo kit does not exist" \
  "$(code -X POST "$API/api/dev/demo/persona" -H "Authorization: $C" -H "$JS" -d '{"key":"member"}')$(code -X POST "$API/api/dev/fakeai/v1/chat/completions" -H "Authorization: Bearer demo-key" -H "$JS" -d '{}')" 404404

gm -X POST "$API/api/ai/config" -H "Authorization: $C" -d '{"api_key":"mala"}' >/dev/null
code -X POST "$API/api/grillme/sessions/$GSID/messages" -H "Authorization: $A" -H "$JS" -d '{"text":"sigue"}' >/dev/null
chk "a rejecting proxy leaves the session failed, with its phrase" \
  "$(gmwait "$GSID" "$A") $(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" | python3 -c 'import sys,json;print("invalid api key" in json.load(sys.stdin)["session"]["error"])')" "failed True"
# What remains is the OTHER sessions': the total minus this one's.
GREST=$(( $(list grillme_messages "$A" | j "['totalItems']") - $(gm "$API/api/grillme/sessions/$GSID" -H "Authorization: $A" | python3 -c 'import sys,json;print(len(json.load(sys.stdin)["messages"]))') ))
chk "deleting the session takes its messages with it" \
  "$(code -X DELETE "$API/api/grillme/sessions/$GSID" -H "Authorization: $A")$(list grillme_messages "$A" | j "['totalItems']")" "204$GREST"
kill "$AIPID" 2>/dev/null; rm -f "$AILOG"

echo; echo "  $pass passed, $fail failed"
[ "$fail" = "0" ]
