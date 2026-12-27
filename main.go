// Chyť tlačidlo v3.0 beta: tlačidlo uteká pred myšou, máš 30 sekúnd.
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

var (
	gdi32        = syscall.NewLazyDLL("gdi32.dll")
	createFont   = gdi32.NewProc("CreateFontW")
	createBrush  = gdi32.NewProc("CreateSolidBrush")
	deleteObject = gdi32.NewProc("DeleteObject")
	selectObject = gdi32.NewProc("SelectObject")
	setTextColor = gdi32.NewProc("SetTextColor")
	setBkMode    = gdi32.NewProc("SetBkMode")
	fillRect     = user32.NewProc("FillRect")
	drawText     = user32.NewProc("DrawTextW")
	getText      = user32.NewProc("GetWindowTextW")
	invalidate   = user32.NewProc("InvalidateRect")
	moveMemory   = kernel32.NewProc("RtlMoveMemory")
	beep         = kernel32.NewProc("Beep")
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

const (
	width, height = 720, 500
	btnW, btnH    = 150, 52
	menuW, menuH  = 260, 40
	top           = 60 // pruh so skóre
	comboWindow   = 2500 * time.Millisecond
)

// farby vo formáte 0x00BBGGRR
const (
	colBackground = 0x2E1E1E
	colBlue       = 0xD67A2F
	colGold       = 0x1FC4F5
	colGreen      = 0x4FA83A
	colRed        = 0x3A3AD6
	colGray       = 0x605048
	colWhite      = 0xFFFFFF
	colIce        = 0xF5E6A8
	colBlack      = 0x101010
)

type drawItem struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	Item, DC                                      uintptr
	Rect                                          rect
	Data                                          uintptr
}

type difficulty struct {
	name, file      string
	wait, step, min int   // prestávka medzi úskokmi v ms
	near            int32 // z akej vzdialenosti tlačidlo uhýba
}

const (
	classicLength  = 30 * time.Second
	survivalLength = 10 * time.Second
)

var (
	survival               bool
	modeButton, helpButton uintptr
)

const helpText = "Klikni na ŠTART a chytaj tlačidlo, ktoré uteká pred myšou.\n\n" +
	"KLASIKA: 30 sekúnd, nazbieraj čo najviac bodov.\n" +
	"PREŽITIE: začínaš s 10 sekundami. Chytenie pridá 1 s (od 20 bodov pol sekundy), pasca uberie 3 s.\n\n" +
	"★ ZLATÉ = 3 body\nČAS +2 s = bod a čas navyše\n❄ MRÁZ = bod a tlačidlo 3 sekundy neuteká\nPASCA -2 = stratíš 2 body\n" +
	"Každé tretie rýchle chytenie po sebe = bod navyše\n\n" +
	"P = pauza, F11 = celá obrazovka, Esc = koniec celej obrazovky"

var (
	statsButton              uintptr
	frozenUntil              time.Time
	roundCatches, roundTraps int
)

const statsFile = "ChytTlacidlo-v3-statistiky.txt"

// štatistiky: počet hier, chytení a spustených pascí
func loadStats() (games, catches, traps int) {
	if data, err := os.ReadFile(dataPath(statsFile)); err == nil {
		if n, _ := fmt.Sscan(string(data), &games, &catches, &traps); n < 3 {
			return 0, 0, 0
		}
	}
	return
}

func saveRound() {
	games, catches, traps := loadStats()
	saveFile(statsFile, fmt.Sprintf("%d %d %d", games+1, catches+roundCatches, traps+roundTraps))
}

func showStats() {
	games, catches, traps := loadStats()
	s := fmt.Sprintf("Odohrané hry: %d\nChytenia spolu: %d\nSpustené pasce: %d", games, catches, traps)
	messageBox.Call(main_, ptr(s), ptr("Štatistiky"), 0x40)
}

func roundLength() time.Duration {
	if survival {
		return survivalLength
	}
	return classicLength
}

// každý režim a obtiažnosť má vlastný rekord
func recordFile() string {
	if survival {
		return "v3-prezitie-" + difficulties[level].file
	}
	return "v3-" + difficulties[level].file
}

