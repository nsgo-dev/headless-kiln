package sceneexportcamera

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

func TestVATBakeBonesDefaultsAndRefusals(t *testing.T) {
	built, _ := makeSkinnedVATTestScene(t)
	res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeBones, Clip: "bend", Frames: 4})
	if err != nil {
		t.Fatalf("BakeVAT: %v", err)
	}
	m := res.Metadata
	// Two joints of three texels each; each frame is one row.
	if m.Format != sceneclothproxy.VATFormatEXRFloat || m.BitDepth != 32 || m.BoneCount != 2 || m.TexWidth != 6 || m.TexHeight != 4 || m.BoneTexture != "bones.exr" || m.PosTexture != "" || res.BoneEXR == nil || res.PositionEXR != nil || res.PositionImage != nil {
		t.Fatalf("unexpected bones bake: %+v", m)
	}
	// Frame 0 is the bind pose, so every bone's matrix is the identity.
	for b := range 2 {
		for r := range 3 {
			got := res.BoneEXR.At(3*b+r, 0)
			for c := range 4 {
				want := float32(0)
				if c == r {
					want = 1
				}
				if d := got[c] - want; d > 1e-6 || d < -1e-6 {
					t.Fatalf("bone %d row %d = %v at bind pose", b, r, got)
				}
			}
		}
	}

	for name, opts := range map[string]sceneclothproxy.VATBakeOptions{
		"png8 format": {Mode: sceneclothproxy.VATModeBones, Format: sceneclothproxy.VATFormatPNG8},
		"bit depth":   {Mode: sceneclothproxy.VATModeBones, BitDepth: 8},
		"delta":       {Mode: sceneclothproxy.VATModeBones, Delta: true},
		"max width":   {Mode: sceneclothproxy.VATModeBones, MaxWidth: 2},
	} {
		if _, err := sceneclothproxy.BakeVAT(built, opts); err == nil {
			t.Errorf("%s: bones bake succeeded", name)
		}
	}
	if _, err := sceneclothproxy.BakeVAT(makeMorphVATTestScene(t), sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeBones}); err == nil {
		t.Error("bones bake of a morph-animated mesh succeeded")
	}
}
