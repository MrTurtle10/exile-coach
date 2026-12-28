package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// copied is an item as the game copies it, with the shape every kind shares.
func copied(kind, rarity, base string, mods ...string) string {
	name := base
	if rarity == "Rare" {
		name = "Grim Test\r\n" + base
	}
	return "Item Class: " + printed[kind] + "\r\nRarity: " + rarity + "\r\n" + name + "\r\n--------\r\nRequirements:\r\nLevel: " + fmt.Sprint(max(bases[base].Level, 1)) +
		"\r\n--------\r\nItem Level: 60\r\n--------\r\n" + strings.Join(mods, "\r\n") + "\r\n"
}

// bestBase is the best plain base a character of this level can use.
func bestBase(kind, armour string, level int) string {
	best, name := -1, ""
	for _, n := range sortedBases() {
		if b := bases[n]; b.Kind == kind && n == plainBase(n) && (armour == "" || b.Armour == armour) && b.Level <= level && b.Level > best {
			best, name = b.Level, n
		}
	}
	return name
}

// grown takes the points closest to where a class or an ascendancy starts.
func grown(start string, ascend bool, count int) (out []string) {
	ids := []string{}
	for id, p := range passives {
		if slices.Contains(p.Start, start) && (p.Ascend != "") == ascend {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	seen := map[string]bool{}
	for len(ids) > 0 && len(out) < count {
		id := ids[0]
		ids = ids[1:]
		p := passives[id]
		if seen[id] || p.Name == "" || p.Kind == "keystone" || p.Kind == "jewel" {
			continue
		}
		seen[id] = true
		if len(p.Start) == 0 {
			out = append(out, id)
		}
		for _, n := range p.Adj {
			if ascend == (passives[n].Ascend != "") {
				ids = append(ids, n)
			}
		}
	}
	return
}

// player is a character of this style as a real player would have it: some gems ticked, some gear saved.
func (s style) player(t *testing.T, who string, level int) *App {
	t.Helper()
	b := s.build(t)
	b.Ascendancy = who
	b.Stages[0].Main = append(b.Stages[0].Main, grown(s.class, false, 90)...)
	first := b.Stages[0]
	for act, title := range []string{"", "ACT 1", "ACT 2", "ACT 3", "ACT 4"} {
		if act == 0 {
			b.Stages = nil
			continue
		}
		st := first
		st.Title, st.Act = title, act
		b.Stages = append(b.Stages, st)
	}
	end := first
	end.Title, end.Act, end.Ascend = "ENDGAME", 0, grown(who, true, 6)
	end.Main, end.Set1, end.Set2 = first.Main[:len(first.Main)-10], first.Main[len(first.Main)-10:len(first.Main)-5], first.Main[len(first.Main)-5:]
	b.Stages = append(b.Stages, end)
	a := newApp(t.TempDir())
	a.S.Build, a.S.Hero = b, "Tester"
	a.heroes["Tester"] = &Hero{Name: "Tester", Class: who, Level: level}
	if level < 25 {
		a.heroes["Tester"].Class = s.class
	}
	a.act, a.endgame = min(1+level/18, 6), level > 65
	st := b.Stages[a.stageIndex()]
	for i, id := range slices.Concat(st.Main, st.Set1, st.Set2) {
		if i < level {
			a.alloc[id], a.plain[id] = true, contains(st.Main, id)
		}
	}
	for _, id := range st.Ascend {
		a.S.Fixed[id] = true
	}
	for i, g := range s.skills {
		a.S.Gems[g] = i < 1+level/20
	}
	some := func(l []string) (out []string) { // what a player of this level finds: not every line, and smaller numbers
		for i, m := range l {
			if i <= level/25 && !defence.MatchString(m) {
				out = append(out, number.ReplaceAllStringFunc(m, func(n string) string {
					v := 0
					fmt.Sscan(n, &v)
					return fmt.Sprint(max(1, v*min(level+20, 80)/80))
				}))
			}
		}
		return
	}
	put := func(slot, kind, sub string, mods []string) {
		base := bestBase(kind, sub, level)
		if base == "" {
			return
		}
		rarity := "Magic"
		if level > 30 {
			rarity = "Rare"
		}
		it, err := parseItem(copied(kind, rarity, base, some(mods)...))
		if err != nil {
			t.Fatal(err)
		}
		a.S.Worn[slot] = *it
	}
	put(set1Main, s.weapon, "", s.weaponMods)
	if s.offhand != "" {
		put(set1Off, s.offhand, "", []string{"+20 to maximum Life"})
	}
	put("Main hand, weapon set 2", s.weapon, "", s.weaponMods)
	for _, k := range []string{"Helmet", "Body Armour", "Gloves", "Boots"} {
		put(strings.ToUpper(k[:1])+strings.ToLower(k[1:]), k, s.armour, s.armourMods)
	}
	put("Belt", "Belt", "", []string{"+60 to maximum Life", "+20% to Fire Resistance"})
	put("Amulet", "Amulet", "", []string{"+40 to maximum Life"})
	put("Left ring", "Ring", "", []string{"+40 to maximum Life", "+20% to Cold Resistance"})
	put("Charm 1", "Charm", "", nil)
	return a
}

type tried struct {
	style
	who   string
	level int
}

// everyStyle pairs each ascendancy with one of its class's styles, in turn.
func everyStyle(levels ...int) (out []tried) {
	turn, all := map[string]int{}, []string{}
	for asc := range ascendID {
		all = append(all, asc)
	}
	sort.Strings(all)
	used := map[int]bool{}
	for _, asc := range all {
		class, own := classOf(asc), []int{}
		for i, s := range styles {
			if s.class == class {
				own = append(own, i)
			}
		}
		i := own[turn[class]%len(own)]
		turn[class]++
		used[i] = true
		for _, l := range levels {
			out = append(out, tried{styles[i], asc, l})
		}
	}
	return
}

// TestRealClasses asks the real calculator about every ascendancy, from the start of the game to its end.
// EC_PART="1/4" runs a quarter of it. Set EC_SHOW to see the numbers.
func TestRealClasses(t *testing.T) {
	if os.Getenv("EC_LUA") == "" {
		t.Skip("set EC_LUA to run the real calculator")
	}
	part, parts := 0, 1
	fmt.Sscanf(os.Getenv("EC_PART"), "%d/%d", &part, &parts)
	jobs := make(chan tried)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			e, check := newEngine(t.TempDir()), newEngine(t.TempDir())
			defer e.Stop()
			defer check.Stop()
			for x := range jobs {
				x.ask(t, e, check)
			}
		})
	}
	for i, x := range everyStyle(5, 20, 45, 70, 92) {
		if i%parts == part {
			jobs <- x
		}
	}
	close(jobs)
	wg.Wait()
}

