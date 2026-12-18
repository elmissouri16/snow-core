import sys, os; sys.path.insert(0, os.getcwd())
import subprocess, tempfile, stat
script = os.path.abspath("logs/rotate.sh")
def run(d, *args): return subprocess.run(["sh", script, *args], cwd=d, capture_output=True, text=True)
def put(d, n, s): open(os.path.join(d, n), "w").write(s)
def state(d): return {n: open(os.path.join(d, n)).read() for n in os.listdir(d)}
for name in ["app.log", "my app.log", "-x.log", "a*b.log"]:
    with tempfile.TemporaryDirectory() as d:
        put(d, name, "new"); put(d, name + ".1", "one"); put(d, name + ".3", "three"); put(d, name + ".9", "nine"); put(d, name + ".bak", "keep"); put(d, "other", "o")
        os.chmod(os.path.join(d, name), 0o640)
        r = run(d, name, "3"); assert (r.returncode, r.stdout, r.stderr) == (0, "", ""), (name, r)
        assert state(d) == {name: "", name + ".1": "new", name + ".2": "one", name + ".bak": "keep", "other": "o"}, (name, state(d))
        assert stat.S_IMODE(os.stat(os.path.join(d, name)).st_mode) == 0o640
with tempfile.TemporaryDirectory() as d:
    put(d, "a", "x"); put(d, "a.1", "y"); r = run(d, "a", "0"); assert r.returncode == 0 and state(d) == {"a": ""}, (r, state(d))
with tempfile.TemporaryDirectory() as d:
    put(d, "a", ""); put(d, "a.1", "y"); r = run(d, "a", "2"); assert r.returncode == 0 and state(d) == {"a": "", "a.1": "y"}, state(d)
    r = run(d, "missing", "2"); assert r.returncode == 0 and r.stderr == "" and state(d) == {"a": "", "a.1": "y"}
with tempfile.TemporaryDirectory() as d:
    put(d, "a", "x")
    for args in [[], ["a"], ["a", "-1"], ["a", "x"], ["a", ""], ["a", "1", "2"], ["a", "1x"]]:
        r = run(d, *args); assert r.returncode == 2 and r.stderr.strip() and not r.stdout and state(d) == {"a": "x"}, (args, r)
with tempfile.TemporaryDirectory() as d:
    put(d, "a", "x"); [put(d, f"a.{i}", str(i)) for i in range(1, 13)]
    run(d, "a", "11"); s = state(d); assert s["a.11"] == "10" and s["a.10"] == "9" and "a.12" not in s and s["a.1"] == "x", s