var difficulties = []difficulty{
	{"ľahká", "ChytTlacidlo-beta-rekord-lahka.txt", 900, 30, 350, 25},
	{"stredná", "ChytTlacidlo-beta-rekord.txt", 700, 40, 180, 35},
	{"ťažká", "ChytTlacidlo-beta-rekord-tazka.txt", 500, 45, 110, 55},
}

var (
	main_, label, button, trap             uintptr
	startButton, levelButton, soundButton  uintptr
	font, background                       uintptr
	btnX, btnY, trapX, trapY               int32
	score, best, combo, kind               int // kind: 0 obyčajné, 1 zlaté, 2 čas
	level                                  = 1
	soundOn                                = true
	running, paused, trapOn                bool
	started, lastJump, lastCatch, pausedAt time.Time
)

func str(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(s string) uintptr { return uintptr(unsafe.Pointer(str(s))) }

// play zahrá tóny (dvojice frekvencia, trvanie v ms) bez zastavenia hry
func play(tones ...uintptr) {
	if !soundOn {
		return
	}
	go func() {
		for i := 0; i+1 < len(tones); i += 2 {
			beep.Call(tones[i], tones[i+1])
		}
	}()
}

func dataPath(name string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, name)
}

// ak sa zápis nepodarí, hra pokračuje, len si údaj nezapamätá
func saveFile(name, value string) {
	if p := dataPath(name); p != "" {
		_ = os.WriteFile(p, []byte(value), 0o644)
	}
}

func loadBest() {
	best = 0
	if data, err := os.ReadFile(dataPath(recordFile())); err == nil {
		best, _ = strconv.Atoi(string(data))
	}
}

const settingsFile = "ChytTlacidlo-beta-nastavenia.txt"

func saveSettings() {
	saveFile(settingsFile, fmt.Sprintf("%d %t %t %t", level, soundOn, fullscreen, survival))
}

// loadSettings vráti, či bola naposledy zapnutá celá obrazovka
func loadSettings() bool {
	data, err := os.ReadFile(dataPath(settingsFile))
	if err != nil {
		return false
	}
	l, sound, full, surv := 1, true, false, false
	// staršie nastavenia nemajú štvrtý údaj (režim), stačia tri
	if n, _ := fmt.Sscan(string(data), &l, &sound, &full, &surv); n < 3 || l < 0 || l >= len(difficulties) {
		return false
	}
	level, soundOn, survival = l, sound, surv
	return full
}

// text nastaví nápis a prekreslí ovládací prvok
func text(h uintptr, s string) {
	setText.Call(h, ptr(s))
	invalidate.Call(h, 0, 1)
}

func labels() {
	if survival {
		text(modeButton, "Režim: prežitie")
	} else {
		text(modeButton, "Režim: klasika")
	}
	text(levelButton, "Obtiažnosť: "+difficulties[level].name)
	if soundOn {
		text(soundButton, "Zvuk: zapnutý")
	} else {
		text(soundButton, "Zvuk: vypnutý")
	}
}

var lastStatus string

func status(left int) {
	s := fmt.Sprintf("Skóre: %d     Čas: %d s     Rekord: %d     Combo: %d", score, left, best, combo)
	if paused {
		s = "PAUZA (pokračuj klávesou P)"
	}
	// status sa volá pri každom tiku, prekresliť len pri zmene (inak bliká)
	if s != lastStatus {
		lastStatus = s
		text(label, s)
	}
}

func secondsLeft() int {
	if !running {
		return int(roundLength() / time.Second)
	}
	return max(0, int((roundLength()-time.Since(started))/time.Second)+1)
}

func show(h uintptr, visible bool) {
	cmd := uintptr(0)
	if visible {
		cmd = 5
	}
	showWindow.Call(h, cmd)
}

func showMenu(visible bool) {
	show(startButton, visible)
	show(levelButton, visible)
	show(soundButton, visible)
	show(modeButton, visible)
	show(helpButton, visible)
	show(statsButton, visible)
}

func mouse() point {
	var c point
	getCursorPos.Call(uintptr(unsafe.Pointer(&c)))
	screenToCl.Call(main_, uintptr(unsafe.Pointer(&c)))
	return c
}

