#!/usr/bin/env python3
"""Benchmark: a session-handoff doc vs Claude Code's own /compact summary, from the same context.

  bench.py fork   <data-dir> <session.jsonl>...   fork each session twice: /compact, and a handoff doc
  bench.py quiz   <data-dir>                      the judge writes a resume quiz per session from its transcript
  bench.py answer <data-dir>                      one fresh reader answers each quiz from each doc alone
  bench.py grade  <data-dir>                      the judge grades both answer sets blind (labels shuffled)
  bench.py report <data-dir>                      prints aggregate results as markdown
  bench.py economics <data-dir> <session.jsonl>...  token cost of writing each doc and of the turns after it

Both conditions run on a fork of the identical session with tools denied, so neither can look at today's
disk: the handoff skill's "verify on disk" step is deliberately disabled, which understates it.
Raw transcripts, docs and quizzes stay in <data-dir>; only `report` output is meant for publishing.
Run one command at a time per <data-dir>: each removes the Claude Code session files it creates, and a
second run would lose its sessions to the first one's cleanup.
The judge (quiz writer and grader) is agy on a Gemini model: a different model family from the Claude
writer and reader, and a separate quota. Needs: claude, agy 1.5+, python3 3.8+.
"""
import collections
import contextlib
import json
import random
import re
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HANDOFF_SKILL = Path(__file__).resolve().parents[2] / "skills/session-handoff/SKILL.md"
READER_MODEL = "haiku"
JUDGE_MODEL = "gemini-4-hydrogen-high"
JUDGE_TIMEOUT = "30m"
CONDITIONS = ("compact", "handoff")
CATEGORIES = ("next", "identifiers", "decisions", "gotchas", "user")
QUESTIONS_PER_CATEGORY = 3
TRANSCRIPT_SNIPPET_CHARS = 400

HANDOFF_PROMPT = """Your context is about to be cleared and a fresh agent will continue this work.
Write the handoff doc for this session now, following the skill below exactly. You cannot run any tools in
this turn: describe the state from this conversation alone, and mark as unverified anything you would
normally re-check on disk. Reply with the handoff doc only, as markdown, and nothing else.

<skill>
{skill}
</skill>"""

QUIZ_PROMPT = """Read the session transcript at {transcript} (line-numbered; long tool output is truncated).
A fresh agent will take over this work exactly where the transcript ends, knowing nothing else.
Write 15 questions it must answer correctly to continue without mistakes, 3 per category:
- next: the next action and the exact in-progress state at the end
- identifiers: exact paths, commands, branch names, SHAs, URLs, ports, env var names that the next step needs
- decisions: choices made and the reason for each
- gotchas: approaches that failed and why, or traps to avoid
- user: the user's standing instructions, preferences, and open questions waiting on them
Each answer must be short, checkable, and supported by the transcript; prefer facts from the later part.
Reply with a JSON array only: [{{"id": "q1", "category": "next", "question": "...", "answer": "...", "evidence_lines": "1201-1210"}}]"""

READER_PROMPT = """Below is the only record left by a previous agent session. Using ONLY this document, answer each
question. If the document does not contain the answer, reply exactly UNKNOWN for that question. Do not guess.
Reply with a JSON object only: {{"q1": "answer", ...}}

<document>
{document}
</document>

<questions>
{questions}
</questions>"""

GRADE_PROMPT = """Grade two candidate answer sets against a reference, question by question. You don't know where the
candidates came from; judge only meaning against the reference answer.
Score each candidate answer: "correct" (matches the reference in substance), "partial" (right but incomplete
or imprecise in a way that matters), "unknown" (said UNKNOWN or gave no answer), "wrong" (states something that
contradicts the reference or invents a fact).
Reply with a JSON object only: {{"q1": {{"X": "correct", "Y": "unknown"}}, ...}}

<reference>
{reference}
</reference>
<candidate_X>
{x}
</candidate_X>
<candidate_Y>
{y}
</candidate_Y>"""

