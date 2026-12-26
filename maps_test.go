package main

import (
	"regexp"
	"strings"
	"testing"
)

// waystone writes what the game copies in version 1.0.1. The layout comes from pastes in bug reports of trade tools.
func waystone(tier, revives string, mods ...string) string {
	return "Item Class: Waystones\r\nRarity: Rare\r\nAbandoned Bearings\r\nWaystone (Tier " + tier + ")\r\n--------\r\nMonster Level: 79\r\nRevives Available: " + revives + " (augmented)\r\nItem Rarity: +37% (augmented)\r\nPack Size: +9% (augmented)\r\nMonster Effectiveness: +44% (augmented)\r\nWaystone Drop Chance: +125% (augmented)\r\n--------\r\nItem Level: 80\r\n--------\r\n" +
		"{ Prefix Modifier \"Tough\" (Tier: 1) }\r\n" + strings.Join(mods, "\r\n{ Suffix Modifier \"of Something\" (Tier: 1) }\r\n") +
		"\r\n--------\r\nCan be used in a Map Device, allowing you to enter a Map. Waystones can only be used once.\r\n--------\r\nCorrupted\r\n"
}

// mapTexts are the modifiers waystones can have in 1.0.1, at several sizes.
var mapTexts = []string{"Monsters deal 7(5-9)% of Damage as Extra Fire", "Monsters deal 24(20-24)% of Damage as Extra Fire", "Monsters deal 12(10-14)% of Damage as Extra Cold", "Monsters deal 22(20-24)% of Damage as Extra Cold",
	"Monsters deal 9(5-9)% of Damage as Extra Lightning", "Monsters deal 21(20-24)% of Damage as Extra Lightning", "Monsters deal 8(5-9)% of Damage as Extra Chaos", "Monsters deal 23(20-24)% of Damage as Extra Chaos",
	"6(5-9)% increased Monster Damage", "22(20-24)% increased Monster Damage", "Monsters have 13(10-15)% increased Attack, Cast and Movement Speed", "21% increased Monster Movement Speed", "23% increased Monster Attack Speed", "22% increased Monster Cast Speed",
	"Monsters have 100(80-120)% increased Critical Hit Chance", "Monsters have 280(260-300)% increased Critical Hit Chance", "Monsters have +28(26-30)% to Critical Damage Bonus", "12(10-14)% more Monster Life", "25(20-25)% more Monster Life",
	"+22(20-24)% Monster Elemental Resistances", "+39(35-40)% Monster Elemental Resistances", "Monsters are Armoured", "Monsters are Evasive", "Monsters gain 20(12-25)% of maximum Life as Extra maximum Energy Shield",
	"Monsters have 15(13-19)% chance to Poison on Hit", "Monsters have 38(34-40)% chance to Poison on Hit", "Monsters have 22(20-25)% chance to inflict Bleeding on Hit", "Monsters have 74(70-79)% increased Ailment Threshold", "Monsters have 65(60-69)% increased Stun Threshold",
	"Monsters Break Armour equal to 40(30-45)% of Physical Damage dealt", "Monsters have 45(40-50)% increased Accuracy Rating", "Monsters have 105(100-110)% increased Stun Buildup", "Monster have 125(120-130)% increased Elemental Ailment Application",
	"Monsters fire 2 additional Projectiles", "Monsters have 50% increased Area of Effect", "Players are periodically Cursed with Enfeeble", "Players are periodically Cursed with Temporal Chains", "Players are periodically Cursed with Elemental Weakness",
	"Area has patches of Ignited Ground", "Area has patches of Chilled Ground", "Area has patches of Shocked Ground", "Monster Damage Penetrates 7(6-8)% Elemental Resistances", "Monster Damage Penetrates 15(14-16)% Elemental Resistances",
	"-3(-4--3)% maximum Player Resistances", "-9(-10--8)% maximum Player Resistances", "Players gain 33(30-35)% reduced Flask Charges", "Players have 38(36-40)% less Recovery Rate of Life and Energy Shield", "Players have 25(30-25)% less Cooldown Recovery Rate",
	"Monsters take 28(26-30)% reduced Extra Damage from Critical Hits", "45(40-50)% less effect of Curses on Monsters", "Area has patches of Mana Siphoning Ground (desecrated)", "Players in Area are 85% Delirious (enchant)", "Unique Monsters have 1 additional Modifier (enchant)"}

