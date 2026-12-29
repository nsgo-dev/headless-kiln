package meshfo

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mffdDefaultStyle  = "gate"
	mffdDefaultActive = true
	mffdDefaultSeed   = int64(1)
)

var MeshforcefieldCommand = &clikit.Command{
	Name:    "meshforcefield",
	Summary: "Generate procedural sci-fi energy barrier gate, tactical deployable cover, and security laser grid doorway GLBs (gate, cover, lasergrid)",
	Define:  mffdDefine,
}

type mffdOptions struct {
	Style       string
	Width       float64
	Height      float64
	Depth       float64
	Active      bool
	EnergyColor string
	FrameColor  string
	Seed        int64
}

type mffdReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Depth       float64    `json:"depth"`
	Active      bool       `json:"active"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mffdResult struct {
	clikit.Result
	mffdReport
}

func mffdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		style       string
		width       float64
		height      float64
		depth       float64
		active      bool
		energyColor string
		frameColor  string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mffdDefaultStyle, "forcefield `style`: gate, cover, or lasergrid")
	fs.Float64Var(&width, "width", 0, "overall barrier `width` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall barrier `height` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "base or frame `depth` in meters (0 uses style default)")
	fs.BoolVar(&active, "active", mffdDefaultActive, "generate glowing energy barrier field or security laser beams")
	fs.StringVar(&energyColor, "energy-color", "", "optional energy field or laser `#RRGGBB` hex color override")
	fs.StringVar(&frameColor, "frame-color", "", "optional armor frame `#RRGGBB` hex color override")
	fs.Int64Var(&seed, "seed", mffdDefaultSeed, "deterministic PRNG `seed` for panel and emitter micro-detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh forcefield takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh forcefield needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mffdValidStyle(style) {
			return clikit.Usagef("-style must be gate, cover, or lasergrid, got %q", style)
		}

		if !mffdIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mffdIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mffdIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}

		opts := mffdOptions{
			Style:       style,
			Width:       width,
			Height:      height,
			Depth:       depth,
			Active:      active,
			EnergyColor: energyColor,
			FrameColor:  frameColor,
			Seed:        seed,
		}

		rep, err := mffdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mffdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshforcefield"},
			mffdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, height=%.2f, depth=%.2f, active=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Active, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mffdValidStyle(style string) bool {
	switch style {
	case "gate", "cover", "lasergrid":
		return true
	default:
		return false
	}
}

func mffdDefaultDims(style string) (width, height, depth float64) {
	switch style {
	case "cover":
		return 2.2, 1.18, 0.56
	case "lasergrid":
		return 2.6, 2.8, 0.62
	default: // gate
		return 3.2, 2.7, 0.68
	}
}

// ============================================================================
// Material Slots & PBR Palette
// ============================================================================

type mffdMatSlot int

const (
	mffdMatArmor mffdMatSlot = iota
	mffdMatTitanium
	mffdMatDarkMetal
	mffdMatHazardYellow
	mffdMatHazardBlack
	mffdMatBeacon
	mffdMatEnergyField
	mffdMatEnergyCore
	mffdMatCount
)

