package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// plannerOf decodes the file strictly and checks everything the game's format asks for.
func plannerOf(t *testing.T, a *App) plannerBuild {
	t.Helper()
	_, data, err := a.plannerFile()
	if err != nil {
		t.Fatal(err)
	}
	var f plannerBuild
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		t.Fatal(err)
	}
	if f.Name == "" || f.Passives == nil || f.Skills == nil || f.Slots == nil {
		t.Error("the name and the three lists must be there")
	}
	range2 := func(l []int, what string) {
		if l != nil && (len(l) != 2 || l[0] < 1 || l[1] > 100 || l[0] > l[1]) {
			t.Error("bad levels", l, what)
		}
	}
	text := func(s string) {
		if rest := regexp.MustCompile(`<(?:gold|b)>\{[^{}<>]*\}`).ReplaceAllString(s, ""); strings.ContainsAny(rest, "{}<>") {
			t.Errorf("broken style tags: %q", s)
		}
	}
	text(f.Description)
	taken := map[string]bool{}
	for _, p := range f.Passives {
		range2(p.Levels, p.ID)
		text(p.Text)
		if byLogID[p.ID] == "" || p.Set < 0 || p.Set > 2 {
			t.Error("bad passive", p)
		}
		for l := 1; l <= 100; l++ {
			if key := fmt.Sprint(p.ID, p.Set, l); atLevel(p.Levels, l) {
				if taken[key] {
					t.Fatal("listed twice at level", l, p.ID)
				}
				taken[key] = true
			}
		}
	}
	gem := regexp.MustCompile(`^Metadata/(I|i)tems/Gems?/S(killGem|upportGem)\w+$`)
	for _, s := range f.Skills {
		range2(s.Levels, s.ID)
		text(s.Text)
		if !gem.MatchString(s.ID) {
			t.Error("bad skill id", s.ID)
		}
		for _, x := range s.Supports {
			range2(x.Levels, x.ID)
			if !gem.MatchString(x.ID) {
				t.Error("bad support id", x.ID)
			}
		}
	}
	for _, s := range f.Slots {
		range2(s.Levels, s.ID)
		text(s.Text)
		for l := 1; l <= 100; l++ {
			if key := fmt.Sprint(s.ID, s.X, l); atLevel(s.Levels, l) {
				if taken[key] {
					t.Fatal("two items for one slot at level", l, s.ID)
				}
				taken[key] = true
			}
		}
	}
	return f
}

func atLevel(l []int, level int) bool { return l == nil || l[0] <= level && level <= l[1] }

// TestPlannerMatchesGuide checks, level by level, that the file shows exactly what that stage of the guide wants.
func TestPlannerMatchesGuide(t *testing.T) {
	a, _ := realApp(t, "10")
	f, b := plannerOf(t, a), a.S.Build
	if f.Ascendancy != "Witch3" || f.Link != b.URL || strings.Contains(f.Description, "couldn't include") {
		t.Error(f.Ascendancy, f.Link, f.Description)
	}
	for level, n := range map[int]int{1: 0, 16: 0, 17: 1, 32: 1, 33: 2, 45: 2, 46: 3, 64: 3, 65: 4, 100: 4} {
		st := b.Stages[n]
		want, got := map[string]bool{}, map[string]bool{}
		for set, ids := range [][]string{append(append([]string{}, st.Main...), st.Ascend...), st.Set1, st.Set2} {
			for _, id := range ids {
				want[fmt.Sprint(passives[id].LogID, set)] = true
			}
		}
		for _, g := range st.Gems {
			want[g.Name] = true
			for _, s := range g.Supports {
				if gemKinds[s].Kind == "support" {
					want[g.Name+"+"+s] = true
				} else {
					want[s] = true
				}
			}
		}
		for _, p := range f.Passives {
			if atLevel(p.Levels, level) {
				got[fmt.Sprint(p.ID, p.Set)] = true
			}
		}
		names := map[string]string{}
		for name := range gemKinds {
			names[gameID(name)] = name
		}
		for _, s := range f.Skills {
			if !atLevel(s.Levels, level) {
				continue
			}
			got[names[s.ID]] = true
			for _, x := range s.Supports {
				if atLevel(x.Levels, level) {
					got[names[s.ID]+"+"+names[x.ID]] = true
				}
			}
		}
		for k := range want {
			if !got[k] {
				t.Error("missing at level", level, k)
			}
		}
		for k := range got {
			if !want[k] {
				t.Error("too much at level", level, k)
			}
		}
		slots := 0
		for _, s := range f.Slots {
			if atLevel(s.Levels, level) {
				slots++
			}
		}
		if slots != len(st.Gear) {
			t.Error("level", level, "has", slots, "slots, not", len(st.Gear))
		}
	}
	text := ""
	for _, p := range f.Passives {
		text += p.Text + "|"
	}
	for _, s := range f.Skills {
		text += s.Text + "|"
	}
	for _, s := range f.Slots {
		text += s.Text + "|" + s.Unique + "|"
	}
	for _, want := range []string{"Number 1 in the guide's order.", "take it again in weapon set 1.", "Socket it inside Blasphemy.", "|Shavronne's Satchel|", "<gold>{Withered Wand}\n<b>{Stats to look for:}\n10% increased Cast Speed"} {
		if !strings.Contains(text, want) {
			t.Error("nowhere:", want)
		}
	}
	before := map[string]bool{}
	for _, p := range f.Passives { // the first points in the file are the guide's first points
		before[p.ID] = true
		if len(before) == len(b.Stages[0].Main) {
			break
		}
	}
	for _, id := range b.Stages[0].Main {
		if !before[passives[id].LogID] {
			t.Error("out of order:", id)
		}
	}
}

