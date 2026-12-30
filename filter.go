package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// This file writes a loot filter for the guide, in the format described at https://www.pathofexile.com/item-filter/about
// The game refuses a whole filter when one name in it doesn't exist. So names that 1.0 removed are left out,
// and everything else goes by class, defences and level.

const ownFilter = "Exile Coach.filter"

// madeFilter remembers the filter the app saved.
type madeFilter struct {
	Path, Sum string // the file, and a checksum of the app's own rules in it
	Base      string // the filter it was put on top of, by name. Empty for the game's own look
	BaseTime  int64  // when that filter last changed
	Hide      bool   // hide plain gear that the build can't use, in maps
	Live      string // the stamp() of the one the player says is on in the game
}

// stamp tells one saved filter from the next, because the game has to load each anew.
func (f *madeFilter) stamp() string { return fmt.Sprint(f.Sum, f.Base, f.BaseTime) }

// goneBases are the bases that version 1.0.0 took out of the game.
var goneBases = strings.Split("Marching Mace,Bandit Mace,Structured Hammer,Solemn Maul,Heavy Greathammer,Disintegrating Maul,Waxing Quarterstaff,Bladed Quarterstaff,Guardian Quarterstaff,"+
	"Twin Bow,Adherent Bow,Militant Bow,Twin Crossbow,Cannonade Crossbow,Bleak Crossbow,Stout Crossbow,Branched Spear,Jagged Spear,Howling Talisman,Fury Talisman,Cruel Talisman,Elegant Plate,Heavy Plate,Stone Cuirass,"+
	"Layered Vest,Runner Vest,Lizardscale Coat,River Raiment,Adherent's Raiment,Ceremonial Robe,Mantled Mail,Trailblazer Armour,Golden Mail,Occultist Mantle,Plated Vestments,Heartcarver Mantle,Itinerant Jacket,"+
	"Hatungo Garb,Hawker's Jacket,Shrouded Mail,Elegant Greathelm,Noble Greathelm,Wrapped Cap,Deerstalker Hood,Sandsworn Tiara,Jungle Tiara,Cabalist Helm,Cassis Helm,Hallowed Crown,Inquisitor Crown,Pariah Mask,"+
	"Avian Mask,Ancient Mitts,Feathered Mitts,Refined Bracers,Spiked Bracers,Baroque Gloves,Gold Gloves,Zealot Gauntlets,Ornate Cuffs,Adorned Wraps,Elegant Greaves,Carved Greaves,Serpentscale Boots,Elegant Slippers,"+
	"Dunerunner Sandals,Bastion Sabatons,Shamanistic Leggings,Treerunner Shoes,Bulwark Tower Shield,Noble Tower Shield,Goldworked Tower Shield,Polished Targe,Stone Targe,Avian Targe,Dekharan Crest Shield,"+
	"Quartered Crest Shield,Glowering Crest Shield,Spikeward Buckler,Jingling Buckler,Bladeguard Buckler,Arrayed Focus,Cultist Focus,Hallowed Focus", ",")

// filterClass is the game's class for each kind of base that can drop. Kinds the game doesn't have yet, such as flails, are left out.
var filterClass = map[string]string{"Body Armour": "Body Armours", "Helmet": "Helmets", "Gloves": "Gloves", "Boots": "Boots", "Tower Shield": "Tower Shields", "Crest Shield": "Crest Shields",
	"Targe": "Targes", "Buckler": "Bucklers", "Focus": "Foci", "Two Hand Mace": "Two Hand Maces", "One Hand Mace": "One Hand Maces", "Crossbow": "Crossbows", "Quarterstaff": "Quarterstaves",
	"Spear": "Spears", "Bow": "Bows", "Two Hand Sword": "Two Hand Swords", "One Hand Sword": "One Hand Swords", "Dagger": "Daggers", "Talisman": "Talismans", "Trap": "Traps",
	"Staff": "Staves", "Wand": "Wands", "Sceptre": "Sceptres", "Quiver": "Quivers", "Ring": "Rings", "Amulet": "Amulets", "Belt": "Belts"}

// look is how an item shows: how big, in which colour, and what makes you notice it.
type look struct {
	size         int
	text, border string
	back         string
	icon, beam   string // such as "0 Cyan Star" and "Cyan"
	sound        string // the game's own sound and how loud
}

const teal, pale, coal = "120 240 225", "190 225 220", "8 26 28 235"

