package review

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var (
	steel = scenemodel.Material{Name: "steel", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.52, W: 1}, Metallic: 1, Roughness: 0.3}
	wood  = scenemodel.Material{Name: "wood", BaseColor: math3d.Vec4{X: 0.3, Y: 0.18, Z: 0.09, W: 1}, Roughness: 0.8}
	white = scenemodel.Material{Name: "white", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
)

func model(t *testing.T, parts ...scenemodel.Part) *scenemodel.Built {
	t.Helper()
	root, node := scene3d.NewNode("main"), scene3d.NewNode("m")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"m": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "m", Parts: parts}},
		Meshes:    1,
	}
}

// ring is a closed outline in the plane z=0, counterclockwise, with a smooth point where the outline curves and a sharp one at a corner.
type ring []struct {
	x, y  float64
	sharp bool
}

func toothed(teeth int, inner, outer float64) ring {
	var r ring
	for i := range teeth * 2 {
		for _, end := range []float64{0.05, 0.95} {
			sin, cos := math.Sincos((float64(i) + end) * math.Pi / float64(teeth))
			radius := inner
			if i%2 == 1 {
				radius = outer
			}
			r = append(r, struct {
				x, y  float64
				sharp bool
			}{radius * cos, radius * sin, true})
		}
	}
	return r
}

func round(n int, radius float64, sharp bool) ring {
	var r ring
	for i := range n {
		sin, cos := math.Sincos(float64(i) * 2 * math.Pi / float64(n))
		r = append(r, struct {
			x, y  float64
			sharp bool
		}{radius * cos, radius * sin, sharp})
	}
	return r
}

// prism raises r to depth, with its rims cut back by a chamfer of width bevel when that is above 0.
func prism(r ring, depth, bevel float64) render3d.Mesh {
	var m render3d.Mesh
	n := len(r)
	quad := func(p, q [2]math3d.Vec3, np, nq math3d.Vec3) {
		i := uint32(len(m.Positions))
		m.Positions = append(m.Positions, p[0], q[0], q[1], p[1])
		m.Normals = append(m.Normals, np, nq, nq, np)
		m.Indices = append(m.Indices, i, i+1, i+2, i, i+2, i+3)
	}
	at := func(i int, z, inset float64) math3d.Vec3 {
		p := r[i%n]
		s := 1 - inset/math.Hypot(p.x, p.y)
		return math3d.Vec3{X: float32(p.x * s), Y: float32(p.y * s), Z: float32(z)}
	}
	side := func(i int) math3d.Vec3 {
		return at(i+1, 0, 0).Sub(at(i, 0, 0)).Cross(math3d.Vec3{Z: 1}).Norm()
	}
	wall := func(z0, in0, z1, in1 float64) {
		for i := range n {
			a, b := side(i), side(i)
			if !r[i].sharp {
				a = a.Add(side(i + n - 1)).Norm()
			}
			if !r[(i+1)%n].sharp {
				b = b.Add(side(i + 1)).Norm()
			}
			tilt := math3d.Vec3{Z: float32((in1 - in0) / math.Max(z1-z0, 1e-9))}
			quad([2]math3d.Vec3{at(i, z0, in0), at(i, z1, in1)}, [2]math3d.Vec3{at(i+1, z0, in0), at(i+1, z1, in1)}, a.Add(tilt).Norm(), b.Add(tilt).Norm())
		}
	}
	if bevel > 0 {
		wall(-depth/2, bevel, -depth/2+bevel, 0)
		wall(depth/2-bevel, 0, depth/2, bevel)
	}
	wall(-depth/2+bevel, 0, depth/2-bevel, 0)
	for _, z := range []float64{-depth / 2, depth / 2} {
		up := math3d.Vec3{Z: float32(math.Copysign(1, z))}
		c := uint32(len(m.Positions))
		m.Positions, m.Normals = append(m.Positions, math3d.Vec3{Z: float32(z)}), append(m.Normals, up)
		for i := range n {
			m.Positions, m.Normals = append(m.Positions, at(i, z, bevel)), append(m.Normals, up)
			j, k := c+1+uint32(i), c+1+uint32((i+1)%n)
			if z < 0 {
				j, k = k, j
			}
			m.Indices = append(m.Indices, c, j, k)
		}
	}
	return m
}

