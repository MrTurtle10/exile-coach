package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// OrbReport says what a copied orb does, whether it's the right one for the item you checked, and what it's worth.
type OrbReport struct {
	Name, Does, Use string
	Count           int
	For             string // the item it was compared with
	Right           string // yes, no, or empty when that can't be said
	Why             string
	Mine            string // what you wear that it's good for
	Worth           string
	Unread          bool // it's gear nobody has identified, and Right says whether that's worth it
}

// orb is what one kind of currency does. The rarities are those it works on. Checked against public 1.0 guides.
type orb struct {
	name, does, use string
	on              []string
	gear            bool // it goes on gear, so it can be compared with an item
}

const (
	normal, magic, rareItem = "Normal", "Magic", "Rare"
)

var orbs = []orb{
	{"Scroll of Wisdom", "Identifies an item.", "Keep a few on you.", nil, false},
	{"Orb of Transmutation", "Turns a normal item magic, with one stat.", "Use them freely on a good base while you level.", []string{normal}, true},
	{"Orb of Augmentation", "Adds a stat to a magic item with room for one.", "Use it on every magic item you'd wear.", []string{magic}, true},
	{"Regal Orb", "Turns a magic item rare and adds one stat.", "Use it on a magic item with two good stats.", []string{magic}, true},
	{"Orb of Alchemy", "Turns a normal or magic item rare, with four random stats.", "Good for a new weapon base or a waystone.", []string{normal, magic}, true},
	{"Exalted Orb", "Adds a random stat to a rare item with room for one.", "Players pay with these too, so use it only on something you'll wear for a while.", []string{rareItem}, true},
	{"Chaos Orb", "Takes one random stat off a rare item and adds another.", "It can take a good stat, so use it on an item with one or more bad ones. Players also pay with it.", []string{rareItem}, true},
	{"Orb of Annulment", "Takes one random stat off a magic or rare item.", "Risky. Use it when most of the stats are bad, or sell it.", []string{magic, rareItem}, true},
	{"Divine Orb", "Rolls the numbers of an item's stats again, within their range.", "Worth a lot. Trade it for gear instead, unless your item is finished.", []string{magic, rareItem, "Unique"}, true},
	{"Vaal Orb", "Changes an item in a random way and corrupts it, so nothing can change it again.", "It can ruin the item. Use it on spares and finished waystones only.", nil, false},
	{"Orb of Chance", "Turns a normal item into a unique, or destroys it.", "It almost always destroys the item.", []string{normal}, true},
	{"Fracturing Orb", "Locks one random stat of a rare item with four or more, so it can't be changed.", "For crafting in endgame. Sell it if you don't craft.", []string{rareItem}, true},
	{"Artificer's Orb", "Adds a rune socket to a weapon or armour.", "Use it on something you'll wear for a while, then put a rune in.", nil, false},
	{"Lesser Jeweller's Orb", "Gives a skill gem three support sockets.", "Use it on your main skill first.", nil, false},
	{"Greater Jeweller's Orb", "Gives a skill gem four support sockets.", "Rare. Use it on your main skill only.", nil, false},
	{"Perfect Jeweller's Orb", "Gives a skill gem five support sockets.", "Very rare. Use it on your main skill in endgame, or sell it.", nil, false},
	{"Gemcutter's Prism", "Raises the quality of a skill gem.", "Use it on your main skill first.", nil, false},
	{"Armourer's Scrap", "Raises the quality of armour, for more of its armour, evasion or energy shield.", "Use them on what you wear now. Better rarity takes more of them.", nil, false},
	{"Blacksmith's Whetstone", "Raises the quality of a weapon you hit with, for more damage.", "Use them on your weapon if your damage comes from it.", nil, false},
	{"Arcanist's Etcher", "Raises the quality of a wand, staff or sceptre.", "Use them on the one you hold.", nil, false},
	{"Glassblower's Bauble", "Raises the quality of a flask.", "Use them on your life flask first.", nil, false},
	{"Mirror of Kalandra", "Makes a copy of an item.", "The most valuable thing there is. Don't use it. Sell it.", nil, false},
	{"Hinekora's Lock", "Shows what the next orb would do before you use it.", "Worth a lot. Sell it if you don't craft.", nil, false},
}

var (
	orbSize   = regexp.MustCompile(`^(Greater|Perfect) (Orb of Transmutation|Orb of Augmentation|Regal Orb|Exalted Orb|Chaos Orb)$`)
	stackSize = regexp.MustCompile(`(?m)^Stack Size: ([\d.,]+)`)
	orbLevels = map[string][2]int{"Orb of Transmutation": {44, 70}, "Orb of Augmentation": {44, 70}, "Regal Orb": {35, 50}, "Exalted Orb": {35, 50}, "Chaos Orb": {35, 50}}
)

