package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// CraftPlan is the next thing to do with an item, and what could still land on it. What each orb does is checked for
// 1.0. The game doesn't publish how likely each stat is, so the plan never gives odds.
type CraftPlan struct {
	Do, Why string // the next step in a few words, and the reason
	Go      bool   // it's worth spending on
	Room    string // how many stats still fit
	Could   []CraftStat
	Tips    []string
	Has     []string    // stats on it that help you a lot
	Steps   []CraftStep // the whole way, with where this item is now
}

// CraftStep is one step of that way.
type CraftStep struct {
	Use, Text string
	State     string // done, now or next
	Cost      string `json:",omitempty"`
}

// CraftStat is a stat that helps your build and can still land.
type CraftStat struct {
	Text  string // at its best for this item's level
	Side  string // Prefix or Suffix
	Guide bool   // your guide asks for it
	Want  bool   // you ticked it
	Key   string
	worth float64
}

// craftMod is one modifier: whether it's a prefix, and its tiers from low to high.
type craftMod struct {
	prefix bool
	keys   []string // its lines as template() writes them
	tiers  []craftTier
}

type craftTier struct {
	level int
	lines []string
}

type craftEssence struct {
	name  string
	level int
	lines map[string]string // kind of gear -> what it adds
}

var craftData struct {
	mods     []craftMod
	pools    [][]int
	bases    map[string]int
	essences []craftEssence
}

// tools/build_craft.py explains the format.
func init() {
	if isEngine() {
		return
	}
	var raw struct {
		Mods     [][2]json.RawMessage `json:"mods"`
		Pools    [][]int              `json:"pools"`
		Bases    map[string]int       `json:"bases"`
		Essences [][3]json.RawMessage `json:"essences"`
	}
	b, err := files.ReadFile("data/craft.json")
	read := func(b []byte, dst any) {
		if err == nil {
			err = json.Unmarshal(b, dst)
		}
	}
	read(b, &raw)
	for _, m := range raw.Mods {
		var side int
		var tiers [][2]any
		read(m[0], &side)
		read(m[1], &tiers)
		c := craftMod{prefix: side == 1}
		for _, t := range tiers {
			c.tiers = append(c.tiers, craftTier{int(t[0].(float64)), strings.Split(t[1].(string), "\n")})
		}
		for _, l := range c.tiers[0].lines {
			key, _ := template(rollRange.ReplaceAllString(l, "$2"))
			c.keys = append(c.keys, key)
		}
		craftData.mods = append(craftData.mods, c)
	}
	for _, e := range raw.Essences {
		var x craftEssence
		read(e[0], &x.name)
		read(e[1], &x.level)
		read(e[2], &x.lines)
		craftData.essences = append(craftData.essences, x)
	}
	if err != nil {
		panic(err)
	}
	craftData.pools, craftData.bases = raw.Pools, raw.Bases
}

var (
	itemLevel = regexp.MustCompile(`(?m)^Item Level: (\d+)`)
	quality   = regexp.MustCompile(`(?m)^Quality(?: \([^)]*\))?: \+(\d+)%`)
	locked    = regexp.MustCompile(`(?m)^(?:(?:Twice )?Corrupted|Mirrored|Sanctified|Unmodifiable)\s*$`)
	rollRange = regexp.MustCompile(`\(([\d.]+)-([\d.]+)\)`)
	affixHead = regexp.MustCompile(`(?m)^\{ (?:[A-Z][a-z]+ )*(Prefix|Suffix) Modifier`)
	notRolled = regexp.MustCompile(`\((?:implicit|rune|enchant)\)\s*$`)
)

// atBest writes a tier with its highest roll.
func (t craftTier) atBest(i int) string { return rollRange.ReplaceAllString(t.lines[i], "$2") }

