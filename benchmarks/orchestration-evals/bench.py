#!/usr/bin/env python3
"""Benchmark: the agent-orchestration evals with no skill, an earlier version and the current one.

  bench.py run    <data-dir> [options]   run every eval for every arm; finished results are kept, not rerun
  bench.py report <data-dir>             print aggregate results as markdown

An arm is NAME=SOURCE, where SOURCE is `none` (no skill loaded), `.` (this working tree) or a git revision.
All arms use the evals from this working tree, so only the skill differs.

Each run starts a full Claude Code session on your own account: see the README for the cost. Transcripts and
reports stay in <data-dir>; only `report` output is meant for publishing. Needs: claude, git, python3 3.8+.
"""
import argparse
import concurrent.futures
import io
import json
import shutil
import subprocess
import sys
import tarfile
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
SKILL = "skills/agent-orchestration"
DEFAULT_ARMS = ["none=none", "previous=a2fb1d2", "current=."]
TOOLS = ["Write", "Edit", "Bash", "WebFetch"]


def parse_arm(text):
    name, sep, source = text.partition("=")
    if not (name and sep and source) or "--" in name or "/" in name:
        raise argparse.ArgumentTypeError(f"expected NAME=SOURCE, got {text!r}")
    return name, source


def place_skill(source, plugin):
    """Put the skill from `source` into the plugin folder, without its evals."""
    if source == "none":
        return
    target = plugin / SKILL
    if source == ".":
        shutil.copytree(REPO / SKILL, target)
    else:
        archive = subprocess.run(["git", "-C", str(REPO), "archive", source, SKILL], check=True, stdout=subprocess.PIPE)
        with tarfile.open(fileobj=io.BytesIO(archive.stdout)) as tar:
            # Python 3.12+ wants a filter named; older versions don't have the argument.
            tar.extractall(plugin, **({"filter": "data"} if hasattr(tarfile, "data_filter") else {}))
    shutil.rmtree(target / "evals", ignore_errors=True)


def run_one(data, arm, source, case, runs):
    key = f"{arm}--{case}"
    result = data / f"{key}.json"
    if result.exists():
        return f"{key}: kept"
    plugin = data / "plugins" / key
    shutil.rmtree(plugin, ignore_errors=True)
    (plugin / ".claude-plugin").mkdir(parents=True)
    manifest = {"name": f"bench-{arm}", "version": "0.0.1", "description": "eval copy"}
    (plugin / ".claude-plugin/plugin.json").write_text(json.dumps(manifest))
    place_skill(source, plugin)
    shutil.copytree(REPO / SKILL / "evals" / case, plugin / "evals" / case)
    partial = data / f"{key}.partial.json"
    command = ["claude", "plugin", "eval", ".", "--trust-plugin", "--scaffold", "--no-publish", "--ablation", "none",
               "--runs", str(runs), "-j", str(runs), "--allow-tools", *TOOLS,
               "--output-dir", str(data / "reports" / key), "--json", str(partial)]
    with open(data / f"{key}.log", "w") as log:
        subprocess.run(command, cwd=plugin, stdin=subprocess.DEVNULL, stdout=log, stderr=log)
    # Exit code 1 only means a check failed, so judge the run by its result file.
    if not partial.exists():
        return f"{key}: FAILED, see {key}.log"
    errors = [r["error"] for r in runs_of(json.loads(partial.read_text())) if r["error"]]
    if errors:
        return f"{key}: FAILED, {errors[0][:120]}"
    partial.rename(result)
    return f"{key}: done"


def runs_of(result):
    return [run for case in result["cases"] for run in case["arms"]["with"]]


def load(data):
    """{arm: {case: [run, ...]}} from the finished result files."""
    results = {}
    for path in sorted(data.glob("*--*.json")):
        if path.name.endswith(".partial.json"):
            continue
        arm, case = path.stem.split("--", 1)
        results.setdefault(arm, {})[case] = runs_of(json.loads(path.read_text()))
    return results


def tally(runs):
    checks = [grader["passed"] for run in runs for grader in run["graders"]]
    return sum(checks), len(checks)


def report(results, arms):
    cases = sorted({case for arm in arms for case in results[arm]})
    lines = ["| Eval | " + " | ".join(arms) + " |", "|---|" + "---|" * len(arms)]
    totals = {arm: [0, 0] for arm in arms}
    for case in cases:
        cells = []
        for arm in arms:
            if case not in results[arm]:
                cells.append("not run")
                continue
            passed, total = tally(results[arm][case])
            totals[arm][0] += passed
            totals[arm][1] += total
            cells.append(f"{passed}/{total}")
        lines.append(f"| {case} | " + " | ".join(cells) + " |")
    lines.append("| **All checks** | " + " | ".join(
        f"**{p}/{t} ({p / t:.0%})**" if t else "not run" for p, t in totals.values()) + " |")
    for label, field, form in (("Mean cost per run", "costUsd", "${:.2f}"), ("Mean time per run", "durationSeconds", "{:.0f}s")):
        cells = []
        for arm in arms:
            values = [run[field] for runs in results[arm].values() for run in runs]
            cells.append(form.format(sum(values) / len(values)))
        lines.append(f"| {label} | " + " | ".join(cells) + " |")
    lines += ["", "Checks that failed:", "", "| Eval | Check | " + " | ".join(arms) + " |", "|---|---|" + "---|" * len(arms)]
    for case in cases:
        failed = {}
        for arm in arms:
            for run in results[arm].get(case, []):
                for grader in run["graders"]:
                    if not grader["passed"]:
                        failed.setdefault(grader["name"], dict.fromkeys(arms, 0))[arm] += 1
        for name, counts in sorted(failed.items()):
            cells = [f"{counts[arm]} of {len(results[arm].get(case, []))}" for arm in arms]
            lines.append(f"| {case} | `{name}` | " + " | ".join(cells) + " |")
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    run = commands.add_parser("run")
    run.add_argument("data", type=Path)
    run.add_argument("--arm", action="append", type=parse_arm, help=f"default: {' '.join(DEFAULT_ARMS)}")
    run.add_argument("--case", action="append", help="eval folder name; default: all")
    run.add_argument("--runs", type=int, default=2, help="runs per eval and arm (default 2), started together")
    run.add_argument("--jobs", type=int, default=3, help="evals at once (default 3); sessions at once = jobs x runs")
    commands.add_parser("report").add_argument("data", type=Path)
    args = parser.parse_args()

    if args.command == "report":
        results = load(args.data)
        if not results:
            sys.exit(f"no finished results in {args.data}")
        order = [arm.split("=")[0] for arm in DEFAULT_ARMS]
        print(report(results, sorted(results, key=lambda a: (order.index(a) if a in order else len(order), a))))
        return
    data = args.data.resolve()
    data.mkdir(parents=True, exist_ok=True)
    arms = args.arm or [parse_arm(arm) for arm in DEFAULT_ARMS]
    cases = args.case or sorted(p.name for p in (REPO / SKILL / "evals").iterdir() if p.is_dir())
    failed = False
    with concurrent.futures.ThreadPoolExecutor(args.jobs) as pool:
        jobs = [pool.submit(run_one, data, arm, source, case, args.runs) for case in cases for arm, source in arms]
        for job in concurrent.futures.as_completed(jobs):
            print(job.result(), flush=True)
            failed |= "FAILED" in job.result()
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
