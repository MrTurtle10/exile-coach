package main

import (
	"math"
	"strings"
	"testing"
)

func fresh(level, stage int) attrState {
	return attrState{level, stage, func(string) bool { return false }, func(string) string { return "" }, nil, nil, nil}
}

func TestSumAttrs(t *testing.T) {
	var plus, percent three
	sumAttrs([]string{"+8(5-8) to Strength", "+10 to Strength and Dexterity", "+5 to all Attributes (implicit)", "6% increased Intelligence", "3% increased Attributes",
		"+2 to Stun Threshold per Strength", "+5 to any Attribute", "+20 to maximum Life"}, &plus, &percent)
	if plus != (three{23, 15, 5}) || percent != (three{3, 3, 9}) {
		t.Error(plus, percent)
	}
}

// The same numbers as the game shows for gems of these levels, by Path of Building 2's formula.
func TestGemAttr(t *testing.T) {
	for _, c := range []struct {
		level       int
		share, want float64
	}{{1, 100, 0}, {10, 100, 21}, {90, 100, 157}, {10, 50, 13}, {90, 50, 86}, {90, 0, 0}} {
		if got := gemAttr(c.level, c.share); got != c.want {
			t.Errorf("level %d at %.0f%%: %.0f, want %.0f", c.level, c.share, got, c.want)
		}
	}
}

// Every class gets a plan for every attribute point, and the plan adds up.
func TestAttributesEveryClass(t *testing.T) {
	for class, usual := range mainAttribute {
		b := attrBuild(class, 24)
		p := b.attributes(fresh(1, 0))
		points := 0
		for _, r := range p.Rows {
			points += r.Points
		}
		n := 0
		for _, id := range b.Stages[1].Main {
			if isAttr(id) {
				n++
				if x := p.ByID[id]; !contains(attrNames[:], x.Pick) || x.Why == "" {
					t.Error(class, id, x)
				}
			}
		}
		if n < 3 || points != n {
			t.Errorf("%s: %d points planned for %d", class, points, n)
		}
		if attrNames[b.mainAttr()] != usual {
			t.Errorf("%s without gems: %s", class, attrNames[b.mainAttr()])
		}
	}
}

// attrBuild is a build of two stages that walks from the class's start past attribute points.
func attrBuild(class string, long int) *Build {
	queue, seen, ids := []string{}, map[string]bool{}, []string{}
	for id, p := range passives {
		if contains(p.Start, class) && p.Ascend == "" {
			queue, seen[id] = append(queue, p.Adj...), true
		}
	}
	attrs := 0
	for len(queue) > 0 && (len(ids) < long || attrs < 6) {
		id := queue[0]
		queue = queue[1:]
		if p := passives[id]; !seen[id] && p.Ascend == "" && len(p.Start) == 0 {
			seen[id] = true
			ids = append(ids, id)
			queue = append(queue, p.Adj...)
			if isAttr(id) {
				attrs++
			}
		}
	}
	return &Build{Class: class, Stages: []Stage{{Title: "Act 1", Act: 1, Main: ids}, {Title: "Endgame", Main: ids}}}
}

