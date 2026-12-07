#!/usr/bin/env bash
# Token-free tests for run-worker.sh: fake worker binaries on PATH record their arguments and
# misbehave on purpose. Run: bash tests/test_run_worker.sh
set -u
RUNNER="$(cd "$(dirname "$0")/.." && pwd)/skills/agent-orchestration/scripts/run-worker.sh"
SANDBOX=$(mktemp -d)
trap 'rm -rf "$SANDBOX"' EXIT
failures=0

check() {
  local description=$1; shift
  if "$@"; then echo "ok   $description"; else echo "FAIL $description"; failures=$((failures + 1)); fi
}

mkdir -p "$SANDBOX/bin" "$SANDBOX/orch"
# Every fake worker records its argv and env, then does whatever FAKE_ACTION says.
for worker in opencode agy codex claude; do
  cat >"$SANDBOX/bin/$worker" <<'EOF'
#!/usr/bin/env bash
[ "${1:-}" = "--version" ] && { echo "fake 0.0"; exit 0; }
[ "${1:-}" = "session" ] && { printf 'ses_fake123\t%s\tdate\n' "$FAKE_TITLE"; exit 0; }
printf '%s\n' "$@" >"$FAKE_ARGS"
echo "OPENCODE_CONFIG=${OPENCODE_CONFIG:-}" >>"$FAKE_ARGS"
eval "${FAKE_ACTION:-true}"
EOF
  chmod +x "$SANDBOX/bin/$worker"
done
export PATH="$SANDBOX/bin:$PATH" FAKE_ARGS="$SANDBOX/args" ORCH_LOG_DIR="$SANDBOX/orch/logs"

git init -q -b main "$SANDBOX/repo"
echo original >"$SANDBOX/repo/file.txt"
git -C "$SANDBOX/repo" add -A
git -C "$SANDBOX/repo" -c user.name=t -c user.email=t@example.invalid commit -q -m init
git -C "$SANDBOX/repo" worktree add -q "$SANDBOX/wt" -b task main
echo "# brief" >"$SANDBOX/orch/brief.md"
echo '{"permission": {}}' >"$SANDBOX/orch/guard.json"
printf '{"trustedWorkspaces": ["__ROOT__"], "permissions": {"deny": ["write_file(__ROOT__/tests/)"]}}' >"$SANDBOX/orch/agy.json"
cd "$SANDBOX/orch" || exit 1

run() { "$RUNNER" "$@" >/dev/null 2>&1; }

check "rejects an unknown worker" bash -c "! '$RUNNER' gemini '$SANDBOX/wt' brief.md guard.json t1 2>/dev/null"
check "rejects a missing brief" bash -c "! '$RUNNER' codex '$SANDBOX/wt' nope.md read-only t2 2>/dev/null"
check "rejects a codex guard that disables the sandbox" bash -c "! '$RUNNER' codex '$SANDBOX/wt' brief.md danger-full-access t3 2>/dev/null"

FAKE_ACTION='exit 7' run codex "$SANDBOX/wt" brief.md read-only failing
check "returns the worker's exit status" test $? -eq 7
check "logs the worker's exit status" grep -q '^run-worker: exit=7 ' logs/failing.log

run codex "$SANDBOX/wt" brief.md read-only reused
check "refuses to reuse a title for a new run" bash -c "! '$RUNNER' codex '$SANDBOX/wt' brief.md read-only reused 2>/dev/null"
run codex "$SANDBOX/wt" brief.md read-only reused thread-1
run codex "$SANDBOX/wt" brief.md read-only reused thread-1
check "numbers fix rounds .fix1, .fix2" test -f logs/reused.fix1.log -a -f logs/reused.fix2.log
check "codex resume passes the thread id after 'resume'" grep -qx 'thread-1' "$FAKE_ARGS"
check "codex sets the sandbox by config key" grep -qx 'sandbox_mode="read-only"' "$FAKE_ARGS"

FAKE_ACTION="echo tampered >>'$SANDBOX/repo/file.txt'" run codex "$SANDBOX/wt" brief.md workspace-write escaped
check "warns when the main checkout changes during a worktree run" grep -q '^run-worker: WARNING main checkout changed' logs/escaped.log
git -C "$SANDBOX/repo" checkout -q -- file.txt