func overlaps(x1, y1, x2, y2 int32) bool {
	return x1 < x2+btnW+10 && x2 < x1+btnW+10 && y1 < y2+btnH+10 && y2 < y1+btnH+10
}

// freeSpot nájde miesto ďalej od myši, ktoré neprekrýva druhé tlačidlo
func freeSpot(avoid bool, ax, ay int32) (int32, int32, bool) {
	w, h := clientSize()
	if w <= btnW || h <= btnH+top {
		return 0, 0, false
	}
	c := mouse()
	for i := 0; i < 100; i++ {
		x, y := rand.Int31n(w-btnW), top+rand.Int31n(h-btnH-top)
		dx, dy := x+btnW/2-c.X, y+btnH/2-c.Y
		if dx*dx+dy*dy > 180*180 && !(avoid && overlaps(x, y, ax, ay)) {
			return x, y, true
		}
	}
	return 0, 0, false
}

func place(h uintptr, x, y, w, ht int32) {
	moveWindow.Call(h, uintptr(x), uintptr(y), uintptr(w), uintptr(ht), 1)
}

func jump() {
	if x, y, ok := freeSpot(trapOn, trapX, trapY); ok {
		btnX, btnY = x, y
		place(button, btnX, btnY, btnW, btnH)
	}
	lastJump = time.Now()
}

// po každom chytení sa s 30 % šancou objaví pasca
func rollTrap() {
	trapOn = false
	if rand.Intn(10) < 3 {
		trapX, trapY, trapOn = freeSpot(true, btnX, btnY)
		if trapOn {
			place(trap, trapX, trapY, btnW, btnH)
		}
	}
	show(trap, trapOn)
}

// layout rozmiestni prvky podľa aktuálnej veľkosti okna
func layout() {
	w, h := clientSize()
	place(label, 0, 18, w, 32)
	y := (h-btnH)/2 - 30
	place(startButton, (w-btnW)/2, y, btnW, btnH)
	place(levelButton, (w-menuW)/2, y+btnH+16, menuW, menuH)
	place(soundButton, (w-menuW)/2, y+btnH+menuH+28, menuW, menuH)
	place(modeButton, (w-menuW)/2, y+btnH+2*menuH+40, menuW, menuH)
	place(helpButton, (w-menuW)/2, y+btnH+3*menuH+52, menuW/2-6, menuH)
	place(statsButton, w/2+6, y+btnH+3*menuH+52, menuW/2-6, menuH)
	btnX = max(0, min(btnX, w-btnW))
	btnY = max(top, min(btnY, h-btnH))
	place(button, btnX, btnY, btnW, btnH)
	trapOn = false
	show(trap, false)
}

// reset ukáže úvodnú obrazovku
func reset() {
	running, paused, trapOn = false, false, false
	score, combo, kind = 0, 0, 0
	show(button, false)
	show(trap, false)
	showMenu(true)
	status(secondsLeft())
	setFocus.Call(main_)
}

func start() {
	running = true
	frozenUntil, roundCatches, roundTraps = time.Time{}, 0, 0
	started, lastJump, lastCatch = time.Now(), time.Now(), time.Time{}
	w, h := clientSize()
	btnX, btnY = (w-btnW)/2, (h-btnH)/2
	place(button, btnX, btnY, btnW, btnH)
	text(button, "Chyť ma!")
	showMenu(false)
	show(button, true)
	setTimer.Call(main_, 1, 15, 0)
	status(secondsLeft())
}

func pause() {
	if !running || paused {
		return
	}
	paused, pausedAt = true, time.Now()
	show(button, false)
	show(trap, false)
	status(0)
}

func resume() {
	if !paused {
		return
	}
	d := time.Since(pausedAt)
	started, lastCatch = started.Add(d), lastCatch.Add(d)
	frozenUntil = frozenUntil.Add(d)
	paused, lastJump = false, time.Now()
	show(button, true)
	show(trap, trapOn)
	status(secondsLeft())
}

