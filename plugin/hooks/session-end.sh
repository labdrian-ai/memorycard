#!/bin/sh
# SessionEnd: keep one memory for the session that ended. Claude Code gives the
# hook 1.5 s. Does nothing without memorycard.
# DIAGNOSTIC (work session-episode): logs to ~/.cache/memorycard-diag/plugin-hook.log; restore with git checkout.
dl="$HOME/.cache/memorycard-diag/plugin-hook.log"
printf '%s start root=%s db=%s path=%s pwd=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)" "${CLAUDE_PLUGIN_ROOT:-UNSET}" "${MEMORYCARD_DB:-default}" "$(command -v memorycard || echo MISSING)" "$PWD" >> "$dl"
command -v memorycard >/dev/null 2>&1 || exit 0
memorycard session ingest --from claude-session-end >>"$dl" 2>&1
printf '%s end exit=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)" "$?" >> "$dl"
exit 0