func (s style) sees(t *testing.T) *profile {
	return newProfile(s.build(t), 0, nil, 75)
}

func styleNamed(name string) style {
	for _, s := range styles {
		if s.name == name {
			return s
		}
	}
	panic(name)
}

// mapLine judges one modifier for one style.
func mapLine(t *testing.T, name string, resist map[string]int, text string) Line {
	t.Helper()
	r, err := judgeMap(waystone("11", "2", text), styleNamed(name).sees(t), resist)
	if err != nil || len(r.Lines) != 1 {
		t.Fatal(name, text, err, r)
	}
	return r.Lines[0]
}

func TestEveryMapLine(t *testing.T) {
	if len(mapTexts) < 40 {
		t.Fatal("too few texts", len(mapTexts))
	}
	for _, res := range []map[string]int{nil, {"Fire": 75, "Cold": 80, "Lightning": 76, "Chaos": 10}, {"Fire": 20, "Cold": 40, "Lightning": -5, "Chaos": -30}} {
		for _, s := range styles {
			r, err := judgeMap(waystone("15", "0", mapTexts...), s.sees(t), res)
			if err != nil || len(r.Lines) != len(mapTexts) || r.Verdict != skipMap {
				t.Fatal(s.name, err, len(r.Lines), r.Verdict)
			}
			for i, l := range r.Lines {
				if l.Level == "unknown" || l.Why == "" || strings.ContainsAny(l.Text, "()") || strings.Contains(l.Why, "—") {
					t.Error(s.name, l)
				}
				if i > 0 && l.credit > r.Lines[i-1].credit {
					t.Error("not sorted", l)
				}
			}
		}
	}
}

func TestMapFacts(t *testing.T) {
	r, err := judgeMap(waystone("15", "0", "Monsters are Armoured"), styleNamed("chaos").sees(t), nil)
	if err != nil || r.Tier != 15 || r.MonsterLevel != 79 || r.Revives != 0 || r.Name != "Abandoned Bearings" || r.Rarity != "Rare" || r.Verdict != careful {
		t.Fatalf("%v %+v", err, r)
	}
	if len(r.Rewards) != 4 || r.Rewards[0] != (MapReward{"Item Rarity", "+37%"}) || !strings.Contains(r.Hint, "one death ends the map") {
		t.Errorf("%+v", r)
	}
	// An older layout, and one without modifiers.
	old := "Item Class: Waystones\nRarity: Rare\nSavage Resolve\nWaystone (Tier 15)\n--------\nWaystone Tier: 15\nRevives Available: 0 (augmented)\nMonster Pack Size: +30% (augmented)\nRare Monsters: +90% (augmented)\nWaystone Drop Chance: +120% (augmented)\n--------\nItem Level: 80\n--------\nPlayers in Area are 85% Delirious (enchant)\n--------\n41% more Monster Life\nMonsters are Armoured\n--------\nCan be used in a Map Device, allowing you to enter a Map.\n--------\nCorrupted"
	if r, err = judgeMap(old, styleNamed("bear").sees(t), nil); err != nil || r.MonsterLevel != 79 || len(r.Lines) != 3 || len(r.Rewards) != 3 || r.Rewards[0].Name != "Pack Size" {
		t.Errorf("%v %+v", err, r)
	}
	plain := "Item Class: Waystones\nRarity: Normal\nWaystone (Tier 3)\n--------\nMonster Level: 67\n--------\nItem Level: 68\n--------\nCan be used in a Map Device, allowing you to enter a Map."
	if r, err = judgeMap(plain, styleNamed("bear").sees(t), nil); err != nil || r.Name != "Waystone" || r.Tier != 3 || r.Revives != -1 || r.Verdict != safeRun || len(r.Lines) != 0 {
		t.Errorf("%v %+v", err, r)
	}
	low := styleNamed("bear").sees(t)
	low.level = 66
	if r, _ = judgeMap(waystone("15", "4", "Monsters are Armoured"), low, nil); r.Verdict != careful || !strings.Contains(r.Hint, "tier 2") {
		t.Errorf("%+v", r)
	}
}

