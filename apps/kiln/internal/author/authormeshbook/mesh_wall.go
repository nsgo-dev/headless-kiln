package authormeshbook

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mwllDefaultStyle      = "solid"
	mwllDefaultWidth      = 4.0
	mwllDefaultHeight     = 3.0
	mwllDefaultThickness  = 0.3
	mwllDefaultDoorWidth  = 1.2
	mwllDefaultDoorHeight = 2.2
	mwllDefaultWinWidth   = 1.4
	mwllDefaultWinHeight  = 1.2
	mwllDefaultSillHeight = 1.0
	mwllDefaultUVScale    = 1.0
	mwllDefaultColor      = "#b8b0a4"
	mwllDefaultTrimColor  = "#5a4a3c"
	mwllArchSegs          = 12
	mwllWallRoughness     = 0.85
	mwllTrimRoughness     = 0.65
)

// MeshWallOptions configures BuildMeshWall and WriteMeshWallGLB.
type MeshWallOptions struct {
	Style         string  `json:"style,omitempty"`
	Width         float64 `json:"width,omitempty"`
	Height        float64 `json:"height,omitempty"`
	Thickness     float64 `json:"thickness,omitempty"`
	OpeningWidth  float64 `json:"openingWidth,omitempty"`
	OpeningHeight float64 `json:"openingHeight,omitempty"`
	SillHeight    float64 `json:"sillHeight,omitempty"`
	Trim          bool    `json:"trim,omitempty"`
	UVScale       float64 `json:"uvScale,omitempty"`
	Color         string  `json:"color,omitempty"`
	TrimColor     string  `json:"trimColor,omitempty"`
}

// DefaultMeshWallOptions returns the default modular wall generation options.
func DefaultMeshWallOptions() MeshWallOptions {
	return MeshWallOptions{
		Style:      mwllDefaultStyle,
		Width:      mwllDefaultWidth,
		Height:     mwllDefaultHeight,
		Thickness:  mwllDefaultThickness,
		SillHeight: mwllDefaultSillHeight,
		Trim:       false,
		UVScale:    mwllDefaultUVScale,
		Color:      mwllDefaultColor,
		TrimColor:  mwllDefaultTrimColor,
	}
}

