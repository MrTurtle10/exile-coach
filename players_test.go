package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These follow players of other classes than the one the app was first built for.

func TestStageTitles(t *testing.T) {
	for title, want := range map[string][2]int{"ACT 1": {1, 0}, "Acts 3-4": {3, 0}, "Act IV": {4, 0}, "Act 2 (Level 16-30)": {2, 0}, "Level 21-45": {0, 21}, "Lvl 65+ maps": {0, 65},
		"Impact Levelling": {0, 0}, "Endgame": {0, 0}, "Active skills": {0, 0}} {
		if s := parseStage(&Build{Aliases: map[string]string{}}, nil, title); s.Act != want[0] || s.Level != want[1] {
			t.Error(title, s.Act, s.Level)
		}
	}
}

func TestLevelStages(t *testing.T) {
	a, log := testApp(t)
	b := styles[0].build(t)
	s := b.Stages[0]
	b.Stages = nil
	for _, title := range []string{"Level 1-20", "Level 21-45", "Early maps", "Endgame"} {
		x := parseStage(&Build{Aliases: map[string]string{}}, nil, title)
		x.Gems, x.Gear = s.Gems, s.Gear
		b.Stages = append(b.Stages, x)
	}
	a.setBuild(b)
	a.S.Hero = "Wes"
	a.feed(t, log, `: Wes (Warrior) is now level 20`)
	if a.stageIndex() != 0 {
		t.Error("too early", a.stageIndex())
	}
	a.feed(t, log, `: Wes (Warrior) is now level 21`)
	if a.stageIndex() != 1 || !a.said("New stage: Level 21-45") {
		t.Error("the level didn't change the stage", a.stageIndex())
	}
	a.feed(t, log, `: Wes (Titan) is now level 65`, `Generating level 65 area "MapRustbowl" with seed 1`)
	if a.stageIndex() != 2 {
		t.Error("the first map should start the endgame stage", a.stageIndex())
	}
}

func TestWrongClass(t *testing.T) {
	a, log := testApp(t)
	for class, want := range map[string]string{"Mercenary": "Mercenary", "Witchhunter": "Mercenary", "Monk": "Monk", "Witch": "", "Blood Mage": "", "Lich": "", "Some New Ascendancy": ""} {
		a.feed(t, log, `: Liz (`+class+`) is now level 20`)
		if got := a.wrongClass(); got != want {
			t.Error(class, got)
		}
	}
}

func TestEachCharacterKeepsItsOwn(t *testing.T) {
	a, log := testApp(t)
	a.feed(t, log, `: Liz (Witch) is now level 10`, `: Moe (Monk) is now level 28`)
	a.checkItem(helmet)
	a.use()
	a.do(request{Action: "gem", ID: "Contagion", On: true})
	a.do(request{Action: "hero", Text: "Moe"})
	if len(a.S.Worn) != 0 || a.S.Gems["Contagion"] || a.wrongClass() != "Monk" {
		t.Error("the new character got the old one's things", a.S.Worn, a.S.Gems)
	}
	a.setBuild(styles[len(styles)-1].build(t))
	a.save()
	b := newApp(a.dir)
	b.start()
	b.do(request{Action: "hero", Text: "Liz"})
	if b.S.Build.Name != "Test build" || !b.S.Gems["Contagion"] || len(b.S.Worn) != 1 || b.level() != 10 {
		t.Error("the first character's things are gone", b.S.Build.Name, b.S.Gems, b.S.Worn)
	}
	b.do(request{Action: "hero", Text: "Moe"})
	if b.S.Build.Class != "Monk" || b.wrongClass() != "" {
		t.Error("the monk lost its build")
	}
}

