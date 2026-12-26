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

func status(left int) {
	setText.Call(label, ptr(fmt.Sprintf("Skóre: %d      Čas: %d s      Rekord: %d", score, left, best)))
}

func jump() {
	var r rect
	getClientRect.Call(main_, uintptr(unsafe.Pointer(&r)))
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
	btnX, btnY = (width-btnW)/2, (height-btnH)/2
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

	const style = 0x00CA0000 // titulok, menu, minimalizácia; pevná veľkosť
	r := rect{0, 0, width, height}
	adjustRect.Call(uintptr(unsafe.Pointer(&r)), style, 0)
	main_, _, _ = createWindow.Call(0, ptr("ChytTlacidlo"), ptr("Chyť tlačidlo v1.5"), style|0x10000000,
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
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
