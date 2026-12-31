package sceneterraingen

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

func mustTexture(t *testing.T, src string) *sceneassembly.TextureStack {
	t.Helper()
	st, ds := sceneassembly.ParseTexture("t.texture.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("ParseTexture: %v", ds)
	}
	return st
}

// generatorLayers are one layer of every pattern and output, each painting its field into height and a grey ramp.
var generatorLayers = []string{
	"{pattern: noise, period: [4, 6]}",
	"{pattern: fbm, period: 5, octaves: 3}",
	"{pattern: voronoi, period: 5}",
	"{pattern: cells, period: 5, output: edge}",
	"{pattern: voronoi, period: 5, output: cell}",
	"{pattern: bricks, jitter: 0.3}",
	"{pattern: bricks, output: mask}",
	"{pattern: bricks, output: cell}",
	"{pattern: bricks, output: edge}",
	"{pattern: tiles, period: 3, offset: 0.25}",
	"{pattern: planks, jitter: 0.2}",
	"{pattern: planks, output: cell}",
	"{pattern: hexes, jitter: 0.3}",
	"{pattern: hexes, period: [4, 5], output: edge}",
	"{pattern: stripes, period: [3, 2], wave: triangle}",
	"{pattern: stripes, period: [0, 5], wave: saw}",
	"{pattern: stripes, period: 4, wave: square, width: 0.3}",
	"{pattern: stripes, warp: w, warpAmount: 2}",
	"{pattern: gradient, period: [2, 3]}",
	"{pattern: scratches, period: 3, count: 5, width: 0.05}",
	"{pattern: weave, period: 8}",
	"{pattern: weave, period: 8, output: weft}",
	"{pattern: bricks, warp: w, warpAmount: 0.5}",
}

func generatorStack(t *testing.T, layer string) *sceneassembly.TextureStack {
	return mustTexture(t, "version: 1\nlayers:\n  - {name: w, pattern: fbm, period: 3}\n  - {name: g, "+strings.TrimPrefix(layer, "{")+"\n  - {pattern: sum, of: [g], height: 1, color: ['#000000', '#ffffff']}\n")
}

// TestTextureGeneratorsPeriodic checks every pattern and output is a periodic function of UV: the field one whole tile away in u or v is the same, so the maps tile without a seam at any size.
func TestTextureGeneratorsPeriodic(t *testing.T) {
	for _, layer := range generatorLayers {
		st := generatorStack(t, layer)
		ev := newTexEval(st, 64, 64, 1, 3)
		sc := ev.scratch()
		var lo, hi float64 = math.Inf(1), math.Inf(-1)
		bad := 0
		const n = 4000
		for k := range n {
			u := sceneproctex.Hash2D(k, 1, 99)*0.98 + 0.01
			v := sceneproctex.Hash2D(k, 2, 99)*0.98 + 0.01
			at := func(u, v float64) float64 {
				clear(sc.have)
				sc.field[0] = ev.Field(0, sc, 0, 0, u, v)
				return ev.Field(1, sc, 0, 0, u, v)
			}
			a, b, c := at(u, v), at(u+1, v), at(u, v-1)
			if math.Abs(a-b) > 1e-6 || math.Abs(a-c) > 1e-6 {
				bad++
			}
			lo, hi = min(lo, a), max(hi, a)
		}
		// A hard edge (a square wave or a brick mask) may fall between u and u+1 after rounding at a handful of points.
		if bad > n/500 {
			t.Errorf("%s: %d of %d points differ one tile away", layer, bad, n)
		}
		if lo < 0 || hi > 1 || hi-lo < 0.2 {
			t.Errorf("%s: field spans [%.3f, %.3f], want a varied field within [0, 1]", layer, lo, hi)
		}
	}
}

// seamSteps returns the mean difference of img's first channel across the wrap (last to first column and row) and across the middle (column and row size/2-1 to size/2). Every preset's cells divide the tile in two, so both lines cross alike structure and only a seam makes the first larger.
func seamSteps(pix []byte, stride, bpp, size int) (seam, mid float64) {
	at := func(x, y int) float64 { return float64(pix[y*stride+x*bpp]) }
	h := size / 2
	for i := range size {
		seam += math.Abs(at(size-1, i)-at(0, i)) + math.Abs(at(i, size-1)-at(i, 0))
		mid += math.Abs(at(h-1, i)-at(h, i)) + math.Abs(at(i, h-1)-at(i, h))
	}
	return seam / float64(2*size), mid / float64(2*size)
}

