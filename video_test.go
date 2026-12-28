package main

import (
	"slices"
	"strings"
	"testing"
)

const ironRune = "Item Class: Augment\nRarity: Currency\nLesser Iron Rune\n--------\nStack Size: 1/10\n--------\n" +
	"Martial Weapon: 14% increased Physical Damage\nWand or Staff: 25% increased Spell Damage\nArmour: 14% increased Armour, Evasion and Energy Shield\n"

// A rune's answer names the piece it belongs in, or says that nothing has room for it.
func TestRunePlace(t *testing.T) {
	a, _ := realApp(t, "10")
	wand := item("Wands", "Magic", "Withered Wand", "Sockets: S ", "--------", "10% increased Spell Damage")
	see := func(text string) *ItemReport {
		t.Helper()
		if _, err := a.check(text); err != nil {
			t.Fatal(err)
		}
		return a.last
	}
	if r := see(ironRune); r.Verdict != "Save it" || !strings.Contains(r.Reason, "wand or staff") {
		t.Errorf("no gear: %s, %s", r.Verdict, r.Reason)
	}
	see(wand)
	a.use()
	if r := see(ironRune); r.Verdict != "Useful" || !strings.Contains(r.Reason, "Put it in your Withered Wand") {
		t.Errorf("a free socket: %s, %s", r.Verdict, r.Reason)
	}
	see(wand + "\n--------\n5% increased Cast Speed (rune)")
	a.use()
	if r := see(ironRune); r.Verdict != "Save it" {
		t.Errorf("a full socket: %s, %s", r.Verdict, r.Reason)
	}
	// An orb is never meant for the rune you checked before it, and it gets a card of its own.
	if a.check(orbText("Regal Orb", "1/20")); a.orb == nil || a.orb.For != "" || a.orb.Right != "" {
		t.Errorf("%+v", a.orb)
	}
	if c := a.answer(""); c == nil || c.Word != "Regal Orb" || len(c.Lines) == 0 {
		t.Errorf("%+v", c)
	}
	if a.check(orbText("Artificer's Orb", "1/20")); a.orb.Mine != "" {
		t.Error("the wand has its socket", a.orb.Mine)
	}
}

func TestRuneGoesOn(t *testing.T) {
	for _, c := range []struct {
		on, class string
		fits      bool
	}{{"Martial Weapon", "Bows", true}, {"Martial Weapon", "Wands", false}, {"Wand or Staff", "Staves", true}, {"Wand or Staff", "Quarterstaves", false}, {"Armour", "Foci", true}, {"Armour", "Belts", false},
		{"Body Armour", "Body Armours", true}, {"Body Armour", "Boots", false}, {"All Equipment", "Gloves", true}, {"All Equipment", "Rings", false}, {"Boots", "Boots", true}, {"Bow", "Crossbows", false}} {
		if runeGoesOn(c.on, Item{Class: c.class}) != c.fits {
			t.Error(c)
		}
	}
}

// F6 on the piece you just took off must not claim that you wear it.
func TestTakenOff(t *testing.T) {
	a, _ := realApp(t, "10")
	old, better := item("Gloves", "Magic", "Torn Gloves", "+5 to maximum Energy Shield"), item("Gloves", "Rare", "Grim Grip\nTorn Gloves", "+40 to maximum Energy Shield", "+60 to maximum Life", "+20% to Fire Resistance")
	a.check(old)
	a.use()
	if a.check(better); a.last.Swap != "swap" {
		t.Fatal(a.last.Swap, a.last.Reason)
	}
	if a.check(old); a.last.Offered == "" {
		t.Fatal("it claims you still wear the old gloves")
	}
	if w, _ := a.last.word(); w != "Still wearing this?" {
		t.Error(w)
	}
	if _, err := a.do(request{Action: "wear", ID: "offered"}); err != nil || !strings.Contains(a.S.Worn["Gloves"].Name, "Grim Grip") {
		t.Error(err, a.S.Worn["Gloves"].Name)
	}
	if a.check(better); !a.last.same || a.last.Offered != "" {
		t.Errorf("%+v", a.last)
	}
}

func TestSwapShowsLife(t *testing.T) {
	l := withPools([]Change{{"survival", 0.1}, {"cold resistance (49% → 39%)", -10.0}}, map[string]float64{"life": 343, "mana": 361}, map[string]float64{"life": 369, "mana": 363})
	if len(l) != 3 || l[1].Name != "maximum life" || l[1].Change != "+26" {
		t.Errorf("%+v", l)
	}
	if l := addUp(addUp([]string{"+10 to Intelligence"}, "+13 to maximum Life"), "+25 to maximum Life"); !slices.Equal(l, []string{"+10 to Intelligence", "+38 to maximum Life"}) {
		t.Error(l)
	}
}
