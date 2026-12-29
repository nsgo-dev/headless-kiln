package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mvndDefaultStyle     = "drink"
	mvndDefaultWidth     = 1.05
	mvndDefaultDepth     = 0.78
	mvndDefaultHeight    = 1.85
	mvndDefaultLit       = true
	mvndDefaultStocked   = true
	mvndDefaultBodyColor = "#d9362e"
	mvndDefaultTrimColor = "#242830"
	mvndDefaultGlowColor = "#66e8ff"
	mvndDefaultSeed      = int64(1)

	mvndEmissiveStrength = 2.2
)

// MeshVendingOptions configures BuildMeshVending and WriteMeshVendingGLB.
type MeshVendingOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Lit       bool
	Stocked   bool
	BodyColor string
	TrimColor string
	GlowColor string
	Seed      int64
}

// DefaultMeshVendingOptions returns the default vending machine and kiosk generator options.
func DefaultMeshVendingOptions() MeshVendingOptions {
	return MeshVendingOptions{
		Style:     mvndDefaultStyle,
		Width:     mvndDefaultWidth,
		Depth:     mvndDefaultDepth,
		Height:    mvndDefaultHeight,
		Lit:       mvndDefaultLit,
		Stocked:   mvndDefaultStocked,
		BodyColor: mvndDefaultBodyColor,
		TrimColor: mvndDefaultTrimColor,
		GlowColor: mvndDefaultGlowColor,
		Seed:      mvndDefaultSeed,
	}
}