// MeshWallReport summarizes geometry, submeshes, and world bounds of a generated wall module.
type MeshWallReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Thickness float64    `json:"thickness"`
	Trim      bool       `json:"trim"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwllResolvedOpts struct {
	style         string
	width         float64
	height        float64
	thickness     float64
	openingWidth  float64
	openingHeight float64
	sillHeight    float64
	trim          bool
	uvScale       float64
	wallColor     math3d.Vec4
	trimColor     math3d.Vec4
}

func mwllIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwllParseHexColor(label, raw string) (math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return math3d.Vec4{}, fmt.Errorf("meshwall: %s %q must be #RRGGBB", label, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("meshwall: invalid %s %q: %w", label, raw, err)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("meshwall: invalid %s %q: %w", label, raw, err)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("meshwall: invalid %s %q: %w", label, raw, err)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mwllResolveOptions(opts MeshWallOptions) (mwllResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwllDefaultStyle
	}
	switch style {
	case "solid", "doorway", "window", "archway", "corner":
	default:
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: unknown style %q (want solid, doorway, window, archway, or corner)", opts.Style)
	}

	if !mwllIsFinite(opts.Width) || opts.Width <= 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: width must be finite and > 0, got %v", opts.Width)
	}
	if !mwllIsFinite(opts.Height) || opts.Height <= 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: height must be finite and > 0, got %v", opts.Height)
	}
	if !mwllIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if !mwllIsFinite(opts.UVScale) || opts.UVScale <= 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: uv-scale must be finite and > 0, got %v", opts.UVScale)
	}
	if !mwllIsFinite(opts.OpeningWidth) || opts.OpeningWidth < 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: opening-width must be finite and >= 0, got %v", opts.OpeningWidth)
	}
	if !mwllIsFinite(opts.OpeningHeight) || opts.OpeningHeight < 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: opening-height must be finite and >= 0, got %v", opts.OpeningHeight)
	}
	if !mwllIsFinite(opts.SillHeight) || opts.SillHeight < 0 {
		return mwllResolvedOpts{}, fmt.Errorf("meshwall: sill-height must be finite and >= 0, got %v", opts.SillHeight)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = mwllDefaultColor
	}
	wallColor, err := mwllParseHexColor("color", colorStr)
	if err != nil {
		return mwllResolvedOpts{}, err
	}

	trimColorStr := strings.TrimSpace(opts.TrimColor)
	if trimColorStr == "" {
		trimColorStr = mwllDefaultTrimColor
	}
	trimColor, err := mwllParseHexColor("trim-color", trimColorStr)
	if err != nil {
		return mwllResolvedOpts{}, err
	}

	ow := opts.OpeningWidth
	oh := opts.OpeningHeight
	sill := opts.SillHeight

	switch style {
	case "doorway", "archway":
		if ow == 0 {
			ow = mwllDefaultDoorWidth
		}
		if oh == 0 {
			oh = mwllDefaultDoorHeight
		}
		if ow >= opts.Width {
			return mwllResolvedOpts{}, fmt.Errorf("meshwall: opening-width (%v) must be < width (%v)", ow, opts.Width)
		}
		if oh >= opts.Height {
			return mwllResolvedOpts{}, fmt.Errorf("meshwall: opening-height (%v) must be < height (%v)", oh, opts.Height)
		}
		if style == "archway" && oh < ow*0.5 {
			return mwllResolvedOpts{}, fmt.Errorf("meshwall: archway opening-height (%v) must be >= opening-width/2 (%v)", oh, ow*0.5)
		}
	case "window":
		if ow == 0 {
			ow = mwllDefaultWinWidth
		}
		if oh == 0 {
			oh = mwllDefaultWinHeight
		}
		if ow >= opts.Width {
			return mwllResolvedOpts{}, fmt.Errorf("meshwall: opening-width (%v) must be < width (%v)", ow, opts.Width)
		}
		if sill+oh >= opts.Height {
			return mwllResolvedOpts{}, fmt.Errorf("meshwall: sill-height + opening-height (%v) must be < height (%v)", sill+oh, opts.Height)
		}
	case "corner":
		if opts.Width <= opts.Thickness {
			return mwllResolvedOpts{}, fmt.Errorf("meshwall: corner width (%v) must be > thickness (%v)", opts.Width, opts.Thickness)
		}
	}

	return mwllResolvedOpts{
		style:         style,
		width:         opts.Width,
		height:        opts.Height,
		thickness:     opts.Thickness,
		openingWidth:  ow,
		openingHeight: oh,
		sillHeight:    sill,
		trim:          opts.Trim,
		uvScale:       opts.UVScale,
		wallColor:     wallColor,
		trimColor:     trimColor,
	}, nil
}

// mwllFaceMask selects which faces of an axis-aligned box to emit.
type mwllFaceMask uint8

const (
	mwllFacePosZ mwllFaceMask = 1 << iota
	mwllFaceNegZ
	mwllFacePosX
	mwllFaceNegX
	mwllFacePosY
	mwllFaceNegY
	mwllFaceAll = mwllFacePosZ | mwllFaceNegZ | mwllFacePosX | mwllFaceNegX | mwllFacePosY | mwllFaceNegY
)

type mwllBuilder struct {
	invUV float64
	pos   []math3d.Vec3
	nrm   []math3d.Vec3
	uv    []math3d.Vec2
	idx   []uint32
}

func mwllNewBuilder(uvScale float64) *mwllBuilder {
	return &mwllBuilder{
		invUV: 1.0 / uvScale,
	}
}

func (b *mwllBuilder) BoxUV(p math3d.Vec3, n math3d.Vec3) math3d.Vec2 {
	ax := math.Abs(float64(n.X))
	ay := math.Abs(float64(n.Y))
	az := math.Abs(float64(n.Z))
	if ax >= ay && ax >= az {
		return math3d.Vec2{
			X: float32(float64(p.Z) * b.invUV),
			Y: float32(float64(p.Y) * b.invUV),
		}
	}
	if ay >= ax && ay >= az {
		return math3d.Vec2{
			X: float32(float64(p.X) * b.invUV),
			Y: float32(float64(p.Z) * b.invUV),
		}
	}
	return math3d.Vec2{
		X: float32(float64(p.X) * b.invUV),
		Y: float32(float64(p.Y) * b.invUV),
	}
}

func (b *mwllBuilder) AddQuad(v0, v1, v2, v3, n math3d.Vec3) {
	base := uint32(len(b.pos))
	b.pos = append(b.pos, v0, v1, v2, v3)
	b.nrm = append(b.nrm, n, n, n, n)
	b.uv = append(b.uv,
		b.BoxUV(v0, n),
		b.BoxUV(v1, n),
		b.BoxUV(v2, n),
		b.BoxUV(v3, n),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mwllBuilder) addBoxFaces(x0, x1, y0, y1, z0, z1 float64, mask mwllFaceMask) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	fx0, fx1 := float32(x0), float32(x1)
	fy0, fy1 := float32(y0), float32(y1)
	fz0, fz1 := float32(z0), float32(z1)

	if mask&mwllFacePosZ != 0 {
		b.AddQuad(
			math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
			math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
			math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
			math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
			math3d.Vec3{Z: 1},
		)
	}
	if mask&mwllFaceNegZ != 0 {
		b.AddQuad(
			math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
			math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
			math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
			math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
			math3d.Vec3{Z: -1},
		)
	}
	if mask&mwllFacePosX != 0 {
		b.AddQuad(
			math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
			math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
			math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
			math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
			math3d.Vec3{X: 1},
		)
	}
	if mask&mwllFaceNegX != 0 {
		b.AddQuad(
			math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
			math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
			math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
			math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
			math3d.Vec3{X: -1},
		)
	}
	if mask&mwllFacePosY != 0 {
		b.AddQuad(
			math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
			math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
			math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
			math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
			math3d.Vec3{Y: 1},
		)
	}
	if mask&mwllFaceNegY != 0 {
		b.AddQuad(
			math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
			math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
			math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
			math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
			math3d.Vec3{Y: -1},
		)
	}
}

func (b *mwllBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	b.addBoxFaces(x0, x1, y0, y1, z0, z1, mwllFaceAll)
}

func mwllBuildSolid(wall, trim *mwllBuilder, o mwllResolvedOpts) {
	hw := o.width * 0.5
	ht := o.thickness * 0.5
	wall.AddBox(-hw, hw, 0, o.height, -ht, ht)

	if o.trim {
		mwllAddStraightTrim(trim, -hw, hw, o.height, ht, true, true)
	}
}

func mwllBuildDoorway(wall, trim *mwllBuilder, o mwllResolvedOpts) {
	hw := o.width * 0.5
	ht := o.thickness * 0.5
	how := o.openingWidth * 0.5
	oh := o.openingHeight

	// Left and right jamb pillars (omit +Y face where they join the header).
	pillarMask := mwllFaceAll &^ mwllFacePosY
	wall.addBoxFaces(-hw, -how, 0, oh, -ht, ht, pillarMask)
	wall.addBoxFaces(how, hw, 0, oh, -ht, ht, pillarMask)

	// Top header (omit full -Y face, emit only the lintel soffit over the opening).
	headerMask := mwllFaceAll &^ mwllFaceNegY
	wall.addBoxFaces(-hw, hw, oh, o.height, -ht, ht, headerMask)
	wall.AddQuad(
		math3d.Vec3{X: float32(-how), Y: float32(oh), Z: float32(-ht)},
		math3d.Vec3{X: float32(how), Y: float32(oh), Z: float32(-ht)},
		math3d.Vec3{X: float32(how), Y: float32(oh), Z: float32(ht)},
		math3d.Vec3{X: float32(-how), Y: float32(oh), Z: float32(ht)},
		math3d.Vec3{Y: -1},
	)

	if o.trim {
		baseH, crownH, trimD := mwllTrimDims(o)
		casingW := math.Min(0.08, (hw-how)*0.5)

		// Baseboard splits around the doorway opening.
		mwllAddHorizontalMolding(trim, -hw, -how, 0, baseH, ht, trimD)
		mwllAddHorizontalMolding(trim, how, hw, 0, baseH, ht, trimD)
		// Continuous crown molding across the top.
		mwllAddHorizontalMolding(trim, -hw, hw, o.height-crownH, o.height, ht, trimD)

		// Door frame casing (left jamb, right jamb, and header casing).
		topY := math.Min(oh+casingW, o.height)
		mwllAddHorizontalMolding(trim, -how-casingW, -how, 0, topY, ht, trimD)
		mwllAddHorizontalMolding(trim, how, how+casingW, 0, topY, ht, trimD)
		if topY > oh {
			mwllAddHorizontalMolding(trim, -how, how, oh, topY, ht, trimD)
		}
	}
}

func mwllBuildWindow(wall, trim *mwllBuilder, o mwllResolvedOpts) {
	hw := o.width * 0.5
	ht := o.thickness * 0.5
	how := o.openingWidth * 0.5
	sill := o.sillHeight
	top := sill + o.openingHeight

	// Bottom sill section (when sill > 0).
	if sill > 0 {
		sillMask := mwllFaceAll &^ mwllFacePosY
		wall.addBoxFaces(-hw, hw, 0, sill, -ht, ht, sillMask)
		// Exposed window sill ledge (+Y over the opening).
		wall.AddQuad(
			math3d.Vec3{X: float32(-how), Y: float32(sill), Z: float32(ht)},
			math3d.Vec3{X: float32(how), Y: float32(sill), Z: float32(ht)},
			math3d.Vec3{X: float32(how), Y: float32(sill), Z: float32(-ht)},
			math3d.Vec3{X: float32(-how), Y: float32(sill), Z: float32(-ht)},
			math3d.Vec3{Y: 1},
		)
	}

	// Left and right window pillars.
	pillarMask := mwllFacePosZ | mwllFaceNegZ | mwllFacePosX | mwllFaceNegX
	if sill == 0 {
		pillarMask |= mwllFaceNegY
	}
	wall.addBoxFaces(-hw, -how, sill, top, -ht, ht, pillarMask)
	wall.addBoxFaces(how, hw, sill, top, -ht, ht, pillarMask)

	// Top header above window.
	headerMask := mwllFaceAll &^ mwllFaceNegY
	wall.addBoxFaces(-hw, hw, top, o.height, -ht, ht, headerMask)
	wall.AddQuad(
		math3d.Vec3{X: float32(-how), Y: float32(top), Z: float32(-ht)},
		math3d.Vec3{X: float32(how), Y: float32(top), Z: float32(-ht)},
		math3d.Vec3{X: float32(how), Y: float32(top), Z: float32(ht)},
		math3d.Vec3{X: float32(-how), Y: float32(top), Z: float32(ht)},
		math3d.Vec3{Y: -1},
	)

	if o.trim {
		baseH, crownH, trimD := mwllTrimDims(o)
		casingW := math.Min(0.08, (hw-how)*0.5)

		// Baseboard (continuous if sill >= baseH, otherwise split).
		if sill >= baseH {
			mwllAddHorizontalMolding(trim, -hw, hw, 0, baseH, ht, trimD)
		} else {
			mwllAddHorizontalMolding(trim, -hw, -how, 0, baseH, ht, trimD)
			mwllAddHorizontalMolding(trim, how, hw, 0, baseH, ht, trimD)
		}
		// Crown molding.
		mwllAddHorizontalMolding(trim, -hw, hw, o.height-crownH, o.height, ht, trimD)

		// Window frame casing around all four sides.
		botY := math.Max(0, sill-casingW)
		topY := math.Min(o.height, top+casingW)
		mwllAddHorizontalMolding(trim, -how-casingW, -how, botY, topY, ht, trimD)
		mwllAddHorizontalMolding(trim, how, how+casingW, botY, topY, ht, trimD)
		if topY > top {
			mwllAddHorizontalMolding(trim, -how, how, top, topY, ht, trimD)
		}
		if sill > botY {
			mwllAddHorizontalMolding(trim, -how, how, botY, sill, ht, trimD)
		}
	}
}

func mwllBuildArchway(wall, trim *mwllBuilder, o mwllResolvedOpts) {
	hw := o.width * 0.5
	ht := o.thickness * 0.5
	r := o.openingWidth * 0.5
	springY := o.openingHeight - r

	// Lower vertical pillars below the arch spring line.
	if springY > 0 {
		pillarMask := mwllFaceAll &^ mwllFacePosY
		wall.addBoxFaces(-hw, -r, 0, springY, -ht, ht, pillarMask)
		wall.addBoxFaces(r, hw, 0, springY, -ht, ht, pillarMask)
	}

	// Upper side panels beside the semicircle (X in [-hw, -r] and [r, hw], Y in [springY, Height]).
	sideMask := mwllFacePosZ | mwllFaceNegZ
	if springY == 0 {
		sideMask |= mwllFaceNegY
	}
	wall.addBoxFaces(-hw, -r, springY, o.height, -ht, ht, sideMask|mwllFaceNegX)
	wall.addBoxFaces(r, hw, springY, o.height, -ht, ht, sideMask|mwllFacePosX)

	// Top face (+Y) spanning the entire wall width.
	wall.AddQuad(
		math3d.Vec3{X: float32(-hw), Y: float32(o.height), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(o.height), Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(o.height), Z: float32(-ht)},
		math3d.Vec3{X: float32(-hw), Y: float32(o.height), Z: float32(-ht)},
		math3d.Vec3{Y: 1},
	)

	// Semicircular arch spandrel (front/back) and curved intrados underside.
	fht := float32(ht)
	fH := float32(o.height)
	for i := range mwllArchSegs {
		a0 := math.Pi * float64(i) / float64(mwllArchSegs)
		a1 := math.Pi * float64(i+1) / float64(mwllArchSegs)
		x0, y0 := r*math.Cos(a0), springY+r*math.Sin(a0)
		x1, y1 := r*math.Cos(a1), springY+r*math.Sin(a1)

		fx0, fy0 := float32(x0), float32(y0)
		fx1, fy1 := float32(x1), float32(y1)

		// Front (+Z) spandrel quad from arch curve up to top edge.
		wall.AddQuad(
			math3d.Vec3{X: fx1, Y: fy1, Z: fht},
			math3d.Vec3{X: fx0, Y: fy0, Z: fht},
			math3d.Vec3{X: fx0, Y: fH, Z: fht},
			math3d.Vec3{X: fx1, Y: fH, Z: fht},
			math3d.Vec3{Z: 1},
		)
		// Back (-Z) spandrel quad.
		wall.AddQuad(
			math3d.Vec3{X: fx0, Y: fy0, Z: -fht},
			math3d.Vec3{X: fx1, Y: fy1, Z: -fht},
			math3d.Vec3{X: fx1, Y: fH, Z: -fht},
			math3d.Vec3{X: fx0, Y: fH, Z: -fht},
			math3d.Vec3{Z: -1},
		)

		// Arch intrados (inner underside facing toward arch center).
		mid := 0.5 * (a0 + a1)
		inN := math3d.Vec3{X: float32(-math.Cos(mid)), Y: float32(-math.Sin(mid)), Z: 0}
		wall.AddQuad(
			math3d.Vec3{X: fx0, Y: fy0, Z: fht},
			math3d.Vec3{X: fx1, Y: fy1, Z: fht},
			math3d.Vec3{X: fx1, Y: fy1, Z: -fht},
			math3d.Vec3{X: fx0, Y: fy0, Z: -fht},
			inN,
		)
	}

	if o.trim {
		baseH, crownH, trimD := mwllTrimDims(o)
		casingW := math.Min(0.08, (hw-r)*0.5)

		// Baseboard split around the archway opening.
		mwllAddHorizontalMolding(trim, -hw, -r, 0, baseH, ht, trimD)
		mwllAddHorizontalMolding(trim, r, hw, 0, baseH, ht, trimD)
		// Continuous crown molding across the top.
		mwllAddHorizontalMolding(trim, -hw, hw, o.height-crownH, o.height, ht, trimD)

		// Vertical casings up to the spring line.
		if springY > 0 {
			mwllAddHorizontalMolding(trim, -r-casingW, -r, 0, springY, ht, trimD)
			mwllAddHorizontalMolding(trim, r, r+casingW, 0, springY, ht, trimD)
		}

		// Curved arch casing ring along both front and back faces.
		outerR := r + casingW
		fzFrontOut := float32(ht + trimD)
		fzFrontIn := float32(ht)
		fzBackOut := float32(-ht - trimD)
		fzBackIn := float32(-ht)

		for i := range mwllArchSegs {
			a0 := math.Pi * float64(i) / float64(mwllArchSegs)
			a1 := math.Pi * float64(i+1) / float64(mwllArchSegs)
			ix0, iy0 := r*math.Cos(a0), springY+r*math.Sin(a0)
			ix1, iy1 := r*math.Cos(a1), springY+r*math.Sin(a1)
			ox0, oy0 := outerR*math.Cos(a0), math.Min(o.height, springY+outerR*math.Sin(a0))
			ox1, oy1 := outerR*math.Cos(a1), math.Min(o.height, springY+outerR*math.Sin(a1))

			mid := 0.5 * (a0 + a1)
			outN := math3d.Vec3{X: float32(math.Cos(mid)), Y: float32(math.Sin(mid)), Z: 0}
			inN := math3d.Vec3{X: float32(-math.Cos(mid)), Y: float32(-math.Sin(mid)), Z: 0}

			// Front casing face (+Z)
			trim.AddQuad(
				math3d.Vec3{X: float32(ix1), Y: float32(iy1), Z: fzFrontOut},
				math3d.Vec3{X: float32(ix0), Y: float32(iy0), Z: fzFrontOut},
				math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: fzFrontOut},
				math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: fzFrontOut},
				math3d.Vec3{Z: 1},
			)
			// Front casing outer rim
			trim.AddQuad(
				math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: fzFrontOut},
				math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: fzFrontOut},
				math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: fzFrontIn},
				math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: fzFrontIn},
				outN,
			)
			// Front casing inner rim
			trim.AddQuad(
				math3d.Vec3{X: float32(ix0), Y: float32(iy0), Z: fzFrontOut},
				math3d.Vec3{X: float32(ix1), Y: float32(iy1), Z: fzFrontOut},
				math3d.Vec3{X: float32(ix1), Y: float32(iy1), Z: fzFrontIn},
				math3d.Vec3{X: float32(ix0), Y: float32(iy0), Z: fzFrontIn},
				inN,
			)

			// Back casing face (-Z)
			trim.AddQuad(
				math3d.Vec3{X: float32(ix0), Y: float32(iy0), Z: fzBackOut},
				math3d.Vec3{X: float32(ix1), Y: float32(iy1), Z: fzBackOut},
				math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: fzBackOut},
				math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: fzBackOut},
				math3d.Vec3{Z: -1},
			)
			// Back casing outer rim
			trim.AddQuad(
				math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: fzBackOut},
				math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: fzBackOut},
				math3d.Vec3{X: float32(ox1), Y: float32(oy1), Z: fzBackIn},
				math3d.Vec3{X: float32(ox0), Y: float32(oy0), Z: fzBackIn},
				outN,
			)
			// Back casing inner rim
			trim.AddQuad(
				math3d.Vec3{X: float32(ix1), Y: float32(iy1), Z: fzBackOut},
				math3d.Vec3{X: float32(ix0), Y: float32(iy0), Z: fzBackOut},
				math3d.Vec3{X: float32(ix0), Y: float32(iy0), Z: fzBackIn},
				math3d.Vec3{X: float32(ix1), Y: float32(iy1), Z: fzBackIn},
				inN,
			)
		}
	}
}

func mwllBuildCorner(wall, trim *mwllBuilder, o mwllResolvedOpts) {
	hw := o.width * 0.5
	ht := o.thickness * 0.5

	// Arm 1 along +X from -ht to +hw (omit +Z over [-ht, +ht] where Arm 2 joins).
	wall.addBoxFaces(-ht, hw, 0, o.height, -ht, ht, mwllFaceAll&^mwllFacePosZ)
	// Exposed +Z face of Arm 1 from +ht to +hw.
	wall.AddQuad(
		math3d.Vec3{X: float32(ht), Y: 0, Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: 0, Z: float32(ht)},
		math3d.Vec3{X: float32(hw), Y: float32(o.height), Z: float32(ht)},
		math3d.Vec3{X: float32(ht), Y: float32(o.height), Z: float32(ht)},
		math3d.Vec3{Z: 1},
	)

	// Arm 2 along +Z from +ht to +hw (omit -Z face where it meets the corner hub).
	wall.addBoxFaces(-ht, ht, 0, o.height, ht, hw, mwllFaceAll&^mwllFaceNegZ)

	if o.trim {
		baseH, crownH, trimD := mwllTrimDims(o)
		// Baseboard and crown along outer (-Z, -X) and inner (+Z, +X) corner faces.
		for _, band := range [][2]float64{{0, baseH}, {o.height - crownH, o.height}} {
			y0, y1 := band[0], band[1]
			// Outer -Z face along Arm 1 (extending to -ht-trimD at outer corner).
			trim.AddBox(-ht-trimD, hw, y0, y1, -ht-trimD, -ht)
			// Outer -X face along Arm 2 (starting at -ht so no overlap with -Z strip).
			trim.AddBox(-ht-trimD, -ht, y0, y1, -ht, hw)
			// Inner +Z face along Arm 1.
			trim.AddBox(ht, hw, y0, y1, ht, ht+trimD)
			// Inner +X face along Arm 2 (starting at ht+trimD to avoid overlap).
			trim.AddBox(ht, ht+trimD, y0, y1, ht+trimD, hw)
		}
	}
}

func mwllTrimDims(o mwllResolvedOpts) (baseH, crownH, trimD float64) {
	baseH = math.Min(0.12, o.height*0.12)
	crownH = math.Min(0.10, o.height*0.10)
	trimD = math.Min(0.025, o.thickness*0.2)
	return baseH, crownH, trimD
}

func mwllAddHorizontalMolding(trim *mwllBuilder, x0, x1, y0, y1, ht, trimD float64) {
	if x1 <= x0 || y1 <= y0 || trimD <= 0 {
		return
	}
	// Front (+Z) strip.
	trim.AddBox(x0, x1, y0, y1, ht, ht+trimD)
	// Back (-Z) strip.
	trim.AddBox(x0, x1, y0, y1, -ht-trimD, -ht)
}

func mwllAddStraightTrim(trim *mwllBuilder, x0, x1, height, ht float64, baseboard, crown bool) {
	baseH := math.Min(0.12, height*0.12)
	crownH := math.Min(0.10, height*0.10)
	trimD := math.Min(0.025, ht*0.4)
	if baseboard {
		mwllAddHorizontalMolding(trim, x0, x1, 0, baseH, ht, trimD)
	}
	if crown {
		mwllAddHorizontalMolding(trim, x0, x1, height-crownH, height, ht, trimD)
	}
}

func mwllCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

// BuildMeshWall generates a modular game-level wall piece as a scenemodel.Built
// together with its MeshWallReport.
func BuildMeshWall(opts MeshWallOptions) (*scenemodel.Built, MeshWallReport, error) {
	o, err := mwllResolveOptions(opts)
	if err != nil {
		return nil, MeshWallReport{}, err
	}

	wallB := mwllNewBuilder(o.uvScale)
	trimB := mwllNewBuilder(o.uvScale)

	switch o.style {
	case "solid":
		mwllBuildSolid(wallB, trimB, o)
	case "doorway":
		mwllBuildDoorway(wallB, trimB, o)
	case "window":
		mwllBuildWindow(wallB, trimB, o)
	case "archway":
		mwllBuildArchway(wallB, trimB, o)
	case "corner":
		mwllBuildCorner(wallB, trimB, o)
	}

	type mwllSlot struct {
		name      string
		builder   *mwllBuilder
		color     math3d.Vec4
		roughness float32
	}
	slots := []mwllSlot{
		{name: "wall", builder: wallB, color: o.wallColor, roughness: mwllWallRoughness},
	}
	if o.trim && len(trimB.idx) > 0 {
		slots = append(slots, mwllSlot{
			name:      "trim",
			builder:   trimB,
			color:     o.trimColor,
			roughness: mwllTrimRoughness,
		})
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	parts := make([]scenemodel.Part, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	for i, sl := range slots {
		mesh := render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		}
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  0,
			},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mwllCleanZero(bMin[axis])
		bMax[axis] = mwllCleanZero(bMax[axis])
	}

	nodeName := "wall_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshWallReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := MeshWallReport{
		Style:     o.style,
		Width:     o.width,
		Height:    o.height,
		Thickness: o.thickness,
		Trim:      o.trim,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, report, nil
}

// WriteMeshWallGLB generates a modular wall piece and writes it atomically as a GLB file.
func WriteMeshWallGLB(outPath string, opts MeshWallOptions) (MeshWallReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshWallReport{}, fmt.Errorf("meshwall: output path is required")
	}
	built, report, err := BuildMeshWall(opts)
	if err != nil {
		return MeshWallReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWallReport{}, fmt.Errorf("meshwall: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWallReport{}, err
	}
	if err := mwllWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWallReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mwllWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshwall-*.tmp")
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
