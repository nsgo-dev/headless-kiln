package authorbuild

import (
	"fmt"
	"strings"
	"testing"
)

// TestSculptDraftAtlas checks that a draft doubles maps of 1024 texels that a stack of boards would share too thinly, and leaves those of a ball and every other size alone.
func TestSculptDraftAtlas(t *testing.T) {
	var boards strings.Builder
	boards.WriteString("version: 1\nname: boards\nresolution: 48\nsmoothness: 0.005\nprimitives:\n- {shape: sphere, pos: [0, 0.05, 0], radius: 0.1, color: '#d02010'}\n")
	for i := range 8 {
		fmt.Fprintf(&boards, "- {shape: box, pos: [0, %.2f, 0], size: [1, 0.05, 1]}\n", 0.12*float64(i))
	}
	ball := "version: 1\nname: ball\nresolution: 24\nprimitives:\n- {shape: sphere, radius: 0.5}\n- {shape: sphere, pos: [0, 0.5, 0], radius: 0.2, color: '#d02010'}\n"
	for _, c := range []struct {
		name, src, size string
		draft           bool
		want            int
	}{
		{"boards", boards.String(), "1024", true, 2048},
		{"boards in full", boards.String(), "1024", false, 1024},
		{"boards at 512", boards.String(), "512", true, 512},
		{"ball", ball, "1024", true, 1024},
	} {
		o := DefaultSculptOptions()
		o.Draft, o.ColorTexture, o.NormalMap = c.draft, c.size, "off"
		b, rep := buildGlow(t, c.src, o)
		if b.Process.UVAtlasSize != c.want {
			t.Errorf("%s: maps of %d texels, want %d; %d charts", c.name, b.Process.UVAtlasSize, c.want, b.Process.UVCharts)
		}
		for _, d := range rep.Diagnostics {
			if c.draft && strings.Contains(d.Message, "texel texture asked for") {
				t.Errorf("%s: a draft warns of its own map size: %s", c.name, d.Message)
			}
		}
	}
}
