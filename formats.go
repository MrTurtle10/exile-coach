package main

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This file reads builds from other places than Mobalytics: .build files for the game's own Build Planner, and
// Path of Building codes. Both often hold one finished build, and neither says in which order to take the passives.

// readBuild finds out what the player gave: a saved guide page, a build file or a Path of Building code.
func readBuild(raw []byte, link string) (*Build, error) {
	text := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	switch {
	case text == "":
		return nil, errors.New("paste a link or a code first")
	case strings.HasPrefix(text, "{"):
		if b, err := parseBuildFile([]byte(text)); err == nil {
			return b, nil
		}
		return parsePlanner([]byte(text))
	case strings.Contains(text[:min(len(text), 200)], "<PathOfBuilding"):
		return parsePoB([]byte(text))
	case strings.HasPrefix(text, "<"):
		return parseGuide(raw, link)
	}
	return parseCode(text)
}

// ---------------------------------------------------------------- links

// codeSites are the sites that hand out Path of Building codes. The addresses are the ones Path of Building 2 uses itself.
var codeSites = []struct {
	link *regexp.Regexp
	raw  string
}{
	{regexp.MustCompile(`^pobb\.in/(?:pob/)?([\w-]+)(?:/raw)?/?$`), "https://pobb.in/pob/"},
	{regexp.MustCompile(`^poe\.ninja/poe2/pob/(?:raw/)?([\w-]+)/?$`), "https://poe.ninja/poe2/pob/raw/"},
	{regexp.MustCompile(`^maxroll\.gg/poe2/pob/([\w-]+)/?$`), "https://maxroll.gg/poe2/api/pob/"},
}

var looksLikeLink = regexp.MustCompile(`(?i)^(?:https?://|www\.)|^[\w-]+(?:\.[\w-]+)*\.(?:gg|in|ninja|com|tw|codes|net|org|co)(?:/|$)`)

// codeLink returns where a site keeps the code behind a link, or nothing when it isn't a link to a code.
func codeLink(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	place := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") + u.Path
	for _, s := range codeSites {
		if m := s.link.FindStringSubmatch(place); m != nil {
			return s.raw + m[1]
		}
	}
	return ""
}

