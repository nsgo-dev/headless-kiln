package meshcan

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcndDefaultPreset = "table"
	mcndDefaultScale  = 1.0
	mcndDefaultArms   = 5
	mcndDefaultLit    = true
	mcndDefaultDrips  = true
	mcndDefaultFinish = "brass"
	mcndDefaultSeed   = int64(1)
)

var MeshcandelabraCommand = &clikit.Command{
	Name:    "meshcandelabra",
	Summary: "Generate procedural candelabra, floor candlestand, gothic sconce, menorah, melted-wax candle cluster, and standing baluster candelabra GLBs",
	Define:  mcndDefine,
}

type mcndOptions struct {
	Preset string  `json:"preset"`
	Scale  float64 `json:"scale"`
	Arms   int     `json:"arms"`
	Lit    bool    `json:"lit"`
	Drips  bool    `json:"drips"`
	Finish string  `json:"finish"`
	Seed   int64   `json:"seed"`
}

type mcndReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Arms      int        `json:"arms"`
	Lit       bool       `json:"lit"`
	Drips     bool       `json:"drips"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcndResult struct {
	clikit.Result
	mcndReport
}

func mcndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		arms    int
		lit     bool
		drips   bool
		finish  string
		seed    int64
		asJSON  bool

		radius      float64
		drop        float64
		frameColor  string
		candleColor string
		glowColor   string
	)
	bal := authormeshbook.DefaultMeshChandelierOptions()

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcndDefaultPreset, "candelabra `style`: table, floor, gothic, wall, menorah, melted, or baluster, the standing candelabra with a pedestal base, baluster stem and S-curved branches")
	fs.Float64Var(&scale, "scale", mcndDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&arms, "arms", mcndDefaultArms, "number of candle `arms` (3, 5, or 7; 4..16 and default 8 with -style baluster)")
	fs.BoolVar(&lit, "lit", mcndDefaultLit, "include emissive teardrop candle flames")
	fs.BoolVar(&drips, "drips", mcndDefaultDrips, "include melted wax drip ridges")
	fs.StringVar(&finish, "finish", mcndDefaultFinish, "metal `finish`: brass, silver, iron, gilded, or weathered")
	fs.Int64Var(&seed, "seed", mcndDefaultSeed, "deterministic PRNG `seed` for candle height and wax drip variation")
	fs.Float64Var(&radius, "radius", bal.Radius, "branch `radius` in metres with -style baluster (> 0)")
	fs.Float64Var(&drop, "drop", bal.Drop, "standing `height` in metres with -style baluster (> 0)")
	fs.StringVar(&frameColor, "frame-color", bal.FrameColor, "frame sRGB `#RRGGBB` base color with -style baluster (empty uses #c49e52)")
	fs.StringVar(&candleColor, "candle-color", bal.CandleColor, "wax candle sRGB `#RRGGBB` base color with -style baluster")
	fs.StringVar(&glowColor, "glow-color", bal.GlowColor, "emissive flame sRGB `#RRGGBB` glow color with -style baluster")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh candelabra takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh candelabra needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if presetNorm == mcndBalusterPreset {
			return mcndRunBaluster(a, set, mcndBalusterArgs{radius: radius, drop: drop, arms: arms, lit: lit, frameColor: frameColor, candleColor: candleColor, glowColor: glowColor, seed: seed, out: outPath, asJSON: asJSON})
		}
		for _, name := range []string{"radius", "drop", "frame-color", "candle-color", "glow-color"} {
			if set[name] {
				return clikit.Usagef("-%s applies only to -style %s", name, mcndBalusterPreset)
			}
		}
		switch presetNorm {
		case "table", "floor", "gothic", "wall", "menorah", "melted":
		default:
			return clikit.Usagef("-style must be table, floor, gothic, wall, menorah, melted, or baluster, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		switch arms {
		case 3, 5, 7:
		default:
			return clikit.Usagef("-arms must be 3, 5, or 7, got %d", arms)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		switch finishNorm {
		case "brass", "silver", "iron", "gilded", "weathered":
		default:
			return clikit.Usagef("-finish must be brass, silver, iron, gilded, or weathered, got %q", finish)
		}

		opts := mcndOptions{
			Preset: presetNorm,
			Scale:  scale,
			Arms:   arms,
			Lit:    lit,
			Drips:  drips,
			Finish: finishNorm,
			Seed:   seed,
		}

		rep, err := mcndWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcndResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcandelabra"},
			mcndReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, arms=%d, lit=%t, drips=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Arms, rep.Lit, rep.Drips, rep.Scale,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcndSlot struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mcndSRGBChannel(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mcndSRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mcndSRGBChannel(r),
		Y: mcndSRGBChannel(g),
		Z: mcndSRGBChannel(b),
		W: 1.0,
	}
}

func mcndFinishMaterial(finish string) (math3d.Vec4, float32, float32) {
	switch finish {
	case "silver":
		return mcndSRGB(0.78, 0.80, 0.83), 0.22, 0.92
	case "iron":
		return mcndSRGB(0.18, 0.19, 0.21), 0.52, 0.78
	case "gilded":
		return mcndSRGB(0.88, 0.72, 0.30), 0.18, 0.94
	case "weathered":
		return mcndSRGB(0.35, 0.39, 0.34), 0.68, 0.55
	default: // brass
		return mcndSRGB(0.77, 0.61, 0.27), 0.28, 0.88
	}
}

func mcndWaxMaterial(preset string) (math3d.Vec4, float32) {
	if preset == "gothic" {
		return mcndSRGB(0.43, 0.08, 0.11), 0.50
	}
	return mcndSRGB(0.94, 0.90, 0.80), 0.55
}

func (s *mcndSlot) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if nl > 1e-12 {
		inv := float32(1.0 / nl)
		n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}
	} else {
		n = math3d.Vec3{Y: 1}
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (s *mcndSlot) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcndSlot) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mcndVecAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mcndVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mcndVecScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mcndVecDot(a, b math3d.Vec3) float64 {
	return float64(a.X*b.X + a.Y*b.Y + a.Z*b.Z)
}

func mcndVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mcndVecNorm(a math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(mcndVecDot(a, a))
	if l <= 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

// mcndLathe revolves a 2D (radius, y) profile around the vertical axis (cx, cz).
func mcndLathe(slot *mcndSlot, profile [][2]float64, cx, cz float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Precompute profile tangent normals in the (r, y) plane.
	nr := make([]float64, rings)
	ny := make([]float64, rings)
	for i := range rings {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == rings-1:
			dr = profile[rings-1][0] - profile[rings-2][0]
			dy = profile[rings-1][1] - profile[rings-2][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for ascending y profile is (dy, -dr).
		l := math.Hypot(dy, -dr)
		if l > 1e-12 {
			nr[i] = dy / l
			ny[i] = -dr / l
		} else {
			nr[i] = 1
			ny[i] = 0
		}
	}

	cols := segs + 1
	base := uint32(len(slot.positions))
	for i := range rings {
		r := profile[i][0]
		y := profile[i][1]
		vCoord := float32(i) / float32(rings-1)
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			p := math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(y),
				Z: float32(cz + r*sa),
			}
			n := math3d.Vec3{
				X: float32(nr[i] * ca),
				Y: float32(ny[i]),
				Z: float32(nr[i] * sa),
			}
			uCoord := float32(j) / float32(segs)
			slot.addVert(p, n, uCoord, vCoord)
		}
	}

	for i := range rings - 1 {
		for j := range segs {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			slot.addQuad(a, d, c, b)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		y := profile[0][1]
		r := profile[0][0]
		center := slot.addVert(
			math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)},
			math3d.Vec3{Y: -1},
			0.5, 0.5,
		)
		ringStart := uint32(len(slot.positions))
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			slot.addVert(
				math3d.Vec3{X: float32(cx + r*ca), Y: float32(y), Z: float32(cz + r*sa)},
				math3d.Vec3{Y: -1},
				float32(0.5+0.5*ca), float32(0.5+0.5*sa),
			)
		}
		for j := range segs {
			slot.addTri(center, ringStart+uint32(j+1), ringStart+uint32(j))
		}
	}

	if capTop && profile[rings-1][0] > 1e-6 {
		y := profile[rings-1][1]
		r := profile[rings-1][0]
		center := slot.addVert(
			math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)},
			math3d.Vec3{Y: 1},
			0.5, 0.5,
		)
		ringStart := uint32(len(slot.positions))
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			slot.addVert(
				math3d.Vec3{X: float32(cx + r*ca), Y: float32(y), Z: float32(cz + r*sa)},
				math3d.Vec3{Y: 1},
				float32(0.5+0.5*ca), float32(0.5+0.5*sa),
			)
		}
		for j := range segs {
			slot.addTri(center, ringStart+uint32(j+1), ringStart+uint32(j))
		}
	}
}

