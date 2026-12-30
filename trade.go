package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// The app never talks to the trade site. It only writes the address of a search, and the player's
// own browser opens it when they press the button.

const (
	tradeSite  = "https://pathofexile2.com/trade/search/poe2/"
	oldTrade   = "https://www.pathofexile.com/trade2/search/poe2/" // the site before December 2026, for when the new one doesn't work
	maxURL     = 2000                                              // Windows cuts off addresses that are much longer than this
	tradeStats = 5                                                 // the most stats to ask for. With more, few items match
)

// tradeLeagues are the trade site's leagues in December 2026. The first one is the default.
var tradeLeagues = []string{"Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore"}

// tradeData maps item stats to the trade site's ids. tools/build_trade.py explains the format.
type tradeData struct {
	Stats   map[string]string              `json:"stats"`
	Split   map[string][][2]any            `json:"split"`
	Uniques map[string][2]any              `json:"uniques"` // name -> base, level
	byWords map[string]map[string][]string // the short form of a stat -> id -> kinds of gear
}

var trade tradeData

func init() {
	b, err := files.ReadFile("data/trade.json")
	if err == nil {
		err = json.Unmarshal(b, &trade)
	}
	if err != nil {
		panic(err)
	}
	trade.byWords = map[string]map[string][]string{}
	for t, ids := range trade.Split {
		short := sameStat.Replace(t)
		if trade.byWords[short] == nil {
			trade.byWords[short] = map[string][]string{}
		}
		for _, e := range ids {
			trade.byWords[short][e[0].(string)] = kindsIn(e)
		}
	}
}

func kindsIn(e [2]any) (out []string) {
	list, _ := e[1].([]any)
	for _, k := range list {
		out = append(out, k.(string))
	}
	return
}

// tradeID finds the site's id for a stat on a kind of gear. The same words can mean the item itself
// on armour and your whole character on a ring, and each has its own id.
func tradeID(mod, slug string) string {
	exact := strings.TrimPrefix(strings.ToLower(number.ReplaceAllString(mod, "#")), "+")
	short := sameStat.Replace(exact)
	if id := trade.Stats[short]; id != "" {
		return id
	}
	for _, e := range trade.Split[exact] {
		if contains(kindsIn(e), slug) {
			return e[0].(string)
		}
	}
	for id, kinds := range trade.byWords[short] { // guides can use older words for a stat
		if contains(kinds, slug) {
			return id
		}
	}
	if e := trade.Split[exact]; len(e) > 0 {
		return e[0][0].(string)
	}
	return ""
}

var tradeCategories = map[string]string{"wand": "weapon.wand", "staff": "weapon.staff", "warstaff": "weapon.warstaff", "sceptre": "weapon.sceptre",
	"bow": "weapon.bow", "crossbow": "weapon.crossbow", "spear": "weapon.spear", "flail": "weapon.flail", "dagger": "weapon.dagger", "claw": "weapon.claw",
	"talisman": "weapon.talisman", "trap": "weapon.trap", "one-hand-mace": "weapon.onemace", "two-hand-mace": "weapon.twomace", "one-hand-sword": "weapon.onesword",
	"two-hand-sword": "weapon.twosword", "one-hand-axe": "weapon.oneaxe", "two-hand-axe": "weapon.twoaxe",
	"helmet": "armour.helmet", "body-armour": "armour.chest", "gloves": "armour.gloves", "boots": "armour.boots", "quiver": "armour.quiver",
	"shield": "armour.shield", "buckler": "armour.buckler", "focus": "armour.focus",
	"amulet": "accessory.amulet", "ring": "accessory.ring", "belt": "accessory.belt",
	"lifeflask": "flask.life", "manaflask": "flask.mana", "utilityflask": "flask.charm", "jewel": "jewel"}

// want is one stat to search for.
type want struct {
	id     string // the site's full id
	value  float64
	plain  bool    // the stat has no number
	turned bool    // the site counts it the other way round
	weight float64 // how much it matters
}

func (w want) filter() obj {
	switch f := (obj{"id": w.id}); {
	case w.plain:
		return f
	case w.turned:
		f["value"] = obj{"max": -w.value}
		return f
	default:
		f["value"] = obj{"min": w.value}
		return f
	}
}

// totals are stats that the site adds up over the whole item, whether they come from the base, a rune or a roll.
// Any elemental resistance is as good as another here, because that finds far more items.
var totals = []struct{ stat, id string }{
	{"#% to fire resistance", "elemental_resistance"}, {"#% to cold resistance", "elemental_resistance"}, {"#% to lightning resistance", "elemental_resistance"},
	{"#% to chaos resistance", "chaos_resistance"}, {"# to maximum life", "life"}, {"# to maximum mana", "mana"},
	{"# to strength", "strength"}, {"# to dexterity", "dexterity"}, {"# to intelligence", "intelligence"},
}