// fetch gets what is behind a link: a Mobalytics page, or a code. It also returns the link in its plain form.
func fetch(link string) ([]byte, string, error) {
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil {
		return nil, "", errors.New("I can't read that link")
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "mobalytics.gg" {
		return fetchGuide(link)
	}
	raw := codeLink(link)
	if raw == "" {
		switch host {
		case "maxroll.gg", "poe.ninja":
			return nil, "", errors.New("I can't read that page. Look on it for a button that copies the Path of Building code or saves a Build Planner file, and use that here")
		}
		return nil, "", errors.New("I don't know that site. Look on it for a Path of Building code or a .build file, and use that here")
	}
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		return nil, "", errors.New("I can't read that link")
	}
	req.Header.Set("User-Agent", "ExileCoach/"+version)
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || strings.TrimPrefix(r.URL.Hostname(), "www.") != host {
			return errors.New("the site redirected somewhere unexpected")
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, link, fmt.Errorf("couldn't reach %s: %w", host, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, link, fmt.Errorf("%s didn't give me the code. Open the link in your browser, copy the code there and paste it here", host)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return b, link, err
}

// ---------------------------------------------------------------- shared

// onlyLevel is what Path of Building writes at each gem of a file. The app has its own advice about gem levels.
var onlyLevel = regexp.MustCompile(`^Level \d+$`)

var styleTag = regexp.MustCompile(`<[^<>{}]*>\{`)

// plainLines takes the colours and other styles out of a text.
func plainLines(text string) (out []string) {
	text = strings.NewReplacer("{", "", "}", "", "\r", "").Replace(styleTag.ReplaceAllString(text, ""))
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return
}

// lastPart is the end of a game id. Some tools write "Metadata/Items/Gem/" and others "Metadata/Items/Gems/".
func lastPart(id string) string { return id[strings.LastIndex(id, "/")+1:] }

// gemByID turns the game's id into a gem's name.
func gemByID(id string) string { return gemsByID[strings.ToLower(lastPart(id))] }

// gemWanted leaves out skills that nobody has to get, such as the strike that every mace has. Path of Building lists them too.
// With supports in it, it is part of the build after all.
func gemWanted(name string, supports int) bool {
	g, ok := gemKinds[name]
	return ok && g.Kind != "support" && (g.Kind != "skill" || g.Tier > 0 || supports > 0)
}

func ascendByID(id string) string {
	for name, x := range ascendID {
		if strings.EqualFold(x, id) {
			return name
		}
	}
	return ""
}

// kindSlugs turns the data's kind of item into the name that guides use.
var kindSlugs = func() map[string]string {
	m := map[string]string{"Focus": "focus", "Staff": "staff", "Quarterstaff": "warstaff", "Charm": "utilityflask", "Flask": "lifeflask", "Targe": "shield", "Crest Shield": "shield", "Tower Shield": "shield"}
	for class, slug := range itemClasses {
		if one := strings.TrimSuffix(class, "s"); m[one] == "" {
			m[one] = slug
		}
		m[class] = slug // Gloves and Boots stay the way they are
	}
	return m
}()

// slotClass is the kind of item a slot takes. It stays empty for weapons.
func slotClass(slot string) string {
	switch {
	case strings.HasSuffix(slot, "ring"):
		return "ring"
	case strings.HasPrefix(slot, "Charm"):
		return "utilityflask"
	}
	return map[string]string{"Helmet": "helmet", "Body armour": "body-armour", "Gloves": "gloves", "Boots": "boots", "Belt": "belt", "Amulet": "amulet", "Life flask": "lifeflask", "Mana flask": "manaflask"}[slot]
}

// isStat says whether a line of an item's text is a stat, not a property or a flavour text.
func isStat(line string) bool {
	return !property.MatchString(line) && !potion.MatchString(line) && !weaponHit.MatchString(line) &&
		(number.MatchString(line) || noNumber.MatchString(line) || keystone(line) != nil)
}

// gaps counts the passives in this order that touch no earlier one, nor the start of the tree.
func gaps(ids, base []string) (n int) {
	have := map[string]bool{}
	for _, b := range base {
		have[b] = true
	}
	for _, id := range ids {
		if !slices.ContainsFunc(passives[id].Adj, func(n string) bool { return have[n] || len(passives[n].Start) > 0 }) {
			n++
		}
		have[id] = true
	}
	return
}

// treeOrder puts passives in a sensible order when nobody says one: always walk to the nearest notable or
// keystone next, and take what leads nowhere at the end. What is in base is taken already.
func treeOrder(ids, base []string) []string {
	left, have, out := map[string]bool{}, map[string]bool{}, []string{}
	for _, b := range base {
		have[b] = true
	}
	for _, id := range ids {
		left[id] = true
	}
	ids = slices.Clone(ids)
	sort.Strings(ids) // the same build always gets the same order
	for len(left) > 0 {
		from, queue := map[string]string{}, []string{}
		for _, id := range ids { // the points you could take right now
			if left[id] && slices.ContainsFunc(passives[id].Adj, func(n string) bool { return have[n] || len(passives[n].Start) > 0 }) {
				from[id], queue = "", append(queue, id)
			}
		}
		if len(queue) == 0 {
			break
		}
		goal := ""
		for i := 0; i < len(queue) && goal == ""; i++ {
			id := queue[i]
			if k := passives[id].Kind; k == "notable" || k == "keystone" {
				goal = id
				break
			}
			for _, n := range passives[id].Adj {
				if _, seen := from[n]; left[n] && !seen {
					from[n], queue = id, append(queue, n)
				}
			}
		}
		if goal == "" {
			goal = queue[0]
			for from[goal] != "" {
				goal = from[goal]
			}
		}
		path := []string{}
		for id := goal; id != ""; id = from[id] {
			path = append(path, id)
		}
		slices.Reverse(path)
		for _, id := range path {
			delete(left, id)
			have[id] = true
		}
		out = append(out, path...)
	}
	for _, id := range ids { // these touch nothing, such as a point that a jewel gives
		if left[id] {
			out = append(out, id)
			delete(left, id)
		}
	}
	return out
}

// orderStages gives each stage's passives an order that goes on from the stage before.
func (b *Build) orderStages() {
	var last Stage
	for i := range b.Stages {
		s := &b.Stages[i]
		sorted := func(ids, before, base []string, bridge ...string) []string {
			ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return passives[id].LogID == "" || len(passives[id].Start) > 0 })
			var kept, fresh []string
			for _, id := range before {
				if slices.Contains(ids, id) {
					kept = append(kept, id)
				}
			}
			for _, id := range ids {
				if !slices.Contains(kept, id) && !slices.Contains(fresh, id) {
					fresh = append(fresh, id)
				}
			}
			// An author's order can have a few gaps, such as a point that a jewel gives. A file without an order is full of them.
			ordered := func(l, base []string) bool { return gaps(l, slices.Concat(base, bridge))*4 <= len(l) }
			if !ordered(kept, base) {
				kept, fresh = nil, append(kept, fresh...)
			}
			before = append(slices.Clone(base), kept...)
			if !ordered(fresh, before) {
				fresh, b.Guessed = treeOrder(fresh, before), true
			}
			return append(kept, fresh...)
		}
		s.Main = sorted(s.Main, last.Main, nil, slices.Concat(s.Set1, s.Set2)...)
		s.Set1 = sorted(s.Set1, last.Set1, s.Main)
		s.Set2 = sorted(s.Set2, last.Set2, s.Main)
		s.Ascend = sorted(s.Ascend, last.Ascend, nil)
		last = *s
	}
}

