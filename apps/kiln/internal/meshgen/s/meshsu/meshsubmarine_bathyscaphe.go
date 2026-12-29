package meshsu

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbthDefaultPreset = "research"
	mbthDefaultScale  = 1.0
	mbthDefaultSeed   = int64(42)
	mbthEps           = 1e-9
)

// mbthCommand builds the research-skids, trieste, rov, solo-bubble, steampunk and scifi-minisub styles of kiln gen mesh submarine, the models kiln gen mesh bathyscaphe made before it was merged into submarine.
var mbthCommand = &clikit.Command{
	Name:   "meshsubmarine",
	Define: mbthDefine,
}

type mbthOptions struct {
	Preset string
	Scale  float64
	Arms   bool
	Lights bool
	Skids  bool
	Color  string
	Seed   int64
}

type mbthReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"style"`
	Scale     float64    `json:"scale"`
	Arms      bool       `json:"arms"`
	Lights    bool       `json:"lights"`
	Skids     bool       `json:"skids"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbthResult struct {
	clikit.Result
	mbthReport
}

func mbthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		arms    bool
		lights  bool
		skids   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbthDefaultPreset, "submersible `style`: research, trieste, rov, solo, steampunk, or scifi")
	fs.Float64Var(&scale, "scale", mbthDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&arms, "arms", true, "include articulated robotic manipulator claws")
	fs.BoolVar(&lights, "lit", true, "include emissive front LED/halogen floodlight array")
	fs.BoolVar(&skids, "skids", true, "include protective bottom landing skids")
	fs.StringVar(&color, "hull-color", "", "hull color `palette`: yellow, orange, white, navy, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbthDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh submarine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh submarine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "research", "trieste", "rov", "solo", "steampunk", "scifi":
		default:
			return clikit.Usagef("-style must be research, trieste, rov, solo, steampunk, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite and in (0, 100], got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "yellow", "orange", "white", "navy", "scifi":
		default:
			return clikit.Usagef("-hull-color must be yellow, orange, white, navy, or scifi, got %q", color)
		}

		opts := mbthOptions{
			Preset: preset,
			Scale:  scale,
			Arms:   arms,
			Lights: lights,
			Skids:  skids,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mbthWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbthResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmarine"},
			mbthReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, scale=%.2f, color=%s, arms=%t, lights=%t, skids=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Color, rep.Arms, rep.Lights, rep.Skids, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mbthRNG is a deterministic splitmix64 PRNG so geometry is bit-identical for a given seed.
type mbthRNG struct {
	state uint64
}

func mbthNewRNG(seed int64) *mbthRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbthRNG{state: s}
}

func (r *mbthRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbthRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbthRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mbthPalette struct {
	name          string
	hullColor     [3]float32
	hullRoughness float32
	hullMetallic  float32
	acrylicColor  [3]float32
	acrylicAlpha  float32
	acrylicGlow   float32
	armsColor     [3]float32
	steelColor    [3]float32
	steelRough    float32
	lightColor    [3]float32
	lightGlow     float32
	propColor     [3]float32
}

func mbthResolvePalette(preset, colorOverride string) mbthPalette {
	p := mbthPalette{
		name:          "yellow",
		hullColor:     [3]float32{0.94, 0.72, 0.04},
		hullRoughness: 0.32,
		hullMetallic:  0.14,
		acrylicColor:  [3]float32{0.58, 0.86, 0.96},
		acrylicAlpha:  0.62,
		acrylicGlow:   0.14,
		armsColor:     [3]float32{0.15, 0.17, 0.21},
		steelColor:    [3]float32{0.76, 0.80, 0.84},
		steelRough:    0.28,
		lightColor:    [3]float32{1.00, 0.96, 0.82},
		lightGlow:     2.4,
		propColor:     [3]float32{0.72, 0.53, 0.22},
	}

	switch preset {
	case "research":
		p.name = "yellow"
	case "trieste":
		p.name = "white"
		p.hullColor = [3]float32{0.88, 0.90, 0.92}
		p.hullRoughness = 0.40
		p.hullMetallic = 0.24
	case "rov":
		p.name = "yellow"
		p.hullColor = [3]float32{0.96, 0.76, 0.05}
		p.hullRoughness = 0.38
		p.hullMetallic = 0.08
	case "solo":
		p.name = "orange"
		p.hullColor = [3]float32{0.92, 0.36, 0.09}
		p.hullRoughness = 0.26
		p.hullMetallic = 0.16
		p.acrylicAlpha = 0.54
	case "steampunk":
		p.name = "brass"
		p.hullColor = [3]float32{0.68, 0.45, 0.22}
		p.hullRoughness = 0.30
		p.hullMetallic = 0.86
		p.armsColor = [3]float32{0.28, 0.21, 0.14}
		p.steelColor = [3]float32{0.46, 0.36, 0.24}
		p.steelRough = 0.38
		p.acrylicColor = [3]float32{0.55, 0.84, 0.74}
		p.acrylicAlpha = 0.68
		p.acrylicGlow = 0.20
		p.lightColor = [3]float32{1.00, 0.78, 0.38}
		p.lightGlow = 2.1
		p.propColor = [3]float32{0.80, 0.58, 0.24}
	case "scifi":
		p.name = "scifi"
		p.hullColor = [3]float32{0.90, 0.93, 0.96}
		p.hullRoughness = 0.20
		p.hullMetallic = 0.32
		p.acrylicColor = [3]float32{0.14, 0.88, 0.98}
		p.acrylicAlpha = 0.60
		p.acrylicGlow = 0.55
		p.armsColor = [3]float32{0.18, 0.23, 0.30}
		p.steelColor = [3]float32{0.68, 0.75, 0.82}
		p.steelRough = 0.24
		p.lightColor = [3]float32{0.22, 0.94, 1.00}
		p.lightGlow = 2.6
		p.propColor = [3]float32{0.16, 0.68, 0.78}
	}

	if colorOverride != "" {
		p.name = colorOverride
		switch colorOverride {
		case "yellow":
			p.hullColor = [3]float32{0.95, 0.74, 0.04}
			if preset != "steampunk" {
				p.hullMetallic = 0.14
			}
		case "orange":
			p.hullColor = [3]float32{0.92, 0.35, 0.08}
			if preset != "steampunk" {
				p.hullMetallic = 0.16
			}
		case "white":
			p.hullColor = [3]float32{0.91, 0.93, 0.95}
			if preset != "steampunk" {
				p.hullMetallic = 0.20
			}
		case "navy":
			p.hullColor = [3]float32{0.12, 0.20, 0.34}
			if preset != "steampunk" {
				p.hullMetallic = 0.42
				p.hullRoughness = 0.44
			}
		case "scifi":
			p.hullColor = [3]float32{0.89, 0.93, 0.97}
			p.acrylicColor = [3]float32{0.14, 0.88, 0.98}
			p.acrylicGlow = 0.55
			p.lightColor = [3]float32{0.22, 0.94, 1.00}
			p.propColor = [3]float32{0.16, 0.68, 0.78}
		}
	}
	return p
}

// mbthBuilder accumulates triangle mesh geometry for one material slot.
type mbthBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbthBuilder) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mbthNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mbthBuilder) addTri(i0, i1, i2 uint32) {
	if i0 == i1 || i1 == i2 || i2 == i0 {
		return
	}
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mbthBuilder) addQuad(i0, i1, i2, i3 uint32) {
	b.addTri(i0, i1, i2)
	b.addTri(i0, i2, i3)
}

func mbthNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < mbthEps {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mbthCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbthSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbthAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbthMul(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mbthOrthoBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	w := mbthNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(w.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mbthNormalize(mbthCross(ref, w))
	v := mbthNormalize(mbthCross(w, u))
	return u, v, w
}

// mbthAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (b *mbthBuilder) mbthAddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	x0, x1 := float32(cx)-hx, float32(cx)+hx
	y0, y1 := float32(cy)-hy, float32(cy)+hy
	z0, z1 := float32(cz)-hz, float32(cz)+hz

	type mbthFace struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []mbthFace{
		// +Z
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
		// -Z
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}},
		// +X
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		// -X
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		// +Y
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		// -Y
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
	}
	for _, f := range faces {
		i0 := b.addVert(f.p[0], f.n, 0, 0)
		i1 := b.addVert(f.p[1], f.n, 1, 0)
		i2 := b.addVert(f.p[2], f.n, 1, 1)
		i3 := b.addVert(f.p[3], f.n, 0, 1)
		b.addQuad(i0, i1, i2, i3)
	}
}

// mbthAddOrientedBox appends a rectangular beam from point a to point b with cross-section (wx, wy).
func (b *mbthBuilder) mbthAddOrientedBox(a, bPt math3d.Vec3, wx, wy float64) {
	dir := mbthSub(bPt, a)
	l := math.Sqrt(float64(dir.X)*float64(dir.X) + float64(dir.Y)*float64(dir.Y) + float64(dir.Z)*float64(dir.Z))
	if l < mbthEps {
		return
	}
	u, v, w := mbthOrthoBasis(dir)
	hu := mbthMul(u, float32(wx*0.5))
	hv := mbthMul(v, float32(wy*0.5))

	corners := func(c math3d.Vec3) [4]math3d.Vec3 {
		return [4]math3d.Vec3{
			mbthSub(mbthSub(c, hu), hv),
			mbthSub(mbthAdd(c, hu), hv),
			mbthAdd(mbthAdd(c, hu), hv),
			mbthAdd(mbthSub(c, hu), hv),
		}
	}
	ca := corners(a)
	cb := corners(bPt)

	sideNormals := [4]math3d.Vec3{
		mbthMul(v, -1),
		u,
		v,
		mbthMul(u, -1),
	}
	for s := 0; s < 4; s++ {
		sn := (s + 1) % 4
		n := sideNormals[s]
		i0 := b.addVert(ca[s], n, 0, 0)
		i1 := b.addVert(ca[sn], n, 1, 0)
		i2 := b.addVert(cb[sn], n, 1, 1)
		i3 := b.addVert(cb[s], n, 0, 1)
		b.addQuad(i0, i1, i2, i3)
	}
	// End cap at a (-w).
	nw := mbthMul(w, -1)
	ia0 := b.addVert(ca[3], nw, 0, 0)
	ia1 := b.addVert(ca[2], nw, 1, 0)
	ia2 := b.addVert(ca[1], nw, 1, 1)
	ia3 := b.addVert(ca[0], nw, 0, 1)
	b.addQuad(ia0, ia1, ia2, ia3)
	// End cap at b (+w).
	ib0 := b.addVert(cb[0], w, 0, 0)
	ib1 := b.addVert(cb[1], w, 1, 0)
	ib2 := b.addVert(cb[2], w, 1, 1)
	ib3 := b.addVert(cb[3], w, 0, 1)
	b.addQuad(ib0, ib1, ib2, ib3)
}

