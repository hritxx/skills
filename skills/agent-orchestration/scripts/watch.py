#!/usr/bin/env python3
"""watch.py <logs-dir> <run-name>... [--stall-minutes 15] [--interval 30] [--start-timeout-minutes 10]

Follow run-worker.sh logs (<logs-dir>/<run-name>.log) and print one line per state change:
STARTED, ERROR, RESULT (the agent reported its final event), STALLED, EXITED, MISSING.
Exits when every named run has exited or gone missing: 0 if all exited with exit=0, else 1.

Run it as a background task of the orchestrator so the harness wakes you on its output, instead of
polling logs yourself. Python, not bash: macOS ships bash 3.2, which has no associative arrays.
"""
import argparse
import json
import re
import sys
import time
from pathlib import Path

EXIT_MARKER = re.compile(r"^run-worker: exit=(\d+)")
PLAIN_ERROR = re.compile(r"^(AGY_ERROR.*|error: .*|Error: .*|run-worker: WARNING.*)")


def event_error(event):
    """An error message from a worker's JSON event, or None. Covers agy, codex and claude formats."""
    if event.get("status") == "ERROR":
        return json.dumps(event)[:200]
    kind = event.get("type")
    if kind in ("error", "turn.failed"):
        return json.dumps(event)[:200]
    if kind == "result" and event.get("is_error"):
        return f"result is_error: {str(event.get('result', ''))[:160]}"
    return None


def is_final_event(event):
    return event.get("event") == "result" or event.get("type") in ("result", "turn.completed")


class Run:
    def __init__(self, log_path):
        self.log_path = log_path
        self.offset = 0
        self.partial_line = ""
        self.last_growth = time.time()
        self.started = self.stalled = self.saw_result = False
        self.exit_code = None
        self.missing = False

    @property
    def done(self):
        return self.exit_code is not None or self.missing

    def read_new_lines(self):
        with open(self.log_path, "rb") as log:
            log.seek(self.offset)
            chunk = log.read()
        if not chunk:
            return []
        self.offset += len(chunk)
        self.last_growth = time.time()
        self.stalled = False
        text = self.partial_line + chunk.decode("utf-8", errors="replace")
        lines = text.split("\n")
        self.partial_line = lines.pop()
        return lines


def report(state, name, detail=""):
    print(f"{state} {name} {detail}".rstrip(), flush=True)


def poll(name, run, stall_seconds):
    for line in run.read_new_lines():
        line = line.strip()
        if not line:
            continue
        if not run.started:
            run.started = True
            report("STARTED", name, line[:160])
        marker = EXIT_MARKER.match(line)
        if marker:
            run.exit_code = int(marker.group(1))
            report("EXITED", name, line)
            continue
        plain_error = PLAIN_ERROR.match(line)
        if plain_error:
            report("ERROR", name, plain_error.group(1)[:200])
            continue
        if not line.startswith("{"):
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if not isinstance(event, dict):
            continue
        error = event_error(event)
        if error:
            report("ERROR", name, error)
        if is_final_event(event) and not run.saw_result:
            run.saw_result = True
            report("RESULT", name, "final event seen; waiting for the runner's exit marker")
    if run.started and not run.done and not run.stalled and time.time() - run.last_growth > stall_seconds:
        run.stalled = True
        hint = " (final event seen but no exit marker: was the runner killed?)" if run.saw_result else ""
        report("STALLED", name, f"no output for {stall_seconds // 60}m{hint}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("logs_dir")
    parser.add_argument("run_names", nargs="+", help="log file names without .log, e.g. 12-login or 12-login.fix1")
    parser.add_argument("--stall-minutes", type=int, default=15)
    parser.add_argument("--interval", type=int, default=30, help="seconds between checks")
    parser.add_argument("--start-timeout-minutes", type=int, default=10)
    args = parser.parse_args()

    logs_dir = Path(args.logs_dir)
    runs = {name: Run(logs_dir / f"{name}.log") for name in args.run_names}
    began = time.time()
    while not all(run.done for run in runs.values()):
        for name, run in runs.items():
            if run.done:
                continue
            if run.log_path.exists():
                poll(name, run, args.stall_minutes * 60)
            if run.started or run.done:
                continue
            if time.time() - began > args.start_timeout_minutes * 60:
                run.missing = True
                report("MISSING", name, f"no output in {run.log_path} after {args.start_timeout_minutes}m")
        if not all(run.done for run in runs.values()):
            time.sleep(args.interval)
    failed = [name for name, run in runs.items() if run.missing or run.exit_code != 0]
    report("ALL_DONE", "", f"failed: {', '.join(failed)}" if failed else "all exit=0")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
