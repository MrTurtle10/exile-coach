package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Change is one thing an item or a passive point changes: a percentage, or words such as "30% → 12%".
type Change struct {
	Name   string
	Change any
}

// Skill is what the calculator says about one of your skills.
type Skill struct {
	Name, Set, Kind string
	DPS             *float64 // nil when it has no number, such as a curse
	Count           int      // how many minions you can have
	PerUse, Granted bool     // PerUse: the number is for one use, not for one second
	Notes           []string
	broken          string // why you can't use it with what you hold
}

// UnmarshalJSON reads the calculator's words. It gives perUse as a number, next to a dps of 0 for a skill you only use now and then.
func (s *Skill) UnmarshalJSON(b []byte) error {
	var x struct {
		Name, Set, Kind string
		DPS             *float64
		PerUse, Count   float64
		Granted         bool
		Unknown         bool // you can't use it now, or nobody knows its number
		Notes           []string
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	*s = Skill{Name: x.Name, Set: x.Set, Kind: x.Kind, DPS: x.DPS, Count: int(x.Count), Granted: x.Granted}
	switch {
	case x.Unknown:
		s.DPS = nil
	case (x.DPS == nil || *x.DPS == 0) && x.PerUse > 0:
		s.DPS, s.PerUse = &x.PerUse, true
	}
	for _, n := range x.Notes {
		if why, ok := strings.CutPrefix(n, "It can't be used: "); ok {
			s.broken = why
		}
		if s.PerUse || !strings.HasPrefix(n, "This skill is counted per use") { // some skills have both numbers
			s.Notes = append(s.Notes, n)
		}
	}
	return nil
}

// Sums are the calculator's numbers for a character.
type Sums struct {
	Skills   []Skill
	Stats    map[string]float64
	Warnings []string
}

var (
	shortOf  = regexp.MustCompile(`^You have (\d+) (\w+), but (.+?) needs? (\d+)\.`)
	offTree  = regexp.MustCompile(`^(\d+) of your passive points are not on this version of the tree`)
	badHands = "weapon is not usable"
)

// UnmarshalJSON keeps one number for each skill and says the calculator's warnings in words for a player.
func (s *Sums) UnmarshalJSON(b []byte) error {
	type plain Sums
	var x plain
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	seen, warnings := map[string]bool{}, x.Warnings
	*s = Sums{Stats: x.Stats}
	for _, k := range x.Skills {
		if seen[k.Name+k.Set] {
			continue // another part of the same skill. The main one comes first
		}
		seen[k.Name+k.Set] = true
		s.Skills = append(s.Skills, k)
		if strings.Contains(k.broken, badHands) {
			warnings = append(warnings, k.Name+wrongWeapon)
		}
	}
	for _, w := range warnings {
		if m := shortOf.FindStringSubmatch(w); m != nil {
			w = fmt.Sprintf("You may be short of %s. I count %s, and %s needs %s. Check on the Points tab that I have the right picks for your attribute points.", m[2], m[1], m[3], m[4])
		} else if m := offTree.FindStringSubmatch(w); m != nil {
			n, _ := strconv.Atoi(m[1])
			w = plural(n, "of your passive points isn't", "of your passive points aren't") + " connected to the rest, so I left them out. Tick the points in between on the Points tab."
		}
		if name, ok := strings.CutSuffix(w, " can't be held with your other weapon, so it is not counted."); ok {
			w = name + inTheWay
		}
		if w == "Your unreserved Spirit is negative" { // you do have the Spirit, or the gem wouldn't work
			w = "I count less Spirit than you have. Tick the permanent rewards you got in the Journal."
		}
		s.Warnings = append(s.Warnings, w)
	}
	return nil
}

const (
	wrongWeapon = " doesn't work with the weapon you hold."
	inTheWay    = " can't be held together with that weapon, so I left it out."
)

// Numbers is what the page shows on the Build tab.
type Numbers struct {
	Sums
	Against string // what the damage is measured against
	Assumed bool   // no gem is ticked, so the guide's gems count
	Items   int
}

type gain struct {
	name    string
	percent float64
}

// counter keeps the calculator's answers. It works only when somebody looks at them, so the game keeps the memory.
type counter struct {
	engine  *Engine
	wake    chan bool
	wanted  bool // a tab with numbers is open
	busy    bool
	problem string
	key     string // the question the numbers below answer
	who     string // the character and guide they belong to
	failed  string // the last question that got no answer, and when
	at      time.Time
	numbers *Numbers
	points  map[string][]Change
	stats   map[string][]gain // by the line in statNames
	life    map[string]float64
	fit     fitCheck
	slots   slotNumbers
	raises  map[string]float64 // what raising a gem adds to its own damage, in percent
	build   counts             // see build.go
	deep    *deep
	pinned  map[string]string // the pinned items that were judged, and for which character
}

const enemyCampaign, enemyMaps = "None", "Boss"

// character describes your character to the calculator. It returns nil when too little is known.
func (a *App) character() (char obj, assumed bool) {
	i, h := a.stageIndex(), a.heroes[a.S.Hero]
	if i < 0 || h == nil || a.wrongClass() != "" {
		return nil, false
	}
	class, asc := classOf(h.Class), ""
	if ascendID[h.Class] != "" {
		asc = h.Class
	}
	st := a.S.Build.Stages[i]
	var nodes, set1, set2 []string
	held := map[string]bool{}
	for id := range a.alloc {
		held[id] = true
	}
	for id := range a.S.Fixed {
		held[id] = true
	}
	for id := range held {
		switch {
		case !a.has(id) || len(passives[id].Start) > 0:
		case strings.HasSuffix(passives[id].Name, " Mastery") && len(passives[id].Stats) == 0: // only a picture on the tree
		case a.alloc[id] && a.plain[id]:
			nodes = append(nodes, id)
		case contains(st.Set1, id) && !contains(st.Main, id):
			set1 = append(set1, id)
		case contains(st.Set2, id) && !contains(st.Main, id):
			set2 = append(set2, id)
		default:
			nodes = append(nodes, id)
		}
	}
	for _, l := range [][]string{nodes, set1, set2} {
		slices.Sort(l) // the same character always gives the same question
	}
	gear := map[string]string{}
	for slot, it := range a.S.Worn {
		gear[slot] = it.text()
	}
	setup, assumed := a.gemsHeld(i)
	gems := []obj{}
	for _, g := range setup {
		if !assumed && !a.S.Gems[g.Name] {
			continue
		}
		sup := []string{}
		for _, s := range g.Supports {
			if assumed || a.S.Gems[g.Name+"+"+s] {
				sup = append(sup, s)
			}
		}
		level := a.S.GemLevels[a.S.Hero][g.Name]
		if level == 0 {
			level = max(gemCap(h.Level), 1)
		}
		if !assumed {
			sup = append(sup, a.ownSupports(g.Name)...)
		}
		gems = append(gems, obj{"name": g.Name, "level": level, "supports": sup, "set": weaponSet(g.Set)})
	}
	granted := []obj{}
	for _, x := range a.extraSkills(Stage{Title: st.Title, Gems: setup}) {
		sup := a.ownSupports(x.Name)
		if x.Gear {
			if len(sup) > 0 {
				granted = append(granted, obj{"name": x.Name, "supports": sup})
			}
			continue
		}
		level := x.Level
		if level == 0 {
			level = max(gemCap(h.Level), 1)
		}
		gems = append(gems, obj{"name": x.Name, "level": level, "supports": sup, "set": ""})
	}
	got := []string{}
	for _, q := range a.quests() {
		if a.S.Visited[q.key()] {
			got = append(got, q.Reward)
		}
	}
	picks := map[string]string{"default": attrNames[a.S.Build.mainAttr()]}
	plan := a.attrPlan()
	for id := range a.attrPoints() {
		if a.has(id) {
			picks[id] = a.tookAttr(id)
		} else if x, ok := plan.ByID[id]; ok {
			picks[id] = x.Pick
		}
	}
	act, enemy := max(a.act, 1), enemyCampaign
	if a.endgame {
		act, enemy = 0, enemyMaps
	}
	config := obj{}
	if usesZenith(gems) || usesZenith(granted) { // the game's own number counts it while your mana is full
		config["conditionFullMana"] = true
	}
	return obj{"config": config, "class": class, "ascendancy": asc, "level": h.Level, "nodes": nodes, "set1": set1, "set2": set2, "attribute": picks,
		"act": act, "gear": gear, "gems": gems, "granted": granted, "rewards": got, "enemy": enemy}, assumed
}

// usesZenith says whether a skill has the support that works only above 90% mana.
func usesZenith(gems []obj) bool {
	return slices.ContainsFunc(gems, func(g obj) bool {
		return slices.ContainsFunc(g["supports"].([]string), func(s string) bool { return strings.HasPrefix(s, "Zenith") })
	})
}

// gemsHeld picks the gems to count. At the start of a new stage you still use the old ones, until you tick a new one.
// With nothing ticked at all, it's what the guide wants now.
func (a *App) gemsHeld(i int) (gems []Gem, assumed bool) {
	for j := i; j >= 0; j-- {
		if l := a.S.Build.Stages[j].Gems; slices.ContainsFunc(l, func(g Gem) bool { return a.S.Gems[g.Name] }) {
			return l, false
		}
	}
	return a.S.Build.Stages[i].Gems, true
}

// mainAttribute is what most players of a class pick for attribute points. The build's own needs come first, see mainAttr.
var mainAttribute = map[string]string{"Warrior": "Strength", "Mercenary": "Strength", "Ranger": "Dexterity", "Huntress": "Dexterity", "Monk": "Dexterity",
	"Sorceress": "Intelligence", "Witch": "Intelligence", "Druid": "Intelligence", "Duelist": "Strength", "Shadow": "Dexterity"}

// cannotUse is a line the game puts before the name of an item you can't wear yet. The calculator would take it for the name.
var cannotUse = regexp.MustCompile(`(?m)^You cannot use this item\..*\n(?:--------\r?\n)?`)

// text is the item as the game copies it. Items saved by older versions kept only their stats, so it is put together from those.
func (it Item) text() string {
	if it.Raw != "" {
		return cannotUse.ReplaceAllString(it.Raw, "")
	}
	base := it.Base
	if base == "" {
		base = it.Name
	}
	b := fmt.Sprintf("Item Class: %s\nRarity: %s\n", it.Class, it.Rarity)
	if name := strings.TrimSuffix(strings.TrimSuffix(it.Name, base), ", "); name != "" && (it.Rarity == "Rare" || it.Rarity == "Unique") {
		b += name + "\n" + base
	} else {
		b += it.Name
	}
	lines := []string{}
	for _, m := range append(slices.Clone(it.Mods), it.Bad...) {
		if !defence.MatchString(m) {
			lines = append(lines, m)
		}
	}
	return b + "\n--------\nItem Level: 1\n--------\n" + strings.Join(lines, "\n") + "\n"
}

// count asks for fresh numbers. Many calls in a row lead to one calculation.
func (a *App) count() {
	select {
	case a.sums.wake <- true:
	default:
	}
}

// keepCount answers those calls, one at a time and outside the lock.
func (a *App) keepCount() {
	for range a.sums.wake {
		a.countItem()
		a.countSupports()
		a.countAll()
		a.countSlots()
		a.countDeep() // somebody is waiting for this one
		a.countPinned()
		a.countBuild()
	}
}

// who names the character and the guide on screen, so nobody ever sees the numbers of another one.
func (a *App) who() string {
	h, b := a.heroes[a.S.Hero], a.S.Build
	if h == nil || b == nil || a.wrongClass() != "" {
		return ""
	}
	return strings.Join([]string{h.Name, classOf(h.Class), b.Name, b.URL}, "|")
}

// counted says whether there are numbers for the character on screen.
func (a *App) counted() bool {
	return a.sums.numbers != nil && a.sums.who != "" && a.sums.who == a.who()
}

// charKey is the same for two characters that get the same numbers.
func charKey(char obj, more []string) string {
	b, _ := json.Marshal(char)
	return string(b) + strings.Join(more, ",")
}

// useNumbers turns the calculator on or off. Without it, only the guide judges an item.
func (a *App) useNumbers(on bool) {
	a.S.NoNumbers = !on
	a.sums.engine.off.Store(!on)
	if on {
		a.count()
		return
	}
	a.sums.forget()
	a.sums.fit, a.sums.slots = fitCheck{skill: a.sums.fit.skill}, slotNumbers{}
	a.sums.build, a.sums.deep = counts{}, nil
	a.sums.problem, a.sums.failed = "", ""
	if r := a.last; r != nil && r.counted != "" {
		r.Swap, r.Numbers, r.Damage, r.Watch, r.counted, r.Counting = r.guideSays, "", nil, nil, "", false
		r.Reason, r.Need, r.Warn, r.Next, r.Full = r.guideReason, "", nil, "", nil
		r.WithRune = ""
		a.conclude(r)
	}
	go a.sums.engine.Stop() // it waits for the question it's working on
}

// countItem compares the item checked last with the one you wear. It does so again when your character has changed.
func (a *App) countItem() {
	a.mu.Lock()
	r := a.last
	char, assumed := a.character()
	if a.S.NoNumbers || r == nil || r.same || r.slotKey == "" || char == nil || len(slotsFor(r.Item)) == 0 {
		a.mu.Unlock()
		return
	}
	order := a.mainSkills()
	key := charKey(char, order)
	if r.counted == key {
		a.mu.Unlock()
		return
	}
	if r.counted == "" {
		r.guideSays, r.guideReason = r.Swap, r.Reason
	}
	r.Need, r.Warn, r.Next, r.Full, r.edge, r.failed, r.assumed = "", nil, "", nil, 0, false, assumed
	r.WithRune = ""
	r.Swap, r.Reason, r.Numbers, r.Damage, r.Watch = r.guideSays, r.guideReason, "", nil, nil
	r.counted, r.Counting = key, true
	a.conclude(r)
	question := map[string]any{"op": "swap", "char": char, "slot": r.slotKey, "item": r.Item.text()}
	if strings.Contains(r.slotKey, "hand") { // the quick way loses what the other hand holds when a sceptre changes
		question["full"] = true
	}
	engine, sure := a.sums.engine, a.sure(assumed)
	a.push()
	a.mu.Unlock()

	var got struct{ Before, After Sums }
	err := engine.askInto(question, &got)
	if other := map[string]string{"Left ring": "Right ring", "Right ring": "Left ring"}[r.slotKey]; other != "" && err == nil {
		a.otherRing(r, other, question, &got.Before, &got.After, order, sure.aim)
	}
	var full struct{ Before, After Sums }
	better := ""
	if err == nil {
		a.mu.Lock()
		question["slot"], better = r.slotKey, atFull(r.Item)
		a.mu.Unlock()
	}
	if better != "" {
		question["item"] = better
		if engine.askInto(question, &full) != nil {
			better = ""
		}
	}
	var runed struct{ Before, After Sums }
	var runes []string
	if err == nil {
		a.mu.Lock()
		aim := sure.aim
		if sure.mapping {
			aim = 75
		}
		text := ""
		if yours, worn := a.S.Worn[r.slotKey]; worn && r.HasEquipped {
			text, runes = withRunes(r.Item, yours, got.After.Stats, aim, a.level())
		}
		question["slot"] = r.slotKey
		a.mu.Unlock()
		if text != "" {
			question["item"] = text
			if engine.askInto(question, &runed) != nil {
				runes = nil
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.counted != key { // the calculator was turned off meanwhile
		return
	}
	r.Counting = false
	if errors.Is(err, errOff) {
		r.counted = ""
	} else if err != nil {
		r.Watch, r.failed = []string{"I couldn't work out its damage. " + sentence(err)}, true
	} else {
		r.Damage = withPools(changes(got.Before, got.After, order, 3), got.Before.Stats, got.After.Stats)
		r.Watch = news(got.Before.Warnings, got.After.Warnings, 3)
		if strings.Contains(r.slotKey, "Main hand") {
			lost := []string{}
			for _, s := range top(got.Before.Skills, order, 3) {
				if !s.Granted && dpsOf(got.After.Skills, s.Name, s.Set) == 0 {
					lost = append(lost, s.Name+" doesn't work with this weapon.")
				}
			}
			r.Watch = append(lost, slices.DeleteFunc(r.Watch, func(w string) bool { return strings.HasSuffix(w, wrongWeapon) })...)
		}
		tried := *r
		weigh(r, got.Before, got.After, order, sure)
		if len(runes) > 0 && r.CanWear && (r.Swap == "keep" || r.Swap == "even") {
			if weigh(&tried, runed.Before, runed.After, order, sure); tried.Swap == "swap" {
				if e, first, _, _ := compared(runed.Before, runed.After, order, max(sure.aim, 30)); e.value() >= 8 {
					r.WithRune = runeSays(runes, e.says(first))
				}
			}
		}
		aim := sure.aim
		if sure.mapping {
			aim = 75
		}
		e, first, _, least := compared(got.Before, got.After, order, aim)
		r.edge = e.value()
		if r.HasEquipped {
			r.Warn = lossesOf(got.Before, got.After, e, first, least, aim).list
		}
		r.Next = a.nextAct(got.Before.Stats, got.After.Stats)
		if better != "" {
			for _, c := range changes(got.After, full.After, order, 1) {
				if v, ok := c.Change.(float64); ok && v >= 1 {
					r.Full = append(r.Full, c)
				}
			}
		}
	}
	a.conclude(r)
	if a.last == r {
		a.popUp("", false)
	}
	a.push()
}

// otherRing compares a ring with the one on your other hand too, and takes the better swap of the two.
func (a *App) otherRing(r *ItemReport, slot string, question map[string]any, before, after *Sums, order []string, aim float64) {
	a.mu.Lock()
	_, worn := a.S.Worn[slot]
	engine := a.sums.engine
	a.mu.Unlock()
	if !worn {
		return
	}
	var got struct{ Before, After Sums }
	question = maps.Clone(question)
	question["slot"] = slot
	if engine.askInto(question, &got) != nil {
		return
	}
	one, _, _, _ := compared(*before, *after, order, aim)
	two, _, _, _ := compared(got.Before, got.After, order, aim)
	if two.value() <= one.value()+2 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	i := a.stageIndex()
	if i < 0 || a.last != r {
		return
	}
	b := *a.S.Build // the same guide with only that ring in it
	b.Stages = slices.Clone(b.Stages)
	b.Stages[i].Gear = slices.DeleteFunc(slices.Clone(b.Stages[i].Gear), func(g Gear) bool { return g.Class == "ring" && g.Slot != slot })
	n, err := judge(r.Item, &b, i, a.S.Worn, a.level())
	if err != nil || n.slotKey != slot || n.same {
		return
	}
	n.Craft, n.counted, n.Counting, n.guideSays, n.guideReason, n.assumed = r.Craft, r.counted, r.Counting, n.Swap, n.Reason, r.assumed
	*r, *before, *after = *n, got.Before, got.After
}

// news lists the warnings that only the second character gets. A changed number in one is no news.
func news(before, after []string, limit int) (out []string) {
	plain := func(s string) string { return number.ReplaceAllString(s, "#") }
	old := map[string]bool{}
	for _, w := range before {
		old[plain(w)] = true
	}
	for _, w := range after {
		if !old[plain(w)] && len(out) < limit {
			out = append(out, w)
		}
	}
	return
}

// question is what countAll would ask now: your character, the points to try, and a key that changes with them.
func (a *App) question() (char obj, assumed bool, points []string, key string) {
	if char, assumed = a.character(); char == nil {
		return
	}
	st := a.S.Build.Stages[a.stageIndex()]
	points = slices.Concat(a.next(mainPts, 3), a.nextHere(st.Set1), a.nextHere(st.Set2), a.nextAscend())
	return char, assumed, points, charKey(char, append(slices.Clone(points), a.mainSkills()...))
}

// countAll works out your totals, the next points and which stats help most. It does so only while a tab shows them.
func (a *App) countAll() {
	a.mu.Lock()
	char, assumed, points, key := a.question()
	if char == nil {
		a.sums.forget()
	}
	if a.S.NoNumbers || !a.sums.wanted || char == nil || key == a.sums.key || key == a.sums.failed && time.Since(a.sums.at) < time.Minute {
		a.mu.Unlock()
		return
	}
	a.sums.key, a.sums.busy = key, true
	who, level := a.who(), a.level()
	order, items, engine := a.mainSkills(), len(a.S.Worn), a.sums.engine
	highest, behind := gemCap(level), []string{}
	for _, n := range order {
		if own := a.S.GemLevels[a.S.Hero][n]; !assumed && own > 0 && own < highest && len(behind) < 5 {
			behind = append(behind, n)
		}
	}
	_, armed := a.S.Worn[set1Main]
	attacker := armed && newProfile(a.S.Build, a.stageIndex(), a.S.Worn, level).attacker
	a.push()
	a.mu.Unlock()

	n := &Numbers{Assumed: assumed, Items: items, Against: "a normal monster"}
	if char["enemy"] == enemyMaps {
		n.Against = "a map boss"
	}
	type row struct {
		ID      any
		Mod     string
		Unknown bool
		Taken   bool // you have this point already, so the numbers are what you'd lose
		Skills  []struct {
			Name    string
			Percent float64
		}
		Stats map[string]float64
	}
	gains := func(r row) (out []gain) {
		for _, s := range r.Skills {
			if !slices.ContainsFunc(out, func(g gain) bool { return g.name == s.Name }) { // the main part of a skill comes first
				out = append(out, gain{s.Name, s.Percent})
			}
		}
		return
	}
	err := engine.askInto(map[string]any{"op": "calc", "char": char}, &n.Sums)
	if !armed {
		n.Warnings = unarmed(n.Warnings)
	}
	main := []string{}
	for _, s := range top(n.Skills, order, 4) {
		main = append(main, s.Name)
	}
	byPoint, byStat, byLife := map[string][]Change{}, map[string][]gain{}, map[string]float64{}
	if a.countItem(); err == nil && len(points) > 0 { // an item you just checked doesn't wait for the rest
		var got struct{ Nodes []row }
		question := map[string]any{"op": "nodes", "char": char, "ids": points}
		if len(main) > 0 {
			question["skills"] = main
		}
		if err = engine.askInto(question, &got); err == nil {
			for _, r := range got.Nodes {
				if !r.Taken {
					byPoint[fmt.Sprint(r.ID)] = asChanges(gains(r), r.Stats, n.Stats)
				}
			}
		}
	}
	if a.countItem(); err == nil {
		mods, stat := []string{}, map[string]string{}
		for _, s := range statNames {
			m := rollAt(s.mod, level, n.Stats)
			mods, stat[m] = append(mods, m), s.mod
		}
		var got struct{ Mods []row }
		question := map[string]any{"op": "mods", "char": char, "mods": mods}
		if len(main) > 0 {
			question["skills"] = main
		}
		if err = engine.askInto(question, &got); err == nil {
			for _, r := range got.Mods {
				if !r.Unknown {
					byStat[stat[r.Mod]] = gains(r)
					byLife[stat[r.Mod]] = share(r.Stats["ehp"], n.Stats["ehp"])
				}
			}
		}
		if a.countItem(); err == nil && attacker { // these do far more on the weapon itself
			got.Mods, question["slot"], question["mods"] = nil, set1Main, onWeapon
			if err = engine.askInto(question, &got); err == nil {
				for _, r := range got.Mods {
					if g := gains(r); len(g) > 0 && !r.Unknown && (len(byStat[r.Mod]) == 0 || g[0].percent > byStat[r.Mod][0].percent) {
						byStat[r.Mod] = g
					}
				}
			}
		}
	}
	raises := map[string]float64{}
	for _, name := range behind {
		if a.countItem(); err != nil {
			break
		}
		var after Sums
		if engine.askInto(map[string]any{"op": "calc", "char": raised(char, name, highest)}, &after) != nil {
			break // a nicety, so the other numbers stay without it
		}
		for _, s := range n.Skills {
			if now := dpsOf(after.Skills, name, s.Set); s.Name == name && s.DPS != nil && *s.DPS > 0 && now > 0 {
				raises[name] = tidy(share(now-*s.DPS, *s.DPS))
				break
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sums.busy, a.sums.problem = false, ""
	if errors.Is(err, errOff) {
		a.sums.forget()
		a.count() // it may be on again by now
	} else if err != nil {
		a.sums.forget()
		a.sums.problem, a.sums.failed, a.sums.at = sentence(err), key, time.Now()
	} else if a.sums.key == key {
		a.sums.who, a.sums.numbers, a.sums.points, a.sums.stats, a.sums.life, a.sums.raises = who, n, byPoint, byStat, byLife, raises
	}
	a.push()
}

// forget drops the numbers. The next look at them asks again.
func (c *counter) forget() {
	c.key, c.who, c.numbers, c.points, c.stats, c.life, c.raises = "", "", nil, nil, nil, nil, nil
}

// unarmed says one thing about all skills that need the weapon the app doesn't know yet.
func unarmed(warnings []string) (out []string) {
	for _, w := range warnings {
		if !strings.HasSuffix(w, wrongWeapon) {
			out = append(out, w)
		}
	}
	if len(out) < len(warnings) {
		out = append(out, "Save your weapon too. Your attacks have no damage without it.")
	}
	return
}

func (e *Engine) askInto(question map[string]any, answer any) error {
	b, err := e.Ask(question, 25*time.Second)
	if errors.Is(err, errStopped) { // it starts again by itself, so one crash goes unnoticed
		b, err = e.Ask(question, 25*time.Second)
	}
	if err == nil && json.Unmarshal(b, answer) != nil {
		err = errors.New("I couldn't read the damage calculator's answer")
	}
	return err
}

// mainSkills lists your skills, the most important first.
func (a *App) mainSkills() []string {
	out := a.guideSkills()
	if i := slices.Index(out, a.S.Main[a.S.Hero]); i > 0 { // the one you picked as your main skill
		out = slices.Insert(slices.Delete(out, i, i+1), 0, a.S.Main[a.S.Hero])
	}
	return out
}

func (a *App) guideSkills() []string {
	out, _ := a.levelOrder()
	return slices.Clone(out)
}

// top picks the skills worth showing: those that deal damage, in the guide's order.
func top(l []Skill, order []string, limit int) (out []Skill) {
	place := func(s Skill) int {
		if i := slices.Index(order, s.Name); i >= 0 {
			return i
		}
		return len(order)
	}
	for _, s := range l {
		if s.DPS != nil && *s.DPS > 0 && !s.Granted && !slices.ContainsFunc(out, func(o Skill) bool { return o.Name == s.Name }) {
			out = append(out, s)
		}
	}
	if len(out) == 0 { // a skill that a weapon grants is all you have at first
		for _, s := range l {
			if s.DPS != nil && *s.DPS > 0 {
				out = append(out, s)
			}
		}
	}
	sort.SliceStable(out, func(x, y int) bool { return place(out[x]) < place(out[y]) })
	return out[:min(limit, len(out))]
}

func share(change, of float64) float64 {
	if of <= 0 {
		return 0
	}
	return change / of * 100
}

// dpsOf looks a skill's number up in a list.
func dpsOf(l []Skill, name, set string) float64 {
	for _, s := range l {
		if s.Name == name && s.Set == set && s.DPS != nil {
			return *s.DPS
		}
	}
	return 0
}

// changes tells two versions of a character apart, for the skills you use most and for staying alive.
func changes(before, after Sums, order []string, limit int) (out []Change) {
	for _, s := range top(before.Skills, order, limit) {
		old, now := *s.DPS, dpsOf(after.Skills, s.Name, s.Set)
		if now >= old*10 { // next to almost nothing, a percentage says little
			out = append(out, Change{s.Name + " damage", fmt.Sprintf("%.0f times the", now/old)})
			continue
		}
		out = append(out, Change{s.Name + " damage", tidy(share(now-old, old))})
	}
	for _, s := range top(after.Skills, order, limit) {
		if dpsOf(before.Skills, s.Name, s.Set) == 0 && len(out) < limit { // there's no percentage from nothing
			out = append(out, Change{s.Name + " damage", "New:"})
		}
	}
	out = append(out, Change{"survival", tidy(tougher(before.Stats, after.Stats))})
	if d := tidy(100 * (after.Stats["moveSpeed"] - before.Stats["moveSpeed"])); d != 0 {
		out = append(out, Change{"movement speed", d})
	}
	if d := after.Stats["spirit"] - before.Stats["spirit"]; d != 0 {
		out = append(out, Change{"Spirit", fmt.Sprintf("%+.0f", d)})
	}
	for _, r := range []string{"fire", "cold", "lightning", "chaos"} {
		x, y := before.Stats[r+"Res"], after.Stats[r+"Res"]
		if d := math.Round(y - x); d != 0 {
			out = append(out, Change{fmt.Sprintf("%s resistance (%.0f%% → %.0f%%)", r, x, y), d})
		}
	}
	return
}

// withPools adds what an item does to your life, energy shield and mana, when that's enough to notice.
func withPools(l []Change, before, after map[string]float64) []Change {
	var pools []Change
	for _, p := range []struct{ key, name string }{{"life", "maximum life"}, {"energyShield", "energy shield"}, {"mana", "maximum mana"}} {
		x, y := before[p.key], after[p.key]
		if d := math.Round(y - x); math.Abs(d) >= max(5, x*0.05) {
			pools = append(pools, Change{p.name, fmt.Sprintf("%+.0f", d)})
		}
	}
	at := slices.IndexFunc(l, func(c Change) bool { return c.Name == "survival" }) + 1
	return slices.Insert(l, at, pools...)
}

func tidy(v float64) float64 { return math.Round(v*10) / 10 }

// asChanges keeps what a passive point changes noticeably.
func asChanges(l []gain, stats, total map[string]float64) (out []Change) {
	for _, g := range l {
		if v := tidy(g.percent); v != 0 {
			out = append(out, Change{g.name, v})
		}
	}
	if v := tidy(share(stats["ehp"], total["ehp"])); v != 0 {
		out = append(out, Change{"survival", v})
	}
	return
}

// sure says whether the numbers are good enough to turn the guide's "keep yours" into "swap". They aren't with most
// of your gear or your gems unknown.
type sure struct {
	full     bool
	leaving  []string // skills the guide drops very soon
	mapping  bool     // the campaign is over, so resistances should be at their cap
	aim      float64  // the resistance to have by now
	uniqueOn bool     // you wear the unique the guide asks for
}

func (a *App) sure(assumed bool) sure {
	i := a.stageIndex()
	st := a.S.Build.Stages[i]
	x := sure{full: !assumed && len(a.S.Worn) >= 6, mapping: a.endgame, aim: resistAim(a.act, a.endgame)}
	near := func(next Stage) bool {
		if next.Level > 0 {
			return a.level() >= next.Level-3
		}
		return st.Act != 0 && float64(a.level()) >= stageEnd(st)-4
	}
	if n := i + 1; n < len(a.S.Build.Stages) && near(a.S.Build.Stages[n]) {
		for _, g := range st.Gems {
			if !slices.ContainsFunc(a.S.Build.Stages[n].Gems, func(o Gem) bool { return o.Name == g.Name }) {
				x.leaving = append(x.leaving, g.Name)
			}
		}
	}
	if r := a.last; r != nil {
		w := a.S.Worn[r.slotKey]
		x.uniqueOn = w.Rarity == "Unique" && slices.ContainsFunc(st.Gear, func(g Gear) bool {
			return g.Unique && strings.Contains(strings.ToLower(w.Name), strings.ToLower(uniqueName(g)))
		})
	}
	return x
}

// losses are the things a player should know before a swap, in plain words.
type losses struct {
	list []string
	need string // an attribute you'd be well short of, so you couldn't wear or use something
	hard bool   // something would stop working
}

var needsMore = regexp.MustCompile(`^You may be short of (\w+)\. I count (\d+), and (.+?) needs (\d+)`)

// shortage reads by how much each attribute falls short.
func shortage(warnings []string) map[string]int {
	out := map[string]int{}
	for _, w := range warnings {
		if m := needsMore.FindStringSubmatch(w); m != nil {
			have, _ := strconv.Atoi(m[2])
			need, _ := strconv.Atoi(m[4])
			out[m[1]] = max(out[m[1]], need-have)
		}
	}
	return out
}

func lossesOf(before, after Sums, e effect, first string, least, aim float64) (x losses) {
	add := func(format string, v ...any) { x.list = append(x.list, fmt.Sprintf(format, v...)) }
	if least <= -10 {
		add("%.0f%% less damage with a main skill", -least)
	}
	if e.survival <= -10 {
		add("%.0f%% less survival", -e.survival)
	}
	for _, k := range elements {
		if was, now := before.Stats[k], after.Stats[k]; now < aim && now <= was-10 {
			add("%s resistance falls to %.0f%%", strings.TrimSuffix(k, "Res"), now)
		}
	}
	if was, now := before.Stats["chaosRes"], after.Stats["chaosRes"]; now <= was-15 {
		add("chaos resistance falls to %.0f%%", now)
	}
	if e.pace <= -5 {
		add("%.0f%% less movement speed", -e.pace)
	}
	if after.Stats["spiritLeft"] < min(0, before.Stats["spiritLeft"]) {
		x.hard = true
		add("too little Spirit for what you use")
	} else if d := before.Stats["spirit"] - after.Stats["spirit"]; d >= 10 {
		add("%.0f less Spirit", d)
	}
	had, lack := shortage(before.Warnings), shortage(after.Warnings)
	for _, n := range attrNames {
		if gap := lack[n]; gap > had[n] {
			if add("you'd be %d %s short", gap, n); gap >= 15 {
				x.need = n
			}
		}
	}
	for _, w := range news(before.Warnings, after.Warnings, 9) {
		switch {
		case needsMore.MatchString(w) || strings.Contains(w, "the calculator gets") || strings.HasSuffix(w, wrongWeapon): // the numbers show that last one
		case strings.HasSuffix(w, inTheWay):
			add("your other hand has no room for what it holds")
		case strings.Contains(w, "not counted"):
			add("one of its lines isn't in the numbers, so read it")
		default:
			x.hard = true
		}
	}
	for _, w := range news(after.Warnings, before.Warnings, 9) {
		if strings.Contains(w, "line is not counted") {
			add("yours has a line that isn't in the numbers")
			break
		}
	}
	x.list = unique(x.list)
	return
}

// weigh corrects the advice with the calculated numbers. What makes you stronger now wins, since you replace most gear
// soon anyway. In endgame the guide's plan is worth a little more, but a clear edge still beats it.
func weigh(r *ItemReport, before, after Sums, order []string, x sure) {
	l, hand := top(before.Skills, order, 3), strings.Contains(r.slotKey, "hand")
	if !r.HasEquipped || r.Swap == "later" || len(l) == 0 && hand || len(l) > 0 && l[0].Granted && dpsOf(after.Skills, l[0].Name, l[0].Set) == 0 {
		return // without a number for damage, a weapon can't be judged, and a skill that comes with a weapon goes with it
	}
	for i, s := range l {
		if contains(x.leaving, s.Name) && (i == 0 || *s.DPS > *l[0].DPS) {
			return
		}
	}
	aim := x.aim
	if x.mapping {
		aim = 75
	} else if aim == 0 {
		aim = 30
	}
	e, first, most, least := compared(before, after, order, aim)
	lost, says, v := lossesOf(before, after, e, first, least, aim), e.says(first), e.value()
	guides := r.Item.Rarity == "Unique" && r.Type == 100 // the build is made around it
	enough := 8.0
	if x.mapping {
		enough = 10
	}
	if x.uniqueOn { // the build is made around the unique you wear, so only a big edge beats it
		enough = 25
	}
	if len(lost.list) > 0 {
		enough *= 1.5
	}
	weak, room := -8.0, max(10, min(35, v/3)) // the more it gives, the more it may cost
	if !hand {
		weak = -5
	}
	swap := r.Swap == "swap" || r.Swap == "catch"
	spirit := after.Stats["spirit"] > before.Stats["spirit"] // worth something that no number shows
	switch {
	case (swap || r.Swap == "even") && most <= weak && e.survival < 15 && v < 0 && !guides && e.dire < 15:
		r.Swap, r.Numbers = "even", ""
		r.Reason = fmt.Sprintf("I'd keep yours for now. This one has stats your guide likes, but %s would lose %.0f%% damage.", first, -least)
		if least <= -99 {
			r.Reason = fmt.Sprintf("I'd keep yours for now. This one has stats your guide likes, but %s wouldn't work with it.", first)
		}
	case swap && v < -4 && !guides && !spirit && x.full:
		r.Swap, r.Numbers = "even", ""
		r.Reason = "I'd keep yours for now. This one fits your guide better, but right now it makes you weaker: " + says + "."
	case (r.Swap == "keep" || r.Swap == "even") && v >= enough && least > -min(room, 20) && e.survival > -room && !lost.hard && lost.need == "" && x.full:
		r.Swap = "swap"
		r.Reason = "Better for you right now: " + says + "."
		r.Numbers = "It isn't what your guide lists here, so swap again when you find a good one that is."
		if x.uniqueOn {
			r.Swap = "catch"
			r.Numbers = "But your guide is built around the unique you wear, and some of what a unique does can't be counted. Read both, and keep yours if you're not sure."
		} else if x.mapping {
			r.Numbers = "It isn't what your guide lists, but it's a clear edge."
		}
		if len(lost.list) > 0 {
			r.Swap = "catch"
			r.Numbers = "Know what it costs: " + strings.Join(lost.list, ", ") + "."
		}
	case swap && lost.need != "":
		r.Swap, r.Need = "later", "Not yet: too little "+lost.need
		r.Numbers = "It's a good item, but " + strings.Join(lost.list, ", ") + ". Save it until you have enough."
	case swap && len(lost.list) > 0 && !guides:
		r.Swap = "catch"
		r.Numbers = "Know what it costs: " + strings.Join(lost.list, ", ") + "."
	}
}

// numbersView is what the page gets to know.
func (a *App) numbersView() obj {
	v := obj{"busy": a.sums.busy, "problem": a.sums.problem, "sums": nil}
	if a.who() == "" || a.S.NoNumbers {
		return obj{"busy": false, "problem": "", "sums": nil}
	}
	if a.counted() {
		_, _, _, key := a.question()
		v["sums"], v["busy"] = a.sums.numbers, a.sums.busy || a.sums.wanted && key != a.sums.key // these are from a moment ago
	}
	return v
}

// gainOf is what a passive point would change for the character on screen.
func (a *App) gainOf(id string) []Change {
	if !a.counted() {
		return nil
	}
	return a.sums.points[id]
}

// exportCode makes the text that Path of Building imports. It runs outside the lock.
func (a *App) exportCode() (string, error) {
	a.mu.Lock()
	char, _ := a.character()
	engine := a.sums.engine
	a.mu.Unlock()
	if char == nil {
		return "", errors.New("load a guide and pick your character first")
	}
	var got struct{ Code string }
	err := engine.askInto(map[string]any{"op": "export", "char": char}, &got)
	return got.Code, err
}
