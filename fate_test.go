package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Plain gear, a drop with sockets, and so on: the word has to fit what the item gives.
func TestFate(t *testing.T) {
	a, _ := realApp(t, "10")
	a.S.Worn["Helmet"] = Item{Class: "Helmets", Rarity: "Rare", Name: "Good Helmet, Beaded Circlet", Base: "Beaded Circlet", Mods: []string{"Energy Shield: 90", "+80 to maximum Life", "+40% to Cold Resistance", "+35% to Fire Resistance"}}
	helm := func(rarity, name, props string, mods ...string) string {
		return "Item Class: Helmets\nRarity: " + rarity + "\n" + name + "\n--------\n" + props + "Energy Shield: 20\n--------\nRequires: Level 5\n--------\nItem Level: 70\n--------\n" + strings.Join(mods, "\n") + "\n"
	}
	for _, x := range []struct{ name, text, word, why string }{
		{"plain", helm("Normal", "Twig Circlet", ""), doLeave, "bag space"},
		{"magic", helm("Magic", "Sturdy Twig Circlet of the Moon", "", "+3 to Intelligence"), doDisenchant, "Transmutation Shard"},
		{"rare", helm("Rare", "Grim Crown\nTwig Circlet", "", "+3 to Intelligence", "+4 to Strength", "10% increased Light Radius"), doDisenchant, "Regal Shard"},
		{"socket", strings.Replace(helm("Rare", "Grim Crown\nTwig Circlet", "", "+3 to Intelligence", "+4 to Strength"), "Item Level: 70\n", "Sockets: S \n--------\nItem Level: 70\n", 1), doSalvage, "Artificer's Shard for its socket"},
		{"quality", helm("Magic", "Superior Twig Circlet", "Quality: +12% (augmented)\n", "+3 to Intelligence"), doSalvage, "quality currency"},
		{"strange base", helm("Normal", "Exceptional Twig Circlet", "Quality: +26% (augmented)\n"), doPrice, "crafters"},
		{"unique", helm("Unique", "Crown of Eyes\nHewn Mask", "", "+3 to Intelligence"), doPrice, "Chance Shard"},
		{"two high stats", helm("Rare", "Grim Crown\nTwig Circlet", "", "+43% to Fire Resistance", "+43% to Lightning Resistance", "+3 to Strength"), "", ""},
	} {
		if err := a.checkItem(x.text); err != nil {
			t.Fatal(x.name, err)
		}
		r := a.last
		if r.Fate == nil {
			t.Errorf("%s: no word. %s %s", x.name, r.Swap, r.Reason)
			continue
		}
		t.Logf("%s: %s, %s | %s %s", x.name, r.Fate.Word, r.Fate.Why, r.Swap, r.Reason)
		if x.word != "" && (r.Fate.Word != x.word || !strings.Contains(r.Fate.Why, x.why)) {
			t.Errorf("%s: %+v", x.name, *r.Fate)
		}
	}
	if err := a.checkItem(helm("Rare", "Best Crown\nBeaded Circlet", "", "+110 to maximum Life", "+45% to Cold Resistance", "+45% to Fire Resistance", "+45% to Lightning Resistance", "+40 to Intelligence")); err != nil || a.last.Fate.Word != doWear || a.last.Fate.Why != "" {
		t.Errorf("a clear upgrade: %+v %s", a.last.Fate, a.last.Reason)
	}
}

func TestRolls(t *testing.T) {
	it, err := parseItem("Item Class: Rings\nRarity: Rare\nGrim Loop\nIron Ring\n--------\nItem Level: 82\n--------\n+5 to Strength (implicit)\n--------\n+45% to Fire Resistance\n+7 to Dexterity\n")
	if err != nil {
		t.Fatal(err)
	}
	it.rolls = rollsOn(*it)
	if s := it.rollOf("+45% to Fire Resistance"); !strings.HasPrefix(s, "suffix, the best of ") {
		t.Errorf("%q", s)
	}
	if s := it.rollOf("+7 to Dexterity"); s != "suffix, 8th best of 8 tiers it could have" {
		t.Errorf("%q", s)
	}
	if s := it.rollOf("+5 to Strength"); s != "" {
		t.Errorf("a line of the base has a tier: %q", s)
	}
	for _, x := range []struct {
		r    roll
		want string
	}{{roll{"", 0, 0, 2, 8, true}, "prefix, 2nd best of 8 tiers it could have"}, {roll{"", 0, 0, 12, 13, false}, "suffix, 12th best of 13 tiers it could have"}, {roll{"", 0, 0, 1, 1, true}, "prefix"}} {
		if x.r.String() != x.want {
			t.Errorf("%q", x.r.String())
		}
	}
}

func TestCantTell(t *testing.T) {
	a, _ := realApp(t, "10")
	for text, want := range map[string]string{
		"Item Class: Quest Items\nRarity: Quest\nRunic Seal\n--------\nA seal":                "Runic Seal is for a quest",
		"Item Class: Belts\nRarity: Unique\nLoaded Belt\n--------\nUnidentified\n--------\nx": "Belmund's Bandolier",
	} {
		if _, err := a.check(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v", err)
		}
	}
}

