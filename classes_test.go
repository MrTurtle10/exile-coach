package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
)

// style is one way to play a class: the skills, weapon and armour a guide for it would show.
type style struct {
	class, name, weapon, offhand, armour string
	skills                               []string
	weaponMods, armourMods               []string
	keystone                             string
}

var (
	bow, crossbow = []string{"120% increased Physical Damage", "Adds 10 to 20 Lightning Damage", "15% increased Attack Speed"}, []string{"120% increased Physical Damage", "+2 to Level of all Projectile Skills"}
	melee         = []string{"120% increased Physical Damage", "Adds 12 to 24 Physical Damage", "+2 to Level of all Melee Skills"}
	caster        = []string{"60% increased Spell Damage", "20% increased Cast Speed", "+2 to Level of all Spell Skills"}
	minions       = []string{"+30 to Spirit", "+2 to Level of all Minion Skills", "Minions deal 30% increased Damage"}
	es            = []string{"Energy Shield: 120", "+40 to maximum Energy Shield", "+30% to Cold Resistance", "+60 to maximum Life"}
	armour        = []string{"Armour: 300", "+60 to Armour", "+30% to Fire Resistance", "+80 to maximum Life"}
	evasion       = []string{"Evasion Rating: 300", "+60 to Evasion Rating", "+30% to Cold Resistance", "+80 to maximum Life"}
)

// styles covers all ten classes, and every kind of weapon and damage.
var styles = []style{
	{"Warrior", "slams", "Two Hand Mace", "", "Armour", []string{"Earthquake", "Boneshatter", "Leap Slam", "Seismic Cry"}, melee, armour, ""},
	{"Warrior", "totems and shield", "One Hand Mace", "Tower Shield", "Armour", []string{"Ancestral Warrior Totem", "Shockwave Totem", "Armour Breaker"}, melee, armour, "Resolute Technique"},
	{"Ranger", "lightning bow", "Bow", "Quiver", "Evasion", []string{"Lightning Arrow", "Lightning Rod", "Stormcaller Arrow", "Voltaic Mark"}, bow, evasion, ""},
	{"Ranger", "poison bow", "Bow", "Quiver", "Evasion", []string{"Poisonburst Arrow", "Toxic Growth", "Gas Arrow"}, bow, evasion, ""},
	{"Huntress", "spear", "Spear", "Buckler", "Evasion", []string{"Whirling Slash", "Lightning Spear", "Rapid Assault", "Disengage"}, melee, evasion, ""},
	{"Huntress", "companion", "Spear", "Buckler", "Evasion", []string{"Tame Beast", "Lightning Spear", "Spearfield"}, melee, evasion, ""},
	{"Duelist", "two-handed sword", "Two Hand Sword", "", "Armour/Evasion", []string{"Charged Slash", "Rain of Steel", "Intimidate"}, melee, armour, ""},
	{"Mercenary", "crossbow", "Crossbow", "", "Armour/Evasion", []string{"Fragmentation Rounds", "Armour Piercing Rounds", "Rapid Shot", "Glacial Bolt"}, crossbow, evasion, ""},
	{"Mercenary", "grenades", "Crossbow", "", "Armour/Evasion", []string{"Explosive Grenade", "Gas Grenade", "Flash Grenade"}, crossbow, evasion, ""},
	{"Druid", "bear", "Talisman", "", "Armour/Energy Shield", []string{"Furious Slam", "Rampage", "Ferocious Roar"}, melee, armour, ""},
	{"Druid", "storms and plants", "Staff", "", "Energy Shield", []string{"Entangle", "Volcano", "Orb of Storms"}, caster, es, ""},
	{"Witch", "chaos", "Wand", "Focus", "Energy Shield", []string{"Contagion", "Essence Drain", "Despair", "Dark Effigy"}, caster, es, ""},
	{"Witch", "minions", "Sceptre", "Focus", "Energy Shield", []string{"Skeletal Sniper", "Skeletal Arsonist", "Raise Zombie", "Raging Spirits"}, minions, es, ""},
	{"Sorceress", "fire", "Staff", "", "Energy Shield", []string{"Fireball", "Flame Wall", "Incinerate", "Ember Fusillade"}, caster, es, "Blood Magic"},
	{"Sorceress", "cold and lightning", "Wand", "Focus", "Energy Shield", []string{"Ice Nova", "Frostbolt", "Spark", "Arc"}, caster, es, ""},
	{"Shadow", "traps", "Dagger", "Trap", "Evasion/Energy Shield", []string{"Fire Trap", "Electrocution Trap", "Freezing Trap", "Poison Trap"}, []string{"100% increased Physical Damage", "+2 to Level of all Trap Skills"}, evasion, ""},
	{"Shadow", "blades", "Claw", "Dagger", "Evasion/Energy Shield", []string{"Blade Vortex", "Blade Conduit", "Flicker Strike"}, melee, evasion, ""},
	{"Monk", "quarterstaff", "Quarterstaff", "", "Evasion/Energy Shield", []string{"Falling Thunder", "Staggering Palm", "Flicker Strike"}, melee, es, "Chaos Inoculation"},
}

