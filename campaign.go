package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file holds what helps on the way through the campaign: what a boss hits with and how ready you are, what to do
// before you leave town, how fast to go, and where you were when you stopped.

// foeView is a boss with what you bring against it.
type foeView struct {
	Name  string
	Check []foeCheck
	Bring string // a charm that helps
}

type foeCheck struct {
	Text string
	OK   bool
}

var foeKinds = []struct {
	name, res, charm string
	re               *regexp.Regexp
}{
	{"Fire", "fireRes", "Ruby Charm", regexp.MustCompile(`(?i)\bfire\b[^.]*\bdamage|wear fire`)},
	{"Cold", "coldRes", "Sapphire Charm", regexp.MustCompile(`(?i)\bcold\b[^.]*\bdamage`)},
	{"Lightning", "lightningRes", "Topaz Charm", regexp.MustCompile(`(?i)\blightning\b[^.]*\bdamage|wear lightning`)},
	{"Chaos", "chaosRes", "Amethyst Charm", regexp.MustCompile(`(?i)\bchaos\b[^.]*\bdamage|chaos and poison`)},
}

var (
	poisons = regexp.MustCompile(`(?i)\bpoison`)
	bleeds  = regexp.MustCompile(`(?i)\bbleed`)
	allKind = regexp.MustCompile(`(?i)all elements`)
	weakTo  = regexp.MustCompile(`(?i)[^.]*\b(?:weak to|resists)\b[^.]*\.?`) // what it takes, not what it deals
)

// resistNow gives your resistances: from the calculator when it knows them, and else from your saved gear.
func (a *App) resistNow() map[string]int {
	out := map[string]int{}
	if a.counted() && !a.S.NoNumbers {
		for _, k := range foeKinds {
			out[k.res] = int(math.Round(a.sums.numbers.Stats[k.res]))
		}
		return out
	}
	r := a.resistances()
	if r == nil || r["pieces"].(int) < 6 {
		return nil
	}
	for _, x := range r["list"].([]resistView) {
		out[strings.ToLower(x.Name)+"Res"] = x.Total
	}
	return out
}

// foes compares the bosses of an area with your resistances.
func (a *App) foes(area string) (out []foeView) {
	have := a.resistNow()
	goal := resistGoal(a.act, a.endgame)
	for _, b := range guides[canon(area)].Bosses {
		tip := weakTo.ReplaceAllString(b.Tip, "")
		v := foeView{Name: b.Name}
		low, charm := 1000, ""
		for i, k := range foeKinds {
			if !k.re.MatchString(tip) && !(i < 3 && allKind.MatchString(tip)) {
				continue
			}
			aim := goal
			if k.name == "Chaos" {
				aim = 0
			}
			n, known := have[k.res]
			if !known {
				continue
			}
			v.Check = append(v.Check, foeCheck{fmt.Sprintf("%s resistance %d%%", k.name, n), n >= aim})
			if n < aim && n < low {
				low, charm = n, k.charm
			}
		}
		if poisons.MatchString(tip) && charm == "" {
			charm = "Antidote Charm"
		} else if bleeds.MatchString(tip) && charm == "" {
			charm = "Staunching Charm"
		}
		if charm != "" && bases[charm].Level <= a.level() && !a.wearsBase(charm) {
			v.Bring = charm
		}
		if len(v.Check) > 0 || v.Bring != "" {
			out = append(out, v)
		}
	}
	return
}

func (a *App) wearsBase(base string) bool {
	for _, it := range a.S.Worn {
		if it.Base == base {
			return true
		}
	}
	return false
}

type paceView struct {
	Text string // how to go through this area
	Next string // the next area and its level
	Slow bool   // you're behind, so fighting more helps
}

// pace says whether to fight or to run, by your level and the area's.
func (a *App) pace() *paceView {
	level, here := a.level(), areas[a.area].Level
	if level == 0 || a.endgame || !a.tracking {
		return nil
	}
	v := &paceView{}
	if r := a.here(); r != nil {
		if id := nextIn(r.Next, areas[a.area].Act); id != "" && id != a.area {
			n := areas[id]
			v.Next = fmt.Sprintf("%s is level %d", n.Name, n.Level)
			if off := n.Level - level; off >= 3 {
				v.Next += fmt.Sprintf(", %d above you. Gain a level or two first", off)
				v.Slow = true
			}
			v.Next += "."
		}
	}
	if here > 0 && !townish(a.area) {
		switch off := level - here; {
		case off >= 3:
			v.Text = fmt.Sprintf("Run through. You're %d levels above this area, so its monsters give little.", off)
		case off <= -2:
			v.Text, v.Slow = fmt.Sprintf("Fight what you meet. You're %d levels under this area.", -off), true
		default:
			v.Text = "Fight what's on your way, and don't go looking for more."
		}
	}
	if v.Text == "" && v.Next == "" {
		return nil
	}
	return v
}

