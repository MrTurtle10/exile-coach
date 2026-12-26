package main

import (
	"strings"
	"testing"
)

func wornNames(a *App) map[string]string {
	m := map[string]string{}
	for s, it := range a.S.Worn {
		m[s] = it.Name
	}
	return m
}

func TestScanGear(t *testing.T) {
	a, _ := realApp(t, "4")
	a.S.Worn["Left ring"], a.S.Worn["Helmet"] = Item{Class: "Rings", Name: "Old Ring"}, Item{Class: "Helmets", Name: "Old Hat"}
	a.scanned = map[string]bool{}
	if a.nextScan() != set1Main {
		t.Error("the first empty slot is next", a.nextScan())
	}
	for _, x := range [][]string{{"Wands", "Withered Wand"}, {"Foci", "Twig Focus"}, {"Helmets", "Twig Circlet"}, {"Body Armours", "Tattered Robe"}, {"Gloves", "Torn Gloves"},
		{"Boots", "Straw Sandals"}, {"Belts", "Rawhide Belt"}, {"Amulets", "Crimson Amulet"}, {"Rings", "Iron Ring"}, {"Charms", "Thawing Charm"}, {"Rings", "Iron Ring"}, {"Life Flasks", "Lesser Life Flask"}} {
		if err := a.scanItem(item(x[0], "Normal", x[1], "+5 to maximum Life")); err != nil {
			t.Fatal(x, err)
		}
	}
	if err := a.scanItem("Item Class: Stackable Currency\nRarity: Currency\nGold\n--------\n5"); err == nil {
		t.Error("currency was saved as worn")
	}
	if a.nextScan() != "Mana flask" {
		t.Error("next should be the mana flask", a.nextScan())
	}
	if err := a.scanItem(item("Mana Flasks", "Normal", "Lesser Mana Flask", "Recovers 50 Mana over 3 Seconds")); err != nil || a.scanned != nil {
		t.Error("the round should be over", err, a.scanned)
	}
	got := wornNames(a)
	for s, n := range map[string]string{set1Main: "Withered Wand", set1Off: "Twig Focus", "Helmet": "Twig Circlet", "Left ring": "Iron Ring", "Right ring": "Iron Ring", "Charm 1": "Thawing Charm"} {
		if got[s] != n {
			t.Error(s, "holds", got[s], "not", n)
		}
	}
	for _, v := range a.gearOverview() {
		if v.Basic && (v.Name == "" || v.Score == 0) {
			t.Error("shown as not saved", v.Slot)
		}
	}
}

// With everything saved, a new round counts all of it and doesn't end after one item.
func TestScanAgain(t *testing.T) {
	a, _ := realApp(t, "7")
	for slot, x := range map[string][2]string{set1Main: {"Wands", "Withered Wand"}, set1Off: {"Sceptres", "Rattling Sceptre"}, "Helmet": {"Helmets", "Brimmed Helm"}, "Body armour": {"Body Armours", "Hermit Garb"},
		"Gloves": {"Gloves", "Torn Gloves"}, "Boots": {"Boots", "Rough Greaves"}, "Belt": {"Belts", "Linen Belt"}, "Amulet": {"Amulets", "Azure Amulet"}, "Left ring": {"Rings", "Lazuli Ring"}, "Right ring": {"Rings", "Lazuli Ring"},
		"Life flask": {"Life Flasks", "Lesser Life Flask"}, "Mana flask": {"Mana Flasks", "Medium Mana Flask"}} {
		if err := a.putIn(slot, item(x[0], "Normal", x[1], "+5 to maximum Mana")); err != nil {
			t.Fatal(slot, err)
		}
	}
	if len(a.S.Worn) != 12 {
		t.Fatal("two rings of the same kind need two slots", wornNames(a))
	}
	a.do(request{Action: "scan", On: true})
	if a.nextScan() != "" || !a.redo {
		t.Error("nothing is missing, but it asks for", a.nextScan())
	}
	if err := a.scanItem(item("Belts", "Magic", "Rawhide Belt of A", "+9 to maximum Life")); err != nil || a.scanned == nil || wornNames(a)["Belt"] != "Rawhide Belt of A" {
		t.Error("the round ended early", err, wornNames(a)["Belt"])
	}
	a.do(request{Action: "scan"})
	if a.scanned != nil {
		t.Error("still going")
	}
	a.S.Worn = map[string]Item{}
	a.wearCopied(item("Rings", "Magic", "Iron Ring of A", "+9 to maximum Life"), true)
	if a.do(request{Action: "twin"}); wornNames(a)["Left ring"] != wornNames(a)["Right ring"] {
		t.Error("two of the same ring", wornNames(a))
	}
}

