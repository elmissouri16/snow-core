import re
N = r"(?:0|[1-9][0-9]*)"
I = rf"(?:{N}|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
V = re.compile(rf"({N})\.({N})\.({N})(?:-({I}(?:\.{I})*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?")
def key(version):
    m = V.fullmatch(version)
    if not m:
        raise ValueError(version)
    pre = () if m[4] is None else tuple((0, int(p), "") if p.isdigit() else (1, 0, p) for p in m[4].split("."))
    return (int(m[1]), int(m[2]), int(m[3]), m[4] is None, pre)
def latest(versions, stable_only=False):
    return max((v for v in versions if not stable_only or key(v)[3]), key=key, default=None)
