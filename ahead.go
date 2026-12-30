package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- a later level

type aheadRow struct {
	Kind, Title, Text string
}

type aheadView struct {
	Level, Points int
	Part          string // the part of the guide you'd be in, when it's another one
	Rows          []aheadRow
}

// ahead says what you'd have at a later level, so you can save for it: the guide's gems, points and part, and the gear that opens.
func (a *App) ahead(level int) *aheadView {
	now, i := a.level(), a.stageIndex()
	if i < 0 || now == 0 {
		return nil
	}
	level = max(now, min(level, topLevel))
	v := &aheadView{Level: level, Points: level - now, Rows: []aheadRow{}}
	add := func(kind, title, text string) {
		if !slices.ContainsFunc(v.Rows, func(r aheadRow) bool { return r.Kind == kind && r.Title == title }) { // such as the same weapon in both sets
			v.Rows = append(v.Rows, aheadRow{kind, title, text})
		}
	}
	st, last := a.S.Build.Stages, i
	for k := i + 1; k < len(st) && a.S.Stage < 0; k++ { // acts go by where you are, so their usual levels have to do
		from := st[k].Level
		if from == 0 && st[k].Act > 1 {
			from = int(stageEnd(Stage{Act: st[k].Act - 1}))
		}
		if from == 0 && st[k].Act == 0 { // the first part for maps. Later ones depend on gear
			from = 65
		}
		if from == 0 || from > level {
			break
		}
		if last = k; st[k].Act == 0 && st[k].Level == 0 {
			break
		}
	}
	if last > i {
		v.Part = st[last].Title
	}
	seen := map[string]bool{}
	gem := func(name, note string) {
		if at := opensAt(name); hasLevels(name) && !seen[name] && !a.S.Gems[name] && at > now && at <= level {
			seen[name] = true
			add("Gem", name, strings.TrimSpace(fmt.Sprintf("Opens at level %d. %s", at, note)))
		}
	}
	for k := i; k <= last; k++ {
		for _, g := range st[k].Gems {
			gem(g.Name, "")
		}
	}
	if a.S.Stage < 0 {
		for _, g := range a.laterGems(i) {
			gem(g.Name, "Your guide uses it from "+g.Part+".")
		}
	}
	slices.SortStableFunc(v.Rows, func(x, y aheadRow) int { return opensAt(x.Title) - opensAt(y.Title) })
	if top := gemCap(level); top > gemCap(now) {
		add("Gem", fmt.Sprintf("Skill gems up to level %d", top), fmt.Sprintf("Yours can be level %d now.", gemCap(now)))
	}
	for t := len(supportOpens); t > 0; t-- {
		if at := supportOpens[t-1]; at > now && at <= level {
			add("Gem", fmt.Sprintf("Uncut support gems of level %d", t), fmt.Sprintf("They drop in areas from level %d.", at))
			break
		}
	}
	// The points on the way. The guide's order is what counts, so this looks past the part you're in.
	away, had := 0, map[string]bool{}
	for k := i; k < len(st) && away < v.Points; k++ {
		for _, id := range st[k].Main {
			if a.has(id) || had[id] {
				continue
			}
			had[id] = true
			if away++; away > v.Points {
				break
			}
			if kind := passives[id].Kind; kind == "notable" || kind == "keystone" {
				n, stats := passiveFor(id, a.S.Build.Class, a.S.Build.Ascendancy)
				add("Point", n, fmt.Sprintf("In %s: %s", plural(away, "point", "points"), strings.Join(stats, ", ")))
			}
		}
		if a.S.Stage >= 0 {
			break
		}
	}
	names := []string{}
	for _, slot := range slotOrder {
		it, ok := a.S.Worn[slot]
		b := bases[it.Base]
		if !ok || it.Rarity == "Unique" || b.Kind == "" || it.Base != plainBase(it.Base) || slices.Contains([]string{"Ring", "Amulet", "Belt", "Quiver", "Flask", "Charm"}, b.Kind) {
			continue
		}
		if n := newerBase(it.Base, level); bases[n].Level > max(now, b.Level) {
			if say := fmt.Sprintf("%s (level %d)", n, bases[n].Level); !contains(names, say) {
				names = append(names, say)
			}
		}
	}
	if len(names) > 0 {
		add("Gear", "Better plain items of the kinds you wear", strings.Join(names, ", ")+".")
	}
	for n := level; n > now; n-- {
		if f := flaskFor(n); f != "" {
			add("Gear", f+" flasks", fmt.Sprintf("From level %d. The shops in town sell them.", n))
			break
		}
	}
	for _, w := range a.S.Waiting {
		if w.Level > now && w.Level <= level {
			add("Gear", w.Name, fmt.Sprintf("From level %d. You saved it.", w.Level))
		}
	}
	return v
}

