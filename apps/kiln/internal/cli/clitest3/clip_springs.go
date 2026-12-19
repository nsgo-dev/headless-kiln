package clitest3

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// clipOn runs kiln clip with args on rig, writing it in place, and returns the exit code and report.
func ClipOn(t *testing.T, rig string, args ...string) (int, clispatial.ClipResult) {
	t.Helper()
	code, st, _ := clitest1.RunCapture(t, append(append([]string{"clip"}, args...), "-o", rig, "-json", rig)...)
	var r clispatial.ClipResult
	clitest1.DecodeOne(t, st, &r)
	return code, r
}
