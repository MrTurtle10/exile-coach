package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func craftOf(t *testing.T, a *App, text string) *CraftPlan {
	t.Helper()
	r, err := a.appraise(text)
	if err != nil {
		t.Fatal(err, text)
	}
	return r.Craft
}

// circlet writes a helmet the way the game copies it.
func circlet(rarity, level string, more string, mods ...string) string {
	name := map[string]string{"Rare": "Grim Crown\n"}[rarity] + "Twig Circlet"
	return "Item Class: Helmets\nRarity: " + rarity + "\n" + name + "\n--------\nEnergy Shield: 20\n--------\nItem Level: " + level + "\n--------\n" + strings.Join(mods, "\n") + more
}

func craftApp(t *testing.T) *App {
	raw, err := os.ReadFile("testdata/example.coach.json")
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	if a.S.Build, err = parseBuildFile(raw); err != nil {
		t.Fatal(err)
	}
	a.S.Stage, a.S.Hero = 0, "Me"
	a.heroes["Me"] = &Hero{Name: "Me", Level: 70}
	return a
}

func TestCraftSteps(t *testing.T) {
	a := craftApp(t)
	life, fire, junk, junk2 := "+100 to maximum Life", "+40% to Fire Resistance", "+200 to Accuracy Rating", "18% increased Rarity of Items found"
	for _, x := range []struct{ text, do string }{
		{circlet("Normal", "70", ""), "Orb of Transmutation"},
		{circlet("Magic", "70", "", life), "Orb of Augmentation"},
		{circlet("Magic", "70", "", life, fire), "Essence of|Regal Orb"},
		{circlet("Magic", "70", "", "+20 to Intelligence", junk), "Leave it"},
		{circlet("Rare", "70", "", life, fire, "+40% to Cold Resistance"), "Exalted Orb"},
		{circlet("Rare", "70", "", life, fire, "+40% to Cold Resistance", "+50 to maximum Energy Shield", "80% increased Energy Shield", "+20% to Chaos Resistance"), "finished"},
		{circlet("Rare", "70", "", junk, "+20 to Intelligence", junk2), "Don't spend"},
		{circlet("Rare", "70", "\n--------\nCorrupted", life), "can't be changed"},
	} {
		p := craftOf(t, a, x.text)
		if p == nil || !regexp.MustCompile(x.do).MatchString(p.Do) {
			t.Errorf("want %s, got %+v for %s", x.do, p, x.text)
		}
		if p != nil && p.Go {
			now := 0
			for _, s := range p.Steps {
				if s.State == "now" {
					now++
					if !strings.Contains(p.Do, strings.TrimSuffix(s.Use, "s, one at a time")) {
						t.Errorf("the step %q and the advice %q differ", s.Use, p.Do)
					}
				}
			}
			if now != 1 {
				t.Errorf("%d steps to do now: %+v", now, p.Steps)
			}
		}
		if p != nil && p.Go && len(p.Could) == 0 {
			t.Error("nothing to hope for", p)
		}
	}
	p := craftOf(t, a, circlet("Rare", "70", "", life, fire, "+40% to Cold Resistance"))
	if p.Room != "Room for about 2 prefixes and 1 suffix" {
		t.Error(p.Room)
	}
	for _, s := range p.Could {
		if strings.Contains(s.Text, "Fire Resistance") || s.Text == "+179 to maximum Life" {
			t.Error("it already has", s.Text)
		}
	}
	exact := craftOf(t, a, circlet("Rare", "70", "", `{ Prefix Modifier "Hale" (Tier: 3) — Life }`, "+100(90-110) to maximum Life", `{ Desecrated Prefix Modifier "Odd" (Tier: 1) }`, "+50(40-60) to maximum Energy Shield",
		`{ Suffix Modifier "of Fire" (Tier: 3) }`, "+40(36-40)% to Fire Resistance", `{ Fractured Suffix Modifier "of Ice" (Tier: 3) }`, "+40(36-40)% to Cold Resistance", `{ Suffix Modifier "of Skill" (Tier: 3) }`, "+30(25-30) to Intelligence"))
	if exact.Room != "Room for 1 prefix" {
		t.Error(exact.Room)
	}
	for _, s := range exact.Could {
		if s.Side != "Prefix" {
			t.Error("no room for", s)
		}
	}
}

