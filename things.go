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

// This file answers for everything you can point at that isn't gear, a gem or a common orb: omens, catalysts, bones,
// trial keys, relics, boss keys and the rest. What each does was checked against public 1.0 sources.

// thing is one item, or a family of them when the name is a pattern.
type thing struct {
	name      *regexp.Regexp
	does, use string
}

const craftOnly = "Switch it on right before you use that orb. If you don't craft, sell it."

func omen(name, does string) thing {
	return thing{regexp.MustCompile("^Omen of " + name + "$"), does, craftOnly}
}

func named(name, does, use string) thing {
	return thing{regexp.MustCompile("^(?:" + name + ")$"), does, use}
}

// things goes from the exact to the general, because the first that fits is used.
var things = []thing{
	named("Omen of Refreshment", "Fills your flasks and charms when your life gets low.", "Keep it in your bag, switched on. It works by itself, once."),
	named("Omen of Resurgence", "Fills your life, mana and energy shield when your life gets low.", "Keep it in your bag, switched on. It works by itself, once, and can save you in a boss fight."),
	named("Omen of Amelioration", "Saves most of the experience you'd lose when you die.", "Keep it in your bag, switched on, once you play maps. Dying costs the most then."),
	named("Omen of Answered Prayers", "Makes the next shrine you use give a second effect.", "Switch it on and use a shrine."),
	named("Omen of Secret Compartments", "Lets you open the next strongbox a second time.", "Save it for a rare strongbox."),
	named("Omen of the Hunt", "Lets out every spirit from the next possessed monster you kill.", "Harder fight, more loot. Leave it off when you're close to dying as it is."),
	named("Omen of Reinforcements", "The next rogue exile you meet brings a friend.", "Harder fight, more loot."),
	named("Omen of Gambling", "Your next gamble has a one in two chance to cost no gold, and then the omen stays.", "Use it on the most expensive thing you gamble for."),
	named("Omen of Bartering", "The shop gets the price of the next item you sell wrong.", "Sell your most expensive item with it."),
	omen("Whittling", "Your next Chaos Orb takes off the lowest stat instead of a random one."),
	omen("(?:Sinistral|Dextral) Erasure", "Your next Chaos Orb takes off only a prefix (Sinistral) or only a suffix (Dextral)."),
	omen("(?:Sinistral|Dextral) Alchemy", "Your next Orb of Alchemy gives as many prefixes (Sinistral) or suffixes (Dextral) as it can."),
	omen("(?:Sinistral|Dextral) Coronation", "Your next Regal Orb adds only a prefix (Sinistral) or only a suffix (Dextral)."),
	omen("Homogenising Coronation", "Your next Regal Orb adds a stat of the same type as one the item has."),
	omen("Greater Exaltation", "Your next Exalted Orb adds two stats."),
	omen("(?:Sinistral|Dextral) Exaltation", "Your next Exalted Orb adds only a prefix (Sinistral) or only a suffix (Dextral)."),
	omen("Homogenising Exaltation", "Your next Exalted Orb adds a stat of the same type as one the item has."),
	omen("Catalysing Exaltation", "Your next Exalted Orb uses up the item's catalyst quality for a better chance at that type of stat."),
	omen("Greater Annulment", "Your next Orb of Annulment takes off two stats."),
	omen("(?:Sinistral|Dextral) Annulment", "Your next Orb of Annulment takes off only a prefix (Sinistral) or only a suffix (Dextral)."),
	omen("Light", "Your next Orb of Annulment takes off only a stat from a bone."),
	omen("Corruption", "Your next Vaal Orb always changes something."),
	omen("the Blessed", "Your next Divine Orb rolls only the numbers of the base's own stats."),
	omen("Sanctification", "Your next Divine Orb makes a rare item sanctified. That locks it for good."),
	omen("Chance", "Your next Orb of Chance won't destroy the item."),
	omen("the Ancients", "Your next Orb of Chance gives a random unique of the same class."),
	omen("Chaotic .+", "Your next Chaos Orb rolls a whole waystone again, without one kind of bonus."),
	omen("(?:Sinistral|Dextral) Crystallisation", "Your next Perfect or corrupted Essence takes off only a prefix (Sinistral) or only a suffix (Dextral)."),
	omen("Abyssal Echoes", "Lets you roll the choices again once, the next time you reveal a stat at the Well of Souls."),
	omen("(?:the Sovereign|the Liege|the Blackblooded)", "Your next bone on a weapon or jewellery gives a stat of one certain Abyss lord."),
	omen("(?:Sinistral|Dextral) Necromancy", "Your next bone adds only a prefix (Sinistral) or only a suffix (Dextral)."),
	omen("Putrefaction", "Your next bone replaces every stat and corrupts the item."),
	named("(?:Aldur|Medved|Vorana|Uhtred|Olroth)'s Saga", "Makes your next Expedition Logbook better, or adds the person it's named after.", "Switch it on before you use a logbook. If you don't run those, sell it."),

	named(`(?:Gnawed|Preserved|Ancient) Jawbone`, "Adds a hidden stat to a rare weapon or quiver. You pick it from three at the Well of Souls.", bones),
	named(`(?:Gnawed|Preserved|Ancient) Rib`, "Adds a hidden stat to a rare piece of armour. You pick it from three at the Well of Souls.", bones),
	named(`(?:Gnawed|Preserved|Ancient|Altered) Collarbone`, "Adds a hidden stat to a rare amulet, ring or belt. You pick it from three at the Well of Souls.", bones),
	named(`(?:Gnawed|Preserved|Ancient) Cranium`, "Adds a hidden stat to a rare jewel. You pick it from three at the Well of Souls.", bones),
	named(`(?:Gnawed|Preserved|Ancient) Vertebrae`, "Adds a hidden stat to a waystone.", bones),

	named("Orb of Extraction", "Destroys an item and gives back the runes in it.", "Use it on old gear that holds a rune you want."),
	named("Architect's Orb", "Changes a corrupted item again, or destroys it.", "Never on what you wear. Sell it."),
	named("Crystallised Corruption", "Changes a corrupted skill gem again, or destroys it.", "Never on a gem you use. Sell it."),
	named("Core Destabiliser", "Changes a soul core, or destroys it.", "Use it on a spare, or sell it."),
	named("Ancient Infuser", "Changes a tablet at random and corrupts it.", "Use it on a tablet you'd run anyway, or sell it."),
	named("Vaal Cultivation Orb", "Rolls some stats of a unique again.", "It can take the stat you wear it for. Sell it if you aren't sure."),
	named("Vaal Siphoner", "Lets a corrupted rare ring, amulet or belt grow: after enough kills it gives up one stat and the others get better.", "For endgame jewellery. Sell it if you don't craft."),
	named(".+'s Orb of Sacrifice", "Makes the bonus of a corrupted item stronger and takes one stat off.", "For finished corrupted items. Sell it if you don't craft."),
	named("Vaal .+ Infuser", "Raises quality past its normal limit, and may corrupt the item.", "Only on something finished. Sell it if you don't craft."),
	named("Cryptic Key", "Lets you open a strongbox one more time.", "Save it for a rare strongbox."),
	named("Sanguar .+|Crimson Iron|Scarlet Hide|Vermilion Gold", "Puts a forgemark on one stat of an item.", "For gear you'll keep in endgame. Sell it if you don't craft."),

	named("Exceptional Verisium", "Metal for the strongest upgrades at the Verisium Anvil.", "Rare. Save it for a unique you keep, or sell it."),
	named("Verisium", "Metal for the Verisium Anvil, where you improve a piece of armour or a low level unique.", "Keep it. The anvil is in Kingsmarch, from Act 4."),
	named("Liquid Verisium", "Starts a fight with a rune reward.", "Use it when you're at full life and flasks."),
	named(".+ Alloy", "Swaps one stat of an item for a certain crafted one. Read it for the stat.", "Use it on an item with a bad stat when you want the new one. Otherwise sell it."),
	named("Thaumaturgic Flux|Perfect Flux", "Raises a Kalguuran skill gem to the level it names.", "Only for those gems. Otherwise sell it."),
	named(".+ Flux", "Material for improving gear with runes. Read it for what it does.", "Sell it if you don't craft."),
	named(".+'s Crest of .+", "One of the parts for improving a unique at the Verisium Anvil.", "Keep one of each if you use uniques. Otherwise sell it."),
	named(".+ Ore", "Metal from Expeditions, for the smiths of Kingsmarch.", "Keep it until you're past Act 4, or sell it."),
	named("Exotic Coinage|.+ Artifact", "Pays the Expedition people: Dannig, Rog, Tujen and Gwennen.", "Keep it for them, or sell it."),
	named("Shattered Triskelion", "Dannig's people can put it back together. Whole, it's a boss key.", "Take it to Kingsmarch, or sell it."),

	named("Rogue's Marker", "Money for rogues. It isn't gear.", "Keep it."),
	named("Breach Splinter", "Part of a key to a big Breach. 300 of them make one.", splinter),
	named("Simulacrum Splinter", "Part of a Simulacrum. 300 of them make one.", splinter),
	named(".+ Splinter", "Part of something bigger. 300 of them make one.", splinter),
	named("Gold", "What shops, gambling and refunding passives cost.", "Pick up all of it."),

	named("Simulacrum", "Opens the Simulacrum: waves of Delirium monsters, one after the other.", "It's hard, so go with finished gear. Otherwise sell it."),
	named("Sacred Bloom", "Adds the Wildwood to a map and the maps next to it.", "Use it on a map you can clear with ease."),
	named("(?:Ancient|Faded|Weathered) Crisis Fragment", "One of three keys to the Arbiter of Ash. You need the Ancient, Faded and Weathered one.", bossKey),
	named("Origin (?:Spark|Cradle)", "Half of the Origin Core, the key to the Arbiter of Divinity. You need a Spark and a Cradle.", bossKey),
	named("Origin Core", "The key to the Arbiter of Divinity.", bossKey),
	named("(?:Primary|Secondary|Tertiary) Calamity Fragment|Call of the Shadows|Sevira's .+ Signet", "A key to one of the last bosses.", bossKey),
	named("Breachlord Sac", "The key to Xesht. Give it to the Dreamer at the Monastery of the Keepers.", bossKey),
	named("Raven's Reflection", "The key to the Raven Trickster. Take it to the mirror in the Withered Willow.", bossKey),
	named("Head of the King|An Audience with the King", "A key to a Ritual boss. The King in the Mists in maps leads there.", bossKey),
	named("The Triskelion Reforged", "The key to the Aberration. Makoru takes you there from Kingsmarch.", bossKey),
	named("Kulemak's Invitation", "The key to the Vessel of Kulemak, at the Well of Souls.", bossKey),
	named("Idol of Estazunti", "A key to a hidden boss vault on the Atlas.", bossKey),
	named("(?:Cowardly|Deadly|Victorious) Fate", "One of three keys to the Trialmaster. You need the Cowardly, Deadly and Victorious one.", "Keep all three. He guards ascendancy points 7 and 8 in the Trial of Chaos."),
	named(".*Reliquary Key(?:: .+)?", "Opens a vault with one unique in it.", "Always worth something. Open it, or sell it."),
}

