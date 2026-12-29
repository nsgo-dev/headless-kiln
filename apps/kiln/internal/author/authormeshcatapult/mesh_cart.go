package authormeshcatapult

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

// Supported procedural cart styles for BuildMeshCart and WriteMeshCartGLB.
const (
	MeshCartStyleHandcart    = "handcart"
	MeshCartStyleWagon       = "wagon"
	MeshCartStyleMinecart    = "minecart"
	MeshCartStyleWheelbarrow = "wheelbarrow"
	MeshCartStyleFlatbed     = "flatbed"
)

const (
	mcrtwDefaultStyle       = MeshCartStyleHandcart
	mcrtwDefaultLength      = 1.8
	mcrtwDefaultWidth       = 1.0
	mcrtwDefaultWheelRadius = 0.42
	mcrtwDefaultSpokes      = 8
	mcrtwDefaultCanopy      = true
	mcrtwDefaultWoodColor   = "#8b5a2b"
	mcrtwDefaultMetalColor  = "#3e434a"
	mcrtwDefaultCanopyColor = "#d9cfb8"
	mcrtwDefaultSeed        = int64(1)

	mcrtwMinSpokes = 3
	mcrtwMaxSpokes = 32
)

// MeshCartStyles returns all supported cart styles in canonical order.
func MeshCartStyles() []string {
	return []string{
		MeshCartStyleHandcart,
		MeshCartStyleWagon,
		MeshCartStyleMinecart,
		MeshCartStyleWheelbarrow,
		MeshCartStyleFlatbed,
	}
}

// MeshCartOptions configures procedural cart and wagon prop generation.
type MeshCartOptions struct {
	Style       string
	Length      float64
	Width       float64
	WheelRadius float64
	Spokes      int
	Canopy      bool
	WoodColor   string
	MetalColor  string
	CanopyColor string
	Seed        int64
}

// DefaultMeshCartOptions returns the default options for procedural cart generation.
func DefaultMeshCartOptions() MeshCartOptions {
	return MeshCartOptions{
		Style:       mcrtwDefaultStyle,
		Length:      mcrtwDefaultLength,
		Width:       mcrtwDefaultWidth,
		WheelRadius: mcrtwDefaultWheelRadius,
		Spokes:      mcrtwDefaultSpokes,
		Canopy:      mcrtwDefaultCanopy,
		WoodColor:   mcrtwDefaultWoodColor,
		MetalColor:  mcrtwDefaultMetalColor,
		CanopyColor: mcrtwDefaultCanopyColor,
		Seed:        mcrtwDefaultSeed,
	}
}

