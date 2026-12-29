package scenevfx

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported real-time game VFX primitive mesh types for BuildVFXMesh.
const (
	VFXTypeSlash     = "slash"
	VFXTypeShockwave = "shockwave"
	VFXTypeBeam      = "beam"
	VFXTypeVortex    = "vortex"
	VFXTypeAura      = "aura"
)

// Default VFX mesh parameters.
const (
	DefaultVFXColor        = "#44ddff"
	DefaultVFXEmissive     = 2.0
	DefaultVFXArcDeg       = 160.0
	DefaultVFXTaper        = 1.0
	DefaultVFXTwistDeg     = 360.0
	DefaultVFXSeed         = int64(1)
	DefaultVFXSlashRadius  = 1.0
	DefaultVFXSlashWidth   = 0.35
	DefaultVFXSlashSegs    = 32
	DefaultVFXShockRadius  = 1.0
	DefaultVFXShockWidth   = 0.3
	DefaultVFXShockSegs    = 48
	DefaultVFXBeamLength   = 3.0
	DefaultVFXBeamRadius   = 0.15
	DefaultVFXBeamSegs     = 24
	DefaultVFXBeamRings    = 12
	DefaultVFXVortexHeight = 2.5
	DefaultVFXVortexRBot   = 0.25
	DefaultVFXVortexRTop   = 1.0
	DefaultVFXVortexSegs   = 32
	DefaultVFXVortexRings  = 24
	DefaultVFXAuraRadius   = 1.0
	DefaultVFXAuraSegs     = 32
	DefaultVFXAuraRings    = 16
)

// VFXBounds is the axis-aligned bounding box of a generated VFX mesh in metres.
type VFXBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// VFXMeshSpec configures procedural generation of a real-time game VFX mesh.
type VFXMeshSpec struct {
	Type         string
	Name         string
	Radius       float64
	Width        float64
	Height       float64
	Length       float64
	ArcDeg       float64
	Taper        *float64
	Segments     int
	Rings        int
	Jagged       float64
	Seed         int64
	Crossed      bool
	RadiusBottom float64
	RadiusTop    float64
	TwistDeg     *float64
	Hemi         bool
	Color        string
	Emissive     *float64
}

// VFXMeshStats summarizes a generated VFX mesh, its bounds, and shader-ready UV/fade metadata.
type VFXMeshStats struct {
	Type            string    `json:"type"`
	Name            string    `json:"name"`
	Vertices        int       `json:"vertices"`
	Triangles       int       `json:"triangles"`
	Bounds          VFXBounds `json:"bounds"`
	HasUVs          bool      `json:"hasUVs"`
	UVFlow          string    `json:"uvFlow"`
	HasNormals      bool      `json:"hasNormals"`
	HasTangents     bool      `json:"hasTangents"`
	HasVertexColors bool      `json:"hasVertexColors"`
	AlphaFade       string    `json:"alphaFade"`
	AlphaMin        float64   `json:"alphaMin"`
	AlphaMax        float64   `json:"alphaMax"`
	DoubleSided     bool      `json:"doubleSided"`
	Unlit           bool      `json:"unlit"`
	Emissive        float64   `json:"emissive"`
}

type vfxBuiltGeo struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	vcolors   []math3d.Vec4
	indices   []uint32
	uvFlow    string
	alphaFade string
}

