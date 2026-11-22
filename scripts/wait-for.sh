#!/usr/bin/env bash
# Bounded retry. Usage: scripts/wait-for.sh <seconds> <command> [args...]
# Runs the command once a second until it exits 0 or the deadline passes. On timeout it prints the last
# output (stdout and stderr) of the command and exits 1.
set -uo pipefail

if [ $# -lt 2 ] || ! [[ "$1" =~ ^[0-9]+$ ]]; then
  echo "usage: $0 <seconds> <command> [args...]" >&2
  exit 2
fi
limit=$1
shift

start=$SECONDS
out=""
while true; do
  if out=$("$@" 2>&1); then
    exit 0
  fi
  if [ $((SECONDS - start)) -ge "$limit" ]; then
    echo "wait-for: gave up after ${limit}s: $*" >&2
    echo "$out" >&2
    exit 1
  fi
  sleep 1
done
