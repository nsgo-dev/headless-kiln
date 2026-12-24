package scenelighting

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestLightProbeGridFromProbeGridLattice(t *testing.T) {
	sh := func(v float32) [9][3]float32 {
		var s [9][3]float32
		s[0] = [3]float32{v, v, v}
		return s
	}
	pg := &scenepyramid.ProbeGridData{
		Bounds: scenecore4.Box{Min: scenecore2.Vec{0, 0, 0}, Max: scenecore2.Vec{6, 2, 2}},
		Grid:   [3]int{3, 1, 1},
		// The middle probe was pruned inside a wall.
		Probes: []scenepyramid.ProbeSample{{Pos: [3]float64{1, 1, 1}, SH9: sh(1)}, {Pos: [3]float64{5, 1, 1}, SH9: sh(5)}},
	}
	g, err := LightProbeGridFromProbeGrid(pg)
	if err != nil {
		t.Fatal(err)
	}
	if g.Counts != [3]int{3, 1, 1} {
		t.Fatalf("counts %v", g.Counts)
	}
	for i, want := range []math3d.Vec3{{X: 1, Y: 1, Z: 1}, {X: 3, Y: 1, Z: 1}, {X: 5, Y: 1, Z: 1}} {
		if got := g.ProbePosition(i, 0, 0); got != want {
			t.Fatalf("probe %d at %v, want %v (Kiln's cell center)", i, got, want)
		}
	}
	if got := []float32{g.At(0, 0, 0).Coeff[0][0], g.At(1, 0, 0).Coeff[0][0], g.At(2, 0, 0).Coeff[0][0]}; got[0] != 1 || got[1] != 1 || got[2] != 5 {
		t.Fatalf("DC terms %v, want [1 1 5] with the pruned probe taking its nearest baked neighbor", got)
	}
	data, err := EncodeLightProbeGridData(g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := render3d.ParseLightProbeGrid(data); err != nil {
		t.Fatalf("NSGo Game refuses the light probe data: %v", err)
	}

	pg.Stats.FloorSnapped = 2
	if _, err := LightProbeGridFromProbeGrid(pg); err == nil {
		t.Fatal("floor-snapped probes were laid on a lattice")
	}
}

func TestEncodeReflectionProbeKTX2Layout(t *testing.T) {
	cube, err := render3d.NewHDRCubemap(16)
	if err != nil {
		t.Fatal(err)
	}
	for f := range 6 {
		for i := range cube.Faces[f] {
			cube.Faces[f][i] = [3]float32{float32(f), 2.5, 0.25}
		}
	}
	pref, err := PrefilterReflectionProbe(cube)
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeReflectionProbeKTX2(pref)
	if err != nil {
		t.Fatal(err)
	}
	h, levels, err := ktx2.DecodeHeader(data)
	if err != nil {
		t.Fatal(err)
	}
	if h.FaceCount != 6 || h.PixelWidth != 16 || h.PixelHeight != 16 || h.VkFormat != ktx2.VkFormatR16G16B16A16SFloat || h.TypeSize != 2 {
		t.Fatalf("header %+v", h)
	}
	// NSGo Game prefilters a 16px probe into min(MaxMipLevels(16), 5) = 5 levels.
	if h.LevelCount != 5 || len(levels) != 5 {
		t.Fatalf("levels %d, want 5", h.LevelCount)
	}
	for lvl, e := range levels {
		w := 16 >> lvl
		if e.ByteLength != uint64(6*w*w*8) || e.ByteOffset%8 != 0 {
			t.Fatalf("level %d entry %+v", lvl, e)
		}
	}
	if err := ktx2.Validate(data); err != nil {
		t.Fatal(err)
	}
	// NSGo Game reads the file back as the prefiltered chain, to half-float precision.
	back, err := render3d.DecodeCubemapKTX2(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Size != pref.Size || len(back.Mips) != len(pref.Mips) {
		t.Fatalf("decoded %d px with %d mips, want %d px with %d", back.Size, len(back.Mips), pref.Size, len(pref.Mips))
	}
	for f := range 6 {
		for i, c := range back.Faces[f] {
			for ch := range 3 {
				if d := c[ch] - pref.Faces[f][i][ch]; d > 4e-3 || d < -4e-3 {
					t.Fatalf("face %d texel %d channel %d: %v, wrote %v", f, i, ch, c[ch], pref.Faces[f][i][ch])
				}
			}
		}
	}
}