// mbthAddCylinder appends a tapered cylinder or frustum from a to b.
func (b *mbthBuilder) mbthAddCylinder(a, bPt math3d.Vec3, rA, rB float64, segs int, capA, capB bool) {
	if segs < 4 {
		segs = 4
	}
	dir := mbthSub(bPt, a)
	l := math.Sqrt(float64(dir.X)*float64(dir.X) + float64(dir.Y)*float64(dir.Y) + float64(dir.Z)*float64(dir.Z))
	if l < mbthEps {
		return
	}
	u, v, w := mbthOrthoBasis(dir)
	slope := (rA - rB) / l

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mbthAdd(mbthMul(u, ca), mbthMul(v, sa))
		n := mbthNormalize(mbthAdd(radDir, mbthMul(w, float32(slope))))
		pA := mbthAdd(a, mbthMul(radDir, float32(rA)))
		pB := mbthAdd(bPt, mbthMul(radDir, float32(rB)))
		ringA[i] = b.addVert(pA, n, float32(t), 0)
		ringB[i] = b.addVert(pB, n, float32(t), 1)
	}
	for i := 0; i < segs; i++ {
		b.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}

	if capA && rA > mbthEps {
		nw := mbthMul(w, -1)
		cIdx := b.addVert(a, nw, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mbthAdd(mbthMul(u, ca), mbthMul(v, sa))
			p := mbthAdd(a, mbthMul(radDir, float32(rA)))
			capVerts[i] = b.addVert(p, nw, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if capB && rB > mbthEps {
		cIdx := b.addVert(bPt, w, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mbthAdd(mbthMul(u, ca), mbthMul(v, sa))
			p := mbthAdd(bPt, mbthMul(radDir, float32(rB)))
			capVerts[i] = b.addVert(p, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// mbthAddRing appends a hollow cylindrical shroud or bezel centered at center along axis.
func (b *mbthBuilder) mbthAddRing(center, axis math3d.Vec3, rInner, rOuter, length float64, segs int) {
	if segs < 6 || rOuter <= rInner || length <= mbthEps {
		return
	}
	u, v, w := mbthOrthoBasis(axis)
	halfL := float32(length * 0.5)
	p0 := mbthSub(center, mbthMul(w, halfL))
	p1 := mbthAdd(center, mbthMul(w, halfL))

	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rad := mbthAdd(mbthMul(u, ca), mbthMul(v, sa))
		nIn := mbthMul(rad, -1)
		out0[i] = b.addVert(mbthAdd(p0, mbthMul(rad, float32(rOuter))), rad, float32(t), 0)
		out1[i] = b.addVert(mbthAdd(p1, mbthMul(rad, float32(rOuter))), rad, float32(t), 1)
		in0[i] = b.addVert(mbthAdd(p0, mbthMul(rad, float32(rInner))), nIn, float32(t), 0)
		in1[i] = b.addVert(mbthAdd(p1, mbthMul(rad, float32(rInner))), nIn, float32(t), 1)
	}
	for i := 0; i < segs; i++ {
		b.addQuad(out0[i], out0[i+1], out1[i+1], out1[i])
		b.addQuad(in0[i+1], in0[i], in1[i], in1[i+1])
	}

	// Front and back annular rims.
	nw := mbthMul(w, -1)
	f0In := make([]uint32, segs+1)
	f0Out := make([]uint32, segs+1)
	f1In := make([]uint32, segs+1)
	f1Out := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rad := mbthAdd(mbthMul(u, ca), mbthMul(v, sa))
		f0In[i] = b.addVert(mbthAdd(p0, mbthMul(rad, float32(rInner))), nw, float32(t), 0)
		f0Out[i] = b.addVert(mbthAdd(p0, mbthMul(rad, float32(rOuter))), nw, float32(t), 1)
		f1In[i] = b.addVert(mbthAdd(p1, mbthMul(rad, float32(rInner))), w, float32(t), 0)
		f1Out[i] = b.addVert(mbthAdd(p1, mbthMul(rad, float32(rOuter))), w, float32(t), 1)
	}
	for i := 0; i < segs; i++ {
		b.addQuad(f0In[i], f0In[i+1], f0Out[i+1], f0Out[i])
		b.addQuad(f1In[i], f1Out[i], f1Out[i+1], f1In[i+1])
	}
}

// mbthAddSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *mbthBuilder) mbthAddSphere(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	b.mbthAddSphereArc(cx, cy, cz, rx, ry, rz, stacks, slices, 0, math.Pi)
}

// mbthAddSphereArc appends a latitudinal section of an ellipsoid (phi in [phiMin, phiMax] from +Z pole).
func (b *mbthBuilder) mbthAddSphereArc(cx, cy, cz, rx, ry, rz float64, stacks, slices int, phiMin, phiMax float64) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for s := 0; s <= stacks; s++ {
		v := float64(s) / float64(stacks)
		phi := phiMin + (phiMax-phiMin)*v
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for k := 0; k <= slices; k++ {
			u := float64(k) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := sp * ct
			ny := sp * st
			nz := cp
			p := math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			}
			n := math3d.Vec3{
				X: float32(nx / math.Max(rx, mbthEps)),
				Y: float32(ny / math.Max(ry, mbthEps)),
				Z: float32(nz / math.Max(rz, mbthEps)),
			}
			row[k] = b.addVert(p, n, float32(u), float32(v))
		}
		grid[s] = row
	}
	for s := 0; s < stacks; s++ {
		for k := 0; k < slices; k++ {
			a := grid[s][k]
			bIdx := grid[s][k+1]
			c := grid[s+1][k+1]
			d := grid[s+1][k]
			if s > 0 || phiMin > 1e-4 {
				b.addTri(a, d, bIdx)
			}
			if s < stacks-1 || phiMax < math.Pi-1e-4 {
				b.addTri(bIdx, d, c)
			}
		}
	}
}

// mbthLatheRing defines one cross-section ring along the Z axis for hull lofting.
type mbthLatheRing struct {
	z    float64
	rx   float64
	ry   float64
	yOff float64
}

// mbthAddLatheZ lofts a closed elliptical hull along the Z axis from stern to bow.
func (b *mbthBuilder) mbthAddLatheZ(rings []mbthLatheRing, slices int) {
	if len(rings) < 2 || slices < 6 {
		return
	}
	nRings := len(rings)
	grid := make([][]uint32, nRings)
	for r := 0; r < nRings; r++ {
		ring := rings[r]
		vCoord := float32(r) / float32(nRings-1)

		// Estimate longitudinal tangent for smooth outward normals.
		rPrev := r - 1
		if rPrev < 0 {
			rPrev = 0
		}
		rNext := r + 1
		if rNext >= nRings {
			rNext = nRings - 1
		}
		dz := rings[rNext].z - rings[rPrev].z
		drx := rings[rNext].rx - rings[rPrev].rx
		dry := rings[rNext].ry - rings[rPrev].ry

		row := make([]uint32, slices+1)
		for k := 0; k <= slices; k++ {
			uCoord := float64(k) / float64(slices)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{
				X: float32(ring.rx * ca),
				Y: float32(ring.yOff + ring.ry*sa),
				Z: float32(ring.z),
			}
			var n math3d.Vec3
			if ring.rx < 1e-5 && ring.ry < 1e-5 {
				if r == 0 {
					n = math3d.Vec3{Z: -1}
				} else {
					n = math3d.Vec3{Z: 1}
				}
			} else {
				tx := -ring.rx * sa
				ty := ring.ry * ca
				lx := drx * ca
				ly := dry * sa
				lz := dz
				// Cross product (tangent_theta x tangent_z) points outward for CCW rings.
				nx := ty*lz - 0
				ny := 0 - tx*lz
				nz := tx*ly - ty*lx
				n = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
				if float64(n.X)*ca+float64(n.Y)*sa < 0 {
					n = mbthMul(n, -1)
				}
			}
			row[k] = b.addVert(p, n, float32(uCoord), vCoord)
		}
		grid[r] = row
	}
	for r := 0; r < nRings-1; r++ {
		zeroA := rings[r].rx < 1e-5 && rings[r].ry < 1e-5
		zeroB := rings[r+1].rx < 1e-5 && rings[r+1].ry < 1e-5
		for k := 0; k < slices; k++ {
			a := grid[r][k]
			bIdx := grid[r][k+1]
			c := grid[r+1][k+1]
			d := grid[r+1][k]
			if !zeroA {
				b.addTri(a, bIdx, d)
			}
			if !zeroB {
				b.addTri(bIdx, c, d)
			}
		}
	}
}

// mbthAddPropeller adds a hub cone and pitched blades along axis.
func mbthAddPropeller(b *mbthBuilder, center, axis math3d.Vec3, radius float64, blades int, phase float64) {
	u, v, w := mbthOrthoBasis(axis)
	hubR := radius * 0.24
	hubLen := radius * 0.55
	pRear := mbthSub(center, mbthMul(w, float32(hubLen*0.55)))
	pFront := mbthAdd(center, mbthMul(w, float32(hubLen*0.45)))
	b.mbthAddCylinder(pRear, pFront, hubR*0.35, hubR, 12, true, true)

	for i := 0; i < blades; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(blades)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rad := mbthAdd(mbthMul(u, ca), mbthMul(v, sa))
		tanDir := mbthAdd(mbthMul(u, -sa), mbthMul(v, ca))
		pitchDir := mbthNormalize(mbthAdd(mbthMul(tanDir, 0.72), mbthMul(w, 0.69)))

		rootPt := mbthAdd(center, mbthMul(rad, float32(hubR*0.85)))
		tipPt := mbthAdd(center, mbthMul(rad, float32(radius)))
		// Pitch twist offset at tip for realistic marine screw silhouette.
		tipPt = mbthAdd(tipPt, mbthMul(pitchDir, float32(radius*0.10)))
		b.mbthAddOrientedBox(rootPt, tipPt, radius*0.26, radius*0.055)
	}
}

// mbthAddManipulatorArm builds a 3-segment articulated robotic claw arm with twin pincers.
func mbthAddManipulatorArm(shoulder math3d.Vec3, side, armScale float64, rng *mbthRNG, armB, steelB *mbthBuilder) {
	yaw := side * rng.rangeF(0.18, 0.34)
	pitch1 := rng.rangeF(-0.36, -0.18)
	pitch2 := rng.rangeF(0.08, 0.28)
	jawOpen := rng.rangeF(0.10, 0.17) * armScale

	l1 := 0.62 * armScale
	l2 := 0.56 * armScale
	l3 := 0.24 * armScale

	// Shoulder turret mount.
	steelB.mbthAddSphere(float64(shoulder.X), float64(shoulder.Y), float64(shoulder.Z), 0.10*armScale, 0.10*armScale, 0.10*armScale, 8, 12)

	elbow := math3d.Vec3{
		X: shoulder.X + float32(math.Sin(yaw)*l1),
		Y: shoulder.Y + float32(math.Sin(pitch1)*l1),
		Z: shoulder.Z + float32(math.Cos(yaw)*math.Cos(pitch1)*l1),
	}
	armB.mbthAddCylinder(shoulder, elbow, 0.068*armScale, 0.058*armScale, 10, true, true)
	steelB.mbthAddSphere(float64(elbow.X), float64(elbow.Y), float64(elbow.Z), 0.078*armScale, 0.078*armScale, 0.078*armScale, 8, 10)

	wrist := math3d.Vec3{
		X: elbow.X - float32(side*0.18*l2),
		Y: elbow.Y + float32(math.Sin(pitch2)*l2),
		Z: elbow.Z + float32(math.Cos(pitch2)*l2),
	}
	armB.mbthAddCylinder(elbow, wrist, 0.056*armScale, 0.046*armScale, 10, true, true)
	steelB.mbthAddSphere(float64(wrist.X), float64(wrist.Y), float64(wrist.Z), 0.060*armScale, 0.060*armScale, 0.060*armScale, 8, 10)

	palm := math3d.Vec3{
		X: wrist.X,
		Y: wrist.Y - float32(0.03*armScale),
		Z: wrist.Z + float32(l3),
	}
	armB.mbthAddCylinder(wrist, palm, 0.048*armScale, 0.044*armScale, 8, true, true)

	// Twin opposing pincer jaws.
	for _, js := range []float64{-1, 1} {
		knuckle := math3d.Vec3{
			X: palm.X + float32(js*jawOpen*0.65),
			Y: palm.Y,
			Z: palm.Z + float32(0.11*armScale),
		}
		tip := math3d.Vec3{
			X: palm.X + float32(js*jawOpen*0.24),
			Y: palm.Y,
			Z: palm.Z + float32(0.24*armScale),
		}
		steelB.mbthAddOrientedBox(palm, knuckle, 0.034*armScale, 0.030*armScale)
		steelB.mbthAddOrientedBox(knuckle, tip, 0.028*armScale, 0.024*armScale)
	}
}

