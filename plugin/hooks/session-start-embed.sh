#!/bin/sh
# SessionStart (async): embed memories saved without a vector. Output discarded.
command -v memorycard >/dev/null 2>&1 || exit 0
memorycard embed >/dev/null 2>&1
exit 0
