package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// The card is the short answer that appears beside the mouse. Windows draws it, see card_windows.go. It never takes
// a click or the keyboard from the game, and it goes away by itself.

// cardLine is one line of it. Kind picks the colour: ok, bad, gold, dim, or empty for plain text.
type cardLine struct{ Text, Kind string }

type mouseCard struct {
	Word, Kind   string // the answer. Kind is good, wait or no
	Name, Rarity string
	Big, BigName string // the one number that says why, when there is one
	BigKind      string
	Lines        []cardLine
}

const mostLines = 5

func (c *mouseCard) add(kind, format string, v ...any) {
	if text := strings.TrimSpace(fmt.Sprintf(format, v...)); text != "" && len(c.Lines) < mostLines {
		c.Lines = append(c.Lines, cardLine{text, kind})
	}
}

// short keeps the first sentence. The window has the rest.
func short(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}

// answer is the card for whatever was checked last, or for the problem.
func (a *App) answer(problem string) *mouseCard {
	switch {
	case problem != "":
		c := &mouseCard{Word: "Can't check this", Kind: "wait"}
		c.add("", "%s", problem)
		return c
	case a.scanned != nil:
		return a.scanAnswer()
	case a.placed != nil:
		c := &mouseCard{Word: "Saved as what you wear", Kind: "good", Name: a.placed.Name, Rarity: a.placed.Rarity}
		c.add("dim", "%s", strings.ReplaceAll(a.placed.Slot, ", weapon set 1", ""))
		return c
	case a.gem != nil:
		c := &mouseCard{Word: a.gem.Verdict, Kind: "good", Name: a.gem.Name}
		if c.Word == "Skip" {
			c.Word, c.Kind = "Skip it", "no"
		}
		c.add("", "%s", a.gem.Reason)
		for _, s := range a.gem.Setup[:min(2, len(a.gem.Setup))] {
			c.add("dim", "%s", s)
		}
		return c
	case a.mapped != nil:
		c := &mouseCard{Word: a.mapped.Verdict, Kind: map[string]string{"Skip it": "no", "Careful": "wait"}[a.mapped.Verdict], Name: a.mapped.Name, Rarity: a.mapped.Rarity}
		c.add("", "%s", a.mapped.Reason)
		for _, l := range a.mapped.Worst {
			c.add("bad", "%s", l.Text)
		}
		return c
	case a.tablet != nil:
		c := &mouseCard{Word: a.tablet.Verdict, Kind: "good", Name: a.tablet.Name, Rarity: a.tablet.Rarity}
		if c.Word == plainTablet {
			c.Kind = "no"
		}
		c.add("", "%s", a.tablet.Reason)
		c.add("dim", "%s", a.tablet.Next)
		return c
	case a.orb != nil:
		c := &mouseCard{Word: "Use it", Kind: "good", Name: a.orb.Name, Rarity: "Normal"}
		if a.orb.Unread {
			c.Word = "Identify it"
			if a.orb.Right == "no" {
				c.Word, c.Kind = "Not worth much to you", "no"
			}
			c.add("", "%s", a.orb.Why)
			return c
		}
		switch a.orb.Right {
		case "yes":
			c.add("ok", "On %s.", a.orb.For)
		case "no":
			c.Word, c.Kind = "Not on that item", "no"
			c.add("", "%s", short(a.orb.Why))
		default:
			c.Word, c.Name, c.Kind = a.orb.Name, "", "wait"
			c.add("", "%s", short(a.orb.Does))
		}
		if a.orb.Mine != "" {
			c.add("ok", "%s", a.orb.Mine)
		} else if a.orb.Right != "yes" {
			c.add("dim", "%s", short(a.orb.Use))
		}
		c.add("gold", "%s", a.orb.Worth)
		return c
	case a.last != nil:
		return itemAnswer(a.last)
	}
	return nil
}

func (a *App) scanAnswer() *mouseCard {
	c := &mouseCard{Word: "Point at the next piece", Kind: "good"}
	if a.placed != nil {
		c.Word, c.Name, c.Rarity = "Saved", a.placed.Name, a.placed.Rarity
		c.add("dim", "%s", strings.ReplaceAll(a.placed.Slot, ", weapon set 1", ""))
	}
	if next := a.nextScan(); next != "" {
		c.add("gold", "Still to do: %s", strings.ToLower(strings.ReplaceAll(next, ", weapon set 1", "")))
	} else {
		c.add("ok", "That's everything. Press I'm done in the app.")
	}
	return c
}

// word is the answer in as few words as possible, for the card and for the page.
func (r *ItemReport) word() (text, kind string) {
	switch {
	case r.same && r.Offered != "":
		return "Still wearing this?", "wait"
	case r.same:
		return "You're wearing this", "good"
	case r.Need != "":
		return r.Need, "wait"
	case r.Swap == "later" || r.Verdict == "Keep":
		return fmt.Sprintf("Save it for level %d", r.Item.Level), "wait"
	case r.Swap == "swap":
		return "Swap it", "good"
	case r.Swap == "catch":
		return "Swap it, but read this", "wait"
	case r.WithRune != "":
		return "Better with a rune", "wait"
	case r.Swap == "even":
		return "No need to swap", "no"
	case r.Swap == "keep":
		return "Keep yours", "no"
	}
	switch r.Verdict {
	case "Equip":
		return "Wear it", "good"
	case "Good for now":
		return "Wear it for now", "good"
	case "Useful":
		return "Useful", "good"
	case "Save it":
		return "Save it for later", "wait"
	case "Small help":
		return "Small help", "wait"
	case "Weak":
		return "Don't bother", "no"
	}
	return "Skip it", "no"
}