func (x tried) ask(t *testing.T, e, check *Engine) {
	id := fmt.Sprintf("%s (%s) %d", x.who, x.name, x.level)
	a := x.player(t, x.who, x.level)
	a.sums.engine, a.sums.wanted = e, true
	begin := time.Now()
	a.countAll()
	n := a.sums.numbers
	if a.sums.problem != "" || n == nil {
		t.Errorf("%s: %s", id, a.sums.problem)
		return
	}
	char, _ := a.character()
	var direct Sums
	if err := check.askInto(map[string]any{"op": "calc", "char": char}, &direct); err != nil || !reflect.DeepEqual(direct, n.Sums) {
		t.Errorf("%s: a direct question gives something else: %v\n%+v\n%+v", id, err, direct, n.Sums)
	}
	if _, err := json.Marshal(a.view()); err != nil {
		t.Errorf("%s: %v", id, err)
	}
	line := []string{}
	for _, s := range n.Skills {
		if s.DPS != nil {
			line = append(line, fmt.Sprintf("%s%s=%.0f", s.Name, s.Set, *s.DPS))
		}
	}
	best := []string{}
	for _, p := range a.priorities() {
		if p.Rank > 1 {
			best = append(best, fmt.Sprintf("%s:%d(%v/%v)", p.Name, p.Rank, p.Damage, p.Survival))
		}
	}
	if os.Getenv("EC_SHOW") != "" {
		t.Logf("%s %v\n skills %v\n stats %v\n warnings %q\n best %v\n points %v", id, time.Since(begin).Round(time.Millisecond), line, n.Stats, n.Warnings, best, a.sums.points)
	}
}

