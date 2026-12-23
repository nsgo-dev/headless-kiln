package blendgen

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// booleanGolden is what testdata/gen/make_boolean.py records of each mesh Blender 5.2 evaluates through a Boolean: its counts, bounds, volume and material slots; each vertex's position, f attribute and G weight; each face's ff attribute, which names its source face, slot and flatness; each corner's ff, position, UV, fc attribute and colour; and the seam edges' ends.
type booleanGolden map[string]struct {
	Vertices, Edges, Faces int
	Volume                 float64
	Lo, Hi                 [3]float64
	Slots                  []string
	Verts                  [][5]float64
	Faces2                 [][3]float64
	Corners                [][11]float64
	Seams                  [][6]float64
}

// booleanLoose are the fixtures kiln matches less closely: a face split around a hole, which Blender splits from vertices it adds where its own triangulation crosses the hole and kiln from others, so that some of Blender's vertices are elsewhere in kiln's (as many as moved, their corners unchecked); and an operand whose own modifiers bend its faces, whose cut lies as close to Blender's as kiln's evaluation of those modifiers does (volume and corner values within the bounds given).
var booleanLoose = map[string]struct {
	moved          int
	volume, corner float64
}{
	"Collection":       {moved: 2},
	"CollectionUnion":  {moved: 2},
	"OperandModifiers": {volume: 1e-4, corner: 3e-4},
}

