package memory

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// partOf is one memory seen as a part of a document stored in parts. A title
// edited with mem_update may have lost its "(part i/N)"; then the version
// history tells which part it was.
type partOf struct {
	id         int64
	status     string
	replacedBy int64
	created    string
	key        string // the document's topic key, "" without one
	i, n       int
	titles     []string // the document's titles, now and in the history
}

var (
	partKeyEnd = regexp.MustCompile(`^(.+)/part-(\d+)(?:~\d+)?$`)
	movedKey   = regexp.MustCompile(`~\d+$`)
)

// documentKey is the topic key of the document that holds key as part i. The
// importer may have moved any of them to "<key>~<n>".
func documentKey(key string, i int) string {
	if m := partKeyEnd.FindStringSubmatch(key); m != nil && i > 1 && m[2] == strconv.Itoa(i) {
		key = m[1]
	}
	return movedKey.ReplaceAllString(key, "")
}

// document finds the memories stored as one document with memory id: the same
// project and scope, a title that is the same but for its part number, now or in
// the version history, and linked as joined says. It returns them by part
// number, nil when id is not a part of a document. When it cannot tell, because
// a part is missing or two memories claim one, it returns only id and says why.
// A superseded memory stands for its part only when no other does: its key and
// title are free for a new version.
func document(ctx context.Context, tx *sql.Tx, id int64) (parts []partOf, why string, err error) {
	all, err := partsLike(ctx, tx, id)
	if err != nil {
		return nil, "", err
	}
	k := slices.IndexFunc(all, func(p partOf) bool { return p.id == id })
	if k < 0 {
		return nil, "", nil
	}
	named := all[k]
	all = slices.DeleteFunc(all, func(p partOf) bool {
		return p.n != named.n || !slices.ContainsFunc(p.titles, func(t string) bool { return slices.Contains(named.titles, t) })
	})
	// Everything joined to the named part, directly or through another.
	group := []partOf{named}
	for g := 0; g < len(group); g++ {
		for _, p := range all {
			if joined(group[g], p) && !slices.ContainsFunc(group, func(q partOf) bool { return q.id == p.id }) {
				group = append(group, p)
			}
		}
	}
	byPart := map[int]partOf{named.i: named}
	for _, p := range group[1:] {
		have, taken := byPart[p.i]
		switch {
		case !taken || (have.status == "superseded" && have.id != id):
			byPart[p.i] = p
		case p.status != "superseded":
			return []partOf{named}, fmt.Sprintf("#%d and #%d are both part %d", have.id, p.id, p.i), nil
		}
	}
	for i := 1; i <= named.n; i++ {
		p, ok := byPart[i]
		if !ok {
			return []partOf{named}, fmt.Sprintf("part %d of %d was not found", i, named.n), nil
		}
		parts = append(parts, p)
	}
	return parts, "", nil
}

// joined reports whether two parts of the same title and count belong to one
// document: their topic keys derive from one, or, without a key, they were
// created together, or one replaced the other. The last joins a new version to
// the parts it kept from the old one.
func joined(a, b partOf) bool {
	return (a.key != "" && a.key == b.key) ||
		(a.key == "" && b.key == "" && a.created == b.created) ||
		(a.status == "superseded" && a.replacedBy == b.id) ||
		(b.status == "superseded" && b.replacedBy == a.id)
}

// partsLike lists every memory of the project and scope of id that is a part of
// a document. One whose title says it no more is still a part when the edit that
// dropped it kept the text. When the text changed too, the document became one
// memory, and the parts left over from before are not its own.
func partsLike(ctx context.Context, tx *sql.Tx, id int64) ([]partOf, error) {
	rows, err := tx.QueryContext(ctx,
		`with named as (select project, scope from memories where id = ?),
		 titles as (
		   select m.id, m.status, coalesce(m.superseded_by, 0), m.created_at, coalesce(m.topic_key, ''), m.title as title,
		          1 as kept, 0 as age
		   from memories m join named using (project, scope)
		   union all
		   select m.id, m.status, coalesce(m.superseded_by, 0), m.created_at, coalesce(m.topic_key, ''), v.title,
		          v.body = coalesce((select n.body from memory_versions n
		                             where n.memory_id = v.memory_id and n.version = v.version + 1), m.body),
		          1 + (select max(version) from memory_versions n where n.memory_id = v.memory_id) - v.version
		   from memories m join named using (project, scope) join memory_versions v on v.memory_id = m.id
		 )
		 select * from titles where title like '% (part %/%)' order by id, age`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []partOf
	last, isPart := int64(0), false
	for rows.Next() {
		var p partOf
		var topic, title string
		var kept bool
		var age int
		if err := rows.Scan(&p.id, &p.status, &p.replacedBy, &p.created, &topic, &title, &kept, &age); err != nil {
			return nil, err
		}
		m := partTitle.FindStringSubmatch(title)
		if m == nil {
			continue
		}
		i, errI := strconv.Atoi(m[2])
		n, errN := strconv.Atoi(m[3])
		if errI != nil || errN != nil || i < 1 || i > n || n < 2 {
			continue
		}
		if p.id == last {
			if k := len(all) - 1; isPart && all[k].i == i && all[k].n == n {
				all[k].titles = append(all[k].titles, m[1])
			}
			continue
		}
		last, isPart = p.id, kept
		if !kept {
			continue
		}
		p.i, p.n, p.titles = i, n, []string{m[1]}
		if topic != "" {
			p.key = documentKey(topic, i)
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

// whole says which memories a change of memory id reaches: id, then the other
// parts of its document whose status is from. why is set when only id is
// reached though it is a part.
func whole(ctx context.Context, tx *sql.Tx, id int64, from string) (ids []int64, why string, err error) {
	parts, why, err := document(ctx, tx, id)
	if err != nil {
		return nil, "", err
	}
	for _, p := range parts {
		if p.id == id || p.status == from {
			ids = append(ids, p.id)
		}
	}
	if len(ids) == 0 {
		ids = []int64{id}
	}
	return ids, why, nil
}

// whole records in r that ids changed together, or why only id did.
func (r *SaveResult) whole(done string, id int64, ids []int64, why string) {
	if why != "" {
		r.Warnings = append(r.Warnings, fmt.Sprintf("only #%d was %s: %s", id, done, why))
	}
	if len(ids) > 1 || (len(ids) == 1 && ids[0] != id) {
		r.Whole, r.WholeDone = ids, done
	}
}
