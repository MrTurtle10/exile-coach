package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// three holds strength, dexterity and intelligence, in the game's order.
type three [3]float64

var attrNames = [3]string{"Strength", "Dexterity", "Intelligence"}

// startsWith is what each class has before any gear or passives. From Path of Building 2's tree.
var startsWith = map[string]three{"Ranger": {7, 15, 7}, "Huntress": {7, 15, 7}, "Warrior": {15, 7, 7}, "Mercenary": {11, 11, 7}, "Duelist": {11, 11, 7},
	"Druid": {11, 7, 11}, "Witch": {7, 7, 15}, "Sorceress": {7, 7, 15}, "Monk": {7, 11, 11}, "Shadow": {7, 11, 11}}

const (
	perPoint   = 5 // what one attribute point on the tree gives
	perSupport = 5 // what each support gem asks for, all of them added up
	lastLevel  = 90
	fromGear   = "gear" // the Set of a skill that comes with an item
)

var (
	givesAttr  = regexp.MustCompile(`^\+(\d+)(?:\([^)]*\))? to (all Attributes|(?:Strength|Dexterity|Intelligence)(?:(?:,| and) (?:Strength|Dexterity|Intelligence))*)\b`)
	moreAttr   = regexp.MustCompile(`^(\d+)(?:\([^)]*\))?% increased (Attributes|Strength|Dexterity|Intelligence)$`)
	scalesWith = regexp.MustCompile(`\bper (?:\d+ )?(Strength|Dexterity|Intelligence)\b`)
	anyHighest = regexp.MustCompile(`(?i)^Attribute Requirements of Gems can be satis\w+ by your highest Attribute`)
)

// sumAttrs adds up what lines of stats give: plain numbers, and percent.
func sumAttrs(lines []string, plus, percent *three) {
	for _, l := range lines {
		if m := givesAttr.FindStringSubmatch(l); m != nil {
			n, _ := strconv.ParseFloat(m[1], 64)
			for k, name := range attrNames {
				if m[2] == "all Attributes" || strings.Contains(m[2], name) {
					plus[k] += n
				}
			}
		} else if m := moreAttr.FindStringSubmatch(l); m != nil {
			n, _ := strconv.ParseFloat(m[1], 64)
			for k, name := range attrNames {
				if m[2] == "Attributes" || m[2] == name {
					percent[k] += n
				}
			}
		}
	}
}

func total(plus, percent three) (out three) {
	for k := range out {
		out[k] = math.Floor(plus[k] * (1 + percent[k]/100))
	}
	return
}

// gemAttr is what a skill gem asks of one attribute at a character level. The formula is Path of Building 2's.
func gemAttr(level int, share float64) float64 {
	if share == 0 {
		return 0
	}
	n := math.Round((5+float64(level-3)*1.7)*math.Pow(share/100, 0.9)) + 4
	if n < 8 {
		return 0
	}
	return n
}

// attrNeed is the most that anything asks of one attribute, and what asks for it.
type attrNeed struct {
	N    float64
	From []string
	verb string
}

func (n *attrNeed) raise(v float64, from string) {
	switch {
	case v > n.N:
		*n = attrNeed{v, []string{from}, "needs"}
	case v == n.N && v > 0 && n.verb != "together need" && !contains(n.From, from):
		n.From, n.verb = append(n.From, from), "need"
	}
}

func (n attrNeed) text() string {
	l := n.From
	if len(l) > 3 {
		l = append(slices.Clone(l[:2]), fmt.Sprintf("%d more", len(l)-2))
	}
	return fmt.Sprintf("%s %s %.0f", listed(l), n.verb, n.N)
}

// listed joins names as a person would.
func listed(l []string) string {
	who := strings.Join(l, ", ")
	if i := strings.LastIndex(who, ", "); i >= 0 {
		who = who[:i] + " and " + who[i+2:]
	}
	return who
}

