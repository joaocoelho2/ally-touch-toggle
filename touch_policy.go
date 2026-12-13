package main

import "fmt"

const appName = "Ally Touch Toggle"
const version = "0.4.0-alpha.4"

const (
	idToggle  = 1
	idRestore = 2
	idExit    = 3
	idStartup = 4
)

type touchState int

const (
	touchUnknown touchState = iota
	touchOn
	touchOff
)

func (s touchState) label() string {
	switch s {
	case touchOn:
		return "Touchscreen enabled"
	case touchOff:
		return "Touchscreen disabled"
	default:
		return "Touchscreen state not confirmed"
	}
}

func parseTouchState(out string) (touchState, error) {
	switch out {
	case "ON":
		return touchOn, nil
	case "OFF":
		return touchOff, nil
	default:
		return touchUnknown, fmt.Errorf("unexpected Windows output: %q", out)
	}
}

// While Windows is busy, do not queue disables or startup changes. Always
// queue recovery and prefer restore-and-exit over restore alone.
func nextRecovery(pending, op uintptr) uintptr {
	if op == idExit || (op == idRestore && pending != idExit) {
		return op
	}
	return pending
}

type outcome struct {
	op      uintptr
	state   touchState
	startup bool
	err     error
}

// Quit is an action, not a particular successful device state. Not even a
// failed or timed-out restoration should keep the app open.
func (r outcome) finishesQuit() bool {
	return r.op == idExit
}
