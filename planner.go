package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// This file turns the guide into a .build file for the game's own Build Planner.
// The format is described at https://www.pathofexile.com/developer/docs/game#buildplanner

type plannerBuild struct {
	Name        string           `json:"name"`
	Link        string           `json:"link,omitempty"`
	Description string           `json:"description,omitempty"`
	Ascendancy  string           `json:"ascendancy,omitempty"`
	Passives    []plannerPassive `json:"passives"`
	Skills      []plannerSkill   `json:"skills"`
	Slots       []plannerSlot    `json:"inventory_slots"`
}

type plannerPassive struct {
	ID     string `json:"id"`
	Levels []int  `json:"level_interval,omitempty"`
	Set    int    `json:"weapon_set,omitempty"`
	Text   string `json:"additional_text,omitempty"`
}

type plannerSkill struct {
	ID       string         `json:"id"`
	Levels   []int          `json:"level_interval,omitempty"`
	Text     string         `json:"additional_text,omitempty"`
	Supports []plannerSkill `json:"support_skills,omitempty"`
}

type plannerSlot struct {
	ID     string `json:"inventory_id"`
	X      int    `json:"slot_x"`
	Y      int    `json:"slot_y"`
	Levels []int  `json:"level_interval,omitempty"`
	Unique string `json:"unique_name,omitempty"`
	Text   string `json:"additional_text,omitempty"`
}

// planned remembers a file the app saved, so the page can say when the guide has moved on from it.
type planned struct{ Path, Sum string }

const topLevel = 100

const ownPlan = "Exile Coach - "

// plannerSlots holds the game's inventory ids. Path of Building 2 reads the same ones from the game's own table.
// Flasks and charms share one inventory: the two flasks first, then the charms.
var plannerSlots = map[string]plannerSlot{
	"Main hand, weapon set 1": {ID: "Weapon1"}, "Off hand, weapon set 1": {ID: "Offhand1"},
	"Main hand, weapon set 2": {ID: "Weapon2"}, "Off hand, weapon set 2": {ID: "Offhand2"},
	"Helmet": {ID: "Helm1"}, "Body armour": {ID: "BodyArmour1"}, "Gloves": {ID: "Gloves1"}, "Boots": {ID: "Boots1"},
	"Belt": {ID: "Belt1"}, "Amulet": {ID: "Amulet1"}, "Left ring": {ID: "Ring1"}, "Right ring": {ID: "Ring2"}, "Extra ring": {ID: "Ring3"},
	"Life flask": {ID: "Flask1"}, "Mana flask": {ID: "Flask1", X: 1},
	"Charm 1": {ID: "Flask1", X: 2}, "Charm 2": {ID: "Flask1", X: 3}, "Charm 3": {ID: "Flask1", X: 4},
}

// span is one stage and the levels at which the planner shows it.
type span struct {
	Stage
	from, to int
}

// startLevel is roughly when a stage begins. The levels for acts are the app's own rule of thumb (stageEnd).
func startLevel(st Stage) int {
	switch {
	case st.Level > 0:
		return min(st.Level, topLevel)
	case st.Act == 1:
		return 1
	case st.Act > 1:
		return int(stageEnd(Stage{Act: st.Act - 1})) + 1
	}
	return int(stageEnd(Stage{Act: 6})) // no act or level in the title: the endgame
}

// spans splits the levels between the stages, the way stageIndex would pick them.
// When two stages start together, such as two endgame setups, only the player can say which one they follow.
func (b *Build) spans(chosen int) (out []span) {
	picked := -1 // the chosen stage's place in out
	for i, st := range b.Stages {
		s := span{st, startLevel(st), topLevel}
		if i == 0 {
			s.from = 1
		}
		if n := len(out); n > 0 && out[n-1].from == s.from && i != chosen && (picked == n-1 || st.Act == 0 && st.Level == 0) {
			continue
		}
		for len(out) > 0 && out[len(out)-1].from >= s.from {
			out = out[:len(out)-1]
		}
		if picked >= len(out) {
			picked = -1
		}
		if i == chosen {
			picked = len(out)
		}
		out = append(out, s)
	}
	for i := range out[1:] {
		out[i].to = out[i+1].from - 1
	}
	return
}

