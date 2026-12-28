package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type event struct {
	kind, a, b string // level: name, class. passive: id, name. area: id, seed. death: name.
	// gain: who, what they got for good. joined: name of another player.
	// focus: the game window came to the front (n is 1) or went to the back. trade, whisper: sender, text
	n       int
	at, end int64 // when it was logged, and where its line ends in the file
}

var (
	levelRe   = regexp.MustCompile(`: ([^\s:()]+) \(([^)]+)\) is now level (\d+)\s*$`)
	passiveRe = regexp.MustCompile(`Successfully allocated passive skill id: ([^\s,]+), name: (.+?)\s*$`)
	areaRe    = regexp.MustCompile(`Generating level (\d+) area "([^"]+)"`)
	refundRe  = regexp.MustCompile(`\] : Your passive skills have been refunded\.\s*$`)
	deathRe   = regexp.MustCompile(`\] : ([^\s:()]+) has been slain\.\s*$`)
	areaSeed  = regexp.MustCompile(`with seed (\d+)`)
	focusRe   = regexp.MustCompile(`\] \[WINDOW\] (Lost|Gained) focus\s*$`)
	tradeRe   = regexp.MustCompile(`\] : Trade accepted\.\s*$`)
	whisperRe = regexp.MustCompile(`^[^\[]*\[INFO Client \d+\] @From (?:<[^>]*> )?([^\s:]+): (.*would like to buy your .*?)\s*$`)
	gainRe    = regexp.MustCompile(`^[^\[]*\[INFO Client \d+\] : (.+?) (?:has received|have received|gained) (.+?)\.\s*$`)
	joinedRe  = regexp.MustCompile(`^[^\[]*\[INFO Client \d+\] : (\S+) has joined the area\.\s*$`)
	markupRe  = regexp.MustCompile(`\[(?:[^\[\]|]*\|)?([^\[\]|]*)\]`) // [Resistances|Cold Resistance] shows as Cold Resistance
	chatRe    = regexp.MustCompile(`\[INFO Client \d+\] (?:[#@$%&]|<|[^\s:]+: )`)
)

// telling holds a piece of every line that parseLine knows.
var telling = [][]byte{[]byte("is now level"), []byte("allocated passive"), []byte("Generating level"), []byte("been refunded"),
	[]byte("has been slain"), []byte("[WINDOW] "), []byte("Trade accepted"), []byte("@From "),
	[]byte(" received "), []byte(" gained "), []byte("has joined the area")}

// parseLine picks out the few log lines the coach uses. Chat lines are ignored, so nobody can fake an event.
func parseLine(line []byte) (event, bool) {
	if !slices.ContainsFunc(telling, func(k []byte) bool { return bytes.Contains(line, k) }) {
		return event{}, false // nearly every line, and much faster than the patterns below
	}
	if m := whisperRe.FindSubmatch(line); m != nil {
		return event{kind: "whisper", a: string(m[1]), b: string(m[2])}, true
	}
	if chatRe.Match(line) {
		return event{}, false
	}
	s := string(line)
	if m := levelRe.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[3])
		return event{kind: "level", a: m[1], b: m[2], n: n}, true
	}
	if m := passiveRe.FindStringSubmatch(s); m != nil {
		return event{kind: "passive", a: m[1], b: m[2]}, true
	}
	if m := areaRe.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		seed := ""
		if x := areaSeed.FindStringSubmatch(s); x != nil {
			seed = x[1]
		}
		return event{kind: "area", a: m[2], b: seed, n: n}, true
	}
	if m := deathRe.FindStringSubmatch(s); m != nil {
		return event{kind: "death", a: m[1]}, true
	}
	if m := focusRe.FindStringSubmatch(s); m != nil {
		return event{kind: "focus", n: map[string]int{"Gained": 1}[m[1]]}, true
	}
	if m := gainRe.FindStringSubmatch(s); m != nil {
		return event{kind: "gain", a: m[1], b: markupRe.ReplaceAllString(m[2], "$1")}, true
	}
	if m := joinedRe.FindStringSubmatch(s); m != nil {
		return event{kind: "joined", a: m[1]}, true
	}
	if tradeRe.MatchString(s) {
		return event{kind: "trade"}, true
	}
	if refundRe.MatchString(s) {
		return event{kind: "refund"}, true
	}
	return event{}, false
}

