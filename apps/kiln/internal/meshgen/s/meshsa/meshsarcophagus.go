package meshsa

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
	msrcpDefaultStyle = "egyptian"
	msrcpDefaultSeed  = int64(1)
	msrcpMinDim       = 0.4
	msrcpMaxDim       = 6.0
)

var MeshsarcophagusCommand = &clikit.Command{
	Name:    "meshsarcophagus",
	Summary: "Generate procedural Egyptian, Gothic, and Nordic tomb sarcophagus GLBs",
	Define:  msrcpDefine,
}

type msrcpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type msrcpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msrcpResult struct {
	clikit.Result
	msrcpReport
}

func msrcpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msrcpDefaultStyle, "sarcophagus `style`: egyptian, gothic, or nordic")
	fs.Float64Var(&width, "width", 0, "overall footprint `width` in meters (0 uses style default; range 0.4..6.0)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (0 uses style default; range 0.4..6.0)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default; range 0.4..6.0)")
	fs.Float64Var(&openAmt, "open", 0, "lid slide and skew ajar `factor` (0.0 closed to 1.0 open)")
	fs.Int64Var(&seed, "seed", msrcpDefaultSeed, "deterministic PRNG `seed` for flanking props and carving variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sarcophagus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sarcophagus needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !msrcpValidStyle(styleNorm) {
			return clikit.Usagef("-style must be egyptian, gothic, or nordic, got %q", style)
		}

		if err := msrcpValidateDim("-width", width); err != nil {
			return err
		}
		if err := msrcpValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := msrcpValidateDim("-height", height); err != nil {
			return err
		}
		if err := msrcpValidateOpen(openAmt); err != nil {
			return err
		}

		opts := msrcpOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Seed:   seed,
		}

		rep, err := msrcpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msrcpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsarcophagus"},
			msrcpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msrcpValidStyle(s string) bool {
	switch s {
	case "egyptian", "gothic", "nordic":
		return true
	default:
		return false
	}
}

func msrcpValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || (v > 0 && (v < msrcpMinDim || v > msrcpMaxDim)) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", name, msrcpMinDim, msrcpMaxDim, v)
	}
	return nil
}

func msrcpValidateOpen(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return clikit.Usagef("-open must be in [0, 1], got %v", v)
	}
	return nil
}

func msrcpDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "gothic":
		return 1.50, 2.55, 1.42
	case "nordic":
		return 1.60, 2.60, 1.38
	default:
		return 1.45, 2.65, 1.35
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type msrcpRNG struct {
	state uint64
}

func msrcpNewRNG(seed int64) *msrcpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msrcpRNG{state: s}
}

func (r *msrcpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msrcpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msrcpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Buckets & Submesh Builder
// -----------------------------------------------------------------------------

type msrcpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msrcpSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msrcpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msrcpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msrcpSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type msrcpMats struct {
	limestone *msrcpSubmesh
	granite   *msrcpSubmesh
	darkStone *msrcpSubmesh
	gold      *msrcpSubmesh
	lapis     *msrcpSubmesh
	bronze    *msrcpSubmesh
	iron      *msrcpSubmesh
	linen     *msrcpSubmesh
	obsidian  *msrcpSubmesh
	crimson   *msrcpSubmesh
}

func msrcpNewMats() *msrcpMats {
	return &msrcpMats{
		limestone: &msrcpSubmesh{},
		granite:   &msrcpSubmesh{},
		darkStone: &msrcpSubmesh{},
		gold:      &msrcpSubmesh{},
		lapis:     &msrcpSubmesh{},
		bronze:    &msrcpSubmesh{},
		iron:      &msrcpSubmesh{},
		linen:     &msrcpSubmesh{},
		obsidian:  &msrcpSubmesh{},
		crimson:   &msrcpSubmesh{},
	}
}

func (m *msrcpMats) all() []*msrcpSubmesh {
	return []*msrcpSubmesh{
		m.limestone, m.granite, m.darkStone, m.gold, m.lapis,
		m.bronze, m.iron, m.linen, m.obsidian, m.crimson,
	}
}

func msrcpMergeLid(dst, src *msrcpMats, openAmt float64, rng *msrcpRNG) {
	dx := openAmt * 0.42
	dz := openAmt * 0.14
	yaw := openAmt * (0.19 + rng.rangeF(-0.025, 0.025))
	c, s := math.Cos(yaw), math.Sin(yaw)

	dstAll := dst.all()
	srcAll := src.all()
	for i := range srcAll {
		in := srcAll[i]
		out := dstAll[i]
		if len(in.positions) == 0 {
			continue
		}
		base := uint32(len(out.positions))
		for j := range in.positions {
			p := in.positions[j]
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			rx := x*c + z*s + dx
			rz := -x*s + z*c + dz

			n := in.normals[j]
			nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
			rnx := nx*c + nz*s
			rnz := -nx*s + nz*c
			rnx, ny, rnz = msrcpNormalize3(rnx, ny, rnz)

			out.positions = append(out.positions, math3d.Vec3{X: float32(rx), Y: float32(y), Z: float32(rz)})
			out.normals = append(out.normals, math3d.Vec3{X: float32(rnx), Y: float32(ny), Z: float32(rnz)})
			out.uvs = append(out.uvs, in.uvs[j])
		}
		for _, idx := range in.indices {
			out.indices = append(out.indices, base+idx)
		}
	}
}

func msrcpSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func msrcpHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: msrcpSRGBToLinear(float64(r) / 255.0),
		Y: msrcpSRGBToLinear(float64(g) / 255.0),
		Z: msrcpSRGBToLinear(float64(b) / 255.0),
		W: 1.0,
	}
}

// -----------------------------------------------------------------------------
// Build Pipeline
// -----------------------------------------------------------------------------