// mbthAddSampleBasket adds a forward seabed specimen basket with procedural rock/nodule samples.
func mbthAddSampleBasket(cx, cy, cz, sx, sy, sz float64, rng *mbthRNG, armB, steelB *mbthBuilder) {
	bar := 0.026
	// Bottom floor plate and 4 corner posts + top rim bars.
	armB.mbthAddBox(cx, cy-sy*0.5+bar*0.5, cz, sx, bar, sz)
	hx, hz := sx*0.5, sz*0.5
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			steelB.mbthAddBox(cx+xs*(hx-bar*0.5), cy, cz+zs*(hz-bar*0.5), bar, sy, bar)
		}
		steelB.mbthAddBox(cx+xs*(hx-bar*0.5), cy+sy*0.5-bar*0.5, cz, bar, bar, sz)
	}
	for _, zs := range []float64{-1, 1} {
		steelB.mbthAddBox(cx, cy+sy*0.5-bar*0.5, cz+zs*(hz-bar*0.5), sx, bar, bar)
	}
	// Two deterministic seabed specimen cores / nodules inside the basket.
	for i := 0; i < 2; i++ {
		ox := cx + rng.rangeF(-sx*0.26, sx*0.26)
		oz := cz + rng.rangeF(-sz*0.22, sz*0.22)
		r := rng.rangeF(0.055, 0.095)
		armB.mbthAddSphere(ox, cy-sy*0.5+bar+r*0.75, oz, r*1.15, r*0.8, r, 6, 8)
	}
}

// mbthAddLandingSkids builds twin parallel stainless-steel landing skids with upturned front tips.
func mbthAddLandingSkids(halfW, zRear, zFront, yBottom, yAttach, tubeR float64, struts int, steelB *mbthBuilder) {
	if struts < 2 {
		struts = 2
	}
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		pRear := math3d.Vec3{X: float32(x), Y: float32(yBottom + tubeR), Z: float32(zRear)}
		pFront := math3d.Vec3{X: float32(x), Y: float32(yBottom + tubeR), Z: float32(zFront)}
		pTip := math3d.Vec3{X: float32(x), Y: float32(yBottom + tubeR*4.2), Z: float32(zFront + tubeR*5.0)}
		steelB.mbthAddCylinder(pRear, pFront, tubeR, tubeR, 10, true, true)
		steelB.mbthAddCylinder(pFront, pTip, tubeR, tubeR*0.78, 10, true, true)

		for s := 0; s < struts; s++ {
			t := 0.14 + 0.72*float64(s)/float64(struts-1)
			z := zRear + (zFront-zRear)*t
			bot := math3d.Vec3{X: float32(x), Y: float32(yBottom + tubeR), Z: float32(z)}
			top := math3d.Vec3{X: float32(x * 0.74), Y: float32(yAttach), Z: float32(z)}
			steelB.mbthAddCylinder(bot, top, tubeR*0.72, tubeR*0.72, 8, true, true)
		}
	}
	// Cross-braces connecting port and starboard skids.
	for _, t := range []float64{0.20, 0.80} {
		z := zRear + (zFront-zRear)*t
		y := yBottom + tubeR*1.6
		steelB.mbthAddCylinder(
			math3d.Vec3{X: float32(-halfW), Y: float32(y), Z: float32(z)},
			math3d.Vec3{X: float32(halfW), Y: float32(y), Z: float32(z)},
			tubeR*0.60, tubeR*0.60, 8, true, true,
		)
	}
}

// mbthAddFloodlightBar adds a steel crossbar with cylindrical dive lamp housings and emissive lenses.
func mbthAddFloodlightBar(y, z, halfSpan, lampR float64, count int, tilt float64, steelB, lightB *mbthBuilder) {
	if count < 1 {
		return
	}
	steelB.mbthAddCylinder(
		math3d.Vec3{X: float32(-halfSpan), Y: float32(y), Z: float32(z)},
		math3d.Vec3{X: float32(halfSpan), Y: float32(y), Z: float32(z)},
		lampR*0.30, lampR*0.30, 8, true, true,
	)
	for i := 0; i < count; i++ {
		var x float64
		if count == 1 {
			x = 0
		} else {
			x = -halfSpan*0.86 + (2*halfSpan*0.86)*float64(i)/float64(count-1)
		}
		back := math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z - lampR*0.5)}
		front := math3d.Vec3{X: float32(x), Y: float32(y + tilt*lampR*1.4), Z: float32(z + lampR*1.6)}
		lens := math3d.Vec3{X: float32(x), Y: float32(y + tilt*lampR*1.65), Z: float32(z + lampR*1.85)}
		steelB.mbthAddCylinder(back, front, lampR*0.76, lampR, 12, true, false)
		lightB.mbthAddCylinder(front, lens, lampR*0.88, lampR*0.82, 12, false, true)
	}
}

