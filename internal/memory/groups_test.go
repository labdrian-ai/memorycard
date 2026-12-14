package memory

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

func TestNameLinks(t *testing.T) {
	for _, c := range []struct {
		held, n int
		want    bool
	}{{3, 10, true}, {4, 100, false}, {4, 134, true}, {40, 1334, true}, {40, 1333, false}, {41, 5000, false}, {1, 1, true}} {
		if got := nameLinks(c.held, c.n); got != c.want {
			t.Errorf("nameLinks(%d, %d) = %v, want %v", c.held, c.n, got, c.want)
		}
	}
}

func decidedGroups(t *testing.T, s *Service, project string) []ProjectGroups {
	t.Helper()
	g, err := s.Groups(context.Background(), NamesInput{Project: project})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func putIn(t *testing.T, s *Service, project, title, body, key string) int64 {
	t.Helper()
	return save(t, s, SaveInput{Project: project, Type: "learning", Title: title, Body: body, TopicKey: key}).ID
}

func idList(v ...int64) []int64 { return v }

func TestGroupsLinkRules(t *testing.T) {
	cases := []struct {
		name         string
		a, b         [3]string // title, body, key
		linked       bool
		groupNames   []string
		fillerTitles bool
	}{
		{"title name", [3]string{"x `alpha`", "b", ""}, [3]string{"y `alpha`", "b", ""}, true, []string{"alpha"}, false},
		{"topic key alone", [3]string{"x", "b", "area/one/a"}, [3]string{"y", "b", "area/one/b"}, true, []string{"area/one"}, false},
		{"three body names", [3]string{"x", "`nuaa` `nubb` `nucc`", ""}, [3]string{"y", "`nuaa` `nubb` `nucc`", ""}, true, []string{"nuaa", "nubb", "nucc"}, false},
		{"two body names", [3]string{"x", "`nuaa` `nubb`", ""}, [3]string{"y", "`nuaa` `nubb`", ""}, false, nil, false},
		{"title and body only", [3]string{"x `alpha`", "b", ""}, [3]string{"y", "`alpha`", ""}, false, nil, false},
		{"two body names and a key name", [3]string{"x", "`nuaa` `nubb`", "area/one/a"}, [3]string{"y", "`nuaa` `nubb`", "area/one/b"}, true, []string{"area/one", "nuaa", "nubb"}, false},
	}
	for _, c := range cases {
		s := newSvc(t)
		a := putIn(t, s, "p", c.a[0], c.a[1], c.a[2])
		b := putIn(t, s, "p", c.b[0], c.b[1], c.b[2])
		g := decidedGroups(t, s, "p")
		var got []NamesGroup
		if len(g) == 1 {
			got = g[0].Groups
		}
		if !c.linked {
			if len(got) != 0 {
				t.Errorf("%s: groups %+v, want none", c.name, got)
			}
			continue
		}
		if len(got) != 1 || !reflect.DeepEqual(got[0].Members, idList(a, b)) {
			t.Errorf("%s: groups %+v, want {%d,%d}", c.name, got, a, b)
			continue
		}
		if !reflect.DeepEqual(got[0].Names, c.groupNames) {
			t.Errorf("%s: group names %v, want %v", c.name, got[0].Names, c.groupNames)
		}
	}
}

func TestGroupsKeyNameDoesNotCountTowardsThree(t *testing.T) {
	// Two shared body names, and a name each holds only as its key's name.
	s := newSvc(t)
	putIn(t, s, "p", "x", "`nuaa` `nubb`", "area/one/a")
	putIn(t, s, "p", "y", "`nuaa` `nubb`", "area/two/b")
	if g := decidedGroups(t, s, "p"); len(g) != 0 && len(g[0].Groups) != 0 {
		t.Errorf("groups %+v, want none", g)
	}
}

func TestGroupsNameAboveTheLimitDoesNotLink(t *testing.T) {
	s := newSvc(t)
	for i := 0; i < 10; i++ {
		title := fmt.Sprintf("m%d `u%d`", i, i)
		if i < 5 {
			title += " `common`"
		}
		putIn(t, s, "p", title, "b", "")
	}
	if g := decidedGroups(t, s, "p"); len(g) != 1 || len(g[0].Groups) != 0 {
		t.Errorf("groups %+v, want none", g)
	}
}

func TestGroupsDoNotChain(t *testing.T) {
	s := newSvc(t)
	a := putIn(t, s, "p", "a `xenon`", "b", "")
	b := putIn(t, s, "p", "b `xenon` `yodel`", "b", "")
	c := putIn(t, s, "p", "c `yodel`", "b", "")
	g := decidedGroups(t, s, "p")
	if len(g) != 1 || len(g[0].Groups) != 1 || !reflect.DeepEqual(g[0].Groups[0].Members, idList(a, b)) {
		t.Fatalf("groups %+v, want {%d,%d}", g, a, b)
	}
	if len(g[0].Groups[0].Names) != 1 || g[0].Groups[0].Names[0] != "xenon" {
		t.Errorf("names %v, want [xenon]", g[0].Groups[0].Names)
	}
	_ = c
}

func TestGroupsOfThreeShareTheName(t *testing.T) {
	s := newSvc(t)
	a := putIn(t, s, "p", "a `xenon`", "b", "")
	b := putIn(t, s, "p", "b `xenon`", "b", "")
	c := putIn(t, s, "p", "c `xenon`", "b", "")
	g := decidedGroups(t, s, "p")
	want := []NamesGroup{{Members: idList(a, b, c), Names: []string{"xenon"}}}
	if len(g) != 1 || !reflect.DeepEqual(g[0].Groups, want) {
		t.Errorf("groups %+v, want %+v", g, want)
	}
}

func TestGroupsOrderProjectsAndLeftOut(t *testing.T) {
	s := newSvc(t)
	a := putIn(t, s, "p", "a `xenon`", "b", "")
	b := putIn(t, s, "p", "b `xenon`", "b", "")
	c := putIn(t, s, "p", "c `yodel`", "b", "")
	d := putIn(t, s, "p", "d `yodel`", "b", "")
	e := putIn(t, s, "p", "e `yodel`", "b", "")
	none := putIn(t, s, "p", "plain", "plain", "")
	_ = a
	q1 := putIn(t, s, "q", "q `xenon`", "b", "")
	q2 := putIn(t, s, "q", "r `xenon`", "b", "")
	x := save(t, s, SaveInput{Project: "p", Type: "session_summary", Title: "s `yodel`", Body: "b"}).ID
	ar := putIn(t, s, "p", "ar `yodel`", "b", "")
	su := putIn(t, s, "p", "su `yodel`", "b", "")
	setStatus(t, s, ar, "archived")
	setStatus(t, s, su, "superseded")
	_ = x
	g := decidedGroups(t, s, "")
	if len(g) != 2 || g[0].Project != "p" || g[1].Project != "q" {
		t.Fatalf("projects %+v", g)
	}
	want := []NamesGroup{{Members: idList(c, d, e), Names: []string{"yodel"}}, {Members: idList(a, b), Names: []string{"xenon"}}}
	if !reflect.DeepEqual(g[0].Groups, want) {
		t.Errorf("p groups %+v, want %+v", g[0].Groups, want)
	}
	if !reflect.DeepEqual(g[0].NoName, idList(none)) {
		t.Errorf("p without a name %v, want [%d]", g[0].NoName, none)
	}
	if !reflect.DeepEqual(g[1].Groups, []NamesGroup{{Members: idList(q1, q2), Names: []string{"xenon"}}}) {
		t.Errorf("q groups %+v", g[1].Groups)
	}
	if one := decidedGroups(t, s, "q"); len(one) != 1 || one[0].Project != "q" {
		t.Errorf("project q: %+v", one)
	}
}

func TestNamesDecidedCounts(t *testing.T) {
	s := newSvc(t)
	putIn(t, s, "p", "a `xenon`", "b", "")
	putIn(t, s, "p", "b `xenon` `yodel`", "b", "")
	putIn(t, s, "p", "c `yodel`", "b", "")
	putIn(t, s, "p", "plain", "plain", "")
	r := namesOf(t, s, "p")
	// pairs a-b, b-c; degrees 1,2,1,0: lower median of 0,1,1,2 is 1.
	want := NamesDecided{Pairs: 2, Memories: 3, Median: 1, Groups: 1, GroupMemories: 2, Largest: 2}
	if r.Decided != want {
		t.Errorf("decided %+v, want %+v", r.Decided, want)
	}
}

// Pairs are taken from the strongest: a name in both titles comes before more
// shared names, which come before the older memory. Taken in plain id order the
// first pair of each case below would win instead.
func TestGroupsJoinFromTheStrongestPair(t *testing.T) {
	t.Run("a name in both titles before three shared names", func(t *testing.T) {
		s := newSvc(t)
		putIn(t, s, "p", "plain a", "`kk1` `kk2` `kk3`", "")
		b := putIn(t, s, "p", "plain b `titlename`", "`kk1` `kk2` `kk3`", "")
		c := putIn(t, s, "p", "plain c `titlename`", "b", "")
		g := decidedGroups(t, s, "p")
		if len(g) != 1 || len(g[0].Groups) != 1 || !reflect.DeepEqual(g[0].Groups[0].Members, idList(b, c)) {
			t.Errorf("groups %+v, want {%d,%d}", g, b, c)
		}
	})
	t.Run("more shared names before the older memory", func(t *testing.T) {
		s := newSvc(t)
		putIn(t, s, "p", "plain a", "`kk1` `kk2` `kk3`", "")
		b := putIn(t, s, "p", "plain b", "`kk1` `kk2` `kk3` `mm1` `mm2` `mm3` `mm4`", "")
		c := putIn(t, s, "p", "plain c", "`mm1` `mm2` `mm3` `mm4`", "")
		g := decidedGroups(t, s, "p")
		if len(g) != 1 || len(g[0].Groups) != 1 || !reflect.DeepEqual(g[0].Groups[0].Members, idList(b, c)) {
			t.Errorf("groups %+v, want {%d,%d}", g, b, c)
		}
	})
	t.Run("the older memory on a tie", func(t *testing.T) {
		s := newSvc(t)
		a := putIn(t, s, "p", "plain a", "`kk1` `kk2` `kk3`", "")
		b := putIn(t, s, "p", "plain b", "`kk1` `kk2` `kk3` `mm1` `mm2` `mm3`", "")
		putIn(t, s, "p", "plain c", "`mm1` `mm2` `mm3`", "")
		g := decidedGroups(t, s, "p")
		if len(g) != 1 || len(g[0].Groups) != 1 || !reflect.DeepEqual(g[0].Groups[0].Members, idList(a, b)) {
			t.Errorf("groups %+v, want {%d,%d}", g, a, b)
		}
	})
}
