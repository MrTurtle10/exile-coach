package main

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// treeMap is data/treemap.json, written by tools/build_tree.py. See there for what the numbers mean.
type treeMap struct {
	Asc  []string          `json:"asc"`
	Same map[string]string `json:"same"`
	N    [][]int           `json:"n"`
	E    [][]int           `json:"e"`
}

// The last answer of GET /tree. It only changes with the class of the guide.
var treeCache struct {
	sync.Mutex
	key  string
	body []byte
}

// treeJSON is the shape of the tree, with every point's name and stats as the given class sees them.
func treeJSON(class, ascendancy string) ([]byte, error) {
	key := class + "|" + ascendancy
	treeCache.Lock()
	defer treeCache.Unlock()
	if treeCache.key == key && treeCache.body != nil {
		return treeCache.body, nil
	}
	b, err := files.ReadFile("data/treemap.json")
	if err != nil {
		return nil, err
	}
	var t treeMap
	if err = json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	shown := ascendancy
	if s, ok := t.Same[shown]; ok {
		shown = s
	}
	mine := 0 // which ascendancy the page draws in the middle. 0 is none
	for i, n := range t.Asc {
		if n == shown {
			mine = i + 1
		}
	}
	text, start := make([][2]string, len(t.N)), -1
	for i, n := range t.N {
		if len(n) > 4 && n[4] != mine {
			continue // never drawn
		}
		id := strconv.Itoa(n[0])
		name, stats := passiveFor(id, class, ascendancy)
		p := passives[id]
		if p.Kind == "attribute" {
			name, stats = "Attribute", []string{"+5 to Strength, Dexterity or Intelligence"}
		}
		if len(p.Start) > 0 {
			name, stats = "Start: "+strings.Join(p.Start, " and "), nil
			if p.Ascend == "" && contains(p.Start, class) {
				start = i
			}
		}
		text[i] = [2]string{name, strings.Join(stats, "\n")}
	}
	body, err := json.Marshal(obj{"n": t.N, "e": t.E, "t": text, "mine": mine, "start": start})
	if err == nil {
		treeCache.key, treeCache.body = key, body
	}
	return body, err
}

// tree serves the still part of the tree picture once, so the state that is pushed all the time stays small.
func (a *App) tree(w http.ResponseWriter, r *http.Request) {
	class, asc := "", ""
	a.mu.Lock()
	if b := a.S.Build; b != nil {
		class, asc = b.Class, b.Ascendancy
	}
	a.mu.Unlock()
	body, err := treeJSON(class, asc)
	if err != nil {
		http.Error(w, "no tree", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // the page keeps it, and it changes with the guide
	w.Write(body)
}

// early lists points you hold that only a later stage of the guide uses, so the picture can show them as taken.
func (a *App) early() (out []string) {
	i := a.stageIndex()
	if i < 0 {
		return
	}
	s, skip := a.S.Build.Stages[i], map[string]bool{}
	for _, l := range [][]string{s.Main, s.Set1, s.Set2, s.Ascend, a.refunds()} {
		for _, id := range l {
			skip[id] = true
		}
	}
	for _, m := range []map[string]bool{a.alloc, a.S.Fixed} {
		for id := range m {
			if a.has(id) && !skip[id] && len(passives[id].Start) == 0 {
				skip[id] = true
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return
}
