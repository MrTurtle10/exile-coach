// Exile Coach follows a Path of Exile 2 build guide while you play.
// It reads the game's log file, and it reads the clipboard once each time you press F6.
// It goes online for two things: when the player presses Load, it asks the site of that link for the guide, and when
// they press Get the prices, it asks Grinding Gear Games for the public price list of orbs (rates.go).
// It never touches the game's memory or files, except that it saves a build file for the game's Build
// Planner and a loot filter of its own when the player asks. It sends the game nothing, unless the player turns on
// one-key checks: then each F6 or F7 press sends one Ctrl+C. The player can pick other keys (keys.go).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// errNothing is for the many spots where the game ignores Ctrl+C.
var errNothing = errors.New("the game copied nothing. Point at an item, or at the big round gem in your Skills window")

const (
	windowTitle = "Exile Coach"
	version     = "6.9.2"
	address     = "127.0.0.1:47613"
)

// Saved is what survives a restart.
type Saved struct {
	Build      *Build
	Hero       string
	LogPath    string
	Stage      int             // -1 follows your act automatically
	Fixed      map[string]bool // passives you ticked or unticked by hand
	Gems       map[string]bool
	GemsRead   bool // the levels below come from the game. Older versions let you set them by hand
	Worn       map[string]Item
	Waiting    []Item
	Visited    map[string]bool
	Voice      bool
	OnTop      bool
	Mini       bool
	OneKey     bool // F6 and F7 press Ctrl+C too
	Tuck       bool // hide the window while another program is in front of the game
	NoNumbers  bool // the damage calculator stays off
	Started    bool // the getting-started list is done or dismissed
	Snap       *Snapshot
	Cleared    bool // the log was cleared while following this character, so it no longer holds the whole story
	Others     map[string]*Kept
	Glass      int                          // how solid the window is, in percent. 0 means fully
	Version    string                       // the version that saved this last
	GemLevels  map[string]map[string]int    // how high your gems are, for each character
	GemBonus   map[string]map[string]int    // the levels your gear adds to them
	KnowsKey   bool                         // the player was told which key brings the window back
	Sockets    map[string]map[string]int    // support sockets of your skills, when you said so
	GemSeen    map[string]map[string]int    // your level when the app last saw each gem
	Notes      map[string]string            // what the player wrote down, for each character
	Newest     map[string]string            // the area each character found last, for its hints
	League     string                       // where the player trades. Empty means the current league
	UsesFilter string                       // the loot filter you said you use in the game
	Seen       string                       // the version whose news you have read
	OldTrade   bool                         // searches open on the trade site from before December 2026
	Picked     map[string]map[string]string // which attribute each character's attribute points give
	Held       map[string]heldFile          `json:",omitempty"` // files for the game that Windows kept the app from saving
	Filter     *madeFilter                  `json:",omitempty"` // the loot filter the app saved
	Planner    map[string]planned           // the Build Planner files the app saved, by file name
	Keys       []string                     // the keys for the four jobs, see keys.go. Empty means the usual ones
	GainsRead  bool                         // the log was read for permanent rewards
	Guess      string                       // a character the app picked by itself, until you say it's yours
	NotMe      []string                     // names that belong to other players
	TextSize   string                       // small, large, or empty for normal
	Checked    []Checked                    // the items checked last, newest first
	Flags      []Flagged                    // answers the player says are wrong
	NoCard     bool                         // no answer beside the mouse
	Main       map[string]string            // the skill each character calls the main one
	Goals      map[string]string            // the one thing each character works towards
	GoalWhy    map[string]string            // and why, as it was when it was pinned
	Marks      map[string]string            // waystone lines you judge yourself: "bad" or "fine"
	Places     map[string]string            // notes about areas, by character and area
	Colours    bool                         // blue and orange in place of green and red
	ShopLevel  map[string]int               // your level when you last left a town, so new things in shops are news
	Hired      map[string]int               // how many recruits you had ticked then
	Width      string                       // how close a price search stays to your item: near, wide, or empty for normal
	Orbs       map[string]Rate              `json:",omitempty"` // what orbs are worth, from the game's public hourly list
	OrbsAt     int64                        // the hour that list is for
	OrbsIn     string                       // and its league
	GameKeys   bool                         // the keys only work while the game or the app is in front
}

// Kept is what you ticked and loaded for a character you aren't playing now.
type Kept struct {
	Build                *Build
	Stage                int
	Fixed, Gems, Visited map[string]bool
	Worn                 map[string]Item
	Waiting              []Item
	Snap                 *Snapshot // what the log said so far, for when the log is cleared
	Cleared              bool
}

// Snapshot is what the app learned from the log, so a cleared log or a restart loses nothing.
type Snapshot struct {
	Hero, Log, Area, NewHero string
	Act, Seq, AreaLevel      int
	Offset                   int64
	Tracking, Endgame        bool
	Alloc, Plain             map[string]bool
	Heroes                   map[string]*Hero
	Run                      *Run
	Diary                    *Diary
}

type App struct {
	mu                sync.Mutex
	S                 Saved
	dir               string
	heroes            map[string]*Hero
	alloc             map[string]bool
	plain             map[string]bool // points taken normally, not in a weapon set
	tracking          bool
	endgame           bool
	hidden            bool            // the player hid the window with F9
	tucked            bool            // the window is hidden because another program is in front
	kept              bool            // F9 brought the window back over another program, so it stays until the player is in the game again
	lastArea          string          // the last area in the log, whoever was playing
	newHero           string          // a character that may be the player's new one
	others            map[string]bool // players who joined your area, so they aren't you
	gained            map[string]bool // the rewards ticked from the log since it was read from the start
	areaLevel, lastID int
	run               Run
	diary             *Diary
	offer             string          // the slot of the item checked last
	asking            string          // the slot of the newest of those
	offered           map[string]Item // by slot: what the app said to swap to, until you save what you wear there
	sums              counter
	through           bool      // clicks go through the window to the game
	clocked           time.Time // when the page last heard about the time played
	wrote             time.Time // when it was last saved
	update            *Release
	area              string
	act, seq          int
	offset            int64
	logErr            string
	keyErrs           []string
	keyMu             sync.Mutex // one change of a key at a time
	errs              []string   // the last problems, for the problem report
	alerts            []Alert
	last              *ItemReport
	before            *ItemReport                // the check before last, which may be waiting for something to compare with
	placed            *placement                 // the item saved last, so it can be moved or undone
	wanted            map[string]map[string]bool // stats ticked for crafting, by class of item
	scanned           map[string]bool            // slots saved in this round of "Save all my gear". Nil when that is off
	redo              bool                       // everything was saved already, so that round ends only when the player says so
	lastText          string                     // what was checked last, to notice a newer copy
	gem               *GemReport
	mapped            *MapReport // the last check was a waystone
	tablet            *TabletReport
	filterNames       []string // the player's own loot filters, read again now and then
	filterPaths       map[string]string
	filtersAt         time.Time
	heldAt            time.Time
	lowered           time.Time // when the window stopped staying on top, so the folders it opened can be seen
	filterFor         *Build    // what filterSum was worked out for
	filterHide        bool
	filterSum         string
	filterRead        *readFilterFile // the filter you use, taken apart
	filterStat        time.Time
	why               *whyView // which of its rules the last check meets
	whyFor            string
	left              *leftover // what to do with the piece you just took off
	news              []string  // what this version brought, until you have read it
	mappedAt          time.Time // when that waystone was checked
	mapUsed           bool      // and whether you've gone in
	orb               *OrbReport
	recap             *recapView
	paused            int64 // how long the last long break was, in seconds
	pausedAt          int64 // and when it ended
	lastGem           bool  // the last check was a gem, so F7 ticks it
	clients           map[chan string]bool
	lastSeen          time.Time
	wantLink          string // a guide the player is saving from their browser
	wantFrom          time.Time
	wantNote          string   // why the last saved page could not be used
	ready             []string // prepared build files next to the app
	planned           []string // .build files in the game's Build Planner folder and next to the app
	plannedAt         time.Time
	looked            string // what lookForGuide saw in the folders last time
	saved             []byte // what state.json holds
	told              string // the state the page has
}

