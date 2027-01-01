package teaware

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// PlainMug builds a mug of plain glaze for a table that other things stand on too, light enough to lay out by the dozen: its rim at radius r and height h, standing on y = 0 on a turned foot with the handle, if it has one, towards +X. drink is the disc of the coffee or tea in it.
func PlainMug(r, h float64, handle bool) (mug, drink *Shell) {
	// The sizes are those of a mug of 76 by 82 mm.
	const (
		rim, high = 0.038, 0.082
		segs      = 32
		level     = 0.070
		clay      = 0.0355
	)
	mug = Lathe([][2]float64{
		{0, 0.0016}, {0.0268, 0.0016}, {0.0276, 0}, {0.0302, 0}, {0.0303, 0.0026}, {0.0311, 0.0043},
		{0.0334, 0.0062}, {0.0361, 0.0118}, {0.0376, 0.0230}, {0.0378, 0.0803},
		{0.03746, 0.08135}, {0.03656, high}, {0.03544, high}, {0.03454, 0.08135},
		{0.0342, 0.0803}, {0.0337, 0.0240}, {0.0318, 0.0125}, {0.0262, 0.0075}, {0, 0.0066},
	}, segs)
	if handle {
		ear := Handle([]Vec{{0.0325, 0.0645, 0}, {0.0465, 0.0680, 0}, {0.0580, 0.0615, 0}, {0.0628, 0.0460, 0}, {0.0585, 0.0300, 0}, {0.0475, 0.0205, 0}, {0.0325, 0.0200, 0}}, 4, 12, 0.0058, 0.0042, 0.7)
		// The ends stop inside the wall, along its curve, so that they show on neither side of it.
		mug.Join(ear.Map(func(p Vec) Vec {
			if math.Hypot(p[0], p[2]) < clay {
				p[0] = math.Sqrt(clay*clay - p[2]*p[2])
			}
			return p
		}))
	}
	drink = Lathe([][2]float64{{0, level - 0.0015}, {0.0352, level}, {0, level}}, segs)
	size := func(p Vec) Vec { return Vec{p[0] * r / rim, p[1] * h / high, p[2] * r / rim} }
	return mug.Map(size), drink.Map(size)
}