POINTS = {"correct": 1.0, "partial": 0.5, "unknown": 0.0, "wrong": 0.0}

OK_PROMPT = "Reply with the single word OK."
RESUME_FROM_HANDOFF_PROMPT = """You are taking over this work from the handoff doc below. Reply with the single word OK.

{doc}"""
USAGE_FIELDS = ("inputTokens", "cacheReadInputTokens", "cacheCreationInputTokens", "outputTokens", "costUSD")


def project_slug(path):
    """Claude Code keys a project's sessions by its working directory with every non-alphanumeric made '-'."""
    return re.sub(r"[^A-Za-z0-9]", "-", str(path))


def bench_project_dir(data_dir):
    """Where Claude Code stores the sessions the benchmark runs from <data-dir>/cwd."""
    return Path.home() / ".claude/projects" / project_slug((data_dir / "cwd").resolve())


@contextlib.contextmanager
def sessions_removed_after(project_dir):
    """Copied sources, forks and reader runs are full private transcripts; whatever appears in project_dir during
    the block (session files and their per-session folders) is deleted when it ends, failed or not, so the
    transcripts stay only in <data-dir>."""
    before = set(project_dir.iterdir())
    try:
        yield
    finally:
        for created in set(project_dir.iterdir()) - before:
            if created.is_dir():
                shutil.rmtree(created, ignore_errors=True)
            else:
                created.unlink(missing_ok=True)


CLAUDE_ATTEMPTS = 3
CLAUDE_TIMEOUT_SECONDS = 30 * 60


def claude_reply_ok(reply):
    """An API error can arrive inside a zero exit; its text must never be saved as a doc or an answer set."""
    return isinstance(reply, dict) and not reply.get("is_error") and isinstance(reply.get("result"), str)


def run_claude(prompt, cwd, extra_args):
    """claude -p reports its errors as JSON on stdout with exit 1; overloads pass, so retry with a pause."""
    for attempt in range(1, CLAUDE_ATTEMPTS + 1):
        started = time.time()
        try:
            completed = subprocess.run(["claude", "-p", prompt, "--setting-sources", "project", "--output-format", "json"]
                                       + extra_args, cwd=cwd, capture_output=True, text=True, stdin=subprocess.DEVNULL,
                                       timeout=CLAUDE_TIMEOUT_SECONDS)
        except subprocess.TimeoutExpired:
            print(f"claude attempt {attempt} timed out after {CLAUDE_TIMEOUT_SECONDS}s", file=sys.stderr)
            continue
        if completed.returncode == 0:
            try:
                reply = json.loads(completed.stdout)
            except json.JSONDecodeError:
                reply = None
            if claude_reply_ok(reply):
                return reply, round(time.time() - started, 1)
        print(f"claude attempt {attempt} failed ({completed.returncode}): {(completed.stdout or completed.stderr)[-300:]}", file=sys.stderr)
        if attempt < CLAUDE_ATTEMPTS:
            time.sleep(30 * attempt)
    raise RuntimeError(f"claude failed {CLAUDE_ATTEMPTS} times")


@contextlib.contextmanager
def judge_workdir(visible_files):
    """A temporary folder outside <data-dir> holding only what this judge step may read: the case folder also
    holds both docs and both answer sets, and a judge that can reach them is no longer blind."""
    with tempfile.TemporaryDirectory(prefix="bench-judge-") as directory:
        workdir = Path(directory).resolve()
        for visible_file in visible_files:
            shutil.copy(visible_file, workdir / visible_file.name)
        yield workdir