func TestMapDanger(t *testing.T) {
	good, poor := map[string]int{"Fire": 75, "Cold": 75, "Lightning": 75, "Chaos": 0}, map[string]int{"Fire": 75, "Cold": 30, "Lightning": 75, "Chaos": 0}
	for _, c := range []struct {
		style, text string
		resist      map[string]int
		level       string
	}{
		{"quarterstaff", "Monsters deal 23% of Damage as Extra Chaos", nil, "none"}, // Chaos Inoculation
		{"quarterstaff", "Monsters have 40% chance to Poison on Hit", nil, "none"},
		{"quarterstaff", "Monsters have 25% chance to inflict Bleeding on Hit", nil, "none"},
		{"chaos", "Monsters deal 23% of Damage as Extra Chaos", nil, "bad"}, // energy shield
		{"slams", "Monsters deal 23% of Damage as Extra Chaos", nil, "some"},
		{"slams", "Monsters Break Armour equal to 40% of Physical Damage dealt", nil, "some"},
		{"chaos", "Monsters Break Armour equal to 40% of Physical Damage dealt", nil, "none"},
		{"lightning bow", "Monsters have 45% increased Accuracy Rating", nil, "some"},
		{"slams", "Monsters have 45% increased Accuracy Rating", nil, "none"},
		{"chaos", "Players have 38% less Recovery Rate of Life and Energy Shield", nil, "bad"},
		{"slams", "Players have 38% less Recovery Rate of Life and Energy Shield", nil, "some"},
		{"chaos", "50% less effect of Curses on Monsters", nil, "some"},
		{"slams", "50% less effect of Curses on Monsters", nil, "none"},
		{"chaos", "+39% Monster Elemental Resistances", nil, "none"},
		{"fire", "+39% Monster Elemental Resistances", nil, "some"},
		{"fire", "Monsters are Evasive", nil, "none"},
		{"slams", "Monsters are Evasive", nil, "some"},
		{"minions", "Players are periodically Cursed with Enfeeble", nil, "none"},
		{"slams", "Monsters deal 22% of Damage as Extra Cold", good, "some"},
		{"slams", "Monsters deal 22% of Damage as Extra Cold", poor, "bad"},
		{"slams", "Monster Damage Penetrates 7% Elemental Resistances", good, "some"},
		{"slams", "Monster Damage Penetrates 7% Elemental Resistances", poor, "bad"},
		{"slams", "8% more Pack size", nil, "good"},
		{"slams", "Something the app has never seen", nil, "unknown"},
	} {
		if l := mapLine(t, c.style, c.resist, c.text); l.Level != c.level {
			t.Errorf("%s: want %s, got %+v", c.style, c.level, l)
		}
	}
}

func TestMapVerdicts(t *testing.T) {
	good := map[string]int{"Fire": 75, "Cold": 75, "Lightning": 75, "Chaos": 0}
	for _, c := range []struct {
		style, revives, verdict string
		mods                    []string
	}{
		{"slams", "4", safeRun, []string{"25% more Monster Life", "Area has patches of Chilled Ground"}},
		{"slams", "2", careful, []string{"Monsters have 280% increased Critical Hit Chance", "25% more Monster Life"}},
		{"chaos", "0", skipMap, []string{"Players have 38% less Recovery Rate of Life and Energy Shield", "Monsters deal 23% of Damage as Extra Chaos"}},
		{"slams", "2", skipMap, []string{"-9% maximum Player Resistances", "Monster Damage Penetrates 15% Elemental Resistances", "Monsters have 280% increased Critical Hit Chance"}},
	} {
		r, err := judgeMap(waystone("11", c.revives, c.mods...), styleNamed(c.style).sees(t), good)
		if err != nil || r.Verdict != c.verdict || len(r.Worst) > 2 || r.Verdict == skipMap && len(r.Worst) != 2 {
			t.Errorf("want %s: %v %+v", c.verdict, err, r)
		}
		t.Log(r.Verdict, "|", r.Reason, "|", r.Hint)
	}
}

