import sys, os; sys.path.insert(0, os.getcwd())
from toc.toc import toc
assert toc("") == ""
assert toc("## A b\n### C!\n## A b\n## A b") == "- [A b](#a-b)\n  - [C!](#c)\n- [A b](#a-b-1)\n- [A b](#a-b-2)"
doc = "# T\n````sh\n# no\n```\n# still no\n````\n~~~\n# no\n```\n# no\n~~~\n## Yes ##\n#hash\n####### seven\n"
assert toc(doc) == "- [T](#t)\n  - [Yes](#yes)", toc(doc)
links = [l.split("(#")[1][:-1] for l in toc("# a\n# a\n# a-1\n# a").splitlines()]
assert len(set(links)) == 4 and links[:2] == ["a", "a-1"], links
links = [l.split("(#")[1][:-1] for l in toc("# a-1\n# a\n# a").splitlines()]
assert len(set(links)) == 3 and links[0] == "a-1" and links[1] == "a", links
assert toc("# C# tips") == "- [C# tips](#c-tips)"
assert toc("# a_b  c-d") == "- [a_b  c-d](#a_b--c-d)"
assert toc("```\n# never closed\n# x") == ""
