// Package memory implements the episodic memory operations on top of store.
package memory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/redaction"
	"github.com/labdrian-ai/memorycard/internal/store"
)

const (
	// SoftTargetBytes is the body size above which Save warns.
	SoftTargetBytes = 16 * 1024
	// HardCapBytes is the largest body stored in one memory. Save splits bigger
	// ones into parts; Update rejects them. Nothing is ever truncated. Raised
	// from 16 KB once Engram's dual write, the reason for the old cap, ended:
	// chunked embeddings cover the whole body, so a feature document of a few
	// tens of KB stays one memory and one mem_get.
	HardCapBytes = 64 * 1024
	// MaxVersions is how many prior versions of a topic_key memory are kept.
	MaxVersions = 5

	maxTopicKeyBytes = 120
	redactionMarker  = redaction.Marker
)

// Actions reported by Save.
const (
	ActionCreated   = "created"
	ActionUpdated   = "updated"
	ActionUnchanged = "unchanged"
	ActionDuplicate = "duplicate"
	// ActionNearDuplicate is a save skipped by SkipNearDuplicate: the result's
	// ID and Hint name the memory that already says it.
	ActionNearDuplicate = "near-duplicate"
)

var (
	ErrEmpty           = errors.New("title and body must not be empty")
	ErrNoProject       = errors.New("project is required")
	ErrBadScope        = errors.New("scope must be project, personal or global")
	ErrTooLarge        = errors.New("body exceeds the hard size cap")
	ErrSupersedeTarget = errors.New("supersedes must name an existing memory of the same project")
	// ErrGoBackTarget: the save repeats superseded content and supersedes is not
	// the memory that replaced it, which would stay active beside it.
	ErrGoBackTarget  = errors.New("supersedes must name the memory that replaced this content")
	ErrArchivedLater = errors.New("the memory this save would restore was archived after it")
)

// Service runs memory operations against a store.
type Service struct {
	db         *store.DB
	now        func() time.Time
	embedder   embed.Embedder // optional; nil means text-only
	hybrid     bool           // fuse dense and lexical rankings when searching
	embedErr   error          // why there is no embedder when its configuration is invalid
	sendStored bool           // held memories may be embedded: see held.go
	stored     string         // the memories of SendStored, a JSON object of id to version
}

