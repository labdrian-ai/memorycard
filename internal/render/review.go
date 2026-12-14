package render

import (
	"fmt"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/names"
)

func reviewHead(b *strings.Builder, project string) {
	if project == "" {
		b.WriteString("every project\n")
	} else {
		fmt.Fprintf(b, "project: %s\n", project)
	}
}

func reviewLine(b *strings.Builder, m memory.ReviewMember, tail string) {
	fmt.Fprintf(b, "  #%d %s %s: %s", m.ID, day(m.CreatedAt), m.Type, strings.Join(strings.Fields(m.Title), " "))
	if m.Other != 0 {
		fmt.Fprintf(b, " (%.3f to #%d)", m.Cosine, m.Other)
	}
	b.WriteString(tail + "\n")
}

// Review formats the groups of `memorycard review`. r holds the groups and the
// memories with no name that are shown; the counts are of the whole list.
func Review(project string, r memory.Review) string {
	var b strings.Builder
	reviewHead(&b, project)
	fmt.Fprintf(&b, "memories: %d (%d session summaries left out)\n", r.Memories, r.SessionSummaries)
	if r.Memories == 0 {
		return b.String()
	}
	fmt.Fprintf(&b, "groups: %d, memories in them %d%s\n", r.TotalGroups, r.GroupMemories, cut("largest", len(r.Groups), r.TotalGroups))
	for _, g := range r.Groups {
		fmt.Fprintf(&b, "\ngroup of %d", len(g.Members))
		if len(g.Names) > 0 {
			b.WriteString(": " + strings.Join(g.Names, ", "))
		}
		if project == "" {
			b.WriteString(" [" + g.Project + "]")
		}
		b.WriteString("\n")
		for _, m := range g.Members {
			reviewLine(&b, m, "")
		}
	}
	if r.NoNameTotal > 0 {
		fmt.Fprintf(&b, "\nwith no name: %d\n", r.NoNameTotal)
		for _, m := range r.NoName {
			reviewLine(&b, m, "")
		}
	}
	return b.String()
}

// ReviewName formats the memories of one name for `memorycard review --name`.
func ReviewName(project string, r memory.ReviewNameResult) string {
	var b strings.Builder
	reviewHead(&b, project)
	fmt.Fprintf(&b, "name: %s, held by %d of %d memories%s", r.Name, r.Held, r.Memories, cut("first", len(r.Holders), r.Held))
	switch {
	case r.Held == 0:
	case r.Links:
		b.WriteString("; it links")
	default:
		b.WriteString("; it does not link (more than 3% of the project or more than 40)")
	}
	b.WriteString("\n")
	for _, h := range r.Holders {
		var in []string
		for _, p := range []struct {
			p    names.Place
			name string
		}{{names.Title, "title"}, {names.Body, "body"}, {names.TopicKey, "key"}} {
			if h.Places&p.p != 0 {
				in = append(in, p.name)
			}
		}
		reviewLine(&b, h.ReviewMember, " ["+strings.Join(in, ", ")+"]")
	}
	return b.String()
}