func mffdBuildMaterials(style, energyHex, frameHex string) ([mffdMatCount]scenemodel.Material, error) {
	armorCol := mffdRGB(0x2c, 0x33, 0x3d)
	if strings.TrimSpace(frameHex) != "" {
		parsed, err := mffdParseHexColor(frameHex)
		if err != nil {
			return [mffdMatCount]scenemodel.Material{}, diag.Usagef("-frame-color: %v", err)
		}
		armorCol = parsed
	}

	var energyCol [3]float64
	switch style {
	case "lasergrid":
		energyCol = mffdRGB(0xff, 0x1e, 0x2d)
	case "cover":
		energyCol = mffdRGB(0x1e, 0xe2, 0xff)
	default: // gate
		energyCol = mffdRGB(0x14, 0xd4, 0xff)
	}
	if strings.TrimSpace(energyHex) != "" {
		parsed, err := mffdParseHexColor(energyHex)
		if err != nil {
			return [mffdMatCount]scenemodel.Material{}, diag.Usagef("-energy-color: %v", err)
		}
		energyCol = parsed
	}

	titaniumCol := mffdRGB(0x82, 0x8d, 0x9b)
	darkMetalCol := mffdRGB(0x18, 0x1c, 0x22)
	hazardYellowCol := mffdRGB(0xec, 0xb6, 0x0c)
	hazardBlackCol := mffdRGB(0x13, 0x15, 0x18)
	beaconCol := mffdRGB(0xff, 0x98, 0x10)

	fieldAlpha := float32(0.32)
	fieldEmissiveGain := float32(1.35)
	if style == "lasergrid" {
		fieldAlpha = 0.14
		fieldEmissiveGain = 1.15
	}

	mats := [mffdMatCount]scenemodel.Material{
		mffdMatArmor: {
			Name:      "forcefield_armor",
			BaseColor: math3d.Vec4{X: float32(armorCol[0]), Y: float32(armorCol[1]), Z: float32(armorCol[2]), W: 1},
			Metallic:  0.82,
			Roughness: 0.38,
		},
		mffdMatTitanium: {
			Name:      "forcefield_titanium",
			BaseColor: math3d.Vec4{X: float32(titaniumCol[0]), Y: float32(titaniumCol[1]), Z: float32(titaniumCol[2]), W: 1},
			Metallic:  0.88,
			Roughness: 0.27,
		},
		mffdMatDarkMetal: {
			Name:      "forcefield_dark_metal",
			BaseColor: math3d.Vec4{X: float32(darkMetalCol[0]), Y: float32(darkMetalCol[1]), Z: float32(darkMetalCol[2]), W: 1},
			Metallic:  0.52,
			Roughness: 0.58,
		},
		mffdMatHazardYellow: {
			Name:      "forcefield_hazard_yellow",
			BaseColor: math3d.Vec4{X: float32(hazardYellowCol[0]), Y: float32(hazardYellowCol[1]), Z: float32(hazardYellowCol[2]), W: 1},
			Metallic:  0.14,
			Roughness: 0.42,
		},
		mffdMatHazardBlack: {
			Name:      "forcefield_hazard_black",
			BaseColor: math3d.Vec4{X: float32(hazardBlackCol[0]), Y: float32(hazardBlackCol[1]), Z: float32(hazardBlackCol[2]), W: 1},
			Metallic:  0.12,
			Roughness: 0.56,
		},
		mffdMatBeacon: {
			Name:      "forcefield_beacon",
			BaseColor: math3d.Vec4{X: float32(beaconCol[0]), Y: float32(beaconCol[1]), Z: float32(beaconCol[2]), W: 1},
			Emissive:  math3d.Vec3{X: float32(beaconCol[0] * 1.9), Y: float32(beaconCol[1] * 1.9), Z: float32(beaconCol[2] * 1.9)},
			Metallic:  0.10,
			Roughness: 0.20,
		},
		mffdMatEnergyField: {
			Name:        "forcefield_energy_field",
			BaseColor:   math3d.Vec4{X: float32(energyCol[0]), Y: float32(energyCol[1]), Z: float32(energyCol[2]), W: fieldAlpha},
			Emissive:    math3d.Vec3{X: float32(energyCol[0]) * fieldEmissiveGain, Y: float32(energyCol[1]) * fieldEmissiveGain, Z: float32(energyCol[2]) * fieldEmissiveGain},
			Metallic:    0.04,
			Roughness:   0.12,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		mffdMatEnergyCore: {
			Name:      "forcefield_energy_core",
			BaseColor: math3d.Vec4{X: float32(energyCol[0]), Y: float32(energyCol[1]), Z: float32(energyCol[2]), W: 1},
			Emissive:  math3d.Vec3{X: float32(energyCol[0] * 2.4), Y: float32(energyCol[1] * 2.4), Z: float32(energyCol[2] * 2.4)},
			Metallic:  0.02,
			Roughness: 0.08,
		},
	}
	return mats, nil
}

// ============================================================================
// Builder Entrypoint & GLB Export
// ============================================================================

func mffdBuildForceField(opts mffdOptions) (*scenemodel.Built, mffdReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mffdDefaultStyle
	}
	if !mffdValidStyle(style) {
		return nil, mffdReport{}, fmt.Errorf("gen mesh forcefield: invalid style %q", style)
	}
	if !mffdIsFinite(opts.Width) || opts.Width < 0 {
		return nil, mffdReport{}, fmt.Errorf("gen mesh forcefield: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mffdIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mffdReport{}, fmt.Errorf("gen mesh forcefield: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mffdIsFinite(opts.Depth) || opts.Depth < 0 {
		return nil, mffdReport{}, fmt.Errorf("gen mesh forcefield: depth must be finite and >= 0, got %v", opts.Depth)
	}

	defW, defH, defD := mffdDefaultDims(style)
	w, h, d := opts.Width, opts.Height, opts.Depth
	if w == 0 {
		w = defW
	}
	if h == 0 {
		h = defH
	}
	if d == 0 {
		d = defD
	}
	resolved := opts
	resolved.Style = style
	resolved.Width = w
	resolved.Height = h
	resolved.Depth = d

	mats, err := mffdBuildMaterials(style, opts.EnergyColor, opts.FrameColor)
	if err != nil {
		return nil, mffdReport{}, err
	}

	b := mffdNewBuilder(opts.Seed)
	switch style {
	case "gate":
		mffdBuildStyleGate(b, resolved)
	case "cover":
		mffdBuildStyleCover(b, resolved)
	case "lasergrid":
		mffdBuildStyleLaserGrid(b, resolved)
	}

	b.ground()

	parts := make([]scenemodel.Part, 0, mffdMatCount)
	matNames := make([]string, 0, mffdMatCount)
	hasEmissive := false
	for slot := mffdMatSlot(0); slot < mffdMatCount; slot++ {
		sm := b.slots[slot]
		if len(sm.pos) == 0 || len(sm.idx) == 0 {
			continue
		}
		idx := len(parts)
		mat := mats[slot]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       sm.toMesh(),
			MeshID:     uint32(idx),
			MaterialID: uint32(idx),
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}
	if len(parts) == 0 {
		return nil, mffdReport{}, fmt.Errorf("gen mesh forcefield: style %q produced no geometry", style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("forcefield")
	if err := root.AddChild(node); err != nil {
		return nil, mffdReport{}, fmt.Errorf("gen mesh forcefield: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"forcefield": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "forcefield",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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

	rep := mffdReport{
		Style:       style,
		Width:       w,
		Height:      h,
		Depth:       d,
		Active:      opts.Active,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mffdCleanVec3(bMin),
		BoundsMax:   mffdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mffdWriteGLB(outPath string, opts mffdOptions) (mffdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mffdReport{}, errors.New("gen mesh forcefield: output path is required")
	}
	built, rep, err := mffdBuildForceField(opts)
	if err != nil {
		return mffdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mffdReport{}, fmt.Errorf("gen mesh forcefield: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mffdReport{}, fmt.Errorf("gen mesh forcefield: mkdir: %w", err)
	}
	if err := mffdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mffdReport{}, fmt.Errorf("gen mesh forcefield: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Gate — Twin Armored Emitter Pylons + Hex-Ribbed Energy Barrier
// ============================================================================

func mffdBuildStyleGate(b *mffdBuilder, opts mffdOptions) {
	w := opts.Width
	h := opts.Height
	d := opts.Depth

	pylonW := math.Max(0.28, math.Min(w*0.16, 0.56))
	pylonD := math.Max(0.32, d)
	innerHalfSpan := math.Max(0.25, w*0.5-pylonW)
	pylonCenterX := innerHalfSpan + pylonW*0.5

	// Seed-driven micro-variation in vent count and clamp rib spacing.
	ventCount := 5 + int(b.rng.nextUint64()%3)
	clampCount := 4 + int(b.rng.nextUint64()%3)
	hexPhaseX := (b.rng.float64() - 0.5) * 0.08

	// 1. Floor conduit rail & threshold ramp spanning between the pylons.
	railH := math.Min(0.085, h*0.045)
	railD := pylonD * 0.72
	// Main armored floor threshold plate.
	b.slot(mffdMatArmor).addBox(mffdVec3{0, railH * 0.5, 0}, mffdVec3{innerHalfSpan * 2.02, railH, railD})
	// Sloped front and rear threshold ramps for clean game-asset silhouette.
	rampD := pylonD * 0.16
	b.slot(mffdMatArmor).addWedge(
		mffdVec3{0, 0, railD * 0.5},
		innerHalfSpan*2.0, railH*0.85, rampD, 1,
	)
	b.slot(mffdMatArmor).addWedge(
		mffdVec3{0, 0, -railD * 0.5},
		innerHalfSpan*2.0, railH*0.85, rampD, -1,
	)
	// Central recessed dark emitter channel along floor rail.
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{0, railH + 0.006, 0}, mffdVec3{innerHalfSpan * 1.96, 0.022, railD * 0.28})
	if opts.Active {
		b.slot(mffdMatEnergyCore).addBox(mffdVec3{0, railH + 0.019, 0}, mffdVec3{innerHalfSpan * 1.94, 0.012, railD * 0.11})
	}
	// Brushed titanium conduit clamp ribs across floor rail.
	for i := 0; i < clampCount; i++ {
		t := float64(i+1) / float64(clampCount+1)
		cx := -innerHalfSpan + t*(innerHalfSpan*2.0)
		b.slot(mffdMatTitanium).addBox(mffdVec3{cx, railH + 0.012, railD * 0.24}, mffdVec3{0.075, 0.026, railD * 0.18})
		b.slot(mffdMatTitanium).addBox(mffdVec3{cx, railH + 0.012, -railD * 0.24}, mffdVec3{0.075, 0.026, railD * 0.18})
	}
	// Alternating hazard stripes along front and back floor rail margins.
	mffdAddHazardStrip(b, mffdVec3{0, railH + 0.004, railD * 0.42}, innerHalfSpan*1.88, 0.012, railD*0.10, 12, true)
	mffdAddHazardStrip(b, mffdVec3{0, railH + 0.004, -railD * 0.42}, innerHalfSpan*1.88, 0.012, railD*0.10, 12, true)

	// 2. Twin heavy armored emitter pylons (left = -1, right = +1).
	pylonBodyH := h * 0.88
	beaconBaseY := pylonBodyH + h*0.04
	for _, side := range []float64{-1, 1} {
		px := side * pylonCenterX
		inward := -side

		// Heavy stepped anchor plinth.
		plinthH := math.Min(0.24, h*0.11)
		b.slot(mffdMatArmor).addBox(mffdVec3{px, plinthH * 0.5, 0}, mffdVec3{pylonW * 1.18, plinthH, pylonD * 1.14})
		// Bolted titanium corner brackets at plinth base.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bx := px + sx*pylonW*0.54
				bz := sz * pylonD * 0.52
				b.slot(mffdMatTitanium).addBox(mffdVec3{bx, plinthH * 0.35, bz}, mffdVec3{0.06, plinthH * 0.7, 0.06})
			}
		}
		// Hazard caution collar on front and back of plinth.
		mffdAddHazardStrip(b, mffdVec3{px, plinthH * 0.65, pylonD * 0.58}, pylonW*1.06, plinthH*0.36, 0.024, 6, true)
		mffdAddHazardStrip(b, mffdVec3{px, plinthH * 0.65, -pylonD * 0.58}, pylonW*1.06, plinthH*0.36, 0.024, 6, true)

		// Lower armored column block.
		lowerH := (pylonBodyH - plinthH) * 0.55
		b.slot(mffdMatArmor).addBox(mffdVec3{px, plinthH + lowerH*0.5, 0}, mffdVec3{pylonW, lowerH, pylonD * 0.94})
		// Upper slightly tapered armored column block.
		upperH := (pylonBodyH - plinthH) * 0.45
		upperCenterY := plinthH + lowerH + upperH*0.5
		b.slot(mffdMatArmor).addBox(mffdVec3{px, upperCenterY, 0}, mffdVec3{pylonW * 0.88, upperH, pylonD * 0.84})

		// Brushed titanium mid-column armored collar belt.
		b.slot(mffdMatTitanium).addBox(mffdVec3{px, plinthH + lowerH, 0}, mffdVec3{pylonW * 1.05, 0.08, pylonD * 0.99})

		// Outer flank recessed cooling vent housing + slats.
		outerX := px + side*(pylonW*0.49)
		ventSpanH := (pylonBodyH - plinthH) * 0.62
		ventBaseY := plinthH + (pylonBodyH-plinthH)*0.18
		b.slot(mffdMatDarkMetal).addBox(mffdVec3{outerX, ventBaseY + ventSpanH*0.5, 0}, mffdVec3{0.04, ventSpanH, pylonD * 0.52})
		for vi := 0; vi < ventCount; vi++ {
			vt := float64(vi+1) / float64(ventCount+1)
			vy := ventBaseY + vt*ventSpanH
			b.slot(mffdMatTitanium).addBox(mffdVec3{outerX + side*0.022, vy, 0}, mffdVec3{0.032, 0.028, pylonD * 0.56})
		}

		// Inner vertical emitter channel & projector fins.
		innerFaceX := px + inward*(pylonW*0.47)
		emitMinY := railH + 0.08
		emitMaxY := pylonBodyH - 0.14
		emitH := emitMaxY - emitMinY
		b.slot(mffdMatDarkMetal).addBox(mffdVec3{innerFaceX, emitMinY + emitH*0.5, 0}, mffdVec3{0.06, emitH, pylonD * 0.36})
		if opts.Active {
			b.slot(mffdMatEnergyCore).addBox(mffdVec3{innerFaceX + inward*0.025, emitMinY + emitH*0.5, 0}, mffdVec3{0.025, emitH * 0.96, pylonD * 0.10})
		}
		finCount := 5
		for fi := 0; fi < finCount; fi++ {
			ft := float64(fi) / float64(finCount-1)
			fy := emitMinY + 0.06 + ft*(emitH-0.12)
			b.slot(mffdMatTitanium).addBox(mffdVec3{innerFaceX + inward*0.045, fy, 0}, mffdVec3{0.09, 0.045, pylonD * 0.44})
		}

		// Upper armored crown hood projecting slightly inward over the barrier.
		crownH := h * 0.075
		b.slot(mffdMatArmor).addBox(mffdVec3{px + inward*pylonW*0.10, pylonBodyH + crownH*0.45, 0}, mffdVec3{pylonW * 1.12, crownH, pylonD * 0.90})
		b.slot(mffdMatTitanium).addBox(mffdVec3{px + inward*pylonW*0.15, pylonBodyH + crownH*0.92, 0}, mffdVec3{pylonW * 0.94, 0.035, pylonD * 0.78})

		// Top caged warning beacon.
		beaconR := math.Min(0.085, pylonW*0.24)
		beaconH := math.Min(0.16, h*0.065)
		beaconY := beaconBaseY + crownH*0.55
		b.slot(mffdMatDarkMetal).addCylinder(mffdVec3{px, beaconY, 0}, beaconR*1.18, 0.045, 14)
		b.slot(mffdMatBeacon).addCylinder(mffdVec3{px, beaconY + 0.045, 0}, beaconR*0.86, beaconH*0.72, 14)
		b.slot(mffdMatBeacon).addDome(mffdVec3{px, beaconY + 0.045 + beaconH*0.72, 0}, beaconR*0.86, 14, 5)
		b.slot(mffdMatTitanium).addCylinder(mffdVec3{px, beaconY + 0.045 + beaconH*0.72 + beaconR*0.76, 0}, beaconR*0.58, 0.022, 12)
		for ci := 0; ci < 4; ci++ {
			ang := float64(ci) * math.Pi * 0.5
			cx := px + math.Cos(ang)*beaconR*1.04
			cz := math.Sin(ang) * beaconR * 1.04
			b.slot(mffdMatTitanium).addBox(mffdVec3{cx, beaconY + 0.045 + beaconH*0.45, cz}, mffdVec3{0.016, beaconH * 0.95, 0.016})
		}
	}

	// 3. Side keycard access terminal on the front-right side of the gate.
	termX := pylonCenterX + pylonW*0.36
	termZ := pylonD*0.56 + 0.16
	termH := math.Min(1.22, h*0.48)
	// Pedestal stanchion + armored base foot.
	b.slot(mffdMatArmor).addBox(mffdVec3{termX, 0.04, termZ}, mffdVec3{0.28, 0.08, 0.26})
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{termX, termH * 0.5, termZ}, mffdVec3{0.13, termH, 0.12})
	// Conduit pipe linking terminal back to right pylon.
	b.slot(mffdMatTitanium).addBeam(mffdVec3{termX, 0.18, termZ - 0.05}, mffdVec3{pylonCenterX + pylonW*0.25, 0.18, pylonD * 0.42}, 0.026, 8)
	// Angled titanium console head.
	headCenter := mffdVec3{termX, termH + 0.06, termZ + 0.02}
	b.slot(mffdMatTitanium).addOrientedBox(headCenter, mffdVec3{0.26, 0.22, 0.12}, -0.45, 0)
	b.slot(mffdMatDarkMetal).addOrientedBox(headCenter.add(mffdVec3{0, 0.02, 0.055}), mffdVec3{0.21, 0.16, 0.02}, -0.45, 0)
	if opts.Active {
		b.slot(mffdMatEnergyCore).addOrientedBox(headCenter.add(mffdVec3{-0.03, 0.035, 0.068}), mffdVec3{0.11, 0.08, 0.012}, -0.45, 0)
	}
	b.slot(mffdMatBeacon).addOrientedBox(headCenter.add(mffdVec3{0.065, 0.05, 0.068}), mffdVec3{0.035, 0.022, 0.012}, -0.45, 0)

	// 4. Translucent hexagonal-ribbed glowing energy barrier wall.
	if opts.Active {
		fieldMinX := -(innerHalfSpan + 0.02)
		fieldMaxX := innerHalfSpan + 0.02
		fieldMinY := railH + 0.025
		fieldMaxY := pylonBodyH - 0.08
		fieldW := fieldMaxX - fieldMinX
		fieldH := fieldMaxY - fieldMinY

		// Main translucent double-sided energy sheet.
		b.slot(mffdMatEnergyField).addDoubleSidedPanel(
			mffdVec3{fieldMinX, fieldMinY, 0},
			mffdVec3{fieldMaxX, fieldMinY, 0},
			mffdVec3{fieldMaxX, fieldMaxY, 0},
			mffdVec3{fieldMinX, fieldMaxY, 0},
		)

		// Top and bottom plasma containment rails.
		b.slot(mffdMatEnergyCore).addBox(mffdVec3{0, fieldMaxY, 0}, mffdVec3{fieldW, 0.032, 0.032})
		b.slot(mffdMatEnergyCore).addBox(mffdVec3{0, fieldMinY + 0.012, 0}, mffdVec3{fieldW, 0.024, 0.028})

		// 3D hexagonal energy lattice ribs across the barrier wall.
		hexR := math.Max(0.16, math.Min(0.28, math.Min(fieldW, fieldH)*0.13))
		mffdAddFlatHexGrid(b.slot(mffdMatEnergyCore), fieldMinX, fieldMaxX, fieldMinY, fieldMaxY, 0, hexR, 0.013, hexPhaseX)
	}
}

// ============================================================================
// Style 2: Cover — Tactical Deployable Curved Energy Cover Barrier
// ============================================================================

func mffdBuildStyleCover(b *mffdBuilder, opts mffdOptions) {
	w := opts.Width
	h := opts.Height
	d := opts.Depth

	// Curved tactical arc parameters (convex toward enemy +Z, concave toward defender -Z).
	arcSag := math.Min(d*0.58, w*0.18)
	baseH := math.Min(0.18, h*0.18)
	tiltBack := math.Min(0.14, h*0.11) // shield leans slightly backward at top

	// Helper evaluating the curved barrier center-line at u in [-1, 1].
	arcPoint := func(u, y, zOffset float64) mffdVec3 {
		x := u * (w * 0.48)
		z := arcSag*(1.0-u*u) + zOffset
		// Lean shield slightly backward (-Z) as Y rises above the base.
		if y > baseH {
			t := (y - baseH) / math.Max(0.1, h-baseH)
			z -= t * tiltBack
		}
		return mffdVec3{x, y, z}
	}

	// 1. Articulated 3-segment weighted folding base strip.
	segBounds := [][2]float64{{-1.0, -0.34}, {-0.34, 0.34}, {0.34, 1.0}}
	for si, sb := range segBounds {
		p0 := arcPoint(sb[0], 0, 0)
		p1 := arcPoint(sb[1], 0, 0)
		mid := p0.add(p1).scale(0.5)
		segLen := p1.sub(p0).length()
		yaw := math.Atan2(-(p1.Z - p0.Z), p1.X-p0.X)
		baseDepth := d * 0.44

		// Heavy armored base housing segment.
		b.slot(mffdMatArmor).addOrientedBox(mffdVec3{mid.X, baseH * 0.5, mid.Z}, mffdVec3{segLen * 0.98, baseH, baseDepth}, 0, yaw)
		// Top projector trough channel along base segment.
		b.slot(mffdMatDarkMetal).addOrientedBox(mffdVec3{mid.X, baseH + 0.01, mid.Z}, mffdVec3{segLen * 0.92, 0.03, baseDepth * 0.42}, 0, yaw)
		if opts.Active {
			b.slot(mffdMatEnergyCore).addOrientedBox(mffdVec3{mid.X, baseH + 0.025, mid.Z}, mffdVec3{segLen * 0.90, 0.014, baseDepth * 0.16}, 0, yaw)
		}

		// Front hazard caution bumper chevrons.
		nx := math.Sin(yaw)
		nz := math.Cos(yaw)
		frontOffset := baseDepth*0.51 + 0.01
		stripes := 4
		for k := 0; k < stripes; k++ {
			ft := (float64(k)+0.5)/float64(stripes) - 0.5
			sx := mid.X + math.Cos(yaw)*(ft*segLen*0.86) + nx*frontOffset
			sz := mid.Z - math.Sin(yaw)*(ft*segLen*0.86) + nz*frontOffset
			slot := mffdMatHazardYellow
			if (k+si)%2 == 1 {
				slot = mffdMatHazardBlack
			}
			b.slot(slot).addOrientedBox(mffdVec3{sx, baseH * 0.42, sz}, mffdVec3{segLen * 0.86 / float64(stripes), baseH * 0.42, 0.024}, 0, yaw)
		}

		// Stabilizer outrigger feet (front and rear).
		b.slot(mffdMatDarkMetal).addOrientedBox(mffdVec3{mid.X + nx*baseDepth*0.58, 0.028, mid.Z + nz*baseDepth*0.58}, mffdVec3{segLen * 0.36, 0.056, d * 0.22}, 0, yaw)
		b.slot(mffdMatDarkMetal).addOrientedBox(mffdVec3{mid.X - nx*baseDepth*0.64, 0.028, mid.Z - nz*baseDepth*0.64}, mffdVec3{segLen * 0.42, 0.056, d * 0.26}, 0, yaw)
	}

	// Folding titanium hinge knuckles at the two articulation joints.
	for _, ju := range []float64{-0.34, 0.34} {
		jp := arcPoint(ju, baseH*0.52, 0)
		b.slot(mffdMatTitanium).addCylinder(mffdVec3{jp.X, 0.01, jp.Z}, 0.055, baseH*1.04, 12)
		b.slot(mffdMatDarkMetal).addCylinder(mffdVec3{jp.X, baseH * 1.05, jp.Z}, 0.036, 0.024, 10)
	}

	// Rear defender-side battery/capacitor pack & carry handle.
	packZ := arcSag - d*0.36
	b.slot(mffdMatArmor).addBox(mffdVec3{0, baseH * 0.72, packZ}, mffdVec3{w * 0.24, baseH * 0.92, d * 0.28})
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{0, baseH * 0.72, packZ - d*0.145}, mffdVec3{w * 0.18, baseH * 0.56, 0.02})
	// Charge status indicator pips.
	pipCount := 3 + int(b.rng.nextUint64()%2)
	for i := 0; i < pipCount; i++ {
		px := (float64(i) - float64(pipCount-1)*0.5) * 0.055
		b.slot(mffdMatBeacon).addBox(mffdVec3{px, baseH*1.18 + 0.01, packZ}, mffdVec3{0.032, 0.018, 0.024})
	}
	// Titanium folding carry handle behind capacitor pack.
	b.slot(mffdMatTitanium).addBox(mffdVec3{0, baseH * 0.95, packZ - d*0.18}, mffdVec3{0.18, 0.024, 0.024})
	b.slot(mffdMatTitanium).addBox(mffdVec3{-0.08, baseH * 0.95, packZ - d*0.15}, mffdVec3{0.022, 0.024, 0.06})
	b.slot(mffdMatTitanium).addBox(mffdVec3{0.08, baseH * 0.95, packZ - d*0.15}, mffdVec3{0.022, 0.024, 0.06})

	// 2. Twin side projector pods at left and right arc tips.
	podH := math.Min(h*0.62, 0.74)
	podW := math.Max(0.16, w*0.09)
	podD := math.Max(0.24, d*0.52)
	for _, side := range []float64{-1, 1} {
		tip := arcPoint(side, 0, 0)
		podYaw := -side * 0.32
		// Armored projector pod body.
		b.slot(mffdMatArmor).addOrientedBox(mffdVec3{tip.X, podH * 0.5, tip.Z}, mffdVec3{podW, podH, podD}, 0, podYaw)
		// Brushed titanium upper projector cap & emitter cowling.
		b.slot(mffdMatTitanium).addOrientedBox(mffdVec3{tip.X, podH + 0.035, tip.Z}, mffdVec3{podW * 0.92, 0.07, podD * 0.88}, 0, podYaw)
		// Outer dark heat-sink vent block.
		b.slot(mffdMatDarkMetal).addOrientedBox(mffdVec3{tip.X + side*podW*0.52, podH * 0.54, tip.Z}, mffdVec3{0.03, podH * 0.56, podD * 0.54}, 0, podYaw)
		// Inward emitter fork lenses.
		inward := -side
		for _, fy := range []float64{podH * 0.36, podH * 0.74} {
			b.slot(mffdMatTitanium).addOrientedBox(mffdVec3{tip.X + inward*podW*0.54, fy, tip.Z}, mffdVec3{0.06, 0.055, podD * 0.44}, 0, podYaw)
			if opts.Active {
				b.slot(mffdMatEnergyCore).addOrientedBox(mffdVec3{tip.X + inward*podW*0.58, fy, tip.Z}, mffdVec3{0.02, 0.035, podD * 0.16}, 0, podYaw)
			}
		}
		// Top amber status beacon pip.
		b.slot(mffdMatBeacon).addCylinder(mffdVec3{tip.X, podH + 0.07, tip.Z}, 0.032, 0.042, 10)
	}

	// 3. Translucent curved cyan hex energy shield screen.
	if opts.Active {
		shieldMinY := baseH + 0.03
		shieldMaxY := h
		uSteps := 16
		vSteps := 6

		// Curved double-sided translucent energy membrane.
		mffdAddCurvedEnergySheet(b.slot(mffdMatEnergyField), arcPoint, -0.96, 0.96, shieldMinY, shieldMaxY, uSteps, vSteps)

		// Glowing upper and side containment plasma rails following the arc.
		for i := 0; i < uSteps; i++ {
			u0 := -0.96 + 1.92*float64(i)/float64(uSteps)
			u1 := -0.96 + 1.92*float64(i+1)/float64(uSteps)
			b.slot(mffdMatEnergyCore).addBeam(arcPoint(u0, shieldMaxY, 0), arcPoint(u1, shieldMaxY, 0), 0.015, 6)
			b.slot(mffdMatEnergyCore).addBeam(arcPoint(u0, shieldMinY, 0), arcPoint(u1, shieldMinY, 0), 0.012, 6)
		}
		for _, su := range []float64{-0.96, 0.96} {
			b.slot(mffdMatEnergyCore).addBeam(arcPoint(su, shieldMinY, 0), arcPoint(su, shieldMaxY, 0), 0.014, 6)
		}

		// Curved hexagonal energy lattice ribs conformed to the shield arc.
		hexPhase := (b.rng.float64() - 0.5) * 0.06
		mffdAddCurvedHexGrid(b.slot(mffdMatEnergyCore), arcPoint, -0.94, 0.94, shieldMinY+0.02, shieldMaxY-0.02, w, hexPhase)
	}
}

// ============================================================================
// Style 3: Lasergrid — High-Security Corridor Laser Grid Doorway
// ============================================================================

func mffdBuildStyleLaserGrid(b *mffdBuilder, opts mffdOptions) {
	w := opts.Width
	h := opts.Height
	d := opts.Depth

	jambW := math.Max(0.24, math.Min(w*0.14, 0.42))
	lintelH := math.Max(0.26, math.Min(h*0.13, 0.44))
	sillH := math.Min(0.075, h*0.04)
	innerHalfW := math.Max(0.35, w*0.5-jambW)
	innerTopY := math.Max(sillH+0.6, h-lintelH)
	jambCenterX := innerHalfW + jambW*0.5

	// 1. Floor threshold sill plate.
	b.slot(mffdMatArmor).addBox(mffdVec3{0, sillH * 0.5, 0}, mffdVec3{w * 1.02, sillH, d * 1.06})
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{0, sillH + 0.005, 0}, mffdVec3{innerHalfW * 1.98, 0.016, d * 0.28})
	mffdAddHazardStrip(b, mffdVec3{0, sillH + 0.004, d * 0.44}, innerHalfW*1.92, 0.012, d*0.10, 10, true)
	mffdAddHazardStrip(b, mffdVec3{0, sillH + 0.004, -d * 0.44}, innerHalfW*1.92, 0.012, d*0.10, 10, true)

	// 2. Heavy armored portal frame (left jamb, right jamb, upper lintel).
	for _, side := range []float64{-1, 1} {
		jx := side * jambCenterX
		b.slot(mffdMatArmor).addBox(mffdVec3{jx, sillH + (innerTopY-sillH)*0.5, 0}, mffdVec3{jambW, innerTopY - sillH, d})
		// Outer structural titanium ribs on jambs.
		for ri := 0; ri < 3; ri++ {
			ry := sillH + (innerTopY-sillH)*(0.22+float64(ri)*0.28)
			b.slot(mffdMatTitanium).addBox(mffdVec3{jx + side*jambW*0.48, ry, 0}, mffdVec3{0.04, 0.08, d * 1.04})
		}
		// Lower hazard caution bands on front & back faces of jambs.
		mffdAddHazardStrip(b, mffdVec3{jx, sillH + 0.28, d*0.5 + 0.012}, jambW*0.86, 0.14, 0.022, 4, true)
		mffdAddHazardStrip(b, mffdVec3{jx, sillH + 0.28, -d*0.5 - 0.012}, jambW*0.86, 0.14, 0.022, 4, true)

		// Recessed dark emitter channel on inner jamb face.
		inward := -side
		channelX := jx + inward*(jambW*0.47)
		b.slot(mffdMatDarkMetal).addBox(mffdVec3{channelX, sillH + (innerTopY-sillH)*0.5, 0}, mffdVec3{0.06, innerTopY - sillH - 0.08, d * 0.36})

		// Chamfered corner gusset plates at jamb-to-lintel junction.
		gussetX := side * (innerHalfW - 0.08)
		gussetY := innerTopY - 0.08
		b.slot(mffdMatTitanium).addOrientedBox(mffdVec3{gussetX, gussetY, 0}, mffdVec3{0.26, 0.07, d * 0.88}, 0, 0)
	}

	// Upper bulkhead lintel beam.
	b.slot(mffdMatArmor).addBox(mffdVec3{0, innerTopY + lintelH*0.5, 0}, mffdVec3{w * 1.04, lintelH, d * 1.04})
	b.slot(mffdMatTitanium).addBox(mffdVec3{0, h + 0.02, 0}, mffdVec3{w * 0.96, 0.04, d * 0.88})
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{0, innerTopY + 0.02, 0}, mffdVec3{innerHalfW * 1.94, 0.05, d * 0.34})
	// Overhead front warning status light bar.
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{0, innerTopY + lintelH*0.52, d*0.52 + 0.015}, mffdVec3{w * 0.42, 0.085, 0.035})
	b.slot(mffdMatBeacon).addBox(mffdVec3{0, innerTopY + lintelH*0.52, d*0.52 + 0.032}, mffdVec3{w * 0.34, 0.042, 0.016})

	// 3. Recessed emitter nozzles & glowing red security laser beams.
	horizCount := 5 + int(b.rng.nextUint64()%2) // 5 or 6 horizontal beams
	beamMinY := sillH + 0.24
	beamMaxY := innerTopY - 0.22
	beamYs := make([]float64, horizCount)
	for i := 0; i < horizCount; i++ {
		t := float64(i) / float64(horizCount-1)
		y := beamMinY + t*(beamMaxY-beamMinY)
		beamYs[i] = y
		// Emitter nozzle on left & receiver nozzle on right.
		for _, side := range []float64{-1, 1} {
			inward := -side
			nx := side * (innerHalfW - 0.01)
			b.slot(mffdMatTitanium).addBeam(mffdVec3{nx - inward*0.03, y, 0}, mffdVec3{nx + inward*0.055, y, 0}, 0.028, 10)
			if opts.Active {
				b.slot(mffdMatEnergyCore).addBeam(mffdVec3{nx + inward*0.045, y, 0}, mffdVec3{nx + inward*0.07, y, 0}, 0.016, 8)
			}
		}
		if opts.Active {
			// Primary horizontal laser beam.
			b.slot(mffdMatEnergyCore).addBeam(
				mffdVec3{-(innerHalfW - 0.05), y, 0},
				mffdVec3{innerHalfW - 0.05, y, 0},
				0.011, 8,
			)
		}
	}

	// Criss-cross diagonal security laser beams between upper/mid/lower nozzles.
	if opts.Active && horizCount >= 4 {
		diagPairs := [][2]int{
			{0, horizCount - 1},
			{horizCount - 1, 0},
			{1, horizCount - 2},
			{horizCount - 2, 1},
		}
		for idx, pair := range diagPairs {
			zOff := 0.045
			if idx%2 == 1 {
				zOff = -0.045
			}
			pA := mffdVec3{-(innerHalfW - 0.04), beamYs[pair[0]], zOff}
			pB := mffdVec3{innerHalfW - 0.04, beamYs[pair[1]], zOff}
			b.slot(mffdMatTitanium).addBeam(pA.add(mffdVec3{-0.03, 0, 0}), pA.add(mffdVec3{0.03, 0, 0}), 0.022, 8)
			b.slot(mffdMatTitanium).addBeam(pB.add(mffdVec3{0.03, 0, 0}), pB.add(mffdVec3{-0.03, 0, 0}), 0.022, 8)
			b.slot(mffdMatEnergyCore).addBeam(pA, pB, 0.0095, 8)
		}

		// Two vertical lintel-to-sill sentry beams.
		for _, vx := range []float64{-innerHalfW * 0.42, innerHalfW * 0.42} {
			b.slot(mffdMatTitanium).addCylinder(mffdVec3{vx, innerTopY - 0.04, 0}, 0.024, 0.05, 10)
			b.slot(mffdMatTitanium).addCylinder(mffdVec3{vx, sillH, 0}, 0.024, 0.03, 10)
			b.slot(mffdMatEnergyCore).addBeam(mffdVec3{vx, sillH + 0.02, 0}, mffdVec3{vx, innerTopY - 0.03, 0}, 0.0095, 8)
		}

		// Subtle translucent volumetric laser curtain shimmer plane.
		b.slot(mffdMatEnergyField).addDoubleSidedPanel(
			mffdVec3{-innerHalfW, sillH + 0.02, 0},
			mffdVec3{innerHalfW, sillH + 0.02, 0},
			mffdVec3{innerHalfW, innerTopY, 0},
			mffdVec3{-innerHalfW, innerTopY, 0},
		)
	}

	// 4. Overhead security sensor camera on front-center of lintel.
	camY := innerTopY + lintelH*0.16
	camZ := d*0.52 + 0.16
	// Articulated mount arm.
	b.slot(mffdMatTitanium).addBox(mffdVec3{0, innerTopY + lintelH*0.24, d*0.52 + 0.05}, mffdVec3{0.09, 0.09, 0.10})
	b.slot(mffdMatTitanium).addBeam(mffdVec3{0, innerTopY + lintelH*0.24, d*0.52 + 0.08}, mffdVec3{0, camY, camZ - 0.04}, 0.024, 8)
	// Camera armored body (tilted downward toward corridor floor).
	b.slot(mffdMatArmor).addOrientedBox(mffdVec3{0, camY, camZ}, mffdVec3{0.15, 0.11, 0.22}, 0.36, 0)
	b.slot(mffdMatDarkMetal).addOrientedBox(mffdVec3{0, camY + 0.045, camZ + 0.05}, mffdVec3{0.16, 0.022, 0.18}, 0.36, 0)
	// Cylindrical lens barrel & glowing tracking ring.
	lensStart := mffdVec3{0, camY - 0.032, camZ + 0.09}
	lensEnd := mffdVec3{0, camY - 0.058, camZ + 0.155}
	b.slot(mffdMatTitanium).addBeam(lensStart, lensEnd, 0.042, 12)
	b.slot(mffdMatBeacon).addBeam(lensEnd.add(mffdVec3{0, -0.004, 0.006}), lensEnd.add(mffdVec3{0, -0.008, 0.016}), 0.028, 12)

	// 5. Wall disarm keypad panel mounted on front-right jamb at chest height.
	kpX := jambCenterX
	kpY := math.Min(1.28, innerTopY*0.52)
	kpZ := d*0.5 + 0.028
	// Beveled titanium bezel & dark backing.
	b.slot(mffdMatTitanium).addBox(mffdVec3{kpX, kpY, kpZ}, mffdVec3{0.20, 0.30, 0.048})
	b.slot(mffdMatDarkMetal).addBox(mffdVec3{kpX, kpY, kpZ + 0.024}, mffdVec3{0.16, 0.26, 0.014})
	// Glowing status screen at top of keypad.
	if opts.Active {
		b.slot(mffdMatEnergyCore).addBox(mffdVec3{kpX, kpY + 0.075, kpZ + 0.033}, mffdVec3{0.12, 0.055, 0.010})
	} else {
		b.slot(mffdMatBeacon).addBox(mffdVec3{kpX, kpY + 0.075, kpZ + 0.033}, mffdVec3{0.12, 0.055, 0.010})
	}
	// 3x4 tactile key matrix.
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			kx := kpX + (float64(col)-1.0)*0.038
			ky := kpY + 0.012 - float64(row)*0.034
			b.slot(mffdMatTitanium).addBox(mffdVec3{kx, ky, kpZ + 0.034}, mffdVec3{0.024, 0.022, 0.012})
		}
	}
	// Warning indicator LED above bezel.
	b.slot(mffdMatBeacon).addBox(mffdVec3{kpX + 0.06, kpY + 0.125, kpZ + 0.032}, mffdVec3{0.024, 0.014, 0.012})
}