func scaled(m render3d.Mesh, by float32) render3d.Mesh {
	for i := range m.Positions {
		m.Positions[i] = m.Positions[i].Scale(by)
	}
	return m
}

// plane is a level square of the given size whose texture repeats the given number of times.
func plane(size, repeats float32) render3d.Mesh {
	var m render3d.Mesh
	for _, c := range [][2]float32{{-1, -1}, {-1, 1}, {1, 1}, {1, -1}} {
		m.Positions = append(m.Positions, math3d.Vec3{X: c[0] * size / 2, Z: c[1] * size / 2})
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: (c[0] + 1) / 2 * repeats, Y: (c[1] + 1) / 2 * repeats})
	}
	m.Indices = []uint32{0, 1, 2, 0, 2, 3}
	return m
}

// patchy is a texture with a dark blot, grainy one of fine even noise, tiled one of four by four tiles and checkered one of two by two squares.
func patchy() *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range 64 * 64 {
		x, y := float64(i%64-24), float64(i/64-38)
		v := uint8(150 - 60*math.Exp(-(x*x+y*y)/200))
		img.Set(i%64, i/64, color.RGBA{R: v, G: v, B: v / 2, A: 255})
	}
	return &scenemodel.Texture{Image: img}
}

func checkered() *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range 64 * 64 {
		v := uint8(230)
		if (i%64 < 32) == (i/64 < 32) {
			v = 30
		}
		img.Set(i%64, i/64, color.RGBA{R: v, G: v, B: v, A: 255})
	}
	return &scenemodel.Texture{Image: img}
}

// painted is one picture of a whole ground: t, times across and down, with a round clearing painted over it.
func painted(t *scenemodel.Texture, times int) *scenemodel.Texture {
	const n = 256
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	from := t.Image.Bounds().Dx()
	for i := range n * n {
		x, y := i%n, i/n
		if (x-140)*(x-140)+(y-120)*(y-120) < 45*45 {
			img.Set(x, y, color.RGBA{R: 140, G: 100, B: 60, A: 255})
			continue
		}
		tile := n / times
		img.Set(x, y, t.Image.At(x%tile*from/tile, y%tile*from/tile))
	}
	return &scenemodel.Texture{Image: img}
}

func grainy() *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	noise := rand.New(rand.NewPCG(1, 2))
	for i := range 64 * 64 {
		v := uint8(80 + noise.IntN(40))
		img.Set(i%64, i/64, color.RGBA{R: v, G: v, B: v / 2, A: 255})
	}
	return &scenemodel.Texture{Image: img}
}

func tiled() *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range 64 * 64 {
		v := uint8(150)
		if i%16 < 3 || i/64%16 < 3 {
			v = 60
		}
		img.Set(i%64, i/64, color.RGBA{R: v, G: v, B: v, A: 255})
	}
	return &scenemodel.Texture{Image: img}
}

func with(m scenemodel.Material, t *scenemodel.Texture) scenemodel.Material {
	m.BaseColorTexture = t
	return m
}

// folded is m with every nth quad's corner pulled across the edge it shares with the next, as a bad reduction leaves it.
func folded(m render3d.Mesh, nth int) render3d.Mesh {
	m.Positions, m.Normals, m.Indices = slices.Clone(m.Positions), slices.Clone(m.Normals), slices.Clone(m.Indices)
	for i := 0; i+6 <= len(m.Indices)/2; i += 6 * nth {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		// A flap over the first triangle, hinged on its edge a-b.
		v := uint32(len(m.Positions))
		lift := b.Sub(a).Cross(c.Sub(a)).Norm().Scale(0.004)
		m.Positions = append(m.Positions, a, b, a.Add(b).Add(c).Scale(1.0/3).Add(lift))
		m.Normals = append(m.Normals, lift, lift, lift)
		m.Indices = append(m.Indices, v+1, v, v+2)
		m.Indices[i+1], m.Indices[i+2] = m.Indices[i], m.Indices[i]
	}
	return m
}

func codes(r *Report) []string {
	out := []string{}
	for _, f := range r.Findings {
		out = append(out, f.Code)
	}
	return out
}

