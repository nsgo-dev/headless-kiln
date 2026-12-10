package scene

import (
	"bytes"
	"context"
	"math"
	"path"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

const trimSheetSrc = `version: 1
name: kit
size: 128
strips:
  - {name: bricks, height: 64, preset: brick}
  - {name: rail, height: 64, texture: rail.texture.yaml, seed: 3}
`

const railSrc = "version: 1\ncolor: '#3a5a7a'\nlayers:\n  - {pattern: stripes, period: [0, 2], height: 1}\n"

func parseTrimSheet(t *testing.T) *TextureStack {
	t.Helper()
	st, ds := ParseTexture("kit.texture.yaml", []byte(trimSheetSrc))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	if !st.IsTrimSheet() {
		t.Fatal("a texture with strips is no trim sheet")
	}
	if err := st.ResolveStrips(func(rel string) (string, []byte, error) {
		if rel != "rail.texture.yaml" {
			t.Fatalf("read %q", rel)
		}
		return path.Join("textures", rel), []byte(railSrc), nil
	}); err != nil {
		t.Fatal(err)
	}
	return st
}

// TestTrimSheet stacks each strip, synthesized at the sheet's width, from the top, and reports where each lies.
func TestTrimSheet(t *testing.T) {
	st := parseTrimSheet(t)
	res, err := SynthesizeProcTexCtx(context.Background(), ProcTexOptions{Stack: st})
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 128 || res.Height != 128 || len(res.Strips) != 2 {
		t.Fatalf("got a %dx%d sheet with strips %+v", res.Width, res.Height, res.Strips)
	}
	rail, ok := res.Strip("rail")
	if !ok || rail.Y != 64 || rail.Height != 64 || rail.V0 != 0.5 || rail.V1 != 1 {
		t.Errorf("rail strip %+v, want the lower half", rail)
	}
	brick, err := SynthesizeProcTexCtx(context.Background(), ProcTexOptions{Preset: PresetBrick, Size: 128, Height: 64})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.BaseColor.Pix[:len(brick.BaseColor.Pix)], brick.BaseColor.Pix) {
		t.Error("the bricks strip differs from the brick preset at 128x64")
	}

	for src, want := range map[string]string{
		"version: 1\nstrips:\n  - {name: a, height: 256, preset: brick}\n  - {name: b, height: 256, preset: stone}\nlayers:\n  - {pattern: fbm, height: 1}\n": "layers",
		"version: 1\nsize: 256\nstrips:\n  - {name: a, height: 128, preset: brick}\n":                                                                         "256",
		"version: 1\nsize: 128\nstrips:\n  - {name: a, height: 64, preset: brick}\n  - {name: a, height: 64, preset: stone}\n":                                "a",
		"version: 1\nsize: 128\nstrips:\n  - {name: a, height: 128, preset: brick, texture: x.texture.yaml}\n":                                                "texture",
		"version: 1\nsize: 128\nstrips:\n  - {name: a, height: 100, preset: brick}\n":                                                                         "100",
	} {
		_, ds := ParseTexture("bad.texture.yaml", []byte(src))
		if len(ds) == 0 || !strings.Contains(ds[0].Message+ds[0].Field, want) {
			t.Errorf("%q: diagnostics %v, want one naming %q", src, ds, want)
		}
	}
	if _, err := SynthesizeProcTexCtx(context.Background(), ProcTexOptions{Stack: st, BaseColor: &[3]float64{1, 0, 0}}); err == nil {
		t.Error("a colour override on a trim sheet was accepted")
	}
}

// TestTrimProjectUV spans each face's height over the band once and repeats the strip along its length at the strip's aspect.
func TestTrimProjectUV(t *testing.T) {
	// A 3 m x 0.25 m face in the XY plane.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 3, Y: 0, Z: 0}, {X: 3, Y: 0.25, Z: 0}, {X: 0, Y: 0.25, Z: 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	res := TrimProjectUV(m, math3d.Mat4Identity(), TrimBand{V0: 0.5, V1: 0.75, Aspect: 4})
	minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, uv := range res.UV2 {
		minU, maxU = min(minU, float64(uv.X)), max(maxU, float64(uv.X))
		minV, maxV = min(minV, float64(uv.Y)), max(maxV, float64(uv.Y))
	}
	// The strip is 4 times as wide as tall, so a 0.25 m tall face shows it once per metre.
	if math.Abs(maxU-minU-3) > 1e-5 || math.Abs(minV-0.5) > 1e-6 || math.Abs(maxV-0.75) > 1e-6 {
		t.Errorf("UVs span u %v..%v, v %v..%v; want 3 repeats over v 0.5..0.75", minU, maxU, minV, maxV)
	}
}
