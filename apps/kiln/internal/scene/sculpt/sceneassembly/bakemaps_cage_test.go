package sceneassembly

import (
	"testing"
)

func TestParseBakeMapsCageAndLighting(t *testing.T) {
	m, err := ParseBakeMaps("world-normal,combined,diffuse-light,shadow")
	if err != nil {
		t.Fatalf("ParseBakeMaps: %v", err)
	}
	if !m.WorldNormal || !m.Combined || !m.DiffuseLight || !m.Shadow {
		t.Fatalf("expected new maps enabled, got %+v", m)
	}
	if m.Normal || m.ObjectNormal {
		t.Fatalf("unexpected extra maps enabled: %+v", m)
	}

	m2, err := ParseBakeMaps("world_normal,diffuse,shadow")
	if err != nil {
		t.Fatalf("ParseBakeMaps aliases: %v", err)
	}
	if !m2.WorldNormal || !m2.DiffuseLight || !m2.Shadow {
		t.Fatalf("unexpected alias parse: %+v", m2)
	}

	for _, valid := range []string{"", "ao", "curvature", "thickness", "combined", " AO "} {
		if _, err := ParseBakeVColorMap(valid); err != nil {
			t.Errorf("ParseBakeVColorMap(%q) unexpected error: %v", valid, err)
		}
	}
	for _, invalid := range []string{"normal", "shadow", "bogus"} {
		if _, err := ParseBakeVColorMap(invalid); err == nil {
			t.Errorf("ParseBakeVColorMap(%q) expected error, got nil", invalid)
		}
	}
}