func rule(note string, l look, conditions ...string) string {
	b := "Show # " + note + "\n"
	for _, c := range conditions {
		b += "\t" + c + "\n"
	}
	b += fmt.Sprintf("\tSetFontSize %d\n\tSetTextColor %s 255\n\tSetBorderColor %s 255\n\tSetBackgroundColor %s\n", l.size, l.text, l.border, l.back)
	if l.icon != "" {
		b += "\tMinimapIcon " + l.icon + "\n"
	}
	if l.beam != "" {
		b += "\tPlayEffect " + l.beam + "\n"
	}
	if l.sound != "" {
		b += "\tPlayAlertSound " + l.sound + "\n"
	}
	return b + "\n"
}

// quoted writes names the way a filter wants them.
func quoted(names []string) string { return `"` + strings.Join(names, `" "`) + `"` }

// wantedKind is one class of gear the guide uses, with the defences it goes for, such as "Energy Shield".
type wantedKind struct{ class, armour string }

// filterRules writes the app's own part of the filter. It covers every level, so it only changes when the guide does.
func filterRules(b *Build, hide bool) string {
	uniques, plain := map[string]bool{}, map[string]int{} // plain: base -> the area level up to which it's worth a look, or 0 for always
	kinds := map[wantedKind]bool{}
	for i, st := range b.Stages {
		for _, g := range st.Gear {
			if g.Unique {
				if base, _ := trade.Uniques[uniqueName(g)][0].(string); realBase(base) {
					uniques[base] = true
				}
				continue
			}
			base := plainBase(findBase(g.Name))
			x, ok := bases[base]
			if !ok || filterClass[x.Kind] == "" {
				continue
			}
			kinds[wantedKind{filterClass[x.Kind], x.Armour}] = true
			if !realBase(base) || contains([]string{"Ring", "Amulet", "Belt"}, x.Kind) { // the rule for all jewellery covers these
				continue
			}
			until := x.Level + 18
			if i == len(b.Stages)-1 && x.Level >= 45 {
				until = 0 // an endgame base stays good
			}
			if old, seen := plain[base]; !seen || old != 0 && (until == 0 || until > old) {
				plain[base] = until
			}
		}
	}
	out := "# Exile Coach: the rules for your build come first. Everything else follows below them, or keeps the game's own look.\n" +
		"# Guide: " + strings.Join(strings.Fields(b.Name), " ") + "\n\n"
	if len(uniques) > 0 {
		out += rule("a unique on the same base as one in your guide", look{45, "255 170 90", "255 170 90", "60 24 4 245", "0 Orange Star", "Orange", "3 200"}, "Rarity Unique", "BaseType "+quoted(sortedKeys(uniques)))
	}
	byLevel := map[int][]string{}
	for n, until := range plain {
		byLevel[until] = append(byLevel[until], n)
	}
	levels := []int{}
	for l := range byLevel {
		levels = append(levels, l)
	}
	sort.Ints(levels)
	for _, l := range levels {
		sort.Strings(byLevel[l])
		where := []string{"Rarity Rare", "BaseType " + quoted(byLevel[l])}
		if l > 0 {
			where = append(where, fmt.Sprintf("AreaLevel <= %d", l))
		}
		out += rule("the exact gear in your guide, rare", look{44, teal, teal, coal, "1 Cyan Diamond", "Cyan Temp", "2 160"}, where...)
		where[0] = "Rarity Normal Magic"
		out += rule("the exact gear in your guide, to craft on", look{40, teal, teal, coal, "2 Cyan Diamond", "", ""}, where...)
	}
	jewellery, gear, used := []string{}, []wantedKind{}, map[string]bool{}
	for k := range kinds {
		used[k.class] = true
		if contains([]string{"Rings", "Amulets", "Belts"}, k.class) {
			jewellery = append(jewellery, k.class)
		} else {
			gear = append(gear, k)
		}
	}
	sort.Strings(jewellery)
	sort.Slice(gear, func(i, j int) bool { return gear[i].class+gear[i].armour < gear[j].class+gear[j].armour })
	right := look{40, pale, "70 150 145", coal, "2 Cyan Circle", "", ""}
	if len(jewellery) > 0 {
		out += rule("rare jewellery", right, "Rarity Rare", "Class == "+quoted(jewellery))
	}
	for _, g := range groupKinds(gear) {
		// A base far below the area's level can't compete, so each stretch of levels asks for a newer one.
		for from := 1; from <= 65; from += 16 {
			where := append([]string{"Rarity Rare"}, g...)
			if from > 1 {
				where = append(where, fmt.Sprintf("AreaLevel >= %d", from), fmt.Sprintf("DropLevel >= %d", from-16))
			}
			if from < 65 {
				where = append(where, fmt.Sprintf("AreaLevel <= %d", from+15))
			}
			out += rule("rare gear of the kind your build wears", right, where...)
		}
	}
	if hide {
		other := []string{}
		for _, c := range filterClass {
			if !used[c] && !contains(other, c) {
				other = append(other, c)
			}
		}
		sort.Strings(other)
		if len(other) > 0 && len(used) > 5 { // a guide that names almost no gear says nothing about the rest
			out += "Hide # plain gear your build can't use, in maps. Quality and extra sockets still show\n\tRarity Normal Magic\n\tClass == " + quoted(other) + "\n\tAreaLevel >= 65\n\tQuality <= 5\n\tSockets <= 1\n\n"
		}
		if mine := sortedKeys(used); len(mine) > 0 { // the higher the area, the older the bases that no longer matter
			for from := 33; from <= 65; from += 16 {
				out += fmt.Sprintf("Hide # plain gear far below this area's level\n\tRarity Normal Magic\n\tClass == %s\n\tAreaLevel >= %d\n\tDropLevel <= %d\n\tQuality <= 5\n\tSockets <= 1\n\n", quoted(mine), from, from-20)
			}
		}
	}
	return out
}

