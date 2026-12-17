package memory

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// RepeatsInput selects what Repeats reads. An empty Project means every
// project; topics are still each of one project.
type RepeatsInput struct {
	Project string
}

// RepeatQuestion is one question of a topic.
type RepeatQuestion struct {
	ID   int64  // the event id
	Day  string // the UTC day, YYYY-MM-DD
	Text string
}

// RepeatMemory is an active memory the questions of a topic returned.
type RepeatMemory struct {
	ID    int64
	Type  string
	Title string
	Count int // questions that returned it
}

// RepeatTopic is a set of linked questions of one project.
type RepeatTopic struct {
	ID        int64 // the event id of its oldest question
	Project   string
	Questions []RepeatQuestion // oldest first
	Days      int              // distinct UTC days
	// Shared are the words held by more than half of the questions, the most
	// held first, ties alphabetical.
	Shared []string
	// Returned are the active memories the questions returned, most first,
	// ties by id. A context digest line is not a returned memory.
	Returned []RepeatMemory
}

// RepeatsReport lists the question topics, the largest first, ties by id.
type RepeatsReport struct {
	Topics []RepeatTopic
}

const (
	repeatMinShared   = 2
	repeatMinFraction = 0.4
	repeatMinTopic    = 3
	repeatMinDays     = 2
)

var repeatWordRe = regexp.MustCompile(`[a-z0-9]+(?:[-_.][a-z0-9]+)*`)

