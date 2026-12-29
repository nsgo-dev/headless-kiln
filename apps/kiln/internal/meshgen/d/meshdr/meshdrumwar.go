package meshdr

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshdrumwarCommand = &clikit.Command{
	Name:    "meshwardrum",
	Summary: "Generate procedural Japanese odaiko war drum, tribal hide battle drum, and Napoleonic military parade drum GLBs",
	Define:  mdrmwDefine,
}

const (
	mdrmwDefaultStyle  = "odaiko"
	mdrmwDefaultWidth  = 1.4
	mdrmwDefaultDepth  = 1.2
	mdrmwDefaultHeight = 1.8
	mdrmwDefaultSticks = true
	mdrmwDefaultSeed   = int64(1)
)

type mdrmwSlot int

const (
	mdrmwSlotShell mdrmwSlot = iota
	mdrmwSlotHead
	mdrmwSlotStand
	mdrmwSlotMetal
	mdrmwSlotAccent
	mdrmwSlotCord
	mdrmwSlotSticks
	mdrmwSlotCount
)

type mdrmwOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sticks bool
	Seed   int64
}

type mdrmwReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sticks    bool       `json:"sticks"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdrmwResult struct {
	clikit.Result
	mdrmwReport
}

func mdrmwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sticks  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdrmwDefaultStyle, "drum `style`: odaiko, tribal, or parade; kiln gen mesh taiko is the full version of odaiko")
	fs.Float64Var(&width, "width", mdrmwDefaultWidth, "overall drum assembly `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mdrmwDefaultDepth, "overall drum assembly `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mdrmwDefaultHeight, "overall drum assembly `height` in meters (> 0)")
	fs.BoolVar(&sticks, "sticks", mdrmwDefaultSticks, "include pair of drumsticks or mallets on stand or drumhead")
	fs.Int64Var(&seed, "seed", mdrmwDefaultSeed, "deterministic PRNG `seed` for prop and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wardrum takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wardrum needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "odaiko", "tribal", "parade":
		default:
			return clikit.Usagef("-style must be odaiko, tribal, or parade, got %q", style)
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

		opts := mdrmwOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sticks: sticks,
			Seed:   seed,
		}

		rep, err := mdrmwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrmwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwardrum"},
			mdrmwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, sticks=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sticks, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mdrmwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdrmwBuilder struct {
	slots [mdrmwSlotCount]*mdrmwSubmesh
}

func mdrmwNewBuilder() *mdrmwBuilder {
	b := &mdrmwBuilder{}
	for i := range b.slots {
		b.slots[i] = &mdrmwSubmesh{}
	}
	return b
}

func mdrmwVec(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdrmwNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mdrmwCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mdrmwSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mdrmwAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mdrmwScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func mdrmwBasisFromDir(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	w := mdrmwNormalize(dir)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(w.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mdrmwNormalize(mdrmwCross(ref, w))
	v := mdrmwNormalize(mdrmwCross(w, u))
	return u, v, w
}

func (b *mdrmwBuilder) addVert(slot mdrmwSlot, p, n math3d.Vec3, u, v float32) uint32 {
	sub := b.slots[slot]
	idx := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p)
	sub.normals = append(sub.normals, mdrmwNormalize(n))
	sub.uvs = append(sub.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (b *mdrmwBuilder) addQuad(slot mdrmwSlot, p0, p1, p2, p3 math3d.Vec3, uScale, vScale float32) {
	n := mdrmwNormalize(mdrmwCross(mdrmwSub(p1, p0), mdrmwSub(p2, p0)))
	i0 := b.addVert(slot, p0, n, 0, 0)
	i1 := b.addVert(slot, p1, n, uScale, 0)
	i2 := b.addVert(slot, p2, n, uScale, vScale)
	i3 := b.addVert(slot, p3, n, 0, vScale)
	sub := b.slots[slot]
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mdrmwBuilder) addBox(slot mdrmwSlot, cx, cy, cz, sx, sy, sz float64) {
	b.addTiltBox(slot, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (b *mdrmwBuilder) addTiltBox(slot mdrmwSlot, cx, cy, cz, sx, sy, sz, pitch, yaw, roll float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Roll around Z, pitch around X, yaw around Y.
		x0 := lx*cr - ly*sr
		y0 := lx*sr + ly*cr
		y1 := y0*cp - lz*sp
		z1 := y0*sp + lz*cp
		x2 := x0*cyw + z1*syw
		z2 := -x0*syw + z1*cyw
		return mdrmwVec(cx+x2, cy+y1, cz+z2)
	}

	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.addQuad(slot, p001, p101, p111, p011, float32(sx), float32(sy))
	b.addQuad(slot, p100, p000, p010, p110, float32(sx), float32(sy))
	b.addQuad(slot, p101, p100, p110, p111, float32(sz), float32(sy))
	b.addQuad(slot, p000, p001, p011, p010, float32(sz), float32(sy))
	b.addQuad(slot, p011, p111, p110, p010, float32(sx), float32(sz))
	b.addQuad(slot, p000, p100, p101, p001, float32(sx), float32(sz))
}

// addSegment adds a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (b *mdrmwBuilder) addSegment(slot mdrmwSlot, p0, p1 math3d.Vec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	if segs < 3 {
		segs = 3
	}
	diff := mdrmwSub(p1, p0)
	length := math.Sqrt(float64(diff.X)*float64(diff.X) + float64(diff.Y)*float64(diff.Y) + float64(diff.Z)*float64(diff.Z))
	if length < 1e-6 {
		return
	}
	u, v, w := mdrmwBasisFromDir(diff)
	slope := (r0 - r1) / length

	sub := b.slots[slot]
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mdrmwAdd(mdrmwScale(u, ca), mdrmwScale(v, sa))
		nrm := mdrmwNormalize(mdrmwAdd(radDir, mdrmwScale(w, float32(slope))))
		q0 := mdrmwAdd(p0, mdrmwScale(radDir, float32(r0)))
		q1 := mdrmwAdd(p1, mdrmwScale(radDir, float32(r1)))
		ring0[i] = b.addVert(slot, q0, nrm, float32(frac), 0)
		ring1[i] = b.addVert(slot, q1, nrm, float32(frac), float32(length))
	}
	for i := 0; i < segs; i++ {
		sub.indices = append(sub.indices, ring0[i], ring0[i+1], ring1[i+1], ring0[i], ring1[i+1], ring1[i])
	}

	if capStart && r0 > 1e-6 {
		nStart := mdrmwScale(w, -1)
		cIdx := b.addVert(slot, p0, nStart, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mdrmwAdd(mdrmwScale(u, ca), mdrmwScale(v, sa))
			q := mdrmwAdd(p0, mdrmwScale(radDir, float32(r0)))
			capRing[i] = b.addVert(slot, q, nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, cIdx, capRing[i+1], capRing[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		cIdx := b.addVert(slot, p1, w, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mdrmwAdd(mdrmwScale(u, ca), mdrmwScale(v, sa))
			q := mdrmwAdd(p1, mdrmwScale(radDir, float32(r1)))
			capRing[i] = b.addVert(slot, q, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addLathe builds a closed or open surface of revolution around axis w centered at origin.
// profile contains pairs of (axialOffset, radius).
func (b *mdrmwBuilder) addLathe(slot mdrmwSlot, origin, axis math3d.Vec3, profile [][2]float64, segs int, radialNoise func(ring, seg int) float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	u, v, w := mdrmwBasisFromDir(axis)
	rings := len(profile)
	grid := make([][]uint32, rings)
	for r := 0; r < rings; r++ {
		grid[r] = make([]uint32, segs+1)
		axial := profile[r][0]
		rad := profile[r][1]
		// Estimate axial slope for smooth normals.
		var da, dr float64
		switch {
		case r == 0:
			da = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		case r == rings-1:
			da = profile[r][0] - profile[r-1][0]
			dr = profile[r][1] - profile[r-1][1]
		default:
			da = profile[r+1][0] - profile[r-1][0]
			dr = profile[r+1][1] - profile[r-1][1]
		}
		vCoord := float32(r) / float32(rings-1)
		for s := 0; s <= segs; s++ {
			frac := float64(s) / float64(segs)
			ang := frac * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rLocal := rad
			if radialNoise != nil {
				rLocal += radialNoise(r, s%segs)
			}
			if rLocal < 0 {
				rLocal = 0
			}
			radDir := mdrmwAdd(mdrmwScale(u, ca), mdrmwScale(v, sa))
			p := mdrmwAdd(origin, mdrmwAdd(mdrmwScale(w, float32(axial)), mdrmwScale(radDir, float32(rLocal))))
			nrm := mdrmwNormalize(mdrmwAdd(mdrmwScale(radDir, float32(da)), mdrmwScale(w, float32(-dr))))
			grid[r][s] = b.addVert(slot, p, nrm, float32(frac), vCoord)
		}
	}
	sub := b.slots[slot]
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			sub.indices = append(sub.indices,
				grid[r][s], grid[r][s+1], grid[r+1][s+1],
				grid[r][s], grid[r+1][s+1], grid[r+1][s],
			)
		}
	}
}

// addTorus builds a torus centered at center whose hole axis is axis.
func (b *mdrmwBuilder) addTorus(slot mdrmwSlot, center, axis math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	u, v, w := mdrmwBasisFromDir(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		grid[i] = make([]uint32, minSegs+1)
		fMaj := float64(i) / float64(majSegs)
		theta := fMaj * 2.0 * math.Pi
		ct, st := float32(math.Cos(theta)), float32(math.Sin(theta))
		radDir := mdrmwAdd(mdrmwScale(u, ct), mdrmwScale(v, st))
		ringCenter := mdrmwAdd(center, mdrmwScale(radDir, float32(majorR)))
		for j := 0; j <= minSegs; j++ {
			fMin := float64(j) / float64(minSegs)
			phi := fMin * 2.0 * math.Pi
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			nrm := mdrmwNormalize(mdrmwAdd(mdrmwScale(radDir, cp), mdrmwScale(w, sp)))
			p := mdrmwAdd(ringCenter, mdrmwScale(nrm, float32(minorR)))
			grid[i][j] = b.addVert(slot, p, nrm, float32(fMaj), float32(fMin))
		}
	}
	sub := b.slots[slot]
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			sub.indices = append(sub.indices,
				grid[i][j], grid[i+1][j], grid[i+1][j+1],
				grid[i][j], grid[i+1][j+1], grid[i][j+1],
			)
		}
	}
}

// addSphere adds a UV sphere (or ellipsoid when sy != sx).
func (b *mdrmwBuilder) addSphere(slot mdrmwSlot, center math3d.Vec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		grid[i] = make([]uint32, lonSegs+1)
		v := float64(i) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			p := mdrmwVec(
				float64(center.X)+nx*rx,
				float64(center.Y)+ny*ry,
				float64(center.Z)+nz*rz,
			)
			nrm := mdrmwNormalize(mdrmwVec(nx/math.Max(rx, 1e-5), ny/math.Max(ry, 1e-5), nz/math.Max(rz, 1e-5)))
			grid[i][j] = b.addVert(slot, p, nrm, float32(u), float32(v))
		}
	}
	sub := b.slots[slot]
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			sub.indices = append(sub.indices,
				grid[i][j], grid[i+1][j+1], grid[i][j+1],
				grid[i][j], grid[i+1][j], grid[i+1][j+1],
			)
		}
	}
}

