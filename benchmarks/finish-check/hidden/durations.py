import sys, os; sys.path.insert(0, os.getcwd())
from durations.durations import parse, format
ok = {"1h30m": 5400, "2w 3d": 1468800, " 1d  2s ": 86402, "-1h 1s": -3601, "0s": 0, "90m": 5400, "-2w": -1209600}
for text, want in ok.items():
    assert parse(text) == want, (text, parse(text))
for bad in ["", "  ", "5", "1x", "1m1h", "1h1h", "1h foo", "foo1h", "1h-5m", "-", "1.5h", "1h 5", "--1h"]:
    try:
        got = parse(bad)
    except ValueError:
        continue
    raise AssertionError((bad, got))
for n in list(range(-100000, 100000, 37)) + [0, 1, -1, 604800, -604801, 10**9]:
    assert parse(format(n)) == n, (n, format(n))
assert format(0) == "0s" and format(-3601) == "-1h1s" and format(694861) == "1w1d1h1m1s"