// BuildVFXMesh generates a deterministic, shader-ready real-time game VFX mesh
// with [0,1]^2 scrolling UV0, smooth normals, glTF tangents, COLOR_0 alpha fade masks,
// and a double-sided unlit/emissive alpha-blend material.
func BuildVFXMesh(spec VFXMeshSpec) (*sceneclothedit1.Scene, VFXMeshStats, error) {
	norm, err := normalizeVFXSpec(spec)
	if err != nil {
		return nil, VFXMeshStats{}, err
	}

	var geo vfxBuiltGeo
	switch norm.Type {
	case VFXTypeSlash:
		geo = buildVFXSlash(norm)
	case VFXTypeShockwave:
		geo = buildVFXShockwave(norm)
	case VFXTypeBeam:
		geo = buildVFXBeam(norm)
	case VFXTypeVortex:
		geo = buildVFXVortex(norm)
	case VFXTypeAura:
		geo = buildVFXAura(norm)
	default:
		return nil, VFXMeshStats{}, fmt.Errorf("scene: unsupported vfx type %q", norm.Type)
	}

	mesh := render3d.Mesh{
		Positions:    geo.positions,
		Normals:      geo.normals,
		UVs:          geo.uvs,
		LinearColors: geo.vcolors,
		Indices:      geo.indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, VFXMeshStats{}, fmt.Errorf("scene: vfx tangents: %w", err)
	}

	rS, gS, bS, aLin, _, err := scenelod.ParseHexColorRGBA(norm.Color)
	if err != nil {
		return nil, VFXMeshStats{}, diag.Usagef("-color: %v", err)
	}
	rLin := srgbUnitToLinear(rS)
	gLin := srgbUnitToLinear(gS)
	bLin := srgbUnitToLinear(bS)
	emissiveStrength := *norm.Emissive

	mat := scenemodel.Material{
		Name:        norm.Name + "_mat",
		BaseColor:   math3d.Vec4{X: rLin, Y: gLin, Z: bLin, W: float32(aLin)},
		Emissive:    math3d.Vec3{X: float32(float64(rLin) * emissiveStrength), Y: float32(float64(gLin) * emissiveStrength), Z: float32(float64(bLin) * emissiveStrength)},
		Roughness:   1.0,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
		Unlit:       true,
	}

	nodeName := norm.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, VFXMeshStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: geo.vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	bounds := computeVFXBounds(geo.positions)
	alphaMin, alphaMax := computeVFXAlphaRange(geo.vcolors)

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".vfx.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: mat.Name},
	}
	stats := VFXMeshStats{
		Type:            norm.Type,
		Name:            nodeName,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          bounds,
		HasUVs:          len(mesh.UVs) == len(mesh.Positions),
		UVFlow:          geo.uvFlow,
		HasNormals:      len(mesh.Normals) == len(mesh.Positions),
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(geo.vcolors) == len(mesh.Positions),
		AlphaFade:       geo.alphaFade,
		AlphaMin:        scenescatter.Round6(alphaMin),
		AlphaMax:        scenescatter.Round6(alphaMax),
		DoubleSided:     mat.DoubleSided,
		Unlit:           mat.Unlit,
		Emissive:        scenescatter.Round6(emissiveStrength),
	}
	return sc, stats, nil
}

