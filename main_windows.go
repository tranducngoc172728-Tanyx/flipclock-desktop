//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

func u(n string) *syscall.LazyProc { return user.NewProc(n) }
func g(n string) *syscall.LazyProc { return gdi.NewProc(n) }
func k(n string) *syscall.LazyProc { return kernel.NewProc(n) }

var (
	register      = u("RegisterClassExW")
	createWindow  = u("CreateWindowExW")
	defWindow     = u("DefWindowProcW")
	showWindow    = u("ShowWindow")
	updateWindow  = u("UpdateWindow")
	getMessage    = u("GetMessageW")
	translate     = u("TranslateMessage")
	dispatch      = u("DispatchMessageW")
	quit          = u("PostQuitMessage")
	destroy       = u("DestroyWindow")
	loadCursor    = u("LoadCursorW")
	loadIcon      = u("LoadIconW")
	beginPaint    = u("BeginPaint")
	endPaint      = u("EndPaint")
	invalidate    = u("InvalidateRect")
	clientRect    = u("GetClientRect")
	getDC         = u("GetDC")
	releaseDC     = u("ReleaseDC")
	fillRect      = u("FillRect")
	drawText      = u("DrawTextW")
	setTimer      = u("SetTimer")
	killTimer     = u("KillTimer")
	setPos        = u("SetWindowPos")
	enumMon       = u("EnumDisplayMonitors")
	monInfo       = u("GetMonitorInfoW")
	cursorPos     = u("GetCursorPos")
	setForeground = u("SetForegroundWindow")
	createMenu    = u("CreatePopupMenu")
	appendMenu    = u("AppendMenuW")
	trackMenu     = u("TrackPopupMenu")
	destroyMenu   = u("DestroyMenu")
	msgBox        = u("MessageBoxW")
	createDC      = g("CreateCompatibleDC")
	createBitmap  = g("CreateCompatibleBitmap")
	selectObj     = g("SelectObject")
	deleteObj     = g("DeleteObject")
	deleteDC      = g("DeleteDC")
	stock         = g("GetStockObject")
	brushColor    = g("SetDCBrushColor")
	roundRect     = g("RoundRect")
	createFont    = g("CreateFontW")
	textColor     = g("SetTextColor")
	bkMode        = g("SetBkMode")
	bitBlt        = g("BitBlt")
	stretchBlt    = g("StretchBlt")
	stretchMode   = g("SetStretchBltMode")
	saveDC        = g("SaveDC")
	restoreDC     = g("RestoreDC")
	excludeClip   = g("ExcludeClipRect")
	getLocal      = k("GetLocalTime")
	getModule     = k("GetModuleHandleW")
	createMutex   = k("CreateMutexW")
	closeHandle   = k("CloseHandle")
	execState     = k("SetThreadExecutionState")
	powerStatus   = k("GetSystemPowerStatus")
)

const (
	wmDestroy   = 0x0002
	wmSize      = 0x0005
	wmPaint     = 0x000f
	wmClose     = 0x0010
	wmErase     = 0x0014
	wmDisplay   = 0x007e
	wmKey       = 0x0100
	wmTimer     = 0x0113
	wmMouseMove = 0x0200
	wmLButton   = 0x0201
	wmRButton   = 0x0204
	wmPower     = 0x0218
	wmSetting   = 0x001a
	srccopy     = 0x00cc0020
)

type point struct{ X, Y int32 }
type wndClass struct {
	Size, Style                                                uint32
	Proc                                                       uintptr
	ClsExtra, WndExtra                                         int32
	Instance, Icon, Cursor, Background, Menu, Class, IconSmall uintptr
}
type message struct {
	Wnd            uintptr
	Msg            uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
	Device        [32]uint16
}
type monitor struct {
	R       rect
	Device  string
	Primary bool
}
type systemTime struct{ Year, Month, Weekday, Day, Hour, Minute, Second, Milliseconds uint16 }
type sysPower struct {
	AC, Flag, Percent, Reserved byte
	Life, Full                  uint32
}
type config struct {
	Monitor   string `json:"monitor"`
	KeepAwake bool   `json:"keepAwake"`
	Animation bool   `json:"animation"`
}

var cfg = config{KeepAwake: true, Animation: true}
var monitors []monitor
var hwnd uintptr
var target string
var activePower, powerFailed bool
var cards [3]rect
var dateRect rect
var controls rect
var width, height int32
var dateText string
var fonts [3]uintptr
var showControlsUntil time.Time
var lastMouse point
var lastMouseValid bool
var showingControls bool
var ready bool
var lastValues [3]string
var started [3]time.Time
var oldCard, newCard [3]surface
var scratch surface
var background uintptr
var clockProc uintptr
var menuActive bool
var settingsPath string

