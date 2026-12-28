package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Checked is an item you checked, kept so you can compare several finds before you pick one.
type Checked struct {
	ID                     int64 // when it was checked
	Raw, Name, Rarity      string
	Slot, Word, Hero       string
	Against                string // what it was compared with
	Value                  float64
	Better                 string `json:",omitempty"` // what it would add now, when a pinned find has become the better one
	Known, Counted, Pinned bool   // Known: there is a value. Counted: it comes from the calculator
}

// Flagged is an answer the player says is wrong, with what's needed to find out why.
type Flagged struct {
	Item, Answer, Reason, Note, Guide string
	Level                             int
	At                                string
}

const mostChecked, mostPinned = 20, 8

// noteCheck puts a new check on top of the list.
func (a *App) noteCheck(r *ItemReport) {
	c := Checked{ID: time.Now().UnixNano(), Raw: r.Item.Raw, Hero: a.S.Hero}
	if i := a.checkedAt(r.Item.Raw); i >= 0 {
		c.Pinned = a.S.Checked[i].Pinned
		a.S.Checked = slices.Delete(a.S.Checked, i, i+1)
	}
	a.S.Checked = slices.Insert(a.S.Checked, 0, c)
	for i := len(a.S.Checked) - 1; i > 0 && len(a.S.Checked) > mostChecked; i-- {
		if !a.S.Checked[i].Pinned {
			a.S.Checked = slices.Delete(a.S.Checked, i, i+1)
		}
	}
}

func (a *App) checkedAt(raw string) int {
	return slices.IndexFunc(a.S.Checked, func(c Checked) bool { return c.Raw == raw && c.Hero == a.S.Hero })
}

// noteAnswer keeps the list in step with the answer on screen.
func (a *App) noteAnswer(r *ItemReport) {
	i := a.checkedAt(r.Item.Raw)
	if i < 0 || r.Item.Raw == "" {
		return
	}
	c := &a.S.Checked[i]
	c.Name, c.Rarity, c.Slot, c.Against, c.Word = r.Item.Name, r.Item.Rarity, plainSlot(r.Slot), r.Wears, ""
	switch {
	case r.same:
		c.Word = "Wearing"
	case r.Fate != nil:
		c.Word = r.Fate.Word
	}
	c.Known, c.Counted, c.Value = r.CanWear && !r.same, r.counted != "" && !r.Counting && !r.failed, float64(r.Score-r.Equipped)
	if c.Counted {
		c.Value = r.edge
	}
}

type checkedView struct {
	ID, Name, Rarity, Slot, Word string
	Better                       string
	Value                        float64
	Pinned, Now, Counted         bool
	Best                         int // this is the best of so many finds for the same place
}

// checkedList is what the page shows. Two finds are only ranked when both were compared with the same item, in the same way.
func (a *App) checkedList() []checkedView {
	out := []checkedView{}
	var mine []Checked
	for _, c := range a.S.Checked {
		if c.Hero == a.S.Hero && c.Name != "" {
			mine = append(mine, c)
		}
	}
	slices.SortStableFunc(mine, func(x, y Checked) int { return btoi(y.Pinned) - btoi(x.Pinned) })
	for _, c := range mine {
		v := checkedView{ID: strconv.FormatInt(c.ID, 10), Name: c.Name, Rarity: c.Rarity, Slot: c.Slot, Word: c.Word, Pinned: c.Pinned, Counted: c.Counted, Better: c.Better, Value: tidy(c.Value), Now: a.last != nil && a.last.Item.Raw == c.Raw}
		if c.Known {
			best, n := true, 0
			for _, o := range mine {
				if o.Known && o.Slot == c.Slot && o.Against == c.Against && o.Counted == c.Counted {
					n++
					best = best && (o.Value < c.Value || o.Value == c.Value && o.ID <= c.ID)
				}
			}
			if best && n > 1 {
				v.Best = n
			}
		}
		out = append(out, v)
	}
	return out
}

func btoi(on bool) int {
	if on {
		return 1
	}
	return 0
}

