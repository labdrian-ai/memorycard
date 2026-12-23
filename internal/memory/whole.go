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
	id        int64
	status    string
	updated   string
	created   string
	key       string // the document's topic key, "" without one
	i, n      int
	titles    []string // the document's titles, now and in the history
	fromTitle bool     // i and n come from the current title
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
// the version history, and topic keys derived from one. Without a key they were
// also created together. It returns them by part number, nil when id is not a
// part of a document. When it cannot tell, because a part is missing or two
// memories claim one, it returns only id and says why. A superseded memory
// leaves its key and title free, so it stands for its part only when no other
// does.
func document(ctx context.Context, tx *sql.Tx, id int64) (parts []partOf, why string, err error) {
	rows, err := tx.QueryContext(ctx,
		`with named as (select project, scope from memories where id = ?),
		 titles as (
		   select m.id, m.status, m.updated_at, m.created_at, coalesce(m.topic_key, '') as topic, m.title, 0 as old
		   from memories m join named using (project, scope)
		   union all
		   select m.id, m.status, m.updated_at, m.created_at, coalesce(m.topic_key, ''), v.title, 1000000 - v.version
		   from memories m join named using (project, scope) join memory_versions v on v.memory_id = m.id
		 )
		 select id, status, updated_at, created_at, topic, title, old from titles
		 where title like '% (part %/%)' order by id, old`, id)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var all []partOf
	var named *partOf
	for rows.Next() {
		var p partOf
		var topic, title string
		var old int
		if err := rows.Scan(&p.id, &p.status, &p.updated, &p.created, &topic, &title, &old); err != nil {
			return nil, "", err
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
		if k := len(all) - 1; k >= 0 && all[k].id == p.id {
			if all[k].i == i && all[k].n == n {
				all[k].titles = append(all[k].titles, m[1])
			}
			continue
		}
		p.i, p.n, p.fromTitle, p.titles = i, n, old == 0, []string{m[1]}
		if topic != "" {
			p.key = documentKey(topic, i)
		}
		all = append(all, p)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	for k := range all {
		if all[k].id == id {
			named = &all[k]
		}
	}
	if named == nil {
		return nil, "", nil
	}
	byPart := make(map[int]partOf, named.n)
	byPart[named.i] = *named
	for _, p := range all {
		if p.id == id || p.n != named.n || p.key != named.key || (p.key == "" && p.created != named.created) ||
			!slices.ContainsFunc(p.titles, func(t string) bool { return slices.Contains(named.titles, t) }) {
			continue
		}
		have, taken := byPart[p.i]
		switch {
		case !taken || (have.status == "superseded" && have.id != id):
			byPart[p.i] = p
		case p.status != "superseded":
			return []partOf{*named}, fmt.Sprintf("#%d and #%d are both part %d", have.id, p.id, p.i), nil
		}
	}
	for i := 1; i <= named.n; i++ {
		p, ok := byPart[i]
		if !ok {
			return []partOf{*named}, fmt.Sprintf("part %d of %d was not found", i, named.n), nil
		}
		parts = append(parts, p)
	}
	return parts, "", nil
}

// whole says which memories a change of memory id reaches: id, then the other
// parts of its document whose status is from. why is set when only id is
// reached though it is a part.
func whole(ctx context.Context, tx *sql.Tx, id int64, from string) (ids []int64, why string, err error) {
	parts, why, err := document(ctx, tx, id)
	if err != nil {
		return nil, "", err
	}
	var named partOf
	for _, p := range parts {
		if p.id == id {
			named = p
		}
	}
	for _, p := range parts {
		switch {
		case p.id == id:
		case p.status != from:
			continue
		case from == "archived" && !named.fromTitle && p.updated != named.updated:
			// The named memory may be what a document in parts became. The parts
			// it left behind were archived before it was.
			continue
		}
		ids = append(ids, p.id)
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
	if len(ids) > 1 {
		r.Whole, r.WholeDone = ids, done
	}
}
