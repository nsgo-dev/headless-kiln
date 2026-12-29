package meshli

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
	mlftDefaultPreset    = "scissor"
	mlftDefaultScale     = 1.0
	mlftDefaultElevation = 0.35
	mlftDefaultRails     = true
	mlftDefaultColor     = "yellow"
	mlftDefaultSeed      = int64(1)
)

var MeshliftCommand = &clikit.Command{
	Name:    "meshlift",
	Summary: "Generate procedural hydraulic scissor lift, two-post car lift, freight cage, pallet jack, engine hoist, and sci-fi grav-lift GLBs",
	Define:  mlftDefine,
}

type mlftOptions struct {
	Preset    string
	Scale     float64
	Elevation float64
	Rails     bool
	Color     string
	Seed      int64
}

type mlftReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Elevation float64    `json:"elevation"`
	Rails     bool       `json:"rails"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlftResult struct {
	clikit.Result
	mlftReport
}

func mlftDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		elevation float64
		rails     bool
		colorName string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mlftDefaultPreset, "lift `style`: scissor, carlift, freight, palletjack, enginehoist, or scifi; kiln gen mesh palletjack is the full version of palletjack")
	fs.Float64Var(&scale, "scale", mlftDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&elevation, "lift", mlftDefaultElevation, "normalized lift `extension` height (0.0..1.0)")
	fs.BoolVar(&rails, "rails", mlftDefaultRails, "include safety guardrails and protective barriers")
	fs.StringVar(&colorName, "color", mlftDefaultColor, "painted steel `color` scheme: yellow, blue, red, orange, or scifi")
	fs.Int64Var(&seed, "seed", mlftDefaultSeed, "deterministic PRNG `seed` for mechanical detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lift takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lift needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "scissor", "carlift", "freight", "palletjack", "enginehoist", "scifi":
		default:
			return clikit.Usagef("-style must be scissor, carlift, freight, palletjack, enginehoist, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < 0 || elevation > 1 {
			return clikit.Usagef("-lift must be finite and in [0, 1], got %v", elevation)
		}

		colorExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "color" {
				colorExplicit = true
			}
		})
		colorName = strings.ToLower(strings.TrimSpace(colorName))
		if !colorExplicit && preset == "scifi" {
			colorName = "scifi"
		}
		switch colorName {
		case "yellow", "blue", "red", "orange", "scifi":
		default:
			return clikit.Usagef("-color must be yellow, blue, red, orange, or scifi, got %q", colorName)
		}

		opts := mlftOptions{
			Preset:    preset,
			Scale:     scale,
			Elevation: elevation,
			Rails:     rails,
			Color:     colorName,
			Seed:      seed,
		}

		rep, err := mlftWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlftResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlift"},
			mlftReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, elevation=%.2f, rails=%v, color=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Elevation, rep.Rails, rep.Color, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mlftRNG struct {
	state uint64
}

func mlftNewRNG(seed int64) *mlftRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlftRNG{state: s}
}

func (r *mlftRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlftRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mlftRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mlftSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlftMeshSet struct {
	frame   *mlftSubmesh
	chrome  *mlftSubmesh
	deck    *mlftSubmesh
	rubber  *mlftSubmesh
	hazard  *mlftSubmesh
	console *mlftSubmesh
	accent  *mlftSubmesh
}

func mlftNewMeshSet() *mlftMeshSet {
	return &mlftMeshSet{
		frame:   &mlftSubmesh{},
		chrome:  &mlftSubmesh{},
		deck:    &mlftSubmesh{},
		rubber:  &mlftSubmesh{},
		hazard:  &mlftSubmesh{},
		console: &mlftSubmesh{},
		accent:  &mlftSubmesh{},
	}
}

func (s *mlftSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv := mlftNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	s.normals = append(s.normals, n32, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mlftSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[3]float64{0, 1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[3]float64{0, 0, 1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[3]float64{0, 0, -1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[3]float64{1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[3]float64{-1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

// addOrientedBox builds a rectangular bar connecting p0 and p1 with cross-section (w, t).
func (s *mlftSubmesh) addOrientedBox(p0, p1 [3]float64, w, t float64) {
	d := mlftSub3(p1, p0)
	length := mlftLen3(d)
	if length <= 1e-6 || w <= 1e-6 || t <= 1e-6 {
		return
	}
	fwd := mlftScale3(d, 1.0/length)
	upRef := [3]float64{0, 1, 0}
	if math.Abs(mlftDot3(fwd, upRef)) > 0.96 {
		upRef = [3]float64{1, 0, 0}
	}
	right := mlftNorm3(mlftCross3(fwd, upRef))
	up := mlftNorm3(mlftCross3(right, fwd))

	hw, ht := w*0.5, t*0.5
	pt := func(base [3]float64, rw, ut float64) [3]float64 {
		return [3]float64{
			base[0] + right[0]*rw + up[0]*ut,
			base[1] + right[1]*rw + up[1]*ut,
			base[2] + right[2]*rw + up[2]*ut,
		}
	}

	a0 := pt(p0, -hw, -ht)
	a1 := pt(p0, hw, -ht)
	a2 := pt(p0, hw, ht)
	a3 := pt(p0, -hw, ht)
	b0 := pt(p1, -hw, -ht)
	b1 := pt(p1, hw, -ht)
	b2 := pt(p1, hw, ht)
	b3 := pt(p1, -hw, ht)

	negUp := mlftScale3(up, -1)
	negRight := mlftScale3(right, -1)
	negFwd := mlftScale3(fwd, -1)

	// 4 side faces
	s.addQuad(a3, a2, b2, b3, up, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	s.addQuad(a1, a0, b0, b1, negUp, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	s.addQuad(a2, a1, b1, b2, right, [2]float64{0, 0}, [2]float64{t, 0}, [2]float64{t, length}, [2]float64{0, length})
	s.addQuad(a0, a3, b3, b0, negRight, [2]float64{0, 0}, [2]float64{t, 0}, [2]float64{t, length}, [2]float64{0, length})
	// 2 end caps
	s.addQuad(a0, a1, a2, a3, negFwd, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, t}, [2]float64{0, t})
	s.addQuad(b1, b0, b3, b2, fwd, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, t}, [2]float64{0, t})
}

// addCylinder builds a capped cylinder or tapered frustum between p0 and p1.
func (s *mlftSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	d := mlftSub3(p1, p0)
	length := mlftLen3(d)
	if length <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	axis := mlftScale3(d, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlftDot3(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlftNorm3(mlftCross3(axis, ref))
	vAxis := mlftNorm3(mlftCross3(axis, uAxis))

	// Side wall
	slope := (r0 - r1) / length
	sideBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := [3]float64{
			uAxis[0]*ca + vAxis[0]*sa,
			uAxis[1]*ca + vAxis[1]*sa,
			uAxis[2]*ca + vAxis[2]*sa,
		}
		n := mlftNorm3([3]float64{
			radial[0] + axis[0]*slope,
			radial[1] + axis[1]*slope,
			radial[2] + axis[2]*slope,
		})
		n32 := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		v0 := [3]float64{p0[0] + radial[0]*r0, p0[1] + radial[1]*r0, p0[2] + radial[2]*r0}
		v1 := [3]float64{p1[0] + radial[0]*r1, p1[1] + radial[1]*r1, p1[2] + radial[2]*r1}
		u := float32(i) / float32(segs)
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(v0[0]), Y: float32(v0[1]), Z: float32(v0[2])},
			math3d.Vec3{X: float32(v1[0]), Y: float32(v1[1]), Z: float32(v1[2])},
		)
		s.normals = append(s.normals, n32, n32)
		s.uvs = append(s.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: float32(length)})
	}
	for i := 0; i < segs; i++ {
		i0 := sideBase + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	// Bottom cap (p0)
	if r0 > 1e-6 {
		capN := math3d.Vec3{X: float32(-axis[0]), Y: float32(-axis[1]), Z: float32(-axis[2])}
		centerIdx := uint32(len(s.positions))
		s.positions = append(s.positions, math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])})
		s.normals = append(s.normals, capN)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			vx := p0[0] + (uAxis[0]*ca+vAxis[0]*sa)*r0
			vy := p0[1] + (uAxis[1]*ca+vAxis[1]*sa)*r0
			vz := p0[2] + (uAxis[2]*ca+vAxis[2]*sa)*r0
			s.positions = append(s.positions, math3d.Vec3{X: float32(vx), Y: float32(vy), Z: float32(vz)})
			s.normals = append(s.normals, capN)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	// Top cap (p1)
	if r1 > 1e-6 {
		capN := math3d.Vec3{X: float32(axis[0]), Y: float32(axis[1]), Z: float32(axis[2])}
		centerIdx := uint32(len(s.positions))
		s.positions = append(s.positions, math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])})
		s.normals = append(s.normals, capN)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			vx := p1[0] + (uAxis[0]*ca+vAxis[0]*sa)*r1
			vy := p1[1] + (uAxis[1]*ca+vAxis[1]*sa)*r1
			vz := p1[2] + (uAxis[2]*ca+vAxis[2]*sa)*r1
			s.positions = append(s.positions, math3d.Vec3{X: float32(vx), Y: float32(vy), Z: float32(vz)})
			s.normals = append(s.normals, capN)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

// addTorus adds a torus ring centered at (cx, cy, cz) around axis (0=X, 1=Y, 2=Z).
func (s *mlftSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, axis, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 5 {
		minSegs = 5
	}
	base := uint32(len(s.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // around X
				px, py, pz = ly, lx, lz
				rnx, rny, rnz = ny, nx, nz
			case 2: // around Z
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default: // around Y
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + px), Y: float32(cy + py), Z: float32(cz + pz)})
			s.normals = append(s.normals, math3d.Vec3{X: float32(rnx), Y: float32(rny), Z: float32(rnz)})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			s.indices = append(s.indices, a, b, b+1, a, b+1, a+1)
		}
	}
}

// mlftAddDiamondPlate adds a steel deck slab with raised diamond-plate tread ribs.
func mlftAddDiamondPlate(deck *mlftSubmesh, cx, cy, cz, sx, sy, sz float64) {
	deck.addBox(cx, cy, cz, sx, sy, sz)
	ribH := math.Min(0.006, sy*0.25)
	ribY := cy + sy*0.5 + ribH*0.5
	cols := int(math.Max(3, math.Min(10, math.Round(sx/0.22))))
	rows := int(math.Max(3, math.Min(10, math.Round(sz/0.22))))
	dx := (sx - 0.12) / float64(cols)
	dz := (sz - 0.12) / float64(rows)
	if dx <= 0.03 || dz <= 0.03 {
		return
	}
	for r := 0; r < rows; r++ {
		z := cz - sz*0.5 + 0.06 + (float64(r)+0.5)*dz
		for c := 0; c < cols; c++ {
			x := cx - sx*0.5 + 0.06 + (float64(c)+0.5)*dx
			if (r+c)%2 == 0 {
				deck.addBox(x, ribY, z, dx*0.42, ribH, dz*0.14)
			} else {
				deck.addBox(x, ribY, z, dx*0.14, ribH, dz*0.42)
			}
		}
	}
}

// mlftAddHazardStrip creates alternating yellow and black hazard blocks along a horizontal edge.
func mlftAddHazardStrip(yellowSub, blackSub *mlftSubmesh, x0, z0, x1, z1, cy, height, thickness float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	dx := x1 - x0
	dz := z1 - z0
	totalLen := math.Hypot(dx, dz)
	if totalLen <= 1e-5 {
		return
	}
	for i := 0; i < stripes; i++ {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		p0 := [3]float64{x0 + dx*t0, cy, z0 + dz*t0}
		p1 := [3]float64{x0 + dx*t1, cy, z0 + dz*t1}
		if i%2 == 0 {
			yellowSub.addOrientedBox(p0, p1, thickness, height)
		} else {
			blackSub.addOrientedBox(p0, p1, thickness, height)
		}
	}
}

// mlftAddWheel adds a rubber tire with a painted or chrome wheel hub along the X axis.
func mlftAddWheel(rubber, hub *mlftSubmesh, cx, cy, cz, radius, width float64, segs int) {
	hw := width * 0.5
	rubber.addCylinder([3]float64{cx - hw, cy, cz}, [3]float64{cx + hw, cy, cz}, radius, radius, segs)
	hub.addCylinder([3]float64{cx - hw*1.08, cy, cz}, [3]float64{cx + hw*1.08, cy, cz}, radius*0.52, radius*0.52, segs)
}

// ============================================================================
// Vector Helpers
// ============================================================================

func mlftSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlftScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlftDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlftCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlftLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlftNorm3(a [3]float64) [3]float64 {
	l := mlftLen3(a)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mlftCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mlftCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlftCleanFloat(v[0]), mlftCleanFloat(v[1]), mlftCleanFloat(v[2])}
}

// ============================================================================
// Preset Builders
// ============================================================================

// mlftBuildScissor builds a wheeled electric aerial scissor lift with crossed
// X-pantograph hydraulic linkage, diamond-plate work deck, tubular safety
// guardrails, control joystick box, and caution stripes.
func mlftBuildScissor(ms *mlftMeshSet, opts mlftOptions, rng *mlftRNG) {
	const (
		chassisW = 1.12
		chassisL = 2.25
		wheelR   = 0.19
		wheelW   = 0.11
		chassisH = 0.28
	)
	chassisBottomY := wheelR * 0.72
	chassisTopY := chassisBottomY + chassisH

	// 4 heavy industrial tires with hubs and wheel forks
	axleX := chassisW*0.5 - wheelW*0.42
	axleZ := chassisL*0.5 - 0.34
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mlftAddWheel(ms.rubber, ms.chrome, sx*axleX, wheelR, sz*axleZ, wheelR, wheelW, 14)
			ms.frame.addBox(sx*(axleX-0.02), chassisBottomY+0.02, sz*axleZ, 0.08, 0.10, 0.22)
		}
	}
	// Axles
	ms.chrome.addCylinder([3]float64{-axleX, wheelR, axleZ}, [3]float64{axleX, wheelR, axleZ}, 0.026, 0.026, 10)
	ms.chrome.addCylinder([3]float64{-axleX, wheelR, -axleZ}, [3]float64{axleX, wheelR, -axleZ}, 0.026, 0.026, 10)

	// Main wheeled chassis body & battery/hydraulic side compartments
	ms.frame.addBox(0, chassisBottomY+chassisH*0.5, 0, chassisW-0.08, chassisH, chassisL-0.08)
	ms.console.addBox(-chassisW*0.5+0.02, chassisBottomY+chassisH*0.52, 0, 0.06, chassisH*0.76, chassisL*0.52)
	ms.console.addBox(chassisW*0.5-0.02, chassisBottomY+chassisH*0.52, 0, 0.06, chassisH*0.76, chassisL*0.52)
	// Rear entry ladder rungs on chassis
	for i := 0; i < 2; i++ {
		ry := chassisBottomY + 0.08 + float64(i)*0.16
		ms.chrome.addCylinder([3]float64{-0.22, ry, -chassisL*0.5 - 0.04}, [3]float64{0.22, ry, -chassisL*0.5 - 0.04}, 0.014, 0.014, 8)
	}
	ms.frame.addBox(-0.22, chassisBottomY+0.14, -chassisL*0.5-0.02, 0.035, 0.28, 0.06)
	ms.frame.addBox(0.22, chassisBottomY+0.14, -chassisL*0.5-0.02, 0.035, 0.28, 0.06)

	// Hazard stripes along front & rear chassis bumpers
	mlftAddHazardStrip(ms.hazard, ms.rubber, -chassisW*0.48, chassisL*0.5-0.01, chassisW*0.48, chassisL*0.5-0.01, chassisBottomY+0.07, 0.09, 0.04, 8)
	mlftAddHazardStrip(ms.hazard, ms.rubber, -chassisW*0.48, -chassisL*0.5+0.01, chassisW*0.48, -chassisL*0.5+0.01, chassisBottomY+0.07, 0.09, 0.04, 8)

	// Lower scissor slide rails
	ms.deck.addBox(-chassisW*0.36, chassisTopY+0.03, 0, 0.09, 0.06, chassisL-0.28)
	ms.deck.addBox(chassisW*0.36, chassisTopY+0.03, 0, 0.09, 0.06, chassisL-0.28)

	// Crossed X-pantograph scissor linkage (3 stacked stages)
	stages := 3
	armLen := 1.72
	minAngle := 0.20 // ~11.5 deg stowed
	maxAngle := 1.02 // ~58.5 deg extended
	angle := minAngle + opts.Elevation*(maxAngle-minAngle)
	stageH := armLen * math.Sin(angle)
	spanZ := armLen * math.Cos(angle)
	scissorBaseY := chassisTopY + 0.07
	deckBottomY := scissorBaseY + float64(stages)*stageH

	for st := 0; st < stages; st++ {
		y0 := scissorBaseY + float64(st)*stageH
		y1 := y0 + stageH
		yMid := (y0 + y1) * 0.5
		zBack := -spanZ * 0.5
		zFront := spanZ * 0.5

		for _, sx := range []float64{-1, 1} {
			xOuter := sx * (chassisW*0.36 + 0.022)
			xInner := sx * (chassisW*0.36 - 0.022)

			// Outer diagonal arm (back-bottom to front-top)
			ms.frame.addOrientedBox([3]float64{xOuter, y0, zBack}, [3]float64{xOuter, y1, zFront}, 0.04, 0.085)
			// Inner diagonal arm (front-bottom to back-top)
			ms.frame.addOrientedBox([3]float64{xInner, y0, zFront}, [3]float64{xInner, y1, zBack}, 0.04, 0.085)

			// Chrome pivot pin at center X-crossing
			ms.chrome.addCylinder([3]float64{sx * (chassisW*0.36 - 0.06), yMid, 0}, [3]float64{sx * (chassisW*0.36 + 0.06), yMid, 0}, 0.022, 0.022, 10)
		}

		// Cross-brace tie bars linking left and right scissor stacks
		ms.frame.addCylinder([3]float64{-chassisW * 0.36, yMid, 0}, [3]float64{chassisW * 0.36, yMid, 0}, 0.024, 0.024, 10)
		if st > 0 {
			ms.chrome.addCylinder([3]float64{-chassisW * 0.40, y0, zBack}, [3]float64{chassisW * 0.40, y0, zBack}, 0.018, 0.018, 8)
			ms.chrome.addCylinder([3]float64{-chassisW * 0.40, y0, zFront}, [3]float64{chassisW * 0.40, y0, zFront}, 0.018, 0.018, 8)
		}
	}

	// Central hydraulic lift cylinder (barrel + chrome piston rod) spanning stage 0 to stage 2
	cylP0 := [3]float64{0, scissorBaseY + 0.05, -spanZ * 0.25}
	cylP1 := [3]float64{0, scissorBaseY + stageH*1.85, spanZ * 0.18}
	cylDir := mlftNorm3(mlftSub3(cylP1, cylP0))
	barrelLen := math.Min(mlftLen3(mlftSub3(cylP1, cylP0))*0.62, 1.15)
	cylMid := [3]float64{
		cylP0[0] + cylDir[0]*barrelLen,
		cylP0[1] + cylDir[1]*barrelLen,
		cylP0[2] + cylDir[2]*barrelLen,
	}
	ms.console.addCylinder(cylP0, cylMid, 0.058, 0.058, 12)
	ms.chrome.addCylinder(cylMid, cylP1, 0.036, 0.036, 12)

	// Upper work platform deck (diamond-plate steel + perimeter frame + hazard trim)
	deckW := chassisW + 0.08
	deckL := chassisL + 0.12
	deckThick := 0.09
	deckY := deckBottomY + deckThick*0.5
	deckTopY := deckBottomY + deckThick

	mlftAddDiamondPlate(ms.deck, 0, deckY, 0, deckW-0.08, deckThick, deckL-0.08)
	// Perimeter deck frame rails
	ms.frame.addBox(-deckW*0.5+0.025, deckY, 0, 0.05, deckThick+0.03, deckL)
	ms.frame.addBox(deckW*0.5-0.025, deckY, 0, 0.05, deckThick+0.03, deckL)
	ms.frame.addBox(0, deckY, deckL*0.5-0.025, deckW, deckThick+0.03, 0.05)
	ms.frame.addBox(0, deckY, -deckL*0.5+0.025, deckW, deckThick+0.03, 0.05)

	// Caution stripes along left and right deck skirts
	mlftAddHazardStrip(ms.hazard, ms.rubber, -deckW*0.5-0.005, -deckL*0.48, -deckW*0.5-0.005, deckL*0.48, deckY, 0.075, 0.02, 12)
	mlftAddHazardStrip(ms.hazard, ms.rubber, deckW*0.5+0.005, -deckL*0.48, deckW*0.5+0.005, deckL*0.48, deckY, 0.075, 0.02, 12)

	// Tubular safety guardrails & toe-boards
	if opts.Rails {
		railH := 1.08
		midRailY := deckTopY + railH*0.50
		topRailY := deckTopY + railH
		rx := deckW*0.5 - 0.04
		rz := deckL*0.5 - 0.04

		// Kick / toe-boards
		ms.frame.addBox(-rx, deckTopY+0.07, 0, 0.025, 0.14, deckL-0.08)
		ms.frame.addBox(rx, deckTopY+0.07, 0, 0.025, 0.14, deckL-0.08)
		ms.frame.addBox(0, deckTopY+0.07, rz, deckW-0.08, 0.14, 0.025)

		// Vertical stanchion posts
		postZs := []float64{-rz, -rz * 0.33, rz * 0.33, rz}
		for _, sx := range []float64{-1, 1} {
			for _, pz := range postZs {
				ms.frame.addCylinder([3]float64{sx * rx, deckTopY, pz}, [3]float64{sx * rx, topRailY, pz}, 0.021, 0.021, 8)
			}
			// Side top and mid rails
			ms.frame.addCylinder([3]float64{sx * rx, topRailY, -rz}, [3]float64{sx * rx, topRailY, rz}, 0.021, 0.021, 8)
			ms.frame.addCylinder([3]float64{sx * rx, midRailY, -rz}, [3]float64{sx * rx, midRailY, rz}, 0.018, 0.018, 8)
		}
		// Front rails (+Z)
		ms.frame.addCylinder([3]float64{-rx, topRailY, rz}, [3]float64{rx, topRailY, rz}, 0.021, 0.021, 8)
		ms.frame.addCylinder([3]float64{-rx, midRailY, rz}, [3]float64{rx, midRailY, rz}, 0.018, 0.018, 8)
		// Rear hinged gate rails (-Z)
		ms.frame.addCylinder([3]float64{-rx, topRailY, -rz}, [3]float64{rx, topRailY, -rz}, 0.019, 0.019, 8)
		ms.frame.addCylinder([3]float64{-rx, midRailY, -rz}, [3]float64{rx, midRailY, -rz}, 0.016, 0.016, 8)
	}

	// Control joystick box mounted at front-right corner of deck
	ctrlX := deckW*0.5 - 0.16
	ctrlZ := deckL*0.5 - 0.10
	ctrlBaseY := deckTopY + 0.92
	if !opts.Rails {
		ctrlBaseY = deckTopY + 0.78
		ms.frame.addCylinder([3]float64{ctrlX, deckTopY, ctrlZ}, [3]float64{ctrlX, ctrlBaseY, ctrlZ}, 0.022, 0.022, 8)
	}
	ms.console.addBox(ctrlX, ctrlBaseY+0.07, ctrlZ+0.06, 0.19, 0.14, 0.24)
	// Joystick shaft and rubber knob
	joyTilt := rng.rangeFloat(-0.02, 0.02)
	ms.chrome.addCylinder([3]float64{ctrlX - 0.02, ctrlBaseY + 0.14, ctrlZ + 0.08}, [3]float64{ctrlX - 0.02 + joyTilt, ctrlBaseY + 0.25, ctrlZ + 0.08}, 0.011, 0.011, 8)
	ms.rubber.addCylinder([3]float64{ctrlX - 0.02 + joyTilt, ctrlBaseY + 0.24, ctrlZ + 0.08}, [3]float64{ctrlX - 0.02 + joyTilt, ctrlBaseY + 0.30, ctrlZ + 0.08}, 0.022, 0.018, 10)
	// Emergency stop button & indicator beacon
	ms.accent.addCylinder([3]float64{ctrlX + 0.05, ctrlBaseY + 0.14, ctrlZ + 0.02}, [3]float64{ctrlX + 0.05, ctrlBaseY + 0.17, ctrlZ + 0.02}, 0.022, 0.022, 10)
	ms.accent.addCylinder([3]float64{-chassisW * 0.42, chassisTopY, chassisL * 0.44}, [3]float64{-chassisW * 0.42, chassisTopY + 0.09, chassisL * 0.44}, 0.036, 0.030, 10)
}

// mlftBuildCarLift builds a heavy two-post hydraulic automotive garage car lift
// with twin H-columns, overhead equalizer beam, 4 pivoting swing arms with
// rubber lifting pads, and a side-mounted hydraulic pump unit.
func mlftBuildCarLift(ms *mlftMeshSet, opts mlftOptions, rng *mlftRNG) {
	const (
		spanX     = 3.10 // center-to-center distance between twin columns
		colH      = 3.65
		colW      = 0.30
		colD      = 0.34
		basePlate = 0.56
	)
	halfSpan := spanX * 0.5

	// Twin H-columns with anchor baseplates and internal hydraulic rams
	for _, sx := range []float64{-1, 1} {
		cx := sx * halfSpan
		// Heavy steel baseplate with anchor bolts
		ms.deck.addBox(cx, 0.025, 0, basePlate, 0.05, basePlate)
		for _, bx := range []float64{-0.20, 0.20} {
			for _, bz := range []float64{-0.20, 0.20} {
				ms.chrome.addCylinder([3]float64{cx + bx, 0.05, bz}, [3]float64{cx + bx, 0.09, bz}, 0.018, 0.018, 6)
			}
		}

		// C/H-channel steel column (outer web + two flanges)
		ms.frame.addBox(cx+sx*0.11, colH*0.5+0.05, 0, 0.08, colH, colD)
		ms.frame.addBox(cx, colH*0.5+0.05, -colD*0.5+0.035, colW, colH, 0.07)
		ms.frame.addBox(cx, colH*0.5+0.05, colD*0.5-0.035, colW, colH, 0.07)

		// Column top cap plate
		ms.deck.addBox(cx, colH+0.07, 0, colW+0.06, 0.05, colD+0.06)

		// Internal hydraulic cylinder barrel & chrome ram
		ramY := 0.22 + opts.Elevation*1.72
		ms.console.addCylinder([3]float64{cx + sx*0.02, 0.06, 0}, [3]float64{cx + sx*0.02, 1.85, 0}, 0.048, 0.048, 10)
		ms.chrome.addCylinder([3]float64{cx + sx*0.02, 1.80, 0}, [3]float64{cx + sx*0.02, math.Max(1.95, ramY+1.25), 0}, 0.030, 0.030, 10)

		// Hazard stripes on lower column face
		mlftAddHazardStrip(ms.hazard, ms.rubber, cx-sx*0.14, -colD*0.44, cx-sx*0.14, colD*0.44, 0.22, 0.10, 0.02, 6)
	}

	// Overhead equalizer crossbeam & shutoff bar
	beamY := colH + 0.16
	ms.frame.addBox(0, beamY, 0, spanX+colW+0.08, 0.18, 0.24)
	ms.deck.addBox(0, beamY-0.11, 0, spanX-colW, 0.03, 0.14)
	// Padded overhead shutoff bar
	ms.rubber.addCylinder([3]float64{-halfSpan + 0.24, beamY - 0.20, 0}, [3]float64{halfSpan - 0.24, beamY - 0.20, 0}, 0.028, 0.028, 10)
	ms.chrome.addCylinder([3]float64{-halfSpan + 0.24, beamY - 0.20, 0}, [3]float64{-halfSpan + 0.24, beamY - 0.08, 0}, 0.012, 0.012, 6)
	ms.chrome.addCylinder([3]float64{halfSpan - 0.24, beamY - 0.20, 0}, [3]float64{halfSpan - 0.24, beamY - 0.08, 0}, 0.012, 0.012, 6)

	// Lifting carriages + 4 pivoting asymmetric swing arms with rubber lifting pads
	carriageY := 0.18 + opts.Elevation*1.75
	armSpreadJitter := rng.rangeFloat(-0.06, 0.06)

	for _, sx := range []float64{-1, 1} {
		cx := sx * (halfSpan - 0.14)
		// Sliding steel carriage block
		ms.deck.addBox(cx, carriageY+0.26, 0, 0.16, 0.64, 0.36)
		// Door-guard rubber bumper on inner carriage face
		ms.rubber.addBox(cx-sx*0.09, carriageY+0.34, 0, 0.035, 0.42, 0.18)

		// Front (+Z) and rear (-Z) pivoting swing arms
		for _, sz := range []float64{-1, 1} {
			pivot := [3]float64{cx - sx*0.05, carriageY + 0.06, sz * 0.14}
			// Pivot pin
			ms.chrome.addCylinder([3]float64{pivot[0], pivot[1] - 0.07, pivot[2]}, [3]float64{pivot[0], pivot[1] + 0.09, pivot[2]}, 0.024, 0.024, 10)

			// Outer telescoping arm & inner slider arm angled inward toward vehicle frame rails
			armAngle := (0.68 + armSpreadJitter*sz)
			if sz < 0 {
				armAngle = 0.78 - armSpreadJitter
			}
			reachOuter := 0.62
			reachInner := 0.96
			dirX := -sx * math.Cos(armAngle)
			dirZ := sz * math.Sin(armAngle)

			midPt := [3]float64{pivot[0] + dirX*reachOuter, pivot[1], pivot[2] + dirZ*reachOuter}
			tipPt := [3]float64{pivot[0] + dirX*reachInner, pivot[1], pivot[2] + dirZ*reachInner}

			ms.frame.addOrientedBox(pivot, midPt, 0.10, 0.09)
			ms.deck.addOrientedBox(midPt, tipPt, 0.075, 0.07)

			// Threaded chrome lift screw + heavy black rubber lifting pad
			ms.chrome.addCylinder([3]float64{tipPt[0], tipPt[1] + 0.03, tipPt[2]}, [3]float64{tipPt[0], tipPt[1] + 0.11, tipPt[2]}, 0.024, 0.024, 8)
			ms.rubber.addBox(tipPt[0], tipPt[1]+0.135, tipPt[2], 0.15, 0.045, 0.15)
		}
	}

	// Hydraulic power pack / pump unit mounted on +X column
	pumpX := halfSpan + 0.30
	ms.console.addBox(pumpX, 1.38, 0.12, 0.24, 0.34, 0.26)
	// Vertical hydraulic fluid reservoir tank
	ms.frame.addCylinder([3]float64{pumpX, 0.78, 0.12}, [3]float64{pumpX, 1.22, 0.12}, 0.095, 0.095, 12)
	// Electric motor finned cylinder above pump
	ms.console.addCylinder([3]float64{pumpX, 1.55, 0.12}, [3]float64{pumpX, 1.88, 0.12}, 0.09, 0.09, 12)
	// Control lever & power indicator light
	ms.chrome.addCylinder([3]float64{pumpX, 1.38, 0.24}, [3]float64{pumpX + 0.04, 1.48, 0.36}, 0.010, 0.010, 8)
	ms.rubber.addCylinder([3]float64{pumpX + 0.04, 1.47, 0.35}, [3]float64{pumpX + 0.05, 1.50, 0.39}, 0.020, 0.020, 8)
	ms.accent.addBox(pumpX+0.125, 1.44, 0.16, 0.02, 0.05, 0.05)

	// Optional safety bay wheel-stop guardrails
	if opts.Rails {
		for _, sx := range []float64{-1, 1} {
			gx := sx * (halfSpan + 0.42)
			ms.frame.addCylinder([3]float64{gx, 0, -1.15}, [3]float64{gx, 0.88, -1.15}, 0.032, 0.032, 8)
			ms.frame.addCylinder([3]float64{gx, 0, 1.15}, [3]float64{gx, 0.88, 1.15}, 0.032, 0.032, 8)
			ms.hazard.addCylinder([3]float64{gx, 0.82, -1.15}, [3]float64{gx, 0.82, 1.15}, 0.026, 0.026, 8)
			ms.frame.addCylinder([3]float64{gx, 0.44, -1.15}, [3]float64{gx, 0.44, 1.15}, 0.022, 0.022, 8)
		}
	}
}

// mlftBuildFreight builds an industrial caged steel freight cargo lift shaft
// and platform with accordion safety gate and overhead hoist pulley.
func mlftBuildFreight(ms *mlftMeshSet, opts mlftOptions, _ *mlftRNG) {
	const (
		shaftW = 2.40
		shaftD = 2.20
		shaftH = 4.80
		cabW   = 2.12
		cabD   = 1.96
		cabH   = 2.15
	)
	hx, hz := shaftW*0.5, shaftD*0.5

	// Ground pit frame sill
	ms.deck.addBox(0, 0.03, 0, shaftW+0.14, 0.06, shaftD+0.14)

	// 4 corner structural steel I-columns for the hoist shaft
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.frame.addBox(sx*hx, shaftH*0.5+0.03, sz*hz, 0.11, shaftH, 0.11)
		}
	}

	// Horizontal shaft frame beams & diagonal X-bracing on left, right, and back faces
	tiers := 3
	tierH := shaftH / float64(tiers)
	for t := 0; t <= tiers; t++ {
		y := 0.06 + float64(t)*tierH
		ms.frame.addBox(0, y, -hz, shaftW, 0.08, 0.08)
		ms.frame.addBox(-hx, y, 0, 0.08, 0.08, shaftD)
		ms.frame.addBox(hx, y, 0, 0.08, 0.08, shaftD)
		if t == tiers {
			ms.frame.addBox(0, y, hz, shaftW, 0.10, 0.10)
		}
		if t < tiers {
			yNext := y + tierH
			// Back cross braces
			ms.frame.addOrientedBox([3]float64{-hx, y, -hz}, [3]float64{hx, yNext, -hz}, 0.04, 0.04)
			ms.frame.addOrientedBox([3]float64{hx, y, -hz}, [3]float64{-hx, yNext, -hz}, 0.04, 0.04)
			// Side cross braces
			for _, sx := range []float64{-1, 1} {
				ms.frame.addOrientedBox([3]float64{sx * hx, y, -hz}, [3]float64{sx * hx, yNext, hz}, 0.04, 0.04)
				ms.frame.addOrientedBox([3]float64{sx * hx, y, hz}, [3]float64{sx * hx, yNext, -hz}, 0.04, 0.04)
			}
		}
	}

	// Twin vertical steel guide rails along left and right shaft walls
	for _, sx := range []float64{-1, 1} {
		ms.chrome.addBox(sx*(hx-0.08), shaftH*0.5+0.03, 0, 0.05, shaftH, 0.07)
	}

	// Overhead hoist machinery beam, winch motor, and pulley sheave
	topY := shaftH + 0.12
	ms.deck.addBox(0, topY, 0, shaftW+0.12, 0.16, 0.36)
	ms.console.addBox(0.58, topY+0.24, 0, 0.56, 0.36, 0.42)
	// Hoist pulley sheave (torus + axle)
	ms.chrome.addTorus(0, topY+0.24, 0, 0.24, 0.045, 2, 16, 8)
	ms.chrome.addCylinder([3]float64{0, topY + 0.24, -0.22}, [3]float64{0, topY + 0.24, 0.22}, 0.04, 0.04, 10)
	// Top warning beacon
	ms.accent.addCylinder([3]float64{-hx + 0.16, topY + 0.08, hz - 0.10}, [3]float64{-hx + 0.16, topY + 0.22, hz - 0.10}, 0.05, 0.042, 10)

	// Moving freight elevator car / platform
	cabFloorY := 0.12 + opts.Elevation*(shaftH-cabH-0.38)
	mlftAddDiamondPlate(ms.deck, 0, cabFloorY, 0, cabW, 0.09, cabD)
	// Hazard stripe along front threshold of elevator platform
	mlftAddHazardStrip(ms.hazard, ms.rubber, -cabW*0.48, cabD*0.5+0.01, cabW*0.48, cabD*0.5+0.01, cabFloorY, 0.08, 0.025, 10)

	// Cab vertical corner posts and overhead suspension crosshead
	chx, chz := cabW*0.5-0.04, cabD*0.5-0.04
	cabTopY := cabFloorY + cabH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.frame.addBox(sx*chx, cabFloorY+cabH*0.5, sz*chz, 0.065, cabH, 0.065)
		}
	}
	ms.frame.addBox(0, cabTopY, 0, cabW, 0.12, 0.18)
	ms.frame.addBox(0, cabTopY, -chz, cabW, 0.07, 0.07)
	ms.frame.addBox(0, cabTopY, chz, cabW, 0.07, 0.07)
	ms.frame.addBox(-chx, cabTopY, 0, 0.07, 0.07, cabD)
	ms.frame.addBox(chx, cabTopY, 0, 0.07, 0.07, cabD)

	// Twin steel hoist cables from cab crosshead up to pulley
	ms.chrome.addCylinder([3]float64{-0.07, cabTopY + 0.06, 0}, [3]float64{-0.07, topY + 0.24, 0}, 0.016, 0.016, 8)
	ms.chrome.addCylinder([3]float64{0.07, cabTopY + 0.06, 0}, [3]float64{0.07, topY + 0.24, 0}, 0.016, 0.016, 8)

	// Side and back steel cage bars + front accordion safety gate (when -rails is true)
	if opts.Rails {
		// Vertical cage slats on back and sides
		for i := -4; i <= 4; i++ {
			x := float64(i) * (cabW - 0.24) / 8.0
			ms.deck.addBox(x, cabFloorY+cabH*0.48, -chz, 0.022, cabH-0.14, 0.022)
		}
		for i := -3; i <= 3; i++ {
			z := float64(i) * (cabD - 0.24) / 6.0
			ms.deck.addBox(-chx, cabFloorY+cabH*0.48, z, 0.022, cabH-0.14, 0.022)
			ms.deck.addBox(chx, cabFloorY+cabH*0.48, z, 0.022, cabH-0.14, 0.022)
		}
		// Horizontal mid-rails on cage walls
		ms.frame.addBox(0, cabFloorY+cabH*0.5, -chz, cabW-0.08, 0.045, 0.035)
		ms.frame.addBox(-chx, cabFloorY+cabH*0.5, 0, 0.035, 0.045, cabD-0.08)
		ms.frame.addBox(chx, cabFloorY+cabH*0.5, 0, 0.035, 0.045, cabD-0.08)

		// Front folding accordion scissor safety gate (+Z)
		gatePanels := 6
		gateW := cabW - 0.16
		panelW := gateW / float64(gatePanels)
		gateY0 := cabFloorY + 0.12
		gateY1 := cabFloorY + cabH*0.86
		for p := 0; p < gatePanels; p++ {
			gx0 := -gateW*0.5 + float64(p)*panelW
			gx1 := gx0 + panelW
			ms.chrome.addBox(gx0, (gateY0+gateY1)*0.5, chz, 0.018, gateY1-gateY0, 0.018)
			ms.chrome.addOrientedBox([3]float64{gx0, gateY0 + 0.15, chz}, [3]float64{gx1, gateY1 - 0.15, chz}, 0.016, 0.014)
			ms.chrome.addOrientedBox([3]float64{gx1, gateY0 + 0.15, chz}, [3]float64{gx0, gateY1 - 0.15, chz}, 0.016, 0.014)
		}
	}

	// Wall-mounted call button control box on front-right shaft column
	ms.console.addBox(hx+0.09, 1.25, hz-0.04, 0.10, 0.24, 0.14)
	ms.accent.addBox(hx+0.145, 1.30, hz-0.04, 0.02, 0.035, 0.035)
	ms.hazard.addBox(hx+0.145, 1.22, hz-0.04, 0.02, 0.035, 0.035)
}

// mlftBuildPalletJack builds a manual hydraulic warehouse pallet jack with twin
// steel forks, steering drawbar handle, hydraulic pump cylinder, and polyurethane rollers.
func mlftBuildPalletJack(ms *mlftMeshSet, opts mlftOptions, rng *mlftRNG) {
	const (
		forkLen   = 1.15
		forkW     = 0.16
		forkGap   = 0.24 // clear inner gap between forks
		forkThick = 0.052
	)
	forkOffsetX := (forkGap + forkW) * 0.5
	forkLiftY := 0.085 + opts.Elevation*0.125

	// Twin steel lifting forks extending toward +Z
	for _, sx := range []float64{-1, 1} {
		fx := sx * forkOffsetX
		// Main fork channel
		ms.frame.addBox(fx, forkLiftY, forkLen*0.5, forkW, forkThick, forkLen)
		// Tapered entry tip
		ms.deck.addBox(fx, forkLiftY-0.008, forkLen+0.05, forkW*0.86, forkThick*0.65, 0.10)
		// Polyurethane tandem load rollers near fork tip (resting on Y=0)
		mlftAddWheel(ms.rubber, ms.chrome, fx, 0.042, forkLen-0.14, 0.042, forkW*0.68, 12)
		// Under-fork push rod linkage
		ms.chrome.addCylinder([3]float64{fx, 0.042, 0.04}, [3]float64{fx, 0.042, forkLen - 0.16}, 0.013, 0.013, 8)
	}

	// Rear crosshead yoke joining the twin forks
	yokeW := forkGap + forkW*2 + 0.04
	ms.frame.addBox(0, forkLiftY+0.14, -0.04, yokeW, 0.30, 0.11)
	// Hazard stripe across rear yoke
	mlftAddHazardStrip(ms.hazard, ms.rubber, -yokeW*0.46, -0.10, yokeW*0.46, -0.10, forkLiftY+0.16, 0.055, 0.02, 6)

	// Optional vertical load backrest guard frame
	if opts.Rails {
		brY0 := forkLiftY + 0.28
		brY1 := brY0 + 0.48
		ms.frame.addBox(-yokeW*0.46, (brY0+brY1)*0.5, -0.04, 0.035, brY1-brY0, 0.035)
		ms.frame.addBox(yokeW*0.46, (brY0+brY1)*0.5, -0.04, 0.035, brY1-brY0, 0.035)
		ms.frame.addBox(0, brY1, -0.04, yokeW*0.96, 0.035, 0.035)
		ms.frame.addBox(0, (brY0+brY1)*0.5, -0.04, yokeW*0.92, 0.028, 0.028)
	}

	// Central hydraulic pump housing & chrome lifting ram at Z = -0.22
	pumpZ := -0.22
	ms.console.addCylinder([3]float64{0, 0.14, pumpZ}, [3]float64{0, 0.44, pumpZ}, 0.068, 0.062, 12)
	ms.chrome.addCylinder([3]float64{0, 0.42, pumpZ}, [3]float64{0, 0.48 + opts.Elevation*0.14, pumpZ}, 0.032, 0.032, 12)
	// Pump cap arm connecting ram top to yoke
	ms.frame.addBox(0, 0.46+opts.Elevation*0.14, -0.13, 0.14, 0.05, 0.22)

	// Dual rear steering wheels beneath hydraulic pump (resting on Y=0)
	mlftAddWheel(ms.rubber, ms.chrome, -0.11, 0.09, pumpZ, 0.09, 0.055, 14)
	mlftAddWheel(ms.rubber, ms.chrome, 0.11, 0.09, pumpZ, 0.09, 0.055, 14)
	ms.chrome.addCylinder([3]float64{-0.14, 0.09, pumpZ}, [3]float64{0.14, 0.09, pumpZ}, 0.020, 0.020, 8)

	// Angled steering drawbar handle & ergonomic loop grip
	tilt := 0.28 + opts.Elevation*0.10 + rng.rangeFloat(-0.05, 0.05)
	handleBase := [3]float64{0, 0.28, pumpZ - 0.04}
	handleLen := 0.88
	handleTop := [3]float64{0, handleBase[1] + handleLen*math.Cos(tilt), handleBase[2] - handleLen*math.Sin(tilt)}
	ms.frame.addCylinder(handleBase, handleTop, 0.022, 0.020, 10)
	// Triangular grip loop & rubberized crossbar
	gripL := [3]float64{-0.13, handleTop[1] + 0.12, handleTop[2] - 0.04}
	gripR := [3]float64{0.13, handleTop[1] + 0.12, handleTop[2] - 0.04}
	ms.frame.addCylinder(handleTop, gripL, 0.015, 0.015, 8)
	ms.frame.addCylinder(handleTop, gripR, 0.015, 0.015, 8)
	ms.rubber.addCylinder(gripL, gripR, 0.022, 0.022, 10)
	// Release trigger lever inside handle loop
	ms.accent.addBox(0, handleTop[1]+0.075, handleTop[2]-0.025, 0.12, 0.022, 0.024)
}

// mlftBuildEngineHoist builds a folding hydraulic shop cherry-picker engine
// crane with outrigger legs, caster wheels, vertical mast, angled hydraulic jack,
// telescoping boom arm, and hanging hook chain.
func mlftBuildEngineHoist(ms *mlftMeshSet, opts mlftOptions, rng *mlftRNG) {
	const (
		wheelR = 0.055
		legH   = 0.08
		legLen = 1.65
		mastH  = 1.52
	)
	baseY := wheelR*2 + legH*0.5

	// Rear crossbeam & twin splayed outrigger legs extending toward +Z
	ms.frame.addBox(0, baseY, 0, 0.88, legH, 0.10)
	for _, sx := range []float64{-1, 1} {
		legStart := [3]float64{sx * 0.36, baseY, 0}
		legEnd := [3]float64{sx * 0.50, baseY, legLen}
		ms.frame.addOrientedBox(legStart, legEnd, 0.075, legH)

		// Caster wheels at rear, mid, and front of each leg
		for _, frac := range []float64{0.02, 0.52, 0.96} {
			wx := legStart[0] + (legEnd[0]-legStart[0])*frac
			wz := legStart[2] + (legEnd[2]-legStart[2])*frac
			mlftAddWheel(ms.rubber, ms.chrome, wx, wheelR, wz, wheelR, 0.036, 10)
			ms.deck.addBox(wx, wheelR*1.65, wz, 0.045, 0.05, 0.045)
		}

		// Optional protective side bumper / stabilizer rails along outrigger legs
		if opts.Rails {
			railP0 := [3]float64{sx * 0.42, baseY + 0.16, 0.12}
			railP1 := [3]float64{sx * 0.54, baseY + 0.16, legLen - 0.08}
			ms.hazard.addOrientedBox(railP0, railP1, 0.026, 0.026)
			ms.frame.addCylinder([3]float64{sx * 0.40, baseY + 0.04, 0.14}, railP0, 0.016, 0.016, 6)
			ms.frame.addCylinder([3]float64{sx * 0.50, baseY + 0.04, legLen - 0.10}, railP1, 0.016, 0.016, 6)
		}
	}

	// Vertical main mast + twin diagonal side struts
	mastTopY := baseY + mastH
	ms.frame.addBox(0, baseY+mastH*0.5, 0.02, 0.11, mastH, 0.11)
	for _, sx := range []float64{-1, 1} {
		ms.frame.addOrientedBox([3]float64{sx * 0.36, baseY + 0.04, 0.02}, [3]float64{sx * 0.06, baseY + mastH*0.62, 0.02}, 0.05, 0.05)
	}
	// Push handle on rear of mast
	ms.rubber.addCylinder([3]float64{-0.22, baseY + 0.95, -0.14}, [3]float64{0.22, baseY + 0.95, -0.14}, 0.018, 0.018, 10)
	ms.chrome.addCylinder([3]float64{-0.20, baseY + 0.95, -0.14}, [3]float64{-0.05, baseY + 0.95, -0.02}, 0.014, 0.014, 6)
	ms.chrome.addCylinder([3]float64{0.20, baseY + 0.95, -0.14}, [3]float64{0.05, baseY + 0.95, -0.02}, 0.014, 0.014, 6)

	// Telescoping crane boom arm pivoting at mast top
	boomPivot := [3]float64{0, mastTopY - 0.04, 0.02}
	boomAngle := 0.08 + opts.Elevation*0.76 // ~4.5 deg to ~48 deg above horizontal
	extNotch := 0.28 + rng.rangeFloat(0.0, 0.22)
	outerLen := 1.08
	totalLen := outerLen + extNotch

	boomMid := [3]float64{0, boomPivot[1] + outerLen*math.Sin(boomAngle), boomPivot[2] + outerLen*math.Cos(boomAngle)}
	boomTip := [3]float64{0, boomPivot[1] + totalLen*math.Sin(boomAngle), boomPivot[2] + totalLen*math.Cos(boomAngle)}

	ms.frame.addOrientedBox(boomPivot, boomMid, 0.095, 0.095)
	ms.deck.addOrientedBox(boomMid, boomTip, 0.072, 0.072)
	// Pivot pin & locking pin
	ms.chrome.addCylinder([3]float64{-0.08, boomPivot[1], boomPivot[2]}, [3]float64{0.08, boomPivot[1], boomPivot[2]}, 0.022, 0.022, 8)
	ms.chrome.addCylinder([3]float64{-0.07, boomMid[1], boomMid[2]}, [3]float64{0.07, boomMid[1], boomMid[2]}, 0.016, 0.016, 8)

	// Angled long-ram hydraulic jack between mast bracket and boom mid-point
	ramBase := [3]float64{0, baseY + 0.34, 0.14}
	ramAttach := [3]float64{0, boomPivot[1] + 0.62*math.Sin(boomAngle), boomPivot[2] + 0.62*math.Cos(boomAngle)}
	ramDir := mlftNorm3(mlftSub3(ramAttach, ramBase))
	ramBarrelLen := math.Min(mlftLen3(mlftSub3(ramAttach, ramBase))*0.60, 0.68)
	ramMid := [3]float64{
		ramBase[0] + ramDir[0]*ramBarrelLen,
		ramBase[1] + ramDir[1]*ramBarrelLen,
		ramBase[2] + ramDir[2]*ramBarrelLen,
	}
	ms.console.addCylinder(ramBase, ramMid, 0.044, 0.044, 12)
	ms.chrome.addCylinder(ramMid, ramAttach, 0.024, 0.024, 12)
	// Manual pump lever socket & handle on hydraulic jack
	ms.accent.addCylinder([3]float64{0.05, ramBase[1] + 0.14, ramBase[2]}, [3]float64{0.34, ramBase[1] + 0.30, ramBase[2] - 0.12}, 0.013, 0.013, 8)

	// Hanging chrome chain links & forged lifting hook descending vertically from boom tip
	chainTopY := boomTip[1] - 0.04
	links := 6
	linkStep := 0.062
	for i := 0; i < links; i++ {
		ly := chainTopY - float64(i)*linkStep
		axis := 0
		if i%2 == 1 {
			axis = 2
		}
		ms.chrome.addTorus(boomTip[0], ly, boomTip[2], 0.028, 0.008, axis, 12, 6)
	}
	hookY := chainTopY - float64(links)*linkStep - 0.04
	ms.deck.addBox(boomTip[0], hookY+0.04, boomTip[2], 0.045, 0.06, 0.045)
	ms.hazard.addTorus(boomTip[0], hookY-0.02, boomTip[2], 0.052, 0.016, 2, 14, 7)
}

// mlftBuildSciFi builds a futuristic glowing holographic-edge hangar heavy
// cargo grav-lift platform with 4 corner telescoping hydraulic/energy pylons.
func mlftBuildSciFi(ms *mlftMeshSet, opts mlftOptions, _ *mlftRNG) {
	const (
		baseW  = 3.40
		baseD  = 3.00
		platW  = 2.80
		platD  = 2.40
		pylonH = 3.20
	)
	bhx, bhz := baseW*0.5, baseD*0.5

	// Heavy chamfered octagonal-feel hangar dock base pad
	ms.deck.addBox(0, 0.05, 0, baseW, 0.10, baseD)
	ms.console.addBox(0, 0.12, 0, baseW-0.36, 0.06, baseD-0.36)
	// Central glowing grav-emitter core ring on dock floor
	ms.accent.addTorus(0, 0.16, 0, 0.62, 0.028, 1, 24, 8)
	ms.chrome.addTorus(0, 0.16, 0, 0.78, 0.036, 1, 24, 8)

	// 4 corner hydraulic/grav pylons
	pylonX := bhx - 0.22
	pylonZ := bhz - 0.22
	platY := 0.26 + opts.Elevation*2.25

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * pylonX
			pz := sz * pylonZ
			// Lower armored pylon housing
			ms.frame.addBox(px, 0.85, pz, 0.34, 1.60, 0.34)
			// Upper pylon frame column
			ms.console.addBox(px, pylonH*0.5+0.10, pz, 0.22, pylonH, 0.22)
			// Telescoping chrome hydraulic piston rod rising to platform height
			ms.chrome.addCylinder([3]float64{px - sx*0.14, 0.14, pz - sz*0.14}, [3]float64{px - sx*0.14, platY, pz - sz*0.14}, 0.048, 0.048, 12)
			// Glowing vertical energy strip along inner face of pylon
			ms.accent.addBox(px-sx*0.12, pylonH*0.5+0.10, pz-sz*0.12, 0.035, pylonH-0.28, 0.035)
			// Pylon cap emitter
			ms.frame.addBox(px, pylonH+0.14, pz, 0.32, 0.12, 0.32)
			ms.accent.addBox(px, pylonH+0.21, pz, 0.16, 0.03, 0.16)
		}
	}

	// Floating heavy cargo grav-lift platform deck
	mlftAddDiamondPlate(ms.deck, 0, platY, 0, platW-0.18, 0.14, platD-0.18)
	// Armored beveled frame rails around deck perimeter
	ms.frame.addBox(0, platY, platD*0.5-0.06, platW, 0.18, 0.12)
	ms.frame.addBox(0, platY, -platD*0.5+0.06, platW, 0.18, 0.12)
	ms.frame.addBox(-platW*0.5+0.06, platY, 0, 0.12, 0.18, platD)
	ms.frame.addBox(platW*0.5-0.06, platY, 0, 0.12, 0.18, platD)

	// Glowing holographic perimeter edge strips on all 4 deck edges
	ms.accent.addBox(0, platY+0.02, platD*0.5+0.01, platW+0.04, 0.045, 0.025)
	ms.accent.addBox(0, platY+0.02, -platD*0.5-0.01, platW+0.04, 0.045, 0.025)
	ms.accent.addBox(-platW*0.5-0.01, platY+0.02, 0, 0.025, 0.045, platD+0.04)
	ms.accent.addBox(platW*0.5+0.01, platY+0.02, 0, 0.025, 0.045, platD+0.04)

	// Hazard docking stripes on front & rear loading ramps
	mlftAddHazardStrip(ms.hazard, ms.rubber, -platW*0.42, platD*0.5-0.14, platW*0.42, platD*0.5-0.14, platY+0.08, 0.02, 0.08, 10)
	mlftAddHazardStrip(ms.hazard, ms.rubber, -platW*0.42, -platD*0.5+0.14, platW*0.42, -platD*0.5+0.14, platY+0.08, 0.02, 0.08, 10)

	// Under-deck grav thruster ring
	ms.chrome.addTorus(0, platY-0.10, 0, 0.72, 0.04, 1, 20, 8)
	ms.accent.addTorus(0, platY-0.11, 0, 0.56, 0.025, 1, 20, 8)

	// Holographic energy safety guardrails & corner stanchions
	if opts.Rails {
		railTop := platY + 1.02
		railMid := platY + 0.58
		rx := platW*0.5 - 0.08
		rz := platD*0.5 - 0.08
		for _, sx := range []float64{-1, 1} {
			for _, pz := range []float64{-rz, 0, rz} {
				ms.console.addBox(sx*rx, platY+0.55, pz, 0.06, 0.94, 0.06)
			}
			ms.accent.addBox(sx*rx, railTop, 0, 0.025, 0.04, platD-0.16)
			ms.accent.addBox(sx*rx, railMid, 0, 0.020, 0.03, platD-0.16)
		}
		// Rear holographic barrier (-Z)
		ms.accent.addBox(0, railTop, -rz, platW-0.16, 0.04, 0.025)
		ms.accent.addBox(0, railMid, -rz, platW-0.16, 0.03, 0.020)
	}

	// Holographic dock control pedestal on front-right pylon
	ms.console.addBox(pylonX+0.26, 0.96, pylonZ+0.12, 0.28, 0.42, 0.22)
	ms.accent.addBox(pylonX+0.26, 1.22, pylonZ+0.12, 0.24, 0.16, 0.025)
}

// ============================================================================
// Materials, Scaling, Grounding, and GLB Export
// ============================================================================

type mlftMaterialPalette struct {
	frameColor     math3d.Vec4
	frameRoughness float32
	frameMetallic  float32
	accentColor    math3d.Vec4
	accentEmissive math3d.Vec3
}

func mlftPaletteForColor(colorName string) mlftMaterialPalette {
	switch colorName {
	case "blue":
		return mlftMaterialPalette{
			frameColor:     math3d.Vec4{X: 0.12, Y: 0.37, Z: 0.66, W: 1.0},
			frameRoughness: 0.40,
			frameMetallic:  0.38,
			accentColor:    math3d.Vec4{X: 0.92, Y: 0.18, Z: 0.14, W: 1.0},
			accentEmissive: math3d.Vec3{X: 0.90, Y: 0.16, Z: 0.10},
		}
	case "red":
		return mlftMaterialPalette{
			frameColor:     math3d.Vec4{X: 0.77, Y: 0.16, Z: 0.13, W: 1.0},
			frameRoughness: 0.40,
			frameMetallic:  0.36,
			accentColor:    math3d.Vec4{X: 0.98, Y: 0.62, Z: 0.12, W: 1.0},
			accentEmissive: math3d.Vec3{X: 0.95, Y: 0.55, Z: 0.08},
		}
	case "orange":
		return mlftMaterialPalette{
			frameColor:     math3d.Vec4{X: 0.88, Y: 0.40, Z: 0.10, W: 1.0},
			frameRoughness: 0.42,
			frameMetallic:  0.35,
			accentColor:    math3d.Vec4{X: 0.92, Y: 0.18, Z: 0.14, W: 1.0},
			accentEmissive: math3d.Vec3{X: 0.90, Y: 0.16, Z: 0.10},
		}
	case "scifi":
		return mlftMaterialPalette{
			frameColor:     math3d.Vec4{X: 0.22, Y: 0.27, Z: 0.33, W: 1.0},
			frameRoughness: 0.30,
			frameMetallic:  0.68,
			accentColor:    math3d.Vec4{X: 0.14, Y: 0.90, Z: 1.00, W: 1.0},
			accentEmissive: math3d.Vec3{X: 0.28, Y: 2.15, Z: 2.60},
		}
	default: // yellow
		return mlftMaterialPalette{
			frameColor:     math3d.Vec4{X: 0.91, Y: 0.70, Z: 0.10, W: 1.0},
			frameRoughness: 0.42,
			frameMetallic:  0.35,
			accentColor:    math3d.Vec4{X: 0.92, Y: 0.18, Z: 0.14, W: 1.0},
			accentEmissive: math3d.Vec3{X: 0.90, Y: 0.16, Z: 0.10},
		}
	}
}

func mlftBuild(opts mlftOptions) (*scenemodel.Built, mlftReport, error) {
	ms := mlftNewMeshSet()
	rng := mlftNewRNG(opts.Seed)

	switch opts.Preset {
	case "scissor":
		mlftBuildScissor(ms, opts, rng)
	case "carlift":
		mlftBuildCarLift(ms, opts, rng)
	case "freight":
		mlftBuildFreight(ms, opts, rng)
	case "palletjack":
		mlftBuildPalletJack(ms, opts, rng)
	case "enginehoist":
		mlftBuildEngineHoist(ms, opts, rng)
	case "scifi":
		mlftBuildSciFi(ms, opts, rng)
	default:
		return nil, mlftReport{}, fmt.Errorf("gen mesh lift: unknown style %q", opts.Preset)
	}

	subs := []*mlftSubmesh{ms.frame, ms.chrome, ms.deck, ms.rubber, ms.hazard, ms.console, ms.accent}

	// Uniform scale and ground cleanly onto Y = 0
	minY := math.Inf(1)
	s32 := float32(opts.Scale)
	for _, sub := range subs {
		for i := range sub.positions {
			sub.positions[i].X *= s32
			sub.positions[i].Y *= s32
			sub.positions[i].Z *= s32
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sub := range subs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	pal := mlftPaletteForColor(opts.Color)
	type mlftEntry struct {
		sub *mlftSubmesh
		mat scenemodel.Material
	}
	entries := []mlftEntry{
		{
			sub: ms.frame,
			mat: scenemodel.Material{
				Name:      "lift_frame",
				BaseColor: pal.frameColor,
				Roughness: pal.frameRoughness,
				Metallic:  pal.frameMetallic,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "lift_chrome",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.87, Z: 0.90, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.deck,
			mat: scenemodel.Material{
				Name:      "lift_deck",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.32, Z: 0.35, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.62,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "lift_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.hazard,
			mat: scenemodel.Material{
				Name:      "lift_hazard",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.75, Z: 0.08, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.18,
			},
		},
		{
			sub: ms.console,
			mat: scenemodel.Material{
				Name:      "lift_console",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.28,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "lift_accent",
				BaseColor: pal.accentColor,
				Roughness: 0.22,
				Metallic:  0.10,
				Emissive:  pal.accentEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lift")
	if err := root.AddChild(node); err != nil {
		return nil, mlftReport{}, fmt.Errorf("gen mesh lift: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lift": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lift",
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

	rep := mlftReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Elevation: opts.Elevation,
		Rails:     opts.Rails,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlftCleanVec3(bMin),
		BoundsMax: mlftCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlftWriteGLB(outPath string, opts mlftOptions) (mlftReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlftReport{}, errors.New("gen mesh lift: output path is required")
	}
	built, rep, err := mlftBuild(opts)
	if err != nil {
		return mlftReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlftReport{}, fmt.Errorf("gen mesh lift: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlftReport{}, fmt.Errorf("gen mesh lift: mkdir: %w", err)
	}
	if err := mlftWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlftReport{}, fmt.Errorf("gen mesh lift: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlftWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlift-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
