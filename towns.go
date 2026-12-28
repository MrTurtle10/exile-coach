package main

import (
	"fmt"
	"slices"
	"strings"
)

// Town is who you find in a town, and what to bring them. It comes from public 1.0 guides.
type Town struct {
	People  []struct{ Name, Does string }
	Errands []Errand
}

// Errand is something to do in town once you've been to certain areas. Reward is the key of the permanent reward it gives.
type Errand struct {
	After        []string
	Text, Reward string
}

var towns = map[string]Town{}

// errandsHere lists what to hand in or ask for in this town, the newest first.
func (a *App) errandsHere() (out []stepView) {
	for i, e := range towns[a.area].Errands {
		been := !slices.ContainsFunc(e.After, func(n string) bool { return !a.S.Visited[a.S.Hero+"|"+n] })
		id := fmt.Sprintf("step|%s|0|errand%d", a.area, i)
		if been && !a.S.Visited[id] && (e.Reward == "" || !a.S.Visited[e.Reward]) {
			out = append(out, stepView{id, e.Text, false})
		}
	}
	slices.Reverse(out)
	return
}

// sameArea leads from the other versions of an area, such as a trial's floors, to the one with the directions.
var sameArea = map[string]string{}

func linkAreas() {
	first := map[string]string{}
	for _, l := range route {
		if n := areas[l.ID]; first[n.Name] == "" {
			first[n.Name] = l.ID
		}
	}
	known := map[string]bool{}
	for _, l := range route {
		known[l.ID] = true
	}
	for id, x := range areas {
		if to := first[x.Name]; to != "" && !known[id] && x.Act == areas[to].Act {
			sameArea[id] = to
		}
	}
}

func canon(area string) string {
	if to := sameArea[area]; to != "" {
		return to
	}
	return area
}

// islands of act 4 can be done in any order.
var islands = []string{"Isle of Kin", "Kedge Bay", "Abandoned Prison", "Whakapanu Island", "Shrike Island", "Eye of Hinekora"}

func (a *App) islandsLeft() string {
	var left []string
	for _, n := range islands {
		if !a.S.Visited[a.S.Hero+"|"+n] {
			left = append(left, n)
		}
	}
	if len(left) == 0 || a.S.Visited[a.S.Hero+"|Arastas"] {
		return ""
	}
	if len(left) == 1 {
		return "Sail to " + left[0] + ", the last island"
	}
	return "Sail to " + strings.Join(left[:len(left)-1], ", ") + " or " + left[len(left)-1] + ", in any order"
}

// quests are the permanent rewards of the campaign. The app's own list is the full one. The guide says which to pick
// where there's a choice, and what you took yourself comes before that.
func (b *Build) quests() []Quest {
	out := slices.Clone(rewards)
	for _, g := range b.Quests {
		i := slices.IndexFunc(out, func(q Quest) bool { return q.key() == g.key() })
		if i < 0 {
			if g.Name != "Tribal Medicine" && !slices.ContainsFunc(out, func(q Quest) bool { return q.Area == g.Area && q.Act == g.Act }) {
				out = append(out, g)
			}
			continue
		}
		for _, p := range out[i].Pick {
			if strings.Contains(plainReward(g.Reward), plainReward(p)) {
				out[i].Reward, out[i].Guide = p, p
			}
		}
	}
	return out
}

func (a *App) quests() []Quest {
	if a.S.Build == nil {
		return nil
	}
	out := a.S.Build.quests()
	for i, q := range out {
		for _, p := range q.Pick {
			if a.S.Visited[choiceKey(q, p)] {
				out[i].Reward, out[i].Took = p, p
			}
		}
	}
	return out
}

func choiceKey(q Quest, option string) string { return "pick|" + q.key() + "|" + option }

// choose remembers which of several rewards you took, and ticks it.
func (a *App) choose(key, option string) {
	for _, q := range rewards {
		if q.key() != key || !slices.Contains(q.Pick, option) {
			continue
		}
		for _, p := range q.Pick {
			delete(a.S.Visited, choiceKey(q, p))
		}
		a.S.Visited[choiceKey(q, option)], a.S.Visited[key] = true, true
	}
}

// act says which act a reward is in. Those from maps come after the campaign.
func (q Quest) act() int {
	n := 7
	fmt.Sscanf(q.Act, "Act %d", &n)
	return n
}