// slugs maps the game data's kinds to what the game prints as the item class.
var printed = map[string]string{"Body Armour": "Body Armours", "Helmet": "Helmets", "Amulet": "Amulets", "Ring": "Rings", "Belt": "Belts", "Bow": "Bows", "Crossbow": "Crossbows",
	"Wand": "Wands", "Staff": "Staves", "Focus": "Foci", "Sceptre": "Sceptres", "Quarterstaff": "Quarterstaves", "Spear": "Spears", "Flail": "Flails", "Dagger": "Daggers",
	"Claw": "Claws", "Talisman": "Talismans", "One Hand Mace": "One Hand Maces", "Two Hand Mace": "Two Hand Maces", "One Hand Sword": "One Hand Swords", "Two Hand Sword": "Two Hand Swords",
	"One Hand Axe": "One Hand Axes", "Two Hand Axe": "Two Hand Axes", "Quiver": "Quivers", "Buckler": "Bucklers", "Targe": "Shields", "Crest Shield": "Shields", "Tower Shield": "Shields",
	"Charm": "Charms", "Flask": "Life Flasks", "Trap": "Traps", "Jewel": "Jewels", "Gloves": "Gloves", "Boots": "Boots"}

func (s style) build(t *testing.T) *Build {
	t.Helper()
	pick := func(kind, sub string) string { // the best base up to level 40
		best, name := -1, ""
		for _, n := range sortedBases() {
			if b := bases[n]; b.Kind == kind && (sub == "" || b.Armour == sub) && b.Level <= 40 && b.Level > best {
				best, name = b.Level, n
			}
		}
		if name == "" {
			t.Fatal("no base for", s.class, kind, sub)
		}
		return name
	}
	st := Stage{Title: "ACT 2", Act: 2}
	for _, g := range s.skills {
		if len(gemKinds[g].Tags) == 0 {
			t.Fatal("no such skill:", g)
		}
		st.Gems = append(st.Gems, Gem{Name: g})
	}
	add := func(slot, kind, sub string, mods []string) {
		st.Gear = append(st.Gear, Gear{Slot: slot, Class: itemClasses[printed[kind]], Name: pick(kind, sub), Mods: mods})
	}
	add(set1Main, s.weapon, "", s.weaponMods)
	if s.offhand != "" {
		add(set1Off, s.offhand, "", nil)
	}
	add("Helmet", "Helmet", s.armour, s.armourMods)
	add("Body armour", "Body Armour", s.armour, s.armourMods)
	add("Gloves", "Gloves", s.armour, s.armourMods)
	add("Boots", "Boots", s.armour, append([]string{"20% increased Movement Speed"}, s.armourMods...))
	add("Belt", "Belt", "", []string{"+60 to maximum Life", "+20% to Fire Resistance"})
	add("Amulet", "Amulet", "", []string{"+60 to maximum Life"})
	add("Left ring", "Ring", "", []string{"+60 to maximum Life", "+20% to Fire Resistance"})
	if s.keystone != "" {
		for id, p := range passives {
			if p.Name == s.keystone {
				st.Main = append(st.Main, id)
			}
		}
		if len(st.Main) == 0 {
			t.Fatal("no keystone", s.keystone)
		}
	}
	return &Build{Name: s.name, Class: s.class, Stages: []Stage{st}}
}