// ============================================================================
// Procedural Detail Helpers (Hazard Stripes & Hexagonal Energy Grids)
// ============================================================================

func mffdAddHazardStrip(b *mffdBuilder, center mffdVec3, width, height, depth float64, stripes int, alongX bool) {
	if stripes < 2 {
		stripes = 2
	}
	if alongX {
		segW := width / float64(stripes)
		startX := center.X - width*0.5 + segW*0.5
		for i := 0; i < stripes; i++ {
			slot := mffdMatHazardYellow
			if i%2 == 1 {
				slot = mffdMatHazardBlack
			}
			b.slot(slot).addBox(mffdVec3{startX + float64(i)*segW, center.Y, center.Z}, mffdVec3{segW, height, depth})
		}
		return
	}
	segD := depth / float64(stripes)
	startZ := center.Z - depth*0.5 + segD*0.5
	for i := 0; i < stripes; i++ {
		slot := mffdMatHazardYellow
		if i%2 == 1 {
			slot = mffdMatHazardBlack
		}
		b.slot(slot).addBox(mffdVec3{center.X, center.Y, startZ + float64(i)*segD}, mffdVec3{width, height, segD})
	}
}

func mffdAddFlatHexGrid(sm *mffdSubmesh, minX, maxX, minY, maxY, z, hexR, ribRadius, phaseX float64) {
	dx := hexR * 1.5
	dy := hexR * math.Sqrt(3)
	if dx <= 1e-4 || dy <= 1e-4 {
		return
	}
	cols := int(math.Ceil((maxX-minX)/dx)) + 2
	rows := int(math.Ceil((maxY-minY)/dy)) + 2

	clip := func(p mffdVec3) mffdVec3 {
		if p.X < minX {
			p.X = minX
		} else if p.X > maxX {
			p.X = maxX
		}
		if p.Y < minY {
			p.Y = minY
		} else if p.Y > maxY {
			p.Y = maxY
		}
		return p
	}

	for col := -1; col <= cols; col++ {
		cx := minX + float64(col)*dx + phaseX
		yOff := 0.0
		if col%2 != 0 {
			yOff = dy * 0.5
		}
		for row := -1; row <= rows; row++ {
			cy := minY + float64(row)*dy + yOff
			// Emit 3 unique edges per hex cell (angles 0->60, 60->120, 120->180) to avoid duplicate overlapping ribs.
			for e := 0; e < 3; e++ {
				a0 := float64(e) * math.Pi / 3.0
				a1 := float64(e+1) * math.Pi / 3.0
				p0 := mffdVec3{cx + hexR*math.Cos(a0), cy + hexR*math.Sin(a0), z}
				p1 := mffdVec3{cx + hexR*math.Cos(a1), cy + hexR*math.Sin(a1), z}
				// Skip edges completely outside bounds.
				if (p0.X < minX && p1.X < minX) || (p0.X > maxX && p1.X > maxX) ||
					(p0.Y < minY && p1.Y < minY) || (p0.Y > maxY && p1.Y > maxY) {
					continue
				}
				c0 := clip(p0)
				c1 := clip(p1)
				if c1.sub(c0).length() > 0.03 {
					sm.addBeam(c0, c1, ribRadius, 6)
				}
			}
		}
	}
}