const (
	bones    = "Gnawed ones are for items up to level 64. You need the Well of Souls from Act 2 first. If you don't craft, sell it."
	splinter = "Keep them together in your stash, or sell them as a stack."
	bossKey  = "Don't throw it away. If you don't fight that boss, sell it."
)

// catalysts maps each family to the stats it makes stronger.
var catalysts = map[string]struct {
	kind string
	re   *regexp.Regexp
}{
	"Flesh": {"life", regexp.MustCompile(`(?i)\blife\b`)}, "Neural": {"mana", regexp.MustCompile(`(?i)\bmana\b`)},
	"Carapace":    {"armour, evasion and energy shield", regexp.MustCompile(`(?i)armour|evasion|energy shield`)},
	"Uul-Netol's": {"physical", regexp.MustCompile(`(?i)physical`)}, "Xoph's": {"fire", regexp.MustCompile(`(?i)\bfire\b`)},
	"Tul's": {"cold", regexp.MustCompile(`(?i)\bcold\b`)}, "Esh's": {"lightning", regexp.MustCompile(`(?i)lightning`)},
	"Chayula's": {"chaos", regexp.MustCompile(`(?i)chaos`)}, "Reaver": {"attack", regexp.MustCompile(`(?i)attack|accuracy`)},
	"Sibilant": {"spell", regexp.MustCompile(`(?i)spell|cast speed`)}, "Skittering": {"speed", regexp.MustCompile(`(?i)\bspeed\b`)},
	"Adaptive": {"attribute", regexp.MustCompile(`(?i)strength|dexterity|intelligence|attributes`)}, "Necrotic": {"minion", regexp.MustCompile(`(?i)minion`)},
}