// addPoint puts a passive where it belongs.
func (s *Stage) addPoint(id string, set int) {
	switch {
	case passives[id].Ascend != "":
		s.Ascend = append(s.Ascend, id)
	case set == 1:
		s.Set1 = append(s.Set1, id)
	case set == 2:
		s.Set2 = append(s.Set2, id)
	default:
		s.Main = append(s.Main, id)
	}
}

// complete fills in what the build doesn't say, and refuses one that holds nothing the app can follow.
func (b *Build) complete() (*Build, error) {
	b.Stages = slices.DeleteFunc(b.Stages, func(s Stage) bool {
		return len(s.Main)+len(s.Set1)+len(s.Set2)+len(s.Ascend)+len(s.Gems)+len(s.Gear) == 0
	})
	if len(b.Stages) == 0 {
		return nil, errors.New("there are no passives, gems or gear for Path of Exile 2 in this build")
	}
	b.orderStages()
	if b.Class == "" && b.Ascendancy != "" {
		b.Class = classOf(b.Ascendancy)
	}
	if b.Name == "" {
		last, skill := b.Stages[len(b.Stages)-1], ""
		if len(last.Gems) > 0 {
			skill = last.Gems[0].Name
		}
		who := b.Ascendancy
		if who == "" {
			who = b.Class
		}
		if b.Name = strings.TrimSpace(skill + " " + who); b.Name == "" {
			b.Name = "My build"
		}
	}
	b.Finished = !slices.ContainsFunc(b.Stages, func(s Stage) bool { return s.Act > 0 || s.Level > 0 })
	b.Aliases = map[string]string{}
	return b, nil
}

// ---------------------------------------------------------------- the game's Build Planner

// loose is an entry of a .build file. An entry can also be only its id.
type loose struct {
	ID       string  `json:"id"`
	Levels   []int   `json:"level_interval"`
	Set      int     `json:"weapon_set"`
	Text     string  `json:"additional_text"`
	Supports []loose `json:"support_skills"`
	Slot     string  `json:"inventory_id"`
	X        int     `json:"slot_x"`
	Unique   string  `json:"unique_name"`
}

func (l *loose) UnmarshalJSON(b []byte) error {
	if json.Unmarshal(b, &l.ID) == nil {
		return nil
	}
	type plain loose
	var p plain
	err := json.Unmarshal(b, &p)
	var field *json.UnmarshalTypeError
	if errors.As(err, &field) { // one odd value doesn't spoil the rest
		err = nil
	}
	*l = loose(p)
	return err
}

