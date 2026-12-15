package store

import (
	"path/filepath"
	"testing"
)

// v6 was built and run without the trigger before the review added it, so a
// store already at v6 has to get it from a migration of its own.
func TestAStoreAtV6GetsTheMarkTrigger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`drop trigger if exists memories_marks_au`, `pragma user_version = 6`} {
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
	if err := db.SQL().QueryRow(`select count(*) from sqlite_master where type = 'trigger' and name = 'memories_marks_au'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("triggers = %d, %v; want 1", n, err)
	}
}
