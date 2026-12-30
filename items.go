package main

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Item is what the game puts on the clipboard when you press Ctrl+C over an item.
type Item struct {
	Class, Rarity, Name string
	Base                string // empty when the app doesn't know it
	Level               int    // level needed to equip
	Mods                []string
	Bad                 []string       `json:",omitempty"` // lines that start with a minus
	DPS                 float64        // a weapon's damage per second, before your own stats
	Raw                 string         `json:",omitempty"` // as the game copied it, for the calculator
	Tiers               map[string]int `json:",omitempty"` // by line, when the game's advanced copy (Ctrl+Alt+C) gave them
	rolls               []roll
}

type ItemReport struct {
	Item                  Item
	Slot, Target, Verdict string
	Reason, TypeNote      string
	Score, Type, Stats    int // percent: overall, right kind of gear, and stats for your level
	Equipped              int
	HasEquipped, HasStats bool
	CanWear               bool
	Wears                 string   // what you have in that slot now
	Lines, Lose           []Line   // what each stat does, and what you'd give up from the item you wear
	Missing               []string // what the guide's item has and this one lacks
	Pairs                 []Pair   // the two items side by side
	Swap                  string   // swap, catch, even, keep or later. Empty when there is nothing to compare
	slotKey               string
	mineType, mineStats   int        // how the item you wear scores, to explain the answer
	all                   []Line     // every line, even when Lines is left out
	same                  bool       // this is the item you wear
	Offered               string     `json:",omitempty"` // a better one you checked, which you may have put on by now
	Damage                []Change   `json:",omitempty"` // calculated by Path of Building
	Craft                 *CraftPlan `json:",omitempty"` // what to do with it next
	Watch                 []string   `json:",omitempty"` // problems it would cause, such as a skill you could no longer use
	Numbers               string     // why the calculated numbers changed the advice
	Counting              bool       // the numbers are on their way
	counted               string     // the character the numbers were worked out for
	guideSays             string     // Swap before the numbers had their say
	guideReason           string
	Need                  string `json:",omitempty"` // why it has to wait
	Fate                  *Fate
	Sure, SureWhy         string   // sure, close or guess, and what would make the answer better
	Warn                  []string `json:",omitempty"` // what wearing it would cost
	Next                  string   `json:",omitempty"` // your resistances once the next act starts
	Full                  []Change `json:",omitempty"` // what 20% quality would add
	WithRune              string   `json:",omitempty"` // the rune that would make it better than yours
	edge                  float64  // what the calculated change is worth, in percent of damage
	failed, assumed       bool     // the numbers didn't work, or used the guide's gems
}

// itemClasses maps the game's names to Mobalytics' names.
var itemClasses = map[string]string{"Wands": "wand", "Staves": "staff", "Foci": "focus", "Body Armours": "body-armour", "Helmets": "helmet",
	"Gloves": "gloves", "Boots": "boots", "Belts": "belt", "Amulets": "amulet", "Rings": "ring", "Life Flasks": "lifeflask", "Mana Flasks": "manaflask",
	"Charms": "utilityflask", "Shields": "shield", "Bucklers": "buckler", "Targes": "shield", "Crest Shields": "shield", "Tower Shields": "shield", "Traps": "trap", "Trap Tools": "trap", "Quivers": "quiver", "Bows": "bow", "Crossbows": "crossbow", "Sceptres": "sceptre",
	"Quarterstaves": "warstaff", "Spears": "spear", "Flails": "flail", "Daggers": "dagger", "Claws": "claw", "Talismans": "talisman",
	"One Hand Maces": "one-hand-mace", "Two Hand Maces": "two-hand-mace", "One Hand Swords": "one-hand-sword", "Two Hand Swords": "two-hand-sword",
	"One Hand Axes": "one-hand-axe", "Two Hand Axes": "two-hand-axe"}

var (
	rolled    = regexp.MustCompile(`(\d)\([^)]*\)`)
	suffix    = regexp.MustCompile(` \((augmented|implicit|rune|enchant|crafted|fractured|desecrated|unmet)[^)]*\)`)
	number    = regexp.MustCompile(`\d+(?:\.\d+)?`)
	reqLvl    = regexp.MustCompile(`(?i)level:? (\d+)`)
	defence   = regexp.MustCompile(`^(Energy Shield|Armour|Evasion Rating|Evasion|Spirit): `)
	resist    = regexp.MustCompile(`#% to (fire|cold|lightning|chaos) resistance`)
	weaponHit = regexp.MustCompile(`^(?:Physical|Elemental|Fire|Cold|Lightning|Chaos) Damage: (.+)$`)
	hitRange  = regexp.MustCompile(`(\d+)-(\d+)`)
	perSecond = regexp.MustCompile(`^Attacks per Second: ([\d.]+)`)
	property  = regexp.MustCompile(`^(?:Quality|Item Level|Level|Stack Size|Limited to|Radius|Sockets|Critical Hit Chance|Reload Time|Weapon Range|Block chance|Block Chance|Note|Requires|Requirements|Str|Dex|Int|Charm Slots|Grants Skill|Rune|Ward|Runic Ward|Attacks per Second)\b[^:]*:`)
	potion    = regexp.MustCompile(`^(?:Lasts [\d.]+ Seconds?|Consumes \d+ (?:of \d+ )?Charges?|Currently has \d+ Charges?|Recovers [\d.]+ (?:Life|Mana) over)`) // what every flask or charm says
	noNumber  = regexp.MustCompile(`(?i)^(?:cannot be |immun|instant recovery|dazes|(?:bow |melee )?attacks? fire an additional|projectiles? pierce an additional|you can apply an additional|loads an additional|grenade skills fire an additional|warcries empower|removes (?:all )?burning|always |you have no |you cannot |cannot |can't use |you can have |you count as |deal no |damage over time |enemies in your presence |undead minions |minions have |curses (?:you|have) |withered you |trigger )`)
	tierHead  = regexp.MustCompile(`^\{ .*\(Tier: (\d+)\)`)
	skillLv   = regexp.MustCompile(`level of all (?:(\w+) )?spell skills`)
)

