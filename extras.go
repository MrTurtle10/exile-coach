package main

import (
	"regexp"
	"strconv"
	"strings"
)

// quests are the guide's permanent rewards, or the app's own list when the guide has none.
func (b *Build) quests() []Quest {
	if len(b.Quests) > 0 {
		return b.Quests
	}
	return rewards
}

type resistView struct {
	Name        string
	Gear, Total int // from saved gear and ticked rewards, before and after the campaign's penalty
}

// resistances adds up what the app knows about: the gear you saved and the rewards you ticked.
// Passives aren't in it, so the page says so.
func (a *App) resistances() obj {
	if a.S.Build == nil || len(a.S.Worn) == 0 {
		return nil
	}
	lines, pieces := []string{}, 0
	for _, it := range a.S.Worn {
		pieces++
		lines = append(append(lines, it.Mods...), it.Bad...)
	}
	for _, q := range a.S.Build.quests() {
		if a.S.Visited[q.key()] {
			lines = append(lines, q.Reward)
		}
	}
	penalty := 10 * max(a.act-1, 0)
	if a.endgame {
		penalty = 60
	}
	var out []resistView
	for _, n := range []string{"Fire", "Cold", "Lightning", "Chaos"} {
		sum := 0
		for _, l := range lines {
			sum += resistIn(l, n)
		}
		r := resistView{n, sum, sum - penalty}
		if n == "Chaos" {
			r.Total = sum // the penalty is only for the elements
		}
		out = append(out, r)
	}
	return obj{"list": out, "pieces": pieces, "penalty": penalty}
}

var plainResist = regexp.MustCompile(`^([+-]\d+)% to ([A-Za-z ]+) Resistances?$`)

func resistIn(line, kind string) int {
	m := plainResist.FindStringSubmatch(line)
	if m == nil || strings.Contains(m[2], "aximum") || !(strings.Contains(m[2], kind) || strings.Contains(m[2], "all Elemental") && kind != "Chaos") {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// flaskFor names the flask that a level unlocks.
func flaskFor(level int) string {
	for n, b := range bases {
		if b.Kind == "Flask" && b.Level == level && strings.HasSuffix(n, " Life Flask") {
			return strings.TrimSuffix(n, " Life Flask")
		}
	}
	return ""
}

var stageLevels = regexp.MustCompile(`(\d+)\s*(?:-|–|to)\s*(\d+)`)

// stageEnd is the level by which a stage's gear is meant to be finished.
func stageEnd(st Stage) float64 {
	if m := stageLevels.FindStringSubmatch(st.Title); m != nil && st.Act == 0 {
		if n, _ := strconv.Atoi(m[2]); n > 0 && n <= 100 {
			return float64(n)
		}
	}
	if end := map[int]float64{1: 16, 2: 32, 3: 45, 4: 54, 5: 60, 6: 65}[st.Act]; end > 0 {
		return end
	}
	return 80
}