func newApp(dir string) *App {
	a := &App{dir: dir, clients: map[chan string]bool{}, lastSeen: time.Now()}
	a.S = Saved{Stage: -1, Voice: true, OnTop: true}
	if b, err := os.ReadFile(filepath.Join(dir, "state.json")); err == nil {
		if err := json.Unmarshal(b, &a.S); err != nil {
			os.WriteFile(filepath.Join(dir, "state.damaged.json"), b, 0o600) // saving would write over it
			var field *json.UnmarshalTypeError
			if !errors.As(err, &field) { // one bad value doesn't spoil the rest
				a.S = Saved{Stage: -1, Voice: true, OnTop: true}
			}
		}
	}
	if a.S.Version != version && a.S.Build != nil { // a new version might misread something, so keep the old file
		if b, err := os.ReadFile(filepath.Join(dir, "state.json")); err == nil {
			os.WriteFile(filepath.Join(dir, "state.before-update.json"), b, 0o600)
		}
	}
	a.news = a.whatsNew()
	a.S.Version = version
	a.sums = counter{engine: newEngine(dir), wake: make(chan bool, 1)}
	a.sums.engine.off.Store(a.S.NoNumbers)
	a.fill()
	if !a.S.GemsRead {
		a.S.GemsRead, a.S.GemLevels, a.S.GemBonus, a.S.GemSeen = true, nil, nil, nil
	}
	a.reset()
	return a
}

// fill makes sure there's a map for everything that gets ticked.
func (a *App) fill() {
	for _, m := range []*map[string]bool{&a.S.Fixed, &a.S.Gems, &a.S.Visited} {
		if *m == nil {
			*m = map[string]bool{}
		}
	}
	if a.S.Worn == nil {
		a.S.Worn = map[string]Item{}
	}
}

func (a *App) reset() {
	a.heroes, a.alloc, a.plain = map[string]*Hero{}, map[string]bool{}, map[string]bool{}
	a.act, a.seq, a.offset, a.area, a.tracking = 1, 0, 0, "", false
	a.areaLevel, a.endgame, a.lastArea, a.newHero = 0, false, "", ""
	a.run, a.diary = Run{}, &Diary{}
	a.others, a.gained = map[string]bool{}, map[string]bool{}
}

func (a *App) snapshot() *Snapshot {
	heroes := map[string]*Hero{}
	for n, h := range a.heroes { // party members pile up over the months, so keep the recent ones
		if n == a.S.Hero || h.Seen > a.seq-300 {
			c := *h
			heroes[n] = &c
		}
	}
	run := a.run
	return &Snapshot{a.S.Hero, a.S.LogPath, a.area, a.newHero, a.act, a.seq, a.areaLevel, a.offset, a.tracking, a.endgame, a.alloc, a.plain, heroes, &run, a.diary}
}

// restore picks up where the last run stopped, if that was the same character and log.
func (a *App) restore() bool {
	s := a.S.Snap
	if s == nil || s.Hero == "" || s.Hero != a.S.Hero || s.Log != a.S.LogPath || s.Heroes[s.Hero] == nil || s.Offset < 0 || s.Act < 1 {
		return false
	}
	for n, h := range s.Heroes {
		if h == nil {
			delete(s.Heroes, n)
		}
	}
	a.reset()
	a.heroes, a.area, a.newHero, a.act, a.seq, a.areaLevel, a.offset = s.Heroes, s.Area, s.NewHero, s.Act, s.Seq, s.AreaLevel, s.Offset
	a.tracking, a.endgame = s.Tracking, s.Endgame
	if s.Diary != nil {
		s.Diary.repair()
	}
	if s.Run == nil || s.Diary == nil { // saved by a version that didn't keep track of this
		run, diary := history(s.Log, s.Hero, s.Offset)
		if s.Diary = diary; s.Run == nil {
			s.Run = run
		}
	}
	a.run, a.diary = *s.Run, s.Diary
	if s.Alloc != nil && s.Plain != nil {
		a.alloc, a.plain = s.Alloc, s.Plain
	}
	return true
}

// start catches up with whatever the game logged while the app was closed.
func (a *App) start() {
	if _, err := os.Stat(a.S.LogPath); err == nil && !a.S.GainsRead && !a.S.Cleared && a.S.Snap != nil && a.S.Snap.Log == a.S.LogPath {
		a.S.GainsRead = true
		a.replay() // versions before 4.8 passed over the rewards in the log
		return
	}
	a.S.GainsRead = true
	if !a.restore() {
		a.replay()
		return
	}
	a.catchUp()
	if a.paused > 0 && a.run.Last-a.pausedAt < 20*60 { // the game was started before the app
		a.welcomeBack(a.paused)
	}
}

// noteCleared says whether the log got shorter since the last read.
func (a *App) noteCleared() bool {
	st, err := os.Stat(a.S.LogPath)
	if err != nil || st.Size() >= a.offset {
		return false
	}
	a.S.Cleared = true
	for _, k := range a.S.Others { // the same log holds their story too
		if k != nil && k.Snap != nil && k.Snap.Log == a.S.LogPath {
			k.Cleared, k.Snap.Offset = true, 0
		}
	}
	return true
}

// unseen leaves out what was read before, in case the log was cut short instead of cleared.
func (a *App) unseen(ev []event) (out []event) {
	since := a.run.Last
	for _, e := range ev {
		if e.at == 0 || e.at > since {
			out = append(out, e)
		}
	}
	return
}

func (a *App) catchUp() {
	fresh := a.noteCleared() || a.offset == 0
	ev, off, err := readLog(a.S.LogPath, a.offset)
	if err != nil {
		a.logErr = "I can't open the game's log at " + a.S.LogPath
		return
	}
	if fresh {
		ev = a.unseen(ev)
	}
	for _, e := range ev {
		if e.kind == "level" && e.a == a.S.Hero && e.n < a.level() { // made while the app was closed
			a.forget()
		}
		a.apply(e, false)
	}
	a.offset = off
}

func (a *App) save() {
	if a.logErr == "" {
		a.S.Snap = a.snapshot()
	}
	b, err := json.Marshal(a.S)
	if err != nil || bytes.Equal(b, a.saved) {
		return
	}
	tmp := filepath.Join(a.dir, "state.tmp")
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, filepath.Join(a.dir, "state.json")) == nil {
		a.saved = b
	}
}

func (a *App) alert(kind, title, text string, speak bool) {
	a.lastID++
	al := Alert{a.lastID, kind, title, text, speak && a.S.Voice}
	if a.alerts = append(a.alerts, al); len(a.alerts) > 40 {
		a.alerts = a.alerts[len(a.alerts)-40:]
	}
	a.send("alert", al)
}

func (a *App) send(kind string, v any) {
	b, _ := json.Marshal(v)
	a.sendText("event: " + kind + "\ndata: " + string(b) + "\n\n")
}

