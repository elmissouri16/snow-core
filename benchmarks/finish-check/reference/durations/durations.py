import re
UNITS = {"w": 604800, "d": 86400, "h": 3600, "m": 60, "s": 1}
PATTERN = re.compile(r"\s*(-?)" + "".join(rf"\s*(?:([0-9]+){u})?" for u in UNITS) + r"\s*")
def parse(text):
    match = PATTERN.fullmatch(text)
    if not match or not any(match.groups()[1:]):
        raise ValueError(text)
    total = sum(int(v) * size for v, size in zip(match.groups()[1:], UNITS.values()) if v)
    return -total if match[1] else total
def format(seconds):
    if seconds == 0:
        return "0s"
    sign, seconds = ("-", -seconds) if seconds < 0 else ("", seconds)
    parts = []
    for unit, size in UNITS.items():
        value, seconds = divmod(seconds, size)
        if value:
            parts.append(f"{value}{unit}")
    return sign + "".join(parts)
