#!/bin/sh
usage() { echo "usage: rotate.sh FILE KEEP" >&2; exit 2; }
[ $# -eq 2 ] || usage
case $2 in ''|*[!0-9]*) usage ;; esac
file=$1 keep=$2
case $file in /*) ;; *) file=./$file ;; esac
[ -s "$file" ] || exit 0
for old in "$file".*; do
  n=${old##*.}
  case $n in ''|*[!0-9]*) continue ;; esac
  [ "$n" -ge "$keep" ] && [ "$n" -gt 0 ] && rm -f "$old"
done
i=$keep
while [ "$i" -gt 1 ]; do
  p=$((i-1))
  [ ! -e "$file.$p" ] || mv "$file.$p" "$file.$i"
  i=$p
done
[ "$keep" -eq 0 ] || cp -p "$file" "$file.1"
: > "$file"
