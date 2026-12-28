package main

import (
	"reflect"
	"slices"
	"testing"
)

// The game doesn't log most rewards, so the app asks what the Character window shows.
func TestSheetRows(t *testing.T) {
	a, _ := realApp(t, "10")
	a.act = 2
	for i := range 6 {
		a.S.Worn[string(rune('a'+i))] = Item{Name: "x"}
	}
	a.sums.numbers, a.sums.who = &Numbers{}, a.who()
	a.sums.numbers.Stats = map[string]float64{"life": 381, "coldRes": 39, "spirit": 0}
	want := []sheetRow{{"done|Act 1|Clearfell|Beira of the Rotten Pack", "Cold resistance", 39, 49, true, nil}, {"done|Act 1|Freythorn|The King in the Mists", "Spirit", 0, 30, false, nil}, {"done|Act 1|Ogham Manor|Candlemass, the Living Rite", "Life", 381, 401, false, nil}}
	if got := a.matches(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	a.do(request{Action: "quest", ID: want[0].ID, On: true})
	a.do(request{Action: "unmatched", ID: want[1].ID})
	if got := a.matches(); len(got) != 1 || got[0].Name != "Life" {
		t.Errorf("%+v", got)
	}
}

func TestBothSides(t *testing.T) {
	l := []cardLine{{"+1% survival", "ok"}, {"+25 energy shield", "ok"}, {"+15% fire resistance", "ok"}, {"-15% cold resistance", "bad"}, {"-11% lightning resistance", "bad"}}
	kinds := func(l []cardLine) (n [2]int) {
		for _, x := range l {
			n[btoi(x.Kind == "bad")]++
		}
		return
	}
	if k := kinds(bothSides(l, false, true)); k != [2]int{2, 2} {
		t.Error("even", k)
	}
	if k := kinds(bothSides(l, false, false)); k != [2]int{1, 2} {
		t.Error("keep", k)
	}
	if k := kinds(bothSides(l, true, false)); k != [2]int{2, 1} {
		t.Error("swap", k)
	}
	if k := kinds(bothSides(l[:3], false, false)); k != [2]int{3, 0} {
		t.Error("only gains", k)
	}
}

func TestOneTierOfASupport(t *testing.T) {
	own := []Gem{{Name: "Essence Drain", Supports: []string{"Swift Affliction I", "Zenith I"}}, {Name: "Chaos Bolt", Supports: []string{"Swift Affliction I"}}}
	got := notTwice(own, []Gem{{Name: "Essence Drain", Supports: []string{"Swift Affliction II"}}})
	if !slices.Equal(got[0].Supports, []string{"Zenith I"}) || len(got[1].Supports) != 1 || len(own[0].Supports) != 2 {
		t.Errorf("%+v", got)
	}
}

// A magic item level with yours stays when one orb could put it ahead.
func TestKeepAnEvenItemToCraft(t *testing.T) {
	a, _ := realApp(t, "10")
	it := Item{Class: "Gloves", Rarity: "Magic", Name: "Test"}
	r := &ItemReport{Item: it, CanWear: true, Swap: "even", Craft: &CraftPlan{Go: true, Do: "Regal Orb"}}
	if f := a.fate(r); f == nil || f.Word != doKeep {
		t.Errorf("%+v", f)
	}
	r.Craft.Go = false
	if f := a.fate(r); f == nil || f.Word == doKeep {
		t.Errorf("without a plan: %+v", f)
	}
}