def run_judge(prompt, workdir, out_file, accept):
    """agy, read-only, inside <workdir> only; returns the first JSON value in its reply that `accept` takes."""
    # sed is denied because `sed -i` writes; head/tail/grep/nl cover reading by line.
    guard = {"toolPermission": "request-review", "allowNonWorkspaceAccess": False, "trustedWorkspaces": [str(workdir)],
             "permissions": {"allow": ["command(cat)", "command(head)", "command(tail)", "command(grep)",
                                       "command(wc)", "command(nl)"],
                             "deny": [f"write_file({workdir}/)", "read_url(*)", "command(git)", "command(rm)",
                                      "command(sed)"]}}
    settings = workdir / "judge-settings.json"
    settings.write_text(json.dumps(guard))
    completed = subprocess.run(["agy", "-p", prompt, "--model", JUDGE_MODEL, "--settings", str(settings),
                                "--output-format", "stream-json", "--print-timeout", JUDGE_TIMEOUT],
                               cwd=workdir, capture_output=True, text=True, stdin=subprocess.DEVNULL)
    out_file.write_text(completed.stdout)
    # agy exits 0 on a timeout with partial output, so success is the final result event, not the exit code.
    for line in reversed(completed.stdout.splitlines()):
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if isinstance(event, dict) and event.get("event") == "result":
            result_event = event.get("result") or {}
            if result_event.get("status") != "SUCCESS":
                raise RuntimeError(f"agy judge did not succeed: {str(result_event)[:400]}")
            return parse_json_reply(result_event.get("response", ""), accept)
    raise RuntimeError(f"agy judge ended without a result event (exit {completed.returncode}): {completed.stderr[-400:]}")


def is_quiz_shape(value):
    return isinstance(value, list) and len(value) > 0 and all(isinstance(item, dict) for item in value)


def is_object(value):
    return isinstance(value, dict)


def answers_for(quiz):
    """Accept only an object answering exactly this quiz, so an example object echoed in prose is skipped."""
    quiz_ids = {item["id"] for item in quiz}
    return lambda value: isinstance(value, dict) and set(value) == quiz_ids


def parse_json_reply(text, accept):
    """Models wrap JSON in prose or a code fence, and the prose can hold brackets ("lines [1201, 1210]"), so
    return the first JSON value that `accept` takes, decoding from every opening bracket in turn."""
    decoder = json.JSONDecoder()
    for position, character in enumerate(text):
        if character not in "{[":
            continue
        try:
            value, _ = decoder.raw_decode(text, position)
        except json.JSONDecodeError:
            continue
        if accept(value):
            return value
    raise ValueError(f"no accepted JSON value in reply: {text[:200]!r}")


def session_entries(session_file):
    entries = []
    for line in session_file.read_text(errors="replace").splitlines():
        try:
            entry = json.loads(line)
        except json.JSONDecodeError:
            continue
        if isinstance(entry, dict):
            entries.append(entry)
    return entries


def compact_summary(fork_file, source_file):
    """A fork keeps the uuids of the entries it copies from the source, older compact summaries included, and
    may copy only part of the history; so this /compact's summary is a flagged entry whose uuid the source
    lacks. It must exist: a /compact that added none would otherwise be scored on a stale summary."""
    source_uuids = {entry.get("uuid") for entry in session_entries(source_file)}
    added = [entry for entry in session_entries(fork_file)
             if entry.get("isCompactSummary") is True and entry.get("uuid") not in source_uuids]
    if not added:
        raise RuntimeError(f"/compact added no summary to {fork_file}")
    content = added[-1]["message"]["content"]
    if isinstance(content, list):
        content = "\n".join(block.get("text", "") for block in content if isinstance(block, dict))
    return content


def usage_delta(after, before):
    """claude -p reports modelUsage per model, and on a resumed fork it is cumulative over the source session, so
    a run's own usage is its modelUsage minus the one reported just before it (a `/context` fork makes no API call)."""
    def totals(model_usage):
        return {field: sum(usage.get(field, 0) for usage in (model_usage or {}).values()) for field in USAGE_FIELDS}
    after_totals, before_totals = totals(after), totals(before)
    delta = {field: round(after_totals[field] - before_totals[field], 8) for field in USAGE_FIELDS}
    if any(value < 0 for value in delta.values()):
        raise ValueError(f"usage went down between runs, so they are not one session's history: {delta}")
    return delta