// nextIn finds the first area a direction names.
func nextIn(text string, act int) string {
	best, at := "", len(text)
	for id, x := range areas {
		if x.Level == 0 || x.Act < act || x.Act > act+1 || townish(id) || len(x.Name) < 4 {
			continue
		}
		i := strings.Index(text, x.Name)
		if i < 0 {
			continue
		}
		if i < at || i == at && best != "" && (len(x.Name) > len(areas[best].Name) || x.Name == areas[best].Name && id < best) {
			best, at = id, i
		}
	}
	return best
}

type townView struct{ Text, Tab string }

// inTown lists what to do before you leave, at most four things and the most useful first.
func (a *App) inTown() (out []townView) {
	if !townish(a.area) || a.stageIndex() < 0 || a.level() == 0 {
		return
	}
	add := func(text, tab string) { out = append(out, townView{text, tab}) }
	for _, c := range a.readyCheck() {
		if text, ok := strings.CutPrefix(c.Text, "You can use bigger ones now: "); ok && !c.OK {
			add("Buy a "+strings.ToLower(text), "Gear")
		}
	}
	if l := a.runesNow(); len(l) > 0 {
		add("Put a rune in your "+plainSlot(l[0].Slot)+". Best for you: "+l[0].Name, "Gear")
	}
	if a.S.ShopLevel[a.S.Hero] < a.level() {
		add("Look in the shops. They have new things since you gained a level", "Gear")
	}
	for _, w := range a.S.Waiting {
		if w.Level <= a.level() {
			add("Put on "+w.Name, "Gear")
			break
		}
	}
	if n := len(a.missed()); n > 0 {
		add(plural(n, "permanent reward", "permanent rewards")+" may be left behind", "Journal")
	}
	if n := a.toHire(); n > 0 && a.act >= 1 {
		add("Hire the soldiers you won on Varric's map", "Journal")
	}
	return out[:min(len(out), 4)]
}

// toHire counts recruits you ticked since you last looked in town.
func (a *App) toHire() int {
	n := 0
	for id, on := range a.S.Visited {
		n += btoi(on && strings.HasPrefix(id, "recruit|"))
	}
	return max(0, n-a.S.Hired[a.S.Hero])
}

// leftTown remembers that you've had the chance to look at the shops and hire.
func (a *App) leftTown() {
	if a.S.ShopLevel == nil {
		a.S.ShopLevel = map[string]int{}
	}
	if a.S.Hired == nil {
		a.S.Hired = map[string]int{}
	}
	a.S.ShopLevel[a.S.Hero] = a.level()
	a.S.Hired[a.S.Hero] += a.toHire()
}

// recapView is where you were when you stopped playing.
type recapView struct {
	When, Area, Next string
	Goal             string
}

const longBreak = 3 * 60 * 60

// welcomeBack notes that you return after a long break, from the last line you wrote and the first one now.
func (a *App) welcomeBack(gap int64) {
	if gap < longBreak || a.S.Build == nil || a.level() == 0 || !a.tracking {
		return
	}
	v := &recapView{When: ago(gap), Area: areas[a.area].Name, Goal: a.S.Goals[a.S.Hero]}
	if r := a.here(); r != nil {
		if v.Next = r.Next; len(r.Do) > 0 {
			for _, s := range r.Do {
				if !s.Done {
					v.Next = s.Text
					break
				}
			}
		}
	}
	a.recap = v
}

func ago(secs int64) string {
	switch h := secs / 3600; {
	case h < 36:
		return plural(int(h), "hour", "hours") + " ago"
	default:
		return plural(int((h+12)/24), "day", "days") + " ago"
	}
}

var rewardPart = regexp.MustCompile(`^\+(\d+)(%?) (.+)$`)

// rewardTotals adds up the permanent rewards you have, such as Spirit.
func (a *App) rewardTotals() (have, left []string) {
	sum := func(done bool) (out []string) {
		total, order := map[string]int{}, []string{}
		for _, r := range a.rewardList() {
			if r.Done != done {
				continue
			}
			for _, part := range strings.Split(r.Reward, ", ") {
				key, n := part, 1
				if strings.HasSuffix(part, "Weapon Set Passive Skill Points") {
					key, n = "weapon set points", 2
				} else if m := rewardPart.FindStringSubmatch(part); m != nil {
					n, _ = strconv.Atoi(m[1])
					key = m[2] + " " + strings.TrimPrefix(m[3], "to ")
				} else {
					continue
				}
				if _, seen := total[key]; !seen {
					order = append(order, key)
				}
				total[key] += n
			}
		}
		for _, k := range order {
			if k == "weapon set points" {
				out = append(out, fmt.Sprintf("%d %s", total[k], k))
			} else {
				out = append(out, fmt.Sprintf("+%d%s", total[k], strings.Replace(k, "maximum ", "", 1)))
			}
		}
		return
	}
	return sum(true), sum(false)
}

