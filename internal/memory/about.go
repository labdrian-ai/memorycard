package memory

import (
	"context"
	"sort"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/names"
)

// AboutLines is the most memories About returns: topic-index-12 chose 10 on the
// measurement of 336 briefs in the spec of topic-index.
const AboutLines = 10

// AboutInput is the text About reads the names of. An empty Project means
// every project.
type AboutInput struct {
	Project string
	Text    string
}

// AboutMemory is one memory About returns: what a title line shows.
type AboutMemory struct {
	ID    int64
	Type  string
	Title string
}

// AboutResult is the memories whose title holds a name of the text, and the
// names of the text that some returned or matching title held.
type AboutResult struct {
	Memories []AboutMemory // most distinct names first, ties by the higher id; at most AboutLines
	Names    []string      // sorted
}

// About returns the active memories of the project, session summaries
// excepted, whose title holds a name of the text: the name must be in
// names.In(title), not only a word of it. It reads only the word index and the
// memories table: it never calls the embedder and writes nothing, not even the
// usage log, which is the entry point's.
func (s *Service) About(ctx context.Context, in AboutInput) (AboutResult, error) {
	asked := names.In(in.Text)
	type cand struct {
		m     AboutMemory
		count int
	}
	cands := map[int64]*cand{}
	held := map[string]bool{}
	for name := range asked {
		phrase := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		rows, err := s.db.SQL().QueryContext(ctx,
			`select m.id, m.type, m.title from fts join memories m on m.id = fts.rowid
			  where fts match ? and m.status = 'active' and m.type <> 'session_summary'
			    and (? = '' or m.project = ?)`,
			"title : "+phrase, in.Project, in.Project)
		if err != nil {
			return AboutResult{}, err
		}
		for rows.Next() {
			var m AboutMemory
			if err := rows.Scan(&m.ID, &m.Type, &m.Title); err != nil {
				rows.Close()
				return AboutResult{}, err
			}
			if _, ok := names.In(m.Title)[name]; !ok {
				continue
			}
			c := cands[m.ID]
			if c == nil {
				c = &cand{m: m}
				cands[m.ID] = c
			}
			c.count++
			held[name] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return AboutResult{}, err
		}
		rows.Close()
	}
	list := make([]*cand, 0, len(cands))
	for _, c := range cands {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].m.ID > list[j].m.ID
	})
	if len(list) > AboutLines {
		list = list[:AboutLines]
	}
	r := AboutResult{Memories: make([]AboutMemory, 0, len(list)), Names: []string{}}
	for _, c := range list {
		r.Memories = append(r.Memories, c.m)
	}
	for n := range held {
		r.Names = append(r.Names, n)
	}
	sort.Strings(r.Names)
	return r, nil
}
