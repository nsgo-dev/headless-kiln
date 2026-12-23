package meshgo

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mglfDefaultPreset     = "green"
	mglfDefaultScale      = 1.0
	mglfDefaultClubs      = 10
	mglfDefaultBalls      = 3
	mglfDefaultFlagHeight = 2.15
	mglfDefaultBunker     = true
	mglfDefaultColor      = "classic"
	mglfDefaultSeed       = int64(1)

	mglfMinClubs = 1
	mglfMaxClubs = 14
	mglfMinBalls = 0
	mglfMaxBalls = 24
)

var MeshgolfCommand = &clikit.Command{
	Name:    "meshgolf",
	Summary: "Generate procedural golf course putting green, golf cart, club bag, tee box, driving range bay, and minigolf obstacle GLBs",
	Define:  mglfDefine,
}

type mglfOptions struct {
	Preset     string
	Scale      float64
	Clubs      int
	Balls      int
	FlagHeight float64
	Bunker     bool
	Color      string
	Seed       int64
}

type mglfReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Color      string     `json:"color"`
	Scale      float64    `json:"scale"`
	Clubs      int        `json:"clubs"`
	Balls      int        `json:"balls"`
	FlagHeight float64    `json:"flagHeight"`
	Bunker     bool       `json:"bunker"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mglfResult struct {
	clikit.Result
	mglfReport
}

func mglfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		clubs      int
		balls      int
		flagHeight float64
		bunker     bool
		colorTheme string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", mglfDefaultPreset, "golf prop `preset`: green, cart, bag, teebox, range, or minigolf")
	fs.Float64Var(&scale, "scale", mglfDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&clubs, "clubs", mglfDefaultClubs, "number of `clubs` loaded in golf bags (1..14)")
	fs.IntVar(&balls, "balls", mglfDefaultBalls, "number of golf `balls` placed on green, tee, or tray (0..24)")
	fs.Float64Var(&flagHeight, "flag-height", mglfDefaultFlagHeight, "flagstick `height` in meters (> 0)")
	fs.BoolVar(&bunker, "bunker", mglfDefaultBunker, "include sand bunker rim or sand hazard detail")
	fs.StringVar(&colorTheme, "color", mglfDefaultColor, "color `theme`: classic, resort, pro, or retro")
	fs.Int64Var(&seed, "seed", mglfDefaultSeed, "deterministic PRNG `seed` for contour, ball, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh golf takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh golf needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "green", "cart", "bag", "teebox", "range", "minigolf":
		default:
			return clikit.Usagef("-preset must be green, cart, bag, teebox, range, or minigolf, got %q", preset)
		}

		colorTheme = strings.ToLower(strings.TrimSpace(colorTheme))
		switch colorTheme {
		case "classic", "resort", "pro", "retro":
		default:
			return clikit.Usagef("-color must be classic, resort, pro, or retro, got %q", colorTheme)
		}

		if !mglfIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if clubs < mglfMinClubs || clubs > mglfMaxClubs {
			return clikit.Usagef("-clubs must be in [%d, %d], got %d", mglfMinClubs, mglfMaxClubs, clubs)
		}
		if balls < mglfMinBalls || balls > mglfMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mglfMinBalls, mglfMaxBalls, balls)
		}
		if !mglfIsFinite(flagHeight) || flagHeight <= 0 {
			return clikit.Usagef("-flag-height must be finite and > 0, got %v", flagHeight)
		}

		opts := mglfOptions{
			Preset:     preset,
			Scale:      scale,
			Clubs:      clubs,
			Balls:      balls,
			FlagHeight: flagHeight,
			Bunker:     bunker,
			Color:      colorTheme,
			Seed:       seed,
		}

		rep, err := mglfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mglfResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgolf"},
			mglfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mglfSlot int

const (
	mglfSlotTurf mglfSlot = iota
	mglfSlotSand
	mglfSlotFlagstick
	mglfSlotFlag
	mglfSlotBag
	mglfSlotChrome
	mglfSlotCartBody
	mglfSlotRubber
	mglfSlotCount
)

type mglfVec3 struct {
	x, y, z float64
}

func mglfAdd3(a, b mglfVec3) mglfVec3         { return mglfVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mglfSub3(a, b mglfVec3) mglfVec3         { return mglfVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mglfMul3(a mglfVec3, s float64) mglfVec3 { return mglfVec3{a.x * s, a.y * s, a.z * s} }
func mglfCross3(a, b mglfVec3) mglfVec3 {
	return mglfVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mglfDot3(a, b mglfVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mglfNorm3(a mglfVec3) mglfVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l <= 1e-12 {
		return mglfVec3{0, 1, 0}
	}
	return mglfVec3{a.x / l, a.y / l, a.z / l}
}

type mglfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mglfSubmesh) addVertex(p, n mglfVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := mglfNorm3(n)
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mglfSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mglfSubmesh) addFlatQuad(p0, p1, p2, p3 mglfVec3) {
	n := mglfNorm3(mglfCross3(mglfSub3(p1, p0), mglfSub3(p2, p0)))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mglfSubmesh) addFlatTri(p0, p1, p2 mglfVec3) {
	n := mglfNorm3(mglfCross3(mglfSub3(p1, p0), mglfSub3(p2, p0)))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 0.5, 1)
	s.addTri(i0, i1, i2)
}

func mglfAddBox(sub *mglfSubmesh, center, size mglfVec3) {
	mglfAddOrientedBox(sub, center, mglfVec3{size.x * 0.5, size.y * 0.5, size.z * 0.5}, 0, 0, 0)
}

func mglfRotateEuler(v mglfVec3, rx, ry, rz float64) mglfVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mglfVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mglfVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mglfVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func mglfAddOrientedBox(sub *mglfSubmesh, center, half mglfVec3, rx, ry, rz float64) {
	corners := [8]mglfVec3{
		{-half.x, -half.y, -half.z},
		{half.x, -half.y, -half.z},
		{half.x, half.y, -half.z},
		{-half.x, half.y, -half.z},
		{-half.x, -half.y, half.z},
		{half.x, -half.y, half.z},
		{half.x, half.y, half.z},
		{-half.x, half.y, half.z},
	}
	for i := range corners {
		corners[i] = mglfAdd3(center, mglfRotateEuler(corners[i], rx, ry, rz))
	}
	// Outward CCW faces.
	sub.addFlatQuad(corners[4], corners[5], corners[6], corners[7]) // +Z
	sub.addFlatQuad(corners[1], corners[0], corners[3], corners[2]) // -Z
	sub.addFlatQuad(corners[5], corners[1], corners[2], corners[6]) // +X
	sub.addFlatQuad(corners[0], corners[4], corners[7], corners[3]) // -X
	sub.addFlatQuad(corners[7], corners[6], corners[2], corners[3]) // +Y
	sub.addFlatQuad(corners[0], corners[1], corners[5], corners[4]) // -Y
}

func mglfOrthoBasis(axis mglfVec3) (mglfVec3, mglfVec3, mglfVec3) {
	w := mglfNorm3(axis)
	ref := mglfVec3{0, 1, 0}
	if math.Abs(mglfDot3(w, ref)) > 0.95 {
		ref = mglfVec3{1, 0, 0}
	}
	u := mglfNorm3(mglfCross3(ref, w))
	v := mglfCross3(w, u)
	return u, v, w
}

func mglfAddCylinder(sub *mglfSubmesh, p0, p1 mglfVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mglfSub3(p1, p0)
	length := math.Sqrt(mglfDot3(axis, axis))
	if length <= 1e-9 {
		return
	}
	u, v, w := mglfOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mglfAdd3(mglfMul3(u, ca), mglfMul3(v, sa))
		n := mglfNorm3(mglfAdd3(radial, mglfMul3(w, slope)))
		q0 := mglfAdd3(p0, mglfMul3(radial, r0))
		q1 := mglfAdd3(p1, mglfMul3(radial, r1))
		sub.addVertex(q0, n, t, 0)
		sub.addVertex(q1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		sub.addTri(a, c, d)
		sub.addTri(a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mglfMul3(w, -1)
		cIdx := sub.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglfAdd3(mglfMul3(u, ca), mglfMul3(v, sa))
			sub.addVertex(mglfAdd3(p0, mglfMul3(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := sub.addVertex(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglfAdd3(mglfMul3(u, ca), mglfMul3(v, sa))
			sub.addVertex(mglfAdd3(p1, mglfMul3(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mglfAddSphere(sub *mglfSubmesh, center mglfVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 4 {
		segs = 4
	}
	baseIdx := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			p := mglfVec3{
				center.x + rx*nx,
				center.y + ry*ny,
				center.z + rz*nz,
			}
			n := mglfNorm3(mglfVec3{nx / rx, ny / ry, nz / rz})
			sub.addVertex(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := baseIdx + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			if r > 0 {
				sub.addTri(a, b, d)
			}
			if r < rings-1 {
				sub.addTri(b, c, d)
			}
		}
	}
}

func mglfAddTorus(sub *mglfSubmesh, center, axis mglfVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	u, v, w := mglfOrthoBasis(axis)
	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * tu
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := mglfAdd3(mglfMul3(u, ct), mglfMul3(v, st))
		ringCenter := mglfAdd3(center, mglfMul3(ringDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * tv
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mglfAdd3(mglfMul3(ringDir, cp), mglfMul3(w, sp))
			p := mglfAdd3(ringCenter, mglfMul3(n, minorR))
			sub.addVertex(p, n, tu, tv)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
}

func mglfAddGolfBall(sub *mglfSubmesh, center mglfVec3, radius float64) {
	mglfAddSphere(sub, center, radius, radius, radius, 8, 12)
}

func mglfAddFlagstickAndFlag(slots *[mglfSlotCount]*mglfSubmesh, base mglfVec3, height float64, rng *mglfRNG) {
	stick := slots[mglfSlotFlagstick]
	chrome := slots[mglfSlotChrome]
	flag := slots[mglfSlotFlag]

	// Cup liner and rim seated at base.
	cupR := 0.056
	mglfAddCylinder(chrome, mglfVec3{base.x, base.y - 0.08, base.z}, mglfVec3{base.x, base.y + 0.004, base.z}, cupR, cupR, 18, true, false)
	mglfAddTorus(chrome, mglfVec3{base.x, base.y + 0.004, base.z}, mglfVec3{0, 1, 0}, cupR, 0.006, 18, 8)
	// Dark interior cup bottom.
	mglfAddCylinder(slots[mglfSlotRubber], mglfVec3{base.x, base.y - 0.075, base.z}, mglfVec3{base.x, base.y - 0.045, base.z}, cupR*0.92, cupR*0.92, 16, true, true)

	// Chrome base ferrule + fiberglass pole + top finial.
	top := mglfVec3{base.x, base.y + height, base.z}
	mglfAddCylinder(chrome, mglfVec3{base.x, base.y - 0.04, base.z}, mglfVec3{base.x, base.y + 0.08, base.z}, 0.011, 0.010, 10, true, true)
	mglfAddCylinder(stick, mglfVec3{base.x, base.y + 0.08, base.z}, top, 0.0095, 0.007, 12, false, true)
	mglfAddSphere(chrome, mglfVec3{top.x, top.y + 0.012, top.z}, 0.013, 0.015, 0.013, 6, 10)

	// Fluttering cloth flag attached near top.
	flagH := math.Min(0.36, math.Max(0.18, height*0.18))
	flagW := flagH * 1.45
	yTop := top.y - 0.03
	yBot := yTop - flagH
	phase := rng.float64() * 2.0 * math.Pi

	// Sleeve rings around pole.
	mglfAddTorus(flag, mglfVec3{base.x, yTop - 0.01, base.z}, mglfVec3{0, 1, 0}, 0.011, 0.004, 10, 6)
	mglfAddTorus(flag, mglfVec3{base.x, yBot + 0.01, base.z}, mglfVec3{0, 1, 0}, 0.011, 0.004, 10, 6)

	nxSeg := 10
	nySeg := 4
	thick := 0.003
	pts := make([][]mglfVec3, nxSeg+1)
	for ix := 0; ix <= nxSeg; ix++ {
		u := float64(ix) / float64(nxSeg)
		pts[ix] = make([]mglfVec3, nySeg+1)
		x := base.x + 0.010 + u*flagW
		// Breeze wave increasing from pole to trailing edge.
		wave := math.Sin(u*math.Pi*2.2+phase) * 0.045 * u
		droop := -0.025 * u * u
		for iy := 0; iy <= nySeg; iy++ {
			v := float64(iy) / float64(nySeg)
			// Slight swallowtail taper near outer edge.
			y := yBot + v*flagH + droop + (0.5-v)*0.02*u
			z := base.z + wave + math.Sin(v*math.Pi+u*2.0)*0.008*u
			pts[ix][iy] = mglfVec3{x, y, z}
		}
	}
	for ix := 0; ix < nxSeg; ix++ {
		for iy := 0; iy < nySeg; iy++ {
			p00 := pts[ix][iy]
			p10 := pts[ix+1][iy]
			p11 := pts[ix+1][iy+1]
			p01 := pts[ix][iy+1]
			// Front and back faces with slight thickness offset.
			f00 := mglfVec3{p00.x, p00.y, p00.z + thick}
			f10 := mglfVec3{p10.x, p10.y, p10.z + thick}
			f11 := mglfVec3{p11.x, p11.y, p11.z + thick}
			f01 := mglfVec3{p01.x, p01.y, p01.z + thick}
			flag.addFlatQuad(f00, f10, f11, f01)

			b00 := mglfVec3{p00.x, p00.y, p00.z - thick}
			b10 := mglfVec3{p10.x, p10.y, p10.z - thick}
			b11 := mglfVec3{p11.x, p11.y, p11.z - thick}
			b01 := mglfVec3{p01.x, p01.y, p01.z - thick}
			flag.addFlatQuad(b10, b00, b01, b11)
		}
	}
}

func mglfBuildGreen(opts mglfOptions, rng *mglfRNG, slots *[mglfSlotCount]*mglfSubmesh) {
	turf := slots[mglfSlotTurf]
	sand := slots[mglfSlotSand]
	ballSub := slots[mglfSlotFlagstick]

	rx := 2.35
	rz := 1.90
	phaseA := rng.float64() * 2.0 * math.Pi
	phaseB := rng.float64() * 2.0 * math.Pi

	cupX := 0.55
	cupZ := -0.35

	heightAt := func(x, z float64) float64 {
		nx, nz := x/rx, z/rz
		r2 := nx*nx + nz*nz
		dome := math.Max(0, 1.0-r2)
		undul := 0.055*math.Sin(x*1.15+phaseA)*math.Cos(z*1.05+phaseB) + 0.03*math.Sin((x-z)*0.85)
		h := 0.14 + 0.12*math.Sqrt(dome) + undul*dome
		// Flatten gently around the cup.
		dx, dz := x-cupX, z-cupZ
		dCup := math.Sqrt(dx*dx + dz*dz)
		if dCup < 0.35 {
			t := dCup / 0.35
			flatH := 0.24
			h = flatH*(1.0-t*t) + h*(t*t)
		}
		return h
	}

	// Build contoured radial putting green pad.
	rings := 12
	segs := 40
	ringPts := make([][]mglfVec3, rings+1)
	for r := 0; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		ringPts[r] = make([]mglfVec3, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			// Organic kidney contour.
			wobble := 1.0 + 0.09*math.Sin(2.0*ang+0.4) + 0.05*math.Cos(3.0*ang-0.3)
			x := rx * frac * wobble * math.Cos(ang)
			z := rz * frac * wobble * math.Sin(ang)
			y := heightAt(x, z)
			if r == rings {
				y = 0.0
			} else if r == rings-1 {
				y *= 0.62
			}
			ringPts[r][s] = mglfVec3{x, y, z}
		}
	}

	// Center fan.
	centerY := heightAt(0, 0)
	centerP := mglfVec3{0, centerY, 0}
	for s := 0; s < segs; s++ {
		turf.addFlatTri(centerP, ringPts[1][s+1], ringPts[1][s])
	}
	for r := 1; r < rings; r++ {
		for s := 0; s < segs; s++ {
			turf.addFlatQuad(ringPts[r][s], ringPts[r][s+1], ringPts[r+1][s+1], ringPts[r+1][s])
		}
	}
	// Ground underside cap at y=0 for watertight base.
	botCenter := mglfVec3{0, 0, 0}
	for s := 0; s < segs; s++ {
		turf.addFlatTri(botCenter, ringPts[rings][s], ringPts[rings][s+1])
	}

	// Cup, flagstick, and fluttering flag.
	cupY := heightAt(cupX, cupZ)
	mglfAddFlagstickAndFlag(slots, mglfVec3{cupX, cupY, cupZ}, opts.FlagHeight, rng)

	// Optional sand bunker nestled along the front-left flank.
	if opts.Bunker {
		bx, bz := -1.55, 1.15
		brx, brz := 0.92, 0.56
		bRings := 6
		bSegs := 28
		bPts := make([][]mglfVec3, bRings+1)
		for r := 0; r <= bRings; r++ {
			frac := float64(r) / float64(bRings)
			bPts[r] = make([]mglfVec3, bSegs+1)
			for s := 0; s <= bSegs; s++ {
				ang := 2.0 * math.Pi * float64(s) / float64(bSegs)
				kidney := 1.0 + 0.16*math.Sin(2.0*ang-0.5)
				lx := brx * frac * kidney * math.Cos(ang)
				lz := brz * frac * kidney * math.Sin(ang)
				// Rotate bunker slightly to hug green contour.
				ca, sa := math.Cos(0.55), math.Sin(0.55)
				wx := bx + lx*ca - lz*sa
				wz := bz + lx*sa + lz*ca
				// Dish profile: raised outer rim, recessed sand bed, raked ripples.
				var wy float64
				switch {
				case r == bRings:
					wy = 0.0
				case r == bRings-1:
					wy = 0.13
				default:
					dish := 0.04 + 0.08*frac*frac
					rake := 0.008 * math.Sin(lx*18.0)
					wy = dish + rake
				}
				bPts[r][s] = mglfVec3{wx, wy, wz}
			}
		}
		sandCenter := mglfVec3{bx, 0.045, bz}
		for s := 0; s < bSegs; s++ {
			sand.addFlatTri(sandCenter, bPts[1][s+1], bPts[1][s])
		}
		for r := 1; r < bRings; r++ {
			for s := 0; s < bSegs; s++ {
				sand.addFlatQuad(bPts[r][s], bPts[r][s+1], bPts[r+1][s+1], bPts[r+1][s])
			}
		}
	}

	// Place golf balls along approach lines toward the cup.
	ballR := 0.028
	for i := 0; i < opts.Balls; i++ {
		ang := -2.3 + rng.float64()*4.4
		dist := 0.35 + rng.float64()*1.25
		x := cupX + math.Cos(ang)*dist
		z := cupZ + math.Sin(ang)*dist
		// Clamp inside green ellipse.
		if (x*x)/(rx*rx*0.65)+(z*z)/(rz*rz*0.65) > 1.0 {
			x *= 0.68
			z *= 0.68
		}
		y := heightAt(x, z) + ballR
		mglfAddGolfBall(ballSub, mglfVec3{x, y, z}, ballR)
	}
}

func mglfAddClub(slots *[mglfSlotCount]*mglfSubmesh, base mglfVec3, dir mglfVec3, length float64, kind int) {
	chrome := slots[mglfSlotChrome]
	rubber := slots[mglfSlotRubber]
	flag := slots[mglfSlotFlag]
	cartBody := slots[mglfSlotCartBody]

	d := mglfNorm3(dir)
	gripEnd := mglfAdd3(base, mglfMul3(d, length*0.24))
	headBase := mglfAdd3(base, mglfMul3(d, length))

	// Rubber grip + chrome shaft.
	mglfAddCylinder(rubber, base, gripEnd, 0.011, 0.010, 8, true, true)
	mglfAddCylinder(chrome, gripEnd, headBase, 0.0065, 0.0055, 8, false, true)

	// Lateral direction for club head toe.
	side, _, _ := mglfOrthoBasis(d)
	switch kind {
	case 0: // Driver / fairway wood
		headCenter := mglfAdd3(headBase, mglfMul3(side, 0.042))
		mglfAddSphere(flag, headCenter, 0.056, 0.036, 0.044, 8, 12)
		mglfAddCylinder(chrome, headBase, headCenter, 0.009, 0.012, 8, true, true)
	case 1: // Putter mallet
		headCenter := mglfAdd3(headBase, mglfMul3(side, 0.040))
		mglfAddOrientedBox(cartBody, headCenter, mglfVec3{0.048, 0.014, 0.022}, 0.1, 0, 0.15)
	default: // Iron / wedge
		headCenter := mglfAdd3(headBase, mglfMul3(side, 0.036))
		mglfAddOrientedBox(chrome, headCenter, mglfVec3{0.044, 0.022, 0.009}, 0.18, 0, 0.2)
	}
}

func mglfAddGolfBagAssembly(slots *[mglfSlotCount]*mglfSubmesh, origin mglfVec3, tiltZ float64, clubs int, withStand bool, scale float64) {
	bagSub := slots[mglfSlotBag]
	chrome := slots[mglfSlotChrome]
	rubber := slots[mglfSlotRubber]
	flag := slots[mglfSlotFlag]

	bagH := 0.88 * scale
	baseR := 0.135 * scale
	topR := 0.125 * scale

	// Axis tilted by tiltZ around Z.
	axis := mglfVec3{math.Sin(tiltZ), math.Cos(tiltZ), 0}
	p0 := mglfAdd3(origin, mglfVec3{0, 0.03 * scale, 0})
	p1 := mglfAdd3(p0, mglfMul3(axis, bagH))

	// Rubber molded base + main leather cylinder + top collar.
	mglfAddCylinder(rubber, origin, p0, baseR*1.04, baseR*1.02, 18, true, true)
	mglfAddCylinder(bagSub, p0, p1, baseR, topR, 20, false, true)
	mglfAddTorus(rubber, p1, axis, topR*0.98, 0.014*scale, 18, 8)
	// Accent stripe bands.
	mid1 := mglfAdd3(p0, mglfMul3(axis, bagH*0.72))
	mid2 := mglfAdd3(p0, mglfMul3(axis, bagH*0.78))
	mglfAddCylinder(flag, mid1, mid2, baseR*1.01, topR*1.03, 20, false, false)

	// Front ball pocket & side apparel pocket.
	fwd := mglfVec3{math.Cos(tiltZ), -math.Sin(tiltZ), 0}
	frontPocketC := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.36)), mglfMul3(fwd, baseR*0.92))
	mglfAddOrientedBox(bagSub, frontPocketC, mglfVec3{0.055 * scale, 0.22 * scale, 0.085 * scale}, 0, 0, -tiltZ)
	ballPocketC := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.18)), mglfMul3(fwd, baseR*1.08))
	mglfAddOrientedBox(flag, ballPocketC, mglfVec3{0.045 * scale, 0.10 * scale, 0.068 * scale}, 0, 0, -tiltZ)

	// Side pockets.
	for _, sgn := range []float64{-1, 1} {
		sideC := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.44)), mglfVec3{0, 0, sgn * baseR * 0.92})
		mglfAddOrientedBox(bagSub, sideC, mglfVec3{0.072 * scale, 0.24 * scale, 0.036 * scale}, 0, 0, -tiltZ)
	}

	// Carry strap arch on the back.
	strapTop := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.86)), mglfMul3(fwd, -baseR*1.05))
	strapBot := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.26)), mglfMul3(fwd, -baseR*1.05))
	mglfAddCylinder(rubber, strapTop, strapBot, 0.016*scale, 0.016*scale, 8, true, true)

	// Optional deployable kickstand legs.
	if withStand {
		hinge := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.82)), mglfMul3(fwd, baseR*0.95))
		for _, sgn := range []float64{-1, 1} {
			foot := mglfVec3{origin.x + 0.44*scale, origin.y + 0.012*scale, origin.z + sgn*0.24*scale}
			mglfAddCylinder(chrome, hinge, foot, 0.009*scale, 0.008*scale, 8, true, true)
			mglfAddSphere(rubber, foot, 0.018*scale, 0.014*scale, 0.018*scale, 6, 8)
		}
	}

	// Populate clubs fanning out of the top divider.
	if clubs < 1 {
		clubs = 1
	}
	uAxis, vAxis, _ := mglfOrthoBasis(axis)
	for i := 0; i < clubs; i++ {
		t := 0.0
		if clubs > 1 {
			t = float64(i)/float64(clubs-1) - 0.5
		}
		ringAng := float64(i) * 2.3999632 // golden angle distribution
		rad := topR * 0.62 * math.Sqrt(float64(i+1)/float64(clubs+1))
		offset := mglfAdd3(mglfMul3(uAxis, math.Cos(ringAng)*rad), mglfMul3(vAxis, math.Sin(ringAng)*rad))
		clubBase := mglfAdd3(mglfAdd3(p0, mglfMul3(axis, bagH*0.62)), offset)
		fan := mglfAdd3(mglfMul3(uAxis, math.Cos(ringAng)*0.12), mglfMul3(vAxis, math.Sin(ringAng)*0.12))
		clubDir := mglfNorm3(mglfAdd3(axis, fan))

		kind := 2 // iron
		shaftLen := (0.48 + (0.5-math.Abs(t))*0.10) * scale
		if i < 2 && clubs >= 3 {
			kind = 0 // driver/wood
			shaftLen = (0.64 - float64(i)*0.04) * scale
		} else if i == clubs-1 {
			kind = 1 // putter
			shaftLen = 0.42 * scale
		}
		mglfAddClub(slots, clubBase, clubDir, shaftLen, kind)
	}
}

func mglfBuildBag(opts mglfOptions, rng *mglfRNG, slots *[mglfSlotCount]*mglfSubmesh) {
	// Small circular turf mat display base so the stand bag reads cleanly in any scene.
	turf := slots[mglfSlotTurf]
	mglfAddCylinder(turf, mglfVec3{0.12, 0, 0}, mglfVec3{0.12, 0.02, 0}, 0.52, 0.50, 28, true, true)
	mglfAddGolfBagAssembly(slots, mglfVec3{-0.06, 0.02, 0}, -0.22, opts.Clubs, true, 1.0)

	// Place loose golf balls beside the stand bag.
	ballR := 0.024
	for i := 0; i < opts.Balls; i++ {
		ang := 0.3 + float64(i)*0.85 + rng.float64()*0.2
		dist := 0.24 + rng.float64()*0.18
		bx := 0.12 + math.Cos(ang)*dist
		bz := math.Sin(ang) * dist
		mglfAddGolfBall(slots[mglfSlotFlagstick], mglfVec3{bx, 0.02 + ballR, bz}, ballR)
	}
}

func mglfBuildCart(opts mglfOptions, rng *mglfRNG, slots *[mglfSlotCount]*mglfSubmesh) {
	body := slots[mglfSlotCartBody]
	rubber := slots[mglfSlotRubber]
	chrome := slots[mglfSlotChrome]
	leather := slots[mglfSlotBag]
	flag := slots[mglfSlotFlag]
	stick := slots[mglfSlotFlagstick]

	wheelR := 0.23
	wheelW := 0.15
	halfTrack := 0.56
	frontX := 0.82
	rearX := -0.82

	// 4 wheels (rubber tire torus + sidewall + chrome hub/rim).
	wheelCoords := [4][2]float64{
		{frontX, -halfTrack},
		{frontX, halfTrack},
		{rearX, -halfTrack},
		{rearX, halfTrack},
	}
	for _, wc := range wheelCoords {
		c := mglfVec3{wc[0], wheelR, wc[1]}
		mglfAddTorus(rubber, c, mglfVec3{0, 0, 1}, wheelR*0.72, wheelR*0.28, 22, 10)
		mglfAddCylinder(rubber, mglfVec3{c.x, c.y, c.z - wheelW*0.42}, mglfVec3{c.x, c.y, c.z + wheelW*0.42}, wheelR*0.66, wheelR*0.66, 20, true, true)
		mglfAddCylinder(chrome, mglfVec3{c.x, c.y, c.z - wheelW*0.48}, mglfVec3{c.x, c.y, c.z + wheelW*0.48}, wheelR*0.40, wheelR*0.40, 16, true, true)
		mglfAddSphere(chrome, mglfVec3{c.x, c.y, c.z + math.Copysign(wheelW*0.50, wc[1])}, 0.045, 0.045, 0.025, 6, 10)
	}

	// Front & rear axles.
	mglfAddCylinder(chrome, mglfVec3{frontX, wheelR, -halfTrack}, mglfVec3{frontX, wheelR, halfTrack}, 0.032, 0.032, 10, false, false)
	mglfAddCylinder(chrome, mglfVec3{rearX, wheelR, -halfTrack}, mglfVec3{rearX, wheelR, halfTrack}, 0.038, 0.038, 10, false, false)

	// Chassis floorboard & bumpers.
	mglfAddBox(rubber, mglfVec3{0.0, 0.34, 0.0}, mglfVec3{2.18, 0.09, 1.06})
	mglfAddBox(rubber, mglfVec3{1.18, 0.36, 0.0}, mglfVec3{0.14, 0.12, 1.12})  // front bumper
	mglfAddBox(rubber, mglfVec3{-1.16, 0.36, 0.0}, mglfVec3{0.14, 0.12, 1.12}) // rear bumper

	// Sculpted front hood/cowl & side rocker panels.
	mglfAddBox(body, mglfVec3{0.82, 0.58, 0.0}, mglfVec3{0.68, 0.40, 1.06})
	mglfAddOrientedBox(body, mglfVec3{0.86, 0.80, 0.0}, mglfVec3{0.34, 0.06, 0.52}, 0, 0, -0.18)
	// Headlights.
	for _, sgn := range []float64{-1, 1} {
		mglfAddSphere(stick, mglfVec3{1.15, 0.62, sgn * 0.34}, 0.03, 0.06, 0.08, 6, 10)
	}
	// Side skirts.
	for _, sgn := range []float64{-1, 1} {
		mglfAddBox(body, mglfVec3{0.0, 0.44, sgn * 0.51}, mglfVec3{1.10, 0.18, 0.08})
	}
	// Rear motor housing under seat.
	mglfAddBox(body, mglfVec3{-0.46, 0.58, 0.0}, mglfVec3{0.72, 0.42, 1.06})
	// Accent trim stripe along sides.
	for _, sgn := range []float64{-1, 1} {
		mglfAddBox(flag, mglfVec3{0.16, 0.54, sgn * 0.545}, mglfVec3{1.82, 0.05, 0.02})
	}

	// Bench seat cushion, backrest, and chrome hip restraints.
	mglfAddBox(leather, mglfVec3{-0.26, 0.84, 0.0}, mglfVec3{0.52, 0.13, 1.02})
	mglfAddOrientedBox(leather, mglfVec3{-0.52, 1.12, 0.0}, mglfVec3{0.07, 0.22, 0.49}, 0, 0, 0.14)
	for _, sgn := range []float64{-1, 1} {
		mglfAddCylinder(chrome, mglfVec3{-0.06, 0.84, sgn * 0.50}, mglfVec3{-0.06, 1.02, sgn * 0.50}, 0.014, 0.014, 8, true, true)
		mglfAddCylinder(chrome, mglfVec3{-0.06, 1.02, sgn * 0.50}, mglfVec3{-0.48, 1.02, sgn * 0.50}, 0.014, 0.014, 8, true, true)
	}

	// Dashboard, steering column, steering wheel, and pedals.
	mglfAddBox(rubber, mglfVec3{0.52, 0.82, 0.0}, mglfVec3{0.18, 0.12, 0.98})
	mglfAddCylinder(chrome, mglfVec3{0.56, 0.40, -0.24}, mglfVec3{0.24, 1.04, -0.24}, 0.022, 0.020, 10, true, true)
	wheelC := mglfVec3{0.22, 1.06, -0.24}
	wheelAxis := mglfNorm3(mglfVec3{-0.45, 0.88, 0})
	mglfAddTorus(rubber, wheelC, wheelAxis, 0.16, 0.018, 20, 8)
	mglfAddCylinder(rubber, wheelC, mglfAdd3(wheelC, mglfVec3{0, 0, 0.15}), 0.012, 0.012, 6, true, true)
	mglfAddCylinder(rubber, wheelC, mglfAdd3(wheelC, mglfVec3{0, 0, -0.15}), 0.012, 0.012, 6, true, true)
	mglfAddOrientedBox(rubber, mglfVec3{0.44, 0.41, -0.18}, mglfVec3{0.06, 0.015, 0.04}, 0, 0, -0.45)
	mglfAddOrientedBox(rubber, mglfVec3{0.44, 0.41, -0.30}, mglfVec3{0.06, 0.015, 0.04}, 0, 0, -0.45)

	// Canopy roof struts (front A-pillars and rear C-pillars).
	roofY := 1.84
	for _, sgn := range []float64{-1, 1} {
		mglfAddCylinder(chrome, mglfVec3{0.66, 0.78, sgn * 0.48}, mglfVec3{0.52, roofY, sgn * 0.48}, 0.018, 0.018, 10, true, true)
		mglfAddCylinder(chrome, mglfVec3{-0.76, 0.78, sgn * 0.48}, mglfVec3{-0.78, roofY, sgn * 0.48}, 0.018, 0.018, 10, true, true)
	}
	// Windshield frame and clear-ish glossy pane.
	mglfAddBox(chrome, mglfVec3{0.58, 1.32, 0.0}, mglfVec3{0.025, 0.025, 0.96}) // fold bar
	mglfAddOrientedBox(stick, mglfVec3{0.59, 1.31, 0.0}, mglfVec3{0.012, 0.48, 0.45}, 0, 0, 0.13)

	// Contoured canopy roof.
	mglfAddBox(body, mglfVec3{-0.14, roofY + 0.04, 0.0}, mglfVec3{1.62, 0.07, 1.12})
	mglfAddBox(body, mglfVec3{-0.14, roofY + 0.08, 0.0}, mglfVec3{1.44, 0.04, 0.98})

	// Rear dual bag rack platform and strap bar.
	mglfAddBox(rubber, mglfVec3{-0.96, 0.42, 0.0}, mglfVec3{0.34, 0.06, 0.96})
	mglfAddCylinder(chrome, mglfVec3{-0.78, 1.12, -0.46}, mglfVec3{-0.78, 1.12, 0.46}, 0.016, 0.016, 8, true, true)

	// Two golf bags mounted in the rear bag well.
	leftClubs := (opts.Clubs + 1) / 2
	rightClubs := opts.Clubs - leftClubs
	if rightClubs < 1 {
		rightClubs = 1
	}
	mglfAddGolfBagAssembly(slots, mglfVec3{-0.95, 0.45, -0.22}, -0.06, leftClubs, false, 0.85)
	mglfAddGolfBagAssembly(slots, mglfVec3{-0.95, 0.45, 0.22}, -0.06, rightClubs, false, 0.85)

	// Optional golf balls sitting in the dashboard tray.
	ballR := 0.021
	trayBalls := opts.Balls
	if trayBalls > 6 {
		trayBalls = 6
	}
	for i := 0; i < trayBalls; i++ {
		z := 0.08 + float64(i)*0.062 + (rng.float64()-0.5)*0.008
		mglfAddGolfBall(stick, mglfVec3{0.52, 0.88 + ballR, z}, ballR)
	}
}

func mglfBuildTeebox(opts mglfOptions, rng *mglfRNG, slots *[mglfSlotCount]*mglfSubmesh) {
	turf := slots[mglfSlotTurf]
	sand := slots[mglfSlotSand]
	body := slots[mglfSlotCartBody]
	chrome := slots[mglfSlotChrome]
	bag := slots[mglfSlotBag]
	flag := slots[mglfSlotFlag]
	rubber := slots[mglfSlotRubber]
	stick := slots[mglfSlotFlagstick]

	// Elevated terraced teeing ground pad with sloped skirt.
	topH := 0.16
	topW, topD := 3.20, 2.10
	botW, botD := 3.70, 2.55
	hwT, hdT := topW*0.5, topD*0.5
	hwB, hdB := botW*0.5, botD*0.5

	t0 := mglfVec3{-hwT, topH, -hdT}
	t1 := mglfVec3{hwT, topH, -hdT}
	t2 := mglfVec3{hwT, topH, hdT}
	t3 := mglfVec3{-hwT, topH, hdT}
	b0 := mglfVec3{-hwB, 0, -hdB}
	b1 := mglfVec3{hwB, 0, -hdB}
	b2 := mglfVec3{hwB, 0, hdB}
	b3 := mglfVec3{-hwB, 0, hdB}

	turf.addFlatQuad(t3, t2, t1, t0) // top +Y
	turf.addFlatQuad(b0, b1, b2, b3) // bottom -Y
	turf.addFlatQuad(b0, t0, t1, b1) // -Z slope
	turf.addFlatQuad(b1, t1, t2, b2) // +X slope
	turf.addFlatQuad(b2, t2, t3, b3) // +Z slope
	turf.addFlatQuad(b3, t3, t0, b0) // -X slope

	// Pair of tee markers defining the teeing line.
	for _, sgn := range []float64{-1, 1} {
		mx := sgn * 0.95
		mz := 0.25
		mglfAddCylinder(chrome, mglfVec3{mx, topH, mz}, mglfVec3{mx, topH + 0.05, mz}, 0.010, 0.010, 8, true, true)
		mglfAddSphere(flag, mglfVec3{mx, topH + 0.095, mz}, 0.068, 0.058, 0.068, 8, 14)
	}

	// Ball washer pedestal on the right side of the tee box.
	wx, wz := 1.48, -0.58
	mglfAddCylinder(rubber, mglfVec3{wx, topH, wz}, mglfVec3{wx, topH + 0.04, wz}, 0.14, 0.12, 16, true, true)
	mglfAddCylinder(chrome, mglfVec3{wx, topH + 0.04, wz}, mglfVec3{wx, topH + 0.84, wz}, 0.028, 0.028, 12, false, true)
	mglfAddBox(body, mglfVec3{wx, topH + 0.98, wz}, mglfVec3{0.20, 0.28, 0.18})
	mglfAddCylinder(chrome, mglfVec3{wx, topH + 1.12, wz}, mglfVec3{wx, topH + 1.24, wz}, 0.012, 0.012, 8, false, true)
	mglfAddSphere(flag, mglfVec3{wx, topH + 1.26, wz}, 0.028, 0.028, 0.028, 6, 10)
	// Towel loop.
	mglfAddTorus(chrome, mglfVec3{wx - 0.12, topH + 0.72, wz}, mglfVec3{0, 0, 1}, 0.045, 0.006, 14, 6)

	// Yardage plaque / hole sign on the left side.
	px, pz := -1.42, -0.62
	mglfAddBox(bag, mglfVec3{px, topH + 0.36, pz}, mglfVec3{0.18, 0.72, 0.18})
	mglfAddOrientedBox(bag, mglfVec3{px, topH + 0.78, pz}, mglfVec3{0.24, 0.04, 0.18}, 0.42, 0, 0)
	mglfAddOrientedBox(body, mglfVec3{px, topH + 0.81, pz + 0.015}, mglfVec3{0.20, 0.015, 0.14}, 0.42, 0, 0)
	mglfAddOrientedBox(flag, mglfVec3{px, topH + 0.825, pz + 0.025}, mglfVec3{0.14, 0.008, 0.03}, 0.42, 0, 0)

	// Optional divot sand box beside the tee.
	if opts.Bunker {
		dx, dz := 1.48, 0.36
		mglfAddBox(bag, mglfVec3{dx, topH + 0.16, dz}, mglfVec3{0.34, 0.32, 0.34})
		mglfAddBox(sand, mglfVec3{dx, topH + 0.31, dz}, mglfVec3{0.28, 0.04, 0.28})
	}

	// Place golf balls on wooden tees along the teeing area.
	ballR := 0.024
	for i := 0; i < opts.Balls; i++ {
		tx := (rng.float64() - 0.5) * 1.45
		tz := 0.12 + (rng.float64()-0.5)*0.45
		teeH := 0.045
		mglfAddCylinder(stick, mglfVec3{tx, topH, tz}, mglfVec3{tx, topH + teeH, tz}, 0.004, 0.008, 6, false, true)
		mglfAddGolfBall(stick, mglfVec3{tx, topH + teeH + ballR*0.9, tz}, ballR)
	}
}

func mglfBuildRange(opts mglfOptions, rng *mglfRNG, slots *[mglfSlotCount]*mglfSubmesh) {
	turf := slots[mglfSlotTurf]
	rubber := slots[mglfSlotRubber]
	body := slots[mglfSlotCartBody]
	chrome := slots[mglfSlotChrome]
	bag := slots[mglfSlotBag]
	flag := slots[mglfSlotFlag]
	stick := slots[mglfSlotFlagstick]

	// Driving range hitting mat (rubber base + dense turf top + alignment stripe).
	matW, matD := 1.52, 1.52
	mglfAddBox(rubber, mglfVec3{0, 0.015, 0}, mglfVec3{matW, 0.03, matD})
	mglfAddBox(turf, mglfVec3{0, 0.038, 0}, mglfVec3{matW - 0.04, 0.018, matD - 0.04})
	mglfAddBox(stick, mglfVec3{0, 0.049, 0.35}, mglfVec3{matW - 0.14, 0.004, 0.028})

	// Rubber hitting tee protruding from mat.
	teeX, teeZ := 0.22, -0.34
	teeTopY := 0.047 + 0.055
	mglfAddCylinder(rubber, mglfVec3{teeX, 0.047, teeZ}, mglfVec3{teeX, teeTopY, teeZ}, 0.016, 0.009, 10, false, true)

	// Ball pyramid tray next to the mat.
	trayX, trayZ := -1.10, -0.25
	mglfAddBox(rubber, mglfVec3{trayX, 0.025, trayZ}, mglfVec3{0.46, 0.05, 0.46})
	mglfAddBox(body, mglfVec3{trayX, 0.06, trayZ - 0.21}, mglfVec3{0.46, 0.05, 0.04})
	mglfAddBox(body, mglfVec3{trayX, 0.06, trayZ + 0.21}, mglfVec3{0.46, 0.05, 0.04})
	mglfAddBox(body, mglfVec3{trayX - 0.21, 0.06, trayZ}, mglfVec3{0.04, 0.05, 0.42})
	mglfAddBox(body, mglfVec3{trayX + 0.21, 0.06, trayZ}, mglfVec3{0.04, 0.05, 0.42})

	// Place one ball on the rubber tee if balls > 0, and stack the rest in a pyramid in the tray.
	ballR := 0.026
	placed := 0
	if opts.Balls > 0 {
		mglfAddGolfBall(stick, mglfVec3{teeX, teeTopY + ballR*0.92, teeZ}, ballR)
		placed++
	}
	// Triangular pyramid layers: 4x4=16 (or 3x3=9, 2x2=4, 1x1=1 => 30 capacity).
	layerSizes := []int{4, 3, 2, 1}
	spacing := ballR * 2.04
	for layerIdx, n := range layerSizes {
		if placed >= opts.Balls {
			break
		}
		ly := 0.05 + ballR + float64(layerIdx)*ballR*1.52
		offset := float64(n-1) * 0.5 * spacing
		for r := 0; r < n && placed < opts.Balls; r++ {
			for c := 0; c < n && placed < opts.Balls; c++ {
				bx := trayX - offset + float64(c)*spacing + (rng.float64()-0.5)*0.002
				bz := trayZ - offset + float64(r)*spacing + (rng.float64()-0.5)*0.002
				mglfAddGolfBall(stick, mglfVec3{bx, ly, bz}, ballR)
				placed++
			}
		}
	}

	// Bay divider panel along +X side of the hitting bay.
	divX := 1.18
	mglfAddBox(rubber, mglfVec3{divX, 0.02, -0.70}, mglfVec3{0.34, 0.04, 0.14})
	mglfAddBox(rubber, mglfVec3{divX, 0.02, 0.70}, mglfVec3{0.34, 0.04, 0.14})
	mglfAddCylinder(chrome, mglfVec3{divX, 0.04, -0.70}, mglfVec3{divX, 0.92, -0.70}, 0.022, 0.022, 10, false, true)
	mglfAddCylinder(chrome, mglfVec3{divX, 0.04, 0.70}, mglfVec3{divX, 0.92, 0.70}, 0.022, 0.022, 10, false, true)
	mglfAddCylinder(chrome, mglfVec3{divX, 0.92, -0.70}, mglfVec3{divX, 0.92, 0.70}, 0.022, 0.022, 10, true, true)
	mglfAddBox(bag, mglfVec3{divX, 0.50, 0.0}, mglfVec3{0.05, 0.72, 1.36})
	mglfAddBox(flag, mglfVec3{divX - 0.03, 0.74, 0.0}, mglfVec3{0.015, 0.10, 1.24})

	// Optional sand practice strip along the front edge when bunker is enabled.
	if opts.Bunker {
		mglfAddBox(slots[mglfSlotSand], mglfVec3{0, 0.02, -0.96}, mglfVec3{1.50, 0.04, 0.34})
	}
}

func mglfBuildMinigolf(opts mglfOptions, rng *mglfRNG, slots *[mglfSlotCount]*mglfSubmesh) {
	turf := slots[mglfSlotTurf]
	rubber := slots[mglfSlotRubber]
	bag := slots[mglfSlotBag]
	body := slots[mglfSlotCartBody]
	flag := slots[mglfSlotFlag]
	chrome := slots[mglfSlotChrome]
	stick := slots[mglfSlotFlagstick]

	laneLen := 4.40
	laneW := 1.26
	deckH := 0.06
	railH := 0.16
	railW := 0.08

	// Lane rubber foundation and turf carpet.
	mglfAddBox(rubber, mglfVec3{0, 0.02, 0}, mglfVec3{laneLen + 0.16, 0.04, laneW + 0.16})
	mglfAddBox(turf, mglfVec3{0, deckH - 0.01, 0}, mglfVec3{laneLen, 0.02, laneW})

	// Raised wooden perimeter bumper rails.
	mglfAddBox(bag, mglfVec3{0, railH * 0.5, -(laneW*0.5 + railW*0.5)}, mglfVec3{laneLen + 2*railW, railH, railW})
	mglfAddBox(bag, mglfVec3{0, railH * 0.5, laneW*0.5 + railW*0.5}, mglfVec3{laneLen + 2*railW, railH, railW})
	mglfAddBox(bag, mglfVec3{-(laneLen*0.5 + railW*0.5), railH * 0.5, 0}, mglfVec3{railW, railH, laneW})
	mglfAddBox(bag, mglfVec3{laneLen*0.5 + railW*0.5, railH * 0.5, 0}, mglfVec3{railW, railH, laneW})

	// Tee-off rubber mat near -X end.
	mglfAddBox(rubber, mglfVec3{-1.65, deckH + 0.008, 0}, mglfVec3{0.42, 0.016, 0.68})

	// Whimsical ramp & arch obstacle in the center of the lane.
	rampH := 0.14
	rampTopLen := 0.44
	rampSlopeLen := 0.52
	rampW := laneW - 0.04

	// Center flat bridge deck.
	mglfAddBox(turf, mglfVec3{0, deckH + rampH*0.5, 0}, mglfVec3{rampTopLen, rampH, rampW})

	// Sloped entry and exit wedges.
	for _, sgn := range []float64{-1, 1} {
		xInner := sgn * rampTopLen * 0.5
		xOuter := sgn * (rampTopLen*0.5 + rampSlopeLen)
		z0, z1 := -rampW*0.5, rampW*0.5
		y0, y1 := deckH, deckH+rampH
		if sgn < 0 {
			turf.addFlatQuad(mglfVec3{xOuter, y0, z1}, mglfVec3{xInner, y1, z1}, mglfVec3{xInner, y1, z0}, mglfVec3{xOuter, y0, z0})
			body.addFlatTri(mglfVec3{xOuter, y0, z1}, mglfVec3{xInner, y0, z1}, mglfVec3{xInner, y1, z1})
			body.addFlatTri(mglfVec3{xOuter, y0, z0}, mglfVec3{xInner, y1, z0}, mglfVec3{xInner, y0, z0})
		} else {
			turf.addFlatQuad(mglfVec3{xInner, y1, z1}, mglfVec3{xOuter, y0, z1}, mglfVec3{xOuter, y0, z0}, mglfVec3{xInner, y1, z0})
			body.addFlatTri(mglfVec3{xInner, y0, z1}, mglfVec3{xOuter, y0, z1}, mglfVec3{xInner, y1, z1})
			body.addFlatTri(mglfVec3{xInner, y0, z0}, mglfVec3{xInner, y1, z0}, mglfVec3{xOuter, y0, z0})
		}
	}

	// Colorful arch portal spanning the bridge.
	pillarH := 0.62
	for _, sgn := range []float64{-1, 1} {
		pz := sgn * (laneW*0.5 - 0.08)
		mglfAddBox(body, mglfVec3{0, deckH + rampH + pillarH*0.5, pz}, mglfVec3{0.20, pillarH, 0.14})
		mglfAddSphere(flag, mglfVec3{0, deckH + rampH + pillarH + 0.05, pz}, 0.07, 0.07, 0.07, 6, 10)
	}
	// Semicircular arch beam across the top.
	archSegs := 12
	archR := laneW*0.5 - 0.08
	archCenterY := deckH + rampH + pillarH - 0.08
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		p0 := mglfVec3{0, archCenterY + math.Sin(a0)*archR*0.55, math.Cos(a0) * archR}
		p1 := mglfVec3{0, archCenterY + math.Sin(a1)*archR*0.55, math.Cos(a1) * archR}
		target := body
		if i%2 == 1 {
			target = flag
		}
		mglfAddCylinder(target, p0, p1, 0.065, 0.065, 10, true, true)
	}
	// Decorative windmill vane cross on front face of arch.
	hub := mglfVec3{-0.11, archCenterY + archR*0.55 + 0.04, 0}
	mglfAddCylinder(chrome, mglfVec3{0, hub.y, 0}, hub, 0.025, 0.025, 8, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.35
		tip := mglfVec3{hub.x - 0.02, hub.y + math.Sin(ang)*0.34, math.Cos(ang) * 0.34}
		mglfAddCylinder(flag, hub, tip, 0.022, 0.032, 6, true, true)
	}

	// Optional corner sand hazard patch.
	if opts.Bunker {
		mglfAddCylinder(slots[mglfSlotSand], mglfVec3{1.15, deckH, -0.34}, mglfVec3{1.15, deckH + 0.015, -0.34}, 0.24, 0.22, 16, false, true)
	}

	// Cup and miniature flagstick near +X end.
	miniFlagH := math.Min(opts.FlagHeight, 1.15)
	mglfAddFlagstickAndFlag(slots, mglfVec3{1.62, deckH, 0.0}, miniFlagH, rng)

	// Place golf balls on the tee-off mat and approaching the ramp.
	ballR := 0.025
	for i := 0; i < opts.Balls; i++ {
		bx := -1.65 + float64(i)*0.16 + (rng.float64()-0.5)*0.05
		if bx > -0.78 {
			bx = -1.65 + rng.float64()*0.82
		}
		bz := (rng.float64() - 0.5) * 0.62
		by := deckH + ballR
		if bx < -1.42 && math.Abs(bz) < 0.34 {
			by += 0.016
		}
		mglfAddGolfBall(stick, mglfVec3{bx, by, bz}, ballR)
	}
}

func mglfBuild(opts mglfOptions) (*scenemodel.Built, mglfReport, error) {
	var slots [mglfSlotCount]*mglfSubmesh
	for i := range slots {
		slots[i] = &mglfSubmesh{}
	}
	rng := mglfNewRNG(opts.Seed)

	switch opts.Preset {
	case "green":
		mglfBuildGreen(opts, rng, &slots)
	case "cart":
		mglfBuildCart(opts, rng, &slots)
	case "bag":
		mglfBuildBag(opts, rng, &slots)
	case "teebox":
		mglfBuildTeebox(opts, rng, &slots)
	case "range":
		mglfBuildRange(opts, rng, &slots)
	case "minigolf":
		mglfBuildMinigolf(opts, rng, &slots)
	default:
		return nil, mglfReport{}, fmt.Errorf("gen mesh golf: unsupported preset %q", opts.Preset)
	}

	// Uniformly scale all vertices and ground global minimum Y to 0.
	minY := math.Inf(1)
	for _, sub := range slots {
		for _, v := range sub.positions {
			y := float64(v.Y) * opts.Scale
			if y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	for _, sub := range slots {
		for i, v := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(v.X) * opts.Scale),
				Y: float32(float64(v.Y)*opts.Scale - minY),
				Z: float32(float64(v.Z) * opts.Scale),
			}
		}
	}

	materials := mglfThemeMaterials(opts.Color)
	parts := make([]scenemodel.Part, 0, int(mglfSlotCount))
	matNames := make([]string, 0, int(mglfSlotCount))
	for s := mglfSlot(0); s < mglfSlotCount; s++ {
		sub := slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   materials[s],
		})
		matNames = append(matNames, materials[s].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("golf_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mglfReport{}, fmt.Errorf("gen mesh golf: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"golf": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "golf",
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

	rep := mglfReport{
		Preset:     opts.Preset,
		Color:      opts.Color,
		Scale:      opts.Scale,
		Clubs:      opts.Clubs,
		Balls:      opts.Balls,
		FlagHeight: opts.FlagHeight,
		Bunker:     opts.Bunker,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mglfCleanVec3(bMin),
		BoundsMax:  mglfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mglfWriteGLB(outPath string, opts mglfOptions) (mglfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mglfReport{}, errors.New("gen mesh golf: output path is required")
	}
	built, rep, err := mglfBuild(opts)
	if err != nil {
		return mglfReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mglfReport{}, fmt.Errorf("gen mesh golf: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mglfReport{}, fmt.Errorf("gen mesh golf: mkdir: %w", err)
	}
	if err := mglfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mglfReport{}, fmt.Errorf("gen mesh golf: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mglfPalette struct {
	turf      string
	sand      string
	flagstick string
	flag      string
	bag       string
	chrome    string
	cartBody  string
	rubber    string
}

func mglfThemeMaterials(theme string) [mglfSlotCount]scenemodel.Material {
	pal := mglfPalette{
		turf:      "#2f7a38",
		sand:      "#e2d1a7",
		flagstick: "#f4f6f8",
		flag:      "#c92a2a",
		bag:       "#6b4423",
		chrome:    "#d2d8de",
		cartBody:  "#f0eee6",
		rubber:    "#222428",
	}
	switch theme {
	case "resort":
		pal = mglfPalette{
			turf:      "#388e3c",
			sand:      "#efe2c2",
			flagstick: "#f7f9fa",
			flag:      "#f2b705",
			bag:       "#1b5e7a",
			chrome:    "#cfd8dc",
			cartBody:  "#d8efe8",
			rubber:    "#262b30",
		}
	case "pro":
		pal = mglfPalette{
			turf:      "#246130",
			sand:      "#e8dec8",
			flagstick: "#f5f7fa",
			flag:      "#e8c220",
			bag:       "#1e2736",
			chrome:    "#c8d0d8",
			cartBody:  "#dde4ec",
			rubber:    "#1c1e22",
		}
	case "retro":
		pal = mglfPalette{
			turf:      "#3d834a",
			sand:      "#dfc286",
			flagstick: "#f2ead8",
			flag:      "#e05a2b",
			bag:       "#7c352c",
			chrome:    "#d8d2c6",
			cartBody:  "#c8dfc8",
			rubber:    "#2c2725",
		}
	}

	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		lin := mglfMustHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(lin[0]), Y: float32(lin[1]), Z: float32(lin[2]), W: 1},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	return [mglfSlotCount]scenemodel.Material{
		mglfSlotTurf:      makeMat("golf_turf", pal.turf, 0.88, 0.0),
		mglfSlotSand:      makeMat("golf_bunker_sand", pal.sand, 0.94, 0.0),
		mglfSlotFlagstick: makeMat("golf_fiberglass", pal.flagstick, 0.28, 0.05),
		mglfSlotFlag:      makeMat("golf_flag_cloth", pal.flag, 0.72, 0.0),
		mglfSlotBag:       makeMat("golf_leather_bag", pal.bag, 0.56, 0.04),
		mglfSlotChrome:    makeMat("golf_chrome_shaft", pal.chrome, 0.18, 0.92),
		mglfSlotCartBody:  makeMat("golf_cart_body", pal.cartBody, 0.24, 0.12),
		mglfSlotRubber:    makeMat("golf_rubber_tire", pal.rubber, 0.82, 0.04),
	}
}

type mglfRNG struct {
	state uint64
}

func mglfNewRNG(seed int64) *mglfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mglfRNG{state: s}
}

func (r *mglfRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mglfRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mglfIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mglfCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mglfCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mglfCleanZero(v[0]), mglfCleanZero(v[1]), mglfCleanZero(v[2])}
}

func mglfMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mglfSRGBToLinear(float64(r) / 255.0),
		mglfSRGBToLinear(float64(g) / 255.0),
		mglfSRGBToLinear(float64(b) / 255.0),
	}
}

func mglfSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mglfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshgolf-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
