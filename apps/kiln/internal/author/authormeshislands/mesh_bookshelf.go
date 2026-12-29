package authormeshislands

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
	mbksDefaultStyle      = "library"
	mbksDefaultWidth      = 1.2
	mbksDefaultDepth      = 0.36
	mbksDefaultHeight     = 2.0
	mbksDefaultShelves    = 5
	mbksDefaultFill       = 0.75
	mbksDefaultWoodColor  = "#6b4423"
	mbksDefaultBookColor1 = "#7a2222"
	mbksDefaultBookColor2 = "#1f4b6e"
	mbksDefaultSeed       = int64(1)

	mbksMinShelves = 2
	mbksMaxShelves = 8
	mbksMinWidth   = 0.3
	mbksMaxWidth   = 12.0
	mbksMinDepth   = 0.15
	mbksMaxDepth   = 4.0
	mbksMinHeight  = 0.5
	mbksMaxHeight  = 12.0
)

// MeshBookshelfOptions configures BuildMeshBookshelf and WriteMeshBookshelfGLB.
type MeshBookshelfOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Shelves    int
	Fill       float64
	WoodColor  string
	BookColor1 string
	BookColor2 string
	Seed       int64
}

// DefaultMeshBookshelfOptions returns the default procedural bookshelf options.
func DefaultMeshBookshelfOptions() MeshBookshelfOptions {
	return MeshBookshelfOptions{
		Style:      mbksDefaultStyle,
		Width:      mbksDefaultWidth,
		Depth:      mbksDefaultDepth,
		Height:     mbksDefaultHeight,
		Shelves:    mbksDefaultShelves,
		Fill:       mbksDefaultFill,
		WoodColor:  mbksDefaultWoodColor,
		BookColor1: mbksDefaultBookColor1,
		BookColor2: mbksDefaultBookColor2,
		Seed:       mbksDefaultSeed,
	}
}

