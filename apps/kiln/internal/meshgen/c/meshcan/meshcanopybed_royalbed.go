package meshcan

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrybDefaultPreset  = "fourposter"
	mrybDefaultScale   = 1.0
	mrybDefaultPillows = 4
	mrybDefaultSeed    = int64(1)

	mrybMinScale   = 0.1
	mrybMaxScale   = 10.0
	mrybMinPillows = 2
	mrybMaxPillows = 6
)

// mrybCommand builds the fourposter, baroque, gothic-tester, oriental, noble and dais styles of kiln gen mesh canopybed, the models kiln gen mesh royalbed made before it was merged into canopybed.
var mrybCommand = &clikit.Command{
	Name:   "meshcanopybed",
	Define: mrybDefine,
}

type mrybReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"style"`
	Scale     float64    `json:"scale"`
	Curtains  bool       `json:"curtains"`
	Pillows   int        `json:"pillows"`
	Dais      bool       `json:"dais"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrybResult struct {
	clikit.Result
	mrybReport
}

type mrybOptions struct {
	Preset   string
	Scale    float64
	Curtains bool
	Pillows  int
	Dais     bool
	Color    string
	Seed     int64
}

func mrybDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		curtains bool
		pillows  int
		dais     bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mrybDefaultPreset, "royal bed `style`: fourposter, baroque, gothic, oriental, noble, or dais")
	fs.Float64Var(&scale, "scale", mrybDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&curtains, "drapes", true, "include tied-back corner canopy drapes (defaults false for noble unless set)")
	fs.IntVar(&pillows, "pillows", mrybDefaultPillows, "number of plump `pillows` and bolsters (2..6)")
	fs.BoolVar(&dais, "dais", false, "elevate bed on a 2-step carpeted chamber dais (defaults true for style dais)")
	fs.StringVar(&color, "color", "", "fabric palette `color`: crimson, royal, emerald, ivory, or gothic (empty uses style default)")
	fs.Int64Var(&seed, "seed", mrybDefaultSeed, "deterministic PRNG `seed` for organic drape and cushion variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh canopybed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh canopybed needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "fourposter", "baroque", "gothic", "oriental", "noble", "dais":
		default:
			return clikit.Usagef("-style must be fourposter, baroque, gothic, oriental, noble, or dais, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mrybMinScale || scale > mrybMaxScale {
			return clikit.Usagef("-scale must be finite and in [%g, %g], got %v", mrybMinScale, mrybMaxScale, scale)
		}
		if pillows < mrybMinPillows || pillows > mrybMaxPillows {
			return clikit.Usagef("-pillows must be in [%d, %d], got %d", mrybMinPillows, mrybMaxPillows, pillows)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		effCurtains := curtains
		if !visited["drapes"] && presetNorm == "noble" {
			effCurtains = false
		}
		effDais := dais
		if !visited["dais"] && presetNorm == "dais" {
			effDais = true
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm == "" {
			colorNorm = mrybDefaultColorForPreset(presetNorm)
		} else {
			switch colorNorm {
			case "crimson", "royal", "emerald", "ivory", "gothic":
			default:
				return clikit.Usagef("-color must be crimson, royal, emerald, ivory, or gothic, got %q", color)
			}
		}

		opts := mrybOptions{
			Preset:   presetNorm,
			Scale:    scale,
			Curtains: effCurtains,
			Pillows:  pillows,
			Dais:     effDais,
			Color:    colorNorm,
			Seed:     seed,
		}

		rep, err := mrybWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrybResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcanopybed"},
			mrybReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, scale=%.2f, curtains=%t, pillows=%d, dais=%t, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Curtains, rep.Pillows, rep.Dais, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrybDefaultColorForPreset(preset string) string {
	switch preset {
	case "baroque":
		return "royal"
	case "gothic":
		return "gothic"
	case "oriental":
		return "crimson"
	case "noble":
		return "emerald"
	case "dais":
		return "royal"
	default:
		return "crimson"
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (splitmix64)
// -----------------------------------------------------------------------------

type mrybRNG struct {
	state uint64
}

func mrybNewRNG(seed int64) *mrybRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrybRNG{state: s}
}

func (r *mrybRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrybRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mrybRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Mesh builder & multi-material assembly
// -----------------------------------------------------------------------------

type mrybMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mrybBuilderSet struct {
	frame  mrybMeshBuilder
	velvet mrybMeshBuilder
	linen  mrybMeshBuilder
	gold   mrybMeshBuilder
	carpet mrybMeshBuilder
	chest  mrybMeshBuilder
}

func (bs *mrybBuilderSet) all() []*mrybMeshBuilder {
	return []*mrybMeshBuilder{
		&bs.frame, &bs.velvet, &bs.linen, &bs.gold, &bs.carpet, &bs.chest,
	}
}

func (b *mrybMeshBuilder) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
	if l > 1e-8 {
		inv := float32(1.0 / l)
		n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}
	} else {
		n = math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, n)
	b.uv = append(b.uv, uv)
	return id
}

func (b *mrybMeshBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mrybMeshBuilder) addQuad(v0, v1, v2, v3 uint32) {
	b.idx = append(b.idx, v0, v1, v2, v0, v2, v3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (b *mrybMeshBuilder) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	x0, x1 := float32(cx)-hx, float32(cx)+hx
	y0, y1 := float32(cy)-hy, float32(cy)+hy
	z0, z1 := float32(cz)-hz, float32(cz)+hz

	type face struct {
		p [4]math3d.Vec3
		n math3d.Vec3
	}
	faces := [6]face{
		{ // +Z
			p: [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}},
			n: math3d.Vec3{X: 0, Y: 0, Z: 1},
		},
		{ // -Z
			p: [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}},
			n: math3d.Vec3{X: 0, Y: 0, Z: -1},
		},
		{ // +X
			p: [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}},
			n: math3d.Vec3{X: 1, Y: 0, Z: 0},
		},
		{ // -X
			p: [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}},
			n: math3d.Vec3{X: -1, Y: 0, Z: 0},
		},
		{ // +Y
			p: [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}},
			n: math3d.Vec3{X: 0, Y: 1, Z: 0},
		},
		{ // -Y
			p: [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}},
			n: math3d.Vec3{X: 0, Y: -1, Z: 0},
		},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		v0 := b.addVertex(f.p[0], f.n, uvs[0])
		v1 := b.addVertex(f.p[1], f.n, uvs[1])
		v2 := b.addVertex(f.p[2], f.n, uvs[2])
		v3 := b.addVertex(f.p[3], f.n, uvs[3])
		b.addQuad(v0, v1, v2, v3)
	}
}

// addSteppedBox appends a molded box with a subtle top and bottom lip.
func (b *mrybMeshBuilder) addSteppedBox(cx, y0, cz, sx, sy, sz, lip float64) {
	if sy <= 0.04 || lip <= 0 {
		b.addBox(cx, y0+sy*0.5, cz, sx, sy, sz)
		return
	}
	trimH := math.Min(lip, sy*0.22)
	midH := sy - 2*trimH
	b.addBox(cx, y0+trimH*0.5, cz, sx+lip*0.6, trimH, sz+lip*0.6)
	b.addBox(cx, y0+trimH+midH*0.5, cz, sx, midH, sz)
	b.addBox(cx, y0+sy-trimH*0.5, cz, sx+lip*0.8, trimH, sz+lip*0.8)
}