type surface struct {
	dc, bmp, old uintptr
	w, h         int32
}

func str(s string) *uint16         { p, _ := syscall.UTF16PtrFromString(s); return p }
func num(v int32) uintptr          { return uintptr(v) }
func color(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }
func alert(s string) {
	msgBox.Call(0, uintptr(unsafe.Pointer(str(s))), uintptr(unsafe.Pointer(str("Flip Clock"))), 0x40)
}
func getConfig() {
	if p, e := os.UserConfigDir(); e == nil {
		settingsPath = filepath.Join(p, "FlipClockNative", "settings.json")
		if b, e := os.ReadFile(settingsPath); e == nil {
			temp := cfg
			if json.Unmarshal(b, &temp) == nil {
				cfg = temp
			}
		}
	}
}
func saveConfig() {
	if settingsPath == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(settingsPath), 0700) != nil {
		return
	}
	b, e := json.MarshalIndent(cfg, "", "  ")
	if e == nil {
		_ = os.WriteFile(settingsPath, b, 0600)
	}
}

var monitorCallback = syscall.NewCallback(func(h, dc, r, l uintptr) uintptr {
	var m monitorInfo
	m.Size = uint32(unsafe.Sizeof(m))
	if v, _, _ := monInfo.Call(h, uintptr(unsafe.Pointer(&m))); v != 0 {
		monitors = append(monitors, monitor{m.Monitor, syscall.UTF16ToString(m.Device[:]), m.Flags&1 != 0})
	}
	return 1
})