// affixes counts the prefixes and suffixes on an item and gives the lines they wrote. more is how
// many stats it doesn't know. The advanced copy names them.
// From a plain copy they're worked out from the stats, so exact is false: one modifier can write two lines.
func affixes(raw string, pool []int) (pre, suf, more int, lines []string, exact bool) {
	raw = strings.ReplaceAll(raw, "\r", "")
	for _, m := range affixHead.FindAllStringSubmatch(raw, -1) {
		if m[1] == "Prefix" {
			pre++
		} else {
			suf++
		}
	}
	exact = pre+suf > 0
	parts := strings.Split(raw, "--------")
	for _, part := range parts[1:] {
		for _, line := range strings.Split(part, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || notRolled.MatchString(line) || strings.HasPrefix(line, "{") || property.MatchString(line) || defence.MatchString(line) || strings.Contains(line, ": ") {
				continue
			}
			line = suffix.ReplaceAllString(cleanMarkup(rolled.ReplaceAllString(line, "$1")), "")
			alone, any, prefix := false, false, false
			key, _ := template(line)
			for _, i := range pool {
				if m := craftData.mods[i]; !alone && contains(m.keys, key) { // a modifier of its own says more than half of a double one
					any, prefix, alone = true, m.prefix, len(m.keys) == 1
				}
			}
			if !any && !number.MatchString(line) {
				continue
			}
			lines = append(lines, line)
			switch {
			case exact:
			case !any:
				more++
			case prefix:
				pre++
			default:
				suf++
			}
		}
	}
	return
}

// craft plans the next step for an item. It's nil for things that can't be crafted or that the guide has no use for.
func (c bench) craft(r *ItemReport) *CraftPlan {
	it := r.Item
	base := plainBase(it.Base)
	at, known := craftData.bases[base]
	if !known || r.Target == "" || it.Rarity == "Unique" || it.Raw == "" {
		return nil
	}
	if locked.MatchString(strings.ReplaceAll(it.Raw, "\r", "")) {
		return &CraftPlan{Do: "It can't be changed any more", Why: "Corrupted and mirrored items stay as they are."}
	}
	pool, level := craftData.pools[at], max(it.Level, 1)
	if m := itemLevel.FindStringSubmatch(it.Raw); m != nil {
		level, _ = strconv.Atoi(m[1])
	}
	pre, suf, more, lines, exact := affixes(it.Raw, pool)
	most := map[string]int{"Normal": 0, "Magic": 1, "Rare": 3}[it.Rarity]
	roomPre, roomSuf := max(most-pre, 0), max(most-suf, 0)
	for range more { // a stat of an unknown kind takes a place too
		if roomSuf >= roomPre {
			roomSuf = max(roomSuf-1, 0)
		} else {
			roomPre--
		}
	}
	share := progress(c.b.Stages[c.i], c.level)
	good, p := 0, &CraftPlan{}
	for _, l := range lines {
		if c.p.readLine(l, share).Level == "good" {
			good++
			p.Has = addUp(p.Has, l)
		}
	}
	all := c.couldLand(pool, level, lines)
	next := func(pre, suf bool) (out []CraftStat) {
		for _, s := range all {
			if s.Side == "Prefix" && pre || s.Side == "Suffix" && suf {
				out = append(out, s)
			}
		}
		return
	}
	count := pre + suf + more
	switch it.Rarity {
	case "Normal":
		p.Go, p.Do, p.Could = true, "Orb of Transmutation, then Orb of Augmentation", next(true, true)
		p.Why = "They turn it magic with up to two stats, and cost little. If neither one helps you, try another base."
		if r.Type < 50 {
			p.Go, p.Do, p.Why = false, "Leave it", "It isn't the kind of gear your guide wants, so start from a better base."
		}
	case "Magic":
		switch {
		case count < 2:
			p.Go, p.Do, p.Could = true, "Orb of Augmentation", next(roomPre > 0, roomSuf > 0)
			p.Why = "It adds a second stat, and costs little."
		case good == 0:
			p.Do, p.Why = "Leave it", "Neither stat helps you much. A new base is cheaper than fixing this one."
		default:
			p.Go, p.Do, p.Could = true, "Regal Orb", next(true, true)
			p.Why = "It keeps both stats, makes the item rare and adds a random third."
			if name, adds := c.essence(it, p.Could); name != "" {
				p.Do = name
				p.Why = "It keeps both stats, makes the item rare and always adds " + adds + ". Without one, use a Regal Orb, which adds a random stat."
			}
		}
	case "Rare":
		p.Room = roomText(roomPre, roomSuf, exact)
		p.Could = next(roomPre > 0, roomSuf > 0)
		switch {
		case count >= 3 && good*3 < count:
			p.Do, p.Why, p.Could = "Don't spend on it", fmt.Sprintf("Only %d of its %d stats help you a lot. A new item is cheaper.", good, count), nil
		case roomPre+roomSuf == 0 && good >= 4:
			p.Do = "It's finished"
			p.Why = "It's full, and most of it helps you. A Divine Orb rolls its numbers again, but they can also go down."
		case roomPre+roomSuf == 0:
			p.Do = "It's full, so no orb adds to it"
			p.Why = "A Chaos Orb swaps one random stat for another, and it can take a good one. Only risk that on a spare."
		case len(p.Could) == 0:
			p.Do, p.Why = "Leave it as it is", "Nothing that still fits would help you much."
		default:
			p.Go, p.Do = true, "Exalted Orb"
			p.Why = "It adds one random stat and takes nothing away."
			if roomPre > 0 && roomSuf > 0 && level >= 65 {
				a, b := next(true, false), next(false, true)
				side := ""
				if len(a) > 0 && (len(b) == 0 || a[0].worth > 1.5*b[0].worth) {
					side = "prefix. With an Omen of Sinistral"
				} else if len(b) > 0 && (len(a) == 0 || b[0].worth > 1.5*a[0].worth) {
					side = "suffix. With an Omen of Dextral"
				}
				if side != "" {
					p.Tips = append(p.Tips, "What helps you most is a "+side+" Exaltation active, the orb only adds one of those.")
				}
			}
			if c.level > 0 && c.level < 60 {
				p.Tips = append(p.Tips, "You replace gear quickly at this level, and players also pay with Exalted Orbs. Only use one on something you'll wear for a while.")
			}
		}
	default:
		return nil
	}
	if p.Go {
		if level >= 65 {
			kind := map[string]string{"Normal": "44, and Perfect ones 70", "Magic": "44, and Perfect ones 70", "Rare": "35, and Perfect ones 50"}[it.Rarity]
			if strings.Contains(p.Do, "Regal") {
				kind = "35, and Perfect ones 50"
			}
			if !strings.Contains(p.Do, "Essence") {
				p.Tips = append(p.Tips, "Greater orbs only add stats of modifier level "+kind+" or higher. That skips the smallest rolls.")
			}
		}
		for _, s := range all {
			if s.Want && !slices.ContainsFunc(p.Could, func(x CraftStat) bool { return x.Key == s.Key }) {
				p.Tips = append(p.Tips, "There's no room left for "+s.Text+". Start again with another base if you need it.")
			}
		}
		p.Steps = c.steps(it, count, p.Do)
	} else {
		p.Could = nil
	}
	if len(p.Could) > 6 {
		p.Could = p.Could[:6]
	}
	return p
}