// stretch is a run of stages next to each other that all want the same thing.
type stretch[T comparable] struct {
	what        T
	first, last int
}

// stretches lists what the stages want, in the guide's order, without repeating what stays the same.
func stretches[T comparable](sp []span, wants func(Stage) []T) (out []stretch[T]) {
	for i, s := range sp {
		used := map[int]bool{}
		for _, w := range wants(s.Stage) {
			at := slices.IndexFunc(out, func(o stretch[T]) bool { return o.what == w && o.last >= i-1 })
			if at >= 0 && !used[at] {
				out[at].last = i
			} else if at < 0 {
				at = len(out)
				out = append(out, stretch[T]{w, i, i})
			}
			used[at] = true
		}
	}
	return
}

func levels(sp []span, first, last int) []int {
	if sp[first].from <= 1 && sp[last].to >= topLevel {
		return nil // always
	}
	return []int{sp[first].from, sp[last].to}
}

// treePoint is a passive and the weapon set it belongs to. Set 0 is a normal point.
type treePoint struct {
	id  string
	set int
}

func (s Stage) treePoints() (out []treePoint) {
	for set, ids := range [][]string{s.Main, s.Set1, s.Set2} {
		for _, id := range ids {
			out = append(out, treePoint{id, set})
		}
	}
	for _, id := range s.Ascend {
		out = append(out, treePoint{id, 0})
	}
	return
}

func (b *Build) plannerPassives(sp []span) []plannerPassive {
	out, count := []plannerPassive{}, map[string]int{}
	number := map[treePoint]string{} // stays the same in every stage, so that no point has to be listed twice
	for _, r := range stretches(sp, Stage.treePoints) {
		p := passives[r.what.id]
		if p.LogID == "" || len(p.Start) > 0 {
			continue // not a point the game lets you take
		}
		if number[r.what] == "" {
			kind := "the guide's order"
			if p.Ascend != "" {
				kind = "the guide's ascendancy order"
			} else if r.what.set > 0 {
				kind = fmt.Sprintf("the guide's order for weapon set %d", r.what.set)
			}
			count[kind]++
			number[r.what] = fmt.Sprintf("Number %d in %s.", count[kind], kind)
		}
		text := number[r.what]
		if p.Kind == "attribute" {
			text += "\nPick the stat your gear or gems need."
		}
		if r.last < len(sp)-1 {
			text += leaving(sp[r.last+1:], r.what)
		}
		out = append(out, plannerPassive{p.LogID, levels(sp, r.first, r.last), r.what.set, text})
	}
	return out
}

// leaving says what happens to a point that the next stage doesn't want where it is.
func leaving(later []span, was treePoint) string {
	for _, s := range later {
		if slices.Contains(s.treePoints(), was) {
			return "" // it comes back, so keep it
		}
	}
	text := fmt.Sprintf("\n<gold>{Around level %d:} ", later[0].from)
	for _, now := range later[0].treePoints() {
		if now.id != was.id {
			continue
		}
		if now.set == 0 {
			return text + "refund it, then take it again as a normal point."
		}
		return text + fmt.Sprintf("refund it, then take it again in weapon set %d.", now.set)
	}
	return text + "the guide stops using it, so you can refund it."
}

// gameID is the id the game gives a gem, or nothing for a gem the data doesn't know.
func gameID(gem string) string {
	id := gemKinds[gem].ID
	if id == "" || strings.HasPrefix(id, "Metadata/") {
		return id
	}
	return "Metadata/Items/Gems/" + id
}

type plannerGem struct {
	name, text string
	copy       int // tells apart two setups of the same skill
}