func BenchmarkCraft(b *testing.B) {
	raw, _ := os.ReadFile("testdata/example.coach.json")
	build, _ := parseBuildFile(raw)
	c := bench{build, 0, nil, 70, newProfile(build, 0, nil, 70), nil}
	it, _ := parseItem(circlet("Rare", "70", "", "+100 to maximum Life"))
	r, _ := judge(*it, build, 0, nil, 70)
	for range b.N {
		c.craft(r)
	}
}

// A low item can't get the high tiers.
func TestCraftItemLevel(t *testing.T) {
	a := craftApp(t)
	most := func(level string) string {
		for _, s := range craftOf(t, a, circlet("Normal", level, "")).Could {
			if strings.HasSuffix(s.Text, " to maximum Life") && !strings.Contains(s.Text, " and ") {
				return s.Text
			}
		}
		return ""
	}
	low, high := most("5"), most("82")
	_, l := template(low)
	_, h := template(high)
	if low == "" || high == "" || l >= h {
		t.Error(low, high)
	}
}

// Every base with its own pool gets a plan for every kind of build, and never a crash.
func TestCraftEveryBase(t *testing.T) {
	if len(craftData.mods) < 300 || len(craftData.bases) < 900 || len(craftData.essences) < 60 {
		t.Fatal("too little data")
	}
	classes := map[string]string{}
	for class, slug := range itemClasses {
		classes[slug] = class
	}
	seen, plans := map[int]bool{}, atomic.Int32{}
	for name, at := range craftData.bases {
		if seen[at] || bases[name].Kind == "" {
			continue
		}
		seen[at] = true
		class := filterClass[bases[name].Kind]
		if class == "" {
			continue
		}
		each := func(t *testing.T, s style) {
			b := s.build(t)
			b.Stages[0].Gear = append(b.Stages[0].Gear, Gear{Slot: "Helmet", Class: itemClasses[class], Name: name, Mods: []string{"+100 to maximum Life"}})
			c := bench{b, 0, nil, 75, newProfile(b, 0, nil, 75), nil}
			for _, rarity := range []string{"Normal", "Magic", "Rare"} {
				it, err := parseItem("Item Class: " + class + "\nRarity: " + rarity + "\n" + name + "\n--------\nItem Level: 82\n--------\n+100 to maximum Life\n+10 to Strength")
				if err != nil {
					t.Fatal(err)
				}
				r, err := judge(*it, b, 0, nil, 75)
				if err != nil {
					t.Fatal(name, err)
				}
				if p := c.craft(r); p != nil {
					plans.Add(1)
					if p.Do == "" || p.Why == "" {
						t.Error(name, rarity, p)
					}
				} else if r.Target != "" {
					t.Error("no plan for", name, rarity)
				}
			}
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, s := range styles {
				each(t, s)
			}
		})
	}
	t.Cleanup(func() {
		if n := plans.Load(); n < 1000 {
			t.Error("only", n)
		}
	})
}

const breachTablet = "Item Class: Tablet\r\nRarity: Magic\r\nBrimming Breach Tablet of the Flow\r\n--------\r\nItem Level: 80\r\n--------\r\nAdds an Otherworldy Breach to a Map \r\n10 uses remaining (implicit)\r\n--------\r\n"

func TestTablets(t *testing.T) {
	end := "\r\n--------\r\nCan be used in a personal Map Device to add modifiers to a Map.\r\n"
	r, err := judgeTablet(breachTablet+"Map has 32(25-35)% increased number of Rare Monsters\r\n55(30-60)% increased Quantity of Hiveblood found in Map"+end, false)
	if err != nil || r.Verdict != greatTablet || r.Uses != 10 || len(r.Lines) != 2 || !strings.Contains(r.What, "Breach") {
		t.Fatalf("%v %+v", err, r)
	}
	if w, _ := judgeTablet(breachTablet+"Map has 32% increased number of Rare Monsters\r\n55% increased Quantity of Hiveblood found in Map"+end, true); !strings.Contains(w.Reason, "resistances are low") {
		t.Error(w.Reason)
	}
	one, _ := judgeTablet(breachTablet+"25% increased Gold found in Map"+end, false)
	if one.Verdict != plainTablet || !strings.Contains(one.Next, "Augmentation") {
		t.Errorf("%+v", one)
	}
	// Every line that 1.0 tablets can have, in the trade site's words.
	for _, l := range strings.Split(tabletTexts, "\n") {
		if x := readTabletLine(l); x.Level == "unknown" || x.Why == "" {
			t.Error("not known:", l)
		}
	}
	a := craftApp(t)
	if tab, err := a.check(breachTablet + "Map has 32% increased number of Rare Monsters" + end); err != nil || tab != "Gear" || a.view()["tablet"] == nil {
		t.Error(tab, err)
	}
	if _, err := a.appraise(breachTablet + "Map has 32% increased number of Rare Monsters" + end); err == nil {
		t.Error("saved a tablet as gear")
	}
	a.check(circlet("Normal", "70", ""))
	if a.tablet != nil {
		t.Error("an old tablet stayed")
	}
}