// catalyst finds the ring or amulet you wear that gains the most from one.
func (a *App) catalyst(r *OrbReport) bool {
	family, ok := strings.CutSuffix(r.Name, " Catalyst")
	family, jewel := strings.CutPrefix(family, "Refined ")
	c, known := catalysts[family]
	if !ok || !known {
		return false
	}
	on := "a ring or amulet"
	if jewel {
		on = "a jewel"
	}
	r.Does = fmt.Sprintf("Raises the quality of %s, which makes its %s stats stronger. It replaces any other type of quality.", on, c.kind)
	r.Use = "Use it on something you'll wear for a while."
	if jewel {
		return true
	}
	most := 0
	for _, slot := range slices.Sorted(maps.Keys(a.S.Worn)) {
		it, n := a.S.Worn[slot], 0
		if s := itemClasses[it.Class]; s != "ring" && s != "amulet" || locked.MatchString(strings.ReplaceAll(it.Raw, "\r", "")) {
			continue
		}
		for _, m := range it.Mods {
			n += btoi(c.re.MatchString(m))
		}
		if n > most {
			most, r.Mine = n, fmt.Sprintf("Of what you wear, it helps %s the most: %s.", it.Name, plural(n, "stat gets stronger", "stats get stronger"))
		}
	}
	if most == 0 {
		r.Use = "Nothing you wear gains from it now. Keep it, or sell it."
	}
	return true
}

