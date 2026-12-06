package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// Minimal hand-rolled UI Automation client (no cgo, no dependencies).
// vtable slots follow uiautomationclient.idl; IUnknown occupies 0-2.

var (
	clsidCUIAutomation = guid{0xFF48DBA4, 0x60EF, 0x4201, [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	iidIUIAutomation   = guid{0x30CBE57D, 0xD9D0, 0x452A, [8]byte{0xAB, 0x13, 0x7A, 0xC5, 0xAC, 0x48, 0x25, 0xEE}}

	oleaut32      = syscall.NewLazyDLL("oleaut32.dll")
	pVariantClear = oleaut32.NewProc("VariantClear")
)

const (
	// IUnknown
	vRelease = 2
	// IUIAutomation
	vElementFromHandle               = 6
	vCreateCacheRequest              = 20
	vCreatePropertyCondition         = 23
	vCreateAndCondition              = 25
	vCreateOrConditionFromNativeArry = 30
	// IUIAutomationElement
	vFindAllBuildCache          = 8
	vGetCachedPropertyValue     = 12
	vGetCachedControlType       = 53
	vGetCachedBoundingRectangle = 75
	// IUIAutomationElementArray
	vArrLength     = 3
	vArrGetElement = 4
	// IUIAutomationCacheRequest
	vAddProperty              = 3
	vPutAutomationElementMode = 11

	treeScopeDescendants = 4

	propBoundingRect          = 30001
	propControlType           = 30003
	propIsOffscreen           = 30022
	propIsExpandCollapseAvail = 30028
	propIsInvokeAvail         = 30031
	propIsSelectionItemAvail  = 30036
	propIsToggleAvail         = 30041
	propLegacyDefaultAction   = 30100

	ctButton      = 50000
	ctCheckBox    = 50002
	ctComboBox    = 50003
	ctEdit        = 50004
	ctHyperlink   = 50005
	ctImage       = 50006
	ctMenuItem    = 50011
	ctRadioButton = 50013
	ctSlider      = 50015
	ctTabItem     = 50019
	ctText        = 50020
	ctTreeItem    = 50024
	ctDocument    = 50030
	ctSplitButton = 50031

	vtI4   = 3
	vtBSTR = 8
	vtBool = 11
)

// VARIANT is 24 bytes on x64 and is passed by pointer under the x64 ABI.
type variant struct {
	VT       uint16
	_        [3]uint16
	Val      int64
	Reserved int64
}

//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) int32 {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return int32(r)
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, vRelease)
	}
}

type item struct {
	r      rect
	kind   int32  // UIA control type
	action string // MSAA default action ("jump", "press", "click ancestor", ...), may be empty
}

type uiaScanner struct {
	uia, cond, cache uintptr
}

func newScanner() (*uiaScanner, error) {
	// Caller must be on a locked OS thread.
	pCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
	s := &uiaScanner{}
	hr, _, _ := pCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, 1, /* CLSCTX_INPROC_SERVER */
		uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&s.uia)))
	if int32(hr) < 0 || s.uia == 0 {
		return nil, fmt.Errorf("CoCreateInstance(CUIAutomation) failed: 0x%08X", uint32(hr))
	}

	propCond := func(id int32, v *variant) uintptr {
		var c uintptr
		comCall(s.uia, vCreatePropertyCondition, uintptr(id), uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&c)))
		return c
	}
	i4 := func(n int32) *variant { return &variant{VT: vtI4, Val: int64(n)} }
	boolean := func(b bool) *variant {
		v := &variant{VT: vtBool}
		if b {
			v.Val = 0xFFFF // VARIANT_TRUE
		}
		return v
	}

	// Things that act like links/buttons, plus the web page (Document) itself so
	// we know where the page is and can ignore the browser's own toolbar.
	var conds []uintptr
	for _, ct := range []int32{ctButton, ctHyperlink, ctCheckBox, ctRadioButton, ctComboBox,
		ctMenuItem, ctTabItem, ctSplitButton, ctTreeItem, ctSlider, ctDocument} {
		if c := propCond(propControlType, i4(ct)); c != 0 {
			conds = append(conds, c)
		}
	}
	for _, p := range []int32{propIsInvokeAvail, propIsToggleAvail, propIsExpandCollapseAvail, propIsSelectionItemAvail} {
		if c := propCond(p, boolean(true)); c != 0 {
			conds = append(conds, c)
		}
	}
	if len(conds) == 0 {
		return nil, errors.New("could not build UIA conditions")
	}
	var anyClickable uintptr
	comCall(s.uia, vCreateOrConditionFromNativeArry, uintptr(unsafe.Pointer(&conds[0])), uintptr(len(conds)), uintptr(unsafe.Pointer(&anyClickable)))
	for _, c := range conds {
		comRelease(c)
	}
	onscreen := propCond(propIsOffscreen, boolean(false))
	comCall(s.uia, vCreateAndCondition, anyClickable, onscreen, uintptr(unsafe.Pointer(&s.cond)))
	comRelease(anyClickable)
	comRelease(onscreen)
	if s.cond == 0 {
		return nil, errors.New("could not build UIA search condition")
	}

	comCall(s.uia, vCreateCacheRequest, uintptr(unsafe.Pointer(&s.cache)))
	if s.cache == 0 {
		return nil, errors.New("could not create UIA cache request")
	}
	comCall(s.cache, vAddProperty, propBoundingRect)
	comCall(s.cache, vAddProperty, propControlType)
	comCall(s.cache, vAddProperty, propLegacyDefaultAction)
	comCall(s.cache, vPutAutomationElementMode, 0) // AutomationElementMode_None: cached data only, much faster
	return s, nil
}

