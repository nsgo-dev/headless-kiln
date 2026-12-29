package meshar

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
	msarDefaultStyle  = "roman"
	msarDefaultWidth  = 5.6
	msarDefaultDepth  = 1.8
	msarDefaultHeight = 6.2
	msarDefaultSeed   = int64(1)

	msarMinWidth  = 1.5
	msarMaxWidth  = 40.0
	msarMinDepth  = 0.5
	msarMaxDepth  = 20.0
	msarMinHeight = 2.0
	msarMaxHeight = 40.0
)

// msarCommand builds the triumphal, gothic-gate and canyon styles of kiln gen mesh arch, the models kiln gen mesh stonearch made before it was merged into arch.
var msarCommand = &clikit.Command{
	Name:   "mesharch",
	Define: msarDefine,
}

type msarOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
}

type msarReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msarResult struct {
	clikit.Result
	msarReport
}

func msarDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msarDefaultStyle, "stone arch `style`: roman, gothic, or canyon")
	fs.Float64Var(&width, "width", msarDefaultWidth, "overall arch `width` in meters (1.5..40)")
	fs.Float64Var(&depth, "depth", msarDefaultDepth, "front-to-back arch `depth` in meters (0.5..20)")
	fs.Float64Var(&height, "height", msarDefaultHeight, "overall arch `height` in meters (2..40)")
	fs.Int64Var(&seed, "seed", msarDefaultSeed, "deterministic PRNG `seed` for weathering, moss, and rock strata")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arch needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "roman", "gothic", "canyon":
		default:
			return clikit.Usagef("-style must be roman, gothic, or canyon, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < msarMinWidth || width > msarMaxWidth {
			return clikit.Usagef("-width must be finite and in [%v, %v], got %v", msarMinWidth, msarMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msarMinDepth || depth > msarMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%v, %v], got %v", msarMinDepth, msarMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msarMinHeight || height > msarMaxHeight {
			return clikit.Usagef("-height must be finite and in [%v, %v], got %v", msarMinHeight, msarMaxHeight, height)
		}

		opts := msarOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		rep, err := msarWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msarResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "mesharch"},
			msarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msarMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

type msarSlot struct {
	spec    msarMatSpec
	builder *msarMeshBuilder
}

type msarMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *msarMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *msarMeshBuilder) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, msarNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *msarMeshBuilder) addTriFlat(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := msarSub(p1, p0)
	e2 := msarSub(p2, p0)
	n := msarCross(e1, e2)
	if msarLen(n) < 1e-9 {
		return
	}
	n = msarNormalize(n)
	i0 := uint32(len(b.pos))
	b.pos = append(b.pos, p0, p1, p2)
	b.nrm = append(b.nrm, n, n, n)
	b.uv = append(b.uv, uv0, uv1, uv2)
	b.idx = append(b.idx, i0, i0+1, i0+2)
}

func (b *msarMeshBuilder) addQuadFlat(p0, p1, p2, p3 math3d.Vec3, uScale, vScale float64) {
	e1 := msarSub(p1, p0)
	e2 := msarSub(p3, p0)
	n := msarCross(e1, e2)
	if msarLen(n) < 1e-9 {
		n = msarCross(msarSub(p2, p0), e2)
		if msarLen(n) < 1e-9 {
			return
		}
	}
	n = msarNormalize(n)
	w := msarLen(e1) * uScale
	h := msarLen(e2) * vScale
	i0 := uint32(len(b.pos))
	b.pos = append(b.pos, p0, p1, p2, p3)
	b.nrm = append(b.nrm, n, n, n, n)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(w), Y: 0},
		math3d.Vec2{X: float32(w), Y: float32(h)},
		math3d.Vec2{X: 0, Y: float32(h)},
	)
	b.idx = append(b.idx, i0, i0+1, i0+2, i0, i0+2, i0+3)
}

// addBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (b *msarMeshBuilder) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	p000 := msarVec(x0, y0, z0)
	p100 := msarVec(x1, y0, z0)
	p110 := msarVec(x1, y1, z0)
	p010 := msarVec(x0, y1, z0)
	p001 := msarVec(x0, y0, z1)
	p101 := msarVec(x1, y0, z1)
	p111 := msarVec(x1, y1, z1)
	p011 := msarVec(x0, y1, z1)

	const uv = 0.5
	// +Z front
	b.addQuadFlat(p001, p101, p111, p011, uv, uv)
	// -Z back
	b.addQuadFlat(p100, p000, p010, p110, uv, uv)
	// +X right
	b.addQuadFlat(p101, p100, p110, p111, uv, uv)
	// -X left
	b.addQuadFlat(p000, p001, p011, p010, uv, uv)
	// +Y top
	b.addQuadFlat(p011, p111, p110, p010, uv, uv)
	// -Y bottom
	b.addQuadFlat(p000, p100, p101, p001, uv, uv)
}

// addCenteredBox appends an axis-aligned box centered at (cx, cy, cz) with sizes (sx, sy, sz).
func (b *msarMeshBuilder) addCenteredBox(cx, cy, cz, sx, sy, sz float64) {
	b.addBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

// addQuadPrismZ extrudes a 2D CCW quad in the XY plane across [z0, z1].
func (b *msarMeshBuilder) addQuadPrismZ(a, c0, c1, d [2]float64, z0, z1 float64) {
	if z1 <= z0 {
		return
	}
	// Ensure CCW winding in XY.
	area := (c0[0]-a[0])*(c1[1]-a[1]) - (c0[1]-a[1])*(c1[0]-a[0]) +
		(c1[0]-a[0])*(d[1]-a[1]) - (c1[1]-a[1])*(d[0]-a[0])
	if math.Abs(area) < 1e-9 {
		return
	}
	if area < 0 {
		c0, d = d, c0
	}
	pts := [4][2]float64{a, c0, c1, d}
	f := [4]math3d.Vec3{
		msarVec(pts[0][0], pts[0][1], z1),
		msarVec(pts[1][0], pts[1][1], z1),
		msarVec(pts[2][0], pts[2][1], z1),
		msarVec(pts[3][0], pts[3][1], z1),
	}
	bk := [4]math3d.Vec3{
		msarVec(pts[0][0], pts[0][1], z0),
		msarVec(pts[1][0], pts[1][1], z0),
		msarVec(pts[2][0], pts[2][1], z0),
		msarVec(pts[3][0], pts[3][1], z0),
	}
	const uv = 0.5
	// Front (+Z) and Back (-Z)
	b.addQuadFlat(f[0], f[1], f[2], f[3], uv, uv)
	b.addQuadFlat(bk[3], bk[2], bk[1], bk[0], uv, uv)
	// Four sides
	for i := range 4 {
		j := (i + 1) % 4
		b.addQuadFlat(bk[i], bk[j], f[j], f[i], uv, uv)
	}
}

// addCylinderY appends a vertical frustum/cylinder along Y from y0 to y1.
func (b *msarMeshBuilder) addCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 <= y0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
		ring0[i] = b.addVertex(msarVec(cx+ca*r0, y0, cz+sa*r0), n, t*2.0*math.Pi*math.Max(r0, r1)*0.5, 0)
		ring1[i] = b.addVertex(msarVec(cx+ca*r1, y1, cz+sa*r1), n, t*2.0*math.Pi*math.Max(r0, r1)*0.5, dy*0.5)
	}
	for i := range segs {
		a0, a1 := ring0[i], ring0[i+1]
		b0, b1 := ring1[i], ring1[i+1]
		b.idx = append(b.idx, a0, b0, b1, a0, b1, a1)
	}

	// Top cap (+Y)
	if r1 > 1e-6 {
		cTop := b.addVertex(msarVec(cx, y1, cz), math3d.Vec3{Y: 1}, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVertex(msarVec(cx+ca*r1, y1, cz+sa*r1), math3d.Vec3{Y: 1}, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, cTop, capRing[j], capRing[i])
		}
	}
	// Bottom cap (-Y)
	if r0 > 1e-6 {
		cBot := b.addVertex(msarVec(cx, y0, cz), math3d.Vec3{Y: -1}, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVertex(msarVec(cx+ca*r0, y0, cz+sa*r0), math3d.Vec3{Y: -1}, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, cBot, capRing[i], capRing[j])
		}
	}
}

