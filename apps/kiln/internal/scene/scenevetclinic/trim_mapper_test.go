package scenevetclinic

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTrimTestBox(minX, minY, minZ, maxX, maxY, maxZ float32) render3d.Mesh {
	// 8 shared corners, 12 triangles (outward CCW normals).
	pos := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ}, // 0
		{X: maxX, Y: minY, Z: minZ}, // 1
		{X: maxX, Y: maxY, Z: minZ}, // 2
		{X: minX, Y: maxY, Z: minZ}, // 3
		{X: minX, Y: minY, Z: maxZ}, // 4
		{X: maxX, Y: minY, Z: maxZ}, // 5
		{X: maxX, Y: maxY, Z: maxZ}, // 6
		{X: minX, Y: maxY, Z: maxZ}, // 7
	}
	idx := []uint32{
		// +Z front
		4, 5, 6, 4, 6, 7,
		// -Z back
		1, 0, 3, 1, 3, 2,
		// +X right
		5, 1, 2, 5, 2, 6,
		// -X left
		0, 4, 7, 0, 7, 3,
		// +Y top
		7, 6, 2, 7, 2, 3,
		// -Y bottom
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{Positions: pos, Indices: idx}
}

func makeTrimTestBuilt(parts ...struct {
	obj  string
	mat  string
	mesh render3d.Mesh
}) *scenemodel.Built {
	b := &scenemodel.Built{
		Objects: map[string]*scene3d.Node{},
	}
	for _, p := range parts {
		n := scene3d.NewNode(p.obj)
		b.Objects[p.obj] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Object: p.obj,
			Node:   n,
			Parts: []scenemodel.Part{{
				Mesh:     p.mesh,
				Material: scenemodel.Material{Name: p.mat},
			}},
		})
	}
	return b
}

func TestTrimMapperParseAndValidate(t *testing.T) {
	yamlSpec := `
width: 2.0
size: 1024
padding: 2
strips:
  - {name: top_cap, v0: 0.0, v1: 0.25, match: top}
  - {name: bevel_band, v0: 0.25, v1: 0.45, match: narrow}
  - {name: wall_panel, v0: 0.45, v1: 0.85, match: sides, tileU: true}
  - {name: decal_grid, rect: [0.0, 0.85, 0.5, 1.0], match: "material:Trim_*+height:[0,0.5]"}
  - {name: baseboard, u0: 0.5, v0: 0.85, u1: 1.0, v1: 1.0, match: bottom}
`
	spec, err := ParseTrimSheetSpec([]byte(yamlSpec))
	if err != nil {
		t.Fatalf("ParseTrimSheetSpec failed: %v", err)
	}
	if spec.Width != 2.0 || spec.Size != 1024 || spec.Padding != 2 {
		t.Fatalf("unexpected header: %+v", spec)
	}
	if len(spec.Strips) != 5 {
		t.Fatalf("expected 5 strips, got %d", len(spec.Strips))
	}
	if spec.Strips[0].U0 != 0 || spec.Strips[0].U1 != 1 {
		t.Fatalf("expected default u0=0, u1=1, got [%v,%v]", spec.Strips[0].U0, spec.Strips[0].U1)
	}
	if spec.Strips[3].U0 != 0 || spec.Strips[3].V0 != 0.85 || spec.Strips[3].U1 != 0.5 || spec.Strips[3].V1 != 1.0 {
		t.Fatalf("rect did not populate u0/v0/u1/v1: %+v", spec.Strips[3])
	}

	badCases := []struct {
		name string
		src  string
	}{
		{"unknown field", "width: 1\nunknownKey: 1\nstrips:\n  - {name: a, v0: 0, v1: 1}\n"},
		{"empty strips", "width: 1\nstrips: []\n"},
		{"duplicate strip", "strips:\n  - {name: a, v0: 0, v1: 0.5}\n  - {name: a, v0: 0.5, v1: 1}\n"},
		{"invalid v range", "strips:\n  - {name: a, v0: 0.6, v1: 0.4}\n"},
		{"invalid matcher", "strips:\n  - {name: a, v0: 0, v1: 1, match: bogus}\n"},
		{"invalid height", "strips:\n  - {name: a, v0: 0, v1: 1, match: 'height:[2,1]'}\n"},
		{"invalid glob", "strips:\n  - {name: a, v0: 0, v1: 1, match: 'material:[unclosed'}\n"},
	}
	for _, tc := range badCases {
		if _, err := ParseTrimSheetSpec([]byte(tc.src)); err == nil {
			t.Errorf("expected error for %s, got nil", tc.name)
		}
	}
}