func normalizeVFXSpec(spec VFXMeshSpec) (VFXMeshSpec, error) {
	spec.Type = strings.ToLower(strings.TrimSpace(spec.Type))
	switch spec.Type {
	case VFXTypeSlash, VFXTypeShockwave, VFXTypeBeam, VFXTypeVortex, VFXTypeAura:
	case "":
		return spec, errors.New("scene: vfx type is required (slash, shockwave, beam, vortex or aura)")
	default:
		return spec, fmt.Errorf("scene: unsupported vfx type %q (want slash, shockwave, beam, vortex or aura)", spec.Type)
	}

	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" {
		spec.Name = "vfx_" + spec.Type
	}
	if strings.TrimSpace(spec.Color) == "" {
		spec.Color = DefaultVFXColor
	}
	if spec.Emissive == nil {
		v := DefaultVFXEmissive
		spec.Emissive = &v
	}
	if !isFiniteF64(*spec.Emissive) || *spec.Emissive < 0 {
		return spec, fmt.Errorf("scene: vfx emissive must be finite and >= 0, got %v", *spec.Emissive)
	}

	switch spec.Type {
	case VFXTypeSlash:
		if spec.Radius == 0 {
			spec.Radius = DefaultVFXSlashRadius
		}
		if spec.Width == 0 {
			spec.Width = DefaultVFXSlashWidth
		}
		if spec.ArcDeg == 0 {
			spec.ArcDeg = DefaultVFXArcDeg
		}
		if spec.Segments == 0 {
			spec.Segments = DefaultVFXSlashSegs
		}
		if spec.Taper == nil {
			v := DefaultVFXTaper
			spec.Taper = &v
		}
		if !isFiniteF64(spec.Radius) || spec.Radius <= 0 {
			return spec, fmt.Errorf("scene: slash radius must be positive, got %v", spec.Radius)
		}
		if !isFiniteF64(spec.Width) || spec.Width <= 0 {
			return spec, fmt.Errorf("scene: slash width must be positive, got %v", spec.Width)
		}
		if !isFiniteF64(spec.ArcDeg) || spec.ArcDeg <= 0 || spec.ArcDeg > 360 {
			return spec, fmt.Errorf("scene: slash arc-deg must be in (0, 360], got %v", spec.ArcDeg)
		}
		if spec.Segments < 2 {
			return spec, fmt.Errorf("scene: slash segments must be >= 2, got %d", spec.Segments)
		}
		if !isFiniteF64(*spec.Taper) || *spec.Taper < 0 || *spec.Taper > 1 {
			return spec, fmt.Errorf("scene: slash taper must be in [0, 1], got %v", *spec.Taper)
		}

	case VFXTypeShockwave:
		if spec.Radius == 0 {
			spec.Radius = DefaultVFXShockRadius
		}
		if spec.Width == 0 {
			spec.Width = DefaultVFXShockWidth
		}
		if spec.Segments == 0 {
			spec.Segments = DefaultVFXShockSegs
		}
		if !isFiniteF64(spec.Radius) || spec.Radius <= 0 {
			return spec, fmt.Errorf("scene: shockwave radius must be positive, got %v", spec.Radius)
		}
		if !isFiniteF64(spec.Width) || spec.Width <= 0 {
			return spec, fmt.Errorf("scene: shockwave width must be positive, got %v", spec.Width)
		}
		if !isFiniteF64(spec.Height) {
			return spec, fmt.Errorf("scene: shockwave height must be finite, got %v", spec.Height)
		}
		if spec.Segments < 3 {
			return spec, fmt.Errorf("scene: shockwave segments must be >= 3, got %d", spec.Segments)
		}

	case VFXTypeBeam:
		if spec.Length == 0 {
			spec.Length = DefaultVFXBeamLength
		}
		if spec.Radius == 0 {
			spec.Radius = DefaultVFXBeamRadius
		}
		if spec.Segments == 0 {
			spec.Segments = DefaultVFXBeamSegs
		}
		if spec.Rings == 0 {
			spec.Rings = DefaultVFXBeamRings
		}
		if !isFiniteF64(spec.Length) || spec.Length <= 0 {
			return spec, fmt.Errorf("scene: beam length must be positive, got %v", spec.Length)
		}
		if !isFiniteF64(spec.Radius) || spec.Radius <= 0 {
			return spec, fmt.Errorf("scene: beam radius must be positive, got %v", spec.Radius)
		}
		if spec.Segments < 1 {
			return spec, fmt.Errorf("scene: beam segments must be >= 1, got %d", spec.Segments)
		}
		if !spec.Crossed && spec.Rings < 3 {
			return spec, fmt.Errorf("scene: tubular beam rings must be >= 3, got %d", spec.Rings)
		}
		if !isFiniteF64(spec.Jagged) || spec.Jagged < 0 {
			return spec, fmt.Errorf("scene: beam jagged amplitude must be finite and >= 0, got %v", spec.Jagged)
		}

	case VFXTypeVortex:
		if spec.Height == 0 {
			spec.Height = DefaultVFXVortexHeight
		}
		if spec.RadiusBottom == 0 {
			spec.RadiusBottom = DefaultVFXVortexRBot
		}
		if spec.RadiusTop == 0 {
			spec.RadiusTop = DefaultVFXVortexRTop
		}
		if spec.TwistDeg == nil {
			v := DefaultVFXTwistDeg
			spec.TwistDeg = &v
		}
		if spec.Segments == 0 {
			spec.Segments = DefaultVFXVortexSegs
		}
		if spec.Rings == 0 {
			spec.Rings = DefaultVFXVortexRings
		}
		if !isFiniteF64(spec.Height) || spec.Height <= 0 {
			return spec, fmt.Errorf("scene: vortex height must be positive, got %v", spec.Height)
		}
		if !isFiniteF64(spec.RadiusBottom) || spec.RadiusBottom <= 0 {
			return spec, fmt.Errorf("scene: vortex radius-bottom must be positive, got %v", spec.RadiusBottom)
		}
		if !isFiniteF64(spec.RadiusTop) || spec.RadiusTop <= 0 {
			return spec, fmt.Errorf("scene: vortex radius-top must be positive, got %v", spec.RadiusTop)
		}
		if !isFiniteF64(*spec.TwistDeg) {
			return spec, fmt.Errorf("scene: vortex twist-deg must be finite, got %v", *spec.TwistDeg)
		}
		if spec.Segments < 3 {
			return spec, fmt.Errorf("scene: vortex segments must be >= 3, got %d", spec.Segments)
		}
		if spec.Rings < 2 {
			return spec, fmt.Errorf("scene: vortex rings must be >= 2, got %d", spec.Rings)
		}

	case VFXTypeAura:
		if spec.Radius == 0 {
			spec.Radius = DefaultVFXAuraRadius
		}
		if spec.Segments == 0 {
			spec.Segments = DefaultVFXAuraSegs
		}
		if spec.Rings == 0 {
			spec.Rings = DefaultVFXAuraRings
		}
		if !isFiniteF64(spec.Radius) || spec.Radius <= 0 {
			return spec, fmt.Errorf("scene: aura radius must be positive, got %v", spec.Radius)
		}
		if spec.Segments < 3 {
			return spec, fmt.Errorf("scene: aura segments must be >= 3, got %d", spec.Segments)
		}
		if spec.Rings < 2 {
			return spec, fmt.Errorf("scene: aura rings must be >= 2, got %d", spec.Rings)
		}
	}

	return spec, nil
}

