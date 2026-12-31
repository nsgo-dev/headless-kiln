package authorglb

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// boxFaces is the box from lo to hi without the faces whose outward normals are left out, or with only them.
func boxFaces(lo, hi math3d.Vec3, only bool, faces ...math3d.Vec3) (m render3d.Mesh) {
	at := func(v math3d.Vec3) math3d.Vec3 {
		pick := func(s, a, b float32) float32 {
			if s < 0 {
				return a
			}
			return b
		}
		return math3d.Vec3{X: pick(v.X, lo.X, hi.X), Y: pick(v.Y, lo.Y, hi.Y), Z: pick(v.Z, lo.Z, hi.Z)}
	}
	for _, n := range []math3d.Vec3{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}} {
		named := false
		for _, f := range faces {
			named = named || f == n
		}
		if named != only {
			continue
		}
		u := math3d.Vec3{X: n.Y, Y: n.Z, Z: n.X}
		v := n.Cross(u)
		base := uint32(len(m.Positions))
		for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			m.Positions = append(m.Positions, at(n.Add(u.Scale(c[0])).Add(v.Scale(c[1]))))
			m.Normals = append(m.Normals, n)
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func box(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
	return boxFaces(math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z1}, false)
}

// glbOf writes the meshes as one model, each with a material of its own.
func glbOf(t *testing.T, meshes ...render3d.Mesh) []byte {
	t.Helper()
	var parts []scenemodel.Part
	for i, m := range meshes {
		parts = append(parts, scenemodel.Part{Mesh: m, MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Material: scenemodel.Material{Name: string(rune('a' + i)), BaseColor: math3d.Vec4{X: float32(i) / 9, Y: .5, Z: .5, W: 1}, Roughness: 1}})
	}
	glb, _, err := sceneexportglb.ExportGLB(sceneclothedit2.WrapSculptAsScene("model", parts).Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	return glb
}

// findings are kiln check's on glb, held to be closed as a whole.
func findings(t *testing.T, glb []byte) (ds []diag.Diagnostic) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "model.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Check(context.Background(), path, CheckOptions{Budget: sceneprop.BudgetOptions{RequireWholeWatertight: true}})
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(res.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity == diag.Info })
}

// TestCoplanarOverlapHidden holds that overlaps nobody can see are not reported.
func TestCoplanarOverlapHidden(t *testing.T) {
	for name, meshes := range map[string][]render3d.Mesh{
		"on the underside":     {box(-1, 0, -1, 1, 1, 1), box(-.5, 0, -.5, .5, 2, .5)},
		"under a third part":   {box(-1, 0, -1, 1, 1, 1), box(-.5, .2, -.5, .5, 1, .5), box(-.8, 1, -.8, .8, 1.3, .8)},
		"inside a third solid": {box(-1, 0, -1, 1, 1, 1), box(-.5, .2, -.5, .5, 1, .5), box(-.8, .1, -.8, .8, 1.3, .8)},
	} {
		if ds := findings(t, glbOf(t, meshes...)); len(ds) != 0 {
			t.Errorf("%s: %v", name, ds)
		}
	}
	if ds := findings(t, glbOf(t, box(-1, 0, -1, 1, 1, 1), box(-.5, .2, -.5, .5, 1, .5))); len(ds) != 1 {
		t.Errorf("in sight: %v, want one finding", ds)
	}
}

func TestSeparateCoplanar(t *testing.T) {
	front := math3d.Vec3{Z: 1}
	lo, hi := math3d.Vec3{X: -1, Z: -1}, math3d.Vec3{X: 1, Y: 1, Z: 1}
	for name, tc := range map[string]struct {
		meshes []render3d.Mesh
		lifted int
	}{
		"a plate flush with a block":       {[]render3d.Mesh{box(-1, 0, -1, 1, 1, 1), box(-.5, .2, .5, .5, .8, 1)}, 1},
		"a corner flush on two sides":      {[]render3d.Mesh{box(-1, 0, -1, 1, 1, 1), box(.5, .2, .5, 1, .8, 1)}, 1},
		"a stack of three":                 {[]render3d.Mesh{box(-1, 0, -1, 1, 1, 1), box(-.5, .2, .5, .5, .8, 1), box(-.2, .4, .6, .7, .6, 1)}, 2},
		"a front of a material of its own": {[]render3d.Mesh{boxFaces(lo, hi, false, front), boxFaces(lo, hi, true, front), box(-1, .4, -1.2, 1, .6, 1)}, 2},
		"apart":                            {[]render3d.Mesh{box(-1, 0, -1, 1, 1, 1), box(-.5, .2, .5, .5, .8, 1.01)}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			in := glbOf(t, tc.meshes...)
			if ds := findings(t, in); (len(ds) > 0) != (tc.lifted > 0) {
				t.Fatalf("before: %v", ds)
			}
			keep := bytes.Clone(in)
			out, n, err := SeparateCoplanar(in)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(in, keep) {
				t.Error("the input changed")
			}
			if n != tc.lifted || n == 0 && !bytes.Equal(in, out) {
				t.Errorf("%d shells lifted, want %d", n, tc.lifted)
			}
			if ds := findings(t, out); len(ds) != 0 {
				t.Errorf("after: %v", ds)
			}
		})
	}
}