// A need that goes away gets a hint about gear, and no point.
func TestAttributesLongTerm(t *testing.T) {
	b := attrBuild("Witch", 24)
	b.Stages[0].Gems = []Gem{{Name: "Volcano"}, {Name: "Contagion"}, {Name: "Essence Drain", Supports: []string{"Swift Affliction I", "Chain I"}}}
	b.Stages[1].Gems = []Gem{{Name: "Essence Drain", Supports: []string{"Swift Affliction II", "Chain III"}}, {Name: "Contagion"}}
	p := b.attributes(fresh(14, 0))
	dex := 0
	for id, x := range p.ByID {
		switch x.Pick {
		case "Strength":
			t.Error("a point for Volcano, which goes away:", id, x)
		case "Dexterity":
			dex++
			if !strings.Contains(x.Why, "Swift Affliction I and Chain I together need 10. You have 7.") {
				t.Error(x.Why)
			}
		}
	}
	if dex != 1 {
		t.Error("want one point of dexterity for two green supports, got", dex)
	}
	for _, r := range p.Rows {
		if r.Name == "Strength" && !strings.HasPrefix(r.Brief, "Volcano needs") || r.Name == "Dexterity" && r.Short == "" {
			t.Errorf("%+v", r)
		}
	}

	// The guide's own pick wins, and a ring makes the point free for the main attribute.
	id := ""
	for _, n := range b.Stages[1].Main {
		if isAttr(n) {
			id = n
			break
		}
	}
	b.Stages[1].pick(id, "str")
	if x := b.attributes(fresh(14, 0)).ByID[id]; x.Pick != "Strength" || !strings.Contains(x.Why, "guide") {
		t.Error(x)
	}
	b.Stages[1].Picks = nil
	b.Stages[1].pick(id, "any")
	st := fresh(14, 0)
	st.worn = []string{"+10 to Dexterity"}
	if x := b.attributes(st).ByID[id]; b.Stages[1].Picks != nil || x.Pick != "Intelligence" {
		t.Error(x)
	}
}

// What you say you picked is kept, counts, and doesn't change with later advice.
func TestAttributePicked(t *testing.T) {
	a := newApp(t.TempDir())
	b := attrBuild("Witch", 24)
	b.Aliases = map[string]string{}
	b.Stages[1].Gems = []Gem{{Name: "Contagion", Supports: []string{"Swift Affliction II", "Chain III"}}}
	a.S.Build, a.S.Hero, a.heroes["Me"] = b, "Me", &Hero{Name: "Me", Class: "Witch", Level: 12}
	id := ""
	for _, n := range b.Stages[0].Main {
		a.S.Fixed[n] = true
		if isAttr(n) {
			id = n
			break
		}
	}
	name := func() string { return a.points(a.attrPlan(), []string{id}, false)[0].Name }
	if name() != "Attribute: Intelligence" { // taken before the app gave advice
		t.Error(name())
	}
	before := a.attrPlan().Rows
	a.do(request{Action: "attribute", ID: id, Text: "Dexterity"})
	a.do(request{Action: "attribute", ID: id, Text: "Luck"})
	if name() != "Attribute: Dexterity" {
		t.Error(name())
	}
	for i, r := range a.attrPlan().Rows {
		if want := before[i].Have + map[string]float64{"Dexterity": 5, "Intelligence": -5}[r.Name]; math.Abs(r.Have-want) > 0.1 {
			t.Error(r.Name, r.Have, want)
		}
	}
	char, _ := a.character()
	if picks := char["attribute"].(map[string]string); picks[id] != "Dexterity" || picks["default"] != "Intelligence" {
		t.Error(picks)
	}
	// The advice of the moment counts when you take a point.
	a.S.Fixed[id] = false
	want := a.attrPlan().ByID[id].Pick
	a.S.Fixed[id] = true
	if a.tookAttr(id) != want {
		t.Error(a.tookAttr(id), want)
	}
}

func TestGuidePicks(t *testing.T) {
	raw := `<PathOfBuilding2><Build className="Witch" ascendClassName="Lich"/><Tree activeSpec="1"><Spec nodes="4739,56935,57710,53975"><Overrides><AttributeOverride strNodes="" dexNodes="57710" intNodes="56935"/></Overrides></Spec></Tree></PathOfBuilding2>`
	b, err := parsePoB([]byte(raw))
	if err != nil || b.Stages[0].Picks["57710"] != "Dexterity" || b.Stages[0].Picks["56935"] != "Intelligence" {
		t.Fatal(b, err)
	}
	s := parseStage(&Build{Aliases: map[string]string{}}, obj{"passiveTree": obj{"attributeNodes": []any{obj{"attribute": "any", "nodeSlug": "node-56935"}, obj{"attribute": "int", "nodeSlug": "node-57710"}}}}, "Act 1")
	if len(s.Picks) != 1 || s.Picks["57710"] != "Intelligence" {
		t.Error(s.Picks)
	}
}
