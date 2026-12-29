package authorwinding

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// box returns a box at x whose faces have their own vertices; inward turns its normals inwards, and wrong lists the faces wound against their normals.
func box(x float32, inward bool, wrong ...int) (positions, normals []math3d.Vec3, indices []uint32) {
	axis := [3]math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}}
	for face := range 6 {
		n, u, v := axis[face/2], axis[(face/2+1)%3], axis[(face/2+2)%3]
		if face%2 == 1 {
			n, u, v = n.Scale(-1), v, u
		}
		c := math3d.Vec3{X: x + 0.5, Y: 0.5, Z: 0.5}.Add(n.Scale(0.5))
		first := uint32(len(positions))
		for _, s := range [4][2]float32{{-0.5, -0.5}, {0.5, -0.5}, {0.5, 0.5}, {-0.5, 0.5}} {
			positions = append(positions, c.Add(u.Scale(s[0])).Add(v.Scale(s[1])))
			if inward {
				normals = append(normals, n.Scale(-1))
			} else {
				normals = append(normals, n)
			}
		}
		quad := []uint32{first, first + 1, first + 2, first, first + 2, first + 3}
		if inward != slices.Contains(wrong, face) {
			quad = []uint32{first, first + 2, first + 1, first, first + 3, first + 2}
		}
		indices = append(indices, quad...)
	}
	return positions, normals, indices
}

func TestFaceOutward(t *testing.T) {
	wantPositions, wantNormals, want := box(0, false)
	for name, c := range map[string]struct {
		inward bool
		wrong  []int
	}{
		"right already":         {},
		"faces against normals": {wrong: []int{1, 4}},
		"inside out":            {inward: true},
		"normals inwards":       {inward: true, wrong: []int{0, 1, 2, 3, 4, 5}},
		"ends right, sides not": {inward: true, wrong: []int{2, 3, 4, 5}},
		"wound both ways":       {inward: true, wrong: []int{2, 3}},
	} {
		positions, normals, indices := box(0, c.inward, c.wrong...)
		got := FaceOutward(positions, normals, indices)
		if !slices.Equal(got, want) || !slices.Equal(normals, wantNormals) || !slices.Equal(positions, wantPositions) {
			t.Errorf("%s: indices %v normals %v, want %v %v", name, got, normals, want, wantNormals)
		}
	}
}

func TestFaceOutwardTouchingBoxes(t *testing.T) {
	positions, normals, want := box(0, false)
	p, n, i := box(1, false)
	for _, v := range i {
		want = append(want, v+uint32(len(positions)))
	}
	wantNormals := append(slices.Clone(normals), n...)
	_, _, indices := box(0, false)
	p, n, i = box(1, true)
	for _, v := range i {
		indices = append(indices, v+uint32(len(positions)))
	}
	normals = append(normals, n...)
	if indices = FaceOutward(append(positions, p...), normals, indices); !slices.Equal(indices, want) || !slices.Equal(normals, wantNormals) {
		t.Errorf("indices %v normals %v, want %v %v", indices, normals, want, wantNormals)
	}
}

func TestFaceOutwardKeepsSheets(t *testing.T) {
	positions, normals, indices := box(0, true)
	open := slices.Clone(indices[6:]) // without its first side
	if got := FaceOutward(positions, slices.Clone(normals), slices.Clone(open)); !slices.Equal(got, open) {
		t.Errorf("an open box seen from inside changed: %v", got)
	}
}

// TestFaceOutwardWindsSheetsAlike turns a plate, a profile revolved without closing it, whose rim shares its normals with the wide faces under it, so that they point away from the narrow faces on top of the rim.
func TestFaceOutwardWindsSheetsAlike(t *testing.T) {
	const segs = 12
	profile := [][2]float64{{0.7, 0}, {1, 0.02}, {0.94, 0.022}, {0.1, 0.01}} // from under the plate out over its rim to its middle
	var positions, normals []math3d.Vec3
	for i, p := range profile {
		before, after := profile[max(i-1, 0)], profile[min(i+1, len(profile)-1)]
		out, up := float32(after[1]-before[1]), float32(before[0]-after[0])
		for s := range segs {
			sin, cos := math.Sincos(2 * math.Pi * float64(s) / segs)
			positions = append(positions, math3d.Vec3{X: float32(p[0] * cos), Y: float32(p[1]), Z: float32(p[0] * sin)})
			normals = append(normals, math3d.Vec3{X: out * float32(cos), Y: up, Z: out * float32(sin)}.Norm())
		}
	}
	var want []uint32
	for r := range uint32(len(profile) - 1) {
		for s := range uint32(segs) {
			a, b, c, d := r*segs+s, r*segs+(s+1)%segs, (r+1)*segs+(s+1)%segs, (r+1)*segs+s
			want = append(want, a, d, c, a, c, b)
		}
	}
	against := 0
	for i := 0; i < len(want); i += 3 {
		tri := want[i : i+3]
		if faceNormal(positions, tri).Dot(normals[tri[0]].Add(normals[tri[1]]).Add(normals[tri[2]])) < 0 {
			against++
		}
	}
	if against == 0 {
		t.Fatal("no face of the plate is against its normals")
	}
	wantNormals := slices.Clone(normals)
	for name, indices := range map[string][]uint32{"right already": slices.Clone(want), "inside out": slices.Clone(want), "wound both ways": slices.Clone(want)} {
		for i := 0; i < len(indices); i += 3 {
			if name == "inside out" || name == "wound both ways" && i%2 == 1 {
				indices[i+1], indices[i+2] = indices[i+2], indices[i+1]
			}
		}
		if got := FaceOutward(positions, normals, indices); !slices.Equal(got, want) || !slices.Equal(normals, wantNormals) {
			t.Errorf("%s: indices %v normals %v, want %v %v", name, got, normals, want, wantNormals)
		}
	}
}