// --- Preset 1: Alvin-style Research Submersible ---
func mbthBuildResearch(opts mbthOptions, rng *mbthRNG, hull, acrylic, arms, steel, lights, prop *mbthBuilder) {
	// Main sculpted teardrop syntactic-foam fairing hull along Z.
	rings := []mbthLatheRing{
		{z: -2.45, rx: 0, ry: 0, yOff: 1.25},
		{z: -2.25, rx: 0.24, ry: 0.22, yOff: 1.25},
		{z: -1.75, rx: 0.56, ry: 0.54, yOff: 1.25},
		{z: -1.00, rx: 0.88, ry: 0.86, yOff: 1.25},
		{z: -0.15, rx: 1.04, ry: 1.02, yOff: 1.26},
		{z: 0.65, rx: 1.02, ry: 0.99, yOff: 1.25},
		{z: 1.25, rx: 0.86, ry: 0.84, yOff: 1.24},
		{z: 1.62, rx: 0.64, ry: 0.62, yOff: 1.22},
		{z: 1.72, rx: 0, ry: 0, yOff: 1.22},
	}
	hull.mbthAddLatheZ(rings, 24)

	// Side ballast tank blisters.
	for _, side := range []float64{-1, 1} {
		hull.mbthAddSphere(side*0.92, 1.08, -0.10, 0.30, 0.34, 1.15, 10, 14)
	}

	// Panoramic hemispherical front acrylic cockpit dome + bolted steel collar.
	acrylic.mbthAddSphereArc(0, 1.22, 1.44, 0.62, 0.60, 0.62, 12, 24, 0, math.Pi*0.55)
	steel.mbthAddRing(math3d.Vec3{Y: 1.22, Z: 1.50}, math3d.Vec3{Z: 1}, 0.58, 0.70, 0.14, 24)

	// Top conning tower / sail with circular hatch, lid, and transponder mast.
	hull.mbthAddBox(0, 2.38, 0.30, 0.76, 0.68, 1.06)
	steel.mbthAddCylinder(math3d.Vec3{Y: 2.70, Z: 0.35}, math3d.Vec3{Y: 2.86, Z: 0.35}, 0.36, 0.34, 18, true, true)
	steel.mbthAddRing(math3d.Vec3{Y: 2.88, Z: 0.35}, math3d.Vec3{Y: 1}, 0.24, 0.30, 0.05, 16)
	steel.mbthAddCylinder(math3d.Vec3{X: 0.18, Y: 2.72, Z: -0.08}, math3d.Vec3{X: 0.18, Y: 3.35, Z: -0.08}, 0.035, 0.025, 8, true, true)
	// Grab rails on sail.
	for _, side := range []float64{-1, 1} {
		steel.mbthAddCylinder(
			math3d.Vec3{X: float32(side * 0.42), Y: 2.48, Z: -0.15},
			math3d.Vec3{X: float32(side * 0.42), Y: 2.48, Z: 0.72},
			0.022, 0.022, 8, true, true,
		)
	}

	// Stern shrouded propeller and cross stabilizer fins.
	steel.mbthAddRing(math3d.Vec3{Y: 1.25, Z: -2.56}, math3d.Vec3{Z: 1}, 0.36, 0.43, 0.32, 20)
	mbthAddPropeller(prop, math3d.Vec3{Y: 1.25, Z: -2.56}, math3d.Vec3{Z: 1}, 0.34, 4, rng.rangeF(0, math.Pi))
	hull.mbthAddBox(0, 1.82, -2.18, 0.08, 0.72, 0.56)
	hull.mbthAddBox(0, 0.70, -2.18, 0.08, 0.56, 0.48)
	hull.mbthAddBox(0, 1.25, -2.18, 1.56, 0.08, 0.46)

	// Twin side auxiliary thruster pods.
	for _, side := range []float64{-1, 1} {
		steel.mbthAddCylinder(
			math3d.Vec3{X: float32(side * 0.96), Y: 1.32, Z: -0.95},
			math3d.Vec3{X: float32(side * 1.34), Y: 1.32, Z: -0.95},
			0.055, 0.055, 8, true, true,
		)
		steel.mbthAddRing(math3d.Vec3{X: float32(side * 1.40), Y: 1.32, Z: -0.95}, math3d.Vec3{Z: 1}, 0.16, 0.21, 0.30, 14)
		mbthAddPropeller(prop, math3d.Vec3{X: float32(side * 1.40), Y: 1.32, Z: -0.95}, math3d.Vec3{Z: 1}, 0.15, 3, rng.rangeF(0, math.Pi))
	}

	if opts.Lights {
		tilt := rng.rangeF(-0.22, -0.06)
		// Twin side floodlight bars mounted on forward outriggers.
		for _, side := range []float64{-1, 1} {
			steel.mbthAddCylinder(
				math3d.Vec3{X: float32(side * 0.62), Y: 1.78, Z: 1.10},
				math3d.Vec3{X: float32(side * 0.96), Y: 1.86, Z: 1.52},
				0.032, 0.032, 8, true, true,
			)
		}
		mbthAddFloodlightBar(1.86, 1.54, 0.96, 0.095, 4, tilt, steel, lights)
	}

	if opts.Arms {
		for _, side := range []float64{-1, 1} {
			mbthAddManipulatorArm(math3d.Vec3{X: float32(side * 0.66), Y: 0.72, Z: 1.36}, side, 1.0, rng, arms, steel)
		}
		mbthAddSampleBasket(0, 0.44, 1.76, 0.78, 0.26, 0.46, rng, arms, steel)
	}

	if opts.Skids {
		mbthAddLandingSkids(0.86, -1.65, 1.55, 0.0, 0.68, 0.070, 3, steel)
	}
}

// --- Preset 2: Historic Trieste Deep-Trench Bathyscaphe ---
func mbthBuildTrieste(opts mbthOptions, rng *mbthRNG, hull, acrylic, arms, steel, lights, prop *mbthBuilder) {
	// Long buoyant upper float hull.
	rings := []mbthLatheRing{
		{z: -3.55, rx: 0, ry: 0, yOff: 2.30},
		{z: -3.20, rx: 0.38, ry: 0.34, yOff: 2.30},
		{z: -2.40, rx: 0.86, ry: 0.76, yOff: 2.30},
		{z: -1.40, rx: 1.02, ry: 0.88, yOff: 2.30},
		{z: 1.40, rx: 1.02, ry: 0.88, yOff: 2.30},
		{z: 2.40, rx: 0.84, ry: 0.74, yOff: 2.30},
		{z: 3.25, rx: 0.34, ry: 0.30, yOff: 2.30},
		{z: 3.60, rx: 0, ry: 0, yOff: 2.30},
	}
	hull.mbthAddLatheZ(rings, 24)

	// Upper flat catwalk deck and twin shot-ballast silos.
	steel.mbthAddBox(0, 3.16, 0, 0.96, 0.08, 4.90)
	for _, zSilo := range []float64{-1.45, 1.45} {
		steel.mbthAddCylinder(math3d.Vec3{Y: 1.38, Z: float32(zSilo)}, math3d.Vec3{Y: 2.10, Z: float32(zSilo)}, 0.28, 0.42, 16, true, true)
	}

	// Central conning tower & vertical access trunk into the pressure sphere.
	hull.mbthAddBox(0, 3.62, 0.15, 0.86, 0.86, 1.15)
	steel.mbthAddCylinder(math3d.Vec3{Y: 1.55, Z: 0.15}, math3d.Vec3{Y: 3.20, Z: 0.15}, 0.36, 0.36, 16, true, true)
	steel.mbthAddCylinder(math3d.Vec3{Y: 4.05, Z: 0.15}, math3d.Vec3{Y: 4.18, Z: 0.15}, 0.34, 0.34, 16, true, true)

	// Underslung thick-walled forged-steel pressure sphere cabin.
	steel.mbthAddSphere(0, 0.92, 0.15, 0.76, 0.76, 0.76, 16, 24)
	hull.mbthAddRing(math3d.Vec3{Y: 0.92, Z: 0.15}, math3d.Vec3{Y: 1}, 0.74, 0.82, 0.18, 24)
	// Conical front acrylic observation viewport.
	acrylic.mbthAddSphereArc(0, 0.92, 0.76, 0.30, 0.30, 0.24, 10, 18, 0, math.Pi*0.52)
	steel.mbthAddRing(math3d.Vec3{Y: 0.92, Z: 0.82}, math3d.Vec3{Z: 1}, 0.27, 0.36, 0.12, 18)

	// Twin electric thruster pods on midships outriggers.
	for _, side := range []float64{-1, 1} {
		steel.mbthAddBox(side*1.28, 2.30, -0.35, 0.70, 0.12, 0.42)
		steel.mbthAddCylinder(
			math3d.Vec3{X: float32(side * 1.62), Y: 2.30, Z: -0.95},
			math3d.Vec3{X: float32(side * 1.62), Y: 2.30, Z: 0.25},
			0.22, 0.22, 14, true, true,
		)
		steel.mbthAddRing(math3d.Vec3{X: float32(side * 1.62), Y: 2.30, Z: -1.08}, math3d.Vec3{Z: 1}, 0.20, 0.25, 0.24, 16)
		mbthAddPropeller(prop, math3d.Vec3{X: float32(side * 1.62), Y: 2.30, Z: -1.08}, math3d.Vec3{Z: 1}, 0.19, 4, rng.rangeF(0, math.Pi))
	}

	// Stern rudder & horizontal stabilizer.
	hull.mbthAddBox(0, 2.30, -3.25, 0.08, 1.15, 0.65)
	hull.mbthAddBox(0, 2.30, -3.10, 1.85, 0.08, 0.52)

	if opts.Lights {
		mbthAddFloodlightBar(1.42, 1.48, 0.72, 0.09, 3, -0.25, steel, lights)
	}
	if opts.Arms {
		mbthAddManipulatorArm(math3d.Vec3{X: 0.58, Y: 0.72, Z: 0.72}, 1, 0.92, rng, arms, steel)
		mbthAddManipulatorArm(math3d.Vec3{X: -0.58, Y: 0.72, Z: 0.72}, -1, 0.92, rng, arms, steel)
	}
	if opts.Skids {
		mbthAddLandingSkids(0.96, -1.95, 1.95, 0.0, 1.56, 0.075, 3, steel)
	}
}