// buildVFXSlash builds a curved sword-swing crescent ribbon in the XZ plane.
// UV.x runs along the swing arc [0,1], UV.y runs across the blade [0,1] from inner to outer edge,
// and COLOR_0.A encodes smooth tip and blade-edge fade.
func buildVFXSlash(spec VFXMeshSpec) vfxBuiltGeo {
	segs := spec.Segments
	const acrossRows = 3 // inner edge (v=0), blade core (v=0.5), outer edge (v=1)
	taper := *spec.Taper
	arcRad := spec.ArcDeg * math.Pi / 180.0
	startAngle := -0.5 * arcRad

	nVerts := (segs + 1) * acrossRows
	nTris := segs * (acrossRows - 1) * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	minTipWidth := spec.Width * 1e-4

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := startAngle + arcRad*u
		cosT, sinT := math.Cos(theta), math.Sin(theta)

		// Crescent taper: outer edge follows radius, inner edge pinches to radius at both ends.
		taperScale := (1.0 - taper) + taper*math.Sin(math.Pi*u)
		effWidth := max(spec.Width*taperScale, minTipWidth)
		rOuter := spec.Radius
		rInner := max(0.0, rOuter-effWidth)
		tipFade := math.Sin(math.Pi * u)

		for j := 0; j < acrossRows; j++ {
			v := float64(j) / float64(acrossRows-1)
			r := rInner + (rOuter-rInner)*v
			edgeFade := math.Sin(math.Pi * v)
			alpha := vfxClamp01(tipFade * edgeFade)

			positions = append(positions, math3d.Vec3{
				X: float32(r * cosT),
				Y: 0,
				Z: float32(r * sinT),
			})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(alpha)})
		}
	}

	for i := 0; i < segs; i++ {
		base0 := uint32(i * acrossRows)
		base1 := uint32((i + 1) * acrossRows)
		for j := 0; j < acrossRows-1; j++ {
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			indices = append(indices, v00, v10, v11, v00, v11, v01)
		}
	}

	return vfxBuiltGeo{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		vcolors:   vcolors,
		indices:   indices,
		uvFlow:    "u=along-swing, v=across-blade",
		alphaFade: "tip-and-edge-fade",
	}
}

// buildVFXShockwave builds an expanding annular blast ring around +Y with optional dome lift.
// UV.x wraps around the radial angle [0,1], UV.y runs inner-to-outer [0,1],
// and COLOR_0.A encodes smooth inner and outer radial edge fade.
func buildVFXShockwave(spec VFXMeshSpec) vfxBuiltGeo {
	segs := spec.Segments
	const radialRows = 5 // smooth dome profile and radial alpha falloff
	rInner := max(0.0, spec.Radius-0.5*spec.Width)
	rOuter := spec.Radius + 0.5*spec.Width
	dr := max(rOuter-rInner, 1e-6)

	nVerts := (segs + 1) * radialRows
	nTris := segs * (radialRows - 1) * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := 2.0 * math.Pi * u
		cosT, sinT := math.Cos(theta), math.Sin(theta)

		for j := 0; j < radialRows; j++ {
			v := float64(j) / float64(radialRows-1)
			r := rInner + dr*v
			y := spec.Height * math.Sin(math.Pi*v)
			dy := spec.Height * math.Pi * math.Cos(math.Pi*v)

			n := scenescatter.CVecNormalize([3]float64{-dy * cosT, dr, -dy * sinT})
			alpha := vfxClamp01(math.Sin(math.Pi * v))

			positions = append(positions, math3d.Vec3{
				X: float32(r * cosT),
				Y: float32(y),
				Z: float32(r * sinT),
			})
			normals = append(normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(alpha)})
		}
	}

	for i := 0; i < segs; i++ {
		base0 := uint32(i * radialRows)
		base1 := uint32((i + 1) * radialRows)
		for j := 0; j < radialRows-1; j++ {
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			indices = append(indices, v00, v10, v11, v00, v11, v01)
		}
	}

	return vfxBuiltGeo{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		vcolors:   vcolors,
		indices:   indices,
		uvFlow:    "u=radial-angle, v=inner-to-outer",
		alphaFade: "inner-outer-edge-fade",
	}
}