func TestLook(t *testing.T) {
	gear := func(m scenemodel.Material, bevel float64) scenemodel.Part {
		return scenemodel.Part{Mesh: prism(toothed(16, 0.8, 1), 0.4, bevel), Material: m}
	}
	ground := func(repeats float32, tex *scenemodel.Texture) *scenemodel.Built {
		return model(t, scenemodel.Part{Mesh: plane(20, repeats), Material: with(wood, tex)}, gear(wood, 0))
	}
	inward := prism(round(32, 1, false), 1, 0.05)
	for i := 0; i < len(inward.Indices); i += 3 {
		inward.Indices[i], inward.Indices[i+1] = inward.Indices[i+1], inward.Indices[i]
	}
	// top is a level textured square at a height, over a post that stands on the floor.
	top := func(size, height float32) *scenemodel.Built {
		m := plane(size, 8)
		for i := range m.Positions {
			m.Positions[i].Y += height
		}
		return model(t, scenemodel.Part{Mesh: m, Material: with(wood, grainy())}, scenemodel.Part{Mesh: scaled(prism(round(16, 1, false), 2, 0.05), height/2), Material: wood})
	}
	lid := gear(steel, 0)
	for i := range lid.Mesh.Positions {
		lid.Mesh.Positions[i].Z += 1.35
	}
	crystal := steel
	crystal.Metallic, crystal.Roughness, crystal.Emissive = 0.1, 0.1, math3d.Vec3{X: 0.1, Y: 0.3, Z: 0.5}
	for _, tc := range []struct {
		name string
		b    *scenemodel.Built
		want []string
	}{
		{"sharp steel gear", model(t, gear(steel, 0)), []string{CodeSharpEdges}},
		{"bevelled steel gear", model(t, gear(steel, 0.03)), []string{}},
		{"sharp steel building", model(t, scenemodel.Part{Mesh: scaled(prism(toothed(16, 0.8, 1), 0.4, 0), 20), Material: steel}), []string{}},
		{"sharp wooden gear", model(t, gear(wood, 0)), []string{}},
		{"faceted steel drum", model(t, scenemodel.Part{Mesh: prism(round(24, 1, true), 1, 0.05), Material: steel}), []string{CodeFacets}},
		{"round steel drum", model(t, scenemodel.Part{Mesh: prism(round(24, 1, false), 1, 0.05), Material: steel}), []string{}},
		{"pure white drum", model(t, scenemodel.Part{Mesh: prism(round(32, 1, false), 1, 0.05), Material: white}), []string{CodeWhite}},
		{"textured white drum", model(t, scenemodel.Part{Mesh: prism(round(32, 1, false), 1, 0.05), Material: with(white, patchy())}), []string{}},
		{"drum turned inside out", model(t, scenemodel.Part{Mesh: inward, Material: wood}), []string{CodeInsideOut}},
		{"room seen from outside", model(t, scenemodel.Part{Mesh: scaled(inward, 4), Material: wood}, gear(wood, 0.03)), []string{}},
		{"wooden drum with a sharp steel cap", model(t, scenemodel.Part{Mesh: scaled(prism(round(48, 1, false), 1, 0.05), 2.2), Material: wood}, lid), []string{}},
		{"cut crystal", model(t, gear(crystal, 0)), []string{}},
		{"table top", top(1.6, 0.8), []string{}},
		{"roof", top(12, 4), []string{}},
		{"ground with a pattern", ground(12, patchy()), []string{CodeFlatGround}},
		{"ground with an even grain", ground(12, grainy()), []string{CodeFlatGround}},
		{"ground with tiles", ground(12, tiled()), []string{}},
		{"ground with one texture", ground(1, patchy()), []string{}},
		{"checkered floor", ground(12, checkered()), []string{}},
		{"ground with a pattern painted into one picture", ground(1, painted(patchy(), 4)), []string{CodeFlatGround}},
		{"ground with a grain painted into one picture", ground(1, painted(grainy(), 4)), []string{CodeFlatGround}},
		{"floor with tiles painted into one picture", ground(1, painted(tiled(), 2)), []string{}},
		{"checkered floor painted into one picture", ground(1, painted(checkered(), 4)), []string{}},
	} {
		rep, err := Look(tc.b, Options{Path: "m.glb"})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := codes(rep); !slices.Equal(got, tc.want) {
			t.Errorf("%s: findings %v, want %v", tc.name, got, tc.want)
		}
		if len(rep.Spots) == 0 {
			t.Errorf("%s: no close-ups", tc.name)
		}
		for i, f := range rep.Findings {
			if f.Message == "" || f.Fix == "" {
				t.Errorf("%s: %+v has no message or fix", tc.name, f)
			}
			if f.Code != CodeWhite && rep.Spots[i].Finding != i+1 {
				t.Errorf("%s: spot %d shows finding %d", tc.name, i, rep.Spots[i].Finding)
			}
		}
	}
}

