package authormeshdam

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcrtDefaultStyle  = "crate"
	mcrtDefaultWidth  = 1.0
	mcrtDefaultHeight = 1.0
	mcrtDefaultDepth  = 1.0
	mcrtBarrelSides   = 16
	mcrtChestLidSegs  = 12
)

// MeshCrateOptions configures BuildMeshCrate and WriteMeshCrateGLB.
type MeshCrateOptions struct {
	Style     string
	Width     float64
	Height    float64
	Depth     float64
	Color     string
	TrimColor string
}

// DefaultMeshCrateOptions returns the default storage prop generator options.
func DefaultMeshCrateOptions() MeshCrateOptions {
	return MeshCrateOptions{
		Style:  mcrtDefaultStyle,
		Width:  mcrtDefaultWidth,
		Height: mcrtDefaultHeight,
		Depth:  mcrtDefaultDepth,
	}
}

// MeshCrateReport summarizes a BuildMeshCrate or WriteMeshCrateGLB run.
type MeshCrateReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Depth     float64    `json:"depth"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrtNormalizedOpts struct {
	style     string
	width     float64
	height    float64
	depth     float64
	bodyColor [3]float64
	trimColor [3]float64
}

type mcrtStylePalette struct {
	bodyHex       string
	bodyMetallic  float32
	bodyRoughness float32
	trimHex       string
	trimMetallic  float32
	trimRoughness float32
}

func mcrtPaletteForStyle(style string) mcrtStylePalette {
	switch style {
	case "barrel":
		return mcrtStylePalette{
			bodyHex:       "#7a4f2c",
			bodyMetallic:  0.0,
			bodyRoughness: 0.80,
			trimHex:       "#3a3e44",
			trimMetallic:  0.85,
			trimRoughness: 0.40,
		}
	case "chest":
		return mcrtStylePalette{
			bodyHex:       "#6e4226",
			bodyMetallic:  0.0,
			bodyRoughness: 0.76,
			trimHex:       "#c49a3a",
			trimMetallic:  0.85,
			trimRoughness: 0.32,
		}
	case "pallet":
		return mcrtStylePalette{
			bodyHex:       "#c8a472",
			bodyMetallic:  0.0,
			bodyRoughness: 0.88,
			trimHex:       "#9b784c",
			trimMetallic:  0.0,
			trimRoughness: 0.90,
		}
	case "scifi":
		return mcrtStylePalette{
			bodyHex:       "#4a5562",
			bodyMetallic:  0.55,
			bodyRoughness: 0.42,
			trimHex:       "#232830",
			trimMetallic:  0.75,
			trimRoughness: 0.35,
		}
	default: // crate
		return mcrtStylePalette{
			bodyHex:       "#b88958",
			bodyMetallic:  0.0,
			bodyRoughness: 0.82,
			trimHex:       "#8c5e34",
			trimMetallic:  0.0,
			trimRoughness: 0.78,
		}
	}
}

func mcrtNormalizeOptions(opts MeshCrateOptions) (mcrtNormalizedOpts, mcrtStylePalette, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrtDefaultStyle
	}
	switch style {
	case "crate", "barrel", "chest", "pallet", "scifi":
	default:
		return mcrtNormalizedOpts{}, mcrtStylePalette{}, fmt.Errorf("gen mesh crate: unsupported style %q (want crate, barrel, chest, pallet, or scifi)", opts.Style)
	}

	if !mcrtIsFinite(opts.Width) || opts.Width <= 0 {
		return mcrtNormalizedOpts{}, mcrtStylePalette{}, fmt.Errorf("gen mesh crate: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcrtIsFinite(opts.Height) || opts.Height <= 0 {
		return mcrtNormalizedOpts{}, mcrtStylePalette{}, fmt.Errorf("gen mesh crate: height must be finite and > 0, got %v", opts.Height)
	}
	if !mcrtIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcrtNormalizedOpts{}, mcrtStylePalette{}, fmt.Errorf("gen mesh crate: depth must be finite and > 0, got %v", opts.Depth)
	}

	pal := mcrtPaletteForStyle(style)

	bodyHex := strings.TrimSpace(opts.Color)
	if bodyHex == "" {
		bodyHex = pal.bodyHex
	}
	bodyColor, err := mcrtParseHexRGBLinear(bodyHex)
	if err != nil {
		return mcrtNormalizedOpts{}, mcrtStylePalette{}, diag.Usagef("-body-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = pal.trimHex
	}
	trimColor, err := mcrtParseHexRGBLinear(trimHex)
	if err != nil {
		return mcrtNormalizedOpts{}, mcrtStylePalette{}, diag.Usagef("-trim-color: %v", err)
	}

	return mcrtNormalizedOpts{
		style:     style,
		width:     opts.Width,
		height:    opts.Height,
		depth:     opts.Depth,
		bodyColor: bodyColor,
		trimColor: trimColor,
	}, pal, nil
}

// BuildMeshCrate constructs a deterministic procedural storage prop scene model grounded at Y = 0.
func BuildMeshCrate(opts MeshCrateOptions) (*scenemodel.Built, MeshCrateReport, error) {
	cfg, pal, err := mcrtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCrateReport{}, err
	}

	var body, trim, emissive mcrtMeshBuf
	switch cfg.style {
	case "crate":
		mcrtBuildCrate(&body, &trim, cfg.width, cfg.height, cfg.depth)
	case "barrel":
		mcrtBuildBarrel(&body, &trim, cfg.width, cfg.height, cfg.depth)
	case "chest":
		mcrtBuildChest(&body, &trim, cfg.width, cfg.height, cfg.depth)
	case "pallet":
		mcrtBuildPallet(&body, &trim, cfg.width, cfg.height, cfg.depth)
	case "scifi":
		mcrtBuildScifi(&body, &trim, &emissive, cfg.width, cfg.height, cfg.depth)
	}

	type submeshSpec struct {
		buf *mcrtMeshBuf
		mat scenemodel.Material
	}
	specs := []submeshSpec{
		{
			buf: &body,
			mat: scenemodel.Material{
				Name: "body",
				BaseColor: math3d.Vec4{
					X: float32(cfg.bodyColor[0]),
					Y: float32(cfg.bodyColor[1]),
					Z: float32(cfg.bodyColor[2]),
					W: 1.0,
				},
				Metallic:  pal.bodyMetallic,
				Roughness: pal.bodyRoughness,
			},
		},
		{
			buf: &trim,
			mat: scenemodel.Material{
				Name: "trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Metallic:  pal.trimMetallic,
				Roughness: pal.trimRoughness,
			},
		},
	}
	if len(emissive.positions) > 0 {
		cyanLin, _ := mcrtParseHexRGBLinear("#18e6ff")
		specs = append(specs, submeshSpec{
			buf: &emissive,
			mat: scenemodel.Material{
				Name: "emissive",
				BaseColor: math3d.Vec4{
					X: float32(cyanLin[0]),
					Y: float32(cyanLin[1]),
					Z: float32(cyanLin[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cyanLin[0] * 2.5),
					Y: float32(cyanLin[1] * 2.5),
					Z: float32(cyanLin[2] * 2.5),
				},
				Metallic:  0.1,
				Roughness: 0.2,
			},
		})
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for i, sp := range specs {
		if len(sp.buf.positions) == 0 {
			continue
		}
		pMin, pMax := mcrtComputeBounds(sp.buf.positions)
		if !hasBounds {
			bMin, bMax = pMin, pMax
			hasBounds = true
		} else {
			for axis := 0; axis < 3; axis++ {
				if pMin[axis] < bMin[axis] {
					bMin[axis] = pMin[axis]
				}
				if pMax[axis] > bMax[axis] {
					bMax[axis] = pMax[axis]
				}
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.buf.positions,
				Normals:   sp.buf.normals,
				UVs:       sp.buf.uvs,
				Indices:   authorwinding.FaceOutward(sp.buf.positions, sp.buf.normals, sp.buf.indices),
			}),
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material:   sp.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	nodeName := "meshcrate_" + cfg.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshCrateReport{}, fmt.Errorf("gen mesh crate: build scene graph: %w", err)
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

	rep := MeshCrateReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Height:    cfg.height,
		Depth:     cfg.depth,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcrtCleanVec3(bMin),
		BoundsMax: mcrtCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCrateGLB generates a storage prop mesh and writes it atomically to outPath.
func WriteMeshCrateGLB(outPath string, opts MeshCrateOptions) (MeshCrateReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCrateReport{}, errors.New("gen mesh crate: output path is required")
	}

	built, rep, err := BuildMeshCrate(opts)
	if err != nil {
		return MeshCrateReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCrateReport{}, fmt.Errorf("gen mesh crate: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCrateReport{}, fmt.Errorf("gen mesh crate: mkdir: %w", err)
	}
	if err := mcrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCrateReport{}, fmt.Errorf("gen mesh crate: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcrtBuildCrate builds a wooden shipping crate with recessed panels, thick outer frame rails,
// and diagonal cross-braces on all four vertical faces.
func mcrtBuildCrate(body, trim *mcrtMeshBuf, w, h, d float64) {
	hw, hd := w*0.5, d*0.5
	minDim := math.Min(w, math.Min(h, d))
	railT := math.Min(minDim*0.11, math.Min(w*0.22, math.Min(h*0.22, d*0.22)))
	inset := railT * 0.42

	// Recessed inner plank body.
	body.AddBox(-hw+inset, inset, -hd+inset, hw-inset, h-inset, hd-inset)

	// 4 vertical corner posts spanning full height [0, h].
	trim.AddBox(-hw, 0, -hd, -hw+railT, h, -hd+railT)
	trim.AddBox(hw-railT, 0, -hd, hw, h, -hd+railT)
	trim.AddBox(-hw, 0, hd-railT, -hw+railT, h, hd)
	trim.AddBox(hw-railT, 0, hd-railT, hw, h, hd)

	// 4 horizontal rails along X (bottom/top, front/back), between vertical posts.
	trim.AddBox(-hw+railT, 0, -hd, hw-railT, railT, -hd+railT)
	trim.AddBox(-hw+railT, h-railT, -hd, hw-railT, h, -hd+railT)
	trim.AddBox(-hw+railT, 0, hd-railT, hw-railT, railT, hd)
	trim.AddBox(-hw+railT, h-railT, hd-railT, hw-railT, h, hd)

	// 4 horizontal rails along Z (bottom/top, left/right), between vertical posts.
	trim.AddBox(-hw, 0, -hd+railT, -hw+railT, railT, hd-railT)
	trim.AddBox(-hw, h-railT, -hd+railT, -hw+railT, h, hd-railT)
	trim.AddBox(hw-railT, 0, -hd+railT, hw, railT, hd-railT)
	trim.AddBox(hw-railT, h-railT, -hd+railT, hw, h, hd-railT)

	// Diagonal cross-braces on front (+Z), back (-Z), right (+X), and left (-X) faces.
	braceW := railT * 0.72
	braceDepth := inset * 0.85
	innerX := hw - railT
	innerZ := hd - railT
	innerY0 := railT
	innerY1 := h - railT

	if innerX > 1e-4 && innerY1-innerY0 > 1e-4 {
		// Front (+Z) diagonal from bottom-left to top-right.
		zFront := hd - inset*0.5
		mcrtAddDiagonalBrace(trim,
			[3]float64{-innerX, innerY0, zFront},
			[3]float64{innerX, innerY1, zFront},
			[3]float64{0, 0, 1},
			braceW, braceDepth,
		)
		// Back (-Z) diagonal from bottom-right to top-left.
		zBack := -hd + inset*0.5
		mcrtAddDiagonalBrace(trim,
			[3]float64{innerX, innerY0, zBack},
			[3]float64{-innerX, innerY1, zBack},
			[3]float64{0, 0, -1},
			braceW, braceDepth,
		)
	}
	if innerZ > 1e-4 && innerY1-innerY0 > 1e-4 {
		// Right (+X) diagonal.
		xRight := hw - inset*0.5
		mcrtAddDiagonalBrace(trim,
			[3]float64{xRight, innerY0, innerZ},
			[3]float64{xRight, innerY1, -innerZ},
			[3]float64{1, 0, 0},
			braceW, braceDepth,
		)
		// Left (-X) diagonal.
		xLeft := -hw + inset*0.5
		mcrtAddDiagonalBrace(trim,
			[3]float64{xLeft, innerY0, -innerZ},
			[3]float64{xLeft, innerY1, innerZ},
			[3]float64{-1, 0, 0},
			braceW, braceDepth,
		)
	}
}

// mcrtBuildBarrel builds a 16-sided bilged wooden barrel with recessed top/bottom heads
// and 4 raised iron hoop bands.
func mcrtBuildBarrel(body, trim *mcrtMeshBuf, w, h, d float64) {
	rxMax := w * 0.5
	rzMax := d * 0.5
	bilge := 0.16
	profile := func(t float64) float64 {
		u := 2.0*t - 1.0
		return 1.0 - bilge*u*u
	}

	// Build outer bilged stave wall with 8 vertical segments for smooth curvature.
	const vSegs = 8
	rings := make([]mcrtRingSpec, vSegs+1)
	for i := 0; i <= vSegs; i++ {
		t := float64(i) / float64(vSegs)
		p := profile(t)
		rings[i] = mcrtRingSpec{
			y:  t * h,
			rx: rxMax * p,
			rz: rzMax * p,
			v:  t,
		}
	}
	mcrtAddLatheWall(body, rings, mcrtBarrelSides, false)

	// Recessed top and bottom heads with wooden stave rim lip.
	endP := profile(0)
	rimScale := 0.86
	recess := h * 0.055

	topOuterRX, topOuterRZ := rxMax*endP, rzMax*endP
	topInnerRX, topInnerRZ := topOuterRX*rimScale, topOuterRZ*rimScale

	// Top rim annulus at Y = h.
	mcrtAddAnnulusCap(body, h, topInnerRX, topInnerRZ, topOuterRX, topOuterRZ, mcrtBarrelSides, true)
	// Top inner recess wall (facing inward).
	mcrtAddLatheWall(body, []mcrtRingSpec{
		{y: h - recess, rx: topInnerRX, rz: topInnerRZ, v: 0},
		{y: h, rx: topInnerRX, rz: topInnerRZ, v: 1},
	}, mcrtBarrelSides, true)
	// Top recessed head disc at Y = h - recess.
	mcrtAddDiscCap(body, h-recess, topInnerRX, topInnerRZ, mcrtBarrelSides, true)

	// Bottom rim annulus at Y = 0 (grounds barrel cleanly at Y = 0).
	mcrtAddAnnulusCap(body, 0, topInnerRX, topInnerRZ, topOuterRX, topOuterRZ, mcrtBarrelSides, false)
	// Bottom inner recess wall (facing inward).
	mcrtAddLatheWall(body, []mcrtRingSpec{
		{y: 0, rx: topInnerRX, rz: topInnerRZ, v: 0},
		{y: recess, rx: topInnerRX, rz: topInnerRZ, v: 1},
	}, mcrtBarrelSides, true)
	// Bottom recessed head disc at Y = recess.
	mcrtAddDiscCap(body, recess, topInnerRX, topInnerRZ, mcrtBarrelSides, false)

	// 4 raised metallic hoop bands. Protrusion stays <= bilge delta so max bounds remain exactly W x H x D.
	hoopCenters := []float64{0.08, 0.28, 0.72, 0.92}
	hoopHalfH := 0.028
	hoopOut := 0.018
	for _, tc := range hoopCenters {
		t0 := tc - hoopHalfH
		t1 := tc + hoopHalfH
		y0 := t0 * h
		y1 := t1 * h
		p0 := profile(t0)
		p1 := profile(t1)
		inRX0, inRZ0 := rxMax*p0, rzMax*p0
		inRX1, inRZ1 := rxMax*p1, rzMax*p1
		outRX0, outRZ0 := rxMax*(p0+hoopOut), rzMax*(p0+hoopOut)
		outRX1, outRZ1 := rxMax*(p1+hoopOut), rzMax*(p1+hoopOut)

		// Outer cylindrical band wall.
		mcrtAddLatheWall(trim, []mcrtRingSpec{
			{y: y0, rx: outRX0, rz: outRZ0, v: 0},
			{y: y1, rx: outRX1, rz: outRZ1, v: 1},
		}, mcrtBarrelSides, false)
		// Top and bottom bevel ledges of hoop.
		mcrtAddAnnulusCap(trim, y1, inRX1, inRZ1, outRX1, outRZ1, mcrtBarrelSides, true)
		mcrtAddAnnulusCap(trim, y0, inRX0, inRZ0, outRX0, outRZ0, mcrtBarrelSides, false)
	}
}

// mcrtBuildChest builds a medieval treasure chest with flat lower box, arched/vaulted lid,
// iron straps, rear hinges, and a front brass lock clasp.
func mcrtBuildChest(body, trim *mcrtMeshBuf, w, h, d float64) {
	hw, hd := w*0.5, d*0.5
	minDim := math.Min(w, math.Min(h, d))
	strapT := minDim * 0.022
	strapW := math.Min(w*0.09, minDim*0.12)
	claspT := minDim * 0.035

	// Wood body extents inset by strap/clasp thickness so overall prop hits exact [-W/2, W/2] x [0, H] x [-D/2, D/2].
	bx0, bx1 := -hw+strapT, hw-strapT
	bz0, bz1 := -hd+claspT, hd-claspT
	lidSpringY := h * 0.56
	lidArchH := (h - strapT) - lidSpringY
	lidHalfD := (bz1 - bz0) * 0.5

	// Lower rectangular chest box.
	body.AddBox(bx0, 0, bz0, bx1, lidSpringY, bz1)

	// Vaulted/arched upper lid extruded along X from bx0 to bx1.
	mcrtAddVaultedArch(body, bx0, bx1, lidSpringY, lidArchH, lidHalfD, mcrtChestLidSegs, true)

	// Bottom perimeter trim band (reaches ±hw and Y=0).
	baseBandH := math.Min(lidSpringY*0.18, minDim*0.08)
	trim.AddBox(-hw, 0, bz0-strapT, hw, baseBandH, bz1+strapT)

	// Midline rim band at the lid seam.
	seamH := math.Min(lidSpringY*0.12, minDim*0.055)
	trim.AddBox(-hw, lidSpringY-seamH*0.5, bz0-strapT, hw, lidSpringY+seamH*0.5, bz1+strapT)

	// 3 iron straps wrapping over the sides and vaulted lid (left, center, right).
	strapPositions := []float64{
		-hw + strapW*0.5,
		0.0,
		hw - strapW*0.5,
	}
	for _, sx := range strapPositions {
		x0 := sx - strapW*0.5
		x1 := sx + strapW*0.5
		// Front and back vertical strap segments on lower box.
		trim.AddBox(x0, baseBandH, bz1, x1, lidSpringY, bz1+strapT)
		trim.AddBox(x0, baseBandH, bz0-strapT, x1, lidSpringY, bz0)
		// Arched strap band over vaulted lid (outer arch reaches Y = h).
		mcrtAddVaultedStrap(trim, x0, x1, lidSpringY, lidArchH, lidHalfD, strapT, mcrtChestLidSegs)
	}

	// Front brass lock clasp (+Z, reaches exactly +hd).
	claspW := math.Min(w*0.16, minDim*0.20)
	claspH := math.Min(h*0.24, lidSpringY*0.42)
	claspY0 := lidSpringY - claspH*0.55
	claspY1 := lidSpringY + claspH*0.45
	trim.AddBox(-claspW*0.5, claspY0, bz1, claspW*0.5, claspY1, hd)

	// Rear hinges (-Z, reach exactly -hd) to balance Z bounds symmetrically.
	hingeW := strapW * 1.1
	hingeH := claspH * 0.75
	hingeY0 := lidSpringY - hingeH*0.5
	hingeY1 := lidSpringY + hingeH*0.5
	for _, hx := range []float64{-hw * 0.55, hw * 0.55} {
		trim.AddBox(hx-hingeW*0.5, hingeY0, -hd, hx+hingeW*0.5, hingeY1, bz0)
	}
}

// mcrtBuildPallet builds a warehouse shipping pallet with 3 runner stringers and top/bottom deck slats.
func mcrtBuildPallet(body, trim *mcrtMeshBuf, w, h, d float64) {
	hw, hd := w*0.5, d*0.5
	slatH := h * 0.18
	stringerY0 := slatH
	stringerY1 := h - slatH
	stringerW := math.Min(w*0.09, d*0.12)

	// 3 runner stringers running along Z (left, center, right) in trim material.
	trim.AddBox(-hw, stringerY0, -hd, -hw+stringerW, stringerY1, hd)
	trim.AddBox(-stringerW*0.5, stringerY0, -hd, stringerW*0.5, stringerY1, hd)
	trim.AddBox(hw-stringerW, stringerY0, -hd, hw, stringerY1, hd)

	// 5 top deck slats spanning full width [-hw, hw] from Y = h - slatH to Y = h (body material).
	const topSlats = 5
	topSlatD := d / float64(topSlats*2-1) * 1.35
	if topSlatD*float64(topSlats) > d*0.92 {
		topSlatD = d * 0.92 / float64(topSlats)
	}
	topGap := (d - topSlatD*float64(topSlats)) / float64(topSlats-1)
	for i := 0; i < topSlats; i++ {
		z0 := -hd + float64(i)*(topSlatD+topGap)
		z1 := z0 + topSlatD
		if i == topSlats-1 {
			z1 = hd
		}
		body.AddBox(-hw, h-slatH, z0, hw, h, z1)
	}

	// 3 bottom deck slats spanning full width [-hw, hw] from Y = 0 to Y = slatH (body material).
	const botSlats = 3
	botSlatD := d * 0.22
	botGap := (d - botSlatD*float64(botSlats)) / float64(botSlats-1)
	for i := 0; i < botSlats; i++ {
		z0 := -hd + float64(i)*(botSlatD+botGap)
		z1 := z0 + botSlatD
		if i == botSlats-1 {
			z1 = hd
		}
		body.AddBox(-hw, 0, z0, hw, slatH, z1)
	}
}

// mcrtBuildScifi builds a chamfered sci-fi supply crate with recessed side handles,
// heavy corner bumpers, and an emissive cyan status bar.
func mcrtBuildScifi(body, trim, emissive *mcrtMeshBuf, w, h, d float64) {
	hw, hd := w*0.5, d*0.5
	minDim := math.Min(w, math.Min(h, d))
	bumperT := minDim * 0.04
	bumperLen := math.Min(minDim*0.24, math.Min(w*0.28, math.Min(h*0.28, d*0.28)))
	chamfer := minDim * 0.08

	// Main chamfered hull inset slightly inside the outer corner bumpers.
	body.AddChamferedBox(
		-hw+bumperT, bumperT*0.5, -hd+bumperT,
		hw-bumperT, h-bumperT*0.5, hd-bumperT,
		chamfer,
	)

	// Top lid cap plate.
	lidInsetX := hw * 0.18
	lidInsetZ := hd * 0.18
	trim.AddBox(-hw+lidInsetX, h-bumperT, -hd+lidInsetZ, hw-lidInsetX, h, hd-lidInsetZ)

	// 8 heavy L-shaped/block corner bumpers defining the exact outer bounds [-hw, hw] x [0, h] x [-hd, hd].
	xCoords := [2][2]float64{{-hw, -hw + bumperLen}, {hw - bumperLen, hw}}
	yCoords := [2][2]float64{{0, bumperLen}, {h - bumperLen, h}}
	zCoords := [2][2]float64{{-hd, -hd + bumperLen}, {hd - bumperLen, hd}}
	for _, xc := range xCoords {
		for _, yc := range yCoords {
			for _, zc := range zCoords {
				trim.AddBox(xc[0], yc[0], zc[0], xc[1], yc[1], zc[1])
			}
		}
	}

	// Side grip handles on -X and +X faces.
	handleY0 := h * 0.44
	handleY1 := h * 0.56
	handleZ0 := -hd * 0.34
	handleZ1 := hd * 0.34
	handleBarD := bumperT * 1.15
	// +X handle bar + 2 mounting posts.
	trim.AddBox(hw-handleBarD, handleY0, handleZ0, hw, handleY1, handleZ1)
	// -X handle bar.
	trim.AddBox(-hw, handleY0, handleZ0, -hw+handleBarD, handleY1, handleZ1)

	// Emissive cyan status bar recessed cleanly into front (+Z) and back (-Z) faces.
	stripW := w * 0.42
	stripH := h * 0.075
	stripY0 := h * 0.68
	stripY1 := stripY0 + stripH
	stripOut := bumperT * 0.75
	emissive.AddBox(-stripW*0.5, stripY0, hd-bumperT-0.001, stripW*0.5, stripY1, hd-bumperT+stripOut)
	emissive.AddBox(-stripW*0.5, stripY0, -hd+bumperT-stripOut, stripW*0.5, stripY1, -hd+bumperT+0.001)
}

// mcrtMeshBuf accumulates geometry for a single submesh.
type mcrtMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mcrtMeshBuf) AddQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	nx, ny, nz := mcrtNormalize3(n[0], n[1], n[2])
	base := uint32(len(b.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		b.positions = append(b.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		b.normals = append(b.normals, math3d.Vec3{
			X: float32(nx),
			Y: float32(ny),
			Z: float32(nz),
		})
		b.uvs = append(b.uvs, math3d.Vec2{
			X: float32(uvs[i][0]),
			Y: float32(uvs[i][1]),
		})
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mcrtMeshBuf) AddTri(p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	nx, ny, nz := mcrtNormalize3(n[0], n[1], n[2])
	base := uint32(len(b.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		b.positions = append(b.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		b.normals = append(b.normals, math3d.Vec3{
			X: float32(nx),
			Y: float32(ny),
			Z: float32(nz),
		})
		b.uvs = append(b.uvs, math3d.Vec2{
			X: float32(uvs[i][0]),
			Y: float32(uvs[i][1]),
		})
	}
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mcrtMeshBuf) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	// +Z
	b.AddQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[3]float64{0, 0, 1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// -Z
	b.AddQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[3]float64{0, 0, -1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// +X
	b.AddQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[3]float64{1, 0, 0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// -X
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[3]float64{-1, 0, 0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// +Y
	b.AddQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[3]float64{0, 1, 0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
	// -Y
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[3]float64{0, -1, 0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
}

// addChamferedBox emits a box with 45-degree chamfered vertical and horizontal edges.
func (b *mcrtMeshBuf) AddChamferedBox(x0, y0, z0, x1, y1, z1, c float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	maxC := math.Min(dx, math.Min(dy, dz)) * 0.35
	if c > maxC {
		c = maxC
	}
	if c <= 1e-6 {
		b.AddBox(x0, y0, z0, x1, y1, z1)
		return
	}

	// Build as a 3-layer extruded octagonal profile along Y: bottom bevel, middle vertical, top bevel.
	type layer struct {
		y  float64
		in float64
	}
	layers := []layer{
		{y: y0, in: c},
		{y: y0 + c, in: 0},
		{y: y1 - c, in: 0},
		{y: y1, in: c},
	}

	// 8 CCW points around the perimeter in XZ (looking from +Y down, i.e., starting from front-left going right).
	ringPts := func(y, in float64) [8][3]float64 {
		xa, xb := x0+in, x1-in
		za, zb := z0+in, z1-in
		cc := c - in*0.5
		if cc < 1e-6 {
			cc = c * 0.5
		}
		return [8][3]float64{
			{xa + cc, y, zb},
			{xb - cc, y, zb},
			{xb, y, zb - cc},
			{xb, y, za + cc},
			{xb - cc, y, za},
			{xa + cc, y, za},
			{xa, y, za + cc},
			{xa, y, zb - cc},
		}
	}

	rings := make([][8][3]float64, len(layers))
	for i, l := range layers {
		rings[i] = ringPts(l.y, l.in)
	}

	// Side bands between consecutive layers.
	for li := 0; li < len(layers)-1; li++ {
		r0 := rings[li]
		r1 := rings[li+1]
		for si := 0; si < 8; si++ {
			sn := (si + 1) % 8
			p0, p1, p2, p3 := r0[si], r0[sn], r1[sn], r1[si]
			n := mcrtFaceNormal(p0, p1, p2)
			edgeLen := mcrtDist3(p0, p1)
			bandH := mcrtDist3(p0, p3)
			b.AddQuad(p0, p1, p2, p3, n,
				[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bandH}, [2]float64{0, bandH},
			)
		}
	}

	// Top cap (+Y) at layers[3].
	top := rings[len(layers)-1]
	topCenter := [3]float64{(x0 + x1) * 0.5, y1, (z0 + z1) * 0.5}
	for si := 0; si < 8; si++ {
		sn := (si + 1) % 8
		b.AddTri(topCenter, top[si], top[sn], [3]float64{0, 1, 0},
			[2]float64{0.5, 0.5},
			[2]float64{(top[si][0] - x0) / dx, (top[si][2] - z0) / dz},
			[2]float64{(top[sn][0] - x0) / dx, (top[sn][2] - z0) / dz},
		)
	}

	// Bottom cap (-Y) at layers[0].
	bot := rings[0]
	botCenter := [3]float64{(x0 + x1) * 0.5, y0, (z0 + z1) * 0.5}
	for si := 0; si < 8; si++ {
		sn := (si + 1) % 8
		b.AddTri(botCenter, bot[sn], bot[si], [3]float64{0, -1, 0},
			[2]float64{0.5, 0.5},
			[2]float64{(bot[sn][0] - x0) / dx, (bot[sn][2] - z0) / dz},
			[2]float64{(bot[si][0] - x0) / dx, (bot[si][2] - z0) / dz},
		)
	}
}

// mcrtAddDiagonalBrace adds an oriented rectangular brace bar from pA to pB on a face with outward normal faceN.
func mcrtAddDiagonalBrace(buf *mcrtMeshBuf, pA, pB, faceN [3]float64, width, depth float64) {
	dir := [3]float64{pB[0] - pA[0], pB[1] - pA[1], pB[2] - pA[2]}
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length <= 1e-6 {
		return
	}
	ux := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	uz := mcrtNormVec3(faceN)
	uy := mcrtCross3(uz, ux)
	uy = mcrtNormVec3(uy)

	center := [3]float64{
		(pA[0] + pB[0]) * 0.5,
		(pA[1] + pB[1]) * 0.5,
		(pA[2] + pB[2]) * 0.5,
	}
	mcrtAddOrientedBox(buf, center, ux, uy, uz, length*0.5, width*0.5, depth*0.5)
}

func mcrtAddOrientedBox(buf *mcrtMeshBuf, c, ux, uy, uz [3]float64, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			c[0] + ux[0]*sx*hx + uy[0]*sy*hy + uz[0]*sz*hz,
			c[1] + ux[1]*sx*hx + uy[1]*sy*hy + uz[1]*sz*hz,
			c[2] + ux[2]*sx*hx + uy[2]*sy*hy + uz[2]*sz*hz,
		}
	}
	lx, ly, lz := hx*2, hy*2, hz*2
	neg := func(v [3]float64) [3]float64 { return [3]float64{-v[0], -v[1], -v[2]} }

	// +uz
	buf.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz,
		[2]float64{0, 0}, [2]float64{lx, 0}, [2]float64{lx, ly}, [2]float64{0, ly})
	// -uz
	buf.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), neg(uz),
		[2]float64{0, 0}, [2]float64{lx, 0}, [2]float64{lx, ly}, [2]float64{0, ly})
	// +ux
	buf.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux,
		[2]float64{0, 0}, [2]float64{lz, 0}, [2]float64{lz, ly}, [2]float64{0, ly})
	// -ux
	buf.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), neg(ux),
		[2]float64{0, 0}, [2]float64{lz, 0}, [2]float64{lz, ly}, [2]float64{0, ly})
	// +uy
	buf.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy,
		[2]float64{0, 0}, [2]float64{lx, 0}, [2]float64{lx, lz}, [2]float64{0, lz})
	// -uy
	buf.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), neg(uy),
		[2]float64{0, 0}, [2]float64{lx, 0}, [2]float64{lx, lz}, [2]float64{0, lz})
}

type mcrtRingSpec struct {
	y  float64
	rx float64
	rz float64
	v  float64
}

func mcrtAddLatheWall(buf *mcrtMeshBuf, rings []mcrtRingSpec, sides int, inward bool) {
	if len(rings) < 2 || sides < 3 {
		return
	}
	base := uint32(len(buf.positions))
	stride := sides + 1

	for ri, r := range rings {
		// Estimate radial slope for smooth outward normals.
		var drx, drz, dy float64
		switch {
		case ri == 0:
			drx = rings[1].rx - r.rx
			drz = rings[1].rz - r.rz
			dy = rings[1].y - r.y
		case ri == len(rings)-1:
			drx = r.rx - rings[ri-1].rx
			drz = r.rz - rings[ri-1].rz
			dy = r.y - rings[ri-1].y
		default:
			drx = rings[ri+1].rx - rings[ri-1].rx
			drz = rings[ri+1].rz - rings[ri-1].rz
			dy = rings[ri+1].y - rings[ri-1].y
		}

		for si := 0; si <= sides; si++ {
			u := float64(si) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px, py, pz := r.rx*ca, r.y, r.rz*sa

			// Tangents: dP/dtheta = (-rx*sin, 0, rz*cos), dP/dy = (drx*cos, dy, drz*sin).
			tx, ty, tz := -r.rx*sa, 0.0, r.rz*ca
			vx, vy, vz := drx*ca, dy, drz*sa
			// Outward normal: v x t.
			nx := vy*tz - vz*ty
			ny := vz*tx - vx*tz
			nz := vx*ty - vy*tx
			if inward {
				nx, ny, nz = -nx, -ny, -nz
			}
			nx, ny, nz = mcrtNormalize3(nx, ny, nz)

			buf.positions = append(buf.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			buf.normals = append(buf.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(u), Y: float32(r.v)})
		}
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		for si := 0; si < sides; si++ {
			i00 := base + uint32(ri*stride+si)
			i10 := i00 + 1
			i01 := i00 + uint32(stride)
			i11 := i01 + 1
			if inward {
				buf.indices = append(buf.indices, i00, i10, i11, i00, i11, i01)
			} else {
				buf.indices = append(buf.indices, i00, i11, i10, i00, i01, i11)
			}
		}
	}
}

func mcrtAddAnnulusCap(buf *mcrtMeshBuf, y, inRX, inRZ, outRX, outRZ float64, sides int, up bool) {
	ny := 1.0
	if !up {
		ny = -1.0
	}
	base := uint32(len(buf.positions))
	for si := 0; si <= sides; si++ {
		ang := float64(si) / float64(sides) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Inner vertex.
		buf.positions = append(buf.positions, math3d.Vec3{X: float32(inRX * ca), Y: float32(y), Z: float32(inRZ * sa)})
		buf.normals = append(buf.normals, math3d.Vec3{X: 0, Y: float32(ny), Z: 0})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(0.5 + 0.35*ca), Y: float32(0.5 + 0.35*sa)})
		// Outer vertex.
		buf.positions = append(buf.positions, math3d.Vec3{X: float32(outRX * ca), Y: float32(y), Z: float32(outRZ * sa)})
		buf.normals = append(buf.normals, math3d.Vec3{X: 0, Y: float32(ny), Z: 0})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for si := 0; si < sides; si++ {
		i0 := base + uint32(si*2)
		o0 := i0 + 1
		i1 := i0 + 2
		o1 := i0 + 3
		if up {
			buf.indices = append(buf.indices, i0, o1, o0, i0, i1, o1)
		} else {
			buf.indices = append(buf.indices, i0, o0, o1, i0, o1, i1)
		}
	}
}

func mcrtAddDiscCap(buf *mcrtMeshBuf, y, rx, rz float64, sides int, up bool) {
	ny := 1.0
	if !up {
		ny = -1.0
	}
	centerIdx := uint32(len(buf.positions))
	buf.positions = append(buf.positions, math3d.Vec3{X: 0, Y: float32(y), Z: 0})
	buf.normals = append(buf.normals, math3d.Vec3{X: 0, Y: float32(ny), Z: 0})
	buf.uvs = append(buf.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	ringBase := uint32(len(buf.positions))
	for si := 0; si <= sides; si++ {
		ang := float64(si) / float64(sides) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		buf.positions = append(buf.positions, math3d.Vec3{X: float32(rx * ca), Y: float32(y), Z: float32(rz * sa)})
		buf.normals = append(buf.normals, math3d.Vec3{X: 0, Y: float32(ny), Z: 0})
		buf.uvs = append(buf.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for si := 0; si < sides; si++ {
		v0 := ringBase + uint32(si)
		v1 := ringBase + uint32(si+1)
		if up {
			buf.indices = append(buf.indices, centerIdx, v1, v0)
		} else {
			buf.indices = append(buf.indices, centerIdx, v0, v1)
		}
	}
}

// mcrtAddVaultedArch builds a semi-elliptical vaulted roof extruded along X from x0 to x1.
func mcrtAddVaultedArch(buf *mcrtMeshBuf, x0, x1, baseY, archH, halfD float64, segs int, capEnds bool) {
	// Arch angles from 0 (+Z) to pi (-Z).
	// Curved top surface.
	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		z := halfD * ca
		y := baseY + archH*sa
		// Outward normal for ellipse (z/halfD)^2 + ((y-baseY)/archH)^2 = 1.
		_, ny, nz := mcrtNormalize3(0, sa/archH, ca/halfD)

		buf.positions = append(buf.positions,
			math3d.Vec3{X: float32(x0), Y: float32(y), Z: float32(z)},
			math3d.Vec3{X: float32(x1), Y: float32(y), Z: float32(z)},
		)
		buf.normals = append(buf.normals,
			math3d.Vec3{X: 0, Y: float32(ny), Z: float32(nz)},
			math3d.Vec3{X: 0, Y: float32(ny), Z: float32(nz)},
		)
		buf.uvs = append(buf.uvs,
			math3d.Vec2{X: 0, Y: float32(t)},
			math3d.Vec2{X: float32(x1 - x0), Y: float32(t)},
		)
	}
	for i := 0; i < segs; i++ {
		l0 := base + uint32(i*2)
		r0 := l0 + 1
		l1 := l0 + 2
		r1 := l0 + 3
		buf.indices = append(buf.indices, l0, r0, r1, l0, r1, l1)
	}

	if !capEnds {
		return
	}

	// +X and -X gable end caps.
	centerLeft := [3]float64{x0, baseY, 0}
	centerRight := [3]float64{x1, baseY, 0}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		z0, y0 := halfD*math.Cos(a0), baseY+archH*math.Sin(a0)
		z1, y1 := halfD*math.Cos(a1), baseY+archH*math.Sin(a1)

		// +X cap (normal +1, 0, 0).
		buf.AddTri(
			centerRight, [3]float64{x1, y1, z1}, [3]float64{x1, y0, z0},
			[3]float64{1, 0, 0},
			[2]float64{0.5, 0},
			[2]float64{0.5 + 0.5*math.Cos(a1), math.Sin(a1)},
			[2]float64{0.5 + 0.5*math.Cos(a0), math.Sin(a0)},
		)
		// -X cap (normal -1, 0, 0).
		buf.AddTri(
			centerLeft, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z1},
			[3]float64{-1, 0, 0},
			[2]float64{0.5, 0},
			[2]float64{0.5 + 0.5*math.Cos(a0), math.Sin(a0)},
			[2]float64{0.5 + 0.5*math.Cos(a1), math.Sin(a1)},
		)
	}
}

// mcrtAddVaultedStrap builds a raised curved metal strap arching over a vaulted chest lid.
func mcrtAddVaultedStrap(buf *mcrtMeshBuf, x0, x1, baseY, innerH, innerHalfD, thickness float64, segs int) {
	outerH := innerH + thickness
	outerHalfD := innerHalfD + thickness
	mcrtAddVaultedArch(buf, x0, x1, baseY, outerH, outerHalfD, segs, false)

	// Side rims of the strap at x0 (-X) and x1 (+X).
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		iz0, iy0 := innerHalfD*c0, baseY+innerH*s0
		iz1, iy1 := innerHalfD*c1, baseY+innerH*s1
		oz0, oy0 := outerHalfD*c0, baseY+outerH*s0
		oz1, oy1 := outerHalfD*c1, baseY+outerH*s1

		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)

		// +X side rim.
		buf.AddQuad(
			[3]float64{x1, iy0, iz0}, [3]float64{x1, iy1, iz1}, [3]float64{x1, oy1, oz1}, [3]float64{x1, oy0, oz0},
			[3]float64{1, 0, 0},
			[2]float64{0, t0}, [2]float64{0, t1}, [2]float64{thickness, t1}, [2]float64{thickness, t0},
		)
		// -X side rim.
		buf.AddQuad(
			[3]float64{x0, oy0, oz0}, [3]float64{x0, oy1, oz1}, [3]float64{x0, iy1, iz1}, [3]float64{x0, iy0, iz0},
			[3]float64{-1, 0, 0},
			[2]float64{0, t0}, [2]float64{0, t1}, [2]float64{thickness, t1}, [2]float64{thickness, t0},
		)
	}
}

func mcrtFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	return mcrtNormVec3(mcrtCross3(e1, e2))
}

func mcrtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcrtNormVec3(v [3]float64) [3]float64 {
	x, y, z := mcrtNormalize3(v[0], v[1], v[2])
	return [3]float64{x, y, z}
}

func mcrtDist3(a, b [3]float64) float64 {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mcrtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrtComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mcrtCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrtCleanZero(v[0]), mcrtCleanZero(v[1]), mcrtCleanZero(v[2])}
}

func mcrtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrtParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcrtSRGBToLinear(float64(r) / 255.0),
		mcrtSRGBToLinear(float64(g) / 255.0),
		mcrtSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrtSRGBToLinear(c float64) float64 {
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

func mcrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcrate-*.tmp")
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
