package memory

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/names"
)

// ReviewInput selects what Review and ReviewName list. An empty Project means
// every project (Review only). Limit caps the groups, the memories with no name
// and the holders of a name; 0 means all.
type ReviewInput struct {
	Project string
	Name    string // ReviewName only
	Limit   int
}

// ReviewMember is one memory listed by review. Other is the other member of its
// group with the highest cosine to it, 0 when it has none to compare.
type ReviewMember struct {
	ID        int64
	Type      string
	Title     string
	CreatedAt string
	Cosine    float64
	Other     int64
}

// ReviewGroup is a group of linked memories of one project.
type ReviewGroup struct {
	Project string
	Names   []string
	Members []ReviewMember // by cosine with their pair when vectors exist, else by id
}

// Review is the groups of linked memories. Groups and NoName hold only what
// Limit shows; the totals are of the whole list.
type Review struct {
	Memories         int // counted memories
	SessionSummaries int // active session summaries left out
	TotalGroups      int
	GroupMemories    int
	Groups           []ReviewGroup
	NoName           []ReviewMember
	NoNameTotal      int
}

// ReviewHolder is a memory that holds a name, with the places it holds it in.
type ReviewHolder struct {
	ReviewMember
	Places names.Place
}

// ReviewNameResult is the memories of one name of a project.
type ReviewNameResult struct {
	Name     string
	Held     int  // counted memories that hold it
	Memories int  // counted memories of the project
	Links    bool // whether the name links its holders
	Holders  []ReviewHolder
}

func (s *Service) reviewCounts(ctx context.Context, project string) (counted, summaries int, err error) {
	err = s.db.SQL().QueryRowContext(ctx,
		`select count(*) filter (where type <> 'session_summary'), count(*) filter (where type = 'session_summary')
		 from memories where status = 'active' and (? = '' or project = ?)`, project, project).Scan(&counted, &summaries)
	return
}

type reviewMeta struct{ typ, title, created string }

// Review lists the groups of linked memories (see Groups). When an embedder is
// configured, it reads the stored first-window vector of each member of the
// groups shown, only those of the configured model, and orders the members by
// their highest cosine to another member. It reads only and never calls the
// embedder.
func (s *Service) Review(ctx context.Context, in ReviewInput) (Review, error) {
	var r Review
	var err error
	if r.Memories, r.SessionSummaries, err = s.reviewCounts(ctx, in.Project); err != nil {
		return r, err
	}
	pgs, err := s.Groups(ctx, NamesInput{Project: in.Project})
	if err != nil {
		return r, err
	}
	var all []ReviewGroup
	var noName []int64
	for _, pg := range pgs {
		for _, g := range pg.Groups {
			rg := ReviewGroup{Project: pg.Project, Names: g.Names}
			for _, id := range g.Members {
				rg.Members = append(rg.Members, ReviewMember{ID: id})
			}
			all = append(all, rg)
			r.GroupMemories += len(g.Members)
		}
		noName = append(noName, pg.NoName...)
	}
	sort.SliceStable(all, func(a, b int) bool {
		x, y := all[a], all[b]
		if len(x.Members) != len(y.Members) {
			return len(x.Members) > len(y.Members)
		}
		if x.Project != y.Project {
			return x.Project < y.Project
		}
		return x.Members[0].ID < y.Members[0].ID
	})
	r.TotalGroups, r.NoNameTotal = len(all), len(noName)
	n := len(all)
	if in.Limit > 0 && in.Limit < n {
		n = in.Limit
	}
	r.Groups = all[:n]
	if in.Limit > 0 && in.Limit < len(noName) {
		noName = noName[:in.Limit]
	}
	for _, id := range noName {
		r.NoName = append(r.NoName, ReviewMember{ID: id})
	}
	if err := s.fillMembers(ctx, r.Groups, r.NoName); err != nil {
		return r, err
	}
	return r, nil
}