// mcndSweepTube sweeps a circular profile along a 3D polyline using parallel-transport frames.
func mcndSweepTube(slot *mcndSlot, pts []math3d.Vec3, radii []float64, radialSegs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts || radialSegs < 3 {
		return
	}

	tangents := make([]math3d.Vec3, nPts)
	for i := range nPts {
		switch {
		case i == 0:
			tangents[i] = mcndVecNorm(mcndVecSub(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = mcndVecNorm(mcndVecSub(pts[nPts-1], pts[nPts-2]))
		default:
			tangents[i] = mcndVecNorm(mcndVecSub(pts[i+1], pts[i-1]))
		}
	}

	// Build initial orthogonal frame.
	up := math3d.Vec3{Y: 1}
	if math.Abs(mcndVecDot(tangents[0], up)) > 0.92 {
		up = math3d.Vec3{X: 1}
	}
	uAxis := mcndVecNorm(mcndVecCross(up, tangents[0]))
	vAxis := mcndVecNorm(mcndVecCross(tangents[0], uAxis))

	us := make([]math3d.Vec3, nPts)
	vs := make([]math3d.Vec3, nPts)
	us[0] = uAxis
	vs[0] = vAxis

	for i := 1; i < nPts; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		rotAxis := mcndVecCross(tPrev, tCur)
		sinA := math.Sqrt(mcndVecDot(rotAxis, rotAxis))
		if sinA > 1e-6 {
			axis := mcndVecScale(rotAxis, float32(1.0/sinA))
			cosA := mcndVecDot(tPrev, tCur)
			if cosA > 1 {
				cosA = 1
			} else if cosA < -1 {
				cosA = -1
			}
			angle := math.Atan2(sinA, cosA)
			uAxis = mcndRotateAroundAxis(uAxis, axis, angle)
		}
		// Re-orthogonalize against current tangent.
		uAxis = mcndVecNorm(mcndVecSub(uAxis, mcndVecScale(tCur, float32(mcndVecDot(uAxis, tCur)))))
		vAxis = mcndVecNorm(mcndVecCross(tCur, uAxis))
		us[i] = uAxis
		vs[i] = vAxis
	}

	cols := radialSegs + 1
	base := uint32(len(slot.positions))
	for i := range nPts {
		r := float32(radii[i])
		vCoord := float32(i) / float32(nPts-1)
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			ca := float32(math.Cos(ang))
			sa := float32(math.Sin(ang))
			dir := mcndVecAdd(mcndVecScale(us[i], ca), mcndVecScale(vs[i], sa))
			p := mcndVecAdd(pts[i], mcndVecScale(dir, r))
			uCoord := float32(j) / float32(radialSegs)
			slot.addVert(p, dir, uCoord, vCoord)
		}
	}

	for i := range nPts - 1 {
		for j := range radialSegs {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			slot.addQuad(a, b, c, d)
		}
	}

	if capStart && radii[0] > 1e-6 {
		nCap := mcndVecScale(tangents[0], -1)
		center := slot.addVert(pts[0], nCap, 0.5, 0.5)
		ringStart := uint32(len(slot.positions))
		r := float32(radii[0])
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mcndVecAdd(mcndVecScale(us[0], ca), mcndVecScale(vs[0], sa))
			slot.addVert(mcndVecAdd(pts[0], mcndVecScale(dir, r)), nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := range radialSegs {
			slot.addTri(center, ringStart+uint32(j+1), ringStart+uint32(j))
		}
	}

	if capEnd && radii[nPts-1] > 1e-6 {
		last := nPts - 1
		nCap := tangents[last]
		center := slot.addVert(pts[last], nCap, 0.5, 0.5)
		ringStart := uint32(len(slot.positions))
		r := float32(radii[last])
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			dir := mcndVecAdd(mcndVecScale(us[last], ca), mcndVecScale(vs[last], sa))
			slot.addVert(mcndVecAdd(pts[last], mcndVecScale(dir, r)), nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := range radialSegs {
			slot.addTri(center, ringStart+uint32(j), ringStart+uint32(j+1))
		}
	}
}

func mcndRotateAroundAxis(v, axis math3d.Vec3, angle float64) math3d.Vec3 {
	c := float32(math.Cos(angle))
	s := float32(math.Sin(angle))
	dot := float32(mcndVecDot(axis, v))
	cross := mcndVecCross(axis, v)
	return math3d.Vec3{
		X: v.X*c + cross.X*s + axis.X*dot*(1-c),
		Y: v.Y*c + cross.Y*s + axis.Y*dot*(1-c),
		Z: v.Z*c + cross.Z*s + axis.Z*dot*(1-c),
	}
}

// mcndCone adds a frustum/cone between p0 and p1 with radii r0 and r1.
func mcndCone(slot *mcndSlot, p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	mcndSweepTube(slot, []math3d.Vec3{p0, p1}, []float64{r0, r1}, segs, r0 > 1e-6, r1 > 1e-6)
}

// mcndBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mcndBox(slot *mcndSlot, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	x0, x1 := float32(cx)-hx, float32(cx)+hx
	y0, y1 := float32(cy)-hy, float32(cy)+hy
	z0, z1 := float32(cz)-hz, float32(cz)+hz

	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
	}
	uvs := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		a := slot.addVert(f.p[0], f.n, uvs[0][0], uvs[0][1])
		b := slot.addVert(f.p[1], f.n, uvs[1][0], uvs[1][1])
		c := slot.addVert(f.p[2], f.n, uvs[2][0], uvs[2][1])
		d := slot.addVert(f.p[3], f.n, uvs[3][0], uvs[3][1])
		slot.addQuad(a, b, c, d)
	}
}

// mcndCubicBezier evaluates a 3D cubic Bezier curve at parameter t in [0, 1].
func mcndCubicBezier(p0, p1, p2, p3 math3d.Vec3, t float64) math3d.Vec3 {
	u := 1.0 - t
	b0 := float32(u * u * u)
	b1 := float32(3.0 * u * u * t)
	b2 := float32(3.0 * u * t * t)
	b3 := float32(t * t * t)
	return math3d.Vec3{
		X: b0*p0.X + b1*p1.X + b2*p2.X + b3*p3.X,
		Y: b0*p0.Y + b1*p1.Y + b2*p2.Y + b3*p3.Y,
		Z: b0*p0.Z + b1*p1.Z + b2*p2.Z + b3*p3.Z,
	}
}

// mcndAddBobeche adds a decorative metal drip saucer and candle cup at (cx, y, cz).
func mcndAddBobeche(metal *mcndSlot, cx, y, cz, radius float64, spiked bool) {
	r := radius
	profile := [][2]float64{
		{r * 0.22, y - r*0.30},
		{r * 0.36, y - r*0.18},
		{r * 0.28, y - r*0.08},
		{r * 0.92, y - r*0.02},
		{r * 1.04, y + r*0.12},
		{r * 0.94, y + r*0.16},
		{r * 0.52, y + r*0.06},
		{r * 0.56, y + r*0.42},
		{r * 0.62, y + r*0.50},
		{r * 0.50, y + r*0.52},
		{r * 0.44, y + r*0.10},
	}
	mcndLathe(metal, profile, cx, cz, 16, true, true)

	if spiked {
		// Add four small gothic iron spikes around the bobeche rim.
		for k := range 4 {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			p0 := math3d.Vec3{
				X: float32(cx + r*0.95*math.Cos(ang)),
				Y: float32(y + r*0.10),
				Z: float32(cz + r*0.95*math.Sin(ang)),
			}
			p1 := math3d.Vec3{
				X: float32(cx + r*1.38*math.Cos(ang)),
				Y: float32(y + r*0.42),
				Z: float32(cz + r*1.38*math.Sin(ang)),
			}
			mcndCone(metal, p0, p1, r*0.10, r*0.015, 6)
		}
	}
}

