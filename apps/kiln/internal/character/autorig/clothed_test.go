package autorig

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// clothedOBJ is a 1.64 m A-pose humanoid facing +Z, sculpted from testdata/clothed.sculpt.yaml: puffed sleeves, a skirt flaring from the waist (y = 1.0) to a hem 0.44 m out at y = 0.64, wider than the hands reach, and bob hair hanging to y = 1.32, below the jaw. Its hands hang at x = ±0.37 to 0.40, from y = 0.87 down to 0.75.
const clothedOBJ = "testdata/clothed.obj"

func fitClothed(t *testing.T, chains ...string) (Mesh, *Result) {
	t.Helper()
	m := loadOBJ(t, clothedOBJ)
	r, err := Humanoid(m, Options{Chains: chains})
	if err != nil {
		t.Fatal(err)
	}
	return m, r
}

// TestHumanoidClothed fits the clothed humanoid: the arms are found as the arms, not followed into the skirt, whose hem is farther from the chest than the hands, so every landmark is detected, the shoulders sit above the chest and the hand tips at the ends of the arms.
func TestHumanoidClothed(t *testing.T) {
	_, r := fitClothed(t)
	if len(r.Warnings) != 0 {
		t.Errorf("warnings: %+v", r.Warnings)
	}
	lm := landmarks(r)
	for _, l := range r.Landmarks {
		if l.Source != Detected {
			t.Errorf("%s is %s, want detected", l.Name, l.Source)
		}
	}
	for _, w := range []struct {
		name string
		want [3]float64
		tol  float64
	}{
		{"shoulder.L", [3]float64{0.13, 1.22, 0}, 0.05},
		{"elbow.L", [3]float64{0.25, 1.07, 0}, 0.05},
		{"handTip.L", [3]float64{0.39, 0.76, 0.03}, 0.04},
		{"knee.L", [3]float64{0.09, 0.48, 0}, 0.04},
	} {
		if d := length(sub(lm[w.name].Pos, w.want)); d > w.tol {
			t.Errorf("%s at %.3f, want within %g of %v (off by %.3f)", w.name, lm[w.name].Pos, w.tol, w.want, d)
		}
		mirror := lm[strings.TrimSuffix(w.name, ".L")+".R"].Pos
		mirror[0] = -mirror[0]
		if d := length(sub(lm[w.name].Pos, mirror)); d > 3*r.VoxelSize {
			t.Errorf("%s and its mirror are %.3f apart", w.name, d)
		}
	}
	for _, s := range []string{".L", ".R"} {
		if sh, ch := lm["shoulder"+s].Pos[1], lm["chest"].Pos[1]; sh < ch {
			t.Errorf("shoulder%s at y = %.3f is below the chest at %.3f", s, sh, ch)
		}
		if c, sh := lm["clavicle"+s].Pos, lm["shoulder"+s].Pos; math.Abs(c[0]) >= math.Abs(sh[0]) {
			t.Errorf("clavicle%s at %.3f is not between the centre and the shoulder at %.3f", s, c, sh)
		}
	}
	// The head turns at the skull base, above the jaw (the head's lowest point is at y = 1.385) and over the neck.
	if h := lm["head"].Pos; h[1] < 1.38 || h[1] > 1.47 || math.Abs(h[2]-0.01) > 0.03 {
		t.Errorf("head at %.3f, want y 1.38 to 1.47 over the neck at z = 0.01", h)
	}
}

