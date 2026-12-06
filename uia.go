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
	ctSplitButton = 50031

	vtI4   = 3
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
	r    rect
	kind int32 // UIA control type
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

	var conds []uintptr
	for _, ct := range []int32{ctButton, ctHyperlink, ctCheckBox, ctRadioButton, ctComboBox, ctEdit,
		ctMenuItem, ctTabItem, ctSplitButton, ctTreeItem, ctSlider} {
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
	comCall(s.cache, vPutAutomationElementMode, 0) // AutomationElementMode_None: cached data only, much faster
	return s, nil
}

// scan returns every on-screen clickable element inside the given top-level window.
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
		comRelease(e)
		items = append(items, it)
	}
	return items, nil
}

// filterItems drops junk: tiny/offscreen boxes, page-sized containers, duplicates,
// and text/images that just sit inside an already highlighted link or button.
func filterItems(items []item, win rect) []item {
	winArea := int64(win.w()) * int64(win.h())
	seen := make(map[rect]bool, len(items))
	var out, inner []item
	for _, it := range items {
		r := it.r
		if r.w() < 4 || r.h() < 4 {
			continue
		}
		if r.Right <= win.Left || r.Bottom <= win.Top || r.Left >= win.Right || r.Top >= win.Bottom {
			continue
		}
		if winArea > 0 && int64(r.w())*int64(r.h()) > winArea/2 {
			continue
		}
		if seen[r] {
			continue
		}
		seen[r] = true
		if it.kind == ctText || it.kind == ctImage {
			inner = append(inner, it)
		} else {
			out = append(out, it)
		}
	}
	for _, t := range inner {
		covered := false
		for _, o := range out {
			if t.r.Left >= o.r.Left && t.r.Top >= o.r.Top && t.r.Right <= o.r.Right && t.r.Bottom <= o.r.Bottom {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, t)
		}
	}
	if len(out) > 6000 {
		out = out[:6000]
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