// MeshBookshelfReport summarizes a BuildMeshBookshelf or WriteMeshBookshelfGLB run.
type MeshBookshelfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Shelves   int        `json:"shelves"`
	Fill      float64    `json:"fill"`
	Books     int        `json:"books"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbksNormalizedOpts struct {
	style      string
	width      float64
	depth      float64
	height     float64
	shelves    int
	fill       float64
	woodColor  [3]float64
	bookColor1 [3]float64
	bookColor2 [3]float64
	seed       int64
}

func mbksNormalizeOptions(opts MeshBookshelfOptions) (mbksNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbksDefaultStyle
	}
	switch style {
	case "library", "tavern", "wizard", "industrial", "modern":
	default:
		return mbksNormalizedOpts{}, fmt.Errorf("gen mesh bookshelf: unsupported style %q (want library, tavern, wizard, industrial, or modern)", opts.Style)
	}

	if !mbksIsFinite(opts.Width) || opts.Width < mbksMinWidth || opts.Width > mbksMaxWidth {
		return mbksNormalizedOpts{}, fmt.Errorf("gen mesh bookshelf: width must be in [%g, %g], got %v", mbksMinWidth, mbksMaxWidth, opts.Width)
	}
	if !mbksIsFinite(opts.Depth) || opts.Depth < mbksMinDepth || opts.Depth > mbksMaxDepth {
		return mbksNormalizedOpts{}, fmt.Errorf("gen mesh bookshelf: depth must be in [%g, %g], got %v", mbksMinDepth, mbksMaxDepth, opts.Depth)
	}
	if !mbksIsFinite(opts.Height) || opts.Height < mbksMinHeight || opts.Height > mbksMaxHeight {
		return mbksNormalizedOpts{}, fmt.Errorf("gen mesh bookshelf: height must be in [%g, %g], got %v", mbksMinHeight, mbksMaxHeight, opts.Height)
	}
	if opts.Shelves < mbksMinShelves || opts.Shelves > mbksMaxShelves {
		return mbksNormalizedOpts{}, fmt.Errorf("gen mesh bookshelf: shelves must be in [%d, %d], got %d", mbksMinShelves, mbksMaxShelves, opts.Shelves)
	}
	if !mbksIsFinite(opts.Fill) || opts.Fill < 0 || opts.Fill > 1 {
		return mbksNormalizedOpts{}, fmt.Errorf("gen mesh bookshelf: fill must be in [0, 1], got %v", opts.Fill)
	}

	woodRaw := strings.TrimSpace(opts.WoodColor)
	if woodRaw == "" {
		woodRaw = mbksDefaultWoodColor
	}
	woodColor, err := mbksParseHexRGBLinear(woodRaw)
	if err != nil {
		return mbksNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	book1Raw := strings.TrimSpace(opts.BookColor1)
	if book1Raw == "" {
		book1Raw = mbksDefaultBookColor1
	}
	bookColor1, err := mbksParseHexRGBLinear(book1Raw)
	if err != nil {
		return mbksNormalizedOpts{}, diag.Usagef("-book-color1: %v", err)
	}

	book2Raw := strings.TrimSpace(opts.BookColor2)
	if book2Raw == "" {
		book2Raw = mbksDefaultBookColor2
	}
	bookColor2, err := mbksParseHexRGBLinear(book2Raw)
	if err != nil {
		return mbksNormalizedOpts{}, diag.Usagef("-book-color2: %v", err)
	}

	return mbksNormalizedOpts{
		style:      style,
		width:      opts.Width,
		depth:      opts.Depth,
		height:     opts.Height,
		shelves:    opts.Shelves,
		fill:       opts.Fill,
		woodColor:  woodColor,
		bookColor1: bookColor1,
		bookColor2: bookColor2,
		seed:       opts.Seed,
	}, nil
}

type mbksShelfBay struct {
	xMin     float64
	xMax     float64
	yFloor   float64
	headroom float64
	zBack    float64
	zFront   float64
}

type mbksMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbksMeshBuilder) Empty() bool {
	return len(b.positions) == 0
}

func (b *mbksMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, n [3]float64, uScale, vScale float64) {
	base := uint32(len(b.positions))
	nx, ny, nz := mbksNormalize3(n[0], n[1], n[2])
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{{0, 0}, {uScale, 0}, {uScale, vScale}, {0, vScale}}
	for i := 0; i < 4; i++ {
		b.positions = append(b.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mbksMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddOrientedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// addOrientedBox adds a box centered at (cx, cy, cz) with extents (sx, sy, sz) rotated by Euler XYZ angles (radians).
func (b *mbksMeshBuilder) AddOrientedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	// Six faces defined in local space with CCW outward winding.
	type faceDef struct {
		verts  [4][3]float64
		normal [3]float64
		u, v   float64
	}
	faces := [6]faceDef{
		// +Z front
		{
			verts:  [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			normal: [3]float64{0, 0, 1},
			u:      sx, v: sy,
		},
		// -Z back
		{
			verts:  [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			normal: [3]float64{0, 0, -1},
			u:      sx, v: sy,
		},
		// +X right
		{
			verts:  [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			normal: [3]float64{1, 0, 0},
			u:      sz, v: sy,
		},
		// -X left
		{
			verts:  [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			normal: [3]float64{-1, 0, 0},
			u:      sz, v: sy,
		},
		// +Y top
		{
			verts:  [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			normal: [3]float64{0, 1, 0},
			u:      sx, v: sz,
		},
		// -Y bottom
		{
			verts:  [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			normal: [3]float64{0, -1, 0},
			u:      sx, v: sz,
		},
	}

	for _, f := range faces {
		var p [4][3]float64
		for i := 0; i < 4; i++ {
			v := mbksRotateXYZ(f.verts[i], rx, ry, rz)
			p[i] = [3]float64{cx + v[0], cy + v[1], cz + v[2]}
		}
		n := mbksRotateXYZ(f.normal, rx, ry, rz)
		b.AddQuad(p[0], p[1], p[2], p[3], n, f.u, f.v)
	}
}

// addCylinderZ adds a horizontal cylinder aligned along the Z axis (used for rolled parchment scrolls).
func (b *mbksMeshBuilder) AddCylinderZ(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 1e-7 || length <= 1e-7 || segs < 6 {
		return
	}
	hz := length * 0.5
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Side quad with smooth radial normals.
		base := uint32(len(b.positions))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		verts := [4][3]float64{
			{cx + radius*c0, cy + radius*s0, cz + hz},
			{cx + radius*c1, cy + radius*s1, cz + hz},
			{cx + radius*c1, cy + radius*s1, cz - hz},
			{cx + radius*c0, cy + radius*s0, cz - hz},
		}
		norms := [4][3]float64{
			{c0, s0, 0},
			{c1, s1, 0},
			{c1, s1, 0},
			{c0, s0, 0},
		}
		uvs := [4][2]float64{{u0, 0}, {u1, 0}, {u1, length}, {u0, length}}
		for k := 0; k < 4; k++ {
			b.positions = append(b.positions, math3d.Vec3{X: float32(verts[k][0]), Y: float32(verts[k][1]), Z: float32(verts[k][2])})
			b.normals = append(b.normals, math3d.Vec3{X: float32(norms[k][0]), Y: float32(norms[k][1]), Z: float32(norms[k][2])})
			b.uvs = append(b.uvs, math3d.Vec2{X: float32(uvs[k][0]), Y: float32(uvs[k][1])})
		}
		b.indices = append(b.indices, base, base+2, base+1, base, base+3, base+2)

		// Front (+Z) cap triangle.
		fBase := uint32(len(b.positions))
		b.positions = append(b.positions,
			math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + hz)},
			math3d.Vec3{X: float32(cx + radius*c0), Y: float32(cy + radius*s0), Z: float32(cz + hz)},
			math3d.Vec3{X: float32(cx + radius*c1), Y: float32(cy + radius*s1), Z: float32(cz + hz)},
		)
		fn := math3d.Vec3{X: 0, Y: 0, Z: 1}
		b.normals = append(b.normals, fn, fn, fn)
		b.uvs = append(b.uvs,
			math3d.Vec2{X: 0.5, Y: 0.5},
			math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
			math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
		)
		b.indices = append(b.indices, fBase, fBase+1, fBase+2)

		// Back (-Z) cap triangle.
		bBase := uint32(len(b.positions))
		b.positions = append(b.positions,
			math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz - hz)},
			math3d.Vec3{X: float32(cx + radius*c1), Y: float32(cy + radius*s1), Z: float32(cz - hz)},
			math3d.Vec3{X: float32(cx + radius*c0), Y: float32(cy + radius*s0), Z: float32(cz - hz)},
		)
		bn := math3d.Vec3{X: 0, Y: 0, Z: -1}
		b.normals = append(b.normals, bn, bn, bn)
		b.uvs = append(b.uvs,
			math3d.Vec2{X: 0.5, Y: 0.5},
			math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
			math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
		)
		b.indices = append(b.indices, bBase, bBase+1, bBase+2)
	}
}

type mbksMaterialSlot struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	builder   mbksMeshBuilder
}

// BuildMeshBookshelf procedurally generates a multi-material bookshelf and optional book rows.
func BuildMeshBookshelf(opts MeshBookshelfOptions) (*scenemodel.Built, MeshBookshelfReport, error) {
	cfg, err := mbksNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBookshelfReport{}, err
	}

	frameRoughness := float32(0.72)
	frameMetallic := float32(0.0)
	trimColor := mbksScaleRGB(cfg.woodColor, 0.72)
	trimRoughness := float32(0.62)
	trimMetallic := float32(0.05)

	switch cfg.style {
	case "industrial":
		frameRoughness = 0.38
		frameMetallic = 0.78
		trimColor = mbksScaleRGB(cfg.woodColor, 0.65)
		trimRoughness = 0.34
		trimMetallic = 0.85
	case "wizard":
		frameRoughness = 0.64
		trimColor = [3]float64{0.42, 0.30, 0.10} // antique brass/gold trim accents
		trimRoughness = 0.35
		trimMetallic = 0.72
	case "modern":
		frameRoughness = 0.52
		trimColor = mbksScaleRGB(cfg.woodColor, 0.85)
		trimRoughness = 0.45
	case "tavern":
		frameRoughness = 0.84
		trimColor = [3]float64{0.08, 0.08, 0.09} // wrought iron straps/tie bands
		trimRoughness = 0.48
		trimMetallic = 0.70
	}

	// Third book cover material derived from blending bookColor1 & bookColor2 with warm shift.
	bookColor3 := [3]float64{
		mbksClamp01(cfg.bookColor1[0]*0.45 + cfg.bookColor2[0]*0.35 + 0.08),
		mbksClamp01(cfg.bookColor1[1]*0.35 + cfg.bookColor2[1]*0.45 + 0.10),
		mbksClamp01(cfg.bookColor1[2]*0.30 + cfg.bookColor2[2]*0.30 + 0.04),
	}
	// Warm cream parchment pages (linear RGB ~ sRGB #e8dcc4).
	pagesColor := [3]float64{0.80, 0.71, 0.55}

	slots := []mbksMaterialSlot{
		{name: "shelf_frame", color: cfg.woodColor, roughness: frameRoughness, metallic: frameMetallic},
		{name: "shelf_trim", color: trimColor, roughness: trimRoughness, metallic: trimMetallic},
		{name: "book_cover_1", color: cfg.bookColor1, roughness: 0.66, metallic: 0.02},
		{name: "book_cover_2", color: cfg.bookColor2, roughness: 0.64, metallic: 0.02},
		{name: "book_cover_3", color: bookColor3, roughness: 0.68, metallic: 0.04},
		{name: "book_pages", color: pagesColor, roughness: 0.92, metallic: 0.0},
	}

	frame := &slots[0].builder
	trim := &slots[1].builder

	var bays []mbksShelfBay
	switch cfg.style {
	case "library":
		bays = mbksBuildLibraryFrame(cfg, frame, trim)
	case "tavern":
		bays = mbksBuildTavernFrame(cfg, frame, trim)
	case "wizard":
		bays = mbksBuildWizardFrame(cfg, frame, trim)
	case "industrial":
		bays = mbksBuildIndustrialFrame(cfg, frame, trim)
	case "modern":
		bays = mbksBuildModernFrame(cfg, frame, trim)
	}

	booksPlaced := 0
	if cfg.fill > 0 {
		rng := mbksNewRNG(cfg.seed)
		bookCovers := [3]*mbksMeshBuilder{&slots[2].builder, &slots[3].builder, &slots[4].builder}
		pages := &slots[5].builder
		booksPlaced = mbksPopulateBays(cfg, bays, rng, bookCovers, pages, trim)
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for i := range slots {
		s := &slots[i]
		if s.builder.Empty() {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.name,
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: 1.0,
			},
			Roughness: s.roughness,
			Metallic:  s.metallic,
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: s.builder.positions,
			Normals:   s.builder.normals,
			UVs:       s.builder.uvs,
			Indices:   s.builder.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(s.builder.indices) / 3

		pMin, pMax := mbksComputeBounds(s.builder.positions)
		if !hasBounds {
			bMin, bMax = pMin, pMax
			hasBounds = true
		} else {
			for k := 0; k < 3; k++ {
				if pMin[k] < bMin[k] {
					bMin[k] = pMin[k]
				}
				if pMax[k] > bMax[k] {
					bMax[k] = pMax[k]
				}
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bookshelf")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBookshelfReport{}, fmt.Errorf("gen mesh bookshelf: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bookshelf": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bookshelf",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBookshelfReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Shelves:   cfg.shelves,
		Fill:      cfg.fill,
		Books:     booksPlaced,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mbksCleanVec3(bMin),
		BoundsMax: mbksCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBookshelfGLB generates a bookshelf mesh and writes it atomically to outPath.
func WriteMeshBookshelfGLB(outPath string, opts MeshBookshelfOptions) (MeshBookshelfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBookshelfReport{}, errors.New("gen mesh bookshelf: output path is required")
	}

	built, rep, err := BuildMeshBookshelf(opts)
	if err != nil {
		return MeshBookshelfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBookshelfReport{}, fmt.Errorf("gen mesh bookshelf: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBookshelfReport{}, fmt.Errorf("gen mesh bookshelf: mkdir: %w", err)
	}
	if err := mbksWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBookshelfReport{}, fmt.Errorf("gen mesh bookshelf: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mbksBuildLibraryFrame builds a classic tall RPG library bookcase with crown cornice molding,
// recessed backboard, baseboard plinth, and evenly spaced shelves.
func mbksBuildLibraryFrame(cfg mbksNormalizedOpts, frame, trim *mbksMeshBuilder) []mbksShelfBay {
	w, d, h := cfg.width, cfg.depth, cfg.height
	corniceOverhang := math.Min(0.035, math.Min(w*0.035, d*0.10))
	bodyW := w - 2*corniceOverhang
	bodyD := d - corniceOverhang
	bodyCenterZ := -corniceOverhang * 0.5

	sideT := math.Max(0.022, math.Min(0.045, bodyW*0.035))
	shelfT := math.Max(0.020, math.Min(0.036, h*0.014))
	backT := math.Max(0.012, math.Min(0.020, bodyD*0.045))
	plinthH := math.Max(0.06, math.Min(0.14, h*0.055))
	crownH := math.Max(0.055, math.Min(0.12, h*0.048))

	// Baseboard plinth grounded at Y = 0.
	plinthD := bodyD + corniceOverhang*0.6
	plinthCenterZ := bodyCenterZ + corniceOverhang*0.3
	trim.AddBox(0, plinthH*0.5, plinthCenterZ, bodyW+corniceOverhang*0.8, plinthH, plinthD)

	// Left & right side walls resting on plinth up to crown base.
	wallH := h - plinthH - crownH
	wallCenterY := plinthH + wallH*0.5
	frame.AddBox(-(bodyW-sideT)*0.5, wallCenterY, bodyCenterZ, sideT, wallH, bodyD)
	frame.AddBox((bodyW-sideT)*0.5, wallCenterY, bodyCenterZ, sideT, wallH, bodyD)

	// Recessed backboard along -Z.
	innerW := bodyW - 2*sideT
	backZ := bodyCenterZ - bodyD*0.5 + backT*0.5 + 0.004
	frame.AddBox(0, wallCenterY, backZ, innerW, wallH, backT)

	// Stepped crown cornice molding at the top (reaches exact Y = h and full X/Z envelope).
	step1H := crownH * 0.45
	step2H := crownH - step1H
	trim.AddBox(0, h-crownH+step1H*0.5, bodyCenterZ+corniceOverhang*0.25, bodyW+corniceOverhang, step1H, bodyD+corniceOverhang*0.5)
	trim.AddBox(0, h-step2H*0.5, 0, w, step2H, d)

	// Horizontal shelves: cfg.shelves tiers distributed from plinthH up to crown base.
	shelfD := bodyD - backT - 0.008
	shelfZ := backZ + backT*0.5 + shelfD*0.5
	usableH := h - crownH - plinthH
	tierSpan := usableH / float64(cfg.shelves)

	bays := make([]mbksShelfBay, 0, cfg.shelves)
	for i := 0; i < cfg.shelves; i++ {
		shelfBottom := plinthH + float64(i)*tierSpan
		frame.AddBox(0, shelfBottom+shelfT*0.5, shelfZ, innerW, shelfT, shelfD)

		yFloor := shelfBottom + shelfT
		nextBottom := plinthH + float64(i+1)*tierSpan
		if i == cfg.shelves-1 {
			nextBottom = h - crownH
		}
		headroom := nextBottom - yFloor
		if headroom > 0.04 {
			bays = append(bays, mbksShelfBay{
				xMin:     -innerW*0.5 + 0.006,
				xMax:     innerW*0.5 - 0.006,
				yFloor:   yFloor,
				headroom: headroom,
				zBack:    backZ + backT*0.5 + 0.006,
				zFront:   bodyCenterZ + bodyD*0.5 - 0.006,
			})
		}
	}
	return bays
}

// mbksBuildTavernFrame builds a rustic open-backed medieval plank shelf with corner posts
// and diagonal cross-braces.
func mbksBuildTavernFrame(cfg mbksNormalizedOpts, frame, trim *mbksMeshBuilder) []mbksShelfBay {
	w, d, h := cfg.width, cfg.depth, cfg.height
	postW := math.Max(0.036, math.Min(0.065, math.Min(w, d)*0.12))
	plankT := math.Max(0.026, math.Min(0.044, h*0.018))

	// Four sturdy corner posts grounded at Y = 0 to Y = h.
	px := w*0.5 - postW*0.5
	pz := d*0.5 - postW*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			frame.AddBox(sx*px, h*0.5, sz*pz, postW, h, postW)
		}
	}

	// Top cap plank at Y = h.
	frame.AddBox(0, h-plankT*0.5, 0, w, plankT, d)

	// Side rail crossbars for rustic reinforcement.
	sideRailH := plankT * 0.85
	sideRailT := postW * 0.45
	innerD := d - 2*postW
	for _, sx := range []float64{-1, 1} {
		frame.AddBox(sx*px, h*0.25, 0, sideRailT, sideRailH, innerD)
		frame.AddBox(sx*px, h*0.75, 0, sideRailT, sideRailH, innerD)
	}

	// Diagonal X cross-braces on the open back (-Z).
	braceSpanX := w - 2*postW
	braceSpanY := h - 2*plankT
	braceLen := math.Hypot(braceSpanX, braceSpanY)
	braceAngle := math.Atan2(braceSpanY, braceSpanX)
	braceThick := postW * 0.42
	braceDepth := postW * 0.35
	backBraceZ := -d*0.5 + postW*0.5
	frame.AddOrientedBox(0, h*0.5, backBraceZ, braceLen, braceThick, braceDepth, 0, 0, braceAngle)
	frame.AddOrientedBox(0, h*0.5, backBraceZ, braceLen, braceThick, braceDepth, 0, 0, -braceAngle)

	// Wrought-iron corner brackets on front posts.
	bracketH := math.Min(0.08, h*0.04)
	for _, sx := range []float64{-1, 1} {
		trim.AddBox(sx*px, h-plankT-bracketH*0.5, pz+postW*0.32, postW*1.04, bracketH, postW*0.4)
		trim.AddBox(sx*px, bracketH*0.5+0.02, pz+postW*0.32, postW*1.04, bracketH, postW*0.4)
	}

	// Horizontal rustic plank shelves.
	footClear := math.Max(0.06, math.Min(0.14, h*0.06))
	usableH := h - plankT - footClear
	tierSpan := usableH / float64(cfg.shelves)
	innerW := w - 2*postW
	shelfD := d - postW*0.2

	bays := make([]mbksShelfBay, 0, cfg.shelves)
	for i := 0; i < cfg.shelves; i++ {
		shelfBottom := footClear + float64(i)*tierSpan
		frame.AddBox(0, shelfBottom+plankT*0.5, 0, innerW+postW*0.4, plankT, shelfD)

		yFloor := shelfBottom + plankT
		nextBottom := footClear + float64(i+1)*tierSpan
		if i == cfg.shelves-1 {
			nextBottom = h - plankT
		}
		headroom := nextBottom - yFloor
		if headroom > 0.04 {
			bays = append(bays, mbksShelfBay{
				xMin:     -innerW*0.5 + 0.008,
				xMax:     innerW*0.5 - 0.008,
				yFloor:   yFloor,
				headroom: headroom,
				zBack:    -d*0.5 + postW + 0.008,
				zFront:   d*0.5 - 0.010,
			})
		}
	}
	return bays
}

// mbksBuildWizardFrame builds a tall Gothic arched-top arcane study bookcase with pointed top trim,
// thicker shelves, and brass trim inlays.
func mbksBuildWizardFrame(cfg mbksNormalizedOpts, frame, trim *mbksMeshBuilder) []mbksShelfBay {
	w, d, h := cfg.width, cfg.depth, cfg.height
	sideT := math.Max(0.036, math.Min(0.068, w*0.055))
	shelfT := math.Max(0.028, math.Min(0.046, h*0.019))
	backT := math.Max(0.014, math.Min(0.024, d*0.05))
	plinthH := math.Max(0.08, math.Min(0.16, h*0.065))
	archH := math.Max(0.14, math.Min(0.32, h*0.14))
	bodyTopY := h - archH

	// Heavy carved plinth grounded at Y = 0.
	frame.AddBox(0, plinthH*0.5, 0, w, plinthH, d)
	trim.AddBox(0, plinthH-0.012, d*0.5-0.008, w*0.96, 0.018, 0.016)

	// Thick side pilasters up to arch spring line.
	wallH := bodyTopY - plinthH
	wallCenterY := plinthH + wallH*0.5
	frame.AddBox(-(w-sideT)*0.5, wallCenterY, 0, sideT, wallH, d*0.96)
	frame.AddBox((w-sideT)*0.5, wallCenterY, 0, sideT, wallH, d*0.96)

	// Vertical brass inlay strips on the front of the pilasters.
	trim.AddBox(-(w-sideT)*0.5, wallCenterY, d*0.48, sideT*0.26, wallH*0.92, 0.012)
	trim.AddBox((w-sideT)*0.5, wallCenterY, d*0.48, sideT*0.26, wallH*0.92, 0.012)

	// Recessed backboard up to bodyTopY.
	innerW := w - 2*sideT
	backZ := -d*0.48 + backT*0.5
	frame.AddBox(0, wallCenterY, backZ, innerW, wallH, backT)

	// Pointed Gothic gable arch crown from bodyTopY to Y = h.
	// Left & right angled rafters meeting at (0, h).
	rafterRise := archH - shelfT*0.5
	rafterRun := w * 0.5
	rafterLen := math.Hypot(rafterRun, rafterRise)
	rafterAngle := math.Atan2(rafterRise, rafterRun)
	rafterT := math.Max(0.032, shelfT*1.1)

	midY := bodyTopY + rafterRise*0.5
	frame.AddOrientedBox(-rafterRun*0.5, midY, 0, rafterLen, rafterT, d, 0, 0, rafterAngle)
	frame.AddOrientedBox(rafterRun*0.5, midY, 0, rafterLen, rafterT, d, 0, 0, -rafterAngle)

	// Pointed brass trim ridge and apex finial capped at Y = h.
	finialH := math.Min(0.04, archH*0.22)
	trim.AddBox(0, h-finialH*0.5, 0, sideT*0.8, finialH, d*0.5)
	// Horizontal lintel beam at arch spring line.
	frame.AddBox(0, bodyTopY-shelfT*0.5, 0, innerW, shelfT, d*0.94)
	trim.AddBox(0, bodyTopY-shelfT*0.5, d*0.47, innerW, shelfT*0.35, 0.014)

	// Thick arcane shelves inside the rectangular body.
	usableH := (bodyTopY - shelfT) - plinthH
	tierSpan := usableH / float64(cfg.shelves)
	shelfD := d*0.94 - backT - 0.008
	shelfZ := backZ + backT*0.5 + shelfD*0.5

	bays := make([]mbksShelfBay, 0, cfg.shelves)
	for i := 0; i < cfg.shelves; i++ {
		shelfBottom := plinthH + float64(i)*tierSpan
		frame.AddBox(0, shelfBottom+shelfT*0.5, shelfZ, innerW, shelfT, shelfD)

		yFloor := shelfBottom + shelfT
		nextBottom := plinthH + float64(i+1)*tierSpan
		if i == cfg.shelves-1 {
			nextBottom = bodyTopY - shelfT
		}
		headroom := nextBottom - yFloor
		if headroom > 0.04 {
			bays = append(bays, mbksShelfBay{
				xMin:     -innerW*0.5 + 0.008,
				xMax:     innerW*0.5 - 0.008,
				yFloor:   yFloor,
				headroom: headroom,
				zBack:    backZ + backT*0.5 + 0.008,
				zFront:   d*0.47 - 0.008,
			})
		}
	}
	return bays
}

// mbksBuildIndustrialFrame builds an open metal-angle warehouse/workshop utility rack
// with L-profile steel corner posts, flanged shelves, and tension cross-bracing.
func mbksBuildIndustrialFrame(cfg mbksNormalizedOpts, frame, trim *mbksMeshBuilder) []mbksShelfBay {
	w, d, h := cfg.width, cfg.depth, cfg.height
	flangeW := math.Max(0.026, math.Min(0.045, math.Min(w, d)*0.09))
	flangeT := math.Max(0.005, flangeW*0.18)
	shelfT := math.Max(0.014, math.Min(0.026, h*0.011))
	lipH := math.Max(0.024, shelfT*1.6)
	footH := 0.012

	// Four L-angle corner posts grounded at Y = 0 to Y = h.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Outer corner at (sx*w/2, sz*d/2).
			// X-facing flange along Z.
			fx := sx * (w*0.5 - flangeT*0.5)
			fz := sz * (d*0.5 - flangeW*0.5)
			frame.AddBox(fx, h*0.5, fz, flangeT, h, flangeW)
			// Z-facing flange along X.
			gx := sx * (w*0.5 - flangeW*0.5)
			gz := sz * (d*0.5 - flangeT*0.5)
			frame.AddBox(gx, h*0.5, gz, flangeW, h, flangeT)
			// Rubber/steel foot pad at Y = 0.
			trim.AddBox(gx, footH*0.5, fz, flangeW*1.05, footH, flangeW*1.05)
		}
	}

	// Back diagonal tension struts.
	strutLen := math.Hypot(w-flangeW, h-lipH*2)
	strutAngle := math.Atan2(h-lipH*2, w-flangeW)
	strutW := math.Max(0.012, flangeW*0.35)
	strutT := flangeT * 1.1
	trim.AddOrientedBox(0, h*0.5, -d*0.5+flangeT*1.2, strutLen, strutW, strutT, 0, 0, strutAngle)
	trim.AddOrientedBox(0, h*0.5, -d*0.5+flangeT*1.2, strutLen, strutW, strutT, 0, 0, -strutAngle)

	// Top metal shelf cap at Y = h.
	innerW := w - 2*flangeT
	innerD := d - 2*flangeT
	frame.AddBox(0, h-shelfT*0.5, 0, innerW, shelfT, innerD)

	// Flanged metal shelves.
	footClear := math.Max(0.06, math.Min(0.12, h*0.05))
	usableH := h - shelfT - footClear
	tierSpan := usableH / float64(cfg.shelves)

	bays := make([]mbksShelfBay, 0, cfg.shelves)
	for i := 0; i < cfg.shelves; i++ {
		shelfBottom := footClear + float64(i)*tierSpan
		frame.AddBox(0, shelfBottom+shelfT*0.5, 0, innerW, shelfT, innerD)
		// Front and back stiffening C-channel lips.
		trim.AddBox(0, shelfBottom+shelfT-lipH*0.5, d*0.5-flangeT*0.6, innerW, lipH, flangeT)
		trim.AddBox(0, shelfBottom+shelfT-lipH*0.5, -d*0.5+flangeT*0.6, innerW, lipH, flangeT)

		yFloor := shelfBottom + shelfT
		nextBottom := footClear + float64(i+1)*tierSpan
		if i == cfg.shelves-1 {
			nextBottom = h - shelfT
		}
		headroom := nextBottom - yFloor - lipH*0.5
		if headroom > 0.04 {
			bays = append(bays, mbksShelfBay{
				xMin:     -w*0.5 + flangeW + 0.008,
				xMax:     w*0.5 - flangeW - 0.008,
				yFloor:   yFloor,
				headroom: headroom,
				zBack:    -d*0.5 + flangeW + 0.006,
				zFront:   d*0.5 - flangeT - 0.008,
			})
		}
	}
	return bays
}

// mbksBuildModernFrame builds a clean minimalist Scandinavian/office bookshelf with
// crisp outer panels, inset feet, and alternating vertical cubby dividers.
func mbksBuildModernFrame(cfg mbksNormalizedOpts, frame, trim *mbksMeshBuilder) []mbksShelfBay {
	w, d, h := cfg.width, cfg.depth, cfg.height
	panelT := math.Max(0.018, math.Min(0.032, math.Min(w, h)*0.022))
	footH := math.Max(0.04, math.Min(0.10, h*0.045))
	footW := math.Max(0.026, panelT*1.3)

	// Four clean inset feet grounded at Y = 0.
	fx := w*0.5 - footW*1.6
	fz := d*0.5 - footW*1.4
	if fx < footW {
		fx = w*0.5 - footW*0.5
	}
	if fz < footW*0.5 {
		fz = d*0.5 - footW*0.5
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			trim.AddBox(sx*fx, footH*0.5, sz*fz, footW, footH, footW)
		}
	}

	// Outer box shell: left, right, top panels.
	bodyH := h - footH
	bodyCenterY := footH + bodyH*0.5
	frame.AddBox(-(w-panelT)*0.5, bodyCenterY, 0, panelT, bodyH, d)
	frame.AddBox((w-panelT)*0.5, bodyCenterY, 0, panelT, bodyH, d)
	innerW := w - 2*panelT
	frame.AddBox(0, h-panelT*0.5, 0, innerW, panelT, d)

	// Clean thin recessed back panel.
	backT := math.Max(0.008, panelT*0.45)
	backZ := -d*0.5 + backT*0.5
	frame.AddBox(0, bodyCenterY, backZ, innerW, bodyH-panelT, backT)

	// Horizontal shelves and alternating cubby dividers.
	usableH := bodyH - panelT
	tierSpan := usableH / float64(cfg.shelves)
	shelfD := d - backT
	shelfZ := backZ + backT*0.5 + shelfD*0.5

	bays := make([]mbksShelfBay, 0, cfg.shelves*2)
	for i := 0; i < cfg.shelves; i++ {
		shelfBottom := footH + float64(i)*tierSpan
		frame.AddBox(0, shelfBottom+panelT*0.5, shelfZ, innerW, panelT, shelfD)

		yFloor := shelfBottom + panelT
		nextBottom := footH + float64(i+1)*tierSpan
		if i == cfg.shelves-1 {
			nextBottom = h - panelT
		}
		headroom := nextBottom - yFloor
		if headroom <= 0.04 {
			continue
		}

		// Add an asymmetric vertical cubby divider when the shelf is wide enough.
		if innerW >= 0.45 {
			offsetFrac := 0.14
			if i%2 == 1 {
				offsetFrac = -0.14
			}
			divX := innerW * offsetFrac
			frame.AddBox(divX, yFloor+headroom*0.5, shelfZ, panelT*0.85, headroom, shelfD*0.96)

			halfDiv := panelT * 0.425
			bays = append(bays,
				mbksShelfBay{
					xMin:     -innerW*0.5 + 0.006,
					xMax:     divX - halfDiv - 0.006,
					yFloor:   yFloor,
					headroom: headroom,
					zBack:    backZ + backT*0.5 + 0.006,
					zFront:   d*0.5 - 0.006,
				},
				mbksShelfBay{
					xMin:     divX + halfDiv + 0.006,
					xMax:     innerW*0.5 - 0.006,
					yFloor:   yFloor,
					headroom: headroom,
					zBack:    backZ + backT*0.5 + 0.006,
					zFront:   d*0.5 - 0.006,
				},
			)
		} else {
			bays = append(bays, mbksShelfBay{
				xMin:     -innerW*0.5 + 0.006,
				xMax:     innerW*0.5 - 0.006,
				yFloor:   yFloor,
				headroom: headroom,
				zBack:    backZ + backT*0.5 + 0.006,
				zFront:   d*0.5 - 0.006,
			})
		}
	}
	return bays
}

func mbksPopulateBays(
	cfg mbksNormalizedOpts,
	bays []mbksShelfBay,
	rng *mbksRNG,
	covers [3]*mbksMeshBuilder,
	pages *mbksMeshBuilder,
	trim *mbksMeshBuilder,
) int {
	totalBooks := 0
	for _, bay := range bays {
		bayW := bay.xMax - bay.xMin
		bayD := bay.zFront - bay.zBack
		if bayW < 0.05 || bayD < 0.05 || bay.headroom < 0.08 {
			continue
		}

		// Style-specific book proportion ranges.
		minThick, maxThick := 0.020, 0.044
		minHFrac, maxHFrac := 0.54, 0.86
		tiltChance := 0.12
		stackChance := 0.14
		scrollChance := 0.0
		switch cfg.style {
		case "wizard":
			minThick, maxThick = 0.028, 0.058
			minHFrac, maxHFrac = 0.62, 0.90
			tiltChance = 0.10
			stackChance = 0.18
			scrollChance = 0.08
		case "tavern":
			minThick, maxThick = 0.024, 0.048
			minHFrac, maxHFrac = 0.50, 0.80
			tiltChance = 0.16
			stackChance = 0.22
			scrollChance = 0.16
		case "industrial":
			minThick, maxThick = 0.026, 0.052
			minHFrac, maxHFrac = 0.58, 0.82
			tiltChance = 0.04
			stackChance = 0.24
		case "modern":
			minThick, maxThick = 0.018, 0.036
			minHFrac, maxHFrac = 0.52, 0.78
			tiltChance = 0.05
			stackChance = 0.18
		}

		cursorX := bay.xMin
		// Optional leading gap for lower fill densities.
		if cfg.fill < 0.95 && rng.Float64() > cfg.fill {
			cursorX += (0.04 + rng.Float64()*0.10) * (1.0 - cfg.fill*0.5)
		}

		for cursorX+minThick <= bay.xMax {
			remX := bay.xMax - cursorX

			// Decide whether to leave a gap based on fill density.
			if rng.Float64() > cfg.fill {
				gap := minThick * (1.0 + rng.Float64()*2.2)
				cursorX += gap
				continue
			}

			// Optional scroll bundle in tavern/wizard styles.
			if scrollChance > 0 && remX >= 0.09 && rng.Float64() < scrollChance {
				placed := mbksAddScrollCluster(cursorX, bay, rng, pages, trim)
				if placed > 0 {
					totalBooks += placed
					cursorX += 0.09 + rng.Float64()*0.02
					continue
				}
			}

			// Optional horizontal book stack.
			stackW := math.Min(remX, math.Min(bay.headroom*0.78, 0.14+rng.Float64()*0.08))
			if remX >= 0.11 && stackW >= 0.10 && rng.Float64() < stackChance {
				count := 2 + int(rng.Float64()*3)
				curY := bay.yFloor
				placedInStack := 0
				for s := 0; s < count; s++ {
					bw := stackW * (1.0 - float64(s)*0.06)
					bt := minThick + rng.Float64()*(maxThick-minThick)*0.85
					if curY+bt > bay.yFloor+bay.headroom-0.015 {
						break
					}
					bd := bayD * (0.58 + rng.Float64()*0.26)
					bz := bay.zFront - bd*0.5 - rng.Float64()*math.Min(0.02, (bayD-bd)*0.4)
					cover := covers[mbksPickCoverIndex(rng)]
					mbksAddHorizontalBook(cursorX+stackW*0.5, curY, bz, bw, bt, bd, cover, pages)
					curY += bt
					placedInStack++
				}
				if placedInStack > 0 {
					totalBooks += placedInStack
					cursorX += stackW + 0.010
					continue
				}
			}

			// Standard upright (or slightly leaning) book.
			thick := minThick + rng.Float64()*(maxThick-minThick)
			if thick > remX {
				if remX < minThick*0.7 {
					break
				}
				thick = remX
			}
			bh := bay.headroom * (minHFrac + rng.Float64()*(maxHFrac-minHFrac))
			if bh > bay.headroom-0.012 {
				bh = bay.headroom - 0.012
			}
			bd := bayD * (0.56 + rng.Float64()*0.30)
			// Align spines near the front with slight natural depth jitter.
			zJitter := rng.Float64() * math.Min(0.028, (bayD-bd)*0.5)
			bz := bay.zFront - bd*0.5 - zJitter

			// Check if we can give this book a slight natural lean without clipping.
			tilt := 0.0
			extraX := 0.0
			if rng.Float64() < tiltChance {
				candTilt := 0.08 + rng.Float64()*0.12 // ~4.5 to 11.5 degrees
				span := thick*math.Cos(candTilt) + bh*math.Sin(candTilt)
				topY := thick*math.Sin(candTilt) + bh*math.Cos(candTilt)
				if cursorX+span <= bay.xMax-0.004 && topY <= bay.headroom-0.010 {
					tilt = -candTilt // lean right (+X)
					extraX = span - thick
				}
			}

			cover := covers[mbksPickCoverIndex(rng)]
			if tilt != 0 {
				mbksAddTiltedBook(cursorX, bay.yFloor, bz, thick, bh, bd, tilt, cover, pages)
				cursorX += thick + extraX + 0.005
			} else {
				mbksAddUprightBook(cursorX+thick*0.5, bay.yFloor, bz, thick, bh, bd, cover, pages)
				cursorX += thick + 0.002 + rng.Float64()*0.003
			}
			totalBooks++
		}
	}
	return totalBooks
}

func mbksPickCoverIndex(rng *mbksRNG) int {
	u := rng.Float64()
	if u < 0.42 {
		return 0
	}
	if u < 0.80 {
		return 1
	}
	return 2
}

// mbksAddUprightBook adds a hardcover book standing on yFloor, centered at (cx, bz) with spine facing +Z.
func mbksAddUprightBook(cx, yFloor, cz, thick, height, depth float64, cover, pages *mbksMeshBuilder) {
	coverT := math.Max(0.0025, math.Min(0.005, thick*0.14))
	pageW := thick - 2*coverT
	pageH := height - 2*coverT
	pageD := depth - coverT
	cy := yFloor + height*0.5

	if pageW <= 0.002 || pageH <= 0.01 || pageD <= 0.01 {
		cover.AddBox(cx, cy, cz, thick, height, depth)
		return
	}

	// Left cover board (-X), right cover board (+X), and spine (+Z).
	cover.AddBox(cx-thick*0.5+coverT*0.5, cy, cz, coverT, height, depth)
	cover.AddBox(cx+thick*0.5-coverT*0.5, cy, cz, coverT, height, depth)
	cover.AddBox(cx, cy, cz+depth*0.5-coverT*0.5, pageW, height, coverT)

	// Inset cream page block (no coplanar overlap with cover boards).
	pages.AddBox(cx, cy, cz-coverT*0.5, pageW, pageH, pageD)
}

// mbksAddTiltedBook places a book leaning around its bottom-left edge so it stays above yFloor.
func mbksAddTiltedBook(xLeft, yFloor, cz, thick, height, depth, rotZ float64, cover, pages *mbksMeshBuilder) {
	// For rotZ < 0 (leaning right), pivot around bottom-right or compute rotated center above yFloor.
	absA := math.Abs(rotZ)
	cosA, sinA := math.Cos(absA), math.Sin(absA)
	// Bounding extents of rotated rectangle (thick x height):
	spanX := thick*cosA + height*sinA
	spanY := thick*sinA + height*cosA
	cx := xLeft + spanX*0.5
	cy := yFloor + spanY*0.5

	coverT := math.Max(0.0025, math.Min(0.005, thick*0.14))
	pageW := thick - 2*coverT
	pageH := height - 2*coverT
	pageD := depth - coverT

	if pageW <= 0.002 || pageH <= 0.01 || pageD <= 0.01 {
		cover.AddOrientedBox(cx, cy, cz, thick, height, depth, 0, 0, rotZ)
		return
	}

	// Transform local offsets by rotZ around Z.
	addSub := func(dst *mbksMeshBuilder, lx, ly, lz, sx, sy, sz float64) {
		v := mbksRotateXYZ([3]float64{lx, ly, lz}, 0, 0, rotZ)
		dst.AddOrientedBox(cx+v[0], cy+v[1], cz+v[2], sx, sy, sz, 0, 0, rotZ)
	}
	addSub(cover, -thick*0.5+coverT*0.5, 0, 0, coverT, height, depth)
	addSub(cover, thick*0.5-coverT*0.5, 0, 0, coverT, height, depth)
	addSub(cover, 0, 0, depth*0.5-coverT*0.5, pageW, height, coverT)
	addSub(pages, 0, 0, -coverT*0.5, pageW, pageH, pageD)
}

// mbksAddHorizontalBook places a hardcover book lying flat on yFloor, spine facing +Z.
func mbksAddHorizontalBook(cx, yFloor, cz, width, thick, depth float64, cover, pages *mbksMeshBuilder) {
	coverT := math.Max(0.0025, math.Min(0.005, thick*0.16))
	pageH := thick - 2*coverT
	pageW := width - 2*coverT
	pageD := depth - coverT
	cy := yFloor + thick*0.5

	if pageH <= 0.002 || pageW <= 0.01 || pageD <= 0.01 {
		cover.AddBox(cx, cy, cz, width, thick, depth)
		return
	}

	// Bottom cover, top cover, and front spine (+Z).
	cover.AddBox(cx, yFloor+coverT*0.5, cz, width, coverT, depth)
	cover.AddBox(cx, yFloor+thick-coverT*0.5, cz, width, coverT, depth)
	cover.AddBox(cx, cy, cz+depth*0.5-coverT*0.5, width, pageH, coverT)

	// Inset page block.
	pages.AddBox(cx, cy, cz-coverT*0.5, pageW, pageH, pageD)
}

// mbksAddScrollCluster places 2-3 rolled parchment scrolls stacked in a small pyramid.
func mbksAddScrollCluster(xLeft float64, bay mbksShelfBay, rng *mbksRNG, pages, trim *mbksMeshBuilder) int {
	bayD := bay.zFront - bay.zBack
	r := 0.016 + rng.Float64()*0.005
	if r*4.5 > bay.headroom {
		return 0
	}
	scrollLen := bayD * (0.68 + rng.Float64()*0.20)
	cz := bay.zFront - scrollLen*0.5 - 0.008

	// Two bottom scrolls + one resting on top.
	x1 := xLeft + r + 0.004
	x2 := x1 + 2*r + 0.003
	if x2+r > bay.xMax {
		return 0
	}
	y1 := bay.yFloor + r
	pages.AddCylinderZ(x1, y1, cz, r, scrollLen, 10)
	trim.AddCylinderZ(x1, y1, cz, r*1.06, 0.014, 10)

	pages.AddCylinderZ(x2, y1, cz, r, scrollLen*0.95, 10)
	trim.AddCylinderZ(x2, y1, cz, r*1.06, 0.014, 10)

	yTop := bay.yFloor + r + r*math.Sqrt(3)
	if yTop+r < bay.yFloor+bay.headroom-0.01 {
		xTop := (x1 + x2) * 0.5
		pages.AddCylinderZ(xTop, yTop, cz, r*0.95, scrollLen*0.92, 10)
		trim.AddCylinderZ(xTop, yTop, cz, r*1.01, 0.014, 10)
		return 3
	}
	return 2
}

func mbksRotateXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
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
	return [3]float64{x, y, z}
}

type mbksRNG struct {
	state uint64
}

func mbksNewRNG(seed int64) *mbksRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbksRNG{state: s}
}

func (r *mbksRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbksRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mbksNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbksComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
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
	return bMin, bMax
}

func mbksCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbksCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbksCleanZero(v[0]), mbksCleanZero(v[1]), mbksCleanZero(v[2])}
}

func mbksIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbksClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mbksScaleRGB(c [3]float64, k float64) [3]float64 {
	return [3]float64{mbksClamp01(c[0] * k), mbksClamp01(c[1] * k), mbksClamp01(c[2] * k)}
}

func mbksParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mbksSRGBToLinear(float64(r) / 255.0),
		mbksSRGBToLinear(float64(g) / 255.0),
		mbksSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbksSRGBToLinear(c float64) float64 {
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

func mbksWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbookshelf-*.tmp")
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