// onChecked does what the buttons in the list ask for.
func (a *App) onChecked(action, id string) (tab string, err error) {
	i := slices.IndexFunc(a.S.Checked, func(c Checked) bool { return strconv.FormatInt(c.ID, 10) == id })
	if action == "forgetall" {
		a.S.Checked = slices.DeleteFunc(a.S.Checked, func(c Checked) bool { return !c.Pinned && c.Hero == a.S.Hero })
		return "", nil
	}
	if i < 0 {
		return "", errors.New("that item is no longer in the list")
	}
	switch c := &a.S.Checked[i]; action {
	case "again":
		return a.check(c.Raw)
	case "pin":
		pinned := 0
		for _, o := range a.S.Checked {
			pinned += btoi(o.Pinned)
		}
		if !c.Pinned && pinned >= mostPinned {
			return "", fmt.Errorf("you can pin %d items at most. Unpin one first", mostPinned)
		}
		c.Pinned = !c.Pinned
	}
	return "", nil
}

// flag remembers a wrong answer. It stays on this PC, and the problem report includes it.
func (a *App) flag(note string) error {
	r := a.last
	if r == nil {
		return errors.New("check an item first")
	}
	x := Flagged{Item: r.Item.Raw, Answer: r.Swap + " " + r.Verdict, Reason: r.Reason, Note: note[:min(len(note), 500)], Level: a.level(), At: time.Now().Format("2006-01-02")}
	x.Note = strings.ToValidUTF8(x.Note, "")
	if r.Fate != nil {
		x.Answer += " " + r.Fate.Word
	}
	x.Answer = strings.TrimSpace(x.Answer)
	if b := a.S.Build; b != nil {
		x.Guide = b.Class + " " + b.Ascendancy + ", " + b.Stages[a.stageIndex()].Title
	}
	a.S.Flags = slices.DeleteFunc(a.S.Flags, func(f Flagged) bool { return f.Item == x.Item })
	a.S.Flags = last(append(a.S.Flags, x), 10)
	return nil
}

func (a *App) isFlagged() bool {
	return a.last != nil && slices.ContainsFunc(a.S.Flags, func(f Flagged) bool { return f.Item == a.last.Item.Raw })
}

// backup writes everything the app remembers to a file in Documents.
func (a *App) backup() (string, error) {
	a.save()
	dir, err := documentsFolder()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(a.S)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "Exile Coach backup "+time.Now().Format("2006-01-02 1504")+".json")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New("I couldn't open your Documents folder")
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return "", errors.New("I couldn't save the backup in your Documents folder")
	}
	return path, nil
}

// bringBack puts a backup in place of what the app remembers now, which stays in state.before-restore.json.
func (a *App) bringBack(text string) error {
	s := Saved{Stage: -1, Voice: true, OnTop: true}
	if err := json.Unmarshal([]byte(text), &s); err != nil || s.Version == "" {
		return errors.New("that isn't an Exile Coach backup")
	}
	if s.Build != nil && len(s.Build.Stages) == 0 {
		return errors.New("that backup is damaged")
	}
	if newer(s.Version, version) {
		return errors.New("that backup is from a newer version. Update the app first")
	}
	a.save()
	if b, err := json.Marshal(a.S); err != nil || os.WriteFile(filepath.Join(a.dir, "state.before-restore.json"), b, 0o600) != nil {
		return errors.New("I couldn't keep a copy of what you have now, so I changed nothing")
	}
	keys, log := a.S.Keys, a.S.LogPath
	a.S = s
	a.S.Version, a.S.Keys = version, keys // Windows already gave the app these keys
	if _, err := os.Stat(a.S.LogPath); err != nil {
		a.S.LogPath, a.S.Snap = log, nil // from another PC
	}
	a.sums.forget()
	a.sums.engine.off.Store(a.S.NoNumbers)
	a.last, a.before, a.gem, a.mapped, a.tablet, a.orb, a.recap, a.placed, a.scanned, a.lastGem = nil, nil, nil, nil, nil, nil, nil, nil, nil, false
	a.fill()
	a.replay()
	setOnTop(a.S.OnTop)
	a.look()
	return nil
}
