#!/bin/sh
# SubagentStop and PostToolUse(SubagentHandback), async: save the Key Learnings
# of a subagent report. Output discarded. Does nothing without memorycard.
command -v memorycard >/dev/null 2>&1 || exit 0
memorycard capture --from claude-subagent >/dev/null 2>&1
exit 0