type supportGem struct {
	name string
	copy int
}

// plannerSetups lists a stage's skills. The planner has no place for a skill inside another one, such as a
// curse in Blasphemy, so that skill gets its own line and a note.
func (s Stage) plannerSetups() (gems []plannerGem, supports map[plannerGem][]supportGem) {
	supports = map[plannerGem][]supportGem{}
	add := func(name, text string) plannerGem {
		g := plannerGem{name: name, text: text}
		for slices.Contains(gems, g) {
			g.copy++
		}
		gems = append(gems, g)
		return g
	}
	for _, g := range s.Gems {
		var with []supportGem
		var inside []string
		for _, n := range g.Supports {
			if k := gemKinds[n].Kind; k == "skill" || k == "spirit" {
				inside = append(inside, n)
				continue
			}
			sup := supportGem{name: n}
			for slices.Contains(with, sup) {
				sup.copy++
			}
			with = append(with, sup)
		}
		var text []string
		if len(inside) > 0 {
			text = append(text, "Socket "+strings.Join(inside, " and ")+" inside it.")
		}
		if w := weaponSet(g.Set); w != "" {
			text = append(text, "Use it with weapon set "+w+".")
		}
		supports[add(g.Name, strings.Join(text, "\n"))] = with
		for _, n := range inside {
			add(n, "Socket it inside "+g.Name+".")
		}
	}
	return
}

// plannerSkills also returns the names it had to leave out.
func (b *Build) plannerSkills(sp []span) (out []plannerSkill, unknown []string) {
	out = []plannerSkill{}
	known := func(n string) bool {
		if gameID(n) == "" && !contains(unknown, n) {
			unknown = append(unknown, n)
		}
		return gameID(n) != ""
	}
	for _, r := range stretches(sp, func(s Stage) []plannerGem { g, _ := s.plannerSetups(); return g }) {
		if !known(r.what.name) {
			continue
		}
		sk := plannerSkill{ID: gameID(r.what.name), Levels: levels(sp, r.first, r.last), Text: r.what.text}
		mine := sp[r.first : r.last+1]
		for _, x := range stretches(mine, func(s Stage) []supportGem { _, m := s.plannerSetups(); return m[r.what] }) {
			if known(x.what.name) {
				sk.Supports = append(sk.Supports, plannerSkill{ID: gameID(x.what.name), Levels: levels(mine, x.first, x.last)})
			}
		}
		out = append(out, sk)
	}
	return
}

var plainText = strings.NewReplacer("{", "", "}", "", "<", "", ">", "")

func (s Stage) plannerGear() (out []plannerSlot) {
	for _, g := range s.Gear {
		slot, ok := plannerSlots[g.Slot]
		if !ok || g.Name == "" && len(g.Mods) == 0 {
			continue
		}
		name, _, _ := strings.Cut(g.Name, " (") // some guides add a note, as in "Darkness Enthroned (gloves)"
		name = strings.TrimSpace(plainText.Replace(name))
		var text []string
		if name != "" {
			text = append(text, "<gold>{"+name+"}")
		}
		if g.Unique {
			slot.Unique = name
			text = append(text, "A unique item")
		}
		if len(g.Mods) > 0 {
			text = append(text, "<b>{Stats to look for:}")
		}
		for _, m := range g.Mods {
			text = append(text, plainText.Replace(m))
		}
		slot.Text = strings.Join(text, "\n")
		out = append(out, slot)
	}
	return
}

func (b *Build) plannerGear(sp []span) []plannerSlot {
	type entry struct { // plannerSlot without its levels, which can't be compared
		id, unique, text string
		x                int
	}
	out := []plannerSlot{}
	for _, r := range stretches(sp, func(s Stage) (all []entry) {
		for _, g := range s.plannerGear() {
			all = append(all, entry{g.ID, g.Unique, g.Text, g.X})
		}
		return
	}) {
		out = append(out, plannerSlot{ID: r.what.id, X: r.what.x, Levels: levels(sp, r.first, r.last), Unique: r.what.unique, Text: r.what.text})
	}
	return out
}

