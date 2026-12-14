package memory

import (
	"context"
	"sort"

	"github.com/labdrian-ai/memorycard/internal/names"
)

// NamesGroup is a set of memories of one project that are all linked to each
// other by the decided link rule.
type NamesGroup struct {
	Members []int64  // memory ids, ascending
	Names   []string // the linking names every member holds, sorted; may be none
}

// ProjectGroups is what the decided link rule gives for one project.
type ProjectGroups struct {
	Project string
	Groups  []NamesGroup // more members first, ties by the lowest member id
	NoName  []int64      // counted memories with no name in the title or the body and no topic key
}

// nameLinks tells whether a name held by held memories of a project of n
// counted memories links them.
func nameLinks(held, n int) bool {
	return held <= 3 || (held*100 <= 3*n && held <= 40)
}

type linkedPair struct {
	i, j  int32 // local indexes, i < j
	title bool  // a name in both titles
	body  int32 // linking names both hold in the title or the body
}

type decision struct {
	pairs  int
	degree []int // per memory, the memories it is linked to
	groups []NamesGroup
}

// decide links the memories of the project and forms its groups.
func (p *namesProject) decide() decision {
	n := len(p.mems)
	d := decision{degree: make([]int, n)}
	keep := make([]bool, len(p.infos))
	for id, in := range p.infos {
		keep[id] = nameLinks(len(in.holders), n)
	}
	const tb = names.Title | names.Body
	count := make([]int32, n)
	flag := make([]uint8, n) // 1: a name in both titles, 2: the topic key's name in both
	var touched []int32
	var pairs []linkedPair
	linked := map[int64]bool{}
	for i, m := range p.mems {
		touched = touched[:0]
		for k, id := range m.names {
			if !keep[id] {
				continue
			}
			for _, h := range p.infos[id].holders {
				if int(h.mem) <= i {
					continue
				}
				if count[h.mem] == 0 && flag[h.mem] == 0 {
					touched = append(touched, h.mem)
				}
				if m.place[k]&tb != 0 && h.places&tb != 0 {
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
			c, f := count[j], flag[j]
			count[j], flag[j] = 0, 0
			if f != 0 || c >= 3 {
				pairs = append(pairs, linkedPair{int32(i), j, f&1 != 0, c})
				linked[int64(i)*int64(n)+int64(j)] = true
				d.degree[i]++
				d.degree[j]++
			}
		}
	}
	d.pairs = len(pairs)
	sort.Slice(pairs, func(a, b int) bool {
		x, y := pairs[a], pairs[b]
		if x.title != y.title {
			return x.title
		}
		if x.body != y.body {
			return x.body > y.body
		}
		if x.i != y.i {
			return x.i < y.i
		}
		return x.j < y.j
	})
	isLinked := func(a, b int32) bool {
		if a > b {
			a, b = b, a
		}
		return linked[int64(a)*int64(n)+int64(b)]
	}
	group := make([]int32, n)
	members := make([][]int32, n)
	for i := range group {
		group[i] = int32(i)
		members[i] = []int32{int32(i)}
	}
	for _, pr := range pairs {
		ga, gb := group[pr.i], group[pr.j]
		if ga == gb {
			continue
		}
		ok := true
		for _, x := range members[ga] {
			for _, y := range members[gb] {
				if !isLinked(x, y) {
					ok = false
					break
				}
			}
			if !ok {
				break
			}
		}
		if !ok {
			continue
		}
		members[ga] = append(members[ga], members[gb]...)
		for _, y := range members[gb] {
			group[y] = ga
		}
		members[gb] = nil
	}
	held := map[int32]int{}
	for _, ms := range members {
		if len(ms) < 2 {
			continue
		}
		sort.Slice(ms, func(a, b int) bool { return ms[a] < ms[b] })
		clear(held)
		for _, m := range ms {
			for _, id := range p.mems[m].names {
				if keep[id] {
					held[id]++
				}
			}
		}
		out := NamesGroup{Members: make([]int64, len(ms))}
		for k, m := range ms {
			out.Members[k] = p.memIDs[m]
		}
		for id, c := range held {
			if c == len(ms) {
				out.Names = append(out.Names, p.infos[id].name)
			}
		}
		sort.Strings(out.Names)
		d.groups = append(d.groups, out)
	}
	sort.Slice(d.groups, func(a, b int) bool {
		x, y := d.groups[a], d.groups[b]
		if len(x.Members) != len(y.Members) {
			return len(x.Members) > len(y.Members)
		}
		return x.Members[0] < y.Members[0]
	})
	return d
}

// Groups returns, for a project (or every project when Project is empty, each
// computed apart), the groups the decided link rule forms and the counted
// memories that hold no name at all. Counted memories are the active ones that
// are not session summaries. It reads only and never calls the embedder.
func (s *Service) Groups(ctx context.Context, in NamesInput) ([]ProjectGroups, error) {
	rows, err := s.db.SQL().QueryContext(ctx,
		`select id, project, title, body, coalesce(topic_key, '') from memories
		 where status = 'active' and type <> 'session_summary' and (? = '' or project = ?)
		 order by project, id`, in.Project, in.Project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectGroups
	var cur *namesProject
	var project string
	flush := func() {
		if cur == nil {
			return
		}
		pg := ProjectGroups{Project: project, Groups: cur.decide().groups}
		for i, none := range cur.noName {
			if none {
				pg.NoName = append(pg.NoName, cur.memIDs[i])
			}
		}
		out = append(out, pg)
		cur = nil
	}
	for rows.Next() {
		var id int64
		var p, title, body, key string
		if err := rows.Scan(&id, &p, &title, &body, &key); err != nil {
			return nil, err
		}
		if cur == nil || p != project {
			flush()
			cur, project = newNamesProject(), p
		}
		cur.add(id, title, body, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return out, nil
}