// addCylinderZ appends a horizontal cylinder along Z from z0 to z1.
func (b *msarMeshBuilder) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if z1 <= z0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dz := z1 - z0
	dr := r0 - r1
	slopeLen := math.Hypot(dz, dr)
	nz := dr / slopeLen
	nr := dz / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(sa * nr), Z: float32(nz)}
		ring0[i] = b.addVertex(msarVec(cx+ca*r0, cy+sa*r0, z0), n, t*2.0, 0)
		ring1[i] = b.addVertex(msarVec(cx+ca*r1, cy+sa*r1, z1), n, t*2.0, dz*0.5)
	}
	for i := range segs {
		a0, a1 := ring0[i], ring0[i+1]
		b0, b1 := ring1[i], ring1[i+1]
		b.idx = append(b.idx, a0, a1, b1, a0, b1, b0)
	}

	if r1 > 1e-6 {
		cF := b.addVertex(msarVec(cx, cy, z1), math3d.Vec3{Z: 1}, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVertex(msarVec(cx+ca*r1, cy+sa*r1, z1), math3d.Vec3{Z: 1}, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, cF, capRing[i], capRing[j])
		}
	}
	if r0 > 1e-6 {
		cB := b.addVertex(msarVec(cx, cy, z0), math3d.Vec3{Z: -1}, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVertex(msarVec(cx+ca*r0, cy+sa*r0, z0), math3d.Vec3{Z: -1}, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, cB, capRing[j], capRing[i])
		}
	}
}

// addTubeSegment appends a cylindrical strut between two arbitrary 3D points p0 and p1.
func (b *msarMeshBuilder) addTubeSegment(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	axis := msarSub(p1, p0)
	length := msarLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	fwd := msarNormalize(axis)
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(msarDot(fwd, ref))) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	right := msarNormalize(msarCross(fwd, ref))
	up := msarNormalize(msarCross(right, fwd))

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := msarAdd(msarScale(right, ca), msarScale(up, sa))
		v0 := msarAdd(p0, msarScale(radDir, float32(r0)))
		v1 := msarAdd(p1, msarScale(radDir, float32(r1)))
		ring0[i] = b.addVertex(v0, radDir, t*2.0, 0)
		ring1[i] = b.addVertex(v1, radDir, t*2.0, length)
	}
	for i := range segs {
		a0, a1 := ring0[i], ring0[i+1]
		b0, b1 := ring1[i], ring1[i+1]
		b.idx = append(b.idx, a0, b1, a1, a0, b0, b1)
	}
}

// addSphere appends a UV sphere centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *msarMeshBuilder) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 2 || segs < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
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
			nx, ny, nz := sp*ct, cp, sp*st
			p := msarVec(cx+nx*rx, cy+ny*ry, cz+nz*rz)
			n := msarNormalize(msarVec(nx/rx, ny/ry, nz/rz))
			row[s] = b.addVertex(p, n, u*2.0, v)
		}
		grid[r] = row
	}
	for r := range rings {
		for s := range segs {
			a := grid[r][s]
			c := grid[r][s+1]
			d := grid[r+1][s]
			e := grid[r+1][s+1]
			if r > 0 {
				b.idx = append(b.idx, a, c, d)
			}
			if r < rings-1 {
				b.idx = append(b.idx, c, e, d)
			}
		}
	}
}

// addFacetedRock appends an organically perturbed faceted boulder/rock mesh.
// If groundAtZero is true, any vertex with Y < 0 is clamped to Y = 0 for flush terrain seating.
func (b *msarMeshBuilder) addFacetedRock(cx, cy, cz, rx, ry, rz float64, rings, segs int, rng *rand.Rand, rough float64, groundAtZero bool) {
	if rings < 3 || segs < 5 {
		return
	}
	phaseA := rng.Float64() * 6.283
	phaseB := rng.Float64() * 6.283
	phaseC := rng.Float64() * 6.283

	verts := make([][]math3d.Vec3, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]math3d.Vec3, segs)
		for s := range segs {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st

			// Stratified + angular rock perturbation.
			n1 := math.Sin(dx*3.1+phaseA) * math.Cos(dz*2.7+phaseB)
			n2 := math.Sin(dy*6.5+phaseC) * 0.45
			n3 := math.Cos((dx-dz)*4.3 + phaseA*0.7)
			disp := 1.0 + rough*(0.42*n1+0.35*n2+0.23*n3)
			if disp < 0.55 {
				disp = 0.55
			}
			px := cx + dx*rx*disp
			py := cy + dy*ry*disp
			pz := cz + dz*rz*disp
			if groundAtZero && py < 0 {
				py = 0
			}
			row[s] = msarVec(px, py, pz)
		}
		verts[r] = row
	}

	for r := range rings {
		for s := range segs {
			sn := (s + 1) % segs
			p00 := verts[r][s]
			p01 := verts[r][sn]
			p10 := verts[r+1][s]
			p11 := verts[r+1][sn]
			uv00 := math3d.Vec2{X: float32(s) / float32(segs), Y: float32(r) / float32(rings)}
			uv01 := math3d.Vec2{X: float32(s+1) / float32(segs), Y: float32(r) / float32(rings)}
			uv10 := math3d.Vec2{X: float32(s) / float32(segs), Y: float32(r+1) / float32(rings)}
			uv11 := math3d.Vec2{X: float32(s+1) / float32(segs), Y: float32(r+1) / float32(rings)}
			if r > 0 {
				b.addTriFlat(p00, p01, p10, uv00, uv01, uv10)
			}
			if r < rings-1 {
				b.addTriFlat(p01, p11, p10, uv01, uv11, uv10)
			}
		}
	}
}

func msarBuild(opts msarOptions) (*scenemodel.Built, msarReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	var slots []msarSlot

	switch opts.Style {
	case "roman":
		slots = msarBuildRoman(opts, rng)
	case "gothic":
		slots = msarBuildGothic(opts, rng)
	case "canyon":
		slots = msarBuildCanyon(opts, rng)
	default:
		return nil, msarReport{}, fmt.Errorf("gen mesh arch: unsupported style %q", opts.Style)
	}

	// Ensure exact grounding at y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += shift
			}
		}
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.builder.empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}

		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.spec.name,
				BaseColor: sl.spec.color,
				Roughness: float32(sl.spec.roughness),
				Metallic:  float32(sl.spec.metallic),
				Emissive:  sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = msarCleanZero(bMin[axis])
		bMax[axis] = msarCleanZero(bMax[axis])
	}

	nodeName := "stone_arch_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, msarReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := msarReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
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

