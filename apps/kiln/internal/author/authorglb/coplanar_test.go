package authorglb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// coplanarQuad is a square of side s centred on the Z axis at z, wound to face +Z, or -Z when back is set.
func coplanarQuad(s, z float32, back bool) render3d.Mesh {
	h := s / 2
	n := math3d.Vec3{Z: 1}
	idx := []uint32{0, 1, 2, 0, 2, 3}
	if back {
		n, idx = math3d.Vec3{Z: -1}, []uint32{0, 2, 1, 0, 3, 2}
	}
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: -h, Y: -h, Z: z}, {X: h, Y: -h, Z: z}, {X: h, Y: h, Z: z}, {X: -h, Y: h, Z: z}},
		Normals:   []math3d.Vec3{n, n, n, n},
		Indices:   idx,
	}
}

// coplanarCheck writes a 1 m "base" quad and a 0.5 m "overlay" quad as one tiny .glb, tags the overlay's material with layer when it is not 0, and returns kiln check's coplanar-overlap findings on it.
func coplanarCheck(t *testing.T, overlay render3d.Mesh, layer float32) []diag.Diagnostic {
	t.Helper()
	parts := []scenemodel.Part{
		{Mesh: coplanarQuad(1, 0, false), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "base", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 1}},
		{Mesh: overlay, MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "overlay", BaseColor: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, Roughness: 1}},
	}
	sc := sceneclothedit2.WrapSculptAsScene("board", parts)
	if layer != 0 {
		if err := sceneexportglb.SetMaterialDepthLayer(sc.Built, "overlay", layer); err != nil {
			t.Fatal(err)
		}
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "board.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Check(context.Background(), path, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out []diag.Diagnostic
	for _, d := range res.Diagnostics {
		if d.Code == diag.CodeCoplanarOverlap {
			out = append(out, d)
		}
	}
	return out
}

func TestCoplanarOverlapFindsZFighting(t *testing.T) {
	ds := coplanarCheck(t, coplanarQuad(0.5, 0, false), 0)
	if len(ds) != 1 {
		t.Fatalf("coplanar overlapping quads: %d findings %v, want 1", len(ds), ds)
	}
	d := ds[0]
	if d.Severity != diag.Warning || d.Stage != diag.StageScene || d.File == "" {
		t.Errorf("finding %+v: want a scene-stage warning on the file", d)
	}
	for _, want := range []string{`(material "base")`, `(material "overlay")`, "0.25 m2", "around [0.083333, -0.083333, 0]", "z-fight"} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("message %q lacks %q", d.Message, want)
		}
	}
	if !strings.Contains(d.Fix, "depthLayer") {
		t.Errorf("fix %q does not name depthLayer", d.Fix)
	}
}

func TestCoplanarOverlapSkipsSeparatedPairs(t *testing.T) {
	for _, tc := range []struct {
		name    string
		overlay render3d.Mesh
		layer   float32
	}{
		{"lifted 2 mm", coplanarQuad(0.5, 0.002, false), 0},
		{"depth layer 1", coplanarQuad(0.5, 0, false), 1},
		{"facing away", coplanarQuad(0.5, 0, true), 0},
		{"beside the base", render3d.Mesh{Positions: []math3d.Vec3{{X: 0.5, Y: -0.25}, {X: 1, Y: -0.25}, {X: 1, Y: 0.25}, {X: 0.5, Y: 0.25}}, Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if ds := coplanarCheck(t, tc.overlay, tc.layer); len(ds) != 0 {
				t.Errorf("findings %v, want none", ds)
			}
		})
	}
}

func TestPlanarOverlapArea(t *testing.T) {
	tri := func(a, b, c cadcore.Vec3) coplanarTri {
		t := coplanarTri{v: [3]cadcore.Vec3{a, b, c}}
		t.n = b.Sub(a).Cross(c.Sub(a)).Norm()
		return t
	}
	a := tri(cadcore.Vec3{}, cadcore.Vec3{X: 2}, cadcore.Vec3{Y: 2})
	b := tri(cadcore.Vec3{}, cadcore.Vec3{X: 1}, cadcore.Vec3{Y: 1})
	if area, _, _ := planarOverlap(&a, &b); area < 0.4999 || area > 0.5001 {
		t.Errorf("contained triangle: area %v, want 0.5", area)
	}
	flipped := tri(cadcore.Vec3{}, cadcore.Vec3{Y: 1}, cadcore.Vec3{X: 1})
	if area, at, _ := planarOverlap(&a, &flipped); area < 0.4999 || area > 0.5001 || at.X < 0.33 || at.X > 0.34 {
		t.Errorf("contained triangle wound the other way: area %v at %v, want 0.5 at its centroid", area, at)
	}
	apart := tri(cadcore.Vec3{X: 3}, cadcore.Vec3{X: 4}, cadcore.Vec3{X: 3, Y: 1})
	if area, _, _ := planarOverlap(&a, &apart); area != 0 {
		t.Errorf("disjoint triangle: area %v, want 0", area)
	}
}