var repeatStop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the of to in on for and or with how is it its as at by from what when where why
		does do not no so that this which are was be has have had but if than then into only one two can cannot que de la el
		los las en un una y o por para con del al como se es lo si su sus mas pero`) {
		m[w] = true
	}
	return m
}()

// repeatWords is the set of words of a text: lower case, accents folded, a
// final "s" of a word of more than 4 characters dropped, common words of
// English and Spanish left out.
func repeatWords(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range repeatWordRe.FindAllString(foldAccents.Replace(strings.ToLower(text)), -1) {
		if len(w) > 4 && strings.HasSuffix(w, "s") {
			w = w[:len(w)-1]
		}
		if !repeatStop[w] {
			out[w] = true
		}
	}
	return out
}

// repeatLinked says whether two word sets share at least repeatMinShared words
// and repeatMinFraction of the shorter set.
func repeatLinked(a, b map[string]bool) bool {
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	return repeatLinkedCount(n, len(a), len(b))
}

func repeatLinkedCount(shared, na, nb int) bool {
	short := na
	if nb < short {
		short = nb
	}
	return shared >= repeatMinShared && float64(shared) >= repeatMinFraction*float64(short)
}

type repeatQ struct {
	RepeatQuestion
	project string
	words   map[string]bool
	ids     []int64
}

// Repeats finds the question topics: questions of one project joined by the
// words they share, in chains. It reads only and writes no event.
//
// A question is a search event, or a context event with a query, made for a
// project; an event with no project searched every project and is of none.
func (s *Service) Repeats(ctx context.Context, in RepeatsInput) (RepeatsReport, error) {
	var r RepeatsReport
	rows, err := s.db.SQL().QueryContext(ctx,
		`select id, at, project, query, ids, digest from events
		  where (tool = ? or (tool = ? and query != '')) and project != '' and (? = '' or project = ?)
		  order by id`, EventSearch, EventContext, in.Project, in.Project)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	byProject := map[string][]*repeatQ{}
	var projects []string
	for rows.Next() {
		var q repeatQ
		var at, ids string
		var digest int
		if err := rows.Scan(&q.ID, &at, &q.project, &q.Text, &ids, &digest); err != nil {
			return r, err
		}
		if len(at) >= 10 {
			q.Day = at[:10]
		}
		var all []int64
		if err := json.Unmarshal([]byte(ids), &all); err != nil {
			return r, err
		}
		if digest > len(all) {
			digest = len(all)
		}
		q.ids = all[digest:]
		q.words = repeatWords(q.Text)
		if len(q.words) == 0 {
			continue
		}
		if _, ok := byProject[q.project]; !ok {
			projects = append(projects, q.project)
		}
		byProject[q.project] = append(byProject[q.project], &q)
	}
	if err := rows.Err(); err != nil {
		return r, err
	}

	var groups [][]*repeatQ
	for _, p := range projects {
		groups = append(groups, repeatComponents(byProject[p])...)
	}
	wanted := map[int64]bool{}
	for _, g := range groups {
		days := map[string]bool{}
		for _, q := range g {
			days[q.Day] = true
		}
		if len(g) < repeatMinTopic || len(days) < repeatMinDays {
			continue
		}
		t := RepeatTopic{ID: g[0].ID, Project: g[0].project, Days: len(days)}
		held := map[string]int{}
		returned := map[int64]int{}
		for _, q := range g {
			t.Questions = append(t.Questions, q.RepeatQuestion)
			for w := range q.words {
				held[w]++
			}
			seen := map[int64]bool{}
			for _, id := range q.ids {
				if !seen[id] {
					seen[id] = true
					returned[id]++
					wanted[id] = true
				}
			}
		}
		for w, n := range held {
			if 2*n > len(g) {
				t.Shared = append(t.Shared, w)
			}
		}
		sort.Slice(t.Shared, func(i, j int) bool {
			a, b := t.Shared[i], t.Shared[j]
			if held[a] != held[b] {
				return held[a] > held[b]
			}
			return a < b
		})
		for id, n := range returned {
			t.Returned = append(t.Returned, RepeatMemory{ID: id, Count: n})
		}
		r.Topics = append(r.Topics, t)
	}

	if len(wanted) > 0 {
		list := make([]int64, 0, len(wanted))
		for id := range wanted {
			list = append(list, id)
		}
		blob, err := json.Marshal(list)
		if err != nil {
			return r, err
		}
		mr, err := s.db.SQL().QueryContext(ctx,
			`select id, type, title from memories
			  where status = 'active' and id in (select value from json_each(?))`, string(blob))
		if err != nil {
			return r, err
		}
		defer mr.Close()
		info := map[int64][2]string{}
		for mr.Next() {
			var id int64
			var typ, title string
			if err := mr.Scan(&id, &typ, &title); err != nil {
				return r, err
			}
			info[id] = [2]string{typ, title}
		}
		if err := mr.Err(); err != nil {
			return r, err
		}
		for i := range r.Topics {
			t := &r.Topics[i]
			kept := t.Returned[:0]
			for _, m := range t.Returned {
				if v, ok := info[m.ID]; ok {
					m.Type, m.Title = v[0], v[1]
					kept = append(kept, m)
				}
			}
			t.Returned = kept
			sort.Slice(t.Returned, func(a, b int) bool {
				x, y := t.Returned[a], t.Returned[b]
				if x.Count != y.Count {
					return x.Count > y.Count
				}
				return x.ID < y.ID
			})
		}
	}
	sort.Slice(r.Topics, func(i, j int) bool {
		a, b := r.Topics[i], r.Topics[j]
		if len(a.Questions) != len(b.Questions) {
			return len(a.Questions) > len(b.Questions)
		}
		return a.ID < b.ID
	})
	return r, nil
}

// repeatComponents joins the linked questions of one project (already in id
// order) into chains. Each group is in id order.
func repeatComponents(qs []*repeatQ) [][]*repeatQ {
	parent := make([]int, len(qs))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	postings := map[string][]int{}
	for i, q := range qs {
		shared := map[int]int{}
		for w := range q.words {
			for _, j := range postings[w] {
				shared[j]++
			}
			postings[w] = append(postings[w], i)
		}
		for j, n := range shared {
			if repeatLinkedCount(n, len(q.words), len(qs[j].words)) {
				a, b := find(i), find(j)
				if a != b {
					parent[a] = b
				}
			}
		}
	}
	idx := map[int]int{}
	var out [][]*repeatQ
	for i, q := range qs {
		root := find(i)
		k, ok := idx[root]
		if !ok {
			k = len(out)
			idx[root] = k
			out = append(out, nil)
		}
		out[k] = append(out[k], q)
	}
	return out
}
