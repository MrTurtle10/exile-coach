package main

import (
	"fmt"
	"sort"
	"strings"
)

type Hit struct {
	Kind, Title, Text string
	score             int
}

// Words people type in a question that say nothing about what they're looking for.
var filler = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an the how do does i my me is are was to of in on for with what which where when who why can should use using next get find best and or it this that need want beat kill fight defeat go") {
		filler[w] = true
	}
}

var shorthand = map[string]string{"ed": "essence drain", "es": "energy shield", "ms": "movement speed", "res": "resistance", "resist": "resistance", "resists": "resistance",
	"swap": "set", "crit": "critical", "dmg": "damage", "asc": "ascendancy", "bosses": "boss", "gems": "gem", "uncut": "gem", "hp": "life"}

func queryWords(q string) (out []string) {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune("?!.,\"", r) {
			return ' '
		}
		return r
	}, strings.ToLower(strings.ReplaceAll(q, "’", "'")))
	all := strings.Fields(clean)
	for _, w := range all {
		if long, ok := shorthand[w]; ok {
			w = long
		}
		for _, x := range strings.Fields(w) {
			if !filler[x] && !contains(out, x) {
				out = append(out, x)
			}
		}
	}
	if len(out) == 0 {
		return all
	}
	return
}

// match scores one word: 3 for a hit, 1 for a likely typo, 0 for none. Short words must match a whole word.
func match(text, w string) int {
	if len(w) > 3 && strings.Contains(text, w) {
		return 3
	}
	typo := 0
	for _, t := range strings.FieldsFunc(text, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '\'') }) {
		if t == w {
			return 3
		}
		if len(w) >= 5 && nearly(t, w) {
			typo = 1
		}
	}
	return typo
}

// nearly allows one wrong, missing, extra or swapped letter.
func nearly(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) < len(b) {
		return a[i:] == b[i+1:]
	}
	return i == len(a) || a[i+1:] == b[i+1:] || i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

// shopSearch makes text for the game's shop and stash search, which highlights items with any of these stats.
// The game takes up to 250 characters.
func shopSearch(st Stage) string {
	var out []string
	for _, k := range []string{"maximum life", "resistance", "maximum energy shield", "movement speed", "spell damage", "spell skills", "cast speed", "chaos damage",
		"physical damage", "attack speed", "melee skills", "projectile skills", "attack skills", "grenade skills", "trap skills", "bow skills", "damage to attacks"} {
		for _, g := range st.Gear {
			if !contains(out, k) && strings.Contains(strings.ToLower(strings.Join(g.Mods, "|")), k) {
				out = append(out, k)
			}
		}
	}
	for _, g := range st.Gems {
		if contains(gemKinds[g.Name].Tags, "minion") && !contains(out, "minion skills") {
			out = append(out, "minion skills")
		}
	}
	if len(out) == 0 {
		return ""
	}
	for len(strings.Join(out, "|")) > 248 {
		out = out[:len(out)-1]
	}
	return `"` + strings.Join(out, "|") + `"`
}

// search looks through the guide, then the build's passives, gems and gear.
func (a *App) search(q string) []Hit {
	words := queryWords(q)
	hits := []Hit{}
	b := a.S.Build
	if len(words) == 0 || b == nil {
		return hits
	}
	phrase := strings.Join(words, " ")
	seen := map[string]bool{}
	add := func(kind, title, text string, bonus int) {
		t, x := strings.ToLower(kind+" "+title), strings.ToLower(text)
		score := bonus
		for _, w := range words {
			switch in, text := match(t, w), match(x, w); {
			case in == 0 && text == 0:
				return
			default:
				score += max(2*in, text)
			}
		}
		if strings.Contains(t, phrase) {
			score += 8
		} else if strings.Contains(x, phrase) {
			score += 4
		}
		if key := kind + title + text; !seen[key] {
			seen[key] = true
			hits = append(hits, Hit{kind, title, text, score})
		}
	}
	cur := ""
	if i := a.stageIndex(); i >= 0 {
		cur = b.Stages[i].Title
	}
	for _, n := range b.Notes {
		title := n.Section
		if n.Heading != "" {
			title += ", " + n.Heading
		}
		bonus := 2
		if n.Stage != "" {
			title = n.Stage + ": " + title
		}
		if n.Stage == cur {
			bonus = 5
		}
		add("Guide", title, n.Text, bonus)
	}
	for _, s := range b.Stages {
		for _, g := range s.Gems {
			for _, n := range append([]string{g.Name}, g.Supports...) {
				if d := gemText[n]; d != "" {
					add("Gem", n, d, 1)
				}
			}
			if len(g.Supports) > 0 {
				add("Gem setup", s.Title+": "+g.Name, "Supports: "+strings.Join(g.Supports, ", "), 1)
			}
		}
		for _, l := range [][]string{s.Main, s.Set1, s.Set2, s.Ascend} {
			for _, id := range l {
				n, st := passiveFor(id, b.Class, b.Ascendancy)
				add("Passive", n, strings.Join(st, ", "), 0)
			}
		}
		for _, g := range s.Gear {
			add("Gear", s.Title+": "+g.Slot+", "+g.Name, strings.Join(g.Mods, ", "), 0)
		}
	}
	for _, r := range b.quests() {
		add("Quest boss", r.Act+", "+r.Area+": "+r.Name, r.Reward, 1)
	}
	for _, l := range route {
		text := strings.Join(append(append([]string{}, l.Do...), l.Extra...), ". ") + ". Next: " + l.Next
		if g := guides[l.ID]; g.Way != "" {
			text += ". " + g.Way
			for _, x := range g.Bosses {
				text += " " + strings.TrimSpace(x.Name+": "+x.Where+". "+x.Tip)
			}
			for _, x := range g.Finds {
				text += " " + x.Name + ": " + x.Where + "."
			}
		}
		add("Area", fmt.Sprintf("Act %d, %s", areas[l.ID].Act, areas[l.ID].Name), text, 1)
	}
	if contains(words, "boss") {
		for i := range hits {
			if hits[i].Kind == "Quest boss" {
				hits[i].score += 20
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > 40 {
		hits = hits[:40]
	}
	return hits
}