func parseItem(text string) (*Item, error) {
	text = strings.ReplaceAll(text, "\r", "")
	if len(text) < 20000 && strings.Contains(strings.Split(text, "\n")[0], ": ") && strings.Contains(text, "\n--------\n") && !strings.Contains(text, "Item Class:") {
		return nil, errors.New("I can only read items in English. Set the game's language to English, then copy it again")
	}
	if len(text) > 20000 || !strings.HasPrefix(strings.TrimSpace(text), "Item Class:") {
		return nil, errors.New("no item copied. Hover an item in game, press Ctrl+C, then try again")
	}
	it := &Item{Raw: text}
	if !strings.Contains(text, "--------") {
		return nil, errors.New("only part of the item was copied. Press Ctrl+C over it again")
	}
	parts := strings.Split(text, "--------")
	if strings.Contains(text, "\nUnidentified") {
		return nil, errors.New("this item is unidentified. Identify it first, then check it again")
	}
	if len(parts) > 1 && strings.Contains(parts[0], "You cannot use this item") { // the name comes after this warning
		parts[1] = strings.TrimSpace(strings.Split(parts[0], "You cannot use")[0]) + "\n" + strings.TrimSpace(parts[1])
		parts = parts[1:]
	}
	for i, line := range strings.Split(strings.TrimSpace(parts[0]), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Item Class: "):
			it.Class = line[12:]
		case strings.HasPrefix(line, "Rarity: "):
			it.Rarity = line[8:]
		case i >= 2 && it.Name == "":
			it.Name = line
		case i >= 3 && line != "":
			it.Name += ", " + line
		}
	}
	hit, rate := 0.0, 0.0
	_, gear := itemClasses[it.Class]
	for _, part := range parts[1:] {
		tier := 0
		for _, line := range strings.Split(part, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "{") { // the lines below it belong to it
				tier = 0
				if m := tierHead.FindStringSubmatch(line); m != nil {
					tier, _ = strconv.Atoi(m[1])
				}
				continue
			}
			if strings.HasPrefix(line, "Requires") || strings.HasPrefix(line, "Level: ") {
				if m := reqLvl.FindStringSubmatch(line); m != nil {
					it.Level, _ = strconv.Atoi(m[1])
				}
				continue
			}
			line = cleanMarkup(rolled.ReplaceAllString(line, "$1"))
			line = suffix.ReplaceAllString(line, "")
			if m := weaponHit.FindStringSubmatch(line); m != nil {
				for _, x := range hitRange.FindAllStringSubmatch(thousands.ReplaceAllString(m[1], "$1$2"), -1) {
					lo, _ := strconv.ParseFloat(x[1], 64)
					hi, _ := strconv.ParseFloat(x[2], 64)
					hit += (lo + hi) / 2
				}
				continue
			}
			if m := perSecond.FindStringSubmatch(line); m != nil {
				rate, _ = strconv.ParseFloat(m[1], 64)
				continue
			}
			named := strings.Contains(line, ": ") && !defence.MatchString(line)
			if line == "" || property.MatchString(line) || potion.MatchString(line) || named && gear || !number.MatchString(line) && !noNumber.MatchString(line) && keystone(line) == nil {
				continue
			}
			before := slices.Clone(it.Mods)
			it.addMod(line)
			it.noteTier(before, tier)
		}
	}
	it.DPS = math.Round(hit*rate*10) / 10
	it.Base = findBase(it.Name)
	if it.Level == 0 {
		it.Level = bases[it.Base].Level
	}
	return it, nil
}

var thousands = regexp.MustCompile(`(\d),(\d{3})\b`)

// addMod keeps one item line. It splits combined resistances and adds up lines that say the same thing.
func (it *Item) addMod(line string) {
	line = thousands.ReplaceAllString(strings.TrimSuffix(line, " — Unscalable Value"), "$1$2")
	if strings.HasPrefix(line, "-") {
		it.Bad = append(it.Bad, line)
		return
	}
	if i := strings.Index(line, "% to "); i > 0 && strings.HasPrefix(line, "+") && strings.HasSuffix(line, " Resistances") {
		var types []string
		if what := strings.TrimSuffix(line[i+5:], " Resistances"); what == "all Elemental" {
			types = []string{"Fire", "Cold", "Lightning"}
		} else if one, other, ok := strings.Cut(what, " and "); ok {
			types = []string{one, other}
		}
		for _, t := range types {
			it.addMod(line[:i+5] + t + " Resistance")
		}
		if types != nil {
			return
		}
	}
	t, v := template(line)
	for i, m := range it.Mods {
		if mt, mv := template(m); mt == t && len(number.FindAllString(m, -1)) == 1 && !defence.MatchString(m) {
			it.Mods[i] = number.ReplaceAllString(m, strconv.FormatFloat(v+mv, 'f', -1, 64))
			return
		}
	}
	it.Mods = append(it.Mods, line)
}

