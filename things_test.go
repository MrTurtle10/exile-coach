package main

import (
	"slices"
	"strings"
	"testing"
)

func pointedAt(class, rarity, name, body string) string {
	return "Item Class: " + class + "\nRarity: " + rarity + "\n" + name + "\n--------\n" + body + "\n"
}

// Everything you can point at gets an answer that says what it does, and nothing of worth is called rubbish.
func TestThings(t *testing.T) {
	a, _ := realApp(t, "20")
	stack := "Stack Size: 1/10\n--------\nRight click this item"
	for _, x := range [][4]string{
		{"Stackable Currency", "Omen of Whittling", "lowest", ""}, {"Omen", "Omen of Resurgence", "life, mana", ""}, {"Stackable Currency", "Olroth's Saga", "Logbook", ""},
		{"Stackable Currency", "Xoph's Catalyst", "fire", ""}, {"Stackable Currency", "Refined Tul's Catalyst", "a jewel", ""}, {"Stackable Currency", "Preserved Jawbone", "weapon", ""},
		{"Stackable Currency", "Altered Collarbone", "amulet", ""}, {"Stackable Currency", "Breach Splinter", "300", ""}, {"Stackable Currency", "Verisium", "Anvil", ""},
		{"Stackable Currency", "Celestial Alloy", "Swaps", ""}, {"Stackable Currency", "Liquid Ire", "amulet", ""}, {"Stackable Currency", "Liquid Verisium", "fight", ""},
		{"Stackable Currency", "Kopec's Orb of Sacrifice", "corrupted", ""}, {"Stackable Currency", "Orb of Extraction", "runes", ""}, {"Stackable Currency", "Regal Shard", "Part of", ""},
		{"Pinnacle Keys", "Faded Crisis Fragment", "Arbiter of Ash", ""}, {"Vault Keys", "Xesht's Reliquary Key", "unique", ""}, {"Map Fragments", "Deadly Fate", "Trialmaster", ""},
		{"Map Fragments", "Something New", "boss", ""}, {"Expedition Logbooks", "Expedition Logbook", "Expedition", "Area Level: 70"}, {"Hideout Doodads", "Bone Lamp", "Decoration", ""},
		{"Trial Coins", "Djinn Barya", "Trial of the Sekhemas", "Area Level: 22\nNumber of Trials: 1"}, {"Inscribed Ultimatum", "Inscribed Ultimatum", "Trial of Chaos", "Area Level: 38\nNumber of Trials: 4"},
		{"Relics", "Urn Relic of Honour", "altar", "Item Level: 22\n--------\n5% increased Maximum Honour"},
	} {
		body := x[3]
		if body == "" {
			body = stack
		}
		if _, err := a.check(pointedAt(x[0], "Currency", x[1], body)); err != nil || a.orb == nil || !strings.Contains(a.orb.Does, x[2]) || a.last != nil {
			t.Errorf("%s: %v %+v", x[1], err, a.orb)
		}
	}
	if _, err := a.check(pointedAt("Fishing Rods", "Normal", "Fishing Rod", "Requires: Level 8")); err == nil || !strings.Contains(err.Error(), "don't know Fishing Rod") {
		t.Error("something unknown gets an honest answer", err)
	}
	for _, c := range []string{"Item Class: Trial Coins", "", pointedAt("Relics", "Magic", "", "")} { // cut-off copies
		a.check(c)
	}
}

func TestTrialKey(t *testing.T) {
	a, _ := realApp(t, "20")
	key := func(level string) string {
		a.check(pointedAt("Trial Coins", "Currency", "Djinn Barya", "Area Level: "+level))
		return a.orb.Use
	}
	if s := key("22"); !strings.Contains(s, "use it soon") || !strings.Contains(s, "points 1 and 2") {
		t.Error(s)
	}
	if s := key("40"); !strings.Contains(s, "gain a few levels") {
		t.Error(s)
	}
}

func TestCharmAndJewel(t *testing.T) {
	a, _ := realApp(t, "20")
	if _, err := a.check(pointedAt("Charms", "Normal", "Staunching Charm", "Lasts 3 Seconds\n--------\nRequires: Level 18")); err != nil || !strings.Contains(a.last.Reason, "bleed") {
		t.Error(err, a.last)
	}
	if _, err := a.check(pointedAt("Jewels", "Unique", "Megalomaniac\nDiamond", "Item Level: 70\n--------\nAllocates Heavy Weaponry")); err != nil || !strings.Contains(a.last.Reason, "Heavy Weaponry") || len(a.last.Lines) == 0 {
		t.Error(err, a.last)
	}
}

