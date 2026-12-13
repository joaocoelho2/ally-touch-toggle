//go:build windows && amd64

package main

import (
	"testing"
	"unsafe"
)

func TestWindowsStructLayouts(t *testing.T) {
	for name, x := range map[string][2]uintptr{
		"MSG":             {unsafe.Sizeof(msg{}), 48},
		"WNDCLASSEXW":     {unsafe.Sizeof(wndClass{}), 80},
		"PAINTSTRUCT":     {unsafe.Sizeof(paintStruct{}), 72},
		"MONITORINFO":     {unsafe.Sizeof(monitorInfo{}), 40},
		"NOTIFYICONDATAW": {unsafe.Sizeof(notifyIconData{}), 976},
	} {
		if x[0] != x[1] {
			t.Errorf("%s is %d bytes, want %d", name, x[0], x[1])
		}
	}
}
