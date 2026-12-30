"""Tests for relay.py. Run: python3 -m unittest discover -s tests

EndToEnd runs relay in a pseudo-terminal against a stand-in `claude` that fires the hooks it
is given, as the real one does, so the whole hand-over runs without a model.
"""
import fcntl
import importlib.util
import json
import os
import pty
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "skills/session-handoff/scripts/relay.py"
spec = importlib.util.spec_from_file_location("relay", SCRIPT)
relay = importlib.util.module_from_spec(spec)
spec.loader.exec_module(relay)

DOC = """# Handoff: Parser rewrite

## Resume here
Run `make test` {step}.
## Goal
Ship the parser.
## State
Done: lexer.
## Decisions
None.
## Gotchas
None.
## Waiting on the user
{waiting}
## Pointers
None.
"""


class Args(unittest.TestCase):
    def kept(self, harness, *args):
        kept, direct = relay.read_args(harness, list(args))
        self.assertFalse(direct)
        return kept

    def test_first_prompt_is_dropped_and_flags_are_kept(self):
        self.assertEqual(self.kept("claude", "--model", "opus", "--verbose", "fix the bug"),
                         ["--model", "opus", "--verbose"])

    def test_flags_that_pick_an_old_session_are_dropped(self):
        self.assertEqual(self.kept("claude", "--resume", "abc", "--model=opus", "-c"), ["--model=opus"])
        self.assertEqual(self.kept("codex", "-m", "x", "resume", "--last", "--include-non-interactive", "go on"), ["-m", "x"])
        self.assertEqual(self.kept("agy", "--conversation", "id", "-i", "hello", "--mode", "auto"), ["--mode", "auto"])

    def test_a_list_flag_keeps_all_its_values(self):
        self.assertEqual(self.kept("claude", "--allowedTools", "Read", "Bash(git *)", "--verbose"),
                         ["--allowedTools", "Read", "Bash(git *)", "--verbose"])

    def test_opencode_directory_is_kept(self):
        self.assertEqual(self.kept("opencode", "../app", "--prompt", "hi", "--auto"), ["../app", "--auto"])

    def test_other_commands_go_straight_to_the_cli(self):
        for harness, args in [("claude", ["mcp", "list"]), ("claude", ["-p", "hi"]), ("claude", ["--version"]),
                              ("codex", ["exec", "hi"]), ("opencode", ["run", "hi"]), ("agy", ["--print", "hi"])]:
            self.assertTrue(relay.read_args(harness, args)[1], (harness, args))

    def test_a_flag_relay_adds_is_not_repeated(self):
        self.assertEqual(relay.build_command("codex", ["--no-daemon"], None, {}, ""), ["codex", "--no-daemon"])

    def test_users_own_settings_and_hooks_survive(self):
        mine = {"model": "opus", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "mine"}]}]}}
        private = tempfile.mkdtemp()
        self.addCleanup(lambda: subprocess.run(["rm", "-r", private]))
        args = relay.claude_options(["--settings", json.dumps(mine), "--append-system-prompt=Be brief", "--verbose"], "/r", private)
        self.assertNotIn("mine", " ".join(args))   # other users can read a command line
        merged = json.loads(Path(args[1]).read_text())
        self.assertEqual(merged["model"], "opus")
        self.assertEqual(len(merged["hooks"]["Stop"]), 2)
        self.assertTrue(args[3].startswith("Be brief\n\nThe user started this session with `relay`"))
        self.assertEqual(args[4:], ["--verbose"])


