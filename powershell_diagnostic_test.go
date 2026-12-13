package main

import (
	"errors"
	"strings"
	"testing"
)

func TestPowerShellDiagnostic(t *testing.T) {
	exit := errors.New("exit status 1")
	tests := map[string]string{
		"ATT_ERROR: Expected exactly one present HID touchscreen; found 0.\r\n":                                          "Expected exactly one present HID touchscreen; found 0.",
		"#< CLIXML\r\n<Objs><Obj S=\"progress\"><S>noise</S></Obj><S S=\"Error\">Device denied_x000D__x000A_</S></Objs>": "Device denied",
		"Access is denied.\n": "Access is denied.",
		"#< CLIXML\r\n<Objs><Obj S=\"progress\"><S>noise</S></Obj></Objs>": "Windows PowerShell did not complete (exit status 1). No readable error was returned.",
	}
	for stderr, want := range tests {
		if got := psDiagnostic(stderr, exit).Error(); got != want {
			t.Errorf("diagnostic = %q; want %q", got, want)
		}
	}
	if got := []rune(shortDiagnostic(strings.Repeat("ü", 361))); len(got) != 361 || got[360] != '…' {
		t.Errorf("rune-safe diagnostic should truncate to 360 characters and an ellipsis")
	}
}
