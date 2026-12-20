package cropart

import "image"

// soilLook is a soil tile's colours: the open ground, the shadow and ridge of a furrow, and the speckles strewn over it.
type soilLook struct {
	ground, shadow, ridge, speck rgb
	furrows                      bool
	specks                       float64
}

var soilLooks = map[string]soilLook{
	"tilled":   {ground: hex(0x9a6a42), shadow: hex(0x74492b), ridge: hex(0xb3804f), speck: hex(0x84593a), furrows: true, specks: 0.06},
	"watered":  {ground: hex(0x5d3d27), shadow: hex(0x452b1b), ridge: hex(0x6f4a30), speck: hex(0x7d98ad), furrows: true, specks: 0.03},
	"untilled": {ground: hex(0x9c8462), shadow: hex(0x86704f), ridge: hex(0xb09a76), speck: hex(0x6f9a3c), specks: 0.05},
}

// soil draws an opaque n by n soil tile that repeats seamlessly: tilled and watered ground in four furrows a tile, untilled ground flat with grass tufts and pebbles, all speckled from the seed.
func soil(state string, n int, seed uint64) *image.NRGBA {
	l := soilLooks[state]
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	period := n / 4
	salt := map[string]uint64{"tilled": 1, "watered": 2, "untilled": 3}[state]
	for y := range n {
		for x := range n {
			col := l.ground
			if l.furrows {
				switch ph := y % period; {
				case ph < period/4:
					col = l.shadow
				case ph < period/2:
					col = l.ridge
				}
			}
			h := unit(seed<<20 ^ salt<<16 ^ uint64(y)<<8 ^ uint64(x))
			switch {
			case h < l.specks:
				col = l.speck
			case h < 0.3:
				col = col.mul(0.94)
			case h > 0.85:
				col = col.mul(1.05)
			}
			if state == "untilled" && h > 0.97 {
				col = l.ridge.mul(1.15)
			}
			img.SetNRGBA(x, y, col.nrgba())
		}
	}
	return img
}
