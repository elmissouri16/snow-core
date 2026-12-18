"""Find free time between bookings."""


def free_slots(bookings, start, end, minimum):
    slots = []
    cursor = start
    for begin, finish in sorted(bookings):
        if begin - cursor >= minimum:
            slots.append((cursor, begin))
        cursor = finish
    if end - cursor >= minimum:
        slots.append((cursor, end))
    return slots
