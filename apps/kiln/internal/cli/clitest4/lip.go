package clitest4

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func WriteVRMTestHeadGLB(t *testing.T, path string) {
	t.Helper()
	clitest2.WriteShapeTestHeadGLB(t, path, []string{"aa", "ih", "ou", "ee", "oh", "blink"})
}
