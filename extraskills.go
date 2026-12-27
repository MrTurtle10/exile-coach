package main

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	Own                   []ownSupport
}

func (a *App) extraSkills(st Stage) []extraSkill {
	out := []extraSkill{}
	add := func(name, why string, level, bonus int, gear bool) {
		if len(usesOf(st, func(n string) bool { return n == name })) == 0 {
			out = append(out, extraSkill{name, gemText[name], gemTint(name), why, level, bonus, gear, a.ownView(name)})
		}
	}
	gear := a.granted()
	for _, name := range slices.Sorted(maps.Keys(gear)) {
		add(name, "Comes with your "+gear[name].Item, gear[name].Level, a.gearLevels(name), true)
	}
	for _, name := range slices.Sorted(maps.Keys(a.S.Gems)) {
		if _, ok := gear[name]; ok || !a.S.Gems[name] || !hasLevels(name) {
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
		if why != "Not in your guide" && a.S.GemLevels[a.S.Hero][name] == 0 {
			continue // ticked long ago, and nothing says you still have it
		}
		add(name, why, a.S.GemLevels[a.S.Hero][name], a.S.GemBonus[a.S.Hero][name], false)
	}
	return out
}

// levelMods are lines such as "+1 to Level of all Chaos Spell Skills".
var levelMods = regexp.MustCompile(`^\+(\d+) to Level of all (.*?) ?Skills\b`)

// gearLevels counts the levels your gear and passive points add to a skill. The game lets nobody copy a skill
// that comes with a weapon, so this can't be read.
func (a *App) gearLevels(name string) (n int) {
	tags := gemKinds[name].Tags
	add := func(lines []string) {
		for _, line := range lines {
			m := levelMods.FindStringSubmatch(line)
			if m == nil || slices.ContainsFunc(strings.Fields(strings.ToLower(m[2])), func(w string) bool { return !contains(tags, w) }) {
				continue
			}
			v, _ := strconv.Atoi(m[1])
			n += v
		}
	}
	for slot, it := range a.S.Worn {
		if !strings.HasSuffix(slot, "weapon set 2") {
			add(it.Mods)
		}
	}
	for id := range a.alloc {
		add(passives[id].Stats)
	}
	return
}