func (a *App) sendText(msg string) {
	for c := range a.clients {
		select {
		case c <- msg:
		default:
			a.told = "" // this page missed something, so the next push goes out in any case
		}
	}
}

// push tells the page the new state. It stays quiet when nothing changed, as the page draws itself again each time.
func (a *App) push() {
	if len(a.clients) == 0 {
		return // a page gets the whole state when it connects
	}
	b, _ := json.Marshal(a.view())
	if msg := "event: state\ndata: " + string(b) + "\n\n"; msg != a.told {
		a.told = msg
		a.sendText(msg)
	}
}

// replay rebuilds the character from the whole log, without raising alerts.
func (a *App) replay() {
	if a.S.LogPath == "" {
		a.S.LogPath = findLog()
	}
	a.logErr = ""
	if s := a.S.Snap; s != nil && s.Log == a.S.LogPath { // the log may have been gone for a while, and then started anew
		if st, err := os.Stat(s.Log); err == nil && st.Size() < s.Offset {
			a.S.Cleared = true
		}
	}
	if a.S.Cleared && a.S.LogPath != "" && a.restore() {
		a.catchUp()
		return
	}
	a.reset()
	if a.S.LogPath == "" {
		a.logErr = "I couldn't find the game's log. Start the game once, or paste its location here."
		return
	}
	ev, off, err := readLog(a.S.LogPath, 0)
	if err != nil {
		a.logErr = "I can't open the game's log at " + a.S.LogPath
		return
	}
	if a.S.Hero == "" {
		a.follow(a.guessHero(ev))
		a.S.Guess = a.S.Hero
	}
	for _, e := range ev {
		a.apply(e, false)
	}
	if len(a.heroes) == 1 {
		a.S.Guess = "" // there is nobody else it could be
	}
	a.offset = off
}

// guessHero picks the latest character whose class fits the build. Party members show up in the log too.
func (a *App) guessHero(ev []event) string {
	name := ""
	for _, e := range ev {
		if b := a.S.Build; e.kind == "level" && b != nil && b.plays(e.b) && !contains(a.S.NotMe, e.a) {
			name = e.a
		}
	}
	return name
}

func guideFolders(everywhere bool) (dirs []string) {
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if home, err := os.UserHomeDir(); err == nil && everywhere {
		for _, d := range []string{"Downloads", "Desktop", "Documents", "OneDrive/Desktop", "OneDrive/Documents"} {
			dirs = append(dirs, filepath.Join(home, d))
		}
	}
	return
}

// guideFiles sums up the names, sizes and times of everything that could be a guide, without opening a file.
func guideFiles(everywhere bool) string {
	var out strings.Builder
	for _, d := range guideFolders(everywhere) {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".html", ".htm", ".mhtml", ".mht", ".json":
				if info, err := e.Info(); err == nil {
					fmt.Fprintln(&out, d, e.Name(), info.Size(), info.ModTime().UnixNano())
				}
			}
		}
	}
	return out.String()
}

// savedPage looks for a guide page the player saved: next to the app at any time, and in the
// usual folders only after they ask to load a link. It also names a page that holds no build.
func savedPage(link string, since time.Time, everywhere bool) (build *Build, unusable string) {
	for _, d := range guideFolders(everywhere) {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			info, err := e.Info()
			if err != nil || e.IsDir() || info.ModTime().Before(since) || info.Size() > 40<<20 {
				continue
			}
			if ext == ".mhtml" || ext == ".mht" {
				unusable = e.Name()
			}
			if ext != ".html" && ext != ".htm" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(d, e.Name()))
			if err != nil {
				continue
			}
			if b, err := parseGuide(raw, link); err == nil {
				return b, ""
			}
			unusable = e.Name()
		}
	}
	return nil, unusable
}

// readyBuilds reads the prepared build files (*.coach.json) that sit next to the app.
func readyBuilds() (names []string, builds []*Build) {
	found, _ := filepath.Glob(filepath.Join(appFolder(), "*.coach.json"))
	for _, f := range found {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if b, err := parseBuildFile(raw); err == nil {
			names, builds = append(names, b.Name+" ("+b.Class+")"), append(builds, b)
		}
	}
	return
}

// lookForGuide loads a saved guide page when one turns up.
func (a *App) lookForGuide() {
	if time.Since(a.plannedAt) > 5*time.Second {
		a.plannedAt = time.Now()
		if names, _ := plannerBuilds(); !slices.Equal(names, a.planned) {
			a.planned = names
			a.push()
		}
	}
	if a.wantLink != "" && a.S.Build != nil && time.Since(a.wantFrom) > 30*time.Minute {
		a.wantLink = ""
	}
	if a.wantLink == "" && a.S.Build != nil {
		return
	}
	// Reading every page is a lot of work, so do it only after something changed. Once a minute it looks again anyway,
	// because a file that was locked or half written may be fine by now.
	now := fmt.Sprintln(time.Now().Unix()/60, a.wantLink, a.wantFrom, a.S.Build == nil) + guideFiles(a.wantLink != "")
	if now == a.looked {
		return
	}
	a.looked = now
	if a.S.Build == nil {
		names, builds := readyBuilds()
		if len(builds) == 1 { // with more than one, the player picks
			a.setBuild(builds[0])
			a.save()
			a.push()
			return
		}
		if strings.Join(names, "|") != strings.Join(a.ready, "|") {
			a.ready = names
			a.push()
		}
	}
	var b *Build
	unusable := ""
	if a.S.Build == nil { // any age will do next to the app while nothing is loaded
		b, _ = savedPage(a.wantLink, time.Time{}, false)
	}
	if b == nil && a.wantLink != "" {
		b, unusable = savedPage(a.wantLink, a.wantFrom, true)
	}
	if b != nil {
		a.setBuild(b)
		a.save()
		a.push()
		return
	}
	note := ""
	if unusable != "" {
		note = "I found " + unusable + ", but Mobalytics left the build data out of it. Open the guide, press Ctrl+F5 to reload it, wait until the whole page shows, then save it again."
	}
	if note != a.wantNote {
		a.wantNote = note
		a.push()
	}
}

func (a *App) poll() {
	tick := 0
	for range time.Tick(time.Second) {
		a.mu.Lock()
		a.lookForGuide()
		if a.logErr != "" {
			if tick++; tick%5 == 0 { // the game may have made its log since
				if a.replay(); a.logErr == "" {
					a.save()
					a.push()
				} else if a.S.LogPath != "" && findLog() != "" {
					a.S.LogPath = "" // the old place is gone, so use the one that exists
				}
			}
		} else if a.S.LogPath != "" {
			fresh := a.noteCleared() // the lines of a new log aren't news
			ev, off, err := readLog(a.S.LogPath, a.offset)
			if err == nil {
				a.offset = off
				if fresh {
					ev, a.wrote = a.unseen(ev), time.Time{} // the old lines are gone, so save soon
				}
				for _, e := range ev {
					if a.S.Hero == "" {
						if a.follow(a.guessHero([]event{e})); a.S.Hero != "" {
							a.S.Guess = a.S.Hero
							a.alert("info", "Following "+a.S.Hero, "If that isn't you, say so in the Now tab.", true)
						}
					}
					a.apply(e, !fresh)
				}
				// Going to another window and back only changes the time played, as a tick does.
				news := slices.ContainsFunc(ev, func(e event) bool { return e.kind != "tick" && e.kind != "focus" })
				if news || len(ev) > 0 && time.Since(a.clocked) > time.Minute {
					a.clocked = time.Now()
					a.push()
					a.count()
					if news || time.Since(a.wrote) > 5*time.Minute { // the log still has the time played
						a.wrote = time.Now()
						a.save()
					}
				}
			}
		}
		quit := len(a.clients) == 0 && time.Since(a.lastSeen) > 60*time.Second
		if len(a.clients) > 0 {
			a.lastSeen = time.Now()
		}
		if quit {
			a.save()
			a.letGo() // the window may still be there, for example when the browser put its page to sleep
		}
		a.mu.Unlock()
		if quit {
			os.Exit(0) // the window was closed
		}
	}
}

