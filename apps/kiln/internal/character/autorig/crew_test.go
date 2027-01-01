package autorig

import (
	"math"
	"slices"
	"testing"
)

// diver is a figure a metre tall whose only head is its helmet, as a sculpt's groups make one, with the group and the piece of each solid: a panel on the breast, a pack with tanks and hoses, boots of a shaft, a sole and treads, and gloves with a thumb held out.
func diver() (Mesh, [][2]string) {
	var names [][2]string
	var parts []Mesh
	put := func(group, name string, m Mesh) {
		names, parts = append(names, [2]string{group, name}), append(parts, m)
	}
	put("suit", "torso", sweep([][3]float64{{0, 0.24, 0}, {0, 0.62, 0}}, func(t float64) float64 { return 0.13 - 0.06*t*t }))
	put("suit", "neck", tube(0.05, [3]float64{0, 0.58, 0}, [3]float64{0, 0.7, 0}))
	put("helmet", "bowl", ellipsoid([3]float64{0, 0.79, 0}, [3]float64{0.18, 0.19, 0.18}))
	put("helmet", "visor", ellipsoid([3]float64{0, 0.79, 0.12}, [3]float64{0.12, 0.12, 0.09}))
	put("plate", "panelBox", box([3]float64{-0.06, 0.44, 0.08}, [3]float64{0.06, 0.53, 0.15}))
	put("plate", "panelFace", box([3]float64{-0.05, 0.45, 0.145}, [3]float64{0.05, 0.52, 0.155}))
	put("plate", "knob", ellipsoid([3]float64{0.03, 0.47, 0.157}, [3]float64{0.01, 0.01, 0.01}))
	put("backpack", "case", box([3]float64{-0.1, 0.34, -0.22}, [3]float64{0.1, 0.62, -0.1}))
	for _, s := range []float64{1, -1} {
		put("suit", "sleeve", tube(0.036, [3]float64{s * 0.08, 0.53, 0}, [3]float64{s * 0.19, 0.41, 0}, [3]float64{s * 0.26, 0.32, 0}))
		put("gloves", "palm", sweep([][3]float64{{s * 0.24, 0.345, 0}, {s * 0.33, 0.225, 0}}, func(float64) float64 { return 0.045 }))
		put("suit", "leg", tube(0.045, [3]float64{s * 0.06, 0.31, 0}, [3]float64{s * 0.065, 0.1, 0}))
		put("boots", "shaft", tube(0.06, [3]float64{s * 0.07, 0.19, -0.01}, [3]float64{s * 0.07, 0.07, -0.01}, [3]float64{s * 0.07, 0.065, 0.09}))
		put("boots", "sole", box([3]float64{s*0.07 - 0.065, 0.005, -0.08}, [3]float64{s*0.07 + 0.065, 0.03, 0.16}))
		for z := -0.05; z < 0.15; z += 0.06 {
			put("boots", "tread", box([3]float64{s*0.07 - 0.07, 0, z}, [3]float64{s*0.07 + 0.07, 0.015, z + 0.02}))
		}
		put("backpack", "tank", tube(0.03, [3]float64{s * 0.05, 0.38, -0.235}, [3]float64{s * 0.05, 0.55, -0.235}))
		put("backpack", "hose", tube(0.012, [3]float64{s * 0.06, 0.58, -0.12}, [3]float64{s * 0.12, 0.64, -0.05}, [3]float64{s * 0.13, 0.57, 0.08}, [3]float64{s * 0.05, 0.5, 0.12}))
	}
	return join(parts...), names
}

// TestHelmetIsTheHead rigs the diver without a landmark: the neck is under the helmet, and what it wears turns with the trunk, each thing as one.
func TestHelmetIsTheHead(t *testing.T) {
	m, names := diver()
	pm := splitPieces(m)
	given := NameParts(m, func(v int) (string, string) { n := names[pm.of[v]]; return n[0], n[1] })
	r, err := Humanoid(m, Options{Names: given.In(m, func(p [3]float64) [3]float64 { return p })})
	if err != nil {
		t.Fatal(err)
	}
	lm := landmarks(r)
	if y := lm["neck"].Pos[1]; y < 0.54 || y > 0.63 {
		t.Errorf("the neck is at %.3f, not under the helmet", y)
	}
	if y := lm["head"].Pos[1]; y < 0.58 || y > 0.68 {
		t.Errorf("the head turns at %.3f", y)
	}
	for i, p := range r.Pieces {
		want, ok := map[string][]string{"helmet": {"Head"}, "plate": {"Chest"}, "backpack": {"Chest"}, "boots": {"LeftFoot", "RightFoot"}}[names[i][0]]
		if got := solelyOn(r, &p); ok && !slices.Contains(want, got) {
			t.Errorf("%s/%s (piece %d) follows %q", names[i][0], names[i][1], i+1, got)
		}
	}
	for _, s := range []string{"L", "R"} {
		w, tip := lm["wrist."+s].Pos, lm["handTip."+s].Pos
		if off := math.Abs(tip[2]-w[2]) / length(sub(tip, w)); off > 0.1 {
			t.Errorf("the hand %s points %.2f off the arm", s, off)
		}
	}
}