// steps is the whole way from a plain base to a finished item, with the place this one is at.
func (c bench) steps(it Item, count int, do string) []CraftStep {
	third := "Regal Orb"
	if it.Rarity == "Magic" && strings.Contains(do, "Essence") {
		third = do
	}
	fill := CraftStep{Use: "Exalted Orbs, one at a time", Text: "Each adds one stat, up to six in all. Check it after each one, and stop when most of its stats don't help you."}
	if c.level > 0 && c.level < 60 {
		fill.Text = "Each adds one stat, up to six in all. At your level, only do this on something you'll wear for a while."
	}
	last := CraftStep{Use: "Runes in its sockets", Text: "The Gear tab shows which ones help you most."}
	if tip := qualityTip(it); tip != "" {
		last = CraftStep{Use: "Quality and runes", Text: strings.TrimSuffix(tip, " That never risks a stat.") + " The Gear tab shows the best runes for free sockets."}
	}
	if contains([]string{"amulet", "ring", "belt", "quiver"}, itemClasses[it.Class]) {
		last = CraftStep{}
	}
	l := []CraftStep{
		{Use: "Orb of Transmutation", Text: "Makes it magic, with one stat."},
		{Use: "Orb of Augmentation", Text: "Adds a second stat. Check it again, and go on only if one of the two helps you."},
		{Use: third, Text: "Keeps both stats, makes it rare and adds a third."},
		fill, last,
	}
	if last.Use == "" { // jewellery has no quality from scraps, and no sockets
		l = l[:4]
	}
	at := map[string]int{"Normal": 0, "Magic": max(1, min(count, 2)), "Rare": 3}[it.Rarity]
	for i := range l {
		l[i].State = map[bool]string{true: "done", false: "next"}[i < at]
	}
	l[at].State = "now"
	return l
}

func roomText(pre, suf int, exact bool) string {
	n := func(n int, what string) string {
		if n == 1 {
			return "1 " + what
		}
		return fmt.Sprintf("%d %ses", n, what)
	}
	if pre+suf == 0 {
		return "No room for more stats"
	}
	s := "Room for "
	if !exact { // two stats can come from one modifier
		s += "about "
	}
	switch {
	case suf == 0:
		return s + n(pre, "prefix")
	case pre == 0:
		return s + n(suf, "suffix")
	}
	return s + n(pre, "prefix") + " and " + n(suf, "suffix")
}

