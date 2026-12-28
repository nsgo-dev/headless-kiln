package meshto

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mttmDefaultStyle  = "cedar"
	mttmDefaultWidth  = 0.80
	mttmDefaultDepth  = 0.80
	mttmDefaultHeight = 4.20
	mttmDefaultTiers  = 3
	mttmDefaultWings  = true
	mttmDefaultSeed   = int64(1)

	mttmMinTiers = 2
	mttmMaxTiers = 5
)

var MeshtotemCommand = &clikit.Command{
	Name:    "meshtotem",
	Summary: "Generate procedural 3D carved totem pole and shamanic spirit ward GLBs (cedar, shaman, stone)",
	Define:  mttmDefine,
}

type mttmOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tiers  int
	Wings  bool
	Seed   int64
}

type mttmReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiers     int        `json:"tiers"`
	Wings     bool       `json:"wings"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mttmResult struct {
	clikit.Result
	mttmReport
}

func mttmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiers   int
		wings   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mttmDefaultStyle, "totem `style`: cedar, shaman, or stone")
	fs.Float64Var(&width, "width", mttmDefaultWidth, "base pole `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mttmDefaultDepth, "base pole `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mttmDefaultHeight, "overall totem `height` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", mttmDefaultTiers, "number of stacked carved guardian `tiers` (2..5)")
	fs.BoolVar(&wings, "wings", mttmDefaultWings, "include crowning wings, horns, or ceremonial headdress")
	fs.Int64Var(&seed, "seed", mttmDefaultSeed, "deterministic PRNG `seed` for carving and ornament variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh totem takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh totem needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mttmValidStyle(style) {
			return clikit.Usagef("-style must be cedar, shaman, or stone, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if tiers < mttmMinTiers || tiers > mttmMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mttmMinTiers, mttmMaxTiers, tiers)
		}

		opts := mttmOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiers:  tiers,
			Wings:  wings,
			Seed:   seed,
		}

		built, rep, err := mttmBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh totem: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return err
		}
		rep.Output = outPath

		doc := mttmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtotem"},
			mttmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, tiers=%d, wings=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tiers, rep.Wings, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mttmValidStyle(s string) bool {
	switch s {
	case "cedar", "shaman", "stone":
		return true
	default:
		return false
	}
}

// mttmRNG is a deterministic splitmix64 PRNG.
type mttmRNG struct {
	state uint64
}

func mttmNewRNG(seed int64) *mttmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mttmRNG{state: s}
}

func (r *mttmRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mttmRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mttmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mttmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mttmMaterials struct {
	cedar     *mttmSubmesh
	darkwood  *mttmSubmesh
	crimson   *mttmSubmesh
	turquoise *mttmSubmesh
	charcoal  *mttmSubmesh
	stone     *mttmSubmesh
	moss      *mttmSubmesh
	bone      *mttmSubmesh
	rope      *mttmSubmesh
	gold      *mttmSubmesh
	glow      *mttmSubmesh
}

func mttmNewMaterials() *mttmMaterials {
	return &mttmMaterials{
		cedar:     &mttmSubmesh{},
		darkwood:  &mttmSubmesh{},
		crimson:   &mttmSubmesh{},
		turquoise: &mttmSubmesh{},
		charcoal:  &mttmSubmesh{},
		stone:     &mttmSubmesh{},
		moss:      &mttmSubmesh{},
		bone:      &mttmSubmesh{},
		rope:      &mttmSubmesh{},
		gold:      &mttmSubmesh{},
		glow:      &mttmSubmesh{},
	}
}

func (m *mttmMaterials) all() []*mttmSubmesh {
	return []*mttmSubmesh{
		m.cedar, m.darkwood, m.crimson, m.turquoise, m.charcoal,
		m.stone, m.moss, m.bone, m.rope, m.gold, m.glow,
	}
}

func mttmSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mttmHex(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mttmSRGBToLinear(float64(r) / 255.0)),
		Y: float32(mttmSRGBToLinear(float64(g) / 255.0)),
		Z: float32(mttmSRGBToLinear(float64(b) / 255.0)),
		W: 1,
	}
}

func mttmGlowColor(style string) (math3d.Vec4, math3d.Vec3) {
	switch style {
	case "shaman":
		// Elemental cyan-azure spirit crystal glow.
		c := mttmHex(72, 232, 255)
		return c, math3d.Vec3{X: c.X * 2.4, Y: c.Y * 2.4, Z: c.Z * 2.4}
	case "stone":
		// Mystical temple jade eye glow.
		c := mttmHex(68, 245, 138)
		return c, math3d.Vec3{X: c.X * 2.2, Y: c.Y * 2.2, Z: c.Z * 2.2}
	default:
		// Warm amber spirit highlight if used.
		c := mttmHex(255, 196, 82)
		return c, math3d.Vec3{X: c.X * 1.8, Y: c.Y * 1.8, Z: c.Z * 1.8}
	}
}

