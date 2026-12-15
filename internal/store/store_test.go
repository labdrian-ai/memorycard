package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenCreatesSchema(t *testing.T) {
	db := openTemp(t)
	for _, name := range []string{"memories", "memory_versions", "vectors", "sessions", "fts"} {
		var n int
		err := db.SQL().QueryRow(`select count(*) from sqlite_master where name = ?`, name).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %q: count=%d err=%v", name, n, err)
		}
	}
	var v int
	if err := db.SQL().QueryRow(`pragma user_version`).Scan(&v); err != nil || v != SchemaVersion {
		t.Errorf("user_version=%d err=%v, want %d", v, err, SchemaVersion)
	}
}

func TestOpenAppliesPragmas(t *testing.T) {
	db := openTemp(t)
	var mode string
	if err := db.SQL().QueryRow(`pragma journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode=%q err=%v, want wal", mode, err)
	}
	var fk int
	if err := db.SQL().QueryRow(`pragma foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys=%d err=%v, want 1", fk, err)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.SQL().Exec(
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','t','b','h','x','x')`); err != nil {
		t.Fatal(err)
	}
	first.Close()

	second, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer second.Close()
	var n int
	if err := second.SQL().QueryRow(`select count(*) from memories`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows after reopen=%d err=%v, want 1 (data must survive)", n, err)
	}
}

// FTS5 must be available in the pure-Go driver and fold accents, so a
// Spanish query without tildes still matches accented text.
func TestFTSFoldsDiacritics(t *testing.T) {
	db := openTemp(t)
	if _, err := db.SQL().Exec(
		`insert into memories(project,title,body,content_hash,created_at,updated_at)
		 values('p','Decisión de caché','usamos una política de expiración','h','x','x')`); err != nil {
		t.Fatal(err)
	}
	var id int
	err := db.SQL().QueryRow(`select rowid from fts where fts match '"decision" OR "expiracion"'`).Scan(&id)
	if err != nil || id != 1 {
		t.Errorf("fts match id=%d err=%v, want 1", id, err)
	}
}