// TestRealItems checks every way an item can be written down, and swaps between weapons of all kinds.
func TestRealItems(t *testing.T) {
	if os.Getenv("EC_LUA") == "" {
		t.Skip("set EC_LUA to run the real calculator")
	}
	e, check := newEngine(t.TempDir()), newEngine(t.TempDir())
	defer e.Stop()
	defer check.Stop()
	player := func(name string, level int) *App {
		s := styleNamed(name)
		for asc := range ascendID {
			if classOf(asc) == s.class {
				a := s.player(t, asc, level)
				a.sums.engine = e
				return a
			}
		}
		t.Fatal("no ascendancy for", name)
		return nil
	}
	try := func(a *App, what, text string) *ItemReport {
		t.Helper()
		if err := a.checkItem(text); err != nil {
			t.Errorf("%s: %v", what, err)
			return &ItemReport{}
		}
		r := a.last
		a.countItem()
		t.Logf("%s: %s, %s %s -> %s, %v %q %q", what, r.Item.Name, r.slotKey, r.guideSays, r.Swap, r.Damage, r.Watch, r.Numbers)
		if r.slotKey == "" { // the guide has no place for it, and neither do you
			return r
		}
		if r.counted == "" || r.Counting {
			t.Errorf("%s: not counted", what)
			return r
		}
		// The same swap, asked as two whole characters.
		char, _ := a.character()
		var full struct{ Before, After Sums }
		if err := check.askInto(map[string]any{"op": "swap", "char": char, "slot": r.slotKey, "item": r.Item.text(), "full": true}, &full); err != nil {
			t.Errorf("%s: %v", what, err)
			return r
		}
		if x := withPools(changes(full.Before, full.After, a.mainSkills(), 3), full.Before.Stats, full.After.Stats); fmt.Sprint(x) != fmt.Sprint(r.Damage) {
			t.Errorf("%s: the app says %v, two characters say %v", what, r.Damage, x)
		}
		return r
	}
	// One ring in every form.
	ring := "Item Class: Rings\nRarity: Rare\nGrim Loop\nIron Ring\n%s--------\nRequirements:\nLevel: 8\n--------\nItem Level: 40\n--------\n%s--------\n%s"
	implicit, lines := "Adds 1 to 4 Physical Damage to Attacks (implicit)\n", "+45 to maximum Life\n+20% to Cold Resistance\n+12% to all Elemental Resistances\n"
	advanced := "{ Prefix Modifier \"Robust\" (Tier: 5) — Life }\n+45(40-54) to maximum Life\n{ Suffix Modifier \"of the Seal\" (Tier: 6) — Elemental, Cold, Resistance }\n+20(16-20)% to Cold Resistance\n{ Suffix Modifier \"of the Kaleidoscope\" (Tier: 4) — Elemental, Resistance }\n+12(11-13)% to all Elemental Resistances\n"
	a := player("chaos", 45)
	want := try(a, "plain", fmt.Sprintf(ring, "", implicit, lines))
	for what, text := range map[string]string{
		"windows lines": strings.ReplaceAll(fmt.Sprintf(ring, "", implicit, lines), "\n", "\r\n"),
		"advanced":      fmt.Sprintf(ring, "", "{ Implicit Modifier — Damage, Physical, Attack }\nAdds 1 to 4 Physical Damage to Attacks (implicit)\n", advanced),
		"can't use":     strings.Replace(fmt.Sprintf(ring, "", implicit, lines), "Rarity: Rare\n", "Rarity: Rare\nYou cannot use this item. Its stats will be ignored\n--------\n", 1),
	} {
		if r := try(a, what, text); fmt.Sprint(r.Damage) != fmt.Sprint(want.Damage) {
			t.Errorf("%s gives %v, not %v", what, r.Damage, want.Damage)
		}
	}
	// Gear saved by an older version has no text of its own.
	for _, name := range []string{"chaos", "lightning bow", "minions", "slams"} {
		a := player(name, 45)
		now, _ := a.character()
		for s, it := range a.S.Worn {
			it.Raw = ""
			a.S.Worn[s] = it
		}
		old, _ := a.character()
		var x, y Sums
		if err := errorsOf(e.askInto(map[string]any{"op": "calc", "char": now}, &x), e.askInto(map[string]any{"op": "calc", "char": old}, &y)); err != nil {
			t.Error(name, err)
		}
		if !reflect.DeepEqual(x, y) {
			t.Errorf("%s: gear without its text gives\n%+v\nnot\n%+v", name, y, x)
		}
	}
	// Weapons that change hands.
	a = player("slams", 45)
	try(a, "one hand for two", copied("One Hand Mace", "Rare", bestBase("One Hand Mace", "", 45), "80% increased Physical Damage"))
	try(a, "a shield beside a two-hander", copied("Tower Shield", "Rare", bestBase("Tower Shield", "", 45), "+90 to maximum Life"))
	try(a, "a wrong weapon", copied("Bow", "Rare", bestBase("Bow", "", 45), "200% increased Physical Damage"))
	try(a, "a better one", copied("Two Hand Mace", "Rare", bestBase("Two Hand Mace", "", 45), "150% increased Physical Damage"))
	try(a, "a poor one", copied("Two Hand Mace", "Rare", bestBase("Two Hand Mace", "", 10), "+30 to maximum Life", "+2 to Level of all Melee Skills"))
	a = player("totems and shield", 45)
	try(a, "two hands for one and a shield", copied("Two Hand Mace", "Rare", bestBase("Two Hand Mace", "", 45), "80% increased Physical Damage"))
	if r := try(a, "a shield for a shield", copied("Tower Shield", "Rare", bestBase("Tower Shield", "", 45), "+90 to maximum Life")); len(r.Damage) == 0 {
		t.Error("no numbers for a shield")
	}
	try(a, "a second mace", copied("One Hand Mace", "Rare", bestBase("One Hand Mace", "", 45), "120% increased Physical Damage"))
	a = player("lightning bow", 45)
	try(a, "quiver", copied("Quiver", "Rare", bestBase("Quiver", "", 45), "Adds 10 to 20 Lightning Damage to Attacks", "10% increased Attack Speed"))
	try(a, "crossbow for a bow", copied("Crossbow", "Rare", bestBase("Crossbow", "", 45), "100% increased Physical Damage"))
	try(a, "charm", copied("Charm", "Magic", bestBase("Charm", "", 45), "20% increased Duration"))
	try(a, "flask", copied("Flask", "Magic", "Greater Life Flask", "20% increased Recovery rate"))
	a = player("chaos", 45)
	try(a, "staff for wand and focus", copied("Staff", "Rare", bestBase("Staff", "", 45), "90% increased Spell Damage", "+2 to Level of all Chaos Spell Skills"))
	try(a, "unique", "Item Class: Helmets\nRarity: Unique\nAtziri's Disdain\nGold Circlet\n--------\nItem Level: 60\n--------\n+200 to maximum Life\n")
	a = player("minions", 45)
	try(a, "sceptre", copied("Sceptre", "Rare", bestBase("Sceptre", "", 45), "Minions deal 50% increased Damage", "+30 to Spirit"))
	a = player("blades", 45)
	try(a, "dual wield", copied("Dagger", "Rare", bestBase("Dagger", "", 45), "80% increased Physical Damage"))
	a = player("chaos", 45)
	a.S.Gems = map[string]bool{"Despair": true}
	try(a, "only a curse", fmt.Sprintf(ring, "", implicit, lines))
	a.S.Gems, a.S.Worn = map[string]bool{}, map[string]Item{}
	try(a, "nothing known", fmt.Sprintf(ring, "", implicit, lines))
}

func errorsOf(l ...error) error {
	for _, e := range l {
		if e != nil {
			return e
		}
	}
	return nil
}
