package autorig

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// gnome is a stout figure a metre tall of closed solids that lie on and in each other, as kiln sculpt's separate groups make one, with the name of each solid in turn.
func gnome() (Mesh, []string) { return gnomeIn(false) }

// gnomeIn is the gnome in its boots, or in boots that are one solid with the leg in them, up to under the tunic, with a cuff wider than it.
func gnomeIn(fused bool) (Mesh, []string) {
	var names []string
	var parts []Mesh
	put := func(name string, m Mesh) {
		names, parts = append(names, name), append(parts, m)
	}
	put("tunic", sweep([][3]float64{{0, 0.19, 0}, {0, 0.56, 0}}, func(t float64) float64 { return 0.14 - 0.06*t*t }))
	put("belt", tube(0.142, [3]float64{0, 0.3, 0}, [3]float64{0, 0.34, 0}))
	put("bag", box([3]float64{0.08, 0.21, 0.09}, [3]float64{0.18, 0.31, 0.15}))
	put("head", ellipsoid([3]float64{0, 0.67, 0.01}, [3]float64{0.13, 0.14, 0.13}))
	put("beard", ellipsoid([3]float64{0, 0.58, 0.1}, [3]float64{0.09, 0.09, 0.045}))
	put("cap", ellipsoid([3]float64{0, 0.87, 0}, [3]float64{0.28, 0.13, 0.28}))
	for _, s := range []float64{1, -1} {
		put("sleeves", tube(0.036, [3]float64{s * 0.07, 0.48, 0}, [3]float64{s * 0.17, 0.37, 0}, [3]float64{s * 0.215, 0.29, 0}))
		put("cuffs", tube(0.042, [3]float64{s * 0.198, 0.32, 0}, [3]float64{s * 0.217, 0.286, 0}))
		put("hands", ellipsoid([3]float64{s * 0.235, 0.245, 0.005}, [3]float64{0.036, 0.05, 0.042}))
		if fused {
			put("boots", sweep([][3]float64{{s * 0.06, 0.25, 0}, {s * 0.06, 0.05, 0}, {s * 0.065, 0.05, 0.11}}, func(t float64) float64 {
				if y := 0.25 - 0.31*t; y > 0.17 {
					return 0.044
				} else if y > 0.13 {
					return 0.064
				}
				return 0.05
			}))
			continue
		}
		put("legs", tube(0.04, [3]float64{s * 0.052, 0.27, 0}, [3]float64{s * 0.055, 0.08, 0}))
		put("boots", tube(0.052, [3]float64{s * 0.06, 0.165, -0.01}, [3]float64{s * 0.06, 0.055, -0.01}, [3]float64{s * 0.07, 0.052, 0.1}))
	}
	return join(parts...), names
}

// rangesOf names the solids of m, made by join, as PartName's ranges of vertices.
func rangesOf(m Mesh, names []string) []PartName {
	pm := splitPieces(m)
	var out []PartName
	for i, n := range names {
		vs := pm.pieces[i].Vertices
		out = append(out, PartName{Name: n, From: int(slices.Min(vs)), To: int(slices.Max(vs)) + 1})
	}
	return out
}

// checkShells poses the figure as clips do and fails when a solid leaves it or crumples.
func checkShells(t *testing.T, m Mesh, r *Result, names []string) {
	t.Helper()
	loose, folded := Shells(m, r.Bones, r.Influences)
	for _, l := range loose {
		t.Errorf("%s (piece %d) comes %.3f off %s", names[l.Piece], l.Piece+1, l.Gap, names[l.From])
	}
	for _, f := range folded {
		if names[f.Piece] != "body" && f.Share > FoldedShare {
			t.Errorf("%s (piece %d) folds over %.0f%% of its surface", names[f.Piece], f.Piece+1, 100*f.Share)
		}
	}
}

