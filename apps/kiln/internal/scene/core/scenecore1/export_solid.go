package scenecore1

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// unitScale converts metres to unit u.
func UnitScale(u string) (float64, error) {
	switch u {
	case "m":
		return 1, nil
	case "mm":
		return 1000, nil
	case "cm":
		return 100, nil
	case "in":
		return 1 / 0.0254, nil
	}
	return 0, fmt.Errorf("scene: unknown export unit %q (want m, mm, cm or in)", u)
}

// zUp maps kiln's Y-up world point p to the Z-up frame CAD tools and slicers use, (x, -z, y), and scales it to the file unit; each coordinate is first rounded to the shortest decimal that names its float32 value, so 0.08 m is written as 80 mm and not 79.99999821.
func ZUp(p math3d.Vec3, scale float64) [3]float64 {
	c := func(v float32) float64 {
		if v == 0 {
			return 0
		}
		f, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
		return f * scale
	}
	y := c(-p.Z)
	return [3]float64{c(p.X), y, c(p.Y)}
}