// buildVFXBeam builds either a crossed 2-card X-beam or a tubular beam along +Z,
// with optional deterministic jagged lightning displacement along the spine.
// UV.x runs across the beam [0,1], UV.y runs along the beam length [0,1].
func buildVFXBeam(spec VFXMeshSpec) vfxBuiltGeo {
	segs := spec.Segments
	spine := make([]scenescatter.InternalCurveSample, segs+1)
	rng := vfxPRNG(spec.Seed)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		var ox, oy float64
		if spec.Jagged > 0 && i > 0 && i < segs {
			env := math.Sin(math.Pi * t)
			ox = (rng.nextSigned()) * spec.Jagged * env
			oy = (rng.nextSigned()) * spec.Jagged * env
		}
		spine[i] = scenescatter.InternalCurveSample{
			Pos:    [3]float64{ox, oy, t * spec.Length},
			Radius: 1.0,
		}
		if i > 0 {
			spine[i].ArcLen = spine[i-1].ArcLen + scenecore1.CVecDist(spine[i].Pos, spine[i-1].Pos)
		}
	}

	totalLen := spine[segs].ArcLen
	if totalLen <= 1e-9 {
		totalLen = spec.Length
	}
	frames := scenescatter.ComputeBishopFrames(spine, false, 0, totalLen)

	if spec.Crossed {
		return buildVFXCrossedBeam(spec, spine, frames)
	}
	return buildVFXTubularBeam(spec, spine, frames)
}

func buildVFXCrossedBeam(spec VFXMeshSpec, spine []scenescatter.InternalCurveSample, frames []scenescatter.CurveFrame) vfxBuiltGeo {
	segs := spec.Segments
	const across = 3 // -radius (u=0), center (u=0.5), +radius (u=1)
	nVerts := 2 * (segs + 1) * across
	nTris := 2 * segs * (across - 1) * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	// Two perpendicular cards: Card 0 spans along frame.right (normal +up),
	// Card 1 spans along -frame.up (normal +right).
	for card := range 2 {
		cardOffset := uint32(len(positions))
		for i := 0; i <= segs; i++ {
			v := float64(i) / float64(segs)
			endFade := smoothEndFade(v, 0.15)
			fr := frames[i]
			p := spine[i].Pos

			var spanAxis, cardNormal [3]float64
			if card == 0 {
				spanAxis = fr.Right
				cardNormal = fr.Up
			} else {
				spanAxis = [3]float64{-fr.Up[0], -fr.Up[1], -fr.Up[2]}
				cardNormal = fr.Right
			}

			for j := 0; j < across; j++ {
				u := float64(j) / float64(across-1)
				offset := (2.0*u - 1.0) * spec.Radius
				edgeFade := math.Sin(math.Pi * u)
				alpha := vfxClamp01(endFade * edgeFade)

				positions = append(positions, math3d.Vec3{
					X: float32(p[0] + spanAxis[0]*offset),
					Y: float32(p[1] + spanAxis[1]*offset),
					Z: float32(p[2] + spanAxis[2]*offset),
				})
				normals = append(normals, math3d.Vec3{
					X: float32(cardNormal[0]),
					Y: float32(cardNormal[1]),
					Z: float32(cardNormal[2]),
				})
				uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
				vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(alpha)})
			}
		}

		for i := 0; i < segs; i++ {
			base0 := cardOffset + uint32(i*across)
			base1 := cardOffset + uint32((i+1)*across)
			for j := 0; j < across-1; j++ {
				v00 := base0 + uint32(j)
				v01 := base0 + uint32(j+1)
				v10 := base1 + uint32(j)
				v11 := base1 + uint32(j+1)
				indices = append(indices, v00, v10, v11, v00, v11, v01)
			}
		}
	}

	return vfxBuiltGeo{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		vcolors:   vcolors,
		indices:   indices,
		uvFlow:    "u=across-card, v=along-beam",
		alphaFade: "end-and-edge-fade",
	}
}