// readLog returns events from offset on, and the offset after the last complete line.
func readLog(path string, offset int64) ([]event, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, offset, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil {
		return nil, offset, err
	} else if st.IsDir() {
		return nil, offset, os.ErrInvalid
	} else if st.Size() == offset {
		return nil, offset, nil // nothing new, as nearly every second
	} else if st.Size() < offset {
		offset = 0 // the log was cleared
	}
	if _, err = f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, err
	}
	r := bufio.NewReaderSize(f, 1<<16)
	var out []event
	var minute [16]byte
	for {
		line, err := r.ReadSlice('\n') // valid until the next read, so a log of any size needs little memory
		if err == bufio.ErrBufferFull {
			var rest []byte
			line = bytes.Clone(line)
			rest, err = r.ReadBytes('\n')
			line = append(line, rest...)
		}
		if err != nil {
			return out, offset, nil
		}
		offset += int64(len(line))
		e, ok := parseLine(bytes.TrimRight(line, "\r\n"))
		if !ok && len(line) > 19 && !bytes.Equal(minute[:], line[:16]) {
			e, ok = event{kind: "tick"}, true // one a minute is enough to tell how long you play
		}
		if ok {
			if e.at, e.end = logTime(line), offset; e.at > 0 {
				copy(minute[:], line[:16])
			}
			if e.kind != "tick" || e.at > 0 {
				out = append(out, e)
			}
		}
	}
}