// New returns a Service over db.
func New(db *store.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// SaveInput describes a memory to save.
type SaveInput struct {
	Project    string
	Scope      string // project (default), personal or global
	Type       string // defaults to "manual"
	Title      string
	Body       string
	TopicKey   string
	Supersedes int64 // id of a memory this one replaces
	// DeferEmbed skips embedding on save: no vector, duplicate hint or
	// neighbours yet. The caller finishes later with FinishDeferred, one
	// embed batch for many saves that also sets their hints; until then the
	// memory is pending like any other.
	DeferEmbed bool

	// KeepExisting makes a save under a topic key that already names a memory
	// with other content a no-op (ActionUnchanged) instead of an update: the
	// memory there, edited since or not, keeps its text. capture sets it, so
	// capturing a learning again never overwrites an edit made to it.
	KeepExisting bool

	// KeepHeld stores the text without the mark of a hosted embedder, so the
	// memory is held (held.go) whatever is configured. It is for a new version
	// of a memory that is held already.
	KeepHeld bool

	// SkipNearDuplicate makes a save that would create a memory a no-op
	// (ActionNearDuplicate) when an active memory of the project already says
	// it (see repeated). It needs the vectors of EmbedInputs; without them it
	// has no effect. capture sets it.
	SkipNearDuplicate bool

	// vecs is set by EmbedInputs: chunk 0, then the others. A pointer keeps
	// SaveInput comparable.
	vecs *[][]float32
}

// SaveResult reports what Save did.
type SaveResult struct {
	ID         int64
	Action     string
	Warnings   []string
	Hint       *Hint   // set when a similar memory already exists; never blocks the write
	Neighbours []Hint  // closest active memories of the same project and type, closest first
	Parts      []int64 // ids of every part, in order, when the body was split
	ReplacedBy int64   // with ActionDuplicate, what replaced the superseded memory this save repeats
	// ReplacementGone is set when the memory of ReplacedBy is not active either.
	ReplacementGone bool
	// Whole holds the ids of a document in parts that were superseded, archived or
	// restored together (WholeDone says which), when they were more than the memory
	// named.
	Whole     []int64
	WholeDone string
}

// Save stores a memory following the write rules: redaction, size caps,
// exact-duplicate suppression, topic_key upsert with version snapshots and
// optional supersession. A body over HardCapBytes is stored as parts, the way
// the importer splits records; the result describes part 1.
func (s *Service) Save(ctx context.Context, in SaveInput) (SaveResult, error) {
	in, err := normalizeFields(in)
	if err != nil {
		return SaveResult{}, err
	}
	pieces := splitInput(in, contentParts(in.Body))
	var res SaveResult
	switch {
	case len(pieces) > 1:
		res.Warnings = append(res.Warnings, fmt.Sprintf("body is %d bytes; saved as %d parts of at most %d bytes",
			len(in.Body), len(pieces), chunkTargetBytes))
	case len(in.Body) > SoftTargetBytes:
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("body is %d bytes; consider splitting it (target <= %d)", len(in.Body), SoftTargetBytes))
	}
	stamp := s.now().UTC().Format(time.RFC3339Nano)

	tx, err := s.db.SQL().BeginTx(ctx, nil)
	if err != nil {
		return SaveResult{}, err
	}
	defer tx.Rollback()

	var old []int64 // what this save supersedes: the target and the rest of its document
	var oldWhy string
	place := map[int64]int{} // the part number of each of old, when the new version has as many parts
	if in.Supersedes != 0 {
		var project string
		err := tx.QueryRowContext(ctx, `select project from memories where id = ?`, in.Supersedes).Scan(&project)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && project != in.Project) {
			return SaveResult{}, ErrSupersedeTarget
		}
		if err != nil {
			return SaveResult{}, err
		}
		// Before anything is written: the save may retitle a part, or leave it over.
		if old, oldWhy, err = whole(ctx, tx, in.Supersedes, "active"); err != nil {
			return SaveResult{}, err
		}
		parts, _, err := document(ctx, tx, in.Supersedes)
		if err != nil {
			return SaveResult{}, err
		}
		for _, p := range parts {
			if p.n == len(pieces) {
				place[p.id] = p.i
			}
		}
	}

	oldParts := 0
	if in.TopicKey != "" {
		if oldParts, err = savedPartCount(ctx, tx, in); err != nil {
			return SaveResult{}, err
		}
	}
	ids := make([]int64, len(pieces))
	actions := make([]string, len(pieces))
	fresh := false     // a piece holds text not stored before
	var outdated []int // the pieces that repeat a superseded memory
	var back []int64   // the superseded memories stored again
	for i, p := range pieces {
		var restored bool
		var repeats int64
		if ids[i], actions[i], restored, repeats, err = s.write(ctx, tx, p, contentHash(p.Title, p.Body), stamp); err != nil {
			var near *nearDuplicate
			if errors.As(err, &near) {
				return SaveResult{ID: near.match.ID, Action: ActionNearDuplicate, Hint: &near.match}, nil
			}
			return SaveResult{}, err
		}
		switch {
		case repeats == 0:
			fresh = fresh || actions[i] == ActionCreated || actions[i] == ActionUpdated
		case in.Supersedes == 0:
			outdated = append(outdated, i)
		default:
			back = append(back, repeats)
		}
		if restored {
			actions[i] = ActionUpdated
		}
		// A later part archived when the document shrank is restored silently:
		// that archiving was the store's own, not the user's.
		if restored && i == 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("restored #%d from the archive", ids[i]))
		}
		if in.Supersedes == ids[i] {
			return SaveResult{}, ErrSupersedeTarget
		}
	}
	if len(back) > 0 && !fresh {
		if err := checkGoBack(ctx, tx, back, ids, old); err != nil {
			return SaveResult{}, err
		}
	}
	if len(outdated) > 0 && !fresh {
		// Nothing is committed, not even a part restored above.
		res := SaveResult{ID: ids[0], Action: ActionDuplicate}
		if len(pieces) > 1 {
			res.Parts = ids
		}
		if res.ReplacedBy, err = replacement(ctx, tx, ids[outdated[0]]); err != nil || res.ReplacedBy == 0 {
			return res, err
		}
		active, err := isActive(ctx, tx, res.ReplacedBy)
		res.ReplacementGone = !active
		return res, err
	}
	// The body as a whole is new, so the parts it shares with a superseded one
	// are stored too: without them it would have holes.
	for _, i := range outdated {
		p := pieces[i]
		if ids[i], err = s.create(ctx, tx, p, contentHash(p.Title, p.Body), stamp); err != nil {
			return SaveResult{}, err
		}
		actions[i] = ActionCreated
	}
	// Parts the previous version had beyond the new count are left over. The
	// importer may have moved a part to "<key>/part-i~<n>" and given
	// "<key>/part-i" to another memory, which must stay untouched. So a memory
	// on either key is the document's part only when its title, now or in its
	// version history (a title edited with mem_update), says "(part i/...)".
	for i := len(pieces) + 1; i <= oldParts; i++ {
		key := partKey(in.TopicKey, i)
		if _, err := tx.ExecContext(ctx,
			`update memories set status='archived', updated_at=?
			 where project=? and scope=? and status='active'
			   and (topic_key=? or (substr(topic_key, 1, length(?)+1) = ? || '~'
			        and substr(topic_key, length(?)+2) glob '[0-9]*' and substr(topic_key, length(?)+2) not glob '*[^0-9]*'))
			   and (title like ? or exists (select 1 from memory_versions v
			        where v.memory_id = memories.id and v.title like ?))`,
			stamp, in.Project, in.Scope, key, key, key, key, key,
			fmt.Sprintf("%% (part %d/%d)", i, oldParts), fmt.Sprintf("%% (part %d/%%)", i)); err != nil {
			return SaveResult{}, err
		}
	}
	if in.Supersedes != 0 {
		// KeepExisting can land on a memory that stays archived. The target then
		// stays as it is: with both out of search, neither would be found.
		active, err := isActive(ctx, tx, ids[0])
		if err != nil {
			return SaveResult{}, err
		}
		if !active {
			res.Warnings = append(res.Warnings, fmt.Sprintf("#%d was not superseded: #%d is not active", in.Supersedes, ids[0]))
		} else {
			// A part the new version shares with the old one belongs to both.
			old = slices.DeleteFunc(old, func(id int64) bool { return slices.Contains(ids, id) })
			for _, id := range old {
				// Part for part, so document can join a version to the parts it kept.
				by := ids[0]
				if i := place[id]; i > 0 {
					by = ids[i-1]
				}
				if _, err := tx.ExecContext(ctx,
					`update memories set status='superseded', superseded_by=?, updated_at=? where id=?`,
					by, stamp, id); err != nil {
					return SaveResult{}, err
				}
			}
			res.whole("superseded", in.Supersedes, old, oldWhy)
		}
	}
	if err := tx.Commit(); err != nil {
		return SaveResult{}, err
	}
	res.ID, res.Action = ids[0], overallAction(actions)
	if len(pieces) > 1 {
		res.Parts = ids
	}
	if in.DeferEmbed {
		// Stored now, so the next save of a batch compares against this one.
		if in.vecs != nil && res.Action == ActionCreated {
			if err := s.putVectors(ctx, res.ID, in.Title, in.Body, (*in.vecs)[0], (*in.vecs)[1:]); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("embedding pending: %v", err))
			}
		}
		return res, nil
	}
	for i, p := range pieces {
		if i == 0 {
			s.afterWrite(ctx, ids[i], p.Project, p.Title, p.Body, actions[i], &res)
			continue
		}
		// Only part 1 may report a similar memory; later parts would find part 1.
		var r SaveResult
		s.afterWrite(ctx, ids[i], p.Project, p.Title, p.Body, actions[i], &r)
		res.Warnings = append(res.Warnings, r.Warnings...)
	}
	if res.Action == ActionCreated || res.Action == ActionUpdated {
		s.warnPending(&res)
	}
	s.neighbours(ctx, in, ids, &res)
	return res, nil
}

