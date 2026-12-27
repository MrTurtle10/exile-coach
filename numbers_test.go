package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func sums(t *testing.T, text string) (s Sums) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		t.Fatal(err)
	}
	return
}

func TestReadsSkills(t *testing.T) {
	s := sums(t, `{"skills":[
		{"name":"Staggering Palm","set":"","dps":0,"perUse":321.3,"count":2.5,"notes":["This skill is counted per use, not per second."]},
		{"name":"Staggering Palm","set":"","dps":204.9},
		{"name":"Fire Trap","set":"","dps":214.3,"perUse":1432,"notes":["This skill is counted per use, not per second."]},
		{"name":"Blade Vortex","set":"","unknown":true,"perUse":7,"notes":["It can't be used: Main Hand weapon is not usable with this skill"]},
		{"name":"Despair","set":"","unknown":true}],
		"stats":{"life":100},"warnings":["3 of your passive points are not on this version of the tree, so they are not counted.",
		"1 of your passive points are not on this version of the tree, so they are not counted.",
		"You have 7 Strength, but Grim Test needs 41. The numbers act as if you had it.", "Grim Bow can't be held with your other weapon, so it is not counted."]}`)
	if len(s.Skills) != 4 || !s.Skills[0].PerUse || *s.Skills[0].DPS != 321.3 || s.Skills[0].Count != 2 {
		t.Errorf("a skill counted per use: %+v", s.Skills)
	}
	if x := s.Skills[1]; x.PerUse || *x.DPS != 214.3 || len(x.Notes) != 0 {
		t.Errorf("a skill with both numbers: %+v", x)
	}
	if s.Skills[2].DPS != nil || s.Skills[3].DPS != nil {
		t.Error("a skill you can't use has a number")
	}
	for i, want := range []string{"3 of your passive points aren't connected", "1 of your passive points isn't connected", "You may be short of Strength. I count 7, and Grim Test needs 41.", "Grim Bow can't be held together", "Blade Vortex doesn't work with"} {
		if i >= len(s.Warnings) || !strings.HasPrefix(s.Warnings[i], want) {
			t.Errorf("warning %d should start with %q: %q", i, want, s.Warnings)
		}
	}
	if w := unarmed(s.Warnings); len(w) != 5 || !strings.HasPrefix(w[4], "Save your weapon") {
		t.Errorf("without a weapon: %q", w)
	}
}

// with is a character with these skills, in the order main, second, and so on.
func with(ehp float64, dps ...float64) Sums {
	s := Sums{Stats: map[string]float64{"ehp": ehp, "fireRes": 20, "coldRes": 20, "lightningRes": 20, "moveSpeed": 1}}
	for i, d := range dps {
		s.Skills = append(s.Skills, Skill{Name: fmt.Sprint("Skill ", i+1), DPS: &d})
	}
	return s
}

var firstThree = []string{"Skill 1", "Skill 2", "Skill 3"}

func TestChangesInWords(t *testing.T) {
	for _, x := range []struct {
		before, after Sums
		want          string
	}{
		{with(100, 50, 20), with(110, 60, 10), "[{Skill 1 damage 20} {Skill 2 damage -50} {survival 10}]"},
		{with(100, 0, 20), with(100, 60, 20), "[{Skill 2 damage 0} {Skill 1 damage New:} {survival 0}]"},
		{with(100), with(100), "[{survival 0}]"},
		{with(0, 0.01), with(100, 40), "[{Skill 1 damage 4000 times the} {survival 0}]"},
		{with(100, 50), with(100), "[{Skill 1 damage -100} {survival 0}]"},
		{with(100, 50, 40, 30, 20), with(100, 50, 40, 30, 90), "[{Skill 1 damage 0} {Skill 2 damage 0} {Skill 3 damage 0} {survival 0}]"},
	} {
		got := changes(x.before, x.after, firstThree, 3)
		if fmt.Sprint(got) != x.want {
			t.Errorf("%v, not %s", got, x.want)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Error(err)
		}
	}
	for _, v := range []float64{share(1, 0), share(0, 0), share(5, -3)} {
		if v != 0 || math.IsNaN(v) {
			t.Error("a share of nothing is", v)
		}
	}
}

