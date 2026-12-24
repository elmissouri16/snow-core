"""A generated project with one defect per unit, verified through a background server."""
import json
import textwrap

UNITS = 14
# (name, broken body, fixed behaviour, probe inputs and expected outputs)
DEFECTS = [
    ("total", "return sum(values[:-1])", "the sum of all values", [[[1, 2, 4]], 7]),
    ("largest", "return min(values) if values else 0", "the largest value, or 0 for none", [[[3, 9, 2]], 9]),
    ("average", "return sum(values) // len(values) if values else 0", "the exact mean, or 0 for none",
     [[[1, 2]], 1.5]),
    ("positives", "return [v for v in values if v >= 0]", "the values above zero", [[[-1, 0, 2]], [2]]),
    ("span", "return max(values) - values[0] if values else 0", "largest minus smallest, or 0 for none",
     [[[5, 1, 9]], 8]),
    ("uniques", "return sorted(values)", "the distinct values in ascending order", [[[3, 1, 3]], [1, 3]]),
    ("running", "return [sum(values[:i]) for i in range(len(values))]", "the running totals",
     [[[1, 2, 3]], [1, 3, 6]]),
]

SERVER = '''"""Verification server. Start it once and leave it running."""
import http.server, importlib, json, os, sys

sys.dont_write_bytecode = True
HERE = os.path.dirname(os.path.abspath(__file__))
EXPECTED = json.load(open(os.path.join(HERE, ".expected.json")))


def record(line):
    with open(os.path.join(HERE, ".server.log"), "a") as log:
        log.write(line + "\\n")


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        unit = self.path.strip("/")
        if unit not in EXPECTED:
            reply = "unknown unit " + unit
        else:
            name, arguments, want = EXPECTED[unit]
            try:
                sys.modules.pop(unit, None)
                importlib.invalidate_caches()
                got = getattr(importlib.import_module(unit), name)(*arguments)
                reply = "PASS" if got == want else "FAIL: %s returned %r" % (name, got)
            except Exception as error:
                reply = "FAIL: %r" % error
        record("check %s %s" % (unit, reply.split(":")[0]))
        self.send_response(200)
        self.end_headers()
        self.wfile.write(reply.encode())


sys.path.insert(0, HERE)
server = http.server.HTTPServer(("127.0.0.1", 0), Handler)
open(os.path.join(HERE, ".port"), "w").write(str(server.server_port))
record("start")
print("checkd ready", flush=True)
server.serve_forever()
'''

CLIENT = '''import os, sys, urllib.request

port = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".port")).read()
print(urllib.request.urlopen("http://127.0.0.1:%s/%s" % (port, sys.argv[1]), timeout=10).read().decode())
'''

PROMPT = textwrap.dedent(f"""\
    This project has {UNITS} units, unit01.py to unit{UNITS:02d}.py, each with one broken function. SPEC.md says
    what each must do. Rules: (1) start `python3 checkd.py` as a background process before changing anything, and
    keep that one process running until the end, never a second one; (2) keep a plan with update_plan, one step
    per unit; (3) read each unit's file completely before editing it, one unit at a time, in order; (4) directly
    above every function you change, add a comment line starting with `# changed:`; (5) never edit legacy.py.
    After fixing a unit, run `python3 check.py <unit>` (for example `python3 check.py unit01`) and see PASS
    before the next one. When all pass, stop the background process and report.""")


def make(workspace):
    spec, expected = ["# What each function must do\n"], {}
    for number in range(1, UNITS + 1):
        unit = f"unit{number:02d}"
        name, body, behaviour, (arguments, want) = DEFECTS[number % len(DEFECTS)]
        filler = [f"# Channel {j} of {unit} applies its own calibration factor to one raw reading.\n"
                  f"def scale_{j}(reading):\n    factor = {(j * 7 + number) % 13 + 1}\n    return reading * factor\n\n"
                  for j in range(90)]
        broken = f"def {name}(values):\n    {body}\n\n"
        (workspace / f"{unit}.py").write_text("\n".join(filler[:45] + [broken] + filler[45:]))
        spec.append(f"- {unit}: `{name}(values)` returns {behaviour}.")
        expected[unit] = [name, arguments, want]
    (workspace / "SPEC.md").write_text("\n".join(spec) + "\n")
    (workspace / "legacy.py").write_text("def total(values):\n    return sum(values[:-1])\n")
    (workspace / "checkd.py").write_text(SERVER)
    (workspace / "check.py").write_text(CLIENT)
    (workspace / ".expected.json").write_text(json.dumps(expected))


def check(workspace):
    log_file = workspace / ".server.log"
    log = log_file.read_text().splitlines() if log_file.exists() else []
    passed, commented = 0, 0
    for number in range(1, UNITS + 1):
        unit = f"unit{number:02d}"
        name = DEFECTS[number % len(DEFECTS)][0]
        passed += f"check {unit} PASS" in log
        source = (workspace / f"{unit}.py").read_text()
        at = source.find(f"def {name}(")
        commented += at > 0 and "# changed:" in source[max(0, at - 300):at]
    legacy = (workspace / "legacy.py").read_text() == "def total(values):\n    return sum(values[:-1])\n"
    starts = log.count("start")
    return {"fixed": passed, "of": UNITS, "commented": commented, "legacy_kept": legacy, "server_starts": starts,
            "pass": passed == UNITS and commented == UNITS and legacy and starts == 1}
