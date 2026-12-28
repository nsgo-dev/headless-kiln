package meshcai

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcrnCairnDefaultStyle = "trail"
	mcrnCairnDefaultMoss  = 0.45
	mcrnCairnDefaultSeed  = int64(1)
	mcrnCairnMinDim       = 0.2
	mcrnCairnMaxDim       = 50.0
)

var MeshcairnCommand = &clikit.Command{
	Name:    "meshcairn",
	Summary: "Generate procedural mountain trail stacked rock cairn, Inuit inukshuk landmark, and Nordic burial mound cairn GLBs (trail, inukshuk, burial)",
	Define:  mcrnCairnDefine,
}

type mcrnCairnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Moss   float64
	Glow   bool
	Seed   int64
}

type mcrnCairnReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Moss       float64    `json:"moss"`
	Glow       bool       `json:"glow"`
	Seed       int64      `json:"seed"`
	StoneCount int        `json:"stoneCount"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mcrnCairnResult struct {
	clikit.Result
	mcrnCairnReport
}

func mcrnCairnDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "inukshuk":
		return 1.8, 1.0, 2.1
	case "burial":
		return 2.8, 2.8, 2.4
	default: // trail
		return 1.4, 1.4, 1.65
	}
}

func mcrnCairnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		moss    float64
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrnCairnDefaultStyle, "cairn `style`: trail, inukshuk, or burial")
	fs.Float64Var(&width, "width", 0, "footprint `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "footprint `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall landmark `height` along Y in meters (0 uses style default)")
	fs.Float64Var(&moss, "moss", mcrnCairnDefaultMoss, "moss and lichen coverage `factor` in [0, 1]")
	fs.BoolVar(&glow, "lit", false, "enable subtle emissive carved rune accents")
	fs.Int64Var(&seed, "seed", mcrnCairnDefaultSeed, "deterministic PRNG `seed` for rock displacement, stacking jitter, and scatter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cairn takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cairn needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "trail", "inukshuk", "burial":
		default:
			return clikit.Usagef("-style must be trail, inukshuk, or burial, got %q", style)
		}

		defW, defD, defH := mcrnCairnDefaultDims(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mcrnCairnMinDim || width > mcrnCairnMaxDim {
			return clikit.Usagef("-width must be finite and in [%v, %v], got %v", mcrnCairnMinDim, mcrnCairnMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mcrnCairnMinDim || depth > mcrnCairnMaxDim {
			return clikit.Usagef("-depth must be finite and in [%v, %v], got %v", mcrnCairnMinDim, mcrnCairnMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mcrnCairnMinDim || height > mcrnCairnMaxDim {
			return clikit.Usagef("-height must be finite and in [%v, %v], got %v", mcrnCairnMinDim, mcrnCairnMaxDim, height)
		}
		if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < 0 || moss > 1 {
			return clikit.Usagef("-moss must be finite and in [0, 1], got %v", moss)
		}

		opts := mcrnCairnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Moss:   moss,
			Glow:   glow,
			Seed:   seed,
		}

		built, rep, err := mcrnCairnBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh cairn: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh cairn: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh cairn: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mcrnCairnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcairn"},
			mcrnCairnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, stones=%d, moss=%.2f, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.StoneCount, rep.Moss, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mcrnCairnRNG is a deterministic xorshift64* PRNG.
type mcrnCairnRNG struct {
	state uint64
}

func mcrnCairnNewRNG(seed int64) *mcrnCairnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrnCairnRNG{state: s}
}

func (r *mcrnCairnRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mcrnCairnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mcrnCairnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcrnCairnVec3 struct {
	X, Y, Z float64
}

func (v mcrnCairnVec3) add(o mcrnCairnVec3) mcrnCairnVec3 {
	return mcrnCairnVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z}
}

func (v mcrnCairnVec3) sub(o mcrnCairnVec3) mcrnCairnVec3 {
	return mcrnCairnVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

func (v mcrnCairnVec3) scale(s float64) mcrnCairnVec3 {
	return mcrnCairnVec3{v.X * s, v.Y * s, v.Z * s}
}

func (v mcrnCairnVec3) cross(o mcrnCairnVec3) mcrnCairnVec3 {
	return mcrnCairnVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

func (v mcrnCairnVec3) len() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

func (v mcrnCairnVec3) norm() mcrnCairnVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcrnCairnVec3{0, 1, 0}
	}
	return mcrnCairnVec3{v.X / l, v.Y / l, v.Z / l}
}

func (v mcrnCairnVec3) rotX(a float64) mcrnCairnVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mcrnCairnVec3{v.X, v.Y*c - v.Z*s, v.Y*s + v.Z*c}
}

func (v mcrnCairnVec3) rotY(a float64) mcrnCairnVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mcrnCairnVec3{v.X*c + v.Z*s, v.Y, -v.X*s + v.Z*c}
}

func (v mcrnCairnVec3) rotZ(a float64) mcrnCairnVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mcrnCairnVec3{v.X*c - v.Y*s, v.X*s + v.Y*c, v.Z}
}

func (v mcrnCairnVec3) rotEuler(rx, ry, rz float64) mcrnCairnVec3 {
	return v.rotZ(rz).rotX(rx).rotY(ry)
}

// mcrnCairnMeshBuf accumulates geometry for a single PBR material submesh.
type mcrnCairnMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mcrnCairnMeshBuf) addVertex(p, n mcrnCairnVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	nn := n.norm()
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mcrnCairnMeshBuf) addTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

func (b *mcrnCairnMeshBuf) addQuad(v0, v1, v2, v3 uint32) {
	b.indices = append(b.indices, v0, v1, v2, v0, v2, v3)
}