func TestCatalystOnMine(t *testing.T) {
	a, _ := realApp(t, "20")
	a.S.Worn["Left ring"] = Item{Class: "Rings", Name: "Test Ring", Rarity: "Rare", Mods: []string{"+20 to maximum Life", "Regenerate 2 Life per second"}}
	a.check(pointedAt("Stackable Currency", "Currency", "Flesh Catalyst", "Stack Size: 1/10"))
	if !strings.Contains(a.orb.Mine, "Test Ring") || !strings.Contains(a.orb.Mine, "2 stats") {
		t.Errorf("%+v", a.orb)
	}
}

// The directions name areas, rewards and people that exist.
func TestTownsFit(t *testing.T) {
	known, keys := map[string]bool{}, map[string]bool{}
	for _, x := range areas {
		known[x.Name] = true
	}
	for _, q := range rewards {
		if keys[q.key()] {
			t.Error("twice:", q.key())
		}
		keys[q.key()] = true
	}
	for id, x := range towns {
		if areas[id].Name == "" || len(x.People) < 3 || len(x.Errands) == 0 {
			t.Error(id)
		}
		for _, e := range x.Errands {
			if e.Reward != "" && !keys[e.Reward] {
				t.Error("unknown reward", e.Reward)
			}
			for _, n := range e.After {
				if !known[n] {
					t.Error("unknown area", n)
				}
			}
		}
	}
	for id, x := range areas { // every place of the campaign has a town card or directions
		if len(id) < 3 || id[0] != 'G' || id[1] < '1' || id[1] > '6' || strings.HasSuffix(id, "WorldMap") {
			continue
		}
		if slices.Contains([]string{"Root Hollow", "Library of Kamasa", "Isle of Decay", "Brinerot Cove"}, x.Name) { // in the game's files, but no guide has been there
			continue
		}
		if _, town := towns[id]; !town && guides[canon(id)].Way == "" {
			t.Error("no directions for", id, x.Name)
		}
	}
}

func TestErrands(t *testing.T) {
	a, log := realApp(t, "20")
	a.feed(t, log, `Generating level 28 area "G2_8" with seed 1`)
	a.feed(t, log, `Generating level 30 area "G2_town" with seed 1`)
	has := func() bool {
		return slices.ContainsFunc(a.errandsHere(), func(s stepView) bool { return strings.Contains(s.Text, "Shambrin") })
	}
	if !has() {
		t.Fatal(a.errandsHere())
	}
	a.do(request{Action: "quest", ID: "done|Act 2|Deshar|Final Letter", On: true})
	if has() {
		t.Error("you have that reward already")
	}
}

func TestPickedReward(t *testing.T) {
	a, _ := realApp(t, "20")
	key := "done|Act 4|Halls of the Dead|Tawhoa's Test"
	now := func() string {
		for _, q := range a.quests() {
			if q.key() == key {
				return q.Reward
			}
		}
		return ""
	}
	a.do(request{Action: "choice", ID: key, Text: "+5 to Dexterity"})
	if now() != "+5 to Dexterity" || !a.S.Visited[key] {
		t.Error(now())
	}
	a.do(request{Action: "choice", ID: key, Text: "+5% to Lightning Resistance"})
	if now() != "+5% to Lightning Resistance" {
		t.Error(now())
	}
}

// After "Swap it" the app asks whether you put it on, until you answer.
func TestDidYouPutItOn(t *testing.T) {
	a, _ := realApp(t, "20")
	boots := pointedAt("Boots", "Rare", "Foe Track\nWrapped Sandals", "Energy Shield: 60\n--------\nRequires: Level 11\n--------\nItem Level: 20\n--------\n+60 to maximum Life\n20% increased Movement Speed\n+30% to Cold Resistance\n+25% to Fire Resistance")
	worn, _ := parseItem(pointedAt("Boots", "Normal", "Straw Sandals", "Energy Shield: 5"))
	a.S.Worn["Boots"] = *worn
	ask := func() *askView {
		if _, err := a.check(boots); err != nil {
			t.Fatal(err)
		}
		a.last.Counting = false
		return a.asked()
	}
	q := ask()
	if q == nil || !q.Now || q.Slot != "Boots" {
		t.Fatalf("%+v %+v", q, a.last)
	}
	a.check(pointedAt("Stackable Currency", "Currency", "Verisium", "Stack Size: 1/10"))
	if q = a.asked(); q == nil || q.Now {
		t.Fatal("it should still ask after the next check", q)
	}
	a.do(request{Action: "puton", ID: "Boots"})
	if a.asked() != nil || !strings.HasPrefix(a.S.Worn["Boots"].Name, "Straw") {
		t.Error("No means no")
	}
	ask()
	if _, err := a.do(request{Action: "puton", ID: "Boots", On: true}); err != nil || a.asked() != nil || !strings.HasPrefix(a.S.Worn["Boots"].Name, "Foe Track") {
		t.Error(err, a.S.Worn["Boots"].Name)
	}
}
