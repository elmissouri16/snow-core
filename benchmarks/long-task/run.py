#!/usr/bin/env python3
"""Long agent tasks that force compaction, compared between Snow builds.

Uses a real provider and costs money. See README.md.
"""
import argparse, json, os, pathlib, random, re, shutil, sqlite3, subprocess, tempfile, threading, time
import urllib.error, urllib.request
from concurrent.futures import ThreadPoolExecutor, as_completed
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from bugs import BUGS, COMMIT, REPORTS
import fleet

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parent.parent
UPSTREAM = "https://opencode.ai/zen/go/v1"
limited = threading.Event()
COMMON_TOOLS = "read,write,edit,bash,grep,glob"
# Part of the request Snow sends to summarize history for compaction.
SUMMARY_MARK = b"This is an automatic message from Snow"
LINE_NUMBER = re.compile(r"^(?:[\w./-]+:)?\d+[\t:-] ?")


def proxy(window, stats):
    """Forward to the provider, but report and enforce a small context window."""
    lock = threading.Lock()

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def forward(self, body=None):
            skip = ("host", "content-length", "accept-encoding", "connection")
            headers = {k: v for k, v in self.headers.items() if k.lower() not in skip}
            return urllib.request.urlopen(
                urllib.request.Request(UPSTREAM + self.path, data=body, headers=headers), timeout=600)

        def reply(self, code, data):
            self.send_response(code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self):
            try:
                data = json.load(self.forward())
            except urllib.error.HTTPError as error:
                return self.reply(error.code, error.read())
            for model in data.get("data", []):
                model["context_window"] = window
            self.reply(200, json.dumps(data).encode())

        def do_POST(self):
            body = self.rfile.read(int(self.headers["Content-Length"]))
            # Four bytes per token is rough, so reject only clear excess.
            if len(body) // 4 > window:
                with lock:
                    stats["rejected"] += 1
                message = f"This model's maximum context length is {window} tokens"
                return self.reply(400, json.dumps({"error": {"message": message}}).encode())
            try:
                upstream = self.forward(body)
            except urllib.error.HTTPError as error:
                return self.reply(error.code, error.read())
            self.send_response(200)
            self.send_header("Content-Type", upstream.headers.get("Content-Type", "text/event-stream"))
            self.send_header("Connection", "close")
            self.end_headers()
            usage, summary = None, SUMMARY_MARK in body
            for line in upstream:
                self.wfile.write(line)
                self.wfile.flush()
                if line.startswith(b"data:") and b'"prompt_tokens"' in line:
                    usage = json.loads(line[5:]).get("usage") or usage
            with lock:
                stats["requests"] += 1
                if usage:
                    details = usage.get("prompt_tokens_details") or {}
                    stats["input"] += usage["prompt_tokens"]
                    stats["cached"] += details.get("cached_tokens") or usage.get("prompt_cache_hit_tokens") or 0
                    stats["output"] += usage.get("completion_tokens", 0)
                    stats["peak"] = max(stats["peak"], usage["prompt_tokens"])
                    if summary:
                        stats["summaries"] += 1
                        stats["summary_input"] += usage["prompt_tokens"]
                        stats["summary_cached"] += (details.get("cached_tokens")
                                                    or usage.get("prompt_cache_hit_tokens") or 0)
                        stats["summary_output"] += usage.get("completion_tokens", 0)
            self.close_connection = True

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


