package main

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed data/*.json web/index.html web/fonts CHANGELOG.md
var files embed.FS

type Passive struct {
	Name    string             `json:"n"`
	LogID   string             `json:"s"`
	Kind    string             `json:"k"`
	Stats   []string           `json:"t"`
	Adj     []string           `json:"a"`
	Start   []string           `json:"c"`
	Ascend  string             `json:"y"`
	ByClass map[string]Passive `json:"w"`
}

type Area struct {
	Name  string `json:"n"`
	Act   int    `json:"act"`
	Map   bool   `json:"map"`
	Level int    `json:"l"` // the level of its monsters. Only for the campaign's own areas
}

// Base is the plain item underneath a magic or rare one.
type Base struct {
	Kind   string  `json:"y"`
	Armour string  `json:"s"` // such as "Energy Shield" or "Armour/Energy Shield"
	Level  int     `json:"l"`
	Grants string  `json:"g"`
	DPS    float64 `json:"d"` // a weapon's plain damage per second
	Needs  three   `json:"r"` // strength, dexterity and intelligence
}

// GemKind says whether a gem is a skill, spirit or support gem, and which uncut gem level it needs.
type GemKind struct {
	Kind   string   `json:"y"`
	Tier   int      `json:"t"`
	Family string   `json:"f"`
	Tags   []string `json:"g"` // what a skill is, such as spell, minion or chaos
	ID     string   `json:"i"` // the game's own id. See gameID
	Needs  three    `json:"r"` // strength, dexterity and intelligence, in percent of what a gem can ask for
	New    int      `json:"n"` // a patch brought it and the calculator can't count it yet. See tools/add_new.py
}

var (
	bases    = map[string]Base{}
	gemKinds = map[string]GemKind{}
	passives = map[string]Passive{}
	areas    = map[string]Area{}
	gemText  = map[string]string{}
	route    []Leg
	guides   = map[string]AreaGuide{}
	rewards  []Quest // permanent rewards
	byLogID  = map[string]string{}
	gemsByID = map[string]string{} // the end of the game's id, in lower case -> the gem's name
	ascendID = map[string]string{} // ascendancy name -> the game's own id, such as "Warrior1"
)

func init() {
	if isEngine() { // the calculator brings its own data
		return
	}
	for name, dst := range map[string]any{"passives": &passives, "areas": &areas, "gems": &gemText, "bases": &bases, "gemkinds": &gemKinds, "route": &route, "areaguide": &guides, "rewards": &rewards, "towns": &towns, "ascendancies": &ascendID, "supports": &fitting} {
		b, err := files.ReadFile("data/" + name + ".json")
		if err == nil {
			err = json.Unmarshal(b, dst)
		}
		if err != nil {
			panic(err)
		}
	}
	for name, g := range gemKinds {
		if g.ID != "" {
			gemsByID[strings.ToLower(lastPart(g.ID))] = name
		}
	}
	linkAreas()
	for id, p := range passives {
		if p.LogID != "" {
			byLogID[p.LogID] = id
		}
	}
}

// passiveFor returns a passive as the given class sees it: some nodes differ by class.
func passiveFor(id, class, ascendancy string) (string, []string) {
	p, ok := passives[id]
	if !ok {
		return "Passive " + id, nil
	}
	for _, c := range []string{ascendancy, class} {
		if w, ok := p.ByClass[c]; ok {
			if len(w.Stats) == 0 { // only its look changes, as for many of the Abyssal Lich's points
				return w.Name, p.Stats
			}
			return w.Name, w.Stats
		}
	}
	return p.Name, p.Stats
}
