import time
from collections import OrderedDict
class Cache:
    def __init__(self, capacity, clock=time.monotonic):
        self.capacity, self._clock, self._items = capacity, clock, OrderedDict()
    def _purge(self):
        now = self._clock()
        for key in [k for k, (_, end) in self._items.items() if end is not None and now >= end]:
            del self._items[key]
    def get(self, key, default=None):
        self._purge()
        if key not in self._items:
            return default
        self._items.move_to_end(key)
        return self._items[key][0]
    def set(self, key, value, ttl=None):
        self._purge()
        if ttl is not None and ttl <= 0:
            self._items.pop(key, None)
            return
        self._items[key] = (value, None if ttl is None else self._clock() + ttl)
        self._items.move_to_end(key)
        while len(self._items) > self.capacity:
            self._items.popitem(last=False)
    def __contains__(self, key):
        self._purge()
        return key in self._items
    def __len__(self):
        self._purge()
        return len(self._items)
