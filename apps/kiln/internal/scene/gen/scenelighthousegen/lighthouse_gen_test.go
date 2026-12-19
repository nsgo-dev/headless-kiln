package scenelighthousegen

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
)

func TestBuildLighthouseAllStyles(t *testing.T) {
	styles := scenemarina.LighthouseStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 lighthouse styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildLighthouse(scenemarina.LighthouseOptions{
			Type:  scenemarina.LighthouseTypeBeaconTower,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildLighthouse(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var whitewash, signalRed, lamp [3]int
		var foundWhite, foundRed, foundLamp bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "whitewash_masonry":
				foundWhite = true
				whitewash = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "signal_red":
				foundRed = true
				signalRed = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "beacon_lamp":
				foundLamp = true
				lamp = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundWhite || !foundRed || !foundLamp {
			t.Fatalf("style=%s missing expected materials (whitewash=%v signalRed=%v lamp=%v)", style, foundWhite, foundRed, foundLamp)
		}
		key := [9]int{whitewash[0], whitewash[1], whitewash[2], signalRed[0], signalRed[1], signalRed[2], lamp[0], lamp[1], lamp[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildLighthouseInvalidOptions(t *testing.T) {
	cases := []scenemarina.LighthouseOptions{
		{Type: "sea-stack"},
		{Style: "neon-coral"},
		{Width: -1},
		{Depth: math.NaN()},
		{Height: math.Inf(1)},
	}
	for _, tc := range cases {
		if _, _, err := BuildLighthouse(tc); err == nil {
			t.Errorf("expected error for invalid options %+v, got nil", tc)
		}
	}
}