// TestTexturePresetsTileable checks every preset's base colour, normal, ORM and height maps wrap without a seam: the step across the tile's edge is no larger than the step across its middle.
func TestTexturePresetsTileable(t *testing.T) {
	for _, p := range sceneproctex.ProcTexPresets() {
		res, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Preset: sceneproctex.ProcTexPreset(p), Size: 128, Seed: 5})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range []struct {
			name        string
			pix         []byte
			stride, bpp int
		}{
			{"basecolor", res.BaseColor.Pix, res.BaseColor.Stride, 4},
			{"normal", res.Normal.Pix, res.Normal.Stride, 4},
			{"orm", res.ORM.Pix[1:], res.ORM.Stride, 4},
			{"height", res.HeightMap.Pix, res.HeightMap.Stride, 2},
		} {
			if seam, mid := seamSteps(m.pix, m.stride, m.bpp, 128); seam > 2*mid+2 {
				t.Errorf("%s %s: the seam steps %.2f, the middle %.2f", p, m.name, seam, mid)
			}
		}
	}
}

// TestTextureDeterministic checks a stack with every kind of reference gives the same maps on every run and different maps for another seed.
func TestTextureDeterministic(t *testing.T) {
	st := mustTexture(t, `version: 1
emissive: '#000000'
occlusion: 0.5
tone: n
layers:
  - {name: n, pattern: fbm, period: 4, color: ['#202020', '#e0e0e0'], height: 0.3}
  - {name: b, pattern: bricks, warp: n, warpAmount: 0.3, height: 1}
  - {pattern: sum, of: [cavity], levels: [0.2, 0.6], color: '#301010', emissive: '#ff4000'}
  - {pattern: sum, of: [slope, curvature, height], weights: [0.3, 0.3, 0.4], roughness: [0.2, 0.9]}
`)
	run := func(seed int64) *sceneproctex.ProcTexResult {
		res, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: st, Size: 64, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	a, b, c := run(1), run(1), run(2)
	for _, pair := range [][2][]byte{{a.BaseColor.Pix, b.BaseColor.Pix}, {a.Normal.Pix, b.Normal.Pix}, {a.ORM.Pix, b.ORM.Pix}, {a.HeightMap.Pix, b.HeightMap.Pix}, {a.Emissive.Pix, b.Emissive.Pix}} {
		if !bytes.Equal(pair[0], pair[1]) {
			t.Fatal("the same stack and seed gave different maps")
		}
	}
	if bytes.Equal(a.BaseColor.Pix, c.BaseColor.Pix) {
		t.Error("another seed gave the same base colour")
	}
	if a.MeanAO >= 1 {
		t.Errorf("occlusion 0.5 left mean AO %.3f", a.MeanAO)
	}
}

// TestTextureLayerSemantics checks the channel rules on small stacks: a ramp, a single painted colour, masks, blends, shaping and the height-derived fields.
func TestTextureLayerSemantics(t *testing.T) {
	texel := func(st *sceneassembly.TextureStack, x, y int) sceneproctex.TexelSurface {
		ev := newTexEval(st, 64, 64, 1, 0)
		var s sceneproctex.TexelSurface
		ev.texel(&ev.full, ev.scratch(), x, y, (float64(x)+0.5)/64, (float64(y)+0.5)/64, &s)
		return s
	}
	// Tiles of 4 cells: texel (8, 8) lies inside a tile, (0, 8) and (16, 8) on the tile's border gap.
	st := mustTexture(t, `version: 1
color: '#ffffff'
roughness: 0.5
layers:
  - {name: t, pattern: tiles, gap: 0.2, bevel: 0.2, height: 1}
  - {name: gap, pattern: tiles, gap: 0.2, output: mask, invert: true}
  - {pattern: sum, of: [gap], color: '#000000', roughness: 0.9}
  - {pattern: sum, of: [cavity], levels: [0.1, 0.2], metallic: 1}
`)
	in, gap := texel(st, 8, 8), texel(st, 16, 8)
	if in.ColorLin != [3]float64{1, 1, 1} || in.Roughness != 0.5 {
		t.Errorf("inside a tile: %+v, want the base colour and roughness", in)
	}
	if gap.ColorLin != [3]float64{0, 0, 0} || gap.Roughness != 0.9 {
		t.Errorf("in the gap: %+v, want the painted colour and roughness", gap)
	}
	if in.Height <= gap.Height {
		t.Errorf("tile height %v not above the gap's %v", in.Height, gap.Height)
	}
	// The cavity mask reaches into the gap's sides and never a tile's middle.
	maxGap := 0.0
	for x := 12; x <= 20; x++ {
		maxGap = max(maxGap, texel(st, x, 8).Metallic)
	}
	if maxGap < 0.99 || in.Metallic != 0 {
		t.Errorf("cavity mask: metallic up to %v in the gap and %v inside, want 1 and 0", maxGap, in.Metallic)
	}

	shaped := mustTexture(t, `version: 1
layers:
  - {name: s, pattern: stripes, period: [1, 0], wave: saw}
  - {name: q, pattern: sum, of: [s], steps: 4}
  - {name: i, pattern: sum, of: [s], invert: true, pow: 2}
  - {name: p, pattern: product, of: [s, s], metallic: [0, 1]}
  - {pattern: sum, of: [q], color: ['#000000', '#ff0000', '#00ff00', '#0000ff']}
  - {pattern: sum, of: [i], color: '#ffffff', blend: add, opacity: 0.5}
`)
	ev := newTexEval(shaped, 64, 64, 1, 0)
	sc := ev.scratch()
	for _, u := range []float64{0.1, 0.3, 0.6, 0.9} {
		var s sceneproctex.TexelSurface
		ev.texel(&ev.full, sc, 0, 0, u, 0.5, &s)
		q := math.Floor(u*4) / 3
		if got := sc.field[1]; math.Abs(got-q) > 1e-12 {
			t.Errorf("steps 4 at %v: %v, want %v", u, got, q)
		}
		if got, want := sc.field[2], 1-u*u; math.Abs(got-want) > 1e-12 {
			t.Errorf("pow then invert at %v: %v, want %v", u, got, want)
		}
		if got := sc.field[3]; math.Abs(got-u*u) > 1e-12 {
			t.Errorf("product at %v: %v, want %v", u, got, u*u)
		}
		stop := int(math.Floor(u * 4))
		want := [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}}[stop]
		add := 0.5 * (1 - u*u)
		for k := range 3 {
			if math.Abs(s.ColorLin[k]-min(want[k]+add, 1)) > 1e-9 {
				t.Errorf("ramp of steps plus an added colour at %v: %v, want stop %v plus %v", u, s.ColorLin, want, add)
				break
			}
		}
	}
}

