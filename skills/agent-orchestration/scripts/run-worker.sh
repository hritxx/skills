#!/usr/bin/env bash
# run-worker.sh <worker> <workdir> <brief.md> <guard> <title> [resume-id]
#
# One headless worker run in <workdir>, logged to $ORCH_LOG_DIR/<title>.log (default ./logs).
# Passing [resume-id] continues that session (a fix round); the log is then <title>.fix<N>.log.
# <title> is letters, digits, '.', '_' and '-'. The log's own lines start with "run-worker:".
#
#   worker   guard                                                    resume-id
#   opencode permission JSON, loaded via OPENCODE_CONFIG              session id
#   agy      settings JSON; __ROOT__ is replaced with <workdir>       conversation id
#   codex    sandbox mode: read-only | workspace-write                thread id
#   claude   settings JSON with permissions.allow/deny                session id
#
# Optional env: WORKER_MODEL, WORKER_EFFORT (codex, agy), WORKER_TIMEOUT (agy, default 90m),
# ORCH_LOG_DIR.
#
# The body is one function so bash parses all of it before running: editing this file while runs
# are in flight can't kill them. Still, replace it with write-then-mv, never in place.

usage() {
  sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

absolute_path() {
  (cd "$(dirname "$1")" && printf '%s/%s\n' "$(pwd -P)" "$(basename "$1")")
}

# Prints a checksum of HEAD plus porcelain status of the repo's main checkout. Prints nothing
# outside git, or when <workdir> is inside the main checkout (the worker is meant to change it then).
# A worker that cd's out of its worktree edits the main checkout; comparing this before and
# after the run is how that gets caught.
main_checkout_fingerprint() {
  local main_checkout
  main_checkout=$(git -C "$1" worktree list --porcelain 2>/dev/null | sed -n '1s/^worktree //p')
  [ -n "$main_checkout" ] || return 0
  [ "$(cd "$main_checkout" && pwd -P)" = "$(cd "$(git -C "$1" rev-parse --show-toplevel)" && pwd -P)" ] && return 0
  { git -C "$main_checkout" rev-parse HEAD; git -C "$main_checkout" status --porcelain; } 2>/dev/null | cksum
}

main() {
  set -u
  [ $# -ge 5 ] || usage
  local worker=$1 resume_id=${6:-}
  local workdir brief prompt guard title=$5
  case "$title" in
    ''|.*|*[!A-Za-z0-9._-]*) echo "title must be letters, digits, '.', '_' or '-', not starting with '.': $title" >&2; exit 2 ;;
  esac
  workdir=$(cd "$2" 2>/dev/null && pwd -P) || { echo "workdir not found: $2" >&2; exit 2; }
  [ -f "$3" ] && prompt=$(cat "$3") && [ -n "$prompt" ] || { echo "brief missing, unreadable or empty: $3" >&2; exit 2; }
  brief=$(absolute_path "$3")
  guard=$4
  case "$worker" in
    codex) case "$guard" in read-only|workspace-write) ;; *) echo "codex guard must be read-only or workspace-write" >&2; exit 2 ;; esac ;;
    opencode|agy|claude) [ -f "$guard" ] || { echo "guard not found: $guard" >&2; exit 2; }; guard=$(absolute_path "$guard") ;;
    *) echo "unknown worker: $worker (opencode | agy | codex | claude)" >&2; exit 2 ;;
  esac

  local log_dir log run_name n
  log_dir=${ORCH_LOG_DIR:-$PWD/logs}
  mkdir -p "$log_dir" && log_dir=$(cd "$log_dir" && pwd -P) && [ -w "$log_dir" ] || { echo "log dir missing or not writable: $log_dir" >&2; exit 2; }
  # Claim the log with noclobber, so two launches can never share a log or a fix number.
  if [ -z "$resume_id" ]; then
    run_name=$title
    (set -C; : >"$log_dir/$run_name.log") 2>/dev/null || {
      echo "a run titled '$title' already has a log in $log_dir: pick a new title, or pass a resume-id" >&2
      exit 2
    }
  else
    n=1
    until (set -C; : >"$log_dir/$title.fix$n.log") 2>/dev/null; do
      [ -e "$log_dir/$title.fix$n.log" ] || { echo "cannot create $log_dir/$title.fix$n.log" >&2; exit 2; }
      n=$((n + 1))
    done
    run_name="$title.fix$n"
  fi
  log="$log_dir/$run_name.log"
  # From here on the log exists, so every failure must end it with an exit marker for the watcher.
  setup_failed() {
    printf 'run-worker: exit=2 setup failed: %s\n' "$1" >>"$log"
    echo "$1" >&2
    exit 2
  }

  local model=${WORKER_MODEL:-} effort=${WORKER_EFFORT:-}
  local cmd=()
  case "$worker" in
    opencode)
      # --standalone: without it, opencode 2.x attaches to a shared background service that has its
      # own working directory, so the worker edits there instead of <workdir> (tested 2.0.32).
      cmd=(env OPENCODE_CONFIG="$guard" opencode run --standalone --auto --title "$title")
      [ -n "$model" ] && cmd+=(-m "$model")
      [ -n "$resume_id" ] && cmd+=(-s "$resume_id")
      cmd+=("$prompt")
      ;;
    agy)
      local settings="$log_dir/$run_name.agy-settings.json"
      # Substituted inside parsed JSON strings, so a path holding '&', '#' or '"' can't corrupt it.
      python3 - "$guard" "$workdir" >"$settings" <<'PY' || setup_failed "cannot render agy guard $guard"