// --- Preset 3: Deep-Sea Tethered ROV ---
func mbthBuildROV(opts mbthOptions, rng *mbthRNG, hull, acrylic, arms, steel, lights, prop *mbthBuilder) {
	// Upper syntactic-foam buoyancy block (chamfered stepped stack).
	hull.mbthAddBox(0, 1.38, 0, 1.64, 0.58, 2.15)
	hull.mbthAddBox(0, 1.72, 0, 1.44, 0.14, 1.92)
	// Top lifting bail and umbilical tether strain-relief bell.
	steel.mbthAddRing(math3d.Vec3{Y: 1.86, Z: -0.35}, math3d.Vec3{Y: 1}, 0.08, 0.14, 0.22, 12)
	arms.mbthAddCylinder(math3d.Vec3{Y: 1.96, Z: -0.35}, math3d.Vec3{Y: 2.34, Z: -0.45}, 0.055, 0.032, 10, true, true)

	// Open dark anodized aluminum crash cage frame below foam block.
	fx, fz := 0.80, 1.04
	yBot, yTop := 0.28, 1.10
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			arms.mbthAddBox(xs*fx, (yBot+yTop)*0.5, zs*fz, 0.075, yTop-yBot, 0.075)
		}
		arms.mbthAddBox(xs*fx, yBot, 0, 0.075, 0.075, 2*fz)
		arms.mbthAddBox(xs*fx, yTop, 0, 0.075, 0.075, 2*fz)
	}
	for _, zs := range []float64{-1, 1} {
		arms.mbthAddBox(0, yBot, zs*fz, 2*fx, 0.075, 0.075)
		arms.mbthAddBox(0, yTop, zs*fz, 2*fx, 0.075, 0.075)
	}

	// Twin horizontal titanium electronics pressure canisters inside frame.
	for _, side := range []float64{-1, 1} {
		steel.mbthAddCylinder(
			math3d.Vec3{X: float32(side * 0.34), Y: 0.68, Z: -0.82},
			math3d.Vec3{X: float32(side * 0.34), Y: 0.68, Z: 0.65},
			0.20, 0.20, 16, true, true,
		)
	}

	// Forward hemispherical camera dome + sonar head.
	steel.mbthAddCylinder(math3d.Vec3{Y: 0.86, Z: 0.68}, math3d.Vec3{Y: 0.86, Z: 1.02}, 0.24, 0.24, 16, true, true)
	acrylic.mbthAddSphereArc(0, 0.86, 1.02, 0.22, 0.22, 0.22, 10, 18, 0, math.Pi*0.52)

	// Quad vectored corner thrusters (45-degree angled shrouds) + twin vertical heave thrusters.
	corners := [][3]float64{
		{-0.88, 0.92, 0.72},
		{0.88, 0.92, 0.72},
		{-0.88, 0.92, -0.72},
		{0.88, 0.92, -0.72},
	}
	for i, c := range corners {
		ax := math3d.Vec3{X: float32(0.55), Z: float32(0.83)}
		if i == 1 || i == 2 {
			ax.X = -0.55
		}
		pos := math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}
		steel.mbthAddRing(pos, ax, 0.16, 0.21, 0.28, 14)
		mbthAddPropeller(prop, pos, ax, 0.15, 3, rng.rangeF(0, math.Pi))
	}
	for _, side := range []float64{-1, 1} {
		vPos := math3d.Vec3{X: float32(side * 0.48), Y: 1.78, Z: 0.35}
		steel.mbthAddRing(vPos, math3d.Vec3{Y: 1}, 0.15, 0.20, 0.16, 14)
		mbthAddPropeller(prop, vPos, math3d.Vec3{Y: 1}, 0.14, 3, rng.rangeF(0, math.Pi))
	}

	if opts.Lights {
		mbthAddFloodlightBar(1.16, 1.12, 0.74, 0.085, 4, -0.15, steel, lights)
	}
	if opts.Arms {
		for _, side := range []float64{-1, 1} {
			mbthAddManipulatorArm(math3d.Vec3{X: float32(side * 0.56), Y: 0.46, Z: 1.02}, side, 0.86, rng, arms, steel)
		}
		mbthAddSampleBasket(0, 0.28, 1.38, 0.72, 0.22, 0.40, rng, arms, steel)
	}
	if opts.Skids {
		mbthAddLandingSkids(0.84, -1.12, 1.15, 0.0, 0.32, 0.055, 3, steel)
	}
}

// --- Preset 4: Compact Solo Transparent-Bubble Explorer Mini-Sub ---
func mbthBuildSolo(opts mbthOptions, rng *mbthRNG, hull, acrylic, arms, steel, lights, prop *mbthBuilder) {
	// Full-view transparent spherical acrylic pressure bubble.
	acrylic.mbthAddSphere(0, 1.24, 0.22, 0.92, 0.92, 0.92, 18, 28)
	// Interior pilot seat and control joystick column visible inside bubble.
	arms.mbthAddBox(0, 0.86, 0.06, 0.46, 0.14, 0.48)
	arms.mbthAddBox(0, 1.22, -0.14, 0.44, 0.62, 0.12)
	steel.mbthAddCylinder(math3d.Vec3{Y: 0.76, Z: 0.44}, math3d.Vec3{Y: 1.06, Z: 0.40}, 0.04, 0.03, 8, true, true)

	// Top entry hatch collar.
	steel.mbthAddRing(math3d.Vec3{Y: 2.12, Z: 0.22}, math3d.Vec3{Y: 1}, 0.34, 0.44, 0.12, 20)
	hull.mbthAddCylinder(math3d.Vec3{Y: 2.16, Z: 0.22}, math3d.Vec3{Y: 2.26, Z: 0.22}, 0.38, 0.32, 18, true, true)

	// Aft equipment saddle fairing & twin high-pressure trim tanks.
	hull.mbthAddSphere(0, 1.20, -0.72, 0.78, 0.66, 0.74, 12, 20)
	for _, side := range []float64{-1, 1} {
		steel.mbthAddCylinder(
			math3d.Vec3{X: float32(side * 0.56), Y: 1.56, Z: -1.16},
			math3d.Vec3{X: float32(side * 0.56), Y: 1.56, Z: -0.26},
			0.15, 0.15, 14, true, true,
		)
	}

	// Side thruster wings & shrouded thrusters.
	for _, side := range []float64{-1, 1} {
		hull.mbthAddBox(side*1.04, 1.18, -0.62, 0.62, 0.10, 0.44)
		steel.mbthAddRing(math3d.Vec3{X: float32(side * 1.38), Y: 1.18, Z: -0.62}, math3d.Vec3{Z: 1}, 0.18, 0.23, 0.32, 16)
		mbthAddPropeller(prop, math3d.Vec3{X: float32(side * 1.38), Y: 1.18, Z: -0.62}, math3d.Vec3{Z: 1}, 0.17, 4, rng.rangeF(0, math.Pi))
	}

	// Dorsal tail fin.
	hull.mbthAddBox(0, 1.72, -1.24, 0.08, 0.64, 0.46)

	if opts.Lights {
		mbthAddFloodlightBar(0.56, 1.06, 0.68, 0.08, 2, -0.10, steel, lights)
	}
	if opts.Arms {
		for _, side := range []float64{-1, 1} {
			mbthAddManipulatorArm(math3d.Vec3{X: float32(side * 0.62), Y: 0.56, Z: 0.72}, side, 0.76, rng, arms, steel)
		}
	}
	if opts.Skids {
		// Dual pontoon landing skids with ballast pods.
		mbthAddLandingSkids(0.92, -1.22, 1.12, 0.0, 0.78, 0.068, 3, steel)
		for _, side := range []float64{-1, 1} {
			hull.mbthAddCylinder(
				math3d.Vec3{X: float32(side * 0.92), Y: 0.30, Z: -0.95},
				math3d.Vec3{X: float32(side * 0.92), Y: 0.30, Z: 0.85},
				0.15, 0.15, 14, true, true,
			)
		}
	}
}

