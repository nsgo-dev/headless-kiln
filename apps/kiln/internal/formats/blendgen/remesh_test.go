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

// remeshGolden is what testdata/gen/make_remesh.py records of each mesh Blender 5.2 remeshes: its counts, positions, faces, enclosed volume and shading.
type remeshGolden struct {
	Vertices, Edges, Faces int
	Volume                 float64
	Smooth                 bool
	Positions              [][3]float64
	Polygons               [][]int32
}

// remeshApprox are the meshes whose distances OpenVDB, which Blender's Remesh runs, approximates: away from faces that run along the grid it misjudges the distance of some voxels, which moves vertices by up to a fifth of a voxel, a few near sharp edges up to half of one, and on a mesh that is open or intersects itself it decides inside differently. Each holds the counts (unless loose) and each of Blender's vertices within near voxels of one of kiln's, and the volume within volume relative; near 0 skips the vertices.
var remeshApprox = map[string]struct {
	near, volume float64
	loose        bool
}{
	"Torus":    {near: 0.2, volume: 1e-3},
	"TwoBoxes": {near: 0.5, volume: 1e-3},
	"Monkey":   {volume: 0.05, loose: true},
}

// TestRemeshMatchesBlender holds the Remesh modifier's Voxel mode to the meshes Blender evaluates: the counts exactly, each of Blender's vertices within 1e-4 of one of kiln's, each of its faces one of kiln's, the enclosed volume within 1e-5 relative and the shading, with remeshApprox's looser bounds where OpenVDB approximates; the settings kiln does not evaluate are errors.
func TestRemeshMatchesBlender(t *testing.T) {
	f, err := os.Open("testdata/remesh_b52.json.gz")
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
	var unsupported []string
	if err := json.Unmarshal(raw["unsupported"], &unsupported); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/remesh_b52.blend")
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
			m, err := Remesh(o, o.Mesh, o.Modifiers[0])
			if !ok {
				if err == nil {
					t.Fatal("no error for a setting kiln does not evaluate")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var w remeshGolden
			if err := json.Unmarshal(r, &w); err != nil {
				t.Fatal(err)
			}
			ap, approx := remeshApprox[o.Name]
			near, volume := 1e-4, 1e-5
			if approx {
				vs := o.Modifiers[0].Value.Float("voxel_size")
				near, volume = ap.near*vs, ap.volume
			}
			if (len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces) && !ap.loose {
				t.Errorf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			if v, _ := meshMeasures(m); math.Abs(v-w.Volume) > volume*math.Abs(w.Volume) {
				t.Errorf("volume %v, want %v", v, w.Volume)
			}
			if smooth := m.Faces() > 0 && !at(m.SharpFaces, 0); smooth != w.Smooth {
				t.Errorf("smooth %v, want %v", smooth, w.Smooth)
			}
			if near == 0 {
				return
			}
			// Kiln's vertex at each of Blender's, found through a grid of cells at least near wide.
			cells := map[[3]int64][]int32{}
			size := max(1e-3, near)
			cell := func(p [3]float64) [3]int64 {
				return [3]int64{int64(math.Floor(p[0] / size)), int64(math.Floor(p[1] / size)), int64(math.Floor(p[2] / size))}
			}
			worst := 0.0
			for v, p := range m.Positions {
				c := cell(f64(p))
				cells[c] = append(cells[c], int32(v))
			}
			match := make([]int32, len(w.Positions))
			missing := 0
			for i, p := range w.Positions {
				match[i] = -1
				c := cell(p)
				best := math.Inf(1)
				for d := range 27 {
					n := [3]int64{c[0] + int64(d%3) - 1, c[1] + int64(d/3%3) - 1, c[2] + int64(d/9) - 1}
					for _, v := range cells[n] {
						if e := dist3(f64(m.Positions[v]), p); e <= near && e < best {
							match[i], best = v, e
						}
					}
				}
				if match[i] >= 0 {
					worst = max(worst, best)
				}
				if match[i] < 0 {
					if missing++; missing <= 5 {
						t.Errorf("no vertex at %v", p)
					}
				}
			}
			if missing > 0 {
				t.Fatalf("%d of Blender's %d vertices missing", missing, len(w.Positions))
			}
			if approx {
				t.Logf("vertices within %.3g of Blender's", worst)
				return
			}
			faces := map[[4]int32]bool{}
			key := func(vs []int32) [4]int32 {
				var k [4]int32
				s := slices.Clone(vs)
				slices.Sort(s)
				copy(k[:], s)
				return k
			}
			for fi := range m.Faces() {
				a, b := m.Face(fi)
				faces[key(m.CornerVerts[a:b])] = true
			}
			for _, p := range w.Polygons {
				vs := make([]int32, len(p))
				for i, v := range p {
					vs[i] = match[v]
				}
				if !faces[key(vs)] {
					t.Fatalf("Blender's face at %v is not kiln's", vs)
				}
			}
		})
	}
	if seen != len(raw)-1+len(unsupported) {
		t.Errorf("found %d of the %d objects", seen, len(raw)-1+len(unsupported))
	}
}
