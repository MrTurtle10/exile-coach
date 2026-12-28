package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// oops remembers the last few problems for the problem report.
func (a *App) oops(err string) {
	line := time.Now().Format("15:04") + " " + err
	if n := len(a.errs); err == "" || n > 0 && strings.HasSuffix(a.errs[n-1], " "+err) {
		return
	}
	a.errs = last(append(a.errs, line), 10)
}

var (
	homeName = regexp.MustCompile(`(?i)([\\/](?:Users|home)[\\/]+)[^\\/"\r\n]+`)
	folders  = regexp.MustCompile(`(?:\b[A-Za-z]:|\\)[\\/]{1,2}(?:[^\\/:*?"<>|\r\n]+[\\/]+)*`)
	unixPath = regexp.MustCompile(`(^|[\s"'(])/(?:[^/\s"]+/)+`)
)

// scrub takes out folders, the PC's user name and character names.
func (a *App) scrub(s string) string {
	s = homeName.ReplaceAllString(s, "${1}(you)")
	s = folders.ReplaceAllString(s, `…\`)
	s = unixPath.ReplaceAllString(s, "${1}…/")
	names := []string{os.Getenv("USERNAME"), os.Getenv("USER"), a.S.Hero, a.newHero}
	if u, err := user.Current(); err == nil {
		names = append(names, u.Name, filepath.Base(strings.ReplaceAll(u.Username, `\`, "/")))
	}
	if home, err := os.UserHomeDir(); err == nil {
		names = append(names, filepath.Base(home))
	}
	for n := range a.heroes {
		names = append(names, n)
	}
	for n := range a.S.Others {
		names = append(names, n)
	}
	for _, n := range names {
		if len(n) > 1 {
			s = replaceWord(s, n, "(name)")
		}
	}
	return s
}

func replaceWord(s, word, with string) string {
	re := regexp.MustCompile(`(?i)(^|[^\pL\pN_])` + regexp.QuoteMeta(word) + `($|[^\pL\pN_])`)
	for i := 0; i < 2; i++ { // twice, because neighbours share the character between them
		s = re.ReplaceAllString(s, "${1}"+with+"${2}")
	}
	return s
}

// report describes the app for whoever looks into a problem. The player reads it first and sends it
// themselves. browser and page come from the page: the browser's own name, and errors in the page.
func (a *App) report(browser, page string) string {
	yes := func(on bool) string { return map[bool]string{true: "on", false: "off"}[on] }
	size := a.S.TextSize
	if size == "" {
		size = "normal"
	}
	solid := a.S.Glass
	if solid == 0 {
		solid = 100
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "Exile Coach %s\n%s\nBrowser: %s\n", version, systemName(), browser)
	fmt.Fprintf(b, "Settings: one-key checks %s, voice %s, on top %s, tuck away %s, calculator %s, mini %s, text %s, window %d%% solid\n",
		yes(a.S.OneKey), yes(a.S.Voice), yes(a.S.OnTop), yes(a.S.Tuck), yes(!a.S.NoNumbers), yes(a.S.Mini), size, solid)
	fmt.Fprintf(b, "Keys: %s\n", strings.Join(a.keys(), ", "))
	guide := "none"
	if a.S.Build != nil {
		guide = fmt.Sprintf("%s %s, %d parts, part %d", a.S.Build.Class, a.S.Build.Ascendancy, len(a.S.Build.Stages), a.stageIndex()+1)
	}
	fmt.Fprintf(b, "Guide: %s\nLevel %d, act %d, maps %s, %d items saved\n", guide, a.level(), a.act, yes(a.endgame), len(a.S.Worn))
	list := func(title string, lines ...string) {
		text := strings.TrimSpace(strings.Join(lines, "\n"))
		if text == "" {
			text = "none"
		}
		fmt.Fprintf(b, "\n%s:\n%s\n", title, text)
	}
	list("Game log", a.logErr)
	list("Keys that don't work", a.keyErrs...)
	list("Last problems", append(append([]string{}, a.errs...), page)...)
	list("Damage calculator", a.sums.problem)
	for _, f := range a.S.Flags {
		list(fmt.Sprintf("Marked as wrong on %s, level %d, %s", f.At, f.Level, f.Guide), "Answer: "+f.Answer, f.Reason, "Player: "+f.Note, f.Item)
	}
	if f, err := os.Stat(filepath.Join(a.dir, "engine.log")); err == nil {
		raw, _ := os.ReadFile(filepath.Join(a.dir, "engine.log"))
		list("Its last crash, "+f.ModTime().Format("2006-01-02 15:04"), strings.ToValidUTF8(string(raw[max(0, len(raw)-2000):]), ""))
	}
	return a.scrub(strings.ReplaceAll(b.String(), "\r", ""))
}
