package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
)

var errBadConfig = errors.New("MEMORYCARD_EMBED_PROVIDER is unknown: use ollama, openai or gemini")

func countWarning(ws []string, want string) int {
	n := 0
	for _, w := range ws {
		if w == want {
			n++
		}
	}
	return n
}

func TestSaveWithAnInvalidEmbedderConfigurationWarnsOnce(t *testing.T) {
	s := newSvc(t)
	s.SetEmbedderError(errBadConfig)
	want := "embedding pending: " + errBadConfig.Error()

	r := save(t, s, SaveInput{Project: "p", Title: "T", Body: "plain body"})
	if r.Action != ActionCreated || countWarning(r.Warnings, want) != 1 {
		t.Errorf("save: %+v, want created with %q once", r, want)
	}
	// A body split into parts is still one warning.
	r = save(t, s, SaveInput{Project: "p", Title: "Doc", Body: paragraphs(30, "v1"), TopicKey: "doc"})
	if len(r.Parts) < 2 || countWarning(r.Warnings, want) != 1 {
		t.Errorf("split save: %d parts, warnings %v, want %q once", len(r.Parts), r.Warnings, want)
	}
	// Nothing was written, so nothing is pending.
	r = save(t, s, SaveInput{Project: "p", Title: "T", Body: "plain body"})
	if r.Action == ActionCreated || countWarning(r.Warnings, want) != 0 {
		t.Errorf("repeat save: %+v, want no warning", r)
	}
	r = save(t, s, SaveInput{Project: "p", Title: "Late", Body: "deferred", DeferEmbed: true})
	if countWarning(r.Warnings, want) != 0 {
		t.Errorf("deferred save: %v, want no warning", r.Warnings)
	}
}

func TestUpdateWithAnInvalidEmbedderConfigurationWarnsOnce(t *testing.T) {
	s := newSvc(t)
	r := save(t, s, SaveInput{Project: "p", Title: "T", Body: "plain body"})
	s.SetEmbedderError(errBadConfig)
	body := "another body"
	u, err := s.Update(context.Background(), r.ID, UpdateInput{Body: &body})
	if err != nil {
		t.Fatal(err)
	}
	if want := "embedding pending: " + errBadConfig.Error(); countWarning(u.Warnings, want) != 1 {
		t.Errorf("update warnings %v, want %q once", u.Warnings, want)
	}
	pin := true
	u, err = s.Update(context.Background(), r.ID, UpdateInput{Pinned: &pin})
	if err != nil || len(u.Warnings) != 0 {
		t.Errorf("pin: %v %v, want no warning", u.Warnings, err)
	}
}

func TestDuplicatesFailsWithTheEmbedderReason(t *testing.T) {
	s := newSvc(t)
	s.SetEmbedderError(errBadConfig)
	_, err := s.Duplicates(context.Background(), DuplicatesInput{Min: 0.9})
	if err == nil || err.Error() != errBadConfig.Error() || strings.Contains(err.Error(), "MEMORYCARD_EMBED=off") {
		t.Errorf("err = %v, want the reason alone", err)
	}
	if s.EmbedderError() != errBadConfig {
		t.Errorf("EmbedderError = %v", s.EmbedderError())
	}
}
