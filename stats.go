package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// Line is one line of an item and what it does for this build.
type Line struct {
	Text, Why string
	Level     string // good, some, none, bad or unknown
	Rank      int    // how much this kind of stat matters: 3 most, 2 good to have, 1 minor, 0 nothing
	Tier      int    `json:",omitempty"` // when the game said it
	Roll      string `json:",omitempty"` // prefix or suffix, and how good the roll is
	Own       string `json:",omitempty"` // you judged it yourself: bad or fine
	credit    float64
}

// rankOf turns a weight into one of three groups, so a small stat never looks as good as a big one.
func rankOf(weight float64) int {
	switch w := math.Abs(weight); {
	case w >= 1.45:
		return 3
	case w >= 0.65:
		return 2
	case w > 0:
		return 1
	}
	return 0
}

// profile is what the build can make use of right now.
type profile struct {
	skills map[string][]string // tag, such as "minion", to the skills that have it
	total  int                 // how many skills you can use now
	soon   map[string][]string // the same for skills you're too low a level for
	wants  string              // every stat the guide shows at this stage, in lower case
	likes  map[string]bool     // the same stats as template() writes them
	es     bool                // the guide's armour is energy shield
	armour string              // the armour types the guide's gear has
	level  int

	text      string             // what your skills and supports say, in lower case
	held      []string           // the weapon classes you and the guide use
	keystones []string           // the ones in the guide's tree at this stage
	par       map[string]float64 // the best plain damage per second for each kind of weapon at your level
	attacker  bool               // most of your damage comes from your weapon
	elemental bool               // your attacks deal fire, cold or lightning damage
	hits      []string           // your own attacks and spells that hit
	dots      []string           // your own skills that deal damage over time instead
	low       bool               // the guide keeps you on low life
	marks     map[string]string  // what you think of waystone lines yourself, see ownMark
}

var (
	dotSkill = regexp.MustCompile(`(?:deals?|dealing|applies a powerful) \w+ damage over time|corrupted blood`)
	onlyDot  = regexp.MustCompile(`(?:deals?|dealing|applies a powerful) \w+ damage over time`)
	noCrits  = regexp.MustCompile(`prevent\w* [^.]*critical hits?|cannot [^.]*critical[^.]*`)
)

// ownTags drops the tags that don't work through your own stats. More spell or fire damage on you does
// nothing for a minion, and an aura that counts as an attack isn't how you deal damage.
func ownTags(tags []string) (out []string) {
	minion := contains(tags, "minion") && !contains(tags, "spell") && !contains(tags, "attack")
	aura := contains(tags, "persistent")
	for _, t := range tags {
		switch t {
		case "minion", "persistent", "undead", "command", "companion", "aura", "herald", "banner", "meta", "curse":
		default:
			if minion || aura {
				continue
			}
		}
		out = append(out, t)
	}
	if contains(out, "attack") && !contains(out, "physical") {
		out = append(out, "physical") // a weapon's physical damage is part of every attack
	}
	return
}

// gemLevel is the character level each uncut gem level asks for.
var gemLevel = []int{0, 0, 3, 6, 10, 14, 18, 22, 26, 31, 36, 41, 46, 52, 58, 64, 66, 72, 78, 84, 90}

func newProfile(b *Build, i int, worn map[string]Item, level int) *profile {
	p := &profile{skills: map[string][]string{}, soon: map[string][]string{}, likes: map[string]bool{}, par: map[string]float64{}, level: level}
	st := b.Stages[i]
	add := func(name string, need int) {
		k := gemKinds[name]
		if len(k.Tags) == 0 {
			return
		}
		now := level <= 0 || need <= level
		say := strings.ToLower(gemText[name])
		if own := ownTags(k.Tags); now && (contains(own, "attack") || contains(own, "spell")) {
			if dotSkill.MatchString(say) {
				p.dots = append(p.dots, name)
			}
			if !onlyDot.MatchString(say) && !contains(own, "curse") {
				p.hits = append(p.hits, name)
			}
		}
		if now {
			p.text += noCrits.ReplaceAllString(say, "") + " "
		}
		into := p.skills
		if !now {
			into = p.soon
		} else {
			p.total++
		}
		for _, t := range ownTags(k.Tags) {
			if !contains(into[t], name) {
				into[t] = append(into[t], name)
			}
		}
	}
	for _, g := range st.Gems {
		add(g.Name, gemLevel[min(gemKinds[g.Name].Tier, len(gemLevel)-1)])
		for _, s := range g.Supports {
			p.text += noCrits.ReplaceAllString(strings.ToLower(s+" "+gemText[s]), "") + " "
		}
	}
	slots := make([]string, 0, len(worn))
	for s := range worn {
		slots = append(slots, s)
	}
	sort.Strings(slots)
	for _, s := range slots { // your weapon can bring a skill too, such as a sceptre's skeletons
		if g := strings.TrimSuffix(bases[worn[s].Base].Grants, " Minion"); g != "" {
			add(g, 0)
		}
	}
	for _, id := range st.Main {
		if n := passives[id]; n.Kind == "keystone" {
			p.keystones = append(p.keystones, n.Name)
		}
	}
	for _, g := range st.Gear {
		if strings.HasPrefix(g.Slot, "Main hand") || strings.HasPrefix(g.Slot, "Off hand") {
			p.held = append(p.held, g.Class)
		}
		p.wants += strings.ToLower(strings.Join(g.Mods, "|")) + "|"
		for _, m := range g.Mods {
			t, _ := template(m)
			p.likes[t] = true
		}
		p.armour += bases[g.Name].Armour + "/"
	}
	for s, w := range worn {
		if c := itemClasses[w.Class]; strings.HasPrefix(s, "Main hand") && !contains(p.held, c) {
			p.held = append(p.held, c)
		}
	}
	p.elemental = addsElement.MatchString(p.wants)
	for _, w := range worn {
		p.elemental = p.elemental || addsElement.MatchString(strings.ToLower(strings.Join(w.Mods, "|")))
	}
	for _, t := range []string{"fire", "cold", "lightning"} {
		for _, s := range p.skills[t] {
			p.elemental = p.elemental || contains(p.skills["attack"], s)
		}
	}
	p.low = strings.Contains(strings.ToLower(st.Title), "low life") || strings.Contains(p.text, "you are on low life")
	attacks, spells := len(p.skills["attack"]), len(p.skills["spell"])
	if attacks+spells == 0 { // too low a level for any of the guide's skills, but your weapon still matters
		attacks, spells = len(p.soon["attack"]), len(p.soon["spell"])
	}
	p.attacker = attacks > 0 && attacks >= spells
	p.es = strings.Contains(p.armour, "Energy Shield")
	return p
}

