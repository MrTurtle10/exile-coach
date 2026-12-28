package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Build is the app's own, compact copy of one guide.
type Build struct {
	Name, URL, Class, Ascendancy string
	Stages                       []Stage
	Notes                        []Note
	Quests                       []Quest
	Aliases                      map[string]string // game log passive id -> tree node id
	Finished                     bool              // it shows only the end, not how to get there
	Guessed                      bool              // it gives no order for the passives, so the app made one
	Old                          bool              // it was made for an older passive tree
}

// Stage is one tab of the guide, such as "ACT 1".
type Stage struct {
	ID, Title                string
	Act                      int // 0 when the title names no act
	Level                    int // the first level in a title such as "Level 20-45", when it names no act
	Main, Set1, Set2, Ascend []string
	Gems                     []Gem
	Gear                     []Gear
	Picks                    map[string]string `json:",omitempty"` // the attribute the guide wants on an attribute point, where it says
}

type Gem struct {
	Name     string
	Set      string // "set1" or "set2" when the guide ties the gem to a weapon set
	Supports []string
}

type Gear struct {
	Slot, Class, Name string
	Unique            bool
	Mods              []string
}

type Note struct{ Stage, Section, Heading, Text string }

type Quest struct {
	Act, Area, Name, Reward string
	How                     string   `json:",omitempty"` // how to get it
	Pick                    []string `json:",omitempty"` // when you choose one of these
	Guide                   string   `json:",omitempty"` // the one your guide takes
	Took                    string   `json:",omitempty"` // the one you took
}

type obj = map[string]any

func asObj(v any) obj { o, _ := v.(obj); return o }

func at(v any, path ...string) any {
	for _, p := range path {
		v = asObj(v)[p]
	}
	return v
}
func str(v any, path ...string) string { s, _ := at(v, path...).(string); return s }
func arr(v any, path ...string) []any  { a, _ := at(v, path...).([]any); return a }

const stateMarker = "window.__PRELOADED_STATE__="

// errNeedsBrowser means the site wants a person in a browser. The app respects that and asks the player to save the page.
var errNeedsBrowser = errors.New("Mobalytics only shows this guide to a normal browser")

var buildPath = regexp.MustCompile(`^/poe-2/(builds|profile/[^/]+/builds)/[^/]+/?$`)

// fetchGuide downloads one guide page. Only Mobalytics PoE2 build links are accepted.
func fetchGuide(link string) ([]byte, string, error) {
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || (u.Hostname() != "mobalytics.gg" && u.Hostname() != "www.mobalytics.gg") || !buildPath.MatchString(u.Path) {
		return nil, "", errors.New("that isn't a Path of Exile 2 build link from mobalytics.gg")
	}
	clean := "https://mobalytics.gg" + u.Path
	req, _ := http.NewRequest("GET", "https://mobalytics.gg"+u.EscapedPath(), nil)
	req.Header.Set("User-Agent", "ExileCoach/1.0")
	req.Header.Set("Accept", "text/html")
	client := &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if h := r.URL.Hostname(); len(via) > 5 || (h != "mobalytics.gg" && h != "www.mobalytics.gg") {
			return errors.New("the site redirected somewhere unexpected")
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, clean, fmt.Errorf("couldn't reach Mobalytics: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, clean, errNeedsBrowser
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 30<<20))
	return b, clean, err
}