// msarBuildRoman builds a classical Roman carved travertine stone triumphal archway:
// stepped pier plinths, engaged fluted pilasters, semicircular voussoir arch ring
// with protruding keystone, barrel-vault coffers, dentiled entablature cornice,
// and attic inscription frieze.
func msarBuildRoman(opts msarOptions, rng *rand.Rand) []msarSlot {
	travertine := &msarMeshBuilder{}
	trim := &msarMeshBuilder{}
	frieze := &msarMeshBuilder{}
	weathered := &msarMeshBuilder{}

	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	// Proportions guaranteed to stay valid for all width/height/depth ratios.
	atticH := H * 0.17
	entabH := H * 0.13
	entabBotY := H - atticH - entabH // 0.70 * H
	archR := math.Min(W*0.24, (entabBotY-H*0.18)*0.56)
	if archR < W*0.14 {
		archR = W * 0.14
	}
	span := archR * 2.0
	pierW := (W - span) * 0.5
	springY := entabBotY - archR - math.Min(H*0.04, archR*0.22)
	if springY < H*0.22 {
		springY = H * 0.22
		archR = math.Min(archR, entabBotY-springY-H*0.02)
		span = archR * 2.0
		pierW = (W - span) * 0.5
	}

	plinthH := math.Min(springY*0.28, H*0.13)
	impostH := math.Min(springY*0.08, H*0.04)
	voussoirThick := math.Min(pierW*0.32, archR*0.28)
	if voussoirThick < 0.08 {
		voussoirThick = 0.08
	}

	// 1. Left & right piers: stepped plinths, ashlar pier body, engaged fluted pilasters, impost moldings.
	for _, side := range []float64{-1, 1} {
		xInner := side * (span * 0.5)
		xOuter := side * halfW
		x0, x1 := math.Min(xInner, xOuter), math.Max(xInner, xOuter)
		pierCX := (x0 + x1) * 0.5

		// Stepped pier plinth (3 tiers) with weathered stone bottom footing.
		pad0 := math.Min(pierW*0.12, 0.14)
		pad1 := pad0 * 0.55
		dPad0 := math.Min(D*0.14, 0.18)
		dPad1 := dPad0 * 0.55

		t0H := plinthH * 0.28
		t1H := plinthH * 0.52
		weathered.addBox(x0-pad0, 0, -halfD-dPad0, x1+pad0, t0H, halfD+dPad0)
		travertine.addBox(x0-pad1, t0H, -halfD-dPad1, x1+pad1, t0H+t1H, halfD+dPad1)
		trim.addBox(x0-pad0*0.85, t0H+t1H, -halfD-dPad0*0.85, x1+pad0*0.85, plinthH, halfD+dPad0*0.85)

		// Main pier core shaft from plinth top to entablature soffit (below impost is full pier).
		pierBodyTop := springY - impostH
		// Subtle seeded masonry block courses along pier sides.
		courses := 5
		courseH := (pierBodyTop - plinthH) / float64(courses)
		for c := range courses {
			cy0 := plinthH + float64(c)*courseH
			cy1 := cy0 + courseH
			jit := (rng.Float64() - 0.5) * 0.012
			travertine.addBox(x0-jit, cy0, -halfD, x1+jit, cy1, halfD)
		}

		// Recessed decorative niche panel on outer pier side.
		nicheInset := math.Min(pierW*0.08, 0.06)
		nicheX0 := xOuter - side*nicheInset
		nicheX1 := xOuter + side*0.01
		if nicheX0 > nicheX1 {
			nicheX0, nicheX1 = nicheX1, nicheX0
		}
		frieze.addBox(nicheX0, plinthH+courseH*0.6, -halfD*0.58, nicheX1, pierBodyTop-courseH*0.5, halfD*0.58)

		// Two engaged fluted pilasters on both front (+Z) and back (-Z) faces of each pier.
		pilW := math.Min(pierW*0.24, 0.34)
		pilDepth := math.Min(D*0.10, 0.14)
		pilBaseH := math.Min((pierBodyTop-plinthH)*0.09, 0.16)
		pilCapH := math.Min((pierBodyTop-plinthH)*0.11, 0.20)
		pilOffsets := []float64{-pierW * 0.28, pierW * 0.28}

		for _, zSign := range []float64{-1, 1} {
			for _, ox := range pilOffsets {
				px := pierCX + ox
				zFace := zSign * halfD
				zOut := zFace + zSign*pilDepth
				zMin, zMax := math.Min(zFace, zOut), math.Max(zFace, zOut)

				// Attic base
				trim.addBox(px-pilW*0.62, plinthH, zMin-0.02, px+pilW*0.62, plinthH+pilBaseH*0.55, zMax+0.02)
				trim.addBox(px-pilW*0.54, plinthH+pilBaseH*0.55, zMin-0.01, px+pilW*0.54, plinthH+pilBaseH, zMax+0.01)

				// Fluted shaft: core backing + 4 projecting vertical ribs forming 3 recessed flutes.
				shaftY0 := plinthH + pilBaseH
				shaftY1 := pierBodyTop - pilCapH
				travertine.addBox(px-pilW*0.48, shaftY0, zMin, px+pilW*0.48, shaftY1, zMax)
				ribCount := 4
				ribW := pilW * 0.12
				ribProj := pilDepth * 0.28
				for r := range ribCount {
					frac := float64(r)/float64(ribCount-1) - 0.5
					rx := px + frac*(pilW*0.84)
					if zSign > 0 {
						trim.addBox(rx-ribW*0.5, shaftY0, zMax, rx+ribW*0.5, shaftY1, zMax+ribProj)
					} else {
						trim.addBox(rx-ribW*0.5, shaftY0, zMin-ribProj, rx+ribW*0.5, shaftY1, zMin)
					}
				}

				// Stepped classical capital (echinus + abacus)
				trim.addBox(px-pilW*0.56, shaftY1, zMin-0.015, px+pilW*0.56, shaftY1+pilCapH*0.55, zMax+0.015)
				trim.addBox(px-pilW*0.68, shaftY1+pilCapH*0.55, zMin-0.035, px+pilW*0.68, pierBodyTop, zMax+0.035)
			}
		}

		// Impost molding wrapping the pier at arch spring line.
		impPad := math.Min(pierW*0.09, 0.11)
		impDPad := math.Min(D*0.12, 0.15)
		trim.addBox(x0-impPad*0.6, springY-impostH, -halfD-impDPad*0.6, x1+impPad*0.6, springY-impostH*0.45, halfD+impDPad*0.6)
		trim.addBox(x0-impPad, springY-impostH*0.45, -halfD-impDPad, x1+impPad, springY, halfD+impDPad)
	}

	// 2. Semicircular voussoir arch ring (15 stones), protruding keystone, barrel vault coffers, and spandrels.
	voussoirs := 15
	rIn := archR
	rOut := archR + voussoirThick
	archZPad := math.Min(D*0.045, 0.06)

	for i := range voussoirs {
		a0 := math.Pi * float64(i) / float64(voussoirs)
		a1 := math.Pi * float64(i+1) / float64(voussoirs)
		aMid := 0.5 * (a0 + a1)
		isKeystone := i == voussoirs/2

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		localROut := rOut
		localZPad := archZPad
		if isKeystone {
			localROut = rOut + voussoirThick*0.42
			localZPad = archZPad * 2.6
		} else {
			// Alternating subtle rustication relief + seeded weathering.
			relief := 0.0
			if i%2 == 1 {
				relief = voussoirThick * 0.06
			}
			localROut += relief + (rng.Float64()-0.5)*0.012
		}

		pIn0 := [2]float64{rIn * c0, springY + rIn*s0}
		pIn1 := [2]float64{rIn * c1, springY + rIn*s1}
		pOut1 := [2]float64{localROut * c1, springY + localROut*s1}
		pOut0 := [2]float64{localROut * c0, springY + localROut*s0}

		// Voussoir stone block (trim material).
		trim.addQuadPrismZ(pIn0, pOut0, pOut1, pIn1, -halfD-localZPad, halfD+localZPad)

		// Barrel-vault decorative coffer rib inside the arch soffit.
		if !isKeystone && i%2 == 1 {
			cm, sm := math.Cos(aMid), math.Sin(aMid)
			rCofIn := rIn + 0.005
			rCofOut := rIn + voussoirThick*0.18
			da := (a1 - a0) * 0.30
			ca0, sa0 := math.Cos(aMid-da), math.Sin(aMid-da)
			ca1, sa1 := math.Cos(aMid+da), math.Sin(aMid+da)
			_ = cm
			_ = sm
			frieze.addQuadPrismZ(
				[2]float64{rCofIn * ca0, springY + rCofIn*sa0},
				[2]float64{rCofOut * ca0, springY + rCofOut*sa0},
				[2]float64{rCofOut * ca1, springY + rCofOut*sa1},
				[2]float64{rCofIn * ca1, springY + rCofIn*sa1},
				-halfD*0.68, halfD*0.68,
			)
		}

		// Keystone crown cap.
		if isKeystone {
			capY := springY + localROut
			capW := voussoirThick * 0.95
			trim.addBox(-capW*0.5, capY-0.02, -halfD-localZPad*1.25, capW*0.5, math.Min(capY+voussoirThick*0.24, entabBotY), halfD+localZPad*1.25)
		}

		// Spandrel wall fill connecting extrados of each voussoir up to entabBotY.
		top0 := [2]float64{rOut * c0, entabBotY}
		top1 := [2]float64{rOut * c1, entabBotY}
		ex0 := [2]float64{rOut * c0, springY + rOut*s0}
		ex1 := [2]float64{rOut * c1, springY + rOut*s1}
		if entabBotY > ex0[1]+1e-4 || entabBotY > ex1[1]+1e-4 {
			travertine.addQuadPrismZ(ex0, top0, top1, ex1, -halfD, halfD)
		}
	}

	// Outer spandrel cheek walls from x = ±rOut to x = ±halfW between springY and entabBotY.
	if halfW > rOut+1e-4 {
		travertine.addBox(-halfW, springY, -halfD, -rOut, entabBotY, halfD)
		travertine.addBox(rOut, springY, -halfD, halfW, entabBotY, halfD)
	}

	// Decorative circular victory medallions in the upper spandrel corners (front & back).
	medR := math.Min(pierW*0.28, (entabBotY-springY)*0.22)
	if medR >= 0.08 {
		medX := rIn + pierW*0.42
		medY := entabBotY - medR*1.45
		if medY > springY+medR {
			for _, side := range []float64{-1, 1} {
				for _, zSign := range []float64{-1, 1} {
					z0 := zSign * halfD
					z1 := zSign * (halfD + 0.05)
					if z0 > z1 {
						z0, z1 = z1, z0
					}
					trim.addCylinderZ(side*medX, medY, z0, z1, medR, medR*0.92, 16)
					z2 := zSign * (halfD + 0.05)
					z3 := zSign * (halfD + 0.085)
					if z2 > z3 {
						z2, z3 = z3, z2
					}
					frieze.addCylinderZ(side*medX, medY, z2, z3, medR*0.68, medR*0.62, 16)
				}
			}
		}
	}

	// 3. Dentiled entablature cornice: architrave, sculpted frieze, dentil row, projecting cornice.
	architraveH := entabH * 0.24
	friezeH := entabH * 0.34
	dentilH := entabH * 0.16
	corniceH := entabH - architraveH - friezeH - dentilH

	y := entabBotY
	// Architrave
	trim.addBox(-halfW-0.06, y, -halfD-0.08, halfW+0.06, y+architraveH, halfD+0.08)
	y += architraveH
	// Sculpted frieze band
	frieze.addBox(-halfW-0.03, y, -halfD-0.04, halfW+0.03, y+friezeH, halfD+0.04)
	y += friezeH
	// Dentil bed + individual 3D dentil blocks on front, back, and sides
	trim.addBox(-halfW-0.05, y, -halfD-0.07, halfW+0.05, y+dentilH, halfD+0.07)
	dentilSpan := W + 0.14
	dentilCount := int(math.Max(10, math.Round(dentilSpan/0.24)))
	dentilStep := dentilSpan / float64(dentilCount)
	dentilW := dentilStep * 0.52
	dentilProj := math.Min(D*0.09, 0.12)
	for i := range dentilCount {
		dx := -dentilSpan*0.5 + (float64(i)+0.5)*dentilStep
		trim.addBox(dx-dentilW*0.5, y+dentilH*0.12, halfD+0.07, dx+dentilW*0.5, y+dentilH*0.92, halfD+0.07+dentilProj)
		trim.addBox(dx-dentilW*0.5, y+dentilH*0.12, -halfD-0.07-dentilProj, dx+dentilW*0.5, y+dentilH*0.92, -halfD-0.07)
	}
	y += dentilH
	// Projecting stepped cornice
	corniceOver := math.Min(D*0.18, 0.24)
	trim.addBox(-halfW-corniceOver*0.65, y, -halfD-corniceOver*0.65, halfW+corniceOver*0.65, y+corniceH*0.45, halfD+corniceOver*0.65)
	trim.addBox(-halfW-corniceOver, y+corniceH*0.45, -halfD-corniceOver, halfW+corniceOver, y+corniceH, halfD+corniceOver)
	y += corniceH

	// 4. Attic story & recessed inscription frieze tablet.
	atticCapH := atticH * 0.22
	atticBodyTop := H - atticCapH
	atticW := W * 0.96
	atticD := D * 0.92
	travertine.addBox(-atticW*0.5, y, -atticD*0.5, atticW*0.5, atticBodyTop, atticD*0.5)

	// Projecting attic pedestals aligned with pier pilasters.
	pedW := math.Min(pierW*0.36, 0.42)
	for _, side := range []float64{-1, 1} {
		pedX := side * (span*0.5 + pierW*0.5)
		trim.addBox(pedX-pedW*0.5, y, -atticD*0.5-0.07, pedX+pedW*0.5, atticBodyTop, atticD*0.5+0.07)
	}

	// Central inscription tablet frame and recessed carved stone plaque on front & back.
	tabW := math.Min(span*1.12, atticW*0.56)
	tabH := (atticBodyTop - y) * 0.68
	tabCY := y + (atticBodyTop-y)*0.5
	frameT := math.Min(tabH*0.14, 0.08)
	for _, zSign := range []float64{-1, 1} {
		zBase := zSign * (atticD * 0.5)
		zTrimOut := zBase + zSign*0.06
		zPlaqueOut := zBase + zSign*0.03
		zT0, zT1 := math.Min(zBase, zTrimOut), math.Max(zBase, zTrimOut)
		zP0, zP1 := math.Min(zBase, zPlaqueOut), math.Max(zBase, zPlaqueOut)

		// Frame rails (top, bottom, left, right)
		trim.addBox(-tabW*0.5, tabCY+tabH*0.5-frameT, zT0, tabW*0.5, tabCY+tabH*0.5, zT1)
		trim.addBox(-tabW*0.5, tabCY-tabH*0.5, zT0, tabW*0.5, tabCY-tabH*0.5+frameT, zT1)
		trim.addBox(-tabW*0.5, tabCY-tabH*0.5, zT0, -tabW*0.5+frameT, tabCY+tabH*0.5, zT1)
		trim.addBox(tabW*0.5-frameT, tabCY-tabH*0.5, zT0, tabW*0.5, tabCY+tabH*0.5, zT1)

		// Recessed inscription plaque
		frieze.addBox(-tabW*0.5+frameT, tabCY-tabH*0.5+frameT, zP0, tabW*0.5-frameT, tabCY+tabH*0.5-frameT, zP1)

		// Three subtle horizontal carved inscription relief lines
		for line := -1; line <= 1; line++ {
			ly := tabCY + float64(line)*(tabH*0.19)
			lw := (tabW - frameT*3.2) * (0.88 - 0.10*math.Abs(float64(line)))
			zL0, zL1 := math.Min(zPlaqueOut, zPlaqueOut+zSign*0.014), math.Max(zPlaqueOut, zPlaqueOut+zSign*0.014)
			trim.addBox(-lw*0.5, ly-0.018, zL0, lw*0.5, ly+0.018, zL1)
		}
	}

	// Attic crowning cap reaching y = H.
	trim.addBox(-atticW*0.5-0.10, atticBodyTop, -atticD*0.5-0.10, atticW*0.5+0.10, H-atticCapH*0.45, atticD*0.5+0.10)
	trim.addBox(-atticW*0.5-0.16, H-atticCapH*0.45, -atticD*0.5-0.16, atticW*0.5+0.16, H, atticD*0.5+0.16)

	// Subtle weathered stone base flecks along the footing (seeded).
	footH := plinthH * 0.28
	for range 6 {
		side := 1.0
		if rng.Intn(2) == 0 {
			side = -1.0
		}
		fx := side * (span*0.5 + rng.Float64()*pierW)
		fz := (rng.Float64()*2.0 - 1.0) * (halfD + 0.08)
		weathered.addCenteredBox(fx, footH*0.5, fz, 0.14+rng.Float64()*0.12, footH*0.85, 0.08+rng.Float64()*0.06)
	}

	return []msarSlot{
		{
			spec: msarMatSpec{
				name:      "carved_travertine",
				color:     math3d.Vec4{X: 0.79, Y: 0.74, Z: 0.65, W: 1},
				roughness: 0.78,
				metallic:  0.02,
			},
			builder: travertine,
		},
		{
			spec: msarMatSpec{
				name:      "travertine_trim",
				color:     math3d.Vec4{X: 0.85, Y: 0.80, Z: 0.72, W: 1},
				roughness: 0.68,
				metallic:  0.03,
			},
			builder: trim,
		},
		{
			spec: msarMatSpec{
				name:      "carved_frieze",
				color:     math3d.Vec4{X: 0.67, Y: 0.61, Z: 0.52, W: 1},
				roughness: 0.84,
				metallic:  0.02,
			},
			builder: frieze,
		},
		{
			spec: msarMatSpec{
				name:      "weathered_accent",
				color:     math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.39, W: 1},
				roughness: 0.90,
				metallic:  0.02,
			},
			builder: weathered,
		},
	}
}