// TestHumanoidClothedArmCheck fits the clothed humanoid with the arms' tips placed on the skirt's hem: the fit reports the hand tips it did not find as estimated, with a warning, rather than succeeding silently.
func TestHumanoidClothedArmCheck(t *testing.T) {
	m := loadOBJ(t, clothedOBJ)
	g, _ := newGrid(m, DefaultResolution)
	fit, err := newFitter(g, DefaultResolution, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fit.fit(); err != nil {
		t.Fatal(err)
	}
	// Move the left hand tip to the hem below the knee, as a fit that followed the skirt would, and the right shoulder to the waist.
	l := fit.lm["handTip.L"]
	l.Pos = [3]float64{0.1, 0.4, 0.3}
	fit.lm["handTip.L"] = l
	fit.warnings = nil
	fit.checkArm(0, false, false)
	r := fit.lm["shoulder.R"]
	r.Pos[1] = 0.95
	fit.lm["shoulder.R"] = r
	fit.checkArm(1, false, false)
	if len(fit.warnings) != 2 {
		t.Fatalf("warnings %+v, want one per arm", fit.warnings)
	}
	for _, n := range []string{"handTip.L", "wrist.L", "shoulder.R", "handTip.R"} {
		if fit.lm[n].Source != Estimated {
			t.Errorf("%s is %s, want estimated", n, fit.lm[n].Source)
		}
	}
	if fit.lm["shoulder.L"].Source != Detected {
		t.Errorf("shoulder.L is %s, want detected", fit.lm["shoulder.L"].Source)
	}
}

// rot is a rotation by angle about the X, Y or Z axis (axis 0, 1 or 2).
func rot(axis int, angle float64) [3][3]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	switch axis {
	case 0:
		return [3][3]float64{{1, 0, 0}, {0, c, -s}, {0, s, c}}
	case 1:
		return [3][3]float64{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
	}
	return [3][3]float64{{c, -s, 0}, {s, c, 0}, {0, 0, 1}}
}

func mulMV(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{dot(m[0], v), dot(m[1], v), dot(m[2], v)}
}

func mulMM(a, b [3][3]float64) (out [3][3]float64) {
	for i := range 3 {
		for j := range 3 {
			out[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return out
}

// affine is p -> m p + t.
type affine struct {
	m [3][3]float64
	t [3]float64
}

func (a affine) apply(p [3]float64) [3]float64 { return add(mulMV(a.m, p), a.t) }

// pose skins m to r's bones, each bone in turns rotating about its head by its rotation, with linear blend skinning, as a game engine poses the rig.
func pose(m Mesh, r *Result, turns map[string][3][3]float64) [][3]float64 {
	world := make([]affine, len(r.Bones))
	for i, b := range r.Bones {
		local := affine{m: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
		if q, ok := turns[b.Name]; ok {
			local = affine{m: q, t: sub(b.Head, mulMV(q, b.Head))}
		}
		if b.Parent >= 0 {
			p := world[b.Parent]
			local = affine{m: mulMM(p.m, local.m), t: p.apply(local.t)}
		}
		world[i] = local
	}
	out := make([][3]float64, len(m.Positions))
	for v, p := range m.Positions {
		in := r.Influences[v]
		for k := range 4 {
			if w := float64(in.Weights[k]); w > 0 {
				out[v] = add(out[v], scale(world[in.Joints[k]].apply(p), w))
			}
		}
	}
	return out
}

// maxStretch is the largest ratio of an edge's posed length to its rest length over the triangles whose three vertices keep says to.
func maxStretch(m Mesh, posed [][3]float64, keep func(p [3]float64) bool) (worst float64, edges int) {
	for _, t := range m.Triangles {
		if !keep(m.Positions[t[0]]) || !keep(m.Positions[t[1]]) || !keep(m.Positions[t[2]]) {
			continue
		}
		for e := range 3 {
			a, b := t[e], t[(e+1)%3]
			if rest := length(sub(m.Positions[a], m.Positions[b])); rest > 1e-6 {
				worst = math.Max(worst, length(sub(posed[a], posed[b]))/rest)
				edges++
			}
		}
	}
	return worst, edges
}

// skirtVertex picks the clothed humanoid's skirt: below the waist, beyond the hips and thighs.
func skirtVertex(p [3]float64) bool {
	return p[1] > 0.64 && p[1] < 0.98 && math.Hypot(p[0], p[2]) > 0.2
}

// layeredOBJ is clothedOBJ's body without hair, sculpted from testdata/layered.sculpt.yaml, in three unjoined layers of cloth: the skirt, an underskirt 1 to 3 cm inside it down to y = 0.69, and a petticoat flaring from the hips to y = 0.76, resting on the thighs.
const layeredOBJ = "testdata/layered.obj"

// meshPieces labels every vertex of m with its piece, the lowest vertex index joined to it through m's triangles.
func meshPieces(m Mesh) []int32 {
	parent := make([]int32, len(m.Positions))
	for i := range parent {
		parent[i] = int32(i)
	}
	var find func(int32) int32
	find = func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, t := range m.Triangles {
		for _, v := range t[1:] {
			a, b := find(t[0]), find(v)
			parent[max(a, b)] = min(a, b)
		}
	}
	out := make([]int32, len(parent))
	for i := range out {
		out[i] = find(int32(i))
	}
	return out
}

// TestHumanoidClothedLegRaise raises the left knee 70 degrees in front. The single skirt of the clothed humanoid, weighted to Hips without chains, stays whole, every edge stretching at most 20%. On the layered humanoid, each layer of cloth stays whole and the layers keep together: the skirt and the underskirt stretch at most 60%, the petticoat, which rests on the raised thigh, at most three and a half times while no chain lifts it off, and no two vertices of different layers within 3 cm of each other at rest move more than 1.8 cm further apart, with or without skirt chains. Weighting the cloth by the body's own weights wherever it touched a leg moved the underskirt 1.5 cm away from the skirt and stretched it 1.9 times.
func TestHumanoidClothedLegRaise(t *testing.T) {
	raise := map[string][3][3]float64{"LeftUpperLeg": rot(0, -1.2)}
	m, r := fitClothed(t)
	if worst, edges := maxStretch(m, pose(m, r, raise), skirtVertex); edges < 500 || worst > 1.2 {
		t.Errorf("clothed skirt: %d edges, stretching up to %.2fx", edges, worst)
	}
	m = loadOBJ(t, layeredOBJ)
	piece := meshPieces(m)
	top := slices.IndexFunc(m.Positions, func(p [3]float64) bool { return p[1] > 1.55 })
	low := map[int32]float64{}
	for v, p := range m.Positions {
		if l, ok := low[piece[v]]; !ok || p[1] < l {
			low[piece[v]] = p[1]
		}
	}
	if len(low) != 4 {
		t.Fatalf("%d pieces, want the body and three layers", len(low))
	}
	for _, chains := range [][]string{nil, {ChainSkirt}} {
		r, err := Humanoid(m, Options{Chains: chains})
		if err != nil {
			t.Fatal(err)
		}
		posed := pose(m, r, raise)
		for pc, l := range low {
			if pc == piece[top] {
				continue
			}
			worst := 0.0
			for _, tr := range m.Triangles {
				if piece[tr[0]] != pc {
					continue
				}
				for e := range 3 {
					a, b := tr[e], tr[(e+1)%3]
					if rest := length(sub(m.Positions[a], m.Positions[b])); rest > 1e-6 {
						worst = math.Max(worst, length(sub(posed[a], posed[b]))/rest)
					}
				}
			}
			limit := 1.6
			if l > 0.74 {
				limit = 3.5 // the petticoat
			}
			if worst > limit {
				t.Errorf("chains %v: the layer reaching down to y = %.2f stretches %.2fx", chains, l, worst)
			}
		}
		gap := 0.0
		for v, p := range m.Positions {
			for u := v + 1; u < len(m.Positions); u++ {
				if piece[u] == piece[v] || piece[u] == piece[top] || piece[v] == piece[top] {
					continue
				}
				if rest := length(sub(m.Positions[u], p)); rest <= 0.03 {
					gap = math.Max(gap, length(sub(posed[u], posed[v]))-rest)
				}
			}
		}
		if gap > 0.018 {
			t.Errorf("chains %v: two layers move %.4f m apart", chains, gap)
		}
	}
}

// TestHumanoidChainsKeepThighCloth raises the layered humanoid's left knee 70 degrees with no chain or helper keyed, as a clip without baked springs plays it: the cloth the fit without chains weights to the raised thigh, the petticoat resting on it, follows the thigh as far with skirt chains as without them, within 7 mm of 47 on average, so adding chains makes such a clip hardly worse. Weighting all of the skirt's cloth to the chains left that cloth with Hips and the chains, 8.5 mm short of where the thigh carries it on average; settle, which bends the knees with the chains lifted as a baked clip has them, takes some.
func TestHumanoidChainsKeepThighCloth(t *testing.T) {
	m := loadOBJ(t, layeredOBJ)
	piece := meshPieces(m)
	body := piece[slices.IndexFunc(m.Positions, func(p [3]float64) bool { return p[1] > 1.55 })]
	raise := map[string][3][3]float64{"LeftUpperLeg": rot(0, -1.2)}
	var posed [2][][3]float64
	var onThigh []int
	for i, chains := range [][]string{nil, {ChainSkirt}} {
		r, err := Humanoid(m, Options{Chains: chains})
		if err != nil {
			t.Fatal(err)
		}
		posed[i] = pose(m, r, raise)
		if i > 0 {
			continue
		}
		thigh := uint16(slices.IndexFunc(r.Bones, func(b Bone) bool { return b.Name == "LeftUpperLeg" }))
		for v, in := range r.Influences {
			if piece[v] == body {
				continue
			}
			for k := range 4 {
				if in.Joints[k] == thigh && in.Weights[k] >= 0.3 {
					onThigh = append(onThigh, v)
				}
			}
		}
	}
	if len(onThigh) < 20 {
		t.Fatalf("%d cloth vertices weighted to the thigh", len(onThigh))
	}
	var moved, apart float64
	for _, v := range onThigh {
		moved += length(sub(posed[0][v], m.Positions[v]))
		apart += length(sub(posed[1][v], posed[0][v]))
	}
	moved /= float64(len(onThigh))
	apart /= float64(len(onThigh))
	if moved < 0.02 || apart > 0.007 {
		t.Errorf("%d cloth vertices on the raised thigh move %.4f m without chains and %.4f m from there with them, want under 0.007", len(onThigh), moved, apart)
	}
}

// TestHumanoidClothedHeadTurn turns the head 35 degrees: the face, from the chin up, turns rigidly with the head, so it does not shear.
func TestHumanoidClothedHeadTurn(t *testing.T) {
	m, r := fitClothed(t)
	head := r.Bones[slices.IndexFunc(r.Bones, func(b Bone) bool { return b.Name == "Head" })].Head
	turn := rot(1, 0.6)
	posed := pose(m, r, map[string][3][3]float64{"Head": turn})
	n := 0
	worst := 0.0
	for v, p := range m.Positions {
		// The face: in front of the hair's cut, from just above the chin to the brow.
		if p[2] < 0.05 || p[1] < 1.40 || p[1] > 1.56 || math.Abs(p[0]) > 0.08 {
			continue
		}
		n++
		rigid := add(head, mulMV(turn, sub(p, head)))
		worst = math.Max(worst, length(sub(posed[v], rigid)))
	}
	if n < 20 {
		t.Fatalf("sampled %d face vertices", n)
	}
	if worst > 0.004 {
		t.Errorf("a face vertex strays %.4f m from the head's rigid turn", worst)
	}
}

// TestHumanoidChains fits hair and skirt chains: eight skirt chains, each under a helper joint under Hips, and seven hair chains under Head, every eighth of the way round it but the face's, each a root, middle and tip joint going down, every joint of them weighted (the coarse fixture has few vertices halfway down its hair), and the skirt and the hanging hair taken by them.
func TestHumanoidChains(t *testing.T) {
	m, plain := fitClothed(t)
	if len(plain.Chains) != 0 || len(plain.Bones) != len(HumanoidBones) {
		t.Fatalf("chains %v and %d bones without asking", plain.Chains, len(plain.Bones))
	}
	_, r := fitClothed(t, ChainHair, ChainSkirt)
	count := map[string]int{}
	for _, c := range r.Chains {
		count[c.Kind]++
		if len(c.Joints) != 3 {
			t.Errorf("chain %v has %d joints", c.Joints, len(c.Joints))
		}
	}
	// Without the face marked, the hair round the back and sides gets chains, but not the locks beside the face (see TestHairFaceLocks).
	if count[ChainSkirt] != 8 || count[ChainHair] != 5 {
		t.Fatalf("chains %v, want 8 skirt and 5 hair", count)
	}
	if want := len(HumanoidBones) + 3*13 + 8; len(r.Bones) != want {
		t.Fatalf("%d bones, want %d", len(r.Bones), want)
	}
	index := map[string]int{}
	for i, b := range r.Bones {
		index[b.Name] = i
	}
	weighted := make([]float64, len(r.Bones))
	for _, in := range r.Influences {
		for k := range 4 {
			weighted[in.Joints[k]] += float64(in.Weights[k])
		}
	}
	for _, c := range r.Chains {
		root := r.Bones[index[c.Joints[0]]]
		want := map[string]string{ChainSkirt: "Hips", ChainHair: "Head"}[c.Kind]
		parent := r.Bones[root.Parent]
		if c.Kind == ChainSkirt {
			// A skirt chain hangs from its helper, at the root's place under Hips, which takes the skirt's top.
			if parent.Name != c.Helper || c.Helper != strings.TrimSuffix(c.Joints[0], "_0")+"_root" || parent.Head != root.Head || weighted[root.Parent] <= 0 {
				t.Errorf("%s hangs from %s at %v (weight %.2f), want its helper %q at %v", c.Joints[0], parent.Name, parent.Head, weighted[root.Parent], c.Helper, root.Head)
			}
			parent = r.Bones[parent.Parent]
		} else if c.Helper != "" {
			t.Errorf("hair chain %v has helper %q", c.Joints, c.Helper)
		}
		if parent.Name != want {
			t.Errorf("%s hangs from %s, want %s", c.Joints[0], parent.Name, want)
		}
		for q, j := range c.Joints {
			b := r.Bones[index[j]]
			if q > 0 && b.Head[1] >= r.Bones[index[c.Joints[q-1]]].Head[1] {
				t.Errorf("%s at %.3f is not below its parent", j, b.Head)
			}
			if weighted[index[j]] <= 0 {
				t.Errorf("%s carries %.2f of the vertices' weight", j, weighted[index[j]])
			}
		}
	}
	chainShare := func(p [3]float64) float64 {
		v := slices.Index(m.Positions, p)
		s := 0.0
		for k := range 4 {
			if int(r.Influences[v].Joints[k]) >= len(HumanoidBones) {
				s += float64(r.Influences[v].Weights[k])
			}
		}
		return s
	}
	for _, p := range m.Positions {
		hem := p[1] > 0.64 && p[1] < 0.72 && math.Hypot(p[0], p[2]) > 0.33
		hair := p[1] < 1.36 && p[1] > 1.32 && math.Hypot(p[0], p[2]) > 0.115 && p[2] < 0
		if (hem || hair) && chainShare(p) < 0.95 {
			t.Errorf("vertex %v weighs %.2f on chains", p, chainShare(p))
		}
	}
	// No edge joins cloth hanging from a chain's root to cloth hanging from its tip: when the springs swing a chain, such an edge would stretch from one end of it to the other.
	if share, worst := chainDepthJumps(m, r, 0.8); share > 0.01 {
		t.Errorf("%.2f%% of the chains' edges jump 0.8 joints further down a chain than their drop explains, the worst %.2f", 100*share, worst)
	}
	// Flaring every skirt chain out at its root and swinging it sideways, as a spin or a gust does, moves the hem without tearing it.
	turns := map[string][3][3]float64{}
	for _, c := range r.Chains {
		if c.Kind == ChainSkirt {
			root := r.Bones[index[c.Joints[0]]].Head
			a := math.Atan2(root[0], root[2])
			// Out about the ring's tangent, then round the vertical.
			out := mulMM(rot(1, a), mulMM(rot(0, -0.35), rot(1, -a)))
			turns[c.Joints[0]] = mulMM(rot(1, 0.15), out)
		}
	}
	posed := pose(m, r, turns)
	worst, _ := maxStretch(m, posed, skirtVertex)
	if worst > 1.6 {
		t.Errorf("a skirt edge stretches %.2fx as the skirt chains swing", worst)
	}
}

// TestHumanoidClothedDeterministic fits the layered humanoid twice with hair and skirt chains: the two fits are the same, down to which small weights fall under minWeight.
func TestHumanoidClothedDeterministic(t *testing.T) {
	m := loadOBJ(t, layeredOBJ)
	a, err := Humanoid(m, Options{Chains: []string{ChainHair, ChainSkirt}})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		b, err := Humanoid(m, Options{Chains: []string{ChainHair, ChainSkirt}})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatal("two fits of one mesh differ")
		}
	}
}

// chainDepthJumps returns the share of the edges of m touching a chain whose two ends hang from depths of the chains (the weight-averaged joint index down them, 0 at a root) more than limit further apart than the edge's drop explains, a chain's depth growing by 2 from its root joint down to its tip joint, and the largest such excess.
func chainDepthJumps(m Mesh, r *Result, limit float64) (share, worst float64) {
	index := map[string]int{}
	for i, b := range r.Bones {
		index[b.Name] = i
	}
	type link struct {
		q    int
		grad float64
	}
	chainOf := map[uint16]link{}
	for _, c := range r.Chains {
		drop := r.Bones[index[c.Joints[0]]].Head[1] - r.Bones[index[c.Joints[2]]].Head[1]
		for q, j := range c.Joints {
			chainOf[uint16(index[j])] = link{q, 2 / math.Max(drop, 1e-6)}
		}
	}
	depth := make([]float64, len(m.Positions))
	grad := make([]float64, len(m.Positions))
	for v, in := range r.Influences {
		for k := range 4 {
			if l, ok := chainOf[in.Joints[k]]; ok && in.Weights[k] > 0 {
				depth[v] += float64(in.Weights[k]) * float64(l.q)
				grad[v] = max(grad[v], l.grad)
			}
		}
	}
	edges, jumps := 0, 0
	seen := map[[2]int32]bool{}
	for _, t := range m.Triangles {
		for e := range 3 {
			a, b := min(t[e], t[(e+1)%3]), max(t[e], t[(e+1)%3])
			if seen[[2]int32{a, b}] || grad[a]+grad[b] == 0 {
				continue
			}
			seen[[2]int32{a, b}] = true
			edges++
			d := math.Abs(depth[a]-depth[b]) - max(grad[a], grad[b])*math.Abs(m.Positions[a][1]-m.Positions[b][1])
			worst = max(worst, d)
			if d > limit {
				jumps++
			}
		}
	}
	if edges == 0 {
		return 0, 0
	}
	return float64(jumps) / float64(edges), worst
}

// TestRigidFeet fits the clothed humanoid and wants each shoe rigid: below the ankle less ankleBand of its height every vertex weighed on the shin or the foot weighs on the foot alone, above it plus ankleSkin of it on the shin alone, so a planted foot under a bending knee keeps its sole on the ground and the shoe turns only at the ankle.
func TestRigidFeet(t *testing.T) {
	m, r := fitClothed(t)
	index := map[string]uint16{}
	for i, b := range r.Bones {
		index[b.Name] = uint16(i)
	}
	ground := math.Inf(1)
	for _, p := range m.Positions {
		ground = math.Min(ground, p[1])
	}
	for _, side := range []string{"Left", "Right"} {
		shin, foot := index[side+"LowerLeg"], index[side+"Foot"]
		ankle := r.Bones[foot].Head[1]
		band, skin := ankleBand*(ankle-ground), ankleSkin*(ankle-ground)
		below, above := 0, 0
		for v, p := range m.Positions {
			var sw, fw float32
			for k := range 4 {
				switch r.Influences[v].Joints[k] {
				case shin:
					sw += r.Influences[v].Weights[k]
				case foot:
					fw += r.Influences[v].Weights[k]
				}
			}
			switch {
			case p[1] < ankle-band-1e-6 && fw > 0:
				below++
				if sw > 0 {
					t.Errorf("%s foot vertex %.3f below the ankle weighs %.2f on the shin", side, p, sw)
				}
			case p[1] > ankle+skin+1e-6 && sw > 0:
				above++
				if fw > 0 {
					t.Errorf("%s shin vertex %.3f above the ankle weighs %.2f on the foot", side, p, fw)
				}
			}
		}
		if below < 20 || above < 20 {
			t.Errorf("%s leg: %d foot and %d shin vertices sampled", side, below, above)
		}
	}
}

// TestHairOffNeck fits the clothed humanoid's hair chains and wants no vertex weighed 0.1 or more on both a hair chain and a bone of the body other than Head, as the neck under the hair, nor on both Head and a hair chain's tip, which the hair's swing would drag apart.
func TestHairOffNeck(t *testing.T) {
	_, r := fitClothed(t, ChainHair)
	hair := map[uint16]int{}
	index := map[string]int{}
	for i, b := range r.Bones {
		index[b.Name] = i
	}
	for _, c := range r.Chains {
		for q, j := range c.Joints {
			hair[uint16(index[j])] = q
		}
	}
	head := uint16(index["Head"])
	bad := 0
	for _, in := range r.Influences {
		var chain, tip, body, held bool
		for k := range 4 {
			if in.Weights[k] < 0.1 {
				continue
			}
			j := in.Joints[k]
			q, h := hair[j]
			switch {
			case h:
				chain, tip = true, tip || q == 2
			case j == head:
				held = true
			case strings.HasSuffix(r.Bones[j].Name, "Shoulder") || strings.HasSuffix(r.Bones[j].Name, "UpperArm"):
				// The bob's ends are one surface with the shoulders they lie on, and blend with them there.
			default:
				body = true
			}
		}
		if chain && body || tip && held {
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%d vertices weigh on hair and the neck or Head and a hair tip", bad)
	}
}

// clothedFace marks the clothed humanoid's head, the ellipsoid inside its bob, as skin, as kiln mesh -toon names a generated character's face.
func clothedFace(m Mesh) []bool {
	skin := make([]bool, len(m.Positions))
	for v, p := range m.Positions {
		dx, dy, dz := p[0]/0.085, (p[1]-1.49)/0.105, (p[2]-0.01)/0.09
		skin[v] = dx*dx+dy*dy+dz*dz < 1.2 && math.Hypot(p[0], p[2]) < 0.098 && p[1] > 1.36
	}
	return skin
}

// TestHairFaceLocks fits the clothed humanoid's hair with and without its face marked as skin. The face stands out of the skull's core as hair does; unmarked, the locks either side of it get no chains, and the gap across it is bare, so no vertex of the face swings with the hair. Marked, the locks get chains, Hair1 and Hair7, and the face, though between them, still carries none of their weight.
func TestHairFaceLocks(t *testing.T) {
	m := loadOBJ(t, clothedOBJ)
	face := clothedFace(m)
	n := 0
	for _, f := range face {
		if f {
			n++
		}
	}
	if n < 50 {
		t.Fatalf("%d face vertices marked", n)
	}
	for _, marked := range []bool{false, true} {
		o := Options{Chains: []string{ChainHair}}
		if marked {
			o.Skin = face
		}
		r, err := Humanoid(m, o)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, c := range r.Chains {
			names = append(names, strings.TrimSuffix(c.Joints[0], "_0"))
		}
		locks := slices.Contains(names, "Hair1") && slices.Contains(names, "Hair7")
		if locks != marked {
			t.Errorf("face marked %v: hair chains %v", marked, names)
		}
		bad, worst := 0, 0.0
		for v, f := range face {
			// Unmarked, the skin under the hair at the sides and back of the head is taken for hair; the face, in front, is not.
			if p := m.Positions[v]; !f || !marked && math.Abs(math.Atan2(p[0], p[2])) > math.Pi/4 {
				continue
			}
			s := 0.0
			for k := range 4 {
				if int(r.Influences[v].Joints[k]) >= len(HumanoidBones) {
					s += float64(r.Influences[v].Weights[k])
				}
			}
			if s > 0 {
				bad++
				worst = max(worst, s)
			}
		}
		if bad > 0 {
			t.Errorf("face marked %v: %d of the %d vertices of the head's skin weigh on the hair chains, up to %.2f", marked, bad, n, worst)
		}
	}
}