// noteTier remembers the tier of the lines just added. Two modifiers in one line have no single tier.
func (it *Item) noteTier(before []string, tier int) {
	for i, m := range it.Mods {
		if i < len(before) && before[i] != m {
			delete(it.Tiers, before[i])
		} else if i >= len(before) && tier > 0 {
			if it.Tiers == nil {
				it.Tiers = map[string]int{}
			}
			it.Tiers[m] = tier
		}
	}
}

// keystone finds the big passive an item can name on a line of its own.
func keystone(line string) *Passive {
	for _, p := range passives {
		if p.Kind == "keystone" && p.Name == line {
			return &p
		}
	}
	return nil
}

// findBase pulls the base out of a name such as "Hale Pilgrim Vestments".
func findBase(name string) string {
	name = strings.ReplaceAll(name, "’", "'")
	best := ""
	for b := range bases {
		if len(b) > len(best) && strings.Contains(" "+strings.ReplaceAll(name, ",", " ")+" ", " "+b+" ") {
			best = b
		}
	}
	return best
}

func plainBase(b string) string {
	return strings.TrimPrefix(strings.TrimPrefix(b, "Runeforged "), "Runemastered ")
}

// sameStat joins wordings that the game and guides use for one stat.
var sameStat = strings.NewReplacer("evasion rating", "evasion", "increased maximum energy shield", "increased energy shield", "more spell damage", "increased spell damage",
	"attack and cast speed", "skill speed", "culling strike", "culling", "non-channelling ", "")

func template(mod string) (string, float64) {
	sum, n := 0.0, 0
	for _, m := range number.FindAllString(mod, -1) {
		v, _ := strconv.ParseFloat(m, 64)
		sum += v
		n++
	}
	if n > 0 {
		sum /= float64(n)
	}
	t := strings.ToLower(number.ReplaceAllString(mod, "#"))
	return sameStat.Replace(strings.TrimPrefix(t, "+")), sum
}

// closeness says how well one item line serves one guide line. 1 is as good as the guide's, and 2 is the most.
// share is the part of the guide's number to expect at your level.
func closeness(have, want string, share float64) float64 {
	ht, hv := template(have)
	wt, wv := template(want)
	weight := 0.0
	if ht == wt {
		weight = 1
	} else if h, w := resist.FindString(ht), resist.FindString(wt); h != "" && w != "" {
		weight = 0.5 // a different resistance still helps
	} else if h, w := skillLv.FindStringSubmatch(ht), skillLv.FindStringSubmatch(wt); h != nil && w != nil && (h[1] == "" || w[1] == "" && h[1] == "chaos") {
		weight = 1 // "all spell skills" covers any one type, and chaos levels serve a guide that lists all spells
	}
	if weight == 0 || wv == 0 {
		return weight
	}
	return weight * math.Min(hv/(wv*share), 2)
}

// statWeight says how much a stat matters next to the others the guide shows for a slot.
func statWeight(mod string) float64 {
	m := strings.ToLower(mod)
	for _, w := range []struct {
		word   string
		weight float64
	}{{"level of all", 3}, {"movement speed", 3}, {"spell damage", 2}, {"chaos damage", 2}, {"to maximum life", 2}, {"energy shield", 1.5},
		{"cast speed", 1.5}, {"attack speed", 1.5}, {"damage", 2}, {"rarity", 0.3}, {"mana", 0.4}, {"resistance", 1.2}, {"attributes", 0.8},
		{"strength", 0.5}, {"dexterity", 0.5}, {"intelligence", 0.5}, {"stun threshold", 0.3}, {"light radius", 0.1}} {
		if strings.Contains(m, w.word) {
			return w.weight
		}
	}
	return 1
}

// guideWeight is statWeight for this build. Mana is a small stat, except where the guide turns it into strength.
func (p *profile) guideWeight(mod string) float64 {
	w := statWeight(mod)
	if m := strings.ToLower(mod); w < 1 && strings.Contains(m, "mana") && p.manaMatters() != "" {
		return map[bool]float64{true: 1, false: 2}[strings.Contains(m, "regen")]
	}
	return w
}

// smallMost is the most that all minor stats of an item count together, so a pile of them can't beat one big stat.
const smallMost = 0.8

// progress is how far through a stage a level is. The guide shows gear for the end of a stage,
// so early gear is held to a smaller share of those numbers.
func progress(st Stage, level int) float64 {
	if level <= 0 {
		return 1
	}
	return math.Max(0.3, math.Min(1, float64(level)/stageEnd(st)))
}

