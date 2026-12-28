package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Pictures of what you wear come from your own screen: with the inventory open, one key press takes one picture of the
// slots, and the app cuts each item out of it. The app has none of the game's art, and the pictures stay on the PC.

// Picture says which item the picture of a slot shows. With another item on, it no longer counts.
type Picture struct {
	Item string
	At   int64
}

// The game draws its inventory at the right edge and makes it as tall as the window. These places were measured on a
// window of 2558 by 1438: x counts from the right edge.
const measuredHeight = 1438

var slotPlaces = map[string]image.Rectangle{
	set1Main:      image.Rect(784, 168, 648, 440),
	set1Off:       image.Rect(234, 168, 98, 440),
	"Helmet":      image.Rect(508, 152, 374, 284),
	"Body armour": image.Rect(508, 308, 374, 510),
	"Gloves":      image.Rect(682, 466, 546, 598),
	"Boots":       image.Rect(336, 466, 200, 598),
	"Belt":        image.Rect(508, 536, 374, 598),
	"Amulet":      image.Rect(336, 292, 270, 354),
	"Left ring":   image.Rect(612, 378, 546, 440),
	"Right ring":  image.Rect(336, 378, 270, 440),
	"Life flask":  image.Rect(646, 624, 582, 752),
	"Mana flask":  image.Rect(300, 624, 234, 752),
}

func init() { // Rect sorts its corners, and here the left side is the larger number
	for slot, r := range slotPlaces {
		slotPlaces[slot] = image.Rectangle{Min: image.Pt(-r.Max.X, r.Min.Y), Max: image.Pt(-r.Min.X, r.Max.Y)}
	}
}

// titlePlate is the golden plate above the inventory. Without it, the inventory isn't open.
var titlePlate = image.Rect(-603, 74, -278, 106)

// placeIn finds a measured place in a picture of the whole game window.
func placeIn(r, all image.Rectangle) image.Rectangle {
	at := func(v int) int { return v * all.Dy() / measuredHeight }
	return image.Rect(all.Max.X+at(r.Min.X), all.Min.Y+at(r.Min.Y), all.Max.X+at(r.Max.X), all.Min.Y+at(r.Max.Y)).Intersect(all)
}

// cutPictures cuts the slots out of a picture of the game.
func cutPictures(screen image.Image) (map[string]image.Image, error) {
	var red, green, blue, n int
	plate := placeIn(titlePlate, screen.Bounds())
	for y := plate.Min.Y; y < plate.Max.Y; y += 2 {
		for x := plate.Min.X; x < plate.Max.X; x += 2 {
			r, g, b, _ := screen.At(x, y).RGBA()
			red, green, blue, n = red+int(r>>8), green+int(g>>8), blue+int(b>>8), n+1
		}
	}
	switch {
	case n == 0:
		return nil, errors.New("the game's window is too small")
	case red+green+blue == 0:
		return nil, errors.New("the picture came out black. Set the game to Windowed Fullscreen and try again")
	case red/n < 90 || red < green || green*10 < blue*13:
		return nil, errors.New("I can't see your inventory. Open it in game, close what lies over it, and press the key again")
	}
	out := map[string]image.Image{}
	for slot, r := range slotPlaces {
		at := placeIn(r, screen.Bounds())
		cut := image.NewRGBA(image.Rect(0, 0, at.Dx(), at.Dy()))
		draw.Draw(cut, cut.Bounds(), screen, at.Min, draw.Src)
		out[slot] = cut
	}
	return out, nil
}

func (a *App) pictureFile(slot string) string {
	who := sha256.Sum256([]byte(a.S.Hero))
	return filepath.Join(a.dir, "pictures", fmt.Sprintf("%x-%d.jpg", who[:6], slices.Index(slotOrder, slot)))
}

// takePictures runs for the key press after the player asked for pictures. It reads the screen once.
func (a *App) takePictures() error {
	screen, err := gamePicture()
	if err != nil {
		return err
	}
	cuts, err := cutPictures(screen)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(a.dir, "pictures"), 0o700); err != nil {
		return errors.New("the pictures can't be saved")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	mine := map[string]Picture{}
	for slot, cut := range cuts {
		w, worn := a.S.Worn[slot]
		if !worn {
			continue
		}
		var b bytes.Buffer
		if jpeg.Encode(&b, cut, &jpeg.Options{Quality: 90}) != nil || os.WriteFile(a.pictureFile(slot), b.Bytes(), 0o600) != nil {
			return errors.New("the pictures can't be saved")
		}
		mine[slot] = Picture{w.Name, time.Now().UnixMilli()}
	}
	if len(mine) == 0 {
		return errors.New("save what you wear first, so I know which item each picture shows")
	}
	if a.S.Pictures == nil {
		a.S.Pictures = map[string]map[string]Picture{}
	}
	a.S.Pictures[a.S.Hero] = mine
	a.shooting = false
	return nil
}

// pictures gives the page the address of each picture that still shows what you wear.
func (a *App) pictures() map[string]string {
	out := map[string]string{}
	for slot, p := range a.S.Pictures[a.S.Hero] {
		if w, ok := a.S.Worn[slot]; ok && w.Name == p.Item {
			out[slot] = fmt.Sprintf("/picture/%d?%d", slices.Index(slotOrder, slot), p.At)
		}
	}
	return out
}

// swapRings trades the two ring pictures: the game doesn't say which ring is on which hand.
func (a *App) swapRings() {
	mine := a.S.Pictures[a.S.Hero]
	l, okL := mine["Left ring"]
	r, okR := mine["Right ring"]
	if !okL || !okR {
		return
	}
	left, right := a.pictureFile("Left ring"), a.pictureFile("Right ring")
	x, err1 := os.ReadFile(left)
	y, err2 := os.ReadFile(right)
	if err1 != nil || err2 != nil || os.WriteFile(left, y, 0o600) != nil || os.WriteFile(right, x, 0o600) != nil {
		return
	}
	now := time.Now().UnixMilli() // a new address, so the page doesn't show the old one
	mine["Left ring"], mine["Right ring"] = Picture{l.Item, now}, Picture{r.Item, now}
}

func (a *App) servePicture(w http.ResponseWriter, r *http.Request) {
	var n int
	if _, err := fmt.Sscanf(r.PathValue("slot"), "%d", &n); err != nil || n < 0 || n >= len(slotOrder) {
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	file := a.pictureFile(slotOrder[n])
	a.mu.Unlock()
	b, err := os.ReadFile(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Write(b)
}