// mcrnCairnAddRock appends a closed, organically deformed boulder, cobble, or flattened
// river/mountain stone with smooth face-averaged unit normals and spherical UVs.
func mcrnCairnAddRock(
	b *mcrnCairnMeshBuf,
	center mcrnCairnVec3,
	rx, ry, rz float64,
	flatness float64,
	roughness float64,
	rotX, rotY, rotZ float64,
	segU, segV int,
	rng *mcrnCairnRNG,
) {
	if segU < 6 {
		segU = 6
	}
	if segV < 4 {
		segV = 4
	}

	// Deterministic harmonic phase offsets for organic faceted displacement.
	p1 := rng.rangeF(0, 2*math.Pi)
	p2 := rng.rangeF(0, 2*math.Pi)
	p3 := rng.rangeF(0, 2*math.Pi)
	p4 := rng.rangeF(0, 2*math.Pi)
	p5 := rng.rangeF(0, 2*math.Pi)
	p6 := rng.rangeF(0, 2*math.Pi)

	cols := segU + 1
	rows := segV + 1
	grid := make([]mcrnCairnVec3, rows*cols)
	uvs := make([][2]float64, rows*cols)

	for iv := 0; iv <= segV; iv++ {
		v := float64(iv) / float64(segV)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)

		for iu := 0; iu <= segU; iu++ {
			u := float64(iu) / float64(segU)
			theta := u * 2 * math.Pi
			if iu == segU {
				theta = 0 // guarantee seamless wrap at seam
			}
			dx := sinP * math.Cos(theta)
			dy := cosP
			dz := sinP * math.Sin(theta)

			// Multi-octave 3D harmonic noise for realistic geological faceting.
			n1 := math.Sin(dx*2.3+p1) * math.Cos(dy*2.1+p2) * math.Sin(dz*2.5+p3)
			n2 := math.Sin(dx*4.7+dz*3.9+p4) * math.Cos(dy*4.3-dx*3.1+p5)
			n3 := math.Cos(dx*7.1 - dy*6.3 + dz*5.9 + p6)
			disp := 1.0 + roughness*(0.52*n1+0.30*n2+0.18*n3)
			if disp < 0.55 {
				disp = 0.55
			}

			// Superquadric-like flattening on top/bottom so stacked rocks seat plausibly.
			yVal := dy
			if flatness > 0 {
				sign := 1.0
				if yVal < 0 {
					sign = -1.0
				}
				absY := math.Abs(yVal)
				yFlat := sign * math.Pow(absY, 1.0-0.55*flatness)
				// Also gently compress extreme poles into flat bedding planes.
				if absY > 0.72 {
					excess := absY - 0.72
					yFlat = sign * (math.Pow(0.72, 1.0-0.55*flatness) + excess*(1.0-0.70*flatness))
				}
				yVal = yFlat
			}

			local := mcrnCairnVec3{
				X: dx * rx * disp,
				Y: yVal * ry * (1.0 + 0.45*(disp-1.0)),
				Z: dz * rz * disp,
			}
			world := local.rotEuler(rotX, rotY, rotZ).add(center)
			idx := iv*cols + iu
			grid[idx] = world
			uvs[idx] = [2]float64{u, v}
		}
	}

	// Accumulate outward-facing area-weighted vertex normals.
	accNorm := make([]mcrnCairnVec3, rows*cols)
	tris := make([][3]int, 0, segU*segV*2)
	for iv := 0; iv < segV; iv++ {
		for iu := 0; iu < segU; iu++ {
			a := iv*cols + iu
			bIdx := (iv+1)*cols + iu
			c := (iv+1)*cols + (iu + 1)
			d := iv*cols + (iu + 1)

			if iv > 0 {
				tris = append(tris, [3]int{a, d, bIdx})
			}
			if iv < segV-1 {
				tris = append(tris, [3]int{bIdx, d, c})
			}
		}
	}

	for _, t := range tris {
		p0, p1v, p2v := grid[t[0]], grid[t[1]], grid[t[2]]
		fn := p1v.sub(p0).cross(p2v.sub(p0))
		if fn.len() < 1e-12 {
			continue
		}
		accNorm[t[0]] = accNorm[t[0]].add(fn)
		accNorm[t[1]] = accNorm[t[1]].add(fn)
		accNorm[t[2]] = accNorm[t[2]].add(fn)
	}

	// Stitch seam normals so iu == 0 and iu == segU share smooth shading.
	for iv := 0; iv <= segV; iv++ {
		left := iv * cols
		right := iv*cols + segU
		sum := accNorm[left].add(accNorm[right])
		accNorm[left] = sum
		accNorm[right] = sum
	}
	// Stitch pole normals.
	var topSum, botSum mcrnCairnVec3
	for iu := 0; iu <= segU; iu++ {
		topSum = topSum.add(accNorm[iu])
		botSum = botSum.add(accNorm[segV*cols+iu])
	}
	for iu := 0; iu <= segU; iu++ {
		accNorm[iu] = topSum
		accNorm[segV*cols+iu] = botSum
	}

	base := uint32(len(b.positions))
	for i := range grid {
		n := accNorm[i]
		if n.len() < 1e-10 {
			n = grid[i].sub(center)
		}
		b.addVertex(grid[i], n, uvs[i][0], uvs[i][1])
	}
	for _, t := range tris {
		b.addTri(base+uint32(t[0]), base+uint32(t[1]), base+uint32(t[2]))
	}
}

