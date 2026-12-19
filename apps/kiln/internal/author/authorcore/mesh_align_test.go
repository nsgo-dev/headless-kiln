package authorcore

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func malnMakeTestBuilt() *scenemodel.Built {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.123, Y: 1.074, Z: -0.231},
			{X: 0.876, Y: 1.074, Z: -0.231},
			{X: 0.876, Y: 1.926, Z: 0.482},
			{X: 0.123, Y: 1.926, Z: 0.482},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.1234, Y: 0.2468},
			{X: 0.7512, Y: 0.2468},
			{X: 0.7512, Y: 0.8819},
			{X: 0.1234, Y: 0.8819},
		},
		UV2s: []math3d.Vec2{
			{X: 0.0611, Y: 0.1902},
			{X: 0.4408, Y: 0.1902},
			{X: 0.4408, Y: 0.6291},
			{X: 0.0611, Y: 0.6291},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("panel")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"panel": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "panel",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "tile",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func malnWriteTestGLB(t *testing.T, path string, b *scenemodel.Built) {
	t.Helper()
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshAlignModes(t *testing.T) {
	cases := []struct {
		mode  string
		want0 math3d.Vec3
		want2 math3d.Vec3
	}{
		{
			mode:  "nearest",
			want0: math3d.Vec3{X: 0.1, Y: 1.1, Z: -0.2},
			want2: math3d.Vec3{X: 0.9, Y: 1.9, Z: 0.5},
		},
		{
			mode:  "floor",
			want0: math3d.Vec3{X: 0.1, Y: 1.0, Z: -0.3},
			want2: math3d.Vec3{X: 0.8, Y: 1.9, Z: 0.4},
		},
		{
			mode:  "ceil",
			want0: math3d.Vec3{X: 0.2, Y: 1.1, Z: -0.2},
			want2: math3d.Vec3{X: 0.9, Y: 2.0, Z: 0.5},
		},
	}

	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			b := malnMakeTestBuilt()
			opts := DefaultMeshAlignOptions()
			opts.Grid = 0.1
			opts.Mode = tc.mode

			rep, err := AlignMeshBuilt(b, opts)
			if err != nil {
				t.Fatalf("AlignMeshBuilt(%s): %v", tc.mode, err)
			}
			if rep.PrimitivesProcessed != 1 || rep.VerticesSnapped != 4 || rep.UVsSnapped != 0 {
				t.Fatalf("unexpected counts: %+v", rep)
			}
			if rep.Mode != tc.mode || rep.Axes != "xyz" || rep.Grid != 0.1 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.MaxDisplacement <= 0 || rep.MeanDisplacement <= 0 {
				t.Fatalf("expected positive displacement, got max=%v mean=%v", rep.MaxDisplacement, rep.MeanDisplacement)
			}

			pos := b.Drawables[0].Parts[0].Mesh.Positions
			malnAssertVec3Near(t, "v0", pos[0], tc.want0, 1e-5)
			malnAssertVec3Near(t, "v2", pos[2], tc.want2, 1e-5)
		})
	}
}

func TestMeshAlignPartialAxes(t *testing.T) {
	b := malnMakeTestBuilt()
	origY0 := b.Drawables[0].Parts[0].Mesh.Positions[0].Y
	origY2 := b.Drawables[0].Parts[0].Mesh.Positions[2].Y

	opts := DefaultMeshAlignOptions()
	opts.Grid = 0.25
	opts.Axes = "ZX" // case-insensitive, reversed order

	rep, err := AlignMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("AlignMeshBuilt: %v", err)
	}
	if rep.Axes != "xz" {
		t.Fatalf("Axes = %q, want %q", rep.Axes, "xz")
	}

	pos := b.Drawables[0].Parts[0].Mesh.Positions
	// Y must remain completely untouched.
	if pos[0].Y != origY0 || pos[2].Y != origY2 {
		t.Fatalf("Y changed on xz-only snap: got (%v, %v), want (%v, %v)", pos[0].Y, pos[2].Y, origY0, origY2)
	}
	// X and Z must snap to multiples of 0.25.
	malnAssertNear(t, "v0.X", float64(pos[0].X), 0.0, 1e-5)
	malnAssertNear(t, "v0.Z", float64(pos[0].Z), -0.25, 1e-5)
	malnAssertNear(t, "v2.X", float64(pos[2].X), 1.0, 1e-5)
	malnAssertNear(t, "v2.Z", float64(pos[2].Z), 0.5, 1e-5)
}

