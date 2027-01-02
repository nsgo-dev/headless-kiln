package scenelay

import (
	"math"
	"testing"
)

// fingersOf are the parts of a hand that end in a fingertip, the thumb last.
func fingersOf(parts []HandPart) (out []HandPart) {
	for _, p := range parts {
		if p.Kind == HandFinger || p.Kind == HandThumb {
			out = append(out, p)
		}
	}
	return out
}

// gap is the least distance between the surfaces of a and b past their roots.
func gap(a, b HandPart) float64 {
	least := math.Inf(1)
	along := func(p HandPart, t float64) ([3]float64, float64) {
		// The first bone lies half in the palm.
		t = 1.5 + t*(float64(len(p.Points))-2.5)
		i := min(int(t), len(p.Points)-2)
		f, u, v := t-float64(i), p.Points[i], p.Points[i+1]
		return [3]float64{u[0] + f*(v[0]-u[0]), u[1] + f*(v[1]-u[1]), u[2] + f*(v[2]-u[2])}, u[3] + f*(v[3]-u[3])
	}
	for i := range 41 {
		for j := range 41 {
			p, r := along(a, float64(i)/40)
			q, s := along(b, float64(j)/40)
			least = min(least, norm(sub(p, q))-r-s)
		}
	}
	return least
}

// TestHandFingersStandApart holds the fingers of each style but the mitten apart by what two cells of a hand's grid keep open, at different lengths, the middle one straight ahead of the arm.
func TestHandFingersStandApart(t *testing.T) {
	pose, ok := PoseHand([3]float64{}, [3]float64{1, 0, 0}, nil, false)
	if !ok {
		t.Fatal("no pose")
	}
	for _, style := range HandStyles {
		fs := fingersOf(Hand(style, nil, pose, 0, 0))
		want := 5
		if style == "toon" || style == "mitten" {
			want = 4
		}
		if len(fs) != want {
			t.Fatalf("%s has %d fingers, want %d", style, len(fs), want)
		}
		if style == "mitten" {
			continue
		}
		if p := fs[1].Points; math.Abs(p[len(p)-1][2]) > .01 {
			t.Errorf("%s: the middle finger ends %.3f of the hand beside the line of the arm", style, p[len(p)-1][2])
		}
		tips := map[float64]bool{}
		for i := range fs {
			tips[math.Round(50*fs[i].Points[len(fs[i].Points)-1][0])] = true
			if i == 0 {
				continue
			}
			if d := gap(fs[i-1], fs[i]); i < len(fs)-1 && d < .014 {
				t.Errorf("%s: fingers %d and %d stand %.3f of the hand apart", style, i-1, i, d)
			}
		}
		if len(tips) < want-1 {
			t.Errorf("%s: the tips of %d fingers lie at %d lengths", style, want, len(tips))
		}
		if d := gap(fs[0], fs[len(fs)-1]); d < .014 {
			t.Errorf("%s: the thumb stands %.3f of the hand from the first finger", style, d)
		}
	}
}

// TestHandFist closes each style into a fist: the fingers stand side by side, no longer fanned out, their tips come back to the palm, and the thumb lies across the first two.
func TestHandFist(t *testing.T) {
	pose, _ := PoseHand([3]float64{}, [3]float64{1, 0, 0}, nil, false)
	one := 1.0
	for _, style := range HandStyles {
		fs := fingersOf(Hand(style, &HandSpec{Curl: &one}, pose, 0, 0))
		n := len(fs) - 1
		end := func(i int) [5]float64 { return fs[i].Points[len(fs[i].Points)-1] }
		for i := range n {
			root, tip := fs[i].Points[0], end(i)
			if math.Abs(tip[2]-root[2]) > .03 {
				t.Errorf("%s: finger %d leans %.3f of the hand to the side in a fist", style, i, tip[2]-root[2])
			}
			if tip[0] > root[0]-.05 || tip[1] > root[1] || tip[1]+tip[3] < root[1]-.14 {
				t.Errorf("%s: the tip of finger %d stands at %.3f, %.3f of the hand from its knuckle, not on the palm", style, i, tip[0]-root[0], tip[1]-root[1])
			}
			if i > 0 {
				if d := math.Abs(root[2]-fs[i-1].Points[0][2]) - root[3] - fs[i-1].Points[0][3]; d > .02 {
					t.Errorf("%s: %.3f of the hand lies open between fingers %d and %d", style, d, i-1, i)
				}
			}
		}
		thumb := end(n)
		if z := [2]float64{fs[0].Points[0][2], fs[1].Points[0][2]}; thumb[2] > z[0] || thumb[2] < z[1]-.1 {
			t.Errorf("%s: the thumb ends at %.3f across the hand, not before the first two fingers at %.3f", style, thumb[2], z)
		}
		for i := range 2 {
			for _, q := range fs[i].Points {
				if d := math.Abs(q[2] - thumb[2]); d < q[3] && q[1]-q[3] < thumb[1]-thumb[3] {
					t.Errorf("%s: finger %d comes through the thumb", style, i)
				}
			}
		}
	}
}