func (l loose) from() int {
	if len(l.Levels) > 0 {
		return max(1, l.Levels[0])
	}
	return 1
}

func (l loose) to() int {
	if len(l.Levels) > 1 && l.Levels[1] >= l.from() {
		return min(topLevel, l.Levels[1])
	}
	return topLevel
}

const mostStages = 12

// parsePlanner reads a .build file.
func parsePlanner(raw []byte) (*Build, error) {
	var f struct {
		Name, Author, Link, Description, Ascendancy string
		Passives, Skills                            []loose
		Slots                                       []loose `json:"inventory_slots"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("this file isn't a build I can read")
	}
	b := &Build{Name: strings.Join(plainLines(f.Name), " "), Ascendancy: ascendByID(f.Ascendancy)}
	if u, err := url.Parse(f.Link); err == nil && u.Scheme == "https" {
		b.URL = f.Link
	}
	if b.Ascendancy == "" { // it still names the class, as in "Witch3"
		if id := strings.TrimRight(f.Ascendancy, "0123456789ab"); id != "" && slices.ContainsFunc(classNames(), func(c string) bool { return c == id }) {
			b.Class = id
		}
	}
	for _, l := range plainLines(f.Description) {
		b.Notes = append(b.Notes, Note{"", "Overview", "", l})
	}

	// A new stage starts where something else is wanted. Passives that only come later need none: the order says it.
	starts := map[int]bool{1: true}
	mark := func(l loose, later bool) {
		if later {
			starts[l.from()] = true
		}
		if l.to() < topLevel {
			starts[l.to()+1] = true
		}
	}
	for _, p := range f.Passives {
		mark(p, false)
	}
	for _, s := range slices.Concat(f.Skills, f.Slots) {
		mark(s, true)
		for _, x := range s.Supports {
			mark(x, true)
		}
	}
	cuts := make([]int, 0, len(starts))
	for l := range starts {
		cuts = append(cuts, l)
	}
	sort.Ints(cuts)
	for len(cuts) > mostStages { // join the two that are closest together
		near := 2
		for i := 2; i < len(cuts); i++ {
			if cuts[i]-cuts[i-1] < cuts[near]-cuts[near-1] {
				near = i
			}
		}
		cuts = slices.Delete(cuts, near-1, near)
	}
	points := slices.Clone(f.Passives)
	sort.SliceStable(points, func(i, j int) bool { return points[i].from() < points[j].from() })
	for i, from := range cuts {
		to := topLevel
		if i+1 < len(cuts) {
			to = cuts[i+1] - 1
		}
		s := Stage{ID: strconv.Itoa(from), Title: "Whole build"}
		if len(cuts) > 1 {
			s.Title, s.Level = fmt.Sprintf("Level %d-%d", from, to), from
		}
		now := func(l loose) bool { return l.from() <= to && l.to() >= to }
		for _, p := range points {
			if id := byLogID[p.ID]; id != "" && now(p) {
				s.addPoint(id, p.Set)
			}
		}
		for _, k := range f.Skills {
			name := gemByID(k.ID)
			if !gemWanted(name, len(k.Supports)) || !now(k) {
				continue
			}
			g := Gem{Name: name}
			for _, x := range k.Supports {
				if n := gemByID(x.ID); n != "" && now(x) {
					g.Supports = append(g.Supports, n)
				}
			}
			s.Gems = append(s.Gems, g)
		}
		for _, x := range f.Slots {
			if now(x) {
				s.addPlannerGear(x)
			}
		}
		sortGear(s.Gear)
		b.Stages = append(b.Stages, s)
	}
	for _, k := range f.Skills {
		for _, l := range plainLines(k.Text) {
			if name := gemByID(k.ID); name != "" && !onlyLevel.MatchString(l) {
				b.Notes = append(b.Notes, Note{"", "Gems", name, l})
			}
		}
	}
	return b.complete()
}

func classNames() (out []string) {
	for name := range ascendID {
		if c := classOf(name); !contains(out, c) {
			out = append(out, c)
		}
	}
	return
}

func sortGear(l []Gear) {
	sort.SliceStable(l, func(i, j int) bool { return slices.Index(slotOrder, l[i].Slot) < slices.Index(slotOrder, l[j].Slot) })
}

// addPlannerGear reads the text of a slot. Authors write it by hand, so take the lines that are stats.
func (s *Stage) addPlannerGear(x loose) {
	slot := ""
	for name, p := range plannerSlots {
		if p.ID == x.Slot && p.X == x.X {
			slot = name
		}
	}
	lines := plainLines(x.Text)
	if slot == "" || len(lines) == 0 && x.Unique == "" {
		return
	}
	g := Gear{Slot: slot, Class: slotClass(slot), Name: x.Unique, Unique: x.Unique != ""}
	base := ""
	for _, l := range lines {
		if n := findBase(l); n != "" && base == "" && !isStat(l) {
			base = n
		} else if isStat(l) {
			g.Mods = append(g.Mods, strings.TrimSpace(strings.TrimLeft(l, "-•*>· ")))
		}
	}
	if g.Class == "" {
		g.Class = kindSlugs[bases[base].Kind]
	}
	if g.Class == "" {
		g.Class = weaponNamed(strings.Join(lines, "\n"))
	}
	if g.Name == "" {
		g.Name = base
	}
	if g.Name == "" && len(lines) > 0 && !isStat(lines[0]) && len([]rune(lines[0])) < 40 {
		g.Name = lines[0]
	}
	if g.Class != "" {
		s.Gear = append(s.Gear, g)
	}
}

// weaponNamed finds the kind of weapon in a text such as "Any wand with spell damage".
func weaponNamed(text string) string {
	best, at := "", len(text)
	for kind, slug := range kindSlugs {
		if slices.Contains([]string{"Charm", "Flask", "Ring", "Belt", "Amulet", "Helmet", "Gloves", "Boots", "Glove", "Boot", "Body Armour", "Trap"}, kind) {
			continue
		}
		m := regexp.MustCompile(`(?i)\b` + strings.ReplaceAll(regexp.QuoteMeta(kind), " ", `[ -](?:handed )?`) + `s?\b`).FindStringIndex(text)
		if m != nil && (m[0] < at || m[0] == at && len(slug) > len(best)) {
			best, at = slug, m[0]
		}
	}
	return best
}

// ---------------------------------------------------------------- Path of Building

// treeVersion is Path of Building's name for the passive tree in data/. It changes when the data is rebuilt.
const treeVersion = "1_0"

type pobSet struct {
	ID    string `xml:"id,attr"`
	Title string `xml:"title,attr"`
}

type pobSkill struct {
	Enabled string `xml:"enabled,attr"`
	Source  string `xml:"source,attr"`
	Removed string `xml:"removed,attr"`
	Set1    string `xml:"set1,attr"`
	Set2    string `xml:"set2,attr"`
	Gems    []struct {
		Name    string `xml:"nameSpec,attr"`
		ID      string `xml:"gemId,attr"`
		Enabled string `xml:"enabled,attr"`
		Note    string `xml:"note,attr"`
	} `xml:"Gem"`
}

type pobItem struct {
	ID      string `xml:"id,attr"`
	Variant string `xml:"variant,attr"`
	Text    string `xml:",chardata"`
}

type pobSpec struct {
	Title  string  `xml:"title,attr"`
	Ascend string  `xml:"ascendancyInternalId,attr"`
	Nodes  string  `xml:"nodes,attr"`
	Tree   string  `xml:"treeVersion,attr"`
	Set1   pobList `xml:"WeaponSet1"`
	Set2   pobList `xml:"WeaponSet2"`
	Attr   struct {
		Str string `xml:"strNodes,attr"`
		Dex string `xml:"dexNodes,attr"`
		Int string `xml:"intNodes,attr"`
	} `xml:"Overrides>AttributeOverride"`
}

type pobList struct {
	Nodes string `xml:"nodes,attr"`
}

type pobSkills struct {
	pobSet
	Skills []pobSkill `xml:"Skill"`
}

type pobItems struct {
	pobSet
	Slots []struct {
		Name string `xml:"name,attr"`
		Item string `xml:"itemId,attr"`
	} `xml:"Slot"`
}

type pobFile struct {
	XMLName xml.Name
	Build   struct {
		Class  string `xml:"className,attr"`
		Ascend string `xml:"ascendClassName,attr"`
	}
	Tree struct {
		Active int       `xml:"activeSpec,attr"`
		Specs  []pobSpec `xml:"Spec"`
	}
	Skills struct {
		Active string      `xml:"activeSkillSet,attr"`
		Sets   []pobSkills `xml:"SkillSet"`
	}
	Items struct {
		Active string     `xml:"activeItemSet,attr"`
		Items  []pobItem  `xml:"Item"`
		Sets   []pobItems `xml:"ItemSet"`
	}
	Notes string
}

// parseCode unpacks a Path of Building code: base64 that is safe in links, around zlib, around XML.
func parseCode(text string) (*Build, error) {
	text = strings.NewReplacer("-", "+", "_", "/").Replace(strings.Join(strings.Fields(text), ""))
	bad := errors.New("that isn't a link or a Path of Building code I can read. Copy the whole code, then paste it again")
	if len(text) < 100 {
		return nil, bad
	}
	packed, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(text, "="))
	if err != nil {
		return nil, bad
	}
	z, err := zlib.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, bad
	}
	const most = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(z, most+1))
	if err != nil || len(raw) > most {
		return nil, bad
	}
	return parsePoB(raw)
}

var (
	pobColour = regexp.MustCompile(`\^(?:x[0-9A-Fa-f]{6}|\d)`)
	pobLink   = regexp.MustCompile(`\{([\w,]+)\}`)
)

func parsePoB(raw []byte) (*Build, error) {
	var f pobFile
	if err := xml.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("I couldn't read this Path of Building code. Copy the whole code, then paste it again")
	}
	if f.XMLName.Local != "PathOfBuilding2" {
		return nil, errors.New("this code is for the first Path of Exile. I need one for Path of Exile 2")
	}
	b := &Build{Class: f.Build.Class, Ascendancy: f.Build.Ascend}
	if ascendID[b.Ascendancy] == "" {
		b.Ascendancy = ""
	}
	for _, l := range strings.Split(f.Notes, "\n") {
		if l = strings.TrimSpace(pobColour.ReplaceAllString(l, "")); l != "" {
			b.Notes = append(b.Notes, Note{"", "Notes", "", l})
		}
	}
	items := map[string]pobItem{}
	for _, it := range f.Items.Items {
		items[it.ID] = it
	}
	skillSets, itemSets := make([]pobSet, len(f.Skills.Sets)), make([]pobSet, len(f.Items.Sets))
	for i, s := range f.Skills.Sets {
		skillSets[i] = s.pobSet
	}
	for i, s := range f.Items.Sets {
		itemSets[i] = s.pobSet
	}
	for i, spec := range f.Tree.Specs {
		title := strings.TrimSpace(pobColour.ReplaceAllString(pobLink.ReplaceAllString(spec.Title, ""), ""))
		if title == "" {
			title = map[bool]string{true: "Whole build", false: fmt.Sprintf("Part %d", i+1)}[len(f.Tree.Specs) == 1]
		}
		s := parseStage(b, nil, title)
		s.ID = strconv.Itoa(i + 1)
		b.Old = b.Old || spec.Tree != "" && spec.Tree < treeVersion
		inSet := map[string]int{}
		for set, l := range []string{spec.Set1.Nodes, spec.Set2.Nodes} {
			for _, id := range strings.Split(l, ",") {
				inSet[id] = set + 1
			}
		}
		for _, id := range strings.Split(spec.Nodes, ",") {
			if passives[id].LogID != "" {
				s.addPoint(id, inSet[id])
			}
		}
		for k, l := range []string{spec.Attr.Str, spec.Attr.Dex, spec.Attr.Int} {
			for _, id := range strings.Split(l, ",") {
				s.pick(strings.TrimSpace(id), attrNames[k])
			}
		}
		if n := partOf(skillSets, spec.Title, i, len(f.Tree.Specs), f.Skills.Active); n >= 0 {
			for _, k := range f.Skills.Sets[n].Skills {
				s.addPoBSkill(b, k)
			}
		}
		if n := partOf(itemSets, spec.Title, i, len(f.Tree.Specs), f.Items.Active); n >= 0 {
			for _, x := range f.Items.Sets[n].Slots {
				if slot := pobSlots[x.Name]; slot != "" {
					if g, ok := items[x.Item].gear(slot); ok {
						s.Gear = append(s.Gear, g)
					}
				}
			}
			sortGear(s.Gear)
		}
		b.Stages = append(b.Stages, s)
	}
	b.sortStages()
	return b.complete()
}

// partOf finds the skill or item set that belongs to a tree. Path of Building links them by an id in braces or by
// the same title. Otherwise sets in equal number go together one by one, and else the open one counts for all.
func partOf(sets []pobSet, tree string, i, trees int, active string) int {
	if m := pobLink.FindStringSubmatch(tree); m != nil {
		for _, id := range strings.Split(m[1], ",") {
			for n, s := range sets {
				if x := pobLink.FindStringSubmatch(s.Title); x != nil && slices.Contains(strings.Split(x[1], ","), id) {
					return n
				}
			}
		}
	}
	plain := func(s string) string {
		return strings.ToLower(strings.Join(strings.Fields(pobColour.ReplaceAllString(pobLink.ReplaceAllString(s, ""), "")), " "))
	}
	if t := plain(tree); t != "" {
		if n := slices.IndexFunc(sets, func(s pobSet) bool { return plain(s.Title) == t }); n >= 0 {
			return n
		}
	}
	if len(sets) == trees && trees > 1 {
		return i
	}
	if n := slices.IndexFunc(sets, func(s pobSet) bool { return s.ID == active }); n >= 0 {
		return n
	}
	return len(sets) - 1
}

// sortStages puts parts that name an act or a level first, in that order. The rest keeps the author's order behind them.
func (b *Build) sortStages() {
	rank := func(s Stage) int {
		if s.Act == 0 && s.Level == 0 {
			return math.MaxInt
		}
		return startLevel(s)
	}
	sort.SliceStable(b.Stages, func(i, j int) bool { return rank(b.Stages[i]) < rank(b.Stages[j]) })
}

func (s *Stage) addPoBSkill(b *Build, k pobSkill) {
	if k.Enabled == "false" || k.Removed == "true" || k.Source != "" { // a source means that an item gives the skill
		return
	}
	g := Gem{}
	if k.Set1 != k.Set2 && (k.Set1 == "false" || k.Set2 == "false") {
		g.Set = map[bool]string{true: "set2", false: "set1"}[k.Set1 == "false"]
	}
	for _, x := range k.Gems {
		name := gemByID(x.ID)
		if _, ok := gemKinds[x.Name]; ok {
			name = x.Name
		}
		if name == "" || x.Enabled == "false" {
			continue
		}
		for _, l := range plainLines(pobColour.ReplaceAllString(x.Note, "")) {
			if n := (Note{s.Title, "Gems", name, l}); !slices.Contains(b.Notes, n) {
				b.Notes = append(b.Notes, n)
			}
		}
		if g.Name == "" && gemKinds[name].Kind != "support" {
			g.Name = name
		} else {
			g.Supports = append(g.Supports, name)
		}
	}
	if gemWanted(g.Name, len(g.Supports)) {
		s.Gems = append(s.Gems, g)
	}
}

var pobSlots = map[string]string{"Weapon 1": "Main hand, weapon set 1", "Weapon 2": "Off hand, weapon set 1", "Weapon 1 Swap": "Main hand, weapon set 2", "Weapon 2 Swap": "Off hand, weapon set 2",
	"Helmet": "Helmet", "Body Armour": "Body armour", "Gloves": "Gloves", "Boots": "Boots", "Belt": "Belt", "Amulet": "Amulet", "Ring 1": "Left ring", "Ring 2": "Right ring", "Ring 3": "Extra ring",
	"Flask 1": "Life flask", "Flask 2": "Mana flask", "Charm 1": "Charm 1", "Charm 2": "Charm 2", "Charm 3": "Charm 3"}

var (
	pobTag   = regexp.MustCompile(`^\{([^{}]*)\}`)
	pobRange = regexp.MustCompile(`\((-?[\d.]+)-(-?[\d.]+)\)`)
)

// gear reads Path of Building's own item text. In front of a stat it can have tags, such as {range:0.5}{variant:1,2}.
func (it pobItem) gear(slot string) (g Gear, ok bool) {
	lines := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(it.Text, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "Rarity: ") {
		return
	}
	rarity, name := strings.ToUpper(lines[0][8:]), lines[1]
	base := findBase(name)
	if (rarity == "RARE" || rarity == "UNIQUE") && len(lines) > 2 {
		base = findBase(lines[2])
	}
	variant := it.Variant
	for _, l := range lines {
		if v, found := strings.CutPrefix(l, "Selected Variant: "); found && variant == "" {
			variant = v
		}
	}
	var stats Item
	for _, l := range lines[2:] {
		roll, skip := 0.5, false
		for m := pobTag.FindStringSubmatch(l); m != nil; m = pobTag.FindStringSubmatch(l) {
			l = strings.TrimSpace(l[len(m[0]):])
			key, val, _ := strings.Cut(m[1], ":")
			switch key {
			case "range":
				if v, err := strconv.ParseFloat(val, 64); err == nil {
					roll = v
				}
			case "variant":
				skip = variant != "" && !slices.Contains(strings.Split(val, ","), variant)
			}
		}
		if skip || findBase(l) == l {
			continue
		}
		l = pobRange.ReplaceAllStringFunc(l, func(s string) string {
			m := pobRange.FindStringSubmatch(s)
			lo, _ := strconv.ParseFloat(m[1], 64)
			hi, _ := strconv.ParseFloat(m[2], 64)
			return strconv.FormatFloat(math.Round(lo+(hi-lo)*roll), 'f', -1, 64)
		})
		if l = cleanMarkup(l); pobHeader.MatchString(l) || !isStat(l) {
			continue
		}
		stats.addMod(l)
	}
	g = Gear{Slot: slot, Class: slotClass(slot), Name: base, Unique: rarity == "UNIQUE", Mods: stats.Mods}
	if g.Class == "" {
		g.Class = kindSlugs[bases[base].Kind]
	}
	if g.Unique || g.Name == "" {
		g.Name = name
	}
	return g, g.Class != ""
}

// pobHeader matches the lines about the item itself, such as "LevelReq: 65" and "Energy Shield: 120".
var pobHeader = regexp.MustCompile(`^[A-Z][A-Za-z ]*: ?|^(?:Corrupted|Mirrored|Sanctified|Twice Corrupted)$`)

// ---------------------------------------------------------------- the game's own folder

// plannerBuilds lists the .build files in the game's Build Planner folder and next to the app, except the app's own.
func plannerBuilds() (names, paths []string) {
	dirs := []string{appFolder()}
	if docs, err := documentsFolder(); err == nil {
		dirs = append(dirs, filepath.Join(docs, "My Games", "Path of Exile 2", "BuildPlanner"))
	}
	for _, d := range dirs {
		found, _ := filepath.Glob(filepath.Join(d, "*.build"))
		for _, f := range found {
			name := strings.TrimSuffix(filepath.Base(f), ".build")
			if !strings.HasPrefix(name, ownPlan) && !contains(names, name) && len(names) < 40 {
				names, paths = append(names, name), append(paths, f)
			}
		}
	}
	return
}

// openPlanned reads the .build file that the player picked from that list.
func openPlanned(name string) (*Build, error) {
	names, paths := plannerBuilds()
	i := slices.Index(names, name)
	if i < 0 {
		return nil, errors.New("that file is gone")
	}
	if st, err := os.Stat(paths[i]); err != nil || st.Size() > 8<<20 {
		return nil, errors.New("I can't read that file")
	}
	raw, err := os.ReadFile(paths[i])
	if err != nil {
		return nil, errors.New("I can't read that file")
	}
	b, err := parsePlanner(bytes.TrimPrefix(raw, []byte("\ufeff")))
	if err == nil && b.Name == "" {
		b.Name = name
	}
	return b, err
}