def session_model(session_file):
    """The model the main thread last answered with. Claude Code logs local replies as "<synthetic>", and older
    transcripts keep subagent turns inline (isSidechain), often on a cheaper model; skip both."""
    models = [(entry.get("message") or {}).get("model") for entry in session_entries(session_file)
              if entry.get("type") == "assistant" and not entry.get("isSidechain")]
    real_models = [model for model in models if isinstance(model, str) and model.startswith("claude-")]
    if not real_models:
        raise RuntimeError(f"no assistant model in {session_file}")
    return real_models[-1]


def context_tokens(usage):
    return usage["inputTokens"] + usage["cacheReadInputTokens"] + usage["cacheCreationInputTokens"]


def check_quiz(quiz):
    # Ids must be strings: the reader's JSON keys always are, so a numeric id could never be answered.
    fields = ("id", "category", "question", "answer")
    if not all(isinstance(item, dict) and all(isinstance(item.get(field), str) and item[field] for field in fields)
               for item in quiz):
        raise ValueError("malformed quiz: an item lacks a non-empty string id, category, question or answer")
    categories = collections.Counter(item["category"] for item in quiz)
    ids = {item["id"] for item in quiz}
    if categories != {category: QUESTIONS_PER_CATEGORY for category in CATEGORIES} or len(ids) != len(quiz):
        raise ValueError(f"malformed quiz: categories {dict(categories)}, {len(ids)} unique ids of {len(quiz)}")


def check_grades(graded, quiz):
    quiz_ids = {item["id"] for item in quiz}
    if set(graded) != quiz_ids:
        raise ValueError(f"grades cover {sorted(set(graded) ^ quiz_ids, key=str)} wrongly (missing or extra)")
    for qid, verdicts in graded.items():
        if not isinstance(verdicts, dict) or set(verdicts) != {"X", "Y"} or not set(verdicts.values()) <= set(POINTS):
            raise ValueError(f"bad verdicts for {qid}: {verdicts!r}")


def readable_transcript(session_file):
    """Main-thread messages as numbered lines; tool inputs and results cut to a snippet."""
    lines = []
    for raw in session_file.read_text(errors="replace").splitlines():
        try:
            entry = json.loads(raw)
        except json.JSONDecodeError:
            continue
        if not isinstance(entry, dict) or entry.get("type") not in ("user", "assistant") or entry.get("isSidechain"):
            continue
        content = (entry.get("message") or {}).get("content")
        blocks = [{"type": "text", "text": content}] if isinstance(content, str) else (content or [])
        for block in blocks:
            if not isinstance(block, dict):
                continue
            kind = block.get("type")
            if kind == "text":
                text = block.get("text") or ""
            elif kind == "tool_use":
                text = f"[tool {block.get('name')}] {json.dumps(block.get('input'))[:TRANSCRIPT_SNIPPET_CHARS]}"
            elif kind == "tool_result":
                tool_output = block.get("content")
                tool_output = tool_output if isinstance(tool_output, str) else json.dumps(tool_output)
                text = f"[result] {tool_output[:TRANSCRIPT_SNIPPET_CHARS]}"
            else:
                continue
            if text.strip():
                lines.append(f"{entry['type'].upper()}: {' '.join(text.split())}")
    return "\n".join(f"{number}\t{line}" for number, line in enumerate(lines, 1))


