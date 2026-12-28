package main

import (
	"errors"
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
		if r.Right != "yes" {
			r.Mine = a.goodOnMine(o.name)
		}
	case strings.HasPrefix(name, "Omen of "):
		r.Does = "Changes what your next use of a certain orb does. Read it, and switch it on before you use the orb."
		r.Use = "Sell it if you don't craft."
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
			return errors.New("I don't have notes on " + name + ". Read what it says, and check its price before you use it")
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
	return "It fits what you wear: " + strings.Join(on, "; ") + more + "."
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
