package main

import (
	"fmt"
	"strings"
)

// Leg is what to do in one campaign area. After lists areas that must be behind you for it to apply,
// because some areas are visited twice.
type Leg struct {
	ID        string
	After     []string
	Do, Extra []string
	Next      string
}

// AreaGuide says how to find your way in an area. The hints come from tools/build_guide.py.
type AreaGuide struct {
	Way      string
	Bosses   []struct{ Name, Where, Tip string }
	Finds    []struct{ Name, Where string }
	Recruits []Recruit // who gives soldiers for Varric's army
}

type Recruit struct{ From, Troops string }

type areaView struct {
	AreaGuide
	Army []stepView // the recruits, with a tick for the ones you have
	New  bool       // it's the newest area you've been to, so the hints open by themselves
}

func (a *App) areaGuide() *areaView {
	g, ok := guides[canon(a.area)]
	if !ok {
		return nil
	}
	v := &areaView{AreaGuide: g, New: a.S.Newest[a.S.Hero] == a.area}
	v.Recruits, v.Army = nil, a.recruits(a.area)
	return v
}

func (a *App) recruits(area string) (out []stepView) {
	for _, r := range guides[canon(area)].Recruits {
		id := "recruit|" + areas[area].Name + "|" + r.From
		out = append(out, stepView{id, r.From + ": " + r.Troops, a.S.Visited[id]})
	}
	return
}

type armyView struct {
	Area string
	Act  int
	List []stepView
}

// army lists the recruits of every area up to your act, in the order you get there.
func (a *App) army() (out []armyView) {
	seen := map[string]bool{}
	for _, l := range route {
		n := areas[l.ID]
		if list := a.recruits(l.ID); len(list) > 0 && n.Act <= a.act && !seen[n.Name] {
			seen[n.Name] = true
			out = append(out, armyView{n.Name, n.Act, list})
		}
	}
	return
}

// firstVisit remembers an area as the newest one, until you find the next.
func (a *App) firstVisit() {
	a.S.Visited[a.S.Hero+"|"+areas[a.area].Name] = true
	if strings.HasSuffix(a.area, "_town") {
		return
	}
	if a.S.Newest == nil {
		a.S.Newest = map[string]string{}
	}
	a.S.Newest[a.S.Hero] = a.area
}

type stepView struct {
	ID, Text string
	Done     bool
}

type routeView struct {
	Do, Extra []stepView
	Next      string
}

func (a *App) visited(area string) bool { return a.S.Visited[a.S.Hero+"|"+areas[area].Name] }

// legFor picks the entry for an area, preferring the one for a later visit once it applies.
func (a *App) legFor(area string) *Leg {
	var best *Leg
	for i := range route {
		l := &route[i]
		ok := l.ID == canon(area)
		for _, x := range l.After {
			ok = ok && a.visited(x)
		}
		if ok {
			best = l
		}
	}
	return best
}

// here says what to do in the current area. In town it points to the area after the furthest one visited.
func (a *App) here() *routeView {
	if a.endgame || areas[a.area].Act < a.act {
		return nil // back for a visit, so the campaign's directions would send you the wrong way
	}
	if strings.HasSuffix(a.area, "_town") {
		next, last := "", 0
		for i := range route {
			l := route[i]
			if len(l.After) == 0 && strings.HasPrefix(l.ID, a.area[:3]) && a.visited(l.ID) {
				if cur := a.legFor(l.ID); cur != nil && !strings.HasPrefix(cur.Next, "Back to the ") { // a side trip
					next, last = cur.Next, i
				}
			}
		}
		if rest, ok := strings.CutPrefix(next, areas[a.area].Name); ok { // you're in that town now
			if next = strings.TrimPrefix(rest, ", then "); next == "" && last+1 < len(route) {
				next = areas[route[last+1].ID].Name
			}
		}
		if next == "" {
			for _, l := range route { // nothing in this act yet, so start with its first area
				if strings.HasPrefix(l.ID, a.area[:3]) {
					next = areas[l.ID].Name
					if a.area == "G1_town" {
						next = "Clearfell"
					}
					break
				}
			}
		}
		if at := strings.Index(next, ", then "); at > 0 && strings.HasPrefix(next, "Town to see ") { // you're in town, and the errands say the rest
			next = next[at+len(", then "):]
		}
		if s := a.islandsLeft(); a.area == "G4_town" && s != "" {
			next = s
		}
		return &routeView{Next: next}
	}
	l := a.legFor(a.area)
	if l == nil {
		return nil
	}
	v := &routeView{Next: l.Next}
	add := func(kind string, texts []string) (out []stepView) {
		for i, t := range texts {
			id := fmt.Sprintf("step|%s|%d|%s%d", l.ID, len(l.After), kind, i)
			out = append(out, stepView{id, t, a.S.Visited[id]})
		}
		return
	}
	v.Do, v.Extra = add("do", l.Do), add("extra", l.Extra)
	return v
}

// missed lists permanent rewards in areas you've been to, or in acts you've finished, that you haven't ticked. The log says when you get one, but not which quest it was for.
func (a *App) missed() (out []Quest) {
	if a.S.Build == nil {
		return
	}
	for _, q := range a.quests() {
		act := q.act()
		if (a.S.Visited[a.S.Hero+"|"+q.Area] || act < a.act && act < 7) && !a.S.Visited[q.key()] && q.Area != areas[a.area].Name {
			out = append(out, q)
		}
	}
	return
}