func TestFTSFollowsUpdateAndDelete(t *testing.T) {
	db := openTemp(t)
	if _, err := db.SQL().Exec(
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','alpha','one','h','x','x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL().Exec(`update memories set title='bravo' where id=1`); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		var n int
		if err := db.SQL().QueryRow(`select count(*) from fts where fts match ?`, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(`"alpha"`) != 0 || count(`"bravo"`) != 1 {
		t.Errorf("after update: alpha=%d bravo=%d, want 0 and 1", count(`"alpha"`), count(`"bravo"`))
	}
	if _, err := db.SQL().Exec(`delete from memories where id=1`); err != nil {
		t.Fatal(err)
	}
	if count(`"bravo"`) != 0 {
		t.Errorf("after delete bravo still indexed")
	}
}

func TestUpgradeFromV1KeepsDataAndAddsImportMap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','kept','b','h','x','x')`,
		`drop table import_map`,
		`drop index idx_memories_topic_live`,
		`pragma user_version = 1`, // what a database created by the v1 build looks like
	} {
		if _, err := first.SQL().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	first.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer db.Close()
	var title string
	if err := db.SQL().QueryRow(`select title from memories`).Scan(&title); err != nil || title != "kept" {
		t.Errorf("row after upgrade: %q, %v", title, err)
	}
	if _, err := db.SQL().Exec(`insert into import_map(source, source_key, memory_id) values ('s','1',1)`); err != nil {
		t.Errorf("import_map missing after upgrade: %v", err)
	}
}

func TestUpgradeToV3RekeysLiveTopicKeyCollisionsAndEnforcesThem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ins := `insert into memories(project,title,body,topic_key,status,content_hash,created_at,updated_at) values('p',?,'b',?,?,?,'x','x')`
	for _, q := range []string{`drop index if exists idx_memories_topic_live`, `pragma user_version = 2`} {
		if _, err := first.SQL().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	rows := []struct{ title, key, status string }{
		{"genuine k", "k", "active"},           // 1: the source's own key
		{"generated part of k", "k", "active"}, // 2: an importer chunk part, newer
		{"old j", "j", "superseded"},           // 3: superseded rows never count
		{"j", "j", "active"},                   // 4
		{"x older", "x", "archived"},           // 5
		{"x newer", "x", "active"},             // 6
	}
	for i, r := range rows {
		if _, err := first.SQL().Exec(ins, r.title, r.key, r.status, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := first.SQL().Exec(`insert into import_map(source, source_key, part, memory_id) values ('engram','a',2,2)`); err != nil {
		t.Fatal(err)
	}
	first.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer db.Close()
	want := map[int]string{1: "k", 2: "k~2", 3: "j", 4: "j", 5: "x~5", 6: "x"}
	for id, key := range want {
		var got string
		if err := db.SQL().QueryRow(`select topic_key from memories where id = ?`, id).Scan(&got); err != nil || got != key {
			t.Errorf("memory %d topic_key = %q (%v), want %q", id, got, err, key)
		}
	}
	if _, err := db.SQL().Exec(ins, "another k", "k", "active", "h7"); err == nil {
		t.Error("a second live memory with topic_key k was accepted")
	}
	if _, err := db.SQL().Exec(ins, "superseded k", "k", "superseded", "h8"); err != nil {
		t.Errorf("a superseded memory with a taken topic_key was rejected: %v", err)
	}
	if _, err := db.SQL().Exec(ins, "untagged", nil, "active", "h9"); err != nil {
		t.Errorf("a memory without topic_key was rejected: %v", err)
	}
}

// v4 adds vector_chunks next to vectors: a v3 database keeps its single-vector
// rows untouched, and dropping a vector (or its memory) drops its chunks.
func TestUpgradeToV4KeepsSingleVectorsAndAddsChunks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','a','b','h1','x','x')`,
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','c','d','h2','x','x')`,
		`insert into vectors(memory_id, model, dim, vec) values (1, 'm', 1, x'0000803f')`,
		`insert into vectors(memory_id, model, dim, vec) values (2, 'm', 1, x'0000803f')`,
		`drop table if exists vector_chunks`,
		`pragma user_version = 3`, // what a database created by the v3 build looks like
	} {
		if _, err := first.SQL().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	first.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.SQL().QueryRow(`select count(*) from vectors where model = 'm'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("single-vector rows after upgrade = %d (%v), want 2", n, err)
	}
	for _, q := range []string{
		`insert into vector_chunks(memory_id, chunk, vec) values (1, 1, x'0000803f')`,
		`insert into vector_chunks(memory_id, chunk, vec) values (1, 2, x'0000803f')`,
		`insert into vector_chunks(memory_id, chunk, vec) values (2, 1, x'0000803f')`,
	} {
		if _, err := db.SQL().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := db.SQL().Exec(`insert into vector_chunks(memory_id, chunk, vec) values (99, 1, x'00')`); err == nil {
		t.Error("a chunk without a parent vector was accepted")
	}
	if _, err := db.SQL().Exec(`delete from vectors where memory_id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL().Exec(`delete from memories where id = 2`); err != nil {
		t.Fatal(err)
	}
	if err := db.SQL().QueryRow(`select count(*) from vector_chunks`).Scan(&n); err != nil || n != 0 {
		t.Errorf("chunks left after their vector and memory were deleted = %d (%v), want 0", n, err)
	}
}

// v5 adds the events table: a v4 database keeps every row it had, and the new
// table accepts an event with and without a score.
func TestUpgradeToV5KeepsRowsAndAddsEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','a','b','h1','x','x')`,
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','c','d','h2','x','x')`,
		`insert into vectors(memory_id, model, dim, vec) values (1, 'm', 1, x'0000803f')`,
		`insert into vector_chunks(memory_id, chunk, vec) values (1, 1, x'0000803f')`,
		`insert into sessions(id, project, started_at) values ('s', 'p', 'x')`,
		`drop table events`,
		`pragma user_version = 4`, // what a database created by the v4 build looks like
	} {
		if _, err := first.SQL().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	first.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer db.Close()
	for table, want := range map[string]int{"memories": 2, "vectors": 1, "vector_chunks": 1, "sessions": 1, "events": 0} {
		var n int
		if err := db.SQL().QueryRow(`select count(*) from ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s rows after upgrade = %d (%v), want %d", table, n, err, want)
		}
	}
	for _, q := range []string{
		`insert into events(at, tool, project, query, ids) values ('x', 'search', 'p', 'canary', '[1,2]')`,
		`insert into events(at, tool, project, ids, score) values ('x', 'capture_skip', 'p', '[2]', 0.97)`,
	} {
		if _, err := db.SQL().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var query, ids string
	var digest int
	if err := db.SQL().QueryRow(`select query, ids, digest from events where tool = 'capture_skip'`).Scan(&query, &ids, &digest); err != nil ||
		query != "" || ids != "[2]" || digest != 0 {
		t.Errorf("event defaults query=%q ids=%q digest=%d err=%v, want an empty query, [2] and digest 0", query, ids, digest, err)
	}
}

// v6 adds embed_marks: a v5 database keeps every row it had, and the new table
// holds one row per memory and goes away with the memory.
func TestUpgradeToV6KeepsRowsAndAddsMarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','a','b','h1','x','x')`,
		`insert into memories(project,title,body,content_hash,created_at,updated_at) values('p','c','d','h2','x','x')`,
		`insert into vectors(memory_id, model, dim, vec) values (1, 'm', 1, x'0000803f')`,
		`insert into events(at, tool, project) values ('x', 'search', 'p')`,
		`drop trigger memories_marks_au`,
		`drop table embed_marks`,
		`pragma user_version = 5`, // what a database created by the v5 build looks like
	} {
		if _, err := first.SQL().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	first.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer db.Close()
	var v int
	if err := db.SQL().QueryRow(`pragma user_version`).Scan(&v); err != nil || v != SchemaVersion {
		t.Fatalf("user_version = %d (%v), want 6", v, err)
	}
	for table, want := range map[string]int{"memories": 2, "vectors": 1, "events": 1, "embed_marks": 0} {
		var n int
		if err := db.SQL().QueryRow(`select count(*) from ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s rows after upgrade = %d (%v), want %d", table, n, err, want)
		}
	}
	for _, q := range []string{
		`insert into embed_marks(memory_id, model, host) values (1, 'm', 'a.example')`,
		`insert or replace into embed_marks(memory_id, model, host) values (1, 'm', 'b.example')`,
		`insert into embed_marks(memory_id, model, host) values (2, 'm', 'a.example')`,
	} {
		if _, err := db.SQL().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var n int
	if err := db.SQL().QueryRow(`select count(*) from embed_marks where memory_id = 1`).Scan(&n); err != nil || n != 1 {
		t.Errorf("marks of memory 1 = %d (%v), want 1: one row per memory", n, err)
	}
	if _, err := db.SQL().Exec(`insert into embed_marks(memory_id, model, host) values (99, 'm', 'a.example')`); err == nil {
		t.Error("a mark of a memory that does not exist was accepted")
	}
	if _, err := db.SQL().Exec(`delete from memories where id = 2`); err != nil {
		t.Fatal(err)
	}
	if err := db.SQL().QueryRow(`select count(*) from embed_marks`).Scan(&n); err != nil || n != 1 {
		t.Errorf("marks after its memory was deleted = %d (%v), want 1", n, err)
	}
}
