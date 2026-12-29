package meshpo

import (
	"errors"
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mprtcDefaultStyle   = "doric"
	mprtcDefaultWidth   = 12.0
	mprtcDefaultDepth   = 5.6
	mprtcDefaultHeight  = 7.8
	mprtcDefaultColumns = 6
	mprtcDefaultSeed    = int64(1)

	mprtcMinColumns = 4
	mprtcMaxColumns = 8
)

var MeshporticoCommand = &clikit.Command{
	Name:    "meshportico",
	Summary: "Generate procedural classical temple and civic entrance portico facades (Doric, Corinthian, and ruined sandstone)",
	Define:  mprtcDefine,
}

type mprtcOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Columns int
	Seed    int64
}

type mprtcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Columns   int        `json:"columns"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprtcResult struct {
	clikit.Result
	mprtcReport
}

func mprtcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		columns int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprtcDefaultStyle, "portico `style`: doric, corinthian, or ruined")
	fs.Float64Var(&width, "width", mprtcDefaultWidth, "overall portico `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mprtcDefaultDepth, "overall portico `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mprtcDefaultHeight, "overall portico `height` along +Y in meters (> 0)")
	fs.IntVar(&columns, "columns", mprtcDefaultColumns, "front colonnade column `count` (4..8)")
	fs.Int64Var(&seed, "seed", mprtcDefaultSeed, "deterministic PRNG `seed` for weathering, ruin collapse, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh portico takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh portico needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mprtcValidStyle(style) {
			return clikit.Usagef("-style must be doric, corinthian, or ruined, got %q", style)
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
		if columns < mprtcMinColumns || columns > mprtcMaxColumns {
			return clikit.Usagef("-columns must be in [%d, %d], got %d", mprtcMinColumns, mprtcMaxColumns, columns)
		}

		opts := mprtcOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Columns: columns,
			Seed:    seed,
		}

		rep, err := mprtcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprtcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshportico"},
			mprtcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, columns=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Columns, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mprtcValidStyle(style string) bool {
	switch style {
	case "doric", "corinthian", "ruined":
		return true
	default:
		return false
	}
}

type mprtcMatSpec struct {
	name      string
	color     [3]float32
	roughness float32
	metallic  float32
}

type mprtcPalette struct {
	primaryStone mprtcMatSpec
	baseStone    mprtcMatSpec
	carvedStone  mprtcMatSpec
	roofTile     mprtcMatSpec
	metalAccent  mprtcMatSpec
	darkRecess   mprtcMatSpec
	detailAccent mprtcMatSpec
}

func mprtcResolvePalette(style string) mprtcPalette {
	switch style {
	case "corinthian":
		return mprtcPalette{
			primaryStone: mprtcMatSpec{name: "RomanTravertine", color: [3]float32{0.86, 0.79, 0.67}, roughness: 0.56, metallic: 0.02},
			baseStone:    mprtcMatSpec{name: "AshlarLimestone", color: [3]float32{0.74, 0.68, 0.58}, roughness: 0.64, metallic: 0.02},
			carvedStone:  mprtcMatSpec{name: "CarvedTravertine", color: [3]float32{0.90, 0.84, 0.72}, roughness: 0.46, metallic: 0.03},
			roofTile:     mprtcMatSpec{name: "RomanTegulae", color: [3]float32{0.58, 0.25, 0.18}, roughness: 0.68, metallic: 0.03},
			metalAccent:  mprtcMatSpec{name: "GildedBronze", color: [3]float32{0.84, 0.65, 0.22}, roughness: 0.25, metallic: 0.90},
			darkRecess:   mprtcMatSpec{name: "BronzeDoorRecess", color: [3]float32{0.26, 0.18, 0.14}, roughness: 0.48, metallic: 0.35},
			detailAccent: mprtcMatSpec{name: "ImperialPorphyry", color: [3]float32{0.44, 0.13, 0.16}, roughness: 0.34, metallic: 0.08},
		}
	case "ruined":
		return mprtcPalette{
			primaryStone: mprtcMatSpec{name: "WeatheredSandstone", color: [3]float32{0.72, 0.61, 0.46}, roughness: 0.86, metallic: 0.01},
			baseStone:    mprtcMatSpec{name: "FracturedSandstone", color: [3]float32{0.54, 0.45, 0.35}, roughness: 0.90, metallic: 0.01},
			carvedStone:  mprtcMatSpec{name: "ErodedCarving", color: [3]float32{0.64, 0.54, 0.42}, roughness: 0.88, metallic: 0.01},
			roofTile:     mprtcMatSpec{name: "BrokenClayTile", color: [3]float32{0.47, 0.31, 0.22}, roughness: 0.89, metallic: 0.01},
			metalAccent:  mprtcMatSpec{name: "VerdigrisBronze", color: [3]float32{0.29, 0.46, 0.39}, roughness: 0.56, metallic: 0.66},
			darkRecess:   mprtcMatSpec{name: "ShadowedRubble", color: [3]float32{0.20, 0.17, 0.14}, roughness: 0.93, metallic: 0.02},
			detailAccent: mprtcMatSpec{name: "SanctuaryMoss", color: [3]float32{0.24, 0.38, 0.18}, roughness: 0.92, metallic: 0.00},
		}
	default: // "doric"
		return mprtcPalette{
			primaryStone: mprtcMatSpec{name: "PentelicMarble", color: [3]float32{0.94, 0.92, 0.88}, roughness: 0.38, metallic: 0.02},
			baseStone:    mprtcMatSpec{name: "DressedMarble", color: [3]float32{0.83, 0.82, 0.79}, roughness: 0.50, metallic: 0.02},
			carvedStone:  mprtcMatSpec{name: "SculptedMarble", color: [3]float32{0.91, 0.88, 0.81}, roughness: 0.42, metallic: 0.02},
			roofTile:     mprtcMatSpec{name: "GreekTerracotta", color: [3]float32{0.66, 0.32, 0.22}, roughness: 0.72, metallic: 0.02},
			metalAccent:  mprtcMatSpec{name: "AgedGreekBronze", color: [3]float32{0.54, 0.41, 0.24}, roughness: 0.34, metallic: 0.85},
			darkRecess:   mprtcMatSpec{name: "CedarTempleDoor", color: [3]float32{0.24, 0.16, 0.12}, roughness: 0.62, metallic: 0.14},
			detailAccent: mprtcMatSpec{name: "BrazierEmbers", color: [3]float32{0.88, 0.36, 0.10}, roughness: 0.44, metallic: 0.05},
		}
	}
}

// mprtcRNG is a deterministic splitmix64 PRNG for cross-platform byte-identical geometry.
type mprtcRNG struct {
	state uint64
}

func mprtcNewRNG(seed int64) *mprtcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprtcRNG{state: s}
}

func (r *mprtcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprtcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mprtcRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func (r *mprtcRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type mprtcVec3 struct {
	x, y, z float64
}

func (v mprtcVec3) add(o mprtcVec3) mprtcVec3 { return mprtcVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mprtcVec3) sub(o mprtcVec3) mprtcVec3 { return mprtcVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mprtcVec3) mul(s float64) mprtcVec3   { return mprtcVec3{v.x * s, v.y * s, v.z * s} }
func (v mprtcVec3) dot(o mprtcVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mprtcVec3) cross(o mprtcVec3) mprtcVec3 {
	return mprtcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mprtcVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mprtcVec3) norm() mprtcVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mprtcVec3{0, 1, 0}
	}
	return mprtcVec3{v.x / l, v.y / l, v.z / l}
}

type mprtcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mprtcSubmesh) addVertex(p, n mprtcVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mprtcSubmesh) addTri(a, b, c mprtcVec3, uvScale float64) {
	ab := b.sub(a)
	ac := c.sub(a)
	n := ab.cross(ac)
	if n.len() <= 1e-10 {
		return
	}
	nn := n.norm()
	if uvScale <= 0 {
		uvScale = 1.0
	}
	uAxis := ab.norm()
	vAxis := nn.cross(uAxis).norm()
	i0 := s.addVertex(a, nn, 0, 0)
	i1 := s.addVertex(b, nn, ab.dot(uAxis)*uvScale, ab.dot(vAxis)*uvScale)
	i2 := s.addVertex(c, nn, ac.dot(uAxis)*uvScale, ac.dot(vAxis)*uvScale)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mprtcSubmesh) addQuad(a, b, c, d mprtcVec3, uvScale float64) {
	ab := b.sub(a)
	ad := d.sub(a)
	n := ab.cross(c.sub(a))
	if n.len() <= 1e-10 {
		n = c.sub(a).cross(ad)
	}
	if n.len() <= 1e-10 {
		return
	}
	nn := n.norm()
	if uvScale <= 0 {
		uvScale = 1.0
	}
	uAxis := ab.norm()
	vAxis := nn.cross(uAxis).norm()

	i0 := s.addVertex(a, nn, 0, 0)
	i1 := s.addVertex(b, nn, ab.dot(uAxis)*uvScale, ab.dot(vAxis)*uvScale)
	ac := c.sub(a)
	i2 := s.addVertex(c, nn, ac.dot(uAxis)*uvScale, ac.dot(vAxis)*uvScale)
	i3 := s.addVertex(d, nn, ad.dot(uAxis)*uvScale, ad.dot(vAxis)*uvScale)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mprtcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mprtcVec3{x0, y0, z1}, mprtcVec3{x1, y0, z1}, mprtcVec3{x1, y1, z1}, mprtcVec3{x0, y1, z1}, 0.5)
	// -Z back
	s.addQuad(mprtcVec3{x1, y0, z0}, mprtcVec3{x0, y0, z0}, mprtcVec3{x0, y1, z0}, mprtcVec3{x1, y1, z0}, 0.5)
	// +X right
	s.addQuad(mprtcVec3{x1, y0, z1}, mprtcVec3{x1, y0, z0}, mprtcVec3{x1, y1, z0}, mprtcVec3{x1, y1, z1}, 0.5)
	// -X left
	s.addQuad(mprtcVec3{x0, y0, z0}, mprtcVec3{x0, y0, z1}, mprtcVec3{x0, y1, z1}, mprtcVec3{x0, y1, z0}, 0.5)
	// +Y top
	s.addQuad(mprtcVec3{x0, y1, z1}, mprtcVec3{x1, y1, z1}, mprtcVec3{x1, y1, z0}, mprtcVec3{x0, y1, z0}, 0.5)
	// -Y bottom
	s.addQuad(mprtcVec3{x0, y0, z0}, mprtcVec3{x1, y0, z0}, mprtcVec3{x1, y0, z1}, mprtcVec3{x0, y0, z1}, 0.5)
}

