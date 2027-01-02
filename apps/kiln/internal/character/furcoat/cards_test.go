package furcoat

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func growCards(t *testing.T, b *scenemodel.Built, o Options) Stats {
	t.Helper()
	st, err := GrowCards(b, b.Drawables[0], []CardCoat{{Cover: onBody, Options: o}})
	if err != nil {
		t.Fatal(err)
	}
	return st[0]
}

var shag = Options{Length: 0.25, Clump: DefaultClump, Variation: DefaultVariation, Comb: [3]float64{0, -0.4, -0.7}, Seed: 1}

// TestGrowCards checks the locks of a ball: within the budget, over all of it, each from the surface outwards, moving row by row, and the same in every run.
func TestGrowCards(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	st := growCards(t, b, shag)
	p := &d.Parts[len(d.Parts)-1]
	if len(d.Parts) != 4 || !Cards(p) || Shells(&d.Parts[2]) == 0 || Cards(&d.Parts[2]) || Shells(p) != cardLayers || st.Locks == 0 || st.Undercoat == 0 || st.Triangles-st.Undercoat != len(p.Mesh.Indices)/3 || st.Triangles > CardTriangles+UnderTriangles {
		t.Fatalf("%d parts, %d layers, %+v", len(d.Parts), Shells(p), st)
	}
	size := lockSize(p)
	if len(p.Mesh.Positions) != size*st.Locks {
		t.Fatalf("%d locks of %d vertices do not make %d", st.Locks, size, len(p.Mesh.Positions))
	}
	var roots, tips [][3]float64
	for v := range p.Mesh.Positions {
		if first := v - v%lockRow(p); p.Skin.Joints[v] != p.Skin.Joints[first] || p.Skin.Weights[v] != p.Skin.Weights[first] {
			t.Fatalf("vertex %d of lock %d does not move with its row", v%size, v/size)
		}
		if r := norm(array(p.Mesh.Positions[v])); r < 0.43 || r > 0.8 {
			t.Fatalf("vertex %d of lock %d is %.3f m from the middle of a ball of 0.5 m", v%size, v/size, r)
		}
		if v%size == 0 {
			roots, tips = append(roots, rowMiddle(p, v)), append(tips, rowMiddle(p, v+size-lockRow(p)))
		}
	}
	fall := 0.0
	for i := range roots {
		if r := norm(roots[i]); r > 0.51 {
			t.Fatalf("lock %d starts %.3f m above the skin", i, r-0.5)
		}
		fall += (roots[i][1] - tips[i][1]) / float64(len(roots))
	}
	if fall < 0.05 {
		t.Errorf("the locks fall %.3f m on average", fall)
	}
	// Any sixteenth of the locks covers the ball.
	for layer := range cardLayers {
		each := st.Locks / cardLayers
		for _, dir := range [][3]float64{{1}, {-1}, {0, 1}, {0, -1}, {0, 0, -1}} {
			near := math.Inf(1)
			for _, r := range roots[layer*each : (layer+1)*each] {
				near = min(near, norm(sub(r, scale(dir, 0.5))))
			}
			if near > 0.35 {
				t.Errorf("layer %d leaves %v bare for %.2f m", layer, dir, near)
			}
		}
	}
	if got := d.MorphTargets(3); len(got) != 1 || len(got[0].Positions) != len(p.Mesh.Positions) || got[0].Positions[0] == (math3d.Vec3{}) {
		t.Fatalf("the coat has %d shapes", len(got))
	}

	again := pet(t)
	growCards(t, again, shag)
	q := &again.Drawables[0].Parts[3]
	if !reflect.DeepEqual(p.Mesh, q.Mesh) || !reflect.DeepEqual(p.VertexColors, q.VertexColors) || !reflect.DeepEqual(p.Material.BaseColorTexture.Image, q.Material.BaseColorTexture.Image) {
		t.Error("two runs grew different coats")
	}
}

// TestCardsBudget checks that a coat keeps to its own budget, and that two coats share one part, one texture and the usual budget.
func TestCardsBudget(t *testing.T) {
	b := pet(t)
	o := shag
	o.Triangles = 3000
	if st := growCards(t, b, o); st.Triangles > 3000 || st.Triangles < 2400 {
		t.Errorf("a budget of 3000 triangles gives %d", st.Triangles)
	}
	b = pet(t)
	half := func(up bool) func(pi, v int) Cover {
		return func(pi, v int) Cover {
			switch {
			case pi > 0:
				return Cover{}
			case (b.Drawables[0].Parts[0].Mesh.Positions[v].Y > 0) == up:
				return Cover{Share: 1}
			}
			return Cover{Share: -1}
		}
	}
	o = shag
	o.Length = 0.06
	st, err := GrowCards(b, b.Drawables[0], []CardCoat{{Cover: half(true), Options: o}, {Cover: half(false), Options: shag}, {Cover: func(int, int) Cover { return Cover{} }, Options: shag}})
	if err != nil {
		t.Fatal(err)
	}
	if got := st[0].Triangles + st[1].Triangles; len(b.Drawables[0].Parts) != 5 || got > CardTriangles+UnderTriangles || st[0].Locks == 0 || st[1].Locks == 0 || st[2].Locks != 0 {
		t.Errorf("two coats in %d parts: %+v", len(b.Drawables[0].Parts), st)
	}
}