func TestTrimMapperBoxAndTileU(t *testing.T) {
	// 4m wide (X), 2m tall (Y), 0.5m thick (Z) modular wall.
	// Surface areas:
	// - Top (+Y): 4 * 0.5 = 2.0 m^2 (2 tris)
	// - Bottom (-Y): 4 * 0.5 = 2.0 m^2 (2 tris)
	// - Front/Back (+Z/-Z): 2 * (4 * 2) = 16.0 m^2 (4 tris)
	// - Left/Right (+X/-X): 2 * (0.5 * 2) = 2.0 m^2 (4 tris)
	// Total = 22.0 m^2, 12 tris.
	b := makeTrimTestBuilt(struct {
		obj  string
		mat  string
		mesh render3d.Mesh
	}{
		obj:  "wall",
		mat:  "Concrete",
		mesh: makeTrimTestBox(0, 0, 0, 4, 2, 0.5),
	})

	spec, err := ParseTrimSheetSpec([]byte(`
width: 2.0
strips:
  - {name: top_cap, v0: 0.0, v1: 0.25, match: top}
  - {name: wall_panel, v0: 0.45, v1: 0.85, match: sides, tileU: true}
  - {name: baseboard, v0: 0.85, v1: 1.0, match: bottom}
`))
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}

	rep, err := MapBuiltTrimSheet(b, "", spec)
	if err != nil {
		t.Fatalf("MapBuiltTrimSheet: %v", err)
	}

	if rep.TotalTriangles != 12 || rep.MappedTriangles != 12 || rep.UnmatchedTriangles != 0 {
		t.Fatalf("unexpected triangle counts: %+v", rep)
	}
	if math.Abs(rep.TotalArea-22.0) > 1e-3 {
		t.Fatalf("expected total area 22.0, got %v", rep.TotalArea)
	}
	if rep.Strips[0].Triangles != 2 || math.Abs(rep.Strips[0].Area-2.0) > 1e-3 {
		t.Fatalf("unexpected top_cap stats: %+v", rep.Strips[0])
	}
	if rep.Strips[1].Triangles != 8 || math.Abs(rep.Strips[1].Area-18.0) > 1e-3 {
		t.Fatalf("unexpected wall_panel stats: %+v", rep.Strips[1])
	}
	if rep.Strips[2].Triangles != 2 || math.Abs(rep.Strips[2].Area-2.0) > 1e-3 {
		t.Fatalf("unexpected baseboard stats: %+v", rep.Strips[2])
	}

	m := b.Drawables[0].Parts[0].Mesh
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("UV count %d != position count %d", len(m.UVs), len(m.Positions))
	}
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("Tangents not regenerated: got %d, want %d", len(m.Tangents), len(m.Positions))
	}
	// Shared box corners must have been split across strip boundaries (at least 24 vertices for 6 distinct quads).
	if len(m.Positions) < 24 {
		t.Fatalf("expected vertices split across strip/face boundaries (>=24), got %d", len(m.Positions))
	}

	// Verify front wall (+Z, 4m wide) has U span == 4.0 / 2.0 == 2.0 and V strictly in [0.45, 0.85].
	var frontMinU, frontMaxU = math.Inf(1), math.Inf(-1)
	var frontMinV, frontMaxV = math.Inf(1), math.Inf(-1)
	for ti := 0; ti < len(m.Indices)/3; ti++ {
		i0, i1, i2 := m.Indices[ti*3], m.Indices[ti*3+1], m.Indices[ti*3+2]
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
		if n.Z > 0.9 {
			for _, idx := range []uint32{i0, i1, i2} {
				uv := m.UVs[idx]
				frontMinU = min(frontMinU, float64(uv.X))
				frontMaxU = max(frontMaxU, float64(uv.X))
				frontMinV = min(frontMinV, float64(uv.Y))
				frontMaxV = max(frontMaxV, float64(uv.Y))
			}
		}
	}
	if math.Abs((frontMaxU-frontMinU)-2.0) > 1e-4 {
		t.Fatalf("expected front wall tileU span 2.0 (4m / 2m), got %v", frontMaxU-frontMinU)
	}
	if frontMinV < 0.45-1e-4 || frontMaxV > 0.85+1e-4 {
		t.Fatalf("expected front wall V strictly in [0.45, 0.85], got [%v, %v]", frontMinV, frontMaxV)
	}
}