// mcrnCairnAddSlab appends a cleaved, organically roughened flat slate or standing-stone
// slab with beveled top/bottom edges. Dimensions are full width (sx), height (sy), depth (sz).
func mcrnCairnAddSlab(
	b *mcrnCairnMeshBuf,
	center mcrnCairnVec3,
	sx, sy, sz float64,
	taperTop float64,
	roughness float64,
	rotX, rotY, rotZ float64,
	rng *mcrnCairnRNG,
) {
	p1 := rng.rangeF(0, 2*math.Pi)
	p2 := rng.rangeF(0, 2*math.Pi)
	p3 := rng.rangeF(0, 2*math.Pi)

	// 5 vertical profile levels: bottom cap, lower bevel, mid, upper bevel, top cap.
	type ringSpec struct {
		yFrac  float64
		rScale float64
		vCoord float64
	}
	rings := []ringSpec{
		{-0.50, 0.84, 0.00},
		{-0.40, 1.00, 0.14},
		{0.00, 1.02, 0.50},
		{0.40, 1.00 - 0.85*taperTop, 0.86},
		{0.50, 0.84 * (1.0 - taperTop), 1.00},
	}
	segs := 12

	ringVerts := make([][]mcrnCairnVec3, len(rings))
	for ri, rs := range rings {
		ringVerts[ri] = make([]mcrnCairnVec3, segs)
		y := rs.yFrac * sy
		for si := 0; si < segs; si++ {
			a := float64(si) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			// Superellipse cross-section for cleaved rectangular-ish slab silhouette.
			sxDir := mcrnCairnSignedPow(ca, 0.55)
			szDir := mcrnCairnSignedPow(sa, 0.55)

			noise := 1.0 + roughness*(0.6*math.Sin(a*3.0+p1+rs.yFrac*2.5)+0.4*math.Cos(a*5.0+p2-rs.yFrac*3.2))
			x := sxDir * 0.5 * sx * rs.rScale * noise
			z := szDir * 0.5 * sz * rs.rScale * noise
			yJitter := y + roughness*sy*0.04*math.Sin(a*2.0+p3)
			local := mcrnCairnVec3{X: x, Y: yJitter, Z: z}
			ringVerts[ri][si] = local.rotEuler(rotX, rotY, rotZ).add(center)
		}
	}

	// Emit side quads with per-quad flat/beveled normals for crisp cleaved-stone look.
	for ri := 0; ri < len(rings)-1; ri++ {
		v0 := rings[ri].vCoord
		v1 := rings[ri+1].vCoord
		for si := 0; si < segs; si++ {
			next := (si + 1) % segs
			p00 := ringVerts[ri][si]
			p10 := ringVerts[ri][next]
			p11 := ringVerts[ri+1][next]
			p01 := ringVerts[ri+1][si]
			n := p01.sub(p00).cross(p10.sub(p00)).norm()
			u0 := float64(si) / float64(segs)
			u1 := float64(si+1) / float64(segs)

			i0 := b.addVertex(p00, n, u0, v0)
			i1 := b.addVertex(p01, n, u0, v1)
			i2 := b.addVertex(p11, n, u1, v1)
			i3 := b.addVertex(p10, n, u1, v0)
			b.addQuad(i0, i1, i2, i3)
		}
	}

	// Bottom cap.
	botCenter := mcrnCairnVec3{0, -0.5 * sy, 0}.rotEuler(rotX, rotY, rotZ).add(center)
	botNorm := mcrnCairnVec3{0, -1, 0}.rotEuler(rotX, rotY, rotZ).norm()
	bcIdx := b.addVertex(botCenter, botNorm, 0.5, 0.5)
	for si := 0; si < segs; si++ {
		next := (si + 1) % segs
		a := float64(si) / float64(segs) * 2 * math.Pi
		an := float64(next) / float64(segs) * 2 * math.Pi
		i0 := b.addVertex(ringVerts[0][si], botNorm, 0.5+0.4*math.Cos(a), 0.5+0.4*math.Sin(a))
		i1 := b.addVertex(ringVerts[0][next], botNorm, 0.5+0.4*math.Cos(an), 0.5+0.4*math.Sin(an))
		b.addTri(bcIdx, i0, i1)
	}

	// Top cap.
	topIdx := len(rings) - 1
	topCenter := mcrnCairnVec3{0, 0.5 * sy, 0}.rotEuler(rotX, rotY, rotZ).add(center)
	topNorm := mcrnCairnVec3{0, 1, 0}.rotEuler(rotX, rotY, rotZ).norm()
	tcIdx := b.addVertex(topCenter, topNorm, 0.5, 0.5)
	for si := 0; si < segs; si++ {
		next := (si + 1) % segs
		a := float64(si) / float64(segs) * 2 * math.Pi
		an := float64(next) / float64(segs) * 2 * math.Pi
		i0 := b.addVertex(ringVerts[topIdx][si], topNorm, 0.5+0.4*math.Cos(a), 0.5+0.4*math.Sin(a))
		i1 := b.addVertex(ringVerts[topIdx][next], topNorm, 0.5+0.4*math.Cos(an), 0.5+0.4*math.Sin(an))
		b.addTri(tcIdx, i1, i0)
	}
}

func mcrnCairnSignedPow(x, p float64) float64 {
	if x < 0 {
		return -math.Pow(-x, p)
	}
	return math.Pow(x, p)
}

// mcrnCairnAddBox appends a closed oriented box with outward face normals and clean UVs.
func mcrnCairnAddBox(
	b *mcrnCairnMeshBuf,
	center mcrnCairnVec3,
	sx, sy, sz float64,
	rotX, rotY, rotZ float64,
) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xform := func(x, y, z float64) mcrnCairnVec3 {
		return mcrnCairnVec3{x, y, z}.rotEuler(rotX, rotY, rotZ).add(center)
	}
	xformN := func(x, y, z float64) mcrnCairnVec3 {
		return mcrnCairnVec3{x, y, z}.rotEuler(rotX, rotY, rotZ).norm()
	}

	type face struct {
		pts [4]mcrnCairnVec3
		n   mcrnCairnVec3
	}
	faces := []face{
		// +Z front
		{[4]mcrnCairnVec3{xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz)}, xformN(0, 0, 1)},
		// -Z back
		{[4]mcrnCairnVec3{xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz)}, xformN(0, 0, -1)},
		// +X right
		{[4]mcrnCairnVec3{xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz)}, xformN(1, 0, 0)},
		// -X left
		{[4]mcrnCairnVec3{xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz)}, xformN(-1, 0, 0)},
		// +Y top
		{[4]mcrnCairnVec3{xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz)}, xformN(0, 1, 0)},
		// -Y bottom
		{[4]mcrnCairnVec3{xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz)}, xformN(0, -1, 0)},
	}

	for _, f := range faces {
		i0 := b.addVertex(f.pts[0], f.n, 0, 0)
		i1 := b.addVertex(f.pts[1], f.n, 1, 0)
		i2 := b.addVertex(f.pts[2], f.n, 1, 1)
		i3 := b.addVertex(f.pts[3], f.n, 0, 1)
		b.addQuad(i0, i1, i2, i3)
	}
}

// mcrnCairnAddCylinder appends a closed tapered cylinder/frustum oriented by Euler angles.
func mcrnCairnAddCylinder(
	b *mcrnCairnMeshBuf,
	center mcrnCairnVec3,
	rBot, rTop, length float64,
	segs int,
	rotX, rotY, rotZ float64,
) {
	if segs < 6 {
		segs = 6
	}
	hy := length * 0.5
	slopeY := (rBot - rTop) / math.Max(length, 1e-6)

	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mcrnCairnVec3{c0 * rBot, -hy, s0 * rBot}.rotEuler(rotX, rotY, rotZ).add(center)
		p10 := mcrnCairnVec3{c1 * rBot, -hy, s1 * rBot}.rotEuler(rotX, rotY, rotZ).add(center)
		p11 := mcrnCairnVec3{c1 * rTop, hy, s1 * rTop}.rotEuler(rotX, rotY, rotZ).add(center)
		p01 := mcrnCairnVec3{c0 * rTop, hy, s0 * rTop}.rotEuler(rotX, rotY, rotZ).add(center)

		n0 := mcrnCairnVec3{c0, slopeY, s0}.rotEuler(rotX, rotY, rotZ).norm()
		n1 := mcrnCairnVec3{c1, slopeY, s1}.rotEuler(rotX, rotY, rotZ).norm()
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := b.addVertex(p00, n0, u0, 0)
		i1 := b.addVertex(p01, n0, u0, 1)
		i2 := b.addVertex(p11, n1, u1, 1)
		i3 := b.addVertex(p10, n1, u1, 0)
		b.addQuad(i0, i1, i2, i3)
	}

	// Bottom cap.
	if rBot > 1e-5 {
		botN := mcrnCairnVec3{0, -1, 0}.rotEuler(rotX, rotY, rotZ).norm()
		bc := b.addVertex(mcrnCairnVec3{0, -hy, 0}.rotEuler(rotX, rotY, rotZ).add(center), botN, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := mcrnCairnVec3{math.Cos(a0) * rBot, -hy, math.Sin(a0) * rBot}.rotEuler(rotX, rotY, rotZ).add(center)
			p1 := mcrnCairnVec3{math.Cos(a1) * rBot, -hy, math.Sin(a1) * rBot}.rotEuler(rotX, rotY, rotZ).add(center)
			v0 := b.addVertex(p0, botN, 0.5+0.4*math.Cos(a0), 0.5+0.4*math.Sin(a0))
			v1 := b.addVertex(p1, botN, 0.5+0.4*math.Cos(a1), 0.5+0.4*math.Sin(a1))
			b.addTri(bc, v0, v1)
		}
	}

	// Top cap.
	if rTop > 1e-5 {
		topN := mcrnCairnVec3{0, 1, 0}.rotEuler(rotX, rotY, rotZ).norm()
		tc := b.addVertex(mcrnCairnVec3{0, hy, 0}.rotEuler(rotX, rotY, rotZ).add(center), topN, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			p0 := mcrnCairnVec3{math.Cos(a0) * rTop, hy, math.Sin(a0) * rTop}.rotEuler(rotX, rotY, rotZ).add(center)
			p1 := mcrnCairnVec3{math.Cos(a1) * rTop, hy, math.Sin(a1) * rTop}.rotEuler(rotX, rotY, rotZ).add(center)
			v0 := b.addVertex(p0, topN, 0.5+0.4*math.Cos(a0), 0.5+0.4*math.Sin(a0))
			v1 := b.addVertex(p1, topN, 0.5+0.4*math.Cos(a1), 0.5+0.4*math.Sin(a1))
			b.addTri(tc, v1, v0)
		}
	}
}

