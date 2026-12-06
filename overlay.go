package main

import (
	"syscall"
	"unsafe"
)

// overlay is a click-through, always-on-top, per-pixel-alpha window that sits
// exactly over the browser window and draws the highlight boxes.
type overlay struct {
	hwnd    uintptr
	memDC   uintptr
	bmp     uintptr
	oldBmp  uintptr
	pix     []uint32
	w, h    int32
	visible bool
}

var (
	// premultiplied BGRA
	colLinkFill   = premul(255, 196, 0, 46)
	colLinkEdge   = premul(255, 196, 0, 255)
	colInputFill  = premul(0, 200, 255, 40)
	colInputEdge  = premul(0, 200, 255, 255)
	colShadowEdge = premul(20, 20, 20, 150)
)

func premul(r, g, b, a uint32) uint32 {
	return a<<24 | (r*a/255)<<16 | (g*a/255)<<8 | (b * a / 255)
}

func overlayWndProc(hwnd, m, w, l uintptr) uintptr {
	if m == wmNCHitTest {
		return htTransparent
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, w, l)
	return r
}

func newOverlay(inst uintptr) *overlay {
	cls := u16("ClickHighlightOverlay")
	wc := wndClassEx{
		WndProc:   syscall.NewCallback(overlayWndProc),
		Instance:  inst,
		ClassName: cls,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	h, _, _ := pCreateWindowExW.Call(
		wsExLayered|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("click overlay"))),
		wsPopup, 0, 0, 1, 1, 0, 0, inst, 0)
	return &overlay{hwnd: h}
}

func (o *overlay) hide() {
	if o.visible {
		pShowWindow.Call(o.hwnd, swHide)
		o.visible = false
	}
}

func (o *overlay) ensureSurface(w, h int32) bool {
	if o.bmp != 0 && w == o.w && h == o.h {
		return true
	}
	if o.bmp != 0 {
		pSelectObject.Call(o.memDC, o.oldBmp)
		pDeleteObject.Call(o.bmp)
		o.bmp, o.pix = 0, nil
	}
	if o.memDC == 0 {
		o.memDC, _, _ = pCreateCompatibleDC.Call(0)
	}
	bi := bitmapInfoHeader{Width: w, Height: -h, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits uintptr
	bmp, _, _ := pCreateDIBSection.Call(o.memDC, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == 0 {
		return false
	}
	o.bmp, o.w, o.h = bmp, w, h
	o.oldBmp, _, _ = pSelectObject.Call(o.memDC, bmp)
	o.pix = unsafe.Slice((*uint32)(unsafe.Pointer(bits)), int(w)*int(h))
	return true
}

func (o *overlay) fill(x0, y0, x1, y1 int32, c uint32) {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > o.w {
		x1 = o.w
	}
	if y1 > o.h {
		y1 = o.h
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for y := y0; y < y1; y++ {
		row := o.pix[int(y)*int(o.w)+int(x0) : int(y)*int(o.w)+int(x1)]
		for i := range row {
			row[i] = c
		}
	}
}

func (o *overlay) ring(x0, y0, x1, y1, t int32, c uint32) {
	o.fill(x0, y0, x1, y0+t, c)
	o.fill(x0, y1-t, x1, y1, c)
	o.fill(x0, y0+t, x0+t, y1-t, c)
	o.fill(x1-t, y0+t, x1, y1-t, c)
}

// draw paints the boxes (screen coordinates) over the window at win.
func (o *overlay) draw(win rect, items []item) {
	if len(items) == 0 || win.w() <= 0 || win.h() <= 0 {
		o.hide()
		return
	}
	if !o.ensureSurface(win.w(), win.h()) {
		o.hide()
		return
	}
	clear(o.pix)
	local := func(r rect) (int32, int32, int32, int32) {
		return r.Left - win.Left, r.Top - win.Top, r.Right - win.Left, r.Bottom - win.Top
	}
	isInput := func(k int32) bool { return k == ctEdit || k == ctComboBox }
	for _, it := range items {
		x0, y0, x1, y1 := local(it.r)
		c := colLinkFill
		if isInput(it.kind) {
			c = colInputFill
		}
		o.fill(x0, y0, x1, y1, c)
	}
	for _, it := range items {
		x0, y0, x1, y1 := local(it.r)
		o.ring(x0-1, y0-1, x1+1, y1+1, 1, colShadowEdge)
	}
	for _, it := range items {
		x0, y0, x1, y1 := local(it.r)
		c := colLinkEdge
		if isInput(it.kind) {
			c = colInputEdge
		}
		o.ring(x0, y0, x1, y1, 2, c)
	}

	dst := point{win.Left, win.Top}
	sz := size{win.w(), win.h()}
	src := point{}
	blend := blendFunction{BlendOp: acSrcOver, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	pUpdateLayeredWindow.Call(o.hwnd, 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&sz)), o.memDC,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	pSetWindowPos.Call(o.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if !o.visible {
		pShowWindow.Call(o.hwnd, swShowNoActivate)
		o.visible = true
	}
}
