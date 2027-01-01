package autorig

import "testing"

// TestBootsTouchBelowTheLegs joins the calves of a figure by what two fat boots would: the legs part again above, so the crotch and the spine stay where they are without it.
func TestBootsTouchBelowTheLegs(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	bare, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Humanoid(join(m, box([3]float64{-0.12, 0.16, -0.04}, [3]float64{0.12, 0.22, 0.04})), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want, got := landmarks(bare), landmarks(r)
	for _, n := range []string{"hips", "spine", "chest", "neck", "hip.L", "hip.R", "knee.L", "knee.R"} {
		if d := length(sub(got[n].Pos, want[n].Pos)); d > 0.02 {
			t.Errorf("%s is at %.3f, %.3f off where it is with the boots apart", n, got[n].Pos, d)
		}
	}
}
