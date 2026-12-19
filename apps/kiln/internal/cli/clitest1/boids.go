package clitest1

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func RunBoids(t *testing.T, want int, args ...string) (cliuv.BoidsResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run(append([]string{"boids"}, args...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("boids %v exited %d, want %d: stderr=%s stdout=%s", args, code, want, errBuf.String(), out.String())
	}
	var doc cliuv.BoidsResult
	if want != clicore.ExitUsage {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
	}
	return doc, errBuf.String()
}
