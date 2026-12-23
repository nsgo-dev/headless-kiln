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

// skinGolden is what testdata/gen/make_skin.py records of each mesh Blender 5.2 skins: its counts, positions, faces, enclosed volume and shading.
type skinGolden struct {
	Vertices, Edges, Faces int
	Volume                 float64
	Smooth                 bool
	Positions              [][3]float64
	Polygons               [][]int32
}

// TestSkinMatchesBlender holds the Skin modifier to the meshes Blender evaluates: for chains, loops, roots and loose vertices the counts exactly, each of Blender's vertices within 1e-4 of one of kiln's, each of its faces one of kiln's, wound the same way from the same corner, the enclosed volume within 1e-5 relative of Blender's faces measured the same way and the shading; for branches, branches of four whose rings' corners merge among them, whose hulls kiln may cut along other diagonals, the counts, each of Blender's vertices, a closed mesh and the volume within 1%, or where branch smoothing moves them, a closed mesh enclosing a volume within 30% of Blender's; and a part without a root an error.
func TestSkinMatchesBlender(t *testing.T) {
	f, err := os.Open("testdata/skin_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(zr).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	var near, approx, unsupported []string
	if err := json.Unmarshal(raw["near"], &near); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw["approx"], &approx); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw["unsupported"], &unsupported); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/skin_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		r, ok := raw[o.Name]
		if !ok && !slices.Contains(unsupported, o.Name) {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := Skin(o, o.Mesh, o.Modifiers[0])
			if !ok {
				if err == nil {
					t.Fatal("no error for a part without a root")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var w skinGolden
			if err := json.Unmarshal(r, &w); err != nil {
				t.Fatal(err)
			}
			vol, _ := meshMeasures(m)
			// Blender's own mesh, measured as kiln's is: bmesh's volume cuts the quads that are not flat along other diagonals.
			bm := &blend.Mesh{}
			for _, p := range w.Positions {
				bm.Positions = append(bm.Positions, f32(p))
			}
			for _, p := range w.Polygons {
				bm.FaceOffsets = append(bm.FaceOffsets, int32(len(bm.CornerVerts)))
				bm.CornerVerts = append(bm.CornerVerts, p...)
			}
			bm.FaceOffsets = append(bm.FaceOffsets, int32(len(bm.CornerVerts)))
			wantVol, _ := meshMeasures(bm)
			if slices.Contains(approx, o.Name) {
				t.Logf("%d vertices and %d faces, Blender's %d and %d; volume %.5f, Blender's %.5f", len(m.Positions), m.Faces(), w.Vertices, w.Faces, vol, w.Volume)
				if !closedMesh(m) {
					t.Error("the mesh is not closed")
				}
				if math.Abs(vol-w.Volume) > 0.3*math.Abs(w.Volume) {
					t.Errorf("volume %v, want within 30%% of %v", vol, w.Volume)
				}
				return
			}
			if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
				t.Errorf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			if slices.Contains(near, o.Name) {
				if !closedMesh(m) {
					t.Error("the mesh is not closed")
				}
				if math.Abs(vol-w.Volume) > 0.01*math.Abs(w.Volume) {
					t.Errorf("volume %v, want within 1%% of %v", vol, w.Volume)
				}
				for _, p := range w.Positions {
					if !slices.ContainsFunc(m.Positions, func(q [3]float32) bool { return dist3(f64(q), p) <= 1e-4 }) {
						t.Fatalf("no vertex at %v", p)
					}
				}
				return
			}
			if math.Abs(vol-wantVol) > 1e-5*math.Abs(wantVol) || math.Abs(wantVol-w.Volume) > 1e-2*math.Abs(w.Volume) {
				t.Errorf("volume %v, want %v (Blender's %v)", vol, wantVol, w.Volume)
			}
			if smooth := m.Faces() > 0 && !at(m.SharpFaces, 0); smooth != w.Smooth {
				t.Errorf("smooth %v, want %v", smooth, w.Smooth)
			}
			match := make([]int32, len(w.Positions))
			for i, p := range w.Positions {
				match[i] = -1
				for v, q := range m.Positions {
					if dist3(f64(q), p) <= 1e-4 {
						match[i] = int32(v)
					}
				}
				if match[i] < 0 {
					t.Fatalf("no vertex at %v", p)
				}
			}
			faces := map[[4]int32][]int32{}
			key := func(vs []int32) [4]int32 {
				k := [4]int32{-1, -1, -1, -1}
				s := slices.Clone(vs)
				slices.Sort(s)
				copy(k[:], s)
				return k
			}
			for fi := range m.Faces() {
				a, b := m.Face(fi)
				faces[key(m.CornerVerts[a:b])] = m.CornerVerts[a:b]
			}
			// Each of Blender's faces is kiln's, wound the same way from the same corner.
			turned := 0
			for _, p := range w.Polygons {
				vs := make([]int32, len(p))
				for i, v := range p {
					vs[i] = match[v]
				}
				got, ok := faces[key(vs)]
				if !ok {
					t.Fatalf("Blender's face at %v is not kiln's", vs)
				}
				k := slices.Index(got, vs[0])
				same := true
				for i := range vs {
					same = same && got[(k+i)%len(got)] == vs[i]
				}
				switch {
				case !same:
					t.Errorf("Blender's face %v is kiln's %v, wound the other way", vs, got)
				case k != 0:
					if turned++; turned <= 3 {
						t.Errorf("Blender's face %v starts kiln's %v at another corner", vs, got)
					}
				}
			}
		})
	}
	if seen != len(raw)-3+len(unsupported) {
		t.Errorf("found %d of the %d objects", seen, len(raw)-3+len(unsupported))
	}
}

// closedMesh reports whether every edge of m's faces is shared by exactly two faces, wound opposite ways.
func closedMesh(m *blend.Mesh) bool {
	half := map[[2]int32]int{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			half[[2]int32{m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)]}]++
		}
	}
	for e, n := range half {
		if n != 1 || half[[2]int32{e[1], e[0]}] != 1 {
			return false
		}
	}
	return true
}
