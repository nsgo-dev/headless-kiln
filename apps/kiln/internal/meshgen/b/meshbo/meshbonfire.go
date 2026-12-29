package meshbo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshbonfireCommand = &clikit.Command{
	Name:    "meshbonfire",
	Summary: "Generate procedural 3D game-checkpoint bonfire, signal beacon pyre, and campfire tripod GLBs (souls, beacon, camp)",
	Define:  mbnfDefine,
}

const (
	mbnfDefaultStyle  = "souls"
	mbnfDefaultWidth  = 1.6
	mbnfDefaultDepth  = 1.6
	mbnfDefaultHeight = 1.8
	mbnfDefaultSeed   = int64(1)
	mbnfMinDim        = 0.4
	mbnfMaxDim        = 10.0
)

type mbnfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mbnfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbnfResult struct {
	clikit.Result
	mbnfReport
}

func mbnfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbnfDefaultStyle, "bonfire `style`: souls, beacon, or camp; kiln gen mesh campfire makes more campfires with a pot")
	fs.Float64Var(&width, "width", mbnfDefaultWidth, "overall footprint `width` in metres ([0.4, 10.0])")
	fs.Float64Var(&depth, "depth", mbnfDefaultDepth, "overall footprint `depth` in metres ([0.4, 10.0])")
	fs.Float64Var(&height, "height", mbnfDefaultHeight, "overall vertical `height` scale in metres ([0.4, 10.0])")
	fs.BoolVar(&lit, "lit", true, "include glowing emissive embers and sculpted flame tongues (false for cold ash)")
	fs.Int64Var(&seed, "seed", mbnfDefaultSeed, "deterministic PRNG `seed` for organic stone, bone, log, and flame variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bonfire takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bonfire needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbnfValidStyle(style) {
			return clikit.Usagef("-style must be souls, beacon, or camp, got %q", style)
		}

		if err := mbnfValidateDim("-width", width); err != nil {
			return err
		}
		if err := mbnfValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mbnfValidateDim("-height", height); err != nil {
			return err
		}

		opts := mbnfOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbnfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbnfResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbonfire"},
			mbnfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbnfValidStyle(style string) bool {
	switch style {
	case "souls", "beacon", "camp":
		return true
	default:
		return false
	}
}

func mbnfValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < mbnfMinDim || v > mbnfMaxDim {
		return clikit.Usagef("%s must be finite and in [%.1f, %.1f], got %v", name, mbnfMinDim, mbnfMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mbnfRNG struct {
	state uint64
}

func mbnfNewRNG(seed int64) *mbnfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbnfRNG{state: s}
}

func (r *mbnfRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbnfRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbnfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Geometry Builder
// -----------------------------------------------------------------------------

type mbnfMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mbnfSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbnfAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbnfScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbnfCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbnfNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mbnfRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	crz, srz := math.Cos(rz), math.Sin(rz)
	x1 := p[0]*crz - p[1]*srz
	y1 := p[0]*srz + p[1]*crz
	z1 := p[2]

	crx, srx := math.Cos(rx), math.Sin(rx)
	y2 := y1*crx - z1*srx
	z2 := y1*srx + z1*crx
	x2 := x1

	cry, sry := math.Cos(ry), math.Sin(ry)
	x3 := x2*cry + z2*sry
	z3 := -x2*sry + z2*cry
	return [3]float64{x3, y2, z3}
}

func mbnfBasisFromDir(dir [3]float64) (u, v, w [3]float64) {
	w = mbnfNorm3(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = mbnfNorm3(mbnfCross3(ref, w))
	v = mbnfNorm3(mbnfCross3(w, u))
	return u, v, w
}

func (m *mbnfMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	n := mbnfNorm3(mbnfCross3(mbnfSub3(p1, p0), mbnfSub3(p2, p0)))
	base := uint32(len(m.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		m.positions = append(m.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mbnfMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	n := mbnfNorm3(mbnfCross3(mbnfSub3(p1, p0), mbnfSub3(p2, p0)))
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mbnfMesh) addCapFan(center [3]float64, ring [][3]float64, normal [3]float64, ccw bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	nn := mbnfNorm3(normal)
	base := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < n; i++ {
		ang := 2 * math.Pi * float64(i) / float64(n)
		m.positions = append(m.positions, math3d.Vec3{X: float32(ring[i][0]), Y: float32(ring[i][1]), Z: float32(ring[i][2])})
		m.normals = append(m.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
	}
	for i := 0; i < n; i++ {
		a := base + 1 + uint32(i)
		b := base + 1 + uint32((i+1)%n)
		if ccw {
			m.indices = append(m.indices, base, b, a)
		} else {
			m.indices = append(m.indices, base, a, b)
		}
	}
}

func (m *mbnfMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		r := mbnfRotEuler([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	c000 := xf(-hx, -hy, -hz)
	c100 := xf(hx, -hy, -hz)
	c110 := xf(hx, hy, -hz)
	c010 := xf(-hx, hy, -hz)
	c001 := xf(-hx, -hy, hz)
	c101 := xf(hx, -hy, hz)
	c111 := xf(hx, hy, hz)
	c011 := xf(-hx, hy, hz)

	m.addQuad(c001, c101, c111, c011, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c100, c000, c010, c110, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c101, c100, c110, c111, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c000, c001, c011, c010, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c011, c111, c110, c010, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad(c000, c100, c101, c001, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mbnfMesh) addCylBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := mbnfSub3(p1, p0)
	length := math.Sqrt(diff[0]*diff[0] + diff[1]*diff[1] + diff[2]*diff[2])
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	u, v, w := mbnfBasisFromDir(diff)
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		off0 := mbnfAdd3(mbnfScale3(u, r0*ca), mbnfScale3(v, r0*sa))
		off1 := mbnfAdd3(mbnfScale3(u, r1*ca), mbnfScale3(v, r1*sa))
		ring0[i] = mbnfAdd3(p0, off0)
		ring1[i] = mbnfAdd3(p1, off1)
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if r0 > 1e-6 {
		m.addCapFan(p0, ring0, mbnfScale3(w, -1), true)
	}
	if r1 > 1e-6 {
		m.addCapFan(p1, ring1, w, false)
	}
}

// addBoulder creates an organically faceted ellipsoid rock with deterministic perturbation.
func (m *mbnfMesh) addBoulder(cx, cy, cz, rx, ry, rz, rotX, rotY, rotZ float64, latSegs, lonSegs int, rng *mbnfRNG, jitter float64) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 5 {
		lonSegs = 5
	}
	// Generate consistent radial perturbation per vertex so seams close cleanly.
	grid := make([][][3]float64, latSegs+1)
	for j := 0; j <= latSegs; j++ {
		phi := math.Pi * float64(j) / float64(latSegs)
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		grid[j] = make([][3]float64, lonSegs)
		for i := 0; i < lonSegs; i++ {
			theta := 2 * math.Pi * float64(i) / float64(lonSegs)
			scale := 1.0
			if j > 0 && j < latSegs {
				scale += rng.rangeF(-jitter, jitter)
			} else {
				scale += rng.rangeF(-jitter*0.4, jitter*0.4)
			}
			// Slightly flatten the bottom of the rock so it sits naturally on the ground.
			ly := ry * cosP * scale
			if ly < 0 {
				ly *= 0.72
			}
			lx := rx * sinP * math.Cos(theta) * scale
			lz := rz * sinP * math.Sin(theta) * scale
			rot := mbnfRotEuler([3]float64{lx, ly, lz}, rotX, rotY, rotZ)
			grid[j][i] = [3]float64{cx + rot[0], cy + rot[1], cz + rot[2]}
		}
	}
	// Make pole vertices shared across longitude to avoid gaps.
	topPole := grid[0][0]
	botPole := grid[latSegs][0]
	for i := 0; i < lonSegs; i++ {
		grid[0][i] = topPole
		grid[latSegs][i] = botPole
	}

	for j := 0; j < latSegs; j++ {
		v0 := float64(j) / float64(latSegs)
		v1 := float64(j+1) / float64(latSegs)
		for i := 0; i < lonSegs; i++ {
			ni := (i + 1) % lonSegs
			u0 := float64(i) / float64(lonSegs)
			u1 := float64(i+1) / float64(lonSegs)
			p00 := grid[j][i]
			p10 := grid[j][ni]
			p11 := grid[j+1][ni]
			p01 := grid[j+1][i]
			if j == 0 {
				m.addTri(p00, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if j == latSegs-1 {
				m.addTri(p00, p10, p01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				m.addQuad(p00, p10, p11, p01,
					[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// addAshMound creates a radially layered organic mound with optional subtle central ember dish.
func (m *mbnfMesh) addAshMound(cx, baseY, cz, radius, peakH, dishDepth float64, rings, segs int, rng *mbnfRNG) {
	if rings < 3 {
		rings = 3
	}
	if segs < 8 {
		segs = 8
	}
	grid := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		rad := radius * t
		// Smooth bell profile with optional slight crater near center.
		bell := math.Cos(t * math.Pi * 0.5)
		bell = bell * bell
		crater := 0.0
		if dishDepth > 0 && t < 0.45 {
			c := 1.0 - t/0.45
			crater = dishDepth * c * c
		}
		h := peakH*bell - crater
		if h < 0 {
			h = 0
		}
		grid[r] = make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			noiseR := 1.0
			noiseH := 0.0
			if r > 0 && r < rings {
				noiseR = 1.0 + rng.rangeF(-0.08, 0.08)
				noiseH = rng.rangeF(-0.018, 0.022) * peakH
			} else if r == rings {
				noiseR = 1.0 + rng.rangeF(-0.07, 0.07)
			}
			y := baseY + h + noiseH
			if r == rings {
				y = baseY
			}
			grid[r][i] = [3]float64{
				cx + rad*noiseR*math.Cos(ang),
				y,
				cz + rad*noiseR*math.Sin(ang),
			}
		}
	}
	center := [3]float64{cx, baseY + peakH - dishDepth, cz}
	for i := 0; i < segs; i++ {
		grid[0][i] = center
	}

	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			if r == 0 {
				m.addTri(grid[0][0], grid[1][ni], grid[1][i],
					[2]float64{0.5, 0.5}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else {
				m.addQuad(grid[r][i], grid[r][ni], grid[r+1][ni], grid[r+1][i],
					[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
	// Close bottom disc at baseY.
	m.addCapFan([3]float64{cx, baseY, cz}, grid[rings], [3]float64{0, -1, 0}, false)
}

// addFlameTongue builds a stylized, curving, multi-segment sculpted flame licking upward.
func (m *mbnfMesh) addFlameTongue(base [3]float64, height, baseRad, leanX, leanZ, twist float64, segs, rings int) {
	if segs < 5 {
		segs = 5
	}
	if rings < 4 {
		rings = 4
	}
	pts := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		// Slight bulge near 20% height, tapering smoothly to a sharp point at t=1.
		radScale := math.Sin((1.0-t)*math.Pi*0.65) * math.Pow(1.0-t, 0.55)
		if r == 0 {
			radScale = 0.72
		}
		if r == rings {
			radScale = 0
		}
		rad := baseRad * radScale
		// S-curve sway as flame rises.
		sway := math.Sin(t*math.Pi*1.35) * 0.28
		cx := base[0] + leanX*t*t + leanZ*sway*0.4
		cy := base[1] + height*t
		cz := base[2] + leanZ*t*t - leanX*sway*0.4
		pts[r] = make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2*math.Pi*float64(i)/float64(segs) + twist*t
			// Pinch one axis slightly to give a ribbon-like flame silhouette.
			ell := 1.0 + 0.25*math.Cos(2*ang)
			pts[r][i] = [3]float64{
				cx + rad*ell*math.Cos(ang),
				cy,
				cz + rad*ell*math.Sin(ang),
			}
		}
	}
	tip := [3]float64{base[0] + leanX, base[1] + height, base[2] + leanZ}
	for i := 0; i < segs; i++ {
		pts[rings][i] = tip
	}

	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			if r == rings-1 {
				m.addTri(pts[r][ni], pts[r][i], tip,
					[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{0.5, 1})
			} else {
				m.addQuad(pts[r][ni], pts[r][i], pts[r+1][i], pts[r+1][ni],
					[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			}
		}
	}
	m.addCapFan(base, pts[0], [3]float64{0, -1, 0}, false)
}

// addLathe creates a surface of revolution around the Y axis from a profile of (radius, y) pairs.
func (m *mbnfMesh) addLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][][3]float64, len(profile))
	for r, p := range profile {
		rings[r] = make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			rings[r][i] = [3]float64{cx + p[0]*math.Cos(ang), p[1], cz + p[0]*math.Sin(ang)}
		}
	}
	for r := 0; r < len(profile)-1; r++ {
		v0 := float64(r) / float64(len(profile)-1)
		v1 := float64(r+1) / float64(len(profile)-1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			m.addQuad(rings[r][ni], rings[r][i], rings[r+1][i], rings[r+1][ni],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	if capBottom && profile[0][0] > 1e-6 {
		m.addCapFan([3]float64{cx, profile[0][1], cz}, rings[0], [3]float64{0, -1, 0}, false)
	}
	last := len(profile) - 1
	if capTop && profile[last][0] > 1e-6 {
		m.addCapFan([3]float64{cx, profile[last][1], cz}, rings[last], [3]float64{0, 1, 0}, true)
	}
}

// -----------------------------------------------------------------------------
// Material Palette & Submesh Collection
// -----------------------------------------------------------------------------

type mbnfMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mbnfScene struct {
	stone     mbnfMesh
	mossStone mbnfMesh
	ash       mbnfMesh
	timber    mbnfMesh
	bone      mbnfMesh
	iron      mbnfMesh
	embers    mbnfMesh
	flameOut  mbnfMesh
	flameCore mbnfMesh
}

func mbnfMaterialSpecs(lit bool) []mbnfMatSpec {
	emberColor := [3]float32{0.11, 0.10, 0.10}
	emberEmissive := [3]float32{0, 0, 0}
	emberRough := float32(0.93)
	if lit {
		emberColor = [3]float32{0.96, 0.34, 0.05}
		emberEmissive = [3]float32{2.45, 0.72, 0.08}
		emberRough = 0.62
	}
	return []mbnfMatSpec{
		{name: "weathered_cobblestone", color: [3]float32{0.34, 0.33, 0.31}, roughness: 0.88, metallic: 0.0},
		{name: "mossy_stone", color: [3]float32{0.24, 0.31, 0.21}, roughness: 0.86, metallic: 0.0},
		{name: "gray_ash", color: [3]float32{0.42, 0.41, 0.40}, roughness: 0.95, metallic: 0.0},
		{name: "charred_timber", color: [3]float32{0.19, 0.14, 0.10}, roughness: 0.84, metallic: 0.0},
		{name: "aged_bone", color: [3]float32{0.76, 0.71, 0.60}, roughness: 0.72, metallic: 0.0},
		{name: "forged_iron", color: [3]float32{0.20, 0.21, 0.23}, roughness: 0.44, metallic: 0.86},
		{name: "ember_bed", color: emberColor, emissive: emberEmissive, roughness: emberRough, metallic: 0.0},
		{name: "flame_outer", color: [3]float32{1.00, 0.42, 0.05}, emissive: [3]float32{2.60, 0.85, 0.08}, roughness: 0.30, metallic: 0.0},
		{name: "flame_core", color: [3]float32{1.00, 0.88, 0.35}, emissive: [3]float32{3.20, 2.25, 0.55}, roughness: 0.20, metallic: 0.0},
	}
}

// -----------------------------------------------------------------------------
// Style 1: Souls-Like Coiled-Sword Checkpoint Bonfire
// -----------------------------------------------------------------------------

func mbnfBuildSouls(sc *mbnfScene, lit bool, rng *mbnfRNG) {
	// 1. Circular mound of gray ash at the center.
	sc.ash.addAshMound(0, 0, 0, 0.62, 0.28, 0.03, 6, 18, rng)
	// Secondary outer ash skirt / drifted ash patches.
	sc.ash.addAshMound(0.05, 0, -0.04, 0.74, 0.08, 0.0, 4, 14, rng)

	// 2. Ring of mossy weathered cobblestones around the ash mound.
	stoneCount := 14
	for i := 0; i < stoneCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(stoneCount) + rng.rangeF(-0.10, 0.10)
		rad := rng.rangeF(0.60, 0.72)
		sx := rng.rangeF(0.11, 0.17)
		sy := rng.rangeF(0.08, 0.14)
		sz := rng.rangeF(0.10, 0.16)
		cx := rad * math.Cos(ang)
		cz := rad * math.Sin(ang)
		cy := sy * 0.55
		target := &sc.stone
		if i%3 == 0 {
			target = &sc.mossStone
		}
		target.addBoulder(cx, cy, cz, sx, sy, sz,
			rng.rangeF(-0.18, 0.18), ang+rng.rangeF(-0.4, 0.4), rng.rangeF(-0.18, 0.18),
			4, 7, rng, 0.18)
	}
	// Extra smaller accent pebbles nestled near the ring.
	for i := 0; i < 6; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(0.70, 0.80)
		sc.stone.addBoulder(rad*math.Cos(ang), 0.035, rad*math.Sin(ang),
			rng.rangeF(0.05, 0.08), rng.rangeF(0.035, 0.055), rng.rangeF(0.05, 0.075),
			rng.rangeF(-0.2, 0.2), ang, rng.rangeF(-0.2, 0.2), 3, 6, rng, 0.16)
	}

	// 3. Scattered charred & aged bones protruding from the ash mound.
	boneCount := 9
	for i := 0; i < boneCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(boneCount) + rng.rangeF(-0.22, 0.22)
		rInner := rng.rangeF(0.14, 0.28)
		rOuter := rInner + rng.rangeF(0.18, 0.30)
		p0 := [3]float64{rInner * math.Cos(ang), rng.rangeF(0.12, 0.24), rInner * math.Sin(ang)}
		p1 := [3]float64{rOuter * math.Cos(ang+0.15), rng.rangeF(0.05, 0.14), rOuter * math.Sin(ang+0.15)}
		sc.bone.addCylBetween(p0, p1, 0.017, 0.014, 6)
		// Knobby bone condyles at outer end.
		sc.bone.addBoulder(p1[0], p1[1], p1[2], 0.026, 0.022, 0.024, 0, ang, 0, 3, 5, rng, 0.12)
	}
	// Two weathered skull craniums partially buried in the ash.
	for i := 0; i < 2; i++ {
		ang := rng.rangeF(0.4, 2.2) + float64(i)*math.Pi
		rad := rng.rangeF(0.24, 0.36)
		sx, sy, sz := rad*math.Cos(ang), 0.18, rad*math.Sin(ang)
		sc.bone.addBoulder(sx, sy, sz, 0.075, 0.068, 0.082,
			rng.rangeF(-0.35, 0.35), ang+0.8, rng.rangeF(-0.25, 0.25), 4, 7, rng, 0.10)
		// Cheek/jaw ridge.
		sc.bone.addBoxRot(sx+0.035*math.Cos(ang+0.8), sy-0.03, sz+0.035*math.Sin(ang+0.8),
			0.055, 0.038, 0.048, 0.1, ang+0.8, 0)
	}

	// 4. Ember bed & charred wood chunks at the heart of the mound.
	for i := 0; i < 14; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(0.04, 0.34)
		cx := rad * math.Cos(ang)
		cz := rad * math.Sin(ang)
		cy := 0.23 - 0.18*(rad/0.36) + rng.rangeF(0.0, 0.03)
		sc.embers.addBoulder(cx, cy, cz,
			rng.rangeF(0.035, 0.065), rng.rangeF(0.025, 0.045), rng.rangeF(0.035, 0.060),
			rng.rangeF(-0.4, 0.4), ang, rng.rangeF(-0.4, 0.4), 3, 5, rng, 0.20)
	}
	// A few short charred timber stubs tucked under the bones.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + rng.rangeF(-0.25, 0.25)
		p0 := [3]float64{0.10 * math.Cos(ang), 0.21, 0.10 * math.Sin(ang)}
		p1 := [3]float64{0.44 * math.Cos(ang), 0.06, 0.44 * math.Sin(ang)}
		sc.timber.addCylBetween(p0, p1, 0.032, 0.040, 7)
	}

	// 5. Iconic twisted forged-iron coiled greatsword thrust diagonally into the embers.
	mbnfAddCoiledSword(&sc.iron, rng)

	// 6. Stylized sculpted flames curling around the sword blade (when lit).
	if lit {
		// Central bright core flame hugging the lower coiled blade.
		sc.flameCore.addFlameTongue([3]float64{0.02, 0.20, 0.01}, 0.72, 0.14, 0.06, -0.03, 1.4, 7, 6)
		sc.flameCore.addFlameTongue([3]float64{-0.05, 0.19, 0.04}, 0.56, 0.11, -0.04, 0.05, -1.2, 6, 5)
		// Outer orange flame tongues rising in a spiral crown.
		outerFlames := 6
		for i := 0; i < outerFlames; i++ {
			ang := 2*math.Pi*float64(i)/float64(outerFlames) + rng.rangeF(-0.2, 0.2)
			rad := rng.rangeF(0.09, 0.20)
			h := rng.rangeF(0.45, 0.88)
			bx, bz := rad*math.Cos(ang), rad*math.Sin(ang)
			sc.flameOut.addFlameTongue(
				[3]float64{bx, 0.18, bz},
				h, rng.rangeF(0.075, 0.12),
				-bx*0.35+rng.rangeF(-0.05, 0.05),
				-bz*0.35+rng.rangeF(-0.05, 0.05),
				rng.rangeF(-1.6, 1.6), 6, 6)
		}
	}
}

// mbnfAddCoiledSword builds the signature twisted double-helix greatsword thrust at a slight tilt.
func mbnfAddCoiledSword(iron *mbnfMesh, rng *mbnfRNG) {
	// Sword local space: Y runs from tip (0.0) inside ash up to pommel (1.58).
	// Tilted diagonally by rx, rz so it feels thrust into the bonfire.
	tiltX := rng.rangeF(0.11, 0.16)
	tiltZ := rng.rangeF(-0.18, -0.11)
	yaw := rng.rangeF(-0.35, 0.35)
	origin := [3]float64{-0.03, 0.16, 0.02}

	toWorld := func(p [3]float64) [3]float64 {
		r := mbnfRotEuler(p, tiltX, yaw, tiltZ)
		return [3]float64{origin[0] + r[0], origin[1] + r[1], origin[2] + r[2]}
	}

	// Twisted double-strand coiled blade (y = 0.0 .. 1.12).
	bladeSegs := 18
	bladeLen := 1.12
	for strand := 0; strand < 2; strand++ {
		phase := float64(strand) * math.Pi
		prev := [3]float64{}
		for i := 0; i <= bladeSegs; i++ {
			t := float64(i) / float64(bladeSegs)
			y := t * bladeLen
			// Helix radius widens near mid-blade and pinches at tip and hilt.
			coilR := 0.034 * math.Sin(t*math.Pi)
			if t > 0.85 {
				coilR *= (1.0 - t) / 0.15
			}
			ang := t*math.Pi*4.5 + phase
			local := [3]float64{coilR * math.Cos(ang), y, coilR * math.Sin(ang)}
			cur := toWorld(local)
			if i > 0 {
				r0 := 0.014 + 0.011*math.Sin(float64(i-1)/float64(bladeSegs)*math.Pi)
				r1 := 0.014 + 0.011*math.Sin(t*math.Pi)
				iron.addCylBetween(prev, cur, r0, r1, 6)
			}
			prev = cur
		}
	}
	// Central forged spine running down the core of the coil.
	iron.addCylBetween(toWorld([3]float64{0, 0.04, 0}), toWorld([3]float64{0, 1.14, 0}), 0.010, 0.022, 6)

	// Ornate asymmetric S-curved crossguard (quillons) at y = 1.14.
	iron.addCylBetween(toWorld([3]float64{0, 1.10, 0}), toWorld([3]float64{0, 1.19, 0}), 0.038, 0.034, 8)
	// Left quillon sweeps slightly down then curls up.
	lPts := [][3]float64{
		{0.0, 1.15, 0.0},
		{-0.09, 1.13, 0.01},
		{-0.18, 1.16, 0.02},
		{-0.24, 1.24, 0.01},
	}
	for i := 0; i < len(lPts)-1; i++ {
		r0 := 0.022 - 0.004*float64(i)
		r1 := 0.018 - 0.004*float64(i)
		iron.addCylBetween(toWorld(lPts[i]), toWorld(lPts[i+1]), r0, r1, 6)
	}
	// Right quillon sweeps slightly up then curls down.
	rPts := [][3]float64{
		{0.0, 1.15, 0.0},
		{0.09, 1.17, -0.01},
		{0.18, 1.14, -0.02},
		{0.23, 1.07, -0.01},
	}
	for i := 0; i < len(rPts)-1; i++ {
		r0 := 0.022 - 0.004*float64(i)
		r1 := 0.018 - 0.004*float64(i)
		iron.addCylBetween(toWorld(rPts[i]), toWorld(rPts[i+1]), r0, r1, 6)
	}

	// Grip with spiral iron ridges (y = 1.19 .. 1.48).
	iron.addCylBetween(toWorld([3]float64{0, 1.19, 0}), toWorld([3]float64{0, 1.48, 0}), 0.022, 0.019, 8)
	for i := 0; i < 4; i++ {
		y := 1.23 + float64(i)*0.065
		iron.addCylBetween(toWorld([3]float64{0, y - 0.012, 0}), toWorld([3]float64{0, y + 0.012, 0}), 0.026, 0.026, 8)
	}

	// Flared pommel & crown ring (y = 1.48 .. 1.58).
	iron.addCylBetween(toWorld([3]float64{0, 1.48, 0}), toWorld([3]float64{0, 1.54, 0}), 0.022, 0.036, 8)
	iron.addCylBetween(toWorld([3]float64{0, 1.54, 0}), toWorld([3]float64{0, 1.59, 0}), 0.036, 0.014, 8)
}

// -----------------------------------------------------------------------------
// Style 2: Medieval Mountain Watchtower Signal Beacon Pyre
// -----------------------------------------------------------------------------

func mbnfBuildBeacon(sc *mbnfScene, lit bool, rng *mbnfRNG) {
	// 1. Stepped octagonal stone fire-platform / hearth plinth.
	baseProfile := [][2]float64{
		{0.82, 0.00},
		{0.80, 0.16},
		{0.70, 0.18},
		{0.68, 0.30},
		{0.60, 0.30},
		{0.58, 0.24},
	}
	sc.stone.addLathe(0, 0, baseProfile, 8, true, true)

	// Corner weathered masonry blocks & mossy stones around the platform perimeter.
	for i := 0; i < 8; i++ {
		ang := 2*math.Pi*float64(i)/8.0 + math.Pi/8.0
		rad := 0.72
		target := &sc.stone
		if i%2 == 0 {
			target = &sc.mossStone
		}
		target.addBoulder(rad*math.Cos(ang), 0.15, rad*math.Sin(ang),
			0.14, 0.12, 0.14, rng.rangeF(-0.08, 0.08), ang, rng.rangeF(-0.08, 0.08), 3, 6, rng, 0.10)
	}

	// 2. Ash basin & ember bed inside the stone hearth.
	sc.ash.addAshMound(0, 0.24, 0, 0.56, 0.10, 0.0, 4, 12, rng)
	for i := 0; i < 12; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(0.05, 0.42)
		sc.embers.addBoulder(rad*math.Cos(ang), 0.31+rng.rangeF(0, 0.04), rad*math.Sin(ang),
			rng.rangeF(0.045, 0.075), rng.rangeF(0.03, 0.05), rng.rangeF(0.045, 0.075),
			rng.rangeF(-0.3, 0.3), ang, rng.rangeF(-0.3, 0.3), 3, 5, rng, 0.18)
	}

	// 3. Stacked criss-cross log crib tower (6 alternating tiers tapering upward).
	tiers := 6
	logY := 0.35
	for tier := 0; tier < tiers; tier++ {
		t := float64(tier) / float64(tiers-1)
		halfLen := 0.54 - 0.16*t
		offset := 0.36 - 0.12*t
		logR := 0.056 - 0.010*t
		alongX := tier%2 == 0

		for _, side := range []float64{-1, 1} {
			jitter := rng.rangeF(-0.02, 0.02)
			yawJit := rng.rangeF(-0.03, 0.03)
			if alongX {
				p0 := [3]float64{-halfLen, logY, side*offset + jitter - halfLen*yawJit}
				p1 := [3]float64{halfLen, logY, side*offset + jitter + halfLen*yawJit}
				sc.timber.addCylBetween(p0, p1, logR, logR*0.95, 8)
			} else {
				p0 := [3]float64{side*offset + jitter - halfLen*yawJit, logY, -halfLen}
				p1 := [3]float64{side*offset + jitter + halfLen*yawJit, logY, halfLen}
				sc.timber.addCylBetween(p0, p1, logR, logR*0.95, 8)
			}
		}
		// Middle cross-log on lower tiers for dense pyre fuel.
		if tier < 4 {
			midR := logR * 0.78
			if alongX {
				sc.timber.addCylBetween([3]float64{-halfLen * 0.85, logY, rng.rangeF(-0.04, 0.04)},
					[3]float64{halfLen * 0.85, logY, rng.rangeF(-0.04, 0.04)}, midR, midR, 7)
			} else {
				sc.timber.addCylBetween([3]float64{rng.rangeF(-0.04, 0.04), logY, -halfLen * 0.85},
					[3]float64{rng.rangeF(-0.04, 0.04), logY, halfLen * 0.85}, midR, midR, 7)
			}
		}
		logY += logR * 1.72
	}

	// 4. Kindling brush & diagonal branches jammed inside the crib.
	for i := 0; i < 10; i++ {
		ang := 2*math.Pi*float64(i)/10.0 + rng.rangeF(-0.15, 0.15)
		p0 := [3]float64{0.24 * math.Cos(ang), 0.34, 0.24 * math.Sin(ang)}
		p1 := [3]float64{0.10 * math.Cos(ang+1.2), logY + rng.rangeF(0.04, 0.16), 0.10 * math.Sin(ang+1.2)}
		sc.timber.addCylBetween(p0, p1, 0.022, 0.012, 6)
	}

	// 5. Four forged iron corner retention stakes anchored into the stone platform.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		r := 0.52
		p0 := [3]float64{r * math.Cos(ang), 0.26, r * math.Sin(ang)}
		p1 := [3]float64{r * 0.82 * math.Cos(ang), logY - 0.06, r * 0.82 * math.Sin(ang)}
		sc.iron.addCylBetween(p0, p1, 0.022, 0.018, 6)
	}

	// 6. Upper ember core & roaring sculpted fire crown (when lit).
	if lit {
		// Incandescent coals glowing inside the upper crib.
		for i := 0; i < 8; i++ {
			ang := rng.rangeF(0, 2*math.Pi)
			rad := rng.rangeF(0.05, 0.24)
			sc.embers.addBoulder(rad*math.Cos(ang), logY-0.14+rng.rangeF(0, 0.10), rad*math.Sin(ang),
				0.055, 0.042, 0.055, 0, ang, 0, 3, 5, rng, 0.16)
		}
		// Tall central roaring fire core.
		sc.flameCore.addFlameTongue([3]float64{0, logY - 0.10, 0}, 0.92, 0.22,
			rng.rangeF(-0.08, 0.08), rng.rangeF(-0.08, 0.08), 1.6, 8, 7)
		sc.flameCore.addFlameTongue([3]float64{0.06, logY - 0.06, -0.05}, 0.72, 0.15,
			0.10, -0.07, -1.3, 6, 6)

		// Ring of roaring outer flame tongues bursting from the pyre crown.
		for i := 0; i < 8; i++ {
			ang := 2*math.Pi*float64(i)/8.0 + rng.rangeF(-0.18, 0.18)
			rad := rng.rangeF(0.14, 0.28)
			h := rng.rangeF(0.55, 0.98)
			bx, bz := rad*math.Cos(ang), rad*math.Sin(ang)
			sc.flameOut.addFlameTongue(
				[3]float64{bx, logY - 0.18, bz},
				h, rng.rangeF(0.10, 0.15),
				bx*0.25+rng.rangeF(-0.06, 0.06),
				bz*0.25+rng.rangeF(-0.06, 0.06),
				rng.rangeF(-1.5, 1.5), 6, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Adventurer's Wilderness RPG Campfire & Cooking Tripod
// -----------------------------------------------------------------------------

func mbnfBuildCamp(sc *mbnfScene, lit bool, rng *mbnfRNG) {
	// 1. River-stone fire ring (centered slightly toward -Z to leave room for sitting log at +Z).
	fireCZ := -0.10
	stoneCount := 12
	for i := 0; i < stoneCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(stoneCount) + rng.rangeF(-0.08, 0.08)
		rad := rng.rangeF(0.42, 0.48)
		sx := rng.rangeF(0.095, 0.135)
		sy := rng.rangeF(0.070, 0.105)
		sz := rng.rangeF(0.090, 0.125)
		target := &sc.stone
		if i%4 == 0 {
			target = &sc.mossStone
		}
		target.addBoulder(rad*math.Cos(ang), sy*0.58, fireCZ+rad*math.Sin(ang),
			sx, sy, sz, rng.rangeF(-0.15, 0.15), ang, rng.rangeF(-0.15, 0.15), 4, 7, rng, 0.14)
	}

	// 2. Ash bed & glowing coal mound inside the fire ring.
	sc.ash.addAshMound(0, 0, fireCZ, 0.42, 0.10, 0.0, 4, 14, rng)
	for i := 0; i < 12; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(0.03, 0.26)
		sc.embers.addBoulder(rad*math.Cos(ang), 0.09+rng.rangeF(0, 0.03), fireCZ+rad*math.Sin(ang),
			rng.rangeF(0.035, 0.055), rng.rangeF(0.025, 0.04), rng.rangeF(0.035, 0.055),
			rng.rangeF(-0.3, 0.3), ang, rng.rangeF(-0.3, 0.3), 3, 5, rng, 0.18)
	}

	// 3. Charred split firewood logs arranged in a teepee/star burn pattern.
	logCount := 6
	for i := 0; i < logCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(logCount) + rng.rangeF(-0.15, 0.15)
		p0 := [3]float64{0.34 * math.Cos(ang), 0.05, fireCZ + 0.34*math.Sin(ang)}
		p1 := [3]float64{0.05 * math.Cos(ang+0.5), rng.rangeF(0.24, 0.32), fireCZ + 0.05*math.Sin(ang+0.5)}
		sc.timber.addCylBetween(p0, p1, 0.042, 0.032, 7)
	}

	// 4. 3-pole wooden cooking tripod straddling the fire ring.
	apex := [3]float64{0, 1.38, fireCZ}
	for i := 0; i < 3; i++ {
		// Position legs so none collides with the sitting log at +Z.
		ang := float64(i)*2*math.Pi/3.0 - math.Pi/2.0 + rng.rangeF(-0.08, 0.08)
		footR := 0.68
		foot := [3]float64{footR * math.Cos(ang), 0.0, fireCZ + footR*math.Sin(ang)}
		// Extend slightly past apex for authentic crossed tripod poles.
		dir := mbnfSub3(apex, foot)
		tip := mbnfAdd3(apex, mbnfScale3(dir, 0.14))
		sc.timber.addCylBetween(foot, tip, 0.034, 0.024, 7)
	}
	// Iron lashing collar at the tripod apex.
	sc.iron.addCylBetween([3]float64{0, apex[1] - 0.04, fireCZ}, [3]float64{0, apex[1] + 0.04, fireCZ}, 0.055, 0.055, 8)

	// 5. Forged iron hanging chain & cast-iron stew kettle suspended over the fire.
	kettleTopY := 0.72
	// Chain links from apex down to bail hook.
	linkCount := 7
	chainSpan := apex[1] - 0.04 - (kettleTopY + 0.14)
	for i := 0; i < linkCount; i++ {
		y0 := apex[1] - 0.04 - chainSpan*float64(i)/float64(linkCount)
		y1 := apex[1] - 0.04 - chainSpan*float64(i+1)/float64(linkCount)
		ym := 0.5 * (y0 + y1)
		if i%2 == 0 {
			sc.iron.addBoxRot(0, ym, fireCZ, 0.024, (y0-y1)*1.08, 0.010, 0, 0, 0)
		} else {
			sc.iron.addBoxRot(0, ym, fireCZ, 0.010, (y0-y1)*1.08, 0.024, 0, 0, 0)
		}
	}
	// Arched bail handle from chain hook to kettle rim ears.
	bailPts := [][3]float64{
		{-0.17, kettleTopY, fireCZ},
		{-0.14, kettleTopY + 0.10, fireCZ},
		{0.0, kettleTopY + 0.15, fireCZ},
		{0.14, kettleTopY + 0.10, fireCZ},
		{0.17, kettleTopY, fireCZ},
	}
	for i := 0; i < len(bailPts)-1; i++ {
		sc.iron.addCylBetween(bailPts[i], bailPts[i+1], 0.010, 0.010, 6)
	}
	// Cast-iron stew kettle body (rounded cauldron belly + flared rim + domed lid).
	kettleProfile := [][2]float64{
		{0.08, 0.45},
		{0.15, 0.48},
		{0.19, 0.56},
		{0.18, 0.65},
		{0.15, 0.70},
		{0.175, 0.725},
		{0.16, 0.735},
		{0.13, 0.765},
		{0.04, 0.785},
	}
	sc.iron.addLathe(0, fireCZ, kettleProfile, 14, true, true)
	// Kettle lid knob.
	sc.iron.addCylBetween([3]float64{0, 0.785, fireCZ}, [3]float64{0, 0.82, fireCZ}, 0.022, 0.028, 8)

	// 6. Weathered sitting log beside the fire ring (+Z side) + spare firewood stack.
	sc.timber.addCylBetween([3]float64{-0.58, 0.14, 0.66}, [3]float64{0.58, 0.14, 0.62}, 0.145, 0.135, 10)
	// Small broken branch stub on the sitting log.
	sc.timber.addCylBetween([3]float64{0.28, 0.22, 0.64}, [3]float64{0.38, 0.30, 0.74}, 0.045, 0.032, 6)
	// Two spare firewood logs stacked to the side.
	sc.timber.addCylBetween([3]float64{0.58, 0.055, -0.32}, [3]float64{0.78, 0.055, 0.08}, 0.055, 0.052, 7)
	sc.timber.addCylBetween([3]float64{0.66, 0.055, -0.35}, [3]float64{0.84, 0.055, 0.05}, 0.050, 0.048, 7)
	sc.timber.addCylBetween([3]float64{0.62, 0.13, -0.33}, [3]float64{0.81, 0.13, 0.06}, 0.048, 0.046, 7)

	// 7. Sculpted campfire flames licking up toward the kettle bottom (when lit).
	if lit {
		sc.flameCore.addFlameTongue([3]float64{0, 0.12, fireCZ}, 0.36, 0.10, 0.02, -0.02, 1.1, 6, 5)
		for i := 0; i < 5; i++ {
			ang := 2*math.Pi*float64(i)/5.0 + rng.rangeF(-0.2, 0.2)
			rad := rng.rangeF(0.06, 0.14)
			bx, bz := rad*math.Cos(ang), fireCZ+rad*math.Sin(ang)
			sc.flameOut.addFlameTongue(
				[3]float64{bx, 0.10, bz},
				rng.rangeF(0.28, 0.44), rng.rangeF(0.065, 0.095),
				rng.rangeF(-0.04, 0.04), rng.rangeF(-0.04, 0.04),
				rng.rangeF(-1.4, 1.4), 6, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Scaling, Grounding & GLB Export
// -----------------------------------------------------------------------------

func mbnfBuild(opts mbnfOptions) (*scenemodel.Built, mbnfReport, error) {
	rng := mbnfNewRNG(opts.Seed)
	var sc mbnfScene

	switch opts.Style {
	case "souls":
		mbnfBuildSouls(&sc, opts.Lit, rng)
	case "beacon":
		mbnfBuildBeacon(&sc, opts.Lit, rng)
	case "camp":
		mbnfBuildCamp(&sc, opts.Lit, rng)
	default:
		return nil, mbnfReport{}, fmt.Errorf("gen mesh bonfire: unsupported style %q", opts.Style)
	}

	meshes := []*mbnfMesh{
		&sc.stone,
		&sc.mossStone,
		&sc.ash,
		&sc.timber,
		&sc.bone,
		&sc.iron,
		&sc.embers,
		&sc.flameOut,
		&sc.flameCore,
	}
	specs := mbnfMaterialSpecs(opts.Lit)

	// Apply requested width/depth/height scaling relative to default dimensions,
	// and ground the combined mesh so minY == 0.
	sx := opts.Width / mbnfDefaultWidth
	sy := opts.Height / mbnfDefaultHeight
	sz := opts.Depth / mbnfDefaultDepth

	minY := math.Inf(1)
	for _, m := range meshes {
		for _, p := range m.positions {
			y := float64(p.Y) * sy
			if y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, m := range meshes {
		for i := range m.positions {
			p := m.positions[i]
			m.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) * sx),
				Y: float32(float64(p.Y)*sy - minY),
				Z: float32(float64(p.Z) * sz),
			}
			n := m.normals[i]
			nn := mbnfNorm3([3]float64{
				float64(n.X) * invSX,
				float64(n.Y) * invSY,
				float64(n.Z) * invSZ,
			})
			m.normals[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
		}
	}

	parts := make([]scenemodel.Part, 0, len(meshes))
	matNames := make([]string, 0, len(meshes))
	for idx, m := range meshes {
		if len(m.positions) == 0 || len(m.indices) == 0 {
			continue
		}
		sp := specs[idx]
		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: math3d.Vec4{X: sp.color[0], Y: sp.color[1], Z: sp.color[2], W: 1},
			Emissive:  math3d.Vec3{X: sp.emissive[0], Y: sp.emissive[1], Z: sp.emissive[2]},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
		}

		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: m.positions,
				Normals:   m.normals,
				UVs:       m.uvs,
				Indices:   m.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bonfire")
	if err := root.AddChild(node); err != nil {
		return nil, mbnfReport{}, fmt.Errorf("gen mesh bonfire: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bonfire": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bonfire",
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

	rep := mbnfReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbnfCleanVec3(bMin),
		BoundsMax: mbnfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbnfCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mbnfWriteGLB(outPath string, opts mbnfOptions) (mbnfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbnfReport{}, errors.New("gen mesh bonfire: output path is required")
	}
	built, rep, err := mbnfBuild(opts)
	if err != nil {
		return mbnfReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbnfReport{}, fmt.Errorf("gen mesh bonfire: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbnfReport{}, fmt.Errorf("gen mesh bonfire: mkdir: %w", err)
	}
	if err := mbnfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbnfReport{}, fmt.Errorf("gen mesh bonfire: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbnfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbonfire-*.tmp")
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
