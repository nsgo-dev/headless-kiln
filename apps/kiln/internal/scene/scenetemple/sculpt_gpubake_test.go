package scenetemple

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

func openBakeGPU(t testing.TB) *sceneclothedit2.SculptGPU {
	hw, err := rendercore.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		t.Skipf("no hardware GPU: %v", err)
	}
	t.Cleanup(func() { hw.Close() })
	s, err := sceneclothedit2.NewSculptGPU(hw)
	if err != nil {
		t.Skipf("no GPU sculpt sampler: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

// bakeMaps bakes every map of f at size x size and returns the normal, ORM and colour maps' pixels.
func bakeMaps(t *testing.T, f *sceneclothedit2.SculptField, g *sceneclothedit2.SculptGPU, size int) ([3][]byte, scenesculpt.SculptPBRBakeResult) {
	t.Helper()
	sc, xf := prepSculptForBake(t, f, size)
	// Only the bake runs on the GPU, so both bake onto the same mesh.
	f.SetGPU(g)
	defer f.SetGPU(nil)
	res, err := BakeSculptPBR(sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: size, BakeAO: true, BakeORM: true, ModulateBaseColor: true, BakeNormals: true})
	if err != nil {
		t.Fatal(err)
	}
	m := &sc.Built.Drawables[0].Parts[0].Material
	return [3][]byte{nrgbaPix(t, m.NormalTexture.Image), nrgbaPix(t, m.MetallicRoughnessTexture.Image), nrgbaPix(t, m.BaseColorTexture.Image)}, res
}

// mapDifference is the share of the texels whose largest channel difference is over most, and the largest.
func mapDifference(a, b []byte, most int) (over float64, worst int) {
	n := 0
	for o := 0; o < len(a); o += 4 {
		d := 0
		for c := range 3 {
			d = max(d, int(a[o+c])-int(b[o+c]), int(b[o+c])-int(a[o+c]))
		}
		if d > most {
			n++
		}
		worst = max(worst, d)
	}
	return float64(n) / float64(len(a)/4), worst
}

// TestBakeSculptPBRGPU holds the maps a hardware GPU bakes to the CPU's, for plain and detailed materials, a bent tube, whose normals come from finer pieces, a separate shell, hands reflected across the mirror plane, a named surface and bands over solids, one of them painted.
func TestBakeSculptPBRGPU(t *testing.T) {
	g := openBakeGPU(t)
	const body = `version: 1
resolution: 48
detail: [{type: fbm, amplitude: 0.004, scale: 0.05}]
materials:
  - {name: skin, color: "#8a5a3a", roughness: 0.8%s}
groups:
  - {name: belt, surface: separate, k: 0}
primitives:
  - {shape: sphere, radius: 0.3, material: skin}
  - {shape: box, size: [0.3, 0.3, 0.3], pos: [0.3, 0.1, 0], round: 0.04, color: "#3355aa", k: 0.05}
  - {shape: tube, points: [{pos: [-0.2, 0.2, 0], radius: 0.05}, {pos: [-0.4, 0.4, 0.1], radius: 0.05}, {pos: [-0.3, 0.6, 0.2], radius: 0.05}], material: skin, k: 0.04}
  - {shape: torus, radius: 0.32, tubeRadius: 0.03, group: belt, color: "#222222"}
`
	const bands = `version: 1
resolution: 48
mirror: x
primitives:
  - {name: trunk, shape: ellipsoid, radii: [0.3, 0.35, 0.25], color: "#8a5a3a", lobes: 12}
  - {name: arm, shape: capsule, a: [0.25, 0.15, 0], b: [0.55, -0.1, 0.1], radius: 0.07, color: "#3355aa", k: 0.03}
  - {shape: band, on: trunk, pos: [0, -0.05, 0], width: 0.06, thickness: 0.02, roll: 0.006, color: "#222222"}
  - {shape: band, on: arm, pos: [0.45, -0.01, 0.07], rot: [0, 0, 0.9], width: 0.06, thickness: 0.012, color: "#ccaa33"}
  - {shape: band, op: paint, on: trunk, pos: [0, 0.15, 0], width: 0.05, thickness: 0.01, color: "#dddddd", colorBlend: 0.01}
`
	const hands = `version: 1
resolution: 48
mirror: x
primitives:
  - {name: torso, shape: ellipsoid, pos: [0, 1, 0], radii: [0.15, 0.2, 0.1], color: "#8a5a3a"}
  - {name: arm, shape: capsule, a: [0.14, 1.1, 0], b: [0.5, 1.1, 0], radius: 0.03, color: "#8a5a3a"}
  - {shape: hand, a: [0.49, 1.1, 0], b: [0.66, 1.1, 0], color: "#8a5a3a"}
`
	for name, src := range map[string]string{"hands": hands, "plain": fmt.Sprintf(body, ""), "surface": fmt.Sprintf(body, ", surface: scaly-hide"), "bands": bands} {
		f := compilePBRSculpt(t, src)
		cpu, res := bakeMaps(t, f, nil, 512)
		if res.Texels != nil {
			t.Errorf("%s: a bake without a GPU counts %+v", name, *res.Texels)
		}
		hw, res := bakeMaps(t, f, g, 512)
		if res.Texels == nil || res.Texels.GPU < 9*res.Texels.CPU {
			t.Errorf("%s: the GPU baked %+v, want at least nine in ten texels", name, res.Texels)
		}
		for i, m := range []string{"normal", "orm", "colour"} {
			most := 3
			if i == 0 {
				most = 2
			}
			if over, worst := mapDifference(cpu[i], hw[i], most); over > 0.001 {
				t.Errorf("%s: %.3f%% of the %s map is more than %d levels from the CPU's, at worst %d", name, 100*over, m, most, worst)
			}
		}
	}
}