// groupKinds turns the wanted kinds into conditions. Classes that share the same defences go in one rule.
func groupKinds(gear []wantedKind) (out [][]string) {
	order, by := []string{}, map[string][]string{}
	for _, k := range gear {
		if by[k.armour] == nil {
			order = append(order, k.armour)
		}
		by[k.armour] = append(by[k.armour], k.class)
	}
	for _, a := range order {
		where := []string{"Class == " + quoted(by[a])}
		for _, d := range [][2]string{{"Armour", "BaseArmour"}, {"Evasion", "BaseEvasion"}, {"Energy Shield", "BaseEnergyShield"}} {
			if a == "" {
				break
			}
			if slices.Contains(strings.Split(a, "/"), d[0]) {
				where = append(where, d[1]+" > 0")
			} else {
				where = append(where, d[1]+" 0")
			}
		}
		out = append(out, where)
	}
	return
}

func realBase(n string) bool { _, ok := bases[n]; return ok && !contains(goneBases, n) }

func sortedKeys[V any](m map[string]V) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return
}

// plainLook is what follows the app's rules when they don't go on top of another filter: the few drops nobody should miss.
var plainLook = rule("the best currency", look{45, "255 255 255", "255 90 90", "120 10 10 250", "0 Red Star", "Red", "6 250"}, `Class == "Stackable Currency"`,
	`BaseType == "Mirror of Kalandra" "Hinekora's Lock" "Divine Orb" "Fracturing Orb" "Orb of Annulment" "Perfect Chaos Orb" "Perfect Exalted Orb" "Perfect Jeweller's Orb"`) +
	rule("good currency", look{42, "255 225 140", "200 160 70", "50 36 8 240", "1 Yellow Circle", "Yellow Temp", ""}, `Class == "Stackable Currency"`, `BaseType == "Exalted Orb" "Chaos Orb" "Vaal Orb"`) +
	rule("tablets for the map device", look{42, "220 180 255", "160 110 220", "34 16 52 240", "1 Purple Hexagon", "Purple Temp", ""}, `BaseType "Breach Tablet" "Overseer Tablet"`) +
	rule("waystones", look{40, "240 240 240", "150 150 150", "30 30 30 240", "1 White Square", "", ""}, "WaystoneTier >= 1") +
	rule("high uncut gems", look{42, "140 220 255", "80 150 210", "8 28 48 240", "1 Blue Triangle", "Blue Temp", ""}, "GemLevel >= 19", `BaseType "Uncut Skill Gem"`)

// ---------------------------------------------------------------- files

// gameFolder is where the game keeps the player's own files, such as filters.
func gameFolder() (string, error) {
	docs, err := documentsFolder()
	if err != nil {
		return "", err
	}
	game := filepath.Join(docs, "My Games", "Path of Exile 2")
	if st, err := os.Stat(game); err != nil || !st.IsDir() {
		return "", errors.New("I can't find the game's folder at " + game + ". Start Path of Exile 2 once, then try again")
	}
	return game, nil
}

