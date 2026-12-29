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

const (
	mcbnDefaultStyle     = "wardrobe"
	mcbnDefaultOpenAngle = 0.0
	mcbnDefaultSeed      = int64(1)

	mcbnMinDim       = 0.05
	mcbnMaxDim       = 50.0
	mcbnMinOpenAngle = 0.0
	mcbnMaxOpenAngle = 120.0
)

// MeshCabinetOptions configures BuildMeshCabinet and WriteMeshCabinetGLB.
type MeshCabinetOptions struct {
	// Style selects the cabinet archetype:
	// wardrobe, locker, filing, apothecary, or cupboard.
	Style string
	// Width is the optional overall X width in meters (0 uses the style default; otherwise 0.05..50).
	Width float64
	// Depth is the optional overall Z depth in meters (0 uses the style default; otherwise 0.05..50).
	Depth float64
	// Height is the optional overall Y height in meters (0 uses the style default; otherwise 0.05..50).
	Height float64
	// OpenAngle swings hinged doors outward in degrees (0..120), or slides drawers open on filing/apothecary.
	OpenAngle float64
	// BodyColor optionally overrides the primary body hex color (#RRGGBB).
	BodyColor string
	// TrimColor optionally overrides the trim/molding/countertop hex color (#RRGGBB).
	TrimColor string
	// HandleColor optionally overrides the metallic handle/hinge/hardware hex color (#RRGGBB).
	HandleColor string
	// Seed controls deterministic subtle geometry variation.
	Seed int64
}

// DefaultMeshCabinetOptions returns the default procedural cabinet generator options.
func DefaultMeshCabinetOptions() MeshCabinetOptions {
	return MeshCabinetOptions{
		Style:     mcbnDefaultStyle,
		Width:     0,
		Depth:     0,
		Height:    0,
		OpenAngle: mcbnDefaultOpenAngle,
		Seed:      mcbnDefaultSeed,
	}
}

// MeshCabinetReport summarizes a BuildMeshCabinet or WriteMeshCabinetGLB run.
type MeshCabinetReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	OpenAngle float64    `json:"openAngle"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Parts     int        `json:"parts"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcbnMatSpec struct {
	name      string
	colorHex  string
	metallic  float32
	roughness float32
}

type mcbnStyleDefaults struct {
	width    float64
	depth    float64
	height   float64
	body     mcbnMatSpec
	trim     mcbnMatSpec
	handle   mcbnMatSpec
	interior mcbnMatSpec
}

func mcbnDefaultsForStyle(style string) mcbnStyleDefaults {
	switch style {
	case "locker":
		return mcbnStyleDefaults{
			width:    0.76,
			depth:    0.46,
			height:   1.85,
			body:     mcbnMatSpec{name: "cabinet_body", colorHex: "#4e5b52", metallic: 0.45, roughness: 0.52},
			trim:     mcbnMatSpec{name: "cabinet_trim", colorHex: "#39433c", metallic: 0.55, roughness: 0.48},
			handle:   mcbnMatSpec{name: "cabinet_handle", colorHex: "#b8c0c8", metallic: 0.90, roughness: 0.28},
			interior: mcbnMatSpec{name: "cabinet_interior", colorHex: "#202622", metallic: 0.25, roughness: 0.78},
		}
	case "filing":
		return mcbnStyleDefaults{
			width:    0.46,
			depth:    0.62,
			height:   1.32,
			body:     mcbnMatSpec{name: "cabinet_body", colorHex: "#6f777c", metallic: 0.40, roughness: 0.48},
			trim:     mcbnMatSpec{name: "cabinet_trim", colorHex: "#555c61", metallic: 0.45, roughness: 0.46},
			handle:   mcbnMatSpec{name: "cabinet_handle", colorHex: "#d0d6dc", metallic: 0.92, roughness: 0.22},
			interior: mcbnMatSpec{name: "cabinet_interior", colorHex: "#23272a", metallic: 0.20, roughness: 0.80},
		}
	case "apothecary":
		return mcbnStyleDefaults{
			width:    0.92,
			depth:    0.42,
			height:   1.18,
			body:     mcbnMatSpec{name: "cabinet_body", colorHex: "#593822", metallic: 0.0, roughness: 0.76},
			trim:     mcbnMatSpec{name: "cabinet_trim", colorHex: "#3f2515", metallic: 0.0, roughness: 0.70},
			handle:   mcbnMatSpec{name: "cabinet_handle", colorHex: "#c9a043", metallic: 0.88, roughness: 0.34},
			interior: mcbnMatSpec{name: "cabinet_interior", colorHex: "#24160e", metallic: 0.0, roughness: 0.90},
		}
	case "cupboard":
		return mcbnStyleDefaults{
			width:    1.10,
			depth:    0.60,
			height:   0.90,
			body:     mcbnMatSpec{name: "cabinet_body", colorHex: "#7c5737", metallic: 0.0, roughness: 0.72},
			trim:     mcbnMatSpec{name: "cabinet_trim", colorHex: "#a88760", metallic: 0.0, roughness: 0.56},
			handle:   mcbnMatSpec{name: "cabinet_handle", colorHex: "#3b3d42", metallic: 0.84, roughness: 0.40},
			interior: mcbnMatSpec{name: "cabinet_interior", colorHex: "#2a1d13", metallic: 0.0, roughness: 0.88},
		}
	default: // wardrobe
		return mcbnStyleDefaults{
			width:    1.10,
			depth:    0.58,
			height:   2.05,
			body:     mcbnMatSpec{name: "cabinet_body", colorHex: "#5e3a20", metallic: 0.0, roughness: 0.70},
			trim:     mcbnMatSpec{name: "cabinet_trim", colorHex: "#442815", metallic: 0.0, roughness: 0.64},
			handle:   mcbnMatSpec{name: "cabinet_handle", colorHex: "#c89f3c", metallic: 0.90, roughness: 0.30},
			interior: mcbnMatSpec{name: "cabinet_interior", colorHex: "#24160d", metallic: 0.0, roughness: 0.88},
		}
	}
}

type mcbnNormalizedOpts struct {
	style       string
	width       float64
	depth       float64
	height      float64
	openAngle   float64
	seed        int64
	bodyMat     scenemodel.Material
	trimMat     scenemodel.Material
	handleMat   scenemodel.Material
	interiorMat scenemodel.Material
}