func findLog() string {
	var tries []string
	for d := 'C'; d <= 'Z'; d++ {
		if _, err := os.Stat(string(d) + `:\`); err != nil {
			continue // no such drive, so don't try all its folders
		}
		for _, p := range []string{`Program Files (x86)\Grinding Gear Games`, `Program Files\Grinding Gear Games`, `Grinding Gear Games`, `Games`, ``,
			`Program Files (x86)\Steam\steamapps\common`, `Program Files\Steam\steamapps\common`, `SteamLibrary\steamapps\common`, `Steam\steamapps\common`, `Games\Steam\steamapps\common`,
			`Program Files\Epic Games`, `Program Files (x86)\Epic Games`, `Epic Games`, `Games\Epic Games`, `Program Files`} {
			for _, g := range []string{"Path of Exile 2", "PathOfExile2"} {
				tries = append(tries, filepath.Join(string(d)+`:\`, p, g, "logs", "Client.txt"))
			}
		}
	}
	best, newest := "", int64(0)
	for _, p := range tries {
		if st, err := os.Stat(p); err == nil && st.ModTime().Unix() > newest {
			best, newest = p, st.ModTime().Unix()
		}
	}
	return best
}

// Hero is one character seen in the log.
type Hero struct {
	Name, Class string
	Level       int
	Seen        int `json:"seen"`
}

// classOf gives the class behind an ascendancy, because the log prints the ascendancy once you have one.
// The game's own ids start with the class, as in "Warrior1".
func classOf(s string) string {
	if id := ascendID[s]; id != "" {
		return id[:strings.IndexAny(id, "0123456789")]
	}
	return s
}

// plays says whether a character of this class can follow the build.
func (b *Build) plays(class string) bool {
	return class == b.Ascendancy || classOf(class) == classOf(b.Class)
}

// wrongClass returns the class of your character when the guide is for another one.
func (a *App) wrongClass() string {
	h, b := a.heroes[a.S.Hero], a.S.Build
	if h == nil || b == nil || b.Class == "" || b.plays(h.Class) {
		return ""
	}
	mine := classOf(h.Class)
	for name := range ascendID {
		if classOf(name) == mine {
			return mine
		}
	}
	return "" // an ascendancy I can't place isn't proof
}

type Alert struct {
	ID          int
	Kind        string // point, equip, stage, area, warn, info
	Title, Text string
	Speak       bool
}

// apply updates the app's picture of the character. Alerts are raised only for live events.
func (a *App) apply(e event, live bool) {
	was := a.run.Deaths
	if gap := e.at - a.run.Last; e.at > 0 && a.run.Last > 0 && gap >= longBreak {
		if a.paused, a.pausedAt = gap, e.at; live {
			a.welcomeBack(gap)
		}
	}
	a.run.feed(e, a.S.Hero)
	a.diary.feed(e, a.S.Hero, a.run, a.tracking)
	switch e.kind {
	case "death":
		if live && a.run.Deaths > was {
			a.onDeath()
		}
	case "whisper":
		if live {
			a.alert("info", e.a+" wants to buy something", e.b, true)
		}
	case "gain":
		if a.tracking && (e.a == "You" || e.a == a.S.Hero) {
			a.onGain(e.b, live)
		}
	case "joined":
		a.others[e.a] = true
		if a.newHero == e.a {
			a.tracking, a.newHero = true, ""
		}
	case "level":
		a.seq++
		h := a.heroes[e.a]
		fresh := h == nil
		if fresh {
			h = &Hero{Name: e.a}
			a.heroes[e.a] = h
		}
		before := a.stageIndex()
		again := e.n < h.Level // levels never go down, so this is a new character with an old name
		h.Class, h.Level, h.Seen = e.b, e.n, a.seq
		if e.a != a.S.Hero {
			if a.S.Hero == "" || a.others[e.a] || contains(a.S.NotMe, e.a) {
				return
			}
			// A friend can reach level 2 as well. Only a level 2 in the first area looks like your own new character.
			// For any other new name the app only asks, and goes on following you.
			if e.n == 2 && a.lastArea == "G1_1" {
				a.newHero = e.a
				if me := a.heroes[a.S.Hero]; me != nil && me.Level > 3 {
					a.tracking = false
				}
			} else if live && fresh && a.tracking {
				a.newHero = e.a
			}
			return
		}
		a.tracking, a.newHero = true, ""
		if live {
			a.recap = nil
		}
		if again {
			a.alloc, a.plain, a.act, a.endgame = map[string]bool{}, map[string]bool{}, 1, false
			if live {
				a.forget()
			}
			for key := range a.gained { // those were the old character's
				delete(a.S.Visited, key)
				delete(a.S.Visited, "log|"+key)
			}
			clear(a.gained)
		}
		if live {
			a.onLevel(e.n)
			a.onStage(before) // some guides split their stages by level
		}
	case "area":
		a.lastArea = e.a
		ar, ok := areas[e.a]
		if !ok || !a.tracking {
			return
		}
		if live && townish(a.area) && !townish(e.a) {
			a.leftTown()
		}
		a.area, a.areaLevel = e.a, e.n
		if live && ar.Map {
			a.openMap()
		}
		if isHideout(e.a) {
			return
		}
		if lv := a.level(); lv > 0 && e.n > lv+12 {
			return // visiting a friend who is much further on
		}
		before := a.stageIndex()
		if ar.Map {
			a.endgame = true
		} else if campaignRe.MatchString(e.a) && ar.Act > a.act {
			a.act = ar.Act
		}
		if !live && campaignRe.MatchString(e.a) && !a.visited(e.a) {
			a.firstVisit()
		}
		if live {
			a.onStage(before)
			if !strings.Contains(e.a, "town") {
				a.onArea(ar)
			}
		}
	case "passive":
		if !a.tracking {
			return
		}
		id := a.resolve(e.a, e.b)
		if id == "" {
			return
		}
		a.alloc[id], a.plain[id] = true, true
		if i := a.stageIndex(); i >= 0 {
			s := a.S.Build.Stages[i]
			a.plain[id] = contains(s.Main, id) || !contains(s.Set1, id) && !contains(s.Set2, id)
		}
		if live {
			delete(a.S.Fixed, id)
			a.onPassive(id, e.b)
		}
	case "refund":
		if a.tracking {
			a.alloc, a.plain = map[string]bool{}, map[string]bool{}
			if live {
				a.S.Fixed = map[string]bool{}
				a.alert("info", "Passives refunded", "I cleared your passive list. Follow the plan from the top.", true)
			}
		}
	}
}

// forget drops the ticks and gear of a character whose name a new one has taken.
func (a *App) forget() {
	a.S.Fixed, a.S.Gems, a.S.Visited = map[string]bool{}, map[string]bool{}, map[string]bool{}
	a.S.Worn, a.S.Waiting = map[string]Item{}, nil
	a.placed, a.scanned = nil, nil
	delete(a.S.GemLevels, a.S.Hero)
	delete(a.S.GemBonus, a.S.Hero)
	delete(a.S.GemSeen, a.S.Hero)
	delete(a.S.Sockets, a.S.Hero)
	delete(a.S.Newest, a.S.Hero)
	a.last, a.before = nil, nil
	a.sums.forget()
}

var campaignRe = regexp.MustCompile(`^G\d`)

// resolve finds the tree node for a log line. Class-specific nodes can carry another id, so it falls back to the name.
func (a *App) resolve(id, name string) string {
	if n, ok := byLogID[id]; ok {
		return n
	}
	b := a.S.Build
	if b == nil {
		return ""
	}
	if n, ok := b.Aliases[normID(id)]; ok {
		return n
	}
	for _, s := range b.Stages {
		for _, list := range [][]string{s.Main, s.Set1, s.Set2, s.Ascend} {
			for _, n := range list {
				if pn, _ := passiveFor(n, b.Class, b.Ascendancy); pn == name && !a.has(n) {
					return n
				}
			}
		}
	}
	return ""
}

func (a *App) has(id string) bool {
	if v, ok := a.S.Fixed[id]; ok {
		return v
	}
	return a.alloc[id]
}

func (a *App) stageIndex() int {
	b := a.S.Build
	if b == nil || len(b.Stages) == 0 {
		return -1
	}
	if a.S.Stage >= 0 && a.S.Stage < len(b.Stages) {
		return a.S.Stage
	}
	best := 0
	for i, s := range b.Stages {
		if s.Level > 0 {
			if a.level() >= s.Level {
				best = i
			}
		} else if s.Act > 0 && s.Act <= a.act {
			best = i
		} else if s.Act == 0 && a.endgame && i > best {
			return i // the first endgame stage. Later ones depend on gear, so the player picks them.
		}
	}
	return best
}

// done says whether a point is taken in the way the stage wants it: normally, or in a weapon set.
// The game makes you refund a point before you can move it between the two.
func (a *App) done(id string, inSet bool) bool {
	if v, ok := a.S.Fixed[id]; ok {
		return v
	}
	if !a.alloc[id] {
		return false
	}
	return a.plain[id] != inSet || !contains(a.S.Build.moved(a.stageIndex()), id)
}

// reachable says whether a point touches one you hold, or the start of the tree.
func (a *App) reachable(id string) bool {
	for _, n := range passives[id].Adj {
		if a.has(n) || len(passives[n].Start) > 0 {
			return true
		}
	}
	return false
}

// next lists the points still to take, looking ahead to the next stage once this one is done.
func (a *App) next(pick func(Stage) []string, limit int) (out []string) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	for ; i < len(a.S.Build.Stages); i++ {
		for _, id := range pick(a.S.Build.Stages[i]) {
			if !a.done(id, false) && !contains(out, id) {
				if out = append(out, id); len(out) >= limit {
					return
				}
			}
		}
		if len(out) > 0 {
			return
		}
	}
	return
}

// nextHere returns the first point of a weapon set that you can take now.
func (a *App) nextHere(ids []string) []string {
	for _, id := range ids {
		if !a.done(id, true) && a.reachable(id) {
			return []string{id}
		}
	}
	return nil
}

// nextAscend looks ahead from act 2 on, because the first trial comes before most guides show its points.
func (a *App) nextAscend() []string {
	i := a.stageIndex()
	if a.act < 2 && !a.endgame && a.S.Stage < 0 {
		return nil
	}
	for ; i < len(a.S.Build.Stages); i++ {
		for _, id := range a.S.Build.Stages[i].Ascend {
			if !a.has(id) {
				return []string{id}
			}
		}
	}
	return nil
}

func (a *App) toward(id string) string {
	i := a.stageIndex()
	if k := passives[id].Kind; k == "notable" || k == "keystone" || i < 0 {
		return ""
	}
	for _, s := range a.S.Build.Stages[i:] {
		for _, l := range [][]string{s.Main, s.Set1, s.Set2, s.Ascend} {
			found := false
			for _, x := range l {
				found = found || x == id
				if k := passives[x].Kind; found && (k == "notable" || k == "keystone") {
					n, _ := passiveFor(x, a.S.Build.Class, a.S.Build.Ascendancy)
					return n
				}
			}
		}
	}
	return ""
}

func mainPts(s Stage) []string { return s.Main }

// refunds lists points you hold that neither this stage nor any later one uses.
func (a *App) refunds() (out []string) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	keep := map[string]bool{}
	for _, s := range a.S.Build.Stages[i:] {
		for _, l := range [][]string{s.Main, s.Set1, s.Set2, s.Ascend} {
			for _, id := range l {
				keep[id] = true
			}
		}
	}
	held := map[string]bool{}
	for id := range a.alloc {
		held[id] = true
	}
	for id := range a.S.Fixed {
		held[id] = true
	}
	for id := range held {
		if a.has(id) && !keep[id] && len(passives[id].Start) == 0 {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return
}

// moved lists points that stage i wants in a weapon set and an earlier stage took normally, or the other way round.
func (b *Build) moved(i int) (out []string) {
	if i < 0 {
		return
	}
	now := b.Stages[i]
	sets := func(s Stage) []string { return append(append([]string{}, s.Set1...), s.Set2...) }
	for _, s := range b.Stages[:i] {
		for _, id := range sets(now) {
			if contains(s.Main, id) && !contains(now.Main, id) && !contains(out, id) {
				out = append(out, id)
			}
		}
		for _, id := range sets(s) {
			if contains(now.Main, id) && !contains(s.Main, id) && !contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return
}

// toMove lists the moved points you hold and haven't retaken yet.
func (a *App) toMove() (out []string) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	for _, id := range a.S.Build.moved(i) {
		if a.has(id) && !a.done(id, !contains(a.S.Build.Stages[i].Main, id)) {
			out = append(out, id)
		}
	}
	return
}

func (a *App) describe(id string) string {
	n, st := passiveFor(id, a.S.Build.Class, a.S.Build.Ascendancy)
	if isAttr(id) {
		n, st = a.attrText(a.attrPlan(), id)
	}
	if t := a.toward(id); t != "" {
		n += ", toward " + t
	}
	if len(st) > 0 {
		n += ": " + strings.Join(st, ", ")
	}
	return n
}

func (a *App) onLevel(n int) {
	text := "Open the plan to see what comes next."
	if ids := a.next(mainPts, 1); len(ids) > 0 {
		text = "Next point: " + a.describe(ids[0])
	}
	var others []Alert
	for _, x := range a.alerts { // only the latest level matters
		if x.Kind != "point" {
			others = append(others, x)
		}
	}
	a.alerts = others
	a.alert("point", fmt.Sprintf("Level %d", n), text, true)
	if f := flaskFor(n); f != "" {
		a.alert("equip", "Bigger flasks unlocked", "You can now use "+f+" Life and Mana Flasks. Look for them in town.", false)
	}
	a.onGemLevel(n)
	var keep []Item
	for _, it := range a.S.Waiting {
		if it.Level <= n {
			a.alert("equip", "You can equip "+it.Name, "You reached level "+strconv.Itoa(it.Level)+".", true)
		} else {
			keep = append(keep, it)
		}
	}
	a.S.Waiting = keep
}

func (a *App) onPassive(id, name string) {
	if a.S.Build == nil {
		return
	}
	for _, s := range a.S.Build.Stages {
		for _, l := range [][]string{s.Main, s.Set1, s.Set2, s.Ascend} {
			if contains(l, id) {
				return
			}
		}
	}
	text := "Refund it if you took it by mistake."
	if ids := a.next(mainPts, 1); len(ids) > 0 {
		text += " The plan's next point is " + a.describe(ids[0])
	}
	a.alert("warn", name+" isn't in your build", text, true)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// onStage announces a new stage of the guide.
func (a *App) onStage(before int) {
	i := a.stageIndex()
	if i <= before || a.S.Stage >= 0 {
		return
	}
	b := a.S.Build
	text := stageChange(b.Stages[before], b.Stages[i])
	if n := len(a.toMove()); n > 0 {
		text += " Refund " + plural(n, "point", "points") + " and retake them where the Points tab shows."
	}
	if n := len(a.refunds()); n > 0 {
		text += " Refund " + plural(n, "point", "points") + " that the guide drops."
	}
	if a.endgame && i+1 < len(b.Stages) && b.Stages[i+1].Level == 0 {
		text += " When your gear is ready, pick " + b.Stages[i+1].Title + " at the top of the window."
	}
	a.alert("stage", "New stage: "+b.Stages[i].Title, text, true)
}

// onGain ticks a permanent reward when the game logs it. The log gives only the text, so the area tells which one it was.
// Each is ticked once: if you untick it, it stays that way.
func (a *App) onGain(text string, live bool) {
	q, unsure := a.rewardFor(text)
	if q == nil {
		if unsure && live {
			a.alert("info", "Reward: "+text, "I can't tell which one this was. Tick it under Permanent rewards in the Journal.", false)
		}
		return
	}
	key := q.key()
	if a.S.Visited["log|"+key] {
		return
	}
	for _, p := range q.Pick {
		if strings.Contains(plainReward(p), plainReward(text)) {
			a.choose(key, p)
		}
	}
	a.S.Visited[key], a.S.Visited["log|"+key], a.gained[key] = true, true, true
	if live {
		a.alert("info", "Reward ticked: "+text, q.Name+", "+q.Area, false)
	}
}

func plainReward(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "two ", "2 ")
}

// rewardFor finds the reward behind a text such as "+30 to Spirit". When more than one fits, unsure is true.
func (a *App) rewardFor(text string) (found *Quest, unsure bool) {
	if a.S.Build == nil {
		return nil, false
	}
	text = plainReward(text)
	ar := areas[a.area]
	act := fmt.Sprintf("Act %d", ar.Act)
	been := func(q Quest) bool { return q.Area == ar.Name || a.S.Visited[a.S.Hero+"|"+q.Area] }
	known := false
	var fit, near, pick []Quest
	for _, q := range a.quests() {
		done, own := a.S.Visited[q.key()], plainReward(q.Reward+" / "+strings.Join(q.Pick, " / "))
		if strings.Contains(own, text) {
			known = true
			if q.Area == ar.Name && q.Act == act {
				if done { // a second line for the same reward, or you ticked it yourself
					return nil, false
				}
				return &q, false
			}
			if !done && been(q) {
				if fit = append(fit, q); q.Act == act {
					near = append(near, q)
				}
			}
		} else if !done && been(q) && len(q.Pick) > 0 {
			pick = append(pick, q)
		}
	}
	switch {
	case len(near) == 1:
		return &near[0], false
	case len(fit) == 1:
		return &fit[0], false
	case !known && len(pick) == 1 && strings.Contains(text, "% "): // you chose one of several, so the text can be any of them
		return &pick[0], false
	}
	return nil, len(fit) > 1
}

// questsHere lists the permanent rewards in the area you're in.
func (a *App) questsHere() (out []Quest) {
	ar, ok := areas[a.area]
	if !ok || a.S.Build == nil {
		return
	}
	for _, q := range a.quests() {
		if q.Area == ar.Name && q.Act == fmt.Sprintf("Act %d", ar.Act) && !a.S.Visited[q.key()] {
			out = append(out, q)
		}
	}
	return
}

func (q Quest) key() string { return "done|" + q.Act + "|" + q.Area + "|" + q.Name }

// onArea raises one alert for everything the guide says about a new area.
func (a *App) onArea(ar Area) {
	b := a.S.Build
	if b == nil || ar.Map {
		return
	}
	leg := a.legFor(a.area)
	key := a.S.Hero + "|" + ar.Name
	if a.S.Visited[key] {
		return
	}
	a.firstVisit()
	var lines []string
	for _, q := range a.questsHere() {
		lines = append(lines, q.Name+" gives "+q.Reward+".")
	}
	reward := len(lines) > 0
	if leg != nil && len(leg.Do) > 0 {
		lines = append([]string{strings.Join(leg.Do, ". ") + "."}, lines...)
	}
	if way := guides[canon(a.area)].Way; way != "" {
		lines = append(lines, way)
	}
	seen := map[string]bool{}
	for _, n := range b.Notes {
		if strings.Contains(strings.ToLower(n.Text), strings.ToLower(ar.Name)) && len(ar.Name) > 4 && !seen[n.Text] && len(seen) < 2 {
			seen[n.Text] = true
			lines = append(lines, n.Text)
		}
	}
	if len(lines) > 0 {
		title := ar.Name
		if reward {
			title = ar.Name + ": don't miss the reward"
		}
		a.alert("area", title, strings.Join(lines, " "), reward)
	}
}

func stageChange(from, to Stage) string {
	names := func(s Stage) (o []string) {
		for _, g := range s.Gems {
			o = append(o, g.Name)
		}
		return
	}
	var add, drop []string
	old, now := names(from), names(to)
	for _, n := range now {
		if !contains(old, n) {
			add = append(add, n)
		}
	}
	for _, n := range old {
		if !contains(now, n) {
			drop = append(drop, n)
		}
	}
	var out []string
	if len(add) > 0 {
		out = append(out, "Add "+strings.Join(add, ", ")+".")
	}
	if len(drop) > 0 {
		out = append(out, "Drop "+strings.Join(drop, ", ")+".")
	}
	return strings.Join(append(out, "Check the Gems and Gear tabs for supports and target stats."), " ")
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
