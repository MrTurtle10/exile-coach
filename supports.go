package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// fitting says which support gems can go in which skill. tools/build_supports.py explains the format.
var fitting struct {
	Supports []string
	Add      map[string]float64 // how much more mana a support makes the skill cost, in percent
	Skills   map[string]string
}

// A skill gem comes with two support sockets, and each Jeweller's Orb takes it one further, up to five.
const (
	firstSupports = 2
	mostSupports  = 5
)

// socketOrbs names the orb that opens each socket.
var socketOrbs = map[int]string{3: "Lesser Jeweller's Orb", 4: "Greater Jeweller's Orb", 5: "Perfect Jeweller's Orb"}

// sockets is how many supports a skill can hold now: what you said, or what you have in it already.
func (a *App) sockets(skill string) int {
	return min(mostSupports, max(firstSupports, a.S.Sockets[a.S.Hero][skill], len(a.socketed(skill))))
}

// allSockets is the number of sockets of each skill you have, for the page.
func (a *App) allSockets(st Stage) map[string]int {
	out := map[string]int{}
	for _, g := range st.Gems {
		out[g.Name] = a.sockets(g.Name)
	}
	for _, x := range a.extraSkills(st) {
		out[x.Name] = a.sockets(x.Name)
	}
	return out
}

func (a *App) setSockets(skill string, n int) {
	if a.S.Sockets == nil {
		a.S.Sockets = map[string]map[string]int{}
	}
	if a.S.Sockets[a.S.Hero] == nil {
		a.S.Sockets[a.S.Hero] = map[string]int{}
	}
	a.S.Sockets[a.S.Hero][skill] = n
}

// room says whether a support can go in a skill now, and which smaller one it takes the place of.
func (a *App) room(skill, support string) (ok bool, instead string) {
	in := a.socketed(skill)
	for _, n := range in {
		if n != support && family(n) == family(support) {
			return true, n
		}
	}
	return contains(in, support) || len(in) < a.sockets(skill), ""
}

// noRoom says what a skill with full sockets needs before another support can go in.
func (a *App) noRoom(skill string) string {
	n := a.sockets(skill)
	all := fmt.Sprintf("All %d", n)
	if n == 2 {
		all = "Both"
	}
	if n >= mostSupports {
		return fmt.Sprintf("%s support sockets of %s are in use, so take one out first.", all, skill)
	}
	return fmt.Sprintf("%s support sockets of %s are in use. A %s adds one.", all, skill, socketOrbs[n+1])
}

// socketMore names the skills you have that an orb could give the socket your guide has a support for, your main skills first.
func (a *App) socketMore(orb string) string {
	i := a.stageIndex()
	if i < 0 {
		return ""
	}
	wants := map[string]string{}
	var order []string
	for _, g := range a.S.Build.Stages[i].Gems {
		if n := a.sockets(g.Name); !a.S.Gems[g.Name] || socketOrbs[n+1] != orb || n >= mostSupports || wants[g.Name] != "" {
			continue
		}
		for _, s := range g.Supports {
			if ok, _ := a.room(g.Name, s); !ok {
				wants[g.Name] = s
				order = append(order, g.Name)
				break
			}
		}
	}
	main := a.mainSkills()
	slices.SortStableFunc(order, func(x, y string) int {
		at := func(n string) int {
			if k := slices.Index(main, n); k >= 0 {
				return k
			}
			return len(main)
		}
		return at(x) - at(y)
	})
	if len(order) == 0 {
		return ""
	}
	return "Use it on " + order[0] + ", which makes room for " + wants[order[0]] + "."
}

// supportsOf lists what fits in a skill by Path of Building 2's rule, in alphabetical order.
func supportsOf(skill string) (out []string) {
	bits, _ := base64.StdEncoding.DecodeString(fitting.Skills[skill])
	for i, n := range fitting.Supports {
		if i>>3 < len(bits) && bits[i>>3]>>(i&7)&1 == 1 {
			out = append(out, n)
		}
	}
	return
}

