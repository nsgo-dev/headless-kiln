package blendfunc

import "math"

// nearF is checker.near that also requires infinities to match exactly (an infinite want otherwise accepts any value).
func (c *checker) nearF(out string, i int, got, want float32) {
	if math.IsInf(float64(want), 0) || math.IsInf(float64(got), 0) {
		if got != want {
			c.near(out, i, float32(math.NaN()), want)
			c.bad++
		}
		return
	}
	c.near(out, i, got, want)
}

func (c *checker) nearF3(out string, i int, got, want Vec3) {
	c.nearF(out+".x", i, got.X, want.X)
	c.nearF(out+".y", i, got.Y, want.Y)
	c.nearF(out+".z", i, got.Z, want.Z)
}

func (c *checker) nearFColor(out string, i int, got, want Color) {
	c.nearF(out+".r", i, got.R, want.R)
	c.nearF(out+".g", i, got.G, want.G)
	c.nearF(out+".b", i, got.B, want.B)
	c.nearF(out+".a", i, got.A, want.A)
}
