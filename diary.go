package main

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Diary is what a character has done, area by area and level by level, worked out from the game's log.
type Diary struct {
	Areas         map[string]*AreaLog
	Levels        []LevelMark
	Fallen        []DeathMark // the latest deaths
	Maps          []MapRun    // the latest maps
	Days          map[string]int64
	Town, Away    int64 // time in towns, and with another window in front
	Trips         int   // visits to town
	Trades, Taken int   // trades with other players, and passive points taken
	Area, Seed    string
	AreaLevel     int
	Last, Hidden  int64 // the last line, and since when another window is in front
}

type AreaLog struct {
	Secs           int64
	Visits, Deaths int
	Level          int
}

type LevelMark struct {
	Level, Deaths int
	Secs, At      int64 // time played when you got there, and when that was
}

type DeathMark struct {
	Area             string
	AreaLevel, Level int
	At               int64
}

type MapRun struct {
	Area, Seed    string
	Level, Deaths int
	Secs          int64
	Lines         []string `json:",omitempty"` // what was on its waystone, for the ones you checked
}

func townish(area string) bool {
	return strings.HasSuffix(area, "town") || isHideout(area)
}

// isHideout leaves out the maps where you win a hideout. Those have monsters.
func isHideout(area string) bool {
	return strings.Contains(area, "Hideout") && !strings.HasPrefix(area, "Map")
}

func (d *Diary) feed(e event, hero string, r Run, tracking bool) {
	if !r.On || !tracking && !(e.kind == "level" && e.a == hero) {
		if e.kind == "area" { // where you are when your character first shows up
			d.Area, d.Seed, d.AreaLevel = e.a, e.b, e.n
		}
		d.focus(e)
		d.Last = e.at
		return
	}
	d.repair()
	if gap := e.at - d.Last; d.Last > 0 && gap > 0 && gap <= quietGap {
		d.Days[time.Unix(e.at, 0).UTC().Format("2006-01-02")] += gap
		if d.Hidden > 0 {
			d.Away += gap
		}
		if townish(d.Area) {
			d.Town += gap
		} else if d.Area != "" {
			d.here().Secs += gap
			if m := d.mapNow(); m != nil {
				m.Secs += gap
			}
		}
	}
	if e.at > 0 {
		d.Last = e.at
	}
	d.focus(e)
	switch e.kind {
	case "trade":
		d.Trades++
	case "passive":
		d.Taken++
	case "area":
		same := e.a == d.Area && e.b == d.Seed
		d.Area, d.Seed, d.AreaLevel = e.a, e.b, e.n
		if same {
			return
		}
		if townish(e.a) {
			d.Trips++
			return
		}
		h := d.here()
		h.Visits, h.Level = h.Visits+1, e.n
		if areas[e.a].Map && d.mapNow() == nil {
			d.Maps = last(append(d.Maps, MapRun{Area: e.a, Seed: e.b, Level: e.n}), 200)
		}
	case "level":
		if e.a != hero {
			return
		}
		if n := len(d.Levels); n > 0 && e.n <= d.Levels[n-1].Level { // a new character with an old name
			*d = Diary{Areas: map[string]*AreaLog{}, Days: map[string]int64{}, Last: e.at, Area: d.Area, Seed: d.Seed, AreaLevel: d.AreaLevel}
		}
		if d.Area != "" && !townish(d.Area) && d.here().Visits == 0 { // you were here before the app knew it was you
			h := d.here()
			h.Visits, h.Level = 1, d.AreaLevel
		}
		d.Levels = append(d.Levels, LevelMark{e.n, r.Deaths, r.Secs, e.at})
	case "death":
		if e.a != hero {
			return
		}
		d.Fallen = last(append(d.Fallen, DeathMark{d.Area, d.AreaLevel, r.Level, e.at}), 60)
		if d.Area != "" && !townish(d.Area) {
			d.here().Deaths++
		}
		if m := d.mapNow(); m != nil {
			m.Deaths++
		}
	}
}

// focus notes when another window comes to the front, whoever is playing.
func (d *Diary) focus(e event) {
	if e.kind == "focus" {
		if d.Hidden = 0; e.n == 0 {
			d.Hidden = e.at
		}
	}
}

// repair fills what's missing, in a new diary or a damaged file.
func (d *Diary) repair() {
	if d.Areas == nil {
		d.Areas = map[string]*AreaLog{}
	}
	if d.Days == nil {
		d.Days = map[string]int64{}
	}
	for id, x := range d.Areas {
		if x == nil {
			delete(d.Areas, id)
		}
	}
}

func (d *Diary) here() *AreaLog {
	if d.Areas[d.Area] == nil {
		d.Areas[d.Area] = &AreaLog{}
	}
	return d.Areas[d.Area]
}

// mapNow finds the map you're in. Going to town and back leads to the same one.
func (d *Diary) mapNow() *MapRun {
	for i := len(d.Maps) - 1; i >= 0 && i > len(d.Maps)-4; i-- {
		if m := &d.Maps[i]; m.Area == d.Area && m.Seed == d.Seed {
			return m
		}
	}
	return nil
}

func last[T any](l []T, n int) []T {
	if len(l) > n {
		return l[len(l)-n:]
	}
	return l
}

func areaName(id string) string {
	if n := areas[id].Name; n != "" {
		return n
	}
	return "an unknown area"
}

// actTime is how long you were in the areas of one act, next to your best with another character.
type actTime struct {
	Act        int
	Secs, Best int64 // Best is 0 when no other character finished this act
	Now        bool  // you're still in it
}

