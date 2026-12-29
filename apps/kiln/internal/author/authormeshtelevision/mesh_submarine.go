package authormeshtelevision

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
	msubDefaultStyle = "research"
	msubEps          = 1e-12
)

// MeshSubmarineOptions configures BuildMeshSubmarine and WriteMeshSubmarineGLB.
type MeshSubmarineOptions struct {
	Style      string
	Length     float64
	Lit        bool
	HullColor  string
	TrimColor  string
	GlassColor string
}

// DefaultMeshSubmarineOptions returns the default options for procedural submarine generation.
func DefaultMeshSubmarineOptions() MeshSubmarineOptions {
	return MeshSubmarineOptions{
		Style:  msubDefaultStyle,
		Length: 0, // 0 selects style default length
		Lit:    true,
	}
}

// MeshSubmarineReport summarizes a BuildMeshSubmarine or WriteMeshSubmarineGLB run.
type MeshSubmarineReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Lit       bool       `json:"lit"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msubStyleSpec struct {
	defaultLength float64
	hullHex       string
	trimHex       string
	glassHex      string
	lightHex      string
	hullRoughness float32
	hullMetallic  float32
	trimRoughness float32
	trimMetallic  float32
	glassAlpha    float32
	glassGlow     float32
	lightGlow     float32
}

func msubSpecForStyle(style string) msubStyleSpec {
	switch style {
	case "research":
		return msubStyleSpec{
			defaultLength: 5.5,
			hullHex:       "#f2b705",
			trimHex:       "#4a525d",
			glassHex:      "#7fd8ff",
			lightHex:      "#fff4cc",
			hullRoughness: 0.34,
			hullMetallic:  0.18,
			trimRoughness: 0.38,
			trimMetallic:  0.82,
			glassAlpha:    0.72,
			glassGlow:     0.22,
			lightGlow:     2.2,
		}
	case "naval":
		return msubStyleSpec{
			defaultLength: 18.0,
			hullHex:       "#2b313a",
			trimHex:       "#1e232a",
			glassHex:      "#4c7a96",
			lightHex:      "#e8f4ff",
			hullRoughness: 0.56,
			hullMetallic:  0.62,
			trimRoughness: 0.42,
			trimMetallic:  0.78,
			glassAlpha:    0.84,
			glassGlow:     0.12,
			lightGlow:     1.6,
		}
	case "nautilus":
		return msubStyleSpec{
			defaultLength: 18.0,
			hullHex:       "#3d352e",
			trimHex:       "#c89b3c",
			glassHex:      "#66d9b8",
			lightHex:      "#ffcf70",
			hullRoughness: 0.62,
			hullMetallic:  0.72,
			trimRoughness: 0.28,
			trimMetallic:  0.88,
			glassAlpha:    0.76,
			glassGlow:     0.28,
			lightGlow:     2.0,
		}
	case "bathyscaphe":
		return msubStyleSpec{
			defaultLength: 4.0,
			hullHex:       "#e85d2a",
			trimHex:       "#d6dce2",
			glassHex:      "#8ee4ff",
			lightHex:      "#fff6d6",
			hullRoughness: 0.38,
			hullMetallic:  0.22,
			trimRoughness: 0.35,
			trimMetallic:  0.75,
			glassAlpha:    0.72,
			glassGlow:     0.24,
			lightGlow:     2.3,
		}
	case "scifi":
		return msubStyleSpec{
			defaultLength: 5.5,
			hullHex:       "#e4ebf2",
			trimHex:       "#253142",
			glassHex:      "#22e6ff",
			lightHex:      "#52f2ff",
			hullRoughness: 0.24,
			hullMetallic:  0.35,
			trimRoughness: 0.30,
			trimMetallic:  0.80,
			glassAlpha:    0.74,
			glassGlow:     0.65,
			lightGlow:     2.5,
		}
	default:
		return msubSpecForStyle("research")
	}
}

type msubNormalizedOpts struct {
	style      string
	length     float64
	lit        bool
	hullColor  [3]float64
	trimColor  [3]float64
	glassColor [3]float64
	lightColor [3]float64
	spec       msubStyleSpec
}

func msubNormalizeOptions(opts MeshSubmarineOptions) (msubNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msubDefaultStyle
	}
	switch style {
	case "research", "naval", "nautilus", "bathyscaphe", "scifi":
	default:
		return msubNormalizedOpts{}, fmt.Errorf("gen mesh submarine: unsupported style %q (want research, naval, nautilus, bathyscaphe, or scifi)", opts.Style)
	}

	spec := msubSpecForStyle(style)

	length := opts.Length
	if !msubIsFinite(length) || length < 0 {
		return msubNormalizedOpts{}, fmt.Errorf("gen mesh submarine: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = spec.defaultLength
	}

	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = spec.hullHex
	}
	hullCol, err := msubParseHexRGBLinear(hullHex)
	if err != nil {
		return msubNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = spec.trimHex
	}
	trimCol, err := msubParseHexRGBLinear(trimHex)
	if err != nil {
		return msubNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = spec.glassHex
	}
	glassCol, err := msubParseHexRGBLinear(glassHex)
	if err != nil {
		return msubNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	lightCol, err := msubParseHexRGBLinear(spec.lightHex)
	if err != nil {
		return msubNormalizedOpts{}, fmt.Errorf("gen mesh submarine: light-color: %w", err)
	}

	return msubNormalizedOpts{
		style:      style,
		length:     length,
		lit:        opts.Lit,
		hullColor:  hullCol,
		trimColor:  trimCol,
		glassColor: glassCol,
		lightColor: lightCol,
		spec:       spec,
	}, nil
}

// BuildMeshSubmarine generates a procedural multi-material submarine scene graph and report.
func BuildMeshSubmarine(opts MeshSubmarineOptions) (*scenemodel.Built, MeshSubmarineReport, error) {
	cfg, err := msubNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSubmarineReport{}, err
	}

	hull := &msubBuilder{}
	trim := &msubBuilder{}
	glass := &msubBuilder{}
	light := &msubBuilder{}

	switch cfg.style {
	case "research":
		msubBuildResearch(cfg.length, hull, trim, glass, light)
	case "naval":
		msubBuildNaval(cfg.length, hull, trim, glass, light)
	case "nautilus":
		msubBuildNautilus(cfg.length, hull, trim, glass, light)
	case "bathyscaphe":
		msubBuildBathyscaphe(cfg.length, hull, trim, glass, light)
	case "scifi":
		msubBuildSciFi(cfg.length, hull, trim, glass, light)
	}

	// Center the assembled craft at the origin (0, 0, 0) while keeping bow facing +Z.
	builders := []*msubBuilder{hull, trim, glass, light}
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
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
	if math.IsInf(bMin[0], 0) {
		return nil, MeshSubmarineReport{}, fmt.Errorf("gen mesh submarine: style %q produced no geometry", cfg.style)
	}

	cx := float32((bMin[0] + bMax[0]) * 0.5)
	cy := float32((bMin[1] + bMax[1]) * 0.5)
	cz := float32((bMin[2] + bMax[2]) * 0.5)
	for _, b := range builders {
		for i := range b.pos {
			b.pos[i].X -= cx
			b.pos[i].Y -= cy
			b.pos[i].Z -= cz
		}
	}

	glassEmissive := math3d.Vec3{}
	lightEmissive := math3d.Vec3{}
	lightBase := math3d.Vec4{X: 0.25, Y: 0.28, Z: 0.30, W: 1.0}
	if cfg.lit {
		glassEmissive = math3d.Vec3{
			X: float32(cfg.glassColor[0]) * cfg.spec.glassGlow,
			Y: float32(cfg.glassColor[1]) * cfg.spec.glassGlow,
			Z: float32(cfg.glassColor[2]) * cfg.spec.glassGlow,
		}
		lightBase = math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		}
		lightEmissive = math3d.Vec3{
			X: float32(cfg.lightColor[0]) * cfg.spec.lightGlow,
			Y: float32(cfg.lightColor[1]) * cfg.spec.lightGlow,
			Z: float32(cfg.lightColor[2]) * cfg.spec.lightGlow,
		}
	}

	type msubSlot struct {
		name    string
		builder *msubBuilder
		mat     scenemodel.Material
	}

	slots := []msubSlot{
		{
			name:    "sub_hull",
			builder: hull,
			mat: scenemodel.Material{
				Name: "sub_hull",
				BaseColor: math3d.Vec4{
					X: float32(cfg.hullColor[0]),
					Y: float32(cfg.hullColor[1]),
					Z: float32(cfg.hullColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.hullRoughness,
				Metallic:  cfg.spec.hullMetallic,
			},
		},
		{
			name:    "sub_trim",
			builder: trim,
			mat: scenemodel.Material{
				Name: "sub_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.trimRoughness,
				Metallic:  cfg.spec.trimMetallic,
			},
		},
		{
			name:    "sub_glass",
			builder: glass,
			mat: scenemodel.Material{
				Name: "sub_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: cfg.spec.glassAlpha,
				},
				Roughness: 0.08,
				Metallic:  0.10,
				Emissive:  glassEmissive,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			name:    "sub_light",
			builder: light,
			mat: scenemodel.Material{
				Name:      "sub_light",
				BaseColor: lightBase,
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  lightEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	outMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < outMin[0] {
				outMin[0] = x
			}
			if y < outMin[1] {
				outMin[1] = y
			}
			if z < outMin[2] {
				outMin[2] = z
			}
			if x > outMax[0] {
				outMax[0] = x
			}
			if y > outMax[1] {
				outMax[1] = y
			}
			if z > outMax[2] {
				outMax[2] = z
			}
		}

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "submarine_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshSubmarineReport{}, fmt.Errorf("gen mesh submarine: build scene graph: %w", err)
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

	rep := MeshSubmarineReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Lit:       cfg.lit,
		Submeshes: len(parts),
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: msubCleanVec3(outMin),
		BoundsMax: msubCleanVec3(outMax),
	}
	return built, rep, nil
}

// WriteMeshSubmarineGLB generates a procedural submarine mesh and writes it atomically to outPath.
func WriteMeshSubmarineGLB(outPath string, opts MeshSubmarineOptions) (MeshSubmarineReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSubmarineReport{}, errors.New("gen mesh submarine: output path is required")
	}

	built, rep, err := BuildMeshSubmarine(opts)
	if err != nil {
		return MeshSubmarineReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSubmarineReport{}, fmt.Errorf("gen mesh submarine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSubmarineReport{}, fmt.Errorf("gen mesh submarine: mkdir: %w", err)
	}
	if err := msubWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSubmarineReport{}, fmt.Errorf("gen mesh submarine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Research Submersible ---
// Iconic yellow/white deep-sea exploration submersible (Alvin/Subnautica style)
// with hemispherical acrylic bubble viewport dome, twin articulated manipulator
// arms, twin side thruster pods, landing skids, and glowing floodlight headlights.
func msubBuildResearch(L float64, hull, trim, glass, light *msubBuilder) {
	rxMax := L * 0.205
	ryMax := L * 0.215

	// Main teardrop-ovoid hull along Z from -0.45L to +0.34L.
	profile := []msubLatheRing{
		{z: -0.46 * L, rx: 0, ry: 0},
		{z: -0.44 * L, rx: rxMax * 0.24, ry: ryMax * 0.24},
		{z: -0.36 * L, rx: rxMax * 0.56, ry: ryMax * 0.58},
		{z: -0.22 * L, rx: rxMax * 0.86, ry: ryMax * 0.88},
		{z: -0.04 * L, rx: rxMax * 1.00, ry: ryMax * 1.00},
		{z: 0.14 * L, rx: rxMax * 0.98, ry: ryMax * 0.96},
		{z: 0.26 * L, rx: rxMax * 0.86, ry: ryMax * 0.84},
		{z: 0.34 * L, rx: rxMax * 0.72, ry: ryMax * 0.70},
		{z: 0.34 * L, rx: 0, ry: 0},
	}
	hull.AddLatheZ(profile, 28, [3]float64{0, 0, 0})

	// Dorsal fairing / ballast hump and conning hatch on top (+Y).
	hull.AddBox([3]float64{0, ryMax * 0.96, -0.06 * L}, [3]float64{rxMax * 0.42, ryMax * 0.30, 0.22 * L}, 0, 0, 0)
	trim.AddCylinder([3]float64{0, ryMax * 1.24, 0.02 * L}, [3]float64{0, ryMax * 1.46, 0.02 * L}, rxMax*0.30, rxMax*0.26, 20, true, true)
	trim.addTorusY([3]float64{0, ryMax * 1.45, 0.02 * L}, rxMax*0.27, rxMax*0.035, 20, 10)
	// Dorsal strobe beacon.
	trim.AddCylinder([3]float64{0, ryMax * 1.25, -0.20 * L}, [3]float64{0, ryMax * 1.56, -0.20 * L}, rxMax*0.04, rxMax*0.03, 10, true, true)
	light.AddSphere([3]float64{0, ryMax * 1.60, -0.20 * L}, rxMax*0.065, 12, 8)

	// Hemispherical front acrylic bubble viewport dome (+Z).
	domeR := rxMax * 0.74
	domeZ := 0.32 * L
	glass.addHemisphereZ([3]float64{0, -0.01 * L, domeZ}, domeR, 28, 14, true)
	trim.AddTorusZ([3]float64{0, -0.01 * L, domeZ + 0.01*L}, domeR*1.02, rxMax*0.07, 28, 12)

	// Hull side bumper rails.
	for _, side := range []float64{-1, 1} {
		trim.AddCylinder(
			[3]float64{side * rxMax * 1.03, -ryMax * 0.05, -0.22 * L},
			[3]float64{side * rxMax * 0.98, -ryMax * 0.05, 0.24 * L},
			rxMax*0.045, rxMax*0.045, 12, true, true,
		)
	}

	// Twin articulated manipulator arms mounted under the bow.
	for _, side := range []float64{-1, 1} {
		p0 := [3]float64{side * rxMax * 0.56, -ryMax * 0.68, 0.20 * L}
		p1 := [3]float64{side * rxMax * 0.74, -ryMax * 0.86, 0.36 * L}
		p2 := [3]float64{side * rxMax * 0.44, -ryMax * 0.74, 0.48 * L}
		trim.AddSphere(p0, rxMax*0.08, 10, 8)
		trim.AddCylinder(p0, p1, rxMax*0.05, rxMax*0.045, 10, true, true)
		trim.AddSphere(p1, rxMax*0.068, 10, 8)
		trim.AddCylinder(p1, p2, rxMax*0.042, rxMax*0.036, 10, true, true)
		trim.AddSphere(p2, rxMax*0.05, 10, 8)
		// Twin pincer claws.
		for _, claw := range []float64{-1, 1} {
			tip := [3]float64{p2[0] + claw*rxMax*0.07, p2[1] - ryMax*0.02, p2[2] + 0.055*L}
			trim.AddCylinder(p2, tip, rxMax*0.024, rxMax*0.012, 8, true, true)
		}
	}

	// Twin side thruster pods on horizontal pylons.
	for _, side := range []float64{-1, 1} {
		pylonIn := [3]float64{side * rxMax * 0.84, ryMax * 0.08, -0.14 * L}
		pylonOut := [3]float64{side * rxMax * 1.38, ryMax * 0.08, -0.14 * L}
		trim.AddCylinder(pylonIn, pylonOut, rxMax*0.07, rxMax*0.06, 12, true, true)
		msubAddShroudedPropeller(trim, pylonOut, rxMax*0.24, 0.14*L, 4, true)
	}

	// Stern rudder fin and auxiliary rear thruster.
	trim.AddFin([3]float64{0, 0, -0.40 * L}, 0.02*L, ryMax*1.45, 0.14*L, 0.08*L, 0, 0, 0)
	msubAddShroudedPropeller(trim, [3]float64{0, 0, -0.47 * L}, rxMax*0.26, 0.12*L, 4, true)

	// Tubular landing skids beneath the hull.
	skidY := -ryMax * 1.24
	for _, side := range []float64{-1, 1} {
		sx := side * rxMax * 0.72
		trim.AddCylinder([3]float64{sx, skidY, -0.32 * L}, [3]float64{sx, skidY, 0.30 * L}, rxMax*0.055, rxMax*0.055, 12, true, true)
		trim.AddCylinder([3]float64{sx, skidY, 0.30 * L}, [3]float64{sx, skidY + ryMax*0.18, 0.38 * L}, rxMax*0.055, rxMax*0.04, 12, true, true)
		// Front and rear struts to hull.
		trim.AddCylinder([3]float64{sx, skidY, 0.16 * L}, [3]float64{side * rxMax * 0.56, -ryMax * 0.74, 0.12 * L}, rxMax*0.045, rxMax*0.045, 10, true, true)
		trim.AddCylinder([3]float64{sx, skidY, -0.20 * L}, [3]float64{side * rxMax * 0.56, -ryMax * 0.74, -0.18 * L}, rxMax*0.045, rxMax*0.045, 10, true, true)
	}
	// Crossbar between skids.
	trim.AddCylinder([3]float64{-rxMax * 0.72, skidY, -0.20 * L}, [3]float64{rxMax * 0.72, skidY, -0.20 * L}, rxMax*0.04, rxMax*0.04, 10, true, true)

	// Front floodlight pods above/beside the viewport dome.
	for _, side := range []float64{-1, 1} {
		base := [3]float64{side * rxMax * 0.56, ryMax * 0.58, 0.24 * L}
		front := [3]float64{side * rxMax * 0.62, ryMax * 0.64, 0.36 * L}
		trim.AddCylinder(base, front, rxMax*0.09, rxMax*0.11, 14, true, true)
		light.addHemisphereZ(front, rxMax*0.10, 14, 8, true)
	}
}

// --- Style 2: Naval Attack Submarine ---
// Sleek modern dark-steel military attack submarine with teardrop pressure hull,
// conning sail tower, periscope mast, diving planes, cruciform stern rudders,
// and 5-blade shrouded stern propeller.
func msubBuildNaval(L float64, hull, trim, glass, light *msubBuilder) {
	r := L * 0.068

	// Classic Albacore teardrop pressure hull along Z from -0.47L to +0.50L.
	profile := []msubLatheRing{
		{z: -0.47 * L, rx: 0, ry: 0},
		{z: -0.45 * L, rx: r * 0.22, ry: r * 0.22},
		{z: -0.38 * L, rx: r * 0.54, ry: r * 0.54},
		{z: -0.26 * L, rx: r * 0.86, ry: r * 0.86},
		{z: -0.10 * L, rx: r * 1.00, ry: r * 1.00},
		{z: 0.16 * L, rx: r * 1.00, ry: r * 1.00},
		{z: 0.30 * L, rx: r * 0.94, ry: r * 0.94},
		{z: 0.40 * L, rx: r * 0.76, ry: r * 0.76},
		{z: 0.46 * L, rx: r * 0.48, ry: r * 0.48},
		{z: 0.492 * L, rx: r * 0.20, ry: r * 0.20},
		{z: 0.50 * L, rx: 0, ry: 0},
	}
	hull.AddLatheZ(profile, 32, [3]float64{0, 0, 0})

	// Subtle dorsal deck casing strip along the spine.
	hull.AddBox([3]float64{0, r * 0.86, -0.02 * L}, [3]float64{r * 0.36, r * 0.18, 0.32 * L}, 0, 0, 0)

	// Conning sail tower (streamlined vertical fin-box).
	sailZ := 0.14 * L
	sailH := r * 1.65
	sailLen := 0.13 * L
	hull.AddBox([3]float64{0, r*0.92 + sailH*0.5, sailZ}, [3]float64{r * 0.28, sailH * 0.5, sailLen * 0.5}, 0, 0, 0)
	// Rounded leading edge of sail.
	hull.AddCylinder(
		[3]float64{0, r * 0.85, sailZ + sailLen*0.5},
		[3]float64{0, r*0.92 + sailH, sailZ + sailLen*0.46},
		r*0.28, r*0.25, 16, true, true,
	)

	// Bridge viewport window strip on upper leading edge of sail.
	glass.AddBox([3]float64{0, r*0.92 + sailH*0.76, sailZ + sailLen*0.56}, [3]float64{r * 0.20, r * 0.14, r * 0.16}, 0, 0, 0)

	// Fairwater diving planes protruding from both sides of the sail.
	for _, side := range []float64{-1, 1} {
		trim.AddFin(
			[3]float64{side * (r*0.26 + r*0.62), r*0.92 + sailH*0.55, sailZ + 0.01*L},
			r*1.24, r*0.10, 0.045*L, 0.028*L, 0, 0, 0,
		)
	}

	// Periscope, radar, and snorkel masts atop the sail.
	sailTop := r*0.92 + sailH
	// Main attack periscope with optical head.
	trim.AddCylinder([3]float64{0, sailTop, sailZ + 0.025*L}, [3]float64{0, sailTop + r*1.15, sailZ + 0.025*L}, r*0.075, r*0.055, 12, true, true)
	trim.AddBox([3]float64{0, sailTop + r*1.15, sailZ + 0.025*L + r*0.08}, [3]float64{r * 0.065, r * 0.085, r * 0.13}, 0, 0, 0)
	glass.AddBox([3]float64{0, sailTop + r*1.15, sailZ + 0.025*L + r*0.21}, [3]float64{r * 0.05, r * 0.055, r * 0.02}, 0, 0, 0)
	// Communications / radar mast.
	trim.AddCylinder([3]float64{0, sailTop, sailZ - 0.015*L}, [3]float64{0, sailTop + r*0.85, sailZ - 0.015*L}, r*0.06, r*0.045, 10, true, true)
	// Snorkel mast.
	trim.AddCylinder([3]float64{0, sailTop, sailZ - 0.042*L}, [3]float64{0, sailTop + r*0.62, sailZ - 0.042*L}, r*0.08, r*0.07, 10, true, true)

	// Cruciform stern stabilizers (vertical upper/lower rudders + horizontal hydroplanes).
	sternZ := -0.39 * L
	// Upper vertical rudder.
	trim.AddFin([3]float64{0, r * 0.92, sternZ}, r*0.12, r*1.35, 0.075*L, 0.042*L, 0, 0, 0)
	// Lower vertical rudder.
	trim.AddFin([3]float64{0, -r * 0.88, sternZ}, r*0.12, r*1.25, 0.075*L, 0.042*L, 0, 0, 0)
	// Port & starboard horizontal stern planes.
	for _, side := range []float64{-1, 1} {
		trim.AddFin([3]float64{side * r * 0.95, 0, sternZ}, r*1.35, r*0.10, 0.07*L, 0.04*L, 0, 0, 0)
	}

	// 5-blade shrouded pump-jet stern propeller.
	msubAddShroudedPropeller(trim, [3]float64{0, 0, -0.475 * L}, r*0.58, 0.045*L, 5, true)

	// Navigation & docking lights (sail front, sail flanks, bow chin).
	light.AddSphere([3]float64{0, r*0.92 + sailH*0.92, sailZ + sailLen*0.50}, r*0.07, 10, 8)
	for _, side := range []float64{-1, 1} {
		light.AddSphere([3]float64{side * r * 0.30, r*0.92 + sailH*0.72, sailZ + sailLen*0.25}, r*0.055, 10, 8)
	}
	light.AddSphere([3]float64{0, -r * 0.35, 0.475 * L}, r*0.09, 12, 8)
}

// --- Style 3: Steampunk Nautilus ---
// Victorian riveted brass-and-iron Nemo-style submarine with spiked ram prow,
// dorsal viewing dome, porthole rings, and serrated dorsal spine.
func msubBuildNautilus(L float64, hull, trim, glass, light *msubBuilder) {
	r := L * 0.078

	// Elongated Victorian cigar/spindle iron hull.
	profile := []msubLatheRing{
		{z: -0.46 * L, rx: 0, ry: 0},
		{z: -0.42 * L, rx: r * 0.30, ry: r * 0.30},
		{z: -0.32 * L, rx: r * 0.66, ry: r * 0.68},
		{z: -0.18 * L, rx: r * 0.94, ry: r * 0.96},
		{z: 0.00 * L, rx: r * 1.00, ry: r * 1.02},
		{z: 0.18 * L, rx: r * 0.92, ry: r * 0.94},
		{z: 0.32 * L, rx: r * 0.62, ry: r * 0.64},
		{z: 0.41 * L, rx: r * 0.28, ry: r * 0.28},
		{z: 0.43 * L, rx: 0, ry: 0},
	}
	hull.AddLatheZ(profile, 28, [3]float64{0, 0, 0})

	// Riveted brass hull bands encircling the iron hull.
	bandZs := []float64{-0.28 * L, -0.12 * L, 0.04 * L, 0.20 * L, 0.32 * L}
	bandRs := []float64{r * 0.76, r * 0.98, r * 1.02, r * 0.90, r * 0.64}
	for i, bz := range bandZs {
		trim.AddTorusZ([3]float64{0, 0, bz}, bandRs[i], r*0.055, 28, 10)
	}

	// Spiked brass ram prow jutting forward to +0.50L.
	trim.AddTorusZ([3]float64{0, 0, 0.40 * L}, r*0.30, r*0.07, 20, 10)
	trim.AddCylinder([3]float64{0, 0, 0.39 * L}, [3]float64{0, 0, 0.50 * L}, r*0.26, r*0.02, 8, true, true)
	// Four reinforcing ram flutes.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		fx := math.Cos(ang) * r * 0.18
		fy := math.Sin(ang) * r * 0.18
		trim.AddCylinder([3]float64{fx, fy, 0.36 * L}, [3]float64{0, 0, 0.49 * L}, r*0.05, r*0.015, 6, true, true)
	}

	// Dorsal wheelhouse & hemispherical glass observation dome with brass ribs.
	domeZ := 0.10 * L
	domeY := r * 0.96
	domeR := r * 0.56
	trim.AddCylinder([3]float64{0, domeY - r*0.18, domeZ}, [3]float64{0, domeY + r*0.12, domeZ}, domeR*1.08, domeR*1.02, 24, true, true)
	glass.addHemisphereY([3]float64{0, domeY + r*0.10, domeZ}, domeR*0.95, 24, 12, true)
	trim.addTorusY([3]float64{0, domeY + r*0.12, domeZ}, domeR*1.00, r*0.05, 24, 10)
	// Brass meridian cage ribs over the observation dome.
	for i := 0; i < 4; i++ {
		yaw := float64(i) * math.Pi * 0.25
		trim.addArchRib([3]float64{0, domeY + r*0.10, domeZ}, domeR*0.99, r*0.032, yaw, 14)
	}

	// Circular porthole rings along port and starboard flanks.
	portholeZs := []float64{-0.20 * L, -0.04 * L, 0.12 * L, 0.26 * L}
	portholeRs := []float64{r * 0.90, r * 1.00, r * 0.96, r * 0.78}
	for i, pz := range portholeZs {
		for _, side := range []float64{-1, 1} {
			px := side * portholeRs[i]
			trim.AddTorusX([3]float64{px, r * 0.08, pz}, r*0.22, r*0.045, 18, 8)
			glass.AddSphere([3]float64{px - side*r*0.02, r * 0.08, pz}, r*0.19, 14, 10)
		}
	}

	// Serrated dorsal spine crest along the top ridge behind the wheelhouse.
	for i := 0; i < 7; i++ {
		t := float64(i) / 6.0
		sz := -0.04*L - t*0.32*L
		hullR := r * (0.98 - 0.56*t)
		spikeH := r * (0.48 - 0.16*t)
		trim.AddFin([3]float64{0, hullR + spikeH*0.42, sz}, r*0.08, spikeH, 0.042*L, 0.008*L, 0, 0, 0)
	}

	// Ventral keel fin and horizontal diving planes.
	trim.AddFin([3]float64{0, -r * 1.12, -0.05 * L}, r*0.10, r*0.42, 0.42*L, 0.34*L, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		trim.AddFin([3]float64{side * r * 1.15, -r * 0.10, 0.18 * L}, r*0.85, r*0.08, 0.065*L, 0.035*L, 0, 0, 0)
		trim.AddFin([3]float64{side * r * 0.85, 0, -0.37 * L}, r*0.95, r*0.08, 0.06*L, 0.032*L, 0, 0, 0)
	}

	// Shrouded 4-blade brass stern propeller.
	msubAddShroudedPropeller(trim, [3]float64{0, 0, -0.47 * L}, r*0.54, 0.045*L, 4, true)

	// Glowing bow searchlight lantern perched above the ram prow.
	lanternPos := [3]float64{0, r * 0.52, 0.34 * L}
	trim.AddCylinder([3]float64{0, r * 0.36, 0.31 * L}, lanternPos, r*0.12, r*0.15, 14, true, true)
	light.addHemisphereZ(lanternPos, r*0.14, 14, 8, true)
}

// --- Style 4: Bathyscaphe ---
// Compact spherical deep-trench diving bell/pod suspended below a cylindrical
// buoyancy float hull with bottom viewport.
func msubBuildBathyscaphe(L float64, hull, trim, glass, light *msubBuilder) {
	floatR := L * 0.18
	floatY := L * 0.22

	// Upper cylindrical buoyancy float hull with rounded caps.
	profile := []msubLatheRing{
		{z: -0.50 * L, rx: 0, ry: 0},
		{z: -0.46 * L, rx: floatR * 0.58, ry: floatR * 0.54},
		{z: -0.38 * L, rx: floatR * 0.96, ry: floatR * 0.90},
		{z: -0.26 * L, rx: floatR * 1.00, ry: floatR * 0.94},
		{z: 0.26 * L, rx: floatR * 1.00, ry: floatR * 0.94},
		{z: 0.38 * L, rx: floatR * 0.96, ry: floatR * 0.90},
		{z: 0.46 * L, rx: floatR * 0.58, ry: floatR * 0.54},
		{z: 0.50 * L, rx: 0, ry: 0},
	}
	hull.AddLatheZ(profile, 28, [3]float64{0, floatY, 0})

	// Dorsal access conning trunk and hatch atop the float.
	trim.AddCylinder([3]float64{0, floatY + floatR*0.86, 0.04 * L}, [3]float64{0, floatY + floatR*1.48, 0.04 * L}, floatR*0.42, floatR*0.38, 20, true, true)
	trim.addTorusY([3]float64{0, floatY + floatR*1.46, 0.04 * L}, floatR*0.40, floatR*0.055, 20, 10)
	// Dorsal beacon.
	light.AddSphere([3]float64{0, floatY + floatR*1.58, -0.18 * L}, floatR*0.10, 12, 8)
	trim.AddCylinder([3]float64{0, floatY + floatR*0.90, -0.18 * L}, [3]float64{0, floatY + floatR*1.52, -0.18 * L}, floatR*0.05, floatR*0.04, 10, true, true)

	// Side ballast trim bands and suspension collar on float.
	for _, bz := range []float64{-0.22 * L, 0.22 * L} {
		trim.AddTorusZ([3]float64{0, floatY, bz}, floatR*1.01, floatR*0.05, 28, 10)
	}

	// Suspended spherical deep-trench pressure gondola below the float.
	podR := L * 0.225
	podY := -L * 0.16
	podZ := 0.04 * L
	hull.AddSphere([3]float64{0, podY, podZ}, podR, 28, 18)
	// Equatorial structural flange ring around the sphere.
	trim.addTorusY([3]float64{0, podY, podZ}, podR*1.02, podR*0.075, 28, 10)

	// Heavy vertical access tube + 4 angled suspension struts connecting float to sphere.
	trim.AddCylinder([3]float64{0, podY + podR*0.86, podZ}, [3]float64{0, floatY - floatR*0.75, podZ}, podR*0.34, podR*0.34, 16, true, true)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := [3]float64{sx * podR * 0.70, podY + podR*0.48, podZ + sz*podR*0.58}
			pTop := [3]float64{sx * floatR * 0.72, floatY - floatR*0.72, podZ + sz*0.18*L}
			trim.AddCylinder(pBot, pTop, podR*0.065, podR*0.065, 10, true, true)
		}
	}

	// Bottom-forward acrylic viewport dome on the underside/front of the sphere.
	vpCenter := [3]float64{0, podY - podR*0.62, podZ + podR*0.46}
	glass.AddSphere(vpCenter, podR*0.46, 20, 14)
	trim.addTorusY([3]float64{0, podY - podR*0.82, podZ + podR*0.18}, podR*0.46, podR*0.06, 22, 10)
	// Side observation portholes on the sphere.
	for _, side := range []float64{-1, 1} {
		trim.AddTorusX([3]float64{side * podR * 0.96, podY - podR*0.08, podZ}, podR*0.24, podR*0.05, 18, 8)
		glass.AddSphere([3]float64{side * podR * 0.93, podY - podR*0.08, podZ}, podR*0.20, 14, 10)
	}

	// Twin side electric thruster pods mounted to the float.
	for _, side := range []float64{-1, 1} {
		pIn := [3]float64{side * floatR * 0.92, floatY, -0.06 * L}
		pOut := [3]float64{side * floatR * 1.56, floatY, -0.06 * L}
		trim.AddCylinder(pIn, pOut, floatR*0.09, floatR*0.08, 12, true, true)
		msubAddShroudedPropeller(trim, pOut, floatR*0.34, 0.14*L, 4, true)
	}

	// Stern stabilizer fin on the float.
	trim.AddFin([3]float64{0, floatY, -0.45 * L}, floatR*0.12, floatR*1.45, 0.12*L, 0.06*L, 0, 0, 0)

	// Twin angled deep-trench floodlight pods beneath the bow of the float.
	for _, side := range []float64{-1, 1} {
		base := [3]float64{side * floatR * 0.54, floatY - floatR*0.92, 0.30 * L}
		front := [3]float64{side * floatR * 0.58, floatY - floatR*1.04, 0.42 * L}
		trim.AddCylinder(base, front, floatR*0.12, floatR*0.14, 14, true, true)
		light.addHemisphereZ(front, floatR*0.13, 14, 8, true)
	}
}

// --- Style 5: Sci-Fi Abyssal Explorer ---
// Futuristic streamlined ocean-world explorer sub with panoramic glowing cyan
// cockpit canopy, twin wingtip hydro-jets, and sleek tail stabilizer.
func msubBuildSciFi(L float64, hull, trim, glass, light *msubBuilder) {
	rxMax := L * 0.22
	ryMax := L * 0.145

	// Streamlined flattened-ovoid hydrodynamic hull.
	profile := []msubLatheRing{
		{z: -0.49 * L, rx: 0, ry: 0},
		{z: -0.45 * L, rx: rxMax * 0.26, ry: ryMax * 0.28},
		{z: -0.34 * L, rx: rxMax * 0.58, ry: ryMax * 0.62},
		{z: -0.18 * L, rx: rxMax * 0.90, ry: ryMax * 0.92},
		{z: 0.00 * L, rx: rxMax * 1.00, ry: ryMax * 1.00},
		{z: 0.18 * L, rx: rxMax * 0.94, ry: ryMax * 0.94},
		{z: 0.34 * L, rx: rxMax * 0.72, ry: ryMax * 0.76},
		{z: 0.44 * L, rx: rxMax * 0.42, ry: ryMax * 0.46},
		{z: 0.50 * L, rx: 0, ry: 0},
	}
	hull.AddLatheZ(profile, 32, [3]float64{0, 0, 0})

	// Sculpted dorsal intake crest & ventral keel spine.
	hull.AddBox([3]float64{0, ryMax * 0.92, -0.12 * L}, [3]float64{rxMax * 0.26, ryMax * 0.28, 0.22 * L}, 0, 0, 0)
	trim.AddBox([3]float64{0, -ryMax * 0.92, -0.04 * L}, [3]float64{rxMax * 0.24, ryMax * 0.18, 0.28 * L}, 0, 0, 0)

	// Panoramic glowing cyan cockpit canopy wrapping across the upper/front bow.
	canopyProfile := []msubLatheRing{
		{z: 0.02 * L, rx: 0, ry: 0},
		{z: 0.08 * L, rx: rxMax * 0.62, ry: ryMax * 0.68},
		{z: 0.22 * L, rx: rxMax * 0.78, ry: ryMax * 0.84},
		{z: 0.36 * L, rx: rxMax * 0.68, ry: ryMax * 0.72},
		{z: 0.45 * L, rx: rxMax * 0.38, ry: ryMax * 0.40},
		{z: 0.49 * L, rx: 0, ry: 0},
	}
	glass.AddLatheZ(canopyProfile, 28, [3]float64{0, ryMax * 0.34, 0})

	// Sleek visor frame ribs along the canopy.
	for _, side := range []float64{-1, 1} {
		trim.AddCylinder(
			[3]float64{side * rxMax * 0.76, ryMax * 0.26, 0.10 * L},
			[3]float64{side * rxMax * 0.42, ryMax * 0.24, 0.44 * L},
			rxMax*0.038, rxMax*0.028, 10, true, true,
		)
	}

	// Twin swept stub wings carrying wingtip hydro-jet nacelles.
	for _, side := range []float64{-1, 1} {
		// Swept wing blade.
		trim.AddFin(
			[3]float64{side * rxMax * 1.38, -ryMax * 0.06, -0.06 * L},
			rxMax*1.05, ryMax*0.18, 0.24*L, 0.13*L, 0, 0, -side*0.10,
		)
		// Wingtip cylindrical hydro-jet nacelle.
		nacX := side * rxMax * 1.92
		nacY := -ryMax * 0.10
		trim.AddCylinder(
			[3]float64{nacX, nacY, -0.22 * L},
			[3]float64{nacX, nacY, 0.10 * L},
			rxMax*0.19, rxMax*0.17, 20, true, true,
		)
		// Glowing cyan intake & exhaust thruster rings.
		light.AddTorusZ([3]float64{nacX, nacY, 0.10 * L}, rxMax*0.14, rxMax*0.035, 20, 10)
		light.AddTorusZ([3]float64{nacX, nacY, -0.22 * L}, rxMax*0.15, rxMax*0.04, 20, 10)
	}

	// Sleek V-tail stabilizers and rear vector-thruster nozzle.
	for _, side := range []float64{-1, 1} {
		trim.AddFin(
			[3]float64{side * rxMax * 0.56, ryMax * 0.76, -0.38 * L},
			rxMax*0.10, ryMax*1.40, 0.15*L, 0.07*L, 0, 0, side*0.58,
		)
	}
	trim.AddFin([3]float64{0, -ryMax * 0.65, -0.40 * L}, rxMax*0.10, ryMax*0.90, 0.12*L, 0.05*L, 0, 0, 0)
	trim.AddTorusZ([3]float64{0, 0, -0.48 * L}, rxMax*0.24, rxMax*0.055, 22, 10)
	light.AddTorusZ([3]float64{0, 0, -0.49 * L}, rxMax*0.18, rxMax*0.04, 22, 10)

	// Integrated twin bow LED floodlight bars.
	for _, side := range []float64{-1, 1} {
		light.AddBox([3]float64{side * rxMax * 0.34, -ryMax * 0.24, 0.43 * L}, [3]float64{rxMax * 0.12, ryMax * 0.07, 0.025 * L}, 0, 0, 0)
	}
}

// --- Shared Complex Sub-Assemblies ---

func msubAddShroudedPropeller(b *msubBuilder, center [3]float64, radius, length float64, blades int, shrouded bool) {
	if blades < 3 {
		blades = 3
	}
	// Tapered spinner hub.
	hubR := radius * 0.26
	b.AddCylinder(
		[3]float64{center[0], center[1], center[2] + length*0.42},
		[3]float64{center[0], center[1], center[2] - length*0.48},
		hubR, hubR*0.45, 14, true, true,
	)

	// Pitched blades around Z axis.
	for i := 0; i < blades; i++ {
		ang := float64(i) * 2 * math.Pi / float64(blades)
		bladeSpan := radius * 0.72
		rMid := hubR*0.7 + bladeSpan*0.5
		bx := center[0] + math.Cos(ang)*rMid
		by := center[1] + math.Sin(ang)*rMid
		b.AddBox(
			[3]float64{bx, by, center[2]},
			[3]float64{bladeSpan * 0.5, radius * 0.14, length * 0.14},
			0, 0.42, ang,
		)
	}

	// Annular thruster shroud duct + 4 support struts.
	if shrouded {
		b.AddTorusZ(center, radius, radius*0.14, 22, 10)
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			p0 := [3]float64{center[0] + math.Cos(ang)*hubR*0.8, center[1] + math.Sin(ang)*hubR*0.8, center[2] + length*0.26}
			p1 := [3]float64{center[0] + math.Cos(ang)*radius*0.95, center[1] + math.Sin(ang)*radius*0.95, center[2] + length*0.12}
			b.AddCylinder(p0, p1, radius*0.05, radius*0.05, 8, true, true)
		}
	}
}

// --- Procedural Mesh Builder ---

type msubLatheRing struct {
	z  float64
	rx float64
	ry float64
}

type msubBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *msubBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	un := msubNormalize3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(un[0]), Y: float32(un[1]), Z: float32(un[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *msubBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *msubBuilder) AddQuadFlat(p0, p1, p2, p3 [3]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := msubNormalize3(msubCross3(e1, e2))
	i0 := b.AddVertex(p0, n, 0, 0)
	i1 := b.AddVertex(p1, n, 1, 0)
	i2 := b.AddVertex(p2, n, 1, 1)
	i3 := b.AddVertex(p3, n, 0, 1)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

// addLatheZ revolves an elliptical profile along Z with outward smooth normals.
func (b *msubBuilder) AddLatheZ(rings []msubLatheRing, segs int, offset [3]float64) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	nRings := len(rings)
	cols := segs + 1
	grid := make([]uint32, nRings*cols)

	zMin := rings[0].z
	zSpan := rings[nRings-1].z - zMin
	if math.Abs(zSpan) < msubEps {
		zSpan = 1
	}

	for ri, ring := range rings {
		vCoord := (ring.z - zMin) / zSpan

		// Finite-difference slope for smooth outward normal.
		var dz, drx, dry float64
		switch {
		case ri == 0:
			dz = rings[1].z - rings[0].z
			drx = rings[1].rx - rings[0].rx
			dry = rings[1].ry - rings[0].ry
		case ri == nRings-1:
			dz = rings[ri].z - rings[ri-1].z
			drx = rings[ri].rx - rings[ri-1].rx
			dry = rings[ri].ry - rings[ri-1].ry
		default:
			dz = rings[ri+1].z - rings[ri-1].z
			drx = rings[ri+1].rx - rings[ri-1].rx
			dry = rings[ri+1].ry - rings[ri-1].ry
		}

		isPole := ring.rx <= msubEps && ring.ry <= msubEps
		for si := 0; si <= segs; si++ {
			uCoord := float64(si) / float64(segs)
			theta := uCoord * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			px := offset[0] + ring.rx*ct
			py := offset[1] + ring.ry*st
			pz := offset[2] + ring.z

			var n [3]float64
			if isPole {
				if ri == 0 {
					n = [3]float64{0, 0, -1}
				} else {
					n = [3]float64{0, 0, 1}
				}
			} else {
				// Tangent along theta and tangent along z; cross(T_theta, T_z) points outward.
				tTheta := [3]float64{-ring.rx * st, ring.ry * ct, 0}
				tZ := [3]float64{drx * ct, dry * st, dz}
				n = msubCross3(tTheta, tZ)
				if msubLen3(n) <= msubEps {
					n = [3]float64{ct, st, 0}
				}
			}
			grid[ri*cols+si] = b.AddVertex([3]float64{px, py, pz}, n, uCoord, vCoord)
		}
	}

	for ri := 0; ri < nRings-1; ri++ {
		r0Pole := rings[ri].rx <= msubEps && rings[ri].ry <= msubEps
		r1Pole := rings[ri+1].rx <= msubEps && rings[ri+1].ry <= msubEps
		if r0Pole && r1Pole {
			continue
		}
		for si := 0; si < segs; si++ {
			i00 := grid[ri*cols+si]
			i01 := grid[ri*cols+si+1]
			i10 := grid[(ri+1)*cols+si]
			i11 := grid[(ri+1)*cols+si+1]
			if r0Pole {
				b.AddTri(i00, i11, i10)
			} else if r1Pole {
				b.AddTri(i00, i01, i10)
			} else {
				b.AddTri(i00, i01, i11)
				b.AddTri(i00, i11, i10)
			}
		}
	}
}

// addBox adds an oriented box with flat outward normals.
func (b *msubBuilder) AddBox(center, half [3]float64, yaw, pitch, roll float64) {
	hx, hy, hz := half[0], half[1], half[2]
	if hx <= msubEps || hy <= msubEps || hz <= msubEps {
		return
	}
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		r := msubRotateEuler(corners[i], yaw, pitch, roll)
		corners[i] = [3]float64{r[0] + center[0], r[1] + center[1], r[2] + center[2]}
	}
	// CCW outward faces.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		b.AddQuadFlat(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

// addFin adds a tapered trapezoidal fin (swept from root chord to tip chord along Y or X).
func (b *msubBuilder) AddFin(center [3]float64, widthX, heightY, rootChordZ, tipChordZ, yaw, pitch, roll float64) {
	hx := widthX * 0.5
	hy := heightY * 0.5
	hzRoot := rootChordZ * 0.5
	hzTip := tipChordZ * 0.5
	if hx <= msubEps || hy <= msubEps || hzRoot <= msubEps || hzTip <= msubEps {
		return
	}
	// Taper along the longer transverse axis (if heightY >= widthX, taper bottom->top; else inner->outer).
	var corners [8][3]float64
	if heightY >= widthX {
		// Vertical fin: bottom (-Y) has rootChord, top (+Y) has tipChord shifted slightly aft.
		aft := (rootChordZ - tipChordZ) * 0.25
		corners = [8][3]float64{
			{-hx, -hy, -hzRoot},
			{+hx, -hy, -hzRoot},
			{+hx * 0.65, +hy, -hzTip - aft},
			{-hx * 0.65, +hy, -hzTip - aft},
			{-hx, -hy, +hzRoot},
			{+hx, -hy, +hzRoot},
			{+hx * 0.65, +hy, +hzTip - aft},
			{-hx * 0.65, +hy, +hzTip - aft},
		}
	} else {
		// Horizontal plane: symmetric tapered chord along X.
		aft := (rootChordZ - tipChordZ) * 0.20
		corners = [8][3]float64{
			{-hx, -hy * 0.7, -hzTip - aft},
			{+hx, -hy * 0.7, -hzTip - aft},
			{+hx, +hy * 0.7, -hzTip - aft},
			{-hx, +hy * 0.7, -hzTip - aft},
			{-hx, -hy * 0.7, +hzRoot - aft},
			{+hx, -hy * 0.7, +hzRoot - aft},
			{+hx, +hy * 0.7, +hzRoot - aft},
			{-hx, +hy * 0.7, +hzRoot - aft},
		}
	}
	for i := range corners {
		r := msubRotateEuler(corners[i], yaw, pitch, roll)
		corners[i] = [3]float64{r[0] + center[0], r[1] + center[1], r[2] + center[2]}
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		b.AddQuadFlat(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

// addCylinder adds a cylinder or frustum between a and b with outward normals.
func (b *msubBuilder) AddCylinder(a, c [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	h := msubLen3(axis)
	if h <= msubEps || segs < 3 || (r0 <= msubEps && r1 <= msubEps) {
		return
	}
	w := [3]float64{axis[0] / h, axis[1] / h, axis[2] / h}
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := msubNormalize3(msubCross3(ref, w))
	v := msubCross3(w, u)

	dr := r0 - r1
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := uf * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		n := msubNormalize3([3]float64{
			rad[0]*h + w[0]*dr,
			rad[1]*h + w[1]*dr,
			rad[2]*h + w[2]*dr,
		})
		p0 := [3]float64{a[0] + rad[0]*r0, a[1] + rad[1]*r0, a[2] + rad[2]*r0}
		p1 := [3]float64{c[0] + rad[0]*r1, c[1] + rad[1]*r1, c[2] + rad[2]*r1}
		ring0[i] = b.AddVertex(p0, n, uf, 0)
		ring1[i] = b.AddVertex(p1, n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		// u x v = w; ring increases from u toward v, so (ring0[i], ring0[i+1], ring1[i+1]) is outward CCW.
		b.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		b.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > msubEps {
		n0 := [3]float64{-w[0], -w[1], -w[2]}
		ctr := b.AddVertex(a, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{a[0] + (u[0]*ca+v[0]*sa)*r0, a[1] + (u[1]*ca+v[1]*sa)*r0, a[2] + (u[2]*ca+v[2]*sa)*r0}
			capVerts[i] = b.AddVertex(p, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(ctr, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > msubEps {
		ctr := b.AddVertex(c, w, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{c[0] + (u[0]*ca+v[0]*sa)*r1, c[1] + (u[1]*ca+v[1]*sa)*r1, c[2] + (u[2]*ca+v[2]*sa)*r1}
			capVerts[i] = b.AddVertex(p, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(ctr, capVerts[i], capVerts[i+1])
		}
	}
}

func (b *msubBuilder) AddSphere(center [3]float64, r float64, slices, stacks int) {
	if r <= msubEps || slices < 3 || stacks < 2 {
		return
	}
	rings := make([]msubLatheRing, stacks+1)
	for i := 0; i <= stacks; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		rad := r * math.Cos(phi)
		if i == 0 || i == stacks {
			rad = 0
		}
		rings[i] = msubLatheRing{z: r * math.Sin(phi), rx: rad, ry: rad}
	}
	b.AddLatheZ(rings, slices, center)
}

func (b *msubBuilder) addHemisphereZ(center [3]float64, r float64, slices, stacks int, forward bool) {
	if r <= msubEps || slices < 3 || stacks < 2 {
		return
	}
	rings := make([]msubLatheRing, stacks+1)
	if forward {
		for i := 0; i <= stacks; i++ {
			phi := (math.Pi * 0.5) * float64(i) / float64(stacks)
			rad := r * math.Cos(phi)
			if i == stacks {
				rad = 0
			}
			rings[i] = msubLatheRing{z: r * math.Sin(phi), rx: rad, ry: rad}
		}
	} else {
		for i := 0; i <= stacks; i++ {
			phi := -math.Pi*0.5 + (math.Pi*0.5)*float64(i)/float64(stacks)
			rad := r * math.Cos(phi)
			if i == 0 {
				rad = 0
			}
			rings[i] = msubLatheRing{z: r * math.Sin(phi), rx: rad, ry: rad}
		}
	}
	b.AddLatheZ(rings, slices, center)
}

func (b *msubBuilder) addHemisphereY(center [3]float64, r float64, slices, stacks int, up bool) {
	if r <= msubEps || slices < 3 || stacks < 2 {
		return
	}
	cols := slices + 1
	grid := make([]uint32, (stacks+1)*cols)
	sign := 1.0
	if !up {
		sign = -1.0
	}
	for ri := 0; ri <= stacks; ri++ {
		vf := float64(ri) / float64(stacks)
		phi := vf * math.Pi * 0.5
		cy := math.Sin(phi) * sign
		cr := math.Cos(phi)
		if ri == stacks {
			cr = 0
		}
		for si := 0; si <= slices; si++ {
			uf := float64(si) / float64(slices)
			theta := uf * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := cr * ct
			ny := cy
			nz := cr * st
			p := [3]float64{center[0] + r*nx, center[1] + r*ny, center[2] + r*nz}
			grid[ri*cols+si] = b.AddVertex(p, [3]float64{nx, ny, nz}, uf, vf)
		}
	}
	for ri := 0; ri < stacks; ri++ {
		for si := 0; si < slices; si++ {
			i00 := grid[ri*cols+si]
			i01 := grid[ri*cols+si+1]
			i10 := grid[(ri+1)*cols+si]
			i11 := grid[(ri+1)*cols+si+1]
			if up {
				// theta increases from +X toward +Z (clockwise seen from +Y), so outward CCW is (i00, i10, i11).
				if ri == stacks-1 {
					b.AddTri(i00, i10, i01)
				} else {
					b.AddTri(i00, i10, i11)
					b.AddTri(i00, i11, i01)
				}
			} else {
				if ri == stacks-1 {
					b.AddTri(i00, i01, i10)
				} else {
					b.AddTri(i00, i01, i11)
					b.AddTri(i00, i11, i10)
				}
			}
		}
	}
}

func (b *msubBuilder) addTorusAxis(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, axis int) {
	if majorR <= msubEps || minorR <= msubEps || majorSegs < 3 || minorSegs < 3 {
		return
	}
	cols := minorSegs + 1
	grid := make([]uint32, (majorSegs+1)*cols)
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		u := uf * 2 * math.Pi
		cu, su := math.Cos(u), math.Sin(u)
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			v := vf * 2 * math.Pi
			cv, sv := math.Cos(v), math.Sin(v)

			rr := majorR + minorR*cv
			// Local torus around Z: x = rr*cu, y = rr*su, z = minorR*sv.
			lx, ly, lz := rr*cu, rr*su, minorR*sv
			nx, ny, nz := cv*cu, cv*su, sv

			var px, py, pz, onx, ony, onz float64
			switch axis {
			case 0: // around X
				px, py, pz = lz, lx, ly
				onx, ony, onz = nz, nx, ny
			case 1: // around Y
				px, py, pz = ly, lz, lx
				onx, ony, onz = ny, nz, nx
			default: // around Z
				px, py, pz = lx, ly, lz
				onx, ony, onz = nx, ny, nz
			}
			grid[i*cols+j] = b.AddVertex(
				[3]float64{center[0] + px, center[1] + py, center[2] + pz},
				[3]float64{onx, ony, onz},
				uf, vf,
			)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := grid[i*cols+j]
			i01 := grid[i*cols+j+1]
			i10 := grid[(i+1)*cols+j]
			i11 := grid[(i+1)*cols+j+1]
			// dP/du x dP/dv = (0, rr, 0) x (0, 0, minorR) = (rr*minorR, 0, 0) = outward!
			// So (i00, i10, i11) and (i00, i11, i01) are CCW outward.
			b.AddTri(i00, i10, i11)
			b.AddTri(i00, i11, i01)
		}
	}
}

func (b *msubBuilder) AddTorusX(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	b.addTorusAxis(center, majorR, minorR, majorSegs, minorSegs, 0)
}

func (b *msubBuilder) addTorusY(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	b.addTorusAxis(center, majorR, minorR, majorSegs, minorSegs, 1)
}

func (b *msubBuilder) AddTorusZ(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	b.addTorusAxis(center, majorR, minorR, majorSegs, minorSegs, 2)
}

// addArchRib builds a semicircular rib arch over a dorsal dome at yaw.
func (b *msubBuilder) addArchRib(center [3]float64, radius, tubeR, yaw float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	prev := [3]float64{
		center[0] + radius*cy,
		center[1],
		center[2] - radius*sy,
	}
	for i := 1; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		lx := radius * math.Cos(ang)
		ly := radius * math.Sin(ang)
		cur := [3]float64{
			center[0] + lx*cy,
			center[1] + ly,
			center[2] - lx*sy,
		}
		b.AddCylinder(prev, cur, tubeR, tubeR, 8, i == 1, i == segs)
		prev = cur
	}
}

// --- Math & IO Helpers ---

func msubLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func msubCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msubNormalize3(v [3]float64) [3]float64 {
	l := msubLen3(v)
	if l <= msubEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// msubRotateEuler applies pitch (X), then roll (Z), then yaw (Y).
func msubRotateEuler(p [3]float64, yaw, pitch, roll float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if pitch != 0 {
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		y, z = y*cp-z*sp, y*sp+z*cp
	}
	if roll != 0 {
		cr, sr := math.Cos(roll), math.Sin(roll)
		x, y = x*cr-y*sr, x*sr+y*cr
	}
	if yaw != 0 {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	return [3]float64{x, y, z}
}

func msubCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msubCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msubCleanZero(v[0]), msubCleanZero(v[1]), msubCleanZero(v[2])}
}

func msubIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msubParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msubSRGBToLinear(float64(r) / 255.0),
		msubSRGBToLinear(float64(g) / 255.0),
		msubSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msubSRGBToLinear(c float64) float64 {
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

func msubWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsubmarine-*.tmp")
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