// addDomedHead builds a subtly domed circular drumhead facing along +axis (sign=+1) or -axis (sign=-1).
func (b *mdrmwBuilder) addDomedHead(slot mdrmwSlot, center, axis math3d.Vec3, radius, domeHeight float64, sign float64, rings, segs int) {
	u, v, w := mdrmwBasisFromDir(axis)
	if sign < 0 {
		w = mdrmwScale(w, -1)
		v = mdrmwScale(v, -1)
	}
	sub := b.slots[slot]
	cPos := mdrmwAdd(center, mdrmwScale(w, float32(domeHeight)))
	cIdx := b.addVert(slot, cPos, w, 0.5, 0.5)

	ringVerts := make([][]uint32, rings)
	for r := 1; r <= rings; r++ {
		ringVerts[r-1] = make([]uint32, segs+1)
		t := float64(r) / float64(rings)
		rr := radius * t
		dh := domeHeight * (1.0 - t*t)
		slope := 2.0 * domeHeight * t / math.Max(radius, 1e-5)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mdrmwAdd(mdrmwScale(u, ca), mdrmwScale(v, sa))
			p := mdrmwAdd(center, mdrmwAdd(mdrmwScale(radDir, float32(rr)), mdrmwScale(w, float32(dh))))
			nrm := mdrmwNormalize(mdrmwAdd(w, mdrmwScale(radDir, float32(slope))))
			ringVerts[r-1][s] = b.addVert(slot, p, nrm, 0.5+0.5*float32(t)*ca, 0.5+0.5*float32(t)*sa)
		}
	}
	for s := 0; s < segs; s++ {
		sub.indices = append(sub.indices, cIdx, ringVerts[0][s], ringVerts[0][s+1])
	}
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			sub.indices = append(sub.indices,
				ringVerts[r][s], ringVerts[r+1][s], ringVerts[r+1][s+1],
				ringVerts[r][s], ringVerts[r+1][s+1], ringVerts[r][s+1],
			)
		}
	}
}

