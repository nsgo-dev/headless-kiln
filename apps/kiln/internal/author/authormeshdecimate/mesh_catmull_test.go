package authormeshdecimate

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestSubdivLimitSameSizeAtEveryLevel checks the cube's limit surface against the positions its Catmull-Clark limit masks give by hand: a corner of the unit cube half way in, a face's centre at 7/9 of the way (the mask of a quad's centre over its two rings), whatever the level.
func TestSubdivLimitSameSizeAtEveryLevel(t *testing.T) {
	for _, levels := range []int{1, 2, 3, 6} {
		m, rep, err := SubdivMesh(markCube(), SubdivOptions{Scheme: SubdivCatmull, Levels: levels, CreaseAngleDeg: 180, Limit: true})
		if err != nil {
			t.Fatal(err)
		}
		if want := 12 << (2 * levels); !rep.Limit || rep.After.Triangles != want {
			t.Fatalf("level %d: report %+v, want %d triangles", levels, rep, want)
		}
		if p := m.Positions[6]; math.Abs(float64(p.X)-0.25) > 1e-7 || p.X != p.Y || p.Y != p.Z {
			t.Errorf("level %d: corner at %v, want (0.25, 0.25, 0.25)", levels, p)
		}
		// The face centre is refined once to sit among four quads: 16/36 of itself, 4/36 of its four edge points and 1/36 of its four corners.
		want := float32((16*0.5 + 4*4*0.375 + 4*(5.0/18)) / 36)
		if hi := m.Bounds().Max.X; math.Abs(float64(hi-want)) > 1e-7 {
			t.Errorf("level %d: reaches %v, want %v", levels, hi, want)
		}
	}
}

// TestSubdivUsesFaces checks that the polygons a mesh keeps are subdivided rather than quads guessed from its triangles: a bent quad, which no coplanar pair gives, and a pentagon.
func TestSubdivUsesFaces(t *testing.T) {
	pos := [][3]float32{{0, 0, 0}, {1, 0, 0}, {1, 1, 0.6}, {0, 1, 0}, {2, 0, 0}, {2.5, 0.5, 0}, {2, 1, 0}}
	m := render3d.Mesh{Indices: []uint32{0, 1, 2, 0, 2, 3, 1, 4, 5, 1, 5, 6, 1, 6, 2}}
	for _, p := range pos {
		m.Positions = append(m.Positions, math3d.Vec3{X: p[0], Y: p[1], Z: p[2]})
	}
	opts := SubdivOptions{Scheme: SubdivCatmull, Levels: 1, CreaseAngleDeg: 20}
	guessed, _, err := SubdivMesh(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	m.Faces = []uint32{4, 5}
	exact, rep, err := SubdivMesh(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	// A quad makes four quads and a pentagon five. The diagonals bend by more than the crease angle but are no edges.
	if n := len(exact.Indices) / 3; n != 18 || rep.CreaseEdgeCount != 1 {
		t.Errorf("%d triangles and %d creases, want 18 and the shared edge (%d triangles guessed)", n, rep.CreaseEdgeCount, len(guessed.Indices)/3)
	}
	if len(guessed.Indices) == len(exact.Indices) {
		t.Error("the guess finds the file's polygons, so this no longer tests them")
	}
	if !slices.Equal(exact.Faces, slices.Repeat([]uint32{4}, 9)) {
		t.Errorf("faces %v, want nine quads", exact.Faces)
	}
	opts.Scheme = SubdivSimple
	simple, _, err := SubdivMesh(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	places := map[math3d.Vec3]bool{}
	for _, p := range simple.Positions {
		places[p] = true
	}
	if !slices.Equal(simple.Faces, slices.Repeat([]uint32{4}, 9)) || len(places) != 7+8+2 {
		t.Errorf("simple: faces %v between %d points, want nine quads between 17", simple.Faces, len(places))
	}
	opts.Scheme = SubdivPoke
	poked, _, err := SubdivMesh(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	if poked.Faces != nil || len(poked.Indices) != 3*9 {
		t.Errorf("poke: faces %v and %d triangles, want 9 triangles", poked.Faces, len(poked.Indices)/3)
	}
}

// TestSmoothNormalsMatchWeighted checks the single pass over the triangles against the general normals on a closed surface, and that surfaces whose fans meet at a point are told apart.
func TestSmoothNormalsMatchWeighted(t *testing.T) {
	m, _, err := SubdivMesh(markCube(), SubdivOptions{Scheme: SubdivCatmull, Levels: 3, CreaseAngleDeg: 180, Limit: true})
	if err != nil {
		t.Fatal(err)
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	authorseamrepair.ComputeWeightedNormals(&sm, 180, authormeshchair.SeamWeightArea, 1)
	for i, n := range m.Normals {
		if d := n.Sub(sm.Normals[i]).Len(); d > 1e-6 {
			t.Fatalf("normal %d is %v, want %v", i, n, sm.Normals[i])
		}
	}
	for name, c := range map[string]struct {
		faces polyFaces
		want  bool
	}{
		"strip":      {polyFaces{offsets: []int32{0, 3, 6}, pids: []int32{0, 1, 2, 2, 1, 3}}, true},
		"bow tie":    {polyFaces{offsets: []int32{0, 3, 6}, pids: []int32{0, 1, 2, 2, 3, 4}}, false},
		"three wide": {polyFaces{offsets: []int32{0, 3, 6, 9}, pids: []int32{0, 1, 2, 1, 0, 3, 0, 1, 4}}, false},
		"closed":     {polyFaces{offsets: []int32{0, 3, 6, 9, 12}, pids: []int32{0, 1, 2, 0, 2, 3, 0, 3, 1, 1, 3, 2}}, true},
	} {
		if got := c.faces.oneFan(); got != c.want {
			t.Errorf("%s: one fan %v, want %v", name, got, c.want)
		}
	}
}

func TestSubdivRefusesHugeMeshes(t *testing.T) {
	m := markCube()
	idx := m.Indices
	for len(m.Indices) < 3*20000 {
		m.Indices = append(m.Indices, idx...)
	}
	for _, scheme := range []SubdivScheme{SubdivLoop, SubdivSimple, SubdivCatmull} {
		if _, _, err := SubdivMesh(m, SubdivOptions{Scheme: scheme, Levels: 6, CreaseAngleDeg: 180}); err == nil {
			t.Errorf("%s: no error for 80 million triangles", scheme)
		}
	}
}
