package autorig

import (
	"math"
	"strings"
	"testing"
)

// hollow is a sheet of cloth round a line, open at both ends, whose outside lies r off it: a tube and the one cloth thick inside it, joined at the rims.
func hollow(cloth float64, r func(t float64) float64, pts ...[3]float64) Mesh {
	const ring = 16
	outer, inner := sweep(pts, r), sweep(pts, func(t float64) float64 { return r(t) - cloth })
	rows := (len(outer.Positions) - 2) / ring
	var m Mesh
	m.Positions = append(append(m.Positions, outer.Positions[:rows*ring]...), inner.Positions[:rows*ring]...)
	at := func(side, row, i int) int32 { return int32(side*rows*ring + row*ring + i%ring) }
	quad := func(a, b, c, d int32) { m.Triangles = append(m.Triangles, [3]int32{a, b, c}, [3]int32{a, c, d}) }
	for i := range ring {
		for j := range rows - 1 {
			quad(at(0, j, i), at(0, j, i+1), at(0, j+1, i+1), at(0, j+1, i))
			quad(at(1, j, i), at(1, j+1, i), at(1, j+1, i+1), at(1, j, i+1))
		}
		quad(at(0, 0, i), at(1, 0, i), at(1, 0, i+1), at(0, 0, i+1))
		quad(at(0, rows-1, i), at(0, rows-1, i+1), at(1, rows-1, i+1), at(1, rows-1, i))
	}
	return m
}

// meanShares are the mean weights of the vertices of piece i of r that keep takes, by bone.
func meanShares(m Mesh, r *Result, i int, keep func(p [3]float64) bool) map[string]float64 {
	out, n := map[string]float64{}, 0.0
	for _, v := range r.Pieces[i].Vertices {
		if !keep(m.Positions[v]) {
			continue
		}
		n++
		for k, x := range r.Influences[v].Weights {
			if x > 0 {
				out[r.Bones[r.Influences[v].Joints[k]].Name] += float64(x)
			}
		}
	}
	for b := range out {
		out[b] /= n
	}
	return out
}

// TestSleevesFollowTheArms puts a shirt whose sleeves go round the arms on a figure of separate solids: each sleeve follows the arm in it and the shirt's front the trunk.
func TestSleevesFollowTheArms(t *testing.T) {
	m, names := gnome()
	wrist, elbow, shoulder := [3]float64{0.205, 0.31, 0}, [3]float64{0.17, 0.37, 0}, [3]float64{0.07, 0.48, 0}
	left := func(p [3]float64) [3]float64 { return [3]float64{-p[0], p[1], p[2]} }
	// It is wide where it goes round the trunk, which ends at the shoulders.
	wide := func(t float64) float64 {
		return 0.05 + 0.07*(1-smoothstep(0.05, 0.22, math.Abs(t-0.5)))
	}
	m = join(m, hollow(0.008, wide, wrist, elbow, shoulder, left(shoulder), left(elbow), left(wrist)))
	names = append(names, "shirt")
	r, err := Humanoid(m, Options{Names: rangesOf(m, names), AutoSkirt: true})
	if err != nil {
		t.Fatal(err)
	}
	shirt := len(names) - 1
	for s, side := range []string{"Left", "Right"} {
		sg := sign(s)
		cuff := meanShares(m, r, shirt, func(p [3]float64) bool { return p[0]*sg > 0.18 })
		if x := cuff[side+"LowerArm"] + cuff[side+"UpperArm"]; x < 0.9 {
			t.Errorf("the %s cuff follows its arm by %.2f: %v", side, x, cuff)
		}
		if x := cuff[side+"Hand"]; x > 0 {
			t.Errorf("the %s cuff turns with the hand by %.2f", side, x)
		}
	}
	for b, x := range meanShares(m, r, shirt, func(p [3]float64) bool { return math.Abs(p[0]) < 0.02 && p[2] > 0.09 }) {
		if LimbBone(b) && x > 0.1 {
			t.Errorf("the shirt's front follows %s by %.2f", b, x)
		}
	}
	checkShells(t, m, r, names)
}