// TestShellsKeepTogether rigs a gnome of separate shells with and without the names of its parts: each moves with what it is, and none leaves the figure in any pose clips take.
func TestShellsKeepTogether(t *testing.T) {
	m, names := gnome()
	wrong := slices.Clone(names)
	for i, n := range wrong {
		// Names that contradict the shapes, and one that says nothing.
		if to, ok := map[string]string{"cap": "boots", "boots": "hat", "tunic": "blob", "hands": "shoes"}[n]; ok {
			wrong[i] = to
		}
	}
	for _, c := range []struct {
		name  string
		names []PartName
	}{{"names", rangesOf(m, names)}, {"no names", nil}, {"wrong names", rangesOf(m, wrong)}} {
		t.Run(c.name, func(t *testing.T) {
			r, err := Humanoid(m, Options{Names: c.names, AutoSkirt: true})
			if err != nil {
				t.Fatal(err)
			}
			if r.Jointed || len(r.Pieces) != len(names) {
				t.Fatalf("jointed %v with %d pieces, want a dressed figure of %d", r.Jointed, len(r.Pieces), len(names))
			}
			for _, w := range r.Warnings {
				t.Errorf("warning %+v", w)
			}
			checkShells(t, m, r, names)
			for i, p := range r.Pieces {
				side := "Left"
				if p.Center[0] < 0 {
					side = "Right"
				}
				want := map[string]string{"head": "Head", "cap": "Head", "beard": "Head", "bag": "Hips", "hands": side + "Hand", "cuffs": side + "LowerArm", "boots": side + "Foot"}[names[i]]
				if got := solelyOn(r, &p); want != "" && got != want {
					t.Errorf("%s follows %q, want %s alone", names[i], got, want)
				}
				if names[i] != "tunic" && names[i] != "belt" {
					continue
				}
				for _, v := range p.Vertices {
					for k, x := range r.Influences[v].Weights {
						if b := r.Bones[r.Influences[v].Joints[k]].Name; x > 0 && LimbBone(b) {
							t.Fatalf("the %s follows %s", names[i], b)
						}
					}
				}
			}
		})
	}
}

// TestShellsShoulderHeight finds the shoulders of a stout gnome up where its sleeves go into the tunic, above the chest, and not down where the arms part from the barrel of it.
func TestShellsShoulderHeight(t *testing.T) {
	m, names := gnome()
	r, err := Humanoid(m, Options{Names: rangesOf(m, names), AutoSkirt: true})
	if err != nil {
		t.Fatal(err)
	}
	chest, neck := r.Bones[boneNamed(t, r, "Chest")].Head[1], r.Bones[boneNamed(t, r, "Neck")].Head[1]
	for _, n := range []string{"Left", "Right"} {
		if at := r.Bones[boneNamed(t, r, n+"UpperArm")].Head; at[1] < chest+0.3*(neck-chest) || math.Abs(at[0]) < 0.05 {
			t.Errorf("the %s shoulder is at %.3f, want it above the chest at %.3f, under the neck at %.3f", n, at, chest, neck)
		}
	}
}

// TestShellsBootWithItsLeg puts the ankle of a boot that is one solid with its leg in the foot under the shaft: in the sole, it would leave the knee to crush the cuff. The boot bends across its instep, its toes whole.
func TestShellsBootWithItsLeg(t *testing.T) {
	m, names := gnomeIn(true)
	for _, n := range [][]PartName{rangesOf(m, names), nil} {
		r, err := Humanoid(m, Options{Names: n, AutoSkirt: true})
		if err != nil {
			t.Fatal(err)
		}
		checkShells(t, m, r, names)
		if at := r.Bones[boneNamed(t, r, "LeftFoot")].Head; at[1] < 0.035 || at[1] > 0.1 || math.Abs(at[2]) > 0.02 {
			t.Errorf("with names %v: the ankle is at %.3f", n != nil, at)
		}
		for i, p := range r.Pieces {
			foot := uint16(boneNamed(t, r, "LeftFoot"))
			if names[i] != "boots" || p.Center[0] < 0 {
				continue
			}
			for _, v := range p.Vertices {
				q, x := m.Positions[v], 0.0
				for k, j := range r.Influences[v].Joints {
					if j == foot {
						x += float64(r.Influences[v].Weights[k])
					}
				}
				if q[2] > 0.1 && x < 0.98 || q[1] > 0.16 && x > 0.01 {
					t.Fatalf("with names %v: the boot follows its foot by %.2f at %.3f, want its toes to and its shaft not", n != nil, x, q)
				}
			}
		}
	}
}

// TestShellsFindsBroken wrecks a good rig as the voxels once did: hands left on the hips, boots on the head, a boot bent at its middle and a cap on the chest are found.
func TestShellsFindsBroken(t *testing.T) {
	m, names := gnome()
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pm := splitPieces(m)
	broken := func(part string, weigh func(p [3]float64) Influence) ([]LoosePiece, []FoldedPiece) {
		infl := slices.Clone(r.Influences)
		i := slices.Index(names, part)
		for _, v := range pm.pieces[i].Vertices {
			infl[v] = weigh(m.Positions[v])
		}
		return Shells(m, r.Bones, infl)
	}
	whole := func(bone string) func([3]float64) Influence {
		in := Influence{Joints: [4]uint16{boneNamed(t, r, bone)}, Weights: [4]float32{1}}
		return func([3]float64) Influence { return in }
	}
	for part, bone := range map[string]string{"hands": "Hips", "boots": "Head", "bag": "LeftHand"} {
		loose, _ := broken(part, whole(bone))
		if !slices.ContainsFunc(loose, func(l LoosePiece) bool { return names[l.Piece] == part }) {
			t.Errorf("the %s on %s are not found loose: %v", part, bone, loose)
		}
	}
	shin, foot := whole("LeftLowerLeg")([3]float64{}), whole("LeftFoot")([3]float64{})
	_, folded := broken("boots", func(p [3]float64) Influence {
		if p[1] > 0.1 {
			return shin
		}
		return foot
	})
	if !slices.ContainsFunc(folded, func(f FoldedPiece) bool { return names[f.Piece] == "boots" && f.Share > FoldedShare }) {
		t.Errorf("a boot bent at its middle is not found folded: %v", folded)
	}
}