// fitsHere also looks at the skills inside a gem such as Blasphemy.
func (a *App) fitsHere(skill string) (out []string) {
	seen := map[string]bool{}
	for _, s := range append([]string{skill}, a.innerSkills(skill)...) {
		for _, n := range supportsOf(s) {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return
}

func (a *App) innerSkills(skill string) (out []string) {
	if i := a.stageIndex(); i >= 0 {
		for _, g := range a.S.Build.Stages[i].Gems {
			for _, n := range g.Supports {
				if g.Name == skill && hasLevels(n) {
					out = append(out, n)
				}
			}
		}
	}
	return
}

// supportOpens is the area level from which uncut support gems of a level drop, by public 1.0 guides.
var supportOpens = [...]int{1, 16, 33, 45, 55}

func (a *App) canCut(name string) bool {
	t := gemKinds[name].Tier
	return t > 0 && t <= len(supportOpens) && supportOpens[t-1] <= max(a.level(), 1)
}

type ownSupport struct{ Name, Key, Text string }

// ownSupports lists the supports you put in a skill that this part of the guide doesn't have there.
func (a *App) ownSupports(skill string) (out []string) {
	planned := map[string]bool{}
	if i := a.stageIndex(); i >= 0 {
		for _, g := range a.S.Build.Stages[i].Gems {
			for _, n := range g.Supports {
				planned[g.Name+"+"+n] = true
			}
		}
	}
	for key, on := range a.S.Gems {
		if s, n, ok := strings.Cut(key, "+"); ok && on && s == skill && !planned[key] && gemKinds[n].Kind == "support" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return
}

func (a *App) ownView(skill string) []ownSupport {
	out := []ownSupport{}
	for _, n := range a.ownSupports(skill) {
		out = append(out, ownSupport{n, skill + "+" + n, gemText[n]})
	}
	return out
}

// ownGems are the skills you have with the supports you added yourself.
func (a *App) ownGems() (out []Gem) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	st := a.S.Build.Stages[i]
	for _, g := range st.Gems {
		if s := a.ownSupports(g.Name); len(s) > 0 && a.S.Gems[g.Name] {
			out = append(out, Gem{Name: g.Name, Supports: s})
		}
	}
	for _, x := range a.extraSkills(st) {
		if x.Gear {
			if s := a.ownSupports(x.Name); len(s) > 0 {
				out = append(out, Gem{Name: x.Name, Set: fromGear, Supports: s})
			}
			continue
		}
		out = append(out, Gem{Name: x.Name, Supports: a.ownSupports(x.Name)})
	}
	return
}

// socketed lists every support you have in a skill now.
func (a *App) socketed(skill string) (out []string) {
	for key, on := range a.S.Gems {
		if s, n, ok := strings.Cut(key, "+"); ok && on && s == skill {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return
}

func family(name string) string {
	if f := gemKinds[name].Family; f != "" {
		return f
	}
	return name
}

// dropFamily takes out the other tiers of a support that goes in, since a skill holds only one of a family.
func (a *App) dropFamily(skill, name string) {
	for _, n := range a.socketed(skill) {
		if n != name && family(n) == family(name) {
			delete(a.S.Gems, skill+"+"+n)
		}
	}
}

// fitsIn lists the skills you have that a support can go in and that don't have it.
func (a *App) fitsIn(support string) (out []string) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	add := func(skill string) {
		if ok, _ := a.room(skill, support); ok && contains(a.fitsHere(skill), support) && !a.S.Gems[skill+"+"+support] && !contains(out, skill) {
			out = append(out, skill)
		}
	}
	for _, g := range a.S.Build.Stages[i].Gems {
		if a.S.Gems[g.Name] {
			add(g.Name)
		}
	}
	for _, x := range a.extraSkills(a.S.Build.Stages[i]) {
		add(x.Name)
	}
	return
}

// fitCheck is what the calculator said about the supports for one skill.
type fitCheck struct {
	skill   string // the skill whose list is open
	key     string // the question the answers belong to
	busy    bool
	counted bool
	problem string
	by      map[string]fitGain
}

type fitGain struct {
	Name     string
	Percent  *float64
	Mana     float64
	FullMana bool
}

func (a *App) showSupports(skill string) {
	if fitting.Skills[skill] == "" {
		skill = ""
	}
	if a.sums.fit.skill != skill {
		a.sums.fit = fitCheck{skill: skill}
	}
	a.count()
}

type candidate struct {
	Name    string `json:"name"`
	Instead string `json:"instead,omitempty"`
}

// candidates are the supports worth a calculation: those you could cut now and don't have in the skill.
func (a *App) candidates(skill string) (out []candidate) {
	in := a.socketed(skill)
	for _, n := range a.fitsHere(skill) {
		if !a.canCut(n) || contains(in, n) || gemKinds[n].New > 0 {
			continue
		}
		c := candidate{Name: n}
		lower := false
		for _, have := range in {
			if family(have) == family(n) {
				c.Instead, lower = have, gemKinds[have].Tier > gemKinds[n].Tier
			}
		}
		if !lower {
			out = append(out, c)
		}
	}
	return
}

// countSupports works out what each support would do for the skill whose list is open.
func (a *App) countSupports() {
	a.mu.Lock()
	f := &a.sums.fit
	char, _ := a.character()
	if a.S.NoNumbers || f.skill == "" || char == nil {
		a.mu.Unlock()
		return
	}
	skill, list := f.skill, a.candidates(f.skill)
	delete(char, "config") // here a support that needs high mana is measured and marked by itself
	key := charKey(char, []string{skill})
	if key == f.key {
		a.mu.Unlock()
		return
	}
	*f = fitCheck{skill: skill, key: key, busy: true, by: f.by}
	if !a.usesSkill(char, skill) { // a gem you're only looking at
		char["gems"] = append(char["gems"].([]obj), obj{"name": skill, "level": max(gemCap(a.level()), 1), "supports": []string{}, "set": ""})
	}
	engine := a.sums.engine
	a.push()
	a.mu.Unlock()

	by, counted := map[string]fitGain{}, false
	var err error
	for part := range slices.Chunk(list, 40) { // in parts, so that a long list doesn't run out of time
		var got struct {
			Counted  bool
			Supports []fitGain
		}
		if err = engine.askInto(map[string]any{"op": "supports", "char": char, "skill": skill, "supports": part}, &got); err != nil {
			break
		}
		counted = got.Counted
		for _, g := range got.Supports {
			by[g.Name] = g
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if f.key != key {
		return
	}
	f.busy, f.counted, f.by = false, counted, by
	if errors.Is(err, errOff) {
		f.key, f.by = "", nil
	} else if err != nil {
		f.problem = sentence(err)
	}
	a.push()
}

func (a *App) usesSkill(char obj, skill string) bool {
	if _, ok := a.granted()[skill]; ok {
		return true
	}
	return slices.ContainsFunc(char["gems"].([]obj), func(g obj) bool { return g["name"] == skill })
}

// hasCatch finds supports whose damage depends on something you must do or give up, such as a long cooldown.
// The calculator assumes the best case for them.
var hasCatch = regexp.MustCompile(`(?i)long cooldown|gaining a cooldown|only takes effect|\b(if|when) (you|they)\b|consum|sacrific|spend|recently|cannot be used until|low life`)

// fitRow is one support in the list the page shows.
type fitRow struct {
	Name, Key, Text string
	Needs           string   // the attribute it asks for
	Short           bool     // you don't have enough of it left
	Now             bool     // you can cut it now
	New             bool     `json:",omitempty"` // so new that the calculator doesn't know it
	Cut             int      // the uncut gem's level. 0 when it isn't cut from one
	Gain            *float64 `json:",omitempty"` // percent more damage with this skill
	FullMana        bool     `json:",omitempty"` // only while your mana is above 90%
	Cost            float64  `json:",omitempty"` // percent more mana
	Instead         string   `json:",omitempty"`
	Catch           bool     `json:",omitempty"` // the gain only counts under a condition its text names
	Guide           string   `json:",omitempty"` // the part of the guide that uses it in this skill
}

func (a *App) fitView() obj {
	f, i := a.sums.fit, a.stageIndex()
	if f.skill == "" || i < 0 {
		return nil
	}
	in := a.socketed(f.skill)
	instead := map[string]string{}
	for _, c := range a.candidates(f.skill) {
		instead[c.Name] = c.Instead
	}
	guide := map[string]string{}
	for _, s := range a.S.Build.Stages[i:] {
		for _, g := range s.Gems {
			for _, n := range g.Supports {
				if g.Name == f.skill && guide[n] == "" {
					guide[n] = s.Title
				}
			}
		}
	}
	have, used := a.attrsLeft()
	free := a.granted()[f.skill].Slot != ""
	rows := []fitRow{}
	for _, n := range a.fitsHere(f.skill) {
		if contains(in, n) {
			continue
		}
		r := fitRow{Name: n, Key: f.skill + "+" + n, Text: gemText[n], Now: a.canCut(n), Cut: gemKinds[n].Tier, Instead: instead[n], Guide: guide[n], Cost: fitting.Add[n], New: gemKinds[n].New > 0}
		if free {
			r.Cost = 0 // skills from a weapon cost no mana
		}
		for k, share := range gemKinds[n].Needs {
			if share > 0 {
				r.Needs, r.Short = attrNames[k], used[k]+perSupport > have[k]
				if old := r.Instead; old != "" && gemKinds[old].Needs[k] > 0 {
					r.Short = false
				}
			}
		}
		if g, ok := f.by[n]; ok && g.Percent != nil {
			p := tidy(*g.Percent)
			r.Gain, r.FullMana, r.Catch = &p, g.FullMana, p > 0 && hasCatch.MatchString(r.Text)
		}
		rows = append(rows, r)
	}
	gain := func(r fitRow) float64 {
		if r.Gain == nil {
			return 0
		}
		return *r.Gain
	}
	sort.SliceStable(rows, func(x, y int) bool {
		p, q := rows[x], rows[y]
		if p.Now != q.Now {
			return p.Now
		}
		if p.Catch != q.Catch && gain(p) > 0 && gain(q) > 0 {
			return q.Catch
		}
		return gain(p) > gain(q)
	})
	return obj{"skill": f.skill, "rows": rows, "busy": f.busy, "counted": f.counted, "problem": f.problem, "full": len(in) >= a.sockets(f.skill), "sockets": a.sockets(f.skill), "used": len(in), "orb": socketOrbs[a.sockets(f.skill)+1]}
}

// attrsLeft is what you have of each attribute, and what the supports you hold ask for together.
func (a *App) attrsLeft() (have, used three) {
	for _, r := range a.attrPlan().Rows {
		have[slices.Index(attrNames[:], r.Name)] = r.Have
	}
	for _, key := range slices.Sorted(maps.Keys(a.S.Gems)) {
		skill, n, ok := strings.Cut(key, "+")
		if !ok || !a.S.Gems[key] || !a.haveSkill(skill) {
			continue
		}
		for k, share := range gemKinds[n].Needs {
			if share > 0 && gemKinds[n].Kind == "support" {
				used[k] += perSupport
			}
		}
	}
	return
}

// haveSkill says whether a skill is on your list on the Gems tab. Ticks from earlier parts of the guide stay, but no longer count.
func (a *App) haveSkill(name string) bool {
	i := a.stageIndex()
	if i < 0 {
		return false
	}
	st := a.S.Build.Stages[i]
	return a.S.Gems[name] && slices.ContainsFunc(st.Gems, func(g Gem) bool { return g.Name == name }) ||
		slices.ContainsFunc(a.extraSkills(st), func(x extraSkill) bool { return x.Name == name })
}

type foundSkill struct{ Name, Text string }

// findSkill looks for a skill gem to add by name. Those already on the Gems tab are left out.
func (a *App) findSkill(text string) []foundSkill {
	out := []foundSkill{}
	text = strings.ToLower(strings.TrimSpace(text))
	i := a.stageIndex()
	if len(text) < 2 || i < 0 {
		return out
	}
	for _, first := range []bool{true, false} { // names that begin with it come first
		for _, n := range slices.Sorted(maps.Keys(gemKinds)) {
			low := strings.ToLower(n)
			if hasLevels(n) && gemKinds[n].Tier > 0 && !strings.Contains(n, "{") && strings.HasPrefix(low, text) == first && strings.Contains(low, text) && len(out) < 8 &&
				!a.haveSkill(n) && len(usesOf(a.S.Build.Stages[i], func(g string) bool { return g == n })) == 0 {
				out = append(out, foundSkill{n, gemText[n]})
			}
		}
	}
	return out
}