// TestFaceOutwardTurnsStrayNormals closes the end of an open box with a face that is wound into it and has normals to match.
func TestFaceOutwardTurnsStrayNormals(t *testing.T) {
	positions, wantNormals, want := box(0, false)
	normals := slices.Clone(wantNormals)
	for v := 8; v < 12; v++ { // of the third side
		normals[v] = normals[v].Scale(-1)
	}
	want = want[6:]
	indices := slices.Clone(want)
	for i := 6; i < 12; i += 3 {
		indices[i+1], indices[i+2] = indices[i+2], indices[i+1]
	}
	if got := FaceOutward(positions, normals, indices); !slices.Equal(got, want) || !slices.Equal(normals, wantNormals) {
		t.Errorf("indices %v normals %v, want %v %v", got, normals, want, wantNormals)
	}
}

// TestFaceOutwardKeepsFins stands a fin that faces to the right on a deck: which side the fin is seen from does not follow from the deck.
func TestFaceOutwardKeepsFins(t *testing.T) {
	quad := func(a, b, c, d math3d.Vec3) []math3d.Vec3 { return []math3d.Vec3{a, b, c, d} }
	up, right := math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}
	positions := slices.Concat(
		quad(math3d.Vec3{X: -1, Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{}, math3d.Vec3{X: -1}),
		quad(math3d.Vec3{Z: 1}, math3d.Vec3{}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1, Z: 1}),
		quad(math3d.Vec3{Z: 1}, math3d.Vec3{X: 1, Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{}),
	)
	normals := []math3d.Vec3{up, up, up, up, right, right, right, right, up, up, up, up}
	want := []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7, 8, 9, 10, 8, 10, 11}
	if got := FaceOutward(positions, normals, slices.Clone(want)); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestWithAreaKeepsLathesClosed revolves profiles that meet the axis the way the generators do, with quads throughout: the triangles that go are those at the poles, and what stays is still closed.
func TestWithAreaKeepsLathesClosed(t *testing.T) {
	const segs = 12
	for name, profile := range map[string][][2]float64{
		"cone":        {{0, 0}, {1, 0}, {0, 2}},
		"sphere":      {{0, -1}, {0.7, -0.7}, {1, 0}, {0.7, 0.7}, {0, 1}},
		"pole beside": {{1e-7, -1}, {1, 0}, {1e-7, 1}}, // as sin(pi) of a radius
	} {
		var positions []math3d.Vec3
		var indices []uint32
		for _, p := range profile {
			for s := range segs + 1 {
				sin, cos := math.Sincos(2 * math.Pi * float64(s) / segs)
				positions = append(positions, math3d.Vec3{X: float32(p[0] * cos), Y: float32(p[1]), Z: float32(p[0] * sin)})
			}
		}
		for r := range uint32(len(profile) - 1) {
			for s := range uint32(segs) {
				a, b := r*(segs+1)+s, (r+1)*(segs+1)+s
				indices = append(indices, a, b, b+1, a, b+1, a+1)
			}
		}
		before := slices.Clone(indices)
		got := WithArea(positions, indices)
		if !slices.Equal(indices, before) {
			t.Errorf("%s: the indices passed in changed", name)
		}
		if want := len(indices)/3 - 2*segs; len(got)/3 != want {
			t.Errorf("%s: %d triangles, want %d", name, len(got)/3, want)
		}
		if again := WithArea(positions, got); !slices.Equal(again, got) {
			t.Errorf("%s: %d triangles go only the second time", name, (len(got)-len(again))/3)
		}
		// In their order: got is indices with triangles left out.
		at := 0
		for i := 0; i < len(got); i += 3 {
			for at < len(indices) && !slices.Equal(indices[at:at+3], got[i:i+3]) {
				at += 3
			}
			if at == len(indices) {
				t.Fatalf("%s: triangle %v is out of order", name, got[i:i+3])
			}
			at += 3
		}
		for i, b := range neighbours(positions, got, false) {
			if b < 0 {
				t.Errorf("%s: edge %d of triangle %d is open", name, i%3, i/3)
			}
		}
	}
}

func TestFaceOutwardLeavesOutFlatTriangles(t *testing.T) {
	positions, normals, want := box(0, false)
	flat := []uint32{0, 0, 1, 0, 1, 1} // two corners at one place, and the third on their line
	indices := append(slices.Clone(want), flat...)
	if got := FaceOutward(positions, normals, slices.Clone(indices)); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := FaceOutward(positions, nil, slices.Clone(indices)); !slices.Equal(got, want) {
		t.Errorf("without normals: got %v, want %v", got, want)
	}
}