// addLathe appends a solid of revolution around vertical axis (cx, *, cz).
// profile holds (radius, y) pairs from bottom to top. If lobeAmp > 0, adds
// fluted or spiral barley-twist carving along the height.
func (b *mrybMeshBuilder) addLathe(cx, cz float64, profile [][2]float64, segs int, lobes int, lobeAmp, twistPerMeter float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	yMin := profile[0][1]
	yMax := profile[rings-1][1]
	ySpan := math.Max(yMax-yMin, 1e-6)

	evalPt := func(ri int, theta float64) (float64, float64, float64) {
		r := profile[ri][0]
		y := profile[ri][1]
		if r > 1e-5 && lobeAmp > 0 && lobes > 0 {
			// Taper flutes gently near ends so capitals and bases stay clean.
			t := (y - yMin) / ySpan
			env := math.Sin(math.Pi * math.Max(0, math.Min(1, t)))
			r *= 1.0 + lobeAmp*env*math.Sin(float64(lobes)*theta+twistPerMeter*(y-yMin))
		}
		return cx + r*math.Cos(theta), y, cz + r*math.Sin(theta)
	}

	grid := make([][]uint32, rings)
	for ri := 0; ri < rings; ri++ {
		grid[ri] = make([]uint32, segs+1)
		v := float32((profile[ri][1] - yMin) / ySpan)
		for si := 0; si <= segs; si++ {
			u := float64(si) / float64(segs)
			theta := u * 2.0 * math.Pi
			px, py, pz := evalPt(ri, theta)

			// Tangent along theta.
			dTheta := 2.0 * math.Pi / float64(segs) * 0.25
			tx1, ty1, tz1 := evalPt(ri, theta+dTheta)
			tx0, ty0, tz0 := evalPt(ri, theta-dTheta)
			tTh := math3d.Vec3{X: float32(tx1 - tx0), Y: float32(ty1 - ty0), Z: float32(tz1 - tz0)}

			// Tangent along profile.
			rPrev := ri - 1
			if rPrev < 0 {
				rPrev = 0
			}
			rNext := ri + 1
			if rNext >= rings {
				rNext = rings - 1
			}
			ux1, uy1, uz1 := evalPt(rNext, theta)
			ux0, uy0, uz0 := evalPt(rPrev, theta)
			tPr := math3d.Vec3{X: float32(ux1 - ux0), Y: float32(uy1 - uy0), Z: float32(uz1 - uz0)}

			// Outward normal = tPr x tTh (right-handed, theta goes +X -> +Z, so tPr(+Y) x tTh(-Z) -> +X?
			// Wait: cos(theta), sin(theta) at theta=0 is (+1,0,0), d/dtheta is (0,0,+1).
			// tPr = (0,1,0), tTh = (0,0,1) => tPr x tTh = (1,0,0) which is outward!
			nx := tPr.Y*tTh.Z - tPr.Z*tTh.Y
			ny := tPr.Z*tTh.X - tPr.X*tTh.Z
			nz := tPr.X*tTh.Y - tPr.Y*tTh.X
			n := math3d.Vec3{X: nx, Y: ny, Z: nz}
			if nx*nx+ny*ny+nz*nz < 1e-10 {
				n = math3d.Vec3{X: float32(math.Cos(theta)), Y: 0, Z: float32(math.Sin(theta))}
			}
			grid[ri][si] = b.addVertex(
				math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)},
				n,
				math3d.Vec2{X: float32(u), Y: v},
			)
		}
	}

	for ri := 0; ri < rings-1; ri++ {
		for si := 0; si < segs; si++ {
			v00 := grid[ri][si]
			v10 := grid[ri][si+1]
			v11 := grid[ri+1][si+1]
			v01 := grid[ri+1][si]
			// Winding: outward normal is tPr x tTh, so (v00, v01, v11, v10) faces outward.
			b.addQuad(v00, v01, v11, v10)
		}
	}

	// Bottom cap if open.
	if profile[0][0] > 1e-5 {
		y0 := float32(profile[0][1])
		nDown := math3d.Vec3{X: 0, Y: -1, Z: 0}
		center := b.addVertex(math3d.Vec3{X: float32(cx), Y: y0, Z: float32(cz)}, nDown, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			theta := float64(si) / float64(segs) * 2.0 * math.Pi
			px, py, pz := evalPt(0, theta)
			ring[si] = b.addVertex(math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, nDown,
				math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(theta)), Y: float32(0.5 + 0.5*math.Sin(theta))})
		}
		for si := 0; si < segs; si++ {
			b.addTri(center, ring[si], ring[si+1])
		}
	}

	// Top cap if open.
	if profile[rings-1][0] > 1e-5 {
		y1 := float32(profile[rings-1][1])
		nUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
		center := b.addVertex(math3d.Vec3{X: float32(cx), Y: y1, Z: float32(cz)}, nUp, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			theta := float64(si) / float64(segs) * 2.0 * math.Pi
			px, py, pz := evalPt(rings-1, theta)
			ring[si] = b.addVertex(math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, nUp,
				math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(theta)), Y: float32(0.5 + 0.5*math.Sin(theta))})
		}
		for si := 0; si < segs; si++ {
			b.addTri(center, ring[si+1], ring[si])
		}
	}
}

// addGridSurface adds a smooth parametric surface from a (nu+1) x (nv+1) grid of points.
func (b *mrybMeshBuilder) addGridSurface(pts [][]math3d.Vec3, flip bool) {
	nu := len(pts) - 1
	if nu < 1 {
		return
	}
	nv := len(pts[0]) - 1
	if nv < 1 {
		return
	}
	idxGrid := make([][]uint32, nu+1)
	for i := 0; i <= nu; i++ {
		idxGrid[i] = make([]uint32, nv+1)
		for j := 0; j <= nv; j++ {
			i0 := i - 1
			if i0 < 0 {
				i0 = 0
			}
			i1 := i + 1
			if i1 > nu {
				i1 = nu
			}
			j0 := j - 1
			if j0 < 0 {
				j0 = 0
			}
			j1 := j + 1
			if j1 > nv {
				j1 = nv
			}
			du := math3d.Vec3{
				X: pts[i1][j].X - pts[i0][j].X,
				Y: pts[i1][j].Y - pts[i0][j].Y,
				Z: pts[i1][j].Z - pts[i0][j].Z,
			}
			dv := math3d.Vec3{
				X: pts[i][j1].X - pts[i][j0].X,
				Y: pts[i][j1].Y - pts[i][j0].Y,
				Z: pts[i][j1].Z - pts[i][j0].Z,
			}
			n := math3d.Vec3{
				X: du.Y*dv.Z - du.Z*dv.Y,
				Y: du.Z*dv.X - du.X*dv.Z,
				Z: du.X*dv.Y - du.Y*dv.X,
			}
			if flip {
				n = math3d.Vec3{X: -n.X, Y: -n.Y, Z: -n.Z}
			}
			idxGrid[i][j] = b.addVertex(
				pts[i][j],
				n,
				math3d.Vec2{X: float32(i) / float32(nu), Y: float32(j) / float32(nv)},
			)
		}
	}
	for i := 0; i < nu; i++ {
		for j := 0; j < nv; j++ {
			v00 := idxGrid[i][j]
			v10 := idxGrid[i+1][j]
			v11 := idxGrid[i+1][j+1]
			v01 := idxGrid[i][j+1]
			if flip {
				b.addQuad(v00, v01, v11, v10)
			} else {
				b.addQuad(v00, v10, v11, v01)
			}
		}
	}
}

