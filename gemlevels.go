package main

import (
	"fmt"
	"maps"
	"strings"
)

// gemNeeds is the character level each gem level asks for. It's the same for every skill and spirit gem
// in the data of Path of Building 2. Support gems have no levels.
var gemNeeds = [...]int{1, 3, 6, 10, 14, 18, 22, 26, 31, 36, 41, 46, 52, 58, 64, 66, 72, 78, 84, 90}

// gemCap is the highest gem level a character can use.
func gemCap(level int) (n int) {
	for n < len(gemNeeds) && gemNeeds[n] <= level {
		n++
	}
	return
}

// ownLevel reads a cut gem's own level. The one written on it can include bonuses
// from gear, and the character level it asks for shows when it does.
func (g *copiedGem) ownLevel() int {
	if g.own > 0 {
		return g.own
	}
	if g.level > 0 && (g.written == 0 || gemCap(g.level) < g.written) {
		return gemCap(g.level)
	}
	return g.written
}

// noteGemLevel remembers how high a gem is.
func (a *App) noteGemLevel(name string, n int) {
	if n < 1 || n > len(gemNeeds) || !hasLevels(name) {
		return
	}
	if a.S.GemLevels == nil {
		a.S.GemLevels = map[string]map[string]int{}
	}
	if a.S.GemLevels[a.S.Hero] == nil {
		a.S.GemLevels[a.S.Hero] = map[string]int{}
	}
	a.S.GemLevels[a.S.Hero][name] = n
	if a.S.GemSeen == nil {
		a.S.GemSeen = map[string]map[string]int{}
	}
	if a.S.GemSeen[a.S.Hero] == nil {
		a.S.GemSeen[a.S.Hero] = map[string]int{}
	}
	a.S.GemSeen[a.S.Hero][name] = a.level()
}

// noteGemBonus remembers the levels your gear adds, so the app can show the same level as the game.
func (a *App) noteGemBonus(name string, n int) {
	if a.S.GemBonus == nil {
		a.S.GemBonus = map[string]map[string]int{}
	}
	if a.S.GemBonus[a.S.Hero] == nil {
		a.S.GemBonus[a.S.Hero] = map[string]int{}
	}
	a.S.GemBonus[a.S.Hero][name] = max(n, 0)
}

// opensAt is the character level from which you can use a gem at all. It's 1 when that isn't known.
func opensAt(name string) int {
	if t := gemKinds[name].Tier; hasLevels(name) && t > 0 && t <= len(gemNeeds) {
		return gemNeeds[t-1]
	}
	return 1
}

// gemWhen says when you can have a gem: now, later in this act, or after it.
func (a *App) gemWhen(name string) string {
	end := topLevel
	if !a.endgame {
		end = int(stageEnd(Stage{Act: max(a.act, 1)}))
	}
	switch opens := opensAt(name); {
	case opens <= a.level():
		return "now"
	case opens <= end:
		return "act"
	}
	return "later"
}

type laterGem struct{ Name, Tint, Text, Part string }

// laterGems lists the skills that only later parts of the guide use. It stays empty when you picked a part yourself,
// because that part may be one of several setups.
func (a *App) laterGems(i int) []laterGem {
	out := []laterGem{}
	if a.S.Stage >= 0 {
		return out
	}
	seen := map[string]bool{}
	for _, g := range a.S.Build.Stages[i].Gems {
		seen[g.Name] = true
	}
	for _, s := range a.S.Build.Stages[i+1:] {
		for _, g := range s.Gems {
			if !seen[g.Name] && !a.S.Gems[g.Name] {
				seen[g.Name] = true
				out = append(out, laterGem{g.Name, gemTint(g.Name), gemText[g.Name], s.Title})
			}
		}
	}
	return out
}

// gemTint is the kind of damage a gem's picture should be coloured for.
func gemTint(name string) string {
	for _, t := range []string{"chaos", "fire", "cold", "lightning", "plant", "physical"} {
		if contains(gemKinds[name].Tags, t) {
			return t
		}
	}
	return ""
}

