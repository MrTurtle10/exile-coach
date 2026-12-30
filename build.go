package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// This file answers "what should I do about my build": the best fixes across gear, gems, runes and points, what each
// piece adds, and good points close by. The numbers come from the calculator.

// counts are the calculator's answers behind that. They belong to one question, like the other numbers.
type counts struct {
	key, who string
	busy     bool
	worth    map[string]string // slot -> what you'd lose without it
	supports map[string]float64
	near     []nearView
	runes    []runeView
	missing  []gainRow // supports your guide asks for and you don't have yet
	give     map[string]giveView
}

// giveView is what a point you may refund does for you now.
type giveView struct {
	Says  string  // what you'd lose. Empty when no number changes
	Free  bool    // you can take it back now, because nothing hangs on it
	Value float64 // how much that is, to give the least useful back first
}

type gainRow struct {
	name, skill string
	percent     float64
}

type nearView struct {
	ID, Name, Says string
	Stats          []string
	Points         int
	Guide          bool // your guide takes it too, later
	value          float64
}

type runeView struct {
	Slot, Name, Says string
	Lines            []string
	Free             int
	damage, survival float64
	value            float64
}

// tryRow is one thing the calculator tried, with what it changes.
type tryRow struct {
	statRow
	ID, Name, Slot string
	Lines, Recipe  []string
	Path           []string
	Points, Free   int
	Level          int
	Way            *statRow // what the path to a passive gives without the passive itself
}

func damageText(skill string, percent float64) string {
	return fmt.Sprintf("%+.0f%% %s damage", percent, strings.ReplaceAll(skill, "%", ""))
}