// tradeWorth guesses what buyers pay for. This order is the app's judgement, not data from the game.
func tradeWorth(mod string) float64 {
	t, _ := template(mod)
	for _, w := range []struct {
		word   string
		weight float64
	}{{"level of all", 10}, {"movement speed", 9}, {"to spirit", 8}, {"to maximum life", 7}, {"increased spirit", 7}, {"resistance", 6}, {"energy shield", 5},
		{"rarity", 5}, {"critical", 5}, {"skill speed", 5}, {"cast speed", 5}, {"attack speed", 5}, {"damage", 6}, {"maximum mana", 3},
		{"to strength", 2}, {"to dexterity", 2}, {"to intelligence", 2}, {"attributes", 3}, {"accuracy", 2}, {"regenerat", 1.5},
		{"thorns", 1}, {"light radius", 0.5}, {"requirements", 0.5}, {"stun", 1}} {
		if strings.Contains(t, w.word) {
			return w.weight
		}
	}
	return 2.5
}

// wants turns item lines into stats to search for, the ones that matter most first. all holds every line of the
// item, and rolled leaves out lines from its base and runes, because the site keeps those apart.
func wants(all, rolled []string, slug string, weight func(string) float64) []want {
	out, at := []want{}, map[string]int{}
	add := func(w want) {
		if i, ok := at[w.id]; ok {
			out[i].value += w.value
			out[i].weight += 0.5
			return
		}
		at[w.id] = len(out)
		out = append(out, w)
	}
	total := func(mod string) string {
		t, _ := template(mod)
		for _, x := range totals {
			if x.stat == t {
				return "pseudo.pseudo_total_" + x.id
			}
		}
		return ""
	}
	for _, m := range all {
		if id := total(m); id != "" {
			_, v := template(m)
			add(want{id: id, value: v, weight: weight(m)})
		}
	}
	for _, m := range rolled {
		if total(m) != "" || defence.MatchString(m) {
			continue
		}
		id := tradeID(m, slug)
		if id == "" {
			continue
		}
		w := want{weight: weight(m)}
		id, w.turned = strings.TrimPrefix(id, "-"), strings.HasPrefix(id, "-")
		_, w.value = template(m)
		nums := number.FindAllString(m, -1)
		id, only, _ := strings.Cut(id, "@") // which number the site asks for
		if n, err := strconv.Atoi(only); err == nil && n < len(nums) {
			w.value, _ = strconv.ParseFloat(nums[n], 64)
		}
		w.id, w.plain = "explicit.stat_"+id, len(nums) == 0
		add(w)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].weight > out[j].weight })
	return out
}

// lower takes a share of a number and rounds it down the way items roll: whole, or one decimal for small fractions.
func lower(v, share float64) float64 {
	n := v * share
	if v == math.Trunc(v) {
		if v <= 5 && share >= 0.8 {
			return v // +3 levels stays +3
		}
		return math.Max(1, math.Floor(n+1e-9))
	}
	return math.Floor(n*10+1e-9) / 10
}

// search is a trade search being put together.
type tradeSearch struct {
	name, base string
	kind       obj // type filters
	gear       obj // the item's own damage and defences
	need       obj // requirements
	misc       obj
	stats      []want
	atLeast    int // how many of the stats an item must have
}

func (s tradeSearch) query() obj {
	filters := obj{}
	for name, f := range map[string]obj{"type_filters": s.kind, "equipment_filters": s.gear, "req_filters": s.need, "misc_filters": s.misc} {
		if len(f) > 0 {
			filters[name] = obj{"filters": f}
		}
	}
	q := obj{"status": obj{"option": "securable"}, "filters": filters} // securable is the site's "Instant Buyout"
	if s.name != "" {
		q["name"] = s.name
	}
	if s.base != "" {
		q["type"] = s.base
	}
	list := []obj{}
	for _, w := range s.stats {
		list = append(list, w.filter())
	}
	group := obj{"type": "and", "filters": list}
	if s.atLeast < len(list) {
		group["type"], group["value"] = "count", obj{"min": s.atLeast}
	}
	q["stats"] = []obj{group}
	return obj{"query": q, "sort": obj{"price": "asc"}}
}

// packed writes a search the way the new site wants it: only the query, squeezed with gzip, in letters that fit an address.
func packed(query any) (string, error) {
	b, err := json.Marshal(query)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	z.Write(b)
	z.Close()
	return base64.RawURLEncoding.EncodeToString(out.Bytes()), nil
}

