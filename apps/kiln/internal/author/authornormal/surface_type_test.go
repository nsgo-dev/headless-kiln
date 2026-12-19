package authornormal

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// TestSurfacePresetsCovered keeps the preset table in step with Kiln's material and procedural presets.
func TestSurfacePresetsCovered(t *testing.T) {
	names := map[string]bool{}
	for _, t := range authorglb.BuiltinSurfaceTypes() {
		names[t.Name] = true
	}
	for _, p := range append(MaterialPresetNames(), sceneproctex.ProcTexPresets()...) {
		s, ok := authorglb.SurfacePresetSurfaces[p]
		if !ok && !slices.Contains(authorglb.SurfaceNoPresets, p) {
			t.Errorf("preset %q has no surface decision", p)
		}
		if ok && !names[s] {
			t.Errorf("preset %q maps to unknown surface %q", p, s)
		}
	}
}
