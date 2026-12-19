package faceart

import (
	"math"
	"testing"
)

func TestSymmetrizeMirrorsEyesAndBrows(t *testing.T) {
	f, _, _ := testFace()
	// Make the eyes differ: the left one's lash thicker, its iris larger and one of its corners higher.
	b := &f.Eyes[1]
	b.Iris.RX, b.Iris.RY = 15, 16
	b.Outer.Y -= 2
	b.Upper[len(b.Upper)-1].Y -= 2
	for i := range b.Lash {
		b.Lash[i] += 2
	}
	b.Highlights = append(b.Highlights, Ellipse{Pt{b.Iris.C.X - 4, b.Iris.C.Y + 5}, 1, 1})
	f.Brows[1].Thick[0] = 6
	ca, cb := f.Eyes[0].Center(), f.Eyes[1].Center()
	f.Symmetrize()
	a, b := &f.Eyes[0], &f.Eyes[1]
	if a.Iris.RX != b.Iris.RX || a.Iris.RX != 13.5 {
		t.Errorf("iris half widths %v and %v, want both 13.5", a.Iris.RX, b.Iris.RX)
	}
	for i := range a.Upper {
		la, lb := a.Upper[i].sub(a.Center()), b.Upper[i].sub(b.Center())
		if math.Abs(la.X+lb.X) > 1e-9 || math.Abs(la.Y-lb.Y) > 1e-9 {
			t.Fatalf("upper margin point %d: %v and %v are not mirror images", i, la, lb)
		}
		if a.Lash[i] != b.Lash[i] {
			t.Fatalf("lash %d: %v and %v", i, a.Lash[i], b.Lash[i])
		}
	}
	if a.Inner != a.Upper[0] || b.Outer != b.Upper[len(b.Upper)-1] {
		t.Error("the corners are not the margins' ends")
	}
	for k, c := range []Pt{ca, cb} {
		if d := f.Eyes[k].Center().sub(c); math.Hypot(d.X, d.Y) > 1.5 {
			t.Errorf("eye %d moved %v from its place", k, d)
		}
	}
	// The highlights come from the eye showing more, unmirrored: the same offsets in both irises.
	if len(a.Highlights) != 2 || len(b.Highlights) != 2 {
		t.Fatalf("highlights %d and %d, want 2 each", len(a.Highlights), len(b.Highlights))
	}
	for i := range a.Highlights {
		da, db := a.Highlights[i].C.sub(a.Iris.C), b.Highlights[i].C.sub(b.Iris.C)
		if math.Abs(da.X-db.X) > 1e-9 || math.Abs(da.Y-db.Y) > 1e-9 {
			t.Errorf("highlight %d at %v and %v from the irises' centres", i, da, db)
		}
	}
	if f.Brows[0].Thick[0] != f.Brows[1].Thick[0] || f.Brows[0].Thick[0] != 4.5 {
		t.Errorf("brows' inner thickness %v and %v, want both 4.5", f.Brows[0].Thick[0], f.Brows[1].Thick[0])
	}
}

func TestTintBrowsFromHair(t *testing.T) {
	f, _, _ := testFace()
	hair := RGB{0.6, 0.78, 0.82}
	f.TintBrows(hair)
	c := f.Brows[0].Color
	if f.Brows[1].Color != c {
		t.Fatal("the brows differ")
	}
	if luma(c) >= luma(hair) || c[2] <= c[0] {
		t.Errorf("brow colour %v is not a darker shade of the hair %v", c, hair)
	}
}

func TestIrisHighlightsHasPrimaryAndSparkles(t *testing.T) {
	f, _, _ := testFace()
	e := &f.Eyes[0]
	hs := irisHighlights(e)
	if len(hs) != 3 {
		t.Fatalf("%d highlights, want the primary and two sparkles", len(hs))
	}
	if hs[0].RX < primaryHighlight*e.Iris.RX || hs[0].C.Y >= e.Iris.C.Y {
		t.Errorf("primary %v is not a clear highlight on the iris's upper side", hs[0])
	}
	for _, h := range hs[1:] {
		if h.RX >= hs[0].RX {
			t.Errorf("sparkle %v is not smaller than the primary", h)
		}
		if dx, dy := (h.C.X-e.Iris.C.X)/e.Iris.RX, (h.C.Y-e.Iris.C.Y)/e.Iris.RY; dx*dx+dy*dy > 1 {
			t.Errorf("sparkle %v lies outside the iris", h)
		}
	}
}

func TestRoundInnerCornersPointsTowardTheNose(t *testing.T) {
	f, _, _ := testFace()
	before := f.Eyes
	quarter := [2]Pt{f.Eyes[0].Upper[EyeSamples/4], f.Eyes[1].Upper[EyeSamples/4]}
	f.RoundInnerCorners()
	for k := range f.Eyes {
		e, was := &f.Eyes[k], &before[k]
		if e.Inner != e.Upper[0] || e.Inner != e.Lower[0] {
			t.Fatalf("eye %d: the corner is not both margins' start", k)
		}
		in := -outward(e)
		if (e.Inner.X-was.Inner.X)*in <= 0 || e.Inner.Y != was.Inner.Y {
			t.Errorf("eye %d: corner %v did not move toward the nose from %v", k, e.Inner, was.Inner)
		}
		// The margins close in on the corner: the opening narrows steadily toward it.
		for i := 1; i < EyeSamples/4; i++ {
			if e.Lower[i].Y-e.Upper[i].Y <= e.Lower[i-1].Y-e.Upper[i-1].Y {
				t.Errorf("eye %d: the opening at %d is not wider than at %d", k, i, i-1)
			}
		}
		if e.Upper[EyeSamples/4] != quarter[k] {
			t.Errorf("eye %d: the margin moved past its first quarter", k)
		}
	}
}

func TestLowerBrowsBringsThemTowardTheEyes(t *testing.T) {
	f, _, _ := testFace()
	gap := f.Eyes[0].Upper[EyeSamples/2].Y - f.Brows[0].Line[4].Y
	f.LowerBrows()
	got := f.Eyes[0].Upper[EyeSamples/2].Y - f.Brows[0].Line[4].Y
	if got >= gap || got < 0.6*gap {
		t.Errorf("brow %v above the eye, was %v", got, gap)
	}
}
