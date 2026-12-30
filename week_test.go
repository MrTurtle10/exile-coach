package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const someFilter = "\ufeff#===\n# [[0100]] Orbs\n#===\nShow # $type->currency->orbs $tier->t1\n\tClass \"Currency\"\n\tBaseType == \"Divine Orb\" \"Crimson Copper\"\n\tSetFontSize 45\n\nShow # adds a sound\n\tRarity Rare\n\tPlayAlertSound 1 300\n\tContinue\n\n" +
	"Show # shields with many mods\n\tClass \"Foci\"\n\tHasExplicitMod \"Tyrannical\"\n\nHide # low rares\n\tRarity <= Rare\n\tClass \"Foci\" \"Wands\"\n\tItemLevel < 30\n\tBaseArmour 0\n\nShow\n\tRarity Unique\n"

func TestReadFilter(t *testing.T) {
	bl := readBlocks(strings.ReplaceAll(someFilter, "\n", "\r\n"))
	if len(bl) != 5 || bl[0].name != "currency orbs, tier t1" || bl[0].line != 4 || len(bl[0].where) != 2 || !bl[3].hide || !bl[1].goes {
		t.Fatalf("%+v", bl)
	}
	find := func(raw string) (string, bool) {
		f, ok := factsOf(raw, 0)
		if !ok {
			t.Fatal("no facts", raw)
		}
		b, sure := ruleFor(bl, f)
		if b == nil {
			return "", sure
		}
		return b.name, sure
	}
	if n, sure := find("Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 3/20\n"); n != "currency orbs, tier t1" || !sure {
		t.Error(n, sure)
	}
	if n, sure := find("Item Class: Wands\nRarity: Rare\nDoom Song\nWithered Wand\n--------\nItem Level: 12\n"); n != "low rares" || !sure {
		t.Error(n, sure)
	}
	if n, sure := find("Item Class: Foci\nRarity: Rare\nDoom Song\nTwig Focus\n--------\nItem Level: 12\n"); n != "low rares" || sure { // its modifiers have no names in the text
		t.Error(n, sure)
	}
	if n, _ := find("Item Class: Wands\nRarity: Rare\nDoom Song\nWithered Wand\n--------\nItem Level: 40\n"); n != "adds a sound" { // no later rule is about it
		t.Error(n)
	}
	if g := goneNames(bl); len(g) != 1 || g[0] != "Crimson Copper" {
		t.Error(g)
	}
	if s := useNewNames(someFilter); strings.Contains(s, "Crimson Copper") || !strings.Contains(s, `"Sanguar Resin"`) {
		t.Error(s)
	}
	// the app's own filter must be readable by its own reader
	a, _ := realApp(t, "20")
	own := readBlocks(filterRules(a.S.Build, true) + plainLook)
	if len(own) < 8 || len(goneNames(own)) > 0 {
		t.Error(len(own), goneNames(own))
	}
	for _, b := range own {
		if b.name == "" {
			t.Error("no name", b)
		}
	}
}

func TestFilterWhy(t *testing.T) {
	a, _ := realApp(t, "20")
	path := filepath.Join(t.TempDir(), "Mine.filter")
	os.WriteFile(path, []byte(someFilter), 0o600)
	a.filterNames, a.filterPaths, a.filtersAt = []string{"Mine"}, map[string]string{"Mine": path}, time.Now().Add(time.Hour)
	if a.filterWhy() != nil {
		t.Error("nothing was checked")
	}
	a.areaLevel, a.area = 12, "G1_2"
	a.check("Item Class: Wands\nRarity: Rare\nDoom Song\nWithered Wand\n--------\nItem Level: 12\n--------\n10% increased Spell Damage\n")
	if w := a.filterWhy(); w == nil || !w.Hide || !strings.Contains(w.Text, "Mine hides it by its rule “low rares”") {
		t.Errorf("%+v", w)
	}
	if s := a.filterAlarm(); !strings.Contains(s, "Crimson Copper (now Sanguar Resin)") {
		t.Error(s)
	}
	a.filterNames, a.filterRead = append(a.filterNames, "Other"), nil
	if n, _ := a.yourFilter(); n != "" {
		t.Error("with two it can't know", n)
	}
}

