package main

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TabletReport says what a tablet does for a map and which of its lines are worth something. The modifiers and their
// highest rolls are those of 1.0. How much each is worth is this app's judgement.
type TabletReport struct {
	Name, Rarity    string
	Uses            int // -1 when the tablet doesn't show it
	Verdict, Reason string
	What, Next      string // what the tablet adds, and what to do with it
	Lines           []Line // best first. Here bad means more dangerous
}

const greatTablet, goodTablet, plainTablet = "Great tablet", "Good tablet", "Filler"

// tabletKinds says what each kind of tablet adds to a map, and which lines go well with it.
var tabletKinds = []struct{ word, what, with string }{
	{"Breach", "Adds a Breach: many monsters in a short time.", "Pack size, more rare monsters and more Magic Monsters pay off most in it."},
	{"Expedition", "Adds an Expedition: you place explosives and fight what they dig up.", "Extra Remnants, Logbooks and Runic Monsters are its best lines."},
	{"Delirium", "Adds a Mirror of Delirium: fog with harder monsters and extra rewards.", "Splinters and slower fog are its best lines."},
	{"Ritual", "Adds Ritual Altars: you fight for Tribute and buy rewards with it.", "More Tribute, cheaper rerolls and more Omens are its best lines."},
	{"Abyss", "Adds Abysses: cracks full of monsters, and bones to craft with.", "Additional Abysses and Abyssal Depths are its best lines."},
	{"Temple", "Adds Vaal Beacons, which open rooms in Atziri's Temple.", "It's for players who run the temple."},
	{"Overseer", "Makes the map's boss stronger, with better drops.", "More items and Waystones from the boss are its best lines."},
	{"Irradiated", "Makes the map's monsters one level higher, so better items can drop.", "Any line for more monsters or loot goes well with it."},
}

// tabletRule judges one kind of line. top is its highest normal roll, or 0 when the number doesn't matter.
type tabletRule struct {
	re     *regexp.Regexp // reads the line in lower case
	worth  float64        // 3 for the best, 1 for a small bonus
	top    float64
	danger bool // it also makes the map harder
	why    string
}