func TestCheckedList(t *testing.T) {
	a, _ := realApp(t, "10")
	helm := func(name, life string) string {
		return "Item Class: Helmets\nRarity: Rare\n" + name + "\nTwig Circlet\n--------\nItem Level: 12\n--------\n+" + life + " to maximum Life\n"
	}
	for _, x := range [][2]string{{"Low One", "10"}, {"High One", "60"}, {"Mid One", "30"}} {
		if _, err := a.check(helm(x[0], x[1])); err != nil {
			t.Fatal(err)
		}
	}
	l := a.checkedList()
	if len(l) != 3 || !strings.HasPrefix(l[1].Name, "High") || l[1].Best != 3 || l[0].Best != 0 || !l[0].Now {
		t.Fatalf("%+v", l)
	}
	if _, err := a.onChecked("pin", l[2].ID); err != nil || !strings.HasPrefix(a.checkedList()[0].Name, "Low") {
		t.Errorf("a pinned item isn't on top: %v", err)
	}
	if _, err := a.onChecked("again", l[1].ID); err != nil || !strings.HasPrefix(a.last.Item.Name, "High") || len(a.S.Checked) != 3 {
		t.Errorf("%v %d", err, len(a.S.Checked))
	}
	for range 40 {
		a.check(helm("Many", "1"+string(rune('0'+len(a.S.Checked)%10))+"1"))
	}
	if len(a.S.Checked) > mostChecked || !strings.HasPrefix(a.checkedList()[0].Name, "Low") {
		t.Error("the list grows without end, or loses what was pinned")
	}
	if a.flag("not good"); !a.isFlagged() || !strings.Contains(a.report("", ""), "not good") {
		t.Error("the problem report leaves out the wrong answer")
	}
	a.onChecked("forgetall", "")
	if l := a.checkedList(); len(l) != 1 || !l[0].Pinned {
		t.Errorf("%+v", l)
	}
}

func TestBackup(t *testing.T) {
	a, _ := realApp(t, "10")
	home := t.TempDir()
	t.Setenv("HOME", home)
	a.S.Worn["Helmet"] = Item{Class: "Helmets", Name: "Kept Hat"}
	path, err := a.backup()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	delete(a.S.Worn, "Helmet")
	if err := a.bringBack(string(b)); err != nil || a.S.Worn["Helmet"].Name != "Kept Hat" || a.level() != 10 {
		t.Errorf("%v %+v", err, a.S.Worn)
	}
	if _, err := os.Stat(filepath.Join(a.dir, "state.before-restore.json")); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", "{}", `{"Version":"99.0"}`, "[1]", `{"Version":"4.0","Build":{}}`} {
		if a.bringBack(bad) == nil || a.S.Worn["Helmet"].Name != "Kept Hat" {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestCard(t *testing.T) {
	a, _ := realApp(t, "10")
	if a.answer("") != nil {
		t.Error("a card with nothing on it")
	}
	if c := a.answer("No item copied."); c == nil || c.Lines[0].Text != "No item copied." {
		t.Errorf("%+v", c)
	}
	a.check(helmet)
	a.last.Warn, a.last.Swap = []string{"cold resistance falls to 5%"}, "catch"
	a.last.Damage = []Change{{"Chaos Bolt damage", 12.3}, {"survival", -4.0}, {"Spirit", "+10"}, {"x", 5.0}}
	a.last.Counting = false
	c := a.answer("")
	if c.Word != "Swap it, but read this" || len(c.Lines) > mostLines || c.Lines[0] != (cardLine{"Cold resistance falls to 5%", "bad"}) || c.Big != "+12%" || c.BigName != "Chaos Bolt damage" || c.BigKind != "ok" || c.Lines[1].Kind != "bad" {
		t.Errorf("%+v", c)
	}
	// The big number never argues against the answer.
	for _, x := range []struct {
		swap string
		l    []Change
		want string
	}{
		{"swap", []Change{{"Spark damage", 4.0}, {"survival", 9.0}}, "+9%"},
		{"swap", []Change{{"Spark damage", -4.0}, {"survival", 0.2}}, ""},
		{"swap", []Change{{"Spark damage", "12 times the"}, {"survival", 9.0}}, "×12"},
		{"swap", []Change{{"Spark damage", 3.0}, {"Arc damage", 80.0}}, "+3%"},
		{"keep", []Change{{"Spark damage", 4.0}, {"survival", -9.0}}, "-9%"},
		{"keep", []Change{{"Spark damage", 4.0}}, ""},
		{"even", []Change{{"Spark damage", 0.4}}, ""},
	} {
		a.last.Swap, a.last.Damage = x.swap, x.l
		if b := a.last.bigNumber(); (b == nil) != (x.want == "") || b != nil && b.Text != x.want {
			t.Errorf("%s %v: %+v", x.swap, x.l, b)
		}
	}
}

// Every recruit has soldiers, and Yseld is in Ogham Village.
func TestArmy(t *testing.T) {
	n, found := 0, false
	for id, g := range guides {
		for _, r := range g.Recruits {
			n++
			found = found || id == "G1_13_2" && strings.HasPrefix(r.From, "Yseld")
			if r.From == "" || r.Troops == "" {
				t.Errorf("%s: %+v", id, r)
			}
		}
	}
	if !found || n < 50 {
		t.Error("recruits are missing", n)
	}
	a, _ := realApp(t, "10")
	a.act = 1
	l := a.army()
	if len(l) != 9 || l[0].Area != "The Grelwood" {
		t.Errorf("%d %+v", len(l), l)
	}
	a.S.Visited[l[0].List[0].ID] = true
	if !a.army()[0].List[0].Done {
		t.Error("a tick is lost")
	}
}

func TestMouseKeys(t *testing.T) {
	if m, c, ok := parseKey("Ctrl+Mouse5"); !ok || m != modCtrl || c != 6 || !onMouse(c) {
		t.Error(m, c, ok)
	}
	for _, bad := range []string{"Mouse1", "Mouse", "Mouse45", "Mouse4+F6"} {
		if _, _, ok := parseKey(bad); ok {
			t.Error(bad)
		}
	}
}
