#!/bin/sh
# SessionEnd: keep one memory for the session that ended. Claude Code gives the
# hook 1.5 s. Does nothing without memorycard.
command -v memorycard >/dev/null 2>&1 || exit 0
memorycard session ingest --from claude-session-end >/dev/null 2>&1
exit 0