// --- Preset 5: Steampunk Riveted Brass Victorian Abyssal Pod ---
func mbthBuildSteampunk(opts mbthOptions, rng *mbthRNG, hull, acrylic, arms, steel, lights, prop *mbthBuilder) {
	// Bulbous Victorian pressure hull.
	rings := []mbthLatheRing{
		{z: -2.15, rx: 0, ry: 0, yOff: 1.32},
		{z: -1.92, rx: 0.28, ry: 0.28, yOff: 1.32},
		{z: -1.35, rx: 0.72, ry: 0.76, yOff: 1.32},
		{z: -0.55, rx: 1.02, ry: 1.06, yOff: 1.32},
		{z: 0.35, rx: 1.05, ry: 1.08, yOff: 1.32},
		{z: 1.15, rx: 0.86, ry: 0.88, yOff: 1.32},
		{z: 1.62, rx: 0.54, ry: 0.54, yOff: 1.32},
		{z: 1.78, rx: 0, ry: 0, yOff: 1.32},
	}
	hull.mbthAddLatheZ(rings, 24)

	// Raised bolted iron/bronze reinforcement ribs around hull.
	for _, zRib := range []float64{-1.05, -0.25, 0.55} {
		steel.mbthAddRing(math3d.Vec3{Y: 1.32, Z: float32(zRib)}, math3d.Vec3{Z: 1}, 0.96, 1.11, 0.10, 24)
	}

	// Front bolted circular porthole dome + port & starboard circular portholes.
	acrylic.mbthAddSphereArc(0, 1.32, 1.56, 0.46, 0.46, 0.32, 10, 20, 0, math.Pi*0.52)
	steel.mbthAddRing(math3d.Vec3{Y: 1.32, Z: 1.60}, math3d.Vec3{Z: 1}, 0.42, 0.56, 0.12, 20)
	for _, side := range []float64{-1, 1} {
		steel.mbthAddRing(math3d.Vec3{X: float32(side * 1.02), Y: 1.36, Z: 0.15}, math3d.Vec3{X: float32(side)}, 0.22, 0.31, 0.10, 16)
		acrylic.mbthAddSphere(side*1.04, 1.36, 0.15, 0.08, 0.22, 0.22, 8, 14)
	}

	// Domed brass conning cupola with spoked hatch wheel and twin ballast pipes.
	hull.mbthAddCylinder(math3d.Vec3{Y: 2.24, Z: 0.10}, math3d.Vec3{Y: 2.74, Z: 0.10}, 0.44, 0.40, 18, true, true)
	hull.mbthAddSphere(0, 2.74, 0.10, 0.40, 0.24, 0.40, 10, 18)
	steel.mbthAddRing(math3d.Vec3{Y: 3.04, Z: 0.10}, math3d.Vec3{Y: 1}, 0.18, 0.23, 0.04, 14)
	steel.mbthAddBox(0, 3.04, 0.10, 0.40, 0.035, 0.035)
	steel.mbthAddBox(0, 3.04, 0.10, 0.035, 0.035, 0.40)

	for _, side := range []float64{-1, 1} {
		steel.mbthAddCylinder(
			math3d.Vec3{X: float32(side * 0.56), Y: 2.08, Z: -0.45},
			math3d.Vec3{X: float32(side * 0.56), Y: 2.58, Z: -0.78},
			0.075, 0.065, 10, true, true,
		)
	}

	// Ornate stern brass propeller, guard ring, and spoked rudder.
	steel.mbthAddRing(math3d.Vec3{Y: 1.32, Z: -2.28}, math3d.Vec3{Z: 1}, 0.38, 0.44, 0.14, 18)
	mbthAddPropeller(prop, math3d.Vec3{Y: 1.32, Z: -2.28}, math3d.Vec3{Z: 1}, 0.35, 4, rng.rangeF(0, math.Pi))
	steel.mbthAddBox(0, 1.32, -2.68, 0.07, 0.96, 0.46)
	hull.mbthAddBox(0, 1.32, -2.68, 0.04, 0.80, 0.34)

	if opts.Lights {
		mbthAddFloodlightBar(1.94, 1.46, 0.62, 0.10, 2, -0.18, steel, lights)
	}
	if opts.Arms {
		for _, side := range []float64{-1, 1} {
			mbthAddManipulatorArm(math3d.Vec3{X: float32(side * 0.72), Y: 0.78, Z: 1.18}, side, 0.95, rng, arms, steel)
		}
	}
	if opts.Skids {
		mbthAddLandingSkids(0.88, -1.35, 1.25, 0.0, 0.66, 0.078, 3, steel)
	}
}

// --- Preset 6: Sci-Fi Ocean-Colony Seamoth Mini-Sub ---
func mbthBuildSciFi(opts mbthOptions, rng *mbthRNG, hull, acrylic, arms, steel, lights, prop *mbthBuilder) {
	// Sleek hydrodynamic teardrop composite hull.
	rings := []mbthLatheRing{
		{z: -2.10, rx: 0, ry: 0, yOff: 1.12},
		{z: -1.85, rx: 0.30, ry: 0.22, yOff: 1.12},
		{z: -1.20, rx: 0.74, ry: 0.56, yOff: 1.10},
		{z: -0.35, rx: 1.02, ry: 0.78, yOff: 1.06},
		{z: 0.55, rx: 1.00, ry: 0.74, yOff: 1.02},
		{z: 1.25, rx: 0.74, ry: 0.52, yOff: 0.94},
		{z: 1.72, rx: 0.36, ry: 0.24, yOff: 0.88},
		{z: 1.92, rx: 0, ry: 0, yOff: 0.86},
	}
	hull.mbthAddLatheZ(rings, 28)

	// Swept panoramic glowing HUD cockpit canopy blended into dorsal line.
	acrylic.mbthAddSphereArc(0, 1.14, 0.68, 0.78, 0.66, 0.96, 14, 28, 0, math.Pi*0.60)
	steel.mbthAddRing(math3d.Vec3{Y: 1.12, Z: 0.64}, math3d.Vec3{Y: 0.28, Z: 0.96}, 0.74, 0.82, 0.10, 24)

	// Swept side hydrofoil winglets & rear stabilizer fins.
	for _, side := range []float64{-1, 1} {
		hull.mbthAddOrientedBox(
			math3d.Vec3{X: float32(side * 0.84), Y: 1.02, Z: -0.15},
			math3d.Vec3{X: float32(side * 1.68), Y: 0.94, Z: -0.92},
			0.54, 0.08,
		)
		// Dual rear streamlined hydro-jet thruster nacelles.
		nacPos := math3d.Vec3{X: float32(side * 0.74), Y: 1.14, Z: -1.58}
		steel.mbthAddRing(nacPos, math3d.Vec3{Z: 1}, 0.22, 0.29, 0.76, 18)
		mbthAddPropeller(prop, nacPos, math3d.Vec3{Z: 1}, 0.20, 5, rng.rangeF(0, math.Pi))
		if opts.Lights {
			lights.mbthAddRing(math3d.Vec3{X: float32(side * 0.74), Y: 1.14, Z: -1.96}, math3d.Vec3{Z: 1}, 0.19, 0.25, 0.06, 18)
		}
	}
	// Dorsal swept shark-fin stabilizer.
	hull.mbthAddOrientedBox(
		math3d.Vec3{Y: 1.56, Z: -0.55},
		math3d.Vec3{Y: 2.18, Z: -1.55},
		0.08, 0.56,
	)

	if opts.Lights {
		// Sleek twin cyan LED headlamp pods + side accent strips.
		for _, side := range []float64{-1, 1} {
			steel.mbthAddBox(side*0.64, 0.86, 1.46, 0.24, 0.10, 0.26)
			lights.mbthAddBox(side*0.64, 0.86, 1.60, 0.20, 0.07, 0.04)
		}
	}
	if opts.Arms {
		for _, side := range []float64{-1, 1} {
			mbthAddManipulatorArm(math3d.Vec3{X: float32(side * 0.62), Y: 0.56, Z: 1.08}, side, 0.84, rng, arms, steel)
		}
	}
	if opts.Skids {
		mbthAddLandingSkids(0.78, -1.25, 1.25, 0.0, 0.56, 0.052, 2, steel)
	}
}