func TestTrimMapperNarrowPaddingAndMatchers(t *testing.T) {
	// Two parts:
	// 1. "trim_bar": thin 2.0m x 0.1m x 0.1m bar at Y=[0, 0.1] (all faces narrow!)
	// 2. "pillar": 1.0m x 3.0m x 1.0m column at Y=[0, 3.0], material "Stone_Trim"
	b := makeTrimTestBuilt(
		struct {
			obj  string
			mat  string
			mesh render3d.Mesh
		}{
			obj:  "trim_bar",
			mat:  "Metal_Brass",
			mesh: makeTrimTestBox(0, 0, 0, 2.0, 0.1, 0.1),
		},
		struct {
			obj  string
			mat  string
			mesh render3d.Mesh
		}{
			obj:  "pillar",
			mat:  "Stone_Trim",
			mesh: makeTrimTestBox(3, 0, 0, 4, 3.0, 1.0),
		},
	)

	spec, err := ParseTrimSheetSpec([]byte(`
width: 1.0
size: 1000
padding: 10
strips:
  - {name: narrow_trim, v0: 0.0, v1: 0.2, match: narrow}
  - {name: stone_cap, u0: 0.0, v0: 0.2, u1: 0.5, v1: 0.5, match: "material:Stone_*+top"}
  - {name: pillar_base, u0: 0.5, v0: 0.2, u1: 1.0, v1: 0.5, match: "part:pillar+height:[-0.1,0.1]"}
  - {name: fallback, v0: 0.5, v1: 1.0, match: default}
`))
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}

	rep, err := MapBuiltTrimSheet(b, "", spec)
	if err != nil {
		t.Fatalf("MapBuiltTrimSheet: %v", err)
	}
	if rep.Strips[0].Triangles != 12 {
		t.Fatalf("expected all 12 triangles of trim_bar to match narrow_trim, got %d", rep.Strips[0].Triangles)
	}
	if rep.Strips[1].Triangles != 2 {
		t.Fatalf("expected pillar top (2 tris) to match stone_cap, got %d", rep.Strips[1].Triangles)
	}
	if rep.Strips[2].Triangles != 2 {
		t.Fatalf("expected pillar bottom at Y=0 (2 tris) to match pillar_base, got %d", rep.Strips[2].Triangles)
	}
	if rep.Strips[3].Triangles != 8 {
		t.Fatalf("expected pillar sides (8 tris) to match fallback, got %d", rep.Strips[3].Triangles)
	}

	// Verify 10px padding on 1000px sheet => 0.01 UV inset on narrow_trim [0.0, 0.2] => [0.01, 0.19].
	trimMesh := b.Drawables[0].Parts[0].Mesh
	for _, uv := range trimMesh.UVs {
		if float64(uv.Y) < 0.01-1e-4 || float64(uv.Y) > 0.19+1e-4 {
			t.Fatalf("expected padded V in [0.01, 0.19], got %v", uv.Y)
		}
		if float64(uv.X) < 0.01-1e-4 || float64(uv.X) > 0.99+1e-4 {
			t.Fatalf("expected padded U in [0.01, 0.99], got %v", uv.X)
		}
	}
}

func TestTrimGuideRender(t *testing.T) {
	spec, err := ParseTrimSheetSpec([]byte(`
width: 2.0
padding: 4
strips:
  - {name: top_cap, v0: 0.0, v1: 0.25, match: top}
  - {name: bevel_band, v0: 0.25, v1: 0.45, match: narrow}
  - {name: wall_panel, v0: 0.45, v1: 0.85, match: sides, tileU: true}
  - {name: baseboard, v0: 0.85, v1: 1.0, match: bottom}
`))
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}

	img1, err := RenderTrimGuide(spec, 512)
	if err != nil {
		t.Fatalf("RenderTrimGuide: %v", err)
	}
	img2, err := RenderTrimGuide(spec, 512)
	if err != nil {
		t.Fatalf("RenderTrimGuide second call: %v", err)
	}
	if img1.Bounds().Dx() != 512 || img1.Bounds().Dy() != 512 {
		t.Fatalf("unexpected guide size: %v", img1.Bounds())
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatal("RenderTrimGuide is not deterministic across identical calls")
	}

	// Verify distinct color-coded strip bands at left edge (away from centered label).
	cTop := img1.RGBAAt(20, 61)
	cWall := img1.RGBAAt(20, 332)
	cBase := img1.RGBAAt(20, 471)
	if cTop == cWall || cWall == cBase || cTop == cBase {
		t.Fatalf("expected distinct strip colors, got top=%v wall=%v base=%v", cTop, cWall, cBase)
	}

	if _, err := RenderTrimGuide(spec, 16); err == nil {
		t.Fatal("expected error for size < 64")
	}
}