// TestHandPointsPastItsThumb finds the way of a glove whose thumb and the cuff pull its middle to one side.
func TestHandPointsPastItsThumb(t *testing.T) {
	m := join(tube(0.02, [3]float64{0, 0, 0}, [3]float64{0.1, 0, 0}, [3]float64{0.2, 0, 0}), tube(0.02, [3]float64{0.05, 0, 0.01}, [3]float64{0.09, 0, 0.1}))
	one := splitPieces(m)
	all := Piece{}
	for _, p := range one.pieces {
		all.verts = append(all.verts, p.verts...)
	}
	one.pieces = []Piece{all}
	d := &dressed{pieceMesh: one}
	if dir := d.reach(0, [3]float64{}, [3]float64{0.1, 0, 0.04}, [3]float64{0.3, 0, 0}); math.Abs(dir[2]) > 0.03 {
		t.Errorf("the hand points %v", dir)
	}
}

// TestHeadUnderHelmet leaves a helmet worn over a head a cover of it, and a face on a breast no head.
func TestHeadUnderHelmet(t *testing.T) {
	m, names := diver()
	for _, head := range []bool{false, true} {
		if head {
			m, names = join(m, ellipsoid([3]float64{0, 0.77, 0.01}, [3]float64{0.1, 0.13, 0.1})), append(names, [2]string{"head", "skull"})
		}
		pm := splitPieces(m)
		n := NameParts(m, func(v int) (string, string) { n := names[pm.of[v]]; return n[0], n[1] })
		d := dress(m, pm, n.In(m, func(p [3]float64) [3]float64 { return p }))
		if got := d.helm >= 0; got == head {
			t.Errorf("with a head in it %v, the helmet is the head: %v", head, got)
		}
		for i := range names {
			if names[i][1] == "panelFace" && !head && d.kind[i] != partPlate {
				t.Errorf("the panel's face is kind %d", d.kind[i])
			}
		}
	}
}

// TestBootsThatTouch keeps two boots that lie against each other, each of several solids, a boot a side.
func TestBootsThatTouch(t *testing.T) {
	m, names := diver()
	for v, p := range m.Positions {
		if p[1] < 0.2 {
			// Closer together, to where the soles meet.
			m.Positions[v][0] -= math.Copysign(0.003, p[0])
		}
	}
	pm := splitPieces(m)
	n := NameParts(m, func(v int) (string, string) { n := names[pm.of[v]]; return n[0], n[1] })
	d := dress(m, pm, n.In(m, func(p [3]float64) [3]float64 { return p }))
	for i := range names {
		if names[i][0] != "boots" {
			continue
		}
		if s := d.shoe(i); s == &d.pieces[i] || s.Min[0] < -0.01 && s.Max[0] > 0.01 {
			t.Errorf("%s (piece %d) is of a boot from %.3f to %.3f", names[i][1], i+1, s.Min[0], s.Max[0])
		}
	}
}

// TestThumbStartsInTheHand moves the root of a thumb out of the hollow of a cuff, where the wrist is, into the glove.
func TestThumbStartsInTheHand(t *testing.T) {
	g, _ := newGrid(box([3]float64{-0.05, 0.1, -0.02}, [3]float64{0.05, 0.3, 0.02}), 40)
	h := &hand{f: &fitter{g: g, body: g.solid}}
	to := [3]float64{0.03, 0.2, 0}
	if p := h.inward([3]float64{}, to); p[1] < 0.09 || p[1] > 0.13 {
		t.Errorf("the root is at %.3f", p)
	}
	if from := [3]float64{0.01, 0.15, 0}; h.inward(from, to) != from {
		t.Errorf("a root in the hand moves from %.3f", from)
	}
	// The palm of a mitten is narrower at the root of the thumb than at the knuckles.
	g, _ = newGrid(join(box([3]float64{-0.03, 0, -0.02}, [3]float64{0.03, 0.06, 0.02}), box([3]float64{-0.06, 0.06, -0.03}, [3]float64{0.06, 0.2, 0.03})), 60)
	h = &hand{f: &fitter{g: g, body: g.solid, layerComps: make([][]int, g.ny)}, length: 0.2, axes: [3][3]float64{{1}, {0, 1}, {0, 0, 1}}}
	if p := h.innerThumb().joints[0]; !g.solid[g.idx(g.cell(p))] {
		t.Errorf("the thumb of a mitten starts at %.3f, outside it", p)
	}
}