class Decide(unittest.TestCase):
    def setUp(self):
        self.folder = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: subprocess.run(["rm", "-r", str(self.folder)]))
        self.event("tool", 10_000)

    def event(self, kind, tokens=0, **more):
        return relay.decide(self.folder, dict({"kind": kind, "session": "main", "tokens": tokens}, **more))

    def ready(self, status="ready"):
        relay.write_json(self.folder / "handoff.json", {"status": status})

    def ended(self):
        return (self.folder / "turn-ended").exists()

    def test_asks_once_when_the_limit_is_passed(self):
        self.assertIsNone(self.event("tool", 299_000))
        self.assertIn("relay.py", self.event("tool", 301_000))
        self.assertIsNone(self.event("tool", 305_000))

    def test_limit_follows_a_small_window(self):
        self.assertIsNone(self.event("tool", 170_000, window=258_400))
        self.assertIsNotNone(self.event("tool", 185_000, window=258_400))

    def test_a_session_that_starts_over_the_limit_still_gets_room_to_work(self):
        relay.decide(self.folder, {"kind": "start", "session": "big", "source": "clear"})
        big = lambda tokens: relay.decide(self.folder, {"kind": "tool", "session": "big", "tokens": tokens})
        self.assertIsNone(big(320_000))
        self.assertIsNone(big(390_000))
        self.assertIsNotNone(big(396_000))

    def test_stopping_without_a_handoff_is_questioned_once(self):
        self.event("tool", 301_000)
        self.assertIn("no handoff", self.event("stop", 302_000))
        self.assertIsNone(self.event("stop", 303_000))
        self.assertFalse(self.ended())

    def test_turn_end_after_a_handoff_signals_the_launcher(self):
        self.event("tool", 301_000)
        self.ready()
        self.assertIsNone(self.event("stop", 302_000))
        self.assertTrue(self.ended())

    def test_running_background_work_holds_the_session_open(self):
        self.event("tool", 301_000)
        self.ready()
        self.event("stop", 302_000, background=True)
        self.assertFalse(self.ended())
        self.event("stop", 302_000)
        self.assertTrue(self.ended())

    def test_a_paused_handoff_never_signals(self):
        self.event("tool", 301_000)
        self.ready("paused")
        self.assertIsNone(self.event("stop", 302_000))
        self.assertFalse(self.ended())

    def test_a_new_user_message_cancels_a_ready_handoff(self):
        self.event("tool", 301_000)
        self.ready()
        self.event("stop", 302_000)
        self.event("prompt", 302_000)
        self.assertFalse(self.ended())
        self.assertFalse((self.folder / "handoff.json").exists())
        self.assertIn("no handoff", self.event("stop", 303_000))

    def test_a_worker_agent_with_the_same_environment_is_ignored(self):
        self.assertIsNone(relay.decide(self.folder, {"kind": "tool", "session": "worker", "tokens": 900_000}))
        self.assertIsNotNone(self.event("tool", 301_000))

    def test_clearing_the_session_cancels_its_handoff(self):
        self.event("tool", 301_000)
        self.ready()
        self.event("stop", 302_000)
        relay.decide(self.folder, {"kind": "start", "session": "second", "source": "clear"})
        self.assertFalse(self.ended() or (self.folder / "handoff.json").exists())

    def test_work_after_the_turn_ended_cancels_the_handoff(self):
        self.event("tool", 301_000)
        self.ready()
        self.event("tool", 302_000)   # `relay next` itself reports as a tool call
        self.event("stop", 302_000)
        self.assertTrue(self.ended())
        self.event("tool", 303_000)
        self.assertFalse(self.ended())
        self.assertIn("no handoff", self.event("stop", 304_000))

    def test_closing_is_refused_once_a_hook_cancelled(self):
        self.event("tool", 301_000)
        self.ready()
        self.event("stop", 302_000)
        relay.cancel_handoff(self.folder)
        self.assertFalse(relay.turn_is_over(self.folder, 0))

    def test_closing_is_refused_when_another_stop_hook_sent_the_agent_back(self):
        transcript = self.folder / "t.jsonl"
        transcript.write_text('{"message": {"role": "user"}}\n')
        for later, over in (('{"type": "system"}\n', True), ('{"message": {"role": "user"}}\n', False)):
            self.event("tool", 301_000)
            self.ready()
            self.event("stop", 302_000, transcript=str(transcript))
            with open(transcript, "a") as handle:
                handle.write(later)
            self.assertEqual(relay.turn_is_over(self.folder, -1), over)

    def test_clearing_the_session_follows_the_new_one(self):
        relay.decide(self.folder, {"kind": "start", "session": "second", "source": "clear"})
        relay.decide(self.folder, {"kind": "tool", "session": "second", "tokens": 10_000})
        self.assertIsNotNone(relay.decide(self.folder, {"kind": "tool", "session": "second", "tokens": 301_000}))


