package blend

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// goldenEvaluated is a mesh as Blender evaluates it through the object's modifiers, in the object's own space.
type goldenEvaluated struct {
	Vertices, Faces int
	// Corners are each corner's position, normal and first UV, sorted.
	Corners [][]float64
	// Colors are each corner's position and first colour attribute's colour, sorted; the attribute modifier fixture records them.
	Colors  [][]float64
	Weights []struct {
		Co      []float64
		Weights map[string]float64
	}
}

// evaluate runs o's modifiers on its mesh in stack order, as the importer does.
func evaluate(o *Object) (*Mesh, error) {
	m := o.Mesh
	for _, md := range o.Modifiers {
		f := Modifiers[md.Kind]
		if f == nil {
			return nil, fmt.Errorf("modifier %s (%s) has no evaluator", md.Name, md.Kind)
		}
		var err error
		if m, err = f(o, m, md); err != nil {
			return nil, fmt.Errorf("modifier %s: %w", md.Name, err)
		}
	}
	return m, nil
}

// TestModifiersMatchBlender evaluates every object of the modifier stack and attribute modifier fixtures and compares the mesh with the one Blender 5.2 evaluated: element counts, every corner's position, normal, UV and colour, and every vertex's weights.
func TestModifiersMatchBlender(t *testing.T) {
	for _, fixture := range []string{"modstack_b52", "attrmod_b52"} {
		t.Run(fixture, func(t *testing.T) { matchEvaluated(t, fixture) })
	}
}

// matchEvaluated compares every mesh the fixture records Blender's evaluation of with the one its modifiers make here.
func matchEvaluated(t *testing.T, fixture string) {
	want := loadGolden(t)[fixture].Evaluated
	if len(want) == 0 {
		t.Fatalf("%s has no evaluated meshes in golden.json", fixture)
	}
	sc := readFixture(t, fixture)
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, w := range want {
		t.Run(name, func(t *testing.T) {
			o := byName[name]
			if o == nil {
				t.Fatal("object missing")
			}
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Positions) != w.Vertices || m.Faces() != w.Faces {
				t.Errorf("got %d vertices and %d faces, want %d and %d", len(m.Positions), m.Faces(), w.Vertices, w.Faces)
			}
			normals := m.CornerNormals(m.version)
			got := make([][]float64, len(m.CornerVerts))
			for c, v := range m.CornerVerts {
				p, n := m.Positions[v], normals[c]
				got[c] = []float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(n[0]), float64(n[1]), float64(n[2])}
				if len(m.UVs) > 0 {
					uv := m.UVs[0].Data[c]
					got[c] = append(got[c], float64(uv[0]), float64(uv[1]))
				}
			}
			// Positions and UVs are recorded to 1e-5 and normals to 1e-4.
			tol := []float64{2e-4, 2e-4, 2e-4, 2e-3, 2e-3, 2e-3, 2e-4, 2e-4}
			if fixture == "attrmod_b52" {
				// The attribute modifiers are held to 1e-3 on normals and 1e-5 on UVs, beyond the recording's rounding.
				tol = []float64{2e-4, 2e-4, 2e-4, 1e-3, 1e-3, 1e-3, 2e-5, 2e-5}
			}
			if missing := unmatched(w.Corners, got, tol); len(missing) > 0 {
				t.Errorf("%d of %d corners Blender evaluates are missing, such as %v", len(missing), len(w.Corners), missing[0])
			}
			if len(w.Colors) > 0 {
				if len(m.Colors) == 0 {
					t.Fatal("no colour attribute")
				}
				col := m.Colors[0]
				rows := make([][]float64, len(m.CornerVerts))
				for c, v := range m.CornerVerts {
					p, k := m.Positions[v], col.Data[v]
					if col.Corner {
						k = col.Data[c]
					}
					rows[c] = []float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(k[0]), float64(k[1]), float64(k[2]), float64(k[3])}
				}
				if missing := unmatched(w.Colors, rows, []float64{2e-4, 2e-4, 2e-4, 2e-3, 2e-3, 2e-3, 2e-3}); len(missing) > 0 {
					t.Errorf("%d of %d corner colours Blender evaluates are missing, such as %v", len(missing), len(w.Colors), missing[0])
				}
			}
			groups := o.VertexGroups
			if len(m.VertexGroups) > 0 {
				groups = m.VertexGroups
			}
			for _, wv := range w.Weights {
				if !hasWeights(m, groups, wv.Co, wv.Weights) {
					t.Errorf("no vertex at %v weighs %v", wv.Co, wv.Weights)
				}
			}
		})
	}
}

