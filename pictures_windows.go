package main

import (
	"errors"
	"image"
	"runtime"
	"unsafe"
)

var (
	pClientRect     = user32.NewProc("GetClientRect")
	pClientToScreen = user32.NewProc("ClientToScreen")
	pGetDIBits      = gdi32.NewProc("GetDIBits")
)

type bitmapHeader struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, imageSize uint32
	perMeterX, perMeterY   int32
	used, important        uint32
}

// gamePicture takes one picture of the game's window as it is on the screen. It asks Windows for it, not the game.
func gamePicture() (image.Image, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pThreadDPI.Find() == nil { // real pixels, also on a screen that is scaled
		old, _, _ := pThreadDPI.Call(^uintptr(3))
		defer pThreadDPI.Call(old)
	}
	h := titled(gameTitle)
	if h == 0 || frontTitle() != gameTitle {
		return nil, errors.New("press the key while you are in the game")
	}
	var r rect
	var at struct{ x, y int32 }
	pClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	pClientToScreen.Call(h, uintptr(unsafe.Pointer(&at)))
	width, height := r.right, r.bottom
	if width < 640 || height < 480 {
		return nil, errors.New("the game's window is too small")
	}
	failed := errors.New("Windows couldn't take the picture")
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return nil, failed
	}
	defer pReleaseDC.Call(0, screen)
	dc, _, _ := pCompatibleDC.Call(screen)
	defer pDeleteDC.Call(dc)
	bitmap, _, _ := pCompatibleImage.Call(screen, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, failed
	}
	defer pDeleteObject.Call(bitmap)
	old, _, _ := pSelect.Call(dc, bitmap)
	const copyPixels = 0x00CC0020
	ok, _, _ := pBitBlt.Call(dc, 0, 0, uintptr(width), uintptr(height), screen, uintptr(at.x), uintptr(at.y), copyPixels)
	pSelect.Call(dc, old)
	if ok == 0 {
		return nil, failed
	}
	head := bitmapHeader{width: width, height: -height, planes: 1, bits: 32} // a negative height puts the top row first
	head.size = uint32(unsafe.Sizeof(head))
	img := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	if n, _, _ := pGetDIBits.Call(dc, bitmap, 0, uintptr(height), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&head)), 0); n == 0 {
		return nil, failed
	}
	for i := 0; i < len(img.Pix); i += 4 { // Windows writes blue first
		img.Pix[i], img.Pix[i+2], img.Pix[i+3] = img.Pix[i+2], img.Pix[i], 255
	}
	return img, nil
}