class Notice(unittest.TestCase):
    def test_codex_and_agy_sessions_are_told_about_relay_at_the_start(self):
        for harness, payload in (("codex", {"hook_event_name": "SessionStart", "session_id": "s", "source": "startup"}),
                                 ("agy", {"hookEventName": "SessionStart", "conversationId": "s"})):
            with tempfile.TemporaryDirectory() as name:
                out = subprocess.run([sys.executable, str(SCRIPT), "hook", harness], input=json.dumps(payload), text=True,
                                     env=dict(os.environ, RELAY_DIR=name, RELAY_HARNESS=harness), capture_output=True).stdout
                self.assertIn("The user started this session with `relay`", out, harness)


class Payloads(unittest.TestCase):
    def transcript(self, *records):
        handle = tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False)
        handle.write("".join(json.dumps(r) + "\n" for r in records) + '{"cut off')
        handle.close()
        self.addCleanup(os.unlink, handle.name)
        return handle.name

    def test_claude_size_skips_subagents_and_error_placeholders(self):
        def line(tokens, side=False):
            return {"type": "assistant", "isSidechain": side,
                    "message": {"usage": {"input_tokens": 2, "cache_read_input_tokens": tokens} if tokens else {"input_tokens": 0}}}
        path = self.transcript(line(200_000), line(900_000, True), line(0))
        event = relay.read_event("claude", {"hook_event_name": "Stop", "session_id": "s", "transcript_path": path,
                                            "context_window": {"context_window_size": 1_000_000},
                                            "background_tasks": [{"status": "running"}]})
        self.assertEqual((event["tokens"], event["window"], event["background"]), (200_002, 1_000_000, True))

    def test_codex_size(self):
        path = self.transcript({"type": "event_msg", "payload": {"type": "token_count", "info": {
            "last_token_usage": {"input_tokens": 24551}, "model_context_window": 258400}}})
        event = relay.read_event("codex", {"hook_event_name": "PostToolUse", "session_id": "s", "transcript_path": path})
        self.assertEqual((event["kind"], event["tokens"], event["window"]), ("tool", 24551, 258400))

    def test_agy_size_and_subagents(self):
        path = self.transcript({"type": "PLANNER_RESPONSE", "input_tokens": 2303, "cache_read_tokens": 16565}, {"type": "GENERIC"})
        payload = {"hookEventName": "PreInvocation", "conversationId": "a", "rootConversationId": "a", "transcriptPath": path}
        self.assertEqual(relay.read_event("agy", payload)["tokens"], 18868)
        self.assertIsNone(relay.read_event("agy", dict(payload, rootConversationId="parent")))


class Next(unittest.TestCase):
    def run_next(self, waiting="None.", step=1, run=None, extra=(), doc=None):
        with tempfile.TemporaryDirectory() as name:
            folder = Path(name)
            relay.write_json(folder / "run.json", dict({"session": 1, "max": 25, "short": 120, "started": 0}, **(run or {})))
            (folder / "handoff.md").write_text(doc or DOC.format(step=step, waiting=waiting))
            result = subprocess.run([sys.executable, str(SCRIPT), "next", str(folder / "handoff.md"), *extra],
                                    env=dict(os.environ, RELAY_DIR=name), capture_output=True, text=True)
            return result, relay.read_json(folder / "handoff.json", {})

    def test_complete_doc_is_ready(self):
        result, handoff = self.run_next()
        self.assertEqual((result.returncode, handoff["status"]), (0, "ready"), result.stderr)

    def test_missing_section_is_refused(self):
        result, handoff = self.run_next(doc=DOC.format(step=1, waiting="None.").replace("## Gotchas\nNone.\n", ""))
        self.assertIn("Gotchas", result.stderr)
        self.assertEqual((result.returncode, handoff), (1, {}))

    def test_blocking_item_pauses_and_can_wait_does_not(self):
        self.assertEqual(self.run_next("- **Blocking:** approve the deploy")[1]["status"], "paused")
        self.assertEqual(self.run_next("- Can wait: pick a colour\n  Blocking: is only a word here")[1]["status"], "ready")

    def test_blocking_line_without_a_bullet_pauses(self):
        self.assertEqual(self.run_next("Can wait: a colour\n**Blocking:** approve the deploy")[1]["status"], "paused")

    def test_a_doc_anywhere_else_is_refused(self):
        with tempfile.TemporaryDirectory() as name:
            other = Path(name) / "other.md"
            other.write_text(DOC.format(step=1, waiting="None."))
            result = subprocess.run([sys.executable, str(SCRIPT), "next", str(other)], capture_output=True, text=True,
                                    env=dict(os.environ, RELAY_DIR=name))
            self.assertIn("must be at", result.stderr)

    def test_unlabelled_item_is_refused(self):
        self.assertIn("Not labelled", self.run_next("- approve the deploy")[0].stderr)

    def test_same_next_step_twice_pauses_until_approved(self):
        step = self.run_next()[1]["step"]
        self.assertEqual(self.run_next(run={"step": step})[1]["status"], "paused")
        self.assertEqual(self.run_next(run={"step": step}, extra=["--approved"])[1]["status"], "ready")

    def test_sessions_that_fill_at_once_pause(self):
        now = {"started": time.time(), "short_sessions": 2}
        self.assertEqual(self.run_next(run=now)[1]["status"], "paused")

    def test_session_cap_pauses(self):
        self.assertEqual(self.run_next(run={"session": 25})[1]["status"], "paused")

    def test_outside_relay_it_says_so(self):
        env = {k: v for k, v in os.environ.items() if k != "RELAY_DIR"}
        result = subprocess.run([sys.executable, str(SCRIPT), "next", "x"], env=env, capture_output=True, text=True)
        self.assertIn("not started with relay", result.stderr)