func mffdAddCurvedEnergySheet(sm *mffdSubmesh, eval func(u, y, zOff float64) mffdVec3, uMin, uMax, yMin, yMax float64, uSteps, vSteps int) {
	for iu := 0; iu < uSteps; iu++ {
		u0 := uMin + (uMax-uMin)*float64(iu)/float64(uSteps)
		u1 := uMin + (uMax-uMin)*float64(iu+1)/float64(uSteps)
		tu0 := float64(iu) / float64(uSteps)
		tu1 := float64(iu+1) / float64(uSteps)
		for iv := 0; iv < vSteps; iv++ {
			y0 := yMin + (yMax-yMin)*float64(iv)/float64(vSteps)
			y1 := yMin + (yMax-yMin)*float64(iv+1)/float64(vSteps)
			tv0 := float64(iv) / float64(vSteps)
			tv1 := float64(iv+1) / float64(vSteps)

			p00 := eval(u0, y0, 0)
			p10 := eval(u1, y0, 0)
			p11 := eval(u1, y1, 0)
			p01 := eval(u0, y1, 0)

			// Front face (+Z normal) and back face (-Z normal) for clean double-sided lighting.
			sm.addQuad(p00, p10, p11, p01, tu0, tv0, tu1, tv1)
			sm.addQuad(p10, p00, p01, p11, tu0, tv0, tu1, tv1)
		}
	}
}