// TestPlatesStaySolid puts armour on a body in one skin: the body bends at every joint and each plate turns with one bone, but for cloth that runs over a joint.
func TestPlatesStaySolid(t *testing.T) {
	body := loadOBJ(t, humanOBJ)
	bare, err := Humanoid(body, Options{})
	if err != nil {
		t.Fatal(err)
	}
	lm := landmarks(bare)
	names := []string{"body"}
	parts := []Mesh{body}
	along := func(name, from, to string, a, b, r float64) {
		p, q := lm[from].Pos, lm[to].Pos
		names, parts = append(names, name), append(parts, tube(r, lerp(p, q, a), lerp(p, q, b)))
	}
	_, hi := bounds(body)
	lo, _ := bounds(body)
	h := hi[1] - lo[1]
	along("LeftLowerArm", "elbow.L", "wrist.L", 0.15, 0.85, 0.035*h)
	along("RightLowerArm", "elbow.R", "wrist.R", 0.15, 0.85, 0.035*h)
	along("LeftLowerLeg", "knee.L", "ankle.L", 0.15, 0.8, 0.042*h)
	along("RightLowerLeg", "knee.R", "ankle.R", 0.15, 0.8, 0.042*h)
	for _, s := range []string{"L", "R"} {
		side := map[string]string{"L": "Left", "R": "Right"}[s]
		// A cop at each elbow and knee, with either bone, and a pauldron with a stud on it.
		names = append(names, side+"UpperArm|"+side+"LowerArm", side+"UpperLeg|"+side+"LowerLeg", side+"UpperArm", side+"UpperArm")
		shoulder := lerp(lm["shoulder."+s].Pos, lm["elbow."+s].Pos, 0.15)
		stud := shoulder
		stud[1] += 0.062 * h
		parts = append(parts, ellipsoid(lm["elbow."+s].Pos, [3]float64{0.036 * h, 0.036 * h, 0.036 * h}), ellipsoid(lm["knee."+s].Pos, [3]float64{0.05 * h, 0.045 * h, 0.05 * h}), ellipsoid(shoulder, [3]float64{0.062 * h, 0.062 * h, 0.062 * h}), ellipsoid(stud, [3]float64{0.01 * h, 0.01 * h, 0.01 * h}))
	}
	m := join(parts...)
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Jointed {
		t.Fatal("taken for a jointed figure")
	}
	checkShells(t, m, r, names)
	for i, p := range r.Pieces {
		if got := solelyOn(r, &p); i > 0 && !slices.Contains(strings.Split(names[i], "|"), got) {
			t.Errorf("the plate on %s follows %q", names[i], got)
		}
	}
	moved := 0.0
	for v := range body.Positions {
		for b, bn := range r.Bones {
			moved = math.Max(moved, math.Abs(float64(weightOn(r.Influences[v], uint16(b))-weightOn(bare.Influences[v], boneNamed(t, bare, bn.Name)))))
		}
	}
	if moved > 0.35 {
		t.Errorf("the plates change a weight of the body under them by %.2f", moved)
	}
}

// TestShoesInOneSolid gives each side of two shoes that touch, one solid of a sculpt, its own foot.
func TestShoesInOneSolid(t *testing.T) {
	body := loadOBJ(t, humanOBJ)
	lo, hi := bounds(body)
	h := hi[1] - lo[1]
	mid := (lo[0] + hi[0]) / 2
	m := join(body, tube(0.03*h, [3]float64{mid - 0.09*h, lo[1] + 0.03*h, 0.02 * h}, [3]float64{mid, lo[1] + 0.03*h, 0.02 * h}, [3]float64{mid + 0.09*h, lo[1] + 0.03*h, 0.02 * h}))
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for v := len(body.Positions); v < len(m.Positions); v++ {
		x := m.Positions[v][0] - mid
		want := boneNamed(t, r, "LeftFoot")
		if x < 0 {
			want = boneNamed(t, r, "RightFoot")
		}
		if math.Abs(x) > 0.01*h && weightOn(r.Influences[v], want) < 0.999 {
			t.Fatalf("the shoe at %.3f follows %v", x, r.Influences[v])
		}
	}
}