func weaponSet(s string) string {
	if s == "set1" || s == "set2" {
		return s[3:]
	}
	return "" // the gem works in both sets
}

type pointView struct {
	ID, Name, Kind string
	Toward         string // the next notable on this path, since many small points share a name
	Stats          []string
	Done           bool
	Took           string   `json:",omitempty"` // the attribute picked on a point you hold
	Gain           []Change `json:",omitempty"` // what it would change, calculated
}

func (a *App) points(plan attrPlan, ids []string, inSet bool) []pointView {
	out := []pointView{}
	for _, id := range ids {
		took := ""
		n, st := passiveFor(id, a.S.Build.Class, a.S.Build.Ascendancy)
		if isAttr(id) {
			n, st = a.attrText(plan, id)
			if a.has(id) {
				took = a.tookAttr(id)
			}
		}
		out = append(out, pointView{id, n, passives[id].Kind, a.toward(id), st, a.done(id, inSet), took, a.gainOf(id)})
	}
	return out
}

func (a *App) view() obj {
	heroes := []Hero{}
	for _, h := range a.heroes {
		heroes = append(heroes, *h)
	}
	sort.Slice(heroes, func(i, j int) bool { return heroes[i].Seen > heroes[j].Seen })
	if len(heroes) > 60 {
		heroes = heroes[:60]
	}
	gear := a.gearOverview()
	first := a.upgradeFirst(gear)
	have, left := a.rewardTotals()
	extra := obj{"fixes": a.fixes(first), "whole": a.buildView(), "deep": a.deepView(), "goal": a.S.Goals[a.S.Hero], "goalWhy": a.S.GoalWhy[a.S.Hero], "foes": a.foes(a.area), "pace": a.pace(), "inTown": a.inTown(),
		"recap": a.recap, "totals": obj{"have": have, "left": left}, "trials": a.trials(), "place": a.placeNote(), "mapSteps": a.mapSteps(), "orb": a.orb, "rates": a.rateList(), "colours": a.S.Colours, "width": a.S.Width,
		"why": a.filterWhy(), "oldTrade": a.S.OldTrade, "news": a.news, "nextReward": a.nextReward(), "left": a.leftView()}
	v := obj{"overview": gear, "upgrade": first, "stuck": a.stuck(first), "version": version, "heroes": heroes, "hero": a.S.Hero, "level": 0, "area": areas[a.area].Name, "act": a.act, "log": a.S.LogPath, "logError": a.logErr, "keyErrors": a.keyErrs,
		"voice": a.S.Voice, "onTop": a.S.OnTop, "alerts": a.alerts, "item": a.last, "big": a.last.bigNumber(), "gem": a.gem, "map": a.mapped, "tablet": a.tablet, "worn": a.S.Worn, "waiting": a.S.Waiting, "stagePick": a.S.Stage, "waitingFor": a.wantLink, "tracking": a.tracking, "newHero": a.newHero, "guess": a.S.Guess != "" && a.S.Guess == a.S.Hero, "areaLevel": a.areaLevel, "mini": a.S.Mini, "oneKey": a.S.OneKey, "tuck": a.S.Tuck, "calculator": !a.S.NoNumbers, "started": a.S.Started, "town": strings.HasSuffix(a.area, "_town"), "update": a.update, "quests": a.questsHere(), "route": a.here(), "guide": a.areaGuide(), "army": a.army(), "missed": a.missed(), "errands": a.errandsHere(), "asked": a.asked(), "people": towns[a.area].People, "matches": a.matches(), "matched": a.matched(), "resistAim": resistAim(a.act, a.endgame), "saveNote": a.wantNote, "ready": a.ready, "planned": a.planned, "wrongClass": a.wrongClass(), "resist": a.resistances(), "placed": a.placed, "scanning": a.scanned != nil, "redo": a.redo, "run": a.run, "soon": a.comingUp(), "checks": a.readyCheck(), "rewards": a.rewardList(), "note": a.S.Notes[a.S.Hero], "league": a.league(), "leagues": tradeLeagues, "diary": a.diaryView(), "xp": a.xpHere(), "glass": a.S.Glass, "through": a.through, "numbers": a.numbersView(), "acts": a.actTimes(), "keys": a.keys(), "textSize": a.S.TextSize, "checked": a.checkedList(), "flagged": a.isFlagged(), "card": !a.S.NoCard, "gameKeys": a.S.GameKeys, "build": nil}
	maps.Copy(v, extra)
	if a.last != nil && a.last.Craft != nil && a.last.Craft.Go {
		v["stepCost"] = a.stepCost(a.last.Craft.Do)
	}
	if h := a.heroes[a.S.Hero]; h != nil {
		v["level"] = h.Level
	}
	b := a.S.Build
	i := a.stageIndex()
	if i < 0 {
		return v
	}
	titles := []string{}
	for _, s := range b.Stages {
		titles = append(titles, s.Title)
	}
	s := b.Stages[i]
	gems := []obj{}
	for _, g := range s.Gems {
		sup := []obj{}
		for _, n := range g.Supports {
			ok, instead := a.room(g.Name, n)
			sup = append(sup, obj{"full": !ok, "instead": instead, "name": n, "text": gemText[n], "key": g.Name + "+" + n, "done": a.S.Gems[g.Name+"+"+n]})
		}
		gems = append(gems, obj{"name": g.Name, "set": weaponSet(g.Set), "text": gemText[g.Name], "key": g.Name, "done": a.S.Gems[g.Name], "supports": sup,
			"kind": gemKinds[g.Name].Kind, "own": a.ownView(g.Name), "sockets": a.sockets(g.Name), "orb": socketOrbs[a.sockets(g.Name)+1], "cut": gemKinds[g.Name].Tier, "opens": opensAt(g.Name), "tint": gemTint(g.Name), "when": a.gemWhen(g.Name)})
	}
	v["laterGems"] = a.laterGems(i)
	v["priorities"] = a.priorities()
	v["gemLevels"] = a.gemLevels()
	v["extra"], v["sockets"] = a.extraSkills(s), a.allSockets(s)
	v["fit"] = a.fitView()
	v["build"] = obj{"name": b.Name, "url": b.URL, "class": b.Class, "ascendancy": b.Ascendancy, "notes": len(b.Notes), "finished": b.Finished, "guessed": b.Guessed, "old": b.Old}
	v["stages"], v["stage"], v["stageTitle"] = titles, i, s.Title
	plan := a.attrPlan()
	v["attributes"] = a.attrView(plan)
	v["next"], v["next1"], v["next2"], v["nextAsc"] = a.points(plan, a.next(mainPts, 3), false), a.points(plan, a.nextHere(s.Set1), true), a.points(plan, a.nextHere(s.Set2), true), a.points(plan, a.nextAscend(), false)
	v["main"], v["set1"], v["set2"], v["ascend"] = a.points(plan, s.Main, false), a.points(plan, s.Set1, true), a.points(plan, s.Set2, true), a.points(plan, s.Ascend, false)
	v["refund"] = a.points(plan, a.refunds(), false)
	v["moved"] = a.points(plan, a.toMove(), false)
	v["held"] = a.heldState() // first: it notices a copy the player put in place
	v["planner"], v["filter"] = a.plannerState(), a.filterState()
	v["early"] = a.points(plan, a.early(), false)
	v["gems"], v["gear"], v["find"] = gems, s.Gear, shopSearch(s)
	if f := a.mapFind(); f != "" {
		v["mapFind"] = f
	}
	return v
}