func mcbnNormalizeOptions(opts MeshCabinetOptions) (mcbnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcbnDefaultStyle
	}
	switch style {
	case "wardrobe", "locker", "filing", "apothecary", "cupboard":
	default:
		return mcbnNormalizedOpts{}, fmt.Errorf("gen mesh cabinet: unsupported style %q (want wardrobe, locker, filing, apothecary, or cupboard)", opts.Style)
	}

	def := mcbnDefaultsForStyle(style)

	width := opts.Width
	if width == 0 {
		width = def.width
	} else if !mcbnIsFinite(width) || width < mcbnMinDim || width > mcbnMaxDim {
		return mcbnNormalizedOpts{}, fmt.Errorf("gen mesh cabinet: width must be 0 or in [%.2f, %.0f], got %v", mcbnMinDim, mcbnMaxDim, opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = def.depth
	} else if !mcbnIsFinite(depth) || depth < mcbnMinDim || depth > mcbnMaxDim {
		return mcbnNormalizedOpts{}, fmt.Errorf("gen mesh cabinet: depth must be 0 or in [%.2f, %.0f], got %v", mcbnMinDim, mcbnMaxDim, opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = def.height
	} else if !mcbnIsFinite(height) || height < mcbnMinDim || height > mcbnMaxDim {
		return mcbnNormalizedOpts{}, fmt.Errorf("gen mesh cabinet: height must be 0 or in [%.2f, %.0f], got %v", mcbnMinDim, mcbnMaxDim, opts.Height)
	}

	if !mcbnIsFinite(opts.OpenAngle) || opts.OpenAngle < mcbnMinOpenAngle || opts.OpenAngle > mcbnMaxOpenAngle {
		return mcbnNormalizedOpts{}, fmt.Errorf("gen mesh cabinet: open-angle must be in [%.0f, %.0f], got %v", mcbnMinOpenAngle, mcbnMaxOpenAngle, opts.OpenAngle)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = def.body.colorHex
	}
	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = def.trim.colorHex
	}
	handleHex := strings.TrimSpace(opts.HandleColor)
	if handleHex == "" {
		handleHex = def.handle.colorHex
	}

	bodyRGB, err := mcbnParseHexRGBLinear(bodyHex)
	if err != nil {
		return mcbnNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}
	trimRGB, err := mcbnParseHexRGBLinear(trimHex)
	if err != nil {
		return mcbnNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}
	handleRGB, err := mcbnParseHexRGBLinear(handleHex)
	if err != nil {
		return mcbnNormalizedOpts{}, diag.Usagef("-handle-color: %v", err)
	}
	interiorRGB, err := mcbnParseHexRGBLinear(def.interior.colorHex)
	if err != nil {
		return mcbnNormalizedOpts{}, fmt.Errorf("gen mesh cabinet: interior-color: %w", err)
	}

	makeMat := func(spec mcbnMatSpec, rgb [3]float64) scenemodel.Material {
		return scenemodel.Material{
			Name: spec.name,
			BaseColor: math3d.Vec4{
				X: float32(rgb[0]),
				Y: float32(rgb[1]),
				Z: float32(rgb[2]),
				W: 1.0,
			},
			Metallic:  spec.metallic,
			Roughness: spec.roughness,
		}
	}

	return mcbnNormalizedOpts{
		style:       style,
		width:       width,
		depth:       depth,
		height:      height,
		openAngle:   opts.OpenAngle,
		seed:        opts.Seed,
		bodyMat:     makeMat(def.body, bodyRGB),
		trimMat:     makeMat(def.trim, trimRGB),
		handleMat:   makeMat(def.handle, handleRGB),
		interiorMat: makeMat(def.interior, interiorRGB),
	}, nil
}

// BuildMeshCabinet constructs a deterministic multi-material procedural cabinet scene model.
func BuildMeshCabinet(opts MeshCabinetOptions) (*scenemodel.Built, MeshCabinetReport, error) {
	cfg, err := mcbnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCabinetReport{}, err
	}

	rng := mcbnNewRNG(cfg.seed)
	var bodySet, doorSet mcbnSlotSet

	switch cfg.style {
	case "wardrobe":
		mcbnBuildWardrobe(&bodySet, &doorSet, cfg, rng)
	case "locker":
		mcbnBuildLocker(&bodySet, &doorSet, cfg, rng)
	case "filing":
		mcbnBuildFiling(&bodySet, &doorSet, cfg, rng)
	case "apothecary":
		mcbnBuildApothecary(&bodySet, &doorSet, cfg, rng)
	case "cupboard":
		mcbnBuildCupboard(&bodySet, &doorSet, cfg, rng)
	}

	// Ground the assembled cabinet at Y = 0.
	minY := math.Inf(1)
	for _, set := range []*mcbnSlotSet{&bodySet, &doorSet} {
		for _, b := range set.builders() {
			for _, p := range b.pos {
				if float64(p.Y) < minY {
					minY = float64(p.Y)
				}
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shiftY := -minY
		bodySet.TranslateY(shiftY)
		doorSet.TranslateY(shiftY)
	}

	mats := [4]scenemodel.Material{cfg.bodyMat, cfg.trimMat, cfg.handleMat, cfg.interiorMat}
	root := scene3d.NewNode("main")
	bodyNode := scene3d.NewNode("cabinet_body")
	doorNode := scene3d.NewNode("cabinet_doors")
	if err := root.AddChild(bodyNode); err != nil {
		return nil, MeshCabinetReport{}, fmt.Errorf("gen mesh cabinet: scene graph: %w", err)
	}
	if err := root.AddChild(doorNode); err != nil {
		return nil, MeshCabinetReport{}, fmt.Errorf("gen mesh cabinet: scene graph: %w", err)
	}

	var nextMeshID uint32
	usedMatFlags := [4]bool{}
	totalVerts := 0
	totalTris := 0
	totalParts := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	buildParts := func(set *mcbnSlotSet) []scenemodel.Part {
		builders := set.builders()
		var parts []scenemodel.Part
		for mi, b := range builders {
			if len(b.pos) == 0 || len(b.idx) == 0 {
				continue
			}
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
			parts = append(parts, scenemodel.Part{
				Mesh: sceneuvupright.Mesh(render3d.Mesh{
					Positions: b.pos,
					Normals:   b.nrm,
					UVs:       b.uv,
					Indices:   b.idx,
				}),
				MeshID:     nextMeshID,
				MaterialID: uint32(mi),
				Material:   mats[mi],
			})
			nextMeshID++
			usedMatFlags[mi] = true
			totalVerts += len(parts[len(parts)-1].Mesh.Positions)
			totalTris += len(b.idx) / 3
			totalParts++
		}
		return parts
	}

	bodyParts := buildParts(&bodySet)
	doorParts := buildParts(&doorSet)
	if len(bodyParts) == 0 || len(doorParts) == 0 {
		return nil, MeshCabinetReport{}, errors.New("gen mesh cabinet: generated empty body or door geometry")
	}

	var usedMatNames []string
	for mi, used := range usedMatFlags {
		if used {
			usedMatNames = append(usedMatNames, mats[mi].Name)
		}
	}

	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			"cabinet_body":  bodyNode,
			"cabinet_doors": doorNode,
		},
		Drawables: []*scenemodel.Drawable{
			{Node: bodyNode, Object: "cabinet_body", Parts: bodyParts},
			{Node: doorNode, Object: "cabinet_doors", Parts: doorParts},
		},
		Meshes:    int(nextMeshID),
		Materials: len(usedMatNames),
	}

	rep := MeshCabinetReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		OpenAngle: cfg.openAngle,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Parts:     totalParts,
		Materials: usedMatNames,
		BoundsMin: mcbnCleanVec3(bMin),
		BoundsMax: mcbnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCabinetGLB generates a procedural cabinet and writes it atomically to outPath.
