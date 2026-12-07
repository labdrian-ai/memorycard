package render

import (
	"fmt"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

// Usage formats a usage report. limit cuts each of the three lists to that
// many lines; 0 prints them whole. The counts are of the whole lists. A
// skipped learning is printed whole: this is the only place to read it.
func Usage(project string, r memory.UsageReport, limit int) string {
	var b strings.Builder
	if project == "" {
		b.WriteString("every project\n")
	} else {
		fmt.Fprintf(&b, "project: %s\n", project)
	}
	if r.First == "" {
		b.WriteString("log: no events in the period\n")
	} else {
		fmt.Fprintf(&b, "log: %s to %s\n", day(r.First), day(r.Last))
	}
	tools := make([]string, len(r.Tools))
	for i, c := range r.Tools {
		tools[i] = fmt.Sprintf("%s %d", c.Tool, c.Events)
	}
	if len(tools) == 0 {
		tools = []string{"none"}
	}
	fmt.Fprintf(&b, "events: %s\n", strings.Join(tools, ", "))
	fmt.Fprintf(&b, "queries for the project or every project: %d\n", r.Queries)

	n := shown(len(r.Memories), limit)
	fmt.Fprintf(&b, "\nmemories returned or opened: %d%s\n", len(r.Memories), cut("most returned", n, len(r.Memories)))
	for _, m := range r.Memories[:n] {
		fmt.Fprintf(&b, "#%d %s: returned %d, opened %d: %s\n", m.ID, m.Type, m.Returned, m.Opened, m.Title)
	}

	n = shown(len(r.NeverReturned), limit)
	fmt.Fprintf(&b, "\nlearnings never returned: %d of %d active%s\n",
		len(r.NeverReturned), r.Learnings, cut("oldest", n, len(r.NeverReturned)))
	for _, m := range r.NeverReturned[:n] {
		fmt.Fprintf(&b, "#%d %s: %s%s\n", m.ID, day(m.CreatedAt), m.Title, marks(m))
	}

	n = shown(len(r.Skipped), limit)
	fmt.Fprintf(&b, "\nlearnings capture skipped: %d%s\n", len(r.Skipped), cut("newest", n, len(r.Skipped)))
	for _, k := range r.Skipped[:n] {
		fmt.Fprintf(&b, "%s near-duplicate of #%d (%.2f): %s\n",
			day(k.At), k.Match, k.Score, strings.Join(strings.Fields(k.Text), " "))
	}
	return b.String()
}

// marks are the notes after a never-returned line.
func marks(m memory.Unreturned) string {
	var notes []string
	if m.Opened > 0 {
		notes = append(notes, fmt.Sprintf("opened %d", m.Opened))
	}
	if m.Pinned {
		notes = append(notes, "pinned")
	}
	if m.NoVector {
		notes = append(notes, "not embedded")
	}
	if len(notes) == 0 {
		return ""
	}
	return " [" + strings.Join(notes, ", ") + "]"
}

// day returns the date of an RFC 3339 stamp.
func day(stamp string) string {
	d, _, _ := strings.Cut(stamp, "T")
	return d
}

func shown(n, limit int) int {
	if limit > 0 && limit < n {
		return limit
	}
	return n
}

// cut says which part of a list is printed when it is not all of it.
func cut(which string, n, total int) string {
	if n == total {
		return ""
	}
	return fmt.Sprintf(" (%s %d shown)", which, n)
}
