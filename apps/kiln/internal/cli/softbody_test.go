package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

// writeSoftBodyTestCube writes a unit cube resting on y = 0 with each face's four vertices unshared.
func writeSoftBodyTestCube(t *testing.T, path string) {
	t.Helper()
	var positions, normals []math3d.Vec3
	var indices []uint32
	for axis := range 3 {
		for _, sign := range []float32{-1, 1} {
			u, v := (axis+1)%3, (axis+2)%3
			if sign < 0 {
				u, v = v, u
			}
			base := uint32(len(positions))
			for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				var p [3]float32
				p[axis], p[u], p[v] = sign*0.5, c[0]*0.5, c[1]*0.5
				positions = append(positions, math3d.Vec3{X: p[0], Y: p[1] + 0.5, Z: p[2]})
				var n [3]float32
				n[axis] = sign
				normals = append(normals, math3d.Vec3{X: n[0], Y: n[1], Z: n[2]})
			}
			indices = append(indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jelly")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jelly": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jelly",
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.3, W: 1}, Roughness: 0.4},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runSoftBody(t *testing.T, args ...string) (int, softBodyResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"softbody"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc softBodyResult
	if code == ExitOK {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, stdout.String())
		}
	}
	return code, doc, stderr.String() + stdout.String()
}

func TestSoftBodyCLIDropMorph(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "jelly.glb")
	out := filepath.Join(dir, "jelly_soft.glb")
	writeSoftBodyTestCube(t, in)

	code, doc, msg := runSoftBody(t, in, "-drop", "0.8", "-frames", "12", "-pull", "0.7", "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("softbody exit %d: %s", code, msg)
	}
	if !doc.OK || doc.Format != "morph" || doc.Stats == nil || doc.Stats.MorphTargets != 12 || doc.Stats.Frames != 12 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Stats.GroundY == nil || doc.Stats.BoundsMin[1] < *doc.Stats.GroundY || doc.Stats.BoundsMax[1] > 1.8+1e-6 {
		t.Fatalf("drop left the ground-to-drop-height range: %+v", doc.Stats)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Meshes[0].Primitives[0].Targets) != 12 || len(loaded.Animations) != 1 {
		t.Fatalf("want 12 morph targets and one weights clip, got %d targets and %d clips", len(loaded.Meshes[0].Primitives[0].Targets), len(loaded.Animations))
	}
}

func TestSoftBodyCLIFollowsClipIntoVAT(t *testing.T) {
	dir := t.TempDir()
	rig := writeTestRiggedGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "vat")

	code, doc, msg := runSoftBody(t, rig, "-goal", "1", "-fps", "10", "-ground", "none", "-format", "vat", "-out-dir", outDir, "-json")
	if code != ExitOK {
		t.Fatalf("softbody exit %d: %s", code, msg)
	}
	s := doc.Stats
	if s.Clip != "walk" || s.Frames != 11 || s.MaxGoalDeviation != 0 || s.PinnedParticles != s.Particles || s.GroundY != nil {
		t.Fatalf("goal 1 should replay the clip exactly: %+v", s)
	}
	if doc.VAT == nil || doc.VAT.Frames != 11 || doc.VAT.VertexCount != 4 {
		t.Fatalf("unexpected VAT metadata: %+v", doc.VAT)
	}
	for _, f := range []string{doc.PosTexture, doc.NormTexture, doc.MetadataFile, doc.File} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("missing bundle file: %v", err)
		}
	}
}

func TestSoftBodyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "jelly.glb")
	writeSoftBodyTestCube(t, in)
	out := filepath.Join(dir, "o.glb")
	for _, args := range [][]string{
		{},
		{in},
		{in, "-o", filepath.Join(dir, "o.obj")},
		{in, "-o", out, "-format", "fbx"},
		{in, "-o", out, "-ground", "lava"},
		{in, "-o", out, "-impulse", "1,2"},
		{in, "-o", out, "-goal", "0.5", "-goal-gradient", "y"},
		{in, "-o", out, "-goal-vcolor", "r", "-goal-gradient", "y"},
	} {
		if code, _, msg := runSoftBody(t, args...); code != ExitUsage {
			t.Errorf("softbody %v: exit %d, want usage error: %s", args, code, msg)
		}
	}
	if code, _, _ := runSoftBody(t, in, "-o", out, "-goal", "1.5"); code == ExitOK {
		t.Error("-goal 1.5 should fail")
	}
}