// ---------------------------------------------------------------- the next permanent reward

type rewardAhead struct{ Name, Area, Reward, How string }

// nextReward is the first permanent reward on the way that you haven't had a chance at yet. Those here and those you
// left behind have their own places.
func (a *App) nextReward() *rewardAhead {
	if a.S.Build == nil || a.endgame || a.level() == 0 {
		return nil
	}
	var best *rewardAhead
	at := len(route)
	for _, q := range a.quests() {
		if act := q.act(); act < a.act || act > 6 || a.S.Visited[q.key()] || a.S.Visited[a.S.Hero+"|"+q.Area] || q.Area == areas[a.area].Name {
			continue
		}
		k := slices.IndexFunc(route, func(l Leg) bool {
			n := areas[l.ID]
			return n.Name == q.Area && n.Act == q.act()
		})
		if k >= 0 && k < at {
			at, best = k, &rewardAhead{q.Name, q.Area, q.Reward, q.How}
		}
	}
	return best
}

// ---------------------------------------------------------------- the piece you took off

type leftover struct {
	of              *placement
	Name, Rarity    string
	Word, Why, Slot string
}

// leftView says what to do with the piece that the last swap replaced.
func (a *App) leftView() *leftover {
	p := a.placed
	if p == nil || a.scanned != nil {
		return nil
	}
	if a.left != nil && a.left.of == p {
		if a.left.Word == "" {
			return nil
		}
		return a.left
	}
	a.left = &leftover{of: p}
	old, had := p.before[p.Slot]
	also := ""
	if o := otherHand(p.Slot); o != "" { // a two-handed weapon pushes out what was in the other hand
		if off, was := p.before[o]; was {
			if _, still := a.S.Worn[o]; !still && had {
				also = " Your " + off.Name + " came off too. Keep it until you're sure."
			} else if !still {
				old, had = off, true
			}
		}
	}
	i := a.stageIndex()
	if !had || i < 0 {
		return nil
	}
	for _, w := range a.S.Worn {
		if sameItem(w, old) {
			return nil
		}
	}
	old.rolls = rollsOn(old)
	if slot, why := a.otherPlace(old, p.Slot, i); slot != "" {
		*a.left = leftover{p, old.Name, old.Rarity, "Move it", why + also, slot}
		return a.left
	}
	r, err := judge(old, a.S.Build, i, a.S.Worn, a.level())
	if err != nil {
		return nil
	}
	f := a.fate(r)
	if f == nil {
		return nil
	}
	if f.Word == doWear { // the player has just decided against it
		f = &Fate{doKeep, "It fits your guide too, so put it in your stash until you're sure."}
	}
	*a.left = leftover{p, old.Name, old.Rarity, f.Word, f.Why + also, p.Slot}
	return a.left
}

