package autorig

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// join is the meshes ms as one mesh of loose parts.
func join(ms ...Mesh) Mesh {
	var out Mesh
	for _, m := range ms {
		at := int32(len(out.Positions))
		out.Positions = append(out.Positions, m.Positions...)
		for _, t := range m.Triangles {
			out.Triangles = append(out.Triangles, [3]int32{t[0] + at, t[1] + at, t[2] + at})
		}
	}
	return out
}

func tube(r float64, pts ...[3]float64) Mesh {
	return sweep(pts, func(float64) float64 { return r })
}

func boneNamed(t *testing.T, r *Result, name string) uint16 {
	t.Helper()
	i := slices.IndexFunc(r.Bones, func(b Bone) bool { return b.Name == name })
	if i < 0 {
		t.Fatalf("no bone %s", name)
	}
	return uint16(i)
}

// worstStretch is how many times its longest edge the worst triangle of m stretches in the poses settle bends r's bones to.
func worstStretch(m Mesh, r *Result) float64 {
	worst := 0.0
	for _, pose := range settlePoses(r.Bones) {
		at := make([][3]float64, len(m.Positions))
		for v, p := range m.Positions {
			for k := range 4 {
				if w := r.Influences[v].Weights[k]; w > 0 {
					at[v] = add(at[v], scale(pose[r.Influences[v].Joints[k]].apply(p), float64(w)))
				}
			}
		}
		for _, t := range m.Triangles {
			if rest := longestEdge(m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]]); rest > 0 {
				worst = math.Max(worst, longestEdge(at[t[0]], at[t[1]], at[t[2]])/rest)
			}
		}
	}
	return worst
}

// chibiMesh is a figure 1 m tall whose head is a ball half its height with the chin hanging lower than the neck's root: neck at y = 0.5, chin at 0.46.
func chibiMesh() Mesh {
	return join(
		ellipsoid([3]float64{0, 0.72, 0.02}, [3]float64{0.27, 0.27, 0.25}),
		tube(0.045, [3]float64{0, 0.40, 0}, [3]float64{0, 0.6, 0}),
		ellipsoid([3]float64{0, 0.33, 0}, [3]float64{0.12, 0.17, 0.09}),
		tube(0.04, [3]float64{0.05, 0.42, 0}, [3]float64{0.32, 0.36, 0}),
		tube(0.04, [3]float64{-0.05, 0.42, 0}, [3]float64{-0.32, 0.36, 0}),
		tube(0.05, [3]float64{0.065, 0.27, 0}, [3]float64{0.065, 0.045, 0}, [3]float64{0.065, 0.04, 0.09}),
		tube(0.05, [3]float64{-0.065, 0.27, 0}, [3]float64{-0.065, 0.045, 0}, [3]float64{-0.065, 0.04, 0.09}),
	)
}

// TestBigHeadTurnsWhole fits a figure whose head is half its height: the head turns about the top of its neck rather than the middle of its face, and the face down to the chin follows the head bone alone.
func TestBigHeadTurnsWhole(t *testing.T) {
	m := chibiMesh()
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if y := landmarks(r)["head"].Pos[1]; y < 0.42 || y > 0.6 {
		t.Errorf("head at y = %.3f, want at the top of the neck, 0.42 to 0.6", y)
	}
	head := boneNamed(t, r, "Head")
	loose := 0
	for v, p := range m.Positions {
		if p[2] > 0.1 && p[1] > 0.47 && weightOn(r.Influences[v], head) < 0.99 {
			loose++
		}
	}
	if loose > 0 {
		t.Errorf("%d vertices of the face are not wholly the head's", loose)
	}
}

// TestPosedStretch bends the test figures as far as clips do: no triangle stretches to more than twice its length, whatever hangs beside what, unless its ends are one surface where the mesh itself is welded.
func TestPosedStretch(t *testing.T) {
	for _, path := range []string{humanOBJ, "testdata/clothed.obj", "testdata/ipose.obj", dogOBJ} {
		m := loadOBJ(t, path)
		template := TemplateHumanoid
		if path == dogOBJ {
			template = TemplateQuadruped
		}
		r, err := Fit(template, m, Options{AutoSkirt: template == TemplateHumanoid})
		if err != nil {
			t.Fatal(err)
		}
		// The upper arms of ipose.obj are one with its flanks.
		most := 2.1
		if strings.Contains(path, "ipose") {
			most = 3.3
		}
		if s := worstStretch(m, r); s > most {
			t.Errorf("%s: a triangle stretches %.2f times its length", path, s)
		}
	}
}