type trialView struct {
	Title, Text string
	Done, Now   bool
}

// trials lists the four ascendancy trials. The keys are those public 1.0 guides agree on.
func (a *App) trials() []trialView {
	taken := 0
	for id := range a.alloc {
		if passives[id].Ascend != "" {
			taken++
		}
	}
	for id, on := range a.S.Fixed {
		if passives[id].Ascend != "" && on != a.alloc[id] {
			taken += 2*btoi(on) - 1
		}
	}
	out := []trialView{
		{Title: "Points 1 and 2: Trial of the Sekhemas", Text: "Act 2. Kill Balbala the Traitor in Traitor's Passage for the key. The trial is level 22, so go when you're about that."},
		{Title: "Points 3 and 4: Trial of Chaos", Text: "Act 3. Kill Xyclucian the Chimera in the Chimeral Wetlands for the key. The trial is level 38."},
		{Title: "Points 5 and 6: either trial", Text: "In maps. Sekhemas: a Djinn Barya of level 60 or more, three floors. Chaos: ten rounds. Read the key, because it says how many floors or rounds it opens."},
		{Title: "Points 7 and 8: either trial", Text: "In maps. Sekhemas: a Djinn Barya of level 75 or more, four floors, with Zarokh at the end. Chaos: ten rounds and then the Trialmaster, who needs three Fates from earlier runs."},
	}
	for i := range out {
		out[i].Done = taken >= 2*i+2
	}
	if i := slices.IndexFunc(out, func(t trialView) bool { return !t.Done }); i >= 0 {
		need := []struct{ act, level int }{{2, 20}, {3, 35}, {7, 60}, {7, 75}}[i]
		out[i].Now = (a.act >= need.act || a.endgame) && a.level() >= need.level
	}
	return out
}

func (a *App) placeKey() string { return a.S.Hero + "|" + a.area }

// placeNote is what you wrote about the area you're in.
func (a *App) placeNote() string { return a.S.Places[a.placeKey()] }

func (a *App) notePlace(text string) {
	if a.S.Places == nil {
		a.S.Places = map[string]string{}
	}
	if text = strings.TrimSpace(strings.ToValidUTF8(text[:min(len(text), 300)], "")); text == "" {
		delete(a.S.Places, a.placeKey())
	} else if len(a.S.Places) < 500 {
		a.S.Places[a.placeKey()] = text
	}
}

// sheetRow is one number of the game's Character window: what the app counts, and what it would be with a reward that isn't ticked.
type sheetRow struct {
	ID, Name  string
	Now, Then float64
	Percent   bool
	more      []string // other rewards for the same number
}

var rewardStats = map[string][2]string{"maximum Life": {"life", "Life"}, "Spirit": {"spirit", "Spirit"}, "Fire Resistance": {"fireRes", "Fire resistance"},
	"Cold Resistance": {"coldRes", "Cold resistance"}, "Lightning Resistance": {"lightningRes", "Lightning resistance"}, "Chaos Resistance": {"chaosRes", "Chaos resistance"}}

// matched is every number of the Character window as it would be with all those rewards, for one yes.
func (a *App) matched() []sheetRow {
	out := []sheetRow{}
	for _, m := range a.matches() {
		for _, q := range a.missed() {
			if p := rewardPart.FindStringSubmatch(q.Reward); p != nil && q.key() != m.ID && !a.S.Visited["no|"+q.key()] && rewardStats[strings.TrimPrefix(p[3], "to ")][1] == m.Name {
				n, _ := strconv.ParseFloat(p[1], 64)
				m.Then += n
				m.more = append(m.more, q.key())
			}
		}
		out = append(out, m)
	}
	return out
}

// matches asks about the rewards you may have. The game logs few of them, but its Character window shows whether you got them.
func (a *App) matches() []sheetRow {
	out := []sheetRow{}
	if !a.counted() || a.sums.numbers == nil || a.S.NoNumbers || len(a.S.Worn) < 6 {
		return out
	}
	asked := map[string]bool{}
	for _, q := range a.missed() {
		m := rewardPart.FindStringSubmatch(q.Reward)
		if m == nil || a.S.Visited["no|"+q.key()] {
			continue
		}
		stat, ok := rewardStats[strings.TrimPrefix(m[3], "to ")]
		now, known := a.sums.numbers.Stats[stat[0]]
		if !ok || !known || asked[stat[0]] { // one at a time for each number
			continue
		}
		asked[stat[0]] = true
		n, _ := strconv.ParseFloat(m[1], 64)
		out = append(out, sheetRow{q.key(), stat[1], math.Round(now), math.Round(now) + n, m[2] == "%", nil})
	}
	return out
}