import json, sys
def render(node):
    if isinstance(node, str):
        return node.replace("__ROOT__", sys.argv[2])
    if isinstance(node, list):
        return [render(item) for item in node]
    if isinstance(node, dict):
        return {key: render(value) for key, value in node.items()}
    return node
print(json.dumps(render(json.load(open(sys.argv[1]))), indent=2))
PY
      cmd=(agy -p "$prompt" --settings "$settings" --output-format stream-json
        --print-timeout "${WORKER_TIMEOUT:-90m}")
      [ -n "$model" ] && cmd+=(--model "$model")
      [ -n "$effort" ] && cmd+=(--effort "$effort")
      [ -n "$resume_id" ] && cmd+=(--conversation "$resume_id")
      ;;
    codex)
      # resume takes neither -s nor -C, so the sandbox is set by config key and the dir by cd.
      # --ignore-user-config keeps user hooks and plugin syncs out of the worker (auth still loads).
      cmd=(codex exec)
      [ -n "$resume_id" ] && cmd+=(resume "$resume_id")
      cmd+=(-c "sandbox_mode=\"$guard\"" --ignore-user-config --skip-git-repo-check --json
        -o "$log_dir/$run_name.last.md")
      [ -n "$model" ] && cmd+=(-m "$model")
      [ -n "$effort" ] && cmd+=(-c "model_reasoning_effort=\"$effort\"")
      cmd+=("$prompt")
      ;;
    claude)
      # --setting-sources project: the owner's user-level hooks and plugins stay out of the worker.
      cmd=(claude -p "$prompt" --settings "$guard" --setting-sources project
        --permission-mode dontAsk --output-format stream-json --verbose)
      [ -n "$model" ] && cmd+=(--model "$model")
      [ -n "$resume_id" ] && cmd+=(--resume "$resume_id")
      ;;
  esac

  local fingerprint_before fingerprint_after version status
  fingerprint_before=$(main_checkout_fingerprint "$workdir")
  version=$("$worker" --version 2>/dev/null | head -n 1)
  cd "$workdir" || setup_failed "cannot cd into $workdir"
  echo "run-worker: start $(date '+%F %T') worker=$worker version=$version model=${model:-default} dir=$workdir brief=$brief resume=${resume_id:-new}" >"$log"
  # stdin from /dev/null: codex exec appends piped stdin to the prompt and waits on it forever.
  # Run the worker in the background and wait, so a TERM/INT/HUP to the runner reaches this trap at
  # once: it stops the worker and still ends the log with an exit marker for the watcher.
  "${cmd[@]}" </dev/null >>"$log" 2>&1 &
  local worker_pid=$!
  trap 'kill -TERM "$worker_pid" 2>/dev/null; wait "$worker_pid" 2>/dev/null; printf "\nrun-worker: exit=143 stopped by signal %s\n" "$(date "+%F %T")" >>"$log"; exit 143' TERM INT HUP
  # Sleep freezes timers and network: a run that "hangs overnight" is often a sleeping laptop.
  command -v caffeinate >/dev/null 2>&1 && caffeinate -i -w "$worker_pid" &
  wait "$worker_pid"
  status=$?
  trap - TERM INT HUP
  # The other workers log their session id in their JSON events; opencode's text output doesn't.
  if [ "$worker" = opencode ] && [ -z "$resume_id" ]; then
    printf '\nrun-worker: session=%s\n' "$(opencode session list 2>/dev/null | awk -F'\t' -v t="$title" '$2 == t { print $1; exit }')" >>"$log"
  fi
  fingerprint_after=$(main_checkout_fingerprint "$workdir")
  if [ "$fingerprint_before" != "$fingerprint_after" ]; then
    printf '\nrun-worker: WARNING main checkout changed during this run (HEAD or git status). The worker may have edited outside %s; inspect it.\n' "$workdir" >>"$log"
  fi
  # Leading newline: worker output that lacks a final newline must not swallow the marker.
  printf '\nrun-worker: exit=%s end %s\n' "$status" "$(date '+%F %T')" >>"$log"
  return "$status"
}

main "$@"; exit
