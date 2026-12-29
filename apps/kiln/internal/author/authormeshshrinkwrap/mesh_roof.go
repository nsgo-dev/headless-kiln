package authormeshshrinkwrap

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
	mrofDefaultStyle     = "gable"
	mrofDefaultWidth     = 4.0
	mrofDefaultDepth     = 4.0
	mrofDefaultHeight    = 1.8
	mrofDefaultOverhang  = 0.3
	mrofDefaultThickness = 0.12
	mrofDefaultUVScale   = 1.0
	mrofDefaultColor     = "#8c4234"
	mrofDefaultTrimColor = "#4a3a2e"

	mrofDomeSides       = 24
	mrofDomeRings       = 12
	mrofPagodaSlopeSegs = 8
	mrofPagodaEdgeSegs  = 6
)

// MeshRoofOptions configures BuildMeshRoof and WriteMeshRoofGLB.
type MeshRoofOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Overhang  float64
	Thickness float64
	Trim      bool
	UVScale   float64
	Color     string
	TrimColor string
}

// DefaultMeshRoofOptions returns the default modular architectural roof generator options.
func DefaultMeshRoofOptions() MeshRoofOptions {
	return MeshRoofOptions{
		Style:     mrofDefaultStyle,
		Width:     mrofDefaultWidth,
		Depth:     mrofDefaultDepth,
		Height:    mrofDefaultHeight,
		Overhang:  mrofDefaultOverhang,
		Thickness: mrofDefaultThickness,
		Trim:      true,
		UVScale:   mrofDefaultUVScale,
		Color:     mrofDefaultColor,
		TrimColor: mrofDefaultTrimColor,
	}
}

