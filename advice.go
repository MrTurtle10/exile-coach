package main

import (
	"fmt"
	"math"
	"strings"
)

// outgrown says whether an item is far behind your level. Items grow with level, so one that's a third behind
// is due for a change. Uniques are often kept on purpose, and flasks have a check of their own.
func outgrown(it Item, level int) bool {
	kind := itemClasses[it.Class]
	return it.Name != "" && !strings.HasSuffix(kind, "flask") && it.Rarity != "Unique" && level >= 12 && float64(level-it.Level) > math.Max(8, float64(level)/3)
}

// upgrade is the piece of gear to replace first.
type upgrade struct {
	Slot, Why string
	Old       bool
	Now       bool // worked out from your own numbers
}

func plainSlot(slot string) string {
	return strings.ToLower(strings.TrimSuffix(slot, ", weapon set 1"))
}

// upgradeFirst picks a weapon or armour from long ago, or else the weakest thing you wear.
func (a *App) upgradeFirst(gear []wornView) *upgrade {
	if u := a.upgradeNow(); u != nil {
		return u
	}
	if a.sums.slots.busy && a.sums.slots.by == nil { // a better answer is on its way
		return nil
	}
	var old, weak *wornView
	worn := 0
	for i := range gear {
		v := &gear[i]
		if v.Name == "" {
			continue
		}
		worn++
		if weak == nil || v.Score < weak.Score {
			weak = v
		}
		it := a.S.Worn[v.Slot]
		known := it.Level > 0 || it.Base != "" // without either, the app can't tell how old it is
		if b := bases[it.Base]; b.Kind == "Ring" || b.Kind == "Amulet" || b.Kind == "Belt" || !v.Basic || !known || !outgrown(it, a.level()) {
			continue
		}
		if old == nil || v.Score < old.Score {
			old = v
		}
	}
	switch {
	case worn < 4: // too little to compare
		return nil
	case old != nil:
		it := a.S.Worn[old.Slot]
		name := plainSlot(old.Slot)
		if strings.Contains(name, "hand") {
			if k := bases[it.Base].Kind; k != "" {
				name = strings.ToLower(k)
			}
		}
		are := "is"
		if name == "gloves" || name == "boots" {
			are = "are"
		}
		return &upgrade{Slot: old.Slot, Why: fmt.Sprintf("Your %s %s from level %d", name, are, max(it.Level, 1)), Old: true}
	case weak.Score < 60:
		return &upgrade{Slot: weak.Slot, Why: "The weakest of what you wear"}
	}
	return nil
}

const manyDeaths = 3

type tipView struct{ Title, Text string }

// deathsHere counts your deaths in one area since your last long break.
func (a *App) deathsHere(area string) (n int) {
	for _, f := range last(a.diary.Fallen, a.run.SessionDied) {
		if f.Area == area {
			n++
		}
	}
	return
}

// stuck gives one tip after several deaths in the same area. The log doesn't say what killed you, so neither does this.
// It goes away when you level up or go somewhere else.
func (a *App) stuck(first *upgrade) *tipView {
	if a.diary == nil || !a.tracking || a.run.LevelDied == 0 || a.run.SessionDied < manyDeaths || len(a.diary.Fallen) == 0 {
		return nil
	}
	f, level := a.diary.Fallen[len(a.diary.Fallen)-1], a.level()
	if townish(f.Area) || a.deathsHere(f.Area) < manyDeaths || a.diary.Area != f.Area && !townish(a.diary.Area) {
		return nil
	}
	t := &tipView{Title: "A hard time in " + areaName(f.Area) + "?"}
	if f.AreaLevel-level >= 2 {
		t.Text = fmt.Sprintf("It's a level %d area and you're level %d. Gain a level or two somewhere easier, then come back.", f.AreaLevel, level)
		return t
	}
	if r := a.resistances(); r != nil && r["pieces"].(int) >= 4 {
		low := resistView{Total: resistGoal(a.act, a.endgame)}
		for _, x := range r["list"].([]resistView) {
			if x.Name != "Chaos" && x.Total < low.Total {
				low = x
			}
		}
		if low.Name != "" {
			t.Text = fmt.Sprintf("Your lowest resistance is %s, at %d%% from your saved gear. Look for a piece with more of it.", strings.ToLower(low.Name), low.Total)
			return t
		}
	}
	switch {
	case first != nil && first.Old:
		t.Text = first.Why + ". A newer one can help."
	case first != nil:
		t.Text = "Your " + plainSlot(first.Slot) + " is the weakest thing you wear. A better one can help."
	default:
		t.Text = "One more level somewhere easier can help. It's fine to come back later."
	}
	return t
}
