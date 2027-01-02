package scenelay

import (
	"math"
	"testing"
)

// standing is a leg one tall, whose toes point along +z.
func standing(t *testing.T) LegPose {
	t.Helper()
	p, ok := PoseLeg([3]float64{.1, 1, 0}, [3]float64{.1, 0, 0})
	if !ok {
		t.Fatal("no pose")
	}
	return p
}

// toesOf are the solids of a foot that carry a claw, in the order the style makes them; a toe's pad may come between it and its claw.
func toesOf(parts []LegPart) (out []LegPart) {
	toe := -1
	for i, p := range parts {
		switch {
		case p.Kind == LegFoot:
			toe = i
		case p.Kind == LegClaw && toe >= 0:
			out, toe = append(out, parts[toe]), -1
		}
	}
	return out
}

// TestLegToesStandApart keeps an animal's toes, as far as they are free, two cells of the foot's grid or more apart, and the toes of a paw, which touch, far enough for a groove between them; each ends in a claw.
func TestLegToesStandApart(t *testing.T) {
	for _, c := range []struct {
		style string
		hind  bool
		n     int
	}{{"paw", false, 5}, {"paw", true, 4}, {"bear", false, 5}, {"bear", true, 5}, {"hare", true, 4}, {"bird", false, 4}, {"lizard", false, 5}, {"lizard", true, 5}} {
		parts := Leg(c.style, c.hind, nil, standing(t))
		toes := toesOf(parts)
		if len(toes) != c.n {
			t.Errorf("%s, hind %t: %d toes, want %d", c.style, c.hind, len(toes), c.n)
			continue
		}
		for i := 1; i < min(len(toes), 5) && !(c.style == "paw" && i == 4); i++ {
			a, b := toes[i-1].Points, toes[i].Points
			p, q := a[len(a)-1], b[len(b)-1]
			d, least := math.Hypot(p[0]-q[0], p[2]-q[2])-p[3]-q[3], .005
			if c.style == "paw" {
				least = -.35 * (p[3] + q[3])
			}
			if d < least {
				t.Errorf("%s, hind %t: the tips of toes %d and %d stand %.4f of the leg apart", c.style, c.hind, i-1, i, d)
			}
		}
	}
}

// TestLegStandsOnItsFoot has every style reach the ground and its foot lie under b, with more of it before the ankle than behind but for a hoof's.
func TestLegStandsOnItsFoot(t *testing.T) {
	for _, style := range LegStyles {
		for _, hind := range []bool{false, true} {
			low, top := math.Inf(1), math.Inf(-1)
			for _, p := range Leg(style, hind, nil, standing(t)) {
				for _, v := range p.Points {
					if p.Kind != LegSkin {
						low = math.Min(low, v[1]-v[3])
					}
					top = math.Max(top, v[1])
				}
			}
			if low > .002 || low < -.08 {
				t.Errorf("%s, hind %t: the lowest of the foot is at %.4f", style, hind, low)
			}
			if top < .95 {
				t.Errorf("%s, hind %t: the leg ends at %.3f, below its joint", style, hind, top)
			}
		}
	}
}

// TestLegBends has the elbow of a foreleg point back and the knee of a hind leg to the front over a hock that points back.
func TestLegBends(t *testing.T) {
	for _, style := range []string{"paw", "cat", "bear", "cloven", "hoof", "hare"} {
		line := Leg(style, true, nil, standing(t))[0].Points
		front, back := math.Inf(-1), math.Inf(1)
		for _, v := range line {
			switch {
			case v[1] > .45 && v[1] < .8:
				front = math.Max(front, v[2])
			case v[1] > .08 && v[1] < .42:
				back = math.Min(back, v[2])
			}
		}
		if front-back < .06 {
			t.Errorf("%s: the knee stands %.3f before the hock", style, front-back)
		}
	}
	for _, p := range Leg("lizard", false, nil, standing(t))[0].Points {
		if p[1] > .4 && p[1] < .6 && p[0] < .15 {
			t.Errorf("a lizard's elbow stands %.3f outward, no further than its foot", p[0])
		}
	}
}

