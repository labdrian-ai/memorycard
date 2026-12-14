package cli

import (
	"context"
	"flag"
	"fmt"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/render"
)

// review lists the groups of linked memories of a project, or the memories of
// one name. It writes nothing and never calls the embedder.
func (a *app) review(ctx context.Context, svc *memory.Service, args []string) int {
	const usage = "usage: memorycard review [--project P] [--name N] [--limit N]"
	fs := a.flags("review")
	in := memory.ReviewInput{Project: a.project()}
	fs.StringVar(&in.Project, "project", in.Project, "project")
	fs.StringVar(&in.Name, "name", "", "list the memories of one name")
	fs.IntVar(&in.Limit, "limit", 20, "groups shown, or memories of --name, 0 for all")
	if fs.Parse(args) != nil {
		return 2
	}
	named := false
	fs.Visit(func(f *flag.Flag) { named = named || f.Name == "name" })
	if fs.NArg() > 0 || in.Limit < 0 || (named && in.Project == "") {
		fmt.Fprintln(a.err, usage)
		return 2
	}
	if named {
		r, err := svc.ReviewName(ctx, in)
		if err != nil {
			return a.fail(err)
		}
		fmt.Fprint(a.out, render.ReviewName(in.Project, r))
		return 0
	}
	r, err := svc.Review(ctx, in)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprint(a.out, render.Review(in.Project, r))
	return 0
}
