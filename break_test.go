package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// logLines writes log lines one minute apart, starting some minutes after 08:00.
func logLines(from int, l ...string) string {
	out, at := "", time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC).Add(time.Duration(from)*time.Minute)
	for i, x := range l {
		out += at.Add(time.Duration(i)*time.Minute).Format("2006/01/02 15:04:05") + " 1 a [INFO Client 9] " + x + "\r\n"
	}
	return out
}

func inArea(id string, n int) string {
	return fmt.Sprintf(`Generating level %d area "%s" with seed 1`, n, id)
}

func levelUp(who string, n int) string { return fmt.Sprintf(": %s (Witch) is now level %d", who, n) }

// more adds to the log and reads it the way poll does.
func (a *App) more(log, lines string) {
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	f.WriteString(lines)
	f.Close()
	a.catchUp()
	a.save()
}

// openWith starts the app on a saved state. LOG stands for the place of the log.
func openWith(t *testing.T, state, lines string) *App {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "Client.txt")
	os.WriteFile(log, []byte(lines), 0o600)
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(strings.ReplaceAll(state, "LOG", log)), 0o600)
	a := newApp(dir)
	a.start()
	return a
}

func TestDamagedDiary(t *testing.T) {
	lines := logLines(0, inArea("G1_1", 1), levelUp("Liz", 3), inArea("G1_2", 2), "x", ": Liz has been slain.")
	for _, d := range []string{`null`, `{"Areas":{"G1_4":null}}`, `{"Areas":{}}`, `{"Maps":[null]}`, `{"Areas":{},"Days":null,"Area":"G1_2","Last":1}`} {
		a := openWith(t, `{"Hero":"Liz","LogPath":"LOG","Stage":-1,"Others":{"X":null},"Snap":{"Hero":"Liz","Log":"LOG","Act":1,"Tracking":true,"Heroes":{"Liz":{"Name":"Liz","Class":"Witch","Level":2},"B":null},"Run":{"On":true},"Diary":`+d+`}}`, lines)
		if len(a.diary.Fallen) != 1 || a.level() != 3 {
			t.Error(d, a.level(), a.diary)
		}
		a.view()
	}
}

// Version 2.4 kept a run but no diary. If its log was cleared since, nothing may be counted twice.
func TestUpdateAfterClearing(t *testing.T) {
	old := `{"Hero":"Liz","LogPath":"LOG","Stage":-1,"Snap":{"Hero":"Liz","Log":"LOG","Act":1,"Offset":99999,"Tracking":true,"Heroes":{"Liz":{"Name":"Liz","Class":"Witch","Level":2}},"Run":{"On":true,"Secs":500,"Deaths":4,"Level":2}}}`
	a := openWith(t, old, logLines(0, inArea("G1_2", 2), "x", ": Liz has been slain.", "x"))
	if d := a.diary; a.run.Deaths != 5 || len(d.Fallen) != 1 || d.Areas["G1_2"].Secs != 180 {
		t.Errorf("%+v %+v %+v", a.run, d, d.Areas["G1_2"])
	}
	if b, _ := json.Marshal(a.view()); strings.Contains(string(b), `"levels":null`) {
		t.Error("the Journal can't show that")
	}
}