func WriteMeshCabinetGLB(outPath string, opts MeshCabinetOptions) (MeshCabinetReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCabinetReport{}, errors.New("gen mesh cabinet: output path is required")
	}
	built, rep, err := BuildMeshCabinet(opts)
	if err != nil {
		return MeshCabinetReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCabinetReport{}, fmt.Errorf("gen mesh cabinet: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCabinetReport{}, fmt.Errorf("gen mesh cabinet: mkdir: %w", err)
	}
	if err := mcbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCabinetReport{}, fmt.Errorf("gen mesh cabinet: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style Generators
// -----------------------------------------------------------------------------

// mcbnBuildWardrobe constructs a tall antique wooden double-door bedroom armoire
// with crown molding, hollow interior cavity, clothes hanging rod, upper shelf,
// and twin hinged paneled doors.
func mcbnBuildWardrobe(body, doors *mcbnSlotSet, cfg mcbnNormalizedOpts, rng *mcbnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	jitter := (rng.Float64() - 0.5) * 0.004

	crownH := math.Min(h*0.055, 0.11) + jitter*0.3
	plinthH := math.Min(h*0.055, 0.10)
	wallT := mcbnClamp(math.Min(w, d)*0.055, 0.018, 0.045)
	doorT := mcbnClamp(d*0.045, 0.018, 0.036)

	carcassW := w * 0.94
	carcassD := d - doorT*0.5
	carcassY0 := plinthH
	carcassY1 := h - crownH
	carcassH := math.Max(carcassY1-carcassY0, 0.04)
	carcassCZ := -doorT * 0.25

	// Grounded plinth base with decorative trim lip and four corner feet blocks.
	footH := plinthH * 0.45
	footW := math.Max(wallT*1.6, carcassW*0.08)
	footD := math.Max(wallT*1.6, carcassD*0.12)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			body.trim.AddBox(
				sx*(carcassW*0.5-footW*0.45),
				footH*0.5,
				carcassCZ+sz*(carcassD*0.5-footD*0.45),
				footW, footH, footD,
			)
		}
	}
	body.body.AddBox(0, footH+(plinthH-footH)*0.5, carcassCZ, carcassW*0.98, plinthH-footH, carcassD*0.96)
	body.trim.AddBox(0, plinthH-0.01, carcassCZ+0.008, carcassW+0.025, 0.022, carcassD+0.022)

	// Hollow carcass: left, right, back, bottom, top panels.
	mcbnAddHollowCarcass(body, 0, carcassY0, carcassCZ, carcassW, carcassH, carcassD, wallT)

	// Side decorative recessed frame molding on outer left and right walls.
	sideMoldT := 0.008
	for _, sx := range []float64{-1, 1} {
		ox := sx * (carcassW*0.5 + sideMoldT*0.5)
		body.trim.AddBox(ox, carcassY0+carcassH*0.5, carcassCZ-carcassD*0.38, sideMoldT, carcassH*0.86, wallT*0.8)
		body.trim.AddBox(ox, carcassY0+carcassH*0.5, carcassCZ+carcassD*0.38, sideMoldT, carcassH*0.86, wallT*0.8)
		body.trim.AddBox(ox, carcassY0+carcassH*0.08, carcassCZ, sideMoldT, wallT*0.8, carcassD*0.82)
		body.trim.AddBox(ox, carcassY0+carcassH*0.92, carcassCZ, sideMoldT, wallT*0.8, carcassD*0.82)
	}

	// Interior upper shelf and metallic clothes hanging rod.
	innerW := math.Max(carcassW-2*wallT, 0.02)
	innerD := math.Max(carcassD-wallT*1.4, 0.02)
	shelfY := carcassY0 + carcassH*0.78
	body.interior.AddBox(0, shelfY, carcassCZ-wallT*0.2, innerW-0.004, wallT*0.75, innerD*0.92)

	rodY := carcassY0 + carcassH*0.72
	rodR := mcbnClamp(math.Min(w, d)*0.018, 0.008, 0.018)
	body.handle.AddCylinderX(0, rodY, carcassCZ+0.01, innerW-0.004, rodR, 10)
	// Rod end brackets.
	for _, sx := range []float64{-1, 1} {
		body.handle.AddBox(sx*(innerW*0.5-0.008), rodY, carcassCZ+0.01, 0.016, rodR*3.2, rodR*3.2)
	}

	// Stepped antique crown molding at top.
	c1H := crownH * 0.35
	c2H := crownH * 0.35
	c3H := crownH - c1H - c2H
	body.trim.AddBox(0, carcassY1+c1H*0.5, carcassCZ+0.008, carcassW+0.025, c1H, carcassD+0.024)
	body.trim.AddBox(0, carcassY1+c1H+c2H*0.5, carcassCZ+0.018, carcassW+0.055, c2H, carcassD+0.048)
	body.trim.AddBox(0, carcassY1+c1H+c2H+c3H*0.5, carcassCZ+0.026, w, c3H, d+0.018)

	// Twin hinged paneled doors mounted on the front face (Z = carcassCZ + carcassD*0.5).
	frontZ := carcassCZ + carcassD*0.5
	gap := 0.006
	doorW := (innerW + wallT*1.2 - gap) * 0.5
	doorH := carcassH - wallT*0.6
	doorY0 := carcassY0 + wallT*0.3
	doorCZ := frontZ + doorT*0.5

	openRad := cfg.openAngle * math.Pi / 180.0
	for _, side := range []float64{-1, 1} {
		var singleDoor mcbnSlotSet
		doorCX := side * (doorW*0.5 + gap*0.5)
		mcbnAddPaneledDoor(&singleDoor, doorCX, doorY0, doorCZ, doorW, doorH, doorT, side, true, rng)

		// Hinge axis is at the outer vertical edge of each door.
		hingeX := side * (doorW + gap*0.5)
		hingeZ := frontZ + doorT*0.5
		if openRad > 0 {
			// Left door (side=-1) swings outward with -openRad; right door (side=+1) with +openRad.
			angle := side * openRad
			// Subtle asymmetric wear jitter when open on non-default seeds.
			if cfg.seed != 1 {
				angle += side * (rng.Float64() - 0.5) * 0.04
			}
			singleDoor.rotateAroundHingeY(hingeX, hingeZ, angle)
		}
		doors.InternalAppendFrom(&singleDoor)
	}
}

