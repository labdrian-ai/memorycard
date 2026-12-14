package render

import (
	"testing"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

func TestAboutRendersTitleLines(t *testing.T) {
	r := memory.AboutResult{Memories: []memory.AboutMemory{{ID: 7, Type: "decision", Title: "A `x-y`"}, {ID: 3, Type: "learning", Title: "B"}}}
	if got, want := About(r), "#7 decision: A `x-y`\n#3 learning: B\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := About(memory.AboutResult{}); got != "" {
		t.Errorf("empty = %q", got)
	}
}

func TestAboutFoldsWhitespaceOfATitleToOneLine(t *testing.T) {
	r := memory.AboutResult{Memories: []memory.AboutMemory{{ID: 1, Type: "learning", Title: "a\n\tb  `x-y`\r\nc "}}}
	if got, want := About(r), "#1 learning: a b `x-y` c\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