// TestCoincidentVerticesShareWeights splits every triangle of the clothed figure off on its own vertices, as hard edges and UV seams do: vertices at one place keep one set of weights.
func TestCoincidentVerticesShareWeights(t *testing.T) {
	m := loadOBJ(t, "testdata/clothed.obj")
	var split Mesh
	for _, tri := range m.Triangles {
		at := int32(len(split.Positions))
		for _, v := range tri {
			split.Positions = append(split.Positions, m.Positions[v])
		}
		split.Triangles = append(split.Triangles, [3]int32{at, at + 1, at + 2})
	}
	r, err := Humanoid(split, Options{})
	if err != nil {
		t.Fatal(err)
	}
	first := map[[3]float64]Influence{}
	for v, p := range split.Positions {
		if in, ok := first[p]; ok && in != r.Influences[v] {
			t.Fatalf("two vertices at %v weigh %v and %v", p, in, r.Influences[v])
		}
		first[p] = r.Influences[v]
	}
}

// TestGivenLandmarksAreNoGuess checks that a landmark the caller placed is not reported as estimated, and a warning about guesses goes once every landmark it names was placed.
func TestGivenLandmarksAreNoGuess(t *testing.T) {
	ws := []Warning{{Kind: Estimated, Landmarks: []string{"wrist.L"}}, {Kind: Estimated, Landmarks: []string{"neck", "head"}}, {Kind: "orientation"}}
	got := unguessed(ws, map[string][3]float64{"wrist.L": {}, "neck": {}})
	if len(got) != 2 || !slices.Equal(got[0].Landmarks, []string{"head"}) || got[1].Kind != "orientation" {
		t.Errorf("unguessed = %+v", got)
	}
	if len(ws[1].Landmarks) != 2 {
		t.Error("unguessed changed the fit's own warnings")
	}
}

// TestMirrorArm fits a figure whose left hand is one with a band on its skirt, which the fit follows instead of the arm: the left arm is placed as the right one is.
func TestMirrorArm(t *testing.T) {
	r, err := Humanoid(loadOBJ(t, skirtHandOBJ), Options{})
	if err != nil {
		t.Fatal(err)
	}
	lm := landmarks(r)
	for name, want := range map[string][3]float64{"shoulder.L": {0.13, 1.27, 0}, "elbow.L": {0.25, 1.05, 0}, "wrist.L": {0.29, 0.85, 0.02}} {
		if d := length(sub(lm[name].Pos, want)); d > 0.06 {
			t.Errorf("%s at %v, %.3f m from %v", name, lm[name].Pos, d, want)
		}
	}
}

// TestArmEndsUnderTheHair hangs a lock of hair beside the head straight over each arm that leans on the hips: the arm cut loose from the hips ends at the shoulder, not up in the hair.
func TestArmEndsUnderTheHair(t *testing.T) {
	parts := []Mesh{
		ellipsoid([3]float64{0, 1.1, 0}, [3]float64{0.15, 0.33, 0.1}),
		ellipsoid([3]float64{0, 0.88, 0}, [3]float64{0.17, 0.14, 0.12}),
		tube(0.05, [3]float64{0, 1.36, 0}, [3]float64{0, 1.55, 0}),
		ellipsoid([3]float64{0, 1.62, 0}, [3]float64{0.1, 0.13, 0.1}),
	}
	for _, s := range []float64{1, -1} {
		parts = append(parts,
			tube(0.055, [3]float64{s * 0.12, 1.34, 0}, [3]float64{s * 0.21, 1.1, 0}, [3]float64{s * 0.222, 0.72, 0}),
			tube(0.06, [3]float64{s * 0.09, 0.85, 0}, [3]float64{s * 0.1, 0.05, 0}, [3]float64{s * 0.1, 0.05, 0.12}),
			tube(0.022, [3]float64{s * 0.05, 1.68, 0}, [3]float64{s * 0.19, 1.6, 0}, [3]float64{s * 0.2, 1.47, 0}),
		)
	}
	g, _ := newGrid(join(parts...), DefaultResolution)
	f, err := newFitter(g, DefaultResolution, nil)
	if err != nil {
		t.Fatal(err)
	}
	tops, cut := f.separateArms()
	if !cut {
		t.Fatal("the arms were not cut loose")
	}
	for s, j := range tops {
		if y := f.y(float64(j)); y < 0.9 || y > 1.36 {
			t.Errorf("arm %s ends at y = %.3f, want under the shoulder at 1.34", sideName(s), y)
		}
	}
}