// msarBuildGothic builds a medieval cathedral/monastery pointed lancet stone gateway arch:
// stepped buttressed ashlar piers, clustered colonnette jambs, pointed arch voussoirs,
// molded hood dripstone with apex finial, sculpted trefoil spandrel bosses,
// forged iron wall torch brackets with glowing embers, and mossy weathered stone accents.
func msarBuildGothic(opts msarOptions, rng *rand.Rand) []msarSlot {
	ashlar := &msarMeshBuilder{}
	trim := &msarMeshBuilder{}
	moss := &msarMeshBuilder{}
	iron := &msarMeshBuilder{}
	ember := &msarMeshBuilder{}

	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	// Pointed lancet arch proportions.
	parapetH := H * 0.14
	wallTopY := H - parapetH
	springY := H * 0.42
	apexY := wallTopY - H*0.07
	archRise := apexY - springY
	rHalf := math.Min(W*0.23, archRise/1.22)
	if rHalf < W*0.14 {
		rHalf = W * 0.14
	}
	span := rHalf * 2.0
	pierW := (W - span) * 0.5

	// Circular arc geometry for pointed arch:
	// Right-side center (cx, springY) draws left arc from (-rHalf, springY) to (0, apexY).
	arcCX := (archRise*archRise - rHalf*rHalf) / (2.0 * rHalf)
	arcR := arcCX + rHalf
	apexAngle := math.Atan2(archRise, arcCX) // angle from center (arcCX, springY) to apex (0, apexY) is pi - apexAngle

	plinthH := math.Min(springY*0.26, H*0.12)
	voussoirThick := math.Min(pierW*0.28, rHalf*0.26)
	if voussoirThick < 0.08 {
		voussoirThick = 0.08
	}

	// 1. Coursed ashlar piers, stepped outer buttresses, and clustered colonnette jambs.
	for _, side := range []float64{-1, 1} {
		xInner := side * rHalf
		xOuter := side * halfW
		x0, x1 := math.Min(xInner, xOuter), math.Max(xInner, xOuter)

		// Stepped stone plinth with sloped drip ledge.
		pad := math.Min(pierW*0.11, 0.12)
		dPad := math.Min(D*0.12, 0.14)
		ashlar.addBox(x0-pad, 0, -halfD-dPad, x1+pad, plinthH*0.65, halfD+dPad)
		trim.addBox(x0-pad*0.75, plinthH*0.65, -halfD-dPad*0.75, x1+pad*0.75, plinthH, halfD+dPad*0.75)

		// Coursed weathered ashlar blocks up to springY.
		courses := 7
		courseH := (springY - plinthH) / float64(courses)
		for c := range courses {
			cy0 := plinthH + float64(c)*courseH
			cy1 := cy0 + courseH
			jitX := (rng.Float64() - 0.5) * 0.016
			jitZ := (rng.Float64() - 0.5) * 0.016
			ashlar.addBox(x0+jitX, cy0, -halfD+jitZ, x1+jitX, cy1, halfD+jitZ)
		}

		// Stepped outer gothic buttress with weathered cap stones.
		butW := math.Min(pierW*0.36, 0.36)
		butD := D * 0.64
		bx0 := xOuter
		bx1 := xOuter + side*butW
		if bx0 > bx1 {
			bx0, bx1 = bx1, bx0
		}
		ashlar.addBox(bx0, 0, -butD*0.5, bx1, springY*0.72, butD*0.5)
		trim.addBox(bx0-0.02, springY*0.72, -butD*0.5-0.02, bx1+0.02, springY*0.78, butD*0.5+0.02)
		// Upper narrower buttress stage
		ubx0 := xOuter
		ubx1 := xOuter + side*(butW*0.58)
		if ubx0 > ubx1 {
			ubx0, ubx1 = ubx1, ubx0
		}
		ashlar.addBox(ubx0, springY*0.78, -butD*0.42, ubx1, wallTopY*0.92, butD*0.42)
		trim.addBox(ubx0-0.02, wallTopY*0.92, -butD*0.44, ubx1+0.02, wallTopY*0.96, butD*0.44)

		// Clustered colonnette jambs (3 slender shafts per reveal on front and back).
		colR := math.Min(pierW*0.065, 0.065)
		if colR < 0.028 {
			colR = 0.028
		}
		colOffsets := [3][2]float64{
			{-side * colR * 0.8, 0.0},
			{-side * colR * 0.3, colR * 2.1},
			{side * colR * 0.5, colR * 3.8},
		}
		for _, zSign := range []float64{-1, 1} {
			for _, co := range colOffsets {
				cx := xInner + co[0]
				cz := zSign * (halfD - co[1])
				// Molded base
				trim.addCylinderY(cx, cz, plinthH, plinthH+colR*2.0, colR*1.45, colR*1.1, 10)
				// Slender colonnette shaft
				trim.addCylinderY(cx, cz, plinthH+colR*2.0, springY-colR*2.6, colR, colR, 10)
				// Mid-shaft annulet ring
				midY := 0.5 * (plinthH + springY)
				trim.addCylinderY(cx, cz, midY-colR*0.6, midY+colR*0.6, colR*1.32, colR*1.32, 10)
				// Flared foliate bell capital
				trim.addCylinderY(cx, cz, springY-colR*2.6, springY-colR*0.8, colR, colR*1.55, 10)
				trim.addCenteredBox(cx, springY-colR*0.4, cz, colR*3.2, colR*0.8, colR*3.2)
			}
		}

		// Forged iron wall torch brackets on front (+Z) and back (-Z) pier faces.
		torchX := xInner + side*(pierW*0.48)
		torchY := springY * 0.88
		for _, zSign := range []float64{-1, 1} {
			zWall := zSign * halfD
			// Backplate
			plateW := math.Min(pierW*0.22, 0.22)
			plateH := math.Min(springY*0.24, 0.48)
			zP0, zP1 := math.Min(zWall, zWall+zSign*0.03), math.Max(zWall, zWall+zSign*0.03)
			iron.addBox(torchX-plateW*0.5, torchY-plateH*0.5, zP0, torchX+plateW*0.5, torchY+plateH*0.5, zP1)

			// Curved bracket arm extending outward
			armLen := math.Min(D*0.22, 0.34)
			p0 := msarVec(torchX, torchY-plateH*0.32, zWall+zSign*0.02)
			p1 := msarVec(torchX, torchY-plateH*0.06, zWall+zSign*(armLen*0.62))
			p2 := msarVec(torchX, torchY+plateH*0.18, zWall+zSign*armLen)
			iron.addTubeSegment(p0, p1, 0.022, 0.020, 8)
			iron.addTubeSegment(p1, p2, 0.020, 0.024, 8)
			// Upper stabilizing brace
			pTop := msarVec(torchX, torchY+plateH*0.36, zWall+zSign*0.02)
			iron.addTubeSegment(pTop, p2, 0.016, 0.016, 8)

			// Iron torch sconce basket & handle
			tz := zWall + zSign*armLen
			cupBot := torchY + plateH*0.06
			cupTop := cupBot + 0.26
			iron.addCylinderY(torchX, tz, cupBot-0.14, cupBot, 0.024, 0.040, 10)
			iron.addCylinderY(torchX, tz, cupBot, cupTop, 0.045, 0.092, 10)
			// Rim collar
			iron.addCylinderY(torchX, tz, cupTop-0.03, cupTop+0.02, 0.105, 0.105, 10)
			// Glowing ember & flame core
			ember.addSphere(torchX, cupTop+0.06, tz, 0.065, 0.11, 0.065, 6, 8)
		}
	}

	// 2. Pointed lancet arch voussoirs, molded hood dripstone, apex finial, and spandrel fill.
	halfSegs := 8
	hoodInner := arcR + voussoirThick
	hoodOuter := hoodInner + voussoirThick*0.42
	hoodZPad := math.Min(D*0.085, 0.12)

	for _, side := range []float64{-1, 1} {
		// Left half (side == -1) uses center (+arcCX, springY), angles from pi down to pi - apexAngle.
		// Right half (side == +1) uses center (-arcCX, springY), angles from 0 up to apexAngle.
		cx := -side * arcCX
		for i := range halfSegs {
			t0 := float64(i) / float64(halfSegs)
			t1 := float64(i+1) / float64(halfSegs)
			var a0, a1 float64
			if side < 0 {
				a0 = math.Pi - t0*apexAngle
				a1 = math.Pi - t1*apexAngle
			} else {
				a0 = t0 * apexAngle
				a1 = t1 * apexAngle
			}

			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Main pointed voussoir block
			in0 := [2]float64{cx + arcR*c0, springY + arcR*s0}
			in1 := [2]float64{cx + arcR*c1, springY + arcR*s1}
			out1 := [2]float64{cx + hoodInner*c1, springY + hoodInner*s1}
			out0 := [2]float64{cx + hoodInner*c0, springY + hoodInner*s0}
			ashlar.addQuadPrismZ(in0, out0, out1, in1, -halfD-0.02, halfD+0.02)

			// Projecting molded hood dripstone on front & back
			hOut1 := [2]float64{cx + hoodOuter*c1, springY + hoodOuter*s1}
			hOut0 := [2]float64{cx + hoodOuter*c0, springY + hoodOuter*s0}
			trim.addQuadPrismZ(out0, hOut0, hOut1, out1, halfD-0.01, halfD+hoodZPad)
			trim.addQuadPrismZ(out0, hOut0, hOut1, out1, -halfD-hoodZPad, -halfD+0.01)

			// Spandrel wall masonry from hoodInner up to wallTopY
			top0 := [2]float64{out0[0], wallTopY}
			top1 := [2]float64{out1[0], wallTopY}
			if wallTopY > out0[1]+1e-4 || wallTopY > out1[1]+1e-4 {
				ashlar.addQuadPrismZ(out0, top0, top1, out1, -halfD, halfD)
			}
		}

		// Sculpted hood label stop at spring line.
		stopX := side * (rHalf + voussoirThick*1.15)
		for _, zSign := range []float64{-1, 1} {
			trim.addCenteredBox(stopX, springY+0.04, zSign*(halfD+hoodZPad*0.55), voussoirThick*0.75, 0.14, hoodZPad*1.2)
		}
	}

	// Outer spandrel cheek walls above springY.
	spandrelInnerX := rHalf + voussoirThick
	if halfW > spandrelInnerX+1e-4 {
		ashlar.addBox(-halfW, springY, -halfD, -spandrelInnerX, wallTopY, halfD)
		ashlar.addBox(spandrelInnerX, springY, -halfD, halfW, wallTopY, halfD)
	}

	// Pointed apex keystone & crocket finial.
	finialBaseY := apexY + voussoirThick*0.6
	trim.addCenteredBox(0, finialBaseY, 0, voussoirThick*0.9, voussoirThick*1.2, D+hoodZPad*2.2)
	trim.addCylinderY(0, halfD+hoodZPad*0.7, finialBaseY+voussoirThick*0.4, math.Min(wallTopY-0.02, finialBaseY+voussoirThick*1.7), voussoirThick*0.26, 0.02, 8)
	trim.addCylinderY(0, -halfD-hoodZPad*0.7, finialBaseY+voussoirThick*0.4, math.Min(wallTopY-0.02, finialBaseY+voussoirThick*1.7), voussoirThick*0.26, 0.02, 8)

	// 3. Sculpted trefoil spandrel bosses (front & back, left & right).
	bossR := math.Min(pierW*0.30, (wallTopY-springY)*0.20)
	if bossR >= 0.09 {
		bossX := rHalf + pierW*0.46
		bossY := wallTopY - bossR*1.45
		if bossY > springY+bossR {
			for _, side := range []float64{-1, 1} {
				for _, zSign := range []float64{-1, 1} {
					z0, z1 := zSign*halfD, zSign*(halfD+0.055)
					if z0 > z1 {
						z0, z1 = z1, z0
					}
					// Outer circular medallion frame
					trim.addCylinderZ(side*bossX, bossY, z0, z1, bossR, bossR*0.92, 16)
					// 3 trefoil cusps arranged at 120-degree intervals
					z2, z3 := zSign*(halfD+0.05), zSign*(halfD+0.095)
					if z2 > z3 {
						z2, z3 = z3, z2
					}
					for k := range 3 {
						ang := math.Pi*0.5 + float64(k)*2.0*math.Pi/3.0
						lx := side*bossX + math.Cos(ang)*bossR*0.42
						ly := bossY + math.Sin(ang)*bossR*0.42
						trim.addCylinderZ(lx, ly, z2, z3, bossR*0.36, bossR*0.30, 12)
					}
					// Central carved rosette boss
					trim.addSphere(side*bossX, bossY, zSign*(halfD+0.095), bossR*0.22, bossR*0.22, 0.04, 5, 8)
				}
			}
		}
	}

	// 4. Molded stringcourse cornice and crenellated parapet wall up to y = H.
	stringH := parapetH * 0.28
	trim.addBox(-halfW-0.08, wallTopY, -halfD-0.10, halfW+0.08, wallTopY+stringH, halfD+0.10)
	parapetBaseY := wallTopY + stringH
	ashlar.addBox(-halfW, parapetBaseY, -halfD*0.92, halfW, parapetBaseY+parapetH*0.30, halfD*0.92)

	// Crenellations (merlons) across the top reaching y = H.
	merlonY0 := parapetBaseY + parapetH*0.30
	merlonCount := 5
	merlonStep := W / float64(merlonCount)
	merlonW := merlonStep * 0.58
	for i := range merlonCount {
		mx := -halfW + (float64(i)+0.5)*merlonStep
		ashlar.addBox(mx-merlonW*0.5, merlonY0, -halfD*0.92, mx+merlonW*0.5, H-parapetH*0.12, halfD*0.92)
		trim.addBox(mx-merlonW*0.5-0.03, H-parapetH*0.12, -halfD*0.96, mx+merlonW*0.5+0.03, H, halfD*0.96)
	}

	// 5. Mossy weathered stone cushions & lichen patches along ledges (seed-driven).
	mossCount := 14
	for i := range mossCount {
		var mx, my, mz, rx, ry, rz float64
		switch i % 3 {
		case 0: // Plinth ledges
			side := 1.0
			if rng.Intn(2) == 0 {
				side = -1.0
			}
			mx = side * (rHalf + rng.Float64()*pierW)
			my = plinthH + 0.02
			mz = (rng.Float64()*2.0 - 1.0) * (halfD + 0.08)
			rx = 0.14 + rng.Float64()*0.16
			ry = 0.04 + rng.Float64()*0.05
			rz = 0.10 + rng.Float64()*0.12
		case 1: // Stringcourse / parapet ledges
			mx = (rng.Float64()*2.0 - 1.0) * (halfW * 0.90)
			my = parapetBaseY + 0.02
			mz = (halfD + 0.06)
			if rng.Intn(2) == 0 {
				mz = -mz
			}
			rx = 0.18 + rng.Float64()*0.20
			ry = 0.05 + rng.Float64()*0.06
			rz = 0.08 + rng.Float64()*0.08
		default: // Buttress weatherings
			side := 1.0
			if rng.Intn(2) == 0 {
				side = -1.0
			}
			mx = side * (halfW + 0.12)
			my = springY*0.78 + 0.02
			mz = (rng.Float64()*2.0 - 1.0) * (D * 0.28)
			rx = 0.12 + rng.Float64()*0.10
			ry = 0.04 + rng.Float64()*0.05
			rz = 0.12 + rng.Float64()*0.12
		}
		moss.addFacetedRock(mx, my, mz, rx, ry, rz, 4, 7, rng, 0.28, true)
	}

	return []msarSlot{
		{
			spec: msarMatSpec{
				name:      "gothic_ashlar",
				color:     math3d.Vec4{X: 0.54, Y: 0.53, Z: 0.50, W: 1},
				roughness: 0.86,
				metallic:  0.02,
			},
			builder: ashlar,
		},
		{
			spec: msarMatSpec{
				name:      "molded_stone_trim",
				color:     math3d.Vec4{X: 0.64, Y: 0.62, Z: 0.58, W: 1},
				roughness: 0.76,
				metallic:  0.02,
			},
			builder: trim,
		},
		{
			spec: msarMatSpec{
				name:      "mossy_stone",
				color:     math3d.Vec4{X: 0.29, Y: 0.38, Z: 0.22, W: 1},
				roughness: 0.94,
				metallic:  0.01,
			},
			builder: moss,
		},
		{
			spec: msarMatSpec{
				name:      "forged_iron",
				color:     math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1},
				roughness: 0.46,
				metallic:  0.88,
			},
			builder: iron,
		},
		{
			spec: msarMatSpec{
				name:      "torch_ember",
				color:     math3d.Vec4{X: 0.96, Y: 0.42, Z: 0.08, W: 1},
				roughness: 0.32,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.2, Y: 0.9, Z: 0.15},
			},
			builder: ember,
		},
	}
}