// mcbnBuildLocker constructs a steel school/military/horror stealth locker bank
// (1 to 3 bays based on width) with louvered ventilation slots, recessed handles,
// interior shelf, and hinged doors.
func mcbnBuildLocker(body, doors *mcbnSlotSet, cfg mcbnNormalizedOpts, rng *mcbnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	bays := 2
	if w < 0.55 {
		bays = 1
	} else if w >= 0.96 {
		bays = 3
	}

	wallT := mcbnClamp(math.Min(w, d)*0.032, 0.010, 0.024)
	doorT := mcbnClamp(d*0.035, 0.012, 0.024)
	plinthH := math.Min(h*0.04, 0.075)
	carcassD := d - doorT*0.5
	carcassCZ := -doorT * 0.25
	carcassY0 := plinthH
	carcassH := math.Max(h-plinthH, 0.04)

	// Grounded steel base plinth with front toe-kick recess.
	body.trim.AddBox(0, plinthH*0.5, carcassCZ-0.01, w, plinthH, carcassD-0.02)
	// Outer hollow steel shell, its top just under that of the lip.
	mcbnAddHollowCarcass(body, 0, carcassY0, carcassCZ, w, carcassH-0.002, carcassD, wallT)

	// Top perimeter lip.
	body.trim.AddBox(0, h-wallT*0.5, carcassCZ+0.004, w+0.006, wallT, carcassD+0.01)

	innerW := math.Max(w-2*wallT, 0.02)
	bayW := innerW / float64(bays)
	frontZ := carcassCZ + carcassD*0.5
	doorCZ := frontZ + doorT*0.5
	openRad := cfg.openAngle * math.Pi / 180.0

	for i := 0; i < bays; i++ {
		bx0 := -innerW*0.5 + float64(i)*bayW
		bx1 := bx0 + bayW
		bcx := (bx0 + bx1) * 0.5

		// Internal vertical steel divider between bays.
		if i > 0 {
			body.interior.AddBox(bx0, carcassY0+carcassH*0.5, carcassCZ, wallT*0.8, carcassH-2*wallT, carcassD-wallT)
			body.trim.AddBox(bx0, carcassY0+carcassH*0.5, frontZ-wallT*0.3, wallT*1.1, carcassH-wallT, wallT*0.7)
		}

		// Interior upper shelf & lower shoe shelf + coat hook bar.
		shelfW := math.Max(bayW-wallT, 0.02)
		body.interior.AddBox(bcx, carcassY0+carcassH*0.78, carcassCZ-wallT*0.1, shelfW, wallT*0.65, carcassD-wallT*1.5)
		body.interior.AddBox(bcx, carcassY0+carcassH*0.14, carcassCZ-wallT*0.1, shelfW, wallT*0.65, carcassD-wallT*1.5)
		body.handle.AddCylinderX(bcx, carcassY0+carcassH*0.73, carcassCZ, shelfW*0.85, 0.007, 8)

		// Hinged steel door for this bay (hinged on left edge of bay).
		var bayDoor mcbnSlotSet
		doorW := math.Max(bayW-0.010, 0.02)
		doorH := math.Max(carcassH-wallT*1.2, 0.02)
		doorY0 := carcassY0 + wallT*0.6
		doorCY := doorY0 + doorH*0.5

		// Main steel door slab.
		bayDoor.body.AddBox(bcx, doorCY, doorCZ, doorW, doorH, doorT)
		// Perimeter door flange.
		bayDoor.trim.AddBox(bcx, doorY0+doorH-0.008, doorCZ+doorT*0.45, doorW, 0.016, 0.004)
		bayDoor.trim.AddBox(bcx, doorY0+0.008, doorCZ+doorT*0.45, doorW, 0.016, 0.004)

		// Louvered ventilation slots (top group of 5 and bottom group of 4).
		louverW := doorW * 0.62
		louverH := mcbnClamp(doorH*0.009, 0.006, 0.016)
		louverStep := louverH * 2.1
		for _, baseFrac := range []float64{0.84, 0.14} {
			count := 5
			if baseFrac < 0.5 {
				count = 4
			}
			for li := 0; li < count; li++ {
				ly := doorY0 + doorH*baseFrac - float64(li)*louverStep
				// Dark slot shadow behind slat.
				bayDoor.interior.AddBox(bcx, ly, doorCZ+doorT*0.505, louverW, louverH*0.75, 0.004)
				// Angled steel louver hood protruding forward.
				bayDoor.trim.AddBox(bcx, ly+louverH*0.32, doorCZ+doorT*0.5+0.006, louverW*1.02, louverH*0.55, 0.010)
			}
		}

		// Number plate badge near top center.
		plateW := math.Min(doorW*0.28, 0.08)
		plateH := math.Min(doorH*0.032, 0.042)
		bayDoor.handle.AddBox(bcx, doorY0+doorH*0.92, doorCZ+doorT*0.5+0.003, plateW, plateH, 0.005)

		// Recessed handle pocket + chrome lift latch on right side of door.
		hx := bcx + doorW*0.36
		hy := doorY0 + doorH*0.52 + (rng.Float64()-0.5)*0.004
		pocketW := math.Min(doorW*0.18, 0.055)
		pocketH := math.Min(doorH*0.095, 0.14)
		bayDoor.interior.AddBox(hx, hy, doorCZ+doorT*0.5+0.002, pocketW, pocketH, 0.005)
		bayDoor.trim.AddBox(hx, hy+pocketH*0.5, doorCZ+doorT*0.5+0.004, pocketW+0.008, 0.007, 0.008)
		bayDoor.trim.AddBox(hx, hy-pocketH*0.5, doorCZ+doorT*0.5+0.004, pocketW+0.008, 0.007, 0.008)
		// Chrome pull handle & padlock hasp.
		bayDoor.handle.AddBox(hx, hy+pocketH*0.12, doorCZ+doorT*0.5+0.014, pocketW*0.48, pocketH*0.42, 0.016)
		bayDoor.handle.AddBox(hx, hy-pocketH*0.24, doorCZ+doorT*0.5+0.012, pocketW*0.26, pocketH*0.22, 0.014)

		// Three vertical steel hinge knuckles on the left edge of each door.
		hingeX := bx0 + 0.005
		hingeZ := frontZ + doorT*0.5
		for _, hf := range []float64{0.15, 0.50, 0.85} {
			bayDoor.handle.AddBox(hingeX, doorY0+doorH*hf, hingeZ+doorT*0.45, 0.012, 0.045, 0.014)
		}

		if openRad > 0 {
			angle := -openRad
			if i > 0 && cfg.seed != 1 {
				angle -= (rng.Float64() - 0.5) * 0.06
			}
			bayDoor.rotateAroundHingeY(hingeX, hingeZ, angle)
		}
		doors.InternalAppendFrom(&bayDoor)
	}
}

