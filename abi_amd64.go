package main

import "unsafe"

// Compile-time checks that the Go structs match the Windows x64 layouts.
var (
	_ [unsafe.Sizeof(notifyIconData{}) - 976]struct{}
	_ [976 - unsafe.Sizeof(notifyIconData{})]struct{}
	_ [unsafe.Sizeof(msg{}) - 48]struct{}
	_ [48 - unsafe.Sizeof(msg{})]struct{}
	_ [unsafe.Sizeof(wndClassEx{}) - 80]struct{}
	_ [80 - unsafe.Sizeof(wndClassEx{})]struct{}
	_ [unsafe.Sizeof(bitmapInfoHeader{}) - 40]struct{}
	_ [40 - unsafe.Sizeof(bitmapInfoHeader{})]struct{}
	_ [unsafe.Sizeof(iconInfo{}) - 32]struct{}
	_ [32 - unsafe.Sizeof(iconInfo{})]struct{}
	_ [unsafe.Sizeof(variant{}) - 24]struct{}
	_ [24 - unsafe.Sizeof(variant{})]struct{}
)

var (
	_ [unsafe.Sizeof(paintStruct{}) - 72]struct{}
	_ [72 - unsafe.Sizeof(paintStruct{})]struct{}
	_ [unsafe.Sizeof(trackMouseEvent{}) - 24]struct{}
	_ [24 - unsafe.Sizeof(trackMouseEvent{})]struct{}
)
