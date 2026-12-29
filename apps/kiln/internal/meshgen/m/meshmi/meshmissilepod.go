package meshmi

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
	mmslpStyleSAM    = "sam"
	mmslpStyleRocket = "rocket"
	mmslpStyleVLS    = "vls"

	mmslpMatOlive    = "olive"
	mmslpMatDesert   = "desert"
	mmslpMatGunmetal = "gunmetal"
	mmslpMatArctic   = "arctic"
	mmslpMatSciFi    = "scifi"

	mmslpDefaultWidth  = 2.2
	mmslpDefaultDepth  = 2.6
	mmslpDefaultHeight = 2.4
	mmslpDefaultElev   = 32.0
	mmslpMinElev       = 0.0
	mmslpMaxElev       = 85.0
	mmslpDefaultRows   = 2
	mmslpDefaultCols   = 4
	mmslpMinGrid       = 1
	mmslpMaxGrid       = 6
	mmslpDefaultSeed   = int64(1)
	mmslpEps           = 1e-12
)

var MeshmissilepodCommand = &clikit.Command{
	Name:    "meshmissilepod",
	Summary: "Generate procedural tactical missile launcher pod GLBs (sam, rocket, vls)",
	Define:  mmslpDefine,
}

type mmslpOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Elev     float64
	Rows     int
	Cols     int
	Material string
	Lit      bool
	Seed     int64
}

type mmslpReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Elev        float64    `json:"elev"`
	Rows        int        `json:"rows"`
	Cols        int        `json:"cols"`
	Tubes       int        `json:"tubes"`
	Material    string     `json:"material"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmslpResult struct {
	clikit.Result
	mmslpReport
}

func mmslpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		elev     float64
		rows     int
		cols     int
		material string
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmslpStyleSAM, "launcher `style`: sam, rocket, or vls")
	fs.Float64Var(&width, "width", mmslpDefaultWidth, "overall launcher footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mmslpDefaultDepth, "overall launcher footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mmslpDefaultHeight, "overall launcher `height` in meters (> 0)")
	fs.Float64Var(&elev, "elev", mmslpDefaultElev, "launcher elevation `angle` in degrees (0..85)")
	fs.IntVar(&rows, "rows", mmslpDefaultRows, "missile tube grid `rows` (1..6)")
	fs.IntVar(&cols, "cols", mmslpDefaultCols, "missile tube grid `columns` (1..6)")
	fs.StringVar(&material, "material", mmslpMatOlive, "armor finish `preset`: olive, desert, gunmetal, arctic, or scifi")
	fs.BoolVar(&lit, "lit", true, "include glowing targeting optic and launch-ready status LEDs")
	fs.Int64Var(&seed, "seed", mmslpDefaultSeed, "deterministic PRNG `seed` for warhead stagger and rivet detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh missilepod takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh missilepod needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mmslpValidStyle(style) {
			return clikit.Usagef("-style must be sam, rocket, or vls, got %q", style)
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
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mmslpMinElev || elev > mmslpMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mmslpMinElev, mmslpMaxElev, elev)
		}
		if rows < mmslpMinGrid || rows > mmslpMaxGrid {
			return clikit.Usagef("-rows must be in [%d, %d], got %d", mmslpMinGrid, mmslpMaxGrid, rows)
		}
		if cols < mmslpMinGrid || cols > mmslpMaxGrid {
			return clikit.Usagef("-cols must be in [%d, %d], got %d", mmslpMinGrid, mmslpMaxGrid, cols)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mmslpValidMaterial(material) {
			return clikit.Usagef("-material must be olive, desert, gunmetal, arctic, or scifi, got %q", material)
		}

		opts := mmslpOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Elev:     elev,
			Rows:     rows,
			Cols:     cols,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mmslpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmslpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmissilepod"},
			mmslpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, grid=%dx%d, elev=%.1f, mat=%s, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Rows, rep.Cols, rep.Elev, rep.Material, rep.Lit,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmslpValidStyle(s string) bool {
	switch s {
	case mmslpStyleSAM, mmslpStyleRocket, mmslpStyleVLS:
		return true
	default:
		return false
	}
}

func mmslpValidMaterial(s string) bool {
	switch s {
	case mmslpMatOlive, mmslpMatDesert, mmslpMatGunmetal, mmslpMatArctic, mmslpMatSciFi:
		return true
	default:
		return false
	}
}

// --- Vector & Frame Math ---

type mmslpVec3 struct {
	x, y, z float64
}

func (v mmslpVec3) add(o mmslpVec3) mmslpVec3 { return mmslpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmslpVec3) sub(o mmslpVec3) mmslpVec3 { return mmslpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmslpVec3) mul(s float64) mmslpVec3   { return mmslpVec3{v.x * s, v.y * s, v.z * s} }
func (v mmslpVec3) dot(o mmslpVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmslpVec3) cross(o mmslpVec3) mmslpVec3 {
	return mmslpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mmslpVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmslpVec3) norm() mmslpVec3 {
	l := v.len()
	if l < mmslpEps {
		return mmslpVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v mmslpVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mmslpLerp(a, b mmslpVec3, t float64) mmslpVec3 {
	return a.mul(1 - t).add(b.mul(t))
}

type mmslpFrame struct {
	origin  mmslpVec3
	right   mmslpVec3
	up      mmslpVec3
	forward mmslpVec3
}

func mmslpPitchFrame(origin mmslpVec3, pitchRad float64) mmslpFrame {
	c, s := math.Cos(pitchRad), math.Sin(pitchRad)
	return mmslpFrame{
		origin:  origin,
		right:   mmslpVec3{1, 0, 0},
		up:      mmslpVec3{0, c, -s},
		forward: mmslpVec3{0, s, c},
	}
}

func (f mmslpFrame) pt(x, y, z float64) mmslpVec3 {
	return f.origin.add(f.right.mul(x)).add(f.up.mul(y)).add(f.forward.mul(z))
}

func (f mmslpFrame) dir(x, y, z float64) mmslpVec3 {
	return f.right.mul(x).add(f.up.mul(y)).add(f.forward.mul(z))
}

func mmslpOrthonormalBasis(axis mmslpVec3) (mmslpVec3, mmslpVec3) {
	a := axis.norm()
	ref := mmslpVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mmslpVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

// --- Geometry Buffer ---

type mmslpMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mmslpMeshBuf) addVertex(p, n mmslpVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p.to32())
	b.normals = append(b.normals, n.norm().to32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mmslpMeshBuf) addTri(p0, p1, p2 mmslpVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mmslpEps {
		return
	}
	n = n.norm()
	i0 := b.addVertex(p0, n, 0, 0)
	i1 := b.addVertex(p1, n, 1, 0)
	i2 := b.addVertex(p2, n, 0.5, 1)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mmslpMeshBuf) addQuad(p0, p1, p2, p3 mmslpVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mmslpEps {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.len() < mmslpEps {
		return
	}
	n = n.norm()
	i0 := b.addVertex(p0, n, 0, 0)
	i1 := b.addVertex(p1, n, 1, 0)
	i2 := b.addVertex(p2, n, 1, 1)
	i3 := b.addVertex(p3, n, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mmslpMeshBuf) addBox(c mmslpVec3, sx, sy, sz float64) {
	b.addFrameBox(mmslpFrame{
		origin:  c,
		right:   mmslpVec3{1, 0, 0},
		up:      mmslpVec3{0, 1, 0},
		forward: mmslpVec3{0, 0, 1},
	}, 0, 0, 0, sx, sy, sz)
}

func (b *mmslpMeshBuf) addFrameBox(f mmslpFrame, lx, ly, lz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c0 := f.pt(lx-hx, ly-hy, lz-hz)
	c1 := f.pt(lx+hx, ly-hy, lz-hz)
	c2 := f.pt(lx+hx, ly+hy, lz-hz)
	c3 := f.pt(lx-hx, ly+hy, lz-hz)
	c4 := f.pt(lx-hx, ly-hy, lz+hz)
	c5 := f.pt(lx+hx, ly-hy, lz+hz)
	c6 := f.pt(lx+hx, ly+hy, lz+hz)
	c7 := f.pt(lx-hx, ly+hy, lz+hz)

	b.addQuad(c4, c5, c6, c7) // +fwd
	b.addQuad(c1, c0, c3, c2) // -fwd
	b.addQuad(c5, c1, c2, c6) // +right
	b.addQuad(c0, c4, c7, c3) // -right
	b.addQuad(c7, c6, c2, c3) // +up
	b.addQuad(c0, c1, c5, c4) // -up
}

// addTaperedBox adds a box in local frame f whose top face (+up) is scaled by (topSX, topSZ).
func (b *mmslpMeshBuf) addTaperedBox(f mmslpFrame, lx, ly, lz, botSX, botSZ, topSX, topSZ, sy float64) {
	bx, bz := botSX*0.5, botSZ*0.5
	tx, tz := topSX*0.5, topSZ*0.5
	hy := sy * 0.5
	c0 := f.pt(lx-bx, ly-hy, lz-bz)
	c1 := f.pt(lx+bx, ly-hy, lz-bz)
	c2 := f.pt(lx+tx, ly+hy, lz-tz)
	c3 := f.pt(lx-tx, ly+hy, lz-tz)
	c4 := f.pt(lx-bx, ly-hy, lz+bz)
	c5 := f.pt(lx+bx, ly-hy, lz+bz)
	c6 := f.pt(lx+tx, ly+hy, lz+tz)
	c7 := f.pt(lx-tx, ly+hy, lz+tz)

	b.addQuad(c4, c5, c6, c7)
	b.addQuad(c1, c0, c3, c2)
	b.addQuad(c5, c1, c2, c6)
	b.addQuad(c0, c4, c7, c3)
	b.addQuad(c7, c6, c2, c3)
	b.addQuad(c0, c1, c5, c4)
}

// addFrustumY adds a vertical regular n-gon frustum along +Y from y0 (r0) to y1 (r1).
func (b *mmslpMeshBuf) addFrustumY(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	bot := make([]mmslpVec3, sides)
	top := make([]mmslpVec3, sides)
	for i := range sides {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mmslpVec3{cx + r0*ca, y0, cz + r0*sa}
		top[i] = mmslpVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	for i := range sides {
		j := (i + 1) % sides
		b.addQuad(bot[j], bot[i], top[i], top[j])
	}
	if capBottom && r0 > mmslpEps {
		center := mmslpVec3{cx, y0, cz}
		for i := range sides {
			j := (i + 1) % sides
			b.addTri(center, bot[i], bot[j])
		}
	}
	if capTop && r1 > mmslpEps {
		center := mmslpVec3{cx, y1, cz}
		for i := range sides {
			j := (i + 1) % sides
			b.addTri(center, top[j], top[i])
		}
	}
}

// addCylinderBetween adds an oriented frustum/cylinder from p0 (r0) to p1 (r1).
func (b *mmslpMeshBuf) addCylinderBetween(p0, p1 mmslpVec3, r0, r1 float64, sides int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	if axis.len() < mmslpEps {
		return
	}
	if sides < 3 {
		sides = 3
	}
	u, v := mmslpOrthonormalBasis(axis)
	ring0 := make([]mmslpVec3, sides)
	ring1 := make([]mmslpVec3, sides)
	for i := range sides {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		dir := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		ring0[i] = p0.add(dir.mul(r0))
		ring1[i] = p1.add(dir.mul(r1))
	}
	for i := range sides {
		j := (i + 1) % sides
		b.addQuad(ring0[i], ring0[j], ring1[j], ring1[i])
	}
	if cap0 && r0 > mmslpEps {
		for i := range sides {
			j := (i + 1) % sides
			b.addTri(p0, ring0[j], ring0[i])
		}
	}
	if cap1 && r1 > mmslpEps {
		for i := range sides {
			j := (i + 1) % sides
			b.addTri(p1, ring1[i], ring1[j])
		}
	}
}

// addTubeHollowBetween adds a hollow launch tube sleeve with outer radius rOut and inner radius rIn.
func (b *mmslpMeshBuf) addTubeHollowBetween(p0, p1 mmslpVec3, rOut, rIn float64, sides int) {
	axis := p1.sub(p0)
	if axis.len() < mmslpEps || rOut <= rIn {
		return
	}
	if sides < 6 {
		sides = 6
	}
	u, v := mmslpOrthonormalBasis(axis)
	o0 := make([]mmslpVec3, sides)
	o1 := make([]mmslpVec3, sides)
	i0 := make([]mmslpVec3, sides)
	i1 := make([]mmslpVec3, sides)
	for k := range sides {
		ang := 2 * math.Pi * float64(k) / float64(sides)
		dir := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		o0[k] = p0.add(dir.mul(rOut))
		o1[k] = p1.add(dir.mul(rOut))
		i0[k] = p0.add(dir.mul(rIn))
		i1[k] = p1.add(dir.mul(rIn))
	}
	for k := range sides {
		n := (k + 1) % sides
		// Outer wall
		b.addQuad(o0[k], o0[n], o1[n], o1[k])
		// Inner wall (inward-facing)
		b.addQuad(i0[n], i0[k], i1[k], i1[n])
		// Front rim at p1
		b.addQuad(i1[k], o1[k], o1[n], i1[n])
		// Rear rim at p0
		b.addQuad(o0[k], i0[k], i0[n], o0[n])
	}
}

// addOgiveWarhead adds a multi-stage ogive missile warhead protruding from base along axisDir.
func (b *mmslpMeshBuf) addOgiveWarhead(base, axisDir mmslpVec3, radius, length float64, sides int) {
	dir := axisDir.norm()
	// 4 smooth profile rings from base cylinder to pointed seeker tip.
	ts := [5]float64{0.0, 0.28, 0.58, 0.84, 1.0}
	rs := [5]float64{radius, radius * 0.94, radius * 0.72, radius * 0.36, radius * 0.08}
	for i := range 4 {
		p0 := base.add(dir.mul(ts[i] * length))
		p1 := base.add(dir.mul(ts[i+1] * length))
		b.addCylinderBetween(p0, p1, rs[i], rs[i+1], sides, i == 0, i == 3)
	}
}

// addWarheadCanards adds 4 cruciform guidance fins around a missile body.
func (b *mmslpMeshBuf) addWarheadCanards(base, axisDir mmslpVec3, radius, finSpan, finChord, finThick float64) {
	dir := axisDir.norm()
	u, v := mmslpOrthonormalBasis(dir)
	dirs := [4]mmslpVec3{u, v, u.mul(-1), v.mul(-1)}
	for _, radial := range dirs {
		tang := dir.cross(radial).norm()
		c := base.add(radial.mul(radius + finSpan*0.42))
		f := mmslpFrame{
			origin:  c,
			right:   tang,
			up:      radial,
			forward: dir,
		}
		b.addFrameBox(f, 0, 0, 0, finThick, finSpan, finChord)
	}
}

func (b *mmslpMeshBuf) scaleNonUniformAndGround(sx, sy, sz, minY float64) {
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.positions {
		p := b.positions[i]
		b.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32((float64(p.Y) - minY) * sy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.normals[i]
		nx := float64(n.X) * invSX
		ny := float64(n.Y) * invSY
		nz := float64(n.Z) * invSZ
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > mmslpEps {
			b.normals[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
		}
	}
}

func (b *mmslpMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

// --- Material & Color Helpers ---

type mmslpPalette struct {
	armorRGB   [3]float64
	armorMetal float32
	armorRough float32
	frameRGB   [3]float64
	frameMetal float32
	frameRough float32
	tubeRGB    [3]float64
	warheadRGB [3]float64
	accentRGB  [3]float64
	opticRGB   [3]float64
	opticEmiss [3]float64
}

func mmslpMaterialPalette(mat string) mmslpPalette {
	switch mat {
	case mmslpMatDesert:
		return mmslpPalette{
			armorRGB:   [3]float64{0.64, 0.56, 0.42},
			armorMetal: 0.24,
			armorRough: 0.64,
			frameRGB:   [3]float64{0.28, 0.25, 0.21},
			frameMetal: 0.62,
			frameRough: 0.52,
			tubeRGB:    [3]float64{0.14, 0.13, 0.12},
			warheadRGB: [3]float64{0.82, 0.78, 0.70},
			accentRGB:  [3]float64{0.84, 0.54, 0.12},
			opticRGB:   [3]float64{1.0, 0.48, 0.14},
			opticEmiss: [3]float64{2.2, 0.85, 0.16},
		}
	case mmslpMatGunmetal:
		return mmslpPalette{
			armorRGB:   [3]float64{0.26, 0.29, 0.33},
			armorMetal: 0.74,
			armorRough: 0.40,
			frameRGB:   [3]float64{0.15, 0.17, 0.20},
			frameMetal: 0.82,
			frameRough: 0.36,
			tubeRGB:    [3]float64{0.09, 0.10, 0.12},
			warheadRGB: [3]float64{0.76, 0.22, 0.18},
			accentRGB:  [3]float64{0.88, 0.68, 0.12},
			opticRGB:   [3]float64{1.0, 0.22, 0.18},
			opticEmiss: [3]float64{2.5, 0.28, 0.20},
		}
	case mmslpMatArctic:
		return mmslpPalette{
			armorRGB:   [3]float64{0.80, 0.83, 0.86},
			armorMetal: 0.26,
			armorRough: 0.54,
			frameRGB:   [3]float64{0.34, 0.38, 0.42},
			frameMetal: 0.68,
			frameRough: 0.44,
			tubeRGB:    [3]float64{0.14, 0.16, 0.19},
			warheadRGB: [3]float64{0.88, 0.34, 0.14},
			accentRGB:  [3]float64{0.92, 0.42, 0.10},
			opticRGB:   [3]float64{0.20, 0.85, 1.0},
			opticEmiss: [3]float64{0.32, 1.80, 2.40},
		}
	case mmslpMatSciFi:
		return mmslpPalette{
			armorRGB:   [3]float64{0.20, 0.23, 0.28},
			armorMetal: 0.64,
			armorRough: 0.32,
			frameRGB:   [3]float64{0.12, 0.14, 0.18},
			frameMetal: 0.84,
			frameRough: 0.28,
			tubeRGB:    [3]float64{0.07, 0.08, 0.11},
			warheadRGB: [3]float64{0.82, 0.86, 0.92},
			accentRGB:  [3]float64{0.14, 0.72, 0.86},
			opticRGB:   [3]float64{0.16, 0.96, 1.0},
			opticEmiss: [3]float64{0.26, 2.30, 2.70},
		}
	default: // mmslpMatOlive
		return mmslpPalette{
			armorRGB:   [3]float64{0.31, 0.36, 0.25},
			armorMetal: 0.28,
			armorRough: 0.62,
			frameRGB:   [3]float64{0.18, 0.20, 0.18},
			frameMetal: 0.66,
			frameRough: 0.48,
			tubeRGB:    [3]float64{0.10, 0.11, 0.10},
			warheadRGB: [3]float64{0.84, 0.84, 0.80},
			accentRGB:  [3]float64{0.86, 0.66, 0.14},
			opticRGB:   [3]float64{0.22, 1.0, 0.44},
			opticEmiss: [3]float64{0.34, 2.40, 0.72},
		}
	}
}

func mmslpSRGBToLinear(rgb [3]float64, alpha float32) math3d.Vec4 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(rgb[0]), Y: conv(rgb[1]), Z: conv(rgb[2]), W: alpha}
}

func mmslpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

// --- Part Buffer Collection ---

type mmslpBuffers struct {
	armor   mmslpMeshBuf
	frame   mmslpMeshBuf
	tube    mmslpMeshBuf
	piston  mmslpMeshBuf
	warhead mmslpMeshBuf
	accent  mmslpMeshBuf
	sensor  mmslpMeshBuf
	optic   mmslpMeshBuf
}

func (bs *mmslpBuffers) allBufs() []*mmslpMeshBuf {
	return []*mmslpMeshBuf{
		&bs.armor,
		&bs.frame,
		&bs.tube,
		&bs.piston,
		&bs.warhead,
		&bs.accent,
		&bs.sensor,
		&bs.optic,
	}
}

// --- Shared Mechanical Sub-Assemblies ---

// mmslpAddHydraulicPiston adds a telescoping hydraulic actuator with clevis mounts between pBase and pTop.
func mmslpAddHydraulicPiston(bs *mmslpBuffers, pBase, pTop mmslpVec3, barrelR, rodR float64) {
	axis := pTop.sub(pBase)
	if axis.len() < mmslpEps {
		return
	}
	// Clevis lugs at both ends.
	bs.frame.addCylinderBetween(pBase.sub(mmslpVec3{barrelR * 1.4, 0, 0}), pBase.add(mmslpVec3{barrelR * 1.4, 0, 0}), barrelR*0.85, barrelR*0.85, 10, true, true)
	bs.frame.addCylinderBetween(pTop.sub(mmslpVec3{rodR * 1.6, 0, 0}), pTop.add(mmslpVec3{rodR * 1.6, 0, 0}), rodR*1.15, rodR*1.15, 10, true, true)

	// Outer hydraulic cylinder barrel (base -> 56% span) + seal collar.
	barrelEnd := mmslpLerp(pBase, pTop, 0.56)
	collarStart := mmslpLerp(pBase, pTop, 0.50)
	bs.frame.addCylinderBetween(pBase, barrelEnd, barrelR, barrelR, 12, true, true)
	bs.accent.addCylinderBetween(collarStart, barrelEnd, barrelR*1.18, barrelR*1.18, 12, true, true)

	// Bright chrome telescoping rod (48% -> 100% span).
	rodStart := mmslpLerp(pBase, pTop, 0.48)
	bs.piston.addCylinderBetween(rodStart, pTop, rodR, rodR, 12, true, true)
}

// mmslpAddTargetingSensor adds an armored electro-optical targeting pod with lens, optional glowing optic, and antenna.
func mmslpAddTargetingSensor(bs *mmslpBuffers, f mmslpFrame, lx, ly, lz, w, h, d float64, lit bool) {
	// Main armored housing + sunshade brow.
	bs.armor.addFrameBox(f, lx, ly, lz, w, h, d)
	bs.armor.addFrameBox(f, lx, ly+h*0.44, lz+d*0.56, w*1.04, h*0.14, d*0.24)
	bs.frame.addFrameBox(f, lx, ly-h*0.54, lz, w*0.72, h*0.14, d*0.72)

	// Side heat-sink ribs.
	for i := -1; i <= 1; i++ {
		bs.frame.addFrameBox(f, lx+w*0.52, ly+float64(i)*h*0.24, lz-d*0.08, w*0.08, h*0.10, d*0.56)
		bs.frame.addFrameBox(f, lx-w*0.52, ly+float64(i)*h*0.24, lz-d*0.08, w*0.08, h*0.10, d*0.56)
	}

	// Primary circular optic bezel on front face.
	opticR := math.Min(w, h) * 0.28
	pFace := f.pt(lx-w*0.12, ly, lz+d*0.50)
	pBezel := f.pt(lx-w*0.12, ly, lz+d*0.58)
	bs.frame.addTubeHollowBetween(pFace, pBezel, opticR*1.22, opticR*0.92, 16)
	bs.sensor.addCylinderBetween(pFace, f.pt(lx-w*0.12, ly, lz+d*0.54), opticR*0.92, opticR*0.92, 16, false, true)

	// Secondary laser rangefinder aperture.
	laserR := opticR * 0.52
	lFace := f.pt(lx+w*0.26, ly+h*0.12, lz+d*0.50)
	lBezel := f.pt(lx+w*0.26, ly+h*0.12, lz+d*0.56)
	bs.frame.addTubeHollowBetween(lFace, lBezel, laserR*1.25, laserR*0.88, 12)
	bs.sensor.addCylinderBetween(lFace, f.pt(lx+w*0.26, ly+h*0.12, lz+d*0.53), laserR*0.88, laserR*0.88, 12, false, true)

	if lit {
		// Glowing inner optic core + laser emitter dot + status LED bar.
		bs.optic.addCylinderBetween(
			f.pt(lx-w*0.12, ly, lz+d*0.545),
			f.pt(lx-w*0.12, ly, lz+d*0.57),
			opticR*0.55, opticR*0.42, 14, false, true,
		)
		bs.optic.addCylinderBetween(
			f.pt(lx+w*0.26, ly+h*0.12, lz+d*0.535),
			f.pt(lx+w*0.26, ly+h*0.12, lz+d*0.558),
			laserR*0.55, laserR*0.45, 10, false, true,
		)
		bs.optic.addFrameBox(f, lx+w*0.24, ly-h*0.24, lz+d*0.51, w*0.24, h*0.10, d*0.05)
	} else {
		bs.accent.addFrameBox(f, lx+w*0.24, ly-h*0.24, lz+d*0.51, w*0.24, h*0.10, d*0.05)
	}

	// Tactical blade antenna on top-rear of sensor housing.
	antBase := f.pt(lx, ly+h*0.50, lz-d*0.26)
	antTip := f.pt(lx, ly+h*0.50+h*0.95, lz-d*0.36)
	bs.frame.addCylinderBetween(antBase, antTip, w*0.045, w*0.02, 8, true, true)
}

// --- Style 1: Armored Ground-Mount SAM Box Launcher ---

func mmslpBuildSAM(bs *mmslpBuffers, opts mmslpOptions, rng *rand.Rand) {
	elevRad := opts.Elev * math.Pi / 180.0

	// 1. Heavy armored ground-mount base plinth + 4 corner outrigger stabilizer jacks.
	bs.frame.addBox(mmslpVec3{0, 0.08, 0}, 1.90, 0.16, 2.00)
	bs.armor.addTaperedBox(
		mmslpFrame{origin: mmslpVec3{0, 0.24, 0}, right: mmslpVec3{1, 0, 0}, up: mmslpVec3{0, 1, 0}, forward: mmslpVec3{0, 0, 1}},
		0, 0, 0, 1.84, 1.94, 1.62, 1.72, 0.18,
	)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Outrigger arm + footpad grounded at y=0.
			bs.frame.addBox(mmslpVec3{sx * 0.96, 0.12, sz * 1.00}, 0.28, 0.10, 0.28)
			bs.armor.addBox(mmslpVec3{sx * 1.05, 0.03, sz * 1.08}, 0.34, 0.06, 0.34)
			bs.piston.addCylinderBetween(
				mmslpVec3{sx * 1.05, 0.06, sz * 1.08},
				mmslpVec3{sx * 1.05, 0.28, sz * 1.08},
				0.045, 0.045, 10, true, true,
			)
			bs.frame.addCylinderBetween(
				mmslpVec3{sx * 1.05, 0.26, sz * 1.08},
				mmslpVec3{sx * 1.05, 0.34, sz * 1.08},
				0.07, 0.06, 10, true, true,
			)
		}
	}

	// Azimuth slew ring with perimeter bolt teeth.
	bs.frame.addFrustumY(0, 0, 0.33, 0.44, 0.78, 0.76, 24, 0, true, true)
	bs.piston.addFrustumY(0, 0, 0.44, 0.49, 0.72, 0.72, 24, 0, false, true)
	for i := range 16 {
		ang := 2 * math.Pi * float64(i) / 16.0
		bs.accent.addBox(mmslpVec3{0.77 * math.Cos(ang), 0.385, 0.77 * math.Sin(ang)}, 0.05, 0.05, 0.05)
	}

	// Rotating armored turret deck.
	bs.armor.addTaperedBox(
		mmslpFrame{origin: mmslpVec3{0, 0.58, 0}, right: mmslpVec3{1, 0, 0}, up: mmslpVec3{0, 1, 0}, forward: mmslpVec3{0, 0, 1}},
		0, 0, 0, 1.56, 1.66, 1.44, 1.52, 0.18,
	)

	// 2. Twin armored trunnion cheeks rising to pivot at (0, pivotY, pivotZ).
	pivotY := 1.24
	pivotZ := -0.18
	cheekX := 0.80
	for _, sx := range []float64{-1, 1} {
		// Main trunnion pedestal cheek.
		bs.armor.addTaperedBox(
			mmslpFrame{origin: mmslpVec3{sx * cheekX, 0.96, pivotZ}, right: mmslpVec3{1, 0, 0}, up: mmslpVec3{0, 1, 0}, forward: mmslpVec3{0, 0, 1}},
			0, 0, 0, 0.22, 0.78, 0.18, 0.44, 0.62,
		)
		// Circular trunnion bearing hub.
		bs.frame.addCylinderBetween(
			mmslpVec3{sx * (cheekX - 0.12), pivotY, pivotZ},
			mmslpVec3{sx * (cheekX + 0.14), pivotY, pivotZ},
			0.18, 0.18, 16, true, true,
		)
		bs.piston.addCylinderBetween(
			mmslpVec3{sx * (cheekX - 0.14), pivotY, pivotZ},
			mmslpVec3{sx * (cheekX + 0.17), pivotY, pivotZ},
			0.09, 0.09, 14, true, true,
		)
	}
	// Cross-axle connecting trunnion bearings.
	bs.frame.addCylinderBetween(
		mmslpVec3{-cheekX, pivotY, pivotZ},
		mmslpVec3{cheekX, pivotY, pivotZ},
		0.075, 0.075, 12, false, false,
	)

	// 3. Elevating Armored SAM Box Launcher Pod (pitched by elevRad around pivot).
	f := mmslpPitchFrame(mmslpVec3{0, pivotY, pivotZ}, elevRad)
	podW := 1.36
	podH := 0.56 + float64(opts.Rows)*0.16
	if podH > 1.28 {
		podH = 1.28
	}
	podD := 1.88
	podCenterZ := 0.18

	// Main outer armored box carapace.
	bs.armor.addFrameBox(f, 0, 0.14, podCenterZ, podW, podH, podD)

	// Beveled top & side reinforcement armor ribs + lifting lugs.
	for i := range 3 {
		rz := podCenterZ - podD*0.34 + float64(i)*podD*0.34
		bs.frame.addFrameBox(f, 0, 0.14+podH*0.52, rz, podW*1.04, 0.07, 0.10)
		bs.frame.addFrameBox(f, 0, 0.14-podH*0.52, rz, podW*1.04, 0.07, 0.10)
		for _, sx := range []float64{-1, 1} {
			bs.frame.addFrameBox(f, sx*(podW*0.52), 0.14, rz, 0.07, podH*1.04, 0.10)
		}
	}
	// Tactical caution trim strips along left/right flanks.
	for _, sx := range []float64{-1, 1} {
		bs.accent.addFrameBox(f, sx*(podW*0.505), 0.14+podH*0.34, podCenterZ, 0.025, 0.06, podD*0.82)
	}
	// Seed-driven bolt/rivet row along top armor edge.
	boltCount := 4 + rng.Intn(3)
	for i := range boltCount {
		t := (float64(i) + 0.5) / float64(boltCount)
		bz := podCenterZ - podD*0.42 + t*podD*0.84
		for _, sx := range []float64{-1, 1} {
			bs.piston.addFrameBox(f, sx*(podW*0.44), 0.14+podH*0.51, bz, 0.035, 0.03, 0.035)
		}
	}

	// 4. Missile Tube Grid (rows x cols) + Protruding Warhead Nosecones.
	frontZ := podCenterZ + podD*0.50
	rearZ := podCenterZ - podD*0.50
	usableW := podW * 0.84
	usableH := podH * 0.82
	cellW := usableW / float64(opts.Cols)
	cellH := usableH / float64(opts.Rows)
	tubeR := math.Min(cellW, cellH) * 0.42

	// Front armored muzzle faceplate frame.
	bs.frame.addFrameBox(f, 0, 0.14, frontZ+0.02, podW*0.96, podH*0.96, 0.05)

	for r := range opts.Rows {
		ly := 0.14 - usableH*0.5 + (float64(r)+0.5)*cellH
		for c := range opts.Cols {
			lx := -usableW*0.5 + (float64(c)+0.5)*cellW

			// Individual square armored cell bezel + cylindrical launch tube sleeve.
			bs.frame.addFrameBox(f, lx, ly, frontZ+0.05, cellW*0.90, cellH*0.90, 0.04)
			pRear := f.pt(lx, ly, rearZ-0.06)
			pFront := f.pt(lx, ly, frontZ+0.09)
			bs.tube.addTubeHollowBetween(pRear, pFront, tubeR, tubeR*0.80, 14)

			// Protruding warhead nosecone with subtle deterministic stagger.
			stagger := (rng.Float64() - 0.5) * 0.06
			warheadBase := f.pt(lx, ly, frontZ+0.04+stagger)
			warheadLen := tubeR * 2.55
			bs.warhead.addOgiveWarhead(warheadBase, f.forward, tubeR*0.72, warheadLen, 14)
			bs.warhead.addWarheadCanards(
				f.pt(lx, ly, frontZ+0.07+stagger+warheadLen*0.26),
				f.forward, tubeR*0.64, tubeR*0.28, tubeR*0.42, tubeR*0.08,
			)
			// Tactical colored warhead band.
			bs.accent.addCylinderBetween(
				f.pt(lx, ly, frontZ+0.06+stagger),
				f.pt(lx, ly, frontZ+0.06+stagger+warheadLen*0.18),
				tubeR*0.735, tubeR*0.725, 14, false, false,
			)
		}
	}

	// 5. Rear Exhaust Blast Deflector Shield (angled downward/outward behind rear vents).
	deflectorTop := f.pt(0, 0.14+podH*0.44, rearZ-0.22)
	deflectorBot := f.pt(0, 0.14-podH*0.50, rearZ-0.46)
	deflectorMid := mmslpLerp(deflectorTop, deflectorBot, 0.5)
	deflectorAxis := deflectorTop.sub(deflectorBot).norm()
	deflectorFwd := f.right.cross(deflectorAxis).norm()
	defFrame := mmslpFrame{
		origin:  deflectorMid,
		right:   f.right,
		up:      deflectorAxis,
		forward: deflectorFwd,
	}
	defHeight := deflectorTop.sub(deflectorBot).len()
	bs.frame.addFrameBox(defFrame, 0, 0, 0, podW*0.94, defHeight, 0.06)
	// Vertical deflector reinforcing gussets & support struts to pod rear.
	for _, sx := range []float64{-0.42, 0, 0.42} {
		bs.frame.addFrameBox(defFrame, sx*podW, 0, -0.05, 0.06, defHeight*0.96, 0.08)
		bs.frame.addCylinderBetween(
			f.pt(sx*podW, 0.14+podH*0.36, rearZ),
			f.pt(sx*podW, 0.14+podH*0.36, rearZ-0.24),
			0.032, 0.032, 8, true, true,
		)
		bs.frame.addCylinderBetween(
			f.pt(sx*podW, 0.14-podH*0.38, rearZ),
			f.pt(sx*podW, 0.14-podH*0.42, rearZ-0.42),
			0.032, 0.032, 8, true, true,
		)
	}

	// 6. Dual Hydraulic Elevation Pistons (turret deck -> pod underside).
	for _, sx := range []float64{-0.44, 0.44} {
		baseAnchor := mmslpVec3{sx, 0.68, 0.56}
		podAnchor := f.pt(sx, 0.14-podH*0.52, podCenterZ+podD*0.26)
		mmslpAddHydraulicPiston(bs, baseAnchor, podAnchor, 0.068, 0.042)
	}

	// 7. Side-Mounted Targeting Sensor Housing with Glowing Optic.
	sensorX := cheekX + 0.24
	mmslpAddTargetingSensor(bs, f, sensorX*0.88, 0.18, podCenterZ+podD*0.14, 0.34, 0.34, 0.56, opts.Lit)
	// Support arm connecting pod flank to sensor housing.
	bs.frame.addFrameBox(f, podW*0.54, 0.18, podCenterZ+podD*0.12, 0.24, 0.14, 0.24)
}

// --- Style 2: Mech / Aircraft Multi-Tube Rocket Pod ---

func mmslpBuildRocket(bs *mmslpBuffers, opts mmslpOptions, rng *rand.Rand) {
	elevRad := opts.Elev * math.Pi / 180.0

	// 1. Heavy Weapon Pylon / Hardpoint Gimbal Cradle grounded at y=0.
	bs.frame.addBox(mmslpVec3{0, 0.06, 0}, 1.24, 0.12, 1.56)
	bs.armor.addTaperedBox(
		mmslpFrame{origin: mmslpVec3{0, 0.20, 0}, right: mmslpVec3{1, 0, 0}, up: mmslpVec3{0, 1, 0}, forward: mmslpVec3{0, 0, 1}},
		0, 0, 0, 1.16, 1.46, 0.76, 1.12, 0.18,
	)
	// Pylon vertical riser neck with sway-brace gussets.
	pivotY := 0.96
	pivotZ := -0.05
	bs.frame.addBox(mmslpVec3{0, 0.56, pivotZ}, 0.32, 0.58, 0.68)
	for _, sx := range []float64{-1, 1} {
		// Angled sway braces.
		bs.frame.addCylinderBetween(
			mmslpVec3{sx * 0.44, 0.28, pivotZ},
			mmslpVec3{sx * 0.24, 0.84, pivotZ},
			0.042, 0.038, 10, true, true,
		)
		// Gimbal yoke ear + pivot bolt.
		bs.armor.addBox(mmslpVec3{sx * 0.56, pivotY - 0.10, pivotZ}, 0.14, 0.36, 0.34)
		bs.piston.addCylinderBetween(
			mmslpVec3{sx * 0.48, pivotY, pivotZ},
			mmslpVec3{sx * 0.66, pivotY, pivotZ},
			0.075, 0.075, 14, true, true,
		)
	}
	// Yoke crossbar.
	bs.frame.addBox(mmslpVec3{0, pivotY - 0.26, pivotZ}, 1.22, 0.12, 0.30)

	// 2. Aerodynamic Multi-Tube Rocket Pod Nacelle (pitched by elevRad).
	f := mmslpPitchFrame(mmslpVec3{0, pivotY, pivotZ}, elevRad)
	podR := 0.58
	podLen := 1.92
	rearZ := -podLen * 0.48
	frontZ := podLen * 0.52

	// Main cylindrical-faceted armored nacelle shell (16-sided).
	bs.armor.addCylinderBetween(f.pt(0, 0.14, rearZ), f.pt(0, 0.14, frontZ-0.16), podR, podR, 16, true, false)
	// Tapered aerodynamic forward fairing nose collar.
	bs.armor.addTubeHollowBetween(f.pt(0, 0.14, frontZ-0.18), f.pt(0, 0.14, frontZ+0.08), podR*1.02, podR*0.86, 16)

	// Structural external clamp bands + top rail + side cooling louvers.
	for _, bz := range []float64{rearZ + 0.28, 0.02, frontZ - 0.34} {
		bs.frame.addCylinderBetween(
			f.pt(0, 0.14, bz-0.06),
			f.pt(0, 0.14, bz+0.06),
			podR*1.05, podR*1.05, 16, true, true,
		)
	}
	// Accent caution stripe ring near nose.
	bs.accent.addCylinderBetween(
		f.pt(0, 0.14, frontZ-0.28),
		f.pt(0, 0.14, frontZ-0.18),
		podR*1.035, podR*1.035, 16, false, false,
	)
	// Top mounting lug rail (for aircraft/mech underwing or shoulder hardpoint).
	bs.frame.addFrameBox(f, 0, 0.14+podR+0.05, 0.0, 0.22, 0.10, podLen*0.64)
	for _, lz := range []float64{-0.36, 0.36} {
		bs.piston.addCylinderBetween(
			f.pt(-0.14, 0.14+podR+0.06, lz),
			f.pt(0.14, 0.14+podR+0.06, lz),
			0.032, 0.032, 10, true, true,
		)
	}

	// 3. Multi-Tube Rocket Cluster (rows x cols) + Protruding Warheads.
	// Fit the rows x cols grid cleanly inside the circular pod face.
	gridSpan := podR * 1.18
	cellW := gridSpan / float64(opts.Cols)
	cellH := gridSpan / float64(opts.Rows)
	tubeR := math.Min(cellW, cellH) * 0.43

	// Recessed dark launch bulkhead plate.
	bs.tube.addCylinderBetween(f.pt(0, 0.14, frontZ-0.18), f.pt(0, 0.14, frontZ-0.12), podR*0.87, podR*0.87, 16, false, true)

	for r := range opts.Rows {
		ly := 0.14 - gridSpan*0.5 + (float64(r)+0.5)*cellH
		for c := range opts.Cols {
			lx := -gridSpan*0.5 + (float64(c)+0.5)*cellW
			pRear := f.pt(lx, ly, rearZ-0.14)
			pFront := f.pt(lx, ly, frontZ+0.05)
			bs.tube.addTubeHollowBetween(pRear, pFront, tubeR, tubeR*0.78, 12)

			stagger := (rng.Float64() - 0.5) * 0.05
			wBase := f.pt(lx, ly, frontZ+0.01+stagger)
			wLen := tubeR * 2.85
			bs.warhead.addOgiveWarhead(wBase, f.forward, tubeR*0.72, wLen, 12)
			bs.accent.addCylinderBetween(
				f.pt(lx, ly, frontZ+0.02+stagger),
				f.pt(lx, ly, frontZ+0.02+stagger+wLen*0.16),
				tubeR*0.735, tubeR*0.72, 12, false, false,
			)
		}
	}

	// 4. Rear Venturi Blast Deflector Cone & Exhaust Shroud.
	bs.frame.addCylinderBetween(
		f.pt(0, 0.14, rearZ-0.28),
		f.pt(0, 0.14, rearZ),
		podR*0.76, podR*0.98, 16, false, false,
	)
	bs.tube.addTubeHollowBetween(
		f.pt(0, 0.14, rearZ-0.32),
		f.pt(0, 0.14, rearZ-0.24),
		podR*0.78, podR*0.64, 16,
	)
	// Angled rear exhaust blast deflector fins (4 radial blast vanes).
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.frame.addFrameBox(f, ca*podR*0.68, 0.14+sa*podR*0.68, rearZ-0.26, 0.08, 0.08, 0.24)
	}

	// 5. Dual Hydraulic Elevation Pistons (yoke base -> lower pod actuator lugs).
	for _, sx := range []float64{-0.32, 0.32} {
		baseAnchor := mmslpVec3{sx, 0.30, 0.42}
		podAnchor := f.pt(sx, 0.14-podR*0.92, 0.34)
		mmslpAddHydraulicPiston(bs, baseAnchor, podAnchor, 0.052, 0.032)
	}

	// 6. Cheek-Mounted Laser Designator & Targeting Sensor Pod.
	mmslpAddTargetingSensor(bs, f, podR+0.18, 0.14, 0.18, 0.28, 0.28, 0.54, opts.Lit)
	bs.frame.addFrameBox(f, podR+0.04, 0.14, 0.18, 0.16, 0.12, 0.24)
}

// --- Style 3: Sci-Fi Vertical VLS Micro-Missile Turret ---

func mmslpBuildVLS(bs *mmslpBuffers, opts mmslpOptions, rng *rand.Rand) {
	// For VLS, -elev controls both the turret launch-cell cant angle (tilting smoothly from upright)
	// and the opening angle of the twin armored blast hatches.
	elevRad := opts.Elev * math.Pi / 180.0
	// Launch deck pitches from 55 deg (at elev=0) up to 90 deg vertical (at elev=85),
	// or directly tracks elev so higher -elev raises the launch tips higher in Y.
	deckPitchRad := (25.0 + opts.Elev*0.72) * math.Pi / 180.0

	// 1. Sloped-Armor Octagonal Sci-Fi Turret Pedestal grounded at y=0.
	bs.frame.addFrustumY(0, 0, 0.0, 0.12, 1.18, 1.14, 8, math.Pi/8, true, true)
	bs.armor.addFrustumY(0, 0, 0.12, 0.42, 1.12, 0.94, 8, math.Pi/8, true, true)
	bs.frame.addFrustumY(0, 0, 0.42, 0.54, 0.88, 0.86, 16, 0, true, true)

	// 4 Heavy armored skirt bumper blocks + recessed cooling louvers around base.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.armor.addBox(mmslpVec3{ca * 1.04, 0.14, sa * 1.04}, 0.28, 0.22, 0.28)
		bs.accent.addBox(mmslpVec3{ca * 1.12, 0.18, sa * 1.12}, 0.16, 0.05, 0.16)
	}

	// Rotating upper turret chassis.
	bs.armor.addTaperedBox(
		mmslpFrame{origin: mmslpVec3{0, 0.68, 0}, right: mmslpVec3{1, 0, 0}, up: mmslpVec3{0, 1, 0}, forward: mmslpVec3{0, 0, 1}},
		0, 0, 0, 1.54, 1.66, 1.38, 1.50, 0.28,
	)

	// Twin sloped sci-fi turret cheek housings.
	pivotY := 1.08
	pivotZ := -0.10
	for _, sx := range []float64{-1, 1} {
		bs.armor.addTaperedBox(
			mmslpFrame{origin: mmslpVec3{sx * 0.78, 0.96, pivotZ}, right: mmslpVec3{1, 0, 0}, up: mmslpVec3{0, 1, 0}, forward: mmslpVec3{0, 0, 1}},
			0, 0, 0, 0.24, 0.92, 0.18, 0.64, 0.46,
		)
		bs.piston.addCylinderBetween(
			mmslpVec3{sx * 0.66, pivotY, pivotZ},
			mmslpVec3{sx * 0.92, pivotY, pivotZ},
			0.09, 0.09, 12, true, true,
		)
	}

	// 2. Articulated Sci-Fi VLS Micro-Missile Cell Module (pitched by deckPitchRad).
	f := mmslpPitchFrame(mmslpVec3{0, pivotY, pivotZ}, deckPitchRad)
	cellBoxW := 1.24
	cellBoxH := 0.96
	cellBoxD := 0.92

	// Main armored VLS cell block.
	bs.armor.addFrameBox(f, 0, 0.0, 0.12, cellBoxW, cellBoxH, cellBoxD)
	// Sci-fi chamfered armor collar around front launch face.
	frontZ := 0.12 + cellBoxD*0.50
	rearZ := 0.12 - cellBoxD*0.50
	bs.frame.addFrameBox(f, 0, 0.0, frontZ+0.03, cellBoxW*1.04, cellBoxH*1.04, 0.07)

	// Side accent energy/caution conduit strips.
	for _, sx := range []float64{-1, 1} {
		bs.accent.addFrameBox(f, sx*(cellBoxW*0.52), 0.0, 0.12, 0.04, cellBoxH*0.76, 0.12)
	}

	// 3. VLS Micro-Missile Cells (rows x cols) + Protruding Micro-Warheads + Ready LEDs.
	usableW := cellBoxW * 0.84
	usableH := cellBoxH * 0.82
	cellW := usableW / float64(opts.Cols)
	cellH := usableH / float64(opts.Rows)
	tubeR := math.Min(cellW, cellH) * 0.40

	for r := range opts.Rows {
		ly := -usableH*0.5 + (float64(r)+0.5)*cellH
		for c := range opts.Cols {
			lx := -usableW*0.5 + (float64(c)+0.5)*cellW
			// Square armored VLS cell rim.
			bs.frame.addFrameBox(f, lx, ly, frontZ+0.07, cellW*0.88, cellH*0.88, 0.04)
			// Launch silo tube.
			bs.tube.addTubeHollowBetween(
				f.pt(lx, ly, rearZ-0.05),
				f.pt(lx, ly, frontZ+0.09),
				tubeR, tubeR*0.78, 12,
			)
			// Protruding compact sci-fi micro-missile nosecone.
			stagger := (rng.Float64() - 0.5) * 0.04
			wBase := f.pt(lx, ly, frontZ+0.05+stagger)
			wLen := tubeR * 2.25
			bs.warhead.addOgiveWarhead(wBase, f.forward, tubeR*0.68, wLen, 10)
			bs.warhead.addWarheadCanards(
				f.pt(lx, ly, frontZ+0.07+stagger+wLen*0.24),
				f.forward, tubeR*0.58, tubeR*0.26, tubeR*0.36, tubeR*0.07,
			)

			// Per-cell launch-ready micro-LED on the cell frame edge.
			if opts.Lit {
				bs.optic.addFrameBox(f, lx+cellW*0.30, ly+cellH*0.30, frontZ+0.095, cellW*0.14, cellH*0.10, 0.025)
			}
		}
	}

	// 4. Twin Hinged Armored VLS Blast-Hatch Doors (opening angle coupled to elevRad).
	hatchOpenRad := (25.0 + (opts.Elev/mmslpMaxElev)*70.0) * math.Pi / 180.0
	for _, sx := range []float64{-1, 1} {
		hingePt := f.pt(sx*(cellBoxW*0.52), 0, frontZ+0.06)
		// Rotate door panel outward around f.up axis at hingePt.
		ca, sa := math.Cos(hatchOpenRad), math.Sin(hatchOpenRad)
		doorRight := f.right.mul(ca).add(f.forward.mul(sx * sa))
		doorFwd := f.forward.mul(ca).sub(f.right.mul(sx * sa))
		doorFrame := mmslpFrame{
			origin:  hingePt,
			right:   doorRight,
			up:      f.up,
			forward: doorFwd,
		}
		doorW := cellBoxW * 0.50
		bs.armor.addFrameBox(doorFrame, -sx*doorW*0.5, 0, 0.03, doorW, cellBoxH*0.96, 0.06)
		bs.accent.addFrameBox(doorFrame, -sx*doorW*0.5, 0, 0.065, doorW*0.84, 0.05, 0.02)

		// Hatch actuator chrome piston from VLS side wall to open door.
		hatchBase := f.pt(sx*(cellBoxW*0.54), 0, frontZ-0.22)
		hatchTip := doorFrame.pt(-sx*doorW*0.42, 0, 0.02)
		mmslpAddHydraulicPiston(bs, hatchBase, hatchTip, 0.038, 0.024)
	}

	// 5. Rear Exhaust Plenum & Angled Blast Deflector Vanes.
	bs.frame.addFrameBox(f, 0, 0, rearZ-0.14, cellBoxW*0.88, cellBoxH*0.86, 0.22)
	for i := -1; i <= 1; i++ {
		bs.frame.addFrameBox(f, float64(i)*cellBoxW*0.26, 0, rearZ-0.28, 0.06, cellBoxH*0.84, 0.14)
	}

	// 6. Dual Heavy Hydraulic Elevation Pistons (turret deck -> VLS module underside).
	for _, sx := range []float64{-0.42, 0.42} {
		baseAnchor := mmslpVec3{sx, 0.80, 0.56}
		podAnchor := f.pt(sx, -cellBoxH*0.50, 0.18)
		mmslpAddHydraulicPiston(bs, baseAnchor, podAnchor, 0.062, 0.038)
	}

	// 7. Forward-Mounted Sci-Fi Phased-Array & Electro-Optical Sensor Turret Head.
	sensorFrame := mmslpPitchFrame(mmslpVec3{0, 0.96, 0.82}, elevRad*0.45)
	mmslpAddTargetingSensor(bs, sensorFrame, 0, 0.12, 0.08, 0.46, 0.28, 0.44, opts.Lit)
	bs.frame.addBox(mmslpVec3{0, 0.86, 0.78}, 0.34, 0.22, 0.34)
}

// --- Scene Assembly & GLB Export ---

func mmslpBuild(opts mmslpOptions) (*scenemodel.Built, mmslpReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	var bs mmslpBuffers

	switch opts.Style {
	case mmslpStyleSAM:
		mmslpBuildSAM(&bs, opts, rng)
	case mmslpStyleRocket:
		mmslpBuildRocket(&bs, opts, rng)
	case mmslpStyleVLS:
		mmslpBuildVLS(&bs, opts, rng)
	default:
		return nil, mmslpReport{}, fmt.Errorf("gen mesh missilepod: unsupported style %q", opts.Style)
	}

	// Compute canonical bounding box, scale accurately to requested (Width, Height, Depth), and ground at y=0.
	var cMin, cMax [3]float64
	hasCanonical := false
	for _, buf := range bs.allBufs() {
		for _, v := range buf.positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasCanonical {
				cMin, cMax = pt, pt
				hasCanonical = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < cMin[axis] {
					cMin[axis] = pt[axis]
				}
				if pt[axis] > cMax[axis] {
					cMax[axis] = pt[axis]
				}
			}
		}
	}
	natW := cMax[0] - cMin[0]
	natH := cMax[1] - cMin[1]
	natD := cMax[2] - cMin[2]
	if natW < mmslpEps || natH < mmslpEps || natD < mmslpEps {
		return nil, mmslpReport{}, fmt.Errorf("gen mesh missilepod: degenerate canonical bounds")
	}

	sx := opts.Width / natW
	sy := opts.Height / natH
	sz := opts.Depth / natD
	for _, buf := range bs.allBufs() {
		buf.scaleNonUniformAndGround(sx, sy, sz, cMin[1])
	}

	pal := mmslpMaterialPalette(opts.Material)
	armorMat := scenemodel.Material{
		Name:      "missilepod_armor",
		BaseColor: mmslpSRGBToLinear(pal.armorRGB, 1.0),
		Metallic:  pal.armorMetal,
		Roughness: pal.armorRough,
	}
	frameMat := scenemodel.Material{
		Name:      "missilepod_frame",
		BaseColor: mmslpSRGBToLinear(pal.frameRGB, 1.0),
		Metallic:  pal.frameMetal,
		Roughness: pal.frameRough,
	}
	tubeMat := scenemodel.Material{
		Name:      "missilepod_tube",
		BaseColor: mmslpSRGBToLinear(pal.tubeRGB, 1.0),
		Metallic:  0.48,
		Roughness: 0.72,
	}
	pistonMat := scenemodel.Material{
		Name:      "missilepod_piston",
		BaseColor: mmslpSRGBToLinear([3]float64{0.84, 0.86, 0.89}, 1.0),
		Metallic:  0.94,
		Roughness: 0.16,
	}
	warheadMat := scenemodel.Material{
		Name:      "missilepod_warhead",
		BaseColor: mmslpSRGBToLinear(pal.warheadRGB, 1.0),
		Metallic:  0.22,
		Roughness: 0.36,
	}
	accentMat := scenemodel.Material{
		Name:      "missilepod_accent",
		BaseColor: mmslpSRGBToLinear(pal.accentRGB, 1.0),
		Metallic:  0.30,
		Roughness: 0.44,
	}
	sensorMat := scenemodel.Material{
		Name:      "missilepod_sensor",
		BaseColor: mmslpSRGBToLinear([3]float64{0.05, 0.08, 0.14}, 1.0),
		Metallic:  0.22,
		Roughness: 0.08,
	}
	opticMat := scenemodel.Material{
		Name:      "missilepod_optic",
		BaseColor: mmslpSRGBToLinear(pal.opticRGB, 1.0),
		Emissive:  math3d.Vec3{X: float32(pal.opticEmiss[0]), Y: float32(pal.opticEmiss[1]), Z: float32(pal.opticEmiss[2])},
		Metallic:  0.05,
		Roughness: 0.18,
	}

	type mmslpPartSpec struct {
		buf *mmslpMeshBuf
		mat scenemodel.Material
	}
	candidates := []mmslpPartSpec{
		{&bs.armor, armorMat},
		{&bs.frame, frameMat},
		{&bs.tube, tubeMat},
		{&bs.piston, pistonMat},
		{&bs.warhead, warheadMat},
		{&bs.accent, accentMat},
		{&bs.sensor, sensorMat},
		{&bs.optic, opticMat},
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	hasEmissive := false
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
		if c.mat.Emissive.X > 0 || c.mat.Emissive.Y > 0 || c.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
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
		bMin[axis] = mmslpCleanZero(bMin[axis])
		bMax[axis] = mmslpCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("missilepod_" + opts.Style)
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

	rep := mmslpReport{
		Style:       opts.Style,
		Width:       mmslpCleanZero(opts.Width),
		Depth:       mmslpCleanZero(opts.Depth),
		Height:      mmslpCleanZero(opts.Height),
		Elev:        mmslpCleanZero(opts.Elev),
		Rows:        opts.Rows,
		Cols:        opts.Cols,
		Tubes:       opts.Rows * opts.Cols,
		Material:    opts.Material,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mmslpWriteGLB(outPath string, opts mmslpOptions) (mmslpReport, error) {
	built, rep, err := mmslpBuild(opts)
	if err != nil {
		return mmslpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmslpReport{}, fmt.Errorf("gen mesh missilepod: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmslpReport{}, fmt.Errorf("gen mesh missilepod: mkdir: %w", err)
	}
	if err := mmslpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmslpReport{}, fmt.Errorf("gen mesh missilepod: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmslpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmissilepod-*.tmp")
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