// statScore can pass 100 when an item beats the guide's numbers for your level.
func (p *profile) statScore(it Item, mods []string, share float64) (score int, lines []Line, missing []string) {
	lines = make([]Line, len(it.Mods))
	spirit := false
	totals := false // the item shows its armour, evasion or energy shield
	for _, m := range it.Mods {
		spirit = spirit || strings.HasPrefix(m, "Spirit: ")
		totals = totals || defence.MatchString(m) && !strings.HasPrefix(m, "Spirit")
	}
	used, total, weights := map[int]bool{}, 0.0, []float64{}
	hasES := false
	for _, m := range mods {
		hasES = hasES || strings.HasPrefix(m, "Energy Shield: ")
	}
	exact := map[string]bool{}
	for _, want := range mods {
		t, _ := template(want)
		exact[t] = true
	}
	weapon := p.attacker && it.DPS > 0
	if weapon { // for an attack build, the weapon's damage matters more than any other line
		l := p.weaponLine(it)
		lines, total, weights = append(lines, l), l.credit, append(weights, weaponWeight)
	}
	for _, want := range mods {
		if t, _ := template(want); weapon && localWeapon.MatchString(t) {
			continue // the damage per second already counts it
		}
		w := p.guideWeight(want)
		if hasES && !strings.HasPrefix(want, "Energy Shield: ") && strings.Contains(strings.ToLower(want), "energy shield") {
			w = 0.5 // the item's total already counts these
		}
		weights = append(weights, w)
		best, bi := 0.0, -1
		wt, _ := template(want)
		for i, have := range it.Mods {
			if ht, _ := template(have); ht != wt && exact[ht] {
				continue // the guide asks for this stat itself, so don't spend it on a near match
			}
			if c := closeness(have, want, share); !used[i] && c > best {
				best, bi = c, i
			}
		}
		if bi < 0 {
			missing = append(missing, want)
			continue
		}
		if used[bi] = true; w < 1 {
			best = math.Min(best, 1) // a lot of a minor stat is still minor
		}
		total += best * w
		l := Line{Text: it.Mods[bi], Why: "Your guide wants this here. Its finished item has " + want + ".", Level: "good", Rank: rankOf(w), credit: best * w}
		if ht, _ := template(it.Mods[bi]); ht != wt {
			l.Why = "Close to what your guide wants here, " + want + "."
		}
		if best < 0.5 || l.Rank == 1 {
			l.Level = "some"
		}
		lines[bi] = l
	}
	for i, have := range it.Mods {
		if !used[i] {
			lines[i] = p.readLine(have, share)
			if t, _ := template(have); weapon && localWeapon.MatchString(t) {
				lines[i] = Line{Text: have, Why: "Already counted in the damage per second.", Level: "some"}
			} else if spirit && strings.HasSuffix(t, "increased spirit") {
				lines[i].Why, lines[i].credit = "Already counted in the item's total.", 0
			} else if localDefence.MatchString(t) && totals {
				lines[i].Why, lines[i].credit = "Already counted in the item's total.", 0
			}
			total += lines[i].credit
		}
	}
	for i, m := range it.Mods {
		lines[i].Tier, lines[i].Roll = it.Tiers[m], it.rollOf(m)
	}
	for _, m := range it.Bad {
		l := Line{Text: m, Why: drawback, Level: "bad", credit: -0.7}
		if strings.Contains(m, "taken") || strings.Contains(m, "Cost") || strings.Contains(m, "Revival") {
			l = Line{Text: m, Why: "A lower number is better here.", Level: "some", credit: 0.4}
		}
		lines = append(lines, l)
		total += l.credit
	}
	small := 0.0
	for _, l := range lines {
		if l.Rank == 1 && l.credit > 0 {
			small += l.credit
		}
	}
	total = math.Max(total-math.Max(0, small-smallMost), 0)
	if len(weights) == 0 { // the guide shows no stats here, so 100 is two good ones
		return int(math.Round(100 * total / 2)), lines, nil
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(weights)))
	need := 0.0
	for _, w := range weights[:int(math.Ceil(float64(len(weights))*(0.4+0.6*share)))] {
		need += w
	}
	return int(math.Round(100 * total / need)), lines, missing
}

// typeShare is how much the kind of item counts next to its stats. Armour type matters more as you
// level, a weapon's own skill matters most at the start, and jewellery is nearly all stats.
func typeShare(slug string, st Stage, level int) float64 {
	switch slug {
	case "ring", "amulet", "belt":
		return 0.05
	case "focus":
		return 0.1
	case "body-armour", "helmet", "gloves", "boots", "shield", "buckler":
		switch st.Act {
		case 0:
			return 0.3
		case 1:
			return 0.1
		}
		return 0.2
	}
	switch {
	case st.Act == 0:
		return 0.25
	case level <= 10:
		return 0.4
	}
	return 0.15
}

var armourOrES = regexp.MustCompile(`(?i)armou?r\s*/\s*energy shield|energy shield\s*/\s*armou?r`)