func (a *App) level() int {
	if h := a.heroes[a.S.Hero]; h != nil {
		return h.Level
	}
	return 0
}

// check judges whatever was copied, and says which tab shows the answer.
func (a *App) check(text string) (string, error) {
	a.lastText, a.placed = text, nil
	if a.last != nil {
		a.before = a.last
	}
	if a.offer != "" && a.last != nil && a.last.CanWear && (a.last.Swap == "swap" || a.last.Swap == "catch") { // by now it knows the damage too
		if a.offered == nil {
			a.offered = map[string]Item{}
		}
		a.offered[a.offer], a.asking = a.last.Item, a.offer
	}
	a.offer = ""
	item := a.last
	if item != nil && len(slotsFor(item.Item)) == 0 { // an orb never goes on a rune or a jewel
		item = nil
	}
	if item == nil && a.orb != nil {
		item = a.before
	}
	a.last, a.gem, a.mapped, a.tablet, a.orb = nil, nil, nil, nil, nil // an old answer next to a new error is misleading
	if g := parseGem(text); g != nil {
		a.lastGem = true
		return "Gems", a.checkGem(g)
	}
	a.lastGem = false
	if isWaystone(text) {
		return "Gear", a.checkMap(text)
	}
	if isTablet(text) {
		return "Gear", a.checkTablet(text)
	}
	if name := isOrb(text); name != "" {
		return "Gear", a.checkOrb(name, text, item)
	}
	if why := cantTell(text, a.S.Build); why != "" {
		return "Gear", errors.New(why)
	}
	if a.checkThing(text) || a.unread(text) {
		return "Gear", nil
	}
	return "Gear", a.checkItem(text)
}

func (a *App) checkItem(text string) error {
	r, err := a.appraise(text)
	if err != nil {
		return err
	}
	a.last = r
	if slot := r.slotKey; r.same {
		r.Offered = a.offered[slot].Name
		if r.Offered != "" {
			r.Reason = "If you put on " + r.Offered + " instead, point at that and press " + a.key(2) + "."
		}
	} else if len(slotsFor(r.Item)) > 0 {
		a.offer = slot
	}
	a.noteCheck(r)
	a.noteAnswer(r)
	if r.Verdict == "Keep" {
		dup := false
		for _, w := range a.S.Waiting {
			dup = dup || w.Name == r.Item.Name
		}
		if !dup {
			a.S.Waiting = append(a.S.Waiting, r.Item)
		}
	}
	a.alert("equip", r.Verdict+": "+r.Item.Name, r.TypeNote+" "+r.Reason, true)
	return nil
}

func (a *App) appraise(text string) (*ItemReport, error) {
	it, err := parseItem(text)
	if err != nil {
		return nil, err
	}
	if it.Class == "Waystones" { // checking one works. This is someone saving their gear
		return nil, errors.New("that's a waystone, not something you wear. Press " + a.key(1) + " to check it")
	}
	if isTablet(text) {
		return nil, errors.New("that's a tablet, not something you wear. Press " + a.key(1) + " to check it")
	}
	return a.judge(*it)
}

func (a *App) judge(it Item) (*ItemReport, error) {
	i := a.stageIndex()
	it.rolls = rollsOn(it)
	if i < 0 {
		return nil, errors.New("load a build first")
	}
	r, err := judge(it, a.S.Build, i, a.S.Worn, a.level())
	if err == nil {
		a.plan(r, i)
		a.conclude(r)
		if when := charmWhen[plainBase(it.Base)]; when != "" {
			r.Reason += " " + when
		}
		if it.Class == "Jewels" && r.Verdict != "Skip" && !a.jewelRoom() {
			r.Reason += " It goes in a jewel socket on the passive tree. You have none yet, so keep it."
		}
	}
	return r, err
}

// plan works out how to craft an item, for the stats the player wants on this kind of item.
func (a *App) plan(r *ItemReport, stage int) {
	r.Craft = bench{a.S.Build, stage, a.S.Worn, a.level(), newProfile(a.S.Build, stage, a.S.Worn, a.level()), a.wanted[r.Item.Class]}.craft(r)
	if r.Craft != nil {
		for k, s := range r.Craft.Steps {
			r.Craft.Steps[k].Cost = a.stepCost(strings.Replace(s.Use, "Exalted Orbs, one at a time", "Exalted Orb", 1))
		}
	}
}

// wish ticks a stat the player wants on the item that was checked last.
func (a *App) wish(key string, on bool) error {
	i := a.stageIndex()
	if a.last == nil || i < 0 {
		return errors.New("check an item first")
	}
	kind := a.last.Item.Class
	if a.wanted[kind] == nil {
		if a.wanted == nil {
			a.wanted = map[string]map[string]bool{}
		}
		a.wanted[kind] = map[string]bool{}
	}
	a.wanted[kind][key] = on
	a.plan(a.last, i)
	return nil
}

// look sets how see-through the window is, and whether clicks go through it.
func (a *App) look() {
	solid := a.S.Glass
	if solid == 0 {
		solid = 100
	}
	setGlass(solid, a.through)
}

// letGo leaves the window visible and clickable. Nobody listens for F9 once the app is closed.
func (a *App) letGo() {
	a.through = false
	a.look()
	showWindow(true)
}

func (a *App) hotkey(id int) {
	if id == 4 {
		hideCard()
		a.mu.Lock()
		away := a.hidden || a.tucked || minimised()
		if a.through { // the first press makes the window clickable again
			a.through = false
			a.look()
			a.push()
		} else {
			a.hidden = !away
		}
		if away {
			a.hidden, a.tucked, a.kept = false, false, true
		}
		showWindow(!a.hidden)
		key, wasHidden := a.key(4), away && !a.hidden
		a.mu.Unlock()
		if wasHidden {
			go a.peek(key)
		}
		return
	}
	a.mu.Lock()
	if a.hidden && (a.S.NoCard || id == 3) { // with the card, the answer shows beside the mouse
		a.hidden = false
		showWindow(true)
	}
	oneKey := a.S.OneKey
	a.mu.Unlock()
	if id == 3 {
		focusWindow()
		a.mu.Lock()
		if a.through {
			a.through = false
			a.look()
			a.push()
		}
		a.send("focus", 1)
		a.mu.Unlock()
		return
	}
	var err error
	pointing := oneKey && copyFromGame(&err) // the game just copied what's under the mouse
	text := ""
	if err == nil || id == 2 { // F7 also works for something you checked before
		text, err = readClipboard()
	}
	tab := "Gear"
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case errors.Is(err, errNothing):
		tab = "" // stay where you are. The page shows what the game lets you copy
	case err != nil:
	case a.scanned != nil:
		err = a.scanItem(text)
	case id == 1:
		tab, err = a.check(text)
	default:
		tab, err = a.wearCopied(text, pointing)
	}
	problem := ""
	if err != nil {
		problem = sentence(err)
		a.oops(problem)
		a.alert("warn", "Check", problem, true)
	}
	a.push()
	a.send("notice", obj{"tab": tab, "text": problem})
	a.popUp(problem, true)
	a.count()
	a.save() // last, so the answer doesn't wait for the disk
}