FAKE_CLAUDE = '''#!%s
import json, os, signal, subprocess, sys, time, tty
args = sys.argv[1:]
with open(os.environ["FAKE_LOG"], "a") as log: log.write(json.dumps({"args": args, "cwd": os.getcwd()}) + "\\n")
session = sum(1 for _ in open(os.environ["FAKE_LOG"]))
tty.setraw(0); sys.stdout.write("\\x1b[?1049h\\x1b[?25l"); sys.stdout.flush()
hooks = json.load(open(args[args.index("--settings") + 1]))["hooks"]
transcript = os.environ["FAKE_LOG"] + f".{session}.jsonl"
def fire(event, tokens, **more):
    with open(transcript, "a") as t: t.write(json.dumps({"type": "assistant", "message": {"usage": {"input_tokens": tokens}}}) + "\\n")
    payload = dict(hook_event_name=event, session_id=f"s{session}", transcript_path=transcript, cwd=os.getcwd(), **more)
    out = subprocess.run(hooks[event][0]["hooks"][0]["command"], shell=True, input=json.dumps(payload), capture_output=True, text=True)
    return json.loads(out.stdout) if out.stdout.strip() else {}
fire("SessionStart", 10, source="startup")
if session >= int(os.environ["FAKE_SESSIONS"]): time.sleep(0.3); sys.exit(7)
fire("PostToolUse", 20000)
text = fire("PostToolUse", 310000)["hookSpecificOutput"]["additionalContext"]
command = text.split("run: ")[1].split("\\n")[0]
doc = command.split('"')[-2]
open(doc, "w").write(os.environ["FAKE_DOC"].replace("STEP", str(session)))
subprocess.run(command, shell=True, capture_output=True)
fire("Stop", 311000, background_tasks=[])
time.sleep(30)
'''


