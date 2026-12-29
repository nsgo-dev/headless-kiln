package meshbr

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

var MeshbridgecraneCommand = &clikit.Command{
	Name:    "meshbridgecrane",
	Summary: "Generate procedural factory overhead double-girder bridge crane, foundry ladle crane, and sci-fi hangar gantry hoist GLBs",
	Define:  mbrgcDefine,
}

const (
	mbrgcDefaultStyle    = "factory"
	mbrgcDefaultMaterial = "auto"
	mbrgcDefaultSpan     = 16.0
	mbrgcDefaultWidth    = 4.2
	mbrgcDefaultHeight   = 9.5
	mbrgcDefaultTrolley  = 0.50
	mbrgcDefaultDrop     = 0.35
	mbrgcDefaultLit      = true
	mbrgcDefaultSeed     = int64(1)

	mbrgcMinSpan   = 6.0
	mbrgcMaxSpan   = 48.0
	mbrgcMinWidth  = 2.0
	mbrgcMaxWidth  = 12.0
	mbrgcMinHeight = 4.0
	mbrgcMaxHeight = 28.0
)

type mbrgcOptions struct {
	Style    string
	Material string
	Span     float64
	Width    float64
	Height   float64
	Trolley  float64
	Drop     float64
	Lit      bool
	Seed     int64
}

type mbrgcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Span        float64    `json:"span"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Trolley     float64    `json:"trolley"`
	Drop        float64    `json:"drop"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbrgcResult struct {
	clikit.Result
	mbrgcReport
}

func mbrgcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		span     float64
		width    float64
		height   float64
		trolley  float64
		drop     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbrgcDefaultStyle, "bridge crane `style`: factory, foundry, or hangar")
	fs.StringVar(&material, "material", mbrgcDefaultMaterial, "material `preset`: auto, yellow, foundry, scifi, weathered, or blue")
	fs.Float64Var(&span, "span", mbrgcDefaultSpan, "bridge girder `span` along X in meters (6.0..48.0)")
	fs.Float64Var(&width, "width", mbrgcDefaultWidth, "end-truck carriage `width` along Z in meters (2.0..12.0)")
	fs.Float64Var(&height, "height", mbrgcDefaultHeight, "overall bridge crane `height` along Y in meters (4.0..28.0)")
	fs.Float64Var(&trolley, "trolley", mbrgcDefaultTrolley, "trolley travel `position` along bridge span (0.0..1.0)")
	fs.Float64Var(&drop, "drop", mbrgcDefaultDrop, "hook or cargo clamp `drop` fraction (0.0 raised .. 1.0 lowered)")
	fs.BoolVar(&lit, "lit", mbrgcDefaultLit, "enable glowing overhead warning beacons and underslung worklights")
	fs.Int64Var(&seed, "seed", mbrgcDefaultSeed, "deterministic PRNG `seed` for structural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bridgecrane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bridgecrane needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbrgcValidStyle(style) {
			return clikit.Usagef("-style must be factory, foundry, or hangar, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mbrgcValidMaterial(material) {
			return clikit.Usagef("-material must be auto, yellow, foundry, scifi, weathered, or blue, got %q", material)
		}

		if !mbrgcFinite(span) || span < mbrgcMinSpan || span > mbrgcMaxSpan {
			return clikit.Usagef("-span must be in [%.1f, %.1f], got %v", mbrgcMinSpan, mbrgcMaxSpan, span)
		}
		if !mbrgcFinite(width) || width < mbrgcMinWidth || width > mbrgcMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mbrgcMinWidth, mbrgcMaxWidth, width)
		}
		if !mbrgcFinite(height) || height < mbrgcMinHeight || height > mbrgcMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mbrgcMinHeight, mbrgcMaxHeight, height)
		}
		if !mbrgcFinite(trolley) || trolley < 0 || trolley > 1 {
			return clikit.Usagef("-trolley must be in [0, 1], got %v", trolley)
		}
		if !mbrgcFinite(drop) || drop < 0 || drop > 1 {
			return clikit.Usagef("-drop must be in [0, 1], got %v", drop)
		}

		opts := mbrgcOptions{
			Style:    style,
			Material: material,
			Span:     span,
			Width:    width,
			Height:   height,
			Trolley:  trolley,
			Drop:     drop,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mbrgcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrgcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbridgecrane"},
			mbrgcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, trolley=%.2f, drop=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Span, rep.Width, rep.Height, rep.Trolley, rep.Drop, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbrgcValidStyle(style string) bool {
	switch style {
	case "factory", "foundry", "hangar":
		return true
	default:
		return false
	}
}

func mbrgcValidMaterial(mat string) bool {
	switch mat {
	case "auto", "yellow", "foundry", "scifi", "weathered", "blue":
		return true
	default:
		return false
	}
}

func mbrgcResolveMaterial(style, mat string) string {
	if mat != "" && mat != "auto" {
		return mat
	}
	switch style {
	case "foundry":
		return "foundry"
	case "hangar":
		return "scifi"
	default:
		return "yellow"
	}
}

func mbrgcFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrgcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbrgcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mbrgcRNG struct {
	state uint64
}

func mbrgcNewRNG(seed int64) *mbrgcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbrgcRNG{state: s}
}

func (r *mbrgcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrgcRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbrgcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *mbrgcRNG) intRange(lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + int(r.nextU64()%uint64(hi-lo+1))
}

// -----------------------------------------------------------------------------
// Materials & Mesh Builder
// -----------------------------------------------------------------------------

type mbrgcMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

func mbrgcMaterials(preset string) map[string]mbrgcMatSpec {
	base := map[string]mbrgcMatSpec{
		"girder_paint":  {color: [3]float32{0.86, 0.65, 0.08}, roughness: 0.40, metallic: 0.28},
		"girder_trim":   {color: [3]float32{0.68, 0.49, 0.06}, roughness: 0.46, metallic: 0.36},
		"runway_steel":  {color: [3]float32{0.22, 0.24, 0.27}, roughness: 0.52, metallic: 0.78},
		"gunmetal":      {color: [3]float32{0.15, 0.17, 0.20}, roughness: 0.46, metallic: 0.84},
		"brushed_steel": {color: [3]float32{0.62, 0.65, 0.69}, roughness: 0.30, metallic: 0.90},
		"wire_rope":     {color: [3]float32{0.34, 0.36, 0.39}, roughness: 0.44, metallic: 0.86},
		"catwalk_grate": {color: [3]float32{0.28, 0.30, 0.33}, roughness: 0.58, metallic: 0.76},
		"hazard_yellow": {color: [3]float32{0.92, 0.72, 0.06}, roughness: 0.38, metallic: 0.20},
		"hazard_black":  {color: [3]float32{0.08, 0.08, 0.09}, roughness: 0.56, metallic: 0.22},
		"rubber_bumper": {color: [3]float32{0.09, 0.09, 0.10}, roughness: 0.88, metallic: 0.02},
		"cab_glass":     {color: [3]float32{0.11, 0.22, 0.28}, roughness: 0.10, metallic: 0.20},
		"beacon_lit":    {color: [3]float32{1.00, 0.58, 0.06}, emissive: [3]float32{2.80, 1.40, 0.10}, roughness: 0.16, metallic: 0.05},
		"beacon_off":    {color: [3]float32{0.46, 0.26, 0.06}, roughness: 0.24, metallic: 0.06},
		"worklight_lit": {color: [3]float32{1.00, 0.96, 0.86}, emissive: [3]float32{2.50, 2.30, 1.85}, roughness: 0.14, metallic: 0.00},
		"worklight_off": {color: [3]float32{0.56, 0.59, 0.62}, roughness: 0.24, metallic: 0.14},
		"accent_lit":    {color: [3]float32{0.16, 0.86, 1.00}, emissive: [3]float32{0.30, 2.20, 2.80}, roughness: 0.14, metallic: 0.10},
		"accent_off":    {color: [3]float32{0.12, 0.30, 0.38}, roughness: 0.30, metallic: 0.25},
	}

	switch preset {
	case "foundry":
		base["girder_paint"] = mbrgcMatSpec{color: [3]float32{0.72, 0.28, 0.08}, roughness: 0.52, metallic: 0.42}
		base["girder_trim"] = mbrgcMatSpec{color: [3]float32{0.24, 0.18, 0.16}, roughness: 0.58, metallic: 0.62}
		base["runway_steel"] = mbrgcMatSpec{color: [3]float32{0.16, 0.16, 0.18}, roughness: 0.58, metallic: 0.80}
		base["cab_glass"] = mbrgcMatSpec{color: [3]float32{0.26, 0.18, 0.10}, roughness: 0.12, metallic: 0.28}
		base["beacon_lit"] = mbrgcMatSpec{color: [3]float32{0.98, 0.18, 0.06}, emissive: [3]float32{2.90, 0.42, 0.10}, roughness: 0.16, metallic: 0.05}
		base["beacon_off"] = mbrgcMatSpec{color: [3]float32{0.46, 0.10, 0.06}, roughness: 0.24, metallic: 0.06}
	case "scifi":
		base["girder_paint"] = mbrgcMatSpec{color: [3]float32{0.26, 0.31, 0.37}, roughness: 0.34, metallic: 0.72}
		base["girder_trim"] = mbrgcMatSpec{color: [3]float32{0.14, 0.17, 0.22}, roughness: 0.38, metallic: 0.80}
		base["runway_steel"] = mbrgcMatSpec{color: [3]float32{0.18, 0.21, 0.26}, roughness: 0.40, metallic: 0.82}
		base["catwalk_grate"] = mbrgcMatSpec{color: [3]float32{0.22, 0.26, 0.31}, roughness: 0.44, metallic: 0.80}
		base["beacon_lit"] = mbrgcMatSpec{color: [3]float32{0.18, 0.86, 1.00}, emissive: [3]float32{0.35, 2.30, 2.90}, roughness: 0.14, metallic: 0.06}
		base["beacon_off"] = mbrgcMatSpec{color: [3]float32{0.12, 0.34, 0.42}, roughness: 0.24, metallic: 0.10}
		base["worklight_lit"] = mbrgcMatSpec{color: [3]float32{0.88, 0.96, 1.00}, emissive: [3]float32{2.10, 2.45, 2.80}, roughness: 0.12, metallic: 0.00}
	case "weathered":
		base["girder_paint"] = mbrgcMatSpec{color: [3]float32{0.62, 0.47, 0.18}, roughness: 0.68, metallic: 0.26}
		base["girder_trim"] = mbrgcMatSpec{color: [3]float32{0.38, 0.22, 0.13}, roughness: 0.78, metallic: 0.40}
		base["runway_steel"] = mbrgcMatSpec{color: [3]float32{0.26, 0.22, 0.19}, roughness: 0.72, metallic: 0.64}
		base["catwalk_grate"] = mbrgcMatSpec{color: [3]float32{0.30, 0.25, 0.21}, roughness: 0.74, metallic: 0.60}
	case "blue":
		base["girder_paint"] = mbrgcMatSpec{color: [3]float32{0.12, 0.31, 0.58}, roughness: 0.42, metallic: 0.34}
		base["girder_trim"] = mbrgcMatSpec{color: [3]float32{0.09, 0.22, 0.42}, roughness: 0.48, metallic: 0.44}
	}

	return base
}

type mbrgcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbrgcBuilder struct {
	specs    map[string]mbrgcMatSpec
	subs     map[string]*mbrgcSubmesh
	matOrder []string
}

func mbrgcNewBuilder(preset string) *mbrgcBuilder {
	return &mbrgcBuilder{
		specs: mbrgcMaterials(preset),
		subs:  make(map[string]*mbrgcSubmesh),
	}
}

func (b *mbrgcBuilder) sub(mat string) *mbrgcSubmesh {
	if s, ok := b.subs[mat]; ok {
		return s
	}
	s := &mbrgcSubmesh{}
	b.subs[mat] = s
	b.matOrder = append(b.matOrder, mat)
	return s
}

func (b *mbrgcBuilder) addVert(s *mbrgcSubmesh, x, y, z, nx, ny, nz, u, v float64) uint32 {
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		nx, ny, nz = 0, 1, 0
	} else {
		nx /= l
		ny /= l
		nz /= l
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mbrgcBuilder) addQuad(mat string, p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-10 {
		return
	}
	nx /= nLen
	ny /= nLen
	nz /= nLen

	uLen := math.Sqrt(e1[0]*e1[0]+e1[1]*e1[1]+e1[2]*e1[2]) * uvScale
	vLen := math.Sqrt(e2[0]*e2[0]+e2[1]*e2[1]+e2[2]*e2[2]) * uvScale

	s := b.sub(mat)
	i0 := b.addVert(s, p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := b.addVert(s, p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
	i2 := b.addVert(s, p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
	i3 := b.addVert(s, p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mbrgcBuilder) addBox(mat string, x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	// +Z front
	b.addQuad(mat, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 1.0)
	// -Z back
	b.addQuad(mat, [3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 1.0)
	// +X right
	b.addQuad(mat, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1.0)
	// -X left
	b.addQuad(mat, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 1.0)
	// +Y top
	b.addQuad(mat, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 1.0)
	// -Y bottom
	b.addQuad(mat, [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 1.0)
}

func (b *mbrgcBuilder) addBoxCenter(mat string, cx, cy, cz, sx, sy, sz float64) {
	b.addBox(mat, cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

func (b *mbrgcBuilder) addHazardBoxX(x0, y0, z0, x1, y1, z1 float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	for i := 0; i < stripes; i++ {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		sx0 := mbrgcLerp(x0, x1, t0)
		sx1 := mbrgcLerp(x0, x1, t1)
		mat := "hazard_yellow"
		if i%2 == 1 {
			mat = "hazard_black"
		}
		b.addBox(mat, sx0, y0, z0, sx1, y1, z1)
	}
}

func (b *mbrgcBuilder) addHazardBoxY(x0, y0, z0, x1, y1, z1 float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	for i := 0; i < stripes; i++ {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		sy0 := mbrgcLerp(y0, y1, t0)
		sy1 := mbrgcLerp(y0, y1, t1)
		mat := "hazard_yellow"
		if i%2 == 1 {
			mat = "hazard_black"
		}
		b.addBox(mat, x0, sy0, z0, x1, sy1, z1)
	}
}

func mbrgcBasis(dir [3]float64) (u, v [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	ux := up[1]*dir[2] - up[2]*dir[1]
	uy := up[2]*dir[0] - up[0]*dir[2]
	uz := up[0]*dir[1] - up[1]*dir[0]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	if ul < 1e-12 {
		return [3]float64{1, 0, 0}, [3]float64{0, 0, 1}
	}
	u = [3]float64{ux / ul, uy / ul, uz / ul}
	v = [3]float64{
		dir[1]*u[2] - dir[2]*u[1],
		dir[2]*u[0] - dir[0]*u[2],
		dir[0]*u[1] - dir[1]*u[0],
	}
	return u, v
}

func (b *mbrgcBuilder) addOrientedBox(mat string, p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 || w < 1e-6 || h < 1e-6 {
		return
	}
	dir := [3]float64{dx / l, dy / l, dz / l}
	u, v := mbrgcBasis(dir)
	hw, hh := w*0.5, h*0.5

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + u[0]*su + v[0]*sv,
			base[1] + u[1]*su + v[1]*sv,
			base[2] + u[2]*su + v[2]*sv,
		}
	}

	a0 := pt(p0, -hw, -hh)
	a1 := pt(p0, hw, -hh)
	a2 := pt(p0, hw, hh)
	a3 := pt(p0, -hw, hh)

	b0 := pt(p1, -hw, -hh)
	b1 := pt(p1, hw, -hh)
	b2 := pt(p1, hw, hh)
	b3 := pt(p1, -hw, hh)

	b.addQuad(mat, a0, a1, b1, b0, 1.0)
	b.addQuad(mat, a1, a2, b2, b1, 1.0)
	b.addQuad(mat, a2, a3, b3, b2, 1.0)
	b.addQuad(mat, a3, a0, b0, b3, 1.0)
	b.addQuad(mat, a3, a2, a1, a0, 1.0)
	b.addQuad(mat, b0, b1, b2, b3, 1.0)
}

func (b *mbrgcBuilder) addCylinder(mat string, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	dir := [3]float64{dx / l, dy / l, dz / l}
	u, v := mbrgcBasis(dir)
	slope := (r0 - r1) / l

	s := b.sub(mat)
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		nx := rx + dir[0]*slope
		ny := ry + dir[1]*slope
		nz := rz + dir[2]*slope
		uCoord := float64(i) / float64(segs)
		ring0[i] = b.addVert(s, p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, uCoord, 0)
		ring1[i] = b.addVert(s, p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, uCoord, l)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1], ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		cIdx := b.addVert(s, p0[0], p0[1], p0[2], -dir[0], -dir[1], -dir[2], 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capVerts[i] = b.addVert(s, p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -dir[0], -dir[1], -dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capVerts[next], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := b.addVert(s, p1[0], p1[1], p1[2], dir[0], dir[1], dir[2], 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capVerts[i] = b.addVert(s, p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, dir[0], dir[1], dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capVerts[i], capVerts[next])
		}
	}
}

func (b *mbrgcBuilder) addDome(mat string, cx, cy, cz, radius float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 8 {
		segs = 8
	}
	s := b.sub(mat)
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		phi := (math.Pi * 0.5) * float64(r) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := cp * ct
			ny := sp
			nz := cp * st
			grid[r][i] = b.addVert(s, cx+nx*radius, cy+ny*radius, cz+nz*radius, nx, ny, nz, float64(i)/float64(segs), float64(r)/float64(rings))
		}
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices,
				grid[r][i], grid[r+1][i], grid[r+1][i+1],
				grid[r][i], grid[r+1][i+1], grid[r][i+1],
			)
		}
	}
}

func (b *mbrgcBuilder) addFlangedWheel(cx, cy, cz float64, axisX bool, treadR, treadW, flangeR, flangeW float64) {
	halfT := treadW * 0.5
	if axisX {
		// Wheel axle along X (rolls along Z on runway rails).
		b.addCylinder("brushed_steel", [3]float64{cx - halfT, cy, cz}, [3]float64{cx + halfT, cy, cz}, treadR, treadR, 16, true, true)
		b.addCylinder("gunmetal", [3]float64{cx - halfT - flangeW, cy, cz}, [3]float64{cx - halfT, cy, cz}, flangeR, flangeR, 16, true, true)
		b.addCylinder("gunmetal", [3]float64{cx + halfT, cy, cz}, [3]float64{cx + halfT + flangeW, cy, cz}, flangeR, flangeR, 16, true, true)
		b.addCylinder("gunmetal", [3]float64{cx - halfT - flangeW*2.2, cy, cz}, [3]float64{cx + halfT + flangeW*2.2, cy, cz}, treadR*0.36, treadR*0.36, 12, true, true)
	} else {
		// Wheel axle along Z (rolls along X on bridge girder rails).
		b.addCylinder("brushed_steel", [3]float64{cx, cy, cz - halfT}, [3]float64{cx, cy, cz + halfT}, treadR, treadR, 16, true, true)
		b.addCylinder("gunmetal", [3]float64{cx, cy, cz - halfT - flangeW}, [3]float64{cx, cy, cz - halfT}, flangeR, flangeR, 16, true, true)
		b.addCylinder("gunmetal", [3]float64{cx, cy, cz + halfT}, [3]float64{cx, cy, cz + halfT + flangeW}, flangeR, flangeR, 16, true, true)
		b.addCylinder("gunmetal", [3]float64{cx, cy, cz - halfT - flangeW*2.2}, [3]float64{cx, cy, cz + halfT + flangeW*2.2}, treadR*0.36, treadR*0.36, 12, true, true)
	}
}

func (b *mbrgcBuilder) addHColumnY(mat string, cx, y0, y1, cz, depthX, widthZ, flangeT, webT float64) {
	b.addBoxCenter(mat, cx-depthX*0.5+flangeT*0.5, (y0+y1)*0.5, cz, flangeT, y1-y0, widthZ)
	b.addBoxCenter(mat, cx+depthX*0.5-flangeT*0.5, (y0+y1)*0.5, cz, flangeT, y1-y0, widthZ)
	b.addBoxCenter(mat, cx, (y0+y1)*0.5, cz, depthX-flangeT*2.0, y1-y0, webT)
}

func (b *mbrgcBuilder) addIBeamZ(mat string, cx, yBottom, yTop, z0, z1, flangeW, flangeT, webT float64) {
	b.addBox(mat, cx-flangeW*0.5, yBottom, z0, cx+flangeW*0.5, yBottom+flangeT, z1)
	b.addBox(mat, cx-flangeW*0.5, yTop-flangeT, z0, cx+flangeW*0.5, yTop, z1)
	b.addBox(mat, cx-webT*0.5, yBottom+flangeT, z0, cx+webT*0.5, yTop-flangeT, z1)
}

func (b *mbrgcBuilder) addBeacon(cx, cy, cz, scale float64, lit bool) {
	baseR := 0.08 * scale
	baseH := 0.07 * scale
	domeR := 0.068 * scale
	b.addCylinder("gunmetal", [3]float64{cx, cy, cz}, [3]float64{cx, cy + baseH, cz}, baseR, baseR*0.92, 12, true, true)
	mat := "beacon_off"
	if lit {
		mat = "beacon_lit"
	}
	b.addCylinder(mat, [3]float64{cx, cy + baseH, cz}, [3]float64{cx, cy + baseH + domeR*0.9, cz}, domeR, domeR, 12, false, false)
	b.addDome(mat, cx, cy+baseH+domeR*0.9, cz, domeR, 5, 12)
	// Protective guard collar
	b.addCylinder("gunmetal", [3]float64{cx, cy + baseH + domeR*0.15, cz}, [3]float64{cx, cy + baseH + domeR*0.30, cz}, domeR*1.12, domeR*1.12, 12, false, false)
}

func (b *mbrgcBuilder) addWorklight(cx, cy, cz, scale float64, lit bool) {
	// Housing bracket and downward LED fixture
	w := 0.42 * scale
	d := 0.24 * scale
	h := 0.11 * scale
	b.addBoxCenter("gunmetal", cx, cy-h*0.35, cz, w, h*0.7, d)
	b.addBoxCenter("girder_trim", cx, cy-h*0.05, cz, w*0.55, h*0.35, d*0.55)
	mat := "worklight_off"
	if lit {
		mat = "worklight_lit"
	}
	b.addBoxCenter(mat, cx, cy-h*0.78, cz, w*0.86, h*0.24, d*0.76)
}

// -----------------------------------------------------------------------------
// Bridge Crane Assembly
// -----------------------------------------------------------------------------

type mbrgcLayout struct {
	span          float64
	width         float64
	height        float64
	halfSpan      float64
	runwayLen     float64
	railTopY      float64
	wheelR        float64
	endTruckBotY  float64
	endTruckTopY  float64
	girderSpacing float64
	girderW       float64
	girderH       float64
	girderBotY    float64
	girderTopY    float64
	trolleyRailY  float64
	trolleyX      float64
	trolleyW      float64
	trolleyL      float64
	drumCenterY   float64
	hookBlockY    float64
	unitScale     float64
}

func mbrgcComputeLayout(opts mbrgcOptions) mbrgcLayout {
	span := opts.Span
	width := opts.Width
	height := opts.Height

	unitScale := mbrgcClamp(math.Pow((span/16.0)*(height/9.5), 0.35), 0.72, 1.55)
	if opts.Style == "foundry" {
		unitScale *= 1.10
	}

	girderH := mbrgcClamp(span*0.068, 0.55, 2.2)
	if opts.Style == "foundry" {
		girderH *= 1.20
	}
	girderW := mbrgcClamp(girderH*0.56, 0.32, 1.20)
	girderSpacing := mbrgcClamp(width*0.56, girderW*2.2, width-0.9*unitScale)

	wheelR := mbrgcClamp(0.24*unitScale, 0.16, 0.42)
	endTruckH := mbrgcClamp(0.46*unitScale, 0.30, 0.85)
	trolleyH := mbrgcClamp(1.05*unitScale, 0.70, 1.85)

	// Place bridge girders so the top of the trolley/beacons reaches opts.Height.
	trolleyRailH := 0.09 * unitScale
	girderTopY := height - trolleyH - trolleyRailH
	minGirderTopY := 2.6
	if girderTopY < minGirderTopY {
		girderTopY = minGirderTopY
	}
	girderBotY := girderTopY - girderH
	endTruckTopY := girderBotY + girderH*0.24
	endTruckBotY := endTruckTopY - endTruckH
	railTopY := endTruckBotY - wheelR*0.55
	if railTopY < 1.8 {
		railTopY = 1.8
		endTruckBotY = railTopY + wheelR*0.55
		endTruckTopY = endTruckBotY + endTruckH
		girderBotY = endTruckTopY - girderH*0.24
		girderTopY = girderBotY + girderH
	}

	trolleyRailY := girderTopY + trolleyRailH
	trolleyL := mbrgcClamp(girderSpacing*0.85, 1.5, 4.2)
	trolleyW := girderSpacing + girderW*0.70
	margin := trolleyL*0.5 + 0.95*unitScale
	if margin > span*0.40 {
		margin = span * 0.40
	}
	trolleyX := mbrgcLerp(-span*0.5+margin, span*0.5-margin, opts.Trolley)

	drumCenterY := trolleyRailY + 0.48*unitScale
	hookClearanceTop := girderBotY - 0.85*unitScale
	hookClearanceBot := 1.15 * unitScale
	if opts.Style == "foundry" {
		hookClearanceBot = 1.55 * unitScale
	} else if opts.Style == "hangar" {
		hookClearanceBot = 1.35 * unitScale
	}
	if hookClearanceTop < hookClearanceBot+0.5 {
		hookClearanceTop = hookClearanceBot + 0.5
	}
	hookBlockY := mbrgcLerp(hookClearanceTop, hookClearanceBot, opts.Drop)

	return mbrgcLayout{
		span:          span,
		width:         width,
		height:        height,
		halfSpan:      span * 0.5,
		runwayLen:     width * 1.48,
		railTopY:      railTopY,
		wheelR:        wheelR,
		endTruckBotY:  endTruckBotY,
		endTruckTopY:  endTruckTopY,
		girderSpacing: girderSpacing,
		girderW:       girderW,
		girderH:       girderH,
		girderBotY:    girderBotY,
		girderTopY:    girderTopY,
		trolleyRailY:  trolleyRailY,
		trolleyX:      trolleyX,
		trolleyW:      trolleyW,
		trolleyL:      trolleyL,
		drumCenterY:   drumCenterY,
		hookBlockY:    hookBlockY,
		unitScale:     unitScale,
	}
}

func mbrgcBuildRunwaySupports(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions) {
	colDepthX := 0.36 * l.unitScale
	colWidthZ := 0.34 * l.unitScale
	flangeT := 0.045 * l.unitScale
	webT := 0.032 * l.unitScale
	beamH := 0.58 * l.unitScale
	railH := 0.10 * l.unitScale
	railW := 0.11 * l.unitScale

	beamTopY := l.railTopY - railH
	beamBotY := beamTopY - beamH
	halfRunZ := l.runwayLen * 0.5
	colZOff := halfRunZ * 0.78

	for _, side := range []float64{-1, 1} {
		railX := side * l.halfSpan
		colX := railX + side*(colDepthX*0.85)

		// Runway I-beam girder along Z
		b.addIBeamZ("runway_steel", railX, beamBotY, beamTopY, -halfRunZ, halfRunZ, 0.38*l.unitScale, 0.05*l.unitScale, 0.036*l.unitScale)
		// Top steel crane rail bar
		b.addBox("brushed_steel", railX-railW*0.5, beamTopY, -halfRunZ, railX+railW*0.5, l.railTopY, halfRunZ)

		// Rail end stops with hazard stripes
		stopH := 0.34 * l.unitScale
		for _, zEnd := range []float64{-halfRunZ + 0.14*l.unitScale, halfRunZ - 0.14*l.unitScale} {
			b.addHazardBoxY(railX-0.16*l.unitScale, beamTopY, zEnd-0.12*l.unitScale, railX+0.16*l.unitScale, l.railTopY+stopH, zEnd+0.12*l.unitScale, 4)
			b.addBoxCenter("rubber_bumper", railX, l.railTopY+stopH*0.55, zEnd-math.Copysign(0.14*l.unitScale, zEnd), 0.18*l.unitScale, 0.16*l.unitScale, 0.08*l.unitScale)
		}

		// Two support columns per side
		for _, zSign := range []float64{-1, 1} {
			cz := zSign * colZOff
			colTopY := beamTopY + 0.20*l.unitScale

			if opts.Style == "hangar" {
				// Sci-fi armored bulkhead pylon
				b.addBoxCenter("runway_steel", colX, colTopY*0.5, cz, colDepthX*1.15, colTopY, colWidthZ*1.25)
				b.addBoxCenter("girder_trim", colX-side*colDepthX*0.55, colTopY*0.5, cz, colDepthX*0.24, colTopY*0.92, colWidthZ*0.75)
				// Illuminated guide strip on pylon inner face
				stripMat := "accent_off"
				if opts.Lit {
					stripMat = "accent_lit"
				}
				b.addBoxCenter(stripMat, colX-side*colDepthX*0.68, colTopY*0.52, cz, 0.04*l.unitScale, colTopY*0.66, 0.08*l.unitScale)
			} else {
				b.addHColumnY("runway_steel", colX, 0.08*l.unitScale, colTopY, cz, colDepthX, colWidthZ, flangeT, webT)
			}

			// Base plate grounded at y = 0
			baseW := colDepthX * 1.9
			baseD := colWidthZ * 1.9
			b.addBox("gunmetal", colX-baseW*0.5, 0, cz-baseD*0.5, colX+baseW*0.5, 0.08*l.unitScale, cz+baseD*0.5)

			// Base hazard plinth on factory/foundry
			if opts.Style != "hangar" {
				b.addHazardBoxY(colX-colDepthX*0.62, 0.08*l.unitScale, cz-colWidthZ*0.62, colX+colDepthX*0.62, 0.62*l.unitScale, cz+colWidthZ*0.62, 4)
			}

			// Corbel bracket supporting runway I-beam from column
			b.addBox("runway_steel",
				math.Min(railX-0.22*l.unitScale, colX), beamBotY-0.18*l.unitScale, cz-colWidthZ*0.48,
				math.Max(railX+0.22*l.unitScale, colX), beamBotY, cz+colWidthZ*0.48)
			// Diagonal knee brace from column to runway beam
			b.addOrientedBox("girder_trim",
				[3]float64{colX, beamBotY - 1.15*l.unitScale, cz},
				[3]float64{railX, beamBotY - 0.04*l.unitScale, cz},
				0.12*l.unitScale, 0.14*l.unitScale)
		}

		// Cross-bracing between front and rear runway columns in foundry style
		if opts.Style == "foundry" {
			b.addOrientedBox("runway_steel",
				[3]float64{colX, 0.85 * l.unitScale, -colZOff},
				[3]float64{colX, beamBotY - 0.55*l.unitScale, colZOff},
				0.10*l.unitScale, 0.10*l.unitScale)
			b.addOrientedBox("runway_steel",
				[3]float64{colX, 0.85 * l.unitScale, colZOff},
				[3]float64{colX, beamBotY - 0.55*l.unitScale, -colZOff},
				0.10*l.unitScale, 0.10*l.unitScale)
		}
	}
}

func mbrgcBuildEndTrucks(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions) {
	halfW := l.width * 0.5
	truckW := 0.44 * l.unitScale
	wheelZOff := halfW - 0.48*l.unitScale
	wheelCY := l.railTopY + l.wheelR

	for _, side := range []float64{-1, 1} {
		tx := side * l.halfSpan

		// Main box-section end-truck beam
		b.addBox("girder_paint", tx-truckW*0.5, l.endTruckBotY, -halfW, tx+truckW*0.5, l.endTruckTopY, halfW)
		// Top & bottom reinforcement plates
		b.addBox("girder_trim", tx-truckW*0.56, l.endTruckTopY-0.05*l.unitScale, -halfW, tx+truckW*0.56, l.endTruckTopY+0.03*l.unitScale, halfW)
		b.addBox("girder_trim", tx-truckW*0.56, l.endTruckBotY-0.02*l.unitScale, -halfW, tx+truckW*0.56, l.endTruckBotY+0.05*l.unitScale, halfW)

		// Front and rear flanged crane wheels + axle housings + rubber bumpers
		for _, zSign := range []float64{-1, 1} {
			wz := zSign * wheelZOff
			b.addFlangedWheel(tx, wheelCY, wz, true, l.wheelR, 0.16*l.unitScale, l.wheelR*1.18, 0.035*l.unitScale)
			// Wheel bogie cheek plates
			b.addBoxCenter("gunmetal", tx-truckW*0.54, wheelCY+l.wheelR*0.25, wz, 0.06*l.unitScale, l.wheelR*1.3, l.wheelR*2.2)
			b.addBoxCenter("gunmetal", tx+truckW*0.54, wheelCY+l.wheelR*0.25, wz, 0.06*l.unitScale, l.wheelR*1.3, l.wheelR*2.2)

			// End-truck rail sweep & cylindrical rubber buffer
			bufZ := zSign * (halfW + 0.10*l.unitScale)
			b.addCylinder("rubber_bumper",
				[3]float64{tx, (l.endTruckBotY + l.endTruckTopY) * 0.5, zSign * halfW},
				[3]float64{tx, (l.endTruckBotY + l.endTruckTopY) * 0.5, bufZ},
				0.10*l.unitScale, 0.08*l.unitScale, 10, true, true)
			b.addHazardBoxX(tx-truckW*0.52, l.endTruckBotY, zSign*(halfW-0.04*l.unitScale),
				tx+truckW*0.52, l.endTruckTopY, zSign*(halfW+0.03*l.unitScale), 4)

			// Overhead warning beacon at each end-truck corner
			b.addBeacon(tx, l.endTruckTopY+0.03*l.unitScale, zSign*(halfW-0.22*l.unitScale), l.unitScale, opts.Lit)
		}

		// Bridge-travel geared electric drive motor on outer face of end truck
		motorX := tx + side*(truckW*0.5+0.26*l.unitScale)
		motorY := (l.endTruckBotY + l.endTruckTopY) * 0.5
		b.addCylinder("gunmetal",
			[3]float64{tx + side*truckW*0.5, motorY, wheelZOff},
			[3]float64{motorX + side*0.22*l.unitScale, motorY, wheelZOff},
			0.14*l.unitScale, 0.14*l.unitScale, 12, true, true)
		b.addBoxCenter("girder_trim", tx+side*(truckW*0.5+0.08*l.unitScale), motorY, wheelZOff, 0.16*l.unitScale, 0.24*l.unitScale, 0.24*l.unitScale)
	}
}

func mbrgcBuildBridgeGirders(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions, rng *mbrgcRNG) {
	halfG := l.girderSpacing * 0.5
	x0 := -l.halfSpan - 0.16*l.unitScale
	x1 := l.halfSpan + 0.16*l.unitScale
	railW := 0.09 * l.unitScale
	flangeOver := 0.06 * l.unitScale
	flangeT := mbrgcClamp(l.girderH*0.09, 0.05, 0.16)

	ribCount := int(math.Round(l.span / (1.85 * l.unitScale)))
	if ribCount < 5 {
		ribCount = 5
	}
	if opts.Style == "foundry" {
		ribCount += 3
	}
	ribCount += rng.intRange(0, 2)

	for _, gSign := range []float64{-1, 1} {
		gz := gSign * halfG

		// Main box-section girder web core
		b.addBox("girder_paint", x0, l.girderBotY+flangeT, gz-l.girderW*0.5, x1, l.girderTopY-flangeT, gz+l.girderW*0.5)
		// Top and bottom wide flange plates
		b.addBox("girder_trim", x0, l.girderTopY-flangeT, gz-l.girderW*0.5-flangeOver, x1, l.girderTopY, gz+l.girderW*0.5+flangeOver)
		b.addBox("girder_trim", x0, l.girderBotY, gz-l.girderW*0.5-flangeOver, x1, l.girderBotY+flangeT, gz+l.girderW*0.5+flangeOver)

		// Top trolley running rail
		b.addBox("brushed_steel", -l.halfSpan, l.girderTopY, gz-railW*0.5, l.halfSpan, l.trolleyRailY, gz+railW*0.5)

		// Vertical web stiffener ribs along the span
		ribThick := 0.055 * l.unitScale
		ribDepth := l.girderW + flangeOver*1.65
		for i := 1; i < ribCount; i++ {
			rx := mbrgcLerp(-l.halfSpan+0.6*l.unitScale, l.halfSpan-0.6*l.unitScale, float64(i)/float64(ribCount))
			b.addBoxCenter("girder_trim", rx, (l.girderBotY+l.girderTopY)*0.5, gz, ribThick, l.girderH-flangeT*1.6, ribDepth)
		}

		// Mid-span bolted splice plate
		b.addBoxCenter("gunmetal", 0, (l.girderBotY+l.girderTopY)*0.5, gz+gSign*(l.girderW*0.5+0.025*l.unitScale),
			0.70*l.unitScale, l.girderH*0.76, 0.05*l.unitScale)

		// End saddle gussets tying girder to end trucks
		for _, side := range []float64{-1, 1} {
			gx := side * (l.halfSpan - 0.55*l.unitScale)
			b.addOrientedBox("girder_trim",
				[3]float64{side * l.halfSpan, l.endTruckBotY + 0.08*l.unitScale, gz},
				[3]float64{gx, l.girderBotY + 0.04*l.unitScale, gz},
				l.girderW*0.72, 0.14*l.unitScale)
		}

		// Style-specific girder details
		switch opts.Style {
		case "factory":
			// Capacity placard at center outer face
			if gSign < 0 {
				b.addBoxCenter("hazard_black", 0, (l.girderBotY+l.girderTopY)*0.5, gz-l.girderW*0.5-0.03*l.unitScale,
					1.65*l.unitScale, l.girderH*0.42, 0.04*l.unitScale)
				b.addBoxCenter("hazard_yellow", 0, (l.girderBotY+l.girderTopY)*0.5, gz-l.girderW*0.5-0.055*l.unitScale,
					1.45*l.unitScale, l.girderH*0.26, 0.02*l.unitScale)
			}
		case "foundry":
			// Underside thermal heat-baffle shield plate
			b.addBox("gunmetal", -l.halfSpan+0.8*l.unitScale, l.girderBotY-0.14*l.unitScale, gz-l.girderW*0.62,
				l.halfSpan-0.8*l.unitScale, l.girderBotY-0.06*l.unitScale, gz+l.girderW*0.62)
		case "hangar":
			// Recessed glowing status light channel along outer girder face
			stripMat := "accent_off"
			if opts.Lit {
				stripMat = "accent_lit"
			}
			b.addBoxCenter(stripMat, 0, (l.girderBotY+l.girderTopY)*0.5, gz+gSign*(l.girderW*0.5+0.025*l.unitScale),
				l.span*0.82, l.girderH*0.14, 0.04*l.unitScale)
		}

		// Underslung LED high-bay worklights mounted along girder underside
		lightCount := 3
		if l.span >= 22.0 {
			lightCount = 4
		}
		for i := 0; i < lightCount; i++ {
			t := (float64(i) + 0.5) / float64(lightCount)
			lx := mbrgcLerp(-l.halfSpan+1.4*l.unitScale, l.halfSpan-1.4*l.unitScale, t)
			b.addWorklight(lx, l.girderBotY, gz, l.unitScale, opts.Lit)
		}
	}

	// Power festoon C-track and dynamic catenary cable loops along the -Z outer girder face
	mbrgcBuildFestoon(b, l, rng)
}

func mbrgcBuildFestoon(b *mbrgcBuilder, l mbrgcLayout, rng *mbrgcRNG) {
	trackZ := -l.girderSpacing*0.5 - l.girderW*0.5 - 0.16*l.unitScale
	trackY := l.girderTopY - 0.22*l.unitScale
	xStart := -l.halfSpan + 0.45*l.unitScale
	xEnd := l.trolleyX

	// Full-span festoon C-rail
	b.addBox("gunmetal", -l.halfSpan+0.2*l.unitScale, trackY, trackZ-0.03*l.unitScale,
		l.halfSpan-0.2*l.unitScale, trackY+0.06*l.unitScale, trackZ+0.03*l.unitScale)

	// Support brackets along girder
	for i := 0; i <= 5; i++ {
		bx := mbrgcLerp(-l.halfSpan+0.5*l.unitScale, l.halfSpan-0.5*l.unitScale, float64(i)/5.0)
		b.addBox("gunmetal", bx-0.03*l.unitScale, trackY+0.02*l.unitScale, trackZ, bx+0.03*l.unitScale, trackY+0.06*l.unitScale, trackZ+0.18*l.unitScale)
	}

	// Festoon carrier trolleys and sagging power cable loops between xStart and trolleyX
	loops := 4 + rng.intRange(0, 2)
	spanDist := xEnd - xStart
	if spanDist < 0.8*l.unitScale {
		spanDist = 0.8 * l.unitScale
	}
	sagBase := mbrgcClamp(0.55*l.unitScale*(1.0-0.35*(spanDist/l.span)), 0.18*l.unitScale, 0.72*l.unitScale)
	for i := 0; i < loops; i++ {
		cx0 := mbrgcLerp(xStart, xEnd, float64(i)/float64(loops))
		cx1 := mbrgcLerp(xStart, xEnd, float64(i+1)/float64(loops))
		// Carrier trolley block
		b.addBoxCenter("hazard_yellow", cx0, trackY-0.04*l.unitScale, trackZ, 0.10*l.unitScale, 0.10*l.unitScale, 0.08*l.unitScale)
		// 4-segment parabolic cable sag loop
		segs := 4
		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			px0 := mbrgcLerp(cx0, cx1, u0)
			px1 := mbrgcLerp(cx0, cx1, u1)
			py0 := trackY - 0.06*l.unitScale - sagBase*4.0*u0*(1.0-u0)
			py1 := trackY - 0.06*l.unitScale - sagBase*4.0*u1*(1.0-u1)
			b.addCylinder("rubber_bumper", [3]float64{px0, py0, trackZ}, [3]float64{px1, py1, trackZ}, 0.022*l.unitScale, 0.022*l.unitScale, 6, false, false)
		}
	}
}

func mbrgcBuildCatwalk(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions) {
	// Maintenance catwalk cantilevered along the +Z outer face of the rear girder
	innerZ := l.girderSpacing*0.5 + l.girderW*0.5 + 0.06*l.unitScale
	walkW := 0.78 * l.unitScale
	outerZ := innerZ + walkW
	deckY := l.girderBotY + l.girderH*0.52
	deckT := 0.06 * l.unitScale
	railH := 1.05 * l.unitScale
	x0 := -l.halfSpan + 0.35*l.unitScale
	x1 := l.halfSpan - 0.35*l.unitScale

	// Grated walkway deck
	b.addBox("catwalk_grate", x0, deckY-deckT, innerZ, x1, deckY, outerZ)
	// Outer toe-kick safety board
	b.addBox("hazard_yellow", x0, deckY, outerZ-0.03*l.unitScale, x1, deckY+0.14*l.unitScale, outerZ)

	// Cantilever support brackets and handrail stanchions
	postCount := int(math.Round(l.span / (1.8 * l.unitScale)))
	if postCount < 5 {
		postCount = 5
	}
	postR := 0.024 * l.unitScale
	for i := 0; i <= postCount; i++ {
		px := mbrgcLerp(x0, x1, float64(i)/float64(postCount))
		// Support bracket beneath deck
		b.addBox("girder_trim", px-0.04*l.unitScale, deckY-deckT-0.08*l.unitScale, innerZ-0.06*l.unitScale,
			px+0.04*l.unitScale, deckY-deckT, outerZ)
		b.addOrientedBox("girder_trim",
			[3]float64{px, l.girderBotY + 0.06*l.unitScale, innerZ - 0.04*l.unitScale},
			[3]float64{px, deckY - deckT - 0.04*l.unitScale, outerZ - 0.08*l.unitScale},
			0.05*l.unitScale, 0.05*l.unitScale)
		// Vertical railing stanchion
		b.addCylinder("hazard_yellow",
			[3]float64{px, deckY, outerZ - 0.02*l.unitScale},
			[3]float64{px, deckY + railH, outerZ - 0.02*l.unitScale},
			postR, postR, 8, false, true)
	}

	// Top and middle horizontal safety handrails
	b.addCylinder("hazard_yellow", [3]float64{x0, deckY + railH, outerZ - 0.02*l.unitScale}, [3]float64{x1, deckY + railH, outerZ - 0.02*l.unitScale}, postR, postR, 8, true, true)
	b.addCylinder("hazard_yellow", [3]float64{x0, deckY + railH*0.52, outerZ - 0.02*l.unitScale}, [3]float64{x1, deckY + railH*0.52, outerZ - 0.02*l.unitScale}, postR*0.85, postR*0.85, 8, true, true)

	// End guard rails closing both ends of the catwalk
	for _, ex := range []float64{x0, x1} {
		b.addCylinder("hazard_yellow", [3]float64{ex, deckY + railH, innerZ}, [3]float64{ex, deckY + railH, outerZ - 0.02*l.unitScale}, postR, postR, 8, true, true)
		b.addCylinder("hazard_yellow", [3]float64{ex, deckY + railH*0.52, innerZ}, [3]float64{ex, deckY + railH*0.52, outerZ - 0.02*l.unitScale}, postR*0.85, postR*0.85, 8, true, true)
	}

	// Electrical control switchgear cabinet mounted on the catwalk
	cabX := -l.halfSpan + 2.0*l.unitScale
	if cabX > -0.8*l.unitScale {
		cabX = -0.8 * l.unitScale
	}
	b.addBox("gunmetal", cabX-0.55*l.unitScale, deckY, innerZ+0.04*l.unitScale,
		cabX+0.55*l.unitScale, deckY+1.15*l.unitScale, innerZ+0.42*l.unitScale)
	b.addBox("girder_trim", cabX-0.48*l.unitScale, deckY+0.08*l.unitScale, innerZ+0.41*l.unitScale,
		cabX+0.48*l.unitScale, deckY+1.06*l.unitScale, innerZ+0.45*l.unitScale)

	if opts.Style == "foundry" {
		// Second heavy resistor-bank cabinet for foundry duty
		b.addBox("gunmetal", cabX+1.35*l.unitScale, deckY, innerZ+0.04*l.unitScale,
			cabX+2.45*l.unitScale, deckY+1.05*l.unitScale, innerZ+0.44*l.unitScale)
	}
}

func mbrgcBuildTrolleyAndHoist(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions) {
	tx := l.trolleyX
	halfL := l.trolleyL * 0.5
	halfG := l.girderSpacing * 0.5
	twR := 0.16 * l.unitScale
	wheelCY := l.trolleyRailY + twR
	frameBotY := l.trolleyRailY + twR*1.15
	frameTopY := frameBotY + 0.24*l.unitScale

	// Four double-flanged trolley wheels seated on top of the twin bridge girder rails
	wheelXOff := halfL - 0.30*l.unitScale
	for _, xSign := range []float64{-1, 1} {
		for _, gSign := range []float64{-1, 1} {
			b.addFlangedWheel(tx+xSign*wheelXOff, wheelCY, gSign*halfG, false, twR, 0.12*l.unitScale, twR*1.18, 0.028*l.unitScale)
		}
	}

	// Welded steel trolley side sills (along X over each girder) and cross-beams (along Z)
	for _, gSign := range []float64{-1, 1} {
		b.addBox("girder_paint", tx-halfL, frameBotY, gSign*halfG-0.18*l.unitScale, tx+halfL, frameTopY, gSign*halfG+0.18*l.unitScale)
		// Trolley end bumpers
		for _, xSign := range []float64{-1, 1} {
			b.addBoxCenter("rubber_bumper", tx+xSign*(halfL+0.06*l.unitScale), (frameBotY+frameTopY)*0.5, gSign*halfG, 0.12*l.unitScale, 0.14*l.unitScale, 0.14*l.unitScale)
		}
	}
	for _, xSign := range []float64{-1, 1} {
		b.addBox("girder_trim", tx+xSign*(halfL-0.22*l.unitScale), frameBotY, -halfG, tx+xSign*(halfL-0.02*l.unitScale), frameTopY, halfG)
	}
	// Central trolley deck plate with rope-slot cutout framing
	b.addBox("gunmetal", tx-halfL*0.78, frameBotY+0.04*l.unitScale, -halfG*0.86, tx+halfL*0.78, frameTopY, -0.26*l.unitScale)
	b.addBox("gunmetal", tx-halfL*0.78, frameBotY+0.04*l.unitScale, 0.26*l.unitScale, tx+halfL*0.78, frameTopY, halfG*0.86)

	// Grooved wire-rope hoist drum (horizontal cylinder along X)
	drumR := 0.24 * l.unitScale
	drumHalfL := halfL * 0.56
	drumY := l.drumCenterY
	b.addCylinder("brushed_steel",
		[3]float64{tx - drumHalfL, drumY, 0},
		[3]float64{tx + drumHalfL, drumY, 0},
		drumR, drumR, 18, true, true)
	// Drum end flanges
	for _, xSign := range []float64{-1, 1} {
		b.addCylinder("gunmetal",
			[3]float64{tx + xSign*drumHalfL, drumY, 0},
			[3]float64{tx + xSign*(drumHalfL+0.06*l.unitScale), drumY, 0},
			drumR*1.28, drumR*1.28, 18, true, true)
		// Drum bearing pedestal
		b.addBoxCenter("gunmetal", tx+xSign*(drumHalfL+0.12*l.unitScale), (frameTopY+drumY)*0.5, 0,
			0.12*l.unitScale, drumY-frameTopY+drumR*0.6, 0.34*l.unitScale)
	}
	// Wrapped wire rope groove bands along drum
	for i := 0; i < 6; i++ {
		rx := mbrgcLerp(tx-drumHalfL*0.82, tx+drumHalfL*0.82, float64(i)/5.0)
		b.addCylinder("wire_rope", [3]float64{rx - 0.03*l.unitScale, drumY, 0}, [3]float64{rx + 0.03*l.unitScale, drumY, 0},
			drumR*1.04, drumR*1.04, 16, false, false)
	}

	// Electric hoist drive motor and reduction gearbox mounted alongside the drum
	motorZ := halfG * 0.52
	b.addCylinder("gunmetal",
		[3]float64{tx - drumHalfL*0.75, drumY, motorZ},
		[3]float64{tx + drumHalfL*0.35, drumY, motorZ},
		0.20*l.unitScale, 0.20*l.unitScale, 14, true, true)
	b.addBoxCenter("girder_trim", tx+drumHalfL*0.52, drumY, motorZ*0.55, 0.36*l.unitScale, 0.44*l.unitScale, motorZ*1.15)

	// Cross-traverse drive motor on -Z side
	b.addCylinder("gunmetal",
		[3]float64{tx - 0.28*l.unitScale, frameTopY + 0.14*l.unitScale, -halfG * 0.62},
		[3]float64{tx + 0.28*l.unitScale, frameTopY + 0.14*l.unitScale, -halfG * 0.62},
		0.13*l.unitScale, 0.13*l.unitScale, 12, true, true)

	// Protective trolley shroud / top frame & apex warning beacon
	shroudTopY := drumY + drumR + 0.22*l.unitScale
	if opts.Style == "hangar" {
		// Armored dorsal shroud with glowing accent bar
		b.addBox("girder_paint", tx-halfL*0.72, drumY+drumR*0.65, -halfG*0.72, tx+halfL*0.72, shroudTopY, halfG*0.72)
		b.addBox("girder_trim", tx-halfL*0.55, shroudTopY, -halfG*0.45, tx+halfL*0.55, shroudTopY+0.12*l.unitScale, halfG*0.45)
		stripMat := "accent_off"
		if opts.Lit {
			stripMat = "accent_lit"
		}
		b.addBoxCenter(stripMat, tx, shroudTopY+0.06*l.unitScale, 0, halfL*0.95, 0.05*l.unitScale, halfG*0.92)
		b.addBeacon(tx, shroudTopY+0.12*l.unitScale, 0, l.unitScale*1.1, opts.Lit)
	} else {
		// Protective hoist canopy arch over the drum
		b.addBox("girder_paint", tx-drumHalfL*0.92, shroudTopY-0.06*l.unitScale, -halfG*0.62, tx+drumHalfL*0.92, shroudTopY, halfG*0.62)
		for _, xSign := range []float64{-1, 1} {
			for _, zSign := range []float64{-1, 1} {
				b.addBoxCenter("gunmetal", tx+xSign*drumHalfL*0.84, (frameTopY+shroudTopY)*0.5, zSign*halfG*0.56,
					0.06*l.unitScale, shroudTopY-frameTopY, 0.06*l.unitScale)
			}
		}
		b.addBeacon(tx, shroudTopY, 0, l.unitScale*1.1, opts.Lit)
	}
}

func mbrgcBuildFactoryHookAssembly(b *mbrgcBuilder, l mbrgcLayout) {
	tx := l.trolleyX
	topY := l.drumCenterY - 0.14*l.unitScale
	blockY := l.hookBlockY
	s := l.unitScale

	// Four-fall vertical wire ropes descending from hoist drum to hook sheave block
	ropeXOff := 0.16 * s
	ropeZOff := 0.14 * s
	ropeR := 0.018 * s
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			b.addCylinder("wire_rope",
				[3]float64{tx + xSign*ropeXOff, blockY + 0.28*s, zSign * ropeZOff},
				[3]float64{tx + xSign*ropeXOff, topY, zSign * ropeZOff},
				ropeR, ropeR, 8, false, false)
		}
	}

	// Striped safety hook sheave block
	blockW := 0.56 * s
	blockH := 0.52 * s
	blockD := 0.40 * s
	b.addHazardBoxY(tx-blockW*0.5, blockY-blockH*0.35, -blockD*0.5, tx+blockW*0.5, blockY+blockH*0.65, blockD*0.5, 5)
	// Sheave axle boss protruding on front/back
	b.addCylinder("gunmetal", [3]float64{tx, blockY + 0.15*s, -blockD * 0.58}, [3]float64{tx, blockY + 0.15*s, blockD * 0.58}, 0.10*s, 0.10*s, 12, true, true)
	// Forged swivel shank and thrust collar
	shankBotY := blockY - blockH*0.35 - 0.18*s
	b.addCylinder("brushed_steel", [3]float64{tx, shankBotY, 0}, [3]float64{tx, blockY - blockH*0.35, 0}, 0.07*s, 0.08*s, 12, true, true)

	// Curved forged steel C-hook (multi-segment swept profile)
	hookPts := [][3]float64{
		{tx, shankBotY, 0},
		{tx - 0.12*s, shankBotY - 0.14*s, 0},
		{tx - 0.16*s, shankBotY - 0.34*s, 0},
		{tx - 0.04*s, shankBotY - 0.50*s, 0},
		{tx + 0.15*s, shankBotY - 0.48*s, 0},
		{tx + 0.24*s, shankBotY - 0.32*s, 0},
		{tx + 0.19*s, shankBotY - 0.20*s, 0},
	}
	hookRadii := []float64{0.068 * s, 0.064 * s, 0.068 * s, 0.072 * s, 0.060 * s, 0.046 * s, 0.032 * s}
	for i := 0; i < len(hookPts)-1; i++ {
		b.addCylinder("gunmetal", hookPts[i], hookPts[i+1], hookRadii[i], hookRadii[i+1], 10, true, true)
	}
	// Spring safety latch closing hook throat
	b.addOrientedBox("hazard_yellow",
		[3]float64{tx - 0.04*s, shankBotY - 0.08*s, 0},
		[3]float64{tx + 0.18*s, shankBotY - 0.22*s, 0},
		0.035*s, 0.045*s)

	// Hanging pendant push-button control station cable from bridge
	pendX := mbrgcClamp(tx-1.6*s, -l.halfSpan+1.2*s, l.halfSpan-1.2*s)
	pendTopY := l.girderBotY
	pendBotY := mbrgcClamp(1.45*s, 1.1, pendTopY-1.0)
	b.addCylinder("rubber_bumper", [3]float64{pendX, pendBotY + 0.36*s, -l.girderSpacing * 0.5}, [3]float64{pendX, pendTopY, -l.girderSpacing * 0.5}, 0.016*s, 0.016*s, 6, false, false)
	b.addBoxCenter("hazard_yellow", pendX, pendBotY+0.18*s, -l.girderSpacing*0.5, 0.12*s, 0.36*s, 0.10*s)
	b.addBoxCenter("hazard_black", pendX, pendBotY+0.20*s, -l.girderSpacing*0.5-0.055*s, 0.08*s, 0.24*s, 0.02*s)
}

