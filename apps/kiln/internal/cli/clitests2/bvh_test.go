package clitests2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestBVHCLI writes the chain's clip as BVH that kiln's own parser reads back, with the report naming what was written.
func TestBVHCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	clitest1.WriteBBoneChainGLB(t, in)
	out := filepath.Join(dir, "chain.bvh")
	code, st, stderr := clitest1.RunCapture(t, "bvh", in, "-o", out, "-fps", "10", "-unit", "cm", "-root-transform-only", "-json")
	var doc cliassemble2.BvhResult
	clitest1.DecodeOne(t, st, &doc)
	if code != clicore.ExitOK || doc.BVHExportReport == nil {
		t.Fatalf("bvh: exit %d %s\n%s", code, doc.Error, stderr)
	}
	if doc.Output != out || doc.Clip != "bend" || doc.Root != "Root" || strings.Join(doc.Joints, ",") != "Root,Bone,Child" || doc.Frames != 11 || doc.EndSites != 1 || doc.Channels != 12 {
		t.Fatalf("report %+v", doc.BVHExportReport)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	b, err := animbvh.ParseBVH(data)
	if err != nil {
		t.Fatalf("ParseBVH: %v\n%s", err, data)
	}
	if len(b.Motion) != 11 || b.Joints[1].Offset != [3]float64{0, 100, 0} {
		t.Errorf("parsed %d frames, Bone offset %v; want 11 and 100 cm up", len(b.Motion), b.Joints[1].Offset)
	}
}

func TestBVHCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	clitest1.WriteBBoneChainGLB(t, in)
	box := filepath.Join(dir, "box.glb")
	clitest1.WriteTestBoxGLB(t, box, "box", 0.5, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{box}, "no skin"},
		{[]string{in, "-clip", "dance"}, `no clip "dance" (clips: bend)`},
		{[]string{in, "-root", "Tail"}, `no skin joint "Tail"`},
		{[]string{in, "-rotate-mode", "XXY"}, "-rotate-mode must be one of"},
		{[]string{in, "-unit", "ft"}, "-unit must be"},
		{[]string{in, "-fps", "0"}, "-fps must be 1 to 240"},
		{[]string{in, "-end", "5"}, "outside clip"},
		{[]string{in, "-o", filepath.Join(dir, "x.glb")}, "must end with .bvh"},
		{[]string{filepath.Join(dir, "chain.obj")}, "must end with .glb or .gltf"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"bvh"}, c.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("bvh %v: exit %d, stderr %q; want usage error containing %q", c.args, code, stderr, c.want)
		}
	}
}