func findOrb(name string) *orb {
	for i := range orbs {
		if orbs[i].name == name {
			return &orbs[i]
		}
	}
	return nil
}

// isOrb says whether the text is a stack of currency, and which.
func isOrb(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if strings.TrimSpace(first) != "Item Class: Stackable Currency" {
		return ""
	}
	return currencyName(text)
}

// checkOrb answers for an orb. The item you checked before it is the one it's meant for.
func (a *App) checkOrb(name, text string, item *ItemReport) error {
	r := &OrbReport{Name: name, Count: 1}
	if m := stackSize.FindStringSubmatch(strings.ReplaceAll(text, "\r", "")); m != nil {
		r.Count, _ = strconv.Atoi(strings.NewReplacer(",", "", ".", "").Replace(m[1]))
	}
	plain, size := name, 0
	if m := orbSize.FindStringSubmatch(name); m != nil {
		plain, size = m[2], map[string]int{"Greater": 1, "Perfect": 2}[m[1]]
	}
	o := findOrb(plain)
	r.Worth = a.worthOf(name, r.Count)
	switch {
	case o != nil:
		r.Does, r.Use = o.does, o.use
		if size > 0 {
			r.Does += fmt.Sprintf(" The stat it adds is of modifier level %d or higher, so it skips the smallest rolls.", orbLevels[plain][size-1])
			r.Use = "Save it for an item you'll keep, or sell it."
		}
		if o.gear && item != nil {
			r.judge(o, item)
		}
		if strings.HasSuffix(o.name, "Jeweller's Orb") {
			r.Mine = a.socketMore(o.name)
		} else if r.Right != "yes" {
			if r.Mine = a.goodOnMine(o.name); r.Mine != "" { // the item you checked before isn't the question then
				r.Right, r.For, r.Why = "", "", ""
			}
		}
	case a.catalyst(r), r.look():
	case strings.HasPrefix(name, "Omen of "):
		r.Does = "Changes what your next use of a certain orb does. Read it, and switch it on before you use the orb."
		r.Use = "Sell it if you don't craft."
	case strings.Contains(name, "Essence of ") && a.essenceFor(r):
	case strings.Contains(name, "Essence of "):
		r.Does = "Makes an item rarer with one stat you know beforehand. Read it for the stat."
		r.Use = "Use it on a good base when it gives a stat your guide wants."
	case strings.HasSuffix(name, "Rune") || strings.Contains(name, " Rune "):
		r.Does = "Goes in a rune socket of a weapon or armour. Once in, you can only replace it."
		r.Use = "The Gear tab lists the best runes for your free sockets."
	case strings.Contains(name, "Shard"):
		r.Does = "Part of an orb. A full stack turns into one by itself."
	case strings.HasPrefix(name, "Liquid ") || strings.Contains(name, " Liquid "):
		r.Does = "Three of these give an amulet a notable passive. They can also craft jewels."
		r.Use = "The Gear tab can find the best notable for your build."
	default:
		if r.Worth == "" {
			return unknownThing(name)
		}
	}
	a.orb = r
	return nil
}

// goodOnMine names the pieces you wear that an orb would help, as the crafting steps see it.
func (a *App) goodOnMine(orb string) string {
	var on []string
	i := a.stageIndex()
	for _, slot := range slices.Sorted(maps.Keys(a.S.Worn)) {
		it, hit := a.S.Worn[slot], false
		if locked.MatchString(strings.ReplaceAll(it.Raw, "\r", "")) || it.Raw == "" || strings.Contains(slot, "set 2") {
			continue
		}
		if orb == "Artificer's Orb" {
			hit = it.Rarity != "Unique" && takesRunes(it) && socketsOn(it.Raw) == 0
		} else if i >= 0 {
			if r, err := judge(it, a.S.Build, i, a.S.Worn, a.level()); err == nil {
				a.plan(r, i)
				hit = r.Craft != nil && r.Craft.Go && (strings.HasPrefix(r.Craft.Do, orb) || strings.Contains(r.Craft.Why, "use a "+orb))
			}
		}
		if hit {
			on = append(on, it.Name)
		}
	}
	if len(on) == 0 {
		return ""
	}
	more := ""
	if len(on) > 3 {
		more = fmt.Sprintf(" and %d more", len(on)-3)
		on = on[:3]
	}
	return "Use it on what you wear: " + strings.Join(on, "; ") + more + "."
}