// scan returns every on-screen candidate element inside the given top-level window.
func (s *uiaScanner) scan(hwnd uintptr) ([]item, error) {
	var el uintptr
	if hr := comCall(s.uia, vElementFromHandle, hwnd, uintptr(unsafe.Pointer(&el))); hr < 0 || el == 0 {
		return nil, fmt.Errorf("ElementFromHandle: 0x%08X", uint32(hr))
	}
	defer comRelease(el)

	var arr uintptr
	if hr := comCall(el, vFindAllBuildCache, treeScopeDescendants, s.cond, s.cache, uintptr(unsafe.Pointer(&arr))); hr < 0 {
		return nil, fmt.Errorf("FindAllBuildCache: 0x%08X", uint32(hr))
	}
	if arr == 0 {
		return nil, nil
	}
	defer comRelease(arr)

	var n int32
	comCall(arr, vArrLength, uintptr(unsafe.Pointer(&n)))
	items := make([]item, 0, n)
	for i := int32(0); i < n; i++ {
		var e uintptr
		if hr := comCall(arr, vArrGetElement, uintptr(i), uintptr(unsafe.Pointer(&e))); hr < 0 || e == 0 {
			continue
		}
		var it item
		comCall(e, vGetCachedBoundingRectangle, uintptr(unsafe.Pointer(&it.r)))
		comCall(e, vGetCachedControlType, uintptr(unsafe.Pointer(&it.kind)))
		it.action = cachedString(e, propLegacyDefaultAction)
		comRelease(e)
		items = append(items, it)
	}
	return items, nil
}

func cachedString(e uintptr, prop int32) string {
	v := new(variant)
	if hr := comCall(e, vGetCachedPropertyValue, uintptr(prop), uintptr(unsafe.Pointer(v))); hr < 0 {
		return ""
	}
	defer pVariantClear.Call(uintptr(unsafe.Pointer(v)))
	if v.VT != vtBSTR || v.Val == 0 {
		return ""
	}
	p := uintptr(v.Val)
	n := *(*uint32)(unsafe.Pointer(p - 4)) / 2 // BSTR length prefix, in bytes
	if n > 256 {
		n = 256
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n))
}

// ---- deciding what to highlight ----

// "Strong" types are real controls (links, buttons, ...). Everything else that
// matched (plain divs with a click handler, list items, ...) is "weak".
func strongKind(k int32) bool {
	switch k {
	case ctHyperlink, ctButton, ctSplitButton, ctCheckBox, ctRadioButton, ctComboBox,
		ctMenuItem, ctTabItem, ctTreeItem, ctSlider:
		return true
	}
	return false
}

func area(r rect) int64 {
	if r.w() <= 0 || r.h() <= 0 {
		return 0
	}
	return int64(r.w()) * int64(r.h())
}

func intersect(a, b rect) rect {
	r := rect{max(a.Left, b.Left), max(a.Top, b.Top), min(a.Right, b.Right), min(a.Bottom, b.Bottom)}
	if r.Right < r.Left {
		r.Right = r.Left
	}
	if r.Bottom < r.Top {
		r.Bottom = r.Top
	}
	return r
}

