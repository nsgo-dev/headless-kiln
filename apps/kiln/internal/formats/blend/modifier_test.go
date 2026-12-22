package blend

import (
	"fmt"
	"math"
	"testing"
)

// goldenEvaluated is a mesh as Blender evaluates it through the object's modifiers, in the object's own space.
type goldenEvaluated struct {
	Vertices, Faces int
	// Corners are each corner's position, normal and first UV, sorted.
	Corners [][]float64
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

// TestModifiersMatchBlender evaluates every object of the modifier stack fixture and compares the mesh with the one Blender 5.2 evaluated: element counts, every corner's position, normal and UV, and every vertex's weights.
func TestModifiersMatchBlender(t *testing.T) {
	want := loadGolden(t)["modstack_b52"].Evaluated
	if len(want) == 0 {
		t.Fatal("modstack_b52 has no evaluated meshes in golden.json")
	}
	sc := readFixture(t, "modstack_b52")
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
			if missing := unmatched(w.Corners, got, tol); len(missing) > 0 {
				t.Errorf("%d of %d corners Blender evaluates are missing, such as %v", len(missing), len(w.Corners), missing[0])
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
