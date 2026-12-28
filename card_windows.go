package main

import (
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	gdi32            = syscall.NewLazyDLL("gdi32.dll")
	pRegisterClass   = user32.NewProc("RegisterClassExW")
	pCreateWindow    = user32.NewProc("CreateWindowExW")
	pDefWindow       = user32.NewProc("DefWindowProcW")
	pDispatch        = user32.NewProc("DispatchMessageW")
	pSetTimer        = user32.NewProc("SetTimer")
	pKillTimer       = user32.NewProc("KillTimer")
	pInvalidate      = user32.NewProc("InvalidateRect")
	pBeginPaint      = user32.NewProc("BeginPaint")
	pEndPaint        = user32.NewProc("EndPaint")
	pGetDC           = user32.NewProc("GetDC")
	pReleaseDC       = user32.NewProc("ReleaseDC")
	pDrawText        = user32.NewProc("DrawTextW")
	pFillRect        = user32.NewProc("FillRect")
	pCursorPos       = user32.NewProc("GetCursorPos")
	pMonitorFrom     = user32.NewProc("MonitorFromPoint")
	pMonitorInfo     = user32.NewProc("GetMonitorInfoW")
	pThreadDPI       = user32.NewProc("SetThreadDpiAwarenessContext") // from Windows 10 1607 on
	pCreateFont      = gdi32.NewProc("CreateFontW")
	pCreateBrush     = gdi32.NewProc("CreateSolidBrush")
	pSelect          = gdi32.NewProc("SelectObject")
	pDeleteObject    = gdi32.NewProc("DeleteObject")
	pTextColor       = gdi32.NewProc("SetTextColor")
	pBackMode        = gdi32.NewProc("SetBkMode")
	pCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	pCompatibleImage = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt          = gdi32.NewProc("BitBlt")
	pDeleteDC        = gdi32.NewProc("DeleteDC")
)

type rect struct{ left, top, right, bottom int32 }

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	extraClass, extraWindow            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type paintInfo struct {
	dc       uintptr
	erase    int32
	area     rect
	restore  int32
	update   int32
	reserved [32]byte
}

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

// rgb writes a colour the way Windows wants it: blue, green, red.
func rgb(c uint32) uintptr { return uintptr(c>>16&0xFF | c&0xFF00 | c&0xFF<<16) }

const (
	wmPaint, wmTimer, wmShow = 0x000F, 0x0113, 0x8002
	drawWrap                 = 0x0010 | 0x0800 // break lines, and don't treat & as a shortcut
	drawMeasure              = 0x0400
	fullAlpha                = 242
)

var (
	cardOnce   sync.Once
	cardMu     sync.Mutex // guards what is below
	cardNow    *mouseCard
	cardFresh  bool
	cardLarge  bool
	cardUntil  time.Time
	cardWindow uintptr
	cardShown  time.Time // when a new card came up, and where the mouse was
	cardFrom   [2]int32
)

// showCard puts the card beside the mouse, or changes the one that is showing.
func showCard(c *mouseCard, fresh, large bool) {
	cardOnce.Do(func() {
		ready := make(chan bool)
		go cardLoop(ready)
		<-ready
	})
	cardMu.Lock()
	h := cardWindow
	if h == 0 || !fresh && time.Now().After(cardUntil) {
		cardMu.Unlock()
		return
	}
	cardNow, cardLarge, cardFresh = c, large, cardFresh || fresh
	cardUntil = time.Now().Add(cardTime)
	cardMu.Unlock()
	pPostMessage.Call(h, wmShow, 0, 0)
}

// hideCard takes the card away at once, and says whether there was one.
func hideCard() bool {
	cardMu.Lock()
	defer cardMu.Unlock()
	if cardWindow == 0 || time.Now().After(cardUntil) {
		return false
	}
	cardUntil = time.Now().Add(-time.Hour)
	pShowWindow.Call(cardWindow, 0)
	return true
}

