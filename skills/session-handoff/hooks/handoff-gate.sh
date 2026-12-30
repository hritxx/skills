#!/usr/bin/env bash
# Handoff gate — once a session's context passes THRESHOLD tokens, make the
# agent write a handoff doc before it stops, so a fresh session can take over.
#
#   handoff-gate.sh check   (Stop)   block once if the context is over the limit
#
# Why: a 2026-09 session ran from 300k to 705k tokens and could only be picked
# up by mining its transcript. Instructions alone cannot fix that — the model is
# not told its own context size. The transcript records it, so a hook can.
#
# Context size is read from the transcript: the usage block of the newest
# main-thread assistant message is what the model was last sent.
#
# Loop prevention: the size at the last block is remembered, and the gate stays
# quiet until the context has grown another REFRESH_STEP — so stop → block →
# write the doc → stop passes. Further growth makes the doc stale and asks for a
# rewrite. Dropping back under THRESHOLD (compaction) forgets the last block.
#
# Never blocks on failure: every error path approves. A broken gate must not be
# able to wedge a session.

set -uo pipefail

STATE_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/state/handoff-gate"
# Set the threshold below your model's auto-compact point, or compaction fires first and the gate never does.
THRESHOLD=${HANDOFF_GATE_THRESHOLD:-300000}
REFRESH_STEP=${HANDOFF_GATE_REFRESH_STEP:-100000}
# Enough lines to reach back past a long run of tool results to an assistant
# message, without parsing a multi-megabyte transcript on every stop.
TRANSCRIPT_TAIL_LINES=500

approve() { exit 0; }
trap approve ERR
# A session started with relay has its own hook, which asks for the handoff itself.
[ -n "${RELAY_DIR:-}" ] && approve
command -v jq >/dev/null 2>&1 || approve

payload=$(cat 2>/dev/null || true)
session_id=$(printf '%s' "$payload" | jq -r '.session_id // empty' 2>/dev/null || true)
transcript_path=$(printf '%s' "$payload" | jq -r '.transcript_path // empty' 2>/dev/null || true)

# The session id becomes a file name, so accept only what a session id looks like.
case "$session_id" in ''|*[!A-Za-z0-9_-]*) approve ;; esac
[ -r "$transcript_path" ] || approve

# Subagent (sidechain) turns have their own context, and the placeholder Claude
# Code writes for an API error carries zeroed usage — neither is this session's size.
context_tokens=$(tail -n "$TRANSCRIPT_TAIL_LINES" "$transcript_path" 2>/dev/null \
  | jq -Rr 'fromjson?
            | select(.type == "assistant" and (.isSidechain | not))
            | .message.usage
            | select(. != null)
            | (.input_tokens // 0) + (.cache_read_input_tokens // 0) + (.cache_creation_input_tokens // 0)
            | select(. > 0)' 2>/dev/null \
  | tail -n 1 || true)
case "$context_tokens" in ''|*[!0-9]*) approve ;; esac

mkdir -p "$STATE_DIR" 2>/dev/null || approve
last_block_file="$STATE_DIR/$session_id.last-block"

if [ "$context_tokens" -lt "$THRESHOLD" ]; then
  rm -f "$last_block_file" 2>/dev/null || true
  approve
fi

if [ -f "$last_block_file" ]; then
  tokens_at_last_block=$(cat "$last_block_file" 2>/dev/null || echo 0)
  case "$tokens_at_last_block" in ''|*[!0-9]*) tokens_at_last_block=0 ;; esac
  [ "$context_tokens" -lt "$((tokens_at_last_block + REFRESH_STEP))" ] && approve
fi

printf '%s' "$context_tokens" > "$last_block_file" 2>/dev/null || approve

reason="HANDOFF GATE — this session's context is $((context_tokens / 1000))k tokens, past the $((THRESHOLD / 1000))k limit for one session.

Write a handoff doc now, so a fresh session can pick this work up without replaying this one. Follow the session-handoff skill: it sets the doc's sections, where the file goes (.agents/handoffs/ under the directory this session started in) and what to verify before writing. If this session already wrote a handoff doc, rewrite that file to match the current state rather than adding a second one.

Then tell the user the doc's path and the one-line prompt that resumes from it in a fresh session, and stop. This gate asks again only after another $((REFRESH_STEP / 1000))k tokens of growth."

jq -n --arg reason "$reason" '{decision: "block", reason: $reason}'
