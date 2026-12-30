package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Gear changes every few levels, so what counts is how strong an item makes you now. The guide's list is the goal,
// not the bar. This file works out what each piece could do for you at your level.

// effect is what a change does to a character. Damage and survival are in percent. resist is in points that still count,
// and dire the part of those below zero.
type effect struct{ damage, survival, resist, dire, pace float64 }

// value puts it in one number, in percent of damage. The weights come from playtests with every class: staying alive
// counts nearly as much as damage, and a resistance below zero hurts most.
func (e effect) value() float64 {
	alive := max(-40, min(40, e.survival)) + max(0, min(60, e.survival-40))/2
	return e.damage + 0.8*alive + 0.3*e.resist + 0.35*e.dire + 0.8*e.pace
}

// resistAim is the resistance beyond which more isn't worth much yet.
func resistAim(act int, endgame bool) float64 { return max(30, float64(resistGoal(act, endgame))) }

var elements = []string{"fireRes", "coldRes", "lightningRes"}

// resistGain counts the points of resistance won or lost below what you need, and how many of those are below zero.
func resistGain(before, after map[string]float64, aim float64) (sum, dire float64) {
	for _, e := range elements {
		sum += min(after[e], aim) - min(before[e], aim)
		dire += min(after[e], 0) - min(before[e], 0)
	}
	return
}

var bigHits = []string{"physicalMaxHit", "fireMaxHit", "coldMaxHit", "lightningMaxHit"}

// tougher compares how much two characters survive, in percent. Many small hits alone would make armour look far too good,
// so the biggest single hits count for two thirds.
func tougher(before, after map[string]float64) float64 {
	small, big := share(after["ehp"]-before["ehp"], before["ehp"]), 0.0
	for _, k := range bigHits {
		if before[k] <= 0 || after[k] <= 0 {
			return small
		}
		big += share(after[k]-before[k], before[k]) / float64(len(bigHits))
	}
	return (small + 2*big) / 3
}

// says names the parts of an effect, the biggest first.
func (e effect) says(skill string) string {
	type part struct {
		size float64
		text string
	}
	parts := []part{}
	add := func(v, weight float64, text string) {
		if math.Abs(v) >= 1 {
			parts = append(parts, part{math.Abs(v * weight), fmt.Sprintf(text, v)})
		}
	}
	if skill != "" {
		add(e.damage, 1, "%+.0f%% "+strings.ReplaceAll(skill, "%", "")+" damage")
	}
	add(e.survival, 0.8, "%+.0f%% survival")
	add(e.resist, 0.3, "%+.0f resistance")
	add(e.pace, 0.8, "%+.0f%% movement speed")
	slices.SortStableFunc(parts, func(x, y part) int { return cmp.Compare(y.size, x.size) })
	out := []string{}
	for _, p := range parts {
		out = append(out, p.text)
	}
	return strings.Join(out, ", ")
}

// slotGain is what a decent rare for your level would do in one slot.
type slotGain struct {
	Want     []string // the stats that help most now, with a low roll for your level
	Lucky    string   `json:",omitempty"` // a skill level that can roll here. Those are rare finds, so the comparison leaves them out
	Says     string   // what they'd add together, compared with the item you wear
	value    float64
	Damage   float64
	Survival float64
}

type slotNumbers struct {
	key  string
	busy bool
	by   map[string]slotGain
}

// slotsNow are the slots where a rare for your level can be compared.
var slotsNow = []string{set1Main, set1Off, "Helmet", "Body armour", "Gloves", "Boots", "Belt", "Amulet", "Left ring", "Right ring"}

// offer is a modifier that can land on a slot now.
type offer struct {
	prefix bool
	lines  []string
	keys   []string
	value  float64
}