// mcrnCairnAddMossTuft appends a cluster of 2-3 low organic moss pillows.
func mcrnCairnAddMossTuft(b *mcrnCairnMeshBuf, center mcrnCairnVec3, radius float64, rng *mcrnCairnRNG) {
	lobes := 2 + int(rng.nextUint64()%2)
	for i := 0; i < lobes; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		dist := rng.rangeF(0, radius*0.45)
		c := center.add(mcrnCairnVec3{math.Cos(ang) * dist, rng.rangeF(-0.01, 0.015), math.Sin(ang) * dist})
		rx := radius * rng.rangeF(0.65, 1.05)
		ry := radius * rng.rangeF(0.28, 0.45)
		rz := radius * rng.rangeF(0.65, 1.05)
		mcrnCairnAddRock(b, c, rx, ry, rz, 0.35, 0.16, rng.rangeF(-0.1, 0.1), rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.1, 0.1), 8, 5, rng)
	}
}

// mcrnCairnAddRuneGlyph carves an Elder Futhark-inspired geometric rune cluster onto a plane
// centered at origin with normal along +Z, then transformed by Euler angles and translation.
func mcrnCairnAddRuneGlyph(
	b *mcrnCairnMeshBuf,
	center mcrnCairnVec3,
	scale float64,
	rotX, rotY, rotZ float64,
) {
	// Each stroke is {cx, cy, len, thickness, angleZ} in local glyph space.
	strokes := [][5]float64{
		// Central vertical stave (Isa / Ansuz spine)
		{0.0, 0.0, 1.00, 0.075, 0.0},
		// Upper right diagonal branch (Fehu/Ansuz)
		{0.18, 0.28, 0.42, 0.068, -0.62},
		// Mid right diagonal branch
		{0.18, 0.02, 0.40, 0.068, -0.62},
		// Upper left fork (Algiz accent)
		{-0.18, 0.25, 0.38, 0.068, 0.65},
		// Lower diamond/chevron framing (Othala base)
		{-0.16, -0.26, 0.36, 0.065, -0.58},
		{0.16, -0.26, 0.36, 0.065, 0.58},
	}

	depth := 0.045 * scale
	for _, st := range strokes {
		localPos := mcrnCairnVec3{st[0] * scale, st[1] * scale, 0}.rotEuler(rotX, rotY, rotZ).add(center)
		// Combine local stroke Z rotation with parent orientation.
		hx := st[3] * scale * 0.5
		hy := st[2] * scale * 0.5
		hz := depth * 0.5
		ca, sa := math.Cos(st[4]), math.Sin(st[4])

		rotStroke := func(x, y, z float64) mcrnCairnVec3 {
			rx := x*ca - y*sa
			ry := x*sa + y*ca
			return mcrnCairnVec3{rx, ry, z}.rotEuler(rotX, rotY, rotZ).add(localPos)
		}
		rotStrokeN := func(x, y, z float64) mcrnCairnVec3 {
			rx := x*ca - y*sa
			ry := x*sa + y*ca
			return mcrnCairnVec3{rx, ry, z}.rotEuler(rotX, rotY, rotZ).norm()
		}

		type face struct {
			pts [4]mcrnCairnVec3
			n   mcrnCairnVec3
		}
		faces := []face{
			{[4]mcrnCairnVec3{rotStroke(-hx, -hy, hz), rotStroke(hx, -hy, hz), rotStroke(hx, hy, hz), rotStroke(-hx, hy, hz)}, rotStrokeN(0, 0, 1)},
			{[4]mcrnCairnVec3{rotStroke(hx, -hy, -hz), rotStroke(-hx, -hy, -hz), rotStroke(-hx, hy, -hz), rotStroke(hx, hy, -hz)}, rotStrokeN(0, 0, -1)},
			{[4]mcrnCairnVec3{rotStroke(hx, -hy, hz), rotStroke(hx, -hy, -hz), rotStroke(hx, hy, -hz), rotStroke(hx, hy, hz)}, rotStrokeN(1, 0, 0)},
			{[4]mcrnCairnVec3{rotStroke(-hx, -hy, -hz), rotStroke(-hx, -hy, hz), rotStroke(-hx, hy, hz), rotStroke(-hx, hy, -hz)}, rotStrokeN(-1, 0, 0)},
			{[4]mcrnCairnVec3{rotStroke(-hx, hy, hz), rotStroke(hx, hy, hz), rotStroke(hx, hy, -hz), rotStroke(-hx, hy, -hz)}, rotStrokeN(0, 1, 0)},
			{[4]mcrnCairnVec3{rotStroke(-hx, -hy, -hz), rotStroke(hx, -hy, -hz), rotStroke(hx, -hy, hz), rotStroke(-hx, -hy, hz)}, rotStrokeN(0, -1, 0)},
		}
		for _, f := range faces {
			i0 := b.addVertex(f.pts[0], f.n, 0, 0)
			i1 := b.addVertex(f.pts[1], f.n, 1, 0)
			i2 := b.addVertex(f.pts[2], f.n, 1, 1)
			i3 := b.addVertex(f.pts[3], f.n, 0, 1)
			b.addQuad(i0, i1, i2, i3)
		}
	}
}

type mcrnCairnBuilder struct {
	granite mcrnCairnMeshBuf
	slate   mcrnCairnMeshBuf
	moss    mcrnCairnMeshBuf
	wood    mcrnCairnMeshBuf
	bronze  mcrnCairnMeshBuf
	runeMat mcrnCairnMeshBuf
	stones  int
}

