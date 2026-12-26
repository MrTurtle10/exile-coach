package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
)

// grant is a skill that comes with something you wear, such as Chaos Bolt with a Withered Wand.
type grant struct {
	Slot, Item string
	Level      int // written on the item, 0 when it isn't known
}

var grantsLn = regexp.MustCompile(`(?m)^\s*Grants Skill:\s*(?:Level (\d+) )?(.+?)\s*$`)

// granted lists the skills your gear gives you. You can't raise those with uncut gems.
func (a *App) granted() map[string]grant {
	out := map[string]grant{}
	for _, slot := range slices.Backward(slices.Sorted(maps.Keys(a.S.Worn))) { // of two that give the same skill, weapon set 1 counts
		it := a.S.Worn[slot]
		found := grantsLn.FindAllStringSubmatch(it.Raw, -1)
		if g := bases[it.Base].Grants; len(found) == 0 && g != "" { // saved by an older version
			found = [][]string{{"", "", g}}
		}
		for _, m := range found {
			level, _ := strconv.Atoi(m[1])
			out[m[2]] = grant{slot, it.Name, level}
		}
	}
	return out
}

// extraSkill is a skill you have that this part of the guide doesn't list.
type extraSkill struct {
	Name, Text, Tint, Why string
	Level, Bonus          int
	Gear                  bool // it comes with your gear, so it can't be taken out
}

func (a *App) extraSkills(st Stage) []extraSkill {
	out := []extraSkill{}
	add := func(name, why string, gear bool) {
		if len(usesOf(st, func(n string) bool { return n == name })) == 0 {
			out = append(out, extraSkill{name, gemText[name], gemTint(name), why, a.S.GemLevels[a.S.Hero][name], a.S.GemBonus[a.S.Hero][name], gear})
		}
	}
	gear := a.granted()
	for _, name := range slices.Sorted(maps.Keys(gear)) {
		add(name, "Comes with your "+gear[name].Item, true)
	}
	for _, name := range slices.Sorted(maps.Keys(a.S.GemLevels[a.S.Hero])) {
		if _, ok := gear[name]; ok || !a.S.Gems[name] {
			continue
		}
		why := "Not in your guide"
		for _, old := range a.S.Build.Stages {
			if old.Title == st.Title {
				break
			}
			if len(usesOf(old, func(n string) bool { return n == name })) > 0 {
				why = "Your guide no longer uses it"
			}
		}
		add(name, why, false)
	}
	return out
}

// judgeGranted answers for a skill that comes with your gear.
func (a *App) judgeGranted(g *copiedGem, from grant) {
	own := from.Level
	if own < 1 || own > g.written {
		own = g.ownLevel()
	}
	r := &GemReport{Name: g.name, Text: gemText[g.name], Verdict: "You have it", Gear: true,
		Reason: "It comes with your " + from.Item + ". Uncut gems can't raise it: its level comes from the item."}
	if own > 0 {
		a.noteGemLevel(g.name, own)
		a.noteGemBonus(g.name, g.written-own)
	}
	if bonus := g.written - own; bonus > 0 && own > 0 {
		r.Reason += fmt.Sprintf(" It's level %d: %d from the item and %d from your other bonuses.", g.written, own, bonus)
	}
	a.gem = r
}

// forgetGranted drops the levels of the skills an item gives, because another item gives them at another level.
func (a *App) forgetGranted(before map[string]grant) {
	now := a.granted()
	for name, old := range before {
		if now[name] != old {
			delete(a.S.GemLevels[a.S.Hero], name)
		}
	}
}
