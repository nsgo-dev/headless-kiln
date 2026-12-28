package meshli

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
	mlshDefaultStyle = "lightship"
	mlshDefaultLit   = true
	mlshDefaultSeed  = int64(1)
)

var MeshlightshipCommand = &clikit.Command{
	Name:    "meshlightship",
	Summary: "Generate procedural coast-guard lightship, harbor tugboat, and coastal research vessel GLBs",
	Define:  mlshDefine,
}

type mlshOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mlshReport struct {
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

type mlshResult struct {
	clikit.Result
	mlshReport
}

type mlshStyleSpec struct {
	defaultWidth  float64
	defaultDepth  float64
	defaultHeight float64
}

func mlshStyleSpecFor(style string) (mlshStyleSpec, bool) {
	switch style {
	case "lightship":
		return mlshStyleSpec{defaultWidth: 9.0, defaultDepth: 34.0, defaultHeight: 19.5}, true
	case "tugboat":
		return mlshStyleSpec{defaultWidth: 8.4, defaultDepth: 22.0, defaultHeight: 12.5}, true
	case "research":
		return mlshStyleSpec{defaultWidth: 11.0, defaultDepth: 40.0, defaultHeight: 18.0}, true
	default:
		return mlshStyleSpec{}, false
	}
}

func mlshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mlshDefaultStyle, "vessel `style`: lightship, tugboat, or research; kiln gen mesh tugboat is the full version of tugboat")
	fs.Float64Var(&width, "width", 0, "hull beam `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall vessel length/`depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall vessel `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", mlshDefaultLit, "enable emissive Fresnel beacon, navigation lights, and glowing cabin windows")
	fs.Int64Var(&seed, "seed", mlshDefaultSeed, "deterministic PRNG `seed` for subtle deck and mast variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lightship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lightship needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mlshStyleSpecFor(style); !ok {
			return clikit.Usagef("-style must be lightship, tugboat, or research, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mlshOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		built, rep, err := mlshBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh lightship: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh lightship: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh lightship: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mlshResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlightship"},
			mlshReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mlshRNG is a deterministic xorshift64* PRNG.
type mlshRNG struct {
	state uint64
}

func mlshNewRNG(seed int64) *mlshRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlshRNG{state: s}
}

func (r *mlshRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mlshRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mlshRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mlshVec3 struct {
	x, y, z float64
}

func mlshV(x, y, z float64) mlshVec3 {
	return mlshVec3{x: x, y: y, z: z}
}

func (v mlshVec3) add(o mlshVec3) mlshVec3 {
	return mlshVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mlshVec3) sub(o mlshVec3) mlshVec3 {
	return mlshVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mlshVec3) scale(s float64) mlshVec3 {
	return mlshVec3{v.x * s, v.y * s, v.z * s}
}

func (v mlshVec3) cross(o mlshVec3) mlshVec3 {
	return mlshVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mlshVec3) dot(o mlshVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mlshVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mlshVec3) norm() mlshVec3 {
	l := v.length()
	if l < 1e-12 {
		return mlshVec3{0, 1, 0}
	}
	return mlshVec3{v.x / l, v.y / l, v.z / l}
}

type mlshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mlshBuf) addVert(p, n mlshVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mlshBuf) addTri(p0, p1, p2 mlshVec3) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	c := e1.cross(e2)
	if c.length() < 1e-10 {
		return
	}
	n := c.norm()
	uAxis := e1.norm()
	vAxis := n.cross(uAxis).norm()
	i0 := b.addVert(p0, n, 0, 0)
	i1 := b.addVert(p1, n, e1.length()*0.25, 0)
	i2 := b.addVert(p2, n, e2.dot(uAxis)*0.25, e2.dot(vAxis)*0.25)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mlshBuf) addQuad(p0, p1, p2, p3 mlshVec3) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	c := e1.cross(e2)
	if c.length() < 1e-10 {
		c = p2.sub(p0).cross(p3.sub(p0))
		if c.length() < 1e-10 {
			return
		}
	}
	n := c.norm()
	w := e1.length() * 0.25
	h := p3.sub(p0).length() * 0.25
	i0 := b.addVert(p0, n, 0, 0)
	i1 := b.addVert(p1, n, w, 0)
	i2 := b.addVert(p2, n, w, h)
	i3 := b.addVert(p3, n, 0, h)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mlshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.addQuad(mlshV(x0, y0, z1), mlshV(x1, y0, z1), mlshV(x1, y1, z1), mlshV(x0, y1, z1))
	// -Z back
	b.addQuad(mlshV(x1, y0, z0), mlshV(x0, y0, z0), mlshV(x0, y1, z0), mlshV(x1, y1, z0))
	// +X right
	b.addQuad(mlshV(x1, y0, z1), mlshV(x1, y0, z0), mlshV(x1, y1, z0), mlshV(x1, y1, z1))
	// -X left
	b.addQuad(mlshV(x0, y0, z0), mlshV(x0, y0, z1), mlshV(x0, y1, z1), mlshV(x0, y1, z0))
	// +Y top
	b.addQuad(mlshV(x0, y1, z1), mlshV(x1, y1, z1), mlshV(x1, y1, z0), mlshV(x0, y1, z0))
	// -Y bottom
	b.addQuad(mlshV(x0, y0, z0), mlshV(x1, y0, z0), mlshV(x1, y0, z1), mlshV(x0, y0, z1))
}

// addPrism adds a tapered rectangular frustum centered at (cx, y0..y0+h, cz).
func (b *mlshBuf) addPrism(cx, y0, cz, sxBot, szBot, sxTop, szTop, h float64) {
	y1 := y0 + h
	bx0, bx1 := cx-sxBot*0.5, cx+sxBot*0.5
	bz0, bz1 := cz-szBot*0.5, cz+szBot*0.5
	tx0, tx1 := cx-sxTop*0.5, cx+sxTop*0.5
	tz0, tz1 := cz-szTop*0.5, cz+szTop*0.5

	// +Z
	b.addQuad(mlshV(bx0, y0, bz1), mlshV(bx1, y0, bz1), mlshV(tx1, y1, tz1), mlshV(tx0, y1, tz1))
	// -Z
	b.addQuad(mlshV(bx1, y0, bz0), mlshV(bx0, y0, bz0), mlshV(tx0, y1, tz0), mlshV(tx1, y1, tz0))
	// +X
	b.addQuad(mlshV(bx1, y0, bz1), mlshV(bx1, y0, bz0), mlshV(tx1, y1, tz0), mlshV(tx1, y1, tz1))
	// -X
	b.addQuad(mlshV(bx0, y0, bz0), mlshV(bx0, y0, bz1), mlshV(tx0, y1, tz1), mlshV(tx0, y1, tz0))
	// +Y
	b.addQuad(mlshV(tx0, y1, tz1), mlshV(tx1, y1, tz1), mlshV(tx1, y1, tz0), mlshV(tx0, y1, tz0))
	// -Y
	b.addQuad(mlshV(bx0, y0, bz0), mlshV(bx1, y0, bz0), mlshV(bx1, y0, bz1), mlshV(bx0, y0, bz1))
}

func mlshBasis(axis mlshVec3) (mlshVec3, mlshVec3) {
	up := mlshV(0, 1, 0)
	if math.Abs(axis.dot(up)) > 0.95 {
		up = mlshV(1, 0, 0)
	}
	u := up.cross(axis).norm()
	v := axis.cross(u).norm()
	return u, v
}

// addBeam adds a rectangular strut from p0 to p1 with cross-section w x h.
func (b *mlshBuf) addBeam(p0, p1 mlshVec3, w, h float64) {
	d := p1.sub(p0)
	if d.length() < 1e-6 {
		return
	}
	axis := d.norm()
	u, v := mlshBasis(axis)
	hu := u.scale(w * 0.5)
	hv := v.scale(h * 0.5)

	c0 := [4]mlshVec3{
		p0.sub(hu).sub(hv),
		p0.add(hu).sub(hv),
		p0.add(hu).add(hv),
		p0.sub(hu).add(hv),
	}
	c1 := [4]mlshVec3{
		p1.sub(hu).sub(hv),
		p1.add(hu).sub(hv),
		p1.add(hu).add(hv),
		p1.sub(hu).add(hv),
	}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		b.addQuad(c0[i], c0[ni], c1[ni], c1[i])
	}
	b.addQuad(c0[3], c0[2], c0[1], c0[0])
	b.addQuad(c1[0], c1[1], c1[2], c1[3])
}

