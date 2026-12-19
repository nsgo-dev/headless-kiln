package sceneassembly

import (
	"testing"
)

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
