// click — highlights everything clickable in the browser window you're using.
// Lives in the system tray, toggles with Ctrl+Alt+H, and keeps itself updated
// from github.com/b-neless/click.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var version = "dev" // set at build time: -ldflags "-X main.version=1.0.0"

func init() { runtime.LockOSThread() } // the GUI lives on the main thread

const (
	wmTray    = wmApp + 1
	wmResults = wmApp + 2
	wmScroll  = wmApp + 3
	wmClick   = wmApp + 4
	wmRestart = wmApp + 5

	timerWatch  = 1
	timerRescan = 2
	hotkeyID    = 1
	quitKeyID   = 2

	menuToggle = 1
	menuUpdate = 2
	menuGitHub = 3
	menuExit   = 4
	menuWindow = 5
)

type scanResult struct {
	hwnd    uintptr
	win     rect
	items   []item
	started time.Time
}

type app struct {
	exe     string
	ctl     uintptr
	ov      *overlay
	panel   *panel
	enabled atomic.Bool
	latest  atomic.Pointer[scanResult]
	trigger chan struct{}

	// GUI-thread state
	curFG          uintptr
	curRect        rect
	invalidatedAt  time.Time
	shownCount     int
	hotkeyOK       bool
	quitKeyOK      bool
	taskbarCreated uint32
	mutex          uintptr
	iconOn         uintptr
	iconOff        uintptr

	nidMu sync.Mutex
	nid   notifyIconData
}

var a *app

func main() {
	setupLog()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic: %v\n%s", r, debug.Stack())
			messageBox(fmt.Sprintf("click crashed: %v", r), "click", mbOK|mbIconError)
		}
	}()

	noUpdate, updatedFrom := false, ""
	for _, arg := range os.Args[1:] {
		switch {
		case arg == "--no-update":
			noUpdate = true
		case strings.HasPrefix(arg, "--updated-from="):
			updatedFrom = strings.TrimPrefix(arg, "--updated-from=")
		}
	}

	exe, err := os.Executable()
	if err == nil {
		if p, err := filepath.EvalSymlinks(exe); err == nil {
			exe = p
		}
	}

	if pSetProcessDpiAwarenessContext.Find() == nil {
		pSetProcessDpiAwarenessContext.Call(dpiPerMonitorAwareV2)
	} else {
		pSetProcessDPIAware.Call()
	}

	mutex := singleInstance(updatedFrom != "")
	if mutex == 0 {
		// Already running: bring its window back instead of starting twice.
		if h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16(panelClass))), 0); h != 0 {
			pShowWindow.Call(h, swRestore)
			pSetForegroundWindow.Call(h)
			return
		}
		messageBox("click is already running — look for its icon in the system tray (bottom-right).", "click", mbOK|mbIconInfo)
		return
	}
	go cleanupOld(exe)

	inst, _, _ := pGetModuleHandleW.Call(0)
	a = &app{exe: exe, trigger: make(chan struct{}, 1), mutex: mutex}
	a.enabled.Store(true)
	a.iconOn, a.iconOff = makeIcon(true), makeIcon(false)
	a.ov = newOverlay(inst)

	cls := u16("ClickHighlightController")
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{WndProc: syscall.NewCallback(ctlWndProc), Instance: inst, ClassName: cls, Cursor: cursor}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	a.ctl, _, _ = pCreateWindowExW.Call(wsExToolWindow, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("click"))),
		wsPopup, 0, 0, 0, 0, 0, 0, inst, 0)
	if a.ctl == 0 {
		messageBox("click couldn't start (window creation failed).", "click", mbOK|mbIconError)
		return
	}

	tc, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	a.taskbarCreated = uint32(tc)
	// Global shortcuts, unless Ctrl+Alt+<key> types a character on this keyboard layout.
	if !altGrTypes('H') {
		r, _, _ := pRegisterHotKey.Call(a.ctl, hotkeyID, modControl|modAlt|modNoRepeat, 'H')
		a.hotkeyOK = r != 0
	}
	if !altGrTypes('Q') {
		r, _, _ := pRegisterHotKey.Call(a.ctl, quitKeyID, modControl|modAlt|modNoRepeat, 'Q')
		a.quitKeyOK = r != 0
	}
	a.addTrayIcon()
	show := uintptr(swShowNormal)
	if updatedFrom != "" && !newerVersion("1.1.0", updatedFrom) {
		show = swShowMinNoActive // came back after an auto-update: stay out of the way
	}
	newPanel(inst, a.iconOn, show)
	pSetTimer.Call(a.ctl, timerWatch, 100, 0)

	go a.scanLoop()
	go a.hookLoop()
	if !noUpdate {
		go a.updateLoop()
	}

	if updatedFrom != "" {
		log.Printf("updated from %s to %s", updatedFrom, version)
		a.notify("click updated", "Now running "+versionLabel()+".")
	}
	log.Printf("click %s started (%s)", versionLabel(), exe)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func singleInstance(waitForOld bool) uintptr {
	name := u16(`Local\b-neless-click`)
	for i := 0; ; i++ {
		h, _, err := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
		if h != 0 && err != syscall.Errno(errorAlreadyExists) {
			return h
		}
		if h != 0 {
			pCloseHandle.Call(h)
		}
		if !waitForOld || i >= 50 {
			return 0
		}
		time.Sleep(200 * time.Millisecond) // the old version is still shutting down
	}
}