func mbthBuildScene(opts mbthOptions) (*scenemodel.Built, mbthReport, error) {
	rng := mbthNewRNG(opts.Seed)
	pal := mbthResolvePalette(opts.Preset, opts.Color)

	hull := &mbthBuilder{}
	acrylic := &mbthBuilder{}
	arms := &mbthBuilder{}
	steel := &mbthBuilder{}
	lights := &mbthBuilder{}
	prop := &mbthBuilder{}

	switch opts.Preset {
	case "research":
		mbthBuildResearch(opts, rng, hull, acrylic, arms, steel, lights, prop)
	case "trieste":
		mbthBuildTrieste(opts, rng, hull, acrylic, arms, steel, lights, prop)
	case "rov":
		mbthBuildROV(opts, rng, hull, acrylic, arms, steel, lights, prop)
	case "solo":
		mbthBuildSolo(opts, rng, hull, acrylic, arms, steel, lights, prop)
	case "steampunk":
		mbthBuildSteampunk(opts, rng, hull, acrylic, arms, steel, lights, prop)
	case "scifi":
		mbthBuildSciFi(opts, rng, hull, acrylic, arms, steel, lights, prop)
	default:
		return nil, mbthReport{}, fmt.Errorf("gen mesh submarine: unknown style %q", opts.Preset)
	}

	builders := []*mbthBuilder{hull, acrylic, arms, steel, lights, prop}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, b := range builders {
		for _, p := range b.pos {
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
	if math.IsInf(minX, 0) {
		return nil, mbthReport{}, fmt.Errorf("gen mesh submarine: style %q produced no geometry", opts.Preset)
	}

	// Center X/Z, ground cleanly on Y=0, and apply uniform scale.
	cx := float32((minX + maxX) * 0.5)
	gy := float32(minY)
	cz := float32((minZ + maxZ) * 0.5)
	sc := float32(opts.Scale)
	for _, b := range builders {
		for i := range b.pos {
			b.pos[i].X = (b.pos[i].X - cx) * sc
			b.pos[i].Y = (b.pos[i].Y - gy) * sc
			b.pos[i].Z = (b.pos[i].Z - cz) * sc
		}
	}

	type mbthSlot struct {
		name    string
		builder *mbthBuilder
		mat     scenemodel.Material
	}
	slots := []mbthSlot{
		{
			name:    "bathy_hull",
			builder: hull,
			mat: scenemodel.Material{
				Name:      "bathy_hull",
				BaseColor: math3d.Vec4{X: pal.hullColor[0], Y: pal.hullColor[1], Z: pal.hullColor[2], W: 1.0},
				Roughness: pal.hullRoughness,
				Metallic:  pal.hullMetallic,
			},
		},
		{
			name:    "bathy_acrylic",
			builder: acrylic,
			mat: scenemodel.Material{
				Name:      "bathy_acrylic",
				BaseColor: math3d.Vec4{X: pal.acrylicColor[0], Y: pal.acrylicColor[1], Z: pal.acrylicColor[2], W: pal.acrylicAlpha},
				Roughness: 0.06,
				Metallic:  0.08,
				Emissive:  math3d.Vec3{X: pal.acrylicColor[0] * pal.acrylicGlow, Y: pal.acrylicColor[1] * pal.acrylicGlow, Z: pal.acrylicColor[2] * pal.acrylicGlow},
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			name:    "bathy_arms",
			builder: arms,
			mat: scenemodel.Material{
				Name:      "bathy_arms",
				BaseColor: math3d.Vec4{X: pal.armsColor[0], Y: pal.armsColor[1], Z: pal.armsColor[2], W: 1.0},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			name:    "bathy_steel",
			builder: steel,
			mat: scenemodel.Material{
				Name:      "bathy_steel",
				BaseColor: math3d.Vec4{X: pal.steelColor[0], Y: pal.steelColor[1], Z: pal.steelColor[2], W: 1.0},
				Roughness: pal.steelRough,
				Metallic:  0.88,
			},
		},
		{
			name:    "bathy_lights",
			builder: lights,
			mat: scenemodel.Material{
				Name:      "bathy_lights",
				BaseColor: math3d.Vec4{X: pal.lightColor[0], Y: pal.lightColor[1], Z: pal.lightColor[2], W: 1.0},
				Roughness: 0.12,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: pal.lightColor[0] * pal.lightGlow, Y: pal.lightColor[1] * pal.lightGlow, Z: pal.lightColor[2] * pal.lightGlow},
			},
		},
		{
			name:    "bathy_propeller",
			builder: prop,
			mat: scenemodel.Material{
				Name:      "bathy_propeller",
				BaseColor: math3d.Vec4{X: pal.propColor[0], Y: pal.propColor[1], Z: pal.propColor[2], W: 1.0},
				Roughness: 0.28,
				Metallic:  0.85,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	outMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < outMin[0] {
				outMin[0] = x
			}
			if y < outMin[1] {
				outMin[1] = y
			}
			if z < outMin[2] {
				outMin[2] = z
			}
			if x > outMax[0] {
				outMax[0] = x
			}
			if y > outMax[1] {
				outMax[1] = y
			}
			if z > outMax[2] {
				outMax[2] = z
			}
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "bathyscaphe_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbthReport{}, fmt.Errorf("gen mesh submarine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mbthReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Arms:      opts.Arms,
		Lights:    opts.Lights,
		Skids:     opts.Skids,
		Color:     pal.name,
		Seed:      opts.Seed,
		Submeshes: len(parts),
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mbthCleanVec3(outMin),
		BoundsMax: mbthCleanVec3(outMax),
	}
	return built, rep, nil
}

func mbthCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mbthWriteGLB(outPath string, opts mbthOptions) (mbthReport, error) {
	built, rep, err := mbthBuildScene(opts)
	if err != nil {
		return mbthReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbthReport{}, fmt.Errorf("gen mesh submarine: export glb: %w", err)
	}
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mbthReport{}, fmt.Errorf("gen mesh submarine: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshsubmarine-*.tmp")
	if err != nil {
		return mbthReport{}, fmt.Errorf("gen mesh submarine: create temp: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		return mbthReport{}, fmt.Errorf("gen mesh submarine: write temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return mbthReport{}, fmt.Errorf("gen mesh submarine: close temp: %w", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return mbthReport{}, fmt.Errorf("gen mesh submarine: rename: %w", err)
	}
	cleanup = false
	rep.Output = outPath
	return rep, nil
}