// actSecs adds up the time in each act's areas, without towns. It returns nil when the diary misses the start.
func (d *Diary) actSecs() (secs map[int]int64, latest int) {
	if d == nil || len(d.Levels) == 0 || d.Levels[0].Level > 3 {
		return nil, 0
	}
	secs = map[int]int64{}
	for id, x := range d.Areas {
		if ar := areas[id]; x != nil && !townish(id) && campaignRe.MatchString(id) {
			secs[ar.Act] += x.Secs
			latest = max(latest, ar.Act)
		} else if ar.Map {
			latest = 99
		}
	}
	return
}

// actTimes compares this character with the others you followed. It's empty when there is nothing to compare.
func (a *App) actTimes() (out []actTime) {
	mine, latest := a.diary.actSecs()
	best := map[int]int64{}
	for name, k := range a.S.Others {
		if k == nil || k.Snap == nil || name == a.S.Hero {
			continue
		}
		secs, reached := k.Snap.Diary.actSecs()
		for act, s := range secs {
			if act < reached && s > 0 && (best[act] == 0 || s < best[act]) {
				best[act] = s
			}
		}
	}
	compared := false
	for act := 1; act <= 6; act++ {
		if s := mine[act]; s > 0 {
			out = append(out, actTime{act, s, best[act], act == latest})
			compared = compared || best[act] > 0
		}
	}
	if !compared {
		return nil
	}
	return
}

// diaryView is the part of the diary the page shows.
func (a *App) diaryView() obj {
	d := a.diary
	if d == nil || !a.run.On {
		return nil
	}
	type place struct {
		Name           string
		Secs           int64
		Visits, Deaths int
		Level          int
	}
	places := []place{}
	for id, x := range d.Areas {
		places = append(places, place{areaName(id), x.Secs, x.Visits, x.Deaths, x.Level})
	}
	sort.Slice(places, func(i, j int) bool {
		return places[i].Secs > places[j].Secs || places[i].Secs == places[j].Secs && places[i].Name < places[j].Name
	})
	fallen := []obj{}
	for i := len(d.Fallen) - 1; i >= 0 && len(fallen) < 12; i-- {
		f := d.Fallen[i]
		fallen = append(fallen, obj{"area": areaName(f.Area), "areaLevel": f.AreaLevel, "level": f.Level, "at": f.At})
	}
	maps, mapSecs, mapDeaths, best := []obj{}, int64(0), 0, 0
	for i := len(d.Maps) - 1; i >= 0; i-- {
		m := d.Maps[i]
		mapSecs, mapDeaths, best = mapSecs+m.Secs, mapDeaths+m.Deaths, max(best, m.Level)
		if len(maps) < 10 {
			maps = append(maps, obj{"name": areaName(m.Area), "level": m.Level, "secs": m.Secs, "deaths": m.Deaths})
		}
	}
	days := []obj{}
	for k, v := range d.Days {
		days = append(days, obj{"day": k, "secs": v})
	}
	sort.Slice(days, func(i, j int) bool { return days[i]["day"].(string) > days[j]["day"].(string) })
	return obj{"areas": places[:min(len(places), 40)], "places": len(places), "levels": append([]LevelMark{}, last(d.Levels, 30)...), "fallen": fallen, "maps": maps, "mapCount": len(d.Maps), "mapSecs": mapSecs, "mapDeaths": mapDeaths, "mapBest": best, "deadly": d.deadly(),
		"days": days[:min(len(days), 14)], "town": d.Town, "away": d.Away, "trips": d.Trips, "trades": d.Trades, "taken": d.Taken}
}

// xpHere is the share of experience you earn at your level in this area, or -1 when that means nothing.
// It's the formula Path of Building 2 uses. The game itself doesn't show it.
func (a *App) xpHere() int {
	level, area := a.level(), a.areaLevel
	if level == 0 || level >= 100 || area == 0 || townish(a.area) || !a.tracking {
		return -1
	}
	return xpShare(level, area)
}

func xpShare(level, area int) int {
	monsters := float64(area)
	if over := monsters - 70; over > 0 { // above 70, monsters count as a lower level than they are
		monsters -= over * (over + 1) / 2 * 0.06
	}
	off := math.Max(0, math.Abs(float64(level)-monsters)-float64(3+level/16))
	l := float64(level + 5)
	share := math.Pow(l/(l+math.Pow(off, 2.5)), 1.5)
	if level >= 95 { // the last levels are slower everywhere
		share *= lastLevels[min(level, 99)-95] / (1 + 0.1*float64(level-94))
	}
	return max(1, int(math.Round(100*share)))
}

var lastLevels = []float64{0.935, 0.885, 0.813, 0.7175, 0.6}

// onDeath says what's most worth fixing, while it still stings.
func (a *App) onDeath() {
	text := "It happens. Nothing in your gear stands out."
	for _, c := range a.readyCheck() {
		if !c.OK && !strings.Contains(c.Text, "permanent reward") {
			text = "Worth fixing: " + c.Text + "."
			break
		}
	}
	n := 0
	if m := a.diary.mapNow(); m != nil { // each run of a map is a new one
		n = m.Deaths
	} else if h := a.diary.Areas[a.diary.Area]; h != nil {
		n = h.Deaths
	}
	if n >= 3 {
		text += " That's " + plural(n, "death", "deaths") + " here. Leveling up somewhere easier first can help."
	}
	a.alert("warn", "You died in "+areaName(a.diary.Area), text, false)
}
