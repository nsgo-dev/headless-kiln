package authormeshchest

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
	mchsDefaultStyle     = "treasure"
	mchsDefaultWidth     = 0.9
	mchsDefaultDepth     = 0.55
	mchsDefaultHeight    = 0.6
	mchsDefaultOpenAngle = 0.0
	mchsDefaultSeed      = int64(1)

	mchsMinDim       = 0.05
	mchsMaxDim       = 50.0
	mchsMinOpenAngle = 0.0
	mchsMaxOpenAngle = 120.0
)

// MeshChestOptions configures BuildMeshChest and WriteMeshChestGLB.
type MeshChestOptions struct {
	// Style selects the chest silhouette and trim detailing:
	// treasure, pirate, coffer, footlocker, or scifi.
	Style string
	// Width is the overall X width in meters (> 0, default 0.9).
	Width float64
	// Depth is the overall Z depth in meters (> 0, default 0.55).
	Depth float64
	// Height is the overall closed Y height in meters (> 0, default 0.6).
	Height float64
	// OpenAngle rotates the hinged lid around the rear top hinge axis in degrees (0..120, default 0).
	OpenAngle float64
	// Hollow builds hollow interior walls and floor inside the base (and recessed lid underside).
	Hollow bool
	// BodyColor optionally overrides the primary body hex color (#RRGGBB).
	BodyColor string
	// TrimColor optionally overrides the metal strap/trim hex color (#RRGGBB).
	TrimColor string
	// LockColor optionally overrides the lock/clasp or emissive status accent hex color (#RRGGBB).
	LockColor string
	// Seed controls deterministic subtle geometry variation.
	Seed int64
}

// DefaultMeshChestOptions returns the default procedural chest generator options.
func DefaultMeshChestOptions() MeshChestOptions {
	return MeshChestOptions{
		Style:     mchsDefaultStyle,
		Width:     mchsDefaultWidth,
		Depth:     mchsDefaultDepth,
		Height:    mchsDefaultHeight,
		OpenAngle: mchsDefaultOpenAngle,
		Hollow:    true,
		Seed:      mchsDefaultSeed,
	}
}

// MeshChestReport summarizes a BuildMeshChest or WriteMeshChestGLB run.
type MeshChestReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	OpenAngle float64    `json:"openAngle"`
	Hollow    bool       `json:"hollow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Parts     int        `json:"parts"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchsMatSpec struct {
	name      string
	colorHex  string
	metallic  float32
	roughness float32
	emissive  float32
}

type mchsStylePalette struct {
	body mchsMatSpec
	trim mchsMatSpec
	lock mchsMatSpec
}

func mchsPaletteForStyle(style string) mchsStylePalette {
	switch style {
	case "pirate":
		return mchsStylePalette{
			body: mchsMatSpec{name: "chest_body", colorHex: "#4a2e1b", metallic: 0.0, roughness: 0.84},
			trim: mchsMatSpec{name: "chest_trim", colorHex: "#a88438", metallic: 0.88, roughness: 0.36},
			lock: mchsMatSpec{name: "chest_lock", colorHex: "#c49a3a", metallic: 0.88, roughness: 0.34},
		}
	case "coffer":
		return mchsStylePalette{
			body: mchsMatSpec{name: "chest_body", colorHex: "#3b2024", metallic: 0.05, roughness: 0.55},
			trim: mchsMatSpec{name: "chest_trim", colorHex: "#d4af37", metallic: 0.94, roughness: 0.26},
			lock: mchsMatSpec{name: "chest_lock", colorHex: "#c82838", metallic: 0.35, roughness: 0.22},
		}
	case "footlocker":
		return mchsStylePalette{
			body: mchsMatSpec{name: "chest_body", colorHex: "#4a5340", metallic: 0.25, roughness: 0.62},
			trim: mchsMatSpec{name: "chest_trim", colorHex: "#2a2e33", metallic: 0.80, roughness: 0.45},
			lock: mchsMatSpec{name: "chest_lock", colorHex: "#8d949c", metallic: 0.85, roughness: 0.35},
		}
	case "scifi":
		return mchsStylePalette{
			body: mchsMatSpec{name: "chest_body", colorHex: "#3d4652", metallic: 0.65, roughness: 0.38},
			trim: mchsMatSpec{name: "chest_trim", colorHex: "#7b8794", metallic: 0.88, roughness: 0.28},
			lock: mchsMatSpec{name: "chest_lock", colorHex: "#22d3ee", metallic: 0.15, roughness: 0.20, emissive: 1.8},
		}
	default: // treasure
		return mchsStylePalette{
			body: mchsMatSpec{name: "chest_body", colorHex: "#6b4423", metallic: 0.0, roughness: 0.78},
			trim: mchsMatSpec{name: "chest_trim", colorHex: "#383b40", metallic: 0.85, roughness: 0.42},
			lock: mchsMatSpec{name: "chest_lock", colorHex: "#c9a23b", metallic: 0.90, roughness: 0.30},
		}
	}
}

type mchsNormalizedOpts struct {
	style     string
	width     float64
	depth     float64
	height    float64
	openAngle float64
	hollow    bool
	seed      int64
	bodyMat   scenemodel.Material
	trimMat   scenemodel.Material
	lockMat   scenemodel.Material
}

func mchsNormalizeOptions(opts MeshChestOptions) (mchsNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mchsDefaultStyle
	}
	switch style {
	case "treasure", "pirate", "coffer", "footlocker", "scifi":
	default:
		return mchsNormalizedOpts{}, fmt.Errorf("gen mesh chest: unsupported style %q (want treasure, pirate, coffer, footlocker, or scifi)", opts.Style)
	}

	if !mchsIsFinite(opts.Width) || opts.Width < mchsMinDim || opts.Width > mchsMaxDim {
		return mchsNormalizedOpts{}, fmt.Errorf("gen mesh chest: width must be in [%.2f, %.0f], got %v", mchsMinDim, mchsMaxDim, opts.Width)
	}
	if !mchsIsFinite(opts.Depth) || opts.Depth < mchsMinDim || opts.Depth > mchsMaxDim {
		return mchsNormalizedOpts{}, fmt.Errorf("gen mesh chest: depth must be in [%.2f, %.0f], got %v", mchsMinDim, mchsMaxDim, opts.Depth)
	}
	if !mchsIsFinite(opts.Height) || opts.Height < mchsMinDim || opts.Height > mchsMaxDim {
		return mchsNormalizedOpts{}, fmt.Errorf("gen mesh chest: height must be in [%.2f, %.0f], got %v", mchsMinDim, mchsMaxDim, opts.Height)
	}
	if !mchsIsFinite(opts.OpenAngle) || opts.OpenAngle < mchsMinOpenAngle || opts.OpenAngle > mchsMaxOpenAngle {
		return mchsNormalizedOpts{}, fmt.Errorf("gen mesh chest: open-angle must be in [%.0f, %.0f], got %v", mchsMinOpenAngle, mchsMaxOpenAngle, opts.OpenAngle)
	}

	pal := mchsPaletteForStyle(style)
	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = pal.body.colorHex
	}
	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = pal.trim.colorHex
	}
	lockHex := strings.TrimSpace(opts.LockColor)
	if lockHex == "" {
		lockHex = pal.lock.colorHex
	}

	bodyRGB, err := mchsParseHexRGBLinear(bodyHex)
	if err != nil {
		return mchsNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}
	trimRGB, err := mchsParseHexRGBLinear(trimHex)
	if err != nil {
		return mchsNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}
	lockRGB, err := mchsParseHexRGBLinear(lockHex)
	if err != nil {
		return mchsNormalizedOpts{}, diag.Usagef("-lock-color: %v", err)
	}

	makeMat := func(spec mchsMatSpec, rgb [3]float64) scenemodel.Material {
		var em math3d.Vec3
		if spec.emissive > 0 {
			em = math3d.Vec3{
				X: float32(rgb[0]) * spec.emissive,
				Y: float32(rgb[1]) * spec.emissive,
				Z: float32(rgb[2]) * spec.emissive,
			}
		}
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
			Emissive:  em,
		}
	}

	return mchsNormalizedOpts{
		style:     style,
		width:     opts.Width,
		depth:     opts.Depth,
		height:    opts.Height,
		openAngle: opts.OpenAngle,
		hollow:    opts.Hollow,
		seed:      opts.Seed,
		bodyMat:   makeMat(pal.body, bodyRGB),
		trimMat:   makeMat(pal.trim, trimRGB),
		lockMat:   makeMat(pal.lock, lockRGB),
	}, nil
}

