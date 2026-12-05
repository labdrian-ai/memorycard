#!/bin/sh
# SessionStart: print the project digest (stdout reaches Claude).
command -v memorycard >/dev/null 2>&1 || exit 0
if [ -n "${CLAUDE_PROJECT_DIR:-}" ]; then
  cd "${CLAUDE_PROJECT_DIR}" 2>/dev/null || true
fi
memorycard context 2>/dev/null
exit 0
