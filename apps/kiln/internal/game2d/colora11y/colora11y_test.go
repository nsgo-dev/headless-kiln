package colora11y

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo/core"
)

// TestDeltaE2000SharmaData holds DeltaE2000 to the published differences of Sharma, Wu and Dalal's supplementary test data (Table 1), which exercise the hue wrap-around, the mean hue and the rotation term.
func TestDeltaE2000SharmaData(t *testing.T) {
	cases := []struct {
		a, b Lab
		want float64
	}{
		{Lab{50, 2.6772, -79.7751}, Lab{50, 0, -82.7485}, 2.0425},
		{Lab{50, 3.1571, -77.2803}, Lab{50, 0, -82.7485}, 2.8615},
		{Lab{50, 2.8361, -74.0200}, Lab{50, 0, -82.7485}, 3.4412},
		{Lab{50, 0, 0}, Lab{50, -1, 2}, 2.3669},
		{Lab{50, 2.49, -0.001}, Lab{50, -2.49, 0.0009}, 7.1792},
		{Lab{50, 2.49, -0.001}, Lab{50, -2.49, 0.0011}, 7.2195},
		{Lab{50, -0.001, 2.49}, Lab{50, 0.0009, -2.49}, 4.8045},
		{Lab{50, -0.001, 2.49}, Lab{50, 0.0011, -2.49}, 4.7461},
		{Lab{50, 2.5, 0}, Lab{50, 0, -2.5}, 4.3065},
		{Lab{50, 2.5, 0}, Lab{73, 25, -18}, 27.1492},
		{Lab{50, 2.5, 0}, Lab{61, -5, 29}, 22.8977},
		{Lab{50, 2.5, 0}, Lab{56, -27, -3}, 31.9030},
		{Lab{50, 2.5, 0}, Lab{58, 24, 15}, 19.4535},
		{Lab{50, 2.5, 0}, Lab{50, 3.1736, 0.5854}, 1.0000},
		{Lab{50, 2.5, 0}, Lab{50, 1.8634, 0.5757}, 1.0000},
		{Lab{60.2574, -34.0099, 36.2677}, Lab{60.4626, -34.1751, 39.4387}, 1.2644},
		{Lab{63.0109, -31.0961, -5.8663}, Lab{62.8187, -29.7946, -4.0864}, 1.2630},
		{Lab{35.0831, -44.1164, 3.7933}, Lab{35.0232, -40.0716, 1.5901}, 1.8645},
		{Lab{22.7233, 20.0904, -46.6940}, Lab{23.0331, 14.9730, -42.5619}, 2.0373},
		{Lab{36.4612, 47.8580, 18.3852}, Lab{36.2715, 50.5065, 21.2231}, 1.4146},
		{Lab{90.9257, -0.5406, -0.9208}, Lab{88.6381, -0.8985, -0.7239}, 1.5381},
		{Lab{6.7747, -0.2908, -2.4247}, Lab{5.8714, -0.0985, -2.2286}, 0.6377},
		{Lab{2.0776, 0.0795, -1.1350}, Lab{0.9033, -0.0636, -0.5514}, 0.9082},
	}
	for _, c := range cases {
		if got := DeltaE2000(c.a, c.b); math.Abs(got-c.want) > 1e-4 {
			t.Errorf("DeltaE2000(%v, %v) = %.4f, want %.4f", c.a, c.b, got, c.want)
		}
		if got := DeltaE2000(c.b, c.a); math.Abs(got-c.want) > 1e-4 {
			t.Errorf("DeltaE2000 is not symmetric for %v, %v: %.4f", c.a, c.b, got)
		}
	}
}

func TestLabRoundTripAndGamut(t *testing.T) {
	white := ToLab(0xffffffff)
	if math.Abs(white.L-100) > 1e-3 || math.Abs(white.A) > 1e-3 || math.Abs(white.B) > 1e-3 {
		t.Errorf("white is %+v, want L 100", white)
	}
	for _, c := range []core.Color{0x000000ff, 0xd62728ff, 0x2ca02cff, 0x1f77b4ff, 0x808080ff, 0xfffe01ff} {
		back, in := FromLab(ToLab(c))
		if back != c || !in {
			t.Errorf("FromLab(ToLab(%s)) = %s, in gamut %v", Hex(c), Hex(back), in)
		}
	}
	if _, in := FromLab(Lab{L: 50, A: 0, B: -120}); in {
		t.Error("a b* of -120 at L 50 is outside sRGB but FromLab says it is in")
	}
}

