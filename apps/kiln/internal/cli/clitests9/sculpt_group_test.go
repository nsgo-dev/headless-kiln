package clitests9

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestSculptGroupsDeterministic checks that kiln sculpt turns a sculpt with blend groups into one watertight skinned mesh without warnings, and that two runs write the same .glb bytes.
func TestSculptGroupsDeterministic(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "finned.sculpt.yaml")
	clitest2.WriteFile(t, in, clitest3.GroupedSculpt)
	var outs [][]byte
	for run := range 2 {
		out := filepath.Join(dir, []string{"a.glb", "b.glb"}[run])
		code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
		}
		var sr clicore.SculptResult
		clitest1.DecodeOne(t, st, &sr)
		if topo, ok := sr.Topology["finned"]; !ok || !topo.Watertight {
			t.Fatalf("topology = %+v, want a watertight mesh", sr.Topology)
		}
		for _, d := range sr.Diagnostics {
			if d.Severity != diag.Info {
				t.Errorf("unexpected %s", d.String())
			}
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, b)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs of the same grouped sculpt wrote different .glb bytes")
	}
}
