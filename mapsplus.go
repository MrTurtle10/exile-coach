package main

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// What maps add on top of the waystone check: lines that are worse together, your own marks, and which lines you die to.

// clash is a pair of map lines that is far worse than each alone.
var clashes = []struct {
	one, two *regexp.Regexp
	why      string
}{
	{regexp.MustCompile(`increased critical hit chance`), regexp.MustCompile(`critical damage bonus`), "Critical hits come often and hit harder. This pair kills from full health."},
	{regexp.MustCompile(`penetrates|maximum (?:player )?resistances|elemental weakness`), regexp.MustCompile(`as extra (?:fire|cold|lightning)`), "Your resistances count for less, just as more elemental damage comes in."},
	{regexp.MustCompile(`increased monster damage|as extra`), regexp.MustCompile(`cast and movement speed|monster (?:attack|cast) speed`), "Harder hits, and more of them."},
	{regexp.MustCompile(`less recovery rate`), regexp.MustCompile(`increased monster damage|as extra|poison|bleeding`), "You take more and heal less, so long fights go wrong."},
	{regexp.MustCompile(`additional projectiles`), regexp.MustCompile(`increased monster damage|as extra|critical hit chance`), "More projectiles, and each of them hits harder."},
	{regexp.MustCompile(`temporal chains|chilled ground|grasping vine`), regexp.MustCompile(`cast and movement speed|monster (?:movement|attack|cast) speed`), "They get faster while you get slower."},
}

type clashView struct{ One, Two, Why string }

// worseTogether finds such pairs, two at most.
func worseTogether(lines []Line) (out []clashView) {
	for _, c := range clashes {
		i := slices.IndexFunc(lines, func(l Line) bool {
			return l.Level != "none" && l.Level != "good" && c.one.MatchString(strings.ToLower(l.Text))
		})
		j := slices.IndexFunc(lines, func(l Line) bool {
			return l.Level != "none" && l.Level != "good" && c.two.MatchString(strings.ToLower(l.Text))
		})
		if i >= 0 && j >= 0 && i != j && len(out) < 2 {
			out = append(out, clashView{lines[i].Text, lines[j].Text, c.why})
		}
	}
	return
}

const markBad, markFine = "bad", "fine"

// ownMark puts your own judgement in place of the app's.
func ownMark(l Line, marks map[string]string) Line {
	key, _ := template(l.Text)
	switch marks[key] {
	case markBad:
		l.Level, l.credit, l.Why, l.Own = "bad", max(l.credit, 3), "You marked this as too dangerous.", markBad
	case markFine:
		l.Level, l.credit, l.Why, l.Own = "none", 0, "You marked this as fine for you.", markFine
	}
	return l
}

// markLine changes what you think of a waystone line. An empty mark goes back to the app's.
func (a *App) markLine(text, mark string) {
	key, _ := template(text)
	if a.S.Marks == nil {
		a.S.Marks = map[string]string{}
	}
	if mark != markBad && mark != markFine || len(a.S.Marks) > 300 {
		delete(a.S.Marks, key)
	} else {
		a.S.Marks[key] = mark
	}
	if a.mapped != nil { // judge the one on screen again
		if p, err := a.mapProfile(); err == nil {
			if r, err := judgeMap(a.lastText, p, a.mapResists()); err == nil {
				a.mapped = r
			}
		}
	}
}

// openMap ties the waystone you checked last to the map you just entered.
func (a *App) openMap() {
	if a.mapped == nil || a.mapUsed || time.Since(a.mappedAt) > 30*time.Minute {
		return
	}
	m := a.diary.mapNow()
	if m == nil || m.Secs > 60 || m.Lines != nil || a.mapped.MonsterLevel > 0 && (m.Level < a.mapped.MonsterLevel || m.Level > a.mapped.MonsterLevel+2) {
		return
	}
	a.mapUsed = true
	for _, l := range a.mapped.Lines {
		if l.Level != "good" && l.Level != "none" && len(m.Lines) < 10 {
			key, _ := template(l.Text)
			m.Lines = append(m.Lines, key)
		}
	}
}

type deadlyView struct {
	Line         string
	Maps, Deaths int // how many maps had it, and how often you died in those
}

// deadly lists the waystone lines you die to most.
func (d *Diary) deadly() []deadlyView {
	out := []deadlyView{}
	for _, m := range d.Maps {
		for _, key := range m.Lines {
			i := slices.IndexFunc(out, func(x deadlyView) bool { return x.Line == key })
			if i < 0 {
				i, out = len(out), append(out, deadlyView{Line: key})
			}
			out[i].Maps, out[i].Deaths = out[i].Maps+1, out[i].Deaths+m.Deaths
		}
	}
	out = slices.DeleteFunc(out, func(x deadlyView) bool { return x.Deaths == 0 })
	slices.SortStableFunc(out, func(x, y deadlyView) int { return y.Deaths*x.Maps - x.Deaths*y.Maps })
	return out[:min(len(out), 5)]
}

// firstSteps is what to do when you arrive in maps, as public 1.0 guides agree on it. You tick them yourself.
var firstSteps = []string{
	"Talk to Doryani in the Ziggurat Refuge, and put the Waystone he gives you in the Map Device",
	"Raise fire, cold and lightning resistance to 75%, because maps take 60% off",
	"Clear maps towards the first Precursor Tower and activate its beacon. It shows you the Precursor Fortress",
	"Go for the Fortress maps with a point icon. They and the quest give your Atlas points",
	"Spend the first Atlas points on finding more and higher Waystones",
	"Use the reforging bench on three Waystones of the same tier to get a higher one",
	"Get to tier 5 for the Western and Eastern Gateway, and tier 10 for the Enigma Chambers behind them",
	"Bring both Crisis Fragments to the Burning Monolith and beat the Arbiter of Ash",
	"Do your third and fourth ascendancy trial. The Journal lists which keys they need",
}

func (a *App) mapSteps() (out []stepView) {
	if !a.endgame {
		return nil
	}
	for i, t := range firstSteps {
		id := "maps|" + string(rune('a'+i))
		done := a.S.Visited[id]
		if i == 1 && !done {
			r := a.resistNow()
			done = r != nil && r["fireRes"] >= 75 && r["coldRes"] >= 75 && r["lightningRes"] >= 75
		}
		out = append(out, stepView{id, t, done})
	}
	return
}