func TestSimulateMatchesA11y(t *testing.T) {
	for _, c := range []core.Color{0xd62728ff, 0x2ca02cff, 0x56b4e980} {
		for _, v := range []Vision{Protanopia, Deuteranopia, Tritanopia} {
			m, _ := a11y.ParseColorVision(string(v))
			if got, want := Simulate(c, v, 1), a11y.Simulate(c, m); got != want {
				t.Errorf("Simulate(%s, %s, 1) = %s, a11y.Simulate gives %s", Hex(c), v, Hex(got), Hex(want))
			}
			if got, want := Simulate(c, v, 0.4), a11y.SimulateAt(c, m, 0.4); got != want {
				t.Errorf("Simulate(%s, %s, 0.4) = %s, a11y.SimulateAt gives %s", Hex(c), v, Hex(got), Hex(want))
			}
		}
		if Simulate(c, Normal, 1) != c || Simulate(c, Deuteranopia, 0) != c {
			t.Errorf("normal vision or severity 0 changed %s", Hex(c))
		}
	}
	g := Simulate(0xd62728ff, Achromatopsia, 1)
	if r, gg, b := g>>24, g>>16&0xff, g>>8&0xff; r != gg || gg != b {
		t.Errorf("achromatopsia gives %s, want a grey", Hex(g))
	}
	if Simulate(0x123456aa, Achromatopsia, 1)&0xff != 0xaa {
		t.Error("achromatopsia dropped alpha")
	}
	if half := Simulate(0xd62728ff, Achromatopsia, 0.5); half == g || half == 0xd62728ff {
		t.Errorf("half achromatopsia gives %s", Hex(half))
	}
}

func TestParseVisionAndHex(t *testing.T) {
	for in, want := range map[string]Vision{"none": Normal, " Deuteranopia ": Deuteranopia, "achromatopsia": Achromatopsia} {
		if v, ok := ParseVision(in); !ok || v != want {
			t.Errorf("ParseVision(%q) = %q, %v", in, v, ok)
		}
	}
	for _, bad := range []string{"high-contrast", "colourblind", ""} {
		if _, ok := ParseVision(bad); ok {
			t.Errorf("ParseVision(%q) succeeded", bad)
		}
	}
	if c, err := ParseHex("#00000080", true); err != nil || c != 0x00000080 || Hex(c) != "#00000080" {
		t.Errorf("ParseHex alpha: %s %v", Hex(c), err)
	}
	if _, err := ParseHex("#00000080", false); err == nil {
		t.Error("ParseHex took alpha where it is not allowed")
	}
	es, err := ParsePalette("brick=#b5452f, 6f8a2a")
	if err != nil || len(es) != 2 || es[0].Name != "brick" || es[1].Name != "" || Hex(FromNRGBA(es[1].RGB)) != "#6f8a2a" {
		t.Errorf("ParsePalette: %+v %v", es, err)
	}
}

func TestContrast(t *testing.T) {
	if r := Contrast(0x000000ff, 0xffffffff, Normal, 1); math.Abs(r-21) > 1e-9 {
		t.Errorf("black on white is %g:1", r)
	}
	// A translucent foreground composites over its background before it is measured.
	if Contrast(0x00000080, 0xffffffff, Normal, 1) != Contrast(0x7f7f7fff, 0xffffffff, Normal, 1) {
		t.Error("half black on white does not measure as the grey it composites to")
	}
}

func TestParseCSS(t *testing.T) {
	if c, err := ParseCSS("rgba(255, 0, 0, 0.5)"); err != nil || c != 0xff000080 {
		t.Errorf("ParseCSS = %#x, %v; want 0xff000080", uint64(c), err)
	}
	for _, bad := range []string{"currentColor", "color-mix(in srgb, currentColor 50%, red)", "no colour", ""} {
		if c, err := ParseCSS(bad); err == nil {
			t.Errorf("ParseCSS(%q) = %#x, want an error", bad, uint64(c))
		}
	}
}