const tabletTexts = `15% increased Experience gain in Map
30% increased Gold found in Map
6% increased Pack Size in Map
10% increased Rarity of Items found in Map
Map contains an additional Azmeri Spirit
Map contains 2 additional Rare Chests
Map contains an additional Essence
Map contains an additional Summoning Circle
Map is inhabited by 1 additional Rogue Exile
Map has 35% increased Magic Monsters
Map has 18% increased Monster Rarity
Map has 30% increased number of Rare Monsters
12% increased Monster Effectiveness in Map
35% increased Quantity of Waystones found in Map
Map contains an additional Shrine
Map contains an additional Strongbox
Map has 1 additional random Modifier
Unique Monsters in Map have 1 additional Rare Modifier
Map has 80% increased chance to contain a Summoning Circle
Map has 80% increased chance to contain Azmeri Spirits
Map has 80% increased chance to contain Essences
Map has 80% increased chance to contain Rogue Exiles
Map has 80% increased chance to contain Shrines
Map has 80% increased chance to contain Strongboxes
15% increased Effectiveness of Rare Breach Monsters in Map
45% increased Quantity of Wombgifts found in Map
Breaches in Map have 10% increased Pack Size
Wombgifts have 20% chance to drop one Level higher in Map
Unstable Breaches in Map have 30% increased chance to contain Vruun, Marshal of Xesht
Unstable Breaches in Map spawn an additional Rare Monster when Stabilised
8% increased Expedition Explosive Area of Effect in Map
20% increased Expedition Monster Rarity in Map
20% increased Quantity of Expedition Logbooks dropped by Runic Monsters in Map
Map contains 20% increased number of Runic Monster Markers
Expeditions contain 1 Additional Boss encased in ice in Map
Expeditions contain 1 Additional Verisium Sentry in Map
Expeditions contain 1 buried Strongbox in Map
Expeditions contain 1 Vaal Relic in Map
The first unearthed Runic Monster will be a Rare Monster in Map
Expeditions have +35% Surpassing chance to contain an additional Verisium Remnant
Expeditions have +35% Surpassing chance to Duplicate Runic Monsters in Map
20% increased Stack size of Simulacrum Splinters found in Map
Delirium Fog in Map applies 20% increased Deliriousness to Players
Delirium Monsters in Map have 20% increased Pack Size
Delirium Encounters in Map are 20% more likely to spawn Unique Bosses
Delirium Fog in Map spawns 20% increased Fracturing Mirrors
Delirium Fog in Map spawns 20% increased Mirror Shards
Delirium Fog in Map lasts 9 additional seconds before dissipating
Delirium Fog in Map dissipates 25% slower
Slaying Rare Monsters in Map pauses the Delirium Mirror Timer for 4 seconds
Deferring Favours at Ritual Altars in Map costs 25% reduced Tribute
Rerolling Favours at Ritual Altars in Map costs 25% reduced Tribute
Favours Deferred at Ritual Altars in Map reappear 30% sooner
Favours Rerolled at Ritual Altars in Map have 5% chance to cost no Tribute
Monsters Sacrificed at Ritual Altars in Map grant 25% increased Tribute
Revived Monsters from Ritual Altars in Map have 50% increased chance to be Magic
Ritual Altars in Map allow rerolling Favours an additional time
Ritual Favours in Map have 50% increased chance to be Omens
15% increased Quantity of Items dropped by Map Bosses
25% increased Quantity of Waystones dropped by Map Bosses
50% increased Rarity of Items dropped by Map Bosses
Map Bosses grant 60% increased Experience
Areas with Powerful Map Bosses contain an additional Azmeri Spirit
2 additional Rare Monsters are spawned from Abysses in Map
25% increased chance for Abyssal monsters in Map to have Abyssal Modifiers
25% increased chance for Desecrated Currency from Abysses in Map
Abyss Pits in Map are twice as likely to have Rewards
Abyssal Monsters have 10% increased Effectiveness for each closed Pit, up to 100%
Abysses in Map have 15% increased chance to lead to an Abyssal Depths
Abysses in Map spawn 25% increased Monsters
Map contains an additional Abyss
Map has 30% chance to contain four additional Abysses
10% chance to gain an additional Crystal from Vaal Beacons in Map`

