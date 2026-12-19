package scenecore3

import (
	"math"
)

// linearToOklab converts a linear sRGB colour to Oklab.
func LinearToOklab(c [3]float64) [3]float64 {
	l := 0.4122214708*c[0] + 0.5363325363*c[1] + 0.0514459929*c[2]
	m := 0.2119034982*c[0] + 0.6806995451*c[1] + 0.1073969566*c[2]
	s := 0.0883024619*c[0] + 0.2817188376*c[1] + 0.6299787005*c[2]
	l, m, s = math.Cbrt(l), math.Cbrt(m), math.Cbrt(s)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// oklabToLinear converts an Oklab colour back to linear sRGB.
func OklabToLinear(c [3]float64) [3]float64 {
	l := c[0] + 0.3963377774*c[1] + 0.2158037573*c[2]
	m := c[0] - 0.1055613458*c[1] - 0.0638541728*c[2]
	s := c[0] - 0.0894841775*c[1] - 1.2914855480*c[2]
	l, m, s = l*l*l, m*m*m, s*s*s
	return [3]float64{
		4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	}
}