// TestThinCards checks that a coarser level keeps whole locks, wider ones, down to a single layer.
func TestThinCards(t *testing.T) {
	b := pet(t)
	growCards(t, b, shag)
	d := b.Drawables[0]
	full := d.Parts[3]
	under := Shells(&d.Parts[2])
	// wide is how wide the locks are at their roots, on average.
	wide := func(p *scenemodel.Part) float64 {
		sum, n := 0.0, 0
		for v := 0; v < len(p.Mesh.Positions); v += lockSize(p) {
			sum, n = sum+norm(sub(array(p.Mesh.Positions[v+lockRow(p)-1]), array(p.Mesh.Positions[v]))), n+1
		}
		return sum / float64(n)
	}
	levels := LevelsOf(b)
	levels.Off()
	if len(d.Parts) != 2 {
		t.Fatalf("the cards stay on: %d parts", len(d.Parts))
	}
	tris, _, err := levels.On(0.25)
	if err != nil {
		t.Fatal(err)
	}
	p := &d.Parts[3]
	if each := len(p.Mesh.Indices) / 3; each != len(full.Mesh.Indices)/3/4 || tris <= each || Shells(p) != cardLayers/4 || len(p.Mesh.Positions)%lockSize(p) != 0 || wide(p) < 1.3*wide(&full) {
		t.Errorf("a quarter of %d triangles is %d in %d layers, %.3f m wide against %.3f", len(full.Mesh.Indices)/3, tris, Shells(p), wide(p), wide(&full))
	}
	if least := levels.Least(); least != float64(MinShells)/float64(under) {
		t.Errorf("the least share is %v", least)
	}
}

// TestCardsFollow binds a coat anew: every lock takes the weights of the skin under its root, and towards its tip, where that lies on the body, those of the skin there.
func TestCardsFollow(t *testing.T) {
	b := pet(t)
	growCards(t, b, shag)
	d := b.Drawables[0]
	p := &d.Parts[3]
	was := p.Skin
	p.Skin = nil
	if !Follow(p, b.Drawables) {
		t.Fatal("the cards follow nothing")
	}
	for v := range was.Weights {
		if e := math.Abs(float64(was.Weights[v].Y - p.Skin.Weights[v].Y)); e > 0.35 || p.Skin.Weights[v] != p.Skin.Weights[v-v%lockRow(p)] {
			t.Fatalf("vertex %d weighs %v, was %v", v, p.Skin.Weights[v], was.Weights[v])
		}
	}
}

// TestCardsLeaveNoBaldSkin looks at the ball from all sides, its top too, where the hair parts every way: a lock lies over the skin nearly everywhere.
func TestCardsLeaveNoBaldSkin(t *testing.T) {
	b := pet(t)
	growCards(t, b, shag)
	m := b.Drawables[0].Parts[3].Mesh
	over := func(dir [3]float64) bool {
		for i := 0; i < len(m.Indices); i += 3 {
			a, b, c := array(m.Positions[m.Indices[i]]), array(m.Positions[m.Indices[i+1]]), array(m.Positions[m.Indices[i+2]])
			x, y, z := dot(dir, cross(a, b)), dot(dir, cross(b, c)), dot(dir, cross(c, a))
			if dot(dir, a) > 0.3 && (x >= 0 && y >= 0 && z >= 0 || x <= 0 && y <= 0 && z <= 0) {
				return true
			}
		}
		return false
	}
	const n = 400
	bald := 0
	for i := range n {
		y := 1 - (2*float64(i)+1)/n
		r, a := math.Sqrt(1-y*y), float64(i)*math.Pi*(3-math.Sqrt(5))
		if !over([3]float64{r * math.Cos(a), y, r * math.Sin(a)}) {
			bald++
		}
	}
	if bald > n/50 {
		t.Errorf("%d of %d places are bald", bald, n)
	}
}

// TestCardsTied checks that hair with a tie starts at the hairline, ends at the tie and lies flat on the skin all the way there, whatever length is asked for.
func TestCardsTied(t *testing.T) {
	b := pet(t)
	o := shag
	tie := [3]float64{0, 0.1, -0.55}
	o.Ties = [][3]float64{tie}
	st := growCards(t, b, o)
	if st.Locks == 0 {
		t.Fatal("no locks")
	}
	p := &b.Drawables[0].Parts[3]
	const corners = lockAcross * (cardRows + 1)
	far, high, back := 0.0, 0.0, 0.0
	var starts []float64
	for i := 0; i+corners <= len(p.Mesh.Positions); i += corners {
		end := rowMiddle(p, i+corners-lockAcross)
		far = max(far, norm(sub(end, tie)))
		starts = append(starts, norm(sub(rowMiddle(p, i), tie)))
		back = max(back, starts[len(starts)-1])
		for _, q := range p.Mesh.Positions[i : i+corners-4] {
			high = max(high, norm(array(q)))
		}
	}
	first := 0
	for _, d := range starts {
		if d > 0.9*back {
			first++
		}
	}
	if 3*first < len(starts) {
		t.Errorf("only %d of %d locks start where the hair does", first, len(starts))
	}
	if far > 0.12 {
		t.Errorf("a lock ends %.2f m from the tie", far)
	}
	if high > 0.62 {
		t.Errorf("a lock stands %.2f m from the middle of a ball of 0.5 m", high)
	}
}