// MeshVendingReport summarizes a BuildMeshVending or WriteMeshVendingGLB run.
type MeshVendingReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Stocked   bool       `json:"stocked"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mvndNormalizedOpts struct {
	style     string
	width     float64
	depth     float64
	height    float64
	lit       bool
	stocked   bool
	bodyColor [3]float64
	trimColor [3]float64
	glowColor [3]float64
	seed      int64
}

func mvndNormalizeOptions(opts MeshVendingOptions) (mvndNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mvndDefaultStyle
	}
	switch style {
	case "drink", "snack", "retro", "kiosk", "scifi":
	default:
		return mvndNormalizedOpts{}, fmt.Errorf("gen mesh vending: unsupported style %q (want drink, snack, retro, kiosk, or scifi)", opts.Style)
	}

	if !mvndIsFinite(opts.Width) || opts.Width <= 0 {
		return mvndNormalizedOpts{}, fmt.Errorf("gen mesh vending: width must be finite and > 0, got %v", opts.Width)
	}
	if !mvndIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mvndNormalizedOpts{}, fmt.Errorf("gen mesh vending: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mvndIsFinite(opts.Height) || opts.Height <= 0 {
		return mvndNormalizedOpts{}, fmt.Errorf("gen mesh vending: height must be finite and > 0, got %v", opts.Height)
	}

	rawBody := strings.TrimSpace(opts.BodyColor)
	if rawBody == "" {
		rawBody = mvndDefaultBodyColor
	}
	bodyColor, err := mvndParseHexRGBLinear(rawBody)
	if err != nil {
		return mvndNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = mvndDefaultTrimColor
	}
	trimColor, err := mvndParseHexRGBLinear(rawTrim)
	if err != nil {
		return mvndNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawGlow := strings.TrimSpace(opts.GlowColor)
	if rawGlow == "" {
		rawGlow = mvndDefaultGlowColor
	}
	glowColor, err := mvndParseHexRGBLinear(rawGlow)
	if err != nil {
		return mvndNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mvndNormalizedOpts{
		style:     style,
		width:     opts.Width,
		depth:     opts.Depth,
		height:    opts.Height,
		lit:       opts.Lit,
		stocked:   opts.Stocked,
		bodyColor: bodyColor,
		trimColor: trimColor,
		glowColor: glowColor,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshVending constructs a deterministic procedural vending machine or kiosk model.
func BuildMeshVending(opts MeshVendingOptions) (*scenemodel.Built, MeshVendingReport, error) {
	cfg, err := mvndNormalizeOptions(opts)
	if err != nil {
		return nil, MeshVendingReport{}, err
	}

	body := &mvndSubmesh{}
	trim := &mvndSubmesh{}
	glow := &mvndSubmesh{}
	items := &mvndSubmesh{}

	switch cfg.style {
	case "drink":
		mvndBuildDrink(cfg, body, trim, glow, items)
	case "snack":
		mvndBuildSnack(cfg, body, trim, glow, items)
	case "retro":
		mvndBuildRetro(cfg, body, trim, glow)
	case "kiosk":
		mvndBuildKiosk(cfg, body, trim, glow)
	case "scifi":
		mvndBuildSciFi(cfg, body, trim, glow)
	}

	bodyRough, bodyMetal := float32(0.38), float32(0.15)
	trimRough, trimMetal := float32(0.36), float32(0.72)
	switch cfg.style {
	case "retro":
		bodyRough, bodyMetal = 0.24, 0.12
		trimRough, trimMetal = 0.18, 0.88
	case "kiosk":
		bodyRough, bodyMetal = 0.45, 0.30
		trimRough, trimMetal = 0.34, 0.74
	case "scifi":
		bodyRough, bodyMetal = 0.42, 0.55
		trimRough, trimMetal = 0.30, 0.82
	}

	bodyMat := scenemodel.Material{
		Name: "vending_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1.0,
		},
		Roughness: bodyRough,
		Metallic:  bodyMetal,
	}

	trimMat := scenemodel.Material{
		Name: "vending_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: trimRough,
		Metallic:  trimMetal,
	}

	var glowMat scenemodel.Material
	if cfg.lit {
		glowMat = scenemodel.Material{
			Name: "vending_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 1.0,
			},
			Roughness: 0.14,
			Metallic:  0.05,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0] * mvndEmissiveStrength),
				Y: float32(cfg.glowColor[1] * mvndEmissiveStrength),
				Z: float32(cfg.glowColor[2] * mvndEmissiveStrength),
			},
		}
	} else {
		glowMat = scenemodel.Material{
			Name: "vending_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]*0.06 + 0.02),
				Y: float32(cfg.glowColor[1]*0.06 + 0.02),
				Z: float32(cfg.glowColor[2]*0.06 + 0.02),
				W: 1.0,
			},
			Roughness: 0.18,
			Metallic:  0.10,
		}
	}

	itemsRough, itemsMetal := float32(0.30), float32(0.45)
	itemsBase := math3d.Vec4{X: 0.78, Y: 0.76, Z: 0.72, W: 1.0}
	if cfg.style == "snack" {
		itemsRough, itemsMetal = 0.50, 0.05
		itemsBase = math3d.Vec4{X: 0.80, Y: 0.56, Z: 0.22, W: 1.0}
	}
	itemsMat := scenemodel.Material{
		Name:      "vending_items",
		BaseColor: itemsBase,
		Roughness: itemsRough,
		Metallic:  itemsMetal,
	}

	type mvndEntry struct {
		sub *mvndSubmesh
		mat scenemodel.Material
	}
	entries := []mvndEntry{
		{body, bodyMat},
		{trim, trimMat},
		{glow, glowMat},
		{items, itemsMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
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
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("vending_machine")
	if err := root.AddChild(node); err != nil {
		return nil, MeshVendingReport{}, fmt.Errorf("gen mesh vending: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"vending_machine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "vending_machine",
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

	rep := MeshVendingReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Lit:       cfg.lit,
		Stocked:   cfg.stocked,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mvndCleanVec3(bMin),
		BoundsMax: mvndCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshVendingGLB generates a procedural vending machine or kiosk and writes it atomically to outPath.
func WriteMeshVendingGLB(outPath string, opts MeshVendingOptions) (MeshVendingReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshVendingReport{}, errors.New("gen mesh vending: output path is required")
	}

	built, rep, err := BuildMeshVending(opts)
	if err != nil {
		return MeshVendingReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshVendingReport{}, fmt.Errorf("gen mesh vending: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshVendingReport{}, fmt.Errorf("gen mesh vending: mkdir: %w", err)
	}
	if err := mvndWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshVendingReport{}, fmt.Errorf("gen mesh vending: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mvndSubmesh accumulates indexed triangles with outward unit normals and clean UVs.
type mvndSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mvndSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mvndSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mvndSubmesh) AddFlatQuad(
	ax, ay, az, au, av float64,
	bx, by, bz, bu, bv float64,
	cx, cy, cz, cu, cv float64,
	dx, dy, dz, du, dv float64,
) {
	nx, ny, nz := mvndTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// addBox emits a closed axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1]
// with outward normals and [0,1]^2 UVs on every face (front +Z has (0,0)-(1,1)).
func (m *mvndSubmesh) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	// +Z front (clean [0,1]^2 UV for display/marquee decals)
	m.AddFlatQuad(
		x0, y0, z1, 0, 0,
		x1, y0, z1, 1, 0,
		x1, y1, z1, 1, 1,
		x0, y1, z1, 0, 1,
	)
	// -Z back
	m.AddFlatQuad(
		x1, y0, z0, 0, 0,
		x0, y0, z0, 1, 0,
		x0, y1, z0, 1, 1,
		x1, y1, z0, 0, 1,
	)
	// +X right
	m.AddFlatQuad(
		x1, y0, z1, 0, 0,
		x1, y0, z0, 1, 0,
		x1, y1, z0, 1, 1,
		x1, y1, z1, 0, 1,
	)
	// -X left
	m.AddFlatQuad(
		x0, y0, z0, 0, 0,
		x0, y0, z1, 1, 0,
		x0, y1, z1, 1, 1,
		x0, y1, z0, 0, 1,
	)
	// +Y top
	m.AddFlatQuad(
		x0, y1, z1, 0, 0,
		x1, y1, z1, 1, 0,
		x1, y1, z0, 1, 1,
		x0, y1, z0, 0, 1,
	)
	// -Y bottom
	m.AddFlatQuad(
		x0, y0, z0, 0, 0,
		x1, y0, z0, 1, 0,
		x1, y0, z1, 1, 1,
		x0, y0, z1, 0, 1,
	)
}

// addSlopedSlab emits a closed 6-face prism spanning [x0,x1] in X, with front face
// tilting from (y0, zBotFront) to (y1, zTopFront) and thickness thick along -Z.
// Front face gets clean [0,1]^2 UVs.
func (m *mvndSubmesh) AddSlopedSlab(x0, x1, y0, y1, zBotFront, zTopFront, thick float64) {
	if x1 <= x0 || y1 <= y0 || thick <= 0 {
		return
	}
	zBotBack := zBotFront - thick
	zTopBack := zTopFront - thick

	// Front (+Z tilted)
	m.AddFlatQuad(
		x0, y0, zBotFront, 0, 0,
		x1, y0, zBotFront, 1, 0,
		x1, y1, zTopFront, 1, 1,
		x0, y1, zTopFront, 0, 1,
	)
	// Back (-Z tilted)
	m.AddFlatQuad(
		x1, y0, zBotBack, 0, 0,
		x0, y0, zBotBack, 1, 0,
		x0, y1, zTopBack, 1, 1,
		x1, y1, zTopBack, 0, 1,
	)
	// Right (+X)
	m.AddFlatQuad(
		x1, y0, zBotFront, 0, 0,
		x1, y0, zBotBack, 1, 0,
		x1, y1, zTopBack, 1, 1,
		x1, y1, zTopFront, 0, 1,
	)
	// Left (-X)
	m.AddFlatQuad(
		x0, y0, zBotBack, 0, 0,
		x0, y0, zBotFront, 1, 0,
		x0, y1, zTopFront, 1, 1,
		x0, y1, zTopBack, 0, 1,
	)
	// Top (+Y)
	m.AddFlatQuad(
		x0, y1, zTopFront, 0, 0,
		x1, y1, zTopFront, 1, 0,
		x1, y1, zTopBack, 1, 1,
		x0, y1, zTopBack, 0, 1,
	)
	// Bottom (-Y)
	m.AddFlatQuad(
		x0, y0, zBotBack, 0, 0,
		x1, y0, zBotBack, 1, 0,
		x1, y0, zBotFront, 1, 1,
		x0, y0, zBotFront, 0, 1,
	)
}

// addCylinderY emits a closed vertical cylinder centered at (cx, cz) from y0 to y1.
func (m *mvndSubmesh) AddCylinderY(cx, cz, y0, y1, radius float64, segs int) {
	if radius <= 0 || y1 <= y0 || segs < 3 {
		return
	}
	baseStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		nx := math.Cos(ang)
		nz := math.Sin(ang)
		px := cx + radius*nx
		pz := cz + radius*nz
		m.AddVertex(px, y0, pz, nx, 0, nz, u, 0)
		m.AddVertex(px, y1, pz, nx, 0, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseStart + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Outward winding when angle increases from +X toward +Z: (i0, i1, i2) -> check cross product:
		// v0=(cos a, y0, sin a), v1=(cos a, y1, sin a), v2=(cos b, y0, sin b)
		// (v1-v0)=(0, h, 0), (v2-v0)=(-sin a * da, 0, cos a * da)
		// cross = (h*cos a*da, 0, h*sin a*da) = outward!
		m.AddTri(i0, i1, i2)
		m.AddTri(i2, i1, i3)
	}

	// Top cap (+Y)
	topCenter := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	topRing := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(cx+radius*ca, y1, cz+radius*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		// Looking from +Y down, +X to +Z is clockwise, so reverse for CCW outward +Y:
		m.AddTri(topCenter, topRing+uint32(i+1), topRing+uint32(i))
	}

	// Bottom cap (-Y)
	botCenter := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	botRing := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(cx+radius*ca, y0, cz+radius*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(botCenter, botRing+uint32(i), botRing+uint32(i+1))
	}
}

// addExtrudedPolyY extrudes a 2D convex polygon in the XZ plane (given in CCW order
// when viewed from +Y, i.e., (x, z) with positive signed area in X-(-Z)) from y0 to y1.
func (m *mvndSubmesh) addExtrudedPolyY(pts [][2]float64, y0, y1 float64) {
	n := len(pts)
	if n < 3 || y1 <= y0 {
		return
	}
	// Compute centroid for caps and bounds for UV.
	var cx, cz float64
	minX, maxX := pts[0][0], pts[0][0]
	minZ, maxZ := pts[0][1], pts[0][1]
	for _, p := range pts {
		cx += p[0]
		cz += p[1]
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minZ {
			minZ = p[1]
		}
		if p[1] > maxZ {
			maxZ = p[1]
		}
	}
	cx /= float64(n)
	cz /= float64(n)
	spanX := math.Max(maxX-minX, 1e-6)
	spanZ := math.Max(maxZ-minZ, 1e-6)

	// Side walls.
	for i := 0; i < n; i++ {
		a := pts[i]
		b := pts[(i+1)%n]
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		m.AddFlatQuad(
			a[0], y0, a[1], u0, 0,
			b[0], y0, b[1], u1, 0,
			b[0], y1, b[1], u1, 1,
			a[0], y1, a[1], u0, 1,
		)
	}

	// Top cap (+Y).
	tc := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	tr := uint32(len(m.positions))
	for _, p := range pts {
		m.AddVertex(p[0], y1, p[1], 0, 1, 0, (p[0]-minX)/spanX, (p[1]-minZ)/spanZ)
	}
	for i := 0; i < n; i++ {
		m.AddTri(tc, tr+uint32(i), tr+uint32((i+1)%n))
	}

	// Bottom cap (-Y).
	bc := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	br := uint32(len(m.positions))
	for _, p := range pts {
		m.AddVertex(p[0], y0, p[1], 0, -1, 0, (p[0]-minX)/spanX, (p[1]-minZ)/spanZ)
	}
	for i := 0; i < n; i++ {
		m.AddTri(bc, br+uint32((i+1)%n), br+uint32(i))
	}
}

// mvndRoundedRectXZ returns a CCW (viewed from +Y, outward normal) rounded rectangle in XZ.
func mvndRoundedRectXZ(halfW, halfD, radius float64, cornerSegs int) [][2]float64 {
	r := math.Min(radius, math.Min(halfW*0.45, halfD*0.45))
	if r <= 1e-5 || cornerSegs < 1 {
		// CCW from +Y: (+W,+D) -> (+W,-D) -> (-W,-D) -> (-W,+D)
		return [][2]float64{
			{halfW, halfD},
			{halfW, -halfD},
			{-halfW, -halfD},
			{-halfW, halfD},
		}
	}
	type corner struct {
		cx, cz float64
		a0, a1 float64
	}
	// In XZ plane viewed from +Y, +X is right and -Z is up (so +Z is down).
	// Standard trig angle theta with x = cx + r*cos(theta), z = cz - r*sin(theta)
	// sweeps CCW when theta increases!
	corners := []corner{
		{halfW - r, halfD - r, -math.Pi / 2, 0},
		{halfW - r, -halfD + r, 0, math.Pi / 2},
		{-halfW + r, -halfD + r, math.Pi / 2, math.Pi},
		{-halfW + r, halfD - r, math.Pi, 3 * math.Pi / 2},
	}
	pts := make([][2]float64, 0, 4*(cornerSegs+1))
	for _, c := range corners {
		for i := 0; i <= cornerSegs; i++ {
			t := float64(i) / float64(cornerSegs)
			ang := c.a0 + t*(c.a1-c.a0)
			pts = append(pts, [2]float64{c.cx + r*math.Cos(ang), c.cz - r*math.Sin(ang)})
		}
	}
	return pts
}

// mvndChamferedRectXZ returns a CCW octagon-chamfered rectangle in XZ.
func mvndChamferedRectXZ(halfW, halfD, frontChamfer, backChamfer float64) [][2]float64 {
	fc := math.Min(frontChamfer, math.Min(halfW*0.45, halfD*0.45))
	bc := math.Min(backChamfer, math.Min(halfW*0.45, halfD*0.45))
	return [][2]float64{
		{halfW - fc, halfD},
		{halfW, halfD - fc},
		{halfW, -halfD + bc},
		{halfW - bc, -halfD},
		{-halfW + bc, -halfD},
		{-halfW, -halfD + bc},
		{-halfW, halfD - fc},
		{-halfW + fc, halfD},
	}
}

// mvndAddFeet adds 4 grounded leveling feet from Y = 0 to footH.
func mvndAddFeet(trim *mvndSubmesh, halfW, halfD, footH float64) {
	footR := math.Min(halfW, halfD) * 0.12
	insetX := halfW - footR*1.4
	insetZ := halfD - footR*1.4
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			trim.AddCylinderY(sx*insetX, sz*insetZ, 0, footH, footR, 10)
		}
	}
}

// mvndAddRecessedFrame adds a 4-sided raised bezel frame around [x0,x1] x [y0,y1] at Z in [zBack, zFront].
func mvndAddRecessedFrame(m *mvndSubmesh, x0, y0, x1, y1, zBack, zFront, border float64) {
	// Top bar
	m.AddBox(x0, y1-border, zBack, x1, y1, zFront)
	// Bottom bar
	m.AddBox(x0, y0, zBack, x1, y0+border, zFront)
	// Left bar
	m.AddBox(x0, y0+border, zBack, x0+border, y1-border, zFront)
	// Right bar
	m.AddBox(x1-border, y0+border, zBack, x1, y1-border, zFront)
}

// mvndBuildDrink constructs an iconic Japanese street beverage vending machine.
func mvndBuildDrink(cfg mvndNormalizedOpts, body, trim, glow, items *mvndSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	footH := H * 0.035

	// 1. Grounded leveling feet & toe-kick plinth.
	mvndAddFeet(trim, hw, hd, footH)
	trim.AddBox(-hw*0.92, footH*0.65, -hd*0.90, hw*0.92, footH+H*0.025, hd*0.88)

	// 2. Main cabinet rear shell (behind recessed showcase & pickup chute).
	recessD := D * 0.17
	frontZ := hd
	recessZ := frontZ - recessD
	baseY := footH + H*0.02

	// Rear solid body.
	body.AddBox(-hw, baseY, -hd, hw, H, recessZ)

	// Left and right front side cheeks flanking the recessed zones.
	cheekW := W * 0.055
	body.AddBox(-hw, baseY, recessZ, -hw+cheekW, H, frontZ)
	body.AddBox(hw-cheekW, baseY, recessZ, hw, H, frontZ)

	// Top header fascia above display showcase.
	showTopY := H * 0.915
	showBotY := H * 0.455
	body.AddBox(-hw+cheekW, showTopY, recessZ, hw-cheekW, H, frontZ)

	// Middle control band between showcase and pickup chute.
	chuteTopY := H * 0.255
	chuteBotY := H * 0.075
	body.AddBox(-hw+cheekW, chuteTopY, recessZ, hw-cheekW, showBotY, frontZ)

	// Lower skirt below pickup chute.
	body.AddBox(-hw+cheekW, baseY, recessZ, hw-cheekW, chuteBotY, frontZ)

	// 3. Illuminated upper display showcase.
	showX0 := -hw + cheekW
	showX1 := hw - cheekW
	frameT := W * 0.022
	mvndAddRecessedFrame(trim, showX0, showBotY, showX1, showTopY, recessZ, frontZ+D*0.012, frameT)

	// Backlit showcase glow panel with clean [0,1]^2 UVs on its +Z front face.
	glowPad := frameT * 1.05
	glow.AddBox(showX0+glowPad, showBotY+glowPad, recessZ, showX1-glowPad, showTopY-glowPad, recessZ+D*0.015)

	// Top fluorescent showcase lamp bar.
	glow.AddBox(showX0+frameT*1.4, showTopY-frameT*1.5, recessZ+D*0.03, showX1-frameT*1.4, showTopY-frameT*1.05, frontZ-D*0.03)

	// 3 horizontal shelves + glowing selection buttons + stocked drink cans.
	innerX0 := showX0 + frameT*1.2
	innerX1 := showX1 - frameT*1.2
	innerSpan := innerX1 - innerX0
	shelfCount := 3
	showInnerH := (showTopY - frameT) - (showBotY + frameT)
	rowH := showInnerH / float64(shelfCount)
	shelfThick := H * 0.012

	rng := mvndNewRNG(cfg.seed)
	canCols := 7
	if W < 0.75 {
		canCols = 5
	} else if W > 1.35 {
		canCols = 9
	}
	colStep := innerSpan / float64(canCols)

	for r := 0; r < shelfCount; r++ {
		sy := showBotY + frameT + float64(r)*rowH
		// Shelf deck.
		trim.AddBox(innerX0, sy, recessZ+D*0.015, innerX1, sy+shelfThick, frontZ-D*0.015)

		// Row of glowing selection buttons along the front edge of the shelf.
		btnY0 := sy + shelfThick*0.15
		btnY1 := sy + shelfThick*0.95
		for c := 0; c < canCols; c++ {
			bx0 := innerX0 + (float64(c)+0.18)*colStep
			bx1 := innerX0 + (float64(c)+0.82)*colStep
			glow.AddBox(bx0, btnY0, frontZ-D*0.016, bx1, btnY1, frontZ+D*0.008)
		}

		// Stocked miniature drink cans on the shelf.
		if cfg.stocked {
			canY0 := sy + shelfThick
			maxCanH := rowH * 0.66
			canR := math.Min(colStep*0.30, recessD*0.26)
			canZ := recessZ + recessD*0.52
			for c := 0; c < canCols; c++ {
				if rng.Float64() < 0.12 {
					continue // occasional sold-out gap
				}
				cx := innerX0 + (float64(c)+0.5)*colStep + (rng.Float64()-0.5)*colStep*0.08
				ch := maxCanH * (0.76 + 0.22*rng.Float64())
				items.AddCylinderY(cx, canZ, canY0, canY0+ch, canR, 12)
				// Small top rim lip on each can.
				items.AddCylinderY(cx, canZ, canY0+ch, canY0+ch+H*0.004, canR*0.86, 10)
			}
		}
	}

	// 4. Middle control panel: coin/bill acceptor, digital price readout, coin return.
	ctrlX0 := hw * 0.14
	ctrlX1 := hw - cheekW - W*0.03
	ctrlY0 := chuteTopY + H*0.025
	ctrlY1 := showBotY - H*0.025
	trim.AddBox(ctrlX0, ctrlY0, frontZ, ctrlX1, ctrlY1, frontZ+D*0.022)

	// Glowing digital price LED strip inside control panel.
	ctrlW := ctrlX1 - ctrlX0
	ctrlH := ctrlY1 - ctrlY0
	glow.AddBox(ctrlX0+ctrlW*0.10, ctrlY1-ctrlH*0.30, frontZ+D*0.022, ctrlX0+ctrlW*0.88, ctrlY1-ctrlH*0.12, frontZ+D*0.030)

	// Bill validator lip & coin slot bezel.
	trim.AddBox(ctrlX0+ctrlW*0.12, ctrlY0+ctrlH*0.42, frontZ+D*0.022, ctrlX0+ctrlW*0.56, ctrlY0+ctrlH*0.58, frontZ+D*0.040)
	trim.AddCylinderY(ctrlX0+ctrlW*0.78, frontZ+D*0.030, ctrlY0+ctrlH*0.42, ctrlY0+ctrlH*0.58, ctrlW*0.08, 10)

	// Coin return pocket.
	trim.AddBox(ctrlX0+ctrlW*0.18, ctrlY0+ctrlH*0.10, frontZ+D*0.022, ctrlX0+ctrlW*0.52, ctrlY0+ctrlH*0.30, frontZ+D*0.036)

	// Left-side illuminated brand accent bar on middle band.
	brandX0 := showX0 + W*0.03
	brandX1 := ctrlX0 - W*0.04
	brandY0 := chuteTopY + H*0.05
	brandY1 := showBotY - H*0.05
	if brandX1 > brandX0+W*0.05 {
		trim.AddBox(brandX0, brandY0, frontZ, brandX1, brandY1, frontZ+D*0.014)
		glow.AddBox(brandX0+W*0.015, brandY0+H*0.012, frontZ+D*0.014, brandX1-W*0.015, brandY1-H*0.012, frontZ+D*0.020)
	}

	// 5. Lower recessed pickup chute with push-flap.
	chuteX0 := showX0 + W*0.04
	chuteX1 := showX1 - W*0.04
	// Fill side pockets outside chute width.
	body.AddBox(showX0, chuteBotY, recessZ, chuteX0, chuteTopY, frontZ)
	body.AddBox(chuteX1, chuteBotY, recessZ, showX1, chuteTopY, frontZ)

	mvndAddRecessedFrame(trim, chuteX0, chuteBotY, chuteX1, chuteTopY, recessZ, frontZ+D*0.014, W*0.02)
	// Dark interior backing + bottom tray.
	trim.AddBox(chuteX0, chuteBotY, recessZ, chuteX1, chuteTopY, recessZ+D*0.02)
	trim.AddBox(chuteX0, chuteBotY, recessZ, chuteX1, chuteBotY+H*0.018, frontZ+D*0.018)
	// Angled hinged push-flap inside chute.
	trim.AddSlopedSlab(chuteX0+W*0.025, chuteX1-W*0.025, chuteBotY+H*0.035, chuteTopY-H*0.025, recessZ+recessD*0.55, frontZ-D*0.025, D*0.018)

	// 6. Side ventilation louver ribs near lower rear sides.
	for i := 0; i < 4; i++ {
		ly := baseY + H*0.07 + float64(i)*H*0.032
		trim.AddBox(-hw-W*0.008, ly, -hd*0.75, -hw, ly+H*0.014, -hd*0.18)
		trim.AddBox(hw, ly, -hd*0.75, hw+W*0.008, ly+H*0.014, -hd*0.18)
	}
}

// mvndBuildSnack constructs a glass-front spiral snack vending machine.
func mvndBuildSnack(cfg mvndNormalizedOpts, body, trim, glow, items *mvndSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	footH := H * 0.035

	// 1. Feet & kickplate.
	mvndAddFeet(trim, hw, hd, footH)
	trim.AddBox(-hw*0.94, footH*0.65, -hd*0.92, hw*0.94, footH+H*0.022, hd*0.92)

	recessD := D * 0.19
	frontZ := hd
	recessZ := frontZ - recessD
	baseY := footH + H*0.02

	// 2. Main cabinet rear shell.
	body.AddBox(-hw, baseY, -hd, hw, H, recessZ)

	// Asymmetric split: left tall glass bay, right control column.
	cheekW := W * 0.045
	splitX := -hw + W*0.73
	bayX0 := -hw + cheekW
	bayX1 := splitX - W*0.015
	bayBotY := H * 0.265
	bayTopY := H * 0.935

	// Left cheek, right control column, top header, divider above chute, bottom skirt.
	body.AddBox(-hw, baseY, recessZ, bayX0, H, frontZ)
	body.AddBox(bayX1, baseY, recessZ, hw, H, frontZ)
	body.AddBox(bayX0, bayTopY, recessZ, bayX1, H, frontZ)
	body.AddBox(bayX0, H*0.23, recessZ, bayX1, bayBotY, frontZ)
	chuteBotY := H * 0.065
	body.AddBox(bayX0, baseY, recessZ, bayX1, chuteBotY, frontZ)

	// 3. Tall recessed glass-front snack display bay.
	frameT := W * 0.02
	mvndAddRecessedFrame(trim, bayX0, bayBotY, bayX1, bayTopY, recessZ, frontZ+D*0.012, frameT)

	// Backlit showcase backwall with clean [0,1]^2 UVs.
	glow.AddBox(bayX0+frameT, bayBotY+frameT, recessZ, bayX1-frameT, bayTopY-frameT, recessZ+D*0.015)
	// Side vertical LED light strips inside the glass bay.
	glow.AddBox(bayX0+frameT*1.05, bayBotY+frameT*1.2, frontZ-D*0.045, bayX0+frameT*1.55, bayTopY-frameT*1.2, frontZ-D*0.020)
	glow.AddBox(bayX1-frameT*1.55, bayBotY+frameT*1.2, frontZ-D*0.045, bayX1-frameT*1.05, bayTopY-frameT*1.2, frontZ-D*0.020)

	// 5 multi-tier snack shelves + spiral coil bars + stocked snack boxes.
	innerX0 := bayX0 + frameT*1.65
	innerX1 := bayX1 - frameT*1.65
	innerSpan := innerX1 - innerX0
	tierCount := 5
	innerH := (bayTopY - frameT) - (bayBotY + frameT)
	tierH := innerH / float64(tierCount)
	shelfThick := H * 0.010

	rng := mvndNewRNG(cfg.seed)
	slotCols := 5
	if W < 0.80 {
		slotCols = 4
	} else if W > 1.35 {
		slotCols = 6
	}
	slotStep := innerSpan / float64(slotCols)

	for r := 0; r < tierCount; r++ {
		sy := bayBotY + frameT + float64(r)*tierH
		trim.AddBox(innerX0, sy, recessZ+D*0.015, innerX1, sy+shelfThick, frontZ-D*0.02)
		// Front price-tag rail.
		trim.AddBox(innerX0, sy-shelfThick*0.3, frontZ-D*0.025, innerX1, sy+shelfThick*1.2, frontZ-D*0.012)

		if cfg.stocked {
			boxY0 := sy + shelfThick
			maxBoxH := tierH * 0.68
			for c := 0; c < slotCols; c++ {
				if rng.Float64() < 0.14 {
					continue
				}
				cx := innerX0 + (float64(c)+0.5)*slotStep
				bw := slotStep * (0.58 + 0.22*rng.Float64())
				bh := maxBoxH * (0.70 + 0.26*rng.Float64())
				bd := recessD * (0.36 + 0.16*rng.Float64())
				zFrontBox := frontZ - D*0.045
				items.AddSlopedSlab(cx-bw*0.5, cx+bw*0.5, boxY0, boxY0+bh, zFrontBox, zFrontBox-D*0.018, bd)
			}
		}
	}

	// 4. Right-side vertical control column: LED display, numeric keypad, bill/coin slots.
	colX0 := splitX + W*0.015
	colX1 := hw - W*0.03
	colW := colX1 - colX0
	colY0 := H * 0.34
	colY1 := H * 0.84
	trim.AddBox(colX0, colY0, frontZ, colX1, colY1, frontZ+D*0.022)

	// Glowing selection LED screen.
	glow.AddBox(colX0+colW*0.10, colY1-H*0.075, frontZ+D*0.022, colX1-colW*0.10, colY1-H*0.020, frontZ+D*0.030)

	// 3x4 numeric keypad grid.
	kpX0 := colX0 + colW*0.12
	kpX1 := colX1 - colW*0.12
	kpY0 := colY1 - H*0.24
	kpY1 := colY1 - H*0.10
	kw := (kpX1 - kpX0) / 3.0
	kh := (kpY1 - kpY0) / 4.0
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			kx0 := kpX0 + (float64(col)+0.14)*kw
			kx1 := kpX0 + (float64(col)+0.86)*kw
			ky0 := kpY0 + (float64(row)+0.16)*kh
			ky1 := kpY0 + (float64(row)+0.84)*kh
			body.AddBox(kx0, ky0, frontZ+D*0.022, kx1, ky1, frontZ+D*0.034)
		}
	}

	// Bill validator & coin slot below keypad.
	trim.AddBox(colX0+colW*0.14, colY0+H*0.13, frontZ+D*0.022, colX1-colW*0.14, colY0+H*0.18, frontZ+D*0.042)
	glow.AddBox(colX0+colW*0.24, colY0+H*0.15, frontZ+D*0.042, colX1-colW*0.24, colY0+H*0.165, frontZ+D*0.046)
	// Coin return cup.
	trim.AddBox(colX0+colW*0.20, colY0+H*0.025, frontZ+D*0.022, colX1-colW*0.20, colY0+H*0.095, frontZ+D*0.038)

	// 5. Bottom hinged dispenser flap across the left bay width.
	chuteTopY := H * 0.23
	mvndAddRecessedFrame(trim, bayX0, chuteBotY, bayX1, chuteTopY, recessZ, frontZ+D*0.016, W*0.02)
	trim.AddBox(bayX0, chuteBotY, recessZ, bayX1, chuteTopY, recessZ+D*0.02)
	// Hinged flap door.
	trim.AddSlopedSlab(bayX0+W*0.022, bayX1-W*0.022, chuteBotY+H*0.02, chuteTopY-H*0.018, recessZ+recessD*0.48, frontZ-D*0.015, D*0.022)
	// Horizontal push handle bar on flap.
	body.AddBox(bayX0+W*0.08, chuteBotY+H*0.05, frontZ-D*0.03, bayX1-W*0.08, chuteBotY+H*0.072, frontZ+D*0.008)
}

// mvndBuildRetro constructs a 1950s/post-apocalyptic rounded-corner vintage soda cooler machine.
func mvndBuildRetro(cfg mvndNormalizedOpts, body, trim, glow *mvndSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	footH := H * 0.045

	// 1. Heavy vintage pedestal base & corner feet.
	mvndAddFeet(trim, hw*0.92, hd*0.90, footH)
	trim.AddBox(-hw*0.90, footH*0.70, -hd*0.88, hw*0.90, footH+H*0.025, hd*0.88)

	// 2. Rounded-corner vintage cabinet body with stepped domed crown top.
	cornerR := math.Min(W, D) * 0.14
	bodyBaseY := footH + H*0.02
	crownY0 := H * 0.92
	crownY1 := H * 0.965
	mainPoly := mvndRoundedRectXZ(hw, hd, cornerR, 4)
	body.addExtrudedPolyY(mainPoly, bodyBaseY, crownY0)

	// Softly stepped rounded dome crown reaching exact Y = H.
	crownPoly1 := mvndRoundedRectXZ(hw*0.96, hd*0.95, cornerR*0.92, 4)
	body.addExtrudedPolyY(crownPoly1, crownY0, crownY1)
	crownPoly2 := mvndRoundedRectXZ(hw*0.88, hd*0.86, cornerR*0.82, 4)
	body.addExtrudedPolyY(crownPoly2, crownY1, H)

	frontZ := hd

	// 3. Bold vertical chrome trim ribs & horizontal mid-belt molding.
	ribW := W * 0.035
	ribD := D * 0.028
	for _, sx := range []float64{-1, 1} {
		rx0 := sx*(hw-cornerR*0.95) - ribW*0.5
		trim.AddBox(rx0, bodyBaseY+H*0.03, frontZ-D*0.01, rx0+ribW, crownY0-H*0.02, frontZ+ribD)
	}
	// Horizontal mid-belt chrome strip wrapping front & sides.
	beltY0 := H * 0.48
	beltY1 := H * 0.51
	trim.AddBox(-hw-W*0.012, beltY0, -hd*0.85, hw+W*0.012, beltY1, frontZ+ribD*1.1)
	// Top chrome hood crest bar.
	trim.AddBox(-hw*0.62, crownY0-H*0.015, frontZ-D*0.02, hw*0.62, crownY0+H*0.015, frontZ+ribD*1.2)

	// 4. Illuminated embossed front marquee panel (clean [0,1]^2 UV on front face).
	marqX0 := -hw * 0.66
	marqX1 := hw * 0.66
	marqY0 := H * 0.72
	marqY1 := H * 0.87
	mvndAddRecessedFrame(trim, marqX0, marqY0, marqX1, marqY1, frontZ-D*0.01, frontZ+D*0.042, W*0.028)
	glow.AddBox(marqX0+W*0.028, marqY0+W*0.028, frontZ, marqX1-W*0.028, marqY1-W*0.028, frontZ+D*0.032)

	// Embossed raised retro emblem plaque on the upper-mid front door.
	embX0 := -hw * 0.58
	embX1 := hw * 0.58
	embY0 := H * 0.545
	embY1 := H * 0.675
	trim.AddBox(embX0, embY0, frontZ, embX1, embY1, frontZ+D*0.024)
	body.AddBox(embX0+W*0.02, embY0+H*0.014, frontZ+D*0.024, embX1-W*0.02, embY1-H*0.014, frontZ+D*0.042)

	// 5. Classic narrow vertical bottle door (left) & coin mechanism + indicator (right).
	doorX0 := -hw * 0.60
	doorX1 := -hw * 0.16
	doorY0 := H * 0.18
	doorY1 := H * 0.44
	trim.AddBox(doorX0, doorY0, frontZ, doorX1, doorY1, frontZ+D*0.032)
	// Narrow vertical bottle window strip inside door.
	glow.AddBox(doorX0+W*0.055, doorY0+H*0.035, frontZ+D*0.032, doorX0+W*0.13, doorY1-H*0.035, frontZ+D*0.038)
	// Chrome latch pull handle.
	trim.AddBox(doorX1-W*0.045, doorY0+H*0.09, frontZ+D*0.032, doorX1-W*0.015, doorY0+H*0.17, frontZ+D*0.068)

	// Coin mechanism housing & vintage dispense crank on right side.
	coinX0 := hw * 0.06
	coinX1 := hw * 0.58
	coinY0 := H * 0.24
	coinY1 := H * 0.44
	trim.AddBox(coinX0, coinY0, frontZ, coinX1, coinY1, frontZ+D*0.036)
	// Glowing vintage status window ("ICE COLD" / "USE EXACT CHANGE").
	glow.AddBox(coinX0+W*0.03, coinY1-H*0.055, frontZ+D*0.036, coinX1-W*0.03, coinY1-H*0.018, frontZ+D*0.044)
	// Coin crank handle.
	trim.AddBox(coinX0+W*0.08, coinY0+H*0.06, frontZ+D*0.036, coinX0+W*0.14, coinY0+H*0.11, frontZ+D*0.075)
	trim.AddBox(coinX0+W*0.08, coinY0+H*0.03, frontZ+D*0.065, coinX0+W*0.14, coinY0+H*0.11, frontZ+D*0.085)

	// 6. Lower compressor ventilation grille louvers.
	for i := 0; i < 4; i++ {
		ly := bodyBaseY + H*0.025 + float64(i)*H*0.024
		trim.AddBox(-hw*0.58, ly, frontZ, hw*0.58, ly+H*0.011, frontZ+D*0.020)
	}

	// 7. Side bottle-opener recess & cap-catcher bin on +X side panel.
	opY0 := H * 0.40
	opY1 := H * 0.54
	opZ0 := hd * 0.05
	opZ1 := hd * 0.42
	// Outer recessed bezel mounted on +X side.
	trim.AddBox(hw, opY0, opZ0, hw+W*0.028, opY1, opZ1)
	// Bottle-opener lip catch.
	trim.AddBox(hw+W*0.028, opY1-H*0.045, opZ0+D*0.05, hw+W*0.046, opY1-H*0.022, opZ1-D*0.05)
	// Cap-catcher bin directly below opener.
	body.AddBox(hw, opY0-H*0.11, opZ0-D*0.02, hw+W*0.055, opY0-H*0.005, opZ1+D*0.02)
	trim.AddBox(hw+W*0.01, opY0-H*0.015, opZ0, hw+W*0.058, opY0, opZ1)
}

// mvndBuildKiosk constructs an urban street ATM / transit ticket terminal.
func mvndBuildKiosk(cfg mvndNormalizedOpts, body, trim, glow *mvndSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	plinthH := H * 0.055

	// 1. Heavy bolted steel pedestal plinth grounded at Y = 0.
	trim.AddBox(-hw*0.92, 0, -hd*0.90, hw*0.92, plinthH*0.45, hd*0.86)
	trim.AddBox(-hw*0.86, plinthH*0.45, -hd*0.84, hw*0.86, plinthH, hd*0.80)

	// 2. Lower body pedestal up to console waist.
	waistY := H * 0.47
	deckTopY := H * 0.55
	body.AddBox(-hw*0.88, plinthH, -hd, hw*0.88, waistY, hd*0.72)

	// 3. Upper rear tower housing behind the recessed angled touchscreen bay.
	hoodTopY := H * 0.90
	backBayZ := hd * 0.25
	body.AddBox(-hw*0.90, waistY, -hd, hw*0.90, H, backBayZ)

	// Top illuminated header marquee fascia (clean [0,1]^2 UV).
	body.AddBox(-hw*0.90, hoodTopY, backBayZ, hw*0.90, H, hd*0.86)
	mvndAddRecessedFrame(trim, -hw*0.78, hoodTopY+H*0.018, hw*0.78, H-H*0.018, hd*0.85, hd*0.90, W*0.02)
	glow.AddBox(-hw*0.74, hoodTopY+H*0.028, hd*0.86, hw*0.74, H-H*0.028, hd*0.895)

	// 4. Privacy hood: overhanging top visor & angled side blinders.
	wallT := W * 0.06
	// Left & right side blinder cheeks protruding forward to shield the touchscreen.
	body.AddSlopedSlab(-hw*0.90, -hw*0.90+wallT, deckTopY, hoodTopY, hd*0.96, hd*0.90, hd*0.96-backBayZ)
	body.AddSlopedSlab(hw*0.90-wallT, hw*0.90, deckTopY, hoodTopY, hd*0.96, hd*0.90, hd*0.96-backBayZ)
	// Inner dark anti-glare lining on hood sides.
	trim.AddBox(-hw*0.90+wallT, deckTopY, backBayZ, -hw*0.90+wallT+W*0.016, hoodTopY, hd*0.82)
	trim.AddBox(hw*0.90-wallT-W*0.016, deckTopY, backBayZ, hw*0.90-wallT, hoodTopY, hd*0.82)
	// Top overhang visor.
	trim.AddBox(-hw*0.86, hoodTopY-H*0.025, backBayZ, hw*0.86, hoodTopY, hd*0.98)

	// 5. Recessed angled touchscreen display (tilted ~14 deg back, clean [0,1]^2 UV).
	scrX0 := -hw*0.90 + wallT + W*0.05
	scrX1 := hw*0.90 - wallT - W*0.05
	scrY0 := deckTopY + H*0.04
	scrY1 := hoodTopY - H*0.055
	scrZBot := hd * 0.56
	scrZTop := hd * 0.38
	// Dark monitor bezel behind & around touchscreen.
	trim.AddSlopedSlab(scrX0-W*0.03, scrX1+W*0.03, scrY0-H*0.025, scrY1+H*0.025, scrZBot-D*0.015, scrZTop-D*0.015, D*0.05)
	// Glowing angled touchscreen slab.
	glow.AddSlopedSlab(scrX0, scrX1, scrY0, scrY1, scrZBot, scrZTop, D*0.02)

	// 6. Protruding ergonomic console waist shelf with PIN pad, card reader, NFC & receipt slot.
	body.AddSlopedSlab(-hw*0.90, hw*0.90, waistY, deckTopY, hd*0.76, hd, hd-(-hd*0.25))
	// Dark metallic console deck plate.
	trim.AddBox(-hw*0.80, deckTopY-H*0.008, hd*0.42, hw*0.80, deckTopY+H*0.010, hd*0.96)

	// Recessed PIN keypad on left-center of console with privacy wings.
	pinX0 := -hw * 0.58
	pinX1 := -hw * 0.04
	trim.AddBox(pinX0, deckTopY+H*0.010, hd*0.56, pinX1, deckTopY+H*0.022, hd*0.90)
	// Privacy shield side fins around PIN pad.
	body.AddBox(pinX0-W*0.022, deckTopY+H*0.010, hd*0.56, pinX0, deckTopY+H*0.060, hd*0.90)
	body.AddBox(pinX1, deckTopY+H*0.010, hd*0.56, pinX1+W*0.022, deckTopY+H*0.060, hd*0.90)
	// Keypad buttons (3x3).
	pkw := (pinX1 - pinX0 - W*0.04) / 3.0
	pkd := (hd*0.86 - hd*0.60) / 3.0
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			kx0 := pinX0 + W*0.02 + (float64(c)+0.15)*pkw
			kx1 := pinX0 + W*0.02 + (float64(c)+0.85)*pkw
			kz0 := hd*0.60 + (float64(r)+0.15)*pkd
			kz1 := hd*0.60 + (float64(r)+0.85)*pkd
			body.AddBox(kx0, deckTopY+H*0.022, kz0, kx1, deckTopY+H*0.030, kz1)
		}
	}

	// Card reader bezel on right side of console with glowing slot indicator.
	cardX0 := hw * 0.14
	cardX1 := hw * 0.44
	trim.AddBox(cardX0, deckTopY+H*0.010, hd*0.62, cardX1, deckTopY+H*0.036, hd*0.94)
	glow.AddBox(cardX0+W*0.025, deckTopY+H*0.020, hd*0.94, cardX1-W*0.025, deckTopY+H*0.030, hd*0.955)

	// NFC contactless tap pad + receipt printer slot beside card reader.
	nfcX0 := hw * 0.50
	nfcX1 := hw * 0.76
	trim.AddBox(nfcX0, deckTopY+H*0.010, hd*0.64, nfcX1, deckTopY+H*0.024, hd*0.90)
	glow.AddBox(nfcX0+W*0.02, deckTopY+H*0.024, hd*0.68, nfcX1-W*0.02, deckTopY+H*0.030, hd*0.86)

	// Receipt printer slot on the angled front lip below the console.
	trim.AddBox(hw*0.18, waistY+H*0.015, hd*0.76, hw*0.68, waistY+H*0.045, hd*0.84)

	// 7. Lower cash / ticket dispenser tray.
	trayX0 := -hw * 0.52
	trayX1 := hw * 0.52
	trayY0 := H * 0.25
	trayY1 := H * 0.37
	mvndAddRecessedFrame(trim, trayX0, trayY0, trayX1, trayY1, hd*0.66, hd*0.76, W*0.022)
	trim.AddBox(trayX0, trayY0, hd*0.66, trayX1, trayY0+H*0.018, hd*0.78)
}

// mvndBuildSciFi constructs a futuristic cyberpunk/FPS armored ammo/med-kit vendor terminal.
func mvndBuildSciFi(cfg mvndNormalizedOpts, body, trim, glow *mvndSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	footH := H * 0.055

	// 1. Heavy armored floor stabilizer mounts grounded at Y = 0.
	basePoly := mvndChamferedRectXZ(hw*0.96, hd*0.96, W*0.14, W*0.10)
	trim.addExtrudedPolyY(basePoly, 0, footH*0.65)
	plinthPoly := mvndChamferedRectXZ(hw*0.90, hd*0.90, W*0.14, W*0.10)
	trim.addExtrudedPolyY(plinthPoly, footH*0.65, footH)

	// 2. Chamfered armored chassis rising to marquee deck.
	chassisTopY := H * 0.84
	fc := W * 0.14
	bc := W * 0.09
	chassisPoly := mvndChamferedRectXZ(hw*0.94, hd*0.94, fc, bc)
	body.addExtrudedPolyY(chassisPoly, footH, chassisTopY)

	// Upper armored bevel cap above chassis.
	capPoly := mvndChamferedRectXZ(hw*0.84, hd*0.84, fc*0.9, bc*0.9)
	trim.addExtrudedPolyY(capPoly, chassisTopY, H*0.875)

	frontZ := hd * 0.94

	// 3. Holographic marquee header supported by twin emitter pylons reaching exact Y = H.
	marqY0 := H * 0.895
	marqY1 := H
	// Left & right emitter pylons.
	pylonW := W * 0.075
	trim.AddBox(-hw*0.70, H*0.870, frontZ-D*0.18, -hw*0.70+pylonW, marqY1-H*0.01, frontZ-D*0.04)
	trim.AddBox(hw*0.70-pylonW, H*0.870, frontZ-D*0.18, hw*0.70, marqY1-H*0.01, frontZ-D*0.04)
	// Top armored bridge bar.
	trim.AddBox(-hw*0.70, marqY1-H*0.018, frontZ-D*0.16, hw*0.70, marqY1, frontZ-D*0.05)
	// Glowing holographic marquee display slab (clean [0,1]^2 UV on front face).
	glow.AddBox(-hw*0.61, marqY0, frontZ-D*0.12, hw*0.61, marqY1-H*0.022, frontZ-D*0.07)

	// 4. Central recessed tactical interface screen & armored bezel.
	scrX0 := -hw * 0.56
	scrX1 := hw * 0.56
	scrY0 := H * 0.47
	scrY1 := H * 0.78
	mvndAddRecessedFrame(trim, scrX0-W*0.04, scrY0-H*0.025, scrX1+W*0.04, scrY1+H*0.025, frontZ-D*0.02, frontZ+D*0.045, W*0.032)
	glow.AddBox(scrX0, scrY0, frontZ, scrX1, scrY1, frontZ+D*0.028)

	// 5. Emissive vertical status strips flanking the front chamfers + power-cell bar.
	stripW := W * 0.026
	for _, sx := range []float64{-1, 1} {
		xCenter := sx * (hw*0.94 - fc*0.82)
		trim.AddBox(xCenter-stripW*0.8, H*0.14, frontZ-D*0.01, xCenter+stripW*0.8, H*0.80, frontZ+D*0.024)
		glow.AddBox(xCenter-stripW*0.45, H*0.17, frontZ+D*0.024, xCenter+stripW*0.45, H*0.77, frontZ+D*0.036)
	}

	// Horizontal tactical console ledge with segmented power-cell indicators.
	ledgeY0 := H * 0.39
	ledgeY1 := H * 0.44
	trim.AddBox(-hw*0.64, ledgeY0, frontZ, hw*0.64, ledgeY1, frontZ+D*0.055)
	segCount := 5
	segSpan := hw * 1.12
	segStep := segSpan / float64(segCount)
	for i := 0; i < segCount; i++ {
		sx0 := -segSpan*0.5 + (float64(i)+0.15)*segStep
		sx1 := -segSpan*0.5 + (float64(i)+0.85)*segStep
		glow.AddBox(sx0, ledgeY0+H*0.012, frontZ+D*0.055, sx1, ledgeY1-H*0.012, frontZ+D*0.066)
	}

	// 6. Armored drop-hatch dispense bay with blast-shutter slats.
	bayX0 := -hw * 0.56
	bayX1 := hw * 0.56
	bayY0 := H * 0.13
	bayY1 := H * 0.34
	mvndAddRecessedFrame(trim, bayX0, bayY0, bayX1, bayY1, frontZ-D*0.02, frontZ+D*0.052, W*0.03)
	// Angled armored shutter slats inside bay.
	for i := 0; i < 3; i++ {
		sy0 := bayY0 + H*0.03 + float64(i)*H*0.055
		trim.AddSlopedSlab(bayX0+W*0.035, bayX1-W*0.035, sy0, sy0+H*0.038, frontZ+D*0.025, frontZ+D*0.008, D*0.022)
	}
	// Glowing lower dispense bay light strip.
	glow.AddBox(bayX0+W*0.04, bayY0+H*0.012, frontZ+D*0.025, bayX1-W*0.04, bayY0+H*0.026, frontZ+D*0.040)

	// 7. Side armor ribs & rear heat-sink cooling fins.
	for i := 0; i < 3; i++ {
		ry := H*0.24 + float64(i)*H*0.22
		trim.AddBox(-hw*0.94-W*0.025, ry, -hd*0.55, -hw*0.94, ry+H*0.045, hd*0.35)
		trim.AddBox(hw*0.94, ry, -hd*0.55, hw*0.94+W*0.025, ry+H*0.045, hd*0.35)
	}
	for i := 0; i < 4; i++ {
		fx := -hw*0.54 + float64(i)*hw*0.36
		trim.AddBox(fx-W*0.02, H*0.18, -hd*0.94-D*0.035, fx+W*0.02, H*0.76, -hd*0.94)
	}
}

// mvndRNG is a deterministic splitmix64 PRNG for shelf stock variation.
type mvndRNG struct {
	state uint64
}

func mvndNewRNG(seed int64) *mvndRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mvndRNG{state: s}
}

func (r *mvndRNG) Next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mvndRNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(uint64(1)<<53)
}

func mvndTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return nx / l, ny / l, nz / l
}

func mvndIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mvndCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mvndCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mvndCleanFloat(v[0]), mvndCleanFloat(v[1]), mvndCleanFloat(v[2])}
}

func mvndParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mvndSRGBToLinear(r), mvndSRGBToLinear(g), mvndSRGBToLinear(b)}, nil
}

func mvndSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mvndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshvending-*.tmp")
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
