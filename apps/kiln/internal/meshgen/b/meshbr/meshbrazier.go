package meshbr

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbrzDefaultPreset     = "tripod"
	mbrzDefaultScale      = 1.0
	mbrzDefaultFlameColor = "fire"
	mbrzDefaultSeed       = int64(1)
	mbrzMinScale          = 0.05
	mbrzMaxScale          = 100.0
)

var MeshbrazierCommand = &clikit.Command{
	Name:    "meshbrazier",
	Summary: "Generate procedural dungeon and temple fire brazier prop GLBs (tripod, temple, hanging, gothic, roman, wall)",
	Define:  mbrzDefine,
}

type mbrzOptions struct {
	Preset     string
	Scale      float64
	Lit        bool
	FlameColor string
	Finish     string
	Seed       int64
}

type mbrzReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Scale       float64    `json:"scale"`
	Lit         bool       `json:"lit"`
	FlameColor  string     `json:"flameColor"`
	Finish      string     `json:"finish"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbrzResult struct {
	clikit.Result
	mbrzReport
}

func mbrzDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		lit        bool
		flameColor string
		finish     string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbrzDefaultPreset, "brazier `style`: tripod, temple, hanging, gothic, roman, or wall")
	fs.Float64Var(&scale, "scale", mbrzDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&lit, "lit", true, "include glowing ember bed and stylized flame mesh")
	fs.StringVar(&flameColor, "flame-color", mbrzDefaultFlameColor, "flame and ember `color`: fire, arcane, fel, or frost")
	fs.StringVar(&finish, "finish", "", "material `finish`: iron, bronze, stone, gilded, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbrzDefaultSeed, "deterministic PRNG `seed` for coal and flame variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh brazier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh brazier needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tripod", "temple", "hanging", "gothic", "roman", "wall":
		default:
			return clikit.Usagef("-style must be tripod, temple, hanging, gothic, roman, or wall, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mbrzMinScale || scale > mbrzMaxScale {
			return clikit.Usagef("-scale must be finite and in [%v, %v], got %v", mbrzMinScale, mbrzMaxScale, scale)
		}

		flameColor = strings.ToLower(strings.TrimSpace(flameColor))
		switch flameColor {
		case "fire", "arcane", "fel", "frost":
		default:
			return clikit.Usagef("-flame-color must be fire, arcane, fel, or frost, got %q", flameColor)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mbrzDefaultFinishForPreset(preset)
		}
		switch finish {
		case "iron", "bronze", "stone", "gilded", "rusted":
		default:
			return clikit.Usagef("-finish must be iron, bronze, stone, gilded, or rusted, got %q", finish)
		}

		opts := mbrzOptions{
			Preset:     preset,
			Scale:      scale,
			Lit:        lit,
			FlameColor: flameColor,
			Finish:     finish,
			Seed:       seed,
		}

		rep, err := mbrzWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrzResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbrazier"},
			mbrzReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, lit=%t, flame=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Lit, rep.FlameColor, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbrzDefaultFinishForPreset(preset string) string {
	switch preset {
	case "temple":
		return "stone"
	case "roman":
		return "bronze"
	default:
		return "iron"
	}
}

type mbrzMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

type mbrzPalette struct {
	body  mbrzMatSpec
	trim  mbrzMatSpec
	coal  mbrzMatSpec
	ember mbrzMatSpec
	flame mbrzMatSpec
}

func mbrzBuildPalette(preset, finish, flameColor string) mbrzPalette {
	var body, trim mbrzMatSpec

	switch finish {
	case "iron":
		body = mbrzMatSpec{
			name:      "forged_iron",
			color:     math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
			roughness: 0.48,
			metallic:  0.88,
		}
		trim = mbrzMatSpec{
			name:      "iron_hardware",
			color:     math3d.Vec4{X: 0.27, Y: 0.28, Z: 0.30, W: 1},
			roughness: 0.38,
			metallic:  0.92,
		}
	case "bronze":
		body = mbrzMatSpec{
			name:      "aged_bronze",
			color:     math3d.Vec4{X: 0.44, Y: 0.31, Z: 0.18, W: 1},
			roughness: 0.36,
			metallic:  0.86,
		}
		trim = mbrzMatSpec{
			name:      "patina_bronze",
			color:     math3d.Vec4{X: 0.32, Y: 0.37, Z: 0.28, W: 1},
			roughness: 0.52,
			metallic:  0.65,
		}
	case "stone":
		body = mbrzMatSpec{
			name:      "carved_stone",
			color:     math3d.Vec4{X: 0.62, Y: 0.58, Z: 0.51, W: 1},
			roughness: 0.86,
			metallic:  0.02,
		}
		trim = mbrzMatSpec{
			name:      "temple_bronze",
			color:     math3d.Vec4{X: 0.42, Y: 0.30, Z: 0.17, W: 1},
			roughness: 0.38,
			metallic:  0.84,
		}
	case "gilded":
		body = mbrzMatSpec{
			name:      "gilded_bronze",
			color:     math3d.Vec4{X: 0.78, Y: 0.61, Z: 0.24, W: 1},
			roughness: 0.26,
			metallic:  0.94,
		}
		trim = mbrzMatSpec{
			name:      "burnished_gold",
			color:     math3d.Vec4{X: 0.90, Y: 0.74, Z: 0.32, W: 1},
			roughness: 0.20,
			metallic:  0.96,
		}
	case "rusted":
		body = mbrzMatSpec{
			name:      "rusted_iron",
			color:     math3d.Vec4{X: 0.34, Y: 0.19, Z: 0.12, W: 1},
			roughness: 0.78,
			metallic:  0.46,
		}
		trim = mbrzMatSpec{
			name:      "oxidized_hardware",
			color:     math3d.Vec4{X: 0.24, Y: 0.17, Z: 0.14, W: 1},
			roughness: 0.70,
			metallic:  0.60,
		}
	}

	// For hanging preset, make the chain/hardware slot explicitly named iron_chain unless stone.
	if preset == "hanging" && finish == "iron" {
		trim.name = "iron_chain"
	}

	coal := mbrzMatSpec{
		name:      "charred_coal",
		color:     math3d.Vec4{X: 0.10, Y: 0.09, Z: 0.09, W: 1},
		roughness: 0.94,
		metallic:  0.02,
	}

	var emberCol, flameCol math3d.Vec4
	switch flameColor {
	case "arcane":
		emberCol = math3d.Vec4{X: 0.58, Y: 0.18, Z: 0.96, W: 1}
		flameCol = math3d.Vec4{X: 0.80, Y: 0.42, Z: 1.00, W: 1}
	case "fel":
		emberCol = math3d.Vec4{X: 0.24, Y: 0.86, Z: 0.14, W: 1}
		flameCol = math3d.Vec4{X: 0.56, Y: 1.00, Z: 0.26, W: 1}
	case "frost":
		emberCol = math3d.Vec4{X: 0.14, Y: 0.62, Z: 0.98, W: 1}
		flameCol = math3d.Vec4{X: 0.52, Y: 0.88, Z: 1.00, W: 1}
	default: // fire
		emberCol = math3d.Vec4{X: 0.96, Y: 0.28, Z: 0.05, W: 1}
		flameCol = math3d.Vec4{X: 1.00, Y: 0.66, Z: 0.14, W: 1}
	}

	ember := mbrzMatSpec{
		name:      "ember_bed",
		color:     emberCol,
		roughness: 0.40,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: emberCol.X * 2.2, Y: emberCol.Y * 2.2, Z: emberCol.Z * 2.2},
	}
	flame := mbrzMatSpec{
		name:      "flame",
		color:     flameCol,
		roughness: 0.22,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: flameCol.X * 3.0, Y: flameCol.Y * 3.0, Z: flameCol.Z * 3.0},
	}

	return mbrzPalette{
		body:  body,
		trim:  trim,
		coal:  coal,
		ember: ember,
		flame: flame,
	}
}

type mbrzMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbrzMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mbrzMeshBuilder) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mbrzNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
	return id
}

func (b *mbrzMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mbrzMeshBuilder) addFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	e1 := mbrzSub(p1, p0)
	e2 := mbrzSub(p2, p0)
	n := mbrzNormalize(mbrzCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 1, 1)
	v3 := b.addVertex(p3, n, 0, 1)
	b.addTri(v0, v1, v2)
	b.addTri(v0, v2, v3)
}

func (b *mbrzMeshBuilder) addFlatTri(p0, p1, p2 math3d.Vec3) {
	e1 := mbrzSub(p1, p0)
	e2 := mbrzSub(p2, p0)
	n := mbrzNormalize(mbrzCross(e1, e2))
	v0 := b.addVertex(p0, n, 0, 0)
	v1 := b.addVertex(p1, n, 1, 0)
	v2 := b.addVertex(p2, n, 0.5, 1)
	b.addTri(v0, v1, v2)
}

// addBox appends an axis-aligned box centered at c with half-extents (hx, hy, hz).
func (b *mbrzMeshBuilder) addBox(c math3d.Vec3, hx, hy, hz float64) {
	x0, x1 := float32(float64(c.X)-hx), float32(float64(c.X)+hx)
	y0, y1 := float32(float64(c.Y)-hy), float32(float64(c.Y)+hy)
	z0, z1 := float32(float64(c.Z)-hz), float32(float64(c.Z)+hz)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	b.addFlatQuad(p001, p101, p111, p011) // +Z
	b.addFlatQuad(p100, p000, p010, p110) // -Z
	b.addFlatQuad(p101, p100, p110, p111) // +X
	b.addFlatQuad(p000, p001, p011, p010) // -X
	b.addFlatQuad(p011, p111, p110, p010) // +Y
	b.addFlatQuad(p000, p100, p101, p001) // -Y
}

// addRotatedBox appends a box rotated around the Y axis by yaw radians.
func (b *mbrzMeshBuilder) addRotatedBox(c math3d.Vec3, hx, hy, hz, yaw float64) {
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(float64(c.X) + lx*cs - lz*sn),
			Y: float32(float64(c.Y) + ly),
			Z: float32(float64(c.Z) + lx*sn + lz*cs),
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.addFlatQuad(p001, p101, p111, p011)
	b.addFlatQuad(p100, p000, p010, p110)
	b.addFlatQuad(p101, p100, p110, p111)
	b.addFlatQuad(p000, p001, p011, p010)
	b.addFlatQuad(p011, p111, p110, p010)
	b.addFlatQuad(p000, p100, p101, p001)
}

type mbrzLathePoint struct {
	r float64
	y float64
}

// addLathe revolves a 2D (radius, y) profile around a vertical axis at (cx, cz).
// An optional radial modulation function mod(angle) scales radius (nil means 1.0).
func (b *mbrzMeshBuilder) addLathe(cx, cz float64, profile []mbrzLathePoint, segs int, mod func(angle float64) float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	ringStart := make([]uint32, rings)

	// Compute smooth profile normals in (r, y) space.
	profNR := make([]float64, rings)
	profNY := make([]float64, rings)
	for i := range rings {
		var dr, dy float64
		if i == 0 {
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		} else if i == rings-1 {
			dr = profile[i].r - profile[i-1].r
			dy = profile[i].y - profile[i-1].y
		} else {
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		// Outward normal for ascending profile is (dy, -dr).
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= l
			ny /= l
		}
		profNR[i] = nr
		profNY[i] = ny
	}

	for i, pt := range profile {
		ringStart[i] = uint32(len(b.pos))
		vCoord := float32(i) / float32(rings-1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			scale := 1.0
			if mod != nil {
				scale = mod(ang)
			}
			r := pt.r * scale
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(pt.y),
				Z: float32(cz + r*sa),
			}
			n := math3d.Vec3{
				X: float32(profNR[i] * ca),
				Y: float32(profNY[i]),
				Z: float32(profNR[i] * sa),
			}
			uCoord := float32(s) / float32(segs)
			b.addVertex(p, n, uCoord, vCoord)
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < rings-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := uint32(0); s < uint32(segs); s++ {
			a := r0 + s
			c := r0 + s + 1
			d := r1 + s + 1
			e := r1 + s
			b.addTri(a, d, c)
			b.addTri(a, e, d)
		}
		_ = stride
	}
}

// addCylinder adds a capped vertical frustum from y0 (radius r0) to y1 (radius r1).
func (b *mbrzMeshBuilder) addCylinder(cx, cz, y0, y1, r0, r1 float64, segs int, mod func(angle float64) float64) {
	if segs < 3 {
		segs = 3
	}
	b.addLathe(cx, cz, []mbrzLathePoint{{r: r0, y: y0}, {r: r1, y: y1}}, segs, mod)
	// Bottom cap.
	if r0 > 1e-6 {
		center := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{Y: -1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			scale := 1.0
			if mod != nil {
				scale = mod(ang)
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + r0*scale*ca), Y: float32(y0), Z: float32(cz + r0*scale*sa)},
				math3d.Vec3{Y: -1},
				float32(0.5+0.5*ca), float32(0.5+0.5*sa),
			)
		}
		for s := range segs {
			b.addTri(center, ring[s], ring[(s+1)%segs])
		}
	}
	// Top cap.
	if r1 > 1e-6 {
		center := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			scale := 1.0
			if mod != nil {
				scale = mod(ang)
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = b.addVertex(
				math3d.Vec3{X: float32(cx + r1*scale*ca), Y: float32(y1), Z: float32(cz + r1*scale*sa)},
				math3d.Vec3{Y: 1},
				float32(0.5+0.5*ca), float32(0.5+0.5*sa),
			)
		}
		for s := range segs {
			b.addTri(center, ring[(s+1)%segs], ring[s])
		}
	}
}

// addTube sweeps a circular or elliptical cross-section along a 3D polyline with parallel transport frames.
func (b *mbrzMeshBuilder) addTube(pts []math3d.Vec3, radii []float64, segs int, capEnds bool) {
	nPts := len(pts)
	if nPts < 2 || segs < 3 {
		return
	}

	tangents := make([]math3d.Vec3, nPts)
	for i := range nPts {
		if i == 0 {
			tangents[i] = mbrzNormalize(mbrzSub(pts[1], pts[0]))
		} else if i == nPts-1 {
			tangents[i] = mbrzNormalize(mbrzSub(pts[i], pts[i-1]))
		} else {
			tangents[i] = mbrzNormalize(mbrzSub(pts[i+1], pts[i-1]))
		}
	}

	// Build initial frame perpendicular to tangents[0].
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(mbrzDot(tangents[0], ref))) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mbrzNormalize(mbrzCross(ref, tangents[0]))
	vAxis := mbrzNormalize(mbrzCross(tangents[0], uAxis))

	uFrames := make([]math3d.Vec3, nPts)
	vFrames := make([]math3d.Vec3, nPts)
	uFrames[0] = uAxis
	vFrames[0] = vAxis

	for i := 1; i < nPts; i++ {
		t := tangents[i]
		// Project previous uAxis onto plane orthogonal to t.
		dot := mbrzDot(uFrames[i-1], t)
		proj := mbrzSub(uFrames[i-1], mbrzScale(t, dot))
		if mbrzLen(proj) < 1e-5 {
			r := math3d.Vec3{X: 0, Y: 1, Z: 0}
			if math.Abs(float64(mbrzDot(t, r))) > 0.92 {
				r = math3d.Vec3{X: 1, Y: 0, Z: 0}
			}
			proj = mbrzCross(r, t)
		}
		uFrames[i] = mbrzNormalize(proj)
		vFrames[i] = mbrzNormalize(mbrzCross(t, uFrames[i]))
	}

	ringStart := make([]uint32, nPts)
	for i := range nPts {
		r := radii[i]
		if r < 1e-5 {
			r = 1e-5
		}
		ringStart[i] = uint32(len(b.pos))
		vCoord := float32(i) / float32(nPts-1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			n := mbrzNormalize(mbrzAdd(mbrzScale(uFrames[i], ca), mbrzScale(vFrames[i], sa)))
			p := mbrzAdd(pts[i], mbrzScale(n, float32(r)))
			b.addVertex(p, n, float32(s)/float32(segs), vCoord)
		}
	}

	for i := 0; i < nPts-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := uint32(0); s < uint32(segs); s++ {
			a := r0 + s
			c := r0 + s + 1
			d := r1 + s + 1
			e := r1 + s
			b.addTri(a, c, d)
			b.addTri(a, d, e)
		}
	}

	if capEnds {
		// Start cap.
		nStart := mbrzScale(tangents[0], -1)
		cStart := b.addVertex(pts[0], nStart, 0.5, 0.5)
		ring0 := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			off := mbrzAdd(mbrzScale(uFrames[0], ca), mbrzScale(vFrames[0], sa))
			p := mbrzAdd(pts[0], mbrzScale(off, float32(radii[0])))
			ring0[s] = b.addVertex(p, nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := range segs {
			b.addTri(cStart, ring0[(s+1)%segs], ring0[s])
		}

		// End cap.
		last := nPts - 1
		nEnd := tangents[last]
		cEnd := b.addVertex(pts[last], nEnd, 0.5, 0.5)
		ring1 := make([]uint32, segs)
		for s := range segs {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			off := mbrzAdd(mbrzScale(uFrames[last], ca), mbrzScale(vFrames[last], sa))
			p := mbrzAdd(pts[last], mbrzScale(off, float32(radii[last])))
			ring1[s] = b.addVertex(p, nEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := range segs {
			b.addTri(cEnd, ring1[s], ring1[(s+1)%segs])
		}
	}
}

// addTorus adds a closed ring or elliptical chain link centered at center,
// lying in the plane spanned by uDir and vDir with semi-axes majorU and majorV, and tube radius minorR.
func (b *mbrzMeshBuilder) addTorus(center, uDir, vDir math3d.Vec3, majorU, majorV, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	u := mbrzNormalize(uDir)
	v := mbrzNormalize(vDir)
	w := mbrzNormalize(mbrzCross(u, v))
	v = mbrzNormalize(mbrzCross(w, u))

	ringStart := make([]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		// Position on ellipse and outward radial direction in plane.
		cPt := mbrzAdd(center, mbrzAdd(mbrzScale(u, float32(majorU*ct)), mbrzScale(v, float32(majorV*st))))
		radDir := mbrzNormalize(mbrzAdd(mbrzScale(u, float32(ct/majorU)), mbrzScale(v, float32(st/majorV))))

		ringStart[i] = uint32(len(b.pos))
		uCoord := float32(i) / float32(majorSegs)
		for j := 0; j <= minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			n := mbrzNormalize(mbrzAdd(mbrzScale(radDir, cp), mbrzScale(w, sp)))
			p := mbrzAdd(cPt, mbrzScale(n, float32(minorR)))
			b.addVertex(p, n, uCoord, float32(j)/float32(minorSegs))
		}
	}

	for i := 0; i < majorSegs; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for j := uint32(0); j < uint32(minorSegs); j++ {
			a := r0 + j
			c := r0 + j + 1
			d := r1 + j + 1
			e := r1 + j
			b.addTri(a, d, c)
			b.addTri(a, e, d)
		}
	}
}

// addSpike adds a pointed pyramid/cone spike from base center along dir.
func (b *mbrzMeshBuilder) addSpike(base, dir math3d.Vec3, baseRadius, length float64, sides int) {
	if sides < 3 {
		sides = 4
	}
	d := mbrzNormalize(dir)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(mbrzDot(d, ref))) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mbrzNormalize(mbrzCross(ref, d))
	v := mbrzNormalize(mbrzCross(d, u))
	tip := mbrzAdd(base, mbrzScale(d, float32(length)))

	ring := make([]math3d.Vec3, sides)
	for s := range sides {
		ang := 2 * math.Pi * float64(s) / float64(sides)
		off := mbrzAdd(mbrzScale(u, float32(baseRadius*math.Cos(ang))), mbrzScale(v, float32(baseRadius*math.Sin(ang))))
		ring[s] = mbrzAdd(base, off)
	}
	for s := range sides {
		p0 := ring[s]
		p1 := ring[(s+1)%sides]
		b.addFlatTri(p0, p1, tip)
		b.addFlatTri(base, p1, p0)
	}
}

// addCoalChunk adds a faceted displaced octahedral coal lump centered at center.
func (b *mbrzMeshBuilder) addCoalChunk(center math3d.Vec3, rx, ry, rz float64, rng *rand.Rand) {
	// 12-vertex icosahedron base for organic faceted coal chunks.
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	raw := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	faces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	yaw := rng.Float64() * 2 * math.Pi
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	verts := make([]math3d.Vec3, len(raw))
	for i, rv := range raw {
		l := math.Sqrt(rv[0]*rv[0] + rv[1]*rv[1] + rv[2]*rv[2])
		jitter := 0.78 + rng.Float64()*0.44
		lx := (rv[0] / l) * rx * jitter
		ly := (rv[1] / l) * ry * jitter
		lz := (rv[2] / l) * rz * jitter
		wx := lx*cy - lz*sy
		wz := lx*sy + lz*cy
		verts[i] = math3d.Vec3{
			X: center.X + float32(wx),
			Y: center.Y + float32(ly),
			Z: center.Z + float32(wz),
		}
	}
	for _, f := range faces {
		b.addFlatTri(verts[f[0]], verts[f[1]], verts[f[2]])
	}
}

// addFlameTongue builds a sculpted curved flame tongue tapering to a sharp tip.
func (b *mbrzMeshBuilder) addFlameTongue(base math3d.Vec3, radius, height, leanX, leanZ, twist float64, segs, rings int) {
	if segs < 5 {
		segs = 6
	}
	if rings < 4 {
		rings = 6
	}
	ringStart := make([]uint32, rings)
	for i := range rings {
		t := float64(i) / float64(rings-1)
		// Teardrop profile: swells near t=0.22, tapers cleanly to tip at t=1.
		profile := math.Sin(math.Pow(t, 0.72)*math.Pi) * (1.0 - 0.15*t)
		if i == 0 {
			profile = 0.45
		}
		if i == rings-1 {
			profile = 0.008
		}
		// S-curve sway along height.
		sway := math.Sin(t*math.Pi*1.15) * t
		cx := float64(base.X) + leanX*sway
		cy := float64(base.Y) + height*t
		cz := float64(base.Z) + leanZ*sway

		rx := radius * profile
		rz := radius * profile * 0.68 // slightly blade-like cross section
		angOff := twist * t

		ringStart[i] = uint32(len(b.pos))
		for s := 0; s <= segs; s++ {
			a := 2*math.Pi*float64(s)/float64(segs) + angOff
			ca, sa := math.Cos(a), math.Sin(a)
			// Rotate local ellipse by angOff.
			lx := rx * math.Cos(2*math.Pi*float64(s)/float64(segs))
			lz := rz * math.Sin(2*math.Pi*float64(s)/float64(segs))
			ct, st := math.Cos(angOff), math.Sin(angOff)
			px := cx + lx*ct - lz*st
			pz := cz + lx*st + lz*ct

			n := math3d.Vec3{
				X: float32(ca),
				Y: float32(0.35 * t),
				Z: float32(sa),
			}
			b.addVertex(math3d.Vec3{X: float32(px), Y: float32(cy), Z: float32(pz)}, n, float32(s)/float32(segs), float32(t))
		}
	}

	for i := 0; i < rings-1; i++ {
		r0 := ringStart[i]
		r1 := ringStart[i+1]
		for s := uint32(0); s < uint32(segs); s++ {
			a := r0 + s
			c := r0 + s + 1
			d := r1 + s + 1
			e := r1 + s
			b.addTri(a, d, c)
			b.addTri(a, e, d)
		}
	}
}

// addCoalAndFire populates the fire bowl with charred coals, and (if lit) a glowing ember bed and stylized flame cluster.
func mbrzAddCoalAndFire(coal, ember, flame *mbrzMeshBuilder, cx, cz, bedY, bowlRadius, flameHeight float64, lit bool, rng *rand.Rand) {
	// Heaped coal chunks filling the bowl.
	coalCount := 18
	for i := range coalCount {
		frac := math.Sqrt(rng.Float64()) * 0.78
		ang := float64(i)*(2*math.Pi/float64(coalCount)) + (rng.Float64()-0.5)*0.35
		r := bowlRadius * frac
		dome := (1.0 - frac*frac) * bowlRadius * 0.24
		px := cx + r*math.Cos(ang)
		pz := cz + r*math.Sin(ang)
		py := bedY + dome + rng.Float64()*0.025
		size := bowlRadius * (0.14 + rng.Float64()*0.11)
		coal.addCoalChunk(math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, size, size*0.72, size*0.88, rng)
	}
	// Central cap coal chunks.
	for range 4 {
		px := cx + (rng.Float64()-0.5)*bowlRadius*0.32
		pz := cz + (rng.Float64()-0.5)*bowlRadius*0.32
		py := bedY + bowlRadius*0.20 + rng.Float64()*0.03
		size := bowlRadius * (0.15 + rng.Float64()*0.08)
		coal.addCoalChunk(math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, size, size*0.78, size*0.85, rng)
	}

	if !lit {
		return
	}

	// Glowing domed ember bed nestled among the coals.
	emberProfile := []mbrzLathePoint{
		{r: bowlRadius * 0.80, y: bedY - 0.01},
		{r: bowlRadius * 0.72, y: bedY + bowlRadius*0.09},
		{r: bowlRadius * 0.48, y: bedY + bowlRadius*0.18},
		{r: bowlRadius * 0.18, y: bedY + bowlRadius*0.23},
		{r: 0.005, y: bedY + bowlRadius*0.24},
	}
	ember.addLathe(cx, cz, emberProfile, 16, func(ang float64) float64 {
		return 1.0 + 0.06*math.Sin(ang*5.0)
	})

	// Central primary flame tongue.
	flame.addFlameTongue(
		math3d.Vec3{X: float32(cx), Y: float32(bedY + bowlRadius*0.14), Z: float32(cz)},
		bowlRadius*0.34,
		flameHeight,
		(rng.Float64()-0.5)*bowlRadius*0.24,
		(rng.Float64()-0.5)*bowlRadius*0.24,
		0.55+(rng.Float64()-0.5)*0.4,
		8, 8,
	)

	// Surrounding ring of stylized outer flame tongues.
	outerCount := 6
	for i := range outerCount {
		ang := float64(i)*(2*math.Pi/float64(outerCount)) + (rng.Float64()-0.5)*0.30
		dist := bowlRadius * (0.28 + rng.Float64()*0.22)
		bx := cx + dist*math.Cos(ang)
		bz := cz + dist*math.Sin(ang)
		by := bedY + bowlRadius*0.10
		h := flameHeight * (0.52 + rng.Float64()*0.34)
		rad := bowlRadius * (0.17 + rng.Float64()*0.09)
		lean := bowlRadius * (0.18 + rng.Float64()*0.16)
		flame.addFlameTongue(
			math3d.Vec3{X: float32(bx), Y: float32(by), Z: float32(bz)},
			rad, h,
			lean*math.Cos(ang+0.35),
			lean*math.Sin(ang+0.35),
			(rng.Float64()-0.5)*1.1,
			7, 7,
		)
	}
}

// Preset 1: Medieval forged-iron tripod fire brazier.
func mbrzBuildTripod(body, trim, coal, ember, flame *mbrzMeshBuilder, lit bool, rng *rand.Rand) {
	// Shallow hammered iron fire bowl (y = 0.90..1.18).
	bowlProfile := []mbrzLathePoint{
		{r: 0.005, y: 0.90},
		{r: 0.14, y: 0.91},
		{r: 0.25, y: 0.96},
		{r: 0.32, y: 1.05},
		{r: 0.345, y: 1.15},
		{r: 0.37, y: 1.175},
		{r: 0.35, y: 1.19},
		{r: 0.32, y: 1.17},
		{r: 0.30, y: 1.06},
		{r: 0.21, y: 0.98},
		{r: 0.005, y: 0.95},
	}
	body.addLathe(0, 0, bowlProfile, 24, nil)

	// Riveted iron band around the bowl exterior.
	trim.addTorus(math3d.Vec3{Y: 1.11}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.342, 0.342, 0.015, 24, 8)
	for i := range 12 {
		ang := float64(i) * (2 * math.Pi / 12.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		trim.addSpike(
			math3d.Vec3{X: float32(0.348 * ca), Y: 1.11, Z: float32(0.348 * sa)},
			math3d.Vec3{X: float32(ca), Z: float32(sa)},
			0.012, 0.016, 6,
		)
	}

	// Mid-height iron cross-brace ring and upper collar ring.
	trim.addTorus(math3d.Vec3{Y: 0.42}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.225, 0.225, 0.016, 20, 8)
	trim.addTorus(math3d.Vec3{Y: 0.86}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.215, 0.215, 0.015, 20, 8)

	// Three curved scrolled legs spaced 120 degrees apart.
	for i := range 3 {
		ang := float64(i) * (2 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Curved leg spine from foot pad at y=0.02 up to bowl cradle at y=1.12.
		legProfile := [][2]float64{
			{0.40, 0.02},
			{0.37, 0.09},
			{0.31, 0.24},
			{0.23, 0.42},
			{0.19, 0.62},
			{0.21, 0.82},
			{0.28, 0.98},
			{0.345, 1.11},
		}
		pts := make([]math3d.Vec3, len(legProfile))
		rads := make([]float64, len(legProfile))
		for k, lp := range legProfile {
			pts[k] = math3d.Vec3{X: float32(lp[0] * ca), Y: float32(lp[1]), Z: float32(lp[0] * sa)}
			rads[k] = 0.024 - 0.005*float64(k)/float64(len(legProfile)-1)
		}
		body.addTube(pts, rads, 8, true)

		// Forged flat foot pad resting on y=0.
		body.addRotatedBox(math3d.Vec3{X: float32(0.41 * ca), Y: 0.015, Z: float32(0.41 * sa)}, 0.048, 0.015, 0.036, ang)

		// Upper scroll volute curling out beneath the bowl rim.
		scrollPts := make([]math3d.Vec3, 9)
		scrollRads := make([]float64, 9)
		for k := range 9 {
			t := float64(k) / 8.0
			theta := t * 1.45 * math.Pi
			sr := 0.055 * (1.0 - 0.55*t)
			rad := 0.35 + sr*math.Cos(theta)
			yy := 1.07 + sr*math.Sin(theta)
			scrollPts[k] = math3d.Vec3{X: float32(rad * ca), Y: float32(yy), Z: float32(rad * sa)}
			scrollRads[k] = 0.013 * (1.0 - 0.35*t)
		}
		trim.addTube(scrollPts, scrollRads, 6, true)
	}

	mbrzAddCoalAndFire(coal, ember, flame, 0, 0, 1.05, 0.30, 0.52, lit, rng)
}

// Preset 2: Fluted carved stone temple pedestal with wide bronze fire basin.
func mbrzBuildTemple(body, trim, coal, ember, flame *mbrzMeshBuilder, lit bool, rng *rand.Rand) {
	// Two-tier stepped square stone plinth grounded at y=0.
	body.addBox(math3d.Vec3{Y: 0.06}, 0.44, 0.06, 0.44)
	body.addBox(math3d.Vec3{Y: 0.16}, 0.36, 0.04, 0.36)

	// Molded stone torus base ring.
	body.addLathe(0, 0, []mbrzLathePoint{
		{r: 0.34, y: 0.20},
		{r: 0.35, y: 0.24},
		{r: 0.29, y: 0.29},
		{r: 0.26, y: 0.32},
	}, 24, nil)

	// Fluted carved stone column shaft (12 architectural flutes).
	body.addCylinder(0, 0, 0.32, 0.90, 0.255, 0.235, 36, func(ang float64) float64 {
		return 1.0 - 0.055*math.Pow(math.Max(0, math.Cos(ang*12.0)), 1.6)
	})

	// Carved capital and abacus cornice.
	body.addLathe(0, 0, []mbrzLathePoint{
		{r: 0.235, y: 0.90},
		{r: 0.27, y: 0.94},
		{r: 0.34, y: 1.00},
		{r: 0.38, y: 1.05},
		{r: 0.35, y: 1.08},
	}, 24, nil)
	body.addBox(math3d.Vec3{Y: 1.07}, 0.38, 0.03, 0.38)

	// Wide bronze fire basin on top (trim slot = bronze basin).
	basinProfile := []mbrzLathePoint{
		{r: 0.005, y: 1.10},
		{r: 0.24, y: 1.10},
		{r: 0.36, y: 1.15},
		{r: 0.44, y: 1.24},
		{r: 0.47, y: 1.32},
		{r: 0.49, y: 1.345},
		{r: 0.45, y: 1.36},
		{r: 0.41, y: 1.32},
		{r: 0.35, y: 1.21},
		{r: 0.18, y: 1.16},
		{r: 0.005, y: 1.15},
	}
	trim.addLathe(0, 0, basinProfile, 28, func(ang float64) float64 {
		return 1.0 + 0.018*math.Cos(ang*16.0)
	})

	// Four bronze side ring handles around the basin.
	for i := range 4 {
		ang := float64(i) * (math.Pi / 2.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		center := math3d.Vec3{X: float32(0.455 * ca), Y: 1.25, Z: float32(0.455 * sa)}
		tang := math3d.Vec3{X: float32(-sa), Z: float32(ca)}
		trim.addTorus(center, tang, math3d.Vec3{Y: 1}, 0.048, 0.048, 0.011, 14, 6)
	}

	mbrzAddCoalAndFire(coal, ember, flame, 0, 0, 1.24, 0.39, 0.62, lit, rng)
}

// Preset 3: Suspended forged-iron dungeon fire basket hung from 3 steel chains and ceiling ring hook.
func mbrzBuildHanging(body, trim, coal, ember, flame *mbrzMeshBuilder, lit bool, rng *rand.Rand) {
	// Bottom forged pendant finial tip at y=0.0.
	body.addSpike(math3d.Vec3{Y: 0.16}, math3d.Vec3{Y: -1}, 0.045, 0.16, 8)
	body.addCylinder(0, 0, 0.15, 0.21, 0.055, 0.12, 12, nil)

	// Lower ash pan and fire basket base (y = 0.20..0.38).
	panProfile := []mbrzLathePoint{
		{r: 0.005, y: 0.20},
		{r: 0.18, y: 0.22},
		{r: 0.29, y: 0.30},
		{r: 0.32, y: 0.37},
		{r: 0.29, y: 0.38},
		{r: 0.24, y: 0.30},
		{r: 0.005, y: 0.26},
	}
	body.addLathe(0, 0, panProfile, 20, nil)

	// Three forged iron hoops forming the cage basket.
	body.addTorus(math3d.Vec3{Y: 0.36}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.315, 0.315, 0.017, 24, 8)
	body.addTorus(math3d.Vec3{Y: 0.49}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.345, 0.345, 0.015, 24, 8)
	body.addTorus(math3d.Vec3{Y: 0.61}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.365, 0.365, 0.019, 24, 8)

	// 10 curved vertical forged iron cage ribs.
	for i := range 10 {
		ang := float64(i) * (2 * math.Pi / 10.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := []math3d.Vec3{
			{X: float32(0.18 * ca), Y: 0.23, Z: float32(0.18 * sa)},
			{X: float32(0.30 * ca), Y: 0.34, Z: float32(0.30 * sa)},
			{X: float32(0.345 * ca), Y: 0.49, Z: float32(0.345 * sa)},
			{X: float32(0.365 * ca), Y: 0.63, Z: float32(0.365 * sa)},
		}
		body.addTube(pts, []float64{0.012, 0.013, 0.013, 0.012}, 6, true)
	}

	// Three articulated steel chains rising from rim lugs to collector ring at y=1.82.
	topRingY := 1.82
	linksPerChain := 14
	for c := range 3 {
		ang := float64(c) * (2 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		start := math3d.Vec3{X: float32(0.365 * ca), Y: 0.63, Z: float32(0.365 * sa)}
		end := math3d.Vec3{X: float32(0.055 * ca), Y: float32(topRingY), Z: float32(0.055 * sa)}

		// Rim lug eye ring.
		trim.addTorus(start, math3d.Vec3{X: float32(-sa), Z: float32(ca)}, math3d.Vec3{Y: 1}, 0.032, 0.032, 0.010, 12, 6)

		dir := mbrzNormalize(mbrzSub(end, start))
		sideA := mbrzNormalize(mbrzCross(dir, math3d.Vec3{X: float32(-sa), Z: float32(ca)}))
		sideB := mbrzNormalize(mbrzCross(dir, sideA))

		for l := range linksPerChain {
			t := (float64(l) + 0.5) / float64(linksPerChain)
			center := mbrzAdd(start, mbrzScale(mbrzSub(end, start), float32(t)))
			vDir := sideA
			if l%2 == 1 {
				vDir = sideB
			}
			trim.addTorus(center, dir, vDir, 0.048, 0.024, 0.0085, 12, 6)
		}
	}

	// Collector ring, top vertical chain links, and ceiling mounting boss.
	trim.addTorus(math3d.Vec3{Y: float32(topRingY)}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.068, 0.068, 0.016, 16, 8)
	for l := range 3 {
		cy := topRingY + 0.07 + float64(l)*0.075
		vDir := math3d.Vec3{X: 1}
		if l%2 == 1 {
			vDir = math3d.Vec3{Z: 1}
		}
		trim.addTorus(math3d.Vec3{Y: float32(cy)}, math3d.Vec3{Y: 1}, vDir, 0.046, 0.025, 0.010, 12, 6)
	}
	body.addCylinder(0, 0, 2.07, 2.13, 0.11, 0.12, 12, nil)

	mbrzAddCoalAndFire(coal, ember, flame, 0, 0, 0.42, 0.30, 0.50, lit, rng)
}

// Preset 4: Tall dark-iron gothic cathedral/castle brazier with pointed arch struts and spiked rim.
func mbrzBuildGothic(body, trim, coal, ember, flame *mbrzMeshBuilder, lit bool, rng *rand.Rand) {
	// Heavy octagonal stepped base grounded at y=0.
	body.addCylinder(0, 0, 0.0, 0.08, 0.44, 0.40, 8, nil)
	body.addCylinder(0, 0, 0.08, 0.16, 0.36, 0.30, 8, nil)

	// Tall faceted octagonal central spire shaft.
	body.addCylinder(0, 0, 0.16, 1.06, 0.12, 0.085, 8, nil)
	trim.addTorus(math3d.Vec3{Y: 0.56}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.13, 0.13, 0.018, 16, 8)
	trim.addTorus(math3d.Vec3{Y: 0.98}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.14, 0.14, 0.022, 16, 8)

	// Four pointed gothic arch flying struts + diagonal buttress feet.
	for i := range 4 {
		ang := float64(i)*(math.Pi/2.0) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Buttress foot block resting on y=0.
		body.addRotatedBox(math3d.Vec3{X: float32(0.38 * ca), Y: 0.07, Z: float32(0.38 * sa)}, 0.09, 0.07, 0.055, ang)

		// Sweeping gothic arch strut from foot up to basket underside.
		strutPts := []math3d.Vec3{
			{X: float32(0.38 * ca), Y: 0.12, Z: float32(0.38 * sa)},
			{X: float32(0.34 * ca), Y: 0.36, Z: float32(0.34 * sa)},
			{X: float32(0.24 * ca), Y: 0.62, Z: float32(0.24 * sa)},
			{X: float32(0.15 * ca), Y: 0.86, Z: float32(0.15 * sa)},
			{X: float32(0.26 * ca), Y: 1.06, Z: float32(0.26 * sa)},
			{X: float32(0.36 * ca), Y: 1.24, Z: float32(0.36 * sa)},
		}
		body.addTube(strutPts, []float64{0.028, 0.024, 0.021, 0.020, 0.022, 0.020}, 6, true)

		// Pointed gothic finial spike atop each buttress foot.
		trim.addSpike(
			math3d.Vec3{X: float32(0.41 * ca), Y: 0.14, Z: float32(0.41 * sa)},
			math3d.Vec3{Y: 1},
			0.028, 0.11, 4,
		)
	}

	// Deep faceted octagonal gothic fire basket (y = 1.04..1.44).
	basketProfile := []mbrzLathePoint{
		{r: 0.005, y: 1.04},
		{r: 0.16, y: 1.06},
		{r: 0.28, y: 1.15},
		{r: 0.35, y: 1.30},
		{r: 0.37, y: 1.44},
		{r: 0.33, y: 1.44},
		{r: 0.30, y: 1.28},
		{r: 0.21, y: 1.15},
		{r: 0.005, y: 1.12},
	}
	body.addLathe(0, 0, basketProfile, 8, nil)

	// Spiked gothic crown rim (16 iron spikes projecting upward and slightly outward).
	trim.addTorus(math3d.Vec3{Y: 1.43}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.365, 0.365, 0.018, 16, 8)
	for i := range 16 {
		ang := float64(i) * (2 * math.Pi / 16.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		spikeLen := 0.14
		if i%2 == 1 {
			spikeLen = 0.095
		}
		trim.addSpike(
			math3d.Vec3{X: float32(0.36 * ca), Y: 1.43, Z: float32(0.36 * sa)},
			math3d.Vec3{X: float32(0.24 * ca), Y: 0.97, Z: float32(0.24 * sa)},
			0.018, spikeLen, 4,
		)
	}

	mbrzAddCoalAndFire(coal, ember, flame, 0, 0, 1.28, 0.31, 0.64, lit, rng)
}

// Preset 5: Classical Greco-Roman bronze tripod incense/flame altar with lion-paw feet and scalloped bowl.
func mbrzBuildRoman(body, trim, coal, ember, flame *mbrzMeshBuilder, lit bool, rng *rand.Rand) {
	// Central bronze medallion disc and mid-height stretcher hub.
	trim.addCylinder(0, 0, 0.45, 0.49, 0.095, 0.095, 16, nil)

	// Three classical fluted tripod legs with stylized lion-paw feet.
	for i := range 3 {
		ang := float64(i) * (2 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ta, tb := -sa, ca

		// Lion-paw foot resting cleanly on y=0: plinth pad + 3 sculpted toe ridges.
		body.addRotatedBox(math3d.Vec3{X: float32(0.35 * ca), Y: 0.018, Z: float32(0.35 * sa)}, 0.068, 0.018, 0.055, ang)
		for toe := -1; toe <= 1; toe++ {
			off := float64(toe) * 0.028
			toePts := []math3d.Vec3{
				{X: float32(0.33*ca + off*ta), Y: 0.065, Z: float32(0.33*sa + off*tb)},
				{X: float32(0.38*ca + off*ta), Y: 0.042, Z: float32(0.38*sa + off*tb)},
				{X: float32(0.41*ca + off*ta), Y: 0.018, Z: float32(0.41*sa + off*tb)},
			}
			trim.addTube(toePts, []float64{0.014, 0.013, 0.010}, 6, true)
		}

		// Tapered classical leg pilaster rising from paw ankle to bowl rim.
		legPts := []math3d.Vec3{
			{X: float32(0.34 * ca), Y: 0.05, Z: float32(0.34 * sa)},
			{X: float32(0.31 * ca), Y: 0.28, Z: float32(0.31 * sa)},
			{X: float32(0.28 * ca), Y: 0.52, Z: float32(0.28 * sa)},
			{X: float32(0.29 * ca), Y: 0.78, Z: float32(0.29 * sa)},
			{X: float32(0.33 * ca), Y: 0.98, Z: float32(0.33 * sa)},
		}
		body.addTube(legPts, []float64{0.026, 0.024, 0.022, 0.021, 0.024}, 8, true)

		// Decorative bronze leg collar rings.
		trim.addTorus(math3d.Vec3{X: float32(0.31 * ca), Y: 0.28, Z: float32(0.31 * sa)}, math3d.Vec3{X: float32(ca), Z: float32(sa)}, math3d.Vec3{X: float32(ta), Z: float32(tb)}, 0.030, 0.030, 0.008, 12, 6)
		trim.addTorus(math3d.Vec3{X: float32(0.29 * ca), Y: 0.78, Z: float32(0.29 * sa)}, math3d.Vec3{X: float32(ca), Z: float32(sa)}, math3d.Vec3{X: float32(ta), Z: float32(tb)}, 0.028, 0.028, 0.008, 12, 6)

		// Mid-height horizontal stretcher bar to central hub.
		barPts := []math3d.Vec3{
			{X: float32(0.08 * ca), Y: 0.47, Z: float32(0.08 * sa)},
			{X: float32(0.28 * ca), Y: 0.47, Z: float32(0.28 * sa)},
		}
		trim.addTube(barPts, []float64{0.013, 0.013}, 6, true)

		// Upper bronze finial ring outside the bowl rim.
		trim.addTorus(
			math3d.Vec3{X: float32(0.40 * ca), Y: 1.15, Z: float32(0.40 * sa)},
			math3d.Vec3{X: float32(ta), Z: float32(tb)},
			math3d.Vec3{Y: 1},
			0.038, 0.038, 0.009, 12, 6,
		)
	}

	// Classical scalloped bronze fire bowl (y = 0.94..1.20).
	bowlProfile := []mbrzLathePoint{
		{r: 0.005, y: 0.94},
		{r: 0.16, y: 0.95},
		{r: 0.29, y: 1.00},
		{r: 0.36, y: 1.09},
		{r: 0.38, y: 1.17},
		{r: 0.40, y: 1.195},
		{r: 0.365, y: 1.205},
		{r: 0.33, y: 1.16},
		{r: 0.24, y: 1.04},
		{r: 0.005, y: 1.00},
	}
	body.addLathe(0, 0, bowlProfile, 36, func(ang float64) float64 {
		return 1.0 + 0.042*math.Cos(ang*12.0)
	})

	// Beaded bronze rim ring.
	trim.addTorus(math3d.Vec3{Y: 1.185}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.385, 0.385, 0.013, 30, 8)

	mbrzAddCoalAndFire(coal, ember, flame, 0, 0, 1.08, 0.32, 0.50, lit, rng)
}

// Preset 6: Wall-mounted forged-iron castle corridor fire-bowl sconce on scrolled bracket.
func mbrzBuildWall(body, trim, coal, ember, flame *mbrzMeshBuilder, lit bool, rng *rand.Rand) {
	plateZ := -0.32

	// Vertical forged-iron wall backplate with top and bottom pointed finials (bottom tip at y=0.0).
	body.addBox(math3d.Vec3{Y: 0.44, Z: float32(plateZ)}, 0.11, 0.32, 0.018)
	body.addSpike(math3d.Vec3{Y: 0.12, Z: float32(plateZ)}, math3d.Vec3{Y: -1}, 0.085, 0.12, 4)
	body.addSpike(math3d.Vec3{Y: 0.76, Z: float32(plateZ)}, math3d.Vec3{Y: 1}, 0.085, 0.12, 4)

	// Four forged iron wall-mount bolt heads on the backplate.
	for _, bx := range []float64{-0.07, 0.07} {
		for _, by := range []float64{0.20, 0.68} {
			trim.addSpike(
				math3d.Vec3{X: float32(bx), Y: float32(by), Z: float32(plateZ + 0.018)},
				math3d.Vec3{Z: 1},
				0.016, 0.018, 6,
			)
		}
	}

	// Main horizontal S-curved forged support arm from backplate to fire bowl center (z = +0.04).
	armPts := []math3d.Vec3{
		{Y: 0.56, Z: float32(plateZ + 0.01)},
		{Y: 0.58, Z: -0.22},
		{Y: 0.55, Z: -0.10},
		{Y: 0.52, Z: 0.04},
	}
	body.addTube(armPts, []float64{0.022, 0.020, 0.019, 0.018}, 8, true)

	// Underside scrolled diagonal brace strut supporting the bowl from the lower backplate.
	bracePts := []math3d.Vec3{
		{Y: 0.22, Z: float32(plateZ + 0.01)},
		{Y: 0.28, Z: -0.22},
		{Y: 0.38, Z: -0.12},
		{Y: 0.46, Z: -0.02},
		{Y: 0.48, Z: 0.04},
	}
	body.addTube(bracePts, []float64{0.020, 0.018, 0.017, 0.016, 0.016}, 8, true)

	// Decorative iron scroll curl tucked inside the bracket triangle.
	curlPts := make([]math3d.Vec3, 10)
	curlRads := make([]float64, 10)
	for k := range 10 {
		t := float64(k) / 9.0
		theta := t * 1.65 * math.Pi
		sr := 0.068 * (1.0 - 0.55*t)
		curlPts[k] = math3d.Vec3{
			Y: float32(0.44 + sr*math.Sin(theta)),
			Z: float32(-0.18 + sr*math.Cos(theta)),
		}
		curlRads[k] = 0.012 * (1.0 - 0.3*t)
	}
	trim.addTube(curlPts, curlRads, 6, true)

	// Fire bowl centered at (0, 0.46..0.74, +0.04).
	bowlZ := 0.04
	bowlProfile := []mbrzLathePoint{
		{r: 0.005, y: 0.46},
		{r: 0.11, y: 0.48},
		{r: 0.20, y: 0.54},
		{r: 0.25, y: 0.64},
		{r: 0.265, y: 0.72},
		{r: 0.28, y: 0.74},
		{r: 0.245, y: 0.745},
		{r: 0.22, y: 0.65},
		{r: 0.15, y: 0.54},
		{r: 0.005, y: 0.51},
	}
	body.addLathe(0, bowlZ, bowlProfile, 20, nil)

	// Forged iron rim collar and vertical cage straps.
	trim.addTorus(math3d.Vec3{Y: 0.69, Z: float32(bowlZ)}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, 0.262, 0.262, 0.013, 20, 8)
	for i := range 6 {
		ang := float64(i) * (2 * math.Pi / 6.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		strapPts := []math3d.Vec3{
			{X: float32(0.11 * ca), Y: 0.49, Z: float32(bowlZ + 0.11*sa)},
			{X: float32(0.22 * ca), Y: 0.58, Z: float32(bowlZ + 0.22*sa)},
			{X: float32(0.265 * ca), Y: 0.73, Z: float32(bowlZ + 0.265*sa)},
		}
		trim.addTube(strapPts, []float64{0.010, 0.011, 0.010}, 6, true)
	}

	mbrzAddCoalAndFire(coal, ember, flame, 0, bowlZ, 0.62, 0.22, 0.44, lit, rng)
}

func mbrzBuild(opts mbrzOptions) (*scenemodel.Built, mbrzReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	pal := mbrzBuildPalette(opts.Preset, opts.Finish, opts.FlameColor)

	body := &mbrzMeshBuilder{}
	trim := &mbrzMeshBuilder{}
	coal := &mbrzMeshBuilder{}
	ember := &mbrzMeshBuilder{}
	flame := &mbrzMeshBuilder{}

	switch opts.Preset {
	case "tripod":
		mbrzBuildTripod(body, trim, coal, ember, flame, opts.Lit, rng)
	case "temple":
		mbrzBuildTemple(body, trim, coal, ember, flame, opts.Lit, rng)
	case "hanging":
		mbrzBuildHanging(body, trim, coal, ember, flame, opts.Lit, rng)
	case "gothic":
		mbrzBuildGothic(body, trim, coal, ember, flame, opts.Lit, rng)
	case "roman":
		mbrzBuildRoman(body, trim, coal, ember, flame, opts.Lit, rng)
	case "wall":
		mbrzBuildWall(body, trim, coal, ember, flame, opts.Lit, rng)
	default:
		return nil, mbrzReport{}, fmt.Errorf("gen mesh brazier: unsupported style %q", opts.Preset)
	}

	type mbrzSlot struct {
		spec    mbrzMatSpec
		builder *mbrzMeshBuilder
	}
	slots := []mbrzSlot{
		{spec: pal.body, builder: body},
		{spec: pal.trim, builder: trim},
		{spec: pal.coal, builder: coal},
		{spec: pal.ember, builder: ember},
		{spec: pal.flame, builder: flame},
	}

	// Ground cleanly on y = 0, then apply uniform scale.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}
	sf := float32(opts.Scale)
	yShift := float32(minY)
	for _, sl := range slots {
		for i, p := range sl.builder.pos {
			sl.builder.pos[i] = math3d.Vec3{
				X: p.X * sf,
				Y: (p.Y - yShift) * sf,
				Z: p.Z * sf,
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    []string
		totalVerts  int
		totalTris   int
		hasEmissive bool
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
			Indices:   sl.builder.idx,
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
		if sl.spec.emissive.X > 0 || sl.spec.emissive.Y > 0 || sl.spec.emissive.Z > 0 {
			hasEmissive = true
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
		bMin[axis] = mbrzCleanZero(bMin[axis])
		bMax[axis] = mbrzCleanZero(bMax[axis])
	}

	nodeName := "brazier_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mbrzReport{}, err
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

	rep := mbrzReport{
		Preset:      opts.Preset,
		Scale:       opts.Scale,
		Lit:         opts.Lit,
		FlameColor:  opts.FlameColor,
		Finish:      opts.Finish,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mbrzWriteGLB(outPath string, opts mbrzOptions) (mbrzReport, error) {
	built, rep, err := mbrzBuild(opts)
	if err != nil {
		return mbrzReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbrzReport{}, fmt.Errorf("gen mesh brazier: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbrzReport{}, err
	}
	if err := mbrzWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbrzReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mbrzWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbrazier-*.tmp")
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

func mbrzCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbrzAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbrzSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbrzScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mbrzDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mbrzCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbrzLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mbrzNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mbrzLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
