"""Build a table of contents from Markdown headings."""


def slug(title):
    return title.lower().replace(" ", "-")


def toc(markdown):
    lines = []
    for line in markdown.splitlines():
        if line.startswith("#"):
            level = len(line) - len(line.lstrip("#"))
            title = line.lstrip("#").strip()
            lines.append("  " * (level - 1) + f"- [{title}](#{slug(title)})")
    return "\n".join(lines)