// countBuild fills in the build advice. It comes after everything else, because it is the least urgent.
func (a *App) countBuild() {
	a.mu.Lock()
	char, assumed := a.character()
	if a.S.NoNumbers || !a.sums.wanted || char == nil || assumed || !a.counted() || a.sums.busy {
		a.mu.Unlock()
		return
	}
	order, total := a.mainSkills(), a.sums.numbers.Stats
	key := charKey(char, order)
	if a.sums.build.key == key {
		a.mu.Unlock()
		return
	}
	a.sums.build.key, a.sums.build.busy = key, true
	main := []string{}
	for _, s := range top(a.sums.numbers.Skills, order, 2) {
		main = append(main, s.Name)
	}
	b, i, who := a.S.Build, a.stageIndex(), a.who()
	aim, engine := resistAim(a.act, a.endgame), a.sums.engine
	guide := map[string]bool{}
	for _, s := range b.Stages[i:] {
		for _, id := range s.allPoints() {
			guide[id] = true
		}
	}
	spare := a.refunds()
	spare = spare[:min(len(spare), 40)]
	free := map[string]bool{}
	for _, id := range spare {
		free[id] = a.loose(id)
	}
	missing := map[string][]string{}
	for _, name := range main {
		for _, g := range b.Stages[i].Gems {
			for _, s := range g.Supports {
				if g.Name == name && a.S.Gems[name] && !a.S.Gems[name+"+"+s] && !contains(missing[name], s) && gemKinds[s].Kind == "support" && a.canCut(s) {
					if ok, instead := a.room(name, s); ok && instead == "" { // the sum is for one more, not for a swap
						missing[name] = append(missing[name], s)
					}
				}
			}
		}
	}
	a.push()
	a.mu.Unlock()

	first := ""
	if len(main) > 0 {
		first = main[0]
	}
	c := counts{key: key, who: who, worth: map[string]string{}, supports: map[string]float64{}}
	ask := func(op string, into any, more map[string]any) error {
		a.countItem() // an item you just checked comes first
		q := map[string]any{"op": op, "char": char}
		if len(main) > 0 {
			q["skills"] = main
		}
		maps.Copy(q, more)
		return engine.askInto(q, into)
	}
	var worth struct {
		Items    []tryRow
		Supports []struct {
			Skill, Name string
			Percent     float64
			None        bool
		}
	}
	err := ask("worth", &worth, nil)
	for _, r := range worth.Items {
		if says := r.effectOf(total, total, main, aim).says(first); says != "" {
			c.worth[r.Slot] = says
		}
	}
	for _, s := range worth.Supports {
		if !s.None {
			c.supports[s.Skill+"+"+s.Name] = tidy(s.Percent)
		}
	}
	var got struct{ Near, Runes []tryRow }
	if err == nil {
		err = ask("near", &got, map[string]any{"within": 5, "most": 24})
	}
	for _, r := range got.Near {
		e := r.effectOf(total, total, main, aim)
		n, stats := passiveFor(r.ID, b.Class, b.Ascendancy)
		if r.Way != nil && r.Way.effectOf(total, total, main, aim).value() > e.value()/2 {
			continue // the way there does the work, not this passive
		}
		if v := e.value() / float64(max(r.Points, 1)); v >= 0.5 {
			c.near = append(c.near, nearView{r.ID, n, e.says(first), stats, r.Points, guide[r.ID], v})
		}
	}
	slices.SortStableFunc(c.near, func(x, y nearView) int { return cmp.Compare(y.value, x.value) })
	c.near = c.near[:min(len(c.near), 6)]
	if err == nil {
		err = ask("runes", &got, nil)
	}
	for _, r := range got.Runes {
		e := r.effectOf(total, total, main, aim)
		if v := e.value(); v >= 0.8 {
			c.runes = append(c.runes, runeView{r.Slot, r.Name, e.says(first), r.Lines, r.Free, tidy(e.damage), tidy(e.survival), v})
		}
	}
	slices.SortStableFunc(c.runes, func(x, y runeView) int { return cmp.Compare(y.value, x.value) })
	if err == nil && len(spare) > 0 {
		var got struct{ Nodes []tryRow }
		if err = ask("nodes", &got, map[string]any{"ids": spare}); err == nil {
			c.give = map[string]giveView{}
			for _, r := range got.Nodes {
				e := r.effectOf(total, total, main, aim)
				c.give[r.ID] = giveView{e.says(first), free[r.ID], tidy(-e.value())}
			}
		}
	}
	for name, l := range missing {
		var fit struct {
			Supports []struct {
				Name    string
				Percent float64
			}
		}
		if err == nil && ask("supports", &fit, map[string]any{"skill": name, "supports": l}) == nil { // a nicety
			for _, s := range fit.Supports {
				c.missing = append(c.missing, gainRow{s.Name, name, tidy(s.Percent)})
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sums.build.key != key {
		return
	}
	if err != nil {
		c = counts{key: key}
		if errors.Is(err, errOff) {
			c.key = ""
		}
	}
	a.sums.build = c
	a.push()
}

// Fix is one thing that would make you stronger now.
type Fix struct {
	ID, Title, Why   string
	Says             string // what it adds, in numbers
	Tab, Slot        string // where the page goes when you press it
	Damage, Survival bool   // what it helps with
	Pinned           bool
	value            float64
}

// fixes lists what helps most now, across everything the app knows, the best first.
func (a *App) fixes(first *upgrade) []Fix {
	out, i := []Fix{}, a.stageIndex()
	if i < 0 || a.level() == 0 || a.wrongClass() != "" {
		return out
	}
	add := func(f Fix) {
		f.ID = f.Tab + "|" + f.Title
		f.Pinned = a.S.Goals[a.S.Hero] == f.Title
		out = append(out, f)
	}
	for _, slot := range slotsNow {
		if g := a.slotNow(slot); g != nil && g.Says != "" && g.value >= 5 {
			add(Fix{Title: "Find " + article(plainSlot(slot)), Why: "Look for " + strings.ToLower(strings.Join(g.Want[:min(3, len(g.Want))], ", ")) + ".", Says: g.Says,
				Tab: "Gear", Slot: slot, Damage: g.Damage >= 3, Survival: g.Survival >= 3, value: g.value})
		}
	}
	if first != nil && !first.Now {
		add(Fix{Title: "Find " + article(plainSlot(first.Slot)), Why: first.Why + ".", Tab: "Gear", Slot: first.Slot, Damage: true, Survival: true, value: 9})
	}
	if levels, _ := a.gemLevels()["list"].([]levelRow); levels != nil {
		n := 0
		for _, x := range levels {
			if !x.Behind || !x.Have || n == 3 {
				continue
			}
			n++
			f := Fix{Title: fmt.Sprintf("Raise %s to level %d", x.Name, gemCap(a.level())+x.Bonus), Why: fmt.Sprintf("Use an uncut gem of level %d on it.", gemCap(a.level())), Tab: "Gems", Damage: true, value: 8}
			if x.Bonus > 0 {
				f.Why += fmt.Sprintf(" Your gear adds %d.", x.Bonus)
			}
			if x.Gain != nil { // it only helps that one skill, so a skill that does little counts for little
				f.value = 2 + *x.Gain*a.partOf(x.Name)
				f.Says = damageText(x.Name, *x.Gain)
			}
			add(f)
		}
	}
	for _, m := range a.buildNow().missing {
		if ok, _ := a.room(m.skill, m.name); ok && m.percent >= 1 && !a.S.Gems[m.skill+"+"+m.name] {
			add(Fix{Title: "Add " + m.name + " to " + m.skill, Why: "Your guide uses it, and you can cut it now.", Says: damageText(m.skill, m.percent), Tab: "Gems", Damage: true, value: m.percent})
		}
	}
	seen := map[string]bool{}
	for _, r := range a.runesNow() {
		if !seen[r.Slot] && len(seen) < 2 {
			seen[r.Slot] = true
			add(Fix{Title: "Socket " + article(r.Name), Why: "Your " + plainSlot(r.Slot) + " has a free socket. " + strings.Join(r.Lines, ", ") + ".", Says: r.Says, Tab: "Gear", Slot: r.Slot,
				Damage: r.damage >= 1, Survival: r.survival >= 1, value: r.value * 1.3}) // a rune is easier to get than a good item
		}
	}
	for _, c := range a.readyCheck() {
		if text, ok := strings.CutPrefix(c.Text, "You can use bigger ones now: "); ok && !c.OK && !townish(a.area) { // in town it is on the list to do there
			add(Fix{Title: "Buy a " + strings.ToLower(text), Why: "The shops in town sell it.", Tab: "Gear", Survival: true, value: 10})
		}
	}
	slices.SortStableFunc(out, func(x, y Fix) int { return cmp.Compare(y.value, x.value) })
	gear := 0
	out = slices.DeleteFunc(out, func(f Fix) bool { // a list of nothing but gear would hide the easier things
		gear += btoi(f.Tab == "Gear" && strings.HasPrefix(f.Title, "Find "))
		return gear > 5 && f.Tab == "Gear" && strings.HasPrefix(f.Title, "Find ") && !f.Pinned
	})
	return out[:min(len(out), 10)]
}

// loose says whether a point can be given back now: every other point must still have a way to the start.
func (a *App) loose(id string) bool {
	held := map[string]bool{}
	for _, m := range []map[string]bool{a.alloc, a.S.Fixed} {
		for x := range m {
			if a.has(x) && x != id && len(passives[x].Start) == 0 {
				held[x] = true
			}
		}
	}
	// Only the neighbours can lose their way.
	for _, n := range passives[id].Adj {
		if !held[n] {
			continue
		}
		seen, todo, home := map[string]bool{n: true}, []string{n}, false
		for len(todo) > 0 && !home {
			x := todo[0]
			todo = todo[1:]
			for _, y := range passives[x].Adj {
				home = home || len(passives[y].Start) > 0
				if held[y] && !seen[y] {
					seen[y] = true
					todo = append(todo, y)
				}
			}
		}
		if !home {
			return false
		}
	}
	return true
}

// partOf is how strong a skill is next to your strongest one, from 0 to 1.
func (a *App) partOf(name string) float64 {
	if !a.counted() {
		return 0
	}
	most, mine := 0.0, 0.0
	for _, s := range a.sums.numbers.Skills {
		if s.DPS != nil && !s.PerUse {
			if most = max(most, *s.DPS); s.Name == name {
				mine = max(mine, *s.DPS)
			}
		}
	}
	if most == 0 {
		return 0
	}
	return mine / most
}

// article puts "a" or "an" before a thing, unless it's one of a pair.
func article(s string) string {
	switch {
	case strings.HasSuffix(s, "gloves") || strings.HasSuffix(s, "boots") || strings.HasSuffix(s, "armour"):
		return "better " + s
	case strings.HasSuffix(s, "hand"):
		return "a better item for your " + s
	case slices.Contains([]string{"helmet", "belt", "amulet", "left ring", "right ring"}, s):
		return "a better " + s
	case strings.ContainsRune("AEIOU", rune(s[0])):
		return "an " + s
	}
	return "a " + s
}

// buildNow is the build advice for the character on screen. It may be from a moment ago.
func (a *App) buildNow() counts {
	if !a.counted() || a.sums.build.who != a.sums.who {
		return counts{}
	}
	return a.sums.build
}

func (a *App) runesNow() []runeView { return a.buildNow().runes }

// hitView is how big a single hit of one kind can be before it kills you.
type hitView struct {
	Name  string
	Most  float64
	Worst bool
}

// buildView is what the page shows about the build as a whole.
func (a *App) buildView() obj {
	v := obj{"busy": a.sums.build.busy, "worth": map[string]string{}, "supports": map[string]float64{}, "near": []nearView{}, "runes": []runeView{}, "give": map[string]giveView{}, "hits": []hitView{}, "main": a.S.Main[a.S.Hero], "skills": []string{}}
	if !a.counted() || a.S.NoNumbers {
		return v
	}
	n := a.sums.numbers
	hits, least := []hitView{}, math.Inf(1)
	for _, k := range []string{"physical", "fire", "cold", "lightning", "chaos"} {
		if m := n.Stats[k+"MaxHit"]; m > 0 {
			hits, least = append(hits, hitView{Name: k, Most: math.Round(m)}), min(least, m)
		}
	}
	for i := range hits {
		hits[i].Worst = hits[i].Most == math.Round(least)
	}
	skills := []string{}
	for _, s := range n.Skills {
		if s.DPS != nil && *s.DPS > 0 && !contains(skills, s.Name) && contains(a.guideSkills(), s.Name) {
			skills = append(skills, s.Name)
		}
	}
	v["hits"], v["skills"] = hits, skills
	if b := a.buildNow(); b.worth != nil {
		v["worth"], v["supports"] = b.worth, b.supports
		if b.give != nil {
			v["give"] = b.give
		}
		if b.near != nil {
			v["near"] = b.near
		}
		if b.runes != nil {
			best := []runeView{}
			for _, r := range b.runes { // two for each item are enough to choose from
				same := 0
				for _, o := range best {
					same += btoi(o.Slot == r.Slot)
				}
				if same < 2 {
					best = append(best, r)
				}
			}
			v["runes"] = best
		}
	}
	if spirit := n.Stats["spirit"]; spirit > 0 && !n.Assumed {
		left := n.Stats["spiritLeft"]
		could := []string{}
		for _, g := range a.S.Build.Stages[a.stageIndex()].Gems {
			if gemKinds[g.Name].Kind == "spirit" && !a.S.Gems[g.Name] && opensAt(g.Name) <= a.level() {
				could = append(could, g.Name)
			}
		}
		v["spirit"] = obj{"all": spirit, "left": left, "could": could}
	}
	return v
}

// deep is a search the player asks for: the best uniques for a slot, or the best notable for an amulet.
type deep struct {
	kind, slot, key string
	busy            bool
	problem         string
	rows            []deepRow
	tried           int
}

type deepRow struct {
	Name, Says string
	Lines      []string
	Recipe     []string
	Level      int
	value      float64
}

func (a *App) askDeep(kind, slot string) error {
	if a.S.NoNumbers {
		return errors.New("turn on the damage calculator in Setup first")
	}
	if !a.counted() {
		return errors.New("I need your numbers for this first. Save your gear and tick your gems")
	}
	if kind == "unique" && !contains(slotsNow, slot) {
		return errors.New("I can't compare uniques for that slot")
	}
	a.sums.deep = &deep{kind: kind, slot: slot, busy: true}
	return nil
}

// countDeep answers it, a part at a time so an item you check never waits long.
func (a *App) countDeep() {
	a.mu.Lock()
	d := a.sums.deep
	char, _ := a.character()
	if d == nil || !d.busy || char == nil || !a.counted() || a.S.NoNumbers {
		a.mu.Unlock()
		return
	}
	order, total := a.mainSkills(), a.sums.numbers.Stats
	d.key = charKey(char, order)
	main := []string{}
	for _, s := range top(a.sums.numbers.Skills, order, 2) {
		main = append(main, s.Name)
	}
	aim, engine := resistAim(a.act, a.endgame), a.sums.engine
	a.mu.Unlock()

	first := ""
	if len(main) > 0 {
		first = main[0]
	}
	rows, tried := []deepRow{}, 0
	least := 1.0
	if d.kind == "unique" { // a unique costs something, so it has to do more
		least = 6
	}
	take := func(l []tryRow) {
		for _, r := range l {
			tried++
			e := r.effectOf(total, total, main, aim)
			lines := r.Lines
			if n := strings.Count(strings.Join(lines, " "), "(0-"); n > 3 {
				continue // its stats are a lottery, so an average says nothing
			}
			if d.kind == "anoint" {
				_, lines = passiveFor(r.ID, "", "")
			}
			if v := e.value(); v >= least && e.says(first) != "" {
				rows = append(rows, deepRow{r.Name, e.says(first), lines, r.Recipe, r.Level, v})
			}
		}
	}
	var err error
	q := map[string]any{"char": char}
	if len(main) > 0 {
		q["skills"] = main
	}
	if d.kind == "unique" {
		var got struct{ Uniques []tryRow }
		q["op"], q["slot"] = "uniques", d.slot
		if err = engine.askInto(q, &got); err == nil {
			take(got.Uniques)
		}
	} else {
		q["op"], q["most"] = "anoint", 120
		for from, all := 1, 1; from <= all && err == nil; from += 120 {
			var got struct {
				Anoint []tryRow
				Total  int
			}
			q["from"] = from
			a.countItem()
			if err = engine.askInto(q, &got); err == nil {
				take(got.Anoint)
				all = got.Total
			}
		}
	}
	slices.SortStableFunc(rows, func(x, y deepRow) int { return cmp.Compare(y.value, x.value) })
	a.mu.Lock()
	defer a.mu.Unlock()
	d.busy, d.rows, d.tried = false, rows[:min(len(rows), 8)], tried
	if err != nil {
		d.problem = "I couldn't work this out. " + sentence(err)
	}
	a.push()
}

func (a *App) deepView() obj {
	d := a.sums.deep
	if d == nil || !a.counted() {
		return nil
	}
	char, _ := a.character()
	return obj{"kind": d.kind, "slot": d.slot, "busy": d.busy, "problem": d.problem, "rows": d.rows, "tried": d.tried, "old": !d.busy && char != nil && charKey(char, a.mainSkills()) != d.key}
}

// countPinned looks at the items you pinned again once your character has changed: one that was too weak or too high may be
// the better one now.
func (a *App) countPinned() {
	type job struct {
		raw, slot, text string
	}
	a.mu.Lock()
	char, assumed := a.character()
	if a.S.NoNumbers || char == nil || assumed || a.stageIndex() < 0 || !a.sums.wanted {
		a.mu.Unlock()
		return
	}
	order := a.mainSkills()
	key, jobs := charKey(char, order), []job{}
	aim, engine := resistAim(a.act, a.endgame), a.sums.engine
	for _, c := range a.S.Checked {
		if !c.Pinned || c.Hero != a.S.Hero || a.sums.pinned[c.Raw] == key {
			continue
		}
		it, err := parseItem(c.Raw)
		if err != nil || it.Level > a.level() || slices.ContainsFunc(slices.Collect(maps.Values(a.S.Worn)), func(w Item) bool { return sameItem(w, *it) }) {
			continue
		}
		if r, err := judge(*it, a.S.Build, a.stageIndex(), a.S.Worn, a.level()); err == nil && r.HasEquipped && !r.same {
			jobs = append(jobs, job{c.Raw, r.slotKey, it.text()})
		}
	}
	a.mu.Unlock()
	for _, j := range jobs {
		a.countItem()
		var got struct{ Before, After Sums }
		q := map[string]any{"op": "swap", "char": char, "slot": j.slot, "item": j.text}
		if strings.Contains(j.slot, "hand") {
			q["full"] = true
		}
		if engine.askInto(q, &got) != nil {
			return
		}
		e, first, _, least := compared(got.Before, got.After, order, aim)
		lost := lossesOf(got.Before, got.After, e, first, least, aim)
		a.mu.Lock()
		if a.sums.pinned == nil {
			a.sums.pinned = map[string]string{}
		}
		a.sums.pinned[j.raw] = key
		for i := range a.S.Checked {
			c := &a.S.Checked[i]
			if c.Raw != j.raw || c.Hero != a.S.Hero {
				continue
			}
			was := c.Better
			c.Better, c.Value, c.Known, c.Counted = "", e.value(), true, true
			if e.value() >= 8 && !lost.hard && lost.need == "" {
				c.Better = e.says(first)
				if was == "" {
					a.alert("equip", c.Name+" is better than yours now", "You pinned it earlier. It gives "+c.Better+".", true)
				}
			}
		}
		a.push()
		a.mu.Unlock()
	}
}