// MeshRoofReport summarizes a BuildMeshRoof or WriteMeshRoofGLB run.
type MeshRoofReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Overhang  float64    `json:"overhang"`
	Trim      bool       `json:"trim"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrofNormalizedOpts struct {
	style     string
	width     float64
	depth     float64
	height    float64
	overhang  float64
	thickness float64
	trim      bool
	uvScale   float64
	color     [3]float64
	trimColor [3]float64
}

func mrofNormalizeOptions(opts MeshRoofOptions) (mrofNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrofDefaultStyle
	}
	switch style {
	case "gable", "hip", "shed", "pagoda", "dome":
	default:
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: unsupported style %q (want gable, hip, shed, pagoda, or dome)", opts.Style)
	}

	if !mrofIsFinite(opts.Width) || opts.Width <= 0 {
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: width must be finite and > 0, got %v", opts.Width)
	}
	if !mrofIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mrofIsFinite(opts.Height) || opts.Height <= 0 {
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: height must be finite and > 0, got %v", opts.Height)
	}
	if !mrofIsFinite(opts.Overhang) || opts.Overhang < 0 {
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: overhang must be finite and >= 0, got %v", opts.Overhang)
	}
	if !mrofIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if !mrofIsFinite(opts.UVScale) || opts.UVScale <= 0 {
		return mrofNormalizedOpts{}, fmt.Errorf("gen mesh roof: uv-scale must be finite and > 0, got %v", opts.UVScale)
	}

	hexColor := strings.TrimSpace(opts.Color)
	if hexColor == "" {
		hexColor = mrofDefaultColor
	}
	colorLin, err := mrofParseHexRGBLinear(hexColor)
	if err != nil {
		return mrofNormalizedOpts{}, diag.Usagef("-base-color: %v", err)
	}

	hexTrim := strings.TrimSpace(opts.TrimColor)
	if hexTrim == "" {
		hexTrim = mrofDefaultTrimColor
	}
	trimLin, err := mrofParseHexRGBLinear(hexTrim)
	if err != nil {
		return mrofNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	return mrofNormalizedOpts{
		style:     style,
		width:     opts.Width,
		depth:     opts.Depth,
		height:    opts.Height,
		overhang:  opts.Overhang,
		thickness: opts.Thickness,
		trim:      opts.Trim,
		uvScale:   opts.UVScale,
		color:     colorLin,
		trimColor: trimLin,
	}, nil
}

// BuildMeshRoof constructs a deterministic modular architectural roof scene model
// grounded at Y = 0 according to opts.
func BuildMeshRoof(opts MeshRoofOptions) (*scenemodel.Built, MeshRoofReport, error) {
	cfg, err := mrofNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRoofReport{}, err
	}

	var roofMB, trimMB mrofMeshBuilder
	switch cfg.style {
	case "gable":
		mrofBuildGable(cfg, &roofMB, &trimMB)
	case "hip":
		mrofBuildHip(cfg, &roofMB, &trimMB)
	case "shed":
		mrofBuildShed(cfg, &roofMB, &trimMB)
	case "pagoda":
		mrofBuildPagoda(cfg, &roofMB, &trimMB)
	case "dome":
		mrofBuildDome(cfg, &roofMB, &trimMB)
	}

	roofMat := scenemodel.Material{
		Name: "roof",
		BaseColor: math3d.Vec4{
			X: float32(cfg.color[0]),
			Y: float32(cfg.color[1]),
			Z: float32(cfg.color[2]),
			W: 1.0,
		},
		Roughness: 0.78,
		Metallic:  0.0,
	}

	parts := make([]scenemodel.Part, 0, 2)
	parts = append(parts, scenemodel.Part{
		Mesh:       roofMB.ToMesh(),
		MeshID:     0,
		MaterialID: 0,
		Material:   roofMat,
	})

	if cfg.trim && len(trimMB.indices) > 0 {
		trimMat := scenemodel.Material{
			Name: "trim",
			BaseColor: math3d.Vec4{
				X: float32(cfg.trimColor[0]),
				Y: float32(cfg.trimColor[1]),
				Z: float32(cfg.trimColor[2]),
				W: 1.0,
			},
			Roughness: 0.72,
			Metallic:  0.05,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       trimMB.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   trimMat,
		})
	}

	totalVerts := 0
	totalTris := 0
	var bMin, bMax [3]float64
	hasBounds := false
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		pMin, pMax, ok := mrofComputeBounds(p.Mesh.Positions)
		if !ok {
			continue
		}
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
	node := scene3d.NewNode("roof")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRoofReport{}, fmt.Errorf("gen mesh roof: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"roof": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "roof",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshRoofReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Overhang:  cfg.overhang,
		Trim:      cfg.trim,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mrofCleanVec3(bMin),
		BoundsMax: mrofCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRoofGLB generates a modular architectural roof mesh and writes it atomically to outPath.
func WriteMeshRoofGLB(outPath string, opts MeshRoofOptions) (MeshRoofReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRoofReport{}, errors.New("gen mesh roof: output path is required")
	}

	built, rep, err := BuildMeshRoof(opts)
	if err != nil {
		return MeshRoofReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRoofReport{}, fmt.Errorf("gen mesh roof: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRoofReport{}, fmt.Errorf("gen mesh roof: mkdir: %w", err)
	}
	if err := mrofWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRoofReport{}, fmt.Errorf("gen mesh roof: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style builders ---

// mrofBuildGable constructs a dual-pitched gable roof with overhang eaves,
// triangular gable end walls, and optional ridge cap beam and eave fascia trim.
func mrofBuildGable(cfg mrofNormalizedOpts, roof, trim *mrofMeshBuilder) {
	hw := cfg.width * 0.5
	hd := cfg.depth * 0.5
	ex := hw + cfg.overhang
	ez := hd + cfg.overhang
	h := cfg.height
	t := cfg.thickness
	uvs := cfg.uvScale

	slopeLen := math.Hypot(ex, h)
	depthLen := 2 * ez

	// Left roof slab: X from -ex (eave) to 0 (ridge).
	// Top face (+Y, -X normal)
	lTop0 := [3]float64{-ex, t, -ez}
	lTop1 := [3]float64{-ex, t, ez}
	lTop2 := [3]float64{0, h + t, ez}
	lTop3 := [3]float64{0, h + t, -ez}
	roof.AddQuadFlat(lTop0, lTop1, lTop2, lTop3,
		[2]float64{0, 0},
		[2]float64{depthLen * uvs, 0},
		[2]float64{depthLen * uvs, slopeLen * uvs},
		[2]float64{0, slopeLen * uvs},
	)
	// Bottom soffit (-Y, +X normal)
	lBot0 := [3]float64{-ex, 0, -ez}
	lBot1 := [3]float64{0, h, -ez}
	lBot2 := [3]float64{0, h, ez}
	lBot3 := [3]float64{-ex, 0, ez}
	roof.AddQuadFlat(lBot0, lBot1, lBot2, lBot3,
		[2]float64{0, 0},
		[2]float64{0, slopeLen * uvs},
		[2]float64{depthLen * uvs, slopeLen * uvs},
		[2]float64{depthLen * uvs, 0},
	)
	// Left eave vertical face (-X)
	roof.AddQuadFlat(
		[3]float64{-ex, 0, -ez}, [3]float64{-ex, 0, ez},
		[3]float64{-ex, t, ez}, [3]float64{-ex, t, -ez},
		[2]float64{0, 0}, [2]float64{depthLen * uvs, 0},
		[2]float64{depthLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Left front rake edge (+Z)
	roof.AddQuadFlat(
		[3]float64{-ex, 0, ez}, [3]float64{0, h, ez},
		[3]float64{0, h + t, ez}, [3]float64{-ex, t, ez},
		[2]float64{0, 0}, [2]float64{slopeLen * uvs, 0},
		[2]float64{slopeLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Left back rake edge (-Z)
	roof.AddQuadFlat(
		[3]float64{0, h, -ez}, [3]float64{-ex, 0, -ez},
		[3]float64{-ex, t, -ez}, [3]float64{0, h + t, -ez},
		[2]float64{0, 0}, [2]float64{slopeLen * uvs, 0},
		[2]float64{slopeLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)

	// Right roof slab: X from 0 (ridge) to +ex (eave).
	// Top face (+Y, +X normal)
	rTop0 := [3]float64{ex, t, ez}
	rTop1 := [3]float64{ex, t, -ez}
	rTop2 := [3]float64{0, h + t, -ez}
	rTop3 := [3]float64{0, h + t, ez}
	roof.AddQuadFlat(rTop0, rTop1, rTop2, rTop3,
		[2]float64{0, 0},
		[2]float64{depthLen * uvs, 0},
		[2]float64{depthLen * uvs, slopeLen * uvs},
		[2]float64{0, slopeLen * uvs},
	)
	// Bottom soffit (-Y, -X normal)
	rBot0 := [3]float64{ex, 0, ez}
	rBot1 := [3]float64{0, h, ez}
	rBot2 := [3]float64{0, h, -ez}
	rBot3 := [3]float64{ex, 0, -ez}
	roof.AddQuadFlat(rBot0, rBot1, rBot2, rBot3,
		[2]float64{0, 0},
		[2]float64{0, slopeLen * uvs},
		[2]float64{depthLen * uvs, slopeLen * uvs},
		[2]float64{depthLen * uvs, 0},
	)
	// Right eave vertical face (+X)
	roof.AddQuadFlat(
		[3]float64{ex, 0, ez}, [3]float64{ex, 0, -ez},
		[3]float64{ex, t, -ez}, [3]float64{ex, t, ez},
		[2]float64{0, 0}, [2]float64{depthLen * uvs, 0},
		[2]float64{depthLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Right front rake edge (+Z)
	roof.AddQuadFlat(
		[3]float64{0, h, ez}, [3]float64{ex, 0, ez},
		[3]float64{ex, t, ez}, [3]float64{0, h + t, ez},
		[2]float64{0, 0}, [2]float64{slopeLen * uvs, 0},
		[2]float64{slopeLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Right back rake edge (-Z)
	roof.AddQuadFlat(
		[3]float64{ex, 0, -ez}, [3]float64{0, h, -ez},
		[3]float64{0, h + t, -ez}, [3]float64{ex, t, -ez},
		[2]float64{0, 0}, [2]float64{slopeLen * uvs, 0},
		[2]float64{slopeLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)

	// Triangular gable end walls prism spanning building footprint X in [-hw, +hw], Z in [-hd, +hd].
	// Front gable triangle (+Z)
	roof.AddTriFlat(
		[3]float64{-hw, 0, hd}, [3]float64{hw, 0, hd}, [3]float64{0, h, hd},
		[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0}, [2]float64{hw * uvs, h * uvs},
	)
	// Back gable triangle (-Z)
	roof.AddTriFlat(
		[3]float64{hw, 0, -hd}, [3]float64{-hw, 0, -hd}, [3]float64{0, h, -hd},
		[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0}, [2]float64{hw * uvs, h * uvs},
	)
	// Bottom cap of gable prism (-Y)
	roof.AddQuadFlat(
		[3]float64{-hw, 0, -hd}, [3]float64{hw, 0, -hd},
		[3]float64{hw, 0, hd}, [3]float64{-hw, 0, hd},
		[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0},
		[2]float64{cfg.width * uvs, cfg.depth * uvs}, [2]float64{0, cfg.depth * uvs},
	)
	// Sloped closure sides of gable prism (tucked beneath roof slabs)
	gSlopeLen := math.Hypot(hw, h)
	roof.AddQuadFlat(
		[3]float64{-hw, 0, -hd}, [3]float64{-hw, 0, hd},
		[3]float64{0, h, hd}, [3]float64{0, h, -hd},
		[2]float64{0, 0}, [2]float64{cfg.depth * uvs, 0},
		[2]float64{cfg.depth * uvs, gSlopeLen * uvs}, [2]float64{0, gSlopeLen * uvs},
	)
	roof.AddQuadFlat(
		[3]float64{hw, 0, hd}, [3]float64{hw, 0, -hd},
		[3]float64{0, h, -hd}, [3]float64{0, h, hd},
		[2]float64{0, 0}, [2]float64{cfg.depth * uvs, 0},
		[2]float64{cfg.depth * uvs, gSlopeLen * uvs}, [2]float64{0, gSlopeLen * uvs},
	)

	if cfg.trim {
		// Ridge cap beam along Z.
		ridgeHalfW := math.Max(t*0.6, 0.05)
		trim.AddBox(-ridgeHalfW, ridgeHalfW, h+t*0.5, h+t*1.6, -ez, ez, uvs)

		// Left & right eave fascia boards.
		fasciaW := math.Max(t*0.35, 0.03)
		trim.AddBox(-ex-fasciaW*0.25, -ex+fasciaW*0.75, 0, t*1.05, -ez, ez, uvs)
		trim.AddBox(ex-fasciaW*0.75, ex+fasciaW*0.25, 0, t*1.05, -ez, ez, uvs)
	}
}

// mrofBuildHip constructs a 4-sloped hipped roof meeting at a top ridge
// (or pyramid peak when Width == Depth).
func mrofBuildHip(cfg mrofNormalizedOpts, roof, trim *mrofMeshBuilder) {
	ex := cfg.width*0.5 + cfg.overhang
	ez := cfg.depth*0.5 + cfg.overhang
	h := cfg.height
	t := cfg.thickness
	uvs := cfg.uvScale

	// Outer eave corners at Y = 0 and Y = t.
	b0 := [3]float64{-ex, 0, -ez}
	b1 := [3]float64{ex, 0, -ez}
	b2 := [3]float64{ex, 0, ez}
	b3 := [3]float64{-ex, 0, ez}

	e0 := [3]float64{-ex, t, -ez}
	e1 := [3]float64{ex, t, -ez}
	e2 := [3]float64{ex, t, ez}
	e3 := [3]float64{-ex, t, ez}

	// Bottom soffit cap (-Y)
	roof.AddQuadFlat(b0, b1, b2, b3,
		[2]float64{0, 0},
		[2]float64{2 * ex * uvs, 0},
		[2]float64{2 * ex * uvs, 2 * ez * uvs},
		[2]float64{0, 2 * ez * uvs},
	)

	// 4 vertical eave fascia sides.
	roof.AddQuadFlat(b1, b0, e0, e1, [2]float64{0, 0}, [2]float64{2 * ex * uvs, 0}, [2]float64{2 * ex * uvs, t * uvs}, [2]float64{0, t * uvs})
	roof.AddQuadFlat(b2, b1, e1, e2, [2]float64{0, 0}, [2]float64{2 * ez * uvs, 0}, [2]float64{2 * ez * uvs, t * uvs}, [2]float64{0, t * uvs})
	roof.AddQuadFlat(b3, b2, e2, e3, [2]float64{0, 0}, [2]float64{2 * ex * uvs, 0}, [2]float64{2 * ex * uvs, t * uvs}, [2]float64{0, t * uvs})
	roof.AddQuadFlat(b0, b3, e3, e0, [2]float64{0, 0}, [2]float64{2 * ez * uvs, 0}, [2]float64{2 * ez * uvs, t * uvs}, [2]float64{0, t * uvs})

	diff := math.Abs(ex - ez)
	ridgeHalfW := math.Max(t*0.55, 0.05)

	if diff < 1e-6 {
		// Square pyramid hip roof meeting at apex.
		apex := [3]float64{0, h + t, 0}
		slopeLen := math.Hypot(ex, h)
		roof.AddTriFlat(e1, e0, apex, [2]float64{0, 0}, [2]float64{2 * ex * uvs, 0}, [2]float64{ex * uvs, slopeLen * uvs})
		roof.AddTriFlat(e2, e1, apex, [2]float64{0, 0}, [2]float64{2 * ez * uvs, 0}, [2]float64{ez * uvs, slopeLen * uvs})
		roof.AddTriFlat(e3, e2, apex, [2]float64{0, 0}, [2]float64{2 * ex * uvs, 0}, [2]float64{ex * uvs, slopeLen * uvs})
		roof.AddTriFlat(e0, e3, apex, [2]float64{0, 0}, [2]float64{2 * ez * uvs, 0}, [2]float64{ez * uvs, slopeLen * uvs})

		if cfg.trim {
			trim.AddBox(-ridgeHalfW, ridgeHalfW, h+t*0.5, h+t*1.6, -ridgeHalfW, ridgeHalfW, uvs)
		}
	} else if ex > ez {
		// Ridge runs along X from -rx to +rx.
		rx := ex - ez
		rL := [3]float64{-rx, h + t, 0}
		rR := [3]float64{rx, h + t, 0}
		slopeLen := math.Hypot(ez, h)

		// Back trapezoid (-Z)
		roof.AddQuadFlat(e1, e0, rL, rR,
			[2]float64{0, 0}, [2]float64{2 * ex * uvs, 0},
			[2]float64{(ex + rx) * uvs, slopeLen * uvs}, [2]float64{(ex - rx) * uvs, slopeLen * uvs},
		)
		// Front trapezoid (+Z)
		roof.AddQuadFlat(e3, e2, rR, rL,
			[2]float64{0, 0}, [2]float64{2 * ex * uvs, 0},
			[2]float64{(ex + rx) * uvs, slopeLen * uvs}, [2]float64{(ex - rx) * uvs, slopeLen * uvs},
		)
		// Right hip triangle (+X)
		roof.AddTriFlat(e2, e1, rR,
			[2]float64{0, 0}, [2]float64{2 * ez * uvs, 0}, [2]float64{ez * uvs, slopeLen * uvs},
		)
		// Left hip triangle (-X)
		roof.AddTriFlat(e0, e3, rL,
			[2]float64{0, 0}, [2]float64{2 * ez * uvs, 0}, [2]float64{ez * uvs, slopeLen * uvs},
		)

		if cfg.trim {
			trim.AddBox(-rx-ridgeHalfW*0.5, rx+ridgeHalfW*0.5, h+t*0.5, h+t*1.6, -ridgeHalfW, ridgeHalfW, uvs)
		}
	} else {
		// Ridge runs along Z from -rz to +rz.
		rz := ez - ex
		rB := [3]float64{0, h + t, -rz}
		rF := [3]float64{0, h + t, rz}
		slopeLen := math.Hypot(ex, h)

		// Left trapezoid (-X)
		roof.AddQuadFlat(e0, e3, rF, rB,
			[2]float64{0, 0}, [2]float64{2 * ez * uvs, 0},
			[2]float64{(ez + rz) * uvs, slopeLen * uvs}, [2]float64{(ez - rz) * uvs, slopeLen * uvs},
		)
		// Right trapezoid (+X)
		roof.AddQuadFlat(e2, e1, rB, rF,
			[2]float64{0, 0}, [2]float64{2 * ez * uvs, 0},
			[2]float64{(ez + rz) * uvs, slopeLen * uvs}, [2]float64{(ez - rz) * uvs, slopeLen * uvs},
		)
		// Back hip triangle (-Z)
		roof.AddTriFlat(e1, e0, rB,
			[2]float64{0, 0}, [2]float64{2 * ex * uvs, 0}, [2]float64{ex * uvs, slopeLen * uvs},
		)
		// Front hip triangle (+Z)
		roof.AddTriFlat(e3, e2, rF,
			[2]float64{0, 0}, [2]float64{2 * ex * uvs, 0}, [2]float64{ex * uvs, slopeLen * uvs},
		)

		if cfg.trim {
			trim.AddBox(-ridgeHalfW, ridgeHalfW, h+t*0.5, h+t*1.6, -rz-ridgeHalfW*0.5, rz+ridgeHalfW*0.5, uvs)
		}
	}

	if cfg.trim {
		// Perimeter eave fascia trim bars.
		fw := math.Max(t*0.3, 0.03)
		trim.AddBox(-ex-fw*0.25, ex+fw*0.25, 0, t*1.05, -ez-fw*0.25, -ez+fw*0.75, uvs)
		trim.AddBox(-ex-fw*0.25, ex+fw*0.25, 0, t*1.05, ez-fw*0.75, ez+fw*0.25, uvs)
		trim.AddBox(-ex-fw*0.25, -ex+fw*0.75, 0, t*1.05, -ez, ez, uvs)
		trim.AddBox(ex-fw*0.75, ex+fw*0.25, 0, t*1.05, -ez, ez, uvs)
	}
}

// mrofBuildShed constructs a single-slope mono-pitch roof sloping cleanly from
// Y = 0 at +Z to Y = Height at -Z with overhang on all sides.
func mrofBuildShed(cfg mrofNormalizedOpts, roof, trim *mrofMeshBuilder) {
	hw := cfg.width * 0.5
	hd := cfg.depth * 0.5
	ex := hw + cfg.overhang
	ez := hd + cfg.overhang
	h := cfg.height
	t := cfg.thickness
	uvs := cfg.uvScale

	widthLen := 2 * ex
	slopeLen := math.Hypot(2*ez, h)

	// Slab bottom vertices.
	bFL := [3]float64{-ex, 0, ez}
	bFR := [3]float64{ex, 0, ez}
	bBR := [3]float64{ex, h, -ez}
	bBL := [3]float64{-ex, h, -ez}

	// Slab top vertices.
	tFL := [3]float64{-ex, t, ez}
	tFR := [3]float64{ex, t, ez}
	tBR := [3]float64{ex, h + t, -ez}
	tBL := [3]float64{-ex, h + t, -ez}

	// Top sloped surface (+Y, +Z normal)
	roof.AddQuadFlat(tFL, tFR, tBR, tBL,
		[2]float64{0, 0},
		[2]float64{widthLen * uvs, 0},
		[2]float64{widthLen * uvs, slopeLen * uvs},
		[2]float64{0, slopeLen * uvs},
	)
	// Bottom soffit (-Y, -Z normal)
	roof.AddQuadFlat(bBL, bBR, bFR, bFL,
		[2]float64{0, 0},
		[2]float64{widthLen * uvs, 0},
		[2]float64{widthLen * uvs, slopeLen * uvs},
		[2]float64{0, slopeLen * uvs},
	)
	// Front low-eave vertical face (+Z)
	roof.AddQuadFlat(bFL, bFR, tFR, tFL,
		[2]float64{0, 0}, [2]float64{widthLen * uvs, 0},
		[2]float64{widthLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Back high-eave vertical face (-Z)
	roof.AddQuadFlat(bBR, bBL, tBL, tBR,
		[2]float64{0, 0}, [2]float64{widthLen * uvs, 0},
		[2]float64{widthLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Right rake face (+X)
	roof.AddQuadFlat(bFR, bBR, tBR, tFR,
		[2]float64{0, 0}, [2]float64{slopeLen * uvs, 0},
		[2]float64{slopeLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)
	// Left rake face (-X)
	roof.AddQuadFlat(bBL, bFL, tFL, tBL,
		[2]float64{0, 0}, [2]float64{slopeLen * uvs, 0},
		[2]float64{slopeLen * uvs, t * uvs}, [2]float64{0, t * uvs},
	)

	// Grounded wedge support wall under the building footprint X in [-hw, +hw], Z in [-hd, +hd].
	yFront := h * (ez - hd) / (2 * ez)
	yBack := h * (ez + hd) / (2 * ez)
	// Bottom cap (-Y)
	roof.AddQuadFlat(
		[3]float64{-hw, 0, -hd}, [3]float64{hw, 0, -hd},
		[3]float64{hw, 0, hd}, [3]float64{-hw, 0, hd},
		[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0},
		[2]float64{cfg.width * uvs, cfg.depth * uvs}, [2]float64{0, cfg.depth * uvs},
	)
	// Back wall (-Z)
	roof.AddQuadFlat(
		[3]float64{hw, 0, -hd}, [3]float64{-hw, 0, -hd},
		[3]float64{-hw, yBack, -hd}, [3]float64{hw, yBack, -hd},
		[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0},
		[2]float64{cfg.width * uvs, yBack * uvs}, [2]float64{0, yBack * uvs},
	)
	// Front wall (+Z) when overhang > 0 lifts the slab above Y=0 at +hd
	if yFront > 1e-6 {
		roof.AddQuadFlat(
			[3]float64{-hw, 0, hd}, [3]float64{hw, 0, hd},
			[3]float64{hw, yFront, hd}, [3]float64{-hw, yFront, hd},
			[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0},
			[2]float64{cfg.width * uvs, yFront * uvs}, [2]float64{0, yFront * uvs},
		)
	}
	// Right wedge side (+X)
	if yFront > 1e-6 {
		roof.AddQuadFlat(
			[3]float64{hw, 0, hd}, [3]float64{hw, 0, -hd},
			[3]float64{hw, yBack, -hd}, [3]float64{hw, yFront, hd},
			[2]float64{0, 0}, [2]float64{cfg.depth * uvs, 0},
			[2]float64{cfg.depth * uvs, yBack * uvs}, [2]float64{0, yFront * uvs},
		)
		// Left wedge side (-X)
		roof.AddQuadFlat(
			[3]float64{-hw, 0, -hd}, [3]float64{-hw, 0, hd},
			[3]float64{-hw, yFront, hd}, [3]float64{-hw, yBack, -hd},
			[2]float64{0, 0}, [2]float64{cfg.depth * uvs, 0},
			[2]float64{cfg.depth * uvs, yFront * uvs}, [2]float64{0, yBack * uvs},
		)
	} else {
		roof.AddTriFlat(
			[3]float64{hw, 0, hd}, [3]float64{hw, 0, -hd}, [3]float64{hw, yBack, -hd},
			[2]float64{0, 0}, [2]float64{cfg.depth * uvs, 0}, [2]float64{cfg.depth * uvs, yBack * uvs},
		)
		roof.AddTriFlat(
			[3]float64{-hw, 0, -hd}, [3]float64{-hw, 0, hd}, [3]float64{-hw, yBack, -hd},
			[2]float64{0, 0}, [2]float64{cfg.depth * uvs, 0}, [2]float64{0, yBack * uvs},
		)
	}
	// Sloped top of wedge (flush beneath slab)
	wSlopeLen := math.Hypot(cfg.depth, yBack-yFront)
	roof.AddQuadFlat(
		[3]float64{-hw, yFront, hd}, [3]float64{hw, yFront, hd},
		[3]float64{hw, yBack, -hd}, [3]float64{-hw, yBack, -hd},
		[2]float64{0, 0}, [2]float64{cfg.width * uvs, 0},
		[2]float64{cfg.width * uvs, wSlopeLen * uvs}, [2]float64{0, wSlopeLen * uvs},
	)

	if cfg.trim {
		fw := math.Max(t*0.35, 0.03)
		// High-eave drip/header beam along -Z.
		trim.AddBox(-ex, ex, h, h+t*1.4, -ez-fw*0.25, -ez+fw*0.75, uvs)
		// Low-eave fascia strip along +Z.
		trim.AddBox(-ex, ex, 0, t*1.05, ez-fw*0.75, ez+fw*0.25, uvs)
	}
}

// mrofBuildPagoda constructs a concave sweeping East-Asian pagoda roof with
// upturned corners and optional ridge beam and footprint plinth trim.
func mrofBuildPagoda(cfg mrofNormalizedOpts, roof, trim *mrofMeshBuilder) {
	hw := cfg.width * 0.5
	hd := cfg.depth * 0.5
	ex := hw + cfg.overhang
	ez := hd + cfg.overhang
	h := cfg.height
	t := cfg.thickness
	uvs := cfg.uvScale

	var rx, rz float64
	if ex > ez {
		rx = ex - ez
	} else if ez > ex {
		rz = ez - ex
	}

	slopeSegs := mrofPagodaSlopeSegs
	edgeSegs := mrofPagodaEdgeSegs
	ringPts := 4 * edgeSegs

	// Build concentric rings from ridge (i=0, s=0) to outer eave (i=slopeSegs, s=1).
	// Points around each ring are ordered clockwise when viewed from +Y:
	// Side 0 (-Z back): (-hx -> +hx, -hz)
	// Side 1 (+X right): (+hx, -hz -> +hz)
	// Side 2 (+Z front): (+hx -> -hx, +hz)
	// Side 3 (-X left): (-hx, +hz -> -hz)
	topRings := make([][][3]float64, slopeSegs+1)
	botRings := make([][][3]float64, slopeSegs+1)
	slopeDist := make([]float64, slopeSegs+1)

	for i := 0; i <= slopeSegs; i++ {
		s := float64(i) / float64(slopeSegs)
		hx := rx + s*(ex-rx)
		hz := rz + s*(ez-rz)
		yCurve := h * (1.0 - s) * (1.0 - s)

		topRing := make([][3]float64, ringPts)
		botRing := make([][3]float64, ringPts)

		for side := 0; side < 4; side++ {
			for j := 0; j < edgeSegs; j++ {
				frac := float64(j) / float64(edgeSegs)
				u := -1.0 + 2.0*frac // -1 at start corner, 0 at mid-edge, +1 at end corner
				var x, z float64
				switch side {
				case 0: // -Z edge: -hx to +hx
					x = u * hx
					z = -hz
				case 1: // +X edge: -hz to +hz
					x = hx
					z = u * hz
				case 2: // +Z edge: +hx to -hx
					x = -u * hx
					z = hz
				case 3: // -X edge: +hz to -hz
					x = -hx
					z = -u * hz
				}
				lift := 0.14 * h * s * s * u * u
				yBot := yCurve + lift
				idx := side*edgeSegs + j
				botRing[idx] = [3]float64{x, yBot, z}
				topRing[idx] = [3]float64{x, yBot + t, z}
			}
		}

		topRings[i] = topRing
		botRings[i] = botRing

		if i > 0 {
			// Measure mid-edge arc distance for clean shingle V coordinates.
			midIdx := edgeSegs / 2
			pPrev := topRings[i-1][midIdx]
			pCurr := topRings[i][midIdx]
			slopeDist[i] = slopeDist[i-1] + mrofDist3(pPrev, pCurr)
		}
	}

	// Emit top curved roof surface and bottom soffit surface.
	for i := 0; i < slopeSegs; i++ {
		v0 := slopeDist[i] * uvs
		v1 := slopeDist[i+1] * uvs
		for side := 0; side < 4; side++ {
			var sideLen float64
			if side%2 == 0 {
				sideLen = 2 * ex
			} else {
				sideLen = 2 * ez
			}
			for j := 0; j < edgeSegs; j++ {
				k0 := side*edgeSegs + j
				k1 := (k0 + 1) % ringPts
				u0 := (float64(j) / float64(edgeSegs)) * sideLen * uvs
				u1 := (float64(j+1) / float64(edgeSegs)) * sideLen * uvs

				// Top surface (outward +Y)
				t00 := topRings[i][k0]
				t01 := topRings[i][k1]
				t11 := topRings[i+1][k1]
				t10 := topRings[i+1][k0]
				roof.addQuadOrTriSafe(t11, t10, t00, t01,
					[2]float64{u1, v1}, [2]float64{u0, v1},
					[2]float64{u0, v0}, [2]float64{u1, v0},
				)

				// Bottom soffit surface (outward -Y)
				b00 := botRings[i][k0]
				b01 := botRings[i][k1]
				b11 := botRings[i+1][k1]
				b10 := botRings[i+1][k0]
				roof.addQuadOrTriSafe(b01, b00, b10, b11,
					[2]float64{u1, v0}, [2]float64{u0, v0},
					[2]float64{u0, v1}, [2]float64{u1, v1},
				)
			}
		}
	}

	// Outer eave rim connecting bottom ring to top ring at s = 1.
	lastBot := botRings[slopeSegs]
	lastTop := topRings[slopeSegs]
	for k := 0; k < ringPts; k++ {
		kNext := (k + 1) % ringPts
		segLen := mrofDist3(lastBot[k], lastBot[kNext])
		roof.AddQuadFlat(
			lastBot[kNext], lastBot[k], lastTop[k], lastTop[kNext],
			[2]float64{0, 0}, [2]float64{segLen * uvs, 0},
			[2]float64{segLen * uvs, t * uvs}, [2]float64{0, t * uvs},
		)
	}

	if cfg.trim {
		ridgeHalfW := math.Max(t*0.6, 0.05)
		capH := h + t*1.8
		if rx > 1e-6 {
			trim.AddBox(-rx-ridgeHalfW, rx+ridgeHalfW, h+t*0.5, capH, -ridgeHalfW, ridgeHalfW, uvs)
			// Upturned ridge end ornaments.
			trim.AddBox(-rx-ridgeHalfW*1.6, -rx-ridgeHalfW*0.3, h+t, capH+t*0.8, -ridgeHalfW*0.9, ridgeHalfW*0.9, uvs)
			trim.AddBox(rx+ridgeHalfW*0.3, rx+ridgeHalfW*1.6, h+t, capH+t*0.8, -ridgeHalfW*0.9, ridgeHalfW*0.9, uvs)
		} else if rz > 1e-6 {
			trim.AddBox(-ridgeHalfW, ridgeHalfW, h+t*0.5, capH, -rz-ridgeHalfW, rz+ridgeHalfW, uvs)
			trim.AddBox(-ridgeHalfW*0.9, ridgeHalfW*0.9, h+t, capH+t*0.8, -rz-ridgeHalfW*1.6, -rz-ridgeHalfW*0.3, uvs)
			trim.AddBox(-ridgeHalfW*0.9, ridgeHalfW*0.9, h+t, capH+t*0.8, rz+ridgeHalfW*0.3, rz+ridgeHalfW*1.6, uvs)
		} else {
			// Square pagoda finial cap at apex.
			trim.AddBox(-ridgeHalfW, ridgeHalfW, h+t*0.5, capH+t*0.8, -ridgeHalfW, ridgeHalfW, uvs)
		}
		// Grounded plinth collar inside footprint at Y = 0..t.
		trim.AddBox(-hw, hw, 0, t, -hd, hd, uvs)
	}
}

// mrofBuildDome constructs a smooth hemispherical/onion temple dome (Sides=24, Rings=12)
// resting on a circular/elliptical drum plinth with an eave cornice overhang.
func mrofBuildDome(cfg mrofNormalizedOpts, roof, trim *mrofMeshBuilder) {
	rx := cfg.width * 0.5
	rz := cfg.depth * 0.5
	ex := rx + cfg.overhang
	ez := rz + cfg.overhang
	h := cfg.height
	t := cfg.thickness
	uvs := cfg.uvScale

	sides := mrofDomeSides
	rings := mrofDomeRings

	drumH := math.Min(h*0.2, h*0.5)
	domeH := h - drumH
	corniceBot := math.Max(0, drumH-t*0.5)
	corniceTop := math.Min(h, corniceBot+t)

	// Circular/elliptical drum plinth (Y in [0, drumH]) in roof material.
	mrofAddEllipticalCylinder(roof, rx, rz, 0, drumH, sides, uvs, true, false)

	// Eave overhang cornice ring (Y in [corniceBot, corniceTop], radius (ex, ez)).
	// Placed in trim material when Trim=true, otherwise in roof material so overhang always expands footprint.
	corniceTarget := roof
	if cfg.trim {
		corniceTarget = trim
	}
	mrofAddEllipticalCylinder(corniceTarget, ex, ez, corniceBot, corniceTop, sides, uvs, true, true)

	// Smooth dome shell from Y = drumH (phi=0) to Y = h (phi=pi/2) with smooth vertex normals.
	avgR := 0.5 * (rx + rz)
	circ := 2 * math.Pi * avgR
	arcLen := 0.5 * math.Pi * math.Sqrt(0.5*(avgR*avgR+domeH*domeH))

	baseIdx := uint32(len(roof.positions))
	for r := 0; r <= rings; r++ {
		vFrac := float64(r) / float64(rings)
		phi := vFrac * (math.Pi * 0.5)
		cosPhi := math.Cos(phi)
		sinPhi := math.Sin(phi)
		y := drumH + domeH*sinPhi

		for s := 0; s <= sides; s++ {
			uFrac := float64(s) / float64(sides)
			theta := uFrac * (2 * math.Pi)
			cosT := math.Cos(theta)
			sinT := math.Sin(theta)

			x := rx * cosPhi * cosT
			z := rz * cosPhi * sinT

			// Outward normal on ellipsoid (x/rx)^2 + (z/rz)^2 + ((y-drumH)/domeH)^2 = 1.
			nx, ny, nz := mrofNormalize3(cosPhi*cosT/rx, sinPhi/domeH, cosPhi*sinT/rz)

			roof.positions = append(roof.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			roof.normals = append(roof.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			roof.uvs = append(roof.uvs, math3d.Vec2{
				X: float32(uFrac * circ * uvs),
				Y: float32(vFrac * arcLen * uvs),
			})
		}
	}

	stride := uint32(sides + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sides; s++ {
			i00 := baseIdx + uint32(r)*stride + uint32(s)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			// CCW outward winding (+X at theta=0, +Z at theta=pi/2, +Y up):
			// Moving from s to s+1 increases theta (CW from +Y), so outward CCW is (i00, i01, i10) and (i10, i01, i11).
			if r < rings-1 {
				roof.indices = append(roof.indices, i00, i01, i10, i10, i01, i11)
			} else {
				// Top cap ring converging to apex.
				roof.indices = append(roof.indices, i00, i01, i10)
			}
		}
	}

	if cfg.trim {
		// Base drum collar ring at Y in [0, min(t, drumH)] and apex finial cap.
		collarH := math.Min(t, drumH)
		if collarH > 1e-6 {
			collarPad := math.Max(t*0.25, 0.02)
			mrofAddEllipticalCylinder(trim, rx+collarPad, rz+collarPad, 0, collarH, sides, uvs, true, true)
		}
		finialR := math.Max(math.Min(rx, rz)*0.08, t*0.5)
		mrofAddEllipticalCylinder(trim, finialR, finialR, h-t*0.2, h+t*1.4, 12, uvs, false, true)
	}
}

// mrofAddEllipticalCylinder emits a watertight elliptical cylinder with smooth side normals
// and flat optional bottom/top caps.
func mrofAddEllipticalCylinder(mb *mrofMeshBuilder, rx, rz, y0, y1 float64, sides int, uvs float64, capBottom, capTop bool) {
	if y1 <= y0 || rx <= 0 || rz <= 0 || sides < 3 {
		return
	}
	avgR := 0.5 * (rx + rz)
	circ := 2 * math.Pi * avgR
	height := y1 - y0

	base := uint32(len(mb.positions))
	for s := 0; s <= sides; s++ {
		uFrac := float64(s) / float64(sides)
		theta := uFrac * (2 * math.Pi)
		cosT := math.Cos(theta)
		sinT := math.Sin(theta)
		x := rx * cosT
		z := rz * sinT
		nx, ny, nz := mrofNormalize3(cosT/rx, 0, sinT/rz)

		mb.positions = append(mb.positions,
			math3d.Vec3{X: float32(x), Y: float32(y0), Z: float32(z)},
			math3d.Vec3{X: float32(x), Y: float32(y1), Z: float32(z)},
		)
		mb.normals = append(mb.normals,
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
		)
		mb.uvs = append(mb.uvs,
			math3d.Vec2{X: float32(uFrac * circ * uvs), Y: 0},
			math3d.Vec2{X: float32(uFrac * circ * uvs), Y: float32(height * uvs)},
		)
	}
	for s := 0; s < sides; s++ {
		b0 := base + uint32(s*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		mb.indices = append(mb.indices, b0, t0, b1, b1, t0, t1)
	}

	if capBottom {
		centerIdx := uint32(len(mb.positions))
		mb.positions = append(mb.positions, math3d.Vec3{X: 0, Y: float32(y0), Z: 0})
		mb.normals = append(mb.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		mb.uvs = append(mb.uvs, math3d.Vec2{X: float32(rx * uvs), Y: float32(rz * uvs)})
		ringBase := uint32(len(mb.positions))
		for s := 0; s < sides; s++ {
			theta := float64(s) / float64(sides) * (2 * math.Pi)
			x := rx * math.Cos(theta)
			z := rz * math.Sin(theta)
			mb.positions = append(mb.positions, math3d.Vec3{X: float32(x), Y: float32(y0), Z: float32(z)})
			mb.normals = append(mb.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			mb.uvs = append(mb.uvs, math3d.Vec2{X: float32((x + rx) * uvs), Y: float32((z + rz) * uvs)})
		}
		for s := 0; s < sides; s++ {
			i0 := ringBase + uint32(s)
			i1 := ringBase + uint32((s+1)%sides)
			mb.indices = append(mb.indices, centerIdx, i0, i1)
		}
	}

	if capTop {
		centerIdx := uint32(len(mb.positions))
		mb.positions = append(mb.positions, math3d.Vec3{X: 0, Y: float32(y1), Z: 0})
		mb.normals = append(mb.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		mb.uvs = append(mb.uvs, math3d.Vec2{X: float32(rx * uvs), Y: float32(rz * uvs)})
		ringBase := uint32(len(mb.positions))
		for s := 0; s < sides; s++ {
			theta := float64(s) / float64(sides) * (2 * math.Pi)
			x := rx * math.Cos(theta)
			z := rz * math.Sin(theta)
			mb.positions = append(mb.positions, math3d.Vec3{X: float32(x), Y: float32(y1), Z: float32(z)})
			mb.normals = append(mb.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			mb.uvs = append(mb.uvs, math3d.Vec2{X: float32((x + rx) * uvs), Y: float32((z + rz) * uvs)})
		}
		for s := 0; s < sides; s++ {
			i0 := ringBase + uint32(s)
			i1 := ringBase + uint32((s+1)%sides)
			mb.indices = append(mb.indices, centerIdx, i1, i0)
		}
	}
}

// --- Mesh builder & math helpers ---

type mrofMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mrofMeshBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

func (b *mrofMeshBuilder) AddTriFlat(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	nx, ny, nz := mrofFaceNormal(p0, p1, p2)
	base := uint32(len(b.positions))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	b.positions = append(b.positions, mrofVec3(p0), mrofVec3(p1), mrofVec3(p2))
	b.normals = append(b.normals, n, n, n)
	b.uvs = append(b.uvs, mrofVec2(uv0), mrofVec2(uv1), mrofVec2(uv2))
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mrofMeshBuilder) AddQuadFlat(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	nx, ny, nz := mrofQuadNormal(p0, p1, p2, p3)
	base := uint32(len(b.positions))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	b.positions = append(b.positions, mrofVec3(p0), mrofVec3(p1), mrofVec3(p2), mrofVec3(p3))
	b.normals = append(b.normals, n, n, n, n)
	b.uvs = append(b.uvs, mrofVec2(uv0), mrofVec2(uv1), mrofVec2(uv2), mrofVec2(uv3))
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

// addQuadOrTriSafe emits a flat quad or skips degenerate collapsed edges (e.g. pagoda apex).
func (b *mrofMeshBuilder) addQuadOrTriSafe(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	a1 := mrofTriArea2(p0, p1, p2)
	a2 := mrofTriArea2(p0, p2, p3)
	if a1 > 1e-12 && a2 > 1e-12 {
		b.AddQuadFlat(p0, p1, p2, p3, uv0, uv1, uv2, uv3)
		return
	}
	if a1 > 1e-12 {
		b.AddTriFlat(p0, p1, p2, uv0, uv1, uv2)
	}
	if a2 > 1e-12 {
		b.AddTriFlat(p0, p2, p3, uv0, uv2, uv3)
	}
}

func (b *mrofMeshBuilder) AddBox(minX, maxX, minY, maxY, minZ, maxZ, uvs float64) {
	dx := maxX - minX
	dy := maxY - minY
	dz := maxZ - minZ
	if dx <= 0 || dy <= 0 || dz <= 0 {
		return
	}
	// Top (+Y)
	b.AddQuadFlat(
		[3]float64{minX, maxY, minZ}, [3]float64{minX, maxY, maxZ},
		[3]float64{maxX, maxY, maxZ}, [3]float64{maxX, maxY, minZ},
		[2]float64{0, 0}, [2]float64{0, dz * uvs}, [2]float64{dx * uvs, dz * uvs}, [2]float64{dx * uvs, 0},
	)
	// Bottom (-Y)
	b.AddQuadFlat(
		[3]float64{minX, minY, minZ}, [3]float64{maxX, minY, minZ},
		[3]float64{maxX, minY, maxZ}, [3]float64{minX, minY, maxZ},
		[2]float64{0, 0}, [2]float64{dx * uvs, 0}, [2]float64{dx * uvs, dz * uvs}, [2]float64{0, dz * uvs},
	)
	// Front (+Z)
	b.AddQuadFlat(
		[3]float64{minX, minY, maxZ}, [3]float64{maxX, minY, maxZ},
		[3]float64{maxX, maxY, maxZ}, [3]float64{minX, maxY, maxZ},
		[2]float64{0, 0}, [2]float64{dx * uvs, 0}, [2]float64{dx * uvs, dy * uvs}, [2]float64{0, dy * uvs},
	)
	// Back (-Z)
	b.AddQuadFlat(
		[3]float64{maxX, minY, minZ}, [3]float64{minX, minY, minZ},
		[3]float64{minX, maxY, minZ}, [3]float64{maxX, maxY, minZ},
		[2]float64{0, 0}, [2]float64{dx * uvs, 0}, [2]float64{dx * uvs, dy * uvs}, [2]float64{0, dy * uvs},
	)
	// Right (+X)
	b.AddQuadFlat(
		[3]float64{maxX, minY, maxZ}, [3]float64{maxX, minY, minZ},
		[3]float64{maxX, maxY, minZ}, [3]float64{maxX, maxY, maxZ},
		[2]float64{0, 0}, [2]float64{dz * uvs, 0}, [2]float64{dz * uvs, dy * uvs}, [2]float64{0, dy * uvs},
	)
	// Left (-X)
	b.AddQuadFlat(
		[3]float64{minX, minY, minZ}, [3]float64{minX, minY, maxZ},
		[3]float64{minX, maxY, maxZ}, [3]float64{minX, maxY, minZ},
		[2]float64{0, 0}, [2]float64{dz * uvs, 0}, [2]float64{dz * uvs, dy * uvs}, [2]float64{0, dy * uvs},
	)
}

func mrofVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func mrofVec2(uv [2]float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])}
}

func mrofCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mrofSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mrofDist3(a, b [3]float64) float64 {
	d := mrofSub(a, b)
	return math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
}

func mrofTriArea2(p0, p1, p2 [3]float64) float64 {
	c := mrofCross(mrofSub(p1, p0), mrofSub(p2, p0))
	return c[0]*c[0] + c[1]*c[1] + c[2]*c[2]
}

func mrofFaceNormal(p0, p1, p2 [3]float64) (float64, float64, float64) {
	c := mrofCross(mrofSub(p1, p0), mrofSub(p2, p0))
	return mrofNormalize3(c[0], c[1], c[2])
}

func mrofQuadNormal(p0, p1, p2, p3 [3]float64) (float64, float64, float64) {
	c1 := mrofCross(mrofSub(p1, p0), mrofSub(p2, p0))
	c2 := mrofCross(mrofSub(p2, p0), mrofSub(p3, p0))
	return mrofNormalize3(c1[0]+c2[0], c1[1]+c2[1], c1[2]+c2[2])
}

func mrofNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mrofComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64, bool) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}, false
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
	return bMin, bMax, true
}

func mrofCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrofCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrofCleanZero(v[0]), mrofCleanZero(v[1]), mrofCleanZero(v[2])}
}

func mrofIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrofParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mrofSRGBToLinear(float64(r) / 255.0),
		mrofSRGBToLinear(float64(g) / 255.0),
		mrofSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrofSRGBToLinear(c float64) float64 {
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

func mrofWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshroof-*.tmp")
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
