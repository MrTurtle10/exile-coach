package main

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MapReport says whether a waystone is a good idea for this build. The modifier texts are the game's (1.0.1).
// How dangerous each one is for you is this app's judgement.
type MapReport struct {
	Name, Rarity string
	Tier         int
	MonsterLevel int
	Revives      int    // -1 when the waystone doesn't show it
	Verdict      string // Safe to run, Careful or Skip it
	Reason, Hint string
	Rewards      []MapReward
	Worst        []Line      // the one or two most dangerous modifiers
	Together     []clashView // lines that are worse together
	Lines        []Line      // every modifier, most dangerous first. Here bad means dangerous for you, and some a bit harder
}

// MapReward is one of the bonuses the waystone lists, such as Pack Size.
type MapReward struct{ Name, Value string }

// mapView is what a modifier's danger depends on.
type mapView struct {
	*profile
	ci     bool // immune to chaos damage and bleeding
	minion bool // most of the skills are minions
	resist map[string]int
}

// mapRule judges one kind of modifier. Danger is 3 for a real threat, 1 for a nuisance, 0 for nothing and -1 for a bonus.
type mapRule struct {
	re     *regexp.Regexp // reads the line in lower case
	find   string         // a piece of the text that finds it in the stash search. Empty for things nobody avoids
	sample string         // the line at its highest normal roll
	short  string         // said out loud
	say    func(v *mapView, n float64) (danger float64, why string)
}

const safeRun, careful, skipMap = "Safe to run", "Careful", "Skip it"

func always(d float64, why string) func(*mapView, float64) (float64, string) {
	return func(*mapView, float64) (float64, string) { return d, why }
}

// extra judges added elemental damage by its size and by your resistance to it.
func extra(kind string) func(*mapView, float64) (float64, string) {
	return func(v *mapView, n float64) (float64, string) {
		d := 1.0
		if n >= 20 {
			d = 2
		}
		have, known := v.resist[kind]
		switch {
		case !known:
			return d, "Monsters hit harder. Fine if your " + strings.ToLower(kind) + " resistance is 75%."
		case have >= 75:
			return 1, "Monsters hit harder, but your " + strings.ToLower(kind) + " resistance is good."
		}
		if have < 60 {
			d++
		}
		return d, fmt.Sprintf("Your saved gear gives about %d%% %s resistance, so this hurts. Aim for 75%%.", have, strings.ToLower(kind))
	}
}

// lowElement names the weakest of the three elements, if it's under 75%.
func (v *mapView) lowElement() (string, int) {
	name, low := "", 75
	for _, k := range []string{"Fire", "Cold", "Lightning"} {
		if r, ok := v.resist[k]; ok && r < low {
			name, low = strings.ToLower(k), r
		}
	}
	return name, low
}

// shred judges whatever cuts into your elemental resistances.
func shred(big float64, why string) func(*mapView, float64) (float64, string) {
	return func(v *mapView, n float64) (float64, string) {
		if name, low := v.lowElement(); name != "" {
			return 3, fmt.Sprintf("%s Your saved gear gives only about %d%% %s resistance.", why, low, name)
		}
		if n >= big {
			return 3, why
		}
		return 2, why
	}
}

func (v *mapView) elements() bool {
	return v.elemental || len(v.skills["fire"])+len(v.skills["cold"])+len(v.skills["lightning"]) > 0
}

func (v *mapView) mentions(word string) bool {
	return strings.Contains(v.text, word) || strings.Contains(v.wants, word)
}