FAKE_ACTION="echo edit >>'$SANDBOX/repo/file.txt'" run codex "$SANDBOX/repo" brief.md workspace-write in-main
check "stays quiet when the run is meant to edit the main checkout" bash -c "! grep -q WARNING logs/in-main.log"
git -C "$SANDBOX/repo" checkout -q -- file.txt

FAKE_TITLE=oc run opencode "$SANDBOX/wt" brief.md guard.json oc
check "opencode gets the guard through OPENCODE_CONFIG" grep -qx "OPENCODE_CONFIG=$(pwd -P)/guard.json" "$FAKE_ARGS"
check "opencode runs standalone" grep -qx -- '--standalone' "$FAKE_ARGS"
check "opencode logs its session id" grep -qx 'run-worker: session=ses_fake123' logs/oc.log

mkdir -p "$SANDBOX/odd & #dir"
git -C "$SANDBOX/repo" worktree add -q "$SANDBOX/odd & #dir/wt" -b odd main
run agy "$SANDBOX/odd & #dir/wt" brief.md agy.json agy-odd
rendered="$(pwd -P)/logs/agy-odd.agy-settings.json"
check "agy guard renders valid JSON for a path with '&' and '#'" python3 -c "import json,sys; d=json.load(open(sys.argv[1])); assert d['trustedWorkspaces'][0].endswith('odd & #dir/wt'), d" "$rendered"
check "agy gets the rendered guard through --settings" grep -qx "$rendered" "$FAKE_ARGS"

FAKE_ACTION='printf "no trailing newline"' run codex "$SANDBOX/wt" brief.md read-only no-newline
check "exit marker stays on its own line after output without a newline" grep -q '^run-worker: exit=0 ' logs/no-newline.log

check "rejects a title that escapes the log dir" bash -c "! '$RUNNER' codex '$SANDBOX/wt' brief.md read-only ../outside 2>/dev/null"
check "writes nothing outside the log dir for a bad title" test ! -e "$SANDBOX/orch/outside.log"
: >empty.md
check "rejects an empty brief" bash -c "! '$RUNNER' codex '$SANDBOX/wt' empty.md read-only t-empty 2>/dev/null"
cp brief.md unreadable.md; chmod 000 unreadable.md
check "rejects an unreadable brief" bash -c "! '$RUNNER' codex '$SANDBOX/wt' unreadable.md read-only t-unreadable 2>/dev/null"
chmod 600 unreadable.md

echo '{ not json' >broken.json
run agy "$SANDBOX/wt" brief.md broken.json agy-broken
check "a setup failure after the log exists still ends it with an exit marker" grep -q '^run-worker: exit=2 setup failed' logs/agy-broken.log

mkdir -p readonly-logs && chmod 555 readonly-logs
ORCH_LOG_DIR="$SANDBOX/orch/readonly-logs" "$RUNNER" codex "$SANDBOX/wt" brief.md read-only t-ro thread-1 >/dev/null 2>&1 &
pid=$!; ( sleep 5; kill "$pid" 2>/dev/null ) & watchdog=$!
wait "$pid"; status=$?; kill "$watchdog" 2>/dev/null; wait "$watchdog" 2>/dev/null
check "an unwritable log dir fails fast instead of looping" test "$status" -eq 2
chmod 755 readonly-logs

mkdir -p "$SANDBOX/repo/pkg"
FAKE_ACTION="echo edit >>'$SANDBOX/repo/pkg/f.txt'" run codex "$SANDBOX/repo/pkg" brief.md workspace-write in-subdir
check "stays quiet when the workdir is a subdirectory of the main checkout" bash -c "! grep -q WARNING logs/in-subdir.log"
rm -rf "$SANDBOX/repo/pkg"

FAKE_ACTION='sleep 30' "$RUNNER" codex "$SANDBOX/wt" brief.md read-only stopped >/dev/null 2>&1 &
runner_pid=$!; sleep 1; kill -TERM "$runner_pid"; wait "$runner_pid"; stop_status=$?
check "a stopped run returns 143" test "$stop_status" -eq 143
check "a stopped run still ends its log with an exit marker" grep -q '^run-worker: exit=143 stopped by signal' logs/stopped.log

run claude "$SANDBOX/wt" brief.md guard.json cl
check "claude never prompts (dontAsk)" grep -qx 'dontAsk' "$FAKE_ARGS"
check "claude skips user-level settings" grep -qx 'project' "$FAKE_ARGS"

echo
[ "$failures" -eq 0 ] && echo "all passed" || { echo "$failures failed"; exit 1; }