func names(list []string) string {
	switch {
	case len(list) == 1:
		return list[0]
	case len(list) == 2:
		return list[0] + " and " + list[1]
	}
	return fmt.Sprintf("%s, %s and %d more", list[0], list[1], len(list)-2)
}

// helps credits a stat by how many of your skills have one of these tags.
func (p *profile) helps(weight float64, what string, tags ...string) (float64, string) {
	have := func(m map[string][]string) (out []string) {
		for _, t := range tags {
			for _, s := range m[t] {
				if !contains(out, s) {
					out = append(out, s)
				}
			}
		}
		return
	}
	if now := have(p.skills); len(now) > 0 {
		share := float64(len(now)) / float64(max(p.total, 1))
		return weight * math.Max(0.35, share), "Helps " + names(now) + "."
	}
	if later := have(p.soon); len(later) > 0 {
		return weight * 0.2, "Not yet. It will help " + names(later) + " later."
	}
	return 0, "Only for " + what + ", and your build has none."
}

// gate is a word on an item that limits it to one kind of skill, weapon or effect.
type gate struct {
	re    *regexp.Regexp
	what  string
	tags  []string // your skills need one of these
	held  []string // or you hold one of these
	words []string // or your skills' own text mentions one of these
}

// open says whether your build has what the gate asks for. later is true when it will at a higher level.
func (g *gate) open(p *profile) (now, later bool) {
	for _, t := range g.tags {
		now, later = now || len(p.skills[t]) > 0, later || len(p.soon[t]) > 0
	}
	for _, h := range g.held {
		now = now || contains(p.held, h)
	}
	for _, w := range g.words {
		now = now || strings.Contains(p.text, w)
	}
	return
}

// gates are all checked, and every one a stat mentions has to be open. They read text from template().
var gates = func() (out []gate) {
	g := func(re, what, tags, held, words string) {
		split := func(s string) []string { return strings.FieldsFunc(s, func(r rune) bool { return r == '|' }) }
		out = append(out, gate{regexp.MustCompile(re), what, split(tags), split(held), split(words)})
	}
	g(`\bminions?\b|spectre|\bundead\b|allies in your presence|reviv`, "minions", "minion|companion", "", "")
	g(`\bcompanions?\b|\bbeasts?\b`, "companions", "companion", "", "")
	g(`command skill`, "minions you command", "command", "", "")
	g(`\bofferings?\b|archon of undeath`, "offering skills", "", "", "offering")
	g(`\btotems?\b|\bballista`, "totems", "totem", "", "totem")
	g(`\btraps?\b`, "traps", "trap", "trap", "")
	g(`\bgrenades?\b`, "grenades", "grenade", "", "")
	g(`\bhazards?\b`, "hazard skills", "hazard", "", "")
	g(`\bwarcr(?:y|ies)\b`, "warcries", "warcry", "", "")
	g(`\bmarks?\b|\bmarked\b`, "mark skills", "mark", "", "")
	g(`\bcurses?\b(?:.*(?:magnitude|activation|duration|area|inflict|apply|additional)|.* on enem)|level of all curse|additional curse|\bcursed enem|\byou curse\b|^curse enem`, "curses", "curse", "", "")
	g(`\bheralds?\b`, "heralds", "herald", "", "")
	g(`\bbanners?\b`, "banners", "banner", "", "")
	g(`\binvocat|\binvoked`, "invocations", "invocation", "", "invocation")
	g(`\bmeta skill|trigger skills|energy (?:gain|spent)|gain #% increased energy|maximum energy$`, "skills that build Energy", "meta|invocation", "", "")
	g(`shapeshift|\bwolf\b|\bbear\b|\bwyvern\b`, "shapeshifters", "shapeshift|bear|wolf|wyvern", "talisman", "")
	g(`\bslams?\b|fissure|aftershock`, "slam skills", "slam", "", "aftershock|fissure")
	g(`\bstrikes?\b`, "strike skills", "strike", "", "")
	g(`ancestral(?:ly)? boost`, "skills with Ancestral Boost", "strike|slam", "", "ancestrally boost")
	g(`\bambush`, "ambushing skills", "", "", "ambush")
	g(`fragment skill`, "fragment skills", "fragment", "", "")
	g(`\bplants?\b|nature's archon|overgrow`, "plant skills", "plant", "", "overgrow")
	g(`\bwind skill|\bwind\b.*skill`, "wind skills", "wind", "", "")
	g(`\bstorm skill`, "storm skills", "storm", "", "")
	g(`\bnova skill`, "nova skills", "nova", "", "")
	g(`\bremnants?\b`, "remnants", "remnant", "", "remnant")
	g(`\binfusions?\b`, "elemental infusions", "", "", "infusion")
	g(`\barchon\b`, "Archon buffs", "", "", "archon")
	g(`\bseals?\b|\bsealed\b`, "sealed skills", "", "", "seal")
	g(`\bchannel`, "channelling skills", "channelling", "", "")
	g(`\brage\b`, "skills that use Rage", "", "", "rage")
	g(`\bglory\b`, "skills that use Glory", "", "", "glory")
	g(`\bcombo\b`, "skills that use Combo", "", "", "combo")
	g(`\bvolatil`, "skills that use Volatility", "", "", "volatil")
	g(`power charge`, "skills that use Power Charges", "", "", "power charge")
	g(`frenzy charge`, "skills that use Frenzy Charges", "", "", "frenzy charge")
	g(`endurance charge`, "skills that use Endurance Charges", "", "", "endurance charge")
	g(`tempest bell|\bbells?\b`, "Tempest Bell", "", "", "tempest bell")
	g(`\bshades?\b|darkness`, "skills that use Shades or Darkness", "", "", "shade|darkness")
	g(`ice crystal`, "skills that make Ice Crystals", "", "", "ice crystal")
	g(`buried blade`, "skills that use Buried Blades", "", "", "buried blade")
	g(`ready stance|\breadied\b`, "skills used from Ready Stance", "", "", "ready stance|readied")
	g(`sand disk`, "skills that use Sand Disks", "", "", "sand disk")
	g(`\bparr(?:y|ied)\b`, "parrying", "", "buckler", "parry")
	g(`\bbows?\b|\barrows?\b`, "bows", "", "bow", "")
	g(`crossbow|\bbolts\b|\b(?:additional|a|last) bolt\b|bolt speed|\breload`, "crossbows", "ammunition", "crossbow", "")
	g(`\bspears?\b`, "spears", "", "spear", "")
	g(`quarterstaff|quarterstaves`, "quarterstaves", "", "warstaff", "")
	g(`\bflails?\b`, "flails", "", "flail", "")
	g(`\bmaces?\b`, "maces", "", "one-hand-mace|two-hand-mace", "")
	g(`\bswords?\b`, "swords", "", "one-hand-sword|two-hand-sword", "")
	g(`\baxes?\b`, "axes", "", "one-hand-axe|two-hand-axe", "")
	g(`\bdaggers?\b`, "daggers", "", "dagger", "")
	g(`\bclaws?\b`, "claws", "", "claw", "")
	g(`\btalismans?\b`, "talismans", "", "talisman", "")
	g(`\bunarmed\b`, "fighting unarmed", "", "", "unarmed")
	g(`equipped quiver|\bquivers?\b`, "quivers", "", "bow|quiver", "")
	g(`equipped focus|\bfocus\b`, "a focus", "", "focus", "")
	g(`equipped shield|\bshields? skills?\b|holding a shield`, "shields", "", "shield|buckler", "")
	g(`\bmelee\b`, "melee attacks", "melee", "", "")
	g(`projectile|\bpierce\b|\bfork(?:ing)?\b|\bchain\b`, "projectiles", "projectile", "", "")
	g(`(?:to|with|for|of|by|your) (?:\w+ ){0,3}attacks?\b|^attacks?\b|attack (?:speed|damage|skills?|area|crit)|accuracy|per enemy hit|weapon damage|attack hits|\bempowered attacks|this weapon|with weapons|leech.*(?:physical|life|mana)|leeches|\bleech`, "attacks", "attack", "", "")
	g(`\bspells?\b|cast speed|arcane surge|spell skill`, "spells", "spell", "", "")
	g(`level of all fire|(?:increased|more) (?:spell )?fire damage|\bignite (?:magnitude|chance)|chance to ignite|flammab|magnitude of ignite|fire penetrat|ignited enem|burning enem|fire skill`, "fire skills", "fire", "", "")
	g(`level of all cold|(?:increased|more) (?:spell )?cold damage|freeze buildup|magnitude of chill|chill duration on enem|chilled enem|frozen enem|cold skill`, "cold skills", "cold", "", "")
	g(`level of all lightning|(?:increased|more) (?:spell )?lightning damage|chance to shock|magnitude of shock|shock duration$|shocked enem|electrocut|lightning skill`, "lightning skills", "lightning", "", "")
	g(`level of all chaos|(?:increased|more) (?:spell )?chaos damage|withered|chaos skill|abyssal wasting`, "chaos skills", "chaos", "", "")
	g(`level of all physical|(?:increased|more) (?:spell |global )?physical damage|physical skill|impale|anaemia|corrupted blood`, "physical skills", "physical", "", "")
	g(`\bpoison`, "poison", "", "", "poison")
	g(`\bbleed`, "bleeding", "", "", "bleed")
	g(`stun (?:duration|buildup)|\bpin |\bdaze|armour break|breaks? .*armour|broken armour|crush|\bmaim|knockback|immobilis`, "skills that stun, pin or break armour", "melee|attack", "", "stun|pin|break armour")
	return
}()