// mapRules are tried in order, and the first match counts.
var mapRules = func() (out []mapRule) {
	r := func(re, find, sample, short string, say func(*mapView, float64) (float64, string)) {
		out = append(out, mapRule{regexp.MustCompile(re), find, sample, short, say})
	}
	// Monsters hit harder.
	r(`penetrates .*resist`, "penetrates", "Monster Damage Penetrates 16% Elemental Resistances", "monsters that cut through your resistances", shred(12, "Monsters ignore part of your fire, cold and lightning resistances."))
	r(`maximum (?:player )?resistances`, "maximum player res", "-10% maximum Player Resistances", "a lower limit on your resistances", shred(6, "Your resistances can't reach their usual limit, so elemental hits hurt a lot more."))
	r(`as extra chaos`, "extra chaos", "Monsters deal 24% of Damage as Extra Chaos", "extra chaos damage", func(v *mapView, n float64) (float64, string) {
		d := 1.0
		if n >= 15 {
			d = 2
		}
		if have, known := v.resist["Chaos"]; known && have < 0 {
			d++
		}
		switch {
		case v.ci:
			return 0, "Chaos Inoculation in your guide's tree makes you immune to chaos damage."
		case v.es:
			return min(d+1, 3), "Chaos hits take twice as much off your energy shield."
		}
		return d, "Most gear has little chaos resistance, so this gets through."
	})
	r(`as extra fire`, "extra fire", "Monsters deal 24% of Damage as Extra Fire", "extra fire damage", extra("Fire"))
	r(`as extra cold`, "extra cold", "Monsters deal 24% of Damage as Extra Cold", "extra cold damage", extra("Cold"))
	r(`as extra lightning`, "extra lightning", "Monsters deal 24% of Damage as Extra Lightning", "extra lightning damage", extra("Lightning"))
	r(`increased monster damage`, "increased monster damage", "24% increased Monster Damage", "harder hits", func(_ *mapView, n float64) (float64, string) {
		if n >= 15 {
			return 2, "Everything hits harder, and no resistance helps against that."
		}
		return 1, "Everything hits a little harder."
	})
	r(`critical hit chance`, "critical hit chance", "Monsters have 300% increased Critical Hit Chance", "sudden big hits", func(_ *mapView, n float64) (float64, string) {
		if n >= 200 {
			return 3, "Sudden big hits. This is how you die from full health."
		}
		return 2, "Now and then a hit lands much harder than the rest."
	})
	r(`monsters.*critical damage bonus`, "", "Monsters have +30% to Critical Damage Bonus", "bigger critical hits", always(1, "Their critical hits are bigger."))
	r(`attack, cast and movement speed`, "cast and movement speed", "Monsters have 15% increased Attack, Cast and Movement Speed", "faster monsters", always(2, "Monsters catch you sooner and hit more often."))
	r(`monster (?:movement|attack|cast) speed`, "", "23% increased Monster Movement Speed", "faster monsters", always(1, "Monsters are faster, so there's less time to get away."))
	r(`additional projectiles?`, "additional projectile", "Monsters fire 3 additional Projectiles", "more projectiles", always(2, "Ranged monsters fill the screen with shots. Don't stand close to them."))
	r(`monsters.*area of effect`, "", "Monsters have 50% increased Area of Effect", "wider attacks", always(1, "Their big attacks reach further, so dodge earlier."))
	r(`poison`, "poison on hit", "Monsters have 40% chance to Poison on Hit", "poison", func(v *mapView, n float64) (float64, string) {
		switch {
		case v.ci:
			return 0, "Poison deals chaos damage, and Chaos Inoculation in your guide's tree makes you immune to that."
		case v.es && n >= 27:
			return 3, "Poison goes past your energy shield and straight to your life."
		case v.es:
			return 2, "Poison goes past your energy shield and straight to your life."
		}
		return 1, "You keep losing life for a while after a hit."
	})
	r(`bleed`, "inflict bleeding", "Monsters have 25% chance to inflict Bleeding on Hit", "bleeding", func(v *mapView, _ float64) (float64, string) {
		switch {
		case v.ci:
			return 0, "Chaos Inoculation in your guide's tree makes you immune to bleeding."
		case v.es:
			return 2, "Bleeding goes past your energy shield and straight to your life."
		}
		return 1, "You keep losing life for a while after a hit."
	})
	r(`elemental ailment application`, "", "Monster have 130% increased Elemental Ailment Application", "more freezing and shocks", always(1, "You get chilled, frozen, shocked and set on fire more easily."))
	r(`stun buildup`, "", "Monsters have 110% increased Stun Buildup", "more stuns", func(v *mapView, _ float64) (float64, string) {
		if len(v.skills["melee"]) > 0 {
			return 2, "You get stunned more often, and you fight up close."
		}
		return 1, "You get stunned more often."
	})
	r(`break armour`, "", "Monsters Break Armour equal to 45% of Physical Damage dealt", "broken armour", func(v *mapView, _ float64) (float64, string) {
		if strings.Contains(v.armour, "Armour") {
			return 2, "Hits wear your armour down, and your build relies on it."
		}
		return 0, "Your build doesn't rely on armour."
	})
	r(`accuracy`, "", "Monsters have 50% increased Accuracy Rating", "fewer misses", func(v *mapView, _ float64) (float64, string) {
		if strings.Contains(v.armour, "Evasion") {
			return 2, "Your evasion makes monsters miss, and this makes them miss less."
		}
		return 0, "Only matters if you rely on evasion."
	})
	// You get weaker.
	r(`recovery rate of life|life and energy shield recovery`, "recovery rate of life", "Players have 40% less Recovery Rate of Life and Energy Shield", "slower healing", func(v *mapView, _ float64) (float64, string) {
		if v.es {
			return 3, "Your energy shield comes back slower, and that's what keeps you alive."
		}
		return 2, "Flasks and everything else heal you slower."
	})
	r(`temporal chains`, "temporal chains", "Players are periodically Cursed with Temporal Chains", "a curse that slows you", always(2, "A curse slows you down, so it's harder to get away."))
	r(`elemental weakness`, "elemental weakness", "Players are periodically Cursed with Elemental Weakness", "a curse on your resistances", shred(1e9, "A curse lowers your fire, cold and lightning resistances."))
	r(`enfeeble`, "", "Players are periodically Cursed with Enfeeble", "a curse on your damage", func(v *mapView, _ float64) (float64, string) {
		if v.minion {
			return 0, "The curse lowers your own damage, and your minions do most of yours."
		}
		return 1, "A curse makes you deal less damage."
	})
	r(`flask charges`, "", "Players gain 35% reduced Flask Charges", "fewer flask uses", func(v *mapView, _ float64) (float64, string) {
		if v.es || v.ci {
			return 1, "Your flasks fill slower."
		}
		return 2, "Your life flask fills slower, and you need it."
	})
	r(`cooldown recovery`, "", "Players have 30% less Cooldown Recovery Rate", "longer waits on skills", always(1, "Skills with a waiting time take longer to be ready."))
	r(`ignited ground|burning ground`, "", "Area has patches of Ignited Ground", "burning ground", func(v *mapView, _ float64) (float64, string) {
		if have, known := v.resist["Fire"]; known && have < 60 {
			return 2, fmt.Sprintf("Parts of the floor burn you, and your saved gear gives only about %d%% fire resistance.", have)
		}
		return 1, "Parts of the floor burn you. Keep moving."
	})
	r(`shocked ground`, "shocked ground", "Area has patches of Shocked Ground", "shocked ground", always(2, "You take more damage while you stand on these patches."))
	r(`chilled ground`, "", "Area has patches of Chilled Ground", "chilled ground", always(1, "Parts of the floor slow you down."))
	r(`mana siphoning`, "siphoning", "Area has patches of Mana Siphoning Ground", "ground that drains mana", func(v *mapView, _ float64) (float64, string) {
		if contains(v.keystones, "Blood Magic") {
			return 1, "Parts of the floor hurt you. You have no mana to lose."
		}
		return 2, "Parts of the floor hurt you and drain your mana. Don't fight on them."
	})
	r(`deal no damage`, "deal no damage", "Players and their Minions deal no Damage for 3 out of every 10 seconds", "times when you deal no damage", always(3, "You can't kill anything about a third of the time."))
	r(`movement and skill speed|movement speed .*skill|skill speed .*recent`, "skill speed", "Players have 3% less Movement and Skill Speed for each time they've used a Skill Recently", "slowing down as you use skills", always(3, "Every skill you use slows you down, so you end up stuck in a fight."))
	r(`grasping vine`, "", "Monsters inflict 1 Grasping Vine on Hit", "vines that hold you", always(2, "Vines hold you in place when you get hit. Dodge roll to break free."))
	r(`marked for death`, "marked for death", "Players are Marked for Death for 10 seconds after killing a Rare or Unique monster", "danger after big kills", always(2, "For 10 seconds after a big kill you're in more danger. Back off then."))
	r(`delirious`, "", "Players in Area are 30% Delirious", "delirium", func(_ *mapView, n float64) (float64, string) {
		if n >= 50 {
			return 3, "Monsters are much tougher, for better rewards. Not for a first try."
		}
		return 2, "Monsters are tougher, for better rewards."
	})
	// Monsters are tougher.
	r(`less effect of curses`, "", "50% less effect of Curses on Monsters", "weaker curses", func(v *mapView, _ float64) (float64, string) {
		if c := v.skills["curse"]; len(c) > 0 {
			return 2, "Weakens " + names(c) + "."
		}
		return 0, "Your build doesn't use curses."
	})
	r(`reduced extra damage from critical`, "", "Monsters take 30% reduced Extra Damage from Critical Hits", "weaker critical hits", func(v *mapView, _ float64) (float64, string) {
		if v.mentions("critical") && !v.minion && !contains(v.keystones, "Resolute Technique") {
			return 1, "Your critical hits do less."
		}
		return 0, "Your build doesn't rely on critical hits."
	})
	r(`monster elemental resistance`, "", "+40% Monster Elemental Resistances", "monsters that resist elements", func(v *mapView, n float64) (float64, string) {
		switch {
		case v.minion:
			return 1, "Minions that deal fire, cold or lightning damage kill slower."
		case !v.elements():
			return 0, "Your build doesn't rely on fire, cold or lightning damage."
		case n >= 30:
			return 2, "Your fire, cold or lightning damage does a lot less."
		}
		return 1, "Your fire, cold or lightning damage does less."
	})
	r(`monsters are armoured`, "", "Monsters are Armoured", "armoured monsters", func(v *mapView, _ float64) (float64, string) {
		if v.attacker || v.minion || len(v.skills["physical"]) > 0 {
			return 1, "Physical damage does less, so fights take longer."
		}
		return 0, "Armour only stops physical damage, and that isn't what you deal."
	})
	r(`monsters are evasive`, "", "Monsters are Evasive", "evasive monsters", func(v *mapView, _ float64) (float64, string) {
		if v.attacker || v.minion {
			return 1, "Some attacks miss, so fights take longer."
		}
		return 0, "Only attacks miss, and you use spells."
	})
	r(`(?:stun|ailment) threshold`, "", "Monsters have 79% increased Stun Threshold", "monsters that are hard to stop", func(v *mapView, _ float64) (float64, string) {
		if v.mentions("stun") || v.elements() {
			return 1, "Monsters are harder to stun, freeze or shock."
		}
		return 0, "Your build doesn't rely on stunning or freezing."
	})
	r(`extra maximum energy shield`, "", "Monsters gain 25% of maximum Life as Extra maximum Energy Shield", "monsters with a shield", always(1, "Monsters take a bit longer to kill."))
	r(`more monster life`, "", "30% more Monster Life", "tougher monsters", always(1, "Monsters take longer to kill."))
	r(`unique monsters have.*modifier`, "", "Unique Monsters have 1 additional Modifier", "a harder boss", always(2, "The boss gets an extra power."))
	r(`rare monsters.*(?:additional|extra|abyssal) .*modifier`, "", "Rare Monsters have 1 additional Modifier", "harder rare monsters", always(2, "Each rare monster gets an extra power. They drop more too."))
	r(`eat .*souls|souls of`, "", "Natural Rare Monsters in Area Eat the Souls of slain Monsters in their Presence", "rare monsters that grow stronger", always(2, "Rare monsters get stronger as others die near them, so kill them first."))
	r(`abyssal boss|abyssal depths`, "", "Abysses lead to an Abyssal Boss", "an extra boss", always(2, "An extra fight, with extra loot."))
	r(`increased difficulty`, "", "Abyssal Monsters have increased Difficulty and Reward for each closed Pit", "growing danger", always(1, "It gets harder as you go, with better loot."))
	r(`abyss|incubator queen`, "", "Area contains 3 additional Abysses", "more abyss monsters", always(1, "More monsters come out of the ground, with more loot."))
	// Bonuses. The game usually adds these up at the top of the waystone instead.
	r(`effectiveness`, "", "Monsters have 16% more Effectiveness", "stronger monsters", always(1, "Monsters are a bit stronger, and they give more."))
	r(`waystones found|pack size|rarity of items|quantity of items|magic (?:and rare )?monsters|rare monsters|experience|chance of monster modifiers|gold found`, "", "8% more Pack size", "", always(-1, "A bonus for you."))
	return
}()

