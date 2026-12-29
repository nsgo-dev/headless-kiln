package mesho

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
	mobdmStyleClassic   = "classic"
	mobdmStyleModern    = "modern"
	mobdmStyleSteampunk = "steampunk"

	mobdmMinElev = 15.0
	mobdmMaxElev = 75.0
	mobdmEps     = 1e-12
)

// mobdmCommand builds the classic, modern-dome and steampunk styles of kiln gen mesh observatory, the models kiln gen mesh observatorydome made before it was merged into observatory.
var mobdmCommand = &clikit.Command{
	Name:   "meshobservatory",
	Define: mobdmDefine,
}

type mobdmOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Elev   float64
	Lit    bool
	Seed   int64
}

type mobdmReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Elev      float64    `json:"elev"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mobdmResult struct {
	clikit.Result
	mobdmReport
}

func mobdmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		elev    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mobdmStyleClassic, "observatory `style`: classic, modern, or steampunk")
	fs.Float64Var(&width, "width", 8.0, "overall observatory footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", 8.0, "overall observatory footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", 10.0, "overall observatory `height` in meters (> 0)")
	fs.Float64Var(&open, "slit-open", 0.65, "dome slit shutter `opening` fraction (0.0..1.0)")
	fs.Float64Var(&elev, "telescope-pitch", 42.0, "telescope `elevation` angle in degrees (15..75)")
	fs.BoolVar(&lit, "lit", true, "include glowing interior observatory console, windows, and warning beacon")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for structural and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh observatory takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh observatory needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mobdmValidStyle(style) {
			return clikit.Usagef("-style must be classic, modern, or steampunk, got %q", style)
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
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-slit-open must be finite and in [0.0, 1.0], got %v", open)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mobdmMinElev || elev > mobdmMaxElev {
			return clikit.Usagef("-telescope-pitch must be finite and in [%.0f, %.0f], got %v", mobdmMinElev, mobdmMaxElev, elev)
		}

		opts := mobdmOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Elev:   elev,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mobdmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mobdmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshobservatory"},
			mobdmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, open=%.2f, elev=%.1f, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Elev, rep.Lit,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mobdmValidStyle(s string) bool {
	switch s {
	case mobdmStyleClassic, mobdmStyleModern, mobdmStyleSteampunk:
		return true
	default:
		return false
	}
}

// --- Math and Geometry Buffer ---

type mobdmVec3 struct {
	x, y, z float64
}

func (v mobdmVec3) add(o mobdmVec3) mobdmVec3 { return mobdmVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mobdmVec3) sub(o mobdmVec3) mobdmVec3 { return mobdmVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mobdmVec3) mul(s float64) mobdmVec3   { return mobdmVec3{v.x * s, v.y * s, v.z * s} }
func (v mobdmVec3) dot(o mobdmVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mobdmVec3) cross(o mobdmVec3) mobdmVec3 {
	return mobdmVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mobdmVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mobdmVec3) norm() mobdmVec3 {
	l := v.len()
	if l < mobdmEps {
		return mobdmVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v mobdmVec3) rotX(a float64) mobdmVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mobdmVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}
func (v mobdmVec3) rotY(a float64) mobdmVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mobdmVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}
func (v mobdmVec3) rotZ(a float64) mobdmVec3 {
	c, s := math.Cos(a), math.Sin(a)
	return mobdmVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}
func (v mobdmVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mobdmMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mobdmMeshBuf) addVertex(p, n mobdmVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p.to32())
	b.normals = append(b.normals, n.norm().to32())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mobdmMeshBuf) addTri(p0, p1, p2 mobdmVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mobdmEps {
		return
	}
	n = n.norm()
	i0 := b.addVertex(p0, n, 0, 0)
	i1 := b.addVertex(p1, n, 1, 0)
	i2 := b.addVertex(p2, n, 0.5, 1)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mobdmMeshBuf) addQuad(p0, p1, p2, p3 mobdmVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mobdmEps {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.len() < mobdmEps {
		return
	}
	n = n.norm()
	i0 := b.addVertex(p0, n, 0, 0)
	i1 := b.addVertex(p1, n, 1, 0)
	i2 := b.addVertex(p2, n, 1, 1)
	i3 := b.addVertex(p3, n, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mobdmMeshBuf) addBox(c mobdmVec3, sx, sy, sz float64) {
	b.addOrientedBox(c, sx, sy, sz, 0, 0, 0)
}

func (b *mobdmMeshBuf) addOrientedBox(c mobdmVec3, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]mobdmVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		v := corners[i]
		if rx != 0 {
			v = v.rotX(rx)
		}
		if rz != 0 {
			v = v.rotZ(rz)
		}
		if ry != 0 {
			v = v.rotY(ry)
		}
		corners[i] = v.add(c)
	}
	b.addQuad(corners[4], corners[5], corners[6], corners[7]) // +Z
	b.addQuad(corners[1], corners[0], corners[3], corners[2]) // -Z
	b.addQuad(corners[5], corners[1], corners[2], corners[6]) // +X
	b.addQuad(corners[0], corners[4], corners[7], corners[3]) // -X
	b.addQuad(corners[7], corners[6], corners[2], corners[3]) // +Y
	b.addQuad(corners[0], corners[1], corners[5], corners[4]) // -Y
}

// addFrustum adds a vertical regular n-gon frustum from y0 (r0) to y1 (r1).
func (b *mobdmMeshBuf) addFrustum(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	bot := make([]mobdmVec3, sides)
	top := make([]mobdmVec3, sides)
	for i := range sides {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mobdmVec3{cx + r0*ca, y0, cz + r0*sa}
		top[i] = mobdmVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	for i := range sides {
		j := (i + 1) % sides
		b.addQuad(bot[j], bot[i], top[i], top[j])
	}
	if capBottom && r0 > mobdmEps {
		center := mobdmVec3{cx, y0, cz}
		n := mobdmVec3{0, -1, 0}
		cIdx := b.addVertex(center, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := range sides {
			ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			ring[i] = b.addVertex(bot[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, ring[i], ring[j])
		}
	}
	if capTop && r1 > mobdmEps {
		center := mobdmVec3{cx, y1, cz}
		n := mobdmVec3{0, 1, 0}
		cIdx := b.addVertex(center, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := range sides {
			ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			ring[i] = b.addVertex(top[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, ring[j], ring[i])
		}
	}
}

// addAnnulus adds a hollow flat-topped ring from y0 to y1 between rInner and rOuter.
func (b *mobdmMeshBuf) addAnnulus(cx, cz, y0, y1, rInner, rOuter float64, sides int, angleOffset float64) {
	if sides < 3 || rOuter <= rInner {
		return
	}
	bo := make([]mobdmVec3, sides)
	to := make([]mobdmVec3, sides)
	bi := make([]mobdmVec3, sides)
	ti := make([]mobdmVec3, sides)
	for i := range sides {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bo[i] = mobdmVec3{cx + rOuter*ca, y0, cz + rOuter*sa}
		to[i] = mobdmVec3{cx + rOuter*ca, y1, cz + rOuter*sa}
		bi[i] = mobdmVec3{cx + rInner*ca, y0, cz + rInner*sa}
		ti[i] = mobdmVec3{cx + rInner*ca, y1, cz + rInner*sa}
	}
	for i := range sides {
		j := (i + 1) % sides
		b.addQuad(bo[j], bo[i], to[i], to[j]) // outer wall
		b.addQuad(bi[i], bi[j], ti[j], ti[i]) // inner wall
		b.addQuad(ti[j], to[j], to[i], ti[i]) // top face
		b.addQuad(bo[j], bo[i], bi[i], bi[j]) // bottom face
	}
}

// addCylinderBetween adds a tapered cylinder/strut between arbitrary 3D endpoints p0 and p1.
func (b *mobdmMeshBuf) addCylinderBetween(p0, p1 mobdmVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 4 {
		sides = 4
	}
	axis := p1.sub(p0)
	if axis.len() < mobdmEps {
		return
	}
	dir := axis.norm()
	up := mobdmVec3{0, 1, 0}
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mobdmVec3{1, 0, 0}
	}
	uAxis := up.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	ring0 := make([]mobdmVec3, sides)
	ring1 := make([]mobdmVec3, sides)
	radials := make([]mobdmVec3, sides)
	for i := range sides {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		rad := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
		radials[i] = rad
		ring0[i] = p0.add(rad.mul(r0))
		ring1[i] = p1.add(rad.mul(r1))
	}
	for i := range sides {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		i0 := b.addVertex(ring0[i], radials[i], u0, 0)
		i1 := b.addVertex(ring0[j], radials[j], u1, 0)
		i2 := b.addVertex(ring1[j], radials[j], u1, 1)
		i3 := b.addVertex(ring1[i], radials[i], u0, 1)
		b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
	}
	if capStart && r0 > mobdmEps {
		n := dir.mul(-1)
		cIdx := b.addVertex(p0, n, 0.5, 0.5)
		capRing := make([]uint32, sides)
		for i := range sides {
			ang := 2 * math.Pi * float64(i) / float64(sides)
			capRing[i] = b.addVertex(ring0[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, capRing[j], capRing[i])
		}
	}
	if capEnd && r1 > mobdmEps {
		n := dir
		cIdx := b.addVertex(p1, n, 0.5, 0.5)
		capRing := make([]uint32, sides)
		for i := range sides {
			ang := 2 * math.Pi * float64(i) / float64(sides)
			capRing[i] = b.addVertex(ring1[i], n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := range sides {
			j := (i + 1) % sides
			b.indices = append(b.indices, cIdx, capRing[i], capRing[j])
		}
	}
}

func (b *mobdmMeshBuf) addTorus(center mobdmVec3, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	xform := func(v mobdmVec3) mobdmVec3 {
		if rx != 0 {
			v = v.rotX(rx)
		}
		if rz != 0 {
			v = v.rotZ(rz)
		}
		if ry != 0 {
			v = v.rotY(ry)
		}
		return v
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			localP := mobdmVec3{r * ct, minorR * sp, r * st}
			localN := mobdmVec3{cp * ct, sp, cp * st}
			row[j] = b.addVertex(xform(localP).add(center), xform(localN).norm(), u, v)
		}
		grid[i] = row
	}
	for i := range majorSegs {
		for j := range minorSegs {
			a := grid[i][j]
			bIdx := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			d := grid[i][j+1]
			b.indices = append(b.indices, a, cIdx, bIdx, a, d, cIdx)
		}
	}
}

func (b *mobdmMeshBuf) addSphere(center mobdmVec3, radius float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			dir := mobdmVec3{sp * ct, cp, sp * st}
			row[j] = b.addVertex(center.add(dir.mul(radius)), dir, u, v)
		}
		grid[i] = row
	}
	for i := range stacks {
		for j := range slices {
			a := grid[i][j]
			bIdx := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				b.indices = append(b.indices, a, cIdx, bIdx)
			}
			if i < stacks-1 {
				b.indices = append(b.indices, a, d, cIdx)
			}
		}
	}
}

// addSphericalStrip builds a curved 3D shell strip on a sphere of radius [rIn, rOut]
// centered at (0, baseY, 0), spanning X in [x0, x1] and arch angle alpha in [a0, a1]
// (alpha=0 is +Z equator, alpha=pi/2 is zenith +Y, alpha>pi/2 goes toward -Z).
func (b *mobdmMeshBuf) addSphericalStrip(baseY, rIn, rOut, x0, x1, a0, a1 float64, xSegs, aSegs int) {
	if xSegs < 1 {
		xSegs = 1
	}
	if aSegs < 2 {
		aSegs = 2
	}
	if x1 <= x0 {
		return
	}
	ptOn := func(r, x, alpha float64) mobdmVec3 {
		rem := r*r - x*x
		if rem < 0.01 {
			rem = 0.01
		}
		ryz := math.Sqrt(rem)
		return mobdmVec3{x, baseY + ryz*math.Sin(alpha), ryz * math.Cos(alpha)}
	}
	for ix := range xSegs {
		fx0 := x0 + (x1-x0)*float64(ix)/float64(xSegs)
		fx1 := x0 + (x1-x0)*float64(ix+1)/float64(xSegs)
		for ia := range aSegs {
			fa0 := a0 + (a1-a0)*float64(ia)/float64(aSegs)
			fa1 := a0 + (a1-a0)*float64(ia+1)/float64(aSegs)

			// Outer face (+X x +alpha points outward on +Z hemisphere).
			o00 := ptOn(rOut, fx0, fa0)
			o10 := ptOn(rOut, fx1, fa0)
			o11 := ptOn(rOut, fx1, fa1)
			o01 := ptOn(rOut, fx0, fa1)
			b.addQuad(o00, o10, o11, o01)

			// Inner face (reversed winding).
			i00 := ptOn(rIn, fx0, fa0)
			i10 := ptOn(rIn, fx1, fa0)
			i11 := ptOn(rIn, fx1, fa1)
			i01 := ptOn(rIn, fx0, fa1)
			b.addQuad(i00, i01, i11, i10)

			// Side walls along x0 and x1.
			if ix == 0 {
				b.addQuad(i00, o00, o01, i01)
			}
			if ix == xSegs-1 {
				b.addQuad(o10, i10, i11, o11)
			}
			// End caps along a0 and a1.
			if ia == 0 {
				b.addQuad(i00, i10, o10, o00)
			}
			if ia == aSegs-1 {
				b.addQuad(o01, o11, i11, i01)
			}
		}
	}
}

func (b *mobdmMeshBuf) scaleNonUniformAndGround(sx, sy, sz, minY float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.positions {
		p := b.positions[i]
		b.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32((float64(p.Y) - minY) * sy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.normals[i]
		nv := mobdmVec3{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ}.norm()
		b.normals[i] = nv.to32()
	}
}

func (b *mobdmMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

// --- Material Buffers & Palettes ---

type mobdmBuffers struct {
	tower     mobdmMeshBuf
	dome      mobdmMeshBuf
	trim      mobdmMeshBuf
	shutter   mobdmMeshBuf
	telescope mobdmMeshBuf
	mount     mobdmMeshBuf
	door      mobdmMeshBuf
	lens      mobdmMeshBuf
	beacon    mobdmMeshBuf
}

func (bs *mobdmBuffers) allBufs() []*mobdmMeshBuf {
	return []*mobdmMeshBuf{
		&bs.tower, &bs.dome, &bs.trim, &bs.shutter,
		&bs.telescope, &bs.mount, &bs.door, &bs.lens, &bs.beacon,
	}
}

type mobdmPalette struct {
	towerRGB     [3]float64
	towerMetal   float32
	towerRough   float32
	domeRGB      [3]float64
	domeMetal    float32
	domeRough    float32
	trimRGB      [3]float64
	trimMetal    float32
	trimRough    float32
	shutterRGB   [3]float64
	shutterMetal float32
	shutterRough float32
	scopeRGB     [3]float64
	scopeMetal   float32
	scopeRough   float32
	mountRGB     [3]float64
	mountMetal   float32
	mountRough   float32
	doorRGB      [3]float64
	doorMetal    float32
	doorRough    float32
	beaconRGB    [3]float64
	beaconEmiss  [3]float64
}

func mobdmStylePalette(style string) mobdmPalette {
	switch style {
	case mobdmStyleModern:
		return mobdmPalette{
			towerRGB:     [3]float64{0.88, 0.90, 0.93},
			towerMetal:   0.35,
			towerRough:   0.42,
			domeRGB:      [3]float64{0.82, 0.85, 0.89},
			domeMetal:    0.82,
			domeRough:    0.22,
			trimRGB:      [3]float64{0.26, 0.29, 0.34},
			trimMetal:    0.80,
			trimRough:    0.32,
			shutterRGB:   [3]float64{0.75, 0.78, 0.82},
			shutterMetal: 0.56,
			shutterRough: 0.35,
			scopeRGB:     [3]float64{0.21, 0.24, 0.29},
			scopeMetal:   0.64,
			scopeRough:   0.34,
			mountRGB:     [3]float64{0.28, 0.31, 0.36},
			mountMetal:   0.82,
			mountRough:   0.30,
			doorRGB:      [3]float64{0.34, 0.38, 0.43},
			doorMetal:    0.76,
			doorRough:    0.36,
			beaconRGB:    [3]float64{1.00, 0.22, 0.16},
			beaconEmiss:  [3]float64{2.20, 0.28, 0.18},
		}
	case mobdmStyleSteampunk:
		return mobdmPalette{
			towerRGB:     [3]float64{0.44, 0.34, 0.25},
			towerMetal:   0.48,
			towerRough:   0.60,
			domeRGB:      [3]float64{0.72, 0.44, 0.23},
			domeMetal:    0.84,
			domeRough:    0.30,
			trimRGB:      [3]float64{0.84, 0.65, 0.26},
			trimMetal:    0.90,
			trimRough:    0.24,
			shutterRGB:   [3]float64{0.58, 0.32, 0.18},
			shutterMetal: 0.82,
			shutterRough: 0.34,
			scopeRGB:     [3]float64{0.86, 0.67, 0.28},
			scopeMetal:   0.92,
			scopeRough:   0.20,
			mountRGB:     [3]float64{0.30, 0.24, 0.18},
			mountMetal:   0.78,
			mountRough:   0.38,
			doorRGB:      [3]float64{0.31, 0.17, 0.11},
			doorMetal:    0.26,
			doorRough:    0.56,
			beaconRGB:    [3]float64{1.00, 0.66, 0.22},
			beaconEmiss:  [3]float64{2.00, 0.95, 0.24},
		}
	default: // classic
		return mobdmPalette{
			towerRGB:     [3]float64{0.73, 0.70, 0.63},
			towerMetal:   0.04,
			towerRough:   0.84,
			domeRGB:      [3]float64{0.34, 0.56, 0.50},
			domeMetal:    0.66,
			domeRough:    0.42,
			trimRGB:      [3]float64{0.20, 0.22, 0.24},
			trimMetal:    0.78,
			trimRough:    0.44,
			shutterRGB:   [3]float64{0.26, 0.42, 0.38},
			shutterMetal: 0.68,
			shutterRough: 0.46,
			scopeRGB:     [3]float64{0.80, 0.61, 0.25},
			scopeMetal:   0.88,
			scopeRough:   0.24,
			mountRGB:     [3]float64{0.16, 0.17, 0.19},
			mountMetal:   0.72,
			mountRough:   0.52,
			doorRGB:      [3]float64{0.36, 0.22, 0.12},
			doorMetal:    0.05,
			doorRough:    0.72,
			beaconRGB:    [3]float64{1.00, 0.76, 0.36},
			beaconEmiss:  [3]float64{1.80, 1.05, 0.35},
		}
	}
}

func mobdmSRGBToLinear(rgb [3]float64, alpha float32) math3d.Vec4 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(rgb[0]), Y: conv(rgb[1]), Z: conv(rgb[2]), W: alpha}
}

func mobdmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

// --- Observatory Assembly ---

// Canonical proportions before scaling to (opts.Width, opts.Height, opts.Depth).
type mobdmLayout struct {
	plinthR    float64
	towerR     float64
	towerH     float64
	catwalkR   float64
	domeBaseY  float64
	domeR      float64
	slitHalfW  float64
	shutterW   float64
	domeArchA1 float64
}

func mobdmBuildTower(bs *mobdmBuffers, lay mobdmLayout, opts mobdmOptions, rng *rand.Rand) {
	// Stepped foundation plinth grounded at y = 0.
	plinthSides := 32
	if opts.Style == mobdmStyleClassic {
		plinthSides = 16
	}
	bs.tower.addFrustum(0, 0, 0.0, 0.32, lay.plinthR+0.22, lay.plinthR+0.14, plinthSides, math.Pi/float64(plinthSides), true, true)
	bs.tower.addFrustum(0, 0, 0.32, 0.62, lay.plinthR, lay.towerR+0.14, plinthSides, math.Pi/float64(plinthSides), false, true)

	// Main cylindrical drum tower (hollow upper rim with interior observatory floor).
	drumSides := 36
	bs.tower.addFrustum(0, 0, 0.62, lay.towerH, lay.towerR, lay.towerR, drumSides, 0, false, false)
	// Interior floor slab at y = lay.towerH - 0.35 so looking through the slit sees an interior deck.
	bs.tower.addFrustum(0, 0, lay.towerH-0.55, lay.towerH-0.30, lay.towerR-0.12, lay.towerR-0.12, drumSides, 0, true, true)
	// Top drum parapet wall ring.
	bs.tower.addAnnulus(0, 0, lay.towerH-0.30, lay.towerH, lay.towerR-0.32, lay.towerR+0.04, drumSides, 0)

	// Style-specific exterior architectural treatment.
	switch opts.Style {
	case mobdmStyleClassic:
		// Dressed ashlar horizontal stone courses.
		for i := 0; i < 6; i++ {
			y0 := 0.95 + float64(i)*0.72
			jitter := (rng.Float64() - 0.5) * 0.015
			bs.tower.addFrustum(0, 0, y0, y0+0.12, lay.towerR+0.045+jitter, lay.towerR+0.045+jitter, drumSides, 0, true, true)
		}
		// Vertical stone pilasters around the drum (skip front door sector near -Z).
		for i := range 12 {
			ang := 2 * math.Pi * float64(i) / 12.0
			// Entry is at -Z (ang == 3*pi/2 in (cos,sin) where X=cos, Z=sin -> Z=-1 at 3*pi/2).
			if math.Abs(math.Sin(ang)+1.0) < 0.08 {
				continue
			}
			px := (lay.towerR + 0.06) * math.Cos(ang)
			pz := (lay.towerR + 0.06) * math.Sin(ang)
			bs.tower.addOrientedBox(mobdmVec3{px, 0.62 + (lay.towerH-0.92)*0.5, pz}, 0.26, lay.towerH-0.92, 0.18, 0, -ang+math.Pi/2, 0)
		}
		// Projecting classical cornice below catwalk.
		bs.tower.addFrustum(0, 0, lay.towerH-0.46, lay.towerH-0.28, lay.towerR+0.05, lay.towerR+0.26, drumSides, 0, true, true)

		// Tall arched observatory windows around the drum.
		for _, deg := range []float64{-120, -60, 0, 60, 120} {
			ang := deg * math.Pi / 180.0 // 0 is +Z, +/-180 is -Z
			mobdmAddClassicWindow(bs, lay.towerR, 2.75, ang, opts.Lit)
		}

	case mobdmStyleModern:
		// Vertical fluted metal cladding ribs evenly spaced around cylinder.
		for i := range 36 {
			ang := 2 * math.Pi * float64(i) / 36.0
			if math.Sin(ang) < -0.92 {
				continue // door bay at -Z
			}
			px := (lay.towerR + 0.05) * math.Cos(ang)
			pz := (lay.towerR + 0.05) * math.Sin(ang)
			bs.tower.addOrientedBox(mobdmVec3{px, 0.62 + (lay.towerH-0.82)*0.5, pz}, 0.09, lay.towerH-0.82, 0.11, 0, -ang+math.Pi/2, 0)
		}
		// Horizontal aluminum expansion bands.
		for _, yh := range []float64{2.1, 3.6, lay.towerH - 0.35} {
			bs.trim.addFrustum(0, 0, yh, yh+0.09, lay.towerR+0.09, lay.towerR+0.09, drumSides, 0, true, true)
		}
		// Recessed ventilation louvers on +X and -X flanks.
		for _, side := range []float64{-1, 1} {
			for k := range 5 {
				yl := 2.4 + float64(k)*0.18
				bs.trim.addOrientedBox(mobdmVec3{side * (lay.towerR + 0.06), yl, 0}, 0.12, 0.08, 1.15, 0, 0, side*0.22)
			}
		}
		// Exterior technical equipment cabinet at +X/-Z quadrant.
		bs.trim.addBox(mobdmVec3{lay.towerR + 0.25, 1.25, -1.1}, 0.55, 1.30, 0.95)
		bs.tower.addBox(mobdmVec3{lay.towerR + 0.28, 1.25, -1.1}, 0.52, 1.20, 0.85)

	case mobdmStyleSteampunk:
		// Heavy riveted bronze-iron horizontal strapping bands.
		for _, yh := range []float64{1.2, 2.5, 3.8, lay.towerH - 0.42} {
			bs.trim.addFrustum(0, 0, yh, yh+0.14, lay.towerR+0.09, lay.towerR+0.09, drumSides, 0, true, true)
			// Rivet studs along the strap.
			for r := range 24 {
				ang := 2*math.Pi*float64(r)/24.0 + rng.Float64()*0.02
				rx := (lay.towerR + 0.12) * math.Cos(ang)
				rz := (lay.towerR + 0.12) * math.Sin(ang)
				bs.trim.addSphere(mobdmVec3{rx, yh + 0.07, rz}, 0.042, 4, 6)
			}
		}
		// Brass-framed circular porthole windows around the tower.
		for _, deg := range []float64{-120, -60, 0, 60, 120} {
			ang := deg * math.Pi / 180.0
			mobdmAddSteampunkPorthole(bs, lay.towerR, 3.10, ang, opts.Lit)
		}
		// Exterior vertical brass pressure conduits with flange collars.
		for _, deg := range []float64{-142, -90, 90, 142} {
			ang := deg * math.Pi / 180.0
			px := (lay.towerR + 0.18) * math.Sin(ang)
			pz := (lay.towerR + 0.18) * math.Cos(ang)
			bs.trim.addCylinderBetween(mobdmVec3{px, 0.55, pz}, mobdmVec3{px, lay.towerH - 0.15, pz}, 0.09, 0.09, 10, true, true)
			for _, cy := range []float64{1.5, 2.8, 4.1} {
				bs.trim.addFrustum(px, pz, cy-0.05, cy+0.05, 0.14, 0.14, 10, 0, true, true)
			}
		}
		// Twin copper exhaust chimneys on rear flanks.
		for _, side := range []float64{-1, 1} {
			cx := side * (lay.towerR + 0.34) * 0.76
			cz := -(lay.towerR + 0.34) * 0.65
			bs.mount.addCylinderBetween(mobdmVec3{cx, 0.62, cz}, mobdmVec3{cx, lay.towerH + 1.15, cz}, 0.16, 0.13, 12, true, true)
			bs.trim.addFrustum(cx, cz, lay.towerH+1.10, lay.towerH+1.34, 0.13, 0.24, 12, 0, true, true)
		}
	}

	// Entry portal on -Z face.
	mobdmBuildEntryPortal(bs, lay, opts)

	// Perimeter catwalk deck, support brackets, and guardrails.
	mobdmBuildCatwalk(bs, lay, opts)
}

func mobdmAddClassicWindow(bs *mobdmBuffers, towerR, centerY, azFromPosZ float64, lit bool) {
	sx, cz := math.Sin(azFromPosZ), math.Cos(azFromPosZ)
	r := towerR + 0.04
	pos := mobdmVec3{r * sx, centerY, r * cz}
	// Stone sill & arch surround.
	bs.tower.addOrientedBox(mobdmVec3{(r + 0.06) * sx, centerY - 0.72, (r + 0.06) * cz}, 0.96, 0.14, 0.24, 0, azFromPosZ, 0)
	bs.trim.addOrientedBox(pos, 0.80, 1.38, 0.12, 0, azFromPosZ, 0)
	// Mullion bars.
	bs.trim.addOrientedBox(mobdmVec3{(r + 0.05) * sx, centerY, (r + 0.05) * cz}, 0.06, 1.28, 0.06, 0, azFromPosZ, 0)
	bs.trim.addOrientedBox(mobdmVec3{(r + 0.05) * sx, centerY + 0.10, (r + 0.05) * cz}, 0.72, 0.06, 0.06, 0, azFromPosZ, 0)
	// Window pane.
	panePos := mobdmVec3{(r + 0.03) * sx, centerY, (r + 0.03) * cz}
	if lit {
		bs.beacon.addOrientedBox(panePos, 0.68, 1.24, 0.04, 0, azFromPosZ, 0)
	} else {
		bs.lens.addOrientedBox(panePos, 0.68, 1.24, 0.04, 0, azFromPosZ, 0)
	}
}

func mobdmAddSteampunkPorthole(bs *mobdmBuffers, towerR, centerY, azFromPosZ float64, lit bool) {
	sx, cz := math.Sin(azFromPosZ), math.Cos(azFromPosZ)
	r := towerR + 0.06
	center := mobdmVec3{r * sx, centerY, r * cz}
	// Brass porthole torus ring facing outward.
	bs.trim.addTorus(center, 0.42, 0.075, 16, 8, math.Pi/2, azFromPosZ, 0)
	// Crossed brass bars.
	bs.trim.addOrientedBox(mobdmVec3{(r + 0.05) * sx, centerY, (r + 0.05) * cz}, 0.78, 0.05, 0.05, 0, azFromPosZ, 0)
	bs.trim.addOrientedBox(mobdmVec3{(r + 0.05) * sx, centerY, (r + 0.05) * cz}, 0.05, 0.78, 0.05, 0, azFromPosZ, 0)
	// Glass disk inside porthole.
	pIn := mobdmVec3{(r - 0.03) * sx, centerY, (r - 0.03) * cz}
	pOut := mobdmVec3{(r + 0.03) * sx, centerY, (r + 0.03) * cz}
	if lit {
		bs.beacon.addCylinderBetween(pIn, pOut, 0.36, 0.36, 14, true, true)
	} else {
		bs.lens.addCylinderBetween(pIn, pOut, 0.36, 0.36, 14, true, true)
	}
}

func mobdmBuildEntryPortal(bs *mobdmBuffers, lay mobdmLayout, opts mobdmOptions) {
	zFace := -lay.towerR
	// Three entry steps grounded at y = 0.
	bs.tower.addBox(mobdmVec3{0, 0.11, zFace - 0.68}, 1.95, 0.22, 0.90)
	bs.tower.addBox(mobdmVec3{0, 0.32, zFace - 0.48}, 1.75, 0.20, 0.65)
	bs.tower.addBox(mobdmVec3{0, 0.52, zFace - 0.28}, 1.60, 0.20, 0.48)

	// Portal frame / surround.
	bs.tower.addBox(mobdmVec3{-0.76, 1.78, zFace - 0.14}, 0.24, 2.34, 0.42)
	bs.tower.addBox(mobdmVec3{0.76, 1.78, zFace - 0.14}, 0.24, 2.34, 0.42)
	bs.tower.addBox(mobdmVec3{0, 2.98, zFace - 0.18}, 1.88, 0.26, 0.52)

	// Recessed door leaf.
	bs.door.addBox(mobdmVec3{0, 1.72, zFace - 0.04}, 1.28, 2.22, 0.14)
	// Door frame trim & handle.
	bs.trim.addBox(mobdmVec3{0.44, 1.62, zFace - 0.14}, 0.07, 0.24, 0.08)

	switch opts.Style {
	case mobdmStyleClassic:
		// Arched keystone pediment + wrought-iron entry lanterns flanking the door.
		bs.tower.addBox(mobdmVec3{0, 3.22, zFace - 0.18}, 1.36, 0.24, 0.46)
		for _, side := range []float64{-1, 1} {
			lx := side * 0.98
			bs.trim.addBox(mobdmVec3{lx, 2.35, zFace - 0.24}, 0.08, 0.08, 0.26)
			bs.trim.addFrustum(lx, zFace-0.34, 2.48, 2.60, 0.12, 0.03, 6, 0, true, true)
			if opts.Lit {
				bs.beacon.addSphere(mobdmVec3{lx, 2.36, zFace - 0.34}, 0.09, 6, 8)
			} else {
				bs.lens.addSphere(mobdmVec3{lx, 2.36, zFace - 0.34}, 0.09, 6, 8)
			}
		}
	case mobdmStyleModern:
		// Sleek cantilevered steel entry awning with recessed downlight.
		bs.trim.addBox(mobdmVec3{0, 3.06, zFace - 0.58}, 2.10, 0.12, 1.15)
		if opts.Lit {
			bs.beacon.addBox(mobdmVec3{0, 2.99, zFace - 0.55}, 1.40, 0.03, 0.12)
		}
	case mobdmStyleSteampunk:
		// Heavy brass vault arch ring & gear-wheel handle.
		bs.trim.addTorus(mobdmVec3{0, 1.72, zFace - 0.14}, 0.26, 0.04, 14, 6, math.Pi/2, 0, 0)
		bs.trim.addBox(mobdmVec3{0, 3.16, zFace - 0.22}, 1.98, 0.22, 0.56)
		for _, side := range []float64{-1, 1} {
			bs.trim.addSphere(mobdmVec3{side * 0.82, 3.16, zFace - 0.50}, 0.08, 5, 8)
		}
	}
}

func mobdmBuildCatwalk(bs *mobdmBuffers, lay mobdmLayout, opts mobdmOptions) {
	deckY := lay.towerH - 0.26
	// Circular cantilevered catwalk deck.
	bs.trim.addAnnulus(0, 0, deckY, deckY+0.12, lay.towerR-0.02, lay.catwalkR, 36, 0)

	// Under-deck radial support brackets / corbels.
	numBrackets := 16
	for i := range numBrackets {
		ang := 2 * math.Pi * float64(i) / float64(numBrackets)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mobdmVec3{(lay.towerR - 0.04) * ca, deckY - 0.44, (lay.towerR - 0.04) * sa}
		p1 := mobdmVec3{(lay.catwalkR - 0.08) * ca, deckY, (lay.catwalkR - 0.08) * sa}
		bs.trim.addCylinderBetween(p0, p1, 0.055, 0.045, 6, true, true)
	}

	// Perimeter stanchion posts & dual handrail rings.
	railR := lay.catwalkR - 0.06
	railH := 0.96
	numPosts := 24
	for i := range numPosts {
		ang := 2 * math.Pi * float64(i) / float64(numPosts)
		px := railR * math.Cos(ang)
		pz := railR * math.Sin(ang)
		bs.trim.addCylinderBetween(mobdmVec3{px, deckY + 0.12, pz}, mobdmVec3{px, deckY + 0.12 + railH, pz}, 0.032, 0.028, 6, true, true)
		if opts.Style == mobdmStyleSteampunk && i%2 == 0 {
			bs.trim.addSphere(mobdmVec3{px, deckY + 0.12 + railH + 0.04, pz}, 0.055, 5, 6)
		}
	}
	bs.trim.addTorus(mobdmVec3{0, deckY + 0.12 + railH, 0}, railR, 0.034, 40, 8, 0, 0, 0)
	bs.trim.addTorus(mobdmVec3{0, deckY + 0.12 + railH*0.52, 0}, railR, 0.024, 40, 6, 0, 0, 0)
}

func mobdmBuildDomeAndShutters(bs *mobdmBuffers, lay mobdmLayout, opts mobdmOptions, rng *rand.Rand) {
	// Heavy machined azimuth rotation track collar at dome base.
	bs.mount.addAnnulus(0, 0, lay.domeBaseY-0.22, lay.domeBaseY+0.04, lay.towerR-0.28, lay.domeR+0.12, 40, 0)
	bs.trim.addTorus(mobdmVec3{0, lay.domeBaseY + 0.04, 0}, lay.domeR+0.06, 0.085, 44, 8, 0, 0, 0)

	// Exposed equatorial azimuth gear teeth (subtle in classic/modern, bold gilded gear ring in steampunk).
	numTeeth := 36
	toothLen := 0.11
	toothH := 0.12
	if opts.Style == mobdmStyleSteampunk {
		numTeeth = 44
		toothLen = 0.22
		toothH = 0.20
	}
	for i := range numTeeth {
		ang := 2 * math.Pi * float64(i) / float64(numTeeth)
		r := lay.domeR + 0.08 + toothLen*0.5
		bs.trim.addOrientedBox(mobdmVec3{r * math.Cos(ang), lay.domeBaseY - 0.08, r * math.Sin(ang)}, toothLen, toothH, 0.11, 0, -ang, 0)
	}

	// Double-walled segmented hemisphere dome with observation slit cut out on +Z side.
	rOut := lay.domeR
	rIn := lay.domeR - 0.14
	azSegs := 44
	latSegs := 16
	slitHalfW := lay.slitHalfW
	zCutBack := -lay.domeR * math.Sin(lay.domeArchA1-math.Pi/2)

	for ia := range azSegs {
		az0 := 2 * math.Pi * float64(ia) / float64(azSegs)
		az1 := 2 * math.Pi * float64(ia+1) / float64(azSegs)
		azMid := 0.5 * (az0 + az1)
		for il := range latSegs {
			lat0 := 0.5 * math.Pi * float64(il) / float64(latSegs)
			lat1 := 0.5 * math.Pi * float64(il+1) / float64(latSegs)
			latMid := 0.5 * (lat0 + lat1)

			// Check if this panel falls inside the vertical viewing slit.
			cx := rOut * math.Cos(latMid) * math.Sin(azMid)
			cz := rOut * math.Cos(latMid) * math.Cos(azMid)
			if cz > zCutBack && math.Abs(cx) < slitHalfW-0.02 {
				continue
			}

			pt := func(r, az, lat float64) mobdmVec3 {
				cl, sl := math.Cos(lat), math.Sin(lat)
				return mobdmVec3{r * cl * math.Sin(az), lay.domeBaseY + r*sl, r * cl * math.Cos(az)}
			}
			// Outer hemisphere panel (CCW outward).
			o00 := pt(rOut, az0, lat0)
			o10 := pt(rOut, az1, lat0)
			o11 := pt(rOut, az1, lat1)
			o01 := pt(rOut, az0, lat1)
			bs.dome.addQuad(o00, o10, o11, o01)

			// Inner hemisphere lining (CCW inward).
			i00 := pt(rIn, az0, lat0)
			i10 := pt(rIn, az1, lat0)
			i11 := pt(rIn, az1, lat1)
			i01 := pt(rIn, az0, lat1)
			bs.dome.addQuad(i00, i01, i11, i10)
		}
	}

	// Solid curved slit-edge cheek arches framing left (-slitHalfW) and right (+slitHalfW) edges of the viewing slot.
	cheekW := 0.16
	bs.trim.addSphericalStrip(lay.domeBaseY, rIn-0.02, rOut+0.08, slitHalfW-0.04, slitHalfW-0.04+cheekW, 0.0, lay.domeArchA1, 1, 20)
	bs.trim.addSphericalStrip(lay.domeBaseY, rIn-0.02, rOut+0.08, -(slitHalfW - 0.04 + cheekW), -(slitHalfW - 0.04), 0.0, lay.domeArchA1, 1, 20)
	// Rear slit header beam closing the back of the slot past zenith.
	bs.trim.addSphericalStrip(lay.domeBaseY, rIn-0.02, rOut+0.08, -(slitHalfW + cheekW), slitHalfW+cheekW, lay.domeArchA1-0.06, lay.domeArchA1+0.04, 4, 1)

	// Meridian structural ribs along the dome surface (skip ribs inside the slit).
	numRibs := 16
	if opts.Style == mobdmStyleModern {
		numRibs = 12
	}
	ribPhase := (rng.Float64() - 0.5) * 0.015
	for i := range numRibs {
		az := 2*math.Pi*float64(i)/float64(numRibs) + ribPhase
		sa, ca := math.Sin(az), math.Cos(az)
		ribSteps := 12
		for s := range ribSteps {
			lat0 := 0.5 * math.Pi * float64(s) / float64(ribSteps)
			lat1 := 0.5 * math.Pi * float64(s+1) / float64(ribSteps)
			latMid := 0.5 * (lat0 + lat1)
			cx := rOut * math.Cos(latMid) * sa
			cz := rOut * math.Cos(latMid) * ca
			if cz > zCutBack && math.Abs(cx) < slitHalfW+cheekW {
				continue
			}
			p0 := mobdmVec3{(rOut + 0.03) * math.Cos(lat0) * sa, lay.domeBaseY + (rOut+0.03)*math.Sin(lat0), (rOut + 0.03) * math.Cos(lat0) * ca}
			p1 := mobdmVec3{(rOut + 0.03) * math.Cos(lat1) * sa, lay.domeBaseY + (rOut+0.03)*math.Sin(lat1), (rOut + 0.03) * math.Cos(lat1) * ca}
			ribRad := 0.038
			if opts.Style == mobdmStyleSteampunk {
				ribRad = 0.056
			}
			bs.trim.addCylinderBetween(p0, p1, ribRad, ribRad, 6, true, true)
		}
	}

	// Sliding curved slit-shutter doors controlled by opts.Open (0.0 = closed, 1.0 = fully parted).
	shutterTravel := opts.Open * lay.slitHalfW * 0.96
	shutterRIn := rOut + 0.04
	shutterROut := rOut + 0.14
	// Right shutter (+X) and Left shutter (-X).
	rX0 := shutterTravel
	rX1 := shutterTravel + lay.shutterW
	lX1 := -shutterTravel
	lX0 := -(shutterTravel + lay.shutterW)
	bs.shutter.addSphericalStrip(lay.domeBaseY, shutterRIn, shutterROut, rX0, rX1, 0.01, lay.domeArchA1-0.02, 2, 18)
	bs.shutter.addSphericalStrip(lay.domeBaseY, shutterRIn, shutterROut, lX0, lX1, 0.01, lay.domeArchA1-0.02, 2, 18)

	// Shutter reinforcement ribs along the curved doors.
	for _, alpha := range []float64{0.25, 0.65, 1.05, 1.45} {
		bs.trim.addSphericalStrip(lay.domeBaseY, shutterROut, shutterROut+0.045, rX0+0.02, rX1-0.02, alpha-0.02, alpha+0.02, 1, 1)
		bs.trim.addSphericalStrip(lay.domeBaseY, shutterROut, shutterROut+0.045, lX0+0.02, lX1-0.02, alpha-0.02, alpha+0.02, 1, 1)
	}

	// Horizontal shutter guide rails at the base and upper crown.
	for _, alpha := range []float64{0.05, lay.domeArchA1 - 0.04} {
		bs.trim.addSphericalStrip(lay.domeBaseY, rOut+0.01, rOut+0.06, -(lay.slitHalfW + lay.shutterW + 0.10), lay.slitHalfW+lay.shutterW+0.10, alpha-0.02, alpha+0.02, 8, 1)
	}

	// Style-specific dome crown & exterior accents.
	mobdmBuildDomeAccents(bs, lay, opts, rng)
}

func mobdmBuildDomeAccents(bs *mobdmBuffers, lay mobdmLayout, opts mobdmOptions, rng *rand.Rand) {
	// Rear-crown anchor point behind the slit (azimuth = pi, lat ~ 1.18 rad).
	rearLat := 1.16
	rearY := lay.domeBaseY + lay.domeR*math.Sin(rearLat)
	rearZ := -lay.domeR * math.Cos(rearLat)

	switch opts.Style {
	case mobdmStyleClassic:
		// Decorative lightning rod / brass finial mast on rear crown.
		bs.trim.addCylinderBetween(mobdmVec3{0, rearY - 0.08, rearZ}, mobdmVec3{0, rearY + 0.95, rearZ}, 0.05, 0.018, 8, true, true)
		bs.trim.addSphere(mobdmVec3{0, rearY + 0.55, rearZ}, 0.11, 6, 8)
		if opts.Lit {
			bs.beacon.addSphere(mobdmVec3{0, rearY + 0.98, rearZ}, 0.09, 6, 8)
		}

	case mobdmStyleModern:
		// Red aviation warning beacon mast + anemometer weather sensor.
		bs.trim.addCylinderBetween(mobdmVec3{0, rearY - 0.08, rearZ}, mobdmVec3{0, rearY + 1.20, rearZ}, 0.05, 0.03, 8, true, true)
		bs.trim.addFrustum(0, rearZ, rearY+1.14, rearY+1.24, 0.09, 0.09, 10, 0, true, true)
		if opts.Lit {
			bs.beacon.addSphere(mobdmVec3{0, rearY + 1.32, rearZ}, 0.11, 8, 10)
		} else {
			bs.lens.addSphere(mobdmVec3{0, rearY + 1.32, rearZ}, 0.11, 8, 10)
		}
		// Meteorological mast on -X shoulder.
		mx := -lay.domeR * 0.62
		my := lay.domeBaseY + lay.domeR*0.78
		bs.trim.addCylinderBetween(mobdmVec3{mx, my - 0.08, -0.3}, mobdmVec3{mx, my + 0.85, -0.3}, 0.032, 0.022, 6, true, true)
		vaneAng := rng.Float64() * math.Pi * 2
		bs.trim.addOrientedBox(mobdmVec3{mx, my + 0.80, -0.3}, 0.48, 0.03, 0.03, 0, vaneAng, 0)

	case mobdmStyleSteampunk:
		// Exposed brass astrolabe armillary arc sweeping outside the dome + glowing spire lantern.
		bs.trim.addTorus(mobdmVec3{0, lay.domeBaseY + 0.35, 0}, lay.domeR+0.42, 0.075, 44, 8, 0.38, 0.0, 0.28)
		bs.trim.addTorus(mobdmVec3{0, lay.domeBaseY + 0.35, 0}, lay.domeR+0.28, 0.055, 44, 6, -0.32, 0.4, -0.22)
		// Rear brass spire lantern.
		bs.trim.addCylinderBetween(mobdmVec3{0, rearY - 0.08, rearZ}, mobdmVec3{0, rearY + 1.10, rearZ}, 0.07, 0.035, 8, true, true)
		bs.trim.addFrustum(0, rearZ, rearY+1.05, rearY+1.30, 0.18, 0.04, 8, 0, true, true)
		if opts.Lit {
			bs.beacon.addSphere(mobdmVec3{0, rearY + 0.96, rearZ}, 0.14, 8, 10)
		} else {
			bs.lens.addSphere(mobdmVec3{0, rearY + 0.96, rearZ}, 0.14, 8, 10)
		}
	}
}

func mobdmBuildTelescopeAndMount(bs *mobdmBuffers, lay mobdmLayout, opts mobdmOptions) {
	floorY := lay.towerH - 0.30
	pivot := mobdmVec3{0, lay.domeBaseY + 1.05, 0.15}

	// Central interior concrete/iron pier rising from floor to equatorial head.
	bs.mount.addFrustum(0, 0.15, floorY, floorY+0.35, 0.88, 0.72, 16, 0, true, true)
	bs.mount.addFrustum(0, 0.15, floorY+0.35, pivot.y-0.35, 0.56, 0.44, 16, 0, false, true)

	// Polar equatorial head housing & yoke arms.
	bs.mount.addOrientedBox(mobdmVec3{0, pivot.y - 0.22, 0.10}, 0.72, 0.58, 0.82, -0.52, 0, 0)
	// Twin fork arms cradling the declination axis.
	for _, side := range []float64{-1, 1} {
		bs.mount.addBox(mobdmVec3{side * 0.58, pivot.y - 0.05, 0.15}, 0.18, 0.75, 0.34)
		// Brass/steel declination setting circle on each side.
		bs.trim.addCylinderBetween(
			mobdmVec3{side * 0.67, pivot.y, 0.15},
			mobdmVec3{side * 0.76, pivot.y, 0.15},
			0.34, 0.34, 20, true, true,
		)
	}

	// Telescope optical axis pointing along +Z elevated by opts.Elev degrees.
	elevRad := opts.Elev * math.Pi / 180.0
	axisDir := mobdmVec3{0, math.Sin(elevRad), math.Cos(elevRad)}.norm()
	upOrtho := mobdmVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}.norm()
	rightOrtho := mobdmVec3{1, 0, 0}

	// Counterweight shaft & disks extending below/opposite the optical axis.
	cwEnd := pivot.sub(upOrtho.mul(1.25)).sub(axisDir.mul(0.25))
	bs.mount.addCylinderBetween(pivot, cwEnd, 0.06, 0.06, 10, true, true)
	for _, frac := range []float64{0.68, 0.84} {
		cPos := pivot.add(cwEnd.sub(pivot).mul(frac))
		dDir := cwEnd.sub(pivot).norm()
		bs.mount.addCylinderBetween(cPos.sub(dDir.mul(0.08)), cPos.add(dDir.mul(0.08)), 0.32, 0.32, 16, true, true)
	}

	// Main optical telescope assembly.
	tubeBack := pivot.sub(axisDir.mul(1.45))
	tubeMid := pivot.add(axisDir.mul(1.65))
	tubeFront := pivot.add(axisDir.mul(3.45))
	dewTip := pivot.add(axisDir.mul(4.15))

	switch opts.Style {
	case mobdmStyleModern:
		// Primary mirror cell at rear + open 8-strut optical truss + secondary ring.
		bs.telescope.addCylinderBetween(tubeBack, pivot.add(axisDir.mul(0.45)), 0.54, 0.52, 20, true, true)
		bs.trim.addCylinderBetween(tubeFront.sub(axisDir.mul(0.28)), tubeFront.add(axisDir.mul(0.25)), 0.48, 0.48, 20, true, true)
		// 8 Serrurier truss struts connecting primary cell to secondary cage.
		ringStart := pivot.add(axisDir.mul(0.40))
		ringEnd := tubeFront.sub(axisDir.mul(0.22))
		for i := range 8 {
			a0 := 2 * math.Pi * float64(i) / 8.0
			a1 := 2 * math.Pi * float64(i+1) / 8.0
			pA := ringStart.add(rightOrtho.mul(0.48 * math.Cos(a0))).add(upOrtho.mul(0.48 * math.Sin(a0)))
			pB := ringEnd.add(rightOrtho.mul(0.44 * math.Cos(a1))).add(upOrtho.mul(0.44 * math.Sin(a1)))
			bs.telescope.addCylinderBetween(pA, pB, 0.036, 0.036, 6, true, true)
		}
		// Upper baffle shroud & objective corrector lens.
		bs.telescope.addCylinderBetween(tubeFront, dewTip, 0.48, 0.50, 20, true, false)
		bs.lens.addCylinderBetween(tubeFront.sub(axisDir.mul(0.06)), tubeFront.add(axisDir.mul(0.08)), 0.44, 0.42, 20, true, true)

	case mobdmStyleSteampunk:
		// Oversized multi-stepped ornate brass spyglass with decorative rings.
		bs.telescope.addCylinderBetween(tubeBack, pivot.add(axisDir.mul(0.60)), 0.46, 0.48, 20, true, true)
		bs.telescope.addCylinderBetween(pivot.add(axisDir.mul(0.60)), tubeMid, 0.42, 0.44, 20, true, true)
		bs.telescope.addCylinderBetween(tubeMid, tubeFront, 0.48, 0.52, 20, true, true)
		// Flared ornate brass bell dew shield.
		bs.telescope.addCylinderBetween(tubeFront, dewTip, 0.52, 0.62, 22, true, false)
		for _, d := range []float64{-0.8, 0.6, 1.65, 2.8, 3.45} {
			p := pivot.add(axisDir.mul(d))
			bs.trim.addCylinderBetween(p.sub(axisDir.mul(0.07)), p.add(axisDir.mul(0.07)), 0.55, 0.55, 20, true, true)
		}
		// Objective lens recessed inside bell.
		bs.lens.addCylinderBetween(tubeFront.add(axisDir.mul(0.05)), tubeFront.add(axisDir.mul(0.18)), 0.48, 0.45, 20, true, true)

	default: // classic
		// Long tapered brass optical refractor tube with reinforcement collars.
		bs.telescope.addCylinderBetween(tubeBack, tubeFront, 0.34, 0.44, 22, true, true)
		// Flared dew shield protruding through the dome slit.
		bs.telescope.addCylinderBetween(tubeFront, dewTip, 0.46, 0.49, 22, true, false)
		for _, d := range []float64{-0.9, 0.0, 1.2, 2.4, 3.42} {
			p := pivot.add(axisDir.mul(d))
			bs.trim.addCylinderBetween(p.sub(axisDir.mul(0.05)), p.add(axisDir.mul(0.05)), 0.47, 0.47, 20, true, true)
		}
		// Glossy convex-profile sapphire-coated objective lens.
		bs.lens.addCylinderBetween(tubeFront.add(axisDir.mul(0.04)), tubeFront.add(axisDir.mul(0.16)), 0.42, 0.39, 20, true, true)
	}

	// Parallel finder scope mounted atop-right of the main tube.
	finderOff := rightOrtho.mul(0.42).add(upOrtho.mul(0.40))
	fStart := pivot.sub(axisDir.mul(0.55)).add(finderOff)
	fEnd := pivot.add(axisDir.mul(1.85)).add(finderOff)
	bs.telescope.addCylinderBetween(fStart, fEnd, 0.08, 0.10, 12, true, true)
	bs.lens.addCylinderBetween(fEnd, fEnd.add(axisDir.mul(0.05)), 0.09, 0.08, 12, true, true)
	// Twin finder mounting rings.
	for _, d := range []float64{0.05, 1.15} {
		pTube := pivot.add(axisDir.mul(d))
		pFind := pTube.add(finderOff)
		bs.trim.addCylinderBetween(pTube, pFind, 0.032, 0.032, 6, true, true)
	}

	// Rear focuser drawtube & eyepiece assembly.
	eyeEnd := tubeBack.sub(axisDir.mul(0.55))
	bs.trim.addCylinderBetween(tubeBack, eyeEnd, 0.14, 0.11, 14, true, true)
	bs.mount.addCylinderBetween(eyeEnd, eyeEnd.sub(axisDir.mul(0.18)), 0.08, 0.09, 12, true, true)

	// Interior astronomer control console on the observatory floor.
	consolePos := mobdmVec3{-1.35, floorY + 0.52, -0.85}
	bs.mount.addOrientedBox(consolePos, 1.10, 1.04, 0.62, 0, 0.55, 0)
	if opts.Lit {
		bs.beacon.addOrientedBox(mobdmVec3{-1.32, floorY + 1.07, -0.82}, 0.88, 0.06, 0.42, 0.25, 0.55, 0)
	}
}

func mobdmBuild(opts mobdmOptions) (*scenemodel.Built, mobdmReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))

	lay := mobdmLayout{
		plinthR:    3.78,
		towerR:     3.40,
		towerH:     5.35,
		catwalkR:   4.12,
		domeBaseY:  5.45,
		domeR:      3.55,
		slitHalfW:  0.86,
		shutterW:   0.92,
		domeArchA1: math.Pi*0.5 + 0.36,
	}

	var bs mobdmBuffers
	mobdmBuildTower(&bs, lay, opts, rng)
	mobdmBuildDomeAndShutters(&bs, lay, opts, rng)
	mobdmBuildTelescopeAndMount(&bs, lay, opts)

	// Compute canonical bounding box so we can scale accurately to requested (Width, Height, Depth) and ground at y=0.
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
	if natW < mobdmEps || natH < mobdmEps || natD < mobdmEps {
		return nil, mobdmReport{}, fmt.Errorf("gen mesh observatory: degenerate canonical bounds")
	}

	sx := opts.Width / natW
	sy := opts.Height / natH
	sz := opts.Depth / natD
	for _, buf := range bs.allBufs() {
		buf.scaleNonUniformAndGround(sx, sy, sz, cMin[1])
	}

	pal := mobdmStylePalette(opts.Style)
	towerMat := scenemodel.Material{
		Name:      "observatory_tower",
		BaseColor: mobdmSRGBToLinear(pal.towerRGB, 1.0),
		Metallic:  pal.towerMetal,
		Roughness: pal.towerRough,
	}
	domeMat := scenemodel.Material{
		Name:        "observatory_dome",
		DoubleSided: true,
		BaseColor:   mobdmSRGBToLinear(pal.domeRGB, 1.0),
		Metallic:    pal.domeMetal,
		Roughness:   pal.domeRough,
	}
	trimMat := scenemodel.Material{
		Name:      "observatory_trim",
		BaseColor: mobdmSRGBToLinear(pal.trimRGB, 1.0),
		Metallic:  pal.trimMetal,
		Roughness: pal.trimRough,
	}
	shutterMat := scenemodel.Material{
		Name:      "observatory_shutter",
		BaseColor: mobdmSRGBToLinear(pal.shutterRGB, 1.0),
		Metallic:  pal.shutterMetal,
		Roughness: pal.shutterRough,
	}
	scopeMat := scenemodel.Material{
		Name:        "observatory_telescope",
		DoubleSided: true,
		BaseColor:   mobdmSRGBToLinear(pal.scopeRGB, 1.0),
		Metallic:    pal.scopeMetal,
		Roughness:   pal.scopeRough,
	}
	mountMat := scenemodel.Material{
		Name:      "observatory_mount",
		BaseColor: mobdmSRGBToLinear(pal.mountRGB, 1.0),
		Metallic:  pal.mountMetal,
		Roughness: pal.mountRough,
	}
	doorMat := scenemodel.Material{
		Name:      "observatory_door",
		BaseColor: mobdmSRGBToLinear(pal.doorRGB, 1.0),
		Metallic:  pal.doorMetal,
		Roughness: pal.doorRough,
	}
	lensMat := scenemodel.Material{
		Name:      "observatory_lens",
		BaseColor: mobdmSRGBToLinear([3]float64{0.08, 0.18, 0.36}, 1.0),
		Metallic:  0.18,
		Roughness: 0.06,
	}
	beaconMat := scenemodel.Material{
		Name:      "observatory_beacon",
		BaseColor: mobdmSRGBToLinear(pal.beaconRGB, 1.0),
		Emissive:  math3d.Vec3{X: float32(pal.beaconEmiss[0]), Y: float32(pal.beaconEmiss[1]), Z: float32(pal.beaconEmiss[2])},
		Metallic:  0.05,
		Roughness: 0.22,
	}

	type mobdmPartSpec struct {
		buf *mobdmMeshBuf
		mat scenemodel.Material
	}
	candidates := []mobdmPartSpec{
		{&bs.tower, towerMat},
		{&bs.dome, domeMat},
		{&bs.trim, trimMat},
		{&bs.shutter, shutterMat},
		{&bs.telescope, scopeMat},
		{&bs.mount, mountMat},
		{&bs.door, doorMat},
		{&bs.lens, lensMat},
		{&bs.beacon, beaconMat},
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
		bMin[axis] = mobdmCleanZero(bMin[axis])
		bMax[axis] = mobdmCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("observatorydome_" + opts.Style)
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

	rep := mobdmReport{
		Style:     opts.Style,
		Width:     mobdmCleanZero(opts.Width),
		Depth:     mobdmCleanZero(opts.Depth),
		Height:    mobdmCleanZero(opts.Height),
		Open:      mobdmCleanZero(opts.Open),
		Elev:      mobdmCleanZero(opts.Elev),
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

func mobdmWriteGLB(outPath string, opts mobdmOptions) (mobdmReport, error) {
	built, rep, err := mobdmBuild(opts)
	if err != nil {
		return mobdmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mobdmReport{}, fmt.Errorf("gen mesh observatory: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mobdmReport{}, fmt.Errorf("gen mesh observatory: mkdir: %w", err)
	}
	if err := mobdmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mobdmReport{}, fmt.Errorf("gen mesh observatory: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mobdmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshobservatory-*.tmp")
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