class EndToEnd(unittest.TestCase):
    def relay_in_terminal(self, sessions, waiting="None.", seconds=15, stop_when=None):
        root = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: subprocess.run(["rm", "-r", str(root)]))
        (root / "bin").mkdir()
        project = root / "project"
        project.mkdir()
        subprocess.run(["git", "init", "-q", str(project)], check=True)
        fake = root / "bin" / "claude"
        fake.write_text(FAKE_CLAUDE % sys.executable)
        fake.chmod(0o755)
        env = {k: v for k, v in os.environ.items() if not k.startswith(("RELAY_", "HANDOFF_"))}
        env.update(HOME=str(root), PATH=f"{root / 'bin'}:{env['PATH']}", FAKE_LOG=str(root / "log"), FAKE_SESSIONS=str(sessions),
                   FAKE_DOC=DOC.format(step="STEP", waiting=waiting), RELAY_SETTLE_SECONDS="0.3", RELAY_SHORT_SECONDS="0")
        # A pause would post a real desktop notification.
        for name in ("osascript", "notify-send"):
            (root / "bin" / name).write_text(f"#!/bin/sh\necho \"$@\" >> '{root}/notified'\n")
            (root / "bin" / name).chmod(0o755)
        master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 120, 0, 0))
        before = termios.tcgetattr(slave)
        process = subprocess.Popen([sys.executable, str(SCRIPT), "claude", "--model", "opus", "build the parser"],
                                   stdin=slave, stdout=slave, stderr=slave, env=env, cwd=project)
        output, deadline = b"", time.time() + seconds
        while time.time() < deadline and process.poll() is None:
            if select.select([master], [], [], 0.1)[0]:
                output += os.read(master, 65536)
            if stop_when and stop_when(root):
                break
        alive = process.poll() is None
        if alive:
            process.send_signal(signal.SIGTERM)
            process.wait(timeout=15)
        restored = termios.tcgetattr(slave) == before
        os.close(master)
        os.close(slave)
        runs = [json.loads(line) for line in (root / "log").read_text().splitlines()]
        return process.returncode, alive, runs, project, restored, output.decode(errors="replace"), root

    def test_three_sessions_run_without_anyone_at_the_keyboard(self):
        code, alive, runs, project, restored, output, _ = self.relay_in_terminal(3)
        self.assertEqual((code, alive, len(runs)), (7, False, 3), output)
        docs = sorted((project / ".agents/handoffs").glob("*-parser-rewrite*.md"), key=lambda d: d.stat().st_mtime_ns)
        self.assertEqual(len(docs), 2)
        self.assertEqual(runs[0]["args"][-3:], ["--model", "opus", "build the parser"])
        for run, doc in zip(runs[1:], docs):
            self.assertIn(str(doc.resolve()), run["args"][0].replace(str(project), str(project.resolve())))
            self.assertNotIn("build the parser", run["args"])
            self.assertEqual(run["args"][-2:], ["--model", "opus"])
        self.assertTrue(restored)
        self.assertEqual(list((project.parent / ".local/state/relay").glob("run-*")), [])
        status = subprocess.run(["git", "-C", str(project), "status", "--porcelain"], capture_output=True, text=True)
        self.assertEqual(status.stdout, "")

    def test_a_blocking_item_keeps_the_session_open_and_notifies(self):
        def paused_for_a_while(root):
            note = root / "notified"
            return note.exists() and time.time() - note.stat().st_mtime > 2
        code, alive, runs, project, restored, output, root = self.relay_in_terminal(
            3, waiting="- Blocking: approve the deploy", stop_when=paused_for_a_while)
        self.assertTrue(alive, output)
        self.assertEqual(len(runs), 1)
        self.assertTrue(restored)   # relay was ended by a signal while the CLI had the terminal in raw mode
        self.assertIn("only the user can do", (root / "notified").read_text())
        self.assertEqual(len(list((project / ".agents/handoffs").iterdir())), 1)