// sortedBases is made once, because the playtest asks from several workers at a time.
var sortedBases = sync.OnceValue(func() []string { return slices.Sorted(maps.Keys(bases)) })

// TestEveryClassStats checks who should and shouldn't want the main stats, class by class.
func TestEveryClassStats(t *testing.T) {
	useful := func(l Line) bool { return l.Level == "good" || l.Level == "some" }
	seen := map[string]bool{}
	for _, s := range styles {
		seen[s.class] = true
		p := newProfile(s.build(t), 0, nil, 60)
		tag := func(names ...string) bool {
			for _, n := range names {
				if len(p.skills[n]) > 0 {
					return true
				}
			}
			return false
		}
		attack, spell, minion := tag("attack"), tag("spell"), tag("minion", "companion")
		for mod, want := range map[string]bool{
			"+30% to Fire Resistance": true, "+12% to all Elemental Resistances": true, "+1% to Maximum Fire Resistance": true, "+20% to Fire and Cold Resistances": true, "+20% to Chaos Resistance": s.keystone != "Chaos Inoculation", "30% increased Movement Speed": true, "+80 to maximum Life": true,
			"Adds 5 to 9 Physical Damage to Attacks": attack, "+120 to Accuracy Rating": attack, "12% increased Attack Speed": attack, "Leech 6% of Physical Attack Damage as Life": attack && s.keystone != "Chaos Inoculation",
			"30% increased Spell Damage": spell, "15% increased Cast Speed": spell, "+2 to Level of all Spell Skills": spell, "Gain 20% of Damage as Extra Fire Damage with Spells": spell,
			"+2 to Level of all Minion Skills": minion, "Minions deal 20% increased Damage": minion, "Allies in your Presence deal 20% increased Damage": minion,
			"+2 to Level of all Melee Skills": tag("melee"), "+2 to Level of all Projectile Skills": tag("projectile"), "20% increased Fire Damage": tag("fire"),
			"20% increased Cold Damage": tag("cold"), "20% increased Lightning Damage": tag("lightning"), "20% increased Chaos Damage": tag("chaos"),
			"30% increased Critical Hit Chance": (attack || spell) && s.keystone != "Resolute Technique", "20% increased Mana Regeneration Rate": s.keystone != "Blood Magic",
			"20% increased Damage with Bow Skills": s.weapon == "Bow", "Loads an additional bolt": s.weapon == "Crossbow", "30% increased Trap Damage": tag("trap"),
			"+3 to Level of all Grenade Skills": tag("grenade"), "20% increased Totem Damage": tag("totem"), "20% increased Warcry Speed": tag("warcry"),
			"15% increased Curse Magnitudes": tag("curse"), "20% increased bonuses gained from Shapeshifting forms": tag("shapeshift"),
			"8% increased Thorns damage": false, "15% increased Light Radius": false,
		} {
			if l := p.readLine(mod, 0.6); useful(l) != want {
				t.Errorf("%s (%s): %s is %s, %q", s.class, s.name, mod, l.Level, l.Why)
			}
		}
		for _, m := range append(append([]string{}, s.weaponMods...), s.armourMods...) {
			if l := p.readLine(m, 0.6); !useful(l) {
				t.Errorf("%s (%s): the guide's own stat %s is %s, %q", s.class, s.name, m, l.Level, l.Why)
			}
		}
	}
	if len(seen) != 10 {
		t.Error("classes covered:", len(seen))
	}
}

