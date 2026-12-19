package clispatial

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// clipDepenetrate is the clip operation that moves limbs out of the body.
const ClipDepenetrate = "depenetrate"

func init() {
	ClipFlags[ClipDepenetrate] = []string{"clips", "map", "margin", "blend"}
}

// frameRanges writes 1-based inclusive frame ranges as 3-7,12.
func FrameRanges(rs [][2]int) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = fmt.Sprint(r[0])
		if r[1] != r[0] {
			parts[i] += fmt.Sprintf("-%d", r[1])
		}
	}
	return strings.Join(parts, ",")
}

// penetrationDiagnostic is the anim-penetration warning for hit h in clip of the rig at path.
func PenetrationDiagnostic(path, clip string, h animconstraints.PenetrationHit, margin float64, fix string) diag.Diagnostic {
	how := fmt.Sprintf("%s m into", Num(-h.Clearance))
	if h.Clearance >= 0 {
		how = fmt.Sprintf("within %s m of", Num(h.Clearance))
	}
	frames := 0
	for _, r := range h.Frames {
		frames += r[1] - r[0] + 1
	}
	return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeAnimPenetration, Stage: diag.StageSweep, File: path, Object: h.Limb, Frames: h.Frames,
		Message: fmt.Sprintf("clip %q: %s comes within the %s m margin of %s in %d frames (%s), %s it at frame %d", clip, h.Limb, Num(margin), h.Body, frames, FrameRanges(h.Frames), how, h.Deepest),
		Fix:     fix}
}