// mcndAddCandle adds a tapered wax candle with optional drip ridges, charred wick, and teardrop flame.
func mcndAddCandle(wax, wick, flame *mcndSlot, cx, baseY, cz, radius, height float64, lit, drips bool, rng *rand.Rand) {
	// Tapered candle body with a slightly dished melted top crater.
	topR := radius * 0.90
	profile := [][2]float64{
		{radius, baseY},
		{radius * 0.98, baseY + height*0.35},
		{radius * 0.95, baseY + height*0.75},
		{topR * 1.03, baseY + height*0.96},
		{topR * 0.95, baseY + height},
		{topR * 0.60, baseY + height - radius*0.22},
		{topR * 0.14, baseY + height - radius*0.28},
	}
	mcndLathe(wax, profile, cx, cz, 14, true, true)

	if drips {
		dripCount := 3 + rng.Intn(3)
		for i := range dripCount {
			ang := (2.0*math.Pi*float64(i))/float64(dripCount) + (rng.Float64()-0.5)*0.45
			dripLen := height * (0.28 + rng.Float64()*0.48)
			if dripLen > height*0.86 {
				dripLen = height * 0.86
			}
			steps := 6
			pts := make([]math3d.Vec3, steps)
			rads := make([]float64, steps)
			for s := range steps {
				t := float64(s) / float64(steps-1)
				yPos := baseY + height*0.97 - t*dripLen
				wobble := ang + math.Sin(t*math.Pi*1.5)*0.08
				rAtY := radius*(1.0-0.08*(1.0-t)) + radius*0.04
				pts[s] = math3d.Vec3{
					X: float32(cx + rAtY*math.Cos(wobble)),
					Y: float32(yPos),
					Z: float32(cz + rAtY*math.Sin(wobble)),
				}
				// Slight bead swell at the bottom of each drip.
				if s == steps-1 {
					rads[s] = radius * 0.16
				} else if s == steps-2 {
					rads[s] = radius * 0.21
				} else {
					rads[s] = radius * (0.14 - 0.03*t)
				}
			}
			mcndSweepTube(wax, pts, rads, 6, true, true)
		}
	}

	// Curved charred wick emerging from the melted top crater.
	wickBaseY := baseY + height - radius*0.24
	wickH := math.Max(radius*0.85, 0.014)
	bendAng := rng.Float64() * 2.0 * math.Pi
	bendAmt := radius * 0.16
	wickPts := []math3d.Vec3{
		{X: float32(cx), Y: float32(wickBaseY), Z: float32(cz)},
		{X: float32(cx + bendAmt*0.35*math.Cos(bendAng)), Y: float32(wickBaseY + wickH*0.55), Z: float32(cz + bendAmt*0.35*math.Sin(bendAng))},
		{X: float32(cx + bendAmt*math.Cos(bendAng)), Y: float32(wickBaseY + wickH), Z: float32(cz + bendAmt*math.Sin(bendAng))},
	}
	wickR := math.Max(radius*0.08, 0.0018)
	mcndSweepTube(wick, wickPts, []float64{wickR, wickR * 0.9, wickR * 0.75}, 6, true, true)

	if lit {
		// Teardrop candle flame centered over wick tip.
		flameBaseY := wickBaseY + wickH*0.72
		flameH := math.Max(radius*2.55, 0.042)
		flameR := math.Max(radius*0.52, 0.009)
		fx := cx + bendAmt*0.6*math.Cos(bendAng)
		fz := cz + bendAmt*0.6*math.Sin(bendAng)
		flameProfile := [][2]float64{
			{flameR * 0.12, flameBaseY},
			{flameR * 0.82, flameBaseY + flameH*0.18},
			{flameR * 1.00, flameBaseY + flameH*0.36},
			{flameR * 0.78, flameBaseY + flameH*0.60},
			{flameR * 0.42, flameBaseY + flameH*0.82},
			{flameR * 0.06, flameBaseY + flameH},
		}
		mcndLathe(flame, flameProfile, fx, fz, 10, true, true)
	}
}

// mcndAddWaxPool adds an organic scalloped puddle of melted wax.
func mcndAddWaxPool(wax *mcndSlot, cx, y, cz, rx, rz, height float64, rng *rand.Rand, segs int) {
	if segs < 8 {
		segs = 8
	}
	phase1 := rng.Float64() * 2.0 * math.Pi
	phase2 := rng.Float64() * 2.0 * math.Pi
	rings := 3
	cols := segs + 1
	base := uint32(len(wax.positions))
	for i := range rings {
		t := float64(i) / float64(rings-1)
		rScale := 0.25 + 0.75*t
		yOff := height * (1.0 - t*t)
		for j := range cols {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			lobe := 1.0 + 0.16*math.Sin(3.0*ang+phase1) + 0.10*math.Cos(5.0*ang+phase2)
			x := cx + rx*rScale*lobe*math.Cos(ang)
			z := cz + rz*rScale*lobe*math.Sin(ang)
			p := math3d.Vec3{X: float32(x), Y: float32(y + yOff), Z: float32(z)}
			n := mcndVecNorm(math3d.Vec3{
				X: float32(t * math.Cos(ang) * 0.45),
				Y: 1.0,
				Z: float32(t * math.Sin(ang) * 0.45),
			})
			wax.addVert(p, n, float32(j)/float32(segs), float32(t))
		}
	}
	for i := range rings - 1 {
		for j := range segs {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			wax.addQuad(a, b, c, d)
		}
	}
	// Close center cap.
	center := wax.addVert(math3d.Vec3{X: float32(cx), Y: float32(y + height), Z: float32(cz)}, math3d.Vec3{Y: 1}, 0.5, 0.5)
	for j := range segs {
		wax.addTri(center, base+uint32(j+1), base+uint32(j))
	}
}