// TestEveryItem runs every base in the game past every style. Nothing may fail, and weapon damage has to count for attackers.
func TestEveryItem(t *testing.T) {
	var builds []*Build
	for _, s := range styles {
		builds = append(builds, s.build(t))
	}
	checks := 0
	for _, n := range sortedBases() {
		k := bases[n]
		class, ok := printed[k.Kind]
		if !ok {
			t.Fatal("no class for", k.Kind)
		}
		text := item(class, "Magic", n, "+20 to maximum Life", "+10% to Fire Resistance")
		if k.DPS > 0 {
			text = "Item Class: " + class + "\nRarity: Magic\n" + n + "\n--------\nPhysical Damage: 10-20\nCritical Hit Chance: 5%\nAttacks per Second: 1.5\n--------\n+20 to maximum Life"
		}
		it, err := parseItem(text)
		if err != nil {
			t.Fatal(n, err)
		}
		if it.Base != n {
			t.Errorf("%s read as %q", n, it.Base)
		}
		for i, b := range builds {
			r, err := judge(*it, b, 0, nil, 40)
			if err != nil || r.Verdict == "" || r.Reason == "" || len(r.Lines) == 0 {
				t.Fatal(styles[i].class, n, r, err)
			}
			for _, l := range r.Lines {
				if l.Why == "" || l.Level == "" {
					t.Fatal("unexplained", b.Class, n, l)
				}
			}
			checks++
		}
	}
	t.Log(checks, "item checks")
}

func TestWeaponDamage(t *testing.T) {
	weapon := func(class, name, phys, more, aps string, mods ...string) string {
		return fmt.Sprintf("Item Class: %s\nRarity: Rare\nDoom Edge\n%s\n--------\nPhysical Damage: %s (augmented)\n%sCritical Hit Chance: 5.00%%\nAttacks per Second: %s\n--------\nItem Level: 40\n--------\n%s", class, name, phys, more, aps, strings.Join(mods, "\n"))
	}
	for _, s := range styles {
		b := s.build(t)
		p := newProfile(b, 0, nil, 40)
		if !p.attacker || s.weapon == "Staff" {
			continue
		}
		g := b.Stages[0].Gear[0]
		class, dps := printed[s.weapon], bases[g.Name].DPS
		hi := func(x float64) string { return fmt.Sprintf("%d-%d", int(dps*x*0.8), int(dps*x*1.2)) }
		strong, _ := parseItem(weapon(class, g.Name, hi(2), "", "1.00", "80% increased Physical Damage"))
		weak, _ := parseItem(weapon(class, g.Name, hi(0.4), "", "1.00", "+90 to Accuracy Rating", "+20 to Dexterity"))
		one, _ := judge(*strong, b, 0, nil, 40)
		two, _ := judge(*weak, b, 0, map[string]Item{set1Main: *strong}, 40)
		if one.Verdict != "Equip" || two.Verdict != "Skip" {
			t.Errorf("%s (%s): strong %s %d, weak %s %d", s.class, s.name, one.Verdict, one.Score, two.Verdict, two.Score)
		}
	}
	it, _ := parseItem(weapon("Bows", "Crude Bow", "10-20", "Lightning Damage: 1-9 (lightning)\nElemental Damage: 2-4 (fire), 3-5 (cold)\n", "2.00"))
	if it.DPS != 54 {
		t.Error("damage per second", it.DPS)
	}
}

func TestDrawbacks(t *testing.T) {
	b := styles[0].build(t)
	it, _ := parseItem(item("Rings", "Unique", "Odd Band\nGold Ring", "+40 to maximum Life", "-20% to Fire Resistance", "15% reduced Attack Speed", "10% increased Mana Cost Efficiency"))
	r, err := judge(*it, b, 0, nil, 40)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range r.Lines {
		got[l.Text] = l.Level
	}
	if got["-20% to Fire Resistance"] != "bad" || got["15% reduced Attack Speed"] != "bad" || got["10% increased Mana Cost Efficiency"] != "some" {
		t.Error(got)
	}
}