func msrcpBuild(opts msrcpOptions) (*scenemodel.Built, msrcpReport, error) {
	if !msrcpValidStyle(opts.Style) {
		return nil, msrcpReport{}, fmt.Errorf("gen mesh sarcophagus: unsupported style %q", opts.Style)
	}
	if err := msrcpValidateOpen(opts.Open); err != nil {
		return nil, msrcpReport{}, fmt.Errorf("gen mesh sarcophagus: %w", err)
	}

	defW, defD, defH := msrcpDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	mats := msrcpNewMats()
	lidMats := msrcpNewMats()
	rng := msrcpNewRNG(opts.Seed)

	switch opts.Style {
	case "egyptian":
		msrcpBuildEgyptian(mats, lidMats, rng)
	case "gothic":
		msrcpBuildGothic(mats, lidMats, rng)
	case "nordic":
		msrcpBuildNordic(mats, lidMats, rng)
	}

	msrcpMergeLid(mats, lidMats, opts.Open, rng)
	msrcpFitAndGround(mats.all(), targetW, targetD, targetH)

	type matDef struct {
		sub *msrcpSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.limestone,
			mat: scenemodel.Material{
				Name:      "carved_limestone",
				BaseColor: msrcpHexColor(0xc8, 0xb4, 0x8e),
				Metallic:  0.0,
				Roughness: 0.84,
			},
		},
		{
			sub: mats.granite,
			mat: scenemodel.Material{
				Name:      "weathered_granite",
				BaseColor: msrcpHexColor(0x66, 0x6a, 0x6e),
				Metallic:  0.0,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.darkStone,
			mat: scenemodel.Material{
				Name:      "recessed_tomb_stone",
				BaseColor: msrcpHexColor(0x3a, 0x3d, 0x42),
				Metallic:  0.0,
				Roughness: 0.90,
			},
		},
		{
			sub: mats.gold,
			mat: scenemodel.Material{
				Name:      "gilded_pharaoh_gold",
				BaseColor: msrcpHexColor(0xd4, 0xa8, 0x3c),
				Metallic:  0.92,
				Roughness: 0.24,
			},
		},
		{
			sub: mats.lapis,
			mat: scenemodel.Material{
				Name:      "lapis_lazuli_inlay",
				BaseColor: msrcpHexColor(0x1e, 0x3c, 0x7a),
				Metallic:  0.08,
				Roughness: 0.34,
			},
		},
		{
			sub: mats.bronze,
			mat: scenemodel.Material{
				Name:      "aged_runic_bronze",
				BaseColor: msrcpHexColor(0x8e, 0x6b, 0x3c),
				Metallic:  0.82,
				Roughness: 0.40,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:      "forged_crypt_iron",
				BaseColor: msrcpHexColor(0x2a, 0x2d, 0x32),
				Metallic:  0.80,
				Roughness: 0.48,
			},
		},
		{
			sub: mats.linen,
			mat: scenemodel.Material{
				Name:      "burial_linen_wrap",
				BaseColor: msrcpHexColor(0xd6, 0xcc, 0xb4),
				Metallic:  0.0,
				Roughness: 0.93,
			},
		},
		{
			sub: mats.obsidian,
			mat: scenemodel.Material{
				Name:      "polished_obsidian",
				BaseColor: msrcpHexColor(0x19, 0x1b, 0x22),
				Metallic:  0.15,
				Roughness: 0.20,
			},
		},
		{
			sub: mats.crimson,
			mat: scenemodel.Material{
				Name:      "tomb_velvet_cloth",
				BaseColor: msrcpHexColor(0x6e, 0x22, 0x28),
				Metallic:  0.0,
				Roughness: 0.88,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sarcophagus")
	if err := root.AddChild(node); err != nil {
		return nil, msrcpReport{}, fmt.Errorf("gen mesh sarcophagus: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sarcophagus": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sarcophagus",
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

	rep := msrcpReport{
		Style:     opts.Style,
		Width:     msrcpCleanZero(bMax[0] - bMin[0]),
		Depth:     msrcpCleanZero(bMax[2] - bMin[2]),
		Height:    msrcpCleanZero(bMax[1] - bMin[1]),
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msrcpCleanVec3(bMin),
		BoundsMax: msrcpCleanVec3(bMax),
	}
	return built, rep, nil
}

func msrcpFitAndGround(subs []*msrcpSubmesh, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, s := range subs {
		for _, p := range s.positions {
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
			count++
		}
	}
	if count == 0 {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := msrcpNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Burial Interior Builder
// -----------------------------------------------------------------------------

func msrcpBuildBurialInterior(mats *msrcpMats, floorY, innerW, innerL float64, style string) {
	// Crimson burial lining cloth along the recessed coffin floor.
	msrcpAddBox(mats.crimson, 0, floorY+0.015, 0, innerW-0.02, 0.03, innerL-0.04)

	// Wrapped linen burial body silhouette (head, torso, legs).
	bodyY := floorY + 0.03
	headZ := -innerL * 0.34
	msrcpAddSphere(mats.linen, 0, bodyY+0.10, headZ, 0.105, 0.095, 0.125, 10, 14)
	msrcpAddBox(mats.linen, 0, bodyY+0.095, -innerL*0.10, innerW*0.58, 0.16, innerL*0.36)
	msrcpAddFrustum(mats.linen, 0, bodyY, innerL*0.23, innerW*0.50, innerL*0.42, innerW*0.34, innerL*0.40, 0.145)

	// Crossed linen wrapping bands.
	for i := 0; i < 6; i++ {
		z := -innerL*0.24 + float64(i)*(innerL*0.115)
		w := innerW * (0.60 - float64(i)*0.035)
		msrcpAddBox(mats.linen, 0, bodyY+0.165, z, w, 0.022, 0.038)
	}

	// Style-specific burial offering weapon / relic resting on the wrapped figure.
	relicY := bodyY + 0.195
	switch style {
	case "egyptian":
		// Gilded pectoral collar & ceremonial gold-lapis dagger.
		msrcpAddBox(mats.gold, 0, relicY, -innerL*0.20, innerW*0.44, 0.028, 0.14)
		msrcpAddBox(mats.lapis, 0, relicY+0.012, -innerL*0.20, innerW*0.32, 0.016, 0.08)
		msrcpAddSphere(mats.gold, 0, relicY+0.02, -innerL*0.02, 0.055, 0.028, 0.075, 8, 12)
		msrcpAddBox(mats.gold, 0.04, relicY+0.01, innerL*0.14, 0.032, 0.016, 0.42)
		msrcpAddBox(mats.lapis, 0.04, relicY+0.015, -innerL*0.08, 0.042, 0.024, 0.11)
	case "gothic":
		// Forged iron knight offering longsword with bronze crossguard & pommel.
		msrcpAddBox(mats.iron, 0, relicY+0.012, innerL*0.09, 0.045, 0.018, innerL*0.54)
		msrcpAddBox(mats.bronze, 0, relicY+0.018, -innerL*0.18, 0.24, 0.028, 0.032)
		msrcpAddCylinder(mats.crimson, 0, relicY+0.018, -innerL*0.24, 0.016, 0.016, 0.12, 8, true, true)
		msrcpAddSphere(mats.bronze, 0, relicY+0.02, -innerL*0.30, 0.032, 0.026, 0.032, 8, 10)
	case "nordic":
		// Runic bronze-hilted warrior sword & small bronze offering bowl.
		msrcpAddBox(mats.iron, -0.02, relicY+0.012, innerL*0.08, 0.058, 0.018, innerL*0.52)
		msrcpAddBox(mats.bronze, -0.02, relicY+0.02, -innerL*0.17, 0.20, 0.030, 0.038)
		msrcpAddBox(mats.bronze, -0.02, relicY+0.02, -innerL*0.28, 0.085, 0.028, 0.045)
		msrcpAddCylinder(mats.bronze, 0.14, bodyY+0.03, innerL*0.34, 0.065, 0.09, 0.075, 12, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Egyptian Gilded Pharaoh Sarcophagus
// -----------------------------------------------------------------------------

func msrcpBuildEgyptian(mats, lidMats *msrcpMats, rng *msrcpRNG) {
	// 1. Stepped limestone burial dais plinth with dark stone riser trim.
	msrcpAddFrustum(mats.limestone, 0, 0.00, 0, 1.46, 2.62, 1.42, 2.58, 0.12)
	msrcpAddBox(mats.darkStone, 0, 0.135, 0, 1.34, 0.03, 2.48)
	msrcpAddFrustum(mats.limestone, 0, 0.15, 0, 1.28, 2.40, 1.22, 2.34, 0.11)
	// Gilded plinth trim band.
	msrcpAddBox(mats.gold, 0, 0.255, 0, 1.23, 0.022, 2.35)

	// Corner stepped pedestal pads on dais for canopic jars.
	baseY := 0.26

	// 2. Hollowed tapered limestone-and-gold coffin basin (wide shoulders at -Z, tapered foot at +Z).
	basinH := 0.62
	wallT := 0.10
	basinTopY := baseY + basinH

	// Outer anthropoid-tapered octagonal footprint (CCW in XZ).
	outerPts := [][2]float64{
		{-0.28, -1.04}, // head left
		{0.28, -1.04},  // head right
		{0.46, -0.62},  // shoulder right
		{0.42, 0.10},   // hip right
		{0.31, 0.98},   // foot right
		{-0.31, 0.98},  // foot left
		{-0.42, 0.10},  // hip left
		{-0.46, -0.62}, // shoulder left
	}
	innerPts := [][2]float64{
		{-0.19, -0.92},
		{0.19, -0.92},
		{0.34, -0.58},
		{0.31, 0.08},
		{0.21, 0.86},
		{-0.21, 0.86},
		{-0.31, 0.08},
		{-0.34, -0.58},
	}

	// Solid coffin floor slab inside the hollow basin.
	msrcpAddExtrudedPoly(mats.limestone, outerPts, baseY, baseY+0.12)
	// Hollow ring walls around the burial chamber.
	msrcpAddHollowPolyWalls(mats.limestone, outerPts, innerPts, baseY+0.12, basinTopY)
	// Gold rim lip around the top of the coffin basin.
	msrcpAddHollowPolyWalls(mats.gold, outerPts, innerPts, basinTopY-0.035, basinTopY+0.015)

	// Carved relief side panels along both flanks (recessed dark stone + lapis pillars + gold trim).
	for _, sx := range []float64{-1, 1} {
		// Upper and lower gilded frieze rails following the shoulder-to-foot taper.
		for _, ry := range []float64{baseY + 0.14, basinTopY - 0.07} {
			msrcpAddOrientedBox(mats.gold, [3]float64{sx * 0.455, ry, -0.56}, [3]float64{sx * 0.325, ry, 0.90}, 0.032, 0.042)
		}
		// Recessed dark-stone panel inset and vertical lapis-lazuli dividers.
		msrcpAddOrientedBox(mats.darkStone, [3]float64{sx * 0.445, baseY + 0.36, -0.54}, [3]float64{sx * 0.322, baseY + 0.36, 0.86}, 0.025, 0.30)
		for i := 0; i < 6; i++ {
			t := float64(i) / 5.0
			z := -0.50 + t*1.32
			xEdge := sx * (0.455 - t*0.125)
			msrcpAddBox(mats.lapis, xEdge, baseY+0.36, z, 0.032, 0.28, 0.048)
			if i < 5 {
				// Gold cartouche / ankh relief motif in each bay.
				tm := (float64(i) + 0.5) / 5.0
				zm := -0.50 + tm*1.32
				xm := sx * (0.458 - tm*0.125)
				msrcpAddBox(mats.gold, xm, baseY+0.36, zm, 0.028, 0.16, 0.026)
				msrcpAddBox(mats.gold, xm, baseY+0.40, zm, 0.028, 0.026, 0.095)
				msrcpAddSphere(mats.gold, xm, baseY+0.45, zm, 0.018, 0.035, 0.028, 6, 8)
			}
		}
	}
	// Foot-end gilded cartouche relief.
	msrcpAddBox(mats.darkStone, 0, baseY+0.35, 0.99, 0.44, 0.32, 0.03)
	msrcpAddBox(mats.gold, 0, baseY+0.35, 1.005, 0.48, 0.035, 0.025)
	msrcpAddBox(mats.lapis, 0, baseY+0.35, 1.005, 0.18, 0.22, 0.022)
	msrcpAddBox(mats.gold, 0, baseY+0.35, 1.015, 0.08, 0.16, 0.018)

	// 3. Recessed burial interior (visible when -open > 0).
	msrcpBuildBurialInterior(mats, baseY+0.12, 0.56-wallT*0.4, 1.66, "egyptian")

	// 4. Sculpted Anthropoid Gilded Pharaoh Lid (built in lidMats so -open transforms it cleanly).
	lidY := basinTopY + 0.01
	lidH := 0.17
	msrcpAddExtrudedPoly(lidMats.limestone, outerPts, lidY, lidY+lidH)
	// Stepped upper bevel of the lid.
	lidTopPts := make([][2]float64, len(outerPts))
	for i, p := range outerPts {
		lidTopPts[i] = [2]float64{p[0] * 0.88, p[1] * 0.94}
	}
	msrcpAddExtrudedPoly(lidMats.gold, lidTopPts, lidY+lidH, lidY+lidH+0.055)
	sculptY := lidY + lidH + 0.055

	// Pharaoh Nemes headdress relief with alternating lapis-blue and gold stripes.
	headZ := -0.70
	nemesPts := [][2]float64{
		{-0.17, -0.96},
		{0.17, -0.96},
		{0.34, -0.68},
		{0.28, -0.38},
		{-0.28, -0.38},
		{-0.34, -0.68},
	}
	msrcpAddExtrudedPoly(lidMats.gold, nemesPts, sculptY, sculptY+0.13)
	for i := 0; i < 6; i++ {
		sz := -0.90 + float64(i)*0.085
		sw := 0.34 + 0.24*math.Sin(float64(i)/5.0*math.Pi)
		msrcpAddBox(lidMats.lapis, 0, sculptY+0.132, sz, sw, 0.022, 0.036)
	}
	// Sculpted gilded pharaoh face mask, obsidian eyes, false beard, and uraeus cobra crest.
	msrcpAddSphere(lidMats.gold, 0, sculptY+0.145, headZ, 0.135, 0.095, 0.16, 12, 16)
	msrcpAddBox(lidMats.gold, 0, sculptY+0.185, headZ-0.02, 0.036, 0.055, 0.09) // nose ridge
	msrcpAddBox(lidMats.obsidian, -0.055, sculptY+0.195, headZ-0.045, 0.042, 0.022, 0.026)
	msrcpAddBox(lidMats.obsidian, 0.055, sculptY+0.195, headZ-0.045, 0.042, 0.022, 0.026)
	// Ceremonial curved false beard.
	msrcpAddBox(lidMats.lapis, 0, sculptY+0.14, headZ+0.18, 0.046, 0.055, 0.15)
	msrcpAddBox(lidMats.gold, 0, sculptY+0.16, headZ+0.18, 0.052, 0.018, 0.03)
	// Cobra uraeus crest on brow.
	msrcpAddSphere(lidMats.gold, 0, sculptY+0.215, headZ-0.135, 0.032, 0.042, 0.048, 8, 10)
	msrcpAddSphere(lidMats.obsidian, 0, sculptY+0.24, headZ-0.135, 0.018, 0.022, 0.018, 6, 8)

	// Broad Usekh collar across chest (concentric gold & lapis bands).
	for i := 0; i < 4; i++ {
		z := -0.34 + float64(i)*0.062
		w := 0.56 - float64(i)*0.04
		sub := lidMats.lapis
		if i%2 == 1 {
			sub = lidMats.gold
		}
		msrcpAddBox(sub, 0, sculptY+0.045, z, w, 0.045, 0.046)
	}

	// Crossed royal crook & flail relief over upper chest.
	msrcpAddOrientedCylinder(lidMats.gold, [3]float64{-0.18, sculptY + 0.085, -0.22}, [3]float64{0.16, sculptY + 0.085, 0.02}, 0.020, 0.020, 8, true)
	msrcpAddOrientedCylinder(lidMats.gold, [3]float64{0.18, sculptY + 0.085, -0.22}, [3]float64{-0.16, sculptY + 0.085, 0.02}, 0.020, 0.020, 8, true)

	// Winged scarab motif across abdomen.
	scarabZ := 0.14
	msrcpAddSphere(lidMats.obsidian, 0, sculptY+0.065, scarabZ, 0.068, 0.042, 0.092, 10, 12)
	msrcpAddSphere(lidMats.gold, 0, sculptY+0.085, scarabZ-0.085, 0.034, 0.026, 0.034, 8, 10)
	for _, sx := range []float64{-1, 1} {
		for layer := 0; layer < 3; layer++ {
			sub := lidMats.gold
			if layer == 1 {
				sub = lidMats.lapis
			}
			lz := scarabZ - 0.03 + float64(layer)*0.055
			lenX := 0.25 - float64(layer)*0.035
			msrcpAddBoxRot(sub, sx*(0.06+lenX*0.5), sculptY+0.055-float64(layer)*0.008, lz, lenX, 0.026, 0.044, 0, -sx*0.18, 0)
		}
	}

	// Central hieroglyphic spine strip & raised foot block.
	msrcpAddBox(lidMats.lapis, 0, sculptY+0.035, 0.52, 0.12, 0.032, 0.56)
	msrcpAddBox(lidMats.gold, 0, sculptY+0.048, 0.52, 0.048, 0.024, 0.52)
	msrcpAddFrustum(lidMats.gold, 0, sculptY, 0.84, 0.44, 0.18, 0.36, 0.12, 0.13)

	// 5. Flanking Canopic Jars (4 jars around the dais corners).
	jarOffsets := [][2]float64{
		{-0.56, -0.92},
		{0.56, -0.92},
		{-0.54, 0.90},
		{0.54, 0.90},
	}
	for idx, pos := range jarOffsets {
		jx := pos[0] + rng.rangeF(-0.02, 0.02)
		jz := pos[1] + rng.rangeF(-0.02, 0.02)
		jy := 0.15
		// Jar pedestal foot & tapered alabaster/limestone vessel body.
		msrcpAddCylinder(mats.limestone, jx, jy, jz, 0.068, 0.095, 0.14, 14, true, true)
		msrcpAddCylinder(mats.limestone, jx, jy+0.14, jz, 0.095, 0.072, 0.14, 14, true, true)
		// Decorative gold & lapis neck bands.
		msrcpAddCylinder(mats.gold, jx, jy+0.22, jz, 0.086, 0.082, 0.026, 14, true, true)
		msrcpAddCylinder(mats.lapis, jx, jy+0.246, jz, 0.080, 0.076, 0.024, 14, true, true)
		// Sculpted stopper lid (head silhouette varies across the 4 jars).
		msrcpAddSphere(mats.gold, jx, jy+0.31, jz, 0.062, 0.068, 0.062, 8, 12)
		if idx%2 == 0 {
			// Jackal / Anubis ears.
			msrcpAddCylinder(mats.obsidian, jx-0.026, jy+0.36, jz, 0.016, 0.004, 0.075, 6, true, true)
			msrcpAddCylinder(mats.obsidian, jx+0.026, jy+0.36, jz, 0.016, 0.004, 0.075, 6, true, true)
		} else {
			// Falcon / Horus crest & beak.
			msrcpAddBox(mats.lapis, jx, jy+0.35, jz-0.02, 0.09, 0.045, 0.065)
			msrcpAddCylinder(mats.gold, jx, jy+0.31, jz+0.055, 0.018, 0.004, 0.045, 6, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Gothic Carved Knight Effigy Stone Tomb
// -----------------------------------------------------------------------------

func msrcpBuildGothic(mats, lidMats *msrcpMats, rng *msrcpRNG) {
	// 1. Stepped cathedral tomb dais plinth.
	msrcpAddFrustum(mats.granite, 0, 0.00, 0, 1.50, 2.54, 1.44, 2.48, 0.13)
	msrcpAddBox(mats.darkStone, 0, 0.145, 0, 1.38, 0.03, 2.42)
	msrcpAddFrustum(mats.limestone, 0, 0.16, 0, 1.32, 2.34, 1.24, 2.26, 0.11)

	baseY := 0.27
	chestW := 0.94
	chestL := 2.02
	chestH := 0.64
	wallT := 0.11
	chestTopY := baseY + chestH

	// 2. Hollowed rectangular limestone tomb chest.
	msrcpAddBox(mats.limestone, 0, baseY+0.06, 0, chestW, 0.12, chestL)
	// Four perimeter walls enclosing hollow burial chamber.
	msrcpAddBox(mats.limestone, -(chestW-wallT)*0.5, baseY+0.12+(chestH-0.12)*0.5, 0, wallT, chestH-0.12, chestL)
	msrcpAddBox(mats.limestone, (chestW-wallT)*0.5, baseY+0.12+(chestH-0.12)*0.5, 0, wallT, chestH-0.12, chestL)
	msrcpAddBox(mats.limestone, 0, baseY+0.12+(chestH-0.12)*0.5, -(chestL-wallT)*0.5, chestW-2*wallT, chestH-0.12, wallT)
	msrcpAddBox(mats.limestone, 0, baseY+0.12+(chestH-0.12)*0.5, (chestL-wallT)*0.5, chestW-2*wallT, chestH-0.12, wallT)

	// Lower plinth molding & upper projecting Gothic cornice lip.
	msrcpAddFrustum(mats.limestone, 0, baseY, 0, chestW+0.10, chestL+0.10, chestW+0.02, chestL+0.02, 0.08)
	msrcpAddFrustum(mats.limestone, 0, chestTopY-0.07, 0, chestW+0.02, chestL+0.02, chestW+0.10, chestL+0.10, 0.07)

	// Corner octagonal pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (chestW*0.5 + 0.01)
			pz := sz * (chestL*0.5 + 0.01)
			msrcpAddCylinder(mats.limestone, px, baseY+0.06, pz, 0.055, 0.050, chestH-0.10, 8, true, true)
			msrcpAddBox(mats.granite, px, baseY+0.08, pz, 0.11, 0.06, 0.11)
		}
	}

	// Pointed Gothic arcade niches along both long flanks (5 bays per side).
	bays := 5
	baySpan := (chestL - 0.24) / float64(bays)
	for _, sx := range []float64{-1, 1} {
		faceX := sx * (chestW * 0.5)
		for i := 0; i < bays; i++ {
			zc := -(chestL-0.24)*0.5 + (float64(i)+0.5)*baySpan
			// Recessed dark-stone pointed niche backing.
			msrcpAddBox(mats.darkStone, faceX+sx*0.008, baseY+0.34, zc, 0.028, 0.34, baySpan*0.66)
			// Pointed lancet arch ribs (two angled limestone moldings meeting at apex).
			archW := baySpan * 0.36
			msrcpAddOrientedBox(mats.limestone,
				[3]float64{faceX + sx*0.025, baseY + 0.44, zc - archW},
				[3]float64{faceX + sx*0.025, baseY + 0.54, zc}, 0.036, 0.034)
			msrcpAddOrientedBox(mats.limestone,
				[3]float64{faceX + sx*0.025, baseY + 0.44, zc + archW},
				[3]float64{faceX + sx*0.025, baseY + 0.54, zc}, 0.036, 0.034)
			// Heraldic bronze shield medallion inside each niche.
			msrcpAddBox(mats.bronze, faceX+sx*0.022, baseY+0.32, zc, 0.022, 0.13, 0.10)
			msrcpAddBox(mats.iron, faceX+sx*0.028, baseY+0.32, zc, 0.014, 0.09, 0.022)
		}
		// Engaged Gothic colonnettes between bays.
		for i := 0; i <= bays; i++ {
			zp := -(chestL-0.24)*0.5 + float64(i)*baySpan
			msrcpAddCylinder(mats.limestone, faceX+sx*0.026, baseY+0.11, zp, 0.024, 0.022, 0.40, 8, true, true)
			msrcpAddBox(mats.limestone, faceX+sx*0.026, baseY+0.51, zp, 0.056, 0.035, 0.056)
		}
	}

	// Head & foot end Gothic niches (2 bays each).
	for _, sz := range []float64{-1, 1} {
		faceZ := sz * (chestL * 0.5)
		for _, ox := range []float64{-0.20, 0.20} {
			msrcpAddBox(mats.darkStone, ox, baseY+0.34, faceZ+sz*0.008, 0.26, 0.34, 0.028)
			msrcpAddOrientedBox(mats.limestone,
				[3]float64{ox - 0.13, baseY + 0.44, faceZ + sz*0.025},
				[3]float64{ox, baseY + 0.54, faceZ + sz*0.025}, 0.034, 0.036)
			msrcpAddOrientedBox(mats.limestone,
				[3]float64{ox + 0.13, baseY + 0.44, faceZ + sz*0.025},
				[3]float64{ox, baseY + 0.54, faceZ + sz*0.025}, 0.034, 0.036)
			msrcpAddBox(mats.bronze, ox, baseY+0.32, faceZ+sz*0.022, 0.10, 0.13, 0.022)
		}
		msrcpAddCylinder(mats.limestone, 0, baseY+0.11, faceZ+sz*0.026, 0.025, 0.022, 0.40, 8, true, true)
	}

	// 3. Recessed burial interior (visible when -open > 0).
	msrcpBuildBurialInterior(mats, baseY+0.12, chestW-2*wallT, chestL-2*wallT, "gothic")

	// 4. Sculpted Recumbent Armored Knight Effigy Lid (built in lidMats).
	lidY := chestTopY
	msrcpAddFrustum(lidMats.limestone, 0, lidY, 0, chestW+0.12, chestL+0.12, chestW+0.04, chestL+0.04, 0.13)
	// Bronze inscription fillet around lid edge.
	msrcpAddBox(lidMats.bronze, 0, lidY+0.065, 0, chestW+0.10, 0.020, chestL+0.10)
	effigyY := lidY + 0.13

	// Carved stone cushion beneath the knight's helm.
	msrcpAddFrustum(lidMats.limestone, 0, effigyY, -0.74, 0.42, 0.34, 0.36, 0.28, 0.075)
	// Visored knight helm with forged-iron visor band.
	msrcpAddSphere(lidMats.limestone, 0, effigyY+0.15, -0.74, 0.115, 0.115, 0.14, 12, 14)
	msrcpAddBox(lidMats.iron, 0, effigyY+0.175, -0.74, 0.19, 0.032, 0.12)
	msrcpAddBox(lidMats.obsidian, 0, effigyY+0.21, -0.73, 0.14, 0.018, 0.028) // visor slit

	// Sculpted plate armor torso, shoulder pauldrons, and surcoat waist.
	msrcpAddFrustum(lidMats.limestone, 0, effigyY, -0.30, 0.48, 0.56, 0.38, 0.48, 0.19)
	for _, sx := range []float64{-1, 1} {
		msrcpAddSphere(lidMats.limestone, sx*0.24, effigyY+0.12, -0.50, 0.095, 0.095, 0.12, 10, 12)
		// Armored upper arms & forearms folded inward to clasp the sword hilt.
		msrcpAddOrientedCylinder(lidMats.limestone,
			[3]float64{sx * 0.25, effigyY + 0.11, -0.46},
			[3]float64{sx * 0.24, effigyY + 0.10, -0.22}, 0.060, 0.052, 10, true)
		msrcpAddOrientedCylinder(lidMats.limestone,
			[3]float64{sx * 0.24, effigyY + 0.10, -0.22},
			[3]float64{sx * 0.06, effigyY + 0.195, -0.32}, 0.048, 0.042, 10, true)
		// Iron gauntlet cuff accent.
		msrcpAddSphere(lidMats.iron, sx*0.05, effigyY+0.20, -0.33, 0.042, 0.038, 0.048, 8, 10)
	}
	// Carved sword belt & bronze buckle.
	msrcpAddBox(lidMats.bronze, 0, effigyY+0.14, -0.04, 0.44, 0.05, 0.055)

	// Sculpted armored legs (thighs, knee poleyns, greaves, and sabatons).
	for _, sx := range []float64{-1, 1} {
		lx := sx * 0.125
		msrcpAddOrientedCylinder(lidMats.limestone,
			[3]float64{lx, effigyY + 0.085, -0.02},
			[3]float64{lx, effigyY + 0.075, 0.68}, 0.082, 0.058, 12, true)
		// Knee poleyn boss.
		msrcpAddSphere(lidMats.limestone, lx, effigyY+0.135, 0.34, 0.068, 0.055, 0.075, 8, 10)
		// Pointed armored sabatons resting against carved foot-rest hound/lion block.
		msrcpAddFrustum(lidMats.limestone, lx, effigyY+0.02, 0.72, 0.10, 0.14, 0.065, 0.08, 0.16)
	}
	// Carved heraldic footrest block at foot end.
	msrcpAddFrustum(lidMats.limestone, 0, effigyY, 0.84, 0.44, 0.20, 0.38, 0.14, 0.14)

	// Knight's two-handed iron broadsword clasped along the effigy centerline.
	msrcpAddBox(lidMats.iron, 0, effigyY+0.175, 0.18, 0.052, 0.024, 0.86)
	msrcpAddBox(lidMats.bronze, 0, effigyY+0.20, -0.25, 0.28, 0.034, 0.038)
	msrcpAddOrientedCylinder(lidMats.crimson, [3]float64{0, effigyY + 0.20, -0.26}, [3]float64{0, effigyY + 0.20, -0.44}, 0.020, 0.020, 8, true)
	msrcpAddSphere(lidMats.bronze, 0, effigyY+0.205, -0.46, 0.038, 0.032, 0.038, 8, 10)

	// 5. Four flanking forged-iron pricket candle spikes on the dais corners.
	candleCorners := [][2]float64{
		{-0.60, -1.04},
		{0.60, -1.04},
		{-0.60, 1.04},
		{0.60, 1.04},
	}
	for _, pos := range candleCorners {
		cx := pos[0] + rng.rangeF(-0.015, 0.015)
		cz := pos[1] + rng.rangeF(-0.015, 0.015)
		cy := 0.13
		stemH := 0.56 + rng.rangeF(-0.03, 0.03)
		// Tripod forged iron feet.
		for k := 0; k < 3; k++ {
			ang := float64(k) * 2 * math.Pi / 3.0
			msrcpAddOrientedCylinder(mats.iron,
				[3]float64{cx + math.Cos(ang)*0.095, cy, cz + math.Sin(ang)*0.095},
				[3]float64{cx, cy + 0.09, cz}, 0.014, 0.016, 6, true)
		}
		// Vertical iron stem with decorative knops, drip pan, and pricket spike.
		msrcpAddCylinder(mats.iron, cx, cy+0.06, cz, 0.018, 0.014, stemH, 10, true, true)
		msrcpAddSphere(mats.iron, cx, cy+0.06+stemH*0.5, cz, 0.034, 0.028, 0.034, 8, 10)
		msrcpAddCylinder(mats.iron, cx, cy+0.06+stemH, cz, 0.024, 0.072, 0.026, 12, true, true)
		// Iron pricket spike and ivory tallow candle.
		candleH := 0.14 + rng.rangeF(0.0, 0.08)
		msrcpAddCylinder(mats.linen, cx, cy+0.086+stemH, cz, 0.028, 0.024, candleH, 10, true, true)
		msrcpAddCylinder(mats.iron, cx, cy+0.086+stemH+candleH, cz, 0.006, 0.002, 0.024, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Nordic Runic Warrior Crypt Sarcophagus
// -----------------------------------------------------------------------------

func msrcpBuildNordic(mats, lidMats *msrcpMats, rng *msrcpRNG) {
	// 1. Rugged stepped granite burial dais with heavy corner blocks.
	msrcpAddFrustum(mats.granite, 0, 0.00, 0, 1.58, 2.58, 1.50, 2.50, 0.14)
	msrcpAddBox(mats.darkStone, 0, 0.155, 0, 1.42, 0.03, 2.42)
	msrcpAddFrustum(mats.granite, 0, 0.17, 0, 1.36, 2.34, 1.28, 2.26, 0.10)

	baseY := 0.27
	chestW := 0.98
	chestL := 2.04
	chestH := 0.62
	wallT := 0.12
	chestTopY := baseY + chestH

	// 2. Hollowed rugged granite draugr sarcophagus basin.
	msrcpAddBox(mats.granite, 0, baseY+0.06, 0, chestW, 0.12, chestL)
	msrcpAddBox(mats.granite, -(chestW-wallT)*0.5, baseY+0.12+(chestH-0.12)*0.5, 0, wallT, chestH-0.12, chestL)
	msrcpAddBox(mats.granite, (chestW-wallT)*0.5, baseY+0.12+(chestH-0.12)*0.5, 0, wallT, chestH-0.12, chestL)
	msrcpAddBox(mats.granite, 0, baseY+0.12+(chestH-0.12)*0.5, -(chestL-wallT)*0.5, chestW-2*wallT, chestH-0.12, wallT)
	msrcpAddBox(mats.granite, 0, baseY+0.12+(chestH-0.12)*0.5, (chestL-wallT)*0.5, chestW-2*wallT, chestH-0.12, wallT)

	// Heavy beveled stone base skirt & projecting top rim collar.
	msrcpAddFrustum(mats.darkStone, 0, baseY, 0, chestW+0.12, chestL+0.12, chestW+0.03, chestL+0.03, 0.08)
	msrcpAddFrustum(mats.granite, 0, chestTopY-0.07, 0, chestW+0.02, chestL+0.02, chestW+0.08, chestL+0.08, 0.07)

	// Bronze-inlaid geometric knotwork bands & recessed obsidian channels on all four sides.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (chestW*0.5 + 0.008)
		// Recessed dark obsidian frieze channels.
		msrcpAddBox(mats.obsidian, fx, baseY+0.47, 0, 0.020, 0.095, chestL-0.14)
		msrcpAddBox(mats.obsidian, fx, baseY+0.17, 0, 0.020, 0.095, chestL-0.14)
		// Bronze-inlaid horizontal rails & geometric interlocking step-knot teeth.
		for _, ry := range []float64{baseY + 0.51, baseY + 0.43, baseY + 0.21, baseY + 0.13} {
			msrcpAddBox(mats.bronze, fx+sx*0.008, ry, 0, 0.018, 0.020, chestL-0.12)
		}
		for i := 0; i < 11; i++ {
			z := -0.84 + float64(i)*0.168
			msrcpAddBox(mats.bronze, fx+sx*0.010, baseY+0.47, z, 0.018, 0.082, 0.024)
			msrcpAddBox(mats.bronze, fx+sx*0.010, baseY+0.17, z, 0.018, 0.082, 0.024)
			if i < 10 {
				zm := z + 0.084
				msrcpAddBoxRot(mats.bronze, fx+sx*0.010, baseY+0.47, zm, 0.016, 0.022, 0.11, 0.45, 0, 0)
				msrcpAddBoxRot(mats.bronze, fx+sx*0.010, baseY+0.17, zm, 0.016, 0.022, 0.11, -0.45, 0, 0)
			}
		}
		// Central granite relief buttresses with forged iron rivets.
		for _, bz := range []float64{-0.62, 0.0, 0.62} {
			msrcpAddBox(mats.darkStone, fx+sx*0.012, baseY+0.32, bz, 0.038, 0.20, 0.12)
			msrcpAddSphere(mats.iron, fx+sx*0.032, baseY+0.32, bz, 0.022, 0.022, 0.022, 6, 8)
		}
	}
	// End-face bronze knotwork bands.
	for _, sz := range []float64{-1, 1} {
		fz := sz * (chestL*0.5 + 0.008)
		msrcpAddBox(mats.obsidian, 0, baseY+0.32, fz, chestW-0.18, 0.22, 0.020)
		msrcpAddBox(mats.bronze, 0, baseY+0.42, fz+sz*0.008, chestW-0.14, 0.022, 0.018)
		msrcpAddBox(mats.bronze, 0, baseY+0.22, fz+sz*0.008, chestW-0.14, 0.022, 0.018)
		for _, bx := range []float64{-0.26, 0.0, 0.26} {
			msrcpAddBox(mats.bronze, bx, baseY+0.32, fz+sz*0.010, 0.026, 0.19, 0.018)
		}
	}

	// 3. Recessed burial interior (visible when -open > 0).
	msrcpBuildBurialInterior(mats, baseY+0.12, chestW-2*wallT, chestL-2*wallT, "nordic")

	// 4. Sculpted Gabled Granite Lid with Horned Helm & Round Shield Relief (built in lidMats).
	lidY := chestTopY
	msrcpAddFrustum(lidMats.granite, 0, lidY, 0, chestW+0.12, chestL+0.12, chestW+0.04, chestL+0.04, 0.11)
	// Pitched/faceted granite lid ridge.
	msrcpAddFrustum(lidMats.granite, 0, lidY+0.11, 0, chestW+0.02, chestL+0.02, 0.42, chestL-0.22, 0.11)
	topY := lidY + 0.22

	// Transverse bronze reinforcement straps & iron rivets across lid.
	for _, sz := range []float64{-0.82, -0.34, 0.36, 0.82} {
		msrcpAddBox(lidMats.bronze, 0, lidY+0.14, sz, chestW+0.09, 0.032, 0.065)
		for _, sx := range []float64{-1, 1} {
			msrcpAddSphere(lidMats.iron, sx*(chestW*0.5+0.04), lidY+0.155, sz, 0.020, 0.020, 0.020, 6, 8)
		}
	}
	// Central bronze runic spine ridge toward foot end.
	msrcpAddBox(lidMats.bronze, 0, topY+0.018, 0.54, 0.085, 0.038, 0.72)

	// Sculpted Horned Warrior Helm relief at head end.
	helmZ := -0.58
	msrcpAddSphere(lidMats.iron, 0, topY+0.075, helmZ, 0.155, 0.115, 0.165, 12, 16)
	msrcpAddCylinder(lidMats.bronze, 0, topY+0.02, helmZ, 0.162, 0.158, 0.036, 16, true, true)
	msrcpAddBox(lidMats.bronze, 0, topY+0.135, helmZ, 0.036, 0.095, 0.32)     // crest ridge
	msrcpAddBox(lidMats.bronze, 0, topY+0.06, helmZ+0.16, 0.038, 0.08, 0.045) // nasal guard
	// Sweeping curved segmented horns (linen-ivory bone + bronze base collars).
	for _, sx := range []float64{-1, 1} {
		p0 := [3]float64{sx * 0.14, topY + 0.075, helmZ}
		p1 := [3]float64{sx * 0.25, topY + 0.115, helmZ - 0.05}
		p2 := [3]float64{sx * 0.32, topY + 0.195, helmZ - 0.12}
		p3 := [3]float64{sx * 0.31, topY + 0.275, helmZ - 0.17}
		msrcpAddOrientedCylinder(lidMats.bronze, p0, [3]float64{sx * 0.175, topY + 0.088, helmZ - 0.015}, 0.036, 0.034, 10, true)
		msrcpAddOrientedCylinder(lidMats.linen, p0, p1, 0.032, 0.027, 10, true)
		msrcpAddOrientedCylinder(lidMats.linen, p1, p2, 0.027, 0.019, 10, true)
		msrcpAddOrientedCylinder(lidMats.linen, p2, p3, 0.019, 0.006, 10, true)
	}

	// Sculpted Round Nordic Shield relief at chest/center.
	shieldZ := 0.04
	msrcpAddCylinder(lidMats.darkStone, 0, topY, shieldZ, 0.28, 0.27, 0.042, 22, true, true)
	msrcpAddCylinder(lidMats.bronze, 0, topY+0.004, shieldZ, 0.295, 0.292, 0.032, 22, true, true)
	msrcpAddCylinder(lidMats.granite, 0, topY+0.012, shieldZ, 0.255, 0.250, 0.036, 22, true, true)
	// Radial bronze reinforcement spokes & central iron umbo boss.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 4.0
		msrcpAddBoxRot(lidMats.bronze, 0, topY+0.046, shieldZ, 0.50, 0.018, 0.024, 0, ang, 0)
	}
	msrcpAddSphere(lidMats.iron, 0, topY+0.055, shieldZ, 0.088, 0.068, 0.088, 10, 14)

	// 5. Flanking Runic Corner Stones (4 standing granite monoliths on dais corners).
	stoneCorners := [][2]float64{
		{-0.63, -1.04},
		{0.63, -1.04},
		{-0.63, 1.04},
		{0.63, 1.04},
	}
	for idx, pos := range stoneCorners {
		rx := pos[0] + rng.rangeF(-0.02, 0.02)
		rz := pos[1] + rng.rangeF(-0.02, 0.02)
		ry := 0.14
		h := 0.62 + rng.rangeF(-0.04, 0.07)
		// Tapered hewn granite runestone monolith with peaked cap.
		msrcpAddFrustum(mats.granite, rx, ry, rz, 0.22, 0.18, 0.16, 0.13, h*0.80)
		msrcpAddFrustum(mats.granite, rx, ry+h*0.80, rz, 0.16, 0.13, 0.05, 0.04, h*0.20)
		// Recessed obsidian rune tablet & bronze rune strokes on outward-facing side.
		outX := -1.0
		if pos[0] > 0 {
			outX = 1.0
		}
		faceX := rx + outX*0.095
		msrcpAddBox(mats.obsidian, faceX, ry+h*0.44, rz, 0.018, h*0.52, 0.10)
		// Angular bronze rune strokes (vertical stave + diagonal branches).
		msrcpAddBox(mats.bronze, faceX+outX*0.010, ry+h*0.44, rz, 0.014, h*0.42, 0.016)
		dir := 1.0
		if idx%2 == 1 {
			dir = -1.0
		}
		msrcpAddBoxRot(mats.bronze, faceX+outX*0.010, ry+h*0.52, rz+dir*0.022, 0.014, 0.016, 0.075, 0.55*dir, 0, 0)
		msrcpAddBoxRot(mats.bronze, faceX+outX*0.010, ry+h*0.36, rz-dir*0.022, 0.014, 0.016, 0.075, -0.55*dir, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

func msrcpAddBox(m *msrcpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	msrcpAddBoxRot(m, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func msrcpAddBoxRot(m *msrcpSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n [3]float64
		v [4][3]float64
		u [4][2]float64
	}
	faces := []face{
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
	}
	for _, f := range faces {
		nx, ny, nz := msrcpRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := msrcpRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rx, ry, rz)
			idx[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, f.u[i][0], f.u[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func msrcpAddOrientedBox(m *msrcpSubmesh, p0, p1 [3]float64, thickX, thickY float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := msrcpOrthoBasis(ax, ay, az)
	hx, hy, hz := thickX*0.5, thickY*0.5, length*0.5
	cx, cy, cz := 0.5*(p0[0]+p1[0]), 0.5*(p0[1]+p1[1]), 0.5*(p0[2]+p1[2])

	toWorld := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + u[0]*lx + v[0]*ly + ax*lz,
			cy + u[1]*lx + v[1]*ly + ay*lz,
			cz + u[2]*lx + v[2]*ly + az*lz
	}
	nWorld := func(lx, ly, lz float64) (float64, float64, float64) {
		return u[0]*lx + v[0]*ly + ax*lz,
			u[1]*lx + v[1]*ly + ay*lz,
			u[2]*lx + v[2]*ly + az*lz
	}

	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []face{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := nWorld(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := toWorld(f.v[i][0], f.v[i][1], f.v[i][2])
			idx[i] = m.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func msrcpAddFrustum(m *msrcpSubmesh, cx, y0, cz, botW, botD, topW, topD, h float64) {
	y1 := y0 + h
	bw, bd := botW*0.5, botD*0.5
	tw, td := topW*0.5, topD*0.5

	b := [4][3]float64{
		{cx - bw, y0, cz + bd},
		{cx + bw, y0, cz + bd},
		{cx + bw, y0, cz - bd},
		{cx - bw, y0, cz - bd},
	}
	t := [4][3]float64{
		{cx - tw, y1, cz + td},
		{cx + tw, y1, cz + td},
		{cx + tw, y1, cz - td},
		{cx - tw, y1, cz - td},
	}

	// Four side quads.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		p0, p1, p2, p3 := b[i], b[j], t[j], t[i]
		nx, ny, nz := msrcpQuadNormal(p0, p1, p2)
		i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
		i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
		i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
		m.addQuad(i0, i1, i2, i3)
	}
	// Top face (+Y).
	t0 := m.addVertex(t[0][0], t[0][1], t[0][2], 0, 1, 0, 0, 0)
	t1 := m.addVertex(t[1][0], t[1][1], t[1][2], 0, 1, 0, 1, 0)
	t2 := m.addVertex(t[2][0], t[2][1], t[2][2], 0, 1, 0, 1, 1)
	t3 := m.addVertex(t[3][0], t[3][1], t[3][2], 0, 1, 0, 0, 1)
	m.addQuad(t0, t1, t2, t3)
	// Bottom face (-Y).
	b0 := m.addVertex(b[3][0], b[3][1], b[3][2], 0, -1, 0, 0, 0)
	b1 := m.addVertex(b[2][0], b[2][1], b[2][2], 0, -1, 0, 1, 0)
	b2 := m.addVertex(b[1][0], b[1][1], b[1][2], 0, -1, 0, 1, 1)
	b3 := m.addVertex(b[0][0], b[0][1], b[0][2], 0, -1, 0, 0, 1)
	m.addQuad(b0, b1, b2, b3)
}

func msrcpAddExtrudedPoly(m *msrcpSubmesh, pts [][2]float64, y0, y1 float64) {
	n := len(pts)
	if n < 3 {
		return
	}
	var cx, cz float64
	for _, p := range pts {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)

	// Side walls.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := [3]float64{pts[i][0], y0, pts[i][1]}
		p1 := [3]float64{pts[j][0], y0, pts[j][1]}
		p2 := [3]float64{pts[j][0], y1, pts[j][1]}
		p3 := [3]float64{pts[i][0], y1, pts[i][1]}
		nx, ny, nz := msrcpQuadNormal(p0, p1, p2)
		// Ensure normal points outward from centroid.
		mx, mz := 0.5*(p0[0]+p1[0])-cx, 0.5*(p0[2]+p1[2])-cz
		if nx*mx+nz*mz < 0 {
			nx, ny, nz = -nx, -ny, -nz
			i0 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 0, 0)
			i1 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 1, 0)
			i2 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 1, 1)
			i3 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 0, 1)
			m.addQuad(i0, i1, i2, i3)
		} else {
			i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
			i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
			i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
			i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
			m.addQuad(i0, i1, i2, i3)
		}
	}

	// Top cap (+Y) and bottom cap (-Y) using centroid fan (valid for convex polygons).
	topCenter := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botCenter := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		ti := m.addVertex(pts[i][0], y1, pts[i][1], 0, 1, 0, 0.5+pts[i][0], 0.5+pts[i][1])
		tj := m.addVertex(pts[j][0], y1, pts[j][1], 0, 1, 0, 0.5+pts[j][0], 0.5+pts[j][1])
		// Check winding for +Y.
		ax, az := pts[i][0]-cx, pts[i][1]-cz
		bx, bz := pts[j][0]-cx, pts[j][1]-cz
		crossY := az*bx - ax*bz
		if crossY >= 0 {
			m.addTri(topCenter, ti, tj)
		} else {
			m.addTri(topCenter, tj, ti)
		}

		bi := m.addVertex(pts[i][0], y0, pts[i][1], 0, -1, 0, 0.5+pts[i][0], 0.5+pts[i][1])
		bj := m.addVertex(pts[j][0], y0, pts[j][1], 0, -1, 0, 0.5+pts[j][0], 0.5+pts[j][1])
		if crossY >= 0 {
			m.addTri(botCenter, bj, bi)
		} else {
			m.addTri(botCenter, bi, bj)
		}
	}
}

func msrcpAddHollowPolyWalls(m *msrcpSubmesh, outer, inner [][2]float64, y0, y1 float64) {
	n := len(outer)
	if n < 3 || len(inner) != n {
		return
	}
	var cx, cz float64
	for _, p := range outer {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// Outer wall (outward normal).
		op0 := [3]float64{outer[i][0], y0, outer[i][1]}
		op1 := [3]float64{outer[j][0], y0, outer[j][1]}
		op2 := [3]float64{outer[j][0], y1, outer[j][1]}
		op3 := [3]float64{outer[i][0], y1, outer[i][1]}
		onx, ony, onz := msrcpQuadNormal(op0, op1, op2)
		if onx*(0.5*(op0[0]+op1[0])-cx)+onz*(0.5*(op0[2]+op1[2])-cz) < 0 {
			onx, ony, onz = -onx, -ony, -onz
			a := m.addVertex(op1[0], op1[1], op1[2], onx, ony, onz, 0, 0)
			b := m.addVertex(op0[0], op0[1], op0[2], onx, ony, onz, 1, 0)
			c := m.addVertex(op3[0], op3[1], op3[2], onx, ony, onz, 1, 1)
			d := m.addVertex(op2[0], op2[1], op2[2], onx, ony, onz, 0, 1)
			m.addQuad(a, b, c, d)
		} else {
			a := m.addVertex(op0[0], op0[1], op0[2], onx, ony, onz, 0, 0)
			b := m.addVertex(op1[0], op1[1], op1[2], onx, ony, onz, 1, 0)
			c := m.addVertex(op2[0], op2[1], op2[2], onx, ony, onz, 1, 1)
			d := m.addVertex(op3[0], op3[1], op3[2], onx, ony, onz, 0, 1)
			m.addQuad(a, b, c, d)
		}

		// Inner wall (inward normal pointing toward center).
		ip0 := [3]float64{inner[i][0], y0, inner[i][1]}
		ip1 := [3]float64{inner[j][0], y0, inner[j][1]}
		ip2 := [3]float64{inner[j][0], y1, inner[j][1]}
		ip3 := [3]float64{inner[i][0], y1, inner[i][1]}
		inx, iny, inz := msrcpQuadNormal(ip0, ip1, ip2)
		if inx*(0.5*(ip0[0]+ip1[0])-cx)+inz*(0.5*(ip0[2]+ip1[2])-cz) > 0 {
			inx, iny, inz = -inx, -iny, -inz
			a := m.addVertex(ip1[0], ip1[1], ip1[2], inx, iny, inz, 0, 0)
			b := m.addVertex(ip0[0], ip0[1], ip0[2], inx, iny, inz, 1, 0)
			c := m.addVertex(ip3[0], ip3[1], ip3[2], inx, iny, inz, 1, 1)
			d := m.addVertex(ip2[0], ip2[1], ip2[2], inx, iny, inz, 0, 1)
			m.addQuad(a, b, c, d)
		} else {
			a := m.addVertex(ip0[0], ip0[1], ip0[2], inx, iny, inz, 0, 0)
			b := m.addVertex(ip1[0], ip1[1], ip1[2], inx, iny, inz, 1, 0)
			c := m.addVertex(ip2[0], ip2[1], ip2[2], inx, iny, inz, 1, 1)
			d := m.addVertex(ip3[0], ip3[1], ip3[2], inx, iny, inz, 0, 1)
			m.addQuad(a, b, c, d)
		}

		// Top rim ring quad (+Y).
		t0 := m.addVertex(outer[i][0], y1, outer[i][1], 0, 1, 0, 0, 0)
		t1 := m.addVertex(outer[j][0], y1, outer[j][1], 0, 1, 0, 1, 0)
		t2 := m.addVertex(inner[j][0], y1, inner[j][1], 0, 1, 0, 1, 1)
		t3 := m.addVertex(inner[i][0], y1, inner[i][1], 0, 1, 0, 0, 1)
		ax, az := outer[j][0]-outer[i][0], outer[j][1]-outer[i][1]
		bx, bz := inner[i][0]-outer[i][0], inner[i][1]-outer[i][1]
		if az*bx-ax*bz >= 0 {
			m.addQuad(t0, t1, t2, t3)
		} else {
			m.addQuad(t3, t2, t1, t0)
		}
	}
}

func msrcpAddCylinder(m *msrcpSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	y1 := y0 + h
	slopeY := (rBot - rTop) / math.Max(h, 1e-6)

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i0 := m.addVertex(cx+c0*rBot, y0, cz+s0*rBot, c0, slopeY, s0, u0, 0)
		i1 := m.addVertex(cx+c1*rBot, y0, cz+s1*rBot, c1, slopeY, s1, u1, 0)
		i2 := m.addVertex(cx+c1*rTop, y1, cz+s1*rTop, c1, slopeY, s1, u1, 1)
		i3 := m.addVertex(cx+c0*rTop, y1, cz+s0*rTop, c0, slopeY, s0, u0, 1)
		m.addQuad(i0, i3, i2, i1)
	}
	if capTop && rTop > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			v0 := m.addVertex(cx+math.Cos(a0)*rTop, y1, cz+math.Sin(a0)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(cx+math.Cos(a1)*rTop, y1, cz+math.Sin(a1)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(center, v1, v0)
		}
	}
	if capBot && rBot > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			v0 := m.addVertex(cx+math.Cos(a0)*rBot, y0, cz+math.Sin(a0)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(cx+math.Cos(a1)*rBot, y0, cz+math.Sin(a1)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(center, v0, v1)
		}
	}
}

func msrcpAddOrientedCylinder(m *msrcpSubmesh, p0, p1 [3]float64, rBot, rTop float64, segs int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := msrcpOrthoBasis(ax, ay, az)
	slope := (rBot - rTop) / length

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rx0, ry0, rz0 := u[0]*c0+v[0]*s0, u[1]*c0+v[1]*s0, u[2]*c0+v[2]*s0
		rx1, ry1, rz1 := u[0]*c1+v[0]*s1, u[1]*c1+v[1]*s1, u[2]*c1+v[2]*s1
		nx0, ny0, nz0 := rx0+ax*slope, ry0+ay*slope, rz0+az*slope
		nx1, ny1, nz1 := rx1+ax*slope, ry1+ay*slope, rz1+az*slope

		i0 := m.addVertex(p0[0]+rx0*rBot, p0[1]+ry0*rBot, p0[2]+rz0*rBot, nx0, ny0, nz0, u0, 0)
		i1 := m.addVertex(p0[0]+rx1*rBot, p0[1]+ry1*rBot, p0[2]+rz1*rBot, nx1, ny1, nz1, u1, 0)
		i2 := m.addVertex(p1[0]+rx1*rTop, p1[1]+ry1*rTop, p1[2]+rz1*rTop, nx1, ny1, nz1, u1, 1)
		i3 := m.addVertex(p1[0]+rx0*rTop, p1[1]+ry0*rTop, p1[2]+rz0*rTop, nx0, ny0, nz0, u0, 1)
		m.addQuad(i0, i1, i2, i3)
	}
	if capEnds {
		if rTop > 1e-6 {
			cIdx := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
			for i := 0; i < segs; i++ {
				a0 := float64(i) / float64(segs) * 2 * math.Pi
				a1 := float64(i+1) / float64(segs) * 2 * math.Pi
				c0, s0 := math.Cos(a0), math.Sin(a0)
				c1, s1 := math.Cos(a1), math.Sin(a1)
				v0 := m.addVertex(p1[0]+(u[0]*c0+v[0]*s0)*rTop, p1[1]+(u[1]*c0+v[1]*s0)*rTop, p1[2]+(u[2]*c0+v[2]*s0)*rTop, ax, ay, az, 0.5+0.5*c0, 0.5+0.5*s0)
				v1 := m.addVertex(p1[0]+(u[0]*c1+v[0]*s1)*rTop, p1[1]+(u[1]*c1+v[1]*s1)*rTop, p1[2]+(u[2]*c1+v[2]*s1)*rTop, ax, ay, az, 0.5+0.5*c1, 0.5+0.5*s1)
				m.addTri(cIdx, v0, v1)
			}
		}
		if rBot > 1e-6 {
			cIdx := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
			for i := 0; i < segs; i++ {
				a0 := float64(i) / float64(segs) * 2 * math.Pi
				a1 := float64(i+1) / float64(segs) * 2 * math.Pi
				c0, s0 := math.Cos(a0), math.Sin(a0)
				c1, s1 := math.Cos(a1), math.Sin(a1)
				v0 := m.addVertex(p0[0]+(u[0]*c0+v[0]*s0)*rBot, p0[1]+(u[1]*c0+v[1]*s0)*rBot, p0[2]+(u[2]*c0+v[2]*s0)*rBot, -ax, -ay, -az, 0.5+0.5*c0, 0.5+0.5*s0)
				v1 := m.addVertex(p0[0]+(u[0]*c1+v[0]*s1)*rBot, p0[1]+(u[1]*c1+v[1]*s1)*rBot, p0[2]+(u[2]*c1+v[2]*s1)*rBot, -ax, -ay, -az, 0.5+0.5*c1, 0.5+0.5*s1)
				m.addTri(cIdx, v1, v0)
			}
		}
	}
}

func msrcpAddSphere(m *msrcpSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 3 {
		segs = 3
	}
	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			dx := sinP * cosT
			dy := cosP
			dz := sinP * sinT
			nx := dx / math.Max(rx, 1e-6)
			ny := dy / math.Max(ry, 1e-6)
			nz := dz / math.Max(rz, 1e-6)
			m.addVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride + 1
			i3 := i0 + stride
			m.addQuad(i0, i1, i2, i3)
		}
	}
}

func msrcpQuadNormal(p0, p1, p2 [3]float64) (float64, float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	return msrcpNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func msrcpOrthoBasis(ax, ay, az float64) (u, v [3]float64) {
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := msrcpNormalize3(ry*az-rz*ay, rz*ax-rx*az, rx*ay-ry*ax)
	vx, vy, vz := msrcpNormalize3(ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func msrcpRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func msrcpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msrcpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msrcpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msrcpCleanZero(v[0]), msrcpCleanZero(v[1]), msrcpCleanZero(v[2])}
}

// -----------------------------------------------------------------------------
// GLB Export
// -----------------------------------------------------------------------------

func msrcpWriteGLB(outPath string, opts msrcpOptions) (msrcpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msrcpReport{}, errors.New("gen mesh sarcophagus: output path is required")
	}

	built, rep, err := msrcpBuild(opts)
	if err != nil {
		return msrcpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msrcpReport{}, fmt.Errorf("gen mesh sarcophagus: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msrcpReport{}, fmt.Errorf("gen mesh sarcophagus: mkdir: %w", err)
	}
	if err := msrcpWriteFileAtomic(outPath, glbBytes); err != nil {
		return msrcpReport{}, fmt.Errorf("gen mesh sarcophagus: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msrcpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsarcophagus-*.tmp")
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