// BuildMeshChest constructs a deterministic multi-material hinged chest scene model.
func BuildMeshChest(opts MeshChestOptions) (*scenemodel.Built, MeshChestReport, error) {
	cfg, err := mchsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshChestReport{}, err
	}

	rng := mchsNewRNG(cfg.seed)
	var baseSet, lidSet mchsSlotSet
	var hingeY, hingeZ float64

	switch cfg.style {
	case "treasure":
		hingeY, hingeZ = mchsBuildTreasure(&baseSet, &lidSet, cfg, rng)
	case "pirate":
		hingeY, hingeZ = mchsBuildPirate(&baseSet, &lidSet, cfg, rng)
	case "coffer":
		hingeY, hingeZ = mchsBuildCoffer(&baseSet, &lidSet, cfg, rng)
	case "footlocker":
		hingeY, hingeZ = mchsBuildFootlocker(&baseSet, &lidSet, cfg, rng)
	case "scifi":
		hingeY, hingeZ = mchsBuildScifi(&baseSet, &lidSet, cfg, rng)
	}

	if cfg.openAngle > 0 {
		rad := cfg.openAngle * math.Pi / 180.0
		lidSet.rotateAroundHingeX(hingeY, hingeZ, rad)
	}

	// Ground the assembled chest at Y = 0 while preserving exact base contact.
	minY := math.Inf(1)
	for _, b := range []*mchsBuilder{&baseSet.body, &baseSet.trim, &baseSet.lock, &lidSet.body, &lidSet.trim, &lidSet.lock} {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shiftY := -minY
		baseSet.TranslateY(shiftY)
		lidSet.TranslateY(shiftY)
	}

	mats := [3]scenemodel.Material{cfg.bodyMat, cfg.trimMat, cfg.lockMat}
	root := scene3d.NewNode("main")
	baseNode := scene3d.NewNode("chest_base")
	lidNode := scene3d.NewNode("chest_lid")
	if err := root.AddChild(baseNode); err != nil {
		return nil, MeshChestReport{}, fmt.Errorf("gen mesh chest: scene graph: %w", err)
	}
	if err := root.AddChild(lidNode); err != nil {
		return nil, MeshChestReport{}, fmt.Errorf("gen mesh chest: scene graph: %w", err)
	}

	var nextMeshID uint32
	usedMatFlags := [3]bool{}
	totalVerts := 0
	totalTris := 0
	totalParts := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	buildParts := func(set *mchsSlotSet) []scenemodel.Part {
		builders := [3]*mchsBuilder{&set.body, &set.trim, &set.lock}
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

	baseParts := buildParts(&baseSet)
	lidParts := buildParts(&lidSet)
	if len(baseParts) == 0 || len(lidParts) == 0 {
		return nil, MeshChestReport{}, errors.New("gen mesh chest: generated empty base or lid geometry")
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
			"chest_base": baseNode,
			"chest_lid":  lidNode,
		},
		Drawables: []*scenemodel.Drawable{
			{Node: baseNode, Object: "chest_base", Parts: baseParts},
			{Node: lidNode, Object: "chest_lid", Parts: lidParts},
		},
		Meshes:    int(nextMeshID),
		Materials: len(usedMatNames),
	}

	rep := MeshChestReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		OpenAngle: cfg.openAngle,
		Hollow:    cfg.hollow,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Parts:     totalParts,
		Materials: usedMatNames,
		BoundsMin: mchsCleanVec3(bMin),
		BoundsMax: mchsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshChestGLB generates a procedural hinged chest and writes it atomically to outPath.
