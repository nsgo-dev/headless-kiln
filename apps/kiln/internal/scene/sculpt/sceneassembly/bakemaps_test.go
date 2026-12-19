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
	if len(all.Names()) != 18 {
		t.Fatalf("expected 18 maps for all, got %v", all.Names())
	}
	if _, err := ParseBakeMaps("normal,bogus"); err == nil {
		t.Fatal("expected error for unknown map name")
	}
}
