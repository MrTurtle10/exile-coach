package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Run is how a character's play has gone, worked out from the times in the game's log.
type Run struct {
	Secs, Session     int64 // played in all, and since the last long break
	Deaths, LevelDied int   // in all, and at this level
	SessionDied       int
	LevelSecs, Took   int64 // time at this level, and how long the last one took
	Level             int
	On                bool // your character has shown up in the log
	Last              int64
}

const (
	quietGap = 10 * 60 // a longer silence in the log isn't counted as playing
	breakGap = 45 * 60 // after this, a new session starts
)

func (r *Run) feed(e event, hero string) {
	if gap := e.at - r.Last; e.at > 0 && r.Last > 0 && r.On && gap > 0 {
		if gap <= quietGap {
			r.Secs, r.Session, r.LevelSecs = r.Secs+gap, r.Session+gap, r.LevelSecs+gap
		} else if gap > breakGap {
			r.Session, r.SessionDied = 0, 0
		}
	}
	if e.at > 0 {
		r.Last = e.at
	}
	if hero == "" || e.a != hero {
		return
	}
	switch e.kind {
	case "level":
		if r.On && e.n <= r.Level { // a new character with the same name
			*r = Run{Last: e.at}
		}
		if r.On {
			r.Took = r.LevelSecs
		}
		r.On, r.Level, r.LevelSecs, r.LevelDied = true, e.n, 0, 0
	case "death":
		if r.On {
			r.Deaths, r.LevelDied, r.SessionDied = r.Deaths+1, r.LevelDied+1, r.SessionDied+1
		}
	}
}

// history works out the run and the diary from the log up to where the app has already read. It plays the
// log to a second, empty app, so that the same rules decide which lines belong to your character.
func history(path, hero string, end int64) (*Run, *Diary) {
	b := &App{S: Saved{Hero: hero, Stage: -1}}
	b.fill()
	b.reset()
	if st, err := os.Stat(path); err != nil || st.Size() < end { // cleared since, so all of it is still to be read
		return &b.run, b.diary
	}
	ev, _, err := readLog(path, 0)
	if err != nil {
		return &b.run, b.diary
	}
	for _, e := range ev {
		if e.end <= end {
			b.apply(e, false)
		}
	}
	return &b.run, b.diary
}

// logTime reads the time at the start of a log line, such as "2026/12/26 08:00:00".
func logTime(line []byte) int64 {
	if len(line) < 19 || line[4] != '/' {
		return 0
	}
	t, err := time.Parse("2006/01/02 15:04:05", string(line[:19]))
	if err != nil {
		return 0
	}
	return t.Unix()
}

type soonView struct {
	Level       int // 0 when it depends on something other than your level
	Title, Text string
}

// comingUp lists what the next levels and the next part of the guide bring.
func (a *App) comingUp() []soonView {
	out := []soonView{}
	i, level := a.stageIndex(), a.level()
	if i < 0 || level == 0 {
		return out
	}
	away := 0
	for _, id := range a.next(mainPts, 30) {
		away++
		if k := passives[id].Kind; (k == "notable" || k == "keystone") && away > 1 { // the next point already has its own row
			n, st := passiveFor(id, a.S.Build.Class, a.S.Build.Ascendancy)
			out = append(out, soonView{0, n + ", " + plural(away, "point", "points") + " away", strings.Join(st, ", ")})
			break
		}
	}
	for n := level + 1; n <= level+20; n++ {
		if f := flaskFor(n); f != "" {
			out = append(out, soonView{n, f + " flasks", "Bigger life and mana flasks. Look in town when you get there."})
			break
		}
	}
	for _, w := range a.S.Waiting {
		if w.Level > level {
			out = append(out, soonView{w.Level, w.Name, "You saved this item for later."})
		}
	}
	if st := a.S.Build.Stages; i+1 < len(st) && a.S.Stage < 0 {
		out = append(out, soonView{st[i+1].Level, "The guide's next part: " + st[i+1].Title, stageChange(st[i], st[i+1])})
	}
	return out
}

type checkView struct {
	OK   bool
	Text string
}

// resistGoal is a rough aim for each act, before the next act's penalty. Maps need the full 75%.
func resistGoal(act int, endgame bool) int {
	if endgame || act >= 6 {
		return 75
	}
	return map[int]int{1: 10, 2: 20, 3: 30, 4: 40, 5: 55}[max(act, 1)]
}

// readyCheck lists what to sort out before moving on, with the unfinished things first.
func (a *App) readyCheck() []checkView {
	level := a.level()
	if a.stageIndex() < 0 || level == 0 {
		return nil
	}
	var bad, good []checkView
	add := func(ok bool, yes, no string) {
		if ok {
			good = append(good, checkView{true, yes})
		} else {
			bad = append(bad, checkView{false, no})
		}
	}
	empty, old := []string{}, []string{}
	for _, v := range a.gearOverview() {
		if v.Basic && v.Name == "" && v.Note == "" {
			empty = append(empty, strings.ToLower(strings.TrimSuffix(v.Slot, ", weapon set 1")))
		}
		it := a.S.Worn[v.Slot]
		if v.Basic && outgrown(it, level) {
			old = append(old, it.Name)
		}
	}
	if len(a.S.Worn) == 0 {
		add(false, "", "Save what you wear in the Gear tab, so I can check it")
	} else {
		add(len(empty) == 0, "Every gear slot is filled", "Nothing saved for: "+strings.Join(empty, ", "))
		add(len(old) == 0, "No gear is far behind your level", "Old for your level: "+strings.Join(old, "; "))
		goal, low := resistGoal(a.act, a.endgame), []string{}
		if r := a.resistances(); r != nil {
			for _, x := range r["list"].([]resistView) {
				if x.Name != "Chaos" && x.Total < goal {
					low = append(low, fmt.Sprintf("%s %d%%", strings.ToLower(x.Name), x.Total))
				}
			}
		}
		add(len(low) == 0, fmt.Sprintf("Resistances from gear are at %d%% or more", goal), fmt.Sprintf("Resistances from gear under %d%%, a rough goal for now: %s", goal, strings.Join(low, ", ")))
		best := ""
		for n := level; n > 0 && best == ""; n-- {
			best = flaskFor(n)
		}
		small, flasks := []string{}, false
		for _, s := range []string{"Life flask", "Mana flask"} {
			it, ok := a.S.Worn[s]
			if flasks = flasks || ok; ok && best != "" && bases[it.Base].Level < bases[best+" Life Flask"].Level {
				small = append(small, strings.ToLower(s))
			}
		}
		if flasks {
			add(len(small) == 0, "Flasks are the biggest you can use", "You can use bigger ones now: "+best+" "+strings.Join(small, " and "))
		}
	}
	missed := a.missed()
	names := []string{}
	for _, q := range missed {
		names = append(names, q.Area)
	}
	add(len(missed) == 0, "No permanent rewards left behind that I know of", plural(len(missed), "permanent reward", "permanent rewards")+" to double-check: "+strings.Join(unique(names), ", "))
	return append(bad, good...)
}

func unique(in []string) (out []string) {
	for _, s := range in {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return
}

type rewardView struct {
	Quest
	Done bool
}

// rewardList holds the permanent rewards in the acts you've reached.
func (a *App) rewardList() []rewardView {
	out := []rewardView{}
	if a.S.Build == nil {
		return out
	}
	for _, q := range a.S.Build.quests() {
		act := 0
		fmt.Sscanf(q.Act, "Act %d", &act)
		if act <= a.act {
			out = append(out, rewardView{q, a.S.Visited[q.key()]})
		}
	}
	return out
}