// needsAt is what a stage's gems and gear ask for at a level. Things you can't use yet at that level don't count.
// wanted picks which gems and gear count, by name.
func (s Stage) needsAt(level int, wanted func(name string) bool) (out [3]attrNeed) {
	var together three
	var supports [3][]string
	for _, g := range s.Gems {
		if opensAt(g.Name) > level || !wanted(g.Name) {
			continue
		}
		at := 1
		if n := gemCap(level); n > 0 {
			at = gemNeeds[n-1] // the highest level the gem can have now
		}
		for k, share := range gemKinds[g.Name].Needs {
			if g.Set != fromGear { // the item asks for attributes then, not the skill
				out[k].raise(gemAttr(at, share), g.Name)
			}
		}
		for _, x := range g.Supports {
			for k, share := range gemKinds[x].Needs {
				if share > 0 && gemKinds[x].Kind == "support" && wanted(x) {
					together[k] += perSupport
					if !contains(supports[k], x) {
						supports[k] = append(supports[k], x)
					}
				}
			}
		}
	}
	for _, g := range s.Gear {
		name := g.Name
		if u, ok := trade.Uniques[name]; ok && g.Unique {
			name, _ = u[0].(string)
		}
		if b := bases[name]; b.Level <= level && wanted(g.Name) {
			for k, n := range b.Needs {
				out[k].raise(n, g.Name)
			}
		}
	}
	for k, n := range together {
		if n > out[k].N {
			verb := "together need"
			if n == perSupport {
				verb = "needs"
			}
			out[k] = attrNeed{n, supports[k], verb}
		}
	}
	return
}

// goal is the stage the points should serve in the end: the first one after the campaign, since later ones are often
// other setups, or simply the last.
func (b *Build) goal(from int) int {
	for i := max(from, 0); i < len(b.Stages); i++ {
		if b.Stages[i].Act == 0 && b.Stages[i].Level == 0 {
			return i
		}
	}
	return len(b.Stages) - 1
}

func (b *Build) goalLevel(i int) int {
	if s := b.Stages[i]; s.Act > 0 {
		return int(stageEnd(s))
	}
	return lastLevel
}

func (s Stage) allPoints() []string { return slices.Concat(s.Main, s.Set1, s.Set2, s.Ascend) }

func isAttr(id string) bool { return passives[id].Kind == "attribute" }

// mainAttr is the attribute that points go to when nothing asks for another one: what the build's skills need most.
func (b *Build) mainAttr() int {
	usual := max(0, slices.Index(attrNames[:], mainAttribute[b.Class]))
	if len(b.Stages) == 0 {
		return usual
	}
	s := b.Stages[b.goal(0)]
	var w three
	for i, g := range s.Gems {
		for k, share := range gemKinds[g.Name].Needs {
			w[k] += share / float64(i+1) // guides list the main skill first
		}
	}
	lines := []string{}
	for _, id := range s.allPoints() {
		_, st := passiveFor(id, b.Class, b.Ascendancy)
		lines = append(lines, st...)
	}
	for _, g := range s.Gear {
		lines = append(lines, g.Mods...)
	}
	for _, l := range lines {
		if m := scalesWith.FindStringSubmatch(l); m != nil {
			w[slices.Index(attrNames[:], m[1])] += 100
		}
	}
	best := usual
	for k := range w {
		if w[k] > w[best] {
			best = k
		}
	}
	return best
}

// attrAdvice is what to pick on one attribute point.
type attrAdvice struct{ Pick, Why string }

type attrRow struct {
	Name         string
	Points       int     // how many of the build's attribute points go here in the end
	Have         float64 // now
	Need         float64 // in the end
	From         string  // what asks for it in the end
	Short, Brief string  // what is missing now. Brief is for things the guide drops later
}

type attrPlan struct {
	ByID map[string]attrAdvice
	Rows []attrRow
	Free int // points that no requirement asks for
}

