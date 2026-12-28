package meshcam

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcampstoveCommand = &clikit.Command{
	Name:    "meshcampstove",
	Summary: "Generate a procedural suitcase dual-burner, backpacking canister, or tent wood-burning camp stove GLB",
	Define:  mcstStoveDefine,
}

const (
	mcstStoveStyleSuitcase  = "suitcase"
	mcstStoveStyleCanister  = "canister"
	mcstStoveStyleWoodstove = "woodstove"

	mcstStoveDefaultStyle = mcstStoveStyleSuitcase
	mcstStoveDefaultSeed  = int64(1)
	mcstStoveMinDim       = 0.08
	mcstStoveMaxWidth     = 3.0
	mcstStoveMaxDepth     = 3.0
	mcstStoveMaxHeight    = 3.5
	mcstStoveNormalEps    = 1e-12
)

type mcstStoveOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Cookware bool
	Seed     int64
}

type mcstStoveReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Lit         bool           `json:"lit"`
	Cookware    bool           `json:"cookware"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mcstStoveResult struct {
	clikit.Result
	mcstStoveReport
}

func mcstStoveDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mcstStoveStyleCanister:
		return 0.16, 0.16, 0.24
	case mcstStoveStyleWoodstove:
		return 0.48, 0.56, 1.35
	default: // suitcase
		return 0.54, 0.36, 0.38
	}
}

func mcstStoveDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		lit      bool
		cookware bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcstStoveDefaultStyle, "camp stove `style`: suitcase, canister, or woodstove; kiln gen mesh woodstove makes the stoves of a house")
	fs.Float64Var(&width, "width", 0, "overall stove `width` in metres (0 uses style default; range [0.08, 3.0])")
	fs.Float64Var(&depth, "depth", 0, "overall stove `depth` in metres (0 uses style default; range [0.08, 3.0])")
	fs.Float64Var(&height, "height", 0, "overall stove `height` in metres (0 uses style default; range [0.08, 3.5])")
	fs.BoolVar(&lit, "lit", true, "include emissive glowing burner flames or firebox wood embers")
	fs.BoolVar(&cookware, "cookware", true, "include style-matched cookware (percolator/skillet, titanium mug, or cast-iron kettle)")
	fs.Int64Var(&seed, "seed", mcstStoveDefaultSeed, "deterministic PRNG `seed` for flame, ember, and cookware detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh campstove takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh campstove needs -o <output.glb>")
		}

		opts := mcstStoveOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Cookware: cookware,
			Seed:     seed,
		}
		norm, err := mcstStoveNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mcstStoveWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mcstStoveResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcampstove"},
			mcstStoveReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, lit=%v, cookware=%v, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Cookware, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcstStoveNormalizeOptions(opts mcstStoveOptions) (mcstStoveOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcstStoveDefaultStyle
	}
	switch style {
	case mcstStoveStyleSuitcase, mcstStoveStyleCanister, mcstStoveStyleWoodstove:
	default:
		return mcstStoveOptions{}, fmt.Errorf("-style must be suitcase, canister, or woodstove, got %q", opts.Style)
	}

	defW, defD, defH := mcstStoveDefaultDims(style)
	w, d, h := opts.Width, opts.Depth, opts.Height

	if math.IsNaN(w) || math.IsInf(w, 0) {
		return mcstStoveOptions{}, fmt.Errorf("-width must be finite, got %v", opts.Width)
	}
	if w == 0 {
		w = defW
	} else if w < mcstStoveMinDim || w > mcstStoveMaxWidth {
		return mcstStoveOptions{}, fmt.Errorf("-width must be in [%g, %g], got %v", mcstStoveMinDim, mcstStoveMaxWidth, opts.Width)
	}

	if math.IsNaN(d) || math.IsInf(d, 0) {
		return mcstStoveOptions{}, fmt.Errorf("-depth must be finite, got %v", opts.Depth)
	}
	if d == 0 {
		d = defD
	} else if d < mcstStoveMinDim || d > mcstStoveMaxDepth {
		return mcstStoveOptions{}, fmt.Errorf("-depth must be in [%g, %g], got %v", mcstStoveMinDim, mcstStoveMaxDepth, opts.Depth)
	}

	if math.IsNaN(h) || math.IsInf(h, 0) {
		return mcstStoveOptions{}, fmt.Errorf("-height must be finite, got %v", opts.Height)
	}
	if h == 0 {
		h = defH
	} else if h < mcstStoveMinDim || h > mcstStoveMaxHeight {
		return mcstStoveOptions{}, fmt.Errorf("-height must be in [%g, %g], got %v", mcstStoveMinDim, mcstStoveMaxHeight, opts.Height)
	}

	return mcstStoveOptions{
		Style:    style,
		Width:    w,
		Depth:    d,
		Height:   h,
		Lit:      opts.Lit,
		Cookware: opts.Cookware,
		Seed:     opts.Seed,
	}, nil
}

// mcstStoveMesh accumulates indexed triangle geometry for a single PBR material slot.
type mcstStoveMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mcstStoveBuilderSet struct {
	enamelGreen mcstStoveMesh // forest-green baked enamel case, lid, baffles, or isobutane canister
	enamelRed   mcstStoveMesh // red liquid-fuel tank, valve knobs, canister stripe accent
	chrome      mcstStoveMesh // brushed chrome/titanium grate bars, spider arms, mug pot, flue collars
	castIron    mcstStoveMesh // matte seasoned cast iron firebox, skillet, kettle, legs, burner manifold
	brass       mcstStoveMesh // warm machined brass valves, pump cap, latches, Lindal collar, damper lever
	enamelBlue  mcstStoveMesh // classic speckled-camp-blue enamel coffee percolator
	rubber      mcstStoveMesh // dark charcoal rubber feet, piezo igniter button, stabilizer pads
	flameBlue   mcstStoveMesh // emissive cyan-blue gas burner flames
	emberOrange mcstStoveMesh // emissive orange-amber wood embers & firebox glow
}

func (bs *mcstStoveBuilderSet) all() []*mcstStoveMesh {
	return []*mcstStoveMesh{
		&bs.enamelGreen,
		&bs.enamelRed,
		&bs.chrome,
		&bs.castIron,
		&bs.brass,
		&bs.enamelBlue,
		&bs.rubber,
		&bs.flameBlue,
		&bs.emberOrange,
	}
}

type mcstStoveMatSpec struct {
	name      string
	builder   *mcstStoveMesh
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

func mcstStoveSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mcstStoveRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mcstStoveSRGBToLinear(r),
		Y: mcstStoveSRGBToLinear(g),
		Z: mcstStoveSRGBToLinear(b),
		W: 1,
	}
}

func mcstStoveVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcstStoveVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcstStoveVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcstStoveVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcstStoveVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcstStoveVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcstStoveVecNorm(a [3]float64) [3]float64 {
	l := mcstStoveVecLen(a)
	if l < mcstStoveNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mcstStoveOrthonormalBasis(dir [3]float64) (u, v, w [3]float64) {
	w = mcstStoveVecNorm(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = mcstStoveVecNorm(mcstStoveVecCross(ref, w))
	v = mcstStoveVecNorm(mcstStoveVecCross(w, u))
	return u, v, w
}

func (m *mcstStoveMesh) addVert(p, n [3]float64, uv [2]float64) uint32 {
	n = mcstStoveVecNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return id
}

func (m *mcstStoveMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mcstStoveMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

// addOrientedBox adds a 6-faced box centered at c with unit axes rx, ry, rz and half-extents hx, hy, hz.
func (m *mcstStoveMesh) addOrientedBox(c, rx, ry, rz [3]float64, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	rx = mcstStoveVecNorm(rx)
	ry = mcstStoveVecNorm(ry)
	rz = mcstStoveVecNorm(rz)

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			c[0] + rx[0]*sx*hx + ry[0]*sy*hy + rz[0]*sz*hz,
			c[1] + rx[1]*sx*hx + ry[1]*sy*hy + rz[1]*sz*hz,
			c[2] + rx[2]*sx*hx + ry[2]*sy*hy + rz[2]*sz*hz,
		}
	}

	faces := []struct {
		n    [3]float64
		p    [4][3]float64
		uLen float64
		vLen float64
	}{
		// +Z
		{rz, [4][3]float64{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)}, 2 * hx, 2 * hy},
		// -Z
		{mcstStoveVecScale(rz, -1), [4][3]float64{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)}, 2 * hx, 2 * hy},
		// +X
		{rx, [4][3]float64{corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)}, 2 * hz, 2 * hy},
		// -X
		{mcstStoveVecScale(rx, -1), [4][3]float64{corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)}, 2 * hz, 2 * hy},
		// +Y
		{ry, [4][3]float64{corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)}, 2 * hx, 2 * hz},
		// -Y
		{mcstStoveVecScale(ry, -1), [4][3]float64{corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)}, 2 * hx, 2 * hz},
	}

	for _, f := range faces {
		v0 := m.addVert(f.p[0], f.n, [2]float64{0, 0})
		v1 := m.addVert(f.p[1], f.n, [2]float64{f.uLen, 0})
		v2 := m.addVert(f.p[2], f.n, [2]float64{f.uLen, f.vLen})
		v3 := m.addVert(f.p[3], f.n, [2]float64{0, f.vLen})
		m.addQuad(v0, v1, v2, v3)
	}
}

func (m *mcstStoveMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

// addCylinder builds a cylinder or frustum from p0 (radius r0) to p1 (radius r1).
func (m *mcstStoveMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcstStoveVecSub(p1, p0)
	length := mcstStoveVecLen(axis)
	if length < mcstStoveNormalEps || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, w := mcstStoveOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcstStoveVecAdd(mcstStoveVecScale(u, ca), mcstStoveVecScale(v, sa))
		n := mcstStoveVecNorm(mcstStoveVecAdd(radial, mcstStoveVecScale(w, slope)))

		pos0 := mcstStoveVecAdd(p0, mcstStoveVecScale(radial, r0))
		pos1 := mcstStoveVecAdd(p1, mcstStoveVecScale(radial, r1))
		ring0[i] = m.addVert(pos0, n, [2]float64{t, 0})
		ring1[i] = m.addVert(pos1, n, [2]float64{t, length})
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mcstStoveVecScale(w, -1)
		ctr := m.addVert(p0, n0, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcstStoveVecAdd(mcstStoveVecScale(u, ca), mcstStoveVecScale(v, sa))
			pos := mcstStoveVecAdd(p0, mcstStoveVecScale(radial, r0))
			cRing[i] = m.addVert(pos, n0, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i+1], cRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := w
		ctr := m.addVert(p1, n1, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcstStoveVecAdd(mcstStoveVecScale(u, ca), mcstStoveVecScale(v, sa))
			pos := mcstStoveVecAdd(p1, mcstStoveVecScale(radial, r1))
			cRing[i] = m.addVert(pos, n1, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i], cRing[i+1])
		}
	}
}

// addLathe revolves a profile of [2]float64{radius, y} around vertical axis (cx, cz).
// Profile points should run bottom-to-top for outward normals.
func (m *mcstStoveMesh) addLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	vCoord := make([]float64, nProf)
	for i := 1; i < nProf; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vCoord[i] = vCoord[i-1] + math.Hypot(dr, dy)
	}

	rings := make([][]uint32, nProf)
	for j := 0; j < nProf; j++ {
		r := math.Max(0, profile[j][0])
		y := profile[j][1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case j == nProf-1:
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		// Outward normal in (r, y) plane for bottom-to-top profile is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < mcstStoveNormalEps {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}

		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := [3]float64{cx + r*ca, y, cz + r*sa}
			nrm := [3]float64{nr * ca, ny, nr * sa}
			ring[i] = m.addVert(pos, nrm, [2]float64{t, vCoord[j]})
		}
		rings[j] = ring
	}

	for j := 0; j < nProf-1; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[j][i], rings[j+1][i], rings[j+1][i+1], rings[j][i+1])
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		r := profile[0][0]
		y := profile[0][1]
		n0 := [3]float64{0, -1, 0}
		ctr := m.addVert([3]float64{cx, y, cz}, n0, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			cRing[i] = m.addVert([3]float64{cx + r*ca, y, cz + r*sa}, n0, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i], cRing[i+1])
		}
	}

	if capTop && profile[nProf-1][0] > 1e-6 {
		r := profile[nProf-1][0]
		y := profile[nProf-1][1]
		n1 := [3]float64{0, 1, 0}
		ctr := m.addVert([3]float64{cx, y, cz}, n1, [2]float64{0.5, 0.5})
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			cRing[i] = m.addVert([3]float64{cx + r*ca, y, cz + r*sa}, n1, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.addTri(ctr, cRing[i+1], cRing[i])
		}
	}
}

// addTubePath sweeps a circular tube of radius r along a 3D polyline.
func (m *mcstStoveMesh) addTubePath(pts [][3]float64, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || r <= 0 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		m.addCylinder(pts[i], pts[i+1], r, r, segs, c0, c1)
	}
}

// addFlamePetal builds a tapered teardrop flame tongue from base along dir.
func (m *mcstStoveMesh) addFlamePetal(base, dir [3]float64, radius, length float64) {
	if radius <= 0 || length <= 0 {
		return
	}
	w := mcstStoveVecNorm(dir)
	mid := mcstStoveVecAdd(base, mcstStoveVecScale(w, length*0.35))
	tip := mcstStoveVecAdd(base, mcstStoveVecScale(w, length))
	m.addCylinder(base, mid, radius*0.65, radius, 6, true, false)
	m.addCylinder(mid, tip, radius, radius*0.08, 6, false, true)
}

// -----------------------------------------------------------------------------
// Style 1: Suitcase Dual-Burner Folding Camp Stove (Coleman-style)
// -----------------------------------------------------------------------------

func mcstStoveBuildSuitcase(bs *mcstStoveBuilderSet, rng *rand.Rand, lit, cookware bool) {
	// Natural coordinates in metres: ~0.52 W x 0.34 D x 0.36 H (lid open).
	caseW := 0.48
	caseD := 0.27
	caseH := 0.082
	footH := 0.012
	wallT := 0.008
	caseY0 := footH
	caseY1 := caseY0 + caseH

	// 1. Four rubber feet resting on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (caseW*0.5 - 0.032)
			fz := sz * (caseD*0.5 - 0.028)
			bs.rubber.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, footH, fz}, 0.013, 0.011, 10, true, true)
		}
	}

	// 2. Forest-green sheet-steel lower stove case with recessed burner tray.
	trayFloorY := caseY0 + 0.022
	bs.enamelGreen.addBox(0, caseY0+0.011, 0, caseW, 0.022, caseD) // bottom pan
	// Front, back, left, right case walls.
	bs.enamelGreen.addBox(0, (trayFloorY+caseY1)*0.5, caseD*0.5-wallT*0.5, caseW, caseY1-trayFloorY, wallT)
	bs.enamelGreen.addBox(0, (trayFloorY+caseY1)*0.5, -caseD*0.5+wallT*0.5, caseW, caseY1-trayFloorY, wallT)
	bs.enamelGreen.addBox(-caseW*0.5+wallT*0.5, (trayFloorY+caseY1)*0.5, 0, wallT, caseY1-trayFloorY, caseD-2*wallT)
	bs.enamelGreen.addBox(caseW*0.5-wallT*0.5, (trayFloorY+caseY1)*0.5, 0, wallT, caseY1-trayFloorY, caseD-2*wallT)
	// Rolled upper rim lip around case perimeter.
	rimH := 0.007
	bs.enamelGreen.addBox(0, caseY1+rimH*0.5, caseD*0.5-0.005, caseW+0.006, rimH, 0.012)
	bs.enamelGreen.addBox(0, caseY1+rimH*0.5, -caseD*0.5+0.005, caseW+0.006, rimH, 0.012)
	bs.enamelGreen.addBox(-caseW*0.5+0.005, caseY1+rimH*0.5, 0, 0.012, rimH, caseD)
	bs.enamelGreen.addBox(caseW*0.5-0.005, caseY1+rimH*0.5, 0, 0.012, rimH, caseD)

	// Inner drip tray divider & corner rivets.
	bs.chrome.addBox(0, trayFloorY+0.003, 0, caseW-0.032, 0.004, caseD-0.032)
	for _, sx := range []float64{-1, 1} {
		// Brass front clasp latches.
		bs.brass.addBox(sx*0.145, caseY0+caseH*0.62, caseD*0.5+0.004, 0.022, 0.026, 0.007)
		bs.brass.addCylinder(
			[3]float64{sx * 0.145, caseY0 + caseH*0.50, caseD*0.5 + 0.007},
			[3]float64{sx * 0.145, caseY0 + caseH*0.76, caseD*0.5 + 0.007},
			0.0035, 0.0035, 8, true, true,
		)
		// Rear brass hinge barrels.
		bs.brass.addCylinder(
			[3]float64{sx*0.16 - 0.018, caseY1 + 0.005, -caseD*0.5 - 0.004},
			[3]float64{sx*0.16 + 0.018, caseY1 + 0.005, -caseD*0.5 - 0.004},
			0.0055, 0.0055, 10, true, true,
		)
	}
	// Front folding wire carry handle.
	bs.chrome.addTubePath([][3]float64{
		{-0.062, caseY0 + 0.034, caseD*0.5 + 0.002},
		{-0.062, caseY0 + 0.022, caseD*0.5 + 0.022},
		{0.062, caseY0 + 0.022, caseD*0.5 + 0.022},
		{0.062, caseY0 + 0.034, caseD*0.5 + 0.002},
	}, 0.004, 8, true)

	// 3. Hinged windscreen lid (tilted slightly back ~100 deg) + wing side-baffle windshields.
	lidH := caseD
	lidTilt := 0.18 // radians back from vertical
	lidUp := [3]float64{0, math.Cos(lidTilt), -math.Sin(lidTilt)}
	lidFwd := [3]float64{0, math.Sin(lidTilt), math.Cos(lidTilt)}
	lidRight := [3]float64{1, 0, 0}
	hingeY := caseY1 + 0.006
	hingeZ := -caseD*0.5 - 0.002
	lidCenter := [3]float64{
		0,
		hingeY + lidUp[1]*lidH*0.5,
		hingeZ + lidUp[2]*lidH*0.5,
	}
	// Main lid back panel.
	bs.enamelGreen.addOrientedBox(lidCenter, lidRight, lidUp, lidFwd, caseW*0.5, lidH*0.5, 0.005)
	// Folded top & side flanges of the lid.
	topFlangeC := mcstStoveVecAdd(lidCenter, mcstStoveVecAdd(mcstStoveVecScale(lidUp, lidH*0.5-0.004), mcstStoveVecScale(lidFwd, 0.016)))
	bs.enamelGreen.addOrientedBox(topFlangeC, lidRight, lidUp, lidFwd, caseW*0.5, 0.004, 0.016)
	for _, sx := range []float64{-1, 1} {
		flangeC := mcstStoveVecAdd(lidCenter, mcstStoveVecAdd(mcstStoveVecScale(lidRight, sx*(caseW*0.5-0.004)), mcstStoveVecScale(lidFwd, 0.015)))
		bs.enamelGreen.addOrientedBox(flangeC, lidRight, lidUp, lidFwd, 0.004, lidH*0.5, 0.015)

		// Hinged wing side-baffle windshields angled slightly outward.
		baffleW := 0.19
		baffleH := 0.21
		splay := sx * 0.14
		bRight := [3]float64{math.Cos(splay), 0, -math.Sin(splay)}
		bFwd := [3]float64{math.Sin(splay), 0, math.Cos(splay)}
		bUp := [3]float64{0, 1, 0}
		bx := sx * (caseW*0.5 - 0.008 + math.Abs(math.Sin(splay))*baffleW*0.5)
		bz := -caseD*0.5 + baffleW*0.5 + 0.01
		by := caseY1 + baffleH*0.5
		bs.enamelGreen.addOrientedBox([3]float64{bx, by, bz}, bRight, bUp, bFwd, 0.004, baffleH*0.5, baffleW*0.5)
		// Chrome retaining wire clip hooking baffle to case rim.
		bs.chrome.addCylinder(
			[3]float64{sx * (caseW*0.5 - 0.006), caseY1 + 0.004, bz + 0.04},
			[3]float64{bx, caseY1 + 0.055, bz + 0.03},
			0.0025, 0.0025, 6, true, true,
		)
	}

	// 4. Twin burners + cast-iron manifold + front brass control valves.
	burnerY := trayFloorY + 0.036
	burnerXs := [2]float64{-0.118, 0.118} // left = auxiliary, right = primary
	// Manifold tube linking left and right burners.
	bs.castIron.addCylinder(
		[3]float64{burnerXs[0], trayFloorY + 0.019, 0},
		[3]float64{burnerXs[1], trayFloorY + 0.019, 0},
		0.012, 0.012, 12, true, true,
	)
	for i, bx := range burnerXs {
		// Burner bowl base.
		bs.castIron.addLathe(bx, 0, [][2]float64{
			{0.016, trayFloorY + 0.004},
			{0.022, trayFloorY + 0.018},
			{0.038, burnerY - 0.008},
			{0.042, burnerY - 0.002},
			{0.036, burnerY},
		}, 18, true, true)
		// Stacked corrugated chrome burner rings.
		for r := 0; r < 3; r++ {
			ry := burnerY + float64(r)*0.0055
			bs.chrome.addCylinder([3]float64{bx, ry, 0}, [3]float64{bx, ry + 0.004, 0}, 0.035-float64(r)*0.001, 0.035-float64(r)*0.001, 18, true, true)
		}
		// Brass center cap screw.
		bs.brass.addCylinder([3]float64{bx, burnerY + 0.015, 0}, [3]float64{bx, burnerY + 0.020, 0}, 0.007, 0.006, 10, true, true)

		// Auxiliary valve on the left front, primary valve shaft on the right front.
		valveZ0 := 0.0
		valveZ1 := caseD*0.5 + 0.026
		bs.brass.addCylinder([3]float64{bx, trayFloorY + 0.022, valveZ0}, [3]float64{bx, trayFloorY + 0.022, valveZ1}, 0.0055, 0.0055, 10, true, true)
		// Red/black knurled control wheel.
		wheelMat := &bs.enamelRed
		if i == 0 {
			wheelMat = &bs.rubber
		}
		wheelMat.addCylinder([3]float64{bx, trayFloorY + 0.022, valveZ1}, [3]float64{bx, trayFloorY + 0.022, valveZ1 + 0.011}, 0.015, 0.014, 14, true, true)
		bs.brass.addCylinder([3]float64{bx, trayFloorY + 0.022, valveZ1 + 0.011}, [3]float64{bx, trayFloorY + 0.022, valveZ1 + 0.014}, 0.005, 0.005, 8, true, true)
	}

	// 5. Brushed chrome wire cooking grate over the burner pan.
	grateY := caseY1 + 0.009
	grateW := caseW - 0.036
	grateD := caseD - 0.036
	gRad := 0.0032
	// Perimeter frame.
	bs.chrome.addTubePath([][3]float64{
		{-grateW * 0.5, grateY, -grateD * 0.5},
		{grateW * 0.5, grateY, -grateD * 0.5},
		{grateW * 0.5, grateY, grateD * 0.5},
		{-grateW * 0.5, grateY, grateD * 0.5},
		{-grateW * 0.5, grateY, -grateD * 0.5},
	}, gRad, 8, false)
	// Longitudinal grate bars.
	for i := 1; i <= 5; i++ {
		z := -grateD*0.5 + float64(i)*grateD/6.0
		bs.chrome.addCylinder([3]float64{-grateW * 0.5, grateY, z}, [3]float64{grateW * 0.5, grateY, z}, gRad*0.85, gRad*0.85, 8, true, true)
	}
	// Cross grate ribs around each burner.
	for _, x := range []float64{-0.175, -0.062, 0.0, 0.062, 0.175} {
		bs.chrome.addCylinder([3]float64{x, grateY - 0.003, -grateD * 0.5}, [3]float64{x, grateY - 0.003, grateD * 0.5}, gRad*0.85, gRad*0.85, 8, true, true)
	}

	// 6. Iconic red side cylindrical liquid-fuel tank mounted on right front brackets.
	tankY := caseY0 + caseH*0.54
	tankZ := caseD*0.5 + 0.052
	tankX0 := 0.015
	tankX1 := 0.255
	tankR := 0.035
	// Main cylindrical barrel + domed end caps.
	bs.enamelRed.addCylinder([3]float64{tankX0, tankY, tankZ}, [3]float64{tankX1, tankY, tankZ}, tankR, tankR, 20, false, false)
	bs.enamelRed.addCylinder([3]float64{tankX0, tankY, tankZ}, [3]float64{tankX0 - 0.014, tankY, tankZ}, tankR, tankR*0.55, 20, false, true)
	bs.enamelRed.addCylinder([3]float64{tankX1, tankY, tankZ}, [3]float64{tankX1 + 0.014, tankY, tankZ}, tankR, tankR*0.55, 20, false, true)
	// Mounting brackets hanging on front case rim.
	for _, bx := range []float64{0.055, 0.215} {
		bs.chrome.addBox(bx, tankY+tankR*0.65, caseD*0.5+0.025, 0.012, 0.008, 0.052)
	}
	// Brass fuel filler cap on top of tank.
	bs.brass.addCylinder([3]float64{0.075, tankY + tankR*0.92, tankZ}, [3]float64{0.075, tankY + tankR + 0.016, tankZ}, 0.013, 0.014, 14, true, true)
	// Brass plunger pump shaft & T-knob on right end of tank.
	bs.brass.addCylinder([3]float64{tankX1 + 0.012, tankY, tankZ}, [3]float64{tankX1 + 0.044, tankY, tankZ}, 0.007, 0.007, 10, true, true)
	bs.brass.addCylinder([3]float64{tankX1 + 0.044, tankY, tankZ}, [3]float64{tankX1 + 0.054, tankY, tankZ}, 0.015, 0.014, 14, true, true)
	// Brass generator fuel tube feeding from tank into primary burner.
	bs.brass.addTubePath([][3]float64{
		{0.118, tankY + 0.008, tankZ - tankR*0.8},
		{0.118, trayFloorY + 0.028, caseD*0.5 + 0.005},
		{0.118, trayFloorY + 0.028, 0.038},
	}, 0.0045, 8, true)

	// 7. Emissive blue-cyan gas flame rings when lit.
	if lit {
		for _, bx := range burnerXs {
			flameY := burnerY + 0.015
			// Inner glowing flame ring base.
			bs.flameBlue.addCylinder([3]float64{bx, flameY, 0}, [3]float64{bx, flameY + 0.005, 0}, 0.036, 0.038, 18, true, true)
			petals := 16
			for p := 0; p < petals; p++ {
				ang := (float64(p) + rng.Float64()*0.25) / float64(petals) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				base := [3]float64{bx + 0.034*ca, flameY + 0.002, 0.034 * sa}
				dir := [3]float64{0.55 * ca, 0.82 + rng.Float64()*0.15, 0.55 * sa}
				flen := 0.020 + rng.Float64()*0.009
				bs.flameBlue.addFlamePetal(base, dir, 0.0055, flen)
			}
		}
	}

	// 8. Style-matched cookware: left = blue-enamel coffee percolator, right = cast-iron frying skillet.
	if cookware {
		potY := grateY + gRad
		// Left burner: classic blue-enamel camp coffee percolator.
		px := burnerXs[0] + (rng.Float64()-0.5)*0.008
		pz := (rng.Float64() - 0.5) * 0.008
		bs.enamelBlue.addLathe(px, pz, [][2]float64{
			{0.056, potY},
			{0.060, potY + 0.010},
			{0.056, potY + 0.055},
			{0.048, potY + 0.118},
			{0.051, potY + 0.124}, // rolled rim
			{0.046, potY + 0.126},
		}, 20, true, false)
		// Domed percolator lid.
		bs.enamelBlue.addLathe(px, pz, [][2]float64{
			{0.049, potY + 0.125},
			{0.045, potY + 0.138},
			{0.030, potY + 0.149},
			{0.015, potY + 0.153},
		}, 18, false, true)
		// Chrome/glass percolator dome knob on top of lid.
		bs.chrome.addLathe(px, pz, [][2]float64{
			{0.012, potY + 0.152},
			{0.016, potY + 0.163},
			{0.013, potY + 0.172},
			{0.004, potY + 0.175},
		}, 14, true, true)
		// Curved pour spout pointing toward -X.
		bs.enamelBlue.addTubePath([][3]float64{
			{px - 0.052, potY + 0.040, pz},
			{px - 0.072, potY + 0.078, pz},
			{px - 0.082, potY + 0.118, pz},
			{px - 0.090, potY + 0.130, pz},
		}, 0.0085, 10, true)
		// Loop handle on +X side.
		bs.enamelBlue.addTubePath([][3]float64{
			{px + 0.048, potY + 0.110, pz},
			{px + 0.078, potY + 0.105, pz},
			{px + 0.082, potY + 0.065, pz},
			{px + 0.072, potY + 0.032, pz},
			{px + 0.055, potY + 0.028, pz},
		}, 0.0055, 8, true)

		// Right burner: seasoned cast-iron frying skillet.
		sx := burnerXs[1] + (rng.Float64()-0.5)*0.008
		sz := (rng.Float64() - 0.5) * 0.008
		bs.castIron.addLathe(sx, sz, [][2]float64{
			{0.072, potY},
			{0.078, potY + 0.006},
			{0.092, potY + 0.038},
			{0.087, potY + 0.040},
			{0.073, potY + 0.008},
		}, 24, true, false)
		// Flat inner skillet floor.
		bs.castIron.addCylinder([3]float64{sx, potY + 0.002, sz}, [3]float64{sx, potY + 0.008, sz}, 0.074, 0.074, 24, true, true)
		// Skillet long handle angled slightly forward-right.
		hAng := 0.55 + (rng.Float64()-0.5)*0.15
		hr := [3]float64{math.Cos(hAng), 0, math.Sin(hAng)}
		hf := [3]float64{-math.Sin(hAng), 0, math.Cos(hAng)}
		hu := [3]float64{0, 1, 0}
		hCenter := [3]float64{sx + hr[0]*0.140, potY + 0.041, sz + hr[2]*0.140}
		bs.castIron.addOrientedBox(hCenter, hr, hu, hf, 0.056, 0.0045, 0.012)
		// Opposite helper tab.
		tabCenter := [3]float64{sx - hr[0]*0.096, potY + 0.038, sz - hr[2]*0.096}
		bs.castIron.addOrientedBox(tabCenter, hr, hu, hf, 0.014, 0.004, 0.018)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Backpacking Isobutane Jet-Stove (Canister)
// -----------------------------------------------------------------------------

func mcstStoveBuildCanister(bs *mcstStoveBuilderSet, rng *rand.Rand, lit, cookware bool) {
	// Natural coordinates in metres: ~0.16 W x 0.16 D x 0.24 H.
	tripodH := 0.010
	canR := 0.055
	canY0 := tripodH
	canH := 0.082

	// 1. Folding 3-leg canister stabilizer tripod grounded at y = 0.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + 0.35
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := [3]float64{ca, 0, sa}
		rz := [3]float64{-sa, 0, ca}
		ry := [3]float64{0, 1, 0}
		// Outer leg arm.
		bs.rubber.addOrientedBox([3]float64{ca * 0.056, 0.006, sa * 0.056}, rx, ry, rz, 0.032, 0.005, 0.007)
		// Foot pad resting at y = 0.
		bs.rubber.addCylinder([3]float64{ca * 0.084, 0, sa * 0.084}, [3]float64{ca * 0.084, 0.010, sa * 0.084}, 0.008, 0.007, 10, true, true)
		// Rim clip holding canister base.
		bs.rubber.addOrientedBox([3]float64{ca * (canR + 0.002), canY0 + 0.008, sa * (canR + 0.002)}, rx, ry, rz, 0.005, 0.009, 0.009)
	}
	// Center stabilizer hub.
	bs.rubber.addCylinder([3]float64{0, 0.002, 0}, [3]float64{0, tripodH + 0.002, 0}, 0.018, 0.018, 12, true, true)

	// 2. Threaded dome-shouldered isobutane gas canister.
	bs.enamelGreen.addLathe(0, 0, [][2]float64{
		{canR * 0.96, canY0},
		{canR + 0.002, canY0 + 0.004}, // crimped bottom rim
		{canR, canY0 + 0.008},
		{canR, canY0 + canH*0.64},
		{canR * 0.92, canY0 + canH*0.78},
		{canR * 0.72, canY0 + canH*0.90},
		{canR * 0.42, canY0 + canH*0.97},
		{0.014, canY0 + canH},
	}, 26, true, true)
	// Decorative safety stripe band around canister waist.
	bs.enamelRed.addCylinder(
		[3]float64{0, canY0 + canH*0.28, 0},
		[3]float64{0, canY0 + canH*0.44, 0},
		canR+0.0008, canR+0.0008, 26, false, false,
	)

	// 3. Brass Lindal threaded valve collar + machined titanium/chrome stove stem.
	collarY0 := canY0 + canH
	collarY1 := collarY0 + 0.013
	bs.brass.addCylinder([3]float64{0, collarY0, 0}, [3]float64{0, collarY1, 0}, 0.014, 0.013, 18, true, true)

	stemY0 := collarY1
	stemY1 := stemY0 + 0.044
	bs.chrome.addLathe(0, 0, [][2]float64{
		{0.013, stemY0},
		{0.015, stemY0 + 0.006},
		{0.011, stemY0 + 0.014},
		{0.009, stemY0 + 0.032},
		{0.014, stemY0 + 0.039},
		{0.024, stemY1}, // flared burner head cup
		{0.022, stemY1 + 0.005},
	}, 20, true, true)
	// Brass micro-perforated burner head crown.
	bs.brass.addCylinder([3]float64{0, stemY1 + 0.002, 0}, [3]float64{0, stemY1 + 0.007, 0}, 0.020, 0.018, 20, true, true)

	// Fold-out brass wire flame-control valve bail on +X side.
	valveY := stemY0 + 0.013
	bs.brass.addCylinder([3]float64{0.012, valveY, 0}, [3]float64{0.025, valveY, 0}, 0.0045, 0.0045, 10, true, true)
	bs.chrome.addTubePath([][3]float64{
		{0.024, valveY + 0.004, 0.003},
		{0.056, valveY + 0.012, 0.010},
		{0.062, valveY, 0.0},
		{0.056, valveY - 0.012, -0.010},
		{0.024, valveY - 0.004, -0.003},
	}, 0.0022, 8, true)

	// Piezo igniter housing & rubber click button on -X side.
	bs.castIron.addBox(-0.018, stemY0+0.018, 0.008, 0.010, 0.022, 0.010)
	bs.enamelRed.addCylinder([3]float64{-0.018, stemY0 + 0.007, 0.008}, [3]float64{-0.018, stemY0 + 0.001, 0.008}, 0.0045, 0.0045, 8, true, true)
	bs.chrome.addTubePath([][3]float64{
		{-0.018, stemY0 + 0.029, 0.008},
		{-0.022, stemY1 + 0.004, 0.006},
	}, 0.0018, 6, true)

	// 4. Four folding spider pot-support arms with serrated top grip teeth.
	supportTopY := stemY1 + 0.016
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := [3]float64{ca, 0, sa}
		rz := [3]float64{-sa, 0, ca}
		ry := [3]float64{0, 1, 0}
		// Vertical hinge bracket on stem.
		bs.chrome.addOrientedBox([3]float64{ca * 0.018, stemY1 - 0.004, sa * 0.018}, rx, ry, rz, 0.005, 0.010, 0.0025)
		// Angled strut rising to support shoulder.
		bs.chrome.addCylinder(
			[3]float64{ca * 0.019, stemY1 - 0.008, sa * 0.019},
			[3]float64{ca * 0.056, supportTopY - 0.002, sa * 0.056},
			0.003, 0.0028, 8, true, true,
		)
		// Horizontal top pot-rest blade.
		bs.chrome.addOrientedBox([3]float64{ca * 0.044, supportTopY - 0.002, sa * 0.044}, rx, ry, rz, 0.022, 0.003, 0.002)
		// Serrated grip teeth along the top edge.
		for k := 0; k < 3; k++ {
			rTooth := 0.032 + float64(k)*0.013
			bs.chrome.addOrientedBox([3]float64{ca * rTooth, supportTopY + 0.002, sa * rTooth}, rx, ry, rz, 0.003, 0.0025, 0.0018)
		}
	}

	// 5. Emissive radial blue jet-flame crown when lit.
	if lit {
		flameY := stemY1 + 0.006
		bs.flameBlue.addCylinder([3]float64{0, flameY, 0}, [3]float64{0, flameY + 0.005, 0}, 0.018, 0.021, 16, true, true)
		petals := 18
		for p := 0; p < petals; p++ {
			ang := (float64(p) + rng.Float64()*0.2) / float64(petals) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			base := [3]float64{0.017 * ca, flameY + 0.002, 0.017 * sa}
			dir := [3]float64{0.68 * ca, 0.72 + rng.Float64()*0.12, 0.68 * sa}
			flen := 0.018 + rng.Float64()*0.007
			bs.flameBlue.addFlamePetal(base, dir, 0.0038, flen)
		}
	}

	// 6. Titanium backpacking mug pot with folding D-wire handles and vented lid.
	if cookware {
		mugY0 := supportTopY + 0.003
		mugH := 0.095
		mugR := 0.048
		bs.chrome.addLathe(0, 0, [][2]float64{
			{mugR * 0.94, mugY0},
			{mugR, mugY0 + 0.005},
			{mugR, mugY0 + mugH*0.33},
			{mugR + 0.0015, mugY0 + mugH*0.35}, // volume graduation bead
			{mugR, mugY0 + mugH*0.37},
			{mugR, mugY0 + mugH*0.66},
			{mugR + 0.0015, mugY0 + mugH*0.68}, // second graduation bead
			{mugR, mugY0 + mugH*0.70},
			{mugR, mugY0 + mugH - 0.004},
			{mugR + 0.003, mugY0 + mugH}, // rolled lip
			{mugR - 0.002, mugY0 + mugH},
		}, 24, true, false)

		// Recessed titanium lid + folding lift D-ring tab.
		lidY := mugY0 + mugH
		bs.chrome.addLathe(0, 0, [][2]float64{
			{mugR + 0.002, lidY},
			{mugR + 0.001, lidY + 0.005},
			{mugR * 0.85, lidY + 0.007},
			{0.005, lidY + 0.008},
		}, 24, false, true)
		bs.chrome.addTubePath([][3]float64{
			{-0.012, lidY + 0.007, 0},
			{-0.010, lidY + 0.020, 0},
			{0.010, lidY + 0.020, 0},
			{0.012, lidY + 0.007, 0},
		}, 0.002, 8, true)

		// Twin folding D-wire side handles on +Z side (rotated slightly by seed).
		hRot := (rng.Float64() - 0.5) * 0.35
		for _, side := range []float64{-1, 1} {
			a0 := math.Pi*0.5 + hRot + side*0.16
			a1 := math.Pi*0.5 + hRot + side*0.42
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			rOut := mugR + 0.028
			bs.chrome.addTubePath([][3]float64{
				{c0 * mugR, mugY0 + mugH*0.78, s0 * mugR},
				{c1 * rOut, mugY0 + mugH*0.76, s1 * rOut},
				{c1 * rOut, mugY0 + mugH*0.24, s1 * rOut},
				{c0 * mugR, mugY0 + mugH*0.22, s0 * mugR},
			}, 0.0022, 8, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Wilderness Canvas-Tent Wood-Burning Stove (Cast-Iron / Sheet-Iron)
// -----------------------------------------------------------------------------

func mcstStoveBuildWoodstove(bs *mcstStoveBuilderSet, rng *rand.Rand, lit, cookware bool) {
	// Natural coordinates in metres: ~0.46 W x 0.54 D x 1.35 H (with tall stovepipe).
	legH := 0.24
	boxW := 0.30
	boxH := 0.25
	boxD := 0.44
	boxY0 := legH
	boxY1 := boxY0 + boxH

	// 1. Four splayed folding tubular steel legs with foot pads grounded at y = 0.
	legCorners := [4][2]float64{
		{-1, -1},
		{1, -1},
		{1, 1},
		{-1, 1},
	}
	for _, c := range legCorners {
		topP := [3]float64{c[0] * (boxW*0.5 - 0.028), boxY0 + 0.010, c[1] * (boxD*0.5 - 0.036)}
		botP := [3]float64{c[0] * (boxW*0.5 + 0.042), 0.008, c[1] * (boxD*0.5 + 0.034)}
		bs.castIron.addCylinder(botP, topP, 0.011, 0.012, 10, true, true)
		// Foot pad resting on y = 0.
		bs.castIron.addCylinder([3]float64{botP[0], 0, botP[2]}, [3]float64{botP[0], 0.009, botP[2]}, 0.018, 0.016, 12, true, true)
		// Mounting bracket collar.
		bs.brass.addCylinder([3]float64{topP[0], boxY0 - 0.012, topP[2]}, [3]float64{topP[0], boxY0 + 0.004, topP[2]}, 0.015, 0.015, 10, true, true)
	}
	// Side cross-brace rods between front and rear legs.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (boxW*0.5 + 0.016)
		bs.castIron.addCylinder([3]float64{lx, legH * 0.42, -boxD*0.5 - 0.005}, [3]float64{lx, legH * 0.42, boxD*0.5 + 0.005}, 0.006, 0.006, 8, true, true)
	}

	// 2. Heavy sheet-iron firebox body + overhanging cast-iron cooking top plate.
	bs.castIron.addBox(0, (boxY0+boxY1)*0.5, 0, boxW, boxH, boxD)
	// Reinforced corner angle-iron ribs along side walls.
	for _, sx := range []float64{-1, 1} {
		bs.castIron.addBox(sx*(boxW*0.5+0.004), boxY0+0.012, 0, 0.008, 0.016, boxD+0.008)
		bs.castIron.addBox(sx*(boxW*0.5+0.004), boxY1-0.012, 0, 0.008, 0.016, boxD+0.008)
	}
	// Overhanging top cookplate.
	plateY := boxY1 + 0.008
	bs.castIron.addBox(0, plateY, 0, boxW+0.028, 0.016, boxD+0.028)
	// Removable circular stove-eye ring plate on front half of cookplate.
	eyeZ := 0.085
	bs.castIron.addCylinder([3]float64{0, plateY + 0.008, eyeZ}, [3]float64{0, plateY + 0.012, eyeZ}, 0.086, 0.084, 22, true, true)
	bs.chrome.addCylinder([3]float64{0, plateY + 0.011, eyeZ}, [3]float64{0, plateY + 0.013, eyeZ}, 0.088, 0.088, 22, false, false)

	// Left & right folding chrome wire drying/warming shelves.
	shelfY := boxY1 - 0.018
	for _, sx := range []float64{-1, 1} {
		xIn := sx * (boxW*0.5 + 0.005)
		xOut := sx * (boxW*0.5 + 0.085)
		bs.chrome.addTubePath([][3]float64{
			{xIn, shelfY, -boxD * 0.38},
			{xOut, shelfY, -boxD * 0.36},
			{xOut, shelfY, boxD * 0.36},
			{xIn, shelfY, boxD * 0.38},
		}, 0.004, 8, true)
		for k := -2; k <= 2; k++ {
			z := float64(k) * boxD * 0.14
			bs.chrome.addCylinder([3]float64{xIn, shelfY, z}, [3]float64{xOut, shelfY, z}, 0.003, 0.003, 6, true, true)
		}
		// Diagonal support strut under shelf.
		for _, sz := range []float64{-1, 1} {
			bs.chrome.addCylinder(
				[3]float64{xIn, boxY0 + 0.045, sz * boxD * 0.30},
				[3]float64{xOut - sx*0.012, shelfY, sz * boxD * 0.30},
				0.003, 0.003, 6, true, true,
			)
		}
	}

	// 3. Front firebox door with hinges, brass latch, rotary draft intake, and ember viewing window.
	frontZ := boxD * 0.5
	doorW := boxW * 0.72
	doorH := boxH * 0.74
	doorCY := (boxY0 + boxY1) * 0.5
	// Door frame border (4 bars around window recess).
	winW := doorW * 0.60
	winH := doorH * 0.44
	winCY := doorCY + 0.018
	// Outer door backing surround.
	bs.castIron.addBox(0, doorCY, frontZ+0.008, doorW, doorH, 0.012)
	// Window bezel frame protruding forward.
	bezelT := 0.014
	bs.castIron.addBox(0, winCY+winH*0.5+bezelT*0.5, frontZ+0.018, winW+2*bezelT, bezelT, 0.012)
	bs.castIron.addBox(0, winCY-winH*0.5-bezelT*0.5, frontZ+0.018, winW+2*bezelT, bezelT, 0.012)
	bs.castIron.addBox(-winW*0.5-bezelT*0.5, winCY, frontZ+0.018, bezelT, winH, 0.012)
	bs.castIron.addBox(winW*0.5+bezelT*0.5, winCY, frontZ+0.018, bezelT, winH, 0.012)
	// Vertical protective grate bars across ember window.
	for k := -1; k <= 1; k++ {
		bx := float64(k) * winW * 0.26
		bs.castIron.addCylinder(
			[3]float64{bx, winCY - winH*0.5, frontZ + 0.022},
			[3]float64{bx, winCY + winH*0.5, frontZ + 0.022},
			0.0035, 0.0035, 8, true, true,
		)
	}
	// Left-side door hinge pins.
	for _, hy := range []float64{doorCY - doorH*0.30, doorCY + doorH*0.30} {
		bs.brass.addCylinder([3]float64{-doorW*0.5 - 0.004, hy - 0.014, frontZ + 0.012}, [3]float64{-doorW*0.5 - 0.004, hy + 0.014, frontZ + 0.012}, 0.006, 0.006, 10, true, true)
	}
	// Right-side brass turn-latch handle with coiled grip.
	bs.brass.addCylinder([3]float64{doorW*0.5 - 0.008, doorCY, frontZ + 0.012}, [3]float64{doorW*0.5 - 0.008, doorCY, frontZ + 0.036}, 0.006, 0.006, 10, true, true)
	bs.brass.addCylinder([3]float64{doorW*0.5 - 0.008, doorCY, frontZ + 0.034}, [3]float64{doorW*0.5 + 0.028, doorCY - 0.022, frontZ + 0.044}, 0.007, 0.008, 10, true, true)
	// Rotary brass draft-intake air damper wheel below window.
	damperY := doorCY - doorH*0.32
	bs.brass.addCylinder([3]float64{0, damperY, frontZ + 0.013}, [3]float64{0, damperY, frontZ + 0.022}, 0.024, 0.022, 16, true, true)
	bs.brass.addBox(0, damperY, frontZ+0.024, 0.034, 0.007, 0.007)

	// 4. Emissive glowing orange wood embers inside window & draft slots when lit.
	if lit {
		// Glowing firebox window backdrop plate.
		bs.emberOrange.addBox(0, winCY, frontZ+0.0155, winW*0.96, winH*0.94, 0.004)
		// Jagged glowing ember chunks & flame tongues across window.
		for i := 0; i < 6; i++ {
			ex := (float64(i)/5.0 - 0.5) * winW * 0.78
			ey := winCY - winH*0.26 + rng.Float64()*0.012
			bs.emberOrange.addFlamePetal(
				[3]float64{ex, ey, frontZ + 0.018},
				[3]float64{(rng.Float64() - 0.5) * 0.25, 1.0, 0.15},
				0.009+rng.Float64()*0.004,
				0.032+rng.Float64()*0.018,
			)
		}
		// Subtle warm ember glow behind the rotary draft damper.
		bs.emberOrange.addCylinder([3]float64{0, damperY, frontZ + 0.0135}, [3]float64{0, damperY, frontZ + 0.016}, 0.016, 0.016, 12, true, true)
	}

	// 5. Rear flue collar with brass damper + tall segmented stovepipe chimney + spark-arrestor rain cap.
	pipeZ := -boxD*0.5 + 0.095
	pipeY0 := plateY + 0.008
	pipeR := 0.044
	// Cast-iron flanged flue collar.
	bs.castIron.addLathe(0, pipeZ, [][2]float64{
		{pipeR + 0.014, pipeY0},
		{pipeR + 0.014, pipeY0 + 0.010},
		{pipeR + 0.004, pipeY0 + 0.016},
		{pipeR + 0.003, pipeY0 + 0.055},
	}, 20, true, false)
	// Manual brass flue damper rod & thumb tab.
	bs.brass.addCylinder([3]float64{-pipeR - 0.008, pipeY0 + 0.038, pipeZ}, [3]float64{pipeR + 0.036, pipeY0 + 0.038, pipeZ}, 0.004, 0.004, 8, true, true)
	bs.brass.addBox(pipeR+0.038, pipeY0+0.038, pipeZ, 0.010, 0.024, 0.005)

	// 4 stacked segmented stovepipe sections with chrome crimped seam collars.
	segH := 0.19
	curY := pipeY0 + 0.052
	for s := 0; s < 4; s++ {
		rBot := pipeR - float64(s)*0.0012
		rTop := rBot - 0.0010
		bs.castIron.addCylinder([3]float64{0, curY, pipeZ}, [3]float64{0, curY + segH, pipeZ}, rBot, rTop, 20, false, false)
		// Crimped seam collar ring between segments.
		bs.chrome.addCylinder([3]float64{0, curY - 0.004, pipeZ}, [3]float64{0, curY + 0.008, pipeZ}, rBot+0.003, rBot+0.003, 20, true, true)
		curY += segH
	}
	// Spark-arrestor mesh struts + conical rain cap at top of chimney.
	capBaseY := curY
	capTopY := curY + 0.055
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.chrome.addCylinder(
			[3]float64{ca * (pipeR - 0.006), capBaseY, pipeZ + sa*(pipeR-0.006)},
			[3]float64{ca * (pipeR - 0.004), capTopY, pipeZ + sa*(pipeR-0.004)},
			0.003, 0.003, 6, true, true,
		)
	}
	bs.castIron.addLathe(0, pipeZ, [][2]float64{
		{pipeR + 0.032, capTopY - 0.004},
		{pipeR + 0.030, capTopY + 0.004},
		{pipeR * 0.42, capTopY + 0.028},
		{0.004, capTopY + 0.038},
	}, 20, true, true)

	// 6. Heavy cast-iron tea kettle sitting on the front stove-eye plate.
	if cookware {
		kettleY0 := plateY + 0.012
		kx := (rng.Float64() - 0.5) * 0.010
		kz := eyeZ + (rng.Float64()-0.5)*0.010
		bs.castIron.addLathe(kx, kz, [][2]float64{
			{0.064, kettleY0},
			{0.072, kettleY0 + 0.008},
			{0.088, kettleY0 + 0.042},
			{0.086, kettleY0 + 0.078},
			{0.068, kettleY0 + 0.106},
			{0.046, kettleY0 + 0.118},
			{0.048, kettleY0 + 0.124},
		}, 22, true, false)
		// Domed kettle lid + brass finial knob.
		bs.castIron.addLathe(kx, kz, [][2]float64{
			{0.046, kettleY0 + 0.122},
			{0.042, kettleY0 + 0.134},
			{0.024, kettleY0 + 0.143},
			{0.008, kettleY0 + 0.146},
		}, 18, false, true)
		bs.brass.addLathe(kx, kz, [][2]float64{
			{0.007, kettleY0 + 0.145},
			{0.013, kettleY0 + 0.156},
			{0.011, kettleY0 + 0.164},
			{0.003, kettleY0 + 0.167},
		}, 14, true, true)
		// S-curved gooseneck pour spout pointing toward +X/+Z.
		sAng := 0.35 + (rng.Float64()-0.5)*0.20
		cs, ss := math.Cos(sAng), math.Sin(sAng)
		bs.castIron.addTubePath([][3]float64{
			{kx + cs*0.074, kettleY0 + 0.044, kz + ss*0.074},
			{kx + cs*0.106, kettleY0 + 0.062, kz + ss*0.106},
			{kx + cs*0.122, kettleY0 + 0.106, kz + ss*0.122},
			{kx + cs*0.136, kettleY0 + 0.126, kz + ss*0.136},
		}, 0.010, 10, true)
		// Arched chrome wire bail handle spanning over the kettle lid.
		bailPts := make([][3]float64, 0, 11)
		for i := 0; i <= 10; i++ {
			t := float64(i) / 10.0
			ang := math.Pi * t
			rad := 0.078
			bx := kx - ss*math.Cos(ang)*rad
			bz := kz + cs*math.Cos(ang)*rad
			by := kettleY0 + 0.108 + math.Sin(ang)*0.095
			bailPts = append(bailPts, [3]float64{bx, by, bz})
		}
		bs.chrome.addTubePath(bailPts, 0.004, 8, true)
		// Coiled brass handle grip at apex of bail.
		bs.brass.addCylinder(
			[3]float64{kx - ss*0.024, kettleY0 + 0.203, kz + cs*0.024},
			[3]float64{kx + ss*0.024, kettleY0 + 0.203, kz - cs*0.024},
			0.0085, 0.0085, 12, true, true,
		)
	}
}

// -----------------------------------------------------------------------------
// Grounding, Scaling, Tangents, and GLB Assembly
// -----------------------------------------------------------------------------

func mcstStoveComputeBounds(bs *mcstStoveBuilderSet) scenecore4.Box {
	bounds := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	for _, m := range bs.all() {
		for _, p := range m.pos {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
	}
	return bounds
}

func mcstStoveGroundAndFit(bs *mcstStoveBuilderSet, targetW, targetD, targetH float64) {
	b := mcstStoveComputeBounds(bs)
	if math.IsInf(b.Min[0], 1) {
		return
	}
	curW := b.Max[0] - b.Min[0]
	curH := b.Max[1] - b.Min[1]
	curD := b.Max[2] - b.Min[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}

	cx := 0.5 * (b.Min[0] + b.Max[0])
	cz := 0.5 * (b.Min[2] + b.Max[2])
	minY := b.Min[1]

	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD

	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz

	for _, m := range bs.all() {
		for i := range m.pos {
			p := m.pos[i]
			m.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := m.nrm[i]
			nx := float64(n.X) * invX
			ny := float64(n.Y) * invY
			nz := float64(n.Z) * invZ
			nn := mcstStoveVecNorm([3]float64{nx, ny, nz})
			m.nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
		}
	}
}

func mcstStoveComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	if n == 0 || len(mesh.Normals) != n || len(mesh.UVs) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		w0, w1, w2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		x2 := float64(p2.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		y2 := float64(p2.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(w1.X - w0.X)
		s2 := float64(w2.X - w0.X)
		t1 := float64(w1.Y - w0.Y)
		t2 := float64(w2.Y - w0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx] = mcstStoveVecAdd(tan1[idx], sdir)
			tan2[idx] = mcstStoveVecAdd(tan2[idx], tdir)
		}
	}

	mesh.Tangents = make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nrm := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		// Gram-Schmidt orthogonalize.
		dot := mcstStoveVecDot(nrm, t)
		ortho := mcstStoveVecSub(t, mcstStoveVecScale(nrm, dot))
		if mcstStoveVecLen(ortho) < 1e-8 {
			u, _, _ := mcstStoveOrthonormalBasis(nrm)
			mesh.Tangents[i] = math3d.Vec4{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2]), W: 1}
			continue
		}
		ortho = mcstStoveVecNorm(ortho)
		handed := 1.0
		if mcstStoveVecDot(mcstStoveVecCross(nrm, t), tan2[i]) < 0 {
			handed = -1.0
		}
		mesh.Tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: float32(handed)}
	}
}

func mcstStoveBuildScene(opts mcstStoveOptions) (*scenemodel.Built, mcstStoveReport, error) {
	cfg, err := mcstStoveNormalizeOptions(opts)
	if err != nil {
		return nil, mcstStoveReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.Seed))
	var bs mcstStoveBuilderSet

	switch cfg.Style {
	case mcstStoveStyleSuitcase:
		mcstStoveBuildSuitcase(&bs, rng, cfg.Lit, cfg.Cookware)
	case mcstStoveStyleCanister:
		mcstStoveBuildCanister(&bs, rng, cfg.Lit, cfg.Cookware)
	case mcstStoveStyleWoodstove:
		mcstStoveBuildWoodstove(&bs, rng, cfg.Lit, cfg.Cookware)
	}

	mcstStoveGroundAndFit(&bs, cfg.Width, cfg.Depth, cfg.Height)

	specs := []mcstStoveMatSpec{
		{
			name:      "enamel_green",
			builder:   &bs.enamelGreen,
			color:     mcstStoveRGB(0.11, 0.30, 0.16),
			metallic:  0.22,
			roughness: 0.32,
		},
		{
			name:      "enamel_red",
			builder:   &bs.enamelRed,
			color:     mcstStoveRGB(0.76, 0.11, 0.10),
			metallic:  0.24,
			roughness: 0.30,
		},
		{
			name:      "chrome_steel",
			builder:   &bs.chrome,
			color:     mcstStoveRGB(0.82, 0.84, 0.86),
			metallic:  0.90,
			roughness: 0.24,
		},
		{
			name:      "cast_iron",
			builder:   &bs.castIron,
			color:     mcstStoveRGB(0.14, 0.14, 0.15),
			metallic:  0.65,
			roughness: 0.68,
		},
		{
			name:      "machined_brass",
			builder:   &bs.brass,
			color:     mcstStoveRGB(0.84, 0.66, 0.24),
			metallic:  0.88,
			roughness: 0.28,
		},
		{
			name:      "enamel_blue",
			builder:   &bs.enamelBlue,
			color:     mcstStoveRGB(0.10, 0.25, 0.56),
			metallic:  0.18,
			roughness: 0.26,
		},
		{
			name:      "rubber_grip",
			builder:   &bs.rubber,
			color:     mcstStoveRGB(0.12, 0.12, 0.13),
			metallic:  0.02,
			roughness: 0.86,
		},
		{
			name:      "flame_blue",
			builder:   &bs.flameBlue,
			color:     mcstStoveRGB(0.22, 0.72, 1.00),
			metallic:  0.0,
			roughness: 0.20,
			emissive:  math3d.Vec3{X: 0.35, Y: 1.65, Z: 3.40},
		},
		{
			name:      "ember_orange",
			builder:   &bs.emberOrange,
			color:     mcstStoveRGB(1.00, 0.38, 0.06),
			metallic:  0.0,
			roughness: 0.35,
			emissive:  math3d.Vec3{X: 3.20, Y: 0.95, Z: 0.12},
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, sp := range specs {
		if len(sp.builder.pos) == 0 || len(sp.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.builder.pos,
			Normals:   sp.builder.nrm,
			UVs:       sp.builder.uv,
			Indices:   sp.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mcstStoveComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sp.name
		usedMats = append(usedMats, sp.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_campstove_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcstStoveReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	rep := mcstStoveReport{
		Style:       cfg.Style,
		Width:       cfg.Width,
		Depth:       cfg.Depth,
		Height:      cfg.Height,
		Lit:         cfg.Lit,
		Cookware:    cfg.Cookware,
		Seed:        cfg.Seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, rep, nil
}

func mcstStoveWriteGLB(outPath string, opts mcstStoveOptions) (mcstStoveReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mcstStoveReport{}, fmt.Errorf("gen mesh campstove: output path is empty")
	}
	built, rep, err := mcstStoveBuildScene(opts)
	if err != nil {
		return mcstStoveReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcstStoveReport{}, fmt.Errorf("gen mesh campstove: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcstStoveReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mcstStoveReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
