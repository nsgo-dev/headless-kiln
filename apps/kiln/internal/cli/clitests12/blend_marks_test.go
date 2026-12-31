package clitests12

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestBlendEdgeMarksReachSubdiv converts a Blender 5.2 file whose meshes carry creases, bevel weights, sharp edges and UV seams: convert writes the marks as the GLB's edge marks sidecar and the seams as an edges file kiln uv reads, and kiln subdiv, given the GLB or the .blend itself, keeps the creased cube's top flat, its bounds those of Blender's Subdivision Surface modifier at two levels.
func TestBlendEdgeMarksReachSubdiv(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("..", "formats", "blend", "testdata")
	data, err := os.ReadFile(filepath.Join(src, "attrs", "attrs_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "attrs.blend")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Subdivided map[string]struct{ Lo, Hi [3]float64 } `json:"subdivided"`
	}
	data, err = os.ReadFile(filepath.Join(src, "attrs", "attrs_b52.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "attrs.glb")
	code, st, stderr := clitest1.RunCapture(t, "convert", in, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if len(res.Sidecars) != 2 || res.Sidecars[0] != out+edgemarks.Suffix || res.Sidecars[1] != out+".seams.json" {
		t.Fatalf("convert: sidecars %v", res.Sidecars)
	}
	marks, err := edgemarks.Read(out + edgemarks.Suffix)
	if err != nil || len(marks.Edges) != 10 {
		t.Fatalf("edge marks %v: %v", marks, err)
	}
	seams, err := os.ReadFile(out + ".seams.json")
	if err != nil {
		t.Fatal(err)
	}
	if edges, err := sceneuvlscm.ParseUVSeamEdges(seams); err != nil || len(edges) != 2 || !edges[0].ByPos {
		t.Errorf("seams file %s: %v, %v", seams, edges, err)
	}

	// Blender was asked for the second level itself, not for the limit surface.
	want := golden.Subdivided["Creased"]
	for _, input := range []string{out, in} {
		sub := filepath.Join(dir, filepath.Base(input)+"-subdiv.glb")
		code, st, stderr = clitest1.RunCapture(t, "subdiv", input, "-scheme", "catmull", "-levels", "2", "-limit=false", "-crease-angle", "180", "-o", sub)
		if code != clicore.ExitOK {
			t.Fatalf("subdiv %s: exit %d\n%s\n%s", input, code, st, stderr)
		}
		glb, err := os.ReadFile(sub)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		lo := math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}
		hi := lo.Scale(-1)
		for _, n := range doc.Nodes {
			if n.Name != "Creased" || n.Mesh < 0 {
				continue
			}
			for _, p := range doc.Meshes[n.Mesh].Primitives {
				for _, pos := range p.Positions {
					q := n.WorldMatrix.TransformPoint(pos)
					lo, hi = lo.Min(q), hi.Max(q)
				}
			}
		}
		for k, g := range [3][2]float32{{lo.X, hi.X}, {lo.Y, hi.Y}, {lo.Z, hi.Z}} {
			if math.Abs(float64(g[0])-want.Lo[k]) > 1e-4 || math.Abs(float64(g[1])-want.Hi[k]) > 1e-4 {
				t.Errorf("subdiv %s: the creased cube spans %v..%v, Blender's %v..%v", filepath.Base(input), lo, hi, want.Lo, want.Hi)
				break
			}
		}
		if _, err := os.Stat(sub + edgemarks.Suffix); err != nil {
			t.Errorf("subdiv %s: no edge marks beside the output: %v", filepath.Base(input), err)
		}
	}
}
