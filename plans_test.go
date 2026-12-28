package main

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func orbText(name, stack string) string {
	return "Item Class: Stackable Currency\r\nRarity: Currency\r\n" + name + "\r\n--------\r\nStack Size: " + stack + "\r\n--------\r\nDoes a thing\r\n"
}

// Every orb the app knows must get an answer, with and without an item before it.
func TestOrbs(t *testing.T) {
	a := craftApp(t)
	for _, o := range orbs {
		if _, err := a.check(orbText(o.name, "3/20")); err != nil || a.orb == nil || a.orb.Does == "" || a.orb.Count != 3 || a.orb.Right != "" {
			t.Errorf("%s: %v %+v", o.name, err, a.orb)
		}
	}
	for text, on := range map[string]struct{ orb, right string }{
		circlet("Normal", "20", ""):                                           {"Orb of Transmutation", "yes"},
		circlet("Magic", "20", "", "+30 to maximum Life"):                     {"Orb of Transmutation", "no"},
		circlet("Rare", "20", "\n--------\nCorrupted", "+30 to maximum Life"): {"Exalted Orb", "no"},
		circlet("Rare", "20", "\n--------\nCorrupted", "+31 to maximum Life"): {"Chaos Orb", "no"},
		circlet("Normal", "20", "", "+30 to maximum Life") + "\r\n":           {"Regal Orb", "no"},
	} {
		if _, err := a.check(text); err != nil {
			t.Fatal(err, text)
		}
		if _, err := a.check(orbText(on.orb, "1/20")); err != nil || a.orb.Right != on.right || a.orb.Why == "" || a.orb.For == "" {
			t.Errorf("%s: %v %+v", on.orb, err, a.orb)
		}
	}
	if _, err := a.check(orbText("Orb of Nothing", "1/20")); err == nil {
		t.Error("an orb nobody knows got an answer")
	}
}

func TestRates(t *testing.T) {
	var l []market
	page := `[{"league":"Runes","market_pair":["E","D"],"volume_traded":{"E":30000,"D":100}},
		{"league":"Runes","market_pair":["C","D"],"volume_traded":{"C":1000,"D":20}},
		{"league":"Runes","market_pair":["E","T"],"volume_traded":{"E":10,"T":400}},
		{"league":"Runes","market_pair":["E","Z"],"volume_traded":{"E":0,"Z":0}},
		{"league":"Standard","market_pair":["E","D"],"volume_traded":{"E":5,"D":100}}]`
	page = regexp.MustCompile(`"([EDCTZ])"`).ReplaceAllStringFunc(page, func(s string) string {
		return `"` + map[string]string{"E": exaltedID, "D": divineID, "C": chaosID, "T": "transmute", "Z": "zero"}[s[1:2]] + `"`
	})
	if err := json.Unmarshal([]byte(page), &l); err != nil {
		t.Fatal(err)
	}
	r := readRates(l, "Runes")
	for id, want := range map[string]float64{divineID: 300, chaosID: 6, "transmute": 0.025} {
		if math.Abs(r[id].Ex-want) > 0.001*want {
			t.Errorf("%s: %+v, not %v", id, r[id], want)
		}
	}
	if _, ok := r["zero"]; ok {
		t.Error("a pair nobody traded has a price")
	}
	seen := map[string]string{}
	for _, o := range orbs {
		id := orbID(o.name)
		if id == "" || seen[id] != "" {
			t.Errorf("%s has the id %q, like %q", o.name, id, seen[id])
		}
		seen[id] = o.name
	}
	if orbID("Greater Chaos Orb") != chaosID+"2" || orbID("Exalted Orb") != exaltedID || orbID("Unheard Thing") != "" {
		t.Error("wrong ids")
	}
	for _, c := range []struct {
		ex, divine float64
		want       string
	}{{600, 300, "2 Divine"}, {6.04, 300, "6 Exalted"}, {0.025, 300, "1 Exalted for 40"}, {5, 0, "5 Exalted"}} {
		if got := inOrbs(c.ex, c.divine); got != c.want {
			t.Errorf("%v: %q", c.ex, got)
		}
	}
	for _, ex := range []float64{0.004, 0.05, 0.33, 1.5, 6.1, 300} {
		give, get := wholeRatio(ex)
		if ex >= 0.05 && (give < 1 || get < 1 || math.Abs(float64(get)/float64(give)-ex) > ex/10) {
			t.Errorf("%v: %d for %d", ex, give, get)
		}
	}
}

func TestPace(t *testing.T) {
	a, _ := realApp(t, "10")
	a.tracking = true
	for _, c := range []struct {
		level int
		want  string
	}{{2, "Fight what you meet"}, {4, "on your way"}, {12, "Run through"}} {
		a.heroes[a.S.Hero].Level, a.area = c.level, "G1_4"
		p := a.pace()
		if p == nil || !strings.Contains(p.Text, c.want) || p.Slow != (c.level == 2) {
			t.Errorf("level %d in an area of %d: %+v", c.level, areas["G1_4"].Level, p)
		}
	}
	n := 0
	for id, x := range areas {
		if n += btoi(x.Level > 0); x.Level > 90 || x.Level > 0 && !regexp.MustCompile(`^G\d`).MatchString(id) {
			t.Error(id, x)
		}
	}
	if n < 60 {
		t.Error("levels are missing:", n)
	}
}