// addPillow appends a plump superellipsoid cushion rotated by tiltX and yawY.
func (b *mrybMeshBuilder) addPillow(cx, cy, cz, sx, sy, sz, tiltX, yawY float64, segU, segV int, rng *mrybRNG) {
	if segU < 6 {
		segU = 6
	}
	if segV < 4 {
		segV = 4
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ct, st := math.Cos(tiltX), math.Sin(tiltX)
	cyw, syw := math.Cos(yawY), math.Sin(yawY)
	phase := rng.rangeF(0, 2*math.Pi)

	pts := make([][]math3d.Vec3, segV+1)
	for iv := 0; iv <= segV; iv++ {
		pts[iv] = make([]math3d.Vec3, segU+1)
		phi := (float64(iv)/float64(segV) - 0.5) * math.Pi // -pi/2 .. +pi/2
		cPhi := math.Cos(phi)
		sPhi := math.Sin(phi)
		for iu := 0; iu <= segU; iu++ {
			theta := float64(iu) / float64(segU) * 2.0 * math.Pi
			cTh := math.Cos(theta)
			sTh := math.Sin(theta)

			// Superellipsoid shaping for pinched pillow seams & plump center.
			lx := mrybSignedPow(cPhi*cTh, 0.72) * hx
			lz := mrybSignedPow(cPhi*sTh, 0.72) * hz
			ly := mrybSignedPow(sPhi, 0.85) * hy

			// Slight center puff & seam pinch along perimeter.
			edgeFactor := math.Abs(cPhi)
			ly *= 1.0 - 0.14*edgeFactor*edgeFactor
			ly += 0.008 * sy * math.Sin(2.0*theta+phase) * cPhi

			// Rotate around X (tilt against headboard), then Y (yaw).
			ry := ly*ct - lz*st
			rz := ly*st + lz*ct
			rx := lx*cyw + rz*syw
			rz2 := -lx*syw + rz*cyw

			pts[iv][iu] = math3d.Vec3{
				X: float32(cx + rx),
				Y: float32(cy + ry),
				Z: float32(cz + rz2),
			}
		}
	}
	b.addGridSurface(pts, true)
}

// addBolster appends a horizontal cylindrical bolster pillow along X with gathered ends.
func (b *mrybMeshBuilder) addBolster(cx, cy, cz, length, radius float64, segU, segV int) {
	if segU < 8 {
		segU = 8
	}
	if segV < 6 {
		segV = 6
	}
	halfL := length * 0.5
	pts := make([][]math3d.Vec3, segV+1)
	for iv := 0; iv <= segV; iv++ {
		pts[iv] = make([]math3d.Vec3, segU+1)
		t := float64(iv)/float64(segV)*2.0 - 1.0 // -1 .. +1
		x := cx + t*halfL
		// Smooth rounded bolster caps.
		capProfile := math.Sqrt(math.Max(0, 1.0-math.Pow(math.Abs(t), 4.0)))
		r := radius * (0.12 + 0.88*capProfile)
		for iu := 0; iu <= segU; iu++ {
			theta := float64(iu) / float64(segU) * 2.0 * math.Pi
			py := cy + r*math.Sin(theta)
			pz := cz + r*math.Cos(theta)
			pts[iv][iu] = math3d.Vec3{X: float32(x), Y: float32(py), Z: float32(pz)}
		}
	}
	b.addGridSurface(pts, false)
}

// addMattress appends a rounded-edge tufted mattress resting on y0.
func (b *mrybMeshBuilder) addMattress(cx, y0, cz, sx, sy, sz float64, segU, segV int) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cy := y0 + hy
	pts := make([][]math3d.Vec3, segV+1)
	for iv := 0; iv <= segV; iv++ {
		pts[iv] = make([]math3d.Vec3, segU+1)
		phi := (float64(iv)/float64(segV) - 0.5) * math.Pi
		cPhi := math.Cos(phi)
		sPhi := math.Sin(phi)
		for iu := 0; iu <= segU; iu++ {
			theta := float64(iu) / float64(segU) * 2.0 * math.Pi
			cTh := math.Cos(theta)
			sTh := math.Sin(theta)

			// Rounded box via superellipsoid.
			lx := mrybSignedPow(cPhi*cTh, 0.30) * hx
			lz := mrybSignedPow(cPhi*sTh, 0.30) * hz
			ly := mrybSignedPow(sPhi, 0.32) * hy

			// Subtle button-tuft quilting on the top face.
			if sPhi > 0.35 {
				tuft := math.Sin(lx*7.5) * math.Sin(lz*7.5)
				ly += 0.006 * tuft * (sPhi - 0.35)
			}
			pts[iv][iu] = math3d.Vec3{
				X: float32(cx + lx),
				Y: float32(cy + ly),
				Z: float32(cz + lz),
			}
		}
	}
	b.addGridSurface(pts, false)
}

// addQuilt appends a thick draped velvet quilt over the lower half of the mattress,
// including a turned-back cuff along its upper edge and hanging side skirts.
func (b *mrybMeshBuilder) addQuilt(cx, yTop, cz, bedW, bedL, dropY float64, rng *mrybRNG) {
	zStart := cz - bedL*0.04
	zEnd := cz + bedL*0.51
	halfW := bedW*0.5 + 0.025
	thick := 0.032

	// Main draped blanket surface across X (left drop -> top -> right drop) and Z.
	segX, segZ := 20, 14
	phase := rng.rangeF(0, 2*math.Pi)
	pts := make([][]math3d.Vec3, segZ+1)
	for iz := 0; iz <= segZ; iz++ {
		pts[iz] = make([]math3d.Vec3, segX+1)
		tz := float64(iz) / float64(segZ)
		z := zStart + tz*(zEnd-zStart)
		// Foot overhang rounds down smoothly near tz -> 1.
		footDrop := 0.0
		if tz > 0.86 {
			u := (tz - 0.86) / 0.14
			footDrop = dropY * 0.72 * u * u
		}
		for ix := 0; ix <= segX; ix++ {
			tx := float64(ix)/float64(segX)*2.0 - 1.0 // -1 .. +1
			ax := math.Abs(tx)
			var x, y float64
			if ax <= 0.76 {
				x = cx + (tx/0.76)*halfW
				ripple := 0.012 * math.Sin(tx*9.0+phase) * math.Sin(tz*6.0)
				y = yTop + thick + ripple - footDrop
			} else {
				u := (ax - 0.76) / 0.24
				sign := 1.0
				if tx < 0 {
					sign = -1.0
				}
				fold := 0.018 * math.Sin(tz*12.0+phase) * u
				x = cx + sign*(halfW+0.025*math.Sin(u*math.Pi*0.5)+fold)
				y = yTop + thick - dropY*u - footDrop*0.35
			}
			pts[iz][ix] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
	}
	b.addGridSurface(pts, false)

	// Turned-back top cuff roll across the bed width.
	b.addBolster(cx, yTop+thick+0.028, zStart+0.05, bedW+0.04, 0.045, 10, 12)
}

// addTiedCurtain generates a lush pleated corner canopy curtain gathered toward
// the corner post at tieY and flaring toward both the cornice and bed skirt.
func (b *mrybMeshBuilder) addTiedCurtain(
	postX, postZ, yBot, yTop, tieY, dirX, dirZ, span float64,
	tattered bool, rng *mrybRNG,
) {
	segU, segV := 12, 16
	phase := rng.rangeF(0, 2*math.Pi)
	// Orthogonal outward vector for curtain pleat thickness.
	plen := math.Hypot(dirX, dirZ)
	if plen < 1e-6 {
		return
	}
	ux, uz := dirX/plen, dirZ/plen
	px, pz := -uz, ux

	pts := make([][]math3d.Vec3, segV+1)
	for iv := 0; iv <= segV; iv++ {
		pts[iv] = make([]math3d.Vec3, segU+1)
		tv := float64(iv) / float64(segV) // 0=bottom, 1=top
		y := yBot + tv*(yTop-yBot)

		// Pinched hourglass profile around tieY.
		tTie := (tieY - yBot) / math.Max(yTop-yBot, 1e-6)
		distTie := math.Abs(tv - tTie)
		widthFactor := 0.26 + 0.74*math.Pow(math.Min(1.0, distTie/math.Max(0.25, tTie)), 0.72)
		curSpan := span * widthFactor

		for iu := 0; iu <= segU; iu++ {
			tu := float64(iu) / float64(segU) // 0=post side, 1=free inner edge
			pleat := 0.032 * (0.4 + 0.6*widthFactor) * math.Sin(tu*5.0*math.Pi+phase)
			// Slight inward bow near the top and free drape near the bottom.
			yLocal := y
			if tattered && iv == 0 {
				yLocal += 0.14 * math.Abs(math.Sin(tu*9.0+phase))
			}
			wx := postX + ux*(0.05+tu*curSpan) + px*pleat
			wz := postZ + uz*(0.05+tu*curSpan) + pz*pleat
			pts[iv][iu] = math3d.Vec3{X: float32(wx), Y: float32(yLocal), Z: float32(wz)}
		}
	}
	b.addGridSurface(pts, false)
}

// addArchPanel builds a solid rounded or gothic pointed-arch headboard panel.
func (b *mrybMeshBuilder) addArchPanel(cx, yBase, z, width, rectH, archH, depth float64, pointed bool, segs int) {
	if segs < 6 {
		segs = 6
	}
	halfW := width * 0.5
	hz := depth * 0.5
	ySpring := yBase + rectH

	// Lower rectangular body.
	if rectH > 1e-4 {
		b.addBox(cx, yBase+rectH*0.5, z, width, rectH, depth)
	}

	// Upper arch profile points from left (-halfW) to right (+halfW).
	xs := make([]float64, segs+1)
	ys := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs) // 0..1
		u := t*2.0 - 1.0                // -1..+1
		xs[i] = cx + u*halfW
		if pointed {
			// Gothic ogive pointed arch.
			ys[i] = ySpring + archH*math.Pow(1.0-math.Abs(u), 0.72)
		} else {
			// Classical elliptical/rounded arch.
			ys[i] = ySpring + archH*math.Sqrt(math.Max(0, 1.0-u*u))
		}
	}

	// Front and back faces of arch + rim.
	zF, zB := float32(z+hz), float32(z-hz)
	nF := math3d.Vec3{X: 0, Y: 0, Z: 1}
	nB := math3d.Vec3{X: 0, Y: 0, Z: -1}
	cF := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(ySpring), Z: zF}, nF, math3d.Vec2{X: 0.5, Y: 0})
	cB := b.addVertex(math3d.Vec3{X: float32(cx), Y: float32(ySpring), Z: zB}, nB, math3d.Vec2{X: 0.5, Y: 0})

	frontRing := make([]uint32, segs+1)
	backRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float32(i) / float32(segs)
		v := float32((ys[i] - ySpring) / math.Max(archH, 1e-5))
		frontRing[i] = b.addVertex(math3d.Vec3{X: float32(xs[i]), Y: float32(ys[i]), Z: zF}, nF, math3d.Vec2{X: u, Y: v})
		backRing[i] = b.addVertex(math3d.Vec3{X: float32(xs[i]), Y: float32(ys[i]), Z: zB}, nB, math3d.Vec2{X: u, Y: v})
	}
	for i := 0; i < segs; i++ {
		// Front (+Z): going left-to-right across top means (cF, frontRing[i+1], frontRing[i]) is CCW facing +Z.
		b.addTri(cF, frontRing[i+1], frontRing[i])
		b.addTri(cB, backRing[i], backRing[i+1])

		// Top rim quad.
		dx := xs[i+1] - xs[i]
		dy := ys[i+1] - ys[i]
		nRim := math3d.Vec3{X: float32(-dy), Y: float32(dx), Z: 0}
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		r0 := b.addVertex(math3d.Vec3{X: float32(xs[i]), Y: float32(ys[i]), Z: zF}, nRim, math3d.Vec2{X: u0, Y: 0})
		r1 := b.addVertex(math3d.Vec3{X: float32(xs[i+1]), Y: float32(ys[i+1]), Z: zF}, nRim, math3d.Vec2{X: u1, Y: 0})
		r2 := b.addVertex(math3d.Vec3{X: float32(xs[i+1]), Y: float32(ys[i+1]), Z: zB}, nRim, math3d.Vec2{X: u1, Y: 1})
		r3 := b.addVertex(math3d.Vec3{X: float32(xs[i]), Y: float32(ys[i]), Z: zB}, nRim, math3d.Vec2{X: u0, Y: 1})
		b.addQuad(r0, r1, r2, r3)
	}
}

