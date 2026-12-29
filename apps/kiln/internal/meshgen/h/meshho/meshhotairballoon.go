package meshho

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhablStyleClassic     = "classic"
	mhablStyleMontgolfier = "montgolfier"
	mhablStyleSteampunk   = "steampunk"

	mhablDefaultStyle  = mhablStyleClassic
	mhablDefaultWidth  = 10.0
	mhablDefaultDepth  = 10.0
	mhablDefaultHeight = 15.0
	mhablDefaultGores  = 16
	mhablDefaultSeed   = int64(1)

	mhablMinGores = 8
	mhablMaxGores = 24
	mhablEps      = 1e-12
)

var MeshhotairballoonCommand = &clikit.Command{
	Name:    "meshhotairballoon",
	Summary: "Generate procedural vintage striped, Montgolfier ornamental, and steampunk explorer hot-air balloon GLBs",
	Define:  mhablDefine,
}

type mhablOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Gores  int
	Lit    bool
	Seed   int64
}

type mhablReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Gores     int        `json:"gores"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhablResult struct {
	clikit.Result
	mhablReport
}

func mhablDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		gores   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhablDefaultStyle, "balloon `style`: classic, montgolfier, or steampunk")
	fs.Float64Var(&width, "width", mhablDefaultWidth, "overall envelope `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mhablDefaultDepth, "overall envelope `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mhablDefaultHeight, "overall balloon `height` from gondola skids to crown in meters (> 0)")
	fs.IntVar(&gores, "gores", mhablDefaultGores, "vertical envelope `gores` count (8..24)")
	fs.BoolVar(&lit, "lit", true, "include glowing propane burner flame jet and warm throat illumination")
	fs.Int64Var(&seed, "seed", mhablDefaultSeed, "deterministic PRNG `seed` for sandbag sway and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hotairballoon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hotairballoon needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhablValidStyle(style) {
			return clikit.Usagef("-style must be classic, montgolfier, or steampunk, got %q", style)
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
		if gores < mhablMinGores || gores > mhablMaxGores {
			return clikit.Usagef("-gores must be in [%d, %d], got %d", mhablMinGores, mhablMaxGores, gores)
		}

		opts := mhablOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Gores:  gores,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhablWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhablResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhotairballoon"},
			mhablReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, gores=%d, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Gores, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhablValidStyle(s string) bool {
	switch s {
	case mhablStyleClassic, mhablStyleMontgolfier, mhablStyleSteampunk:
		return true
	default:
		return false
	}
}

// --- Math and Geometry Buffer ---

type mhablVec3 struct {
	x, y, z float64
}

func (v mhablVec3) add(o mhablVec3) mhablVec3 { return mhablVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mhablVec3) sub(o mhablVec3) mhablVec3 { return mhablVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mhablVec3) mul(s float64) mhablVec3   { return mhablVec3{v.x * s, v.y * s, v.z * s} }
func (v mhablVec3) dot(o mhablVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mhablVec3) cross(o mhablVec3) mhablVec3 {
	return mhablVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mhablVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mhablVec3) norm() mhablVec3 {
	l := v.len()
	if l < mhablEps {
		return mhablVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v mhablVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mhablMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mhablMeshBuf) addVert(p, n mhablVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	nn := n.norm()
	b.positions = append(b.positions, p.to32())
	b.normals = append(b.normals, nn.to32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mhablMeshBuf) addTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mhablMeshBuf) addQuad(p0, p1, p2, p3, n mhablVec3) {
	nn := n.norm()
	v0 := b.addVert(p0, nn, 0, 0)
	v1 := b.addVert(p1, nn, 1, 0)
	v2 := b.addVert(p2, nn, 1, 1)
	v3 := b.addVert(p3, nn, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *mhablMeshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.addQuad(mhablVec3{x0, y0, z1}, mhablVec3{x1, y0, z1}, mhablVec3{x1, y1, z1}, mhablVec3{x0, y1, z1}, mhablVec3{0, 0, 1})
	// -Z back
	b.addQuad(mhablVec3{x1, y0, z0}, mhablVec3{x0, y0, z0}, mhablVec3{x0, y1, z0}, mhablVec3{x1, y1, z0}, mhablVec3{0, 0, -1})
	// +X right
	b.addQuad(mhablVec3{x1, y0, z1}, mhablVec3{x1, y0, z0}, mhablVec3{x1, y1, z0}, mhablVec3{x1, y1, z1}, mhablVec3{1, 0, 0})
	// -X left
	b.addQuad(mhablVec3{x0, y0, z0}, mhablVec3{x0, y0, z1}, mhablVec3{x0, y1, z1}, mhablVec3{x0, y1, z0}, mhablVec3{-1, 0, 0})
	// +Y top
	b.addQuad(mhablVec3{x0, y1, z1}, mhablVec3{x1, y1, z1}, mhablVec3{x1, y1, z0}, mhablVec3{x0, y1, z0}, mhablVec3{0, 1, 0})
	// -Y bottom
	b.addQuad(mhablVec3{x0, y0, z0}, mhablVec3{x1, y0, z0}, mhablVec3{x1, y0, z1}, mhablVec3{x0, y0, z1}, mhablVec3{0, -1, 0})
}

func (b *mhablMeshBuf) addFrustum(cx, y0, cz, r0, r1, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= mhablEps {
		return
	}
	y1 := y0 + h
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhablVec3{ca, slope, sa}.norm()
		ring0[i] = b.addVert(mhablVec3{cx + ca*r0, y0, cz + sa*r0}, n, u, 0)
		ring1[i] = b.addVert(mhablVec3{cx + ca*r1, y1, cz + sa*r1}, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring1[i], ring1[i+1])
		b.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}

	if capBot && r0 > mhablEps {
		cIdx := b.addVert(mhablVec3{cx, y0, cz}, mhablVec3{0, -1, 0}, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVert(mhablVec3{cx + ca*r0, y0, cz + sa*r0}, mhablVec3{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
	if capTop && r1 > mhablEps {
		cIdx := b.addVert(mhablVec3{cx, y1, cz}, mhablVec3{0, 1, 0}, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVert(mhablVec3{cx + ca*r1, y1, cz + sa*r1}, mhablVec3{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
}

func (b *mhablMeshBuf) addTube(p0, p1 mhablVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < mhablEps || segs < 3 {
		return
	}
	dir := axis.mul(1.0 / length)
	up := mhablVec3{0, 1, 0}
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mhablVec3{1, 0, 0}
	}
	uAxis := dir.cross(up).norm()
	vAxis := dir.cross(uAxis).norm()

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		ring0[i] = b.addVert(p0.add(radial.mul(r0)), radial, u, 0)
		ring1[i] = b.addVert(p1.add(radial.mul(r1)), radial, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capEnds {
		if r0 > mhablEps {
			n0 := dir.mul(-1)
			c0 := b.addVert(p0, n0, 0.5, 0.5)
			cr0 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := uAxis.mul(ca).add(vAxis.mul(sa))
				cr0[i] = b.addVert(p0.add(radial.mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				b.addTri(c0, cr0[i+1], cr0[i])
			}
		}
		if r1 > mhablEps {
			c1 := b.addVert(p1, dir, 0.5, 0.5)
			cr1 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := uAxis.mul(ca).add(vAxis.mul(sa))
				cr1[i] = b.addVert(p1.add(radial.mul(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				b.addTri(c1, cr1[i], cr1[i+1])
			}
		}
	}
}

func (b *mhablMeshBuf) addEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, mhablEps)
			ny := cp / math.Max(ry, mhablEps)
			nz := sp * st / math.Max(rz, mhablEps)
			row[s] = b.addVert(mhablVec3{px, py, pz}, mhablVec3{nx, ny, nz}, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i00 := grid[r][s]
			i10 := grid[r+1][s]
			i11 := grid[r+1][s+1]
			i01 := grid[r][s+1]
			if r > 0 {
				b.addTri(i00, i01, i10)
			}
			if r < rings-1 {
				b.addTri(i10, i01, i11)
			}
		}
	}
}

func (b *mhablMeshBuf) addEllipticalTorus(cx, cy, cz, majorX, majorZ, minor float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		center := mhablVec3{cx + majorX*ct, cy, cz + majorZ*st}
		// Outward horizontal normal to ellipse
		radDir := mhablVec3{ct / math.Max(majorX, mhablEps), 0, st / math.Max(majorZ, mhablEps)}.norm()
		upDir := mhablVec3{0, 1, 0}

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radDir.mul(cp).add(upDir.mul(sp)).norm()
			p := center.add(n.mul(minor))
			row[j] = b.addVert(p, n, u*4.0, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := grid[i][j]
			i10 := grid[i+1][j]
			i11 := grid[i+1][j+1]
			i01 := grid[i][j+1]
			b.addTri(i00, i01, i11)
			b.addTri(i00, i11, i10)
		}
	}
}

func (b *mhablMeshBuf) shiftY(dy float64) {
	if math.Abs(dy) < mhablEps {
		return
	}
	for i := range b.positions {
		b.positions[i].Y += float32(dy)
	}
}

func (b *mhablMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

func mhablSRGBToLinear(rgb [3]float64, alpha float64) math3d.Vec4 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{
		X: conv(rgb[0]),
		Y: conv(rgb[1]),
		Z: conv(rgb[2]),
		W: float32(alpha),
	}
}

func mhablCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

// --- Material Buffers ---

type mhablBuffers struct {
	envPrimary   mhablMeshBuf
	envSecondary mhablMeshBuf
	envAccent    mhablMeshBuf
	wicker       mhablMeshBuf
	leather      mhablMeshBuf
	rigging      mhablMeshBuf
	steel        mhablMeshBuf
	sandbag      mhablMeshBuf
	brass        mhablMeshBuf
	flame        mhablMeshBuf
}

func (bs *mhablBuffers) all() []*mhablMeshBuf {
	return []*mhablMeshBuf{
		&bs.envPrimary,
		&bs.envSecondary,
		&bs.envAccent,
		&bs.wicker,
		&bs.leather,
		&bs.rigging,
		&bs.steel,
		&bs.sandbag,
		&bs.brass,
		&bs.flame,
	}
}

// --- Envelope Profile ---

// mhablEnvelopeProfile returns normalized radial scale in (0..1] for t in [0, 1]
// from throat (t=0) to crown apex (t=1).
func mhablEnvelopeProfile(style string, t float64) float64 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	eqT := 0.62
	throatR := 0.175
	lowerExp := 1.45
	upperExp := 0.72

	switch style {
	case mhablStyleMontgolfier:
		// Fuller 18th-century pear silhouette with broader waist and regal dome.
		eqT = 0.60
		throatR = 0.21
		lowerExp = 1.25
		upperExp = 0.68
	case mhablStyleSteampunk:
		// Slightly taller armored aerostat with crisp lower taper.
		eqT = 0.64
		throatR = 0.165
		lowerExp = 1.55
		upperExp = 0.76
	}

	if t <= eqT {
		u := t / eqT
		return throatR + (1.0-throatR)*math.Pow(math.Sin(u*math.Pi*0.5), lowerExp)
	}
	v := (t - eqT) / (1.0 - eqT)
	c := math.Cos(v * math.Pi * 0.5)
	if c <= 0 {
		return 0
	}
	return math.Pow(c, upperExp)
}

func mhablEnvelopePoint(style string, rx, rz, yThroat, envH, t, theta, bulgeScale float64) mhablVec3 {
	rNorm := mhablEnvelopeProfile(style, t) * bulgeScale
	y := yThroat + t*envH
	return mhablVec3{
		x: rx * rNorm * math.Cos(theta),
		y: y,
		z: rz * rNorm * math.Sin(theta),
	}
}

// --- Component Builders ---

func mhablBuildEnvelope(bs *mhablBuffers, opts mhablOptions, rx, rz, yThroat, envH float64) {
	gores := opts.Gores
	subU := 4 // angular subdivisions per gore for smooth pillowed scallop
	rings := 24
	tMax := 0.985
	dTheta := 2.0 * math.Pi / float64(gores)

	for g := 0; g < gores; g++ {
		theta0 := float64(g) * dTheta
		// Select material per gore and vertical band for rich multi-colored patterns.
		for band := 0; band < 3; band++ {
			rStart := (band * rings) / 3
			rEnd := ((band + 1) * rings) / 3
			target := mhablSelectGoreBuffer(bs, opts.Style, g, band)

			grid := make([][]mhablVec3, rEnd-rStart+1)
			for r := rStart; r <= rEnd; r++ {
				t := (float64(r) / float64(rings)) * tMax
				// Pneumatic gore pillowing tapers smoothly to zero at throat and crown.
				pillowAmp := 0.045 * math.Sin(math.Pi*t)
				row := make([]mhablVec3, subU+1)
				for s := 0; s <= subU; s++ {
					u := float64(s) / float64(subU)
					theta := theta0 + u*dTheta
					bulge := 1.0 + pillowAmp*math.Sin(math.Pi*u)
					row[s] = mhablEnvelopePoint(opts.Style, rx, rz, yThroat, envH, t, theta, bulge)
				}
				grid[r-rStart] = row
			}

			// Emit vertices with finite-difference smooth normals.
			nRows := len(grid)
			vIdx := make([][]uint32, nRows)
			for ri := 0; ri < nRows; ri++ {
				vIdx[ri] = make([]uint32, subU+1)
				t := (float64(rStart+ri) / float64(rings)) * tMax
				for s := 0; s <= subU; s++ {
					p := grid[ri][s]
					// Tangent along +theta
					var dpTheta mhablVec3
					if s == 0 {
						dpTheta = grid[ri][1].sub(grid[ri][0])
					} else if s == subU {
						dpTheta = grid[ri][subU].sub(grid[ri][subU-1])
					} else {
						dpTheta = grid[ri][s+1].sub(grid[ri][s-1])
					}
					// Tangent along +t (upward)
					var dpT mhablVec3
					if ri == 0 {
						dpT = grid[1][s].sub(grid[0][s])
					} else if ri == nRows-1 {
						dpT = grid[nRows-1][s].sub(grid[nRows-2][s])
					} else {
						dpT = grid[ri+1][s].sub(grid[ri-1][s])
					}
					// Outward normal: dpT x dpTheta points outward when theta increases CCW in XZ.
					// Verify: at theta=0, p=(+R,y,0), dpTheta=(0,0,+), dpT=(dr,+,0), dpT x dpTheta = (+, -dr, 0).
					n := dpT.cross(dpTheta)
					if n.len() < mhablEps {
						n = mhablVec3{p.x, 0, p.z}
					}
					uCoord := float64(s) / float64(subU)
					vIdx[ri][s] = target.addVert(p, n, uCoord, t)
				}
			}

			for ri := 0; ri < nRows-1; ri++ {
				for s := 0; s < subU; s++ {
					i00 := vIdx[ri][s]
					i10 := vIdx[ri+1][s]
					i11 := vIdx[ri+1][s+1]
					i01 := vIdx[ri][s+1]
					target.addTri(i00, i10, i11)
					target.addTri(i00, i11, i01)
				}
			}
		}

		// Vertical load-tape seam rib along each gore boundary.
		seamBuf := &bs.rigging
		seamRadius := math.Min(rx, rz) * 0.0085
		if opts.Style == mhablStyleMontgolfier {
			seamBuf = &bs.brass
			seamRadius = math.Min(rx, rz) * 0.011
		} else if opts.Style == mhablStyleSteampunk {
			seamBuf = &bs.brass
			seamRadius = math.Min(rx, rz) * 0.013
		}
		seamSteps := 14
		for k := 0; k < seamSteps; k++ {
			t0 := (float64(k) / float64(seamSteps)) * tMax
			t1 := (float64(k+1) / float64(seamSteps)) * tMax
			p0 := mhablEnvelopePoint(opts.Style, rx, rz, yThroat, envH, t0, theta0, 1.003)
			p1 := mhablEnvelopePoint(opts.Style, rx, rz, yThroat, envH, t1, theta0, 1.003)
			seamBuf.addTube(p0, p1, seamRadius, seamRadius, 5, false)
		}
	}

	// Crown parachute valve cap closing the top opening at t = tMax..1.0.
	rCrown := mhablEnvelopeProfile(opts.Style, tMax)
	yCrown := yThroat + tMax*envH
	crownCapH := (1.0 - tMax) * envH
	crownBuf := &bs.envAccent
	if opts.Style != mhablStyleClassic {
		crownBuf = &bs.brass
	}
	crownBuf.addEllipsoid(0, yCrown, 0, rx*rCrown*1.04, crownCapH*1.15, rz*rCrown*1.04, 6, gores)
	bs.brass.addEllipticalTorus(0, yCrown, 0, rx*rCrown*1.03, rz*rCrown*1.03, math.Min(rx, rz)*0.016, gores, 6)

	// Throat nomex collar ring at yThroat.
	rThroat := mhablEnvelopeProfile(opts.Style, 0)
	throatRx, throatRz := rx*rThroat, rz*rThroat
	bs.leather.addEllipticalTorus(0, yThroat, 0, throatRx*1.01, throatRz*1.01, math.Min(rx, rz)*0.022, gores*2, 8)
	// Lower wind-scoop apron collar below throat.
	scoopH := envH * 0.045
	bs.envAccent.addFrustum(0, yThroat-scoopH, 0, math.Min(throatRx, throatRz)*0.94, math.Min(throatRx, throatRz)*1.0, scoopH, gores*2, false, false)

	// Warm illuminated inner throat glow ring when lit.
	if opts.Lit {
		bs.flame.addEllipticalTorus(0, yThroat+envH*0.025, 0, throatRx*0.82, throatRz*0.82, math.Min(rx, rz)*0.025, gores, 6)
	}
}

func mhablSelectGoreBuffer(bs *mhablBuffers, style string, gore, band int) *mhablMeshBuf {
	switch style {
	case mhablStyleMontgolfier:
		// Royal French alternating azure & cream gores with rich accent equatorial belt.
		if band == 1 && gore%2 == 0 {
			return &bs.envAccent
		}
		if gore%2 == 0 {
			return &bs.envPrimary
		}
		return &bs.envSecondary
	case mhablStyleSteampunk:
		// Oxblood & aged parchment alternating panels with weathered bronze/olive mid-band.
		if band == 1 {
			if gore%2 == 0 {
				return &bs.envAccent
			}
			return &bs.envPrimary
		}
		if gore%2 == 0 {
			return &bs.envPrimary
		}
		return &bs.envSecondary
	default:
		// Classic festival: vibrant 3-color alternating spiral/chevron gores.
		idx := (gore + band) % 3
		switch idx {
		case 0:
			return &bs.envPrimary
		case 1:
			return &bs.envSecondary
		default:
			return &bs.envAccent
		}
	}
}

func mhablBuildStyleEnvelopeDetails(bs *mhablBuffers, opts mhablOptions, rx, rz, yThroat, envH float64) {
	minR := math.Min(rx, rz)
	switch opts.Style {
	case mhablStyleMontgolfier:
		// Gilded equatorial garland band (double torus molding + medallion bosses + draped swags).
		tEq := 0.60
		rEq := mhablEnvelopeProfile(opts.Style, tEq)
		yEq := yThroat + tEq*envH
		bandGap := envH * 0.042
		bs.brass.addEllipticalTorus(0, yEq+bandGap, 0, rx*rEq*1.025, rz*rEq*1.025, minR*0.020, opts.Gores*2, 8)
		bs.brass.addEllipticalTorus(0, yEq-bandGap, 0, rx*rEq*1.025, rz*rEq*1.025, minR*0.020, opts.Gores*2, 8)

		dTheta := 2.0 * math.Pi / float64(opts.Gores)
		for g := 0; g < opts.Gores; g++ {
			ang := (float64(g) + 0.5) * dTheta
			// Medallion rosette boss on each gore center.
			bx := rx * rEq * 1.045 * math.Cos(ang)
			bz := rz * rEq * 1.045 * math.Sin(ang)
			bs.brass.addEllipsoid(bx, yEq, bz, minR*0.048, minR*0.048, minR*0.048, 6, 8)

			// Draped swag chain curving between adjacent gore seams.
			a0 := float64(g) * dTheta
			a1 := float64(g+1) * dTheta
			swagSegs := 4
			for s := 0; s < swagSegs; s++ {
				u0 := float64(s) / float64(swagSegs)
				u1 := float64(s+1) / float64(swagSegs)
				th0 := a0 + u0*(a1-a0)
				th1 := a0 + u1*(a1-a0)
				sag0 := bandGap * 0.85 * math.Sin(math.Pi*u0)
				sag1 := bandGap * 0.85 * math.Sin(math.Pi*u1)
				p0 := mhablVec3{rx * rEq * 1.04 * math.Cos(th0), yEq + bandGap - sag0, rz * rEq * 1.04 * math.Sin(th0)}
				p1 := mhablVec3{rx * rEq * 1.04 * math.Cos(th1), yEq + bandGap - sag1, rz * rEq * 1.04 * math.Sin(th1)}
				bs.brass.addTube(p0, p1, minR*0.011, minR*0.011, 5, false)
			}
		}

		// Scalloped lower skirt valance hanging below throat with gilded tassels.
		rThroat := mhablEnvelopeProfile(opts.Style, 0.0)
		valanceDrop := envH * 0.095
		for g := 0; g < opts.Gores; g++ {
			a0 := float64(g) * dTheta
			aMid := (float64(g) + 0.5) * dTheta
			a1 := float64(g+1) * dTheta
			top0 := mhablVec3{rx * rThroat * 1.03 * math.Cos(a0), yThroat, rz * rThroat * 1.03 * math.Sin(a0)}
			top1 := mhablVec3{rx * rThroat * 1.03 * math.Cos(a1), yThroat, rz * rThroat * 1.03 * math.Sin(a1)}
			bot0 := mhablVec3{rx * rThroat * 1.10 * math.Cos(a0), yThroat - valanceDrop*0.55, rz * rThroat * 1.10 * math.Sin(a0)}
			botMid := mhablVec3{rx * rThroat * 1.14 * math.Cos(aMid), yThroat - valanceDrop, rz * rThroat * 1.14 * math.Sin(aMid)}
			bot1 := mhablVec3{rx * rThroat * 1.10 * math.Cos(a1), yThroat - valanceDrop*0.55, rz * rThroat * 1.10 * math.Sin(a1)}

			n := mhablVec3{math.Cos(aMid), -0.15, math.Sin(aMid)}.norm()
			bs.envPrimary.addQuad(bot0, botMid, top1, top0, n)
			bs.envPrimary.addTri(bs.envPrimary.addVert(botMid, n, 0, 0), bs.envPrimary.addVert(bot1, n, 1, 0), bs.envPrimary.addVert(top1, n, 1, 1))
			// Gilded fringe tassel at scalloped tip.
			bs.brass.addEllipsoid(botMid.x, botMid.y-minR*0.032, botMid.z, minR*0.022, minR*0.038, minR*0.022, 5, 6)
		}

		// Circumferential hemp rope net hugging the upper two-thirds of the envelope.
		netBands := []float64{0.34, 0.48, 0.72, 0.85}
		for _, tb := range netBands {
			rb := mhablEnvelopeProfile(opts.Style, tb)
			yb := yThroat + tb*envH
			bs.rigging.addEllipticalTorus(0, yb, 0, rx*rb*1.02, rz*rb*1.02, minR*0.0085, opts.Gores*2, 5)
		}

		// Ornate gilded crown finial spire.
		yTop := yThroat + envH
		bs.brass.addFrustum(0, yTop-envH*0.015, 0, minR*0.06, minR*0.01, envH*0.08, 10, true, true)
		bs.brass.addEllipsoid(0, yTop+envH*0.065, 0, minR*0.035, minR*0.035, minR*0.035, 6, 8)

	case mhablStyleSteampunk:
		// Heavy riveted copper equatorial hoop ring with protruding rivet studs and 4 stabilizer brackets.
		tEq := 0.64
		rEq := mhablEnvelopeProfile(opts.Style, tEq)
		yEq := yThroat + tEq*envH
		hoopRx, hoopRz := rx*rEq*1.05, rz*rEq*1.05
		bs.brass.addEllipticalTorus(0, yEq, 0, hoopRx, hoopRz, minR*0.036, opts.Gores*2, 10)
		// Secondary upper and lower armor bands.
		for _, tBand := range []float64{0.44, 0.80} {
			rb := mhablEnvelopeProfile(opts.Style, tBand)
			yb := yThroat + tBand*envH
			bs.steel.addEllipticalTorus(0, yb, 0, rx*rb*1.025, rz*rb*1.025, minR*0.018, opts.Gores*2, 6)
		}
		// Protruding copper rivets around equatorial hoop.
		rivetCount := opts.Gores * 2
		for i := 0; i < rivetCount; i++ {
			ang := float64(i) / float64(rivetCount) * 2.0 * math.Pi
			px := (hoopRx + minR*0.036) * math.Cos(ang)
			pz := (hoopRz + minR*0.036) * math.Sin(ang)
			bs.brass.addEllipsoid(px, yEq, pz, minR*0.018, minR*0.018, minR*0.018, 4, 6)
		}

		// Aft rudder fin mounted behind the lower-mid envelope (+Z aft direction).
		rudY0 := yThroat + envH*0.18
		rudY1 := yThroat + envH*0.56
		rudZ0 := rz * mhablEnvelopeProfile(opts.Style, 0.36) * 0.96
		rudZ1 := rz * 1.38
		rudThick := minR * 0.022
		// Brass rudder frame tubes.
		bs.brass.addTube(mhablVec3{0, rudY0, rudZ0}, mhablVec3{0, rudY0 + envH*0.06, rudZ1}, rudThick, rudThick*0.8, 6, true)
		bs.brass.addTube(mhablVec3{0, rudY1, rudZ0}, mhablVec3{0, rudY1 - envH*0.08, rudZ1}, rudThick, rudThick*0.8, 6, true)
		bs.brass.addTube(mhablVec3{0, rudY0 + envH*0.06, rudZ1}, mhablVec3{0, rudY1 - envH*0.08, rudZ1}, rudThick*0.8, rudThick*0.8, 6, true)
		// Canvas rudder vane (double-sided box/plate).
		pA := mhablVec3{0, rudY0, rudZ0}
		pB := mhablVec3{0, rudY0 + envH*0.06, rudZ1}
		pC := mhablVec3{0, rudY1 - envH*0.08, rudZ1}
		pD := mhablVec3{0, rudY1, rudZ0}
		bs.envSecondary.addQuad(pA, pB, pC, pD, mhablVec3{1, 0, 0})
		bs.envSecondary.addQuad(pD, pC, pB, pA, mhablVec3{-1, 0, 0})

		// Brass crown pressure-vent valve with lightning rod finial.
		yTop := yThroat + envH
		bs.brass.addFrustum(0, yTop-envH*0.02, 0, minR*0.10, minR*0.08, envH*0.035, 12, true, true)
		bs.brass.addTube(mhablVec3{0, yTop + envH*0.01, 0}, mhablVec3{0, yTop + envH*0.09, 0}, minR*0.015, minR*0.004, 6, true)
	}
}

func mhablBuildGondola(bs *mhablBuffers, opts mhablOptions, rx, rz, H float64, rng *rand.Rand) (gondolaHalfX, gondolaHalfZ, rimY float64) {
	// Proportions of the gondola relative to envelope footprint and total height.
	gondolaHalfX = math.Max(rx*0.24, H*0.065)
	gondolaHalfZ = math.Max(rz*0.21, H*0.060)
	skidH := H * 0.016
	floorH := H * 0.014
	wallH := H * 0.115
	wallT := math.Min(gondolaHalfX, gondolaHalfZ) * 0.11
	rimY = skidH + floorH + wallH

	// Grounded timber landing skids resting directly on y = 0.
	skidW := gondolaHalfX * 0.16
	skidLen := gondolaHalfZ * 2.12
	for _, sx := range []float64{-gondolaHalfX * 0.72, gondolaHalfX * 0.72} {
		bs.leather.addBox(sx, skidH*0.5, 0, skidW, skidH, skidLen)
	}
	// Transverse floor deck sitting on the skids.
	bs.wicker.addBox(0, skidH+floorH*0.5, 0, gondolaHalfX*2.0, floorH, gondolaHalfZ*2.0)

	yWallBase := skidH + floorH
	switch opts.Style {
	case mhablStyleMontgolfier:
		// Octagonal painted royal timber gallery with turned balusters and gilded rails.
		gondolaR := math.Max(gondolaHalfX, gondolaHalfZ) * 1.12
		gondolaHalfX, gondolaHalfZ = gondolaR*0.72, gondolaR*0.72
		// Lower solid painted skirt wall.
		skirtH := wallH * 0.56
		bs.wicker.addFrustum(0, yWallBase, 0, gondolaR*0.92, gondolaR, skirtH, 8, true, true)
		// Gilded trim moldings around gallery base and mid-rail.
		bs.brass.addEllipticalTorus(0, yWallBase+skirtH*0.15, 0, gondolaR*0.95, gondolaR*0.95, wallT*0.42, 16, 6)
		bs.brass.addEllipticalTorus(0, yWallBase+skirtH, 0, gondolaR*1.01, gondolaR*1.01, wallT*0.48, 16, 6)
		// Upper balustrade posts around the perimeter.
		postCount := 16
		for i := 0; i < postCount; i++ {
			ang := float64(i) / float64(postCount) * 2.0 * math.Pi
			px := gondolaR * 0.96 * math.Cos(ang)
			pz := gondolaR * 0.96 * math.Sin(ang)
			bs.brass.addFrustum(px, yWallBase+skirtH, pz, wallT*0.32, wallT*0.26, wallH-skirtH, 6, false, false)
		}
		// Top padded royal handrail.
		bs.leather.addEllipticalTorus(0, rimY, 0, gondolaR*0.98, gondolaR*0.98, wallT*0.65, 24, 8)

	case mhablStyleSteampunk:
		// Armored timber-and-brass explorer gondola with corner plates and portholes.
		// Four solid plank walls.
		bs.wicker.addBox(0, yWallBase+wallH*0.5, gondolaHalfZ-wallT*0.5, gondolaHalfX*2.0, wallH, wallT)
		bs.wicker.addBox(0, yWallBase+wallH*0.5, -gondolaHalfZ+wallT*0.5, gondolaHalfX*2.0, wallH, wallT)
		bs.wicker.addBox(gondolaHalfX-wallT*0.5, yWallBase+wallH*0.5, 0, wallT, wallH, gondolaHalfZ*2.0-wallT*2.0)
		bs.wicker.addBox(-gondolaHalfX+wallT*0.5, yWallBase+wallH*0.5, 0, wallT, wallH, gondolaHalfZ*2.0-wallT*2.0)

		// Brass corner armor brackets & horizontal strapping bands.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bs.brass.addBox(sx*gondolaHalfX, yWallBase+wallH*0.5, sz*gondolaHalfZ, wallT*1.6, wallH*1.04, wallT*1.6)
			}
		}
		for _, frac := range []float64{0.25, 0.75} {
			by := yWallBase + wallH*frac
			bs.brass.addBox(0, by, gondolaHalfZ+wallT*0.18, gondolaHalfX*2.06, wallH*0.09, wallT*0.35)
			bs.brass.addBox(0, by, -gondolaHalfZ-wallT*0.18, gondolaHalfX*2.06, wallH*0.09, wallT*0.35)
			bs.brass.addBox(gondolaHalfX+wallT*0.18, by, 0, wallT*0.35, wallH*0.09, gondolaHalfZ*2.06)
			bs.brass.addBox(-gondolaHalfX-wallT*0.18, by, 0, wallT*0.35, wallH*0.09, gondolaHalfZ*2.06)
		}
		// Brass porthole rings on front and back walls.
		for _, sz := range []float64{-1, 1} {
			bs.brass.addEllipsoid(0, yWallBase+wallH*0.5, sz*(gondolaHalfZ+wallT*0.2), wallH*0.24, wallH*0.24, wallT*0.45, 6, 10)
		}
		// Padded leather top bolster along all 4 sides.
		mhablAddRectBolster(&bs.leather, gondolaHalfX, gondolaHalfZ, rimY, wallT*0.95)

	default:
		// Classic woven rattan wicker basket with horizontal weave ribs and padded leather top bolster.
		bs.wicker.addBox(0, yWallBase+wallH*0.5, gondolaHalfZ-wallT*0.5, gondolaHalfX*2.0, wallH, wallT)
		bs.wicker.addBox(0, yWallBase+wallH*0.5, -gondolaHalfZ+wallT*0.5, gondolaHalfX*2.0, wallH, wallT)
		bs.wicker.addBox(gondolaHalfX-wallT*0.5, yWallBase+wallH*0.5, 0, wallT, wallH, gondolaHalfZ*2.0-wallT*2.0)
		bs.wicker.addBox(-gondolaHalfX+wallT*0.5, yWallBase+wallH*0.5, 0, wallT, wallH, gondolaHalfZ*2.0-wallT*2.0)

		// Woven wicker horizontal band ridges for silhouette detail.
		for i := 1; i <= 4; i++ {
			by := yWallBase + wallH*(float64(i)/5.0)
			ribT := wallT * 0.32
			bs.wicker.addBox(0, by, gondolaHalfZ+ribT*0.4, gondolaHalfX*2.04, wallH*0.075, ribT)
			bs.wicker.addBox(0, by, -gondolaHalfZ-ribT*0.4, gondolaHalfX*2.04, wallH*0.075, ribT)
			bs.wicker.addBox(gondolaHalfX+ribT*0.4, by, 0, ribT, wallH*0.075, gondolaHalfZ*2.04)
			bs.wicker.addBox(-gondolaHalfX-ribT*0.4, by, 0, ribT, wallH*0.075, gondolaHalfZ*2.04)
		}
		// Reinforced leather corner straps.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bs.leather.addBox(sx*gondolaHalfX, yWallBase+wallH*0.5, sz*gondolaHalfZ, wallT*1.3, wallH*1.02, wallT*1.3)
			}
		}
		// Padded leather top bolster rim.
		mhablAddRectBolster(&bs.leather, gondolaHalfX, gondolaHalfZ, rimY, wallT*0.92)
	}

	// Interior stainless-steel propane fuel cylinders standing on the basket floor.
	tankR := math.Min(gondolaHalfX, gondolaHalfZ) * 0.22
	tankH := wallH * 0.82
	tankOffsetX := gondolaHalfX * 0.56
	tankOffsetZ := gondolaHalfZ * 0.48
	tankCoords := [][2]float64{
		{-tankOffsetX, -tankOffsetZ},
		{tankOffsetX, -tankOffsetZ},
	}
	if opts.Style == mhablStyleSteampunk {
		tankCoords = append(tankCoords, [2]float64{-tankOffsetX, tankOffsetZ}, [2]float64{tankOffsetX, tankOffsetZ})
	}
	for _, tc := range tankCoords {
		bs.steel.addFrustum(tc[0], yWallBase, tc[1], tankR, tankR, tankH, 12, true, true)
		// Rounded tank shoulder dome & brass shutoff valve on top.
		bs.steel.addEllipsoid(tc[0], yWallBase+tankH, tc[1], tankR*0.98, tankR*0.45, tankR*0.98, 5, 10)
		bs.brass.addFrustum(tc[0], yWallBase+tankH+tankR*0.35, tc[1], tankR*0.25, tankR*0.25, tankR*0.55, 8, false, true)
	}

	// Hanging canvas sandbags around the outside of the basket rim.
	bagCount := 4
	if opts.Style == mhablStyleSteampunk {
		bagCount = 6
	}
	bagR := math.Min(gondolaHalfX, gondolaHalfZ) * 0.14
	bagH := wallH * 0.34
	for i := 0; i < bagCount; i++ {
		ang := (float64(i)+0.5)/float64(bagCount)*2.0*math.Pi + (rng.Float64()-0.5)*0.12
		var bx, bz float64
		if opts.Style == mhablStyleMontgolfier {
			rOut := gondolaHalfX/0.72 + bagR*1.15
			bx = rOut * math.Cos(ang)
			bz = rOut * math.Sin(ang)
		} else {
			// Place cleanly on the outer sides of the rectangular basket.
			ca, sa := math.Cos(ang), math.Sin(ang)
			if math.Abs(ca) > math.Abs(sa) {
				bx = math.Copysign(gondolaHalfX+bagR*1.1, ca)
				bz = sa * gondolaHalfZ * 0.72
			} else {
				bx = ca * gondolaHalfX * 0.72
				bz = math.Copysign(gondolaHalfZ+bagR*1.1, sa)
			}
		}
		swayY := (rng.Float64() - 0.5) * wallH * 0.08
		bagCenterY := rimY - wallH*0.36 + swayY
		// Hanging rope from rim to sandbag neck.
		bs.rigging.addTube(
			mhablVec3{bx * 0.96, rimY, bz * 0.96},
			mhablVec3{bx, bagCenterY + bagH*0.45, bz},
			bagR*0.14, bagR*0.12, 5, false,
		)
		// Plump sandbag pouch + cinch knot.
		bs.sandbag.addEllipsoid(bx, bagCenterY, bz, bagR, bagH*0.55, bagR*0.88, 6, 8)
		bs.rigging.addEllipsoid(bx, bagCenterY+bagH*0.44, bz, bagR*0.45, bagR*0.25, bagR*0.45, 4, 6)
	}

	return gondolaHalfX, gondolaHalfZ, rimY
}

func mhablAddRectBolster(buf *mhablMeshBuf, hx, hz, y, r float64) {
	c0 := mhablVec3{-hx, y, -hz}
	c1 := mhablVec3{hx, y, -hz}
	c2 := mhablVec3{hx, y, hz}
	c3 := mhablVec3{-hx, y, hz}
	buf.addTube(c0, c1, r, r, 8, false)
	buf.addTube(c1, c2, r, r, 8, false)
	buf.addTube(c2, c3, r, r, 8, false)
	buf.addTube(c3, c0, r, r, 8, false)
	for _, c := range []mhablVec3{c0, c1, c2, c3} {
		buf.addEllipsoid(c.x, c.y, c.z, r*1.05, r*1.05, r*1.05, 5, 8)
	}
}

func mhablBuildBurnerAndRigging(bs *mhablBuffers, opts mhablOptions, rx, rz, H, gondolaHalfX, gondolaHalfZ, rimY, yThroat float64) {
	burnerY := rimY + (yThroat-rimY)*0.62
	frameHalfX := gondolaHalfX * 0.62
	frameHalfZ := gondolaHalfZ * 0.56
	strutR := math.Min(gondolaHalfX, gondolaHalfZ) * 0.045
	cableR := strutR * 0.42

	// 4 corner upright burner support poles from basket corners to burner frame.
	corners := [][2]float64{
		{-1, -1}, {1, -1}, {1, 1}, {-1, 1},
	}
	for _, c := range corners {
		pBot := mhablVec3{c[0] * gondolaHalfX * 0.90, rimY, c[1] * gondolaHalfZ * 0.90}
		pMid := mhablVec3{c[0] * frameHalfX, burnerY, c[1] * frameHalfZ}
		bs.leather.addTube(pBot, pMid, strutR*1.15, strutR, 8, true)
	}

	// Stainless-steel rectangular burner frame at burnerY.
	fc0 := mhablVec3{-frameHalfX, burnerY, -frameHalfZ}
	fc1 := mhablVec3{frameHalfX, burnerY, -frameHalfZ}
	fc2 := mhablVec3{frameHalfX, burnerY, frameHalfZ}
	fc3 := mhablVec3{-frameHalfX, burnerY, frameHalfZ}
	bs.steel.addTube(fc0, fc1, strutR*0.75, strutR*0.75, 8, true)
	bs.steel.addTube(fc1, fc2, strutR*0.75, strutR*0.75, 8, true)
	bs.steel.addTube(fc2, fc3, strutR*0.75, strutR*0.75, 8, true)
	bs.steel.addTube(fc3, fc0, strutR*0.75, strutR*0.75, 8, true)
	// Cross gimbal bars holding the twin propane burner box.
	bs.steel.addTube(mhablVec3{-frameHalfX, burnerY, 0}, mhablVec3{frameHalfX, burnerY, 0}, strutR*0.65, strutR*0.65, 6, false)
	bs.steel.addTube(mhablVec3{0, burnerY, -frameHalfZ}, mhablVec3{0, burnerY, frameHalfZ}, strutR*0.65, strutR*0.65, 6, false)

	// Twin stainless-steel propane burner vaporizing coils & nozzles.
	coilR := math.Min(frameHalfX, frameHalfZ) * 0.34
	coilH := (yThroat - rimY) * 0.22
	coilSep := coilR * 1.15
	for _, sx := range []float64{-coilSep, coilSep} {
		bs.steel.addFrustum(sx, burnerY-coilH*0.2, 0, coilR, coilR*0.92, coilH, 14, true, true)
		// Vaporizer coil rings around each burner pot.
		bs.brass.addEllipticalTorus(sx, burnerY+coilH*0.25, 0, coilR*1.08, coilR*1.08, coilR*0.14, 14, 6)
		bs.brass.addEllipticalTorus(sx, burnerY+coilH*0.62, 0, coilR*1.04, coilR*1.04, coilR*0.14, 14, 6)
		// Pilot jet nozzle in center.
		bs.brass.addFrustum(sx, burnerY+coilH*0.78, 0, coilR*0.28, coilR*0.18, coilH*0.28, 8, false, true)

		// Glowing bright orange-yellow burner flame jet when -lit=true.
		if opts.Lit {
			flameBaseY := burnerY + coilH*0.92
			flameH := (yThroat - flameBaseY) + H*0.085
			if flameH < H*0.05 {
				flameH = H * 0.05
			}
			// Outer flame plume + bright inner core.
			bs.flame.addEllipsoid(sx, flameBaseY+flameH*0.42, 0, coilR*0.82, flameH*0.52, coilR*0.82, 8, 12)
			bs.flame.addFrustum(sx, flameBaseY, 0, coilR*0.36, coilR*0.72, flameH*0.45, 10, true, false)
		}
	}

	// Steampunk twin brass exhaust stacks flanking the burner frame.
	if opts.Style == mhablStyleSteampunk {
		for _, sx := range []float64{-1, 1} {
			exX := sx * (frameHalfX * 1.18)
			bs.brass.addFrustum(exX, burnerY-coilH*0.3, 0, coilR*0.35, coilR*0.45, coilH*1.45, 10, true, true)
			bs.brass.addEllipticalTorus(exX, burnerY+coilH*1.12, 0, coilR*0.48, coilR*0.48, coilR*0.10, 10, 5)
		}
	}

	// Fuel supply hoses curving down from the burner manifold to the propane tanks.
	for _, sx := range []float64{-1, 1} {
		pTop := mhablVec3{sx * coilSep, burnerY - coilH*0.18, -coilR * 0.4}
		pMid := mhablVec3{sx * gondolaHalfX * 0.72, (burnerY + rimY) * 0.5, -gondolaHalfZ * 0.65}
		pBot := mhablVec3{sx * gondolaHalfX * 0.56, rimY - H*0.015, -gondolaHalfZ * 0.48}
		bs.rigging.addTube(pTop, pMid, cableR*1.2, cableR*1.1, 6, false)
		bs.rigging.addTube(pMid, pBot, cableR*1.1, cableR*1.1, 6, false)
	}

	// Taut steel/hemp suspension cables fanning from burner frame corners to the envelope throat load ring.
	rThroat := mhablEnvelopeProfile(opts.Style, 0.0)
	throatRx, throatRz := rx*rThroat, rz*rThroat
	cableCount := opts.Gores
	if cableCount > 16 {
		cableCount = 16
	}
	for i := 0; i < cableCount; i++ {
		ang := (float64(i) + 0.5) / float64(cableCount) * 2.0 * math.Pi
		pTop := mhablVec3{throatRx * math.Cos(ang), yThroat, throatRz * math.Sin(ang)}
		// Anchor to the nearest corner of the burner frame.
		sx := 1.0
		if math.Cos(ang) < 0 {
			sx = -1.0
		}
		sz := 1.0
		if math.Sin(ang) < 0 {
			sz = -1.0
		}
		pFrame := mhablVec3{sx * frameHalfX, burnerY, sz * frameHalfZ}
		bs.rigging.addTube(pFrame, pTop, cableR, cableR, 6, false)
	}
	// 4 primary taut corner load cables directly from basket corner brackets through burner frame.
	for _, c := range corners {
		pBasket := mhablVec3{c[0] * gondolaHalfX * 0.95, rimY, c[1] * gondolaHalfZ * 0.95}
		pFrame := mhablVec3{c[0] * frameHalfX * 1.02, burnerY, c[1] * frameHalfZ * 1.02}
		bs.rigging.addTube(pBasket, pFrame, cableR*1.25, cableR*1.25, 6, false)
	}
}

// --- Material Palettes ---

type mhablPalette struct {
	envPrimaryRGB   [3]float64
	envSecondaryRGB [3]float64
	envAccentRGB    [3]float64
	envRough        float32
	wickerRGB       [3]float64
	wickerRough     float32
	leatherRGB      [3]float64
	brassRGB        [3]float64
	brassRough      float32
}

func mhablStylePalette(style string) mhablPalette {
	switch style {
	case mhablStyleMontgolfier:
		return mhablPalette{
			envPrimaryRGB:   [3]float64{0.10, 0.24, 0.58}, // Royal French azure silk
			envSecondaryRGB: [3]float64{0.93, 0.89, 0.78}, // Ivory cream silk
			envAccentRGB:    [3]float64{0.66, 0.14, 0.18}, // Royal crimson sash
			envRough:        0.52,
			wickerRGB:       [3]float64{0.14, 0.28, 0.52}, // Painted royal blue timber gallery
			wickerRough:     0.46,
			leatherRGB:      [3]float64{0.42, 0.12, 0.12}, // Crimson velvet/leather rail
			brassRGB:        [3]float64{0.88, 0.72, 0.28}, // Gilded gold leaf
			brassRough:      0.22,
		}
	case mhablStyleSteampunk:
		return mhablPalette{
			envPrimaryRGB:   [3]float64{0.44, 0.12, 0.12}, // Deep oxblood canvas
			envSecondaryRGB: [3]float64{0.76, 0.68, 0.52}, // Aged parchment canvas
			envAccentRGB:    [3]float64{0.26, 0.30, 0.22}, // Weathered olive canvas
			envRough:        0.68,
			wickerRGB:       [3]float64{0.26, 0.16, 0.09}, // Dark riveted oak timber
			wickerRough:     0.64,
			leatherRGB:      [3]float64{0.22, 0.11, 0.06}, // Dark saddle leather
			brassRGB:        [3]float64{0.76, 0.45, 0.24}, // Riveted copper / aged brass
			brassRough:      0.28,
		}
	default:
		return mhablPalette{
			envPrimaryRGB:   [3]float64{0.84, 0.16, 0.15}, // Festival crimson ripstop nylon
			envSecondaryRGB: [3]float64{0.96, 0.76, 0.14}, // Sunburst golden yellow
			envAccentRGB:    [3]float64{0.12, 0.42, 0.78}, // Sky cobalt blue
			envRough:        0.48,
			wickerRGB:       [3]float64{0.62, 0.45, 0.24}, // Woven rattan wicker
			wickerRough:     0.78,
			leatherRGB:      [3]float64{0.28, 0.14, 0.08}, // Saddle leather bolster
			brassRGB:        [3]float64{0.82, 0.66, 0.26}, // Polished brass fittings
			brassRough:      0.26,
		}
	}
}

// --- Top-Level Assembly & GLB Export ---

func mhablBuild(opts mhablOptions) (*scenemodel.Built, mhablReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	var bs mhablBuffers

	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	H := opts.Height

	yThroat := H * 0.30
	envH := H * 0.70

	// 1. Gondola (grounded at y = 0), propane tanks & hanging canvas sandbags.
	gondolaHalfX, gondolaHalfZ, rimY := mhablBuildGondola(&bs, opts, rx, rz, H, rng)

	// 2. Twin propane burner assembly, rigging cables, optional glowing burner flame.
	mhablBuildBurnerAndRigging(&bs, opts, rx, rz, H, gondolaHalfX, gondolaHalfZ, rimY, yThroat)

	// 3. Scalloped vertical-gore teardrop envelope, throat collar, crown valve.
	mhablBuildEnvelope(&bs, opts, rx, rz, yThroat, envH)

	// 4. Style-specific envelope ornaments (Montgolfier garlands/valance/net or Steampunk hoop/rudder).
	mhablBuildStyleEnvelopeDetails(&bs, opts, rx, rz, yThroat, envH)

	// Ground strictly at y = 0.
	minY := math.Inf(1)
	for _, buf := range bs.all() {
		for _, p := range buf.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		for _, buf := range bs.all() {
			buf.shiftY(-minY)
		}
	}

	// Build PBR materials.
	pal := mhablStylePalette(opts.Style)
	flameLin := mhablSRGBToLinear([3]float64{1.0, 0.72, 0.18}, 0.92)
	flameEmissive := math3d.Vec3{
		X: flameLin.X * 2.8,
		Y: flameLin.Y * 2.4,
		Z: flameLin.Z * 1.6,
	}

	type mhablPartSpec struct {
		buf *mhablMeshBuf
		mat scenemodel.Material
	}
	candidates := []mhablPartSpec{
		{
			buf: &bs.envPrimary,
			mat: scenemodel.Material{
				Name:        "balloon_envelope_primary",
				BaseColor:   mhablSRGBToLinear(pal.envPrimaryRGB, 1.0),
				Metallic:    0.0,
				Roughness:   pal.envRough,
				DoubleSided: true,
			},
		},
		{
			buf: &bs.envSecondary,
			mat: scenemodel.Material{
				Name:        "balloon_envelope_secondary",
				BaseColor:   mhablSRGBToLinear(pal.envSecondaryRGB, 1.0),
				Metallic:    0.0,
				Roughness:   pal.envRough,
				DoubleSided: true,
			},
		},
		{
			buf: &bs.envAccent,
			mat: scenemodel.Material{
				Name:        "balloon_envelope_accent",
				BaseColor:   mhablSRGBToLinear(pal.envAccentRGB, 1.0),
				Metallic:    0.0,
				Roughness:   pal.envRough,
				DoubleSided: true,
			},
		},
		{
			buf: &bs.wicker,
			mat: scenemodel.Material{
				Name:      "balloon_wicker_timber",
				BaseColor: mhablSRGBToLinear(pal.wickerRGB, 1.0),
				Metallic:  0.0,
				Roughness: pal.wickerRough,
			},
		},
		{
			buf: &bs.leather,
			mat: scenemodel.Material{
				Name:      "balloon_leather_trim",
				BaseColor: mhablSRGBToLinear(pal.leatherRGB, 1.0),
				Metallic:  0.0,
				Roughness: 0.56,
			},
		},
		{
			buf: &bs.rigging,
			mat: scenemodel.Material{
				Name:      "balloon_rigging_rope",
				BaseColor: mhablSRGBToLinear([3]float64{0.46, 0.40, 0.30}, 1.0),
				Metallic:  0.15,
				Roughness: 0.72,
			},
		},
		{
			buf: &bs.steel,
			mat: scenemodel.Material{
				Name:      "balloon_steel_burner",
				BaseColor: mhablSRGBToLinear([3]float64{0.76, 0.78, 0.80}, 1.0),
				Metallic:  0.86,
				Roughness: 0.26,
			},
		},
		{
			buf: &bs.sandbag,
			mat: scenemodel.Material{
				Name:      "balloon_sandbag_canvas",
				BaseColor: mhablSRGBToLinear([3]float64{0.68, 0.58, 0.42}, 1.0),
				Metallic:  0.0,
				Roughness: 0.88,
			},
		},
		{
			buf: &bs.brass,
			mat: scenemodel.Material{
				Name:      "balloon_brass_gold",
				BaseColor: mhablSRGBToLinear(pal.brassRGB, 1.0),
				Metallic:  0.88,
				Roughness: pal.brassRough,
			},
		},
		{
			buf: &bs.flame,
			mat: scenemodel.Material{
				Name:        "balloon_burner_flame",
				BaseColor:   flameLin,
				Metallic:    0.0,
				Roughness:   0.18,
				Emissive:    flameEmissive,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0

	for _, c := range candidates {
		if len(c.buf.positions) == 0 || len(c.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		m := c.buf.mesh()
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
		matNames = append(matNames, c.mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < bMin[axis] {
					bMin[axis] = pt[axis]
				}
				if pt[axis] > bMax[axis] {
					bMax[axis] = pt[axis]
				}
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mhablCleanZero(bMin[axis])
		bMax[axis] = mhablCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("hotairballoon_" + opts.Style)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: node.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mhablReport{
		Style:     opts.Style,
		Width:     mhablCleanZero(opts.Width),
		Depth:     mhablCleanZero(opts.Depth),
		Height:    mhablCleanZero(opts.Height),
		Gores:     opts.Gores,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mhablWriteGLB(outPath string, opts mhablOptions) (mhablReport, error) {
	built, rep, err := mhablBuild(opts)
	if err != nil {
		return mhablReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhablReport{}, fmt.Errorf("gen mesh hotairballoon: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhablReport{}, fmt.Errorf("gen mesh hotairballoon: mkdir: %w", err)
	}
	if err := mhablWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhablReport{}, fmt.Errorf("gen mesh hotairballoon: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhablWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhotairballoon-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
