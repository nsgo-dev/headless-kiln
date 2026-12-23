package clitest3

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
)

// smokesimTiny is a 16-cell domain baked into five 16-pixel frames, fast enough for every test run.
func SmokesimTiny(out string, extra ...string) []string {
	return append([]string{"smokesim", "-o", out, "-resolution", "16", "-domain", "1,2,1", "-frames", "5", "-cols", "3", "-cell-size", "16", "-json"}, extra...)
}

func RunSmokesim(t *testing.T, args []string) clispatial.SmokesimResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc clispatial.SmokesimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}
