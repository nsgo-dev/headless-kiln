package autorig

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// limbEnds are the joints of toy's left limbs, mirrored for the right ones.
var limbEnds = map[string][3]float64{
	"shoulder": {0.19, 1.36, 0}, "elbow": {0.36, 1.12, 0}, "wrist": {0.50, 0.92, 0}, "handTip": {0.57, 0.82, 0},
	"hip": {0.10, 0.855, 0}, "knee": {0.11, 0.46, 0.01}, "ankle": {0.11, 0.09, 0},
}

// toy is a figure of separate solids facing +Z, 1.66 m tall: a torso, a neck and a head, and in each limb a tube per segment with, given balls, a ball at each joint that reaches over the tubes' ends. It returns each piece's bone, in the order the pieces were added, "" for the torso.
func toy(balls bool) (Mesh, []string) {
	c := &creature{}
	var want []string
	put := func(bone string, m Mesh) {
		c.add(m)
		want = append(want, bone)
	}
	put("", box([3]float64{-0.15, 0.86, -0.09}, [3]float64{0.15, 1.42, 0.09}))
	tube := func(r float64, pts ...[3]float64) Mesh { return sweep(pts, func(float64) float64 { return r }) }
	put("Neck", tube(0.045, [3]float64{0, 1.425, 0}, [3]float64{0, 1.475, 0}))
	put("Head", ellipsoid([3]float64{0, 1.57, 0.01}, [3]float64{0.08, 0.1, 0.09}))
	for _, side := range []string{"Left", "Right"} {
		at := func(name string) [3]float64 {
			p := limbEnds[name]
			if side == "Right" {
				p[0] = -p[0]
			}
			return p
		}
		segment := func(bone, from, to string, r float64) {
			a, b := at(from), at(to)
			gap := 0.005 / length(sub(b, a))
			put(side+bone, tube(r, lerp(a, b, gap), lerp(a, b, 1-gap)))
		}
		segment("UpperArm", "shoulder", "elbow", 0.036)
		segment("LowerArm", "elbow", "wrist", 0.032)
		segment("Hand", "wrist", "handTip", 0.03)
		segment("UpperLeg", "hip", "knee", 0.055)
		segment("LowerLeg", "knee", "ankle", 0.045)
		foot := at("ankle")
		put(side+"Foot", box([3]float64{foot[0] - 0.045, 0, -0.06}, [3]float64{foot[0] + 0.045, 0.085, 0.17}))
		if balls {
			for _, j := range []struct {
				name string
				r    float64
			}{{"shoulder", 0.05}, {"elbow", 0.044}, {"wrist", 0.04}, {"hip", 0.068}, {"knee", 0.064}, {"ankle", 0.055}} {
				put(side+"ball "+j.name, ellipsoid(at(j.name), [3]float64{j.r, j.r, j.r}))
			}
		}
	}
	return c.m, want
}

// ballBones are the bones a joint ball may follow, the two its joint joins.
var ballBones = map[string][]string{
	"shoulder": {"Shoulder", "UpperArm"}, "elbow": {"UpperArm", "LowerArm"}, "wrist": {"LowerArm", "Hand"},
	"hip": {"Hips", "UpperLeg"}, "knee": {"UpperLeg", "LowerLeg"}, "ankle": {"LowerLeg", "Foot"},
}

// solelyOn returns the one bone the piece follows with all its weight, "" when it bends.
func solelyOn(r *Result, p *Piece) string {
	b := r.Influences[p.Vertices[0]].Joints[0]
	for _, v := range p.Vertices {
		if in := r.Influences[v]; in.Joints[0] != b || in.Weights[0] != 1 {
			return ""
		}
	}
	return r.Bones[b].Name
}