// mcndBuildTable builds an ornate baroque tabletop candelabra with turned baluster stem and scrolled S-branches.
func mcndBuildTable(metal, wax, wick, flame *mcndSlot, opts mcndOptions, rng *rand.Rand) {
	// Turned baroque baluster base and central stem (~0.36m tall).
	stemProfile := [][2]float64{
		{0.088, 0.000},
		{0.092, 0.012},
		{0.076, 0.024},
		{0.064, 0.042},
		{0.036, 0.062},
		{0.024, 0.080},
		{0.034, 0.102}, // lower knop
		{0.018, 0.128},
		{0.015, 0.165},
		{0.032, 0.205}, // central urn bulb
		{0.028, 0.232},
		{0.016, 0.260},
		{0.024, 0.282}, // branch collar
		{0.018, 0.305},
		{0.014, 0.340},
	}
	mcndLathe(metal, stemProfile, 0, 0, 20, true, true)

	// Central elevated candle.
	mcndAddBobeche(metal, 0, 0.345, 0, 0.032, false)
	centerH := 0.175 + (rng.Float64()-0.5)*0.02
	mcndAddCandle(wax, wick, flame, 0, 0.352, 0, 0.013, centerH, opts.Lit, opts.Drips, rng)

	// Outer scrolled S-branches.
	outer := opts.Arms - 1
	branchReach := 0.145
	if opts.Arms == 7 {
		branchReach = 0.165
	}
	for i := range outer {
		ang := 2.0 * math.Pi * float64(i) / float64(outer)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(0.018 * ca), Y: 0.275, Z: float32(0.018 * sa)}
		p1 := math3d.Vec3{X: float32(branchReach * 0.55 * ca), Y: 0.215, Z: float32(branchReach * 0.55 * sa)}
		p2 := math3d.Vec3{X: float32(branchReach * 1.15 * ca), Y: 0.245, Z: float32(branchReach * 1.15 * sa)}
		p3 := math3d.Vec3{X: float32(branchReach * ca), Y: 0.318, Z: float32(branchReach * sa)}

		steps := 14
		pts := make([]math3d.Vec3, steps)
		rads := make([]float64, steps)
		for s := range steps {
			t := float64(s) / float64(steps-1)
			pts[s] = mcndCubicBezier(p0, p1, p2, p3, t)
			rads[s] = 0.0085 - 0.0028*t + 0.0012*math.Sin(t*math.Pi)
		}
		mcndSweepTube(metal, pts, rads, 8, true, true)

		// Small lower decorative scroll volute under each arm.
		v0 := math3d.Vec3{X: float32(branchReach * 0.42 * ca), Y: 0.238, Z: float32(branchReach * 0.42 * sa)}
		v1 := math3d.Vec3{X: float32(branchReach * 0.24 * ca), Y: 0.195, Z: float32(branchReach * 0.24 * sa)}
		v2 := math3d.Vec3{X: float32(0.022 * ca), Y: 0.205, Z: float32(0.022 * sa)}
		v3 := math3d.Vec3{X: float32(0.026 * ca), Y: 0.230, Z: float32(0.026 * sa)}
		vPts := make([]math3d.Vec3, 8)
		vRads := make([]float64, 8)
		for s := range 8 {
			t := float64(s) / 7.0
			vPts[s] = mcndCubicBezier(v0, v1, v2, v3, t)
			vRads[s] = 0.0048 * (1.0 - 0.3*t)
		}
		mcndSweepTube(metal, vPts, vRads, 6, true, true)

		cx := branchReach * ca
		cz := branchReach * sa
		mcndAddBobeche(metal, cx, 0.320, cz, 0.029, false)
		cH := 0.145 + (rng.Float64()-0.5)*0.024
		mcndAddCandle(wax, wick, flame, cx, 0.326, cz, 0.012, cH, opts.Lit, opts.Drips, rng)
	}
}

// mcndBuildFloor builds a tall cathedral standing floor candelabra on tripod claw feet.
func mcndBuildFloor(metal, wax, wick, flame *mcndSlot, opts mcndOptions, rng *rand.Rand) {
	// Tripod claw feet arching from y=0 up to central lower hub at y=0.26.
	for k := range 3 {
		ang := 2.0*math.Pi*float64(k)/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(0.28 * ca), Y: 0.012, Z: float32(0.28 * sa)}
		p1 := math3d.Vec3{X: float32(0.24 * ca), Y: 0.14, Z: float32(0.24 * sa)}
		p2 := math3d.Vec3{X: float32(0.09 * ca), Y: 0.16, Z: float32(0.09 * sa)}
		p3 := math3d.Vec3{X: float32(0.032 * ca), Y: 0.26, Z: float32(0.032 * sa)}
		steps := 12
		pts := make([]math3d.Vec3, steps)
		rads := make([]float64, steps)
		for s := range steps {
			t := float64(s) / float64(steps-1)
			pts[s] = mcndCubicBezier(p0, p1, p2, p3, t)
			rads[s] = 0.016 + 0.006*math.Sin(t*math.Pi)
		}
		mcndSweepTube(metal, pts, rads, 8, true, true)

		// Claw foot pad on the ground.
		mcndLathe(metal, [][2]float64{
			{0.034, 0.000},
			{0.032, 0.012},
			{0.020, 0.024},
		}, 0.28*ca, 0.28*sa, 10, true, true)
	}

	// Tall turned cathedral shaft (~1.38m).
	shaftProfile := [][2]float64{
		{0.020, 0.16},
		{0.055, 0.24},
		{0.045, 0.30},
		{0.026, 0.38},
		{0.022, 0.62},
		{0.042, 0.70}, // mid knop
		{0.022, 0.78},
		{0.020, 1.08},
		{0.038, 1.15}, // upper collar
		{0.022, 1.22},
		{0.018, 1.38},
	}
	mcndLathe(metal, shaftProfile, 0, 0, 18, true, true)

	// Central crown candle.
	mcndAddBobeche(metal, 0, 1.385, 0, 0.044, false)
	mcndAddCandle(wax, wick, flame, 0, 1.395, 0, 0.020, 0.24+(rng.Float64()-0.5)*0.02, opts.Lit, opts.Drips, rng)

	// Tiered outer branches.
	outer := opts.Arms - 1
	for i := range outer {
		ang := 2.0 * math.Pi * float64(i) / float64(outer)
		ca, sa := math.Cos(ang), math.Sin(ang)
		tierOffset := 0.0
		reach := 0.24
		if outer >= 6 && i%2 == 1 {
			tierOffset = -0.10
			reach = 0.29
		}
		yStart := 1.15 + tierOffset*0.6
		yEnd := 1.32 + tierOffset
		p0 := math3d.Vec3{X: float32(0.028 * ca), Y: float32(yStart), Z: float32(0.028 * sa)}
		p1 := math3d.Vec3{X: float32(reach * 0.50 * ca), Y: float32(yStart - 0.10), Z: float32(reach * 0.50 * sa)}
		p2 := math3d.Vec3{X: float32(reach * 1.10 * ca), Y: float32(yEnd - 0.09), Z: float32(reach * 1.10 * sa)}
		p3 := math3d.Vec3{X: float32(reach * ca), Y: float32(yEnd), Z: float32(reach * sa)}
		steps := 14
		pts := make([]math3d.Vec3, steps)
		rads := make([]float64, steps)
		for s := range steps {
			t := float64(s) / float64(steps-1)
			pts[s] = mcndCubicBezier(p0, p1, p2, p3, t)
			rads[s] = 0.011 - 0.003*t
		}
		mcndSweepTube(metal, pts, rads, 8, true, true)

		cx := reach * ca
		cz := reach * sa
		mcndAddBobeche(metal, cx, yEnd+0.005, cz, 0.038, false)
		cH := 0.18 + (rng.Float64()-0.5)*0.03
		mcndAddCandle(wax, wick, flame, cx, yEnd+0.014, cz, 0.017, cH, opts.Lit, opts.Drips, rng)
	}
}