// attrState is what is known about the player. Without one, the plan is for a new character.
type attrState struct {
	level int
	stage int
	done  func(string) bool   // points taken
	took  func(string) string // what was picked on a taken point
	worn  []string            // the stats of the gear worn now
	held  []string            // every point held, since some may not be in the guide
	own   []Gem               // skills and supports the player added, which count for what is short now
}

// attributes plans every attribute point. First it works out how many of each the final setup needs. Then it goes through
// the points in the guide's order and brings forward what you are about to be short of. Needs that the final setup
// doesn't have get no points, because gear can cover them until they go away.
func (b *Build) attributes(p attrState) attrPlan {
	out := attrPlan{ByID: map[string]attrAdvice{}}
	if p.stage < 0 || p.stage >= len(b.Stages) {
		return out
	}
	goal, main := b.goal(p.stage), b.mainAttr()
	end := b.Stages[goal]
	stats := func(id string, plus, percent *three) {
		_, st := passiveFor(id, b.Class, b.Ascendancy)
		sumAttrs(st, plus, percent)
	}
	chosen := func(id string) string {
		if n := end.Picks[id]; n != "" {
			return n
		}
		for _, s := range b.Stages[p.stage:] {
			if n := s.Picks[id]; n != "" {
				return n
			}
		}
		return ""
	}

	// What stays until the end. A support counts as the same one at a higher tier.
	kept := map[string]bool{}
	kind := func(name string) string {
		if f := gemKinds[name].Family; f != "" {
			return f
		}
		return name
	}
	for _, g := range end.Gems {
		kept[g.Name] = true
		for _, x := range g.Supports {
			kept[kind(x)] = true
		}
	}
	for _, g := range end.Gear {
		kept[g.Name] = true
	}
	all := func(string) bool { return true }
	lasts := func(name string) bool { return kept[name] || kept[kind(name)] }
	brief := func(name string) bool { return !lasts(name) }

	// What the final setup needs, and how many points that takes.
	plus, percent := startsWith[b.Class], three{}
	inGoal, slots, highest := map[string]bool{}, 0, false
	quota := [3]int{}
	for _, id := range end.allPoints() {
		if inGoal[id] {
			continue
		}
		inGoal[id] = true
		if !isAttr(id) {
			stats(id, &plus, &percent)
			_, st := passiveFor(id, b.Class, b.Ascendancy)
			highest = highest || slices.ContainsFunc(st, anyHighest.MatchString)
			continue
		}
		slots++
	}
	for _, g := range end.Gear {
		sumAttrs(g.Mods, &plus, &percent)
	}
	level := b.goalLevel(goal)
	last := end.needsAt(level, all)
	if highest { // the highest attribute counts for every gem
		noGems := end
		noGems.Gems = nil
		only := noGems.needsAt(level, all)
		only[main] = last[main]
		last = only
	}
	order := []int{main}
	for k := range attrNames {
		if k != main {
			order = append(order, k)
		}
	}
	missing := func(k int) float64 { return last[k].N - total(plus, percent)[k] }
	if missing(order[2]) > missing(order[1]) {
		order[1], order[2] = order[2], order[1]
	}
	cost := three{}
	for _, k := range order {
		cost[k] = math.Ceil(max(0, missing(k)) / (perPoint * (1 + percent[k]/100)))
	}
	left, spare := slots, slots
	if int(cost[0]+cost[1]+cost[2]) > slots {
		spare = slots / 2 // not everything fits. The small needs come first, because a gem you can't use at all is worse
	}
	for _, k := range []int{order[2], order[1]} {
		quota[k] = min(int(cost[k]), spare)
		spare -= quota[k]
		left -= quota[k]
	}
	quota[main] = min(int(cost[main]), left)
	left -= quota[main]
	quota[main] += left
	out.Free = left
	split := quota

	// What you have now.
	plus, percent = startsWith[b.Class], three{}
	sumAttrs(p.worn, &plus, &percent)
	give := func(id, name string) {
		k := slices.Index(attrNames[:], name)
		plus[k] += perPoint
		if !inGoal[id] {
			return // it gets refunded later, so it takes nothing from the final setup
		}
		for _, o := range append([]int{k}, order...) { // more of one than planned means less of another
			if quota[o] > 0 {
				quota[o]--
				return
			}
		}
	}
	taken, queue, seen := []string{}, [][2]any{}, map[string]bool{}
	lv := p.level
	for j := p.stage; j <= goal; j++ {
		for _, id := range slices.Concat(b.Stages[j].Main, b.Stages[j].Set1, b.Stages[j].Set2) {
			if seen[id] {
				continue
			}
			seen[id] = true
			if p.done(id) {
				taken = append(taken, id)
				continue
			}
			if contains(b.Stages[j].Main, id) {
				lv = min(lv+1, lastLevel)
			}
			queue = append(queue, [2]any{id, [2]int{lv, j}})
		}
	}
	for _, id := range p.held {
		if !seen[id] {
			taken = append(taken, id)
		}
	}
	for _, id := range taken {
		if isAttr(id) {
			name := p.took(id)
			out.ByID[id] = attrAdvice{Pick: name}
			give(id, name)
		} else {
			stats(id, &plus, &percent)
		}
	}
	have := total(plus, percent)
	here := b.Stages[p.stage]
	here.Gems = slices.Concat(here.Gems, notTwice(p.own, here.Gems))
	now, forNow := here.needsAt(p.level, lasts), here.needsAt(p.level, brief)
	for _, k := range order {
		row := attrRow{Name: attrNames[k], Points: split[k], Have: have[k], Need: last[k].N}
		if row.Need > 0 {
			row.From = last[k].text()
		}
		if now[k].N > have[k] {
			row.Short = now[k].text()
		} else if forNow[k].N > have[k] {
			row.Brief = forNow[k].text()
		}
		out.Rows = append(out.Rows, row)
	}

	for _, q := range queue {
		id, at := q[0].(string), q[1].([2]int)
		if !isAttr(id) {
			stats(id, &plus, &percent)
			continue
		}
		if n := chosen(id); n != "" {
			out.ByID[id] = attrAdvice{n, "Your guide picks this one."}
			give(id, n)
			continue
		}
		have := total(plus, percent)
		pick, why := main, ""
		find := func(level int, when string) bool {
			need := b.Stages[at[1]].needsAt(level, lasts)
			best, gap := -1, 0.0
			for _, k := range order {
				if g := need[k].N - have[k]; g > 0 && (quota[k] > 0 || !inGoal[id]) && (best < 0 || best != main && g > gap) {
					best, gap = k, g
				}
			}
			if best >= 0 {
				pick, why = best, fmt.Sprintf("%s%s. You have %.0f.", when, need[best].text(), have[best])
			}
			return best >= 0
		}
		if !find(at[0], "") && !find(min(at[0]+4, lastLevel), "Soon, ") {
			if quota[main] == 0 && inGoal[id] {
				for _, k := range order {
					if quota[k] > 0 && last[k].N > have[k] {
						pick = k
						break
					}
				}
			}
			if n := last[pick]; n.N > have[pick] {
				why = fmt.Sprintf("Your final setup needs %.0f. You have %.0f.", n.N, have[pick])
			} else {
				why = "Most of your skills use it, and nothing else is short."
			}
		} else if last[pick].N > 0 && p.level < level {
			why += fmt.Sprintf(" Your final setup needs %.0f.", last[pick].N)
		}
		out.ByID[id] = attrAdvice{attrNames[pick], why}
		give(id, attrNames[pick])
	}
	return out
}

