package main

import (
	"slices"
	"strings"
	"testing"
)

func TestSupportsFit(t *testing.T) {
	if len(fitting.Skills) < 500 || len(fitting.Supports) < 600 {
		t.Fatal(len(fitting.Skills), len(fitting.Supports))
	}
	for skill := range fitting.Skills {
		if !hasLevels(skill) {
			t.Error("no skill gem is called", skill)
		}
	}
	for _, n := range fitting.Supports {
		if gemKinds[n].Kind != "support" || gemText[n] == "" {
			t.Error("nothing is known about", n)
		}
	}
	for _, c := range []struct {
		skill, support string
		fits           bool
	}{{"Chaos Bolt", "Zenith I", true}, {"Contagion", "Zenith I", true}, {"Boneshatter", "Zenith I", false}, {"Fireball", "Chain I", true}, {"Raise Zombie", "Zenith I", false}} {
		if contains(supportsOf(c.skill), c.support) != c.fits {
			t.Error(c)
		}
	}
}

func TestOwnSupports(t *testing.T) {
	a, _ := realApp(t, "10")
	if _, err := a.check(item("Wands", "Magic", "Withered Wand", "Grants Skill: Level 3 Chaos Bolt")); err != nil {
		t.Fatal(err)
	}
	a.use()
	do := func(r request) any {
		t.Helper()
		v, err := a.do(r)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	do(request{Action: "gem", ID: "Chaos Bolt+Zenith I", On: true})
	extra := func() []extraSkill { return a.extraSkills(a.S.Build.Stages[a.stageIndex()]) }
	if x := extra(); len(x) != 1 || len(x[0].Own) != 1 || x[0].Own[0].Name != "Zenith I" || a.S.Gems["Chaos Bolt"] {
		t.Fatalf("%+v", x)
	}
	char, _ := a.character()
	if g := char["granted"].([]obj); len(g) != 1 || g[0]["name"] != "Chaos Bolt" || !slices.Equal(g[0]["supports"].([]string), []string{"Zenith I"}) {
		t.Error("the calculator doesn't get it", char["granted"])
	}
	if char["config"].(obj)["conditionFullMana"] != true {
		t.Error("Zenith isn't counted, as the game does")
	}

	// A better tier takes the place of the old one.
	do(request{Action: "gem", ID: "Chaos Bolt+Zenith II", On: true})
	if in := a.socketed("Chaos Bolt"); !slices.Equal(in, []string{"Zenith II"}) {
		t.Error(in)
	}

	// The list has what fits, not what is in it already, and what you can cut now comes first.
	do(request{Action: "supports", ID: "Chaos Bolt"})
	rows := a.fitView()["rows"].([]fitRow)
	late := false
	for _, r := range rows {
		if r.Name == "Zenith II" || r.Now && late || r.Now != a.canCut(r.Name) {
			t.Error(r)
		}
		late = late || !r.Now
	}
	if len(rows) < 100 || !rows[0].Now {
		t.Error(len(rows), rows[0])
	}
	for _, c := range a.candidates("Chaos Bolt") {
		if c.Name == "Zenith I" {
			t.Error("a lower tier of what you have is offered")
		}
	}
	do(request{Action: "supports", ID: "nonsense"})
	if a.fitView() != nil {
		t.Error("the list didn't close")
	}

	// A guide's own supports aren't yours, and yours don't go into its plan.
	g := a.S.Build.Stages[a.stageIndex()].Gems[0]
	do(request{Action: "gem", ID: g.Name, On: true})
	do(request{Action: "gem", ID: g.Name + "+" + g.Supports[0], On: true})
	if own := a.ownSupports(g.Name); len(own) > 0 {
		t.Error(own)
	}

	// They count for the attributes you need now, but a skill from a wand asks for none itself.
	for _, x := range a.ownGems() {
		if x.Name == "Chaos Bolt" && x.Set != fromGear {
			t.Error(x)
		}
	}
	st := Stage{Gems: []Gem{{Name: "Chaos Bolt", Set: fromGear, Supports: []string{"Zenith I"}}}}
	if n := st.needsAt(50, func(string) bool { return true }); n[2].N != perSupport {
		t.Error(n)
	}
}

func TestAddSkill(t *testing.T) {
	a, _ := realApp(t, "10")
	found := a.findSkill("fireb")
	if len(found) == 0 || found[0].Name != "Fireball" {
		t.Fatal(found)
	}
	if len(a.findSkill("f")) > 0 || len(a.findSkill(a.S.Build.Stages[a.stageIndex()].Gems[0].Name)) > 0 {
		t.Error("too short a text, or a skill of the guide, gives an answer")
	}
	if _, err := a.do(request{Action: "addskill", ID: "Fireball"}); err != nil {
		t.Fatal(err)
	}
	x := a.extraSkills(a.S.Build.Stages[a.stageIndex()])
	if len(x) != 1 || x[0].Name != "Fireball" || len(a.findSkill("fireball")) > 0 {
		t.Errorf("%+v", x)
	}
	char, _ := a.character()
	if !a.usesSkill(char, "Fireball") {
		t.Error("the calculator doesn't get it")
	}
	a.do(request{Action: "addskill", ID: "Nonsense"})
	if a.S.Gems["Nonsense"] {
		t.Error("a made-up skill was added")
	}
}

func TestCatch(t *testing.T) {
	for n, want := range map[string]bool{"Hourglass": true, "Minion Pact I": true, "Zenith I": false, "Controlled Destruction": false, "Rapid Casting I": false} {
		if hasCatch.MatchString(gemText[n]) != want {
			t.Error(n)
		}
	}
}

func TestOptionalSupport(t *testing.T) {
	a, _ := realApp(t, "10")
	a.S.Gems["Fireball"] = true
	a.check(item("Support Gems", "Gem", "Controlled Destruction", "Support, Spell"))
	if a.gem == nil || a.gem.Verdict == "Skip" || a.gem.Verdict == "Optional" && !strings.Contains(a.gem.Reason, "Fireball") {
		t.Errorf("%+v", a.gem)
	}
}
