package authorsolidify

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
	mwndDefaultStyle        = "casement"
	mwndDefaultWidth        = 1.4
	mwndDefaultHeight       = 1.2
	mwndDefaultDepth        = 0.2
	mwndDefaultPanesX       = 2
	mwndDefaultPanesY       = 2
	mwndDefaultIncludeGlass = true
	mwndDefaultFrameColor   = "#5a4432"
	mwndDefaultGlassColor   = "#99cce6"

	mwndMinPanes = 1
	mwndMaxPanes = 8
)

// MeshWindowOptions configures BuildMeshWindow and WriteMeshWindowGLB.
type MeshWindowOptions struct {
	Style        string
	Width        float64
	Height       float64
	Depth        float64
	PanesX       int
	PanesY       int
	IncludeGlass bool
	FrameColor   string
	GlassColor   string
}

// DefaultMeshWindowOptions returns the default modular window generator options.
func DefaultMeshWindowOptions() MeshWindowOptions {
	return MeshWindowOptions{
		Style:        mwndDefaultStyle,
		Width:        mwndDefaultWidth,
		Height:       mwndDefaultHeight,
		Depth:        mwndDefaultDepth,
		PanesX:       mwndDefaultPanesX,
		PanesY:       mwndDefaultPanesY,
		IncludeGlass: mwndDefaultIncludeGlass,
		FrameColor:   mwndDefaultFrameColor,
		GlassColor:   mwndDefaultGlassColor,
	}
}

