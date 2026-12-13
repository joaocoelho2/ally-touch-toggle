package main

import "testing"

func TestParseTouchState(t *testing.T) {
	for _, tt := range []struct {
		out  string
		want touchState
	}{{"ON", touchOn}, {"OFF", touchOff}, {"", touchUnknown},
		{"WARNING: not ON", touchUnknown}, {"OFF\r\nON", touchUnknown},
		{"unknown", touchUnknown}, {"off", touchUnknown}} {
		got, err := parseTouchState(tt.out)
		if got != tt.want || (err != nil) != (tt.want == touchUnknown) {
			t.Errorf("parse %q = %v, %v; want state %v", tt.out, got, err, tt.want)
		}
	}
}

func TestRecoveryQueue(t *testing.T) {
	for _, tt := range []struct{ pending, op, want uintptr }{
		{0, idToggle, 0}, {0, idStartup, 0}, {0, idRestore, idRestore},
		{0, idExit, idExit}, {idRestore, idExit, idExit},
		{idRestore, idToggle, idRestore}, {idExit, idRestore, idExit},
	} {
		if got := nextRecovery(tt.pending, tt.op); got != tt.want {
			t.Errorf("nextRecovery(%d,%d) = %d, want %d", tt.pending, tt.op, got, tt.want)
		}
	}
}