// TestTextureEmissive checks emission comes out only for a stack that gives off light.
func TestTextureEmissive(t *testing.T) {
	plain, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: mustTexture(t, "version: 1\nlayers: [{pattern: fbm, color: ['#000000', '#ffffff']}]\n"), Size: 64})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Emissive != nil {
		t.Error("a stack without emission wrote an emissive map")
	}
	glow, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: mustTexture(t, "version: 1\nlayers: [{pattern: stripes, period: [4, 0], wave: square, width: 0.25, emissive: '#ff0000'}]\n"), Size: 64})
	if err != nil {
		t.Fatal(err)
	}
	if glow.Emissive == nil {
		t.Fatal("no emissive map")
	}
	lit := 0
	for i := 0; i < len(glow.Emissive.Pix); i += 4 {
		if glow.Emissive.Pix[i] == 255 && glow.Emissive.Pix[i+1] == 0 {
			lit++
		}
	}
	if frac := float64(lit) / (64 * 64); math.Abs(frac-0.25) > 0.02 {
		t.Errorf("a square wave of width 0.25 lit %.3f of the texels", frac)
	}
}

// TestTextureSpecExampleSynthesizes builds the format reference's example, so the one example an agent sees makes maps.
func TestTextureSpecExampleSynthesizes(t *testing.T) {
	f, err := sceneassembly.TextureFormat()
	if err != nil {
		t.Fatal(err)
	}
	st := mustTexture(t, f.Example)
	if _, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: st, Size: 64}); err != nil {
		t.Fatal(fmt.Errorf("example: %w", err))
	}
}

