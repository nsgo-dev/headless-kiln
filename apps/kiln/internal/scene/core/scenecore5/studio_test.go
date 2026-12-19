package scenecore5

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestStudioHDRIOverride(t *testing.T) {
	// Build a small equirectangular HDR with a bright directional peak.
	const w, h = 32, 16
	hdr, err := render3d.NewHDRImage(w, h)
	if err != nil {
		t.Fatalf("NewHDRImage: %v", err)
	}
	// Paint left half warm bright and right half cool dim so any 90/180-deg rotation changes directional samples.
	for y := range h {
		for x := range w {
			if x < w/2 {
				hdr.RGB[y*w+x] = [3]float32{8.0, 4.0, 1.0}
			} else {
				hdr.RGB[y*w+x] = [3]float32{0.2, 0.4, 1.2}
			}
		}
	}

	var buf bytes.Buffer
	if err := render3d.EncodeHDR(&buf, hdr); err != nil {
		t.Fatalf("EncodeHDR: %v", err)
	}
	hdrPath := filepath.Join(t.TempDir(), "test.hdr")
	if err := os.WriteFile(hdrPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	b := &scenemodel.Built{}
	restore0, err := ApplyHDRIOverride(b, scenecore3.HDRIOptions{
		Path:        hdrPath,
		RotateDeg:   0,
		Strength:    1.75,
		StrengthSet: true,
	})
	if err != nil {
		t.Fatalf("ApplyHDRIOverride: %v", err)
	}
	if b.Environment.SkyKind != sceneformat.SkyHDR {
		t.Fatalf("SkyKind = %q, want %q", b.Environment.SkyKind, sceneformat.SkyHDR)
	}
	if b.Environment.SkyCubemap == nil || b.Environment.IBLPrefilter == nil {
		t.Fatalf("expected non-nil SkyCubemap and IBLPrefilter")
	}
	if b.Environment.IBLIntensity != 1.75 {
		t.Fatalf("IBLIntensity = %v, want 1.75", b.Environment.IBLIntensity)
	}
	sample0 := b.Environment.SkyCubemap.Sample(math3d.Vec3{X: 1, Y: 0, Z: 0})
	restore0()
	if b.Environment.Present || b.Environment.SkyCubemap != nil {
		t.Fatalf("restore did not recover original environment")
	}

	// Rotating by 90 degrees should change the sampled radiance along +X.
	restore90, err := ApplyHDRIOverride(b, scenecore3.HDRIOptions{
		Path:      hdrPath,
		RotateDeg: 90,
	})
	if err != nil {
		t.Fatalf("ApplyHDRIOverride(90): %v", err)
	}
	defer restore90()
	if b.Environment.IBLIntensity != 1.0 {
		t.Fatalf("default IBLIntensity = %v, want 1.0", b.Environment.IBLIntensity)
	}
	sample90 := b.Environment.SkyCubemap.Sample(math3d.Vec3{X: 1, Y: 0, Z: 0})
	if sample0 == sample90 {
		t.Fatalf("expected rotated HDRI sample to differ from unrotated: both %v", sample0)
	}

	// Missing file returns an error.
	if _, err := ApplyHDRIOverride(b, scenecore3.HDRIOptions{Path: filepath.Join(t.TempDir(), "missing.hdr")}); err == nil {
		t.Fatalf("expected error for missing HDRI file")
	}
}