func buildVFXTubularBeam(spec VFXMeshSpec, spine []scenescatter.InternalCurveSample, frames []scenescatter.CurveFrame) vfxBuiltGeo {
	segs := spec.Segments
	radial := spec.Rings
	ringStride := radial + 1

	nVerts := (segs + 1) * ringStride
	nTris := segs * radial * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	for i := 0; i <= segs; i++ {
		v := float64(i) / float64(segs)
		alpha := vfxClamp01(smoothEndFade(v, 0.15))
		fr := frames[i]
		p := spine[i].Pos

		for j := 0; j <= radial; j++ {
			u := float64(j) / float64(radial)
			theta := 2.0 * math.Pi * u
			cosT, sinT := math.Cos(theta), math.Sin(theta)

			nx := fr.Right[0]*cosT + fr.Up[0]*sinT
			ny := fr.Right[1]*cosT + fr.Up[1]*sinT
			nz := fr.Right[2]*cosT + fr.Up[2]*sinT
			n := scenescatter.CVecNormalize([3]float64{nx, ny, nz})

			positions = append(positions, math3d.Vec3{
				X: float32(p[0] + n[0]*spec.Radius),
				Y: float32(p[1] + n[1]*spec.Radius),
				Z: float32(p[2] + n[2]*spec.Radius),
			})
			normals = append(normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(alpha)})
		}
	}

	for i := 0; i < segs; i++ {
		base0 := uint32(i * ringStride)
		base1 := uint32((i + 1) * ringStride)
		for j := 0; j < radial; j++ {
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	return vfxBuiltGeo{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		vcolors:   vcolors,
		indices:   indices,
		uvFlow:    "u=around-tube, v=along-beam",
		alphaFade: "end-cap-fade",
	}
}

// buildVFXVortex builds a spiraling whirlwind funnel around +Y from y=0 to y=height.
// Twisting the azimuth angle with height while keeping UV in [0,1]^2 creates spiraling UV flow,
// and COLOR_0.A fades smoothly at both bottom and top rims.
func buildVFXVortex(spec VFXMeshSpec) vfxBuiltGeo {
	segs := spec.Segments
	rings := spec.Rings
	ringStride := segs + 1
	twistTotalRad := (*spec.TwistDeg) * math.Pi / 180.0
	const flarePow = 1.25

	nVerts := (rings + 1) * ringStride
	nTris := rings * segs * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	rSpan := spec.RadiusTop - spec.RadiusBottom

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		y := v * spec.Height
		rad := spec.RadiusBottom + rSpan*math.Pow(v, flarePow)
		var drdv float64
		if v > 0 {
			drdv = rSpan * flarePow * math.Pow(v, flarePow-1.0)
		}
		twistRad := twistTotalRad * v
		alpha := vfxClamp01(smoothEndFade(v, 0.2))

		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0*math.Pi*u + twistRad
			cosT, sinT := math.Cos(theta), math.Sin(theta)

			n := scenescatter.CVecNormalize([3]float64{spec.Height * cosT, -drdv, spec.Height * sinT})

			positions = append(positions, math3d.Vec3{
				X: float32(rad * cosT),
				Y: float32(y),
				Z: float32(rad * sinT),
			})
			normals = append(normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(alpha)})
		}
	}

	for r := 0; r < rings; r++ {
		base0 := uint32(r * ringStride)
		base1 := uint32((r + 1) * ringStride)
		for s := 0; s < segs; s++ {
			v00 := base0 + uint32(s)
			v01 := base0 + uint32(s+1)
			v10 := base1 + uint32(s)
			v11 := base1 + uint32(s+1)
			indices = append(indices, v00, v10, v11, v00, v11, v01)
		}
	}

	return vfxBuiltGeo{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		vcolors:   vcolors,
		indices:   indices,
		uvFlow:    "u=spiral-azimuth, v=bottom-to-top",
		alphaFade: "top-bottom-fade",
	}
}