// typeScore says how well the kind of item fits, whatever its stats are.
func typeScore(it Item, g Gear, st Stage, notes []Note) (int, string) {
	if g.Unique {
		if strings.Contains(strings.ToLower(it.Name), strings.ToLower(uniqueName(g))) {
			return 100, "This is the unique the guide uses."
		}
		return 40, "The guide uses the unique " + uniqueName(g) + " here. Until you find it, look for life, resistances and energy shield."
	}
	have, want := plainBase(it.Base), g.Name
	if have == want {
		return 100, "This is the guide's own base, " + want + "."
	}
	h, known := bases[it.Base]
	w := bases[want]
	if !known {
		return 50, "I don't recognize this base. The guide uses " + want + "."
	}
	named, takesArmour := false, false
	for _, n := range notes {
		if n.Stage == st.Title && n.Section == "Equipment" {
			named = named || strings.Contains(n.Text, have)
			takesArmour = takesArmour || armourOrES.MatchString(n.Text)
		}
	}
	soon := ""
	if w.Level > 0 {
		soon = fmt.Sprintf(" (level %d)", w.Level)
	}
	switch {
	case named:
		return 95, "The guide's notes name " + have + " as a good choice."
	case w.Armour != "":
		kind := strings.ToLower(h.Armour)
		if h.Armour == w.Armour {
			return 90, fmt.Sprintf("Right type: %s, like the guide's %s%s.", kind, want, soon)
		}
		fits, others := false, false
		for _, p := range strings.Split(h.Armour, "/") {
			ok := strings.Contains("/"+w.Armour+"/", "/"+p+"/") || (takesArmour && (p == "Armour" || p == "Energy Shield"))
			fits, others = fits || ok, others || !ok
		}
		if fits && !others {
			if !takesArmour {
				return 80, fmt.Sprintf("Good type: %s. The guide wants %s, like %s%s.", kind, strings.ToLower(w.Armour), want, soon)
			}
			return 80, fmt.Sprintf("Good type: %s. The guide takes armour or energy shield at this stage, and moves to %s%s.", kind, want, soon)
		} else if fits {
			return 60, fmt.Sprintf("Partly right: %s. The guide wants %s, like %s%s.", kind, strings.ToLower(w.Armour), want, soon)
		}
		return 15, fmt.Sprintf("Wrong type: %s. The guide wants %s, like %s%s.", kind, strings.ToLower(w.Armour), want, soon)
	case w.Grants != "" && h.Grants == w.Grants:
		return 95, fmt.Sprintf("Right type: it grants %s, like the guide's %s.", h.Grants, want)
	case w.Grants != "" && h.Grants != "":
		return 45, fmt.Sprintf("Right weapon class, but it grants %s. The guide's %s%s grants %s.", h.Grants, want, soon, w.Grants)
	}
	return 80, fmt.Sprintf("Right kind of item. The guide uses %s%s.", want, soon)
}

// uniqueName drops the slot a guide can add, as in "Darkness Enthroned (gloves)".
func uniqueName(g Gear) string { return strings.Split(g.Name, " (")[0] }

const (
	set1Main = "Main hand, weapon set 1"
	set1Off  = "Off hand, weapon set 1"
)

// bench holds what every comparison needs.
type bench struct {
	b     *Build
	i     int // the current stage
	worn  map[string]Item
	level int
	p     *profile
	want  map[string]bool // stats the player ticked for crafting this kind of item
}

// rareMods finds the stats the guide last showed for a slot that now holds a unique.
func (c bench) rareMods(slug string) []string {
	for i := c.i; i >= 0; i-- {
		for _, g := range c.b.Stages[i].Gear {
			if g.Class == slug && !g.Unique && len(g.Mods) > 0 {
				return g.Mods
			}
		}
	}
	return nil
}

func (c bench) fit(it Item, g Gear) *ItemReport {
	st := c.b.Stages[c.i]
	share := progress(st, c.level)
	r := &ItemReport{Item: it, Slot: g.Slot, Target: g.Name, slotKey: g.Slot}
	r.Type, r.TypeNote = typeScore(it, g, st, c.b.Notes)
	mods := g.Mods
	if g.Unique {
		mods = c.rareMods(g.Class)
	}
	r.Stats, r.Lines, r.Missing = c.p.statScore(it, mods, share)
	r.all = r.Lines
	switch {
	case g.Unique && r.Type == 100:
		r.Score, r.Lines, r.Missing = 1000, nil, nil // nothing else competes with the guide's unique
	case g.Unique && mods != nil:
		r.Score = r.Stats * 85 / 100
	case strings.HasSuffix(g.Class, "flask") && g.Class != "utilityflask":
		// Flasks have no stats in the guide. A bigger one is better, up to the best you can use now.
		have, want := float64(bases[it.Base].Level), float64(bases[g.Name].Level)
		if c.level > 0 {
			want = math.Min(want, float64(c.level))
		}
		r.Type = int(math.Round(100 * math.Min(1, math.Max(have, 1)/math.Max(want, 1))))
		r.Score, r.TypeNote = r.Type, fmt.Sprintf("Bigger flasks heal more. The guide ends up with %s (level %d).", g.Name, bases[g.Name].Level)
	case len(mods) == 0 && g.Class != "utilityflask": // the guide shows no stats, so a full item is five good ones
		r.Score = int(0.3*float64(r.Type)) + r.Stats*2/5*7/10
	case len(mods) == 0:
		r.Score = int(0.7*float64(r.Type)) + min(r.Stats, 100)*3/10
	default:
		w := typeShare(g.Class, st, c.level)
		r.Score = int(math.Round(w*float64(r.Type) + (1-w)*float64(r.Stats)))
	}
	r.HasStats = len(mods) > 0 && r.Score < 1000
	return r
}