func mrybSignedPow(v, p float64) float64 {
	if v < 0 {
		return -math.Pow(-v, p)
	}
	return math.Pow(v, p)
}

// -----------------------------------------------------------------------------
// Shared furniture & architectural sub-assemblies
// -----------------------------------------------------------------------------

func mrybAddTurnedPost(bs *mrybBuilderSet, x, z, yBase, height, radius float64, style string) {
	// Square plinth base.
	plinthH := 0.22
	bs.frame.addSteppedBox(x, yBase, z, radius*2.7, plinthH, radius*2.7, 0.02)

	// Turned column shaft.
	yShaft0 := yBase + plinthH
	yShaft1 := yBase + height - 0.14
	shaftH := math.Max(0.4, yShaft1-yShaft0)

	profile := [][2]float64{
		{radius * 1.25, yShaft0},
		{radius * 1.05, yShaft0 + shaftH*0.04},
		{radius * 1.32, yShaft0 + shaftH*0.09},
		{radius * 0.92, yShaft0 + shaftH*0.14},
		{radius * 0.96, yShaft0 + shaftH*0.30},
		{radius * 1.00, yShaft0 + shaftH*0.50},
		{radius * 0.94, yShaft0 + shaftH*0.72},
		{radius * 0.86, yShaft0 + shaftH*0.86},
		{radius * 1.28, yShaft0 + shaftH*0.92},
		{radius * 1.05, yShaft0 + shaftH*0.96},
		{radius * 1.30, yShaft1},
	}

	lobes := 4
	lobeAmp := 0.12
	twist := 5.5
	switch style {
	case "gothic":
		lobes = 6
		lobeAmp = 0.09
		twist = 0.0 // Fluted gothic cluster column
	case "oriental":
		lobes = 0
		lobeAmp = 0.0
		twist = 0.0 // Smooth lacquered rosewood post
	case "baroque":
		lobes = 5
		lobeAmp = 0.15
		twist = 6.5 // Rich Solomonic spiral
	}
	bs.frame.addLathe(x, z, profile, 16, lobes, lobeAmp, twist)

	// Decorative gold/iron collar rings on the post.
	ringProfile := func(ry float64) [][2]float64 {
		return [][2]float64{
			{radius * 1.08, ry - 0.025},
			{radius * 1.32, ry},
			{radius * 1.08, ry + 0.025},
		}
	}
	bs.gold.addLathe(x, z, ringProfile(yShaft0+shaftH*0.11), 14, 0, 0, 0)
	bs.gold.addLathe(x, z, ringProfile(yShaft0+shaftH*0.90), 14, 0, 0, 0)

	// Capital block.
	bs.frame.addBox(x, yShaft1+0.07, z, radius*2.8, 0.14, radius*2.8)
}

func mrybAddFinial(b *mrybMeshBuilder, x, z, yBase, height, radius float64, gothic bool) {
	var profile [][2]float64
	if gothic {
		// Tall pointed wrought-iron spire finial.
		profile = [][2]float64{
			{radius * 1.15, yBase},
			{radius * 0.72, yBase + height*0.14},
			{radius * 1.10, yBase + height*0.26},
			{radius * 0.50, yBase + height*0.42},
			{radius * 0.34, yBase + height*0.68},
			{radius * 0.14, yBase + height*0.88},
			{0.002, yBase + height},
		}
	} else {
		// Classical turned urn/acorn royal finial.
		profile = [][2]float64{
			{radius * 1.10, yBase},
			{radius * 0.65, yBase + height*0.15},
			{radius * 1.15, yBase + height*0.38},
			{radius * 1.22, yBase + height*0.54},
			{radius * 0.80, yBase + height*0.74},
			{radius * 0.35, yBase + height*0.88},
			{0.002, yBase + height},
		}
	}
	b.addLathe(x, z, profile, 14, 0, 0, 0)
}

func mrybAddRoyalCrest(bs *mrybBuilderSet, cx, cy, cz, s float64) {
	// Gilded shield cartouche + radiating crown plumes.
	bs.gold.addBox(cx, cy, cz, 0.36*s, 0.28*s, 0.06*s)
	bs.gold.addArchPanel(cx, cy+0.06*s, cz, 0.38*s, 0.02*s, 0.18*s, 0.07*s, false, 10)
	// Crown spires.
	for i := -2; i <= 2; i++ {
		ox := float64(i) * 0.075 * s
		h := (0.18 - 0.025*math.Abs(float64(i))) * s
		mrybAddFinial(&bs.gold, cx+ox, cz, cy+0.16*s, h, 0.022*s, false)
	}
	// Side scroll volutes.
	bs.gold.addBox(cx-0.28*s, cy-0.02*s, cz, 0.18*s, 0.11*s, 0.05*s)
	bs.gold.addBox(cx+0.28*s, cy-0.02*s, cz, 0.18*s, 0.11*s, 0.05*s)
}