func dataDir() string {
	dir, err := os.UserCacheDir() // %LocalAppData%
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "click")
	os.MkdirAll(dir, 0o755)
	return dir
}

func setupLog() {
	p := filepath.Join(dataDir(), "click.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		os.Remove(p)
	}
	if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(f)
	}
}

func logPanic(where string) {
	if r := recover(); r != nil {
		log.Printf("panic in %s: %v\n%s", where, r, debug.Stack())
	}
}

// ---------------- window procedure (GUI thread) ----------------

func ctlWndProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmHotkey:
		if w == quitKeyID {
			a.quit()
		} else {
			a.toggle()
		}
		return 0
	case wmTray:
		switch uint32(l) {
		case wmLButtonUp:
			a.panel.show()
		case wmRButtonUp:
			a.showMenu()
		}
		return 0
	case wmResults:
		a.onResults()
		return 0
	case wmScroll:
		if a.enabled.Load() && a.curFG != 0 {
			a.invalidate()
			a.rescanIn(350) // let smooth scrolling settle
		}
		return 0
	case wmClick:
		if a.enabled.Load() && a.curFG != 0 {
			a.rescanIn(350)
		}
		return 0
	case wmTimer:
		switch w {
		case timerWatch:
			a.watch()
		case timerRescan:
			pKillTimer.Call(hwnd, timerRescan)
			a.kick()
		}
		return 0
	case wmRestart:
		a.restart()
		return 0
	case wmDestroy:
		a.removeTrayIcon()
		a.ov.hide()
		pPostQuitMessage.Call(0)
		return 0
	}
	if a != nil && a.taskbarCreated != 0 && uint32(m) == a.taskbarCreated {
		a.addTrayIcon() // Explorer restarted
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, w, l)
	return r
}

func (a *app) kick() {
	select {
	case a.trigger <- struct{}{}:
	default:
	}
}

func (a *app) rescanIn(ms uintptr) { pSetTimer.Call(a.ctl, timerRescan, ms, 0) }

// invalidate hides the boxes until a scan that started after now comes back.
func (a *app) invalidate() {
	a.invalidatedAt = time.Now()
	a.ov.hide()
}

// watch runs every 100ms: follows the foreground browser window and its position.
func (a *app) watch() {
	if !a.enabled.Load() {
		return
	}
	fg := foregroundBrowser()
	if fg != a.curFG {
		a.curFG = fg
		a.invalidate()
		if fg != 0 {
			a.curRect = windowBounds(fg)
			a.kick()
		}
		return
	}
	if fg == 0 {
		return
	}
	if r := windowBounds(fg); r != a.curRect {
		a.curRect = r
		a.invalidate()
		a.rescanIn(250)
	}
}

