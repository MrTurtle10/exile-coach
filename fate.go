package main

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Fate says in one word what to do with an item, and why. The rules are for 1.0: the Salvage Bench gives an
// Artificer's Shard for each socket and quality currency for quality, and disenchanting gives a Transmutation Shard
// for a magic item, a Regal Shard for a rare one and a Chance Shard for a unique.
type Fate struct {
	Word, Why string // Wear, Keep, Check its price, Salvage, Disenchant or Leave it
}

const (
	doWear, doKeep, doPrice          = "Wear", "Keep", "Check its price"
	doSalvage, doDisenchant, doLeave = "Salvage", "Disenchant", "Leave it"
)

var socketLine = regexp.MustCompile(`(?m)^Sockets: (.+)$`)

// socketsOn counts an item's rune sockets.
func socketsOn(raw string) int {
	if m := socketLine.FindStringSubmatch(strings.ReplaceAll(raw, "\r", "")); m != nil {
		return strings.Count(m[1], "S")
	}
	return 0
}

func qualityOf(raw string) int {
	n := 0
	if m := quality.FindStringSubmatch(raw); m != nil {
		n, _ = strconv.Atoi(m[1])
	}
	return n
}

// fate is nil for what you wear already, and for things that aren't gear or jewels.
func (a *App) fate(r *ItemReport) *Fate {
	it, i := r.Item, a.stageIndex()
	slug, gear := itemClasses[it.Class]
	if i < 0 || r.same || !gear && it.Class != "Jewels" || !contains([]string{"Normal", "Magic", "Rare", "Unique"}, it.Rarity) {
		return nil
	}
	switch {
	case r.Swap == "swap" || r.Swap == "catch":
		return &Fate{Word: doWear}
	case r.WithRune != "":
		return &Fate{doKeep, r.WithRune}
	case r.Need != "":
		return &Fate{doKeep, "You can use it once you have the attributes."}
	case r.Swap == "later" || r.Verdict == "Keep":
		return &Fate{doKeep, fmt.Sprintf("You can wear it from level %d.", it.Level)}
	case r.Verdict == "Save it":
		return &Fate{doKeep, "It's for when you change your weapon."}
	case r.Swap == "" && r.CanWear && (r.Verdict == "Equip" || r.Verdict == "Good for now"):
		return &Fate{Word: doWear}
	case it.Class == "Jewels" && r.Verdict == "Useful":
		return &Fate{doKeep, "It goes in a jewel socket on your passive tree."}
	}
	if r.Swap == "even" && it.Rarity == "Magic" && r.Craft != nil && r.Craft.Go && strings.Contains(r.Craft.Do+r.Craft.Why, "Regal Orb") {
		return &Fate{doKeep, "It's about even with yours, and a Regal Orb would add one more stat to it."}
	}
	if orb := flaskRoom(it, a.S.Worn[r.slotKey]); orb != "" && (r.Swap == "even" || r.Swap == "keep") {
		return &Fate{doKeep, "It's a bigger flask than yours. Use an " + orb + " on it, then check it again."}
	}
	if slug == "amulet" && it.Rarity == "Rare" && slices.ContainsFunc(it.Mods, func(m string) bool { return strings.HasSuffix(m, " to Spirit") }) {
		return &Fate{doKeep, "Spirit on an amulet is hard to find, and it pays for one more aura or minion."}
	}
	if why := a.wantedLater(it, slug, i); why != "" {
		return &Fate{doKeep, why}
	}
	sockets, qual := socketsOn(it.Raw), qualityOf(it.Raw)
	scrap := ""
	switch {
	case sockets == 1:
		scrap = "The Salvage Bench gives an Artificer's Shard for its socket"
	case sockets > 1:
		scrap = fmt.Sprintf("The Salvage Bench gives %d Artificer's Shards for its sockets", sockets)
	case qual >= 5:
		scrap = "The Salvage Bench gives quality currency for its quality"
	}
	if scrap != "" && sockets > 0 && qual >= 5 {
		scrap += ", and quality currency for its quality"
	}
	if why := worthAsking(it, sockets, qual); why != "" {
		return &Fate{doPrice, why}
	}
	if scrap != "" {
		if a.act == 1 && !a.endgame {
			scrap += ". Renly opens the bench in Act 1"
		}
		return &Fate{doSalvage, scrap + "."}
	}
	switch it.Rarity {
	case "Magic":
		return &Fate{doDisenchant, "It gives a Transmutation Shard. The vendor who sells wands and staves does it."}
	case "Rare":
		return &Fate{doDisenchant, "It gives a Regal Shard. The vendor who sells wands and staves does it."}
	}
	return &Fate{doLeave, "Plain gear without sockets or quality isn't worth the bag space."}
}

