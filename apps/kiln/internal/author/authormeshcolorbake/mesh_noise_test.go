package authormeshcolorbake

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mnoiTestSubdividedCube(t *testing.T, levels int) render3d.Mesh {
	t.Helper()
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	// Grounded unit cube: X,Z in [-0.5, 0.5], Y in [0, 1].
	// Each face has its own vertices and UVs, creating coincident UV/normal seams along all 12 edges.
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: 0.5, Y: 1, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 0, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: -0.5, Y: 0, Z: 0.5}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	base := render3d.Mesh{}
	for _, f := range faces {
		v0 := uint32(len(base.Positions))
		for i := range 4 {
			base.Positions = append(base.Positions, f.p[i])
			base.Normals = append(base.Normals, f.n)
			base.UVs = append(base.UVs, uvs[i])
		}
		base.Indices = append(base.Indices, v0, v0+1, v0+2, v0, v0+2, v0+3)
	}
	if levels <= 0 {
		return base
	}
	sub, _, err := authormeshdecimate.SubdivMesh(base, authormeshdecimate.SubdivOptions{
		Scheme:      authormeshdecimate.SubdivSimple,
		Levels:      levels,
		KeepNormals: true,
	})
	if err != nil {
		t.Fatalf("subdivide test cube: %v", err)
	}
	return sub
}

func mnoiTestBuiltFromMesh(m render3d.Mesh) *scenemodel.Built {
	n := scene3d.NewNode("cube")
	d := &scenemodel.Drawable{
		Node: n,
		Parts: []scenemodel.Part{
			{
				Mesh:     m,
				Material: scenemodel.Material{Roughness: 0.7},
			},
		},
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
	}
}

func TestMeshNoiseParseAndList(t *testing.T) {
	types := ListMeshNoiseTypes()
	if len(types) != 4 {
		t.Fatalf("expected 4 noise types, got %d", len(types))
	}
	for _, nt := range types {
		got, err := ParseMeshNoiseType(string(nt))
		if err != nil || got != nt {
			t.Fatalf("ParseMeshNoiseType(%q) = (%q, %v)", nt, got, err)
		}
	}
	if _, err := ParseMeshNoiseType("simplex"); err == nil {
		t.Fatalf("expected error for unknown noise type")
	}

	axes := ListMeshNoiseAxes()
	if len(axes) != 5 {
		t.Fatalf("expected 5 noise axes, got %d", len(axes))
	}
	for _, ax := range axes {
		got, err := ParseMeshNoiseAxis(string(ax))
		if err != nil || got != ax {
			t.Fatalf("ParseMeshNoiseAxis(%q) = (%q, %v)", ax, got, err)
		}
	}
	if _, err := ParseMeshNoiseAxis("tangent"); err == nil {
		t.Fatalf("expected error for unknown axis")
	}
}

