import sys, os; sys.path.insert(0, os.getcwd())
import json, subprocess, sys, tempfile
from decimal import Decimal as D
from shop import pricing, report
assert not hasattr(pricing, "line_total")
a = pricing.line_amount(1.005, 1); assert a == D("1.01") and isinstance(a, D), a
assert pricing.line_amount("2.675", 1) == D("2.68") and pricing.line_amount(D("0.1"), 3, 50) == D("0.15")
assert pricing.line_amount(10, 3, 12.5) == D("26.25") and pricing.line_amount(0.35, 1, 10) == D("0.32")
t = pricing.order_total([(1.005, 1), (0.35, 1, 10)], 0.075); assert t == D("1.43") and isinstance(t, D), t
assert pricing.order_total([], 0.2) == 0 and str(pricing.line_amount(1, 1)) == "1.00"
assert report.render({"A": [(1.005, 1)]}) == "A: 1.01\nA total: 1.21"
with tempfile.NamedTemporaryFile("w", suffix=".json") as f:
    json.dump({"A": [[1.005, 1], [2, 2, 10]]}, f); f.flush()
    out = subprocess.run([sys.executable, "-m", "shop.cli", f.name], capture_output=True, text=True)
assert out.stdout == "A: 1.01\nA: 3.60\nA total: 5.07\n", (out.stdout, out.stderr)
