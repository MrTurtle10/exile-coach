package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGemLevels(t *testing.T) {
	for lv, want := range map[int]int{1: 1, 2: 1, 3: 2, 8: 3, 9: 3, 10: 4, 64: 15, 90: 20, 100: 20} {
		if got := gemCap(lv); got != want {
			t.Errorf("level %d: %d, want %d", lv, got, want)
		}
	}
	for _, x := range []struct{ written, needs, want int }{{3, 6, 3}, {4, 6, 3}, {1, 0, 1}, {0, 10, 4}} {
		if got := (&copiedGem{written: x.written, level: x.needs}).ownLevel(); got != x.want {
			t.Errorf("%+v: %d", x, got)
		}
	}
}

func TestLevelUpGem(t *testing.T) {
	a := &App{S: Saved{Hero: "Me", Stage: -1}, clients: map[chan string]bool{}}
	a.fill()
	a.reset()
	a.heroes["Me"] = &Hero{Name: "Me", Class: "Witch", Level: 8}
	a.S.Build = &Build{Class: "Witch", Stages: []Stage{{Title: "ACT 1", Gems: []Gem{{Name: "Contagion"}, {Name: "Essence Drain"}}}},
		Notes: []Note{{"ACT 1", "Skill Gems", "Skill Gem Level Priority:", "Essence Drain"}, {"ACT 1", "Skill Gems", "Skill Gem Level Priority:", "Contagion"}}}
	a.S.Gems["Contagion"], a.S.Gems["Essence Drain"] = true, true
	check := func(text, verdict string) {
		t.Helper()
		if err := a.checkGem(parseGem(text)); err != nil || a.gem.Verdict != verdict {
			t.Errorf("%v %+v", err, a.gem)
		}
	}
	const uncut = "Rarity: Currency\nUncut Skill Gem (Level 3)\n--------\nItem Level: 3"
	check(uncut, "Level up Essence Drain")
	check("Item Class: Skill Gems\nRarity: Gem\nEssence Drain\n--------\nLevel: 4\n3 Levels from Gem\n+1 Level from Global Modifiers\n--------\nRequires: Level 6, 14 Int", "You have it")
	check(uncut, "Level up Contagion")
	if l := a.gemLevels()["list"].([]levelRow); l[0] != (levelRow{"Essence Drain", 3, 1, true, false, nil, false}) || l[1].Name != "Contagion" {
		t.Errorf("%+v", l)
	}
	a.heroes["Me"].Level = 10 // the game shows 4 here, but the gem itself is 3 and can go up
	a.S.Gems["Contagion"] = false
	check("Item Class: Skill Gems\nRarity: Gem\nContagion\n--------\nLevel: 4\n3 Levels from Gem\n+1 Level from Global Modifiers\n--------\nRequires: Level 6, 14 Int\n--------\nSkills can be managed in the Skills Panel.", "Level it up")
	if !a.S.Gems["Contagion"] || !strings.HasPrefix(a.gem.Reason, "It's level 4 and can be level 5 now. Use an uncut skill gem of level 4") {
		t.Errorf("%+v", a.gem)
	}
	delete(a.S.GemLevels["Me"], "Contagion")
	a.heroes["Me"].Level = 8
	if opensAt("Bonestorm") != 14 || opensAt("Contagion") != 1 || opensAt("Chain I") != 1 {
		t.Error("wrong level to start a gem")
	}
	a.onLevel(10)
	found := false
	for _, x := range a.alerts {
		found = found || x.Title == "Your gems can now be level 4" && x.Text == "Start with Essence Drain. Use an uncut skill gem of level 4 on it."
	}
	if !found {
		t.Errorf("%+v", a.alerts)
	}
}

// Levels that older versions let you set by hand can be wrong, so the first start of a newer one drops them. Later starts don't.
func TestOldGemLevels(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"Hero":"Me","GemLevels":{"Me":{"Contagion":4}}}`), 0o600)
	a := newApp(dir)
	if len(a.S.GemLevels) != 0 || !a.S.GemsRead {
		t.Error("a level set by hand is still there")
	}
	a.noteGemLevel("Contagion", 3)
	a.save()
	if b := newApp(dir); b.S.GemLevels["Me"]["Contagion"] != 3 {
		t.Error("a level read from the game is gone", b.S.GemLevels)
	}
}

// The app sees a gem's level only when you check it, so after a few levels of your own it says that it may be old.
func TestGemLevelsGetOld(t *testing.T) {
	a, _ := realApp(t, "10")
	name := a.S.Build.Stages[a.stageIndex()].Gems[0].Name
	a.noteGemLevel(name, 1)
	old := func() bool {
		for _, x := range a.gemLevels()["list"].([]levelRow) {
			if x.Name == name {
				return x.Old
			}
		}
		t.Fatal("not listed", name)
		return false
	}
	if a.S.Gems[name] = true; old() {
		t.Error("old right away")
	}
	if a.heroes[a.S.Hero].Level += 3; !old() {
		t.Error("not old after three levels")
	}
	if a.noteGemLevel(name, 2); old() {
		t.Error("still old after a new look")
	}
}

func TestExtraSkills(t *testing.T) {
	a, _ := realApp(t, "10")
	wear := func(class, name string, mods ...string) {
		t.Helper()
		if _, err := a.check(item(class, "Magic", name, mods...)); err != nil {
			t.Fatal(err)
		}
		a.use()
	}
	extra := func() []extraSkill { return a.extraSkills(a.S.Build.Stages[a.stageIndex()]) }
	wear("Wands", "Withered Wand", "Grants Skill: Level 3 Chaos Bolt", "+1 to Level of all Chaos Spell Skills")
	wear("Amulets", "Crimson Amulet", "+2 to Level of all Minion Skills")
	if x := extra(); len(x) != 1 || x[0].Name != "Chaos Bolt" || !x[0].Gear || x[0].Level != 3 || x[0].Bonus != 1 {
		t.Fatalf("%+v", x)
	}
	a.check(item("Skill Gems", "Gem", "Fireball", "Level: 4"))
	if !a.gem.Other || len(extra()) != 1 {
		t.Errorf("%+v", a.gem)
	}
	a.S.Gems["Fireball"] = true
	if x := extra(); len(x) != 2 || x[1].Name != "Fireball" || x[1].Gear {
		t.Errorf("%+v", x)
	}
	a.check(item("Skill Gems", "Gem", "Spark", "Level: 2", "--------", "Skills can be managed in the Skills Panel."))
	if len(extra()) != 3 {
		t.Errorf("a gem from the Skills window isn't listed: %+v", extra())
	}
}
