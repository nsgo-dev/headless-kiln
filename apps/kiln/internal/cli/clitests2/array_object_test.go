package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func runArrayObjectCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"array"}, args...), nil, &stdout, &stderr)
	return code, stdout.String() + stderr.String()
}

func TestArrayCLIObjectOffsetAndJitter(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	clitest2.WriteTransformedTestGLB(t, in, "box", clitest1.MakeCLIUnitBox(), math3d.TransformIdentity())

	// Neutral values of the new flags leave the output byte-identical to the defaults.
	plain := filepath.Join(dir, "plain.glb")
	neutral := filepath.Join(dir, "neutral.glb")
	common := []string{in, "-count", "4", "-rot-step", "0,20,0", "-scale-step", "1.1,1,0.9"}
	if code, out := runArrayObjectCLI(t, append(common, "-o", plain)...); code != clicore.ExitOK {
		t.Fatalf("plain exit=%d: %s", code, out)
	}
	if code, out := runArrayObjectCLI(t, append(common, "-offset-mode", "independent", "-rot-jitter", "0,0,0", "-scale-jitter", "0", "-seed", "99", "-o", neutral)...); code != clicore.ExitOK {
		t.Fatalf("neutral exit=%d: %s", code, out)
	}
	a, _ := os.ReadFile(plain)
	b, _ := os.ReadFile(neutral)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatalf("neutral -offset-mode/-rot-jitter/-scale-jitter changed the output (%d vs %d bytes)", len(a), len(b))
	}

	// Twelve 30-degree object-offset steps of 1 m curl the copies around a circle of radius 1/(2 sin 15deg) instead of a 12 m line.
	ring := filepath.Join(dir, "ring.glb")
	code, out := runArrayObjectCLI(t, in, "-count", "12", "-offset", "1,0,0", "-rot-step", "0,30,0", "-offset-mode", "object", "-o", ring, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("object exit=%d: %s", code, out)
	}
	var doc cliassetgraph.ArrayResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out)
	}
	diameter := 1 / math.Sin(15*math.Pi/180)
	if doc.Copies != 12 || doc.Bounds == nil || doc.Bounds.Size[0] > diameter+1.5 || doc.Bounds.Size[0] < diameter-0.5 {
		t.Fatalf("object offset ring bounds %+v, want width near %.3f", doc.Bounds, diameter)
	}

	jit1 := filepath.Join(dir, "jit1.glb")
	jit2 := filepath.Join(dir, "jit2.glb")
	for _, p := range []string{jit1, jit2} {
		if code, out := runArrayObjectCLI(t, in, "-mode", "radial", "-count", "6", "-radius", "3", "-rot-jitter", "0,45,0", "-scale-jitter", "0.2", "-jitter", "0.1", "-seed", "5", "-o", p); code != clicore.ExitOK {
			t.Fatalf("jitter exit=%d: %s", code, out)
		}
	}
	j1, _ := os.ReadFile(jit1)
	j2, _ := os.ReadFile(jit2)
	if !bytes.Equal(j1, j2) {
		t.Fatal("same -seed produced different jittered output")
	}

	for _, bad := range [][]string{
		{"-mode", "radial", "-offset-mode", "object"},
		{"-offset-mode", "curl"},
		{"-rot-jitter", "0,-5,0"},
		{"-scale-jitter", "1"},
	} {
		if code, out := runArrayObjectCLI(t, append([]string{in, "-o", filepath.Join(dir, "bad.glb")}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit=%d, want usage error: %s", bad, code, out)
		}
	}
}
