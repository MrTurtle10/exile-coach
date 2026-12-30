package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// An item with an empty socket may lose to yours only because of a resistance. A cheap rune fixes that, so the
// calculator tries it with one.

var resistRunes = [3]string{"Desert Rune", "Glacial Rune", "Storm Rune"} // in the order of elements

type runeTier struct {
	name         string
	level, gives int
}

// runeTiers are the sizes of those runes: the level they ask for and the resistance they give in armour.
var runeTiers = []runeTier{{"Perfect ", 50, 22}, {"Greater ", 30, 18}, {"", 15, 14}, {"Lesser ", 0, 10}}

var hasRune = regexp.MustCompile(`\(rune\)`)

// freeSockets counts the empty ones. The game shows what each rune gives and not which socket it's in, so any rune
// means the app can't tell.
func freeSockets(it Item) int {
	raw := strings.ReplaceAll(it.Raw, "\r", "")
	if hasRune.MatchString(raw) || locked.MatchString(raw) {
		return 0
	}
	return socketsOn(raw)
}

// withRunes writes the item with resistance runes in its empty sockets, each for the element that is lowest by then.
// It gives "" when that can't help.
func withRunes(it Item, yours Item, after map[string]float64, aim float64, level int) (text string, runes []string) {
	free := freeSockets(it)
	switch itemClasses[it.Class] {
	case "helmet", "body-armour", "gloves", "boots", "shield", "buckler", "focus":
	default:
		return
	}
	if it.Rarity == "Unique" || free == 0 || socketsOn(strings.ReplaceAll(yours.Raw, "\r", "")) > len(hasRune.FindAllString(yours.Raw, -1)) { // yours may take the same rune
		return
	}
	tier := runeTiers[slices.IndexFunc(runeTiers, func(t runeTier) bool { return level >= t.level })]
	have, lines := [3]float64{after[elements[0]], after[elements[1]], after[elements[2]]}, []string{}
	for range min(free, 2) {
		k := slices.Index(have[:], slices.Min(have[:]))
		if have[k] >= aim {
			break
		}
		have[k] += float64(tier.gives)
		runes = append(runes, tier.name+resistRunes[k])
		lines = append(lines, fmt.Sprintf("+%d%% to %s Resistance (rune)", tier.gives, low[k]))
	}
	if len(runes) == 0 {
		return
	}
	return strings.TrimRight(strings.ReplaceAll(it.text(), "\r", ""), "\n") + "\n--------\n" + strings.Join(lines, "\n") + "\n", runes
}

// runeSays is what the card says when the runes turn the answer around.
func runeSays(runes []string, says string) string {
	what := "a " + runes[0] + " in its free socket"
	if len(runes) == 2 {
		what = "a " + runes[0] + " and a " + runes[1] + " in its free sockets"
		if runes[0] == runes[1] {
			what = "two " + runes[0] + "s in its free sockets"
		}
	}
	return "With " + what + " it would beat yours: " + says + "."
}