func mffdAddCurvedHexGrid(sm *mffdSubmesh, eval func(u, y, zOff float64) mffdVec3, uMin, uMax, yMin, yMax, worldWidth, phaseU float64) {
	spanH := yMax - yMin
	if spanH <= 0.1 || worldWidth <= 0.1 {
		return
	}
	hexR := math.Max(0.11, math.Min(0.19, spanH*0.18))
	du := (hexR * 1.5) / (worldWidth * 0.48)
	dy := hexR * math.Sqrt(3)

	cols := int(math.Ceil((uMax-uMin)/du)) + 2
	rows := int(math.Ceil(spanH/dy)) + 2

	clampU := func(u float64) float64 {
		if u < uMin {
			return uMin
		}
		if u > uMax {
			return uMax
		}
		return u
	}
	clampY := func(y float64) float64 {
		if y < yMin {
			return yMin
		}
		if y > yMax {
			return yMax
		}
		return y
	}

	uRad := hexR / (worldWidth * 0.48)
	for col := -1; col <= cols; col++ {
		cu := uMin + float64(col)*du + phaseU
		yOff := 0.0
		if col%2 != 0 {
			yOff = dy * 0.5
		}
		for row := -1; row <= rows; row++ {
			cy := yMin + float64(row)*dy + yOff
			for e := 0; e < 3; e++ {
				a0 := float64(e) * math.Pi / 3.0
				a1 := float64(e+1) * math.Pi / 3.0
				u0 := cu + uRad*math.Cos(a0)
				y0 := cy + hexR*math.Sin(a0)
				u1 := cu + uRad*math.Cos(a1)
				y1 := cy + hexR*math.Sin(a1)
				if (u0 < uMin && u1 < uMin) || (u0 > uMax && u1 > uMax) ||
					(y0 < yMin && y1 < yMin) || (y0 > yMax && y1 > yMax) {
					continue
				}
				p0 := eval(clampU(u0), clampY(y0), 0)
				p1 := eval(clampU(u1), clampY(y1), 0)
				if p1.sub(p0).length() > 0.025 {
					sm.addBeam(p0, p1, 0.0095, 6)
				}
			}
		}
	}
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mffdVec3 struct {
	X, Y, Z float64
}

func (v mffdVec3) add(o mffdVec3) mffdVec3 {
	return mffdVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z}
}

