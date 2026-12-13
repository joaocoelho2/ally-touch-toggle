package main

import "fmt"

const appName = "Ally Touch Toggle"
const version = "0.4.0-alpha.3"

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

// Repeated Quit presses during the same restoration must not launch another
// attempt or another confirmation dialog.
func queueDuringOperation(active, pending, requested uintptr) uintptr {
	if active == idExit && requested == idExit {
		return pending
	}
	return nextRecovery(pending, requested)
}

func canQuit(state touchState, restoreErr error, explicitlyConfirmed bool) bool {
	return (state == touchOn && restoreErr == nil) || explicitlyConfirmed
}
