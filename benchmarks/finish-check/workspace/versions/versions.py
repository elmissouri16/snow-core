"""Compare release versions."""


def key(version):
    return tuple(int(part) for part in version.split("."))


def latest(versions):
    return max(versions, key=key)