// wantedLater says why an item is worth stash space although you have no use for it yet.
func (a *App) wantedLater(it Item, slug string, i int) string {
	b := a.S.Build
	for n := i; n < len(b.Stages); n++ {
		for _, g := range b.Stages[n].Gear {
			if it.Rarity == "Unique" && g.Unique && strings.Contains(strings.ToLower(it.Name), strings.ToLower(uniqueName(g))) {
				if n == i {
					return "Your guide uses this unique."
				}
				return "Your guide uses this unique in " + b.Stages[n].Title + "."
			}
		}
	}
	// The next part may switch to another kind of weapon. A good one can wait for that.
	if next := i + 1; it.Rarity == "Rare" && next < len(b.Stages) && !usesKind(b.Stages[i], slug) && usesKind(b.Stages[next], slug) {
		if r, err := judge(it, b, next, map[string]Item{}, a.level()); err == nil && r.Score >= 50 && r.Type >= 50 {
			return "Your guide switches to this kind of gear in " + b.Stages[next].Title + "."
		}
	}
	return ""
}

func usesKind(s Stage, slug string) bool {
	return slices.ContainsFunc(s.Gear, func(g Gear) bool { return g.Class == slug })
}

// worthAsking says why other players may pay for an item. The app has no prices, so it only points out what's rare.
func worthAsking(it Item, sockets, qual int) string {
	switch it.Rarity {
	case "Unique":
		return "Some uniques sell well, and most don't. If nobody wants it, disenchant it for a Chance Shard."
	case "Normal":
		usual := 1
		if itemClasses[it.Class] == "body-armour" || needsBothHands(it) {
			usual = 2
		}
		if sockets > usual || qual > 20 {
			return "It has more sockets or quality than usual, and crafters pay for that."
		}
		return ""
	}
	high, sum := 0, 0.0
	for _, x := range it.rolls {
		if x.of >= 5 && x.best <= 3 {
			if w := tradeWorth(x.line); w >= 5 {
				high++
				sum += w
			}
		}
	}
	if high >= 2 && sum >= 11 {
		return fmt.Sprintf("%d of its stats rolled near the top, so someone may pay for it.", high)
	}
	return ""
}

// roll says how good one modifier is: the best-th best of so many tiers. The words avoid tier numbers, because
// players and tools count them from both ends. place and possible count only the tiers an item of this level can have.
type roll struct {
	line            string
	best, of        int
	place, possible int
	prefix          bool
}

func (x roll) String() string {
	side := map[bool]string{true: "prefix", false: "suffix"}[x.prefix]
	switch {
	case x.possible < 2:
		return side
	case x.place == 1:
		return side + ", the best of " + strconv.Itoa(x.possible) + " tiers it could have"
	}
	n := strconv.Itoa(x.place)
	switch {
	case x.place%10 == 2 && x.place != 12:
		n += "nd"
	case x.place%10 == 3 && x.place != 13:
		n += "rd"
	default:
		n += "th"
	}
	return fmt.Sprintf("%s, %s best of %d tiers it could have", side, n, x.possible)
}

// rollsOn works out the side and tier of each modifier from its number. It leaves out a line that two modifiers
// may have written together, as its number says nothing about either.
func rollsOn(it Item) (out []roll) {
	at, known := craftData.bases[plainBase(it.Base)]
	if !known || it.Raw == "" || it.Rarity == "Unique" || it.Rarity == "Normal" {
		return nil
	}
	pool, level := craftData.pools[at], 100
	if m := itemLevel.FindStringSubmatch(it.Raw); m != nil {
		level, _ = strconv.Atoi(m[1])
	}
	_, _, _, lines, _ := affixes(it.Raw, pool)
	for _, line := range lines {
		key, v := template(line)
		var found *roll
		for _, i := range pool {
			m := craftData.mods[i]
			if len(m.keys) != 1 || m.keys[0] != key {
				continue
			}
			for t, tier := range m.tiers {
				_, low := template(rollRange.ReplaceAllString(tier.lines[0], "$1"))
				_, high := template(rollRange.ReplaceAllString(tier.lines[0], "$2"))
				if v >= min(low, high)-0.01 && v <= max(low, high)+0.01 && (found == nil || len(m.tiers) > found.of) {
					can := 0
					for _, x := range m.tiers {
						can += btoi(x.level <= level)
					}
					can = max(can, t+1)
					found = &roll{line, len(m.tiers) - t, len(m.tiers), can - t, can, m.prefix}
				}
			}
		}
		if found != nil {
			out = append(out, *found)
		}
	}
	return
}

// rollOf is what the page shows beside a line.
func (it Item) rollOf(line string) string {
	for _, x := range it.rolls {
		if x.line == line {
			return x.String()
		}
	}
	return ""
}