func TestAhead(t *testing.T) {
	a, _ := realApp(t, "20")
	v := a.ahead(40)
	if v == nil || v.Level != 40 || v.Points != 40-a.level() || len(v.Rows) < 4 {
		t.Fatalf("%+v", v)
	}
	kinds := map[string]int{}
	for _, r := range v.Rows {
		kinds[r.Kind]++
		if r.Title == "" || r.Text == "" {
			t.Errorf("%+v", r)
		}
	}
	if kinds["Gem"] == 0 || kinds["Point"] == 0 || kinds["Gear"] == 0 {
		t.Error(kinds)
	}
	if v = a.ahead(3); v.Level != a.level() || v.Points != 0 {
		t.Errorf("never back in time %+v", v)
	}
	if r := a.nextReward(); r == nil || r.Area == "" || r.Reward == "" {
		t.Errorf("%+v", r)
	}
	a.endgame = true
	if a.nextReward() != nil {
		t.Error("the campaign is over")
	}
}

func TestUnread(t *testing.T) {
	a, _ := realApp(t, "20")
	if _, err := a.check("Item Class: Two Hand Maces\nRarity: Rare\nSuperior Oak Greathammer\n--------\nItem Level: 20\n--------\nUnidentified\n"); err != nil || a.orb == nil || a.orb.Right != "no" || !a.orb.Unread {
		t.Errorf("%v %+v", err, a.orb)
	}
	if _, err := a.check("Item Class: Helmets\nRarity: Rare\nJungle Tiara\n--------\nItem Level: 20\n--------\nUnidentified\n"); err != nil || a.orb == nil || a.orb.Right != "yes" {
		t.Errorf("%v %+v", err, a.orb)
	}
}

func TestLeftover(t *testing.T) {
	a, _ := realApp(t, "20")
	old := Item{Name: "Old Hat, Twig Circlet", Class: "Helmets", Rarity: "Rare", Base: "Twig Circlet", Raw: "Item Class: Helmets\nRarity: Rare\nOld Hat\nTwig Circlet\n--------\nSockets: S \n--------\nItem Level: 3\n--------\n+5 to maximum Mana\n", Mods: []string{"+5 to maximum Mana"}}
	a.S.Worn["Helmet"] = old
	a.check(helmet)
	if _, err := a.use(); err != nil {
		t.Fatal(err)
	}
	if l := a.leftView(); l == nil || l.Name != old.Name || l.Word != doSalvage {
		t.Errorf("%+v", l)
	}
	a.undo()
	if a.leftView() != nil {
		t.Error("it's back on")
	}
}

func TestWhatsNew(t *testing.T) {
	b, _ := files.ReadFile("CHANGELOG.md")
	if len(changesIn(string(b), version)) == 0 {
		t.Error("the changelog has nothing about", version)
	}
	a, _ := realApp(t, "20")
	a.S.Version, a.S.Seen = "6.8", ""
	if len(a.whatsNew()) == 0 {
		t.Error("an update has news")
	}
	a.S.Seen = version
	if a.whatsNew() != nil {
		t.Error("read already")
	}
}

func TestResistRunes(t *testing.T) {
	it := Item{Class: "Helmets", Rarity: "Rare", Raw: "Item Class: Helmets\nRarity: Rare\nX\nTwig Circlet\n--------\nSockets: S S \n--------\nItem Level: 3\n"}
	text, r := withRunes(it, Item{}, map[string]float64{"fireRes": 20, "coldRes": 5, "lightningRes": 40}, 30, 20)
	if len(r) != 2 || r[0] != "Glacial Rune" || r[1] != "Glacial Rune" || !strings.Contains(text, "+14% to Cold Resistance (rune)") {
		t.Error(r, text)
	}
	if _, r = withRunes(it, it, map[string]float64{}, 30, 20); r != nil {
		t.Error("yours could take the rune too")
	}
	if _, r = withRunes(it, Item{}, map[string]float64{"fireRes": 75, "coldRes": 75, "lightningRes": 75}, 75, 60); r != nil {
		t.Error("nothing to fix")
	}
}

