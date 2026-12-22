package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestSimBonesCLIClothSim converts a clothsim morph bake to bones: the joint count and influence cap hold, the fit stays within a few percent of the cloth's size, and a rerun writes the same bytes.
func TestSimBonesCLIClothSim(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "flag.glb")
	baked := filepath.Join(dir, "flag-cloth.glb")
	clitest1.WriteClothSheetTestGLB(t, in, false)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", in, "-animate", "-pin", "left", "-wind", "2,0,0", "-frames", "12", "-fps", "24", "-warmup", "6", "-seed", "3", "-o", baked}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("clothsim exit %d: %s", code, stderr.String())
	}

	run := func(out string) clirestored.SimbonesResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"simbones", baked, "-bones", "6", "-influences", "3", "-fps", "24", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("simbones exit %d: %s %s", code, stderr.String(), stdout.String())
		}
		var res clirestored.SimbonesResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("decode: %v\n%s", err, stdout.String())
		}
		return res
	}
	a := run(filepath.Join(dir, "a.glb"))
	if !a.OK || a.Bones != 6 || a.Influences != 3 || len(a.BoneVertices) != 6 || a.Frames < 12 {
		t.Fatalf("report %+v", a.SimBonesReport)
	}
	t.Logf("clothsim, 6 bones: rms %g max %g of diagonal %g, %d frames, %.2f influences", a.RMSError, a.MaxError, a.Diagonal, a.Frames, a.MeanInfluence)
	if a.MeanInfluence > 3 || a.RMSError > 0.02*a.Diagonal || a.MaxError > 0.08*a.Diagonal {
		t.Fatalf("fit: rms %g max %g mean influence %g, diagonal %g", a.RMSError, a.MaxError, a.MeanInfluence, a.Diagonal)
	}
	run(filepath.Join(dir, "b.glb"))
	x, _ := os.ReadFile(filepath.Join(dir, "a.glb"))
	y, _ := os.ReadFile(filepath.Join(dir, "b.glb"))
	if len(x) == 0 || !bytes.Equal(x, y) {
		t.Fatal("reruns differ")
	}

	var errOut bytes.Buffer
	if code := cliassetgraph.Run([]string{"simbones", baked, "-iterations", "0", "-o", filepath.Join(dir, "c.glb")}, strings.NewReader(""), &stdout, &errOut); code == clicore.ExitOK {
		t.Fatal("-iterations 0 accepted")
	}
}