func TestDamagedState(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "Client.txt")
	os.WriteFile(log, []byte("2026/12/26 08:00:00 1 a [INFO Client 9] : Mia (Mercenary) is now level 3\r\n"), 0o600)
	head := `{"Hero":"Mia","LogPath":` + string(must(json.Marshal(log))) + `,"Build":{"Name":"Old","Class":"Mercenary","Stages":[{"Title":"ACT 1","Act":1}]}`
	for _, rest := range []string{`}`, `,"Stage":"x"}`, `,"Snap":{"Hero":"Mia","Log":` + string(must(json.Marshal(log))) + `,"Act":1,"Heroes":{"Mia":{"Name":"Mia","Level":3},"Bob":null}}}`,
		`,"Snap":{"Hero":"Mia","Log":` + string(must(json.Marshal(log))) + `,"Act":1,"Offset":-5,"Heroes":{"Mia":{"Name":"Mia","Level":3}}}}`} {
		os.WriteFile(filepath.Join(dir, "state.json"), []byte(head+rest), 0o600)
		a := newApp(dir)
		a.start()
		a.save()
		a.view()
		if a.S.Build == nil || a.level() != 3 {
			t.Error("lost the character:", rest)
		}
	}
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{bad`), 0o600)
	if a := newApp(dir); a.S.Stage != -1 || !a.S.Voice {
		t.Error("no fresh start")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "state.damaged.json")); string(b) != "{bad" {
		t.Error("the damaged file wasn't kept")
	}
}

func must(b []byte, _ error) []byte { return b }

func TestLogFolder(t *testing.T) {
	a, _ := testApp(t)
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "logs"), 0o700)
	want := filepath.Join(dir, "logs", "Client.txt")
	os.WriteFile(want, nil, 0o600)
	if a.do(request{Action: "log", Text: dir}); a.S.LogPath != want || a.logErr != "" {
		t.Error("the game's folder should do", a.S.LogPath, a.logErr)
	}
	if a.do(request{Action: "log", Text: t.TempDir()}); a.logErr == "" {
		t.Error("an empty folder was taken for a log")
	}
}

func TestTowns(t *testing.T) {
	a, log := realApp(t, "20")
	next := func(lines ...string) string {
		t.Helper()
		for _, l := range lines {
			a.feed(t, log, `Generating level 20 area "`+l+`" with seed 1`)
		}
		if v := a.here(); v != nil {
			return v.Next
		}
		return ""
	}
	if n := next("G2_1", "G2_town"); n != "Mawdun Quarry" {
		t.Error("act 2 town", n)
	}
	if n := next("G3_1", "G3_town"); n != "Jungle Ruins" {
		t.Error("act 3 town", n)
	}
	if n := next("G5_1", "G5_town"); n != "Slums of Theopolis" {
		t.Error("act 5 town", n)
	}
	if n := next("G3_town"); n != "" {
		t.Error("an earlier act's town gave directions", n)
	}
	if n := next("MapRustbowl", "G6_town"); n != "" {
		t.Error("the campaign goes on in the endgame", n)
	}
}

func TestItemMessages(t *testing.T) {
	merc := styles[7].build(t)
	see := func(text string) *ItemReport {
		it, err := parseItem(text)
		if err != nil {
			t.Fatal(err)
		}
		r, err := judge(*it, merc, 0, nil, 30)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := see(item("Shields", "Magic", "Splintered Tower Shield", "+20 to maximum Life")); strings.Contains(r.Reason, "off hand") {
		t.Error("a crossbow leaves no hand for a shield", r.Reason)
	}
	if r := see(item("Life Flasks", "Normal", "Lesser Life Flask", "Recovers 50 Life over 3 Seconds")); r.Verdict == "Skip" {
		t.Error("everyone needs a life flask", r.Reason)
	}
	for text, want := range map[string]string{"Item Class: Rings": "part of the item", "Gegenstandsklasse: Ringe\nSeltenheit: Selten\nEisenring\n--------\n+5 Leben": "English", "my password": "no item"} {
		if _, err := parseItem(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(text, err)
		}
	}
}

func TestEveryClassSearch(t *testing.T) {
	for _, s := range styles {
		q := shopSearch(s.build(t).Stages[0])
		if len(q) > 250 || !strings.Contains(q, "maximum life") {
			t.Error(s.class, q)
		}
		if strings.HasPrefix(s.name, "crossbow") && !strings.Contains(q, "physical damage|projectile skills") {
			t.Error("nothing for attacks", q)
		}
	}
	a, _ := realApp(t, "4")
	if h := a.search("how do I beat mawdun quarry"); len(h) == 0 || h[0].Kind != "Area" {
		t.Error("areas can't be found", h)
	}
}

func TestBuildFile(t *testing.T) {
	a, _ := testApp(t)
	raw, _ := json.Marshal(styles[0].build(t))
	if _, err := a.do(request{Action: "import", Page: string(raw)}); err != nil || a.S.Build.Class != "Warrior" {
		t.Error("a build file wasn't loaded", err)
	}
	if _, err := a.do(request{Action: "import", Page: "{}"}); err == nil || a.S.Build.Class != "Warrior" {
		t.Error("an empty file replaced the build")
	}
}

func TestExtras(t *testing.T) {
	a, log := testApp(t)
	b := styles[7].build(t)
	a.setBuild(b)
	if len(b.quests()) < 25 {
		t.Error("a guide without rewards should get the app's list", len(b.quests()))
	}
	known := map[string]bool{}
	for _, ar := range areas {
		known[ar.Name] = true
	}
	for _, q := range rewards {
		if !known[q.Area] && q.act() < 7 {
			t.Error("unknown area", q)
		}
	}
	a.feed(t, log, `: Liz (Mercenary) is now level 9`)
	a.feed(t, log, `: Liz (Mercenary) is now level 10`)
	if !a.said("Bigger flasks unlocked") {
		t.Error("no flask alert at level 10")
	}
	if _, err := a.check(item("Rings", "Magic", "Gold Ring", "+20% to Fire Resistance")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.use(); err == nil || len(a.S.Worn) != 0 {
		t.Error("a level 40 ring was saved as worn at level 10")
	}
	ring, _ := parseItem(item("Rings", "Rare", "Odd Band\nGold Ring", "+20% to Fire Resistance", "+10% to all Elemental Resistances", "-5% to Cold Resistance", "+2% to Maximum Fire Resistance"))
	a.S.Worn["Left ring"] = *ring
	a.act = 3
	got := a.resistances()["list"].([]resistView)
	if got[0].Gear != 30 || got[0].Total != 10 || got[1].Gear != 5 || got[2].Gear != 10 || got[3].Total != 0 {
		t.Error(got)
	}
	if stageEnd(Stage{Title: "Level 21-45"}) != 45 || stageEnd(Stage{Title: "ACT 5", Act: 5}) != 60 {
		t.Error("stage levels")
	}
}