// essenceFor reads which stat an essence gives, and picks the piece you wear that gains the most from it.
func (a *App) essenceFor(r *OrbReport) bool {
	at := slices.IndexFunc(craftData.essences, func(e craftEssence) bool { return e.name == r.Name })
	i := a.stageIndex()
	if at < 0 || i < 0 {
		return false
	}
	e, family := craftData.essences[at], strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(r.Name, "Lesser "), "Greater "), "Perfect ")
	on := magic // the three usual sizes. The others replace a stat of a rare item
	if strings.HasPrefix(r.Name, "Perfect ") || !slices.ContainsFunc(craftData.essences, func(x craftEssence) bool { return x.name == "Greater "+family }) {
		on = rareItem
	}
	c := bench{a.S.Build, i, a.S.Worn, a.level(), newProfile(a.S.Build, i, a.S.Worn, a.level()), nil}
	share := progress(c.b.Stages[i], c.level)
	worth := func(text string) int {
		return map[string]int{"good": 2, "some": 1}[c.p.readLine(rollRange.ReplaceAllString(text, "$2"), share).Level]
	}
	say := func(text string) string { return rollRange.ReplaceAllString(text, "$1-$2") }
	best, most, gives, wanted := 0, -1, "", 0
	for _, slot := range slices.Sorted(maps.Keys(a.S.Worn)) {
		it := a.S.Worn[slot]
		text := e.lines[essenceKind(it)]
		w := worth(text)
		if text == "" || w == 0 || strings.Contains(slot, "set 2") {
			continue
		}
		wanted, gives = max(wanted, w), text
		key, _ := template(rollRange.ReplaceAllString(text, "$2"))
		has := slices.ContainsFunc(it.Mods, func(m string) bool { k, _ := template(m); return k == key })
		if it.Rarity != on || has || locked.MatchString(strings.ReplaceAll(it.Raw, "\r", "")) {
			continue
		}
		score := 0
		if j, err := judge(it, c.b, i, a.S.Worn, c.level); err == nil {
			score = j.Score
		}
		if w > best || w == best && score > most { // the piece you'll wear the longest
			best, most, r.For, r.Why = w, score, it.Name, "It adds "+say(text)+"."
		}
	}
	r.Does = "Turns a magic item rare and adds a stat you know beforehand."
	if on == rareItem {
		r.Does = "Takes one random stat off a rare item and adds one you know beforehand."
	}
	switch {
	case best > 0:
		r.Right, r.Use = "yes", "It keeps the stats the item has."
		if on == rareItem {
			r.Use = "It can take a good stat away, so use it on an item with a bad one."
		}
	case wanted > 0:
		r.Use = fmt.Sprintf("Keep it for a %s item you'll wear. It would add %s.", strings.ToLower(on), say(gives))
	default:
		for _, k := range slices.Sorted(maps.Keys(e.lines)) {
			gives = e.lines[k]
			break
		}
		r.Use = "Your build has no use for it now: " + say(gives) + ", and only on " + kindsOf(e.lines) + ". Sell it, or leave it in your stash."
	}
	return true
}

// essenceKind is the essences' own name for an item's kind.
func essenceKind(it Item) string {
	kind := bases[plainBase(it.Base)].Kind
	switch kind {
	case "Quarterstaff":
		return "Warstaff"
	case "Trap":
		return "Trap Tool"
	}
	return kind
}

// kindsOf puts the kinds of gear an essence works on in a few words.
func kindsOf(lines map[string]string) string {
	l := slices.Sorted(maps.Keys(lines))
	if len(l) > 3 {
		if _, ok := lines["Spear"]; ok {
			return "weapons you hit with"
		}
		return "some kinds of gear"
	}
	return strings.ToLower(strings.Join(l, ", "))
}

// takesRunes says whether an item can have rune sockets: weapons and armour, but no jewellery, belts or flasks.
func takesRunes(it Item) bool {
	switch slug := itemClasses[it.Class]; slug {
	case "", "ring", "amulet", "belt", "lifeflask", "manaflask", "utilityflask", "quiver", "sceptre", "trap":
		return false
	}
	return true
}

// judge says whether the orb works on the item, and whether it's a good idea.
func (r *OrbReport) judge(o *orb, item *ItemReport) {
	it := item.Item
	r.For = it.Name
	c := item.Craft
	switch {
	case locked.MatchString(strings.ReplaceAll(it.Raw, "\r", "")):
		r.Right, r.Why = "no", "That item is corrupted or mirrored, so no orb works on it."
	case !contains(o.on, it.Rarity):
		r.Right, r.Why = "no", fmt.Sprintf("It doesn't work on a %s item.", strings.ToLower(it.Rarity))
	case c == nil:
	case strings.Contains(c.Do, o.name) && c.Go:
		r.Right, r.Why = "yes", c.Why
	case o.name == "Exalted Orb" && strings.HasPrefix(c.Do, "It's f"):
		r.Right, r.Why = "no", "The item is full, so there's no room for another stat."
	case o.name == "Orb of Augmentation" && strings.Contains(c.Do, "Regal"):
		r.Right, r.Why = "no", "The item already has both its stats."
	case c.Go:
		r.Right, r.Why = "no", "Better now: "+c.Do+". "+c.Why
	default:
		r.Right, r.Why = "no", c.Do+". "+c.Why
	}
}