// mcndBuildGothic builds a spiked dark-iron gothic candelabra with twisted angular branches.
func mcndBuildGothic(metal, wax, wick, flame *mcndSlot, opts mcndOptions, rng *rand.Rand) {
	// Hexagonal stepped gothic base + twisted stem.
	baseProfile := [][2]float64{
		{0.115, 0.000},
		{0.105, 0.022},
		{0.072, 0.038},
		{0.056, 0.068},
		{0.026, 0.095},
		{0.020, 0.160},
		{0.038, 0.195}, // spiked gothic collar
		{0.018, 0.230},
		{0.016, 0.340},
		{0.030, 0.370},
		{0.016, 0.420},
	}
	mcndLathe(metal, baseProfile, 0, 0, 6, true, true)

	// Six radial iron spikes around the mid collar.
	for k := range 6 {
		ang := 2.0 * math.Pi * float64(k) / 6.0
		p0 := math3d.Vec3{X: float32(0.034 * math.Cos(ang)), Y: 0.195, Z: float32(0.034 * math.Sin(ang))}
		p1 := math3d.Vec3{X: float32(0.068 * math.Cos(ang)), Y: 0.210, Z: float32(0.068 * math.Sin(ang))}
		mcndCone(metal, p0, p1, 0.008, 0.0015, 6)
	}

	// Central spiked bobeche and tall crimson candle.
	mcndAddBobeche(metal, 0, 0.425, 0, 0.036, true)
	mcndAddCandle(wax, wick, flame, 0, 0.432, 0, 0.015, 0.21+(rng.Float64()-0.5)*0.025, opts.Lit, opts.Drips, rng)

	// Twisted angular gothic branches with thorns.
	outer := opts.Arms - 1
	reach := 0.175
	for i := range outer {
		ang := 2.0 * math.Pi * float64(i) / float64(outer)
		steps := 14
		pts := make([]math3d.Vec3, steps)
		rads := make([]float64, steps)
		for s := range steps {
			t := float64(s) / float64(steps-1)
			twist := ang + 0.35*math.Sin(t*math.Pi)
			r := 0.022 + (reach-0.022)*math.Pow(t, 0.82)
			y := 0.31 - 0.06*math.Sin(t*math.Pi) + 0.10*t*t
			pts[s] = math3d.Vec3{
				X: float32(r * math.Cos(twist)),
				Y: float32(y),
				Z: float32(r * math.Sin(twist)),
			}
			rads[s] = 0.009 - 0.003*t
		}
		mcndSweepTube(metal, pts, rads, 6, true, true)

		// Add gothic thorn spike at the elbow of each branch.
		mid := pts[6]
		thornDir := mcndVecNorm(math3d.Vec3{X: mid.X, Y: -0.04, Z: mid.Z})
		mcndCone(metal, mid, mcndVecAdd(mid, mcndVecScale(thornDir, 0.038)), 0.006, 0.0012, 5)

		end := pts[steps-1]
		mcndAddBobeche(metal, float64(end.X), float64(end.Y)+0.004, float64(end.Z), 0.031, true)
		cH := 0.155 + (rng.Float64()-0.5)*0.03
		mcndAddCandle(wax, wick, flame, float64(end.X), float64(end.Y)+0.010, float64(end.Z), 0.013, cH, opts.Lit, opts.Drips, rng)
	}
}

