package main

import (
	"errors"
	"testing"
)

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

func TestQuitSafety(t *testing.T) {
	failure := errors.New("failed to restore")
	if !canQuit(touchOn, nil, false) {
		t.Fatal("confirmed touch should allow a normal exit")
	}
	if canQuit(touchOff, nil, false) || canQuit(touchUnknown, failure, false) || canQuit(touchOn, failure, false) {
		t.Fatal("off, failed, or unknown touch must require explicit consent")
	}
	if !canQuit(touchUnknown, failure, true) {
		t.Fatal("explicit confirmation should allow exit even if Windows reports an error")
	}
}

func TestQuitQueue(t *testing.T) {
	if got := queueDuringOperation(idExit, 0, idExit); got != 0 {
		t.Fatalf("duplicate Quit queued as %v", got)
	}
	if got := queueDuringOperation(idToggle, 0, idExit); got != idExit {
		t.Fatalf("Quit was lost while toggle was running: %v", got)
	}
	if got := queueDuringOperation(idExit, 0, idRestore); got != idRestore {
		t.Fatalf("separately requested recovery was lost: %v", got)
	}
}
