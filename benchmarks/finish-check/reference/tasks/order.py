import heapq
class CycleError(ValueError):
    def __init__(self, cycle):
        super().__init__("cycle: " + " -> ".join(map(str, cycle[:20])))
        self.cycle = cycle
def order(tasks):
    index = {name: i for i, name in enumerate(tasks)}
    waiting, users = {}, {name: [] for name in tasks}
    for name, deps in tasks.items():
        unique = set(deps)
        for dep in deps:
            if dep not in index:
                raise KeyError(dep)
        for dep in unique:
            users[dep].append(name)
        waiting[name] = len(unique)
    names = list(tasks)
    ready = [index[n] for n in tasks if not waiting[n]]
    heapq.heapify(ready)
    done = []
    while ready:
        name = names[heapq.heappop(ready)]
        done.append(name)
        for user in users[name]:
            waiting[user] -= 1
            if not waiting[user]:
                heapq.heappush(ready, index[user])
    if len(done) < len(names):
        node = next(n for n in names if waiting[n])
        seen, path = {}, []
        while node not in seen:
            seen[node] = len(path); path.append(node)
            node = next(d for d in tasks[node] if waiting[d])
        raise CycleError(path[seen[node]:] + [node])
    return done
