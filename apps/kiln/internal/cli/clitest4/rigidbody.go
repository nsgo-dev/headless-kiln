package clitest4

import (
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func RunRigidbody(t *testing.T, args ...string) cliassemble3.RigidbodyResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"rigidbody", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("rigidbody exited %d: %s %s", code, stderr, stdout)
	}
	var doc cliassemble3.RigidbodyResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	return doc
}
