package scene

import "fmt"

// The built-in presets are layer stacks like any *.texture.yaml. The six from before the stack (brushed-metal through stone) keep their exact fields, seeds and period floors, so their maps are unchanged.

func tp(u, v int) *TexPair  { return &TexPair{u, v} }
func tf(v float64) *float64 { return &v }
func ts(v int64) *int64     { return &v }

// stops scales the linear colour c by each factor, as the original presets shaded their base colour.
func stops(c [3]float64, factors ...float64) [][3]float64 {
	out := make([][3]float64, len(factors))
	for i, f := range factors {
		out[i] = scaleRGB(c, f)
	}
	return out
}

// presetStack builds preset p's layer stack from spec.
func presetStack(p ProcTexPreset, spec presetSpec) (*TextureStack, error) {
	base := srgbVecToLinear(spec.baseColor)
	sec := srgbVecToLinear(spec.secondaryColor)
	grime := srgbVecToLinear(spec.grimeColor)
	black := [][3]float64{{0, 0, 0}}
	rough := TexValues{spec.roughMin, spec.roughMax}
	tone, toneGain := "", 2.0
	occlusion := 0.0
	baseRough := spec.roughMin
	var layers []TextureLayer
	switch p {
	case PresetBrushedMetal:
		layers = []TextureLayer{
			{Name: "streaks", Pattern: "fbm", Period: tp(6, 96), floor: [2]int{2, 16}, Octaves: 3, Seed: ts(0x1111), Height: 0.65},
			{Name: "fine", Pattern: "noise", Period: tp(12, 192), floor: [2]int{4, 32}, Seed: ts(0x2222), Height: 0.35},
			{Name: "anodize", Pattern: "fbm", Period: tp(4, 4), floor: [2]int{2, 2}, Octaves: 2, Seed: ts(0x3333)},
			{Name: "pat", Pattern: "sum", Of: []string{"streaks", "fine", "anodize"}, Weights: []float64{0.58, 0.27, 0.15}, colorLin: stops(base, 0.88, 1.12)},
			{Name: "rough", Pattern: "sum", Of: []string{"streaks", "fine"}, Weights: []float64{-0.65, -0.35}, Bias: 1, Roughness: rough},
		}
		tone = "pat"
	case PresetPaintedMetal:
		layers = []TextureLayer{
			{Name: "peel", Pattern: "fbm", Period: tp(24, 24), floor: [2]int{8, 8}, Octaves: 3, Seed: ts(0x4444), Height: 0.55},
			{Name: "macro", Pattern: "fbm", Period: tp(4, 4), floor: [2]int{2, 2}, Octaves: 2, Seed: ts(0x5555), Height: 0.15, colorLin: stops(base, 0.93, 1.07)},
			{Name: "rough", Pattern: "sum", Of: []string{"peel", "macro"}, Weights: []float64{0.6, 0.4}, Roughness: rough},
		}
		tone, toneGain = "macro", 1.4
	case PresetLeather:
		layers = []TextureLayer{
			{Name: "f1", Pattern: "voronoi", Period: tp(18, 18), floor: [2]int{6, 6}, Seed: ts(0x6666)},
			{Name: "crease", Pattern: "voronoi", Period: tp(18, 18), floor: [2]int{6, 6}, Seed: ts(0x6666), Output: "edge", Levels: &[2]float64{0, 0.22}},
			{Name: "cell", Pattern: "voronoi", Period: tp(18, 18), floor: [2]int{6, 6}, Seed: ts(0x6666), Output: "cell"},
			{Name: "dome", Pattern: "sum", Of: []string{"f1"}, Weights: []float64{-0.35}, Bias: 1},
			{Name: "pebble", Pattern: "product", Of: []string{"crease", "dome"}, Height: 0.72},
			{Name: "micro", Pattern: "fbm", Period: tp(36, 36), floor: [2]int{12, 12}, Octaves: 3, Seed: ts(0x7777), Height: 0.18},
			{Name: "macro", Pattern: "fbm", Period: tp(4, 4), floor: [2]int{2, 2}, Octaves: 2, Seed: ts(0x8888), Height: 0.10},
			{Name: "tone", Pattern: "sum", Of: []string{"pebble", "cell", "macro"}, Weights: []float64{0.55, 0.25, 0.20}, colorLin: [][3]float64{scaleRGB(base, 0.72), lerpRGB(base, sec, 0.55)}},
			{Name: "microc", Pattern: "sum", Of: []string{"micro"}, Bias: -0.5},
			{Name: "rough", Pattern: "sum", Of: []string{"pebble", "microc"}, Weights: []float64{-0.6, 0.25}, Bias: 1, Roughness: rough},
		}
		tone = "tone"
	case PresetWood:
		layers = []TextureLayer{
			{Name: "warp", Pattern: "fbm", Period: tp(4, 4), floor: [2]int{2, 2}, Octaves: 3, Seed: ts(0x9999)},
			{Name: "ring", Pattern: "stripes", Period: tp(10, 0), floor: [2]int{4, 0}, Warp: "warp", WarpAmount: tf(2.2), Pow: 1.6, Height: 0.55},
			{Name: "fibers", Pattern: "fbm", Period: tp(64, 6), floor: [2]int{16, 2}, Octaves: 3, Seed: ts(0xaaaa), Height: 0.45},
			{Name: "grain", Pattern: "sum", Of: []string{"ring", "fibers"}, Weights: []float64{0.72, 0.28}, colorLin: [][3]float64{sec, base}},
			{Name: "early", Pattern: "sum", Of: []string{"ring"}, Weights: []float64{-1}, Bias: 1},
			{Name: "rough", Pattern: "sum", Of: []string{"early", "fibers"}, Weights: []float64{0.65, 0.35}, Roughness: rough},
		}
		tone = "grain"
	case PresetFabric:
		layers = []TextureLayer{
			{Name: "thread", Pattern: "weave", Period: tp(32, 32), floor: [2]int{8, 8}, Height: 0.80},
			{Name: "weft", Pattern: "weave", Period: tp(32, 32), floor: [2]int{8, 8}, Output: "weft"},
			{Name: "fuzz", Pattern: "fbm", Period: tp(48, 48), floor: [2]int{16, 16}, Octaves: 3, Seed: ts(0xbbbb), Height: 0.20},
			{Name: "shade", Pattern: "sum", Of: []string{"weft", "thread", "fuzz"}, Weights: []float64{0.35, 0.45, 0.20}, colorLin: [][3]float64{base, sec}},
			{Name: "gaps", Pattern: "sum", Of: []string{"thread"}, Weights: []float64{-1}, Bias: 1},
			{Name: "rough", Pattern: "sum", Of: []string{"gaps", "fuzz"}, Weights: []float64{0.55, 0.45}, Roughness: rough},
		}
		tone, toneGain = "thread", 1.6
	case PresetStone:
		layers = []TextureLayer{
			{Name: "body", Pattern: "fbm", Period: tp(8, 8), floor: [2]int{4, 4}, Octaves: 5, Seed: ts(0xcccc), Height: 0.55, colorLin: stops(base, 0.78, 1.15)},
			{Name: "cell", Pattern: "voronoi", Period: tp(10, 10), floor: [2]int{4, 4}, Seed: ts(0xdddd), Output: "cell"},
			{Name: "pits", Pattern: "fbm", Period: tp(32, 32), floor: [2]int{16, 16}, Octaves: 3, Seed: ts(0xeeee), Height: 0.30},
			{Name: "fleck", Pattern: "sum", Of: []string{"cell", "pits"}, Weights: []float64{0.5, 0.5}, Levels: &[2]float64{0.62, 0.85}, colorLin: [][3]float64{sec}, Opacity: tf(0.45)},
			{Name: "crack", Pattern: "voronoi", Period: tp(10, 10), floor: [2]int{4, 4}, Seed: ts(0xdddd), Output: "edge", Levels: &[2]float64{0, 0.08}, Invert: true, Height: -0.35},
			{Name: "crackShade", Pattern: "sum", Of: []string{"crack"}, colorLin: black, Blend: "multiply", Opacity: tf(0.38)},
			{Name: "smooth", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1},
			{Name: "rough", Pattern: "sum", Of: []string{"smooth", "pits", "crack"}, Weights: []float64{0.50, 0.30, 0.20}, Roughness: rough},
		}
		tone = "body"
	case PresetBrick:
		layers = []TextureLayer{
			{Name: "brick", Pattern: "bricks", Period: tp(4, 8), Gap: tf(0.08), Bevel: tf(0.12), Jitter: tf(0.25), Seed: ts(0x1b1c), Height: 1},
			{Name: "cell", Pattern: "bricks", Period: tp(4, 8), Gap: tf(0.08), Bevel: tf(0.12), Jitter: tf(0.25), Seed: ts(0x1b1c), Output: "cell", colorLin: stops(base, 0.72, 1.22), Roughness: TexValues{spec.roughMin, (spec.roughMin + spec.roughMax) / 2}},
			{Name: "mortar", Pattern: "bricks", Period: tp(4, 8), Gap: tf(0.08), Bevel: tf(0.12), Jitter: tf(0.25), Seed: ts(0x1b1c), Output: "mask", Invert: true, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.roughMax}},
			{Name: "grit", Pattern: "fbm", Period: tp(16, 16), Octaves: 5, Seed: ts(0x2b2c), Height: 0.12, colorLin: black, Blend: "multiply", Opacity: tf(0.3)},
		}
		tone, occlusion = "cell", 0.7
	case PresetTiles:
		layers = []TextureLayer{
			{Name: "tile", Pattern: "tiles", Period: tp(4, 4), Gap: tf(0.05), Bevel: tf(0.06), Jitter: tf(0.05), Seed: ts(0x7113), Height: 0.8},
			{Name: "cell", Pattern: "tiles", Period: tp(4, 4), Gap: tf(0.05), Bevel: tf(0.06), Jitter: tf(0.05), Seed: ts(0x7113), Output: "cell", colorLin: stops(base, 0.9, 1.06)},
			{Name: "grout", Pattern: "tiles", Period: tp(4, 4), Gap: tf(0.05), Bevel: tf(0.06), Jitter: tf(0.05), Seed: ts(0x7113), Output: "mask", Invert: true, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.roughMax}},
			{Name: "glaze", Pattern: "fbm", Period: tp(6, 6), Octaves: 3, Seed: ts(0x7114), Height: 0.04, colorLin: black, Blend: "multiply", Opacity: tf(0.1)},
		}
		tone, occlusion = "cell", 0.5
	case PresetPlanks:
		layers = []TextureLayer{
			{Name: "board", Pattern: "planks", Period: tp(2, 6), Gap: tf(0.03), Bevel: tf(0.05), Jitter: tf(0.15), Seed: ts(0x91a4), Height: 0.8},
			{Name: "warp", Pattern: "fbm", Period: tp(3, 3), Octaves: 3, Seed: ts(0x91a5)},
			{Name: "ring", Pattern: "stripes", Period: tp(0, 24), Warp: "warp", WarpAmount: tf(2), Pow: 1.5},
			{Name: "fibers", Pattern: "fbm", Period: tp(4, 96), Octaves: 3, Seed: ts(0x91a6)},
			{Name: "grain", Pattern: "sum", Of: []string{"ring", "fibers"}, Weights: []float64{0.65, 0.35}, Height: 0.15, colorLin: [][3]float64{sec, base}, Roughness: TexValues{spec.roughMax, spec.roughMin}},
			{Name: "cell", Pattern: "planks", Period: tp(2, 6), Gap: tf(0.03), Bevel: tf(0.05), Jitter: tf(0.15), Seed: ts(0x91a4), Output: "cell", colorLin: black, Blend: "multiply", Opacity: tf(0.3)},
			{Name: "gap", Pattern: "planks", Period: tp(2, 6), Gap: tf(0.03), Bevel: tf(0.05), Jitter: tf(0.15), Seed: ts(0x91a4), Output: "mask", Invert: true, colorLin: [][3]float64{grime}},
		}
		tone, occlusion = "grain", 0.6
	case PresetCobblestone:
		layers = []TextureLayer{
			{Name: "f1", Pattern: "voronoi", Period: tp(6, 6), Seed: ts(0xc0b1)},
			{Name: "body", Pattern: "voronoi", Period: tp(6, 6), Seed: ts(0xc0b1), Output: "edge", Levels: &[2]float64{0.02, 0.2}},
			{Name: "dome", Pattern: "sum", Of: []string{"f1"}, Weights: []float64{-0.8}, Bias: 1},
			{Name: "stone", Pattern: "product", Of: []string{"body", "dome"}, Height: 1},
			{Name: "cell", Pattern: "voronoi", Period: tp(6, 6), Seed: ts(0xc0b1), Output: "cell", colorLin: stops(base, 0.7, 1.25), Roughness: rough},
			{Name: "dirt", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.roughMax}},
			{Name: "grit", Pattern: "fbm", Period: tp(24, 24), Octaves: 4, Seed: ts(0xc0b2), Height: 0.12, colorLin: black, Blend: "multiply", Opacity: tf(0.2)},
		}
		tone, occlusion = "cell", 0.8
	case PresetMetalPlate:
		layers = []TextureLayer{
			{Name: "plate", Pattern: "tiles", Period: tp(2, 2), Gap: tf(0.012), Bevel: tf(0.03), Seed: ts(0x3e7a), Height: 0.5},
			{Name: "body", Pattern: "tiles", Period: tp(2, 2), Gap: tf(0.012), Bevel: tf(0.03), Seed: ts(0x3e7a), Output: "mask"},
			{Name: "rim", Pattern: "tiles", Period: tp(2, 2), Gap: tf(0.012), Bevel: tf(0.03), Seed: ts(0x3e7a), Output: "edge", Levels: &[2]float64{0.15, 0.25}, Invert: true},
			{Name: "mottle", Pattern: "fbm", Period: tp(8, 8), Octaves: 4, Seed: ts(0x3e7b), colorLin: stops(base, 0.85, 1.1), Roughness: rough},
			{Name: "dot", Pattern: "gradient", Period: tp(12, 12), Levels: &[2]float64{0.4, 0.55}},
			{Name: "rivet", Pattern: "product", Of: []string{"dot", "rim", "body"}, Height: 0.6, colorLin: [][3]float64{sec}, Roughness: TexValues{spec.wearRoughness}},
			{Name: "scratch", Pattern: "scratches", Period: tp(3, 3), Count: 4, Width: tf(0.015), Angle: 0.3, Jitter: tf(0.25), Seed: ts(0x3e7c), Height: -0.05, colorLin: [][3]float64{sec}, Opacity: tf(0.6), Roughness: TexValues{spec.wearRoughness}},
			{Name: "seam", Pattern: "sum", Of: []string{"body"}, Weights: []float64{-1}, Bias: 1, colorLin: [][3]float64{grime}},
		}
		tone, occlusion = "mottle", 0.5
	case PresetStylizedFlat:
		layers = []TextureLayer{
			{Name: "facet", Pattern: "voronoi", Period: tp(6, 6), Seed: ts(0x5f1a), Output: "edge", Levels: &[2]float64{0, 0.25}, Height: 1},
			{Name: "lump", Pattern: "fbm", Period: tp(4, 4), Octaves: 2, Seed: ts(0x5f1b), Height: 0.3},
			{Name: "ridge", Pattern: "sum", Of: []string{"curvature"}, Levels: &[2]float64{0.6, 0.85}, colorLin: [][3]float64{sec}},
			{Name: "hollow", Pattern: "sum", Of: []string{"cavity"}, Levels: &[2]float64{0.2, 0.7}, colorLin: [][3]float64{grime}, Opacity: tf(0.8)},
		}
		baseRough, occlusion = spec.roughMax, 0.6
	case PresetStylizedToon:
		layers = []TextureLayer{
			{Name: "form", Pattern: "fbm", Period: tp(4, 4), Octaves: 3, Seed: ts(0x7001), Height: 0.6},
			{Name: "band", Pattern: "sum", Of: []string{"form"}, Levels: &[2]float64{0.3, 0.7}, Steps: 4, colorLin: [][3]float64{grime, base, sec}},
			{Name: "ink", Pattern: "sum", Of: []string{"cavity"}, Levels: &[2]float64{0.45, 0.55}, colorLin: [][3]float64{grime}, Opacity: tf(0.6)},
		}
		baseRough = spec.roughMax
	default:
		return nil, fmt.Errorf("unknown procedural material preset %q", p)
	}
	st, errs := compileTexture(TextureDoc{Version: 1, Name: string(p), Tone: tone, Layers: layers})
	if len(errs) > 0 {
		return nil, fmt.Errorf("preset %s: %s", p, errs[0].msg)
	}
	st.baseColor = base
	st.baseRough = baseRough
	st.baseMetal = spec.metallic
	st.occlusion = occlusion
	st.toneGain = toneGain
	st.spec = spec
	return st, nil
}