func (s tradeSearch) url(league string, old bool) (string, error) {
	for {
		q := s.query()
		u := ""
		if old {
			b, err := json.Marshal(q)
			if err != nil {
				return "", err
			}
			u = oldTrade + url.PathEscape(league) + "?q=" + strings.ReplaceAll(url.QueryEscape(string(b)), "+", "%20")
		} else {
			p, err := packed(q["query"])
			if err != nil {
				return "", err
			}
			u = tradeSite + url.PathEscape(league) + "/" + p
		}
		if len(u) < maxURL {
			return u, nil
		}
		if len(s.stats) == 0 {
			return "", errors.New("that search is too long for a link")
		}
		s.stats = s.stats[:len(s.stats)-1]
		s.atLeast = min(s.atLeast, len(s.stats))
	}
}

// league is where the player trades. An empty setting follows the default, so an update can move it to a new league.
func (a *App) league() string {
	if a.S.League == "" {
		return tradeLeagues[0]
	}
	return a.S.League
}

func (a *App) setLeague(name string) error {
	name = strings.Join(strings.Fields(name), " ")
	if len(name) > 60 || name != "" && strings.Trim(name, ". ") == "" || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return errors.New("that isn't a league name. Copy it from the top of the trade site")
	}
	for _, l := range tradeLeagues { // the site wants the exact capitals
		if strings.EqualFold(l, name) {
			name = l
		}
	}
	if name == tradeLeagues[0] {
		name = ""
	}
	a.S.League = name
	return nil
}

var fromBase = regexp.MustCompile(`(?m)^.*\((?:implicit|rune|enchant)\)\s*$`)

// rolledMods are an item's own lines, without what its base, runes and enchantments give.
func rolledMods(text string, it Item) []string {
	if whole, err := parseItem(text); err != nil || !sameItem(*whole, it) {
		return it.Mods // the copied text is gone, or it's about another item
	}
	if rest, err := parseItem(fromBase.ReplaceAllString(text, "")); err == nil {
		return rest.Mods
	}
	return it.Mods
}

// ownNumbers asks for the armour, evasion, energy shield, spirit or damage per second written on the item.
func ownNumbers(mods []string, share float64) obj {
	out := obj{}
	for _, m := range mods {
		if l := defence.FindStringSubmatch(m); l != nil {
			key := map[string]string{"Energy Shield": "es", "Armour": "ar", "Evasion Rating": "ev", "Evasion": "ev", "Spirit": "spirit"}[l[1]]
			_, v := template(m)
			out[key] = obj{"min": lower(v, share)}
		}
	}
	return out
}

// countedAlready leaves out the lines that only feed a number the search already asks for.
func countedAlready(mods []string, own obj, damage bool) (out []string) {
	es, ar, ev := own["es"] != nil, own["ar"] != nil, own["ev"] != nil
	for _, m := range mods {
		t, _ := template(m)
		if damage && localWeapon.MatchString(t) || own["spirit"] != nil && t == "#% increased spirit" ||
			(es || ar || ev) && feedsDefence.MatchString(t) {
			continue
		}
		out = append(out, m)
	}
	return
}

var feedsDefence = regexp.MustCompile(`^(?:# to|#% increased) (?:maximum |armour|evasion|energy shield|, | and )*(?:armour|evasion|energy shield)$`)

// isMartial says whether an item is a weapon you hit with, so its damage per second matters.
func isMartial(it Item, slug string) bool {
	return it.DPS > 0 && slug != "wand" && slug != "staff" && slug != "sceptre" && slug != "focus"
}

func (a *App) priceURL() (string, error) {
	if g := parseGem(a.lastText); g != nil && a.gem != nil {
		return gemSearch(g, a.lastText).url(a.league(), a.S.OldTrade)
	}
	if a.last == nil {
		if name := currencyName(a.lastText); name != "" {
			return tradeSearch{base: name}.url(a.league(), a.S.OldTrade)
		}
		return "", errors.New("check a piece of gear or a gem first. Then I can look up its price")
	}
	it := a.last.Item
	s, err := itemSearch(it, rolledMods(a.lastText, it))
	if err != nil {
		return "", err
	}
	s.width(a.S.Width)
	return s.url(a.league(), a.S.OldTrade)
}