var (
	areaLevel  = regexp.MustCompile(`(?m)^(?:Area|Item) Level: (\d+)`)
	relicGood  = regexp.MustCompile(`(?i)honour|damage taken|defences|movement speed|sacred water|merchant|boon|affliction|key`)
	relicBest  = regexp.MustCompile(`(?i)honour resistance|maximum honour|restore.*honour|honour restored`)
	augments   = regexp.MustCompile(`Augment|Rune|Soul Core|Socketable|Idol`) // they go in the sockets of gear
	itemHeader = regexp.MustCompile(`^Item Class: (.+)`)
)

// checkThing answers for the kinds of items that aren't gear. False means it's for the other checks.
func (a *App) checkThing(text string) bool {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "’", "'")), "\n")
	if len(lines) < 3 || len(text) > 20000 {
		return false
	}
	m := itemHeader.FindStringSubmatch(strings.TrimSpace(lines[0]))
	if m == nil || !strings.HasPrefix(lines[1], "Rarity: ") || strings.HasPrefix(lines[2], "--") {
		return false
	}
	class, name := strings.TrimSpace(m[1]), strings.TrimSpace(lines[2])
	if _, gear := itemClasses[class]; gear || class == "Jewels" || augments.MatchString(class) {
		return false
	}
	r := &OrbReport{Name: name, Count: 1}
	if s := stackSize.FindStringSubmatch(strings.Join(lines, "\n")); s != nil {
		r.Count, _ = strconv.Atoi(strings.NewReplacer(",", "", ".", "").Replace(s[1]))
	}
	level := 0
	if l := areaLevel.FindStringSubmatch(strings.Join(lines, "\n")); l != nil {
		level, _ = strconv.Atoi(l[1])
	}
	r.Worth = a.worthOf(name, r.Count)
	switch {
	case strings.Contains(name, "Barya"):
		a.trialKey(r, level, "the Trial of the Sekhemas", "It's on the Desert Map of Act 2.")
	case strings.Contains(name, "Ultimatum"):
		a.trialKey(r, level, "the Trial of Chaos", "It's in the Temple of Chaos, off the Chimeral Wetlands in Act 3.")
	case strings.Contains(class, "Relic"):
		relic(r, lines[3:])
	case strings.Contains(name, "Logbook"):
		r.Does = "Opens a big Expedition with more explosives and hidden places."
		r.Use = "Take it to Dannig once you play maps. If you don't, sell it, because players pay well for them."
	case a.catalyst(r), r.look():
	case strings.Contains(class, "Hideout"), strings.Contains(class, "Cosmetic"):
		r.Does = "Decoration. It does nothing for your character."
	case strings.Contains(class, "Key"), strings.Contains(class, "Fragment"):
		r.Does, r.Use = "Opens a boss fight or a vault. Read it for which one.", bossKey
	case strings.HasPrefix(class, "Omen"):
		r.Does, r.Use = "Changes what happens the next time you do what it names.", craftOnly
	default:
		return false
	}
	a.orb = r
	return true
}

// look fills in what is known about something by its name.
func (r *OrbReport) look() bool {
	for _, t := range things {
		if t.name.MatchString(r.Name) {
			r.Does, r.Use = t.does, t.use
			return true
		}
	}
	return false
}

