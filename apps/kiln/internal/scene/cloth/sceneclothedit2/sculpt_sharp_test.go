package sceneclothedit2

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestSculptSharpHardCut cuts a sharp k 0 hole through a sphere: the rims come out as feature vertices, and no triangle folds over, facing against the field's gradient at its centroid, at any of the resolutions tried. Plain Surface Nets folds a few triangles on the same cut, which proves the check sees folds.
func TestSculptSharpHardCut(t *testing.T) {
	mk := func(res int, sharp bool) *SculptField {
		doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: res, Smoothness: 0.05, Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "sphere", Radius: 0.5},
			{Shape: "capsule", Op: "subtract", A: [3]float64{0.05, -1, 0.03}, B: [3]float64{0.05, 1, 0.03}, Radius: 0.17, K: new(0.0), Sharp: sharp},
		}}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	// folds counts the triangles whose normal faces against the field's gradient at their centroid, by central differences 0.005 voxels wide.
	folds := func(f *SculptField, m render3d.Mesh) int {
		e := 0.005 * f.Voxel()
		n := 0
		for tri := 0; tri+2 < len(m.Indices); tri += 3 {
			a, b, c := m.Positions[m.Indices[tri]], m.Positions[m.Indices[tri+1]], m.Positions[m.Indices[tri+2]]
			fn := scenesculpt.Vec64(b.Sub(a).Cross(c.Sub(a)))
			x, y, z := float64(a.X+b.X+c.X)/3, float64(a.Y+b.Y+c.Y)/3, float64(a.Z+b.Z+c.Z)/3
			g := [3]float64{f.SDF(x+e, y, z) - f.SDF(x-e, y, z), f.SDF(x, y+e, z) - f.SDF(x, y-e, z), f.SDF(x, y, z+e) - f.SDF(x, y, z-e)}
			if scenecore3.Dot3(fn, g) < 0 {
				n++
			}
		}
		return n
	}
	plainFolds := 0
	for _, res := range []int{24, 32, 40, 48, 64, 80} {
		f := mk(res, true)
		m, _, ext, err := f.PolygonizeStats()
		if err != nil {
			t.Fatal(err)
		}
		if ext.FeatureVertices < res {
			t.Errorf("resolution %d: %d feature vertices, want the rims of the hole", res, ext.FeatureVertices)
		}
		if n := folds(f, m); n > 0 {
			t.Errorf("resolution %d: %d triangles fold over on the sharp cut", res, n)
		}
		pf := mk(res, false)
		plain, _, err := pf.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		plainFolds += folds(pf, plain)
	}
	if plainFolds == 0 {
		t.Error("plain Surface Nets folds no triangle either, so the check proves nothing")
	}
}

// TestSculptSharpEdgeAlongCellWalls cuts a slot turned a little from the grid out of a plate, so its edges cross from one row of cells into the next again and again: they stay on the crease all along, and every vertex on the plate's top has the top's normal.
func TestSculptSharpEdgeAlongCellWalls(t *testing.T) {
	for _, rot := range []float64{0, 0.02, 0.05, 0.3} {
		doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 96, Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "box", Size: [3]float64{1, 0.1, 0.6}},
			{Shape: "box", Op: "subtract", Size: [3]float64{0.7, 1, 0.12}, Rot: [3]float64{0, rot, 0}, K: new(0.0), Sharp: true},
		}}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		m, _, err := f.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		s, c := math.Sincos(rot)
		tilted, cut, top := 0, 0, 0
		for tri := 0; tri+2 < len(m.Indices); tri += 3 {
			a, b, d := m.Positions[m.Indices[tri]], m.Positions[m.Indices[tri+1]], m.Positions[m.Indices[tri+2]]
			x, y, z := float64(a.X+b.X+d.X)/3, float64(a.Y+b.Y+d.Y)/3, float64(a.Z+b.Z+d.Z)/3
			// Near the slot's long edges at the top, away from its ends and the plate's own rounded rim.
			u, v := x*c-z*s, x*s+z*c
			if y < 0.03 || math.Abs(u) > 0.3 || math.Abs(v) > 0.12 {
				continue
			}
			fn := scenesculpt.Vec64(b.Sub(a).Cross(d.Sub(a)))
			l := math.Sqrt(scenecore3.Dot3(fn, fn))
			switch up := fn[1] / l; {
			case up > 0.9:
				top++
				for k := range 3 {
					if m.Normals[m.Indices[tri+k]].Y < 0.98 {
						tilted++
					}
				}
			case up > 0.2 && l > 0.05*f.Voxel()*f.Voxel():
				cut++
			}
		}
		if top == 0 {
			t.Fatalf("rot %v: no triangle of the top near the slot", rot)
		}
		if tilted > 0 || cut > 0 {
			t.Errorf("rot %v: %d tilted normals on the top beside the slot, %d triangles cut its edges", rot, tilted, cut)
		}
	}
}