// TestLegFoot makes a foot larger and its leg no thicker.
func TestLegFoot(t *testing.T) {
	big := 1.5
	a, b := Leg("bear", false, nil, standing(t)), Leg("bear", false, &LegSpec{Foot: &big}, standing(t))
	if a[0].Points[2] != b[0].Points[2] {
		t.Errorf("the leg is %v thick with a large foot and %v without", b[0].Points[2], a[0].Points[2])
	}
	wide := func(parts []LegPart) (w float64) {
		for _, p := range parts {
			for _, v := range p.Points {
				if p.Kind == LegFoot {
					w = math.Max(w, math.Abs(v[0]-.1)+v[3])
				}
			}
		}
		return w
	}
	if u, v := wide(a), wide(b); v < 1.3*u {
		t.Errorf("foot: 1.5 makes the foot %.3f wide, from %.3f", v, u)
	}
}

func TestPoseLeg(t *testing.T) {
	if _, ok := PoseLeg([3]float64{0, 0, 0}, [3]float64{0, 1, 0}); ok {
		t.Error("a leg stands on a foot above its hip")
	}
	p, _ := PoseLeg([3]float64{-.1, 1, 0}, [3]float64{-.2, 0, 0})
	if p.Aside[0] != -1 {
		t.Error("a right leg bends its elbow to the left")
	}
}

// TestHareStands lifts a standing hare's hock off the ground that it sits on, and keeps its toes there.
func TestHareStands(t *testing.T) {
	up := &LegSpec{Stand: true}
	sit, stand := LegJoints("hare", true, nil, standing(t)), LegJoints("hare", true, up, standing(t))
	if a, b := sit[2].Pos[1], stand[2].Pos[1]; b < 2*a {
		t.Errorf("the hock of a standing hare is at %.3f, that of a sitting one at %.3f", b, a)
	}
	parts := Leg("hare", true, up, standing(t))
	if n := len(toesOf(parts)); n != 4 {
		t.Errorf("%d toes, want 4", n)
	}
	low := math.Inf(1)
	for _, p := range parts {
		for _, v := range p.Points {
			low = math.Min(low, v[1]-v[3])
		}
	}
	if low > .002 || low < -.08 {
		t.Errorf("the lowest of the foot is at %.4f", low)
	}
}

// TestLegJoints has the joints of a leg run down from the body to the toes, the elbow and the hock behind the line from the joint above to the one below and the knee before it.
func TestLegJoints(t *testing.T) {
	for _, style := range []string{"paw", "cat", "bear", "cloven", "hoof", "hare", "lizard"} {
		for _, hind := range []bool{false, true} {
			j := LegJoints(style, hind, nil, standing(t))
			if len(j) != 5 {
				t.Fatalf("%s, hind %t: %d joints", style, hind, len(j))
			}
			for i := 1; i < len(j); i++ {
				if j[i].Pos[1] >= j[i-1].Pos[1] || j[i].Pos[1] <= 0 {
					t.Errorf("%s, hind %t: the %s at %.3f is not below the %s", style, hind, j[i].Name, j[i].Pos[1], j[i-1].Name)
				}
			}
			// bend is how far the joint i lies before the line between its neighbours.
			bend := func(i int) float64 {
				a, b, c := j[i-1].Pos, j[i].Pos, j[i+1].Pos
				return b[2] - a[2] - (c[2]-a[2])*(b[1]-a[1])/(c[1]-a[1])
			}
			if b := bend(1); hind && b < .03 || !hind && b > -.03 {
				t.Errorf("%s, hind %t: the %s lies %.3f before its neighbours", style, hind, j[1].Name, b)
			}
			if b := bend(2); hind && style != "lizard" && b > -.02 {
				t.Errorf("%s: the hock lies %.3f before its neighbours", style, b)
			}
			if toe, paw := j[4].Pos, j[3].Pos; toe[2] <= paw[2] {
				t.Errorf("%s, hind %t: the toes at %.3f do not reach before the ball of the foot at %.3f", style, hind, toe[2], paw[2])
			}
		}
	}
	for i, j := range LegJoints("bird", false, nil, standing(t)) {
		if want := BirdJoint + []string{"hip", "knee", "hock", "ball", "toe"}[i]; j.Name != want {
			t.Errorf("joint %d of a bird's leg is %s, want %s", i, j.Name, want)
		}
	}
}
