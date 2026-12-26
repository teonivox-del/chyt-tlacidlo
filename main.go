// Chyť tlačidlo: tlačidlo uteká pred myšou, máš 30 sekúnd.
package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	registerClass = user32.NewProc("RegisterClassExW")
	createWindow  = user32.NewProc("CreateWindowExW")
	defWindowProc = user32.NewProc("DefWindowProcW")
	getMessage    = user32.NewProc("GetMessageW")
	translate     = user32.NewProc("TranslateMessage")
	dispatch      = user32.NewProc("DispatchMessageW")
	postQuit      = user32.NewProc("PostQuitMessage")
	setTimer      = user32.NewProc("SetTimer")
	killTimer     = user32.NewProc("KillTimer")
	setText       = user32.NewProc("SetWindowTextW")
	moveWindow    = user32.NewProc("MoveWindow")
	getCursorPos  = user32.NewProc("GetCursorPos")
	screenToCl    = user32.NewProc("ScreenToClient")
	getClientRect = user32.NewProc("GetClientRect")
	adjustRect    = user32.NewProc("AdjustWindowRect")
	messageBox    = user32.NewProc("MessageBoxW")
	destroyWindow = user32.NewProc("DestroyWindow")
	setFocus      = user32.NewProc("SetFocus")
	showWindow    = user32.NewProc("ShowWindow")
	loadCursor    = user32.NewProc("LoadCursorW")
	getModule     = kernel32.NewProc("GetModuleHandleW")
)

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}

const (
	width, height = 640, 440
	btnW, btnH    = 130, 46
	top           = 50 // pruh so skóre
	gameLength    = 30 * time.Second
)

var startButton uintptr

var (
	main_, label, button uintptr
	btnX, btnY           int32
	score, best          int
	started, lastJump    time.Time
	kind                 int // 0 obyčajné, 1 zlaté (+3), 2 bonusový čas (+2 s)
)

func str(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(s string) uintptr { return uintptr(unsafe.Pointer(str(s))) }

// rekord sa ukladá do %AppData%\ChytTlacidlo-rekord.txt
func recordPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ChytTlacidlo-rekord.txt")
}

func loadBest() {
	if data, err := os.ReadFile(recordPath()); err == nil {
		best, _ = strconv.Atoi(string(data))
	}
}

func saveBest() {
	if p := recordPath(); p != "" {
		// ak sa zápis nepodarí, hra pokračuje, len si rekord nezapamätá
		_ = os.WriteFile(p, []byte(strconv.Itoa(best)), 0o644)
	}
}

// celá obrazovka (F11), klávesa Esc ju vypne
var (
	getWindowLong  = user32.NewProc("GetWindowLongPtrW")
	setWindowLong  = user32.NewProc("SetWindowLongPtrW")
	getPlacement   = user32.NewProc("GetWindowPlacement")
	setPlacement   = user32.NewProc("SetWindowPlacement")
	monitorFromWin = user32.NewProc("MonitorFromWindow")
	getMonitorInfo = user32.NewProc("GetMonitorInfoW")
	setWindowPos   = user32.NewProc("SetWindowPos")
	fullscreen     bool
	savedStyle     uintptr
	savedPlacement windowPlacement
)

type windowPlacement struct {
	Length, Flags, ShowCmd uint32
	Min, Max               point
	Normal                 rect
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

func toggleFullscreen() {
	gwlStyle := -16
	index := uintptr(gwlStyle)
	if !fullscreen {
		savedStyle, _, _ = getWindowLong.Call(main_, index)
		savedPlacement.Length = uint32(unsafe.Sizeof(savedPlacement))
		getPlacement.Call(main_, uintptr(unsafe.Pointer(&savedPlacement)))
		mi := monitorInfo{}
		mi.Size = uint32(unsafe.Sizeof(mi))
		monitor, _, _ := monitorFromWin.Call(main_, 2)
		if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&mi))); ok == 0 {
			return
		}
		fullscreen = true
		setWindowLong.Call(main_, index, 0x90000000) // okno bez rámu
		m := mi.Monitor
		setWindowPos.Call(main_, 0, uintptr(m.L), uintptr(m.T), uintptr(m.R-m.L), uintptr(m.B-m.T), 0x0064)
	} else {
		fullscreen = false
		setWindowLong.Call(main_, index, savedStyle)
		setPlacement.Call(main_, uintptr(unsafe.Pointer(&savedPlacement)))
		setWindowPos.Call(main_, 0, 0, 0, 0, 0, 0x0067)
	}
}

func clientSize() (int32, int32) {
	var r rect
	getClientRect.Call(main_, uintptr(unsafe.Pointer(&r)))
	return r.R, r.B
}

// layout rozmiestni prvky podľa aktuálnej veľkosti okna
func layout() {
	w, h := clientSize()
	moveWindow.Call(label, 0, 15, uintptr(w), 24, 1)
	moveWindow.Call(startButton, uintptr((w-btnW)/2), uintptr((h-btnH)/2), btnW, btnH, 1)
	btnX = max(0, min(btnX, w-btnW))
	btnY = max(top, min(btnY, h-btnH))
	moveWindow.Call(button, uintptr(btnX), uintptr(btnY), btnW, btnH, 1)
}

func status(left int) {
	setText.Call(label, ptr(fmt.Sprintf("Skóre: %d      Čas: %d s      Rekord: %d", score, left, best)))
}