func (b *mcrnCairnBuilder) pickStoneBuf(mossFactor, slateBias float64, rng *mcrnCairnRNG) *mcrnCairnMeshBuf {
	r := rng.float64()
	if mossFactor > 0 && r < mossFactor*0.38 {
		return &b.moss
	}
	if r < mossFactor*0.38+slateBias {
		return &b.slate
	}
	return &b.granite
}

// mcrnCairnBuildTrail builds an alpine hiking trail stacked rock cairn:
// a stabilizing collar of base boulders, a tapering balanced vertical stack of
// flattened river/mountain stones, crevice moss tufts, and a weathered wooden
// trail-marker post tucked alongside with a directional blaze plank.
func mcrnCairnBuildTrail(b *mcrnCairnBuilder, opts mcrnCairnOptions, rng *mcrnCairnRNG) {
	// 1. Ring of 8 base boulders anchoring the cairn on the alpine ground.
	baseCount := 8
	baseRingR := 0.44
	for i := 0; i < baseCount; i++ {
		ang := float64(i)/float64(baseCount)*2*math.Pi + rng.rangeF(-0.18, 0.18)
		rad := baseRingR * rng.rangeF(0.84, 1.14)
		rx := rng.rangeF(0.18, 0.27)
		ry := rng.rangeF(0.11, 0.17)
		rz := rng.rangeF(0.16, 0.24)
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad
		cy := ry * 0.78

		buf := b.pickStoneBuf(opts.Moss, 0.25, rng)
		mcrnCairnAddRock(buf, mcrnCairnVec3{cx, cy, cz}, rx, ry, rz, 0.42, 0.18,
			rng.rangeF(-0.12, 0.12), rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.12, 0.12), 12, 8, rng)
		b.stones++

		// Moss tufts tucked into crevices between base boulders.
		if opts.Moss > 0 && rng.float64() < opts.Moss*0.95 {
			mAng := ang + math.Pi/float64(baseCount)
			mRad := rad * rng.rangeF(0.75, 1.02)
			mcrnCairnAddMossTuft(&b.moss, mcrnCairnVec3{math.Cos(mAng) * mRad, 0.04, math.Sin(mAng) * mRad}, rng.rangeF(0.06, 0.11), rng)
		}
	}

	// Secondary scatter of 5 small chinking cobbles around the collar.
	for i := 0; i < 5; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(0.48, 0.66)
		rx := rng.rangeF(0.08, 0.13)
		ry := rng.rangeF(0.05, 0.08)
		rz := rng.rangeF(0.07, 0.12)
		buf := b.pickStoneBuf(opts.Moss, 0.30, rng)
		mcrnCairnAddRock(buf, mcrnCairnVec3{math.Cos(ang) * rad, ry * 0.72, math.Sin(ang) * rad}, rx, ry, rz,
			0.35, 0.20, rng.rangeF(-0.2, 0.2), rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.2, 0.2), 10, 6, rng)
		b.stones++
	}

	// 2. Central balanced vertical stack of 8 flattened organic stones tapering upward.
	stackCount := 8
	curY := 0.0
	curX, curZ := 0.0, 0.0
	var topStonePos mcrnCairnVec3
	var topStoneRX, topStoneRZ float64

	for i := 0; i < stackCount; i++ {
		t := float64(i) / float64(stackCount-1)
		// Taper radius smoothly from broad foundation slab to small crowning pebble.
		rx := 0.38 * (1.0 - 0.72*t) * rng.rangeF(0.92, 1.08)
		rz := 0.34 * (1.0 - 0.72*t) * rng.rangeF(0.92, 1.08)
		ry := (0.145 - 0.065*t) * rng.rangeF(0.90, 1.10)

		if i > 0 {
			curX += rng.rangeF(-0.024, 0.024) * (1.0 - 0.4*t)
			curZ += rng.rangeF(-0.024, 0.024) * (1.0 - 0.4*t)
		}
		cy := curY + ry*0.76
		var buf *mcrnCairnMeshBuf
		if i == 0 || i == 3 || i == 6 {
			buf = &b.granite
		} else if i == 2 || i == 5 {
			buf = &b.slate
		} else {
			buf = b.pickStoneBuf(opts.Moss*0.65, 0.25, rng)
		}

		mcrnCairnAddRock(buf, mcrnCairnVec3{curX, cy, curZ}, rx, ry, rz,
			0.68, 0.14, rng.rangeF(-0.05, 0.05), rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.05, 0.05), 14, 9, rng)
		b.stones++

		// Occasional crevice moss wedge on lower tiers.
		if opts.Moss > 0.2 && i >= 1 && i <= 3 && rng.float64() < opts.Moss {
			mAng := rng.rangeF(0, 2*math.Pi)
			mcrnCairnAddMossTuft(&b.moss, mcrnCairnVec3{curX + math.Cos(mAng)*rx*0.82, curY + 0.01, curZ + math.Sin(mAng)*rz*0.82}, 0.055, rng)
		}

		topStonePos = mcrnCairnVec3{curX, cy, curZ}
		topStoneRX = rx
		topStoneRZ = rz
		curY += ry * 1.44
	}

	// 3. Weathered wooden trail-marker post tucked alongside the cairn base.
	postAngle := 0.65 + rng.rangeF(-0.25, 0.25)
	postX := math.Cos(postAngle) * 0.44
	postZ := math.Sin(postAngle) * 0.44
	postH := 1.48
	leanX := rng.rangeF(-0.07, 0.07)
	leanZ := -0.09 + rng.rangeF(-0.03, 0.03)
	postCenter := mcrnCairnVec3{postX, postH * 0.48, postZ}

	// Main weathered timber post with subtle taper.
	mcrnCairnAddCylinder(&b.wood, postCenter, 0.048, 0.036, postH, 10, leanX, 0, leanZ)
	// Pointed weathered crown cap.
	tipPos := mcrnCairnVec3{0, postH*0.5 + 0.045, 0}.rotEuler(leanX, 0, leanZ).add(postCenter)
	mcrnCairnAddCylinder(&b.wood, tipPos, 0.036, 0.008, 0.09, 10, leanX, 0, leanZ)

	// Directional wooden trail-blaze arrow plank nailed near top of post.
	plankYaw := postAngle + math.Pi*0.45
	plankPos := mcrnCairnVec3{0, postH * 0.30, 0}.rotEuler(leanX, 0, leanZ).add(postCenter)
	plankOffset := mcrnCairnVec3{0.11, 0, 0.045}.rotY(plankYaw)
	mcrnCairnAddBox(&b.wood, plankPos.add(plankOffset), 0.38, 0.11, 0.026, leanX*0.5, plankYaw, leanZ*0.4)

	// Patinated bronze/iron mounting collars and nail rivets on post.
	bandPos1 := mcrnCairnVec3{0, postH * 0.33, 0}.rotEuler(leanX, 0, leanZ).add(postCenter)
	bandPos2 := mcrnCairnVec3{0, postH * 0.27, 0}.rotEuler(leanX, 0, leanZ).add(postCenter)
	mcrnCairnAddCylinder(&b.bronze, bandPos1, 0.041, 0.041, 0.022, 10, leanX, 0, leanZ)
	mcrnCairnAddCylinder(&b.bronze, bandPos2, 0.042, 0.042, 0.022, 10, leanX, 0, leanZ)

	// Optional subtle glowing wayfinder rune on the middle-upper stone face when -lit=true.
	if opts.Glow {
		runePos := mcrnCairnVec3{topStonePos.X, topStonePos.Y - 0.34, topStonePos.Z + math.Max(topStoneRX, topStoneRZ)*1.15}
		mcrnCairnAddRuneGlyph(&b.runeMat, runePos, 0.22, 0, 0, 0)
	}
}

