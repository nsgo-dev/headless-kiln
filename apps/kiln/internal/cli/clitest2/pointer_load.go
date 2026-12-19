package clitest2

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// pointerDiags returns the diagnostics that note KHR_animation_pointer channels Kiln cannot play.
func PointerDiags(ds []diag.Diagnostic) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range ds {
		if d.Code == diag.CodeModelDroppedContent && strings.Contains(d.Message, "KHR_animation_pointer") {
			out = append(out, d)
		}
	}
	return out
}