// TestHandNails gives a bare hand five nails, each on the back of its finger, and no other style any.
func TestHandNails(t *testing.T) {
	pose, _ := PoseHand([3]float64{}, [3]float64{1, 0, 0}, nil, false)
	no, yes := false, true
	for _, c := range []struct {
		style string
		nails *bool
		want  int
	}{{"bare", nil, 5}, {"bare", &no, 0}, {"glove", nil, 0}, {"toon", nil, 0}, {"mitten", nil, 0}, {"toon", &yes, 4}} {
		count := map[string]int{}
		var finger HandPart
		for _, p := range Hand(c.style, &HandSpec{Nails: c.nails}, pose, 0, 0) {
			count[p.Kind]++
			switch p.Kind {
			case HandFinger:
				finger = p
			case HandNail:
				if p.Points[0][1] <= finger.Points[len(finger.Points)-1][1] {
					t.Errorf("%s: a nail lies under its finger", c.style)
				}
			}
		}
		for _, kind := range []string{HandNail, HandNailEdge, HandNailPaint} {
			if count[kind] != c.want {
				t.Errorf("%s has %d parts %q, want %d", c.style, count[kind], kind, c.want)
			}
		}
	}
}

// TestPoseHand turns the thumb of a hanging, a stretched and a reaching arm the way a person's turns, on both sides.
func TestPoseHand(t *testing.T) {
	for _, c := range []struct {
		to, up [3]float64
		set    bool
		right  bool
		thumb  [3]float64
		back   [3]float64
	}{
		{to: [3]float64{1, 0, 0}, thumb: [3]float64{0, 0, 1}, back: [3]float64{0, 1, 0}},
		{to: [3]float64{-1, 0, 0}, right: true, thumb: [3]float64{0, 0, 1}, back: [3]float64{0, 1, 0}},
		{to: [3]float64{0, -1, 0}, thumb: [3]float64{0, 0, 1}, back: [3]float64{1, 0, 0}},
		{to: [3]float64{0, -1, 0}, right: true, thumb: [3]float64{0, 0, 1}, back: [3]float64{-1, 0, 0}},
		{to: [3]float64{0, 0, 1}, thumb: [3]float64{0, 1, 0}, back: [3]float64{1, 0, 0}},
		{to: [3]float64{0, 0, 1}, up: [3]float64{0, 1, 0}, set: true, thumb: [3]float64{-1, 0, 0}, back: [3]float64{0, 1, 0}},
	} {
		var up *[3]float64
		if c.set {
			up = &c.up
		}
		p, ok := PoseHand([3]float64{}, c.to, up, c.right)
		if !ok || norm(sub(p.Thumb, c.thumb)) > 1e-9 || norm(sub(p.Back, c.back)) > 1e-9 {
			t.Errorf("toward %v, right %v: thumb %v, back %v, want %v and %v", c.to, c.right, p.Thumb, p.Back, c.thumb, c.back)
		}
	}
	if _, ok := PoseHand([3]float64{}, [3]float64{1, 0, 0}, &[3]float64{2, 0, 0}, false); ok {
		t.Error("a back along the fingers is a pose")
	}
}