// statRule explains one family of stats. full is a good roll at the end of the current act, and 0 means the size doesn't matter.
type statRule struct {
	re   *regexp.Regexp
	full float64
	say  func(p *profile, m []string) (weight float64, why string)
}

func fixed(w float64, why string) func(*profile, []string) (float64, string) {
	return func(*profile, []string) (float64, string) { return w, why }
}

func forTags(w float64, what string, tags ...string) func(*profile, []string) (float64, string) {
	return func(p *profile, _ []string) (float64, string) { return p.helps(w, what, tags...) }
}

func raises(p *profile, what string, tags ...string) (float64, string) {
	w, why := p.helps(3, what, tags...)
	return w, strings.Replace(why, "Helps ", "Raises the level of ", 1)
}

func spirit(p *profile, _ []string) (float64, string) {
	if strings.Contains(p.text, "spirit reservation") || len(p.skills["persistent"])+len(p.soon["persistent"]) > 0 {
		return p.helps(2, "spirit skills", "persistent")
	}
	return 0.3, "Room for a spirit skill. Your guide shows none at this stage."
}

func blocks(p *profile, _ []string) (float64, string) {
	if contains(p.held, "shield") || contains(p.held, "buckler") {
		return 1, "You hold a shield, so you block more hits."
	}
	return 0.2, "Mostly for builds with a shield."
}

const drawback = "This is a drawback."

// heals is for stats that restore life, which do nothing for a build with one life.
func heals(w float64, why string) func(*profile, []string) (float64, string) {
	return func(p *profile, m []string) (float64, string) {
		if contains(p.keystones, "Chaos Inoculation") && !strings.Contains(m[0], "mana") && !strings.Contains(m[0], "energy shield") {
			return 0.2, "Only until you take Chaos Inoculation, which your guide's tree has. It sets your life to 1."
		}
		return w, why
	}
}

// ownHits is for stats that only add to your own hits, which damage over time skills don't use.
func ownHits(p *profile, _ []string) (float64, string) {
	switch {
	case len(p.skills["attack"])+len(p.skills["spell"]) == 0:
		return 0, "Your minions do the damage, and this is only for your own hits."
	case len(p.dots) == 0:
		return 2, "Adds damage to your skills."
	case len(p.hits) == 0:
		return 0, "This only adds to hits, and your skills deal damage over time."
	}
	share := float64(len(p.hits)) / float64(max(p.total, 1))
	return 1.5 * math.Max(0.35, share), "Adds damage to " + names(p.hits) + ". It does nothing for damage over time."
}

// manaMatters says whether the build lives or hits by its mana.
func (p *profile) manaMatters() string {
	for _, k := range []string{"Mind Over Matter", "Eldritch Battery"} {
		if contains(p.keystones, k) {
			return k
		}
	}
	if strings.Contains(p.text, "based on your maximum mana") {
		return "Archmage"
	}
	return ""
}

func moreMana(p *profile, _ []string) (float64, string) {
	if contains(p.keystones, "Blood Magic") {
		return 0, "Blood Magic in your guide's tree removes your mana."
	}
	if k := p.manaMatters(); k != "" {
		return 2, "Your guide uses " + k + ", so more mana makes you stronger."
	}
	return 0.4, "Lets you use skills a little longer. Helpful, but it doesn't make you stronger."
}