// newerBase is the best plain base of the same kind that you can wear.
func newerBase(base string, level int) string {
	was, best := bases[plainBase(base)], plainBase(base)
	if was.Kind == "Ring" || was.Kind == "Amulet" || was.Kind == "Belt" { // these differ in what they give, not in how good they are
		if _, known := craftData.bases[best]; known {
			return best
		}
		for _, n := range slices.Sorted(maps.Keys(bases)) {
			if _, known := craftData.bases[n]; known && bases[n].Kind == was.Kind && bases[n].Level <= level {
				return n
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(bases)) {
		b := bases[n]
		if _, known := craftData.bases[n]; known && n == plainBase(n) && b.Kind == was.Kind && b.Armour == was.Armour && b.Grants == was.Grants && b.Level <= level && better(b, bases[best]) {
			best = n
		}
	}
	return best
}

// better compares plain bases of one kind. Weapons go by their damage, because a later one can also be weaker.
func better(b, than Base) bool {
	if b.DPS > 0 && than.DPS > 0 {
		return b.DPS > than.DPS
	}
	return b.Level > than.Level
}

// offers lists what can roll on a base at a level, each at the lowest roll of the tier below the best.
func offers(base string, level int) (out []offer) {
	at, known := craftData.bases[base]
	if !known {
		return nil
	}
	for _, i := range craftData.pools[at] {
		m := craftData.mods[i]
		top := -1
		for t, x := range m.tiers {
			if x.level <= level {
				top = t
			}
		}
		if top < 0 {
			continue
		}
		top = max(top-1, 0) // the best tier is rare
		o := offer{prefix: m.prefix, keys: m.keys}
		for _, l := range m.tiers[top].lines {
			o.lines = append(o.lines, rollRange.ReplaceAllString(l, "$1"))
		}
		out = append(out, o)
	}
	return
}

// best takes three stats that fit together, which is what a decent rare has that you can use. No stat comes twice.
func best(l []offer) (out []offer) {
	slices.SortStableFunc(l, func(x, y offer) int {
		return int(math.Copysign(1, y.value-x.value)) * map[bool]int{true: 0, false: 1}[x.value == y.value]
	})
	left, used := map[bool]int{true: 2, false: 2}, map[string]bool{}
	for _, o := range l {
		if len(out) == 3 || o.value <= 0 || left[o.prefix] == 0 || slices.ContainsFunc(o.keys, func(k string) bool { return used[k] }) {
			continue
		}
		left[o.prefix]--
		for _, k := range o.keys {
			used[k] = true
		}
		out = append(out, o)
	}
	return
}

// onItem says whether a line changes the item itself, such as its damage or armour, and not you.
func onItem(line, slot string) bool {
	t, _ := template(line)
	if strings.Contains(slot, "Main hand") {
		return localWeapon.MatchString(t) || strings.HasPrefix(t, "#% increased critical hit chance") || strings.HasSuffix(t, "to critical hit chance")
	}
	kind := slot == "Helmet" || slot == "Body armour" || slot == "Gloves" || slot == "Boots" || strings.HasPrefix(slot, "Off hand")
	return kind && localDefence.MatchString(t)
}

// ordinary writes a rare item the way the game copies one.
func ordinary(like Item, base string, level int, l []offer) string {
	lines := []string{}
	for _, m := range strings.Split(like.Raw, "\n") { // the base's own stat stays about the same
		if m = strings.TrimSpace(m); strings.HasSuffix(m, "(implicit)") && !strings.HasPrefix(m, "Grants") {
			lines = append(lines, m)
		}
	}
	for _, o := range l {
		lines = append(lines, o.lines...)
	}
	return fmt.Sprintf("Item Class: %s\nRarity: Rare\nOrdinary Find\n%s\n--------\nItem Level: %d\n--------\n%s\n", like.Class, base, level, strings.Join(lines, "\n"))
}

type statRow struct {
	Mod     string
	Unknown bool
	Skills  []struct {
		Name    string
		Percent float64
	}
	Stats map[string]float64
}

// effectOf is what a line does for a character. The resistances can be those without the item it would replace.
func (r statRow) effectOf(total, resists map[string]float64, main []string, aim float64) effect {
	after, had := maps.Clone(total), maps.Clone(total)
	for k, v := range r.Stats {
		after[k] += v
	}
	e := effect{survival: tougher(total, after), pace: 100 * r.Stats["moveSpeed"]}
	for _, k := range elements {
		had[k] = resists[k]
		after[k] = had[k] + r.Stats[k]
		if m := resistLine.FindStringSubmatch(strings.ToLower(r.Mod)); m != nil && m[2]+"Res" == k { // at the cap, the calculator sees no change
			v, _ := strconv.ParseFloat(m[1], 64)
			after[k] = had[k] + v
		}
	}
	e.resist, e.dire = resistGain(had, after, aim)
	n := 0.0
	for _, m := range main {
		for _, s := range r.Skills {
			if s.Name == m {
				e.damage, n = e.damage+s.Percent, n+1
				break
			}
		}
	}
	e.damage /= max(n, 1)
	return e
}

var (
	resistLine   = regexp.MustCompile(`^\+(\d+)% to (fire|cold|lightning) resistance$`)
	elementAdded = regexp.MustCompile(`(?i)^adds .* (?:fire|cold|lightning) damage`)
	ailment      = regexp.MustCompile(`(?i)magnitude of (?:poison|bleeding|ignite)|poison|bleeding|damaging ailments`)
)

// countSlots works out where a new item would help you most right now, and what should be on it.
func (a *App) countSlots() {
	a.mu.Lock()
	char, assumed := a.character()
	if a.S.NoNumbers || !a.sums.wanted || char == nil || !a.counted() || a.sums.busy || len(a.S.Worn) < 4 {
		a.mu.Unlock()
		return
	}
	order, level, total := a.mainSkills(), a.level(), a.sums.numbers.Stats
	key := charKey(char, order)
	if a.sums.slots.key == key {
		a.mu.Unlock()
		return
	}
	a.sums.slots.key, a.sums.slots.busy = key, true
	main := []string{}
	for _, s := range top(a.sums.numbers.Skills, order, 2) {
		if !contains(main, s.Name) {
			main = append(main, s.Name)
		}
	}
	i := a.stageIndex()
	st, p := a.S.Build.Stages[i], newProfile(a.S.Build, i, a.S.Worn, level)
	aim, engine := resistAim(a.act, a.endgame), a.sums.engine
	short := map[string]bool{}
	for _, r := range a.attrPlan().Rows {
		short["# to "+strings.ToLower(r.Name)] = r.Short != ""
	}
	type job struct {
		slot   string
		worn   Item
		base   string
		offers []offer
	}
	jobs, global := []job{}, []string{}
	for _, slot := range slotsNow {
		it, ok := a.S.Worn[slot]
		if !ok || it.Rarity == "Unique" && slices.ContainsFunc(st.Gear, func(g Gear) bool {
			return g.Unique && strings.Contains(strings.ToLower(it.Name), strings.ToLower(uniqueName(g)))
		}) {
			continue
		}
		j := job{slot: slot, worn: it, base: newerBase(it.Base, level)}
		for _, o := range offers(j.base, level) {
			useful := false
			for _, l := range o.lines {
				t, _ := template(l)
				// Nothing is left out for being off the guide's list, only what clearly does nothing for you.
				useful = useful || p.readLine(l, 1).Level != "none" || short[t]
			}
			if !useful {
				continue
			}
			j.offers = append(j.offers, o)
			for _, l := range o.lines {
				if !onItem(l, slot) && !contains(global, l) {
					global = append(global, l)
				}
			}
		}
		if len(j.offers) > 0 {
			jobs = append(jobs, j)
		}
	}
	a.mu.Unlock()

	var err error
	rows := func(slot string, mods []string) map[string]statRow {
		out := map[string]statRow{}
		for part := range slices.Chunk(mods, 25) {
			a.countItem() // an item you just checked comes first
			var got struct{ Mods []statRow }
			q := map[string]any{"op": "mods", "char": char, "mods": part}
			if len(main) > 0 {
				q["skills"] = main
			}
			if slot != "" {
				q["slot"] = slot
			}
			if err != nil {
				return out
			}
			if err = engine.askInto(q, &got); err != nil {
				return out
			}
			for _, r := range got.Mods {
				out[r.Mod] = r
			}
		}
		return out
	}
	poisons := len(main) > 0 && strings.Contains(strings.ToLower(gemText[main[0]]), "poison")
	worth := func(r statRow, without map[string]float64) float64 {
		l := p.readLine(r.Mod, 1)
		v := 0.7 * max(l.credit, 0) // what no number shows, such as spirit or mana
		if !r.Unknown {
			e := r.effectOf(total, without, main, aim)
			if poisons && elementAdded.MatchString(r.Mod) { // these don't poison
				e.damage *= 0.4
			}
			if v += e.value(); e.damage == 0 && l.Level == "good" && ailment.MatchString(r.Mod) { // the calculator misses part of these
				v += 4 * l.credit
			}
		}
		if t, _ := template(r.Mod); short[t] {
			v += 8 // a gem or item you can't use costs more than any small stat
		}
		return v
	}
	all, by := rows("", global), map[string]slotGain{}
	for _, j := range jobs {
		own := []string{}
		for _, o := range j.offers {
			for _, l := range o.lines {
				if onItem(l, j.slot) && !contains(own, l) {
					own = append(own, l)
				}
			}
		}
		local := rows(j.slot, own)
		var bare struct{ Before, After Sums } // your resistances without what you wear there, so that it isn't counted twice
		if err == nil {
			err = engine.askInto(map[string]any{"op": "swap", "char": char, "slot": j.slot}, &bare)
		}
		if err != nil {
			break
		}
		for n := range j.offers {
			for _, l := range j.offers[n].lines {
				r, ok := local[l]
				if !ok {
					r = all[l]
				}
				j.offers[n].value += worth(r, bare.After.Stats)
			}
		}
		lucky := ""
		most := 0.0
		j.offers = slices.DeleteFunc(j.offers, func(o offer) bool {
			levels := strings.Contains(strings.ToLower(o.lines[0]), "to level of ")
			if levels && o.value > most {
				lucky, most = o.lines[0], o.value
			}
			return levels
		})
		pick := best(j.offers)
		if len(pick) == 0 {
			continue
		}
		var got struct{ Before, After Sums }
		if err = engine.askInto(map[string]any{"op": "swap", "char": char, "slot": j.slot, "item": ordinary(j.worn, j.base, level, pick), "full": strings.Contains(j.slot, "hand")}, &got); err != nil {
			break
		}
		e, first, _, _ := compared(got.Before, got.After, order, aim)
		g := slotGain{Lucky: lucky, value: e.value(), Damage: tidy(e.damage), Survival: tidy(e.survival)}
		if g.value >= 4 {
			g.Says = e.says(first)
		}
		for _, o := range pick {
			g.Want = append(g.Want, o.lines...)
		}
		by[j.slot] = g
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sums.slots.key != key {
		return
	}
	a.sums.slots.busy = false
	if errors.Is(err, errOff) {
		a.sums.slots = slotNumbers{}
	} else if err == nil && !assumed || len(by) > 0 {
		a.sums.slots.by = by
	}
	a.push()
}

// compared sums up two answers of the calculator. least is the change of the skill that gains least. The guide's first
// skill and your strongest one count the same, unless the first one hardly does any damage.
func compared(before, after Sums, order []string, aim float64) (e effect, first string, most, least float64) {
	e = effect{survival: tougher(before.Stats, after.Stats), pace: 100 * (after.Stats["moveSpeed"] - before.Stats["moveSpeed"])}
	e.resist, e.dire = resistGain(before.Stats, after.Stats, aim)
	l := top(before.Skills, order, 3)
	if len(l) == 0 {
		return
	}
	strong := l[0]
	for _, s := range l {
		if *s.DPS > *strong.DPS {
			strong = s
		}
	}
	change := func(s Skill) float64 { return share(dpsOf(after.Skills, s.Name, s.Set)-*s.DPS, *s.DPS) }
	d, big, name := change(l[0]), change(strong), l[0].Name
	if *l[0].DPS < *strong.DPS/4 {
		d, name = big, strong.Name
	}
	e.damage = (d + big) / 2
	return e, name, max(d, big), min(d, big)
}

// slotNow is the calculated advice for one slot, if there is any for the character on screen.
func (a *App) slotNow(slot string) *slotGain {
	if !a.counted() {
		return nil
	}
	if g, ok := a.sums.slots.by[slot]; ok {
		return &g
	}
	return nil
}

// upgradeNow picks the slot where an ordinary find would help you most.
func (a *App) upgradeNow() *upgrade {
	slot, most := "", 5.0
	for _, s := range slotsNow {
		if g := a.slotNow(s); g != nil && g.value > most && g.Says != "" {
			slot, most = s, g.value
		}
	}
	if slot == "" {
		return nil
	}
	return &upgrade{Slot: slot, Why: "A decent rare for your level could give about " + a.slotNow(slot).Says, Now: true}
}
