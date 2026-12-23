package blendgen

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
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

// remeshApprox are the meshes kiln remeshes only approximately. In Voxel mode OpenVDB, which Blender runs, misjudges the distance of some voxels away from faces that run along the grid, which moves vertices by up to a fifth of a voxel, a few near sharp edges up to half of one. In the octree modes a sphere centred on the grid has a vertex at each pole on a line of the grid, where Blender takes the normal of a face other than kiln's for the Sharp vertices around it. On a mesh that is open or intersects itself both decide inside differently. Each holds the counts (unless loose) and each of Blender's vertices within near voxels, or cells in the octree modes, of one of kiln's, and the volume within volume relative; near 0 skips the vertices.
var remeshApprox = map[string]struct {
	near, volume float64
	loose        bool
}{
	"Torus":        {near: 0.2, volume: 1e-3},
	"TwoBoxes":     {near: 0.5, volume: 1e-3},
	"Monkey":       {volume: 0.05, loose: true},
	"SharpCentred": {near: 0.4, volume: 1e-3},
	"SmoothMonkey": {volume: 0.05, loose: true},
}

// TestRemeshMatchesBlender holds the Remesh modifier to the meshes Blender evaluates: the counts exactly, each of Blender's vertices within 1e-4 of one of kiln's, each of its faces one of kiln's, the enclosed volume within 1e-5 relative (1e-3 in the octree modes) and the shading, the octree modes vertex for vertex and corner for corner, with remeshApprox's looser bounds where kiln approximates; the settings kiln does not evaluate are errors.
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
			octree := o.Modifiers[0].Value.Int("mode") != remeshVoxel
			if octree {
				// Blender measures a quad that is not flat across a diagonal other than kiln's.
				volume = 1e-3
			}
			if approx {
				near, volume = ap.near*remeshUnit(o), ap.volume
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
			if octree && !approx {
				remeshSameOrder(t, m, w)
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

// remeshSameOrder holds a mesh of the octree modes to Blender's vertex for vertex, within 1e-4, and face for face in any order, each with the same corners from the same one.
func remeshSameOrder(t *testing.T, m *blend.Mesh, w remeshGolden) {
	t.Helper()
	bad := 0
	for v, p := range w.Positions {
		if v < len(m.Positions) && dist3(f64(m.Positions[v]), p) > 1e-4 {
			if bad++; bad <= 5 {
				t.Errorf("vertex %d at %v, want %v", v, m.Positions[v], p)
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%d of Blender's %d vertices elsewhere", bad, len(w.Positions))
	}
	faces := map[string]bool{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		faces[fmt.Sprint(m.CornerVerts[a:b])] = true
	}
	for _, p := range w.Polygons {
		if !faces[fmt.Sprint(p)] {
			if bad++; bad <= 5 {
				t.Errorf("Blender's face %v is not kiln's", p)
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%d of Blender's %d faces missing", bad, len(w.Polygons))
	}
}

// remeshUnit is the voxel size of an object's Remesh modifier in Voxel mode, and the width of its octree's cells in the others.
func remeshUnit(o *blend.Object) float64 {
	val := o.Modifiers[0].Value
	if val.Int("mode") == remeshVoxel {
		return val.Float("voxel_size")
	}
	lo, hi := f64(o.Mesh.Positions[0]), f64(o.Mesh.Positions[0])
	for _, p := range o.Mesh.Positions {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], float64(p[a])), max(hi[a], float64(p[a]))
		}
	}
	return max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]) / min(val.Float("scale"), remeshMaxScale) / float64(int64(1)<<val.Int("depth"))
}