func mrybAddBedBaseAndBedding(bs *mrybBuilderSet, yBase, bedW, bedL float64, pillows int, rng *mrybRNG) (yMattressTop float64) {
	railY := yBase + 0.30
	railH := 0.24
	railThick := 0.08

	// Side and end rails with carved molding.
	bs.frame.addSteppedBox(-bedW*0.5-railThick*0.4, railY-railH*0.5, 0, railThick, railH, bedL+0.12, 0.018)
	bs.frame.addSteppedBox(bedW*0.5+railThick*0.4, railY-railH*0.5, 0, railThick, railH, bedL+0.12, 0.018)
	bs.frame.addSteppedBox(0, railY-railH*0.5, -bedL*0.5-railThick*0.4, bedW+0.16, railH, railThick, 0.018)
	bs.frame.addSteppedBox(0, railY-railH*0.5, bedL*0.5+railThick*0.4, bedW+0.16, railH, railThick, 0.018)

	// Gilded rail trim strips.
	bs.gold.addBox(-bedW*0.5-railThick*0.92, railY, 0, 0.018, 0.032, bedL-0.04)
	bs.gold.addBox(bedW*0.5+railThick*0.92, railY, 0, 0.018, 0.032, bedL-0.04)
	bs.gold.addBox(0, railY, bedL*0.5+railThick*0.92, bedW-0.04, 0.032, 0.018)

	// Platform box-spring deck.
	bs.frame.addBox(0, railY-0.02, 0, bedW-0.02, 0.10, bedL-0.02)

	// Plush tufted linen mattress.
	mattH := 0.28
	mattY0 := railY + 0.03
	bs.linen.addMattress(0, mattY0, 0, bedW-0.04, mattH, bedL-0.04, 24, 14)
	yMattressTop = mattY0 + mattH

	// Folded velvet quilt blanket draped over lower mattress.
	bs.velvet.addQuilt(0, yMattressTop-0.01, 0, bedW-0.02, bedL-0.02, 0.24, rng)

	// Plump pillows and bolsters (2..6).
	mrybAddPillows(bs, yMattressTop, bedW, bedL, pillows, rng)
	return yMattressTop
}

func mrybAddPillows(bs *mrybBuilderSet, yTop, bedW, bedL float64, count int, rng *mrybRNG) {
	zHead := -bedL*0.5 + 0.24
	// Back row: 2 large king euro pillows leaning against the headboard.
	bs.linen.addPillow(-bedW*0.24, yTop+0.17, zHead, 0.68, 0.18, 0.44, 0.92, 0.05+rng.rangeF(-0.04, 0.04), 16, 10, rng)
	bs.linen.addPillow(bedW*0.24, yTop+0.17, zHead, 0.68, 0.18, 0.44, 0.92, -0.05+rng.rangeF(-0.04, 0.04), 16, 10, rng)

	if count == 2 {
		return
	}
	if count == 3 {
		// Central velvet bolster in front of the pair.
		bs.velvet.addBolster(0, yTop+0.10, zHead+0.28, 0.72, 0.10, 14, 14)
		return
	}

	// Front pair of plush sleeping pillows (count >= 4).
	bs.linen.addPillow(-bedW*0.23, yTop+0.12, zHead+0.22, 0.60, 0.15, 0.38, 0.48, -0.06+rng.rangeF(-0.04, 0.04), 14, 10, rng)
	bs.linen.addPillow(bedW*0.23, yTop+0.12, zHead+0.22, 0.60, 0.15, 0.38, 0.48, 0.06+rng.rangeF(-0.04, 0.04), 14, 10, rng)

	if count >= 5 {
		// Center accent velvet cushion or bolster.
		bs.velvet.addBolster(0, yTop+0.095, zHead+0.42, 0.66, 0.095, 14, 14)
	}
	if count >= 6 {
		// Twin tufted gold-accented side throw pillows.
		bs.velvet.addPillow(-bedW*0.34, yTop+0.11, zHead+0.39, 0.34, 0.13, 0.32, 0.35, 0.28+rng.rangeF(-0.05, 0.05), 12, 8, rng)
		bs.velvet.addPillow(bedW*0.34, yTop+0.11, zHead+0.39, 0.34, 0.13, 0.32, 0.35, -0.28+rng.rangeF(-0.05, 0.05), 12, 8, rng)
	}
}

func mrybAddCanopyCurtains(bs *mrybBuilderSet, postX, postZ, yBot, yTop, tieY float64, tattered bool, rng *mrybRNG) {
	corners := [4][2]float64{
		{-postX, -postZ},
		{postX, -postZ},
		{-postX, postZ},
		{postX, postZ},
	}
	for _, c := range corners {
		sx := -1.0
		if c[0] < 0 {
			sx = 1.0
		}
		sz := -1.0
		if c[1] < 0 {
			sz = 1.0
		}
		// Two perpendicular curtain panels meeting at each corner post.
		bs.velvet.addTiedCurtain(c[0], c[1], yBot, yTop, tieY, sx, 0, 0.62, tattered, rng)
		bs.velvet.addTiedCurtain(c[0], c[1], yBot, yTop, tieY, 0, sz, 0.68, tattered, rng)

		// Gold tie-back cord ring & tassel around the gathered waist.
		tieProf := [][2]float64{
			{0.10, tieY - 0.03},
			{0.13, tieY},
			{0.10, tieY + 0.03},
		}
		bs.gold.addLathe(c[0]+sx*0.09, c[1]+sz*0.09, tieProf, 12, 0, 0, 0)
	}
}

func mrybAddTesterCornice(bs *mrybBuilderSet, postX, postZ, yCornice float64, ornate bool) {
	w := postX*2 + 0.24
	l := postZ*2 + 0.24
	beamH := 0.16
	beamT := 0.12

	// Perimeter tester beams.
	bs.frame.addSteppedBox(0, yCornice, -postZ, w, beamH, beamT, 0.025)
	bs.frame.addSteppedBox(0, yCornice, postZ, w, beamH, beamT, 0.025)
	bs.frame.addSteppedBox(-postX, yCornice, 0, beamT, beamH, l, 0.025)
	bs.frame.addSteppedBox(postX, yCornice, 0, beamT, beamH, l, 0.025)

	// Gilded cornice molding frieze along all four sides.
	bs.gold.addBox(0, yCornice+beamH*0.72, -postZ-beamT*0.58, w+0.08, 0.045, 0.03)
	bs.gold.addBox(0, yCornice+beamH*0.72, postZ+beamT*0.58, w+0.08, 0.045, 0.03)
	bs.gold.addBox(-postX-beamT*0.58, yCornice+beamH*0.72, 0, 0.03, 0.045, l+0.08)
	bs.gold.addBox(postX+beamT*0.58, yCornice+beamH*0.72, 0, 0.03, 0.045, l+0.08)

	// Overhead canopy cloth ceiling panel.
	bs.velvet.addBox(0, yCornice+beamH*0.55, 0, postX*2-0.06, 0.04, postZ*2-0.06)

	// Hanging scalloped velvet pelmet valance under the cornice.
	valH := 0.14
	valY := yCornice - valH*0.48
	bs.velvet.addBox(0, valY, -postZ+0.05, postX*2-0.12, valH, 0.025)
	bs.velvet.addBox(0, valY, postZ-0.05, postX*2-0.12, valH, 0.025)
	bs.velvet.addBox(-postX+0.05, valY, 0, 0.025, valH, postZ*2-0.12)
	bs.velvet.addBox(postX-0.05, valY, 0, 0.025, valH, postZ*2-0.12)

	if ornate {
		// Central gilded pediment cartouche on the front and side cornices.
		mrybAddRoyalCrest(bs, 0, yCornice+beamH+0.12, postZ+0.07, 0.95)
		mrybAddRoyalCrest(bs, -postX-0.07, yCornice+beamH+0.10, 0, 0.72)
		mrybAddRoyalCrest(bs, postX+0.07, yCornice+beamH+0.10, 0, 0.72)
	}
}