func contains(outer, inner rect) bool {
	return inner.Left >= outer.Left && inner.Top >= outer.Top && inner.Right <= outer.Right && inner.Bottom <= outer.Bottom
}

// filterItems keeps the individual things you'd click — the places where the
// mouse pointer turns into a hand — and throws away containers.
func filterItems(items []item, win rect) []item {
	// 1. Where is the web page? (Only highlight inside it, not the tab strip/toolbar.)
	var pages []rect
	var pageArea int64
	for _, it := range items {
		if it.kind != ctDocument {
			continue
		}
		if r := intersect(it.r, win); r.w() > 80 && r.h() > 80 {
			pages = append(pages, r)
			pageArea = max(pageArea, area(r))
		}
	}
	if len(pages) == 0 {
		pages, pageArea = []rect{win}, area(win)
	}

	// 2. Candidates, clipped to the page they sit in.
	seen := make(map[rect]bool, len(items))
	var cands []item
	for _, it := range items {
		if it.kind == ctDocument || it.kind == ctEdit {
			continue // text boxes show a text cursor, not a hand
		}
		if strings.Contains(strings.ToLower(it.action), "ancestor") {
			continue // only clickable because something around it is
		}
		var best rect
		for _, p := range pages {
			if c := intersect(it.r, p); area(c) > area(best) {
				best = c
			}
		}
		if best.w() < 6 || best.h() < 6 {
			continue
		}
		if area(best)*100 > pageArea*40 {
			continue // covers a big chunk of the page: a container, not a button
		}
		if seen[best] {
			continue
		}
		seen[best] = true
		it.r = best
		cands = append(cands, it)
	}
	if len(cands) > 4000 {
		cands = cands[:4000]
	}

	// 3. Text and pictures inside a link/button are part of that link/button.
	var kept []item
	for i, it := range cands {
		if it.kind == ctText || it.kind == ctImage {
			inside := false
			for j, o := range cands {
				if i != j && o.kind != ctText && o.kind != ctImage && contains(o.r, it.r) {
					inside = true
					break
				}
			}
			if inside {
				continue
			}
		}
		kept = append(kept, it)
	}

	// 4. Anything that wraps several other clickable things is a section/wrapper
	//    with a catch-all click handler (why whole pages used to light up). Drop it.
	out := kept[:0:0]
	for i, it := range kept {
		limit := 2
		if strongKind(it.kind) {
			limit = 3
		}
		n := 0
		for j, o := range kept {
			if i != j && contains(it.r, o.r) && o.r != it.r {
				if n++; n >= limit {
					break
				}
			}
		}
		if n < limit {
			out = append(out, it)
		}
	}
	return out
}

// ---- browser detection ----

var browserExes = map[string]bool{
	"chrome.exe": true, "msedge.exe": true, "firefox.exe": true, "brave.exe": true,
	"opera.exe": true, "vivaldi.exe": true, "arc.exe": true, "chromium.exe": true,
	"librewolf.exe": true, "waterfox.exe": true, "floorp.exe": true, "zen.exe": true,
	"thorium.exe": true, "comet.exe": true, "iexplore.exe": true, "palemoon.exe": true,
	"duckduckgo.exe": true, "yandex.exe": true, "whale.exe": true, "seamonkey.exe": true,
}

var (
	pidMu    sync.Mutex
	pidCache = map[uint32]bool{}
)

func isBrowserWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	pidMu.Lock()
	defer pidMu.Unlock()
	if v, ok := pidCache[pid]; ok {
		return v
	}
	if len(pidCache) > 512 {
		pidCache = map[uint32]bool{}
	}
	v := browserExes[strings.ToLower(filepath.Base(processPath(pid)))]
	pidCache[pid] = v
	return v
}

func processPath(pid uint32) string {
	h, _, _ := pOpenProcess.Call(processQueryLimited, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if r, _, _ := pQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// foregroundBrowser returns the top-level browser window the user is looking at, or 0.
func foregroundBrowser() uintptr {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return 0
	}
	root, _, _ := pGetAncestor.Call(fg, gaRoot)
	if root == 0 {
		root = fg
	}
	if iconic, _, _ := pIsIconic.Call(root); iconic != 0 {
		return 0
	}
	if !isBrowserWindow(root) {
		return 0
	}
	return root
}
