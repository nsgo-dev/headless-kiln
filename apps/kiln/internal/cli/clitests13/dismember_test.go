package clitests13

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/dismember"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func runDismember(t *testing.T, wantCode int, args ...string) climatops.DismemberResult {
	t.Helper()
	args = append([]string{"dismember"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc climatops.DismemberResult
	if wantCode != clicore.ExitUsage {
		clitest1.DecodeOne(t, stdout, &doc)
	}
	if code != wantCode {
		t.Fatalf("kiln %s: exit %d, want %d %+v\n%s", strings.Join(args, " "), code, wantCode, doc, stderr)
	}
	return doc
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestDismemberGoblin sculpts the goblin example, whose sculpt places a humanoid skeleton, and cuts it at the standard humanoid set through kiln itself, twice: the rig's mapping finds the neck, arms and legs, every cut is capped and has its bones, physics and standalone piece, the manifest beside the output equals the report and the one in the output's extras, the caps load hidden-by-default from the output, each standalone piece loads re-rooted at its cut joint, and the second run writes the same bytes, preview included.
func TestDismemberGoblin(t *testing.T) {
	if testing.Short() {
		t.Skip("sculpts the goblin")
	}
	dir := t.TempDir()
	glb := filepath.Join(dir, "goblin.glb")
	if code, st, stderr := clitest1.RunCapture(t, "sculpt", filepath.Join("..", "..", "examples", "goblin", "goblin_body.sculpt.yaml"), "-resolution", "64", "-target-tris", "6000", "-color-texture", "off", "-ao-map", "off", "-orm-map", "off", "-normal-map", "off", "-o", glb, "-json"); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s\n%s", code, st, stderr)
	}
	var docs [2]climatops.DismemberResult
	for i := range docs {
		run := filepath.Join(dir, string(rune('a'+i)))
		docs[i] = runDismember(t, clicore.ExitOK, glb, "-cuts", "auto", "-o", filepath.Join(run, "goblin.glb"), "-pieces", filepath.Join(run, "pieces"), "-preview", filepath.Join(run, "preview.png"), "-size", "64x36", "-device", "cpu", "-json")
	}
	doc := docs[0]
	var joints []string
	for _, c := range doc.Cuts {
		joints = append(joints, c.Joint)
		if c.Triangles == 0 || c.Loops == 0 || c.CapTriangles == 0 || c.Bones[0] != c.Joint || c.File != "pieces/"+c.Joint+".glb" {
			t.Errorf("cut %+v", c)
		}
		if c.Physics == nil || c.Physics.MassShare <= 0 || c.Physics.MassShare >= 0.5 || c.Physics.Bodies[0].Bone != c.Joint {
			t.Errorf("%s physics %+v", c.Joint, c.Physics)
		}
	}
	if want := []string{"neck", "upperArm.L", "forearm.L", "upperArm.R", "forearm.R", "thigh.L", "shin.L", "thigh.R", "shin.R"}; !slices.Equal(joints, want) {
		t.Fatalf("auto cut at %v, want %v", joints, want)
	}
	if doc.Cuts[2].Parent != "upperArm.L" || doc.Cuts[0].Parent != "" {
		t.Errorf("parents %q, %q", doc.Cuts[2].Parent, doc.Cuts[0].Parent)
	}
	for _, d := range doc.Diagnostics {
		if d.Severity == diag.Error {
			t.Errorf("diagnostic %+v", d)
		}
	}
	if doc.Device != "cpu" || doc.Preview == "" {
		t.Errorf("preview %q on %q", doc.Preview, doc.Device)
	}

	var m dismember.Manifest
	if err := json.Unmarshal(readFile(t, doc.Manifest), &m); err != nil || !reflect.DeepEqual(m.Cuts, doc.Cuts) || m.CapMaterial != dismember.DefaultCapMaterial {
		t.Fatalf("manifest %+v, %v", m, err)
	}
	gdoc, _, err := scenelod.GlbParts(readFile(t, doc.File))
	if err != nil {
		t.Fatal(err)
	}
	var extras map[string]json.RawMessage
	_ = json.Unmarshal(gdoc["extras"], &extras)
	var inGLB dismember.Manifest
	if err := json.Unmarshal(extras[dismember.ExtrasKey], &inGLB); err != nil || !reflect.DeepEqual(inGLB, m) {
		t.Errorf("the output's extras hold %+v, %v", inGLB, err)
	}

	// The output loads with every piece and cap on its own skinned node.
	out, ds, err := climesh.LoadMeshInput(doc.File)
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load output: %v %+v", err, ds)
	}
	nodes := map[string]bool{}
	for _, d := range out.Built.Drawables {
		if d.Skin != nil && len(d.Parts) > 0 {
			nodes[d.Node.Name] = true
		}
	}
	for _, c := range doc.Cuts {
		for _, n := range []string{c.Piece, c.Stump, c.Cap} {
			if !nodes[n] {
				t.Errorf("the output has no skinned node %s", n)
			}
		}
	}

	for _, c := range doc.Cuts {
		piece, ds, err := climesh.LoadMeshInput(filepath.Join(filepath.Dir(doc.Manifest), c.File))
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load %s: %v %+v", c.File, err, ds)
		}
		var skinned int
		for _, d := range piece.Built.Drawables {
			if d.Skin == nil {
				continue
			}
			skinned++
			var names []string
			for _, j := range d.Skin.Joints {
				names = append(names, j.Name)
			}
			if !slices.Equal(names, c.Bones) {
				t.Errorf("%s: joints %v, want %v", c.Joint, names, c.Bones)
			}
			if p := d.Skin.Joints[0].WorldTransform().Pos; p.Len() > 1e-4 {
				t.Errorf("%s: the root joint is at %v", c.Joint, p)
			}
		}
		if skinned != 1 {
			t.Errorf("%s: %d skinned drawables", c.Joint, skinned)
		}
	}

	for _, rel := range []string{"goblin.glb", "goblin.dismember.json", "preview.png", "pieces/neck.glb", "pieces/shin.R.glb"} {
		if !bytes.Equal(readFile(t, filepath.Join(dir, "a", rel)), readFile(t, filepath.Join(dir, "b", rel))) {
			t.Errorf("%s differs between runs", rel)
		}
	}
}