func mrybAddDais(bs *mrybBuilderSet, bedW, bedL float64) float64 {
	stepH := 0.15
	// Lower step.
	w1, l1 := bedW+1.85, bedL+1.45
	bs.frame.addBox(0, stepH*0.5, 0.08, w1, stepH, l1)
	bs.carpet.addBox(0, stepH+0.012, 0.08, w1-0.08, 0.024, l1-0.08)
	bs.gold.addBox(0, stepH, 0.08+l1*0.5, w1+0.02, 0.022, 0.028)

	// Upper step.
	w2, l2 := bedW+1.30, bedL+0.92
	bs.frame.addBox(0, stepH*1.5, -0.02, w2, stepH, l2)
	bs.carpet.addBox(0, stepH*2+0.012, -0.02, w2-0.08, 0.024, l2-0.08)
	bs.gold.addBox(0, stepH*2, -0.02+l2*0.5, w2+0.02, 0.022, 0.028)

	// Front carpet stair runner descending over the front steps.
	runnerW := bedW * 0.62
	bs.carpet.addBox(0, stepH*1.5+0.01, -0.02+l2*0.5+0.01, runnerW, stepH, 0.03)
	bs.carpet.addBox(0, stepH*0.5+0.01, 0.08+l1*0.5+0.01, runnerW, stepH, 0.03)

	return stepH*2 + 0.024
}

func mrybAddNightstand(bs *mrybBuilderSet, cx, yBase, cz float64) {
	w, h, d := 0.50, 0.58, 0.44
	// Short corner legs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chest.addBox(cx+sx*(w*0.42), yBase+0.05, cz+sz*(d*0.40), 0.06, 0.10, 0.06)
		}
	}
	// Cabinet body & molded top.
	bs.chest.addSteppedBox(cx, yBase+0.10, cz, w, h-0.10, d, 0.025)
	// Two drawer fronts + gold pulls.
	for _, dy := range []float64{0.23, 0.43} {
		bs.frame.addBox(cx, yBase+dy, cz+d*0.5+0.01, w*0.80, 0.15, 0.02)
		bs.gold.addBox(cx, yBase+dy, cz+d*0.5+0.032, 0.09, 0.024, 0.024)
	}
}

func mrybAddFootChest(bs *mrybBuilderSet, cx, yBase, cz, width float64) {
	h, d := 0.46, 0.44
	// Feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chest.addBox(cx+sx*(width*0.44), yBase+0.035, cz+sz*(d*0.40), 0.08, 0.07, 0.08)
		}
	}
	// Main chest box.
	bs.chest.addSteppedBox(cx, yBase+0.07, cz, width, h-0.14, d, 0.02)
	// Slightly domed lid.
	bs.chest.addBox(cx, yBase+h-0.04, cz, width+0.04, 0.06, d+0.04)
	bs.velvet.addBox(cx, yBase+h+0.005, cz, width-0.06, 0.035, d-0.06)
	// Brass straps & clasp lock.
	for _, sx := range []float64{-0.36, 0.36} {
		bs.gold.addBox(cx+sx*width, yBase+h*0.52, cz+d*0.51, 0.04, h*0.76, 0.018)
	}
	bs.gold.addBox(cx, yBase+h-0.07, cz+d*0.52, 0.10, 0.08, 0.025)
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

func mrybBuildFourPoster(bs *mrybBuilderSet, opts mrybOptions, yBase float64, rng *mrybRNG) {
	bedW, bedL := 2.04, 2.24
	postX, postZ := bedW*0.5+0.09, bedL*0.5+0.09
	postH := 2.48

	mrybAddBedBaseAndBedding(bs, yBase, bedW, bedL, opts.Pillows, rng)

	// Four spiral turned corner columns + gilded urn finials.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mrybAddTurnedPost(bs, sx*postX, sz*postZ, yBase, postH, 0.058, "fourposter")
			mrybAddFinial(&bs.gold, sx*postX, sz*postZ, yBase+postH+0.16, 0.24, 0.055, false)
		}
	}

	// Tall carved paneled headboard + gilded royal crest.
	bs.frame.addArchPanel(0, yBase+0.34, -postZ, bedW+0.06, 0.92, 0.42, 0.09, false, 16)
	bs.velvet.addArchPanel(0, yBase+0.48, -postZ+0.04, bedW-0.22, 0.72, 0.30, 0.04, false, 14)
	mrybAddRoyalCrest(bs, 0, yBase+1.68, -postZ+0.05, 1.15)

	// Carved low footboard with raised balusters.
	bs.frame.addSteppedBox(0, yBase+0.30, postZ, bedW+0.04, 0.46, 0.08, 0.02)
	bs.gold.addBox(0, yBase+0.55, postZ+0.045, bedW-0.24, 0.035, 0.02)

	// Tester canopy cornice.
	mrybAddTesterCornice(bs, postX, postZ, yBase+postH, true)

	if opts.Curtains {
		mrybAddCanopyCurtains(bs, postX, postZ, yBase+0.10, yBase+postH-0.02, yBase+1.18, false, rng)
	}
}

func mrybBuildBaroque(bs *mrybBuilderSet, opts mrybOptions, yBase float64, rng *mrybRNG) {
	bedW, bedL := 2.12, 2.28
	postX, postZ := bedW*0.5+0.10, bedL*0.5+0.10
	postH := 2.62

	mrybAddBedBaseAndBedding(bs, yBase, bedW, bedL, opts.Pillows, rng)

	// Opulent Solomonic spiral posts with tall gilded crowns.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mrybAddTurnedPost(bs, sx*postX, sz*postZ, yBase, postH, 0.062, "baroque")
			mrybAddFinial(&bs.gold, sx*postX, sz*postZ, yBase+postH+0.18, 0.30, 0.064, false)
		}
	}

	// Ornate gilded double-arched Baroque headboard with plush brocade backing.
	bs.frame.addArchPanel(0, yBase+0.36, -postZ, bedW+0.08, 1.05, 0.56, 0.10, false, 18)
	bs.velvet.addArchPanel(0, yBase+0.48, -postZ+0.045, bedW-0.18, 0.88, 0.44, 0.045, false, 16)
	mrybAddRoyalCrest(bs, 0, yBase+1.96, -postZ+0.06, 1.40)

	// Gilded scalloped footboard.
	bs.frame.addArchPanel(0, yBase+0.30, postZ, bedW+0.06, 0.36, 0.20, 0.085, false, 14)
	bs.gold.addArchPanel(0, yBase+0.34, postZ+0.04, bedW-0.28, 0.24, 0.14, 0.025, false, 12)

	// Tester cornice + grand central domed crown baldachin.
	mrybAddTesterCornice(bs, postX, postZ, yBase+postH, true)

	// Crown baldachin dome rising above the tester canopy.
	crownY := yBase + postH + 0.16
	crownProf := [][2]float64{
		{0.62, crownY},
		{0.56, crownY + 0.14},
		{0.44, crownY + 0.30},
		{0.24, crownY + 0.44},
		{0.10, crownY + 0.52},
		{0.002, crownY + 0.58},
	}
	bs.gold.addLathe(0, 0, crownProf, 18, 8, 0.08, 0.0)
	mrybAddFinial(&bs.gold, 0, 0, crownY+0.54, 0.26, 0.055, false)

	// Sweeping gilded baldachin ribs from each corner to the central crown.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for step := 0; step < 5; step++ {
				t := (float64(step) + 0.5) / 5.0
				rx := sx * postX * (1.0 - t)
				rz := sz * postZ * (1.0 - t)
				ry := crownY + 0.42*math.Sin(t*math.Pi*0.5)
				bs.gold.addBox(rx, ry, rz, 0.08, 0.07, 0.08)
			}
		}
	}

	if opts.Curtains {
		mrybAddCanopyCurtains(bs, postX, postZ, yBase+0.08, yBase+postH-0.02, yBase+1.24, false, rng)
	}
}

