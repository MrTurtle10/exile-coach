package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// This file is for when Windows won't let the app write in the game's folder. That is nearly always ransomware
// protection (Controlled folder access), which guards Documents. The app doesn't work around it: it keeps the file
// in its own folder, and the player allows the app or copies the file over.

// heldFile is a file that belongs in the game's folder and couldn't be written there.
type heldFile struct {
	Path, Copy string // where it belongs, and where it is now
	Guard      bool   // Windows says ransomware protection is on
}

// place writes a file for the game. When Windows refuses, it keeps a copy for the player and says so in Held.
func (a *App) place(kind, path string, data []byte) error {
	err := os.WriteFile(path, data, 0o644)
	if err == nil {
		a.unhold(kind)
		return nil
	}
	a.oops("saving the " + kind + ": " + err.Error())
	if st, e := os.Stat(path); e == nil && st.Mode().Perm()&0o200 == 0 {
		return errors.New(filepath.Base(path) + " is set to read-only. Right-click it in " + filepath.Dir(path) + ", choose Properties and take the tick off")
	}
	dir := filepath.Join(a.dir, "for the game")
	held := filepath.Join(dir, filepath.Base(path))
	if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(held, data, 0o644) != nil {
		return errors.New("Windows wouldn't let me save " + filepath.Base(path) + ". Is the disk full?")
	}
	if a.S.Held == nil {
		a.S.Held = map[string]heldFile{}
	}
	a.S.Held[kind] = heldFile{path, held, folderGuard()}
	return nil
}

// unhold forgets a kept copy once the real file is in place.
func (a *App) unhold(kind string) {
	if h, ok := a.S.Held[kind]; ok {
		os.Remove(h.Copy)
		delete(a.S.Held, kind)
	}
}

// heldState says what still waits to be copied. A copy the player has put in place is done.
func (a *App) heldState() obj {
	if len(a.S.Held) > 0 && time.Since(a.heldAt) > 2*time.Second {
		a.heldAt = time.Now()
		for kind, h := range a.S.Held {
			want, err := os.ReadFile(h.Copy)
			if errors.Is(err, fs.ErrNotExist) {
				delete(a.S.Held, kind) // moved instead of copied, or thrown away
				continue
			}
			if there, e := os.ReadFile(h.Path); err == nil && e == nil && bytes.Equal(want, there) {
				a.unhold(kind)
			}
		}
	}
	v := obj{}
	for kind, h := range a.S.Held {
		v[kind] = obj{"file": filepath.Base(h.Copy), "folder": filepath.Base(filepath.Dir(h.Path)), "guard": h.Guard}
	}
	return v
}

// showHeld opens the kept copy and the folder it belongs in, side by side for the player.
func (a *App) showHeld(kind string) error {
	h, ok := a.S.Held[kind]
	if !ok {
		return errors.New("there is nothing left to copy")
	}
	if a.S.OnTop {
		setOnTop(false)
		a.lowered = time.Now()
	}
	return errors.Join(openFolder(filepath.Dir(h.Path)), openFolder(filepath.Dir(h.Copy)))
}