func TestLooseItems(t *testing.T) {
	b := styles[2].build(t)
	jewel, err := parseItem(item("Jewels", "Rare", "Dusk Bliss\nEmerald", "12% increased Attack Speed", "10% increased Cast Speed"))
	if err != nil {
		t.Fatal(err)
	}
	if r, err := judge(*jewel, b, 0, nil, 40); err != nil || r.Verdict != "Useful" || r.Lines[1].Level != "none" {
		t.Error(r, err)
	}
	rune, _ := parseItem(item("Augment", "Currency", "Iron Rune", "Martial Weapons: 14% increased Physical Damage", "Armour: 14% increased Armour, Evasion and Energy Shield"))
	if r, err := judge(*rune, b, 0, nil, 40); err != nil || len(r.Lines) != 2 {
		t.Error(r, err)
	}
	orb, _ := parseItem(item("Stackable Currency", "Currency", "Exalted Orb", "Stack Size: 3/20"))
	if _, err := judge(*orb, b, 0, nil, 40); err == nil {
		t.Error("an orb was judged as gear")
	}
}

// TestAttackStats holds stats that were once read wrongly for attack builds.
func TestAttackStats(t *testing.T) {
	find := func(name string) *profile {
		for _, s := range styles {
			if s.name == name {
				return newProfile(s.build(t), 0, nil, 60)
			}
		}
		t.Fatal("no style", name)
		return nil
	}
	for _, c := range []struct{ style, mod, level, why string }{
		{"slams", "+4 to all Attributes", "some", "gear and gems"},
		{"slams", "15% reduced Attribute Requirements", "some", "Easier to equip"},
		{"slams", "9% increased Accuracy Rating", "some", "Helps"},
		{"slams", "12% increased Global Physical Damage", "good", "your attacks"},
		{"slams", "4% increased maximum Life", "good", "survive"},
		{"slams", "20% Surpassing chance for Slam Skills you use yourself to cause an Aftershock", "good", ""},
		{"slams", "6% increased Attack and Cast Speed", "good", "Helps"},
		{"slams", "15% reduced Attack and Cast Speed", "bad", ""},
		{"slams", "35% increased Elemental Damage with Attacks", "some", "Only helps once"},
		{"lightning bow", "35% increased Elemental Damage with Attacks", "good", ""},
		{"slams", "12% of Damage taken Recouped as Life", "some", "Heals"},
		{"slams", "5% less damage taken while on Low Life", "some", "life is low"},
		{"slams", "12% of Damage is taken from Mana before Life", "some", "Mana soaks"},
		{"slams", "60% increased Evasion Rating from Equipped Body Armour", "some", "instead"},
		{"slams", "10% chance to inflict Bleeding on Hit", "some", "over time"},
		{"slams", "18% increased effect of Arcane Surge on you", "none", "Only for spells"},
		{"slams", "15% increased Damage with Ambushing Skills", "none", "ambushing"},
		{"slams", "Immunity to Poison during Effect", "some", ""},
		{"slams", "29% increased Magnitude of Poison you inflict", "none", "Only for poison"},
		{"slams", "Non-Channelling Skills Cost -3 Mana", "some", "cost less"},
		{"slams", "+2% chance to Block Projectile Attack Damage", "some", "shield"},
		{"slams", "Used when you become Cursed", "some", ""},
		{"slams", "10% reduced Flask Charges used", "some", ""},
		{"slams", "50% reduced Flask Life Recovery rate", "bad", ""},
		{"slams", "Take 100 Fire Damage when you Ignite an Enemy", "bad", ""},
		{"lightning bow", "5% reduced Elemental Damage Taken while stationary", "some", "less damage"},
		{"lightning bow", "Lightning Damage of Enemies Hitting you is Unlucky", "some", "less"},
		{"quarterstaff", "Leech 6% of Physical Attack Damage as Life", "none", "Chaos Inoculation"},
		{"quarterstaff", "9 Life Regeneration per second", "none", "Chaos Inoculation"},
	} {
		if l := find(c.style).readLine(c.mod, 0.75); l.Level != c.level || !strings.Contains(l.Why, c.why) {
			t.Errorf("%s: %s is %s, %q", c.style, c.mod, l.Level, l.Why)
		}
	}
}