// TestSculptSharpRoundStaysOnSurface checks a sharp box whose round is a quarter of a voxel, where the planes of its faces meet outside the round: its feature vertices settle onto the round instead of standing proud of it at the sharp corner, so no vertex lies further off the surface, or more than 0.1 voxel off it more often, than plain Surface Nets' do (a box square to the grid has none beyond 0.1; a turned one has a few plain vertices that the cell's walls keep off the round).
func TestSculptSharpRoundStaysOnSurface(t *testing.T) {
	for _, rot := range [][3]float64{{}, {0.3, 0.5, 0.2}} {
		offSurface := func(sharp bool) (worst float64, over, features int) {
			doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 32, Primitives: []scenesculpt.SculptPrimitive{
				{Shape: "box", Size: [3]float64{1, 0.6, 0.8}, Round: 0.25 / 29, Rot: rot, Sharp: sharp},
			}}
			f, err := CompileSculpt(&doc, 0)
			if err != nil {
				t.Fatal(err)
			}
			if r := f.Prims[0].Round / f.Voxel(); r < 0.15 || r > 0.35 {
				t.Fatalf("round is %.2f voxels, want about a quarter", r)
			}
			m, _, ext, err := f.PolygonizeStats()
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range m.Positions {
				d := math.Abs(f.SDF(float64(p.X), float64(p.Y), float64(p.Z))) / f.Voxel()
				worst = math.Max(worst, d)
				if d > 0.1 {
					over++
				}
			}
			return worst, over, ext.FeatureVertices
		}
		sw, so, feats := offSurface(true)
		pw, po, _ := offSurface(false)
		if feats == 0 {
			t.Errorf("rot %v: no feature vertex, want the bevelled edges creased", rot)
		}
		if sw > max(0.1, pw) || so > po {
			t.Errorf("rot %v: sharp vertices lie up to %.3f voxels off the rounded surface, %d beyond 0.1; plain up to %.3f, %d beyond", rot, sw, so, pw, po)
		}
		if rot == [3]float64{} && sw > 0.1 {
			t.Errorf("a vertex of the square box lies %.3f voxels off the rounded surface, want within 0.1", sw)
		}
	}
}

// TestSculptSharpKeepsK checks that sharp does not change k: without k a sharp primitive joins over the document's smoothness and with k over its own, as the same primitive without sharp does, and a k above 0 compiles.
func TestSculptSharpKeepsK(t *testing.T) {
	mk := func(sharp bool, k *float64) *SculptField {
		doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 32, Smoothness: 0.1, Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "box", Size: [3]float64{1, 0.4, 0.6}},
			{Shape: "box", Pos: [3]float64{0.3, 0.3, 0}, Size: [3]float64{0.3, 0.4, 0.3}, Sharp: sharp, K: k},
		}}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, k := range []*float64{nil, new(0.05), new(0.0)} {
		fs, fp := mk(true, k), mk(false, k)
		if fs.Prims[1].K != fp.Prims[1].K || fs.Prims[1].Cb != fp.Prims[1].Cb {
			t.Errorf("k %v: sharp k %v band %v, plain k %v band %v", k, fs.Prims[1].K, fs.Prims[1].Cb, fp.Prims[1].K, fp.Prims[1].Cb)
		}
		for _, p := range [][3]float64{{0.15, 0.2, 0}, {0.3, 0.2, 0.15}, {0.45, 0.2, -0.1}} {
			if a, b := fs.SDF(p[0], p[1], p[2]), fp.SDF(p[0], p[1], p[2]); a != b {
				t.Errorf("k %v: SDF at %v: sharp %v, plain %v", k, p, a, b)
			}
		}
	}
	if k := mk(true, nil).Prims[1].K; k != 0.1 {
		t.Errorf("a sharp primitive without k joins over %v, want the document's smoothness 0.1", k)
	}
}

func TestSculptSharpValidation(t *testing.T) {
	src := `version: 1
resolution: 24
primitives:
  - shape: sphere
    radius: 0.5
  - shape: sphere
    op: paint
    pos: [0.4, 0, 0]
    radius: 0.2
    color: "#ff0000"
    sharp: true
`
	doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("sharp on paint: %v", err)
	}
	if ds := SculptNoteDiagnostics("t.sculpt.yaml", []byte(src), f); len(ds) != 1 || ds[0].Code != diag.CodeSculptKeyIgnored || ds[0].Field != "primitives[1].sharp" || ds[0].Line != 11 {
		t.Errorf("sharp on paint warns %+v, want one sculpt-key-ignored on line 11", ds)
	}

	// sharp must be a bool.
	if _, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte("version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    sharp: yes please\n")); len(ds) == 0 || ds[0].Code != diag.CodeSchema || ds[0].Line != 5 {
		t.Fatalf("sharp: yes please gave %v, want a schema error on line 5", ds)
	}
}

// TestSculptSharpWithErrors checks every refused sharpWith, on its entry's line.
func TestSculptSharpWithErrors(t *testing.T) {
	head := "version: 1\ngroups:\n  - name: g\nprimitives:\n  - {name: a, shape: sphere, radius: 0.3}\n  - {name: p, shape: sphere, op: paint, color: '#ff0000', radius: 0.1}\n  - {name: m, shape: sphere, radius: 0.1, group: g}\n"
	for _, c := range []struct {
		name, prim, field, msg string
	}{
		{"unknown", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [nope]}", "primitives[3].sharpWith[0]", "no primitive is named"},
		{"itself", "  - {name: b, shape: box, size: [0.1, 0.1, 0.1], sharpWith: [b]}", "primitives[3].sharpWith[0]", "join itself"},
		{"later", "  - {name: b, shape: box, size: [0.1, 0.1, 0.1], sharpWith: [c]}\n  - {name: c, shape: sphere, radius: 0.1}", "primitives[3].sharpWith[0]", "written after"},
		{"paint", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [p]}", "primitives[3].sharpWith[0]", "is a paint"},
		{"other group", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [m]}", "primitives[3].sharpWith[0]", "another blend group"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.prim + "\n")
			doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := scenesculpt.SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line != 8 {
				t.Fatalf("got %s (field %q, line %d), want field %q on line 8 mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
}