var (
	mapTier    = regexp.MustCompile(`\(Tier (\d+)\)|Waystone Tier: (\d+)`)
	mapLabel   = regexp.MustCompile(`^([A-Z][A-Za-z ]*): (.+)$`)
	mapStatus  = regexp.MustCompile(`^(?:(?:Twice )?Corrupted|Mirrored|Sanctified|Unmodifiable)$`)
	mapRewards = []string{"Item Rarity", "Pack Size", "Monster Pack Size", "Monster Rarity", "Magic Monsters", "Rare Monsters", "Monster Effectiveness", "Waystone Drop Chance"}
)

func isWaystone(text string) bool {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(first) == "Item Class: Waystones"
}

// readWaystone takes the facts off a copied waystone. Its modifiers go in mods, as the game words them.
func readWaystone(text string) (r *MapReport, mods []string, err error) {
	it, err := parseItem(text) // for its checks: a cut-off copy, or an item that isn't identified
	if err != nil {
		return nil, nil, err
	}
	name, _, _ := strings.Cut(it.Name, ", ")
	r = &MapReport{Name: strings.TrimSpace(mapTier.ReplaceAllString(name, "")), Rarity: it.Rarity, Revives: -1}
	if m := mapTier.FindStringSubmatch(text); m != nil {
		r.Tier, _ = strconv.Atoi(m[1] + m[2])
	}
	for _, part := range strings.Split(strings.ReplaceAll(text, "\r", ""), "--------")[1:] {
		if strings.Contains(part, "Map Device") { // how to use it
			continue
		}
		for _, line := range strings.Split(part, "\n") {
			line = strings.TrimSuffix(strings.TrimSpace(line), " — Unscalable Value")
			line = suffix.ReplaceAllString(cleanMarkup(rolled.ReplaceAllString(line, "$1")), "")
			if line == "" || strings.HasPrefix(line, "{") || mapStatus.MatchString(line) || strings.HasPrefix(line, "You cannot use this item") {
				continue
			}
			m := mapLabel.FindStringSubmatch(line)
			if m == nil {
				mods = append(mods, line)
				continue
			}
			n, bad := strconv.Atoi(m[2])
			switch {
			case m[1] == "Revives Available" && bad == nil:
				r.Revives = n
			case m[1] == "Monster Level" && bad == nil:
				r.MonsterLevel = n
			case contains(mapRewards, m[1]):
				r.Rewards = append(r.Rewards, MapReward{strings.Replace(m[1], "Monster Pack", "Pack", 1), m[2]})
			}
		}
	}
	if r.MonsterLevel == 0 && r.Tier > 0 {
		r.MonsterLevel = 64 + r.Tier // tier 1 is level 65, and each tier adds one
	}
	return r, mods, nil
}

