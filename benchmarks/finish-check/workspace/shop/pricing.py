"""Order pricing."""


def line_total(price, quantity, discount=0):
    return round(price * quantity * (1 - discount / 100), 2)


def order_total(lines, tax_rate):
    subtotal = sum(line_total(*line) for line in lines)
    return round(subtotal * (1 + tax_rate), 2)
