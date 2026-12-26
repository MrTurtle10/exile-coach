package main

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// statNames are common stats, each with a normal roll, to show which of them matter to a build.
var statNames = []struct{ name, mod string }{
	{"Skill levels", "+1 to Level of all Skills"}, {"Minion skill levels", "+1 to Level of all Minion Skills"}, {"Movement speed (boots)", "20% increased Movement Speed"},
	{"Life", "+60 to maximum Life"}, {"Energy shield", "+40 to maximum Energy Shield"}, {"Armour", "+80 to Armour"}, {"Evasion", "+80 to Evasion Rating"},
	{"Spell damage", "25% increased Spell Damage"}, {"Chaos damage", "25% increased Chaos Damage"}, {"Fire damage", "25% increased Fire Damage"}, {"Cold damage", "25% increased Cold Damage"},
	{"Lightning damage", "25% increased Lightning Damage"}, {"Physical damage", "35% increased Physical Damage"}, {"Added attack damage", "Adds 10 to 16 Physical Damage to Attacks"},
	{"Minion damage", "Minions deal 25% increased Damage"}, {"Cast speed", "12% increased Cast Speed"}, {"Attack speed", "12% increased Attack Speed"}, {"Accuracy", "+300 to Accuracy Rating"},
	{"Critical hits", "25% increased Critical Hit Chance"}, {"Fire, cold and lightning resistance", "+30% to Fire Resistance"}, {"Chaos resistance", "+15% to Chaos Resistance"},
	{"Spirit", "+30 to Spirit"}, {"Mana", "+60 to maximum Mana"}, {"Mana regeneration", "40% increased Mana Regeneration Rate"}, {"Life regeneration", "10 Life Regeneration per second"},
	{"Strength", "+15 to Strength"}, {"Dexterity", "+15 to Dexterity"}, {"Intelligence", "+15 to Intelligence"}, {"Item rarity", "15% increased Rarity of Items found"}, {"Stun threshold", "+100 to Stun Threshold"},
}

type priority struct {
	Name, Why string
	Rank      int
	Damage    float64 `json:",omitempty"` // percent, calculated for your main skill
	Survival  float64 `json:",omitempty"`
	weight    float64
}

// priorities ranks the common stats for your build at this level, the most important first.
func (a *App) priorities() []priority {
	i := a.stageIndex()
	if i < 0 {
		return nil
	}
	p := newProfile(a.S.Build, i, a.S.Worn, a.level())
	out, counted := []priority{}, a.counted()
	for _, s := range statNames {
		l := p.readLine(s.mod, 1)
		x := priority{Name: s.name, Why: l.Why, Rank: l.Rank, weight: l.credit}
		if g, ok := a.sums.stats[s.mod]; ok && counted {
			x.useNumbers(g, a.sums.life[s.mod])
		}
		if s.mod == anyResist && counted && a.endgame {
			x.resists(a.sums.numbers.Stats)
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(x, y int) bool {
		return out[x].Rank > out[y].Rank || out[x].Rank == out[y].Rank && out[x].weight > out[y].weight
	})
	return out
}

// onWeapon are the stats of statNames that act on the weapon alone when they are on one.
var onWeapon = []string{"35% increased Physical Damage", "12% increased Attack Speed", "25% increased Critical Hit Chance"}

const anyResist = "+30% to Fire Resistance"

var (
	flat = regexp.MustCompile(`^\+\d+ to |^Adds |^\d+ Life Regen`)
	low  = []string{"Fire", "Cold", "Lightning"}
)

// rollAt is a stat of statNames as an item for your level could have it. Those show flat numbers for about level 50, and
// next to the little life you have at the start they would look far too good. A resistance counts for the lowest you have.
func rollAt(mod string, level int, stats map[string]float64) string {
	if mod == anyResist {
		worst := slices.MinFunc(low, func(a, b string) int {
			return cmp.Compare(stats[strings.ToLower(a)+"Res"], stats[strings.ToLower(b)+"Res"])
		})
		return strings.Replace(mod, "Fire", worst, 1)
	}
	if !flat.MatchString(mod) || strings.Contains(mod, "Level of") || strings.Contains(mod, "Spirit") || level <= 0 {
		return mod
	}
	return number.ReplaceAllStringFunc(mod, func(n string) string {
		v, _ := strconv.ParseFloat(n, 64)
		return strconv.Itoa(max(1, int(math.Round(v*min(1, max(0.15, float64(level)/50))))))
	})
}

// resists says how urgent resistances are once the campaign is over and the whole penalty counts.
func (p *priority) resists(stats map[string]float64) {
	worst, name := 1000.0, ""
	for _, r := range low {
		if v := stats[strings.ToLower(r)+"Res"]; v < worst {
			worst, name = v, strings.ToLower(r)
		}
	}
	switch {
	case worst >= 75:
		p.Rank, p.Why = 1, "You have enough of all three now"
	case worst < 60:
		p.Rank, p.Why = 3, fmt.Sprintf("Your %s resistance is only %.0f%%. Maps are made for 75%%", name, worst)
	}
}

// useNumbers lets the calculated effect decide where there is one. The rest keeps the judgement from the guide,
// because the calculator can't tell what movement speed or spirit is worth to you.
func (p *priority) useNumbers(skills []gain, survival float64) {
	guide := p.Rank
	p.Survival = tidy(max(0, survival)) // more life never hurts, even where the average of all hits says so
	best, skill := 0.0, ""
	for i, g := range skills {
		worth := g.percent
		if i > 0 { // your most important skill counts double
			worth /= 2
		}
		if worth > best {
			best, skill, p.Damage = worth, g.name, tidy(g.percent)
		}
	}
	switch top := max(best, p.Survival); {
	case best > 0 && best >= p.Survival:
		p.Why = fmt.Sprintf("%s would deal %.0f%% more damage", skill, p.Damage)
	case top > 0:
		p.Why = fmt.Sprintf("You could take about %.0f%% more damage", p.Survival)
	case damageStat.MatchString(p.Name) && len(skills) > 0 && p.Rank > 1: // a skill without a number, or one you get later
		p.Rank, p.Why = 1, "It does nothing for the damage I can count now, but your guide has a use for it"
	case damageStat.MatchString(p.Name) && len(skills) > 0:
		p.Rank, p.Why = 0, "It does nothing for the skills you use now"
	}
	switch { // a small effect lowers a damage stat. Staying alive is worth what the guide thinks, or a little more
	case best >= 12:
		p.Rank = 3
	case best >= 4:
		p.Rank = 2
	case best >= 2:
		p.Rank = min(max(guide, 1), 2)
	case best > 0:
		p.Rank = 1
	}
	switch {
	case p.Survival >= 12:
		p.Rank = max(p.Rank, min(guide+1, 3))
	case p.Survival >= 4:
		p.Rank = max(p.Rank, guide, min(guide+1, 2))
	case p.Survival > 0:
		p.Rank = max(p.Rank, guide)
	}
	p.weight += best / 10
}

var damageStat = regexp.MustCompile(`damage$|^Accuracy|^Critical`)