func TestLookReduced(t *testing.T) {
	drum := prism(round(48, 1, false), 1, 0.05)
	knob := prism(round(16, 0.2, false), 0.3, 0.02)
	for i := range knob.Positions {
		knob.Positions[i].Z += 0.7
	}
	source := model(t, scenemodel.Part{Mesh: drum, Material: steel}, scenemodel.Part{Mesh: knob, Material: wood})
	coarse := prism(round(24, 1, false), 1, 0)
	small := prism(round(8, 0.2, false), 0.3, 0)
	for i := range small.Positions {
		small.Positions[i].Z += 0.7
	}
	for _, tc := range []struct {
		name string
		b    *scenemodel.Built
		want []string
	}{
		{"clean", model(t, scenemodel.Part{Mesh: coarse, Material: steel}, scenemodel.Part{Mesh: small, Material: wood}), []string{}},
		{"folded", model(t, scenemodel.Part{Mesh: folded(coarse, 2), Material: steel}, scenemodel.Part{Mesh: small, Material: wood}), []string{CodeTorn}},
		{"without the knob", model(t, scenemodel.Part{Mesh: coarse, Material: steel}), []string{CodePartsLost}},
	} {
		rep, err := Look(tc.b, Options{Path: "m_lod1.glb", Source: source, SourcePath: "m.glb"})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := codes(rep)
		if len(got) > 0 {
			got = got[:1]
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: findings %+v, want %v first", tc.name, rep.Findings, tc.want)
		}
	}
}

// TestLookLevels holds that a chain's level is judged at the size it is drawn at, and named once with a command that makes the chain anew.
func TestLookLevels(t *testing.T) {
	fine, coarse := prism(round(48, 1, false), 1, 0.05), prism(round(24, 1, false), 1, 0)
	card := wood
	for _, tc := range []struct {
		name string
		// from is the share of the screen's height below which the first and the second coarser level are drawn.
		from   [2]float32
		levels [2]render3d.Mesh
		card   *scenemodel.Material
		want   []string
	}{
		{"clean", [2]float32{0.5, 0.2}, [2]render3d.Mesh{coarse, coarse}, nil, []string{}},
		{"torn twice", [2]float32{0.5, 0.3}, [2]render3d.Mesh{folded(coarse, 2), folded(coarse, 2)}, nil, []string{CodeTorn}},
		{"torn where nobody sees it", [2]float32{0.5, 0.01}, [2]render3d.Mesh{coarse, folded(coarse, 2)}, nil, []string{}},
		{"card", [2]float32{0.5, 0.3}, [2]render3d.Mesh{coarse, plane(2, 1)}, &card, []string{}},
	} {
		b := model(t, scenemodel.Part{Mesh: fine, Material: wood, LODs: []scenemodel.PartLOD{
			{Mesh: fine, MinScreenRatio: tc.from[0]}, {Mesh: tc.levels[0], MinScreenRatio: tc.from[1]}, {Mesh: tc.levels[1], Material: tc.card},
		}})
		rep, err := Look(b, Options{Path: "m.glb"})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := codes(rep); !slices.Equal(got, tc.want) {
			t.Errorf("%s: findings %+v, want %v", tc.name, rep.Findings, tc.want)
		}
		for _, f := range rep.Findings {
			if !strings.Contains(f.Message, "level 1: ") || !strings.HasSuffix(f.Message, "; also at level 2") || !strings.Contains(f.Fix, "-ratios 1,") {
				t.Errorf("%s: %+v", tc.name, f)
			}
		}
	}
}

func TestLookEmpty(t *testing.T) {
	if _, err := Look(model(t), Options{}); err == nil {
		t.Error("a model without a surface was reviewed")
	}
}