// addCylinder adds a smooth tapered cylinder or cone from p0 (radius r0) to p1 (radius r1).
func (b *mlshBuf) addCylinder(p0, p1 mlshVec3, r0, r1 float64, segs int, capBot, capTop bool) {
	d := p1.sub(p0)
	length := d.length()
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := d.norm()
	u, v := mlshBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]mlshVec3, segs)
	ring1 := make([]mlshVec3, segs)
	norms := make([]mlshVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(rad.scale(r0))
		ring1[i] = p1.add(rad.scale(r1))
		norms[i] = rad.add(axis.scale(slope)).norm()
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		if r0 > 1e-6 && r1 > 1e-6 {
			i0 := b.addVert(ring0[i], norms[i], u0, 0)
			i1 := b.addVert(ring0[ni], norms[ni], u1, 0)
			i2 := b.addVert(ring1[ni], norms[ni], u1, length*0.25)
			i3 := b.addVert(ring1[i], norms[i], u0, length*0.25)
			b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-6 {
			i0 := b.addVert(ring0[i], norms[i], u0, 0)
			i1 := b.addVert(ring0[ni], norms[ni], u1, 0)
			i2 := b.addVert(p1, norms[i].add(norms[ni]).norm(), (u0+u1)*0.5, length*0.25)
			b.indices = append(b.indices, i0, i1, i2)
		} else if r1 > 1e-6 {
			i0 := b.addVert(p0, norms[i].add(norms[ni]).norm(), (u0+u1)*0.5, 0)
			i1 := b.addVert(ring1[ni], norms[ni], u1, length*0.25)
			i2 := b.addVert(ring1[i], norms[i], u0, length*0.25)
			b.indices = append(b.indices, i0, i1, i2)
		}
	}

	if capBot && r0 > 1e-6 {
		nBot := axis.scale(-1)
		cIdx := b.addVert(p0, nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(ni) / float64(segs)
			v0 := b.addVert(ring0[i], nBot, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := b.addVert(ring0[ni], nBot, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			b.indices = append(b.indices, cIdx, v1, v0)
		}
	}
	if capTop && r1 > 1e-6 {
		nTop := axis
		cIdx := b.addVert(p1, nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(ni) / float64(segs)
			v0 := b.addVert(ring1[i], nTop, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := b.addVert(ring1[ni], nTop, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			b.indices = append(b.indices, cIdx, v0, v1)
		}
	}
}

// addTorus adds a smooth torus centered at center, lying in the plane perpendicular to axis.
func (b *mlshBuf) addTorus(center, axis mlshVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 5 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := axis.norm()
	u, v := mlshBasis(ax)

	grid := make([][]uint32, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(radDir.scale(majorR))

		grid[i] = make([]uint32, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radDir.scale(cp).add(ax.scale(sp)).norm()
			p := ringCenter.add(n.scale(minorR))
			grid[i][j] = b.addVert(p, n, float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			b.indices = append(b.indices,
				grid[i][j], grid[ni][j], grid[ni][nj],
				grid[i][j], grid[ni][nj], grid[i][nj],
			)
		}
	}
}

// addSphere adds a smooth UV ellipsoid.
func (b *mlshBuf) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			n := mlshV(nx/rx, ny/ry, nz/rz).norm()
			grid[r][s] = b.addVert(mlshV(px, py, pz), n, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := grid[r][s]
			i1 := grid[r+1][s]
			i2 := grid[r+1][s+1]
			i3 := grid[r][s+1]
			if r > 0 {
				b.indices = append(b.indices, i0, i3, i1)
			}
			if r < rings-1 {
				b.indices = append(b.indices, i1, i3, i2)
			}
		}
	}
}

// mlshGeom holds all PBR material buffers for a vessel.
type mlshGeom struct {
	hullPrimary    mlshBuf
	hullLower      mlshBuf
	superstructure mlshBuf
	deck           mlshBuf
	rubber         mlshBuf
	metal          mlshBuf
	accent         mlshBuf
	glass          mlshBuf
	beacon         mlshBuf
	navRed         mlshBuf
	navGreen       mlshBuf
}

func (g *mlshGeom) allBufs() []*mlshBuf {
	return []*mlshBuf{
		&g.hullPrimary,
		&g.hullLower,
		&g.superstructure,
		&g.deck,
		&g.rubber,
		&g.metal,
		&g.accent,
		&g.glass,
		&g.beacon,
		&g.navRed,
		&g.navGreen,
	}
}

// mlshHullParams defines a lofted multi-station ship hull along Z (-halfLen..+halfLen).
type mlshHullParams struct {
	length       float64
	beam         float64
	draft        float64 // waterline Y above keel (y=0)
	freeboard    float64 // main deck Y above waterline at midships
	bulwarkH     float64 // bulwark wall height above main deck
	bowSheer     float64 // extra sheer rise at bow
	sternSheer   float64 // extra sheer rise at stern
	bowSharpness float64 // power curve for bow taper (higher = fuller bow)
	sternWidth   float64 // transom width ratio at stern (0..1)
	flare        float64 // outward flare at upper hull near bow
	stations     int
}

// mlshHullStation returns half-beam, keelY, waterlineY, deckY, bulwarkY at normalized u in [0, 1] (0=stern, 1=bow).
func mlshEvalHullStation(p mlshHullParams, u float64) (halfBeam, keelY, wlY, deckY, bulwarkY, bowFlare float64) {
	// Longitudinal beam profile: transom at u=0, full midships, tapered bow at u=1.
	var beamFactor float64
	if u < 0.28 {
		t := u / 0.28
		s := t * t * (3 - 2*t)
		beamFactor = p.sternWidth + (1.0-p.sternWidth)*s
	} else if u < 0.65 {
		beamFactor = 1.0
	} else {
		t := (u - 0.65) / 0.35
		beamFactor = math.Pow(math.Max(0, 1.0-t), p.bowSharpness)
	}
	halfBeam = p.beam * 0.5 * beamFactor

	// Keel rises slightly at stern and sharply at bow stem.
	keelY = 0.0
	if u < 0.14 {
		t := (0.14 - u) / 0.14
		keelY = p.draft * 0.38 * t * t
	} else if u > 0.86 {
		t := (u - 0.86) / 0.14
		keelY = p.draft * 0.65 * t * t
	}

	// Sheer line rises toward bow and gently at stern.
	sheer := 0.0
	if u > 0.5 {
		t := (u - 0.5) / 0.5
		sheer = p.bowSheer * t * t
	} else {
		t := (0.5 - u) / 0.5
		sheer = p.sternSheer * t * t
	}

	wlY = p.draft
	if wlY < keelY+0.12 {
		wlY = keelY + 0.12
	}
	deckY = p.draft + p.freeboard + sheer
	bulwarkY = deckY + p.bulwarkH

	// Bow flare increases toward the bow.
	if u > 0.55 {
		t := (u - 0.55) / 0.45
		bowFlare = p.flare * t * (1.0 - 0.25*t)
	}
	return halfBeam, keelY, wlY, deckY, bulwarkY, bowFlare
}

// mlshBuildLoftedHull generates the lower anti-fouling hull, upper marine-enamel hull,
// flared bulwark, sheer rubbing strake, and watertight main deck.
func mlshBuildLoftedHull(g *mlshGeom, p mlshHullParams) {
	n := p.stations
	if n < 12 {
		n = 12
	}
	halfL := p.length * 0.5

	type ring struct {
		z        float64
		keel     mlshVec3
		bilgeR   mlshVec3
		wlR      mlshVec3
		deckR    mlshVec3
		bulwarkR mlshVec3
		bilgeL   mlshVec3
		wlL      mlshVec3
		deckL    mlshVec3
		bulwarkL mlshVec3
	}

	rings := make([]ring, n+1)
	for i := 0; i <= n; i++ {
		u := float64(i) / float64(n)
		z := -halfL + u*p.length
		hb, ky, wy, dy, by, fl := mlshEvalHullStation(p, u)

		bilgeX := hb * 0.78
		bilgeY := ky + (wy-ky)*0.32
		wlX := hb * 0.96
		deckX := hb + fl*0.65
		bulX := hb + fl

		rings[i] = ring{
			z:        z,
			keel:     mlshV(0, ky, z),
			bilgeR:   mlshV(bilgeX, bilgeY, z),
			wlR:      mlshV(wlX, wy, z),
			deckR:    mlshV(deckX, dy, z),
			bulwarkR: mlshV(bulX, by, z),
			bilgeL:   mlshV(-bilgeX, bilgeY, z),
			wlL:      mlshV(-wlX, wy, z),
			deckL:    mlshV(-deckX, dy, z),
			bulwarkL: mlshV(-bulX, by, z),
		}
	}

	bulThick := math.Max(0.14, p.beam*0.022)

	for i := 0; i < n; i++ {
		r0 := rings[i]
		r1 := rings[i+1]

		// Starboard (+X) lower anti-fouling hull (keel -> bilge -> waterline).
		g.hullLower.addQuad(r0.keel, r0.bilgeR, r1.bilgeR, r1.keel)
		g.hullLower.addQuad(r0.bilgeR, r0.wlR, r1.wlR, r1.bilgeR)

		// Port (-X) lower anti-fouling hull.
		g.hullLower.addQuad(r1.keel, r1.bilgeL, r0.bilgeL, r0.keel)
		g.hullLower.addQuad(r1.bilgeL, r1.wlL, r0.wlL, r0.bilgeL)

		// Starboard (+X) upper marine enamel hull (waterline -> deck -> bulwark).
		g.hullPrimary.addQuad(r0.wlR, r0.deckR, r1.deckR, r1.wlR)
		g.hullPrimary.addQuad(r0.deckR, r0.bulwarkR, r1.bulwarkR, r1.deckR)

		// Port (-X) upper marine enamel hull.
		g.hullPrimary.addQuad(r1.wlL, r1.deckL, r0.deckL, r0.wlL)
		g.hullPrimary.addQuad(r1.deckL, r1.bulwarkL, r0.bulwarkL, r0.deckL)

		// Bulwark cap rail and inner wall.
		inR0 := mlshV(math.Max(0, r0.bulwarkR.x-bulThick), r0.bulwarkR.y, r0.z)
		inR1 := mlshV(math.Max(0, r1.bulwarkR.x-bulThick), r1.bulwarkR.y, r1.z)
		inDR0 := mlshV(math.Max(0, r0.deckR.x-bulThick), r0.deckR.y, r0.z)
		inDR1 := mlshV(math.Max(0, r1.deckR.x-bulThick), r1.deckR.y, r1.z)

		inL0 := mlshV(-math.Max(0, -r0.bulwarkL.x-bulThick), r0.bulwarkL.y, r0.z)
		inL1 := mlshV(-math.Max(0, -r1.bulwarkL.x-bulThick), r1.bulwarkL.y, r1.z)
		inDL0 := mlshV(-math.Max(0, -r0.deckL.x-bulThick), r0.deckL.y, r0.z)
		inDL1 := mlshV(-math.Max(0, -r1.deckL.x-bulThick), r1.deckL.y, r1.z)

		// Top cap rail on bulwark.
		g.accent.addQuad(r0.bulwarkR, inR0, inR1, r1.bulwarkR)
		g.accent.addQuad(inL0, r0.bulwarkL, r1.bulwarkL, inL1)

		// Inner bulwark walls.
		g.superstructure.addQuad(inR0, inDR0, inDR1, inR1)
		g.superstructure.addQuad(inDL0, inL0, inL1, inDL1)

		// Main weather deck surface.
		g.deck.addQuad(inDL0, inDL1, inDR1, inDR0)
	}

	// Stern transom closure (u = 0, facing -Z).
	rs := rings[0]
	g.hullLower.addQuad(rs.bilgeL, rs.keel, rs.wlL, rs.wlL) // degenerate-safe handled below
	g.hullLower.addTri(rs.keel, rs.bilgeL, rs.wlL)
	g.hullLower.addTri(rs.keel, rs.wlR, rs.bilgeR)
	g.hullLower.addTri(rs.keel, rs.wlL, rs.wlR)
	g.hullPrimary.addQuad(rs.wlR, rs.wlL, rs.deckL, rs.deckR)
	g.hullPrimary.addQuad(rs.deckR, rs.deckL, rs.bulwarkL, rs.bulwarkR)

	// Stern bulwark inner transom cap.
	inSternL := mlshV(rs.bulwarkL.x+bulThick, rs.bulwarkL.y, rs.z+bulThick)
	inSternR := mlshV(rs.bulwarkR.x-bulThick, rs.bulwarkR.y, rs.z+bulThick)
	inSternDL := mlshV(rs.deckL.x+bulThick, rs.deckL.y, rs.z+bulThick)
	inSternDR := mlshV(rs.deckR.x-bulThick, rs.deckR.y, rs.z+bulThick)
	g.accent.addQuad(rs.bulwarkR, rs.bulwarkL, inSternL, inSternR)
	g.superstructure.addQuad(inSternL, inSternDL, inSternDR, inSternR)

	// White sheer rubbing strake along upper hull side.
	for i := 0; i < n; i++ {
		r0, r1 := rings[i], rings[i+1]
		y0 := r0.deckR.y - 0.12
		y1 := r1.deckR.y - 0.12
		pR0 := mlshV(r0.deckR.x+0.06, y0, r0.z)
		pR1 := mlshV(r1.deckR.x+0.06, y1, r1.z)
		pL0 := mlshV(r0.deckL.x-0.06, y0, r0.z)
		pL1 := mlshV(r1.deckL.x-0.06, y1, r1.z)
		g.accent.addBeam(pR0, pR1, 0.12, 0.18)
		g.accent.addBeam(pL0, pL1, 0.12, 0.18)
	}
}

// mlshAddRailing adds a perimeter handrail with stanchions between p0 and p1.
func mlshAddRailing(buf *mlshBuf, p0, p1 mlshVec3, height float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	top0 := mlshV(p0.x, p0.y+height, p0.z)
	top1 := mlshV(p1.x, p1.y+height, p1.z)
	mid0 := mlshV(p0.x, p0.y+height*0.5, p0.z)
	mid1 := mlshV(p1.x, p1.y+height*0.5, p1.z)
	buf.addBeam(top0, top1, 0.055, 0.055)
	buf.addBeam(mid0, mid1, 0.035, 0.035)
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		base := p0.add(p1.sub(p0).scale(t))
		top := mlshV(base.x, base.y+height, base.z)
		buf.addBeam(base, top, 0.045, 0.045)
	}
}

// mlshAddBollardPair adds a twin-post marine mooring bitt on deck.
func mlshAddBollardPair(buf *mlshBuf, cx, y, cz float64) {
	buf.addBox(cx, y+0.05, cz, 0.9, 0.10, 0.42)
	buf.addCylinder(mlshV(cx-0.25, y+0.10, cz), mlshV(cx-0.25, y+0.52, cz), 0.11, 0.11, 10, false, true)
	buf.addCylinder(mlshV(cx-0.25, y+0.52, cz), mlshV(cx-0.25, y+0.58, cz), 0.14, 0.13, 10, true, true)
	buf.addCylinder(mlshV(cx+0.25, y+0.10, cz), mlshV(cx+0.25, y+0.52, cz), 0.11, 0.11, 10, false, true)
	buf.addCylinder(mlshV(cx+0.25, y+0.52, cz), mlshV(cx+0.25, y+0.58, cz), 0.14, 0.13, 10, true, true)
}

// mlshAddLifeboatWithDavits adds a hanging ship's lifeboat with twin curved steel davits.
func mlshAddLifeboatWithDavits(g *mlshGeom, side float64, deckX, deckY, cz float64) {
	// Twin curved davit arms at z = cz +/- 1.5
	for _, dz := range []float64{-1.45, 1.45} {
		z := cz + dz
		p0 := mlshV(side*(deckX-0.35), deckY, z)
		p1 := mlshV(side*(deckX-0.22), deckY+1.55, z)
		p2 := mlshV(side*(deckX+0.55), deckY+2.15, z)
		g.metal.addBeam(p0, p1, 0.12, 0.12)
		g.metal.addBeam(p1, p2, 0.11, 0.11)
		// Fall cable
		g.metal.addCylinder(p2, mlshV(side*(deckX+0.55), deckY+1.35, z), 0.025, 0.025, 6, false, false)
	}
	// Lifeboat hull (elongated ellipsoid + orange gunwale cover)
	bx := side * (deckX + 0.55)
	by := deckY + 1.05
	g.superstructure.addSphere(bx, by, cz, 0.62, 0.42, 1.95, 8, 12)
	g.accent.addBox(bx, by+0.24, cz, 1.05, 0.16, 2.75)
}

// mlshAddCowlVent adds a classic marine deck cowl ventilator.
func mlshAddCowlVent(g *mlshGeom, x, y, z, yaw float64) {
	g.superstructure.addCylinder(mlshV(x, y, z), mlshV(x, y+1.15, z), 0.18, 0.21, 10, false, true)
	dx, dz := math.Sin(yaw)*0.22, math.Cos(yaw)*0.22
	g.superstructure.addSphere(x+dx*0.35, y+1.25, z+dz*0.35, 0.28, 0.28, 0.28, 8, 10)
	g.hullPrimary.addCylinder(
		mlshV(x+dx*0.3, y+1.28, z+dz*0.3),
		mlshV(x+dx*1.4, y+1.34, z+dz*1.4),
		0.22, 0.32, 10, true, true,
	)
}

// mlshBuildLightship constructs the classic crimson-red Coast Guard floating lightship vessel.
func mlshBuildLightship(g *mlshGeom, rng *mlshRNG) {
	hp := mlshHullParams{
		length:       34.0,
		beam:         9.0,
		draft:        2.4,
		freeboard:    2.2,
		bulwarkH:     0.95,
		bowSheer:     1.35,
		sternSheer:   0.55,
		bowSharpness: 0.72,
		sternWidth:   0.52,
		flare:        0.55,
		stations:     22,
	}
	mlshBuildLoftedHull(g, hp)

	// Main deck height at midships: 4.6 m.
	midDeckY := hp.draft + hp.freeboard

	// Bow anchor hawsepipes, bower anchors, windlass capstan, and mooring bollards.
	_, _, _, bowDeckY, _, _ := mlshEvalHullStation(hp, 0.86)
	for _, side := range []float64{-1, 1} {
		hb, _, _, dy, _, fl := mlshEvalHullStation(hp, 0.88)
		hx := side * (hb + fl*0.45)
		hz := -hp.length*0.5 + 0.88*hp.length
		// Hawsepipe flange collar on flared bow cheek
		g.metal.addTorus(mlshV(hx, dy-0.45, hz), mlshV(side*0.85, 0.2, 0.5), 0.34, 0.08, 12, 8)
		// Stockless bower anchor tucked against hawsepipe
		g.metal.addBeam(mlshV(hx+side*0.08, dy-0.55, hz), mlshV(hx+side*0.16, dy-1.35, hz-0.15), 0.16, 0.16)
		g.metal.addBox(hx+side*0.18, dy-1.35, hz-0.15, 0.22, 0.45, 0.62)
	}
	// Foredeck anchor windlass & mooring bollards
	g.metal.addBox(0, bowDeckY+0.42, 11.2, 1.9, 0.78, 1.2)
	g.metal.addCylinder(mlshV(-1.15, bowDeckY+0.55, 11.2), mlshV(1.15, bowDeckY+0.55, 11.2), 0.36, 0.36, 12, true, true)
	g.metal.addCylinder(mlshV(0, bowDeckY, 13.0), mlshV(0, bowDeckY+0.95, 13.0), 0.38, 0.32, 12, false, true)
	mlshAddBollardPair(&g.metal, -2.1, bowDeckY-0.18, 9.5)
	mlshAddBollardPair(&g.metal, 2.1, bowDeckY-0.18, 9.5)
	mlshAddBollardPair(&g.metal, -2.3, midDeckY+0.22, -13.2)
	mlshAddBollardPair(&g.metal, 2.3, midDeckY+0.22, -13.2)

	// Main white superstructure deckhouse (lower tier).
	houseY0 := midDeckY
	houseH := 2.65
	houseW := 5.6
	houseZ0, houseZ1 := -10.5, 6.2
	houseLen := houseZ1 - houseZ0
	houseCZ := (houseZ0 + houseZ1) * 0.5
	g.superstructure.addBox(0, houseY0+houseH*0.5, houseCZ, houseW, houseH, houseLen)
	// Roof deck trim
	g.deck.addBox(0, houseY0+houseH+0.08, houseCZ, houseW+0.3, 0.16, houseLen+0.3)

	// Porthole windows along both sides of lower deckhouse.
	for _, side := range []float64{-1, 1} {
		px := side * (houseW*0.5 + 0.03)
		for i := 0; i < 6; i++ {
			pz := houseZ0 + 1.6 + float64(i)*2.6
			py := houseY0 + 1.55
			g.metal.addTorus(mlshV(px, py, pz), mlshV(side, 0, 0), 0.30, 0.055, 12, 6)
			g.glass.addCylinder(mlshV(px-side*0.02, py, pz), mlshV(px+side*0.04, py, pz), 0.26, 0.26, 12, true, true)
		}
	}

	// Upper wheelhouse / bridge (forward section of superstructure).
	bridgeY0 := houseY0 + houseH + 0.16
	bridgeH := 2.45
	bridgeW := 4.8
	bridgeLen := 5.4
	bridgeCZ := 3.1
	g.superstructure.addPrism(0, bridgeY0, bridgeCZ, bridgeW, bridgeLen, bridgeW*0.94, bridgeLen*0.92, bridgeH)
	// Bridge roof & overhanging sun visor eyebrow.
	bridgeTopY := bridgeY0 + bridgeH
	g.superstructure.addBox(0, bridgeTopY+0.12, bridgeCZ+0.18, bridgeW+0.55, 0.24, bridgeLen+0.75)

	// Forward & side bridge windows.
	g.glass.addBox(0, bridgeY0+1.52, bridgeCZ+bridgeLen*0.48, bridgeW*0.78, 0.88, 0.16)
	for _, side := range []float64{-1, 1} {
		g.glass.addBox(side*(bridgeW*0.48), bridgeY0+1.52, bridgeCZ+0.4, 0.16, 0.85, 2.8)
	}
	// Window mullions
	for _, mx := range []float64{-1.2, 0.0, 1.2} {
		g.superstructure.addBox(mx, bridgeY0+1.52, bridgeCZ+bridgeLen*0.49, 0.12, 0.94, 0.18)
	}

	// Bridge wings with port (red) and starboard (green) sidelight boxes + lifebuoy rings.
	for _, side := range []float64{-1, 1} {
		wx := side * (bridgeW*0.5 + 0.85)
		g.superstructure.addBox(wx, bridgeY0+0.55, bridgeCZ+0.8, 1.75, 1.10, 1.8)
		g.deck.addBox(wx, bridgeY0+0.08, bridgeCZ+0.8, 1.75, 0.16, 1.8)
		// Sidelight housing & emissive lens
		lx := side * (bridgeW*0.5 + 1.65)
		ly := bridgeY0 + 1.28
		lz := bridgeCZ + 1.45
		g.metal.addBox(lx, ly, lz, 0.24, 0.34, 0.42)
		if side < 0 {
			g.navRed.addSphere(lx-0.06, ly, lz+0.16, 0.12, 0.12, 0.12, 6, 8)
		} else {
			g.navGreen.addSphere(lx+0.06, ly, lz+0.16, 0.12, 0.12, 0.12, 6, 8)
		}
		// Lifebuoy ring on wing front
		g.accent.addTorus(mlshV(wx, bridgeY0+0.62, bridgeCZ+1.74), mlshV(0, 0, 1), 0.36, 0.09, 12, 8)
	}

	// Upper superstructure perimeter railings.
	railY := houseY0 + houseH + 0.16
	mlshAddRailing(&g.metal, mlshV(-houseW*0.5, railY, houseZ0), mlshV(-houseW*0.5, railY, bridgeCZ-bridgeLen*0.5), 0.95, 5)
	mlshAddRailing(&g.metal, mlshV(houseW*0.5, railY, houseZ0), mlshV(houseW*0.5, railY, bridgeCZ-bridgeLen*0.5), 0.95, 5)
	mlshAddRailing(&g.metal, mlshV(-houseW*0.5, railY, houseZ0), mlshV(houseW*0.5, railY, houseZ0), 0.95, 4)

	// Tall central four-legged steel lattice beacon tower rising amidships (z = -1.6).
	towerCZ := -1.6
	towerY0 := railY
	towerH := 8.8
	towerTopY := towerY0 + towerH
	baseHalf := 1.45
	topHalf := 0.85

	legsBot := [4]mlshVec3{
		mlshV(-baseHalf, towerY0, towerCZ-baseHalf),
		mlshV(baseHalf, towerY0, towerCZ-baseHalf),
		mlshV(baseHalf, towerY0, towerCZ+baseHalf),
		mlshV(-baseHalf, towerY0, towerCZ+baseHalf),
	}
	legsTop := [4]mlshVec3{
		mlshV(-topHalf, towerTopY, towerCZ-topHalf),
		mlshV(topHalf, towerTopY, towerCZ-topHalf),
		mlshV(topHalf, towerTopY, towerCZ+topHalf),
		mlshV(-topHalf, towerTopY, towerCZ+topHalf),
	}
	for i := 0; i < 4; i++ {
		g.metal.addCylinder(legsBot[i], legsTop[i], 0.14, 0.11, 8, true, true)
	}
	// Cross-bracing bays along tower height.
	bays := 4
	for bIdx := 0; bIdx < bays; bIdx++ {
		t0 := float64(bIdx) / float64(bays)
		t1 := float64(bIdx+1) / float64(bays)
		for sideIdx := 0; sideIdx < 4; sideIdx++ {
			ns := (sideIdx + 1) % 4
			a0 := legsBot[sideIdx].add(legsTop[sideIdx].sub(legsBot[sideIdx]).scale(t0))
			a1 := legsBot[sideIdx].add(legsTop[sideIdx].sub(legsBot[sideIdx]).scale(t1))
			b0 := legsBot[ns].add(legsTop[ns].sub(legsBot[ns]).scale(t0))
			b1 := legsBot[ns].add(legsTop[ns].sub(legsBot[ns]).scale(t1))
			// Horizontal girt & X-braces
			g.metal.addBeam(a1, b1, 0.08, 0.08)
			g.metal.addBeam(a0, b1, 0.06, 0.06)
			g.metal.addBeam(b0, a1, 0.06, 0.06)
		}
	}
	// Central cylindrical access trunk inside lattice tower.
	g.superstructure.addCylinder(mlshV(0, towerY0, towerCZ), mlshV(0, towerTopY, towerCZ), 0.52, 0.46, 12, false, true)

	// Cantilevered circular lantern gallery deck & perimeter railing.
	galleryR := 1.75
	g.metal.addCylinder(mlshV(0, towerTopY-0.25, towerCZ), mlshV(0, towerTopY, towerCZ), galleryR*0.72, galleryR, 16, true, true)
	g.deck.addCylinder(mlshV(0, towerTopY, towerCZ), mlshV(0, towerTopY+0.12, towerCZ), galleryR, galleryR, 16, false, true)
	galSegs := 12
	for i := 0; i < galSegs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(galSegs)
		a1 := 2 * math.Pi * float64((i+1)%galSegs) / float64(galSegs)
		r := galleryR - 0.08
		p0 := mlshV(r*math.Cos(a0), towerTopY+0.12, towerCZ+r*math.Sin(a0))
		p1 := mlshV(r*math.Cos(a1), towerTopY+0.12, towerCZ+r*math.Sin(a1))
		g.metal.addBeam(p0, mlshV(p0.x, p0.y+0.95, p0.z), 0.045, 0.045)
		g.metal.addBeam(mlshV(p0.x, p0.y+0.95, p0.z), mlshV(p1.x, p1.y+0.95, p1.z), 0.05, 0.05)
		g.metal.addBeam(mlshV(p0.x, p0.y+0.48, p0.z), mlshV(p1.x, p1.y+0.48, p1.z), 0.035, 0.035)
	}

	// Fresnel lantern room: lower parapet, glowing Fresnel optic core, glazing mullions, cupola dome & lightning rod.
	lanY0 := towerTopY + 0.12
	g.hullPrimary.addCylinder(mlshV(0, lanY0, towerCZ), mlshV(0, lanY0+0.68, towerCZ), 1.05, 1.05, 14, true, true)
	// Emissive Fresnel lens drum
	g.beacon.addCylinder(mlshV(0, lanY0+0.68, towerCZ), mlshV(0, lanY0+1.98, towerCZ), 0.88, 0.88, 16, true, true)
	// Vertical astragal cage bars around Fresnel glass
	for i := 0; i < 8; i++ {
		ang := 2 * math.Pi * float64(i) / 8.0
		bx := 0.96 * math.Cos(ang)
		bz := towerCZ + 0.96*math.Sin(ang)
		g.metal.addCylinder(mlshV(bx, lanY0+0.65, bz), mlshV(bx, lanY0+2.05, bz), 0.045, 0.045, 6, false, false)
	}
	// Conical lantern cupola roof, ventilator sphere & lightning spire
	g.hullPrimary.addCylinder(mlshV(0, lanY0+1.98, towerCZ), mlshV(0, lanY0+2.18, towerCZ), 1.15, 1.15, 14, true, true)
	g.hullPrimary.addCylinder(mlshV(0, lanY0+2.18, towerCZ), mlshV(0, lanY0+3.05, towerCZ), 1.12, 0.14, 14, false, true)
	g.accent.addSphere(0, lanY0+3.18, towerCZ, 0.22, 0.22, 0.22, 8, 10)
	g.metal.addCylinder(mlshV(0, lanY0+3.35, towerCZ), mlshV(0, lanY0+4.25, towerCZ), 0.035, 0.015, 6, false, true)

	// Raked smokestack funnel aft of the beacon tower (z = -6.8).
	funnelZ := -6.8
	funnelBase := mlshV(0, railY, funnelZ)
	funnelMid := mlshV(0, railY+3.3, funnelZ-0.38)
	funnelTop := mlshV(0, railY+4.2, funnelZ-0.48)
	g.accent.addCylinder(funnelBase, funnelMid, 0.88, 0.78, 14, false, false)
	g.rubber.addCylinder(funnelMid, funnelTop, 0.78, 0.75, 14, false, true)
	// Steam whistle pipe on forward face of funnel
	g.metal.addCylinder(mlshV(0, railY+0.6, funnelZ+0.88), mlshV(0, railY+3.4, funnelZ+0.52), 0.08, 0.08, 8, true, true)

	// Foremast (in front of bridge) & aft radio mast with yardarms and wire stays.
	foreZ := 8.4
	g.metal.addCylinder(mlshV(0, midDeckY+0.25, foreZ), mlshV(0, midDeckY+10.5, foreZ-0.35), 0.22, 0.10, 10, false, true)
	g.metal.addBeam(mlshV(-2.1, midDeckY+8.0, foreZ-0.25), mlshV(2.1, midDeckY+8.0, foreZ-0.25), 0.08, 0.08)
	// Radar bar atop foremast (slight seed-based angle)
	radAng := rng.rangeF(-0.35, 0.35)
	rx, rz := math.Cos(radAng)*0.85, math.Sin(radAng)*0.85
	g.superstructure.addBeam(mlshV(-rx, midDeckY+9.6, foreZ-0.32-rz), mlshV(rx, midDeckY+9.6, foreZ-0.32+rz), 0.14, 0.14)

	aftMastZ := -11.4
	g.metal.addCylinder(mlshV(0, midDeckY+0.15, aftMastZ), mlshV(0, midDeckY+8.6, aftMastZ-0.25), 0.18, 0.08, 10, false, true)
	g.metal.addBeam(mlshV(-1.45, midDeckY+6.6, aftMastZ-0.2), mlshV(1.45, midDeckY+6.6, aftMastZ-0.2), 0.07, 0.07)

	// Lifeboats & davits on port and starboard midship deckhouse sides.
	mlshAddLifeboatWithDavits(g, -1, houseW*0.5, railY, -4.6)
	mlshAddLifeboatWithDavits(g, 1, houseW*0.5, railY, -4.6)

	// Classic deck cowl ventilators.
	ventYaw := rng.rangeF(-0.4, 0.4)
	mlshAddCowlVent(g, -1.9, railY, -8.8, ventYaw)
	mlshAddCowlVent(g, 1.9, railY, -8.8, -ventYaw)

	// Stern ensign flagstaff.
	g.metal.addCylinder(mlshV(0, midDeckY+0.55, -16.2), mlshV(0, midDeckY+3.3, -16.8), 0.06, 0.035, 8, false, true)
}

// mlshBuildTugboat constructs a stout harbor diesel tugboat with rubber tire fenders,
// sloped wheelhouse, thick striped smokestack, and aft towing winch & H-bitt.
func mlshBuildTugboat(g *mlshGeom, rng *mlshRNG) {
	hp := mlshHullParams{
		length:       22.0,
		beam:         8.4,
		draft:        2.2,
		freeboard:    1.65,
		bulwarkH:     0.85,
		bowSheer:     1.10,
		sternSheer:   0.25,
		bowSharpness: 0.45, // bluff rounded tug bow
		sternWidth:   0.78, // broad working stern
		flare:        0.22,
		stations:     20,
	}
	mlshBuildLoftedHull(g, hp)

	midDeckY := hp.draft + hp.freeboard

	// Thick black rubber bow push-knee / stacked cylindrical bow fender.
	_, _, _, bowDeckY, bowBulY, _ := mlshEvalHullStation(hp, 0.96)
	bowZ := hp.length*0.5 + 0.15
	g.rubber.addCylinder(mlshV(-1.3, bowDeckY-0.35, bowZ-0.35), mlshV(1.3, bowDeckY-0.35, bowZ-0.35), 0.44, 0.44, 12, true, true)
	g.rubber.addCylinder(mlshV(-1.05, bowBulY-0.15, bowZ-0.12), mlshV(1.05, bowBulY-0.15, bowZ-0.12), 0.38, 0.38, 12, true, true)
	g.rubber.addBox(0, bowDeckY-0.30, bowZ-0.02, 1.2, 1.55, 0.55)

	// Black rubber tire fenders hung along both port and starboard hull sides.
	tireUs := []float64{0.12, 0.24, 0.36, 0.48, 0.60, 0.72, 0.84}
	for _, u := range tireUs {
		hb, _, wlY, dy, _, fl := mlshEvalHullStation(hp, u)
		z := -hp.length*0.5 + u*hp.length
		ty := wlY + (dy-wlY)*0.58 + rng.rangeF(-0.06, 0.06)
		for _, side := range []float64{-1, 1} {
			tx := side * (hb + fl*0.4 + 0.22)
			g.rubber.addTorus(mlshV(tx, ty, z), mlshV(side, 0, 0), 0.44, 0.17, 14, 8)
			// Hanging chain/strap to bulwark
			g.metal.addCylinder(mlshV(tx-side*0.12, ty+0.42, z), mlshV(side*(hb+fl), dy+hp.bulwarkH-0.05, z), 0.035, 0.035, 6, false, false)
		}
	}
	// Stern rubber fender bumper across transom.
	g.rubber.addCylinder(mlshV(-2.6, hp.draft+1.35, -hp.length*0.5-0.25), mlshV(2.6, hp.draft+1.35, -hp.length*0.5-0.25), 0.34, 0.34, 12, true, true)

	// Main deckhouse (forward-to-midships, leaving open aft towing deck).
	houseY0 := midDeckY
	houseH := 2.45
	houseW := 5.4
	houseLen := 8.8
	houseCZ := 2.2
	g.superstructure.addBox(0, houseY0+houseH*0.5, houseCZ, houseW, houseH, houseLen)
	g.deck.addBox(0, houseY0+houseH+0.08, houseCZ, houseW+0.28, 0.16, houseLen+0.28)

	// Side cabin portholes on deckhouse.
	for _, side := range []float64{-1, 1} {
		px := side * (houseW*0.5 + 0.03)
		for _, dz := range []float64{-2.5, -0.5, 1.5, 3.2} {
			py := houseY0 + 1.45
			pz := houseCZ + dz
			g.metal.addTorus(mlshV(px, py, pz), mlshV(side, 0, 0), 0.28, 0.05, 12, 6)
			g.glass.addCylinder(mlshV(px-side*0.02, py, pz), mlshV(px+side*0.04, py, pz), 0.24, 0.24, 12, true, true)
		}
	}

	// Tall sloped 360-degree pilothouse / wheelhouse atop forward deckhouse.
	pilotY0 := houseY0 + houseH + 0.16
	pilotH := 2.65
	pilotCZ := 3.4
	g.superstructure.addPrism(0, pilotY0, pilotCZ, 4.1, 4.2, 4.5, 4.6, pilotH)
	pilotTopY := pilotY0 + pilotH
	// Overhanging pilothouse roof visor.
	g.superstructure.addBox(0, pilotTopY+0.12, pilotCZ+0.12, 4.95, 0.24, 5.15)
	// Wrap-around sloped bridge windows.
	g.glass.addBox(0, pilotY0+1.65, pilotCZ+2.20, 3.65, 0.92, 0.18)
	g.glass.addBox(0, pilotY0+1.65, pilotCZ-2.20, 3.20, 0.85, 0.18)
	for _, side := range []float64{-1, 1} {
		g.glass.addBox(side*2.18, pilotY0+1.65, pilotCZ, 0.18, 0.90, 3.45)
	}
	// Port & starboard nav light boards on wheelhouse roof corners.
	g.metal.addBox(-2.35, pilotTopY+0.38, pilotCZ+1.6, 0.24, 0.30, 0.42)
	g.navRed.addSphere(-2.40, pilotTopY+0.38, pilotCZ+1.78, 0.12, 0.12, 0.12, 6, 8)
	g.metal.addBox(2.35, pilotTopY+0.38, pilotCZ+1.6, 0.24, 0.30, 0.42)
	g.navGreen.addSphere(2.40, pilotTopY+0.38, pilotCZ+1.78, 0.12, 0.12, 0.12, 6, 8)

	// Wheelhouse roof searchlight.
	g.metal.addCylinder(mlshV(0, pilotTopY+0.24, pilotCZ+1.85), mlshV(0, pilotTopY+0.62, pilotCZ+1.85), 0.10, 0.08, 8, false, true)
	g.metal.addCylinder(mlshV(0, pilotTopY+0.68, pilotCZ+1.65), mlshV(0, pilotTopY+0.72, pilotCZ+2.15), 0.22, 0.26, 10, true, false)
	g.beacon.addCylinder(mlshV(0, pilotTopY+0.72, pilotCZ+2.14), mlshV(0, pilotTopY+0.73, pilotCZ+2.19), 0.24, 0.24, 10, true, true)

	// Thick striped diesel smokestack aft of wheelhouse.
	stackZ := -0.6
	stackY0 := pilotY0
	g.hullPrimary.addCylinder(mlshV(0, stackY0, stackZ), mlshV(0, stackY0+1.55, stackZ-0.22), 1.05, 0.96, 16, false, false)
	g.accent.addCylinder(mlshV(0, stackY0+1.55, stackZ-0.22), mlshV(0, stackY0+2.45, stackZ-0.35), 0.96, 0.91, 16, false, false)
	g.rubber.addCylinder(mlshV(0, stackY0+2.45, stackZ-0.35), mlshV(0, stackY0+3.35, stackZ-0.48), 0.91, 0.86, 16, false, true)
	// Twin exhaust uptake pipes protruding from stack top.
	for _, ex := range []float64{-0.32, 0.32} {
		g.metal.addCylinder(mlshV(ex, stackY0+3.25, stackZ-0.46), mlshV(ex, stackY0+3.85, stackZ-0.55), 0.20, 0.18, 10, false, true)
	}

	// Tripod towing-light mast atop pilothouse.
	mastZ := pilotCZ - 0.55
	mastTopY := pilotTopY + 3.45
	g.metal.addCylinder(mlshV(0, pilotTopY+0.24, mastZ), mlshV(0, mastTopY, mastZ-0.25), 0.12, 0.06, 8, false, true)
	g.metal.addBeam(mlshV(-0.85, pilotTopY+0.24, mastZ-0.45), mlshV(0, mastTopY-0.65, mastZ-0.2), 0.07, 0.07)
	g.metal.addBeam(mlshV(0.85, pilotTopY+0.24, mastZ-0.45), mlshV(0, mastTopY-0.65, mastZ-0.2), 0.07, 0.07)
	// Radar scanner bar
	radAng := rng.rangeF(-0.4, 0.4)
	rx, rz := math.Cos(radAng)*0.95, math.Sin(radAng)*0.95
	g.superstructure.addBeam(mlshV(-rx, pilotTopY+1.65, mastZ-0.12-rz), mlshV(rx, pilotTopY+1.65, mastZ-0.12+rz), 0.16, 0.14)
	// Vertical stack of 3 glowing towing masthead lights
	for i := 0; i < 3; i++ {
		ly := pilotTopY + 2.15 + float64(i)*0.48
		g.beacon.addSphere(0, ly, mastZ-0.18, 0.13, 0.14, 0.13, 8, 10)
	}

	// Aft working deck: heavy H-shaped towing bitt, hydraulic towing winch drum, and semicircular towing arch.
	// Hydraulic towing winch immediately aft of deckhouse (z = -3.8).
	winchZ := -3.8
	g.accent.addBox(-1.15, midDeckY+0.68, winchZ, 0.36, 1.32, 1.45)
	g.accent.addBox(1.15, midDeckY+0.68, winchZ, 0.36, 1.32, 1.45)
	g.metal.addCylinder(mlshV(-0.98, midDeckY+0.78, winchZ), mlshV(0.98, midDeckY+0.78, winchZ), 0.52, 0.52, 14, true, true)
	g.rubber.addCylinder(mlshV(-0.88, midDeckY+0.78, winchZ), mlshV(0.88, midDeckY+0.78, winchZ), 0.56, 0.56, 14, false, false)

	// Heavy H-shaped cruciform towing bitt (z = -6.4).
	bittZ := -6.4
	g.metal.addBox(0, midDeckY+0.12, bittZ, 2.2, 0.24, 0.95)
	g.metal.addCylinder(mlshV(-0.68, midDeckY+0.24, bittZ), mlshV(-0.68, midDeckY+1.55, bittZ), 0.22, 0.20, 12, false, true)
	g.metal.addCylinder(mlshV(0.68, midDeckY+0.24, bittZ), mlshV(0.68, midDeckY+1.55, bittZ), 0.22, 0.20, 12, false, true)
	g.metal.addCylinder(mlshV(-1.15, midDeckY+1.15, bittZ), mlshV(1.15, midDeckY+1.15, bittZ), 0.16, 0.16, 10, true, true)

	// Semicircular steel towing staple / gob-eye arch across aft deck (z = -8.4).
	archZ := -8.4
	g.accent.addBeam(mlshV(-2.4, midDeckY, archZ), mlshV(-2.1, midDeckY+1.45, archZ), 0.16, 0.16)
	g.accent.addBeam(mlshV(2.4, midDeckY, archZ), mlshV(2.1, midDeckY+1.45, archZ), 0.16, 0.16)
	g.accent.addBeam(mlshV(-2.1, midDeckY+1.45, archZ), mlshV(2.1, midDeckY+1.45, archZ), 0.18, 0.16)

	// Foredeck mooring bitt & anchor capstan.
	mlshAddBollardPair(&g.metal, 0, bowDeckY-0.25, 8.2)
	mlshAddBollardPair(&g.metal, -2.5, midDeckY+0.08, -9.2)
	mlshAddBollardPair(&g.metal, 2.5, midDeckY+0.08, -9.2)
}

// mlshBuildResearch constructs a modern oceanographic exploration vessel with white/orange hull,
// panoramic bridge, aft A-frame submersible launch gantry, helideck pad, and radar mast.
func mlshBuildResearch(g *mlshGeom, rng *mlshRNG) {
	hp := mlshHullParams{
		length:       40.0,
		beam:         11.0,
		draft:        2.8,
		freeboard:    2.5,
		bulwarkH:     0.95,
		bowSheer:     1.65,
		sternSheer:   0.10, // low working aft deck
		bowSharpness: 0.65,
		sternWidth:   0.82, // wide working transom for A-frame
		flare:        0.65,
		stations:     24,
	}
	mlshBuildLoftedHull(g, hp)

	midDeckY := hp.draft + hp.freeboard

	// Bulbous bow protrusion below waterline.
	g.hullLower.addSphere(0, hp.draft*0.42, hp.length*0.5-0.35, 0.85, 0.78, 1.95, 8, 12)

	// Raised forecastle / helideck platform forward (z = 11.5).
	_, _, _, bowDeckY, _, _ := mlshEvalHullStation(hp, 0.82)
	heliY := bowDeckY + 1.55
	heliZ := 11.8
	heliR := 4.4
	// Support stanchions under helideck
	for _, sx := range []float64{-2.6, 0, 2.6} {
		for _, sz := range []float64{heliZ - 2.2, heliZ + 1.8} {
			g.metal.addCylinder(mlshV(sx, bowDeckY-0.15, sz), mlshV(sx, heliY-0.15, sz), 0.16, 0.16, 8, false, false)
		}
	}
	// Octagonal/circular helideck pad & perimeter safety net rim
	g.deck.addCylinder(mlshV(0, heliY-0.22, heliZ), mlshV(0, heliY, heliZ), heliR, heliR, 12, true, true)
	g.metal.addTorus(mlshV(0, heliY+0.02, heliZ), mlshV(0, 1, 0), heliR+0.25, 0.08, 12, 6)
	// Yellow helideck aiming circle and bold "H" marking
	g.accent.addTorus(mlshV(0, heliY+0.03, heliZ), mlshV(0, 1, 0), heliR*0.68, 0.07, 16, 6)
	g.accent.addBox(-0.85, heliY+0.03, heliZ, 0.28, 0.04, 2.4)
	g.accent.addBox(0.85, heliY+0.03, heliZ, 0.28, 0.04, 2.4)
	g.accent.addBox(0, heliY+0.03, heliZ, 1.7, 0.04, 0.28)
	// Helideck perimeter beacon lights (emissive when -lit)
	for i := 0; i < 8; i++ {
		ang := 2 * math.Pi * float64(i) / 8.0
		lx := (heliR - 0.15) * math.Cos(ang)
		lz := heliZ + (heliR-0.15)*math.Sin(ang)
		g.beacon.addSphere(lx, heliY+0.10, lz, 0.12, 0.09, 0.12, 6, 8)
	}

	// Forward-to-midship multi-tier white laboratory & accommodation superstructure.
	tier1Y0 := midDeckY
	tier1H := 2.85
	tier1W := 8.6
	tier1Len := 14.5
	tier1CZ := 1.8
	g.superstructure.addBox(0, tier1Y0+tier1H*0.5, tier1CZ, tier1W, tier1H, tier1Len)
	g.deck.addBox(0, tier1Y0+tier1H+0.08, tier1CZ, tier1W+0.28, 0.16, tier1Len+0.28)
	// Lab rectangular windows along tier 1 sides
	for _, side := range []float64{-1, 1} {
		wx := side * (tier1W*0.5 + 0.04)
		for i := 0; i < 5; i++ {
			wz := tier1CZ - 4.8 + float64(i)*2.4
			g.glass.addBox(wx, tier1Y0+1.65, wz, 0.12, 0.85, 1.35)
		}
	}

	// Second tier accommodation block.
	tier2Y0 := tier1Y0 + tier1H + 0.16
	tier2H := 2.65
	tier2W := 7.4
	tier2Len := 9.8
	tier2CZ := 3.2
	g.superstructure.addBox(0, tier2Y0+tier2H*0.5, tier2CZ, tier2W, tier2H, tier2Len)
	g.deck.addBox(0, tier2Y0+tier2H+0.08, tier2CZ, tier2W+0.24, 0.16, tier2Len+0.24)
	for _, side := range []float64{-1, 1} {
		wx := side * (tier2W*0.5 + 0.04)
		for i := 0; i < 3; i++ {
			wz := tier2CZ - 2.6 + float64(i)*2.6
			g.glass.addBox(wx, tier2Y0+1.55, wz, 0.12, 0.82, 1.45)
		}
	}

	// Panoramic sloped navigation bridge atop tier 2 with wide bridge wings.
	brY0 := tier2Y0 + tier2H + 0.16
	brH := 2.45
	brCZ := 4.4
	g.superstructure.addPrism(0, brY0, brCZ, 6.8, 5.2, 7.2, 5.6, brH)
	brTopY := brY0 + brH
	g.superstructure.addBox(0, brTopY+0.12, brCZ+0.18, 7.6, 0.24, 6.0)
	// Wide panoramic bridge glazing
	g.glass.addBox(0, brY0+1.45, brCZ+2.72, 6.3, 0.96, 0.18)
	g.glass.addBox(0, brY0+1.45, brCZ-2.72, 5.2, 0.85, 0.18)
	for _, side := range []float64{-1, 1} {
		g.glass.addBox(side*3.52, brY0+1.45, brCZ+0.2, 0.18, 0.92, 4.1)
		// Protruding cantilevered bridge wing
		wx := side * 4.85
		g.superstructure.addBox(wx, brY0+0.68, brCZ+0.8, 2.75, 1.25, 2.1)
		// Sidelights
		lx := side * 6.22
		if side < 0 {
			g.navRed.addSphere(lx, brY0+1.35, brCZ+1.65, 0.13, 0.13, 0.13, 6, 8)
		} else {
			g.navGreen.addSphere(lx, brY0+1.35, brCZ+1.65, 0.13, 0.13, 0.13, 6, 8)
		}
	}

	// Twin raked exhaust funnels behind the bridge (port & starboard of centerline).
	for _, side := range []float64{-1, 1} {
		fx := side * 2.15
		fz := -2.2
		g.hullPrimary.addCylinder(mlshV(fx, tier1Y0+tier1H, fz), mlshV(fx, tier1Y0+tier1H+3.6, fz-0.35), 0.62, 0.52, 12, false, false)
		g.rubber.addCylinder(mlshV(fx, tier1Y0+tier1H+3.6, fz-0.35), mlshV(fx, tier1Y0+tier1H+4.35, fz-0.42), 0.52, 0.48, 12, false, true)
	}

	// Integrated radar & oceanographic sensor mast atop bridge roof.
	mastZ := brCZ - 0.35
	mastY0 := brTopY + 0.24
	mastH := 5.2
	g.superstructure.addPrism(0, mastY0, mastZ, 1.35, 1.65, 0.55, 0.65, mastH*0.65)
	g.metal.addCylinder(mlshV(0, mastY0+mastH*0.62, mastZ), mlshV(0, mastY0+mastH, mastZ), 0.18, 0.08, 10, false, true)
	// Yardarm with X-band radar scanner & masthead beacon
	g.metal.addBeam(mlshV(-2.4, mastY0+2.8, mastZ), mlshV(2.4, mastY0+2.8, mastZ), 0.10, 0.10)
	radAng := rng.rangeF(-0.45, 0.45)
	rx, rz := math.Cos(radAng)*1.25, math.Sin(radAng)*1.25
	g.superstructure.addBeam(mlshV(-rx, mastY0+3.65, mastZ-rz), mlshV(rx, mastY0+3.65, mastZ+rz), 0.18, 0.16)
	g.beacon.addSphere(0, mastY0+mastH+0.12, mastZ, 0.16, 0.18, 0.16, 8, 10)
	// Twin spherical satellite communication radomes on bridge roof
	g.superstructure.addCylinder(mlshV(-2.35, mastY0, brCZ-1.5), mlshV(-2.35, mastY0+0.65, brCZ-1.5), 0.32, 0.28, 10, false, true)
	g.superstructure.addSphere(-2.35, mastY0+1.25, brCZ-1.5, 0.72, 0.72, 0.72, 10, 12)
	g.superstructure.addCylinder(mlshV(2.35, mastY0, brCZ-1.5), mlshV(2.35, mastY0+0.65, brCZ-1.5), 0.32, 0.28, 10, false, true)
	g.superstructure.addSphere(2.35, mastY0+1.25, brCZ-1.5, 0.72, 0.72, 0.72, 10, 12)

	// Iconic heavy aft A-frame submersible launch gantry straddling the stern transom.
	aBaseZ := -16.8
	aTopZ := -18.4 // tilted slightly aft over the stern
	aTopY := midDeckY + 7.2
	for _, side := range []float64{-1, 1} {
		// Twin angled box legs per side forming an A-frame
		pFootF := mlshV(side*4.1, midDeckY, aBaseZ+1.6)
		pFootA := mlshV(side*4.1, midDeckY, aBaseZ-1.4)
		pApex := mlshV(side*3.35, aTopY, aTopZ)
		g.accent.addBeam(pFootF, pApex, 0.42, 0.42)
		g.accent.addBeam(pFootA, pApex, 0.42, 0.42)
		// Hydraulic luffing piston ram
		g.metal.addCylinder(mlshV(side*4.1, midDeckY+0.4, aBaseZ+3.2), mlshV(side*3.75, midDeckY+3.8, aBaseZ+0.3), 0.14, 0.12, 8, true, true)
	}
	// Heavy overhead A-frame crossbeam & central hoisting sheave block
	g.accent.addBeam(mlshV(-3.45, aTopY, aTopZ), mlshV(3.45, aTopY, aTopZ), 0.48, 0.52)
	g.metal.addBox(0, aTopY-0.55, aTopZ, 0.55, 0.72, 0.48)
	g.metal.addCylinder(mlshV(0, aTopY-0.9, aTopZ), mlshV(0, midDeckY+2.4, aTopZ+0.6), 0.04, 0.04, 6, false, false)

	// Compact yellow/orange scientific ROV / submersible resting in launch cradle on aft working deck.
	subZ := -12.6
	g.metal.addBox(0, midDeckY+0.25, subZ, 2.4, 0.35, 3.8)
	g.accent.addSphere(0, midDeckY+1.25, subZ, 1.05, 0.92, 2.15, 10, 12)
	g.glass.addSphere(0, midDeckY+1.25, subZ+1.75, 0.62, 0.58, 0.55, 8, 10)
	g.metal.addBox(0, midDeckY+2.18, subZ-0.25, 0.72, 0.58, 1.05)

	// Knuckle-boom deck crane on starboard aft working deck.
	craneX, craneZ := 3.6, -8.5
	g.accent.addCylinder(mlshV(craneX, midDeckY, craneZ), mlshV(craneX, midDeckY+2.2, craneZ), 0.36, 0.32, 10, false, true)
	g.accent.addBeam(mlshV(craneX, midDeckY+2.1, craneZ), mlshV(craneX-1.6, midDeckY+4.2, craneZ-2.8), 0.28, 0.28)
	g.accent.addBeam(mlshV(craneX-1.6, midDeckY+4.2, craneZ-2.8), mlshV(craneX-2.8, midDeckY+2.8, craneZ-4.8), 0.22, 0.22)

	// Aft & midship mooring bollards.
	mlshAddBollardPair(&g.metal, -4.2, midDeckY+0.05, -15.5)
	mlshAddBollardPair(&g.metal, 4.2, midDeckY+0.05, -15.5)
	mlshAddBollardPair(&g.metal, -4.3, midDeckY+0.05, -7.5)
	mlshAddBollardPair(&g.metal, 4.3, midDeckY+0.05, -7.5)
}

func mlshCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mlshCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlshCleanFloat(v[0]), mlshCleanFloat(v[1]), mlshCleanFloat(v[2])}
}