func TestMeshNoiseAllTypesAndAxes(t *testing.T) {
	baseCube := mnoiTestSubdividedCube(t, 2)

	for _, nt := range ListMeshNoiseTypes() {
		for _, ax := range ListMeshNoiseAxes() {
			t.Run(string(nt)+"_"+string(ax), func(t *testing.T) {
				b := mnoiTestBuiltFromMesh(scenecore2.CloneMesh(baseCube))
				opts := DefaultMeshNoiseOptions()
				opts.Type = nt
				opts.Axis = ax
				opts.Amplitude = 0.08
				opts.Frequency = 2.5
				opts.Octaves = 4
				opts.Seed = 7

				rep, err := ApplyMeshNoiseBuilt(b, opts)
				if err != nil {
					t.Fatalf("ApplyMeshNoiseBuilt: %v", err)
				}
				if rep.Vertices != len(baseCube.Positions) {
					t.Fatalf("vertices mismatch: got %d, want %d", rep.Vertices, len(baseCube.Positions))
				}
				if rep.Triangles != len(baseCube.Indices)/3 {
					t.Fatalf("triangles mismatch: got %d, want %d", rep.Triangles, len(baseCube.Indices)/3)
				}
				if rep.MaxDisp <= 1e-4 {
					t.Fatalf("expected non-trivial displacement, got maxDisp=%v", rep.MaxDisp)
				}
				if rep.MaxDisp > opts.Amplitude+1e-4 {
					t.Fatalf("maxDisp %v exceeded amplitude %v", rep.MaxDisp, opts.Amplitude)
				}
				if rep.MeanDisp <= 0 || rep.MeanDisp > rep.MaxDisp+1e-9 {
					t.Fatalf("invalid meanDisp=%v vs maxDisp=%v", rep.MeanDisp, rep.MaxDisp)
				}

				// Verify axis-locked displacement when ax is x, y, or z.
				gotPos := b.Drawables[0].Parts[0].Mesh.Positions
				for i, p := range gotPos {
					o := baseCube.Positions[i]
					switch ax {
					case MeshNoiseAxisX:
						if p.Y != o.Y || p.Z != o.Z {
							t.Fatalf("axis x modified Y/Z at v%d: %v -> %v", i, o, p)
						}
					case MeshNoiseAxisY:
						if p.X != o.X || p.Z != o.Z {
							t.Fatalf("axis y modified X/Z at v%d: %v -> %v", i, o, p)
						}
					case MeshNoiseAxisZ:
						if p.X != o.X || p.Y != o.Y {
							t.Fatalf("axis z modified X/Y at v%d: %v -> %v", i, o, p)
						}
					}
				}

				// Verify unit normals and tangents were recalculated.
				gotNorms := b.Drawables[0].Parts[0].Mesh.Normals
				if len(gotNorms) != len(gotPos) {
					t.Fatalf("normals count %d != positions %d", len(gotNorms), len(gotPos))
				}
				for i, n := range gotNorms {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("non-unit normal at v%d: len=%v", i, l)
					}
				}
			})
		}
	}
}

func TestMeshNoiseAmplitudeZeroIdentity(t *testing.T) {
	baseCube := mnoiTestSubdividedCube(t, 2)
	b := mnoiTestBuiltFromMesh(scenecore2.CloneMesh(baseCube))

	opts := MeshNoiseOptions{
		Type:             MeshNoiseTypeFBM,
		Axis:             MeshNoiseAxisNormal,
		Amplitude:        0,
		Frequency:        2.0,
		Octaves:          4,
		Seed:             1,
		RecalcNormals:    false,
		RecalcNormalsSet: true,
	}
	rep, err := ApplyMeshNoiseBuilt(b, opts)
	if err != nil {
		t.Fatalf("ApplyMeshNoiseBuilt(amp=0): %v", err)
	}
	if rep.MeanDisp != 0 || rep.MaxDisp != 0 {
		t.Fatalf("expected zero displacement for amp=0, got mean=%v max=%v", rep.MeanDisp, rep.MaxDisp)
	}
	if rep.BoundsBefore != rep.BoundsAfter {
		t.Fatalf("bounds changed for amp=0: before=%v after=%v", rep.BoundsBefore, rep.BoundsAfter)
	}
	got := b.Drawables[0].Parts[0].Mesh
	for i := range baseCube.Positions {
		if got.Positions[i] != baseCube.Positions[i] {
			t.Fatalf("position[%d] changed: %v -> %v", i, baseCube.Positions[i], got.Positions[i])
		}
		if got.Normals[i] != baseCube.Normals[i] {
			t.Fatalf("normal[%d] changed when RecalcNormals=false", i)
		}
	}
}