// MeshCartReport summarizes a BuildMeshCart or WriteMeshCartGLB run.
type MeshCartReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	WheelRadius float64    `json:"wheelRadius"`
	Spokes      int        `json:"spokes"`
	Canopy      bool       `json:"canopy"`
	Seed        int64      `json:"seed"`
	Meshes      int        `json:"meshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrtwNormalizedOpts struct {
	style       string
	length      float64
	width       float64
	wheelRadius float64
	spokes      int
	canopy      bool
	woodColor   [3]float64
	metalColor  [3]float64
	canopyColor [3]float64
	seed        int64
}

func mcrtwNormalizeOptions(opts MeshCartOptions) (mcrtwNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrtwDefaultStyle
	}
	switch style {
	case MeshCartStyleHandcart, MeshCartStyleWagon, MeshCartStyleMinecart, MeshCartStyleWheelbarrow, MeshCartStyleFlatbed:
	default:
		return mcrtwNormalizedOpts{}, fmt.Errorf("gen mesh cart: unsupported style %q (want handcart, wagon, minecart, wheelbarrow, or flatbed)", opts.Style)
	}

	if !mcrtwIsPosFinite(opts.Length) {
		return mcrtwNormalizedOpts{}, fmt.Errorf("gen mesh cart: length must be finite and > 0, got %v", opts.Length)
	}
	if !mcrtwIsPosFinite(opts.Width) {
		return mcrtwNormalizedOpts{}, fmt.Errorf("gen mesh cart: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcrtwIsPosFinite(opts.WheelRadius) {
		return mcrtwNormalizedOpts{}, fmt.Errorf("gen mesh cart: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	if opts.Spokes < mcrtwMinSpokes || opts.Spokes > mcrtwMaxSpokes {
		return mcrtwNormalizedOpts{}, fmt.Errorf("gen mesh cart: spokes must be in [%d, %d], got %d", mcrtwMinSpokes, mcrtwMaxSpokes, opts.Spokes)
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = mcrtwDefaultWoodColor
	}
	woodColor, err := mcrtwParseHexRGBLinear(woodHex)
	if err != nil {
		return mcrtwNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = mcrtwDefaultMetalColor
	}
	metalColor, err := mcrtwParseHexRGBLinear(metalHex)
	if err != nil {
		return mcrtwNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	canopyHex := strings.TrimSpace(opts.CanopyColor)
	if canopyHex == "" {
		canopyHex = mcrtwDefaultCanopyColor
	}
	canopyColor, err := mcrtwParseHexRGBLinear(canopyHex)
	if err != nil {
		return mcrtwNormalizedOpts{}, diag.Usagef("-canopy-color: %v", err)
	}

	return mcrtwNormalizedOpts{
		style:       style,
		length:      opts.Length,
		width:       opts.Width,
		wheelRadius: opts.WheelRadius,
		spokes:      opts.Spokes,
		canopy:      opts.Canopy,
		woodColor:   woodColor,
		metalColor:  metalColor,
		canopyColor: canopyColor,
		seed:        opts.Seed,
	}, nil
}

// BuildMeshCart constructs a deterministic procedural cart, wagon, minecart,
// wheelbarrow, or cargo flatbed scene model grounded at Y = 0.
func BuildMeshCart(opts MeshCartOptions) (*scenemodel.Built, MeshCartReport, error) {
	cfg, err := mcrtwNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCartReport{}, err
	}

	rng := mcrtwNewRNG(cfg.seed)
	var bs mcrtwBuilderSet

	switch cfg.style {
	case MeshCartStyleHandcart:
		mcrtwBuildHandcart(&bs, cfg, rng)
	case MeshCartStyleWagon:
		mcrtwBuildWagon(&bs, cfg, rng)
	case MeshCartStyleMinecart:
		mcrtwBuildMinecart(&bs, cfg, rng)
	case MeshCartStyleWheelbarrow:
		mcrtwBuildWheelbarrow(&bs, cfg, rng)
	case MeshCartStyleFlatbed:
		mcrtwBuildFlatbed(&bs, cfg, rng)
	}

	mcrtwGroundAll(&bs)

	type mcrtwSlot struct {
		name        string
		builder     *mcrtwMeshBuilder
		color       [3]float64
		roughness   float32
		metallic    float32
		doubleSided bool
	}

	slots := []mcrtwSlot{
		{
			name:        "cart_wood",
			builder:     &bs.wood,
			color:       cfg.woodColor,
			roughness:   0.78,
			metallic:    0.0,
			doubleSided: false,
		},
		{
			name:        "cart_metal",
			builder:     &bs.metal,
			color:       cfg.metalColor,
			roughness:   0.42,
			metallic:    0.85,
			doubleSided: false,
		},
		{
			name:        "cart_canopy",
			builder:     &bs.canopy,
			color:       cfg.canopyColor,
			roughness:   0.90,
			metallic:    0.0,
			doubleSided: true,
		},
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
		hasBounds  bool
		bMin, bMax [3]float64
		nextID     uint32
	)

	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		for _, p := range mesh.Positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if !hasBounds {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				hasBounds = true
				continue
			}
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}

		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			DoubleSided: sl.doubleSided,
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshCartReport{}, fmt.Errorf("gen mesh cart: style %q produced no geometry", cfg.style)
	}

	nodeName := "cart_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshCartReport{}, fmt.Errorf("gen mesh cart: build scene graph: %w", err)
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

	canopyApplied := cfg.style == MeshCartStyleWagon && cfg.canopy
	rep := MeshCartReport{
		Style:       cfg.style,
		Length:      cfg.length,
		Width:       cfg.width,
		WheelRadius: cfg.wheelRadius,
		Spokes:      cfg.spokes,
		Canopy:      canopyApplied,
		Seed:        cfg.seed,
		Meshes:      len(parts),
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		BoundsMin:   mcrtwCleanVec3(bMin),
		BoundsMax:   mcrtwCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCartGLB generates a procedural cart mesh and writes it atomically to outPath.
func WriteMeshCartGLB(outPath string, opts MeshCartOptions) (MeshCartReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCartReport{}, errors.New("gen mesh cart: output path is required")
	}

	built, rep, err := BuildMeshCart(opts)
	if err != nil {
		return MeshCartReport{}, err
	}

	glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCartReport{}, fmt.Errorf("gen mesh cart: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCartReport{}, fmt.Errorf("gen mesh cart: mkdir: %w", err)
	}
	if err := mcrtwWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCartReport{}, fmt.Errorf("gen mesh cart: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Meshes = glbRep.Meshes
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry builders
// -----------------------------------------------------------------------------

type mcrtwMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mcrtwBuilderSet struct {
	wood   mcrtwMeshBuilder
	metal  mcrtwMeshBuilder
	canopy mcrtwMeshBuilder
}

func (bs *mcrtwBuilderSet) All() []*mcrtwMeshBuilder {
	return []*mcrtwMeshBuilder{&bs.wood, &bs.metal, &bs.canopy}
}

func mcrtwGroundAll(bs *mcrtwBuilderSet) {
	minY := math.Inf(1)
	for _, b := range bs.All() {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, b := range bs.All() {
		for i := range b.pos {
			b.pos[i].Y += shift
		}
	}
}

func (b *mcrtwMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := mcrtwSub(c, a)
	ac := mcrtwSub(d, a)
	cr := mcrtwCross(ab, ac)
	if mcrtwLen(cr) < 1e-12 {
		return
	}
	n := mcrtwNorm(cr)
	base := uint32(len(b.pos))
	nv := mcrtwToVec3(n)
	b.pos = append(b.pos, mcrtwToVec3(a), mcrtwToVec3(c), mcrtwToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		mcrtwPlanarUV(a, n, uvScale),
		mcrtwPlanarUV(c, n, uvScale),
		mcrtwPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mcrtwMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := mcrtwSub(c, a)
	ad := mcrtwSub(e, a)
	cr := mcrtwCross(ab, ad)
	if mcrtwLen(cr) < 1e-12 {
		return
	}
	n := mcrtwNorm(cr)
	base := uint32(len(b.pos))
	nv := mcrtwToVec3(n)
	b.pos = append(b.pos, mcrtwToVec3(a), mcrtwToVec3(c), mcrtwToVec3(d), mcrtwToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		mcrtwPlanarUV(a, n, uvScale),
		mcrtwPlanarUV(c, n, uvScale),
		mcrtwPlanarUV(d, n, uvScale),
		mcrtwPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mcrtwMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}
	const uv = 1.0
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	// +Z front
	b.AddQuad(p001, p101, p111, p011, uv)
	// -Z back
	b.AddQuad(p100, p000, p010, p110, uv)
	// +X right
	b.AddQuad(p101, p100, p110, p111, uv)
	// -X left
	b.AddQuad(p000, p001, p011, p010, uv)
	// +Y top
	b.AddQuad(p011, p111, p110, p010, uv)
	// -Y bottom
	b.AddQuad(p000, p100, p101, p001, uv)
}

// addBeamBetween builds a rectangular beam of width w and height h from p0 to p1.
func (b *mcrtwMeshBuilder) AddBeamBetween(p0, p1 [3]float64, w, h float64) {
	dir := mcrtwSub(p1, p0)
	length := mcrtwLen(dir)
	if length < 1e-7 || w < 1e-7 || h < 1e-7 {
		return
	}
	zAxis := mcrtwScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(mcrtwDot(zAxis, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	xAxis := mcrtwNorm(mcrtwCross(up, zAxis))
	yAxis := mcrtwCross(zAxis, xAxis)

	center := mcrtwScale(mcrtwAdd(p0, p1), 0.5)
	b.AddOrientedBox(center, xAxis, yAxis, zAxis, w*0.5, h*0.5, length*0.5)
}

func (b *mcrtwMeshBuilder) AddOrientedBox(center, xAxis, yAxis, zAxis [3]float64, hx, hy, hz float64) {
	if hx < 1e-7 || hy < 1e-7 || hz < 1e-7 {
		return
	}
	// Ensure right-handed frame so all quads face strictly outward.
	if mcrtwDot(mcrtwCross(xAxis, yAxis), zAxis) < 0 {
		zAxis = mcrtwScale(zAxis, -1)
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + xAxis[0]*sx*hx + yAxis[0]*sy*hy + zAxis[0]*sz*hz,
			center[1] + xAxis[1]*sx*hx + yAxis[1]*sy*hy + zAxis[1]*sz*hz,
			center[2] + xAxis[2]*sx*hx + yAxis[2]*sy*hy + zAxis[2]*sz*hz,
		}
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	const uv = 1.0
	b.AddQuad(p001, p101, p111, p011, uv) // +Z
	b.AddQuad(p100, p000, p010, p110, uv) // -Z
	b.AddQuad(p101, p100, p110, p111, uv) // +X
	b.AddQuad(p000, p001, p011, p010, uv) // -X
	b.AddQuad(p011, p111, p110, p010, uv) // +Y
	b.AddQuad(p000, p100, p101, p001, uv) // -Y
}

// addHexahedron builds a general convex 8-corner solid (bottom 4 CCW looking from +Y,
// top 4 CCW looking from +Y). Corners: b0(-x,-z), b1(+x,-z), b2(+x,+z), b3(-x,+z) and t0..t3.
func (b *mcrtwMeshBuilder) AddHexahedron(b0, b1, b2, b3, t0, t1, t2, t3 [3]float64) {
	const uv = 1.0
	// Bottom (-Y)
	b.AddQuad(b0, b1, b2, b3, uv)
	// Top (+Y)
	b.AddQuad(t3, t2, t1, t0, uv)
	// Front (+Z): b3, b2, t2, t3
	b.AddQuad(b3, b2, t2, t3, uv)
	// Back (-Z): b1, b0, t0, t1
	b.AddQuad(b1, b0, t0, t1, uv)
	// Right (+X): b2, b1, t1, t2
	b.AddQuad(b2, b1, t1, t2, uv)
	// Left (-X): b0, b3, t3, t0
	b.AddQuad(b0, b3, t3, t0, uv)
}

func (b *mcrtwMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mcrtwSub(p1, p0)
	length := mcrtwLen(axis)
	if length < 1e-7 {
		return
	}
	dir := mcrtwScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mcrtwDot(dir, ref)) > 0.95 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := mcrtwNorm(mcrtwCross(ref, dir))
	vAxis := mcrtwCross(dir, uAxis)

	// Side surface with outward normals.
	slope := (r0 - r1) / length
	ring0 := make([][3]float64, segs+1)
	ring1 := make([][3]float64, segs+1)
	nrms := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcrtwAdd(mcrtwScale(uAxis, ca), mcrtwScale(vAxis, sa))
		ring0[i] = mcrtwAdd(p0, mcrtwScale(radial, r0))
		ring1[i] = mcrtwAdd(p1, mcrtwScale(radial, r1))
		nrms[i] = mcrtwNorm(mcrtwAdd(radial, mcrtwScale(dir, slope)))
	}

	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float32(float64(i) / float64(segs))
		nv := mcrtwToVec3(nrms[i])
		b.pos = append(b.pos, mcrtwToVec3(ring0[i]), mcrtwToVec3(ring1[i]))
		b.nrm = append(b.nrm, nv, nv)
		b.uv = append(b.uv,
			math3d.Vec2{X: u, Y: 0},
			math3d.Vec2{X: u, Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Cross(ring0[i+1]-ring0[i], ring1[i]-ring0[i]) aligns with radial outward.
		b.idx = append(b.idx, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-7 {
		negDir := mcrtwScale(dir, -1)
		cBase := uint32(len(b.pos))
		nv := mcrtwToVec3(negDir)
		b.pos = append(b.pos, mcrtwToVec3(p0))
		b.nrm = append(b.nrm, nv)
		b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			b.pos = append(b.pos, mcrtwToVec3(ring0[i]))
			b.nrm = append(b.nrm, nv)
			b.uv = append(b.uv, math3d.Vec2{
				X: float32(0.5 + 0.5*math.Cos(ang)),
				Y: float32(0.5 + 0.5*math.Sin(ang)),
			})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.idx = append(b.idx, cBase, cBase+1+uint32(next), cBase+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-7 {
		cBase := uint32(len(b.pos))
		nv := mcrtwToVec3(dir)
		b.pos = append(b.pos, mcrtwToVec3(p1))
		b.nrm = append(b.nrm, nv)
		b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			b.pos = append(b.pos, mcrtwToVec3(ring1[i]))
			b.nrm = append(b.nrm, nv)
			b.uv = append(b.uv, math3d.Vec2{
				X: float32(0.5 + 0.5*math.Cos(ang)),
				Y: float32(0.5 + 0.5*math.Sin(ang)),
			})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.idx = append(b.idx, cBase, cBase+1+uint32(i), cBase+1+uint32(next))
		}
	}
}

// addWheelRingX builds a rectangular-section annular ring centered at center with
// its rotational axis along X. The ring starts at angle -pi/2 so a vertex sits
// at the exact bottom Y = center[1] - outerR.
func (b *mcrtwMeshBuilder) addWheelRingX(center [3]float64, innerR, outerR, halfWidth float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	xL := center[0] - halfWidth
	xR := center[0] + halfWidth
	for i := 0; i < segs; i++ {
		a0 := -math.Pi*0.5 + float64(i)/float64(segs)*2*math.Pi
		a1 := -math.Pi*0.5 + float64(i+1)/float64(segs)*2*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// 8 corners of the annular sector in (X, Y, Z) with Y = sin, Z = cos.
		outL0 := [3]float64{xL, center[1] + outerR*s0, center[2] + outerR*c0}
		outL1 := [3]float64{xL, center[1] + outerR*s1, center[2] + outerR*c1}
		outR0 := [3]float64{xR, center[1] + outerR*s0, center[2] + outerR*c0}
		outR1 := [3]float64{xR, center[1] + outerR*s1, center[2] + outerR*c1}

		inL0 := [3]float64{xL, center[1] + innerR*s0, center[2] + innerR*c0}
		inL1 := [3]float64{xL, center[1] + innerR*s1, center[2] + innerR*c1}
		inR0 := [3]float64{xR, center[1] + innerR*s0, center[2] + innerR*c0}
		inR1 := [3]float64{xR, center[1] + innerR*s1, center[2] + innerR*c1}

		// Outer tread (outward radial)
		b.AddQuad(outL0, outR0, outR1, outL1, 1.0)
		// Inner rim (inward toward hub)
		b.AddQuad(inL1, inR1, inR0, inL0, 1.0)
		// +X face
		b.AddQuad(inR0, inR1, outR1, outR0, 1.0)
		// -X face
		b.AddQuad(outL0, outL1, inL1, inL0, 1.0)
	}
}

// mcrtwAddSpokedWheel constructs a medieval iron-rimmed spoked wooden wheel
// centered at center, rolling in the Y-Z plane with axle along X.
func mcrtwAddSpokedWheel(bs *mcrtwBuilderSet, center [3]float64, radius, rimWidth float64, spokes int, rng *mcrtwRNG) {
	segs := max(24, spokes*3)
	tireThick := math.Max(0.012, radius*0.04)
	felloeH := math.Max(0.032, radius*0.13)
	outerWoodR := radius - tireThick
	innerWoodR := math.Max(radius*0.28, outerWoodR-felloeH)

	// Outer forged-iron tire band.
	bs.metal.addWheelRingX(center, outerWoodR, radius, rimWidth*0.5+0.004, segs)
	// Wooden felloe ring.
	bs.wood.addWheelRingX(center, innerWoodR, outerWoodR+0.002, rimWidth*0.5, segs)

	// Wooden hub barrel.
	hubR := math.Max(0.045, radius*0.19)
	hubHalfW := rimWidth * 0.85
	bs.wood.AddCylinderBetween(
		[3]float64{center[0] - hubHalfW, center[1], center[2]},
		[3]float64{center[0] + hubHalfW, center[1], center[2]},
		hubR, hubR, 14, true, true,
	)

	// Iron hub reinforcement bands and axle end cap.
	bandW := rimWidth * 0.16
	for _, sign := range []float64{-1, 1} {
		bx0 := center[0] + sign*(hubHalfW-bandW*1.1)
		bx1 := center[0] + sign*(hubHalfW+0.004)
		if bx0 > bx1 {
			bx0, bx1 = bx1, bx0
		}
		bs.metal.AddCylinderBetween(
			[3]float64{bx0, center[1], center[2]},
			[3]float64{bx1, center[1], center[2]},
			hubR+0.007, hubR+0.007, 14, true, true,
		)
	}
	bs.metal.AddCylinderBetween(
		[3]float64{center[0] - hubHalfW - 0.025, center[1], center[2]},
		[3]float64{center[0] + hubHalfW + 0.025, center[1], center[2]},
		hubR*0.42, hubR*0.42, 10, true, true,
	)

	// Radial wooden spokes.
	spokeR0 := math.Max(0.011, radius*0.045)
	spokeR1 := spokeR0 * 0.78
	phase := rng.RangeF(-0.08, 0.08)
	for i := 0; i < spokes; i++ {
		ang := phase + float64(i)/float64(spokes)*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{center[0], center[1] + (hubR*0.85)*sa, center[2] + (hubR*0.85)*ca}
		p1 := [3]float64{center[0], center[1] + (innerWoodR+0.01)*sa, center[2] + (innerWoodR+0.01)*ca}
		bs.wood.AddCylinderBetween(p0, p1, spokeR0, spokeR1, 8, false, false)
	}
}

// mcrtwAddFlangedRailWheel builds a cast-steel flanged minecart rail wheel.
// flangeSide is -1 (flange on -X inner side) or +1 (flange on +X inner side).
func mcrtwAddFlangedRailWheel(bs *mcrtwBuilderSet, center [3]float64, radius, treadW, flangeSide float64) {
	segs := 24
	treadR := radius * 0.88
	flangeW := treadW * 0.28

	// Main steel wheel tread.
	bs.metal.addWheelRingX(center, treadR*0.32, treadR, treadW*0.5, segs)
	// Recessed center web.
	bs.metal.AddCylinderBetween(
		[3]float64{center[0] - treadW*0.26, center[1], center[2]},
		[3]float64{center[0] + treadW*0.26, center[1], center[2]},
		treadR*0.62, treadR*0.62, segs, true, true,
	)
	// Inner rail flange lip (touches Y = center[1] - radius).
	flangeCenter := [3]float64{center[0] + flangeSide*(treadW*0.5+flangeW*0.42), center[1], center[2]}
	bs.metal.addWheelRingX(flangeCenter, treadR*0.65, radius, flangeW*0.5, segs)
	// Central hub boss.
	bs.metal.AddCylinderBetween(
		[3]float64{center[0] - treadW*0.72, center[1], center[2]},
		[3]float64{center[0] + treadW*0.72, center[1], center[2]},
		radius*0.26, radius*0.26, 12, true, true,
	)
}

func mcrtwAddPlankDeck(b *mcrtwMeshBuilder, x0, x1, yBot, yTop, z0, z1 float64, count int, rng *mcrtwRNG) {
	if count < 2 {
		count = 2
	}
	span := x1 - x0
	gap := math.Min(0.012, span*0.015)
	plankW := (span - gap*float64(count-1)) / float64(count)
	for i := 0; i < count; i++ {
		px0 := x0 + float64(i)*(plankW+gap)
		px1 := px0 + plankW
		dy := rng.RangeF(-0.003, 0.003)
		b.AddBox(px0, yBot, z0, px1, yTop+dy, z1)
	}
}

// -----------------------------------------------------------------------------
// 1. handcart: 2-wheeled medieval merchant wooden handcart
// -----------------------------------------------------------------------------

func mcrtwBuildHandcart(bs *mcrtwBuilderSet, cfg mcrtwNormalizedOpts, rng *mcrtwRNG) {
	L, W, R := cfg.length, cfg.width, cfg.wheelRadius
	hL, hW := L*0.5, W*0.5
	rimW := math.Max(0.055, R*0.16)
	axleZ := -L * 0.06
	wheelX := hW + rimW*0.95

	// Two spoked iron-rimmed wheels.
	mcrtwAddSpokedWheel(bs, [3]float64{-wheelX, R, axleZ}, R, rimW, cfg.spokes, rng)
	mcrtwAddSpokedWheel(bs, [3]float64{+wheelX, R, axleZ}, R, rimW, cfg.spokes, rng)

	// Axle shaft and wooden bolster beam.
	axleR := math.Max(0.022, R*0.065)
	bs.metal.AddCylinderBetween(
		[3]float64{-wheelX - rimW*0.9, R, axleZ},
		[3]float64{+wheelX + rimW*0.9, R, axleZ},
		axleR, axleR, 12, true, true,
	)
	bolsterY0 := R + axleR*0.6
	bolsterY1 := bolsterY0 + 0.075
	bs.wood.AddBox(-hW*0.95, bolsterY0, axleZ-0.055, hW*0.95, bolsterY1, axleZ+0.055)

	// Iron axle U-straps clamping axle to bolster.
	for _, sx := range []float64{-hW * 0.68, hW * 0.68} {
		bs.metal.AddBox(sx-0.025, R-axleR-0.012, axleZ-0.045, sx+0.025, bolsterY1+0.01, axleZ+0.045)
	}

	// Longitudinal chassis rails (extending forward into pull shafts).
	bedY := bolsterY1 + 0.055
	railH := 0.055
	railW := 0.055
	shaftTipZ := hL + L*0.52
	for _, sign := range []float64{-1, 1} {
		rx := sign * (hW - railW*0.9)
		// Main under-bed rail.
		bs.wood.AddBox(rx-railW*0.5, bolsterY1, -hL, rx+railW*0.5, bedY, hL)
		// Forward pull shaft tapering slightly inward toward grip.
		p0 := [3]float64{rx, bolsterY1 + railH*0.5, hL - 0.05}
		p1 := [3]float64{sign * (hW * 0.62), bedY + 0.05, shaftTipZ}
		bs.wood.AddBeamBetween(p0, p1, railW*0.85, railH*0.85)
		// Iron handle cap ring.
		bs.metal.AddCylinderBetween(
			[3]float64{p1[0], p1[1], p1[2] - 0.06},
			[3]float64{p1[0], p1[1], p1[2] + 0.01},
			railW*0.48, railW*0.45, 10, true, true,
		)
	}
	// Front crossbar joining the pull shafts.
	bs.wood.AddBeamBetween(
		[3]float64{-(hW * 0.74), bedY + 0.02, hL + L*0.24},
		[3]float64{+(hW * 0.74), bedY + 0.02, hL + L*0.24},
		0.04, 0.04,
	)

	// Planked bed deck.
	deckTop := bedY + 0.036
	plankCount := max(4, int(math.Round(W/0.16)))
	mcrtwAddPlankDeck(&bs.wood, -hW, hW, bedY, deckTop, -hL, hL, plankCount, rng)

	// Slatted side rails (left & right).
	sideH := math.Max(0.38, math.Min(0.62, L*0.28))
	postW := 0.045
	postZs := []float64{-hL + postW*0.6, -hL * 0.34, hL * 0.34, hL - postW*0.6}
	for _, sign := range []float64{-1, 1} {
		px := sign * (hW - postW*0.5)
		for _, pz := range postZs {
			bs.wood.AddBox(px-postW*0.5, deckTop, pz-postW*0.5, px+postW*0.5, deckTop+sideH, pz+postW*0.5)
		}
		// 3 horizontal side slats.
		slatT := 0.026
		slatH := sideH * 0.22
		for si := 0; si < 3; si++ {
			sy0 := deckTop + 0.04 + float64(si)*(sideH-0.06)/3.0
			sy1 := sy0 + slatH
			sx0 := sign * (hW - slatT)
			sx1 := sign * hW
			if sx0 > sx1 {
				sx0, sx1 = sx1, sx0
			}
			bs.wood.AddBox(sx0, sy0, -hL, sx1, sy1, hL)
		}
		// Iron corner reinforcement straps at front & rear corners.
		for _, cz := range []float64{-hL, hL} {
			z0 := cz - 0.05
			z1 := cz + 0.05
			if cz < 0 {
				z0 = cz - 0.006
				z1 = cz + 0.09
			} else {
				z0 = cz - 0.09
				z1 = cz + 0.006
			}
			bs.metal.AddBox(sign*(hW-0.01), deckTop+sideH-0.07, z0, sign*(hW+0.012), deckTop+sideH-0.01, z1)
		}
	}

	// Rear headboard & lower front board.
	bs.wood.AddBox(-hW+0.02, deckTop, -hL, hW-0.02, deckTop+sideH*0.92, -hL+0.032)
	bs.wood.AddBox(-hW+0.02, deckTop, hL-0.032, hW-0.02, deckTop+sideH*0.55, hL)

	// Twin rear resting kickstands touching Y = 0.
	legZTop := -hL * 0.72
	legZBot := -hL * 0.84
	for _, sign := range []float64{-1, 1} {
		lx := sign * (hW - 0.08)
		bs.wood.AddBeamBetween(
			[3]float64{lx, bolsterY1 + 0.02, legZTop},
			[3]float64{lx, 0.025, legZBot},
			0.048, 0.048,
		)
		// Iron kickstand foot shoe flush at Y = 0.
		bs.metal.AddBox(lx-0.032, 0.0, legZBot-0.035, lx+0.032, 0.035, legZBot+0.035)
	}
	// Cross-brace between rear legs.
	bs.wood.AddBeamBetween(
		[3]float64{-(hW - 0.08), bolsterY1 * 0.48, (legZTop + legZBot) * 0.5},
		[3]float64{+(hW - 0.08), bolsterY1 * 0.48, (legZTop + legZBot) * 0.5},
		0.036, 0.036,
	)
}

// -----------------------------------------------------------------------------
// 2. wagon: 4-wheeled frontier/fantasy covered wagon
// -----------------------------------------------------------------------------

func mcrtwBuildWagon(bs *mcrtwBuilderSet, cfg mcrtwNormalizedOpts, rng *mcrtwRNG) {
	L, W := cfg.length, cfg.width
	rearR := cfg.wheelRadius
	frontR := rearR * 0.78
	hL, hW := L*0.5, W*0.5
	rimW := math.Max(0.06, rearR*0.16)

	rearZ := -L * 0.33
	frontZ := +L * 0.35
	wheelX := hW + rimW*1.05

	// 4 spoked wheels (larger rear, smaller front).
	mcrtwAddSpokedWheel(bs, [3]float64{-wheelX, rearR, rearZ}, rearR, rimW, cfg.spokes, rng)
	mcrtwAddSpokedWheel(bs, [3]float64{+wheelX, rearR, rearZ}, rearR, rimW, cfg.spokes, rng)
	mcrtwAddSpokedWheel(bs, [3]float64{-wheelX, frontR, frontZ}, frontR, rimW*0.92, cfg.spokes, rng)
	mcrtwAddSpokedWheel(bs, [3]float64{+wheelX, frontR, frontZ}, frontR, rimW*0.92, cfg.spokes, rng)

	// Heavy wooden axle housings & steel spindles.
	axleR := math.Max(0.024, rearR*0.068)
	bs.metal.AddCylinderBetween([3]float64{-wheelX - rimW, rearR, rearZ}, [3]float64{+wheelX + rimW, rearR, rearZ}, axleR, axleR, 12, true, true)
	bs.metal.AddCylinderBetween([3]float64{-wheelX - rimW, frontR, frontZ}, [3]float64{+wheelX + rimW, frontR, frontZ}, axleR*0.9, axleR*0.9, 12, true, true)

	bedY := rearR + 0.12
	// Rear bolster and taller front fifth-wheel bolster so the bed rides level.
	bs.wood.AddBox(-hW*0.96, rearR-0.02, rearZ-0.06, hW*0.96, bedY, rearZ+0.06)
	bs.wood.AddBox(-hW*0.96, frontR-0.02, frontZ-0.06, hW*0.96, bedY, frontZ+0.06)

	// Longitudinal reach beams connecting front and rear axles.
	for _, sign := range []float64{-1, 1} {
		rx := sign * (hW * 0.56)
		bs.wood.AddBox(rx-0.035, bedY-0.08, rearZ, rx+0.035, bedY, frontZ)
		bs.metal.AddBox(rx-0.042, bedY-0.09, rearZ-0.07, rx+0.042, bedY+0.01, rearZ+0.07)
		bs.metal.AddBox(rx-0.042, bedY-0.09, frontZ-0.07, rx+0.042, bedY+0.01, frontZ+0.07)
	}

	// Front hitch tongue / drawbar extending forward from front axle.
	bs.wood.AddBeamBetween(
		[3]float64{0, frontR + 0.04, frontZ},
		[3]float64{0, frontR + 0.12, hL + L*0.42},
		0.055, 0.055,
	)
	bs.metal.AddBox(-0.045, frontR+0.08, hL+L*0.40, 0.045, frontR+0.16, hL+L*0.45)

	// Heavy plank bed.
	deckTop := bedY + 0.045
	plankCount := max(5, int(math.Round(W/0.16)))
	mcrtwAddPlankDeck(&bs.wood, -hW, hW, bedY, deckTop, -hL, hL, plankCount, rng)

	// Wagon box side walls, tailgate, and front dash.
	wallH := math.Max(0.45, math.Min(0.72, L*0.30))
	wallT := 0.036
	bs.wood.AddBox(-hW, deckTop, -hL, -hW+wallT, deckTop+wallH, hL)
	bs.wood.AddBox(hW-wallT, deckTop, -hL, hW, deckTop+wallH, hL)
	bs.wood.AddBox(-hW+wallT, deckTop, -hL, hW-wallT, deckTop+wallH*0.88, -hL+wallT)
	bs.wood.AddBox(-hW+wallT, deckTop, hL-wallT, hW-wallT, deckTop+wallH*0.72, hL)

	// Exterior vertical side ribs + iron corner straps.
	ribCount := 5
	for ri := 0; ri < ribCount; ri++ {
		t := float64(ri) / float64(ribCount-1)
		rz := -hL + 0.06 + t*(L-0.12)
		for _, sign := range []float64{-1, 1} {
			rx0 := sign * hW
			rx1 := sign * (hW + 0.024)
			if rx0 > rx1 {
				rx0, rx1 = rx1, rx0
			}
			bs.wood.AddBox(rx0, deckTop, rz-0.025, rx1, deckTop+wallH+0.02, rz+0.025)
		}
	}
	for _, sign := range []float64{-1, 1} {
		for _, cz := range []float64{-hL, hL} {
			z0 := cz - 0.008
			z1 := cz + 0.085
			if cz > 0 {
				z0 = cz - 0.085
				z1 = cz + 0.008
			}
			bs.metal.AddBox(sign*(hW-0.01), deckTop+wallH-0.075, z0, sign*(hW+0.028), deckTop+wallH-0.015, z1)
			bs.metal.AddBox(sign*(hW-0.01), deckTop+0.02, z0, sign*(hW+0.028), deckTop+0.08, z1)
		}
	}

	// Front driver bench seat & footboard.
	seatY := deckTop + wallH*0.78
	bs.wood.AddBox(-hW+wallT, seatY, hL-0.34, hW-wallT, seatY+0.04, hL-0.06)
	bs.wood.AddBox(-hW*0.75, deckTop+0.06, hL, hW*0.75, deckTop+0.10, hL+0.18)

	// Arched wooden hoops spanning the cargo box.
	hoopBaseY := deckTop + wallH
	archH := math.Max(0.55, W*0.72)
	hoopZ0 := -hL + 0.08
	hoopZ1 := hL - 0.36
	hoopCount := 5
	archSegs := 16
	for hi := 0; hi < hoopCount; hi++ {
		t := float64(hi) / float64(hoopCount-1)
		hz := hoopZ0 + t*(hoopZ1-hoopZ0)
		mcrtwAddArchedHoop(&bs.wood, hz, hW-wallT*0.5, hoopBaseY, archH, 0.028, 0.032, archSegs)
	}

	// Longitudinal wooden ridge & shoulder battens tying the hoops together.
	for _, ang := range []float64{math.Pi * 0.25, math.Pi * 0.5, math.Pi * 0.75} {
		bx := (hW - wallT*0.5) * math.Cos(ang)
		by := hoopBaseY + archH*math.Sin(ang)
		bs.wood.AddBox(bx-0.018, by-0.018, hoopZ0, bx+0.018, by+0.018, hoopZ1)
	}

	// Optional canvas tarp canopy draped over the hoops.
	if cfg.canopy {
		mcrtwAddCanopyTarp(&bs.canopy, hoopZ0-0.06, hoopZ1+0.06, hW+0.015, hoopBaseY-0.06, archH+0.025, hoopCount, archSegs, rng)
	}
}

func mcrtwAddArchedHoop(b *mcrtwMeshBuilder, zPos, halfSpanX, baseY, archH, thick, depth float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		p0 := [3]float64{halfSpanX * math.Cos(a0), baseY + archH*math.Sin(a0), zPos}
		p1 := [3]float64{halfSpanX * math.Cos(a1), baseY + archH*math.Sin(a1), zPos}
		b.AddBeamBetween(p0, p1, depth, thick)
	}
}

func mcrtwAddCanopyTarp(b *mcrtwMeshBuilder, z0, z1, halfSpanX, baseY, archH float64, hoopCount, archSegs int, rng *mcrtwRNG) {
	zSegs := max(12, (hoopCount-1)*4)
	sagAmp := 0.022 + rng.RangeF(0, 0.012)
	grid := make([][][3]float64, zSegs+1)
	for zi := 0; zi <= zSegs; zi++ {
		tz := float64(zi) / float64(zSegs)
		z := z0 + tz*(z1-z0)
		// Subtle cloth sag between adjacent hoops.
		ribPhase := tz * float64(hoopCount-1) * math.Pi
		sag := math.Abs(math.Sin(ribPhase)) * sagAmp
		row := make([][3]float64, archSegs+1)
		for ai := 0; ai <= archSegs; ai++ {
			ang := float64(ai) / float64(archSegs) * math.Pi
			sinA := math.Sin(ang)
			cosA := math.Cos(ang)
			x := halfSpanX * cosA
			y := baseY + (archH-sag*sinA)*sinA
			row[ai] = [3]float64{x, y, z}
		}
		grid[zi] = row
	}

	for zi := 0; zi < zSegs; zi++ {
		for ai := 0; ai < archSegs; ai++ {
			p00 := grid[zi][ai]
			p10 := grid[zi+1][ai]
			p11 := grid[zi+1][ai+1]
			p01 := grid[zi][ai+1]
			// Outward normal points away from the wagon interior.
			b.AddQuad(p00, p01, p11, p10, 1.0)
		}
	}

	// Gathered upper valance flaps on rear and front ends.
	for _, endIdx := range []int{0, zSegs} {
		z := grid[endIdx][0][2]
		topY := baseY + archH*0.58
		for ai := 0; ai < archSegs; ai++ {
			p0 := grid[endIdx][ai]
			p1 := grid[endIdx][ai+1]
			if p0[1] < topY && p1[1] < topY {
				continue
			}
			in0 := [3]float64{p0[0] * 0.65, math.Max(topY, p0[1]*0.92), z}
			in1 := [3]float64{p1[0] * 0.65, math.Max(topY, p1[1]*0.92), z}
			if endIdx == 0 {
				b.AddQuad(p0, in0, in1, p1, 1.0)
			} else {
				b.AddQuad(p1, in1, in0, p0, 1.0)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// 3. minecart: Industrial/dungeon riveted iron ore cart
// -----------------------------------------------------------------------------

func mcrtwBuildMinecart(bs *mcrtwBuilderSet, cfg mcrtwNormalizedOpts, rng *mcrtwRNG) {
	L, W := cfg.length, cfg.width
	R := cfg.wheelRadius * 0.55
	treadW := math.Max(0.055, R*0.26)

	axleZ := L * 0.28
	trackHalfX := W * 0.36

	// 4 flanged steel rail wheels on 2 axles.
	for _, sz := range []float64{-axleZ, axleZ} {
		mcrtwAddFlangedRailWheel(bs, [3]float64{-trackHalfX, R, sz}, R, treadW, +1)
		mcrtwAddFlangedRailWheel(bs, [3]float64{+trackHalfX, R, sz}, R, treadW, -1)
		bs.metal.AddCylinderBetween(
			[3]float64{-trackHalfX - treadW*0.7, R, sz},
			[3]float64{+trackHalfX + treadW*0.7, R, sz},
			R*0.18, R*0.18, 12, true, true,
		)
	}

	// Bottom heavy steel chassis frame & bumpers.
	chassisY0 := R + R*0.18
	chassisY1 := chassisY0 + 0.085
	botHL := L * 0.39
	botHW := W * 0.36
	for _, sign := range []float64{-1, 1} {
		cx := sign * (trackHalfX - 0.02)
		bs.metal.AddBox(cx-0.04, chassisY0, -botHL-0.09, cx+0.04, chassisY1, botHL+0.09)
		// Axle bearing blocks.
		for _, sz := range []float64{-axleZ, axleZ} {
			bs.metal.AddBox(cx-0.045, R-0.03, sz-0.045, cx+0.045, chassisY0+0.02, sz+0.045)
		}
	}
	// Front & rear steel bumpers with coupling hooks.
	for _, sz := range []float64{-botHL - 0.09, botHL + 0.09} {
		bs.metal.AddBox(-botHW*0.95, chassisY0, sz-0.035, botHW*0.95, chassisY1, sz+0.035)
		hookZ := sz + math.Copysign(0.055, sz)
		bs.metal.AddCylinderBetween(
			[3]float64{0, (chassisY0 + chassisY1) * 0.5, sz},
			[3]float64{0, (chassisY0 + chassisY1) * 0.5, hookZ},
			0.022, 0.018, 8, true, true,
		)
	}

	// Flared trapezoidal steel hopper tub (hollow interior with real wall thickness).
	tubBotY := chassisY1
	tubH := math.Max(0.48, math.Min(0.78, L*0.36))
	tubTopY := tubBotY + tubH
	topHL := L * 0.50
	topHW := W * 0.50
	wallT := 0.032

	// Floor plate.
	bs.metal.AddBox(-botHW, tubBotY, -botHL, botHW, tubBotY+wallT, botHL)

	// 4 flared steel walls built as solid hexahedra.
	// Left wall (-X)
	bs.metal.AddHexahedron(
		[3]float64{-botHW, tubBotY, -botHL},
		[3]float64{-botHW + wallT, tubBotY, -botHL + wallT},
		[3]float64{-botHW + wallT, tubBotY, +botHL - wallT},
		[3]float64{-botHW, tubBotY, +botHL},
		[3]float64{-topHW, tubTopY, -topHL},
		[3]float64{-topHW + wallT, tubTopY, -topHL + wallT},
		[3]float64{-topHW + wallT, tubTopY, +topHL - wallT},
		[3]float64{-topHW, tubTopY, +topHL},
	)
	// Right wall (+X)
	bs.metal.AddHexahedron(
		[3]float64{botHW - wallT, tubBotY, -botHL + wallT},
		[3]float64{botHW, tubBotY, -botHL},
		[3]float64{botHW, tubBotY, +botHL},
		[3]float64{botHW - wallT, tubBotY, +botHL - wallT},
		[3]float64{topHW - wallT, tubTopY, -topHL + wallT},
		[3]float64{topHW, tubTopY, -topHL},
		[3]float64{topHW, tubTopY, +topHL},
		[3]float64{topHW - wallT, tubTopY, +topHL - wallT},
	)
	// Front wall (+Z)
	bs.metal.AddHexahedron(
		[3]float64{-botHW + wallT, tubBotY, botHL - wallT},
		[3]float64{botHW - wallT, tubBotY, botHL - wallT},
		[3]float64{botHW, tubBotY, botHL},
		[3]float64{-botHW, tubBotY, botHL},
		[3]float64{-topHW + wallT, tubTopY, topHL - wallT},
		[3]float64{topHW - wallT, tubTopY, topHL - wallT},
		[3]float64{topHW, tubTopY, topHL},
		[3]float64{-topHW, tubTopY, topHL},
	)
	// Rear wall (-Z)
	bs.metal.AddHexahedron(
		[3]float64{-botHW, tubBotY, -botHL},
		[3]float64{botHW, tubBotY, -botHL},
		[3]float64{botHW - wallT, tubBotY, -botHL + wallT},
		[3]float64{-botHW + wallT, tubBotY, -botHL + wallT},
		[3]float64{-topHW, tubTopY, -topHL},
		[3]float64{topHW, tubTopY, -topHL},
		[3]float64{topHW - wallT, tubTopY, -topHL + wallT},
		[3]float64{-topHW + wallT, tubTopY, -topHL + wallT},
	)

	// Rolled top rim rail around the hopper lip.
	lipH := 0.042
	lipOut := 0.022
	bs.metal.AddBox(-topHW-lipOut, tubTopY-lipH*0.5, -topHL-lipOut, -topHW+wallT, tubTopY+lipH*0.5, topHL+lipOut)
	bs.metal.AddBox(topHW-wallT, tubTopY-lipH*0.5, -topHL-lipOut, topHW+lipOut, tubTopY+lipH*0.5, topHL+lipOut)
	bs.metal.AddBox(-topHW-lipOut, tubTopY-lipH*0.5, -topHL-lipOut, topHW+lipOut, tubTopY+lipH*0.5, -topHL+wallT)
	bs.metal.AddBox(-topHW-lipOut, tubTopY-lipH*0.5, topHL-wallT, topHW+lipOut, tubTopY+lipH*0.5, topHL+lipOut)

	// Reinforced corner ribs and mid-side ribs following the hopper flare.
	for _, sx := range []float64{-1, 1} {
		for _, tz := range []float64{-1, 0, 1} {
			p0 := [3]float64{sx * (botHW + 0.014), tubBotY, tz * botHL * 0.96}
			p1 := [3]float64{sx * (topHW + 0.014), tubTopY, tz * topHL * 0.96}
			bs.metal.AddBeamBetween(p0, p1, 0.042, 0.028)
			// Rivet studs along the rib.
			for ri := 1; ri <= 4; ri++ {
				ft := float64(ri) / 5.0
				rv := mcrtwLerp(p0, p1, ft)
				bs.metal.AddBox(rv[0]-0.014, rv[1]-0.012, rv[2]-0.012, rv[0]+0.014, rv[1]+0.012, rv[2]+0.012)
			}
		}
	}
	_ = rng
}

// -----------------------------------------------------------------------------
// 4. wheelbarrow: Single-wheel wooden/iron construction & farm wheelbarrow
// -----------------------------------------------------------------------------

func mcrtwBuildWheelbarrow(bs *mcrtwBuilderSet, cfg mcrtwNormalizedOpts, rng *mcrtwRNG) {
	L, W := cfg.length, cfg.width
	R := cfg.wheelRadius * 0.72
	rimW := math.Max(0.05, R*0.20)
	hL, hW := L*0.5, W*0.5

	wheelZ := hL * 0.78
	// Single front spoked wheel centered at X = 0.
	mcrtwAddSpokedWheel(bs, [3]float64{0, R, wheelZ}, R, rimW, cfg.spokes, rng)

	// Front axle pin & iron axle fork brackets.
	forkX := rimW*0.95 + 0.045
	bs.metal.AddCylinderBetween(
		[3]float64{-forkX - 0.03, R, wheelZ},
		[3]float64{+forkX + 0.03, R, wheelZ},
		0.018, 0.018, 10, true, true,
	)

	// Twin wooden push handles diverging from front fork to rear grips.
	handleRearZ := -hL - L*0.18
	handleRearY := math.Max(R*1.55, 0.56)
	handleRearX := hW * 0.76
	for _, sign := range []float64{-1, 1} {
		pFront := [3]float64{sign * forkX, R + 0.02, wheelZ + 0.05}
		pRear := [3]float64{sign * handleRearX, handleRearY, handleRearZ}
		bs.wood.AddBeamBetween(pFront, pRear, 0.048, 0.052)
		// Iron axle fork strap under front end of shaft.
		bs.metal.AddBox(sign*forkX-0.025, R-0.028, wheelZ-0.035, sign*forkX+0.025, R+0.05, wheelZ+0.035)
		// Grip end cap.
		bs.metal.AddBox(pRear[0]-0.026, pRear[1]-0.028, pRear[2]-0.02, pRear[0]+0.026, pRear[1]+0.028, pRear[2]+0.04)
	}

	// Rear support legs dropping to Y = 0.
	legT := 0.62 // along shaft from front to rear
	legZ := wheelZ + 0.05 + legT*(handleRearZ-(wheelZ+0.05))
	legTopY := R + 0.02 + legT*(handleRearY-(R+0.02))
	legTopX := forkX + legT*(handleRearX-forkX)
	for _, sign := range []float64{-1, 1} {
		bs.wood.AddBeamBetween(
			[3]float64{sign * legTopX, legTopY, legZ},
			[3]float64{sign * (legTopX * 1.05), 0.02, legZ - 0.04},
			0.045, 0.045,
		)
		// Iron foot pad flush at Y = 0.
		bs.metal.AddBox(sign*(legTopX*1.05)-0.03, 0.0, legZ-0.075, sign*(legTopX*1.05)+0.03, 0.03, legZ-0.005)
	}
	// Cross-brace between rear legs.
	bs.wood.AddBeamBetween(
		[3]float64{-legTopX, legTopY * 0.45, legZ - 0.02},
		[3]float64{+legTopX, legTopY * 0.45, legZ - 0.02},
		0.034, 0.034,
	)

	// Flared open wooden tray body mounted on top of the shafts.
	trayBotZ0 := -hL * 0.36
	trayBotZ1 := +hL * 0.48
	trayTopZ0 := -hL * 0.50
	trayTopZ1 := +hL * 0.72
	trayBotHW := hW * 0.62
	trayTopHW := hW * 0.96
	trayBotY := math.Max(R+0.12, legTopY-0.04)
	trayTopY := trayBotY + math.Max(0.30, L*0.20)
	wallT := 0.028

	// Floor board.
	bs.wood.AddBox(-trayBotHW, trayBotY, trayBotZ0, trayBotHW, trayBotY+wallT, trayBotZ1)

	// Left wall (-X)
	bs.wood.AddHexahedron(
		[3]float64{-trayBotHW, trayBotY, trayBotZ0},
		[3]float64{-trayBotHW + wallT, trayBotY, trayBotZ0 + wallT},
		[3]float64{-trayBotHW + wallT, trayBotY, trayBotZ1 - wallT},
		[3]float64{-trayBotHW, trayBotY, trayBotZ1},
		[3]float64{-trayTopHW, trayTopY, trayTopZ0},
		[3]float64{-trayTopHW + wallT, trayTopY, trayTopZ0 + wallT},
		[3]float64{-trayTopHW + wallT, trayTopY, trayTopZ1 - wallT},
		[3]float64{-trayTopHW, trayTopY, trayTopZ1},
	)
	// Right wall (+X)
	bs.wood.AddHexahedron(
		[3]float64{trayBotHW - wallT, trayBotY, trayBotZ0 + wallT},
		[3]float64{trayBotHW, trayBotY, trayBotZ0},
		[3]float64{trayBotHW, trayBotY, trayBotZ1},
		[3]float64{trayBotHW - wallT, trayBotY, trayBotZ1 - wallT},
		[3]float64{trayTopHW - wallT, trayTopY, trayTopZ0 + wallT},
		[3]float64{trayTopHW, trayTopY, trayTopZ0},
		[3]float64{trayTopHW, trayTopY, trayTopZ1},
		[3]float64{trayTopHW - wallT, trayTopY, trayTopZ1 - wallT},
	)
	// Front sloped wall (+Z)
	bs.wood.AddHexahedron(
		[3]float64{-trayBotHW + wallT, trayBotY, trayBotZ1 - wallT},
		[3]float64{trayBotHW - wallT, trayBotY, trayBotZ1 - wallT},
		[3]float64{trayBotHW, trayBotY, trayBotZ1},
		[3]float64{-trayBotHW, trayBotY, trayBotZ1},
		[3]float64{-trayTopHW + wallT, trayTopY, trayTopZ1 - wallT},
		[3]float64{trayTopHW - wallT, trayTopY, trayTopZ1 - wallT},
		[3]float64{trayTopHW, trayTopY, trayTopZ1},
		[3]float64{-trayTopHW, trayTopY, trayTopZ1},
	)
	// Rear sloped wall (-Z)
	bs.wood.AddHexahedron(
		[3]float64{-trayBotHW, trayBotY, trayBotZ0},
		[3]float64{trayBotHW, trayBotY, trayBotZ0},
		[3]float64{trayBotHW - wallT, trayBotY, trayBotZ0 + wallT},
		[3]float64{-trayBotHW + wallT, trayBotY, trayBotZ0 + wallT},
		[3]float64{-trayTopHW, trayTopY, trayTopZ0},
		[3]float64{trayTopHW, trayTopY, trayTopZ0},
		[3]float64{trayTopHW - wallT, trayTopY, trayTopZ0 + wallT},
		[3]float64{-trayTopHW + wallT, trayTopY, trayTopZ0 + wallT},
	)

	// Iron corner straps reinforcing the 4 tray corners.
	for _, sx := range []float64{-1, 1} {
		bs.metal.AddBeamBetween(
			[3]float64{sx * (trayBotHW + 0.01), trayBotY + 0.02, trayBotZ1 + 0.01},
			[3]float64{sx * (trayTopHW + 0.01), trayTopY - 0.01, trayTopZ1 + 0.01},
			0.028, 0.018,
		)
		bs.metal.AddBeamBetween(
			[3]float64{sx * (trayBotHW + 0.01), trayBotY + 0.02, trayBotZ0 - 0.01},
			[3]float64{sx * (trayTopHW + 0.01), trayTopY - 0.01, trayTopZ0 - 0.01},
			0.028, 0.018,
		)
	}
}

// -----------------------------------------------------------------------------
// 5. flatbed: Low 4-wheeled dockside timber cargo dolly
// -----------------------------------------------------------------------------

func mcrtwBuildFlatbed(bs *mcrtwBuilderSet, cfg mcrtwNormalizedOpts, rng *mcrtwRNG) {
	L, W := cfg.length, cfg.width
	R := cfg.wheelRadius * 0.58
	hL, hW := L*0.5, W*0.5
	rimW := math.Max(0.06, R*0.24)
	axleZ := L * 0.34
	wheelX := hW + rimW*0.85

	// 4 low heavy-duty spoked cargo wheels.
	for _, sz := range []float64{-axleZ, axleZ} {
		mcrtwAddSpokedWheel(bs, [3]float64{-wheelX, R, sz}, R, rimW, cfg.spokes, rng)
		mcrtwAddSpokedWheel(bs, [3]float64{+wheelX, R, sz}, R, rimW, cfg.spokes, rng)
		bs.metal.AddCylinderBetween(
			[3]float64{-wheelX - rimW*0.8, R, sz},
			[3]float64{+wheelX + rimW*0.8, R, sz},
			R*0.14, R*0.14, 12, true, true,
		)
	}

	// Heavy transverse axle beams & longitudinal chassis stringers.
	beamY0 := R + R*0.12
	beamY1 := beamY0 + 0.09
	for _, sz := range []float64{-axleZ, axleZ} {
		bs.wood.AddBox(-hW*0.98, beamY0, sz-0.065, hW*0.98, beamY1, sz+0.065)
		// Iron axle straps.
		for _, sx := range []float64{-hW * 0.66, hW * 0.66} {
			bs.metal.AddBox(sx-0.03, R-R*0.16, sz-0.045, sx+0.03, beamY1+0.008, sz+0.045)
		}
	}
	deckY0 := beamY1 + 0.055
	for _, sx := range []float64{-hW * 0.84, 0, hW * 0.84} {
		bs.wood.AddBox(sx-0.045, beamY1, -hL, sx+0.045, deckY0, hL)
	}

	// Heavy timber cargo deck planks.
	deckTop := deckY0 + 0.055
	plankCount := max(5, int(math.Round(W/0.16)))
	mcrtwAddPlankDeck(&bs.wood, -hW, hW, deckY0, deckTop, -hL, hL, plankCount, rng)

	// Perimeter iron rub-rail trim.
	bs.metal.AddBox(-hW-0.012, deckY0+0.008, -hL-0.012, hW+0.012, deckTop+0.004, -hL+0.012)
	bs.metal.AddBox(-hW-0.012, deckY0+0.008, hL-0.012, hW+0.012, deckTop+0.004, hL+0.012)

	// 8 steel stake pockets around perimeter + 4 removable corner timber stakes.
	pocketZs := []float64{-hL + 0.09, 0, hL - 0.09}
	for _, sign := range []float64{-1, 1} {
		for idx, pz := range pocketZs {
			px0 := sign * hW
			px1 := sign * (hW + 0.052)
			if px0 > px1 {
				px0, px1 = px1, px0
			}
			bs.metal.AddBox(px0, deckY0-0.01, pz-0.042, px1, deckTop+0.025, pz+0.042)
			// Corner stakes in the 4 outer pockets.
			if idx != 1 {
				sx := sign * (hW + 0.026)
				bs.wood.AddBox(sx-0.022, deckY0, pz-0.022, sx+0.022, deckTop+0.44, pz+0.022)
			}
		}
	}

	// Front forged-iron T-handle pull bar.
	handleY := deckY0 + 0.28
	handleZ := hL + 0.58
	bs.metal.AddBeamBetween(
		[3]float64{-0.18, deckY0, hL},
		[3]float64{0, handleY, handleZ},
		0.024, 0.024,
	)
	bs.metal.AddBeamBetween(
		[3]float64{+0.18, deckY0, hL},
		[3]float64{0, handleY, handleZ},
		0.024, 0.024,
	)
	bs.metal.AddCylinderBetween(
		[3]float64{-0.22, handleY, handleZ},
		[3]float64{+0.22, handleY, handleZ},
		0.018, 0.018, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and I/O helpers
// -----------------------------------------------------------------------------

type mcrtwRNG struct {
	state uint64
}

func mcrtwNewRNG(seed int64) *mcrtwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrtwRNG{state: s}
}

func (r *mcrtwRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrtwRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mcrtwRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mcrtwAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcrtwSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcrtwScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcrtwLerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mcrtwDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcrtwCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcrtwLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcrtwNorm(a [3]float64) [3]float64 {
	l := mcrtwLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mcrtwToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func mcrtwPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func mcrtwIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func mcrtwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrtwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrtwCleanZero(v[0]), mcrtwCleanZero(v[1]), mcrtwCleanZero(v[2])}
}

func mcrtwParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcrtwSRGBToLinear(float64(r) / 255.0),
		mcrtwSRGBToLinear(float64(g) / 255.0),
		mcrtwSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrtwSRGBToLinear(c float64) float64 {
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

func mcrtwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcart-*.tmp")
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
