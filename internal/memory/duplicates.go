package memory

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

// ErrNoEmbedder means the vectors cannot be compared: without an embedder
// nothing says which model's vectors to read.
var ErrNoEmbedder = errors.New("the embedder is off (MEMORYCARD_EMBED=off): its model says which vectors to compare")

// DuplicatesInput selects what Duplicates groups. An empty Project means every
// project. Min is the cosine from which a learning repeats an older one.
type DuplicatesInput struct {
	Project string
	Min     float64
}

// Learning identifies one learning of a duplicate group.
type Learning struct {
	ID        int64
	CreatedAt string
	Title     string
	Pinned    bool // the context digest shows it, so archiving it removes that
}

// Repeat is a learning at least Min similar to the first one of its group.
type Repeat struct {
	Learning
	Score float64
}

// DuplicateGroup is a learning and the newer ones that repeat it.
type DuplicateGroup struct {
	Project string
	First   Learning
	Repeats []Repeat // oldest first
}

// NoThresholdError means Duplicates was given no Min and the model has no
// near-duplicate threshold measured.
type NoThresholdError struct{ Model string }

func (e *NoThresholdError) Error() string {
	return fmt.Sprintf("no near-duplicate threshold is measured for model %s; pass --min C", e.Model)
}

// DuplicatesReport lists the near-duplicate learnings.
type DuplicatesReport struct {
	Groups []DuplicateGroup // most repeats first
	Model  string           // whose vectors were compared
	Min    float64          // the cosine used: the given one, or the model's
	// Learnings counts the active learnings compared; NoVector those left out
	// for lack of a vector of Model, which may hide further repeats.
	Learnings int
	NoVector  int
}

// Duplicates groups the active learnings of a project by the cosine of their
// vectors, the same comparison a save makes: of the title and the first
// EmbedBodyRunes of the body. It reads only. A high cosine does not say the two
// agree: the newer one may correct the older.
//
// Learnings are taken oldest first. One that is at least Min similar to the
// first learning of an earlier group repeats it (the most similar one, when
// there are several); any other starts its own group. So every score is against
// the learning the group is listed under, a chain of small differences never
// joins two unlike learnings, and with every repeat archived no two embedded
// learnings left are Min similar. Learnings of different projects are never
// compared.
func (s *Service) Duplicates(ctx context.Context, in DuplicatesInput) (DuplicatesReport, error) {
	var r DuplicatesReport
	if s.embedder == nil {
		if s.embedErr != nil {
			return r, s.embedErr
		}
		return r, ErrNoEmbedder
	}
	r.Model = s.embedder.Model()
	r.Min = in.Min
	if r.Min <= 0 {
		if r.Min = s.Thresholds().NearDuplicate; r.Min <= 0 {
			return r, &NoThresholdError{Model: r.Model}
		}
	}
	rows, err := s.db.SQL().QueryContext(ctx,
		`select m.id, m.project, m.created_at, m.title, m.pinned, v.vec from memories m
		 left join vectors v on v.memory_id = m.id and v.model = ?
		 where m.type = 'learning' and m.status = 'active' and (? = '' or m.project = ?)
		 order by m.project, m.created_at, m.id`,
		r.Model, in.Project, in.Project)
	if err != nil {
		return r, err
	}
	defer rows.Close()

	type head struct {
		group DuplicateGroup
		vec   []float32
	}
	var heads []head // of the project being read
	flush := func() {
		for _, h := range heads {
			if len(h.group.Repeats) > 0 {
				r.Groups = append(r.Groups, h.group)
			}
		}
		heads = heads[:0]
	}
	var project string
	for rows.Next() {
		var l Learning
		var p string
		var blob []byte
		if err := rows.Scan(&l.ID, &p, &l.CreatedAt, &l.Title, &l.Pinned, &blob); err != nil {
			return r, err
		}
		if p != project {
			flush()
			project = p
		}
		if blob == nil {
			r.NoVector++
			continue
		}
		r.Learnings++
		v := decodeVec(blob)
		best, score := -1, 0.0
		for i, h := range heads {
			if len(h.vec) != len(v) {
				continue
			}
			if d := dot(v, h.vec); d >= r.Min && (best < 0 || d > score) {
				best, score = i, d
			}
		}
		if best < 0 {
			heads = append(heads, head{group: DuplicateGroup{Project: p, First: l}, vec: v})
			continue
		}
		g := &heads[best].group
		g.Repeats = append(g.Repeats, Repeat{Learning: l, Score: score})
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	flush()
	sort.SliceStable(r.Groups, func(i, j int) bool { return len(r.Groups[i].Repeats) > len(r.Groups[j].Repeats) })
	return r, nil
}
