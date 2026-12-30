package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This file reads the player's loot filter to say which of its rules is behind a drop, and to warn about names the game
// no longer has. The filter is only read. Format: https://www.pathofexile.com/item-filter/about

// filterBlock is one rule of a filter.
type filterBlock struct {
	line  int
	name  string // what the author calls it
	hide  bool
	goes  bool // it ends in Continue, so a later rule may still decide
	where []condition
}

type condition struct {
	what, op string
	values   []string
}

// readFilterFile is a filter the app has read, kept until the file changes.
type readFilterFile struct {
	path   string
	when   int64
	blocks []filterBlock
	gone   []string // names in it that the game no longer has
}

// renamed are the currencies that patch 1.0.0c gave a new name.
var renamed = map[string]string{"Crimson Copper": "Sanguar Resin", "Crimson Leather": "Sanguar Thread", "Crimson Silver": "Sanguar Oil"}

var (
	filterWord = regexp.MustCompile(`"([^"]*)"|(\S+)`)
	filterTag  = regexp.MustCompile(`\$(type|tier)->(\S+)`)
	filterHead = regexp.MustCompile(`^(Show|Hide|Minimal)\b(.*)$`)
	filterOps  = []string{"=", "==", "!", "!=", "<", "<=", ">", ">="}
)

// readBlocks takes a filter apart. An imported file stays a rule nobody can check.
func readBlocks(text string) (out []filterBlock) {
	var now *filterBlock
	note := ""
	done := func() {
		if now != nil {
			out = append(out, *now)
		}
		now = nil
	}
	for i, l := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		l = strings.TrimSpace(l)
		if c, ok := strings.CutPrefix(l, "#"); ok {
			if c = strings.Trim(c, "#=-! \t"); c != "" {
				note = c
			}
			continue
		}
		if m := filterHead.FindStringSubmatch(l); m != nil {
			done()
			name := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(m[2]), "#"))
			if name == "" {
				name = note
			}
			now, note = &filterBlock{line: i + 1, name: ruleName(name), hide: m[1] == "Hide"}, ""
			continue
		}
		if strings.HasPrefix(l, "Import") {
			done()
			out = append(out, filterBlock{line: i + 1, name: "an imported filter", goes: true, where: []condition{{what: "Import"}}})
			continue
		}
		if now == nil || l == "" {
			continue
		}
		words := []string{}
		for _, w := range filterWord.FindAllStringSubmatch(l, -1) {
			if strings.HasPrefix(w[2], "#") {
				break
			}
			words = append(words, w[1]+w[2])
		}
		if len(words) == 0 {
			continue
		}
		c := condition{what: words[0], values: words[1:]}
		if len(c.values) > 0 && slices.Contains(filterOps, c.values[0]) {
			c.op, c.values = c.values[0], c.values[1:]
		}
		if c.what == "Continue" {
			now.goes = true
		} else if !strings.HasPrefix(c.what, "Set") && !strings.HasPrefix(c.what, "Play") && !strings.HasPrefix(c.what, "Custom") && !strings.HasPrefix(c.what, "Disable") && !strings.HasPrefix(c.what, "Enable") && c.what != "MinimapIcon" {
			now.where = append(now.where, c)
		}
	}
	done()
	return
}

// ruleName makes the tags of the best known filters readable, such as "$type->currency->orbs $tier->t1".
func ruleName(s string) string {
	parts := []string{}
	for _, m := range filterTag.FindAllStringSubmatch(s, -1) {
		if t := strings.ReplaceAll(m[2], "->", " "); m[1] == "tier" {
			parts = append(parts, "tier "+t)
		} else {
			parts = append(parts, t)
		}
	}
	if len(parts) > 0 {
		s = strings.Join(parts, ", ")
	}
	if r := []rune(s); len(r) > 80 {
		s = string(r[:79]) + "…"
	}
	return s
}

