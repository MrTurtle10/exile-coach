package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// keyJobs are the four things a key can do, in the order of their numbers.
var keyJobs = []string{"check", "I wear it", "search", "hide or show"}

var defaultKeys = []string{"F6", "F7", "F8", "F9"}

const modAlt, modCtrl, modShift = 1, 2, 4 // as Windows counts them

// parseKey reads a key such as "Ctrl+Shift+F6". Only F1 to F12 and the two side buttons of a mouse count, because
// letters are needed for typing.
func parseKey(s string) (mods, code int, ok bool) {
	parts := strings.Split(s, "+")
	for _, p := range parts[:len(parts)-1] {
		bit := map[string]int{"Ctrl": modCtrl, "Alt": modAlt, "Shift": modShift}[p]
		if bit == 0 || mods&bit != 0 {
			return 0, 0, false
		}
		mods |= bit
	}
	name := parts[len(parts)-1]
	if name == "Mouse4" || name == "Mouse5" {
		return mods, int(name[5] - '0' + 1), true // 5 and 6 are the side buttons
	}
	n, err := strconv.Atoi(strings.TrimPrefix(name, "F"))
	if err != nil || name != "F"+strconv.Itoa(n) || n < 1 || n > 12 {
		return 0, 0, false
	}
	return mods, 0x6F + n, true // 0x70 is F1
}

// onMouse says whether a key is a side button of the mouse.
func onMouse(code int) bool { return code == 5 || code == 6 }

// sameKey ignores the order, so "Alt+Ctrl+F6" is "Ctrl+Alt+F6".
func sameKey(a, b string) bool {
	m, c, ok := parseKey(a)
	n, d, also := parseKey(b)
	return ok && also && m == n && c == d
}

// keys are the player's four keys. A damaged list gives the usual ones.
func (a *App) keys() []string {
	if len(a.S.Keys) != len(defaultKeys) {
		return defaultKeys
	}
	for i, k := range a.S.Keys {
		if _, _, ok := parseKey(k); !ok || slices.ContainsFunc(a.S.Keys[:i], func(o string) bool { return sameKey(o, k) }) {
			return defaultKeys
		}
	}
	return a.S.Keys
}

// key names the key for a job, counted from 1.
func (a *App) key(job int) string { return a.keys()[job-1] }

func keyTaken(key string) string {
	return key + " is taken by Windows or another program. Pick another key in Setup, or use the buttons."
}

// lostKey says whether the key for a job doesn't work.
func (a *App) lostKey(job int) bool {
	return slices.ContainsFunc(a.keyErrs, func(e string) bool { return strings.HasPrefix(e, a.key(job)+" ") })
}

// changeKey gives a job another key. The old one stays when the new one can't be had. It must not hold
// App.mu while it asks Windows: the thread that owns the keys may be waiting for that lock.
func (a *App) changeKey(job int, key string) error {
	a.keyMu.Lock()
	defer a.keyMu.Unlock()
	a.mu.Lock()
	keys := slices.Clone(a.keys())
	a.mu.Unlock()
	mods, code, ok := parseKey(key)
	if !ok || job < 1 || job > len(keys) {
		return errors.New("pick one of F1 to F12 or a side button of your mouse, alone or with Ctrl, Alt or Shift")
	}
	if code == 0x73 && mods&modAlt != 0 {
		return errors.New("Alt+F4 closes windows, so pick another key")
	}
	for i, k := range keys {
		if i != job-1 && sameKey(k, key) {
			return errors.New(key + ` is already your key for "` + keyJobs[i] + `". Pick another one`)
		}
	}
	old := keys[job-1]
	if !setHotkey(job, key) {
		return errors.New(key + " is taken by Windows or another program, so I kept " + old + ". Pick another key")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.keyErrs = slices.DeleteFunc(a.keyErrs, func(e string) bool { return strings.HasPrefix(e, old+" ") })
	keys[job-1] = key
	a.S.Keys = keys
	a.save()
	a.push()
	return nil
}
