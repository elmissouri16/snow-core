from decimal import ROUND_HALF_UP, Decimal
def _d(value):
    return value if isinstance(value, Decimal) else Decimal(str(value))
def _cents(value):
    return value.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)
def line_amount(price, quantity, discount=0):
    return _cents(_d(price) * _d(quantity) * (100 - _d(discount)) / 100)
def order_total(lines, tax_rate):
    return _cents(sum((line_amount(*line) for line in lines), Decimal(0)) * (1 + _d(tax_rate)))