// bigNumber is the one number that explains the answer: the most it adds when you should wear it, and the most it
// costs when you shouldn't. It compares your main skill with staying alive, and never argues against the answer.
func (r *ItemReport) bigNumber() (big *Big) {
	if r == nil || r.Counting || r.same {
		return nil
	}
	_, kind := r.word()
	best, skill := 1.0, false
	for i, d := range r.Damage {
		name, hit := strings.CutSuffix(d.Name, " damage")
		if hit && skill || !hit && d.Name != "survival" {
			continue // the first skill is the one you use most
		}
		text, v := "", 0.0
		switch c := d.Change.(type) {
		case float64:
			text, v = fmt.Sprintf("%+.0f%%", c), c
		case string:
			times, ok := strings.CutSuffix(c, " times the")
			if !ok {
				continue
			}
			text, v = "×"+times, 1000
		}
		skill = skill || hit && name != ""
		if kind == "no" {
			v = -v
		}
		if v >= best {
			best, big = v, &Big{Text: text, Name: d.Name, Row: i, Good: kind != "no"}
		}
	}
	return big
}

// Big is that number. Row is its place in the report's Damage.
type Big struct {
	Text, Name string
	Row        int
	Good       bool
}

func itemAnswer(r *ItemReport) *mouseCard {
	c := &mouseCard{Name: r.Item.Name, Rarity: r.Item.Rarity}
	c.Word, c.Kind = r.word()
	big := r.bigNumber()
	if big != nil {
		c.Big, c.BigName, c.BigKind = big.Text, big.Name, "bad"
		if big.Good {
			c.BigKind = "ok"
		}
	}
	for _, w := range r.Warn[:min(2, len(r.Warn))] { // what it costs comes first
		if r.Swap == "swap" || r.Swap == "catch" || r.Need != "" {
			c.add("bad", "%s", capital(w))
		}
	}
	if _, but, ok := strings.Cut(r.Reason, "But "); ok && r.Swap == "catch" && len(c.Lines) == 0 {
		c.add("bad", "%s", capital(short(but)))
	}
	if r.Counting {
		c.add("dim", "Working out the damage…")
	}
	var l []cardLine
	for i, d := range r.Damage {
		if big != nil && i == big.Row {
			continue // it's the big number
		}
		text, kind := "", "ok"
		switch v := d.Change.(type) {
		case float64:
			if math.Abs(v) < 0.5 {
				continue
			}
			text = fmt.Sprintf("%+.0f%% %s", v, d.Name)
			if v < 0 {
				kind = "bad"
			}
		case string:
			text = v + " " + d.Name
			if strings.HasPrefix(v, "-") {
				kind = "bad"
			}
		}
		name, _, _ := strings.Cut(strings.ToLower(d.Name), " (")
		if kind == "bad" && slices.ContainsFunc(c.Lines, func(l cardLine) bool { return strings.Contains(strings.ToLower(l.Text), name) }) {
			continue // the warning above says it
		}
		l = append(l, cardLine{text, kind})
	}
	l = bothSides(l, c.Kind == "good", r.Swap == "even")
	shown := len(l)
	for _, x := range l {
		c.add(x.Kind, "%s", x.Text)
	}
	gains := slices.ContainsFunc(c.Lines, func(l cardLine) bool { return l.Kind == "ok" })
	if !r.Counting && (shown == 0 && big == nil || r.Swap == "swap" && !gains && big == nil) { // never only a loss next to "Swap it"
		c.Lines = slices.Insert(c.Lines, len(c.Lines)-min(shown, len(c.Lines)), cardLine{short(r.Reason), ""})
	}
	if r.Fate != nil && r.Fate.Word != doWear && r.Fate.Why != "" {
		c.add("gold", "%s: %s", r.Fate.Word, lowerFirst(short(r.Fate.Why)))
	}
	if r.Swap == "swap" && !r.Counting && r.Need == "" {
		c.add("dim", "Put it on, then point at it and press the \"I wear it\" key.")
	}
	if r.Sure == "guess" {
		c.add("dim", "%s", short(r.SureWhy))
	}
	return c
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func lowerFirst(s string) string {
	if strings.HasPrefix(s, "I ") || strings.HasPrefix(s, "I'") {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

const cardTime = 8 * time.Second

// popUp shows the card beside the mouse. fresh is for a new check. Otherwise it only updates the card that is still there.
func (a *App) popUp(problem string, fresh bool) {
	if a.S.NoCard {
		return
	}
	if c := a.answer(problem); c != nil {
		if fresh && !a.S.KnowsKey && minimised() { // said once
			a.S.KnowsKey = true
			c.add("dim", "%s brings my window back, and hides it.", a.key(4))
		}
		for i := range c.Lines {
			c.Lines[i].Text = strings.ReplaceAll(c.Lines[i].Text, `the "I wear it" key`, a.key(2))
		}
		showCard(c, fresh, a.S.TextSize == "large")
	} else if fresh { // an old answer next to a new check is misleading
		hideCard()
	}
}

// bothSides keeps the three or four changes that explain an answer. What speaks for it comes first in line, but the
// other side is never left out, so the card can't show only gains next to "No need to swap".
func bothSides(l []cardLine, yes, even bool) (out []cardLine) {
	want := map[string]int{"ok": 1, "bad": 2}
	if yes {
		want = map[string]int{"ok": 2, "bad": 1}
	} else if even {
		want["ok"] = 2
	}
	most, keep := want["ok"]+want["bad"], make([]bool, len(l))
	n := 0
	for _, all := range []bool{false, true} { // then fill what's left
		for i, x := range l {
			if n < most && !keep[i] && (all || want[x.Kind] > 0) {
				keep[i] = true
				n++
				want[x.Kind]--
			}
		}
	}
	for i, x := range l {
		if keep[i] {
			out = append(out, x)
		}
	}
	return
}