// otherPlace finds a second slot where the old piece is better than what you have there, such as the other hand for a ring.
func (a *App) otherPlace(old Item, from string, i int) (slot, why string) {
	p, share := newProfile(a.S.Build, i, a.S.Worn, a.level()), progress(a.S.Build.Stages[i], a.level())
	mine, _, _ := p.statScore(old, nil, share)
	for _, s := range slotsFor(old) {
		w, worn := a.S.Worn[s]
		if s == from || s == "Extra ring" || strings.HasSuffix(s, "set 2") {
			continue
		}
		name := strings.ToLower(strings.ReplaceAll(s, ", weapon set 1", ""))
		if !worn {
			if strings.HasSuffix(s, " ring") {
				return s, "Put it on as your " + name + ", because I don't know of one there."
			}
			continue
		}
		if yours, _, _ := p.statScore(w, nil, share); itemClasses[w.Class] == itemClasses[old.Class] && w.Rarity != "Unique" && mine >= yours+5 {
			return s, "Put it on as your " + name + ". Its stats are better than those of " + w.Name + "."
		}
	}
	return
}

// ---------------------------------------------------------------- an item nobody has identified

// unread answers for gear you haven't identified: whether it's worth it, and what to hope for.
func (a *App) unread(text string) bool {
	text = strings.ReplaceAll(text, "\r", "")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if !strings.Contains(text, "\nUnidentified") || len(lines) < 3 || !strings.HasPrefix(lines[0], "Item Class: ") {
		return false
	}
	class, name := strings.TrimSpace(lines[0][12:]), strings.TrimSpace(lines[2])
	slug, gear := itemClasses[class]
	i := a.stageIndex()
	if !gear && class != "Jewels" || i < 0 {
		return false
	}
	rarity := strings.TrimSpace(strings.TrimPrefix(lines[1], "Rarity: "))
	base := findBase(name)
	r := &OrbReport{Name: name, Count: 1, Unread: true, Right: "yes", Use: "The Hooded One in town identifies everything for free."}
	if a.act == 1 && !a.endgame {
		r.Use = "The Hooded One identifies everything for free once you've freed him in Act 1."
	}
	a.orb = r
	if class == "Jewels" {
		if r.Why = "It goes in a jewel socket on your passive tree."; !a.jewelRoom() {
			r.Why = "It goes in a jewel socket on the passive tree. You have none yet, so it can wait."
		}
		return true
	}
	b, known := bases[base]
	b2 := func(it Item) Base { return bases[plainBase(it.Base)] }
	slot := ""
	for _, s := range slotsFor(Item{Class: class}) {
		w, worn := a.S.Worn[s]
		if !worn && slot != "" && (s == "Extra ring" || strings.HasSuffix(s, "set 2") || strings.HasPrefix(s, "Charm") || otherHand(s) != "") {
			continue // nearly always empty, which says nothing
		}
		if slot == "" || !worn || a.S.Worn[slot].Name != "" && b2(w).Level < b2(a.S.Worn[slot]).Level {
			slot = s
		}
	}
	worn, level := a.S.Worn[slot], a.level()
	itemLevel := 0
	if m := areaLevel.FindStringSubmatch(text); m != nil {
		itemLevel, _ = strconv.Atoi(m[1])
	}
	potion := strings.HasSuffix(slug, "flask")
	st := a.S.Build.Stages
	used := potion || usesKind(st[i], slug)
	later := slices.ContainsFunc(st[i+1:], func(s Stage) bool { return usesKind(s, slug) })
	jewellery := slices.Contains([]string{"ring", "amulet", "belt"}, slug)
	shares := func(one, two string) bool {
		return one == "" || two == "" || slices.ContainsFunc(strings.Split(one, "/"), func(d string) bool { return slices.Contains(strings.Split(two, "/"), d) })
	}
	other, held := a.S.Worn[otherHand(slot)]
	say := func(right, why string) { r.Right, r.Why = right, why }
	switch {
	case !used && !later:
		say("no", "Your guide doesn't use this kind of item. Identify it only to sell it or take it apart.")
	case known && b.Level > level && level > 0:
		say("yes", fmt.Sprintf("You can wear this kind from level %d, so it can wait until then.", b.Level))
	case !used:
		say("yes", "A later part of your guide uses this kind of item.")
	case potion && worn.Name != "" && b.Kind == "Flask" && b.Level < b2(worn).Level:
		say("no", "It's a smaller flask than yours.")
	case potion:
		say("yes", "It takes one press, and flasks and charms can roll useful stats.")
	case itemLevel > 0 && level >= 12 && float64(itemLevel) < float64(level)*0.6:
		say("no", fmt.Sprintf("It's from an area of level %d, so its stats can't be strong enough for you now.", itemLevel))
	case known && !jewellery && outgrown(Item{Name: name, Class: class, Rarity: rarity, Level: b.Level}, level):
		say("no", "The plain item is old for your level, so even good stats won't save it.")
	case known && !shares(b.Armour, b2(worn).Armour):
		say("no", "It gives "+strings.ToLower(strings.ReplaceAll(b.Armour, "/", " and "))+", and what you wear there gives "+strings.ToLower(strings.ReplaceAll(b2(worn).Armour, "/", " and "))+".")
	case worn.Name == "" && held && needsBothHands(other) && (slug != "quiver" || itemClasses[other.Class] != "bow"):
		say("no", "Your "+other.Name+" takes both hands, so there's no room for it now.")
	case worn.Name == "":
		say("yes", "You haven't saved anything in that slot.")
	case worn.Rarity == "Unique":
		say("yes", "You wear a unique there, so it has to be a good one.")
	case rarity == "Magic" && worn.Rarity == "Rare":
		say("no", "A magic item has two stats at most, and you wear a rare one there.")
	case known && !jewellery && slug != "quiver" && b.Kind == b2(worn).Kind && worn.Base == plainBase(worn.Base) && better(b, b2(worn)):
		say("yes", "The plain item is better than the one of "+worn.Name+".")
	default:
		say("yes", "It goes where you wear "+worn.Name+".")
	}
	if g := a.slotNow(slot); r.Right == "yes" && !potion && b.Level <= level && g != nil && len(g.Want) > 0 {
		names := []string{}
		for _, w := range g.Want {
			if n := statName(w); len(names) < 3 && !contains(names, n) {
				names = append(names, n)
			}
		}
		r.Why += " Hope for " + strings.Join(names, ", ") + "."
	}
	return true
}