func (a *app) onResults() {
	res := a.latest.Load()
	if res == nil || !a.enabled.Load() {
		return
	}
	if res.hwnd == 0 || res.hwnd != a.curFG {
		a.ov.hide()
		return
	}
	if res.started.Before(a.invalidatedAt) || res.win != a.curRect {
		return // stale; a fresh scan is already queued
	}
	a.ov.draw(res.win, res.items)
	if len(res.items) != a.shownCount {
		a.shownCount = len(res.items)
		a.updateTray()
	}
}

func (a *app) toggle() {
	on := !a.enabled.Load()
	a.enabled.Store(on)
	a.curFG = 0
	a.shownCount = 0
	a.ov.hide()
	if on {
		a.watch()
	}
	a.updateTray()
	a.panel.invalidate()
}

// quit closes click completely.
func (a *app) quit() {
	if a.panel != nil && a.panel.hwnd != 0 {
		pDestroyWindow.Call(a.panel.hwnd)
	}
	pDestroyWindow.Call(a.ctl)
}

func (a *app) showMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	add := func(flags, id uintptr, text string) {
		var p uintptr
		if text != "" {
			p = uintptr(unsafe.Pointer(u16(text)))
		}
		pAppendMenuW.Call(menu, flags, id, p)
	}
	toggleFlags := uintptr(mfString)
	if a.enabled.Load() {
		toggleFlags |= mfChecked
	}
	label := "Highlight clickable things"
	if a.hotkeyOK {
		label += "\tCtrl+Alt+H"
	}
	add(mfString, menuWindow, "Open click window")
	add(toggleFlags, menuToggle, label)
	add(mfString, menuUpdate, "Check for updates")
	add(mfString, menuGitHub, "Open GitHub page")
	add(mfSeparator, 0, "")
	add(mfString|mfGrayed, 0, "click "+versionLabel())
	add(mfString, menuExit, "Close click")

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(a.ctl)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmRightBtn|tpmNoNotify|tpmRetCmd, uintptr(pt.X), uintptr(pt.Y), 0, a.ctl, 0)
	pPostMessageW.Call(a.ctl, wmNull, 0, 0)
	pDestroyMenu.Call(menu)

	switch cmd {
	case menuToggle:
		a.toggle()
	case menuUpdate:
		go a.checkUpdate(true)
	case menuGitHub:
		pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(repoURL))), 0, 0, swShowNormal)
	case menuWindow:
		a.panel.show()
	case menuExit:
		a.quit()
	}
}

func (a *app) restart() {
	a.removeTrayIcon()
	a.ov.hide()
	pCloseHandle.Call(a.mutex)
	a.mutex = 0
	if err := exec.Command(a.exe, "--updated-from="+version).Start(); err != nil {
		log.Printf("restart after update failed: %v", err)
		a.addTrayIcon()
		a.notify("click updated", "Restart click to start using the new version.")
		return
	}
	a.quit()
}

// ---------------- tray icon ----------------

func (a *app) tip() string {
	s := "click " + versionLabel()
	if !a.enabled.Load() {
		return s + " — off"
	}
	if a.shownCount > 0 {
		s += fmt.Sprintf(" — %d clickable", a.shownCount)
	} else {
		s += " — on"
	}
	if a.hotkeyOK {
		s += " (Ctrl+Alt+H)"
	}
	return s
}

func (a *app) icon() uintptr {
	if a.enabled.Load() {
		return a.iconOn
	}
	return a.iconOff
}

func (a *app) addTrayIcon() {
	a.nidMu.Lock()
	defer a.nidMu.Unlock()
	a.nid = notifyIconData{Wnd: a.ctl, ID: 1, Flags: nifMsg | nifIcon | nifTip, CallbackMessage: wmTray, Icon: a.icon()}
	a.nid.Size = uint32(unsafe.Sizeof(a.nid))
	copyU16(a.nid.Tip[:], a.tip())
	pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&a.nid)))
}

func (a *app) updateTray() {
	a.nidMu.Lock()
	defer a.nidMu.Unlock()
	a.nid.Flags = nifIcon | nifTip
	a.nid.Icon = a.icon()
	copyU16(a.nid.Tip[:], a.tip())
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&a.nid)))
	a.panel.setIcon(a.nid.Icon)
}