func TestLoose(t *testing.T) {
	a, _ := realApp(t, "20")
	main := a.S.Build.Stages[0].Main
	for _, id := range main[:3] {
		a.alloc[id] = true
	}
	any := false
	for id := range a.alloc {
		any = any || a.loose(id)
	}
	if !any {
		t.Error("the end of a path can always go")
	}
	if a.loose(main[0]) {
		t.Error("the others hang on the first one")
	}
}

func TestFilterCorners(t *testing.T) {
	why := func(filter, raw string) (string, bool) {
		f, _ := factsOf(raw, 0)
		b, sure := ruleFor(readBlocks(filter), f)
		if b == nil {
			return "", sure
		}
		return b.name, sure
	}
	wand := "Item Class: Wands\nRarity: Rare\nYou cannot use this item. Its stats will be ignored\n--------\nDoom Song\nWithered Wand\n--------\nItem Level: 12\n--------\nTwice Corrupted\n"
	if n, sure := why("Show # my wands\n\tBaseType \"Withered Wand\"\nHide # all\n", wand); n != "my wands" || !sure {
		t.Error(n, sure)
	}
	if n, sure := why("Import \"other.filter\"\nHide # all\n", wand); n != "all" || sure {
		t.Error("the other file may win", n, sure)
	}
	if n, sure := why("Show # odd\n\tItemLevel >=10\nHide # all\n\tCorrupted True\n", wand); n != "all" || sure {
		t.Error(n, sure)
	}
	if g := goneNames(readBlocks("Show\n\tBaseType == \"Twin Bow\" \"Stout Crossbow\"\n\tContinue\n")); len(g) != 1 || g[0] != "Twin Bow" {
		t.Error(g)
	}
}

func TestOtherHand(t *testing.T) {
	a, _ := realApp(t, "20")
	ring := func(name string, mods ...string) Item {
		it, err := parseItem(item("Rings", "Rare", name+"\nIron Ring", append([]string{"Item Level: 20", "--------"}, mods...)...))
		if err != nil {
			t.Fatal(err)
		}
		return *it
	}
	good, poor, best := ring("Good", "+40 to maximum Life", "+25% to Fire Resistance", "+25% to Cold Resistance"), ring("Poor", "+5 to maximum Life"), ring("Best", "+60 to maximum Life", "+30% to Fire Resistance", "+30% to Lightning Resistance")
	a.S.Worn["Left ring"], a.S.Worn["Right ring"] = good, poor
	a.wear("Left ring", best)
	if l := a.leftView(); l == nil || l.Word != "Move it" || l.Slot != "Right ring" {
		t.Errorf("%+v", l)
	}
}

func TestUnmetStays(t *testing.T) {
	a, _ := realApp(t, "50")
	r := &ItemReport{Item: Item{Name: "X", Class: "Helmets", Rarity: "Rare", Level: 48, Raw: "Item Class: Helmets\nRarity: Rare\nX\nY\n--------\nRequires: Level 48, 200 (unmet) Str\n"}, Swap: "swap"}
	for range 2 {
		if a.conclude(r); r.Swap != "later" || !strings.Contains(r.Need, "Strength") {
			t.Errorf("%q %q", r.Swap, r.Need)
		}
		r.Need = "" // as countItem does
	}
}

func TestStatNames(t *testing.T) {
	for in, want := range map[string]string{"+11% to Fire Resistance": "fire resistance", "24% more Spell Damage": "spell damage", "Adds 5 to 9 Physical Damage": "physical damage",
		"Gain 13% of Damage as Extra Fire Damage": "extra fire damage", "+30 to maximum Life": "maximum life", "10% increased Movement Speed": "movement speed"} {
		if got := statName(in); got != want {
			t.Error(in, "gave", got)
		}
	}
}