func hasLevels(name string) bool {
	k := gemKinds[name]
	return k.Kind == "skill" || k.Kind == "spirit"
}

// levelOrder is what to level first. Guides often give the order for some parts only, so the last one
// given counts, without the gems you no longer use. With none at all, it's the order of the guide's setups.
func (a *App) levelOrder() (out []string, given bool) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	b := a.S.Build
	uses := func(name string) bool {
		return len(usesOf(b.Stages[i], func(n string) bool { return n == name })) > 0
	}
	for j := i; j >= 0 && len(out) == 0; j-- {
		for _, n := range b.Notes {
			if n.Stage == b.Stages[j].Title && strings.Contains(n.Heading, "Level Priority") && hasLevels(n.Text) && uses(n.Text) && !contains(out, n.Text) {
				out = append(out, n.Text)
			}
		}
	}
	given = len(out) > 0
	for _, g := range b.Stages[i].Gems {
		if hasLevels(g.Name) && !contains(out, g.Name) {
			out = append(out, g.Name)
		}
	}
	return
}

type levelRow struct {
	Name   string
	Level  int // the gem's own level, 0 when it isn't known
	Bonus  int // what your gear adds to it
	Have   bool
	Behind bool
	Gain   *float64 // how much more damage it deals at the highest level you can use now, in percent
	Old    bool     // you gained a few levels since the app saw it, so it may be higher by now
}

func (a *App) gemLevels() obj {
	level := a.level()
	order, given := a.levelOrder()
	if level == 0 || len(order) == 0 {
		return nil
	}
	top, gear := gemCap(level), a.granted()
	list := []levelRow{}
	for _, n := range order {
		x := levelRow{Name: n, Level: a.S.GemLevels[a.S.Hero][n], Bonus: a.S.GemBonus[a.S.Hero][n], Have: a.S.Gems[n]}
		x.Have = x.Have || x.Level > 0
		_, fixed := gear[n]
		x.Behind = x.Level > 0 && x.Level < top && !fixed
		x.Old = x.Have && x.Behind && level-a.S.GemSeen[a.S.Hero][n] >= 3
		if g, ok := a.sums.raises[n]; ok && x.Behind && a.counted() {
			x.Gain = &g
		}
		list = append(list, x)
	}
	v := obj{"top": top, "nextAt": 0, "list": list, "given": given, "needs": gemNeeds}
	if top < len(gemNeeds) {
		v["nextAt"] = gemNeeds[top]
	}
	return v
}

// raised copies a character with one gem at another level.
func raised(char obj, name string, level int) obj {
	c, gems := maps.Clone(char), []obj{}
	for _, g := range char["gems"].([]obj) {
		if g["name"] == name {
			g = maps.Clone(g)
			g["level"] = level
		}
		gems = append(gems, g)
	}
	c["gems"] = gems
	return c
}

// levelNext picks the gem to raise to level n: the first in the guide's order that you have and that is lower.
func (a *App) levelNext(n int, kind string) string {
	order, _ := a.levelOrder()
	gear := a.granted()
	for _, name := range order {
		if _, fixed := gear[name]; fixed {
			continue
		}
		have := a.S.GemLevels[a.S.Hero][name]
		if gemKinds[name].Kind == kind && (a.S.Gems[name] || have > 0) && have < n {
			return name
		}
	}
	return ""
}

// onGemLevel says when a new level lets your gems go up too.
func (a *App) onGemLevel(n int) {
	top := gemCap(n)
	if top == gemCap(n-1) || a.S.Build == nil {
		return
	}
	text := "Use uncut skill gems of level " + fmt.Sprint(top) + " on the gems you have."
	if first := a.levelNext(top, "skill"); first != "" {
		text = "Start with " + first + ". Use an uncut skill gem of level " + fmt.Sprint(top) + " on it."
	}
	a.alert("info", fmt.Sprintf("Your gems can now be level %d", top), text, false)
}
