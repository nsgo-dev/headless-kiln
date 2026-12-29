package meshbe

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

var MeshbeerbarrelCommand = &clikit.Command{
	Name:    "meshbeerbarrel",
	Summary: "Generate procedural tavern ale keg, stacked wine cask cellar rack, and pirate rum barrel cluster GLBs (keg, rack, cluster)",
	Define:  mbbrDefine,
}

const (
	mbbrDefaultStyle    = "keg"
	mbbrDefaultHoops    = 4
	mbbrDefaultSegments = 24
	mbbrDefaultSeed     = int64(1)

	mbbrMinDim      = 0.3
	mbbrMaxDim      = 6.0
	mbbrMinHoops    = 2
	mbbrMaxHoops    = 8
	mbbrMinSegments = 12
	mbbrMaxSegments = 48
)

type mbbrOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Hoops    int
	Props    bool
	Segments int
	Seed     int64
}

type mbbrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Hoops     int        `json:"hoops"`
	Props     bool       `json:"props"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbbrResult struct {
	clikit.Result
	mbbrReport
}

func mbbrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		hoops    int
		props    bool
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbbrDefaultStyle, "barrel composition `style`: keg, rack, or cluster")
	fs.Float64Var(&width, "width", 0, "overall `width` along X in meters (0 = style default; 0.3..6.0)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` along Z in meters (0 = style default; 0.3..6.0)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters (0 = style default; 0.3..6.0)")
	fs.IntVar(&hoops, "hoops", mbbrDefaultHoops, "forged iron `hoops` per barrel (2..8)")
	fs.BoolVar(&props, "props", true, "include tavern and dockside accent props (bucket, mug, chocks, rope, crate, bottle, lantern)")
	fs.IntVar(&segments, "segments", mbbrDefaultSegments, "radial `segments` for barrel staves and hoops (12..48)")
	fs.Int64Var(&seed, "seed", mbbrDefaultSeed, "deterministic PRNG `seed` for subtle prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh beerbarrel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh beerbarrel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbbrValidStyle(style) {
			return clikit.Usagef("-style must be keg, rack, or cluster, got %q", style)
		}

		if !mbbrValidDim(width) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mbbrMinDim, mbbrMaxDim, width)
		}
		if !mbbrValidDim(depth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mbbrMinDim, mbbrMaxDim, depth)
		}
		if !mbbrValidDim(height) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mbbrMinDim, mbbrMaxDim, height)
		}
		if hoops < mbbrMinHoops || hoops > mbbrMaxHoops {
			return clikit.Usagef("-hoops must be in [%d, %d], got %d", mbbrMinHoops, mbbrMaxHoops, hoops)
		}
		if segments < mbbrMinSegments || segments > mbbrMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mbbrMinSegments, mbbrMaxSegments, segments)
		}

		opts := mbbrOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Hoops:    hoops,
			Props:    props,
			Segments: segments,
			Seed:     seed,
		}

		rep, err := mbbrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbbrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbeerbarrel"},
			mbbrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, hoops=%d, props=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Hoops, rep.Props, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbbrValidStyle(style string) bool {
	switch style {
	case "keg", "rack", "cluster":
		return true
	default:
		return false
	}
}

func mbbrValidDim(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= mbbrMinDim && v <= mbbrMaxDim)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mbbrRNG struct {
	state uint64
}

func mbbrNewRNG(seed int64) *mbbrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbbrRNG{state: s}
}

