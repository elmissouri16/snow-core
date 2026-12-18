import sys, os; sys.path.insert(0, os.getcwd())
from datetime import datetime as DT, timedelta as TD, timezone as TZ
from zoneinfo import ZoneInfo
from bookings.calendar import free_slots
U = TZ.utc
t = lambda h, m=0: DT(2026, 3, 2, h, m, tzinfo=U)
H = TD(hours=1); M = TD(minutes=1)
assert free_slots([(t(10), t(14)), (t(11), t(12))], t(9), t(17), H) == [(t(9), t(10)), (t(14), t(17))]
assert free_slots([(t(7), t(10)), (t(16), t(20)), (t(1), t(2)), (t(21), t(22))], t(9), t(17), H) == [(t(10), t(16))]
assert free_slots([(t(8), t(20))], t(9), t(17), M) == [] and free_slots([], t(9), t(17), H) == [(t(9), t(17))]
assert free_slots([(t(12), t(13))], t(9), t(17), H, buffer=30 * M) == [(t(9), t(11, 30)), (t(13, 30), t(17))]
assert free_slots([(t(8), t(8, 50)), (t(17, 10), t(18))], t(9), t(17), H, buffer=30 * M) == [(t(9, 20), t(16, 40))]
assert free_slots([(t(10), t(11)), (t(11), t(12))], t(9), t(13), TD(0)) == [(t(9), t(10)), (t(12), t(13))]
ny = ZoneInfo("America/New_York")
a, b = DT(2026, 3, 8, 1, 30, tzinfo=ny), DT(2026, 3, 8, 3, 15, tzinfo=ny)
assert free_slots([], a, b, H) == [], "45 real minutes is not an hour"
r = free_slots([], a, b, 45 * M); assert r == [(a, b)] and all(x.utcoffset() == TD(0) for s in r for x in s), r
c, d = DT(2026, 11, 1, 0, 30, tzinfo=ny), DT(2026, 11, 1, 2, 0, tzinfo=ny)
assert len(free_slots([], c, d, 2 * H)) == 1
bk = [(t(12), t(13)), (t(10), t(11))]; free_slots(bk, t(9), t(17), H); assert bk == [(t(12), t(13)), (t(10), t(11))]
n = DT(2026, 3, 2, 9)
for args in [([(n, t(10))], t(9), t(17), H), ([], n, t(17), H), ([], t(9), n, H), ([(t(10), t(10))], t(9), t(17), H), ([(t(11), t(10))], t(9), t(17), H), ([(t(3), t(2))], t(9), t(17), H)]:
    try: free_slots(*args)
    except ValueError: continue
    raise AssertionError(args)