func jump() {
	var r rect
	getClientRect.Call(main_, uintptr(unsafe.Pointer(&r)))
	if r.R <= btnW || r.B <= btnH+top {
		return
	}
	var c point
	getCursorPos.Call(uintptr(unsafe.Pointer(&c)))
	screenToCl.Call(main_, uintptr(unsafe.Pointer(&c)))
	// nové miesto musí byť ďalej od myši
	for i := 0; i < 50; i++ {
		btnX = rand.Int31n(r.R - btnW)
		btnY = top + rand.Int31n(r.B-btnH-top)
		dx, dy := btnX+btnW/2-c.X, btnY+btnH/2-c.Y
		if dx*dx+dy*dy > 180*180 {
			break
		}
	}
	moveWindow.Call(button, uintptr(btnX), uintptr(btnY), btnW, btnH, 1)
	lastJump = time.Now()
}

// reset ukáže úvodnú obrazovku s tlačidlom Štart
func reset() {
	score = 0
	kind = 0
	started = time.Time{}
	showWindow.Call(button, 0)
	showWindow.Call(startButton, 5)
	status(int(gameLength / time.Second))
	setFocus.Call(main_)
}

func start() {
	started = time.Now()
	lastJump = time.Now()
	w, h := clientSize()
	btnX, btnY = (w-btnW)/2, (h-btnH)/2
	moveWindow.Call(button, uintptr(btnX), uintptr(btnY), btnW, btnH, 1)
	setText.Call(button, ptr("Chyť ma!"))
	showWindow.Call(startButton, 0)
	showWindow.Call(button, 5)
	setTimer.Call(main_, 1, 15, 0)
	setFocus.Call(main_)
}

func tick() {
	if !started.IsZero() {
		left := gameLength - time.Since(started)
		if left <= 0 {
			killTimer.Call(main_, 1)
			if score > best {
				best = score
				saveBest()
			}
			status(0)
			text := fmt.Sprintf("Koniec! Tvoje skóre: %d\nRekord: %d", score, best)
			messageBox.Call(main_, ptr(text), ptr("Chyť tlačidlo"), 0x40)
			reset()
			return
		}
		status(int(left/time.Second) + 1)
	}
	// čím vyššie skóre, tým rýchlejšie tlačidlo uhýba
	wait := time.Duration(max(180, 700-score*40)) * time.Millisecond
	if time.Since(lastJump) < wait {
		return
	}
	var c point
	getCursorPos.Call(uintptr(unsafe.Pointer(&c)))
	screenToCl.Call(main_, uintptr(unsafe.Pointer(&c)))
	const near = 35
	if c.X > btnX-near && c.X < btnX+btnW+near && c.Y > btnY-near && c.Y < btnY+btnH+near {
		jump()
	}
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case 0x0113: // WM_TIMER
		tick()
		return 0
	case 0x0111: // WM_COMMAND: klik na tlačidlo
		if lParam == startButton && (wParam>>16)&0xffff == 0 && started.IsZero() {
			start()
			return 0
		}
		if lParam == button && (wParam>>16)&0xffff == 0 {
			switch kind {
			case 1:
				score += 3
			case 2:
				score++
				started = started.Add(2 * time.Second)
			default:
				score++
			}
			text := []string{"Au!", "Ešte raz!", "Náhoda!", "Nechaj ma!", "Chyť ma!"}[rand.Intn(5)]
			kind = 0
			switch n := rand.Intn(10); {
			case n < 2:
				kind, text = 1, "★ ZLATÉ +3"
			case n < 3:
				kind, text = 2, "ČAS +2 s"
			}
			setText.Call(button, ptr(text))
			setFocus.Call(main_) // aby sa nedalo podvádzať medzerníkom
			jump()
		}
		return 0
	case 0x0005: // WM_SIZE (1 = minimalizované)
		if wParam != 1 && startButton != 0 {
			layout()
		}
		return 0
	case 0x0002: // WM_DESTROY
		postQuit.Call(0)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}

func main() {
	runtime.LockOSThread()
	inst, _, _ := getModule.Call(0)
	cursor, _, _ := loadCursor.Call(0, 32512)
	wc := wndClass{
		WndProc: syscall.NewCallback(wndProc), Instance: inst, Cursor: cursor,
		Background: 16, ClassName: str("ChytTlacidlo"),
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	registerClass.Call(uintptr(unsafe.Pointer(&wc)))

	const style = 0x00CB0000 // titulok, menu, minimalizácia a maximalizácia
	r := rect{0, 0, width, height}
	adjustRect.Call(uintptr(unsafe.Pointer(&r)), style, 0)
	main_, _, _ = createWindow.Call(0, ptr("ChytTlacidlo"), ptr("Chyť tlačidlo v2.0 beta (F11 = celá obrazovka)"), style|0x10000000,
		0x80000000, 0x80000000, uintptr(r.R-r.L), uintptr(r.B-r.T), 0, 0, inst, 0)
	label, _, _ = createWindow.Call(0, ptr("STATIC"), ptr(""), 0x50000001,
		0, 15, width, 24, main_, 0, inst, 0)
	button, _, _ = createWindow.Call(0, ptr("BUTTON"), ptr(""), 0x50000000,
		0, 0, btnW, btnH, main_, 0, inst, 0)
	startButton, _, _ = createWindow.Call(0, ptr("BUTTON"), ptr("ŠTART"), 0x40000000,
		(width-btnW)/2, (height-btnH)/2, btnW, btnH, main_, 0, inst, 0)
	loadBest()
	reset()

	var m msg
	for {
		ok, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ok) <= 0 {
			return
		}
		if m.Message == 0x0100 && (m.WParam == 0x7A || m.WParam == 0x1B && fullscreen) { // F11, Esc
			toggleFullscreen()
			continue
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