// TestBooleanMatchesBlender holds the Boolean modifier to the meshes Blender evaluates: vertex, edge and face counts exactly; bounds within 1e-5 and volume within 1e-6 relative; material slots; and by position, as kiln orders elements its own way, each vertex's attribute and weight, each source face's slot and flatness, each corner's UV, attribute and colour within 1e-4 (but those of an operand's n-gon kept whole, whose values Blender takes out of order) and the seams, as loosely as booleanLoose allows for its fixtures.
func TestBooleanMatchesBlender(t *testing.T) {
	f, err := os.Open("testdata/boolean_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var want booleanGolden
	if err := json.NewDecoder(zr).Decode(&want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/boolean_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	var evaluate func(o *blend.Object) (*blend.Mesh, error)
	evaluate = func(o *blend.Object) (*blend.Mesh, error) {
		m := o.Mesh
		for _, md := range o.Modifiers {
			md.Evaluate = func(x *blend.Object) *blend.Mesh {
				out, err := evaluate(x)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			var err error
			if m, err = Modifiers[md.Kind](o, m, md); err != nil {
				return nil, err
			}
		}
		return m, nil
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
				t.Errorf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			for _, p := range m.Positions {
				for a := range 3 {
					lo[a], hi[a] = min(lo[a], float64(p[a])), max(hi[a], float64(p[a]))
				}
			}
			if dist3(lo, w.Lo) > 1e-5 || dist3(hi, w.Hi) > 1e-5 {
				t.Errorf("bounds %v %v, want %v %v", lo, hi, w.Lo, w.Hi)
			}
			loose := booleanLoose[o.Name]
			volTol, cornerTol := max(loose.volume, 1e-6), max(loose.corner, 1e-4)
			if v := meshVolume(m); math.Abs(v-w.Volume) > volTol*math.Abs(w.Volume) {
				t.Errorf("volume %v, want %v", v, w.Volume)
			}
			var slots []string
			for _, mt := range o.SlotMaterials(m.Materials) {
				name := ""
				if mt != nil {
					name = mt.Name
				}
				slots = append(slots, name)
			}
			if !slices.Equal(slots, w.Slots) {
				t.Errorf("slots %v, want %v", slots, w.Slots)
			}
			pos := func(v int32) [3]float64 { return f64(m.Positions[v]) }
			vertexAt := func(p [3]float64) int32 {
				for v := range m.Positions {
					if dist3(pos(int32(v)), p) <= 1e-4 {
						return int32(v)
					}
				}
				return -1
			}
			fv, ff, fc := attributeValues(m, "f"), attributeValues(m, "ff"), attributeValues(m, "fc")
			uv, col := attributeValues(m, m.UVs[0].Name), attributeValues(m, "Col")
			g := slices.Index(m.VertexGroups, "G")
			var moved [][3]float64
			for _, x := range w.Verts {
				v := vertexAt([3]float64{x[0], x[1], x[2]})
				if v < 0 && len(moved) < loose.moved {
					moved = append(moved, [3]float64{x[0], x[1], x[2]})
					t.Logf("Blender's vertex at %v is elsewhere in kiln's", x[:3])
					continue
				}
				if v < 0 {
					near, best := int32(-1), math.Inf(1)
					for u := range m.Positions {
						if d := dist3(pos(int32(u)), [3]float64{x[0], x[1], x[2]}); d < best {
							near, best = int32(u), d
						}
					}
					t.Errorf("no vertex at %v; the nearest, %v, is %.3g away", x[:3], m.Positions[near], best)
					continue
				}
				weight := 0.0
				for _, wt := range m.Weights[v] {
					if wt.Group == g {
						weight = float64(wt.Weight)
					}
				}
				if math.Abs(fv[v]-x[3]) > 1e-4 || math.Abs(weight-x[4]) > 1e-4 {
					t.Errorf("vertex at %v has f %v and weight %v, want %v and %v", x[:3], fv[v], weight, x[3], x[4])
				}
			}
			faces := map[float64][3]float64{}
			for _, x := range w.Faces2 {
				faces[x[0]] = x
			}
			for fi := range m.Faces() {
				x, ok := faces[ff[fi]]
				if !ok {
					t.Errorf("face %d has source %v, which Blender keeps none of", fi, ff[fi])
					continue
				}
				if mi, flat := float64(at(m.MaterialIndex, fi)), at(m.SharpFaces, fi); mi != x[1] || flat != (x[2] == 1) {
					t.Errorf("face %d from %v has slot %v and flat %v, want %v and %v", fi, ff[fi], mi, flat, x[1], x[2] == 1)
				}
			}
			for _, x := range w.Corners {
				p := [3]float64{x[1], x[2], x[3]}
				if slices.ContainsFunc(moved, func(q [3]float64) bool { return dist3(p, q) <= 1e-4 }) {
					continue
				}
				c := -1
				for fi := range m.Faces() {
					if ff[fi] != x[0] {
						continue
					}
					a, b := m.Face(fi)
					for k := a; k < b; k++ {
						if dist3(pos(m.CornerVerts[k]), p) <= 1e-4 {
							c = k
						}
					}
				}
				if c < 0 {
					var from []float64
					for fi := range m.Faces() {
						a, b := m.Face(fi)
						for k := a; k < b; k++ {
							if dist3(pos(m.CornerVerts[k]), p) <= 1e-4 {
								from = append(from, ff[fi])
							}
						}
					}
					t.Errorf("no corner of a face from %v at %v, only of faces from %v", x[0], p, from)
					continue
				}
				got := []float64{uv[2*c], uv[2*c+1], fc[c], col[4*c], col[4*c+1], col[4*c+2], col[4*c+3]}
				same := func(want []float64) bool {
					for k, v := range got {
						if math.Abs(v-want[k]) > cornerTol+3e-7*math.Abs(want[k]) {
							return false
						}
					}
					return true
				}
				if same(x[4:]) {
					continue
				}
				// Blender gives the corners of an operand's n-gon it keeps whole values from other corners of the face, out of order; kiln keeps each corner's own.
				if a, b := m.Face(faceOf(m.FaceOffsets, int32(c))); b-a > 4 && x[0] >= 1000 {
					continue
				}
				t.Errorf("corner of a face from %v at %v has %v, want %v", x[0], p, got, x[4:])
			}
			seams := 0
			for e, ev := range m.Edges {
				if !at(m.Seams, e) {
					continue
				}
				seams++
				a, b := pos(ev[0]), pos(ev[1])
				if !slices.ContainsFunc(w.Seams, func(s [6]float64) bool {
					p, q := [3]float64{s[0], s[1], s[2]}, [3]float64{s[3], s[4], s[5]}
					return dist3(a, p) <= 1e-4 && dist3(b, q) <= 1e-4 || dist3(a, q) <= 1e-4 && dist3(b, p) <= 1e-4
				}) {
					t.Errorf("edge %v %v is a seam, which Blender's is not", a, b)
				}
			}
			if seams != len(w.Seams) {
				t.Errorf("%d seams, want %d", seams, len(w.Seams))
			}
		})
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d of the %d objects golden records", seen, len(want))
	}
}

// meshVolume is the signed volume m's faces enclose, each fanned from its first corner.
func meshVolume(m *blend.Mesh) float64 {
	v := 0.0
	for f := range m.Faces() {
		a, b := m.Face(f)
		p0 := f64(m.Positions[m.CornerVerts[a]])
		for c := a + 1; c+1 < b; c++ {
			v += dot3(p0, cross3(f64(m.Positions[m.CornerVerts[c]]), f64(m.Positions[m.CornerVerts[c+1]]))) / 6
		}
	}
	return v
}
