package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	flaskHeal    = regexp.MustCompile(`(?m)^Recovers ([\d.]+)(?: \(augmented\))? (?:Life|Mana) over ([\d.]+)(?: \(augmented\))? Seconds?`)
	flaskCharges = regexp.MustCompile(`(?m)^Consumes (\d+)(?: \(augmented\))? of (\d+)(?: \(augmented\))? Charges`)
	firstNumber  = regexp.MustCompile(`[\d.]+`)
)

// flaskPower weighs a life or mana flask: how much it gives, how fast, and how often you can drink it.
// The weights are a judgement: twice the amount counts double, half the time about 1.4 times.
func flaskPower(it Item) (power, amount, seconds float64) {
	raw := strings.ReplaceAll(it.Raw, "\r", "")
	m := flaskHeal.FindStringSubmatch(raw)
	if m == nil {
		return
	}
	amount, _ = strconv.ParseFloat(m[1], 64)
	seconds, _ = strconv.ParseFloat(m[2], 64)
	power = amount / math.Sqrt(math.Max(seconds, 0.25))
	if c := flaskCharges.FindStringSubmatch(raw); c != nil {
		use, _ := strconv.ParseFloat(c[1], 64)
		full, _ := strconv.ParseFloat(c[2], 64)
		if use > 0 && full >= use {
			power *= math.Pow(full/use, 0.3)
		}
	}
	for _, mod := range it.Mods {
		n, _ := strconv.ParseFloat(firstNumber.FindString(mod), 64)
		switch l := strings.ToLower(mod); {
		case strings.Contains(l, "charges per second"):
			power *= 1 + n*0.7
		case strings.Contains(l, "chance to gain a charge"), strings.Contains(l, "increased charges"):
			power *= 1 + n/250
		case strings.Contains(l, "more recovery if"): // on low life, which is when it matters
			power *= 1 + n/300
		case strings.Contains(l, "recovered instantly"), strings.Contains(l, "recovery applied instantly"):
			power *= 1 + n/200
		}
	}
	return
}

// flasks compares two flasks by what they give you, because guides say nothing about their stats.
func (c bench) flasks(r *ItemReport) {
	slug := itemClasses[r.Item.Class]
	if slug != "lifeflask" && slug != "manaflask" {
		return
	}
	kind := map[string]string{"lifeflask": " Life Flask", "manaflask": " Mana Flask"}[slug]
	if r.same {
		if n := bestFlask(kind, c.level); n != "" && bases[n].Level > bases[r.Item.Base].Level {
			r.Reason = fmt.Sprintf("You can use a bigger one now: %s. Look in town.", n)
		}
		return
	}
	w, ok := c.worn[map[string]string{"lifeflask": "Life flask", "manaflask": "Mana flask"}[slug]]
	if !ok {
		return
	}
	mine, had, hadTime := flaskPower(w)
	now, gives, time := flaskPower(r.Item)
	if mine == 0 || now == 0 {
		return
	}
	edge := 100 * (now/mine - 1)
	what := strings.ToLower(strings.Fields(kind)[0])
	r.HasEquipped, r.Wears, r.TypeNote = true, w.Name, ""
	r.Equipped = r.Score
	says := fmt.Sprintf("It gives %g %s in %.3g seconds. Yours gives %g in %.3g.", gives, what, time, had, hadTime)
	switch {
	case edge >= 8 && r.Item.Level > c.level && c.level > 0:
		r.Swap, r.Verdict = "later", "Keep"
		r.Reason = fmt.Sprintf("Save it for level %d. %s", r.Item.Level, says)
	case edge >= 8:
		r.Swap, r.Verdict, r.Reason = "swap", "Equip", says
	case edge > -8:
		r.Swap, r.Verdict, r.Reason = "even", "Skip", "About as good as yours. "+says
	default:
		r.Swap, r.Verdict, r.Reason = "keep", "Skip", says
	}
}

// bestFlask names the biggest flask of a kind you can use.
func bestFlask(kind string, level int) (best string) {
	for n, b := range bases {
		if b.Kind == "Flask" && strings.HasSuffix(n, kind) && b.Level <= level && (best == "" || b.Level > bases[best].Level) {
			best = n
		}
	}
	return
}

// flaskRoom says which orb could put a bigger flask ahead of yours.
func flaskRoom(it, mine Item) string {
	if !strings.HasSuffix(itemClasses[it.Class], "flask") || bases[it.Base].Level <= bases[mine.Base].Level {
		return ""
	}
	switch {
	case it.Rarity == normal:
		return "Orb of Transmutation"
	case it.Rarity == magic && len(it.Mods) < 2:
		return "Orb of Augmentation"
	}
	return ""
}