func enumerate() {
	monitors = nil
	enumMon.Call(0, 0, monitorCallback, 0)
}
func chooseMonitor() monitor {
	for _, m := range monitors {
		if m.Device == cfg.Monitor {
			return m
		}
	}
	var p point
	cursorPos.Call(uintptr(unsafe.Pointer(&p)))
	for _, m := range monitors {
		if p.X >= m.R.Left && p.X < m.R.Right && p.Y >= m.R.Top && p.Y < m.R.Bottom {
			return m
		}
	}
	for _, m := range monitors {
		if m.Primary {
			return m
		}
	}
	if len(monitors) > 0 {
		return monitors[0]
	}
	return monitor{R: rect{0, 0, 1280, 720}}
}
func moveTo(m monitor) {
	target = m.Device
	setPos.Call(hwnd, 0, num(m.R.Left), num(m.R.Top), num(m.R.w()), num(m.R.h()), 0x0014)
	invalidate.Call(hwnd, 0, 0)
}
func (s *surface) close() {
	if s.dc != 0 {
		selectObj.Call(s.dc, s.old)
		deleteObj.Call(s.bmp)
		deleteDC.Call(s.dc)
	}
	*s = surface{}
}
func (s *surface) init(dc uintptr, w, h int32) bool {
	s.close()
	if w <= 0 || h <= 0 {
		return false
	}
	s.dc, _, _ = createDC.Call(dc)
	if s.dc == 0 {
		return false
	}
	s.bmp, _, _ = createBitmap.Call(dc, num(w), num(h))
	if s.bmp == 0 {
		deleteDC.Call(s.dc)
		*s = surface{}
		return false
	}
	s.old, _, _ = selectObj.Call(s.dc, s.bmp)
	s.w = w
	s.h = h
	return true
}
func font(h int32, weight uintptr) uintptr {
	f, _, _ := createFont.Call(num(-max(1, h)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(str("Segoe UI"))))
	return f
}
func fill(dc uintptr, r rect, c uintptr) {
	brushColor.Call(dc, c)
	fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), background)
}
func text(dc uintptr, r rect, s string, f, c uintptr) {
	if f == 0 {
		return
	}
	old, _, _ := selectObj.Call(dc, f)
	bkMode.Call(dc, 1)
	textColor.Call(dc, c)
	drawText.Call(dc, uintptr(unsafe.Pointer(str(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x0001|0x0004|0x0020|0x0800)
	selectObj.Call(dc, old)
}
func renderCard(s *surface, v string) {
	if s.dc == 0 {
		return
	}
	dc := s.dc
	w, h := s.w, s.h
	fill(dc, rect{0, 0, w, h}, color(8, 8, 8))
	pen, _, _ := stock.Call(8)
	op, _, _ := selectObj.Call(dc, pen)
	ob, _, _ := selectObj.Call(dc, background)
	brushColor.Call(dc, color(35, 35, 37))
	roundRect.Call(dc, 0, 0, num(w), num(h), num(max(6, w/16)), num(max(6, w/16)))
	selectObj.Call(dc, ob)
	selectObj.Call(dc, op)
	text(dc, rect{0, -h / 28, w, h - h/28}, v, fonts[0], color(239, 239, 239))
	fill(dc, rect{0, h/2 - 1, w, h/2 + max(1, h/160)}, color(8, 8, 8))
}
func blit(dst uintptr, x, y, w, h int32, src uintptr, sx, sy int32) {
	if w > 0 && h > 0 {
		bitBlt.Call(dst, num(x), num(y), num(w), num(h), src, num(sx), num(sy), srccopy)
	}
}
func resize() {
	var r rect
	clientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	width, height = r.w(), r.h()
	cards, dateRect = layout(width, height)
	controls = rect{max(0, width-420), 0, width, max(48, height/14)}
	for i := range fonts {
		if fonts[i] != 0 {
			deleteObj.Call(fonts[i])
		}
	}
	fonts[0] = font(cards[0].h()*75/100, 700)
	fonts[1] = font(max(14, cards[0].h()/15), 400)
	fonts[2] = font(max(13, min(19, height/45)), 400)
	dc, _, _ := getDC.Call(hwnd)
	if dc == 0 {
		return
	}
	defer releaseDC.Call(hwnd, dc)
	ready = true
	for i := range cards {
		a := oldCard[i].init(dc, cards[i].w(), cards[i].h())
		b := newCard[i].init(dc, cards[i].w(), cards[i].h())
		ready = ready && a && b
		renderCard(&oldCard[i], lastValues[i])
		renderCard(&newCard[i], lastValues[i])
		started[i] = time.Time{}
	}
	ready = scratch.init(dc, cards[0].w(), cards[0].h()) && ready
	invalidate.Call(hwnd, 0, 0)
}
func applyPower() {
	var p sysPower
	v, _, _ := powerStatus.Call(uintptr(unsafe.Pointer(&p)))
	want := v != 0 && shouldKeepAwake(cfg.KeepAwake, p.AC)
	if want == activePower && !powerFailed {
		return
	}
	flags := uintptr(0x80000000)
	if want {
		flags |= 3
	}
	res, _, _ := execState.Call(flags)
	powerFailed = res == 0
	if !powerFailed {
		activePower = want
	}
}
func readClock(animate bool) {
	var t systemTime
	getLocal.Call(uintptr(unsafe.Pointer(&t)))
	vals := [3]string{fmt.Sprintf("%02d", t.Hour), fmt.Sprintf("%02d", t.Minute), fmt.Sprintf("%02d", t.Second)}
	now := time.Now()
	for i, v := range vals {
		if v != lastValues[i] {
			if ready {
				oldCard[i], newCard[i] = newCard[i], oldCard[i]
				renderCard(&newCard[i], v)
			}
			if cfg.Animation && animate && ready && lastValues[i] != "" {
				started[i] = now
				setTimer.Call(hwnd, 2, 33, 0)
			} else {
				started[i] = time.Time{}
			}
			lastValues[i] = v
			invalidate.Call(hwnd, uintptr(unsafe.Pointer(&cards[i])), 0)
		}
	}
	d := dateLabel(t.Day, t.Month, t.Year, t.Weekday)
	if d != dateText {
		dateText = d
		invalidate.Call(hwnd, uintptr(unsafe.Pointer(&dateRect)), 0)
	}
	applyPower()
	killTimer.Call(hwnd, 1)
	setTimer.Call(hwnd, 1, uintptr(nextTick(t.Milliseconds)), 0)
	if showingControls && !menuActive && now.After(showControlsUntil) {
		showingControls = false
		invalidate.Call(hwnd, uintptr(unsafe.Pointer(&controls)), 0)
		invalidate.Call(hwnd, 0, 0)
	}
}
func drawCard(dc uintptr, i int, now time.Time) {
	r := cards[i]
	if !ready {
		fill(dc, r, color(35, 35, 37))
		text(dc, r, lastValues[i], fonts[0], color(239, 239, 239))
		return
	}
	s := scratch
	w, h := s.w, s.h
	newS, oldS := newCard[i], oldCard[i]
	blit(s.dc, 0, 0, w, h, newS.dc, 0, 0)
	if !started[i].IsZero() {
		p := float64(now.Sub(started[i])) / float64(240*time.Millisecond)
		if p < 1 && p >= 0 {
			half := h / 2
			blit(s.dc, 0, half, w, h-half, oldS.dc, 0, half)
			stretchMode.Call(s.dc, 3)
			if p < .5 {
				hh := int32(float64(half) * (1 - 2*p))
				if hh > 0 {
					stretchBlt.Call(s.dc, 0, num(half-hh), num(w), num(hh), oldS.dc, 0, 0, num(w), num(half), srccopy)
				}
			} else {
				hh := int32(float64(h-half) * (2*p - 1))
				if hh > 0 {
					stretchBlt.Call(s.dc, 0, num(half), num(w), num(hh), newS.dc, 0, num(half), num(w), num(h-half), srccopy)
				}
			}
			fill(s.dc, rect{0, half - 1, w, half + 1}, color(8, 8, 8))
		}
	}
	blit(dc, r.Left, r.Top, w, h, s.dc, 0, 0)
}
func paint() {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer func() { endPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps))) }()
	saved, _, _ := saveDC.Call(dc)
	if saved != 0 {
		for _, r := range cards {
			excludeClip.Call(dc, num(r.Left), num(r.Top), num(r.Right), num(r.Bottom))
		}
	}
	fill(dc, ps.Paint, color(8, 8, 8))
	if saved != 0 {
		restoreDC.Call(dc, saved)
	}
	now := time.Now()
	for i, r := range cards {
		if intersects(ps.Paint, r) {
			drawCard(dc, i, now)
		}
	}
	if intersects(ps.Paint, dateRect) {
		text(dc, dateRect, dateText, fonts[1], color(155, 155, 160))
	}
	if showingControls {
		if intersects(ps.Paint, controls) {
			r := controls
			r.Right -= 60
			text(dc, r, "Màn hình / Cài đặt  ▾", fonts[2], color(160, 160, 165))
			r = controls
			r.Left = r.Right - 60
			text(dc, r, "×", fonts[2], color(210, 210, 215))
		}
		r := rect{0, height - 55, width, height - 12}
		if intersects(ps.Paint, r) {
			text(dc, r, "Chuột phải hoặc M: tùy chọn   •   Esc: thoát", fonts[2], color(110, 110, 115))
		}
	}
}
func reveal() {
	showControlsUntil = time.Now().Add(4 * time.Second)
	if !showingControls {
		showingControls = true
		invalidate.Call(hwnd, 0, 0)
	}
}
func menu() {
	if menuActive {
		return
	}
	menuActive = true
	defer func() { menuActive = false; reveal() }()
	enumerate()
	m, _, _ := createMenu.Call()
	if m == 0 {
		return
	}
	defer destroyMenu.Call(m)
	add := func(id uintptr, s string, checked bool) {
		flags := uintptr(0)
		if checked {
			flags = 8
		}
		appendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(str(s))))
	}
	choices := append([]monitor(nil), monitors...)
	for i, mon := range choices {
		label := fmt.Sprintf("Màn hình %d — %dx%d", i+1, mon.R.w(), mon.R.h())
		if mon.Primary {
			label += " (chính)"
		}
		add(uintptr(100+i), label, mon.Device == target)
	}
	appendMenu.Call(m, 0x800, 0, 0)
	add(1, "Giữ máy và màn hình thức (khi cắm sạc)", cfg.KeepAwake)
	if powerFailed {
		appendMenu.Call(m, 1, 0, uintptr(unsafe.Pointer(str("Windows không chấp nhận yêu cầu nguồn"))))
	}
	add(2, "Hiệu ứng lật số", cfg.Animation)
	appendMenu.Call(m, 0x800, 0, 0)
	add(3, "Thoát Flip Clock  (Esc)", false)
	var p point
	cursorPos.Call(uintptr(unsafe.Pointer(&p)))
	setForeground.Call(hwnd)
	cmd, _, _ := trackMenu.Call(m, 0x0100|0x0002, num(p.X), num(p.Y), 0, hwnd, 0)
	switch {
	case cmd >= 100 && int(cmd-100) < len(choices):
		mon := choices[cmd-100]
		cfg.Monitor = mon.Device
		saveConfig()
		moveTo(mon)
	case cmd == 1:
		cfg.KeepAwake = !cfg.KeepAwake
		applyPower()
		saveConfig()
	case cmd == 2:
		cfg.Animation = !cfg.Animation
		saveConfig()
		if !cfg.Animation {
			for i := range started {
				started[i] = time.Time{}
			}
			killTimer.Call(hwnd, 2)
			invalidate.Call(hwnd, 0, 0)
		}
	case cmd == 3:
		destroy.Call(hwnd)
	}
}
func wnd(h uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case wmErase:
		return 1
	case wmSize:
		if hwnd != 0 && background != 0 {
			resize()
		}
		return 0
	case wmPaint:
		if hwnd != 0 {
			paint()
			return 0
		}
	case wmTimer:
		switch w {
		case 1:
			readClock(true)
		case 2:
			now := time.Now()
			any := false
			for i, t := range started {
				if !t.IsZero() {
					if now.Sub(t) >= 240*time.Millisecond {
						started[i] = time.Time{}
					} else {
						any = true
					}
					invalidate.Call(hwnd, uintptr(unsafe.Pointer(&cards[i])), 0)
				}
			}
			if !any {
				killTimer.Call(hwnd, 2)
			}
		}
		return 0
	case wmMouseMove:
		p := point{int32(int16(l & 0xffff)), int32(int16((l >> 16) & 0xffff))}
		if !lastMouseValid || p != lastMouse {
			lastMouse = p
			lastMouseValid = true
			reveal()
		}
		return 0
	case wmLButton:
		x, y := int32(int16(l&0xffff)), int32(int16((l>>16)&0xffff))
		if showingControls && x >= controls.Left && y >= 0 && y < controls.Bottom {
			if x >= width-60 {
				destroy.Call(h)
			} else {
				menu()
			}
		} else {
			reveal()
		}
		return 0
	case wmRButton:
		menu()
		return 0
	case wmKey:
		switch w {
		case 27:
			destroy.Call(h)
		case 0x4d, 0x79:
			menu()
		case 0x41:
			cfg.Animation = !cfg.Animation
			saveConfig()
			if !cfg.Animation {
				for i := range started {
					started[i] = time.Time{}
				}
				killTimer.Call(h, 2)
				invalidate.Call(h, 0, 0)
			}
		}
		return 0
	case wmDisplay:
		enumerate()
		found := false
		for _, m := range monitors {
			if m.Device == target {
				moveTo(m)
				found = true
				break
			}
		}
		if !found {
			moveTo(chooseMonitor())
		}
		return 0
	case wmPower:
		if hwnd != 0 {
			readClock(false)
		}
		return 1
	case wmSetting:
		if hwnd != 0 {
			readClock(false)
		}
	case wmClose:
		destroy.Call(h)
		return 0
	case wmDestroy:
		killTimer.Call(h, 1)
		killTimer.Call(h, 2)
		execState.Call(0x80000000)
		for i := range cards {
			oldCard[i].close()
			newCard[i].close()
		}
		scratch.close()
		for _, f := range fonts {
			if f != 0 {
				deleteObj.Call(f)
			}
		}
		quit.Call(0)
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(msg), w, l)
	return r
}
func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mutex, _, e := createMutex.Call(0, 0, uintptr(unsafe.Pointer(str("Local\\FlipClockNative.SingleInstance"))))
	if mutex == 0 {
		alert("Không thể khởi tạo ứng dụng.")
		return
	}
	defer closeHandle.Call(mutex)
	if e == syscall.Errno(183) {
		alert("Flip Clock đang mở. Hãy sử dụng cửa sổ hiện tại.")
		return
	}
	dpi := u("SetProcessDpiAwarenessContext")
	if dpi.Find() == nil {
		dpi.Call(^uintptr(3))
	}
	getConfig()
	enumerate()
	mon := chooseMonitor()
	target = mon.Device
	instance, _, _ := getModule.Call(0)
	cursor, _, _ := loadCursor.Call(0, 32512)
	icon, _, _ := loadIcon.Call(instance, 101)
	if icon == 0 {
		icon, _, _ = loadIcon.Call(0, 32512)
	}
	background, _, _ = stock.Call(18)
	clockProc = syscall.NewCallback(wnd)
	className, _ := syscall.UTF16PtrFromString("FlipClockNativeWindow")
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: clockProc, Instance: instance, Icon: icon, IconSmall: icon, Cursor: cursor, Class: uintptr(unsafe.Pointer(className))}
	if a, _, _ := register.Call(uintptr(unsafe.Pointer(&wc))); a == 0 {
		alert("Không thể đăng ký cửa sổ.")
		return
	}
	hwnd, _, _ = createWindow.Call(0x00040000, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(str("Flip Clock"))), 0x80000000, num(mon.R.Left), num(mon.R.Top), num(mon.R.w()), num(mon.R.h()), 0, 0, instance, 0)
	if hwnd == 0 {
		alert("Không thể mở cửa sổ Flip Clock.")
		return
	}
	resize()
	readClock(false)
	reveal()
	showWindow.Call(hwnd, 5)
	updateWindow.Call(hwnd)
	var m message
	for {
		v, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	execState.Call(0x80000000)
}