def command_fork(data_dir, sessions):
    workdir = data_dir / "cwd"
    workdir.mkdir(parents=True, exist_ok=True)
    project_dir = bench_project_dir(data_dir)
    project_dir.mkdir(parents=True, exist_ok=True)
    skill = HANDOFF_SKILL.read_text()
    for source in map(Path, sessions):
        case = data_dir / "cases" / source.stem
        case.mkdir(parents=True, exist_ok=True)
        if (case / "handoff.md").exists() and (case / "compact.md").exists():
            print(f"{source.stem}: already forked")
            continue
        (case / "transcript.txt").write_text(readable_transcript(source))
        denied = ["--resume", source.stem, "--fork-session", "--permission-mode", "dontAsk"]
        with sessions_removed_after(project_dir):
            if source.resolve() != (project_dir / source.name).resolve():
                shutil.copy(source, project_dir / source.name)
            compact_reply, compact_seconds = run_claude("/compact", workdir, denied)
            compact_doc = compact_summary(project_dir / f"{compact_reply['session_id']}.jsonl", source)
            handoff_reply, handoff_seconds = run_claude(HANDOFF_PROMPT.format(skill=skill), workdir, denied)
        (case / "compact.md").write_text(compact_doc)
        (case / "handoff.md").write_text(handoff_reply["result"])
        costs = {"compact": {"seconds": compact_seconds, "usage": compact_reply.get("usage"),
                             "cost_usd": compact_reply.get("total_cost_usd")},
                 "handoff": {"seconds": handoff_seconds, "usage": handoff_reply.get("usage"),
                             "cost_usd": handoff_reply.get("total_cost_usd")}}
        (case / "fork.json").write_text(json.dumps(costs, indent=1))
        print(f"{source.stem}: compact {compact_seconds}s, handoff {handoff_seconds}s")


def command_economics(data_dir, sessions):
    """Per session, on the session's own model: one turn on the full context, then each doc written in a session
    whose cache that turn warmed, as in a live session, then the first turn after each doc: its context is what
    every later turn re-reads. Forks of one source do not share a cache prefix (measured 2026-12-08: a second fork
    re-wrote all 184k tokens), so each condition gets its own fork and then continues it in place."""
    workdir = data_dir / "cwd"
    workdir.mkdir(parents=True, exist_ok=True)
    project_dir = bench_project_dir(data_dir)
    project_dir.mkdir(parents=True, exist_ok=True)
    skill = HANDOFF_SKILL.read_text()
    for source in map(Path, sessions):
        case = data_dir / "cases" / source.stem
        case.mkdir(parents=True, exist_ok=True)
        if (case / "economics.json").exists():
            print(f"{source.stem}: economics already measured")
            continue
        model_name = session_model(source)
        model_args = ["--model", model_name, "--permission-mode", "dontAsk"]
        fork_args = ["--resume", source.stem, "--fork-session"] + model_args
        # Each paid run's usage is saved as it arrives, so a late failure does not discard the earlier runs.
        usage_log = {}

        def measured_run(step, prompt, extra_args):
            reply, _ = run_claude(prompt, workdir, extra_args)
            usage_log[step] = reply["modelUsage"]
            (case / "economics.raw.json").write_text(json.dumps(usage_log, indent=1))
            return reply

        with sessions_removed_after(project_dir):
            if source.resolve() != (project_dir / source.name).resolve():
                shutil.copy(source, project_dir / source.name)
            measured_run("baseline", "/context", fork_args)
            handoff_cold = measured_run("handoff_cold", OK_PROMPT, fork_args)
            handoff_warm = measured_run("handoff_warm", OK_PROMPT, ["--resume", handoff_cold["session_id"]] + model_args)
            handoff = measured_run("handoff", HANDOFF_PROMPT.format(skill=skill),
                                   ["--resume", handoff_warm["session_id"]] + model_args)
            compact_cold = measured_run("compact_cold", OK_PROMPT, fork_args)
            compact = measured_run("compact", "/compact", ["--resume", compact_cold["session_id"]] + model_args)
            # Raises when /compact added no summary, which would otherwise be scored as a cheap compaction.
            compact_summary(project_dir / f"{compact['session_id']}.jsonl", source)
            measured_run("after_compact", OK_PROMPT, ["--resume", compact["session_id"]] + model_args)
            measured_run("after_handoff", RESUME_FROM_HANDOFF_PROMPT.format(doc=handoff["result"]), model_args)
        economics = {
            "model": model_name,
            "cold_turn": usage_delta(usage_log["handoff_cold"], usage_log["baseline"]),
            "warm_turn": usage_delta(usage_log["handoff_warm"], usage_log["handoff_cold"]),
            "handoff_write": usage_delta(usage_log["handoff"], usage_log["handoff_warm"]),
            "compact_write": usage_delta(usage_log["compact"], usage_log["compact_cold"]),
            "compact_resume_turn": usage_delta(usage_log["after_compact"], usage_log["compact"]),
            "handoff_resume_turn": usage_delta(usage_log["after_handoff"], {}),
        }
        (case / "economics.json").write_text(json.dumps(economics, indent=1))
        print(f"{source.stem}: economics measured")
    print_economics(data_dir)