func (b *mdrmwBuilder) bounds() ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sub := range b.slots {
		for _, v := range sub.positions {
			found = true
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
	return bMin, bMax, found
}

// groundAndCenter shifts all geometry so BoundsMin.Y == 0 and X/Z are centered on 0.
func (b *mdrmwBuilder) groundAndCenter() {
	bMin, bMax, ok := b.bounds()
	if !ok {
		return
	}
	dx := float32(-(bMin[0] + bMax[0]) * 0.5)
	dy := float32(-bMin[1])
	dz := float32(-(bMin[2] + bMax[2]) * 0.5)
	for _, sub := range b.slots {
		for i := range sub.positions {
			sub.positions[i].X += dx
			sub.positions[i].Y += dy
			sub.positions[i].Z += dz
		}
	}
}

// buildOdaiko creates a colossal Japanese odaiko war drum on a carved dark-keyaki A-frame trestle stand.
func mdrmwBuildOdaiko(b *mdrmwBuilder, opts mdrmwOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height

	// Horizontal barrel-curved drum along Z axis.
	drumR := math.Min(w*0.36, h*0.34)
	endR := drumR * 0.84
	halfLen := d * 0.42
	drumCY := h - drumR*1.04
	if drumCY < drumR*1.25 {
		drumCY = drumR * 1.25
	}

	center := mdrmwVec(0, drumCY, 0)
	axis := mdrmwVec(0, 0, 1)

	// Barrel stave shell profile along Z.
	const latheRings = 15
	profile := make([][2]float64, latheRings)
	for i := 0; i < latheRings; i++ {
		t := float64(i)/float64(latheRings-1)*2.0 - 1.0 // -1 .. +1
		bulge := 1.0 - t*t
		rad := endR + (drumR-endR)*math.Pow(bulge, 0.72)
		profile[i] = [2]float64{t * halfLen, rad}
	}
	stavePhase := rng.Float64() * 2.0 * math.Pi
	staveNoise := func(ring, seg int) float64 {
		// Subtle stave fluting along the 28-segment barrel.
		ang := float64(seg)/28.0*2.0*math.Pi + stavePhase
		return math.Sin(ang*14.0) * drumR * 0.004
	}
	b.addLathe(mdrmwSlotShell, center, axis, profile, 28, staveNoise)

	// Rolled cowhide wrap collars & taut drumheads on both ends.
	collarLen := halfLen * 0.08
	for _, side := range []float64{-1, 1} {
		zFace := side * halfLen
		faceCenter := mdrmwVec(0, drumCY, zFace)
		b.addDomedHead(mdrmwSlotHead, faceCenter, axis, endR*0.99, drumR*0.018, side, 4, 28)

		// Hide wrap band over shell lip.
		pWrap0 := mdrmwVec(0, drumCY, zFace-side*collarLen*1.3)
		pWrap1 := mdrmwVec(0, drumCY, zFace+side*collarLen*0.15)
		b.addSegment(mdrmwSlotHead, pWrap0, pWrap1, endR*1.028, endR*1.015, 28, false, false)

		// Painted dark-lacquer emblem ring on each drumhead.
		emblemCenter := mdrmwVec(0, drumCY, zFace+side*(drumR*0.020))
		b.addTorus(mdrmwSlotAccent, emblemCenter, axis, endR*0.36, endR*0.022, 24, 6)
		b.addTorus(mdrmwSlotAccent, emblemCenter, axis, endR*0.16, endR*0.016, 18, 6)

		// Double staggered brass dome tack (byo) rings.
		const tackCount = 24
		for row := 0; row < 2; row++ {
			zTack := zFace - side*(collarLen*(0.35+float64(row)*0.55))
			rTack := endR*1.025 + float64(row)*drumR*0.006
			tackR := drumR * 0.026
			for k := 0; k < tackCount; k++ {
				ang := (float64(k) + float64(row)*0.5) / float64(tackCount) * 2.0 * math.Pi
				tx := math.Cos(ang) * rTack
				ty := drumCY + math.Sin(ang)*rTack
				b.addSphere(mdrmwSlotMetal, mdrmwVec(tx, ty, zTack), tackR, tackR, tackR*0.75, 5, 8)
			}
		}
	}

	// Decorative center waist lacquer bands.
	for _, zOff := range []float64{-halfLen * 0.22, halfLen * 0.22} {
		b.addTorus(mdrmwSlotAccent, mdrmwVec(0, drumCY, zOff), axis, drumR*0.99, drumR*0.016, 28, 6)
	}

	// Forged black-iron carrying rings (kan) and crimson silk tassels on left & right flanks.
	for _, sx := range []float64{-1, 1} {
		plateX := sx * (drumR * 1.005)
		// Diamond/flower mount plate.
		b.addTiltBox(mdrmwSlotAccent, plateX, drumCY, 0, drumR*0.05, drumR*0.22, drumR*0.22, 0, 0, 0)
		b.addSphere(mdrmwSlotMetal, mdrmwVec(plateX+sx*drumR*0.03, drumCY, 0), drumR*0.035, drumR*0.035, drumR*0.035, 5, 8)
		// Hanging iron ring.
		swing := (rng.Float64() - 0.5) * 0.14
		ringR := drumR * 0.14
		ringCenter := mdrmwVec(plateX+sx*(drumR*0.06+math.Sin(swing)*ringR*0.2), drumCY-ringR*0.82, 0)
		b.addTorus(mdrmwSlotAccent, ringCenter, mdrmwVec(1, 0, 0), ringR, drumR*0.022, 18, 6)

		// Crimson ceremonial tassel cord hanging from the carrying ring.
		tTop := mdrmwVec(float64(ringCenter.X)+sx*drumR*0.01, float64(ringCenter.Y)-ringR, 0)
		tKnot := mdrmwVec(float64(tTop.X), float64(tTop.Y)-drumR*0.18, 0)
		tBot := mdrmwVec(float64(tTop.X), float64(tKnot.Y)-drumR*0.26, 0)
		b.addSegment(mdrmwSlotCord, tTop, tKnot, drumR*0.022, drumR*0.024, 8, true, true)
		b.addSphere(mdrmwSlotCord, tKnot, drumR*0.042, drumR*0.042, drumR*0.042, 6, 8)
		b.addSegment(mdrmwSlotCord, tKnot, tBot, drumR*0.028, drumR*0.055, 10, true, true)
	}

	// Carved dark-keyaki A-frame trestle stand (yagura/miya cradle) grounded at y = 0.
	standHalfW := w * 0.44
	standHalfD := math.Min(d*0.44, halfLen*0.92)
	skidH := h * 0.055
	skidW := w * 0.085
	postT := w * 0.065

	// Two grounded base skids running along Z, plus curved upturned foot tips.
	for _, sx := range []float64{-1, 1} {
		xSkid := sx * standHalfW
		b.addBox(mdrmwSlotStand, xSkid, skidH*0.5, 0, skidW, skidH, standHalfD*2.0)
		// Ornamental flared feet caps at front and back of skid.
		for _, sz := range []float64{-1, 1} {
			b.addTiltBox(mdrmwSlotStand, xSkid, skidH*0.72, sz*(standHalfD+skidH*0.35), skidW*1.08, skidH*0.85, skidH*0.95, sz*0.35, 0, 0)
			// Brass corner shoe cap.
			b.addBox(mdrmwSlotMetal, xSkid, skidH*0.52, sz*standHalfD, skidW*1.06, skidH*0.35, skidH*0.22)
		}

		// Splayed A-frame legs rising from front/back of skid to cradle beam under drum.
		cradleTopY := drumCY - drumR*0.56
		cradleX := sx * (drumR * 0.72)
		for _, sz := range []float64{-1, 1} {
			pFoot := mdrmwVec(xSkid, skidH*0.9, sz*standHalfD*0.74)
			pTop := mdrmwVec(cradleX, cradleTopY, sz*halfLen*0.52)
			b.addSegment(mdrmwSlotStand, pFoot, pTop, postT*0.58, postT*0.52, 8, true, true)
		}
		// Horizontal side rail connecting the A-frame legs.
		midY := skidH + (cradleTopY-skidH)*0.44
		midX := (xSkid + cradleX) * 0.5
		b.addBox(mdrmwSlotStand, midX, midY, 0, postT*0.85, postT*0.95, standHalfD*1.32)

		// Longitudinal cradle rail supporting the drum belly.
		b.addBox(mdrmwSlotStand, cradleX, cradleTopY, 0, postT*1.05, postT*1.1, halfLen*1.28)
		// Crimson felt saddle cushion pad along the inner top edge of the cradle rail.
		b.addTiltBox(mdrmwSlotCord, cradleX-sx*postT*0.35, cradleTopY+postT*0.55, 0, postT*0.55, postT*0.38, halfLen*1.12, 0, 0, sx*0.48)
	}

	// Lower and upper cross-stretchers connecting left and right trestles with projecting tenons.
	stretcherY1 := skidH * 1.15
	stretcherY2 := (drumCY - drumR*0.82)
	if stretcherY2 < stretcherY1+h*0.18 {
		stretcherY2 = stretcherY1 + h*0.18
	}
	for _, sz := range []float64{-1, 1} {
		zPos := sz * standHalfD * 0.58
		b.addBox(mdrmwSlotStand, 0, stretcherY1, zPos, standHalfW*2.26, postT*0.85, postT*0.85)
		// Wedged key pins on protruding tenon ends.
		for _, sx := range []float64{-1, 1} {
			b.addBox(mdrmwSlotMetal, sx*(standHalfW+skidW*0.62), stretcherY1, zPos, postT*0.22, postT*1.25, postT*0.35)
		}
	}
	// Curved U-cradle crossbeams cradling the underside of the drum.
	for _, sz := range []float64{-1, 1} {
		zBeam := sz * halfLen * 0.48
		b.addBox(mdrmwSlotStand, 0, stretcherY2, zBeam, drumR*1.58, postT*0.95, postT*0.95)
		// Brass ornamental rosette studs on front/back stretcher.
		b.addSphere(mdrmwSlotMetal, mdrmwVec(0, stretcherY2, zBeam+sz*postT*0.5), postT*0.35, postT*0.35, postT*0.18, 5, 8)
	}

	// Optional pair of thick hinoki cypress bachi drumsticks resting on front stick-rest brackets.
	if opts.Sticks {
		restY := stretcherY1 + postT*0.85
		restZ := standHalfD * 0.72
		// Carved stick-rest cradle hooks.
		for _, sx := range []float64{-1, 1} {
			b.addBox(mdrmwSlotStand, sx*standHalfW*0.48, restY-postT*0.25, restZ, postT*0.42, postT*0.65, postT*0.9)
		}
		stickLen := math.Min(w*0.68, drumR*1.65)
		stickR := drumR * 0.044
		jitter := (rng.Float64() - 0.5) * 0.05
		for k := 0; k < 2; k++ {
			zS := restZ + (float64(k)-0.5)*stickR*2.8
			ang := jitter + (float64(k)-0.5)*0.04
			dx := math.Cos(ang) * stickLen * 0.5
			dz := math.Sin(ang) * stickLen * 0.5
			p0 := mdrmwVec(-dx, restY+stickR*1.05, zS-dz)
			p1 := mdrmwVec(dx, restY+stickR*1.05, zS+dz)
			b.addSegment(mdrmwSlotSticks, p0, p1, stickR*0.86, stickR*1.06, 12, true, true)
		}
	}
}

// buildTribal creates a rough-hewn dark-timber war drum laced with rawhide thongs on a spiked log tripod with bone trophies.
func mdrmwBuildTribal(b *mdrmwBuilder, opts mdrmwOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height

	// Tilted colossal war drum facing forward-upward (pitch around X).
	tilt := 0.34 // ~19.5 deg forward tilt
	axis := mdrmwNormalize(mdrmwVec(0, math.Cos(tilt), math.Sin(tilt)))
	drumR := math.Min(w, d) * 0.34
	drumLen := h * 0.44
	drumCY := h * 0.56
	center := mdrmwVec(0, drumCY, 0)

	// Rough-hewn tapered timber shell with organic seed-driven irregularity.
	const rings = 9
	const segs = 16
	profile := make([][2]float64, rings)
	for i := 0; i < rings; i++ {
		t := float64(i) / float64(rings-1) // 0 (bottom) .. 1 (top)
		axial := (t - 0.5) * drumLen
		// Slightly wider at the striking top head, rugged belly bulge.
		rad := drumR * (0.82 + 0.18*t + 0.08*math.Sin(t*math.Pi))
		profile[i] = [2]float64{axial, rad}
	}
	noiseTable := make([]float64, segs)
	for s := 0; s < segs; s++ {
		noiseTable[s] = (rng.Float64() - 0.5) * drumR * 0.045
	}
	b.addLathe(mdrmwSlotShell, center, axis, profile, segs, func(r, s int) float64 {
		return noiseTable[s] * (0.5 + 0.5*math.Sin(float64(r)*0.9))
	})

	// Taut weathered rawhide drumheads at top and bottom + overlapping hide skirt.
	u, v, ax := mdrmwBasisFromDir(axis)
	topC := mdrmwAdd(center, mdrmwScale(ax, float32(drumLen*0.5)))
	botC := mdrmwAdd(center, mdrmwScale(ax, float32(-drumLen*0.5)))
	topR := drumR * 1.01
	botR := drumR * 0.83

	b.addDomedHead(mdrmwSlotHead, topC, ax, topR, drumR*0.025, 1, 4, segs)
	b.addDomedHead(mdrmwSlotHead, botC, ax, botR, drumR*0.015, -1, 3, segs)

	// Hide skirt collars wrapping over top and bottom lips.
	b.addSegment(mdrmwSlotHead,
		mdrmwAdd(center, mdrmwScale(ax, float32(drumLen*0.39))),
		mdrmwAdd(center, mdrmwScale(ax, float32(drumLen*0.51))),
		topR*1.045, topR*1.025, segs, false, false)
	b.addSegment(mdrmwSlotHead,
		mdrmwAdd(center, mdrmwScale(ax, float32(-drumLen*0.51))),
		mdrmwAdd(center, mdrmwScale(ax, float32(-drumLen*0.41))),
		botR*1.03, botR*1.045, segs, false, false)

	// Forged iron reinforcement waist band + crude iron studs.
	b.addTorus(mdrmwSlotMetal, center, ax, drumR*0.995, drumR*0.026, 20, 6)
	const spikeRingCount = 12
	for k := 0; k < spikeRingCount; k++ {
		ang := float64(k) / float64(spikeRingCount) * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mdrmwAdd(mdrmwScale(u, ca), mdrmwScale(v, sa))
		baseP := mdrmwAdd(center, mdrmwScale(radDir, float32(drumR*1.01)))
		tipP := mdrmwAdd(center, mdrmwScale(radDir, float32(drumR*1.16)))
		b.addSegment(mdrmwSlotMetal, baseP, tipP, drumR*0.032, drumR*0.004, 6, true, true)
	}

	// Zigzag rawhide tension thongs lacing top and bottom toggle rings.
	topRingC := mdrmwAdd(center, mdrmwScale(ax, float32(drumLen*0.42)))
	botRingC := mdrmwAdd(center, mdrmwScale(ax, float32(-drumLen*0.42)))
	b.addTorus(mdrmwSlotCord, topRingC, ax, topR*1.055, drumR*0.022, 20, 6)
	b.addTorus(mdrmwSlotCord, botRingC, ax, botR*1.055, drumR*0.022, 20, 6)

	const laceBays = 14
	for k := 0; k < laceBays; k++ {
		a0 := float64(k) / float64(laceBays) * 2.0 * math.Pi
		aMid := (float64(k) + 0.5) / float64(laceBays) * 2.0 * math.Pi
		a1 := float64(k+1) / float64(laceBays) * 2.0 * math.Pi

		ptTop0 := mdrmwAdd(topRingC, mdrmwScale(mdrmwAdd(mdrmwScale(u, float32(math.Cos(a0))), mdrmwScale(v, float32(math.Sin(a0)))), float32(topR*1.055)))
		ptBot := mdrmwAdd(botRingC, mdrmwScale(mdrmwAdd(mdrmwScale(u, float32(math.Cos(aMid))), mdrmwScale(v, float32(math.Sin(aMid)))), float32(botR*1.055)))
		ptTop1 := mdrmwAdd(topRingC, mdrmwScale(mdrmwAdd(mdrmwScale(u, float32(math.Cos(a1))), mdrmwScale(v, float32(math.Sin(a1)))), float32(topR*1.055)))

		b.addSegment(mdrmwSlotCord, ptTop0, ptBot, drumR*0.016, drumR*0.016, 6, false, false)
		b.addSegment(mdrmwSlotCord, ptBot, ptTop1, drumR*0.016, drumR*0.016, 6, false, false)
	}

	// Spiked log tripod stand grounded at y = 0.
	footR := math.Min(w, d) * 0.45
	logR := drumR * 0.115
	tripodTopY := h * 0.88
	var legFoot [3]math3d.Vec3
	var legMid [3]math3d.Vec3
	for k := 0; k < 3; k++ {
		// One rear leg (-Z), two front-flank legs (+Z, ±X).
		ang := -math.Pi*0.5 + float64(k)*2.0*math.Pi/3.0 + (rng.Float64()-0.5)*0.05
		fx := math.Cos(ang) * footR * (w / math.Max(math.Min(w, d), 1e-4)) * 0.92
		fz := math.Sin(ang) * footR * (d / math.Max(math.Min(w, d), 1e-4)) * 0.92
		// Clamp footprint to requested width/depth.
		fx = math.Max(-w*0.47, math.Min(w*0.47, fx))
		fz = math.Max(-d*0.47, math.Min(d*0.47, fz))

		// Top horn passes past the drum belly, flaring slightly outward.
		tx := math.Cos(ang) * drumR * 0.98
		tz := math.Sin(ang) * drumR * 0.98
		if k == 0 {
			// Rear leg rises taller as a war-banner / trophy horn.
			tx *= 0.85
		}
		pFoot := mdrmwVec(fx, 0, fz)
		pTop := mdrmwVec(tx, tripodTopY*(0.92+0.08*float64(k%2)), tz)
		legFoot[k] = pFoot
		legMid[k] = mdrmwVec((fx+tx)*0.52, tripodTopY*0.36, (fz+tz)*0.52)

		b.addSegment(mdrmwSlotStand, pFoot, pTop, logR*1.12, logR*0.78, 8, true, true)

		// Forged iron foot collar near ground.
		pCol0 := mdrmwAdd(pFoot, mdrmwScale(mdrmwSub(pTop, pFoot), 0.06))
		pCol1 := mdrmwAdd(pFoot, mdrmwScale(mdrmwSub(pTop, pFoot), 0.14))
		b.addSegment(mdrmwSlotMetal, pCol0, pCol1, logR*1.18, logR*1.14, 8, true, true)

		// Forged iron spike capping each log horn.
		legDir := mdrmwNormalize(mdrmwSub(pTop, pFoot))
		spikeTip := mdrmwAdd(pTop, mdrmwScale(legDir, float32(h*0.11)))
		b.addSegment(mdrmwSlotMetal, pTop, spikeTip, logR*0.72, logR*0.06, 7, true, true)

		// Rawhide lashing wrap where leg cradles the drum.
		lash0 := mdrmwAdd(pFoot, mdrmwScale(mdrmwSub(pTop, pFoot), 0.56))
		lash1 := mdrmwAdd(pFoot, mdrmwScale(mdrmwSub(pTop, pFoot), 0.68))
		b.addSegment(mdrmwSlotCord, lash0, lash1, logR*1.08, logR*1.08, 8, true, true)
	}

	// Cross-brace logs tying the tripod legs together beneath the drum.
	for k := 0; k < 3; k++ {
		next := (k + 1) % 3
		b.addSegment(mdrmwSlotStand, legMid[k], legMid[next], logR*0.62, logR*0.62, 7, true, true)
		// Rawhide lashing knots at joints.
		b.addSphere(mdrmwSlotCord, legMid[k], logR*1.15, logR*1.15, logR*1.15, 6, 8)
	}

	// Bleached bone trophies & curved tusks lashed to the front cross-brace and tripod horns.
	frontMid := mdrmwVec(
		float64(legMid[1].X+legMid[2].X)*0.5,
		float64(legMid[1].Y+legMid[2].Y)*0.5,
		float64(legMid[1].Z+legMid[2].Z)*0.5,
	)
	for i := -2; i <= 2; i++ {
		offX := float64(i) * drumR * 0.22
		boneLen := drumR * (0.42 - math.Abs(float64(i))*0.05)
		p0 := mdrmwVec(float64(frontMid.X)+offX, float64(frontMid.Y)+logR*0.2, float64(frontMid.Z)+logR*0.4)
		p1 := mdrmwVec(float64(frontMid.X)+offX*1.15, float64(frontMid.Y)-boneLen, float64(frontMid.Z)+logR*0.95)
		b.addSegment(mdrmwSlotAccent, p0, p1, logR*0.26, logR*0.07, 7, true, true)
		b.addSphere(mdrmwSlotAccent, p0, logR*0.32, logR*0.24, logR*0.24, 5, 6)
	}
	// Curved boar-tusk trophies flanking the front tripod horns.
	for _, sx := range []float64{-1, 1} {
		tBase := mdrmwVec(sx*drumR*0.86, tripodTopY*0.76, drumR*0.56)
		tMid := mdrmwVec(sx*drumR*1.14, tripodTopY*0.82, drumR*0.72)
		tTip := mdrmwVec(sx*drumR*1.08, tripodTopY*0.96, drumR*0.64)
		b.addSegment(mdrmwSlotAccent, tBase, tMid, logR*0.34, logR*0.22, 8, true, false)
		b.addSegment(mdrmwSlotAccent, tMid, tTip, logR*0.22, logR*0.04, 8, false, true)
	}

	// Optional pair of leather-wrapped war mallets resting crossed across the drumhead.
	if opts.Sticks {
		headSurface := mdrmwAdd(topC, mdrmwScale(ax, float32(drumR*0.07)))
		malletLen := drumR * 1.42
		shaftR := drumR * 0.040
		headR := drumR * 0.115
		seedRot := (rng.Float64() - 0.5) * 0.25
		for k := 0; k < 2; k++ {
			ang := seedRot + (float64(k)*2.0-1.0)*0.55
			dir := mdrmwAdd(mdrmwScale(u, float32(math.Cos(ang))), mdrmwScale(v, float32(math.Sin(ang))))
			lift := mdrmwScale(ax, float32(float64(k)*shaftR*2.1))
			pButt := mdrmwAdd(headSurface, mdrmwAdd(lift, mdrmwScale(dir, float32(-malletLen*0.52))))
			pHead := mdrmwAdd(headSurface, mdrmwAdd(lift, mdrmwScale(dir, float32(malletLen*0.42))))
			b.addSegment(mdrmwSlotSticks, pButt, pHead, shaftR*0.85, shaftR*1.08, 10, true, true)
			// Bulbous stitched rawhide beater head.
			b.addSphere(mdrmwSlotCord, pHead, headR, headR, headR, 7, 10)
			// Small iron pommel cap.
			pPommel := mdrmwAdd(pButt, mdrmwScale(dir, float32(-shaftR*1.6)))
			b.addSegment(mdrmwSlotMetal, pButt, pPommel, shaftR*0.92, shaftR*0.25, 7, true, true)
		}
	}
}

// buildParade creates a Napoleonic brass-and-crimson military parade drum with zigzag white cords, leather sling, and crossed drumsticks on a tripod stand.
func mdrmwBuildParade(b *mdrmwBuilder, opts mdrmwOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height

	// Upright military field drum with subtle ceremonial forward cant (~7 deg).
	cant := 0.12
	axis := mdrmwNormalize(mdrmwVec(0, math.Cos(cant), math.Sin(cant)))
	u, v, ax := mdrmwBasisFromDir(axis)

	drumR := math.Min(w, d) * 0.34
	drumLen := h * 0.44
	drumCY := h - drumLen*0.58
	if drumCY < h*0.58 {
		drumCY = h * 0.58
	}
	center := mdrmwVec(0, drumCY, 0)

	// Cylindrical gleaming brass shell with rolled top/bottom bead moldings and center decorative rib.
	profile := [][2]float64{
		{-drumLen * 0.50, drumR * 0.99},
		{-drumLen * 0.48, drumR * 1.015},
		{-drumLen * 0.44, drumR},
		{-drumLen * 0.03, drumR},
		{0.0, drumR * 1.018},
		{drumLen * 0.03, drumR},
		{drumLen * 0.44, drumR},
		{drumLen * 0.48, drumR * 1.015},
		{drumLen * 0.50, drumR * 0.99},
	}
	b.addLathe(mdrmwSlotShell, center, ax, profile, 32, nil)

	// Crisp ivory calfskin batter head (top) and snare head (bottom).
	topC := mdrmwAdd(center, mdrmwScale(ax, float32(drumLen*0.50)))
	botC := mdrmwAdd(center, mdrmwScale(ax, float32(-drumLen*0.50)))
	b.addDomedHead(mdrmwSlotHead, topC, ax, drumR*0.99, drumR*0.012, 1, 4, 32)
	b.addDomedHead(mdrmwSlotHead, botC, ax, drumR*0.99, drumR*0.010, -1, 3, 32)

	// Fine brass snare wires across the bottom resonant head.
	for i := -2; i <= 2; i++ {
		off := float32(float64(i) * drumR * 0.045)
		span := float32(drumR * 0.96)
		p0 := mdrmwAdd(botC, mdrmwAdd(mdrmwScale(ax, float32(-drumR*0.016)), mdrmwAdd(mdrmwScale(u, -span), mdrmwScale(v, off))))
		p1 := mdrmwAdd(botC, mdrmwAdd(mdrmwScale(ax, float32(-drumR*0.016)), mdrmwAdd(mdrmwScale(u, span), mdrmwScale(v, off))))
		b.addSegment(mdrmwSlotMetal, p0, p1, drumR*0.006, drumR*0.006, 5, false, false)
	}

	// Crimson-and-gold painted wooden counterhoops at top and bottom.
	hoopH := drumLen * 0.125
	hoopR := drumR * 1.052
	for _, side := range []float64{-1, 1} {
		h0 := mdrmwAdd(center, mdrmwScale(ax, float32(side*(drumLen*0.50-hoopH*0.55))))
		h1 := mdrmwAdd(center, mdrmwScale(ax, float32(side*(drumLen*0.50+hoopH*0.55))))
		b.addSegment(mdrmwSlotAccent, h0, h1, hoopR, hoopR, 32, false, false)
		// Gold-brass rim edge moldings top & bottom of each counterhoop.
		b.addTorus(mdrmwSlotMetal, h0, ax, hoopR, drumR*0.018, 32, 6)
		b.addTorus(mdrmwSlotMetal, h1, ax, hoopR, drumR*0.020, 32, 6)
	}

	// Zigzag white hemp tension cords & buff-leather ear-tugs around the shell.
	const cordBays = 12
	topCordC := mdrmwAdd(center, mdrmwScale(ax, float32(drumLen*0.48)))
	botCordC := mdrmwAdd(center, mdrmwScale(ax, float32(-drumLen*0.48)))
	cordR := hoopR * 1.015
	earDrop := (rng.Float64() - 0.5) * 0.08 // slight seed-driven tension ear position
	for k := 0; k < cordBays; k++ {
		a0 := float64(k) / float64(cordBays) * 2.0 * math.Pi
		aMid := (float64(k) + 0.5) / float64(cordBays) * 2.0 * math.Pi
		a1 := float64(k+1) / float64(cordBays) * 2.0 * math.Pi

		dir0 := mdrmwAdd(mdrmwScale(u, float32(math.Cos(a0))), mdrmwScale(v, float32(math.Sin(a0))))
		dirMid := mdrmwAdd(mdrmwScale(u, float32(math.Cos(aMid))), mdrmwScale(v, float32(math.Sin(aMid))))
		dir1 := mdrmwAdd(mdrmwScale(u, float32(math.Cos(a1))), mdrmwScale(v, float32(math.Sin(a1))))

		pTop0 := mdrmwAdd(topCordC, mdrmwScale(dir0, float32(cordR)))
		pBot := mdrmwAdd(botCordC, mdrmwScale(dirMid, float32(cordR)))
		pTop1 := mdrmwAdd(topCordC, mdrmwScale(dir1, float32(cordR)))

		b.addSegment(mdrmwSlotCord, pTop0, pBot, drumR*0.014, drumR*0.014, 6, false, false)
		b.addSegment(mdrmwSlotCord, pBot, pTop1, drumR*0.014, drumR*0.014, 6, false, false)

		// Brass tension hook eyelets on counterhoops.
		b.addSphere(mdrmwSlotMetal, pTop0, drumR*0.024, drumR*0.024, drumR*0.024, 5, 6)
		b.addSphere(mdrmwSlotMetal, pBot, drumR*0.024, drumR*0.024, drumR*0.024, 5, 6)

		// Leather ear-tug collar sliding over each V-pair.
		tEar := 0.34 + earDrop + float64(k%2)*0.04
		earC := mdrmwAdd(center, mdrmwAdd(mdrmwScale(ax, float32(-drumLen*0.48+drumLen*0.96*tEar)), mdrmwScale(dirMid, float32(cordR*1.01))))
		earP0 := mdrmwAdd(earC, mdrmwScale(ax, float32(-drumLen*0.055)))
		earP1 := mdrmwAdd(earC, mdrmwScale(ax, float32(drumLen*0.055)))
		b.addSegment(mdrmwSlotAccent, earP0, earP1, drumR*0.036, drumR*0.026, 7, true, true)
	}

	// Marching leather sling strap with brass buckle draped down the right flank.
	slingTop := mdrmwAdd(topCordC, mdrmwScale(u, float32(cordR*1.04)))
	slingMid := mdrmwAdd(center, mdrmwAdd(mdrmwScale(u, float32(cordR*1.12)), mdrmwScale(v, float32(-drumR*0.18))))
	slingBot := mdrmwAdd(botCordC, mdrmwAdd(mdrmwScale(u, float32(cordR*1.05)), mdrmwScale(ax, float32(-drumLen*0.14))))
	b.addSegment(mdrmwSlotCord, slingTop, slingMid, drumR*0.045, drumR*0.045, 6, true, true)
	b.addSegment(mdrmwSlotCord, slingMid, slingBot, drumR*0.045, drumR*0.038, 6, true, true)
	// Brass carrying hook and buckle.
	b.addTorus(mdrmwSlotMetal, slingTop, v, drumR*0.055, drumR*0.014, 12, 5)
	b.addBox(mdrmwSlotMetal, float64(slingMid.X), float64(slingMid.Y), float64(slingMid.Z), drumR*0.08, drumR*0.10, drumR*0.08)

	// Ceremonial tripod parade stand grounded at y = 0.
	standTopY := float64(botC.Y) - drumR*0.08
	if standTopY < h*0.24 {
		standTopY = h * 0.24
	}
	colR := drumR * 0.068
	hubY := standTopY * 0.34

	// Central telescoping column & brass adjustment collars.
	b.addSegment(mdrmwSlotStand, mdrmwVec(0, hubY*0.65, 0), mdrmwVec(0, standTopY, 0), colR*1.15, colR*0.85, 14, true, true)
	b.addTorus(mdrmwSlotMetal, mdrmwVec(0, standTopY*0.66, 0), mdrmwVec(0, 1, 0), colR*1.28, colR*0.32, 16, 6)
	b.addTorus(mdrmwSlotMetal, mdrmwVec(0, hubY, 0), mdrmwVec(0, 1, 0), colR*1.45, colR*0.38, 16, 6)
	b.addSphere(mdrmwSlotMetal, mdrmwVec(0, hubY*0.65, 0), colR*1.25, colR*1.25, colR*1.25, 6, 8)

	// Three-arm cradle basket supporting the lower counterhoop.
	cradleHub := mdrmwVec(0, standTopY, 0)
	for k := 0; k < 3; k++ {
		ang := float64(k)*2.0*math.Pi/3.0 + math.Pi/6.0
		dir := mdrmwAdd(mdrmwScale(u, float32(math.Cos(ang))), mdrmwScale(v, float32(math.Sin(ang))))
		pArmEnd := mdrmwAdd(botC, mdrmwAdd(mdrmwScale(ax, float32(-hoopH*0.42)), mdrmwScale(dir, float32(hoopR*1.04))))
		pClawTop := mdrmwAdd(pArmEnd, mdrmwScale(ax, float32(hoopH*0.75)))
		b.addSegment(mdrmwSlotStand, cradleHub, pArmEnd, colR*0.48, colR*0.42, 8, true, true)
		b.addSegment(mdrmwSlotMetal, pArmEnd, pClawTop, colR*0.42, colR*0.32, 8, true, true)
	}

	// Three splayed tripod legs grounded at y = 0 with struts and brass feet.
	tripodFootR := math.Min(w, d) * 0.42
	for k := 0; k < 3; k++ {
		ang := float64(k)*2.0*math.Pi/3.0 - math.Pi/2.0
		fx := math.Cos(ang) * tripodFootR
		fz := math.Sin(ang) * tripodFootR
		pHub := mdrmwVec(0, hubY, 0)
		pFoot := mdrmwVec(fx, colR*0.65, fz)
		b.addSegment(mdrmwSlotStand, pHub, pFoot, colR*0.58, colR*0.46, 10, true, true)
		// Stabilizer strut from lower hub to mid-leg.
		pStrutStart := mdrmwVec(0, hubY*0.72, 0)
		pStrutEnd := mdrmwVec(fx*0.55, hubY*0.52, fz*0.55)
		b.addSegment(mdrmwSlotStand, pStrutStart, pStrutEnd, colR*0.34, colR*0.34, 8, true, true)
		// Grounded foot pad.
		b.addSegment(mdrmwSlotMetal, mdrmwVec(fx, 0, fz), mdrmwVec(fx, colR*0.95, fz), colR*0.95, colR*0.70, 10, true, true)
	}

	// Optional pair of crossed turned wooden drumsticks with acorn tips resting on the top batter head.
	if opts.Sticks {
		stickSurf := mdrmwAdd(topC, mdrmwScale(ax, float32(hoopH*0.58)))
		stickLen := drumR * 1.92
		buttR := drumR * 0.032
		neckR := drumR * 0.017
		tipR := drumR * 0.028
		rotJitter := (rng.Float64() - 0.5) * 0.30
		for k := 0; k < 2; k++ {
			ang := rotJitter + (float64(k)*2.0-1.0)*0.48
			dir := mdrmwAdd(mdrmwScale(u, float32(math.Cos(ang))), mdrmwScale(v, float32(math.Sin(ang))))
			lift := mdrmwScale(ax, float32(buttR*1.1+float64(k)*buttR*2.0))
			pButt := mdrmwAdd(stickSurf, mdrmwAdd(lift, mdrmwScale(dir, float32(-stickLen*0.48))))
			pMid := mdrmwAdd(stickSurf, mdrmwAdd(lift, mdrmwScale(dir, float32(stickLen*0.16))))
			pNeck := mdrmwAdd(stickSurf, mdrmwAdd(lift, mdrmwScale(dir, float32(stickLen*0.44))))
			pTip := mdrmwAdd(stickSurf, mdrmwAdd(lift, mdrmwScale(dir, float32(stickLen*0.50))))

			b.addSegment(mdrmwSlotSticks, pButt, pMid, buttR, buttR*0.92, 10, true, false)
			b.addSegment(mdrmwSlotSticks, pMid, pNeck, buttR*0.92, neckR, 10, false, false)
			b.addSegment(mdrmwSlotSticks, pNeck, pTip, neckR, tipR*0.45, 10, false, true)
			b.addSphere(mdrmwSlotSticks, mdrmwAdd(pNeck, mdrmwScale(dir, float32(stickLen*0.03))), tipR, tipR, tipR, 6, 8)
		}
	}
}

type mdrmwPalette struct {
	shellName  string
	shell      [3]float32
	shellR     float32
	shellM     float32
	headName   string
	head       [3]float32
	headR      float32
	standName  string
	stand      [3]float32
	standR     float32
	standM     float32
	metalName  string
	metal      [3]float32
	metalR     float32
	metalM     float32
	accentName string
	accent     [3]float32
	accentR    float32
	accentM    float32
	cordName   string
	cord       [3]float32
	cordR      float32
	sticksName string
	sticks     [3]float32
	sticksR    float32
}

func mdrmwPaletteForStyle(style string) mdrmwPalette {
	switch style {
	case "tribal":
		return mdrmwPalette{
			shellName:  "tribal_charred_timber",
			shell:      [3]float32{0.21, 0.14, 0.09},
			shellR:     0.84,
			shellM:     0.02,
			headName:   "tribal_weathered_rawhide",
			head:       [3]float32{0.66, 0.53, 0.36},
			headR:      0.78,
			standName:  "tribal_rough_log_stand",
			stand:      [3]float32{0.18, 0.12, 0.08},
			standR:     0.88,
			standM:     0.01,
			metalName:  "tribal_forged_iron_spikes",
			metal:      [3]float32{0.24, 0.23, 0.22},
			metalR:     0.50,
			metalM:     0.84,
			accentName: "tribal_bleached_bone",
			accent:     [3]float32{0.84, 0.79, 0.69},
			accentR:    0.54,
			accentM:    0.02,
			cordName:   "tribal_rawhide_thongs",
			cord:       [3]float32{0.44, 0.28, 0.16},
			cordR:      0.80,
			sticksName: "tribal_gnarled_mallet_wood",
			sticks:     [3]float32{0.32, 0.21, 0.13},
			sticksR:    0.72,
		}
	case "parade":
		return mdrmwPalette{
			shellName:  "parade_spun_brass_shell",
			shell:      [3]float32{0.84, 0.66, 0.24},
			shellR:     0.22,
			shellM:     0.92,
			headName:   "parade_calfskin_vellum",
			head:       [3]float32{0.92, 0.89, 0.82},
			headR:      0.56,
			standName:  "parade_wrought_iron_stand",
			stand:      [3]float32{0.15, 0.16, 0.18},
			standR:     0.36,
			standM:     0.78,
			metalName:  "parade_polished_gold_brass",
			metal:      [3]float32{0.91, 0.74, 0.28},
			metalR:     0.18,
			metalM:     0.95,
			accentName: "parade_crimson_counterhoop",
			accent:     [3]float32{0.58, 0.08, 0.10},
			accentR:    0.32,
			accentM:    0.04,
			cordName:   "parade_white_tension_cord",
			cord:       [3]float32{0.90, 0.88, 0.84},
			cordR:      0.76,
			sticksName: "parade_turned_rosewood_sticks",
			sticks:     [3]float32{0.42, 0.20, 0.12},
			sticksR:    0.36,
		}
	default: // odaiko
		return mdrmwPalette{
			shellName:  "odaiko_crimson_lacquer_keyaki",
			shell:      [3]float32{0.54, 0.11, 0.08},
			shellR:     0.24,
			shellM:     0.05,
			headName:   "odaiko_taut_cowhide",
			head:       [3]float32{0.87, 0.81, 0.68},
			headR:      0.62,
			standName:  "odaiko_dark_keyaki_stand",
			stand:      [3]float32{0.13, 0.08, 0.06},
			standR:     0.34,
			standM:     0.03,
			metalName:  "odaiko_brass_byo_tacks",
			metal:      [3]float32{0.83, 0.64, 0.22},
			metalR:     0.26,
			metalM:     0.90,
			accentName: "odaiko_black_iron_kan",
			accent:     [3]float32{0.14, 0.14, 0.15},
			accentR:    0.44,
			accentM:    0.82,
			cordName:   "odaiko_crimson_silk_tassel",
			cord:       [3]float32{0.68, 0.10, 0.12},
			cordR:      0.74,
			sticksName: "odaiko_hinoki_bachi",
			sticks:     [3]float32{0.84, 0.72, 0.52},
			sticksR:    0.48,
		}
	}
}

func mdrmwBuildScene(opts mdrmwOptions) (*scenemodel.Built, mdrmwReport, error) {
	b := mdrmwNewBuilder()
	rng := rand.New(rand.NewSource(opts.Seed))

	switch opts.Style {
	case "odaiko":
		mdrmwBuildOdaiko(b, opts, rng)
	case "tribal":
		mdrmwBuildTribal(b, opts, rng)
	case "parade":
		mdrmwBuildParade(b, opts, rng)
	default:
		return nil, mdrmwReport{}, fmt.Errorf("gen mesh wardrum: unsupported style %q", opts.Style)
	}

	b.groundAndCenter()

	pal := mdrmwPaletteForStyle(opts.Style)
	slotSpecs := [mdrmwSlotCount]scenemodel.Material{
		mdrmwSlotShell: {
			Name:      pal.shellName,
			BaseColor: math3d.Vec4{X: pal.shell[0], Y: pal.shell[1], Z: pal.shell[2], W: 1},
			Roughness: pal.shellR,
			Metallic:  pal.shellM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mdrmwSlotHead: {
			Name:        pal.headName,
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: pal.head[0], Y: pal.head[1], Z: pal.head[2], W: 1},
			Roughness:   pal.headR,
			Metallic:    0.01,
			AlphaMode:   render3d.AlphaOpaque,
		},
		mdrmwSlotStand: {
			Name:      pal.standName,
			BaseColor: math3d.Vec4{X: pal.stand[0], Y: pal.stand[1], Z: pal.stand[2], W: 1},
			Roughness: pal.standR,
			Metallic:  pal.standM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mdrmwSlotMetal: {
			Name:      pal.metalName,
			BaseColor: math3d.Vec4{X: pal.metal[0], Y: pal.metal[1], Z: pal.metal[2], W: 1},
			Roughness: pal.metalR,
			Metallic:  pal.metalM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mdrmwSlotAccent: {
			Name:        pal.accentName,
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: pal.accent[0], Y: pal.accent[1], Z: pal.accent[2], W: 1},
			Roughness:   pal.accentR,
			Metallic:    pal.accentM,
			AlphaMode:   render3d.AlphaOpaque,
		},
		mdrmwSlotCord: {
			Name:      pal.cordName,
			BaseColor: math3d.Vec4{X: pal.cord[0], Y: pal.cord[1], Z: pal.cord[2], W: 1},
			Roughness: pal.cordR,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		},
		mdrmwSlotSticks: {
			Name:      pal.sticksName,
			BaseColor: math3d.Vec4{X: pal.sticks[0], Y: pal.sticks[1], Z: pal.sticks[2], W: 1},
			Roughness: pal.sticksR,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, mdrmwSlotCount)
	matNames := make([]string, 0, mdrmwSlotCount)
	for s := mdrmwSlot(0); s < mdrmwSlotCount; s++ {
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
	node := scene3d.NewNode("war_drum")
	if err := root.AddChild(node); err != nil {
		return nil, mdrmwReport{}, fmt.Errorf("gen mesh wardrum: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"war_drum": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "war_drum",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax, ok := b.bounds()
	if !ok {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mdrmwReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Sticks:    opts.Sticks,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdrmwCleanVec3(bMin),
		BoundsMax: mdrmwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdrmwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mdrmwWriteGLB(outPath string, opts mdrmwOptions) (mdrmwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdrmwReport{}, errors.New("gen mesh wardrum: output path is required")
	}

	built, rep, err := mdrmwBuildScene(opts)
	if err != nil {
		return mdrmwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrmwReport{}, fmt.Errorf("gen mesh wardrum: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrmwReport{}, fmt.Errorf("gen mesh wardrum: mkdir: %w", err)
	}
	if err := mdrmwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdrmwReport{}, fmt.Errorf("gen mesh wardrum: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdrmwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdrumwar-*.tmp")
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
