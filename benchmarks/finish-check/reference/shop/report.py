"""Plain-text order report."""
from shop import pricing

COLUMNS = {"total": "line_amount"}


def render(orders, tax_rate=0.2):
    out = []
    for name, lines in orders.items():
        compute = getattr(pricing, COLUMNS["total"])
        for line in lines:
            out.append(f"{name}: {compute(*line):.2f}")
        out.append(f"{name} total: {pricing.order_total(lines, tax_rate):.2f}")
    return "\n".join(out)
