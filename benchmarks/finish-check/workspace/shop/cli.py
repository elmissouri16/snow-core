"""Usage: python3 -m shop.cli orders.json"""
import json
import sys

from shop.report import render


def main(argv):
    with open(argv[1]) as handle:
        orders = json.load(handle)
    print(render(orders, tax_rate=0.1))


if __name__ == "__main__":
    main(sys.argv)