func (b *Build) plannerAbout(sp []span, unknown []string) string {
	var parts, left []string
	for _, s := range sp {
		parts = append(parts, fmt.Sprintf("%s from level %d", s.Title, s.from))
	}
	for _, st := range b.Stages {
		if !slices.ContainsFunc(sp, func(s span) bool { return s.Title == st.Title }) {
			left = append(left, st.Title)
		}
	}
	text := "Made by Exile Coach from your guide. It shows what the guide wants around your level: " + strings.Join(parts, ", ") + "."
	if len(left) > 0 {
		text += " Not in this file: " + strings.Join(left, ", ") + ". To use one, pick it in Exile Coach and save again."
	}
	if len(unknown) > 0 {
		text += " Gems it couldn't include: " + strings.Join(unknown, ", ") + "."
	}
	return plainText.Replace(text)
}

// plannerFile makes one file for the whole guide. Everything in it carries the levels it's for, so the player
// picks the build in the game once and the planner moves on with them.
func (a *App) plannerFile() (name string, data []byte, err error) {
	b := a.S.Build
	if b == nil || len(b.Stages) == 0 {
		return "", nil, errors.New("load a build first")
	}
	sp := b.spans(a.S.Stage)
	title := ownPlan + fileSafe(b.Name)
	f := plannerBuild{Name: title, Link: b.URL, Ascendancy: ascendID[b.Ascendancy], Passives: b.plannerPassives(sp), Slots: b.plannerGear(sp)}
	var unknown []string
	f.Skills, unknown = b.plannerSkills(sp)
	f.Description = b.plannerAbout(sp, unknown)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // keeps the style tags readable
	enc.SetIndent("", " ")
	err = enc.Encode(f)
	return title + ".build", out.Bytes(), err
}

// fileSafe keeps a guide's name usable as a Windows file name.
func fileSafe(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`\/:*?"<>|{}`, r):
			return ' '
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, name)), " ")
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	if name = strings.TrimRight(name, " ."); name == "" {
		return "My build"
	}
	return name
}

// savePlanner writes the app's own file and nothing else. The game notices new files in that folder by itself.
func (a *App) savePlanner() (path string, err error) {
	name, data, err := a.plannerFile()
	if err != nil {
		return "", err
	}
	docs, err := documentsFolder()
	if err != nil {
		return "", err
	}
	game := filepath.Join(docs, "My Games", "Path of Exile 2")
	if st, err := os.Stat(game); err != nil || !st.IsDir() {
		return "", errors.New("I can't find the game's folder at " + game + ". Start Path of Exile 2 once, then try again")
	}
	dir := filepath.Join(game, "BuildPlanner")
	path = filepath.Join(dir, name)
	if err = os.Mkdir(dir, 0o755); err == nil || errors.Is(err, os.ErrExist) {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		return "", errors.New("Windows wouldn't let me save the build file in " + dir + ". Check that the folder isn't read-only")
	}
	if a.S.Planner == nil {
		a.S.Planner = map[string]planned{}
	}
	a.S.Planner[name] = planned{path, checksum(data)}
	return path, nil
}

func checksum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// plannerState says whether the guide is saved for the game, and whether that file still matches it.
func (a *App) plannerState() obj {
	name, data, err := a.plannerFile()
	if err != nil {
		return nil
	}
	was, saved := a.S.Planner[name]
	if saved { // the player may have deleted it
		_, err := os.Stat(was.Path)
		saved = err == nil
	}
	v := obj{"name": strings.TrimSuffix(name, ".build"), "saved": saved, "old": saved && was.Sum != checksum(data), "path": ""}
	if saved {
		v["path"] = was.Path
	}
	return v
}