func mlshMaterialsForStyle(style string, lit bool) (hullPrimary, hullLower, superWhite, deckMat, rubberMat, metalMat, accentMat, glassMat, beaconMat, navRedMat, navGreenMat scenemodel.Material) {
	hullLower = scenemodel.Material{
		Name:      "lightship_hull_lower",
		BaseColor: math3d.Vec4{X: 0.26, Y: 0.10, Z: 0.09, W: 1.0},
		Roughness: 0.70,
		Metallic:  0.14,
	}
	superWhite = scenemodel.Material{
		Name:      "lightship_superstructure_white",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.94, W: 1.0},
		Roughness: 0.38,
		Metallic:  0.08,
	}
	rubberMat = scenemodel.Material{
		Name:      "lightship_rubber_fender",
		BaseColor: math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.105, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.02,
	}
	metalMat = scenemodel.Material{
		Name:      "lightship_metal_galvanized",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
		Roughness: 0.36,
		Metallic:  0.82,
	}

	switch style {
	case "tugboat":
		hullPrimary = scenemodel.Material{
			Name:      "tugboat_hull_navy",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.32, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.22,
		}
		deckMat = scenemodel.Material{
			Name:      "tugboat_deck_steel",
			BaseColor: math3d.Vec4{X: 0.28, Y: 0.31, Z: 0.34, W: 1.0},
			Roughness: 0.80,
			Metallic:  0.12,
		}
		accentMat = scenemodel.Material{
			Name:      "tugboat_hazard_yellow",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.66, Z: 0.10, W: 1.0},
			Roughness: 0.40,
			Metallic:  0.12,
		}
	case "research":
		hullPrimary = scenemodel.Material{
			Name:      "research_hull_orange",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.30, Z: 0.10, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.16,
		}
		deckMat = scenemodel.Material{
			Name:      "research_deck_green_slate",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.36, Z: 0.34, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.08,
		}
		accentMat = scenemodel.Material{
			Name:      "research_gantry_yellow",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.12, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.18,
		}
	default: // lightship
		hullPrimary = scenemodel.Material{
			Name:      "lightship_hull_crimson",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.12, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.18,
		}
		deckMat = scenemodel.Material{
			Name:      "lightship_deck_teak_slate",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.38, Z: 0.31, W: 1.0},
			Roughness: 0.76,
			Metallic:  0.05,
		}
		accentMat = scenemodel.Material{
			Name:      "lightship_funnel_buff",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.74, Z: 0.42, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.10,
		}
	}

	glassMat = scenemodel.Material{
		Name:      "lightship_bridge_glass",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.24, W: 1.0},
		Roughness: 0.10,
		Metallic:  0.25,
	}
	beaconMat = scenemodel.Material{
		Name:      "lightship_fresnel_beacon",
		BaseColor: math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.46, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.05,
	}
	navRedMat = scenemodel.Material{
		Name:      "lightship_nav_port_red",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.10, Z: 0.08, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
	}
	navGreenMat = scenemodel.Material{
		Name:      "lightship_nav_stbd_green",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.72, Z: 0.22, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
	}

	if lit {
		glassMat.BaseColor = math3d.Vec4{X: 0.82, Y: 0.68, Z: 0.40, W: 1.0}
		glassMat.Emissive = math3d.Vec3{X: 0.65, Y: 0.48, Z: 0.22}
		beaconMat.Emissive = math3d.Vec3{X: 2.40, Y: 1.75, Z: 0.55}
		navRedMat.Emissive = math3d.Vec3{X: 1.80, Y: 0.16, Z: 0.12}
		navGreenMat.Emissive = math3d.Vec3{X: 0.12, Y: 1.70, Z: 0.35}
	}
	return
}

