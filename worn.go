package main

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// placement is the item saved last. The page offers to move it or undo it.
type placement struct {
	Slot, Name, Rarity string
	Options            []string // other slots it could go in
	before             map[string]Item
}

// slotsFor lists where an item can be worn, whatever the guide says.
func slotsFor(it Item) []string {
	const main2, off2 = "Main hand, weapon set 2", "Off hand, weapon set 2"
	switch c := itemClasses[it.Class]; c {
	case "":
		return nil
	case "helmet", "gloves", "boots", "belt", "amulet":
		return []string{strings.ToUpper(c[:1]) + c[1:]}
	case "body-armour":
		return []string{"Body armour"}
	case "ring":
		return []string{"Left ring", "Right ring", "Extra ring"}
	case "lifeflask":
		return []string{"Life flask"}
	case "manaflask":
		return []string{"Mana flask"}
	case "utilityflask":
		return []string{"Charm 1", "Charm 2", "Charm 3"}
	case "focus", "shield", "buckler", "quiver":
		return []string{set1Off, off2}
	case "sceptre":
		return []string{set1Off, set1Main, off2, main2}
	case "one-hand-mace", "one-hand-sword", "one-hand-axe", "dagger", "claw", "flail":
		return []string{set1Main, set1Off, main2, off2}
	default:
		return []string{set1Main, main2}
	}
}

func needsBothHands(it Item) bool {
	return contains([]string{"staff", "warstaff", "bow", "crossbow", "two-hand-mace", "two-hand-sword", "two-hand-axe", "talisman", "trap"}, itemClasses[it.Class])
}

func sameItem(a, b Item) bool {
	return a.Name == b.Name && a.Class == b.Class && a.DPS == b.DPS && slices.Equal(a.Mods, b.Mods) && slices.Equal(a.Bad, b.Bad)
}

func wornIn(worn map[string]Item, it Item) string {
	for _, s := range slotsFor(it) {
		if w, ok := worn[s]; ok && sameItem(w, it) {
			return s
		}
	}
	return ""
}

// besideWorn compares an item the guide has no use for with what you wear in its place.
func (c bench) besideWorn(r *ItemReport) {
	w, ok := c.worn[r.slotKey]
	if !ok {
		return
	}
	share := progress(c.b.Stages[c.i], c.level)
	mine, yours, _ := c.p.statScore(w, nil, share)
	fresh, lines, _ := c.p.statScore(r.Item, nil, share)
	r.Wears, r.HasEquipped, r.Pairs = w.Name, true, pairs(yours, lines)
	r.Score, r.Equipped = min(fresh, 100), min(mine, 100)
	wanted := false
	for _, g := range c.b.Stages[c.i].Gear {
		wanted = wanted || g.Class == itemClasses[w.Class]
	}
	switch {
	case wanted || r.Score-r.Equipped < 3:
		r.Swap = "keep"
		if !wanted && r.Score-r.Equipped > -3 {
			r.Swap = "even"
		}
	case r.Item.Level > c.level && c.level > 0:
		r.Swap = "later"
	default:
		r.Swap = "swap"
		r.Reason += " But it beats your " + w.Name + ", which isn't in the guide either."
	}
}

// slotFor picks the slot for an item you say you wear.
func (a *App) slotFor(it Item, judged string) string {
	options := slotsFor(it)
	if s := wornIn(a.S.Worn, it); s != "" {
		if s == "Left ring" && a.scanned[s] && !a.scanned["Right ring"] && it.Rarity == "Normal" { // plain rings look alike
			return "Right ring"
		}
		return s
	}
	for _, s := range options { // a rare item keeps its name when you improve it
		if w, ok := a.S.Worn[s]; ok && it.Rarity == "Rare" && w.Name == it.Name {
			return s
		}
	}
	if len(options) == 0 {
		return ""
	}
	if a.scanned != nil {
		for _, s := range options {
			// A shield can't go with the staff you just showed me, so it belongs to the other set.
			if !a.scanned[s] && s != "Extra ring" && !a.blocked(s, it) {
				return s
			}
		}
	}
	if _, weapon := bases[it.Base]; weapon && strings.Contains(options[0], "hand") {
		if contains(options, judged) {
			return judged
		}
		return options[0]
	}
	for _, s := range options {
		if _, taken := a.S.Worn[s]; !taken && s != "Extra ring" {
			return s
		}
	}
	if contains(options, judged) {
		return judged
	}
	return options[0]
}