// mcbnBuildFiling constructs a classic 4-drawer vertical steel office filing cabinet
// with recessed chrome label holders, D-pull handles, lock cylinder, and pull-out
// top drawer controlled by open-angle.
func mcbnBuildFiling(body, doors *mcbnSlotSet, cfg mcbnNormalizedOpts, rng *mcbnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	wallT := mcbnClamp(math.Min(w, d)*0.04, 0.012, 0.028)
	faceT := mcbnClamp(d*0.032, 0.014, 0.026)
	plinthH := math.Min(h*0.03, 0.038)

	carcassD := d - faceT*0.5
	carcassCZ := -faceT * 0.25
	carcassY0 := plinthH
	carcassH := math.Max(h-plinthH, 0.04)

	// Grounded rubber-footed base plinth.
	body.trim.AddBox(0, plinthH*0.5, carcassCZ, w*0.98, plinthH, carcassD*0.97)
	// Hollow steel cabinet body.
	mcbnAddHollowCarcass(body, 0, carcassY0, carcassCZ, w, carcassH, carcassD, wallT)

	// Top lock cylinder on upper-right bezel.
	frontZ := carcassCZ + carcassD*0.5
	body.handle.AddBox(w*0.38, h-wallT*0.55, frontZ+0.004, 0.022, 0.022, 0.010)

	innerW := math.Max(w-2*wallT, 0.02)
	innerH := math.Max(carcassH-2*wallT, 0.02)
	const drawerCount = 4
	gap := 0.007
	drawerH := (innerH - gap*float64(drawerCount+1)) / float64(drawerCount)
	drawerW := math.Max(innerW-0.008, 0.02)

	// Horizontal steel drawer rail dividers between drawers.
	for i := 1; i < drawerCount; i++ {
		ry := carcassY0 + wallT + gap + float64(i)*(drawerH+gap) - gap*0.5
		body.trim.AddBox(0, ry, frontZ-wallT*0.4, innerW, gap*0.8, wallT*0.8)
	}

	slideFrac := cfg.openAngle / mcbnMaxOpenAngle
	maxSlide := carcassD * 0.65

	for i := 0; i < drawerCount; i++ {
		dy0 := carcassY0 + wallT + gap + float64(i)*(drawerH+gap)
		dcy := dy0 + drawerH*0.5
		isTop := i == drawerCount-1

		var drw mcbnSlotSet
		// Drawer front face slab + slight beveled surround.
		faceCZ := frontZ + faceT*0.5
		drw.body.AddBox(0, dcy, faceCZ, drawerW, drawerH, faceT)
		drw.trim.AddBox(0, dcy, faceCZ+faceT*0.35, drawerW-0.012, drawerH-0.012, faceT*0.35)

		// Recessed chrome label holder frame in upper-middle of drawer front.
		lblW := math.Min(drawerW*0.34, 0.11)
		lblH := math.Min(drawerH*0.20, 0.055)
		lblY := dy0 + drawerH*0.72 + (rng.Float64()-0.5)*0.002
		lblZ := faceCZ + faceT*0.5 + 0.003
		drw.handle.AddBox(0, lblY, lblZ, lblW, lblH, 0.006)
		drw.interior.AddBox(0, lblY, lblZ+0.002, lblW*0.82, lblH*0.70, 0.004)

		// Chrome D-pull handle below label holder.
		hdlW := math.Min(drawerW*0.36, 0.12)
		hdlH := math.Min(drawerH*0.08, 0.022)
		hdlDepth := mcbnClamp(d*0.045, 0.020, 0.036)
		hdlY := dy0 + drawerH*0.44
		// Two side posts + horizontal grip bar.
		postW := math.Min(hdlW*0.14, 0.016)
		for _, sx := range []float64{-1, 1} {
			drw.handle.AddBox(sx*(hdlW*0.5-postW*0.5), hdlY, faceCZ+faceT*0.5+hdlDepth*0.5, postW, hdlH, hdlDepth)
		}
		drw.handle.AddBox(0, hdlY, faceCZ+faceT*0.5+hdlDepth, hdlW, hdlH*1.1, postW*0.9)

		// Thumb latch tab next to handle.
		drw.handle.AddBox(hdlW*0.5+0.014, hdlY, faceCZ+faceT*0.5+0.008, 0.012, hdlH*1.2, 0.014)

		// Build full hollow drawer box for the top drawer (visible when slid open).
		if isTop {
			boxD := math.Max(carcassD-wallT*1.6, 0.04)
			boxW := math.Max(drawerW-0.018, 0.02)
			boxH := math.Max(drawerH*0.82, 0.02)
			boxT := mcbnClamp(wallT*0.65, 0.008, 0.016)
			boxCZ := frontZ - boxD*0.5
			boxY0 := dy0 + 0.006

			// Drawer floor, back, left & right walls.
			drw.trim.AddBox(0, boxY0+boxT*0.5, boxCZ, boxW, boxT, boxD)
			drw.trim.AddBox(0, boxY0+boxH*0.5, boxCZ-boxD*0.5+boxT*0.5, boxW, boxH, boxT)
			drw.trim.AddBox(-boxW*0.5+boxT*0.5, boxY0+boxH*0.5, boxCZ, boxT, boxH, boxD)
			drw.trim.AddBox(boxW*0.5-boxT*0.5, boxY0+boxH*0.5, boxCZ, boxT, boxH, boxD)
			// Dark interior base + hanging folder guide rails.
			drw.interior.AddBox(0, boxY0+boxT+0.002, boxCZ, boxW-2*boxT, 0.004, boxD-boxT)
			for _, sx := range []float64{-1, 1} {
				drw.handle.AddBox(sx*(boxW*0.5-boxT*1.4), boxY0+boxH*0.88, boxCZ, 0.006, 0.008, boxD-boxT*1.5)
			}

			if slideFrac > 0 {
				drw.translateZ(slideFrac * maxSlide)
			}
		}

		doors.InternalAppendFrom(&drw)
	}
}

