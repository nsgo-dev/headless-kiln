package clitest4

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func RunMask(t *testing.T, args ...string) (int, clitest2.MaskDoc, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"mask"}, args...), nil, &stdout, &stderr)
	var doc clitest2.MaskDoc
	if code != clicore.ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc, stderr.String()
}