// mcrnCairnBuildInukshuk builds an Arctic Inuit human-figure stone landmark:
// stabilizing footing stones, twin stacked flat-slate leg piers, broad horizontal
// shoulder lintel slab, central torso stone, outstretched directional arm stones,
// and a balanced head stone.
func mcrnCairnBuildInukshuk(b *mcrnCairnBuilder, opts mcrnCairnOptions, rng *mcrnCairnRNG) {
	legSpacing := 0.34 // half-distance from center to each leg pier

	// 1. Twin leg piers (left & right), each built from 4 stacked flat-cleaved slate/granite slabs.
	legTopY := 0.0
	for side := -1; side <= 1; side += 2 {
		lx := float64(side) * legSpacing
		curY := 0.0
		tiers := 4
		for i := 0; i < tiers; i++ {
			t := float64(i) / float64(tiers-1)
			sx := (0.42 - 0.08*t) * rng.rangeF(0.92, 1.08)
			sy := (0.21 + 0.03*rng.float64()) * rng.rangeF(0.94, 1.06)
			sz := (0.38 - 0.06*t) * rng.rangeF(0.92, 1.08)
			jx := rng.rangeF(-0.022, 0.022)
			jz := rng.rangeF(-0.022, 0.022)

			var buf *mcrnCairnMeshBuf
			if i%2 == 0 {
				buf = &b.slate
			} else {
				buf = b.pickStoneBuf(opts.Moss*0.45, 0.55, rng)
			}
			mcrnCairnAddSlab(buf, mcrnCairnVec3{lx + jx, curY + sy*0.48, jz},
				sx, sy, sz, 0.06, 0.09, rng.rangeF(-0.03, 0.03), rng.rangeF(-0.18, 0.18), rng.rangeF(-0.03, 0.03), rng)
			b.stones++
			curY += sy * 0.92
		}
		if curY > legTopY {
			legTopY = curY
		}

		// Stabilizing footing chock stones beside each leg base.
		for k := 0; k < 2; k++ {
			ang := rng.rangeF(0, 2*math.Pi)
			rad := rng.rangeF(0.22, 0.34)
			rx := rng.rangeF(0.09, 0.14)
			ry := rng.rangeF(0.06, 0.09)
			rz := rng.rangeF(0.08, 0.13)
			buf := b.pickStoneBuf(opts.Moss, 0.45, rng)
			mcrnCairnAddRock(buf, mcrnCairnVec3{lx + math.Cos(ang)*rad, ry * 0.72, math.Sin(ang) * rad},
				rx, ry, rz, 0.45, 0.18, rng.rangeF(-0.1, 0.1), rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.1, 0.1), 10, 6, rng)
			b.stones++
		}
		if opts.Moss > 0 {
			mcrnCairnAddMossTuft(&b.moss, mcrnCairnVec3{lx + float64(side)*0.18, 0.035, 0.16}, 0.07*opts.Moss+0.03, rng)
		}
	}

	// 2. Broad horizontal pelvic / lower lintel slab bridging both leg piers.
	pelvisH := 0.22
	pelvisY := legTopY + pelvisH*0.44
	mcrnCairnAddSlab(&b.slate, mcrnCairnVec3{0, pelvisY, 0},
		1.12, pelvisH, 0.42, 0.04, 0.08, rng.rangeF(-0.02, 0.02), rng.rangeF(-0.06, 0.06), rng.rangeF(-0.02, 0.02), rng)
	b.stones++

	// 3. Central torso / chest core boulder resting on the lower lintel.
	torsoH := 0.34
	torsoY := pelvisY + pelvisH*0.46 + torsoH*0.45
	mcrnCairnAddSlab(&b.granite, mcrnCairnVec3{rng.rangeF(-0.02, 0.02), torsoY, 0},
		0.72, torsoH, 0.40, 0.08, 0.10, rng.rangeF(-0.02, 0.02), rng.rangeF(-0.08, 0.08), rng.rangeF(-0.02, 0.02), rng)
	b.stones++

	// 4. Broad horizontal shoulder lintel slab spanning wide across the torso.
	shoulderH := 0.21
	shoulderY := torsoY + torsoH*0.46 + shoulderH*0.44
	mcrnCairnAddSlab(&b.slate, mcrnCairnVec3{0, shoulderY, 0},
		1.26, shoulderH, 0.38, 0.03, 0.08, rng.rangeF(-0.02, 0.02), rng.rangeF(-0.05, 0.05), rng.rangeF(-0.02, 0.02), rng)
	b.stones++

	// 5. Outstretched directional arm stones cantilevered from left & right shoulders.
	// Right arm (+X) points slightly longer as a traditional directional wayfinder.
	rightArmLen := 0.56
	mcrnCairnAddSlab(&b.granite, mcrnCairnVec3{0.62 + rightArmLen*0.36, shoulderY - 0.02, rng.rangeF(-0.02, 0.02)},
		rightArmLen, 0.16, 0.28, 0.12, 0.09, 0, rng.rangeF(-0.08, 0.08), -0.06, rng)
	b.stones++

	leftArmLen := 0.44
	mcrnCairnAddSlab(&b.granite, mcrnCairnVec3{-0.60 - leftArmLen*0.34, shoulderY - 0.01, rng.rangeF(-0.02, 0.02)},
		leftArmLen, 0.16, 0.28, 0.12, 0.09, 0, rng.rangeF(-0.08, 0.08), 0.07, rng)
	b.stones++

	// Counterweight shoulder boulders pinning the arm slabs in place.
	for side := -1; side <= 1; side += 2 {
		buf := b.pickStoneBuf(opts.Moss*0.4, 0.5, rng)
		mcrnCairnAddRock(buf, mcrnCairnVec3{float64(side) * 0.46, shoulderY + shoulderH*0.62, 0},
			0.16, 0.09, 0.15, 0.55, 0.15, 0, rng.rangeF(0, 2*math.Pi), 0, 10, 7, rng)
		b.stones++
	}

	// 6. Neck chink stone + balanced rounded head stone at the crown.
	neckY := shoulderY + shoulderH*0.52 + 0.05
	mcrnCairnAddRock(&b.slate, mcrnCairnVec3{0, neckY, 0}, 0.18, 0.07, 0.16, 0.65, 0.12, 0, rng.rangeF(0, 2*math.Pi), 0, 10, 6, rng)
	b.stones++

	headY := neckY + 0.05 + 0.21
	mcrnCairnAddRock(&b.granite, mcrnCairnVec3{rng.rangeF(-0.015, 0.015), headY, rng.rangeF(-0.015, 0.015)},
		0.24, 0.23, 0.20, 0.30, 0.14, rng.rangeF(-0.04, 0.04), rng.rangeF(-0.2, 0.2), rng.rangeF(-0.04, 0.04), 14, 10, rng)
	b.stones++

	// Optional lichen/moss patch on shoulder crevice.
	if opts.Moss > 0.25 {
		mcrnCairnAddMossTuft(&b.moss, mcrnCairnVec3{-0.22, shoulderY + shoulderH*0.48, 0.12}, 0.06, rng)
	}

	// Optional glowing wayfinder rune on the central chest stone when -lit=true.
	if opts.Glow {
		mcrnCairnAddRuneGlyph(&b.runeMat, mcrnCairnVec3{0, torsoY, 0.215}, 0.24, 0, 0, 0)
	}
}