func mlshBuildScene(opts mlshOptions) (*scenemodel.Built, mlshReport, error) {
	spec, ok := mlshStyleSpecFor(opts.Style)
	if !ok {
		return nil, mlshReport{}, fmt.Errorf("gen mesh lightship: unknown style %q", opts.Style)
	}

	rng := mlshNewRNG(opts.Seed)
	var geom mlshGeom

	switch opts.Style {
	case "lightship":
		mlshBuildLightship(&geom, rng)
	case "tugboat":
		mlshBuildTugboat(&geom, rng)
	case "research":
		mlshBuildResearch(&geom, rng)
	}

	// Measure raw bounds.
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, buf := range geom.allBufs() {
		for _, p := range buf.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}

	rawW := maxX - minX
	rawH := maxY - minY
	rawD := maxZ - minZ
	if rawW <= 0 || rawH <= 0 || rawD <= 0 {
		return nil, mlshReport{}, fmt.Errorf("gen mesh lightship: generated empty geometry")
	}

	// Compute target dimensions and axis scales.
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / rawW
	} else if spec.defaultWidth > 0 {
		sx = spec.defaultWidth / rawW
	}
	if opts.Height > 0 {
		sy = opts.Height / rawH
	} else if spec.defaultHeight > 0 {
		sy = spec.defaultHeight / rawH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / rawD
	} else if spec.defaultDepth > 0 {
		sz = spec.defaultDepth / rawD
	}

	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	// Center X/Z, ground Y to 0, apply scaling, and re-normalize normals with inverse-transpose.
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, buf := range geom.allBufs() {
		for i := range buf.positions {
			p := buf.positions[i]
			buf.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := buf.normals[i]
			nn := mlshV(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ).norm()
			buf.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	hullPrimary, hullLower, superWhite, deckMat, rubberMat, metalMat, accentMat, glassMat, beaconMat, navRedMat, navGreenMat :=
		mlshMaterialsForStyle(opts.Style, opts.Lit)

	type slot struct {
		mesh *mlshBuf
		mat  scenemodel.Material
	}
	slots := []slot{
		{&geom.hullPrimary, hullPrimary},
		{&geom.hullLower, hullLower},
		{&geom.superstructure, superWhite},
		{&geom.deck, deckMat},
		{&geom.rubber, rubberMat},
		{&geom.metal, metalMat},
		{&geom.accent, accentMat},
		{&geom.glass, glassMat},
		{&geom.beacon, beaconMat},
		{&geom.navRed, navRedMat},
		{&geom.navGreen, navGreenMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.WithArea(sl.mesh.positions, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lightship")
	if err := root.AddChild(node); err != nil {
		return nil, mlshReport{}, fmt.Errorf("gen mesh lightship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lightship": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lightship",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanMin := mlshCleanVec3(bMin)
	cleanMax := mlshCleanVec3(bMax)
	rep := mlshReport{
		Style:     opts.Style,
		Width:     mlshCleanFloat(cleanMax[0] - cleanMin[0]),
		Depth:     mlshCleanFloat(cleanMax[2] - cleanMin[2]),
		Height:    mlshCleanFloat(cleanMax[1] - cleanMin[1]),
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}
