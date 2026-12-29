"""Pure-function tests for benchmarks/orchestration-evals/bench.py. Run: python3 -m unittest discover -s tests"""
import argparse
import importlib.util
import json
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "benchmarks/orchestration-evals/bench.py"
spec = importlib.util.spec_from_file_location("orchestration_bench", SCRIPT)
bench = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bench)


def result(*runs):
    """An eval result file with one case; each run is a {check: passed} dict."""
    return {"cases": [{"arms": {"with": [
        {"error": None, "costUsd": 0.5, "durationSeconds": 60,
         "graders": [{"name": name, "passed": passed} for name, passed in checks.items()]}
        for checks in runs]}}]}


class ParseArm(unittest.TestCase):
    def test_splits_name_and_source(self):
        self.assertEqual(bench.parse_arm("previous=a2fb1d2"), ("previous", "a2fb1d2"))

    def test_rejects_names_that_would_break_result_files(self):
        for text in ("previous", "=.", "a--b=.", "a/b=.", "current="):
            with self.assertRaises(argparse.ArgumentTypeError, msg=text):
                bench.parse_arm(text)


class PlaceSkill(unittest.TestCase):
    def test_none_places_nothing(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench.place_skill("none", Path(tmp))
            self.assertEqual(list(Path(tmp).iterdir()), [])

    def test_working_tree_leaves_out_the_evals(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench.place_skill(".", Path(tmp))
            self.assertTrue((Path(tmp) / bench.SKILL / "SKILL.md").exists())
            self.assertFalse((Path(tmp) / bench.SKILL / "evals").exists())

    def test_git_revision_uses_the_skill_from_that_commit(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench.place_skill("HEAD", Path(tmp))
            self.assertTrue((Path(tmp) / bench.SKILL / "SKILL.md").exists())
            self.assertFalse((Path(tmp) / bench.SKILL / "evals").exists())


class Report(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.data = Path(tmp.name)
        files = {
            "none--land.json": result({"a": False, "b": True}, {"a": False, "b": False}),
            "current--land.json": result({"a": True, "b": True}, {"a": True, "b": True}),
            "current--stop.json": result({"c": True}),
            "current--sort.partial.json": result({"d": False}),
        }
        for name, content in files.items():
            (self.data / name).write_text(json.dumps(content))
        self.text = bench.report(bench.load(self.data), ["none", "current"])

    def test_counts_checks_per_arm(self):
        self.assertIn("| land | 1/4 | 4/4 |", self.text)
        self.assertIn("| **All checks** | **1/4 (25%)** | **5/5 (100%)** |", self.text)

    def test_marks_missing_results_instead_of_scoring_them(self):
        self.assertIn("| stop | not run | 1/1 |", self.text)

    def test_ignores_unfinished_results(self):
        self.assertNotIn("sort", self.text)

    def test_lists_failed_checks_with_run_counts(self):
        self.assertIn("| land | `a` | 2 of 2 | 0 of 2 |", self.text)
        self.assertNotIn("`c`", self.text)


if __name__ == "__main__":
    unittest.main()
