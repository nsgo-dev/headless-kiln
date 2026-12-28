package meshch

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcheckoutCommand = &clikit.Command{
	Name:    "meshcheckout",
	Summary: "Generate procedural supermarket checkout lanes, self-checkout kiosks, convenience counters, fast-food registers, and cyber RFID portals",
	Define:  mchkDefine,
}

const (
	mchkDefaultPreset = "supermarket"
	mchkDefaultColor  = "blue"
	mchkDefaultScale  = 1.0
	mchkDefaultSeed   = int64(1)
)

type mchkOptions struct {
	Preset string
	Color  string
	Scale  float64
	Items  bool
	Lit    bool
	Seed   int64
}

type mchkReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Items     bool       `json:"items"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchkResult struct {
	clikit.Result
	mchkReport
}

func mchkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		items   bool
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mchkDefaultPreset, "checkout `style`: supermarket, selfcheckout, convenience, express, fastfood, or cyber")
	fs.Float64Var(&scale, "scale", mchkDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&items, "items", true, "populate conveyor belt and shelves with groceries, candy, snacks, or trays")
	fs.BoolVar(&lit, "lit", true, "include backlit lane-number lantern, status beacon, and glowing POS screens")
	fs.StringVar(&color, "color", mchkDefaultColor, "counter `color` theme: blue, red, green, gray, or cyber")
	fs.Int64Var(&seed, "seed", mchkDefaultSeed, "deterministic PRNG `seed` for grocery item layout and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh checkout takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh checkout needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mchkValidPreset(presetNorm) {
			return clikit.Usagef("-style must be supermarket, selfcheckout, convenience, express, fastfood, or cyber, got %q", preset)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if !mchkValidColor(colorNorm) {
			return clikit.Usagef("-color must be blue, red, green, gray, or cyber, got %q", color)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mchkOptions{
			Preset: presetNorm,
			Color:  colorNorm,
			Scale:  scale,
			Items:  items,
			Lit:    lit,
			Seed:   seed,
		}

		built, rep, err := mchkBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return err
		}
		rep.Output = outPath

		doc := mchkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcheckout"},
			mchkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, items=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Items, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mchkValidPreset(p string) bool {
	switch p {
	case "supermarket", "selfcheckout", "convenience", "express", "fastfood", "cyber":
		return true
	default:
		return false
	}
}

func mchkValidColor(c string) bool {
	switch c {
	case "blue", "red", "green", "gray", "cyber":
		return true
	default:
		return false
	}
}

type mchkPalette struct {
	bodyHex   string
	beltHex   string
	steelHex  string
	chromeHex string
	glassHex  string
	glowHex   string
	itemsHex  string
	accentHex string
	bodyRough float32
	bodyMetal float32
	glowGain  float32
}

func mchkPaletteFor(colorName, preset string) mchkPalette {
	p := mchkPalette{
		bodyHex:   "#24569A",
		beltHex:   "#1A1D22",
		steelHex:  "#B8C0C8",
		chromeHex: "#DCE2E8",
		glassHex:  "#BCE4F5",
		glowHex:   "#FFF0BE",
		itemsHex:  "#48A652",
		accentHex: "#DE4E2E",
		bodyRough: 0.34,
		bodyMetal: 0.14,
		glowGain:  2.2,
	}
	switch colorName {
	case "red":
		p.bodyHex = "#B52B2B"
		p.glowHex = "#FFECB8"
		p.itemsHex = "#3488B5"
		p.accentHex = "#E8AA2C"
	case "green":
		p.bodyHex = "#297849"
		p.glowHex = "#EEFFDF"
		p.itemsHex = "#D65A38"
		p.accentHex = "#E6A22E"
	case "gray":
		p.bodyHex = "#4B535E"
		p.glowHex = "#E8F4FF"
		p.itemsHex = "#39968A"
		p.accentHex = "#EB7628"
	case "cyber":
		p.bodyHex = "#1A2230"
		p.beltHex = "#12151C"
		p.steelHex = "#7A8899"
		p.chromeHex = "#C2D4E6"
		p.glassHex = "#6CF0FF"
		p.glowHex = "#28F2FF"
		p.itemsHex = "#6BF048"
		p.accentHex = "#FF2E94"
		p.bodyRough = 0.24
		p.bodyMetal = 0.42
		p.glowGain = 3.0
	}
	if preset == "selfcheckout" && colorName != "cyber" {
		// Self-checkout kiosks feature a crisp green/status beacon glow.
		p.glowHex = "#5BF084"
	}
	if preset == "cyber" && colorName != "cyber" {
		p.glowGain = 2.8
		p.bodyRough = 0.26
		p.bodyMetal = 0.35
	}
	return p
}

func mchkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mchkHexLinear(hexStr string) [3]float32 {
	s := strings.TrimPrefix(hexStr, "#")
	var v uint32
	for i := 0; i < len(s); i++ {
		v <<= 4
		ch := s[i]
		switch {
		case ch >= '0' && ch <= '9':
			v |= uint32(ch - '0')
		case ch >= 'a' && ch <= 'f':
			v |= uint32(ch-'a') + 10
		case ch >= 'A' && ch <= 'F':
			v |= uint32(ch-'A') + 10
		}
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mchkSRGBToLinear(r)),
		float32(mchkSRGBToLinear(g)),
		float32(mchkSRGBToLinear(b)),
	}
}

type mchkRNG struct {
	state uint64
}

func mchkNewRNG(seed int64) *mchkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mchkRNG{state: s}
}

func (r *mchkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mchkRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func (r *mchkRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mchkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mchkSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mchkSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3) {
	uLen := float32(math.Hypot(float64(p1.X-p0.X), math.Hypot(float64(p1.Y-p0.Y), float64(p1.Z-p0.Z))))
	vLen := float32(math.Hypot(float64(p3.X-p0.X), math.Hypot(float64(p3.Y-p0.Y), float64(p3.Z-p0.Z))))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	i0 := s.addVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(p1, n, math3d.Vec2{X: uLen, Y: 0})
	i2 := s.addVertex(p2, n, math3d.Vec2{X: uLen, Y: vLen})
	i3 := s.addVertex(p3, n, math3d.Vec2{X: 0, Y: vLen})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mchkSubmesh) addTri(p0, p1, p2 math3d.Vec3, n math3d.Vec3) {
	i0 := s.addVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(p1, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(p2, n, math3d.Vec2{X: 0.5, Y: 1})
	s.indices = append(s.indices, i0, i1, i2)
}

func mchkRotateVec(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mchkNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (s *mchkSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	xf := func(lx, ly, lz float32) math3d.Vec3 {
		r := mchkRotateVec(math3d.Vec3{X: lx, Y: ly, Z: lz}, rx, ry, rz)
		return math3d.Vec3{X: r.X + float32(cx), Y: r.Y + float32(cy), Z: r.Z + float32(cz)}
	}
	nf := func(nx, ny, nz float32) math3d.Vec3 {
		return mchkNormalize(mchkRotateVec(math3d.Vec3{X: nx, Y: ny, Z: nz}, rx, ry, rz))
	}

	// +X face
	s.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0))
	// -X face
	s.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0))
	// +Y face
	s.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0))
	// -Y face
	s.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0))
	// +Z face
	s.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1))
	// -Z face
	s.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1))
}

func (s *mchkSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mchkSubmesh) addBoxMinMax(x0, y0, z0, x1, y1, z1 float64) {
	s.addBox((x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5, x1-x0, y1-y0, z1-z0)
}

// addCylinderY creates a Y-aligned tapered cylinder from y0 to y0+h.
func (s *mchkSubmesh) addCylinderY(cx, y0, cz, rBot, rTop, h float64, segs int) {
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		n0 := mchkNormalize(math3d.Vec3{X: float32(c0), Y: float32(slope), Z: float32(s0)})
		n1 := mchkNormalize(math3d.Vec3{X: float32(c1), Y: float32(slope), Z: float32(s1)})

		b0 := math3d.Vec3{X: float32(cx + rBot*c0), Y: float32(y0), Z: float32(cz + rBot*s0)}
		b1 := math3d.Vec3{X: float32(cx + rBot*c1), Y: float32(y0), Z: float32(cz + rBot*s1)}
		t1 := math3d.Vec3{X: float32(cx + rTop*c1), Y: float32(y1), Z: float32(cz + rTop*s1)}
		t0 := math3d.Vec3{X: float32(cx + rTop*c0), Y: float32(y1), Z: float32(cz + rTop*s0)}

		// Outward winding around +Y: b0 -> t0 -> t1 -> b1 (since angle increases from +X toward +Z, which is CW from +Y).
		vb0 := s.addVertex(b0, n0, math3d.Vec2{X: u0, Y: 0})
		vt0 := s.addVertex(t0, n0, math3d.Vec2{X: u0, Y: float32(h)})
		vt1 := s.addVertex(t1, n1, math3d.Vec2{X: u1, Y: float32(h)})
		vb1 := s.addVertex(b1, n1, math3d.Vec2{X: u1, Y: 0})
		if rBot > 1e-6 {
			s.indices = append(s.indices, vb0, vt0, vb1)
		}
		if rTop > 1e-6 {
			s.indices = append(s.indices, vt0, vt1, vb1)
		}

		if rTop > 1e-6 {
			s.addTri(
				math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)},
				t1, t0,
				math3d.Vec3{X: 0, Y: 1, Z: 0},
			)
		}
		if rBot > 1e-6 {
			s.addTri(
				math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)},
				b0, b1,
				math3d.Vec3{X: 0, Y: -1, Z: 0},
			)
		}
	}
}

// addCylinderZ creates a horizontal cylinder aligned along Z centered at (cx, cy, cz).
func (s *mchkSubmesh) addCylinderZ(cx, cy, cz, r, length float64, segs int) {
	if r <= 1e-6 || length <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	z0 := cz - length*0.5
	z1 := cz + length*0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		n0 := math3d.Vec3{X: float32(c0), Y: float32(s0), Z: 0}
		n1 := math3d.Vec3{X: float32(c1), Y: float32(s1), Z: 0}

		p00 := math3d.Vec3{X: float32(cx + r*c0), Y: float32(cy + r*s0), Z: float32(z0)}
		p10 := math3d.Vec3{X: float32(cx + r*c1), Y: float32(cy + r*s1), Z: float32(z0)}
		p11 := math3d.Vec3{X: float32(cx + r*c1), Y: float32(cy + r*s1), Z: float32(z1)}
		p01 := math3d.Vec3{X: float32(cx + r*c0), Y: float32(cy + r*s0), Z: float32(z1)}

		v00 := s.addVertex(p00, n0, math3d.Vec2{X: u0, Y: 0})
		v10 := s.addVertex(p10, n1, math3d.Vec2{X: u1, Y: 0})
		v11 := s.addVertex(p11, n1, math3d.Vec2{X: u1, Y: float32(length)})
		v01 := s.addVertex(p01, n0, math3d.Vec2{X: u0, Y: float32(length)})
		s.indices = append(s.indices, v00, v10, v11, v00, v11, v01)

		s.addTri(math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)}, p01, p11, math3d.Vec3{X: 0, Y: 0, Z: 1})
		s.addTri(math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)}, p10, p00, math3d.Vec3{X: 0, Y: 0, Z: -1})
	}
}

// addCylinderX creates a horizontal cylinder aligned along X centered at (cx, cy, cz).
func (s *mchkSubmesh) addCylinderX(cx, cy, cz, r, length float64, segs int) {
	if r <= 1e-6 || length <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	x0 := cx - length*0.5
	x1 := cx + length*0.5
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		n0 := math3d.Vec3{X: 0, Y: float32(c0), Z: float32(s0)}
		n1 := math3d.Vec3{X: 0, Y: float32(c1), Z: float32(s1)}

		p00 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}
		p10 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		p11 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		p01 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}

		v00 := s.addVertex(p00, n0, math3d.Vec2{X: u0, Y: 0})
		v10 := s.addVertex(p10, n1, math3d.Vec2{X: u1, Y: 0})
		v11 := s.addVertex(p11, n1, math3d.Vec2{X: u1, Y: float32(length)})
		v01 := s.addVertex(p01, n0, math3d.Vec2{X: u0, Y: float32(length)})
		s.indices = append(s.indices, v00, v10, v11, v00, v11, v01)

		s.addTri(math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}, p01, p11, math3d.Vec3{X: 1, Y: 0, Z: 0})
		s.addTri(math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}, p10, p00, math3d.Vec3{X: -1, Y: 0, Z: 0})
	}
}

// addTriPrismZ adds a triangular prism along Z (used for customer divider bars and milk carton roofs).
func (s *mchkSubmesh) addTriPrismZ(cx, y0, cz, widthX, heightY, lengthZ float64) {
	hx := float32(widthX * 0.5)
	hz := float32(lengthZ * 0.5)
	xL, xR := float32(cx)-hx, float32(cx)+hx
	yB, yT := float32(y0), float32(y0+heightY)
	zF, zB := float32(cz)+hz, float32(cz)-hz
	xC := float32(cx)

	// Bottom face
	s.addQuad(
		math3d.Vec3{X: xL, Y: yB, Z: zB},
		math3d.Vec3{X: xR, Y: yB, Z: zB},
		math3d.Vec3{X: xR, Y: yB, Z: zF},
		math3d.Vec3{X: xL, Y: yB, Z: zF},
		math3d.Vec3{X: 0, Y: -1, Z: 0},
	)
	// Right slope
	nR := mchkNormalize(math3d.Vec3{X: float32(heightY), Y: float32(widthX * 0.5), Z: 0})
	s.addQuad(
		math3d.Vec3{X: xR, Y: yB, Z: zF},
		math3d.Vec3{X: xR, Y: yB, Z: zB},
		math3d.Vec3{X: xC, Y: yT, Z: zB},
		math3d.Vec3{X: xC, Y: yT, Z: zF},
		nR,
	)
	// Left slope
	nL := mchkNormalize(math3d.Vec3{X: -float32(heightY), Y: float32(widthX * 0.5), Z: 0})
	s.addQuad(
		math3d.Vec3{X: xL, Y: yB, Z: zB},
		math3d.Vec3{X: xL, Y: yB, Z: zF},
		math3d.Vec3{X: xC, Y: yT, Z: zF},
		math3d.Vec3{X: xC, Y: yT, Z: zB},
		nL,
	)
	// +Z and -Z end caps
	s.addTri(
		math3d.Vec3{X: xL, Y: yB, Z: zF},
		math3d.Vec3{X: xR, Y: yB, Z: zF},
		math3d.Vec3{X: xC, Y: yT, Z: zF},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
	)
	s.addTri(
		math3d.Vec3{X: xR, Y: yB, Z: zB},
		math3d.Vec3{X: xL, Y: yB, Z: zB},
		math3d.Vec3{X: xC, Y: yT, Z: zB},
		math3d.Vec3{X: 0, Y: 0, Z: -1},
	)
}

func (s *mchkSubmesh) groundAndScale(shiftY, scale float64) {
	sc := float32(scale)
	sy := float32(shiftY)
	for i := range s.positions {
		p := s.positions[i]
		s.positions[i] = math3d.Vec3{
			X: p.X * sc,
			Y: (p.Y + sy) * sc,
			Z: p.Z * sc,
		}
	}
}

type mchkBuckets struct {
	body   *mchkSubmesh
	belt   *mchkSubmesh
	steel  *mchkSubmesh
	chrome *mchkSubmesh
	glass  *mchkSubmesh
	glow   *mchkSubmesh
	items  *mchkSubmesh
	accent *mchkSubmesh
}

func mchkNewBuckets() *mchkBuckets {
	return &mchkBuckets{
		body:   &mchkSubmesh{},
		belt:   &mchkSubmesh{},
		steel:  &mchkSubmesh{},
		chrome: &mchkSubmesh{},
		glass:  &mchkSubmesh{},
		glow:   &mchkSubmesh{},
		items:  &mchkSubmesh{},
		accent: &mchkSubmesh{},
	}
}

func (b *mchkBuckets) all() []*mchkSubmesh {
	return []*mchkSubmesh{b.body, b.belt, b.steel, b.chrome, b.glass, b.glow, b.items, b.accent}
}

func mchkCombinedBounds(sms []*mchkSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range sms {
		for _, p := range sm.positions {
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
	}
	return bMin, bMax
}

func mchkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

// mchkAddPOSMonitor builds a cashier POS touchscreen monitor on a chrome post,
// paired with a keyboard/keypad and receipt printer.
func mchkAddPOSMonitor(b *mchkBuckets, x, yDeck, z, yaw float64) {
	// Chrome mounting post
	b.chrome.addCylinderY(x, yDeck, z, 0.022, 0.020, 0.24, 12)
	b.belt.addCylinderY(x, yDeck, z, 0.048, 0.045, 0.022, 12)

	// Angled monitor bezel and glowing screen
	tilt := -0.34
	mx, my, mz := x, yDeck+0.34, z
	b.belt.addRotBox(mx, my, mz, 0.34, 0.25, 0.032, tilt, yaw, 0)
	// Screen face offset slightly along local +Z after tilt/yaw
	off := mchkRotateVec(math3d.Vec3{X: 0, Y: 0, Z: 0.017}, tilt, yaw, 0)
	b.glow.addRotBox(mx+float64(off.X), my+float64(off.Y), mz+float64(off.Z), 0.30, 0.21, 0.006, tilt, yaw, 0)

	// Compact receipt printer beside the stand
	px := x + 0.22*math.Cos(yaw)
	pz := z - 0.22*math.Sin(yaw)
	b.belt.addBox(px, yDeck+0.055, pz, 0.13, 0.11, 0.15)
	b.steel.addBox(px, yDeck+0.112, pz+0.02, 0.08, 0.008, 0.014)
}

// mchkAddCardTerminal builds a customer contactless card reader on an angled chrome stalk.
func mchkAddCardTerminal(b *mchkBuckets, x, yDeck, z, yaw float64) {
	b.chrome.addCylinderY(x, yDeck, z, 0.014, 0.014, 0.14, 10)
	b.belt.addRotBox(x, yDeck+0.17, z, 0.095, 0.15, 0.034, -0.55, yaw, 0)
	off := mchkRotateVec(math3d.Vec3{X: 0, Y: 0.03, Z: 0.018}, -0.55, yaw, 0)
	b.glow.addRotBox(x+float64(off.X), yDeck+0.17+float64(off.Y), z+float64(off.Z), 0.072, 0.052, 0.006, -0.55, yaw, 0)
	b.chrome.addRotBox(x, yDeck+0.125, z, 0.068, 0.014, 0.038, -0.55, yaw, 0)
}

// mchkAddLanePole builds a tall chrome lane-number pole with an illuminated lantern box.
func mchkAddLanePole(b *mchkBuckets, x, yBase, z, height, boxW, boxH, boxD float64) {
	b.steel.addCylinderY(x, yBase, z, 0.052, 0.044, 0.035, 14)
	poleH := height - boxH
	b.chrome.addCylinderY(x, yBase+0.03, z, 0.020, 0.018, poleH, 14)

	yBox := yBase + poleH + boxH*0.5
	// Top and bottom housing caps + side frame
	b.belt.addBox(x, yBox+boxH*0.5+0.014, z, boxW+0.02, 0.028, boxD+0.02)
	b.belt.addBox(x, yBox-boxH*0.5-0.014, z, boxW+0.02, 0.028, boxD+0.02)
	b.belt.addBox(x-boxW*0.5-0.008, yBox, z, 0.018, boxH, boxD+0.016)
	b.belt.addBox(x+boxW*0.5+0.008, yBox, z, 0.018, boxH, boxD+0.016)
	// Illuminated translucent light box core
	b.glow.addBox(x, yBox, z, boxW, boxH, boxD)
	// Subtle dark lane-number digit bars on both front and back faces
	b.belt.addBox(x, yBox, z+boxD*0.5+0.004, 0.026, boxH*0.58, 0.008)
	b.belt.addBox(x-0.022, yBox+boxH*0.24, z+boxD*0.5+0.004, 0.036, 0.022, 0.008)
	b.belt.addBox(x, yBox, z-boxD*0.5-0.004, 0.026, boxH*0.58, 0.008)
	b.belt.addBox(x+0.022, yBox+boxH*0.24, z-boxD*0.5-0.004, 0.036, 0.022, 0.008)
}

// mchkAddGroceryItems populates a rectangular zone on a conveyor belt or counter
// with boxes, milk cartons, bottles, and cans deterministically.
func mchkAddGroceryItems(b *mchkBuckets, rng *mchkRNG, x0, x1, ySurf, z0, z1 float64, count int) {
	if count <= 0 {
		return
	}
	spanX := x1 - x0
	stepX := spanX / float64(count)
	for i := 0; i < count; i++ {
		cx := x0 + (float64(i)+0.5)*stepX + rng.rangeF(-stepX*0.18, stepX*0.18)
		cz := rng.rangeF(z0+0.07, z1-0.07)
		yaw := rng.rangeF(-0.35, 0.35)
		kind := rng.intn(4)
		target := b.items
		if i%2 == 1 {
			target = b.accent
		}
		switch kind {
		case 0:
			// Cereal / grocery box
			w := rng.rangeF(0.11, 0.17)
			h := rng.rangeF(0.18, 0.27)
			d := rng.rangeF(0.055, 0.085)
			target.addRotBox(cx, ySurf+h*0.5, cz, w, h, d, 0, yaw, 0)
		case 1:
			// Milk / juice carton with pitched top
			w := rng.rangeF(0.075, 0.095)
			h := rng.rangeF(0.15, 0.20)
			target.addBox(cx, ySurf+h*0.5, cz, w, h, w)
			target.addTriPrismZ(cx, ySurf+h, cz, w, 0.038, w)
		case 2:
			// Soda / drink bottle with neck and cap
			r := rng.rangeF(0.034, 0.044)
			h := rng.rangeF(0.16, 0.22)
			target.addCylinderY(cx, ySurf, cz, r, r, h*0.68, 12)
			target.addCylinderY(cx, ySurf+h*0.68, cz, r, r*0.38, h*0.20, 12)
			b.chrome.addCylinderY(cx, ySurf+h*0.88, cz, r*0.40, r*0.40, h*0.12, 10)
		case 3:
			// Canned goods stack / food tin
			r := rng.rangeF(0.036, 0.048)
			h := rng.rangeF(0.09, 0.12)
			target.addCylinderY(cx, ySurf, cz, r, r, h, 12)
			b.steel.addCylinderY(cx, ySurf+h, cz, r*0.96, r*0.96, 0.008, 12)
		}
	}
}

// mchkAddImpulseRack builds a customer-side candy and magazine impulse rack.
func mchkAddImpulseRack(b *mchkBuckets, rng *mchkRNG, x0, x1, yBase, zFront float64, withItems bool) {
	w := x1 - x0
	cx := (x0 + x1) * 0.5
	depth := 0.20
	cz := zFront + depth*0.5

	// Back plate and side brackets
	b.steel.addBox(cx, yBase+0.42, zFront+0.015, w, 0.84, 0.025)
	b.body.addBox(x0+0.015, yBase+0.42, cz, 0.03, 0.84, depth)
	b.body.addBox(x1-0.015, yBase+0.42, cz, 0.03, 0.84, depth)

	// 4 tiered shelves
	shelfYs := []float64{yBase + 0.16, yBase + 0.38, yBase + 0.60, yBase + 0.80}
	for si, sy := range shelfYs {
		b.steel.addBox(cx, sy, cz, w-0.04, 0.018, depth)
		// Chrome front retainer lip
		b.chrome.addBox(cx, sy+0.026, zFront+depth-0.008, w-0.04, 0.034, 0.012)
		if !withItems {
			continue
		}
		// Stock shelves with candy bars / gum packs / magazines
		slots := int(math.Max(3, math.Floor((w-0.08)/0.14)))
		slotW := (w - 0.08) / float64(slots)
		for k := 0; k < slots; k++ {
			ix := x0 + 0.04 + (float64(k)+0.5)*slotW
			target := b.accent
			if (si+k)%2 == 0 {
				target = b.items
			}
			if si == 0 {
				// Bottom shelf: angled magazines
				target.addRotBox(ix, sy+0.11, cz, slotW*0.76, 0.19, 0.024, -0.25, 0, 0)
			} else {
				// Upper shelves: candy bars & snack packs
				h := rng.rangeF(0.08, 0.12)
				d := rng.rangeF(0.06, 0.10)
				target.addBox(ix, sy+0.01+h*0.5, cz+0.01, slotW*0.72, h, d)
			}
		}
	}
}

// mchkAddBagCarousel builds a rotary bagging carousel with 4 chrome arms and hanging bags.
func mchkAddBagCarousel(b *mchkBuckets, cx, cz float64) {
	// Weighted base and central chrome spindle
	b.belt.addCylinderY(cx, 0, cz, 0.24, 0.20, 0.06, 14)
	b.chrome.addCylinderY(cx, 0.06, cz, 0.030, 0.028, 0.86, 14)
	b.steel.addCylinderY(cx, 0.50, cz, 0.18, 0.18, 0.024, 14)
	b.steel.addCylinderY(cx, 0.90, cz, 0.065, 0.065, 0.030, 12)

	// 4 radial bag-holder arms with hanging plastic bag stacks
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx, dz := math.Cos(ang), math.Sin(ang)
		armX := cx + dx*0.18
		armZ := cz + dz*0.18
		b.chrome.addRotBox(armX, 0.88, armZ, 0.34, 0.018, 0.018, 0, -ang, 0)
		// Twin prongs & hanging plastic shopping bag bundle
		bagX := cx + dx*0.26
		bagZ := cz + dz*0.26
		b.accent.addRotBox(bagX, 0.72, bagZ, 0.035, 0.28, 0.22, 0, -ang, 0)
	}
}

// mchkBuildSupermarket constructs a full grocery checkout lane counter.
func mchkBuildSupermarket(opts mchkOptions, rng *mchkRNG, b *mchkBuckets) {
	// Recessed dark toe-kick base (y=0..0.10)
	b.belt.addBoxMinMax(-1.46, 0.00, -0.44, 1.06, 0.10, 0.44)

	// Main painted steel counter cabinet (y=0.10..0.85)
	b.body.addBoxMinMax(-1.50, 0.10, -0.48, 1.10, 0.85, 0.48)
	// Customer-side stainless bumper rail
	b.chrome.addCylinderX(-0.20, 0.28, 0.51, 0.016, 2.52, 10)
	b.chrome.addCylinderX(-0.20, 0.78, 0.51, 0.016, 2.52, 10)

	// Stainless top surround frame
	b.steel.addBoxMinMax(-1.52, 0.85, -0.50, 1.12, 0.88, 0.50)

	// Black rubber conveyor belt (x=-1.46..0.14)
	b.belt.addBoxMinMax(-1.46, 0.875, -0.26, 0.14, 0.905, 0.26)
	// Belt end rollers
	b.steel.addCylinderZ(-1.46, 0.882, 0, 0.026, 0.50, 12)
	b.steel.addCylinderZ(0.14, 0.882, 0, 0.026, 0.50, 12)
	// Raised belt guide rails
	b.steel.addBoxMinMax(-1.48, 0.88, -0.31, 0.16, 0.935, -0.26)
	b.steel.addBoxMinMax(-1.48, 0.88, 0.26, 0.16, 0.935, 0.31)
	// Subtle transverse conveyor ribs
	for x := -1.36; x <= 0.06; x += 0.24 {
		b.belt.addBox(x, 0.908, 0, 0.012, 0.006, 0.50)
	}

	// Customer "Next Customer" prism divider bar
	b.accent.addTriPrismZ(-0.55, 0.905, 0.0, 0.055, 0.048, 0.38)

	// Recessed flatbed laser barcode scanner + upright scanner hood (x=0.18..0.52)
	b.steel.addBoxMinMax(0.18, 0.875, -0.24, 0.52, 0.895, 0.24)
	b.glass.addBoxMinMax(0.24, 0.892, -0.15, 0.46, 0.902, 0.15)
	// Upright vertical scanner tower on cashier side
	b.belt.addBoxMinMax(0.22, 0.895, -0.34, 0.48, 1.07, -0.22)
	b.glass.addBoxMinMax(0.26, 0.92, -0.225, 0.44, 1.04, -0.212)
	// Laser glow strip inside scanner recess
	b.glow.addBox(0.35, 0.890, 0.0, 0.14, 0.006, 0.016)

	// Recessed stainless cash drawer below scanner on cashier side
	b.belt.addBoxMinMax(0.12, 0.70, -0.50, 0.58, 0.83, -0.45)
	b.steel.addBoxMinMax(0.15, 0.72, -0.515, 0.55, 0.81, -0.49)
	b.chrome.addBox(0.35, 0.765, -0.522, 0.12, 0.016, 0.014)

	// Stainless steel bagging deck at +X end (x=0.52..1.10)
	b.steel.addBoxMinMax(0.52, 0.85, -0.46, 1.10, 0.89, 0.46)
	b.steel.addBoxMinMax(0.54, 0.89, -0.46, 1.10, 0.96, -0.43)
	b.steel.addBoxMinMax(0.54, 0.89, 0.43, 1.10, 0.96, 0.46)

	// POS monitor & customer card reader
	mchkAddPOSMonitor(b, 0.36, 0.88, -0.38, 0.0)
	mchkAddCardTerminal(b, 0.42, 0.88, 0.38, math.Pi)

	// Rotary bagging carousel at the +X end
	mchkAddBagCarousel(b, 1.38, 0.0)

	// Tall illuminated lane-number sign pole
	mchkAddLanePole(b, 0.12, 0.88, -0.40, 1.48, 0.24, 0.26, 0.14)

	// Side impulse-buy candy & magazine rack on customer side (+Z)
	mchkAddImpulseRack(b, rng, -1.35, -0.15, 0.08, 0.48, opts.Items)

	// Groceries on conveyor belt
	if opts.Items {
		mchkAddGroceryItems(b, rng, -1.36, -0.68, 0.905, -0.22, 0.22, 4)
		mchkAddGroceryItems(b, rng, -0.42, 0.08, 0.905, -0.22, 0.22, 3)
	}
}

// mchkBuildSelfCheckout constructs a compact standalone self-checkout kiosk pod.
func mchkBuildSelfCheckout(opts mchkOptions, rng *mchkRNG, b *mchkBuckets) {
	// Main kiosk pedestal base (x=-0.38..0.24, z=-0.32..0.32)
	b.belt.addBoxMinMax(-0.36, 0.00, -0.30, 0.22, 0.08, 0.30)
	b.body.addBoxMinMax(-0.38, 0.08, -0.32, 0.24, 0.94, 0.32)
	// Front cash/coin acceptor panel and receipt slot
	b.belt.addBoxMinMax(-0.30, 0.56, 0.315, 0.14, 0.86, 0.34)
	b.steel.addBox(-0.18, 0.76, 0.345, 0.11, 0.032, 0.012)
	b.steel.addBox(0.03, 0.76, 0.345, 0.08, 0.048, 0.012)
	b.glow.addBox(-0.18, 0.79, 0.346, 0.09, 0.010, 0.006)

	// Top stainless scanner deck with recessed laser glass
	b.steel.addBoxMinMax(-0.40, 0.94, -0.34, 0.26, 0.98, 0.34)
	b.glass.addBoxMinMax(-0.24, 0.976, -0.16, 0.10, 0.988, 0.16)
	b.glow.addBox(-0.07, 0.974, 0.0, 0.14, 0.006, 0.014)

	// Upright touchscreen monitor housing on sleek rear neck
	b.body.addBoxMinMax(-0.26, 0.98, -0.28, 0.12, 1.18, -0.14)
	b.belt.addRotBox(-0.07, 1.36, -0.12, 0.44, 0.36, 0.055, -0.22, 0, 0)
	b.glow.addRotBox(-0.07, 1.36, -0.09, 0.39, 0.30, 0.008, -0.22, 0, 0)
	// Overhead camera bar above screen
	b.belt.addBox(-0.07, 1.56, -0.15, 0.22, 0.032, 0.04)
	b.chrome.addCylinderZ(-0.07, 1.56, -0.125, 0.010, 0.014, 10)

	// Handheld barcode scanner in chrome side cradle
	b.chrome.addBox(0.25, 1.16, -0.04, 0.05, 0.08, 0.05)
	b.belt.addRotBox(0.28, 1.16, 0.01, 0.042, 0.15, 0.048, 0.35, 0, -0.20)
	b.accent.addRotBox(0.29, 1.23, 0.05, 0.052, 0.058, 0.085, 0.35, 0, -0.20)

	// Card payment terminal on left side arm
	mchkAddCardTerminal(b, -0.36, 0.98, 0.18, 0.25)

	// Side scale bagging deck (x=0.24..0.88, y=0..0.78)
	b.belt.addBoxMinMax(0.24, 0.00, -0.28, 0.86, 0.08, 0.28)
	b.body.addBoxMinMax(0.24, 0.08, -0.30, 0.88, 0.74, 0.30)
	b.steel.addBoxMinMax(0.26, 0.74, -0.28, 0.86, 0.78, 0.28)
	// Chrome bag-frame prongs & hanging bags
	b.chrome.addCylinderY(0.32, 0.78, -0.22, 0.012, 0.012, 0.34, 10)
	b.chrome.addCylinderY(0.80, 0.78, -0.22, 0.012, 0.012, 0.34, 10)
	b.chrome.addCylinderX(0.56, 1.10, -0.22, 0.012, 0.50, 10)
	b.accent.addBox(0.46, 0.95, -0.19, 0.22, 0.26, 0.04)
	b.accent.addBox(0.68, 0.95, -0.19, 0.22, 0.26, 0.04)

	// Tall glowing green/red status beacon pole
	b.chrome.addCylinderY(-0.26, 0.98, -0.22, 0.016, 0.015, 0.96, 12)
	b.belt.addCylinderY(-0.26, 1.94, -0.22, 0.044, 0.044, 0.025, 14)
	b.glow.addCylinderY(-0.26, 1.965, -0.22, 0.040, 0.040, 0.18, 14)
	b.belt.addCylinderY(-0.26, 2.145, -0.22, 0.044, 0.036, 0.028, 14)

	if opts.Items {
		mchkAddGroceryItems(b, rng, 0.32, 0.80, 0.78, -0.16, 0.22, 3)
	}
}

// mchkBuildConvenience constructs a corner-store / konbini L-shaped retail counter.
func mchkBuildConvenience(opts mchkOptions, rng *mchkRNG, b *mchkBuckets) {
	// L-shaped toe-kick base
	b.belt.addBoxMinMax(-1.08, 0.00, -0.34, 1.08, 0.09, 0.34)
	b.belt.addBoxMinMax(0.46, 0.00, 0.34, 1.08, 0.09, 1.18)

	// Main front counter body + return wing body
	b.body.addBoxMinMax(-1.10, 0.09, -0.36, 1.10, 0.90, 0.36)
	b.body.addBoxMinMax(0.44, 0.09, 0.36, 1.10, 0.90, 1.20)

	// Accent fascia stripe along customer front
	b.accent.addBoxMinMax(-1.11, 0.42, 0.35, 0.45, 0.49, 0.375)
	b.accent.addBoxMinMax(0.43, 0.42, 0.35, 0.455, 0.49, 1.21)

	// Laminate / stainless countertop with slight overhang
	b.steel.addBoxMinMax(-1.14, 0.90, -0.40, 1.14, 0.94, 0.40)
	b.steel.addBoxMinMax(0.40, 0.90, 0.40, 1.14, 0.94, 1.24)

	// Built-in glass display showcase recessed into front-left counter (x=-0.98..0.22)
	b.steel.addBoxMinMax(-0.98, 0.50, 0.14, 0.22, 0.53, 0.38)
	b.steel.addBoxMinMax(-0.98, 0.70, 0.16, 0.22, 0.72, 0.36)
	// Chrome mullions
	b.chrome.addBox(-0.98, 0.70, 0.37, 0.022, 0.40, 0.022)
	b.chrome.addBox(-0.38, 0.70, 0.37, 0.020, 0.40, 0.020)
	b.chrome.addBox(0.22, 0.70, 0.37, 0.022, 0.40, 0.022)
	// Transparent display glass front & top
	b.glass.addBoxMinMax(-0.97, 0.52, 0.365, 0.21, 0.90, 0.385)
	b.glass.addBoxMinMax(-0.97, 0.935, 0.14, 0.21, 0.955, 0.38)

	// POS cash register, customer display, and card reader
	b.belt.addBoxMinMax(-0.08, 0.94, -0.30, 0.36, 1.03, 0.08)
	b.steel.addBox(0.14, 0.985, -0.305, 0.38, 0.06, 0.015)
	mchkAddPOSMonitor(b, 0.14, 1.03, -0.10, 0.0)
	mchkAddCardTerminal(b, -0.22, 0.94, 0.24, math.Pi)

	// Acrylic cashier sneeze guard on chrome clamps
	b.chrome.addCylinderY(-0.34, 0.94, 0.32, 0.016, 0.016, 0.06, 10)
	b.chrome.addCylinderY(0.32, 0.94, 0.32, 0.016, 0.016, 0.06, 10)
	b.glass.addBoxMinMax(-0.36, 0.98, 0.312, 0.34, 1.38, 0.328)

	// Countertop hot-snack / pastry display warmer on return wing
	b.steel.addBoxMinMax(0.54, 0.94, 0.56, 1.02, 1.00, 1.10)
	b.chrome.addBox(0.56, 1.18, 0.58, 0.02, 0.36, 0.02)
	b.chrome.addBox(1.00, 1.18, 0.58, 0.02, 0.36, 0.02)
	b.chrome.addBox(0.56, 1.18, 1.08, 0.02, 0.36, 0.02)
	b.chrome.addBox(1.00, 1.18, 1.08, 0.02, 0.36, 0.02)
	b.steel.addBoxMinMax(0.54, 1.35, 0.56, 1.02, 1.39, 1.10)
	b.glass.addBoxMinMax(0.55, 1.00, 0.57, 1.01, 1.35, 1.09)
	b.glow.addBox(0.78, 1.33, 0.83, 0.36, 0.018, 0.40)

	// Countertop impulse candy display tray
	b.body.addBoxMinMax(-0.98, 0.94, -0.22, -0.48, 1.08, 0.10)

	if opts.Items {
		// Showcase snacks & drinks inside glass front
		mchkAddGroceryItems(b, rng, -0.90, 0.14, 0.53, 0.18, 0.33, 4)
		mchkAddGroceryItems(b, rng, -0.90, 0.14, 0.72, 0.18, 0.33, 4)
		// Countertop snacks and warmers
		mchkAddGroceryItems(b, rng, -0.94, -0.52, 1.08, -0.18, 0.06, 3)
		mchkAddGroceryItems(b, rng, 0.60, 0.96, 1.00, 0.64, 1.02, 3)
	}
}

// mchkBuildExpress constructs a compact short-belt 10-items-or-less express lane counter.
func mchkBuildExpress(opts mchkOptions, rng *mchkRNG, b *mchkBuckets) {
	// Compact base and counter body (x=-0.94..0.94)
	b.belt.addBoxMinMax(-0.90, 0.00, -0.40, 0.90, 0.09, 0.40)
	b.body.addBoxMinMax(-0.94, 0.09, -0.44, 0.94, 0.85, 0.44)
	b.chrome.addCylinderX(0.0, 0.32, 0.47, 0.015, 1.82, 10)
	b.steel.addBoxMinMax(-0.96, 0.85, -0.46, 0.96, 0.88, 0.46)

	// Short conveyor belt (x=-0.90..-0.06)
	b.belt.addBoxMinMax(-0.90, 0.875, -0.24, -0.06, 0.905, 0.24)
	b.steel.addCylinderZ(-0.90, 0.882, 0, 0.024, 0.46, 12)
	b.steel.addCylinderZ(-0.06, 0.882, 0, 0.024, 0.46, 12)
	b.steel.addBoxMinMax(-0.92, 0.88, -0.28, -0.04, 0.93, -0.24)
	b.steel.addBoxMinMax(-0.92, 0.88, 0.24, -0.04, 0.93, 0.28)
	b.accent.addTriPrismZ(-0.42, 0.905, 0.0, 0.050, 0.044, 0.34)

	// Scanner & compact bagging shelf (x=-0.02..0.92)
	b.steel.addBoxMinMax(-0.02, 0.875, -0.22, 0.30, 0.895, 0.22)
	b.glass.addBoxMinMax(0.04, 0.892, -0.14, 0.24, 0.902, 0.14)
	b.glow.addBox(0.14, 0.890, 0.0, 0.12, 0.006, 0.014)

	// Compact stainless bagging well with twin bag hooks
	b.steel.addBoxMinMax(0.32, 0.85, -0.40, 0.92, 0.88, 0.40)
	b.chrome.addCylinderY(0.86, 0.88, -0.24, 0.012, 0.012, 0.30, 10)
	b.chrome.addCylinderY(0.86, 0.88, 0.24, 0.012, 0.012, 0.30, 10)
	b.chrome.addCylinderZ(0.86, 1.16, 0.0, 0.012, 0.50, 10)
	b.accent.addBox(0.84, 1.01, 0.0, 0.04, 0.26, 0.30)

	// POS & card terminal
	mchkAddPOSMonitor(b, 0.16, 0.88, -0.34, 0.0)
	mchkAddCardTerminal(b, 0.22, 0.88, 0.34, math.Pi)

	// Wide glowing EXPRESS lane sign pole
	mchkAddLanePole(b, -0.04, 0.88, -0.36, 1.42, 0.52, 0.24, 0.14)
	// Accent trim frame around express sign
	b.accent.addBox(-0.04, 2.06, -0.36, 0.56, 0.024, 0.16)

	// Slim side candy rack
	mchkAddImpulseRack(b, rng, -0.84, -0.16, 0.10, 0.44, opts.Items)

	if opts.Items {
		mchkAddGroceryItems(b, rng, -0.82, -0.12, 0.905, -0.20, 0.20, 3)
	}
}

// mchkBuildFastFood constructs a diner/burger-shop order counter with twin POS registers,
// napkin dispensers, and a cafeteria tray stack.
func mchkBuildFastFood(opts mchkOptions, rng *mchkRNG, b *mchkBuckets) {
	// Counter base & wide cabinet (x=-1.30..1.30)
	b.belt.addBoxMinMax(-1.26, 0.00, -0.38, 1.26, 0.09, 0.38)
	b.body.addBoxMinMax(-1.30, 0.09, -0.42, 1.30, 0.92, 0.42)

	// Bold horizontal diner trim stripes along customer front
	b.accent.addBoxMinMax(-1.31, 0.66, 0.415, 1.31, 0.74, 0.44)
	b.chrome.addBoxMinMax(-1.31, 0.63, 0.418, 1.31, 0.655, 0.436)
	b.chrome.addBoxMinMax(-1.31, 0.745, 0.418, 1.31, 0.77, 0.436)

	// Countertop
	b.steel.addBoxMinMax(-1.34, 0.92, -0.46, 1.34, 0.96, 0.46)

	// Customer stainless tray slide rail along +Z front
	for _, bx := range []float64{-1.05, -0.35, 0.35, 1.05} {
		b.chrome.addBox(bx, 0.82, 0.51, 0.028, 0.028, 0.18)
	}
	b.chrome.addCylinderX(0, 0.84, 0.48, 0.012, 2.52, 10)
	b.chrome.addCylinderX(0, 0.84, 0.55, 0.012, 2.52, 10)
	b.chrome.addCylinderX(0, 0.84, 0.62, 0.012, 2.52, 10)

	// Twin POS register stations at x=-0.68 and x=0.68
	for _, rx := range []float64{-0.68, 0.68} {
		b.belt.addBox(rx, 1.01, -0.10, 0.42, 0.10, 0.38)
		b.steel.addBox(rx, 1.01, -0.295, 0.38, 0.07, 0.012)
		mchkAddPOSMonitor(b, rx, 1.06, -0.12, 0.0)
		mchkAddCardTerminal(b, rx+0.26, 0.96, 0.26, math.Pi)
	}

	// Center condiment & napkin dispenser station
	for _, nx := range []float64{-0.18, 0.18} {
		b.chrome.addBox(nx, 1.05, 0.26, 0.11, 0.18, 0.14)
		b.belt.addBox(nx, 1.05, 0.332, 0.07, 0.12, 0.008)
	}
	// Straw / lid caddy
	b.belt.addBox(0.0, 1.03, 0.24, 0.18, 0.14, 0.14)
	b.chrome.addCylinderY(-0.04, 1.10, 0.24, 0.022, 0.022, 0.06, 10)
	b.chrome.addCylinderY(0.04, 1.10, 0.24, 0.022, 0.022, 0.06, 10)

	// Cafeteria tray stack at left end (x=-1.14)
	for i := 0; i < 6; i++ {
		ty := 0.968 + float64(i)*0.016
		b.accent.addBox(-1.14, ty, 0.04, 0.34, 0.012, 0.44)
	}

	// Illuminated "ORDER HERE" counter sign topper
	b.chrome.addCylinderY(-0.16, 0.96, -0.34, 0.014, 0.014, 0.26, 10)
	b.chrome.addCylinderY(0.16, 0.96, -0.34, 0.014, 0.014, 0.26, 10)
	b.belt.addBox(0.0, 1.32, -0.34, 0.56, 0.22, 0.08)
	b.glow.addBox(0.0, 1.32, -0.34, 0.52, 0.18, 0.09)

	if opts.Items {
		// Loaded meal tray in pickup zone + burger boxes and soda cups
		b.accent.addBox(0.0, 0.968, -0.02, 0.34, 0.012, 0.42)
		// Burger clamshell boxes
		b.items.addBox(-0.08, 1.015, -0.04, 0.12, 0.08, 0.12)
		b.accent.addBox(0.07, 1.01, -0.08, 0.11, 0.07, 0.11)
		// Drink cups with lids & straws
		for _, cx := range []float64{-0.09, 0.09} {
			cz := 0.10 + rng.rangeF(-0.02, 0.02)
			b.items.addCylinderY(cx, 0.974, cz, 0.030, 0.042, 0.14, 12)
			b.chrome.addCylinderY(cx, 1.114, cz, 0.044, 0.044, 0.012, 12)
			b.accent.addCylinderY(cx, 1.126, cz, 0.005, 0.005, 0.06, 8)
		}
		// Extra takeout bags at right pickup end
		b.items.addBox(1.12, 1.08, 0.08, 0.18, 0.24, 0.12)
	}
}

// mchkBuildCyber constructs a futuristic automated drone/RFID instant checkout portal lane.
func mchkBuildCyber(opts mchkOptions, rng *mchkRNG, b *mchkBuckets) {
	// Sleek floor plinth & conveyor RFID scan lane (x=-1.18..1.18)
	b.belt.addBoxMinMax(-1.18, 0.00, -0.48, 1.18, 0.08, 0.48)
	b.body.addBoxMinMax(-1.14, 0.08, -0.44, 1.14, 0.78, 0.44)

	// Glowing side trim channels along both sides of the lane
	b.glow.addBox(0.0, 0.44, 0.448, 2.10, 0.032, 0.016)
	b.glow.addBox(0.0, 0.44, -0.448, 2.10, 0.032, 0.016)

	// Dark RFID scan belt surface & brushed titanium edge rails
	b.belt.addBoxMinMax(-1.10, 0.78, -0.32, 0.68, 0.82, 0.32)
	b.steel.addBoxMinMax(-1.14, 0.78, -0.44, 1.14, 0.84, -0.32)
	b.steel.addBoxMinMax(-1.14, 0.78, 0.32, 1.14, 0.84, 0.44)

	// Twin arched RFID scan portal ribs spanning the lane
	for _, px := range []float64{-0.28, 0.28} {
		// Left & right angled portal pillars
		b.body.addBox(px, 1.48, -0.46, 0.12, 1.38, 0.12)
		b.body.addBox(px, 1.48, 0.46, 0.12, 1.38, 0.12)
		// Overhead gantry bridge
		b.body.addBox(px, 2.18, 0.0, 0.14, 0.12, 1.06)
		// Chamfered corner gussets
		b.steel.addRotBox(px, 2.04, -0.36, 0.13, 0.22, 0.10, 0.78, 0, 0)
		b.steel.addRotBox(px, 2.04, 0.36, 0.13, 0.22, 0.10, -0.78, 0, 0)
		// Inner glowing RFID laser-scan strips
		b.glow.addBox(px, 1.46, -0.395, 0.035, 1.16, 0.016)
		b.glow.addBox(px, 1.46, 0.395, 0.035, 1.16, 0.016)
		b.glow.addBox(px, 2.11, 0.0, 0.035, 0.018, 0.76)
	}
	// Longitudinal overhead bridge connecting both ribs + transparent side scan shields
	b.steel.addBox(0.0, 2.22, -0.42, 0.62, 0.06, 0.08)
	b.steel.addBox(0.0, 2.22, 0.42, 0.62, 0.06, 0.08)
	b.glass.addBoxMinMax(-0.22, 0.86, -0.45, 0.22, 2.02, -0.43)
	b.glass.addBoxMinMax(-0.22, 0.86, 0.43, 0.22, 2.02, 0.45)

	// Cantilevered holographic display panel on -Z side
	b.chrome.addBox(0.0, 1.32, -0.58, 0.08, 0.06, 0.24)
	b.belt.addBox(0.0, 1.32, -0.70, 0.56, 0.05, 0.06)
	b.glow.addRotBox(0.0, 1.62, -0.72, 0.64, 0.42, 0.016, 0.10, 0, 0)
	b.glass.addRotBox(0.0, 1.62, -0.72, 0.68, 0.46, 0.008, 0.10, 0, 0)

	// Automated drone dispatch / landing pad at +X end (x=0.92)
	b.steel.addCylinderY(0.92, 0.82, 0.0, 0.24, 0.22, 0.06, 8)
	b.glow.addCylinderY(0.92, 0.88, 0.0, 0.19, 0.19, 0.012, 8)
	b.belt.addCylinderY(0.92, 0.892, 0.0, 0.15, 0.15, 0.008, 8)

	// Biometric palm payment pedestal on customer (+Z) side
	b.body.addCylinderY(0.46, 0.08, 0.66, 0.08, 0.065, 0.92, 12)
	b.belt.addRotBox(0.46, 1.04, 0.66, 0.18, 0.05, 0.22, 0.45, 0, 0)
	b.glow.addRotBox(0.46, 1.06, 0.67, 0.13, 0.012, 0.16, 0.45, 0, 0)

	if opts.Items {
		// Futuristic RFID supply crates and energy canisters passing through portal
		for i := 0; i < 4; i++ {
			ix := -0.88 + float64(i)*0.48 + rng.rangeF(-0.06, 0.06)
			iz := rng.rangeF(-0.14, 0.14)
			if i%2 == 0 {
				w := rng.rangeF(0.18, 0.24)
				h := rng.rangeF(0.14, 0.20)
				d := rng.rangeF(0.16, 0.22)
				b.items.addBox(ix, 0.82+h*0.5, iz, w, h, d)
				b.accent.addBox(ix, 0.82+h+0.008, iz, w*0.82, 0.016, d*0.82)
			} else {
				r := rng.rangeF(0.05, 0.07)
				h := rng.rangeF(0.18, 0.24)
				b.accent.addCylinderY(ix, 0.82, iz, r, r, h, 10)
				b.chrome.addCylinderY(ix, 0.82+h, iz, r*0.75, r*0.75, 0.025, 10)
			}
		}
	}
}

func mchkBuild(opts mchkOptions) (*scenemodel.Built, mchkReport, error) {
	b := mchkNewBuckets()
	rng := mchkNewRNG(opts.Seed)

	switch opts.Preset {
	case "supermarket":
		mchkBuildSupermarket(opts, rng, b)
	case "selfcheckout":
		mchkBuildSelfCheckout(opts, rng, b)
	case "convenience":
		mchkBuildConvenience(opts, rng, b)
	case "express":
		mchkBuildExpress(opts, rng, b)
	case "fastfood":
		mchkBuildFastFood(opts, rng, b)
	case "cyber":
		mchkBuildCyber(opts, rng, b)
	default:
		return nil, mchkReport{}, fmt.Errorf("gen mesh checkout: unsupported style %q", opts.Preset)
	}

	all := b.all()
	bMin, bMax := mchkCombinedBounds(all)
	if bMax[1]-bMin[1] <= 1e-9 {
		return nil, mchkReport{}, fmt.Errorf("gen mesh checkout: style %q produced degenerate geometry", opts.Preset)
	}

	shiftY := -bMin[1]
	for _, sm := range all {
		sm.groundAndScale(shiftY, opts.Scale)
	}
	bMin, bMax = mchkCombinedBounds(all)
	bMin = mchkCleanVec3(bMin)
	bMax = mchkCleanVec3(bMax)

	pal := mchkPaletteFor(opts.Color, opts.Preset)
	bodyLin := mchkHexLinear(pal.bodyHex)
	beltLin := mchkHexLinear(pal.beltHex)
	steelLin := mchkHexLinear(pal.steelHex)
	chromeLin := mchkHexLinear(pal.chromeHex)
	glassLin := mchkHexLinear(pal.glassHex)
	glowLin := mchkHexLinear(pal.glowHex)
	itemsLin := mchkHexLinear(pal.itemsHex)
	accentLin := mchkHexLinear(pal.accentHex)

	glowEmissive := math3d.Vec3{}
	glowBase := math3d.Vec4{X: glowLin[0] * 0.22, Y: glowLin[1] * 0.22, Z: glowLin[2] * 0.22, W: 1}
	glowRough := float32(0.28)
	if opts.Lit {
		glowBase = math3d.Vec4{X: glowLin[0], Y: glowLin[1], Z: glowLin[2], W: 1}
		glowEmissive = math3d.Vec3{
			X: glowLin[0] * pal.glowGain,
			Y: glowLin[1] * pal.glowGain,
			Z: glowLin[2] * pal.glowGain,
		}
		glowRough = 0.14
	}

	type mchkSlot struct {
		name string
		sm   *mchkSubmesh
		mat  scenemodel.Material
	}
	slots := []mchkSlot{
		{
			name: "checkout_body",
			sm:   b.body,
			mat: scenemodel.Material{
				Name:      "checkout_body",
				BaseColor: math3d.Vec4{X: bodyLin[0], Y: bodyLin[1], Z: bodyLin[2], W: 1},
				Metallic:  pal.bodyMetal,
				Roughness: pal.bodyRough,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "checkout_belt",
			sm:   b.belt,
			mat: scenemodel.Material{
				Name:      "checkout_belt",
				BaseColor: math3d.Vec4{X: beltLin[0], Y: beltLin[1], Z: beltLin[2], W: 1},
				Metallic:  0.04,
				Roughness: 0.82,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "checkout_steel",
			sm:   b.steel,
			mat: scenemodel.Material{
				Name:      "checkout_steel",
				BaseColor: math3d.Vec4{X: steelLin[0], Y: steelLin[1], Z: steelLin[2], W: 1},
				Metallic:  0.88,
				Roughness: 0.24,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "checkout_chrome",
			sm:   b.chrome,
			mat: scenemodel.Material{
				Name:      "checkout_chrome",
				BaseColor: math3d.Vec4{X: chromeLin[0], Y: chromeLin[1], Z: chromeLin[2], W: 1},
				Metallic:  0.95,
				Roughness: 0.14,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "checkout_glass",
			sm:   b.glass,
			mat: scenemodel.Material{
				Name:        "checkout_glass",
				BaseColor:   math3d.Vec4{X: glassLin[0], Y: glassLin[1], Z: glassLin[2], W: 0.34},
				Metallic:    0.0,
				Roughness:   0.06,
				IOR:         1.52,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			name: "checkout_glow",
			sm:   b.glow,
			mat: scenemodel.Material{
				Name:      "checkout_glow",
				BaseColor: glowBase,
				Metallic:  0.0,
				Roughness: glowRough,
				Emissive:  glowEmissive,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "checkout_items",
			sm:   b.items,
			mat: scenemodel.Material{
				Name:      "checkout_items",
				BaseColor: math3d.Vec4{X: itemsLin[0], Y: itemsLin[1], Z: itemsLin[2], W: 1},
				Metallic:  0.05,
				Roughness: 0.48,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "checkout_accent",
			sm:   b.accent,
			mat: scenemodel.Material{
				Name:      "checkout_accent",
				BaseColor: math3d.Vec4{X: accentLin[0], Y: accentLin[1], Z: accentLin[2], W: 1},
				Metallic:  0.06,
				Roughness: 0.44,
				IOR:       1.5,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	matList := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.sm.indices) == 0 {
			continue
		}
		totalTris += len(sl.sm.indices) / 3
		matNames[nextID] = sl.name
		matList = append(matList, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sm.positions,
				Normals:   sl.sm.normals,
				UVs:       sl.sm.uvs,
				Indices:   sl.sm.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		nextID++
	}

	nodeName := "checkout_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mchkReport{}, fmt.Errorf("gen mesh checkout: build scene graph: %w", err)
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
	scenelod.NameMaterials(built, matNames)

	rep := mchkReport{
		Preset:    opts.Preset,
		Color:     opts.Color,
		Scale:     opts.Scale,
		Items:     opts.Items,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matList,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}
