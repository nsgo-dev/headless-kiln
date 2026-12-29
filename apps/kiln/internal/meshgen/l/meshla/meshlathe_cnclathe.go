package meshla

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcnclDefaultStyle    = "cnc"
	mcnclDefaultMaterial = "default"
	mcnclDefaultOpen     = 0.0
	mcnclDefaultLit      = true
	mcnclDefaultSeed     = int64(1)

	mcnclCylSegs  = 20
	mcnclTubeSegs = 12
)

// mcnclCommand builds the manual, turning-center and turret styles of kiln gen mesh lathe, the models kiln gen mesh cnclathe made before it was merged into lathe.
var mcnclCommand = &clikit.Command{
	Name:   "meshlathe",
	Define: mcnclDefine,
}

type mcnclOptions struct {
	Style    string
	Material string
	Length   float64
	Width    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mcnclReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnclResult struct {
	clikit.Result
	mcnclReport
}

func mcnclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		length   float64
		width    float64
		height   float64
		openFrac float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcnclDefaultStyle, "lathe `style`: manual, cnc, or turret")
	fs.StringVar(&material, "material", mcnclDefaultMaterial, "finish `preset`: default, machine-gray, machinery-green, haas-white, oilfield-yellow, cobalt-blue, or weathered")
	fs.Float64Var(&length, "length", 0, "overall bed `length` along X in meters (0 uses style default)")
	fs.Float64Var(&width, "width", 0, "overall machine `width` (depth) along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall machine `height` along Y in meters (0 uses style default)")
	fs.Float64Var(&openFrac, "open", mcnclDefaultOpen, "sliding safety door or chuck guard `opening` fraction in [0, 1]")
	fs.BoolVar(&lit, "lit", mcnclDefaultLit, "illuminate CNC DRO screen, overhead worklamp, and status beacon")
	fs.Int64Var(&seed, "seed", mcnclDefaultSeed, "deterministic PRNG `seed` for carriage, chuck, and workpiece variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lathe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lathe needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mcnclValidStyle(styleNorm) {
			return clikit.Usagef("-style must be manual, cnc, or turret, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mcnclValidMaterial(matNorm) {
			return clikit.Usagef("-material must be default, machine-gray, machinery-green, haas-white, oilfield-yellow, cobalt-blue, or weathered, got %q", material)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["length"] && (math.IsNaN(length) || math.IsInf(length, 0) || length <= 0) {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openFrac)
		}

		opts := mcnclOptions{
			Style:    styleNorm,
			Material: matNorm,
			Length:   length,
			Width:    width,
			Height:   height,
			Open:     openFrac,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mcnclWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnclResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlathe"},
			mcnclReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2f, width=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Width, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcnclValidStyle(s string) bool {
	switch s {
	case "manual", "cnc", "turret":
		return true
	default:
		return false
	}
}

func mcnclValidMaterial(m string) bool {
	switch m {
	case "default", "machine-gray", "machinery-green", "haas-white", "oilfield-yellow", "cobalt-blue", "weathered":
		return true
	default:
		return false
	}
}

func mcnclStyleDefaults(style string) (length, width, height float64) {
	switch style {
	case "manual":
		return 2.20, 1.05, 1.55
	case "turret":
		return 3.40, 1.35, 1.72
	default: // cnc
		return 2.90, 1.75, 2.10
	}
}

func mcnclResolveMaterial(style, mat string) string {
	if mat != "" && mat != "default" {
		return mat
	}
	switch style {
	case "manual":
		return "machinery-green"
	case "turret":
		return "oilfield-yellow"
	default: // cnc
		return "haas-white"
	}
}

func mcnclResolveOptions(opts mcnclOptions) mcnclOptions {
	if opts.Style == "" {
		opts.Style = mcnclDefaultStyle
	}
	dl, dw, dh := mcnclStyleDefaults(opts.Style)
	if opts.Length <= 0 {
		opts.Length = dl
	}
	if opts.Width <= 0 {
		opts.Width = dw
	}
	if opts.Height <= 0 {
		opts.Height = dh
	}
	opts.Material = mcnclResolveMaterial(opts.Style, opts.Material)
	if opts.Open < 0 {
		opts.Open = 0
	}
	if opts.Open > 1 {
		opts.Open = 1
	}
	return opts
}

// ---------------------------------------------------------------------------
// Submesh & Scene Builder
// ---------------------------------------------------------------------------

type mcnclSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcnclSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mcnclNormalize3(n))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mcnclSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	n := mcnclNormalize3(mcnclCross3(mcnclSub3(b, a), mcnclSub3(c, a)))
	i0 := s.addVertex(a, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(b, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(c, n, math3d.Vec2{X: 1, Y: 1})
	i3 := s.addVertex(d, n, math3d.Vec2{X: 0, Y: 1})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mcnclSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	s.addQuad(mcnclV3(x0, y0, z1), mcnclV3(x1, y0, z1), mcnclV3(x1, y1, z1), mcnclV3(x0, y1, z1)) // +Z
	s.addQuad(mcnclV3(x1, y0, z0), mcnclV3(x0, y0, z0), mcnclV3(x0, y1, z0), mcnclV3(x1, y1, z0)) // -Z
	s.addQuad(mcnclV3(x1, y0, z1), mcnclV3(x1, y0, z0), mcnclV3(x1, y1, z0), mcnclV3(x1, y1, z1)) // +X
	s.addQuad(mcnclV3(x0, y0, z0), mcnclV3(x0, y0, z1), mcnclV3(x0, y1, z1), mcnclV3(x0, y1, z0)) // -X
	s.addQuad(mcnclV3(x0, y1, z1), mcnclV3(x1, y1, z1), mcnclV3(x1, y1, z0), mcnclV3(x0, y1, z0)) // +Y
	s.addQuad(mcnclV3(x0, y0, z0), mcnclV3(x1, y0, z0), mcnclV3(x1, y0, z1), mcnclV3(x0, y0, z1)) // -Y
}

func (s *mcnclSubmesh) addBoxBounds(x0, x1, y0, y1, z0, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	s.addBox(0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1), x1-x0, y1-y0, z1-z0)
}

// addRotatedBoxX adds a box centered at (cx, cy, cz) rotated around the X axis by angleRad.
func (s *mcnclSubmesh) addRotatedBoxX(cx, cy, cz, sx, sy, sz, angleRad float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		ry := ly*ca - lz*sa
		rz := ly*sa + lz*ca
		return mcnclV3(cx+lx, cy+ry, cz+rz)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

// addRotatedBoxY adds a box centered at (cx, cy, cz) rotated around the Y axis by yawRad.
func (s *mcnclSubmesh) addRotatedBoxY(cx, cy, cz, sx, sy, sz, yawRad float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		rx := lx*ca + lz*sa
		rz := -lx*sa + lz*ca
		return mcnclV3(cx+rx, cy+ly, cz+rz)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

// addFrustum adds a closed tapered cylinder (frustum) from p0 (radius r0) to p1 (radius r1).
func (s *mcnclSubmesh) addFrustum(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	axis := mcnclSub3(p1, p0)
	length := mcnclLen3(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) || segs < 3 {
		return
	}
	dir := mcnclScale3(axis, 1.0/length)
	uAxis, vAxis := mcnclBasisFromNormal(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcnclAdd3(mcnclScale3(uAxis, ca), mcnclScale3(vAxis, sa))
		nrm := mcnclNormalize3(mcnclAdd3(radial, mcnclScale3(dir, slope)))
		ring0[i] = s.addVertex(mcnclAdd3(p0, mcnclScale3(radial, r0)), nrm, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = s.addVertex(mcnclAdd3(p1, mcnclScale3(radial, r1)), nrm, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i], ring0[i], ring0[i+1], ring1[i+1])
	}

	if r0 > 1e-6 {
		negDir := mcnclScale3(dir, -1)
		c0 := s.addVertex(p0, negDir, math3d.Vec2{X: 0.5, Y: 0.5})
		cap0 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			radial := mcnclAdd3(mcnclScale3(uAxis, math.Cos(ang)), mcnclScale3(vAxis, math.Sin(ang)))
			cap0[i] = s.addVertex(mcnclAdd3(p0, mcnclScale3(radial, r0)), negDir, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, c0, cap0[(i+1)%segs], cap0[i])
		}
	}

	if r1 > 1e-6 {
		c1 := s.addVertex(p1, dir, math3d.Vec2{X: 0.5, Y: 0.5})
		cap1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			radial := mcnclAdd3(mcnclScale3(uAxis, math.Cos(ang)), mcnclScale3(vAxis, math.Sin(ang)))
			cap1[i] = s.addVertex(mcnclAdd3(p1, mcnclScale3(radial, r1)), dir, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, c1, cap1[i], cap1[(i+1)%segs])
		}
	}
}

func (s *mcnclSubmesh) addTube(p0, p1 math3d.Vec3, radius float64, segs int) {
	s.addFrustum(p0, p1, radius, radius, segs)
}

// addTorus adds a ring centered at center with normal axis, major radius R, minor radius r.
func (s *mcnclSubmesh) addTorus(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	dir := mcnclNormalize3(axis)
	uAxis, vAxis := mcnclBasisFromNormal(dir)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mcnclAdd3(mcnclScale3(uAxis, ct), mcnclScale3(vAxis, st))
		ringCenter := mcnclAdd3(center, mcnclScale3(radial, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mcnclNormalize3(mcnclAdd3(mcnclScale3(radial, cp), mcnclScale3(dir, sp)))
			pos := mcnclAdd3(ringCenter, mcnclScale3(nrm, minorR))
			row[j] = s.addVertex(pos, nrm, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

// addSphere adds an icosphere-like UV sphere centered at center with radius r.
func (s *mcnclSubmesh) addSphere(center math3d.Vec3, r float64, stacks, slices int) {
	if r <= 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			nrm := mcnclV3(sp*math.Cos(theta), cp, sp*math.Sin(theta))
			pos := mcnclAdd3(center, mcnclScale3(nrm, r))
			row[j] = s.addVertex(pos, nrm, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		grid[i] = row
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				s.indices = append(s.indices, a, d, b)
			}
			if i < stacks-1 {
				s.indices = append(s.indices, b, d, c)
			}
		}
	}
}

type mcnclSlot struct {
	mat scenemodel.Material
	sub *mcnclSubmesh
}

type mcnclBuilder struct {
	slots []*mcnclSlot
}

func (b *mcnclBuilder) addSlot(mat scenemodel.Material) *mcnclSubmesh {
	sub := &mcnclSubmesh{}
	b.slots = append(b.slots, &mcnclSlot{mat: mat, sub: sub})
	return sub
}

func (b *mcnclBuilder) allSubmeshes() []*mcnclSubmesh {
	out := make([]*mcnclSubmesh, len(b.slots))
	for i, sl := range b.slots {
		out[i] = sl.sub
	}
	return out
}

// ---------------------------------------------------------------------------
// Material Palette
// ---------------------------------------------------------------------------

type mcnclPalette struct {
	bodyPaint    *mcnclSubmesh
	accentPaint  *mcnclSubmesh
	castIron     *mcnclSubmesh
	groundSteel  *mcnclSubmesh
	chrome       *mcnclSubmesh
	darkMetal    *mcnclSubmesh
	safetyGlass  *mcnclSubmesh
	safetyAccent *mcnclSubmesh
	screenGlow   *mcnclSubmesh
	lampGlow     *mcnclSubmesh
}

func mcnclNewPalette(b *mcnclBuilder, matPreset string, lit bool) mcnclPalette {
	var bodyRGB, accentRGB [3]float64
	bodyRough := float32(0.36)
	bodyMetal := float32(0.24)
	ironRGB := [3]float64{0.18, 0.19, 0.21}
	ironRough := float32(0.62)

	switch matPreset {
	case "machine-gray":
		bodyRGB = [3]float64{0.44, 0.47, 0.50}
		accentRGB = [3]float64{0.19, 0.22, 0.26}
	case "machinery-green":
		bodyRGB = [3]float64{0.23, 0.38, 0.31}
		accentRGB = [3]float64{0.76, 0.78, 0.74}
	case "haas-white":
		bodyRGB = [3]float64{0.84, 0.86, 0.88}
		accentRGB = [3]float64{0.17, 0.21, 0.27}
		bodyRough = 0.26
		bodyMetal = 0.18
	case "oilfield-yellow":
		bodyRGB = [3]float64{0.78, 0.56, 0.12}
		accentRGB = [3]float64{0.16, 0.18, 0.20}
		bodyRough = 0.42
		bodyMetal = 0.22
	case "cobalt-blue":
		bodyRGB = [3]float64{0.14, 0.30, 0.54}
		accentRGB = [3]float64{0.82, 0.84, 0.86}
	case "weathered":
		bodyRGB = [3]float64{0.34, 0.36, 0.34}
		accentRGB = [3]float64{0.42, 0.30, 0.22}
		bodyRough = 0.68
		bodyMetal = 0.32
		ironRGB = [3]float64{0.24, 0.21, 0.19}
		ironRough = 0.76
	default:
		bodyRGB = [3]float64{0.44, 0.47, 0.50}
		accentRGB = [3]float64{0.19, 0.22, 0.26}
	}

	screenBase := mcnclSRGBVec4(0.08, 0.12, 0.14)
	screenEm := math3d.Vec3{}
	lampBase := mcnclSRGBVec4(0.62, 0.66, 0.70)
	lampEm := math3d.Vec3{}
	if lit {
		screenBase = mcnclSRGBVec4(0.18, 0.76, 0.88)
		screenEm = math3d.Vec3{X: 0.32, Y: 1.55, Z: 1.85}
		lampBase = mcnclSRGBVec4(0.98, 0.97, 0.90)
		lampEm = math3d.Vec3{X: 2.50, Y: 2.38, Z: 1.95}
	}

	return mcnclPalette{
		bodyPaint: b.addSlot(scenemodel.Material{
			Name:      "lathe_body_paint",
			BaseColor: mcnclSRGBVec4(bodyRGB[0], bodyRGB[1], bodyRGB[2]),
			Roughness: bodyRough,
			Metallic:  bodyMetal,
		}),
		accentPaint: b.addSlot(scenemodel.Material{
			Name:      "lathe_accent_paint",
			BaseColor: mcnclSRGBVec4(accentRGB[0], accentRGB[1], accentRGB[2]),
			Roughness: 0.34,
			Metallic:  0.22,
		}),
		castIron: b.addSlot(scenemodel.Material{
			Name:      "lathe_cast_iron",
			BaseColor: mcnclSRGBVec4(ironRGB[0], ironRGB[1], ironRGB[2]),
			Roughness: ironRough,
			Metallic:  0.62,
		}),
		groundSteel: b.addSlot(scenemodel.Material{
			Name:      "lathe_ground_steel",
			BaseColor: mcnclSRGBVec4(0.74, 0.77, 0.80),
			Roughness: 0.22,
			Metallic:  0.92,
		}),
		chrome: b.addSlot(scenemodel.Material{
			Name:      "lathe_chrome",
			BaseColor: mcnclSRGBVec4(0.88, 0.90, 0.93),
			Roughness: 0.11,
			Metallic:  0.96,
		}),
		darkMetal: b.addSlot(scenemodel.Material{
			Name:      "lathe_dark_metal",
			BaseColor: mcnclSRGBVec4(0.11, 0.12, 0.14),
			Roughness: 0.52,
			Metallic:  0.68,
		}),
		safetyGlass: b.addSlot(scenemodel.Material{
			Name:      "lathe_safety_glass",
			BaseColor: mcnclSRGBVec4(0.16, 0.26, 0.32),
			Roughness: 0.08,
			Metallic:  0.12,
		}),
		safetyAccent: b.addSlot(scenemodel.Material{
			Name:      "lathe_safety_accent",
			BaseColor: mcnclSRGBVec4(0.82, 0.12, 0.10),
			Roughness: 0.32,
			Metallic:  0.08,
		}),
		screenGlow: b.addSlot(scenemodel.Material{
			Name:      "lathe_dro_screen",
			BaseColor: screenBase,
			Roughness: 0.14,
			Metallic:  0.06,
			Emissive:  screenEm,
		}),
		lampGlow: b.addSlot(scenemodel.Material{
			Name:      "lathe_worklamp_glow",
			BaseColor: lampBase,
			Roughness: 0.12,
			Metallic:  0.05,
			Emissive:  lampEm,
		}),
	}
}

// ---------------------------------------------------------------------------
// Top-Level Scene Builder & GLB Writer
// ---------------------------------------------------------------------------

func mcnclBuildScene(opts mcnclOptions) (*scenemodel.Built, mcnclReport, error) {
	opts = mcnclResolveOptions(opts)
	b := &mcnclBuilder{}
	rng := mcnclNewRNG(opts.Seed)
	pal := mcnclNewPalette(b, opts.Material, opts.Lit)

	refL, refW, refH := mcnclStyleDefaults(opts.Style)
	switch opts.Style {
	case "manual":
		mcnclBuildManualLathe(pal, opts.Open, rng)
	case "cnc":
		mcnclBuildCNCTurningCenter(pal, opts.Open, rng)
	case "turret":
		mcnclBuildTurretLathe(pal, opts.Open, rng)
	default:
		return nil, mcnclReport{}, fmt.Errorf("gen mesh lathe: unsupported style %q", opts.Style)
	}

	sx := opts.Length / refL
	sy := opts.Height / refH
	sz := opts.Width / refW
	mcnclScaleAndGround(b.allSubmeshes(), sx, sy, sz)

	parts := make([]scenemodel.Part, 0, len(b.slots))
	matNames := make([]string, 0, len(b.slots))
	for _, sl := range b.slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "cnclathe_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcnclReport{}, fmt.Errorf("gen mesh lathe: build scene graph: %w", err)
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
	bMin = mcnclCleanVec3(bMin)
	bMax = mcnclCleanVec3(bMax)

	rep := mcnclReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Length:    bMax[0] - bMin[0],
		Width:     bMax[2] - bMin[2],
		Height:    bMax[1] - bMin[1],
		Open:      opts.Open,
		Lit:       opts.Lit,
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

func mcnclWriteGLB(outPath string, opts mcnclOptions) (mcnclReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcnclReport{}, errors.New("gen mesh lathe: output path is required")
	}
	built, rep, err := mcnclBuildScene(opts)
	if err != nil {
		return mcnclReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnclReport{}, fmt.Errorf("gen mesh lathe: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcnclReport{}, fmt.Errorf("gen mesh lathe: mkdir: %w", err)
	}
	if err := mcnclWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnclReport{}, fmt.Errorf("gen mesh lathe: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcnclScaleAndGround(subs []*mcnclSubmesh, sx, sy, sz float64) {
	if sx <= 0 {
		sx = 1
	}
	if sy <= 0 {
		sy = 1
	}
	if sz <= 0 {
		sz = 1
	}
	invSx, invSy, invSz := float32(1.0/sx), float32(1.0/sy), float32(1.0/sz)
	fsx, fsy, fsz := float32(sx), float32(sy), float32(sz)

	minX, maxX := math.Inf(1), math.Inf(-1)
	minY := math.Inf(1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			p.X *= fsx
			p.Y *= fsy
			p.Z *= fsz
			s.positions[i] = p

			if float64(p.X) < minX {
				minX = float64(p.X)
			}
			if float64(p.X) > maxX {
				maxX = float64(p.X)
			}
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			if float64(p.Z) < minZ {
				minZ = float64(p.Z)
			}
			if float64(p.Z) > maxZ {
				maxZ = float64(p.Z)
			}

			n := s.normals[i]
			n.X *= invSx
			n.Y *= invSy
			n.Z *= invSz
			s.normals[i] = mcnclNormalize3(n)
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	cx := float32(0.5 * (minX + maxX))
	cz := float32(0.5 * (minZ + maxZ))
	dy := float32(minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X -= cx
			s.positions[i].Y -= dy
			s.positions[i].Z -= cz
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Mechanical Sub-Assemblies
// ---------------------------------------------------------------------------

// mcnclAddHandwheel builds a spoked machine handwheel with chrome rim, hub, and revolving handle.
func mcnclAddHandwheel(pal mcnclPalette, center, axis math3d.Vec3, radius float64) {
	dir := mcnclNormalize3(axis)
	uAxis, vAxis := mcnclBasisFromNormal(dir)

	// Chrome outer rim.
	pal.chrome.addTorus(center, dir, radius, radius*0.11, 18, 8)
	// Central cast-iron hub.
	hubHalf := radius * 0.14
	pal.castIron.addTube(
		mcnclAdd3(center, mcnclScale3(dir, -hubHalf)),
		mcnclAdd3(center, mcnclScale3(dir, hubHalf)),
		radius*0.24, 12,
	)
	// Three radial spokes.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		spokeDir := mcnclAdd3(mcnclScale3(uAxis, math.Cos(ang)), mcnclScale3(vAxis, math.Sin(ang)))
		p0 := mcnclAdd3(center, mcnclScale3(spokeDir, radius*0.18))
		p1 := mcnclAdd3(center, mcnclScale3(spokeDir, radius*0.96))
		pal.castIron.addTube(p0, p1, radius*0.07, 8)
	}
	// Revolving handle on outer rim.
	handleBase := mcnclAdd3(center, mcnclScale3(uAxis, radius*0.92))
	handleTip := mcnclAdd3(handleBase, mcnclScale3(dir, radius*0.58))
	pal.darkMetal.addTube(handleBase, handleTip, radius*0.09, 8)
	pal.chrome.addSphere(handleTip, radius*0.10, 6, 8)
}

// mcnclAdd3JawChuck builds a 3-jaw self-centering scroll chuck at spindleX facing +X (or -X if flipX).
func mcnclAdd3JawChuck(pal mcnclPalette, spindleX, spindleY, spindleZ, chuckR, chuckLen, phaseRad float64, flipX bool) {
	dirSign := 1.0
	if flipX {
		dirSign = -1.0
	}
	x0 := spindleX
	x1 := spindleX + dirSign*chuckLen

	// Spindle backplate flange.
	pal.castIron.addTube(mcnclV3(x0-dirSign*0.025, spindleY, spindleZ), mcnclV3(x0, spindleY, spindleZ), chuckR*0.86, mcnclCylSegs)
	// Main cylindrical chuck body.
	pal.castIron.addTube(mcnclV3(x0, spindleY, spindleZ), mcnclV3(x1, spindleY, spindleZ), chuckR, mcnclCylSegs)
	// Ground steel front face bevel ring.
	pal.groundSteel.addFrustum(
		mcnclV3(x1-dirSign*0.014, spindleY, spindleZ),
		mcnclV3(x1+dirSign*0.008, spindleY, spindleZ),
		chuckR*0.96, chuckR*0.88, mcnclCylSegs,
	)

	// 3 square chuck-key sockets around periphery.
	midX := 0.5 * (x0 + x1)
	for i := 0; i < 3; i++ {
		ang := phaseRad + (float64(i)+0.5)*2.0*math.Pi/3.0
		sy := spindleY + math.Cos(ang)*chuckR*0.98
		sz := spindleZ + math.Sin(ang)*chuckR*0.98
		pal.darkMetal.addTube(
			mcnclV3(midX, spindleY+math.Cos(ang)*chuckR*0.88, spindleZ+math.Sin(ang)*chuckR*0.88),
			mcnclV3(midX, sy, sz),
			chuckR*0.11, 8,
		)
	}

	// 3 stepped hardened steel jaws.
	jawLen := chuckLen * 0.42
	jawW := chuckR * 0.24
	for i := 0; i < 3; i++ {
		ang := phaseRad + float64(i)*2.0*math.Pi/3.0
		// Outer jaw step.
		rOuter := chuckR * 0.72
		pal.groundSteel.addRotatedBoxX(
			x1+dirSign*jawLen*0.35,
			spindleY+math.Cos(ang)*rOuter,
			spindleZ+math.Sin(ang)*rOuter,
			jawLen*0.70, chuckR*0.44, jawW,
			ang,
		)
		// Inner gripping jaw step.
		rInner := chuckR * 0.42
		pal.groundSteel.addRotatedBoxX(
			x1+dirSign*jawLen*0.72,
			spindleY+math.Cos(ang)*rInner,
			spindleZ+math.Sin(ang)*rInner,
			jawLen*0.58, chuckR*0.34, jawW*0.86,
			ang,
		)
	}
}

// mcnclAddSteppedWorkpiece adds a machined cylindrical steel workpiece held in the chuck.
func mcnclAddSteppedWorkpiece(pal mcnclPalette, startX, spindleY, spindleZ, baseR, length float64, rng *mcnclRNG) {
	if length <= 0.05 {
		return
	}
	s1 := length * (0.34 + rng.rangeF(-0.04, 0.04))
	s2 := length * (0.38 + rng.rangeF(-0.04, 0.04))
	s3 := length - s1 - s2

	// Rough stock shoulder.
	pal.castIron.addTube(mcnclV3(startX, spindleY, spindleZ), mcnclV3(startX+s1, spindleY, spindleZ), baseR, mcnclCylSegs)
	// Chamfer transition.
	pal.groundSteel.addFrustum(mcnclV3(startX+s1, spindleY, spindleZ), mcnclV3(startX+s1+0.015, spindleY, spindleZ), baseR, baseR*0.78, mcnclCylSegs)
	// Freshly turned shiny middle journal.
	pal.chrome.addTube(mcnclV3(startX+s1+0.015, spindleY, spindleZ), mcnclV3(startX+s1+s2, spindleY, spindleZ), baseR*0.78, mcnclCylSegs)
	// End step and tapered tip.
	pal.groundSteel.addTube(mcnclV3(startX+s1+s2, spindleY, spindleZ), mcnclV3(startX+s1+s2+s3*0.82, spindleY, spindleZ), baseR*0.56, mcnclCylSegs)
	pal.groundSteel.addFrustum(mcnclV3(startX+s1+s2+s3*0.82, spindleY, spindleZ), mcnclV3(startX+length, spindleY, spindleZ), baseR*0.56, baseR*0.30, mcnclCylSegs)
}

// mcnclAddChipPanAndPedestals builds the leveling feet, chip-catch pan base, and twin pedestals.
func mcnclAddChipPanAndPedestals(pal mcnclPalette, xMin, xMax, widthZ, panY, bedBottomY float64) {
	// 6 heavy vibration-damping leveling pads on y = 0.
	footH := 0.04
	xs := []float64{xMin + 0.14, 0.5 * (xMin + xMax), xMax - 0.14}
	zs := []float64{-widthZ * 0.42, widthZ * 0.42}
	for _, fx := range xs {
		for _, fz := range zs {
			pal.castIron.addTube(mcnclV3(fx, 0, fz), mcnclV3(fx, footH, fz), 0.055, 10)
		}
	}

	// Chip-catch pan base with raised perimeter walls and dark inner swarf tray.
	panBaseH := 0.05
	pal.bodyPaint.addBoxBounds(xMin, xMax, footH, footH+panBaseH, -widthZ*0.48, widthZ*0.48)
	wallT := 0.025
	wallTop := panY
	pal.bodyPaint.addBoxBounds(xMin, xMax, footH+panBaseH, wallTop, widthZ*0.48-wallT, widthZ*0.48)   // front lip
	pal.bodyPaint.addBoxBounds(xMin, xMax, footH+panBaseH, wallTop, -widthZ*0.48, -widthZ*0.48+wallT) // back lip
	pal.bodyPaint.addBoxBounds(xMin, xMin+wallT, footH+panBaseH, wallTop, -widthZ*0.48, widthZ*0.48)  // left lip
	pal.bodyPaint.addBoxBounds(xMax-wallT, xMax, footH+panBaseH, wallTop, -widthZ*0.48, widthZ*0.48)  // right lip
	// Dark metal chip screen grate inside the pan.
	pal.darkMetal.addBoxBounds(xMin+0.04, xMax-0.04, footH+panBaseH, footH+panBaseH+0.018, -widthZ*0.42, widthZ*0.42)

	// Left headstock pedestal cabinet.
	leftW := (xMax - xMin) * 0.28
	pal.bodyPaint.addBoxBounds(xMin+0.04, xMin+0.04+leftW, panY-0.04, bedBottomY, -widthZ*0.38, widthZ*0.36)
	pal.accentPaint.addBoxBounds(xMin+0.09, xMin+leftW-0.01, panY+0.06, bedBottomY-0.08, widthZ*0.355, widthZ*0.385)
	pal.chrome.addBox(xMin+0.04+leftW-0.08, 0.5*(panY+bedBottomY), widthZ*0.395, 0.02, 0.11, 0.025)
	// Ventilation louvers on left cabinet front.
	for i := 0; i < 4; i++ {
		ly := panY + 0.12 + float64(i)*0.045
		pal.darkMetal.addBox(xMin+0.04+leftW*0.42, ly, widthZ*0.388, leftW*0.52, 0.014, 0.012)
	}

	// Right tailstock pedestal cabinet.
	rightW := (xMax - xMin) * 0.20
	pal.bodyPaint.addBoxBounds(xMax-0.04-rightW, xMax-0.04, panY-0.04, bedBottomY, -widthZ*0.35, widthZ*0.33)
	pal.accentPaint.addBoxBounds(xMax-rightW, xMax-0.08, panY+0.06, bedBottomY-0.08, widthZ*0.325, widthZ*0.355)
	pal.chrome.addBox(xMax-rightW+0.04, 0.5*(panY+bedBottomY), widthZ*0.365, 0.02, 0.10, 0.022)
}

// mcnclAddBedWays builds the cast-iron bed casting, precision ground steel ways, leadscrew, and feed rod.
func mcnclAddBedWays(pal mcnclPalette, x0, x1, bedBottomY, bedTopY, bedWidthZ float64) {
	bedH := bedTopY - bedBottomY
	// Main cast-iron box bed.
	pal.castIron.addBoxBounds(x0, x1, bedBottomY, bedTopY-0.032, -bedWidthZ*0.48, bedWidthZ*0.48)
	// Diagonal webbing ribs along front & rear of bed casting.
	ribCount := int(math.Max(4, math.Round((x1-x0)/0.28)))
	for i := 0; i < ribCount; i++ {
		rx := x0 + (float64(i)+0.5)*(x1-x0)/float64(ribCount)
		pal.castIron.addBox(rx, bedBottomY+bedH*0.45, bedWidthZ*0.49, 0.028, bedH*0.62, 0.022)
		pal.castIron.addBox(rx, bedBottomY+bedH*0.45, -bedWidthZ*0.49, 0.028, bedH*0.62, 0.022)
	}

	// Twin ground steel prismatic V-ways and flat ways along top of bed.
	wayY0 := bedTopY - 0.032
	wayY1 := bedTopY
	pal.groundSteel.addBoxBounds(x0, x1, wayY0, wayY1, bedWidthZ*0.24, bedWidthZ*0.44)
	pal.groundSteel.addBoxBounds(x0, x1, wayY0, wayY1, -bedWidthZ*0.44, -bedWidthZ*0.24)
	// Inner secondary ways for tailstock guidance.
	pal.groundSteel.addBoxBounds(x0+0.35, x1, wayY0, wayY1-0.006, bedWidthZ*0.04, bedWidthZ*0.16)
	pal.groundSteel.addBoxBounds(x0+0.35, x1, wayY0, wayY1-0.006, -bedWidthZ*0.16, -bedWidthZ*0.04)

	// Leadscrew, feed rod, and spindle start/stop rod along front (+Z) of bed.
	rodX0 := x0 + 0.30
	rodX1 := x1 - 0.04
	frontZ := bedWidthZ*0.56 + 0.02
	pal.groundSteel.addTube(mcnclV3(rodX0, bedBottomY+bedH*0.64, frontZ), mcnclV3(rodX1, bedBottomY+bedH*0.64, frontZ), 0.018, 10)
	pal.chrome.addTube(mcnclV3(rodX0, bedBottomY+bedH*0.40, frontZ), mcnclV3(rodX1, bedBottomY+bedH*0.40, frontZ), 0.013, 10)
	pal.darkMetal.addTube(mcnclV3(rodX0, bedBottomY+bedH*0.20, frontZ), mcnclV3(rodX1, bedBottomY+bedH*0.20, frontZ), 0.010, 8)
	// Right-end leadscrew bearing pillow block.
	pal.castIron.addBox(rodX1+0.02, bedBottomY+bedH*0.42, frontZ-0.01, 0.045, bedH*0.62, 0.065)
}

// mcnclAddHeadstockGearbox builds the headstock casting, speed levers, gearbox dials, and belt cover.
func mcnclAddHeadstockGearbox(pal mcnclPalette, x0, x1, bedTopY, spindleY, headTopY, depthZ float64) {
	// Main headstock housing.
	pal.bodyPaint.addBoxBounds(x0, x1, bedTopY-0.02, headTopY, -depthZ*0.50, depthZ*0.50)
	// Raised top gearbox lid with beveled accent lip.
	pal.accentPaint.addBoxBounds(x0+0.02, x1-0.02, headTopY, headTopY+0.035, -depthZ*0.46, depthZ*0.46)
	// Left-end cast belt/pulley guard cover.
	pal.accentPaint.addBoxBounds(x0-0.075, x0, bedTopY-0.14, headTopY-0.02, -depthZ*0.42, depthZ*0.42)

	// Front gearbox faceplate & RPM chart plaque.
	frontZ := depthZ * 0.50
	pal.darkMetal.addBoxBounds(x0+0.04, x1-0.04, bedTopY+0.06, headTopY-0.05, frontZ, frontZ+0.016)
	pal.chrome.addBoxBounds(x0+0.07, x0+0.28, headTopY-0.15, headTopY-0.07, frontZ+0.014, frontZ+0.022)

	// Speed & feed selector levers (3 angled levers with red/black ball knobs).
	leverXs := []float64{x0 + (x1-x0)*0.24, x0 + (x1-x0)*0.52, x0 + (x1-x0)*0.78}
	leverYs := []float64{spindleY - 0.04, spindleY + 0.05, spindleY - 0.02}
	for i := range leverXs {
		lx, ly := leverXs[i], leverYs[i]
		// Rotary selector boss.
		pal.castIron.addTube(mcnclV3(lx, ly, frontZ+0.01), mcnclV3(lx, ly, frontZ+0.05), 0.032, 12)
		// Angled chrome lever arm.
		tip := mcnclV3(lx+0.045, ly+0.065, frontZ+0.115)
		pal.chrome.addTube(mcnclV3(lx, ly, frontZ+0.04), tip, 0.009, 8)
		if i == 1 {
			pal.safetyAccent.addSphere(tip, 0.022, 8, 10)
		} else {
			pal.darkMetal.addSphere(tip, 0.020, 8, 10)
		}
	}

	// Norton quick-change thread gearbox below headstock on front.
	pal.bodyPaint.addBoxBounds(x0+0.02, x1-0.02, bedTopY-0.24, bedTopY-0.02, frontZ-0.08, frontZ+0.06)
	pal.chrome.addTube(mcnclV3(x0+0.14, bedTopY-0.13, frontZ+0.06), mcnclV3(x0+0.14, bedTopY-0.13, frontZ+0.11), 0.028, 12)
	pal.chrome.addTube(mcnclV3(x0+0.30, bedTopY-0.13, frontZ+0.06), mcnclV3(x0+0.30, bedTopY-0.13, frontZ+0.11), 0.024, 12)

	// Oil sight glass on front upper right.
	pal.chrome.addTube(mcnclV3(x1-0.08, headTopY-0.09, frontZ+0.01), mcnclV3(x1-0.08, headTopY-0.09, frontZ+0.028), 0.018, 10)
	pal.safetyAccent.addTube(mcnclV3(x1-0.08, headTopY-0.09, frontZ+0.024), mcnclV3(x1-0.08, headTopY-0.09, frontZ+0.032), 0.012, 10)
}

// mcnclAddCarriageAndToolpost builds the saddle, apron, cross-slide, compound rest, handwheels, and 4-way toolpost.
func mcnclAddCarriageAndToolpost(pal mcnclPalette, cx, bedTopY, spindleY, bedWidthZ float64) {
	// Saddle casting spanning the bed ways.
	pal.castIron.addBox(cx, bedTopY+0.026, 0, 0.34, 0.052, bedWidthZ*1.18)

	// Front apron hanging down over leadscrew.
	apronZ := bedWidthZ*0.64 + 0.03
	pal.bodyPaint.addBox(cx, bedTopY-0.10, apronZ, 0.36, 0.22, 0.10)
	pal.accentPaint.addBox(cx, bedTopY-0.10, apronZ+0.052, 0.30, 0.16, 0.012)
	// Half-nut engagement lever on apron right.
	pal.chrome.addTube(mcnclV3(cx+0.12, bedTopY-0.11, apronZ+0.05), mcnclV3(cx+0.17, bedTopY-0.06, apronZ+0.11), 0.008, 8)
	pal.safetyAccent.addSphere(mcnclV3(cx+0.17, bedTopY-0.06, apronZ+0.11), 0.016, 6, 8)

	// Carriage longitudinal handwheel on apron left.
	mcnclAddHandwheel(pal, mcnclV3(cx-0.11, bedTopY-0.11, apronZ+0.095), mcnclV3(0, 0, 1), 0.095)

	// Cross-slide dovetail table riding on saddle.
	csY := bedTopY + 0.072
	pal.groundSteel.addBox(cx, csY, 0.04, 0.18, 0.042, bedWidthZ*1.08)
	// Cross-feed micrometer dial & handwheel on front.
	mcnclAddHandwheel(pal, mcnclV3(cx, csY, bedWidthZ*0.66+0.06), mcnclV3(0, 0, 1), 0.072)

	// Swivel compound rest & 4-way quick-change toolpost.
	compY := csY + 0.045
	pal.castIron.addTube(mcnclV3(cx, csY+0.02, 0.04), mcnclV3(cx, compY, 0.04), 0.072, 14)
	pal.groundSteel.addRotatedBoxY(cx-0.01, compY+0.022, 0.06, 0.17, 0.038, 0.095, -0.35)
	// 4-way toolpost block.
	tpY := spindleY - 0.015
	if tpY < compY+0.055 {
		tpY = compY + 0.055
	}
	pal.darkMetal.addBox(cx-0.02, tpY, 0.09, 0.105, 0.095, 0.105)
	// Top clamping handle on toolpost.
	pal.chrome.addTube(mcnclV3(cx-0.02, tpY+0.048, 0.09), mcnclV3(cx-0.02, tpY+0.105, 0.09), 0.016, 10)
	pal.chrome.addTube(mcnclV3(cx-0.02, tpY+0.095, 0.09), mcnclV3(cx+0.08, tpY+0.105, 0.13), 0.009, 8)
	pal.safetyAccent.addSphere(mcnclV3(cx+0.08, tpY+0.105, 0.13), 0.016, 6, 8)
	// Carbide cutting tool holder & bit pointing toward the spindle centerline.
	pal.groundSteel.addBox(cx-0.04, spindleY-0.008, 0.045, 0.028, 0.028, 0.115)
	pal.safetyAccent.addBox(cx-0.04, spindleY-0.006, -0.015, 0.016, 0.016, 0.022)
}

// mcnclAddTailstock builds a classic tailstock with clamping base, ground steel quill, live center, and handwheel.
func mcnclAddTailstock(pal mcnclPalette, tx, bedTopY, spindleY, bedWidthZ float64) {
	// Base shoe on ways.
	pal.castIron.addBox(tx, bedTopY+0.032, 0, 0.28, 0.064, bedWidthZ*0.72)
	// Upper tailstock body.
	pal.bodyPaint.addBoxBounds(tx-0.13, tx+0.13, bedTopY+0.06, spindleY+0.055, -0.095, 0.095)
	// Cylindrical quill barrel housing.
	pal.bodyPaint.addTube(mcnclV3(tx-0.16, spindleY, 0), mcnclV3(tx+0.15, spindleY, 0), 0.056, 16)
	// Ground steel extending quill & tapered live center cone pointing toward -X.
	pal.groundSteel.addTube(mcnclV3(tx-0.27, spindleY, 0), mcnclV3(tx-0.15, spindleY, 0), 0.034, 16)
	pal.chrome.addFrustum(mcnclV3(tx-0.34, spindleY, 0), mcnclV3(tx-0.27, spindleY, 0), 0.004, 0.028, 16)
	// Quill lock lever on top.
	pal.chrome.addTube(mcnclV3(tx-0.04, spindleY+0.052, 0), mcnclV3(tx-0.04, spindleY+0.125, 0.04), 0.008, 8)
	pal.darkMetal.addSphere(mcnclV3(tx-0.04, spindleY+0.125, 0.04), 0.015, 6, 8)
	// Base locking lever on front.
	pal.chrome.addTube(mcnclV3(tx+0.05, bedTopY+0.06, 0.09), mcnclV3(tx+0.09, bedTopY+0.14, 0.16), 0.009, 8)
	pal.safetyAccent.addSphere(mcnclV3(tx+0.09, bedTopY+0.14, 0.16), 0.016, 6, 8)
	// Rear (+X) tailstock quill-advance handwheel.
	mcnclAddHandwheel(pal, mcnclV3(tx+0.195, spindleY, 0), mcnclV3(1, 0, 0), 0.095)
}

// mcnclAddChuckGuard builds a hinged polycarbonate chuck safety guard that swings upward with openFrac (0..1).
func mcnclAddChuckGuard(pal mcnclPalette, chuckX, spindleY, guardR, guardW, openFrac float64) {
	// Rear hinge post mounted behind the spindle.
	hingeY := spindleY + guardR*0.65
	hingeZ := -guardR * 1.12
	pal.darkMetal.addTube(mcnclV3(chuckX-guardW*0.35, spindleY-0.06, hingeZ), mcnclV3(chuckX-guardW*0.35, hingeY+0.04, hingeZ), 0.016, 10)
	pal.darkMetal.addTube(mcnclV3(chuckX-guardW*0.45, hingeY, hingeZ), mcnclV3(chuckX+guardW*0.45, hingeY, hingeZ), 0.015, 10)

	// Open angle rotates upward around the hinge axis (parallel to X).
	openAng := openFrac * (78.0 * math.Pi / 180.0)
	rotPoint := func(ly, lz float64) (float64, float64) {
		ca, sa := math.Cos(openAng), math.Sin(openAng)
		// Rotate (ly, lz) so +Z swings upward toward +Y when openAng > 0.
		ry := ly*ca + lz*sa
		rz := -ly*sa + lz*ca
		return hingeY + ry, hingeZ + rz
	}

	// Curved segmented polycarbonate hood + steel end-frame ribs.
	segs := 6
	for i := 0; i < segs; i++ {
		t0 := -0.15 + float64(i)/float64(segs)*1.15
		t1 := -0.15 + float64(i+1)/float64(segs)*1.15
		a0 := t0 * math.Pi * 0.72
		a1 := t1 * math.Pi * 0.72
		// Local arc around spindle relative to hinge.
		cy0 := (spindleY + math.Cos(a0)*guardR) - hingeY
		cz0 := (math.Sin(a0) * guardR) - hingeZ
		cy1 := (spindleY + math.Cos(a1)*guardR) - hingeY
		cz1 := (math.Sin(a1) * guardR) - hingeZ

		yA, zA := rotPoint(cy0, cz0)
		yB, zB := rotPoint(cy1, cz1)
		midY := 0.5 * (yA + yB)
		midZ := 0.5 * (zA + zB)
		segLen := math.Hypot(yB-yA, zB-zA) + 0.008
		ang := math.Atan2(zB-zA, yB-yA)

		// Polycarbonate viewing panel.
		pal.safetyGlass.addRotatedBoxX(chuckX, midY, midZ, guardW, segLen, 0.010, -ang)
		// Steel edge frames at left & right of guard.
		pal.safetyAccent.addRotatedBoxX(chuckX-guardW*0.50, midY, midZ, 0.014, segLen, 0.018, -ang)
		pal.safetyAccent.addRotatedBoxX(chuckX+guardW*0.50, midY, midZ, 0.014, segLen, 0.018, -ang)
	}
}

// mcnclAddDROAndWorklamp adds a rear-mounted digital readout (DRO) arm and gooseneck worklamp.
func mcnclAddDROAndWorklamp(pal mcnclPalette, droX, lampX, baseY, rearZ float64) {
	// DRO mounting stanchion & swivel arm.
	pal.darkMetal.addTube(mcnclV3(droX, baseY, rearZ), mcnclV3(droX, baseY+0.52, rearZ), 0.022, 10)
	pal.darkMetal.addTube(mcnclV3(droX, baseY+0.50, rearZ), mcnclV3(droX+0.10, baseY+0.50, rearZ+0.24), 0.018, 10)
	// DRO housing angled slightly toward operator.
	boxX, boxY, boxZ := droX+0.12, baseY+0.50, rearZ+0.27
	pal.darkMetal.addRotatedBoxX(boxX, boxY, boxZ, 0.28, 0.19, 0.065, -0.18)
	// Glowing DRO screen panel.
	pal.screenGlow.addRotatedBoxX(boxX-0.02, boxY+0.02, boxZ+0.034, 0.18, 0.11, 0.008, -0.18)
	// Keypad membrane strip on right of DRO.
	pal.accentPaint.addRotatedBoxX(boxX+0.095, boxY, boxZ+0.034, 0.055, 0.13, 0.008, -0.18)

	// Gooseneck worklamp.
	pal.darkMetal.addTube(mcnclV3(lampX, baseY, rearZ+0.04), mcnclV3(lampX, baseY+0.44, rearZ+0.04), 0.014, 8)
	pal.darkMetal.addTube(mcnclV3(lampX, baseY+0.44, rearZ+0.04), mcnclV3(lampX+0.04, baseY+0.56, rearZ+0.24), 0.012, 8)
	pal.darkMetal.addTube(mcnclV3(lampX+0.04, baseY+0.56, rearZ+0.24), mcnclV3(lampX+0.05, baseY+0.49, rearZ+0.36), 0.012, 8)
	// Lamp shade & glowing lens.
	pal.accentPaint.addFrustum(
		mcnclV3(lampX+0.05, baseY+0.49, rearZ+0.36),
		mcnclV3(lampX+0.05, baseY+0.41, rearZ+0.40),
		0.032, 0.068, 14,
	)
	pal.lampGlow.addTube(
		mcnclV3(lampX+0.05, baseY+0.42, rearZ+0.395),
		mcnclV3(lampX+0.05, baseY+0.405, rearZ+0.402),
		0.056, 14,
	)
}

// ---------------------------------------------------------------------------
// Style 1: Classic Cast-Iron Manual Engine Lathe
// ---------------------------------------------------------------------------

func mcnclBuildManualLathe(pal mcnclPalette, openFrac float64, rng *mcnclRNG) {
	// Reference envelope: length 2.20m (-1.10..1.10), width 1.05m (-0.52..0.53), height 1.55m.
	xMin, xMax := -1.08, 1.08
	widthZ := 0.96
	panY := 0.22
	bedBottomY := 0.78
	bedTopY := 0.98
	spindleY := 1.15

	mcnclAddChipPanAndPedestals(pal, xMin, xMax, widthZ, panY, bedBottomY)

	// Rear sheet-metal chip splash guard.
	pal.bodyPaint.addBoxBounds(xMin+0.06, xMax-0.06, panY, 1.38, -widthZ*0.47, -widthZ*0.43)
	pal.accentPaint.addBoxBounds(xMin+0.06, xMax-0.06, 1.38, 1.42, -widthZ*0.47, -widthZ*0.41)

	// Cast-iron bed & ground steel ways.
	mcnclAddBedWays(pal, xMin+0.06, xMax-0.06, bedBottomY, bedTopY, 0.36)

	// Headstock gearbox on -X side.
	headX0, headX1 := xMin+0.08, xMin+0.64
	mcnclAddHeadstockGearbox(pal, headX0, headX1, bedTopY, spindleY, 1.36, 0.44)

	// 3-jaw chuck & stepped machined steel workpiece.
	chuckX := headX1 + 0.04
	chuckR := 0.135
	chuckPhase := rng.rangeF(0, 2.0*math.Pi/3.0)
	mcnclAdd3JawChuck(pal, chuckX, spindleY, 0, chuckR, 0.11, chuckPhase, false)
	workLen := 0.42 + rng.rangeF(-0.06, 0.08)
	mcnclAddSteppedWorkpiece(pal, chuckX+0.11, spindleY, 0, 0.044, workLen, rng)

	// Hinged polycarbonate chuck guard (lifts with -open).
	mcnclAddChuckGuard(pal, chuckX+0.055, spindleY, chuckR+0.055, 0.19, openFrac)

	// Cross-slide carriage & 4-way toolpost.
	carriageX := 0.02 + rng.rangeF(-0.10, 0.12)
	mcnclAddCarriageAndToolpost(pal, carriageX, bedTopY, spindleY, 0.36)

	// Tailstock at +X end.
	tailX := xMax - 0.30 + rng.rangeF(-0.08, 0.04)
	mcnclAddTailstock(pal, tailX, bedTopY, spindleY, 0.36)

	// Rear-mounted DRO & gooseneck worklamp.
	mcnclAddDROAndWorklamp(pal, -0.35, 0.25, 1.02, -widthZ*0.42)
}

// ---------------------------------------------------------------------------
// Style 2: Enclosed Modern CNC Turning Center
// ---------------------------------------------------------------------------

func mcnclBuildCNCTurningCenter(pal mcnclPalette, openFrac float64, rng *mcnclRNG) {
	// Reference envelope: length 2.90m, width 1.75m, height 2.10m.
	xMin, xMax := -1.35, 1.15
	zBack, zFront := -0.78, 0.72
	baseH := 0.28
	enclTopY := 1.98
	spindleY := 1.18
	spindleZ := -0.06

	// Heavy vibration-damping leveling pads on y = 0.
	for _, fx := range []float64{xMin + 0.16, -0.10, xMax - 0.16} {
		for _, fz := range []float64{zBack + 0.14, zFront - 0.14} {
			pal.castIron.addTube(mcnclV3(fx, 0, fz), mcnclV3(fx, 0.05, fz), 0.065, 10)
		}
	}

	// Lower machine base & integrated chip-catch pan.
	pal.darkMetal.addBoxBounds(xMin, xMax, 0.05, baseH, zBack, zFront)
	// Right-side chip conveyor chute & coolant tank extending to +X.
	pal.darkMetal.addBoxBounds(xMax-0.02, xMax+0.36, 0.05, 0.56, -0.34, 0.26)
	pal.accentPaint.addBoxBounds(xMax+0.02, xMax+0.34, 0.56, 0.64, -0.32, 0.24)
	pal.castIron.addTube(mcnclV3(xMax+0.30, 0, -0.24), mcnclV3(xMax+0.30, 0.05, -0.24), 0.045, 8)
	pal.castIron.addTube(mcnclV3(xMax+0.30, 0, 0.16), mcnclV3(xMax+0.30, 0.05, 0.16), 0.045, 8)

	// Main sheet-metal CNC enclosure:
	// Left headstock bay wall (full enclosure).
	bayLeftX := -0.66
	pal.bodyPaint.addBoxBounds(xMin, bayLeftX, baseH, enclTopY, zBack, zFront)
	// Left decorative accent panel & service access door.
	pal.accentPaint.addBoxBounds(xMin+0.08, bayLeftX-0.06, baseH+0.12, enclTopY-0.16, zFront-0.01, zFront+0.02)
	pal.chrome.addBox(bayLeftX-0.12, 1.12, zFront+0.03, 0.02, 0.14, 0.022)

	// Rear enclosure wall & electrical cabinet.
	pal.bodyPaint.addBoxBounds(bayLeftX, xMax, baseH, enclTopY, zBack, zBack+0.24)
	pal.darkMetal.addBoxBounds(-0.45, 0.78, baseH+0.14, enclTopY-0.14, zBack-0.10, zBack+0.01)

	// Right enclosure wall.
	pal.bodyPaint.addBoxBounds(xMax-0.18, xMax, baseH, enclTopY, zBack, zFront)

	// Lower front apron below sliding door opening.
	doorX0, doorX1 := bayLeftX, xMax-0.18
	doorY0, doorY1 := 0.84, 1.82
	pal.bodyPaint.addBoxBounds(doorX0, doorX1, baseH, doorY0, zFront-0.10, zFront)
	pal.accentPaint.addBoxBounds(doorX0+0.04, doorX1-0.04, baseH+0.08, doorY0-0.08, zFront-0.01, zFront+0.015)

	// Top header lintel & roof canopy over machining bay.
	pal.bodyPaint.addBoxBounds(doorX0, doorX1, doorY1, enclTopY, zBack, zFront)
	pal.accentPaint.addBoxBounds(xMin+0.04, xMax-0.04, enclTopY, enclTopY+0.05, zBack+0.04, zFront-0.04)

	// Upper & lower linear door guide tracks along front face.
	pal.chrome.addBoxBounds(doorX0-0.04, xMax+0.02, doorY1-0.02, doorY1+0.02, zFront+0.005, zFront+0.035)
	pal.chrome.addBoxBounds(doorX0-0.04, xMax+0.02, doorY0-0.02, doorY0+0.02, zFront+0.005, zFront+0.035)

	// --- Interior Machining Bay (visible through window & when door slides open) ---
	// Slant-bed cast-iron frame angled at 35 degrees for chip evacuation.
	pal.castIron.addRotatedBoxX(0.14, 0.88, -0.22, 1.48, 0.24, 0.56, 0.58)
	// Twin ground linear way rails on slant bed.
	pal.groundSteel.addRotatedBoxX(0.14, 1.02, -0.24, 1.42, 0.036, 0.065, 0.58)
	pal.groundSteel.addRotatedBoxX(0.14, 0.88, -0.06, 1.42, 0.036, 0.065, 0.58)

	// Interior spindle bulkhead & heavy hydraulic 3-jaw power chuck.
	pal.castIron.addBoxBounds(bayLeftX-0.04, bayLeftX+0.14, 0.72, 1.56, -0.44, 0.34)
	chuckX := bayLeftX + 0.15
	chuckR := 0.165
	chuckPhase := rng.rangeF(0, 2.0*math.Pi/3.0)
	mcnclAdd3JawChuck(pal, chuckX, spindleY, spindleZ, chuckR, 0.13, chuckPhase, false)
	workLen := 0.34 + rng.rangeF(-0.05, 0.06)
	mcnclAddSteppedWorkpiece(pal, chuckX+0.13, spindleY, spindleZ, 0.052, workLen, rng)

	// 12-station polygonal CNC automatic tool turret on slant cross-slide.
	turretX := 0.22 + rng.rangeF(-0.08, 0.10)
	turretY := spindleY + 0.14
	turretZ := spindleZ - 0.18
	// Turret cross-slide base & indexing housing.
	pal.darkMetal.addRotatedBoxX(turretX, turretY-0.14, turretZ-0.06, 0.28, 0.22, 0.26, 0.58)
	// 12-station turret disc.
	pal.castIron.addTube(mcnclV3(turretX-0.07, turretY, turretZ), mcnclV3(turretX+0.07, turretY, turretZ), 0.19, 12)
	pal.accentPaint.addTube(mcnclV3(turretX+0.07, turretY, turretZ), mcnclV3(turretX+0.10, turretY, turretZ), 0.14, 12)
	// Radial tool holders around the turret disc (6 mounted stations).
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ry := turretY + math.Cos(ang)*0.22
		rz := turretZ + math.Sin(ang)*0.22
		pal.groundSteel.addRotatedBoxX(turretX-0.04, ry, rz, 0.09, 0.065, 0.048, ang)
		pal.chrome.addTube(
			mcnclV3(turretX-0.06, ry, rz),
			mcnclV3(turretX-0.15, ry, rz),
			0.014, 8,
		)
	}

	// Compact programmable hydraulic tailstock on right of slant bed.
	tsX := 0.72
	pal.castIron.addBox(tsX, spindleY-0.10, spindleZ, 0.24, 0.24, 0.22)
	pal.groundSteel.addTube(mcnclV3(tsX-0.22, spindleY, spindleZ), mcnclV3(tsX-0.10, spindleY, spindleZ), 0.036, 14)
	pal.chrome.addFrustum(mcnclV3(tsX-0.28, spindleY, spindleZ), mcnclV3(tsX-0.22, spindleY, spindleZ), 0.005, 0.028, 14)

	// Interior overhead LED worklamp strip inside machining bay.
	pal.darkMetal.addBox(0.14, doorY1-0.04, 0.06, 0.92, 0.035, 0.08)
	pal.lampGlow.addBox(0.14, doorY1-0.062, 0.06, 0.86, 0.016, 0.055)

	// --- Sliding Safety Door with Large Viewing Window (-open slides it along +X) ---
	doorW := (doorX1 - doorX0) * 0.62
	maxSlide := (doorX1 - doorX0) - doorW + 0.18
	slideOffset := openFrac * maxSlide
	dX0 := doorX0 + slideOffset
	dX1 := dX0 + doorW
	dZ := zFront + 0.038

	frameT := 0.095
	// Door perimeter frame (left, right, top, bottom stiles).
	pal.accentPaint.addBoxBounds(dX0, dX0+frameT, doorY0, doorY1, dZ-0.025, dZ+0.025)
	pal.accentPaint.addBoxBounds(dX1-frameT, dX1, doorY0, doorY1, dZ-0.025, dZ+0.025)
	pal.accentPaint.addBoxBounds(dX0, dX1, doorY1-frameT, doorY1, dZ-0.025, dZ+0.025)
	pal.accentPaint.addBoxBounds(dX0, dX1, doorY0, doorY0+frameT, dZ-0.025, dZ+0.025)
	// Laminated safety glass viewing window.
	pal.safetyGlass.addBoxBounds(dX0+frameT, dX1-frameT, doorY0+frameT, doorY1-frameT, dZ-0.008, dZ+0.008)
	// Vertical chrome door handle on left stile.
	pal.chrome.addTube(mcnclV3(dX0+0.045, doorY0+0.26, dZ+0.055), mcnclV3(dX0+0.045, doorY0+0.64, dZ+0.055), 0.014, 10)
	pal.darkMetal.addBox(dX0+0.045, doorY0+0.28, dZ+0.036, 0.028, 0.036, 0.04)
	pal.darkMetal.addBox(dX0+0.045, doorY0+0.62, dZ+0.036, 0.028, 0.036, 0.04)

	// --- Articulated CNC Control Pendant on Right Front ---
	pendantX := xMax + 0.14
	pendantY := 1.44
	pendantZ := zFront + 0.14
	// Swivel arm connecting enclosure to pendant.
	pal.darkMetal.addTube(mcnclV3(xMax-0.04, 1.56, zFront-0.06), mcnclV3(pendantX, 1.56, pendantZ-0.06), 0.028, 10)
	// Pendant cabinet angled slightly toward operator.
	yaw := -0.24
	pal.darkMetal.addRotatedBoxY(pendantX, pendantY, pendantZ, 0.44, 0.62, 0.11, yaw)
	// Glowing CNC CRT/LCD screen on upper half.
	pal.screenGlow.addRotatedBoxY(pendantX-0.01, pendantY+0.13, pendantZ+0.058, 0.34, 0.24, 0.010, yaw)
	// Keypad & softkey array on lower half.
	pal.accentPaint.addRotatedBoxY(pendantX-0.02, pendantY-0.12, pendantZ+0.056, 0.34, 0.22, 0.010, yaw)
	// MPG pulse handwheel on pendant lower right.
	mcnclAddHandwheel(pal, mcnclV3(pendantX+0.12, pendantY-0.18, pendantZ+0.085), mcnclV3(math.Sin(yaw), 0, math.Cos(yaw)), 0.045)
	// Red mushroom emergency stop button.
	pal.safetyAccent.addTube(
		mcnclV3(pendantX-0.14, pendantY-0.23, pendantZ+0.055),
		mcnclV3(pendantX-0.14, pendantY-0.23, pendantZ+0.095),
		0.024, 12,
	)

	// --- Roof 3-Tier Status Signal Stack Light ---
	stackX, stackZ := xMax-0.28, zFront-0.22
	pal.chrome.addTube(mcnclV3(stackX, enclTopY+0.04, stackZ), mcnclV3(stackX, enclTopY+0.20, stackZ), 0.012, 8)
	pal.safetyAccent.addTube(mcnclV3(stackX, enclTopY+0.20, stackZ), mcnclV3(stackX, enclTopY+0.26, stackZ), 0.032, 12)
	pal.lampGlow.addTube(mcnclV3(stackX, enclTopY+0.26, stackZ), mcnclV3(stackX, enclTopY+0.32, stackZ), 0.032, 12)
	pal.screenGlow.addTube(mcnclV3(stackX, enclTopY+0.32, stackZ), mcnclV3(stackX, enclTopY+0.37, stackZ), 0.032, 12)
	pal.darkMetal.addTube(mcnclV3(stackX, enclTopY+0.37, stackZ), mcnclV3(stackX, enclTopY+0.39, stackZ), 0.034, 12)
}

// ---------------------------------------------------------------------------
// Style 3: Heavy Industrial Oilfield Pipe-Threading Turret Lathe
// ---------------------------------------------------------------------------

func mcnclBuildTurretLathe(pal mcnclPalette, openFrac float64, rng *mcnclRNG) {
	// Reference envelope: length 3.40m (-1.70..1.70), width 1.35m, height 1.72m.
	xMin, xMax := -1.62, 1.62
	widthZ := 1.24
	panY := 0.24
	bedBottomY := 0.80
	bedTopY := 1.04
	spindleY := 1.28

	mcnclAddChipPanAndPedestals(pal, xMin, xMax, widthZ, panY, bedBottomY)

	// Heavy middle bed support pedestal for extra-long oilfield pipe bed.
	pal.bodyPaint.addBoxBounds(-0.22, 0.22, panY-0.04, bedBottomY, -widthZ*0.34, widthZ*0.32)

	// Heavy rear splash baffle wall.
	pal.bodyPaint.addBoxBounds(xMin+0.08, xMax-0.08, panY, 1.48, -widthZ*0.47, -widthZ*0.42)
	pal.accentPaint.addBoxBounds(xMin+0.08, xMax-0.08, 1.48, 1.53, -widthZ*0.47, -widthZ*0.40)

	// Extra-wide heavy cast-iron box bed & ground steel ways.
	mcnclAddBedWays(pal, xMin+0.08, xMax-0.08, bedBottomY, bedTopY, 0.48)

	// Massive large-bore hollow-spindle oilfield headstock.
	headX0, headX1 := xMin+0.26, xMin+1.04
	mcnclAddHeadstockGearbox(pal, headX0, headX1, bedTopY, spindleY, 1.56, 0.58)

	// Dual heavy oilfield 3-jaw chucks (front chuck at +X side of headstock, rear outboard chuck at -X side).
	chuckR := 0.20
	chuckPhase := rng.rangeF(0, 2.0*math.Pi/3.0)
	frontChuckX := headX1 + 0.04
	mcnclAdd3JawChuck(pal, frontChuckX, spindleY, 0, chuckR, 0.14, chuckPhase, false)
	mcnclAdd3JawChuck(pal, headX0-0.08, spindleY, 0, chuckR*0.92, 0.12, chuckPhase+0.4, true)

	// Heavy-wall oilfield drill pipe passing through hollow spindle bore & both chucks.
	pipeR := 0.072
	pipeEnd := frontChuckX + 0.14 + 0.62 + rng.rangeF(-0.08, 0.08)
	pal.castIron.addTube(mcnclV3(headX0-0.32, spindleY, 0), mcnclV3(pipeEnd-0.16, spindleY, 0), pipeR, mcnclCylSegs)
	// Freshly threaded tapered API pipe end.
	pal.groundSteel.addFrustum(mcnclV3(pipeEnd-0.16, spindleY, 0), mcnclV3(pipeEnd, spindleY, 0), pipeR, pipeR*0.86, mcnclCylSegs)
	// Pipe bore dark interior cap at rear.
	pal.darkMetal.addTube(mcnclV3(headX0-0.33, spindleY, 0), mcnclV3(headX0-0.31, spindleY, 0), pipeR*0.72, 16)

	// Hinged heavy-duty chuck splash guard (lifts with -open).
	mcnclAddChuckGuard(pal, frontChuckX+0.07, spindleY, chuckR+0.065, 0.24, openFrac)

	// Front threading carriage & cross-slide toolpost.
	carriageX := -0.02 + rng.rangeF(-0.10, 0.10)
	mcnclAddCarriageAndToolpost(pal, carriageX, bedTopY, spindleY, 0.48)

	// Massive Hexagonal Indexing Turret Head on Heavy Saddle/Ram at +X.
	turretX := xMax - 0.62 + rng.rangeF(-0.08, 0.06)
	// Heavy turret saddle riding on bed ways.
	pal.castIron.addBox(turretX, bedTopY+0.04, 0, 0.56, 0.08, 0.56)
	pal.bodyPaint.addBox(turretX+0.04, bedTopY+0.13, 0, 0.48, 0.12, 0.42)
	// Vertical hexagonal indexing turret head (6-sided prism).
	turretBaseY := bedTopY + 0.19
	turretTopY := spindleY + 0.14
	pal.castIron.addTube(mcnclV3(turretX, turretBaseY, 0), mcnclV3(turretX, turretTopY, 0), 0.21, 6)
	pal.accentPaint.addTube(mcnclV3(turretX, turretTopY, 0), mcnclV3(turretX, turretTopY+0.055, 0), 0.14, 12)
	// Turret indexing clamp lever on top.
	pal.chrome.addTube(mcnclV3(turretX, turretTopY+0.04, 0), mcnclV3(turretX+0.16, turretTopY+0.08, 0.10), 0.012, 8)
	pal.safetyAccent.addSphere(mcnclV3(turretX+0.16, turretTopY+0.08, 0.10), 0.022, 6, 8)

	// 6 radial tool stations protruding from the hexagonal turret faces.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dx, dz := -math.Cos(ang), math.Sin(ang)
		p0 := mcnclV3(turretX+dx*0.18, spindleY, dz*0.18)
		p1 := mcnclV3(turretX+dx*0.36, spindleY, dz*0.36)
		pal.darkMetal.addTube(p0, mcnclV3(turretX+dx*0.24, spindleY, dz*0.24), 0.044, 10)
		if i%2 == 0 {
			// Heavy boring bar.
			pal.groundSteel.addTube(mcnclV3(turretX+dx*0.24, spindleY, dz*0.24), p1, 0.024, 10)
		} else {
			// Tapered pipe reamer / die head.
			pal.chrome.addFrustum(mcnclV3(turretX+dx*0.24, spindleY, dz*0.24), p1, 0.036, 0.016, 12)
		}
	}

	// Turret front apron & classic 4-spoke star-wheel capstan handle.
	tApronZ := 0.34
	pal.bodyPaint.addBox(turretX, bedTopY-0.08, tApronZ, 0.42, 0.22, 0.12)
	hub := mcnclV3(turretX, bedTopY-0.08, tApronZ+0.10)
	pal.castIron.addTube(mcnclV3(turretX, bedTopY-0.08, tApronZ+0.05), hub, 0.045, 12)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		tip := mcnclV3(float64(hub.X)+math.Cos(ang)*0.22, float64(hub.Y)+math.Sin(ang)*0.22, float64(hub.Z)+0.03)
		pal.chrome.addTube(hub, tip, 0.012, 8)
		pal.darkMetal.addSphere(tip, 0.022, 6, 8)
	}

	// Overhead thread-pitch DRO console & industrial worklamp.
	mcnclAddDROAndWorklamp(pal, -0.42, 0.48, 1.14, -widthZ*0.41)
}

// ---------------------------------------------------------------------------
// Deterministic RNG, Vector Math, Color & File Utilities
// ---------------------------------------------------------------------------

type mcnclRNG struct {
	state uint64
}

func mcnclNewRNG(seed int64) *mcnclRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcnclRNG{state: s}
}

func (r *mcnclRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnclRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mcnclRNG) rangeF(lo, hi float64) float64 {
	return lo + r.nextFloat()*(hi-lo)
}

func mcnclV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mcnclAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mcnclSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mcnclScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	sf := float32(s)
	return math3d.Vec3{X: a.X * sf, Y: a.Y * sf, Z: a.Z * sf}
}

func mcnclDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mcnclCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mcnclLen3(v math3d.Vec3) float64 {
	return math.Sqrt(mcnclDot3(v, v))
}

func mcnclNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mcnclLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mcnclBasisFromNormal(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mcnclV3(0, 1, 0)
	if math.Abs(mcnclDot3(n, up)) > 0.92 {
		up = mcnclV3(1, 0, 0)
	}
	u := mcnclNormalize3(mcnclCross3(up, n))
	v := mcnclNormalize3(mcnclCross3(n, u))
	return u, v
}

func mcnclSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mcnclSRGBVec4(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mcnclSRGBToLinear(r),
		Y: mcnclSRGBToLinear(g),
		Z: mcnclSRGBToLinear(b),
		W: 1.0,
	}
}

func mcnclCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mcnclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlathe-*.tmp")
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