// choices lists the guide's slots this item could go in.
func (c bench) choices(it Item, slug string) (out []Gear, old string) {
	stage := c.b.Stages[c.i]
	main := Gear{Slot: set1Main}
	for _, g := range stage.Gear {
		if strings.HasPrefix(g.Slot, "Main hand") && len(g.Mods) > 0 {
			main = g
			break
		}
	}
	for _, g := range stage.Gear {
		if g.Class != slug {
			continue
		}
		if strings.HasPrefix(g.Slot, "Main hand") && len(g.Mods) == 0 {
			// The guide shows this weapon without stats. Before weapon sets matter, it's just another
			// main weapon. After that, only the exact base belongs in this slot.
			if stage.Act != 0 && len(stage.Set1) == 0 {
				g.Slot, g.Mods = main.Slot, main.Mods
			} else if plainBase(it.Base) != g.Name {
				continue
			}
		}
		out = append(out, g)
	}
	for i := c.i - 1; i >= 0 && len(out) == 0; i-- { // the guide moved on from this class, but yours may still win
		for _, g := range c.b.Stages[i].Gear {
			if g.Class == slug && len(g.Mods) > 0 {
				out, old = append(out, g), c.b.Stages[i].Title
			}
		}
	}
	return
}

// judge compares an item with the guide's gear for its slot and with what you wear now.
func judge(it Item, b *Build, i int, worn map[string]Item, level int) (*ItemReport, error) {
	slug, ok := itemClasses[it.Class]
	c := bench{b, i, worn, level, newProfile(b, i, worn, level), nil}
	if !ok {
		return c.loose(it)
	}
	stage := b.Stages[i]
	gear, old := c.choices(it, slug)
	var best *ItemReport
	for _, g := range gear {
		r := c.fit(it, g)
		if w, ok := worn[g.Slot]; ok {
			if off, both := worn[set1Off]; both && slug == "staff" && w.Class != "Staves" && g.Slot == set1Main {
				both := Item{Class: w.Class, Name: w.Name + " and " + off.Name, Base: w.Base} // a staff replaces both hands
				for _, m := range append(append([]string{}, w.Mods...), off.Mods...) {
					both.addMod(m)
				}
				w = both
			}
			mine := c.fit(w, g)
			r.Equipped, r.HasEquipped, r.Wears = mine.Score, true, w.Name
			r.same = sameItem(w, it)
			r.mineType, r.mineStats = mine.Type, mine.Stats
			r.Pairs = pairs(mine.all, r.all)
			for _, l := range mine.Lines {
				if l.Level == "good" || l.Level == "some" {
					r.Lose = append(r.Lose, l)
				}
			}
		}
		if best == nil || r.same || r.Score-r.Equipped > best.Score-best.Equipped {
			best = r
		}
		if r.same {
			break
		}
	}
	if s := wornIn(worn, it); s != "" && best != nil && !best.same { // worn in a slot the guide doesn't list
		best.slotKey, best.Slot, best.Wears, best.HasEquipped, best.Equipped, best.same = s, s, it.Name, true, best.Score, true
	}
	if best == nil {
		r := &ItemReport{Item: it, Verdict: "Skip", Slot: it.Class, Reason: "Your guide doesn't use " + strings.ToLower(it.Class) + "."}
		_, r.Lines, _ = c.p.statScore(it, nil, progress(stage, level))
		switch slug {
		case "sceptre", "shield", "buckler", "focus":
			if held, ok := worn[set1Main]; ok && needsBothHands(held) {
				r.Verdict, r.Reason = "Save it", "Your "+strings.ToLower(bases[held.Base].Kind)+" needs both hands, so this has to wait."
			} else if !twoHands(stage) {
				r.slotKey, r.CanWear = set1Off, true
				if _, held := worn[set1Off]; !held {
					r.Reason += " It's fine to hold until you find a better off hand."
				}
			}
		case "utilityflask", "lifeflask", "manaflask": // everyone uses these, whether the guide lists them or not
			r.Verdict = "Small help"
			r.Reason = "Your guide doesn't list " + strings.ToLower(it.Class) + ", so use the best one you can."
		case "quiver":
		default:
			r.slotKey, r.CanWear = set1Main, true
		}
		if s := wornIn(worn, it); s != "" {
			r.Verdict, r.slotKey, r.same = "Wearing", s, true
			r.CanWear = false
			c.flasks(r)
			return r, nil
		}
		r.CanWear = len(slotsFor(it)) > 0
		c.besideWorn(r)
		c.flasks(r)
		return r, nil
	}
	best.CanWear = true
	if held := worn[set1Main]; best.Slot == set1Off && held.Class == "Staves" {
		best.Verdict, best.Reason = "Save it", "Your staff needs both hands. Save this until you have a good wand to go with it."
		best.Swap = swapAnswer(best)
		return best, nil
	}
	switch diff := best.Score - best.Equipped; {
	case best.same:
		best.Verdict, best.Lose, best.Pairs = "Wearing", nil, nil
		switch {
		case best.Score >= 60:
			best.Reason = "A strong item for this level. Keep it."
		case best.Score >= 30:
			best.Reason = "It's fine for now. Here's what each stat does for you."
		default:
			best.Reason = "It does little for your build, so almost any upgrade will help."
		}
	case best.HasEquipped && diff >= 3:
		best.Verdict, best.Reason = "Equip", "Better for your build than your "+best.Wears+"."
	case best.HasEquipped && diff > -3:
		best.Verdict, best.Reason = "Skip", "About as good as your "+best.Wears+", so there's no need to change."
	case best.HasEquipped:
		best.Verdict, best.Reason = "Skip", "Your "+best.Wears+" is better for your build."
	case best.Score >= 60:
		best.Verdict, best.Reason = "Equip", "A strong fit for your build at this level."
		if best.Type < 30 {
			best.Reason = "Good stats for this level, so wear it for now, even though it's the wrong type of gear for your build."
		}
	case best.Score >= 30:
		best.Verdict, best.Reason = "Good for now", "Worth wearing until you find better."
	default:
		best.Verdict, best.Reason = "Weak", "It does little for your build. Wear it only if the slot is empty."
	}
	if v := best.Verdict; best.HasEquipped && (v == "Equip" || v == "Skip") {
		best.Reason += byType(best) + tradeOff(best)
	}
	if old != "" {
		best.Reason += " " + stage.Title + " of the guide no longer uses " + strings.ToLower(it.Class) + ", so I compared it with " + old + "."
	}
	if it.Level > level && level > 0 && (best.Verdict == "Equip" || best.Verdict == "Good for now") {
		best.Verdict, best.Reason = "Keep", fmt.Sprintf("Save it for level %d. I'll tell you when you get there.", it.Level)
	}
	best.Swap = swapAnswer(best)
	c.flasks(best)
	best.Score, best.Stats, best.Equipped = min(best.Score, 100), min(best.Stats, 100), min(best.Equipped, 100)
	return best, nil
}