// goneNames lists the base types a filter asks for that the game doesn't have any more. Such a name makes the game refuse
// the whole filter. Names that are part of one that still exists are fine.
func goneNames(blocks []filterBlock) (out []string) {
	still := slices.DeleteFunc(sortedKeys(bases), func(n string) bool { return slices.Contains(goneBases, n) })
	for _, b := range blocks {
		for _, c := range b.where {
			if c.what != "BaseType" {
				continue
			}
			for _, v := range c.values {
				if renamed[v] == "" && !slices.Contains(goneBases, v) || slices.Contains(out, v) || v == "Stout Crossbow" { // that one no longer drops, but the game still knows it
					continue
				}
				if c.op != "==" && slices.ContainsFunc(still, func(n string) bool { return strings.Contains(n, v) }) {
					continue
				}
				out = append(out, v)
			}
		}
	}
	return
}

// facts is what the copied text of an item tells about it, in the filter's own words. What isn't in it stays unknown.
type facts struct {
	text  map[string]string
	num   map[string]float64
	is    map[string]bool
	base  string
	exact bool // base is the whole name, not a guess from a magic item's name
	mods  bool // the names of its modifiers were in the text
}

func factsOf(raw string, area int) (f facts, ok bool) {
	raw = cannotUse.ReplaceAllString(strings.ReplaceAll(strings.ReplaceAll(raw, "\r", ""), "’", "'"), "")
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "Item Class: ") || !strings.HasPrefix(lines[1], "Rarity: ") {
		return
	}
	f = facts{text: map[string]string{"Class": strings.TrimSpace(lines[0][12:])}, num: map[string]float64{}, is: map[string]bool{}}
	if r := strings.TrimSpace(lines[1][8:]); slices.Contains(rarities, r) {
		f.text["Rarity"] = r
	} else if r == "Currency" || r == "Gem" {
		f.text["Rarity"] = "Normal"
	}
	name := strings.TrimSpace(lines[2])
	f.base, f.exact = name, true
	if second := strings.TrimSpace(lines[min(3, len(lines)-1)]); len(lines) > 3 && !strings.HasPrefix(second, "--") && second != "" {
		f.base = second
	} else if b := findBase(name); b != "" {
		f.base = b
	} else if f.text["Rarity"] == "Magic" {
		f.exact = false
	}
	f.base = strings.TrimPrefix(f.base, "Superior ")
	for label, key := range map[string]string{"Item Level: ": "ItemLevel", "Stack Size: ": "StackSize", "Quality: ": "Quality", "Waystone Tier: ": "WaystoneTier"} {
		if _, rest, found := strings.Cut(raw, "\n"+label); found {
			if n, err := strconv.ParseFloat(number.FindString(thousands.ReplaceAllString(strings.Split(rest, "/")[0], "$1$2")), 64); err == nil {
				f.num[key] = n
			}
		}
	}
	if _, found := f.num["Quality"]; !found {
		f.num["Quality"] = 0
	}
	if strings.Contains(f.text["Class"], "Gem") {
		if m := reqLvl.FindStringSubmatch(raw); m != nil {
			f.num["GemLevel"], _ = strconv.ParseFloat(m[1], 64)
		}
	}
	f.num["Sockets"] = float64(socketsOn(raw))
	if b, known := bases[f.base]; known {
		f.num["DropLevel"] = float64(max(b.Level, 1))
		armour := b.Armour
		if b.Kind == "Focus" {
			armour = "Energy Shield"
		}
		for _, d := range [][2]string{{"Armour", "BaseArmour"}, {"Evasion", "BaseEvasion"}, {"Energy Shield", "BaseEnergyShield"}} {
			if !slices.Contains(strings.Split(armour, "/"), d[0]) {
				f.num[d[1]] = 0
			} else {
				f.is[d[1]] = true
			}
		}
	}
	if area > 0 {
		f.num["AreaLevel"] = float64(area)
	}
	f.is["Corrupted"], f.is["Mirrored"] = corruptedLine.MatchString(raw), strings.Contains(raw, "\nMirrored")
	f.is["Identified"] = !strings.Contains(raw, "\nUnidentified")
	return f, true
}

