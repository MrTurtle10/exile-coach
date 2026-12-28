package main

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"
)

// fakeInventory is a dark window with the golden plate and one coloured square for each slot.
func fakeInventory(width, height int, plate bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(img.Bounds(), color.RGBA{12, 10, 10, 255})
	if plate {
		fill(placeIn(titlePlate, img.Bounds()), color.RGBA{182, 167, 110, 255})
	}
	for i, slot := range slotOrder {
		if r, ok := slotPlaces[slot]; ok {
			fill(placeIn(r, img.Bounds()), color.RGBA{uint8(40 + i*10), 0, 200, 255})
		}
	}
	return img
}

func TestPictures(t *testing.T) {
	for _, size := range [][2]int{{2560, 1440}, {1920, 1080}, {3440, 1440}, {1280, 720}} {
		cuts, err := cutPictures(fakeInventory(size[0], size[1], true))
		if err != nil || len(cuts) != len(slotPlaces) {
			t.Fatal(size, err, len(cuts))
		}
		for i, slot := range slotOrder {
			if c, ok := cuts[slot]; ok {
				b := c.Bounds()
				for _, p := range []image.Point{b.Min, b.Max.Sub(image.Pt(1, 1))} {
					if r, _, _, _ := c.At(p.X, p.Y).RGBA(); int(r>>8) != 40+i*10 {
						t.Errorf("%v %s has another slot in it", size, slot)
					}
				}
			}
		}
	}
	for _, img := range []*image.RGBA{fakeInventory(1920, 1080, false), image.NewRGBA(image.Rect(0, 0, 1920, 1080)), image.NewRGBA(image.Rect(0, 0, 4, 4))} {
		if _, err := cutPictures(img); err == nil {
			t.Error("a picture without the inventory was taken")
		}
	}
}

// A picture only counts while the same item is on, and the rings can trade places.
func TestPictureOfItem(t *testing.T) {
	a, _ := realApp(t, "10")
	a.dir = t.TempDir()
	a.S.Worn = map[string]Item{"Left ring": {Name: "One"}, "Right ring": {Name: "Two"}, "Helmet": {Name: "Old"}}
	a.S.Pictures = map[string]map[string]Picture{a.S.Hero: {"Left ring": {"One", 1}, "Right ring": {"Two", 1}, "Helmet": {"Other", 1}}}
	if p := a.pictures(); len(p) != 2 || p["Helmet"] != "" {
		t.Error(p)
	}
	os.MkdirAll(a.dir+"/pictures", 0o700)
	os.WriteFile(a.pictureFile("Left ring"), []byte("l"), 0o600)
	os.WriteFile(a.pictureFile("Right ring"), []byte("r"), 0o600)
	a.swapRings()
	if b, _ := os.ReadFile(a.pictureFile("Left ring")); string(b) != "r" || len(a.pictures()) != 2 {
		t.Error("the rings didn't swap", string(b))
	}
}