// cardLoop owns the card's window, as Windows ties a window to the thread that made it.
func cardLoop(ready chan bool) {
	runtime.LockOSThread()
	if pThreadDPI.Find() == nil {
		pThreadDPI.Call(^uintptr(3)) // -4: draw in real pixels on every screen, so the text stays sharp
	}
	name, _ := syscall.UTF16PtrFromString("ExileCoachCard")
	class := windowClass{proc: syscall.NewCallback(cardProc), name: name}
	class.size = uint32(unsafe.Sizeof(class))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&class)))
	// Always on top, clicks go through, never in front, not on the taskbar.
	const style = 0x8 | 0x20 | 0x80000 | 0x08000000 | 0x80
	h, _, _ := pCreateWindow.Call(style, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0x80000000, 0, 0, 10, 10, 0, 0, 0, 0)
	cardMu.Lock()
	cardWindow = h
	cardMu.Unlock()
	ready <- true
	var m winMsg
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func cardProc(h, message, w, l uintptr) uintptr {
	switch message {
	case wmShow:
		placeCard(h)
	case wmTimer:
		cardMu.Lock()
		if doneReading() {
			cardUntil = time.Now()
		}
		left := time.Until(cardUntil)
		cardMu.Unlock()
		switch {
		case left <= 0:
			pKillTimer.Call(h, 1)
			pShowWindow.Call(h, 0)
		case left < 600*time.Millisecond:
			pLayered.Call(h, 0, uintptr(fullAlpha*left/(600*time.Millisecond)), 2)
		}
	case wmPaint:
		var p paintInfo
		dc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&p)))
		var r rect
		pWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		width, height := r.right-r.left, r.bottom-r.top
		mem, _, _ := pCompatibleDC.Call(dc) // drawn out of sight first, so it doesn't flicker
		image, _, _ := pCompatibleImage.Call(dc, uintptr(width), uintptr(height))
		old, _, _ := pSelect.Call(mem, image)
		cardMu.Lock()
		c, scale := cardNow, cardScale()
		cardMu.Unlock()
		drawCard(mem, c, scale, width, height, false)
		pBitBlt.Call(dc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, 0x00CC0020)
		pSelect.Call(mem, old)
		pDeleteObject.Call(image)
		pDeleteDC.Call(mem)
		pEndPaint.Call(h, uintptr(unsafe.Pointer(&p)))
	default:
		r, _, _ := pDefWindow.Call(h, message, w, l)
		return r
	}
	return 0
}

// doneReading says when to take the card away early: the player opens the game's own compare or details box, which it
// could cover, or moved on to something else. The caller holds cardMu.
func doneReading() bool {
	up := time.Since(cardShown)
	if up > 700*time.Millisecond && (down(0x10) || down(0x12)) { // Shift or Alt
		return true
	}
	x, y := cursor()
	dx, dy := float64(x-cardFrom[0]), float64(y-cardFrom[1])
	return up > 3*time.Second && math.Hypot(dx, dy) > float64(cardScreen.bottom-cardScreen.top)/4
}

// underCard says whether the app's own window is right where the card would go. It shows the same answer already.
func underCard(card rect) bool {
	h := window()
	if h == 0 || minimised() {
		return false
	}
	if on, _, _ := pVisible.Call(h); on == 0 {
		return false
	}
	var r rect
	pWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return card.left < r.right && r.left < card.right && card.top < r.bottom && r.top < card.bottom
}

func cursor() (x, y int32) {
	var p struct{ x, y int32 }
	pCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p.x, p.y
}

func screenAt(x, y int32) rect {
	h, _, _ := pMonitorFrom.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, 2)
	i := monitorInfo{}
	i.size = uint32(unsafe.Sizeof(i))
	pMonitorInfo.Call(h, uintptr(unsafe.Pointer(&i)))
	return i.monitor
}

var cardScreen rect // where the card is shown. Only its own thread uses it

// cardScale follows the height of the screen, as the game's own text does.
func cardScale() float64 {
	s := max(0.8, float64(cardScreen.bottom-cardScreen.top)/1080)
	if cardLarge {
		s *= 1.15
	}
	return s
}

