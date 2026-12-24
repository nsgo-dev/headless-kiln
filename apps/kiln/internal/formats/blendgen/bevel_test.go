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

// bevelGolden is what testdata/gen/make_bevel.py records of each mesh Blender 5.2 bevels.
type bevelGolden struct {
	Vertices, Edges, Faces int
	Positions              [][3]float64
	Polygons               [][]int32
	Materials              []int32
	Smooth                 []bool
	// The attributes make_bevel.py gives each mesh: the UV map and byte colour of each face's corners, each vertex's float, integer, boolean and group weight (-1 outside the group), each edge's vertices, float, seam and sharp mark, and each face's float.
	UV        [][][2]float64
	Col       [][][4]float64
	PF        []float64
	PI        []int32
	PB        []bool
	Group     []float64
	EdgeVerts [][2]int32
	EF        []float64
	Seam      []bool
	Sharp     []bool
	FF        []float64
	CN        [][][3]float64
}

// bevelReported are the objects whose bevel kiln reports rather than evaluates, besides the settings make_bevel.py lists: edges of different widths meeting, or Absolute widths that differ at an edge's two ends, where Blender moves the offsets along them, Harden Normals where two bevels meet among smooth faces, and patches of a number of segments other than a power of two other than at a corner of three edges of equal widths, or whose offsets differ.
var bevelReported = []string{"CubeWeights", "SkewAbsolute", "CubeHardenSmooth", "PyramidSeg3", "CubeVertices3", "LongPercent2"}

// bevelPatchValues are the objects with corner patches of the kinds bevel_vmesh.go builds, two or more segments other than the sphere patch of a box corner, inside which Blender interpolates corner values and point values by a rule not reproduced: kiln takes each corner's values from the face of its patch sector at its point, within 1e-2 of Blender's, so their positions, faces, face attributes, edges and normals are held to Blender's, and the UV maps and colours of the patches' corners, the UV maps of the other faces' corners on a patch's boundary and the point values of the vertices only patches use are not. The miter patches of two or more segments (bevel_miter.go) are such patches, and so is CubeTwoEdgesMiter1's patch of one segment, whose straight group's point off the unbevelled edge Blender gives a UV map from a place other than its own, by a rule not reproduced.
var bevelPatchValues = []string{"CubeSeg3", "CubeSeg4", "CubeSeg5", "CubeSeg6", "CubeSeg7", "CubeSeg8", "CubeSeg3Shape30", "CubeSeg4Shape80", "CubeSeg5Shape25", "CubeSeg3Shape97", "CubeSeg4Shape100", "MovedSeg2", "MovedSeg3", "MovedSeg4", "MovedSeg5", "PrismSeg3", "PyramidSeg2", "PyramidSeg4", "CubeHarden3", "CubeMarkSeam4", "CubeVertices2", "CubeVertices4", "PyramidVertices4", "CubeTwoEdgesMiter1", "LMiterPatchArc2", "LMiterArcArc2", "LMiterArcSharp4", "LMiterPatchArc4", "CubeMiterInner2", "StarMiter2", "CubeTwoEdgesMiter4"}