// checkFilter reads a filter as strictly as the game does: a wrong word anywhere makes it refuse the whole file.
func checkFilter(t *testing.T, text string) (blocks int) {
	t.Helper()
	open := false
	allowed := regexp.MustCompile(`^(Rarity (Normal|Magic|Rare|Unique)( (Normal|Magic|Rare|Unique))*|(Class|BaseType)( ==)? ("[^"]+" ?)+|(AreaLevel|DropLevel|Quality|Sockets|WaystoneTier|GemLevel|Base(Armour|Evasion|EnergyShield)) ?(<=|>=|>|<)? ?\d+` +
		`|SetFontSize \d+|Set(Text|Border|Background)Color \d+ \d+ \d+ \d+|MinimapIcon [012] (Red|Cyan|Orange|Yellow|Purple|White|Blue) (Circle|Diamond|Star|Hexagon|Square|Triangle)|PlayEffect (Red|Cyan|Orange|Yellow|Purple|Blue)( Temp)?|PlayAlertSound \d+ \d+)$`)
	for n, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0]); line == "" {
			continue
		}
		if line == "Show" || line == "Hide" {
			open, blocks = true, blocks+1
			continue
		}
		if !open || !allowed.MatchString(line) {
			t.Errorf("line %d: %q", n+1, line)
		}
		for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(line, -1) {
			if strings.HasPrefix(line, "Class") {
				known := m[1] == "Stackable Currency"
				for _, c := range filterClass {
					known = known || c == m[1]
				}
				if !known {
					t.Error("class", m[1])
				}
			} else if _, ok := bases[m[1]]; contains(goneBases, m[1]) || !ok && !strings.Contains(plainLook, `"`+m[1]+`"`) {
				t.Error("base", m[1])
			}
		}
	}
	return
}

func TestFilterRules(t *testing.T) {
	for _, s := range styles {
		b := s.build(t)
		b.Stages[0].Gear = append(b.Stages[0].Gear, Gear{Slot: "Helmet", Class: "helmet", Name: "Elegant Greathelm"}, Gear{Slot: "Helmet", Class: "helmet", Name: "Abyssus", Unique: true}, Gear{Slot: "Boots", Class: "boots", Name: "Made \"up\"\nShow"})
		for _, hide := range []bool{false, true} {
			if n := checkFilter(t, filterRules(b, hide)+plainLook); n < 8 {
				t.Error(s.name, n)
			}
		}
	}
	a := craftApp(t)
	a.S.Build.Name = "Odd\nHide\nname"
	text := filterRules(a.S.Build, true)
	checkFilter(t, text)
	for _, want := range []string{"BaseEnergyShield > 0", `"Hexer's Robe"`, `Class == "Amulets" "Belts" "Rings"`, "Hide #", "BaseEvasion 0", "DropLevel >= 49"} {
		if !strings.Contains(text, want) {
			t.Error("no", want)
		}
	}
	if used := regexp.MustCompile(`Hide # plain gear your build can't use[^\n]*\n.*\n.*"(Wands|Staves|Foci)"`); used.MatchString(text) {
		t.Error("hides gear the guide uses")
	}
	for _, block := range strings.Split(text, "\n\n") { // of its own kinds, only plain gear from long ago goes
		if strings.HasPrefix(block, "Hide # plain gear far below") && !(strings.Contains(block, "DropLevel <= ") && strings.Contains(block, "Rarity Normal Magic")) {
			t.Error("hides too much", block)
		}
	}
	if strings.Contains(filterRules(a.S.Build, false), "\nHide") {
		t.Error("hides without being asked")
	}
}