// tookAttr is what you picked on a point you hold. The log doesn't say, so it's what you told the app, or else what the
// app suggested at the time.
func (a *App) tookAttr(id string) string {
	if n := a.S.Picked[a.S.Hero][id]; n != "" {
		return n
	}
	b := a.S.Build
	if i := a.stageIndex(); i >= 0 && b.Stages[i].Picks[id] != "" {
		return b.Stages[i].Picks[id]
	}
	return attrNames[b.mainAttr()]
}

// attrPlan plans the attribute points for the character on screen, and remembers the advice for points not taken yet.
func (a *App) attrPlan() attrPlan {
	b, i := a.S.Build, a.stageIndex()
	if i < 0 {
		return attrPlan{}
	}
	worn := []string{}
	for _, it := range a.S.Worn {
		worn = append(worn, it.Mods...)
	}
	slices.Sort(worn)
	held := []string{}
	for _, m := range []map[string]bool{a.alloc, a.S.Fixed} {
		for id := range m {
			if a.has(id) && !contains(held, id) {
				held = append(held, id)
			}
		}
	}
	slices.Sort(held)
	p := b.attributes(attrState{max(a.level(), 1), i, a.has, a.tookAttr, worn, held, a.ownGems()})
	if a.S.Hero != "" {
		if a.S.Picked == nil {
			a.S.Picked = map[string]map[string]string{}
		}
		if a.S.Picked[a.S.Hero] == nil {
			a.S.Picked[a.S.Hero] = map[string]string{}
		}
		for id, x := range p.ByID {
			if !a.has(id) {
				a.S.Picked[a.S.Hero][id] = x.Pick
			}
		}
	}
	return p
}

