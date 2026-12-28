package memory

import "context"

// UsageInput selects what Usage summarises. An empty Project means every
// project. Since and Until (YYYY-MM-DD, UTC days, both inclusive) bound the
// events read.
type UsageInput struct {
	Project      string
	Since, Until string
}

// ToolCount is how many events the log holds for one tool.
type ToolCount struct {
	Tool   string
	Events int
}

// MemoryUsage is how often one memory was returned by a search or a context
// query, and how often it was opened.
type MemoryUsage struct {
	ID       int64
	Type     string
	Title    string
	Returned int
	Opened   int
}

// Unreturned is an active learning no search or context query returned. The
// last three fields say why that alone is no reason to archive it.
type Unreturned struct {
	ID        int64
	CreatedAt string
	Title     string
	Opened    int  // times it was opened in the period
	Pinned    bool // the context digest shows it whatever the question
	NoVector  bool // no vector of the model, so a search by meaning cannot reach it
}

// Skip is a learning capture did not save as a near-duplicate. The log holds
// the only copy of its text; Text is that copy with credentials redacted.
type Skip struct {
	At    string
	Match int64 // the memory it repeats
	Score float64
	Text  string
}

// UsageReport is the summary of the usage log.
type UsageReport struct {
	// First and Last are the times of the oldest and newest event in the
	// period, of any project; empty when there is none.
	First, Last string
	// Tools counts the events made for the project, by tool.
	Tools []ToolCount
	// Queries counts the chances a memory of the project had to be returned:
	// the searches, and the context calls with a query, made for it or for
	// every project.
	Queries int
	// Memories are those of the project returned or opened, most returned
	// first.
	Memories []MemoryUsage
	// NeverReturned are the active learnings of the project that no search or
	// context query returned in the period, oldest first. Learnings counts the
	// active learnings considered: those created by the end of the period.
	NeverReturned []Unreturned
	Learnings     int
	// Skipped are the learnings capture did not save for the project in the
	// period, newest first.
	Skipped []Skip
}

// eventRefs is one row per memory id named by an event of the period. hit is 1
// for a search result or a context query hit: a context digest line (the first
// digest ids) is shown whether or not anything matched it, so it is not one.
// Its arguments are the period bounds: lo, hi, hi.
const eventRefs = `select j.value as id,
	       e.tool in ('search','context') and j.key >= e.digest as hit,
	       e.tool = 'get' as opened
	  from events e, json_each(e.ids) j
	 where e.at >= ? and (? = '' or e.at < ?)`

// Usage summarises the usage log. It reads only: unlike Get it does not touch
// use_count, and it writes no event.
//
// The events counted per tool are those made for the project. The figures per
// memory are for the project's memories, whichever project asked, so a search
// over every project counts for them too.
func (s *Service) Usage(ctx context.Context, in UsageInput) (UsageReport, error) {
	var r UsageReport
	lo, hi, err := dayRange(SearchInput{Since: in.Since, Until: in.Until})
	if err != nil {
		return r, err
	}
	db := s.db.SQL()
	if err := db.QueryRowContext(ctx,
		`select coalesce(min(at), ''), coalesce(max(at), '') from events
		  where at >= ? and (? = '' or at < ?)`, lo, hi, hi).Scan(&r.First, &r.Last); err != nil {
		return r, err
	}

	rows, err := db.QueryContext(ctx,
		`select tool, count(*) from events
		  where at >= ? and (? = '' or at < ?) and (? = '' or project = ?)
		  group by tool order by tool`, lo, hi, hi, in.Project, in.Project)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var c ToolCount
		if err := rows.Scan(&c.Tool, &c.Events); err != nil {
			return r, err
		}
		r.Tools = append(r.Tools, c)
	}
	if err := rows.Err(); err != nil {
		return r, err
	}

	if err := db.QueryRowContext(ctx,
		`select count(*) from events
		  where at >= ? and (? = '' or at < ?) and (? = '' or project in (?, ''))
		    and (tool = 'search' or (tool = 'context' and query != ''))`,
		lo, hi, hi, in.Project, in.Project).Scan(&r.Queries); err != nil {
		return r, err
	}

	used, err := db.QueryContext(ctx,
		`select m.id, m.type, m.title, sum(r.hit), sum(r.opened)
		   from (`+eventRefs+`) r join memories m on m.id = r.id
		  where ? = '' or m.project = ?
		  group by m.id
		 having sum(r.hit) + sum(r.opened) > 0
		  order by sum(r.hit) desc, sum(r.opened) desc, m.id`, lo, hi, hi, in.Project, in.Project)
	if err != nil {
		return r, err
	}
	defer used.Close()
	for used.Next() {
		var m MemoryUsage
		if err := used.Scan(&m.ID, &m.Type, &m.Title, &m.Returned, &m.Opened); err != nil {
			return r, err
		}
		r.Memories = append(r.Memories, m)
	}
	if err := used.Err(); err != nil {
		return r, err
	}
	opened := make(map[int64]int, len(r.Memories))
	for _, m := range r.Memories {
		opened[m.ID] = m.Opened
	}

	const learnings = `from memories m
		  where m.type = 'learning' and m.status = 'active'
		    and (? = '' or m.project = ?) and (? = '' or m.created_at < ?)`
	if err := db.QueryRowContext(ctx, `select count(*) `+learnings,
		in.Project, in.Project, hi, hi).Scan(&r.Learnings); err != nil {
		return r, err
	}
	// A search by meaning reads only the vectors of the configured model; with
	// the embedder off no model is configured and any vector counts.
	var model string
	if s.embedder != nil {
		model = s.embedder.Model()
	}
	never, err := db.QueryContext(ctx,
		`select m.id, m.created_at, m.title, m.pinned,
		        not exists (select 1 from vectors v
		                     where v.memory_id = m.id and (? = '' or v.model = ?)) `+learnings+`
		    and m.id not in (select id from (`+eventRefs+`) where hit)
		  order by m.created_at, m.id`, model, model, in.Project, in.Project, hi, hi, lo, hi, hi)
	if err != nil {
		return r, err
	}
	defer never.Close()
	for never.Next() {
		var m Unreturned
		if err := never.Scan(&m.ID, &m.CreatedAt, &m.Title, &m.Pinned, &m.NoVector); err != nil {
			return r, err
		}
		m.Opened = opened[m.ID]
		r.NeverReturned = append(r.NeverReturned, m)
	}
	if err := never.Err(); err != nil {
		return r, err
	}

	// By id, the order of writing: the stamps do not sort as text.
	skipped, err := db.QueryContext(ctx,
		`select at, coalesce(json_extract(ids, '$[0]'), 0), coalesce(score, 0), query from events
		  where tool = ? and at >= ? and (? = '' or at < ?) and (? = '' or project = ?)
		  order by id desc`, EventCapture, lo, hi, hi, in.Project, in.Project)
	if err != nil {
		return r, err
	}
	defer skipped.Close()
	for skipped.Next() {
		var k Skip
		if err := skipped.Scan(&k.At, &k.Match, &k.Score, &k.Text); err != nil {
			return r, err
		}
		k.Text = RedactSecrets(k.Text)
		r.Skipped = append(r.Skipped, k)
	}
	return r, skipped.Err()
}