var onlineName = regexp.MustCompile(`^#\s*name:\s*(\S.*)$`)

// playerFilters finds the filters the player already has: files in the game's folder, and the ones they follow on the website.
func playerFilters() (names []string, paths map[string]string) {
	paths = map[string]string{}
	game, err := gameFolder()
	if err != nil {
		return
	}
	add := func(name, path string) {
		if name != "" && paths[name] == "" && len(names) < 40 {
			names, paths[name] = append(names, name), path
		}
	}
	found, _ := filepath.Glob(filepath.Join(game, "*.filter"))
	for _, f := range found {
		if filepath.Base(f) != ownFilter {
			add(strings.TrimSuffix(filepath.Base(f), ".filter"), f)
		}
	}
	online, _ := os.ReadDir(filepath.Join(game, "OnlineFilters")) // their names are inside, because the files are called by number
	for i, e := range online {
		if i < 60 && !e.IsDir() {
			path := filepath.Join(game, "OnlineFilters", e.Name())
			add(filterTitle(path), path)
		}
	}
	return
}

func filterTitle(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for i := 0; i < 12 && s.Scan(); i++ {
		if m := onlineName.FindStringSubmatch(strings.TrimSpace(s.Text())); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

// saveFilter writes the app's own filter and nothing else. The filter it goes on top of is only read, and copied below the app's rules.
func (a *App) saveFilter(base string, hide bool) error {
	if a.S.Build == nil {
		return errors.New("load a build first")
	}
	game, err := gameFolder()
	if err != nil {
		return err
	}
	rules, rest, when := filterRules(a.S.Build, hide), plainLook, int64(0)
	if base != "" {
		_, paths := playerFilters()
		st, err := os.Stat(paths[base])
		if paths[base] == "" || err != nil || st.Size() > 20<<20 {
			return errors.New("I can't find that filter any more. Pick another one")
		}
		raw, err := os.ReadFile(paths[base])
		if err != nil {
			return errors.New("Windows wouldn't let me read that filter")
		}
		rest, when = "# From here on: "+base+", as you had it.\n\n"+useNewNames(strings.TrimPrefix(string(raw), "\ufeff")), st.ModTime().Unix()
	}
	path := filepath.Join(game, ownFilter)
	if err := a.place("filter", path, []byte(strings.ReplaceAll(strings.ReplaceAll(rules+rest, "\r", ""), "\n", "\r\n"))); err != nil {
		return err
	}
	a.S.UsesFilter = "" // from now on that is this one
	live := ""
	if a.S.Filter != nil {
		live = a.S.Filter.Live
	}
	a.S.Filter = &madeFilter{path, checksum([]byte(rules)), base, when, hide, live}
	return nil
}

// filterState says whether the filter is made, and whether the guide or the filter below it has changed since.
func (a *App) filterState() obj {
	if time.Since(a.filtersAt) > 5*time.Second { // the page is redrawn far more often than filters change
		a.filterNames, a.filterPaths = playerFilters()
		a.filtersAt = time.Now()
	}
	names, paths := append([]string{}, a.filterNames...), a.filterPaths // the page needs a list, also when there are none
	v := obj{"names": names, "made": false, "live": false, "before": false, "old": false, "base": "", "hide": false, "file": strings.TrimSuffix(ownFilter, ".filter"), "uses": a.S.UsesFilter, "alarm": a.filterAlarm()}
	f := a.S.Filter
	if f == nil {
		return v
	}
	v["base"], v["hide"] = f.Base, f.Hide
	if _, held := a.S.Held["filter"]; held {
		return v
	}
	if _, err := os.Stat(f.Path); err != nil {
		return v
	}
	v["made"], v["live"], v["before"] = true, f.Live == f.stamp(), f.Live != ""
	if a.filterFor != a.S.Build || a.filterHide != f.Hide {
		a.filterFor, a.filterHide, a.filterSum = a.S.Build, f.Hide, checksum([]byte(filterRules(a.S.Build, f.Hide)))
	}
	old := f.Sum != a.filterSum
	if st, err := os.Stat(paths[f.Base]); f.Base != "" && err == nil {
		old = old || st.ModTime().Unix() != f.BaseTime
	}
	v["old"] = old
	return v
}
