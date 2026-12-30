package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// When Windows guards the game's folder, the file waits in the app's folder until the player copies it or allows the app.
func TestHeldFiles(t *testing.T) {
	a := craftApp(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	game := filepath.Join(home, "Documents", "My Games", "Path of Exile 2")
	os.MkdirAll(filepath.Join(game, "BuildPlanner"), 0o755)
	a.S.Build.Name = "Test"
	files := map[string]string{"filter": filepath.Join(game, ownFilter), "planner": filepath.Join(game, "BuildPlanner", "Exile Coach - Test.build")}
	for kind, path := range files {
		state := func() (made bool, held int) {
			a.heldAt, a.filtersAt = time.Time{}, time.Time{}
			v := a.view()
			if kind == "filter" {
				made = v["filter"].(obj)["made"].(bool)
			} else {
				made = v["planner"].(obj)["saved"].(bool)
			}
			return made, len(v["held"].(obj))
		}
		os.Mkdir(path, 0o755) // nothing can be written over a folder, also not by root
		if out, err := a.do(request{Action: kind}); err != nil || out != "held" {
			t.Fatal(kind, out, err)
		}
		if made, held := state(); made || held != 1 {
			t.Error(kind, "blocked:", made, held)
		}
		if _, err := a.do(request{Action: "held", ID: kind}); err != nil {
			t.Error(kind, err)
		}
		a.save()
		if b := newApp(a.dir); b.S.Held[kind].Path != path {
			t.Error(kind, "forgotten after a restart")
		}
		os.Remove(path)
		raw, err := os.ReadFile(a.S.Held[kind].Copy)
		if err != nil || len(raw) == 0 {
			t.Fatal(kind, err)
		}
		os.WriteFile(path, append([]byte("old"), raw...), 0o644)
		if made, held := state(); made || held != 1 {
			t.Error(kind, "an older file is there:", made, held)
		}
		copied := a.S.Held[kind].Copy
		os.WriteFile(path, raw, 0o644)
		if made, held := state(); !made || held != 0 {
			t.Error(kind, "copied by hand:", made, held)
		}
		if _, err := os.Stat(copied); err == nil {
			t.Error(kind, "left the copy behind")
		}
		// allowed after all: the next try goes straight through
		os.Remove(path)
		os.Mkdir(path, 0o755)
		a.do(request{Action: kind})
		os.Remove(path)
		if out, err := a.do(request{Action: kind}); err != nil || out == "held" {
			t.Error(kind, "allowed:", out, err)
		}
		if made, held := state(); !made || held != 0 {
			t.Error(kind, "saved:", made, held)
		}
	}
	live := func() (bool, bool) {
		a.filtersAt = time.Time{}
		v := a.filterState()
		return v["live"].(bool), v["before"].(bool)
	}
	if on, before := live(); on || before {
		t.Error("nobody turned it on yet")
	}
	a.do(request{Action: "filterlive"})
	if on, _ := live(); !on {
		t.Error("it's on now")
	}
	a.do(request{Action: "filter", On: true})
	if on, before := live(); on || !before {
		t.Error("a new one has to be loaded again:", on, before)
	}
	if _, err := a.do(request{Action: "held", ID: "filter"}); err == nil || !strings.Contains(err.Error(), "nothing left") {
		t.Error(err)
	}
}