func WriteMeshChestGLB(outPath string, opts MeshChestOptions) (MeshChestReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshChestReport{}, errors.New("gen mesh chest: output path is required")
	}
	built, rep, err := BuildMeshChest(opts)
	if err != nil {
		return MeshChestReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChestReport{}, fmt.Errorf("gen mesh chest: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChestReport{}, fmt.Errorf("gen mesh chest: mkdir: %w", err)
	}
	if err := mchsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChestReport{}, fmt.Errorf("gen mesh chest: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style Generators
// -----------------------------------------------------------------------------

func mchsBuildTreasure(base, lid *mchsSlotSet, cfg mchsNormalizedOpts, rng *mchsRNG) (hingeY, hingeZ float64) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	baseH := h * (0.58 + (rng.Float64()-0.5)*0.02)
	lidH := h - baseH
	wallT := math.Min(w, d) * 0.08
	floorT := baseH * 0.14
	strapT := math.Min(w, d) * 0.018
	strapW := w * (0.075 + (rng.Float64()-0.5)*0.008)

	// Base wood body (hollow cavity or solid).
	if cfg.hollow {
		base.body.addHollowBox(0, 0, baseH, 0, w, d, wallT, floorT)
	} else {
		base.body.AddBox(0, baseH*0.5, 0, w, baseH, d)
	}

	// Forged iron vertical corner straps + bottom perimeter band.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 - strapW*0.45)
			cz := sz * (d*0.5 + strapT*0.45)
			base.trim.AddBox(cx, baseH*0.5, cz, strapW, baseH, strapT)

			cx2 := sx * (w*0.5 + strapT*0.45)
			cz2 := sz * (d*0.5 - strapW*0.45)
			base.trim.AddBox(cx2, baseH*0.5, cz2, strapT, baseH, strapW)
		}
	}
	// Center front/back vertical iron band.
	centerW := strapW * 0.85
	base.trim.AddBox(0, baseH*0.5, d*0.5+strapT*0.45, centerW, baseH, strapT)
	base.trim.AddBox(0, baseH*0.5, -d*0.5-strapT*0.45, centerW, baseH, strapT)

	// Bottom perimeter iron band.
	bandH := baseH * 0.12
	base.trim.AddBox(0, bandH*0.5, d*0.5+strapT*0.45, w+strapT*2, bandH, strapT)
	base.trim.AddBox(0, bandH*0.5, -d*0.5-strapT*0.45, w+strapT*2, bandH, strapT)
	base.trim.AddBox(-w*0.5-strapT*0.45, bandH*0.5, 0, strapT, bandH, d)
	base.trim.AddBox(w*0.5+strapT*0.45, bandH*0.5, 0, strapT, bandH, d)

	// Side ring handles on left and right walls.
	ringR := math.Min(baseH, d) * 0.22
	tubeR := ringR * 0.16
	for _, sx := range []float64{-1, 1} {
		base.trim.AddBox(sx*(w*0.5+strapT*0.6), baseH*0.58, 0, strapT*1.4, ringR*0.7, ringR*0.9)
		base.trim.addRingHandle(sx*(w*0.5+strapT*1.2+tubeR), baseH*0.50, 0, sx, ringR, tubeR, 8)
	}

	// Front brass lockplate on base.
	lockW := w * 0.14
	lockH := baseH * 0.34
	lockT := strapT * 1.6
	base.lock.AddBox(0, baseH-lockH*0.55, d*0.5+lockT*0.55, lockW, lockH, lockT)

	// Arched barrel lid.
	const archSegs = 10
	lidW, lidD := mchsLidSize(w, d)
	lid.body.addArchedLid(0, baseH, 0, lidW, lidD, lidH, archSegs, cfg.hollow, wallT)

	// 3 curved iron straps hugging the arched lid, the outer two in line with the corner straps of the base.
	bandXs := []float64{-w*0.5 + strapW*0.45, 0, w*0.5 - strapW*0.45}
	for _, bx := range bandXs {
		lid.trim.addArchBand(bx, baseH, 0, strapW, lidD, lidH, strapT, archSegs)
	}
	// Front & rear lid rim trim bars, which start a little above the rim's underside so the two do not lie in one plane.
	rimH := lidH * 0.14
	rimGap := strapT * 0.2
	lid.trim.AddBox(0, baseH+(rimH+rimGap)*0.5, d*0.5+strapT*0.45, w+strapT*2, rimH-rimGap, strapT)
	lid.trim.AddBox(0, baseH+(rimH+rimGap)*0.5, -d*0.5-strapT*0.45, w+strapT*2, rimH-rimGap, strapT)

	// Rear hinge barrels along the hinge axis.
	hingeR := strapT * 1.4
	for _, hx := range []float64{-w * 0.32, w * 0.32} {
		base.trim.AddCylinderX(hx, baseH, -d*0.5-hingeR*0.7, strapW*1.3, hingeR, 8)
	}

	// Overhanging clasp hasp on lid front.
	haspW := lockW * 0.45
	haspH := lockH * 0.55
	lid.lock.AddBox(0, baseH+haspH*0.18, d*0.5+lockT*1.15, haspW, haspH, lockT*0.85)

	return baseH, -d * 0.5
}

func mchsBuildPirate(base, lid *mchsSlotSet, cfg mchsNormalizedOpts, rng *mchsRNG) (hingeY, hingeZ float64) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	footH := h * 0.06
	baseTop := h * (0.54 + (rng.Float64()-0.5)*0.02)
	lidH := h - baseTop
	wallT := math.Min(w, d) * 0.09
	floorT := (baseTop - footH) * 0.15
	strapT := math.Min(w, d) * 0.024
	strapW := w * (0.095 + (rng.Float64()-0.5)*0.01)

	// Four sturdy corner feet grounded at Y = 0.
	footW := w * 0.14
	footD := d * 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			base.trim.AddBox(sx*(w*0.5-footW*0.45), footH*0.5, sz*(d*0.5-footD*0.45), footW, footH, footD)
		}
	}

	// Main dark timber base body sitting on corner feet.
	if cfg.hollow {
		base.body.addHollowBox(0, footH, baseTop, 0, w, d, wallT, floorT)
	} else {
		base.body.AddBox(0, footH+(baseTop-footH)*0.5, 0, w, baseTop-footH, d)
	}

	// Chunky vertical brass/iron bands (4 bands across width).
	bandXs := []float64{-w*0.5 + strapW*0.5, -w * 0.18, w * 0.18, w*0.5 - strapW*0.5}
	baseBodyH := baseTop - footH
	baseMidY := footH + baseBodyH*0.5
	rivetS := strapT * 0.95
	for _, bx := range bandXs {
		base.trim.AddBox(bx, baseMidY, d*0.5+strapT*0.48, strapW, baseBodyH, strapT)
		base.trim.AddBox(bx, baseMidY, -d*0.5-strapT*0.48, strapW, baseBodyH, strapT)
		// Corner rivets along front & rear straps.
		for _, ry := range []float64{footH + baseBodyH*0.2, footH + baseBodyH*0.8} {
			base.trim.AddBox(bx, ry, d*0.5+strapT*1.15, rivetS, rivetS, rivetS*0.7)
			base.trim.AddBox(bx, ry, -d*0.5-strapT*1.15, rivetS, rivetS, rivetS*0.7)
		}
	}
	// Heavy side horizontal bands.
	for _, sx := range []float64{-1, 1} {
		base.trim.AddBox(sx*(w*0.5+strapT*0.48), footH+baseBodyH*0.22, 0, strapT, strapW*0.7, d+strapT*2)
		base.trim.AddBox(sx*(w*0.5+strapT*0.48), footH+baseBodyH*0.78, 0, strapT, strapW*0.7, d+strapT*2)
	}

	// Side ring handles.
	ringR := math.Min(baseBodyH, d) * 0.25
	tubeR := ringR * 0.18
	for _, sx := range []float64{-1, 1} {
		base.trim.addRingHandle(sx*(w*0.5+strapT*1.3+tubeR), baseMidY, 0, sx, ringR, tubeR, 8)
	}

	// Shield/skull front lock escutcheon.
	escW := w * 0.18
	escH := baseBodyH * 0.48
	escT := strapT * 1.5
	base.lock.AddBox(0, baseTop-escH*0.52, d*0.5+escT*0.55, escW, escH*0.72, escT)
	base.lock.AddBox(0, baseTop-escH*0.88, d*0.5+escT*0.55, escW*0.62, escH*0.28, escT)
	// Raised emblem boss on escutcheon.
	base.lock.AddBox(0, baseTop-escH*0.46, d*0.5+escT*1.15, escW*0.36, escH*0.34, escT*0.6)

	// Pronounced high-curvature arched sea-chest lid.
	const archSegs = 12
	lidW, lidD := mchsLidSize(w, d)
	lid.body.addArchedLid(0, baseTop, 0, lidW, lidD, lidH, archSegs, cfg.hollow, wallT)
	for _, bx := range bandXs {
		lid.trim.addArchBand(bx, baseTop, 0, strapW, lidD, lidH, strapT, archSegs)
	}

	// Heavy rear hinge barrels.
	hingeR := strapT * 1.5
	for _, hx := range []float64{-w * 0.34, 0, w * 0.34} {
		base.trim.AddCylinderX(hx, baseTop, -d*0.5-hingeR*0.7, strapW*1.1, hingeR, 8)
	}
	// Front lid clasp tongue.
	lid.lock.AddBox(0, baseTop+lidH*0.08, d*0.5+escT*1.1, escW*0.34, escH*0.36, escT*0.7)

	return baseTop, -d * 0.5
}

