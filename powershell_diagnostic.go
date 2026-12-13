package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const psErrorPrefix = "ATT_ERROR: "

func psDiagnostic(stderr string, err error) error {
	// Omit the huge CLIXML progress stream printed by Windows PowerShell.
	// The wrapper emits one plain UTF-8 line for normal runtime failures.
	stderr = strings.TrimPrefix(strings.TrimSpace(stderr), "\ufeff")
	for _, line := range strings.Split(stderr, "\n") {
		if detail, ok := strings.CutPrefix(strings.TrimSpace(line), psErrorPrefix); ok {
			if clean := shortDiagnostic(detail); clean != "" {
				return errors.New(clean)
			}
		}
	}
	if at := strings.Index(stderr, "<Objs"); at >= 0 {
		d := xml.NewDecoder(strings.NewReader(stderr[at:]))
		for {
			t, decodeErr := d.Token()
			if decodeErr != nil {
				break
			}
			s, ok := t.(xml.StartElement)
			if !ok || s.Name.Local != "S" {
				continue
			}
			for _, a := range s.Attr {
				if a.Name.Local == "S" && a.Value == "Error" {
					var detail string
					if d.DecodeElement(&detail, &s) == nil {
						detail = strings.NewReplacer("_x000D_", " ", "_x000A_", " ", "_x0009_", " ").Replace(detail)
						if clean := shortDiagnostic(detail); clean != "" {
							return errors.New(clean)
						}
					}
					break
				}
			}
		}
	} else if !strings.Contains(stderr, "CLIXML") {
		if clean := shortDiagnostic(stderr); clean != "" {
			return errors.New(clean)
		}
	}
	return fmt.Errorf("Windows PowerShell did not complete (%v). No readable error was returned.", err)
}

func shortDiagnostic(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 360 {
		s = string(r[:360]) + "…"
	}
	return s
}