var (
	extraDamage = regexp.MustCompile(`(?i)^gain \d+% of damage as extra `)
	plainNumber = regexp.MustCompile(`(?i)^(?:adds )?[+-]?[\d.]+(?: to [\d.]+)?%?(?: to)?(?: (?:increased|more|reduced))? `)
)

// statName is what a stat is about, without its numbers.
func statName(line string) string {
	if extraDamage.MatchString(line) {
		return "extra " + strings.ToLower(extraDamage.ReplaceAllString(line, ""))
	}
	return strings.ToLower(plainNumber.ReplaceAllString(line, ""))
}

// ---------------------------------------------------------------- what a new version brings

// whatsNew is what this version brought, for someone who used an older one. It shows once.
func (a *App) whatsNew() []string {
	if a.S.Build == nil || a.S.Seen == version || a.S.Seen == "" && (a.S.Version == "" || a.S.Version == version) {
		a.S.Seen = version
		return nil
	}
	b, err := files.ReadFile("CHANGELOG.md")
	if err != nil {
		return nil
	}
	return changesIn(string(b), version)
}

// changesIn lists the lines of one version in the changelog.
func changesIn(log, v string) (out []string) {
	_, rest, ok := strings.Cut(strings.ReplaceAll(log, "\r", ""), "\n## "+v+"\n")
	if !ok {
		return
	}
	rest, _, _ = strings.Cut(rest, "\n## ")
	for _, l := range strings.Split(rest, "\n") {
		if l, ok := strings.CutPrefix(l, "- "); ok {
			out = append(out, l)
		}
	}
	return
}