func mchsBuildCoffer(base, lid *mchsSlotSet, cfg mchsNormalizedOpts, rng *mchsRNG) (hingeY, hingeZ float64) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	plinthH := h * 0.11
	baseTop := h * (0.62 + (rng.Float64()-0.5)*0.02)
	lidH := h - baseTop
	inset := math.Min(w, d) * 0.06
	bodyW := w - inset*2
	bodyD := d - inset*2
	wallT := math.Min(bodyW, bodyD) * 0.085
	floorT := (baseTop - plinthH) * 0.14
	trimT := math.Min(w, d) * 0.02

	// Stepped chamfered plinth grounded at Y = 0.
	base.trim.AddBox(0, plinthH*0.32, 0, w, plinthH*0.64, d)
	base.trim.AddBox(0, plinthH*0.82, 0, w-inset*0.9, plinthH*0.36, d-inset*0.9)

	// Ornate base body.
	if cfg.hollow {
		base.body.addHollowBox(0, plinthH, baseTop, 0, bodyW, bodyD, wallT, floorT)
	} else {
		base.body.AddBox(0, plinthH+(baseTop-plinthH)*0.5, 0, bodyW, baseTop-plinthH, bodyD)
	}

	// Gilded corner pilasters and upper molding collar.
	pilW := bodyW * 0.075
	bodyH := baseTop - plinthH
	bodyMidY := plinthH + bodyH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			base.trim.AddBox(sx*(bodyW*0.5), bodyMidY, sz*(bodyD*0.5), pilW, bodyH, pilW)
		}
	}
	// Upper molding collar around the rim.
	moldH := bodyH * 0.11
	base.trim.AddBox(0, baseTop-moldH*0.5, bodyD*0.5+trimT*0.4, bodyW+trimT*2, moldH, trimT)
	base.trim.AddBox(0, baseTop-moldH*0.5, -bodyD*0.5-trimT*0.4, bodyW+trimT*2, moldH, trimT)
	base.trim.AddBox(-bodyW*0.5-trimT*0.4, baseTop-moldH*0.5, 0, trimT, moldH, bodyD+trimT*2)
	base.trim.AddBox(bodyW*0.5+trimT*0.4, baseTop-moldH*0.5, 0, trimT, moldH, bodyD+trimT*2)

	// Beveled pyramidal reliquary lid.
	topInset := 0.24
	lid.body.addPyramidalLid(0, baseTop, 0, bodyW+trimT*1.2, bodyD+trimT*1.2, lidH*0.88, topInset, cfg.hollow, wallT)

	// Gilded lid rim molding and top crest finial.
	lidRimH := lidH * 0.14
	lid.trim.AddBox(0, baseTop+lidRimH*0.5, bodyD*0.5+trimT*0.7, bodyW+trimT*2.2, lidRimH, trimT)
	lid.trim.AddBox(0, baseTop+lidRimH*0.5, -bodyD*0.5-trimT*0.7, bodyW+trimT*2.2, lidRimH, trimT)
	lid.trim.AddBox(-bodyW*0.5-trimT*0.7, baseTop+lidRimH*0.5, 0, trimT, lidRimH, bodyD+trimT*2.2)
	lid.trim.AddBox(bodyW*0.5+trimT*0.7, baseTop+lidRimH*0.5, 0, trimT, lidRimH, bodyD+trimT*2.2)

	crestW := (bodyW + trimT*1.2) * (1.0 - topInset*2)
	crestD := (bodyD + trimT*1.2) * (1.0 - topInset*2)
	lid.trim.AddBox(0, baseTop+lidH*0.94, 0, crestW*0.92, lidH*0.12, crestD*0.45)

	// Royal jeweled front clasp.
	claspW := bodyW * 0.13
	claspH := bodyH * 0.36
	base.trim.AddBox(0, baseTop-claspH*0.45, bodyD*0.5+trimT*1.1, claspW, claspH, trimT*1.2)
	base.lock.AddBox(0, baseTop-claspH*0.45, bodyD*0.5+trimT*1.9, claspW*0.55, claspH*0.52, trimT*0.9)
	lid.trim.AddBox(0, baseTop+lidRimH*0.7, bodyD*0.5+trimT*1.2, claspW*0.5, lidRimH*1.2, trimT*0.9)

	// Rear hinges.
	hingeR := trimT * 1.1
	for _, hx := range []float64{-bodyW * 0.3, bodyW * 0.3} {
		base.trim.AddCylinderX(hx, baseTop, -bodyD*0.5-trimT*0.9, pilW*1.2, hingeR, 8)
	}

	return baseTop, -(bodyD*0.5 + trimT*0.6)
}

