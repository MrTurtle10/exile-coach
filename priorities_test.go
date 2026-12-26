package main

import "testing"

func TestSmallStatsStaySmall(t *testing.T) {
	b := &Build{Class: "Witch", Stages: []Stage{{Title: "ACT 1", Act: 1, Gems: []Gem{{Name: "Contagion"}, {Name: "Essence Drain"}},
		Gear: []Gear{{Slot: "Left ring", Class: "ring", Name: "Prismatic Ring", Mods: []string{"+80 to maximum Life", "+16% to Cold Resistance", "+35 to maximum Mana"}}}}}}
	p := newProfile(b, 0, nil, 20)
	if l := p.readLine("60% increased Mana Regeneration Rate", 0.3); l.Rank != 1 || l.Level == "good" {
		t.Errorf("mana regeneration should be minor: %+v", l)
	}
	ring := func(name string, mods ...string) Item {
		return Item{Class: "Rings", Rarity: "Rare", Name: name, Base: "Prismatic Ring", Mods: mods}
	}
	life := ring("Life", "+50 to maximum Life")
	small := ring("Small", "+90 to maximum Mana", "60% increased Mana Regeneration Rate", "18% increased Rarity of Items found", "9 Life Regeneration per second", "+15 to Strength")
	r, err := judge(small, b, 0, map[string]Item{"Left ring": life}, 20)
	if err != nil || r.Swap != "keep" {
		t.Errorf("five minor stats beat life: %+v %v", r, err)
	}
	last := 9
	for _, x := range r.Pairs {
		if x.Way != "" && x.Rank > last {
			t.Errorf("a big stat is listed under a small one: %+v", r.Pairs)
		}
		if x.Way != "" {
			last = x.Rank
		}
	}
}