// plush is a stout toy on its feet: no legs part its body from them.
func plush() (Mesh, []string) {
	var names []string
	var parts []Mesh
	put := func(name string, m Mesh) { names, parts = append(names, name), append(parts, m) }
	put("torso", ellipsoid([3]float64{0, 0.25, 0}, [3]float64{0.165, 0.2, 0.15}))
	put("head", ellipsoid([3]float64{0, 0.53, 0.01}, [3]float64{0.17, 0.145, 0.15}))
	for _, s := range []float64{1, -1} {
		put("foot", ellipsoid([3]float64{s * 0.085, 0.05, 0.05}, [3]float64{0.06, 0.05, 0.1}))
		put("arm", tube(0.042, [3]float64{s * 0.1, 0.37, 0}, [3]float64{s * 0.2, 0.29, 0.02}, [3]float64{s * 0.28, 0.18, 0.06}))
	}
	return join(parts...), names
}

// TestStoutToyStandsOnItsFeet rigs a body without legs: its crotch is low, its feet carry what stands on them whole, and the belly lets go of them without a seam.
func TestStoutToyStandsOnItsFeet(t *testing.T) {
	m, names := plush()
	r, err := Humanoid(m, Options{Names: rangesOf(m, names)})
	if err != nil {
		t.Fatal(err)
	}
	if y := landmarks(r)["crotch"].Pos[1]; y > 0.12 {
		t.Errorf("the crotch lies %.3f high on a body whose belly is widest at 0.25", y)
	}
	for v, p := range m.Positions {
		leg, foot := 0.0, 0.0
		for k, x := range r.Influences[v].Weights {
			b := r.Bones[r.Influences[v].Joints[k]].Name
			switch {
			case x <= 0:
			case strings.HasSuffix(b, "Leg"):
				leg += float64(x)
			case b == map[bool]string{true: "LeftFoot", false: "RightFoot"}[p[0] > 0]:
				foot += float64(x)
			}
		}
		if leg > 0 {
			t.Fatalf("%v follows a leg the body has none of by %.2f", p, leg)
		}
		if p[1] < 0.05 && math.Abs(p[0]) > 0.04 && foot < 0.99 {
			t.Fatalf("%v, on a foot, follows it by %.2f", p, foot)
		}
		if p[1] > 0.22 && foot > 0 {
			t.Fatalf("%v, on the belly, follows a foot by %.2f", p, foot)
		}
	}
	checkShells(t, m, r, names)
}

// TestStoutToyTailKeepsItsRoot walks from under the belly out along the tail: the feet let go of it gradually, so that a lifted heel does not shear the tail off the rump, and the tail itself follows the trunk alone.
func TestStoutToyTailKeepsItsRoot(t *testing.T) {
	s := &stubs{join: 0.05, belly: 0.24, half: 0.165, back: 0.15}
	bones := []Bone{{Name: "Hips", Parent: -1}, {Name: "LeftFoot"}, {Name: "RightFoot"}}
	var m Mesh
	for i := range 27 {
		m.Positions = append(m.Positions, [3]float64{0.06, 0.1, -0.01 * float64(i)})
	}
	infl := make([]Influence, len(m.Positions))
	for v := range infl {
		infl[v].Weights[0] = 1
	}
	s.bind(m, bones, nil, infl)
	was := 0.0
	for v, in := range infl {
		foot := 0.0
		for k, x := range in.Weights {
			if in.Joints[k] != 0 {
				foot += float64(x)
			}
		}
		if v > 20 && foot > 0 {
			t.Errorf("the tail %d cm behind the middle follows a foot by %.2f", v, foot)
		}
		if v < 8 && foot < 0.5 {
			t.Errorf("%d cm behind the middle the foot carries only %.2f of what stands on it", v, foot)
		}
		if v > 0 && math.Abs(foot-was) > 0.15 {
			t.Errorf("%d cm behind the middle the foot's share jumps from %.2f to %.2f", v, was, foot)
		}
		was = foot
	}
}
