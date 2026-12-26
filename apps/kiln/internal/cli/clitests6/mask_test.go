package clitests6

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestMaskCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rig.glb")
	// Two triangles: the first weighted to Root, the second to Spine.
	glb := clitest2.BuildRigCheckTestGLB(t,
		[][4]uint16{{0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}},
		[][4]float32{{1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}},
		[]string{"Root", "Spine"},
	)
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"armature", []string{"-joints", "Root"}},
		{"vertex group inverted", []string{"-vgroup", "joint:Spine", "-invert"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			code, doc, stderr := clitest4.RunMask(t, append([]string{in, "-o", out, "-json"}, tc.args...)...)
			if code != clicore.ExitOK || !doc.OK {
				t.Fatalf("exit %d: %+v %s", code, doc, stderr)
			}
			if doc.TrianglesBefore != 2 || doc.TrianglesAfter != 1 || doc.VerticesAfter != 3 {
				t.Fatalf("report %+v", doc)
			}
			// The kept half reads back, still skinned, and masks to nothing on the other joint.
			code, again, _ := clitest4.RunMask(t, out, "-joints", "Spine", "-o", filepath.Join(dir, "again.glb"), "-json")
			if code == clicore.ExitOK || again.OK || again.TrianglesBefore != 1 || again.TrianglesAfter != 0 {
				t.Fatalf("remasking: exit %d %+v", code, again)
			}
		})
	}

	for _, args := range [][]string{
		{in},
		{in, "-vgroup", "joint:Root", "-joints", "Root"},
		{in, "-vgroup", "joint:Root", "-children"},
		{in, "-joints", "Root", "-threshold", "1"},
		{in, "-joints", "Root", "-o", filepath.Join(dir, "x.obj")},
	} {
		if code, _, _ := clitest4.RunMask(t, args...); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}

	code, doc, _ := clitest4.RunMask(t, in, "-joints", "Tail", "-json")
	if code == clicore.ExitOK || doc.OK || doc.Error == "" {
		t.Fatalf("unknown bone: exit %d %+v", code, doc)
	}
}