// addOrientedBox adds a box centered at center with orthonormal axes ux, uy, uz and extents sx, sy, sz.
func (s *mprtcSubmesh) addOrientedBox(center, ux, uy, uz mprtcVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ex := ux.norm().mul(sx * 0.5)
	ey := uy.norm().mul(sy * 0.5)
	ez := uz.norm().mul(sz * 0.5)

	p := func(ax, ay, az float64) mprtcVec3 {
		return center.add(ex.mul(ax)).add(ey.mul(ay)).add(ez.mul(az))
	}

	p000 := p(-1, -1, -1)
	p100 := p(1, -1, -1)
	p110 := p(1, 1, -1)
	p010 := p(-1, 1, -1)
	p001 := p(-1, -1, 1)
	p101 := p(1, -1, 1)
	p111 := p(1, 1, 1)
	p011 := p(-1, 1, 1)

	s.addQuad(p001, p101, p111, p011, 0.5) // +uz
	s.addQuad(p100, p000, p010, p110, 0.5) // -uz
	s.addQuad(p101, p100, p110, p111, 0.5) // +ux
	s.addQuad(p000, p001, p011, p010, 0.5) // -ux
	s.addQuad(p011, p111, p110, p010, 0.5) // +uy
	s.addQuad(p000, p100, p101, p001, 0.5) // -uy
}

// addTriPrism extrudes a 2D triangle (p0, p1, p2 in XY, CCW when viewed from +Z) from z0 to z1.
func (s *mprtcSubmesh) addTriPrism(p0, p1, p2 [2]float64, z0, z1 float64) {
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	f0 := mprtcVec3{p0[0], p0[1], z1}
	f1 := mprtcVec3{p1[0], p1[1], z1}
	f2 := mprtcVec3{p2[0], p2[1], z1}
	b0 := mprtcVec3{p0[0], p0[1], z0}
	b1 := mprtcVec3{p1[0], p1[1], z0}
	b2 := mprtcVec3{p2[0], p2[1], z0}

	s.addTri(f0, f1, f2, 0.5)
	s.addTri(b0, b2, b1, 0.5)
	s.addQuad(b0, b1, f1, f0, 0.5)
	s.addQuad(b1, b2, f2, f1, 0.5)
	s.addQuad(b2, b0, f0, f2, 0.5)
}

type mprtcRing struct {
	y float64
	r float64
}

// addFlutedLathe builds a revolved profile around (cx, cz) with optional classical concave flutes.
func (s *mprtcSubmesh) addFlutedLathe(cx, cz float64, rings []mprtcRing, flutes int, fluteDepth float64, capBottom, capTop bool) {
	if len(rings) < 2 {
		return
	}
	segs := flutes * 2
	if segs < 16 {
		segs = 16
	}
	ringPts := make([][]mprtcVec3, len(rings))
	for ri, rg := range rings {
		pts := make([]mprtcVec3, segs)
		for si := 0; si < segs; si++ {
			ang := 2.0 * math.Pi * float64(si) / float64(segs)
			rad := rg.r
			if flutes > 0 && fluteDepth > 0 && si%2 == 1 {
				rad = rg.r * (1.0 - fluteDepth)
			}
			pts[si] = mprtcVec3{
				x: cx + math.Cos(ang)*rad,
				y: rg.y,
				z: cz + math.Sin(ang)*rad,
			}
		}
		ringPts[ri] = pts
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := ringPts[ri]
		r1 := ringPts[ri+1]
		for si := 0; si < segs; si++ {
			sn := (si + 1) % segs
			// Outward-facing CCW quad around +Y axis.
			s.addQuad(r0[sn], r0[si], r1[si], r1[sn], 0.5)
		}
	}

	if capBottom {
		ctr := mprtcVec3{cx, rings[0].y, cz}
		r0 := ringPts[0]
		for si := 0; si < segs; si++ {
			sn := (si + 1) % segs
			s.addTri(ctr, r0[si], r0[sn], 0.5)
		}
	}
	if capTop {
		last := len(rings) - 1
		ctr := mprtcVec3{cx, rings[last].y, cz}
		rT := ringPts[last]
		for si := 0; si < segs; si++ {
			sn := (si + 1) % segs
			s.addTri(ctr, rT[sn], rT[si], 0.5)
		}
	}
}

// addCylinder builds a smooth vertical cylinder between y0 and y1 with radii r0 and r1.
func (s *mprtcSubmesh) addCylinder(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 8 {
		segs = 8
	}
	rings := []mprtcRing{{y: y0, r: r0}, {y: y1, r: r1}}
	s.addFlutedLathe(cx, cz, rings, segs/2, 0, capBottom, capTop)
}

// addTumbledFlutedDrum builds a fallen, tilted fluted column drum resting on at least floorY.
func (s *mprtcSubmesh) addTumbledFlutedDrum(cx, floorY, cz, radius, length, yaw, tilt float64, flutes int, fluteDepth float64) {
	segs := flutes * 2
	if segs < 16 {
		segs = 16
	}
	// Axis starts horizontal along X rotated by yaw, then pitched by tilt.
	dir := mprtcVec3{
		x: math.Cos(yaw) * math.Cos(tilt),
		y: math.Sin(tilt),
		z: math.Sin(yaw) * math.Cos(tilt),
	}.norm()
	upRef := mprtcVec3{0, 1, 0}
	if math.Abs(dir.dot(upRef)) > 0.95 {
		upRef = mprtcVec3{1, 0, 0}
	}
	uAxis := upRef.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	halfL := length * 0.5
	end0 := make([]mprtcVec3, segs)
	end1 := make([]mprtcVec3, segs)
	minY := math.Inf(1)

	for si := 0; si < segs; si++ {
		ang := 2.0 * math.Pi * float64(si) / float64(segs)
		rad := radius
		if flutes > 0 && fluteDepth > 0 && si%2 == 1 {
			rad = radius * (1.0 - fluteDepth)
		}
		radial := uAxis.mul(math.Cos(ang) * rad).add(vAxis.mul(math.Sin(ang) * rad))
		p0 := radial.sub(dir.mul(halfL))
		p1 := radial.add(dir.mul(halfL))
		end0[si] = p0
		end1[si] = p1
		if p0.y < minY {
			minY = p0.y
		}
		if p1.y < minY {
			minY = p1.y
		}
	}

	shift := mprtcVec3{cx, floorY - minY, cz}
	for si := 0; si < segs; si++ {
		end0[si] = end0[si].add(shift)
		end1[si] = end1[si].add(shift)
	}
	c0 := shift.sub(dir.mul(halfL))
	c1 := shift.add(dir.mul(halfL))

	for si := 0; si < segs; si++ {
		sn := (si + 1) % segs
		s.addQuad(end0[si], end0[sn], end1[sn], end1[si], 0.5)
		s.addTri(c0, end0[sn], end0[si], 0.5)
		s.addTri(c1, end1[si], end1[sn], 0.5)
	}
}

// addMossCluster builds an organic faceted creeping moss patch resting on baseY.
func (s *mprtcSubmesh) addMossCluster(cx, baseY, cz, rx, ry, rz float64, rng *mprtcRNG) {
	blobs := 3 + rng.intn(3)
	for b := 0; b < blobs; b++ {
		ox := cx + rng.rangeFloat(-rx*0.45, rx*0.45)
		oz := cz + rng.rangeFloat(-rz*0.45, rz*0.45)
		brx := rx * rng.rangeFloat(0.45, 0.85)
		bry := ry * rng.rangeFloat(0.55, 1.15)
		brz := rz * rng.rangeFloat(0.45, 0.85)
		mprtcAddFacetedDome(s, ox, baseY, oz, brx, bry, brz, 8)
	}
}