var corruptedLine = regexp.MustCompile(`(?m)^(?:Twice )?Corrupted\s*$`)

var rarities = []string{"Normal", "Magic", "Rare", "Unique"}

type answer int

const (
	never answer = iota
	maybe
	yes
)

func meets(b bool) answer {
	if b {
		return yes
	}
	return never
}

func compare(have float64, op string, want float64) bool {
	switch op {
	case "<":
		return have < want
	case "<=":
		return have <= want
	case ">":
		return have > want
	case ">=":
		return have >= want
	case "!", "!=":
		return have != want
	}
	return have == want
}

// meets says whether an item meets one condition of a rule.
func (f facts) meets(c condition) answer {
	switch c.what {
	case "Class", "BaseType":
		have, known := f.text["Class"], true
		if c.what == "BaseType" {
			have, known = f.base, f.exact
		}
		found := slices.ContainsFunc(c.values, func(v string) bool {
			if c.op == "==" {
				return have == v
			}
			return strings.Contains(strings.ToLower(have), strings.ToLower(v))
		})
		if c.op == "!" || c.op == "!=" {
			found = !found
		}
		if !known && !(found && c.op == "") {
			return maybe
		}
		return meets(found)
	case "Rarity":
		at := slices.Index(rarities, f.text["Rarity"])
		if at < 0 || len(c.values) > 1 && strings.HasPrefix(c.op, "!") || slices.ContainsFunc(c.values, func(v string) bool { return !slices.Contains(rarities, v) }) {
			return maybe
		}
		return meets(slices.ContainsFunc(c.values, func(v string) bool {
			want := slices.Index(rarities, v)
			return want >= 0 && compare(float64(at), c.op, float64(want))
		}))
	case "Corrupted", "Mirrored", "Identified":
		return meets(len(c.values) > 0 && strings.EqualFold(c.values[0], "true") == f.is[c.what])
	}
	have, known := f.num[c.what]
	if !known && f.is[c.what] && len(c.values) == 1 && c.values[0] == "0" { // it has some, only not how much
		return meets(c.op == ">" || c.op == ">=" || c.op == "!" || c.op == "!=")
	}
	odd := slices.ContainsFunc(c.values, func(v string) bool { _, err := strconv.ParseFloat(v, 64); return err != nil })
	if !known || len(c.values) == 0 || odd || len(c.values) > 1 && strings.HasPrefix(c.op, "!") {
		return maybe
	}
	return meets(slices.ContainsFunc(c.values, func(v string) bool {
		n, err := strconv.ParseFloat(v, 64)
		return err == nil && compare(have, c.op, n)
	}))
}

// ruleFor is the first rule that an item meets, as the game does it. sure is false when an earlier one, or this one, asks
// for something the copied text doesn't say.
func ruleFor(blocks []filterBlock, f facts) (found *filterBlock, certain bool) {
	certain = true
	var last *filterBlock // of those that let a later rule decide
	for i, b := range blocks {
		all := yes
		for _, c := range b.where {
			if all = min(all, f.meets(c)); all == never {
				break
			}
		}
		if all == yes && b.goes {
			last = &blocks[i]
			continue
		}
		if all == yes {
			return &blocks[i], certain
		}
		certain = certain && all == never
	}
	return last, certain
}

// yourFilter is the filter the player uses in the game, as far as the app can tell. It's empty when it can't.
func (a *App) yourFilter() (name, path string) {
	if f := a.S.Filter; f != nil && a.S.UsesFilter == "" {
		return strings.TrimSuffix(ownFilter, ".filter"), f.Path
	}
	if p := a.filterPaths[a.S.UsesFilter]; p != "" {
		return a.S.UsesFilter, p
	}
	if len(a.filterNames) == 1 {
		return a.filterNames[0], a.filterPaths[a.filterNames[0]]
	}
	return "", ""
}