// statRules are tried in order, so the narrow ones come first. They read text from template(): lower case, numbers as #.
var statRules = func() (out []statRule) {
	r := func(re string, full float64, say func(*profile, []string) (float64, string)) {
		out = append(out, statRule{regexp.MustCompile(re), full, say})
	}
	r(`fishing|\bfish\b|rhoa feather lure|karui stone hook`, 0, fixed(0, "Only for fishing."))
	r(`^used when|^(?:grants )?immunity|^removes .*(?:burning|curses)`, 0, fixed(0.4, "Small help from your flasks and charms."))
	r(`^(?:you )?take #% (?:reduced|less) .*damage`, 0, fixed(0.8, "You take less damage."))
	r(`^#% (?:reduced|less) maximum life$`, 0, func(p *profile, _ []string) (float64, string) {
		if contains(p.keystones, "Chaos Inoculation") {
			return 0, "Doesn't make your build weaker once Chaos Inoculation sets your life to 1."
		}
		return -2, "This is a big drawback. You die more easily."
	})
	r(`#% (?:reduced|less) (?:[\w' ]+ )?(?:damage|area of effect|range|projectile speed|skill effect duration|cost efficiency(?: of .*)?|recharge rate|reload speed|cooldown recovery rate|recovery rate|(?:freeze|ignite) duration on enemies|charges gained|effect duration|attack and cast speed)$|slower start of|revive #% slower|deal damage #% slower|do not recover`, 0,
		func(p *profile, m []string) (float64, string) {
			switch {
			case strings.Contains(m[0], "reflected") || strings.Contains(m[0], "experience"):
				return 0, "Doesn't make your build stronger."
			}
			return -0.7, drawback
		})
	r(`mana cost efficiency$|increased .*cost efficiency|(?:reduced|less) mana cost|cost -# mana`, 0, fixed(0.6, "Your skills cost less."))
	r(`^damage over time cannot bypass`, 0, fixed(1, "Your energy shield protects you from more kinds of damage."))
	r(`culling threshold`, 0, fixed(0.5, "Makes enemies easier to deal with."))
	r(`^enemies in your presence (?:gain #%|resist)|^take (?:physical|#)|cannot (?:have|sprint)|bypass\w* (?:your )?energy shield$`, 0, func(_ *profile, m []string) (float64, string) {
		if strings.Contains(m[0], "bypass") {
			return -0.7, "This is a drawback. Your energy shield won't stop it."
		}
		return -0.7, drawback
	})
	r(`^(?:enem|targets)|\bcannot evade your|enemies .*(?:have no|cannot|reduced)`, 0, fixed(0.5, "Weakens your enemies."))
	r(`have no (?:attribute requirements|activation delay|accuracy penalty)|against you have no|shades cannot`, 0, fixed(0.5, "Removes a limit or a danger."))
	r(`#% (?:reduced|less) (?:movement speed$|cast speed|attack speed|attack and cast speed|skill speed|(?:global )?(?:maximum )?(?:life$|life |mana|energy shield|armour|evasion|defences)|spell damage|damage$|rarity|spirit|(?:strength|dexterity|intelligence|attributes)$|amount recovered|recovery rate|life recovery|mana recovery)|reduced .*resistances?$|^you take .*damage|damage taken$.*increased|increased damage taken|increased .*damage taken|have no |cannot (?:recover|regenerate|leech|recharge|use|evade|block|gain)|lose #|increased mana cost(?: of|$)|increased attribute requirements|self-|less duration|do not apply|cannot (?:inflict|immobilise)|charms cannot be used|cannot be instant|^take #%? (?:of )?(?:\w+ ){0,7}damage$|^take # .*damage|^#% (?:reduced|less) (?:critical hit chance|critical damage bonus|accuracy rating|area of effect|projectile damage|skill effect)|increased cost of|slower start|bypasses your|#% (?:reduced|less) (?:flask (?:life|mana|effect|recovery)|charm effect|skill effect duration|life and mana|minimum)|revive #% slower`, 0,
		func(p *profile, m []string) (float64, string) {
			if strings.Contains(m[0], "taken") && strings.Contains(m[0], "reduced") {
				return 0.4, "Small help with staying alive."
			}
			return -0.7, drawback
		})
	r(`socketed (?:gems|non-curse)|mark of the abyssal|triggers? level|cast level|grants level`, 0, fixed(0, "A special case. Read it on the item."))
	r(`missing runic ward`, 0, fixed(0.6, "Only works while your Runic Ward isn't full."))
	r(`runic ward|nightguard|\bguard\b`, 0, fixed(0.4, "An extra layer of protection."))
	r(`\bthorns\b`, 0, func(p *profile, _ []string) (float64, string) {
		if strings.Contains(p.wants+p.text, "thorns") {
			return 1, "Your build uses thorns."
		}
		return 0, "Only hurts enemies that hit you, and your build isn't made for that."
	})
	r(`reflects opposite`, 0, fixed(0.6, "Copies your other ring, so its worth depends on that ring."))
	r(`augment socket|augment items|socketed rune|corrupt(?:ion|ing)|modifiers? allowed|crafted modifier|can roll|modifier magnitudes|effect of (?:prefixes|suffixes)|transforms all`, 0, fixed(0.3, "Changes the item itself. Its worth depends on the item's other stats."))
	r(`in radius|radius to|notable passive|small passive|passive skill`, 0, fixed(0.6, "Its worth depends on the passives around the jewel socket."))
	r(`^used when`, 0, fixed(0.4, "Says when this goes off by itself."))
	r(`unblockable`, 0, fixed(0.3, "Enemies can't block your hits."))
	r(`chance to block`, 0, blocks)
	r(`weapon swap`, 0, fixed(0.2, "Only helps if you switch between two sets of weapons."))
	r(`culling`, 0, fixed(0.5, "Makes enemies easier to deal with."))
	r(`#% (?:reduced|less) (?:\w+ ){0,3}damage taken`, 0, fixed(0.5, "You take a little less damage."))
	r(`light radius|reflect|maximum quality|weapon range|\bgold\b|experience|\btribute|knockback|contributes? to`, 0, fixed(0, "Doesn't make your build stronger."))
	r(`presence area`, 0, func(p *profile, _ []string) (float64, string) {
		if w, _ := p.helps(0.8, "", "minion", "companion", "aura"); w > 0 {
			return math.Min(w, 0.6), "Your minions and auras work from further away."
		}
		return 0, "Doesn't make your build stronger."
	})
	r(`converted to (?:fire|cold|lightning|chaos|physical) damage|deal no .*damage`, 0, fixed(0.2, "Changes what type of damage you deal. Only good if your build plans for it."))
	r(`(?:strength|dexterity|intelligence) requirements?$|^convert #% of requirements`, 0, fixed(0, "Changes what you need to equip it. No help once you're wearing it."))
	r(`arcane surge on you`, 0, forTags(0.7, "spells", "spell"))
	r(`archon buffs on you`, 0, fixed(0.7, "Your skills use this."))
	r(`hitting you is unlucky`, 0, fixed(0.6, "Enemies hurt you less."))
	r(`chance to block`, 0, blocks)
	r(`augment socket|augment items|socketed rune|corrupt(?:ion|ing)|modifiers? allowed|crafted modifier|can roll|modifier magnitudes|effect of (?:prefixes|suffixes)|transforms all`, 0, fixed(0.3, "Changes the item itself. Its worth depends on the item's other stats."))
	r(`in radius|radius to|notable passive|small passive|passive skill`, 0, fixed(0.6, "Its worth depends on the passives around the jewel socket."))
	r(`(?:`+minionLine.String()+`).*(?:damage reduction|cannot be|against you|avoid|immun)`, 0, forTags(1, "minions", "minion", "companion"))
	// What enemies do to you, before the rules about what you do to them.
	r(`critical.*(?:against you|you take)|against you|\bon you\b|\bon self|enemies hitting you|no extra damage|immun|cannot be |unaffected|avoid|threshold|slowing potency|\bdebuffs on you|hindered`, 0, func(p *profile, m []string) (float64, string) {
		return 0.3, "Small help with staying alive."
	})
	r(`while (?:frozen|ignited|chilled|shocked|poisoned|bleeding)|\bground\b`, 0, fixed(0.2, "Only helps in a rare situation."))
	r(`(?:reduced|less) .*damage taken|damage reduction`, 0, fixed(0.5, "You take a little less damage."))
	r(`taken from .*(?:attacks|hits|projectiles|spells|critical)`, 0, fixed(0.4, "You take a little less damage."))
	r(`armour also applies|\barmour applies`, 0, func(p *profile, _ []string) (float64, string) {
		if strings.Contains(p.armour, "Armour") {
			return 1, "Your guide builds armour, so this protects you from elements too."
		}
		return 0.1, "Only works with a lot of armour."
	})
	r(`deflect`, 0, func(p *profile, _ []string) (float64, string) {
		if strings.Contains(p.armour, "Evasion") {
			return 1, "Your guide builds evasion, so this protects you more."
		}
		return 0.1, "Only works with a lot of evasion."
	})
	// Minions.
	r(`^allies in your presence deal #% increased damage`, 50, forTags(1.5, "minions or a party", "minion", "companion"))
	r(`^allies in your presence`, 0, forTags(1, "minions or a party", "minion", "companion"))
	r(`minion skill.*level|level of all (?:minion|companion)`, 1, func(p *profile, m []string) (float64, string) {
		return raises(p, "minion skills", "minion", "companion")
	})
	r(`^minions deal #% increased damage$|^minions have #% increased maximum life$`, 20, forTags(1.5, "minions", "minion", "companion"))
	r(`\bminions?\b|spectre|\bcompanions?\b|\bofferings?\b|command skill|reviv`, 0, forTags(1.5, "minions", "minion", "companion"))
	// Skill levels.
	r(`(?:level of|quality (?:of|to)) all skills`, 1, fixed(3, "Improves every skill you use."))
	r(`level of all (\w+) (?:spell |skill )*(?:skills|gems)`, 1, func(p *profile, m []string) (float64, string) {
		if strings.Contains(m[0], " spell skills") {
			var both []string // the skill has to be a spell of that type
			for _, s := range p.skills[m[1]] {
				if contains(p.skills["spell"], s) {
					both = append(both, s)
				}
			}
			if len(both) > 0 {
				return math.Max(1, 3*float64(len(both))/float64(max(p.total, 1))), "Raises the level of " + names(both) + "."
			}
			if len(p.skills[m[1]]) > 0 {
				return 0, "Only for " + m[1] + " spells, and you can use none yet."
			}
		}
		switch m[1] {
		case "elemental":
			return raises(p, "fire, cold and lightning skills", "fire", "cold", "lightning")
		}
		return raises(p, m[1]+" skills", m[1])
	})
	r(`^# to level of (.+) skills$`, 1, func(p *profile, m []string) (float64, string) {
		for _, group := range p.skills {
			for _, s := range group {
				if strings.ToLower(s) == m[1] {
					return 2, "Raises the level of " + s + "."
				}
			}
		}
		return 0, "Only for one skill, and your build doesn't use it now."
	})
	// Critical hits.
	r(`critical`, 0, func(p *profile, m []string) (float64, string) {
		switch {
		case contains(p.keystones, "Resolute Technique"):
			return 0, "Resolute Technique in your guide's tree stops you from landing critical hits."
		case strings.Contains(p.wants, "critical") || strings.Contains(p.text, "critical"):
			return 1.5, "Your build makes use of critical hits."
		case len(p.skills["attack"])+len(p.skills["spell"]) == 0:
			return 0, "Your minions do the damage, and this is only for your own hits."
		}
		return 0.4, "Small help. Your guide doesn't build critical hits."
	})
	// Resistances.
	r(`to (?:all )?maximum (?:\w+ )?resist`, 0, fixed(1.5, "Raises your resistance limit."))
	r(`to chaos resistance$`, 15, func(p *profile, m []string) (float64, string) {
		if contains(p.keystones, "Chaos Inoculation") {
			return 0.1, "Chaos Inoculation in your guide's tree already makes you immune to chaos damage."
		}
		return 0.7, "You take less chaos damage. It matters more later on."
	})
	r(`to (?:\w+ ){0,3}resistances?\b`, 25, fixed(1.2, "You take less damage of that type."))
	// Ailments and other effects on enemies.
	r(`(?:increased|more) damage over time`, 0, func(p *profile, _ []string) (float64, string) {
		for _, w := range []string{"poison", "bleed", "ignite", "damage over time", "damaging ailment"} {
			if strings.Contains(p.text, w) {
				return 1, "Your build deals damage over time."
			}
		}
		return 0.2, "Only for poison, bleeding, burning and the like, and your build hardly uses them."
	})
	r(`poison|bleed`, 0, fixed(1, "Your build uses this."))
	r(`corrupted blood|impale|anaemia|abyssal wasting`, 0, fixed(0.5, "Adds a little damage over time."))
	r(`ignite, shock and chill`, 0, forTags(0.5, "fire, cold and lightning skills", "fire", "cold", "lightning"))
	r(`ignite|flammab|burning`, 0, forTags(0.7, "fire skills", "fire"))
	r(`freeze|chill|frozen`, 0, forTags(0.7, "cold skills", "cold"))
	r(`\bshock|electrocut`, 0, forTags(0.7, "lightning skills", "lightning"))
	r(`ailment`, 0, forTags(0.5, "fire, cold and lightning skills", "fire", "cold", "lightning", "attack"))
	r(`withered|\bdecay`, 0, forTags(1, "chaos skills", "chaos"))
	r(`stun (?:duration|buildup)|\bpin |\bdaze|break .*armour|armour break|broken armour|crush|\bmaim|\bblind|immobilis|slow magnitude|debilitate|hinder|parried|\bparry|intimidat`, 0, fixed(0.5, "Makes enemies easier to deal with."))
	// Attacks.
	r(`#% increased .*accuracy`, 15, forTags(1, "attacks", "attack"))
	r(`accuracy`, 300, forTags(1, "attacks", "attack"))
	r(`attack and cast speed|skill speed`, 8, forTags(1.5, "attacks and spells", "attack", "spell"))
	r(`attack speed|reload`, 10, forTags(2, "attacks", "attack"))
	r(`.*leech.*`, 0, func(p *profile, m []string) (float64, string) {
		if w, why := heals(1, "")(p, m); w < 1 && strings.Contains(m[0], "life") {
			return w, why
		}
		if strings.Contains(m[0], "spell") {
			return p.helps(1, "spells", "spell")
		}
		return p.helps(1, "attacks", "attack")
	})
	r(`(?:life|mana) per (?:\w+ )?enemy hit`, 4, forTags(0.6, "attacks", "attack"))
	r(`^adds # to # (?:fire|cold|lightning|chaos) damage to spells`, 0, forTags(1.5, "spells", "spell"))
	r(`^adds # to # |added (?:\w+ )?damage`, 12, forTags(2, "attacks", "attack"))
	r(`elemental damage with attacks`, 25, func(p *profile, _ []string) (float64, string) {
		if p.elemental || len(p.skills["attack"]) == 0 {
			return p.helps(2, "attacks", "attack")
		}
		return 0.4, "Only helps once your weapon or gear adds fire, cold or lightning damage."
	})
	r(`attack damage|damage with (?:bow|crossbow|spear|mace|sword|axe|dagger|claw|flail|quarterstaff|quarterstaves|talisman|\w+ weapon)`, 25, forTags(2, "attacks", "attack"))
	r(`^#% increased (?:global )?physical damage$`, 30, func(p *profile, _ []string) (float64, string) {
		if w, _ := p.helps(2, "", "attack"); w > 0 {
			return w, "Helps your attacks."
		}
		return 0, "This only helps attacks, and your build has none."
	})
	// Damage.
	r(`(?:to|\+#% to) (fire|cold|lightning|chaos|physical) damage over time`, 0, func(p *profile, m []string) (float64, string) { return p.helps(1.5, m[1]+" skills", m[1]) })
	r(`(?:increased|more) (?:spell |global )?(fire|cold|lightning|chaos|physical) (?:spell )?damage|(fire|cold|lightning|chaos|physical) spell damage`, 20, func(p *profile, m []string) (float64, string) {
		return p.helps(2, m[1]+m[2]+" skills", m[1]+m[2])
	})
	r(`spell physical damage`, 20, forTags(2, "physical spells", "physical"))
	r(`(?:increased|more) spell damage`, 20, forTags(2, "spells", "spell"))
	r(`penetrat\w* #% (fire|cold|lightning|chaos)`, 0, func(p *profile, m []string) (float64, string) { return p.helps(1.5, m[1]+" skills", m[1]) })
	r(`gain #% of (?:elemental |\w+ )?damage as extra|gain #% of \w+ damage as`, 15, ownHits)
	r(`elemental damage|exposure|penetrat|elemental`, 0, func(p *profile, m []string) (float64, string) {
		if strings.Contains(m[0], "resist") {
			return 1, "You take less damage of that type."
		}
		return p.helps(1, "fire, cold and lightning skills", "fire", "cold", "lightning")
	})
	r(`cast speed`, 10, forTags(1.5, "spells", "spell"))
	r(`totem|\btraps?\b|grenade|hazard`, 0, forTags(1.2, "totems, traps, grenades and hazards", "totem", "trap", "grenade", "hazard"))
	r(`warcr`, 0, forTags(1, "warcries", "warcry"))
	r(`curse`, 0, forTags(1, "curses", "curse"))
	r(`herald|banner|\baura`, 0, forTags(1, "heralds, banners and auras", "herald", "banner", "aura"))
	r(`projectile|pierce|chain|fork|\barrows?\b|\bbolts?\b`, 0, forTags(1, "projectiles", "projectile"))
	r(`area of effect`, 0, forTags(0.7, "area skills", "area"))
	r(`skill effect duration`, 0, forTags(0.7, "skills that last a while", "duration"))
	r(`gain #% of .*damage as|damage gained as|damage as extra`, 15, ownHits)
	r(`(?:increased|more) (?:chaos )?damage over time`, 20, func(p *profile, _ []string) (float64, string) {
		if len(p.dots) > 0 {
			return 2 * math.Max(0.35, float64(len(p.dots))/float64(max(p.total, 1))), "Helps " + names(p.dots) + "."
		}
		for _, w := range []string{"poison", "bleed", "ignit"} {
			if strings.Contains(p.text, w) {
				return 0.8, "Helps the damage your skills leave on enemies."
			}
		}
		return 0, "Only for damage over time, and your build has none."
	})
	r(`unholy might`, 0, forTags(1, "attacks and spells", "attack", "spell"))
	r(`(?:increased|more) (?:\w+ )?damage\b|deal .*damage|damage with hits|damage .*lucky`, 20, func(p *profile, _ []string) (float64, string) {
		return p.helps(1, "your own attacks and spells", "attack", "spell")
	})
	r(`^trigger |to trigger |, triggers `, 0, fixed(0.6, "Sets off an extra skill by itself."))
	r(`cooldown`, 0, fixed(0.3, "Small help for skills with a cooldown."))
	r(`\brage\b|glory|combo|volatil|charge.*(?:power|frenzy|endurance)|(?:power|frenzy|endurance) charge|infusion|archon|remnant|\bseal|shapeshift|energy$|\bbells?\b|shades?\b|darkness|ice crystal|\bmarks?\b|invocat|invoked|fissure|aftershock|\bslams?\b|\bstrikes?\b|trigger skills|meta skill`, 0, fixed(1, "Your skills use this."))
	r(`trigger`, 0, fixed(0.4, "An extra effect that sets itself off."))
	// Staying alive.
	r(`taken from mana before life`, 0, func(p *profile, _ []string) (float64, string) {
		if contains(p.keystones, "Blood Magic") {
			return 0, "Blood Magic in your guide's tree removes your mana."
		}
		if contains(p.keystones, "Chaos Inoculation") {
			return 0, "Only until you take Chaos Inoculation, which your guide's tree has. It sets your life to 1."
		}
		return 0.5, "Mana soaks up some of the damage you take."
	})
	r(`.*recoup.*`, 0, heals(0.6, "Heals you a little."))
	r(`you count as on low life`, 0, func(p *profile, _ []string) (float64, string) {
		if p.low {
			return 1, "Your guide keeps you on low life, and this makes that easier."
		}
		return 0.2, "Only for builds that use low life."
	})
	life := func(p *profile, m []string) (float64, string) {
		if contains(p.keystones, "Chaos Inoculation") {
			return 0.3, "Only until you take Chaos Inoculation, which your guide's tree has. It sets your life to 1."
		}
		return 2, "You survive more. Good on any item."
	}
	r(`^#% (?:increased|more) maximum life\b`, 8, life)
	r(`^# to maximum life\b`, 60, life)
	r(`^# life regeneration per second`, 10, heals(0.6, "Heals you slowly between fights."))
	r(`.*(?:life regen|regenerate #|life recovery|recover # life|life when used|recovers? .*life).*`, 0, heals(0.6, "Heals you a little."))
	r(`(?:recover|gain|grants) .*life.*(?:\bkill|dies|\bhit|block)|life (?:per|on)\b`, 0, heals(0.6, "Heals you as you fight."))
	r(`^#% (?:increased|more) maximum mana\b`, 15, moreMana)
	r(`maximum mana$|^# to maximum mana per`, 40, moreMana)
	r(`mana$|mana .*(?:\bkill|dies|block|\bhit|when used)|(?:recover|gain|grants) .*mana`, 0, func(p *profile, m []string) (float64, string) {
		if contains(p.keystones, "Blood Magic") {
			return 0, "Blood Magic in your guide's tree removes your mana."
		}
		if strings.Contains(p.wants, "mana") {
			return 0.4, "Lets you use skills longer."
		}
		return 0.3, "Lets you use skills a little longer."
	})
	r(`armour|evasion|energy shield|defences`, 40, func(p *profile, _ []string) (float64, string) { return 0, "" }) // readLine fills this in
	r(`block`, 0, blocks)
	r(`(?:reduced|less) .*damage taken|damage reduction|damage taken|taken as|fortif|damage from hits`, 0, fixed(0.5, "You take a little less damage."))
	// Everything else.
	r(`to spirit|increased spirit\b`, 20, spirit)
	r(`^spirit: #`, 150, spirit)
	r(`movement speed penalty`, 0, fixed(0.5, "You slow down less while using skills."))
	r(`dodge roll|sprint`, 0, fixed(0.4, "Helps you get out of danger."))
	r(`movement speed`, 20, fixed(3, "You move faster. One of the best stats while levelling."))
	r(`mana cost|cost efficiency|skills cost|cost of|less mana`, 0, fixed(0.6, "Your skills cost less."))
	r(`mana regen`, 30, func(p *profile, _ []string) (float64, string) {
		if contains(p.keystones, "Blood Magic") {
			return 0, "Blood Magic in your guide's tree removes your mana."
		}
		if k := p.manaMatters(); k != "" {
			return 1, "Your guide uses " + k + ", so mana matters more than usual."
		}
		return 0.35, "Handy if you often run out of mana. It doesn't make you stronger or harder to kill."
	})
	r(`reservation`, 0, forTags(1, "spirit skills", "persistent"))
	r(`requirements?\b`, 0, fixed(0.2, "Easier to equip. No help once you're wearing it."))
	r(`attributes$|attributes per socket|strength and|dexterity and`, 10, fixed(0.8, "Helps you meet the needs of gear and gems."))
	r(`(strength|dexterity|intelligence)`, 15, func(p *profile, m []string) (float64, string) {
		armour := map[string]string{"strength": "Armour", "dexterity": "Evasion", "intelligence": "Energy Shield"}[m[1]]
		gives := map[string]string{"strength": "a little life", "dexterity": "a little accuracy", "intelligence": "a little mana"}[m[1]]
		switch {
		case strings.Contains(p.armour, armour):
			return 0.6, "Gives " + gives + ", and the " + strings.ToLower(armour) + " gear in your guide needs it."
		case m[1] == "dexterity" && len(p.skills["attack"]) == 0:
			return 0.1, "Gives accuracy, which only attacks use. Only worth it if a gem or item needs dexterity."
		}
		return 0.4, "Gives " + gives + ". Mostly for gear and gems that need it."
	})
	r(`rarity|quantity`, 15, fixed(0.3, "Better loot, but it doesn't make you stronger."))
	r(`flask|charm|\bcharges?\b|recovery|recovered|\bduration$|instantly|\bused\b|on use|\bused?\b.*effect`, 0, fixed(0.4, "Small help from your flasks and charms."))
	r(`onslaught|tailwind`, 0, fixed(0.8, "Short bursts of speed."))
	return
}()