// mcrnCairnBuildBurial builds an ancient Norse/Celtic highland dome burial mound cairn:
// a broad kerb of mossy perimeter boulders, 3 concentric dome tiers of stacked fieldstones,
// a slanted carved rune-inscribed standing stone at the crown, and a patinated bronze
// Viking sword & round shield offering resting at the base.
func mcrnCairnBuildBurial(b *mcrnCairnBuilder, opts mcrnCairnOptions, rng *mcrnCairnRNG) {
	// 1. Perimeter kerb ring of 14 substantial standing/anchored boulders.
	kerbCount := 14
	kerbR := 1.18
	for i := 0; i < kerbCount; i++ {
		ang := float64(i)/float64(kerbCount)*2*math.Pi + rng.rangeF(-0.10, 0.10)
		rad := kerbR * rng.rangeF(0.92, 1.08)
		rx := rng.rangeF(0.24, 0.34)
		ry := rng.rangeF(0.18, 0.26)
		rz := rng.rangeF(0.20, 0.30)
		buf := b.pickStoneBuf(opts.Moss*1.15, 0.30, rng)
		mcrnCairnAddRock(buf, mcrnCairnVec3{math.Cos(ang) * rad, ry * 0.72, math.Sin(ang) * rad},
			rx, ry, rz, 0.38, 0.20, rng.rangeF(-0.14, 0.14), ang+rng.rangeF(-0.3, 0.3), rng.rangeF(-0.14, 0.14), 12, 8, rng)
		b.stones++

		if opts.Moss > 0 && rng.float64() < opts.Moss {
			mAng := ang + math.Pi/float64(kerbCount)
			mcrnCairnAddMossTuft(&b.moss, mcrnCairnVec3{math.Cos(mAng) * (rad * 1.03), 0.05, math.Sin(mAng) * (rad * 1.03)}, rng.rangeF(0.08, 0.14), rng)
		}
	}

	// 2. Three concentric overlapping fieldstone dome tiers forming the burial mound.
	// Solid inner core boulder prevents any light leaks between stacked fieldstones.
	mcrnCairnAddRock(&b.slate, mcrnCairnVec3{0, 0.42, 0}, 0.96, 0.52, 0.96, 0.25, 0.10, 0, 0, 0, 14, 10, rng)
	b.stones++

	type domeTier struct {
		count int
		rad   float64
		y     float64
		rxLo  float64
		rxHi  float64
		ryLo  float64
		ryHi  float64
	}
	tiers := []domeTier{
		{12, 0.88, 0.36, 0.24, 0.34, 0.16, 0.23},
		{9, 0.56, 0.66, 0.22, 0.30, 0.15, 0.21},
		{6, 0.28, 0.90, 0.18, 0.25, 0.13, 0.18},
	}
	for ti, tier := range tiers {
		for i := 0; i < tier.count; i++ {
			ang := float64(i)/float64(tier.count)*2*math.Pi + float64(ti)*0.45 + rng.rangeF(-0.15, 0.15)
			rad := tier.rad * rng.rangeF(0.88, 1.10)
			rx := rng.rangeF(tier.rxLo, tier.rxHi)
			ry := rng.rangeF(tier.ryLo, tier.ryHi)
			rz := rng.rangeF(tier.rxLo*0.9, tier.rxHi*0.95)
			cy := tier.y + rng.rangeF(-0.04, 0.05)

			buf := b.pickStoneBuf(opts.Moss*0.85, 0.35, rng)
			mcrnCairnAddRock(buf, mcrnCairnVec3{math.Cos(ang) * rad, cy, math.Sin(ang) * rad},
				rx, ry, rz, 0.46, 0.18, rng.rangeF(-0.18, 0.18), rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.18, 0.18), 11, 7, rng)
			b.stones++

			if opts.Moss > 0.15 && rng.float64() < opts.Moss*0.65 {
				mcrnCairnAddMossTuft(&b.moss, mcrnCairnVec3{math.Cos(ang) * (rad + rx*0.55), cy - ry*0.35, math.Sin(ang) * (rad + rz*0.55)}, rng.rangeF(0.06, 0.10), rng)
			}
		}
	}

	// 3. Crown standing stone (slanted carved Nordic runestone emerging from apex).
	stoneH := 1.42
	stoneW := 0.54
	stoneD := 0.22
	tiltX := -0.09 + rng.rangeF(-0.03, 0.03)
	tiltZ := 0.08 + rng.rangeF(-0.04, 0.04)
	yaw := rng.rangeF(-0.12, 0.12)
	stoneCenter := mcrnCairnVec3{0, 0.94 + stoneH*0.44, 0}

	mcrnCairnAddSlab(&b.granite, stoneCenter, stoneW, stoneH, stoneD, 0.22, 0.08, tiltX, yaw, tiltZ, rng)
	b.stones++

	// Carved Elder Futhark rune glyph inlaid onto the front (+Z) face of the standing stone.
	// Always present on burial mounds (dark carved stone by default, glowing when -lit=true).
	runeOffset := mcrnCairnVec3{0, 0.06, stoneD*0.50 + 0.008}.rotEuler(tiltX, yaw, tiltZ)
	mcrnCairnAddRuneGlyph(&b.runeMat, stoneCenter.add(runeOffset), 0.56, tiltX, yaw, tiltZ)

	// 4. Patinated bronze Norse sword & round wooden/bronze shield offering at front-right base.
	// Round shield leaning against lower kerb stones.
	shieldPos := mcrnCairnVec3{0.46, 0.42, 1.06}
	shieldTiltX := math.Pi*0.5 - 0.34 // leaning back against the mound
	shieldYaw := 0.32
	// Wooden shield plank body (flat cylinder).
	mcrnCairnAddCylinder(&b.wood, shieldPos, 0.34, 0.34, 0.035, 16, shieldTiltX, shieldYaw, 0)
	// Patinated bronze rim band (slightly larger thin ring approximated by stepped collar).
	mcrnCairnAddCylinder(&b.bronze, shieldPos, 0.358, 0.358, 0.022, 16, shieldTiltX, shieldYaw, 0)
	// Central domed bronze shield boss.
	bossOffset := mcrnCairnVec3{0, 0.035, 0}.rotEuler(shieldTiltX, shieldYaw, 0)
	mcrnCairnAddRock(&b.bronze, shieldPos.add(bossOffset), 0.095, 0.065, 0.095, 0.1, 0.03, shieldTiltX, shieldYaw, 0, 12, 8, rng)

	// Patinated bronze Viking short sword planted at a slant beside the shield.
	swordBase := mcrnCairnVec3{-0.38, 0.46, 1.04}
	swordTiltX := -0.22
	swordTiltZ := 0.18
	swordYaw := -0.24
	// Tapered bronze blade (planted into the earth/stones).
	mcrnCairnAddBox(&b.bronze, swordBase, 0.065, 0.62, 0.018, swordTiltX, swordYaw, swordTiltZ)
	// Curved crossguard.
	guardPos := mcrnCairnVec3{0, 0.31, 0}.rotEuler(swordTiltX, swordYaw, swordTiltZ).add(swordBase)
	mcrnCairnAddBox(&b.bronze, guardPos, 0.22, 0.034, 0.042, swordTiltX, swordYaw, swordTiltZ)
	// Aged wood/leather-wrapped grip.
	gripPos := mcrnCairnVec3{0, 0.41, 0}.rotEuler(swordTiltX, swordYaw, swordTiltZ).add(swordBase)
	mcrnCairnAddCylinder(&b.wood, gripPos, 0.022, 0.020, 0.17, 10, swordTiltX, swordYaw, swordTiltZ)
	// Trilobed bronze pommel.
	pommelPos := mcrnCairnVec3{0, 0.51, 0}.rotEuler(swordTiltX, swordYaw, swordTiltZ).add(swordBase)
	mcrnCairnAddBox(&b.bronze, pommelPos, 0.095, 0.048, 0.042, swordTiltX, swordYaw, swordTiltZ)
}

