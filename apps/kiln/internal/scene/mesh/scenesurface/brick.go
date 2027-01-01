package scenesurface

import (
	"bytes"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// tileKey names a tile: its surface and, for brick and the end of a log, the linear colour of the material, since no tile that multiplies a red brick leaves its mortar grey, nor one that multiplies dark bark its wood pale.
type tileKey struct {
	surface Surface
	base    [3]float32
}

func keyOf(s Surface, c *math3d.Vec4) tileKey {
	k := tileKey{surface: s}
	if s == Brick || s == logEnd {
		k.base = [3]float32{c.X, c.Y, c.Z}
	}
	return k
}

// key names the tile of s for the pieces of k.
func (k *skin) key(s Surface) tileKey {
	return keyOf(s, &math3d.Vec4{X: float32(k.base[0]), Y: float32(k.base[1]), Z: float32(k.base[2])})
}

// coloured is the texture file raw with its named colours filled in: brick0 to brick3 are the bricks' own colour as the kiln left it, from overfired to pale and bright enough to make up for the stains over them, and mortar a grey that stands out from them.
func (k tileKey) coloured(raw []byte) []byte {
	if k.surface != Brick {
		return raw
	}
	c := vec{float64(k.base[0]), float64(k.base[1]), float64(k.base[2])}
	light := 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	hex := func(r, g, b float64) []byte {
		at := func(v float64) int { return int(math.Round(255 * toSRGB(v))) }
		return fmt.Appendf(nil, "#%02x%02x%02x", at(r), at(g), at(b))
	}
	for i, t := range []vec{{0.72, 0.65, 0.70}, {1.10, 1.05, 1.05}, {1.38, 1.38, 1.32}, {1.70, 1.88, 1.80}} {
		raw = bytes.ReplaceAll(raw, fmt.Appendf(nil, "brick%d", i), hex(c[0]*t[0], c[1]*t[1], c[2]*t[2]))
	}
	m := 0.8 * math.Pow(light, 0.6)
	return bytes.ReplaceAll(raw, []byte("mortar"), hex(1.04*m, 0.98*m, 0.88*m))
}
