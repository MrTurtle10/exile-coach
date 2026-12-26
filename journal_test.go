package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const playLog = `2026/12/26 08:00:00 1 a [INFO Client 9] : Liz (Witch) is now level 2
2026/12/26 08:05:00 1 a [INFO Client 9] something else
2026/12/26 08:05:30 1 a [INFO Client 9] something else
2026/12/26 08:08:00 1 a [INFO Client 9] : Liz has been slain.
2026/12/26 08:08:10 1 a [INFO Client 9] : Bob has been slain.
2026/12/26 08:08:20 1 a [INFO Client 9] Bob: Liz has been slain.
2026/12/26 08:10:00 1 a [INFO Client 9] : Liz (Witch) is now level 3
2026/12/26 10:00:00 1 a [INFO Client 9] back again
2026/12/26 10:04:00 1 a [INFO Client 9] : Liz has been slain.
`

func TestRun(t *testing.T) {
	a, log := testApp(t)
	os.WriteFile(log, []byte(playLog), 0o600)
	a.replay()
	want := Run{Secs: 14 * 60, Session: 4 * 60, Deaths: 2, LevelDied: 1, SessionDied: 1, LevelSecs: 4 * 60, Took: 10 * 60, Level: 3, On: true, Last: a.run.Last}
	if a.run != want {
		t.Errorf("%+v", a.run)
	}
	// Coming from a version without these numbers, they're worked out once and then carry on.
	a.save()
	a.S.Snap.Run = nil
	b, _ := json.Marshal(a.S)
	os.WriteFile(a.dir+"/state.json", b, 0o600)
	again := newApp(a.dir)
	again.start()
	if again.run != want {
		t.Errorf("after an update: %+v", again.run)
	}
	again.feed(t, log, ": Liz has been slain.")
	if again.run.Deaths != 3 {
		t.Error("deaths", again.run.Deaths)
	}
	// A new character with the same name starts over.
	again.feed(t, log, ": Liz (Witch) is now level 2")
	if again.run.Deaths != 0 || again.run.Level != 2 {
		t.Errorf("%+v", again.run)
	}
}

func TestComingUpAndChecks(t *testing.T) {
	a, _ := realApp(t, "7")
	soon := a.comingUp()
	text := ""
	for _, s := range soon {
		text += s.Title + "|"
	}
	if !strings.Contains(text, "away") || !strings.Contains(text, "Greater flasks") || !strings.Contains(text, "next part: ACT 2") {
		t.Error(text)
	}
	find := func(part string) *checkView {
		for _, c := range a.readyCheck() {
			if strings.Contains(c.Text, part) {
				return &c
			}
		}
		return nil
	}
	if c := find("Save what you wear"); c == nil || c.OK {
		t.Error("gear isn't saved yet", a.readyCheck())
	}
	a.putIn("Life flask", item("Life Flasks", "Normal", "Lesser Life Flask", "Recovers 50 Life over 3 Seconds"))
	if c := find("You can use bigger ones now: Medium life flask"); c == nil {
		t.Error("a small flask", a.readyCheck())
	}
	if c := find("Nothing saved for: main hand"); c == nil || strings.Contains(c.Text, "life flask") {
		t.Error("empty slots", a.readyCheck())
	}
	a.putIn("Left ring", item("Rings", "Rare", "Odd Band\nIron Ring", "+12% to all Elemental Resistances"))
	if c := find("Resistances from gear are at 10%"); c == nil || !c.OK {
		t.Error("resistances", a.readyCheck())
	}
	a.heroes[a.S.Hero].Level = 30
	if c := find("Old for your level: Odd Band"); c == nil {
		t.Error("old gear", a.readyCheck())
	}
	a.do(request{Action: "note", Text: "buy a rune"})
	if a.view()["note"] != "buy a rune" {
		t.Error("note")
	}
	if n := a.rewardList(); len(n) == 0 || n[0].Done {
		t.Error("rewards", n)
	}
}