// TestWeigh checks when the numbers may overrule the guide.
func TestWeigh(t *testing.T) {
	known := sure{full: true}
	stat := func(s Sums, name string, v float64) Sums { s.Stats[name] = v; return s }
	warned := func(s Sums, w string) Sums { s.Warnings = []string{w}; return s }
	granted := with(100, 50)
	granted.Skills[0].Granted = true
	for _, x := range []struct {
		what, swap, want string
		before, after    Sums
		sure             sure
		item             Item
	}{
		{"much less damage", "swap", "even", with(100, 50, 40), with(100, 40, 30), known, Item{}},
		{"much less damage, but far safer", "swap", "catch", with(100, 50), with(120, 40), known, Item{}},
		{"less damage that fixes a resistance", "swap", "catch", stat(with(100, 50), "coldRes", -40), with(100, 40), known, Item{}},
		{"only the smaller skill loses", "swap", "swap", with(100, 50, 40), with(100, 50, 20), known, Item{}},
		{"a skill that does nearly all your damage gains", "swap", "swap", with(100, 5, 90), with(100, 4, 120), known, Item{}},
		{"the guide's own unique", "swap", "swap", with(100, 50), with(100, 40), known, Item{Rarity: "Unique"}},
		{"the guide drops the skill soon", "swap", "swap", with(100, 50), with(100, 40), sure{full: true, leaving: []string{"Skill 1"}}, Item{}},
		{"the skill of a weapon", "swap", "swap", granted, with(100), known, Item{}},
		{"clearly more damage", "keep", "swap", with(100, 50, 40), with(100, 60, 50), known, Item{}},
		{"a little more damage", "keep", "keep", with(100, 50), with(100, 53), known, Item{}},
		{"more damage, less life", "keep", "keep", with(100, 50), with(90, 60), known, Item{}},
		{"more damage, a resistance ruined", "keep", "catch", with(100, 50), stat(with(100, 60), "fireRes", 5), known, Item{}},
		{"more damage, a resistance under its cap in maps", "keep", "catch", stat(with(100, 50), "fireRes", 75), stat(with(100, 60), "fireRes", 60), sure{full: true, mapping: true}, Item{}},
		{"the same in the campaign", "keep", "swap", stat(with(100, 50), "fireRes", 75), stat(with(100, 60), "fireRes", 60), known, Item{}},
		{"more damage, slower", "keep", "catch", with(100, 50), stat(with(100, 60), "moveSpeed", 0.9), known, Item{}},
		{"more damage, a buff lost", "keep", "keep", with(100, 50), stat(with(100, 60), "spiritLeft", -30), known, Item{}},
		{"more damage, a new problem", "keep", "keep", with(100, 50), warned(with(100, 60), "You may be short of Strength."), known, Item{}},
		{"more damage, and the off hand goes", "keep", "catch", with(100, 50), warned(with(100, 80), "Twig Focus"+inTheWay), known, Item{}},
		{"more damage, most gear unknown", "keep", "keep", with(100, 50), with(100, 60), sure{}, Item{}},
		{"you wear the guide's unique", "keep", "keep", with(100, 50), with(100, 60), sure{full: true, uniqueOn: true}, Item{}},
		{"far better than the guide's unique", "keep", "catch", with(100, 50), with(100, 70), sure{full: true, uniqueOn: true}, Item{}},
		{"much safer, the same damage", "keep", "swap", with(100, 50), with(115, 50), known, Item{}},
		{"a bit safer in maps", "keep", "swap", with(100, 50), with(115, 50), sure{full: true, mapping: true}, Item{}},
		{"clearly better in maps", "keep", "swap", with(100, 50), with(115, 55), sure{full: true, mapping: true}, Item{}},
		{"fits the guide, but far weaker now", "swap", "even", with(100, 50), with(75, 51), known, Item{}},
		{"more damage, but a resistance far too low", "keep", "keep", stat(with(100, 50), "fireRes", 30), stat(with(100, 60), "fireRes", -20), known, Item{}},
		{"a huge gain that costs some life", "keep", "catch", with(100, 50), with(80, 100), known, Item{}},
		{"a huge gain, half your life", "keep", "keep", with(100, 50), with(50, 100), known, Item{}},
		{"too little of an attribute", "swap", "later", with(100, 50), warned(with(100, 60), "You may be short of Strength. I count 7, and Steel Plate needs 45."), known, Item{}},
		{"short already, and no worse now", "keep", "swap", warned(with(100, 50), "You may be short of Strength. I count 7, and Old Hat needs 12."), warned(with(100, 60), "You may be short of Strength. I count 7, and New Hat needs 12."), known, Item{}},
		{"far better, with a line that can't be counted", "keep", "catch", with(100, 50), warned(with(100, 80), "New Hat: this line is not counted: Something"), known, Item{}},
		{"slightly worse all round", "swap", "even", with(100, 50), with(94, 50), known, Item{}},
		{"for a later level", "later", "later", with(100, 50), with(100, 90), known, Item{}},
		{"no damage skill yet", "swap", "swap", with(100), with(100), known, Item{}},
	} {
		r := &ItemReport{Item: x.item, Swap: x.swap, HasEquipped: true, Type: 100}
		weigh(r, x.before, x.after, firstThree, x.sure)
		if r.Swap != x.want || (r.Numbers+r.Reason != "") != (r.Swap != x.swap) {
			t.Errorf("%s: %s, not %s. %q", x.what, r.Swap, x.want, r.Reason+" "+r.Numbers)
		}
	}
	r := &ItemReport{Swap: "swap", HasEquipped: true}
	if weigh(r, with(100, 50), with(100), firstThree, known); !strings.Contains(r.Reason, "wouldn't work") {
		t.Error("a weapon the skill can't use:", r.Reason)
	}
}

