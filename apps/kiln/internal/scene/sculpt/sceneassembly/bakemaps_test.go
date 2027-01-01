package sceneassembly

import (
	"testing"
)

func TestParseBakeMaps(t *testing.T) {
	def, err := ParseBakeMaps("")
	if err != nil {
		t.Fatalf("empty spec: %v", err)
	}
	if !def.Normal || !def.AO || !def.ORM || !def.BaseColor || def.Cavity || def.Curvature || def.Thickness || def.BentNormal || def.Position || def.MaterialID || def.Height || def.ObjectNormal || def.WorldNormal || def.Emissive || def.Opacity || def.Combined || def.DiffuseLight || def.Shadow {
		t.Fatalf("unexpected default map set: %+v", def)
	}
	all, err := ParseBakeMaps("all")
	if err != nil {
		t.Fatalf("all spec: %v", err)
	}
	if len(all.Names()) != 20 {
		t.Fatalf("expected 20 maps for all, got %v", all.Names())
	}
	if _, err := ParseBakeMaps("normal,bogus"); err == nil {
		t.Fatal("expected error for unknown map name")
	}
}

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

func TestParseBakeIDMode(t *testing.T) {
	for in, want := range map[string]BakeIDMode{"": BakeIDMaterial, "material": BakeIDMaterial, " Part ": BakeIDPart, "island": BakeIDIsland} {
		got, err := ParseBakeIDMode(in)
		if err != nil || got != want {
			t.Errorf("ParseBakeIDMode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseBakeIDMode("uv"); err == nil {
		t.Error("ParseBakeIDMode accepted an unknown mode")
	}
	if _, err := ParseBakeMaps("normal,bogus"); err == nil {
		t.Error("ParseBakeMaps accepted an unknown map name")
	}
}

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

	if m, err := ParseBakeMaps("specular,transmission"); err != nil || !m.Glossy || !m.Transmission {
		t.Fatalf("specular and transmission: %+v, %v", m, err)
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
