package clitest4

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func ImstRun(t *testing.T, args ...string) clispatial.ClipResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"clip", "import-settings"}, append(args, "-json")...)...)
	var r clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitOK || r.Import == nil {
		t.Fatalf("clip import-settings %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}
