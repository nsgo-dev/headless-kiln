package sceneinspect

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// TestSpotShadowLimitFour checks that up to 4 shadowed spot lights are accepted without extra-shadow-light and a 5th triggers it.
func TestSpotShadowLimitFour(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("version: 4\nname: Spots\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 5\n        camera:\n          current: true\n      - id: box\n        mesh: box\n")
	for i := 1; i <= 5; i++ {
		b.WriteString("      - id: spot" + string(rune('0'+i)) + "\n        y: 3\n        light:\n          kind: spot\n          shadows: true\n")
	}
	p := filepath.Join(dir, "spots.scene.yaml")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := sceneclothedit1.Load(p, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var extra []string
	for _, d := range ds {
		if d.Code == diag.CodeExtraShadowLight {
			extra = append(extra, d.Object)
		}
	}
	if !slices.Equal(extra, []string{"spot5"}) {
		t.Errorf("extra-shadow-light on %v, want [spot5]", extra)
	}
	rep, _ := Inspect(s, scenescatter.InspectOptions{Width: 64, Height: 36})
	active := 0
	for _, l := range rep.Lights {
		if l.Kind == "spot" && l.ShadowActive {
			active++
		}
	}
	if active != 4 {
		t.Errorf("active shadowed spot lights = %d, want 4", active)
	}
}