func mbrgcBuildFoundryCabAndLadle(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions) {
	tx := l.trolleyX
	topY := l.drumCenterY - 0.14*l.unitScale
	beamY := l.hookBlockY
	s := l.unitScale

	// Twin wide-spaced rope blocks supporting a massive Foundry Ladle Lifting Beam
	blockSpan := mbrgcClamp(l.trolleyL*0.42, 0.75*s, 1.8*s)
	ropeR := 0.022 * s
	for _, xSign := range []float64{-1, 1} {
		bx := tx + xSign*blockSpan
		for _, rdx := range []float64{-0.10 * s, 0.10 * s} {
			for _, rdz := range []float64{-0.14 * s, 0.14 * s} {
				b.addCylinder("wire_rope",
					[3]float64{bx + rdx, beamY + 0.36*s, rdz},
					[3]float64{tx + xSign*blockSpan*0.65 + rdx*0.5, topY, rdz},
					ropeR, ropeR, 8, false, false)
			}
		}
		// Upper sheave block housing
		b.addHazardBoxY(bx-0.28*s, beamY+0.12*s, -0.24*s, bx+0.28*s, beamY+0.64*s, 0.24*s, 4)
	}

	// Heavy box-section ladle spreader beam
	beamHalfL := blockSpan + 0.72*s
	b.addBox("girder_paint", tx-beamHalfL, beamY-0.28*s, -0.26*s, tx+beamHalfL, beamY+0.16*s, 0.26*s)
	b.addHazardBoxX(tx-beamHalfL, beamY-0.30*s, -0.28*s, tx+beamHalfL, beamY-0.18*s, 0.28*s, 8)
	// Underside heat-reflector plate on ladle beam
	b.addBox("brushed_steel", tx-beamHalfL*0.86, beamY-0.36*s, -0.22*s, tx+beamHalfL*0.86, beamY-0.30*s, 0.22*s)

	// Twin laminated forged J-hooks at both ends of the ladle beam
	for _, xSign := range []float64{-1, 1} {
		hx := tx + xSign*(beamHalfL-0.24*s)
		// Vertical laminated shank plates
		b.addBoxCenter("gunmetal", hx, beamY-0.68*s, 0, 0.18*s, 0.72*s, 0.22*s)
		// Bottom J-hook saddle turning inward
		b.addBoxCenter("gunmetal", hx-xSign*0.18*s, beamY-1.02*s, 0, 0.52*s, 0.18*s, 0.22*s)
		b.addBoxCenter("brushed_steel", hx-xSign*0.38*s, beamY-0.86*s, 0, 0.14*s, 0.34*s, 0.22*s)
	}

	// Underslung heat-shielded Operator Cab suspended beneath the -X end of the bridge
	cabW := 1.85 * s
	cabH := 2.05 * s
	cabD := 1.65 * s
	cabX := -l.halfSpan + 2.15*s
	if cabX > -1.2*s {
		cabX = -1.2 * s
	}
	cabTopY := l.girderBotY - 0.18*s
	cabBotY := cabTopY - cabH
	cabZ := -l.girderSpacing*0.5 - 0.35*s

	// Structural hanger struts attaching cab to front bridge girder
	for _, xSign := range []float64{-1, 1} {
		b.addBoxCenter("runway_steel", cabX+xSign*cabW*0.36, l.girderBotY-0.09*s, cabZ+0.20*s, 0.14*s, 0.24*s, 0.45*s)
	}
	// Cab armored shell (roof, rear wall, lower body)
	b.addBox("girder_paint", cabX-cabW*0.5, cabBotY, cabZ-cabD*0.5, cabX+cabW*0.5, cabBotY+cabH*0.38, cabZ+cabD*0.5)
	b.addBox("girder_trim", cabX-cabW*0.54, cabTopY-0.16*s, cabZ-cabD*0.54, cabX+cabW*0.54, cabTopY, cabZ+cabD*0.54)
	// Corner window mullions
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			b.addBoxCenter("gunmetal", cabX+xSign*(cabW*0.46), cabBotY+cabH*0.66, cabZ+zSign*(cabD*0.46),
				0.12*s, cabH*0.56, 0.12*s)
		}
	}
	// Heat-tinted panoramic operator cab windows
	b.addBox("cab_glass", cabX-cabW*0.44, cabBotY+cabH*0.38, cabZ-cabD*0.44, cabX+cabW*0.44, cabTopY-0.16*s, cabZ+cabD*0.44)
	// Underside thermal deflector shield
	b.addBox("brushed_steel", cabX-cabW*0.56, cabBotY-0.12*s, cabZ-cabD*0.56, cabX+cabW*0.56, cabBotY-0.04*s, cabZ+cabD*0.56)
	// Side AC unit mounted on cab exterior
	b.addBoxCenter("gunmetal", cabX-cabW*0.62, cabBotY+cabH*0.55, cabZ, 0.28*s, 0.65*s, 0.72*s)
	// Cab worklight underneath front edge
	b.addWorklight(cabX, cabBotY-0.12*s, cabZ-cabD*0.32, s*0.8, opts.Lit)
}