// notTwice leaves out a support of yours when the guide puts another tier of it in the same skill. A skill holds only one.
func notTwice(own, guide []Gem) (out []Gem) {
	for _, g := range own {
		i := slices.IndexFunc(guide, func(o Gem) bool { return o.Name == g.Name })
		if i >= 0 {
			g.Supports = slices.DeleteFunc(slices.Clone(g.Supports), func(s string) bool {
				return slices.ContainsFunc(guide[i].Supports, func(o string) bool { return family(o) == family(s) })
			})
		}
		out = append(out, g)
	}
	return
}

// attrText is the name and the text of an attribute point.
func (a *App) attrText(p attrPlan, id string) (string, []string) {
	if a.has(id) {
		return "Attribute: " + a.tookAttr(id), nil
	}
	if x, ok := p.ByID[id]; ok {
		return "Attribute: pick " + x.Pick, []string{x.Why}
	}
	return "Attribute", []string{"+5 to the one you pick"}
}

// attrView is the summary on the Points tab.
func (a *App) attrView(p attrPlan) obj {
	if len(p.Rows) == 0 || p.Rows[0].Points+p.Rows[1].Points+p.Rows[2].Points == 0 {
		return nil
	}
	return obj{"rows": p.Rows, "goal": a.S.Build.Stages[a.S.Build.goal(a.stageIndex())].Title}
}

// everyPick is the plan for a new character, for the game's Build Planner. Setups after the first endgame one count on their own.
func (b *Build) everyPick() map[string]attrAdvice {
	out := map[string]attrAdvice{}
	none := func(string) bool { return false }
	for i := range b.Stages {
		if i > 0 && i <= b.goal(0) {
			continue
		}
		for id, x := range b.attributes(attrState{1, i, none, nil, nil, nil, nil}).ByID {
			if _, ok := out[id]; !ok {
				out[id] = x
			}
		}
	}
	return out
}

// attrPoints are the attribute points you hold or can take next.
func (a *App) attrPoints() map[string]bool {
	out := map[string]bool{}
	for _, m := range []map[string]bool{a.alloc, a.S.Fixed} {
		for id := range m {
			if isAttr(id) && a.has(id) {
				out[id] = true
			}
		}
	}
	if i := a.stageIndex(); i >= 0 {
		st := a.S.Build.Stages[i]
		for _, id := range slices.Concat(a.next(mainPts, 3), a.nextHere(st.Set1), a.nextHere(st.Set2)) {
			if isAttr(id) {
				out[id] = true
			}
		}
	}
	return out
}