func TestMeshAlignUVTexelSnap(t *testing.T) {
	b := malnMakeTestBuilt()
	origPos := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	step := 1.0 / 16.0
	opts := MeshAlignOptions{
		Grid:   0, // disable spatial snapping
		UVGrid: step,
		Mode:   "nearest",
	}

	rep, err := AlignMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("AlignMeshBuilt UV-only: %v", err)
	}
	if rep.VerticesSnapped != 0 {
		t.Fatalf("VerticesSnapped = %d, want 0", rep.VerticesSnapped)
	}
	// 4 UVs in TEXCOORD_0 + 4 UVs in TEXCOORD_1 = 8
	if rep.UVsSnapped != 8 {
		t.Fatalf("UVsSnapped = %d, want 8", rep.UVsSnapped)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	for i := range origPos {
		if m.Positions[i] != origPos[i] {
			t.Fatalf("position[%d] modified when Grid=0: got %v, want %v", i, m.Positions[i], origPos[i])
		}
	}
	for i, uv := range m.UVs {
		malnAssertMultiple(t, "UV0.X", float64(uv.X), step, 1e-5)
		malnAssertMultiple(t, "UV0.Y", float64(uv.Y), step, 1e-5)
		_ = i
	}
	for _, uv := range m.UV2s {
		malnAssertMultiple(t, "UV1.X", float64(uv.X), step, 1e-5)
		malnAssertMultiple(t, "UV1.Y", float64(uv.Y), step, 1e-5)
	}
}

func TestMeshAlignGround(t *testing.T) {
	b := malnMakeTestBuilt()
	opts := DefaultMeshAlignOptions()
	opts.Grid = 0.1
	opts.Ground = true

	rep, err := AlignMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("AlignMeshBuilt ground: %v", err)
	}
	malnAssertNear(t, "BoundsMin[1]", rep.BoundsMin[1], 0.0, 1e-5)
	// Original snapped Y range was [1.1, 1.9], so grounded range should be [0.0, 0.8].
	malnAssertNear(t, "BoundsMax[1]", rep.BoundsMax[1], 0.8, 1e-5)
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if p.Y < -1e-6 {
			t.Fatalf("vertex %d below ground: Y=%v", i, p.Y)
		}
	}
}

func TestMeshAlignRecomputeNormals(t *testing.T) {
	// Tilted quad whose initial normals intentionally point straight +Z.
	b := malnMakeTestBuilt()
	opts := DefaultMeshAlignOptions()
	opts.Grid = 0.1
	opts.RecomputeNormals = true

	_, err := AlignMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("AlignMeshBuilt recompute normals: %v", err)
	}
	normals := b.Drawables[0].Parts[0].Mesh.Normals
	if len(normals) != 4 {
		t.Fatalf("normals count = %d, want 4", len(normals))
	}
	for i, n := range normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		malnAssertNear(t, "normal length", l, 1.0, 1e-5)
		// The quad is tilted in Y-Z (from y=1.1,z=-0.2 to y=1.9,z=0.5), so normal must have negative Y and positive Z.
		if n.Y >= -0.1 || n.Z <= 0.1 {
			t.Fatalf("normal[%d] did not update to match tilted plane: got %v", i, n)
		}
	}
}

func TestMeshAlignGLBAccessorBoundsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	malnWriteTestGLB(t, inPath, malnMakeTestBuilt())

	opts := MeshAlignOptions{
		Grid:             0.1,
		Axes:             "xyz",
		Mode:             "nearest",
		UVGrid:           1.0 / 32.0,
		Ground:           true,
		RecomputeNormals: true,
	}

	rep1, err := AlignMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("AlignMeshGLB run 1: %v", err)
	}
	rep2, err := AlignMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("AlignMeshGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: %d vs %d bytes", len(b1), len(b2))
	}
	if rep1.BoundsMin != rep2.BoundsMin || rep1.BoundsMax != rep2.BoundsMax ||
		rep1.MaxDisplacement != rep2.MaxDisplacement || rep1.VerticesSnapped != rep2.VerticesSnapped {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	// Verify GLB loads cleanly and POSITION accessor min/max match BoundsMin/BoundsMax.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("loaded GLB has no primitives")
	}

	// Inspect raw GLB JSON chunk for POSITION accessor min/max integrity.
	if len(b1) < 20 {
		t.Fatalf("glb too small: %d bytes", len(b1))
	}
	jsonLen := binary.LittleEndian.Uint32(b1[12:16])
	var rawGLTF struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			Min []float64 `json:"min"`
			Max []float64 `json:"max"`
		} `json:"accessors"`
	}
	if err := json.Unmarshal(b1[20:20+jsonLen], &rawGLTF); err != nil {
		t.Fatalf("unmarshal glb json: %v", err)
	}
	posAccIdx, ok := rawGLTF.Meshes[0].Primitives[0].Attributes["POSITION"]
	if !ok {
		t.Fatalf("POSITION attribute missing")
	}
	acc := rawGLTF.Accessors[posAccIdx]
	if len(acc.Min) != 3 || len(acc.Max) != 3 {
		t.Fatalf("POSITION accessor missing min/max: %+v", acc)
	}
	for axis := range 3 {
		malnAssertNear(t, "accessor.Min", acc.Min[axis], rep1.BoundsMin[axis], 1e-5)
		malnAssertNear(t, "accessor.Max", acc.Max[axis], rep1.BoundsMax[axis], 1e-5)
	}
}

func TestMeshAlignInvalidOptions(t *testing.T) {
	b := malnMakeTestBuilt()

	cases := []struct {
		name string
		opts MeshAlignOptions
	}{
		{"zero grid and uv-grid", MeshAlignOptions{Grid: 0, UVGrid: 0, Axes: "xyz", Mode: "nearest"}},
		{"negative grid", MeshAlignOptions{Grid: -0.1, Axes: "xyz", Mode: "nearest"}},
		{"nan grid", MeshAlignOptions{Grid: math.NaN(), Axes: "xyz", Mode: "nearest"}},
		{"inf grid", MeshAlignOptions{Grid: math.Inf(1), Axes: "xyz", Mode: "nearest"}},
		{"negative uv-grid", MeshAlignOptions{Grid: 0.1, UVGrid: -0.01, Axes: "xyz", Mode: "nearest"}},
		{"nan uv-grid", MeshAlignOptions{Grid: 0.1, UVGrid: math.NaN(), Axes: "xyz", Mode: "nearest"}},
		{"invalid mode", MeshAlignOptions{Grid: 0.1, Axes: "xyz", Mode: "truncate"}},
		{"invalid axis", MeshAlignOptions{Grid: 0.1, Axes: "xyw", Mode: "nearest"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := AlignMeshBuilt(b, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := AlignMeshBuilt(nil, DefaultMeshAlignOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	if _, err := AlignMeshGLB("", "out.glb", DefaultMeshAlignOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := AlignMeshGLB("in.glb", "", DefaultMeshAlignOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func malnAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %v, want %v (tol %v)", label, got, want, tol)
	}
}

func malnAssertVec3Near(t *testing.T, label string, got, want math3d.Vec3, tol float64) {
	t.Helper()
	if math.Abs(float64(got.X-want.X)) > tol ||
		math.Abs(float64(got.Y-want.Y)) > tol ||
		math.Abs(float64(got.Z-want.Z)) > tol {
		t.Fatalf("%s = %v, want %v (tol %v)", label, got, want, tol)
	}
}

func malnAssertMultiple(t *testing.T, label string, val, step, tol float64) {
	t.Helper()
	snapped := math.Round(val/step) * step
	if math.Abs(val-snapped) > tol {
		t.Fatalf("%s = %v is not a multiple of %v (nearest %v)", label, val, step, snapped)
	}
}
