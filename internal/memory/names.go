package memory

import (
	"context"
	"sort"

	"github.com/labdrian-ai/memorycard/internal/names"
)

// NamesInput selects what Names counts. An empty Project means every project.
type NamesInput struct {
	Project string
}

// NamesType is one memory type: its memories and those with a name in the title.
type NamesType struct {
	Type          string
	Memories      int
	WithTitleName int
}

// NamesPlaces counts distinct names by a place they were found in; a name found
// in several places counts in each.
type NamesPlaces struct {
	Title, Body, TopicKey int
}

// NamesKind counts distinct names of one kind, the kind the first memory (by
// id) holding the name gives it.
type NamesKind struct {
	Kind  string
	Names int
}

// NamesRule is what one candidate link rule gives.
type NamesRule struct {
	Pairs    int // pairs of memories of one project the rule links
	Memories int // memories in at least one pair
	Median   int // lower median, over all counted memories, of the memories each is paired with
}

// NamesShare holds the seven rules at one share cap. Rules are, in order: a
// name in both titles; 1, 2, 3, 4 and 6 names or more (see NamesRuleMinimums);
// the topic key's name.
type NamesShare struct {
	Percent int // a name held by more than this share of its project's memories (and by more than 3) does not link
	Rules   [7]NamesRule
}

// NamesRuleMinimums is the number of shared names the rules 1 to 5 of
// NamesShare ask for.
var NamesRuleMinimums = [5]int{1, 2, 3, 4, 6}

// NamesSharePercents are the share caps tried.
var NamesSharePercents = [3]int{1, 3, 10}

// NamesReport counts the names of the counted memories: active, not session
// summaries. It holds counts only, never a memory's text or a name.
type NamesReport struct {
	Projects         int // projects with a counted memory
	Memories         int // counted memories
	SessionSummaries int // active session summaries left out

	WithNameTitleBody int // a name with place Title or Body
	WithNameTitle     int // a name with place Title
	WithTopicKey      int // topic key not empty
	WithNeither       int // no name in the title or the body and no topic key

	ByType []NamesType // most memories first, ties by type name

	Names          int // distinct (project, name)
	SharedNames    int // names held by 2 memories or more
	SharedMemories int // memories holding at least one of them
	ByPlace        NamesPlaces
	ByKind         []NamesKind // most first, ties by kind; kinds with no name left out
	// Holding counts names by memories holding them: 1, 2-3, 4-9, 10-29, 30+.
	Holding [5]int
	// MedianTitle and MedianTitleBody are the lower medians over the counted
	// memories of the names with place Title, and with place Title or Body.
	MedianTitle, MedianTitleBody int

	Shares []NamesShare // one per NamesSharePercents

	Decided NamesDecided // the decided link rule
}

// NamesDecided counts what the decided link rule gives (see Groups).
type NamesDecided struct {
	Pairs         int // linked pairs of memories of one project
	Memories      int // memories in at least one pair
	Median        int // lower median, over all counted memories, of the memories each is linked to
	Groups        int // groups of 2 members or more
	GroupMemories int // members of those groups
	Largest       int // members of the largest group, 0 when none
}

type holder struct {
	mem    int32
	places names.Place
}

type nameInfo struct {
	name    string
	kind    names.Kind
	holders []holder
}

type memNames struct {
	names []int32 // ids of its names
	place []names.Place
}

// namesProject is the counted memories of one project and its inverted index.
type namesProject struct {
	memIDs []int64 // memory ids, ascending, as mems
	noName []bool  // no name in the title or the body and no topic key
	mems   []memNames
	ids    map[string]int32
	infos  []nameInfo
}

func newNamesProject() *namesProject { return &namesProject{ids: map[string]int32{}} }