func catch() {
	if time.Since(lastCatch) <= comboWindow {
		combo++
	} else {
		combo = 1
	}
	lastCatch = time.Now()
	roundCatches++
	if survival {
		if score < 20 {
			started = started.Add(time.Second)
		} else {
			started = started.Add(time.Second / 2)
		}
	}
	switch kind {
	case 3:
		score++
		frozenUntil = time.Now().Add(3 * time.Second)
		play(1568, 60, 1175, 60, 880, 120)
	case 1:
		score += 3
		play(988, 70, 1319, 140)
	case 2:
		score++
		started = started.Add(2 * time.Second)
		play(784, 70, 1047, 140)
	default:
		score++
		play(880, 60)
	}
	s := []string{"Au!", "Ešte raz!", "Náhoda!", "Nechaj ma!", "Chyť ma!"}[rand.Intn(5)]
	if combo%3 == 0 {
		score++
		s = "COMBO +1"
		play(1047, 60, 1319, 60, 1568, 100)
	}
	kind = 0
	switch n := rand.Intn(10); {
	case n < 2:
		kind, s = 1, "★ ZLATÉ +3"
	case n < 3:
		kind, s = 2, "ČAS +2 s"
	case n < 4:
		kind, s = 3, "❄ MRÁZ"
	}
	text(button, s)
	trapOn = false
	jump()
	rollTrap()
	status(secondsLeft())
}

func click(h uintptr) {
	switch {
	case h == modeButton && !running:
		survival = !survival
		loadBest()
		labels()
		saveSettings()
		status(secondsLeft())
	case h == statsButton && !running:
		showStats()
	case h == helpButton && !running:
		messageBox.Call(main_, ptr(helpText), ptr("Ako hrať"), 0x40)
	case h == startButton && !running:
		start()
	case h == levelButton && !running:
		level = (level + 1) % len(difficulties)
		loadBest()
		labels()
		saveSettings()
		status(secondsLeft())
	case h == soundButton && !running:
		soundOn = !soundOn
		labels()
		saveSettings()
		play(880, 80)
	case h == button && running && !paused:
		catch()
	case h == trap && running && !paused:
		score, combo = max(0, score-2), 0
		if survival {
			started = started.Add(-3 * time.Second)
		}
		trapOn = false
		show(trap, false)
		roundTraps++
		play(220, 250)
		status(secondsLeft())
	}
}

func tick() {
	if !running || paused {
		return
	}
	if time.Since(started) >= roundLength() {
		running = false
		killTimer.Call(main_, 1)
		if score > best {
			best = score
			saveFile(recordFile(), strconv.Itoa(best))
		}
		saveRound()
		status(0)
		play(660, 150, 520, 150, 390, 300)
		msgText := fmt.Sprintf("Koniec! Tvoje skóre: %d\nRekord: %d", score, best)
		messageBox.Call(main_, ptr(msgText), ptr("Chyť tlačidlo v3.0 beta"), 0x40)
		reset()
		return
	}
	status(secondsLeft())
	d := difficulties[level]
	if time.Now().Before(frozenUntil) {
		return
	}
	// čím vyššie skóre, tým rýchlejšie tlačidlo uhýba
	if time.Since(lastJump) < time.Duration(max(d.min, d.wait-score*d.step))*time.Millisecond {
		return
	}
	c := mouse()
	if c.X > btnX-d.near && c.X < btnX+btnW+d.near && c.Y > btnY-d.near && c.Y < btnY+btnH+d.near {
		jump()
	}
}

