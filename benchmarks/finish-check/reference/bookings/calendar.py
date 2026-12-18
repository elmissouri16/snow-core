from datetime import timedelta, timezone
def _utc(value):
    if value.utcoffset() is None:
        raise ValueError("timezone-aware datetimes required")
    return value.astimezone(timezone.utc)
def free_slots(bookings, start, end, minimum, buffer=timedelta(0)):
    start, end = _utc(start), _utc(end)
    busy = []
    for begin, finish in bookings:
        begin, finish = _utc(begin), _utc(finish)
        if finish <= begin:
            raise ValueError("booking must end after it starts")
        busy.append((begin - buffer, finish + buffer))
    slots, cursor = [], start
    for begin, finish in sorted(busy) + [(end, end)]:
        begin = min(begin, end)
        if begin > cursor and begin - cursor >= minimum:
            slots.append((cursor, begin))
        cursor = max(cursor, finish)
    return slots
