package clitest4

import (
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func RunShape(t *testing.T, args ...string) climesh.ShapeResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"shape"}, append(args, "-json")...)...)
	if code != clicore.ExitOK {
		t.Fatalf("shape %v exit=%d stderr=%s stdout=%s", args, code, stderr, stdout)
	}
	var res climesh.ShapeResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	return res
}
