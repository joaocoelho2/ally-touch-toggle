package main

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	gdi32      = syscall.NewLazyDLL("gdi32.dll")
	windowProc = syscall.NewCallback(wndProc)
	ui         *app
)

const (
	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmMouseActivate = 0x0021
	wmContextMenu   = 0x007B
	wmTimer         = 0x0113
	wmHotKey        = 0x0312
	wmTray          = 0x8001
	wmFinished      = 0x8002
	wmOfferStartup  = 0x8003
	wmSmoke         = 0x8004

	notifyTimer    = 1
	smokeTimer     = 2
	exitGraceTimer = 3
	exitLimitTimer = 4
	notifyMS       = 2000
	exitGraceMS    = 900
	exitLimitMS    = 12000

	opInitial       = 100
	opStartupStatus = 101
	opStartupOn     = 102
	opStartupOff    = 103
	opCheck         = 104
)

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }
type msg struct {
	Window         uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pos            point
	Private        uint32
}
type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ExtraClass, ExtraWindow            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
	SmallIcon                          uintptr
}
type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}
type paintStruct struct {
	DC              uintptr
	Erase           int32
	Area            rect
	Restore, Update int32
	Reserved        [32]byte
}
type notifyIconData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                syscall.GUID
	BalloonIcon         uintptr
}

type app struct {
	instance, mainWindow, overlay, icon, taskbarCreated uintptr
	ownIcon, trayAdded                                  bool
	exitRequested, quitting                             bool
	cancelWork                                          context.CancelFunc
	preview, smoke, setupAfterLaunch                    bool
	smokePhase                                          int
	smokeError                                          error
	working, pending                                    uintptr
	lastState                                           touchState
	startupKnown, startupOn                             bool
	statusText                                          string
	displayTone                                         touchState
	lastError, lastTouchError                           error
	offerAfterCheck                                     bool
	noticeUntil                                         time.Time
	trayV4                                              bool
	results                                             chan outcome
}

//go:uintptrescapes
func win(name string, args ...uintptr) uintptr {
	r, _, _ := user32.NewProc(name).Call(args...)
	return r
}

