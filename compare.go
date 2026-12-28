package main

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Pair is one row of the compare view: the same stat on your item and on the new one.
type Pair struct {
	Name, Yours, New string // Yours or New is empty when that item lacks the stat
	Way              string // up, down, same, or "" when your build has no use for it
	Level, Why       string // as in Line
	Rank             int
	Tier             int    `json:",omitempty"` // of the new item's line
	Roll             string `json:",omitempty"`
}

type amount struct {
	name string
	text string // "+8%", "1 to 4", or "" for a line without a number
	size float64
	line Line
}

var (
	leading = regexp.MustCompile(`^([+-]?\d+(?:\.\d+)?%?) (?:to )?(.+)$`)
	adds    = regexp.MustCompile(`^Adds (\d+) to (\d+) (.+)$`)
	labeled = regexp.MustCompile(`^([A-Za-z ]+): (\d+(?:\.\d+)?%?)$`)
)

func readAmount(l Line) amount {
	size := func(s string) float64 {
		n, _ := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		return n
	}
	a := amount{name: l.Text, line: l}
	if m := adds.FindStringSubmatch(l.Text); m != nil {
		a.name, a.text, a.size = "Added "+m[3], m[1]+" to "+m[2], (size(m[1])+size(m[2]))/2
	} else if m := labeled.FindStringSubmatch(l.Text); m != nil {
		a.name, a.text, a.size = m[1], m[2], size(m[2])
	} else if m := leading.FindStringSubmatch(l.Text); m != nil {
		a.name, a.text, a.size = strings.ToUpper(m[2][:1])+m[2][1:], m[1], size(m[1])
	}
	return a
}

// key keeps "+12 to X" apart from "12% to X".
func (a amount) key() string {
	return strings.ToLower(a.name) + strconv.FormatBool(strings.HasSuffix(a.text, "%"))
}

// pairs lines up two items stat by stat, with what matters most to the build first.
func pairs(yours, fresh []Line) []Pair {
	type both struct{ old, new *amount }
	rows, order := map[string]*both{}, []string{}
	put := func(lines []Line, isNew bool) {
		for _, l := range lines {
			a := readAmount(l)
			k := a.key()
			if rows[k] == nil {
				rows[k] = &both{}
				order = append(order, k)
			}
			if isNew && rows[k].new == nil {
				rows[k].new = &a
			} else if !isNew && rows[k].old == nil {
				rows[k].old = &a
			}
		}
	}
	put(fresh, true)
	put(yours, false)
	out := []Pair{}
	for _, level := range []string{"good", "some", "bad", "unknown", "none"} {
		for _, k := range order {
			b := rows[k]
			lead := b.new
			if lead == nil || b.old != nil && rank(b.old.line.Level) < rank(lead.line.Level) {
				lead = b.old
			}
			if lead.line.Level != level {
				continue
			}
			p := Pair{Name: lead.name, Level: level, Why: lead.line.Why, Rank: lead.line.Rank}
			was, now := 0.0, 0.0
			if b.old != nil {
				p.Yours, was = shown(b.old)
			}
			if b.new != nil {
				p.New, now = shown(b.new)
				p.Tier, p.Roll = b.new.line.Tier, b.new.line.Roll
			}
			diff := now - was
			if level == "bad" && lead.size >= 0 { // more of a drawback is worse
				diff = -diff
			}
			switch {
			case level == "none" || level == "unknown":
			case math.Abs(diff) < 0.001:
				p.Way = "same"
			case diff > 0:
				p.Way = "up"
			default:
				p.Way = "down"
			}
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return group(out[i]) < group(out[j]) })
	return out
}

// group puts big stats before small ones, and stats that do nothing last.
func group(p Pair) int {
	if p.Way == "" {
		return 9
	}
	return 3 - p.Rank
}

func rank(level string) int {
	return map[string]int{"good": 0, "some": 1, "bad": 2, "unknown": 3, "none": 4}[level]
}

func shown(a *amount) (string, float64) {
	if a.text == "" {
		return "Yes", 1
	}
	return a.text, a.size
}

// swapAnswer turns a finished report into one plain answer for the compare view.
func swapAnswer(r *ItemReport) string {
	switch diff := r.Score - r.Equipped; {
	case !r.HasEquipped || r.same:
		return ""
	case r.Verdict == "Keep":
		return "later"
	case r.Verdict == "Save it":
		return "keep"
	case r.Verdict == "Equip" && strings.Contains(r.Reason, "But you'd lose"):
		return "catch"
	case r.Verdict == "Equip":
		return "swap"
	case diff > -3:
		return "even"
	}
	return "keep"
}