func mttmBuild(opts mttmOptions) (*scenemodel.Built, mttmReport, error) {
	mats := mttmNewMaterials()
	rng := mttmNewRNG(opts.Seed)

	switch opts.Style {
	case "cedar":
		mttmBuildCedar(mats, rng, opts.Tiers, opts.Wings)
	case "shaman":
		mttmBuildShaman(mats, rng, opts.Tiers, opts.Wings)
	case "stone":
		mttmBuildStone(mats, rng, opts.Tiers, opts.Wings)
	default:
		return nil, mttmReport{}, fmt.Errorf("gen mesh totem: unsupported style %q", opts.Style)
	}

	// Ground cleanly on y=0 and apply requested width, depth, and height scaling.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			y := float64(v.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
		maxY = mttmDefaultHeight
	}
	rawHeight := maxY - minY
	if rawHeight < 1e-6 {
		rawHeight = mttmDefaultHeight
	}

	sx := opts.Width / mttmDefaultWidth
	sy := opts.Height / rawHeight
	sz := opts.Depth / mttmDefaultDepth

	for _, sub := range mats.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32(float64(p.Z) * sz),
			}
		}
		// Re-normalize normals under non-uniform scaling via inverse transpose.
		invSX := 1.0 / sx
		invSY := 1.0 / sy
		invSZ := 1.0 / sz
		for i := range sub.normals {
			n := sub.normals[i]
			nx := float64(n.X) * invSX
			ny := float64(n.Y) * invSY
			nz := float64(n.Z) * invSZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-10 {
				sub.normals[i] = math3d.Vec3{
					X: float32(nx / l),
					Y: float32(ny / l),
					Z: float32(nz / l),
				}
			} else {
				sub.normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
			}
		}
	}

	glowBase, glowEmit := mttmGlowColor(opts.Style)
	stoneBase := mttmHex(102, 106, 108)
	stoneRough := float32(0.86)
	if opts.Style == "stone" {
		stoneBase = mttmHex(82, 88, 86)
		stoneRough = 0.88
	}

	matDefs := []struct {
		sub *mttmSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.cedar,
			mat: scenemodel.Material{
				Name:      "totem_cedar",
				BaseColor: mttmHex(148, 84, 52),
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.darkwood,
			mat: scenemodel.Material{
				Name:      "totem_darkwood",
				BaseColor: mttmHex(72, 46, 32),
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.crimson,
			mat: scenemodel.Material{
				Name:      "totem_crimson",
				BaseColor: mttmHex(166, 36, 30),
				Roughness: 0.68,
				Metallic:  0.03,
			},
		},
		{
			sub: mats.turquoise,
			mat: scenemodel.Material{
				Name:      "totem_turquoise",
				BaseColor: mttmHex(44, 146, 142),
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.charcoal,
			mat: scenemodel.Material{
				Name:      "totem_charcoal",
				BaseColor: mttmHex(32, 30, 30),
				Roughness: 0.80,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.stone,
			mat: scenemodel.Material{
				Name:      "totem_stone",
				BaseColor: stoneBase,
				Roughness: stoneRough,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.moss,
			mat: scenemodel.Material{
				Name:      "totem_moss",
				BaseColor: mttmHex(68, 102, 48),
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.bone,
			mat: scenemodel.Material{
				Name:      "totem_bone",
				BaseColor: mttmHex(218, 206, 182),
				Roughness: 0.56,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.rope,
			mat: scenemodel.Material{
				Name:      "totem_rope",
				BaseColor: mttmHex(152, 122, 78),
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.gold,
			mat: scenemodel.Material{
				Name:      "totem_gold",
				BaseColor: mttmHex(214, 170, 62),
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.glow,
			mat: scenemodel.Material{
				Name:      "totem_glow",
				BaseColor: glowBase,
				Emissive:  glowEmit,
				Roughness: 0.16,
				Metallic:  0.06,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("totem")
	if err := root.AddChild(node); err != nil {
		return nil, mttmReport{}, fmt.Errorf("gen mesh totem: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"totem": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "totem",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}

	rep := mttmReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tiers:     opts.Tiers,
		Wings:     opts.Wings,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// --- Geometry primitives ---

func mttmVec3(x, y, z float64) [3]float64 {
	return [3]float64{x, y, z}
}

func mttmSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mttmCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mttmNormalize(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-10 {
		return [3]float64{0, 1, 0}, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

func mttmRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		cx, sx := math.Cos(rx), math.Sin(rx)
		y, z = y*cx-z*sx, y*sx+z*cx
	}
	if ry != 0 {
		cy, sy := math.Cos(ry), math.Sin(ry)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	if rz != 0 {
		cz, sz := math.Cos(rz), math.Sin(rz)
		x, y = x*cz-y*sz, x*sz+y*cz
	}
	return [3]float64{x, y, z}
}

func mttmAddTri(sub *mttmSubmesh, p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	n, ok := mttmNormalize(mttmCross(mttmSub(p1, p0), mttmSub(p2, p0)))
	if !ok {
		return
	}
	base := uint32(len(sub.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	sub.positions = append(sub.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	sub.normals = append(sub.normals, nv, nv, nv)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	sub.indices = append(sub.indices, base, base+1, base+2)
}

func mttmAddQuad(sub *mttmSubmesh, p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	mttmAddTri(sub, p0, p1, p2, [2]float64{0, 0}, [2]float64{uScale, 0}, [2]float64{uScale, vScale})
	mttmAddTri(sub, p0, p2, p3, [2]float64{0, 0}, [2]float64{uScale, vScale}, [2]float64{0, vScale})
}

func mttmAddBox(sub *mttmSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	p000 := mttmVec3(x0, y0, z0)
	p100 := mttmVec3(x1, y0, z0)
	p110 := mttmVec3(x1, y1, z0)
	p010 := mttmVec3(x0, y1, z0)
	p001 := mttmVec3(x0, y0, z1)
	p101 := mttmVec3(x1, y0, z1)
	p111 := mttmVec3(x1, y1, z1)
	p011 := mttmVec3(x0, y1, z1)

	mttmAddQuad(sub, p001, p101, p111, p011, dx, dy) // +Z
	mttmAddQuad(sub, p100, p000, p010, p110, dx, dy) // -Z
	mttmAddQuad(sub, p101, p100, p110, p111, dz, dy) // +X
	mttmAddQuad(sub, p000, p001, p011, p010, dz, dy) // -X
	mttmAddQuad(sub, p011, p111, p110, p010, dx, dz) // +Y
	mttmAddQuad(sub, p000, p100, p101, p001, dx, dz) // -Y
}

func mttmAddRotBox(sub *mttmSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(x, y, z float64) [3]float64 {
		r := mttmRotateXYZ([3]float64{x, y, z}, rx, ry, rz)
		return [3]float64{r[0] + cx, r[1] + cy, r[2] + cz}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	mttmAddQuad(sub, p001, p101, p111, p011, sx, sy)
	mttmAddQuad(sub, p100, p000, p010, p110, sx, sy)
	mttmAddQuad(sub, p101, p100, p110, p111, sz, sy)
	mttmAddQuad(sub, p000, p001, p011, p010, sz, sy)
	mttmAddQuad(sub, p011, p111, p110, p010, sx, sz)
	mttmAddQuad(sub, p000, p100, p101, p001, sx, sz)
}

func mttmAddCylEllipticY(sub *mttmSubmesh, cx, cz, y0, y1, rx0, rz0, rx1, rz1 float64, segs int) {
	if y1 <= y0 || segs < 3 {
		return
	}
	h := y1 - y0
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)

		x0, z0 := cx+rx0*ca, cz+rz0*sa
		x1, z1 := cx+rx1*ca, cz+rz1*sa

		// Approximate outward normal for tapered elliptic cylinder.
		drx := (rx0 - rx1) / h
		drz := (rz0 - rz1) / h
		nx := ca / math.Max(0.5*(rx0+rx1), 1e-4)
		nz := sa / math.Max(0.5*(rz0+rz1), 1e-4)
		ny := (drx*ca*ca + drz*sa*sa) / math.Max(0.5*(rx0+rx1+rz0+rz1)*0.5, 1e-4)
		n, _ := mttmNormalize([3]float64{nx, ny, nz})
		nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

		sub.positions = append(sub.positions,
			math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)},
		)
		sub.normals = append(sub.normals, nv, nv)
		sub.uvs = append(sub.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: float32(h)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sub.indices = append(sub.indices, i0, i3, i2, i0, i1, i3)
	}

	// Top cap (+Y).
	if rx1 > 1e-5 && rz1 > 1e-5 {
		topCenter := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + rx1*ca), Y: float32(y1), Z: float32(cz + rz1*sa)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, topCenter, topCenter+1+uint32(i+1), topCenter+1+uint32(i))
		}
	}

	// Bottom cap (-Y).
	if rx0 > 1e-5 && rz0 > 1e-5 {
		botCenter := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + rx0*ca), Y: float32(y0), Z: float32(cz + rz0*sa)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, botCenter, botCenter+1+uint32(i), botCenter+1+uint32(i+1))
		}
	}
}

func mttmAddCylY(sub *mttmSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int) {
	mttmAddCylEllipticY(sub, cx, cz, y0, y1, r0, r0, r1, r1, segs)
}

func mttmAddFlutedDrumY(sub *mttmSubmesh, cx, cz, y0, y1, r0, r1, fluteAmp float64, fluteFreq int, segs int) {
	if y1 <= y0 || segs < 6 {
		return
	}
	ringPts := func(y, r float64) [][3]float64 {
		pts := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			rad := r + fluteAmp*math.Cos(float64(fluteFreq)*ang)
			pts[i] = [3]float64{cx + rad*math.Cos(ang), y, cz + rad*math.Sin(ang)}
		}
		return pts
	}
	bot := ringPts(y0, r0)
	top := ringPts(y1, r1)
	h := y1 - y0
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		mttmAddQuad(sub, bot[i], top[i], top[ni], bot[ni], h, 1.0/float64(segs))
	}
	cTop := [3]float64{cx, y1, cz}
	cBot := [3]float64{cx, y0, cz}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		mttmAddTri(sub, cTop, top[ni], top[i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		mttmAddTri(sub, cBot, bot[i], bot[ni], [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.5})
	}
}

func mttmAddRod(sub *mttmSubmesh, a, b [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		return
	}
	d := mttmSub(b, a)
	length := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if length < 1e-6 {
		return
	}
	dir := [3]float64{d[0] / length, d[1] / length, d[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis, _ := mttmNormalize(mttmCross(up, dir))
	vAxis, _ := mttmNormalize(mttmCross(dir, uAxis))

	ringA := make([][3]float64, segs)
	ringB := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		ringA[i] = [3]float64{a[0] + r0*rx, a[1] + r0*ry, a[2] + r0*rz}
		ringB[i] = [3]float64{b[0] + r1*rx, b[1] + r1*ry, b[2] + r1*rz}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		mttmAddQuad(sub, ringA[i], ringA[ni], ringB[ni], ringB[i], 1.0/float64(segs), length)
		if r0 > 1e-5 {
			mttmAddTri(sub, a, ringA[ni], ringA[i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
		if r1 > 1e-5 {
			mttmAddTri(sub, b, ringB[i], ringB[ni], [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.5})
		}
	}
}

func mttmAddSphere(sub *mttmSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	base := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			n, _ := mttmNormalize([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sub.normals = append(sub.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				sub.indices = append(sub.indices, i0, i1, i2)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i1, i3, i2)
			}
		}
	}
}

func mttmAddOctaCrystal(sub *mttmSubmesh, cx, cy, cz, rx, ry, rz float64) {
	top := [3]float64{cx, cy + ry, cz}
	bot := [3]float64{cx, cy - ry, cz}
	ring := [][3]float64{
		{cx + rx, cy, cz},
		{cx, cy, cz + rz},
		{cx - rx, cy, cz},
		{cx, cy, cz - rz},
	}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mttmAddTri(sub, ring[i], ring[ni], top, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		mttmAddTri(sub, ring[ni], ring[i], bot, [2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0.5, 1})
	}
}

func mttmAddTorusAxis(sub *mttmSubmesh, cx, cy, cz, majorR, minorR float64, axis byte, segs, tubeSegs int) {
	if segs < 6 || tubeSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			var lx, ly, lz, nx, ny, nz float64
			switch axis {
			case 'x':
				lx, ly, lz = minorR*sp, rr*ct, rr*st
				nx, ny, nz = sp, cp*ct, cp*st
			case 'z':
				lx, ly, lz = rr*ct, rr*st, minorR*sp
				nx, ny, nz = cp*ct, cp*st, sp
			default: // 'y'
				lx, ly, lz = rr*ct, minorR*sp, rr*st
				nx, ny, nz = cp*ct, sp, cp*st
			}
			n, _ := mttmNormalize([3]float64{nx, ny, nz})
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + lx), Y: float32(cy + ly), Z: float32(cz + lz)})
			sub.normals = append(sub.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			sub.indices = append(sub.indices, i0, i2, i3, i0, i3, i1)
		}
	}
}

// mttmAddBeakWedge builds a tapered protruding beak/snout facing +Z.
func mttmAddBeakWedge(sub *mttmSubmesh, cx, yBot, yTop, zBack, zTip, halfWBase, halfWTip, tipDrop float64) {
	bL := [3]float64{cx - halfWBase, yBot, zBack}
	bR := [3]float64{cx + halfWBase, yBot, zBack}
	tL := [3]float64{cx - halfWBase, yTop, zBack}
	tR := [3]float64{cx + halfWBase, yTop, zBack}

	yTipBot := yBot - tipDrop
	yTipTop := yTop - tipDrop*0.85
	if yTipTop <= yTipBot+0.005 {
		yTipTop = yTipBot + 0.005
	}
	fBL := [3]float64{cx - halfWTip, yTipBot, zTip}
	fBR := [3]float64{cx + halfWTip, yTipBot, zTip}
	fTL := [3]float64{cx - halfWTip, yTipTop, zTip}
	fTR := [3]float64{cx + halfWTip, yTipTop, zTip}

	mttmAddQuad(sub, fBL, fBR, fTR, fTL, 1, 1) // tip front
	mttmAddQuad(sub, bR, bL, tL, tR, 1, 1)     // back
	mttmAddQuad(sub, tL, fTL, fTR, tR, 1, 1)   // top ridge
	mttmAddQuad(sub, bL, bR, fBR, fBL, 1, 1)   // underside
	mttmAddQuad(sub, bR, tR, fTR, fBR, 1, 1)   // +X side
	mttmAddQuad(sub, fBL, bL, tL, fTL, 1, 1)   // -X side
}

// --- Style 1: Pacific Northwest Carved Cedar Totem Pole ---

func mttmBuildCedar(mats *mttmMaterials, rng *mttmRNG, tiers int, wings bool) {
	// Stone mound cairn base (y = 0 .. 0.42).
	mttmAddCylY(mats.stone, 0, 0, 0.0, 0.24, 0.62, 0.46, 14)
	mttmAddCylY(mats.darkwood, 0, 0, 0.20, 0.36, 0.38, 0.35, 16)
	boulderCount := 11
	for i := 0; i < boulderCount; i++ {
		ang := float64(i)/float64(boulderCount)*2*math.Pi + rng.rangeF(-0.18, 0.18)
		dist := rng.rangeF(0.38, 0.56)
		rx := rng.rangeF(0.11, 0.18)
		ry := rng.rangeF(0.08, 0.14)
		rz := rng.rangeF(0.10, 0.16)
		bx, bz := dist*math.Cos(ang), dist*math.Sin(ang)
		mttmAddSphere(mats.stone, bx, ry*0.75, bz, rx, ry, rz, 6, 8)
		if i%2 == 0 {
			mttmAddSphere(mats.moss, bx*0.88, ry*1.25, bz*0.88, rx*0.68, ry*0.42, rz*0.62, 5, 7)
		}
	}

	// Main vertical carved cedar shaft from y=0.34 to crownY.
	shaftBase := 0.34
	crownY := 3.55
	tierH := (crownY - shaftBase) / float64(tiers)

	// Carved fluted trunk core per tier with painted divider collars.
	for t := 0; t < tiers; t++ {
		y0 := shaftBase + float64(t)*tierH
		y1 := y0 + tierH
		frac0 := float64(t) / float64(tiers)
		frac1 := float64(t+1) / float64(tiers)
		r0 := 0.33 - 0.06*frac0
		r1 := 0.33 - 0.06*frac1

		// Recessed darkwood divider groove and painted rim band.
		mttmAddCylY(mats.darkwood, 0, 0, y0, y0+0.045, r0*0.93, r0*0.95, 18)
		if t%2 == 0 {
			mttmAddTorusAxis(mats.crimson, 0, y0+0.045, 0, r0*0.97, 0.022, 'y', 20, 6)
		} else {
			mttmAddTorusAxis(mats.turquoise, 0, y0+0.045, 0, r0*0.97, 0.022, 'y', 20, 6)
		}

		// Main cedar trunk drum for this guardian tier.
		mttmAddFlutedDrumY(mats.cedar, 0, 0, y0+0.045, y1, r0, r1, 0.009, 12, 24)

		// Stylized animal guardian mask: Bear (0), Wolf (1), Raven (2), cycling.
		rMid := 0.5 * (r0 + r1)
		switch t % 3 {
		case 0:
			mttmCedarMaskBear(mats, rng, y0+0.05, y1-0.02, rMid)
		case 1:
			mttmCedarMaskWolf(mats, rng, y0+0.05, y1-0.02, rMid)
		default:
			mttmCedarMaskRaven(mats, rng, y0+0.05, y1-0.02, rMid)
		}
	}

	// Crown section: Thunderbird head + optional sweeping outstretched carved wings.
	rTop := 0.27
	mttmAddCylY(mats.darkwood, 0, 0, crownY, crownY+0.05, rTop*0.94, rTop*0.96, 18)
	mttmAddTorusAxis(mats.turquoise, 0, crownY+0.05, 0, rTop*0.98, 0.024, 'y', 20, 6)

	if wings {
		mttmCedarThunderbirdCrown(mats, rng, crownY+0.05, rTop)
	} else {
		// Carved finial cap without outstretched wings.
		mttmAddCylY(mats.cedar, 0, 0, crownY+0.05, crownY+0.44, rTop, rTop*0.72, 18)
		mttmAddTorusAxis(mats.crimson, 0, crownY+0.26, 0, rTop*0.86, 0.024, 'y', 18, 6)
		mttmAddSphere(mats.cedar, 0, crownY+0.48, 0, rTop*0.70, 0.16, rTop*0.70, 8, 14)
	}
}

func mttmCedarMaskBear(mats *mttmMaterials, rng *mttmRNG, y0, y1, r float64) {
	h := y1 - y0
	yMid := y0 + h*0.50
	zFace := r * 0.92

	// Broad sculpted bear muzzle & cheek blocks.
	mttmAddBox(mats.cedar, -r*0.62, y0+h*0.18, zFace-0.06, r*0.62, y0+h*0.48, zFace+0.13)
	mttmAddSphere(mats.charcoal, 0, y0+h*0.44, zFace+0.13, r*0.24, h*0.07, 0.065, 6, 10) // nose tip

	// Open grinning mouth cavity with crimson tongue and bone teeth.
	mttmAddBox(mats.darkwood, -r*0.46, y0+h*0.22, zFace+0.05, r*0.46, y0+h*0.35, zFace+0.145)
	mttmAddBox(mats.crimson, -r*0.22, y0+h*0.19, zFace+0.10, r*0.22, y0+h*0.28, zFace+0.165) // tongue
	for i := -2; i <= 2; i++ {
		tx := float64(i) * r * 0.16
		mttmAddBox(mats.bone, tx-0.018, y0+h*0.30, zFace+0.125, tx+0.018, y0+h*0.345, zFace+0.155)
	}

	// Turquoise ovoid eye plaques, charcoal brows & pupils.
	eyeY := y0 + h*0.64
	browTilt := rng.rangeF(0.10, 0.18)
	for _, side := range []float64{-1, 1} {
		ex := side * r * 0.42
		mttmAddSphere(mats.turquoise, ex, eyeY, zFace+0.04, r*0.24, h*0.095, 0.055, 6, 10)
		mttmAddSphere(mats.bone, ex, eyeY, zFace+0.075, r*0.14, h*0.055, 0.04, 5, 8)
		mttmAddSphere(mats.charcoal, ex, eyeY, zFace+0.10, r*0.075, h*0.045, 0.03, 5, 8)
		mttmAddRotBox(mats.charcoal, ex, eyeY+h*0.12, zFace+0.06, r*0.44, h*0.065, 0.075, 0, -side*0.25, -side*browTilt)
		// Rounded bear ears at top corners.
		mttmAddSphere(mats.cedar, side*r*0.72, y0+h*0.86, r*0.28, r*0.22, h*0.11, 0.08, 6, 10)
		mttmAddSphere(mats.crimson, side*r*0.72, y0+h*0.86, r*0.34, r*0.12, h*0.06, 0.04, 5, 8)
		// Folded bear paws on lower chest.
		mttmAddRotBox(mats.cedar, side*r*0.46, y0+h*0.09, zFace+0.03, r*0.40, h*0.12, 0.10, 0, -side*0.35, side*0.12)
		mttmAddBox(mats.charcoal, side*r*0.34-0.025, y0+h*0.05, zFace+0.06, side*r*0.34+0.025, y0+h*0.13, zFace+0.095)
	}
	// Crimson formline forehead stripe.
	mttmAddBox(mats.crimson, -r*0.16, yMid+h*0.24, zFace+0.02, r*0.16, y1-h*0.06, zFace+0.08)
}

func mttmCedarMaskWolf(mats *mttmMaterials, rng *mttmRNG, y0, y1, r float64) {
	h := y1 - y0
	zFace := r * 0.90

	// Elongated angular wolf snout projecting forward.
	mttmAddBeakWedge(mats.cedar, 0, y0+h*0.24, y0+h*0.48, zFace-0.04, zFace+0.26, r*0.48, r*0.20, 0.02)
	mttmAddSphere(mats.charcoal, 0, y0+h*0.42, zFace+0.26, r*0.16, h*0.055, 0.05, 6, 8)
	// Snarling crimson gumline and sharp bone fangs.
	mttmAddBox(mats.crimson, -r*0.38, y0+h*0.22, zFace+0.02, r*0.38, y0+h*0.30, zFace+0.19)
	for _, side := range []float64{-1, 1} {
		fx := side * r * 0.24
		mttmAddRod(mats.bone, [3]float64{fx, y0 + h*0.30, zFace + 0.17}, [3]float64{fx, y0 + h*0.18, zFace + 0.19}, 0.024, 0.005, 6)
		mttmAddRod(mats.bone, [3]float64{fx * 0.55, y0 + h*0.29, zFace + 0.21}, [3]float64{fx * 0.55, y0 + h*0.21, zFace + 0.22}, 0.018, 0.004, 6)
	}

	// Slanted wolf eyes, turquoise cheek formlines & pointed swept ears.
	eyeY := y0 + h*0.62
	earLean := rng.rangeF(0.18, 0.30)
	for _, side := range []float64{-1, 1} {
		ex := side * r * 0.44
		mttmAddRotBox(mats.turquoise, ex, eyeY, zFace+0.03, r*0.42, h*0.13, 0.07, 0, -side*0.32, side*0.20)
		mttmAddSphere(mats.bone, ex, eyeY, zFace+0.065, r*0.14, h*0.05, 0.04, 5, 8)
		mttmAddSphere(mats.charcoal, ex, eyeY, zFace+0.09, r*0.07, h*0.04, 0.03, 5, 8)
		mttmAddRotBox(mats.charcoal, ex, eyeY+h*0.11, zFace+0.05, r*0.46, h*0.06, 0.07, 0, -side*0.28, side*0.24)
		// Pointed wolf ears sweeping up and outward.
		mttmAddRod(mats.cedar, [3]float64{side * r * 0.56, y0 + h*0.76, r * 0.25}, [3]float64{side * r * 0.94, y1 + h*0.06, r * 0.08}, r*0.18, 0.025, 8)
		mttmAddRod(mats.crimson, [3]float64{side * r * 0.58, y0 + h*0.78, r * 0.33}, [3]float64{side * r * 0.86, y1 - h*0.02, r * 0.18}, r*0.08, 0.012, 6)
		// Carved cheek flank fins.
		mttmAddRotBox(mats.crimson, side*r*0.86, y0+h*0.44, r*0.12, 0.07, h*0.28, 0.14, 0, -side*earLean, 0)
	}
}

func mttmCedarMaskRaven(mats *mttmMaterials, rng *mttmRNG, y0, y1, r float64) {
	h := y1 - y0
	zFace := r * 0.90

	// Prominent curved raven beak projecting far forward.
	beakLen := rng.rangeF(0.36, 0.44)
	mttmAddBeakWedge(mats.charcoal, 0, y0+h*0.34, y0+h*0.56, zFace-0.05, zFace+beakLen, r*0.36, 0.045, 0.08)
	mttmAddBeakWedge(mats.cedar, 0, y0+h*0.48, y0+h*0.58, zFace-0.02, zFace+beakLen*0.82, r*0.24, 0.035, 0.06)
	mttmAddBeakWedge(mats.darkwood, 0, y0+h*0.24, y0+h*0.34, zFace-0.03, zFace+beakLen*0.75, r*0.30, 0.04, 0.02)

	// Bold crimson forehead crest and turquoise cheek ovoids.
	mttmAddBox(mats.crimson, -r*0.54, y0+h*0.76, zFace-0.04, r*0.54, y0+h*0.92, zFace+0.09)
	eyeY := y0 + h*0.64
	for _, side := range []float64{-1, 1} {
		ex := side * r * 0.46
		mttmAddSphere(mats.turquoise, ex, eyeY, zFace+0.03, r*0.25, h*0.10, 0.055, 6, 10)
		mttmAddSphere(mats.bone, ex, eyeY, zFace+0.065, r*0.15, h*0.06, 0.04, 5, 8)
		mttmAddSphere(mats.charcoal, ex, eyeY, zFace+0.09, r*0.075, h*0.045, 0.03, 5, 8)
		// Tucked raven wing reliefs flanking the trunk.
		mttmAddRotBox(mats.cedar, side*(r+0.06), y0+h*0.38, 0.0, 0.11, h*0.56, r*0.76, 0, side*0.12, -side*0.08)
		mttmAddRotBox(mats.turquoise, side*(r+0.11), y0+h*0.44, 0.04, 0.04, h*0.24, r*0.36, 0, side*0.12, -side*0.08)
		mttmAddRotBox(mats.charcoal, side*(r+0.10), y0+h*0.18, -0.02, 0.05, h*0.18, r*0.54, 0, side*0.12, -side*0.08)
	}
}

func mttmCedarThunderbirdCrown(mats *mttmMaterials, rng *mttmRNG, yBase, r float64) {
	// Thunderbird torso & head block atop the pole.
	mttmAddCylY(mats.cedar, 0, 0, yBase, yBase+0.54, r, r*0.86, 18)
	mttmAddSphere(mats.cedar, 0, yBase+0.54, 0, r*0.88, 0.18, r*0.86, 8, 14)

	// Hooked thunderbird beak facing +Z.
	mttmAddBeakWedge(mats.charcoal, 0, yBase+0.28, yBase+0.48, r*0.75, r*0.75+0.34, r*0.34, 0.04, 0.10)
	mttmAddRod(mats.charcoal, [3]float64{0, yBase + 0.34, r*0.75 + 0.32}, [3]float64{0, yBase + 0.18, r*0.75 + 0.36}, 0.045, 0.012, 8)

	// Eyes & horned thunderbird ear tufts.
	for _, side := range []float64{-1, 1} {
		ex := side * r * 0.42
		mttmAddSphere(mats.turquoise, ex, yBase+0.46, r*0.78, 0.075, 0.055, 0.045, 6, 8)
		mttmAddSphere(mats.charcoal, ex, yBase+0.46, r*0.815, 0.038, 0.032, 0.025, 5, 8)
		// Sweeping curved horn-tufts.
		mttmAddRod(mats.crimson, [3]float64{side * r * 0.46, yBase + 0.60, 0.02}, [3]float64{side * r * 0.92, yBase + 0.82, -0.06}, 0.065, 0.022, 8)
		mttmAddRod(mats.cedar, [3]float64{side * r * 0.50, yBase + 0.56, 0.06}, [3]float64{side * r * 0.84, yBase + 0.74, 0.02}, 0.045, 0.016, 8)
	}

	// Sweeping outstretched carved thunderbird wings (-X and +X).
	wingSpan := rng.rangeF(1.22, 1.38)
	wingLift := rng.rangeF(0.16, 0.24)
	for _, side := range []float64{-1, 1} {
		// Main carved cedar wing beam + crimson wingbar + turquoise shoulder ovoid.
		pStart := [3]float64{side * r * 0.78, yBase + 0.30, -0.02}
		pMid := [3]float64{side * (r + wingSpan*0.48), yBase + 0.36 + wingLift*0.45, -0.06}
		pTip := [3]float64{side * (r + wingSpan), yBase + 0.34 + wingLift, -0.14}
		mttmAddRod(mats.cedar, pStart, pMid, 0.095, 0.075, 10)
		mttmAddRod(mats.cedar, pMid, pTip, 0.075, 0.036, 10)

		mttmAddRotBox(mats.turquoise, side*(r+0.24), yBase+0.28, 0.02, 0.28, 0.20, 0.11, 0, -side*0.08, side*0.14)
		mttmAddRotBox(mats.crimson, side*(r+wingSpan*0.42), yBase+0.30+wingLift*0.35, 0.01, wingSpan*0.56, 0.09, 0.095, 0, -side*0.10, side*0.12)

		// 7 fanned carved primary & secondary feather blades per wing.
		feathers := 7
		for f := 0; f < feathers; f++ {
			frac := float64(f) / float64(feathers-1)
			fx := side * (r + 0.16 + frac*(wingSpan-0.14))
			fy := yBase + 0.16 + frac*wingLift - 0.10*(1.0-frac)
			fz := -0.02 - frac*0.10
			fLen := 0.36 + 0.22*math.Sin(frac*math.Pi*0.85+0.25)
			fTilt := side * (0.18 + 0.42*frac)

			bladeMat := mats.cedar
			if f == feathers-1 || f == feathers-3 {
				bladeMat = mats.charcoal
			}
			mttmAddRotBox(bladeMat, fx, fy-fLen*0.26, fz, 0.11, fLen, 0.055, 0.06, -side*0.10, fTilt)
			// Contrasting painted feather tip accent.
			tipMat := mats.bone
			if f%2 == 0 {
				tipMat = mats.charcoal
			}
			mttmAddRotBox(tipMat, fx+side*math.Sin(math.Abs(fTilt))*fLen*0.28, fy-fLen*0.52, fz, 0.085, 0.12, 0.06, 0.06, -side*0.10, fTilt)
		}
	}
}

// --- Style 2: RPG Shamanic Elemental Totem ---

func mttmBuildShaman(mats *mttmMaterials, rng *mttmRNG, tiers int, wings bool) {
	// Ring of standing ritual ward stones around base (y = 0 .. 0.42).
	mttmAddCylY(mats.darkwood, 0, 0, 0.0, 0.34, 0.34, 0.28, 8)
	stoneCount := 9
	for i := 0; i < stoneCount; i++ {
		ang := float64(i)/float64(stoneCount)*2*math.Pi + rng.rangeF(-0.15, 0.15)
		dist := rng.rangeF(0.42, 0.56)
		sx, sz := dist*math.Cos(ang), dist*math.Sin(ang)
		sh := rng.rangeF(0.22, 0.42)
		sr := rng.rangeF(0.08, 0.13)
		mttmAddRotBox(mats.stone, sx, sh*0.48, sz, sr*1.7, sh, sr*1.3, rng.rangeF(-0.14, 0.14), ang, rng.rangeF(-0.14, 0.14))
		if i%3 == 0 {
			mttmAddSphere(mats.moss, sx*0.92, sh*0.82, sz*0.92, sr*0.8, 0.06, sr*0.7, 5, 7)
		}
		if i%3 == 1 {
			// Glowing rune pebble inside the stone circle.
			mttmAddOctaCrystal(mats.glow, sx*0.76, 0.08, sz*0.76, 0.045, 0.085, 0.045)
		}
	}

	// Hewn octagonal timber shaft with carved face tiers and rope lashings.
	shaftBase := 0.30
	cradleY := 3.25
	tierH := (cradleY - shaftBase) / float64(tiers)

	for t := 0; t < tiers; t++ {
		y0 := shaftBase + float64(t)*tierH
		y1 := y0 + tierH
		r0 := 0.29 - 0.04*float64(t)/float64(tiers)
		r1 := 0.29 - 0.04*float64(t+1)/float64(tiers)

		// Rough-hewn octagonal timber body.
		mttmAddCylY(mats.darkwood, 0, 0, y0, y1, r0, r1, 8)
		// Lighter chipped cedar face slab on front (+Z).
		mttmAddBox(mats.cedar, -r0*0.72, y0+0.08, r0*0.48, r0*0.72, y1-0.08, r0*0.98)

		// Heavy multi-coil hemp rope lashing at tier boundary.
		for c := 0; c < 3; c++ {
			ry := y0 + 0.025 + float64(c)*0.036
			mttmAddTorusAxis(mats.rope, 0, ry, 0, r0*1.02, 0.022, 'y', 18, 6)
		}

		// Tribal shamanic face carving on this tier.
		mttmShamanFaceTier(mats, rng, y0+0.11, y1-0.06, 0.5*(r0+r1), t)
	}

	// Cross-arm fetish bar with hanging leather cords & painted feathers.
	barY := shaftBase + tierH*float64(tiers-1) + tierH*0.55
	barHalf := rng.rangeF(0.66, 0.78)
	mttmAddRod(mats.darkwood, [3]float64{-barHalf, barY, 0}, [3]float64{barHalf, barY, 0}, 0.055, 0.055, 8)
	// Diagonal X-lashing binding cross-bar to main shaft.
	mttmAddRod(mats.rope, [3]float64{-0.26, barY + 0.16, 0.24}, [3]float64{0.26, barY - 0.16, 0.24}, 0.024, 0.024, 6)
	mttmAddRod(mats.rope, [3]float64{0.26, barY + 0.16, 0.24}, [3]float64{-0.26, barY - 0.16, 0.24}, 0.024, 0.024, 6)

	// Lashed crossed bone fetishes on sides & hanging feathers from cross-arm.
	for _, side := range []float64{-1, 1} {
		// Crossed rib/femur bones lashed to lower shaft.
		boneY := shaftBase + tierH*0.60
		mttmAddRod(mats.bone, [3]float64{side * 0.28, boneY - 0.18, -0.14}, [3]float64{side * 0.34, boneY + 0.20, 0.16}, 0.026, 0.022, 7)
		mttmAddRod(mats.bone, [3]float64{side * 0.28, boneY + 0.18, -0.14}, [3]float64{side * 0.34, boneY - 0.20, 0.16}, 0.026, 0.022, 7)
		mttmAddSphere(mats.bone, side*0.31, boneY+0.21, 0.17, 0.036, 0.032, 0.032, 5, 6)
		mttmAddSphere(mats.bone, side*0.31, boneY-0.21, 0.17, 0.036, 0.032, 0.032, 5, 6)

		// Hanging leather cords, bone beads, and feathers along the cross-arm.
		for k := 0; k < 2; k++ {
			hx := side * (0.44 + float64(k)*0.22)
			cordLen := rng.rangeF(0.32, 0.48)
			sway := rng.rangeF(-0.04, 0.04)
			mttmAddRod(mats.rope, [3]float64{hx, barY, 0}, [3]float64{hx + sway, barY - cordLen, 0.02}, 0.012, 0.010, 6)
			mttmAddSphere(mats.bone, hx+sway*0.5, barY-cordLen*0.48, 0.01, 0.028, 0.034, 0.028, 5, 6)
			fMat := mats.crimson
			if k == 1 {
				fMat = mats.turquoise
			}
			mttmAddRotBox(fMat, hx+sway, barY-cordLen-0.13, 0.02, 0.075, 0.26, 0.022, 0.08, side*0.25, sway*2.0)
			mttmAddRotBox(mats.bone, hx+sway, barY-cordLen-0.24, 0.02, 0.055, 0.08, 0.024, 0.08, side*0.25, sway*2.0)
		}
	}

	// Elemental spirit crystal cradle atop the pole (y = 3.25 .. 4.10).
	mttmAddCylY(mats.darkwood, 0, 0, cradleY, cradleY+0.14, 0.28, 0.34, 8)
	mttmAddTorusAxis(mats.rope, 0, cradleY+0.06, 0, 0.33, 0.028, 'y', 18, 6)

	// Four curved bone/wood cradle prongs cupping the levitating crystal.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{0.24 * ca, cradleY + 0.12, 0.24 * sa}
		p1 := [3]float64{0.34 * ca, cradleY + 0.44, 0.34 * sa}
		p2 := [3]float64{0.18 * ca, cradleY + 0.72, 0.18 * sa}
		mttmAddRod(mats.bone, p0, p1, 0.038, 0.028, 8)
		mttmAddRod(mats.bone, p1, p2, 0.028, 0.014, 8)
	}

	// Levitating central elemental spirit crystal core + orbiting shards.
	crystalY := cradleY + 0.48
	mttmAddOctaCrystal(mats.glow, 0, crystalY, 0, 0.16, 0.34, 0.16)
	for i := 0; i < 3; i++ {
		ang := float64(i)/3.0*2*math.Pi + rng.rangeF(0, 0.6)
		mttmAddOctaCrystal(mats.glow, 0.24*math.Cos(ang), crystalY+rng.rangeF(-0.10, 0.12), 0.24*math.Sin(ang), 0.045, 0.10, 0.045)
	}

	// Massive sweeping tribal bull horns & war plumes when -wings=true.
	if wings {
		for _, side := range []float64{-1, 1} {
			h0 := [3]float64{side * 0.24, cradleY + 0.16, 0.0}
			h1 := [3]float64{side * 0.64, cradleY + 0.28, 0.06}
			h2 := [3]float64{side * 0.94, cradleY + 0.58, 0.12}
			h3 := [3]float64{side * 0.86, cradleY + 0.92, 0.08}
			mttmAddRod(mats.bone, h0, h1, 0.072, 0.056, 10)
			mttmAddRod(mats.bone, h1, h2, 0.056, 0.038, 10)
			mttmAddRod(mats.bone, h2, h3, 0.038, 0.010, 10)
			// Rope wrap at horn root + crimson war-plume.
			mttmAddTorusAxis(mats.rope, side*0.32, cradleY+0.19, 0.02, 0.072, 0.018, 'x', 14, 6)
			mttmAddRotBox(mats.crimson, side*0.58, cradleY+0.12, 0.04, 0.08, 0.26, 0.028, 0.06, 0, side*0.20)
		}
	}
}

func mttmShamanFaceTier(mats *mttmMaterials, rng *mttmRNG, y0, y1, r float64, tierIdx int) {
	h := y1 - y0
	zFace := r * 0.98

	// Heavy angular overhanging brow ridge.
	mttmAddBox(mats.darkwood, -r*0.76, y0+h*0.68, zFace-0.06, r*0.76, y0+h*0.84, zFace+0.14)
	// Chiseled triangular nose ridge.
	mttmAddBeakWedge(mats.cedar, 0, y0+h*0.36, y0+h*0.70, zFace-0.04, zFace+0.16, r*0.22, 0.04, 0.0)

	// Glowing elemental eye sockets under the brow.
	eyeY := y0 + h*0.58
	for _, side := range []float64{-1, 1} {
		ex := side * r * 0.36
		mttmAddBox(mats.charcoal, ex-0.075, eyeY-0.045, zFace-0.01, ex+0.075, eyeY+0.045, zFace+0.04)
		mttmAddSphere(mats.glow, ex, eyeY, zFace+0.045, 0.048, 0.032, 0.028, 6, 8)
		// War-paint stripes on cheeks.
		paintMat := mats.crimson
		if tierIdx%2 == 1 {
			paintMat = mats.turquoise
		}
		mttmAddRotBox(paintMat, side*r*0.52, y0+h*0.38, zFace+0.02, r*0.32, 0.042, 0.035, 0, -side*0.25, -side*0.22)
		mttmAddRotBox(paintMat, side*r*0.50, y0+h*0.28, zFace+0.02, r*0.28, 0.036, 0.035, 0, -side*0.25, -side*0.22)
	}

	// Fierce snarling jaw with curved upward bone tusks.
	mttmAddBox(mats.charcoal, -r*0.44, y0+h*0.10, zFace-0.02, r*0.44, y0+h*0.26, zFace+0.07)
	tuskSplay := rng.rangeF(0.03, 0.07)
	for _, side := range []float64{-1, 1} {
		tx := side * r * 0.34
		mttmAddRod(mats.bone, [3]float64{tx, y0 + h*0.12, zFace + 0.06}, [3]float64{tx + side*tuskSplay, y0 + h*0.34, zFace + 0.16}, 0.028, 0.008, 7)
	}
}

// --- Style 3: Ancient Jungle/Temple Carved Mossy Basalt Spirit Totem Pillar ---

func mttmBuildStone(mats *mttmMaterials, rng *mttmRNG, tiers int, wings bool) {
	// Two-tier stepped temple plinth with moss overgrowth (y = 0 .. 0.54).
	mttmAddBox(mats.stone, -0.56, 0.0, -0.56, 0.56, 0.28, 0.56)
	mttmAddBox(mats.stone, -0.44, 0.28, -0.44, 0.44, 0.52, 0.44)
	// Recessed dark frieze strip on lower plinth.
	mttmAddBox(mats.charcoal, -0.57, 0.10, -0.57, 0.57, 0.16, 0.57)
	// Creeping jungle moss pads on plinth corners & ledges.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mttmAddSphere(mats.moss, sx*0.44, 0.28, sz*0.44, rng.rangeF(0.11, 0.17), 0.055, rng.rangeF(0.11, 0.17), 5, 8)
			mttmAddSphere(mats.moss, sx*0.34, 0.52, sz*0.34, rng.rangeF(0.08, 0.13), 0.045, rng.rangeF(0.08, 0.13), 5, 8)
		}
	}

	// Stacked monolithic carved basalt mask tiers (y = 0.52 .. 3.50).
	shaftBase := 0.52
	crownY := 3.50
	tierH := (crownY - shaftBase) / float64(tiers)

	for t := 0; t < tiers; t++ {
		y0 := shaftBase + float64(t)*tierH
		y1 := y0 + tierH
		frac := float64(t) / float64(tiers)
		halfW := 0.36 - 0.05*frac
		halfD := 0.34 - 0.04*frac

		// Recessed dark shadow mortar joint + stone cornice ledge.
		mttmAddBox(mats.charcoal, -halfW*0.92, y0, -halfD*0.92, halfW*0.92, y0+0.05, halfD*0.92)
		mttmAddBox(mats.stone, -halfW*1.04, y0+0.05, -halfD*1.04, halfW*1.04, y0+0.11, halfD*1.04)

		// Main chiseled basalt block for this tier.
		mttmAddBox(mats.stone, -halfW, y0+0.11, -halfD, halfW, y1, halfD)

		// Corner stone pilasters and moss patches on cornice ledges.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mttmAddBox(mats.stone, sx*halfW-0.045, y0+0.11, sz*halfD-0.045, sx*halfW+0.045, y1, sz*halfD+0.045)
			}
			if (t+int(sx+2))%2 == 0 {
				mttmAddSphere(mats.moss, sx*halfW*0.72, y0+0.12, halfD*0.88, 0.10, 0.042, 0.075, 5, 7)
			}
		}

		// Geometric step-fret relief on back (-Z) so the pillar is detailed 360 degrees.
		mttmAddBox(mats.charcoal, -halfW*0.62, y0+0.22, -halfD-0.025, halfW*0.62, y1-0.12, -halfD)
		mttmAddBox(mats.gold, -halfW*0.36, y0+0.32, -halfD-0.04, halfW*0.36, y1-0.22, -halfD-0.01)

		// Alternating Jaguar Deity and Geometric Tiki stone mask on front (+Z).
		mttmStoneMaskTier(mats, rng, y0+0.12, y1-0.02, halfW, halfD, t%2 == 0)
	}

	// Crowning temple cornice & ceremonial headdress or pyramid capstone.
	mttmAddBox(mats.stone, -0.36, crownY, -0.34, 0.36, crownY+0.12, 0.34)
	mttmAddBox(mats.gold, -0.32, crownY+0.12, -0.30, 0.32, crownY+0.17, 0.30)

	if wings {
		mttmStoneTempleCrown(mats, rng, crownY+0.17)
	} else {
		// Stepped pyramid capstone with jade finial.
		mttmAddBox(mats.stone, -0.26, crownY+0.17, -0.24, 0.26, crownY+0.38, 0.24)
		mttmAddBox(mats.stone, -0.16, crownY+0.38, -0.15, 0.16, crownY+0.54, 0.15)
		mttmAddOctaCrystal(mats.glow, 0, crownY+0.66, 0, 0.08, 0.14, 0.08)
	}
}

func mttmStoneMaskTier(mats *mttmMaterials, rng *mttmRNG, y0, y1, halfW, halfD float64, isJaguar bool) {
	h := y1 - y0
	zFace := halfD

	// Stepped geometric brow block.
	mttmAddBox(mats.stone, -halfW*0.86, y0+h*0.70, zFace-0.02, halfW*0.86, y0+h*0.92, zFace+0.12)
	mttmAddBox(mats.gold, -halfW*0.64, y0+h*0.84, zFace+0.08, halfW*0.64, y0+h*0.90, zFace+0.14)

	// Stepped monolithic nose bridge + gold nose-bar.
	noseW := halfW * 0.24
	if !isJaguar {
		noseW = halfW * 0.30
	}
	mttmAddBox(mats.stone, -noseW, y0+h*0.36, zFace, noseW, y0+h*0.72, zFace+0.14)
	mttmAddCylY(mats.gold, 0, zFace+0.14, y0+h*0.38, y0+h*0.43, 0.032, 0.032, 10)
	mttmAddBox(mats.gold, -noseW*1.35, y0+h*0.38, zFace+0.12, noseW*1.35, y0+h*0.43, zFace+0.16)

	// Glowing jade eyes framed in burnished gold bezels.
	eyeY := y0 + h*0.58
	for _, side := range []float64{-1, 1} {
		ex := side * halfW * 0.48
		mttmAddBox(mats.charcoal, ex-0.09, eyeY-0.06, zFace-0.01, ex+0.09, eyeY+0.06, zFace+0.05)
		mttmAddTorusAxis(mats.gold, ex, eyeY, zFace+0.055, 0.068, 0.018, 'z', 14, 6)
		mttmAddSphere(mats.glow, ex, eyeY, zFace+0.055, 0.052, 0.042, 0.032, 6, 8)

		// Large Mesoamerican gold ear spools with turquoise/jade studs on pillar flanks.
		earY := y0 + h*0.48
		earX := side * (halfW + 0.055)
		mttmAddTorusAxis(mats.gold, earX, earY, 0.04, 0.095, 0.032, 'x', 16, 6)
		mttmAddSphere(mats.turquoise, earX+side*0.02, earY, 0.04, 0.036, 0.058, 0.058, 6, 8)
		mttmAddSphere(mats.glow, earX+side*0.045, earY, 0.04, 0.020, 0.028, 0.028, 5, 6)
	}

	// Blocky snarling temple mouth with carved fangs.
	mttmAddBox(mats.charcoal, -halfW*0.62, y0+h*0.08, zFace-0.01, halfW*0.62, y0+h*0.28, zFace+0.08)
	mttmAddBox(mats.stone, -halfW*0.68, y0+h*0.04, zFace, halfW*0.68, y0+h*0.10, zFace+0.11)
	if isJaguar {
		// Prominent jaguar canine fangs + ceremonial gold chin ornament.
		for _, side := range []float64{-1, 1} {
			fx := side * halfW * 0.36
			mttmAddRod(mats.bone, [3]float64{fx, y0 + h*0.27, zFace + 0.07}, [3]float64{fx, y0 + h*0.11, zFace + 0.11}, 0.028, 0.008, 6)
			mttmAddBox(mats.bone, fx*0.45-0.02, y0+h*0.21, zFace+0.06, fx*0.45+0.02, y0+h*0.27, zFace+0.09)
		}
		mttmAddBox(mats.gold, -halfW*0.24, y0+h*0.02, zFace+0.08, halfW*0.24, y0+h*0.08, zFace+0.13)
	} else {
		// Geometric tiki teeth grid.
		teeth := 5
		for i := 0; i < teeth; i++ {
			frac := float64(i)/float64(teeth-1) - 0.5
			tx := frac * halfW * 0.92
			mttmAddBox(mats.bone, tx-0.022, y0+h*0.12, zFace+0.05, tx+0.022, y0+h*0.25, zFace+0.095)
		}
	}

	// Subtle moss tuft on upper brow ledge for jungle weathering.
	if rng.float64() > 0.35 {
		mx := rng.rangeF(-halfW*0.45, halfW*0.45)
		mttmAddSphere(mats.moss, mx, y0+h*0.93, zFace+0.06, 0.085, 0.036, 0.065, 5, 7)
	}
}

func mttmStoneTempleCrown(mats *mttmMaterials, rng *mttmRNG, yBase float64) {
	// Central stepped sun-serpent tablet with glowing jade spirit gem.
	mttmAddBox(mats.stone, -0.24, yBase, -0.14, 0.24, yBase+0.46, 0.14)
	mttmAddBox(mats.gold, -0.18, yBase+0.08, -0.16, 0.18, yBase+0.38, 0.16)
	mttmAddOctaCrystal(mats.glow, 0, yBase+0.24, 0.17, 0.085, 0.13, 0.065)
	mttmAddOctaCrystal(mats.glow, 0, yBase+0.24, -0.17, 0.075, 0.11, 0.055)

	// Radiating stepped stone, gold, and turquoise ceremonial headdress plumes.
	rays := 7
	spread := rng.rangeF(1.05, 1.22)
	for i := 0; i < rays; i++ {
		frac := float64(i)/float64(rays-1)*2.0 - 1.0 // -1 .. +1
		ang := frac * spread
		dirX := math.Sin(ang)
		dirY := math.Cos(ang)
		rayLen := 0.54 - 0.10*math.Abs(frac)
		cx := dirX * (0.24 + rayLen*0.45)
		cy := yBase + 0.18 + dirY*(0.16+rayLen*0.45)

		mttmAddRotBox(mats.stone, cx, cy, 0, 0.11, rayLen, 0.09, 0, 0, -ang)
		mttmAddRotBox(mats.gold, cx, cy, 0.025, 0.065, rayLen*0.78, 0.065, 0, 0, -ang)
		tipX := dirX * (0.24 + rayLen*0.92)
		tipY := yBase + 0.18 + dirY*(0.16+rayLen*0.92)
		if i%2 == 0 {
			mttmAddSphere(mats.turquoise, tipX, tipY, 0.02, 0.048, 0.058, 0.045, 5, 7)
		} else {
			mttmAddSphere(mats.glow, tipX, tipY, 0.02, 0.036, 0.045, 0.036, 5, 7)
		}
	}
}
