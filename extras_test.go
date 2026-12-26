package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func gear(class, rarity, name, level string, mods ...string) string {
	return "Item Class: " + class + "\nRarity: " + rarity + "\n" + name + "\n--------\nRequires: Level " + level + "\n--------\n" + strings.Join(mods, "\n")
}

func TestKeys(t *testing.T) {
	for s, want := range map[string][2]int{"F1": {0, 0x70}, "F12": {0, 0x7B}, "Ctrl+Shift+F6": {6, 0x75}, "Alt+F10": {1, 0x79}} {
		if m, c, ok := parseKey(s); !ok || m != want[0] || c != want[1] {
			t.Error(s, m, c, ok)
		}
	}
	for _, s := range []string{"", "F0", "F13", "F+6", "F06", "A", "Ctrl+", "Ctrl+Ctrl+F6", "Win+F6", "ctrl+f6"} {
		if _, _, ok := parseKey(s); ok {
			t.Error("accepted", s)
		}
	}
	a, _ := testApp(t)
	set := func(job int, key string) error {
		_, err := a.do(request{Action: "key", Value: job, Text: key})
		return err
	}
	a.keyErrs = []string{keyTaken("F6"), keyTaken("F9")}
	if err := set(1, "Ctrl+F6"); err != nil || a.key(1) != "Ctrl+F6" || len(a.keyErrs) != 1 || a.lostKey(1) || !a.lostKey(4) {
		t.Error(err, a.keys(), a.keyErrs)
	}
	for job, key := range map[int]string{2: "Ctrl+F6", 3: "Alt+F4", 4: "Q", 5: "F1", 0: "F1"} {
		if set(job, key) == nil {
			t.Error("accepted", job, key)
		}
	}
	if err := a.scanItem("Item Class: Waystones\nRarity: Normal\nWaystone (Tier 1)\n--------\nWaystone Tier: 1"); err == nil || !strings.Contains(err.Error(), "Press Ctrl+F6") {
		t.Error("a text with the old key:", err)
	}
	if b := newApp(a.dir); b.key(1) != "Ctrl+F6" || b.key(2) != "F7" {
		t.Error("the keys weren't saved", b.keys())
	}
	if a.S.Keys = []string{"F6", "F6", "F8", "F9"}; a.key(2) != "F7" {
		t.Error("a damaged list", a.keys())
	}
	if defaultKeys[0] != "F6" {
		t.Error("the usual keys changed")
	}
	// The page gets its keys from the app, so no text may name one.
	page, _ := files.ReadFile("web/index.html")
	if m := regexp.MustCompile(`[^A-Za-z]F[6-9]\b.{0,30}`).Find(page); m != nil {
		t.Errorf("the page names a key: %s", m)
	}
}

func TestUpgradeFirst(t *testing.T) {
	a, _ := realApp(t, "20")
	if a.upgradeFirst(a.gearOverview()) != nil {
		t.Error("nothing is saved yet")
	}
	a.putIn("Helmet", gear("Helmets", "Rare", "Grim Crown\nTwig Circlet", "18", "+60 to maximum Life"))
	a.putIn("Gloves", gear("Gloves", "Rare", "Grim Hand\nTorn Gloves", "18", "+60 to maximum Life"))
	a.putIn("Left ring", gear("Rings", "Rare", "Odd Band\nIron Ring", "1", "+5 to Accuracy Rating"))
	a.putIn(set1Main, gear("Wands", "Magic", "Wise Withered Wand", "2", "+1 to Level of all Chaos Spell Skills", "30% increased Spell Damage"))
	if u := a.upgradeFirst(a.gearOverview()); u == nil || u.Slot != set1Main || u.Why != "Your wand is from level 2" {
		t.Errorf("an old wand comes first: %+v", u)
	}
	a.heroes[a.S.Hero].Level = 9
	if u := a.upgradeFirst(a.gearOverview()); u == nil || u.Old {
		t.Errorf("nothing is old at level 9: %+v", u)
	}
}

func TestStuck(t *testing.T) {
	a, log := realApp(t, "10")
	const die = ": Liz has been slain."
	area := func(id, level string) string {
		return `[DEBUG Client 1] Generating level ` + level + ` area "` + id + `" with seed 5`
	}
	tip := func() *tipView { return a.view()["stuck"].(*tipView) }
	a.feed(t, log, area("G1_4", "14"), die, die)
	if tip() != nil {
		t.Error("two deaths are no reason", tip())
	}
	a.feed(t, log, die)
	if x := tip(); x == nil || !strings.Contains(x.Text, "level 14 area and you're level 10") {
		t.Fatal(x, a.diary, a.run)
	}
	a.feed(t, log, area("G1_town", "15"))
	if tip() == nil {
		t.Error("it stays in town, where you can act on it")
	}
	a.feed(t, log, area("G1_5", "10"))
	if tip() != nil {
		t.Error("it stays in another area")
	}
	a.feed(t, log, die, die, die)
	if x := tip(); x == nil || strings.Contains(x.Text, "area and you're") {
		t.Error("the level isn't the problem here", x)
	}
	for slot, s := range map[string]string{"Helmet": gear("Helmets", "Rare", "Grim Crown\nTwig Circlet", "8", "+30% to Fire Resistance"), "Gloves": gear("Gloves", "Rare", "Grim Hand\nTorn Gloves", "8", "+30% to Lightning Resistance"),
		"Left ring": gear("Rings", "Rare", "Odd Band\nIron Ring", "8", "+2% to Cold Resistance"), "Belt": gear("Belts", "Rare", "Odd Strap\nRawhide Belt", "8", "+20 to maximum Life")} {
		if err := a.putIn(slot, s); err != nil {
			t.Fatal(err)
		}
	}
	if x := tip(); x == nil || !strings.Contains(x.Text, "cold, at 2%") {
		t.Error("the lowest resistance", x)
	}
	a.feed(t, log, ": Liz (Witch) is now level 11")
	if tip() != nil {
		t.Error("a new level is a fresh start")
	}
}

