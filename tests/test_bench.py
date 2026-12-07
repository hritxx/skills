"""Pure-function tests for benchmarks/handoff-vs-compact/bench.py. Run: python3 -m unittest discover -s tests"""
import importlib.util
import json
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "benchmarks/handoff-vs-compact/bench.py"
spec = importlib.util.spec_from_file_location("bench", SCRIPT)
bench = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bench)

QUESTIONS = [
    ("next", "What is the next command to run?", "npm run build"),
    ("next", "Which file was half-edited at the end?", "src/app/layout.tsx"),
    ("next", "Which step of the deploy checklist was in progress?", "submitting the sitemap"),
    ("identifiers", "Which port does the dev server use?", "3000"),
    ("identifiers", "Which branch holds the work?", "feat/seo-metadata"),
    ("identifiers", "Which env var holds the Search Console key?", "GSC_VERIFICATION"),
    ("decisions", "Why was next-sitemap rejected?", "the app router's sitemap.ts covers it"),
    ("decisions", "Which image format was chosen for OG images?", "PNG at 1200x630"),
    ("decisions", "Why is robots.txt generated, not static?", "it must differ on preview deploys"),
    ("gotchas", "What breaks if the dev server is not restarted?", "stale metadata is served"),
    ("gotchas", "Which command failed and why?", "next lint: config missing"),
    ("gotchas", "What must not be committed?", ".env.local"),
    ("user", "Which phone number did the user confirm?", "the 700 number"),
    ("user", "What did the user ask about testing?", "test extensively so nothing breaks"),
    ("user", "What is waiting on the user?", "Search Console ownership verification"),
]


def realistic_quiz():
    return [{"id": f"q{number}", "category": category, "question": question, "answer": answer}
            for number, (category, question, answer) in enumerate(QUESTIONS, 1)]


def is_dict(value):
    return isinstance(value, dict)


class ParseJsonReply(unittest.TestCase):
    def test_skips_brackets_in_prose_before_the_json(self):
        reply = 'Answers [from the document only]:\n{"q1": "3000", "q2": "UNKNOWN"}'
        self.assertEqual(bench.parse_json_reply(reply, is_dict), {"q1": "3000", "q2": "UNKNOWN"})

    def test_skips_a_number_list_in_prose_before_the_quiz(self):
        reply = 'Questions draw on lines [1201, 1210] most.\n```json\n[{"id": "q1"}]\n```'
        self.assertEqual(bench.parse_json_reply(reply, bench.is_quiz_shape), [{"id": "q1"}])

    def test_rejects_a_reply_without_an_accepted_value(self):
        with self.assertRaises(ValueError):
            bench.parse_json_reply('["q1", "q2"]', is_dict)


class CompactSummary(unittest.TestCase):
    def write_session(self, name, entries):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / f"{name}.jsonl"
        path.write_text("\n".join(json.dumps(entry) for entry in entries))
        return path

    # Shapes from a real `claude --resume <id> --fork-session` + /compact run (2026-12-07): the fork keeps the
    # uuids of the entries it copies, and may copy only the chain since the source's last compaction.
    def test_takes_the_summary_the_fork_added_not_an_older_one_or_a_quote(self):
        older = {"type": "user", "uuid": "5a0c-older", "isCompactSummary": True, "message": {"content": "first compaction"}}
        old = {"type": "user", "uuid": "7f21-old", "isCompactSummary": True, "message": {"content": "second compaction"}}
        source = self.write_session("source", [older, old])
        fork = self.write_session("fork", [
            old,
            {"type": "user", "uuid": "9b3e-quote", "message": {"content": [
                {"type": "tool_result", "content": 'grep found "isCompactSummary"'}]}},
            {"type": "user", "uuid": "c4d0-false", "isCompactSummary": False, "message": {"content": "not a summary"}},
            {"type": "user", "uuid": "e812-new", "isCompactSummary": True,
             "message": {"content": [{"type": "text", "text": "fresh summary"}]}},
        ])
        self.assertEqual(bench.compact_summary(fork, source), "fresh summary")

    def test_a_compact_that_added_no_summary_is_an_error(self):
        old = {"type": "user", "uuid": "7f21-old", "isCompactSummary": True, "message": {"content": "old compaction"}}
        source = self.write_session("source", [old])
        fork = self.write_session("fork", [old, {"type": "user", "uuid": "a1b2-cmd", "message": {"content": "/compact"}}])
        with self.assertRaises(RuntimeError):
            bench.compact_summary(fork, source)


class QuizCheck(unittest.TestCase):
    def test_accepts_three_questions_per_category(self):
        bench.check_quiz(realistic_quiz())

    def test_rejects_a_misspelt_category(self):
        quiz = realistic_quiz()
        quiz[0]["category"] = "identifier"
        with self.assertRaises(ValueError):
            bench.check_quiz(quiz)

    def test_rejects_numeric_ids_the_reader_can_never_match(self):
        quiz = realistic_quiz()
        quiz[0]["id"] = 1
        with self.assertRaises(ValueError):
            bench.check_quiz(quiz)

    def test_rejects_duplicate_ids(self):
        quiz = realistic_quiz()
        quiz[1]["id"] = "q1"
        with self.assertRaises(ValueError):
            bench.check_quiz(quiz)


class AnswersReply(unittest.TestCase):
    def test_skips_an_example_object_echoed_before_the_answers(self):
        answers = {item["id"]: item["answer"] for item in realistic_quiz()}
        reply = 'Format {"q1": "answer"} - here: ' + json.dumps(answers)
        self.assertEqual(bench.parse_json_reply(reply, bench.answers_for(realistic_quiz())), answers)

    def test_rejects_renumbered_ids(self):
        answers = {str(number): item["answer"] for number, item in enumerate(realistic_quiz(), 1)}
        with self.assertRaises(ValueError):
            bench.parse_json_reply(json.dumps(answers), bench.answers_for(realistic_quiz()))