// draw vykreslí farebné tlačidlo
func draw(lParam uintptr) {
	var item drawItem
	moveMemory.Call(uintptr(unsafe.Pointer(&item)), lParam, unsafe.Sizeof(item))
	fill, ink := uintptr(colGray), uintptr(colWhite)
	switch item.Item {
	case startButton:
		fill = colGreen
	case trap:
		fill = colRed
	case button:
		fill = colBlue
		if kind == 1 {
			fill, ink = colGold, colBlack
		} else if kind == 2 {
			fill = colGreen
		} else if kind == 3 {
			fill, ink = colIce, colBlack
		}
	}
	if item.ItemState&1 != 0 { // stlačené: stmaviť
		fill = (fill >> 1) & 0x7F7F7F
		ink = colWhite
	}
	brush, _, _ := createBrush.Call(fill)
	fillRect.Call(item.DC, uintptr(unsafe.Pointer(&item.Rect)), brush)
	deleteObject.Call(brush)
	var buf [64]uint16
	getText.Call(item.Item, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	selectObject.Call(item.DC, font)
	setBkMode.Call(item.DC, 1)
	setTextColor.Call(item.DC, ink)
	drawText.Call(item.DC, uintptr(unsafe.Pointer(&buf[0])), ^uintptr(0), uintptr(unsafe.Pointer(&item.Rect)), 0x25)
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case 0x0113: // WM_TIMER
		tick()
		return 0
	case 0x0111: // WM_COMMAND: 0 = klik, 5 = druhý klik dvojkliku
		if code := (wParam >> 16) & 0xffff; lParam != 0 && (code == 0 || code == 5) {
			click(lParam)
			setFocus.Call(main_) // aby sa nedalo podvádzať medzerníkom
		}
		return 0
	case 0x002B: // WM_DRAWITEM
		draw(lParam)
		return 1
	case 0x0138: // WM_CTLCOLORSTATIC
		setTextColor.Call(wParam, colWhite)
		setBkMode.Call(wParam, 1)
		return background
	case 0x0005: // WM_SIZE (1 = minimalizované)
		if startButton != 0 && trap != 0 && statsButton != 0 {
			if wParam == 1 {
				pause()
			} else {
				layout()
			}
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
	background, _, _ = createBrush.Call(colBackground)
	height_ := -20
	font, _, _ = createFont.Call(uintptr(height_), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe UI"))
	wc := wndClass{
		WndProc: syscall.NewCallback(wndProc), Instance: inst, Cursor: cursor,
		Background: background, ClassName: str("ChytTlacidlo"),
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	registerClass.Call(uintptr(unsafe.Pointer(&wc)))

	const style = 0x00CB0000 // titulok, menu, minimalizácia a maximalizácia
	r := rect{0, 0, width, height}
	adjustRect.Call(uintptr(unsafe.Pointer(&r)), style, 0)
	main_, _, _ = createWindow.Call(0, ptr("ChytTlacidlo"), ptr("Chyť tlačidlo v3.0 beta (F11 celá obrazovka, P pauza)"), style|0x10000000,
		0x80000000, 0x80000000, uintptr(r.R-r.L), uintptr(r.B-r.T), 0, 0, inst, 0)

	child := func(class, caption string, style uintptr) uintptr {
		h, _, _ := createWindow.Call(0, ptr(class), ptr(caption), style, 0, 0, 10, 10, main_, 0, inst, 0)
		selectFont := user32.NewProc("SendMessageW")
		selectFont.Call(h, 0x0030, font, 1) // WM_SETFONT
		return h
	}
	const ownerDraw = 0x4000000B // dieťa s vlastným kreslením
	label = child("STATIC", "", 0x50000001)
	button = child("BUTTON", "", ownerDraw)
	trap = child("BUTTON", "PASCA -2", ownerDraw)
	startButton = child("BUTTON", "ŠTART", ownerDraw)
	levelButton = child("BUTTON", "", ownerDraw)
	soundButton = child("BUTTON", "", ownerDraw)
	modeButton = child("BUTTON", "", ownerDraw)
	helpButton = child("BUTTON", "Ako hrať", ownerDraw)
	statsButton = child("BUTTON", "Štatistiky", ownerDraw)

	wasFullscreen := loadSettings()
	labels()
	loadBest()
	reset()
	layout()
	if wasFullscreen {
		toggleFullscreen()
	}

	var m msg
	for {
		ok, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ok) <= 0 {
			return
		}
		if m.Message == 0x0100 { // WM_KEYDOWN
			switch {
			case m.WParam == 0x7A || m.WParam == 0x1B && fullscreen: // F11, Esc
				toggleFullscreen()
				saveSettings()
				continue
			case m.WParam == 0x50: // P
				if paused {
					resume()
				} else {
					pause()
				}
				continue
			}
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