// trialKey says which ascendancy points a trial key is for, and whether you're ready.
func (a *App) trialKey(r *OrbReport, level int, trial, where string) {
	r.Does = "The key to " + trial + ", where you win ascendancy points. " + where
	mine := a.level()
	l := a.trials()
	i := slices.IndexFunc(l, func(t trialView) bool { return !t.Done })
	switch {
	case i < 0:
		r.Use = "You have all eight points, so run it for the loot, or sell it."
	case mine > 0 && level > mine+2:
		r.Use = fmt.Sprintf("Keep it. It's level %d and you're %d, so gain a few levels first.", level, mine)
	case i < 2:
		r.Use = "Keep it, and use it soon. Your next ones are p" + strings.TrimPrefix(l[i].Title, "P") + "."
	default:
		need := []int{60, 75}[i-2]
		r.Use = "Keep it. Your next ones are p" + strings.TrimPrefix(l[i].Title, "P") + "."
		if strings.Contains(r.Name, "Barya") && level > 0 && level < need {
			r.Use = fmt.Sprintf("This one is level %d. For your next ascendancy points you need level %d or more, so run it for the loot, or sell it.", level, need)
		}
	}
}

// relic says which lines of a relic are worth a place on the altar. Relics work only inside the Trial of the Sekhemas.
func relic(r *OrbReport, lines []string) {
	r.Does = "It works only inside the Trial of the Sekhemas. You put it on the altar at the start."
	best, good := []string{}, []string{}
	for _, l := range lines {
		l = suffix.ReplaceAllString(cleanMarkup(rolled.ReplaceAllString(strings.TrimSpace(l), "$1")), "")
		switch {
		case strings.HasPrefix(l, "Place ") || strings.HasPrefix(l, "{") || !number.MatchString(l) || property.MatchString(l):
		case relicBest.MatchString(l):
			best = append(best, l)
		case relicGood.MatchString(l):
			good = append(good, l)
		}
	}
	switch {
	case len(best) > 0:
		r.Use = "Keep it for the trial. The best part: " + strings.Join(best, ", ") + "."
	case len(good) > 0:
		r.Use = "Useful in the trial: " + strings.Join(good, ", ") + ". Ones with Honour are better."
	default:
		r.Use = "Put it on the altar while you have room there. Ones with Honour on them are better."
	}
}

// charmWhen says what sets off a charm and what it does. Charms work by themselves.
var charmWhen = map[string]string{
	"Stone Charm":      "It works by itself when you're stunned, and stops more stuns for a moment.",
	"Thawing Charm":    "It works by itself when you're frozen, and frees you.",
	"Staunching Charm": "It works by itself when you start to bleed, and stops it.",
	"Antidote Charm":   "It works by itself when you're poisoned, and stops it.",
	"Silver Charm":     "It works by itself when you're slowed, and lets you move at full speed.",
	"Dousing Charm":    "It works by itself when you burn, and puts the fire out.",
	"Grounding Charm":  "It works by itself when you're shocked, and stops it.",
	"Ruby Charm":       "It works by itself when fire hits you, and adds fire resistance for a moment.",
	"Sapphire Charm":   "It works by itself when cold hits you, and adds cold resistance for a moment.",
	"Topaz Charm":      "It works by itself when lightning hits you, and adds lightning resistance for a moment.",
	"Amethyst Charm":   "It works by itself when chaos hits you, and adds chaos resistance for a moment.",
	"Cleansing Charm":  "It works by itself when you're cursed, and lifts the curse.",
	"Golden Charm":     "It works by itself when you kill a rare or unique enemy, and helps you find better items.",
}

// notables reads what a jewel without numbers does, such as one that gives you a notable from the tree.
func notables(text string) (names, does []string) {
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		n, ok := strings.CutPrefix(suffix.ReplaceAllString(cleanMarkup(strings.TrimSpace(l)), ""), "Allocates ")
		if !ok {
			continue
		}
		names = append(names, n)
		for _, id := range slices.Sorted(maps.Keys(passives)) {
			if passives[id].Name == n {
				does = append(does, passives[id].Stats...)
				break
			}
		}
	}
	return
}

// unknownThing never says to throw something away, because it may be worth a lot.
func unknownThing(name string) error {
	return errors.New("I don't know " + name + " yet. Read what it says, and look up its price before you sell or use it")
}

// jewelRoom says whether you took a jewel socket on the passive tree.
func (a *App) jewelRoom() bool {
	for id := range a.alloc {
		if passives[id].Name == "Jewel Socket" {
			return true
		}
	}
	return false
}