func (a *app) removeTrayIcon() {
	a.nidMu.Lock()
	defer a.nidMu.Unlock()
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&a.nid)))
}

// notify shows a Windows notification from the tray icon. Safe from any goroutine.
func (a *app) notify(title, text string) {
	a.nidMu.Lock()
	defer a.nidMu.Unlock()
	a.nid.Flags = nifInfo
	a.nid.InfoFlags = niifInfo
	copyU16(a.nid.InfoTitle[:], title)
	copyU16(a.nid.Info[:], text)
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&a.nid)))
}

// ---------------- background workers ----------------

// scanLoop finds clickable elements with UI Automation on its own COM thread.
func (a *app) scanLoop() {
	runtime.LockOSThread()
	defer logPanic("scanner")
	s, err := newScanner()
	if err != nil {
		log.Printf("scanner init: %v", err)
		a.notify("click can't scan", "Windows UI Automation isn't available: "+err.Error())
		return
	}
	period := 1500 * time.Millisecond
	lastErr := ""
	for {
		wait := period
		if !a.enabled.Load() {
			wait = time.Hour
		}
		select {
		case <-a.trigger:
		case <-time.After(wait):
		}
		if !a.enabled.Load() {
			continue
		}
		res := &scanResult{started: time.Now(), hwnd: foregroundBrowser()}
		if res.hwnd != 0 {
			res.win = windowBounds(res.hwnd)
			items, err := s.scan(res.hwnd)
			if err != nil && err.Error() != lastErr {
				log.Printf("scan: %v", err)
			}
			if err != nil {
				lastErr = err.Error()
			} else {
				lastErr = ""
			}
			res.items = filterItems(items, res.win)
			// back off on heavy pages so the browser stays snappy
			period = min(max(3*time.Since(res.started), 1500*time.Millisecond), 6*time.Second)
		}
		a.latest.Store(res)
		postMessage(a.ctl, wmResults, 0, 0)
	}
}

// hookLoop watches the mouse wheel and clicks (only to know when the page
// scrolled or changed, so stale boxes can be hidden and the page rescanned).
func (a *app) hookLoop() {
	runtime.LockOSThread()
	defer logPanic("mouse hook")
	cb := syscall.NewCallback(func(code, w, l uintptr) uintptr {
		if int32(code) >= 0 && a.enabled.Load() {
			switch w {
			case wmMouseWheel, wmMouseHWheel:
				postMessage(a.ctl, wmScroll, 0, 0)
			case wmLButtonUp:
				postMessage(a.ctl, wmClick, 0, 0)
			}
		}
		r, _, _ := pCallNextHookEx.Call(0, code, w, l)
		return r
	})
	inst, _, _ := pGetModuleHandleW.Call(0)
	h, _, err := pSetWindowsHookExW.Call(whMouseLL, cb, inst, 0)
	if h == 0 {
		log.Printf("mouse hook unavailable: %v", err)
		return
	}
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
	}
}

func (a *app) updateLoop() {
	defer logPanic("updater")
	if version == "dev" {
		return // local builds don't auto-update; use "Check for updates" to force it
	}
	time.Sleep(5 * time.Second)
	for {
		a.checkUpdate(false)
		time.Sleep(6 * time.Hour)
	}
}

var updating sync.Mutex

func (a *app) checkUpdate(manual bool) {
	defer logPanic("update check")
	if !updating.TryLock() {
		return
	}
	defer updating.Unlock()
	u, err := findUpdate(a.exe)
	if err != nil {
		log.Printf("update check: %v", err)
		if manual {
			a.notify("Couldn't check for updates", err.Error())
		}
		return
	}
	if u == nil {
		if manual {
			a.notify("click is up to date", "You're running "+versionLabel()+".")
		}
		return
	}
	log.Printf("updating to %s from %s", u.label, u.url)
	a.notify("Updating click", "Downloading "+u.label+"…")
	if err := installUpdate(a.exe, u); err != nil {
		log.Printf("update failed: %v", err)
		a.notify("click update failed", err.Error())
		return
	}
	postMessage(a.ctl, wmRestart, 0, 0)
}