func (v mffdVec3) sub(o mffdVec3) mffdVec3 {
	return mffdVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

func (v mffdVec3) scale(s float64) mffdVec3 {
	return mffdVec3{v.X * s, v.Y * s, v.Z * s}
}

func (v mffdVec3) length() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

func (v mffdVec3) normalize() mffdVec3 {
	l := v.length()
	if l <= 1e-12 {
		return mffdVec3{0, 1, 0}
	}
	return mffdVec3{v.X / l, v.Y / l, v.Z / l}
}

func (v mffdVec3) cross(o mffdVec3) mffdVec3 {
	return mffdVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

type mffdSubmesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mffdSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.WithArea(m.pos, m.idx),
	})
}

func (m *mffdSubmesh) addVertex(p, n mffdVec3, u, v float64) uint32 {
	nn := n.normalize()
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mffdSubmesh) addQuad(p0, p1, p2, p3 mffdVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() <= 1e-12 {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.length() <= 1e-12 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)
}

func (m *mffdSubmesh) addTri(p0, p1, p2 mffdVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.length() <= 1e-12 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.idx = append(m.idx, i0, i1, i2)
}

func (m *mffdSubmesh) addDoubleSidedPanel(p0, p1, p2, p3 mffdVec3) {
	m.addQuad(p0, p1, p2, p3, 0, 0, 1, 1)
	m.addQuad(p1, p0, p3, p2, 0, 0, 1, 1)
}