// peek hides the window again when the key that brought it back was held down. It runs on its own, so other keys work.
func (a *App) peek(key string) {
	if !heldFor(key, 500*time.Millisecond) {
		return
	}
	for end := time.Now().Add(time.Minute); keyHeld(key) && time.Now().Before(end); {
		time.Sleep(30 * time.Millisecond)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hidden, a.kept = true, false
	showWindow(false)
}

// heldFor says whether a key stays down for that long.
func heldFor(key string, long time.Duration) bool {
	for end := time.Now().Add(long); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		if !keyHeld(key) {
			return false
		}
	}
	return true
}

// tuckAway hides the window while the player is in another program, and brings it back with the game.
// It also makes the window clickable again when the player picks it on the taskbar.
func (a *App) tuckAway() {
	left, paused := false, false
	for range time.Tick(400 * time.Millisecond) {
		a.mu.Lock()
		only := a.S.GameKeys
		idle := !a.through && !a.S.Tuck && !a.tucked && !only && !paused
		a.mu.Unlock()
		if idle { // nearly always, so don't even ask Windows
			left = false
			continue
		}
		front := frontTitle() == windowTitle
		a.mu.Lock()
		if left = a.through && (left || !front); left && front {
			a.through = false
			a.look()
			a.push()
		}
		on := a.S.Tuck && !a.hidden
		busy := busyElsewhere()
		a.kept = a.kept && busy
		if want := only && busy; want != paused {
			paused = want
			pauseKeys(want)
		}
		if want := on && busy && !a.kept; want != a.tucked {
			a.tucked = want
			if on {
				showWindow(!want)
			}
		}
		a.mu.Unlock()
	}
}

func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

type request struct {
	Action, Link, Page, Text, ID string
	Value                        int
	On                           bool
}

func (a *App) setBuild(b *Build) {
	a.S.Build, a.S.Stage, a.wantLink = b, -1, ""
	a.wantNote = ""
	a.S.Snap = nil
	if a.S.Hero != "" && a.level() > 0 {
		a.S.Snap = a.snapshot()
	}
	a.S.Fixed, a.S.Gems, a.last, a.before = map[string]bool{}, map[string]bool{}, nil, nil
	a.placed, a.scanned = nil, nil
	a.gem, a.mapped, a.tablet, a.lastGem = nil, nil, nil, false
	a.replay()
	text := fmt.Sprintf("%s, in %d parts.", b.Name, len(b.Stages))
	if b.Finished {
		text = b.Name + ". It shows the finished build only."
	}
	if b.Old {
		text += " It was made for an older version of the game, so parts of it may not work anymore."
	}
	a.alert("info", "Build loaded", text, false)
}

// follow picks the first character. Notes written before that become this character's.
func (a *App) follow(name string) {
	a.S.Hero = name
	if n := a.S.Notes[""]; name != "" && n != "" && a.S.Notes[name] == "" {
		a.S.Notes[name] = n
		delete(a.S.Notes, "")
	}
}

// switchHero puts one character's build, ticks and gear away and takes out another's.
// A character without its own build starts on the one that's loaded.
func (a *App) switchHero(name string) {
	if a.S.Hero == "" { // nobody was followed yet, so the ticks are this character's
		a.follow(name)
		return
	}
	if a.S.Others == nil {
		a.S.Others = map[string]*Kept{}
	}
	snap := a.S.Snap
	if a.logErr == "" {
		snap = a.snapshot()
	}
	a.S.Others[a.S.Hero] = &Kept{a.S.Build, a.S.Stage, a.S.Fixed, a.S.Gems, a.S.Visited, a.S.Worn, a.S.Waiting, snap, a.S.Cleared}
	k := a.S.Others[name]
	if k == nil || k.Build == nil {
		k = &Kept{Build: a.S.Build, Stage: -1}
	}
	if h := a.heroes[name]; h != nil && !k.Cleared && k.Snap != nil && k.Snap.Heroes[name] != nil && h.Level < k.Snap.Heroes[name].Level {
		k = &Kept{Build: k.Build, Stage: -1} // a new character with an old name
	}
	delete(a.S.Others, name)
	a.S.Hero, a.S.Build, a.S.Stage, a.S.Fixed, a.S.Gems, a.S.Visited, a.S.Worn, a.S.Waiting = name, k.Build, k.Stage, k.Fixed, k.Gems, k.Visited, k.Worn, k.Waiting
	a.S.Snap, a.S.Cleared = k.Snap, k.Cleared
	a.offer, a.offered, a.asking = "", nil, ""
	a.last, a.before, a.gem, a.mapped, a.tablet, a.orb, a.recap, a.lastGem = nil, nil, nil, nil, nil, nil, nil, false
	a.placed, a.scanned = nil, nil // or Undo would bring the other character's gear along
	a.fill()
}

// logIn finds the log when someone gives the game's folder.
func logIn(path string) string {
	for _, p := range []string{filepath.Join(path, "Client.txt"), filepath.Join(path, "logs", "Client.txt")} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return path
}

