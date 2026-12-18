import sys, os; sys.path.insert(0, os.getcwd())
from versions.versions import key, latest
order = ["0.9.10", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1-0", "1.0.1", "1.10.0"]
assert sorted(reversed(order), key=key) == order
for a, b in zip(order, order[1:]):
    assert key(a) < key(b), (a, b)
assert key("1.0.0+a") == key("1.0.0+b") == key("1.0.0")
assert key("1.0.0-A") < key("1.0.0-a") and key("1.0.0-1") < key("1.0.0--")
assert latest(["1.0.0", "2.0.0-rc.1+x", "1.5.0"]) == "2.0.0-rc.1+x"
assert latest(["1.0.0", "2.0.0-rc.1", "1.5.0+b"], stable_only=True) == "1.5.0+b"
assert latest(["1.0.0-a"], stable_only=True) is None
key("1.0.0-0a.x-y+001")
for bad in ["1.2", "01.2.3", "v1.2.3", "1.0.0-01", "1.0.0-", "1.0.0+", "1.0.0-a..b", "1.2.3.4", "", "1.0.0-a_b", "1.0.0 ", "1.0.0\n", "\u0661.0.0"]:
    try:
        key(bad)
    except ValueError:
        continue
    raise AssertionError(bad)