// buildVFXAura builds an outward-facing energy shield dome (hemi=true) or full sphere shell (hemi=false).
// Outward unit normals drive Fresnel rim shaders, UV spans [0,1]^2, and COLOR_0.A fades cleanly at the base.
func buildVFXAura(spec VFXMeshSpec) vfxBuiltGeo {
	segs := spec.Segments
	rings := spec.Rings
	ringStride := segs + 1

	phiMax := math.Pi
	alphaDesc := "base-fade"
	if spec.Hemi {
		phiMax = 0.5 * math.Pi
		alphaDesc = "ground-base-fade"
	}

	nVerts := (rings + 1) * ringStride
	nTris := rings * segs * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * phiMax
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		alpha := vfxClamp01(vfxSmoothstep(0.0, 0.25, 1.0-v))

		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			cosT, sinT := math.Cos(theta), math.Sin(theta)

			nx := sinPhi * cosT
			ny := cosPhi
			nz := sinPhi * sinT

			positions = append(positions, math3d.Vec3{
				X: float32(spec.Radius * nx),
				Y: float32(spec.Radius * ny),
				Z: float32(spec.Radius * nz),
			})
			normals = append(normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: float32(alpha)})
		}
	}

	for r := 0; r < rings; r++ {
		base0 := uint32(r * ringStride)
		base1 := uint32((r + 1) * ringStride)
		for s := 0; s < segs; s++ {
			v00 := base0 + uint32(s)
			v01 := base0 + uint32(s+1)
			v10 := base1 + uint32(s)
			v11 := base1 + uint32(s+1)
			// At a pole the edge along the ring is a point, and so its triangle has no area.
			if r > 0 {
				indices = append(indices, v00, v01, v11)
			}
			if r < rings-1 || spec.Hemi {
				indices = append(indices, v00, v11, v10)
			}
		}
	}

	return vfxBuiltGeo{
		positions: positions,
		normals:   normals,
		uvs:       uvs,
		vcolors:   vcolors,
		indices:   indices,
		uvFlow:    "u=longitude, v=top-to-base",
		alphaFade: alphaDesc,
	}
}

// vfxRNG is a deterministic SplitMix64 PRNG for jagged lightning displacement.
type vfxRNG struct {
	state uint64
}

func vfxPRNG(seed int64) *vfxRNG {
	return &vfxRNG{state: uint64(seed) + 0x9e3779b97f4a7c15}
}

func (r *vfxRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// nextSigned returns a deterministic float64 in [-1, 1].
func (r *vfxRNG) nextSigned() float64 {
	u := float64(r.NextUint64()>>11) / float64(1<<53)
	return 2.0*u - 1.0
}

func vfxSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := vfxClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

// smoothEndFade returns 0 at t=0 and t=1, smoothly ramping to 1 over margin at both ends.
func smoothEndFade(t, margin float64) float64 {
	if margin <= 0 {
		return 1
	}
	return vfxSmoothstep(0, margin, t) * vfxSmoothstep(0, margin, 1.0-t)
}

func vfxClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func isFiniteF64(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func srgbUnitToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func computeVFXBounds(positions []math3d.Vec3) VFXBounds {
	if len(positions) == 0 {
		return VFXBounds{}
	}
	b := VFXBounds{
		Min: [3]float64{float64(positions[0].X), float64(positions[0].Y), float64(positions[0].Z)},
		Max: [3]float64{float64(positions[0].X), float64(positions[0].Y), float64(positions[0].Z)},
	}
	for _, p := range positions[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		b.Min[0], b.Max[0] = min(b.Min[0], x), max(b.Max[0], x)
		b.Min[1], b.Max[1] = min(b.Min[1], y), max(b.Max[1], y)
		b.Min[2], b.Max[2] = min(b.Min[2], z), max(b.Max[2], z)
	}
	for i := range 3 {
		b.Min[i] = scenescatter.Round6(b.Min[i])
		b.Max[i] = scenescatter.Round6(b.Max[i])
	}
	return b
}

func computeVFXAlphaRange(vcolors []math3d.Vec4) (minA, maxA float64) {
	if len(vcolors) == 0 {
		return 0, 0
	}
	minA = float64(vcolors[0].W)
	maxA = float64(vcolors[0].W)
	for _, c := range vcolors[1:] {
		a := float64(c.W)
		minA = min(minA, a)
		maxA = max(maxA, a)
	}
	return minA, maxA
}