func TestPlannerEveryClass(t *testing.T) {
	for _, s := range styles {
		a, _ := testApp(t)
		b := s.build(t)
		for name, id := range ascendID {
			if strings.TrimRight(id, "0123456789b") == s.class {
				b.Ascendancy = name
			}
		}
		a.setBuild(b)
		f := plannerOf(t, a)
		if len(f.Skills) != len(s.skills) || len(f.Slots) != len(b.Stages[0].Gear) || !strings.HasPrefix(f.Ascendancy, s.class) || f.Skills[0].Levels != nil {
			t.Error(s.class, s.name, len(f.Skills), len(f.Slots), f.Ascendancy, f.Skills[0].Levels)
		}
	}
	for id, p := range passives { // every ascendancy in the tree has an id
		if p.Ascend != "" && ascendID[p.Ascend] == "" {
			t.Fatal("no id for", p.Ascend, id)
		}
	}
	for n, k := range gemKinds {
		if k.ID == "" && k.New == 0 { // the newest gems have none yet
			t.Error("no id for", n)
		}
	}
}

func TestPlannerLevels(t *testing.T) {
	say := func(chosen int, stages ...Stage) (out string) {
		for _, s := range (&Build{Stages: stages}).spans(chosen) {
			out += fmt.Sprintf("%s %d-%d ", s.Title, s.from, s.to)
		}
		return strings.TrimSpace(out)
	}
	acts := []Stage{{Title: "A1", Act: 1}, {Title: "A3", Act: 3}, {Title: "early"}, {Title: "late"}}
	lv := []Stage{{Title: "a", Level: 10}, {Title: "b", Level: 40}, {Title: "c", Level: 70}, {Title: "end"}}
	for _, c := range []struct{ got, want string }{
		{say(-1, acts...), "A1 1-32 A3 33-64 early 65-100"},
		{say(3, acts...), "A1 1-32 A3 33-64 late 65-100"},
		{say(2, acts...), "A1 1-32 A3 33-64 early 65-100"},
		{say(0, acts...), "A1 1-32 A3 33-64 early 65-100"},
		{say(-1, lv...), "a 1-39 b 40-64 end 65-100"},
		{say(-1, Stage{Title: "x"}), "x 1-100"},
		{say(-1, Stage{Title: "x"}, Stage{Title: "y"}), "x 1-64 y 65-100"},
		{say(-1, Stage{Title: "x", Act: 1}, Stage{Title: "y", Act: 1}), "y 1-100"},
		{say(0, Stage{Title: "x", Act: 1}, Stage{Title: "y", Act: 1}), "x 1-100"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestPlannerSave(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	a, _ := testApp(t)
	press := func() (string, error) {
		out, err := a.do(request{Action: "planner"})
		s, _ := out.(string)
		return s, err
	}
	state := func() (saved, old bool) {
		v := a.view()["planner"].(obj)
		return v["saved"].(bool), v["old"].(bool)
	}
	if _, err := press(); err == nil || !strings.Contains(err.Error(), "Start Path of Exile 2 once") {
		t.Error("no game folder:", err)
	}
	if left, _ := os.ReadDir(home); len(left) > 0 {
		t.Error("made a folder without the game")
	}
	game := filepath.Join(home, "Documents", "My Games", "Path of Exile 2")
	os.MkdirAll(game, 0o755)
	a.S.Build.Name = `My: "best" <build>/v2. `
	path, err := press()
	if err != nil || path != filepath.Join(game, "BuildPlanner", "Exile Coach - My best build v2.build") {
		t.Fatal(path, err)
	}
	if saved, old := state(); !saved || old {
		t.Error("just saved:", saved, old)
	}
	other := filepath.Join(filepath.Dir(path), "Other.build")
	os.WriteFile(other, []byte("mine"), 0o600)
	a.S.Build.Stages[0].Gear = append(a.S.Build.Stages[0].Gear, Gear{Slot: "Extra ring", Name: "Gold Ring"})
	if saved, old := state(); !saved || !old {
		t.Error("the guide changed:", saved, old)
	}
	a.save()
	b := newApp(a.dir) // the app remembers after a restart
	if v := b.plannerState(); v["old"] != true || v["path"] != path {
		t.Error("after a restart:", v)
	}
	press()
	if saved, old := state(); !saved || old {
		t.Error("saved again:", saved, old)
	}
	if raw, _ := os.ReadFile(other); string(raw) != "mine" {
		t.Error("touched another file")
	}
	if all, _ := os.ReadDir(filepath.Dir(path)); len(all) != 2 {
		t.Error("left something behind:", all)
	}
	os.Remove(path)
	if saved, _ := state(); saved {
		t.Error("the player deleted it")
	}
	a.S.Build = nil
	if _, err := press(); err == nil {
		t.Error("nothing to save")
	}
}

func BenchmarkPlannerState(b *testing.B) {
	raw, _ := os.ReadFile("testdata/example.coach.json")
	a := newApp(b.TempDir())
	a.S.Build, _ = parseBuildFile(raw)
	for range b.N {
		a.plannerState()
	}
}