func mprtcAddFacetedDome(s *mprtcSubmesh, cx, baseY, cz, rx, ry, rz float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	yMid := baseY + ry*0.62
	apex := mprtcVec3{cx, baseY + ry, cz}
	baseCtr := mprtcVec3{cx, baseY, cz}
	ring0 := make([]mprtcVec3, segs)
	ring1 := make([]mprtcVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = mprtcVec3{cx + ca*rx, baseY, cz + sa*rz}
		ring1[i] = mprtcVec3{cx + ca*rx*0.65, yMid, cz + sa*rz*0.65}
	}
	for i := 0; i < segs; i++ {
		n := (i + 1) % segs
		s.addQuad(ring0[n], ring0[i], ring1[i], ring1[n], 0.8)
		s.addTri(ring1[n], ring1[i], apex, 0.8)
		s.addTri(baseCtr, ring0[i], ring0[n], 0.8)
	}
}

type mprtcBuilder struct {
	primaryStone mprtcSubmesh
	baseStone    mprtcSubmesh
	carvedStone  mprtcSubmesh
	roofTile     mprtcSubmesh
	metalAccent  mprtcSubmesh
	darkRecess   mprtcSubmesh
	detailAccent mprtcSubmesh
}

// mprtcLayout stores the derived architectural proportions for the portico.
type mprtcLayout struct {
	w, d, h     float64
	stepTop     float64
	stepH       float64
	stepRunX    float64
	stepRunZ    float64
	styloW      float64
	styloD      float64
	styloFrontZ float64
	styloBackZ  float64

	colBaseY   float64
	colTopY    float64
	colH       float64
	colRadius  float64
	frontColZ  float64
	backWallZ  float64
	colXs      []float64
	brokenCols map[int]float64 // column index -> fraction of height remaining (ruined style)
	ruinSide   float64         // +1 for right corner collapse, -1 for left corner collapse

	entabTopY float64
	entabH    float64
	pedBaseY  float64
	pedPeakY  float64
	pedHalfW  float64
}

