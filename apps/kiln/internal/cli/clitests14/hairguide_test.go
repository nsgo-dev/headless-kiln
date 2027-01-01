package clitests14

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairguide"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// longHair writes autorig's humanoid with eleven locks of hair of their own down its back to dir.
func longHair(t *testing.T, dir string) string {
	t.Helper()
	body, err := os.ReadFile(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	n := 0
	for _, l := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(l, "v ") {
			n++
		}
		b.WriteString(l + "\n")
	}
	for i := range 11 {
		a := (130 + 10*float64(i)) * math.Pi / 180
		s, c := math.Sin(a), math.Cos(a)
		path := [][3]float64{{0.055 * s, 1.745, 0.01 + 0.05*c}, {0.085 * s, 1.7, 0.01 + 0.09*c}, {0.1 * s, 1.64, 0.1 * c}, {0.11 * s, 1.58, -0.02 + 0.1*c}}
		for y := 1.53; y > 1.14; y -= 0.05 {
			path = append(path, [3]float64{0.12 * s, y, -0.06 + 0.085*c})
		}
		for _, p := range path {
			for _, o := range [][2]float64{{-0.016, -0.005}, {0.016, -0.005}, {0.016, 0.005}, {-0.016, 0.005}} {
				fmt.Fprintf(&b, "v %.5f %.5f %.5f\n", p[0]+o[0]*c+o[1]*s, p[1], p[2]-o[0]*s+o[1]*c)
			}
		}
		for k := range len(path) - 1 {
			for q := range 4 {
				at, r := n+4*k+1, (q+1)%4
				fmt.Fprintf(&b, "f %d %d %d\nf %d %d %d\n", at+q, at+4+r, at+r, at+q, at+4+q, at+4+r)
			}
		}
		end := n + 4*len(path)
		fmt.Fprintf(&b, "f %d %d %d\nf %d %d %d\nf %d %d %d\nf %d %d %d\n", n+1, n+2, n+3, n+1, n+3, n+4, end-3, end-1, end-2, end-3, end, end-1)
		n = end
	}
	return clitest1.WriteTestFile(t, filepath.Join(dir, "longhair.obj"), b.String())
}

// TestLongHair rigs a figure with long loose hair with no flag and runs it: the hair gets chains by itself, and in the run it swings, keeps its length, stays out of the body and closes the loop, to the same bytes every time. -chains none leaves it on the head, and clip springs on that rig gives it the chains and swings it in the clip it has.
func TestLongHair(t *testing.T) {
	dir := t.TempDir()
	model := longHair(t, dir)
	rig, rr := clitest4.RigModel(t, dir, model)
	moved := 0
	for _, c := range rr.Chains {
		if c.Kind != "hair" || len(c.Joints) < 3 || !strings.HasPrefix(c.Joints[0], "Hair") {
			t.Errorf("chain %+v", c)
		}
	}
	for _, b := range rr.Bones {
		if strings.HasPrefix(b.Name, "Hair") {
			moved += b.Vertices
		}
	}
	if len(rr.Chains) < 2 || len(rr.Chains) > 7 || len(rr.SpringBones) == 0 || moved == 0 {
		t.Fatalf("rig gave the hair %d chains that move %d vertices, springs %s", len(rr.Chains), moved, rr.SpringBones)
	}
	for _, d := range rr.Diagnostics {
		if d.Code == "skin-weight-bleed" {
			t.Errorf("the hair's weights bleed: %s", d.Message)
		}
	}
	// The skeleton is the bald figure's, as if the hair were not there.
	_, bald := clitest4.RigModel(t, dir, clitest2.RigHuman)
	for i, b := range bald.Bones {
		if h := rr.Bones[i]; h.Name != b.Name || h.Head != b.Head {
			t.Errorf("under the hair %s is at %v, without it %s at %v", h.Name, h.Head, b.Name, b.Head)
		}
	}
	good := func(name string, h *hairguide.Report) {
		t.Helper()
		if h == nil || h.Inside > 1e-3 || h.Stretch > 0.01 || h.Seam > h.Step || h.Step <= 0 {
			t.Errorf("%s: hair %+v", name, h)
		}
	}
	code, r := clitest3.ClipOn(t, rig, "run")
	if code != clicore.ExitOK || r.Springs == nil || !r.Springs.Loop || r.Springs.Swing < 5 {
		t.Fatalf("clip run: exit %d %s, springs %+v", code, r.Error, r.Springs)
	}
	good("run", r.Springs.Hair)
	if !slices.Contains(clitest1.KeyedNodes(t, clitest1.LoadDoc(t, rig), "run"), rr.Chains[0].Joints[1]) {
		t.Error("the run keys no hair")
	}
	again := filepath.Join(dir, "again.glb")
	if code, _, _ := clitest1.RunCapture(t, "clip", "run", model, "-o", again); code == clicore.ExitOK {
		t.Error("clip took an .obj")
	}
	if code, out, _ := clitest1.RunCapture(t, "rig", model, "-o", again); code != clicore.ExitOK || !strings.Contains(out, "hair chains") {
		t.Errorf("rig: exit %d, %s", code, out)
	}
	if code, _ := clitest3.ClipOn(t, again, "run"); code != clicore.ExitOK {
		t.Fatalf("clip run again: exit %d", code)
	}
	a, _ := os.ReadFile(rig)
	b, _ := os.ReadFile(again)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Error("the same hair makes other bytes the second time")
	}

	sub := filepath.Join(dir, "still")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	still, sr := clitest4.RigModel(t, sub, model, "-chains", "none")
	if len(sr.Chains) != 0 {
		t.Errorf("-chains none gives chains %+v", sr.Chains)
	}
	if code, r = clitest3.ClipOn(t, still, "run"); code != clicore.ExitOK || r.Springs != nil {
		t.Fatalf("clip run without chains: exit %d, springs %+v", code, r.Springs)
	}
	code, r = clitest3.ClipOn(t, still, "springs")
	if code != clicore.ExitOK || r.Hair == nil || len(r.Hair.Chains) != len(rr.Chains) || len(r.Clips) != 1 || r.Clips[0].Clip != "run" || r.Clips[0].Springs == nil {
		t.Fatalf("clip springs: exit %d %s, %+v", code, r.Error, r)
	}
	good("springs", r.Clips[0].Springs.Hair)
	code, r = clitest3.ClipOn(t, still, "springs")
	if code != clicore.ExitOK || r.Hair != nil || len(r.Clips) != 1 {
		t.Errorf("clip springs a second time: exit %d %s, %+v", code, r.Error, r)
	}
	if code, _, _ := clitest1.RunCapture(t, "clip", "springs", "-name", "x", still); code != clicore.ExitUsage {
		t.Errorf("clip springs -name without -clip: exit %d, want usage", code)
	}
}
