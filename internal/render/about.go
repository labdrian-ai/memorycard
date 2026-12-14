package render

import (
	"fmt"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

// About renders the memories of `memorycard about`: one title line each, in
// the form of a search result, and nothing when there are none.
func About(r memory.AboutResult) string {
	var b strings.Builder
	for _, m := range r.Memories {
		fmt.Fprintf(&b, "#%d %s: %s\n", m.ID, m.Type, m.Title)
	}
	return b.String()
}
