package render

import (
	"fmt"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

// Repeats formats the question topics. limit cuts the topics shown; 0 prints
// them all. The count is of all of them.
func Repeats(project string, r memory.RepeatsReport, limit int) string {
	var b strings.Builder
	if project == "" {
		b.WriteString("every project\n")
	} else {
		fmt.Fprintf(&b, "project: %s\n", project)
	}
	if len(r.Topics) == 0 {
		b.WriteString("question topics: none\n")
		return b.String()
	}
	n := shown(len(r.Topics), limit)
	fmt.Fprintf(&b, "question topics: %d%s\n", len(r.Topics), cut("largest", n, len(r.Topics)))
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, t := range r.Topics[:n] {
		label := fmt.Sprintf("q%d", t.ID)
		if project == "" {
			label += " [" + t.Project + "]"
		}
		fmt.Fprintf(&b, "\n%s: %d questions on %d days", label, len(t.Questions), t.Days)
		if len(t.Shared) > 0 {
			fmt.Fprintf(&b, "; most share: %s", strings.Join(t.Shared, ", "))
		}
		b.WriteString("\n")
		for _, q := range t.Questions {
			fmt.Fprintf(&b, "  %s %s\n", q.Day, line(q.Text))
		}
		if len(t.Returned) == 0 {
			b.WriteString("  returned: none\n")
			continue
		}
		b.WriteString("  returned:\n")
		for _, m := range t.Returned {
			fmt.Fprintf(&b, "    #%d %s, by %d: %s\n", m.ID, m.Type, m.Count, line(m.Title))
		}
	}
	return b.String()
}
