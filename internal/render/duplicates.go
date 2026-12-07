package render

import (
	"fmt"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

// Duplicates formats a duplicates report. limit cuts the list to that many
// groups; 0 prints them all. The counts are of the whole list.
func Duplicates(project string, min float64, r memory.DuplicatesReport, limit int) string {
	var b strings.Builder
	if project == "" {
		b.WriteString("every project\n")
	} else {
		fmt.Fprintf(&b, "project: %s\n", project)
	}
	fmt.Fprintf(&b, "learnings compared: %d", r.Learnings)
	if r.NoVector > 0 {
		fmt.Fprintf(&b, " (%d without a vector of %s, left out)", r.NoVector, r.Model)
	}
	repeats := 0
	for _, g := range r.Groups {
		repeats += len(g.Repeats)
	}
	n := shown(len(r.Groups), limit)
	fmt.Fprintf(&b, "\nrepeats of a group's first learning at %g or above: %d, in %d groups%s\n",
		min, repeats, len(r.Groups), cut("largest", n, len(r.Groups)))
	if n > 0 {
		b.WriteString("read both before archiving: a newer one may correct the older\n")
	}
	for _, g := range r.Groups[:n] {
		in := ""
		if project == "" {
			in = " [" + g.Project + "]"
		}
		fmt.Fprintf(&b, "\n#%d %s%s: %s%s\n", g.First.ID, day(g.First.CreatedAt), in, g.First.Title, pin(g.First))
		for _, m := range g.Repeats {
			fmt.Fprintf(&b, "  #%d %s, %.3f: %s%s\n", m.ID, day(m.CreatedAt), m.Score, m.Title, pin(m.Learning))
		}
	}
	return b.String()
}

// pin marks a pinned learning.
func pin(l memory.Learning) string {
	if l.Pinned {
		return " [pinned]"
	}
	return ""
}