func mprtcBuild(opts mprtcOptions) (*scenemodel.Built, mprtcReport, error) {
	if !mprtcValidStyle(opts.Style) {
		return nil, mprtcReport{}, fmt.Errorf("gen mesh portico: unsupported style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 ||
		math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 ||
		math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mprtcReport{}, errors.New("gen mesh portico: dimensions must be finite and > 0")
	}
	if opts.Columns < mprtcMinColumns || opts.Columns > mprtcMaxColumns {
		return nil, mprtcReport{}, fmt.Errorf("gen mesh portico: columns must be in [%d, %d]", mprtcMinColumns, mprtcMaxColumns)
	}

	rng := mprtcNewRNG(opts.Seed)
	lay := mprtcComputeLayout(opts, rng)

	var b mprtcBuilder
	mprtcBuildCrepidoma(&b, opts, lay, rng)
	mprtcBuildCellaWall(&b, opts, lay, rng)
	mprtcBuildColonnade(&b, opts, lay, rng)
	mprtcBuildEntablatureAndCoffers(&b, opts, lay, rng)
	mprtcBuildPedimentAndRoof(&b, opts, lay, rng)
	mprtcBuildStyleProps(&b, opts, lay, rng)

	pal := mprtcResolvePalette(opts.Style)
	entries := []struct {
		spec mprtcMatSpec
		sub  *mprtcSubmesh
	}{
		{spec: pal.primaryStone, sub: &b.primaryStone},
		{spec: pal.baseStone, sub: &b.baseStone},
		{spec: pal.carvedStone, sub: &b.carvedStone},
		{spec: pal.roofTile, sub: &b.roofTile},
		{spec: pal.metalAccent, sub: &b.metalAccent},
		{spec: pal.darkRecess, sub: &b.darkRecess},
		{spec: pal.detailAccent, sub: &b.detailAccent},
	}

	// Ensure exact y=0 grounding across all submeshes (defensive against tiny float drift).
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y += shift
			}
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1.0,
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
			AlphaMode: render3d.AlphaOpaque,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("portico")
	if err := root.AddChild(node); err != nil {
		return nil, mprtcReport{}, fmt.Errorf("gen mesh portico: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"portico": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "portico",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mprtcReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Columns:   opts.Columns,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprtcCleanVec3(bMin),
		BoundsMax: mprtcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprtcComputeLayout(opts mprtcOptions, rng *mprtcRNG) mprtcLayout {
	w, d, h := opts.Width, opts.Depth, opts.Height
	stepTop := h * 0.11
	stepH := stepTop / 3.0
	stepRunX := math.Min(w*0.038, 0.45)
	stepRunZ := math.Min(d*0.075, 0.48)

	styloW := w - 4.0*stepRunX
	styloFrontZ := d*0.5 - 2.0*stepRunZ
	styloBackZ := -d * 0.5
	styloD := styloFrontZ - styloBackZ

	colBaseY := stepTop
	colTopY := h * 0.65
	colH := colTopY - colBaseY

	// Compute column radius proportionally to both column spacing and column height.
	colSpanX := styloW * 0.86
	spacing := colSpanX / float64(opts.Columns-1)
	radByHeight := colH * 0.088
	if opts.Style == "corinthian" {
		radByHeight = colH * 0.074
	}
	radBySpacing := spacing * 0.24
	colRadius := math.Min(radByHeight, radBySpacing)
	if colRadius < 0.08 {
		colRadius = 0.08
	}

	colXs := make([]float64, opts.Columns)
	for i := 0; i < opts.Columns; i++ {
		t := float64(i) / float64(opts.Columns-1)
		colXs[i] = -colSpanX*0.5 + t*colSpanX
	}

	frontColZ := styloFrontZ - colRadius*1.55
	backWallZ := styloBackZ + math.Min(styloD*0.18, 0.75)

	entabTopY := h * 0.77
	entabH := entabTopY - colTopY
	pedBaseY := entabTopY
	pedPeakY := h * 0.945 // leaves top 5.5% for apex acroterion so total height reaches ~h
	pedHalfW := styloW*0.5 + stepRunX*0.55

	brokenCols := make(map[int]float64)
	ruinSide := 1.0
	if opts.Style == "ruined" {
		if rng.float64() < 0.5 {
			ruinSide = -1.0
		}
		// Break the corner column on the ruined side and its neighbor partially.
		if ruinSide > 0 {
			brokenCols[opts.Columns-1] = rng.rangeFloat(0.28, 0.44)
			brokenCols[opts.Columns-2] = rng.rangeFloat(0.58, 0.74)
		} else {
			brokenCols[0] = rng.rangeFloat(0.28, 0.44)
			brokenCols[1] = rng.rangeFloat(0.58, 0.74)
		}
	}

	return mprtcLayout{
		w:           w,
		d:           d,
		h:           h,
		stepTop:     stepTop,
		stepH:       stepH,
		stepRunX:    stepRunX,
		stepRunZ:    stepRunZ,
		styloW:      styloW,
		styloD:      styloD,
		styloFrontZ: styloFrontZ,
		styloBackZ:  styloBackZ,
		colBaseY:    colBaseY,
		colTopY:     colTopY,
		colH:        colH,
		colRadius:   colRadius,
		frontColZ:   frontColZ,
		backWallZ:   backWallZ,
		colXs:       colXs,
		brokenCols:  brokenCols,
		ruinSide:    ruinSide,
		entabTopY:   entabTopY,
		entabH:      entabH,
		pedBaseY:    pedBaseY,
		pedPeakY:    pedPeakY,
		pedHalfW:    pedHalfW,
	}
}

// mprtcBuildCrepidoma builds the 3-tier classical stone stair platform (crepidoma + stylobate).
func mprtcBuildCrepidoma(b *mprtcBuilder, opts mprtcOptions, lay mprtcLayout, rng *mprtcRNG) {
	for tier := 0; tier < 3; tier++ {
		insetX := float64(tier) * lay.stepRunX
		insetFront := float64(tier) * lay.stepRunZ
		tw := lay.w - 2.0*insetX
		frontZ := lay.d*0.5 - insetFront
		backZ := lay.styloBackZ
		td := frontZ - backZ
		cz := (frontZ + backZ) * 0.5
		cy := (float64(tier) + 0.5) * lay.stepH

		if opts.Style == "ruined" {
			// Build segmented ashlar blocks along the front stair edge so corners can chip/sag.
			segs := 6
			segW := tw / float64(segs)
			for si := 0; si < segs; si++ {
				bx := -tw*0.5 + (float64(si)+0.5)*segW
				isRuinCorner := (lay.ruinSide > 0 && si == segs-1) || (lay.ruinSide < 0 && si == 0)
				if isRuinCorner && tier == 2 {
					// Missing top stylobate corner slab replaced by sunken jagged stone.
					b.baseStone.addBox(bx, cy-lay.stepH*0.22, cz-lay.stepRunZ*0.18, segW*0.78, lay.stepH*0.56, td*0.86)
					continue
				}
				jitterY := 0.0
				if tier > 0 {
					jitterY = rng.rangeFloat(-0.015, 0.015) * lay.stepH
				}
				b.baseStone.addBox(bx, cy+jitterY, cz, segW*0.985, lay.stepH, td)
			}
		} else {
			b.baseStone.addBox(0, cy, cz, tw, lay.stepH, td)
			// Subtle bevel nosing lip along front & side stair edges.
			lipH := lay.stepH * 0.18
			lipY := float64(tier+1)*lay.stepH - lipH*0.5
			b.carvedStone.addBox(0, lipY, frontZ+0.015, tw+0.03, lipH, 0.04)
		}
	}

	// Stylobate decorative paver slabs across the portico floor.
	paverH := lay.stepH * 0.08
	paverCols := opts.Columns
	paverRows := 3
	pw := lay.styloW / float64(paverCols)
	pd := lay.styloD / float64(paverRows)
	for r := 0; r < paverRows; r++ {
		pz := lay.styloBackZ + (float64(r)+0.5)*pd
		for c := 0; c < paverCols; c++ {
			px := -lay.styloW*0.5 + (float64(c)+0.5)*pw
			if opts.Style == "ruined" && rng.float64() < 0.18 {
				continue
			}
			b.primaryStone.addBox(px, lay.stepTop+paverH*0.5, pz, pw*0.96, paverH, pd*0.95)
		}
	}

	// Corinthian civic portico adds flanking stepped cheek walls (parotids) framing the front stair.
	if opts.Style == "corinthian" {
		cheekW := lay.stepRunX * 1.45
		cheekD := lay.stepRunZ * 2.5
		cheekH := lay.stepTop * 1.18
		cheekZ := lay.styloFrontZ + lay.stepRunZ*1.15
		for _, side := range []float64{-1, 1} {
			cx := side * (lay.styloW*0.5 + cheekW*0.35)
			b.baseStone.addBox(cx, cheekH*0.5, cheekZ, cheekW, cheekH, cheekD)
			b.carvedStone.addBox(cx, cheekH+0.05, cheekZ, cheekW*1.12, 0.10, cheekD*1.06)
			// Porphyry side inlay panel on the cheek wall.
			b.detailAccent.addBox(cx+side*(cheekW*0.5+0.01), cheekH*0.52, cheekZ, 0.03, cheekH*0.52, cheekD*0.64)
		}
	}
}

// mprtcBuildCellaWall builds the back pronaos facade wall, flanking anta pilasters, and recessed temple doorway.
func mprtcBuildCellaWall(b *mprtcBuilder, opts mprtcOptions, lay mprtcLayout, rng *mprtcRNG) {
	wallThick := math.Min(lay.styloD*0.16, 0.65)
	wallW := lay.styloW * 0.88
	wallH := lay.colH
	wallY := lay.colBaseY + wallH*0.5

	doorW := math.Min(wallW*0.28, lay.colH*0.48)
	doorH := lay.colH * 0.68
	if opts.Style == "corinthian" {
		doorH = lay.colH * 0.72
	}

	// Left and right cella wall piers flanking the central doorway.
	sideW := (wallW - doorW) * 0.5
	if sideW > 0.05 {
		for _, side := range []float64{-1, 1} {
			sx := side * (doorW*0.5 + sideW*0.5)
			hThis := wallH
			if opts.Style == "ruined" && side == lay.ruinSide {
				hThis = wallH * 0.76
			}
			b.primaryStone.addBox(sx, lay.colBaseY+hThis*0.5, lay.backWallZ, sideW, hThis, wallThick)
			// Base plinth dado molding.
			b.baseStone.addBox(sx, lay.colBaseY+0.22, lay.backWallZ+wallThick*0.5+0.03, sideW*0.98, 0.44, 0.08)
		}
	}

	// Wall transom above the doorway.
	aboveH := wallH - doorH
	if aboveH > 0.05 {
		b.primaryStone.addBox(0, lay.colBaseY+doorH+aboveH*0.5, lay.backWallZ, doorW, aboveH, wallThick)
	}

	// Flanking anta pilasters at outer corners of the cella wall.
	antaW := lay.colRadius * 2.1
	antaD := wallThick * 1.45
	for _, side := range []float64{-1, 1} {
		ax := side * (wallW * 0.5)
		aH := wallH
		if opts.Style == "ruined" && side == lay.ruinSide {
			aH = wallH * 0.70
		}
		b.baseStone.addBox(ax, lay.colBaseY+0.20, lay.backWallZ+0.08, antaW*1.16, 0.40, antaD*1.12)
		b.primaryStone.addBox(ax, lay.colBaseY+aH*0.5, lay.backWallZ+0.08, antaW, aH, antaD)
		if opts.Style != "ruined" || side != lay.ruinSide {
			b.carvedStone.addBox(ax, lay.colBaseY+aH-0.14, lay.backWallZ+0.08, antaW*1.24, 0.28, antaD*1.20)
		}
	}

	// Recessed monumental temple doorway (jambs, lintel cornice, double paneled doors).
	jambW := math.Max(doorW*0.11, 0.16)
	frameZ := lay.backWallZ + wallThick*0.5 + 0.06
	b.carvedStone.addBox(-doorW*0.5-jambW*0.35, lay.colBaseY+doorH*0.5, frameZ, jambW, doorH, 0.16)
	b.carvedStone.addBox(doorW*0.5+jambW*0.35, lay.colBaseY+doorH*0.5, frameZ, jambW, doorH, 0.16)
	// Molded lintel & projecting hyperthyron cornice over the door.
	b.carvedStone.addBox(0, lay.colBaseY+doorH+jambW*0.45, frameZ+0.03, doorW+jambW*2.2, jambW*0.95, 0.24)
	b.carvedStone.addBox(0, lay.colBaseY+doorH+jambW*1.08, frameZ+0.10, doorW+jambW*2.7, jambW*0.48, 0.34)
	// Flanking console brackets (parotides) supporting the door cornice.
	for _, side := range []float64{-1, 1} {
		b.carvedStone.addBox(side*(doorW*0.5+jambW*0.95), lay.colBaseY+doorH+jambW*0.15, frameZ+0.07, jambW*0.48, jambW*1.5, 0.22)
	}

	// Recessed double doors inside the portal.
	doorZ := lay.backWallZ + wallThick*0.12
	b.darkRecess.addBox(0, lay.colBaseY+doorH*0.5, doorZ, doorW*0.96, doorH*0.98, 0.12)
	// Center stile & decorative coffered bronze/cedar panels.
	b.metalAccent.addBox(0, lay.colBaseY+doorH*0.5, doorZ+0.07, 0.06, doorH*0.96, 0.04)
	for _, side := range []float64{-1, 1} {
		lx := side * (doorW * 0.24)
		for row := 0; row < 3; row++ {
			py := lay.colBaseY + doorH*(0.19+0.30*float64(row))
			b.metalAccent.addBox(lx, py, doorZ+0.07, doorW*0.32, doorH*0.20, 0.03)
		}
		// Door pull ring boss.
		b.metalAccent.addBox(side*doorW*0.10, lay.colBaseY+doorH*0.42, doorZ+0.10, 0.09, 0.09, 0.06)
	}

	// Ruined cella wall gets a few fallen masonry blocks & moss in the corner.
	if opts.Style == "ruined" {
		mx := lay.ruinSide * (wallW * 0.32)
		b.detailAccent.addMossCluster(mx, lay.colBaseY, lay.backWallZ+wallThick*0.55, 0.55, 0.16, 0.38, rng)
		_ = wallY
	}
}

// mprtcBuildColonnade constructs the front row of fluted columns plus two side return columns.
func mprtcBuildColonnade(b *mprtcBuilder, opts mprtcOptions, lay mprtcLayout, rng *mprtcRNG) {
	// Front colonnade row.
	for i, cx := range lay.colXs {
		frac, broken := lay.brokenCols[i]
		if broken {
			mprtcBuildColumn(b, opts.Style, cx, lay.colBaseY, lay.frontColZ, lay.colRadius, lay.colH, frac, rng)
		} else {
			mprtcBuildColumn(b, opts.Style, cx, lay.colBaseY, lay.frontColZ, lay.colRadius, lay.colH, 1.0, rng)
		}
	}

	// Side return columns between front corners and cella wall antae for true 3D portico depth.
	if lay.frontColZ-lay.backWallZ > lay.colRadius*5.0 {
		midZ := (lay.frontColZ + lay.backWallZ) * 0.5
		leftX := lay.colXs[0]
		rightX := lay.colXs[len(lay.colXs)-1]
		leftFrac := 1.0
		rightFrac := 1.0
		if opts.Style == "ruined" {
			if lay.ruinSide < 0 {
				leftFrac = 0.52
			} else {
				rightFrac = 0.52
			}
		}
		mprtcBuildColumn(b, opts.Style, leftX, lay.colBaseY, midZ, lay.colRadius*0.96, lay.colH, leftFrac, rng)
		mprtcBuildColumn(b, opts.Style, rightX, lay.colBaseY, midZ, lay.colRadius*0.96, lay.colH, rightFrac, rng)
	}
}

// mprtcBuildColumn builds one classical fluted column with molded base, entasis shaft, and style-specific capital.
// intactFrac in (0, 1] controls whether the column is full-height (1.0) or fractured/broken (< 1.0).
func mprtcBuildColumn(b *mprtcBuilder, style string, cx, baseY, cz, radius, totalH, intactFrac float64, rng *mprtcRNG) {
	flutes := 16
	fluteDepth := 0.085
	baseH := radius * 0.52
	capH := radius * 1.15
	if style == "corinthian" {
		flutes = 20
		fluteDepth = 0.075
		baseH = radius * 0.92
		capH = radius * 1.85
	} else if style == "ruined" {
		flutes = 16
		fluteDepth = 0.080
		baseH = radius * 0.65
		capH = radius * 1.10
	}

	// 1. Molded Column Base.
	plinthH := baseH * 0.38
	b.baseStone.addBox(cx, baseY+plinthH*0.5, cz, radius*2.55, plinthH, radius*2.55)
	if style == "corinthian" || style == "ruined" {
		// Full Attic base: lower torus, scotia concave neck, upper torus.
		baseRings := []mprtcRing{
			{y: baseY + plinthH, r: radius * 1.24},
			{y: baseY + plinthH + baseH*0.18, r: radius * 1.28},
			{y: baseY + plinthH + baseH*0.34, r: radius * 1.10},
			{y: baseY + plinthH + baseH*0.48, r: radius * 1.16},
			{y: baseY + baseH, r: radius * 1.03},
		}
		b.carvedStone.addFlutedLathe(cx, cz, baseRings, 12, 0, true, true)
	} else {
		// Doric subtle stylobate seating ring & lower torus collar.
		baseRings := []mprtcRing{
			{y: baseY + plinthH, r: radius * 1.14},
			{y: baseY + baseH, r: radius * 1.02},
		}
		b.baseStone.addFlutedLathe(cx, cz, baseRings, 12, 0, true, true)
	}

	// 2. Fluted Entasis Shaft.
	shaftY0 := baseY + baseH
	shaftFullH := totalH - baseH - capH
	if shaftFullH < radius {
		shaftFullH = radius
	}
	actualShaftH := shaftFullH
	isBroken := intactFrac < 0.999
	if isBroken {
		actualShaftH = shaftFullH * intactFrac
		if actualShaftH < radius*0.8 {
			actualShaftH = radius * 0.8
		}
	}

	ringCount := 9
	rings := make([]mprtcRing, ringCount)
	for ri := 0; ri < ringCount; ri++ {
		u := float64(ri) / float64(ringCount-1)
		y := shaftY0 + u*actualShaftH
		// Classical entasis: gentle outward swell peaking around 1/3 height, tapering toward top.
		tFull := (u * actualShaftH) / shaftFullH
		taper := 1.0 - 0.16*tFull
		entasis := 0.032 * math.Sin(math.Pi*math.Pow(tFull, 0.85))
		r := radius * (taper + entasis)
		rings[ri] = mprtcRing{y: y, r: r}
	}
	b.primaryStone.addFlutedLathe(cx, cz, rings, flutes, fluteDepth, true, true)

	if isBroken {
		// Stepped jagged stone fracture crown atop the broken column shaft.
		topY := shaftY0 + actualShaftH
		topR := rings[len(rings)-1].r
		for fi := 0; fi < 4; fi++ {
			ang := rng.rangeFloat(0, 2*math.Pi)
			fx := cx + math.Cos(ang)*topR*0.38
			fz := cz + math.Sin(ang)*topR*0.38
			fh := radius * rng.rangeFloat(0.22, 0.55)
			fw := topR * rng.rangeFloat(0.45, 0.85)
			b.baseStone.addBox(fx, topY+fh*0.42, fz, fw, fh, fw*0.8)
		}
		return
	}

	// 3. Sculpted Capital.
	capY0 := shaftY0 + shaftFullH
	topR := rings[len(rings)-1].r

	switch style {
	case "corinthian":
		// Astragal neck ring + flared kalathos bell.
		bellH := capH * 0.78
		bellRings := []mprtcRing{
			{y: capY0, r: topR * 1.08},
			{y: capY0 + capH*0.08, r: topR * 0.98},
			{y: capY0 + bellH*0.48, r: topR * 1.18},
			{y: capY0 + bellH, r: topR * 1.44},
		}
		b.carvedStone.addFlutedLathe(cx, cz, bellRings, 12, 0, true, true)

		// Two staggered tiers of sculpted outward-curling acanthus leaves around the bell.
		for tier := 0; tier < 2; tier++ {
			leafCount := 8
			yLeaf := capY0 + capH*(0.24+0.26*float64(tier))
			rLeaf := topR * (1.14 + 0.14*float64(tier))
			leafH := capH * (0.34 + 0.08*float64(tier))
			leafW := topR * 0.42
			angOff := float64(tier) * (math.Pi / float64(leafCount))
			for li := 0; li < leafCount; li++ {
				ang := angOff + 2.0*math.Pi*float64(li)/float64(leafCount)
				radial := mprtcVec3{math.Cos(ang), 0, math.Sin(ang)}
				tangent := mprtcVec3{-math.Sin(ang), 0, math.Cos(ang)}
				upTilt := mprtcVec3{radial.x * 0.32, 0.95, radial.z * 0.32}.norm()
				outN := tangent.cross(upTilt).norm()
				pos := mprtcVec3{cx + radial.x*rLeaf, yLeaf, cz + radial.z*rLeaf}
				b.carvedStone.addOrientedBox(pos, tangent, upTilt, outN, leafW, leafH, topR*0.18)
				// Curled leaf tip cap.
				tipPos := pos.add(upTilt.mul(leafH * 0.46)).add(radial.mul(topR * 0.12))
				b.carvedStone.addOrientedBox(tipPos, tangent, radial, upTilt, leafW*0.72, topR*0.18, topR*0.14)
			}
		}

		// Four diagonal corner volute scrolls beneath the abacus.
		volY := capY0 + bellH*0.92
		for ci := 0; ci < 4; ci++ {
			ang := math.Pi*0.25 + float64(ci)*math.Pi*0.5
			vx := cx + math.Cos(ang)*topR*1.58
			vz := cz + math.Sin(ang)*topR*1.58
			b.metalAccent.addBox(vx, volY, vz, topR*0.36, topR*0.36, topR*0.36)
		}

		// Molded Corinthian abacus with central fleuron bosses on each face.
		abH := capH * 0.22
		abW := topR * 2.95
		b.carvedStone.addBox(cx, capY0+bellH+abH*0.5, cz, abW, abH, abW)
		for _, dir := range [][2]float64{{0, 1}, {0, -1}, {1, 0}, {-1, 0}} {
			b.metalAccent.addBox(cx+dir[0]*abW*0.51, capY0+bellH+abH*0.5, cz+dir[1]*abW*0.51, topR*0.28, abH*0.72, topR*0.28)
		}

	default: // "doric" and intact "ruined"
		// Necking annulet rings + flared curved Doric echinus cushion.
		echH := capH * 0.58
		echRings := []mprtcRing{
			{y: capY0, r: topR * 1.03},
			{y: capY0 + echH*0.14, r: topR * 1.08},
			{y: capY0 + echH*0.38, r: topR * 1.24},
			{y: capY0 + echH*0.72, r: topR * 1.44},
			{y: capY0 + echH, r: topR * 1.52},
		}
		b.carvedStone.addFlutedLathe(cx, cz, echRings, 14, 0, true, true)
		// Thick square Doric abacus slab.
		abH := capH * 0.42
		abW := topR * 3.05
		b.carvedStone.addBox(cx, capY0+echH+abH*0.5, cz, abW, abH, abW)
	}
}

// mprtcBuildEntablatureAndCoffers builds the architrave, carved triglyph/gilded frieze, cornice, and deep coffered portico ceiling.
func mprtcBuildEntablatureAndCoffers(b *mprtcBuilder, opts mprtcOptions, lay mprtcLayout, rng *mprtcRNG) {
	archH := lay.entabH * 0.36
	friezeH := lay.entabH * 0.38
	cornH := lay.entabH * 0.26

	archY := lay.colTopY + archH*0.5
	friezeY := lay.colTopY + archH + friezeH*0.5
	cornY := lay.colTopY + archH + friezeH + cornH*0.5

	beamW := lay.styloW * 0.96
	beamD := lay.colRadius * 2.45
	frontZ := lay.frontColZ
	sideSpanD := frontZ - lay.backWallZ

	// Determine ruined span cutoff (in ruined style, outer corner of entablature collapses above the broken column).
	xMin := -beamW * 0.5
	xMax := beamW * 0.5
	if opts.Style == "ruined" {
		if lay.ruinSide > 0 {
			xMax = lay.colXs[opts.Columns-2] + lay.colRadius*0.9
		} else {
			xMin = lay.colXs[1] - lay.colRadius*0.9
		}
	}
	effW := xMax - xMin
	effCX := (xMin + xMax) * 0.5

	// 1. Horizontal Architrave (front + side return beams).
	if opts.Style == "corinthian" {
		// Three stepped classical fasciae on the Roman architrave.
		for f := 0; f < 3; f++ {
			fh := archH / 3.0
			fy := lay.colTopY + (float64(f)+0.5)*fh
			proj := float64(f) * 0.035
			b.primaryStone.addBox(effCX, fy, frontZ+proj*0.5, effW+proj*2, fh, beamD+proj)
		}
	} else {
		b.primaryStone.addBox(effCX, archY, frontZ, effW, archH, beamD)
		// Taenia fillet molding capping the Doric architrave.
		b.carvedStone.addBox(effCX, lay.colTopY+archH-0.04, frontZ+beamD*0.5+0.03, effW+0.06, 0.09, 0.08)
	}

	// Side return architraves connecting front colonnade to cella wall.
	for _, side := range []float64{-1, 1} {
		if opts.Style == "ruined" && side == lay.ruinSide {
			// Stubbed broken beam on the collapsed side.
			b.primaryStone.addBox(side*(beamW*0.5-beamD*0.5), archY, lay.backWallZ+sideSpanD*0.25, beamD, archH, sideSpanD*0.48)
			continue
		}
		sx := side * (beamW*0.5 - beamD*0.5)
		sz := (frontZ + lay.backWallZ) * 0.5
		b.primaryStone.addBox(sx, archY, sz, beamD, archH, sideSpanD)
		b.primaryStone.addBox(sx, friezeY, sz, beamD*0.96, friezeH, sideSpanD)
		b.carvedStone.addBox(sx, cornY, sz, beamD*1.28, cornH, sideSpanD+0.20)
	}

	// 2. Carved Frieze Band.
	b.primaryStone.addBox(effCX, friezeY, frontZ, effW, friezeH, beamD*0.95)
	friezeFrontZ := frontZ + beamD*0.475

	switch opts.Style {
	case "doric":
		// Triglyphs (3-channel vertical tablets) alternating with metopes + regulae pegs underneath.
		trigCount := opts.Columns*2 - 1
		stepX := effW / float64(trigCount)
		trigW := math.Min(stepX*0.42, friezeH*0.62)
		for ti := 0; ti < trigCount; ti++ {
			tx := xMin + (float64(ti)+0.5)*stepX
			b.carvedStone.addBox(tx, friezeY, friezeFrontZ+0.035, trigW, friezeH*0.94, 0.07)
			// Three vertical glyph ribs on each triglyph tablet.
			for rib := -1; rib <= 1; rib++ {
				rx := tx + float64(rib)*trigW*0.28
				b.primaryStone.addBox(rx, friezeY, friezeFrontZ+0.075, trigW*0.16, friezeH*0.84, 0.03)
			}
			// Regula bar below the taenia.
			b.carvedStone.addBox(tx, lay.colTopY+archH-0.11, friezeFrontZ+0.04, trigW*1.02, 0.05, 0.06)
		}

	case "corinthian":
		// Recessed porphyry/carved inscription plaque with raised gilded lettering bars & dentil course.
		plaqueW := effW * 0.84
		b.detailAccent.addBox(effCX, friezeY, friezeFrontZ+0.02, plaqueW, friezeH*0.64, 0.04)
		// Stylized gilded Roman inscription glyphs along the frieze band.
		glyphCount := int(plaqueW / 0.28)
		if glyphCount < 10 {
			glyphCount = 10
		}
		if glyphCount > 28 {
			glyphCount = 28
		}
		gStep := (plaqueW * 0.90) / float64(glyphCount)
		for gi := 0; gi < glyphCount; gi++ {
			if gi%5 == 4 {
				continue // word space
			}
			gx := effCX - plaqueW*0.45 + (float64(gi)+0.5)*gStep
			b.metalAccent.addBox(gx, friezeY, friezeFrontZ+0.055, gStep*0.56, friezeH*0.36, 0.04)
		}
		// Gilded upper & lower frieze fillets.
		b.metalAccent.addBox(effCX, friezeY+friezeH*0.36, friezeFrontZ+0.045, plaqueW*1.02, 0.04, 0.05)
		b.metalAccent.addBox(effCX, friezeY-friezeH*0.36, friezeFrontZ+0.045, plaqueW*1.02, 0.04, 0.05)

		// Projecting Roman dentil tooth blocks directly under the cornice.
		dentilStep := 0.22
		dentilCount := int(effW / dentilStep)
		if dentilCount < 8 {
			dentilCount = 8
		}
		for di := 0; di < dentilCount; di++ {
			dx := xMin + (float64(di)+0.5)*(effW/float64(dentilCount))
			b.carvedStone.addBox(dx, lay.colTopY+archH+friezeH-0.02, friezeFrontZ+0.10, dentilStep*0.52, cornH*0.34, 0.14)
		}

	default: // "ruined"
		// Eroded triglyph tablets with several weathered gaps.
		trigCount := opts.Columns*2 - 2
		if trigCount < 4 {
			trigCount = 4
		}
		stepX := effW / float64(trigCount)
		trigW := math.Min(stepX*0.42, friezeH*0.60)
		for ti := 0; ti < trigCount; ti++ {
			if rng.float64() < 0.22 {
				continue
			}
			tx := xMin + (float64(ti)+0.5)*stepX
			b.carvedStone.addBox(tx, friezeY, friezeFrontZ+0.03, trigW, friezeH*0.88, 0.06)
		}
	}

	// 3. Projecting Horizontal Cornice (Geison).
	cornProj := lay.colRadius * 0.72
	b.carvedStone.addBox(effCX, cornY, frontZ+cornProj*0.35, effW+cornProj*1.6, cornH, beamD+cornProj*1.3)

	// 4. Deep Coffered Portico Ceiling between front colonnade and back cella wall.
	ceilY := lay.colTopY + archH*0.82
	ceilZ0 := lay.backWallZ + 0.18
	ceilZ1 := frontZ - beamD*0.45
	if ceilZ1-ceilZ0 > 0.35 {
		cofferCols := opts.Columns - 1
		cofferRows := 2
		cw := effW / float64(cofferCols)
		cd := (ceilZ1 - ceilZ0) / float64(cofferRows)
		beamT := math.Min(cw, cd) * 0.20
		beamH := archH * 0.62

		// Upper dark backing slab behind the recessed coffers.
		b.darkRecess.addBox(effCX, ceilY+beamH*0.52, (ceilZ0+ceilZ1)*0.5, effW, 0.10, ceilZ1-ceilZ0)

		// Longitudinal and transverse coffer grid beams.
		for ci := 0; ci <= cofferCols; ci++ {
			bx := xMin + float64(ci)*cw
			b.carvedStone.addBox(bx, ceilY, (ceilZ0+ceilZ1)*0.5, beamT, beamH, ceilZ1-ceilZ0)
		}
		for ri := 0; ri <= cofferRows; ri++ {
			bz := ceilZ0 + float64(ri)*cd
			b.carvedStone.addBox(effCX, ceilY, bz, effW, beamH, beamT)
		}

		// Stepped inner coffer moldings + central rosette bosses.
		for ci := 0; ci < cofferCols; ci++ {
			cx := xMin + (float64(ci)+0.5)*cw
			for ri := 0; ri < cofferRows; ri++ {
				cz := ceilZ0 + (float64(ri)+0.5)*cd
				inW := cw - beamT*1.25
				inD := cd - beamT*1.25
				if inW > 0.08 && inD > 0.08 {
					b.primaryStone.addBox(cx, ceilY+beamH*0.24, cz, inW, beamH*0.26, inD)
					if opts.Style == "corinthian" {
						b.metalAccent.addBox(cx, ceilY+beamH*0.36, cz, math.Min(inW, inD)*0.26, 0.06, math.Min(inW, inD)*0.26)
					}
				}
			}
		}
	}
}

// mprtcBuildPedimentAndRoof builds the triangular gabled tympanum pediment, raking cornice, pitched roof tiles, and apex acroterion.
func mprtcBuildPedimentAndRoof(b *mprtcBuilder, opts mprtcOptions, lay mprtcLayout, rng *mprtcRNG) {
	pedZFront := lay.frontColZ + lay.colRadius*1.15
	pedZBack := lay.styloBackZ - 0.12
	tympZFront := pedZFront - 0.22
	tympZBack := tympZFront - 0.36

	halfW := lay.pedHalfW
	baseY := lay.pedBaseY
	peakY := lay.pedPeakY
	pedH := peakY - baseY

	// 1. Recessed Triangular Tympanum Pediment Wall.
	if opts.Style == "ruined" {
		// Cracked pediment: intact side extends fully to eave, ruined side breaks off at 52% span.
		if lay.ruinSide > 0 {
			cutX := halfW * 0.52
			cutY := baseY + pedH*(1.0-cutX/halfW)
			b.primaryStone.addTriPrism([2]float64{-halfW, baseY}, [2]float64{0, baseY}, [2]float64{0, peakY}, tympZBack, tympZFront)
			b.primaryStone.addTriPrism([2]float64{0, baseY}, [2]float64{cutX, baseY}, [2]float64{0, peakY}, tympZBack, tympZFront)
			b.primaryStone.addTriPrism([2]float64{cutX, baseY}, [2]float64{cutX, cutY}, [2]float64{0, peakY}, tympZBack, tympZFront)
			// Moss clinging to the cracked pediment fracture edge.
			b.detailAccent.addMossCluster(cutX*0.85, cutY-0.06, tympZFront+0.04, 0.38, 0.14, 0.24, rng)
		} else {
			cutX := -halfW * 0.52
			cutY := baseY + pedH*(1.0-math.Abs(cutX)/halfW)
			b.primaryStone.addTriPrism([2]float64{0, baseY}, [2]float64{halfW, baseY}, [2]float64{0, peakY}, tympZBack, tympZFront)
			b.primaryStone.addTriPrism([2]float64{cutX, baseY}, [2]float64{0, baseY}, [2]float64{0, peakY}, tympZBack, tympZFront)
			b.primaryStone.addTriPrism([2]float64{cutX, baseY}, [2]float64{0, peakY}, [2]float64{cutX, cutY}, tympZBack, tympZFront)
			b.detailAccent.addMossCluster(cutX*0.85, cutY-0.06, tympZFront+0.04, 0.38, 0.14, 0.24, rng)
		}
	} else {
		// Full triangular tympanum + back gable wall closing the roof volume.
		b.primaryStone.addTriPrism([2]float64{-halfW, baseY}, [2]float64{halfW, baseY}, [2]float64{0, peakY}, tympZBack, tympZFront)
		b.primaryStone.addTriPrism([2]float64{-halfW, baseY}, [2]float64{halfW, baseY}, [2]float64{0, peakY}, pedZBack, pedZBack+0.30)

		// Sculpted tympanum centerpiece relief.
		medY := baseY + pedH*0.38
		medR := pedH * 0.28
		if opts.Style == "doric" {
			// Classical sculpted shield medallion & flanking relief figures/blocks.
			b.carvedStone.addOrientedBox(mprtcVec3{0, medY, tympZFront + 0.08}, mprtcVec3{1, 0, 0}, mprtcVec3{0, 1, 0}, mprtcVec3{0, 0, 1}, medR*1.6, medR*1.6, 0.14)
			b.metalAccent.addOrientedBox(mprtcVec3{0, medY, tympZFront + 0.16}, mprtcVec3{1, 0, 0}, mprtcVec3{0, 1, 0}, mprtcVec3{0, 0, 1}, medR*0.95, medR*0.95, 0.06)
			for _, side := range []float64{-1, 1} {
				b.carvedStone.addBox(side*halfW*0.32, baseY+pedH*0.26, tympZFront+0.07, halfW*0.18, pedH*0.34, 0.12)
				b.carvedStone.addBox(side*halfW*0.56, baseY+pedH*0.15, tympZFront+0.06, halfW*0.14, pedH*0.18, 0.10)
			}
		} else {
			// Corinthian gilded civic wreath & imperial sunburst medallion.
			b.metalAccent.addBox(0, medY, tympZFront+0.09, medR*1.75, medR*1.35, 0.12)
			b.detailAccent.addBox(0, medY, tympZFront+0.14, medR*1.10, medR*0.85, 0.08)
			for _, side := range []float64{-1, 1} {
				b.carvedStone.addBox(side*halfW*0.34, baseY+pedH*0.27, tympZFront+0.08, halfW*0.22, pedH*0.30, 0.12)
				b.metalAccent.addBox(side*halfW*0.34, baseY+pedH*0.27, tympZFront+0.14, halfW*0.12, pedH*0.16, 0.05)
			}
		}
	}

	// 2. Sloped Raking Cornice + Pitched Roof Planes with Terracotta Tile Courses.
	roofDepth := (pedZFront + 0.18) - pedZBack
	roofCZ := (pedZFront + 0.18 + pedZBack) * 0.5
	rakeThick := math.Max(pedH*0.14, 0.18)

	for _, side := range []float64{-1, 1} {
		// Slope vector from peak (0, peakY) down to eave (side*halfW, baseY).
		eaveFrac := 1.0
		if opts.Style == "ruined" && side == lay.ruinSide {
			eaveFrac = 0.56
		}
		pStart := mprtcVec3{0, peakY, 0}
		pEnd := mprtcVec3{side * halfW * eaveFrac, baseY + pedH*(1.0-eaveFrac), 0}
		slopeVec := pEnd.sub(pStart)
		slopeLen := slopeVec.len() + rakeThick*0.6
		ux := slopeVec.norm()
		uz := mprtcVec3{0, 0, 1}
		uy := uz.cross(ux).norm()
		if uy.y < 0 {
			uy = uy.mul(-1)
		}
		mid := pStart.add(pEnd).mul(0.5).add(uy.mul(rakeThick * 0.52))

		// Front raking cornice fascia (CarvedStone).
		b.carvedStone.addOrientedBox(mprtcVec3{mid.x, mid.y, pedZFront + 0.04}, ux, uy, uz, slopeLen, rakeThick, 0.42)
		// Main pitched roof deck (RoofTile).
		b.roofTile.addOrientedBox(mprtcVec3{mid.x, mid.y + rakeThick*0.28, roofCZ}, ux, uy, uz, slopeLen, rakeThick*0.65, roofDepth)

		// Raised terracotta cover-tile ridges (imbrices) running down the roof slope.
		tileRows := 6
		for ri := 0; ri < tileRows; ri++ {
			tz := pedZBack + 0.25 + (float64(ri)+0.5)*((roofDepth-0.45)/float64(tileRows))
			if opts.Style == "ruined" && rng.float64() < 0.25 {
				continue
			}
			b.roofTile.addOrientedBox(mprtcVec3{mid.x, mid.y + rakeThick*0.72, tz}, ux, uy, uz, slopeLen*0.97, 0.07, 0.11)
		}
	}

	// Ridge cap beam along the apex.
	b.carvedStone.addBox(0, peakY+rakeThick*0.72, roofCZ, 0.34, 0.24, roofDepth+0.12)

	// 3. Apex Acroterion Ornament & Eave Corner Acroteria.
	acroBaseY := peakY + rakeThick*0.84
	acroH := math.Max(lay.h-acroBaseY, 0.26)
	acroZ := pedZFront + 0.06
	if opts.Style != "ruined" {
		// Apex plinth.
		b.carvedStone.addBox(0, acroBaseY+acroH*0.18, acroZ, 0.56, acroH*0.36, 0.36)
		// Sculpted palmette / floral fan blades at the pediment apex.
		fanCount := 5
		for fi := 0; fi < fanCount; fi++ {
			ang := -0.75 + 1.50*float64(fi)/float64(fanCount-1)
			dir := mprtcVec3{math.Sin(ang), math.Cos(ang), 0}.norm()
			sideV := mprtcVec3{math.Cos(ang), -math.Sin(ang), 0}.norm()
			bladeH := acroH * (0.64 - 0.16*math.Abs(ang))
			ctr := mprtcVec3{0, acroBaseY + acroH*0.36, acroZ}.add(dir.mul(bladeH * 0.5))
			if opts.Style == "corinthian" {
				b.metalAccent.addOrientedBox(ctr, sideV, dir, mprtcVec3{0, 0, 1}, 0.11, bladeH, 0.12)
			} else {
				b.carvedStone.addOrientedBox(ctr, sideV, dir, mprtcVec3{0, 0, 1}, 0.12, bladeH, 0.12)
			}
		}
		// Corner eave acroteria.
		for _, side := range []float64{-1, 1} {
			ex := side * (halfW - 0.18)
			ey := baseY + rakeThick*0.95
			b.carvedStone.addBox(ex, ey+0.16, acroZ, 0.30, 0.32, 0.28)
			if opts.Style == "corinthian" {
				b.metalAccent.addBox(ex, ey+0.40, acroZ, 0.18, 0.22, 0.18)
			} else {
				b.carvedStone.addBox(ex, ey+0.38, acroZ, 0.20, 0.20, 0.16)
			}
		}
	} else {
		// Broken apex acroterion stub in ruined style.
		b.carvedStone.addBox(0, acroBaseY+acroH*0.16, acroZ, 0.48, acroH*0.32, 0.32)
		b.detailAccent.addMossCluster(-0.12, acroBaseY+acroH*0.32, acroZ, 0.24, 0.10, 0.18, rng)
	}
}

// mprtcBuildStyleProps adds distinct foreground & architectural props for each style.
func mprtcBuildStyleProps(b *mprtcBuilder, opts mprtcOptions, lay mprtcLayout, rng *mprtcRNG) {
	switch opts.Style {
	case "doric":
		// Two bronze tripod braziers flanking the Greek temple entrance on the stylobate.
		brazierZ := lay.styloFrontZ - lay.colRadius*0.45
		brazierX := lay.colXs[len(lay.colXs)-1] * 0.56
		if opts.Columns == 4 {
			brazierX = lay.colXs[len(lay.colXs)-1] * 0.48
		}
		for _, side := range []float64{-1, 1} {
			mprtcBuildBronzeTripodBrazier(b, side*brazierX, lay.stepTop, brazierZ, lay.colH*0.26)
		}

	case "corinthian":
		// Two flanking bronze eagle plinths at the front stair flanks (grounded on y=0).
		plinthZ := lay.d*0.5 - lay.stepRunZ*0.55
		plinthX := lay.w*0.5 - lay.stepRunX*0.55
		for _, side := range []float64{-1, 1} {
			mprtcBuildBronzeEaglePlinth(b, side*plinthX, 0, plinthZ, lay.stepTop*2.1, side)
		}

	case "ruined":
		// Tumbled fluted column drums, fallen stone rubble blocks, corroded bronze bowl fragment, and creeping moss.
		ruinX := lay.ruinSide * lay.styloW * 0.34
		drumR := lay.colRadius * 0.94
		drumL := lay.colH * 0.22

		// Drum 1: lying tilted on the ground in front of the collapsed corner steps (floorY = 0).
		b.primaryStone.addTumbledFlutedDrum(
			ruinX+lay.ruinSide*0.25, 0, lay.d*0.5+drumR*0.65,
			drumR, drumL, rng.rangeFloat(0.25, 0.85), rng.rangeFloat(-0.12, 0.12),
			16, 0.08,
		)
		// Drum 2: resting tilted on the stylobate near the broken column base.
		b.primaryStone.addTumbledFlutedDrum(
			ruinX-lay.ruinSide*lay.colRadius*2.1, lay.stepTop, lay.frontColZ-lay.colRadius*0.35,
			drumR*0.92, drumL*0.85, rng.rangeFloat(1.1, 1.8), rng.rangeFloat(-0.08, 0.10),
			16, 0.08,
		)

		// Fallen rubble blocks around the collapsed corner.
		for ri := 0; ri < 5; ri++ {
			rx := ruinX + rng.rangeFloat(-1.4, 1.4)
			rz := lay.d*0.5 + rng.rangeFloat(-0.4, 0.85)
			bw := rng.rangeFloat(0.28, 0.62)
			bh := rng.rangeFloat(0.22, 0.44)
			bd := rng.rangeFloat(0.26, 0.56)
			baseY := 0.0
			if rz < lay.d*0.5-lay.stepRunZ*1.5 {
				baseY = lay.stepTop
			}
			b.baseStone.addBox(rx, baseY+bh*0.5, rz, bw, bh, bd)
		}

		// Corroded verdigris bronze offering bowl tipped on the intact side of the steps.
		bowlX := -lay.ruinSide * lay.styloW * 0.26
		bowlZ := lay.styloFrontZ + lay.stepRunZ*0.55
		bowlY := lay.stepH * 2.0
		bowlRings := []mprtcRing{
			{y: bowlY, r: 0.16},
			{y: bowlY + 0.12, r: 0.30},
			{y: bowlY + 0.24, r: 0.36},
			{y: bowlY + 0.28, r: 0.32},
		}
		b.metalAccent.addFlutedLathe(bowlX, bowlZ, bowlRings, 8, 0, true, true)

		// Creeping moss patches on the steps, stylobate cracks, and beside tumbled drums.
		mossSpots := [][3]float64{
			{ruinX, lay.stepTop, lay.frontColZ + lay.colRadius*0.9},
			{ruinX * 0.45, lay.stepH * 2.0, lay.d*0.5 - lay.stepRunZ*1.35},
			{-ruinX * 0.62, lay.stepH, lay.d*0.5 - lay.stepRunZ*0.45},
			{ruinX + lay.ruinSide*0.4, 0, lay.d*0.5 + 0.28},
		}
		for _, ms := range mossSpots {
			b.detailAccent.addMossCluster(ms[0], ms[1], ms[2], 0.48, 0.14, 0.36, rng)
		}
	}
}

// mprtcBuildBronzeTripodBrazier builds a Greek bronze tripod brazier with 3 legs, cross-ring, fire bowl, and ember core.
func mprtcBuildBronzeTripodBrazier(b *mprtcBuilder, cx, baseY, cz, height float64) {
	if height < 0.7 {
		height = 0.7
	}
	footR := height * 0.26
	bowlR := height * 0.28
	bowlY := baseY + height*0.72

	// Three splayed bronze tripod legs with lion-paw foot pads.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		fx := cx + math.Cos(ang)*footR
		fz := cz + math.Sin(ang)*footR
		tx := cx + math.Cos(ang)*bowlR*0.62
		tz := cz + math.Sin(ang)*bowlR*0.62

		// Foot pad.
		b.metalAccent.addBox(fx, baseY+0.03, fz, 0.11, 0.06, 0.11)

		// Slanted leg strut.
		p0 := mprtcVec3{fx, baseY + 0.04, fz}
		p1 := mprtcVec3{tx, bowlY, tz}
		legVec := p1.sub(p0)
		uy := legVec.norm()
		ux := mprtcVec3{-math.Sin(ang), 0, math.Cos(ang)}.norm()
		uz := ux.cross(uy).norm()
		b.metalAccent.addOrientedBox(p0.add(p1).mul(0.5), ux, uy, uz, 0.055, legVec.len(), 0.055)
	}

	// Mid-height bracing ring.
	braceY := baseY + height*0.36
	braceR := footR * 0.80
	b.metalAccent.addCylinder(cx, cz, braceY-0.025, braceY+0.025, braceR, braceR, 12, true, true)

	// Flared bronze fire basin.
	bowlRings := []mprtcRing{
		{y: bowlY - height*0.04, r: bowlR * 0.52},
		{y: bowlY + height*0.08, r: bowlR * 0.92},
		{y: bowlY + height*0.20, r: bowlR * 1.06},
		{y: bowlY + height*0.24, r: bowlR * 0.96},
	}
	b.metalAccent.addFlutedLathe(cx, cz, bowlRings, 12, 0, true, true)

	// Glowing ember mound inside the fire bowl.
	mprtcAddFacetedDome(&b.detailAccent, cx, bowlY+height*0.18, cz, bowlR*0.76, height*0.14, bowlR*0.76, 10)
}

// mprtcBuildBronzeEaglePlinth builds a Roman stepped marble/porphyry pedestal topped with a perched bronze aquila eagle.
func mprtcBuildBronzeEaglePlinth(b *mprtcBuilder, cx, baseY, cz, plinthH, side float64) {
	if plinthH < 1.2 {
		plinthH = 1.2
	}
	w := plinthH * 0.52
	// Stepped marble plinth base, die, porphyry panel, and molded cap.
	b.baseStone.addBox(cx, baseY+plinthH*0.10, cz, w*1.26, plinthH*0.20, w*1.26)
	b.primaryStone.addBox(cx, baseY+plinthH*0.52, cz, w, plinthH*0.64, w)
	b.detailAccent.addBox(cx, baseY+plinthH*0.52, cz+w*0.51, w*0.68, plinthH*0.44, 0.04)
	b.detailAccent.addBox(cx+side*(w*0.51), baseY+plinthH*0.52, cz, 0.04, plinthH*0.44, w*0.68)
	b.carvedStone.addBox(cx, baseY+plinthH*0.92, cz, w*1.22, plinthH*0.16, w*1.22)

	// Perched bronze Roman aquila eagle atop the plinth.
	eBaseY := baseY + plinthH
	eScale := w * 0.88
	// Orb & talon perch.
	b.metalAccent.addCylinder(cx, cz, eBaseY, eBaseY+eScale*0.18, eScale*0.26, eScale*0.22, 10, true, true)
	// Upright sculpted eagle torso.
	b.metalAccent.addOrientedBox(
		mprtcVec3{cx, eBaseY + eScale*0.48, cz},
		mprtcVec3{1, 0, 0},
		mprtcVec3{0, 0.94, 0.34}.norm(),
		mprtcVec3{0, -0.34, 0.94}.norm(),
		eScale*0.34, eScale*0.56, eScale*0.28,
	)
	// Eagle head & hooked beak facing forward (+Z).
	b.metalAccent.addBox(cx, eBaseY+eScale*0.84, cz+eScale*0.12, eScale*0.22, eScale*0.22, eScale*0.26)
	b.metalAccent.addBox(cx, eBaseY+eScale*0.80, cz+eScale*0.28, eScale*0.10, eScale*0.10, eScale*0.14)

	// Outspread layered bronze wings.
	for _, ws := range []float64{-1, 1} {
		wDir := mprtcVec3{ws * 0.84, 0.54, -0.10}.norm()
		wUp := mprtcVec3{-ws * 0.54, 0.84, 0}.norm()
		wFwd := wDir.cross(wUp).norm()
		wCtr := mprtcVec3{cx + ws*eScale*0.46, eBaseY + eScale*0.66, cz - eScale*0.06}
		b.metalAccent.addOrientedBox(wCtr, wDir, wUp, wFwd, eScale*0.74, eScale*0.34, eScale*0.09)
		// Outer pinion feathers tip.
		tipCtr := wCtr.add(wDir.mul(eScale * 0.38)).add(wUp.mul(eScale * 0.08))
		b.metalAccent.addOrientedBox(tipCtr, wDir, wUp, wFwd, eScale*0.36, eScale*0.20, eScale*0.07)
	}
}

func mprtcCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mprtcWriteGLB(outPath string, opts mprtcOptions) (mprtcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprtcReport{}, errors.New("gen mesh portico: output path is required")
	}

	built, rep, err := mprtcBuild(opts)
	if err != nil {
		return mprtcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprtcReport{}, fmt.Errorf("gen mesh portico: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprtcReport{}, fmt.Errorf("gen mesh portico: mkdir: %w", err)
	}
	if err := mprtcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprtcReport{}, fmt.Errorf("gen mesh portico: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mprtcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshportico-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