// mcndBuildWall builds a wall-mounted castle corridor iron sconce with scrolled backplate.
func mcndBuildWall(metal, wax, wick, flame *mcndSlot, opts mcndOptions, rng *rand.Rand) {
	// Ornate vertical diamond/shield backplate mounted on the z=0 plane, projecting toward +Z.
	mcndBox(metal, 0, 0.24, 0.012, 0.11, 0.34, 0.022)
	mcndBox(metal, 0, 0.24, 0.024, 0.075, 0.26, 0.014)
	// Top and bottom decorative finials on the backplate.
	mcndCone(metal, math3d.Vec3{X: 0, Y: 0.41, Z: 0.012}, math3d.Vec3{X: 0, Y: 0.48, Z: 0.012}, 0.036, 0.005, 8)
	mcndCone(metal, math3d.Vec3{X: 0, Y: 0.07, Z: 0.012}, math3d.Vec3{X: 0, Y: 0.00, Z: 0.012}, 0.036, 0.005, 8)

	// Side scrolled iron flourishes framing the backplate.
	for _, side := range []float64{-1, 1} {
		p0 := math3d.Vec3{X: float32(side * 0.052), Y: 0.36, Z: 0.018}
		p1 := math3d.Vec3{X: float32(side * 0.105), Y: 0.31, Z: 0.032}
		p2 := math3d.Vec3{X: float32(side * 0.095), Y: 0.16, Z: 0.032}
		p3 := math3d.Vec3{X: float32(side * 0.052), Y: 0.12, Z: 0.018}
		pts := make([]math3d.Vec3, 10)
		rads := make([]float64, 10)
		for s := range 10 {
			t := float64(s) / 9.0
			pts[s] = mcndCubicBezier(p0, p1, p2, p3, t)
			rads[s] = 0.0065
		}
		mcndSweepTube(metal, pts, rads, 6, true, true)
	}

	// Forward-fanned candle arms emerging from the backplate center.
	span := 0.22 + float64(opts.Arms-3)*0.045
	for i := range opts.Arms {
		frac := 0.0
		if opts.Arms > 1 {
			frac = (float64(i)/float64(opts.Arms-1))*2.0 - 1.0 // -1 .. +1
		}
		endX := frac * span * 0.5
		endZ := 0.19 - 0.035*frac*frac
		endY := 0.29 - 0.025*math.Abs(frac)

		p0 := math3d.Vec3{X: 0, Y: 0.21, Z: 0.028}
		p1 := math3d.Vec3{X: float32(endX * 0.35), Y: 0.14, Z: float32(endZ * 0.55)}
		p2 := math3d.Vec3{X: float32(endX * 0.92), Y: float32(endY - 0.08), Z: float32(endZ * 1.08)}
		p3 := math3d.Vec3{X: float32(endX), Y: float32(endY), Z: float32(endZ)}

		steps := 12
		pts := make([]math3d.Vec3, steps)
		rads := make([]float64, steps)
		for s := range steps {
			t := float64(s) / float64(steps-1)
			pts[s] = mcndCubicBezier(p0, p1, p2, p3, t)
			rads[s] = 0.0085 - 0.0022*t
		}
		mcndSweepTube(metal, pts, rads, 8, true, true)

		mcndAddBobeche(metal, endX, endY+0.003, endZ, 0.028, false)
		cH := 0.135 + (rng.Float64()-0.5)*0.022
		mcndAddCandle(wax, wick, flame, endX, endY+0.009, endZ, 0.012, cH, opts.Lit, opts.Drips, rng)
	}
}

// mcndBuildMenorah builds a classic ceremonial lampstand with stepped base and semicircular curved arms.
func mcndBuildMenorah(metal, wax, wick, flame *mcndSlot, opts mcndOptions, rng *rand.Rand) {
	// Stepped hexagonal ceremonial base and central shaft.
	baseProfile := [][2]float64{
		{0.105, 0.000},
		{0.105, 0.018},
		{0.082, 0.022},
		{0.082, 0.040},
		{0.058, 0.046},
		{0.044, 0.068},
		{0.020, 0.085},
		{0.016, 0.165},
		{0.026, 0.185}, // ornamental knop
		{0.015, 0.205},
		{0.014, 0.380},
	}
	mcndLathe(metal, baseProfile, 0, 0, 12, true, true)

	// Central shamash candle (slightly elevated).
	topY := 0.380
	mcndAddBobeche(metal, 0, topY+0.005, 0, 0.024, false)
	mcndAddCandle(wax, wick, flame, 0, topY+0.012, 0, 0.010, 0.125+(rng.Float64()-0.5)*0.012, opts.Lit, opts.Drips, rng)

	// Concentric semicircular pairs of arms in the XY plane.
	pairs := (opts.Arms - 1) / 2
	for p := 1; p <= pairs; p++ {
		radius := 0.062 * float64(p)
		centerY := topY - 0.015
		steps := 18
		for _, side := range []float64{-1, 1} {
			pts := make([]math3d.Vec3, steps)
			rads := make([]float64, steps)
			for s := range steps {
				// Quarter-circle from bottom (0, centerY - radius) to outer rim (side*radius, centerY).
				t := float64(s) / float64(steps-1)
				theta := -math.Pi*0.5 + t*(math.Pi*0.5)
				x := side * radius * math.Cos(theta)
				y := centerY + radius*math.Sin(theta)
				pts[s] = math3d.Vec3{X: float32(x), Y: float32(y), Z: 0}
				// Ornamental bead swell at midpoint.
				bead := 0.0
				if math.Abs(t-0.5) < 0.12 {
					bead = 0.0032 * math.Cos((t-0.5)/0.12*math.Pi*0.5)
				}
				rads[s] = 0.0075 - 0.0012*t + bead
			}
			mcndSweepTube(metal, pts, rads, 8, true, true)

			endX := side * radius
			mcndAddBobeche(metal, endX, centerY+0.004, 0, 0.022, false)
			cH := 0.115 + (rng.Float64()-0.5)*0.014
			mcndAddCandle(wax, wick, flame, endX, centerY+0.010, 0, 0.0095, cH, opts.Lit, opts.Drips, rng)
		}
	}
}