def print_economics(data_dir):
    measured = [(number, json.loads((case / "economics.json").read_text()))
                for number, case in enumerate(cases(data_dir), 1) if (case / "economics.json").exists()]
    if not measured:
        return
    print("\n| Session | Write: /compact | Write: handoff | First turn after /compact | First turn after handoff "
          "| Next turn, not compacted | Same turn, cache expired |\n|---|---|---|---|---|---|---|")
    for number, economics in measured:
        cells = [f"${economics[step]['costUSD']:.2f} ({economics[step]['outputTokens']:,} out)"
                 for step in ("compact_write", "handoff_write")]
        cells += [f"${economics[step]['costUSD']:.2f} ({context_tokens(economics[step]):,} in context)"
                  for step in ("compact_resume_turn", "handoff_resume_turn", "warm_turn", "cold_turn")]
        print(f"| case {number} | " + " | ".join(cells) + " |")


def cases(data_dir):
    return sorted(path for path in (data_dir / "cases").iterdir() if path.is_dir())


def has_inputs(case, names, step):
    """A failed earlier step leaves a case half-built; skip it here rather than crash the cases after it."""
    missing = [name for name in names if not (case / name).exists()]
    if missing:
        print(f"{case.name}: {step} skipped, missing {', '.join(missing)}", file=sys.stderr)
    return not missing


def command_quiz(data_dir):
    for case in cases(data_dir):
        if (case / "quiz.json").exists() or not has_inputs(case, ["transcript.txt", "compact.md", "handoff.md"], "quiz"):
            continue
        with judge_workdir([case / "transcript.txt"]) as workdir:
            quiz = run_judge(QUIZ_PROMPT.format(transcript=workdir / "transcript.txt"), workdir, case / "quiz.raw.md",
                             is_quiz_shape)
        check_quiz(quiz)
        # Answers and grades for an earlier quiz share its ids but not its questions; never mix them.
        for stale in [case / "grades.json"] + [case / f"answers.{condition}.json" for condition in CONDITIONS]:
            stale.unlink(missing_ok=True)
        (case / "quiz.json").write_text(json.dumps(quiz, indent=1))
        print(f"{case.name}: quiz written")


def command_answer(data_dir):
    project_dir = bench_project_dir(data_dir)
    project_dir.mkdir(parents=True, exist_ok=True)
    for case in cases(data_dir):
        if not has_inputs(case, ["quiz.json", "compact.md", "handoff.md"], "answer"):
            continue
        quiz = json.loads((case / "quiz.json").read_text())
        questions = "\n".join(f"{item['id']}: {item['question']}" for item in quiz)
        for condition in CONDITIONS:
            out = case / f"answers.{condition}.json"
            if out.exists():
                continue
            prompt = READER_PROMPT.format(document=(case / f"{condition}.md").read_text(), questions=questions)
            with sessions_removed_after(project_dir):
                reply, _ = run_claude(prompt, data_dir / "cwd", ["--model", READER_MODEL, "--permission-mode", "dontAsk"])
            (case / f"answers.{condition}.raw.md").write_text(reply["result"])
            answers = parse_json_reply(reply["result"], answers_for(quiz))
            out.write_text(json.dumps(answers, indent=1))
            print(f"{case.name}: {condition} answered")