func mrybBuildGothic(bs *mrybBuilderSet, opts mrybOptions, yBase float64, rng *mrybRNG) {
	bedW, bedL := 2.02, 2.26
	postX, postZ := bedW*0.5+0.09, bedL*0.5+0.09
	postH := 2.74

	mrybAddBedBaseAndBedding(bs, yBase, bedW, bedL, opts.Pillows, rng)

	// Tall fluted dark-walnut gothic cluster columns + wrought-iron spire finials.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mrybAddTurnedPost(bs, sx*postX, sz*postZ, yBase, postH, 0.060, "gothic")
			mrybAddFinial(&bs.gold, sx*postX, sz*postZ, yBase+postH+0.16, 0.36, 0.052, true)
		}
	}

	// Pointed-arch cathedral headboard with recessed lancet tracery ribs.
	bs.frame.addArchPanel(0, yBase+0.34, -postZ, bedW+0.06, 1.02, 0.72, 0.095, true, 16)
	bs.velvet.addArchPanel(0, yBase+0.48, -postZ+0.042, bedW-0.28, 0.78, 0.54, 0.035, true, 14)
	for _, ox := range []float64{-0.52, 0, 0.52} {
		bs.gold.addBox(ox, yBase+1.16, -postZ+0.06, 0.032, 1.10, 0.025)
	}
	mrybAddFinial(&bs.gold, 0, -postZ, yBase+2.06, 0.28, 0.042, true)

	// Pointed gothic footboard.
	bs.frame.addArchPanel(0, yBase+0.30, postZ, bedW+0.04, 0.36, 0.30, 0.08, true, 14)
	bs.gold.addBox(0, yBase+0.64, postZ+0.048, bedW-0.36, 0.03, 0.02)

	// Canopy tester + pointed gothic gable pelmets on front and back.
	mrybAddTesterCornice(bs, postX, postZ, yBase+postH, false)
	bs.frame.addArchPanel(0, yBase+postH+0.14, postZ, bedW+0.12, 0.04, 0.38, 0.08, true, 14)
	bs.frame.addArchPanel(0, yBase+postH+0.14, -postZ, bedW+0.12, 0.04, 0.38, 0.08, true, 14)
	mrybAddFinial(&bs.gold, 0, postZ, yBase+postH+0.54, 0.24, 0.036, true)

	if opts.Curtains {
		mrybAddCanopyCurtains(bs, postX, postZ, yBase+0.08, yBase+postH-0.02, yBase+1.26, true, rng)
	}
}

func mrybBuildOriental(bs *mrybBuilderSet, opts mrybOptions, yBase float64, rng *mrybRNG) {
	bedW, bedL := 2.08, 2.22
	postX, postZ := bedW*0.5+0.10, bedL*0.5+0.10
	postH := 2.42

	mrybAddBedBaseAndBedding(bs, yBase, bedW, bedL, opts.Pillows, rng)

	// Smooth lacquered rosewood four-poster columns + gilded pagoda caps.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mrybAddTurnedPost(bs, sx*postX, sz*postZ, yBase, postH, 0.054, "oriental")
			mrybAddFinial(&bs.gold, sx*postX, sz*postZ, yBase+postH+0.16, 0.18, 0.050, false)
		}
	}

	// Carved rosewood lattice headboard screen.
	bs.frame.addSteppedBox(0, yBase+0.34, -postZ, bedW+0.08, 1.38, 0.075, 0.02)
	// Geometric lattice fretwork grid on headboard.
	for i := -3; i <= 3; i++ {
		bs.gold.addBox(float64(i)*0.27, yBase+1.06, -postZ+0.044, 0.022, 1.12, 0.018)
	}
	for j := 0; j < 4; j++ {
		bs.gold.addBox(0, yBase+0.64+float64(j)*0.28, -postZ+0.044, bedW-0.18, 0.022, 0.018)
	}

	// Side low carved lattice railings along the head half of the alcove.
	for _, sx := range []float64{-1, 1} {
		bs.frame.addBox(sx*postX, yBase+0.78, -bedL*0.24, 0.055, 0.54, bedL*0.46)
		bs.gold.addBox(sx*postX, yBase+0.78, -bedL*0.24, 0.068, 0.024, bedL*0.42)
	}

	// Signature front moon-gate circular lattice archway framing the bed entry.
	moonY := yBase + 1.38
	moonR := 0.88
	segs := 24
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		am := 0.5 * (a0 + a1)
		mx := moonR * math.Cos(am)
		my := moonY + moonR*math.Sin(am)
		if my < yBase+0.44 || my > yBase+postH-0.02 {
			continue
		}
		segLen := 2.0*moonR*math.Sin(math.Pi/float64(segs)) + 0.03
		bs.frame.addBox(mx, my, postZ, segLen, 0.09, 0.075)
		bs.gold.addBox(mx, my, postZ+0.042, segLen*0.85, 0.026, 0.016)
	}
	// Upper spandrel lattice bars connecting moon-gate corners to posts.
	for _, sx := range []float64{-1, 1} {
		bs.frame.addBox(sx*(postX-0.22), yBase+postH-0.24, postZ, 0.42, 0.34, 0.06)
		bs.gold.addBox(sx*(postX-0.22), yBase+postH-0.24, postZ+0.035, 0.30, 0.024, 0.016)
	}

	// Lacquered tester canopy with upturned eaves trim.
	mrybAddTesterCornice(bs, postX, postZ, yBase+postH, false)
	bs.gold.addBox(0, yBase+postH+0.20, 0, postX*2+0.36, 0.04, postZ*2+0.36)

	if opts.Curtains {
		mrybAddCanopyCurtains(bs, postX, postZ, yBase+0.12, yBase+postH-0.02, yBase+1.16, false, rng)
	}
}

func mrybBuildNoble(bs *mrybBuilderSet, opts mrybOptions, yBase float64, rng *mrybRNG) {
	bedW, bedL := 2.00, 2.20
	postX, postZ := bedW*0.5+0.08, bedL*0.5+0.08

	mrybAddBedBaseAndBedding(bs, yBase, bedW, bedL, opts.Pillows, rng)

	// Tall carved mahogany headboard posts + shorter footboard posts (no full tester unless curtains requested).
	headPostH := 1.78
	footPostH := 1.02
	if opts.Curtains {
		headPostH = 2.38
		footPostH = 2.38
	}
	for _, sx := range []float64{-1, 1} {
		mrybAddTurnedPost(bs, sx*postX, -postZ, yBase, headPostH, 0.056, "fourposter")
		mrybAddFinial(&bs.gold, sx*postX, -postZ, yBase+headPostH+0.15, 0.22, 0.052, false)

		mrybAddTurnedPost(bs, sx*postX, postZ, yBase, footPostH, 0.052, "fourposter")
		mrybAddFinial(&bs.gold, sx*postX, postZ, yBase+footPostH+0.15, 0.18, 0.048, false)
	}

	// Tall arched carved headboard + upholstered velvet center panel + crest.
	bs.frame.addArchPanel(0, yBase+0.34, -postZ, bedW+0.06, 0.94, 0.44, 0.09, false, 16)
	bs.velvet.addArchPanel(0, yBase+0.46, -postZ+0.042, bedW-0.24, 0.74, 0.32, 0.04, false, 14)
	mrybAddRoyalCrest(bs, 0, yBase+1.72, -postZ+0.05, 1.05)

	// Carved manor footboard.
	bs.frame.addArchPanel(0, yBase+0.30, postZ, bedW+0.04, 0.38, 0.18, 0.08, false, 14)
	bs.gold.addBox(0, yBase+0.54, postZ+0.045, bedW-0.26, 0.032, 0.02)

	// Signature carved mahogany foot-chest placed cleanly at the foot of the bed.
	mrybAddFootChest(bs, 0, yBase, postZ+0.38, bedW*0.72)

	if opts.Curtains {
		mrybAddTesterCornice(bs, postX, postZ, yBase+headPostH, false)
		mrybAddCanopyCurtains(bs, postX, postZ, yBase+0.10, yBase+headPostH-0.02, yBase+1.16, false, rng)
	}
}