// TestPartNames takes names through a .glb's extras: written for a mesh, they find the same solids of it scaled, turned and with its vertices in another order.
func TestPartNames(t *testing.T) {
	m, names := gnome()
	pm := splitPieces(m)
	n := NameParts(m, func(v int) (string, string) { return names[pm.of[v]], "part" })
	if n == nil || len(n.Solids) != len(names) {
		t.Fatalf("named %v", n)
	}
	turned := Mesh{Positions: make([][3]float64, len(m.Positions))}
	last := int32(len(m.Positions) - 1)
	for v, p := range m.Positions {
		// Facing -Z, twice as big, and the vertices the other way round.
		turned.Positions[int(last)-v] = [3]float64{-2 * p[0], 2*p[1] + 5, -2 * p[2]}
	}
	for _, t := range m.Triangles {
		turned.Triangles = append(turned.Triangles, [3]int32{last - t[0], last - t[1], last - t[2]})
	}
	tp := splitPieces(turned)
	got := tp.nameTheirs(n.In(turned, func(p [3]float64) [3]float64 { return [3]float64{-p[0], p[1], -p[2]} }))
	for i := range tp.pieces {
		if want := names[pm.of[int(last)-int(tp.pieces[i].Vertices[0])]]; !slices.Equal(got[i], []string{want, "part"}) {
			t.Errorf("piece %d is %v, want %s", i+1, got[i], want)
		}
	}
	joint := [3]float64{.1, .2, .3}
	n = n.WithJoints(m, map[string][3]float64{"elbow.L": joint})
	at := n.JointsIn(turned, func(p [3]float64) [3]float64 { return [3]float64{-p[0], p[1], -p[2]} })["elbow.L"]
	// The turn stands the model, which faces -Z, in the canonical frame, where its joint is turned with it.
	if want := [3]float64{-2 * joint[0], 2*joint[1] + 5, -2 * joint[2]}; length(sub(at, want)) > .01 {
		t.Errorf("the elbow of the turned model is at %v, want %v", at, want)
	}
	n.Version = 99
	if n.In(m, func(p [3]float64) [3]float64 { return p }) != nil {
		t.Error("names of an unknown version are read")
	}
}

func TestNameNested(t *testing.T) {
	m, names := gnome()
	pm := splitPieces(m)
	path := func(v int) []string { return []string{"figure", names[pm.of[v]], "panel"} }
	if n := NameNested(m, path); n == nil || len(n.Solids) != len(names) {
		t.Fatalf("named %v", n)
	}
	if n := NameNested(m, func(int) []string { return []string{"table", "leg"} }); n != nil {
		t.Errorf("a table keeps names for kiln rig: %v", n)
	}
	for in, want := range map[string]string{
		"leg/cuisse/rim": "cuisse/rim/leg", "leg/mail": "leg/mail", "leg/rim": "leg/rim", "body/arm/couter_1": "couter_1/body/arm", "head/helmet": "head/helmet", "torso/belt": "belt/torso", "leg/sabaton/plate": "sabaton/plate/leg", "leg": "leg",
	} {
		if got := strings.Join(whatFirst(strings.Split(in, "/")), "/"); got != want {
			t.Errorf("%s is %s, want %s", in, got, want)
		}
	}
}

func TestKindOfNames(t *testing.T) {
	for name, want := range map[string]partKind{
		"cap": partHead, "mushroom_hat": partHead, "Eyebrows": partHead, "tunic/forearm": partTorso, "robeBody": partTorso,
		"boots": partFoot, "bootcuffs": partBand, "bootLeg": partLegs, "shoelaces": partFoot, "belt buckle": partBelt, "bag/flap": partBelt, "shoulder_bag": partBelt,
		"backpack": partPack, "straps": partBelt, "sleeveCuff": partBand, "plate/pauldron": partPlate, "plate/tasset": partPlate, "plate/plume": partHead, "kneeCap": partPlate, "socks/leg": partLegs,
		"hoodcape": partCape, "gauntlets": partHand, "left hand": partHand, "staff/orb": partHeld, "blob": partUnknown, "gear": partUnknown, "gear/hose": partUnknown, "headgear": partHead, "elbow": partUnknown, "": partUnknown, "mat_01": partUnknown,
	} {
		if got := kindOf(strings.Split(name, partNameSep)); got != want {
			t.Errorf("%q is kind %d, want %d", name, got, want)
		}
	}
}