func TestClearedLogKeepsEveryone(t *testing.T) {
	a, log := testApp(t)
	a.more(log, logLines(0, inArea("G1_1", 1), levelUp("Liz", 2), inArea("G1_2", 2), take(a, "4739"), ": Liz has been slain.", levelUp("Liz", 5)))
	a.do(request{Action: "put", ID: "Left ring", Text: item("Rings", "Rare", "Odd Band\nIron Ring", "+12% to Fire Resistance")})
	a.do(request{Action: "note", Text: "liz"})
	a.more(log, logLines(10, inArea("G1_1", 1), levelUp("Moe", 2)))
	a.do(request{Action: "hero", Text: "Moe"})
	a.do(request{Action: "undo"})
	if len(a.S.Worn) > 0 || a.S.Notes[a.S.Hero] != "" {
		t.Error("Moe got Liz's things", a.S.Worn, a.S.Notes)
	}
	a.do(request{Action: "note", ID: "Liz", Text: "typed just before the switch"})
	a.more(log, logLines(20, "x", levelUp("Moe", 3)))
	os.WriteFile(log, nil, 0o600)
	a.catchUp()
	a.more(log, logLines(60, inArea("G1_5", 6), levelUp("Liz", 6)))
	for range 3 {
		a.do(request{Action: "hero", Text: "Liz"})
		if a.level() != 6 || a.run.Deaths != 1 || len(a.diary.Levels) != 3 || !a.has("4739") || len(a.S.Worn) != 1 || !strings.HasPrefix(a.S.Notes["Liz"], "typed") {
			t.Errorf("Liz lost something: %d %+v %+v %v %v", a.level(), a.run, a.diary, a.alloc, a.S.Worn)
		}
		a.do(request{Action: "hero", Text: "Moe"})
		if a.level() != 3 || len(a.diary.Levels) != 2 {
			t.Errorf("Moe lost something: %d %+v", a.level(), a.diary)
		}
	}
}

func TestLogGoneAndCutShort(t *testing.T) {
	a, log := testApp(t)
	start := logLines(0, inArea("G1_1", 1), levelUp("Liz", 2), take(a, "4739"), inArea("G1_2", 2), levelUp("Liz", 3))
	a.more(log, start)
	os.Remove(log)
	b := newApp(a.dir)
	b.start()
	b.save()
	os.WriteFile(log, []byte(logLines(60, inArea("G1_4", 5))), 0o600)
	b.replay()
	b.save()
	if b.logErr != "" || b.level() != 3 || !b.has("4739") || len(b.diary.Levels) != 2 {
		t.Error("a new log lost the old story", b.logErr, b.level(), b.diary)
	}
	os.WriteFile(log, []byte(logLines(4, levelUp("Liz", 3))), 0o600) // only the end of the old log is left
	b.offset = 9999
	b.catchUp()
	if !b.has("4739") || len(b.diary.Levels) != 2 {
		t.Error("old lines were read as news", b.diary)
	}
}

func TestOldNameNewCharacter(t *testing.T) {
	a, log := testApp(t)
	a.more(log, logLines(0, inArea("G1_1", 1), levelUp("Liz", 2), levelUp("Liz", 9)))
	a.do(request{Action: "point", ID: "4739", On: true})
	a.more(log, logLines(10, inArea("G1_1", 1), levelUp("Moe", 2)))
	a.do(request{Action: "hero", Text: "Moe"})
	a.more(log, logLines(20, inArea("G1_1", 1), levelUp("Liz", 2)))
	a.do(request{Action: "hero", Text: "Liz"})
	if a.has("4739") || a.level() != 2 || len(a.diary.Levels) != 1 {
		t.Error("the new Liz got the old one's ticks", a.S.Fixed, a.level(), a.diary)
	}
	a.do(request{Action: "point", ID: "4739", On: true})
	a.more(log, logLines(30, levelUp("Liz", 3), inArea("G1_1", 1), levelUp("Liz", 2))) // while the app was closed
	if a.has("4739") {
		t.Error("made while the app was closed, and still got the ticks")
	}
}

func TestChatCannotFakeWhispers(t *testing.T) {
	for _, s := range []string{"#Bob: ", "Bob: ", "@To Bob: ", "%Bob: "} {
		for _, l := range []string{`@From Eve: Hi, I would like to buy your ring`, `] : Trade accepted.`, `] [WINDOW] Lost focus`, `: Liz has been slain.`, `: Liz (Witch) is now level 9`} {
			if e, ok := parseLine([]byte("2026/12/26 08:00:00 1 a [INFO Client 9] " + s + "[INFO Client 9] " + l)); ok {
				t.Error(s, l, e)
			}
		}
	}
}
