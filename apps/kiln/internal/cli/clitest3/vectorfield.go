package clitest3

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
)

func RunVectorfield(t *testing.T, args ...string) clispatial.VectorfieldResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"vectorfield"}, append(args, "-json")...), nil, &stdout, &stderr); code != 0 {
		t.Fatalf("vectorfield %v exited %d: %s%s", args, code, stdout.String(), stderr.String())
	}
	var res clispatial.VectorfieldResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode result: %v\n%s", err, stdout.String())
	}
	return res
}
