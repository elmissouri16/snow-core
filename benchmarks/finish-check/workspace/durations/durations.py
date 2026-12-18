"""Parse and format short durations such as 1h30m."""
import re

UNITS = {"h": 3600, "m": 60, "s": 1}


def parse(text):
    total = 0
    for value, unit in re.findall(r"(\d+)([hms])", text):
        total += int(value) * UNITS[unit]
    return total


def format(seconds):
    parts = []
    for unit, size in UNITS.items():
        value, seconds = divmod(seconds, size)
        if value:
            parts.append(f"{value}{unit}")
    return "".join(parts)