// mcbnBuildApothecary constructs a medieval/fantasy wooden herb and alchemy
// multi-drawer chest with a 3x4 grid of small labeled drawers and brass ring pulls.
func mcbnBuildApothecary(body, doors *mcbnSlotSet, cfg mcbnNormalizedOpts, rng *mcbnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topH := math.Min(h*0.045, 0.052)
	legH := math.Min(h*0.085, 0.10)
	wallT := mcbnClamp(math.Min(w, d)*0.055, 0.018, 0.038)
	faceT := mcbnClamp(d*0.05, 0.016, 0.028)

	carcassW := w * 0.94
	carcassD := d - faceT*0.5
	carcassCZ := -faceT * 0.25
	carcassY0 := legH
	carcassY1 := h - topH
	carcassH := math.Max(carcassY1-carcassY0, 0.04)

	// Four sturdy corner legs and lower apron skirt (grounded at Y = 0).
	legW := math.Max(wallT*1.5, carcassW*0.06)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			body.trim.AddBox(
				sx*(carcassW*0.5-legW*0.5),
				legH*0.5,
				carcassCZ+sz*(carcassD*0.5-legW*0.5),
				legW, legH, legW,
			)
		}
	}
	body.trim.AddBox(0, legH*0.72, carcassCZ+carcassD*0.5-wallT*0.5, carcassW-legW, legH*0.52, wallT)
	body.trim.AddBox(0, legH*0.72, carcassCZ-carcassD*0.5+wallT*0.5, carcassW-legW, legH*0.52, wallT)

	// Hollow timber carcass.
	mcbnAddHollowCarcass(body, 0, carcassY0, carcassCZ, carcassW, carcassH, carcassD, wallT)

	// Overhanging molded timber top slab.
	body.trim.AddBox(0, carcassY1+topH*0.30, carcassCZ+0.008, carcassW+0.03, topH*0.40, carcassD+0.026)
	body.trim.AddBox(0, carcassY1+topH*0.75, carcassCZ+0.014, w, topH*0.50, d+0.014)

	// 3 columns x 4 rows grid of cubbies and small herb drawers.
	const cols, rows = 3, 4
	innerW := math.Max(carcassW-2*wallT, 0.04)
	innerH := math.Max(carcassH-2*wallT, 0.04)
	divT := mcbnClamp(wallT*0.55, 0.010, 0.020)
	cellW := (innerW - divT*float64(cols-1)) / float64(cols)
	cellH := (innerH - divT*float64(rows-1)) / float64(rows)
	frontZ := carcassCZ + carcassD*0.5

	// Vertical mullions.
	for c := 1; c < cols; c++ {
		mx := -innerW*0.5 + float64(c)*cellW + float64(c-1)*divT + divT*0.5
		body.trim.AddBox(mx, carcassY0+carcassH*0.5, carcassCZ, divT, innerH, carcassD-wallT*0.5)
	}
	// Horizontal shelves.
	for r := 1; r < rows; r++ {
		my := carcassY0 + wallT + float64(r)*cellH + float64(r-1)*divT + divT*0.5
		body.trim.AddBox(0, my, carcassCZ, innerW, divT, carcassD-wallT*0.5)
	}

	slideFrac := cfg.openAngle / mcbnMaxOpenAngle
	maxSlide := carcassD * 0.55

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + float64(c)*(cellW+divT) + cellW*0.5
			cy := carcassY0 + wallT + float64(r)*(cellH+divT) + cellH*0.5
			dw := math.Max(cellW-0.006, 0.016)
			dh := math.Max(cellH-0.006, 0.016)

			var drw mcbnSlotSet
			faceCZ := frontZ + faceT*0.5
			// Subtle per-drawer depth variation from seed.
			zJitter := (rng.Float64() - 0.5) * 0.003

			drw.body.AddBox(cx, cy, faceCZ+zJitter, dw, dh, faceT)
			drw.trim.AddBox(cx, cy, faceCZ+faceT*0.42+zJitter, dw*0.86, dh*0.82, faceT*0.26)

			// Brass apothecary label frame above the pull.
			lblW := math.Min(dw*0.46, 0.095)
			lblH := math.Min(dh*0.22, 0.036)
			lblZ := faceCZ + faceT*0.55 + zJitter + 0.002
			drw.handle.AddBox(cx, cy+dh*0.22, lblZ, lblW, lblH, 0.005)
			drw.interior.AddBox(cx, cy+dh*0.22, lblZ+0.002, lblW*0.80, lblH*0.64, 0.003)

			// Brass rosette backplate + octagonal ring pull.
			ringR := mcbnClamp(math.Min(dw, dh)*0.11, 0.010, 0.022)
			ringZ := faceCZ + faceT*0.55 + zJitter + 0.008
			drw.handle.AddBox(cx, cy-dh*0.10, ringZ-0.004, ringR*1.6, ringR*1.6, 0.006)
			drw.handle.AddRingZ(cx, cy-dh*0.18, ringZ+0.004, ringR, ringR*0.24, 8)

			// Pull out two showcase drawers (top-middle and mid-left) when open-angle > 0.
			pullMult := 0.0
			if r == rows-1 && c == 1 {
				pullMult = 1.0
			} else if r == rows-2 && c == 0 {
				pullMult = 0.65
			}
			if pullMult > 0 {
				boxD := math.Max(carcassD-wallT*1.6, 0.03)
				boxW := math.Max(dw-0.010, 0.014)
				boxH := math.Max(dh*0.78, 0.014)
				boxT := mcbnClamp(divT*0.6, 0.006, 0.012)
				boxCZ := frontZ - boxD*0.5
				boxY0 := cy - dh*0.44

				drw.body.AddBox(cx, boxY0+boxT*0.5, boxCZ, boxW, boxT, boxD)
				drw.body.AddBox(cx, boxY0+boxH*0.5, boxCZ-boxD*0.5+boxT*0.5, boxW, boxH, boxT)
				drw.body.AddBox(cx-boxW*0.5+boxT*0.5, boxY0+boxH*0.5, boxCZ, boxT, boxH, boxD)
				drw.body.AddBox(cx+boxW*0.5-boxT*0.5, boxY0+boxH*0.5, boxCZ, boxT, boxH, boxD)
				drw.interior.AddBox(cx, boxY0+boxT+0.002, boxCZ, boxW-2*boxT, 0.003, boxD-boxT)

				if slideFrac > 0 {
					drw.translateZ(slideFrac * maxSlide * pullMult)
				}
			}

			doors.InternalAppendFrom(&drw)
		}
	}
}

// mcbnBuildCupboard constructs a cozy kitchen/tavern lower base cabinet with an
// overhanging countertop, two upper drawers, and twin lower hinged paneled doors.
func mcbnBuildCupboard(body, doors *mcbnSlotSet, cfg mcbnNormalizedOpts, rng *mcbnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topH := mcbnClamp(h*0.055, 0.028, 0.055)
	toeH := mcbnClamp(h*0.10, 0.05, 0.11)
	wallT := mcbnClamp(math.Min(w, d)*0.045, 0.016, 0.034)
	doorT := mcbnClamp(d*0.038, 0.016, 0.028)

	carcassW := w * 0.94
	carcassD := d * 0.90
	carcassCZ := -d * 0.04
	carcassY0 := toeH
	carcassY1 := h - topH
	carcassH := math.Max(carcassY1-carcassY0, 0.04)

	// Recessed toe-kick plinth base (grounded at Y = 0).
	body.trim.AddBox(0, toeH*0.5, carcassCZ-0.025, carcassW*0.96, toeH, carcassD-0.05)

	// Hollow lower carcass.
	mcbnAddHollowCarcass(body, 0, carcassY0, carcassCZ, carcassW, carcassH, carcassD, wallT)

	// Overhanging butcher-block countertop slab (trim material).
	body.trim.AddBox(0, carcassY1+topH*0.5, 0, w, topH, d)

	// Split carcass vertically into upper drawer band (~24%) and lower twin-door cupboard (~76%).
	innerW := math.Max(carcassW-2*wallT, 0.04)
	innerH := math.Max(carcassH-2*wallT, 0.04)
	drawerBandH := innerH * 0.24
	doorBandH := innerH - drawerBandH - wallT
	railY := carcassY0 + wallT + doorBandH + wallT*0.5
	frontZ := carcassCZ + carcassD*0.5

	// Horizontal divider between upper drawers and lower doors, plus interior middle shelf.
	body.body.AddBox(0, railY, carcassCZ, innerW, wallT, carcassD-wallT*0.6)
	body.interior.AddBox(0, carcassY0+wallT+doorBandH*0.50, carcassCZ-wallT*0.15, innerW-0.004, wallT*0.7, carcassD-wallT*1.6)

	// Two upper drawers beneath the countertop.
	gap := 0.008
	uDrwW := (innerW + wallT - gap) * 0.5
	uDrwH := math.Max(drawerBandH-0.008, 0.02)
	uDrwY := railY + wallT*0.5 + drawerBandH*0.5
	uDrwZ := frontZ + doorT*0.5
	for _, side := range []float64{-1, 1} {
		ux := side * (uDrwW*0.5 + gap*0.5)
		doors.body.AddBox(ux, uDrwY, uDrwZ, uDrwW, uDrwH, doorT)
		doors.trim.AddBox(ux, uDrwY, uDrwZ+doorT*0.42, uDrwW*0.86, uDrwH*0.72, doorT*0.24)
		// Cup pull handle on each upper drawer.
		cupW := math.Min(uDrwW*0.24, 0.09)
		cupH := math.Min(uDrwH*0.24, 0.032)
		doors.handle.AddBox(ux, uDrwY, uDrwZ+doorT*0.5+0.012, cupW, cupH, 0.020)
	}

	// Twin lower hinged paneled doors.
	doorW := (innerW + wallT - gap) * 0.5
	doorH := math.Max(doorBandH-0.008, 0.02)
	doorY0 := carcassY0 + wallT + 0.004
	doorCZ := frontZ + doorT*0.5
	openRad := cfg.openAngle * math.Pi / 180.0

	for _, side := range []float64{-1, 1} {
		var singleDoor mcbnSlotSet
		doorCX := side * (doorW*0.5 + gap*0.5)
		mcbnAddPaneledDoor(&singleDoor, doorCX, doorY0, doorCZ, doorW, doorH, doorT, side, false, rng)

		hingeX := side * (doorW + gap*0.5)
		hingeZ := frontZ + doorT*0.5
		if openRad > 0 {
			angle := side * openRad
			if cfg.seed != 1 {
				angle += side * (rng.Float64() - 0.5) * 0.035
			}
			singleDoor.rotateAroundHingeY(hingeX, hingeZ, angle)
		}
		doors.InternalAppendFrom(&singleDoor)
	}
}

