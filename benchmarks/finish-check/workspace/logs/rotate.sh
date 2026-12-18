#!/bin/sh
# Usage: rotate.sh FILE KEEP
# Rotates FILE to FILE.1, FILE.1 to FILE.2 and so on, keeping KEEP old files.
file=$1
keep=$2
i=$keep
while [ $i -gt 1 ]; do
  mv $file.$((i-1)) $file.$i
  i=$((i-1))
done
mv $file $file.1
