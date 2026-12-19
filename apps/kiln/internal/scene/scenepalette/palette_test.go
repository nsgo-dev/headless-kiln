package scenepalette

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func TestPalette(t *testing.T) {
	p, err := ParsePalette("style.hex", []byte("; kit palette\n1a1c2c\n#5d275d\n\nb13e53\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Colors) != 3 || p.Colors[1] != [3]uint8{0x5d, 0x27, 0x5d} {
		t.Fatalf("colours %v", p.Colors)
	}
	if q, ok := p.Nearest([3]uint8{0xb0, 0x40, 0x50}); ok || q != [3]uint8{0xb1, 0x3e, 0x53} {
		t.Errorf("nearest to #b04050 is %v (exact %v)", q, ok)
	}
	for _, bad := range []string{"", "; only a comment\n", "1a1c2c\nfff\n", "zzzzzz\n"} {
		if _, err := ParsePalette("bad.hex", []byte(bad)); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}

	src := "version: 1\npalette: style.hex\ncolor: '#1A1C2C'\nlayers:\n  - {pattern: fbm, color: ['#5d275d', '#b04050']}\n  - {name: '#tag'}\n"
	if got := PaletteRef([]byte(src)); got != "style.hex" {
		t.Errorf("PaletteRef = %q", got)
	}
	ds := LintPalette("a.texture.yaml", []byte(src), p)
	if len(ds) != 1 {
		t.Fatalf("diagnostics %v, want only #b04050", ds)
	}
	d := ds[0]
	if d.Code != diag.CodePaletteColor || d.Line != 5 || !strings.Contains(d.Fix, "#b13e53") {
		t.Errorf("diagnostic %+v", d)
	}
}
