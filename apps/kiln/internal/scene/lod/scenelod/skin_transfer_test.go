package scenelod

import (
	"testing"
)

func TestParseSkinMapping(t *testing.T) {
	for in, want := range map[string]SkinMapping{"": SkinMapNearestFace, "Nearest": SkinMapNearest, "projected": SkinMapProjected, "nearest-face-interpolated": SkinMapNearestFace} {
		if got, err := ParseSkinMapping(in); err != nil || got != want {
			t.Errorf("ParseSkinMapping(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseSkinMapping("polyinterp"); err == nil {
		t.Error("ParseSkinMapping(polyinterp) succeeded")
	}
}