func (a *App) do(r request) (any, error) {
	if r.Action == "export" {
		return a.exportCode()
	}
	if r.Action == "rates" { // the only thing besides a guide that goes online, and only when you ask
		a.mu.Lock()
		league, have := a.league(), a.S.OrbsIn == a.league() && time.Now().Unix()/3600*3600-a.S.OrbsAt <= 3600
		a.mu.Unlock()
		if have { // there is nothing newer to ask for
			return nil, nil
		}
		rates, hour, err := fetchRates(league, time.Now())
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.S.Orbs, a.S.OrbsAt, a.S.OrbsIn = rates, hour, league
		if a.orb != nil {
			a.orb.Worth = a.worthOf(a.orb.Name, a.orb.Count)
		}
		a.save()
		a.push()
		return "ok", nil
	}
	if r.Action == "key" { // Value is the job. It waits for Windows, so it runs outside the lock too
		if err := a.changeKey(r.Value, r.Text); err != nil {
			return nil, err
		}
		return "ok", nil
	}
	if r.Action == "import" { // the download runs outside the lock, so alerts keep flowing
		page, link, err := []byte(r.Page), "", error(nil)
		if r.Page == "" {
			if text := strings.TrimSpace(r.Link); looksLikeLink.MatchString(text) {
				page, link, err = fetch(text)
			} else {
				page = []byte(text) // a code
			}
		}
		if errors.Is(err, errNeedsBrowser) {
			a.mu.Lock()
			a.wantLink, a.wantFrom = link, time.Now()
			a.push()
			a.mu.Unlock()
			return "browser", openBrowser(link)
		}
		if err != nil {
			return nil, err
		}
		b, err := readBuild(page, link)
		if err != nil {
			return nil, err
		}
		if b.URL == "" {
			b.URL = link
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.setBuild(b)
		a.save()
		a.push()
		return "ok", nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var err error
	switch r.Action {
	case "looking": // the page shows a tab with numbers, or no longer does
		a.sums.wanted = r.On
		a.count()
		return "ok", nil
	case "report": // Text is the browser's name, and Page the errors in the page
		return a.report(r.Text, r.Page), nil
	case "search":
		return a.search(r.Text), nil
	case "stage":
		a.S.Stage = r.Value
		a.refresh() // another stage judges the item on screen in its own way
	case "itsme":
		a.S.Guess = ""
	case "notme": // the character the app picked is somebody else's
		if a.S.Hero != "" {
			a.S.NotMe, a.S.Hero, a.S.Guess = append(a.S.NotMe, a.S.Hero), "", ""
			a.replay()
		}
	case "hero":
		a.S.Guess = ""
		a.S.NotMe = slices.DeleteFunc(a.S.NotMe, func(n string) bool { return n == r.Text })
		if r.Text != a.S.Hero && r.Text != "" {
			a.switchHero(r.Text)
			a.replay()
		}
	case "ready":
		if names, builds := readyBuilds(); contains(names, r.Text) {
			for i, n := range names {
				if n == r.Text {
					a.setBuild(builds[i])
					break
				}
			}
		} else {
			err = errors.New("that build file is gone")
		}
	case "planned":
		var b *Build
		if b, err = openPlanned(r.Text); err == nil {
			a.setBuild(b)
		}
	case "log":
		a.S.Cleared = false
		a.S.LogPath = logIn(strings.Trim(strings.TrimSpace(r.Text), `"`))
		a.replay()
	case "point":
		a.S.Fixed[r.ID] = r.On
	case "attribute": // Text is what you picked on the point ID
		if isAttr(r.ID) && contains(attrNames[:], r.Text) && a.S.Hero != "" {
			a.attrPlan() // makes sure there is a place for it
			a.S.Picked[a.S.Hero][r.ID] = r.Text
			a.count()
		}
	case "gem":
		a.S.Gems[r.ID] = r.On
		if skill, name, ok := strings.Cut(r.ID, "+"); ok && r.On {
			a.S.Gems[skill] = a.S.Gems[skill] || a.granted()[skill].Slot == ""
			a.dropFamily(skill, name)
			a.setSockets(skill, a.sockets(skill)) // more supports than sockets means it has more sockets
		}
	case "sockets": // the skill ID has as many as Text says
		if n, _ := strconv.Atoi(r.Text); hasLevels(r.ID) && n >= firstSupports && n <= mostSupports {
			a.setSockets(r.ID, max(n, len(a.socketed(r.ID))))
		}
	case "addskill": // a skill the guide doesn't list. A check with F6 gives its level
		if hasLevels(r.ID) {
			a.S.Gems[r.ID] = true
		}
	case "findskill":
		return a.findSkill(r.Text), nil
	case "supports": // the page shows what could go in the skill ID, or in none
		a.showSupports(r.ID)
	case "item":
		var tab string
		if a.scanned != nil {
			err = a.scanItem(r.Text)
		} else if tab, err = a.check(r.Text); err == nil {
			a.send("notice", obj{"tab": tab, "text": ""})
		}
	case "wear":
		if r.ID == "offered" && a.last != nil { // you had put it on already
			it, ok := a.offered[a.last.slotKey]
			if !ok {
				return nil, errors.New("check that item again first")
			}
			a.wear(a.last.slotKey, it)
			a.lastGem = false
			err = a.showAfter(it)
			break
		}
		if r.ID != "" { // the button says which kind it means
			a.lastGem = r.ID == "gem"
		}
		_, err = a.use()
	case "puton": // the answer to "Did you put it on?", for the slot in ID
		err = a.putOn(r.ID, r.On)
	case "craftwish":
		err = a.wish(r.ID, r.On)
	case "scan":
		a.scanned, a.placed = nil, nil
		if r.On {
			a.scanned, a.redo = map[string]bool{}, a.nextScan() == ""
			a.last, a.before, a.gem, a.mapped, a.tablet, a.orb = nil, nil, nil, nil, nil, nil
		}
	case "put": // save the copied item in the slot the player picked
		err = a.putIn(r.ID, r.Text)
	case "move":
		err = a.move(r.ID)
	case "unwear":
		a.takeOff(r.ID)
	case "twin":
		err = a.twin()
	case "note":
		if a.S.Notes == nil {
			a.S.Notes = map[string]string{}
		}
		who := a.S.Hero
		if r.ID != "" { // the page says whose note it is, in case you switched while it was on its way
			who = r.ID
		}
		a.S.Notes[who] = strings.ToValidUTF8(r.Text[:min(len(r.Text), 20000)], "")
	case "again", "pin", "forgetall": // the list of what you checked. ID is the item
		var tab string
		if tab, err = a.onChecked(r.Action, r.ID); err == nil && tab != "" {
			a.send("notice", obj{"tab": tab, "text": ""})
		}
	case "goal": // Text is the thing to work towards, and Page why. Empty means it's done
		if a.S.Goals == nil || a.S.GoalWhy == nil {
			a.S.Goals, a.S.GoalWhy = map[string]string{}, map[string]string{}
		}
		a.S.Goals[a.S.Hero], a.S.GoalWhy[a.S.Hero] = strings.ToValidUTF8(r.Text[:min(len(r.Text), 200)], ""), strings.ToValidUTF8(r.Page[:min(len(r.Page), 400)], "")
	case "mainskill":
		if a.S.Main == nil {
			a.S.Main = map[string]string{}
		}
		if a.S.Main[a.S.Hero] = r.Text; !contains(a.guideSkills(), r.Text) {
			delete(a.S.Main, a.S.Hero)
		}
	case "deep": // Text is unique or anoint, and ID the slot
		err = a.askDeep(r.Text, r.ID)
	case "place": // a note about the area you're in
		a.notePlace(r.Text)
	case "recap":
		a.recap = nil
	case "mark": // ID is a waystone's line, and Text what you think of it
		a.markLine(r.ID, r.Text)
	case "colours":
		a.S.Colours = r.On
	case "width":
		if a.S.Width = r.Text; r.Text != "near" && r.Text != "wide" {
			a.S.Width = ""
		}
	case "summary":
		if text := a.summary(); text != "" {
			return text, nil
		}
		return nil, errors.New("load a guide and pick your character first")
	case "wrong": // Text is what the player says about it
		err = a.flag(r.Text)
	case "wiki":
		if link := a.wikiURL(); link != "" {
			err = openBrowser(link)
		} else {
			err = errors.New("I don't know a page for this one")
		}
	case "backup":
		path, err := a.backup()
		if err != nil {
			return nil, err
		}
		return path, nil
	case "restore": // Page is the backup
		err = a.bringBack(r.Page)
	case "card":
		a.S.NoCard = !r.On
	case "gamekeys":
		a.S.GameKeys = r.On
	case "price":
		err = openTrade(a.priceURL())
	case "upgrade": // ID is the slot
		err = openTrade(a.upgradeURL(r.ID))
	case "league":
		err = a.setLeague(r.Text)
	case "filter": // Text is the filter it goes on top of, and On hides plain gear for other builds
		err := a.saveFilter(r.Text, r.On)
		a.filtersAt, a.heldAt = time.Time{}, time.Time{}
		a.save()
		a.push()
		if err != nil {
			return nil, err
		}
		if _, held := a.S.Held["filter"]; held {
			return "held", nil
		}
	case "filterlive": // the player turned it on in the game
		if a.S.Filter != nil {
			a.S.Filter.Live = a.S.Filter.stamp()
		}
	case "held": // ID says which file
		a.heldAt = time.Time{}
		err = a.showHeld(r.ID)
	case "planner":
		path, err := a.savePlanner()
		a.save()
		a.push()
		if err != nil {
			return nil, err
		}
		if _, held := a.S.Held["planner"]; held {
			return "held", nil
		}
		return path, nil
	case "glass":
		a.S.Glass = max(40, min(r.Value, 100))
		a.look()
	case "through":
		if r.On && a.lostKey(4) {
			return nil, errors.New(a.key(4) + " is taken by another program, and you need it to make this window clickable again. Pick another key for it first, under Keys")
		}
		a.through = r.On
		a.look()
	case "textsize":
		if r.Text != "small" && r.Text != "large" {
			r.Text = ""
		}
		a.S.TextSize = r.Text
	case "oldtrade":
		a.S.OldTrade = r.On
	case "usesfilter": // Text is the loot filter you use in the game
		if r.Text == "" || a.filterPaths[r.Text] != "" {
			a.S.UsesFilter = r.Text
		}
	case "ahead": // Value is the level you want to look at
		return a.ahead(r.Value), nil
	case "news":
		a.S.Seen, a.news = version, nil
	case "undo":
		a.undo()
	case "resume":
		if a.newHero != "" && len(a.S.NotMe) < 200 {
			a.S.NotMe = append(a.S.NotMe, a.newHero)
		}
		a.tracking, a.newHero = true, ""
	case "quest":
		if r.On {
			a.S.Visited[r.ID] = true
		} else {
			delete(a.S.Visited, r.ID)
		}
	case "choice":
		a.choose(r.ID, r.Text)
	case "matched": // the Character window shows them all
		for _, m := range a.matched() {
			for _, k := range append(m.more, m.ID) {
				a.S.Visited[k] = true
			}
		}
	case "unmatched": // the Character window shows the number without that reward
		a.S.Visited["no|"+r.ID] = true
	case "onekey":
		a.S.OneKey = r.On
	case "calculator":
		a.useNumbers(r.On)
	case "tuck":
		if a.S.Tuck = r.On; !r.On && !a.hidden {
			showWindow(true)
		}
	case "started":
		a.S.Started = true
	case "catchup": // tick the first points of the plan, for someone who started the app late
		for _, id := range a.next(mainPts, max(1, min(r.Value, 130))) {
			a.S.Fixed[id] = true
		}
	case "mini":
		a.S.Mini = r.On
		sizeWindow(r.On, a.S.TextSize == "large")
	case "update":
		err = startUpdate(appFolder(), a.dir, len(a.clients) > 0)
	case "voice":
		a.S.Voice = r.On
	case "top":
		a.S.OnTop = r.On
		setOnTop(r.On)
	case "quit":
		a.save()
		a.letGo()
		time.AfterFunc(300*time.Millisecond, func() { os.Exit(0) })
	default:
		err = fmt.Errorf("unknown action")
	}
	a.told = "" // always answer the page: it may show something the app didn't accept, such as a level that is too high
	a.push()
	a.count()
	a.save()
	return "ok", err
}

// guard accepts only this app's own page, so other websites can't talk to the app.
func guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); r.Host != address || (o != "" && o != "http://"+address) ||
			(r.Method == "POST" && r.Header.Get("Content-Type") != "application/json") {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (a *App) serve(l net.Listener) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", guard(func(w http.ResponseWriter, r *http.Request) {
		b, _ := files.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src data:; font-src 'self'")
		w.Write(b)
	}))
	mux.HandleFunc("GET /fonts/{name}", guard(func(w http.ResponseWriter, r *http.Request) {
		b, err := files.ReadFile("web/fonts/" + r.PathValue("name"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(b)
	}))
	mux.HandleFunc("GET /tree", guard(a.tree))
	mux.HandleFunc("GET /events", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		c := make(chan string, 64)
		a.mu.Lock()
		a.clients[c], a.told = true, "" // the others may have an older state than this one
		first, _ := json.Marshal(a.view())
		a.mu.Unlock()
		defer func() { a.mu.Lock(); delete(a.clients, c); a.lastSeen = time.Now(); a.mu.Unlock() }()
		fmt.Fprintf(w, "event: state\ndata: %s\n\n", first)
		w.(http.Flusher).Flush()
		for {
			select {
			case m := <-c:
				io.WriteString(w, m)
				w.(http.Flusher).Flush()
			case <-time.After(20 * time.Second):
				io.WriteString(w, ": still here\n\n")
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	mux.HandleFunc("POST /do", guard(func(w http.ResponseWriter, r *http.Request) {
		var q request
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<20)).Decode(&q)
		var out any
		if err == nil {
			if out, err = a.do(q); err != nil {
				a.mu.Lock()
				a.oops(q.Action + ": " + err.Error())
				a.mu.Unlock()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			json.NewEncoder(w).Encode(obj{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(obj{"result": out})
	}))
	return http.Serve(l, mux)
}

// showApp opens the window. After an update or a crash, the older window is still there, so that one closes first.
func (a *App) showApp(url, profile string, open, tookOver bool) {
	var place [4]int32
	if !tookOver && !open {
		return
	}
	var closed bool
	if place, closed = closeWindow(); closed {
		open = true
	} else if tookOver && windowReady() { // it wouldn't close, so it stays and reloads itself
		a.mu.Lock()
		a.letGo()
		a.mu.Unlock()
		return
	}
	if open {
		tidyWindow(profile)
	}
	for try := 0; try < 2; try++ {
		if open {
			openWindow(url, profile)
		}
		for i := 0; i < 20; i++ {
			time.Sleep(500 * time.Millisecond)
			if !windowReady() {
				continue
			}
			a.mu.Lock()
			on, mini, large := a.S.OnTop, a.S.Mini, a.S.TextSize == "large"
			a.mu.Unlock()
			placeWindow(place)
			if mini {
				sizeWindow(true, large)
			}
			if on {
				setOnTop(true)
			}
			a.mu.Lock()
			a.look()
			a.kept = true // the player just opened it, so don't tuck it away yet
			a.mu.Unlock()
			return
		}
		a.mu.Lock()
		connected := len(a.clients) > 0
		a.mu.Unlock()
		if connected {
			return // it's open as a normal browser tab
		}
		open = true
	}
}

func main() {
	if isEngine() {
		engineMain()
		return
	}
	noWindow := flag.Bool("no-window", false, "don't open the app window")
	dirFlag := flag.String("data", "", "folder for saved progress")
	flag.Parse()
	dir := *dirFlag
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = os.TempDir()
		}
		dir = filepath.Join(base, "ExileCoach")
	}
	os.MkdirAll(dir, 0o700)
	profile := filepath.Join(dir, "window")
	l, err := net.Listen("tcp", address)
	tookOver := err != nil
	if tookOver { // another copy is running, maybe an older version: ask it to close, then take over
		http.Post("http://"+address+"/do", "application/json", strings.NewReader(`{"Action":"quit"}`))
		for i := 0; i < 20 && err != nil; i++ {
			time.Sleep(250 * time.Millisecond)
			l, err = net.Listen("tcp", address)
		}
		if err != nil {
			return
		}
	}
	a := newApp(dir)
	a.mu.Lock()
	names, builds := readyBuilds()
	a.ready = names
	for _, b := range builds {
		if a.S.Build != nil && b.URL != "" && b.URL == a.S.Build.URL {
			a.S.Build = b // a refreshed file for the same guide keeps your ticks
		}
		for _, k := range a.S.Others {
			if k != nil && k.Build != nil && b.URL != "" && b.URL == k.Build.URL {
				k.Build = b
			}
		}
	}
	a.start()
	a.save()
	a.keyErrs = startHotkeys(a.keys(), a.hotkey)
	a.mu.Unlock()
	debug.FreeOSMemory() // reading a big log took more than the app needs from now on
	go a.poll()
	go a.watchUpdates()
	go a.tuckAway()
	go a.keepCount()
	go a.showApp("http://"+address, profile, !*noWindow, tookOver)
	fmt.Println(a.serve(l))
}