// width makes a price search ask for less than usual, to find more, or for items as good as yours.
func (s *tradeSearch) width(w string) {
	share := map[string]float64{"wide": 0.8, "near": 1.15}[w]
	if share == 0 {
		return
	}
	for i := range s.stats {
		s.stats[i].value = lower(s.stats[i].value, share)
	}
	for k, x := range s.gear {
		if o, ok := x.(obj); ok {
			if v, ok := o["min"].(float64); ok {
				s.gear[k] = obj{"min": lower(v, share)}
			}
		}
	}
	if w == "wide" && s.atLeast > 2 {
		s.atLeast--
	} else if w == "near" {
		s.atLeast = len(s.stats)
	}
}

func gemSearch(g *copiedGem, text string) tradeSearch {
	s := tradeSearch{base: g.name}
	level := g.level
	if g.uncut != "" {
		s.base = "Uncut " + strings.ToUpper(g.uncut[:1]) + g.uncut[1:] + " Gem"
	} else if m := levelLn.FindStringSubmatch(text); m != nil {
		level, _ = strconv.Atoi(m[1])
	} else {
		level = 0 // this one was the level you need, not the gem's own
	}
	if level > 1 {
		s.misc = obj{"gem_level": obj{"min": level}}
	}
	return s
}

// currencyName reads the name of orbs and other things that stack. They have no stats to search for.
func currencyName(text string) string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "Item Class: ") || strings.TrimSpace(lines[1]) != "Rarity: Currency" || strings.HasPrefix(lines[2], "--") || len(lines[2]) > 80 {
		return ""
	}
	return strings.ReplaceAll(strings.TrimSpace(lines[2]), "’", "'")
}

func itemSearch(it Item, rolled []string) (s tradeSearch, err error) {
	name := strings.ReplaceAll(it.Name, "’", "'")
	slug := itemClasses[it.Class]
	if it.Class == "Jewels" {
		slug = "jewel"
	}
	switch it.Rarity {
	case "Unique": // the name says it all, and few people sort by how well it rolled
		s.name, s.base, _ = strings.Cut(name, ", ")
		s.kind = obj{"rarity": obj{"option": "unique"}}
		return s, nil
	case "Currency":
		s.base = name
		return s, nil
	case "Normal":
		if s.base = it.Base; s.base == "" { // the site doesn't want "Superior" or "Exceptional" in front
			s.base = strings.TrimPrefix(name, "Superior ")
		}
		s.kind = obj{"rarity": obj{"option": "normal"}}
		return s, nil
	}
	category := tradeCategories[slug]
	switch it.Class { // these have a narrower category than the guide's "shield"
	case "Targes":
		category = "armour.targe"
	case "Crest Shields":
		category = "armour.crestshield"
	case "Tower Shields":
		category = "armour.towershield"
	}
	if category == "" {
		return s, fmt.Errorf("I can't look up %s on the trade site", strings.ToLower(it.Class))
	}
	s.kind = obj{"category": obj{"option": category}, "rarity": obj{"option": "nonunique"}}
	s.gear = ownNumbers(it.Mods, 0.85)
	hits := isMartial(it, slug)
	if hits {
		s.gear["dps"] = obj{"min": lower(it.DPS, 0.85)}
	}
	if strings.HasSuffix(slug, "flask") {
		s.base = it.Base
	}
	s.stats = wants(countedAlready(it.Mods, s.gear, hits), countedAlready(rolled, s.gear, hits), slug, tradeWorth)
	for i := range s.stats {
		s.stats[i].value = lower(s.stats[i].value, 0.85)
	}
	s.stats = s.stats[:min(len(s.stats), tradeStats)]
	for len(s.stats) > 3 && s.stats[len(s.stats)-1].weight < 2 { // small extras only shrink the list of matches
		s.stats = s.stats[:len(s.stats)-1]
	}
	s.atLeast = len(s.stats)
	if s.atLeast > 3 { // the odd stat out is rarely the one that sets the price
		s.atLeast--
	}
	if len(s.stats) == 0 && len(s.gear) == 0 {
		if s.base = it.Base; s.base == "" {
			return s, errors.New("I don't know any of this item's stats on the trade site")
		}
	}
	return s, nil
}

