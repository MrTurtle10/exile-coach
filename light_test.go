package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The app runs next to a heavy game, so it must stay quiet when nothing changed, and never miss a change.

func TestSaveOnlyChanges(t *testing.T) {
	a := newApp(t.TempDir())
	file := filepath.Join(a.dir, "state.json")
	a.save()
	os.Remove(file)
	a.save()
	if _, err := os.Stat(file); err == nil {
		t.Error("the same state was written twice")
	}
	a.S.Voice = !a.S.Voice
	a.save()
	if b := newApp(a.dir); b.S.Voice != a.S.Voice {
		t.Error("a change was not saved")
	}
}

func TestPushOnlyChanges(t *testing.T) {
	a := newApp(t.TempDir())
	page := make(chan string, 1)
	a.clients[page] = true
	a.push()
	a.push()
	if <-page; len(page) != 0 {
		t.Error("the same state was sent twice")
	}
	page <- "the page is slow"
	a.S.Mini = true
	a.push() // gets lost
	<-page
	a.push()
	if len(page) != 1 {
		t.Fatal("a page that missed the state never got it")
	}
	if <-page; len(page) != 0 {
		t.Error("too many")
	}
	if _, err := a.do(request{Action: "mini", On: true}); err != nil || len(page) != 1 {
		t.Error("an action without effect must still redraw the page", err)
	}
}

func TestLongLogLines(t *testing.T) {
	log := filepath.Join(t.TempDir(), "Client.txt")
	at := "2026/12/26 08:00:00 1 a [INFO Client 9] "
	text := at + strings.Repeat("x", 200000) + "\n" + at + ": Hero (Witch) is now level 7\r\n" + at + ": Hero (Wit"
	os.WriteFile(log, []byte(text), 0o600)
	ev, off, err := readLog(log, 0)
	if err != nil || off != int64(strings.LastIndex(text, "\n")+1) || len(ev) != 2 || ev[1].a != "Hero" || ev[1].n != 7 {
		t.Error(ev, off, err)
	}
}

func TestGuideFilesNoticed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a := newApp(t.TempDir())
	a.S.Build = &Build{Name: "old"}
	a.wantLink, a.wantFrom = "https://mobalytics.gg/x", time.Now().Add(-time.Minute)
	a.lookForGuide()
	os.Mkdir(filepath.Join(home, "Downloads"), 0o700)
	os.WriteFile(filepath.Join(home, "Downloads", "guide.html"), []byte("not yet complete"), 0o600)
	a.lookForGuide()
	if !strings.Contains(a.wantNote, "guide.html") {
		t.Error("a new page was not noticed:", a.wantNote)
	}
}