// certainty says how far to trust an answer: sure, close or guess, and what would make it better.
func (a *App) certainty(r *ItemReport) (word, why string) {
	_, gear := itemClasses[r.Item.Class]
	if r.same || r.Counting || !gear || !r.CanWear || r.HasEquipped && !a.S.NoNumbers && r.counted == "" { // the numbers are still to come
		return "", ""
	}
	unread := slices.ContainsFunc(r.all, func(l Line) bool { return l.Level == "unknown" })
	switch n := len(a.S.Worn); {
	case !r.HasEquipped:
		return "guess", "You haven't saved what you wear there, so I can't compare."
	case a.S.NoNumbers:
		return "guess", "The damage calculator is off, so this is from the stats only."
	case r.failed:
		return "guess", "I couldn't work out the numbers, so this is from the stats only."
	case r.assumed:
		return "guess", "You haven't ticked your gems, so I counted with your guide's."
	case n < 6:
		return "guess", fmt.Sprintf("Only %d of your items are saved. Save the rest for better numbers.", n)
	case unread:
		return "close", "I can't judge one of its lines, so read it yourself."
	case r.edge > -4 && r.edge < 4:
		return "close", "In numbers the two are nearly equal."
	}
	return "sure", ""
}

// conclude fills in what follows from a finished answer. It runs again when the numbers changed the answer.
func (a *App) conclude(r *ItemReport) {
	if names, needs := unmet(r.Item); names != "" && (r.Swap == "swap" || r.Swap == "catch" || r.Swap == "later" && r.Need == "" && r.Item.Level <= a.level()) {
		r.Swap, r.Need = "later", "Not yet: too little "+names
		r.Numbers = "It's a good item, but it needs " + needs + ". Save it until you have enough."
	}
	r.Fate = a.fate(r)
	r.Sure, r.SureWhy = a.certainty(r)
	a.noteAnswer(r)
}

// nextAct says what the elements will be once the next act's penalty counts. It's empty when that's no news.
func (a *App) nextAct(before, after map[string]float64) string {
	if a.endgame {
		return ""
	}
	parts, moved := []string{}, false
	for i, k := range elements {
		moved = moved || after[k] != before[k]
		if after[k] < 75 { // above the cap the app doesn't know how much is spare
			parts = append(parts, fmt.Sprintf("%s %.0f%%", strings.ToLower(low[i]), after[k]-10))
		}
	}
	if !moved || len(parts) == 0 {
		return ""
	}
	if n := len(parts); n > 1 {
		parts = append(parts[:n-2], parts[n-2]+" and "+parts[n-1])
	}
	return "The next act takes 10% off each. With this on you'd have " + strings.Join(parts, ", ") + "."
}

// atFull writes the item with 20% quality. It gives "" when quality does nothing here or there's enough already.
func atFull(it Item) string {
	raw := strings.ReplaceAll(it.text(), "\r", "")
	armour := slices.ContainsFunc(it.Mods, func(m string) bool { return defence.MatchString(m) && !strings.HasPrefix(m, "Spirit") })
	if qualityOf(raw) >= 20 || locked.MatchString(raw) || !armour && !isMartial(it, itemClasses[it.Class]) {
		return ""
	}
	if quality.MatchString(raw) {
		return quality.ReplaceAllString(raw, "Quality: +20%")
	}
	return strings.Replace(raw, "--------\n", "--------\nQuality: +20% (augmented)\n", 1)
}

// cantTell explains things that aren't judged like gear: quest items, and items nobody has identified.
func cantTell(text string, b *Build) string {
	text = strings.ReplaceAll(text, "\r", "")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "Item Class: ") {
		return ""
	}
	name := strings.TrimSpace(lines[2])
	if strings.HasPrefix(lines[0], "Item Class: Quest") || strings.TrimSpace(lines[1]) == "Rarity: Quest" {
		return name + " is for a quest, so there's nothing to compare. Keep it until the quest takes it"
	}
	if !strings.Contains(text, "\nUnidentified") || strings.TrimSpace(lines[1]) != "Rarity: Unique" {
		return ""
	}
	base := plainBase(findBase(name))
	if base == "" {
		return ""
	}
	could, wanted := []string{}, ""
	for _, n := range sortedKeys(trade.Uniques) {
		if trade.Uniques[n][0] == base {
			could = append(could, n)
			if b != nil && slices.ContainsFunc(b.Stages, func(s Stage) bool {
				return slices.ContainsFunc(s.Gear, func(g Gear) bool { return g.Unique && uniqueName(g) == n })
			}) {
				wanted = n
			}
		}
	}
	switch {
	case len(could) == 0:
		return ""
	case wanted != "":
		return "identify this one. It could be " + wanted + ", which your guide uses"
	case len(could) == 1:
		return "this can only be " + could[0] + ". Identify it, then check it again"
	}
	return "this could be " + strings.Join(could[:len(could)-1], ", ") + " or " + could[len(could)-1] + ". Identify it, then check it again"
}

// wikiURL is the page about the item checked last: a unique by its name, and the rest by the base.
func (a *App) wikiURL() string {
	page := ""
	switch {
	case a.gem != nil:
		page = a.gem.Name
	case a.last == nil:
	case a.last.Item.Rarity == "Unique":
		page, _, _ = strings.Cut(a.last.Item.Name, ", ")
	default:
		page = a.last.Item.Base
	}
	if page == "" {
		return ""
	}
	return "https://www.poe2wiki.net/wiki/" + url.PathEscape(strings.ReplaceAll(strings.ReplaceAll(page, "’", "'"), " ", "_"))
}