func TestActTimes(t *testing.T) {
	a, _ := testApp(t)
	of := func(first int, one, two, three int64) *Diary {
		return &Diary{Levels: []LevelMark{{Level: first}}, Areas: map[string]*AreaLog{"G1_2": {Secs: one}, "G2_2": {Secs: two}, "G3_3": {Secs: three}, "G1_town": {Secs: 9999}}}
	}
	a.diary = of(2, 600, 300, 0)
	delete(a.diary.Areas, "G3_3")
	if a.actTimes() != nil {
		t.Error("nothing to compare with")
	}
	a.S.Others = map[string]*Kept{"Old": {Snap: &Snapshot{Diary: of(2, 900, 700, 10)}}, "Late": {Snap: &Snapshot{Diary: of(30, 5, 5, 5)}}, "Empty": nil, "New": {}}
	x := a.actTimes()
	if len(x) != 2 || x[0] != (actTime{1, 600, 900, false}) || x[1] != (actTime{2, 300, 700, true}) {
		t.Errorf("%+v", x)
	}
}

func TestReport(t *testing.T) {
	a, log := realApp(t, "20")
	a.feed(t, log, ": Other (Monk) is now level 5")
	a.S.Notes = map[string]string{"Liz": "my secret note"}
	a.S.LogPath = `C:\Users\Jane Doe\Games\logs\Client.txt`
	a.logErr = "I can't open the game's log at " + a.S.LogPath
	a.oops(`open D:\Jane's stuff\my games\x.build: Access is denied`)
	a.oops("Liz and Other aren't here")
	a.oops("Liz and Other aren't here")
	os.WriteFile(filepath.Join(a.dir, "engine.log"), []byte("/home/jane/x/main.lua:12: boom\n"), 0o600)
	r := a.report("Edg/143", `page: "oops" at C:/Users/Jane`)
	for _, w := range []string{"Exile Coach " + version, "Edg/143", "F6, F7, F8, F9", "Client.txt", "x.build: Access is denied", "main.lua:12: boom", "(name) and (name)", "level 20, act 1"} {
		if !strings.Contains(strings.ToLower(r), strings.ToLower(w)) {
			t.Errorf("no %q in\n%s", w, r)
		}
	}
	for _, w := range []string{"Jane", "Liz", "Other", "secret", "stuff"} {
		if strings.Contains(strings.ToLower(r), strings.ToLower(w)) {
			t.Errorf("%q in\n%s", w, r)
		}
	}
	if strings.Count(r, "aren't here") != 1 {
		t.Error("the same problem twice")
	}
}

func TestTiers(t *testing.T) {
	a, _ := realApp(t, "20")
	a.S.Worn["Helmet"] = Item{Class: "Helmets", Name: "Old Hat", Rarity: "Rare", Mods: []string{"+5 to maximum Life"}}
	a.checkItem("Item Class: Helmets\nRarity: Rare\nGrim Crown\nTwig Circlet\n--------\n{ Prefix Modifier \"Healthy\" (Tier: 3) — Life }\n+50(40-59) to maximum Life\n" +
		"{ Suffix Modifier \"of A\" (Tier: 4) }\n+12% to Cold Resistance\n{ Suffix Modifier \"of B\" (Tier: 6) }\n+20% to Cold Resistance\n--------\n{ Implicit Modifier }\n+9 to Intelligence\n")
	if a.last == nil {
		t.Fatal("not read")
	}
	tiers := map[string]int{}
	for _, p := range a.last.Pairs {
		tiers[p.Name] = p.Tier
	}
	if n := a.last.Item.Tiers; n["+50 to maximum Life"] != 3 || len(n) != 1 || tiers["Maximum Life"] != 3 || tiers["Intelligence"] != 0 {
		t.Error("two modifiers in one line have no single tier", n, tiers)
	}
}

// Every kind of base the data knows can be checked. The names are what the game writes after "Item Class:".
func TestEveryClass(t *testing.T) {
	a, _ := realApp(t, "20")
	odd := map[string]string{"Staff": "Staves", "Quarterstaff": "Quarterstaves", "Focus": "Foci", "Gloves": "Gloves", "Boots": "Boots"}
	seen := map[string]bool{}
	for name, b := range bases {
		class := odd[b.Kind]
		switch {
		case b.Kind == "Flask":
			class = b.Armour + " Flasks"
		case class == "":
			class = b.Kind + "s"
		}
		if seen[class] {
			continue
		}
		seen[class] = true
		it := gear(class, "Magic", name, "5", "+20 to maximum Life")
		if itemClasses[class] == "" && class != "Jewels" {
			t.Error("not known:", class)
		}
		if err := a.checkItem(it); err != nil {
			t.Error(class, err)
			continue
		}
		if s := slotsFor(a.last.Item); class != "Jewels" && len(s) == 0 {
			t.Error("no slot:", class)
		} else if len(s) > 0 && a.putIn(s[0], it) != nil {
			t.Error("can't be saved:", class)
		}
		if s, err := itemSearch(a.last.Item, nil); err != nil || s.kind["category"] == nil {
			t.Error("no prices:", class, err)
		}
	}
	for _, c := range []string{"Tower Shields", "Crest Shields", "Targes", "Bucklers"} {
		if !seen[c] {
			t.Error("not in the data:", c)
		}
	}
}
