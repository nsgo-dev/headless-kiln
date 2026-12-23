package blendfunc

import "testing"

func TestBlackbodyMatchesBlender(t *testing.T) {
	g := loadGolden(t, "blackbody")
	temp := g.in("t")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		for i := 0; i < g.N; i++ {
			c.near3("color", i, Blackbody(temp[i]), tc.Out["color"].vec3(i))
		}
		c.done()
	}
}
