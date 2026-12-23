package render

import (
	"testing"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

func TestSaveListsTheDocumentItActedOn(t *testing.T) {
	got := Save(memory.SaveResult{ID: 9, Action: memory.ActionCreated, Whole: []int64{2, 3}, WholeDone: "superseded",
		Warnings: []string{"w"}})
	if want := "created #9\nsuperseded as one document: #2 #3\nwarning: w\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