func TestFoes(t *testing.T) {
	a, _ := realApp(t, "30")
	seen := 0
	for id, g := range guides {
		for _, f := range a.foes(id) {
			seen++
			if !slices.ContainsFunc(g.Bosses, func(b struct{ Name, Where, Tip string }) bool { return b.Name == f.Name }) || f.Bring != "" && bases[f.Bring].Level > 30 {
				t.Errorf("%s: %+v", id, f)
			}
		}
	}
	if seen == 0 {
		t.Error("no boss got a check")
	}
}

func TestWelcomeBack(t *testing.T) {
	a, _ := realApp(t, "10")
	a.tracking = true
	if a.welcomeBack(3600); a.recap != nil {
		t.Error("an hour away isn't a long break")
	}
	a.S.Goals = map[string]string{a.S.Hero: "Find better boots"}
	if a.welcomeBack(3 * 24 * 3600); a.recap == nil || a.recap.When != "3 days ago" || a.recap.Goal != "Find better boots" {
		t.Errorf("%+v", a.recap)
	}
}

func TestGoalAndNotes(t *testing.T) {
	a, _ := realApp(t, "10")
	do := func(r request) {
		t.Helper()
		if _, err := a.do(r); err != nil {
			t.Fatal(err)
		}
	}
	do(request{Action: "goal", Text: "Find better boots", Page: "Old"})
	if v := a.view(); v["goal"] != "Find better boots" || v["goalWhy"] != "Old" {
		t.Error(v["goal"], v["goalWhy"])
	}
	if do(request{Action: "goal"}); a.view()["goal"] != "" {
		t.Error("the goal stays")
	}
	a.area = "G1_4"
	do(request{Action: "place", Text: "  chest behind the tree "})
	if a.placeNote() != "chest behind the tree" {
		t.Error(a.placeNote())
	}
	if a.area = "G1_5"; a.placeNote() != "" {
		t.Error("the note is in another area too")
	}
	a.area = "G1_4"
	if do(request{Action: "place"}); len(a.S.Places) != 0 {
		t.Error(a.S.Places)
	}
	for _, w := range []string{"near", "wide", "", "junk"} {
		if do(request{Action: "width", Text: w}); a.S.Width != w && w != "junk" || w == "junk" && a.S.Width != "" {
			t.Error(w, a.S.Width)
		}
	}
	if _, err := a.do(request{Action: "deep", Text: "unique", ID: "Nowhere"}); err == nil {
		t.Error("a slot that isn't there")
	}
}

func TestSummary(t *testing.T) {
	a, _ := realApp(t, "10")
	if _, err := a.check(item("Wands", "Magic", "Withered Wand", "+1 to Level of all Chaos Spell Skills")); err != nil {
		t.Fatal(err)
	}
	a.use()
	s := a.summary()
	if !strings.Contains(s, "Withered Wand") || !strings.Contains(s, "evel 10") || strings.Contains(s, a.S.Hero) {
		t.Error(s)
	}
}

func TestMapExtras(t *testing.T) {
	a, _ := realApp(t, "80")
	crit, dmg := "Monsters have 280(260-300)% increased Critical Hit Chance", "Monsters have +28(26-30)% to Critical Damage Bonus"
	if _, err := a.check(waystone("15", "2", crit, dmg)); err != nil {
		t.Fatal(err)
	}
	if len(a.mapped.Together) == 0 {
		t.Errorf("a deadly pair isn't named: %+v", a.mapped.Lines)
	}
	line := a.mapped.Lines[0].Text
	for _, mark := range []string{"fine", "bad", ""} {
		if _, err := a.do(request{Action: "mark", ID: line, Text: mark}); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(a.mapped.Lines, func(l Line) bool { return l.Text == line })
		if i < 0 || a.mapped.Lines[i].Own != mark {
			t.Errorf("%q: %+v", mark, a.mapped.Lines)
		}
	}
	d := Diary{Maps: []MapRun{{Lines: []string{"a", "b"}, Deaths: 2}, {Lines: []string{"a"}}, {Lines: []string{"c"}}}}
	if l := d.deadly(); len(l) != 2 || l[0].Line != "b" || l[1] != (deadlyView{"a", 2, 2}) {
		t.Errorf("%+v", l)
	}
}

func TestRewardTotals(t *testing.T) {
	a, _ := realApp(t, "30")
	a.act = 3
	_, before := a.rewardTotals()
	if len(before) == 0 {
		t.Fatal("nothing left to get in act 3")
	}
	for _, l := range a.trials() {
		if l.Done || l.Text == "" {
			t.Errorf("%+v", l)
		}
	}
}

// The best thing to do comes first, and every row says what to do and why.
func TestFixes(t *testing.T) {
	a := ready(t)
	l := a.fixes(nil)
	for _, f := range l {
		if f.Title == "" || f.Why == "" || f.Tab == "" || strings.Contains(f.Title+f.Why+f.Says, "%!") {
			t.Errorf("%+v", f)
		}
	}
	if !slices.IsSortedFunc(l, func(x, y Fix) int { return -btoi(x.value > y.value) + btoi(x.value < y.value) }) {
		t.Error("not the best first")
	}
}