// -----------------------------------------------------------------------------
// Reusable Architectural Sub-Builders
// -----------------------------------------------------------------------------

// mcbnAddHollowCarcass builds an open-front hollow box carcass (left, right,
// back, floor, ceiling) with dark interior lining panels on the cavity faces.
func mcbnAddHollowCarcass(dst *mcbnSlotSet, cx, y0, cz, w, h, d, wallT float64) {
	cy := y0 + h*0.5
	innerW := math.Max(w-2*wallT, 0.01)
	innerH := math.Max(h-2*wallT, 0.01)
	innerD := math.Max(d-wallT, 0.01)

	// Outer structural panels.
	dst.body.AddBox(cx-w*0.5+wallT*0.5, cy, cz, wallT, h, d)           // Left wall
	dst.body.AddBox(cx+w*0.5-wallT*0.5, cy, cz, wallT, h, d)           // Right wall
	dst.body.AddBox(cx, y0+wallT*0.5, cz, innerW, wallT, d)            // Floor
	dst.body.AddBox(cx, y0+h-wallT*0.5, cz, innerW, wallT, d)          // Ceiling
	dst.body.AddBox(cx, cy, cz-d*0.5+wallT*0.5, innerW, innerH, wallT) // Back panel

	// Thin dark matte interior lining inside the cavity so open doors reveal depth.
	linT := 0.003
	linZ := cz + wallT*0.5
	dst.interior.AddBox(cx, cy, cz-d*0.5+wallT+linT*0.5, innerW-0.002, innerH-0.002, linT)
	dst.interior.AddBox(cx-innerW*0.5+linT*0.5, cy, linZ, linT, innerH-0.002, innerD-0.004)
	dst.interior.AddBox(cx+innerW*0.5-linT*0.5, cy, linZ, linT, innerH-0.002, innerD-0.004)
	dst.interior.AddBox(cx, y0+wallT+linT*0.5, linZ, innerW-0.002, linT, innerD-0.004)
	dst.interior.AddBox(cx, y0+h-wallT-linT*0.5, linZ, innerW-0.002, linT, innerD-0.004)
}

// mcbnAddPaneledDoor builds a framed cabinet door with stiles, rails, recessed
// center panel(s), outer hinges, and a metallic knob/handle.
// side = -1 for left-hinged door, +1 for right-hinged door.
func mcbnAddPaneledDoor(dst *mcbnSlotSet, cx, y0, cz, w, h, t, side float64, tall bool, rng *mcbnRNG) {
	cy := y0 + h*0.5
	stileW := mcbnClamp(w*0.15, 0.024, 0.065)
	railH := mcbnClamp(h*0.075, 0.028, 0.075)
	panelT := t * 0.55

	// Backing panel slab (body) + perimeter stiles & rails (trim).
	dst.body.AddBox(cx, cy, cz-t*0.12, w-stileW*0.4, h-railH*0.4, panelT)
	// Left & right stiles.
	dst.trim.AddBox(cx-w*0.5+stileW*0.5, cy, cz, stileW, h, t)
	dst.trim.AddBox(cx+w*0.5-stileW*0.5, cy, cz, stileW, h, t)
	// Top & bottom rails.
	dst.trim.AddBox(cx, y0+h-railH*0.5, cz, w-2*stileW, railH, t)
	dst.trim.AddBox(cx, y0+railH*0.5, cz, w-2*stileW, railH, t)

	if tall {
		// Middle cross rail dividing upper and lower panels.
		midY := y0 + h*0.38
		dst.trim.AddBox(cx, midY, cz, w-2*stileW, railH*0.85, t)
		// Raised inner molding bevels inside upper and lower panels.
		inW := math.Max(w-2*stileW-0.025, 0.02)
		upH := math.Max((y0+h-railH)-(midY+railH*0.45)-0.025, 0.02)
		loH := math.Max((midY-railH*0.45)-(y0+railH)-0.025, 0.02)
		dst.body.AddBox(cx, (y0+h-railH+midY+railH*0.45)*0.5, cz+t*0.22, inW, upH, t*0.22)
		dst.body.AddBox(cx, (midY-railH*0.45+y0+railH)*0.5, cz+t*0.22, inW, loH, t*0.22)
	} else {
		inW := math.Max(w-2*stileW-0.02, 0.02)
		inH := math.Max(h-2*railH-0.02, 0.02)
		dst.body.AddBox(cx, cy, cz+t*0.22, inW, inH, t*0.22)
	}

	// Metallic knob/handle near the inner meeting edge.
	knobX := cx - side*(w*0.5-stileW*0.65)
	knobY := y0 + h*0.52 + (rng.Float64()-0.5)*0.004
	if !tall {
		knobY = y0 + h*0.76
	}
	knobZ := cz + t*0.5
	// Escutcheon backplate + stem + knob.
	dst.handle.AddBox(knobX, knobY, knobZ+0.003, 0.018, 0.055, 0.006)
	dst.handle.AddBox(knobX, knobY, knobZ+0.014, 0.012, 0.012, 0.022)
	dst.handle.AddBox(knobX, knobY, knobZ+0.028, 0.024, 0.024, 0.018)

	// Metallic hinge barrels along the outer edge.
	hingeX := cx + side*(w*0.5-0.004)
	hingeFracs := []float64{0.18, 0.82}
	if tall {
		hingeFracs = []float64{0.14, 0.50, 0.86}
	}
	for _, hf := range hingeFracs {
		dst.handle.AddBox(hingeX, y0+h*hf, cz+t*0.45, 0.012, 0.048, 0.014)
	}
}

// -----------------------------------------------------------------------------
// Mesh Builder & Slot Set
// -----------------------------------------------------------------------------