// splitInput returns one input per body part. With several parts, each title
// gets "(part i/N)" and parts after the first get the topic key <key>/part-i.
func splitInput(in SaveInput, bodies []string) []SaveInput {
	if len(bodies) == 1 {
		return []SaveInput{in}
	}
	out := make([]SaveInput, len(bodies))
	for i, b := range bodies {
		p := in
		p.Title = fmt.Sprintf("%s (part %d/%d)", in.Title, i+1, len(bodies))
		p.Body = b
		if i > 0 && in.TopicKey != "" {
			p.TopicKey = partKey(in.TopicKey, i+1)
		}
		out[i] = p
	}
	return out
}

func partKey(key string, i int) string { return fmt.Sprintf("%s/part-%d", key, i) }

var partOneTitle = regexp.MustCompile(`\(part 1/(\d+)\)$`)

// savedPartCount returns how many parts the live memory holding in's topic key
// was split into: N when its title ends in "(part 1/N)", otherwise 1 (0 when
// there is none). Only those parts can be left over, so keys that merely look
// like parts are never touched.
func savedPartCount(ctx context.Context, tx *sql.Tx, in SaveInput) (int, error) {
	var title string
	err := tx.QueryRowContext(ctx,
		`select title from memories where project=? and scope=? and topic_key=? and status != 'superseded'`,
		in.Project, in.Scope, in.TopicKey).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	m := partOneTitle.FindStringSubmatch(title)
	if m == nil {
		return 1, nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 1, nil
	}
	return n, nil
}