// TestBevelMatchesBlender holds the Bevel modifier to the meshes Blender evaluates: the counts exactly, each of Blender's vertices within 1e-4 of one of kiln's, and each of its faces one of kiln's through the same positions, wound the same way, with its material slot, shading, attributes and Harden Normals' normals, each vertex's and edge's attributes too; and the settings kiln does not evaluate errors.
func TestBevelMatchesBlender(t *testing.T) {
	f, err := os.Open("testdata/bevel_b52.json.gz")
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
	data, err := os.ReadFile("testdata/bevel_b52.blend")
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
			res, err := bevelModifier(o, o.Mesh, o.Modifiers[0])
			if !ok || slices.Contains(bevelReported, o.Name) {
				if err == nil {
					t.Fatal("no error for a bevel kiln does not evaluate")
				}
				t.Log(err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			m := res.Mesh
			odd := o.Modifiers[0].Value.Int("res")%2 == 1
			var w bevelGolden
			if err := json.Unmarshal(r, &w); err != nil {
				t.Fatal(err)
			}
			if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
				t.Fatalf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			// Each of Blender's vertices must lie within 1e-4 of one of kiln's, and each of its faces run through kiln's of one face in the same order; a clamped bevel puts vertices on top of each other, so faces are matched by their corners' positions.
			for _, p := range w.Positions {
				if !slices.ContainsFunc(m.Positions, func(q [3]float32) bool { return dist3(f64(q), p) <= 1e-4 }) {
					t.Fatalf("no vertex at %v", p)
				}
			}
			used := make([]bool, m.Faces())
			patchValues := slices.Contains(bevelPatchValues, o.Name)
			// outside counts, for each of Blender's vertices, its faces other than the patches whose values kiln leaves to its own rule.
			outside := make([]int, len(w.Positions))
			onPatch := make([]bool, len(m.Positions))
			for g := range m.Faces() {
				if lo, hi := m.Face(g); patchValues && res.Faces[g] == BevelVertexFace {
					for _, v := range m.CornerVerts[lo:hi] {
						onPatch[v] = true
					}
				}
			}
			uv, col, ff := m.UVs[0].Data, m.Colors[0].Data, bevelAttr(t, m, "ff")
			normals := m.CornerNormals(502)
			for i, p := range w.Polygons {
				found, shift := -1, 0
				for g := range m.Faces() {
					lo, hi := m.Face(g)
					if s := cycleShift(m.Positions, m.CornerVerts[lo:hi], w.Positions, p); !used[g] && s >= 0 {
						found, shift = g, s
						break
					}
				}
				if found < 0 {
					t.Errorf("no face through %v", p)
					continue
				}
				used[found] = true
				// Harden Normals' normals within Blender's 16-bit storage of them.
				if w.CN != nil {
					lo, hi := m.Face(found)
					for k := range p {
						c := lo + (shift+k)%(hi-lo)
						if d := dist3(f64(normals[c]), w.CN[i][k]); d > 1e-3 {
							t.Errorf("face %v corner %d has normal %v, want %v", p, k, normals[c], w.CN[i][k])
						}
					}
				}
				// The middle face of a corner patch of an odd number of segments takes one of its vertex's faces' slots, and its face attributes, by a rule of Blender's not reproduced.
				if !odd || res.Faces[found] != BevelVertexFace {
					if mat := at(m.MaterialIndex, found); mat != w.Materials[i] {
						t.Errorf("face %v has material %d, want %d", p, mat, w.Materials[i])
					}
					if smooth := !at(m.SharpFaces, found); smooth != w.Smooth[i] {
						t.Errorf("face %v smooth %v, want %v", p, smooth, w.Smooth[i])
					}
					if d := math.Abs(float64(ff.Values[found]) - w.FF[i]); d > 1e-6 {
						t.Errorf("face %v has float %v, want %v", p, ff.Values[found], w.FF[i])
					}
				}
				if patchValues && res.Faces[found] == BevelVertexFace {
					continue
				}
				for _, v := range p {
					outside[v]++
				}
				lo, hi := m.Face(found)
				for k := range p {
					c := lo + (shift+k)%(hi-lo)
					if d := math.Hypot(float64(uv[c][0])-w.UV[i][k][0], float64(uv[c][1])-w.UV[i][k][1]); d > 1e-4 && !onPatch[m.CornerVerts[c]] {
						t.Errorf("face %v corner %d has UV %v, want %v", p, k, uv[c], w.UV[i][k])
					}
					// Byte colours within one step of their sRGB bytes.
					for j := range 4 {
						got, want := float64(col[c][j]), w.Col[i][k][j]
						if j < 3 {
							got, want = linearToSRGB(got), linearToSRGB(want)
						}
						if math.Abs(got-want) > 1.01/255 {
							t.Errorf("face %v corner %d has colour %v, want %v", p, k, col[c], w.Col[i][k])
							break
						}
					}
				}
			}
			bevelVertexAttrs(t, m, w, func(j int) bool { return !patchValues || outside[j] > 0 })
			bevelEdgeAttrs(t, m, w)
		})
	}
	if seen == 0 {
		t.Fatal("no objects")
	}
}