func TestUseNumbers(t *testing.T) {
	for _, x := range []struct {
		name  string
		guide int
		gains []gain
		life  float64
		want  int
	}{
		{"Life", 3, nil, 5, 3}, {"Life", 3, nil, 1, 3}, {"Life", 2, nil, 20, 3}, {"Evasion", 0, nil, 5, 1}, {"Evasion", 0, nil, 30, 1},
		{"Spell damage", 1, []gain{{"Arc", 14}}, 0, 3}, {"Fire damage", 3, []gain{{"Arc", 0.6}}, 0, 1}, {"Fire damage", 1, []gain{{"Arc", 0}}, 0, 0},
		{"Minion damage", 3, []gain{{"Arc", 0}}, 0, 1}, {"Spirit", 2, []gain{{"Arc", 0}}, 0, 2}, {"Life", 3, []gain{{"Arc", -5}}, -0.6, 3},
	} {
		p := priority{Name: x.name, Rank: x.guide}
		if p.useNumbers(x.gains, x.life); p.Rank != x.want || p.Damage < 0 || p.Survival < 0 {
			t.Errorf("%+v: %+v", x, p)
		}
	}
	res := map[string]float64{"fireRes": 75, "coldRes": 40, "lightningRes": -10}
	for level, want := range map[int]string{5: "+9 to maximum Life", 25: "+30 to maximum Life", 50: "+60 to maximum Life", 92: "+60 to maximum Life"} {
		if got := rollAt("+60 to maximum Life", level, res); got != want {
			t.Errorf("level %d: %s, not %s", level, got, want)
		}
	}
	if got := rollAt(anyResist, 5, res); got != "+30% to Lightning Resistance" {
		t.Error("the lowest resistance counts, not", got)
	}
	for _, m := range []string{"+1 to Level of all Skills", "25% increased Spell Damage", "+30 to Spirit"} {
		if got := rollAt(m, 5, res); got != m {
			t.Error(m, "became", got)
		}
	}
	for worst, rank := range map[float64]int{80: 1, 70: 2, -10: 3} {
		p := priority{Rank: 2}
		if p.resists(map[string]float64{"fireRes": 90, "coldRes": worst, "lightningRes": 90}); p.Rank != rank {
			t.Errorf("resistance %v: rank %d", worst, p.Rank)
		}
	}
}