// TestTextureHexes checks the hexes pattern: cells of one value across a hexagon and its wrapped other half, a gap along its border, and regular hexagons at 7 columns to 4 rows.
func TestTextureHexes(t *testing.T) {
	st := mustTexture(t, `version: 1
layers:
  - {pattern: hexes, period: [7, 4], gap: 0.1, output: cell, color: ['#000000', '#ffffff']}
  - {pattern: hexes, period: [7, 4], gap: 0.1, output: mask, invert: true, height: -1, color: '#ff0000'}
`)
	res, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: st, Size: 256})
	if err != nil {
		t.Fatal(err)
	}
	at := func(u, v float64) [3]uint8 {
		x, y := int(u*256)&255, int(v*256)&255
		c := res.BaseColor.NRGBAAt(x, y)
		return [3]uint8{c.R, c.G, c.B}
	}
	red := [3]uint8{255, 0, 0}
	cells := map[[3]uint8]bool{}
	for j := range 4 {
		for i := range 7 {
			for _, h := range []float64{0, 0.5} {
				u, v := (float64(i)+h)/7, (float64(j)+h)/4
				c := at(u, v)
				if c == red || c[0] != c[1] {
					t.Fatalf("the centre of cell %d,%d+%v is %v", i, j, h, c)
				}
				cells[c] = true
				// 0.4 of a width along U and 0.45 of a width towards the corners stay in the cell, half a width along U is its border.
				for _, d := range [][2]float64{{0.4, 0}, {-0.4, 0}, {0, 0.45 / 1.75}, {0, -0.45 / 1.75}} {
					if got := at(u+d[0]/7, v+d[1]/4); got != c {
						t.Errorf("cell %d,%d+%v is %v at offset %v, want %v", i, j, h, got, d, c)
					}
				}
				if got := at(u+0.5/7, v); got != red {
					t.Errorf("cell %d,%d+%v has %v at its border, want the gap", i, j, h, got)
				}
			}
		}
	}
	if len(cells) < 40 {
		t.Errorf("56 cells have only %d values", len(cells))
	}
}

// TestTextureOwnRelief checks OwnRelief wears the ridges and soils the hollows of the tile's own height, each only as asked, and gives way to a curvature map.
func TestTextureOwnRelief(t *testing.T) {
	half, zero := 0.5, 0.0
	run := func(o sceneassembly.ProcTexOptions) *sceneproctex.ProcTexResult {
		o.Preset, o.Size = sceneproctex.PresetHexScifi, 128
		res, err := SynthesizeProcTex(o)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	plain := run(sceneassembly.ProcTexOptions{EdgeWear: &half, CreviceGrime: &half})
	if plain.MeanWear != 0 || plain.MeanGrime != 0 {
		t.Errorf("without OwnRelief a tile wears %v and soils %v", plain.MeanWear, plain.MeanGrime)
	}
	worn := run(sceneassembly.ProcTexOptions{EdgeWear: &half, OwnRelief: true})
	if worn.MeanWear == 0 || worn.MeanGrime != 0 {
		t.Errorf("edge wear 0.5 wears %v and soils %v", worn.MeanWear, worn.MeanGrime)
	}
	soiled := run(sceneassembly.ProcTexOptions{CreviceGrime: &half, OwnRelief: true})
	if soiled.MeanWear != 0 || soiled.MeanGrime == 0 {
		t.Errorf("crevice grime 0.5 wears %v and soils %v", soiled.MeanWear, soiled.MeanGrime)
	}
	flat := image.NewGray16(image.Rect(0, 0, 1, 1))
	flat.SetGray16(0, 0, color.Gray16{Y: 0x8000})
	if r := run(sceneassembly.ProcTexOptions{EdgeWear: &half, CreviceGrime: &zero, CurvatureMap: flat, OwnRelief: true}); r.MeanWear != 0 {
		t.Errorf("a flat curvature map wears %v", r.MeanWear)
	}
	if none := run(sceneassembly.ProcTexOptions{}); !bytes.Equal(none.BaseColor.Pix, plain.BaseColor.Pix) {
		t.Error("the wear amounts changed a tile without maps")
	}
}

// TestTextureSolid checks a solid layer fills its mask with its one value, where fbm covers about half of it and ThinLayers says so.
func TestTextureSolid(t *testing.T) {
	stack := func(pattern string) *sceneassembly.TextureStack {
		return mustTexture(t, "version: 1\ncolor: '#000000'\nroughness: 0\nlayers:\n  - {name: brick, pattern: bricks, output: mask}\n  - {name: paint, pattern: "+pattern+", mask: brick, color: '#ffffff', roughness: 1}\n")
	}
	bright := func(st *sceneassembly.TextureStack) float64 {
		res, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: st, Size: 128})
		if err != nil {
			t.Fatal(err)
		}
		return float64(res.ORM.Pix[4*(128*8+16)+1]) / 255
	}
	solid, thin := stack("solid"), stack("fbm")
	if got := bright(solid); got < 0.99 {
		t.Errorf("a solid layer covers %.2f of its mask", got)
	}
	if got := bright(thin); got > 0.9 {
		t.Errorf("an fbm layer covers %.2f of its mask", got)
	}
	if got := ThinLayers(solid, 1, 0); len(got) > 0 {
		t.Errorf("a solid layer is thin: %+v", got)
	}
	if got := ThinLayers(thin, 1, 0); len(got) != 1 || got[0].Index != 1 || got[0].Name != "paint" || got[0].Cover < 0.3 || got[0].Cover > 0.7 {
		t.Errorf("thin layers %+v, want layer 1 at about a half", got)
	}
}
