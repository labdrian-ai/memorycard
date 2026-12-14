package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/render"
)

// about prints the memories whose title holds a name of the text and logs one
// about event, also when nothing matched.
func (a *app) about(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard about [--project P] [<text>]"
	fs := a.flags("about")
	in := memory.AboutInput{Project: a.project()}
	fs.StringVar(&in.Project, "project", in.Project, "project")
	if fs.Parse(args) != nil {
		return 2
	}
	in.Text = strings.TrimSpace(strings.Join(fs.Args(), " "))
	if fs.NArg() == 0 {
		b, err := io.ReadAll(a.in)
		if err != nil {
			return a.fail(err)
		}
		in.Text = strings.TrimSpace(string(b))
	}
	if in.Text == "" {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	r, err := svc.About(ctx, in)
	if err != nil {
		return a.fail(err)
	}
	ids := make([]int64, 0, len(r.Memories))
	for _, m := range r.Memories {
		ids = append(ids, m.ID)
	}
	a.record(ctx, svc, memory.Event{Tool: memory.EventAbout, Project: in.Project, Query: strings.Join(r.Names, " "), IDs: ids})
	fmt.Fprint(a.out, render.About(r))
	return 0
}