func TestGemsOfTheLastStage(t *testing.T) {
	a := newApp(t.TempDir())
	a.S.Build = &Build{Stages: []Stage{{Gems: []Gem{{Name: "Spark"}}}, {Gems: []Gem{{Name: "Arc"}}}, {Gems: []Gem{{Name: "Comet"}, {Name: "Arc"}}}}}
	names := func(i int) string {
		l, assumed := a.gemsHeld(i)
		out := fmt.Sprint(assumed)
		for _, g := range l {
			out += " " + g.Name
		}
		return out
	}
	if got := names(2); got != "true Comet Arc" {
		t.Error("nothing ticked:", got)
	}
	a.S.Gems["Spark"] = true
	if got := names(2); got != "false Spark" {
		t.Error("you still use Spark:", got)
	}
	a.S.Gems["Arc"] = true
	if got := names(2); got != "false Comet Arc" {
		t.Error("you moved on:", got)
	}
}

func TestOldItemText(t *testing.T) {
	for _, x := range []struct {
		it   Item
		want string
	}{
		{Item{Class: "Rings", Rarity: "Rare", Name: "Grim Loop, Iron Ring", Base: "Iron Ring", Mods: []string{"+45 to maximum Life"}}, "Rarity: Rare\nGrim Loop\nIron Ring\n---"},
		{Item{Class: "Rings", Rarity: "Magic", Name: "Hale Iron Ring", Base: "Iron Ring"}, "Rarity: Magic\nHale Iron Ring\n---"},
		{Item{Raw: "Item Class: Rings\r\nRarity: Rare\r\nYou cannot use this item. Its stats will be ignored\r\n--------\r\nGrim Loop\r\nIron Ring\r\n"}, "Rarity: Rare\r\nGrim Loop\r\nIron Ring"},
	} {
		if got := x.it.text(); !strings.Contains(got, x.want) {
			t.Errorf("%q", got)
		}
	}
}

// TestCounterChild is not a test. It stands in for the calculator below: an item with +N life gives N% more damage,
// and your life is your level. Every ninth question crashes it.
func TestCounterChild(t *testing.T) {
	if os.Getenv("EC_COUNTER") == "" {
		t.Skip("only for the test below")
	}
	n := 0
	for s := bufio.NewScanner(os.Stdin); s.Scan(); n++ {
		var q struct {
			ID         int
			Op, Item   string
			Char       struct{ Level int }
			Ids, Skill []string
		}
		json.Unmarshal(s.Bytes(), &q)
		time.Sleep(3 * time.Millisecond)
		if n == 9 && q.Op != "ping" {
			os.Exit(3)
		}
		one := func(dps int) string {
			return fmt.Sprintf(`"skills":[{"name":"Essence Drain","set":"","dps":%d}],"stats":{"life":%d,"ehp":100},"warnings":[]`, dps, q.Char.Level)
		}
		switch q.Op {
		case "swap":
			life := 0
			for _, l := range strings.Split(q.Item, "\n") {
				fmt.Sscanf(l, "+%d to maximum Life", &life)
			}
			fmt.Printf(`{"id":%d,"before":{%s},"after":{%s}}`+"\n", q.ID, one(100), one(100+life))
		case "nodes":
			fmt.Printf(`{"id":%d,"nodes":[{"id":"%s","taken":true,"skills":[{"name":"Essence Drain","percent":-9}],"stats":{}}]}`+"\n", q.ID, q.Ids[0])
		default:
			fmt.Printf(`{"id":%d,%s}`+"\n", q.ID, one(100))
		}
	}
	os.Exit(0)
}

