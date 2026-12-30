package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// TestOffers checks what can roll on gear of every kind and level.
func TestOffers(t *testing.T) {
	for _, level := range []int{1, 11, 30, 60, 92} {
		for _, base := range []string{"Withered Wand", "Crimson Amulet", "Ruby Ring", "Linen Belt", "Straw Sandals"} {
			b := newerBase(base, level)
			if bases[b].Kind != bases[base].Kind || bases[b].Level > max(level, bases[base].Level) || bases[b].Grants != bases[base].Grants {
				t.Error(level, base, b)
			}
			l := offers(b, level)
			if len(l) < 5 {
				t.Error(level, b, len(l))
			}
			for i := range l {
				l[i].value = float64(i + 1)
			}
			pre, seen := 0, map[string]bool{}
			pick := best(l)
			for _, o := range pick {
				if o.prefix {
					pre++
				}
				for _, k := range o.keys {
					if seen[k] {
						t.Error("twice:", k)
					}
					seen[k] = true
				}
				for _, x := range o.lines {
					if strings.Contains(x, "(") {
						t.Error("a range is left:", x)
					}
				}
			}
			if len(pick) > 3 || pre > 2 {
				t.Error(level, b, pick)
			}
			if it, err := parseItem(ordinary(Item{Class: "Rings"}, "Ruby Ring", level, pick)); err != nil || it.Base != "Ruby Ring" {
				t.Error(it, err)
			}
		}
	}
}

// find makes a random item for a slot: any stats that can roll, whether the guide wants them or not.
func find(r *rand.Rand, it Item, slot string, level int) (Item, bool) {
	base := newerBase(it.Base, max(1, level-r.Intn(8)))
	l := offers(base, level)
	for i := range l {
		l[i].value = r.Float64() + 0.01
	}
	if len(l) == 0 {
		return it, false
	}
	x, err := parseItem(ordinary(it, base, level, best(l)))
	return *x, err == nil
}

// TestPlaytest goes through the game's stages with the real calculator: which slot to improve, and random finds.
// EC_WHO picks classes or styles, EC_LEVELS levels ("5,20"), EC_FINDS how many finds for each slot,
// and EC_ITEMS a file with copied items, split by lines of =====. EC_SHOW prints everything.
func TestPlaytest(t *testing.T) {
	if os.Getenv("EC_LUA") == "" {
		t.Skip("set EC_LUA to run the real calculator")
	}
	levels, finds := []int{8, 24, 50, 85}, 1
	if s := os.Getenv("EC_LEVELS"); s != "" {
		json.Unmarshal([]byte("["+s+"]"), &levels)
	}
	fmt.Sscan(os.Getenv("EC_FINDS"), &finds)
	own, _ := os.ReadFile(os.Getenv("EC_ITEMS"))
	jobs := make(chan tried)
	var wg sync.WaitGroup
	workers := 4
	fmt.Sscan(os.Getenv("EC_WORKERS"), &workers)
	for range workers {
		wg.Go(func() {
			e := newEngine(t.TempDir())
			defer e.Stop()
			for x := range jobs {
				x.play(t, e, finds, string(own))
			}
		})
	}
	seen := map[string]bool{}
	for _, x := range everyStyle(levels...) {
		id := fmt.Sprint(x.class, x.name, x.level)
		if who := strings.ToLower(os.Getenv("EC_WHO")); !seen[id] && (who == "" || strings.Contains(strings.ToLower(x.class+" "+x.name+" "+x.who), who)) {
			seen[id] = true
			jobs <- x
		}
	}
	close(jobs)
	wg.Wait()
}