func TestWearKeys(t *testing.T) {
	a, _ := realApp(t, "4")
	f7 := func(pointing bool, text string) {
		t.Helper()
		if _, err := a.wearCopied(text, pointing); err != nil {
			t.Fatal(err)
		}
	}
	old := item("Boots", "Magic", "Straw Sandals of the Fox", "+9 to maximum Life")
	fresh := item("Boots", "Rare", "Doom Track\nStraw Sandals", "+40 to maximum Life", "+20% to Cold Resistance", "20% increased Movement Speed")
	// F6 on loot, then F7 while pointing at what you wear: the boots you wear are saved, not the loot.
	a.check(fresh)
	f7(true, old)
	if wornNames(a)["Boots"] != "Straw Sandals of the Fox" || a.last.Item.Name != "Doom Track, Straw Sandals" || a.last.Swap != "swap" {
		t.Error(wornNames(a), a.last.Item.Name, a.last.Swap)
	}
	// Right-clicking the new boots leaves the old ones under the mouse. F7 then means the new ones.
	f7(true, old)
	if wornNames(a)["Boots"] != "Doom Track, Straw Sandals" || a.last.Verdict != "Wearing" {
		t.Error(wornNames(a), a.last.Verdict)
	}
	a.undo()
	if wornNames(a)["Boots"] != "Straw Sandals of the Fox" {
		t.Error("undo", wornNames(a))
	}
	// Every wearable item gets asked about, in every class of gear.
	for class := range itemClasses {
		a.last, a.before = nil, nil
		if _, err := a.check(item(class, "Magic", "Some Thing", "+20 to maximum Life")); err != nil {
			t.Error(class, err)
		} else if !a.last.CanWear {
			t.Error(class, "isn't asked about", a.last.Verdict)
		} else if a.S.Worn = map[string]Item{}; a.last.Verdict != "Keep" {
			if _, err := a.use(); err != nil || len(a.S.Worn) != 1 {
				t.Error(class, err, wornNames(a))
			} else if a.last.Verdict != "Wearing" {
				t.Error(class, "worn but says", a.last.Verdict)
			}
			seen := false
			for _, v := range a.gearOverview() {
				seen = seen || v.Name == "Some Thing"
			}
			if !seen {
				t.Error(class, "is worn but not shown")
			}
		}
	}
}

func TestSlots(t *testing.T) {
	a, _ := realApp(t, "4")
	put := func(class, name string) {
		t.Helper()
		if _, err := a.wearCopied(item(class, "Magic", name, "+20 to maximum Life"), true); err != nil {
			t.Fatal(name, err)
		}
	}
	put("Rings", "Iron Ring of A")
	put("Rings", "Iron Ring of B")
	if n := wornNames(a); n["Left ring"] != "Iron Ring of A" || n["Right ring"] != "Iron Ring of B" {
		t.Error(n)
	}
	if err := a.move("Left ring"); err != nil || wornNames(a)["Left ring"] != "Iron Ring of B" || wornNames(a)["Right ring"] != "" {
		t.Error(err, wornNames(a))
	}
	put("Wands", "Withered Wand of A")
	put("Foci", "Twig Focus of A")
	put("Staves", "Ashen Staff of A")
	if n := wornNames(a); n[set1Off] != "" || !strings.HasPrefix(n[set1Main], "Ashen") {
		t.Error("a staff needs both hands", n)
	}
	for _, v := range a.gearOverview() {
		if v.Slot == set1Off && v.Note == "" {
			t.Error("the off hand looks empty behind a staff")
		}
	}
	a.undo()
	if n := wornNames(a); n[set1Off] != "Twig Focus of A" || n[set1Main] != "Withered Wand of A" {
		t.Error("undo", n)
	}
	if err := a.putIn("Boots", item("Rings", "Magic", "Iron Ring", "+5 to maximum Life")); err == nil {
		t.Error("a ring went on the feet")
	}
	a.takeOff("Left ring")
	if wornNames(a)["Left ring"] != "" {
		t.Error("still worn")
	}
}

func TestSwitchHero(t *testing.T) {
	a, _ := realApp(t, "4")
	a.S.Hero = ""
	a.do(request{Action: "note", Text: "buy a rune"})
	a.do(request{Action: "hero", Text: "Liz"})
	if a.S.Notes["Liz"] != "buy a rune" {
		t.Error("a note from before the first level up got lost", a.S.Notes)
	}
	a.check(item("Wands", "Magic", "Withered Wand", "10% increased Chaos Damage"))
	if err := used(a); err != nil {
		t.Fatal(err)
	}
	r, err := a.appraise(item("Wands", "Magic", "Bone Wand", "25% increased Chaos Damage"))
	if err != nil || r.Swap != "keep" || !strings.Contains(r.Reason, "type of gear, not the stats") {
		t.Error("better stats but a worse type needs a reason", r, err)
	}
	a.do(request{Action: "hero", Text: "Amy"})
	a.do(request{Action: "undo"})
	if a.placed != nil || len(a.S.Worn) != 0 {
		t.Error("the other character's gear came along", a.placed, a.S.Worn)
	}
}