def command_grade(data_dir):
    for case in cases(data_dir):
        answer_files = [f"answers.{condition}.json" for condition in CONDITIONS]
        if (case / "grades.json").exists() or not has_inputs(case, ["quiz.json"] + answer_files, "grade"):
            continue
        quiz = json.loads((case / "quiz.json").read_text())
        reference = {item["id"]: {"question": item["question"], "answer": item["answer"]} for item in quiz}
        labels = list(CONDITIONS)
        random.Random(case.name).shuffle(labels)
        x, y = (json.loads((case / f"answers.{condition}.json").read_text()) for condition in labels)
        prompt = GRADE_PROMPT.format(reference=json.dumps(reference, indent=1), x=json.dumps(x, indent=1),
                                     y=json.dumps(y, indent=1))
        with judge_workdir([]) as workdir:
            graded = run_judge(prompt, workdir, case / "grades.raw.md", is_object)
        check_grades(graded, quiz)
        by_condition = {condition: {qid: verdicts[label] for qid, verdicts in graded.items()}
                        for condition, label in zip(labels, ("X", "Y"))}
        (case / "grades.json").write_text(json.dumps(by_condition, indent=1))
        print(f"{case.name}: graded")


def command_report(data_dir):
    rows, totals = [], {condition: [] for condition in CONDITIONS}
    categories = {}
    for number, case in enumerate(cases(data_dir), 1):
        if not has_inputs(case, ["grades.json", "quiz.json", "fork.json"], "report"):
            continue
        grades = json.loads((case / "grades.json").read_text())
        quiz = {item["id"]: item["category"] for item in json.loads((case / "quiz.json").read_text())}
        fork = json.loads((case / "fork.json").read_text())
        cells = []
        for condition in CONDITIONS:
            verdicts = grades[condition]
            score = sum(POINTS[verdict] for verdict in verdicts.values())
            wrong = sum(verdict == "wrong" for verdict in verdicts.values())
            words = len((case / f"{condition}.md").read_text().split())
            totals[condition].append((score, len(quiz), wrong, words, fork[condition]["seconds"]))
            for qid, verdict in verdicts.items():
                categories.setdefault((quiz[qid], condition), []).append(POINTS[verdict])
            cells.append(f"{score:.1f}/{len(quiz)} ({wrong} wrong, {words} words, {fork[condition]['seconds']:.0f}s)")
        rows.append(f"| case {number} | " + " | ".join(cells) + " |")
    if not rows:
        print_economics(data_dir)
        sys.exit("no graded cases to report")
    print("| Session | /compact summary | Handoff doc |\n|---|---|---|")
    print("\n".join(rows))
    summary = []
    for condition in CONDITIONS:
        score = sum(item[0] for item in totals[condition]) / sum(item[1] for item in totals[condition])
        summary.append(f"{score:.0%} correct, {sum(item[2] for item in totals[condition])} wrong, "
                       f"{sum(item[3] for item in totals[condition]) // len(totals[condition])} words avg")
    print("| **All** | " + " | ".join(summary) + " |\n")
    print("| Category | /compact | Handoff |\n|---|---|---|")
    for category in CATEGORIES:
        scores = [categories.get((category, condition), []) for condition in CONDITIONS]
        print(f"| {category} | " + " | ".join(f"{sum(s) / len(s):.0%}" if s else "n/a" for s in scores) + " |")
    print_economics(data_dir)


def main():
    if len(sys.argv) < 3 or sys.argv[1] not in ("fork", "quiz", "answer", "grade", "report", "economics"):
        sys.exit(__doc__)
    data_dir = Path(sys.argv[2]).resolve()
    command = sys.argv[1]
    if command in ("fork", "economics") and len(sys.argv) < 4:
        sys.exit(__doc__)
    if command == "fork":
        command_fork(data_dir, sys.argv[3:])
    elif command == "economics":
        command_economics(data_dir, sys.argv[3:])
    else:
        {"quiz": command_quiz, "answer": command_answer, "grade": command_grade, "report": command_report}[command](data_dir)


if __name__ == "__main__":
    main()