// TestClearUpgrades compares pairs an expert would rank at a glance, both ways round.
func TestClearUpgrades(t *testing.T) {
	gear := func(class, base, props string, mods ...string) string {
		return "Item Class: " + class + "\nRarity: Rare\nDoom Edge\n" + base + "\n--------\n" + props + "\n--------\nItem Level: 40\n--------\n" + strings.Join(mods, "\n")
	}
	bowProps := "Physical Damage: %s\nCritical Hit Chance: 5.00%%\nAttacks per Second: 1.20"
	for _, c := range []struct {
		style, level int
		slot         string
		strong, weak string
	}{
		{2, 5, set1Main, gear("Bows", "Crude Bow", fmt.Sprintf(bowProps, "11-19"), "Adds 1 to 6 Physical Damage", "+10 to Dexterity"),
			gear("Bows", "Crude Bow", fmt.Sprintf(bowProps, "8-12"), "+40 to Accuracy Rating", "Gain 3 Life per enemy killed", "+12% to Fire Resistance")},
		{2, 45, set1Off, gear("Quivers", "Fire Quiver", "", "Adds 10 to 18 Physical Damage to Attacks", "12% increased Attack Speed", "+1 to Level of all Projectile Skills"),
			gear("Quivers", "Fire Quiver", "", "+20 to Dexterity", "Gain 10 Life per enemy killed", "+80 to Accuracy Rating", "15% increased Projectile Speed")},
		{4, 45, set1Off, gear("Bucklers", "Leather Buckler", "Evasion Rating: 180 (augmented)", "60% increased Evasion Rating", "+70 to maximum Life", "+30% to Cold Resistance"),
			gear("Bucklers", "Leather Buckler", "Evasion Rating: 90", "8 to 12 Physical Thorns damage", "+15 to Strength", "+8% to Fire Resistance")},
		{1, 45, set1Off, gear("Shields", "Splintered Tower Shield", "Armour: 380 (augmented)", "+70 to maximum Life", "+30% to Cold Resistance"),
			gear("Shields", "Splintered Tower Shield", "Armour: 90", "+15 to Strength", "+8% to Fire Resistance")},
	} {
		b := styles[c.style].build(t)
		strong, _ := parseItem(c.strong)
		weak, _ := parseItem(c.weak)
		up, _ := judge(*strong, b, 0, map[string]Item{c.slot: *weak}, c.level)
		down, _ := judge(*weak, b, 0, map[string]Item{c.slot: *strong}, c.level)
		if up.Verdict != "Equip" || down.Verdict != "Skip" || !strings.Contains(down.Reason, "is better") {
			t.Errorf("%s %s: up %s, down %s %q", styles[c.style].name, strong.Class, up.Verdict, down.Verdict, down.Reason)
		}
	}
}

// TestWeaponBeforeSkills has a level too low for any of the guide's skills, where a better weapon still has to win.
func TestWeaponBeforeSkills(t *testing.T) {
	for _, s := range styles {
		if s.name != "blades" {
			continue
		}
		b := s.build(t)
		claw := func(name, phys string) Item {
			it, _ := parseItem("Item Class: Claws\nRarity: Rare\n" + name + "\nCrude Claw\n--------\nPhysical Damage: " + phys + "\nAttacks per Second: 1.60\n--------\n+20 to maximum Life")
			return *it
		}
		r, err := judge(claw("Doom Edge", "20-40"), b, 0, map[string]Item{set1Main: claw("Dull Edge", "5-10")}, 20)
		if err != nil || r.Verdict != "Equip" {
			t.Error(r, err)
		}
	}
}