func TestMeshNoiseUVSeamWatertight(t *testing.T) {
	baseCube := mnoiTestSubdividedCube(t, 2)

	// Record all coincident vertex groups before displacement.
	groups := make(map[mnoiPosKey][]int)
	for i, p := range baseCube.Positions {
		k := mnoiQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		groups[k] = append(groups[k], i)
	}
	seamGroups := 0
	for _, idxs := range groups {
		if len(idxs) > 1 {
			seamGroups++
		}
	}
	if seamGroups == 0 {
		t.Fatalf("expected subdivided cube to have coincident UV-seam vertices")
	}

	for _, nt := range ListMeshNoiseTypes() {
		b := mnoiTestBuiltFromMesh(scenecore2.CloneMesh(baseCube))
		opts := DefaultMeshNoiseOptions()
		opts.Type = nt
		opts.Axis = MeshNoiseAxisNormal
		opts.Amplitude = 0.1
		opts.Frequency = 3.0
		opts.Seed = 42

		if _, err := ApplyMeshNoiseBuilt(b, opts); err != nil {
			t.Fatalf("ApplyMeshNoiseBuilt(%s): %v", nt, err)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		for _, idxs := range groups {
			if len(idxs) < 2 {
				continue
			}
			p0 := pos[idxs[0]]
			for _, idx := range idxs[1:] {
				pi := pos[idx]
				dx := float64(pi.X - p0.X)
				dy := float64(pi.Y - p0.Y)
				dz := float64(pi.Z - p0.Z)
				if d := math.Sqrt(dx*dx + dy*dy + dz*dz); d > 1e-6 {
					t.Fatalf("noise %s tore UV seam between v%d and v%d: dist=%v (%v vs %v)", nt, idxs[0], idx, d, p0, pi)
				}
			}
		}
	}
}

func TestMeshNoisePinBottom(t *testing.T) {
	baseCube := mnoiTestSubdividedCube(t, 2)
	b := mnoiTestBuiltFromMesh(scenecore2.CloneMesh(baseCube))

	opts := DefaultMeshNoiseOptions()
	opts.Type = MeshNoiseTypeRidged
	opts.Axis = MeshNoiseAxisNormal
	opts.Amplitude = 0.12
	opts.Frequency = 2.5
	opts.PinBottom = true
	opts.PinMargin = 0.2
	opts.Seed = 11

	rep, err := ApplyMeshNoiseBuilt(b, opts)
	if err != nil {
		t.Fatalf("ApplyMeshNoiseBuilt(pin-bottom): %v", err)
	}
	if math.Abs(rep.BoundsAfter[0][1]-rep.BoundsBefore[0][1]) > 1e-6 {
		t.Fatalf("pin-bottom altered minY: before=%v after=%v", rep.BoundsBefore[0][1], rep.BoundsAfter[0][1])
	}

	gotPos := b.Drawables[0].Parts[0].Mesh.Positions
	pinnedCount := 0
	topMoved := 0
	for i, orig := range baseCube.Positions {
		cur := gotPos[i]
		if orig.Y == 0 {
			pinnedCount++
			if cur != orig {
				t.Fatalf("bottom vertex %d moved despite pin-bottom: %v -> %v", i, orig, cur)
			}
		} else if orig.Y >= 0.5 && cur != orig {
			topMoved++
		}
	}
	if pinnedCount == 0 {
		t.Fatalf("expected bottom vertices at y=0")
	}
	if topMoved == 0 {
		t.Fatalf("expected upper vertices to displace")
	}
}

func TestMeshNoiseDifferentSeeds(t *testing.T) {
	baseCube := mnoiTestSubdividedCube(t, 2)

	b1 := mnoiTestBuiltFromMesh(scenecore2.CloneMesh(baseCube))
	opts1 := DefaultMeshNoiseOptions()
	opts1.Seed = 1
	if _, err := ApplyMeshNoiseBuilt(b1, opts1); err != nil {
		t.Fatalf("seed 1: %v", err)
	}

	b2 := mnoiTestBuiltFromMesh(scenecore2.CloneMesh(baseCube))
	opts2 := DefaultMeshNoiseOptions()
	opts2.Seed = 99
	if _, err := ApplyMeshNoiseBuilt(b2, opts2); err != nil {
		t.Fatalf("seed 99: %v", err)
	}

	p1 := b1.Drawables[0].Parts[0].Mesh.Positions
	p2 := b2.Drawables[0].Parts[0].Mesh.Positions
	diffs := 0
	for i := range p1 {
		if p1[i] != p2[i] {
			diffs++
		}
	}
	if diffs == 0 {
		t.Fatalf("expected different seeds to produce different geometry")
	}
}

func TestMeshNoiseValidationErrors(t *testing.T) {
	b := mnoiTestBuiltFromMesh(mnoiTestSubdividedCube(t, 1))
	cases := []MeshNoiseOptions{
		{Type: "bogus"},
		{Axis: "bogus"},
		{Amplitude: -0.1},
		{Amplitude: math.NaN()},
		{Frequency: -1},
		{Octaves: 9},
		{PinMargin: 0.001},
		{PinMargin: 0.9},
	}
	for i, tc := range cases {
		if _, err := ApplyMeshNoiseBuilt(b, tc); err == nil {
			t.Fatalf("case %d (%+v): expected validation error, got nil", i, tc)
		}
	}
	if _, err := ApplyMeshNoiseBuilt(nil, DefaultMeshNoiseOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
}
