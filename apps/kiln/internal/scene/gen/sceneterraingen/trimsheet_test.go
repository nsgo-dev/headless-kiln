package sceneterraingen

import (
	"bytes"
	"context"
	"path"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

const trimSheetSrc = `version: 1
name: kit
size: 128
strips:
  - {name: bricks, height: 64, preset: brick}
  - {name: rail, height: 64, texture: rail.texture.yaml, seed: 3}
`

const railSrc = "version: 1\ncolor: '#3a5a7a'\nlayers:\n  - {pattern: stripes, period: [0, 2], height: 1}\n"

func parseTrimSheet(t *testing.T) *sceneassembly.TextureStack {
	t.Helper()
	st, ds := sceneassembly.ParseTexture("kit.texture.yaml", []byte(trimSheetSrc))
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
	res, err := SynthesizeProcTexCtx(context.Background(), sceneassembly.ProcTexOptions{Stack: st})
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
	brick, err := SynthesizeProcTexCtx(context.Background(), sceneassembly.ProcTexOptions{Preset: sceneproctex.PresetBrick, Size: 128, Height: 64})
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
		_, ds := sceneassembly.ParseTexture("bad.texture.yaml", []byte(src))
		if len(ds) == 0 || !strings.Contains(ds[0].Message+ds[0].Field, want) {
			t.Errorf("%q: diagnostics %v, want one naming %q", src, ds, want)
		}
	}
	if _, err := SynthesizeProcTexCtx(context.Background(), sceneassembly.ProcTexOptions{Stack: st, BaseColor: &[3]float64{1, 0, 0}}); err == nil {
		t.Error("a colour override on a trim sheet was accepted")
	}
}