// TestTrianglesMatchBlender checks that faces are drawn with the triangles Blender draws them with: convex, bent and concave quads on their 0-2 diagonal, quads folded at corner 1 or 3 on 1-3.
func TestTrianglesMatchBlender(t *testing.T) {
	want := loadGolden(t)["attrmod_b52"].QuadSplit
	var m *Mesh
	for _, o := range readFixture(t, "attrmod_b52").Objects {
		if o.Name == "QuadSplit" {
			m = o.Mesh
		}
	}
	if m == nil || len(want) == 0 {
		t.Fatal("QuadSplit missing")
	}
	var got [][3]int32
	for f := range m.Faces() {
		got = append(got, m.Triangles(f)...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got triangles %v, want %v", got, want)
	}
}

// unmatched pairs each want row with a distinct got row within tol, column by column, and returns the want rows left over.
func unmatched(want, got [][]float64, tol []float64) [][]float64 {
	used := make([]bool, len(got))
	var left [][]float64
	for _, w := range want {
		found := false
		for i, g := range got {
			if used[i] || len(g) != len(w) {
				continue
			}
			ok := true
			for k := range w {
				if math.Abs(w[k]-g[k]) > tol[k] {
					ok = false
					break
				}
			}
			if ok {
				used[i], found = true, true
				break
			}
		}
		if !found {
			left = append(left, w)
		}
	}
	return left
}

// hasWeights says whether some vertex of m at co carries exactly the given weights by group name.
func hasWeights(m *Mesh, groups []string, co []float64, want map[string]float64) bool {
	for v, p := range m.Positions {
		if math.Abs(float64(p[0])-co[0]) > 2e-4 || math.Abs(float64(p[1])-co[1]) > 2e-4 || math.Abs(float64(p[2])-co[2]) > 2e-4 {
			continue
		}
		got := map[string]float64{}
		for _, w := range m.Weights[v] {
			if w.Group < len(groups) {
				got[groups[w.Group]] = float64(w.Weight)
			}
		}
		if len(got) != len(want) {
			continue
		}
		ok := true
		for g, x := range want {
			if y, has := got[g]; !has || math.Abs(x-y) > 1e-4 {
				ok = false
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// TestFlipSideName checks side-name flipping against what Blender 5.2's bpy.utils.flip_name returns for the same names.
func TestFlipSideName(t *testing.T) {
	for name, want := range map[string]string{
		// A single side letter after a separator ending the name, or before one starting it.
		"Arm.L": "Arm.R", "Arm.R": "Arm.L", "Arm.l": "Arm.r", "Arm_L": "Arm_R", "Arm-R": "Arm-L", "Arm L": "Arm R", "Arm. L": "Arm. R", "Arm..L": "Arm..R", "Arm._L": "Arm._R",
		"L.Arm": "R.Arm", "R_Arm": "L_Arm", "l-arm": "r-arm", "r arm": "l arm", "l.x": "r.x",
		// The end goes before the start, and only one side flips.
		"Leg.L.R": "Leg.L.L", "R.L": "R.R", "R.x.L": "R.x.R", "Arm.left.L": "Arm.left.R", "Left.L": "Left.R",
		// A numeric suffix stays and is not read as the side; it is a dot then characters that start and end with digits.
		"Arm.L.001": "Arm.R.001", "Arm.L.0": "Arm.R.0", "Arm.L.9x9": "Arm.R.9x9", ".L.001": ".R.001", "Arm.003.L": "Arm.003.R", "arm.left.001": "arm.right.001", "xRight.001": "xLeft.001",
		"Arm.L.001.002": "Arm.L.001.002", "Arm.L.1.1": "Arm.L.1.1", "Arm.L.01a": "Arm.L.01a", "Arm.L.-1": "Arm.L.-1", "Arm.L.1 ": "Arm.L.1 ", "Arm.L.": "Arm.L.",
		// Left and right as words at the start or end of a name of six or more characters, right first, in the case they had.
		"ArmLeft": "ArmRight", "ArmRight": "ArmLeft", "Armleft": "Armright", "ArmLEFT": "ArmRIGHT", "LeftArm": "RightArm", "leftArm": "rightArm", "Hand_right": "Hand_left", "Upright": "Upleft", "Rightish": "Leftish", "x.Right": "x.Left", "RIGHT.": "LEFT.",
		"LeftRight": "LeftLeft", "Right.Left": "Left.Left", "RightxxRight": "LeftxxRight", "leftleft": "rightleft", "lEFT_hand": "right_hand", "LeFT_hand": "Right_hand", "LEft_hand": "RIGHT_hand",
		"Left": "Left", "Right": "Right", "xLeft": "xLeft", "Lefty": "Lefty", "Left.001": "Left.001", "xLeft.001": "xLeft.001", "aLeftb": "aLeftb",
		// No side.
		"Arm": "Arm", "L": "L", ".L": ".L", "L.": "L.", "LR": "LR", "Arm.LL": "Arm.LL", "Arm.L_": "Arm.L_", "Arm_Lx": "Arm_Lx", "Arm.L ": "Arm.L ", "Arm:L": "Arm:L", "L:Arm": "L:Arm", "Lower": "Lower", "Arm.L001": "Arm.L001", "Arm.L1": "Arm.L1",
	} {
		if got := FlipSideName(name); got != want {
			t.Errorf("FlipSideName(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestTopologyCarriesAttributes checks that cutting faces into triangles and keeping some vertices carry the edge marks and generic attributes of each domain along, a new diagonal without marks.
func TestTopologyCarriesAttributes(t *testing.T) {
	// Two quads side by side: vertices 0-5, edges 0-6, faces 0-1, corners 0-7.
	m := &Mesh{
		Positions:   [][3]float32{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}, {0, 1, 0}, {1, 1, 0}, {2, 1, 0}},
		FaceOffsets: []int32{0, 4, 8},
		CornerVerts: []int32{0, 1, 4, 3, 1, 2, 5, 4},
		Edges:       [][2]int32{{0, 1}, {1, 4}, {4, 3}, {3, 0}, {1, 2}, {2, 5}, {5, 4}},
		EdgeCrease:  []float32{0, 0.5, 0, 0, 0, 0, 1},
		Seams:       []bool{false, true, false, false, false, false, false},
		Attributes: []Attribute{
			{Name: "_corner", Domain: "corner", Type: "float", Components: 1, Values: []float32{0, 1, 2, 3, 4, 5, 6, 7}},
			{Name: "_face", Domain: "face", Type: "float", Components: 1, Values: []float32{10, 20}},
			{Name: "_point", Domain: "point", Type: "float", Components: 1, Values: []float32{0, 1, 2, 3, 4, 5}},
		},
	}
	cut, src := m.cutFaces(m.Triangles)
	if len(cut.Edges) != 9 || len(cut.EdgeCrease) != 9 || len(cut.Seams) != 9 || cut.EdgeCrease[1] != 0.5 || cut.EdgeCrease[8] != 0 || !cut.Seams[1] {
		t.Errorf("cut edges %v, creases %v, seams %v", cut.Edges, cut.EdgeCrease, cut.Seams)
	}
	for c, s := range src {
		if cut.Attributes[0].Values[c] != float32(s) {
			t.Errorf("cut corner %d carries %v, want %d", c, cut.Attributes[0].Values[c], s)
		}
	}
	if !slices.Equal(cut.Attributes[1].Values, []float32{10, 20, 10, 20}) {
		t.Errorf("cut faces carry %v", cut.Attributes[1].Values)
	}
	kept := m.keepVertices([]bool{false, true, true, false, true, true})
	if kept.Faces() != 1 || !slices.Equal(kept.Attributes[0].Values, []float32{4, 5, 6, 7}) || !slices.Equal(kept.Attributes[1].Values, []float32{20}) || !slices.Equal(kept.Attributes[2].Values, []float32{1, 2, 4, 5}) {
		t.Errorf("kept %d faces, attributes %+v", kept.Faces(), kept.Attributes)
	}
	if !slices.Equal(kept.EdgeCrease, []float32{0.5, 0, 0, 1}) || !slices.Equal(kept.Seams, []bool{true, false, false, false}) {
		t.Errorf("kept creases %v, seams %v", kept.EdgeCrease, kept.Seams)
	}
}
