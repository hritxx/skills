#!/usr/bin/env bash
# Tests for handoff-gate.sh. Run: bash handoff-gate.test.sh
#
# Fixture lines copy the shape of a real Claude Code transcript (v2.1.278,
# captured 2026-09-22): the context a turn was sent is spread across three
# usage fields, and nearly all of it sits in cache_read_input_tokens.

set -uo pipefail

HOOK="$(cd "$(dirname "$0")" && pwd)/handoff-gate.sh"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
export CLAUDE_CONFIG_DIR="$WORK/config"
unset RELAY_DIR

failures=0
pass() { printf 'ok   %s\n' "$1"; }
fail() { printf 'FAIL %s\n     %s\n' "$1" "$2"; failures=$((failures + 1)); }

# assistant_line <cache_read_tokens> [isSidechain]
assistant_line() {
  printf '{"parentUuid":"43195603-e403-4516-8fde-71a127eb2456","isSidechain":%s,"message":{"model":"claude-opus-5","role":"assistant","content":[{"type":"text","text":"Build finished cleanly."}],"stop_reason":"end_turn","usage":{"input_tokens":2,"cache_creation_input_tokens":403,"cache_read_input_tokens":%s,"output_tokens":102}},"type":"assistant","uuid":"591b4805-cbc2-46d8-a96e-33d6889a8680","timestamp":"2026-09-22T19:11:09.130Z","sessionId":"0be2c97e-f598-495d-8868-387be69fdd6e"}\n' "${2:-false}" "$1"
}
user_line() {
  printf '{"type":"user","isSidechain":false,"message":{"role":"user","content":"continue"},"uuid":"0d6f6c1e-3a52-4b0e-9a55-1f1f2f1d9c11","timestamp":"2026-09-22T17:10:49.075Z"}\n'
}
# The API-error placeholder Claude Code writes: an assistant line with zeroed usage.
synthetic_line() {
  printf '{"isSidechain":false,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"API Error"}],"usage":{"input_tokens":0,"output_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}},"type":"assistant"}\n'
}

# run_hook <session_id> <transcript_path> -> prints the hook's stdout
run_hook() {
  printf '{"session_id":"%s","transcript_path":"%s","cwd":"%s","hook_event_name":"Stop","stop_hook_active":false}' \
    "$1" "$2" "$WORK" | bash "$HOOK" check
}
blocked() { printf '%s' "$1" | jq -e '.decision == "block"' >/dev/null 2>&1; }

# --- below the threshold: silent ---
t="$WORK/below.jsonl"; { user_line; assistant_line 180000; } > "$t"
out=$(run_hook below "$t"); rc=$?
{ [ $rc -eq 0 ] && [ -z "$out" ]; } && pass "below 300k approves silently" \
  || fail "below 300k approves silently" "rc=$rc out=$out"

# --- crossing the threshold blocks once and names the size ---
t="$WORK/cross.jsonl"; { user_line; assistant_line 180000; user_line; assistant_line 312000; } > "$t"
out=$(run_hook cross "$t")
blocked "$out" && pass "first stop above 300k blocks" || fail "first stop above 300k blocks" "out=$out"
printf '%s' "$out" | jq -r '.reason' | grep -q '312k' && pass "block reason states the context size" \
  || fail "block reason states the context size" "out=$out"
printf '%s' "$out" | jq -r '.reason' | grep -q 'session-handoff' && pass "block reason names the skill" \
  || fail "block reason names the skill" "out=$out"

# --- the handoff itself costs tokens: the very next stop must not block again ---
assistant_line 325000 >> "$t"
out=$(run_hook cross "$t")
[ -z "$out" ] && pass "no second block after the handoff is written" \
  || fail "no second block after the handoff is written" "out=$out"

# --- the session carried on a long way: the doc is stale, ask again ---
assistant_line 415000 >> "$t"
out=$(run_hook cross "$t")
blocked "$out" && pass "blocks again after another 100k of growth" \
  || fail "blocks again after another 100k of growth" "out=$out"

# --- compaction drops the context; a later re-crossing is a new handoff ---
assistant_line 90000 >> "$t"
out=$(run_hook cross "$t")
[ -z "$out" ] || fail "approves after compaction" "out=$out"
assistant_line 305000 >> "$t"
out=$(run_hook cross "$t")
blocked "$out" && pass "blocks on re-crossing after compaction" \
  || fail "blocks on re-crossing after compaction" "out=$out"

# --- the threshold can be lowered for models that auto-compact earlier ---
t="$WORK/lowered.jsonl"; { user_line; assistant_line 160000; } > "$t"
out=$(HANDOFF_GATE_THRESHOLD=150000 run_hook lowered "$t")
blocked "$out" && pass "HANDOFF_GATE_THRESHOLD lowers the limit" || fail "HANDOFF_GATE_THRESHOLD lowers the limit" "out=$out"

# --- sessions are independent ---
t2="$WORK/other.jsonl"; { user_line; assistant_line 340000; } > "$t2"
out=$(run_hook other "$t2")
blocked "$out" && pass "a second session gets its own block" || fail "a second session gets its own block" "out=$out"

# --- subagent (sidechain) usage is not the main session's context ---
t="$WORK/sidechain.jsonl"; { user_line; assistant_line 120000; assistant_line 640000 true; } > "$t"
out=$(run_hook sidechain "$t")
[ -z "$out" ] && pass "sidechain usage is ignored" || fail "sidechain usage is ignored" "out=$out"

# --- a zero-usage API-error line must not mask the real context ---
t="$WORK/synthetic.jsonl"; { user_line; assistant_line 350000; synthetic_line; } > "$t"
out=$(run_hook synthetic "$t")
blocked "$out" && pass "synthetic zero-usage line does not hide a large context" \
  || fail "synthetic zero-usage line does not hide a large context" "out=$out"

# --- relay asks for the handoff itself; two requests would conflict ---
t="$WORK/relay.jsonl"; { user_line; assistant_line 350000; } > "$t"
out=$(RELAY_DIR="$WORK" run_hook relay "$t")
[ -z "$out" ] && pass "silent in a session started with relay" || fail "silent in a session started with relay" "out=$out"

# --- a broken gate must never wedge a session ---
out=$(run_hook missing "$WORK/does-not-exist.jsonl"); rc=$?
{ [ $rc -eq 0 ] && [ -z "$out" ]; } && pass "missing transcript approves" || fail "missing transcript approves" "rc=$rc out=$out"
out=$(printf 'not json' | bash "$HOOK" check); rc=$?
{ [ $rc -eq 0 ] && [ -z "$out" ]; } && pass "malformed payload approves" || fail "malformed payload approves" "rc=$rc out=$out"
t="$WORK/garbage.jsonl"; printf 'not a transcript\n{"truncated":\n' > "$t"
out=$(run_hook garbage "$t"); rc=$?
{ [ $rc -eq 0 ] && [ -z "$out" ]; } && pass "unparseable transcript approves" || fail "unparseable transcript approves" "rc=$rc out=$out"

echo
[ "$failures" -eq 0 ] && echo "all passed" || echo "$failures failed"
exit "$failures"