func mrybBuildDais(bs *mrybBuilderSet, opts mrybOptions, yBase float64, rng *mrybRNG) {
	// Grand royal four-poster canopy bed with twin matching nightstands flanking the headboard.
	mrybBuildFourPoster(bs, opts, yBase, rng)
	mrybAddNightstand(bs, -1.46, yBase, -0.94)
	mrybAddNightstand(bs, 1.46, yBase, -0.94)
}

// -----------------------------------------------------------------------------
// Material palette & GLB export
// -----------------------------------------------------------------------------

type mrybMatSlot struct {
	name        string
	builder     *mrybMeshBuilder
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	doubleSided bool
}

func mrybMaterialSlots(bs *mrybBuilderSet, opts mrybOptions) []mrybMatSlot {
	// Frame wood palette by preset (linear sRGB approximations).
	frameColor := math3d.Vec4{X: 0.12, Y: 0.065, Z: 0.035, W: 1.0} // Dark carved oak
	frameRough := float32(0.56)
	frameMetal := float32(0.04)

	goldColor := math3d.Vec4{X: 0.80, Y: 0.61, Z: 0.19, W: 1.0} // Burnished gold leaf
	goldRough := float32(0.26)
	goldMetal := float32(0.88)

	switch opts.Preset {
	case "baroque":
		frameColor = math3d.Vec4{X: 0.78, Y: 0.72, Z: 0.60, W: 1.0} // Cream-gilded palace lacquer
		frameRough = 0.34
		frameMetal = 0.10
	case "gothic":
		frameColor = math3d.Vec4{X: 0.065, Y: 0.042, Z: 0.036, W: 1.0} // Charred dark walnut
		frameRough = 0.64
		goldColor = math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.16, W: 1.0} // Darkened wrought iron
		goldRough = 0.42
		goldMetal = 0.84
	case "oriental":
		frameColor = math3d.Vec4{X: 0.24, Y: 0.055, Z: 0.042, W: 1.0} // Lacquered rosewood
		frameRough = 0.28
		frameMetal = 0.06
	case "noble":
		frameColor = math3d.Vec4{X: 0.18, Y: 0.072, Z: 0.042, W: 1.0} // Carved mahogany
		frameRough = 0.46
	}

	// Velvet & carpet color palette driven by -color.
	velvetColor := math3d.Vec4{X: 0.42, Y: 0.045, Z: 0.065, W: 1.0} // Crimson
	carpetColor := math3d.Vec4{X: 0.32, Y: 0.038, Z: 0.052, W: 1.0}
	switch opts.Color {
	case "royal":
		velvetColor = math3d.Vec4{X: 0.055, Y: 0.11, Z: 0.38, W: 1.0} // Royal sapphire
		carpetColor = math3d.Vec4{X: 0.042, Y: 0.085, Z: 0.28, W: 1.0}
	case "emerald":
		velvetColor = math3d.Vec4{X: 0.042, Y: 0.24, Z: 0.12, W: 1.0} // Deep emerald
		carpetColor = math3d.Vec4{X: 0.032, Y: 0.18, Z: 0.09, W: 1.0}
	case "ivory":
		velvetColor = math3d.Vec4{X: 0.78, Y: 0.72, Z: 0.60, W: 1.0} // Champagne ivory silk
		carpetColor = math3d.Vec4{X: 0.54, Y: 0.46, Z: 0.36, W: 1.0}
	case "gothic":
		velvetColor = math3d.Vec4{X: 0.19, Y: 0.025, Z: 0.048, W: 1.0} // Deep burgundy/vampire velvet
		carpetColor = math3d.Vec4{X: 0.11, Y: 0.022, Z: 0.035, W: 1.0}
	}

	linenColor := math3d.Vec4{X: 0.86, Y: 0.83, Z: 0.76, W: 1.0}
	if opts.Color == "gothic" {
		linenColor = math3d.Vec4{X: 0.68, Y: 0.64, Z: 0.60, W: 1.0}
	}

	chestColor := math3d.Vec4{X: 0.16, Y: 0.08, Z: 0.045, W: 1.0}

	return []mrybMatSlot{
		{name: "frame_wood", builder: &bs.frame, color: frameColor, roughness: frameRough, metallic: frameMetal},
		{name: "velvet_fabric", builder: &bs.velvet, color: velvetColor, roughness: 0.82, metallic: 0.02, doubleSided: true},
		{name: "linen_bedding", builder: &bs.linen, color: linenColor, roughness: 0.86, metallic: 0.0},
		{name: "gold_trim", builder: &bs.gold, color: goldColor, roughness: goldRough, metallic: goldMetal},
		{name: "dais_carpet", builder: &bs.carpet, color: carpetColor, roughness: 0.90, metallic: 0.0},
		{name: "chest_accent", builder: &bs.chest, color: chestColor, roughness: 0.52, metallic: 0.06},
	}
}

func mrybBuildScene(opts mrybOptions) (*scenemodel.Built, mrybReport, error) {
	rng := mrybNewRNG(opts.Seed)
	var bs mrybBuilderSet

	yBase := 0.0
	if opts.Dais {
		yBase = mrybAddDais(&bs, 2.08, 2.26)
	}

	switch opts.Preset {
	case "fourposter":
		mrybBuildFourPoster(&bs, opts, yBase, rng)
	case "baroque":
		mrybBuildBaroque(&bs, opts, yBase, rng)
	case "gothic":
		mrybBuildGothic(&bs, opts, yBase, rng)
	case "oriental":
		mrybBuildOriental(&bs, opts, yBase, rng)
	case "noble":
		mrybBuildNoble(&bs, opts, yBase, rng)
	case "dais":
		mrybBuildDais(&bs, opts, yBase, rng)
	default:
		return nil, mrybReport{}, fmt.Errorf("gen mesh canopybed: unsupported style %q", opts.Preset)
	}

	// Apply uniform scale.
	if math.Abs(opts.Scale-1.0) > 1e-9 {
		sc := float32(opts.Scale)
		for _, b := range bs.all() {
			for i := range b.pos {
				b.pos[i].X *= sc
				b.pos[i].Y *= sc
				b.pos[i].Z *= sc
			}
		}
	}

	// Ground cleanly at Y = 0.
	minY := math.Inf(1)
	for _, b := range bs.all() {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		dy := float32(-minY)
		for _, b := range bs.all() {
			for i := range b.pos {
				b.pos[i].Y += dy
			}
		}
	}

	slots := mrybMaterialSlots(&bs, opts)
	var (
		parts      []scenemodel.Part
		usedMats   []string
		totalVerts int
		totalTris  int
		bMin       = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		bMax       = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			DoubleSided: sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mrybReport{}, fmt.Errorf("gen mesh canopybed: style %q produced no geometry", opts.Preset)
	}

	nodeName := "royalbed_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrybReport{}, fmt.Errorf("gen mesh canopybed: build scene graph: %w", err)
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

	rep := mrybReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Curtains:  opts.Curtains,
		Pillows:   opts.Pillows,
		Dais:      opts.Dais,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: usedMats,
		BoundsMin: mrybCleanVec3(bMin),
		BoundsMax: mrybCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrybWriteGLB(outPath string, opts mrybOptions) (mrybReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrybReport{}, errors.New("gen mesh canopybed: output path is required")
	}
	built, rep, err := mrybBuildScene(opts)
	if err != nil {
		return mrybReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrybReport{}, fmt.Errorf("gen mesh canopybed: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrybReport{}, fmt.Errorf("gen mesh canopybed: mkdir: %w", err)
	}
	if err := mrybWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrybReport{}, fmt.Errorf("gen mesh canopybed: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrybWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcanopybed-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func mrybCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}
