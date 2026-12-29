package meshph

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
	mphtDefaultPreset  = "classic"
	mphtDefaultScale   = 1.0
	mphtDefaultCurtain = 0.25
	mphtDefaultLit     = true
	mphtDefaultSeed    = int64(1)
)

var MeshphotoboothCommand = &clikit.Command{
	Name:    "meshphotobooth",
	Summary: "Generate procedural photo booth, purikura, passport kiosk, vintage boardwalk, selfie ring-light, and cyberpunk holo-booth GLBs",
	Define:  mphtDefine,
}

type mphtOptions struct {
	Preset  string
	Scale   float64
	Curtain float64
	Lit     bool
	Color   string
	Seed    int64
}

type mphtReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Curtain   float64    `json:"curtain"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mphtResult struct {
	clikit.Result
	mphtReport
}

func mphtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		curtain float64
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mphtDefaultPreset, "photo booth `style`: classic, purikura, passport, vintage, selfie, or cyber")
	fs.Float64Var(&scale, "scale", mphtDefaultScale, "uniform scale `factor` (0.05..50)")
	fs.Float64Var(&curtain, "curtain", mphtDefaultCurtain, "curtain pulled-open `fraction` (0.0 closed .. 1.0 open)")
	fs.BoolVar(&lit, "lit", mphtDefaultLit, "include backlit marquee, interior flash diffuser, and illuminated screens")
	fs.StringVar(&color, "color", "", "palette `color` override: red, cream, pink, blue, wood, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mphtDefaultSeed, "deterministic PRNG `seed` for curtain ripple and photo strip variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh photobooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh photobooth needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mphtValidPreset(preset) {
			return clikit.Usagef("-style must be classic, purikura, passport, vintage, selfie, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0.05 || scale > 50.0 {
			return clikit.Usagef("-scale must be finite and in [0.05, 50], got %v", scale)
		}
		if math.IsNaN(curtain) || math.IsInf(curtain, 0) || curtain < 0.0 || curtain > 1.0 {
			return clikit.Usagef("-curtain must be finite and in [0, 1], got %v", curtain)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mphtValidColor(color) {
			return clikit.Usagef("-color must be red, cream, pink, blue, wood, or cyber, got %q", color)
		}

		opts := mphtOptions{
			Preset:  preset,
			Scale:   scale,
			Curtain: curtain,
			Lit:     lit,
			Color:   color,
			Seed:    seed,
		}

		rep, err := mphtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mphtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshphotobooth"},
			mphtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, curtain=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Curtain, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mphtValidPreset(p string) bool {
	switch p {
	case "classic", "purikura", "passport", "vintage", "selfie", "cyber":
		return true
	default:
		return false
	}
}

func mphtValidColor(c string) bool {
	switch c {
	case "red", "cream", "pink", "blue", "wood", "cyber":
		return true
	default:
		return false
	}
}

func mphtDefaultColorForPreset(preset string) string {
	switch preset {
	case "classic":
		return "red"
	case "purikura":
		return "pink"
	case "passport":
		return "blue"
	case "vintage":
		return "wood"
	case "selfie":
		return "cream"
	case "cyber":
		return "cyber"
	default:
		return "red"
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mphtRNG struct {
	state uint64
}

func mphtNewRNG(seed int64) *mphtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mphtRNG{state: s}
}

func (r *mphtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mphtRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mphtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mphtMatSpec struct {
	rgb       [3]float32
	roughness float32
	metallic  float32
	clearcoat float32
	emissive  [3]float32
}

type mphtPalette struct {
	body    mphtMatSpec
	trim    mphtMatSpec
	curtain mphtMatSpec
	chrome  mphtMatSpec
	cushion mphtMatSpec
	glass   mphtMatSpec
	lit     mphtMatSpec
	photos  mphtMatSpec
}

func mphtPaletteFor(color string, lit bool) mphtPalette {
	var p mphtPalette
	switch color {
	case "cream":
		p.body = mphtMatSpec{rgb: [3]float32{0.86, 0.80, 0.68}, roughness: 0.36, metallic: 0.08, clearcoat: 0.25}
		p.trim = mphtMatSpec{rgb: [3]float32{0.16, 0.16, 0.19}, roughness: 0.32, metallic: 0.45}
		p.curtain = mphtMatSpec{rgb: [3]float32{0.62, 0.10, 0.14}, roughness: 0.88, metallic: 0.0}
		p.chrome = mphtMatSpec{rgb: [3]float32{0.84, 0.86, 0.89}, roughness: 0.16, metallic: 0.94}
		p.cushion = mphtMatSpec{rgb: [3]float32{0.24, 0.14, 0.12}, roughness: 0.52, metallic: 0.0}
		p.glass = mphtMatSpec{rgb: [3]float32{0.14, 0.18, 0.22}, roughness: 0.08, metallic: 0.10, clearcoat: 0.8}
		p.lit = mphtMatSpec{rgb: [3]float32{1.00, 0.95, 0.84}, roughness: 0.18, metallic: 0.0}
		if lit {
			p.lit.emissive = [3]float32{1.85, 1.72, 1.42}
		}
		p.photos = mphtMatSpec{rgb: [3]float32{0.93, 0.92, 0.90}, roughness: 0.24, metallic: 0.0, clearcoat: 0.35}
	case "pink":
		p.body = mphtMatSpec{rgb: [3]float32{0.95, 0.64, 0.78}, roughness: 0.26, metallic: 0.04, clearcoat: 0.45}
		p.trim = mphtMatSpec{rgb: [3]float32{0.97, 0.94, 0.96}, roughness: 0.28, metallic: 0.05, clearcoat: 0.30}
		p.curtain = mphtMatSpec{rgb: [3]float32{0.88, 0.42, 0.64}, roughness: 0.84, metallic: 0.0}
		p.chrome = mphtMatSpec{rgb: [3]float32{0.88, 0.89, 0.92}, roughness: 0.15, metallic: 0.92}
		p.cushion = mphtMatSpec{rgb: [3]float32{0.78, 0.34, 0.56}, roughness: 0.48, metallic: 0.0}
		p.glass = mphtMatSpec{rgb: [3]float32{0.18, 0.18, 0.24}, roughness: 0.08, metallic: 0.10, clearcoat: 0.85}
		p.lit = mphtMatSpec{rgb: [3]float32{1.00, 0.82, 0.94}, roughness: 0.15, metallic: 0.0}
		if lit {
			p.lit.emissive = [3]float32{2.10, 1.25, 1.85}
		}
		p.photos = mphtMatSpec{rgb: [3]float32{0.96, 0.95, 0.97}, roughness: 0.20, metallic: 0.0, clearcoat: 0.40}
	case "blue":
		p.body = mphtMatSpec{rgb: [3]float32{0.68, 0.72, 0.76}, roughness: 0.30, metallic: 0.78}
		p.trim = mphtMatSpec{rgb: [3]float32{0.10, 0.34, 0.72}, roughness: 0.32, metallic: 0.18, clearcoat: 0.30}
		p.curtain = mphtMatSpec{rgb: [3]float32{0.10, 0.18, 0.34}, roughness: 0.86, metallic: 0.0}
		p.chrome = mphtMatSpec{rgb: [3]float32{0.84, 0.87, 0.90}, roughness: 0.16, metallic: 0.94}
		p.cushion = mphtMatSpec{rgb: [3]float32{0.16, 0.18, 0.22}, roughness: 0.55, metallic: 0.0}
		p.glass = mphtMatSpec{rgb: [3]float32{0.12, 0.17, 0.24}, roughness: 0.07, metallic: 0.12, clearcoat: 0.85}
		p.lit = mphtMatSpec{rgb: [3]float32{0.65, 0.88, 1.00}, roughness: 0.16, metallic: 0.0}
		if lit {
			p.lit.emissive = [3]float32{0.70, 1.45, 2.20}
		}
		p.photos = mphtMatSpec{rgb: [3]float32{0.93, 0.94, 0.95}, roughness: 0.24, metallic: 0.0, clearcoat: 0.30}
	case "wood":
		p.body = mphtMatSpec{rgb: [3]float32{0.42, 0.24, 0.12}, roughness: 0.44, metallic: 0.0, clearcoat: 0.35}
		p.trim = mphtMatSpec{rgb: [3]float32{0.26, 0.14, 0.07}, roughness: 0.48, metallic: 0.0, clearcoat: 0.25}
		p.curtain = mphtMatSpec{rgb: [3]float32{0.44, 0.07, 0.11}, roughness: 0.92, metallic: 0.0}
		p.chrome = mphtMatSpec{rgb: [3]float32{0.78, 0.62, 0.28}, roughness: 0.22, metallic: 0.92}
		p.cushion = mphtMatSpec{rgb: [3]float32{0.26, 0.11, 0.08}, roughness: 0.54, metallic: 0.0}
		p.glass = mphtMatSpec{rgb: [3]float32{0.15, 0.16, 0.14}, roughness: 0.09, metallic: 0.08, clearcoat: 0.80}
		p.lit = mphtMatSpec{rgb: [3]float32{1.00, 0.86, 0.56}, roughness: 0.18, metallic: 0.0}
		if lit {
			p.lit.emissive = [3]float32{2.20, 1.62, 0.78}
		}
		p.photos = mphtMatSpec{rgb: [3]float32{0.89, 0.84, 0.74}, roughness: 0.30, metallic: 0.0, clearcoat: 0.20}
	case "cyber":
		p.body = mphtMatSpec{rgb: [3]float32{0.11, 0.13, 0.17}, roughness: 0.34, metallic: 0.65}
		p.trim = mphtMatSpec{rgb: [3]float32{0.20, 0.23, 0.29}, roughness: 0.28, metallic: 0.82}
		p.curtain = mphtMatSpec{rgb: [3]float32{0.08, 0.48, 0.62}, roughness: 0.22, metallic: 0.15}
		if lit {
			p.curtain.emissive = [3]float32{0.12, 0.72, 0.95}
		}
		p.chrome = mphtMatSpec{rgb: [3]float32{0.58, 0.64, 0.72}, roughness: 0.20, metallic: 0.94}
		p.cushion = mphtMatSpec{rgb: [3]float32{0.12, 0.12, 0.15}, roughness: 0.58, metallic: 0.08}
		p.glass = mphtMatSpec{rgb: [3]float32{0.08, 0.18, 0.24}, roughness: 0.06, metallic: 0.15, clearcoat: 0.90}
		p.lit = mphtMatSpec{rgb: [3]float32{0.18, 0.95, 1.00}, roughness: 0.12, metallic: 0.0}
		if lit {
			p.lit.emissive = [3]float32{0.35, 2.25, 2.60}
		}
		p.photos = mphtMatSpec{rgb: [3]float32{0.76, 0.92, 0.96}, roughness: 0.18, metallic: 0.10, clearcoat: 0.50}
	default: // "red"
		p.body = mphtMatSpec{rgb: [3]float32{0.76, 0.14, 0.16}, roughness: 0.32, metallic: 0.18, clearcoat: 0.35}
		p.trim = mphtMatSpec{rgb: [3]float32{0.91, 0.86, 0.76}, roughness: 0.36, metallic: 0.06, clearcoat: 0.20}
		p.curtain = mphtMatSpec{rgb: [3]float32{0.56, 0.07, 0.10}, roughness: 0.88, metallic: 0.0}
		p.chrome = mphtMatSpec{rgb: [3]float32{0.85, 0.87, 0.90}, roughness: 0.15, metallic: 0.95}
		p.cushion = mphtMatSpec{rgb: [3]float32{0.16, 0.14, 0.15}, roughness: 0.52, metallic: 0.0}
		p.glass = mphtMatSpec{rgb: [3]float32{0.13, 0.16, 0.20}, roughness: 0.08, metallic: 0.10, clearcoat: 0.85}
		p.lit = mphtMatSpec{rgb: [3]float32{1.00, 0.94, 0.82}, roughness: 0.18, metallic: 0.0}
		if lit {
			p.lit.emissive = [3]float32{2.00, 1.80, 1.38}
		}
		p.photos = mphtMatSpec{rgb: [3]float32{0.94, 0.93, 0.91}, roughness: 0.22, metallic: 0.0, clearcoat: 0.35}
	}
	if !lit {
		p.lit.rgb = [3]float32{
			p.lit.rgb[0] * 0.45,
			p.lit.rgb[1] * 0.45,
			p.lit.rgb[2] * 0.45,
		}
		p.lit.emissive = [3]float32{}
	}
	return p
}

func mphtMakeMaterial(name string, s mphtMatSpec) scenemodel.Material {
	return scenemodel.Material{
		Name:        name,
		DoubleSided: name == "photobooth_curtain", // seen from both sides
		BaseColor: math3d.Vec4{
			X: s.rgb[0],
			Y: s.rgb[1],
			Z: s.rgb[2],
			W: 1.0,
		},
		Roughness:          s.roughness,
		Metallic:           s.metallic,
		Clearcoat:          s.clearcoat,
		ClearcoatRoughness: 0.12,
		Emissive: math3d.Vec3{
			X: s.emissive[0],
			Y: s.emissive[1],
			Z: s.emissive[2],
		},
	}
}

// -----------------------------------------------------------------------------
// Mesh Builder
// -----------------------------------------------------------------------------

type mphtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mphtParts struct {
	body    *mphtSubmesh
	trim    *mphtSubmesh
	curtain *mphtSubmesh
	chrome  *mphtSubmesh
	cushion *mphtSubmesh
	glass   *mphtSubmesh
	lit     *mphtSubmesh
	photos  *mphtSubmesh
}

func mphtNewParts() *mphtParts {
	return &mphtParts{
		body:    &mphtSubmesh{},
		trim:    &mphtSubmesh{},
		curtain: &mphtSubmesh{},
		chrome:  &mphtSubmesh{},
		cushion: &mphtSubmesh{},
		glass:   &mphtSubmesh{},
		lit:     &mphtSubmesh{},
		photos:  &mphtSubmesh{},
	}
}

func (p *mphtParts) all() []*mphtSubmesh {
	return []*mphtSubmesh{p.body, p.trim, p.curtain, p.chrome, p.cushion, p.glass, p.lit, p.photos}
}

func (m *mphtSubmesh) addVert(pos, nrm math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, nrm)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mphtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mphtSubmesh) addQuad(p0, p1, p2, p3, nrm math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVert(p0, nrm, u0, v0)
	i1 := m.addVert(p1, nrm, u1, v0)
	i2 := m.addVert(p2, nrm, u1, v1)
	i3 := m.addVert(p3, nrm, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mphtNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mphtCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mphtVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func (m *mphtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mphtVec3(x0, y0, z1), mphtVec3(x1, y0, z1), mphtVec3(x1, y1, z1), mphtVec3(x0, y1, z1), math3d.Vec3{Z: 1}, 0, 0, 1, 1)
	// -Z back
	m.addQuad(mphtVec3(x1, y0, z0), mphtVec3(x0, y0, z0), mphtVec3(x0, y1, z0), mphtVec3(x1, y1, z0), math3d.Vec3{Z: -1}, 0, 0, 1, 1)
	// +X right
	m.addQuad(mphtVec3(x1, y0, z1), mphtVec3(x1, y0, z0), mphtVec3(x1, y1, z0), mphtVec3(x1, y1, z1), math3d.Vec3{X: 1}, 0, 0, 1, 1)
	// -X left
	m.addQuad(mphtVec3(x0, y0, z0), mphtVec3(x0, y0, z1), mphtVec3(x0, y1, z1), mphtVec3(x0, y1, z0), math3d.Vec3{X: -1}, 0, 0, 1, 1)
	// +Y top
	m.addQuad(mphtVec3(x0, y1, z1), mphtVec3(x1, y1, z1), mphtVec3(x1, y1, z0), mphtVec3(x0, y1, z0), math3d.Vec3{Y: 1}, 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(mphtVec3(x0, y0, z0), mphtVec3(x1, y0, z0), mphtVec3(x1, y0, z1), mphtVec3(x0, y0, z1), math3d.Vec3{Y: -1}, 0, 0, 1, 1)
}

func mphtRotXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func (m *mphtSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		x, y, z := mphtRotXYZ(lx, ly, lz, rx, ry, rz)
		return mphtVec3(cx+x, cy+y, cz+z)
	}
	nf := func(nx, ny, nz float64) math3d.Vec3 {
		x, y, z := mphtRotXYZ(nx, ny, nz, rx, ry, rz)
		return mphtNormalize3(x, y, z)
	}
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), 0, 0, 1, 1)
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), 0, 0, 1, 1)
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), 0, 0, 1, 1)
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), 0, 0, 1, 1)
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), 0, 0, 1, 1)
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), 0, 0, 1, 1)
}

func (m *mphtSubmesh) addCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 4 {
		segs = 4
	}
	dy := y1 - y0
	dr := rBot - rTop
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		p00 := mphtVec3(cx+rBot*c0, y0, cz+rBot*s0)
		p10 := mphtVec3(cx+rBot*c1, y0, cz+rBot*s1)
		p11 := mphtVec3(cx+rTop*c1, y1, cz+rTop*s1)
		p01 := mphtVec3(cx+rTop*c0, y1, cz+rTop*s0)

		n0 := mphtNormalize3(c0*nr, ny, s0*nr)
		n1 := mphtNormalize3(c1*nr, ny, s1*nr)

		i0 := m.addVert(p00, n0, u0, 0)
		i1 := m.addVert(p10, n1, u1, 0)
		i2 := m.addVert(p11, n1, u1, 1)
		i3 := m.addVert(p01, n0, u0, 1)
		m.addTri(i0, i2, i1)
		m.addTri(i0, i3, i2)
	}
	if capTop && rTop > 1e-6 {
		nTop := math3d.Vec3{Y: 1}
		center := m.addVert(mphtVec3(cx, y1, cz), nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVert(mphtVec3(cx+rTop*c, y1, cz+rTop*s), nTop, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		nBot := math3d.Vec3{Y: -1}
		center := m.addVert(mphtVec3(cx, y0, cz), nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVert(mphtVec3(cx+rBot*c, y0, cz+rBot*s), nBot, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (m *mphtSubmesh) addCylinderAxis(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, caps bool) {
	if segs < 4 {
		segs = 4
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v) perpendicular to axis.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mphtCross(refX, refY, refZ, ax, ay, az)
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx, vy, vz := mphtCross(ax, ay, az, ux, uy, uz)

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rx0, ry0, rz0 := c0*ux+s0*vx, c0*uy+s0*vy, c0*uz+s0*vz
		rx1, ry1, rz1 := c1*ux+s1*vx, c1*uy+s1*vy, c1*uz+s1*vz

		p00 := mphtVec3(x0+r0*rx0, y0+r0*ry0, z0+r0*rz0)
		p10 := mphtVec3(x0+r0*rx1, y0+r0*ry1, z0+r0*rz1)
		p11 := mphtVec3(x1+r1*rx1, y1+r1*ry1, z1+r1*rz1)
		p01 := mphtVec3(x1+r1*rx0, y1+r1*ry0, z1+r1*rz0)

		n0 := mphtNormalize3(rx0, ry0, rz0)
		n1 := mphtNormalize3(rx1, ry1, rz1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		i0 := m.addVert(p00, n0, u0, 0)
		i1 := m.addVert(p10, n1, u1, 0)
		i2 := m.addVert(p11, n1, u1, 1)
		i3 := m.addVert(p01, n0, u0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}
	if caps {
		nStart := mphtNormalize3(-ax, -ay, -az)
		cStart := m.addVert(mphtVec3(x0, y0, z0), nStart, 0.5, 0.5)
		ring0 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			rx, ry, rz := c*ux+s*vx, c*uy+s*vy, c*uz+s*vz
			ring0[i] = m.addVert(mphtVec3(x0+r0*rx, y0+r0*ry, z0+r0*rz), nStart, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cStart, ring0[(i+1)%segs], ring0[i])
		}

		nEnd := mphtNormalize3(ax, ay, az)
		cEnd := m.addVert(mphtVec3(x1, y1, z1), nEnd, 0.5, 0.5)
		ring1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			rx, ry, rz := c*ux+s*vx, c*uy+s*vy, c*uz+s*vz
			ring1[i] = m.addVert(mphtVec3(x1+r1*rx, y1+r1*ry, z1+r1*rz), nEnd, float32(0.5+0.5*c), float32(0.5+0.5*s))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cEnd, ring1[i], ring1[(i+1)%segs])
		}
	}
}

func (m *mphtSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	cols := segs + 1
	base := uint32(len(m.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px, py, pz := cx+rx*nx, cy+ry*ny, cz+rz*nz
			nrm := mphtNormalize3(nx/rx, ny/ry, nz/rz)
			m.addVert(mphtVec3(px, py, pz), nrm, float32(u), float32(v))
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j*cols+i)
			b := base + uint32((j+1)*cols+i)
			c := base + uint32((j+1)*cols+i+1)
			d := base + uint32(j*cols+i+1)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func (m *mphtSubmesh) addTorusXY(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	cols := minSegs + 1
	base := uint32(len(m.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + rr*st
			pz := cz + minorR*sp
			nrm := mphtNormalize3(cp*ct, cp*st, sp)
			m.addVert(mphtVec3(px, py, pz), nrm, float32(u), float32(v))
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32((i+1)*cols+j)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32(i*cols+j+1)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mphtSubmesh) addTorusXZ(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	cols := minSegs + 1
	base := uint32(len(m.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + minorR*sp
			pz := cz + rr*st
			nrm := mphtNormalize3(cp*ct, sp, cp*st)
			m.addVert(mphtVec3(px, py, pz), nrm, float32(u), float32(v))
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32((i+1)*cols+j)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32(i*cols+j+1)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

// mphtAddPleatedCurtain builds a double-sided pleated curtain spanning a doorway.
// If alongZ is true, the curtain hangs along Z from spanStart to spanEnd at fixed X = planePos;
// otherwise it hangs along X from spanStart to spanEnd at fixed Z = planePos.
// openFrac in [0, 1] gathers the curtain toward spanStart (0 = closed, 1 = bunched open).
func (m *mphtSubmesh) addPleatedCurtain(alongZ bool, planePos, spanStart, spanEnd, yBot, yTop, openFrac float64, pleats int, rng *mphtRNG) {
	fullSpan := spanEnd - spanStart
	// When pulled open, curtain bunches to 24% of full span with deeper pleats.
	activeSpan := fullSpan * (1.0 - 0.76*openFrac)
	pleatDepth := 0.022 + 0.026*openFrac
	uSteps := pleats * 4
	if uSteps < 16 {
		uSteps = 16
	}
	vSteps := 8
	phase := rng.rangeFloat(0, 2*math.Pi)
	thickness := 0.008

	evalPos := func(u, v float64, side float64) (float64, float64, float64) {
		s := spanStart + u*activeSpan
		y := yBot + v*(yTop-yBot)
		// Slightly looser pleats near bottom hem.
		drape := 1.0 + 0.25*(1.0-v)
		// Gentle sway near bottom hem.
		sway := 0.010 * (1.0 - v) * math.Sin(u*math.Pi*2.0+phase)
		wave := pleatDepth*drape*math.Sin(u*float64(pleats)*2.0*math.Pi+phase*0.25) + sway + side*thickness*0.5
		if alongZ {
			return planePos + wave, y, s
		}
		return s, y, planePos + wave
	}

	for _, side := range []float64{1.0, -1.0} {
		for j := 0; j < vSteps; j++ {
			v0 := float64(j) / float64(vSteps)
			v1 := float64(j+1) / float64(vSteps)
			for i := 0; i < uSteps; i++ {
				u0 := float64(i) / float64(uSteps)
				u1 := float64(i+1) / float64(uSteps)

				x00, y00, z00 := evalPos(u0, v0, side)
				x10, y10, z10 := evalPos(u1, v0, side)
				x11, y11, z11 := evalPos(u1, v1, side)
				x01, y01, z01 := evalPos(u0, v1, side)

				e1x, e1y, e1z := x10-x00, y10-y00, z10-z00
				e2x, e2y, e2z := x01-x00, y01-y00, z01-z00
				nx, ny, nz := mphtCross(e1x, e1y, e1z, e2x, e2y, e2z)
				if side < 0 {
					nx, ny, nz = -nx, -ny, -nz
				}
				nrm := mphtNormalize3(nx, ny, nz)
				if side > 0 {
					m.addQuad(mphtVec3(x00, y00, z00), mphtVec3(x10, y10, z10), mphtVec3(x11, y11, z11), mphtVec3(x01, y01, z01),
						nrm, float32(u0), float32(v0), float32(u1), float32(v1))
				} else {
					m.addQuad(mphtVec3(x10, y10, z10), mphtVec3(x00, y00, z00), mphtVec3(x01, y01, z01), mphtVec3(x11, y11, z11),
						nrm, float32(u1), float32(v0), float32(u0), float32(v1))
				}
			}
		}
	}
}

func mphtSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// Keep a local helper alias without modifying stdlib.
func mphtAddCurtainRings(chrome *mphtSubmesh, alongZ bool, planePos, spanStart, spanEnd, yRod, openFrac float64, count int) {
	fullSpan := spanEnd - spanStart
	activeSpan := fullSpan * (1.0 - 0.76*openFrac)
	for i := 0; i < count; i++ {
		t := 0.04 + 0.92*float64(i)/float64(max(1, count-1))
		s := spanStart + t*activeSpan
		if alongZ {
			chrome.addTorusXY(planePos, yRod, s, 0.017, 0.004, 10, 6)
		} else {
			chrome.addTorusXZ(s, yRod, planePos, 0.017, 0.004, 10, 6)
		}
	}
}

func (m *mphtSubmesh) addExtrudedPolygonXY(cx, cy, cz, depth float64, pts [][2]float64) {
	n := len(pts)
	if n < 3 {
		return
	}
	z0, z1 := cz-depth*0.5, cz+depth*0.5
	// Front (+Z) and back (-Z) fans from centroid.
	var mx, my float64
	for _, pt := range pts {
		mx += pt[0]
		my += pt[1]
	}
	mx /= float64(n)
	my /= float64(n)

	fCenter := m.addVert(mphtVec3(cx+mx, cy+my, z1), math3d.Vec3{Z: 1}, 0.5, 0.5)
	bCenter := m.addVert(mphtVec3(cx+mx, cy+my, z0), math3d.Vec3{Z: -1}, 0.5, 0.5)
	fRing := make([]uint32, n)
	bRing := make([]uint32, n)
	for i, pt := range pts {
		fRing[i] = m.addVert(mphtVec3(cx+pt[0], cy+pt[1], z1), math3d.Vec3{Z: 1}, 0.5, 0.5)
		bRing[i] = m.addVert(mphtVec3(cx+pt[0], cy+pt[1], z0), math3d.Vec3{Z: -1}, 0.5, 0.5)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.addTri(fCenter, fRing[i], fRing[j])
		m.addTri(bCenter, bRing[j], bRing[i])

		// Side wall quad.
		p0 := pts[i]
		p1 := pts[j]
		ex, ey := p1[0]-p0[0], p1[1]-p0[1]
		nrm := mphtNormalize3(ey, -ex, 0)
		m.addQuad(
			mphtVec3(cx+p0[0], cy+p0[1], z0),
			mphtVec3(cx+p1[0], cy+p1[1], z0),
			mphtVec3(cx+p1[0], cy+p1[1], z1),
			mphtVec3(cx+p0[0], cy+p0[1], z1),
			nrm, 0, 0, 1, 1,
		)
	}
}

func (m *mphtSubmesh) addHeart(cx, cy, cz, size, depth float64) {
	const steps = 20
	pts := make([][2]float64, steps)
	for i := 0; i < steps; i++ {
		t := 2 * math.Pi * float64(i) / float64(steps)
		x := 16 * math.Pow(math.Sin(t), 3)
		y := 13*math.Cos(t) - 5*math.Cos(2*t) - 2*math.Cos(3*t) - math.Cos(4*t)
		pts[i] = [2]float64{x / 18.0 * size, y / 18.0 * size}
	}
	m.addExtrudedPolygonXY(cx, cy, cz, depth, pts)
}

func (m *mphtSubmesh) addStar(cx, cy, cz, outerR, innerR, depth float64, points int) {
	pts := make([][2]float64, points*2)
	for i := 0; i < points*2; i++ {
		a := math.Pi/2 + math.Pi*float64(i)/float64(points)
		r := outerR
		if i%2 == 1 {
			r = innerR
		}
		pts[i] = [2]float64{r * math.Cos(a), r * math.Sin(a)}
	}
	m.addExtrudedPolygonXY(cx, cy, cz, depth, pts)
}

// -----------------------------------------------------------------------------
// Shared Prop Sub-Assemblies
// -----------------------------------------------------------------------------

func mphtAddSwivelStool(mp *mphtParts, cx, cz, seatH, seatR float64, rng *mphtRNG) {
	// Weighted chrome dome base.
	mp.chrome.addCylinderY(cx, 0.0, 0.028, cz, seatR*1.08, seatR*0.92, 16, true, true)
	mp.chrome.addCylinderY(cx, 0.028, 0.055, cz, seatR*0.92, seatR*0.32, 16, false, true)
	// Outer pedestal sleeve + inner height-adjust threaded column.
	mp.chrome.addCylinderY(cx, 0.055, seatH*0.58, cz, 0.036, 0.032, 14, false, true)
	mp.chrome.addCylinderY(cx, seatH*0.58, seatH-0.05, cz, 0.020, 0.020, 12, false, true)
	// Circular chrome footring + 3 radial spokes.
	footY := seatH * 0.34
	mp.chrome.addTorusXZ(cx, footY, cz, seatR*0.96, 0.011, 18, 8)
	rotOff := rng.rangeFloat(0, 2*math.Pi/3)
	for i := 0; i < 3; i++ {
		a := rotOff + float64(i)*2*math.Pi/3
		mp.chrome.addCylinderAxis(cx, footY, cz, cx+math.Cos(a)*seatR*0.95, footY, cz+math.Sin(a)*seatR*0.95, 0.008, 0.008, 8, false)
	}
	// Chrome seat pan + padded vinyl cushion.
	mp.chrome.addCylinderY(cx, seatH-0.06, seatH-0.03, cz, seatR*0.94, seatR*1.02, 18, true, true)
	mp.cushion.addCylinderY(cx, seatH-0.03, seatH, cz, seatR*0.99, seatR*0.96, 18, false, true)
	mp.cushion.addSphere(cx, seatH, cz, seatR*0.96, 0.028, seatR*0.96, 16, 6)
}

func mphtAddCameraColumn(mp *mphtParts, cx, cz, yFloor, yCeiling float64, facingZ float64, lit bool) {
	// Recessed vertical instrument panel facing the seated user.
	dir := mphtSign(facingZ)
	panelD := 0.14
	panelH := yCeiling - yFloor - 0.12
	panelY := yFloor + 0.06 + panelH*0.5
	mp.trim.addBox(cx, panelY, cz, 0.56, panelH, panelD)

	faceZ := cz + dir*(panelD*0.5+0.008)
	// Upper backlit flash diffuser panel.
	flashY := yFloor + 1.48
	mp.chrome.addBox(cx, flashY, faceZ, 0.38, 0.24, 0.022)
	mp.lit.addBox(cx, flashY, faceZ+dir*0.012, 0.34, 0.20, 0.010)

	// Eye-level glass camera window & recessed dark lens barrel.
	camY := yFloor + 1.18
	mp.chrome.addBox(cx, camY, faceZ, 0.34, 0.22, 0.020)
	mp.glass.addBox(cx, camY, faceZ+dir*0.011, 0.30, 0.18, 0.008)
	mp.chrome.addCylinderAxis(cx, camY, faceZ+dir*0.002, cx, camY, faceZ+dir*0.036, 0.044, 0.038, 16, true)
	mp.glass.addCylinderAxis(cx, camY, faceZ+dir*0.034, cx, camY, faceZ+dir*0.040, 0.030, 0.028, 14, true)

	// Instruction/preview mirror strip below camera.
	mirY := yFloor + 0.90
	mp.chrome.addBox(cx, mirY, faceZ, 0.30, 0.14, 0.016)
	if lit {
		mp.lit.addBox(cx, mirY, faceZ+dir*0.009, 0.26, 0.10, 0.006)
	} else {
		mp.glass.addBox(cx, mirY, faceZ+dir*0.009, 0.26, 0.10, 0.006)
	}
}

func mphtAddExteriorDispenser(mp *mphtParts, xFace, zCenter, yBase float64, faceDirX float64, rng *mphtRNG) {
	dir := mphtSign(faceDirX)
	// Coin-op acceptor housing.
	coinZ := zCenter + 0.24
	mp.chrome.addBox(xFace+dir*0.022, yBase+1.16, coinZ, 0.044, 0.24, 0.15)
	mp.cushion.addBox(xFace+dir*0.046, yBase+1.21, coinZ-0.02, 0.010, 0.05, 0.016)
	mp.cushion.addBox(xFace+dir*0.046, yBase+1.10, coinZ, 0.012, 0.055, 0.065)

	// Recessed photo delivery chute & catch tray.
	trayY := yBase + 0.78
	mp.chrome.addBox(xFace+dir*0.028, trayY, coinZ, 0.056, 0.16, 0.18)
	mp.cushion.addBox(xFace+dir*0.042, trayY-0.01, coinZ, 0.034, 0.11, 0.13)
	// A freshly printed photo strip resting in the tray.
	mp.photos.addBox(xFace+dir*0.048, trayY-0.03, coinZ+0.01, 0.006, 0.09, 0.038)

	// Framed sample photo strip display window on exterior panel.
	dispZ := zCenter - 0.16
	dispY := yBase + 1.24
	mp.chrome.addBox(xFace+dir*0.014, dispY, dispZ, 0.028, 0.56, 0.44)
	mp.cushion.addBox(xFace+dir*0.020, dispY, dispZ, 0.012, 0.50, 0.38)
	// 4 vertical sample photo strips with subtle seed jitter.
	for i := 0; i < 4; i++ {
		sz := dispZ - 0.13 + float64(i)*0.086 + rng.rangeFloat(-0.004, 0.004)
		sy := dispY + rng.rangeFloat(-0.012, 0.012)
		mp.photos.addBox(xFace+dir*0.029, sy, sz, 0.006, 0.36, 0.058)
		// 4 miniature dark photo frames along each strip.
		for f := 0; f < 4; f++ {
			fy := sy - 0.125 + float64(f)*0.082
			mp.trim.addBox(xFace+dir*0.033, fy, sz, 0.004, 0.062, 0.046)
		}
	}
	mp.glass.addBox(xFace+dir*0.036, dispY, dispZ, 0.006, 0.50, 0.38)
}

func mphtAddBacklitMarquee(mp *mphtParts, cx, yBot, cz, w, h, d float64, lit bool) {
	// Outer steel/trim light-box housing.
	mp.trim.addBox(cx, yBot+h*0.5, cz, w, h, d)
	// Front & back glowing translucent marquee panels.
	mp.lit.addBox(cx, yBot+h*0.5, cz+d*0.5+0.006, w-0.08, h-0.06, 0.012)
	mp.lit.addBox(cx, yBot+h*0.5, cz-d*0.5-0.006, w-0.08, h-0.06, 0.012)
	// Side illuminated bands.
	mp.lit.addBox(cx+w*0.5+0.006, yBot+h*0.5, cz, 0.012, h-0.06, d-0.08)
	mp.lit.addBox(cx-w*0.5-0.006, yBot+h*0.5, cz, 0.012, h-0.06, d-0.08)
	// Raised geometric "PHOTOS" lettering bar silhouettes across front & side.
	letterCount := 6
	span := w - 0.20
	for i := 0; i < letterCount; i++ {
		lx := cx - span*0.5 + (float64(i)+0.5)*span/float64(letterCount)
		mp.body.addBox(lx, yBot+h*0.5, cz+d*0.5+0.015, span/float64(letterCount)*0.58, h*0.48, 0.008)
	}
	_ = lit
}

// -----------------------------------------------------------------------------
// Preset 1: Classic Retro Mall Photo Booth
// -----------------------------------------------------------------------------

func mphtBuildClassic(opts mphtOptions, rng *mphtRNG, mp *mphtParts) {
	w, d, h := 1.12, 1.56, 2.18
	wallT := 0.06
	plinthH := 0.08
	roofH := 0.10
	marqueeH := 0.28
	bodyTop := h - marqueeH - roofH

	// Base kickplate plinth & interior floor deck.
	mp.trim.addBox(0, plinthH*0.5, 0, w+0.02, plinthH, d+0.02)
	mp.cushion.addBox(0, plinthH+0.01, 0, w-wallT*2, 0.02, d-wallT*2)

	// Left solid wall (-X).
	wallH := bodyTop - plinthH
	wallY := plinthH + wallH*0.5
	mp.body.addBox(-w*0.5+wallT*0.5, wallY, 0, wallT, wallH, d)
	// Decorative horizontal two-tone waist stripe on exterior walls.
	mp.trim.addBox(-w*0.5-0.005, plinthH+0.92, 0, 0.012, 0.10, d+0.01)

	// Front solid camera wall (+Z) and back wall (-Z).
	mp.body.addBox(0, wallY, d*0.5-wallT*0.5, w, wallH, wallT)
	mp.body.addBox(0, wallY, -d*0.5+wallT*0.5, w, wallH, wallT)
	mp.trim.addBox(0, plinthH+0.92, d*0.5+0.005, w+0.01, 0.10, 0.012)
	mp.trim.addBox(0, plinthH+0.92, -d*0.5-0.005, w+0.01, 0.10, 0.012)

	// Right wall (+X) with doorway opening toward the rear (-Z half) and enclosed front (+Z half).
	frontSegD := 0.56
	mp.body.addBox(w*0.5-wallT*0.5, wallY, d*0.5-frontSegD*0.5, wallT, wallH, frontSegD)
	mp.trim.addBox(w*0.5+0.005, plinthH+0.92, d*0.5-frontSegD*0.5, 0.012, 0.10, frontSegD+0.01)
	// Doorway header transom bar.
	doorZ0 := -d*0.5 + wallT
	doorZ1 := d*0.5 - frontSegD
	headerH := 0.14
	mp.body.addBox(w*0.5-wallT*0.5, bodyTop-headerH*0.5, (doorZ0+doorZ1)*0.5, wallT, headerH, doorZ1-doorZ0)

	// Chrome corner trim strips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.chrome.addBox(sx*(w*0.5+0.004), wallY, sz*(d*0.5+0.004), 0.024, wallH, 0.024)
		}
	}

	// Roof cornice + backlit "PHOTOS" marquee.
	mp.body.addBox(0, bodyTop+roofH*0.5, 0, w+0.04, roofH, d+0.04)
	mphtAddBacklitMarquee(mp, 0, bodyTop+roofH, 0, w-0.06, marqueeH, d-0.16, opts.Lit)

	// Chrome curtain rod, rings, and pleated privacy curtain across right doorway.
	rodY := bodyTop - headerH - 0.03
	mp.chrome.addCylinderAxis(w*0.5-0.03, rodY, doorZ0-0.02, w*0.5-0.03, rodY, doorZ1+0.02, 0.012, 0.012, 10, true)
	mp.curtain.addPleatedCurtain(true, w*0.5-0.025, doorZ0+0.02, doorZ1-0.02, plinthH+0.08, rodY-0.01, opts.Curtain, 7, rng)
	mphtAddCurtainRings(mp.chrome, true, w*0.5-0.025, doorZ0+0.02, doorZ1-0.02, rodY, opts.Curtain, 7)

	// Interior chrome swivel stool & camera/flash console.
	mphtAddSwivelStool(mp, -0.04, -0.24, 0.56, 0.18, rng)
	mphtAddCameraColumn(mp, -0.02, d*0.5-wallT-0.08, plinthH, bodyTop, -1.0, opts.Lit)

	// Interior ceiling light diffuser.
	mp.lit.addBox(0, bodyTop-0.012, -0.10, 0.42, 0.020, 0.54)

	// Exterior coin-op dispenser, delivery tray & sample photo strips on left wall (-X).
	mphtAddExteriorDispenser(mp, -w*0.5, 0.0, plinthH, -1.0, rng)
}

// -----------------------------------------------------------------------------
// Preset 2: Japanese Harajuku Purikura Twin-Chamber Booth
// -----------------------------------------------------------------------------

func mphtBuildPurikura(opts mphtOptions, rng *mphtRNG, mp *mphtParts) {
	w, d, h := 2.10, 1.72, 2.32
	wallT := 0.07
	plinthH := 0.08
	bodyTop := 1.98

	// Rounded-look wide base plinth & floor mat.
	mp.trim.addBox(0, plinthH*0.5, 0, w+0.04, plinthH, d+0.04)
	mp.cushion.addBox(0, plinthH+0.01, 0, w-wallT*2, 0.02, d-wallT*2)

	wallH := bodyTop - plinthH
	wallY := plinthH + wallH*0.5

	// Back wall (-Z), left wall (-X), right wall (+X), and central twin-chamber divider.
	mp.body.addBox(0, wallY, -d*0.5+wallT*0.5, w, wallH, wallT)
	mp.body.addBox(-w*0.5+wallT*0.5, wallY, 0, wallT, wallH, d)
	mp.body.addBox(w*0.5-wallT*0.5, wallY, 0, wallT, wallH, d)
	mp.trim.addBox(0.05, wallY, -0.08, 0.06, wallH, d-0.28)

	// Front wall (+Z) with twin doorway openings (left shooting entry, right editing entry).
	centerPostW := 0.24
	sidePostW := 0.18
	mp.body.addBox(0.05, wallY, d*0.5-wallT*0.5, centerPostW, wallH, wallT)
	mp.body.addBox(-w*0.5+sidePostW*0.5, wallY, d*0.5-wallT*0.5, sidePostW, wallH, wallT)
	mp.body.addBox(w*0.5-sidePostW*0.5, wallY, d*0.5-wallT*0.5, sidePostW, wallH, wallT)
	// Front header fascia above both doors.
	mp.body.addBox(0, bodyTop-0.10, d*0.5-wallT*0.5, w, 0.20, wallT)

	// Dual pleated pastel curtains on front twin entries.
	lDoorX0, lDoorX1 := -w*0.5+sidePostW, 0.05-centerPostW*0.5
	rDoorX0, rDoorX1 := 0.05+centerPostW*0.5, w*0.5-sidePostW
	rodY := bodyTop - 0.22
	mp.chrome.addCylinderAxis(lDoorX0-0.02, rodY, d*0.5-0.03, lDoorX1+0.02, rodY, d*0.5-0.03, 0.012, 0.012, 10, true)
	mp.curtain.addPleatedCurtain(false, d*0.5-0.025, lDoorX0+0.02, lDoorX1-0.02, plinthH+0.06, rodY-0.01, opts.Curtain, 6, rng)
	mp.chrome.addCylinderAxis(rDoorX0-0.02, rodY, d*0.5-0.03, rDoorX1+0.02, rodY, d*0.5-0.03, 0.012, 0.012, 10, true)
	mp.curtain.addPleatedCurtain(false, d*0.5-0.025, rDoorX0+0.02, rDoorX1-0.02, plinthH+0.06, rodY-0.01, opts.Curtain, 6, rng)

	// Roof deck + oversized kawaii glowing marquee crown with heart & star emblems.
	mp.trim.addBox(0, bodyTop+0.05, 0, w+0.06, 0.10, d+0.06)
	marqH := h - bodyTop - 0.10
	mp.body.addBox(0, bodyTop+0.10+marqH*0.5, 0.08, w-0.08, marqH, d-0.24)
	mp.lit.addBox(0, bodyTop+0.10+marqH*0.5, d*0.5-0.03, w-0.22, marqH-0.06, 0.02)
	// Decorative glowing heart in center and twin 5-point stars flanking it.
	crownY := bodyTop + 0.10 + marqH*0.55
	mp.lit.addHeart(0, crownY+0.04, d*0.5+0.02, 0.16, 0.045)
	mp.lit.addStar(-0.62, crownY+0.02, d*0.5+0.02, 0.13, 0.055, 0.040, 5)
	mp.lit.addStar(0.62, crownY+0.02, d*0.5+0.02, 0.13, 0.055, 0.040, 5)

	// Left shooting chamber: large softbox studio flash wall & dual lenses on back wall (-Z).
	shootX := (lDoorX0 + lDoorX1) * 0.5
	mp.lit.addBox(shootX, plinthH+1.25, -d*0.5+wallT+0.03, 0.72, 0.52, 0.03)
	mp.chrome.addCylinderAxis(shootX-0.12, plinthH+1.22, -d*0.5+wallT+0.04, shootX-0.12, plinthH+1.22, -d*0.5+wallT+0.10, 0.042, 0.038, 14, true)
	mp.glass.addCylinderAxis(shootX-0.12, plinthH+1.22, -d*0.5+wallT+0.09, shootX-0.12, plinthH+1.22, -d*0.5+wallT+0.11, 0.030, 0.028, 12, true)
	mp.chrome.addCylinderAxis(shootX+0.12, plinthH+1.36, -d*0.5+wallT+0.04, shootX+0.12, plinthH+1.36, -d*0.5+wallT+0.10, 0.038, 0.034, 14, true)
	mp.glass.addCylinderAxis(shootX+0.12, plinthH+1.36, -d*0.5+wallT+0.09, shootX+0.12, plinthH+1.36, -d*0.5+wallT+0.11, 0.026, 0.024, 12, true)

	// Right editing chamber: twin angled doodle touchscreens & sticker output tray.
	editX := (rDoorX0 + rDoorX1) * 0.5
	mp.trim.addBox(editX, plinthH+0.78, -d*0.5+wallT+0.14, 0.74, 0.42, 0.24)
	mp.chrome.addRotBox(editX-0.18, plinthH+1.14, -d*0.5+wallT+0.12, 0.30, 0.24, 0.03, -0.32, 0, 0)
	mp.lit.addRotBox(editX-0.18, plinthH+1.14, -d*0.5+wallT+0.14, 0.26, 0.20, 0.012, -0.32, 0, 0)
	mp.chrome.addRotBox(editX+0.18, plinthH+1.14, -d*0.5+wallT+0.12, 0.30, 0.24, 0.03, -0.32, 0, 0)
	mp.lit.addRotBox(editX+0.18, plinthH+1.14, -d*0.5+wallT+0.14, 0.26, 0.20, 0.012, -0.32, 0, 0)

	// Exterior left-side editing screen & sticker dispenser with sample purikura sheets.
	mphtAddExteriorDispenser(mp, -w*0.5, 0.08, plinthH, -1.0, rng)
	// Exterior right-side glowing neon accent strips.
	mp.lit.addBox(w*0.5+0.01, wallY, -0.45, 0.018, wallH*0.86, 0.035)
	mp.lit.addBox(w*0.5+0.01, wallY, 0.45, 0.018, wallH*0.86, 0.035)
}

// -----------------------------------------------------------------------------
// Preset 3: European/Japanese Train-Station Passport / ID Photo Kiosk
// -----------------------------------------------------------------------------

func mphtBuildPassport(opts mphtOptions, rng *mphtRNG, mp *mphtParts) {
	w, d, h := 1.08, 1.48, 2.12
	wallT := 0.055
	plinthH := 0.07
	signH := 0.24
	bodyTop := h - signH - 0.06

	// Recessed dark steel base kickplate.
	mp.cushion.addBox(0, plinthH*0.5, 0, w-0.04, plinthH, d-0.04)
	mp.trim.addBox(0, plinthH+0.015, 0, w, 0.03, d)

	wallH := bodyTop - plinthH - 0.03
	wallY := plinthH + 0.03 + wallH*0.5

	// Brushed steel enclosure (left, front, back, partial right).
	mp.body.addBox(-w*0.5+wallT*0.5, wallY, 0, wallT, wallH, d)
	mp.body.addBox(0, wallY, d*0.5-wallT*0.5, w, wallH, wallT)
	mp.body.addBox(0, wallY, -d*0.5+wallT*0.5, w, wallH, wallT)
	// Biometric white/light-gray backdrop interior lining on back wall.
	mp.photos.addBox(0, wallY, -d*0.5+wallT+0.008, w-wallT*2-0.04, wallH-0.08, 0.012)

	frontSegD := 0.54
	mp.body.addBox(w*0.5-wallT*0.5, wallY, d*0.5-frontSegD*0.5, wallT, wallH, frontSegD)
	doorZ0 := -d*0.5 + wallT
	doorZ1 := d*0.5 - frontSegD
	mp.body.addBox(w*0.5-wallT*0.5, bodyTop-0.06, (doorZ0+doorZ1)*0.5, wallT, 0.12, doorZ1-doorZ0)

	// Corporate blue accent vertical column stripes.
	mp.trim.addBox(-w*0.5-0.005, wallY, d*0.5-0.14, 0.012, wallH, 0.22)
	mp.trim.addBox(w*0.5+0.005, wallY, d*0.5-0.14, 0.012, wallH, 0.22)

	// Sleek glowing blue wrap-around "ID / PASSPORT" header light-box.
	mp.trim.addBox(0, bodyTop+0.03, 0, w+0.02, 0.06, d+0.02)
	mp.trim.addBox(0, bodyTop+0.06+signH*0.5, 0, w, signH, d)
	mp.lit.addBox(0, bodyTop+0.06+signH*0.5, d*0.5+0.007, w-0.06, signH-0.05, 0.012)
	mp.lit.addBox(-w*0.5-0.007, bodyTop+0.06+signH*0.5, 0, 0.012, signH-0.05, d-0.08)
	mp.lit.addBox(w*0.5+0.007, bodyTop+0.06+signH*0.5, 0, 0.012, signH-0.05, d-0.08)

	// Navy pleated privacy curtain on recessed chrome track.
	rodY := bodyTop - 0.14
	mp.chrome.addCylinderAxis(w*0.5-0.03, rodY, doorZ0, w*0.5-0.03, rodY, doorZ1, 0.010, 0.010, 10, true)
	mp.curtain.addPleatedCurtain(true, w*0.5-0.025, doorZ0+0.02, doorZ1-0.02, plinthH+0.10, rodY-0.01, opts.Curtain, 6, rng)

	// Interior chrome swivel stool & biometric camera/LED strips.
	mphtAddSwivelStool(mp, -0.02, -0.22, 0.54, 0.17, rng)
	mphtAddCameraColumn(mp, 0, d*0.5-wallT-0.08, plinthH+0.03, bodyTop, -1.0, opts.Lit)
	// Vertical studio LED diffuser bars flanking camera.
	for _, sx := range []float64{-0.22, 0.22} {
		mp.lit.addBox(sx, plinthH+1.20, d*0.5-wallT-0.14, 0.035, 0.56, 0.018)
	}

	// Exterior contactless payment panel, instruction screen & passport photo tray on left wall.
	mphtAddExteriorDispenser(mp, -w*0.5, 0.04, plinthH+0.03, -1.0, rng)
	mp.lit.addBox(-w*0.5-0.016, plinthH+1.44, 0.34, 0.014, 0.22, 0.28)
}

// -----------------------------------------------------------------------------
// Preset 4: 1950s Varnished Oak & Brass Boardwalk Photo Booth
// -----------------------------------------------------------------------------

func mphtBuildVintage(opts mphtOptions, rng *mphtRNG, mp *mphtParts) {
	w, d, h := 1.16, 1.58, 2.26
	wallT := 0.07
	plinthH := 0.10
	marqueeH := 0.30
	bodyTop := h - marqueeH - 0.10

	// Stepped oak base plinth molding.
	mp.trim.addBox(0, plinthH*0.35, 0, w+0.08, plinthH*0.7, d+0.08)
	mp.body.addBox(0, plinthH*0.85, 0, w+0.03, plinthH*0.3, d+0.03)
	mp.cushion.addBox(0, plinthH+0.01, 0, w-wallT*2, 0.02, d-wallT*2)

	wallH := bodyTop - plinthH
	wallY := plinthH + wallH*0.5

	// Varnished oak walls.
	mp.body.addBox(-w*0.5+wallT*0.5, wallY, 0, wallT, wallH, d)
	mp.body.addBox(0, wallY, d*0.5-wallT*0.5, w, wallH, wallT)
	mp.body.addBox(0, wallY, -d*0.5+wallT*0.5, w, wallH, wallT)

	frontSegD := 0.58
	mp.body.addBox(w*0.5-wallT*0.5, wallY, d*0.5-frontSegD*0.5, wallT, wallH, frontSegD)
	doorZ0 := -d*0.5 + wallT
	doorZ1 := d*0.5 - frontSegD
	mp.body.addBox(w*0.5-wallT*0.5, bodyTop-0.08, (doorZ0+doorZ1)*0.5, wallT, 0.16, doorZ1-doorZ0)

	// Raised wooden wainscot paneling rails & corner pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.trim.addBox(sx*(w*0.5+0.01), wallY, sz*(d*0.5+0.01), 0.055, wallH, 0.055)
		}
	}
	mp.trim.addBox(-w*0.5-0.01, plinthH+0.78, 0, 0.022, 0.06, d)
	mp.trim.addBox(0, plinthH+0.78, d*0.5+0.01, w, 0.06, 0.022)
	mp.trim.addBox(0, plinthH+0.78, -d*0.5-0.01, w, 0.06, 0.022)

	// Crown molding cornice.
	mp.trim.addBox(0, bodyTop+0.05, 0, w+0.10, 0.10, d+0.10)

	// Boardwalk marquee header studded with warm glowing incandescent bulbs on brass sockets.
	marqY := bodyTop + 0.10 + marqueeH*0.5
	mp.trim.addBox(0, marqY, 0, w-0.04, marqueeH, d-0.12)
	mp.lit.addBox(0, marqY, (d-0.12)*0.5+0.006, w-0.16, marqueeH-0.10, 0.012)
	mp.lit.addBox(-(w-0.04)*0.5-0.006, marqY, 0, 0.012, marqueeH-0.10, d-0.24)
	mp.lit.addBox((w-0.04)*0.5+0.006, marqY, 0, 0.012, marqueeH-0.10, d-0.24)

	// Row of warm marquee bulbs along front & sides.
	bulbCountX := 7
	for i := 0; i < bulbCountX; i++ {
		bx := -(w * 0.44) + float64(i)*(w*0.88)/float64(bulbCountX-1)
		for _, by := range []float64{bodyTop + 0.12, bodyTop + 0.10 + marqueeH - 0.02} {
			mp.chrome.addCylinderAxis(bx, by, (d-0.12)*0.5, bx, by, (d-0.12)*0.5+0.022, 0.012, 0.010, 8, false)
			mp.lit.addSphere(bx, by, (d-0.12)*0.5+0.032, 0.016, 0.016, 0.016, 8, 6)
		}
	}

	// Brass curtain rod, brass rings, and heavy velvet pleated curtain.
	rodY := bodyTop - 0.18
	mp.chrome.addCylinderAxis(w*0.5-0.03, rodY, doorZ0-0.02, w*0.5-0.03, rodY, doorZ1+0.02, 0.014, 0.014, 10, true)
	mp.curtain.addPleatedCurtain(true, w*0.5-0.025, doorZ0+0.02, doorZ1-0.02, plinthH+0.05, rodY-0.01, opts.Curtain, 8, rng)
	mphtAddCurtainRings(mp.chrome, true, w*0.5-0.025, doorZ0+0.02, doorZ1-0.02, rodY, opts.Curtain, 8)

	// Interior brass swivel stool & brass-trimmed vintage camera console.
	mphtAddSwivelStool(mp, -0.04, -0.24, 0.58, 0.18, rng)
	mphtAddCameraColumn(mp, -0.02, d*0.5-wallT-0.08, plinthH, bodyTop, -1.0, opts.Lit)

	// Exterior brass coin-op mechanism & sepia sample strip cabinet.
	mphtAddExteriorDispenser(mp, -w*0.5, 0.0, plinthH, -1.0, rng)
}

// -----------------------------------------------------------------------------
// Preset 5: Wedding / Event Open-Air Ring-Light Selfie Booth
// -----------------------------------------------------------------------------

func mphtBuildSelfie(opts mphtOptions, rng *mphtRNG, mp *mphtParts) {
	// Rear free-standing tubular backdrop frame & draped curtain.
	frameW := 1.92
	frameH := 2.15
	frameZ := -0.68

	// Heavy flat backdrop base feet.
	for _, sx := range []float64{-1, 1} {
		px := sx * frameW * 0.5
		mp.trim.addBox(px, 0.012, frameZ, 0.34, 0.024, 0.44)
		mp.chrome.addCylinderY(px, 0.024, frameH, frameZ, 0.020, 0.018, 12, false, true)
	}
	// Top horizontal backdrop crossbar.
	mp.chrome.addCylinderAxis(-frameW*0.5-0.04, frameH, frameZ, frameW*0.5+0.04, frameH, frameZ, 0.018, 0.018, 12, true)
	// Draped pleated backdrop curtain (responds to -curtain).
	mp.curtain.addPleatedCurtain(false, frameZ+0.02, -frameW*0.47, frameW*0.47, 0.04, frameH-0.02, opts.Curtain, 10, rng)

	// Plush red-carpet runner mat on floor.
	mp.curtain.addBox(0, 0.008, 0.04, 1.18, 0.016, 1.48)
	mp.trim.addBox(0, 0.004, 0.04, 1.24, 0.008, 1.54)

	// Flanking velvet-rope stanchion posts.
	for _, sx := range []float64{-1, 1} {
		sxPos := sx * 0.72
		mp.chrome.addCylinderY(sxPos, 0.0, 0.032, 0.34, 0.14, 0.12, 14, true, true)
		mp.chrome.addCylinderY(sxPos, 0.032, 0.88, 0.34, 0.022, 0.020, 12, false, true)
		mp.chrome.addSphere(sxPos, 0.91, 0.34, 0.038, 0.038, 0.038, 10, 8)
	}

	// Front tripod halo ring-light tablet stand.
	standZ := 0.62
	hubY := 0.64
	// 3 splayed tripod legs reaching y=0.
	for i := 0; i < 3; i++ {
		a := math.Pi/6 + float64(i)*2*math.Pi/3
		fx := math.Cos(a) * 0.42
		fz := standZ + math.Sin(a)*0.42
		mp.trim.addCylinderAxis(fx, 0.014, fz, 0, hubY, standZ, 0.014, 0.018, 10, true)
		mp.cushion.addCylinderY(fx, 0.0, 0.022, fz, 0.024, 0.020, 10, true, true)
	}
	// Telescoping center column.
	mp.trim.addCylinderY(0, hubY-0.08, 1.18, standZ, 0.028, 0.026, 14, true, true)
	mp.chrome.addCylinderY(0, 1.18, 1.54, standZ, 0.020, 0.020, 14, false, true)

	// Tilted tablet capture bezel + glowing circular halo ring-light facing -Z (toward guests).
	ringY := 1.66
	mp.trim.addTorusXY(0, ringY, standZ, 0.26, 0.034, 28, 12)
	mp.lit.addTorusXY(0, ringY, standZ-0.020, 0.26, 0.024, 28, 10)
	// Slim tablet screen centered inside the ring light.
	mp.trim.addBox(0, ringY, standZ+0.008, 0.24, 0.32, 0.022)
	if opts.Lit {
		mp.lit.addBox(0, ringY, standZ-0.005, 0.21, 0.28, 0.008)
	} else {
		mp.glass.addBox(0, ringY, standZ-0.005, 0.21, 0.28, 0.008)
	}
	// Tiny camera lens above tablet screen.
	mp.chrome.addCylinderAxis(0, ringY+0.125, standZ-0.006, 0, ringY+0.125, standZ-0.018, 0.012, 0.010, 10, true)
	mp.glass.addCylinderAxis(0, ringY+0.125, standZ-0.017, 0, ringY+0.125, standZ-0.020, 0.008, 0.007, 10, true)

	// Compact dye-sub photo printer pedestal beside tripod stand with sample prints.
	prX, prZ := 0.54, 0.56
	mp.body.addBox(prX, 0.44, prZ, 0.36, 0.88, 0.38)
	mp.trim.addBox(prX, 0.03, prZ, 0.40, 0.06, 0.42)
	mp.trim.addBox(prX, 0.99, prZ, 0.30, 0.22, 0.32)
	mp.chrome.addBox(prX, 0.96, prZ-0.17, 0.16, 0.06, 0.04)
	mp.photos.addBox(prX, 0.94, prZ-0.19, 0.11, 0.006, 0.14)
	mp.photos.addBox(prX-0.06, 1.105, prZ+0.02, 0.08, 0.008, 0.12)
}

// -----------------------------------------------------------------------------
// Preset 6: Cyberpunk Biometric Identity / Holo-Capture Booth
// -----------------------------------------------------------------------------

func mphtBuildCyber(opts mphtOptions, rng *mphtRNG, mp *mphtParts) {
	w, d, h := 1.26, 1.62, 2.34
	wallT := 0.08
	plinthH := 0.10
	bodyTop := 2.02

	// Armored beveled base deck with glowing floor calibration frame.
	mp.trim.addBox(0, plinthH*0.5, 0, w+0.06, plinthH, d+0.06)
	mp.cushion.addBox(0, plinthH+0.012, 0, w-0.18, 0.024, d-0.18)
	mp.lit.addBox(0, plinthH+0.026, -0.10, 0.62, 0.008, 0.025)
	mp.lit.addBox(0, plinthH+0.026, 0.28, 0.62, 0.008, 0.025)
	mp.lit.addBox(-0.30, plinthH+0.026, 0.09, 0.025, 0.008, 0.40)
	mp.lit.addBox(0.30, plinthH+0.026, 0.09, 0.025, 0.008, 0.40)

	wallH := bodyTop - plinthH
	wallY := plinthH + wallH*0.5

	// Heavy armored dark gunmetal walls (left, front, back, partial right).
	mp.body.addBox(-w*0.5+wallT*0.5, wallY, 0, wallT, wallH, d)
	mp.body.addBox(0, wallY, d*0.5-wallT*0.5, w, wallH, wallT)
	mp.body.addBox(0, wallY, -d*0.5+wallT*0.5, w, wallH, wallT)

	frontSegD := 0.58
	mp.body.addBox(w*0.5-wallT*0.5, wallY, d*0.5-frontSegD*0.5, wallT, wallH, frontSegD)
	doorZ0 := -d*0.5 + wallT
	doorZ1 := d*0.5 - frontSegD
	mp.trim.addBox(w*0.5-wallT*0.5, bodyTop-0.08, (doorZ0+doorZ1)*0.5, wallT+0.02, 0.16, doorZ1-doorZ0)

	// Exterior armored structural ribs & neon cyan vertical edge strips.
	for _, rz := range []float64{-0.52, 0.0, 0.52} {
		mp.trim.addBox(-w*0.5-0.022, wallY, rz, 0.044, wallH-0.12, 0.08)
	}
	for _, sx := range []float64{-1, 1} {
		mp.lit.addBox(sx*(w*0.5+0.012), wallY, d*0.5+0.012, 0.020, wallH*0.92, 0.020)
		mp.lit.addBox(sx*(w*0.5+0.012), wallY, -d*0.5-0.012, 0.020, wallH*0.92, 0.020)
	}

	// Cantilevered overhead biometric scanner canopy + floating angled holo-header.
	mp.trim.addBox(0, bodyTop+0.07, 0, w+0.12, 0.14, d+0.12)
	// Roof cooling vent fins.
	for i := -2; i <= 2; i++ {
		mp.body.addBox(float64(i)*0.18, bodyTop+0.16, -0.10, 0.08, 0.06, d-0.36)
	}
	// Angled glowing holo-marquee banner.
	mp.trim.addRotBox(0, h-0.12, d*0.5+0.05, w-0.06, 0.22, 0.04, -0.18, 0, 0)
	mp.lit.addRotBox(0, h-0.12, d*0.5+0.072, w-0.14, 0.16, 0.012, -0.18, 0, 0)

	// Segmented glowing cyan holographic scan-curtain across doorway (slides open with -curtain).
	fullSpan := doorZ1 - doorZ0
	activeSpan := fullSpan * (1.0 - 0.80*opts.Curtain)
	beamCount := 9
	for i := 0; i < beamCount; i++ {
		t := (float64(i) + 0.5) / float64(beamCount)
		bz := doorZ0 + 0.02 + t*activeSpan
		jitter := rng.rangeFloat(-0.008, 0.008)
		mp.curtain.addBox(w*0.5-0.03+jitter, plinthH+0.96, bz, 0.016, bodyTop-plinthH-0.22, activeSpan/float64(beamCount)*0.55)
	}
	// Overhead laser emitter bar for holo-curtain.
	mp.chrome.addBox(w*0.5-0.03, bodyTop-0.17, (doorZ0+doorZ1)*0.5, 0.05, 0.04, fullSpan)

	// Interior cantilevered metallic seat + biometric multi-lens ring scanner.
	mp.trim.addBox(-0.08, plinthH+0.44, -0.34, 0.42, 0.06, 0.36)
	mp.trim.addBox(-0.08, plinthH+0.24, -d*0.5+wallT+0.10, 0.14, 0.44, 0.18)
	mp.cushion.addBox(-0.08, plinthH+0.49, -0.34, 0.38, 0.05, 0.32)

	// Biometric retinal/facial ring scanner array on front interior wall (+Z).
	scanZ := d*0.5 - wallT - 0.06
	mp.trim.addBox(0, plinthH+1.20, scanZ, 0.62, 0.72, 0.10)
	mp.chrome.addTorusXY(0, plinthH+1.26, scanZ-0.05, 0.16, 0.022, 20, 10)
	mp.lit.addTorusXY(0, plinthH+1.26, scanZ-0.062, 0.16, 0.014, 20, 8)
	mp.glass.addCylinderAxis(0, plinthH+1.26, scanZ-0.05, 0, plinthH+1.26, scanZ-0.075, 0.065, 0.060, 16, true)

	// Exterior angled holographic data terminal & ID-chip dispenser on left wall (-X).
	mp.trim.addRotBox(-w*0.5-0.07, plinthH+1.16, 0.22, 0.05, 0.34, 0.42, 0, 0, 0.24)
	mp.lit.addRotBox(-w*0.5-0.095, plinthH+1.16, 0.22, 0.012, 0.28, 0.36, 0, 0, 0.24)
	mphtAddExteriorDispenser(mp, -w*0.5, -0.26, plinthH, -1.0, rng)
}

// -----------------------------------------------------------------------------
// Build & Export Pipeline
// -----------------------------------------------------------------------------

func mphtBuildScene(opts mphtOptions) (*scenemodel.Built, mphtReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mphtDefaultPreset
	}
	if !mphtValidPreset(preset) {
		return nil, mphtReport{}, fmt.Errorf("gen mesh photobooth: unsupported style %q", opts.Preset)
	}
	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		color = mphtDefaultColorForPreset(preset)
	}
	if !mphtValidColor(color) {
		return nil, mphtReport{}, fmt.Errorf("gen mesh photobooth: unsupported color %q", opts.Color)
	}
	scale := opts.Scale
	if scale <= 0 {
		scale = mphtDefaultScale
	}
	curtain := opts.Curtain
	if curtain < 0 {
		curtain = 0
	} else if curtain > 1 {
		curtain = 1
	}

	normOpts := mphtOptions{
		Preset:  preset,
		Scale:   scale,
		Curtain: curtain,
		Lit:     opts.Lit,
		Color:   color,
		Seed:    opts.Seed,
	}

	rng := mphtNewRNG(normOpts.Seed)
	mp := mphtNewParts()

	switch preset {
	case "classic":
		mphtBuildClassic(normOpts, rng, mp)
	case "purikura":
		mphtBuildPurikura(normOpts, rng, mp)
	case "passport":
		mphtBuildPassport(normOpts, rng, mp)
	case "vintage":
		mphtBuildVintage(normOpts, rng, mp)
	case "selfie":
		mphtBuildSelfie(normOpts, rng, mp)
	case "cyber":
		mphtBuildCyber(normOpts, rng, mp)
	}

	// Uniformly scale all vertices and ground cleanly on y=0.
	minY := math.Inf(1)
	s32 := float32(scale)
	for _, sm := range mp.all() {
		for i := range sm.positions {
			sm.positions[i].X *= s32
			sm.positions[i].Y *= s32
			sm.positions[i].Z *= s32
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shift := float32(minY)
		for _, sm := range mp.all() {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	pal := mphtPaletteFor(color, normOpts.Lit)
	entries := []struct {
		sm  *mphtSubmesh
		mat scenemodel.Material
	}{
		{mp.body, mphtMakeMaterial("photobooth_body", pal.body)},
		{mp.trim, mphtMakeMaterial("photobooth_trim", pal.trim)},
		{mp.curtain, mphtMakeMaterial("photobooth_curtain", pal.curtain)},
		{mp.chrome, mphtMakeMaterial("photobooth_chrome", pal.chrome)},
		{mp.cushion, mphtMakeMaterial("photobooth_cushion", pal.cushion)},
		{mp.glass, mphtMakeMaterial("photobooth_glass", pal.glass)},
		{mp.lit, mphtMakeMaterial("photobooth_lit", pal.lit)},
		{mp.photos, mphtMakeMaterial("photobooth_photos", pal.photos)},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range e.sm.positions {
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

	nodeName := "photobooth_" + preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mphtReport{}, fmt.Errorf("gen mesh photobooth: build scene graph: %w", err)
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

	rep := mphtReport{
		Preset:    preset,
		Color:     color,
		Scale:     scale,
		Curtain:   curtain,
		Lit:       normOpts.Lit,
		Seed:      normOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mphtCleanVec3(bMin),
		BoundsMax: mphtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mphtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mphtWriteGLB(outPath string, opts mphtOptions) (mphtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mphtReport{}, errors.New("gen mesh photobooth: output path is required")
	}

	built, rep, err := mphtBuildScene(opts)
	if err != nil {
		return mphtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mphtReport{}, fmt.Errorf("gen mesh photobooth: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mphtReport{}, fmt.Errorf("gen mesh photobooth: mkdir: %w", err)
	}
	if err := mphtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mphtReport{}, fmt.Errorf("gen mesh photobooth: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mphtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshphotobooth-*.tmp")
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