// TestLoosePieces settles a figure with a pouch by the elbow and a plate on the forearm, both loose pieces: the arm that takes hold of an end of the pouch lets go of it, and the plate stays the arm's.
func TestLoosePieces(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	hips, fore := boneNamed(t, r, "Hips"), boneNamed(t, r, "LeftLowerArm")
	at := r.Bones[fore].Head
	bar := func(down float64) Mesh {
		return tube(0.02, add(at, [3]float64{0, -down, -0.1}), add(at, [3]float64{0, -down, 0.1}))
	}
	pouch, plate := bar(0.1), bar(0.2)
	infl := slices.Clone(r.Influences)
	for _, p := range pouch.Positions {
		in := Influence{Joints: [4]uint16{hips}, Weights: [4]float32{1}}
		if p[2] > at[2] {
			in = Influence{Joints: [4]uint16{fore, hips}, Weights: [4]float32{0.6, 0.4}}
		}
		infl = append(infl, in)
	}
	for range plate.Positions {
		infl = append(infl, Influence{Joints: [4]uint16{fore}, Weights: [4]float32{1}})
	}
	settle(join(m, pouch, plate), r.Bones, nil, infl, nil, nil)
	from := len(m.Positions)
	for v, in := range infl[from:] {
		want := float32(0)
		if v >= len(pouch.Positions) {
			want = 1
		}
		if w := float32(weightOn(in, fore)); math.Abs(float64(w-want)) > 0.01 {
			t.Fatalf("vertex %d of the loose pieces weighs %.2f on the forearm, want %.0f", v, w, want)
		}
	}
}

// TestAutoSkirt gives a skirt that hangs over the thighs chains: the clothed figure's skirt gets chains by itself, the bare figure none.
func TestAutoSkirt(t *testing.T) {
	for path, want := range map[string]bool{"testdata/clothed.obj": true, humanOBJ: false, "testdata/ipose.obj": false} {
		r, err := Humanoid(loadOBJ(t, path), Options{AutoSkirt: true})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(r.Chains) > 0; got != want {
			t.Errorf("%s: %d chains, want some: %v", path, len(r.Chains), want)
		}
	}
}