// overallAction sums up the parts' actions: unchanged or duplicate only when
// every part was, created when part 1 is new, updated otherwise.
func overallAction(actions []string) string {
	for _, a := range actions[1:] {
		if a != actions[0] {
			if actions[0] == ActionCreated {
				return ActionCreated
			}
			return ActionUpdated
		}
	}
	return actions[0]
}

// write stores one piece. A save that lands on an archived memory, by topic
// key or by identical content, restores it: the save is the newer word on that
// memory. restored reports it, with ActionUnchanged when the text was the same.
// old is the superseded memory that holds the same content, when no other copy
// decides: a duplicate, which only a save that names Supersedes stores again.
func (s *Service) write(ctx context.Context, tx *sql.Tx, in SaveInput, hash, stamp string) (id int64, action string, restored bool, old int64, err error) {
	if in.TopicKey != "" {
		var oldHash, oldTitle, oldBody, status, updated string
		err := tx.QueryRowContext(ctx,
			`select id, content_hash, title, body, status, updated_at from memories
			 where project=? and scope=? and topic_key=? and status != 'superseded'
			 order by id desc limit 1`,
			in.Project, in.Scope, in.TopicKey).Scan(&id, &oldHash, &oldTitle, &oldBody, &status, &updated)
		switch {
		case err == nil:
			if in.KeepExisting && oldHash != hash {
				return id, ActionUnchanged, false, 0, nil
			}
			if status == "archived" {
				if err := restore(ctx, tx, id, updated, stamp); err != nil {
					return 0, "", false, 0, err
				}
				restored = true
			}
			if oldHash == hash && (in.KeepExisting || sameText(oldTitle, oldBody, in.Title, in.Body)) {
				return id, ActionUnchanged, restored, 0, nil
			}
			return id, ActionUpdated, restored, 0, s.update(ctx, tx, id, oldTitle, oldBody, in, hash, stamp)
		case !errors.Is(err, sql.ErrNoRows):
			return 0, "", false, 0, err
		}
	}

	// Identical content: an active memory makes this a duplicate. Without one the
	// newest copy decides. A superseded one makes it a duplicate too, unless the
	// save names what it supersedes: then it goes back to that content, in a
	// memory of its own. An archived one is restored only when it is the same
	// memory (same scope and topic key); an archived memory of another key is
	// left alone and this save creates its own.
	rows, err := tx.QueryContext(ctx,
		`select id, status, updated_at, scope, coalesce(topic_key, '') from memories
		 where project=? and content_hash=?
		 order by status != 'active', iif(status = 'active', id, -id)`,
		in.Project, hash)
	if err != nil {
		return 0, "", false, 0, err
	}
	defer rows.Close()
	var same int64
	var sameUpdated string
	for rows.Next() {
		var dup int64
		var status, updated, scope, topic string
		if err := rows.Scan(&dup, &status, &updated, &scope, &topic); err != nil {
			return 0, "", false, 0, err
		}
		switch {
		case status == "active":
			return dup, ActionDuplicate, false, 0, nil
		case status == "superseded":
			if same == 0 && old == 0 {
				old = dup
			}
		case same == 0 && scope == in.Scope && topic == in.TopicKey:
			same, sameUpdated = dup, updated
		}
	}
	if err := rows.Err(); err != nil {
		return 0, "", false, 0, err
	}
	if old != 0 && in.Supersedes == 0 {
		return old, ActionDuplicate, false, old, nil
	}
	if same != 0 {
		return same, ActionUnchanged, true, old, restore(ctx, tx, same, sameUpdated, stamp)
	}

	// A memory often looks like the one it replaces, so naming one skips the gate.
	if in.SkipNearDuplicate && in.vecs != nil && in.Supersedes == 0 {
		match, err := s.repeated(ctx, tx, in)
		if err != nil {
			return 0, "", false, 0, err
		}
		if match != nil {
			return 0, "", false, 0, &nearDuplicate{*match}
		}
	}

	id, err = s.create(ctx, tx, in, hash, stamp)
	return id, ActionCreated, false, old, err
}

