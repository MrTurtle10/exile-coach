package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

type tradeFilter struct {
	ID    string
	Value struct{ Min, Max *float64 }
}

type tradeQuery struct {
	Query struct {
		Status     struct{ Option string }
		Name, Type string
		Stats      []struct {
			Type    string
			Value   struct{ Min int }
			Filters []tradeFilter
		}
		Filters map[string]struct{ Filters map[string]map[string]any }
	}
	Sort map[string]string
}

func (q tradeQuery) min(id string) float64 {
	for _, f := range q.Query.Stats[0].Filters {
		if f.ID == id && f.Value.Min != nil {
			return *f.Value.Min
		}
	}
	return -1
}

// readTrade checks what every link must have, and returns the search in it.
func readTrade(t *testing.T, link string, err error) (q tradeQuery) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(link) >= maxURL {
		t.Error("too long", len(link))
	}
	if regexp.MustCompile(`["<>{}\s+\\^|]`).MatchString(link) {
		t.Error("not escaped", link)
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "pathofexile2.com" || !strings.HasPrefix(u.Path, "/trade/search/poe2/") || u.Fragment != "" || u.RawQuery != "" {
		t.Fatal(err, link)
	}
	b, err := base64.RawURLEncoding.DecodeString(link[strings.LastIndex(link, "/")+1:])
	if err != nil {
		t.Fatal(err, link)
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err, link)
	}
	if err := json.NewDecoder(z).Decode(&q.Query); err != nil { // only the query itself, without "query" around it
		t.Fatal(err, link)
	}
	if q.Query.Status.Option != "securable" || len(q.Query.Stats) != 1 {
		t.Errorf("%+v", q.Query)
	}
	for _, f := range q.Query.Stats[0].Filters {
		if !regexp.MustCompile(`^(explicit\.stat_\d+(\|\d+)?|pseudo\.pseudo_total_\w+)$`).MatchString(f.ID) {
			t.Error("odd id", f.ID)
		}
	}
	return q
}

func TestPriceURL(t *testing.T) {
	a, _ := realApp(t, "20")
	if _, err := a.priceURL(); err == nil {
		t.Error("nothing was checked yet")
	}
	price := func(text string) tradeQuery {
		t.Helper()
		a.check(text) // orbs give an error, and still have a price
		link, err := a.priceURL()
		return readTrade(t, link, err)
	}
	q := price(item("Rings", "Unique", "Kalandra’s Touch\nRing", "Reflects opposite Ring", "+1 to Strength"))
	if q.Query.Name != "Kalandra's Touch" || q.Query.Type != "Ring" {
		t.Error(q.Query)
	}
	// The rune's resistance counts in the total. The base's and rune's other lines aren't rolled.
	q = price(item("Boots", "Rare", "Doom Track\nSilk Slippers", "Energy Shield: 40", "--------", "+12% to Fire Resistance (rune)", "20% increased Light Radius (implicit)",
		"--------", "+60 to maximum Life", "30% increased Movement Speed", "+20% to Cold Resistance", "+15 to maximum Energy Shield"))
	f := q.Query.Filters
	if f["type_filters"].Filters["category"]["option"] != "armour.boots" || f["type_filters"].Filters["rarity"]["option"] != "nonunique" || f["equipment_filters"].Filters["es"]["min"] != 34.0 {
		t.Error(f)
	}
	if q.min("pseudo.pseudo_total_life") != 51 || q.min("explicit.stat_2250533757") != 25 || q.min("pseudo.pseudo_total_elemental_resistance") != 27 || len(q.Query.Stats[0].Filters) != 3 || q.Query.Stats[0].Type != "and" {
		t.Error(q.Query.Stats)
	}
	// Five stats at most, and one may be missing.
	q = price(item("Amulets", "Rare", "Doom Locket\nLapis Amulet", "+3 to Level of all Spell Skills", "+43 to Spirit", "21% increased Cast Speed", "+30 to maximum Energy Shield",
		"25% increased Spell Damage", "+40 to maximum Mana", "+9 to Strength"))
	if s := q.Query.Stats[0]; s.Type != "count" || s.Value.Min != 4 || len(s.Filters) != 5 || q.min(s.Filters[0].ID) != 3 {
		t.Error(s)
	}
	// A weapon is priced by its damage per second.
	q = price("Item Class: Bows\nRarity: Rare\nDoom Edge\nCrude Bow\n--------\nPhysical Damage: 40-60 (augmented)\nAttacks per Second: 1.20\n--------\nItem Level: 40\n--------\n" +
		"60% increased Physical Damage\n+2 to Level of all Projectile Skills\n10% increased Critical Hit Chance")
	if q.Query.Filters["equipment_filters"].Filters["dps"]["min"] != 51.0 || len(q.Query.Stats[0].Filters) != 2 {
		t.Error(q.Query)
	}
	if q = price("Item Class: Stackable Currency\nRarity: Currency\nArtificer's Orb\n--------\nStack Size: 1/20"); q.Query.Type != "Artificer's Orb" {
		t.Error(q.Query)
	}
	if q = price("Item Class: Uncut Gems\nRarity: Currency\nUncut Spirit Gem (Level 4)\n--------"); q.Query.Type != "Uncut Spirit Gem" || q.Query.Filters["misc_filters"].Filters["gem_level"]["min"] != 4.0 {
		t.Error(q.Query)
	}
	if q = price("Item Class: Skill Gems\nRarity: Gem\nContagion\n--------\nChaos\nLevel: 7\n--------\nRequires: Level 31"); q.Query.Type != "Contagion" || q.Query.Filters["misc_filters"].Filters["gem_level"]["min"] != 7.0 {
		t.Error(q.Query)
	}
}