func (r *mbbrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbbrRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbbrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mbbrMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mbbrParts struct {
	oak     *mbbrMesh
	timber  *mbbrMesh
	iron    *mbbrMesh
	brass   *mbbrMesh
	pewter  *mbbrMesh
	rope    *mbbrMesh
	glass   *mbbrMesh
	lantern *mbbrMesh
}

func mbbrNewParts() *mbbrParts {
	return &mbbrParts{
		oak:     &mbbrMesh{},
		timber:  &mbbrMesh{},
		iron:    &mbbrMesh{},
		brass:   &mbbrMesh{},
		pewter:  &mbbrMesh{},
		rope:    &mbbrMesh{},
		glass:   &mbbrMesh{},
		lantern: &mbbrMesh{},
	}
}

func mbbrPaletteSpecs() [8]mbbrMatSpec {
	return [8]mbbrMatSpec{
		{name: "oak_staves", color: [3]float32{0.44, 0.28, 0.14}, roughness: 0.78, metallic: 0.0},
		{name: "dark_timber", color: [3]float32{0.27, 0.17, 0.09}, roughness: 0.85, metallic: 0.0},
		{name: "forged_iron", color: [3]float32{0.16, 0.16, 0.18}, roughness: 0.46, metallic: 0.86},
		{name: "burnished_brass", color: [3]float32{0.80, 0.59, 0.22}, roughness: 0.28, metallic: 0.90},
		{name: "pewter", color: [3]float32{0.62, 0.64, 0.67}, roughness: 0.36, metallic: 0.84},
		{name: "hemp_rope", color: [3]float32{0.66, 0.54, 0.35}, roughness: 0.90, metallic: 0.0},
		{name: "green_glass", color: [3]float32{0.13, 0.34, 0.17}, roughness: 0.14, metallic: 0.06},
		{name: "lantern_glow", color: [3]float32{0.98, 0.79, 0.38}, emissive: [3]float32{1.40, 0.92, 0.28}, roughness: 0.18, metallic: 0.0},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mbbrMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mbbrRotPoint(lx, ly, lz, rx, ry, rz float64) [3]float64 {
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	// Z then X then Y Euler rotation.
	x1 := lx*crz - ly*srz
	y1 := lx*srz + ly*crz
	z1 := lz

	y2 := y1*crx - z1*srx
	z2 := y1*srx + z1*crx
	x2 := x1

	x3 := x2*cry + z2*sry
	z3 := -x2*sry + z2*cry
	y3 := y2
	return [3]float64{x3, y3, z3}
}

func (m *mbbrMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mbbrMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mbbrMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxRot(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mbbrMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xform := func(lx, ly, lz float64) [3]float64 {
		p := mbbrRotPoint(lx, ly, lz, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	m.addQuad(c001, c101, c111, c011, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c100, c000, c010, c110, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c101, c100, c110, c111, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c000, c001, c011, c010, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c011, c111, c110, c010, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad(c000, c100, c101, c001, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// addWedgeX creates a triangular prism wedge with cross-section in X-Y extruded along Z.
// The right angle sits at (cx - sign*sx/2, cy - sy/2) and slopes down to (cx + sign*sx/2, cy - sy/2).
func (m *mbbrMesh) addWedgeX(cx, cy, cz, sx, sy, sz float64, facePosX bool) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	if facePosX {
		// High back at x0, tapered toe at x1.
		b00, b10, t00 := [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x0, y1, z0}
		b01, b11, t01 := [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x0, y1, z1}
		// Front (+Z) & back (-Z) triangles
		m.addTri(b01, b11, t01, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{0, sy})
		m.addTri(b10, b00, t00, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy})
		// Bottom (-Y)
		m.addQuad(b00, b10, b11, b01, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
		// Back vertical (-X)
		m.addQuad(b00, b01, t01, t00, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
		// Sloped top (+X/+Y)
		m.addQuad(b11, b10, t00, t01, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	} else {
		// High back at x1, tapered toe at x0.
		b00, b10, t10 := [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}
		b01, b11, t11 := [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}
		m.addTri(b01, b11, t11, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy})
		m.addTri(b10, b00, t10, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{0, sy})
		m.addQuad(b00, b10, b11, b01, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
		m.addQuad(b11, b10, t10, t11, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
		m.addQuad(b00, b01, t11, t10, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	}
}

// addLatheY builds a surface of revolution around the local Y axis from a list of (radius, y) profile points,
// rotated by (rx, ry, rz) and translated to (cx, cy, cz).
// Profile points should run from bottom to top so outward normals face away from the axis.
func (m *mbbrMesh) addLatheY(cx, cy, cz float64, profile [][2]float64, segs int, rx, ry, rz float64) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][][3]float64, len(profile))
	vCoords := make([]float64, len(profile))
	accum := 0.0
	for pIdx, pt := range profile {
		if pIdx > 0 {
			dr := pt[0] - profile[pIdx-1][0]
			dy := pt[1] - profile[pIdx-1][1]
			accum += math.Hypot(dr, dy)
		}
		vCoords[pIdx] = accum
		ring := make([][3]float64, segs)
		r, ly := pt[0], pt[1]
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			lx := r * math.Cos(ang)
			lz := r * math.Sin(ang)
			rp := mbbrRotPoint(lx, ly, lz, rx, ry, rz)
			ring[i] = [3]float64{cx + rp[0], cy + rp[1], cz + rp[2]}
		}
		rings[pIdx] = ring
	}

	for pIdx := 0; pIdx < len(profile)-1; pIdx++ {
		r0 := profile[pIdx][0]
		r1 := profile[pIdx+1][0]
		if r0 <= 1e-7 && r1 <= 1e-7 {
			continue
		}
		v0, v1 := vCoords[pIdx], vCoords[pIdx+1]
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			if r0 <= 1e-7 {
				m.addTri(rings[pIdx][0], rings[pIdx+1][i], rings[pIdx+1][ni],
					[2]float64{0.5 * (u0 + u1), v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			} else if r1 <= 1e-7 {
				m.addTri(rings[pIdx][ni], rings[pIdx][i], rings[pIdx+1][0],
					[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{0.5 * (u0 + u1), v1})
			} else {
				m.addQuad(rings[pIdx][ni], rings[pIdx][i], rings[pIdx+1][i], rings[pIdx+1][ni],
					[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			}
		}
	}
}

// addCyl builds a cylinder/frustum from p0 to p1 with radii r0 and r1.
func (m *mbbrMesh) addCyl(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Choose perpendicular basis (u, v) such that u x v = axis.
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	ux := ref[1]*az - ref[2]*ay
	uy := ref[2]*ax - ref[0]*az
	uz := ref[0]*ay - ref[1]*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen

	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		ring0[i] = [3]float64{p0[0] + r0*rx, p0[1] + r0*ry, p0[2] + r0*rz}
		ring1[i] = [3]float64{p1[0] + r1*rx, p1[1] + r1*ry, p1[2] + r1*rz}
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}

	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(p0, ring0[ni], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(p1, ring1[i], ring1[ni], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// addTube sweeps a circular tube of radius tubeR along a sequence of 3D centerline points.
func (m *mbbrMesh) addTube(pts [][3]float64, tubeR float64, radialSegs int, capEnds bool) {
	if len(pts) < 2 || tubeR <= 1e-6 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	n := len(pts)
	rings := make([][][3]float64, n)
	vDist := make([]float64, n)

	var prevU [3]float64
	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		if i == 0 {
			tx, ty, tz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		} else if i == n-1 {
			tx, ty, tz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		} else {
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tLen := math.Sqrt(tx*tx + ty*ty + tz*tz)
		if tLen < 1e-9 {
			tx, ty, tz = 0, 1, 0
		} else {
			tx, ty, tz = tx/tLen, ty/tLen, tz/tLen
		}
		if i > 0 {
			dx, dy, dz := pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1], pts[i][2]-pts[i-1][2]
			vDist[i] = vDist[i-1] + math.Sqrt(dx*dx+dy*dy+dz*dz)
		}

		var ux, uy, uz float64
		if i == 0 {
			ref := [3]float64{0, 1, 0}
			if math.Abs(ty) > 0.9 {
				ref = [3]float64{1, 0, 0}
			}
			ux = ref[1]*tz - ref[2]*ty
			uy = ref[2]*tx - ref[0]*tz
			uz = ref[0]*ty - ref[1]*tx
		} else {
			// Parallel transport of previous U perpendicular to current tangent.
			dot := prevU[0]*tx + prevU[1]*ty + prevU[2]*tz
			ux = prevU[0] - dot*tx
			uy = prevU[1] - dot*ty
			uz = prevU[2] - dot*tz
		}
		uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
		if uLen < 1e-9 {
			ux, uy, uz = 1, 0, 0
		} else {
			ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
		}
		prevU = [3]float64{ux, uy, uz}

		vx := ty*uz - tz*uy
		vy := tz*ux - tx*uz
		vz := tx*uy - ty*ux

		ring := make([][3]float64, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[j] = [3]float64{
				pts[i][0] + tubeR*(ux*ca+vx*sa),
				pts[i][1] + tubeR*(uy*ca+vy*sa),
				pts[i][2] + tubeR*(uz*ca+vz*sa),
			}
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < radialSegs; j++ {
			nj := (j + 1) % radialSegs
			u0 := float64(j) / float64(radialSegs)
			u1 := float64(j+1) / float64(radialSegs)
			m.addQuad(rings[i][j], rings[i][nj], rings[i+1][nj], rings[i+1][j],
				[2]float64{u0, vDist[i]}, [2]float64{u1, vDist[i]}, [2]float64{u1, vDist[i+1]}, [2]float64{u0, vDist[i+1]})
		}
	}

	if capEnds {
		for j := 0; j < radialSegs; j++ {
			nj := (j + 1) % radialSegs
			m.addTri(pts[0], rings[0][nj], rings[0][j], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
			m.addTri(pts[n-1], rings[n-1][j], rings[n-1][nj], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// -----------------------------------------------------------------------------
// Barrel & Prop Sub-Assemblies
// -----------------------------------------------------------------------------

// mbbrBilgeRadius returns the barrel outer radius at normalized axial coordinate t in [-0.5, 0.5].
func mbbrBilgeRadius(rHead, rBilge, t float64) float64 {
	u := 2.0 * t
	return rHead + (rBilge-rHead)*(1.0-u*u)
}

type mbbrBarrelSpec struct {
	cx, cy, cz float64
	length     float64
	rHead      float64
	rBilge     float64
	rx, ry, rz float64
	hoops      int
	segs       int
	spigotPosY bool // add brass spigot on the +Y local head (which faces +Z when rx = pi/2)
	bungSide   bool // add wooden bung plug on the bilge side (+Z local, which faces +Y when rx = pi/2)
}

// mbbrAddBarrel constructs a bilged oak barrel with recessed circular heads, chime lips,
// riveted forged iron hoops, optional wooden bung plug, and optional burnished brass spigot.
// In local space the barrel axis is Y in [-length/2, +length/2].
func mbbrAddBarrel(parts *mbbrParts, spec mbbrBarrelSpec) {
	halfL := spec.length * 0.5
	staveThick := spec.rHead * 0.10
	chimeDepth := spec.length * 0.055
	rInner := spec.rHead - staveThick
	const axialSteps = 12

	// Build oak barrel profile from bottom recessed head -> bottom chime -> bilge -> top chime -> top recessed head.
	profile := make([][2]float64, 0, axialSteps+9)
	profile = append(profile,
		[2]float64{0, -halfL + chimeDepth},
		[2]float64{rInner, -halfL + chimeDepth},
		[2]float64{rInner, -halfL},
		[2]float64{spec.rHead, -halfL},
	)
	for i := 1; i < axialSteps; i++ {
		t := -0.5 + float64(i)/float64(axialSteps)
		r := mbbrBilgeRadius(spec.rHead, spec.rBilge, t)
		profile = append(profile, [2]float64{r, t * spec.length})
	}
	profile = append(profile,
		[2]float64{spec.rHead, halfL},
		[2]float64{rInner, halfL},
		[2]float64{rInner, halfL - chimeDepth},
		[2]float64{0, halfL - chimeDepth},
	)
	parts.oak.addLatheY(spec.cx, spec.cy, spec.cz, profile, spec.segs, spec.rx, spec.ry, spec.rz)

	// Add forged iron hoops symmetrically along the barrel bilge, with rivet studs.
	hoopWidth := spec.length * 0.042
	if spec.hoops >= 6 {
		hoopWidth = spec.length * 0.034
	}
	hoopThick := spec.rHead * 0.032
	hoopPositions := mbbrHoopPositions(spec.hoops)
	rivetCount := 8
	if spec.segs >= 24 {
		rivetCount = 10
	}

	for _, tCenter := range hoopPositions {
		t0 := tCenter - 0.5*(hoopWidth/spec.length)
		t1 := tCenter + 0.5*(hoopWidth/spec.length)
		if t0 < -0.49 {
			t0 = -0.49
		}
		if t1 > 0.49 {
			t1 = 0.49
		}
		r0 := mbbrBilgeRadius(spec.rHead, spec.rBilge, t0)
		r1 := mbbrBilgeRadius(spec.rHead, spec.rBilge, t1)
		y0 := t0 * spec.length
		y1 := t1 * spec.length
		hoopProf := [][2]float64{
			{r0 - 0.002, y0},
			{r0 + hoopThick, y0},
			{r1 + hoopThick, y1},
			{r1 - 0.002, y1},
		}
		parts.iron.addLatheY(spec.cx, spec.cy, spec.cz, hoopProf, spec.segs, spec.rx, spec.ry, spec.rz)

		// Forged iron rivets around each hoop.
		rMid := mbbrBilgeRadius(spec.rHead, spec.rBilge, tCenter) + hoopThick + 0.003
		yMid := tCenter * spec.length
		rivetSize := hoopWidth * 0.34
		for ri := 0; ri < rivetCount; ri++ {
			ang := 2.0 * math.Pi * (float64(ri) + 0.5) / float64(rivetCount)
			lx := rMid * math.Cos(ang)
			lz := rMid * math.Sin(ang)
			rp := mbbrRotPoint(lx, yMid, lz, spec.rx, spec.ry, spec.rz)
			parts.iron.addBoxRot(spec.cx+rp[0], spec.cy+rp[1], spec.cz+rp[2],
				rivetSize, rivetSize, rivetSize, spec.rx, spec.ry, spec.rz)
		}
	}

	// Local-to-world helper for attachments.
	toWorld := func(lx, ly, lz float64) [3]float64 {
		rp := mbbrRotPoint(lx, ly, lz, spec.rx, spec.ry, spec.rz)
		return [3]float64{spec.cx + rp[0], spec.cy + rp[1], spec.cz + rp[2]}
	}

	// Wooden bung plug on the bilge side (-Z local maps to +Y when rx = +pi/2).
	if spec.bungSide {
		bungR := spec.rHead * 0.095
		p0 := toWorld(0, 0, -(spec.rBilge - 0.015))
		p1 := toWorld(0, 0, -(spec.rBilge + 0.028))
		parts.rope.addCyl(p0, p1, bungR*0.85, bungR, 12, false, true)
	}

	// Burnished brass tap spigot on the +Y local recessed head.
	if spec.spigotPosY {
		// In horizontal keg orientation (rx = +pi/2), local +Y -> world +Z, local +Z -> world -Y.
		// Place spigot in the lower third of the front head (+Z local = downward in world).
		spigotZ := spec.rHead * 0.42
		headY := halfL - chimeDepth

		// Brass mounting escutcheon flange collar.
		parts.brass.addCyl(
			toWorld(0, headY-0.005, spigotZ),
			toWorld(0, headY+0.022, spigotZ),
			0.036, 0.030, 14, true, true,
		)
		// Main horizontal brass tap pipe extending out past the chime.
		spoutBaseY := headY + 0.020
		spoutTipY := halfL + 0.115
		parts.brass.addCyl(
			toWorld(0, spoutBaseY, spigotZ),
			toWorld(0, spoutTipY, spigotZ),
			0.017, 0.014, 12, false, true,
		)
		// Valve housing boss on top of tap pipe (-Z local = world +Y).
		valveY := halfL + 0.055
		parts.brass.addCyl(
			toWorld(0, valveY, spigotZ+0.015),
			toWorld(0, valveY, spigotZ-0.055),
			0.015, 0.011, 10, true, true,
		)
		// Brass T-handle crossbar for turning the tap valve.
		parts.brass.addCyl(
			toWorld(-0.045, valveY, spigotZ-0.050),
			toWorld(0.045, valveY, spigotZ-0.050),
			0.007, 0.007, 10, true, true,
		)
		// Downturned pouring nozzle (+Z local = world -Y).
		parts.brass.addCyl(
			toWorld(0, spoutTipY-0.008, spigotZ),
			toWorld(0, spoutTipY-0.008, spigotZ+0.055),
			0.013, 0.009, 10, false, true,
		)
	}
}

func mbbrHoopPositions(hoops int) []float64 {
	if hoops < 2 {
		hoops = 2
	}
	// Distribute hoops symmetrically between -0.43 and +0.43, leaving a clean bilge center when even.
	pos := make([]float64, 0, hoops)
	if hoops == 2 {
		return []float64{-0.38, 0.38}
	}
	if hoops == 4 {
		return []float64{-0.42, -0.21, 0.21, 0.42}
	}
	if hoops == 6 {
		return []float64{-0.43, -0.27, -0.11, 0.11, 0.27, 0.43}
	}
	for i := 0; i < hoops; i++ {
		t := -0.43 + 0.86*float64(i)/float64(hoops-1)
		pos = append(pos, t)
	}
	return pos
}

// mbbrAddDripBucket creates a tapered oak tavern drip bucket with iron bands and arched handle.
func mbbrAddDripBucket(parts *mbbrParts, cx, yBase, cz, scale float64) {
	h := 0.24 * scale
	rBot := 0.105 * scale
	rTop := 0.138 * scale
	wall := 0.014 * scale

	prof := [][2]float64{
		{0, 0},
		{rBot, 0},
		{rTop, h},
		{rTop - wall, h},
		{rBot - wall, wall * 1.4},
		{0, wall * 1.4},
	}
	parts.oak.addLatheY(cx, yBase, cz, prof, 18, 0, 0, 0)

	// Two forged iron bands around the bucket.
	for _, f := range []float64{0.25, 0.78} {
		y0 := (f - 0.06) * h
		y1 := (f + 0.06) * h
		r0 := rBot + (rTop-rBot)*(y0/h)
		r1 := rBot + (rTop-rBot)*(y1/h)
		band := [][2]float64{
			{r0 - 0.001, y0},
			{r0 + 0.005*scale, y0},
			{r1 + 0.005*scale, y1},
			{r1 - 0.001, y1},
		}
		parts.iron.addLatheY(cx, yBase, cz, band, 18, 0, 0, 0)
	}

	// Side ears and arched iron bail handle resting slightly tilted.
	earR := rTop + 0.008*scale
	for _, side := range []float64{-1, 1} {
		parts.iron.addBox(cx+side*earR, yBase+h*0.92, cz, 0.014*scale, 0.036*scale, 0.022*scale)
	}
	const arcPts = 12
	bail := make([][3]float64, arcPts)
	bailR := earR * 1.02
	tilt := 0.55 // tilted forward so it sits naturally over the rim
	for i := 0; i < arcPts; i++ {
		ang := math.Pi * float64(i) / float64(arcPts-1)
		lx := -bailR * math.Cos(ang)
		ly := bailR * math.Sin(ang)
		wy := yBase + h*0.96 + ly*math.Cos(tilt)
		wz := cz + ly*math.Sin(tilt)
		bail[i] = [3]float64{cx + lx, wy, wz}
	}
	parts.iron.addTube(bail, 0.005*scale, 8, true)
}

// mbbrAddPewterMug creates a medieval pewter tavern tankard with base foot, lip band, and curved handle.
func mbbrAddPewterMug(parts *mbbrParts, cx, yBase, cz, yaw, scale float64) {
	h := 0.145 * scale
	rFoot := 0.056 * scale
	rBot := 0.050 * scale
	rTop := 0.044 * scale
	wall := 0.006 * scale

	prof := [][2]float64{
		{0, 0},
		{rFoot, 0},
		{rFoot, 0.014 * scale},
		{rBot, 0.020 * scale},
		{rTop, h - 0.012*scale},
		{rTop + 0.004*scale, h - 0.006*scale},
		{rTop + 0.003*scale, h},
		{rTop - wall, h},
		{rBot - wall, 0.018 * scale},
		{0, 0.018 * scale},
	}
	parts.pewter.addLatheY(cx, yBase, cz, prof, 16, 0, yaw, 0)

	// Curved C-handle along local +X rotated by yaw.
	const hPts = 10
	handle := make([][3]float64, hPts)
	for i := 0; i < hPts; i++ {
		t := float64(i) / float64(hPts-1)
		ang := -0.45*math.Pi + 0.90*math.Pi*t
		lx := rTop + 0.036*scale*math.Cos(ang)
		ly := h*0.52 + 0.042*scale*math.Sin(ang)
		rp := mbbrRotPoint(lx, ly, 0, 0, yaw, 0)
		handle[i] = [3]float64{cx + rp[0], yBase + rp[1], cz + rp[2]}
	}
	parts.pewter.addTube(handle, 0.0065*scale, 8, true)
}

// mbbrAddRumBottle creates a corked tinted green glass bottle.
func mbbrAddRumBottle(parts *mbbrParts, cx, yBase, cz, scale float64) {
	prof := [][2]float64{
		{0, 0},
		{0.042 * scale, 0},
		{0.045 * scale, 0.015 * scale},
		{0.045 * scale, 0.145 * scale},
		{0.040 * scale, 0.178 * scale},
		{0.022 * scale, 0.205 * scale},
		{0.017 * scale, 0.258 * scale},
		{0.021 * scale, 0.264 * scale},
		{0.021 * scale, 0.274 * scale},
		{0.014 * scale, 0.274 * scale},
		{0.014 * scale, 0.240 * scale},
		{0, 0.240 * scale},
	}
	parts.glass.addLatheY(cx, yBase, cz, prof, 16, 0, 0, 0)

	// Tapered cork stopper protruding from the neck.
	corkProf := [][2]float64{
		{0, 0.255 * scale},
		{0.013 * scale, 0.255 * scale},
		{0.016 * scale, 0.296 * scale},
		{0, 0.296 * scale},
	}
	parts.rope.addLatheY(cx, yBase, cz, corkProf, 12, 0, 0, 0)
}

// mbbrAddBrassLantern creates a medieval/nautical brass ship lantern with glowing glass chamber.
func mbbrAddBrassLantern(parts *mbbrParts, cx, yBase, cz, scale float64) {
	// Stepped brass base.
	baseProf := [][2]float64{
		{0, 0},
		{0.088 * scale, 0},
		{0.084 * scale, 0.020 * scale},
		{0.068 * scale, 0.036 * scale},
		{0.064 * scale, 0.052 * scale},
		{0, 0.052 * scale},
	}
	parts.brass.addLatheY(cx, yBase, cz, baseProf, 16, 0, 0, 0)

	// Glowing amber glass globe.
	glassProf := [][2]float64{
		{0, 0.052 * scale},
		{0.052 * scale, 0.052 * scale},
		{0.058 * scale, 0.115 * scale},
		{0.052 * scale, 0.180 * scale},
		{0, 0.180 * scale},
	}
	parts.lantern.addLatheY(cx, yBase, cz, glassProf, 16, 0, 0, 0)

	// Vented brass hood cap & chimney finial.
	capProf := [][2]float64{
		{0, 0.180 * scale},
		{0.078 * scale, 0.180 * scale},
		{0.072 * scale, 0.200 * scale},
		{0.044 * scale, 0.235 * scale},
		{0.028 * scale, 0.248 * scale},
		{0.028 * scale, 0.268 * scale},
		{0.036 * scale, 0.274 * scale},
		{0.018 * scale, 0.285 * scale},
		{0, 0.285 * scale},
	}
	parts.brass.addLatheY(cx, yBase, cz, capProf, 16, 0, 0, 0)

	// 4 vertical brass guard rods around the glass globe.
	guardR := 0.066 * scale
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		gx := cx + guardR*math.Cos(ang)
		gz := cz + guardR*math.Sin(ang)
		parts.brass.addCyl(
			[3]float64{gx, yBase + 0.048*scale, gz},
			[3]float64{gx, yBase + 0.186*scale, gz},
			0.005*scale, 0.005*scale, 8, false, false,
		)
	}

	// Top hanging ring.
	const ringPts = 14
	ring := make([][3]float64, ringPts+1)
	ringR := 0.028 * scale
	for i := 0; i <= ringPts; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(ringPts)
		ring[i] = [3]float64{
			cx + ringR*math.Cos(ang),
			yBase + 0.308*scale + ringR*math.Sin(ang),
			cz,
		}
	}
	parts.brass.addTube(ring, 0.0045*scale, 8, false)
}

// mbbrAddCoiledRope sweeps a multi-turn helical hemp rope coil resting at yBase.
func mbbrAddCoiledRope(parts *mbbrParts, cx, yBase, cz, outerR, ropeR float64, turns int) {
	if turns < 2 {
		turns = 2
	}
	ptsPerTurn := 18
	totalPts := turns * ptsPerTurn
	pts := make([][3]float64, 0, totalPts+6)

	// 2 stacked layers of spiral coils.
	for layer := 0; layer < 2; layer++ {
		layerY := yBase + ropeR + float64(layer)*ropeR*1.72
		rStart := outerR - float64(layer)*ropeR*0.6
		rEnd := outerR*0.46 + float64(layer)*ropeR*0.5
		layerTurns := turns
		if layer == 1 {
			layerTurns = turns - 1
			if layerTurns < 1 {
				layerTurns = 1
			}
		}
		count := layerTurns * ptsPerTurn
		for i := 0; i <= count; i++ {
			f := float64(i) / float64(count)
			ang := 2.0 * math.Pi * float64(layerTurns) * f
			r := rStart + (rEnd-rStart)*f
			pts = append(pts, [3]float64{
				cx + r*math.Cos(ang),
				layerY,
				cz + r*math.Sin(ang),
			})
		}
	}
	parts.rope.addTube(pts, ropeR, 8, true)
}

// mbbrAddWoodCrate creates a framed dockside wooden shipping crate with iron corner brackets.
func mbbrAddWoodCrate(parts *mbbrParts, cx, yBase, cz, sx, sy, sz, yaw float64) {
	cy := yBase + sy*0.5
	// Recessed plank core.
	parts.oak.addBoxRot(cx, cy, cz, sx*0.92, sy*0.92, sz*0.92, 0, yaw, 0)

	// Perimeter frame rails (12 edges) in dark timber.
	frameW := math.Min(sx, math.Min(sy, sz)) * 0.14
	hx, hy, hz := sx*0.5-frameW*0.5, sy*0.5-frameW*0.5, sz*0.5-frameW*0.5
	place := func(lx, ly, lz, bx, by, bz float64) {
		rp := mbbrRotPoint(lx, ly, lz, 0, yaw, 0)
		parts.timber.addBoxRot(cx+rp[0], cy+rp[1], cz+rp[2], bx, by, bz, 0, yaw, 0)
	}
	// 4 vertical corner posts.
	for _, sxSign := range []float64{-1, 1} {
		for _, szSign := range []float64{-1, 1} {
			place(sxSign*hx, 0, szSign*hz, frameW, sy, frameW)
		}
	}
	// Top and bottom horizontal rails along X and Z.
	for _, sySign := range []float64{-1, 1} {
		for _, szSign := range []float64{-1, 1} {
			place(0, sySign*hy, szSign*hz, sx, frameW, frameW)
		}
		for _, sxSign := range []float64{-1, 1} {
			place(sxSign*hx, sySign*hy, 0, frameW, frameW, sz)
		}
	}

	// Forged iron corner straps on the 8 corners.
	strap := frameW * 1.12
	for _, sxSign := range []float64{-1, 1} {
		for _, sySign := range []float64{-1, 1} {
			for _, szSign := range []float64{-1, 1} {
				rp := mbbrRotPoint(sxSign*(sx*0.5-strap*0.45), sySign*(sy*0.5-strap*0.45), szSign*(sz*0.5-strap*0.45), 0, yaw, 0)
				parts.iron.addBoxRot(cx+rp[0], cy+rp[1], cz+rp[2], strap, strap*0.45, strap, 0, yaw, 0)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style Builders
// -----------------------------------------------------------------------------

// mbbrBuildKeg builds a horizontal bilged oak tavern ale keg resting on a notched timber floor cradle,
// with brass tap spigot, bung plug, drip bucket, and perched pewter mug.
func mbbrBuildKeg(parts *mbbrParts, opts mbbrOptions, rng *mbbrRNG) {
	barrelL := 0.86
	rHead := 0.275
	rBilge := 0.335
	barrelCenterY := 0.56

	// Horizontal barrel along Z: rotate local +Y by +pi/2 around X so +Y -> +Z and -Z -> +Y.
	mbbrAddBarrel(parts, mbbrBarrelSpec{
		cx:         0,
		cy:         barrelCenterY,
		cz:         0,
		length:     barrelL,
		rHead:      rHead,
		rBilge:     rBilge,
		rx:         math.Pi * 0.5,
		hoops:      opts.Hoops,
		segs:       opts.Segments,
		spigotPosY: true,
		bungSide:   true,
	})

	// Heavy notched timber floor cradle (two saddle frames at z = +-0.24 connected by stretchers).
	saddleZ := []float64{-0.24, 0.24}
	saddleThick := 0.085
	baseBeamH := 0.14
	saddleHalfW := 0.35

	for _, sz := range saddleZ {
		// Bottom sill beam resting on y = 0.
		parts.timber.addBox(0, baseBeamH*0.5, sz, saddleHalfW*2.0, baseBeamH, saddleThick)

		// Flared floor feet pads at left and right ends.
		for _, side := range []float64{-1, 1} {
			parts.timber.addBox(side*(saddleHalfW-0.05), 0.025, sz, 0.12, 0.05, saddleThick*1.35)
		}

		// Left and right notched cradle horns cupping the curved barrel underside.
		// Outer upright cheeks + angled inner cradle blocks.
		for _, side := range []float64{-1, 1} {
			parts.timber.addBox(side*0.29, baseBeamH+0.135, sz, 0.11, 0.27, saddleThick)
			// Angled cradle wedge hugging the bilge curve.
			parts.timber.addBoxRot(side*0.21, baseBeamH+0.09, sz, 0.14, 0.12, saddleThick*0.96, 0, 0, -side*0.48)
		}
		// Center under-bilge support block.
		parts.timber.addBox(0, baseBeamH+0.045, sz, 0.26, 0.09, saddleThick*0.96)
	}

	// Longitudinal stretcher rails joining the two cradle saddles.
	stretcherSpan := 0.58
	for _, side := range []float64{-1, 1} {
		parts.timber.addBox(side*0.27, 0.085, 0, 0.065, 0.075, stretcherSpan)
		// Forged iron tie-bolt heads on outer faces of the cradle.
		for _, sz := range saddleZ {
			parts.iron.addBox(side*0.352, 0.19, sz, 0.018, 0.032, 0.032)
		}
	}

	if opts.Props {
		// Wooden drip bucket sitting on the floor directly beneath the brass tap spigot.
		bucketX := rng.rangeF(-0.02, 0.02)
		mbbrAddDripBucket(parts, bucketX, 0, 0.54, 1.0)

		// Perched pewter tavern mug resting on top of the barrel bilge slightly aft of the bung.
		mugX := rng.rangeF(-0.03, 0.03)
		mugZ := -0.18 + rng.rangeF(-0.02, 0.02)
		mugT := mugZ / barrelL
		mugY := barrelCenterY + mbbrBilgeRadius(rHead, rBilge, mugT) - 0.004
		mugYaw := rng.rangeF(-0.5, 0.5)
		mbbrAddPewterMug(parts, mugX, mugY, mugZ, mugYaw, 1.0)
	}
}

// mbbrBuildRack builds a tiered medieval wine/ale cellar wooden timber stillage rack
// holding 3 stacked horizontal iron-banded casks with end spigots and chock wedges.
func mbbrBuildRack(parts *mbbrParts, opts mbbrOptions, rng *mbbrRNG) {
	postW := 0.095
	rackHalfX := 0.96
	rackHalfZ := 0.34
	rackH := 1.46
	lowerRailY := 0.24
	upperRailY := 1.04

	// 6 vertical timber posts (left, center, right x front, back).
	postXs := []float64{-rackHalfX, 0, rackHalfX}
	postZs := []float64{-rackHalfZ, rackHalfZ}
	for _, px := range postXs {
		for _, pz := range postZs {
			parts.timber.addBox(px, rackH*0.5, pz, postW, rackH, postW)
			// Base plinth foot block.
			parts.timber.addBox(px, 0.025, pz, postW*1.32, 0.05, postW*1.32)
		}
	}

	// Horizontal longitudinal stillage runner beams (front and back, lower and upper tiers).
	beamLen := rackHalfX*2.0 + postW*1.2
	for _, ry := range []float64{lowerRailY, upperRailY} {
		for _, pz := range postZs {
			parts.timber.addBox(0, ry, pz, beamLen, 0.10, 0.09)
		}
		// Transverse tie beams at left, center, and right bays.
		for _, px := range postXs {
			parts.timber.addBox(px, ry-0.02, 0, 0.08, 0.08, rackHalfZ*2.0+0.06)
		}
	}

	// Top tie cap beams on left and right sides + rear diagonal braces.
	for _, px := range []float64{-rackHalfX, rackHalfX} {
		parts.timber.addBox(px, rackH-0.04, 0, 0.085, 0.08, rackHalfZ*2.0+0.08)
		// Side X-brace timber.
		parts.timber.addBoxRot(px, (lowerRailY+upperRailY)*0.5, 0, 0.045, 0.06, 0.88, 0.68, 0, 0)
		parts.timber.addBoxRot(px, (lowerRailY+upperRailY)*0.5, 0, 0.045, 0.06, 0.88, -0.68, 0, 0)
	}
	// Back diagonal braces in both bays.
	for _, bayX := range []float64{-rackHalfX * 0.5, rackHalfX * 0.5} {
		parts.timber.addBoxRot(bayX, (lowerRailY+upperRailY)*0.5, -rackHalfZ, 1.05, 0.06, 0.045, 0, 0, 0.62)
	}

	// Forged iron reinforcement straps & bolts at post-rail intersections.
	for _, px := range postXs {
		for _, pz := range postZs {
			for _, ry := range []float64{lowerRailY, upperRailY} {
				parts.iron.addBox(px, ry, pz+math.Copysign(0.052, pz), postW*1.12, 0.042, 0.016)
			}
		}
	}

	// 2 lower-tier horizontal casks (left and right bays).
	caskL := 0.84
	rHead := 0.255
	rBilge := 0.315
	lowerCaskY := lowerRailY + 0.05 + rBilge*0.92
	lowerXs := []float64{-0.48, 0.48}
	for _, cx := range lowerXs {
		mbbrAddBarrel(parts, mbbrBarrelSpec{
			cx:         cx,
			cy:         lowerCaskY,
			cz:         0,
			length:     caskL,
			rHead:      rHead,
			rBilge:     rBilge,
			rx:         math.Pi * 0.5,
			hoops:      opts.Hoops,
			segs:       opts.Segments,
			spigotPosY: true,
			bungSide:   true,
		})
	}

	// 1 upper-tier reserve cask centered on top rails.
	topL := 0.78
	topRHead := 0.23
	topRBilge := 0.285
	upperCaskY := upperRailY + 0.05 + topRBilge*0.92
	mbbrAddBarrel(parts, mbbrBarrelSpec{
		cx:         0,
		cy:         upperCaskY,
		cz:         0,
		length:     topL,
		rHead:      topRHead,
		rBilge:     topRBilge,
		rx:         math.Pi * 0.5,
		hoops:      opts.Hoops,
		segs:       opts.Segments,
		spigotPosY: true,
		bungSide:   true,
	})

	if opts.Props {
		// Wooden chock wedges flanking every cask on both front and back stillage rails.
		for _, cx := range lowerXs {
			for _, pz := range postZs {
				parts.timber.addWedgeX(cx-0.25, lowerRailY+0.095, pz, 0.11, 0.09, 0.085, true)
				parts.timber.addWedgeX(cx+0.25, lowerRailY+0.095, pz, 0.11, 0.09, 0.085, false)
			}
		}
		for _, pz := range postZs {
			parts.timber.addWedgeX(-0.23, upperRailY+0.095, pz, 0.10, 0.085, 0.085, true)
			parts.timber.addWedgeX(0.23, upperRailY+0.095, pz, 0.10, 0.085, 0.085, false)
		}

		// Small plank shelf on the right upper bay holding a green glass bottle and pewter mug.
		parts.oak.addBox(0.60, upperRailY+0.065, 0, 0.44, 0.03, rackHalfZ*2.0)
		mbbrAddRumBottle(parts, 0.55+rng.rangeF(-0.02, 0.02), upperRailY+0.08, -0.06, 1.0)
		mbbrAddPewterMug(parts, 0.71, upperRailY+0.08, 0.08, rng.rangeF(-0.6, 0.6), 1.0)

		// Drip bucket under the left lower cask spigot.
		mbbrAddDripBucket(parts, -0.48+rng.rangeF(-0.02, 0.02), 0, 0.53, 0.92)
	}
}

// mbbrBuildCluster builds a dockside/tavern corner prop cluster of upright and tilted oak rum barrels
// with coiled hemp rope, wooden crate, corked green glass bottle, and brass lantern on top.
func mbbrBuildCluster(parts *mbbrParts, opts mbbrOptions, rng *mbbrRNG) {
	// Primary upright rum barrel (back-left).
	b1L := 0.86
	b1RHead := 0.265
	b1RBilge := 0.325
	b1X, b1Z := -0.30, -0.22
	mbbrAddBarrel(parts, mbbrBarrelSpec{
		cx:       b1X,
		cy:       b1L * 0.5,
		cz:       b1Z,
		length:   b1L,
		rHead:    b1RHead,
		rBilge:   b1RBilge,
		ry:       rng.rangeF(-0.4, 0.4),
		hoops:    opts.Hoops,
		segs:     opts.Segments,
		bungSide: true,
	})

	// Secondary slightly shorter upright rum barrel (back-right).
	b2L := 0.78
	b2RHead := 0.245
	b2RBilge := 0.295
	b2X, b2Z := 0.34, -0.24
	mbbrAddBarrel(parts, mbbrBarrelSpec{
		cx:       b2X,
		cy:       b2L * 0.5,
		cz:       b2Z,
		length:   b2L,
		rHead:    b2RHead,
		rBilge:   b2RBilge,
		ry:       0.8 + rng.rangeF(-0.3, 0.3),
		hoops:    opts.Hoops,
		segs:     opts.Segments,
		bungSide: true,
	})

	// Third barrel lying horizontally / angled in the front-right foreground.
	b3L := 0.76
	b3RHead := 0.235
	b3RBilge := 0.285
	b3Yaw := -0.42 + rng.rangeF(-0.08, 0.08)
	mbbrAddBarrel(parts, mbbrBarrelSpec{
		cx:       0.28,
		cy:       b3RBilge,
		cz:       0.34,
		length:   b3L,
		rHead:    b3RHead,
		rBilge:   b3RBilge,
		rx:       math.Pi * 0.5,
		ry:       b3Yaw,
		hoops:    opts.Hoops,
		segs:     opts.Segments,
		bungSide: true,
	})

	if opts.Props {
		// Wooden shipping crate nestled at front-left beside the primary barrel.
		crateW, crateH, crateD := 0.52, 0.44, 0.46
		crateX, crateZ := -0.42, 0.36
		crateYaw := 0.22 + rng.rangeF(-0.08, 0.08)
		mbbrAddWoodCrate(parts, crateX, 0, crateZ, crateW, crateH, crateD, crateYaw)

		// Corked green glass rum bottle and pewter mug perched on the primary upright barrel's recessed head.
		b1TopY := b1L - b1L*0.055
		mbbrAddRumBottle(parts, b1X-0.06, b1TopY, b1Z-0.04, 1.05)
		mbbrAddPewterMug(parts, b1X+0.09, b1TopY, b1Z+0.06, rng.rangeF(-0.8, 0.8), 1.0)

		// Multi-turn coiled hemp rope resting on top of the secondary upright barrel.
		b2TopY := b2L - b2L*0.055
		mbbrAddCoiledRope(parts, b2X, b2TopY, b2Z, 0.165, 0.022, 3)

		// Burnished brass ship lantern sitting on top of the wooden crate.
		mbbrAddBrassLantern(parts, crateX+rng.rangeF(-0.02, 0.02), crateH, crateZ+rng.rangeF(-0.02, 0.02), 1.0)
	}
}

// -----------------------------------------------------------------------------
// Normalization, Scaling & Scene Packaging
// -----------------------------------------------------------------------------

func mbbrBuild(opts mbbrOptions) (*scenemodel.Built, mbbrReport, error) {
	if !mbbrValidStyle(opts.Style) {
		return nil, mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: unsupported style %q", opts.Style)
	}
	if opts.Hoops < mbbrMinHoops || opts.Hoops > mbbrMaxHoops {
		return nil, mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: invalid hoops %d", opts.Hoops)
	}
	if opts.Segments < mbbrMinSegments || opts.Segments > mbbrMaxSegments {
		return nil, mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: invalid segments %d", opts.Segments)
	}

	rng := mbbrNewRNG(opts.Seed)
	p := mbbrNewParts()

	switch opts.Style {
	case "keg":
		mbbrBuildKeg(p, opts, rng)
	case "rack":
		mbbrBuildRack(p, opts, rng)
	case "cluster":
		mbbrBuildCluster(p, opts, rng)
	}

	specs := mbbrPaletteSpecs()
	meshes := [8]*mbbrMesh{p.oak, p.timber, p.iron, p.brass, p.pewter, p.rope, p.glass, p.lantern}

	// Compute raw bounds for centering X/Z, grounding Y=0, and applying optional dimension overrides.
	rawMin, rawMax := mbbrComputeBounds(meshes[:])
	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	for _, sub := range meshes {
		for i := range sub.positions {
			v := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := sub.normals[i]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-9 {
					sub.normals[i] = math3d.Vec3{
						X: float32(nx / nLen),
						Y: float32(ny / nLen),
						Z: float32(nz / nLen),
					}
				}
			}
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for i, sub := range meshes {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := specs[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: spec.name,
			BaseColor: math3d.Vec4{
				X: spec.color[0],
				Y: spec.color[1],
				Z: spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: spec.emissive[0],
				Y: spec.emissive[1],
				Z: spec.emissive[2],
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("beerbarrel")
	if err := root.AddChild(node); err != nil {
		return nil, mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"beerbarrel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "beerbarrel",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
	}
	bMin, bMax := mbbrComputeBounds(meshes[:])
	bMin = mbbrCleanVec3(bMin)
	bMax = mbbrCleanVec3(bMax)

	rep := mbbrReport{
		Style:     opts.Style,
		Width:     mbbrRound5(bMax[0] - bMin[0]),
		Depth:     mbbrRound5(bMax[2] - bMin[2]),
		Height:    mbbrRound5(bMax[1] - bMin[1]),
		Hoops:     opts.Hoops,
		Props:     opts.Props,
		Segments:  opts.Segments,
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

func mbbrComputeBounds(meshes []*mbbrMesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sub := range meshes {
		for _, v := range sub.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mbbrRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mbbrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbbrRound5(v[0]), mbbrRound5(v[1]), mbbrRound5(v[2])}
}

func mbbrWriteGLB(outPath string, opts mbbrOptions) (mbbrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbbrReport{}, errors.New("gen mesh beerbarrel: output path is required")
	}

	built, rep, err := mbbrBuild(opts)
	if err != nil {
		return mbbrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: mkdir: %w", err)
	}
	if err := mbbrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbbrReport{}, fmt.Errorf("gen mesh beerbarrel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbbrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbeerbarrel-*.tmp")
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
