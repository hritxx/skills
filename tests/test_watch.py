"""Tests for watch.py's log parsing. Run: python3 -m unittest discover -s tests"""
import importlib.util
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "skills/agent-orchestration/scripts/watch.py"
spec = importlib.util.spec_from_file_location("watch", SCRIPT)
watch = importlib.util.module_from_spec(spec)
spec.loader.exec_module(watch)


class Framing(unittest.TestCase):
    def poll_log(self, text):
        with tempfile.NamedTemporaryFile("w", suffix=".log", delete=False) as handle:
            handle.write(text)
        run = watch.Run(Path(handle.name))
        watch.poll("t", run, stall_seconds=900)
        return run

    def test_worker_text_mentioning_exit_does_not_end_the_run(self):
        self.assertIsNone(self.poll_log("run-worker: start x\nexit=0 is an example\n").exit_code)

    def test_runner_marker_ends_the_run(self):
        self.assertEqual(self.poll_log("run-worker: start x\ndone\nrun-worker: exit=3 end now\n").exit_code, 3)

    def test_empty_log_never_counts_as_started(self):
        self.assertFalse(self.poll_log("").started)

    def test_json_event_with_leading_whitespace_is_read(self):
        self.assertTrue(self.poll_log('run-worker: start x\n  {"type": "result", "is_error": false}\n').saw_result)


if __name__ == "__main__":
    unittest.main()
