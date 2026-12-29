package meshti

import (
	"errors"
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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshticketboothCommand = &clikit.Command{
	Name:    "meshticketbooth",
	Summary: "Generate procedural carnival ticket booth, Art-Deco cinema box office, and theme-park admission kiosk GLBs",
	Define:  mtkbDefine,
}

const (
	mtkbDefaultStyle  = "carnival"
	mtkbDefaultWidth  = 1.8
	mtkbDefaultDepth  = 1.8
	mtkbDefaultHeight = 3.4
	mtkbDefaultLit    = true
	mtkbDefaultSeed   = int64(1)
)

type mtkbSlot int

const (
	mtkbSlotPrimaryWood mtkbSlot = iota
	mtkbSlotCreamStripe
	mtkbSlotBrassTrim
	mtkbSlotDarkBase
	mtkbSlotGlass
	mtkbSlotCanopy
	mtkbSlotInterior
	mtkbSlotEmissive
	mtkbSlotCount
)

type mtkbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mtkbReport struct {
	Output    string     `json:"output"`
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

type mtkbResult struct {
	clikit.Result
	mtkbReport
}

func mtkbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mtkbDefaultStyle, "booth `style`: carnival, cinema, or park")
	fs.Float64Var(&width, "width", mtkbDefaultWidth, "overall booth `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mtkbDefaultDepth, "overall booth `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mtkbDefaultHeight, "overall booth `height` in meters (> 0)")
	fs.BoolVar(&lit, "lit", mtkbDefaultLit, "enable glowing marquee bulbs, neon accents, and interior lamp")
	fs.Int64Var(&seed, "seed", mtkbDefaultSeed, "deterministic PRNG `seed` for interior and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ticketbooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ticketbooth needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "carnival", "cinema", "park":
		default:
			return clikit.Usagef("-style must be carnival, cinema, or park, got %q", style)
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

		opts := mtkbOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mtkbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtkbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshticketbooth"},
			mtkbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtkbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtkbBuilder struct {
	slots [mtkbSlotCount]*mtkbSubmesh
}

func mtkbNewBuilder() *mtkbBuilder {
	b := &mtkbBuilder{}
	for i := range b.slots {
		b.slots[i] = &mtkbSubmesh{}
	}
	return b
}

func mtkbNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mtkbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mtkbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mtkbAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mtkbScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func (b *mtkbBuilder) addVert(slot mtkbSlot, p, n math3d.Vec3, u, v float32) uint32 {
	sub := b.slots[slot]
	idx := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p)
	sub.normals = append(sub.normals, mtkbNormalize(n))
	sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (b *mtkbBuilder) addTri(slot mtkbSlot, p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := mtkbNormalize(mtkbCross(mtkbSub(p1, p0), mtkbSub(p2, p0)))
	i0 := b.addVert(slot, p0, n, uv0.X, uv0.Y)
	i1 := b.addVert(slot, p1, n, uv1.X, uv1.Y)
	i2 := b.addVert(slot, p2, n, uv2.X, uv2.Y)
	sub := b.slots[slot]
	sub.indices = append(sub.indices, i0, i1, i2)
}

func (b *mtkbBuilder) addQuad(slot mtkbSlot, p0, p1, p2, p3 math3d.Vec3, uScale, vScale float32) {
	n := mtkbNormalize(mtkbCross(mtkbSub(p1, p0), mtkbSub(p2, p0)))
	i0 := b.addVert(slot, p0, n, 0, 0)
	i1 := b.addVert(slot, p1, n, uScale, 0)
	i2 := b.addVert(slot, p2, n, uScale, vScale)
	i3 := b.addVert(slot, p3, n, 0, vScale)
	sub := b.slots[slot]
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mtkbBuilder) addBox(slot mtkbSlot, cx, cy, cz, sx, sy, sz float64) {
	b.addTiltBox(slot, cx, cy, cz, sx, sy, sz, 0, 0)
}

func (b *mtkbBuilder) addRotBox(slot mtkbSlot, cx, cy, cz, sx, sy, sz, yaw float64) {
	b.addTiltBox(slot, cx, cy, cz, sx, sy, sz, 0, yaw)
}

func (b *mtkbBuilder) addTiltBox(slot mtkbSlot, cx, cy, cz, sx, sy, sz, pitch, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cyw, syw := math.Cos(yaw), math.Sin(yaw)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Pitch around X, then yaw around Y.
		y1 := ly*cp - lz*sp
		z1 := ly*sp + lz*cp
		x2 := lx*cyw + z1*syw
		z2 := -lx*syw + z1*cyw
		return math3d.Vec3{
			X: float32(cx + x2),
			Y: float32(cy + y1),
			Z: float32(cz + z2),
		}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	fx, fy, fz := float32(sx), float32(sy), float32(sz)
	// +Z front
	b.addQuad(slot, c001, c101, c111, c011, fx, fy)
	// -Z back
	b.addQuad(slot, c100, c000, c010, c110, fx, fy)
	// +X right
	b.addQuad(slot, c101, c100, c110, c111, fz, fy)
	// -X left
	b.addQuad(slot, c000, c001, c011, c010, fz, fy)
	// +Y top
	b.addQuad(slot, c011, c111, c110, c010, fx, fz)
	// -Y bottom
	b.addQuad(slot, c000, c100, c101, c001, fx, fz)
}

func (b *mtkbBuilder) addCylinder(slot mtkbSlot, cx, cz, y0, y1, r0, r1 float64, segs int, angleOffset float64, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	sub := b.slots[slot]
	h := y1 - y0
	dr := r0 - r1
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-8 {
		ny = dr / slopeLen
		nr = h / slopeLen
	}

	for i := 0; i < segs; i++ {
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		p00 := math3d.Vec3{X: float32(cx + r0*ca0), Y: float32(y0), Z: float32(cz + r0*sa0)}
		p10 := math3d.Vec3{X: float32(cx + r0*ca1), Y: float32(y0), Z: float32(cz + r0*sa1)}
		p11 := math3d.Vec3{X: float32(cx + r1*ca1), Y: float32(y1), Z: float32(cz + r1*sa1)}
		p01 := math3d.Vec3{X: float32(cx + r1*ca0), Y: float32(y1), Z: float32(cz + r1*sa0)}

		n0 := math3d.Vec3{X: float32(ca0 * nr), Y: float32(ny), Z: float32(sa0 * nr)}
		n1 := math3d.Vec3{X: float32(ca1 * nr), Y: float32(ny), Z: float32(sa1 * nr)}
		if segs <= 8 {
			// Flat normals for faceted prisms (hexagonal / octagonal booths).
			nf := mtkbNormalize(mtkbCross(mtkbSub(p01, p00), mtkbSub(p10, p00)))
			n0, n1 = nf, nf
		}

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		v1 := float32(h)

		// Outward winding: (p00, p01, p11, p10) since angle increases CCW in XZ (right-hand around -Y).
		i0 := b.addVert(slot, p00, n0, u0, 0)
		i1 := b.addVert(slot, p01, n0, u0, v1)
		i2 := b.addVert(slot, p11, n1, u1, v1)
		i3 := b.addVert(slot, p10, n1, u1, 0)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}

	if capTop && r1 > 1e-6 {
		nTop := math3d.Vec3{X: 0, Y: 1, Z: 0}
		center := b.addVert(slot, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := angleOffset + 2*math.Pi*float64(i)/float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = b.addVert(slot,
				math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)},
				nTop, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, center, ring[(i+1)%segs], ring[i])
		}
	}

	if capBottom && r0 > 1e-6 {
		nBot := math3d.Vec3{X: 0, Y: -1, Z: 0}
		center := b.addVert(slot, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := angleOffset + 2*math.Pi*float64(i)/float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = b.addVert(slot,
				math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)},
				nBot, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (b *mtkbBuilder) addTubeSegment(slot mtkbSlot, p0, p1 math3d.Vec3, r0, r1 float32, segs int) {
	axis := mtkbSub(p1, p0)
	length := float32(math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z)))
	if length < 1e-6 {
		return
	}
	dir := mtkbScale(axis, 1.0/length)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mtkbNormalize(mtkbCross(up, dir))
	vAxis := mtkbNormalize(mtkbCross(dir, uAxis))

	sub := b.slots[slot]
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := float32(math.Cos(a0)), float32(math.Sin(a0))
		c1, s1 := float32(math.Cos(a1)), float32(math.Sin(a1))

		n0 := mtkbAdd(mtkbScale(uAxis, c0), mtkbScale(vAxis, s0))
		n1 := mtkbAdd(mtkbScale(uAxis, c1), mtkbScale(vAxis, s1))

		q00 := mtkbAdd(p0, mtkbScale(n0, r0))
		q10 := mtkbAdd(p0, mtkbScale(n1, r0))
		q11 := mtkbAdd(p1, mtkbScale(n1, r1))
		q01 := mtkbAdd(p1, mtkbScale(n0, r1))

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		i0 := b.addVert(slot, q00, n0, u0, 0)
		i1 := b.addVert(slot, q10, n1, u1, 0)
		i2 := b.addVert(slot, q11, n1, u1, length)
		i3 := b.addVert(slot, q01, n0, u0, length)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}
}

func (b *mtkbBuilder) addSphere(slot mtkbSlot, cx, cy, cz, r float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	sub := b.slots[slot]
	baseIdx := uint32(len(sub.positions))
	for lat := 0; lat <= latSegs; lat++ {
		theta := math.Pi * float64(lat) / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		v := float32(lat) / float32(latSegs)
		for lon := 0; lon <= lonSegs; lon++ {
			phi := 2 * math.Pi * float64(lon) / float64(lonSegs)
			sp, cp := math.Sin(phi), math.Cos(phi)
			nx := st * cp
			ny := ct
			nz := st * sp
			p := math3d.Vec3{
				X: float32(cx + r*nx),
				Y: float32(cy + r*ny),
				Z: float32(cz + r*nz),
			}
			n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			u := float32(lon) / float32(lonSegs)
			b.addVert(slot, p, n, u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			i0 := baseIdx + uint32(lat)*stride + uint32(lon)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			sub.indices = append(sub.indices, i0, i1, i2, i1, i3, i2)
		}
	}
}

// addArchTube creates a semicircular or circular tube arc in the XY plane facing +Z.
func (b *mtkbBuilder) addArchTube(slot mtkbSlot, cx, cy, cz, majorR, minorR, startA, endA float64, segs, tubeSegs int) {
	if segs < 3 {
		segs = 3
	}
	for i := 0; i < segs; i++ {
		t0 := startA + (endA-startA)*float64(i)/float64(segs)
		t1 := startA + (endA-startA)*float64(i+1)/float64(segs)
		p0 := math3d.Vec3{
			X: float32(cx + majorR*math.Cos(t0)),
			Y: float32(cy + majorR*math.Sin(t0)),
			Z: float32(cz),
		}
		p1 := math3d.Vec3{
			X: float32(cx + majorR*math.Cos(t1)),
			Y: float32(cy + majorR*math.Sin(t1)),
			Z: float32(cz),
		}
		b.addTubeSegment(slot, p0, p1, float32(minorR), float32(minorR), tubeSegs)
	}
}

// addRopeCatenary creates a sagging barrier rope between two 3D points.
func (b *mtkbBuilder) addRopeCatenary(slot mtkbSlot, p0, p1 math3d.Vec3, sag, radius float32, segs int) {
	if segs < 4 {
		segs = 4
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float32(i) / float32(segs)
		curr := math3d.Vec3{
			X: p0.X + (p1.X-p0.X)*t,
			Y: p0.Y + (p1.Y-p0.Y)*t - sag*4*t*(1-t),
			Z: p0.Z + (p1.Z-p0.Z)*t,
		}
		b.addTubeSegment(slot, prev, curr, radius, radius, 8)
		prev = curr
	}
}

// addBoothStool builds a turned-pedestal ticket clerk stool inside the booth.
func (b *mtkbBuilder) addBoothStool(cx, cz, seatH, radius float64, rng *rand.Rand) {
	jitterX := (rng.Float64() - 0.5) * radius * 0.35
	jitterZ := (rng.Float64() - 0.5) * radius * 0.35
	sx := cx + jitterX
	sz := cz + jitterZ
	yaw := rng.Float64() * 2 * math.Pi

	// Footrest ring & pedestal base.
	b.addCylinder(mtkbSlotDarkBase, sx, sz, 0.0, seatH*0.08, radius*0.95, radius*0.80, 12, 0, true, true)
	b.addCylinder(mtkbSlotBrassTrim, sx, sz, seatH*0.08, seatH*0.86, radius*0.16, radius*0.14, 10, 0, false, false)

	// Four angled legs & brass footrest ring.
	for i := 0; i < 4; i++ {
		a := yaw + float64(i)*math.Pi*0.5
		lx := sx + math.Cos(a)*radius*0.85
		lz := sz + math.Sin(a)*radius*0.85
		b.addTubeSegment(mtkbSlotPrimaryWood,
			math3d.Vec3{X: float32(lx), Y: 0.01, Z: float32(lz)},
			math3d.Vec3{X: float32(sx + math.Cos(a)*radius*0.45), Y: float32(seatH * 0.88), Z: float32(sz + math.Sin(a)*radius*0.45)},
			float32(radius*0.10), float32(radius*0.09), 6)
	}
	// Brass footrest ring.
	ringR := radius * 0.68
	ringY := seatH * 0.34
	for i := 0; i < 12; i++ {
		a0 := 2 * math.Pi * float64(i) / 12.0
		a1 := 2 * math.Pi * float64(i+1) / 12.0
		b.addTubeSegment(mtkbSlotBrassTrim,
			math3d.Vec3{X: float32(sx + ringR*math.Cos(a0)), Y: float32(ringY), Z: float32(sz + ringR*math.Sin(a0))},
			math3d.Vec3{X: float32(sx + ringR*math.Cos(a1)), Y: float32(ringY), Z: float32(sz + ringR*math.Sin(a1))},
			float32(radius*0.06), float32(radius*0.06), 6)
	}
	// Cushioned round seat.
	b.addCylinder(mtkbSlotInterior, sx, sz, seatH*0.86, seatH, radius, radius*0.96, 16, 0, true, true)
	b.addCylinder(mtkbSlotBrassTrim, sx, sz, seatH*0.85, seatH*0.89, radius*1.02, radius*1.02, 16, 0, false, false)
}

// addTicketDispenser builds a vintage brass-and-wood counter ticket roll dispenser.
func (b *mtkbBuilder) addTicketDispenser(cx, counterY, cz, scale, yaw float64) {
	// Base plate.
	b.addRotBox(mtkbSlotBrassTrim, cx, counterY+0.015*scale, cz, 0.16*scale, 0.03*scale, 0.24*scale, yaw)
	// Side cheeks.
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	for _, side := range []float64{-1, 1} {
		ox := side * 0.068 * scale
		b.addRotBox(mtkbSlotBrassTrim, cx+ox*cyw, counterY+0.11*scale, cz-ox*syw, 0.016*scale, 0.17*scale, 0.18*scale, yaw)
	}
	// Ticket paper roll drum oriented along local X.
	drumY := counterY + 0.12*scale
	p0 := math3d.Vec3{X: float32(cx - 0.058*scale*cyw), Y: float32(drumY), Z: float32(cz + 0.058*scale*syw)}
	p1 := math3d.Vec3{X: float32(cx + 0.058*scale*cyw), Y: float32(drumY), Z: float32(cz - 0.058*scale*syw)}
	b.addTubeSegment(mtkbSlotInterior, p0, p1, float32(0.065*scale), float32(0.065*scale), 14)
	// Spindle axle & front tear chute.
	pAx0 := math3d.Vec3{X: float32(cx - 0.085*scale*cyw), Y: float32(drumY), Z: float32(cz + 0.085*scale*syw)}
	pAx1 := math3d.Vec3{X: float32(cx + 0.085*scale*cyw), Y: float32(drumY), Z: float32(cz - 0.085*scale*syw)}
	b.addTubeSegment(mtkbSlotDarkBase, pAx0, pAx1, float32(0.012*scale), float32(0.012*scale), 8)
	// Ticket strip emerging forward.
	fz := 0.12 * scale
	b.addTiltBox(mtkbSlotCreamStripe, cx+fz*syw, counterY+0.06*scale, cz+fz*cyw, 0.09*scale, 0.008*scale, 0.11*scale, 0.35, yaw)
}

// addSpeakGrille builds a classic semicircular brass speak-grille on a front window plane.
func (b *mtkbBuilder) addSpeakGrille(cx, cy, cz, radius float64, sunburst bool) {
	// Outer and inner concentric semicircular arches.
	b.addArchTube(mtkbSlotBrassTrim, cx, cy, cz, radius, radius*0.055, 0, math.Pi, 16, 8)
	b.addArchTube(mtkbSlotBrassTrim, cx, cy, cz, radius*0.58, radius*0.04, 0, math.Pi, 12, 6)
	// Bottom horizontal bar framing the arch.
	b.addBox(mtkbSlotBrassTrim, cx, cy, cz, radius*2.08, radius*0.10, radius*0.10)
	// Radial spoke bars.
	spokes := 5
	if sunburst {
		spokes = 9
	}
	for i := 1; i < spokes; i++ {
		ang := math.Pi * float64(i) / float64(spokes)
		p0 := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}
		p1 := math3d.Vec3{
			X: float32(cx + radius*math.Cos(ang)),
			Y: float32(cy + radius*math.Sin(ang)),
			Z: float32(cz),
		}
		b.addTubeSegment(mtkbSlotBrassTrim, p0, p1, float32(radius*0.032), float32(radius*0.028), 6)
	}
	// Center brass medallion hub.
	b.addSphere(mtkbSlotBrassTrim, cx, cy+radius*0.04, cz, radius*0.13, 6, 10)
}

// addCoinTray builds a projecting transaction shelf with a recessed brass coin dish.
func (b *mtkbBuilder) addCoinTray(cx, shelfY, frontZ, shelfW, shelfD float64, shelfSlot mtkbSlot) {
	// Main projecting counter shelf.
	b.addBox(shelfSlot, cx, shelfY, frontZ+shelfD*0.5, shelfW, 0.045, shelfD)
	// Brass edge molding around shelf perimeter.
	b.addBox(mtkbSlotBrassTrim, cx, shelfY, frontZ+shelfD+0.012, shelfW+0.025, 0.048, 0.024)
	// Corbel brackets underneath shelf.
	for _, s := range []float64{-0.36, 0.36} {
		b.addTiltBox(mtkbSlotBrassTrim, cx+s*shelfW, shelfY-0.08, frontZ+shelfD*0.42, 0.035, 0.14, 0.045, -0.55, 0)
	}
	// Recessed coin-tray rim & sunken dark brass basin.
	trayW := math.Min(shelfW*0.36, 0.34)
	trayD := math.Min(shelfD*0.62, 0.18)
	trayZ := frontZ + shelfD*0.52
	b.addBox(mtkbSlotDarkBase, cx, shelfY+0.024, trayZ, trayW, 0.008, trayD)
	// Raised brass rim bars around the recessed dish.
	rimT := 0.016
	rimH := 0.016
	b.addBox(mtkbSlotBrassTrim, cx, shelfY+0.028, trayZ+trayD*0.5, trayW+rimT*2, rimH, rimT)
	b.addBox(mtkbSlotBrassTrim, cx, shelfY+0.028, trayZ-trayD*0.5, trayW+rimT*2, rimH, rimT)
	b.addBox(mtkbSlotBrassTrim, cx-trayW*0.5, shelfY+0.028, trayZ, rimT, rimH, trayD)
	b.addBox(mtkbSlotBrassTrim, cx+trayW*0.5, shelfY+0.028, trayZ, rimT, rimH, trayD)
}

// buildCarnival builds a vintage red-and-cream striped octagonal wooden fairground ticket booth.
func (b *mtkbBuilder) buildCarnival(opts mtkbOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	rx := W * 0.44
	rz := D * 0.44
	rAvg := (rx + rz) * 0.5
	sides := 8
	angleOffset := math.Pi / 8.0 // Flat front face along +Z.

	plinthH := H * 0.08
	wainscotTop := H * 0.36
	windowTop := H * 0.64
	fasciaTop := H * 0.73
	roofPeakY := H * 0.91

	// 1. Stepped octagonal plinth base.
	b.addCylinder(mtkbSlotDarkBase, 0, 0, 0, plinthH*0.60, rAvg*1.08, rAvg*1.06, sides, angleOffset, true, true)
	b.addCylinder(mtkbSlotDarkBase, 0, 0, plinthH*0.60, plinthH, rAvg*1.03, rAvg*1.01, sides, angleOffset, false, true)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, plinthH*0.92, plinthH*1.04, rAvg*1.04, rAvg*1.03, sides, angleOffset, false, true)

	// Interior floor & counter desk.
	b.addCylinder(mtkbSlotInterior, 0, 0, plinthH, plinthH+0.03, rAvg*0.92, rAvg*0.92, sides, angleOffset, false, true)
	b.addBox(mtkbSlotInterior, 0, wainscotTop-0.03, rAvg*0.38, rAvg*1.12, 0.05, rAvg*0.55)

	// 2. Octagonal striped wainscot panels, corner pilasters, and wraparound windows.
	apothem := rAvg * math.Cos(math.Pi/float64(sides))
	faceW := 2 * rAvg * math.Sin(math.Pi/float64(sides))
	wallT := math.Max(0.05, rAvg*0.075)
	wainscotH := wainscotTop - plinthH
	winH := windowTop - wainscotTop

	for i := 0; i < sides; i++ {
		// Face 0 at angle pi/2 -> +Z front.
		faceAngle := math.Pi*0.5 + float64(i)*2*math.Pi/float64(sides)
		nx, nz := math.Cos(faceAngle), math.Sin(faceAngle)
		fcx := nx * (apothem - wallT*0.5)
		fcz := nz * (apothem - wallT*0.5)
		yaw := math.Atan2(nx, nz)

		isRearDoor := i == 4 // -Z back face.
		isGlazed := i == 0 || i == 1 || i == 2 || i == 6 || i == 7

		if isRearDoor {
			// Recessed paneled rear service door.
			b.addRotBox(mtkbSlotPrimaryWood, fcx, plinthH+(windowTop-plinthH)*0.5, fcz, faceW*0.96, windowTop-plinthH, wallT, yaw)
			b.addRotBox(mtkbSlotCreamStripe, fcx+nx*0.025, plinthH+(windowTop-plinthH)*0.5, fcz+nz*0.025, faceW*0.76, (windowTop-plinthH)*0.84, wallT*0.4, yaw)
			// Brass door handle.
			tx, tz := -nz, nx
			b.addSphere(mtkbSlotBrassTrim, fcx+nx*(wallT*0.65)+tx*faceW*0.26, plinthH+wainscotH*0.92, fcz+nz*(wallT*0.65)+tz*faceW*0.26, 0.026, 6, 8)
		} else {
			// Alternating red and cream vertical stripes on lower wainscot.
			stripeCount := 4
			sw := faceW / float64(stripeCount)
			tx, tz := -nz, nx
			for s := 0; s < stripeCount; s++ {
				off := (float64(s) - float64(stripeCount-1)*0.5) * sw
				slot := mtkbSlotPrimaryWood
				if (i+s)%2 == 1 {
					slot = mtkbSlotCreamStripe
				}
				b.addRotBox(slot, fcx+tx*off, plinthH+wainscotH*0.5, fcz+tz*off, sw*0.98, wainscotH, wallT, yaw)
			}
			// Chair rail brass molding at wainscot top.
			b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.02, wainscotTop, fcz+nz*0.02, faceW*1.02, 0.045, wallT+0.04, yaw)

			if isGlazed {
				// Glazed ticket window pane with decorative top transom muntin.
				b.addRotBox(mtkbSlotGlass, fcx, wainscotTop+winH*0.5, fcz, faceW*0.86, winH*0.92, 0.018, yaw)
				b.addRotBox(mtkbSlotCreamStripe, fcx, windowTop-winH*0.14, fcz, faceW*0.92, 0.035, wallT*0.85, yaw)
				b.addRotBox(mtkbSlotBrassTrim, fcx, wainscotTop+0.025, fcz, faceW*0.92, 0.03, wallT*0.9, yaw)
			} else {
				// Solid upper striped side-rear panels.
				stripeCount := 4
				sw := faceW / float64(stripeCount)
				for s := 0; s < stripeCount; s++ {
					off := (float64(s) - float64(stripeCount-1)*0.5) * sw
					slot := mtkbSlotPrimaryWood
					if (i+s)%2 == 1 {
						slot = mtkbSlotCreamStripe
					}
					b.addRotBox(slot, fcx+tx*off, wainscotTop+winH*0.5, fcz+tz*off, sw*0.98, winH, wallT, yaw)
				}
			}
		}

		// Octagonal corner wooden post with brass collar rings.
		cornerAngle := faceAngle + math.Pi/float64(sides)
		px := math.Cos(cornerAngle) * rAvg * 0.97
		pz := math.Sin(cornerAngle) * rAvg * 0.97
		b.addCylinder(mtkbSlotCreamStripe, px, pz, plinthH, windowTop, wallT*0.58, wallT*0.58, 8, 0, false, false)
		b.addCylinder(mtkbSlotBrassTrim, px, pz, wainscotTop-0.025, wainscotTop+0.035, wallT*0.72, wallT*0.72, 8, 0, true, true)
		b.addCylinder(mtkbSlotBrassTrim, px, pz, windowTop-0.04, windowTop+0.01, wallT*0.72, wallT*0.72, 8, 0, true, true)
	}

	// Front ticket counter shelf, recessed coin tray, and semicircular brass speak-grille (+Z face).
	b.addCoinTray(0, wainscotTop-0.01, apothem, faceW*1.12, math.Max(0.24, rAvg*0.30), mtkbSlotPrimaryWood)
	grilleR := math.Min(faceW*0.34, winH*0.34)
	b.addSpeakGrille(0, wainscotTop+winH*0.24, apothem+0.015, grilleR, false)

	// 3. Overhanging marquee fascia band, front plaque, glowing bulb border, and scalloped valance.
	fasciaR := rAvg * 1.14
	b.addCylinder(mtkbSlotPrimaryWood, 0, 0, windowTop, fasciaTop, fasciaR, fasciaR*1.03, sides, angleOffset, true, true)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, windowTop-0.015, windowTop+0.025, fasciaR*1.02, fasciaR*1.02, sides, angleOffset, true, true)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, fasciaTop-0.02, fasciaTop+0.025, fasciaR*1.05, fasciaR*1.05, sides, angleOffset, true, true)

	// Front marquee header plaque ("TICKETS" signboard frame).
	marqueeZ := fasciaR * math.Cos(math.Pi/float64(sides))
	b.addBox(mtkbSlotCreamStripe, 0, (windowTop+fasciaTop)*0.5, marqueeZ+0.03, faceW*1.04, (fasciaTop-windowTop)*0.78, 0.045)
	b.addBox(mtkbSlotBrassTrim, 0, (windowTop+fasciaTop)*0.5, marqueeZ+0.012, faceW*1.12, (fasciaTop-windowTop)*0.90, 0.03)

	// Ring of glowing marquee bulbs mounted along all 8 fascia faces.
	bulbsPerFace := 3
	bulbY := (windowTop + fasciaTop) * 0.5
	bulbR := math.Max(0.024, rAvg*0.032)
	for i := 0; i < sides; i++ {
		faceAngle := math.Pi*0.5 + float64(i)*2*math.Pi/float64(sides)
		nx, nz := math.Cos(faceAngle), math.Sin(faceAngle)
		tx, tz := -nz, nx
		fcx := nx * (marqueeZ + 0.045)
		fcz := nz * (marqueeZ + 0.045)
		span := faceW * 0.78
		for k := 0; k < bulbsPerFace; k++ {
			t := (float64(k)/float64(bulbsPerFace-1) - 0.5) * span
			bx := fcx + tx*t
			bz := fcz + tz*t
			// Brass socket + glowing bulb sphere.
			b.addSphere(mtkbSlotBrassTrim, bx-nx*bulbR*0.65, bulbY, bz-nz*bulbR*0.65, bulbR*0.62, 5, 6)
			b.addSphere(mtkbSlotEmissive, bx+nx*bulbR*0.35, bulbY, bz+nz*bulbR*0.35, bulbR, 6, 8)
		}
		// Scalloped valance tabs hanging beneath the eaves.
		scallops := 4
		scW := (faceW * 1.12) / float64(scallops)
		for s := 0; s < scallops; s++ {
			off := (float64(s) - float64(scallops-1)*0.5) * scW
			slot := mtkbSlotCanopy
			if s%2 == 1 {
				slot = mtkbSlotCreamStripe
			}
			vx := nx*(marqueeZ+0.01) + tx*off
			vz := nz*(marqueeZ+0.01) + tz*off
			b.addCylinder(slot, vx, vz, windowTop-0.085, windowTop-0.005, scW*0.36, scW*0.48, 8, 0, true, false)
		}
	}

	// 4. Scalloped overhanging circus-tent ogee dome roof with alternating red & cream stripes.
	roofSegs := 16
	rings := 5
	roofEaveR := fasciaR * 1.12
	roofH := roofPeakY - fasciaTop
	for seg := 0; seg < roofSegs; seg++ {
		a0 := angleOffset + 2*math.Pi*float64(seg)/float64(roofSegs)
		a1 := angleOffset + 2*math.Pi*float64(seg+1)/float64(roofSegs)
		slot := mtkbSlotCanopy
		if seg%2 == 1 {
			slot = mtkbSlotCreamStripe
		}
		for rIdx := 0; rIdx < rings; rIdx++ {
			t0 := float64(rIdx) / float64(rings)
			t1 := float64(rIdx+1) / float64(rings)
			// Concave circus-tent curve.
			rad0 := roofEaveR * math.Pow(1.0-t0, 1.38)
			rad1 := roofEaveR * math.Pow(1.0-t1, 1.38)
			y0 := fasciaTop + roofH*t0
			y1 := fasciaTop + roofH*t1

			p00 := math3d.Vec3{X: float32(rad0 * math.Cos(a0)), Y: float32(y0), Z: float32(rad0 * math.Sin(a0))}
			p10 := math3d.Vec3{X: float32(rad0 * math.Cos(a1)), Y: float32(y0), Z: float32(rad0 * math.Sin(a1))}
			p11 := math3d.Vec3{X: float32(rad1 * math.Cos(a1)), Y: float32(y1), Z: float32(rad1 * math.Sin(a1))}
			p01 := math3d.Vec3{X: float32(rad1 * math.Cos(a0)), Y: float32(y1), Z: float32(rad1 * math.Sin(a0))}

			if rIdx == rings-1 {
				apex := math3d.Vec3{X: 0, Y: float32(roofPeakY), Z: 0}
				b.addTri(slot, p00, apex, p10, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0})
			} else {
				b.addQuad(slot, p00, p01, p11, p10, 1, 1)
			}
		}
	}
	// Underside roof soffit cap.
	b.addCylinder(mtkbSlotCreamStripe, 0, 0, fasciaTop-0.01, fasciaTop+0.01, roofEaveR*0.99, roofEaveR*0.99, roofSegs, angleOffset, true, false)

	// 5. Brass finial orb, spire, and pennant flag reaching exact height H.
	finialBaseY := roofPeakY - 0.01
	spireTopY := H
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, finialBaseY, finialBaseY+H*0.025, rAvg*0.14, rAvg*0.07, 10, 0, true, true)
	b.addSphere(mtkbSlotBrassTrim, 0, finialBaseY+H*0.038, 0, rAvg*0.07, 8, 12)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, finialBaseY+H*0.038, spireTopY, rAvg*0.022, rAvg*0.012, 8, 0, false, true)

	// Triangular carnival pennant fluttering from the spire.
	pennantYaw := (rng.Float64() - 0.5) * 0.7
	pLen := rAvg * 0.44
	pH := (spireTopY - finialBaseY) * 0.46
	pTop := spireTopY - 0.015
	pBot := pTop - pH
	pMid := (pTop + pBot) * 0.5
	cp, sp := math.Cos(pennantYaw), math.Sin(pennantYaw)
	// Double-sided pennant triangle.
	vA := math3d.Vec3{X: 0, Y: float32(pTop), Z: 0}
	vB := math3d.Vec3{X: 0, Y: float32(pBot), Z: 0}
	vC := math3d.Vec3{X: float32(pLen * cp), Y: float32(pMid), Z: float32(pLen * sp)}
	b.addTri(mtkbSlotPrimaryWood, vA, vB, vC, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0.5})
	b.addTri(mtkbSlotPrimaryWood, vA, vC, vB, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0, Y: 0})

	// 6. Interior props: stool, ticket roll dispenser, and overhead pendant lamp.
	b.addBoothStool(0, -rAvg*0.18, wainscotTop*0.64, math.Min(0.22, rAvg*0.26), rng)
	dispYaw := (rng.Float64() - 0.5) * 0.35
	b.addTicketDispenser(rAvg*0.28, wainscotTop-0.005, rAvg*0.36, math.Min(1.1, rAvg*1.05), dispYaw)

	// Interior pendant lamp hanging from ceiling.
	lampY := windowTop - 0.10
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, lampY+0.03, fasciaTop, 0.012, 0.012, 6, 0, false, false)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, lampY, lampY+0.06, 0.14, 0.05, 12, 0, false, true)
	b.addSphere(mtkbSlotEmissive, 0, lampY-0.02, 0, 0.048, 8, 10)
}

// buildCinema builds a 1930s Art-Deco movie-palace gilded brass & walnut hexagonal box-office booth.
func (b *mtkbBuilder) buildCinema(opts mtkbOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	rx := W * 0.44
	rz := D * 0.44
	rAvg := (rx + rz) * 0.5
	sides := 6
	angleOffset := 0.0 // Flat front face along +Z when rotated by pi/6; let's set pi/6 so face 0 is +Z.
	angleOffset = math.Pi / 6.0

	plinthH := H * 0.10
	wainscotTop := H * 0.38
	windowTop := H * 0.67
	tier1Top := H * 0.77
	tier2Top := H * 0.86
	tier3Top := H * 0.93

	// 1. Stepped dark marble hexagonal plinth with brass toe-kick.
	b.addCylinder(mtkbSlotDarkBase, 0, 0, 0, plinthH*0.55, rAvg*1.12, rAvg*1.10, sides, angleOffset, true, true)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, plinthH*0.55, plinthH*0.64, rAvg*1.07, rAvg*1.07, sides, angleOffset, false, true)
	b.addCylinder(mtkbSlotDarkBase, 0, 0, plinthH*0.64, plinthH, rAvg*1.03, rAvg*1.02, sides, angleOffset, false, true)

	// Interior floor & walnut desk.
	b.addCylinder(mtkbSlotInterior, 0, 0, plinthH, plinthH+0.025, rAvg*0.90, rAvg*0.90, sides, angleOffset, false, true)
	b.addBox(mtkbSlotPrimaryWood, 0, wainscotTop-0.03, rAvg*0.35, rAvg*1.10, 0.05, rAvg*0.52)

	// 2. Hexagonal fluted walnut & gilded brass lower body + tall glazed Art-Deco windows.
	apothem := rAvg * math.Cos(math.Pi/float64(sides))
	faceW := 2 * rAvg * math.Sin(math.Pi/float64(sides))
	wallT := math.Max(0.055, rAvg*0.075)
	wainscotH := wainscotTop - plinthH
	winH := windowTop - wainscotTop

	for i := 0; i < sides; i++ {
		// Face 0 at +Z (angle pi/2).
		faceAngle := math.Pi*0.5 + float64(i)*2*math.Pi/float64(sides)
		nx, nz := math.Cos(faceAngle), math.Sin(faceAngle)
		tx, tz := -nz, nx
		fcx := nx * (apothem - wallT*0.5)
		fcz := nz * (apothem - wallT*0.5)
		yaw := math.Atan2(nx, nz)

		isRearDoor := i == 3 // -Z back face.
		isGlazed := i != 3

		if isRearDoor {
			b.addRotBox(mtkbSlotPrimaryWood, fcx, plinthH+(windowTop-plinthH)*0.5, fcz, faceW*0.96, windowTop-plinthH, wallT, yaw)
			b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.022, plinthH+(windowTop-plinthH)*0.5, fcz+nz*0.022, faceW*0.68, (windowTop-plinthH)*0.82, wallT*0.35, yaw)
			b.addRotBox(mtkbSlotPrimaryWood, fcx+nx*0.028, plinthH+(windowTop-plinthH)*0.5, fcz+nz*0.028, faceW*0.60, (windowTop-plinthH)*0.74, wallT*0.35, yaw)
			b.addCylinder(mtkbSlotBrassTrim, fcx+nx*(wallT*0.65)+tx*faceW*0.24, fcz+nz*(wallT*0.65)+tz*faceW*0.24, plinthH+wainscotH*0.75, plinthH+wainscotH*1.05, 0.016, 0.016, 8, 0, true, true)
		} else {
			// Rich walnut lower panel with champagne fluted ribs and brass deco chevrons.
			b.addRotBox(mtkbSlotPrimaryWood, fcx, plinthH+wainscotH*0.5, fcz, faceW*0.96, wainscotH, wallT, yaw)
			// Vertical champagne pilasters & brass deco trim bars.
			for _, off := range []float64{-0.36, 0.36} {
				b.addRotBox(mtkbSlotCreamStripe, fcx+nx*0.02+tx*faceW*off, plinthH+wainscotH*0.5, fcz+nz*0.02+tz*faceW*off, faceW*0.10, wainscotH*0.86, wallT*0.5, yaw)
			}
			// Central Art-Deco brass stepped medallion.
			b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.024, plinthH+wainscotH*0.52, fcz+nz*0.024, faceW*0.42, wainscotH*0.52, wallT*0.42, yaw)
			b.addRotBox(mtkbSlotPrimaryWood, fcx+nx*0.030, plinthH+wainscotH*0.52, fcz+nz*0.030, faceW*0.32, wainscotH*0.38, wallT*0.40, yaw)
			b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.034, plinthH+wainscotH*0.52, fcz+nz*0.034, faceW*0.10, wainscotH*0.68, wallT*0.38, yaw)

			// Brass sill rail.
			b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.02, wainscotTop, fcz+nz*0.02, faceW*1.02, 0.045, wallT+0.04, yaw)

			if isGlazed {
				// Curved/faceted 3-segment bow-glass bay on each glazed face.
				subPanes := 3
				paneW := (faceW * 0.88) / float64(subPanes)
				for p := 0; p < subPanes; p++ {
					t := (float64(p) - 1.0)
					bulge := 0.035 * (1.0 - t*t)
					px := fcx + nx*bulge + tx*t*paneW
					pz := fcz + nz*bulge + tz*t*paneW
					paneYaw := yaw - t*0.10
					b.addRotBox(mtkbSlotGlass, px, wainscotTop+winH*0.5, pz, paneW*0.96, winH*0.92, 0.016, paneYaw)
				}
				// Art-Deco vertical brass mullions & stepped header bar.
				for _, mOff := range []float64{-0.16, 0.16} {
					b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.03+tx*faceW*mOff, wainscotTop+winH*0.5, fcz+nz*0.03+tz*faceW*mOff, 0.022, winH*0.94, 0.028, yaw)
				}
				b.addRotBox(mtkbSlotBrassTrim, fcx+nx*0.02, windowTop-winH*0.11, fcz+nz*0.02, faceW*0.92, 0.032, wallT*0.8, yaw)
			}
		}

		// Gilded brass fluted corner columns + Art-Deco wall sconces on front-flanking corners.
		cornerAngle := faceAngle + math.Pi/float64(sides)
		cx := math.Cos(cornerAngle) * rAvg * 0.99
		cz := math.Sin(cornerAngle) * rAvg * 0.99
		b.addCylinder(mtkbSlotBrassTrim, cx, cz, plinthH, windowTop, wallT*0.62, wallT*0.62, 12, 0, false, false)
		b.addCylinder(mtkbSlotDarkBase, cx, cz, plinthH, plinthH+0.06, wallT*0.82, wallT*0.74, 12, 0, true, true)
		b.addCylinder(mtkbSlotBrassTrim, cx, cz, windowTop-0.06, windowTop+0.02, wallT*0.84, wallT*0.84, 12, 0, true, true)

		if i == 0 || i == 5 {
			// Glowing frosted Art-Deco sconce globe flanking the front window.
			sx := cx * 1.09
			sz := cz * 1.09
			sy := wainscotTop + winH*0.68
			b.addCylinder(mtkbSlotBrassTrim, sx, sz, sy-0.09, sy-0.03, 0.022, 0.042, 8, 0, true, true)
			b.addSphere(mtkbSlotEmissive, sx, sy+0.02, sz, 0.052, 8, 10)
			b.addCylinder(mtkbSlotBrassTrim, sx, sz, sy+0.06, sy+0.085, 0.04, 0.015, 8, 0, true, true)
		}
	}

	// Polished dark marble counter ledge + brass coin tray + sunburst Art-Deco speak-grille.
	b.addCoinTray(0, wainscotTop-0.01, apothem+0.02, faceW*1.04, math.Max(0.24, rAvg*0.28), mtkbSlotDarkBase)
	grilleR := math.Min(faceW*0.30, winH*0.32)
	b.addSpeakGrille(0, wainscotTop+winH*0.25, apothem+0.045, grilleR, true)

	// 3. Stepped neon-lit Art-Deco ziggurat crown.
	// Tier 1: Wide cornice + glowing neon perimeter ring.
	b.addCylinder(mtkbSlotDarkBase, 0, 0, windowTop, tier1Top, rAvg*1.12, rAvg*1.09, sides, angleOffset, true, true)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, windowTop-0.01, windowTop+0.03, rAvg*1.15, rAvg*1.15, sides, angleOffset, true, true)
	b.addCylinder(mtkbSlotEmissive, 0, 0, windowTop+(tier1Top-windowTop)*0.36, windowTop+(tier1Top-windowTop)*0.60, rAvg*1.135, rAvg*1.135, sides, angleOffset, false, false)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, tier1Top-0.025, tier1Top+0.015, rAvg*1.12, rAvg*1.10, sides, angleOffset, true, true)

	// Tier 2: Stepped gilded crown drum with vertical Art-Deco fin ribs + second neon band.
	b.addCylinder(mtkbSlotCanopy, 0, 0, tier1Top, tier2Top, rAvg*0.86, rAvg*0.82, sides, angleOffset, false, true)
	b.addCylinder(mtkbSlotEmissive, 0, 0, tier1Top+(tier2Top-tier1Top)*0.40, tier1Top+(tier2Top-tier1Top)*0.62, rAvg*0.875, rAvg*0.865, sides, angleOffset, false, false)
	for i := 0; i < sides*2; i++ {
		ang := angleOffset + float64(i)*math.Pi/float64(sides)
		fx := math.Cos(ang) * rAvg * 0.88
		fz := math.Sin(ang) * rAvg * 0.88
		yaw := math.Atan2(math.Cos(ang), math.Sin(ang))
		b.addRotBox(mtkbSlotBrassTrim, fx, (tier1Top+tier2Top)*0.5, fz, 0.035, (tier2Top-tier1Top)*1.08, 0.08, yaw)
	}

	// Tier 3: Crown lantern cap + Art-Deco finial spire to exact H.
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, tier2Top, tier3Top, rAvg*0.52, rAvg*0.30, sides, angleOffset, false, true)
	b.addCylinder(mtkbSlotEmissive, 0, 0, tier2Top+(tier3Top-tier2Top)*0.25, tier2Top+(tier3Top-tier2Top)*0.70, rAvg*0.44, rAvg*0.36, sides, angleOffset, false, false)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, tier3Top, H, rAvg*0.09, rAvg*0.012, 8, 0, true, true)

	// Illuminated Art-Deco front marquee crest plaque.
	crestZ := rAvg * 1.12 * math.Cos(math.Pi/float64(sides))
	b.addBox(mtkbSlotBrassTrim, 0, (windowTop+tier2Top)*0.48, crestZ+0.035, faceW*0.72, (tier2Top-windowTop)*0.72, 0.05)
	b.addBox(mtkbSlotEmissive, 0, (windowTop+tier2Top)*0.48, crestZ+0.058, faceW*0.60, (tier2Top-windowTop)*0.52, 0.025)

	// 4. Interior details: velvet stool, ticket dispenser, and frosted deco ceiling lamp.
	b.addBoothStool(0, -rAvg*0.18, wainscotTop*0.64, math.Min(0.22, rAvg*0.25), rng)
	b.addTicketDispenser(-rAvg*0.24, wainscotTop-0.005, rAvg*0.34, math.Min(1.05, rAvg*1.0), (rng.Float64()-0.5)*0.3)
	b.addCylinder(mtkbSlotBrassTrim, 0, 0, windowTop-0.05, windowTop, 0.18, 0.22, 12, 0, true, true)
	b.addCylinder(mtkbSlotEmissive, 0, 0, windowTop-0.11, windowTop-0.05, 0.14, 0.17, 12, 0, true, false)
}

// buildPark builds a modern theme-park wooden-and-glass admission kiosk with overhanging awning,
// digital price display, and front queue stanchions.
func (b *mtkbBuilder) buildPark(opts mtkbOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	// Keep kiosk body slightly inset from overall width/depth so awning overhang & stanchions fit cleanly.
	bodyW := W * 0.78
	bodyD := D * 0.62
	bodyZ := -D * 0.10 // Shift kiosk slightly back so queue stanchions sit cleanly in front (+Z).

	baseH := H * 0.06
	counterTop := H * 0.35
	windowTop := H * 0.71
	fasciaTop := H * 0.84
	roofTop := H

	wallT := math.Max(0.06, math.Min(bodyW, bodyD)*0.06)

	// 1. Concrete foundation pad & perimeter kickplate.
	b.addBox(mtkbSlotDarkBase, 0, baseH*0.5, bodyZ, bodyW+0.12, baseH, bodyD+0.12)
	b.addBox(mtkbSlotInterior, 0, baseH+0.015, bodyZ, bodyW-wallT, 0.03, bodyD-wallT)

	// 2. Horizontal cedar slat lower kiosk body.
	wainscotH := counterTop - baseH
	slats := 6
	slatH := wainscotH / float64(slats)
	for s := 0; s < slats; s++ {
		sy := baseH + (float64(s)+0.5)*slatH
		// Front (+Z) wall slats.
		b.addBox(mtkbSlotPrimaryWood, 0, sy, bodyZ+bodyD*0.5-wallT*0.5, bodyW-wallT*0.4, slatH*0.86, wallT)
		// Left (-X) & Right (+X) wall slats.
		b.addBox(mtkbSlotPrimaryWood, -bodyW*0.5+wallT*0.5, sy, bodyZ, wallT, slatH*0.86, bodyD-wallT*0.4)
		b.addBox(mtkbSlotPrimaryWood, bodyW*0.5-wallT*0.5, sy, bodyZ, wallT, slatH*0.86, bodyD-wallT*0.4)
	}
	// Back (-Z) solid timber wall with staff entry door.
	b.addBox(mtkbSlotPrimaryWood, 0, baseH+(windowTop-baseH)*0.5, bodyZ-bodyD*0.5+wallT*0.5, bodyW, windowTop-baseH, wallT)
	b.addBox(mtkbSlotCreamStripe, 0, baseH+(windowTop-baseH)*0.48, bodyZ-bodyD*0.5-0.008, bodyW*0.46, (windowTop-baseH)*0.86, 0.025)
	b.addBox(mtkbSlotBrassTrim, bodyW*0.16, baseH+wainscotH*0.95, bodyZ-bodyD*0.5-0.03, 0.03, 0.14, 0.03)

	// Four powder-coated architectural corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (bodyW*0.5 - wallT*0.45)
			pz := bodyZ + sz*(bodyD*0.5-wallT*0.45)
			b.addBox(mtkbSlotDarkBase, px, baseH+(windowTop-baseH)*0.5, pz, wallT*1.15, windowTop-baseH, wallT*1.15)
		}
	}

	// 3. Panoramic glass enclosure (front & both sides) + horizontal sill & header frames.
	winH := windowTop - counterTop
	// Front panoramic glass + aluminum/dark mullion divider.
	b.addBox(mtkbSlotGlass, 0, counterTop+winH*0.5, bodyZ+bodyD*0.5-wallT*0.5, bodyW-wallT*1.6, winH*0.92, 0.018)
	b.addBox(mtkbSlotDarkBase, 0, counterTop+0.02, bodyZ+bodyD*0.5-wallT*0.5, bodyW, 0.04, wallT*1.1)
	b.addBox(mtkbSlotDarkBase, 0, windowTop-0.02, bodyZ+bodyD*0.5-wallT*0.5, bodyW, 0.04, wallT*1.1)
	// Side panoramic windows.
	for _, sx := range []float64{-1, 1} {
		px := sx * (bodyW*0.5 - wallT*0.5)
		b.addBox(mtkbSlotGlass, px, counterTop+winH*0.5, bodyZ, 0.018, winH*0.92, bodyD-wallT*1.6)
		b.addBox(mtkbSlotDarkBase, px, counterTop+0.02, bodyZ, wallT*1.1, 0.04, bodyD)
		b.addBox(mtkbSlotDarkBase, px, windowTop-0.02, bodyZ, wallT*1.1, 0.04, bodyD)
	}

	// Front transaction counter + recessed stainless/brass coin tray + acoustic speak-grille disc.
	frontZ := bodyZ + bodyD*0.5
	b.addCoinTray(0, counterTop, frontZ, bodyW*0.86, math.Max(0.24, bodyD*0.24), mtkbSlotCreamStripe)
	b.addSpeakGrille(0, counterTop+winH*0.30, frontZ-wallT*0.35, math.Min(0.16, bodyW*0.12), false)

	// 4. Elevated fascia & digital price display board.
	b.addBox(mtkbSlotCreamStripe, 0, (windowTop+fasciaTop)*0.5, bodyZ, bodyW+0.08, fasciaTop-windowTop, bodyD+0.08)
	// Framed digital price & admission display screen mounted on the front fascia.
	dispW := bodyW * 0.78
	dispH := (fasciaTop - windowTop) * 0.74
	dispY := (windowTop + fasciaTop) * 0.5
	b.addBox(mtkbSlotDarkBase, 0, dispY, frontZ+0.06, dispW+0.06, dispH+0.05, 0.055)
	b.addBox(mtkbSlotEmissive, 0, dispY, frontZ+0.092, dispW, dispH, 0.018)
	// Side illuminated strip accents.
	for _, sx := range []float64{-1, 1} {
		b.addBox(mtkbSlotEmissive, sx*(bodyW*0.5+0.045), dispY, bodyZ, 0.016, dispH*0.45, bodyD*0.65)
	}

	// 5. Cantilevered sloped overhanging awning roof reaching exact height H.
	roofW := W * 1.04
	roofD := D * 0.92
	roofMidY := (fasciaTop + roofTop) * 0.52
	roofThick := (roofTop - fasciaTop) * 0.28
	pitch := -0.11 // Slopes gently down toward rear, rising to front canopy edge.
	b.addTiltBox(mtkbSlotCanopy, 0, roofMidY, bodyZ+D*0.09, roofW, roofThick, roofD, pitch, 0)
	// Front canopy fascia trim bar reaching H.
	b.addBox(mtkbSlotBrassTrim, 0, roofTop-roofThick*0.45, bodyZ+D*0.09+roofD*0.48, roofW+0.02, roofThick*0.90, 0.045)

	// Diagonal steel/brass canopy support struts under front overhang.
	for _, sx := range []float64{-0.38, 0.38} {
		p0 := math3d.Vec3{X: float32(sx * bodyW), Y: float32(windowTop - 0.05), Z: float32(frontZ)}
		p1 := math3d.Vec3{X: float32(sx * bodyW), Y: float32(roofTop - roofThick*0.8), Z: float32(frontZ + D*0.34)}
		b.addTubeSegment(mtkbSlotBrassTrim, p0, p1, 0.024, 0.024, 8)
	}
	// Recessed warm soffit downlights under the front awning overhang.
	for _, lx := range []float64{-0.30, 0.0, 0.30} {
		b.addSphere(mtkbSlotEmissive, lx*bodyW, fasciaTop+0.02, frontZ+D*0.24, 0.036, 6, 8)
	}

	// 6. Queue stanchions & sagging barrier ropes in front of the kiosk.
	stanchionH := math.Min(0.95, counterTop*0.82)
	stanchionBaseR := math.Min(0.14, W*0.08)
	frontLineZ := frontZ + math.Max(0.42, D*0.28)
	nearLineZ := frontZ + math.Max(0.18, D*0.11)
	spreadX := bodyW * 0.44
	jitter := (rng.Float64() - 0.5) * 0.04

	for _, side := range []float64{-1, 1} {
		x0 := side * (spreadX + jitter)
		// Rear stanchion (near kiosk corner) and front stanchion (forming entry lane).
		for _, pz := range []float64{nearLineZ, frontLineZ} {
			b.addCylinder(mtkbSlotDarkBase, x0, pz, 0, 0.035, stanchionBaseR, stanchionBaseR*0.75, 12, 0, true, true)
			b.addCylinder(mtkbSlotBrassTrim, x0, pz, 0.035, stanchionH-0.04, 0.022, 0.022, 10, 0, false, false)
			b.addSphere(mtkbSlotBrassTrim, x0, stanchionH, pz, 0.038, 6, 8)
		}
		// Sagging velvet barrier rope connecting the pair on each side.
		b.addRopeCatenary(mtkbSlotInterior,
			math3d.Vec3{X: float32(x0), Y: float32(stanchionH - 0.07), Z: float32(nearLineZ)},
			math3d.Vec3{X: float32(x0), Y: float32(stanchionH - 0.07), Z: float32(frontLineZ)},
			0.11, 0.018, 10)
	}

	// 7. Interior desk, ergonomic stool, POS monitor, and ticket dispenser.
	b.addBox(mtkbSlotInterior, 0, counterTop-0.03, bodyZ+bodyD*0.18, bodyW-wallT*2.2, 0.045, bodyD*0.44)
	b.addBoothStool(0, bodyZ-bodyD*0.16, counterTop*0.64, math.Min(0.20, bodyW*0.16), rng)
	b.addTicketDispenser(bodyW*0.24, counterTop-0.005, bodyZ+bodyD*0.20, math.Min(1.0, bodyW*0.65), (rng.Float64()-0.5)*0.25)

	// Interior POS terminal screen.
	posX := -bodyW * 0.20
	posZ := bodyZ + bodyD*0.18
	b.addBox(mtkbSlotDarkBase, posX, counterTop+0.04, posZ, 0.14, 0.08, 0.10)
	b.addTiltBox(mtkbSlotDarkBase, posX, counterTop+0.15, posZ, 0.24, 0.16, 0.028, -0.25, 0.22)
	b.addTiltBox(mtkbSlotEmissive, posX+0.004, counterTop+0.15, posZ-0.016, 0.20, 0.12, 0.012, -0.25, 0.22)

	// Interior ceiling LED bar.
	b.addBox(mtkbSlotEmissive, 0, windowTop-0.04, bodyZ, bodyW*0.52, 0.025, 0.08)
}

type mtkbPalette struct {
	primaryWood     [3]float32
	primaryWoodR    float32
	primaryWoodM    float32
	creamStripe     [3]float32
	creamStripeR    float32
	brass           [3]float32
	brassR          float32
	brassM          float32
	darkBase        [3]float32
	darkBaseR       float32
	darkBaseM       float32
	glass           [3]float32
	glassAlpha      float32
	canopy          [3]float32
	canopyR         float32
	canopyM         float32
	interior        [3]float32
	interiorR       float32
	emissBase       [3]float32
	emissGlow       [3]float32
	emissOffBase    [3]float32
	primaryWoodName string
	creamStripeName string
	brassName       string
	darkBaseName    string
	glassName       string
	canopyName      string
	interiorName    string
	emissName       string
}

func mtkbPaletteFor(style string) mtkbPalette {
	switch style {
	case "cinema":
		return mtkbPalette{
			primaryWood:     [3]float32{0.24, 0.13, 0.08},
			primaryWoodR:    0.34,
			primaryWoodM:    0.04,
			creamStripe:     [3]float32{0.84, 0.77, 0.62},
			creamStripeR:    0.38,
			brass:           [3]float32{0.84, 0.67, 0.28},
			brassR:          0.22,
			brassM:          0.92,
			darkBase:        [3]float32{0.08, 0.09, 0.10},
			darkBaseR:       0.18,
			darkBaseM:       0.06,
			glass:           [3]float32{0.84, 0.91, 0.94},
			glassAlpha:      0.34,
			canopy:          [3]float32{0.16, 0.14, 0.13},
			canopyR:         0.30,
			canopyM:         0.68,
			interior:        [3]float32{0.46, 0.09, 0.12},
			interiorR:       0.72,
			emissBase:       [3]float32{1.00, 0.90, 0.68},
			emissGlow:       [3]float32{1.00, 0.78, 0.36},
			emissOffBase:    [3]float32{0.58, 0.55, 0.48},
			primaryWoodName: "cinema_walnut_wood",
			creamStripeName: "cinema_champagne_fluting",
			brassName:       "cinema_gilded_brass",
			darkBaseName:    "cinema_dark_marble",
			glassName:       "cinema_curved_glass",
			canopyName:      "cinema_deco_crown",
			interiorName:    "cinema_velvet_interior",
			emissName:       "cinema_deco_neon",
		}
	case "park":
		return mtkbPalette{
			primaryWood:     [3]float32{0.52, 0.32, 0.17},
			primaryWoodR:    0.58,
			primaryWoodM:    0.02,
			creamStripe:     [3]float32{0.91, 0.90, 0.86},
			creamStripeR:    0.42,
			brass:           [3]float32{0.76, 0.78, 0.80},
			brassR:          0.26,
			brassM:          0.86,
			darkBase:        [3]float32{0.18, 0.20, 0.23},
			darkBaseR:       0.52,
			darkBaseM:       0.28,
			glass:           [3]float32{0.78, 0.90, 0.96},
			glassAlpha:      0.32,
			canopy:          [3]float32{0.12, 0.38, 0.56},
			canopyR:         0.48,
			canopyM:         0.10,
			interior:        [3]float32{0.54, 0.11, 0.14},
			interiorR:       0.74,
			emissBase:       [3]float32{0.82, 0.96, 1.00},
			emissGlow:       [3]float32{0.42, 0.86, 1.00},
			emissOffBase:    [3]float32{0.20, 0.24, 0.28},
			primaryWoodName: "park_cedar_cladding",
			creamStripeName: "park_fascia_trim",
			brassName:       "park_brushed_steel",
			darkBaseName:    "park_concrete_frame",
			glassName:       "park_kiosk_glass",
			canopyName:      "park_awning_canopy",
			interiorName:    "park_stanchion_rope",
			emissName:       "park_digital_display",
		}
	default: // carnival
		return mtkbPalette{
			primaryWood:     [3]float32{0.70, 0.11, 0.11},
			primaryWoodR:    0.46,
			primaryWoodM:    0.02,
			creamStripe:     [3]float32{0.95, 0.90, 0.78},
			creamStripeR:    0.50,
			brass:           [3]float32{0.82, 0.64, 0.25},
			brassR:          0.26,
			brassM:          0.88,
			darkBase:        [3]float32{0.16, 0.14, 0.13},
			darkBaseR:       0.68,
			darkBaseM:       0.08,
			glass:           [3]float32{0.82, 0.92, 0.94},
			glassAlpha:      0.34,
			canopy:          [3]float32{0.74, 0.10, 0.12},
			canopyR:         0.66,
			canopyM:         0.02,
			interior:        [3]float32{0.44, 0.28, 0.15},
			interiorR:       0.62,
			emissBase:       [3]float32{1.00, 0.93, 0.72},
			emissGlow:       [3]float32{1.00, 0.82, 0.40},
			emissOffBase:    [3]float32{0.62, 0.58, 0.50},
			primaryWoodName: "carnival_red_wood",
			creamStripeName: "carnival_cream_stripe",
			brassName:       "carnival_burnished_brass",
			darkBaseName:    "carnival_dark_plinth",
			glassName:       "carnival_window_glass",
			canopyName:      "carnival_tent_canopy",
			interiorName:    "carnival_interior_wood",
			emissName:       "carnival_marquee_bulbs",
		}
	}
}

func mtkbBuildScene(opts mtkbOptions) (*scenemodel.Built, mtkbReport, error) {
	b := mtkbNewBuilder()
	rng := rand.New(rand.NewSource(opts.Seed))

	switch opts.Style {
	case "carnival":
		b.buildCarnival(opts, rng)
	case "cinema":
		b.buildCinema(opts, rng)
	case "park":
		b.buildPark(opts, rng)
	default:
		return nil, mtkbReport{}, fmt.Errorf("gen mesh ticketbooth: unsupported style %q", opts.Style)
	}

	// Ground geometry at Y = 0 if floating-point rounding shifted minY slightly.
	minY := math.Inf(1)
	for _, sub := range b.slots {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range b.slots {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mtkbPaletteFor(opts.Style)
	emissBase := pal.emissOffBase
	emissGlow := [3]float32{0, 0, 0}
	if opts.Lit {
		emissBase = pal.emissBase
		emissGlow = pal.emissGlow
	}

	slotSpecs := [mtkbSlotCount]scenemodel.Material{
		mtkbSlotPrimaryWood: {
			Name:      pal.primaryWoodName,
			BaseColor: math3d.Vec4{X: pal.primaryWood[0], Y: pal.primaryWood[1], Z: pal.primaryWood[2], W: 1},
			Roughness: pal.primaryWoodR,
			Metallic:  pal.primaryWoodM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mtkbSlotCreamStripe: {
			Name:        pal.creamStripeName,
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: pal.creamStripe[0], Y: pal.creamStripe[1], Z: pal.creamStripe[2], W: 1},
			Roughness:   pal.creamStripeR,
			Metallic:    0.02,
			AlphaMode:   render3d.AlphaOpaque,
		},
		mtkbSlotBrassTrim: {
			Name:      pal.brassName,
			BaseColor: math3d.Vec4{X: pal.brass[0], Y: pal.brass[1], Z: pal.brass[2], W: 1},
			Roughness: pal.brassR,
			Metallic:  pal.brassM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mtkbSlotDarkBase: {
			Name:      pal.darkBaseName,
			BaseColor: math3d.Vec4{X: pal.darkBase[0], Y: pal.darkBase[1], Z: pal.darkBase[2], W: 1},
			Roughness: pal.darkBaseR,
			Metallic:  pal.darkBaseM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mtkbSlotGlass: {
			Name:      pal.glassName,
			BaseColor: math3d.Vec4{X: pal.glass[0], Y: pal.glass[1], Z: pal.glass[2], W: pal.glassAlpha},
			Roughness: 0.08,
			Metallic:  0.05,
			AlphaMode: render3d.AlphaBlend,
		},
		mtkbSlotCanopy: {
			Name:        pal.canopyName,
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: pal.canopy[0], Y: pal.canopy[1], Z: pal.canopy[2], W: 1},
			Roughness:   pal.canopyR,
			Metallic:    pal.canopyM,
			AlphaMode:   render3d.AlphaOpaque,
		},
		mtkbSlotInterior: {
			Name:      pal.interiorName,
			BaseColor: math3d.Vec4{X: pal.interior[0], Y: pal.interior[1], Z: pal.interior[2], W: 1},
			Roughness: pal.interiorR,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		},
		mtkbSlotEmissive: {
			Name:      pal.emissName,
			BaseColor: math3d.Vec4{X: emissBase[0], Y: emissBase[1], Z: emissBase[2], W: 1},
			Emissive:  math3d.Vec3{X: emissGlow[0], Y: emissGlow[1], Z: emissGlow[2]},
			Roughness: 0.18,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, mtkbSlotCount)
	matNames := make([]string, 0, mtkbSlotCount)
	for s := mtkbSlot(0); s < mtkbSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := slotSpecs[s]
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ticket_booth")
	if err := root.AddChild(node); err != nil {
		return nil, mtkbReport{}, fmt.Errorf("gen mesh ticketbooth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ticket_booth": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ticket_booth",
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

	rep := mtkbReport{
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
		BoundsMin: mtkbCleanVec3(bMin),
		BoundsMax: mtkbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtkbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mtkbWriteGLB(outPath string, opts mtkbOptions) (mtkbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtkbReport{}, errors.New("gen mesh ticketbooth: output path is required")
	}

	built, rep, err := mtkbBuildScene(opts)
	if err != nil {
		return mtkbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtkbReport{}, fmt.Errorf("gen mesh ticketbooth: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtkbReport{}, fmt.Errorf("gen mesh ticketbooth: mkdir: %w", err)
	}
	if err := mtkbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtkbReport{}, fmt.Errorf("gen mesh ticketbooth: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtkbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshticketbooth-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
