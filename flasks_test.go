package main

import (
	"strings"
	"testing"
)

const flaskText = "Item Class: Mana Flasks\nRarity: %R\n%N\n--------\nRecovers %A Mana over %T Seconds\nConsumes 10 of 75 Charges on use\nCurrently has 0 Charges\n--------\nRequires: Level %L\n--------\nItem Level: 20\n--------\n%M"

func flask(t *testing.T, rarity, name, amount, time, level, mods string) Item {
	it, err := parseItem(strings.NewReplacer("%R", rarity, "%N", name, "%A", amount, "%T", time, "%L", level, "%M", mods).Replace(flaskText))
	if err != nil {
		t.Fatal(err)
	}
	return *it
}

const undiluted = "{ Prefix Modifier \"Undiluted\" (Tier: 5) }\n46(46-50)% increased Recovery rate\n"

// Guides say nothing about flask stats, so what a flask gives decides.
func TestFlasks(t *testing.T) {
	a, _ := realApp(t, "20")
	mine := flask(t, "Magic", "Undiluted Greater Mana Flask", "90", "1.70 (augmented)", "12", undiluted)
	a.S.Worn["Mana flask"] = mine
	check := func(it Item) *ItemReport {
		r, err := judge(it, a.S.Build, a.stageIndex(), a.S.Worn, 20)
		if err != nil {
			t.Fatal(err)
		}
		r.Fate = a.fate(r)
		return r
	}
	better := check(flask(t, "Magic", "Undiluted Grand Mana Flask of the Foliage", "110", "1.70 (augmented)", "16", undiluted+"{ Suffix Modifier \"of the Foliage\" (Tier: 3) }\nGains 0.15 Charges per Second\n"))
	if better.Swap != "swap" || !strings.Contains(better.Reason, "110 mana in 1.7 seconds") {
		t.Errorf("bigger with the same prefix: %s %s", better.Swap, better.Reason)
	}
	plain := check(flask(t, "Normal", "Grand Mana Flask", "110", "2.50", "16", ""))
	if plain.Swap != "even" || plain.Fate == nil || plain.Fate.Word != doKeep || !strings.Contains(plain.Fate.Why, "Transmutation") {
		t.Errorf("bigger but plain: %s %+v", plain.Swap, plain.Fate)
	}
	if r := check(flask(t, "Normal", "Lesser Mana Flask", "50", "2", "1", "")); r.Swap != "keep" {
		t.Errorf("smaller: %s", r.Swap)
	}
	if r := check(flask(t, "Normal", "Colossal Mana Flask", "180", "2.5", "30", "")); r.Swap != "later" {
		t.Errorf("too high: %s", r.Swap)
	}
	if r := check(mine); !strings.Contains(r.Reason, "Grand Mana Flask") {
		t.Errorf("worn: %s", r.Reason)
	}
}

// An essence names its stat, so the app can say which piece it's for.
func TestEssences(t *testing.T) {
	a, _ := realApp(t, "20")
	belt := Item{Class: "Belts", Rarity: magic, Name: "Wide Belt of the Lizard", Base: "Wide Belt", Raw: "x", Mods: []string{"2.5 Life Regeneration per second"}}
	a.S.Worn = map[string]Item{"Belt": belt}
	ask := func(name string) *OrbReport {
		if err := a.checkOrb(name, "Item Class: Stackable Currency\nRarity: Currency\n"+name+"\n--------\nStack Size: 1/10\n", nil); err != nil {
			t.Fatal(err)
		}
		return a.orb
	}
	if r := ask("Lesser Essence of Insulation"); r.Right != "yes" || r.For != belt.Name || !strings.Contains(r.Why, "+11-15% to Fire Resistance") {
		t.Errorf("%+v", r)
	}
	belt.Mods = []string{"+12% to Fire Resistance"}
	a.S.Worn["Belt"] = belt
	if r := ask("Lesser Essence of Insulation"); r.Right == "yes" {
		t.Errorf("it has that stat: %+v", r)
	}
	if r := ask("Lesser Essence of Ice"); r.Right != "" || !strings.Contains(r.Use, "no use") {
		t.Errorf("%+v", r)
	}
}

// F7 on something in the bag that the game won't let you put on must not replace what you wear.
func TestCantWearUnmet(t *testing.T) {
	a, _ := realApp(t, "20")
	text := func(name, needs, life string) string {
		return "Item Class: Gloves\nRarity: Rare\n" + name + "\n--------\nRequires: Level 16, " + needs + "\n--------\nItem Level: 20\n--------\n+" + life + " to maximum Life\n+20% to Fire Resistance"
	}
	if _, err := a.wearCopied(text("Glyph Fist\nAged Cuffs", "13 Str, 13 Int", "20"), true); err != nil {
		t.Fatal(err)
	}
	_, err := a.wearCopied(text("Storm Hand\nBound Bracers", "22 (unmet) Dex", "80"), true)
	if err == nil || !strings.Contains(err.Error(), "22 Dexterity") || !strings.HasPrefix(a.S.Worn["Gloves"].Name, "Glyph Fist") {
		t.Errorf("%v, saved %s", err, a.S.Worn["Gloves"].Name)
	}
	if a.last == nil || a.last.Swap != "later" || !strings.Contains(a.last.Need, "Dexterity") {
		t.Errorf("%+v", a.last)
	}
}
