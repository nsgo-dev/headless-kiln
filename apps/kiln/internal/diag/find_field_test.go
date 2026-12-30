package diag

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

func TestFindFieldMatchesLoaderr(t *testing.T) {
	docs := []string{
		"version: 1\n# note\nmaterials:\n  - {name: skin, color: '#fff'}\nprimitives:\n  - shape: sphere\n    points: &p\n      - {pos: [0, 1, 2], r: 3}\n      - [1, 2]\n  - {shape: box, points: *p, \"odd key\": 1}\n",
		"- a\n- b: [1, [2, 3]]\n",
		"{\"primitives\": [{\"shape\": \"box\"}]}\n",
		"", "\n", "just text", "a: [1, 2\n", "a: 1\n---\nb: 2\n", "a:\n  - 1\n  -\n", "a:\n  - 1\n  -", "a:\n", "b:\n\n\n", "# only a comment\n",
	}
	fields := []string{"", "version", "materials[0].color", "primitives[0].points[1][1]", "primitives[1].points[0].pos[2]", "primitives[1].shape", "primitives[9].shape", "primitives[0].nope.deeper", "primitives.shape", "[1].b[1][0]", "a", "a[1]", "b", "missing", "primitives[1][\"odd key\"]", "primitives[", "primitives[0", "primitives[]", "primitives[01]", "a..b", "primitives[0]x"}
	for round := range 2 {
		for _, d := range docs {
			for _, f := range fields {
				wl, wc := loaderr.FindField([]byte(d), f)
				if l, c := FindField([]byte(d), f); l != wl || c != wc {
					t.Errorf("round %d: FindField(%q, %q) = %d:%d, loaderr gives %d:%d", round, d, f, l, c, wl, wc)
				}
			}
		}
	}
}