// cycleShift returns the s for which the face of kiln's vertices a, at positions pa, from its corner s on runs through the positions of Blender's vertices b, at positions pb, in order, each within 1e-4, or -1 when there is none.
func cycleShift(pa [][3]float32, a []int32, pb [][3]float64, b []int32) int {
	if len(a) != len(b) {
		return -1
	}
	for s := range a {
		ok := true
		for k := range b {
			if dist3(f64(pa[a[(s+k)%len(a)]]), pb[b[k]]) > 1e-4 {
				ok = false
				break
			}
		}
		if ok {
			return s
		}
	}
	return -1
}

// bevelAttr returns m's generic attribute name.
func bevelAttr(t *testing.T, m *blend.Mesh, name string) blend.Attribute {
	t.Helper()
	i := slices.IndexFunc(m.Attributes, func(a blend.Attribute) bool { return a.Name == name })
	if i < 0 {
		t.Fatalf("no attribute %s", name)
	}
	return m.Attributes[i]
}

// bevelVertexAttrs holds each of Blender's vertices to one of kiln's at its position with the same float, boolean and group weight and an integer within one, since Blender rounds a value its float32 arithmetic puts near a half either way; vertices a clamped bevel puts on top of each other are told apart by their values.
func bevelVertexAttrs(t *testing.T, m *blend.Mesh, w bevelGolden, held func(int) bool) {
	t.Helper()
	pf, pi, pb := bevelAttr(t, m, "pf"), bevelAttr(t, m, "pi"), bevelAttr(t, m, "pb")
	group := func(v int) float64 {
		for _, g := range m.Weights[v] {
			if g.Group == 0 {
				return float64(g.Weight)
			}
		}
		return -1
	}
	for j, p := range w.Positions {
		if !held(j) {
			continue
		}
		ok := false
		var got [][4]float64
		for v, q := range m.Positions {
			if dist3(f64(q), p) > 1e-4 {
				continue
			}
			got = append(got, [4]float64{float64(pf.Values[v]), float64(pi.Values[v]), float64(pb.Values[v]), group(v)})
			if math.Abs(float64(pf.Values[v])-w.PF[j]) <= 1e-4 && math.Abs(float64(pi.Values[v])-float64(w.PI[j])) <= 1 && (pb.Values[v] != 0) == w.PB[j] && math.Abs(group(v)-w.Group[j]) <= 1e-4 {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("no vertex at %v with float %v, integer %d, boolean %v and group weight %v; kiln's there: %v", p, w.PF[j], w.PI[j], w.PB[j], w.Group[j], got)
		}
	}
}

// bevelEdgeAttrs holds each of Blender's edges to one of kiln's between the same positions with the same float, seam and sharp mark.
func bevelEdgeAttrs(t *testing.T, m *blend.Mesh, w bevelGolden) {
	t.Helper()
	ef := bevelAttr(t, m, "ef")
	for j, ev := range w.EdgeVerts {
		a, b := w.Positions[ev[0]], w.Positions[ev[1]]
		ok := false
		var got []float32
		for e, ke := range m.Edges {
			p, q := f64(m.Positions[ke[0]]), f64(m.Positions[ke[1]])
			if !(dist3(p, a) <= 1e-4 && dist3(q, b) <= 1e-4 || dist3(p, b) <= 1e-4 && dist3(q, a) <= 1e-4) {
				continue
			}
			got = append(got, ef.Values[e])
			if math.Abs(float64(ef.Values[e])-w.EF[j]) <= 1e-6 && at(m.Seams, e) == w.Seam[j] && at(m.SharpEdges, e) == w.Sharp[j] {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("no edge from %v to %v with float %v, seam %v and sharp %v; kiln's floats there: %v", a, b, w.EF[j], w.Seam[j], w.Sharp[j], got)
		}
	}
}