// blocked says whether the other hand of the same weapon set has no room for this item.
func (a *App) blocked(slot string, it Item) bool {
	other, ok := a.S.Worn[otherHand(slot)]
	return ok && a.scanned[otherHand(slot)] && a.clash(it, other)
}

func otherHand(slot string) string {
	if set, ok := strings.CutPrefix(slot, "Main hand"); ok {
		return "Off hand" + set
	} else if set, ok := strings.CutPrefix(slot, "Off hand"); ok {
		return "Main hand" + set
	}
	return ""
}

// clash says whether two items can't be held together.
func (a *App) clash(one, two Item) bool {
	x, y := itemClasses[one.Class], itemClasses[two.Class]
	if x == "quiver" || y == "quiver" {
		return x != "bow" && y != "bow"
	}
	if i := a.stageIndex(); i >= 0 {
		for _, id := range a.S.Build.Stages[i].Main {
			if passives[id].Name == "Giant's Blood" { // lets you hold two-handed weapons in one hand
				return false
			}
		}
	}
	return needsBothHands(one) || needsBothHands(two)
}

// wear saves an item in a slot and remembers how things were, for Undo.
func (a *App) wear(slot string, it Item) {
	p := &placement{Slot: slot, Name: it.Name, Rarity: it.Rarity, before: maps.Clone(a.S.Worn)}
	for _, s := range slotsFor(it) {
		if s != slot && s != "Extra ring" {
			p.Options = append(p.Options, s)
		}
	}
	if other, ok := a.S.Worn[otherHand(slot)]; ok && a.clash(it, other) {
		delete(a.S.Worn, otherHand(slot))
	}
	a.S.Worn[slot] = it
	delete(a.offered, slot)
	if a.last != nil && sameItem(a.last.Item, it) { // no need to ask
		a.offer = ""
	}
	var keep []Item
	for _, w := range a.S.Waiting {
		if !sameItem(w, it) {
			keep = append(keep, w)
		}
	}
	a.S.Waiting = keep
	a.placed = p
	if a.scanned != nil {
		a.scanned[slot] = true
	}
}

var (
	unmetOne  = regexp.MustCompile(`(\d+) \(unmet\) (Str|Dex|Int)\w*|(Str|Dex|Int)\w*: (\d+) \(unmet\)`)
	fullNames = map[string]string{"Str": "Strength", "Dex": "Dexterity", "Int": "Intelligence"}
)

// unmet reads which attributes the game marks as too low for an item, and how much of each it needs.
func unmet(it Item) (names, needs string) {
	var n, all []string
	for _, m := range unmetOne.FindAllStringSubmatch(it.Raw, -1) {
		name := fullNames[m[2]+m[3]]
		n, all = append(n, name), append(all, m[1]+m[4]+" "+name)
	}
	return strings.Join(n, " and "), strings.Join(all, " and ")
}

// cantWear stops a slip of a key from saving something as worn that the game wouldn't let you put on.
func (a *App) cantWear(it Item, slot string) error {
	_, needs := unmet(it)
	if needs == "" || sameItem(a.S.Worn[slot], it) {
		return nil
	}
	say := fmt.Sprintf("you can't be wearing %s: it needs %s, and the game marks that as too low", it.Name, needs)
	if w := a.S.Worn[slot]; w.Name != "" {
		say += ". Your " + w.Name + " is still saved"
	}
	return errors.New(say)
}

// use records that the player wears, or socketed, the thing they just checked.
func (a *App) use() (string, error) {
	if a.lastGem {
		if a.gem == nil || a.gem.Key == "" {
			return "Gems", errors.New("there's nothing to tick for this gem")
		}
		a.S.Gems[a.gem.Key] = true
		a.alert("info", "Ticked "+a.gem.Name, "I marked it as socketed.", false)
		a.gem.Key = ""
		return "Gems", nil
	}
	if a.last == nil {
		return "Gear", errors.New("hold the mouse over something you wear, press Ctrl+C, then " + a.key(2))
	}
	it := a.last.Item
	slot := a.slotFor(it, a.last.slotKey)
	if slot == "" {
		return "Gear", fmt.Errorf("%s isn't something you wear", it.Name)
	}
	if a.last.Verdict == "Keep" {
		return "Gear", fmt.Errorf("you can't wear that until level %d. I've saved it for you", it.Level)
	}
	if err := a.cantWear(it, slot); err != nil {
		return "Gear", err
	}
	a.wear(slot, it)
	a.alert("info", slot+" saved", "You wear "+it.Name+".", true)
	return "Gear", a.showAfter(it)
}