var tabletRules = func() (out []tabletRule) {
	r := func(re string, worth, top float64, danger bool, why string) {
		out = append(out, tabletRule{regexp.MustCompile(re), worth, top, danger, why})
	}
	// Lines only one kind of tablet has come first, because the general ones below would match some of them too.
	r(`hiveblood|wombgifts? found`, 2, 60, false, "More of what Breaches are run for.")
	r(`wombgifts have`, 1.5, 30, false, "Better Wombgifts.")
	r(`rare breach monsters`, 1, 20, true, "Tougher rare monsters in the Breach, with better drops.")
	r(`breaches .*pack size`, 2, 15, false, "More monsters in every Breach.")
	r(`vruun`, 2, 50, true, "A better chance to meet the Breach boss.")
	r(`unstable breaches .*rare monster`, 1.5, 0, true, "More rare monsters when you close the Breach.")
	r(`breach`, 1, 0, false, "Makes the Breach better.")
	r(`logbooks?`, 3, 25, false, "Logbooks are the main reward of Expeditions.")
	r(`additional verisium remnant`, 2.5, 40, false, "One more Remnant to dig up.")
	r(`verisium sent`, 1, 0, true, "One more guard to fight for Verisium.")
	r(`verisium`, 2, 25, false, "More Verisium to craft with.")
	r(`duplicate runic`, 2, 40, true, "Twice the Runic Monsters, and twice their drops.")
	r(`runic monster|remnants? .*runic|runic modifier`, 1.5, 0, true, "More or better Runic Monsters. They hit hard.")
	r(`explosive`, 1, 10, false, "Your explosives reach more.")
	r(`expedition .*rarity`, 1.5, 25, true, "More magic and rare monsters in the Expedition.")
	r(`encased in ice`, 1.5, 0, true, "An extra boss with its own drops.")
	r(`expedition|vaal relic`, 1, 0, false, "Makes the Expedition better.")
	r(`simulacrum`, 3, 30, false, "Splinters are the main reward of Delirium.")
	r(`fog .*(dissipates|lasts)|mirror timer`, 2, 0, false, "The fog stays longer, so you kill more in it.")
	r(`increased deliriousness`, 1, 30, true, "Harder monsters with better rewards.")
	r(`delirium .*pack size`, 2, 30, true, "More monsters in the fog.")
	r(`delirium .*unique boss`, 1.5, 30, true, "A better chance for a Delirium boss.")
	r(`fracturing mirrors|mirror shards`, 1.5, 0, false, "More chances for rewards in the fog.")
	r(`deliri`, 1, 0, false, "Makes the fog better.")
	r(`chance to be omens`, 3, 70, false, "Omens are the best things a Ritual sells.")
	r(`sacrificed .*tribute`, 2.5, 30, false, "More Tribute to spend.")
	r(`reroll`, 2, 0, false, "More tries at good Favours.")
	r(`defer`, 1.5, 0, false, "Saving a reward for later costs less, or it comes back sooner.")
	r(`revived monsters`, 1.5, 0, true, "Better monsters come back, so there is more Tribute and more danger.")
	r(`ritual|tribute|favour`, 1, 0, false, "Makes the Ritual better.")
	r(`four additional abysses`, 3, 40, true, "A chance for a map full of Abysses.")
	r(`abyssal depths`, 2.5, 20, true, "A better chance for the Depths, where the best Abyss rewards are.")
	r(`desecrated currency`, 2.5, 30, false, "More bones to craft with or sell.")
	r(`additional abyss`, 2, 0, false, "One more Abyss.")
	r(`rare monsters .*abyss`, 1.5, 0, true, "More rare monsters from each Abyss.")
	r(`abyss`, 1.5, 0, true, "More or tougher Abyss monsters, with more rewards.")
	r(`vaal beacon|crystal`, 1.5, 0, true, "Makes the temple part better.")
	r(`items dropped by map bosses`, 2.5, 0, false, "Better drops from the boss.")
	r(`waystones dropped by map bosses|map boss .*waystone`, 2.5, 30, false, "Helps you keep a stock of high Waystones.")
	r(`map bosses .*experience`, 1.5, 80, false, "Helps you level.")
	r(`map boss`, 1.5, 0, true, "Adds to the boss fight.")
	r(`quantity of waystones`, 3, 40, false, "Helps you keep a stock of high Waystones.")
	r(`quantity of items`, 3, 0, false, "More of everything drops.")
	r(`rarity of items`, 2, 12, false, "Better items drop.")
	r(`rare monsters? in|number of rare monsters|increased rare monsters`, 3, 35, true, "Rare monsters drop the most, and hit the hardest.")
	r(`unique monsters? .*modifier|bosses have .*modifier`, 1.5, 0, true, "A harder boss with better drops.")
	r(`magic monsters`, 2, 40, false, "More magic monsters means more loot for little extra danger.")
	r(`monster rarity`, 2, 20, true, "More magic and rare monsters.")
	r(`pack size`, 2.5, 7, false, "More monsters means more of everything.")
	r(`monster effectiveness|monsters .*effectiveness`, 1.5, 15, true, "Tougher monsters that drop more.")
	r(`gold found`, 1, 35, false, "More gold for respecs, the gambler and the Currency Exchange.")
	r(`experience`, 1.5, 18, false, "Helps you level.")
	r(`rare chests?`, 1.5, 0, false, "Extra loot with no extra fight.")
	r(`essence`, 1.5, 0, false, "Essences to craft with or sell.")
	r(`strongbox`, 1.5, 0, false, "Extra loot, with an ambush when you open it.")
	r(`shrine`, 1, 0, false, "A short boost while you clear the map.")
	r(`azmeri|spirit`, 1.5, 0, true, "A spirit makes the monsters it touches stronger, and their drops better.")
	r(`rogue exile`, 1.5, 0, true, "An extra enemy that fights like a player, and drops gear.")
	r(`summoning circle`, 1.5, 0, true, "An extra boss that you call yourself.")
	r(`random modifier`, 1, 0, true, "One more modifier on the map, good or bad.")
	return
}()

var usesLeft = regexp.MustCompile(`(\d+) uses? remaining`)

func isTablet(text string) bool {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.HasPrefix(first, "Item Class: ") && strings.Contains(first, "Tablet")
}