//go:uintptrescapes
func gdi(name string, args ...uintptr) uintptr {
	r, _, _ := gdi32.NewProc(name).Call(args...)
	return r
}
func dialog(owner uintptr, text string, flags uintptr) uintptr {
	body, title := winStr(text), winStr(appName)
	r := win("MessageBoxW", owner, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
	return r
}

func runPreview() error       { return runUI(true, false, false) }
func runSmoke() error         { return runUI(true, true, false) }
func runApp(setup bool) error { return runUI(false, false, setup) }

func runUI(preview, smoke, setup bool) error {
	a := &app{preview: preview, smoke: smoke, setupAfterLaunch: setup, results: make(chan outcome, 1)}
	ui = a
	defer func() { ui = nil }()
	if !preview {
		n := winStr("Local\\AllyTouchToggle")
		handle, _, err := kernel32.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(n)))
		runtime.KeepAlive(n)
		if handle == 0 {
			return fmt.Errorf("Could not start Ally Touch Toggle: %v", err)
		}
		defer kernel32.NewProc("CloseHandle").Call(handle)
		if err == syscall.Errno(183) {
			return fmt.Errorf("Ally Touch Toggle is already running. Use its tray menu.")
		}
	}

	a.instance, _, _ = kernel32.NewProc("GetModuleHandleW").Call(0)
	// Resource 101 is embedded by the Windows build. Use the system icon if a
	// developer builds a source checkout without regenerating the resource.
	a.icon = win("LoadImageW", a.instance, 101, 1, 0, 0, 0x0040)
	a.ownIcon = a.icon != 0
	if a.icon == 0 {
		a.icon = win("LoadIconW", 0, 32512)
	}
	if a.ownIcon {
		defer win("DestroyIcon", a.icon)
	}

	mainClass := winStr("AllyTouchToggle.Main")
	overlayClass := winStr("AllyTouchToggle.Overlay")
	for _, name := range []*uint16{mainClass, overlayClass} {
		c := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: windowProc, Instance: a.instance, Icon: a.icon, SmallIcon: a.icon, Cursor: win("LoadCursorW", 0, 32512), Class: name}
		if win("RegisterClassExW", uintptr(unsafe.Pointer(&c))) == 0 {
			return fmt.Errorf("Could not register the app windows.")
		}
		runtime.KeepAlive(c)
	}
	defer win("UnregisterClassW", uintptr(unsafe.Pointer(mainClass)), a.instance)
	defer win("UnregisterClassW", uintptr(unsafe.Pointer(overlayClass)), a.instance)

	title := winStr(appName)
	const toolWindow = 0x80
	const popup = 0x80000000
	a.mainWindow = win("CreateWindowExW", toolWindow, uintptr(unsafe.Pointer(mainClass)), uintptr(unsafe.Pointer(title)), popup, 0, 0, 0, 0, 0, 0, a.instance, 0)
	if a.mainWindow == 0 {
		return fmt.Errorf("Could not create the tray window.")
	}
	defer a.cleanup()
	taskbarName := winStr("TaskbarCreated")
	a.taskbarCreated = win("RegisterWindowMessageW", uintptr(unsafe.Pointer(taskbarName)))
	// Explorer is normally unelevated. These events can request only tray
	// display/recreation, never trigger privileged work by message alone.
	win("ChangeWindowMessageFilterEx", a.mainWindow, wmTray, 1, 0)
	if a.taskbarCreated != 0 {
		win("ChangeWindowMessageFilterEx", a.mainWindow, a.taskbarCreated, 1, 0)
	}
	a.addOrRefreshTray(true)
	if smoke && (!a.trayAdded || !a.ownIcon) {
		return fmt.Errorf("smoke: tray registration or embedded icon unavailable")
	}

	// Click-through and non-activating even over borderless fullscreen.
	const noActivateLayeredTopmost = 0x080800A8
	a.overlay = win("CreateWindowExW", noActivateLayeredTopmost, uintptr(unsafe.Pointer(overlayClass)), 0, popup, 0, 0, 0, 0, 0, 0, a.instance, 0)
	if a.overlay == 0 || win("SetLayeredWindowAttributes", a.overlay, 0, 255, 2) == 0 {
		return fmt.Errorf("Could not create the notification window.")
	}

	if !smoke {
		const noRepeat = 0x4000
		// If recovery fails to register, do not allow disabling via the
		// global shortcut. Restore still works using the tray or --restore.
		recovery := win("RegisterHotKey", a.mainWindow, idRestore, noRepeat|3, 0x7A) != 0
		toggleRegistered := false
		if recovery {
			toggleRegistered = win("RegisterHotKey", a.mainWindow, idToggle, noRepeat, 0x80) != 0
		}
		win("RegisterHotKey", a.mainWindow, idExit, noRepeat|3, 0x79)
		win("RegisterHotKey", a.mainWindow, idStartup, noRepeat|3, 0x78)
		if !recovery || !toggleRegistered {
			a.lastError = fmt.Errorf("F17 or Ctrl+Alt+F11 is already in use. The tray menu is still available.")
		}
	}

	if smoke && win("SetTimer", a.mainWindow, smokeTimer, 8000, 0) == 0 {
		return fmt.Errorf("smoke: could not set test deadline")
	}

	a.enqueue(opInitial)
	// The message loop services hotkeys, overlay timers, shell restart and
	// async results. No Windows device-management calls run on the UI thread.
	var m msg
	for {
		r := int32(win("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0))
		if r < 0 {
			return fmt.Errorf("The Windows message loop stopped unexpectedly.")
		}
		if r == 0 {
			break
		}
		win("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		win("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	return a.smokeError
}

// Delete while the owner window is still valid. Reuse precisely the hWnd
// and icon ID used to add it, without unrelated icon flags.
func (a *app) removeTray() {
	if !a.trayAdded || a.mainWindow == 0 {
		return
	}
	d := notifyIconData{Size: uint32(unsafe.Sizeof(notifyIconData{})), Window: a.mainWindow, ID: 1}
	const nimDelete = 2
	ok, _, _ := shell32.NewProc("Shell_NotifyIconW").Call(nimDelete, uintptr(unsafe.Pointer(&d)))
	runtime.KeepAlive(d)
	if ok != 0 {
		a.trayAdded = false
	}
}

func (a *app) quit() {
	if a.quitting {
		return
	}
	a.quitting = true
	win("KillTimer", a.mainWindow, exitGraceTimer)
	win("KillTimer", a.mainWindow, exitLimitTimer)
	if a.cancelWork != nil {
		a.cancelWork()
	}
	a.removeTray()
	win("PostQuitMessage", 0)
}

func (a *app) cleanup() {
	// Retry deletion during cleanup only if Explorer did not acknowledge it.
	a.removeTray()
	for i := uintptr(1); i <= 4; i++ {
		win("UnregisterHotKey", a.mainWindow, i)
	}
	if a.overlay != 0 {
		win("DestroyWindow", a.overlay)
	}
	if a.mainWindow != 0 {
		win("DestroyWindow", a.mainWindow)
	}
}

func wndProc(h uintptr, m uint32, w, l uintptr) uintptr {
	a := ui
	if a == nil {
		return win("DefWindowProcW", h, uintptr(m), w, l)
	}
	if a.overlay != 0 && h == a.overlay {
		switch m {
		case wmPaint:
			a.paint()
			return 0
		case wmEraseBkgnd:
			return 1
		case wmMouseActivate:
			return 3 // MA_NOACTIVATE
		}
	}
	if a.mainWindow != 0 && h == a.mainWindow {
		switch m {
		case wmClose:
			a.enqueue(idExit)
			return 0
		case wmDestroy:
			win("PostQuitMessage", 0)
			return 0
		case wmFinished:
			a.finished(<-a.results)
			return 0
		case wmOfferStartup:
			a.offerStartup()
			return 0
		case wmHotKey:
			if w == idStartup {
				a.offerStartup()
			} else {
				a.enqueue(w)
			}
			return 0
		case wmTimer:
			if w == exitGraceTimer {
				win("KillTimer", h, exitGraceTimer)
				if a.exitRequested && a.working != idExit && a.cancelWork != nil {
					a.cancelWork()
				}
				return 0
			}
			if w == exitLimitTimer {
				if a.exitRequested {
					a.quit()
				}
				return 0
			}
			if w == smokeTimer && a.smoke {
				a.smokeError = fmt.Errorf("smoke: test deadline exceeded")
				win("PostQuitMessage", 1)
			}
			// A posted WM_TIMER can outlive KillTimer. Use the deadline
			// of the *current* notice, not the age of the message.
			if w == notifyTimer && !a.noticeUntil.IsZero() && !time.Now().Before(a.noticeUntil) {
				a.noticeUntil = time.Time{}
				win("KillTimer", h, notifyTimer)
				win("ShowWindow", a.overlay, 0)
				if a.smoke {
					win("PostMessageW", h, wmSmoke, 1, 0)
				}
			}
			return 0
		case wmSmoke:
			if a.smoke {
				a.advanceSmoke(w)
			}
			return 0
		case wmTray:
			if !a.trayV4 {
				if l == 0x0202 || l == 0x0205 {
					a.menu(-1, -1)
				} // mouse-up
				return 0
			}
			// Version 4 places the event in LOWORD(lParam) and screen
			// coordinates in wParam. Only open a menu; no action on click.
			switch uint16(l) {
			case wmContextMenu, 0x0400, 0x0401:
				a.menu(int32(int16(w)), int32(int16(w>>16)))
			}
			return 0
		}
		if a.taskbarCreated != 0 && uintptr(m) == a.taskbarCreated {
			a.addOrRefreshTray(true)
			return 0
		}
	}
	return win("DefWindowProcW", h, uintptr(m), w, l)
}

func (a *app) enqueue(op uintptr) {
	if a.quitting || (a.exitRequested && op != idExit) {
		return
	}
	if op != opInitial && op != opCheck && op != idRestore && op != idToggle && op != idExit && op != opStartupStatus && op != opStartupOn && op != opStartupOff {
		return
	}
	if op == idExit {
		if !a.exitRequested {
			a.exitRequested = true
			a.pending = 0
			a.show("Restoring touch before quitting…", touchUnknown)
			win("SetTimer", a.mainWindow, exitLimitTimer, exitLimitMS, 0)
			if a.working != 0 {
				// Let an in-flight device change finish briefly before
				// cancelling it and making the final restore attempt.
				if win("SetTimer", a.mainWindow, exitGraceTimer, exitGraceMS, 0) == 0 && a.cancelWork != nil {
					a.cancelWork()
				}
				return
			}
		} else if a.working != 0 {
			return
		}
		win("KillTimer", a.mainWindow, exitGraceTimer)
	}
	if a.working != 0 {
		a.pending = nextRecovery(a.pending, op)
		return
	}
	if op == idToggle && a.lastState == touchUnknown {
		a.show("Touch not confirmed. Check the tray.", touchUnknown)
		return
	}
	a.working = op
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelWork = cancel
	h := a.mainWindow
	preview, state, on := a.preview, a.lastState, a.startupOn
	go func() {
		defer cancel()
		r := outcome{op: op}
		switch op {
		case opStartupStatus, opStartupOn, opStartupOff:
			mode := "status"
			if op == opStartupOn {
				mode = "on"
			}
			if op == opStartupOff {
				mode = "off"
			}
			if preview {
				r.startup = op == opStartupOn || (op == opStartupStatus && on)
			} else {
				r.startup, r.err = startup(ctx, mode)
			}
		default:
			if preview {
				r.state = touchOn
				if (op == idToggle && state == touchOn) || (op == opCheck && state == touchOff) {
					r.state = touchOff
				}
			} else {
				limit := 25 * time.Second
				if op == idExit {
					limit = 8 * time.Second
				}
				r.state, r.err = runTouch(ctx, limit, op != idToggle, op == opCheck)
			}
		}
		a.results <- r
		win("PostMessageW", h, wmFinished, 0, 0)
	}()
}

func (a *app) finished(r outcome) {
	a.working = 0
	a.cancelWork = nil
	if a.quitting {
		return
	}
	if r.finishesQuit() {
		a.quit()
		if a.smoke && a.trayAdded {
			a.smokeError = fmt.Errorf("smoke: Explorer did not acknowledge tray icon deletion")
		}
		return
	}
	if a.exitRequested {
		a.enqueue(idExit)
		return
	}
	switch r.op {
	case opStartupStatus, opStartupOn, opStartupOff:
		a.startupKnown = r.err == nil
		if r.err != nil {
			a.lastError = r.err
			if r.op != opStartupStatus || a.offerAfterCheck {
				a.show("Could not change or check startup", touchUnknown)
			}
			a.offerAfterCheck = false
		} else {
			a.startupOn = r.startup
			if r.op == opStartupOn {
				a.show("Start with Windows enabled", touchOn)
			}
			if r.op == opStartupOff {
				a.show("Start with Windows disabled", touchOff)
			}
			if a.offerAfterCheck {
				a.offerAfterCheck = false
				win("PostMessageW", a.mainWindow, wmOfferStartup, 0, 0)
			}
		}
	default:
		a.lastState = r.state
		a.lastTouchError = r.err
		a.show(r.state.label(), r.state)
		if a.setupAfterLaunch && r.op == opInitial {
			a.setupAfterLaunch = false
			win("PostMessageW", a.mainWindow, wmOfferStartup, 0, 0)
		}
		if a.smoke {
			win("PostMessageW", a.mainWindow, wmSmoke, 0, 0)
		}
	}
	a.addOrRefreshTray(false)
	if a.pending != 0 {
		op := a.pending
		a.pending = 0
		a.enqueue(op)
		return
	}
	if r.op == opInitial && !a.smoke && !a.offerAfterCheck && !a.startupKnown {
		a.enqueue(opStartupStatus)
	}
}

func (a *app) offerStartup() {
	if a.exitRequested || a.quitting {
		return
	}
	if a.working != 0 {
		if a.working == opStartupStatus {
			a.offerAfterCheck = true
		}
		return
	}
	if !a.startupKnown {
		a.offerAfterCheck = true
		a.enqueue(opStartupStatus)
		return
	}
	if a.startupOn {
		if dialog(a.mainWindow, "Stop starting Ally Touch Toggle when you sign in? You can still open it manually.", 0x123) == 6 {
			a.enqueue(opStartupOff)
		}
		return
	}
	t := "Start Ally Touch Toggle when you sign in? Windows will keep a protected copy in Program Files and run it with administrator permissions. Touch is restored at launch. Test your recovery shortcut before enabling this."
	if a.preview {
		t = "Simulate turning on startup? This preview never changes Windows settings."
	}
	if dialog(a.mainWindow, t, 0x124) == 6 {
		a.enqueue(opStartupOn)
	}
}

func (a *app) iconData() notifyIconData {
	d := notifyIconData{Size: uint32(unsafe.Sizeof(notifyIconData{})), Window: a.mainWindow, ID: 1, Flags: 0x87, Callback: wmTray, Icon: a.icon}
	tip := appName + " — " + a.lastState.label()
	if a.preview {
		tip = appName + " — UI preview (simulated)"
	}
	v, _ := syscall.UTF16FromString(tip)
	copy(d.Tip[:], v)
	return d
}

func (a *app) addOrRefreshTray(add bool) {
	if a.quitting {
		return
	}
	d := a.iconData()
	if add || !a.trayAdded {
		r, _, _ := shell32.NewProc("Shell_NotifyIconW").Call(0, uintptr(unsafe.Pointer(&d)))
		a.trayAdded = r != 0
		a.trayV4 = false
		if a.trayAdded {
			d.Version = 4
			v, _, _ := shell32.NewProc("Shell_NotifyIconW").Call(4, uintptr(unsafe.Pointer(&d)))
			a.trayV4 = v != 0
		}
	} else {
		shell32.NewProc("Shell_NotifyIconW").Call(1, uintptr(unsafe.Pointer(&d)))
	}
	runtime.KeepAlive(d)
}

func (a *app) menu(x, y int32) {
	if a.exitRequested || a.quitting {
		return
	}
	h := win("CreatePopupMenu")
	if h == 0 {
		return
	}
	defer win("DestroyMenu", h)
	if x == -1 && y == -1 {
		var p point
		win("GetCursorPos", uintptr(unsafe.Pointer(&p)))
		x, y = p.X, p.Y
	}
	add := func(flags, id uintptr, s string) {
		p := winStr(s)
		win("AppendMenuW", h, flags, id, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	add(1, 0, a.lastState.label())
	add(0x800, 0, "")
	toggleFlags := uintptr(0)
	if a.lastState == touchUnknown || a.working != 0 {
		toggleFlags = 1
	}
	add(toggleFlags, idToggle, "Toggle touchscreen\tF17")
	checkFlags := uintptr(0)
	if a.working != 0 {
		checkFlags = 1
	}
	add(checkFlags, opCheck, "Check touchscreen (read-only)")
	add(0, idRestore, "Restore touchscreen\tCtrl+Alt+F11")
	startFlags := uintptr(0)
	if a.startupOn {
		startFlags |= 8
	}
	if a.working != 0 {
		startFlags |= 1
	}
	add(startFlags, idStartup, "Start with Windows")
	if a.lastTouchError != nil || a.lastError != nil {
		add(0, 10, "Last diagnostic…")
	}
	add(0x800, 0, "")
	add(0, idExit, "Restore touch and quit\tCtrl+Alt+F10")
	win("SetForegroundWindow", a.mainWindow)
	cmd := win("TrackPopupMenu", h, 0x0102, uintptr(x), uintptr(y), 0, a.mainWindow, 0)
	win("PostMessageW", a.mainWindow, 0, 0, 0)
	switch cmd {
	case idStartup:
		a.offerStartup()
	case 10:
		detail := a.lastTouchError
		if detail == nil {
			detail = a.lastError
		}
		if detail != nil {
			dialog(a.mainWindow, detail.Error(), 0x40)
		}
	default:
		a.enqueue(cmd)
	}
}

func (a *app) show(s string, tone touchState) {
	a.statusText, a.displayTone = s, tone
	h := win("GetForegroundWindow")
	monitor := win("MonitorFromWindow", h, 1)
	info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if monitor == 0 || win("GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&info))) == 0 {
		if win("SystemParametersInfoW", 0x30, 0, uintptr(unsafe.Pointer(&info.Work)), 0) == 0 {
			return
		}
	}
	dpi := win("GetDpiForWindow", h)
	if dpi == 0 {
		dpi = 96
	}
	width, height, margin := int32(344*dpi/96), int32(64*dpi/96), int32(16*dpi/96)
	x := max(info.Work.Left, info.Work.Right-width-margin)
	y := info.Work.Top + margin
	width = min(width, info.Work.Right-x)
	win("KillTimer", a.mainWindow, notifyTimer)
	// HWND_TOPMOST; SWP_NOACTIVATE | SWP_SHOWWINDOW
	win("SetWindowPos", a.overlay, ^uintptr(0), uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x0050)
	win("InvalidateRect", a.overlay, 0, 0)
	win("UpdateWindow", a.overlay)
	a.noticeUntil = time.Now().Add(notifyMS * time.Millisecond)
	if win("SetTimer", a.mainWindow, notifyTimer, notifyMS, 0) == 0 {
		a.noticeUntil = time.Time{}
		win("ShowWindow", a.overlay, 0)
		a.lastError = fmt.Errorf("Windows could not time the notification.")
	}
}

func rgb(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }

func (a *app) paint() {
	var ps paintStruct
	dc := win("BeginPaint", a.overlay, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer win("EndPaint", a.overlay, uintptr(unsafe.Pointer(&ps)))
	var r rect
	win("GetClientRect", a.overlay, uintptr(unsafe.Pointer(&r)))
	accent := rgb(255, 191, 90)
	background := rgb(44, 34, 22)
	if a.displayTone == touchOn {
		accent = rgb(72, 235, 157)
		background = rgb(18, 46, 38)
	}
	if a.displayTone == touchOff {
		accent = rgb(255, 130, 130)
		background = rgb(55, 28, 34)
	}
	fill := func(p *rect, c uintptr) {
		brush := gdi("CreateSolidBrush", c)
		if brush != 0 {
			win("FillRect", dc, uintptr(unsafe.Pointer(p)), brush)
			gdi("DeleteObject", brush)
		}
	}
	fill(&r, background)
	bar := rect{Right: max(4, r.Bottom/12), Bottom: r.Bottom}
	fill(&bar, accent)
	fontName := winStr("Segoe UI")
	height := -max(17, r.Bottom/3)
	font := gdi("CreateFontW", uintptr(height), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)))
	var old uintptr
	if font != 0 {
		old = gdi("SelectObject", dc, font)
	}
	gdi("SetBkMode", dc, 1)
	gdi("SetTextColor", dc, rgb(246, 249, 250))
	r.Left = bar.Right + max(8, r.Bottom/4)
	r.Right -= max(8, r.Bottom/6)
	s := winStr(a.statusText)
	win("DrawTextW", dc, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8824)
	if old != 0 {
		gdi("SelectObject", dc, old)
	}
	if font != 0 {
		gdi("DeleteObject", font)
	}
}

func (a *app) advanceSmoke(timer uintptr) {
	fail := func(s string) { a.smokeError = fmt.Errorf("smoke: %s", s); win("PostQuitMessage", 1) }
	if timer != 0 {
		if a.smokePhase != 1 || win("IsWindowVisible", a.overlay) != 0 {
			fail("2-second overlay did not hide")
			return
		}
		a.smokePhase++
		a.enqueue(idToggle)
		return
	}
	visible := win("IsWindowVisible", a.overlay) != 0
	switch a.smokePhase {
	case 0:
		if a.lastState != touchOn || !visible {
			fail("enable overlay missing")
			return
		}
		a.smokePhase++
	case 2:
		if a.lastState != touchOff || !visible {
			fail("disable overlay missing")
			return
		}
		a.smokePhase++
		a.enqueue(idRestore)
	case 3:
		if a.lastState != touchOn || !visible {
			fail("recovery overlay missing")
			return
		}
		a.enqueue(idExit)
	default:
		fail("unexpected event")
	}
}