// couldLand lists the stats that help this build and that the item can still get, best first.
func (c bench) couldLand(pool []int, level int, have []string) (out []CraftStat) {
	best, has := map[string]int{}, map[string]bool{}
	for _, h := range have {
		key, _ := template(h)
		has[key] = true
	}
	share := min(0.15+float64(level)/75, 1) // what counts as a lot on an item of this level
	for _, i := range pool {
		m := craftData.mods[i]
		taken := false
		for _, key := range m.keys {
			taken = taken || has[key]
		}
		top := -1
		for t, x := range m.tiers {
			if x.level <= level {
				top = t
			}
		}
		if taken || top < 0 {
			continue
		}
		s, helps := CraftStat{Side: "Suffix"}, false
		if m.prefix {
			s.Side = "Prefix"
		}
		texts := []string{}
		for n := range m.tiers[top].lines {
			text := m.tiers[top].atBest(n)
			l := c.p.readLine(text, share)
			key := m.keys[n]
			texts, s.Key = append(texts, text), s.Key+key
			helps = helps || l.Level == "good"
			s.Guide = s.Guide || c.p.likes[key]
			if l.Level == "good" || l.Level == "some" {
				s.worth += l.credit
			}
		}
		if !helps {
			continue
		}
		if s.Text = strings.Join(texts, " and "); s.Guide {
			s.worth *= 1.5
		}
		if s.Want = c.want[s.Key]; s.Want { // what the player ticked comes before everything else
			s.worth += 100
		}
		if at, seen := best[s.Key]; !seen {
			best[s.Key] = len(out)
			out = append(out, s)
		} else if s.worth > out[at].worth { // the data lists some stats twice, with other tiers
			out[at] = s
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].worth > out[j].worth })
	return
}

// essence finds one that adds the most useful stat it can. Those that turn a magic item rare come in three sizes.
func (c bench) essence(it Item, could []CraftStat) (name, adds string) {
	kind := bases[plainBase(it.Base)].Kind
	switch kind { // the essences' own names for these
	case "Quarterstaff":
		kind = "Warstaff"
	case "Trap":
		kind = "Trap Tool"
	}
	for i, s := range could {
		if i > 3 {
			break
		}
		for _, e := range craftData.essences {
			if strings.HasPrefix(e.name, "Lesser ") || strings.HasPrefix(e.name, "Greater ") || strings.HasPrefix(e.name, "Perfect ") {
				continue // the plain name stands for the family
			}
			text := e.lines[kind]
			if key, _ := template(rollRange.ReplaceAllString(text, "$2")); text == "" || key != s.Key {
				continue
			}
			for _, x := range craftData.essences { // some only exist in one size, and those work in another way
				if x.name == "Greater "+e.name {
					return e.name, rollRange.ReplaceAllString(text, "$1 to $2") + " or a bigger or smaller roll, by its size"
				}
			}
		}
	}
	return "", ""
}

func qualityTip(it Item) string {
	if m := quality.FindStringSubmatch(strings.ReplaceAll(it.Raw, "\r", "")); m != nil {
		if n, _ := strconv.Atoi(m[1]); n >= 20 {
			return ""
		}
	}
	what := ""
	switch slug := itemClasses[it.Class]; {
	case contains([]string{"wand", "staff", "sceptre"}, slug):
		what = "Arcanist's Etchers"
	case contains([]string{"amulet", "ring", "belt", "quiver"}, slug):
		return ""
	case bases[plainBase(it.Base)].DPS > 0:
		what = "Blacksmith's Whetstones"
	default:
		what = "Armourer's Scraps"
	}
	return "Raise its quality to 20% with " + what + ". That never risks a stat."
}

// addUp adds a stat to the list. Two modifiers can give the same stat, and the game shows those as one line.
func addUp(l []string, stat string) []string {
	num := func(s string) (string, float64) {
		m := number.FindAllString(s, -1)
		if len(m) != 1 {
			return "", 0
		}
		v, _ := strconv.ParseFloat(m[0], 64)
		return strings.Replace(s, m[0], "#", 1), v
	}
	kind, v := num(stat)
	for i, old := range l {
		if k, was := num(old); kind != "" && k == kind {
			l[i] = strings.Replace(kind, "#", strconv.FormatFloat(was+v, 'g', -1, 64), 1)
			return l
		}
	}
	return append(l, stat)
}
