package main

import "testing"

func TestCompare(t *testing.T) {
	a, _ := realApp(t, "4")
	see := func(text string) *ItemReport {
		t.Helper()
		if _, err := a.check(text); err != nil {
			t.Fatal(err)
		}
		return a.last
	}
	worn := item("Helmets", "Magic", "Twig Circlet of the Seal", "Energy Shield: 19", "+8% to Cold Resistance")
	better := item("Helmets", "Rare", "Doom Crown\nTwig Circlet", "Energy Shield: 30", "+5% to Cold Resistance", "+20 to maximum Life", "+4 to Strength")
	if r := see(better); r.Swap != "" || len(r.Pairs) != 0 {
		t.Error("nothing to compare with yet", r.Swap, r.Pairs)
	}
	// Copying what you wear and pressing F7 saves it, then brings back the item you asked about.
	if _, err := a.wearCopied(worn, false); err != nil {
		t.Fatal(err)
	}
	r := a.last
	if a.S.Worn["Helmet"].Name != "Twig Circlet of the Seal" || r.Item.Name != "Doom Crown, Twig Circlet" || r.Swap != "swap" {
		t.Fatal(a.S.Worn, r.Item.Name, r.Swap, r.Reason)
	}
	want := map[string][3]string{"Energy Shield": {"19", "30", "up"}, "Cold Resistance": {"+8%", "+5%", "down"}, "Maximum Life": {"", "+20", "up"}}
	for _, p := range r.Pairs {
		if w, ok := want[p.Name]; ok {
			if w != [3]string{p.Yours, p.New, p.Way} {
				t.Error(p)
			}
			delete(want, p.Name)
		}
	}
	if len(want) != 0 {
		t.Error("missing rows", want, r.Pairs)
	}
	// F7 on the item you just checked still wears that one.
	if _, err := a.wearCopied(better, false); err != nil || a.S.Worn["Helmet"].Name != "Doom Crown, Twig Circlet" {
		t.Error(err, a.S.Worn)
	}
	if r := see(worn); r.Swap != "keep" {
		t.Error(r.Swap, r.Reason)
	}
	if r := see(better); r.Swap != "" || r.Verdict != "Wearing" {
		t.Error(r.Swap, r.Verdict)
	}
	for _, v := range a.gearOverview() {
		if v.Slot == "Helmet" && (v.Name == "" || v.Score == 0) {
			t.Error(v)
		}
	}
	if p := pairs([]Line{{Text: "10% reduced Movement Speed", Level: "bad"}}, nil); p[0].Way != "up" {
		t.Error("losing a drawback is good", p)
	}
	if p := pairs(nil, []Line{{Text: "-5% to Cold Resistance", Level: "bad"}}); p[0].Way != "down" {
		t.Error("a minus is bad", p)
	}
}