// twoHands says whether the guide's main weapon leaves no hand free for a shield.
func twoHands(st Stage) bool {
	for _, g := range st.Gear {
		if g.Slot == set1Main {
			return contains([]string{"staff", "warstaff", "bow", "crossbow", "two-hand-mace", "two-hand-sword", "two-hand-axe", "talisman", "trap"}, g.Class)
		}
	}
	return false
}

// byType explains an answer that goes against the stats, because the page shows those side by side.
func byType(r *ItemReport) string {
	diff, stats := r.Score-r.Equipped, r.Stats-r.mineStats
	if diff >= 3 && stats <= 0 && r.Type > r.mineType || diff <= -3 && stats >= 0 && r.Type < r.mineType {
		return " That's because of the type of gear, not the stats. " + r.TypeNote
	}
	return ""
}

// tradeOff names a skill level you'd gain or give up, because that's a choice between damage and staying alive.
func tradeOff(r *ItemReport) string {
	level := func(lines []Line) *Line {
		for i, l := range lines {
			if (l.Level == "good" || l.Level == "some") && strings.Contains(strings.ToLower(l.Text), "to level of all") {
				return &lines[i]
			}
		}
		return nil
	}
	have, lose := level(r.Lines), level(r.Lose)
	if r.Verdict == "Equip" && lose != nil && have == nil {
		return " But you'd lose " + lose.Text + "." + forSkills(lose, " Keep yours if you rely on %s.")
	} else if r.Verdict == "Skip" && have != nil && lose == nil {
		return " This one has " + have.Text + "." + forSkills(have, " Take it if you rely on %s.")
	}
	return ""
}

func forSkills(l *Line, say string) string {
	if _, who, ok := strings.Cut(l.Why, "Raises the level of "); ok {
		return fmt.Sprintf(say, strings.SplitN(who, ".", 2)[0])
	}
	return ""
}

// weaponWeight is how much a weapon's damage counts for an attack build, next to weights such as 2 for life.
const weaponWeight = 10

// weaponLine compares a weapon's damage per second with the best plain weapon of its kind you could use.
func (p *profile) weaponLine(it Item) Line {
	kind := bases[it.Base].Kind
	par, known := p.par[kind]
	if !known {
		for n, b := range bases {
			if b.Kind == kind && n == plainBase(n) && (p.level <= 0 || b.Level <= p.level) {
				par = math.Max(par, b.DPS)
			}
		}
		p.par[kind] = par
	}
	l := Line{Text: fmt.Sprintf("%g damage per second", it.DPS), Rank: 3}
	if par == 0 {
		l.Why, l.Level, l.credit = "Your attacks use this.", "some", weaponWeight/2
		return l
	}
	size := it.DPS / (par * 1.5) // a good magic or rare weapon beats a plain one by about half
	l.credit = weaponWeight * math.Min(size, 4)
	switch {
	case size >= 1:
		l.Level, l.Why = "good", "Strong for your level. This is what your attacks hit with."
	case size >= 0.6:
		l.Level, l.Why = "good", "Normal for your level. This is what your attacks hit with."
	default:
		l.Level, l.Why = "some", fmt.Sprintf("Weak for your level. A plain weapon of this kind can do %g.", par)
	}
	return l
}