// readTablet takes the facts off a copied tablet. Its modifiers go in mods. The advanced copy says how many it has.
func readTablet(text string) (r *TabletReport, mods []string, err error) {
	it, err := parseItem(text)
	if err != nil {
		return nil, nil, err
	}
	r = &TabletReport{Name: it.Name, Rarity: it.Rarity, Uses: -1}
	if m := usesLeft.FindStringSubmatch(text); m != nil {
		r.Uses, _ = strconv.Atoi(m[1])
	}
	for _, part := range strings.Split(strings.ReplaceAll(text, "\r", ""), "--------")[1:] {
		if strings.Contains(part, "Map Device") { // how to use it
			continue
		}
		for _, line := range strings.Split(part, "\n") {
			line = cleanMarkup(rolled.ReplaceAllString(strings.TrimSuffix(strings.TrimSpace(line), " — Unscalable Value"), "$1"))
			built := strings.HasSuffix(line, "(implicit)") // what every tablet of its kind does
			line = suffix.ReplaceAllString(line, "")
			if line == "" || built || usesLeft.MatchString(line) || strings.HasPrefix(line, "{") || mapLabel.MatchString(line) || mapStatus.MatchString(line) || strings.HasPrefix(line, "You cannot use this item") || strings.HasPrefix(line, "Adds ") || strings.HasPrefix(line, "Empowers the Map Boss") {
				continue
			}
			mods = append(mods, line)
		}
	}
	return r, mods, nil
}

func readTabletLine(line string) Line {
	t := strings.ToLower(line)
	for _, x := range tabletRules {
		if !x.re.MatchString(t) {
			continue
		}
		l := Line{Text: line, Why: x.why, Level: "some", credit: x.worth}
		if n, err := strconv.ParseFloat(number.FindString(t), 64); err == nil && x.top > 0 { // a low roll is worth less, but never nothing
			l.credit *= 0.6 + 0.4*min(n/x.top, 1)
		}
		if strings.Contains(t, "reduced quantity") || strings.Contains(t, "reduced rarity") {
			l.Level, l.credit, l.Why = "bad", 0, "Less loot. Look for a better line."
		} else if l.credit >= 1.9 {
			l.Level = "good"
		}
		if x.danger {
			l.Why += " Makes the map harder."
		}
		return l
	}
	return Line{Text: line, Why: "I don't know this one, so read it yourself.", Level: "unknown", credit: 1}
}

func judgeTablet(text string, weak bool) (*TabletReport, error) {
	r, mods, err := readTablet(text)
	if err != nil {
		return nil, err
	}
	total, harder := 0.0, 0
	for _, m := range mods {
		l := readTabletLine(m)
		r.Lines = append(r.Lines, l)
		total += l.credit
		if strings.HasSuffix(l.Why, "Makes the map harder.") {
			harder++
		}
	}
	sort.SliceStable(r.Lines, func(i, j int) bool { return r.Lines[i].credit > r.Lines[j].credit })
	with := ""
	for _, k := range tabletKinds {
		if strings.Contains(r.Name, k.word) {
			r.What, with = k.what, k.with
			break
		}
	}
	switch {
	case r.Rarity == "Unique":
		r.Verdict, r.Reason = "Special tablet", "A unique tablet has its own rules, so read it before you use it. Some work only once."
	case total >= 4.5:
		r.Verdict, r.Reason = greatTablet, "Its lines are among the best. Use it in your highest Waystones."
	case total >= 2.5:
		r.Verdict, r.Reason = goodTablet, "Worth using in your normal maps."
	default:
		r.Verdict, r.Reason = plainTablet, "It has little on it. Use it when you have nothing better."
	}
	if weak && harder > 0 && r.Verdict != plainTablet {
		r.Reason += " It also makes the map harder, and your saved resistances are low, so fix those first."
	}
	switch {
	case r.Rarity == "Normal":
		r.Next = "Use an Orb of Transmutation on it, then an Orb of Augmentation. Each adds one line."
	case r.Rarity == "Magic" && len(mods) == 1:
		r.Next = "An Orb of Augmentation adds a second line."
	case r.Rarity == "Magic" && total >= 4.5:
		r.Next = "Worth a Regal Orb for a third line, if your Atlas tree has a passive that allows rare tablets."
	default:
		r.Next = with
	}
	return r, nil
}

func (a *App) checkTablet(text string) error {
	weak := false
	for n, v := range a.mapResists() {
		weak = weak || n != "Chaos" && v < 60
	}
	r, err := judgeTablet(text, weak)
	if err != nil {
		return err
	}
	a.tablet = r
	a.alert("equip", r.Verdict, r.Reason, true)
	return nil
}