// askView is the question whether you put on an item the app told you to swap to.
type askView struct {
	Slot, Name, Rarity string
	Now                bool // it's the item on the card
}

// asked is the newest item you were told to wear and haven't answered for.
func (a *App) asked() *askView {
	if a.offer != "" && a.last != nil && a.last.CanWear && !a.last.Counting && (a.last.Swap == "swap" || a.last.Swap == "catch") {
		return &askView{a.offer, a.last.Item.Name, a.last.Item.Rarity, true}
	}
	if it, ok := a.offered[a.asking]; ok {
		return &askView{a.asking, it.Name, it.Rarity, false}
	}
	for _, slot := range slices.Sorted(maps.Keys(a.offered)) {
		return &askView{slot, a.offered[slot].Name, a.offered[slot].Rarity, false}
	}
	return nil
}

// putOn takes the answer. Yes saves the item in the slot it was compared with.
func (a *App) putOn(slot string, yes bool) error {
	q := a.asked()
	if q == nil || q.Slot != slot {
		return errors.New("check that item again first")
	}
	it := a.offered[slot]
	if q.Now {
		it = a.last.Item
	}
	delete(a.offered, slot)
	if a.offer == slot {
		a.offer = ""
	}
	if !yes {
		return nil
	}
	if err := a.cantWear(it, slot); err != nil {
		return err
	}
	a.lastGem = false
	a.wear(slot, it)
	return a.showAfter(it)
}

// showAfter goes back to an item you checked before the app knew what you wear, so you can compare them.
func (a *App) showAfter(worn Item) error {
	b := a.before
	a.before = nil
	if b != nil && !b.HasEquipped && !sameItem(b.Item, worn) && contains(slotsFor(b.Item), a.placed.Slot) {
		if r, err := a.judge(b.Item); err == nil && r.Swap != "" {
			a.last = r
			return nil
		}
	}
	r, err := a.judge(worn)
	a.last = r
	return err
}

// wearCopied is F7. It means "I wear what's under my mouse". pointing says the game just copied it for us.
// Otherwise a copy newer than the last check counts, and then the last check itself.
func (a *App) wearCopied(text string, pointing bool) (string, error) {
	if strings.HasPrefix(strings.TrimSpace(text), "Item Class:") && (pointing || text != a.lastText) {
		compared := a.last
		if tab, err := a.check(text); err != nil {
			return tab, err
		}
		// Right-clicking a new item swaps it with the old one, which leaves the mouse over the old one.
		if pointing && a.last != nil && a.last.same && compared != nil && compared.Swap != "" && contains(slotsFor(compared.Item), a.last.slotKey) {
			a.last, a.before = compared, nil
		}
	}
	return a.use()
}

// scanItem saves the item under the mouse while the player goes through everything they wear.
func (a *App) scanItem(text string) error {
	if parseGem(text) != nil {
		return errors.New("that's a gem. Point at a piece of gear you wear")
	}
	r, err := a.appraise(text)
	if err != nil {
		return err
	}
	slot := a.slotFor(r.Item, r.slotKey)
	if slot == "" {
		return fmt.Errorf("%s isn't something you wear", r.Item.Name)
	}
	if err := a.cantWear(r.Item, slot); err != nil {
		return err
	}
	a.lastText, a.last, a.gem, a.mapped, a.tablet, a.lastGem, a.before = text, nil, nil, nil, nil, false, nil
	a.wear(slot, r.Item)
	say := "Saved " + r.Item.Name + "."
	if a.nextScan() == "" && !a.redo {
		a.scanned = nil
		say += " That's everything."
	}
	a.alert("info", slot+" saved", say, true)
	return nil
}

// nextScan names the first slot that still has nothing saved.
func (a *App) nextScan() string {
	for _, v := range a.gearOverview() {
		if v.Basic && v.Name == "" && v.Note == "" {
			return v.Slot
		}
	}
	return ""
}

