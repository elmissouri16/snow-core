"""Check one codebase-lookup benchmark task from inside its workspace."""
import json
import pathlib
import re
import subprocess
import sys

task = sys.argv[1]
root = pathlib.Path.cwd()


def vet(package):
    result = subprocess.run(["go", "vet", package], capture_output=True, text=True)
    assert result.returncode == 0, result.stderr[-1500:]


def uses(directory, pattern):
    found = {}
    for path in sorted((root / directory).rglob("*.go")):
        count = len(re.findall(pattern, path.read_text()))
        if count:
            found[str(path.relative_to(root))] = count
    return found


if task == "rename":
    assert not uses("internal/tools/builtin", r"\bnonNilContext\b"), "old name remains"
    assert sum(uses("internal/tools/builtin", r"\bcontextOrBackground\b").values()) >= 5
    assert uses("internal/plugin", r"\bnonNilContext\b") == {"internal/plugin/manager.go": 4, "internal/plugin/reload.go": 4}
    assert not uses("internal/plugin", r"\bcontextOrBackground\b"), "other package changed"
    vet("./internal/tools/builtin")
elif task == "debug-env":
    reads = uses("internal/tui", r'Getenv\("SNOW_DEBUG"\)|LookupEnv\("SNOW_DEBUG"\)')
    calls = uses("internal/tui", r"\bdebugEnabled\(\)")
    assert sum(reads.values()) == 2 and reads.get("internal/tui/runtime.go", 0) >= 1, reads
    assert sum(calls.values()) == 4 and calls.get("internal/tui/events.go", 0) >= 2 and calls.get("internal/tui/reducer.go", 0) >= 1, calls
    vet("./internal/tui")
else:
    want = json.loads((pathlib.Path(__file__).parent / "expected.json").read_text())[task]
    got = json.loads((root / "answer.json").read_text())
    if task == "timeouts":
        key = lambda item: (item["file"], item["function"], item["seconds"])
        got, want = sorted(map(key, got)), sorted(map(key, want))
    assert got == want, f"missing or wrong: {got!r}"