// TestNumbersFit plays fast and carelessly while the calculator works, and looks at every state the page could get.
// Run it with -race.
func TestNumbersFit(t *testing.T) {
	t.Setenv("EC_COUNTER", "1")
	a := ready(t)
	a.sums.engine.command = func(string) (*exec.Cmd, error) { return exec.Command(os.Args[0], "-test.run=^TestCounterChild$"), nil }
	t.Cleanup(a.sums.engine.Stop)
	levels := map[string]int{"Tester": 20, "Other": 50, "Friend": 33}
	raw, _ := os.ReadFile("testdata/example.coach.json")
	heroes := func() { // the log would bring these back
		for n, l := range levels {
			a.heroes[n] = &Hero{Name: n, Class: map[bool]string{true: "Witch", false: "Warrior"}[n != "Friend"], Level: l}
		}
	}
	heroes()
	done := make(chan bool)
	go func() { a.keepCount(); close(done) }()
	wrong, seen, items := "", 0, 0
	look := func() time.Duration {
		begin := time.Now()
		a.mu.Lock()
		defer a.mu.Unlock()
		waited := time.Since(begin)
		b, err := json.Marshal(a.view())
		var v struct {
			Hero    string
			Item    *ItemReport
			Numbers struct {
				Sums *struct{ Stats map[string]float64 }
			}
		}
		if err == nil {
			err = json.Unmarshal(b, &v)
		}
		if err != nil {
			wrong = err.Error()
			return waited
		}
		if n := v.Numbers.Sums; n != nil {
			if seen++; int(n.Stats["life"]) != levels[v.Hero] {
				wrong = fmt.Sprintf("%s, level %d, sees the numbers of level %v", v.Hero, levels[v.Hero], n.Stats["life"])
			}
		}
		if v.Item != nil && len(v.Item.Damage) > 0 {
			life := 0
			fmt.Sscanf(v.Item.Item.Mods[0], "+%d", &life)
			if items++; v.Item.Damage[0].Change != float64(life) {
				wrong = fmt.Sprintf("an item with %d life shows %v", life, v.Item.Damage)
			}
		}
		return waited
	}
	act := func(r request) {
		if _, err := a.do(r); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
		a.mu.Lock()
		heroes()
		a.mu.Unlock()
	}
	act(request{Action: "looking", On: true})
	slowest := time.Duration(0)
	for i := range 30 {
		switch i % 15 {
		case 4:
			act(request{Action: "hero", Text: "Other"})
		case 8:
			act(request{Action: "hero", Text: "Friend"}) // a warrior, who can't follow this guide
		case 11:
			act(request{Action: "hero", Text: "Tester"})
		case 13:
			act(request{Action: "import", Page: string(raw)})
		case 14:
			act(request{Action: "gem", ID: "Essence Drain", On: i%2 == 0})
		default:
			act(request{Action: "item", Text: fmt.Sprintf("Item Class: Rings\nRarity: Magic\nIron Ring\n--------\nItem Level: 10\n--------\n+%d to maximum Life\n", i+1)})
		}
		for range 2 {
			slowest = max(slowest, look())
			time.Sleep(time.Duration(i%7) * time.Millisecond)
		}
	}
	act(request{Action: "hero", Text: "Tester"})
	act(request{Action: "item", Text: "Item Class: Rings\nRarity: Magic\nIron Ring\n--------\nItem Level: 10\n--------\n+7 to maximum Life\n"})
	calm := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.counted() && !a.sums.busy && len(a.last.Damage) > 0 && a.numbersView()["busy"] == false
	}
	for try := 0; !calm(); try++ {
		if time.Sleep(20 * time.Millisecond); try > 500 {
			t.Fatalf("it never finished: %+v", a.sums.problem)
		}
	}
	if look(); wrong != "" {
		t.Error(wrong)
	}
	act(request{Action: "calculator"}) // off
	act(request{Action: "item", Text: "Item Class: Rings\nRarity: Magic\nIron Ring\n--------\nItem Level: 10\n--------\n+8 to maximum Life\n"})
	time.Sleep(200 * time.Millisecond)
	a.mu.Lock()
	if a.counted() || a.sums.busy || a.last.Damage != nil || a.last.Counting || a.numbersView()["sums"] != nil {
		t.Errorf("turned off, it still counts: %+v", a.last)
	}
	a.mu.Unlock()
	a.sums.engine.mu.Lock()
	if a.sums.engine.run != nil {
		t.Error("turned off, the calculator still runs")
	}
	a.sums.engine.mu.Unlock()
	if _, err := a.exportCode(); err == nil {
		t.Error("turned off, it still answers")
	}
	act(request{Action: "calculator", On: true})
	act(request{Action: "calculator"})
	act(request{Action: "calculator", On: true})
	for try := 0; !calm(); try++ {
		if time.Sleep(20 * time.Millisecond); try > 500 {
			t.Fatalf("turned on again, it never finished: %+v", a.sums.problem)
		}
	}
	if look(); wrong != "" {
		t.Error(wrong)
	}
	if seen == 0 || items == 0 || slowest > time.Second {
		t.Errorf("%d totals and %d items seen. The slowest look took %v", seen, items, slowest)
	}
	if len(a.sums.points) != 0 {
		t.Error("a point you have shows what you'd lose:", a.sums.points)
	}
	close(a.sums.wake)
	<-done
}