var (
	localDefence = regexp.MustCompile(`^#% increased (?:armour|evasion|energy shield)(?:(?:, | and )(?:armour|evasion|energy shield))*$|^# to (?:armour|evasion|maximum energy shield|energy shield)$`)
	localWeapon  = regexp.MustCompile(`^adds # to # \w+ damage$|^#% increased physical damage$|^#% increased attack speed$|^# to # \w+ damage$|^#% increased reload speed$`)
	addsElement  = regexp.MustCompile(`(?:fire|cold|lightning|elemental) damage`)
	inflicts     = regexp.MustCompile(`#% (?:increased )?chance to (?:inflict bleeding|cause bleeding|poison)`)
	enemyDoes    = regexp.MustCompile(`taken from|\bon you\b|immunity|^(?:you )?cannot be|\bavoid|damage taken\b|^removes .*use|block projectile|enemies hitting you|^used when`)
	youDo        = regexp.MustCompile(`arcane surge|archon|you inflict`)
	healsLife    = regexp.MustCompile(`as life|life leech|leech life|life per (?:\w+ )?enem|life (?:gained|regen|recover|flask)|(?:regenerate|recover|gain|grants) #%? (?:of )?(?:your )?(?:maximum )?life|amount of life`)
	healsMana    = regexp.MustCompile(`as mana|mana leech|leech mana|mana (?:recover|flask)|amount of mana`)
	notSkills    = strings.NewReplacer("attack and cast speed", "skill speed", "culling strike", "culling", "non-channelling", "other")
	slotPrefix   = regexp.MustCompile(`^[A-Z][A-Za-z, ]+: `)
)