// msarBuildCanyon builds a natural open-world eroded red-sandstone desert rock arch bridge:
// stratified wind-carved boulder buttresses, organic irregular curved rock span,
// sedimentary strata ribs, desert lichen shelves, and scattered scree boulders at the feet.
func msarBuildCanyon(opts msarOptions, rng *rand.Rand) []msarSlot {
	sandstone := &msarMeshBuilder{}
	strata := &msarMeshBuilder{}
	scree := &msarMeshBuilder{}
	lichen := &msarMeshBuilder{}

	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5

	// Slight deterministic asymmetry for natural geology.
	crownOffsetX := (rng.Float64() - 0.5) * W * 0.08
	crownOffsetZ := (rng.Float64() - 0.5) * D * 0.14
	noisePhase := rng.Float64() * 6.283

	// 1. Stratified wind-carved boulder buttresses on left and right sides.
	layers := 7
	buttressTopY := H * 0.62
	for _, side := range []float64{-1, 1} {
		baseCX := side * (halfW * 0.72)
		baseCZ := (rng.Float64() - 0.5) * D * 0.08

		for l := range layers {
			t := float64(l) / float64(layers-1)
			ly := (float64(l) + 0.45) * (buttressTopY / float64(layers))
			// Taper inward as layers rise toward the arch haunch.
			cx := baseCX*(1.0-0.16*t) + (rng.Float64()-0.5)*W*0.03
			cz := baseCZ + (rng.Float64()-0.5)*D*0.10
			rx := W * (0.24 - 0.08*t) * (0.90 + rng.Float64()*0.20)
			ry := (buttressTopY / float64(layers)) * (0.82 + rng.Float64()*0.24)
			rz := D * (0.52 - 0.12*t) * (0.90 + rng.Float64()*0.20)

			target := sandstone
			if l%2 == 1 {
				target = strata
				rx *= 1.06
				rz *= 1.05
				ry *= 0.72
			}
			target.addFacetedRock(cx, ly, cz, rx, ry, rz, 5, 10, rng, 0.24, true)
		}
	}

	// 2. Organic irregular curved rock arch span swept along a natural parabolic bridge curve.
	stations := 18
	ringSegs := 12
	rings := make([][]math3d.Vec3, stations+1)

	spanX := halfW * 0.78
	baseY := H * 0.14
	crownY := H * 0.88

	centerAt := func(u float64) math3d.Vec3 {
		// u in [0, 1] from left buttress to right buttress
		s := u*2.0 - 1.0 // [-1, 1]
		x := s*spanX + crownOffsetX*(1.0-s*s)
		// Slightly flattened natural rock arch profile
		archCurve := 1.0 - math.Pow(math.Abs(s), 2.15)
		y := baseY + (crownY-baseY)*archCurve
		z := crownOffsetZ * math.Sin(u*math.Pi)
		return msarVec(x, y, z)
	}

	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations)
		s := u*2.0 - 1.0
		c := centerAt(u)

		// Numerical tangent along span
		du := 0.01
		u0 := math.Max(0, u-du)
		u1 := math.Min(1, u+du)
		tan := msarNormalize(msarSub(centerAt(u1), centerAt(u0)))
		sideZ := math3d.Vec3{Z: 1}
		upDir := msarNormalize(msarCross(sideZ, tan))
		zDir := msarNormalize(msarCross(tan, upDir))

		// Cross-section radii: thick at haunches, leaner and wind-carved at crown.
		edgeFactor := s * s
		radUp := H * (0.095 + 0.065*edgeFactor)
		radZ := D * (0.34 + 0.14*edgeFactor)

		row := make([]math3d.Vec3, ringSegs)
		for j := range ringSegs {
			ang := float64(j) / float64(ringSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)

			// Flatten top slightly like a natural walk-across sandstone bridge deck.
			localUp := sa
			if localUp > 0.35 {
				localUp = 0.35 + (localUp-0.35)*0.65
			}
			// Sedimentary horizontal grooves + wind erosion ripples.
			strataWave := 1.0 + 0.14*math.Sin(float64(c.Y)*5.5+sa*3.0+noisePhase) +
				0.10*math.Cos(u*9.5+ca*2.2+noisePhase*1.3)

			off := msarAdd(
				msarScale(zDir, float32(ca*radZ*strataWave)),
				msarScale(upDir, float32(localUp*radUp*strataWave)),
			)
			p := msarAdd(c, off)
			if p.Y < 0 {
				p.Y = 0
			}
			row[j] = p
		}
		rings[i] = row
	}

	// Stitch swept rock span quads (alternating main sandstone & darker strata ribs).
	for i := range stations {
		target := sandstone
		if i%4 == 2 {
			target = strata
		}
		for j := range ringSegs {
			jn := (j + 1) % ringSegs
			p00 := rings[i][j]
			p01 := rings[i][jn]
			p10 := rings[i+1][j]
			p11 := rings[i+1][jn]
			uv00 := math3d.Vec2{X: float32(i) * 0.4, Y: float32(j) / float32(ringSegs)}
			uv01 := math3d.Vec2{X: float32(i) * 0.4, Y: float32(j+1) / float32(ringSegs)}
			uv10 := math3d.Vec2{X: float32(i+1) * 0.4, Y: float32(j) / float32(ringSegs)}
			uv11 := math3d.Vec2{X: float32(i+1) * 0.4, Y: float32(j+1) / float32(ringSegs)}
			target.addTriFlat(p00, p10, p11, uv00, uv10, uv11)
			target.addTriFlat(p00, p11, p01, uv00, uv11, uv01)
		}
	}

	// Cap both ends of the swept span inside the buttresses so the mesh is watertight.
	for _, endIdx := range []int{0, stations} {
		var cx, cy, cz float64
		for j := range ringSegs {
			cx += float64(rings[endIdx][j].X)
			cy += float64(rings[endIdx][j].Y)
			cz += float64(rings[endIdx][j].Z)
		}
		inv := 1.0 / float64(ringSegs)
		center := msarVec(cx*inv, cy*inv, cz*inv)
		for j := range ringSegs {
			jn := (j + 1) % ringSegs
			if endIdx == 0 {
				sandstone.addTriFlat(center, rings[endIdx][jn], rings[endIdx][j],
					math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
			} else {
				sandstone.addTriFlat(center, rings[endIdx][j], rings[endIdx][jn],
					math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
			}
		}
	}

	// 3. Desert lichen/mineral crust shelves perched on upper span and buttress shoulders.
	for i := range 6 {
		u := 0.22 + float64(i)*0.11
		c := centerAt(u)
		lichen.addFacetedRock(
			float64(c.X)+(rng.Float64()-0.5)*0.25,
			float64(c.Y)+H*0.095,
			float64(c.Z)+(rng.Float64()-0.5)*D*0.25,
			0.18+rng.Float64()*0.18,
			0.03+rng.Float64()*0.04,
			0.14+rng.Float64()*0.14,
			4, 7, rng, 0.25, true,
		)
	}

	// 4. Scattered scree boulders and talus stones clustered around both buttress feet.
	screeCount := 18
	for i := range screeCount {
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		ang := rng.Float64() * 2.0 * math.Pi
		distX := W * (0.14 + rng.Float64()*0.20)
		distZ := D * (0.28 + rng.Float64()*0.44)
		bx := side*(halfW*0.66) + math.Cos(ang)*distX
		bz := math.Sin(ang) * distZ
		rx := 0.16 + rng.Float64()*math.Min(W*0.08, 0.42)
		ry := 0.11 + rng.Float64()*math.Min(H*0.05, 0.28)
		rz := 0.15 + rng.Float64()*math.Min(D*0.18, 0.38)
		by := ry * 0.42
		target := scree
		if i%4 == 0 {
			target = sandstone
		}
		target.addFacetedRock(bx, by, bz, rx, ry, rz, 4, 7, rng, 0.32, true)
	}

	return []msarSlot{
		{
			spec: msarMatSpec{
				name:      "canyon_sandstone",
				color:     math3d.Vec4{X: 0.68, Y: 0.33, Z: 0.20, W: 1},
				roughness: 0.88,
				metallic:  0.01,
			},
			builder: sandstone,
		},
		{
			spec: msarMatSpec{
				name:      "sandstone_strata",
				color:     math3d.Vec4{X: 0.50, Y: 0.22, Z: 0.14, W: 1},
				roughness: 0.92,
				metallic:  0.01,
			},
			builder: strata,
		},
		{
			spec: msarMatSpec{
				name:      "desert_scree",
				color:     math3d.Vec4{X: 0.60, Y: 0.36, Z: 0.24, W: 1},
				roughness: 0.90,
				metallic:  0.01,
			},
			builder: scree,
		},
		{
			spec: msarMatSpec{
				name:      "lichen_crust",
				color:     math3d.Vec4{X: 0.46, Y: 0.43, Z: 0.29, W: 1},
				roughness: 0.93,
				metallic:  0.01,
			},
			builder: lichen,
		},
	}
}

func msarWriteGLB(outPath string, opts msarOptions) (msarReport, error) {
	built, rep, err := msarBuild(opts)
	if err != nil {
		return msarReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msarReport{}, fmt.Errorf("gen mesh arch: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msarReport{}, err
	}
	if err := msarWriteFileAtomic(outPath, glbBytes); err != nil {
		return msarReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func msarWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mesharch-*.tmp")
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

func msarCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func msarVec(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msarAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func msarSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msarScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func msarDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func msarCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msarLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func msarNormalize(a math3d.Vec3) math3d.Vec3 {
	l := msarLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