func mbrgcBuildHangarMagHoist(b *mbrgcBuilder, l mbrgcLayout, opts mbrgcOptions) {
	tx := l.trolleyX
	topY := l.drumCenterY - 0.14*l.unitScale
	clampY := l.hookBlockY
	s := l.unitScale

	// Twin armored tension cables + central glowing energy conduit tether
	cableXOff := 0.56 * s
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			b.addCylinder("wire_rope",
				[3]float64{tx + xSign*cableXOff, clampY + 0.38*s, zSign * 0.22 * s},
				[3]float64{tx + xSign*cableXOff*0.62, topY, zSign * 0.18 * s},
				0.022*s, 0.022*s, 8, false, false)
		}
	}
	tetherMat := "accent_off"
	if opts.Lit {
		tetherMat = "accent_lit"
	}
	b.addCylinder(tetherMat, [3]float64{tx, clampY + 0.42*s, 0}, [3]float64{tx, topY, 0}, 0.045*s, 0.045*s, 10, false, false)

	// Sleek armored magnetic cargo clamping spreader frame
	frameW := 1.75 * s
	frameD := 1.25 * s
	frameH := 0.34 * s
	b.addBoxCenter("girder_paint", tx, clampY+0.18*s, 0, frameW, frameH, frameD)
	b.addBoxCenter("girder_trim", tx, clampY+0.38*s, 0, frameW*0.72, 0.16*s, frameD*0.72)
	// Side glowing telemetry bars
	b.addBoxCenter(tetherMat, tx, clampY+0.18*s, frameD*0.51, frameW*0.76, 0.07*s, 0.03*s)
	b.addBoxCenter(tetherMat, tx, clampY+0.18*s, -frameD*0.51, frameW*0.76, 0.07*s, 0.03*s)
	// Hazard corner bumpers
	for _, xSign := range []float64{-1, 1} {
		b.addHazardBoxY(tx+xSign*(frameW*0.44), clampY+0.02*s, -frameD*0.52, tx+xSign*(frameW*0.52), clampY+0.34*s, frameD*0.52, 4)
	}

	// Four circular electromagnetic attractor pads + corner articulated grapple claws
	for _, xSign := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			px := tx + xSign*frameW*0.32
			pz := zSign * frameD * 0.30
			// Mag-lock emitter housing & glowing core pad
			b.addCylinder("gunmetal", [3]float64{px, clampY - 0.12*s, pz}, [3]float64{px, clampY + 0.02*s, pz}, 0.22*s, 0.24*s, 14, true, true)
			b.addCylinder(tetherMat, [3]float64{px, clampY - 0.15*s, pz}, [3]float64{px, clampY - 0.11*s, pz}, 0.16*s, 0.16*s, 14, true, false)

			// Articulated corner cargo claw
			clawTop := [3]float64{tx + xSign*frameW*0.48, clampY + 0.04*s, zSign * frameD * 0.46}
			clawMid := [3]float64{tx + xSign*frameW*0.56, clampY - 0.28*s, zSign * frameD * 0.50}
			clawTip := [3]float64{tx + xSign*frameW*0.40, clampY - 0.46*s, zSign * frameD * 0.42}
			b.addOrientedBox("brushed_steel", clawTop, clawMid, 0.08*s, 0.10*s)
			b.addOrientedBox("gunmetal", clawMid, clawTip, 0.07*s, 0.09*s)
		}
	}

	// Automated underslung sensor & optical guidance pod beneath trolley
	podY := l.girderBotY - 0.26*s
	b.addBoxCenter("girder_trim", tx, podY, -l.girderSpacing*0.5-0.38*s, 0.68*s, 0.36*s, 0.44*s)
	b.addBoxCenter("cab_glass", tx, podY-0.02*s, -l.girderSpacing*0.5-0.61*s, 0.52*s, 0.18*s, 0.04*s)
	b.addCylinder(tetherMat, [3]float64{tx, podY - 0.24*s, -l.girderSpacing*0.5 - 0.38*s}, [3]float64{tx, podY - 0.16*s, -l.girderSpacing*0.5 - 0.38*s}, 0.09*s, 0.09*s, 10, true, false)
}

