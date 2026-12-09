#!/bin/sh
# PostCompact: keep one session summary. Does nothing without memorycard.
command -v memorycard >/dev/null 2>&1 || exit 0
memorycard session ingest --from claude-postcompact >/dev/null 2>&1
exit 0