// create inserts one piece as a new memory.
func (s *Service) create(ctx context.Context, tx *sql.Tx, in SaveInput, hash, stamp string) (int64, error) {
	var topic any
	if in.TopicKey != "" {
		topic = in.TopicKey
	}
	r, err := tx.ExecContext(ctx,
		`insert into memories(project, scope, type, title, body, topic_key, content_hash, created_at, updated_at)
		 values (?,?,?,?,?,?,?,?,?)`,
		in.Project, in.Scope, in.Type, in.Title, in.Body, topic, hash, stamp, stamp)
	if err != nil {
		return 0, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, err
	}
	// The mark goes in the transaction of the text: a hosted embedder may send
	// what it marks, and a failed save leaves neither.
	return id, s.markSaved(ctx, tx, id, in)
}

// replacement returns the memory that holds in place of superseded memory id:
// the end of its chain of replacements, or its own replacement when the chain
// is a circle, as two memories that superseded each other left in older stores.
// It is 0 when no replacement is recorded.
func replacement(ctx context.Context, tx *sql.Tx, id int64) (int64, error) {
	var by int64
	err := tx.QueryRowContext(ctx,
		`with recursive chain(id, by) as (
		   select id, superseded_by from memories where id = ?
		   union
		   select m.id, m.superseded_by from chain c join memories m on m.id = c.by
		 )
		 select coalesce((select id from chain where by is null and id != ?),
		                 (select superseded_by from memories where id = ?), 0)`, id, id, id).Scan(&by)
	return by, err
}

func isActive(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var yes bool
	err := tx.QueryRowContext(ctx, `select exists (select 1 from memories where id = ? and status = 'active')`, id).Scan(&yes)
	return yes, err
}

// checkGoBack rejects a save that stores the superseded memories back again but
// names targets other than what replaced them: that one would stay active
// beside the content it replaced. targets are the memories the save supersedes,
// a whole document when it is one. The parts of a body may have been replaced by
// different memories; naming one of them is enough. saved are the memories this
// save wrote: one of them holds the content, so it is not beside it.
func checkGoBack(ctx context.Context, tx *sql.Tx, back, saved, targets []int64) error {
	var holds int64
	for _, id := range back {
		by, err := replacement(ctx, tx, id)
		if err != nil {
			return err
		}
		if slices.Contains(targets, by) {
			return nil
		}
		active, err := isActive(ctx, tx, by)
		if err != nil {
			return err
		}
		if active && holds == 0 && !slices.Contains(saved, by) {
			holds = by
		}
	}
	if holds == 0 {
		return nil
	}
	return fmt.Errorf("%w: pass supersedes=%d", ErrGoBackTarget, holds)
}