func (x tried) play(t *testing.T, e *Engine, finds int, own string) {
	a := x.player(t, x.who, x.level)
	a.sums.engine, a.sums.wanted = e, true
	a.countAll()
	a.countSlots()
	out := fmt.Sprintf("\n=== %s, %s, level %d. Skills: %s\n", x.who, x.name, x.level, strings.Join(a.mainSkills(), ", "))
	if a.sums.numbers == nil || len(a.sums.slots.by) == 0 {
		t.Errorf("%sno numbers: %s", out, a.sums.problem)
		return
	}
	if u := a.upgradeFirst(a.gearOverview()); u != nil {
		out += fmt.Sprintf("upgrade first: %s. %s\n", u.Slot, u.Why)
	}
	guide := a.S.Build.Stages // for a moment, the guide has no use for some of the points you hold
	held := sortedKeys(a.alloc)
	without := func(l []string) []string {
		return slices.DeleteFunc(slices.Clone(l), func(id string) bool { return slices.Contains(held[:min(4, len(held))], id) })
	}
	a.S.Build.Stages = slices.Clone(guide)
	for i, st := range guide {
		st.Main, st.Set1, st.Set2 = without(st.Main), without(st.Set1), without(st.Set2)
		a.S.Build.Stages[i] = st
	}
	a.countBuild()
	give := a.buildView()["give"].(map[string]giveView)
	for _, id := range a.refunds() {
		n, _ := passiveFor(id, a.S.Build.Class, a.S.Build.Ascendancy)
		out += fmt.Sprintf("  give back: %s, %+v\n", n, give[id])
		if _, told := give[id]; !told {
			t.Error(out, "nothing about this point", id, a.sums.build.key == "")
		}
	}
	a.S.Build.Stages = guide
	if r := a.nextReward(); r != nil {
		out += fmt.Sprintf("  next reward: %+v\n", *r)
	}
	for _, more := range []int{5, 20} {
		v := a.ahead(x.level + more)
		out += fmt.Sprintf("  ahead at %d, %d points, part %q\n", v.Level, v.Points, v.Part)
		for _, r := range v.Rows {
			out += fmt.Sprintf("      %s: %s | %s\n", r.Kind, r.Title, r.Text)
		}
	}
	for _, class := range sortedKeys(itemClasses) {
		for _, w := range a.S.Worn {
			if w.Class == class && a.unread("Item Class: "+class+"\nRarity: Rare\n"+w.Base+"\n--------\nItem Level: 20\n--------\nUnidentified\n") {
				out += fmt.Sprintf("  unidentified %s: %s, %s\n", w.Base, a.orb.Right, a.orb.Why)
			}
		}
	}
	a.orb = nil
	for _, f := range a.fixes(a.upgradeFirst(a.gearOverview())) {
		out += fmt.Sprintf("  fix %.0f: %s | %s | %s\n", f.value, f.Title, f.Says, f.Why)
	}
	for _, n := range a.sums.build.near {
		out += fmt.Sprintf("  near: %s, %d away, guide %v | %s | %s\n", n.Name, n.Points, n.Guide, n.Says, strings.Join(n.Stats, "; "))
		if n.Says == "" || n.Points < 1 || n.Points > 5 {
			t.Errorf("%s%+v", out, n)
		}
	}
	for _, slot := range []string{"Helmet", "Amulet"} {
		if err := a.askDeep("unique", slot); err != nil {
			t.Error(out, err)
			continue
		}
		a.countDeep()
		if d := a.sums.deep; d.busy || d.problem != "" {
			t.Errorf("%s%+v", out, d)
		}
		for _, r := range a.sums.deep.rows {
			out += fmt.Sprintf("  unique %s: %s, level %d | %s\n", slot, r.Name, r.Level, r.Says)
		}
	}
	for _, v := range a.gearOverview() {
		if v.Name != "" {
			out += fmt.Sprintf("  %s: %s %v, %d%% guide\n", v.Slot, v.Name, a.S.Worn[v.Slot].Mods, v.Score)
		}
		if g := v.Now; g != nil {
			out += fmt.Sprintf("      now %.0f: %s | %s | lucky %s\n", g.value, strings.Join(g.Want, "; "), g.Says, g.Lucky)
			if g.value > 400 || len(g.Want) == 0 {
				t.Errorf("%s%s: %+v", out, v.Slot, g)
			}
		}
	}
	try := func(it Item) {
		r, err := a.judge(it)
		if err != nil {
			out += "  ? " + it.Name + ": " + err.Error() + "\n"
			return
		}
		was := r.Swap
		a.last = r
		a.countItem()
		out += fmt.Sprintf("  find for %s: %s %v\n      guide alone: %s (%d%% against %d%%), answer: %s. %s %s %v %v\n", r.slotKey, it.Name, it.Mods, was, r.Score, r.Equipped, r.Swap, r.Reason, r.Numbers, r.Damage, r.Watch)
		if r.WithRune != "" {
			out += "      rune: " + r.WithRune + "\n"
		}
		if r.HasEquipped {
			before := a.S.Worn
			a.S.Worn = maps.Clone(before)
			if a.wear(r.slotKey, it); a.leftView() != nil {
				out += fmt.Sprintf("      old one: %s, %s. %s\n", a.left.Name, a.left.Word, a.left.Why)
			}
			a.S.Worn, a.placed = before, nil
		}
		c := itemAnswer(r)
		out += fmt.Sprintf("      card: %s | %v | %s because %s\n", c.Word, c.Lines, r.Sure, r.SureWhy)
		has := func(kind string) bool {
			return c.BigKind == kind && kind != "" || slices.ContainsFunc(c.Lines, func(l cardLine) bool { return l.Kind == kind })
		}
		if r.Swap == "catch" && !has("bad") || r.Swap == "swap" && !has("ok") && !has("") {
			t.Errorf("%sthe card doesn't say why: %+v", out, c)
		}
		if wear := r.Swap == "swap" || r.Swap == "catch"; r.Fate == nil || r.Sure == "" || wear != (r.Fate.Word == doWear) || wear == (c.Kind == "no") || len(c.Lines) == 0 && c.Big == "" {
			t.Errorf("%sthe card and the answer disagree: %s, %+v, %+v", out, r.Swap, r.Fate, c)
		}
	}
	r := rand.New(rand.NewSource(int64(x.level)))
	for _, slot := range slotsNow {
		for range finds {
			if w, ok := a.S.Worn[slot]; ok {
				if it, ok := find(r, w, slot, x.level); ok {
					try(it)
				}
			}
		}
	}
	for _, text := range strings.Split(own, "=====") {
		if strings.TrimSpace(text) != "" {
			if it, err := parseItem(strings.TrimSpace(text)); err != nil {
				out += "  ? " + err.Error() + "\n"
			} else {
				try(*it)
			}
		}
	}
	if os.Getenv("EC_SHOW") != "" {
		fmt.Print(out)
	}
}
