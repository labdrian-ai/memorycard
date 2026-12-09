#!/bin/sh
# SubagentStart: ask the subagent for a Key Learnings section in its final
# report (stdout JSON reaches the subagent). Does nothing without memorycard.
command -v memorycard >/dev/null 2>&1 || exit 0
cat <<'JSON'
{"hookSpecificOutput":{"hookEventName":"SubagentStart","additionalContext":"If your work taught you something non-obvious that a later agent would need (a cause you found, a pitfall, a fact the code does not show), end your final report with a \"## Key Learnings\" section: a numbered list, one or two self-contained sentences per item (at least 60 characters each). Omit the section when you learned nothing of that kind."}}
JSON
exit 0
