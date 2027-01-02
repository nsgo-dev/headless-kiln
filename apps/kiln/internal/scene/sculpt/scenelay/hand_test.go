package scenelay

import (
	"math"
	"testing"
)

// fingersOf are the parts of a hand that end in a fingertip: the tubes of six points and the thumb's of four, in order.
func fingersOf(parts []HandPart) (out []HandPart) {
	for _, p := range parts {
		if n := len(p.Points); !p.Closed && (n == 6 || n == 4) {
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

// TestHandFingersStandApart holds the fingers of each style but the mitten apart by what two cells of a hand's grid keep open, at different lengths.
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
