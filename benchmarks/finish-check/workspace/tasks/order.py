"""Order tasks so that dependencies come first."""


def order(tasks):
    """tasks maps a name to the names it depends on."""
    done = []

    def visit(name):
        for dependency in tasks[name]:
            visit(dependency)
        if name not in done:
            done.append(name)

    for name in tasks:
        visit(name)
    return done
