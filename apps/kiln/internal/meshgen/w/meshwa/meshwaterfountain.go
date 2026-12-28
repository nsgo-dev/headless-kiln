package meshwa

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshwaterfountainCommand = &clikit.Command{
	Name:    "meshwaterfountain",
	Summary: "Generate a procedural drinking fountain or garden water basin GLB (park, wall, or tsukubai)",
	Define:  mwfnDefine,
}

const (
	mwfnStylePark     = "park"
	mwfnStyleWall     = "wall"
	mwfnStyleTsukubai = "tsukubai"

	mwfnDefaultStyle = mwfnStylePark
	mwfnDefaultScale = 1.0
	mwfnDefaultSeed  = int64(1)

	mwfnMinScale  = 0.2
	mwfnMaxScale  = 5.0
	mwfnMinDim    = 0.2
	mwfnMaxWidth  = 4.0
	mwfnMaxDepth  = 4.0
	mwfnMaxHeight = 3.0
	mwfnEps       = 1e-12
)

type mwfnOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Scale   float64
	Water   bool
	DogBowl bool
	Seed    int64
}

type mwfnReport struct {
	Output      string         `json:"output,omitempty"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Scale       float64        `json:"scale"`
	Water       bool           `json:"water"`
	DogBowl     bool           `json:"dogBowl"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mwfnResult struct {
	clikit.Result
	mwfnReport
}

func mwfnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		scale   float64
		water   bool
		dogBowl bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwfnDefaultStyle, "fountain `style`: park (fluted cast-iron pedestal), wall (dual-height stainless bubbler), or tsukubai (Japanese granite & bamboo basin)")
	fs.Float64Var(&width, "width", 0, "target width in `meters` (0 uses style default; range [0.2, 4.0])")
	fs.Float64Var(&depth, "depth", 0, "target depth in `meters` (0 uses style default; range [0.2, 4.0])")
	fs.Float64Var(&height, "height", 0, "target height in `meters` (0 uses style default; range [0.2, 3.0])")
	fs.Float64Var(&scale, "scale", mwfnDefaultScale, "uniform `scale` multiplier in [0.2, 5.0]")
	fs.BoolVar(&water, "water", true, "include translucent water surface and pouring/bubbler stream")
	fs.BoolVar(&dogBowl, "dogbowl", true, "include lower cast-iron pet drinking bowl on park style")
	fs.Int64Var(&seed, "seed", mwfnDefaultSeed, "deterministic PRNG `seed` for organic stone, pebble, and bamboo variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh waterfountain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh waterfountain needs -o <output.glb>")
		}

		opts := mwfnOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Scale:   scale,
			Water:   water,
			DogBowl: dogBowl,
			Seed:    seed,
		}
		norm, err := mwfnNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mwfnWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mwfnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwaterfountain"},
			mwfnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, water=%t, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Water, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwfnNormalizeOptions(opts mwfnOptions) (mwfnOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwfnDefaultStyle
	}
	switch style {
	case mwfnStylePark, mwfnStyleWall, mwfnStyleTsukubai:
	default:
		return mwfnOptions{}, fmt.Errorf("-style must be park, wall, or tsukubai, got %q", opts.Style)
	}

	if err := mwfnCheckDim("width", opts.Width, mwfnMaxWidth); err != nil {
		return mwfnOptions{}, err
	}
	if err := mwfnCheckDim("depth", opts.Depth, mwfnMaxDepth); err != nil {
		return mwfnOptions{}, err
	}
	if err := mwfnCheckDim("height", opts.Height, mwfnMaxHeight); err != nil {
		return mwfnOptions{}, err
	}

	sc := opts.Scale
	if math.IsNaN(sc) || math.IsInf(sc, 0) {
		return mwfnOptions{}, fmt.Errorf("-scale must be finite, got %v", opts.Scale)
	}
	if sc == 0 {
		sc = mwfnDefaultScale
	}
	if sc < mwfnMinScale || sc > mwfnMaxScale {
		return mwfnOptions{}, fmt.Errorf("-scale must be in [%g, %g], got %v", mwfnMinScale, mwfnMaxScale, opts.Scale)
	}

	return mwfnOptions{
		Style:   style,
		Width:   opts.Width,
		Depth:   opts.Depth,
		Height:  opts.Height,
		Scale:   sc,
		Water:   opts.Water,
		DogBowl: opts.DogBowl,
		Seed:    opts.Seed,
	}, nil
}

