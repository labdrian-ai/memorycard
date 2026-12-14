package render

import (
	"fmt"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

// Names formats a names report. It prints counts only, never a memory's text.
func Names(project string, r memory.NamesReport) string {
	var b strings.Builder
	if project == "" {
		fmt.Fprintf(&b, "every project: %d projects\n", r.Projects)
	} else {
		fmt.Fprintf(&b, "project: %s\n", project)
	}
	fmt.Fprintf(&b, "memories: %d (%d session summaries left out)\n", r.Memories, r.SessionSummaries)
	if r.Memories == 0 {
		return b.String()
	}
	fmt.Fprintf(&b, "with a name in the title or the body: %d (%d%%)\n", r.WithNameTitleBody, percent(r.WithNameTitleBody, r.Memories))
	fmt.Fprintf(&b, "with a name in the title: %d (%d%%)\n", r.WithNameTitle, percent(r.WithNameTitle, r.Memories))
	fmt.Fprintf(&b, "with a topic key: %d (%d%%)\n", r.WithTopicKey, percent(r.WithTopicKey, r.Memories))
	fmt.Fprintf(&b, "with neither a name nor a topic key: %d\n", r.WithNeither)

	b.WriteString("\nby type, memories and those with a name in the title:\n")
	for _, t := range r.ByType {
		fmt.Fprintf(&b, "  %s: %d, %d%%\n", t.Type, t.Memories, percent(t.WithTitleName, t.Memories))
	}

	fmt.Fprintf(&b, "\nnames: %d\n", r.Names)
	fmt.Fprintf(&b, "held by 2 memories or more: %d, in %d memories (%d%%)\n", r.SharedNames, r.SharedMemories, percent(r.SharedMemories, r.Memories))
	fmt.Fprintf(&b, "by place: title %d, body %d, topic key %d\n", r.ByPlace.Title, r.ByPlace.Body, r.ByPlace.TopicKey)
	var kinds []string
	for _, k := range r.ByKind {
		kinds = append(kinds, fmt.Sprintf("%s %d", k.Kind, k.Names))
	}
	fmt.Fprintf(&b, "by kind: %s\n", strings.Join(kinds, ", "))
	h := r.Holding
	fmt.Fprintf(&b, "by memories holding it: 1: %d, 2-3: %d, 4-9: %d, 10-29: %d, 30+: %d\n", h[0], h[1], h[2], h[3], h[4])
	fmt.Fprintf(&b, "names per memory, median: title %d, title and body %d\n", r.MedianTitle, r.MedianTitleBody)

	b.WriteString("\ncandidate link rules: pairs of memories of one project that share names, leaving\n")
	b.WriteString("out a name held by more than a share of its project's memories (and by more than 3)\n")
	labels := [7]string{"a name in both titles", "1 name or more", "2 names or more", "3 names or more",
		"4 names or more", "6 names or more", "the topic key's name"}
	b.WriteString("\n")
	for _, s := range r.Shares {
		fmt.Fprintf(&b, "share %d%%\n", s.Percent)
		for i, rule := range s.Rules {
			fmt.Fprintf(&b, "  %s: %d pairs, %d memories (%d%%), %d to read each (median)\n",
				labels[i], rule.Pairs, rule.Memories, percent(rule.Memories, r.Memories), rule.Median)
		}
	}
	d := r.Decided
	b.WriteString("\ndecided link rule: a name in both titles, the topic key's name, or 3 names in the title or the body; a name links when at most 3% of its project's memories hold it and at most 40, or 3 or fewer\n")
	fmt.Fprintf(&b, "  pairs %d, linked memories %d, median %d\n", d.Pairs, d.Memories, d.Median)
	fmt.Fprintf(&b, "  groups %d, memories in them %d, largest %d\n", d.Groups, d.GroupMemories, d.Largest)
	return b.String()
}

// percent is a/b as a whole number, rounded half up; 0 when b is 0.
func percent(a, b int) int {
	if b == 0 {
		return 0
	}
	return (200*a + b) / (2 * b)
}
