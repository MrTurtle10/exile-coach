package main

import (
	"strings"
	"testing"
)

// TestRewardsFromLog checks that a permanent reward in the log ticks the right one, and that chat can't.
func TestRewardsFromLog(t *testing.T) {
	a, log := realApp(t, "3")
	a.S.Build.Quests = nil // use the app's own list
	done := func(area, name string) bool {
		for _, q := range a.S.Build.quests() {
			if q.Area == area && strings.Contains(q.Name, name) {
				return a.S.Visited[q.key()]
			}
		}
		t.Fatal("no reward in ", area)
		return false
	}
	a.feed(t, log, `Generating level 2 area "G1_2" with seed 1`,
		`#Troll: ] : `+a.S.Hero+` has received +10% to [Resistances|Cold Resistance].`,
		`Someone: `+a.S.Hero+` has received +10% to [Resistances|Cold Resistance].`,
		`: Friend has received +10% to [Resistances|Cold Resistance].`,
		`: `+a.S.Hero+` has lost +10% to [Resistances|Cold Resistance].`)
	if done("Clearfell", "Beira") {
		t.Fatal("chat, a friend or a lost bonus ticked a reward")
	}
	a.feed(t, log, `: `+a.S.Hero+` has received +10% to [Resistances|Cold Resistance].`)
	if !done("Clearfell", "Beira") {
		t.Fatal("the reward wasn't ticked")
	}
	// Unticked by hand: it stays that way, also when the log is read again.
	for _, q := range a.S.Build.quests() {
		if q.Area == "Clearfell" {
			a.do(request{Action: "quest", ID: q.key()})
		}
	}
	a.replay()
	if done("Clearfell", "Beira") {
		t.Error("the app ticked it again")
	}
}

// TestRewardArea checks rewards with the same text in more than one area.
func TestRewardArea(t *testing.T) {
	a, _ := realApp(t, "3")
	a.S.Build.Quests = nil
	const points = "2 Weapon Set Passive Skill Points"
	been := func(names ...string) {
		a.S.Visited = map[string]bool{}
		for _, n := range names {
			a.S.Visited[a.S.Hero+"|"+n] = true
		}
	}
	at := func(area, text string) (string, bool) {
		for id, ar := range areas {
			if ar.Name == area && campaignRe.MatchString(id) {
				a.area = id
			}
		}
		q, unsure := a.rewardFor(text)
		if q == nil {
			return "", unsure
		}
		return q.Area, unsure
	}
	been("Hunting Grounds", "Ogham Farmlands")
	if got, _ := at("Ogham Farmlands", points); got != "Ogham Farmlands" {
		t.Error("here:", got)
	}
	if got, unsure := at("Clearfell", points); got != "" || !unsure {
		t.Error("two could be it:", got, unsure)
	}
	been("Hunting Grounds")
	if got, _ := at("Clearfell", points); got != "Hunting Grounds" {
		t.Error("only one could be it:", got)
	}
	been()
	if got, unsure := at("Clearfell", points); got != "" || unsure {
		t.Error("no area seen yet:", got, unsure)
	}
	if got, _ := at("Valley of the Titans", "+1 Charm Slot"); got != "Valley of the Titans" {
		t.Error("part of a reward:", got)
	}
	been("The Venom Crypts")
	if got, _ := at("Jungle Ruins", "15% increased Mana Regeneration Rate"); got != "The Venom Crypts" {
		t.Error("a reward you pick:", got)
	}
	if got, _ := at("Jungle Ruins", "a Passive Skill Point"); got != "" {
		t.Error("an ordinary point:", got)
	}
}

func TestIsThisYou(t *testing.T) {
	a, log := realApp(t, "20")
	me := a.S.Hero
	a.feed(t, log, `: Friend has joined the area.`, `: Friend (Monk) is now level 31`)
	if a.newHero != "" {
		t.Error("asked about a player who joined")
	}
	a.feed(t, log, `: Other (Monk) is now level 31`)
	if a.newHero != "Other" || !a.tracking || a.S.Hero != me {
		t.Error("a new name wasn't asked about, or following stopped", a.newHero, a.tracking)
	}
	a.do(request{Action: "resume"})
	a.feed(t, log, `: Other (Monk) is now level 32`)
	a.replay()
	if a.newHero != "" || !contains(a.S.NotMe, "Other") {
		t.Error("asked again")
	}
	a.do(request{Action: "hero", Text: "Other"})
	if a.S.Hero != "Other" || contains(a.S.NotMe, "Other") {
		t.Error("you may change your mind")
	}
}

func TestWrongGuess(t *testing.T) {
	a, log := realApp(t, "20")
	a.feed(t, log, `: Pal (Witch) is now level 40`)
	a.S.Hero, a.S.Guess, a.newHero = "", "", ""
	a.replay()
	if a.S.Hero != "Pal" || a.S.Guess != "Pal" {
		t.Fatal("guessed", a.S.Hero, a.S.Guess)
	}
	a.do(request{Action: "notme"})
	if a.S.Hero == "Pal" || a.S.Hero == "" {
		t.Error("the next guess is", a.S.Hero)
	}
	a.do(request{Action: "itsme"})
	if a.S.Guess != "" {
		t.Error("still asking")
	}
}

func TestLaterGems(t *testing.T) {
	a := ready(t)
	i := a.stageIndex()
	have := map[string]bool{}
	for _, g := range a.S.Build.Stages[i].Gems {
		have[g.Name] = true
		if w := a.gemWhen(g.Name); (w == "now") != (opensAt(g.Name) <= a.level()) {
			t.Error(g.Name, w)
		}
	}
	l := a.laterGems(i)
	if len(l) == 0 && i+1 < len(a.S.Build.Stages) {
		t.Error("nothing for later")
	}
	for _, g := range l {
		if have[g.Name] || g.Part == "" {
			t.Error(g)
		}
		have[g.Name] = true
	}
}

// TestOldRewards checks that rewards logged before an update from an older version are ticked too.
func TestOldRewards(t *testing.T) {
	a, log := realApp(t, "3")
	a.S.Build.Quests = nil
	a.feed(t, log, `Generating level 2 area "G1_2" with seed 1`, `: `+a.S.Hero+` has received +10% to [Resistances|Cold Resistance].`)
	for k := range a.S.Visited {
		if strings.HasPrefix(k, "done|") || strings.HasPrefix(k, "log|") {
			delete(a.S.Visited, k)
		}
	}
	a.S.Snap = a.snapshot()
	b := &App{S: a.S}
	b.fill()
	b.start()
	n := 0
	for k := range b.S.Visited {
		if strings.HasPrefix(k, "done|") {
			n++
		}
	}
	if n != 1 {
		t.Error("ticked", n)
	}
}