func TestFilterSave(t *testing.T) {
	a := craftApp(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if v, _ := json.Marshal(craftApp(t).view()["filter"]); !strings.Contains(string(v), `"names":[]`) { // null broke the whole Gear tab in 4.9
		t.Error("no filters:", string(v))
	}
	save := func(base string, hide bool) error {
		_, err := a.do(request{Action: "filter", Text: base, On: hide})
		return err
	}
	if err := save("", false); err == nil || !strings.Contains(err.Error(), "Start Path of Exile 2 once") {
		t.Fatal(err)
	}
	game := filepath.Join(home, "Documents", "My Games", "Path of Exile 2")
	os.MkdirAll(filepath.Join(game, "OnlineFilters"), 0o755)
	mine, theirs := filepath.Join(game, "mine.filter"), filepath.Join(game, "OnlineFilters", "abc123")
	os.WriteFile(mine, []byte("Show\r\n\tRarity Rare\r\n"), 0o600)
	os.WriteFile(theirs, []byte("#Online Item Filter\n#name:Some Strict One\n#version:1\nHide\n\tRarity Normal\n"), 0o600)
	a.filtersAt = time.Time{}
	st := func() obj { a.filtersAt = time.Time{}; return a.filterState() }
	if v := st(); strings.Join(v["names"].([]string), ",") != "mine,Some Strict One" || v["made"] != false {
		t.Fatal(v)
	}
	if err := save("Some Strict One", true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(game, ownFilter))
	text := string(raw)
	if !strings.HasSuffix(text, "Hide\r\n\tRarity Normal\r\n") || strings.Contains(text, "Mirror of Kalandra") || !strings.Contains(text, "Hexer's Robe") || strings.Contains(strings.ReplaceAll(text, "\r\n", ""), "\n") {
		t.Error("the file:", text[len(text)-200:])
	}
	if v := st(); v["made"] != true || v["old"] != false || v["base"] != "Some Strict One" || v["hide"] != true || len(v["names"].([]string)) != 2 {
		t.Error(v)
	}
	os.Chtimes(theirs, time.Now(), time.Now().Add(time.Hour))
	if v := st(); v["old"] != true {
		t.Error("the filter below changed", v)
	}
	if save("", false); st()["old"] != false {
		t.Error("made again", st())
	}
	b := *a.S.Build
	b.Stages = append([]Stage{}, b.Stages...)
	b.Stages[0].Gear = append(append([]Gear{}, b.Stages[0].Gear...), Gear{Slot: "Gloves", Class: "gloves", Name: "Stocky Mitts"})
	a.S.Build = &b
	if st()["old"] != true {
		t.Error("the guide changed")
	}
	if save("no such", false) == nil {
		t.Error("a filter that isn't there")
	}
	if x, _ := os.ReadFile(mine); string(x) != "Show\r\n\tRarity Rare\r\n" {
		t.Error("touched the player's filter")
	}
}

// A stat the player ticks comes first, and says so when it no longer fits.
func TestCraftWish(t *testing.T) {
	a := craftApp(t)
	life := "+100 to maximum Life"
	p := craftOf(t, a, circlet("Magic", "70", "", life))
	if len(p.Could) < 3 {
		t.Fatalf("%+v", p)
	}
	last := p.Could[len(p.Could)-1]
	r, err := a.judge(mustItem(t, circlet("Magic", "70", "", life)))
	if err != nil {
		t.Fatal(err)
	}
	a.last = r
	if err := a.wish(last.Key, true); err != nil || a.last.Craft.Could[0].Key != last.Key || !a.last.Craft.Could[0].Want {
		t.Errorf("%v %+v", err, a.last.Craft.Could)
	}
	if err := a.wish(last.Key, false); err != nil || a.last.Craft.Could[0].Key == last.Key {
		t.Errorf("it stays first: %+v", a.last.Craft.Could)
	}
}

func mustItem(t *testing.T, text string) Item {
	t.Helper()
	it, err := parseItem(text)
	if err != nil {
		t.Fatal(err)
	}
	return *it
}