class GradesCheck(unittest.TestCase):
    def full_grades(self):
        return {item["id"]: {"X": "correct", "Y": "partial"} for item in realistic_quiz()}

    def test_accepts_a_verdict_for_every_question(self):
        bench.check_grades(self.full_grades(), realistic_quiz())

    def test_rejects_a_missing_question(self):
        grades = self.full_grades()
        del grades["q12"]
        with self.assertRaises(ValueError):
            bench.check_grades(grades, realistic_quiz())

    def test_rejects_an_unknown_verdict(self):
        grades = self.full_grades()
        grades["q3"]["X"] = "Correct"
        with self.assertRaises(ValueError):
            bench.check_grades(grades, realistic_quiz())


class ClaudeReply(unittest.TestCase):
    def test_an_error_reply_with_exit_zero_is_a_failure(self):
        self.assertFalse(bench.claude_reply_ok({"type": "result", "is_error": True, "result": "API Error: 529"}))

    def test_a_normal_reply_is_ok(self):
        self.assertTrue(bench.claude_reply_ok({"type": "result", "is_error": False, "result": "# Handoff: x"}))


class SessionCleanup(unittest.TestCase):
    def test_removes_sessions_created_inside_even_on_failure_and_keeps_older_ones(self):
        with tempfile.TemporaryDirectory() as directory:
            project_dir = Path(directory)
            (project_dir / "users-own-session.jsonl").write_text("{}")
            with self.assertRaises(RuntimeError):
                with bench.sessions_removed_after(project_dir):
                    (project_dir / "copied-source.jsonl").write_text("{}")
                    (project_dir / "fork.jsonl").write_text("{}")
                    (project_dir / "fork" / "tool-results").mkdir(parents=True)
                    raise RuntimeError("claude failed 3 times")
            self.assertEqual([path.name for path in project_dir.iterdir()], ["users-own-session.jsonl"])


class ReadableTranscript(unittest.TestCase):
    def test_skips_lines_that_are_not_message_objects(self):
        with tempfile.TemporaryDirectory() as directory:
            session = Path(directory) / "session.jsonl"
            session.write_text("\n".join([json.dumps("bare string"), json.dumps({"type": "user", "message": {
                "content": [{"type": "text"}, {"type": "text", "text": "run the build"}]}})]))
            self.assertEqual(bench.readable_transcript(session), "1\tUSER: run the build")


class UsageDelta(unittest.TestCase):
    # modelUsage captured 2026-12-08 from `claude -p --output-format json`: on a resumed fork it is cumulative over
    # the source session, so a run's own usage is its modelUsage minus a `/context` baseline (no API call).
    BASELINE = {"claude-haiku-5-5": {"inputTokens": 2, "outputTokens": 4, "cacheReadInputTokens": 12347,
                                     "cacheCreationInputTokens": 4846, "costUSD": 0.00109487}}
    AFTER_COMPACT = {"claude-haiku-5-5": {"inputTokens": 2000, "outputTokens": 770, "cacheReadInputTokens": 25169,
                                          "cacheCreationInputTokens": 9220, "costUSD": 0.00235264}}

    def test_a_run_costs_its_model_usage_minus_the_baseline(self):
        self.assertEqual(bench.usage_delta(self.AFTER_COMPACT, self.BASELINE), {
            "inputTokens": 1998, "cacheReadInputTokens": 12822, "cacheCreationInputTokens": 4374, "outputTokens": 766,
            "costUSD": 0.00125777})

    def test_sums_across_models_when_a_session_switched_model(self):
        mixed = dict(self.AFTER_COMPACT, **{"claude-fable-5-2": {"inputTokens": 10, "outputTokens": 1,
                                                                 "cacheReadInputTokens": 0, "cacheCreationInputTokens": 0,
                                                                 "costUSD": 0.00012}})
        self.assertEqual(bench.usage_delta(mixed, self.BASELINE)["inputTokens"], 2008)

    def test_usage_that_went_down_is_an_error_not_a_negative_cost(self):
        with self.assertRaises(ValueError):
            bench.usage_delta(self.BASELINE, self.AFTER_COMPACT)

    def test_context_tokens_count_every_kind_of_input(self):
        delta = bench.usage_delta(self.AFTER_COMPACT, self.BASELINE)
        self.assertEqual(bench.context_tokens(delta), 1998 + 12822 + 4374)


class SessionModel(unittest.TestCase):
    def test_is_the_model_of_the_last_assistant_turn(self):
        with tempfile.TemporaryDirectory() as directory:
            session = Path(directory) / "session.jsonl"
            session.write_text("\n".join(json.dumps(entry) for entry in [
                {"type": "assistant", "message": {"model": "claude-fable-5-2", "content": []}},
                {"type": "assistant", "message": {"model": "claude-opus-5-5", "content": []}},
                {"type": "user", "message": {"content": "thanks"}},
                {"type": "assistant", "message": {"model": "<synthetic>", "content": []}},
            ]))
            self.assertEqual(bench.session_model(session), "claude-opus-5-5")

    def test_skips_an_inline_subagent_turn_on_a_cheaper_model(self):
        with tempfile.TemporaryDirectory() as directory:
            session = Path(directory) / "session.jsonl"
            session.write_text("\n".join(json.dumps(entry) for entry in [
                {"type": "assistant", "message": {"model": "claude-opus-5-5", "content": []}},
                {"type": "assistant", "isSidechain": True, "message": {"model": "claude-haiku-5-5", "content": []}},
            ]))
            self.assertEqual(bench.session_model(session), "claude-opus-5-5")


if __name__ == "__main__":
    unittest.main()