class Filing(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: subprocess.run(["rm", "-r", str(self.root)]))

    def test_two_docs_in_one_second_get_two_files(self):
        paths = {relay.file_doc(DOC, self.root, self.open(self.root)) for _ in range(3)}
        self.assertEqual(len(paths), 3)

    def test_read_only_project_files_the_doc_in_the_home_folder(self):
        project = self.root / "locked"
        project.mkdir(mode=0o500)
        self.use_state_folder()
        self.assertIn(self.root / "state", relay.file_doc(DOC, project, self.open(project)).parents)

    def open(self, path):
        fd = os.open(path, relay.FOLDER)
        self.addCleanup(os.close, fd)
        return fd

    def use_state_folder(self):
        original, relay.STATE = relay.STATE, self.root / "state"
        self.addCleanup(setattr, relay, "STATE", original)

    def test_a_linked_handoff_folder_is_not_followed(self):
        self.use_state_folder()
        (self.root / "elsewhere").mkdir()
        (self.root / ".agents").symlink_to(self.root / "elsewhere")
        self.assertIn(self.root / "state", relay.file_doc(DOC, self.root, self.open(self.root)).parents)
        self.assertEqual(list((self.root / "elsewhere").iterdir()), [])

    def test_the_exclude_file_is_extended_once_and_never_through_a_link(self):
        info = self.root / "info"
        info.mkdir()
        (info / "exclude").write_text("*.log")
        relay.exclude_handoffs(self.open(self.root))
        relay.exclude_handoffs(self.open(self.root))
        self.assertEqual((info / "exclude").read_text(), "*.log\n.agents/handoffs/\n")
        (info / "exclude").unlink()
        (self.root / "other").write_text("")
        (info / "exclude").symlink_to(self.root / "other")
        with self.assertRaises(OSError):
            relay.exclude_handoffs(self.open(self.root))
        self.assertEqual((self.root / "other").read_text(), "")

    def test_a_linked_doc_is_not_read(self):
        (self.root / "secret").write_text("secret")
        (self.root / "handoff.md").symlink_to(self.root / "secret")
        fd = os.open(self.root, os.O_RDONLY)
        self.addCleanup(os.close, fd)
        with self.assertRaises(OSError):
            relay.read_doc(fd)

    def test_only_a_worktree_of_the_same_repository_can_move_the_next_session(self):
        repo, tree = os.path.realpath(self.root / "repo"), os.path.realpath(self.root / "tree")
        for command in (["init", "-q", repo], ["-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q",
                        "--allow-empty", "-m", "x"], ["-C", repo, "worktree", "add", "-q", tree]):
            subprocess.run(["git", *command], check=True, capture_output=True)
        place = {"dir": repo, "fd": self.open(repo), "worktree": True, "git": f"{repo}/.git"}
        project = lambda reported, **change: relay.find_project(dict(place, **change), reported)[0]
        (Path(tree) / "src").mkdir()
        self.assertEqual(project(tree), tree)
        self.assertEqual(project(f"{tree}/src"), tree)
        self.assertEqual(project(str(self.root)), repo)
        self.assertEqual(project(tree, worktree=False), repo)
        # A folder that claims to be a worktree is refused: the repository does not know it.
        forged = Path(os.path.realpath(self.root)) / "forged"
        forged.mkdir()
        (forged / ".git").write_text(f"gitdir: {repo}/.git/worktrees/tree\n")
        self.assertEqual(project(str(forged)), repo)
        # So is a folder the repository names but which does not say so itself.
        (Path(repo) / ".git/worktrees/tree/gitdir").write_text(f"{os.path.realpath(self.root)}/.git\n")
        self.assertEqual(project(str(self.root)), repo)

    def test_a_folder_swapped_for_a_link_after_the_check_is_not_followed(self):
        project, elsewhere = self.root / "project", self.root / "elsewhere"
        project.mkdir()
        elsewhere.mkdir()
        fd = self.open(project)
        project.rename(self.root / "moved")
        project.symlink_to(elsewhere)
        relay.file_doc(DOC, project, fd)
        self.assertEqual(list(elsewhere.iterdir()), [])
        self.assertEqual(len(list((self.root / "moved/.agents/handoffs").iterdir())), 1)
        with self.assertRaises(OSError):
            relay.open_without_links(os.path.realpath(self.root) + "/project")


class Setup(unittest.TestCase):
    def test_other_hooks_survive_adding_and_removing_ours(self):
        with tempfile.TemporaryDirectory() as name:
            path = Path(name) / "hooks.json"
            mine = {"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/x/myrelay.py hook codex"}]}]}}
            path.write_text(json.dumps(mine))
            original, relay.HOOK_FILES["codex"] = relay.HOOK_FILES["codex"], path
            self.addCleanup(relay.HOOK_FILES.__setitem__, "codex", original)
            self.assertTrue(relay.edit_hooks("codex", remove=False))
            self.assertFalse(relay.edit_hooks("codex", remove=False))
            self.assertTrue(relay.hooks_installed("codex"))
            self.assertEqual(len(json.loads(path.read_text())["hooks"]["Stop"]), 2)
            relay.edit_hooks("codex", remove=True)
            self.assertEqual(json.loads(path.read_text()), mine)


if __name__ == "__main__":
    unittest.main()
