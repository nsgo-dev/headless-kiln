package sceneassembly

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetoyshop"
)

// presetStack builds preset p's layer stack from spec.
func PresetStack(p sceneproctex.ProcTexPreset, spec sceneproctex.PresetSpec) (*TextureStack, error) {
	base := sceneproctex.SrgbVecToLinear(spec.BaseColor)
	sec := sceneproctex.SrgbVecToLinear(spec.SecondaryColor)
	grime := sceneproctex.SrgbVecToLinear(spec.GrimeColor)
	black := [][3]float64{{0, 0, 0}}
	rough := TexValues{spec.RoughMin, spec.RoughMax}
	tone, toneGain := "", 2.0
	occlusion := 0.0
	baseRough := spec.RoughMin
	var layers []TextureLayer
	switch p {
	case sceneproctex.PresetBrushedMetal:
		layers = []TextureLayer{
			{Name: "streaks", Pattern: "fbm", Period: scenetoyshop.Tp(6, 96), floor: [2]int{2, 16}, Octaves: 3, Seed: scenetoyshop.Ts(0x1111), Height: 0.65},
			{Name: "fine", Pattern: "noise", Period: scenetoyshop.Tp(12, 192), floor: [2]int{4, 32}, Seed: scenetoyshop.Ts(0x2222), Height: 0.35},
			{Name: "anodize", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), floor: [2]int{2, 2}, Octaves: 2, Seed: scenetoyshop.Ts(0x3333)},
			{Name: "pat", Pattern: "sum", Of: []string{"streaks", "fine", "anodize"}, Weights: []float64{0.58, 0.27, 0.15}, colorLin: scenetoyshop.Stops(base, 0.88, 1.12)},
			{Name: "rough", Pattern: "sum", Of: []string{"streaks", "fine"}, Weights: []float64{-0.65, -0.35}, Bias: 1, Roughness: rough},
		}
		tone = "pat"
	case sceneproctex.PresetPaintedMetal:
		layers = []TextureLayer{
			{Name: "peel", Pattern: "fbm", Period: scenetoyshop.Tp(24, 24), floor: [2]int{8, 8}, Octaves: 3, Seed: scenetoyshop.Ts(0x4444), Height: 0.55},
			{Name: "macro", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), floor: [2]int{2, 2}, Octaves: 2, Seed: scenetoyshop.Ts(0x5555), Height: 0.15, colorLin: scenetoyshop.Stops(base, 0.93, 1.07)},
			{Name: "rough", Pattern: "sum", Of: []string{"peel", "macro"}, Weights: []float64{0.6, 0.4}, Roughness: rough},
		}
		tone, toneGain = "macro", 1.4
	case sceneproctex.PresetLeather:
		// Fine grain of bent cells over a hide whose tone wanders, creased where it folded, dark in the pores and rubbed on top.
		grain := func(name, output string) TextureLayer {
			return TextureLayer{Name: name, Pattern: "voronoi", Period: scenetoyshop.Tp(88, 88), floor: [2]int{18, 18}, Seed: scenetoyshop.Ts(0x6666), Output: output, Warp: "bend", WarpAmount: scenetoyshop.Tf(1.8)}
		}
		pebble, cell := grain("pebble", "edge"), grain("cell", "cell")
		pebble.Levels, pebble.Pow, pebble.Height = &[2]float64{0, 0.45}, 0.8, 0.26
		cell.colorLin, cell.Opacity = [][3]float64{sceneproctex.ScaleRGB(base, 0.78), sceneproctex.LerpRGB(base, sec, 0.25)}, scenetoyshop.Tf(0.4)
		layers = []TextureLayer{
			{Name: "bend", Pattern: "fbm", Period: scenetoyshop.Tp(14, 14), floor: [2]int{3, 3}, Octaves: 5, Seed: scenetoyshop.Ts(0x7777)},
			{Name: "hide", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), floor: [2]int{2, 2}, Octaves: 6, Seed: scenetoyshop.Ts(0x8888), Levels: &[2]float64{0.25, 0.75}, Height: 0.5, colorLin: [][3]float64{sceneproctex.ScaleRGB(base, 0.5), base, sceneproctex.LerpRGB(base, sec, 0.55)}},
			cell, pebble,
			{Name: "crease", Pattern: "ridged", Period: scenetoyshop.Tp(6, 6), floor: [2]int{2, 2}, Octaves: 5, Seed: scenetoyshop.Ts(0x8889), Warp: "bend", WarpAmount: scenetoyshop.Tf(1), Levels: &[2]float64{0.72, 0.98}, Height: -0.4, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.55)},
			{Name: "micro", Pattern: "perlin", Period: scenetoyshop.Tp(200, 200), floor: [2]int{40, 40}, Octaves: 2, Seed: scenetoyshop.Ts(0x888a), Height: 0.08, colorLin: [][3]float64{{0.48, 0.48, 0.48}, {1, 1, 1}}, Blend: "multiply", Opacity: scenetoyshop.Tf(0.5)},
			{Name: "pores", Pattern: "sum", Of: []string{"pebble"}, Invert: true, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.55)},
			{Name: "scuff", Pattern: "scratches", Period: scenetoyshop.Tp(5, 5), floor: [2]int{2, 2}, Count: 4, Length: scenetoyshop.Tf(0.6), Width: scenetoyshop.Tf(0.008), Seed: scenetoyshop.Ts(0x888b), Height: -0.08, colorLin: [][3]float64{sec}, Opacity: scenetoyshop.Tf(0.35)},
			{Name: "polish", Pattern: "sum", Of: []string{"pebble", "hide"}, Weights: []float64{-0.4, -0.5}, Bias: 1, Roughness: rough},
		}
		tone, occlusion = "hide", 0.5
	case sceneproctex.PresetWood:
		layers = []TextureLayer{
			{Name: "warp", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), floor: [2]int{2, 2}, Octaves: 3, Seed: scenetoyshop.Ts(0x9999)},
			{Name: "ring", Pattern: "stripes", Period: scenetoyshop.Tp(10, 0), floor: [2]int{4, 0}, Warp: "warp", WarpAmount: scenetoyshop.Tf(2.2), Pow: 1.6, Height: 0.55},
			{Name: "fibers", Pattern: "fbm", Period: scenetoyshop.Tp(64, 6), floor: [2]int{16, 2}, Octaves: 3, Seed: scenetoyshop.Ts(0xaaaa), Height: 0.45},
			{Name: "grain", Pattern: "sum", Of: []string{"ring", "fibers"}, Weights: []float64{0.72, 0.28}, colorLin: [][3]float64{sec, base}},
			{Name: "early", Pattern: "sum", Of: []string{"ring"}, Weights: []float64{-1}, Bias: 1},
			{Name: "rough", Pattern: "sum", Of: []string{"early", "fibers"}, Weights: []float64{0.65, 0.35}, Roughness: rough},
		}
		tone = "grain"
	case sceneproctex.PresetFabric:
		// A plain weave of yarns that each keep their own tone and thicken and thin along their length.
		yarn := func(name string, px, py int, seed int64) TextureLayer {
			return TextureLayer{Name: name, Pattern: "noise", Period: scenetoyshop.Tp(px, py), Seed: scenetoyshop.Ts(seed), Opacity: scenetoyshop.Tf(0)}
		}
		layers = []TextureLayer{
			{Name: "drift", Pattern: "fbm", Period: scenetoyshop.Tp(6, 6), floor: [2]int{2, 2}, Octaves: 3, Seed: scenetoyshop.Ts(0xbbba)},
			{Name: "broad", Pattern: "fbm", Period: scenetoyshop.Tp(3, 3), floor: [2]int{2, 2}, Octaves: 5, Seed: scenetoyshop.Ts(0xbbbc), Levels: &[2]float64{0.25, 0.75}, Height: 0.6},
			{Name: "thread", Pattern: "weave", Period: scenetoyshop.Tp(96, 96), floor: [2]int{8, 8}, Warp: "drift", WarpAmount: scenetoyshop.Tf(1.6), Height: 0.60},
			{Name: "weft", Pattern: "weave", Period: scenetoyshop.Tp(96, 96), floor: [2]int{8, 8}, Warp: "drift", WarpAmount: scenetoyshop.Tf(1.6), Output: "weft"},
			yarn("warpYarn", 96, 5, 0xbbbd), yarn("weftYarn", 5, 96, 0xbbbe),
			{Name: "warpTone", Pattern: "sum", Of: []string{"warpYarn", "broad"}, Weights: []float64{0.75, 0.25}, colorLin: [][3]float64{sceneproctex.ScaleRGB(base, 0.62), base, sceneproctex.LerpRGB(base, sec, 0.55)}},
			{Name: "weftTone", Pattern: "sum", Of: []string{"weftYarn", "broad"}, Weights: []float64{0.75, 0.25}, Mask: "weft", colorLin: [][3]float64{sceneproctex.LerpRGB(sceneproctex.ScaleRGB(base, 0.70), sec, 0.25), sceneproctex.LerpRGB(base, sec, 0.55), sec}},
			{Name: "gaps", Pattern: "sum", Of: []string{"thread"}, Weights: []float64{-1}, Bias: 1, Levels: &[2]float64{0.35, 1}, colorLin: [][3]float64{sceneproctex.ScaleRGB(grime, 0.7)}, Opacity: scenetoyshop.Tf(0.75)},
			{Name: "fuzz", Pattern: "perlin", Period: scenetoyshop.Tp(220, 220), floor: [2]int{40, 40}, Octaves: 2, Seed: scenetoyshop.Ts(0xbbbb), Height: 0.10, colorLin: [][3]float64{{0.33, 0.33, 0.33}, {1, 1, 1}}, Blend: "multiply", Opacity: scenetoyshop.Tf(0.6)},
			{Name: "rough", Pattern: "sum", Of: []string{"gaps", "fuzz"}, Weights: []float64{0.55, 0.45}, Roughness: rough},
		}
		tone, toneGain, occlusion = "thread", 1.6, 0.35
	case sceneproctex.PresetStone:
		layers = []TextureLayer{
			{Name: "body", Pattern: "fbm", Period: scenetoyshop.Tp(8, 8), floor: [2]int{4, 4}, Octaves: 5, Seed: scenetoyshop.Ts(0xcccc), Height: 0.55, colorLin: scenetoyshop.Stops(base, 0.78, 1.15)},
			{Name: "cell", Pattern: "voronoi", Period: scenetoyshop.Tp(10, 10), floor: [2]int{4, 4}, Seed: scenetoyshop.Ts(0xdddd), Output: "cell"},
			{Name: "pits", Pattern: "fbm", Period: scenetoyshop.Tp(32, 32), floor: [2]int{16, 16}, Octaves: 3, Seed: scenetoyshop.Ts(0xeeee), Height: 0.30},
			{Name: "fleck", Pattern: "sum", Of: []string{"cell", "pits"}, Weights: []float64{0.5, 0.5}, Levels: &[2]float64{0.62, 0.85}, colorLin: [][3]float64{sec}, Opacity: scenetoyshop.Tf(0.45)},
			{Name: "crack", Pattern: "voronoi", Period: scenetoyshop.Tp(10, 10), floor: [2]int{4, 4}, Seed: scenetoyshop.Ts(0xdddd), Output: "edge", Levels: &[2]float64{0, 0.08}, Invert: true, Height: -0.35},
			{Name: "crackShade", Pattern: "sum", Of: []string{"crack"}, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.38)},
			{Name: "smooth", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1},
			{Name: "rough", Pattern: "sum", Of: []string{"smooth", "pits", "crack"}, Weights: []float64{0.50, 0.30, 0.20}, Roughness: rough},
		}
		tone = "body"
	case sceneproctex.PresetBrick:
		layers = []TextureLayer{
			{Name: "brick", Pattern: "bricks", Period: scenetoyshop.Tp(4, 8), Gap: scenetoyshop.Tf(0.08), Bevel: scenetoyshop.Tf(0.12), Jitter: scenetoyshop.Tf(0.25), Seed: scenetoyshop.Ts(0x1b1c), Height: 1},
			{Name: "cell", Pattern: "bricks", Period: scenetoyshop.Tp(4, 8), Gap: scenetoyshop.Tf(0.08), Bevel: scenetoyshop.Tf(0.12), Jitter: scenetoyshop.Tf(0.25), Seed: scenetoyshop.Ts(0x1b1c), Output: "cell", colorLin: scenetoyshop.Stops(base, 0.72, 1.22), Roughness: TexValues{spec.RoughMin, (spec.RoughMin + spec.RoughMax) / 2}},
			{Name: "mortar", Pattern: "bricks", Period: scenetoyshop.Tp(4, 8), Gap: scenetoyshop.Tf(0.08), Bevel: scenetoyshop.Tf(0.12), Jitter: scenetoyshop.Tf(0.25), Seed: scenetoyshop.Ts(0x1b1c), Output: "mask", Invert: true, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.RoughMax}},
			{Name: "grit", Pattern: "fbm", Period: scenetoyshop.Tp(16, 16), Octaves: 5, Seed: scenetoyshop.Ts(0x2b2c), Height: 0.12, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.3)},
		}
		tone, occlusion = "cell", 0.7
	case sceneproctex.PresetTiles:
		layers = []TextureLayer{
			{Name: "tile", Pattern: "tiles", Period: scenetoyshop.Tp(4, 4), Gap: scenetoyshop.Tf(0.05), Bevel: scenetoyshop.Tf(0.06), Jitter: scenetoyshop.Tf(0.05), Seed: scenetoyshop.Ts(0x7113), Height: 0.8},
			{Name: "cell", Pattern: "tiles", Period: scenetoyshop.Tp(4, 4), Gap: scenetoyshop.Tf(0.05), Bevel: scenetoyshop.Tf(0.06), Jitter: scenetoyshop.Tf(0.05), Seed: scenetoyshop.Ts(0x7113), Output: "cell", colorLin: scenetoyshop.Stops(base, 0.9, 1.06)},
			{Name: "grout", Pattern: "tiles", Period: scenetoyshop.Tp(4, 4), Gap: scenetoyshop.Tf(0.05), Bevel: scenetoyshop.Tf(0.06), Jitter: scenetoyshop.Tf(0.05), Seed: scenetoyshop.Ts(0x7113), Output: "mask", Invert: true, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.RoughMax}},
			{Name: "glaze", Pattern: "fbm", Period: scenetoyshop.Tp(6, 6), Octaves: 3, Seed: scenetoyshop.Ts(0x7114), Height: 0.04, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.1)},
		}
		tone, occlusion = "cell", 0.5
	case sceneproctex.PresetPlanks:
		// Sawn boards: each has a tone and a run of grain of its own, darker rings, cracks along it, nails near its ends and dirt between it and the next.
		board := func(name, output string) TextureLayer {
			return TextureLayer{Name: name, Pattern: "planks", Period: scenetoyshop.Tp(2, 6), Gap: scenetoyshop.Tf(0.035), Bevel: scenetoyshop.Tf(0.05), Jitter: scenetoyshop.Tf(0.25), Seed: scenetoyshop.Ts(0x91a4), Output: output}
		}
		boards, face, shift, stain, gap := board("board", "height"), board("face", "mask"), board("shift", "cell"), board("stain", "cell"), board("gap", "mask")
		boards.Height = 0.8
		stain.colorLin = [][3]float64{sceneproctex.ScaleRGB(base, 0.62), sceneproctex.ScaleRGB(base, 1.12), sceneproctex.LerpRGB(base, sec, 0.35), sceneproctex.ScaleRGB(base, 1.35), sceneproctex.ScaleRGB(base, 0.85)}
		gap.Invert, gap.colorLin, gap.Roughness = true, [][3]float64{sceneproctex.ScaleRGB(grime, 0.6)}, TexValues{spec.RoughMax}
		layers = []TextureLayer{
			boards, face, shift, stain,
			{Name: "sway", Pattern: "fbm", Period: scenetoyshop.Tp(3, 5), Octaves: 4, Seed: scenetoyshop.Ts(0x91a5)},
			{Name: "run", Pattern: "sum", Of: []string{"shift", "sway"}, Weights: []float64{24, 1.6}},
			{Name: "ring", Pattern: "ridged", Period: scenetoyshop.Tp(2, 20), Octaves: 4, Warp: "run", WarpAmount: scenetoyshop.Tf(1), Seed: scenetoyshop.Ts(0x91a7), Levels: &[2]float64{0.45, 1}, Height: -0.10, colorLin: [][3]float64{sceneproctex.ScaleRGB(sec, 0.7)}, Opacity: scenetoyshop.Tf(0.75)},
			{Name: "fibers", Pattern: "fbm", Period: scenetoyshop.Tp(4, 110), Octaves: 4, Gain: scenetoyshop.Tf(0.6), Warp: "run", WarpAmount: scenetoyshop.Tf(1), Seed: scenetoyshop.Ts(0x91a6), Height: 0.18, colorLin: [][3]float64{{0.28, 0.25, 0.22}, {1, 1, 1}}, Blend: "multiply", Opacity: scenetoyshop.Tf(0.75), Roughness: TexValues{spec.RoughMax, spec.RoughMin}},
			{Name: "crack", Pattern: "scratches", Period: scenetoyshop.Tp(3, 12), Count: 2, Length: scenetoyshop.Tf(0.8), Width: scenetoyshop.Tf(0.022), Jitter: scenetoyshop.Tf(0.02), Seed: scenetoyshop.Ts(0x91a8), Mask: "face", Height: -0.3, colorLin: [][3]float64{sceneproctex.ScaleRGB(grime, 0.7)}, Opacity: scenetoyshop.Tf(0.85)},
			{Name: "weather", Pattern: "fbm", Period: scenetoyshop.Tp(4, 6), Octaves: 6, Gain: scenetoyshop.Tf(0.6), Seed: scenetoyshop.Ts(0x91a9), Levels: &[2]float64{0.3, 0.75}, colorLin: [][3]float64{{0.50, 0.47, 0.44}, {1, 1, 1}}, Blend: "multiply", Opacity: scenetoyshop.Tf(0.7)},
			gap,
			{Name: "dirt", Pattern: "sum", Of: []string{"cavity"}, Levels: &[2]float64{0.50, 0.95}, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.6)},
		}
		tone, occlusion = "fibers", 0.75
	case sceneproctex.PresetCobblestone:
		// Field stones, each its own size, tone and tilt, chipped and pitted on top, set in earth with grit and small gravel.
		cobble := func(name, output string) TextureLayer {
			return TextureLayer{Name: name, Pattern: "voronoi", Period: scenetoyshop.Tp(6, 6), Seed: scenetoyshop.Ts(0xc0b1), Output: output, Warp: "bend", WarpAmount: scenetoyshop.Tf(0.7)}
		}
		body, f1, cell, tilt := cobble("body", "edge"), cobble("f1", "f1"), cobble("cell", "cell"), cobble("tilt", "cell")
		body.Levels, body.Pow = &[2]float64{0.035, 0.30}, 0.6
		cell.Mask = "body"
		cell.colorLin = [][3]float64{sceneproctex.ScaleRGB(base, 0.55), {base[0] * 1.30, base[1] * 1.18, base[2] * 1.0}, {base[0] * 0.78, base[1] * 0.84, base[2] * 0.92}, sceneproctex.ScaleRGB(base, 1.55), {base[0] * 0.95, base[1] * 0.82, base[2] * 0.68}}
		layers = []TextureLayer{
			{Name: "bend", Pattern: "fbm", Period: scenetoyshop.Tp(10, 10), Octaves: 5, Seed: scenetoyshop.Ts(0xc0b0)},
			f1, body, tilt,
			{Name: "dome", Pattern: "sum", Of: []string{"f1", "tilt"}, Weights: []float64{-0.55, 0.30}, Bias: 0.85},
			{Name: "stone", Pattern: "product", Of: []string{"body", "dome"}, Height: 1},
			cell,
			{Name: "face", Pattern: "fbm", Period: scenetoyshop.Tp(16, 16), Octaves: 6, Gain: scenetoyshop.Tf(0.62), Seed: scenetoyshop.Ts(0xc0b2), Mask: "body", Levels: &[2]float64{0.2, 0.8}, Height: 0.26, colorLin: [][3]float64{{0.30, 0.29, 0.28}, {1, 1, 1}}, Blend: "multiply", Opacity: scenetoyshop.Tf(0.7), Roughness: TexValues{spec.RoughMax, spec.RoughMin}},
			{Name: "chips", Pattern: "ridged", Period: scenetoyshop.Tp(9, 9), Octaves: 5, Seed: scenetoyshop.Ts(0xc0b3), Mask: "body", Levels: &[2]float64{0.72, 0.98}, Height: -0.16, colorLin: [][3]float64{sceneproctex.ScaleRGB(sec, 0.6)}, Opacity: scenetoyshop.Tf(0.55)},
			{Name: "gap", Pattern: "sum", Of: []string{"body"}, Levels: &[2]float64{0.10, 0.62}, Invert: true, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.RoughMax}},
			{Name: "gravel", Pattern: "voronoi", Period: scenetoyshop.Tp(46, 46), Seed: scenetoyshop.Ts(0xc0b4), Levels: &[2]float64{0.12, 0.62}, Invert: true},
			{Name: "stones", Pattern: "product", Of: []string{"gravel", "gap"}, Height: 0.20, colorLin: [][3]float64{sceneproctex.LerpRGB(sceneproctex.ScaleRGB(sec, 2.2), base, 0.35)}, Opacity: scenetoyshop.Tf(0.8)},
			{Name: "grit", Pattern: "perlin", Period: scenetoyshop.Tp(90, 90), Octaves: 3, Gain: scenetoyshop.Tf(0.65), Seed: scenetoyshop.Ts(0xc0b5), Height: 0.10, colorLin: [][3]float64{{0.36, 0.36, 0.36}, {1, 1, 1}}, Blend: "multiply", Opacity: scenetoyshop.Tf(0.6)},
			{Name: "dirt", Pattern: "sum", Of: []string{"cavity"}, Levels: &[2]float64{0.50, 0.95}, colorLin: [][3]float64{sceneproctex.ScaleRGB(sec, 0.45)}, Opacity: scenetoyshop.Tf(0.6)},
		}
		tone, occlusion = "cell", 0.8
	case sceneproctex.PresetMetalPlate:
		layers = []TextureLayer{
			{Name: "plate", Pattern: "tiles", Period: scenetoyshop.Tp(2, 2), Gap: scenetoyshop.Tf(0.012), Bevel: scenetoyshop.Tf(0.03), Seed: scenetoyshop.Ts(0x3e7a), Height: 0.5},
			{Name: "body", Pattern: "tiles", Period: scenetoyshop.Tp(2, 2), Gap: scenetoyshop.Tf(0.012), Bevel: scenetoyshop.Tf(0.03), Seed: scenetoyshop.Ts(0x3e7a), Output: "mask"},
			{Name: "rim", Pattern: "tiles", Period: scenetoyshop.Tp(2, 2), Gap: scenetoyshop.Tf(0.012), Bevel: scenetoyshop.Tf(0.03), Seed: scenetoyshop.Ts(0x3e7a), Output: "edge", Levels: &[2]float64{0.15, 0.25}, Invert: true},
			{Name: "mottle", Pattern: "fbm", Period: scenetoyshop.Tp(8, 8), Octaves: 4, Seed: scenetoyshop.Ts(0x3e7b), colorLin: scenetoyshop.Stops(base, 0.85, 1.1), Roughness: rough},
			{Name: "dot", Pattern: "gradient", Period: scenetoyshop.Tp(12, 12), Levels: &[2]float64{0.4, 0.55}},
			{Name: "rivet", Pattern: "product", Of: []string{"dot", "rim", "body"}, Height: 0.6, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.WearRoughness}},
			{Name: "scratch", Pattern: "scratches", Period: scenetoyshop.Tp(3, 3), Count: 4, Width: scenetoyshop.Tf(0.015), Angle: 0.3, Jitter: scenetoyshop.Tf(0.25), Seed: scenetoyshop.Ts(0x3e7c), Height: -0.05, colorLin: [][3]float64{sec}, Opacity: scenetoyshop.Tf(0.6), Roughness: TexValues{spec.WearRoughness}},
			{Name: "seam", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1, colorLin: [][3]float64{grime}},
		}
		tone, occlusion = "mottle", 0.5
	case sceneproctex.PresetStylizedFlat:
		layers = []TextureLayer{
			{Name: "facet", Pattern: "voronoi", Period: scenetoyshop.Tp(6, 6), Seed: scenetoyshop.Ts(0x5f1a), Output: "edge", Levels: &[2]float64{0, 0.25}, Height: 1},
			{Name: "lump", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), Octaves: 2, Seed: scenetoyshop.Ts(0x5f1b), Height: 0.3},
			{Name: "ridge", Pattern: "sum", Of: []string{"curvature"}, Levels: &[2]float64{0.6, 0.85}, colorLin: [][3]float64{sec}},
			{Name: "hollow", Pattern: "sum", Of: []string{"cavity"}, Levels: &[2]float64{0.2, 0.7}, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.8)},
		}
		baseRough, occlusion = spec.RoughMax, 0.6
	case sceneproctex.PresetStylizedToon:
		layers = []TextureLayer{
			{Name: "form", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), Octaves: 3, Seed: scenetoyshop.Ts(0x7001), Height: 0.6},
			{Name: "band", Pattern: "sum", Of: []string{"form"}, Levels: &[2]float64{0.3, 0.7}, Steps: 4, colorLin: [][3]float64{grime, base, sec}},
			{Name: "ink", Pattern: "sum", Of: []string{"cavity"}, Levels: &[2]float64{0.45, 0.55}, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.6)},
		}
		baseRough = spec.RoughMax
	case sceneproctex.PresetConcrete:
		layers = []TextureLayer{
			{Name: "body", Pattern: "fbm", Period: scenetoyshop.Tp(8, 8), Octaves: 4, Seed: scenetoyshop.Ts(0xc021), Height: 0.18, colorLin: scenetoyshop.Stops(base, 0.70, 1.30)},
			{Name: "lumps", Pattern: "fbm", Period: scenetoyshop.Tp(24, 24), Octaves: 3, Seed: scenetoyshop.Ts(0xc022), Height: 0.14, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.25)},
			{Name: "speckle", Pattern: "fbm", Period: scenetoyshop.Tp(64, 64), Octaves: 2, Seed: scenetoyshop.Ts(0xc023), Height: 0.12, colorLin: [][3]float64{sec}, Opacity: scenetoyshop.Tf(0.2)},
			{Name: "stain", Pattern: "fbm", Period: scenetoyshop.Tp(4, 8), Octaves: 3, Seed: scenetoyshop.Ts(0xc024), Levels: &[2]float64{0.4, 0.75}, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.2)},
			{Name: "seam", Pattern: "tiles", Period: scenetoyshop.Tp(4, 4), Gap: scenetoyshop.Tf(0.024), Output: "mask", Invert: true, Height: -0.18, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.5)},
			// Each panel's four tie-rod holes.
			{Name: "ties", Pattern: "gradient", Period: scenetoyshop.Tp(8, 8), Levels: &[2]float64{0.86, 0.93}, Height: -0.26, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.6)},
			{Name: "rough", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1, Roughness: rough},
		}
		tone, occlusion = "body", 0.6
	case sceneproctex.PresetBark:
		layers = []TextureLayer{
			{Name: "warp", Pattern: "fbm", Period: scenetoyshop.Tp(8, 8), Octaves: 3, Seed: scenetoyshop.Ts(0xba21)},
			// Furrows run away from where the noise crosses its middle value, whose lines are the ridges.
			{Name: "furrow", Pattern: "fbm", Period: scenetoyshop.Tp(16, 4), Octaves: 4, Warp: "warp", WarpAmount: scenetoyshop.Tf(0.7), Seed: scenetoyshop.Ts(0xba22)},
			{Name: "depth", Pattern: "sum", Of: []string{"furrow"}, Weights: []float64{2}, Bias: -1, Math: "abs"},
			{Name: "ridge", Pattern: "sum", Of: []string{"depth"}, Weights: []float64{-1}, Bias: 1, Pow: 1.8, Height: 0.72},
			{Name: "fibers", Pattern: "fbm", Period: scenetoyshop.Tp(48, 12), Octaves: 3, Warp: "warp", WarpAmount: scenetoyshop.Tf(0.7), Seed: scenetoyshop.Ts(0xba23), Height: 0.16},
			{Name: "tone", Pattern: "sum", Of: []string{"ridge", "fibers"}, Weights: []float64{0.72, 0.16}, Bias: 0.1, Levels: &[2]float64{0.18, 0.75}, colorLin: [][3]float64{sec, base}},
			{Name: "grain", Pattern: "sum", Of: []string{"fibers"}, Weights: []float64{-1}, Bias: 1, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.35)},
			{Name: "moss", Pattern: "fbm", Period: scenetoyshop.Tp(12, 12), Octaves: 3, Seed: scenetoyshop.Ts(0xba24), Levels: &[2]float64{0.55, 0.82}, colorLin: [][3]float64{grime}, Opacity: scenetoyshop.Tf(0.2)},
			{Name: "rough", Pattern: "sum", Of: []string{"ridge"}, Weights: []float64{-1}, Bias: 1, Roughness: rough},
		}
		tone, occlusion = "tone", 0.8
	case sceneproctex.PresetSandRipples:
		layers = []TextureLayer{
			{Name: "drift", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), Octaves: 3, Seed: scenetoyshop.Ts(0x5a21)},
			{Name: "ripple", Pattern: "stripes", Period: scenetoyshop.Tp(0, 12), Warp: "drift", WarpAmount: scenetoyshop.Tf(1.8), Pow: 1.2, Height: 0.68, colorLin: [][3]float64{sec, base}},
			{Name: "macro", Pattern: "fbm", Period: scenetoyshop.Tp(8, 8), Octaves: 3, Seed: scenetoyshop.Ts(0x5a22), Height: 0.08, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.2)},
			{Name: "grains", Pattern: "fbm", Period: scenetoyshop.Tp(64, 64), Octaves: 2, Seed: scenetoyshop.Ts(0x5a23), Height: 0.06},
			{Name: "rough", Pattern: "sum", Of: []string{"ripple"}, Weights: []float64{-1}, Bias: 1, Roughness: rough},
			{Name: "sparkle", Pattern: "sum", Of: []string{"grains"}, Levels: &[2]float64{0.8, 0.98}, colorLin: scenetoyshop.Stops(base, 1.35), Opacity: scenetoyshop.Tf(0.5), Roughness: TexValues{spec.RoughMin / 2}},
		}
		tone, occlusion = "ripple", 0.4
	case sceneproctex.PresetHexScifi:
		hexes := func(name, output string) TextureLayer {
			return TextureLayer{Name: name, Pattern: "hexes", Period: scenetoyshop.Tp(7, 4), Gap: scenetoyshop.Tf(0.084), Bevel: scenetoyshop.Tf(0.073), Seed: scenetoyshop.Ts(0x6e21), Output: output}
		}
		plate, cell, pick, seam, accent := hexes("plate", "height"), hexes("cell", "cell"), hexes("pick", "cell"), hexes("seam", "mask"), hexes("accent", "mask")
		plate.Height = 0.7
		cell.colorLin, cell.Metallic = scenetoyshop.Stops(base, 0.70, 1.45), TexValues{max(0, spec.Metallic-0.06), min(1, spec.Metallic+0.06)}
		pick.Seed, pick.Levels = scenetoyshop.Ts(0x6e22), &[2]float64{0.44, 0.46}
		seam.Invert, seam.colorLin, seam.Roughness, seam.Metallic = true, [][3]float64{grime}, TexValues{0.35}, TexValues{spec.Metallic / 2}
		accent.Gap, accent.Bevel = scenetoyshop.Tf(0.03), scenetoyshop.Tf(0)
		accent.Invert, accent.colorLin, accent.Opacity = true, [][3]float64{sceneproctex.SrgbVecToLinear([3]float64{0.18, 0.68, 0.78})}, scenetoyshop.Tf(0.75)
		layers = []TextureLayer{
			plate, cell, pick, hexes("rim", "edge"),
			{Name: "micro", Pattern: "fbm", Period: scenetoyshop.Tp(28, 16), Octaves: 3, Seed: scenetoyshop.Ts(0x6e23), Height: 0.03, Roughness: TexValues{spec.RoughMax, spec.RoughMin}},
			// A groove runs inside the rim of about half the plates.
			{Name: "inner", Pattern: "sum", Of: []string{"rim"}, Levels: &[2]float64{0.35, 0.39}},
			{Name: "outer", Pattern: "sum", Of: []string{"rim"}, Levels: &[2]float64{0.39, 0.43}, Invert: true},
			{Name: "groove", Pattern: "product", Of: []string{"inner", "outer", "pick"}, Height: -0.09, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.5)},
			seam, accent,
		}
		tone, occlusion = "cell", 0.6
	default:
		return nil, fmt.Errorf("unknown procedural material preset %q", p)
	}
	st, errs := compileTexture(TextureDoc{Version: 1, Name: string(p), Tone: tone, Layers: layers})
	if len(errs) > 0 {
		return nil, fmt.Errorf("preset %s: %s", p, errs[0].msg)
	}
	st.BaseColor = base
	st.BaseRough = baseRough
	st.BaseMetal = spec.Metallic
	st.Occlusion = occlusion
	st.ToneGain = toneGain
	st.Spec = spec
	return st, nil
}
