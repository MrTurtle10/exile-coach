package main

import (
	"strings"
	"testing"
)

// A gem starts with two support sockets, so a third support waits for a Jeweller's Orb.
func TestSupportSockets(t *testing.T) {
	a, _ := realApp(t, "20")
	skill, third := "", ""
	st := &a.S.Build.Stages[a.stageIndex()]
	st.Gems = []Gem{{Name: "Bonestorm", Supports: []string{"Zenith I", "Considered Casting", "Burgeon I"}}}
	for _, g := range st.Gems {
		if len(g.Supports) >= 3 {
			skill, third = g.Name, g.Supports[2]
			for _, s := range g.Supports[:2] {
				a.do(request{Action: "gem", ID: g.Name + "+" + s, On: true})
			}
			break
		}
	}
	if skill == "" {
		t.Fatal("no skill with three supports")
	}
	if ok, _ := a.room(skill, third); ok || a.sockets(skill) != 2 {
		t.Errorf("%s has room for %s in %d sockets", skill, third, a.sockets(skill))
	}
	if r := a.judgeGem(&copiedGem{name: third}, a.stageIndex()); r.Verdict == "Use it" && !strings.Contains(strings.Join(r.Setup, ""), "place of") && strings.HasPrefix(r.Key, skill+"+") {
		t.Errorf("%+v", r)
	}
	if s := a.socketMore("Lesser Jeweller's Orb"); !strings.Contains(s, skill) || !strings.Contains(s, third) {
		t.Error(s)
	}
	a.do(request{Action: "sockets", ID: skill, Text: "3"})
	if ok, _ := a.room(skill, third); !ok || a.socketMore("Lesser Jeweller's Orb") != "" {
		t.Error("the third socket isn't used")
	}
	a.do(request{Action: "gem", ID: skill + "+" + third, On: true})
	if ok, _ := a.room(skill, "Some Other Support"); ok || !strings.Contains(a.noRoom(skill), "Greater") {
		t.Error(a.noRoom(skill))
	}
}

// A bigger tier takes the place of the one you have, so it needs no socket of its own.
func TestSupportTakesPlace(t *testing.T) {
	a, _ := realApp(t, "20")
	a.S.Gems["Essence Drain+Swift Affliction I"], a.S.Gems["Essence Drain+Zenith I"] = true, true
	if ok, instead := a.room("Essence Drain", "Swift Affliction II"); !ok || instead != "Swift Affliction I" {
		t.Error(ok, instead)
	}
}