func TestTradeIDs(t *testing.T) {
	for _, c := range [][3]string{
		{"+12 to maximum Energy Shield", "helmet", "4052037485"}, {"+12 to maximum Energy Shield", "amulet", "3489782002"},
		{"8% increased Attack Speed", "gloves", "681332047"}, {"8% increased Attack Speed", "bow", "210067635"},
		{"40% more Spell Damage", "staff", "2886964002"}, {"55% increased Spell Damage", "staff", "2886964002"}, // older guides say "increased"
		{"25% increased Spell Damage", "amulet", "2974417149"}, {"16% more Spell Damage", "wand", "586295982"},
		{"15% reduced Attribute Requirements", "helmet", "-3639275092"},
	} {
		if id := tradeID(c[0], c[1]); id != c[2] {
			t.Error(c, id)
		}
	}
	w := wants(nil, []string{"15% reduced Attribute Requirements"}, "helmet", tradeWorth)
	if v := w[0].filter()["value"].(obj)["max"]; v != -15.0 {
		t.Error("a reduction is a negative increase on the site", v)
	}
}

func TestUpgradeURL(t *testing.T) {
	a, _ := realApp(t, "8") // half of act 1
	find := func(slot string) tradeQuery {
		t.Helper()
		link, err := a.upgradeURL(slot)
		return readTrade(t, link, err)
	}
	q := find("Boots")
	if q.Query.Filters["req_filters"].Filters["lvl"]["max"] != 8.0 || q.min("pseudo.pseudo_total_life") != 17 || q.Query.Stats[0].Value.Min != 2 {
		t.Error(q.Query)
	}
	worn, _ := parseItem(item("Boots", "Rare", "Doom Track\nSilk Slippers", "+30 to maximum Life", "+20% to Fire Resistance", "15% increased Movement Speed"))
	a.S.Worn["Boots"] = *worn
	if q = find("Boots"); q.Query.Stats[0].Type != "and" || q.min("pseudo.pseudo_total_life") != 30 {
		t.Error("it should beat what you wear", q.Query.Stats)
	}
	if q = find("Life flask"); q.Query.Type == "" || bases[q.Query.Type].Level > 8 {
		t.Error(q.Query)
	}
	if _, err := a.upgradeURL("Extra ring"); err == nil {
		t.Error("the guide has nothing there")
	}
	// Every slot of every stage gives a good link, and the guide's stats are nearly all known.
	known, total := 0, 0
	for i, st := range a.S.Build.Stages {
		a.S.Stage = i
		for _, g := range st.Gear {
			find(g.Slot)
			for _, m := range g.Mods {
				if total++; len(wants([]string{m}, []string{m}, g.Class, statWeight)) > 0 || defence.MatchString(m) {
					known++
				} else {
					t.Log("no id for", m)
				}
			}
		}
	}
	if known*100 < total*95 {
		t.Error(known, "of", total)
	}
	// A unique is named once you can wear it.
	for _, h := range a.heroes {
		h.Level = 90
	}
	if q = find("Helmet"); q.Query.Name != "Visage of Ayah" || q.Query.Type != "Beaded Circlet" {
		t.Error(q.Query)
	}
	a.S.Worn["Helmet"] = Item{Name: "Visage of Ayah, Beaded Circlet", Class: "Helmets"}
	if _, err := a.upgradeURL("Helmet"); err == nil {
		t.Error("you wear it already")
	}
}

func TestTradeLink(t *testing.T) {
	opened := ""
	openLink = func(s string) error { opened = s; return nil }
	defer func() { openLink = openBrowser }()
	for _, bad := range []string{"http://www.pathofexile.com/trade2/search/poe2/x", "https://www.pathofexile.com.evil.com/trade2/search/poe2/", "https://evil@www.pathofexile.com/trade2/search/poe2/",
		"https://www.pathofexile.com/my-account", "http://pathofexile2.com/trade/search/poe2/x", "https://pathofexile2.com.evil.com/trade/search/poe2/", "https://pathofexile2.com/account", "file:///c:/windows", "calc.exe"} {
		if openTrade(bad, nil) == nil || opened != "" {
			t.Error("opened", bad)
		}
	}
	a, _ := realApp(t, "20")
	a.check(helmet)
	if _, err := a.do(request{Action: "price"}); err != nil || !strings.HasPrefix(opened, tradeSite+"Conquerors%20of%20Wraeclast/H4sI") {
		t.Error(err, opened)
	}
	a.do(request{Action: "oldtrade", On: true})
	if _, err := a.do(request{Action: "price"}); err != nil || !strings.HasPrefix(opened, oldTrade+"Conquerors%20of%20Wraeclast?q=%7B%22query") || !strings.Contains(opened, "sort") {
		t.Error(err, opened)
	}
	a.do(request{Action: "oldtrade"})
	a.do(request{Action: "league", Text: " hc conquerors  of wraeclast "})
	if a.league() != "HC Conquerors of Wraeclast" {
		t.Error(a.league())
	}
	a.do(request{Action: "league", Text: "Bob's league/PL1?x#y"}) // private leagues have free names
	if _, err := a.do(request{Action: "upgrade", ID: "Boots"}); err != nil {
		t.Error(err)
	}
	readTrade(t, opened, nil)
	if u, _ := url.Parse(opened); !strings.HasPrefix(u.Path, "/trade/search/poe2/Bob's league/PL1?x#y/") || !strings.Contains(opened, "league%2FPL1%3Fx%23y") {
		t.Error(opened)
	}
	if a.setLeague(strings.Repeat("x", 61)) == nil {
		t.Error("too long")
	}
	a.setLeague("")
	if a.league() != tradeLeagues[0] || a.S.League != "" {
		t.Error("empty goes back to the default")
	}
	if os.Getenv("SHOW") != "" {
		t.Log(opened)
	}
}