func mbrgcBuild(opts mbrgcOptions) (*scenemodel.Built, mbrgcReport, error) {
	resolvedMat := mbrgcResolveMaterial(opts.Style, opts.Material)
	rng := mbrgcNewRNG(opts.Seed)
	b := mbrgcNewBuilder(resolvedMat)
	l := mbrgcComputeLayout(opts)

	mbrgcBuildRunwaySupports(b, l, opts)
	mbrgcBuildEndTrucks(b, l, opts)
	mbrgcBuildBridgeGirders(b, l, opts, rng)
	mbrgcBuildCatwalk(b, l, opts)
	mbrgcBuildTrolleyAndHoist(b, l, opts)

	switch opts.Style {
	case "foundry":
		mbrgcBuildFoundryCabAndLadle(b, l, opts)
	case "hangar":
		mbrgcBuildHangarMagHoist(b, l, opts)
	default:
		mbrgcBuildFactoryHookAssembly(b, l)
	}

	// Ground geometry strictly at y = 0.
	minY := math.Inf(1)
	for _, name := range b.matOrder {
		sub := b.subs[name]
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		yOff := float32(minY)
		for _, name := range b.matOrder {
			sub := b.subs[name]
			for i := range sub.positions {
				sub.positions[i].Y -= yOff
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(b.matOrder))
	matNames := make([]string, 0, len(b.matOrder))
	hasEmissive := false
	for _, name := range b.matOrder {
		sub := b.subs[name]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := b.specs[name]
		if spec.emissive[0] > 0 || spec.emissive[1] > 0 || spec.emissive[2] > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: spec.color[0],
				Y: spec.color[1],
				Z: spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: spec.emissive[0],
				Y: spec.emissive[1],
				Z: spec.emissive[2],
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bridge_crane")
	if err := root.AddChild(node); err != nil {
		return nil, mbrgcReport{}, fmt.Errorf("gen mesh bridgecrane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bridge_crane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bridge_crane",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mbrgcReport{
		Style:       opts.Style,
		Material:    resolvedMat,
		Span:        opts.Span,
		Width:       opts.Width,
		Height:      opts.Height,
		Trolley:     opts.Trolley,
		Drop:        opts.Drop,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbrgcCleanVec3(bMin),
		BoundsMax:   mbrgcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbrgcCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mbrgcWriteGLB(outPath string, opts mbrgcOptions) (mbrgcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbrgcReport{}, errors.New("gen mesh bridgecrane: output path is required")
	}

	built, rep, err := mbrgcBuild(opts)
	if err != nil {
		return mbrgcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbrgcReport{}, fmt.Errorf("gen mesh bridgecrane: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbrgcReport{}, fmt.Errorf("gen mesh bridgecrane: mkdir: %w", err)
	}
	if err := mbrgcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbrgcReport{}, fmt.Errorf("gen mesh bridgecrane: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbrgcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbridgecrane-*.tmp")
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