// TestDismemberCLIErrors refuses bad flags with usage errors and an unknown joint as a failed run that still writes one JSON document.
func TestDismemberCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	clitest4.WriteSkinnedHalfBoxGLBWith(t, in, "hand.L", "hand.R", [4]uint16{0}, math3d.Vec4{X: 1})
	for _, args := range [][]string{
		{in},
		{in, "-cuts", "hand.L", "-o", filepath.Join(dir, "x.obj")},
		{in, "-cuts", "hand.L", "-manifest", filepath.Join(dir, "x.yaml")},
		{in, "-cuts", "hand.L", "-dome", "2"},
		{in, "-cuts", "hand.L", "-mass", "0"},
		{in, "-cuts", "hand.L", "-cap-color", "salmon"},
		{in, "-cuts", "hand.L", "-cap-material", " "},
		{in, "-cuts", "hand.L", "-focus", "hand.L"},
		{in, "-cuts", "hand.L", "-size", "64x36"},
		{in, "-cuts", "hand.L", "-preview", filepath.Join(dir, "p.jpg")},
		{in, "-cuts", "hand.L", "-preview", filepath.Join(dir, "p.png"), "-spread", "3"},
		{in, "-cuts", "hand.L", "-device", "tpu"},
		{in, in, "-cuts", "hand.L"},
	} {
		runDismember(t, clicore.ExitUsage, args...)
	}
	doc := runDismember(t, clicore.ExitFailed, in, "-cuts", "wing", "-o", filepath.Join(dir, "out.glb"), "-json")
	if !strings.Contains(doc.Error, "wing") || doc.File != "" {
		t.Errorf("unknown joint: %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.glb")); !os.IsNotExist(err) {
		t.Errorf("a failed run wrote the output: %v", err)
	}
}
