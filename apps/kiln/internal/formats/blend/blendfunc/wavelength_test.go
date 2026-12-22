package blendfunc

import "testing"

func TestWavelengthMatchesBlender(t *testing.T) {
	g := loadGolden(t, "wavelength")
	wl := g.in("wavelength")
	for _, tc := range g.Cases {
		c := newChecker(t, tc.Name)
		for i := 0; i < g.N; i++ {
			c.nearF3("color", i, Wavelength(wl[i]), tc.Out["color"].vec3(i))
		}
		c.done()
	}
}
