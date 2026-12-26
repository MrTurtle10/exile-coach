package main

import "testing"

// The hints open by themselves only in the newest area, not when you walk back through an old one.
func TestAreaGuide(t *testing.T) {
	for id, g := range guides {
		if areas[id].Name == "" || g.Way == "" {
			t.Errorf("%s has no name or no way: %+v", id, g)
		}
	}
	a, log := realApp(t, "10")
	enter := func(id, level string) *areaView {
		t.Helper()
		a.feed(t, log, `Generating level `+level+` area "`+id+`" with seed 1`)
		return a.areaGuide()
	}
	if g := enter("G1_7", "7"); g == nil || !g.New {
		t.Fatalf("%+v", g)
	}
	if g := enter("G1_8", "8"); !g.New || len(g.Bosses) != 1 {
		t.Errorf("%+v", g)
	}
	if g := enter("G1_7", "7"); g.New {
		t.Error("an area you walk back through shows as new")
	}
	if g := enter("G1_town", "15"); g != nil {
		t.Errorf("%+v", g)
	}
	if g := enter("G1_8", "8"); !g.New {
		t.Error("the newest area should stay new after a trip to town")
	}
}