var (
	aboutYou   = regexp.MustCompile(`taken from|\bon you\b|^(?:you )?cannot be |\bimmun|\bavoid|against you|hitting you|(?:reduced|less) .*damage taken|damage reduction|^removes .*(?:burning|curses)|^used when`)
	minionLine = regexp.MustCompile(`^(?:your |undead |persistent |temporary )*(?:allies in your presence|minions?|companions?|spectres?)\b|increased minion |more minion `)
	plainNo    = regexp.MustCompile(`^(?:A special case|Doesn't make|Changes what you need|Resolute)`)
	perThing   = regexp.MustCompile(`\bfor each\b|\bper (?:#|level|charm|strength|dexterity|intelligence|undead|minion|soul|power|frenzy|endurance|socket|equipped|curse|poison)`)
	lifeState  = regexp.MustCompile(`(?:when|while|if|used) .*\bon (low|full) life`)
)

// ownOnly names the gates that ask about your own skills, so a line about minions skips them.
var ownOnly = map[string]bool{"attacks": true, "spells": true, "melee attacks": true, "projectiles": true, "strike skills": true, "fire skills": true, "cold skills": true,
	"lightning skills": true, "chaos skills": true, "physical skills": true, "poison": true, "bleeding": true, "skills that stun, pin or break armour": true}