// TestSolidPiecesBindRigidly rigs a figure of separate pieces, with joint balls and without: each piece on one segment follows that segment's bone alone, a ball one of the two bones it joins, and only the torso, which runs across the spine's joints, bends. The joints land on the balls.
func TestSolidPiecesBindRigidly(t *testing.T) {
	for _, balls := range []bool{true, false} {
		t.Run(fmt.Sprintf("balls=%v", balls), func(t *testing.T) {
			m, want := toy(balls)
			r, err := Fit(TemplateHumanoid, m, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !r.Jointed || len(r.Pieces) != len(want) {
				t.Fatalf("jointed %v with %d pieces, want %d", r.Jointed, len(r.Pieces), len(want))
			}
			for i := range r.Pieces {
				p := &r.Pieces[i]
				got := solelyOn(r, p)
				var side, joint string
				if n, _ := fmt.Sscanf(want[i], "Leftball %s", &joint); n == 1 {
					side = "Left"
				} else if n, _ := fmt.Sscanf(want[i], "Rightball %s", &joint); n == 1 {
					side = "Right"
				}
				switch {
				case want[i] == "":
					for _, v := range p.Vertices {
						for k, w := range r.Influences[v].Weights {
							if b := r.Bones[r.Influences[v].Joints[k]].Name; w > 0 && !slices.Contains([]string{"Hips", "Spine", "Chest"}, b) {
								t.Fatalf("the torso follows %s by %.2f", b, w)
							}
						}
					}
				case side != "":
					if !p.Ball {
						t.Errorf("the %s ball is not taken for one", want[i])
					}
					if !slices.Contains(ballBones[joint], got[min(len(side), len(got)):]) && !slices.Contains(ballBones[joint], got) {
						t.Errorf("%s follows %q", want[i], got)
					}
				case got != want[i]:
					t.Errorf("the %s piece follows %q", want[i], got)
				}
			}
			if !balls {
				return
			}
			for _, l := range r.Landmarks {
				for name, at := range limbEnds {
					if l.Name == name+".L" && name != "handTip" && length(sub(l.Pos, at)) > 0.004 {
						t.Errorf("%s at %.3f, not at its ball's centre %.3f", l.Name, l.Pos, at)
					}
				}
			}
		})
	}
}

// TestLooseVerticesFollowTheirPiece gives the figure a vertex in a foot that no triangle uses: it moves with the foot.
func TestLooseVerticesFollowTheirPiece(t *testing.T) {
	m, _ := toy(true)
	at := limbEnds["ankle"]
	m.Positions = append(m.Positions, [3]float64{at[0], 0.01, 0.1})
	r, err := Fit(TemplateHumanoid, m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if in := r.Influences[len(r.Influences)-1]; r.Bones[in.Joints[0]].Name != "LeftFoot" || in.Weights[0] != 1 {
		t.Errorf("the loose vertex follows %s by %.2f, want LeftFoot", r.Bones[in.Joints[0]].Name, in.Weights[0])
	}
}

// TestTrunkOfPiecesBindsRigidly: a trunk of a pelvis, a waist and a rib cage bends between them, not inside one, also when an arm held out to one side leaves the two sides unlike each other or a cape hangs behind it; and the ground under both feet follows neither of them.
func TestTrunkOfPiecesBindsRigidly(t *testing.T) {
	whole, want := toy(true)
	for _, c := range []struct{ arm, cape bool }{{}, {arm: true}, {cape: true}} {
		s := splitPieces(whole)
		f := &creature{}
		parts := []string{"Hips", "", "Chest", "Hips"}
		f.add(box([3]float64{-0.14, 0.86, -0.08}, [3]float64{0.14, 0.99, 0.08}))
		f.add(box([3]float64{-0.09, 0.995, -0.06}, [3]float64{0.09, 1.065, 0.06}))
		f.add(box([3]float64{-0.15, 1.07, -0.09}, [3]float64{0.15, 1.42, 0.09}))
		f.add(box([3]float64{-0.5, -0.02, -0.4}, [3]float64{0.5, 0, 0.6}))
		if c.cape {
			f.add(box([3]float64{-0.17, 0.5, -0.12}, [3]float64{0.17, 1.4, -0.092}))
			parts = append(parts, "")
		}
		rest := Mesh{Positions: slices.Clone(whole.Positions)}
		at := limbEnds["shoulder"]
		for i := range s.pieces {
			p := &s.pieces[i]
			if want[i] == "" {
				continue
			}
			rest.Triangles = append(rest.Triangles, p.Triangles(whole)...)
			if c.arm && p.Center[0] > 0.15 && p.Center[1] > 0.8 {
				sin, cos := math.Sincos(50 * math.Pi / 180)
				for _, v := range p.Vertices {
					d := sub(rest.Positions[v], at)
					rest.Positions[v] = add(at, [3]float64{cos*d[0] - sin*d[1], sin*d[0] + cos*d[1], d[2]})
				}
			}
		}
		f.add(rest)
		r, err := Fit(TemplateHumanoid, f.m, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !r.Jointed || len(r.Pieces) != len(parts)+len(want)-1 {
			t.Fatalf("%+v: jointed %v with %d pieces, want %d", c, r.Jointed, len(r.Pieces), len(parts)+len(want)-1)
		}
		for i := range r.Pieces {
			got := solelyOn(r, &r.Pieces[i])
			if got == "" || i < len(parts) && parts[i] != "" && got != parts[i] {
				t.Errorf("%+v: piece %d at %.2f follows %q", c, i, r.Pieces[i].Center, got)
			}
		}
	}
}

// TestAnimalOfSolidsBends checks that an animal built of solids that run into each other keeps the blended weights that hold its joints together, unless asked to move piece by piece.
func TestAnimalOfSolidsBends(t *testing.T) {
	c := &creature{}
	tube := func(r float64, pts ...[3]float64) { c.add(sweep(pts, func(float64) float64 { return r })) }
	c.add(ellipsoid([3]float64{0, 0.7, -0.35}, [3]float64{0.17, 0.17, 0.25}))
	c.add(ellipsoid([3]float64{0, 0.7, 0}, [3]float64{0.16, 0.16, 0.25}))
	c.add(ellipsoid([3]float64{0, 0.72, 0.35}, [3]float64{0.18, 0.19, 0.25}))
	tube(0.08, [3]float64{0, 0.78, 0.45}, [3]float64{0, 1, 0.72})
	c.add(ellipsoid([3]float64{0, 1.03, 0.8}, [3]float64{0.1, 0.1, 0.16}))
	tube(0.035, [3]float64{0, 0.75, -0.5}, [3]float64{0, 0.8, -0.95})
	for _, x := range []float64{-0.13, 0.13} {
		for _, z := range []float64{-0.42, 0.42} {
			tube(0.06, [3]float64{x, 0.68, z}, [3]float64{x, 0.36, z - 0.04})
			tube(0.045, [3]float64{x, 0.4, z - 0.045}, [3]float64{x, 0.06, z})
			c.add(box([3]float64{x - 0.05, 0, z - 0.05}, [3]float64{x + 0.05, 0.08, z + 0.12}))
		}
	}
	for mode, want := range map[string]bool{RigidAuto: false, RigidOn: true} {
		r, err := Quadruped(c.m, Options{Rigid: mode})
		if err != nil {
			t.Fatal(err)
		}
		if r.Jointed != want {
			t.Errorf("-rigid %s: jointed %t, want %t", mode, r.Jointed, want)
		}
	}
	bones, _ := Quadruped(c.m, Options{LandmarksOnly: true})
	if _, jointed := Pieces(c.m, bones.Bones); jointed {
		t.Error("the check takes it for a jointed figure")
	}
}

// TestOrnamentsMoveNoJoint: a lamp on the chest and a bolt on the outside of each elbow and knee are balls near a joint, but no joint balls: the joints stay where the figure has them without.
func TestOrnamentsMoveNoJoint(t *testing.T) {
	plain, _ := toy(false)
	want, err := Fit(TemplateHumanoid, plain, Options{})
	if err != nil {
		t.Fatal(err)
	}
	c := &creature{}
	c.add(plain)
	at := map[string][3]float64{}
	for _, l := range want.Landmarks {
		at[l.Name] = l.Pos
	}
	ball := func(p [3]float64, r float64) { c.add(ellipsoid(p, [3]float64{r, r, r})) }
	ball([3]float64{0, at["chest"][1], 0.095}, 0.025)
	for _, side := range []string{".L", ".R"} {
		ball(add(at["elbow"+side], [3]float64{0, 0, -0.045}), 0.014)
		ball(add(at["knee"+side], [3]float64{0, 0, 0.062}), 0.014)
	}
	r, err := Fit(TemplateHumanoid, c.m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Jointed {
		t.Fatal("the figure is not taken for a jointed one")
	}
	// A shoulder no ball marks is the end of a path traced through voxels an 80th of the figure wide, which a bolt on the arm may move by one of them.
	for _, l := range r.Landmarks {
		if d := length(sub(l.Pos, at[l.Name])); d > 0.025 {
			t.Errorf("%s moved %.3f m to %.3f with ornaments on", l.Name, d, l.Pos)
		}
	}
}

// TestTreadsAreNoLegs: the pieces of a robot whose two struts stand on treads place no joints, since it has no knees or ankles to place, while the same struts on shoes as long are legs.
func TestTreadsAreNoLegs(t *testing.T) {
	for _, treads := range []bool{true, false} {
		c := &creature{}
		c.add(box([3]float64{-0.2, 0.25, -0.18}, [3]float64{0.2, 0.68, 0.18}))
		c.add(ellipsoid([3]float64{0, 0.9, 0}, [3]float64{0.2, 0.22, 0.18}))
		back := -0.05
		if treads {
			back = -0.21
		}
		for _, x := range []float64{-1, 1} {
			arm := func(a, b [3]float64) {
				a[0], b[0] = x*a[0], x*b[0]
				c.add(sweep([][3]float64{a, b}, func(float64) float64 { return 0.03 }))
			}
			arm([3]float64{0.235, 0.6, 0}, [3]float64{0.3, 0.47, 0.06})
			arm([3]float64{0.3, 0.465, 0.065}, [3]float64{0.27, 0.41, 0.2})
			c.add(box([3]float64{x*0.17 - 0.03, 0.12, -0.03}, [3]float64{x*0.17 + 0.03, 0.248, 0.03}))
			c.add(box([3]float64{x*0.17 - 0.05, 0, back}, [3]float64{x*0.17 + 0.05, 0.118, back + 0.42}))
		}
		if at := pieceLandmarks(splitPieces(c.m), c.m, DefaultResolution); (at == nil) != treads {
			t.Errorf("treads %v: the pieces place %d landmarks", treads, len(at))
		}
	}
}

// TestTubeEndsAtBentElbow: a tube along the upper arm whose end lies on an elbow bent by a right angle holds the forearm's bone only for its own thickness and does not run across the joint; a tube that turns the corner does.
func TestTubeEndsAtBentElbow(t *testing.T) {
	bones := []Bone{
		{Name: "LeftUpperArm", Parent: -1, Head: [3]float64{0, 0.32, 0}, Tail: [3]float64{}},
		{Name: "LeftLowerArm", Parent: 0, Head: [3]float64{}, Tail: [3]float64{0, 0, 0.46}},
	}
	spans := func(path ...[3]float64) bool {
		c := &creature{}
		c.add(sweep(path, func(float64) float64 { return 0.058 }))
		return matchPieces(splitPieces(c.m), bones).spans[0][1]
	}
	if spans([3]float64{0, 0.32, 0}, [3]float64{}) {
		t.Error("a tube that ends at the elbow runs across it")
	}
	if !spans([3]float64{0, 0.32, 0}, [3]float64{0, 0.05, 0}, [3]float64{0, 0.015, 0.015}, [3]float64{0, 0, 0.05}, [3]float64{0, 0, 0.46}) {
		t.Error("a tube bent round the elbow does not run across it")
	}
}

// TestContacts compares the pieces found to touch with every pair tried, for a figure with a chain of rings hanging from its chest and a coat of rivets.
func TestContacts(t *testing.T) {
	m, _ := toy(true)
	c := &creature{}
	c.add(m)
	for i := range 40 {
		c.add(box([3]float64{-0.01, 1.3 - 0.02*float64(i), 0.09}, [3]float64{0.01, 1.32 - 0.02*float64(i), 0.11}))
	}
	for i := range 300 {
		a := float64(i) * 2.4
		p := [3]float64{0.15 * math.Cos(a), 0.9 + 0.5*float64(i)/300, 0.09 * math.Sin(a)}
		c.add(box(add(p, [3]float64{-0.006, -0.006, -0.006}), add(p, [3]float64{0.006, 0.006, 0.006})))
	}
	pm := splitPieces(c.m)
	lo, hi := bounds(c.m)
	j := &jointed{pieceMesh: pm, height: hi[1] - lo[1]}
	of := func(i int) bool { return i%3 != 0 }
	got := j.contacts(of)
	pairs := 0
	for i := range pm.pieces {
		var want []contact
		for k := range pm.pieces {
			if k == i || !of(i) {
				continue
			}
			if s := j.touch(&pm.pieces[i], &pm.pieces[k], contactReach*j.height); s > 0 {
				want = append(want, contact{k, s})
			}
		}
		pairs += len(want)
		if !slices.Equal(got[i], want) {
			t.Fatalf("piece %d touches %v, want %v", i, got[i], want)
		}
	}
	if pairs < 300 {
		t.Fatalf("only %d contacts to compare", pairs)
	}
}

// TestRigidModes: off gives a figure of pieces the weights of one that bends, and an unknown rule is refused.
func TestRigidModes(t *testing.T) {
	m, _ := toy(true)
	r, err := Fit(TemplateHumanoid, m, Options{Rigid: RigidOff})
	if err != nil {
		t.Fatal(err)
	}
	mixed := 0
	for _, in := range r.Influences {
		if in.Weights[0] < 0.99 {
			mixed++
		}
	}
	if r.Jointed || mixed < len(m.Positions)/20 {
		t.Errorf("-rigid off: jointed %v, %d of %d vertices blended", r.Jointed, mixed, len(m.Positions))
	}
	if _, err := Fit(TemplateHumanoid, m, Options{Rigid: "maybe"}); err == nil {
		t.Error("an unknown rigid rule passed")
	}
}

// TestOnePieceKeepsItsWeights: a figure of one piece weighs the same whatever the rule for separate pieces.
func TestOnePieceKeepsItsWeights(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	off, err := Fit(TemplateHumanoid, m, Options{Rigid: RigidOff})
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{RigidAuto, RigidOn} {
		r, err := Fit(TemplateHumanoid, m, Options{Rigid: rule})
		if err != nil {
			t.Fatal(err)
		}
		if r.Jointed || !slices.Equal(r.Influences, off.Influences) {
			t.Errorf("-rigid %s: jointed %v, and the weights differ from -rigid off", rule, r.Jointed)
		}
	}
}

// TestBindPiece gives one piece and one span of vertices wholly to a bone each.
func TestBindPiece(t *testing.T) {
	m, want := toy(true)
	ball := slices.Index(want, "Leftball knee")
	shin := slices.Index(want, "LeftLowerLeg")
	s := splitPieces(m)
	from := int(s.pieces[shin].Vertices[0])
	r, err := Fit(TemplateHumanoid, m, Options{Bind: []Binding{{Piece: ball, Bone: "LeftUpperLeg"}, {Piece: -1, From: from, To: from + len(s.pieces[shin].Vertices), Bone: "LeftFoot"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := solelyOn(r, &r.Pieces[ball]); got != "LeftUpperLeg" {
		t.Errorf("the bound ball follows %q", got)
	}
	if got := solelyOn(r, &r.Pieces[shin]); got != "LeftFoot" {
		t.Errorf("the bound shin follows %q", got)
	}
	for _, b := range []Binding{{Piece: 999, Bone: "Hips"}, {Piece: 0, Bone: "Tail"}} {
		if _, err := Fit(TemplateHumanoid, m, Options{Bind: []Binding{b}}); err == nil {
			t.Errorf("binding %+v passed", b)
		}
	}
}

// TestOpenSkinPatchesBend: a figure cut at every joint into open patches, as skin cut away under clothes is, bends as one body; one whose tubes end open inside its joint balls is still made of solids.
func TestOpenSkinPatchesBend(t *testing.T) {
	for _, balls := range []bool{false, true} {
		m, _ := toy(balls)
		s := splitPieces(m)
		open := Mesh{Positions: m.Positions}
		for i := range s.pieces {
			p := &s.pieces[i]
			for _, tri := range p.Triangles(m) {
				// The caps of the tubes meet at their last two vertices.
				if n := int32(len(p.Vertices)); p.Ball || n < 60 || tri[0] < p.Vertices[n-2] {
					open.Triangles = append(open.Triangles, tri)
				}
			}
		}
		if len(open.Triangles) == len(m.Triangles) {
			t.Fatal("no cap was taken off")
		}
		r, err := Fit(TemplateHumanoid, open, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Jointed != balls {
			t.Errorf("open tubes, balls %v: jointed %v", balls, r.Jointed)
		}
	}
}

// TestSplitPieces tells solids apart where they touch: boxes that share a whole face, a tube whose pole collapses, and a surface cut in two along an open rim.
func TestSplitPieces(t *testing.T) {
	stack := &creature{}
	for i := range 3 {
		y := float64(i)
		stack.add(box([3]float64{0, y, 0}, [3]float64{1, y + 1, 1}))
	}
	if n := len(splitPieces(stack.m).pieces); n != 3 {
		t.Errorf("three boxes on one another are %d pieces", n)
	}

	// A solid exported twice in one place moves as one, and one exported with both its sides is a solid and its inside.
	one := box([3]float64{}, [3]float64{1, 1, 1})
	for _, flip := range []bool{false, true} {
		twice, pieces := &creature{}, 1
		twice.add(one)
		again := Mesh{Positions: one.Positions, Triangles: slices.Clone(one.Triangles)}
		if flip {
			pieces = 2
			for i, tr := range again.Triangles {
				again.Triangles[i] = [3]int32{tr[0], tr[2], tr[1]}
			}
		}
		twice.add(again)
		if n := len(splitPieces(twice.m).pieces); n != pieces {
			t.Errorf("a box laid twice in one place, the second turned inside out %v, is %d pieces, want %d", flip, n, pieces)
		}
	}

	pole := ellipsoid([3]float64{}, [3]float64{1, 1, 1})
	// The collapsed triangles of a sphere of quads, whose pole is a row of vertices in one place.
	at := int32(len(pole.Positions))
	pole.Positions = append(pole.Positions, pole.Positions[0], pole.Positions[0])
	pole.Triangles = append(pole.Triangles, [3]int32{at, at + 1, 1}, [3]int32{0, at, at + 1})
	s := splitPieces(pole)
	if len(s.pieces) != 1 || len(s.pieces[0].Vertices) != len(pole.Positions) || !s.pieces[0].Ball || math.Abs(s.pieces[0].Radius-1) > 0.05 {
		t.Errorf("a sphere with a collapsed pole is %d pieces, ball %v of radius %.3f", len(s.pieces), s.pieces[0].Ball, s.pieces[0].Radius)
	}

	cut := &creature{}
	tube := sweep([][3]float64{{}, {0, 1, 0}}, func(float64) float64 { return 0.1 })
	for _, upper := range []bool{false, true} {
		half := Mesh{Positions: tube.Positions}
		for _, tr := range tube.Triangles {
			y := (tube.Positions[tr[0]][1] + tube.Positions[tr[1]][1] + tube.Positions[tr[2]][1]) / 3
			if y > 0.5 == upper {
				half.Triangles = append(half.Triangles, tr)
			}
		}
		cut.add(half)
	}
	if n := len(splitPieces(cut.m).pieces); n != 1 {
		t.Errorf("a tube cut in two along a rim is %d pieces", n)
	}
}

// legs is a body with two legs a gap apart, on Left and Right bones; bind gives each vertex its weights by its height and side.
func legs(gap float64) (Mesh, []Bone) {
	c := &creature{}
	const n = 24
	// A trouser shape in one piece: a grid over the outline of an upside-down U, extruded in depth.
	w := 0.12
	nx := 2*8 + 1
	xs := make([]float64, 0, nx)
	for i := range 9 {
		xs = append(xs, -gap/2-w+w*float64(i)/8)
	}
	for i := range 9 {
		xs = append(xs, gap/2+w*float64(i)/8)
	}
	var m Mesh
	id := map[[3]int]int32{}
	at := func(i, j, k int) int32 {
		key := [3]int{i, j, k}
		if v, ok := id[key]; ok {
			return v
		}
		v := int32(len(m.Positions))
		id[key] = v
		m.Positions = append(m.Positions, [3]float64{xs[i], float64(j) / n, 0.12*float64(k) - 0.06})
		return v
	}
	quad := func(a, b, c, d int32) {
		m.Triangles = append(m.Triangles, [3]int32{a, b, c}, [3]int32{a, c, d})
	}
	solid := func(i, j int) bool { return i >= 0 && i < len(xs)-1 && j >= 0 && j < n && (i != 8 || j >= n*3/4) }
	for i := range len(xs) - 1 {
		for j := range n {
			if !solid(i, j) {
				continue
			}
			quad(at(i, j, 1), at(i+1, j, 1), at(i+1, j+1, 1), at(i, j+1, 1))
			quad(at(i, j, 0), at(i, j+1, 0), at(i+1, j+1, 0), at(i+1, j, 0))
			if !solid(i-1, j) {
				quad(at(i, j, 0), at(i, j, 1), at(i, j+1, 1), at(i, j+1, 0))
			}
			if !solid(i+1, j) {
				quad(at(i+1, j, 0), at(i+1, j+1, 0), at(i+1, j+1, 1), at(i+1, j, 1))
			}
			if !solid(i, j-1) {
				quad(at(i, j, 0), at(i+1, j, 0), at(i+1, j, 1), at(i, j, 1))
			}
			if !solid(i, j+1) {
				quad(at(i, j+1, 0), at(i, j+1, 1), at(i+1, j+1, 1), at(i+1, j+1, 0))
			}
		}
	}
	c.add(m)
	x := gap/2 + w/2
	return c.m, []Bone{
		{Name: "Hips", Parent: -1, Head: [3]float64{0, 0.85, 0}, Tail: [3]float64{0, 1, 0}},
		{Name: "LeftUpperLeg", Parent: 0, Head: [3]float64{x, 0.8, 0}, Tail: [3]float64{x, 0, 0}},
		{Name: "RightUpperLeg", Parent: 0, Head: [3]float64{-x, 0.8, 0}, Tail: [3]float64{-x, 0, 0}},
	}
}

// TestPartLimbs parts two legs whose weights were taken from the distance through the air: the gap between them, however thin, keeps each leg's bone off the other, the blend at the crotch stays, and a sole that wholly follows the other leg goes back to its own.
func TestPartLimbs(t *testing.T) {
	m, bones := legs(0.004)
	infl := make([]Influence, len(m.Positions))
	sole := 0
	for v, p := range m.Positions {
		left := smoothstep(-0.05, 0.05, p[0])
		if p[1] == 0 && p[0] < 0 {
			left = 0.9
			sole++
		}
		w := weights{1: left, 2: 1 - left}
		if p[1] > 0.8 {
			w[0] = 1
		}
		infl[v] = w.influence()
	}
	was := slices.Clone(infl)
	crossed := Crossed(m, bones, infl, 0.1)
	if len(crossed) < sole+20 {
		t.Fatalf("%d vertices found crossed, with %d on the sole alone", len(crossed), sole)
	}
	if n := PartLimbs(m, bones, infl); n < len(crossed) {
		t.Errorf("changed %d vertices of %d crossed ones", n, len(crossed))
	}
	if left := Crossed(m, bones, infl, 0.1); len(left) > 0 {
		t.Errorf("%d vertices still crossed", len(left))
	}
	kept := 0
	for v, p := range m.Positions {
		other := uint16(1)
		if p[0] > 0 {
			other = 2
		}
		share := float32(0)
		for k := range 4 {
			if infl[v].Joints[k] == other {
				share += infl[v].Weights[k]
			}
		}
		switch {
		case p[1] < 0.6 && share > 0.05:
			t.Fatalf("the vertex at %.3f holds %.2f of the other leg", p, share)
		case p[1] > 0.72 && p[1] < 0.8 && math.Abs(p[0]) < 0.03 && share > 0.05:
			kept++
		}
		if p[1] > 0.8 && infl[v] != was[v] {
			t.Fatalf("the body's vertex at %.3f changed", p)
		}
	}
	if kept == 0 {
		t.Error("no blend is left at the crotch")
	}
}

// TestPartLimbsStrap parts legs one of which wears straps, pieces of their own: near the crotch the strap keeps the share of the other leg the skin under it keeps, and at the shin it loses it as the skin does.
func TestPartLimbsStrap(t *testing.T) {
	const gap = 0.01
	m, bones := legs(gap)
	c := &creature{}
	c.add(m)
	strap := func(low, high float64) (int, int) {
		return c.add(box([3]float64{gap/2 - 0.003, low, -0.063}, [3]float64{gap/2 + 0.123, high, 0.063}))
	}
	from, to := strap(0.71, 0.745)
	low, lowEnd := strap(0.3, 0.34)
	m = c.m
	infl := make([]Influence, len(m.Positions))
	for v, p := range m.Positions {
		left := smoothstep(-0.05, 0.05, p[0])
		w := weights{1: left, 2: 1 - left}
		if p[1] > 0.8 {
			w[0] = 1
		}
		infl[v] = w.influence()
	}
	right := func(v int) float64 {
		s := 0.0
		for k := range 4 {
			if infl[v].Joints[k] == 2 {
				s += float64(infl[v].Weights[k])
			}
		}
		return s
	}
	for _, v := range Crossed(m, bones, infl, 0.1) {
		if int(v) >= from && int(v) < to {
			t.Errorf("the strap at the crotch counts as crossed at %.3f", m.Positions[v])
		}
	}
	PartLimbs(m, bones, infl)
	for v := from; v < to; v++ {
		p := m.Positions[v]
		if p[0] > gap {
			continue
		}
		skin, sd := -1, math.Inf(1)
		for w := range from {
			if d := length(sub(m.Positions[w], p)); m.Positions[w][0] > 0 && d < sd {
				skin, sd = w, d
			}
		}
		if s, u := right(v), right(skin); s < 0.2 || math.Abs(s-u) > 0.12 {
			t.Errorf("the strap at %.3f holds %.2f of the other leg, the skin under it %.2f", p, s, u)
		}
	}
	for v := low; v < lowEnd; v++ {
		if s := right(v); s > 0.02 {
			t.Errorf("the strap at the shin holds %.2f of the other leg at %.3f", s, m.Positions[v])
		}
	}
}