func (m *mffdSubmesh) addBox(center, size mffdVec3) {
	m.addOrientedBox(center, size, 0, 0)
}

// addOrientedBox adds an axis-aligned box rotated by pitchX around X then yawY around Y.
func (m *mffdSubmesh) addOrientedBox(center, size mffdVec3, pitchX, yawY float64) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	cx, sx := math.Cos(pitchX), math.Sin(pitchX)
	cy, sy := math.Cos(yawY), math.Sin(yawY)

	pt := func(lx, ly, lz float64) mffdVec3 {
		// Pitch around X.
		y1 := ly*cx - lz*sx
		z1 := ly*sx + lz*cx
		// Yaw around Y.
		x2 := lx*cy + z1*sy
		z2 := -lx*sy + z1*cy
		return mffdVec3{center.X + x2, center.Y + y1, center.Z + z2}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// addWedge adds a triangular floor ramp prism extending along dirZ (+1 or -1) from baseCenter.
func (m *mffdSubmesh) addWedge(baseCenter mffdVec3, width, height, depth, dirZ float64) {
	hx := width * 0.5
	z0 := baseCenter.Z
	z1 := baseCenter.Z + dirZ*depth
	y0 := baseCenter.Y
	y1 := baseCenter.Y + height

	bl0 := mffdVec3{baseCenter.X - hx, y0, z0}
	br0 := mffdVec3{baseCenter.X + hx, y0, z0}
	tl0 := mffdVec3{baseCenter.X - hx, y1, z0}
	tr0 := mffdVec3{baseCenter.X + hx, y1, z0}
	bl1 := mffdVec3{baseCenter.X - hx, y0, z1}
	br1 := mffdVec3{baseCenter.X + hx, y0, z1}

	if dirZ > 0 {
		// Sloped top facing +Z/+Y.
		m.addQuad(bl1, br1, tr0, tl0, 0, 0, 1, 1)
		// Back vertical face (-Z).
		m.addQuad(br0, bl0, tl0, tr0, 0, 0, 1, 1)
		// Bottom face (-Y).
		m.addQuad(bl0, br0, br1, bl1, 0, 0, 1, 1)
		// Side triangles.
		m.addTri(br1, br0, tr0, 0, 0, 1, 0, 1, 1)
		m.addTri(bl0, bl1, tl0, 0, 0, 1, 0, 0, 1)
	} else {
		// Sloped top facing -Z/+Y.
		m.addQuad(br1, bl1, tl0, tr0, 0, 0, 1, 1)
		// Back vertical face (+Z).
		m.addQuad(bl0, br0, tr0, tl0, 0, 0, 1, 1)
		// Bottom face (-Y).
		m.addQuad(bl1, br1, br0, bl0, 0, 0, 1, 1)
		// Side triangles.
		m.addTri(br0, br1, tr0, 0, 0, 1, 0, 0, 1)
		m.addTri(bl1, bl0, tl0, 0, 0, 1, 0, 1, 1)
	}
}

func (m *mffdSubmesh) addCylinder(baseCenter mffdVec3, radius, height float64, segs int) {
	if radius <= 1e-6 || height <= 1e-6 || segs < 3 {
		return
	}
	y0 := baseCenter.Y
	y1 := baseCenter.Y + height
	topCenter := mffdVec3{baseCenter.X, y1, baseCenter.Z}
	botCenter := mffdVec3{baseCenter.X, y0, baseCenter.Z}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mffdVec3{baseCenter.X + radius*c0, y0, baseCenter.Z + radius*s0}
		p10 := mffdVec3{baseCenter.X + radius*c1, y0, baseCenter.Z + radius*s1}
		p11 := mffdVec3{baseCenter.X + radius*c1, y1, baseCenter.Z + radius*s1}
		p01 := mffdVec3{baseCenter.X + radius*c0, y1, baseCenter.Z + radius*s0}

		n0 := mffdVec3{c0, 0, s0}
		n1 := mffdVec3{c1, 0, s1}

		i0 := m.addVertex(p00, n0, u0, 0)
		i1 := m.addVertex(p10, n1, u1, 0)
		i2 := m.addVertex(p11, n1, u1, 1)
		i3 := m.addVertex(p01, n0, u0, 1)
		m.idx = append(m.idx, i0, i2, i1, i0, i3, i2)

		// Top cap (+Y).
		m.addTri(topCenter, p11, p01, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
		// Bottom cap (-Y).
		m.addTri(botCenter, p00, p10, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
	}
}

func (m *mffdSubmesh) addDome(baseCenter mffdVec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 3 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for i := 0; i < segs; i++ {
			t0 := 2 * math.Pi * float64(i) / float64(segs)
			t1 := 2 * math.Pi * float64(i+1) / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			pt := func(phi, theta float64) (mffdVec3, mffdVec3) {
				cp, sp := math.Cos(phi), math.Sin(phi)
				ct, st := math.Cos(theta), math.Sin(theta)
				n := mffdVec3{cp * ct, sp, cp * st}
				return baseCenter.add(n.scale(radius)), n
			}
			p00, n00 := pt(phi0, t0)
			p10, n10 := pt(phi0, t1)
			p11, n11 := pt(phi1, t1)
			p01, n01 := pt(phi1, t0)

			i0 := m.addVertex(p00, n00, u0, v0)
			i1 := m.addVertex(p10, n10, u1, v0)
			i2 := m.addVertex(p11, n11, u1, v1)
			i3 := m.addVertex(p01, n01, u0, v1)
			m.idx = append(m.idx, i0, i2, i1, i0, i3, i2)
		}
	}
}

// addBeam adds a capped cylinder spanning from p0 to p1.
func (m *mffdSubmesh) addBeam(p0, p1 mffdVec3, radius float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length <= 1e-6 || radius <= 1e-6 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	up := mffdVec3{0, 1, 0}
	if math.Abs(dir.Y) > 0.92 {
		up = mffdVec3{1, 0, 0}
	}
	uAxis := up.cross(dir).normalize()
	vAxis := dir.cross(uAxis).normalize()

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := uAxis.scale(math.Cos(a0)).add(vAxis.scale(math.Sin(a0)))
		n1 := uAxis.scale(math.Cos(a1)).add(vAxis.scale(math.Sin(a1)))

		q00 := p0.add(n0.scale(radius))
		q10 := p0.add(n1.scale(radius))
		q11 := p1.add(n1.scale(radius))
		q01 := p1.add(n0.scale(radius))

		i0 := m.addVertex(q00, n0, u0, 0)
		i1 := m.addVertex(q10, n1, u1, 0)
		i2 := m.addVertex(q11, n1, u1, 1)
		i3 := m.addVertex(q01, n0, u0, 1)
		m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)

		// End caps.
		m.addTri(p1, q01, q11, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(p0, q10, q00, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
	}
}

type mffdBuilder struct {
	slots [mffdMatCount]*mffdSubmesh
	rng   *mffdRNG
}

func mffdNewBuilder(seed int64) *mffdBuilder {
	b := &mffdBuilder{rng: mffdNewRNG(seed)}
	for i := mffdMatSlot(0); i < mffdMatCount; i++ {
		b.slots[i] = &mffdSubmesh{}
	}
	return b
}

func (b *mffdBuilder) slot(s mffdMatSlot) *mffdSubmesh {
	return b.slots[s]
}

func (b *mffdBuilder) ground() {
	minY := math.Inf(1)
	for _, sm := range b.slots {
		for _, p := range sm.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shiftY := float32(-minY)
	for _, sm := range b.slots {
		for i := range sm.pos {
			sm.pos[i].Y += shiftY
		}
	}
}

// ============================================================================
// Deterministic PRNG, Color & IO Helpers
// ============================================================================

type mffdRNG struct {
	state uint64
}

func mffdNewRNG(seed int64) *mffdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mffdRNG{state: s}
}

func (r *mffdRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mffdRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mffdRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mffdSRGBToLinear(float64(r) / 255.0),
		mffdSRGBToLinear(float64(g) / 255.0),
		mffdSRGBToLinear(float64(b) / 255.0),
	}
}

func mffdSRGBToLinear(c float64) float64 {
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

func mffdParseHexColor(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, err
	}
	return mffdRGB(uint8(v>>16), uint8((v>>8)&0xff), uint8(v&0xff)), nil
}

func mffdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mffdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mffdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mffdCleanZero(v[0]), mffdCleanZero(v[1]), mffdCleanZero(v[2])}
}

func mffdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshforcefield-*.tmp")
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