func newMapView(p *profile, resist map[string]int) *mapView {
	return &mapView{profile: p, ci: contains(p.keystones, "Chaos Inoculation"), minion: 2*len(p.skills["minion"]) > p.total, resist: resist}
}

// readMapLine says what one modifier means for you. rule is nil for a line the app doesn't know.
func (v *mapView) readMapLine(line string) (l Line, rule *mapRule) {
	t := strings.ToLower(line)
	for i := range mapRules {
		if rule = &mapRules[i]; !rule.re.MatchString(t) {
			continue
		}
		n, _ := strconv.ParseFloat(number.FindString(t), 64)
		d, why := rule.say(v, n)
		l = Line{Text: line, Why: why, Level: "none", credit: d}
		switch {
		case d >= 3:
			l.Level = "bad"
		case d > 0:
			l.Level = "some"
		case d < 0:
			l.Level = "good"
		}
		return l, rule
	}
	return Line{Text: line, Why: "I don't know this one, so read it yourself.", Level: "unknown", credit: 1}, nil
}

// judgeMap weighs everything on a waystone. The cut-offs are this app's own rule of thumb.
func judgeMap(text string, p *profile, resist map[string]int) (*MapReport, error) {
	r, mods, err := readWaystone(text)
	if err != nil {
		return nil, err
	}
	v := newMapView(p, resist)
	total, bad := 0.0, 0
	short := map[string]string{}
	for _, m := range mods {
		l, rule := v.readMapLine(m)
		l = ownMark(l, p.marks)
		r.Lines = append(r.Lines, l)
		total += max(l.credit, 0)
		if l.Level == "bad" {
			bad++
		}
		if rule != nil {
			short[m] = rule.short
		}
	}
	sort.SliceStable(r.Lines, func(i, j int) bool { return r.Lines[i].credit > r.Lines[j].credit })
	var say []string
	for _, l := range r.Lines {
		if s := short[l.Text]; len(r.Worst) < 2 && l.credit >= 2 && s != "" && !contains(say, s) {
			r.Worst, say = append(r.Worst, l), append(say, s)
		}
	}
	r.Together = worseTogether(r.Lines)
	total += 1.5 * float64(len(r.Together))
	gap := 0
	if p.level > 0 && r.MonsterLevel > 0 {
		gap = r.MonsterLevel - p.level
	}
	switch {
	case gap >= 15:
		r.Verdict, r.Reason = skipMap, "Its monsters are far above your level."
	case bad >= 3 || total >= 11 || bad >= 2 && r.Revives == 0:
		r.Verdict, r.Reason = skipMap, "Too many bad things at once for your build."
	case bad > 0 || total >= 5:
		r.Verdict, r.Reason = careful, "You can run it, but it won't be easy for your build."
	case r.Revives == 0:
		r.Verdict, r.Reason = careful, "Nothing too bad on it, but you only get one try."
	case gap >= 5:
		r.Verdict, r.Reason = careful, "Nothing too bad on it, but its monsters are well above your level."
	default:
		r.Verdict, r.Reason = safeRun, "Nothing on it is a big problem for your build."
	}
	if len(say) > 0 && r.Verdict != safeRun {
		r.Reason += " Watch out for " + strings.Join(say, " and ") + "."
	}
	if r.MonsterLevel > 0 {
		r.Hint = fmt.Sprintf("Its monsters are level %d.", r.MonsterLevel)
		if tier := min(max(p.level-64, 1), 15); gap >= 5 && tier < r.Tier {
			r.Hint += fmt.Sprintf(" You're level %d, so tier %d is closer to your level.", p.level, tier)
		}
	}
	if r.Revives == 0 {
		r.Hint = strings.TrimSpace(r.Hint + " No revives: one death ends the map.")
	}
	return r, nil
}

