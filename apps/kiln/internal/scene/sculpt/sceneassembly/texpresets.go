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
		layers = []TextureLayer{
			{Name: "f1", Pattern: "voronoi", Period: scenetoyshop.Tp(18, 18), floor: [2]int{6, 6}, Seed: scenetoyshop.Ts(0x6666)},
			{Name: "crease", Pattern: "voronoi", Period: scenetoyshop.Tp(18, 18), floor: [2]int{6, 6}, Seed: scenetoyshop.Ts(0x6666), Output: "edge", Levels: &[2]float64{0, 0.22}},
			{Name: "cell", Pattern: "voronoi", Period: scenetoyshop.Tp(18, 18), floor: [2]int{6, 6}, Seed: scenetoyshop.Ts(0x6666), Output: "cell"},
			{Name: "dome", Pattern: "sum", Of: []string{"f1"}, Weights: []float64{-0.35}, Bias: 1},
			{Name: "pebble", Pattern: "product", Of: []string{"crease", "dome"}, Height: 0.72},
			{Name: "micro", Pattern: "fbm", Period: scenetoyshop.Tp(36, 36), floor: [2]int{12, 12}, Octaves: 3, Seed: scenetoyshop.Ts(0x7777), Height: 0.18},
			{Name: "macro", Pattern: "fbm", Period: scenetoyshop.Tp(4, 4), floor: [2]int{2, 2}, Octaves: 2, Seed: scenetoyshop.Ts(0x8888), Height: 0.10},
			{Name: "tone", Pattern: "sum", Of: []string{"pebble", "cell", "macro"}, Weights: []float64{0.55, 0.25, 0.20}, colorLin: [][3]float64{sceneproctex.ScaleRGB(base, 0.72), sceneproctex.LerpRGB(base, sec, 0.55)}},
			{Name: "microc", Pattern: "sum", Of: []string{"micro"}, Bias: -0.5},
			{Name: "rough", Pattern: "sum", Of: []string{"pebble", "microc"}, Weights: []float64{-0.6, 0.25}, Bias: 1, Roughness: rough},
		}
		tone = "tone"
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
		layers = []TextureLayer{
			{Name: "thread", Pattern: "weave", Period: scenetoyshop.Tp(32, 32), floor: [2]int{8, 8}, Height: 0.80},
			{Name: "weft", Pattern: "weave", Period: scenetoyshop.Tp(32, 32), floor: [2]int{8, 8}, Output: "weft"},
			{Name: "fuzz", Pattern: "fbm", Period: scenetoyshop.Tp(48, 48), floor: [2]int{16, 16}, Octaves: 3, Seed: scenetoyshop.Ts(0xbbbb), Height: 0.20},
			{Name: "shade", Pattern: "sum", Of: []string{"weft", "thread", "fuzz"}, Weights: []float64{0.35, 0.45, 0.20}, colorLin: [][3]float64{base, sec}},
			{Name: "gaps", Pattern: "sum", Of: []string{"thread"}, Weights: []float64{-1}, Bias: 1},
			{Name: "rough", Pattern: "sum", Of: []string{"gaps", "fuzz"}, Weights: []float64{0.55, 0.45}, Roughness: rough},
		}
		tone, toneGain = "thread", 1.6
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
		layers = []TextureLayer{
			{Name: "board", Pattern: "planks", Period: scenetoyshop.Tp(2, 6), Gap: scenetoyshop.Tf(0.03), Bevel: scenetoyshop.Tf(0.05), Jitter: scenetoyshop.Tf(0.15), Seed: scenetoyshop.Ts(0x91a4), Height: 0.8},
			{Name: "warp", Pattern: "fbm", Period: scenetoyshop.Tp(3, 3), Octaves: 3, Seed: scenetoyshop.Ts(0x91a5)},
			{Name: "ring", Pattern: "stripes", Period: scenetoyshop.Tp(0, 24), Warp: "warp", WarpAmount: scenetoyshop.Tf(2), Pow: 1.5},
			{Name: "fibers", Pattern: "fbm", Period: scenetoyshop.Tp(4, 96), Octaves: 3, Seed: scenetoyshop.Ts(0x91a6)},
			{Name: "grain", Pattern: "sum", Of: []string{"ring", "fibers"}, Weights: []float64{0.65, 0.35}, Height: 0.15, colorLin: [][3]float64{sec, base}, Roughness: TexValues{spec.RoughMax, spec.RoughMin}},
			{Name: "cell", Pattern: "planks", Period: scenetoyshop.Tp(2, 6), Gap: scenetoyshop.Tf(0.03), Bevel: scenetoyshop.Tf(0.05), Jitter: scenetoyshop.Tf(0.15), Seed: scenetoyshop.Ts(0x91a4), Output: "cell", colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.3)},
			{Name: "gap", Pattern: "planks", Period: scenetoyshop.Tp(2, 6), Gap: scenetoyshop.Tf(0.03), Bevel: scenetoyshop.Tf(0.05), Jitter: scenetoyshop.Tf(0.15), Seed: scenetoyshop.Ts(0x91a4), Output: "mask", Invert: true, colorLin: [][3]float64{grime}},
		}
		tone, occlusion = "grain", 0.6
	case sceneproctex.PresetCobblestone:
		layers = []TextureLayer{
			{Name: "f1", Pattern: "voronoi", Period: scenetoyshop.Tp(6, 6), Seed: scenetoyshop.Ts(0xc0b1)},
			{Name: "body", Pattern: "voronoi", Period: scenetoyshop.Tp(6, 6), Seed: scenetoyshop.Ts(0xc0b1), Output: "edge", Levels: &[2]float64{0.02, 0.2}},
			{Name: "dome", Pattern: "sum", Of: []string{"f1"}, Weights: []float64{-0.8}, Bias: 1},
			{Name: "stone", Pattern: "product", Of: []string{"body", "dome"}, Height: 1},
			{Name: "cell", Pattern: "voronoi", Period: scenetoyshop.Tp(6, 6), Seed: scenetoyshop.Ts(0xc0b1), Output: "cell", colorLin: scenetoyshop.Stops(base, 0.7, 1.25), Roughness: rough},
			{Name: "dirt", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.RoughMax}},
			{Name: "grit", Pattern: "fbm", Period: scenetoyshop.Tp(24, 24), Octaves: 4, Seed: scenetoyshop.Ts(0xc0b2), Height: 0.12, colorLin: black, Blend: "multiply", Opacity: scenetoyshop.Tf(0.2)},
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
