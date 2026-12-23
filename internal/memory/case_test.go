package memory

import (
	"context"
	"testing"
)

func body(t *testing.T, s *Service, id int64) Memory {
	t.Helper()
	m, err := s.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The content hash ignores case and white space, which finds duplicates; an
// edit that names its memory is kept when it changes only those.
func TestSaveKeepsACorrectionOfCaseOrSpacing(t *testing.T) {
	for name, c := range map[string]struct{ title, body, action string }{
		"case of the body":         {"Paths", "set it to true in path /etc/app\n  next", ActionUpdated},
		"case of the title":        {"paths", "Set it to True in path /Etc/App\n  next", ActionUpdated},
		"indentation":              {"Paths", "Set it to True in path /Etc/App\n    next", ActionUpdated},
		"a line break":             {"Paths", "Set it to True in path /Etc/App next", ActionUpdated},
		"the same text":            {"Paths", "Set it to True in path /Etc/App\n  next", ActionUnchanged},
		"space at the end of line": {"Paths", "Set it to True in path /Etc/App  \t\r\n  next \n", ActionUnchanged},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSvc(t)
			id := save(t, s, SaveInput{Project: "p", TopicKey: "k", Title: "Paths", Body: "Set it to True in path /Etc/App\n  next"}).ID
			r := save(t, s, SaveInput{Project: "p", TopicKey: "k", Title: c.title, Body: c.body})
			if r.ID != id || r.Action != c.action {
				t.Errorf("result = #%d %s, want #%d %s", r.ID, r.Action, id, c.action)
			}
			m := body(t, s, id)
			if c.action == ActionUpdated {
				if m.Title != c.title || m.Body != c.body || len(m.History) != 1 || m.History[0].Body != "Set it to True in path /Etc/App\n  next" {
					t.Errorf("stored %q %q with %d versions", m.Title, m.Body, len(m.History))
				}
			} else if len(m.History) != 0 {
				t.Errorf("%d versions, want none", len(m.History))
			}
		})
	}
}

func TestSaveKeepExistingIgnoresACorrectionOfCase(t *testing.T) {
	s := newSvc(t)
	id := save(t, s, SaveInput{Project: "p", TopicKey: "k", Title: "T", Body: "True"}).ID
	r := save(t, s, SaveInput{Project: "p", TopicKey: "k", Title: "T", Body: "true", KeepExisting: true})
	if r.Action != ActionUnchanged || body(t, s, id).Body != "True" {
		t.Errorf("action %s, body %q", r.Action, body(t, s, id).Body)
	}
}

func TestSaveWithoutAKeyStillFindsADuplicateOfOtherCase(t *testing.T) {
	s := newSvc(t)
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: "True"}).ID
	if r := save(t, s, SaveInput{Project: "p", Title: "T", Body: "true"}); r.ID != id || r.Action != ActionDuplicate {
		t.Errorf("result = %+v, want a duplicate of #%d", r, id)
	}
}

func TestSaveRestoresAnArchivedMemoryWithItsCorrection(t *testing.T) {
	s := newSvc(t)
	id := save(t, s, SaveInput{Project: "p", TopicKey: "k", Title: "T", Body: "True"}).ID
	yes := true
	if _, err := s.Update(context.Background(), id, UpdateInput{Archive: &yes}); err != nil {
		t.Fatal(err)
	}
	r := save(t, s, SaveInput{Project: "p", TopicKey: "k", Title: "T", Body: "true"})
	if m := body(t, s, id); r.ID != id || m.Status != "active" || m.Body != "true" {
		t.Errorf("result %+v, stored %s %q", r, m.Status, m.Body)
	}
}

func TestUpdateKeepsACorrectionOfCaseOrSpacing(t *testing.T) {
	ctx := context.Background()
	s := newSvc(t)
	// The memory went back to an earlier fact, so a superseded copy holds the
	// same content: correcting its case is no duplicate of it.
	first := save(t, s, SaveInput{Project: "p", Title: "T", Body: "Port 80 True"}).ID
	second := save(t, s, SaveInput{Project: "p", Title: "T", Body: "Port 81 True", Supersedes: first}).ID
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: "Port 80 True", Supersedes: second}).ID

	text := "Port 80 true"
	r, err := s.Update(ctx, id, UpdateInput{Body: &text})
	if err != nil || r.Action != ActionUpdated {
		t.Fatalf("result %+v, err %v", r, err)
	}
	if m := body(t, s, id); m.Body != text || len(m.History) != 1 {
		t.Errorf("stored %q with %d versions", m.Body, len(m.History))
	}
	title := "t"
	if r, err := s.Update(ctx, id, UpdateInput{Title: &title}); err != nil || r.Action != ActionUpdated || body(t, s, id).Title != "t" {
		t.Errorf("title: result %+v, err %v", r, err)
	}
	spaced := "Port 80 true  "
	if r, err := s.Update(ctx, id, UpdateInput{Body: &spaced}); err != nil || r.Action != ActionUnchanged {
		t.Errorf("trailing space: result %+v, err %v", r, err)
	}
}