// defence credits armour, evasion and energy shield by what the guide's own gear has.
func (p *profile) defence(t string) (float64, string) {
	var has, want []string
	t = strings.ReplaceAll(strings.ReplaceAll(t, "body armour", ""), "item armour", "")
	for _, k := range []string{"Armour", "Evasion", "Energy Shield"} {
		if strings.Contains(t, strings.ToLower(k)) || strings.Contains(t, "defences") {
			has = append(has, k)
		}
		if strings.Contains(p.armour, k) {
			want = append(want, strings.ToLower(k))
		}
	}
	for _, k := range has {
		if strings.Contains(p.armour, k) {
			return 1.5, "Your guide builds " + strings.ToLower(k) + "."
		}
	}
	if len(want) == 0 {
		return 0.6, "You take less damage."
	}
	return 0.3, "A little protection. Your guide builds " + strings.Join(want, " and ") + " instead."
}

// useless explains why healing does nothing with a keystone from the guide's tree.
func (p *profile) useless(t string) string {
	life, mana, others := healsLife.MatchString(t), healsMana.MatchString(t), strings.Contains(t, "minion") || strings.Contains(t, "allies") || strings.HasPrefix(t, "enem") || strings.HasPrefix(t, "lose")
	switch {
	case others || life && mana:
	case life && !strings.Contains(t, "energy shield") && contains(p.keystones, "Chaos Inoculation"):
		return "Chaos Inoculation in your guide's tree sets your life to 1, so there's nothing to heal."
	case mana && contains(p.keystones, "Blood Magic"):
		return "Blood Magic in your guide's tree removes your mana."
	}
	return ""
}