func TestMapSearch(t *testing.T) {
	seen := map[string]bool{}
	for _, res := range []map[string]int{nil, {"Fire": 0, "Cold": 0, "Lightning": 0, "Chaos": -60}} {
		for _, s := range styles {
			p := s.sees(t)
			f := mapSearch(p, res)
			if len(f) < 3 || len(f) > 250 || f[0] != '"' || f[len(f)-1] != '"' {
				t.Fatal(s.name, f)
			}
			re := regexp.MustCompile(strings.Trim(f, `"`))
			v := newMapView(p, res)
			for _, r := range mapRules { // it lights up exactly the lines called dangerous
				if l, _ := v.readMapLine(r.sample); r.find != "" && re.MatchString(strings.ToLower(r.sample)) != (l.Level == "bad") {
					t.Error(s.name, f, l)
				}
			}
			if re.MatchString(strings.ToLower(waystone("15", "0", "25% more Monster Life"))) {
				t.Error("lights up any waystone", f)
			}
			if !seen[f] {
				seen[f] = true
				t.Log(s.name, len(f), f)
			}
		}
	}
	for i, r := range mapRules { // each sample belongs to its own rule
		v := newMapView(styles[0].sees(t), nil)
		if _, got := v.readMapLine(r.sample); got != &mapRules[i] {
			t.Error("another rule takes", r.sample)
		}
	}
}

func TestMapCheck(t *testing.T) {
	a, _ := realApp(t, "72")
	see := func(text string) (string, error) { t.Helper(); return a.check(text) }
	if tab, err := see(waystone("11", "2", "Monsters are Armoured")); err != nil || tab != "Gear" || a.mapped == nil || a.last != nil || a.gem != nil || a.view()["map"] != a.mapped {
		t.Fatal(tab, err, a.mapped)
	}
	if al := a.alerts[len(a.alerts)-1]; len(al.Title+al.Text) > 160 || !strings.Contains(al.Title, "tier 11 waystone") {
		t.Error(al)
	}
	if _, err := a.wearCopied(a.lastText, false); err == nil {
		t.Error("nobody wears a waystone")
	}
	if err := a.scanItem(a.lastText); err == nil || !strings.Contains(err.Error(), "Press F6") {
		t.Error(err)
	}
	if _, err := see(item("Helmets", "Magic", "Twig Circlet", "Energy Shield: 19")); err != nil || a.mapped != nil || a.last == nil {
		t.Error("the waystone should make way", err)
	}
	for _, x := range []string{item("Stackable Currency", "Currency", "Exalted Orb", "Stack Size: 1/20"), item("Tablet", "Magic", "Breach Tablet", "10% increased Pack Size"),
		"Item Class: Waystones", "Item Class: Waystones\nRarity: Rare\nWaystone (Tier 2)\n--------\nUnidentified"} {
		see(waystone("1", "5", "Monsters are Armoured"))
		if _, err := see(x); err == nil || a.mapped != nil || a.last != nil {
			t.Error("should be refused", x, err)
		}
	}
	for _, x := range []string{"Item Class: Waystones\n--------\n", "Item Class: Waystones\r\nRarity: Magic\r\n--------\r\n: \r\n%\r\n-\r\nTier: x\r\nRevives Available: many\r\n--------", waystone("999999999999999999999", "x", "", "%", "((((", "+-%")} {
		see(x) // it only has to survive these
	}
	if a.endgame = false; a.view()["mapFind"] != nil {
		t.Error("search text before maps")
	}
	if a.endgame = true; a.view()["mapFind"] == nil {
		t.Error("no search text in maps")
	}
	if a.mapResists() != nil {
		t.Error("too little gear is saved to judge resistances")
	}
}
