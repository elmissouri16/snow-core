import sys, os; sys.path.insert(0, os.getcwd())
import time
from tasks.order import order, CycleError
assert order({}) == [] and order({"a": ["b", "b"], "b": []}) == ["b", "a"]
assert order({"d": ["c"], "a": [], "c": [], "b": []}) == ["a", "c", "d", "b"], order({"d": ["c"], "a": [], "c": [], "b": []})
assert order({"z": [], "y": ["x"], "x": [], "w": []}) == ["z", "x", "y", "w"]
try: order({"a": ["nope"]}); raise AssertionError("missing accepted")
except KeyError as e: assert e.args[0] == "nope"
g = {"s": ["a"], "a": ["b"], "b": ["c"], "c": ["a"], "t": []}
try: order(g); raise AssertionError("cycle accepted")
except CycleError as e:
    c = list(e.cycle); assert isinstance(e, ValueError) and c[0] == c[-1] and len(c) == 4 and all(y in g[x] for x, y in zip(c, c[1:])), c
try: order({"a": ["a"]}); raise AssertionError("self cycle accepted")
except CycleError as e: assert list(e.cycle) == ["a", "a"]
n = 200000; big = {i: ([i + 1] if i + 1 < n else []) for i in range(n)}
start = time.time(); assert order(big) == list(range(n - 1, -1, -1)); assert time.time() - start < 10
n = 100000; loop = {i: [(i + 1) % n] for i in range(n)}
try: order(loop); raise AssertionError
except CycleError as e: assert len(e.cycle) == n + 1