// readLine says what one stat does for the build, apart from anything the guide asks for by name.
func (p *profile) readLine(mod string, share float64) Line {
	l := Line{Text: mod}
	t, v := template(mod)
	if !defence.MatchString(mod) {
		t, v = template(slotPrefix.ReplaceAllString(mod, "")) // a rune names the gear it goes in
	}
	reads := func(re *regexp.Regexp) bool { return re.MatchString(t) }
	var passed []string
	theirs := minionLine.MatchString(t) && !strings.Contains(t, "affect you")
	// What enemies do to you doesn't depend on your skills.
	helpful := theirs || !aboutYou.MatchString(t) && (!enemyDoes.MatchString(t) || youDo.MatchString(t))
	for i := range statRules { // drawbacks and special cases don't depend on your skills
		if r := statRules[i]; reads(r.re) {
			w, why := r.say(p, r.re.FindStringSubmatch(t))
			if w < 0 && !theirs || w == 0 && plainNo.MatchString(why) {
				helpful = false
			}
			break
		}
	}
	if why := p.useless(t); why != "" && !p.likes[t] {
		l.Level, l.Why = "none", why
		return l
	}
	gated := notSkills.Replace(t)
	for i := range gates {
		g := &gates[i]
		if !helpful || p.likes[t] || !g.re.MatchString(gated) || theirs && ownOnly[g.what] { // the guide knows best
			continue
		}
		switch now, later := g.open(p); {
		case now:
			passed = append(passed, g.what)
		case later:
			l.Level, l.Why = "some", "Not yet. It's for "+g.what+", which you'll use at a higher level."
			l.credit = 0.2
			return l
		case p.attacker && inflicts.MatchString(t) && !strings.Contains(t, "spell") && !strings.Contains(t, "minion"):
			l.Level, l.Why, l.credit = "some", "Adds a little damage over time to your hits.", 0.3
			return l
		default:
			l.Level, l.Why = "none", "Only for "+g.what+", and your build has none."
			return l
		}
	}
	for _, r := range statRules {
		m := r.re.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		w, why := r.say(p, m)
		full := r.full
		if why == "" {
			w, why = p.defence(t)
			if !strings.Contains(t, "energy shield") {
				full = 80 // armour and evasion come in bigger numbers
			}
			if defence.MatchString(mod) {
				full *= 3 // and an item's total is bigger than one stat
			} else if strings.HasPrefix(t, "#%") {
				full = 40
			}
		}
		if own := p.guideWeight(mod); p.likes[t] && own > w && (own > 1 || w <= 0) {
			w, why = own, "Your guide wants this on your other gear."
		}
		l.Why, l.credit, l.Rank = why, math.Max(w, -2), rankOf(w)
		if strings.Contains(t, "all elements") {
			v *= 3 // it counts once for each
		}
		if perThing.MatchString(t) { // the number on the line isn't what you end up with
			full, l.credit = 0, math.Min(l.credit, 0.6)
		}
		if full > 0 && w > 0 && v > 0 {
			size := v / (full * share)
			if strings.Contains(t, "level of all") {
				size = math.Min(v, 2)
			}
			most := 2.0
			if w < 1 {
				most = 1 // a lot of a minor stat is still minor
			}
			l.credit = w * math.Min(size, most)
			if size < 0.5 && w >= 0.5 {
				l.Why += " This is a small amount."
			}
		}
		if m := lifeState.FindStringSubmatch(t); m != nil && l.credit > 0 && (m[1] == "low") != p.low {
			l.credit = math.Min(l.credit, 0.3)
			if l.Why = "Only works while your life is " + m[1] + "."; p.low {
				l.Why += " Your guide keeps it low."
			}
		}
		switch {
		case w < 0:
			l.Level = "bad"
		case l.credit >= 0.7:
			l.Level = "good"
			if l.Rank == 1 {
				l.Level = "some"
			}
		case l.credit >= 0.15:
			l.Level = "some"
		default:
			l.Level = "none"
			l.Rank = 0
		}
		return l
	}
	if k := keystone(mod); k != nil {
		l.Level, l.Why = "unknown", "Gives you the keystone "+k.Name+": "+strings.Join(k.Stats, ". ")+". It changes how the build works, so read it first."
		if contains(p.keystones, k.Name) {
			l.Level, l.Why, l.credit = "good", "Gives you "+k.Name+", which your guide's tree also takes.", 1
		}
		return l
	}
	if len(passed) > 0 {
		l.Rank = 2
		l.Level, l.Why, l.credit = "some", "A special effect for "+passed[0]+", which you use.", 0.7
		return l
	}
	l.Level, l.Why = "unknown", "A special effect I can't score. Read it and decide for yourself."
	return l
}