// add indexes one memory and returns how many of its names have the place Title
// and Title or Body.
func (p *namesProject) add(id int64, title, body, key string) (inTitle, inTitleBody int) {
	found := names.Of(title, body, key)
	m := memNames{}
	local := int32(len(p.mems))
	keys := make([]string, 0, len(found))
	for n := range found {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	for _, n := range keys {
		f := found[n]
		if f.Places&names.Title != 0 {
			inTitle++
		}
		if f.Places&(names.Title|names.Body) != 0 {
			inTitleBody++
		}
		nid, ok := p.ids[n]
		if !ok {
			nid = int32(len(p.infos))
			p.ids[n] = nid
			p.infos = append(p.infos, nameInfo{name: n, kind: f.Kind})
		}
		p.infos[nid].holders = append(p.infos[nid].holders, holder{local, f.Places})
		m.names = append(m.names, nid)
		m.place = append(m.place, f.Places)
	}
	p.mems = append(p.mems, m)
	p.memIDs = append(p.memIDs, id)
	p.noName = append(p.noName, inTitleBody == 0 && key == "")
	return
}

// Names counts the names the active memories of a project hold, and the pairs
// of memories each candidate link rule gives. It reads only and never calls the
// embedder.
func (s *Service) Names(ctx context.Context, in NamesInput) (NamesReport, error) {
	var r NamesReport
	if err := s.db.SQL().QueryRowContext(ctx,
		`select count(*) from memories where status = 'active' and type = 'session_summary' and (? = '' or project = ?)`,
		in.Project, in.Project).Scan(&r.SessionSummaries); err != nil {
		return r, err
	}
	rows, err := s.db.SQL().QueryContext(ctx,
		`select id, project, type, title, body, coalesce(topic_key, '') from memories
		 where status = 'active' and type <> 'session_summary' and (? = '' or project = ?)
		 order by project, id`, in.Project, in.Project)
	if err != nil {
		return r, err
	}
	defer rows.Close()

	r.Shares = make([]NamesShare, len(NamesSharePercents))
	for i, p := range NamesSharePercents {
		r.Shares[i].Percent = p
	}
	types := map[string]*NamesType{}
	kinds := map[names.Kind]int{}
	var perTitle, perTitleBody []int
	var decDegrees []int
	var degrees [3][7][]int // per share, per rule: the degree of every counted memory
	pairs := [3][7]int{}
	linked := [3][7]int{}

	var cur *namesProject
	var project string
	flush := func() {
		if cur == nil {
			return
		}
		r.Projects++
		cur.finish(&r, kinds, &degrees, &pairs, &linked)
		d := cur.decide()
		r.Decided.Pairs += d.pairs
		r.Decided.Groups += len(d.groups)
		for _, g := range d.groups {
			r.Decided.GroupMemories += len(g.Members)
			if len(g.Members) > r.Decided.Largest {
				r.Decided.Largest = len(g.Members)
			}
		}
		for _, x := range d.degree {
			if x > 0 {
				r.Decided.Memories++
			}
		}
		decDegrees = append(decDegrees, d.degree...)
		cur = nil
	}
	for rows.Next() {
		var id int64
		var p, typ, title, body, key string
		if err := rows.Scan(&id, &p, &typ, &title, &body, &key); err != nil {
			return r, err
		}
		if cur == nil || p != project {
			flush()
			cur, project = newNamesProject(), p
		}
		r.Memories++
		ty := types[typ]
		if ty == nil {
			ty = &NamesType{Type: typ}
			types[typ] = ty
		}
		ty.Memories++
		inTitle, inTitleBody := cur.add(id, title, body, key)
		if inTitle > 0 {
			ty.WithTitleName++
			r.WithNameTitle++
		}
		if inTitleBody > 0 {
			r.WithNameTitleBody++
		}
		if key != "" {
			r.WithTopicKey++
		}
		if inTitleBody == 0 && key == "" {
			r.WithNeither++
		}
		perTitle = append(perTitle, inTitle)
		perTitleBody = append(perTitleBody, inTitleBody)
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	flush()
	if r.Memories == 0 {
		return NamesReport{Projects: 0, SessionSummaries: r.SessionSummaries}, nil
	}

	for _, t := range types {
		r.ByType = append(r.ByType, *t)
	}
	sort.Slice(r.ByType, func(i, j int) bool {
		a, b := r.ByType[i], r.ByType[j]
		if a.Memories != b.Memories {
			return a.Memories > b.Memories
		}
		return a.Type < b.Type
	})
	for k, n := range kinds {
		r.ByKind = append(r.ByKind, NamesKind{Kind: string(k), Names: n})
	}
	sort.Slice(r.ByKind, func(i, j int) bool {
		a, b := r.ByKind[i], r.ByKind[j]
		if a.Names != b.Names {
			return a.Names > b.Names
		}
		return a.Kind < b.Kind
	})
	r.Decided.Median = lowerMedian(decDegrees)
	r.MedianTitle = lowerMedian(perTitle)
	r.MedianTitleBody = lowerMedian(perTitleBody)
	for i := range r.Shares {
		for j := range r.Shares[i].Rules {
			r.Shares[i].Rules[j] = NamesRule{Pairs: pairs[i][j] / 2, Memories: linked[i][j], Median: lowerMedian(degrees[i][j])}
		}
	}
	return r, nil
}

func lowerMedian(v []int) int {
	if len(v) == 0 {
		return 0
	}
	s := append([]int(nil), v...)
	sort.Ints(s)
	return s[len(s)/2]
}

// finish adds one project's counts to the report.
func (p *namesProject) finish(r *NamesReport, kinds map[names.Kind]int, degrees *[3][7][]int, pairs, linked *[3][7]int) {
	n := len(p.mems)
	shared := make([]bool, n)
	for _, in := range p.infos {
		r.Names++
		kinds[in.kind]++
		var places names.Place
		for _, h := range in.holders {
			places |= h.places
		}
		if places&names.Title != 0 {
			r.ByPlace.Title++
		}
		if places&names.Body != 0 {
			r.ByPlace.Body++
		}
		if places&names.TopicKey != 0 {
			r.ByPlace.TopicKey++
		}
		c := len(in.holders)
		switch {
		case c == 1:
			r.Holding[0]++
		case c <= 3:
			r.Holding[1]++
		case c <= 9:
			r.Holding[2]++
		case c <= 29:
			r.Holding[3]++
		default:
			r.Holding[4]++
		}
		if c >= 2 {
			r.SharedNames++
			for _, h := range in.holders {
				shared[h.mem] = true
			}
		}
	}
	for _, s := range shared {
		if s {
			r.SharedMemories++
		}
	}

	// Shared names with each neighbour, counted in arrays over the project's
	// memories (faster than a map) and reset through the list of those touched.
	count := make([]int32, n)
	flag := make([]uint8, n) // 1: a name in both titles, 2: the topic key's name in both
	var touched []int32
	for si, pct := range NamesSharePercents {
		keep := make([]bool, len(p.infos))
		for id, in := range p.infos {
			c := len(in.holders)
			keep[id] = c <= 3 || c*100 <= pct*n
		}
		var deg [7][]int
		for j := range deg {
			deg[j] = make([]int, n)
		}
		for i, m := range p.mems {
			touched = touched[:0]
			for k, id := range m.names {
				if !keep[id] {
					continue
				}
				for _, h := range p.infos[id].holders {
					if int(h.mem) == i {
						continue
					}
					if count[h.mem] == 0 && flag[h.mem] == 0 {
						touched = append(touched, h.mem)
					}
					// The topic key's name is the rule of its own, not one of the shared names (topic-index-11).
					if m.place[k]&(names.Title|names.Body) != 0 && h.places&(names.Title|names.Body) != 0 {
						count[h.mem]++
					}
					if m.place[k]&names.Title != 0 && h.places&names.Title != 0 {
						flag[h.mem] |= 1
					}
					if m.place[k]&names.TopicKey != 0 && h.places&names.TopicKey != 0 {
						flag[h.mem] |= 2
					}
				}
			}
			for _, j := range touched {
				c, f := int(count[j]), flag[j]
				count[j], flag[j] = 0, 0
				if f&1 != 0 {
					deg[0][i]++
				}
				for x, min := range NamesRuleMinimums {
					if c >= min {
						deg[1+x][i]++
					}
				}
				if f&2 != 0 {
					deg[6][i]++
				}
			}
		}
		for j := range deg {
			for _, d := range deg[j] {
				pairs[si][j] += d
				if d > 0 {
					linked[si][j]++
				}
			}
			degrees[si][j] = append(degrees[si][j], deg[j]...)
		}
	}
}