// parseGuide reads the data block that every Mobalytics guide page carries.
func parseGuide(page []byte, link string) (*Build, error) {
	s := string(page)
	i := strings.Index(s, stateMarker)
	if i < 0 {
		return nil, errors.New("this page has no build data in it")
	}
	var root any
	if err := json.NewDecoder(strings.NewReader(s[i+len(stateMarker):])).Decode(&root); err != nil {
		return nil, fmt.Errorf("couldn't read the build data: %w", err)
	}
	doc := findDoc(root, 0)
	if doc == nil {
		return nil, errors.New("couldn't find a build in this page")
	}
	b := &Build{Name: str(doc, "data", "name"), URL: link, Aliases: map[string]string{}}
	for _, t := range arr(doc, "tags", "data") {
		switch str(t, "groupSlug") {
		case "class":
			if b.Class == "" {
				b.Class = str(t, "name")
			}
		case "ascendancy":
			if b.Ascendancy == "" {
				b.Ascendancy = str(t, "name")
			}
		}
	}
	widgets, order := map[string]obj{}, []string{}
	for _, w := range arr(doc, "content") {
		id := str(w, "id")
		widgets[id] = asObj(w)
		order = append(order, id)
	}
	titles, owner := map[string]string{}, map[string]string{}
	for _, id := range order {
		for _, v := range arr(widgets[id], "data", "childrenVariants") {
			t := str(v, "title")
			titles[str(v, "id")] = t
			for _, c := range arr(v, "childrenIds") {
				if cs, ok := c.(string); ok {
					owner[cs] = t
				}
			}
			b.Notes = append(b.Notes, notesFrom(at(v, "description"), t, "Overview")...)
		}
	}
	for _, id := range order {
		w := widgets[id]
		data := asObj(w["data"])
		if str(w, "__typename") == "NgfDocumentCmWidgetStrengthsAndWeaknessesV1" {
			for _, k := range []string{"strengths", "weaknesses"} {
				b.Notes = append(b.Notes, notesFrom(data[k], "", strings.ToUpper(k[:1])+k[1:])...)
			}
			continue
		}
		keys := make([]string, 0, len(data))
		for k := range data {
			if k == "simplifiedContent" || strings.HasPrefix(k, "description") {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.Notes = append(b.Notes, notesFrom(data[k], owner[id], str(data, "title"))...)
		}
	}
	for _, q := range arr(doc, "data", "questRewards", "quests") {
		b.Quests = append(b.Quests, Quest{Act: str(q, "quest", "act"), Area: str(q, "quest", "area"), Name: str(q, "quest", "name"),
			Reward: strings.ReplaceAll(str(q, "reward", "bakedDescription"), "\n", ", ")})
	}
	for n, v := range arr(doc, "data", "buildVariants", "values") {
		t := titles[str(v, "id")]
		if t == "" {
			t = fmt.Sprintf("Stage %d", n+1)
		}
		b.Stages = append(b.Stages, parseStage(b, v, t))
	}
	if len(b.Stages) == 0 {
		return nil, errors.New("this guide has no build stages")
	}
	return b, nil
}

func findDoc(v any, depth int) obj {
	if depth > 14 {
		return nil
	}
	switch x := v.(type) {
	case obj:
		if at(x, "data", "buildVariants", "values") != nil && x["content"] != nil {
			return x
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if d := findDoc(x[k], depth+1); d != nil {
				return d
			}
		}
	case []any:
		for _, c := range x {
			if d := findDoc(c, depth+1); d != nil {
				return d
			}
		}
	}
	return nil
}

var (
	actRe     = regexp.MustCompile(`(?i)\bacts?\s*(\d|(?:i{1,3}|iv|vi?)\b)`)
	levelsRe  = regexp.MustCompile(`(?i)\b(?:levels?|lvls?|lv)\.?\s*(\d+)`)
	romanActs = map[string]int{"i": 1, "ii": 2, "iii": 3, "iv": 4, "v": 5, "vi": 6}
)

// parseBuildFile reads a prepared build file (*.coach.json).
func parseBuildFile(raw []byte) (*Build, error) {
	b := &Build{}
	if json.Unmarshal(raw, b) != nil || len(b.Stages) == 0 {
		return nil, errors.New("this file has no build in it")
	}
	return b, nil
}

func parseStage(b *Build, v any, title string) Stage {
	s := Stage{ID: str(v, "id"), Title: title}
	if m := actRe.FindStringSubmatch(title); m != nil {
		if s.Act = romanActs[strings.ToLower(m[1])]; s.Act == 0 {
			s.Act, _ = strconv.Atoi(m[1])
		}
	} else if m := levelsRe.FindStringSubmatch(title); m != nil {
		s.Level, _ = strconv.Atoi(m[1])
	}
	slugs := func(tree string) (ids []string) {
		for _, x := range arr(v, "passiveTree", tree, "selectedSlugs") {
			if id, ok := x.(string); ok {
				ids = append(ids, strings.TrimPrefix(id, "node-"))
			}
		}
		return
	}
	s.Main = connectOrder(slugs("mainTree"), nil)
	s.Set1 = connectOrder(slugs("set1Tree"), s.Main)
	s.Set2 = connectOrder(slugs("set2Tree"), s.Main)
	s.Ascend = connectOrder(slugs("ascendancyTree"), nil)
	for _, tree := range []string{"mainTree", "ascendancyTree"} {
		for _, p := range arr(v, "passiveTree", tree, "priorityList") {
			b.Aliases[normID(strings.TrimPrefix(str(p, "description"), "passive-"))] = strings.TrimPrefix(str(p, "slug"), "node-")
		}
	}
	for _, n := range arr(v, "passiveTree", "attributeNodes") {
		s.pick(strings.TrimPrefix(str(n, "nodeSlug"), "node-"), str(n, "attribute")) // "any" when the guide leaves it open
	}
	names := map[string]string{}
	for _, g := range arr(v, "skillGems", "priorityGems") {
		names[str(g, "gemSlug")] = str(g, "name")
	}
	for _, g := range arr(v, "skillGems", "gems") {
		gem := Gem{Name: str(g, "activeSkill", "name"), Set: str(g, "weaponSet")}
		if gem.Name == "" {
			continue
		}
		for _, sub := range arr(g, "subSkills") {
			slug := str(sub, "gemSlug")
			n := names[slug]
			if n == "" {
				n = str(sub, "name")
			}
			if n == "" {
				n = gemName(slug)
			}
			gem.Supports = append(gem.Supports, n)
		}
		s.Gems = append(s.Gems, gem)
	}
	eq := asObj(at(v, "equipment"))
	for _, slot := range []struct{ key, label string }{{"mainHand", "Main hand"}, {"offHand", "Off hand"}, {"helmet", "Helmet"}, {"body", "Body armour"},
		{"gloves", "Gloves"}, {"boots", "Boots"}, {"belt", "Belt"}, {"amulet", "Amulet"}, {"leftRing", "Left ring"}, {"rightRing", "Right ring"}, {"extraRing", "Extra ring"},
		{"flask1", "Life flask"}, {"flask2", "Mana flask"}, {"charm1", "Charm 1"}, {"charm2", "Charm 2"}, {"charm3", "Charm 3"}} {
		if slot.key == "mainHand" || slot.key == "offHand" {
			for _, set := range []string{"set1", "set2"} {
				s.addGear(slot.label+", weapon set "+set[3:], at(eq, slot.key, set))
			}
			continue
		}
		s.addGear(slot.label, eq[slot.key])
	}
	return s
}

// pick notes the attribute a guide wants on a point. Only the first three letters count.
func (s *Stage) pick(id, name string) {
	for _, n := range attrNames {
		if isAttr(id) && len(name) >= 3 && strings.EqualFold(n[:3], name[:3]) {
			if s.Picks == nil {
				s.Picks = map[string]string{}
			}
			s.Picks[id] = n
		}
	}
}

func (s *Stage) addGear(slot string, holder any) {
	var item any
	for _, k := range []string{"commonItem", "uniqueItem", "item"} {
		if item = at(holder, k); item != nil {
			break
		}
	}
	if item == nil {
		return
	}
	g := Gear{Slot: slot, Class: str(item, "itemClassSlug"), Name: str(item, "name")}
	g.Unique, _ = at(item, "isUnique").(bool)
	for _, st := range arr(item, "stats") {
		val := fmt.Sprint(at(st, "value"))
		if n := str(st, "name"); n != "" && val != "" && val != "<nil>" {
			g.Mods = append(g.Mods, n+": "+val)
		}
	}
	for _, d := range arr(item, "explicitDescriptions") {
		for _, line := range strings.Split(str(d, "description"), "\n") {
			if line = strings.TrimSpace(cleanMarkup(line)); line != "" {
				g.Mods = append(g.Mods, line)
			}
		}
	}
	s.Gear = append(s.Gear, g)
}

// connectOrder keeps the guide's order but never lists a node before a neighbour that reaches it.
func connectOrder(ids, base []string) []string {
	have, used, out := map[string]bool{}, map[string]bool{}, make([]string, 0, len(ids))
	for _, b := range base {
		have[b] = true
	}
	for len(out) < len(ids) {
		pick := ""
		for _, id := range ids {
			if used[id] {
				continue
			}
			for _, a := range passives[id].Adj {
				if have[a] || len(passives[a].Start) > 0 {
					pick = id
					break
				}
			}
			if pick != "" {
				break
			}
		}
		if pick == "" {
			for _, id := range ids {
				if !used[id] {
					pick = id
					break
				}
			}
		}
		if pick == "" {
			break // only duplicates are left
		}
		used[pick], have[pick] = true, true
		out = append(out, pick)
	}
	return out
}

var roman = map[string]string{"i": "I", "ii": "II", "iii": "III", "iv": "IV", "v": "V"}

func gemName(slug string) string {
	parts := strings.Split(slug, "-")
	if len(parts) > 1 {
		if _, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			parts = parts[:len(parts)-1]
		}
	}
	for i, p := range parts {
		if r, ok := roman[p]; ok && i > 0 {
			parts[i] = r
		} else if p != "" && !(i > 0 && (p == "of" || p == "the")) {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

var markup = regexp.MustCompile(`\[(?:[^\]|]*\|)?([^\]]*)\]`)

func cleanMarkup(s string) string { return markup.ReplaceAllString(s, "$1") }

// notesFrom flattens a rich text block into searchable lines, keeping the nearest heading.
func notesFrom(v any, stage, section string) (out []Note) {
	root := at(v, "value", "root")
	if root == nil {
		root = at(v, "root")
	}
	heading := ""
	for _, block := range arr(root, "children") {
		for _, line := range strings.Split(richText(block), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if str(block, "type") == "heading" || (len([]rune(line)) < 60 && strings.HasSuffix(line, ":")) {
				heading = strings.TrimSpace(strings.TrimLeft(line, "▸▶️ "))
				continue
			}
			out = append(out, Note{stage, section, heading, line})
		}
	}
	return
}

func richText(v any) string {
	switch str(v, "type") {
	case "text":
		return str(v, "text")
	case "linebreak":
		return "\n"
	case "static-data-widget":
		for _, k := range []string{"label", "name", "title"} {
			if s := str(v, k); s != "" {
				return s
			}
		}
		return ""
	}
	var sb strings.Builder
	for _, c := range arr(v, "children") {
		sb.WriteString(richText(c))
		if str(c, "type") == "listitem" || str(c, "type") == "paragraph" {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func normID(s string) string {
	return strings.Trim(strings.ReplaceAll(strings.ToLower(s), "-", "_"), "_")
}