func (a *App) putIn(slot, text string) error {
	r, err := a.appraise(text)
	if err != nil {
		return err
	}
	if !contains(slotsFor(r.Item), slot) {
		return fmt.Errorf("%s doesn't go in that slot", r.Item.Name)
	}
	if err := a.cantWear(r.Item, slot); err != nil {
		return err
	}
	a.lastText = text
	a.mapped, a.tablet = nil, nil
	a.wear(slot, r.Item)
	return a.refresh() // the item on screen now competes with this one
}

func (a *App) move(slot string) error {
	p := a.placed
	if p == nil || !contains(p.Options, slot) {
		return errors.New("there's nothing to move")
	}
	it := a.S.Worn[p.Slot]
	delete(a.scanned, p.Slot)
	a.S.Worn = maps.Clone(p.before)
	before := p.before
	a.wear(slot, it)
	a.placed.before = before
	return a.refresh()
}

// twin says you wear the same ring on the other hand too.
func (a *App) twin() error {
	p := a.placed
	if p == nil || len(p.Options) == 0 {
		return errors.New("there's nothing to copy")
	}
	a.wear(p.Options[0], a.S.Worn[p.Slot])
	return a.refresh()
}

func (a *App) undo() {
	if a.placed != nil {
		a.S.Worn = a.placed.before
		delete(a.scanned, a.placed.Slot)
		a.placed = nil
		a.refresh()
	}
}

func (a *App) takeOff(slot string) {
	delete(a.S.Worn, slot)
	delete(a.scanned, slot)
	a.placed = nil
	a.refresh()
}

// refresh judges the shown item again after what you wear has changed.
func (a *App) refresh() error {
	if a.last == nil {
		return nil
	}
	r, err := a.judge(a.last.Item)
	if err == nil {
		a.last = r
	}
	return err
}

// wornView is one slot of the gear overview.
type wornView struct {
	Slot, Name, Rarity string
	Score              int
	Lines              []Line
	Note               string    // why nothing goes here
	Now                *slotGain `json:",omitempty"` // what an ordinary find would do here
	Basic              bool      // everyone fills these. The others, such as a second weapon set, may well be empty
}

var slotOrder = []string{set1Main, set1Off, "Main hand, weapon set 2", "Off hand, weapon set 2", "Helmet", "Body armour", "Gloves", "Boots",
	"Belt", "Amulet", "Left ring", "Right ring", "Extra ring", "Life flask", "Mana flask", "Charm 1", "Charm 2", "Charm 3"}

// gearOverview lists every slot a character has, with what you wear there and how well it fits.
func (a *App) gearOverview() []wornView {
	i := a.stageIndex()
	if i < 0 {
		return nil
	}
	st := a.S.Build.Stages[i]
	c := bench{a.S.Build, i, a.S.Worn, a.level(), newProfile(a.S.Build, i, a.S.Worn, a.level()), nil}
	out := []wornView{}
	for _, slot := range slotOrder {
		var guide *Gear
		for k := range st.Gear {
			if st.Gear[k].Slot == slot {
				guide = &st.Gear[k]
			}
		}
		w, worn := a.S.Worn[slot]
		extra := strings.HasSuffix(slot, "set 2") || slot == "Extra ring" || strings.HasPrefix(slot, "Charm")
		if extra && guide == nil && !worn {
			continue
		}
		v := wornView{Slot: slot, Basic: !extra, Now: a.slotNow(slot)}
		if worn {
			v.Name, v.Rarity = w.Name, w.Rarity
			v.Score, v.Lines = c.wornScore(w, slot)
		} else if held, ok := a.S.Worn[otherHand(slot)]; ok && strings.HasPrefix(slot, "Off hand") && needsBothHands(held) && itemClasses[held.Class] != "bow" {
			v.Note = "Both hands hold your main weapon"
		}
		out = append(out, v)
	}
	return out
}

func (c bench) wornScore(it Item, slot string) (int, []Line) {
	gear, _ := c.choices(it, itemClasses[it.Class])
	var best *ItemReport
	for _, g := range gear {
		if r := c.fit(it, g); best == nil || g.Slot == slot || best.slotKey != slot && r.Score > best.Score {
			best = r
		}
	}
	if best == nil { // the guide has no use for this kind of item
		score, lines, _ := c.p.statScore(it, nil, progress(c.b.Stages[c.i], c.level))
		return max(1, min(score/2, 100)), lines
	}
	return max(1, min(best.Score, 100)), best.all
}