// MeshWindowReport summarizes a BuildMeshWindow or WriteMeshWindowGLB run.
type MeshWindowReport struct {
	Output       string     `json:"output,omitempty"`
	Style        string     `json:"style"`
	Width        float64    `json:"width"`
	Height       float64    `json:"height"`
	Depth        float64    `json:"depth"`
	PanesX       int        `json:"panesX"`
	PanesY       int        `json:"panesY"`
	IncludeGlass bool       `json:"includeGlass"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mwndNormalizedOpts struct {
	style        string
	width        float64
	height       float64
	depth        float64
	panesX       int
	panesY       int
	includeGlass bool
	frameColor   [3]float64
	glassColor   [3]float64
}

func mwndNormalizeOptions(opts MeshWindowOptions) (mwndNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwndDefaultStyle
	}
	switch style {
	case "casement", "arched", "shuttered", "industrial", "porthole":
	default:
		return mwndNormalizedOpts{}, fmt.Errorf("gen mesh window: unsupported style %q (want casement, arched, shuttered, industrial, or porthole)", opts.Style)
	}

	if !mwndIsFinite(opts.Width) || opts.Width <= 0 {
		return mwndNormalizedOpts{}, fmt.Errorf("gen mesh window: width must be finite and > 0, got %v", opts.Width)
	}
	if !mwndIsFinite(opts.Height) || opts.Height <= 0 {
		return mwndNormalizedOpts{}, fmt.Errorf("gen mesh window: height must be finite and > 0, got %v", opts.Height)
	}
	if !mwndIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mwndNormalizedOpts{}, fmt.Errorf("gen mesh window: depth must be finite and > 0, got %v", opts.Depth)
	}
	if opts.PanesX < mwndMinPanes || opts.PanesX > mwndMaxPanes {
		return mwndNormalizedOpts{}, fmt.Errorf("gen mesh window: panes-x must be in [%d, %d], got %d", mwndMinPanes, mwndMaxPanes, opts.PanesX)
	}
	if opts.PanesY < mwndMinPanes || opts.PanesY > mwndMaxPanes {
		return mwndNormalizedOpts{}, fmt.Errorf("gen mesh window: panes-y must be in [%d, %d], got %d", mwndMinPanes, mwndMaxPanes, opts.PanesY)
	}

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = mwndDefaultFrameColor
	}
	frameColor, err := mwndParseHexRGBLinear(frameHex)
	if err != nil {
		return mwndNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = mwndDefaultGlassColor
	}
	glassColor, err := mwndParseHexRGBLinear(glassHex)
	if err != nil {
		return mwndNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	return mwndNormalizedOpts{
		style:        style,
		width:        opts.Width,
		height:       opts.Height,
		depth:        opts.Depth,
		panesX:       opts.PanesX,
		panesY:       opts.PanesY,
		includeGlass: opts.IncludeGlass,
		frameColor:   frameColor,
		glassColor:   glassColor,
	}, nil
}

// BuildMeshWindow constructs a deterministic modular window scene model according to opts.
func BuildMeshWindow(opts MeshWindowOptions) (*scenemodel.Built, MeshWindowReport, error) {
	cfg, err := mwndNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWindowReport{}, err
	}

	frameBuf := &mwndMeshBuf{}
	sillBuf := &mwndMeshBuf{}
	glassBuf := &mwndMeshBuf{}

	switch cfg.style {
	case "casement":
		mwndBuildCasement(cfg, frameBuf, sillBuf, glassBuf)
	case "arched":
		mwndBuildArched(cfg, frameBuf, sillBuf, glassBuf)
	case "shuttered":
		mwndBuildShuttered(cfg, frameBuf, sillBuf, glassBuf)
	case "industrial":
		mwndBuildIndustrial(cfg, frameBuf, sillBuf, glassBuf)
	case "porthole":
		mwndBuildPorthole(cfg, frameBuf, sillBuf, glassBuf)
	}

	frameMat, sillMat, glassMat := mwndBuildMaterials(cfg)

	var parts []scenemodel.Part
	appendPart := func(buf *mwndMeshBuf, mat scenemodel.Material) {
		if len(buf.positions) == 0 || len(buf.indices) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: buf.positions,
				Normals:   buf.normals,
				UVs:       buf.uvs,
				Indices:   buf.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	appendPart(frameBuf, frameMat)
	appendPart(sillBuf, sillMat)
	if cfg.includeGlass {
		appendPart(glassBuf, glassMat)
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		pMin, pMax := mwndComputeBounds(p.Mesh.Positions)
		for k := 0; k < 3; k++ {
			if pMin[k] < bMin[k] {
				bMin[k] = pMin[k]
			}
			if pMax[k] > bMax[k] {
				bMax[k] = pMax[k]
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("window")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWindowReport{}, fmt.Errorf("gen mesh window: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"window": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "window",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshWindowReport{
		Style:        cfg.style,
		Width:        cfg.width,
		Height:       cfg.height,
		Depth:        cfg.depth,
		PanesX:       cfg.panesX,
		PanesY:       cfg.panesY,
		IncludeGlass: cfg.includeGlass,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mwndCleanVec3(bMin),
		BoundsMax:    mwndCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshWindowGLB generates a modular window mesh and writes it atomically to outPath.
func WriteMeshWindowGLB(outPath string, opts MeshWindowOptions) (MeshWindowReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWindowReport{}, errors.New("gen mesh window: output path is required")
	}

	built, rep, err := BuildMeshWindow(opts)
	if err != nil {
		return MeshWindowReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWindowReport{}, fmt.Errorf("gen mesh window: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWindowReport{}, fmt.Errorf("gen mesh window: mkdir: %w", err)
	}
	if err := mwndWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWindowReport{}, fmt.Errorf("gen mesh window: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwndBuildMaterials(cfg mwndNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	frameMetallic := float32(0.0)
	frameRoughness := float32(0.72)
	sillMetallic := float32(0.0)
	sillRoughness := float32(0.82)
	sillScale := 0.72

	switch cfg.style {
	case "industrial":
		frameMetallic = 0.75
		frameRoughness = 0.38
		sillMetallic = 0.25
		sillRoughness = 0.70
		sillScale = 0.65
	case "porthole":
		frameMetallic = 0.85
		frameRoughness = 0.32
		sillMetallic = 0.90
		sillRoughness = 0.28
		sillScale = 0.82
	}

	frameMat := scenemodel.Material{
		Name: "frame",
		BaseColor: math3d.Vec4{
			X: float32(cfg.frameColor[0]),
			Y: float32(cfg.frameColor[1]),
			Z: float32(cfg.frameColor[2]),
			W: 1.0,
		},
		Roughness: frameRoughness,
		Metallic:  frameMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	sillMat := scenemodel.Material{
		Name: "sill",
		BaseColor: math3d.Vec4{
			X: float32(cfg.frameColor[0] * sillScale),
			Y: float32(cfg.frameColor[1] * sillScale),
			Z: float32(cfg.frameColor[2] * sillScale),
			W: 1.0,
		},
		Roughness: sillRoughness,
		Metallic:  sillMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	glassMat := scenemodel.Material{
		Name: "glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: 0.35,
		},
		Roughness:   0.08,
		Metallic:    0.0,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	return frameMat, sillMat, glassMat
}

// mwndBuildCasement builds an outer wooden frame, protruding lower sill, grid mullions, and glass pane.
func mwndBuildCasement(cfg mwndNormalizedOpts, frameBuf, sillBuf, glassBuf *mwndMeshBuf) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	sillH := math.Min(h*0.08, 0.08)
	sillOverX := math.Min(w*0.06, 0.06)
	sillOverZ := d * 0.35
	ft := math.Min(math.Min(w, h)*0.08, 0.08)
	if sillH+2*ft >= h*0.8 {
		sillH = h * 0.08
		ft = h * 0.08
	}
	if 2*ft >= w*0.8 {
		ft = w * 0.08
	}

	// Protruding lower windowsill grounded at Y=0.
	sillBuf.AddBox(-w*0.5-sillOverX, 0, -d*0.5-sillOverZ, w*0.5+sillOverX, sillH, d*0.5+sillOverZ)

	// Outer frame rails and jambs.
	frameBuf.AddBox(-w*0.5, sillH, -d*0.5, w*0.5, sillH+ft, d*0.5)
	frameBuf.AddBox(-w*0.5, h-ft, -d*0.5, w*0.5, h, d*0.5)
	frameBuf.AddBox(-w*0.5, sillH+ft, -d*0.5, -w*0.5+ft, h-ft, d*0.5)
	frameBuf.AddBox(w*0.5-ft, sillH+ft, -d*0.5, w*0.5, h-ft, d*0.5)

	ix0, ix1 := -w*0.5+ft, w*0.5-ft
	iy0, iy1 := sillH+ft, h-ft

	mt := ft * 0.42
	md := d * 0.45
	mwndAddRectMullions(frameBuf, ix0, ix1, iy0, iy1, cfg.panesX, cfg.panesY, mt, md)

	if cfg.includeGlass {
		gd := d * 0.12
		glassBuf.AddBox(ix0, iy0, -gd*0.5, ix1, iy1, gd*0.5)
	}
}

// mwndBuildArched builds a rectangular lower frame topped by a semicircular/elliptical arch,
// radial and grid mullions, a protruding sill, and arched glass.
func mwndBuildArched(cfg mwndNormalizedOpts, frameBuf, sillBuf, glassBuf *mwndMeshBuf) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	sillH := math.Min(h*0.07, 0.08)
	sillOverX := math.Min(w*0.06, 0.06)
	sillOverZ := d * 0.35
	ft := math.Min(math.Min(w, h)*0.08, 0.08)
	if sillH+2*ft >= h*0.75 {
		sillH = h * 0.07
		ft = h * 0.07
	}
	if 2*ft >= w*0.75 {
		ft = w * 0.08
	}

	rx := w * 0.5
	ry := rx
	minLowerH := sillH + ft*2.0
	if h-ry < minLowerH {
		ry = math.Max((h-sillH)*0.45, ft*1.5)
		if h-ry < sillH+ft {
			ry = (h - sillH - ft) * 0.5
		}
	}
	springY := h - ry

	// Protruding windowsill grounded at Y=0.
	sillBuf.AddBox(-w*0.5-sillOverX, 0, -d*0.5-sillOverZ, w*0.5+sillOverX, sillH, d*0.5+sillOverZ)

	// Lower frame: bottom rail, left/right jambs up to springY, and transom bar at springY.
	frameBuf.AddBox(-w*0.5, sillH, -d*0.5, w*0.5, sillH+ft, d*0.5)
	if springY > sillH+ft {
		frameBuf.AddBox(-w*0.5, sillH+ft, -d*0.5, -w*0.5+ft, springY, d*0.5)
		frameBuf.AddBox(w*0.5-ft, sillH+ft, -d*0.5, w*0.5, springY, d*0.5)
	}

	mt := ft * 0.42
	md := d * 0.45
	// Transom bar across spring line.
	frameBuf.AddBox(-w*0.5+ft, springY-mt*0.5, -md*0.5, w*0.5-ft, springY+mt*0.5, md*0.5)

	// Semicircular/elliptical arch frame ring from angle 0 to Pi.
	const archSegs = 20
	innerRX := math.Max(rx-ft, rx*0.2)
	innerRY := math.Max(ry-ft, ry*0.2)
	frameBuf.addEllipticalArcRing(0, springY, rx, ry, innerRX, innerRY, -d*0.5, d*0.5, 0, math.Pi, archSegs)

	// Lower rectangular mullions.
	ix0, ix1 := -w*0.5+ft, w*0.5-ft
	iy0, iy1 := sillH+ft, springY-mt*0.5
	if iy1 > iy0 {
		mwndAddRectMullions(frameBuf, ix0, ix1, iy0, iy1, cfg.panesX, cfg.panesY, mt, md)
	}

	// Radial fanlight mullions in the arch.
	spokes := cfg.panesX
	if spokes < 2 {
		spokes = 2
	}
	for i := 1; i < spokes; i++ {
		angle := math.Pi * float64(i) / float64(spokes)
		ex := innerRX * math.Cos(angle)
		ey := innerRY * math.Sin(angle)
		mwndAddBarBetween(frameBuf, [3]float64{0, springY, 0}, [3]float64{ex, springY + ey, 0}, mt*0.85, md*0.85)
	}
	// Concentric inner mini-arch hub when PanesY >= 2.
	if cfg.panesY >= 2 {
		hubOuterRX := innerRX * 0.48
		hubOuterRY := innerRY * 0.48
		hubInnerRX := math.Max(hubOuterRX-mt*0.8, hubOuterRX*0.5)
		hubInnerRY := math.Max(hubOuterRY-mt*0.8, hubOuterRY*0.5)
		frameBuf.addEllipticalArcRing(0, springY, hubOuterRX, hubOuterRY, hubInnerRX, hubInnerRY, -md*0.45, md*0.45, 0, math.Pi, 14)
	}

	if cfg.includeGlass {
		gd := d * 0.12
		if springY > sillH+ft {
			glassBuf.AddBox(ix0, sillH+ft, -gd*0.5, ix1, springY, gd*0.5)
		}
		glassBuf.addEllipticalFanDisc(0, springY, innerRX, innerRY, -gd*0.5, gd*0.5, 0, math.Pi, archSegs)
	}
}

// mwndBuildShuttered builds a casement window flanked by hinged left and right slatted wooden shutters.
func mwndBuildShuttered(cfg mwndNormalizedOpts, frameBuf, sillBuf, glassBuf *mwndMeshBuf) {
	mwndBuildCasement(cfg, frameBuf, sillBuf, glassBuf)

	w, h, d := cfg.width, cfg.height, cfg.depth
	sillH := math.Min(h*0.08, 0.08)
	if sillH >= h*0.4 {
		sillH = h * 0.08
	}

	shutterW := w * 0.46
	shutterH := h - sillH
	shutterD := math.Max(d*0.24, 0.025)
	stileW := math.Min(shutterW*0.16, 0.06)
	railH := math.Min(shutterH*0.08, 0.06)

	// Open outward at 15 degrees toward +Z so shutters read cleanly in 3D.
	openAngle := 15.0 * math.Pi / 180.0
	hingeZ := d * 0.5

	for _, side := range []float64{-1.0, 1.0} {
		// Pivot at outer vertical edge of window frame: x = side * w/2, z = hingeZ.
		// Shutter extends away from center along dirX, slightly tilted toward +Z.
		dirX := [3]float64{side * math.Cos(openAngle), 0, math.Sin(openAngle)}
		dirY := [3]float64{0, 1, 0}
		// Outward front normal of shutter: cross(dirX, dirY) for right shutter, flipped for left to stay right-handed.
		var dirZ [3]float64
		if side > 0 {
			dirZ = mwndCross3(dirX, dirY)
		} else {
			dirZ = mwndCross3(dirY, dirX)
		}
		dirZ = mwndNorm3(dirZ)

		pivot := [3]float64{side * w * 0.5, sillH, hingeZ}

		// Helper to place a box in shutter-local coordinates: u in [0, shutterW], v in [0, shutterH], t in [-shutterD/2, shutterD/2].
		addShutterBox := func(buf *mwndMeshBuf, u0, v0, t0, u1, v1, t1 float64) {
			uc := (u0 + u1) * 0.5
			vc := (v0 + v1) * 0.5
			tc := (t0 + t1) * 0.5
			c := [3]float64{
				pivot[0] + dirX[0]*uc + dirY[0]*vc + dirZ[0]*tc,
				pivot[1] + dirX[1]*uc + dirY[1]*vc + dirZ[1]*tc,
				pivot[2] + dirX[2]*uc + dirY[2]*vc + dirZ[2]*tc,
			}
			// Ensure right-handed basis (axisX, axisY, axisZ).
			ax := dirX
			if side < 0 {
				ax = [3]float64{-dirX[0], -dirX[1], -dirX[2]}
			}
			buf.AddOrientedBox(c, ax, dirY, dirZ, (u1-u0)*0.5, (v1-v0)*0.5, (t1-t0)*0.5)
		}

		// Shutter perimeter: inner stile, outer stile, bottom rail, top rail.
		addShutterBox(frameBuf, 0, 0, -shutterD*0.5, stileW, shutterH, shutterD*0.5)
		addShutterBox(frameBuf, shutterW-stileW, 0, -shutterD*0.5, shutterW, shutterH, shutterD*0.5)
		addShutterBox(frameBuf, stileW, 0, -shutterD*0.5, shutterW-stileW, railH, shutterD*0.5)
		addShutterBox(frameBuf, stileW, shutterH-railH, -shutterD*0.5, shutterW-stileW, shutterH, shutterD*0.5)

		// Slatted horizontal louvers inside shutter.
		slatCount := cfg.panesY * 3
		if slatCount < 6 {
			slatCount = 6
		}
		innerV0 := railH
		innerV1 := shutterH - railH
		if innerV1 > innerV0 && shutterW > 2*stileW {
			step := (innerV1 - innerV0) / float64(slatCount)
			slatH := step * 0.58
			for i := 0; i < slatCount; i++ {
				vy0 := innerV0 + (float64(i)+0.5)*step - slatH*0.5
				vy1 := vy0 + slatH
				addShutterBox(frameBuf, stileW, vy0, -shutterD*0.32, shutterW-stileW, vy1, shutterD*0.32)
			}
		}

		// Two metallic/dark hinge straps on sill material for visual contrast.
		hingeH := math.Min(shutterH*0.06, 0.04)
		hingeW := stileW * 1.4
		for _, frac := range []float64{0.18, 0.82} {
			hv := shutterH * frac
			addShutterBox(sillBuf, -hingeW*0.25, hv-hingeH*0.5, shutterD*0.35, hingeW, hv+hingeH*0.5, shutterD*0.65)
		}
	}
}

// mwndBuildIndustrial builds a dark steel factory window with slim outer frame,
// recessed steel sash, fine grid mullions, and glass pane.
func mwndBuildIndustrial(cfg mwndNormalizedOpts, frameBuf, sillBuf, glassBuf *mwndMeshBuf) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	sillH := math.Min(h*0.05, 0.05)
	sillOverX := math.Min(w*0.03, 0.03)
	sillOverZ := d * 0.25
	ft := math.Min(math.Min(w, h)*0.05, 0.05)
	if sillH+2*ft >= h*0.8 {
		sillH = h * 0.05
		ft = h * 0.05
	}
	if 2*ft >= w*0.8 {
		ft = w * 0.05
	}

	// Low-profile industrial sill ledge grounded at Y=0.
	sillBuf.AddBox(-w*0.5-sillOverX, 0, -d*0.5-sillOverZ, w*0.5+sillOverX, sillH, d*0.5+sillOverZ)

	// Slim outer steel frame.
	frameBuf.AddBox(-w*0.5, sillH, -d*0.5, w*0.5, sillH+ft, d*0.5)
	frameBuf.AddBox(-w*0.5, h-ft, -d*0.5, w*0.5, h, d*0.5)
	frameBuf.AddBox(-w*0.5, sillH+ft, -d*0.5, -w*0.5+ft, h-ft, d*0.5)
	frameBuf.AddBox(w*0.5-ft, sillH+ft, -d*0.5, w*0.5, h-ft, d*0.5)

	// Inner recessed steel sash lip.
	lip := ft * 0.45
	lipD := d * 0.60
	ix0, ix1 := -w*0.5+ft, w*0.5-ft
	iy0, iy1 := sillH+ft, h-ft
	frameBuf.AddBox(ix0, iy0, -lipD*0.5, ix1, iy0+lip, lipD*0.5)
	frameBuf.AddBox(ix0, iy1-lip, -lipD*0.5, ix1, iy1, lipD*0.5)
	frameBuf.AddBox(ix0, iy0+lip, -lipD*0.5, ix0+lip, iy1-lip, lipD*0.5)
	frameBuf.AddBox(ix1-lip, iy0+lip, -lipD*0.5, ix1, iy1-lip, lipD*0.5)

	gx0, gx1 := ix0+lip, ix1-lip
	gy0, gy1 := iy0+lip, iy1-lip

	// Fine steel mullions.
	mt := ft * 0.34
	md := d * 0.36
	mwndAddRectMullions(frameBuf, gx0, gx1, gy0, gy1, cfg.panesX, cfg.panesY, mt, md)

	if cfg.includeGlass {
		gd := d * 0.10
		glassBuf.AddBox(gx0, gy0, -gd*0.5, gx1, gy1, gd*0.5)
	}
}

// mwndBuildPorthole builds a circular bolted bulkhead frame ring, cross-bars, and circular glass disc.
func mwndBuildPorthole(cfg mwndNormalizedOpts, frameBuf, sillBuf, glassBuf *mwndMeshBuf) {
	r := math.Min(cfg.width, cfg.height) * 0.5
	d := cfg.depth
	cy := r

	const ringSegs = 32 // Multiple of 4 so the bottom vertex lands cleanly at Y=0.
	innerR := r * 0.76
	bezelOuterR := innerR + (r-innerR)*0.38

	// Outer bulkhead flange ring.
	frameBuf.addEllipticalArcRing(0, cy, r, r, innerR, innerR, -d*0.5, d*0.5, 0, 2.0*math.Pi, ringSegs)
	// Raised inner bezel collar on both sides.
	frameBuf.addEllipticalArcRing(0, cy, bezelOuterR, bezelOuterR, innerR, innerR, -d*0.62, d*0.62, 0, 2.0*math.Pi, ringSegs)

	// Perimeter bolts on sill/trim material.
	boltCount := 8
	if c := (cfg.panesX + cfg.panesY) * 2; c > boltCount {
		boltCount = c
	}
	boltRingR := (r + bezelOuterR) * 0.5
	boltHalf := math.Min((r-bezelOuterR)*0.28, r*0.045)
	boltDepth := d * 0.14
	for i := 0; i < boltCount; i++ {
		angle := (2.0 * math.Pi * float64(i)) / float64(boltCount)
		bx := boltRingR * math.Cos(angle)
		by := cy + boltRingR*math.Sin(angle)
		// Front and back bolt heads.
		sillBuf.AddBox(bx-boltHalf, by-boltHalf, d*0.5, bx+boltHalf, by+boltHalf, d*0.5+boltDepth)
		sillBuf.AddBox(bx-boltHalf, by-boltHalf, -d*0.5-boltDepth, bx+boltHalf, by+boltHalf, -d*0.5)
	}

	// Cross-bars clipped to the inner circular opening.
	barT := math.Min(r*0.06, 0.04)
	barD := d * 0.36
	for i := 1; i < cfg.panesX; i++ {
		t := float64(i) / float64(cfg.panesX)
		x := -innerR + t*(2.0*innerR)
		spanSq := innerR*innerR - x*x
		if spanSq <= 1e-8 {
			continue
		}
		halfH := math.Sqrt(spanSq)
		frameBuf.AddBox(x-barT*0.5, cy-halfH, -barD*0.5, x+barT*0.5, cy+halfH, barD*0.5)
	}
	for j := 1; j < cfg.panesY; j++ {
		t := float64(j) / float64(cfg.panesY)
		yOff := -innerR + t*(2.0*innerR)
		spanSq := innerR*innerR - yOff*yOff
		if spanSq <= 1e-8 {
			continue
		}
		halfW := math.Sqrt(spanSq)
		frameBuf.AddBox(-halfW, cy+yOff-barT*0.5, -barD*0.5, halfW, cy+yOff+barT*0.5, barD*0.5)
	}

	if cfg.includeGlass {
		gd := d * 0.12
		glassBuf.addEllipticalFanDisc(0, cy, innerR, innerR, -gd*0.5, gd*0.5, 0, 2.0*math.Pi, ringSegs)
	}
}

func mwndAddRectMullions(buf *mwndMeshBuf, x0, x1, y0, y1 float64, panesX, panesY int, thickness, depth float64) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	spanX := x1 - x0
	spanY := y1 - y0
	for i := 1; i < panesX; i++ {
		cx := x0 + spanX*float64(i)/float64(panesX)
		buf.AddBox(cx-thickness*0.5, y0, -depth*0.5, cx+thickness*0.5, y1, depth*0.5)
	}
	for j := 1; j < panesY; j++ {
		cy := y0 + spanY*float64(j)/float64(panesY)
		buf.AddBox(x0, cy-thickness*0.5, -depth*0.5, x1, cy+thickness*0.5, depth*0.5)
	}
}

func mwndAddBarBetween(buf *mwndMeshBuf, p0, p1 [3]float64, thickness, depth float64) {
	dx := p1[0] - p0[0]
	dy := p1[1] - p0[1]
	dz := p1[2] - p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ax := [3]float64{dx / length, dy / length, dz / length}
	az := [3]float64{0, 0, 1}
	ay := mwndNorm3(mwndCross3(az, ax))
	az = mwndNorm3(mwndCross3(ax, ay))
	c := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	buf.AddOrientedBox(c, ax, ay, az, length*0.5, thickness*0.5, depth*0.5)
}

type mwndMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mwndMeshBuf) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mwndNorm3(mwndCross3(e1, e2))

	base := uint32(len(b.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	for i := 0; i < 4; i++ {
		b.positions = append(b.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mwndMeshBuf) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mwndNorm3(mwndCross3(e1, e2))

	base := uint32(len(b.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	for i := 0; i < 3; i++ {
		b.positions = append(b.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mwndMeshBuf) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	// Front (+Z)
	b.AddQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// Back (-Z)
	b.AddQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// Right (+X)
	b.AddQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// Left (-X)
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// Top (+Y)
	b.AddQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
	// Bottom (-Y)
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
}

func (b *mwndMeshBuf) AddOrientedBox(center, ax, ay, az [3]float64, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*sx*hx + ay[0]*sy*hy + az[0]*sz*hz,
			center[1] + ax[1]*sx*hx + ay[1]*sy*hy + az[1]*sz*hz,
			center[2] + ax[2]*sx*hx + ay[2]*sy*hy + az[2]*sz*hz,
		}
	}
	dx, dy, dz := 2*hx, 2*hy, 2*hz
	// +Z
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// -Z
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// +X
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1),
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// -X
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1),
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// +Y
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
	// -Y
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
}

func (b *mwndMeshBuf) addEllipticalArcRing(cx, cy, outerRX, outerRY, innerRX, innerRY, z0, z1, startAng, endAng float64, segs int) {
	if segs < 3 || z1 <= z0 || outerRX <= innerRX || outerRY <= innerRY {
		return
	}
	fullLoop := math.Abs((endAng-startAng)-2.0*math.Pi) < 1e-6
	dz := z1 - z0
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0f := [3]float64{cx + outerRX*c0, cy + outerRY*s0, z1}
		o1f := [3]float64{cx + outerRX*c1, cy + outerRY*s1, z1}
		i0f := [3]float64{cx + innerRX*c0, cy + innerRY*s0, z1}
		i1f := [3]float64{cx + innerRX*c1, cy + innerRY*s1, z1}

		o0b := [3]float64{cx + outerRX*c0, cy + outerRY*s0, z0}
		o1b := [3]float64{cx + outerRX*c1, cy + outerRY*s1, z0}
		i0b := [3]float64{cx + innerRX*c0, cy + innerRY*s0, z0}
		i1b := [3]float64{cx + innerRX*c1, cy + innerRY*s1, z0}

		// Front (+Z) face: CCW around +Z is i0f -> o0f -> o1f -> i1f.
		b.AddQuad(i0f, o0f, o1f, i1f, [2]float64{t0, 0}, [2]float64{t0, 1}, [2]float64{t1, 1}, [2]float64{t1, 0})
		// Back (-Z) face: CCW around -Z is o0b -> i0b -> i1b -> o1b.
		b.AddQuad(o0b, i0b, i1b, o1b, [2]float64{t0, 1}, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1})
		// Outer rim: outward normal points radially outward.
		b.AddQuad(o0b, o1b, o1f, o0f, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, dz}, [2]float64{t0, dz})
		// Inner rim: outward normal points radially inward toward center.
		b.AddQuad(i0f, i1f, i1b, i0b, [2]float64{t0, dz}, [2]float64{t1, dz}, [2]float64{t1, 0}, [2]float64{t0, 0})
	}

	if !fullLoop {
		// End caps for open arc (e.g., arched window).
		c0, s0 := math.Cos(startAng), math.Sin(startAng)
		c1, s1 := math.Cos(endAng), math.Sin(endAng)
		// Start cap (normal pointing backward along -tangent).
		b.AddQuad(
			[3]float64{cx + innerRX*c0, cy + innerRY*s0, z0},
			[3]float64{cx + outerRX*c0, cy + outerRY*s0, z0},
			[3]float64{cx + outerRX*c0, cy + outerRY*s0, z1},
			[3]float64{cx + innerRX*c0, cy + innerRY*s0, z1},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, dz}, [2]float64{0, dz},
		)
		// End cap (normal pointing forward along +tangent).
		b.AddQuad(
			[3]float64{cx + outerRX*c1, cy + outerRY*s1, z0},
			[3]float64{cx + innerRX*c1, cy + innerRY*s1, z0},
			[3]float64{cx + innerRX*c1, cy + innerRY*s1, z1},
			[3]float64{cx + outerRX*c1, cy + outerRY*s1, z1},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, dz}, [2]float64{0, dz},
		)
	}
}

func (b *mwndMeshBuf) addEllipticalFanDisc(cx, cy, rx, ry, z0, z1, startAng, endAng float64, segs int) {
	if segs < 3 || z1 <= z0 || rx <= 0 || ry <= 0 {
		return
	}
	cf := [3]float64{cx, cy, z1}
	cb := [3]float64{cx, cy, z0}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0f := [3]float64{cx + rx*c0, cy + ry*s0, z1}
		p1f := [3]float64{cx + rx*c1, cy + ry*s1, z1}
		p0b := [3]float64{cx + rx*c0, cy + ry*s0, z0}
		p1b := [3]float64{cx + rx*c1, cy + ry*s1, z0}

		uvC := [2]float64{0.5, 0.5}
		uv0 := [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}
		uv1 := [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}

		// Front (+Z) face: CCW is center -> p0f -> p1f.
		b.AddTri(cf, p0f, p1f, uvC, uv0, uv1)
		// Back (-Z) face: CCW is center -> p1b -> p0b.
		b.AddTri(cb, p1b, p0b, uvC, uv1, uv0)
	}
}

func mwndCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwndNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mwndComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mwndCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return v
}

func mwndCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwndCleanZero(v[0]), mwndCleanZero(v[1]), mwndCleanZero(v[2])}
}

func mwndIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwndParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mwndSRGBToLinear(float64(r) / 255.0),
		mwndSRGBToLinear(float64(g) / 255.0),
		mwndSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwndSRGBToLinear(c float64) float64 {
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

func mwndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwindow-*.tmp")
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