func mcrnCairnBuild(opts mcrnCairnOptions) (*scenemodel.Built, mcrnCairnReport, error) {
	rng := mcrnCairnNewRNG(opts.Seed)
	b := &mcrnCairnBuilder{}

	switch opts.Style {
	case "trail":
		mcrnCairnBuildTrail(b, opts, rng)
	case "inukshuk":
		mcrnCairnBuildInukshuk(b, opts, rng)
	case "burial":
		mcrnCairnBuildBurial(b, opts, rng)
	default:
		return nil, mcrnCairnReport{}, fmt.Errorf("gen mesh cairn: unknown style %q", opts.Style)
	}

	allBufs := []*mcrnCairnMeshBuf{&b.granite, &b.slate, &b.moss, &b.wood, &b.bronze, &b.runeMat}

	// Compute raw bounds to normalize to requested width, depth, height and ground at Y=0.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, buf := range allBufs {
		for _, v := range buf.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-6)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-6)
	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5
	sx := opts.Width / rawW
	sy := opts.Height / rawH
	sz := opts.Depth / rawD
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, buf := range allBufs {
		for i := range buf.positions {
			p := buf.positions[i]
			buf.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - rawMin[1]) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := buf.normals[i]
			nn := mcrnCairnVec3{
				X: float64(n.X) * invSX,
				Y: float64(n.Y) * invSY,
				Z: float64(n.Z) * invSZ,
			}.norm()
			buf.normals[i] = math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)}
		}
	}

	// Build PBR materials for each non-empty submesh.
	runeMat := scenemodel.Material{
		Name:      "cairn_rune",
		BaseColor: math3d.Vec4{X: 0.19, Y: 0.21, Z: 0.23, W: 1},
		Roughness: 0.88,
		Metallic:  0.05,
	}
	if opts.Glow {
		runeMat = scenemodel.Material{
			Name:      "cairn_rune_glow",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.82, Z: 0.94, W: 1},
			Emissive:  math3d.Vec3{X: 0.36, Y: 0.86, Z: 1.05},
			Roughness: 0.24,
			Metallic:  0.12,
		}
	}

	type matSpec struct {
		buf *mcrnCairnMeshBuf
		mat scenemodel.Material
	}
	specs := []matSpec{
		{
			buf: &b.granite,
			mat: scenemodel.Material{
				Name:      "cairn_granite",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.47, Z: 0.44, W: 1},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			buf: &b.slate,
			mat: scenemodel.Material{
				Name:      "cairn_slate",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1},
				Roughness: 0.78,
				Metallic:  0.04,
			},
		},
		{
			buf: &b.moss,
			mat: scenemodel.Material{
				Name:      "cairn_moss",
				BaseColor: math3d.Vec4{X: 0.25, Y: 0.35, Z: 0.21, W: 1},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			buf: &b.wood,
			mat: scenemodel.Material{
				Name:      "cairn_wood",
				BaseColor: math3d.Vec4{X: 0.36, Y: 0.27, Z: 0.20, W: 1},
				Roughness: 0.84,
				Metallic:  0.0,
			},
		},
		{
			buf: &b.bronze,
			mat: scenemodel.Material{
				Name:      "cairn_bronze",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.34, W: 1},
				Roughness: 0.42,
				Metallic:  0.82,
			},
		},
		{
			buf: &b.runeMat,
			mat: runeMat,
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.buf.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.buf.positions,
				Normals:   sp.buf.normals,
				UVs:       sp.buf.uvs,
				Indices:   sp.buf.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cairn")
	if err := root.AddChild(node); err != nil {
		return nil, mcrnCairnReport{}, fmt.Errorf("gen mesh cairn: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cairn": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cairn",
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mcrnCairnReport{
		Style:      opts.Style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		Moss:       opts.Moss,
		Glow:       opts.Glow,
		Seed:       opts.Seed,
		StoneCount: b.stones,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mcrnCairnCleanVec3(bMin),
		BoundsMax:  mcrnCairnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrnCairnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}