func mchsBuildFootlocker(base, lid *mchsSlotSet, cfg mchsNormalizedOpts, rng *mchsRNG) (hingeY, hingeZ float64) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	baseTop := h * (0.74 + (rng.Float64()-0.5)*0.02)
	lidH := h - baseTop
	wallT := math.Min(w, d) * 0.065
	floorT := baseTop * 0.10
	bumpT := math.Min(w, d) * 0.022
	bumpW := math.Min(w, d) * 0.16

	// Base trunk body.
	if cfg.hollow {
		base.body.addHollowBox(0, 0, baseTop, 0, w, d, wallT, floorT)
	} else {
		base.body.AddBox(0, baseTop*0.5, 0, w, baseTop, d)
	}

	// Reinforced corner bumper guards (4 bottom grounded at Y = 0, 4 top-of-base).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (w*0.5 - bumpW*0.42)
			bz := sz * (d*0.5 - bumpW*0.42)
			base.trim.AddBox(bx, bumpW*0.45, bz, bumpW+bumpT, bumpW*0.9, bumpW+bumpT)
			base.trim.AddBox(bx, baseTop-bumpW*0.35, bz, bumpW+bumpT, bumpW*0.7, bumpW+bumpT)
		}
	}

	// Horizontal reinforcement ribs on front and rear faces.
	ribH := baseTop * 0.06
	for _, ry := range []float64{baseTop * 0.32, baseTop * 0.64} {
		base.trim.AddBox(0, ry, d*0.5+bumpT*0.35, w*0.82, ribH, bumpT*0.7)
		base.trim.AddBox(0, ry, -d*0.5-bumpT*0.35, w*0.82, ribH, bumpT*0.7)
	}

	// Recessed side grip handles (backing plate + grab bar).
	gripD := d * 0.42
	gripH := baseTop * 0.24
	for _, sx := range []float64{-1, 1} {
		base.trim.AddBox(sx*(w*0.5+bumpT*0.3), baseTop*0.55, 0, bumpT*0.6, gripH, gripD)
		base.trim.AddBox(sx*(w*0.5+bumpT*1.3), baseTop*0.55, 0, bumpT*0.7, gripH*0.24, gripD*0.78)
		for _, sz := range []float64{-1, 1} {
			base.trim.AddBox(sx*(w*0.5+bumpT*0.8), baseTop*0.55, sz*gripD*0.36, bumpT*1.1, gripH*0.24, bumpT*0.9)
		}
	}

	// Flat-top lid with perimeter steel lip & top corner bumpers. The bumpers stand a little proud of the lid's top and the lip starts a little above the rim's underside, so no two of them lie in one plane.
	gap := bumpT * 0.2
	lidW, lidD := mchsLidSize(w, d)
	lid.body.addFlatLid(0, baseTop, 0, lidW, lidD, lidH-gap, cfg.hollow, wallT)
	lipH := lidH*0.28 - gap
	lipY := baseTop + gap + lipH*0.5
	lid.trim.AddBox(0, lipY, d*0.5+bumpT*0.35, w+bumpT*1.5, lipH, bumpT*0.8)
	lid.trim.AddBox(0, lipY, -d*0.5-bumpT*0.35, w+bumpT*1.5, lipH, bumpT*0.8)
	// The side lips end inside the front and rear ones, which reach the corners.
	lid.trim.AddBox(-w*0.5-bumpT*0.35, lipY, 0, bumpT*0.8, lipH, d)
	lid.trim.AddBox(w*0.5+bumpT*0.35, lipY, 0, bumpT*0.8, lipH, d)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lid.trim.AddBox(sx*(w*0.5-bumpW*0.42), baseTop+lidH-bumpW*0.32, sz*(d*0.5-bumpW*0.42), bumpW+bumpT, bumpW*0.64, bumpW+bumpT)
		}
	}

	// Dual front spring-loaded latches + central padlock staple.
	latchW := w * 0.085
	latchH := baseTop * 0.22
	for _, lx := range []float64{-w * 0.26, w * 0.26} {
		base.lock.AddBox(lx, baseTop-latchH*0.48, d*0.5+bumpT*0.9, latchW, latchH, bumpT*1.1)
		lid.lock.AddBox(lx, baseTop+lidH*0.35, d*0.5+bumpT*0.95, latchW*0.75, lidH*0.45, bumpT*1.0)
	}
	base.lock.AddBox(0, baseTop-latchH*0.35, d*0.5+bumpT*0.95, latchW*0.55, latchH*0.55, bumpT*1.2)

	// Dual rear hinge blocks.
	hingeW := w * 0.12
	for _, hx := range []float64{-w * 0.3, w * 0.3} {
		base.trim.AddBox(hx, baseTop, -d*0.5-bumpT*0.8, hingeW, lidH*0.55, bumpT*1.6)
	}

	return baseTop, -d * 0.5
}

func mchsBuildScifi(base, lid *mchsSlotSet, cfg mchsNormalizedOpts, rng *mchsRNG) (hingeY, hingeZ float64) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	skidH := h * 0.08
	baseTop := h * (0.64 + (rng.Float64()-0.5)*0.02)
	lidH := h - baseTop
	wallT := math.Min(w, d) * 0.08
	floorT := (baseTop - skidH) * 0.14
	ribT := math.Min(w, d) * 0.028

	// Heavy armored base skids grounded at Y = 0.
	skidW := w * 0.18
	for _, sx := range []float64{-1, 1} {
		base.trim.AddBox(sx*(w*0.5-skidW*0.6), skidH*0.5, 0, skidW, skidH, d*0.96)
	}

	// Main armored pod base.
	if cfg.hollow {
		base.body.addHollowBox(0, skidH, baseTop, 0, w, d, wallT, floorT)
	} else {
		base.body.AddBox(0, skidH+(baseTop-skidH)*0.5, 0, w, baseTop-skidH, d)
	}

	// Armored vertical structural ribs around the pod base.
	bodyH := baseTop - skidH
	bodyMidY := skidH + bodyH*0.5
	ribW := w * 0.07
	for _, rx := range []float64{-w * 0.36, -w * 0.12, w * 0.12, w * 0.36} {
		base.trim.AddBox(rx, bodyMidY, d*0.5+ribT*0.42, ribW, bodyH*0.92, ribT)
		base.trim.AddBox(rx, bodyMidY, -d*0.5-ribT*0.42, ribW, bodyH*0.92, ribT)
	}
	for _, sx := range []float64{-1, 1} {
		for _, rz := range []float64{-d * 0.26, d * 0.26} {
			base.trim.AddBox(sx*(w*0.5+ribT*0.42), bodyMidY, rz, ribT, bodyH*0.88, ribW*0.9)
		}
	}

	// Chamfered trapezoidal armored lid.
	topInset := 0.16
	lidW, lidD := mchsLidSize(w, d)
	lid.body.addPyramidalLid(0, baseTop, 0, lidW, lidD, lidH, topInset, cfg.hollow, wallT)

	// Top armored ribs on the lid.
	topW := w * (1.0 - topInset*2)
	topD := d * (1.0 - topInset*2)
	for _, rx := range []float64{-topW * 0.32, 0, topW * 0.32} {
		lid.trim.AddBox(rx, baseTop+lidH+ribT*0.25, 0, ribW*1.1, ribT*0.65, topD*0.92)
	}

	// Emissive status strip running along the front and side lid seam + biometric lock core.
	stripH := lidH * 0.12
	stripT := ribT * 0.55
	lid.lock.AddBox(0, baseTop+stripH*0.55, d*0.5+stripT*0.55, w*0.86, stripH, stripT)
	for _, sx := range []float64{-1, 1} {
		lid.lock.AddBox(sx*(w*0.5+stripT*0.55), baseTop+stripH*0.55, 0, stripT, stripH, d*0.76)
	}
	// Central biometric lock module on base front.
	coreW := w * 0.16
	coreH := bodyH * 0.28
	base.trim.AddBox(0, baseTop-coreH*0.6, d*0.5+ribT*0.85, coreW, coreH, ribT*1.2)
	base.lock.AddBox(0, baseTop-coreH*0.6, d*0.5+ribT*1.55, coreW*0.56, coreH*0.36, ribT*0.5)

	// Dual hydraulic rear hinge blocks and cylinders.
	hydW := w * 0.11
	hydR := ribT * 1.15
	for _, hx := range []float64{-w * 0.28, w * 0.28} {
		base.trim.AddBox(hx, baseTop-bodyH*0.1, -d*0.5-ribT*1.1, hydW, bodyH*0.26, ribT*1.8)
		lid.trim.AddCylinderX(hx, baseTop, -d*0.5-ribT*1.1, hydW*1.15, hydR, 10)
	}

	return baseTop, -d * 0.5
}

