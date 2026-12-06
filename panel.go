package main

import (
	"math"
	"syscall"
	"unsafe"
)

// panel is the small "click" window: it has a taskbar button, shows whether
// highlighting is on, and has big buttons to turn it off/on and to close click.
// Closing the window (X, Alt+F4, or right-click the taskbar button → Close) quits.
type panel struct {
	hwnd      uintptr
	dpi       uint32
	fonts     [4]uintptr // title, body, button, small
	hover     int
	pressed   int
	focus     int
	showFocus bool
	tracking  bool
}

const (
	panelClass = "ClickControlPanel"
	panelW     = 340 // client size in 96-DPI pixels
	panelH     = 252
	panelStyle = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox

	btnToggle = 0
	btnClose  = 1
)

func newPanel(inst, icon uintptr, show uintptr) *panel {
	p := &panel{hover: -1, pressed: -1, dpi: 96}
	a.panel = p
	cls := u16(panelClass)
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{WndProc: syscall.NewCallback(panelWndProc), Instance: inst, ClassName: cls,
		Cursor: cursor, Icon: icon, IconSm: icon}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	h, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("click"))),
		panelStyle, cwUseDefault, cwUseDefault, 100, 100, 0, 0, inst, 0)
	if h == 0 {
		return p
	}
	p.hwnd = h
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(h); d != 0 {
			p.dpi = uint32(d)
		}
	} else {
		hdc, _, _ := pGetDC.Call(0)
		d, _, _ := pGetDeviceCaps.Call(hdc, logPixelsX)
		pReleaseDC.Call(0, hdc)
		if d != 0 {
			p.dpi = uint32(d)
		}
	}
	p.makeFonts()
	p.placeBottomRight()
	pShowWindow.Call(h, show)
	return p
}

func (p *panel) s(v float64) int32 { return int32(math.Round(v * float64(p.dpi) / 96)) }

func (p *panel) buttonRect(i int) rect {
	y := 106 + float64(i)*62
	return rect{p.s(20), p.s(y), p.s(panelW - 20), p.s(y + 52)}
}

func (p *panel) hit(x, y int32) int {
	for i := 0; i < 2; i++ {
		r := p.buttonRect(i)
		if x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom {
			return i
		}
	}
	return -1
}