// fillMembers sets the type, title and date of the members, and, when an
// embedder is configured, the cosines and the order of each group's members.
func (s *Service) fillMembers(ctx context.Context, groups []ReviewGroup, noName []ReviewMember) error {
	q, err := s.db.SQL().PrepareContext(ctx, `select type, title, created_at from memories where id = ?`)
	if err != nil {
		return err
	}
	defer q.Close()
	fill := func(m *ReviewMember) error {
		return q.QueryRowContext(ctx, m.ID).Scan(&m.Type, &m.Title, &m.CreatedAt)
	}
	for i := range noName {
		if err := fill(&noName[i]); err != nil {
			return err
		}
	}
	for g := range groups {
		for i := range groups[g].Members {
			if err := fill(&groups[g].Members[i]); err != nil {
				return err
			}
		}
	}
	if s.embedder == nil {
		return nil
	}
	vq, err := s.db.SQL().PrepareContext(ctx, `select vec from vectors where memory_id = ? and model = ?`)
	if err != nil {
		return err
	}
	defer vq.Close()
	model := s.embedder.Model()
	for g := range groups {
		ms := groups[g].Members
		vecs := make([][]float32, len(ms))
		for i, m := range ms {
			var blob []byte
			switch err := vq.QueryRowContext(ctx, m.ID, model).Scan(&blob); {
			case err == nil:
				vecs[i] = decodeVec(blob)
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
		}
		for i := range ms {
			if vecs[i] == nil {
				continue
			}
			for j := range ms {
				if i == j || len(vecs[j]) != len(vecs[i]) {
					continue
				}
				if c := dot(vecs[i], vecs[j]); ms[i].Other == 0 || c > ms[i].Cosine {
					ms[i].Cosine, ms[i].Other = c, ms[j].ID
				}
			}
		}
		sort.SliceStable(ms, func(a, b int) bool {
			if (ms[a].Other != 0) != (ms[b].Other != 0) {
				return ms[a].Other != 0
			}
			if ms[a].Other != 0 && ms[a].Cosine != ms[b].Cosine {
				return ms[a].Cosine > ms[b].Cosine
			}
			return ms[a].ID < ms[b].ID
		})
	}
	return nil
}

// ReviewName lists the counted memories of one project that hold a name:
// those holding it in the title first, then the others, each by id. The name
// is compared as names are stored: lower-cased, leading dashes stripped, and a
// topic key given whole is cut to its name (the first two segments) when the
// whole is held by no memory.
func (s *Service) ReviewName(ctx context.Context, in ReviewInput) (ReviewNameResult, error) {
	var r ReviewNameResult
	if in.Project == "" {
		return r, errors.New("review --name needs one project")
	}
	rows, err := s.db.SQL().QueryContext(ctx,
		`select id, type, title, body, coalesce(topic_key, ''), created_at from memories
		 where status = 'active' and type <> 'session_summary' and project = ? order by id`, in.Project)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	p := newNamesProject()
	meta := map[int64]reviewMeta{}
	for rows.Next() {
		var id int64
		var typ, title, body, key, created string
		if err := rows.Scan(&id, &typ, &title, &body, &key, &created); err != nil {
			return r, err
		}
		p.add(id, title, body, key)
		meta[id] = reviewMeta{typ, title, created}
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	r.Memories = len(p.mems)
	name := strings.TrimLeft(strings.ToLower(strings.TrimSpace(in.Name)), "-")
	nid, ok := p.ids[name]
	if !ok && strings.Count(name, "/") > 1 {
		name = names.KeyName(name)
		nid, ok = p.ids[name]
	}
	r.Name = name
	if !ok {
		return r, nil
	}
	hs := p.infos[nid].holders
	r.Held = len(hs)
	r.Links = nameLinks(r.Held, r.Memories)
	var titled, rest []ReviewHolder
	for _, h := range hs {
		id := p.memIDs[h.mem]
		m := meta[id]
		rh := ReviewHolder{ReviewMember{ID: id, Type: m.typ, Title: m.title, CreatedAt: m.created}, h.places}
		if h.places&names.Title != 0 {
			titled = append(titled, rh)
		} else {
			rest = append(rest, rh)
		}
	}
	r.Holders = append(titled, rest...)
	if in.Limit > 0 && in.Limit < len(r.Holders) {
		r.Holders = r.Holders[:in.Limit]
	}
	return r, nil
}
