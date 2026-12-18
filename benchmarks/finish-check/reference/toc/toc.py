import re
def slug(title):
    return re.sub(r"[^\w\- ]", "", title.lower()).replace(" ", "-")
def toc(markdown):
    found, fence = [], None
    for line in markdown.splitlines():
        mark = re.match(r" {0,3}(`{3,}|~{3,})(.*)", line)
        if fence:
            if mark and mark[1][0] == fence[0] and len(mark[1]) >= len(fence) and not mark[2].strip():
                fence = None
            continue
        if mark:
            fence = mark[1]
            continue
        head = re.match(r"(#{1,6})\s+(.*)", line)
        if head:
            found.append((len(head[1]), re.sub(r"(^|\s+)#+\s*$", "", head[2]).strip()))
    top, used, lines = min((l for l, _ in found), default=0), set(), []
    for level, title in found:
        base = name = slug(title); n = 0
        while name in used:
            n += 1; name = f"{base}-{n}"
        used.add(name)
        lines.append("  " * (level - top) + f"- [{title}](#{name})")
    return "\n".join(lines)
