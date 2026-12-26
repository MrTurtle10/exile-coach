package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRealNumbers asks the packed calculator about a character of the app. It needs a Lua, as TestRealEngine does.
func TestRealNumbers(t *testing.T) {
	if os.Getenv("EC_LUA") == "" {
		t.Skip("set EC_LUA to run the real calculator")
	}
	a := ready(t)
	defer a.sums.engine.Stop()
	go a.keepCount()
	wait := func(what string, ok func() bool) {
		t.Helper()
		for range 400 {
			a.mu.Lock()
			good, p := ok(), a.sums.problem
			a.mu.Unlock()
			if p != "" {
				t.Fatal(what, p)
			}
			if good {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("no answer for ", what)
	}
	ring := "Item Class: Rings\nRarity: Magic\nIron Ring\n--------\nItem Level: 10\n--------\n+25 to maximum Life\n"
	if _, err := a.do(request{Action: "put", ID: "Left ring", Text: ring}); err != nil {
		t.Fatal(err)
	}
	a.do(request{Action: "item", Text: "Item Class: Rings\nRarity: Rare\nGrim Loop\nIron Ring\n--------\nItem Level: 10\n--------\n40% increased Chaos Damage\n40% increased Damage\n"})
	wait("the item", func() bool { return a.last != nil && len(a.last.Damage) > 0 })
	t.Log(a.last.Slot, a.last.Swap, a.last.Damage, a.last.Watch, a.last.Numbers)
	a.do(request{Action: "looking", On: true})
	wait("the totals", func() bool { return a.sums.numbers != nil })
	for _, s := range a.sums.numbers.Skills {
		if s.DPS != nil {
			t.Log(s.Name, *s.DPS)
		}
	}
	t.Log(a.sums.numbers.Stats, a.sums.numbers.Warnings, a.sums.points)
	for _, p := range a.priorities() {
		t.Log(p)
	}
	if code, err := a.do(request{Action: "export"}); err != nil || len(code.(string)) < 100 {
		t.Error("export", err)
	}
}

func ready(t *testing.T) *App {
	a := newApp(t.TempDir())
	raw, err := os.ReadFile(filepath.Join("testdata", "example.coach.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseBuildFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	a.setBuild(b)
	a.heroes["Tester"] = &Hero{Name: "Tester", Class: b.Class, Level: 20}
	a.S.Hero, a.act = "Tester", 2
	for _, id := range b.Stages[a.stageIndex()].Main {
		if len(a.S.Fixed) < 15 {
			a.S.Fixed[id] = true
		}
	}
	return a
}