// mcndBuildMelted builds a haunted dungeon stone plinth covered in clustered half-melted pillar candles and pooled wax.
func mcndBuildMelted(metal, stone, wax, wick, flame *mcndSlot, opts mcndOptions, rng *rand.Rand) {
	// Carved stepped dungeon stone plinth.
	mcndBox(stone, 0, 0.030, 0, 0.34, 0.060, 0.30)
	mcndBox(stone, 0, 0.075, 0, 0.29, 0.032, 0.25)
	// Decorative iron corner brackets on the stone plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mcndBox(metal, sx*0.165, 0.032, sz*0.145, 0.024, 0.056, 0.024)
		}
	}

	plinthTopY := 0.091

	// Large organic pooled wax sheets on the plinth top.
	mcndAddWaxPool(wax, 0, plinthTopY, 0, 0.125, 0.105, 0.014, rng, 18)
	mcndAddWaxPool(wax, 0.05, plinthTopY, -0.03, 0.075, 0.068, 0.011, rng, 14)

	// Clustered uneven half-melted pillar candles (opts.Arms main pillars + 2 short melted stubs).
	total := opts.Arms + 2
	for i := range total {
		var cx, cz, cRad, cH float64
		if i == 0 {
			// Tallest central pillar candle.
			cx = (rng.Float64() - 0.5) * 0.016
			cz = (rng.Float64() - 0.5) * 0.016
			cRad = 0.028
			cH = 0.19 + rng.Float64()*0.04
		} else {
			ringIdx := i - 1
			ang := 2.0*math.Pi*float64(ringIdx)/float64(total-1) + (rng.Float64()-0.5)*0.28
			dist := 0.058 + rng.Float64()*0.042
			cx = dist * math.Cos(ang)
			cz = dist * math.Sin(ang) * 0.85
			if i >= opts.Arms {
				// Short melted stubs.
				cRad = 0.018 + rng.Float64()*0.006
				cH = 0.038 + rng.Float64()*0.025
			} else {
				cRad = 0.020 + rng.Float64()*0.008
				cH = 0.075 + rng.Float64()*0.095
			}
		}
		mcndAddCandle(wax, wick, flame, cx, plinthTopY+0.004, cz, cRad, cH, opts.Lit, opts.Drips, rng)
		if opts.Drips {
			mcndAddWaxPool(wax, cx, plinthTopY+0.002, cz, cRad*1.45, cRad*1.38, 0.009, rng, 12)
		}
	}
}

func mcndCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcndBuildScene(opts mcndOptions) (*scenemodel.Built, mcndReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))

	metalCol, metalRough, metalMet := mcndFinishMaterial(opts.Finish)
	waxCol, waxRough := mcndWaxMaterial(opts.Preset)

	metal := &mcndSlot{
		name:      "candelabra_metal_" + opts.Finish,
		color:     metalCol,
		roughness: metalRough,
		metallic:  metalMet,
	}
	stone := &mcndSlot{
		name:      "candelabra_stone_plinth",
		color:     mcndSRGB(0.36, 0.35, 0.33),
		roughness: 0.88,
		metallic:  0.0,
	}
	wax := &mcndSlot{
		name:      "candelabra_wax",
		color:     waxCol,
		roughness: waxRough,
		metallic:  0.0,
	}
	wick := &mcndSlot{
		name:      "candelabra_wick",
		color:     mcndSRGB(0.10, 0.09, 0.08),
		roughness: 0.95,
		metallic:  0.0,
	}
	flame := &mcndSlot{
		name:      "candelabra_flame",
		color:     mcndSRGB(1.0, 0.82, 0.44),
		roughness: 0.20,
		metallic:  0.0,
		emissive:  math3d.Vec3{X: 3.2, Y: 1.55, Z: 0.35},
	}

	switch opts.Preset {
	case "table":
		mcndBuildTable(metal, wax, wick, flame, opts, rng)
	case "floor":
		mcndBuildFloor(metal, wax, wick, flame, opts, rng)
	case "gothic":
		mcndBuildGothic(metal, wax, wick, flame, opts, rng)
	case "wall":
		mcndBuildWall(metal, wax, wick, flame, opts, rng)
	case "menorah":
		mcndBuildMenorah(metal, wax, wick, flame, opts, rng)
	case "melted":
		mcndBuildMelted(metal, stone, wax, wick, flame, opts, rng)
	default:
		return nil, mcndReport{}, fmt.Errorf("gen mesh candelabra: unsupported style %q", opts.Preset)
	}

	slots := []*mcndSlot{metal, stone, wax, wick, flame}

	// Ground geometry cleanly at y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mcndReport{}, fmt.Errorf("gen mesh candelabra: style %q produced no geometry", opts.Preset)
	}

	scaleF := float32(opts.Scale)
	shiftY := float32(-minY)

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)

	for _, sl := range slots {
		if len(sl.positions) == 0 || len(sl.indices) == 0 {
			continue
		}
		for i := range sl.positions {
			p := sl.positions[i]
			p.X *= scaleF
			p.Y = (p.Y + shiftY) * scaleF
			p.Z *= scaleF
			sl.positions[i] = p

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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.positions,
			Normals:   sl.normals,
			UVs:       sl.uvs,
			Indices:   authorwinding.FaceOutward(sl.positions, sl.normals, sl.indices),
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	for axis := range 3 {
		bMin[axis] = mcndCleanZero(bMin[axis])
		bMax[axis] = mcndCleanZero(bMax[axis])
	}

	nodeName := "candelabra_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mcndReport{}, err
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

	rep := mcndReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Arms:      opts.Arms,
		Lit:       opts.Lit,
		Drips:     opts.Drips,
		Finish:    opts.Finish,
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

func mcndWriteGLB(outPath string, opts mcndOptions) (mcndReport, error) {
	built, rep, err := mcndBuildScene(opts)
	if err != nil {
		return mcndReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcndReport{}, fmt.Errorf("gen mesh candelabra: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcndReport{}, err
	}
	if err := mcndWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcndReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mcndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcandelabra-*.tmp")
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