// loose reads things you socket or carry rather than wear, such as jewels and runes.
func (c bench) loose(it Item) (*ItemReport, error) {
	r := &ItemReport{Item: it, Slot: it.Class}
	if it.Rarity == "Currency" && slices.ContainsFunc(it.Mods, slotPrefix.MatchString) {
		return c.rune(r), nil
	}
	gives, does := notables(it.Raw)
	if it.Class != "Jewels" || len(it.Mods)+len(gives) == 0 {
		return nil, unknownThing(strings.Split(it.Name, ", ")[0])
	}
	it.Mods = append(slices.Clone(it.Mods), does...)
	good, some := 0, 0
	for _, m := range it.Mods {
		l := c.p.readLine(m, progress(c.b.Stages[c.i], c.level))
		l.Tier, l.Roll = it.Tiers[m], it.rollOf(m)
		r.Lines = append(r.Lines, l)
		if l.Level == "good" {
			good++
		} else if l.Level == "some" {
			some++
		}
	}
	switch {
	case good > 0:
		r.Verdict, r.Reason = "Useful", fmt.Sprintf("%d of its %d stats help your build a lot.", good, len(it.Mods))
	case some > 0:
		r.Verdict, r.Reason = "Small help", "It helps your build a little."
	default:
		r.Verdict, r.Reason = "Skip", "None of its stats clearly help your build."
	}
	if len(gives) > 0 {
		r.Reason = "It gives you " + strings.Join(gives, " and ") + " from the passive tree, without the walk. " + r.Reason
	}
	return r, nil
}

// rune says where a rune does the most, out of the gear you wear. Each of its lines names the gear it's for.
func (c bench) rune(r *ItemReport) *ItemReport {
	share := progress(c.b.Stages[c.i], c.level)
	worth := map[string]int{"good": 2, "some": 1}
	free, full, line, place := "", "", "", ""
	best, bestFree, bestFull := 0, 0, 0
	for _, m := range r.Item.Mods {
		l := c.p.readLine(m, share)
		r.Lines = append(r.Lines, l)
		on, does, ok := strings.Cut(m, ": ")
		w := worth[l.Level]
		if !ok || w == 0 {
			continue
		}
		if w > best {
			best, place, line = w, on, does
		}
		for _, slot := range slices.Sorted(maps.Keys(c.worn)) {
			it := c.worn[slot]
			if !runeGoesOn(on, it) || strings.Contains(slot, "set 2") || locked.MatchString(strings.ReplaceAll(it.Raw, "\r", "")) {
				continue
			}
			w := w
			if anyDefence.MatchString(does) { // it only raises what the item has, which may not be what you build
				w = worth[c.p.readLine(anyDefence.ReplaceAllString(does, "increased "+defencesOf(it)), share).Level]
			}
			if socketsOn(it.Raw) > strings.Count(it.Raw, "(rune)") {
				if w > bestFree {
					bestFree, free = w, "Put it in your "+it.Name+": "+does+"."
				}
			} else if socketsOn(it.Raw) == 0 && takesRunes(it) && w > bestFull {
				bestFull, full = w, it.Name
			}
		}
	}
	switch {
	case best == 0:
		r.Verdict, r.Reason = "Skip", "None of its stats clearly help your build."
	case free != "":
		r.Verdict, r.Reason = "Useful", free
	default:
		r.Verdict, r.Reason = "Save it", fmt.Sprintf("Best in %s, for %s, but nothing you wear has a free socket for it.", strings.ToLower(place), line)
		if full != "" {
			r.Reason += " An Artificer's Orb can add a socket to your " + full + "."
		}
	}
	return r
}

var anyDefence = regexp.MustCompile(`increased Armour, Evasion and Energy Shield$`)

// defencesOf names the defences an item has, in the game's words.
func defencesOf(it Item) string {
	var l []string
	for _, d := range []string{"Armour", "Evasion Rating", "Energy Shield"} {
		if strings.Contains(it.Raw, "\n"+d+": ") {
			l = append(l, strings.TrimSuffix(d, " Rating"))
		}
	}
	if len(l) == 1 && l[0] == "Evasion" {
		return "Evasion Rating"
	}
	return strings.Join(l, " and ")
}

// runeGoesOn reads the gear a line of a rune names, such as "Wand or Staff" or "Martial Weapon".
func runeGoesOn(on string, it Item) bool {
	if !takesRunes(it) {
		return false
	}
	slug, on := itemClasses[it.Class], strings.ToLower(on)
	caster := slug == "wand" || slug == "staff"
	armour := slices.Contains([]string{"body-armour", "helmet", "gloves", "boots", "shield", "buckler", "focus"}, slug)
	switch {
	case strings.Contains(on, "all equipment"):
		return true
	case strings.Contains(on, "martial weapon"):
		return !armour && !caster
	case strings.Contains(on, "armour") && !strings.Contains(on, "body"):
		return armour
	case strings.Contains(on, "caster weapon"):
		return caster
	}
	return slices.ContainsFunc(strings.FieldsFunc(on, func(r rune) bool { return r == ',' || r == ' ' }), func(w string) bool {
		return strings.HasPrefix(slug, w) && len(w) > 3 || slug == "focus" && w == "foci" || slug == "body-armour" && w == "body"
	})
}