// placeCard sizes the card and shows it next to the game's own description of the item, which is centred on the mouse.
func placeCard(h uintptr) {
	x, y := cursor()
	cardMu.Lock()
	c, fresh := cardNow, cardFresh
	cardFresh = false
	if fresh {
		cardScreen = screenAt(x, y)
		cardShown, cardFrom = time.Now(), [2]int32{x, y}
	}
	s, screen := cardScale(), cardScreen
	cardMu.Unlock()
	if c == nil {
		return
	}
	width := int32(300 * s)
	dc, _, _ := pGetDC.Call(h)
	height := drawCard(dc, c, s, width, 0, true)
	pReleaseDC.Call(h, dc)
	left, top := int32(0), int32(0)
	const noFocus, show = 0x0010, 0x0040
	if !fresh { // the new text may be taller, so keep it on the screen
		var r rect
		pWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		left, top = r.left, max(screen.top+8, min(r.top, screen.bottom-height-8))
	} else {
		tall := screen.bottom - screen.top
		gap := tall * 24 / 100
		if left = x - gap - width; x < (screen.left+screen.right)/2 {
			left = x + gap
		}
		left = max(screen.left+8, min(left, screen.right-width-8))
		top = max(screen.top+8, min(y-height/2, screen.bottom-height-8))
		if underCard(rect{left, top, left + width, top + height}) {
			hideCard()
			return
		}
	}
	pLayered.Call(h, 0, fullAlpha, 2)
	pSetWindowPos.Call(h, ^uintptr(0), uintptr(left), uintptr(top), uintptr(width), uintptr(height), noFocus|show)
	pInvalidate.Call(h, 0, 0)
	pSetTimer.Call(h, 1, 50, 0)
}

var cardColors = map[string]uint32{"ok": 0x7FC37E, "bad": 0xE8735F, "gold": 0xD9B26A, "dim": 0xA39880, "": 0xE9DFCB,
	"good": 0x7FC37E, "wait": 0xE3B75E, "no": 0xC9886F, "Normal": 0xC8C8C8, "Magic": 0x8A9CF0, "Rare": 0xF0E070, "Unique": 0xD07A3A}

// drawCard draws the card, or only measures how tall it gets.
func drawCard(dc uintptr, c *mouseCard, s float64, width, height int32, measure bool) int32 {
	if c == nil {
		return 0
	}
	fill := func(r rect, color uint32) {
		b, _, _ := pCreateBrush.Call(rgb(color))
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
		pDeleteObject.Call(b)
	}
	line := max(1, int32(s))
	if !measure {
		fill(rect{0, 0, width, height}, 0x6B5533)
		fill(rect{line, line, width - line, height - line}, 0x120E09)
		fill(rect{line, line, line + int32(4*s), height - line}, cardColors[c.Kind])
	}
	pBackMode.Call(dc, 1)
	pad := int32(12 * s)
	y := int32(9 * s)
	write := func(text string, size, weight int, face, color string, gap float64) {
		if text == "" {
			return
		}
		if _, ok := cardColors[color]; !ok { // such as the rarity of a rune, which is "Currency"
			color = "Normal"
		}
		f, _ := syscall.UTF16PtrFromString(face)
		font, _, _ := pCreateFont.Call(uintptr(-int32(float64(size)*s)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(f)))
		old, _, _ := pSelect.Call(dc, font)
		pTextColor.Call(dc, rgb(cardColors[color]))
		r := rect{pad + int32(4*s), y, width - pad, y}
		t, err := syscall.UTF16FromString(text)
		if err == nil {
			pDrawText.Call(dc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&r)), drawWrap|drawMeasure)
			if !measure {
				draw := rect{r.left, r.top, width - pad, r.bottom}
				pDrawText.Call(dc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&draw)), drawWrap)
			}
		}
		pSelect.Call(dc, old)
		pDeleteObject.Call(font)
		y = r.bottom + int32(gap*s)
	}
	write(c.Word, 20, 700, "Georgia", c.Kind, 1)
	write(c.Name, 14, 400, "Georgia", c.Rarity, 5)
	write(c.Big, 34, 700, "Georgia", c.BigKind, 0)
	write(c.BigName, 15, 700, "Segoe UI", c.BigKind, 6)
	for _, l := range c.Lines {
		write(l.Text, 15, 400, "Segoe UI", l.Kind, 3)
	}
	return y + int32(7*s)
}
