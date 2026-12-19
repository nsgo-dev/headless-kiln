package renderlookdev

import (
	"testing"
)

func TestTexelDensityColorRamp(t *testing.T) {
	check := func(name string, got [3]uint8, cond func(r, g, b uint8) bool) {
		t.Helper()
		if !cond(got[0], got[1], got[2]) {
			t.Errorf("%s: got RGB(%d,%d,%d)", name, got[0], got[1], got[2])
		}
	}
	check("0.25x blue", texelDensityColor(128, 512, false), func(r, g, b uint8) bool { return b > 200 && r < 60 && g < 80 })
	check("0.5x cyan", texelDensityColor(256, 512, false), func(r, g, b uint8) bool { return g > 180 && b > 180 && r < 60 })
	check("1.0x green", texelDensityColor(512, 512, false), func(r, g, b uint8) bool { return g > 200 && r < 80 && b < 100 })
	check("2.0x yellow", texelDensityColor(1024, 512, false), func(r, g, b uint8) bool { return r > 200 && g > 200 && b < 80 })
	check("4.0x red", texelDensityColor(2048, 512, false), func(r, g, b uint8) bool { return r > 200 && g < 60 && b < 60 })
	check("missing magenta", texelDensityColor(0, 512, true), func(r, g, b uint8) bool { return r > 200 && b > 180 && g == 0 })
}