// TestQuadrupedWings gives the dog a pair of wings: they get bones of their own under the chest, which take all but the wings' roots, the front legs keep off them, and the spine stays where the wingless dog has it.
func TestQuadrupedWings(t *testing.T) {
	dog := loadOBJ(t, dogOBJ)
	wing := func(s float64) Mesh {
		e := ellipsoid([3]float64{}, [3]float64{0.32, 0.018, 0.13})
		for i, p := range e.Positions {
			// Spread, raised and swept back past the hips.
			e.Positions[i] = [3]float64{s * (0.36 + 0.9*p[0]), 0.62 + 0.45*p[0] + p[1], 0.05 + p[2] - 0.35*p[0]}
		}
		return e
	}
	m := join(dog, wing(1), wing(-1))
	bare, err := Quadruped(dog, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Quadruped(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Bones) != len(QuadrupedBones)+len(QuadrupedWingBones) {
		t.Fatalf("%d bones, want the template's and the wings'", len(r.Bones))
	}
	was, is := landmarks(bare), landmarks(r)
	for _, n := range QuadrupedLandmarkNames {
		if d := length(sub(was[n].Pos, is[n].Pos)); d > 0.05 {
			t.Errorf("the wings move %s by %.3f", n, d)
		}
	}
	for v := len(dog.Positions); v < len(m.Positions); v++ {
		in, p := r.Influences[v], m.Positions[v]
		onWing := weightWhere(r, in, func(n string) bool { return strings.Contains(n, "Wing") })
		if math.Abs(p[0]) > 0.3 && onWing < 0.95 {
			t.Fatalf("wing vertex %v weighs only %.2f on the wing's bones", p, onWing)
		}
		if w := weightWhere(r, in, func(n string) bool { return strings.HasPrefix(n, "Front") }); math.Abs(p[0]) > 0.15 && w > 0.05 {
			t.Fatalf("wing vertex %v weighs %.2f on a front leg", p, w)
		}
	}
	if s := worstStretch(m, r); s > 2 {
		t.Errorf("a triangle stretches %.2f times its length", s)
	}
}

// TestFingers gives the T-posed figure four fingers and a thumb a hand: each finger's skin follows its own bones.
func TestFingers(t *testing.T) {
	body := loadOBJ(t, humanOBJ)
	plain, err := Humanoid(body, Options{})
	if err != nil {
		t.Fatal(err)
	}
	tip := landmarks(plain)["handTip.L"].Pos
	x := tip[0] - 0.02
	parts := []Mesh{body}
	// ends is the middle of each left finger's end, the last vertex of its tube.
	ends, first := map[string]int{}, map[string]int{}
	n := len(body.Positions)
	for _, s := range []float64{1, -1} {
		for i, name := range fingerNames {
			z := 0.036 - 0.024*float64(i)
			f := tube(0.008, [3]float64{s * (x - 0.03), tip[1], z}, [3]float64{s * (x + 0.08), tip[1], z * 1.15})
			n += len(f.Positions)
			if s > 0 {
				ends[name], first[name] = n-1, n-len(f.Positions)
			}
			parts = append(parts, f)
		}
		th := tube(0.010, [3]float64{s * (x - 0.09), tip[1], 0.02}, [3]float64{s * (x - 0.02), tip[1], 0.085})
		n += len(th.Positions)
		if s > 0 {
			ends["Thumb"] = n - 1
		}
		parts = append(parts, th)
	}
	m := join(parts...)
	r, err := Humanoid(m, Options{Fingers: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Bones) != len(HumanoidBones)+30 {
		t.Fatalf("%d bones, want 15 more a hand; warnings %+v", len(r.Bones), r.Warnings)
	}
	for name, v := range ends {
		if w := weightWhere(r, r.Influences[v], func(n string) bool { return strings.HasPrefix(n, "Left"+name) }); w < 0.95 {
			t.Errorf("the tip of the %s at %v weighs %.2f on its bones", name, m.Positions[v], w)
		}
	}
	// Nor does a vertex on the way there follow another finger.
	for name, from := range first {
		for v := from; v <= ends[name]; v++ {
			if m.Positions[v][0] < x+.03 {
				continue
			}
			if w := weightWhere(r, r.Influences[v], func(n string) bool { return strings.HasPrefix(n, "Left"+name) }); w < 0.95 {
				t.Errorf("the %s at %v weighs %.2f on its bones", name, m.Positions[v], w)
			}
		}
	}
	if _, err := Quadruped(loadOBJ(t, dogOBJ), Options{Fingers: true}); err == nil {
		t.Error("a quadruped took fingers")
	}
}

// TestThumbRootEases evens out a step in the weights across the root of a thumb and leaves its far end alone.
func TestThumbRootEases(t *testing.T) {
	const rows = 21
	m, infl := Mesh{}, []Influence{}
	h := &hand{bone: 0, f: &fitter{g: &grid{h: .001}}, fingers: []finger{{name: "Thumb", bone: 1, radius: .01, web: [3]float64{}, joints: [3][3]float64{{0, -.04, 0}, {0, -.01, 0}, {0, .02, 0}}}}}
	for i := range rows {
		for k := range 2 {
			p := [3]float64{.01 * float64(k), .005 * float64(i-rows/2), 0}
			m.Positions, h.local, h.verts = append(m.Positions, p), append(h.local, p), append(h.verts, 2*i+k)
			in := Influence{Weights: [4]float32{1}}
			if p[1] > 0 {
				in.Joints[0] = 1
			}
			infl = append(infl, in)
		}
		if i > 0 {
			a := int32(2 * i)
			m.Triangles = append(m.Triangles, [3]int32{a - 2, a - 1, a}, [3]int32{a, a - 1, a + 1})
		}
	}
	h.ease(m, infl)
	thumb := func(i int) (w float32) {
		for k, j := range infl[2*i].Joints {
			if j == 1 {
				w += infl[2*i].Weights[k]
			}
		}
		return w
	}
	for i := 1; i < rows; i++ {
		if d := thumb(i) - thumb(i-1); d < -1e-6 || d > .35 {
			t.Errorf("the thumb's weight steps by %.2f at row %d", d, i)
		}
	}
	if thumb(0) != 0 || thumb(rows-1) != 1 {
		t.Errorf("the ends weigh %.2f and %.2f on the thumb, want 0 and 1", thumb(0), thumb(rows-1))
	}
}