// mchsLidSize returns the width and depth of a lid on a base of w by d: it overhangs the base by a hair on every side, so the edges of the closed lid's rim lie beside those of the base's rim rather than on them, where the two would weld into one non-manifold body.
func mchsLidSize(w, d float64) (lidW, lidD float64) {
	overhang := math.Min(w, d) * 0.008
	return w + overhang, d + overhang
}

// -----------------------------------------------------------------------------
// Mesh Builder Primitives
// -----------------------------------------------------------------------------

type mchsSlotSet struct {
	body mchsBuilder
	trim mchsBuilder
	lock mchsBuilder
}

func (s *mchsSlotSet) rotateAroundHingeX(hingeY, hingeZ, rad float64) {
	s.body.rotateAroundHingeX(hingeY, hingeZ, rad)
	s.trim.rotateAroundHingeX(hingeY, hingeZ, rad)
	s.lock.rotateAroundHingeX(hingeY, hingeZ, rad)
}

func (s *mchsSlotSet) TranslateY(dy float64) {
	s.body.TranslateY(dy)
	s.trim.TranslateY(dy)
	s.lock.TranslateY(dy)
}

type mchsBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mchsBuilder) rotateAroundHingeX(hingeY, hingeZ, rad float64) {
	cosA, sinA := math.Cos(rad), math.Sin(rad)
	for i := range b.pos {
		dy := float64(b.pos[i].Y) - hingeY
		dz := float64(b.pos[i].Z) - hingeZ
		b.pos[i].Y = float32(hingeY + dy*cosA + dz*sinA)
		b.pos[i].Z = float32(hingeZ - dy*sinA + dz*cosA)

		ny := float64(b.nrm[i].Y)
		nz := float64(b.nrm[i].Z)
		nx := float64(b.nrm[i].X)
		rny := ny*cosA + nz*sinA
		rnz := -ny*sinA + nz*cosA
		nx, rny, rnz = mchsNormalize3(nx, rny, rnz)
		b.nrm[i] = math3d.Vec3{X: float32(nx), Y: float32(rny), Z: float32(rnz)}
	}
}

func (b *mchsBuilder) TranslateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mchsBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mchsNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	base := uint32(len(b.pos))
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	b.nrm = append(b.nrm, n, n, n)
	b.uv = append(b.uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mchsBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mchsNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	base := uint32(len(b.pos))
	b.pos = append(b.pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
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

func (b *mchsBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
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

func (b *mchsBuilder) addHollowBox(cx, y0, y1, cz, sx, sz, wallT, floorT float64) {
	hx, hz := sx*0.5, sz*0.5
	ix, iz := math.Max(hx-wallT, hx*0.1), math.Max(hz-wallT, hz*0.1)
	iy0 := math.Min(y0+floorT, y1-1e-3)

	ox0, ox1 := cx-hx, cx+hx
	oz0, oz1 := cz-hz, cz+hz
	ix0, ix1 := cx-ix, cx+ix
	iz0, iz1 := cz-iz, cz+iz

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}

	// Exterior walls and bottom.
	b.AddQuad([3]float64{ox0, y0, oz1}, [3]float64{ox1, y0, oz1}, [3]float64{ox1, y1, oz1}, [3]float64{ox0, y1, oz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox1, y0, oz0}, [3]float64{ox0, y0, oz0}, [3]float64{ox0, y1, oz0}, [3]float64{ox1, y1, oz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox1, y0, oz1}, [3]float64{ox1, y0, oz0}, [3]float64{ox1, y1, oz0}, [3]float64{ox1, y1, oz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox0, y0, oz0}, [3]float64{ox0, y0, oz1}, [3]float64{ox0, y1, oz1}, [3]float64{ox0, y1, oz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox0, y0, oz0}, [3]float64{ox1, y0, oz0}, [3]float64{ox1, y0, oz1}, [3]float64{ox0, y0, oz1}, uv00, uv10, uv11, uv01)

	// Top rim strips (+Y normal).
	b.AddQuad([3]float64{ox0, y1, oz1}, [3]float64{ox1, y1, oz1}, [3]float64{ix1, y1, iz1}, [3]float64{ix0, y1, iz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox1, y1, oz0}, [3]float64{ox0, y1, oz0}, [3]float64{ix0, y1, iz0}, [3]float64{ix1, y1, iz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox1, y1, oz1}, [3]float64{ox1, y1, oz0}, [3]float64{ix1, y1, iz0}, [3]float64{ix1, y1, iz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ox0, y1, oz0}, [3]float64{ox0, y1, oz1}, [3]float64{ix0, y1, iz1}, [3]float64{ix0, y1, iz0}, uv00, uv10, uv11, uv01)

	// Interior cavity walls (normals pointing inward into the cavity).
	// Inner front wall (-Z normal)
	b.AddQuad([3]float64{ix1, iy0, iz1}, [3]float64{ix0, iy0, iz1}, [3]float64{ix0, y1, iz1}, [3]float64{ix1, y1, iz1}, uv00, uv10, uv11, uv01)
	// Inner back wall (+Z normal)
	b.AddQuad([3]float64{ix0, iy0, iz0}, [3]float64{ix1, iy0, iz0}, [3]float64{ix1, y1, iz0}, [3]float64{ix0, y1, iz0}, uv00, uv10, uv11, uv01)
	// Inner right wall (-X normal)
	b.AddQuad([3]float64{ix1, iy0, iz0}, [3]float64{ix1, iy0, iz1}, [3]float64{ix1, y1, iz1}, [3]float64{ix1, y1, iz0}, uv00, uv10, uv11, uv01)
	// Inner left wall (+X normal)
	b.AddQuad([3]float64{ix0, iy0, iz1}, [3]float64{ix0, iy0, iz0}, [3]float64{ix0, y1, iz0}, [3]float64{ix0, y1, iz1}, uv00, uv10, uv11, uv01)
	// Interior floor (+Y normal)
	b.AddQuad([3]float64{ix0, iy0, iz1}, [3]float64{ix1, iy0, iz1}, [3]float64{ix1, iy0, iz0}, [3]float64{ix0, iy0, iz0}, uv00, uv10, uv11, uv01)
}

func (b *mchsBuilder) addArchedLid(cx, y0, cz, sx, sz, archH float64, segs int, hollow bool, wallT float64) {
	hx, hz := sx*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx

	outerZ := make([]float64, segs+1)
	outerY := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs) // 0 (+Z) to pi (-Z)
		outerZ[i] = cz + hz*math.Cos(ang)
		outerY[i] = y0 + archH*math.Sin(ang)
	}

	// Outer curved vault strips along X.
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		p0 := [3]float64{x0, outerY[i], outerZ[i]}
		p1 := [3]float64{x1, outerY[i], outerZ[i]}
		p2 := [3]float64{x1, outerY[i+1], outerZ[i+1]}
		p3 := [3]float64{x0, outerY[i+1], outerZ[i+1]}
		b.AddQuad(p0, p1, p2, p3, [2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1})
	}

	// End caps at +X and -X.
	b.addArchCap(x1, outerY, outerZ, false)
	b.addArchCap(x0, outerY, outerZ, true)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	if !hollow {
		// Flat closed underside (-Y normal).
		b.AddQuad([3]float64{x0, y0, cz - hz}, [3]float64{x1, y0, cz - hz}, [3]float64{x1, y0, cz + hz}, [3]float64{x0, y0, cz + hz}, uv00, uv10, uv11, uv01)
		return
	}

	// Hollow vaulted underside + bottom rim.
	ix := math.Max(hx-wallT, hx*0.15)
	iz := math.Max(hz-wallT, hz*0.15)
	iArchH := math.Max(archH-wallT, archH*0.25)
	ix0, ix1 := cx-ix, cx+ix

	// Bottom rim (-Y normal).
	b.AddQuad([3]float64{x0, y0, cz - hz}, [3]float64{x1, y0, cz - hz}, [3]float64{ix1, y0, cz - iz}, [3]float64{ix0, y0, cz - iz}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{x1, y0, cz + hz}, [3]float64{x0, y0, cz + hz}, [3]float64{ix0, y0, cz + iz}, [3]float64{ix1, y0, cz + iz}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{x1, y0, cz - hz}, [3]float64{x1, y0, cz + hz}, [3]float64{ix1, y0, cz + iz}, [3]float64{ix1, y0, cz - iz}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{x0, y0, cz + hz}, [3]float64{x0, y0, cz - hz}, [3]float64{ix0, y0, cz - iz}, [3]float64{ix0, y0, cz + iz}, uv00, uv10, uv11, uv01)

	innerZ := make([]float64, segs+1)
	innerY := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		innerZ[i] = cz + iz*math.Cos(ang)
		innerY[i] = y0 + iArchH*math.Sin(ang)
	}
	// Inner curved vault (normals pointing inward/downward).
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		p0 := [3]float64{ix0, innerY[i+1], innerZ[i+1]}
		p1 := [3]float64{ix1, innerY[i+1], innerZ[i+1]}
		p2 := [3]float64{ix1, innerY[i], innerZ[i]}
		p3 := [3]float64{ix0, innerY[i], innerZ[i]}
		b.AddQuad(p0, p1, p2, p3, [2]float64{0, u1}, [2]float64{1, u1}, [2]float64{1, u0}, [2]float64{0, u0})
	}
	// Inner end caps face into the cavity, so each turns the other way from the outer cap beside it.
	b.addArchCap(ix1, innerY, innerZ, true)
	b.addArchCap(ix0, innerY, innerZ, false)
}

