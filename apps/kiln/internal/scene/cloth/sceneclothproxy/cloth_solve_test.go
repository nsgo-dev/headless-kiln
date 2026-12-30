package sceneclothproxy

import (
	"testing"
)

// TestClothSimDefaultKeepsLength drapes sheets of several resolutions over a box and hangs one from its top edge: with the default substeps, cloth ends less than 2% longer than at rest however fine it is (#3589).
func TestClothSimDefaultKeepsLength(t *testing.T) {
	box := makeClothTestBoxScene(t, 0, 0.5, 0, 0.6, 1, 0.6)
	last := 0
	for _, res := range []int{12, 50, 100} {
		r, err := SimulateCloth(ClothSimOptions{Preset: ClothPresetDrape, ResX: res, ResY: res, Frames: 48, CollideScene: box})
		if err != nil {
			t.Fatal(err)
		}
		s := r.Stats
		t.Logf("%d cells: %d substeps of %d sweeps, stretch %.2f%% mean, %.1f%% most", res, s.Substeps, s.Iterations, 100*s.MeanStretch, 100*s.MaxStretch)
		if s.MeanStretch > 0.02 || s.MeanStretch < -0.02 {
			t.Errorf("%d cells: the cloth ends %.2f%% longer than at rest, want at most 2%%", res, 100*s.MeanStretch)
		}
		if s.Iterations != 1 || s.Substeps < minClothAutoSubsteps || s.Substeps < last {
			t.Errorf("%d cells: %d substeps of %d sweeps, want one sweep and no fewer substeps than coarser cloth", res, s.Substeps, s.Iterations)
		}
		last = s.Substeps
	}
	// The substeps a caller asks for are the ones that run, and too few of them show.
	r, err := SimulateCloth(ClothSimOptions{Preset: ClothPresetDrape, ResX: 100, ResY: 100, Frames: 48, CollideScene: box, Substeps: 1})
	if err != nil {
		t.Fatal(err)
	}
	if s := r.Stats; s.Substeps != 1 || s.Iterations != clothSolverIterations || s.MeanStretch < 0.05 {
		t.Errorf("1 substep: %d of %d sweeps stretch the cloth %.2f%%, want 1 of %d and more than 5%%", s.Substeps, s.Iterations, 100*s.MeanStretch, clothSolverIterations)
	}
}

func TestClothAutoSubstepsFollowsFrameRate(t *testing.T) {
	at := func(fps, res int) int {
		r, err := SimulateCloth(ClothSimOptions{Preset: ClothPresetCurtain, ResX: res, ResY: res, FPS: fps, Frames: 1})
		if err != nil {
			t.Fatal(err)
		}
		return r.Stats.Substeps
	}
	if a, b := at(24, 60), at(48, 60); a != 2*b {
		t.Errorf("%d substeps at 24 fps and %d at 48, want half as many per frame at twice the rate", a, b)
	}
	if a := at(12, 256); a != MaxClothSubsteps {
		t.Errorf("%d substeps for fine cloth at 12 fps, want the limit of %d", a, MaxClothSubsteps)
	}
}

// TestOrderClothConstraints checks that the coloured order keeps every constraint, the kinds in turn, and no particle twice in a run of independent ones.
func TestOrderClothConstraints(t *testing.T) {
	const n = 9
	var constraints []clothConstraint
	for y := range n {
		for x := range n {
			i := y*n + x
			if x+1 < n {
				constraints = append(constraints, clothConstraint{a: i, b: i + 1, kind: clothConstraintStructural})
			}
			if y+1 < n {
				constraints = append(constraints, clothConstraint{a: i, b: i + n, kind: clothConstraintStructural})
			}
		}
	}
	for i := range n * (n - 2) {
		constraints = append(constraints, clothConstraint{a: i, b: i + 2*n, kind: clothConstraintBending})
	}
	want := map[clothConstraint]bool{}
	for _, c := range constraints {
		want[c] = true
	}
	orderClothConstraints(constraints, n*n)
	runs, seen := 1, map[int]bool{}
	for i, c := range constraints {
		if !want[c] {
			t.Fatalf("constraint %+v is new or repeated", c)
		}
		delete(want, c)
		if i > 0 && c.kind < constraints[i-1].kind {
			t.Fatal("the kinds are out of order")
		}
		if seen[c.a] || seen[c.b] {
			runs++
			clear(seen)
		}
		seen[c.a], seen[c.b] = true, true
	}
	if len(want) > 0 {
		t.Errorf("%d constraints are missing", len(want))
	}
	if runs > 12 {
		t.Errorf("%d runs of independent constraints, want a few", runs)
	}
}