// mapResists gives the four resistances by name. Until most of your gear is saved they'd look far too low, so it says nothing.
func (a *App) mapResists() map[string]int {
	o := a.resistances()
	if o == nil || o["pieces"].(int) < 8 {
		return nil
	}
	out := map[string]int{}
	for _, r := range o["list"].([]resistView) {
		out[r.Name] = r.Total
	}
	return out
}

func (a *App) mapProfile() (*profile, error) {
	i := a.stageIndex()
	if i < 0 {
		return nil, errors.New("load a build first")
	}
	p := newProfile(a.S.Build, i, a.S.Worn, a.level())
	p.marks = a.S.Marks
	return p, nil
}

func (a *App) checkMap(text string) error {
	p, err := a.mapProfile()
	if err != nil {
		return err
	}
	r, err := judgeMap(text, p, a.mapResists())
	if err != nil {
		return err
	}
	a.mapped, a.mappedAt, a.mapUsed = r, time.Now(), false
	name := "waystone"
	if r.Tier > 0 {
		name = fmt.Sprintf("tier %d waystone", r.Tier)
	}
	a.alert("equip", r.Verdict+": "+name, r.Reason, true)
	return nil
}

// mapSearch makes text for the stash search that lights up waystones with a modifier that's dangerous for this build.
// The worst come first, in case they don't all fit in the game's 250 characters.
func mapSearch(p *profile, resist map[string]int) string {
	v := newMapView(p, resist)
	type hit struct {
		find   string
		danger float64
	}
	var hits []hit
	for _, r := range mapRules {
		l, _ := v.readMapLine(r.sample)
		if l = ownMark(l, p.marks); r.find != "" && l.Level == "bad" {
			hits = append(hits, hit{r.find, l.credit})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].danger > hits[j].danger })
	out := ""
	for _, h := range hits {
		if len(out)+len(h.find)+3 <= 250 { // two quotes and a bar
			out += "|" + h.find
		}
	}
	if out == "" {
		return ""
	}
	return `"` + out[1:] + `"`
}

// mapFind is the search text for the page, once you're in maps.
func (a *App) mapFind() string {
	p, err := a.mapProfile()
	if err != nil || !a.endgame {
		return ""
	}
	return mapSearch(p, a.mapResists())
}