// addArchCap closes one end of a vault whose cross-section at x runs through the points ys, zs from the +Z foot over the top to the -Z foot, facing -X or +X. It fans from the +Z foot, so its bottom edge is the one edge between the feet, as the rim or underside below has it; a fan from the middle of that edge would leave a T-junction there.
func (b *mchsBuilder) addArchCap(x float64, ys, zs []float64, facesMinusX bool) {
	segs := len(ys) - 1
	uv := func(i int) [2]float64 {
		ang := math.Pi * float64(i) / float64(segs)
		return [2]float64{0.5 + 0.5*math.Cos(ang), math.Sin(ang)}
	}
	for i := 1; i < segs; i++ {
		j, k := i+1, i
		if facesMinusX {
			j, k = i, i+1
		}
		b.AddTri([3]float64{x, ys[0], zs[0]}, [3]float64{x, ys[j], zs[j]}, [3]float64{x, ys[k], zs[k]}, uv(0), uv(j), uv(k))
	}
}

// addArchBand adds a closed strap over a vault of depth sz and height archH: its underside lies a little inside the vault and its feet a little above y0, so the strap neither shares an edge with the lid nor lies in one plane with the lid's rim.
func (b *mchsBuilder) addArchBand(cx, y0, cz, bandW, sz, archH, thick float64, segs int) {
	x0, x1 := cx-bandW*0.5, cx+bandW*0.5
	hz := sz * 0.5
	sink := thick * 0.3
	foot := y0 + thick*0.2
	inZ := make([]float64, segs+1)
	inY := make([]float64, segs+1)
	outZ := make([]float64, segs+1)
	outY := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(ang), math.Sin(ang)
		inZ[i] = cz + (hz-sink)*c
		inY[i] = foot + (y0+archH-sink-foot)*s
		outZ[i] = cz + (hz+thick)*c
		outY[i] = foot + (y0+archH+thick-foot)*s
	}

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outer curved face.
		b.AddQuad(
			[3]float64{x0, outY[i], outZ[i]},
			[3]float64{x1, outY[i], outZ[i]},
			[3]float64{x1, outY[i+1], outZ[i+1]},
			[3]float64{x0, outY[i+1], outZ[i+1]},
			[2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1},
		)
		// +X side wall.
		b.AddQuad(
			[3]float64{x1, inY[i], inZ[i]},
			[3]float64{x1, inY[i+1], inZ[i+1]},
			[3]float64{x1, outY[i+1], outZ[i+1]},
			[3]float64{x1, outY[i], outZ[i]},
			uv00, uv01, uv11, uv10,
		)
		// -X side wall.
		b.AddQuad(
			[3]float64{x0, outY[i], outZ[i]},
			[3]float64{x0, outY[i+1], outZ[i+1]},
			[3]float64{x0, inY[i+1], inZ[i+1]},
			[3]float64{x0, inY[i], inZ[i]},
			uv00, uv01, uv11, uv10,
		)
		// Underside.
		b.AddQuad(
			[3]float64{x0, inY[i+1], inZ[i+1]},
			[3]float64{x1, inY[i+1], inZ[i+1]},
			[3]float64{x1, inY[i], inZ[i]},
			[3]float64{x0, inY[i], inZ[i]},
			[2]float64{0, u1}, [2]float64{1, u1}, [2]float64{1, u0}, [2]float64{0, u0},
		)
	}
	// Feet (-Y normal).
	b.AddQuad([3]float64{x0, foot, inZ[0]}, [3]float64{x1, foot, inZ[0]}, [3]float64{x1, foot, outZ[0]}, [3]float64{x0, foot, outZ[0]}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{x0, foot, outZ[segs]}, [3]float64{x1, foot, outZ[segs]}, [3]float64{x1, foot, inZ[segs]}, [3]float64{x0, foot, inZ[segs]}, uv00, uv10, uv11, uv01)
}