func mwfnCheckDim(name string, v, maxV float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < mwfnMinDim || v > maxV {
		return fmt.Errorf("-%s must be 0 or in [%g, %g], got %v", name, mwfnMinDim, maxV, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mwfnRNG struct {
	state uint64
}

func mwfnNewRNG(seed int64) *mwfnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwfnRNG{state: s}
}

func (r *mwfnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwfnRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwfnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Geometry Accumulator
// -----------------------------------------------------------------------------

type mwfnMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func mwfnV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mwfnV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mwfnNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < mwfnEps {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mwfnCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwfnUnit(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < mwfnEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func (m *mwfnMesh) addVert(p, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p)
	m.nrm = append(m.nrm, n)
	m.uv = append(m.uv, mwfnV2(u, v))
	return id
}

func (m *mwfnMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mwfnMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mwfnMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n    math3d.Vec3
		p    [4][3]float64
		u, v float64
	}{
		// +Z front
		{mwfnV3(0, 0, 1), [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, sx, sy},
		// -Z back
		{mwfnV3(0, 0, -1), [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, sx, sy},
		// +X right
		{mwfnV3(1, 0, 0), [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, sz, sy},
		// -X left
		{mwfnV3(-1, 0, 0), [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, sz, sy},
		// +Y top
		{mwfnV3(0, 1, 0), [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, sx, sz},
		// -Y bottom
		{mwfnV3(0, -1, 0), [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, sx, sz},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			ids[i] = m.addVert(
				mwfnV3(cx+f.p[i][0], cy+f.p[i][1], cz+f.p[i][2]),
				f.n,
				uvs[i][0]*f.u,
				uvs[i][1]*f.v,
			)
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

// addRotatedBox adds a box rotated by Euler angles (rx, ry, rz) in radians around its center.
func (m *mwfnMesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	start := len(m.pos)
	m.addBox(0, 0, 0, sx, sy, sz)
	cxR, sxR := math.Cos(rx), math.Sin(rx)
	cyR, syR := math.Cos(ry), math.Sin(ry)
	czR, szR := math.Cos(rz), math.Sin(rz)
	rot := func(v math3d.Vec3) math3d.Vec3 {
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		// X rotation
		y1 := y*cxR - z*sxR
		z1 := y*sxR + z*cxR
		// Y rotation
		x2 := x*cyR + z1*syR
		z2 := -x*syR + z1*cyR
		// Z rotation
		x3 := x2*czR - y1*szR
		y3 := x2*szR + y1*czR
		return mwfnV3(x3, y3, z2)
	}
	for i := start; i < len(m.pos); i++ {
		p := rot(m.pos[i])
		m.pos[i] = math3d.Vec3{X: p.X + float32(cx), Y: p.Y + float32(cy), Z: p.Z + float32(cz)}
		n := rot(m.nrm[i])
		m.nrm[i] = mwfnNorm3(float64(n.X), float64(n.Y), float64(n.Z))
	}
}

// addCylinder adds a frustum/cylinder between p0 and p1 with radii r0 and r1.
func (m *mwfnMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < mwfnEps {
		return
	}
	up := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(up[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mwfnUnit(mwfnCross(ref, up))
	vAxis := mwfnUnit(mwfnCross(up, uAxis))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		n := mwfnNorm3(rx+up[0]*slope, ry+up[1]*slope, rz+up[2]*slope)
		ring0[i] = m.addVert(mwfnV3(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0), n, t, 0)
		ring1[i] = m.addVert(mwfnV3(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1), n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > mwfnEps {
		n0 := mwfnNorm3(-up[0], -up[1], -up[2])
		center := m.addVert(mwfnV3(p0[0], p0[1], p0[2]), n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capVerts[i] = m.addVert(mwfnV3(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > mwfnEps {
		n1 := mwfnNorm3(up[0], up[1], up[2])
		center := m.addVert(mwfnV3(p1[0], p1[1], p1[2]), n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capVerts[i] = m.addVert(mwfnV3(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capVerts[i], capVerts[i+1])
		}
	}
}

// addLathe revolves profile points [radius, y] around the vertical axis at (cx, cz).
// Outward normals point to the right of the profile direction when walking from profile[0] to profile[len-1]
// (so walking bottom-to-top on an outer wall points outward; walking top-to-bottom on an inner cavity points inward).
func (m *mwfnMesh) addLathe(profile [][2]float64, segs int, cx, cz float64, mod func(ang, y, r float64) float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nP := len(profile)
	vCoord := make([]float64, nP)
	for i := 1; i < nP; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vCoord[i] = vCoord[i-1] + math.Sqrt(dr*dr+dy*dy)
	}

	// Precompute positions on grid (nP x (segs+1))
	gridP := make([][]math3d.Vec3, nP)
	gridID := make([][]uint32, nP)
	for i := 0; i < nP; i++ {
		gridP[i] = make([]math3d.Vec3, segs+1)
		gridID[i] = make([]uint32, segs+1)
		baseR, y := profile[i][0], profile[i][1]
		for j := 0; j <= segs; j++ {
			ang := float64(j%segs) / float64(segs) * 2 * math.Pi
			r := baseR
			if mod != nil && baseR > 1e-4 {
				r = math.Max(1e-4, baseR+mod(ang, y, baseR))
			}
			gridP[i][j] = mwfnV3(cx+r*math.Cos(ang), y, cz+r*math.Sin(ang))
		}
	}

	// Compute smooth normals via finite differences along profile & azimuth.
	for i := 0; i < nP; i++ {
		iPrev := i - 1
		if iPrev < 0 {
			iPrev = 0
		}
		iNext := i + 1
		if iNext >= nP {
			iNext = nP - 1
		}
		for j := 0; j <= segs; j++ {
			jPrev := (j - 1 + segs) % segs
			jNext := (j + 1) % segs
			// Azimuth tangent (increasing angle in XZ: (-sin, 0, cos))
			pA := gridP[i][jPrev]
			pB := gridP[i][jNext]
			tAng := [3]float64{float64(pB.X - pA.X), float64(pB.Y - pA.Y), float64(pB.Z - pA.Z)}
			// Profile tangent
			p0 := gridP[iPrev][j]
			p1 := gridP[iNext][j]
			tProf := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			// Outward normal: tProf x tAng gives outward for CCW when viewed from +Y?
			// Check: tProf=(0,1,0), at ang=0 tAng=(0,0,1) -> tProf x tAng = (1,0,0) = outward!
			nc := mwfnCross(tProf, tAng)
			var n math3d.Vec3
			if nc[0]*nc[0]+nc[1]*nc[1]+nc[2]*nc[2] < mwfnEps {
				// Pole fallback
				if i == 0 {
					n = mwfnV3(0, -1, 0)
				} else {
					n = mwfnV3(0, 1, 0)
				}
			} else {
				n = mwfnNorm3(nc[0], nc[1], nc[2])
			}
			u := float64(j) / float64(segs)
			gridID[i][j] = m.addVert(gridP[i][j], n, u, vCoord[i])
		}
	}

	// Triangles with outward CCW winding:
	// At ang=0, j increases toward +Z, i increases toward +Y, outward normal is +X.
	// Quad (i,j) -> (i+1,j) -> (i+1,j+1) -> (i,j+1):
	// edge1 = (0, +dy, 0), edge2 = (0, 0, +dz) -> edge1 x edge2 = (+X) = outward!
	for i := 0; i < nP-1; i++ {
		for j := 0; j < segs; j++ {
			m.addQuad(gridID[i][j], gridID[i+1][j], gridID[i+1][j+1], gridID[i][j+1])
		}
	}
}

// addTorus adds a horizontal torus centered at (cx, cy, cz).
func (m *mwfnMesh) addTorus(cx, cy, cz, majorR, minorR float64, segsMaj, segsMin int) {
	if segsMaj < 6 {
		segsMaj = 6
	}
	if segsMin < 6 {
		segsMin = 6
	}
	grid := make([][]uint32, segsMaj+1)
	for i := 0; i <= segsMaj; i++ {
		u := float64(i) / float64(segsMaj)
		phi := u * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, segsMin+1)
		for j := 0; j <= segsMin; j++ {
			v := float64(j) / float64(segsMin)
			theta := v * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			r := majorR + minorR*ct
			x := cx + r*cp
			y := cy + minorR*st
			z := cz + r*sp
			n := mwfnNorm3(ct*cp, st, ct*sp)
			grid[i][j] = m.addVert(mwfnV3(x, y, z), n, u, v)
		}
	}
	for i := 0; i < segsMaj; i++ {
		for j := 0; j < segsMin; j++ {
			// Check winding at phi=0, theta=0: d/dphi=(0,0,+), d/dtheta=(0,+,0) -> d/dtheta x d/dphi = (+X) outward.
			m.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// addTube sweeps a circular cross-section along pts with per-point radii using parallel transport.
func (m *mwfnMesh) addTube(pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts || segs < 4 {
		return
	}
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var d [3]float64
		if i == 0 {
			d = [3]float64{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
		} else if i == nPts-1 {
			d = [3]float64{pts[i][0] - pts[i-1][0], pts[i][1] - pts[i-1][1], pts[i][2] - pts[i-1][2]}
		} else {
			d = [3]float64{pts[i+1][0] - pts[i-1][0], pts[i+1][1] - pts[i-1][1], pts[i+1][2] - pts[i-1][2]}
		}
		tangents[i] = mwfnUnit(d)
	}

	ref := [3]float64{0, 1, 0}
	if math.Abs(tangents[0][1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uVec := mwfnUnit(mwfnCross(ref, tangents[0]))
	vVec := mwfnUnit(mwfnCross(tangents[0], uVec))

	rings := make([][]uint32, nPts)
	arcLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dx := pts[i][0] - pts[i-1][0]
			dy := pts[i][1] - pts[i-1][1]
			dz := pts[i][2] - pts[i-1][2]
			arcLen += math.Sqrt(dx*dx + dy*dy + dz*dz)
			// Parallel transport uVec to stay orthogonal to tangents[i].
			dot := uVec[0]*tangents[i][0] + uVec[1]*tangents[i][1] + uVec[2]*tangents[i][2]
			uVec = mwfnUnit([3]float64{
				uVec[0] - dot*tangents[i][0],
				uVec[1] - dot*tangents[i][1],
				uVec[2] - dot*tangents[i][2],
			})
			vVec = mwfnUnit(mwfnCross(tangents[i], uVec))
		}
		rings[i] = make([]uint32, segs+1)
		r := radii[i]
		for j := 0; j <= segs; j++ {
			t := float64(j) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uVec[0]*ca + vVec[0]*sa
			ry := uVec[1]*ca + vVec[1]*sa
			rz := uVec[2]*ca + vVec[2]*sa
			p := mwfnV3(pts[i][0]+rx*r, pts[i][1]+ry*r, pts[i][2]+rz*r)
			n := mwfnNorm3(rx, ry, rz)
			rings[i][j] = m.addVert(p, n, t, arcLen)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && radii[0] > mwfnEps {
		n0 := mwfnNorm3(-tangents[0][0], -tangents[0][1], -tangents[0][2])
		cID := m.addVert(mwfnV3(pts[0][0], pts[0][1], pts[0][2]), n0, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(cID, rings[0][j+1], rings[0][j])
		}
	}
	if capEnd && radii[nPts-1] > mwfnEps {
		last := nPts - 1
		n1 := mwfnNorm3(tangents[last][0], tangents[last][1], tangents[last][2])
		cID := m.addVert(mwfnV3(pts[last][0], pts[last][1], pts[last][2]), n1, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(cID, rings[last][j], rings[last][j+1])
		}
	}
}

// addEllipsoid adds a smooth ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz) and yaw/pitch.
func (m *mwfnMesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int, yaw, pitch float64) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	cyY, syY := math.Cos(yaw), math.Sin(yaw)
	cpP, spP := math.Cos(pitch), math.Sin(pitch)
	rot := func(x, y, z float64) (float64, float64, float64) {
		y1 := y*cpP - z*spP
		z1 := y*spP + z*cpP
		x2 := x*cyY + z1*syY
		z2 := -x*syY + z1*cyY
		return x2, y1, z2
	}

	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		theta := (v - 0.5) * math.Pi // -pi/2 .. +pi/2
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			phi := u * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			lx, ly, lz := rx*ct*cp, ry*st, rz*ct*sp
			px, py, pz := rot(lx, ly, lz)
			nx, ny, nz := rot(ct*cp/rx, st/ry, ct*sp/rz)
			grid[i][j] = m.addVert(mwfnV3(cx+px, cy+py, cz+pz), mwfnNorm3(nx, ny, nz), u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addWaterDisc adds a circular horizontal water surface with optional concentric ripples.
func (m *mwfnMesh) addWaterDisc(cx, cy, cz, r float64, rings, segs int, rippleAmp float64) {
	if rings < 2 {
		rings = 2
	}
	if segs < 12 {
		segs = 12
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		rf := float64(i) / float64(rings)
		rad := rf * r
		yOff := rippleAmp * math.Cos(rf*4.0*math.Pi) * (1.0 - rf)
		// Radial slope dy/dr for smooth ripple normals.
		dydr := 0.0
		if r > mwfnEps && rippleAmp != 0 {
			k := 4.0 * math.Pi / r
			dydr = rippleAmp * (-k*math.Sin(k*rad)*(1.0-rf) - math.Cos(k*rad)/r)
		}
		grid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mwfnNorm3(-dydr*ca, 1.0, -dydr*sa)
			grid[i][j] = m.addVert(mwfnV3(cx+rad*ca, cy+yOff, cz+rad*sa), n, 0.5+0.5*rf*ca, 0.5+0.5*rf*sa)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			// Upward (+Y) winding: radial outward x azimuth (+Z at ang=0) -> (+X) x (+Z) = -Y, so reverse order.
			m.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// -----------------------------------------------------------------------------
// Material Slots & Scene Builder
// -----------------------------------------------------------------------------

type mwfnMatSpec struct {
	name        string
	mesh        *mwfnMesh
	color       math3d.Vec4
	metallic    float32
	roughness   float32
	clearcoat   float32
	ior         float32
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

func mwfnRGB(r, g, b float32) math3d.Vec4 {
	return math3d.Vec4{X: r, Y: g, Z: b, W: 1.0}
}

func mwfnRGBA(r, g, b, a float32) math3d.Vec4 {
	return math3d.Vec4{X: r, Y: g, Z: b, W: a}
}

// -----------------------------------------------------------------------------
// Style 1: Park — Classic Fluted Green Cast-Iron Pedestal Drinking Fountain
// -----------------------------------------------------------------------------

func mwfnBuildPark(opts mwfnOptions, rng *mwfnRNG) []mwfnMatSpec {
	var (
		iron   mwfnMesh
		chrome mwfnMesh
		steel  mwfnMesh
		water  mwfnMesh
	)

	// 1. Circular stepped cast-iron base plinth (y = 0.00 .. 0.145)
	baseProfile := [][2]float64{
		{0.00, 0.000},
		{0.235, 0.000},
		{0.235, 0.032},
		{0.215, 0.048},
		{0.185, 0.056},
		{0.175, 0.090},
		{0.150, 0.115},
		{0.125, 0.145},
	}
	iron.addLathe(baseProfile, 28, 0, 0, nil)

	// 4 hexagonal-style anchor bolts on the plinth flange
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := 0.205 * math.Cos(ang)
		bz := 0.205 * math.Sin(ang)
		steel.addCylinder([3]float64{bx, 0.032, bz}, [3]float64{bx, 0.056, bz}, 0.016, 0.014, 6, false, true)
	}

	// 2. Fluted cast-iron pedestal column (y = 0.145 .. 0.79)
	const flutes = 12
	colProfile := make([][2]float64, 0, 14)
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		y := 0.145 + t*(0.755-0.145)
		// Subtle entasis taper from bottom to top.
		r := 0.108 - 0.014*t + 0.004*math.Sin(t*math.Pi)
		colProfile = append(colProfile, [2]float64{r, y})
	}
	iron.addLathe(colProfile, 36, 0, 0, func(ang, y, _ float64) float64 {
		// Fade flutes smoothly at ends of column.
		t := (y - 0.145) / (0.755 - 0.145)
		env := math.Sin(math.Max(0, math.Min(1, t)) * math.Pi)
		return 0.0075 * env * math.Cos(float64(flutes)*ang)
	})

	// Decorative mid-column ring and upper capital collar
	iron.addTorus(0, 0.45, 0, 0.106, 0.014, 28, 10)
	iron.addTorus(0, 0.76, 0, 0.102, 0.016, 28, 10)

	// Rear plumbing access plate (-Z) with two fasteners
	iron.addBox(0, 0.34, -0.102, 0.105, 0.17, 0.016)
	steel.addCylinder([3]float64{0, 0.40, -0.110}, [3]float64{0, 0.40, -0.118}, 0.008, 0.008, 8, false, true)
	steel.addCylinder([3]float64{0, 0.28, -0.110}, [3]float64{0, 0.28, -0.118}, 0.008, 0.008, 8, false, true)

	// 3. Sculpted cast-iron upper drinking basin bowl (y = 0.76 .. 0.96)
	bowlProfile := [][2]float64{
		{0.095, 0.760},
		{0.145, 0.785},
		{0.205, 0.835},
		{0.238, 0.895},
		{0.246, 0.942},
		{0.238, 0.962}, // rolled outer rim
		{0.214, 0.962}, // top lip
		{0.200, 0.944}, // inner rim
		{0.175, 0.892},
		{0.115, 0.858},
		{0.048, 0.848}, // drain well wall
		{0.046, 0.834},
		{0.000, 0.834}, // drain floor
	}
	iron.addLathe(bowlProfile, 32, 0, 0, nil)

	// Chrome perforated drain grate at bowl center
	chrome.addCylinder([3]float64{0, 0.834, 0}, [3]float64{0, 0.847, 0}, 0.044, 0.044, 20, false, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.25
		dx := 0.036 * math.Cos(ang)
		dz := 0.036 * math.Sin(ang)
		steel.addCylinder([3]float64{-dx, 0.849, -dz}, [3]float64{dx, 0.849, dz}, 0.003, 0.003, 6, true, true)
	}

	// 4. Chrome bubbler spout & guard hood at front-right rim (+Z/+X)
	spoutAng := math.Pi * 0.36
	sx, sz := 0.195*math.Cos(spoutAng), 0.195*math.Sin(spoutAng)
	// Bubbler base flange
	chrome.addCylinder([3]float64{sx, 0.955, sz}, [3]float64{sx, 0.985, sz}, 0.024, 0.020, 14, true, true)
	// Angled nozzle neck pointing inward toward bowl center
	inX, inZ := -math.Cos(spoutAng), -math.Sin(spoutAng)
	nozStart := [3]float64{sx, 0.980, sz}
	nozTip := [3]float64{sx + inX*0.042, 1.015, sz + inZ*0.042}
	chrome.addCylinder(nozStart, nozTip, 0.011, 0.008, 12, true, true)
	// Protective arched mouth guard over nozzle
	guardPts := [][3]float64{
		{sx + inX*0.005, 0.980, sz + inZ*0.005},
		{sx + inX*0.020, 1.032, sz + inZ*0.020},
		{sx + inX*0.048, 1.036, sz + inZ*0.048},
		{sx + inX*0.062, 1.015, sz + inZ*0.062},
	}
	chrome.addTube(guardPts, []float64{0.010, 0.011, 0.011, 0.009}, 10, true, true)

	// Push-button valve assembly on front skirt (+Z)
	btnDirX, btnDirZ := math.Cos(math.Pi*0.5), math.Sin(math.Pi*0.5)
	chrome.addCylinder([3]float64{btnDirX * 0.215, 0.885, btnDirZ * 0.215}, [3]float64{btnDirX * 0.260, 0.885, btnDirZ * 0.260}, 0.026, 0.024, 14, true, true)
	chrome.addCylinder([3]float64{btnDirX * 0.258, 0.885, btnDirZ * 0.258}, [3]float64{btnDirX * 0.278, 0.885, btnDirZ * 0.278}, 0.018, 0.017, 14, false, true)

	// Optional water arc & glistening basin film
	if opts.Water {
		arcPts := make([][3]float64, 10)
		arcRad := make([]float64, 10)
		arcJitter := rng.rangeF(-0.004, 0.004)
		for i := 0; i < 10; i++ {
			t := float64(i) / 9.0
			dist := 0.042 + t*0.145
			// Parabolic drinking arc peaking at t=0.42
			yArc := 1.015 + 0.075*(4.0*t*(1.0-t)) - 0.165*t*t
			arcPts[i] = [3]float64{
				sx + inX*dist + arcJitter*math.Sin(t*math.Pi),
				yArc,
				sz + inZ*dist,
			}
			arcRad[i] = 0.0052 - 0.0014*t
		}
		water.addTube(arcPts, arcRad, 8, true, true)
		water.addWaterDisc(0, 0.862, 0, 0.115, 4, 20, 0.002)
	}

	// 5. Optional lower dog-bowl attachment (+Z)
	if opts.DogBowl {
		dogZ := 0.345
		// Cantilevered cast-iron arm connecting pedestal to dog bowl
		iron.addBox(0, 0.115, 0.195, 0.088, 0.055, 0.22)
		// Gusset rib under the bracket
		iron.addRotatedBox(0, 0.075, 0.175, 0.045, 0.045, 0.14, 0.38, 0, 0)
		// Circular pet drinking bowl
		dogProfile := [][2]float64{
			{0.000, 0.068},
			{0.105, 0.068},
			{0.132, 0.102},
			{0.142, 0.148},
			{0.145, 0.168},
			{0.136, 0.178},
			{0.120, 0.178},
			{0.112, 0.162},
			{0.098, 0.112},
			{0.055, 0.096},
			{0.000, 0.096},
		}
		iron.addLathe(dogProfile, 24, 0, dogZ, nil)
		// Small chrome drain plug in pet bowl
		chrome.addCylinder([3]float64{0, 0.095, dogZ}, [3]float64{0, 0.102, dogZ}, 0.018, 0.018, 12, false, true)
		if opts.Water {
			water.addWaterDisc(0, 0.142, dogZ, 0.108, 4, 20, 0.0018)
		}
	}

	return []mwfnMatSpec{
		{
			name:      "cast_iron_green",
			mesh:      &iron,
			color:     mwfnRGB(0.10, 0.24, 0.16),
			metallic:  0.36,
			roughness: 0.48,
			clearcoat: 0.15,
		},
		{
			name:      "chrome_polished",
			mesh:      &chrome,
			color:     mwfnRGB(0.86, 0.88, 0.90),
			metallic:  0.96,
			roughness: 0.14,
		},
		{
			name:      "steel_hardware",
			mesh:      &steel,
			color:     mwfnRGB(0.45, 0.47, 0.50),
			metallic:  0.82,
			roughness: 0.38,
		},
		{
			name:        "water_clear",
			mesh:        &water,
			color:       mwfnRGBA(0.56, 0.82, 0.90, 0.68),
			metallic:    0.0,
			roughness:   0.06,
			ior:         1.333,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
	}
}

// -----------------------------------------------------------------------------
// Style 2: Wall — Modern Dual-Height Stainless-Steel Institutional Bubbler
// -----------------------------------------------------------------------------

func mwfnBuildWall(opts mwfnOptions, rng *mwfnRNG) []mwfnMatSpec {
	var (
		stainless mwfnMesh
		darkSteel mwfnMesh
		chrome    mwfnMesh
		sensor    mwfnMesh
		water     mwfnMesh
	)

	// Grounded architectural wall chase & mounting backplate (z = -0.04 .. 0.00, y = 0.0 .. 1.32)
	// Lower floor-to-unit plumbing chase column grounds the entire wall assembly cleanly at y=0.
	stainless.addBox(0, 0.66, -0.022, 0.96, 1.32, 0.044)
	// Trim frame border on the wall plate
	darkSteel.addBox(0, 1.31, 0.002, 0.96, 0.022, 0.012)
	darkSteel.addBox(0, 0.014, 0.002, 0.96, 0.028, 0.016)
	// Plumbing riser chase skirt from floor up into both chiller housings
	darkSteel.addBox(-0.22, 0.28, 0.08, 0.24, 0.56, 0.16)
	darkSteel.addBox(0.22, 0.21, 0.08, 0.24, 0.42, 0.16)

	// Helper to construct one wall-mounted cooler station (high left or low right ADA)
	buildStation := func(cx, topY float64, withBottleFiller bool) {
		stationW := 0.43
		stationD := 0.42
		apronH := 0.11
		chillerH := 0.34

		// Recessed splashback panel above the basin
		splashH := 0.26
		if withBottleFiller {
			splashH = 0.36
		}
		stainless.addBox(cx, topY+splashH*0.5, 0.012, stationW, splashH, 0.024)
		darkSteel.addBox(cx, topY+splashH*0.5, 0.025, stationW-0.045, splashH-0.045, 0.010)

		if withBottleFiller {
			// Modern bottle-filler alcove header & optical sensor strip
			stainless.addBox(cx, topY+splashH-0.035, 0.068, stationW-0.02, 0.070, 0.11)
			sensor.addBox(cx, topY+splashH-0.040, 0.124, 0.14, 0.034, 0.008)
			chrome.addCylinder([3]float64{cx, topY + splashH - 0.070, 0.085}, [3]float64{cx, topY + splashH - 0.098, 0.085}, 0.012, 0.010, 12, false, true)
		}

		// Upper basin deck rim (4 border rails forming a deeply recessed rectangular sink basin)
		deckY := topY - 0.018
		rimH := 0.036
		backRailD := 0.075
		frontRailD := 0.065
		sideRailW := 0.055
		// Back rail
		stainless.addBox(cx, deckY, backRailD*0.5, stationW, rimH, backRailD)
		// Front rail
		stainless.addBox(cx, deckY, stationD-frontRailD*0.5, stationW, rimH, frontRailD)
		// Left & right rails
		midD := stationD - backRailD - frontRailD
		midZ := backRailD + midD*0.5
		stainless.addBox(cx-stationW*0.5+sideRailW*0.5, deckY, midZ, sideRailW, rimH, midD)
		stainless.addBox(cx+stationW*0.5-sideRailW*0.5, deckY, midZ, sideRailW, rimH, midD)

		// Recessed inner sink floor & inner sloped walls
		sinkW := stationW - sideRailW*2
		sinkFloorY := topY - 0.068
		stainless.addBox(cx, sinkFloorY, midZ, sinkW+0.01, 0.018, midD+0.01)
		// Inner sink perimeter walls
		stainless.addBox(cx, topY-0.046, backRailD, sinkW, 0.052, 0.012)
		stainless.addBox(cx, topY-0.046, stationD-frontRailD, sinkW, 0.052, 0.012)
		stainless.addBox(cx-sinkW*0.5, topY-0.046, midZ, 0.012, 0.052, midD)
		stainless.addBox(cx+sinkW*0.5, topY-0.046, midZ, 0.012, 0.052, midD)

		// Chrome drain strainer in sink basin
		drainZ := midZ - 0.025
		chrome.addCylinder([3]float64{cx, sinkFloorY + 0.008, drainZ}, [3]float64{cx, sinkFloorY + 0.014, drainZ}, 0.036, 0.036, 18, false, true)
		for i := 0; i < 3; i++ {
			ang := float64(i) * math.Pi / 3.0
			dx := 0.028 * math.Cos(ang)
			dz := 0.028 * math.Sin(ang)
			darkSteel.addCylinder([3]float64{cx - dx, sinkFloorY + 0.015, drainZ - dz}, [3]float64{cx + dx, sinkFloorY + 0.015, drainZ + dz}, 0.0025, 0.0025, 6, true, true)
		}

		// Front basin apron skirt
		apronY := topY - rimH - apronH*0.5
		stainless.addBox(cx, apronY, stationD*0.5, stationW, apronH, stationD)

		// Front mechanical chrome push-bar (recessed panel + protruding push paddle)
		darkSteel.addBox(cx, apronY, stationD+0.002, 0.24, 0.054, 0.008)
		chrome.addBox(cx, apronY, stationD+0.012, 0.21, 0.040, 0.016)
		// Side ADA push-bar on the outer edge
		sideSign := 1.0
		if cx < 0 {
			sideSign = -1.0
		}
		chrome.addBox(cx+sideSign*(stationW*0.5+0.009), apronY, stationD*0.64, 0.014, 0.036, 0.13)

		// Tapered louvered refrigeration chiller housing beneath the apron
		chillerTopY := topY - rimH - apronH
		chillerMidY := chillerTopY - chillerH*0.5
		chillerW := stationW - 0.035
		chillerD := stationD - 0.055
		stainless.addBox(cx, chillerMidY, chillerD*0.5, chillerW, chillerH, chillerD)

		// Stamped horizontal ventilation louvers on front and both sides of chiller base
		const louverCount = 7
		for i := 0; i < louverCount; i++ {
			ly := chillerTopY - 0.055 - float64(i)*0.038
			// Front louver slot + angled slat
			darkSteel.addBox(cx, ly, chillerD+0.002, chillerW*0.72, 0.014, 0.006)
			stainless.addRotatedBox(cx, ly+0.005, chillerD+0.007, chillerW*0.72, 0.012, 0.008, -0.35, 0, 0)
			// Left & right side louvers
			darkSteel.addBox(cx-chillerW*0.5-0.002, ly, chillerD*0.52, 0.006, 0.014, chillerD*0.58)
			darkSteel.addBox(cx+chillerW*0.5+0.002, ly, chillerD*0.52, 0.006, 0.014, chillerD*0.58)
		}

		// Chrome bubbler spout & sanitary guard on front deck
		spoutX := cx + 0.085
		spoutZ := stationD - frontRailD*0.55
		chrome.addCylinder([3]float64{spoutX, topY, spoutZ}, [3]float64{spoutX, topY + 0.030, spoutZ}, 0.020, 0.017, 14, true, true)
		// Nozzle angled diagonally toward basin center
		dirX, dirZ := -0.55, -0.83
		noz0 := [3]float64{spoutX, topY + 0.026, spoutZ}
		noz1 := [3]float64{spoutX + dirX*0.038, topY + 0.054, spoutZ + dirZ*0.038}
		chrome.addCylinder(noz0, noz1, 0.010, 0.007, 10, true, true)
		guardPts := [][3]float64{
			{spoutX, topY + 0.026, spoutZ},
			{spoutX + dirX*0.018, topY + 0.074, spoutZ + dirZ*0.018},
			{spoutX + dirX*0.044, topY + 0.074, spoutZ + dirZ*0.044},
			{spoutX + dirX*0.055, topY + 0.052, spoutZ + dirZ*0.055},
		}
		chrome.addTube(guardPts, []float64{0.008, 0.009, 0.009, 0.008}, 10, true, true)

		if opts.Water {
			arcPts := make([][3]float64, 9)
			arcRad := make([]float64, 9)
			jOff := rng.rangeF(-0.003, 0.003)
			for i := 0; i < 9; i++ {
				t := float64(i) / 8.0
				d := 0.038 + t*0.145
				yArc := topY + 0.054 + 0.068*(4.0*t*(1.0-t)) - 0.115*t*t
				arcPts[i] = [3]float64{spoutX + dirX*d + jOff, yArc, spoutZ + dirZ*d}
				arcRad[i] = 0.0046 - 0.0012*t
			}
			water.addTube(arcPts, arcRad, 8, true, true)
			water.addWaterDisc(cx, sinkFloorY+0.016, drainZ, 0.092, 3, 18, 0.0015)
		}
	}

	// Left: High adult station with bottle filler; Right: Low ADA wheelchair-accessible station
	buildStation(-0.225, 0.96, true)
	buildStation(0.225, 0.80, false)

	return []mwfnMatSpec{
		{
			name:      "stainless_brushed",
			mesh:      &stainless,
			color:     mwfnRGB(0.74, 0.76, 0.78),
			metallic:  0.88,
			roughness: 0.30,
		},
		{
			name:      "stainless_dark",
			mesh:      &darkSteel,
			color:     mwfnRGB(0.24, 0.26, 0.29),
			metallic:  0.66,
			roughness: 0.45,
		},
		{
			name:      "chrome_polished",
			mesh:      &chrome,
			color:     mwfnRGB(0.88, 0.90, 0.92),
			metallic:  0.96,
			roughness: 0.14,
		},
		{
			name:      "sensor_glass",
			mesh:      &sensor,
			color:     mwfnRGB(0.06, 0.08, 0.10),
			metallic:  0.15,
			roughness: 0.12,
			clearcoat: 0.65,
		},
		{
			name:        "water_clear",
			mesh:        &water,
			color:       mwfnRGBA(0.56, 0.82, 0.90, 0.68),
			metallic:    0.0,
			roughness:   0.06,
			ior:         1.333,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
	}
}

// -----------------------------------------------------------------------------
// Style 3: Tsukubai — Japanese Garden Carved Granite Basin & Bamboo Kakehi
// -----------------------------------------------------------------------------

func mwfnBuildTsukubai(opts mwfnOptions, rng *mwfnRNG) []mwfnMatSpec {
	var (
		granite mwfnMesh
		pebbles mwfnMesh
		bamboo  mwfnMesh
		twine   mwfnMesh
		moss    mwfnMesh
		water   mwfnMesh
	)

	// 1. River pebble drainage bed ("umi") grounded at y = 0
	bedProfile := [][2]float64{
		{0.00, 0.000},
		{0.44, 0.000},
		{0.44, 0.032},
		{0.40, 0.044},
		{0.00, 0.044},
	}
	pebbles.addLathe(bedProfile, 28, 0, 0, nil)

	// Scatter 28 smooth organic river pebbles around the basin perimeter
	const pebbleCount = 28
	for i := 0; i < pebbleCount; i++ {
		ang := (float64(i)+rng.rangeF(-0.35, 0.35))/float64(pebbleCount)*2*math.Pi + rng.rangeF(-0.08, 0.08)
		dist := rng.rangeF(0.24, 0.40)
		px := dist * math.Cos(ang)
		pz := dist * math.Sin(ang)
		rx := rng.rangeF(0.032, 0.056)
		ry := rng.rangeF(0.016, 0.028)
		rz := rng.rangeF(0.026, 0.048)
		yaw := rng.rangeF(0, 2*math.Pi)
		pitch := rng.rangeF(-0.18, 0.18)
		target := &pebbles
		if i%6 == 0 {
			target = &moss
		}
		target.addEllipsoid(px, 0.038+ry*0.55, pz, rx, ry, rz, 6, 10, yaw, pitch)
	}

	// Flanking utility stones (yuoke-ishi on left, teshoku-ishi on right)
	granite.addEllipsoid(-0.37, 0.085, 0.16, 0.12, 0.068, 0.10, 7, 12, 0.35, 0.04)
	granite.addEllipsoid(0.36, 0.105, 0.12, 0.11, 0.082, 0.095, 7, 12, -0.42, -0.03)
	// Subtle moss tufts nestled near the flanking stones
	moss.addEllipsoid(-0.27, 0.058, 0.24, 0.058, 0.028, 0.052, 6, 10, 0.2, 0.0)
	moss.addEllipsoid(0.26, 0.055, -0.22, 0.064, 0.026, 0.048, 6, 10, -0.5, 0.0)

	// 2. Carved granite stone basin (chozubachi) with organic boulder modulation
	phaseA := rng.rangeF(0, 2*math.Pi)
	phaseB := rng.rangeF(0, 2*math.Pi)
	stoneProfile := [][2]float64{
		{0.000, 0.030},
		{0.195, 0.030},
		{0.238, 0.095},
		{0.268, 0.195},
		{0.274, 0.315},
		{0.264, 0.420},
		{0.244, 0.478}, // outer top shoulder
		{0.218, 0.492}, // flat chiseled rim
		{0.172, 0.492}, // inner rim edge
		{0.158, 0.468}, // hollowed cavity wall
		{0.146, 0.360},
		{0.112, 0.285},
		{0.000, 0.275}, // cavity floor
	}
	granite.addLathe(stoneProfile, 32, 0, 0, func(ang, y, r float64) float64 {
		// Keep the inner hollowed bowl smooth and circular; perturb only outer boulder walls.
		if r < 0.185 || y > 0.485 {
			return 0
		}
		env := math.Sin(math.Max(0, math.Min(1, (y-0.03)/0.45)) * math.Pi)
		return env * (0.014*math.Sin(3.0*ang+phaseA) + 0.009*math.Cos(5.0*ang+phaseB) + 0.005*math.Sin(7.0*ang))
	})

	// 3. Bamboo kakehi spout pipe assembly behind the basin (-Z)
	postX, postZ := 0.0, -0.345
	postH := 0.84 + rng.rangeF(-0.02, 0.02)
	postR := 0.034
	// Vertical bamboo standpipe
	bamboo.addCylinder([3]float64{postX, 0.0, postZ}, [3]float64{postX, postH, postZ}, postR*1.04, postR, 16, true, true)
	// Bamboo culm node rings along the vertical post
	for ny := 0.14; ny < postH-0.06; ny += 0.17 {
		bamboo.addTorus(postX, ny, postZ, postR*1.02, 0.0045, 16, 8)
	}

	// Horizontal slightly-sloped bamboo delivery spout (kakehi)
	spoutY0 := 0.65
	spoutY1 := 0.605
	spoutZ0 := postZ - 0.035
	spoutZ1 := -0.055
	spoutR := 0.022
	bamboo.addCylinder([3]float64{postX, spoutY0, spoutZ0}, [3]float64{postX, spoutY1, spoutZ1}, spoutR, spoutR*0.95, 14, true, true)
	// Bamboo node rings along the horizontal spout (rotated around X via short collars)
	for _, f := range []float64{0.35, 0.72} {
		nz := spoutZ0 + f*(spoutZ1-spoutZ0)
		ny := spoutY0 + f*(spoutY1-spoutY0)
		bamboo.addCylinder([3]float64{postX, ny, nz - 0.007}, [3]float64{postX, ny, nz + 0.007}, spoutR*1.12, spoutR*1.12, 14, true, true)
	}
	// Angled lower lip extension at spout mouth
	bamboo.addRotatedBox(postX, spoutY1-0.011, spoutZ1+0.022, 0.028, 0.008, 0.052, 0.14, 0, 0)

	// Dark palm-fiber twine (shuro-nawa) lashing wrapping the post-spout junction
	for i := 0; i < 4; i++ {
		offY := (float64(i) - 1.5) * 0.011
		twine.addTorus(postX, spoutY0+offY, postZ, postR+0.006, 0.0055, 16, 8)
	}
	twine.addRotatedBox(postX, spoutY0, postZ+0.026, 0.054, 0.048, 0.018, 0.2, 0, 0)

	// 4. Bamboo rest sticks (watashi-dake) & resting ladle (hishaku) across the stone rim
	stickY := 0.502
	bamboo.addCylinder([3]float64{-0.225, stickY, 0.075}, [3]float64{0.225, stickY, 0.075}, 0.009, 0.009, 10, true, true)
	bamboo.addCylinder([3]float64{-0.210, stickY, 0.125}, [3]float64{0.210, stickY, 0.125}, 0.009, 0.009, 10, true, true)

	// Ladle handle resting diagonally across the rest sticks
	handleY := stickY + 0.016
	h0 := [3]float64{-0.175, handleY, 0.175}
	h1 := [3]float64{0.195, handleY + 0.006, 0.055}
	bamboo.addCylinder(h0, h1, 0.007, 0.006, 10, true, true)
	// Ladle hollow bamboo cup at h0 end
	cupX, cupZ := h0[0]-0.022, h0[2]+0.008
	cupProfile := [][2]float64{
		{0.000, handleY - 0.032},
		{0.038, handleY - 0.032},
		{0.042, handleY + 0.028},
		{0.036, handleY + 0.028},
		{0.032, handleY - 0.024},
		{0.000, handleY - 0.024},
	}
	bamboo.addLathe(cupProfile, 16, cupX, cupZ, nil)

	// 5. Translucent water surface in the carved stone basin & pouring stream
	if opts.Water {
		waterY := 0.445
		water.addWaterDisc(0, waterY, 0, 0.155, 6, 28, 0.0032)
		streamPts := make([][3]float64, 9)
		streamRad := make([]float64, 9)
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			zPos := (spoutZ1 + 0.032) + t*0.048
			yPos := (spoutY1 - 0.008) - t*t*(spoutY1-0.008-waterY)
			streamPts[i] = [3]float64{postX, yPos, zPos}
			streamRad[i] = 0.0068 - 0.0018*t
		}
		water.addTube(streamPts, streamRad, 8, true, true)
	}

	return []mwfnMatSpec{
		{
			name:      "granite_carved",
			mesh:      &granite,
			color:     mwfnRGB(0.44, 0.45, 0.43),
			metallic:  0.02,
			roughness: 0.86,
		},
		{
			name:      "river_pebble",
			mesh:      &pebbles,
			color:     mwfnRGB(0.28, 0.30, 0.29),
			metallic:  0.02,
			roughness: 0.56,
		},
		{
			name:      "bamboo_natural",
			mesh:      &bamboo,
			color:     mwfnRGB(0.56, 0.52, 0.28),
			metallic:  0.0,
			roughness: 0.46,
		},
		{
			name:      "twine_dark",
			mesh:      &twine,
			color:     mwfnRGB(0.14, 0.11, 0.09),
			metallic:  0.0,
			roughness: 0.90,
		},
		{
			name:      "moss_stone",
			mesh:      &moss,
			color:     mwfnRGB(0.24, 0.34, 0.18),
			metallic:  0.0,
			roughness: 0.88,
		},
		{
			name:        "water_clear",
			mesh:        &water,
			color:       mwfnRGBA(0.48, 0.74, 0.78, 0.66),
			metallic:    0.0,
			roughness:   0.05,
			ior:         1.333,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
	}
}

// -----------------------------------------------------------------------------
// Scaling, Grounding, Tangent Calculation & GLB Export
// -----------------------------------------------------------------------------

func mwfnComputeBounds(specs []mwfnMatSpec) scenecore4.Box {
	b := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	for _, sp := range specs {
		for _, p := range sp.mesh.pos {
			b.Min[0] = min(b.Min[0], float64(p.X))
			b.Min[1] = min(b.Min[1], float64(p.Y))
			b.Min[2] = min(b.Min[2], float64(p.Z))
			b.Max[0] = max(b.Max[0], float64(p.X))
			b.Max[1] = max(b.Max[1], float64(p.Y))
			b.Max[2] = max(b.Max[2], float64(p.Z))
		}
	}
	return b
}

func mwfnTransformAndGround(specs []mwfnMatSpec, opts mwfnOptions) scenecore4.Box {
	raw := mwfnComputeBounds(specs)
	natW := raw.Max[0] - raw.Min[0]
	natH := raw.Max[1] - raw.Min[1]
	natD := raw.Max[2] - raw.Min[2]

	sx, sy, sz := opts.Scale, opts.Scale, opts.Scale
	if opts.Width > 0 && natW > mwfnEps {
		sx *= opts.Width / natW
	}
	if opts.Height > 0 && natH > mwfnEps {
		sy *= opts.Height / natH
	}
	if opts.Depth > 0 && natD > mwfnEps {
		sz *= opts.Depth / natD
	}

	cx := (raw.Min[0] + raw.Max[0]) * 0.5
	cz := (raw.Min[2] + raw.Max[2]) * 0.5
	minY := raw.Min[1]

	// Inverse-transpose scale for normals: (1/sx, 1/sy, 1/sz).
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sp := range specs {
		for i := range sp.mesh.pos {
			p := sp.mesh.pos[i]
			sp.mesh.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sp.mesh.nrm[i]
			sp.mesh.nrm[i] = mwfnNorm3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
		}
	}
	return mwfnComputeBounds(specs)
}

func mwfnComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	nVerts := len(mesh.Positions)
	if nVerts == 0 || len(mesh.Normals) != nVerts || len(mesh.UVs) != nVerts {
		return
	}
	tan1 := make([][3]float64, nVerts)
	tan2 := make([][3]float64, nVerts)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(u1.X - u0.X)
		t1 := float64(u1.Y - u0.Y)
		s2 := float64(u2.X - u0.X)
		t2 := float64(u2.Y - u0.Y)

		denom := s1*t2 - s2*t1
		if math.Abs(denom) < mwfnEps {
			continue
		}
		r := 1.0 / denom
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx][0] += sdir[0]
			tan1[idx][1] += sdir[1]
			tan1[idx][2] += sdir[2]
			tan2[idx][0] += tdir[0]
			tan2[idx][1] += tdir[1]
			tan2[idx][2] += tdir[2]
		}
	}

	tangents := make([]math3d.Vec4, nVerts)
	for i := 0; i < nVerts; i++ {
		n := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := n[0]*t[0] + n[1]*t[1] + n[2]*t[2]
		tx, ty, tz := t[0]-n[0]*dot, t[1]-n[1]*dot, t[2]-n[2]*dot
		l := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if l < mwfnEps {
			ref := [3]float64{1, 0, 0}
			if math.Abs(n[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			ortho := mwfnUnit(mwfnCross(n, ref))
			tangents[i] = math3d.Vec4{X: float32(ortho[0]), Y: float32(ortho[1]), Z: float32(ortho[2]), W: 1}
			continue
		}
		tx, ty, tz = tx/l, ty/l, tz/l
		c := mwfnCross(n, [3]float64{tx, ty, tz})
		w := float32(1.0)
		if c[0]*tan2[i][0]+c[1]*tan2[i][1]+c[2]*tan2[i][2] < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: float32(tx), Y: float32(ty), Z: float32(tz), W: w}
	}
	mesh.Tangents = tangents
}

func mwfnBuildScene(opts mwfnOptions) (*scenemodel.Built, mwfnReport, error) {
	cfg, err := mwfnNormalizeOptions(opts)
	if err != nil {
		return nil, mwfnReport{}, err
	}
	rng := mwfnNewRNG(cfg.Seed)

	var specs []mwfnMatSpec
	switch cfg.Style {
	case mwfnStylePark:
		specs = mwfnBuildPark(cfg, rng)
	case mwfnStyleWall:
		specs = mwfnBuildWall(cfg, rng)
	case mwfnStyleTsukubai:
		specs = mwfnBuildTsukubai(cfg, rng)
	default:
		return nil, mwfnReport{}, fmt.Errorf("unsupported style %q", cfg.Style)
	}

	bounds := mwfnTransformAndGround(specs, cfg)

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
	)

	for _, sp := range specs {
		if len(sp.mesh.pos) == 0 || len(sp.mesh.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.mesh.pos,
			Normals:   sp.mesh.nrm,
			UVs:       sp.mesh.uv,
			Indices:   authorwinding.FaceOutward(sp.mesh.pos, sp.mesh.nrm, sp.mesh.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mwfnComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}

		mat := scenemodel.Material{
			Name:        sp.name,
			BaseColor:   sp.color,
			Metallic:    sp.metallic,
			Roughness:   sp.roughness,
			Clearcoat:   sp.clearcoat,
			IOR:         sp.ior,
			AlphaMode:   sp.alphaMode,
			DoubleSided: sp.doubleSided || sp.name == "cast_iron_green",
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

	nodeName := "mesh_waterfountain_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mwfnReport{}, err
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

	rep := mwfnReport{
		Style:       cfg.Style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Scale:       cfg.Scale,
		Water:       cfg.Water,
		DogBowl:     cfg.DogBowl && cfg.Style == mwfnStylePark,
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

func mwfnWriteGLB(outPath string, opts mwfnOptions) (mwfnReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mwfnReport{}, fmt.Errorf("gen mesh waterfountain: output path is empty")
	}
	built, rep, err := mwfnBuildScene(opts)
	if err != nil {
		return mwfnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwfnReport{}, fmt.Errorf("gen mesh waterfountain: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwfnReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mwfnReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