func TestReadText(t *testing.T) {
	flask, _ := parseItem("Item Class: Life Flasks\nRarity: Magic\nGreater Life Flask of Staunching\n--------\nRecovers 260 Life over 3 Seconds\nConsumes 10 of 75 Charges on use\nCurrently has 75 Charges\n--------\nItem Level: 20\n--------\n30% increased Charges gained")
	if len(flask.Mods) != 1 {
		t.Error("flask stats", flask.Mods)
	}
	gloves, _ := parseItem(item("Gloves", "Unique", "Odd Grip\nStocky Mitts", "+30 to maximum Life", "Cannot use Life Flasks"))
	if len(gloves.Mods) != 2 {
		t.Error("a drawback without a number was dropped", gloves.Mods)
	}
	big, _ := parseItem("Item Class: Two Hand Maces\nRarity: Rare\nDoom Edge\nFelled Greatclub\n--------\nPhysical Damage: 900-1,100 (augmented)\nAttacks per Second: 1.00")
	if big.DPS != 1000 {
		t.Error("damage per second", big.DPS)
	}
}

// TestCastersAndMinions covers stats that were read wrongly for builds that don't fight with a weapon.
func TestCastersAndMinions(t *testing.T) {
	base := func(name string) style {
		for _, s := range styles {
			if s.name == name {
				return s
			}
		}
		t.Fatal("no style", name)
		return style{}
	}
	with := func(s style, keystone string, skills ...string) *profile {
		s.keystone = keystone
		if skills != nil {
			s.skills = skills
		}
		return newProfile(s.build(t), 0, nil, 60)
	}
	chaos, minion, fire := with(base("chaos"), ""), with(base("minions"), ""), with(base("fire"), "")
	dots := with(base("chaos"), "", "Essence Drain", "Contagion")
	inoculated, mana := with(base("cold and lightning"), "Chaos Inoculation"), with(base("chaos"), "Mind Over Matter")
	for _, c := range []struct {
		who       *profile
		mod, want string
		why       string // part of the reason
	}{
		{chaos, "+12 to all Attributes", "good", "needs of gear"},
		{chaos, "6% increased maximum Life", "good", "survive"},
		{minion, "Allies in your Presence have 14% increased Attack Speed", "good", "Skeletal Sniper"},
		{minion, "Minions have 8% increased Attack and Cast Speed", "good", "Skeletal Sniper"},
		{minion, "45% increased Presence Area of Effect", "some", "further away"},
		{minion, "Minions Revive 50% slower", "bad", ""},
		{fire, "Minions deal 20% increased Damage", "none", "Only for minions"},
		{dots, "Gain 20% of Damage as Extra Fire Damage", "none", "only adds to hits"},
		{fire, "Gain 20% of Damage as Extra Fire Damage", "good", ""},
		{dots, "40% increased Damage over Time", "good", ""},
		{fire, "62% more Spell Fire Damage", "good", "Fireball"},
		{chaos, "62% more Spell Fire Damage", "none", "Only for fire"},
		{chaos, "20% less Damage", "bad", ""},
		{chaos, "Take 40% less Damage from Hits", "good", "less damage"},
		{chaos, "15% reduced Attack and Cast Speed", "bad", ""},
		{chaos, "Damage over Time bypasses your Energy Shield", "bad", ""},
		{chaos, "Culling Strike", "some", "enemies"},
		{chaos, "You are Immune to Bleeding", "some", "staying alive"},
		{chaos, "Cannot be Poisoned", "some", "staying alive"},
		{chaos, "+200 Intelligence Requirement", "none", "equip"},
		{chaos, "+30 to Spirit", "some", "Room for a spirit skill"},
		{chaos, "+4 to Level of Despair Skills", "good", "Despair"},
		{fire, "+4 to Level of Despair Skills", "none", ""},
		{fire, "Enemies you Curse take 6% increased Damage", "none", "Only for curses"},
		{fire, "20% increased effect of Arcane Surge on you", "good", "Fireball"},
		{chaos, "75% increased Damage while on Low Life", "some", "life is low"},
		{chaos, "30% increased Magnitude of Bleeding you inflict", "none", ""},
		{chaos, "Regenerate 2% of maximum Life per second", "some", "Heals"},
		{inoculated, "30% of Damage taken Recouped as Life", "none", "Chaos Inoculation"},
		{inoculated, "30% of Damage taken Recouped as Mana", "some", "Heals"},
		{inoculated, "20% of Damage is taken from Mana before Life", "none", "Chaos Inoculation"},
		{chaos, "+60 to maximum Mana", "some", "a little longer"},
		{mana, "+60 to maximum Mana", "good", "Mind Over Matter"},
		{mana, "20% of Damage is taken from Mana before Life", "some", "Mana soaks"},
		{chaos, "Blood Magic", "unknown", "You have no Mana"},
	} {
		if l := c.who.readLine(c.mod, 1); l.Level != c.want || !strings.Contains(l.Why, c.why) {
			t.Errorf("%s is %s, not %s: %q", c.mod, l.Level, c.want, l.Why)
		}
	}
	if p := with(base("chaos"), ""); p.readLine("20% reduced maximum Life", 1).credit >= p.readLine("20% reduced Mana Regeneration Rate", 1).credit {
		t.Error("losing life should cost more than other drawbacks")
	}

	b := base("minions").build(t)
	score := func(mods ...string) int {
		it, err := parseItem(item("Sceptres", "Rare", "Doom Call\nRattling Sceptre", mods...))
		if err != nil {
			t.Fatal(err)
		}
		r, err := judge(*it, b, 0, nil, 45)
		if err != nil {
			t.Fatal(err)
		}
		return r.Score
	}
	if big, small := score("Spirit: 100", "Allies in your Presence deal 90% increased Damage"), score("Spirit: 100", "Allies in your Presence deal 20% increased Damage"); big <= small {
		t.Error("a bigger bonus for allies should win", big, small)
	}
	if big, small := score("Spirit: 145", "45% increased Spirit"), score("Spirit: 100"); big <= small {
		t.Error("more Spirit should win", big, small)
	}
	charm, _ := parseItem(item("Charms", "Magic", "Ample Thawing Charm", "Lasts 3 Seconds", "Consumes 40 of 80 Charges on use", "Currently has 80 Charges", "20% increased Duration"))
	if len(charm.Mods) != 1 {
		t.Error("a charm's own numbers aren't stats", charm.Mods)
	}
	robe, _ := parseItem(item("Body Armours", "Unique", "Odd Robe\nHexer's Robe", "You have no Spirit", "Blood Magic", "Worn by a forgotten saint"))
	if len(robe.Mods) != 2 {
		t.Error("effects without a number", robe.Mods)
	}
}

// TestShippedGuideStats checks two facts about the guide that ships: its damage is mostly over time, and a support stops critical hits.
func TestShippedGuideStats(t *testing.T) {
	a, _ := realApp(t, "45")
	crit := "30% increased Critical Hit Chance for Spells"
	if l := newProfile(a.S.Build, 2, nil, 45).readLine(crit, 1); l.Level != "some" || strings.Contains(l.Why, "makes use") {
		t.Error("Controlled Destruction prevents critical hits", l)
	}
	if l := newProfile(a.S.Build, 1, nil, 20).readLine("Gain 25% of Damage as Extra Fire Damage", 1); l.Level != "some" || !strings.Contains(l.Why, "nothing for damage over time") {
		t.Error("extra damage doesn't reach damage over time", l)
	}
	if l := newProfile(a.S.Build, 5, nil, 90).readLine("40% increased Cast Speed when on Low Life", 1); l.Level != "good" {
		t.Error("the last stage keeps you on low life", l)
	}
}