func (b *mchsBuilder) addPyramidalLid(cx, y0, cz, sx, sz, lidH, topInset float64, hollow bool, wallT float64) {
	hx, hz := sx*0.5, sz*0.5
	tx, tz := hx*(1.0-topInset*2), hz*(1.0-topInset*2)
	y1 := y0 + lidH

	bx0, bx1 := cx-hx, cx+hx
	bz0, bz1 := cz-hz, cz+hz
	tx0, tx1 := cx-tx, cx+tx
	tz0, tz1 := cz-tz, cz+tz

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// Sloped exterior faces.
	b.AddQuad([3]float64{bx0, y0, bz1}, [3]float64{bx1, y0, bz1}, [3]float64{tx1, y1, tz1}, [3]float64{tx0, y1, tz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{bx1, y0, bz0}, [3]float64{bx0, y0, bz0}, [3]float64{tx0, y1, tz0}, [3]float64{tx1, y1, tz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{bx1, y0, bz1}, [3]float64{bx1, y0, bz0}, [3]float64{tx1, y1, tz0}, [3]float64{tx1, y1, tz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{bx0, y0, bz0}, [3]float64{bx0, y0, bz1}, [3]float64{tx0, y1, tz1}, [3]float64{tx0, y1, tz0}, uv00, uv10, uv11, uv01)
	// Top flat plateau.
	b.AddQuad([3]float64{tx0, y1, tz1}, [3]float64{tx1, y1, tz1}, [3]float64{tx1, y1, tz0}, [3]float64{tx0, y1, tz0}, uv00, uv10, uv11, uv01)

	if !hollow {
		b.AddQuad([3]float64{bx0, y0, bz0}, [3]float64{bx1, y0, bz0}, [3]float64{bx1, y0, bz1}, [3]float64{bx0, y0, bz1}, uv00, uv10, uv11, uv01)
		return
	}

	ix := math.Max(hx-wallT, hx*0.15)
	iz := math.Max(hz-wallT, hz*0.15)
	iy1 := math.Max(y0+lidH*0.55, y0+1e-3)
	ix0, ix1 := cx-ix, cx+ix
	iz0, iz1 := cz-iz, cz+iz
	// The recess narrows as the lid does, so its walls keep their thickness and its upper corners stay inside the slopes.
	taper := topInset * 2 * (iy1 - y0) / lidH
	jx := math.Max(ix-hx*taper, ix*0.15)
	jz := math.Max(iz-hz*taper, iz*0.15)
	jx0, jx1 := cx-jx, cx+jx
	jz0, jz1 := cz-jz, cz+jz

	// Bottom rim (-Y).
	b.AddQuad([3]float64{bx0, y0, bz0}, [3]float64{bx1, y0, bz0}, [3]float64{ix1, y0, iz0}, [3]float64{ix0, y0, iz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{bx1, y0, bz1}, [3]float64{bx0, y0, bz1}, [3]float64{ix0, y0, iz1}, [3]float64{ix1, y0, iz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{bx1, y0, bz0}, [3]float64{bx1, y0, bz1}, [3]float64{ix1, y0, iz1}, [3]float64{ix1, y0, iz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{bx0, y0, bz1}, [3]float64{bx0, y0, bz0}, [3]float64{ix0, y0, iz0}, [3]float64{ix0, y0, iz1}, uv00, uv10, uv11, uv01)
	// Inner recess walls, facing into the recess, & ceiling (-Y).
	b.AddQuad([3]float64{ix1, y0, iz1}, [3]float64{ix0, y0, iz1}, [3]float64{jx0, iy1, jz1}, [3]float64{jx1, iy1, jz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ix0, y0, iz0}, [3]float64{ix1, y0, iz0}, [3]float64{jx1, iy1, jz0}, [3]float64{jx0, iy1, jz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ix1, y0, iz0}, [3]float64{ix1, y0, iz1}, [3]float64{jx1, iy1, jz1}, [3]float64{jx1, iy1, jz0}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{ix0, y0, iz1}, [3]float64{ix0, y0, iz0}, [3]float64{jx0, iy1, jz0}, [3]float64{jx0, iy1, jz1}, uv00, uv10, uv11, uv01)
	b.AddQuad([3]float64{jx0, iy1, jz0}, [3]float64{jx1, iy1, jz0}, [3]float64{jx1, iy1, jz1}, [3]float64{jx0, iy1, jz1}, uv00, uv10, uv11, uv01)
}

func (b *mchsBuilder) addFlatLid(cx, y0, cz, sx, sz, lidH float64, hollow bool, wallT float64) {
	if !hollow {
		b.AddBox(cx, y0+lidH*0.5, cz, sx, lidH, sz)
		return
	}
	b.addPyramidalLid(cx, y0, cz, sx, sz, lidH, 0.0, true, wallT)
}

func (b *mchsBuilder) addRingHandle(cx, cy, cz, sideSign, radius, tubeR float64, segs int) {
	// Octagonal/polygonal ring in the Y-Z plane, slightly tilted outward along sideSign*X.
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		y0 := cy + radius*math.Sin(a0)
		z0 := cz + radius*math.Cos(a0)
		y1 := cy + radius*math.Sin(a1)
		z1 := cz + radius*math.Cos(a1)
		mx := cx + sideSign*tubeR*0.2
		my := (y0 + y1) * 0.5
		mz := (z0 + z1) * 0.5
		segLen := math.Hypot(y1-y0, z1-z0)
		b.AddBox(mx, my, mz, tubeR*2, math.Max(tubeR*1.8, segLen*0.72), math.Max(tubeR*1.8, segLen*0.72))
	}
}

func (b *mchsBuilder) AddCylinderX(cx, cy, cz, length, radius float64, segs int) {
	x0, x1 := cx-length*0.5, cx+length*0.5
	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		y0, z0 := cy+radius*math.Sin(a0), cz+radius*math.Cos(a0)
		y1, z1 := cy+radius*math.Sin(a1), cz+radius*math.Cos(a1)
		// Barrel quad (outward normal).
		b.AddQuad(
			[3]float64{x0, y0, z0},
			[3]float64{x1, y0, z0},
			[3]float64{x1, y1, z1},
			[3]float64{x0, y1, z1},
			uv00, uv10, uv11, uv01,
		)
		// +X cap.
		b.AddTri([3]float64{x1, cy, cz}, [3]float64{x1, y1, z1}, [3]float64{x1, y0, z0}, uv00, uv11, uv10)
		// -X cap.
		b.AddTri([3]float64{x0, cy, cz}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z1}, uv00, uv11, uv10)
	}
}

// -----------------------------------------------------------------------------
// Utilities
// -----------------------------------------------------------------------------

type mchsRNG struct {
	state uint64
}

func mchsNewRNG(seed int64) *mchsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchsRNG{state: s}
}

func (r *mchsRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchsRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mchsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mchsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mchsCleanZero(v[0]), mchsCleanZero(v[1]), mchsCleanZero(v[2])}
}

func mchsParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mchsSRGBToLinear(float64(r) / 255.0),
		mchsSRGBToLinear(float64(g) / 255.0),
		mchsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mchsSRGBToLinear(c float64) float64 {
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

func mchsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshchest-*.tmp")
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