func (p *panel) placeBottomRight() {
	r := rect{0, 0, p.s(panelW), p.s(panelH)}
	if pAdjustWindowRectExForDpi.Find() == nil {
		pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), panelStyle, 0, 0, uintptr(p.dpi))
	} else {
		pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), panelStyle, 0, 0)
	}
	var wa rect
	pSystemParametersInfoW.Call(spiWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	w, h := r.w(), r.h()
	x, y := wa.Right-w-p.s(24), wa.Bottom-h-p.s(24)
	pSetWindowPos.Call(p.hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
}

func (p *panel) makeFonts() {
	for _, f := range p.fonts {
		if f != 0 {
			pDeleteObject.Call(f)
		}
	}
	mk := func(pt float64, weight uintptr) uintptr {
		h := -int32(math.Round(pt * float64(p.dpi) / 72))
		f, _, _ := pCreateFontW.Call(uintptr(h), 0, 0, 0, weight, 0, 0, 0,
			1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
		return f
	}
	p.fonts = [4]uintptr{mk(14, 600), mk(10.5, 400), mk(12, 600), mk(9, 400)}
}

func (p *panel) invalidate() {
	if p != nil && p.hwnd != 0 {
		pInvalidateRect.Call(p.hwnd, 0, 0)
	}
}

func (p *panel) setIcon(icon uintptr) {
	if p != nil && p.hwnd != 0 {
		pSendMessageW.Call(p.hwnd, wmSetIcon, iconBig, icon)
		pSendMessageW.Call(p.hwnd, wmSetIcon, iconSmall, icon)
	}
}

func (p *panel) show() {
	if p != nil && p.hwnd != 0 {
		pShowWindow.Call(p.hwnd, swRestore)
		pSetForegroundWindow.Call(p.hwnd)
	}
}

func (p *panel) activate(i int) {
	switch i {
	case btnToggle:
		a.toggle()
	case btnClose:
		a.quit()
	}
}

// ---- drawing ----

func (p *panel) text(dc uintptr, s string, font uintptr, color uintptr, r rect, flags uintptr) {
	pSelectObject.Call(dc, font)
	pSetTextColor.Call(dc, color)
	pDrawTextW.Call(dc, uintptr(unsafe.Pointer(u16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|dtNoPrefix)
}

func (p *panel) shape(dc uintptr, r rect, fill, border uintptr, borderW int32, round bool) {
	brush, _, _ := pGetStockObject.Call(nullBrush)
	ownBrush := fill != ^uintptr(0)
	if ownBrush {
		brush, _, _ = pCreateSolidBrush.Call(fill)
	}
	pen, _, _ := pCreatePen.Call(0, uintptr(borderW), border)
	oldB, _, _ := pSelectObject.Call(dc, brush)
	oldP, _, _ := pSelectObject.Call(dc, pen)
	if round {
		rad := p.s(12)
		pRoundRect.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(rad), uintptr(rad))
	} else {
		pEllipse.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	}
	pSelectObject.Call(dc, oldB)
	pSelectObject.Call(dc, oldP)
	pDeleteObject.Call(pen)
	if ownBrush {
		pDeleteObject.Call(brush)
	}
}

func (p *panel) button(dc uintptr, i int, label, hint string, fill, hoverFill, border, textCol uintptr) {
	r := p.buttonRect(i)
	f := fill
	if p.hover == i {
		f = hoverFill
	}
	p.shape(dc, r, f, border, max(1, p.s(1)), true)
	if p.showFocus && p.focus == i {
		ring := rect{r.Left - p.s(4), r.Top - p.s(4), r.Right + p.s(4), r.Bottom + p.s(4)}
		p.shape(dc, ring, ^uintptr(0), rgb(9, 105, 218), max(2, p.s(2)), true)
	}
	inner := rect{r.Left + p.s(18), r.Top, r.Right - p.s(18), r.Bottom}
	p.text(dc, label, p.fonts[2], textCol, inner, dtLeft|dtVCenter|dtSingleLine)
	if hint != "" {
		p.text(dc, hint, p.fonts[3], rgb(101, 109, 118), inner, dtRight|dtVCenter|dtSingleLine)
	}
}

func (p *panel) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(rc.w()), uintptr(rc.h()))
	oldBmp, _, _ := pSelectObject.Call(mem, bmp)

	white, _, _ := pCreateSolidBrush.Call(rgb(255, 255, 255))
	pFillRect.Call(mem, uintptr(unsafe.Pointer(&rc)), white)
	pDeleteObject.Call(white)
	pSetBkMode.Call(mem, 1) // TRANSPARENT

	on := a.enabled.Load()
	ink, muted := rgb(31, 35, 40), rgb(87, 96, 106)
	amber, amberDark, amberHover := rgb(255, 196, 0), rgb(201, 148, 0), rgb(255, 211, 61)

	dot := rect{p.s(20), p.s(25), p.s(36), p.s(41)}
	title, sub := "Highlighting is on", "Things you can click in your browser get a yellow box."
	if on {
		p.shape(mem, dot, amber, amberDark, max(1, p.s(1)), false)
	} else {
		title, sub = "Highlighting is off", "Turn it back on to see the yellow boxes again."
		p.shape(mem, dot, rgb(208, 215, 222), rgb(140, 149, 159), max(1, p.s(1)), false)
	}
	p.text(mem, title, p.fonts[0], ink, rect{p.s(46), p.s(14), p.s(panelW - 20), p.s(52)}, dtLeft|dtVCenter|dtSingleLine)
	p.text(mem, sub, p.fonts[1], muted, rect{p.s(20), p.s(56), p.s(panelW - 20), p.s(100)}, dtLeft|dtWordBreak)

	hintH, hintQ := "", ""
	if a.hotkeyOK {
		hintH = "Ctrl+Alt+H"
	}
	if a.quitKeyOK {
		hintQ = "Ctrl+Alt+Q"
	}
	if on {
		p.button(mem, btnToggle, "Turn highlighting off", hintH, rgb(246, 248, 250), rgb(234, 238, 242), rgb(208, 215, 222), ink)
	} else {
		p.button(mem, btnToggle, "Turn highlighting on", hintH, amber, amberHover, amberDark, ink)
	}
	p.button(mem, btnClose, "Close click", hintQ, rgb(255, 235, 233), rgb(255, 215, 213), rgb(255, 129, 130), rgb(164, 14, 38))

	p.text(mem, "click "+versionLabel()+"  ·  updates itself automatically", p.fonts[3], rgb(140, 149, 159),
		rect{p.s(20), p.s(panelH - 30), p.s(panelW - 20), p.s(panelH - 6)}, dtLeft|dtVCenter|dtSingleLine|dtEndEllip)

	pBitBlt.Call(hdc, 0, 0, uintptr(rc.w()), uintptr(rc.h()), mem, 0, 0, srcCopy)
	pSelectObject.Call(mem, oldBmp)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

// ---- input ----

func panelWndProc(hwnd, m, w, l uintptr) uintptr {
	p := a.panel
	if p == nil || p.hwnd == 0 || p.hwnd != hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, w, l)
		return r
	}
	switch uint32(m) {
	case wmPaint:
		p.paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmMouseMove:
		x, y := int32(int16(l&0xFFFF)), int32(int16((l>>16)&0xFFFF))
		if !p.tracking {
			tme := trackMouseEvent{Flags: tmeLeave, Track: hwnd}
			tme.Size = uint32(unsafe.Sizeof(tme))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			p.tracking = true
		}
		if h := p.hit(x, y); h != p.hover {
			p.hover = h
			p.invalidate()
		}
		return 0
	case wmMouseLeave:
		p.tracking = false
		if p.hover != -1 {
			p.hover = -1
			p.invalidate()
		}
		return 0
	case wmLButtonDown:
		x, y := int32(int16(l&0xFFFF)), int32(int16((l>>16)&0xFFFF))
		p.pressed = p.hit(x, y)
		p.showFocus = false
		if p.pressed >= 0 {
			p.focus = p.pressed
			pSetCapture.Call(hwnd)
		}
		p.invalidate()
		return 0
	case wmLButtonUp:
		pReleaseCapture.Call()
		x, y := int32(int16(l&0xFFFF)), int32(int16((l>>16)&0xFFFF))
		pressed := p.pressed
		p.pressed = -1
		p.invalidate()
		if pressed >= 0 && p.hit(x, y) == pressed {
			p.activate(pressed)
		}
		return 0
	case wmSetCursor:
		if l&0xFFFF == htClient && p.hover >= 0 {
			hand, _, _ := pLoadCursorW.Call(0, idcHand)
			pSetCursor.Call(hand)
			return 1
		}
	case wmKeyDown:
		if l&(1<<30) != 0 {
			return 0 // ignore auto-repeat
		}
		switch w {
		case vkTab:
			p.focus = 1 - p.focus
			p.showFocus = true
			p.invalidate()
			return 0
		case vkReturn, vkSpace:
			p.activate(p.focus)
			return 0
		case vkEscape:
			pShowWindow.Call(hwnd, swMinimize)
			return 0
		}
	case wmDpiChanged:
		p.dpi = uint32(w & 0xFFFF)
		p.makeFonts()
		r := (*rect)(unsafe.Pointer(l))
		pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.w()), uintptr(r.h()), swpNoZOrder|swpNoActivate)
		p.invalidate()
		return 0
	case wmClose:
		a.quit()
		return 0
	case wmDestroy:
		for i, f := range p.fonts {
			if f != 0 {
				pDeleteObject.Call(f)
				p.fonts[i] = 0
			}
		}
		p.hwnd = 0
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, w, l)
	return r
}