// restore reactivates archived memory id for a save stamped stamp, only when
// the save is newer than the archiving recorded in archivedAt (RFC 3339 with
// nanoseconds). Otherwise the save fails: writing into a memory that stays
// archived would lose it silently.
func restore(ctx context.Context, tx *sql.Tx, id int64, archivedAt, stamp string) error {
	at, err := time.Parse(time.RFC3339Nano, archivedAt)
	if err != nil {
		return fmt.Errorf("memory #%d: archive time %q: %w", id, archivedAt, err)
	}
	now, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return err
	}
	if !now.After(at) {
		return fmt.Errorf("%w: #%d was archived at %s; restore it with mem_update archive=false first",
			ErrArchivedLater, id, archivedAt)
	}
	_, err = tx.ExecContext(ctx, `update memories set status='active', updated_at=? where id=?`, stamp, id)
	return err
}

func (s *Service) update(ctx context.Context, tx *sql.Tx, id int64, oldTitle, oldBody string, in SaveInput, hash, stamp string) error {
	var next int
	if err := tx.QueryRowContext(ctx,
		`select coalesce(max(version), 0) + 1 from memory_versions where memory_id=?`, id).Scan(&next); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`insert into memory_versions(memory_id, version, title, body, saved_at) values (?,?,?,?,?)`,
		id, next, oldTitle, oldBody, stamp); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`delete from memory_versions where memory_id=? and version <= ?`, id, next-MaxVersions); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`update memories set type=?, title=?, body=?, content_hash=?, updated_at=? where id=?`,
		in.Type, in.Title, in.Body, hash, stamp, id); err != nil {
		return err
	}
	// The stored vector describes the old text. Drop it with the edit, so a
	// failed re-embed leaves the memory pending for EmbedPending instead of
	// searchable by a stale vector.
	if _, err := tx.ExecContext(ctx, `delete from vectors where memory_id=?`, id); err != nil {
		return err
	}
	// The edited text is the one written under this configuration.
	return s.markSaved(ctx, tx, id, in)
}

// normalize validates and cleans in for a single memory, size cap included.
func normalize(in SaveInput) (SaveInput, error) {
	in, err := normalizeFields(in)
	if err != nil {
		return in, err
	}
	if len(in.Body) > HardCapBytes {
		return in, fmt.Errorf("%w: body is %d bytes, cap is %d; split it into smaller memories", ErrTooLarge, len(in.Body), HardCapBytes)
	}
	return in, nil
}

// normalizeFields is normalize without the size cap.
func normalizeFields(in SaveInput) (SaveInput, error) {
	in.Project = strings.TrimSpace(in.Project)
	if in.Project == "" {
		return in, ErrNoProject
	}
	switch in.Scope = strings.TrimSpace(in.Scope); in.Scope {
	case "":
		in.Scope = "project"
	case "project", "personal", "global":
	default:
		return in, ErrBadScope
	}
	if in.Type = strings.TrimSpace(in.Type); in.Type == "" {
		in.Type = "manual"
	}
	in.Title = redact(strings.TrimSpace(in.Title))
	in.Body = redact(strings.TrimSpace(in.Body))
	if strings.TrimSpace(strings.ReplaceAll(in.Title, redactionMarker, "")) == "" ||
		strings.TrimSpace(strings.ReplaceAll(in.Body, redactionMarker, "")) == "" {
		return in, ErrEmpty
	}
	in.TopicKey = topicKey(in.TopicKey)
	return in, nil
}

func redact(s string) string { return redaction.Private(s) }

func topicKey(k string) string {
	k = strings.ToLower(strings.Join(strings.Fields(k), "-"))
	for len(k) > maxTopicKeyBytes {
		_, size := utf8.DecodeLastRuneInString(k)
		k = k[:len(k)-size]
	}
	return k
}

// ContentHash is the hash the store deduplicates by: title and body, lowercased, white space collapsed.
// Callers that derive a key from content use it, so the key and the duplicate check agree.
func ContentHash(title, body string) string { return contentHash(title, body) }

// sameText reports whether an edit of a memory changes nothing. The content hash
// is too coarse for that: it would drop a correction of case or spacing. Only
// white space at the end of a line does not count.
func sameText(oldTitle, oldBody, title, body string) bool {
	return oldTitle == title && trimLines(oldBody) == trimLines(body)
}

var lineEnd = regexp.MustCompile(`[ \t\r]+(\n|$)`)

func trimLines(s string) string { return lineEnd.ReplaceAllString(s, "$1") }

func contentHash(title, body string) string {
	norm := strings.ToLower(strings.Join(strings.Fields(title+"\n"+body), " "))
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}
