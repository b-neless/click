package main

import (
	"math"
	"unsafe"
)

// makeIcon draws the tray icon at runtime: a highlight box with a mouse pointer.
func makeIcon(active bool) uintptr {
	const n = 32
	type px struct{ r, g, b, a float64 }
	img := make([]px, n*n)

	over := func(x, y int, r, g, b, a float64) {
		if x < 0 || y < 0 || x >= n || y >= n || a <= 0 {
			return
		}
		d := &img[y*n+x]
		oa := a + d.a*(1-a)
		if oa == 0 {
			return
		}
		d.r = (r*a + d.r*d.a*(1-a)) / oa
		d.g = (g*a + d.g*d.a*(1-a)) / oa
		d.b = (b*a + d.b*d.a*(1-a)) / oa
		d.a = oa
	}
	// coverage-based shape painter (4x4 supersampling)
	paint := func(inside func(fx, fy float64) bool, r, g, b, a float64) {
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				hit := 0
				for sy := 0; sy < 4; sy++ {
					for sx := 0; sx < 4; sx++ {
						if inside(float64(x)+(float64(sx)+0.5)/4, float64(y)+(float64(sy)+0.5)/4) {
							hit++
						}
					}
				}
				over(x, y, r, g, b, a*float64(hit)/16)
			}
		}
	}
	roundRect := func(x0, y0, x1, y1, rad float64) func(float64, float64) bool {
		return func(x, y float64) bool {
			cx := math.Max(x0+rad, math.Min(x, x1-rad))
			cy := math.Max(y0+rad, math.Min(y, y1-rad))
			return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= rad*rad && x >= x0 && x <= x1 && y >= y0 && y <= y1
		}
	}
	polygon := func(pts [][2]float64, ox, oy float64) func(float64, float64) bool {
		return func(x, y float64) bool {
			x, y = x-ox, y-oy
			in := false
			for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
				xi, yi, xj, yj := pts[i][0], pts[i][1], pts[j][0], pts[j][1]
				if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
					in = !in
				}
			}
			return in
		}
	}

	r, g, b := 1.0, 0.77, 0.0 // amber
	if !active {
		r, g, b = 0.6, 0.6, 0.6
	}
	outer := roundRect(1, 1, 25, 25, 5)
	inner := roundRect(4.5, 4.5, 21.5, 21.5, 2.5)
	paint(func(x, y float64) bool { return inner(x, y) }, r, g, b, 0.30)
	paint(func(x, y float64) bool { return outer(x, y) && !inner(x, y) }, r, g, b, 1)

	arrow := [][2]float64{{0, 0}, {0, 15.5}, {4, 12}, {6.8, 18}, {9.4, 16.8}, {6.6, 11}, {11.5, 11}}
	tipX, tipY := 14.0, 12.0
	for _, d := range [][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
		paint(polygon(arrow, tipX+d[0], tipY+d[1]), 0.08, 0.08, 0.1, 0.9)
	}
	paint(polygon(arrow, tipX, tipY), 1, 1, 1, 1)

	// to a bottom-up premultiplied BGRA DIB
	bi := bitmapInfoHeader{Width: n, Height: n, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits uintptr
	hdc, _, _ := pGetDC.Call(0)
	color, _, _ := pCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	pReleaseDC.Call(0, hdc)
	if color == 0 || bits == 0 {
		return 0
	}
	out := unsafe.Slice((*uint32)(unsafe.Pointer(bits)), n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			p := img[y*n+x]
			a := uint32(math.Round(p.a * 255))
			out[(n-1-y)*n+x] = a<<24 |
				uint32(math.Round(p.r*p.a*255))<<16 |
				uint32(math.Round(p.g*p.a*255))<<8 |
				uint32(math.Round(p.b*p.a*255))
		}
	}
	mask, _, _ := pCreateBitmap.Call(n, n, 1, 1, 0)
	ii := iconInfo{FIcon: 1, HbmMask: mask, HbmColor: color}
	icon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(color)
	pDeleteObject.Call(mask)
	return icon
}
