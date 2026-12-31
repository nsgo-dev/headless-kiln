package timber

import (
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestTwigHasHoles checks that a twig covers enough of its card to make a crown and leaves enough open to look like leaves, that it stands on the lower edge, and that what is transparent keeps a leaf's colour.
func TestTwigHasHoles(t *testing.T) {
	for _, species := range []string{"oak", "birch", "pine", "bush"} {
		green := RGB("#4c7a2c")
		c := Twig(species, 256, green, 3)
		covered, foot := 0, false
		for i, a := range c.Alpha {
			if a > 0.5 {
				covered++
				foot = foot || i/c.W == c.H-1
			} else if a == 0 && c.Color[i][1] < 0.5*green[1] {
				t.Fatalf("%s: a hole is %v, want about the leaves' %v", species, c.Color[i], green)
			}
		}
		if share := float64(covered) / float64(len(c.Alpha)); share < 0.25 || share > 0.75 {
			t.Errorf("%s: the twig covers %.0f%% of its card, want 25 to 75", species, share*100)
		}
		if !foot {
			t.Errorf("%s: the twig does not reach the lower edge, where it grows from the branch", species)
		}
	}
}
