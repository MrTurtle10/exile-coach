package main

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// GemReport says whether a gem belongs in the build right now.
type GemReport struct {
	Name, Verdict, Reason string
	Text                  string
	Setup                 []string // what to do with it
	Key                   string   `json:"key"` // the tick box F7 marks
	Other                 bool     // a skill the guide doesn't use, that you may use all the same
}

type copiedGem struct {
	name    string
	uncut   string // "skill", "spirit" or "support" for an uncut gem
	written int    // the level written on a cut gem
	level   int    // the uncut gem's level, or the level you need for a cut one
	own     int    // the level of the gem itself, when the text gives it apart from bonuses
	worn    bool   // copied from the Skills window, so you have it
}

var (
	uncutRe  = regexp.MustCompile(`(?im)^\s*Uncut (Skill|Spirit|Support) Gem(?: \(Level (\d+)\))?\s*$`)
	levelLn  = regexp.MustCompile(`(?m)^\s*Level:? (\d+)`)
	ownLvl   = regexp.MustCompile(`(?mi)^\s*(\d+) Levels? from Gem\b`)
	needsLvl = regexp.MustCompile(`(?m)^\s*Requires:? Level (\d+)`)
	gemLine  = regexp.MustCompile(`(?m)^\s*(?:Rarity: Gem|Item Class: [^\n]*Gems)\s*$`)
)

// parseGem reads a copied gem. It returns nil when the text is some other item.
func parseGem(text string) *copiedGem {
	text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "’", "'"))
	if len(text) > 20000 || !(strings.HasPrefix(text, "Item Class:") || strings.HasPrefix(text, "Rarity:")) {
		return nil
	}
	if m := uncutRe.FindStringSubmatch(text); m != nil {
		g := &copiedGem{uncut: strings.ToLower(m[1])}
		g.level, _ = strconv.Atoi(m[2])
		if l := levelLn.FindStringSubmatch(text); g.level == 0 && l != nil {
			g.level, _ = strconv.Atoi(l[1])
		}
		return g
	}
	if !gemLine.MatchString(text) {
		return nil
	}
	g := &copiedGem{}
	for _, line := range strings.Split(strings.Split(text, "--------")[0], "\n") {
		line = strings.TrimSpace(line)
		if _, ok := gemKinds[line]; ok {
			g.name = line
		} else if line != "" && !strings.Contains(line, ": ") && g.name == "" {
			g.name = line
		}
	}
	if m := levelLn.FindStringSubmatch(text); m != nil {
		g.written, _ = strconv.Atoi(m[1])
	}
	if m := ownLvl.FindStringSubmatch(text); m != nil {
		g.own, _ = strconv.Atoi(m[1])
	}
	g.worn = strings.Contains(strings.ToLower(text), "managed in the skills panel")
	if m := needsLvl.FindStringSubmatch(text); m != nil {
		g.level, _ = strconv.Atoi(m[1])
	}
	return g
}

type gemUse struct{ skill, support string } // support is empty for the skill itself

func (u gemUse) key() string {
	if u.support == "" {
		return u.skill
	}
	return u.skill + "+" + u.support
}

func (u gemUse) say() string {
	if u.support == "" {
		return u.skill
	}
	return u.support + ", in " + u.skill
}

func (u gemUse) tier() int {
	if u.support != "" {
		return gemKinds[u.support].Tier
	}
	return gemKinds[u.skill].Tier
}

func usesOf(st Stage, match func(string) bool) (out []gemUse) {
	for _, g := range st.Gems {
		if match(g.Name) {
			out = append(out, gemUse{g.Name, ""})
		}
		for _, s := range g.Supports {
			if match(s) {
				out = append(out, gemUse{g.Name, s})
			}
		}
	}
	return
}

func (a *App) setupFor(st Stage, uses []gemUse) (setup []string) {
	for _, u := range uses {
		if u.support != "" {
			setup = append(setup, "Socket it in "+u.skill)
			continue
		}
		for _, g := range st.Gems {
			if g.Name != u.skill {
				continue
			}
			if len(g.Supports) > 0 {
				setup = append(setup, "Supports: "+strings.Join(g.Supports, ", "))
			}
			if w := weaponSet(g.Set); w != "" {
				setup = append(setup, "Use it with weapon set "+w)
			}
		}
	}
	return
}