// upgradeURL searches for what the guide wants in a slot, with numbers for your level.
func (a *App) upgradeURL(slot string) (string, error) {
	i := a.stageIndex()
	if i < 0 {
		return "", errors.New("load a build first")
	}
	st, level := a.S.Build.Stages[i], a.level()
	var g *Gear
	for k := range st.Gear {
		if st.Gear[k].Slot == slot {
			g = &st.Gear[k]
			break
		}
	}
	if g == nil {
		return "", fmt.Errorf("your guide doesn't show anything for %s at this stage", strings.ToLower(slot))
	}
	s := tradeSearch{}
	if level > 0 {
		s.need = obj{"lvl": obj{"max": level}}
	}
	worn, wears := a.S.Worn[slot]
	mods := g.Mods
	if g.Unique {
		name := uniqueName(*g)
		if wears && strings.HasPrefix(worn.Name, name) {
			return "", fmt.Errorf("you already wear %s, which is what your guide wants here", name)
		}
		about, known := trade.Uniques[name]
		if from, _ := about[1].(float64); level <= 0 || int(from) <= level {
			s.name, s.kind = name, obj{"rarity": obj{"option": "unique"}}
			if known {
				s.base = about[0].(string)
			}
			return s.url(a.league(), a.S.OldTrade)
		}
		mods = bench{b: a.S.Build, i: i}.rareMods(g.Class) // too early for it, so look for a good rare
	}
	category := tradeCategories[g.Class]
	if category == "" {
		return "", errors.New("I can't look that up on the trade site")
	}
	s.kind = obj{"category": obj{"option": category}, "rarity": obj{"option": "nonunique"}}
	share := progress(st, level) * 0.85 // a little under the guide, because a perfect match is rare and dear
	if len(mods) == 0 {
		a.plainUpgrade(&s, *g, level)
		return s.url(a.league(), a.S.OldTrade)
	}
	if now := a.slotNow(slot); now != nil && !a.endgame && wears && itemClasses[worn.Class] == g.Class { // what helps you now, and not what the guide has at the end of the act
		mods, share = now.Want, 0.85
	}
	s.gear = ownNumbers(mods, share)
	hits := false
	if a.judgeAttacker(i) && wears && isMartial(worn, g.Class) && itemClasses[worn.Class] == g.Class {
		hits = true
		s.gear["dps"] = obj{"min": math.Ceil(worn.DPS * 1.1)}
	}
	rest := countedAlready(mods, s.gear, hits)
	s.stats = wants(rest, rest, g.Class, statWeight)
	s.stats = s.stats[:min(len(s.stats), tradeStats)]
	for k := range s.stats {
		s.stats[k].value = lower(s.stats[k].value, share)
	}
	s.atLeast = len(s.stats)
	if s.atLeast > 2 {
		s.atLeast = int(math.Ceil(float64(s.atLeast) * 0.6))
	}
	if wears && itemClasses[worn.Class] == g.Class {
		s.beat(wants(worn.Mods, worn.Mods, g.Class, statWeight))
	}
	return s.url(a.league(), a.S.OldTrade)
}

// beat raises the bar above the item you wear: one more of the wanted stats, or the same ones at least as high.
func (s *tradeSearch) beat(have []want) {
	met := 0
	mine := make([]float64, len(s.stats))
	for i, w := range s.stats {
		if k := slices.IndexFunc(have, func(h want) bool { return h.id == w.id }); k >= 0 {
			if mine[i] = have[k].value; mine[i] >= w.value {
				met++
			}
		}
	}
	if s.atLeast = min(max(s.atLeast, met+1), len(s.stats)); met < len(s.stats) {
		return
	}
	for i := range s.stats { // yours has it all, so only better numbers will do
		if v := s.stats[i]; !v.plain {
			s.stats[i].value = math.Max(v.value, mine[i])
		}
	}
}

func (a *App) judgeAttacker(i int) bool {
	return newProfile(a.S.Build, i, a.S.Worn, a.level()).attacker
}

// plainUpgrade handles slots where the guide names an item but no stats, such as flasks and charms.
func (a *App) plainUpgrade(s *tradeSearch, g Gear, level int) {
	kind := map[string]string{"lifeflask": " Life Flask", "manaflask": " Mana Flask"}[g.Class]
	best := -1
	for n, b := range bases {
		if kind != "" && b.Kind == "Flask" && strings.HasSuffix(n, kind) && b.Level > best && (level <= 0 || b.Level <= level) && b.Level <= bases[g.Name].Level {
			best, s.base = b.Level, n
		}
	}
	if b, ok := bases[g.Name]; ok && kind == "" && (level <= 0 || b.Level <= level) {
		s.base = g.Name
	}
	if s.base == "" && level > 0 { // nothing you can use yet, so skip the oldest items at least
		s.need["lvl"] = obj{"min": level * 7 / 10, "max": level}
	}
}

// openLink is a variable so that tests don't start a browser.
var openLink = openBrowser

// openTrade opens a search in the player's browser. It refuses any other site.
func openTrade(link string, err error) error {
	if err != nil {
		return err
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasPrefix(link, tradeSite) && !strings.HasPrefix(link, oldTrade) {
		return errors.New("I only open the official trade site")
	}
	return openLink(link)
}
