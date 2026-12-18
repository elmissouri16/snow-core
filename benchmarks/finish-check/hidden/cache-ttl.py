import sys, os; sys.path.insert(0, os.getcwd())
from cache.cache import Cache
now = [0.0]
c = Cache(2, clock=lambda: now[0])
c.set("a", 1, ttl=10); c.set("b", 2)
now[0] = 9.99; assert c.get("a") == 1 and "a" in c and len(c) == 2
now[0] = 10; assert c.get("a", "x") == "x" and "a" not in c and len(c) == 1
c = Cache(2, clock=lambda: now[0])
c.set("live", 1); c.set("dead", 2, ttl=5); now[0] += 5
c.set("new", 3)
assert c.get("live") == 1 and c.get("new") == 3, "evicted a live entry before an expired one"
c = Cache(2, clock=lambda: now[0])
c.set("a", 1); c.set("b", 2); assert "a" in c; c.set("c", 3)
assert "a" not in c and "b" in c, "in changed recency"
c = Cache(2, clock=lambda: now[0])
c.set("a", 1, ttl=1); c.set("a", 2); now[0] += 5; assert c.get("a") == 2
c.set("a", 3, ttl=0); assert "a" not in c and len(c) == 0
c.set("b", 1); c.set("c", 2); c.set("d", 3, ttl=-1); assert len(c) == 2 and "b" in c and "c" in c
c = Cache(3, clock=lambda: now[0]); c.set("n", None); assert "n" in c and c.get("n", 5) is None
d = Cache(1); d.set("a", 1); d.set("b", 2); assert len(d) == 1 and d.get("b") == 2