// missingFor lists the supports of a skill that you haven't ticked yet.
func (a *App) missingFor(st Stage, skill string) []string {
	var out []string
	for _, g := range st.Gems {
		for _, n := range g.Supports {
			if ok, _ := a.room(skill, n); ok && g.Name == skill && !a.S.Gems[skill+"+"+n] && !contains(out, n) {
				out = append(out, n)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return []string{"Still to socket in it: " + strings.Join(out, ", ")}
}

func (a *App) checkGem(g *copiedGem) error {
	i := a.stageIndex()
	if i < 0 {
		return errors.New("load a build first")
	}
	if g.uncut != "" {
		a.gem = a.judgeUncut(g, i)
	} else {
		if g.worn && hasLevels(g.name) {
			a.S.Gems[g.name] = true
		}
		a.gem = a.judgeGem(g, i)
		if own, top := g.ownLevel(), gemCap(a.level()); own > 0 && hasLevels(g.name) && top > 0 {
			a.noteGemLevel(g.name, own)
			a.noteGemBonus(g.name, g.written-own)
			a.judgeGemLevel(g, own, top)
			a.gem.Other = !a.S.Gems[g.name] && (a.gem.Verdict == "Skip" || a.gem.Verdict == "Done with it")
		}
	}
	a.alert("equip", a.gem.Verdict+": "+a.gem.Name, a.gem.Reason, true)
	return nil
}

// judgeGemLevel adds whether a gem can go up, in the levels the game's own window shows.
func (a *App) judgeGemLevel(g *copiedGem, own, top int) {
	r, bonus := a.gem, max(g.written-own, 0)
	raise := fmt.Sprintf("It's level %d and can be level %d now. Use an uncut %s gem of level %d on it.", own+bonus, top+bonus, gemKinds[g.name].Kind, top)
	if bonus > 0 {
		raise += fmt.Sprintf(" (Your gear adds %d to what the gem itself has.)", bonus)
	}
	switch {
	case r.Verdict == "You have it" && own < top:
		r.Verdict, r.Reason = "Level it up", raise
	case r.Verdict == "You have it":
		r.Reason = fmt.Sprintf("It's level %d, the highest you can use at your level.", own+bonus)
		if next := a.levelNext(top, gemKinds[g.name].Kind); next != "" {
			r.Setup = append(r.Setup, "Raise this one next: "+next)
		}
	case r.Verdict == "Use it" && own < top:
		r.Setup = append([]string{raise}, r.Setup...)
	}
}

func (a *App) judgeGem(g *copiedGem, i int) *GemReport {
	b, st := a.S.Build, a.S.Build.Stages[i]
	r := &GemReport{Name: g.name, Text: gemText[g.name]}
	same := func(n string) bool { return n == g.name }
	if uses := usesOf(st, same); len(uses) > 0 {
		r.Verdict, r.Reason = "Use it", "Your guide uses this gem in "+st.Title+"."
		r.Setup = a.setupFor(st, uses)
		r.Key = uses[0].key()
		done := 0
		for _, u := range uses {
			if a.S.Gems[u.key()] {
				done++
			} else if a.S.Gems[r.Key] {
				r.Key = u.key()
			}
		}
		full, open := "", false
		for _, u := range uses { // the first use that has room, or what it takes to make some
			if u.support == "" || a.S.Gems[u.key()] || open {
				continue
			}
			ok, instead := a.room(u.skill, u.support)
			switch {
			case !ok && full == "":
				full = u.skill
			case ok:
				open, r.Key = true, u.key()
				if instead != "" {
					r.Setup = append(r.Setup, "In "+u.skill+" it takes the place of "+instead)
				}
			}
		}
		if full != "" && !open && uses[0].support != "" {
			r.Verdict, r.Reason = "Save it", "Your guide wants it in "+full+". "+a.noRoom(full)
			r.Setup = nil
		}
		if done == len(uses) {
			r.Verdict, r.Reason, r.Key = "You have it", "You've already ticked this gem for "+st.Title+".", ""
			r.Setup = a.missingFor(st, g.name)
		}
		if lv := a.level(); g.level > lv && lv > 0 {
			r.Reason += fmt.Sprintf(" You need level %d.", g.level)
		}
		return r
	}
	mine := gemKinds[g.name]
	if mine.Family != "" {
		family := func(n string) bool { return gemKinds[n].Family == mine.Family }
		if uses := usesOf(st, family); len(uses) > 0 {
			want := uses[0].support
			r.Setup = a.setupFor(st, uses)
			if mine.Tier < gemKinds[want].Tier {
				r.Verdict, r.Reason = "Good for now", "The guide wants "+want+" in "+uses[0].skill+". Use this one until you get it."
			} else {
				r.Verdict, r.Reason = "Use it", "This is from the same family as the guide's "+want+", and it's a higher tier. It can take that place in "+uses[0].skill+"."
			}
			return r
		}
	}
	for _, later := range b.Stages[i+1:] {
		if uses := usesOf(later, same); len(uses) > 0 {
			r.Verdict, r.Reason = "Save it", "You don't need it yet. The guide starts using it in "+later.Title+"."
			for _, u := range uses {
				if u.support != "" {
					r.Setup = append(r.Setup, "It goes in "+u.skill)
				}
			}
			return r
		}
	}
	for _, n := range b.Notes {
		if (n.Stage == st.Title || n.Stage == "") && strings.Contains(n.Text, g.name) {
			r.Verdict, r.Reason, r.Setup = "Optional", "It isn't in the main setup, but the guide mentions it.", []string{n.Text}
			return r
		}
	}
	for _, old := range b.Stages[:i] {
		if len(usesOf(old, same)) > 0 {
			r.Verdict, r.Reason = "Done with it", "The guide stopped using it after "+old.Title+"."
		}
	}
	if in := a.fitsIn(g.name); mine.Kind == "support" && len(in) > 0 && r.Verdict != "You have it" {
		r.Verdict, r.Reason = "Optional", "Your guide doesn't use it here, but it fits "+listed(in)+". Press Add a support on that skill to see what it does for you."
	}
	if r.Verdict == "" {
		r.Verdict, r.Reason = "Skip", "This gem isn't in your guide."
	}
	return r
}

// judgeUncut suggests what to cut from an uncut gem of a known level.
func (a *App) judgeUncut(g *copiedGem, i int) *GemReport {
	b := a.S.Build
	r := &GemReport{Name: "Uncut " + g.uncut + " gem"}
	if g.level > 0 {
		r.Name += fmt.Sprintf(", level %d", g.level)
	}
	for n, st := range b.Stages[i:] {
		var picks []gemUse
		seen := map[string]bool{}
		for _, u := range usesOf(st, func(string) bool { return true }) {
			name := u.support
			if name == "" {
				name = u.skill
			}
			k, ok := gemKinds[name]
			if !ok || k.Kind != g.uncut || (g.level > 0 && k.Tier > g.level) || a.S.Gems[u.key()] || seen[name] {
				continue
			}
			if u.support != "" {
				if ok, _ := a.room(u.skill, u.support); !ok {
					continue
				}
			}
			seen[name] = true
			picks = append(picks, u)
		}
		if len(picks) == 0 {
			continue
		}
		if g.level > 0 { // spend a higher-level uncut gem on the gem that needs it most
			sort.SliceStable(picks, func(x, y int) bool { return picks[x].tier() > picks[y].tier() })
		}
		first := picks[0].support
		if first == "" {
			first = picks[0].skill
		}
		r.Text, r.Key = gemText[first], picks[0].key()
		if n == 0 {
			r.Verdict, r.Reason = "Cut "+first, "It's in "+st.Title+" of your guide, and you haven't ticked it yet."
		} else {
			r.Verdict, r.Reason, r.Key = "Save it", "You have what "+b.Stages[i].Title+" needs. "+st.Title+" uses "+first+".", ""
		}
		if picks[0].support != "" && n == 0 {
			r.Setup = append(r.Setup, "Socket it in "+picks[0].skill)
		}
		if len(picks) > 1 {
			var also []string
			for _, p := range picks[1:] {
				also = append(also, p.say())
			}
			r.Setup = append(r.Setup, "Other choices: "+strings.Join(also, "; "))
		}
		break
	}
	if r.Verdict == "" {
		r.Verdict, r.Reason = "Nothing to cut", "Your guide has no unticked "+g.uncut+" gem you can cut from this."
	}
	if g.uncut != "skill" && g.uncut != "spirit" || g.level == 0 {
		return r
	}
	up, order := a.levelNext(g.level, g.uncut), []string{}
	all, given := a.levelOrder()
	for _, n := range all {
		if gemKinds[n].Kind == g.uncut {
			order = append(order, n)
		}
	}
	if up != "" && !strings.HasPrefix(r.Verdict, "Cut ") { // nothing new to cut now, so raise one you have
		r.Verdict, r.Reason, r.Text, r.Key = "Level up "+up, fmt.Sprintf("Use it on %s to make that gem level %d.", up, g.level), gemText[up], ""
		if have := a.S.GemLevels[a.S.Hero][up]; have == 0 {
			r.Reason = fmt.Sprintf("If your %s is below level %d, use it on that.", up, g.level)
		}
		if need := gemNeeds[min(g.level, len(gemNeeds))-1]; need > a.level() {
			r.Reason += fmt.Sprintf(" You need to be level %d to use it at that level.", need)
		}
	}
	if given && len(order) > 1 {
		r.Setup = append(r.Setup, "What to level first: "+strings.Join(order, ", "))
	}
	return r
}