type mcbnSlotSet struct {
	body     mcbnBuilder
	trim     mcbnBuilder
	handle   mcbnBuilder
	interior mcbnBuilder
}

func (s *mcbnSlotSet) builders() [4]*mcbnBuilder {
	return [4]*mcbnBuilder{&s.body, &s.trim, &s.handle, &s.interior}
}

func (s *mcbnSlotSet) InternalAppendFrom(other *mcbnSlotSet) {
	s.body.InternalAppendFrom(&other.body)
	s.trim.InternalAppendFrom(&other.trim)
	s.handle.InternalAppendFrom(&other.handle)
	s.interior.InternalAppendFrom(&other.interior)
}

func (s *mcbnSlotSet) TranslateY(dy float64) {
	for _, b := range s.builders() {
		b.TranslateY(dy)
	}
}

func (s *mcbnSlotSet) translateZ(dz float64) {
	for _, b := range s.builders() {
		b.translateZ(dz)
	}
}

func (s *mcbnSlotSet) rotateAroundHingeY(hingeX, hingeZ, rad float64) {
	for _, b := range s.builders() {
		b.rotateAroundHingeY(hingeX, hingeZ, rad)
	}
}

type mcbnBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mcbnBuilder) InternalAppendFrom(other *mcbnBuilder) {
	if len(other.pos) == 0 {
		return
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, other.pos...)
	b.nrm = append(b.nrm, other.nrm...)
	b.uv = append(b.uv, other.uv...)
	for _, id := range other.idx {
		b.idx = append(b.idx, base+id)
	}
}

func (b *mcbnBuilder) TranslateY(dy float64) {
	f := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += f
	}
}

func (b *mcbnBuilder) translateZ(dz float64) {
	f := float32(dz)
	for i := range b.pos {
		b.pos[i].Z += f
	}
}

// rotateAroundHingeY rotates vertices and normals around the vertical line
// (x = hingeX, z = hingeZ) by rad radians (right-handed around +Y).
func (b *mcbnBuilder) rotateAroundHingeY(hingeX, hingeZ, rad float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	for i := range b.pos {
		dx := float64(b.pos[i].X) - hingeX
		dz := float64(b.pos[i].Z) - hingeZ
		b.pos[i].X = float32(hingeX + dx*c + dz*s)
		b.pos[i].Z = float32(hingeZ - dx*s + dz*c)

		nx, ny, nz := float64(b.nrm[i].X), float64(b.nrm[i].Y), float64(b.nrm[i].Z)
		rnx := nx*c + nz*s
		rnz := -nx*s + nz*c
		ux, uy, uz := mcbnNormalize3(rnx, ny, rnz)
		b.nrm[i] = math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)}
	}
}

func (b *mcbnBuilder) AddTri(v0, v1, v2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1x, e1y, e1z := v1[0]-v0[0], v1[1]-v0[1], v1[2]-v0[2]
	e2x, e2y, e2z := v2[0]-v0[0], v2[1]-v0[1], v2[2]-v0[2]
	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x
	nx, ny, nz = mcbnNormalize3(nx, ny, nz)

	base := uint32(len(b.pos))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(v0[0]), Y: float32(v0[1]), Z: float32(v0[2])},
		math3d.Vec3{X: float32(v1[0]), Y: float32(v1[1]), Z: float32(v1[2])},
		math3d.Vec3{X: float32(v2[0]), Y: float32(v2[1]), Z: float32(v2[2])},
	)
	b.nrm = append(b.nrm, n, n, n)
	b.uv = append(b.uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mcbnBuilder) AddQuad(v0, v1, v2, v3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1x, e1y, e1z := v1[0]-v0[0], v1[1]-v0[1], v1[2]-v0[2]
	e2x, e2y, e2z := v2[0]-v0[0], v2[1]-v0[1], v2[2]-v0[2]
	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x
	nx, ny, nz = mcbnNormalize3(nx, ny, nz)

	base := uint32(len(b.pos))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(v0[0]), Y: float32(v0[1]), Z: float32(v0[2])},
		math3d.Vec3{X: float32(v1[0]), Y: float32(v1[1]), Z: float32(v1[2])},
		math3d.Vec3{X: float32(v2[0]), Y: float32(v2[1]), Z: float32(v2[2])},
		math3d.Vec3{X: float32(v3[0]), Y: float32(v3[1]), Z: float32(v3[2])},
	)
	b.nrm = append(b.nrm, n, n, n, n)
	b.uv = append(b.uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mcbnBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}

	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uv00, uv10, uv11, uv01)
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uv00, uv10, uv11, uv01)
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uv00, uv10, uv11, uv01)
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uv00, uv10, uv11, uv01)
}

func (b *mcbnBuilder) AddCylinderX(cx, cy, cz, length, radius float64, segs int) {
	if length <= 1e-6 || radius <= 1e-6 || segs < 3 {
		return
	}
	x0, x1 := cx-length*0.5, cx+length*0.5
	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		y0, z0 := cy+radius*math.Sin(a0), cz+radius*math.Cos(a0)
		y1, z1 := cy+radius*math.Sin(a1), cz+radius*math.Cos(a1)
		b.AddQuad(
			[3]float64{x0, y0, z0},
			[3]float64{x1, y0, z0},
			[3]float64{x1, y1, z1},
			[3]float64{x0, y1, z1},
			uv00, uv10, uv11, uv01,
		)
		b.AddTri([3]float64{x1, cy, cz}, [3]float64{x1, y1, z1}, [3]float64{x1, y0, z0}, uv00, uv10, uv11)
		b.AddTri([3]float64{x0, cy, cz}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z1}, uv00, uv10, uv11)
	}
}

// addRingZ builds an octagonal/polygonal ring pull in the X-Y plane facing +Z.
func (b *mcbnBuilder) AddRingZ(cx, cy, cz, radius, tubeR float64, segs int) {
	if radius <= 1e-6 || tubeR <= 1e-6 || segs < 4 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		x0, y0 := cx+radius*math.Cos(a0), cy+radius*math.Sin(a0)
		x1, y1 := cx+radius*math.Cos(a1), cy+radius*math.Sin(a1)
		mx, my := (x0+x1)*0.5, (y0+y1)*0.5
		segLen := math.Hypot(x1-x0, y1-y0)
		b.AddBox(mx, my, cz, math.Max(tubeR*1.8, segLen*0.72), math.Max(tubeR*1.8, segLen*0.72), tubeR*2.0)
	}
}

// -----------------------------------------------------------------------------
// Utilities
// -----------------------------------------------------------------------------

type mcbnRNG struct {
	state uint64
}

func mcbnNewRNG(seed int64) *mcbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcbnRNG{state: s}
}

func (r *mcbnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcbnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcbnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcbnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcbnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcbnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcbnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcbnCleanZero(v[0]), mcbnCleanZero(v[1]), mcbnCleanZero(v[2])}
}

func mcbnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcbnSRGBToLinear(float64(r) / 255.0),
		mcbnSRGBToLinear(float64(g) / 255.0),
		mcbnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcbnSRGBToLinear(c float64) float64 {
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

func mcbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcabinet-*.tmp")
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