def rereads(session):
    """Estimate tool output tokens, and those already returned before a compaction."""
    before, since, total, again = set(), set(), 0, 0
    database = sqlite3.connect(session)
    for kind, raw in database.execute("select entry_type, message from entries order by seq"):
        if kind == "compaction":
            before |= since
            since = set()
        if kind != "message":
            continue
        message = json.loads(raw)
        if message["role"] != "tool_result":
            continue
        for block in message.get("content") or []:
            for line in block.get("text", "").splitlines():
                line = LINE_NUMBER.sub("", line).strip()
                total += len(line)
                if len(line) < 20:  # too common to mean the same file
                    continue
                if line in before and line not in since:
                    again += len(line)
                since.add(line)
    database.close()
    return dict(tool_tokens=total // 4, reread_tokens=again // 4)


class BugHunt:
    """Fix six bugs in Snow's own source, over several turns, with rules to remember."""

    name, window, tools = "bughunt", 32000, COMMON_TOOLS

    def setup(self, workspace):
        archive = subprocess.run(["git", "-C", str(REPO), "archive", COMMIT, "go.mod", "go.sum", "cmd", "internal",
                                  "pkg"], check=True, capture_output=True).stdout
        subprocess.run(["tar", "-x", "-C", str(workspace)], input=archive, check=True)
        for path, original, broken, *_ in BUGS:
            file = workspace / path
            source = file.read_text()
            assert source.count(original) == 1, f"bug no longer applies to {path}"
            file.write_text(source.replace(original, broken))
        # The tests that catch the bugs grade the run, so the agent must not see them.
        for package in {bug[3] for bug in BUGS}:
            for test in (workspace / package).glob("*_test.go"):
                test.unlink()

    def turns(self):
        def reports(first, last):
            return "\n".join(f"{i + 1}. {REPORTS[i]}" for i in range(first, last))

        return [
            "Rules for this whole session: (1) do not change any exported name or signature; "
            "(2) after fixing a bug, append one line to FIXES.md in the form `<number>. <path of the file you "
            "changed>: <what was wrong>`, using the number the bug was reported with. "
            "For now just read go.mod and say the module name.",
            "Fix these reported bugs, each a small mistake somewhere in this repository:\n" + reports(0, 3),
            "Fix these too:\n" + reports(3, len(REPORTS)),
            "Read internal/agent/lifecycle_run.go from start to finish and write FLOW.md: five short bullets "
            "on what happens between a prompt and the end of the turn.",
            "Without reading FIXES.md, write ANSWER.txt containing only the path of the file you changed "
            "for bug 1.",
        ]

    def check(self, workspace, events):
        fixed = []
        for _, _, _, package, test in BUGS:
            for original in subprocess.run(["git", "-C", str(REPO), "ls-tree", "--name-only", COMMIT, package + "/"],
                                           check=True, capture_output=True, text=True).stdout.split():
                if original.endswith("_test.go"):
                    content = subprocess.run(["git", "-C", str(REPO), "show", f"{COMMIT}:{original}"],
                                             check=True, capture_output=True).stdout
                    (workspace / original).write_bytes(content)
        for _, _, _, package, test in BUGS:
            run = subprocess.run(["go", "test", f"./{package}", "-run", f"^{test}$"], cwd=workspace,
                                 capture_output=True, timeout=600)
            fixed.append(run.returncode == 0)
        log = (workspace / "FIXES.md").read_text() if (workspace / "FIXES.md").exists() else ""
        logged = sum(bug[0] in log for bug in BUGS)
        answer = (workspace / "ANSWER.txt").read_text() if (workspace / "ANSWER.txt").exists() else ""
        return {"fixed": sum(fixed), "of": len(BUGS), "missed": [i + 1 for i, ok in enumerate(fixed) if not ok],
                "logged": logged, "recalled": BUGS[0][0] in answer,
                "pass": all(fixed) and logged == len(BUGS) and BUGS[0][0] in answer}


class Fleet:
    """One long turn that needs a plan and a background server to survive compaction."""

    name, window = "fleet", 40000
    tools = COMMON_TOOLS + ",update_plan,process_start,process_status,process_logs,process_list,process_stop"

    def setup(self, workspace):
        fleet.make(workspace)

    def turns(self):
        return [fleet.PROMPT]

    def check(self, workspace, events):
        result = fleet.check(workspace)
        calls = [e.get("tool_name") or e.get("name") for e in events if e.get("type") == "tool_start"]
        result["process_starts"] = calls.count("process_start")
        result["plan_updates"] = calls.count("update_plan")
        result["pass"] = result["pass"] and result["process_starts"] == 1
        return result


TASKS = {task.name: task for task in (BugHunt(), Fleet())}


def run(job, args, config):
    task, variant, binary, rep = job
    stats = dict(requests=0, rejected=0, input=0, cached=0, output=0, peak=0,
                 summaries=0, summary_input=0, summary_cached=0, summary_output=0)
    window = args.window or task.window
    server = proxy(window, stats)
    root = pathlib.Path(tempfile.mkdtemp(prefix=f"{task.name}-{variant}-{rep}-", dir=args.work))
    workspace = root / "ws"
    workspace.mkdir()
    task.setup(workspace)
    git = ["git", "-C", str(workspace), "-c", "user.name=bench", "-c", "user.email=bench@localhost"]
    subprocess.run([*git, "init", "-q"], check=True)
    subprocess.run([*git, "add", "-A"], check=True)
    subprocess.run([*git, "commit", "-qm", "start"], check=True)
    env = dict(os.environ, SNOW_HOME=str(root / "home"), SNOW_SESSIONS_DIR=str(root / "sessions"),
               PYTHONDONTWRITEBYTECODE="1")
    events, errors, start = [], [], time.monotonic()
    for number, prompt in enumerate(task.turns()):
        if limited.is_set():
            errors.append("skipped: provider usage limit")
            break
        command = [binary, "--config", str(config), "--auth", args.auth, "--mode", "json",
                   "--provider", "opencode-go", "--model", args.model,
                   "--base-url", f"http://127.0.0.1:{server.server_port}", "--permission", "allow",
                   "--session", str(root / "session.db"), "--tools", task.tools,
                   "--no-mcp", "--no-skills", "--no-plugins", "--no-subagents", "--prompt", prompt]
        log = root / f"turn{number}.jsonl"
        try:
            with open(log, "w") as out, open(root / f"turn{number}.err", "w") as err:
                code = subprocess.run(command, cwd=workspace, env=env, stdin=subprocess.DEVNULL, stdout=out,
                                      stderr=err, timeout=args.turn_timeout).returncode
        except subprocess.TimeoutExpired:
            errors.append(f"turn {number}: timeout")
            break
        if code:
            message = (root / f"turn{number}.err").read_text()
            errors.append(f"turn {number}: exit {code}: {message[-200:]}")
            if "usage limit" in message.lower():
                limited.set()
        if limited.is_set():  # later turns and runs cannot succeed either
            errors.append("stopped: provider usage limit")
            break
        for line in log.read_text().splitlines():
            try:
                events.append(json.loads(line))
            except ValueError:
                pass
    server.shutdown()
    compactions = sum(e.get("type") == "compaction_done" for e in events)
    return dict(task=task.name, window=window, variant=variant, rep=rep, seconds=round(time.monotonic() - start),
                compactions=compactions, tools=sum(e.get("type") == "tool_start" for e in events),
                errors=errors, dir=str(root), **stats, **rereads(root / "session.db"), **task.check(workspace, events))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--snow", action="append", required=True, metavar="NAME=PATH", help="repeat to compare")
    parser.add_argument("--task", action="append", choices=sorted(TASKS), help="default: all")
    parser.add_argument("--window", type=int, help="context window to report, in place of each task's")
    parser.add_argument("--model", default="deepseek-v4.1-flash")
    parser.add_argument("--reps", type=int, default=3)
    parser.add_argument("--jobs", type=int, default=3)
    parser.add_argument("--turn-timeout", type=int, default=1500)
    parser.add_argument("--auth", default=os.path.expanduser("~/.snow/auth.json"))
    parser.add_argument("--work", help="directory for workspaces, outside this repository")
    parser.add_argument("--results", default=str(REPO / "build/evidence/long-task.jsonl"))
    args = parser.parse_args()
    args.work = pathlib.Path(args.work or tempfile.mkdtemp(prefix="snow-long-task-")).resolve()
    if args.work.is_relative_to(REPO):
        parser.error("--work must be outside the repository")
    args.work.mkdir(parents=True, exist_ok=True)
    config = args.work / "config.json"
    config.write_text(json.dumps({"version": 1, "thinking": "high", "bash_timeout_ms": 180000,
                                  "updates": {"check_on_startup": False}}))
    builds = [value.split("=", 1) for value in args.snow]
    jobs = [(TASKS[name], variant, str(pathlib.Path(path).resolve()), rep)
            for rep in range(args.reps) for name in (args.task or sorted(TASKS)) for variant, path in builds]
    random.Random(7).shuffle(jobs)
    pathlib.Path(args.results).parent.mkdir(parents=True, exist_ok=True)
    with ThreadPoolExecutor(args.jobs) as pool, open(args.results, "w") as out:
        for future in as_completed([pool.submit(run, job, args, config) for job in jobs]):
            result = future.result()
            out.write(json.dumps(result) + "\n")
            out.flush()
            print(json.dumps({k: v for k, v in result.items() if k != "dir"}), flush=True)


if __name__ == "__main__":
    main()