// readYours reads that filter again when it changed.
func (a *App) readYours() (name string, f *readFilterFile) {
	name, path := a.yourFilter()
	if path == "" {
		return "", nil
	}
	if a.filterRead != nil && a.filterRead.path == path && time.Since(a.filterStat) < 5*time.Second {
		return name, a.filterRead
	}
	a.filterStat = time.Now()
	st, err := os.Stat(path)
	if err != nil || st.Size() > 20<<20 {
		a.filterRead = nil
		return "", nil
	}
	if r := a.filterRead; r != nil && r.path == path && r.when == st.ModTime().UnixNano() {
		return name, r
	}
	b, err := os.ReadFile(path)
	if err != nil {
		a.filterRead = nil
		return "", nil
	}
	blocks := readBlocks(string(b))
	a.filterRead = &readFilterFile{path, st.ModTime().UnixNano(), blocks, goneNames(blocks)}
	return name, a.filterRead
}

type whyView struct {
	Text string
	Hide bool
}

// filterWhy says which rule of your filter the item you just checked meets.
func (a *App) filterWhy() *whyView {
	if a.last == nil && a.orb == nil && a.mapped == nil && a.tablet == nil && a.gem == nil {
		return nil
	}
	name, r := a.readYours()
	if r == nil || len(r.blocks) == 0 {
		return nil
	}
	area := a.areaLevel
	if townish(a.area) {
		area = 0
	}
	key := fmt.Sprint(r.path, r.when, area, "\n", a.lastText)
	if a.whyFor == key {
		return a.why
	}
	a.whyFor, a.why = key, nil
	f, ok := factsOf(a.lastText, area)
	if !ok {
		return nil
	}
	b, certain := ruleFor(r.blocks, f)
	may := ""
	if !certain {
		may = "probably "
	}
	if b == nil {
		a.why = &whyView{Text: capital(may + "no rule of " + name + " is about it, so it has the game's own look.")}
		return a.why
	}
	does := "shows"
	if b.hide {
		does = "hides"
	}
	called := ""
	if b.name != "" {
		called = " by its rule “" + b.name + "”"
	}
	a.why = &whyView{fmt.Sprintf("%s %s%s it%s, line %d.", name, may, does, called, b.line), b.hide}
	return a.why
}

// filterAlarm warns when your filter still has names the game dropped, because the game then refuses all of it.
func (a *App) filterAlarm() string {
	name, r := a.readYours()
	if r == nil || len(r.gone) == 0 {
		return ""
	}
	list := []string{}
	for _, n := range r.gone[:min(len(r.gone), 4)] {
		if new := renamed[n]; new != "" {
			n += " (now " + new + ")"
		}
		list = append(list, n)
	}
	if more := len(r.gone) - len(list); more > 0 {
		list = append(list, fmt.Sprintf("%d more", more))
	}
	fix := "Get its newest version, then reload it in the game's options."
	if f := a.S.Filter; f != nil && r.path == f.Path {
		fix = "Get the newest version of " + f.Base + ", make this one again on the Gear tab, then reload it in game."
		if f.Base == "" || !slices.ContainsFunc(r.gone, func(n string) bool { return renamed[n] == "" }) {
			fix = "Make it again on the Gear tab, then reload it in game."
		}
	}
	return name + " uses " + plural(len(r.gone), "name", "names") + " the game no longer has: " + strings.Join(list, ", ") + ". The game may refuse the whole filter. " + fix
}

// useNewNames puts today's names in the copy of a filter, so that the game accepts it.
func useNewNames(text string) string {
	for old, now := range renamed {
		text = strings.ReplaceAll(text, `"`+old+`"`, `"`+now+`"`)
	}
	return text
}
