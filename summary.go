package main

import (
	"fmt"
	"strings"
)

// summary writes your character in plain words, to paste in a chat with a friend or an AI. It leaves out your name.
func (a *App) summary() string {
	b, i := a.S.Build, a.stageIndex()
	if i < 0 || a.level() == 0 {
		return ""
	}
	var o strings.Builder
	say := func(format string, v ...any) { fmt.Fprintf(&o, format+"\n", v...) }
	class := ""
	if h := a.heroes[a.S.Hero]; h != nil {
		class = h.Class
	}
	where := fmt.Sprintf("act %d", max(a.act, 1))
	if a.endgame {
		where = "maps"
	}
	say("Path of Exile 2 character: level %d %s, in %s. Guide: %s, part \"%s\".", a.level(), class, where, b.Name, b.Stages[i].Title)
	if a.counted() {
		n := a.sums.numbers
		say("\nNumbers from Path of Building 2, against %s:", n.Against)
		for _, s := range top(n.Skills, a.mainSkills(), 5) {
			say("- %s: %.0f damage per second", s.Name, *s.DPS)
		}
		st := n.Stats
		say("- Life %.0f, energy shield %.0f, mana %.0f, Spirit %.0f", st["life"], st["energyShield"], st["mana"], st["spirit"])
		say("- Resistances: fire %.0f%%, cold %.0f%%, lightning %.0f%%, chaos %.0f%%", st["fireRes"], st["coldRes"], st["lightningRes"], st["chaosRes"])
	}
	say("\nSkills:")
	gems, assumed := a.gemsHeld(i)
	for _, g := range gems {
		if assumed || a.S.Gems[g.Name] {
			line := "- " + g.Name
			if n := a.S.GemLevels[a.S.Hero][g.Name]; n > 0 {
				line += fmt.Sprintf(" level %d", n)
			}
			if l := a.socketed(g.Name); len(l) > 0 {
				line += " with " + strings.Join(l, ", ")
			}
			say("%s", line)
		}
	}
	say("\nGear:")
	for _, slot := range slotOrder {
		if it, ok := a.S.Worn[slot]; ok {
			say("- %s: %s (%s). %s", slot, it.Name, strings.ToLower(it.Rarity), strings.Join(it.Mods, "; "))
		}
	}
	if ids := a.next(mainPts, 3); len(ids) > 0 {
		say("\nNext passive points in the guide:")
		for _, id := range ids {
			say("- %s", a.describe(id))
		}
	}
	return strings.TrimSpace(o.String())
}
