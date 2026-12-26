package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
)

type served struct {
	N, E        [][]int
	T           [][2]string
	Mine, Start int
}

func guideForTree(t *testing.T) *Build {
	raw, err := os.ReadFile("testdata/example.coach.json")
	if err != nil {
		t.Fatal(err)
	}
	var b Build
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	return &b
}

func getTree(t *testing.T, a *App) served {
	w := httptest.NewRecorder()
	a.tree(w, httptest.NewRequest("GET", "/tree", nil))
	var s served
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil || w.Code != 200 {
		t.Fatal(w.Code, err)
	}
	return s
}

func TestTreePicture(t *testing.T) {
	a := newApp(t.TempDir())
	a.S.Build = guideForTree(t)
	s := getTree(t, a)
	at := map[string]int{}
	for i, n := range s.N {
		id := strconv.Itoa(n[0])
		at[id] = i
		if _, ok := passives[id]; !ok {
			t.Errorf("%s is on the picture but isn't a passive", id)
		}
	}
	if s.Start < 0 || !slices.Contains(passives[strconv.Itoa(s.N[s.Start][0])].Start, "Witch") {
		t.Fatal("the Witch's start is missing")
	}
	near := map[int][]int{}
	for _, e := range s.E {
		p, q := s.N[e[0]], s.N[e[1]]
		if d := math.Hypot(float64(p[1]-q[1]), float64(p[2]-q[2])); d > 2300 {
			t.Errorf("%d and %d are joined but %.0f apart", p[0], q[0], d)
		}
		near[e[0]], near[e[1]] = append(near[e[0]], e[1]), append(near[e[1]], e[0])
	}
	// Each stage's points must hang together from the class start, or the path would have holes.
	for _, st := range a.S.Build.Stages {
		want := map[int]bool{}
		for _, l := range [][]string{st.Main, st.Set1, st.Set2, st.Ascend} {
			for _, id := range l {
				i, ok := at[id]
				if !ok {
					t.Fatalf("%s has no place on the tree", id)
				}
				want[i] = true
			}
		}
		todo := []int{s.Start}
		for i, n := range s.N {
			if len(n) > 4 && n[3] == 5 && n[4] == s.Mine {
				todo = append(todo, i)
			}
		}
		for len(todo) > 0 {
			i := todo[0]
			todo = todo[1:]
			for _, j := range near[i] {
				if want[j] {
					delete(want, j)
					todo = append(todo, j)
				}
			}
		}
		for i := range want {
			t.Errorf("%s: %d isn't joined to the path", st.Title, s.N[i][0])
		}
	}
	// Another guide gets its own names and start.
	a.S.Build = &Build{Class: "Monk", Ascendancy: "Invoker"}
	if o := getTree(t, a); o.Start == s.Start || o.Mine == s.Mine || o.Mine == 0 {
		t.Error("the picture didn't change with the guide")
	}
}

func TestEarlyPoints(t *testing.T) {
	a := newApp(t.TempDir())
	a.S.Build = guideForTree(t)
	a.S.Stage = 0
	later := ""
	for _, id := range a.S.Build.Stages[1].Main {
		if !slices.Contains(a.S.Build.Stages[0].Main, id) {
			later = id
		}
	}
	a.S.Fixed[later], a.S.Fixed[a.S.Build.Stages[0].Main[0]] = true, true
	if got := a.early(); !slices.Equal(got, []string{later}) {
		t.Errorf("early points %v, want %s", got, later)
	}
}
