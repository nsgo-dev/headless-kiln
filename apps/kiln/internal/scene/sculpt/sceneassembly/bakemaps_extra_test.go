package sceneassembly

import (
	"testing"
)

func TestParseBakeMapsExtra(t *testing.T) {
	m, err := ParseBakeMaps("thickness,bent-normal,position,id,cavity")
	if err != nil {
		t.Fatalf("ParseBakeMaps: %v", err)
	}
	if !m.Thickness || !m.BentNormal || !m.Position || !m.MaterialID || !m.Cavity {
		t.Fatalf("expected new maps enabled, got %+v", m)
	}
	if m.Curvature {
		t.Fatal("cavity must be distinct from curvature, not an alias")
	}

	m2, err := ParseBakeMaps("curvature,material-id,bent_normal,pos")
	if err != nil {
		t.Fatalf("ParseBakeMaps aliases: %v", err)
	}
	if !m2.Curvature || m2.Cavity || !m2.MaterialID || !m2.BentNormal || !m2.Position {
		t.Fatalf("unexpected alias parse: %+v", m2)
	}
}

func TestBakePartBaseName(t *testing.T) {
	cases := map[string]string{
		"Blade_High":   "blade",
		"blade_low":    "blade",
		"Guard_HP":     "guard",
		"guard_lp":     "guard",
		"Handle-High":  "handle",
		"Handle-Low":   "handle",
		"Pommel-HP":    "pommel",
		"Pommel-LP":    "pommel",
		"plain_mesh":   "plain_mesh",
		"  Trim_LOW  ": "trim",
	}
	for in, want := range cases {
		if got := bakePartBaseName(in); got != want {
			t.Errorf("bakePartBaseName(%q) = %q, want %q", in, got, want)
		}
	}
}
