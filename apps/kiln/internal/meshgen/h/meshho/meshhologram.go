package meshho

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshhologramCommand = &clikit.Command{
	Name:    "meshhologram",
	Summary: "Generate procedural sci-fi hologram projector pedestal, cyberpunk holo-kiosk, and tactical star-map emitter GLBs",
	Define:  mhlmHoloDefine,
}

const (
	mhlmHoloDefaultStyle    = "pedestal"
	mhlmHoloDefaultWidth    = 1.8
	mhlmHoloDefaultDepth    = 1.8
	mhlmHoloDefaultHeight   = 2.6
	mhlmHoloDefaultColor    = "cyan"
	mhlmHoloDefaultRings    = 3
	mhlmHoloDefaultSegments = 24
	mhlmHoloDefaultActive   = true
	mhlmHoloDefaultSeed     = int64(1)

	mhlmHoloMinRings    = 1
	mhlmHoloMaxRings    = 6
	mhlmHoloMinSegments = 12
	mhlmHoloMaxSegments = 64
)

type mhlmHoloOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Color    string
	Rings    int
	Segments int
	Active   bool
	Seed     int64
}

type mhlmHoloReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Color       string     `json:"color"`
	Rings       int        `json:"rings"`
	Segments    int        `json:"segments"`
	Active      bool       `json:"active"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mhlmHoloResult struct {
	clikit.Result
	mhlmHoloReport
}

func mhlmHoloDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		color    string
		rings    int
		segments int
		active   bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhlmHoloDefaultStyle, "hologram projector `style`: pedestal, kiosk, or starmap; kiln gen mesh holotable makes tables with a hologram over them")
	fs.Float64Var(&width, "width", mhlmHoloDefaultWidth, "overall footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mhlmHoloDefaultDepth, "overall footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mhlmHoloDefaultHeight, "overall projector and projection `height` in meters (> 0)")
	fs.StringVar(&color, "color", mhlmHoloDefaultColor, "holographic emitter `color` theme: cyan, magenta, amber, emerald, or crimson")
	fs.IntVar(&rings, "rings", mhlmHoloDefaultRings, "number of orbital or holographic `rings` (1..6)")
	fs.IntVar(&segments, "segments", mhlmHoloDefaultSegments, "radial curve `segments` (12..64)")
	fs.BoolVar(&active, "active", mhlmHoloDefaultActive, "emit active holographic projection geometry and light cone")
	fs.Int64Var(&seed, "seed", mhlmHoloDefaultSeed, "deterministic PRNG `seed` for orbital, shutter, and panel variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hologram takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hologram needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "pedestal", "kiosk", "starmap":
		default:
			return clikit.Usagef("-style must be pedestal, kiosk, or starmap, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "cyan", "magenta", "amber", "emerald", "crimson":
		default:
			return clikit.Usagef("-color must be cyan, magenta, amber, emerald, or crimson, got %q", color)
		}

		if rings < mhlmHoloMinRings || rings > mhlmHoloMaxRings {
			return clikit.Usagef("-rings must be in [%d, %d], got %d", mhlmHoloMinRings, mhlmHoloMaxRings, rings)
		}
		if segments < mhlmHoloMinSegments || segments > mhlmHoloMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mhlmHoloMinSegments, mhlmHoloMaxSegments, segments)
		}

		opts := mhlmHoloOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Color:    color,
			Rings:    rings,
			Segments: segments,
			Active:   active,
			Seed:     seed,
		}

		rep, err := mhlmHoloWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhlmHoloResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshhologram"},
			mhlmHoloReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, color=%s, rings=%d, active=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Color, rep.Rings, rep.Active, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mhlmHoloPalette holds linear RGB colors for hardware and emissive hologram materials.
type mhlmHoloPalette struct {
	gunmetal [3]float64
	aluminum [3]float64
	darkTrim [3]float64
	primary  [3]float64
	accent   [3]float64
}

func mhlmHoloThemePalette(color string) mhlmHoloPalette {
	base := mhlmHoloPalette{
		gunmetal: mhlmHoloHexRGB(0x24, 0x2a, 0x33),
		aluminum: mhlmHoloHexRGB(0x9c, 0xa8, 0xb6),
		darkTrim: mhlmHoloHexRGB(0x12, 0x15, 0x1a),
	}
	switch color {
	case "magenta":
		base.primary = mhlmHoloHexRGB(0xff, 0x2e, 0xc4)
		base.accent = mhlmHoloHexRGB(0x28, 0xe8, 0xff)
	case "amber":
		base.primary = mhlmHoloHexRGB(0xff, 0xaa, 0x22)
		base.accent = mhlmHoloHexRGB(0x44, 0xdd, 0xff)
	case "emerald":
		base.primary = mhlmHoloHexRGB(0x24, 0xf0, 0x8a)
		base.accent = mhlmHoloHexRGB(0xff, 0xd2, 0x4a)
	case "crimson":
		base.primary = mhlmHoloHexRGB(0xff, 0x33, 0x44)
		base.accent = mhlmHoloHexRGB(0xff, 0x9e, 0x26)
	default: // cyan
		base.primary = mhlmHoloHexRGB(0x22, 0xe6, 0xff)
		base.accent = mhlmHoloHexRGB(0xff, 0x4f, 0xd8)
	}
	return base
}

func mhlmHoloHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mhlmHoloSRGBToLinear(float64(r) / 255.0),
		mhlmHoloSRGBToLinear(float64(g) / 255.0),
		mhlmHoloSRGBToLinear(float64(b) / 255.0),
	}
}

func mhlmHoloSRGBToLinear(c float64) float64 {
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

func mhlmHoloVec3Scaled(rgb [3]float64, gain float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(rgb[0] * gain),
		Y: float32(rgb[1] * gain),
		Z: float32(rgb[2] * gain),
	}
}

// mhlmHoloMatSet holds the submesh accumulators for each material slot.
type mhlmHoloMatSet struct {
	gunmetal     *mhlmHoloSubmesh
	aluminum     *mhlmHoloSubmesh
	darkTrim     *mhlmHoloSubmesh
	lensEmissive *mhlmHoloSubmesh
	holoCore     *mhlmHoloSubmesh
	holoAccent   *mhlmHoloSubmesh
	holoBeam     *mhlmHoloSubmesh
}

func mhlmHoloNewMatSet() *mhlmHoloMatSet {
	return &mhlmHoloMatSet{
		gunmetal:     &mhlmHoloSubmesh{},
		aluminum:     &mhlmHoloSubmesh{},
		darkTrim:     &mhlmHoloSubmesh{},
		lensEmissive: &mhlmHoloSubmesh{},
		holoCore:     &mhlmHoloSubmesh{},
		holoAccent:   &mhlmHoloSubmesh{},
		holoBeam:     &mhlmHoloSubmesh{},
	}
}

func (m *mhlmHoloMatSet) all() []*mhlmHoloSubmesh {
	return []*mhlmHoloSubmesh{
		m.gunmetal,
		m.aluminum,
		m.darkTrim,
		m.lensEmissive,
		m.holoCore,
		m.holoAccent,
		m.holoBeam,
	}
}

// mhlmHoloTransform represents a rigid-body placement (Euler XYZ in radians + translation).
type mhlmHoloTransform struct {
	pos [3]float64
	rx  float64
	ry  float64
	rz  float64
}

func (t mhlmHoloTransform) applyPoint(p [3]float64) [3]float64 {
	v := t.applyDir(p)
	return [3]float64{v[0] + t.pos[0], v[1] + t.pos[1], v[2] + t.pos[2]}
}

func (t mhlmHoloTransform) applyDir(v [3]float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if t.rx != 0 {
		c, s := math.Cos(t.rx), math.Sin(t.rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if t.ry != 0 {
		c, s := math.Cos(t.ry), math.Sin(t.ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if t.rz != 0 {
		c, s := math.Cos(t.rz), math.Sin(t.rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mhlmHoloBuild(opts mhlmHoloOptions) (*scenemodel.Built, mhlmHoloReport, error) {
	pal := mhlmHoloThemePalette(opts.Color)
	rng := mhlmHoloNewRNG(opts.Seed)
	mats := mhlmHoloNewMatSet()

	switch opts.Style {
	case "kiosk":
		mhlmHoloBuildKiosk(mats, opts, rng)
	case "starmap":
		mhlmHoloBuildStarmap(mats, opts, rng)
	default:
		mhlmHoloBuildPedestal(mats, opts, rng)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if y := float64(v.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	lensGain := 2.8
	if !opts.Active {
		lensGain = 0.35
	}

	type matDef struct {
		sub      *mhlmHoloSubmesh
		mat      scenemodel.Material
		emissive bool
	}
	matDefs := []matDef{
		{
			sub: mats.gunmetal,
			mat: scenemodel.Material{
				Name: "hologram_gunmetal",
				BaseColor: math3d.Vec4{
					X: float32(pal.gunmetal[0]),
					Y: float32(pal.gunmetal[1]),
					Z: float32(pal.gunmetal[2]),
					W: 1.0,
				},
				Roughness: 0.46,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.aluminum,
			mat: scenemodel.Material{
				Name: "hologram_aluminum",
				BaseColor: math3d.Vec4{
					X: float32(pal.aluminum[0]),
					Y: float32(pal.aluminum[1]),
					Z: float32(pal.aluminum[2]),
					W: 1.0,
				},
				Roughness: 0.26,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.darkTrim,
			mat: scenemodel.Material{
				Name: "hologram_dark_trim",
				BaseColor: math3d.Vec4{
					X: float32(pal.darkTrim[0]),
					Y: float32(pal.darkTrim[1]),
					Z: float32(pal.darkTrim[2]),
					W: 1.0,
				},
				Roughness: 0.76,
				Metallic:  0.15,
			},
		},
		{
			sub: mats.lensEmissive,
			mat: scenemodel.Material{
				Name: "hologram_lens_emissive",
				BaseColor: math3d.Vec4{
					X: float32(pal.primary[0]),
					Y: float32(pal.primary[1]),
					Z: float32(pal.primary[2]),
					W: 1.0,
				},
				Emissive:  mhlmHoloVec3Scaled(pal.primary, lensGain),
				Roughness: 0.12,
				Metallic:  0.10,
			},
			emissive: true,
		},
		{
			sub: mats.holoCore,
			mat: scenemodel.Material{
				Name: "hologram_projection_core",
				BaseColor: math3d.Vec4{
					X: float32(pal.primary[0]),
					Y: float32(pal.primary[1]),
					Z: float32(pal.primary[2]),
					W: 0.84,
				},
				Emissive:    mhlmHoloVec3Scaled(pal.primary, 2.2),
				Roughness:   0.14,
				Metallic:    0.04,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
			emissive: true,
		},
		{
			sub: mats.holoAccent,
			mat: scenemodel.Material{
				Name: "hologram_projection_accent",
				BaseColor: math3d.Vec4{
					X: float32(pal.accent[0]),
					Y: float32(pal.accent[1]),
					Z: float32(pal.accent[2]),
					W: 0.82,
				},
				Emissive:    mhlmHoloVec3Scaled(pal.accent, 2.0),
				Roughness:   0.14,
				Metallic:    0.04,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
			emissive: true,
		},
		{
			sub: mats.holoBeam,
			mat: scenemodel.Material{
				Name: "hologram_volumetric_beam",
				BaseColor: math3d.Vec4{
					X: float32(pal.primary[0]),
					Y: float32(pal.primary[1]),
					Z: float32(pal.primary[2]),
					W: 0.24,
				},
				Emissive:    mhlmHoloVec3Scaled(pal.primary, 0.95),
				Roughness:   0.10,
				Metallic:    0.0,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
			emissive: true,
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hologram_" + opts.Style)
	if err := root.AddChild(node); err != nil {
		return nil, mhlmHoloReport{}, fmt.Errorf("gen mesh hologram: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hologram_" + opts.Style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hologram_" + opts.Style,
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mhlmHoloReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Color:       opts.Color,
		Rings:       opts.Rings,
		Segments:    opts.Segments,
		Active:      opts.Active,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mhlmHoloCleanVec3(bMin),
		BoundsMax:   mhlmHoloCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhlmHoloWriteGLB(outPath string, opts mhlmHoloOptions) (mhlmHoloReport, error) {
	built, rep, err := mhlmHoloBuild(opts)
	if err != nil {
		return mhlmHoloReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhlmHoloReport{}, fmt.Errorf("gen mesh hologram: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhlmHoloReport{}, fmt.Errorf("gen mesh hologram: mkdir: %w", err)
	}
	if err := mhlmHoloWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhlmHoloReport{}, fmt.Errorf("gen mesh hologram: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Sci-Fi Floor Hologram Projector Pedestal ---

func mhlmHoloBuildPedestal(mats *mhlmHoloMatSet, opts mhlmHoloOptions, rng *mhlmHoloRNG) {
	baseR := math.Min(opts.Width, opts.Depth) * 0.5
	totalH := opts.Height
	segs := opts.Segments
	padH := mhlmHoloClamp(totalH*0.14, 0.16, 0.45)
	idXF := mhlmHoloTransform{}

	// Dark rubberized seating plinth.
	mhlmHoloAddFrustum(mats.darkTrim, idXF, 0, padH*0.24, baseR*1.0, baseR*0.97, segs, true, true)
	// Main beveled armored gunmetal floor pad.
	mhlmHoloAddFrustum(mats.gunmetal, idXF, padH*0.20, padH*0.78, baseR*0.94, baseR*0.84, segs, true, true)
	// Outer beveled collar ring around the recessed well.
	wellR := baseR * 0.54
	mhlmHoloAddHollowRing(mats.gunmetal, idXF, padH*0.76, padH*0.98, wellR*1.04, baseR*0.83, segs)
	// Recessed dark emitter well floor and inner wall.
	mhlmHoloAddFrustum(mats.darkTrim, idXF, padH*0.42, padH*0.78, wellR*1.04, wellR*1.04, segs, true, true)
	// Brushed aluminum optical collimator ring lining the well rim.
	mhlmHoloAddHollowRing(mats.aluminum, idXF, padH*0.80, padH*1.04, wellR*0.90, wellR*1.05, segs)

	// 8 radial armored anchor lugs + conduit ribs around the floor pad perimeter.
	lugCount := 8
	for i := 0; i < lugCount; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(lugCount))
		xf := mhlmHoloTransform{ry: ang}
		// Armored bumper lug.
		mhlmHoloAddBox(mats.gunmetal, xf,
			[3]float64{baseR * 0.87, padH * 0.42, 0},
			[3]float64{baseR * 0.24, padH * 0.68, baseR * 0.20})
		// Aluminum clamp plate on top of each lug.
		mhlmHoloAddBox(mats.aluminum, xf,
			[3]float64{baseR * 0.85, padH * 0.78, 0},
			[3]float64{baseR * 0.16, padH * 0.12, baseR * 0.14})
		// Status LED strip set into the sloped pad between lugs.
		ledXF := mhlmHoloTransform{ry: ang + math.Pi/float64(lugCount)}
		mhlmHoloAddBox(mats.lensEmissive, ledXF,
			[3]float64{baseR * 0.76, padH * 0.90, 0},
			[3]float64{baseR * 0.05, padH * 0.08, baseR * 0.18})
		// Floor power conduit pipe on alternating sides.
		if i%2 == 0 {
			p0 := xf.applyPoint([3]float64{baseR * 0.96, padH * 0.18, 0})
			p1 := xf.applyPoint([3]float64{baseR * 0.62, padH * 0.74, 0})
			mhlmHoloAddTube(mats.darkTrim, idXF, p0, p1, baseR*0.032, baseR*0.026, 8)
		}
	}

	// Central optical lens assembly & concentric focusing rings.
	lensY := padH * 0.76
	mhlmHoloAddFrustum(mats.aluminum, idXF, lensY, lensY+padH*0.18, wellR*0.58, wellR*0.48, segs, false, true)
	mhlmHoloAddTorus(mats.aluminum, mhlmHoloTransform{pos: [3]float64{0, lensY + padH*0.18, 0}}, wellR*0.44, baseR*0.022, segs, 10)
	mhlmHoloAddSphere(mats.lensEmissive, mhlmHoloTransform{pos: [3]float64{0, lensY + padH*0.10, 0}}, wellR*0.38, segs, 10, 0.5)

	// Radial lens shutter petals arranged around the emitter aperture.
	petalCount := 8
	petalPitch := 0.52 + rng.float64()*0.18 // pitched open when active
	if !opts.Active {
		petalPitch = -0.05 // folded nearly flat over the aperture in standby
	}
	for i := 0; i < petalCount; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(petalCount))
		hingeR := wellR * 0.88
		// Hinge bracket.
		bracketXF := mhlmHoloTransform{ry: ang}
		mhlmHoloAddBox(mats.gunmetal, bracketXF,
			[3]float64{hingeR, padH * 1.02, 0},
			[3]float64{baseR * 0.07, padH * 0.14, baseR * 0.09})
		// Shutter blade pivoted inward toward center.
		hx := math.Cos(ang) * hingeR
		hz := -math.Sin(ang) * hingeR
		bladeXF := mhlmHoloTransform{
			pos: [3]float64{hx, padH * 1.04, hz},
			ry:  ang,
			rz:  -petalPitch,
		}
		bladeLen := wellR * 0.44
		bladeW := (2.0 * math.Pi * wellR / float64(petalCount)) * 0.62
		mhlmHoloAddBox(mats.aluminum, bladeXF,
			[3]float64{-bladeLen * 0.45, 0, 0},
			[3]float64{bladeLen, padH * 0.06, bladeW})
		// Subtle gunmetal rib on outer face of blade.
		mhlmHoloAddBox(mats.gunmetal, bladeXF,
			[3]float64{-bladeLen * 0.32, padH * 0.04, 0},
			[3]float64{bladeLen * 0.55, padH * 0.03, bladeW * 0.28})
	}

	if !opts.Active {
		return
	}

	// Active holographic projection: volumetric beam + faceted globe + orbiting rings.
	globeCenterY := padH + (totalH-padH)*0.56
	globeR := math.Min(baseR*0.44, (totalH-padH)*0.27)
	beamBottomY := lensY + padH*0.18
	beamTopY := globeCenterY + globeR*0.55

	// Outer and inner volumetric light cones (open top/bottom).
	mhlmHoloAddFrustum(mats.holoBeam, idXF, beamBottomY, beamTopY, wellR*0.36, globeR*1.42, segs, false, false)
	mhlmHoloAddFrustum(mats.holoBeam, idXF, beamBottomY, globeCenterY-globeR*0.2, wellR*0.20, globeR*0.85, segs, false, false)

	// Faceted central holographic globe.
	globeXF := mhlmHoloTransform{pos: [3]float64{0, globeCenterY, 0}}
	mhlmHoloAddSphere(mats.holoCore, globeXF, globeR*0.76, 12, 8, 1.0)

	// Wireframe latitude and meridian rings around the globe.
	tubeR := math.Max(globeR*0.022, 0.008)
	mhlmHoloAddTorus(mats.holoCore, globeXF, globeR*0.92, tubeR, segs, 8)
	mhlmHoloAddTorus(mats.holoCore, mhlmHoloTransform{pos: [3]float64{0, globeCenterY + globeR*0.46, 0}}, globeR*0.79, tubeR*0.8, segs, 8)
	mhlmHoloAddTorus(mats.holoCore, mhlmHoloTransform{pos: [3]float64{0, globeCenterY - globeR*0.46, 0}}, globeR*0.79, tubeR*0.8, segs, 8)
	for m := 0; m < 3; m++ {
		merXF := mhlmHoloTransform{
			pos: [3]float64{0, globeCenterY, 0},
			rx:  math.Pi * 0.5,
			ry:  float64(m) * math.Pi / 3.0,
		}
		mhlmHoloAddTorus(mats.holoCore, merXF, globeR*0.92, tubeR*0.85, segs, 8)
	}

	// Orbiting holographic rings with data nodes.
	for r := 0; r < opts.Rings; r++ {
		frac := float64(r+1) / float64(opts.Rings+1)
		ringR := globeR * (1.12 + frac*0.58)
		tiltX := (0.28 + 0.42*rng.float64()) * mhlmHoloSign(r)
		tiltZ := (0.22 + 0.35*rng.float64()) * mhlmHoloSign(r+1)
		yaw := rng.float64() * 2.0 * math.Pi
		ringXF := mhlmHoloTransform{
			pos: [3]float64{0, globeCenterY, 0},
			rx:  tiltX,
			ry:  yaw,
			rz:  tiltZ,
		}
		sub := mats.holoCore
		if r%2 == 1 {
			sub = mats.holoAccent
		}
		mhlmHoloAddTorus(sub, ringXF, ringR, tubeR*0.95, segs, 8)

		// Orbiting holographic node marker on each ring.
		nodeAng := rng.float64() * 2.0 * math.Pi
		nodeLocal := [3]float64{math.Cos(nodeAng) * ringR, 0, math.Sin(nodeAng) * ringR}
		nodeWorld := ringXF.applyPoint(nodeLocal)
		mhlmHoloAddSphere(mats.holoAccent, mhlmHoloTransform{pos: nodeWorld}, globeR*0.09, 8, 6, 1.0)
	}

	// Vertical holographic telemetry ticks flanking the globe.
	for side := -1; side <= 1; side += 2 {
		bx := float64(side) * globeR * 1.65
		mhlmHoloAddBox(mats.holoAccent, idXF,
			[3]float64{bx, globeCenterY, 0},
			[3]float64{tubeR * 1.4, globeR * 0.9, tubeR * 1.4})
		for tick := -1; tick <= 1; tick += 2 {
			mhlmHoloAddBox(mats.holoAccent, idXF,
				[3]float64{bx - float64(side)*globeR*0.14, globeCenterY + float64(tick)*globeR*0.44, 0},
				[3]float64{globeR * 0.28, tubeR * 1.4, tubeR * 1.4})
		}
	}
}

// --- Style 2: Cyberpunk Advertising Holo-Kiosk ---

func mhlmHoloBuildKiosk(mats *mhlmHoloMatSet, opts mhlmHoloOptions, rng *mhlmHoloRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	segs := opts.Segments
	idXF := mhlmHoloTransform{}

	baseH := mhlmHoloClamp(h*0.08, 0.12, 0.28)
	baseW := w * 0.86
	baseD := d * 0.72

	// Weighted curb-plate base + rubber shock pads + anchor bolts.
	mhlmHoloAddBox(mats.darkTrim, idXF, [3]float64{0, baseH * 0.22, 0}, [3]float64{baseW, baseH * 0.44, baseD})
	mhlmHoloAddBox(mats.gunmetal, idXF, [3]float64{0, baseH * 0.68, 0}, [3]float64{baseW * 0.94, baseH * 0.56, baseD * 0.92})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhlmHoloAddFrustum(mats.aluminum,
				mhlmHoloTransform{pos: [3]float64{sx * baseW * 0.40, baseH * 0.94, sz * baseD * 0.38}},
				0, baseH*0.16, baseW*0.032, baseW*0.026, 8, false, true)
		}
	}

	// Angled rear metal stanchion column leaning slightly forward.
	stanchionZ := -baseD * 0.24
	stanchionH := h * 0.86
	stanchionW := w * 0.28
	stanchionD := baseD * 0.26
	leanAngle := 0.06 // slight cyberpunk forward lean
	stanchionXF := mhlmHoloTransform{
		pos: [3]float64{0, baseH + stanchionH*0.48, stanchionZ},
		rx:  leanAngle,
	}
	mhlmHoloAddBox(mats.gunmetal, stanchionXF, [3]float64{0, 0, 0}, [3]float64{stanchionW, stanchionH, stanchionD})

	// Side armored cheek ribs along stanchion.
	for _, sx := range []float64{-1, 1} {
		mhlmHoloAddBox(mats.aluminum, stanchionXF,
			[3]float64{sx * (stanchionW*0.5 + stanchionW*0.08), 0, 0},
			[3]float64{stanchionW * 0.14, stanchionH * 0.92, stanchionD * 0.72})
	}

	// Rear diagonal stabilizer strut + dual power conduits.
	pTop := stanchionXF.applyPoint([3]float64{0, stanchionH * 0.16, -stanchionD * 0.48})
	pBot := [3]float64{0, baseH * 0.92, -baseD * 0.42}
	mhlmHoloAddTube(mats.gunmetal, idXF, pBot, pTop, stanchionW*0.16, stanchionW*0.12, 10)
	for _, sx := range []float64{-1, 1} {
		cTop := stanchionXF.applyPoint([3]float64{sx * stanchionW * 0.34, stanchionH * 0.24, -stanchionD * 0.45})
		cBot := [3]float64{sx * stanchionW * 0.38, baseH * 0.92, -baseD * 0.38}
		mhlmHoloAddTube(mats.darkTrim, idXF, cBot, cTop, stanchionW*0.055, stanchionW*0.055, 8)
	}

	// Rear cooling vent recess + angled aluminum louver slats.
	mhlmHoloAddBox(mats.darkTrim, stanchionXF,
		[3]float64{0, -stanchionH * 0.12, -stanchionD * 0.49},
		[3]float64{stanchionW * 0.72, stanchionH * 0.34, stanchionD * 0.08})
	louverCount := 6
	for i := 0; i < louverCount; i++ {
		ly := -stanchionH*0.26 + float64(i)*(stanchionH*0.28/float64(louverCount-1))
		lXF := mhlmHoloTransform{
			pos: stanchionXF.applyPoint([3]float64{0, ly, -stanchionD * 0.54}),
			rx:  leanAngle - 0.35,
		}
		mhlmHoloAddBox(mats.aluminum, lXF, [3]float64{0, 0, 0}, [3]float64{stanchionW * 0.68, stanchionH * 0.018, stanchionD * 0.16})
	}

	// Lower power control box with status LED bar on front of stanchion.
	mhlmHoloAddBox(mats.gunmetal, idXF,
		[3]float64{0, baseH + h*0.11, stanchionZ + stanchionD*0.62},
		[3]float64{stanchionW * 1.18, h * 0.18, stanchionD * 0.75})
	mhlmHoloAddBox(mats.lensEmissive, idXF,
		[3]float64{0, baseH + h*0.15, stanchionZ + stanchionD*1.02},
		[3]float64{stanchionW * 0.84, h * 0.018, stanchionD * 0.06})

	// Twin cantilevered optical emitter rails (bottom and top).
	railW := w * 0.92
	railH := h * 0.045
	railD := baseD * 0.24
	railZ := baseD * 0.12
	botRailY := baseH + h*0.24
	topRailY := h * 0.95

	for _, ry := range []float64{botRailY, topRailY} {
		// Connecting cantilever arm from stanchion to rail.
		mhlmHoloAddBox(mats.gunmetal, idXF,
			[3]float64{0, ry, (stanchionZ + railZ) * 0.5},
			[3]float64{stanchionW * 0.78, railH * 0.95, math.Abs(railZ - stanchionZ)})
		// Main brushed aluminum emitter rail.
		mhlmHoloAddBox(mats.aluminum, idXF,
			[3]float64{0, ry, railZ},
			[3]float64{railW, railH, railD})
		// Armored end caps on each emitter rail.
		for _, sx := range []float64{-1, 1} {
			mhlmHoloAddBox(mats.gunmetal, idXF,
				[3]float64{sx * (railW*0.5 + railW*0.025), ry, railZ},
				[3]float64{railW * 0.06, railH * 1.32, railD * 1.16})
		}
		// Optical emitter diodes facing into the display gap.
		diodeY := ry + railH*0.52
		if ry == topRailY {
			diodeY = ry - railH*0.52
		}
		diodeCount := 5
		for i := 0; i < diodeCount; i++ {
			t := float64(i)/float64(diodeCount-1) - 0.5
			dx := t * railW * 0.78
			mhlmHoloAddBox(mats.lensEmissive, idXF,
				[3]float64{dx, diodeY, railZ},
				[3]float64{railW * 0.09, railH * 0.28, railD * 0.42})
		}
	}

	if !opts.Active {
		return
	}

	// Active floating holographic billboard display between the twin emitter rails.
	dispCenterY := (botRailY + topRailY) * 0.5
	dispW := railW * 0.92
	dispH := (topRailY - botRailY) * 0.84
	dispZ := railZ + railD*0.18
	barT := math.Max(math.Min(dispW, dispH)*0.018, 0.010)

	// Translucent floating holographic display plane.
	mhlmHoloAddBox(mats.holoBeam, idXF,
		[3]float64{0, dispCenterY, dispZ},
		[3]float64{dispW, dispH, barT * 0.35})

	// Upper and lower emitter projection beam wedges connecting rails to display.
	mhlmHoloAddBox(mats.holoBeam, idXF,
		[3]float64{0, botRailY + (dispCenterY-dispH*0.5-botRailY)*0.5, (railZ + dispZ) * 0.5},
		[3]float64{dispW * 0.88, math.Abs(dispCenterY - dispH*0.5 - botRailY), barT * 0.25})
	mhlmHoloAddBox(mats.holoBeam, idXF,
		[3]float64{0, topRailY - (topRailY-(dispCenterY+dispH*0.5))*0.5, (railZ + dispZ) * 0.5},
		[3]float64{dispW * 0.88, math.Abs(topRailY - (dispCenterY + dispH*0.5)), barT * 0.25})

	// Outer glowing holo-frame rails + corner brackets.
	mhlmHoloAddBox(mats.holoCore, idXF, [3]float64{0, dispCenterY + dispH*0.5, dispZ}, [3]float64{dispW, barT, barT})
	mhlmHoloAddBox(mats.holoCore, idXF, [3]float64{0, dispCenterY - dispH*0.5, dispZ}, [3]float64{dispW, barT, barT})
	mhlmHoloAddBox(mats.holoCore, idXF, [3]float64{-dispW * 0.5, dispCenterY, dispZ}, [3]float64{barT, dispH, barT})
	mhlmHoloAddBox(mats.holoCore, idXF, [3]float64{dispW * 0.5, dispCenterY, dispZ}, [3]float64{barT, dispH, barT})

	cornerLen := math.Min(dispW, dispH) * 0.14
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			cx := sx * (dispW*0.5 + barT*1.4)
			cy := dispCenterY + sy*(dispH*0.5+barT*1.4)
			mhlmHoloAddBox(mats.holoAccent, idXF, [3]float64{cx - sx*cornerLen*0.5, cy, dispZ}, [3]float64{cornerLen, barT * 1.4, barT * 1.4})
			mhlmHoloAddBox(mats.holoAccent, idXF, [3]float64{cx, cy - sy*cornerLen*0.5, dispZ}, [3]float64{barT * 1.4, cornerLen, barT * 1.4})
		}
	}

	// Geometric icon silhouette centered on the display (concentric rings + rotated diamond emblem).
	iconCenterY := dispCenterY + dispH*0.08
	iconR := math.Min(dispW, dispH) * 0.28
	iconZ := dispZ + barT*1.5

	// Concentric signal/brand rings (controlled by -rings).
	for r := 0; r < opts.Rings; r++ {
		frac := 0.45 + 0.55*float64(r+1)/float64(opts.Rings)
		sub := mats.holoCore
		if r%2 == 1 {
			sub = mats.holoAccent
		}
		ringXF := mhlmHoloTransform{
			pos: [3]float64{0, iconCenterY, iconZ + float64(r)*barT*0.4},
			rx:  math.Pi * 0.5,
		}
		mhlmHoloAddTorus(sub, ringXF, iconR*frac, barT*0.7, segs, 8)
	}

	// Rotated geometric cyber-diamond core emblem.
	diamondRot := math.Pi*0.25 + (rng.float64()-0.5)*0.15
	diamondXF := mhlmHoloTransform{
		pos: [3]float64{0, iconCenterY, iconZ + barT*1.2},
		rz:  diamondRot,
	}
	mhlmHoloAddBox(mats.holoAccent, diamondXF, [3]float64{0, 0, 0}, [3]float64{iconR * 0.62, iconR * 0.62, barT * 1.1})
	mhlmHoloAddBox(mats.holoCore, diamondXF, [3]float64{0, 0, barT * 0.7}, [3]float64{iconR * 0.32, iconR * 0.32, barT * 0.8})

	// Lower telemetry/headline holographic bars below the icon.
	barStartY := dispCenterY - dispH*0.24
	for i := 0; i < 3; i++ {
		bw := dispW * (0.68 - float64(i)*0.14 + (rng.float64()-0.5)*0.08)
		by := barStartY - float64(i)*dispH*0.075
		sub := mats.holoCore
		if i == 0 {
			sub = mats.holoAccent
		}
		mhlmHoloAddBox(sub, idXF, [3]float64{0, by, iconZ}, [3]float64{bw, barT * 1.4, barT * 0.8})
	}
}

// --- Style 3: Bridge Tactical Star-System Holo-Emitter Pillar ---

func mhlmHoloBuildStarmap(mats *mhlmHoloMatSet, opts mhlmHoloOptions, rng *mhlmHoloRNG) {
	baseR := math.Min(opts.Width, opts.Depth) * 0.5
	totalH := opts.Height
	segs := opts.Segments
	idXF := mhlmHoloTransform{}

	pillarTopY := mhlmHoloClamp(totalH*0.44, 0.65, totalH*0.58)
	step1H := pillarTopY * 0.14
	step2H := pillarTopY * 0.28

	// Stepped bridge deck plinth.
	mhlmHoloAddFrustum(mats.darkTrim, idXF, 0, step1H*0.45, baseR, baseR*0.98, segs, true, true)
	mhlmHoloAddFrustum(mats.gunmetal, idXF, step1H*0.40, step1H, baseR*0.95, baseR*0.86, segs, true, true)
	mhlmHoloAddFrustum(mats.gunmetal, idXF, step1H, step2H, baseR*0.76, baseR*0.64, segs, false, true)
	mhlmHoloAddTorus(mats.aluminum, mhlmHoloTransform{pos: [3]float64{0, step2H, 0}}, baseR*0.64, baseR*0.022, segs, 8)

	// Central ribbed tactical emitter pillar.
	pillarR := baseR * 0.36
	bowlBaseY := pillarTopY * 0.82
	mhlmHoloAddFrustum(mats.gunmetal, idXF, step2H, bowlBaseY, pillarR*1.08, pillarR*0.92, segs, false, true)

	// 8 vertical aluminum heat-sink ribs + 4 glowing vertical energy conduits.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		xf := mhlmHoloTransform{ry: ang}
		mhlmHoloAddBox(mats.aluminum, xf,
			[3]float64{pillarR * 1.02, (step2H + bowlBaseY) * 0.5, 0},
			[3]float64{pillarR * 0.16, (bowlBaseY - step2H) * 0.90, pillarR * 0.12})
		if i%2 == 0 {
			ledXF := mhlmHoloTransform{ry: ang + math.Pi/8.0}
			mhlmHoloAddBox(mats.lensEmissive, ledXF,
				[3]float64{pillarR * 0.98, (step2H + bowlBaseY) * 0.5, 0},
				[3]float64{pillarR * 0.06, (bowlBaseY - step2H) * 0.78, pillarR * 0.06})
		}
	}

	// 4 tactical bridge operator control consoles arrayed around the stepped base.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cDist := baseR * 0.68
		cx := math.Cos(ang) * cDist
		cz := -math.Sin(ang) * cDist
		// Pedestal leg for console.
		legXF := mhlmHoloTransform{pos: [3]float64{cx, step2H + (bowlBaseY-step2H)*0.22, cz}, ry: ang}
		mhlmHoloAddBox(mats.gunmetal, legXF, [3]float64{0, 0, 0}, [3]float64{baseR * 0.14, (bowlBaseY - step2H) * 0.48, baseR * 0.24})
		// Sloped tactical console deck.
		deskXF := mhlmHoloTransform{
			pos: [3]float64{cx, step2H + (bowlBaseY-step2H)*0.48, cz},
			ry:  ang,
			rz:  -0.38,
		}
		mhlmHoloAddBox(mats.gunmetal, deskXF, [3]float64{0, 0, 0}, [3]float64{baseR * 0.24, baseR * 0.06, baseR * 0.36})
		mhlmHoloAddBox(mats.aluminum, deskXF, [3]float64{0, baseR * 0.035, 0}, [3]float64{baseR * 0.20, baseR * 0.015, baseR * 0.32})
		mhlmHoloAddBox(mats.lensEmissive, deskXF, [3]float64{0, baseR * 0.045, 0}, [3]float64{baseR * 0.14, baseR * 0.012, baseR * 0.24})
	}

	// Flared upper emitter dish/bowl.
	dishR := baseR * 0.68
	mhlmHoloAddFrustum(mats.gunmetal, idXF, bowlBaseY, pillarTopY, pillarR*0.94, dishR, segs, false, true)
	mhlmHoloAddHollowRing(mats.aluminum, idXF, pillarTopY*0.98, pillarTopY*1.04, dishR*0.80, dishR*1.02, segs)
	mhlmHoloAddFrustum(mats.darkTrim, idXF, bowlBaseY+(pillarTopY-bowlBaseY)*0.35, pillarTopY*0.99, dishR*0.78, dishR*0.78, segs, false, true)

	// Central optical lens array + 6 perimeter emitter nozzles aimed inward.
	mhlmHoloAddSphere(mats.lensEmissive, mhlmHoloTransform{pos: [3]float64{0, pillarTopY * 0.96, 0}}, dishR*0.24, segs, 10, 0.5)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		nx := math.Cos(ang) * dishR * 0.88
		nz := -math.Sin(ang) * dishR * 0.88
		nozXF := mhlmHoloTransform{
			pos: [3]float64{nx, pillarTopY * 1.06, nz},
			ry:  ang,
			rz:  -0.45,
		}
		mhlmHoloAddBox(mats.aluminum, nozXF, [3]float64{0, 0, 0}, [3]float64{dishR * 0.16, dishR * 0.08, dishR * 0.08})
		mhlmHoloAddBox(mats.lensEmissive, nozXF, [3]float64{-dishR * 0.08, 0, 0}, [3]float64{dishR * 0.04, dishR * 0.05, dishR * 0.05})
	}

	if !opts.Active {
		return
	}

	// Active tactical star-system projection above the emitter dish.
	sysCenterY := pillarTopY + (totalH-pillarTopY)*0.54
	maxOrbitR := math.Min(baseR*0.92, (totalH-pillarTopY)*0.68)
	sunR := math.Max(maxOrbitR*0.16, 0.06)
	tubeR := math.Max(maxOrbitR*0.014, 0.007)

	// Volumetric projection field rising from the emitter bowl.
	mhlmHoloAddFrustum(mats.holoBeam, idXF, pillarTopY*1.01, sysCenterY+maxOrbitR*0.28, dishR*0.66, maxOrbitR*1.04, segs, false, false)

	// Tactical ecliptic grid reticle ring below the star system.
	eclipticY := pillarTopY + (sysCenterY-pillarTopY)*0.34
	mhlmHoloAddTorus(mats.holoCore, mhlmHoloTransform{pos: [3]float64{0, eclipticY, 0}}, maxOrbitR*0.98, tubeR*0.9, segs, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		xf := mhlmHoloTransform{pos: [3]float64{0, eclipticY, 0}, ry: ang}
		mhlmHoloAddBox(mats.holoAccent, xf, [3]float64{maxOrbitR * 0.98, 0, 0}, [3]float64{maxOrbitR * 0.14, tubeR * 1.4, tubeR * 1.4})
	}

	// Central glowing sun sphere + translucent corona shell + polar axis markers.
	sunXF := mhlmHoloTransform{pos: [3]float64{0, sysCenterY, 0}}
	mhlmHoloAddSphere(mats.lensEmissive, sunXF, sunR, segs, 12, 1.0)
	mhlmHoloAddSphere(mats.holoBeam, sunXF, sunR*1.38, segs, 10, 1.0)
	mhlmHoloAddTube(mats.holoAccent, idXF,
		[3]float64{0, sysCenterY - sunR*1.9, 0},
		[3]float64{0, sysCenterY + sunR*1.9, 0},
		tubeR*0.7, tubeR*0.7, 6)

	// Concentric inclined planetary orbit rings with planet markers & ecliptic drop-lines.
	for r := 0; r < opts.Rings; r++ {
		frac := float64(r+1) / float64(opts.Rings)
		orbitR := sunR*1.75 + frac*(maxOrbitR-sunR*1.75)
		incX := (rng.float64() - 0.5) * 0.34
		incZ := (rng.float64() - 0.5) * 0.34
		orbitXF := mhlmHoloTransform{
			pos: [3]float64{0, sysCenterY, 0},
			rx:  incX,
			rz:  incZ,
		}
		ringSub := mats.holoCore
		if r%2 == 1 {
			ringSub = mats.holoAccent
		}
		mhlmHoloAddTorus(ringSub, orbitXF, orbitR, tubeR*0.85, segs, 8)

		// Planet marker along this orbit.
		phase := rng.float64() * 2.0 * math.Pi
		pLocal := [3]float64{math.Cos(phase) * orbitR, 0, math.Sin(phase) * orbitR}
		pWorld := orbitXF.applyPoint(pLocal)
		planetR := sunR * (0.26 + 0.24*rng.float64())
		planetSub := mats.holoAccent
		if r%2 == 1 {
			planetSub = mats.holoCore
		}
		mhlmHoloAddSphere(planetSub, mhlmHoloTransform{pos: pWorld}, planetR, 12, 8, 1.0)

		// Vertical tactical drop-line to the ecliptic reticle plane.
		mhlmHoloAddTube(mats.holoCore, idXF,
			[3]float64{pWorld[0], eclipticY, pWorld[2]},
			pWorld,
			tubeR*0.45, tubeR*0.45, 6)

		// Give outer planets a planetary ring or orbiting moon for rich silhouette.
		if r%2 == 1 {
			mhlmHoloAddTorus(mats.holoAccent,
				mhlmHoloTransform{pos: pWorld, rx: 0.42, rz: 0.25},
				planetR*1.85, tubeR*0.55, 16, 6)
		} else if r >= 2 {
			moonAng := phase + 1.1
			moonPos := [3]float64{
				pWorld[0] + math.Cos(moonAng)*planetR*2.0,
				pWorld[1] + planetR*0.35,
				pWorld[2] + math.Sin(moonAng)*planetR*2.0,
			}
			mhlmHoloAddSphere(mats.holoCore, mhlmHoloTransform{pos: moonPos}, planetR*0.38, 8, 6, 1.0)
		}
	}
}

// --- Submesh Accumulator & Primitive Builders ---

type mhlmHoloSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhlmHoloSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mhlmHoloSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || c == a {
		return
	}
	s.indices = append(s.indices, a, b, c)
}

func mhlmHoloAddTriLocal(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, a, b, c [3]float64) {
	wa := xf.applyPoint(a)
	wb := xf.applyPoint(b)
	wc := xf.applyPoint(c)
	if mhlmHoloDegenerateTri(wa, wb, wc) {
		return
	}
	n := mhlmHoloNorm3(mhlmHoloCross3(mhlmHoloSub3(wb, wa), mhlmHoloSub3(wc, wa)))
	ia := sub.addVertex(wa[0], wa[1], wa[2], n[0], n[1], n[2], 0, 0)
	ib := sub.addVertex(wb[0], wb[1], wb[2], n[0], n[1], n[2], 1, 0)
	ic := sub.addVertex(wc[0], wc[1], wc[2], n[0], n[1], n[2], 0.5, 1)
	sub.addTri(ia, ib, ic)
}

func mhlmHoloAddQuadLocal(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, a, b, c, d [3]float64) {
	wa := xf.applyPoint(a)
	wb := xf.applyPoint(b)
	wc := xf.applyPoint(c)
	wd := xf.applyPoint(d)
	n := mhlmHoloCross3(mhlmHoloSub3(wb, wa), mhlmHoloSub3(wc, wa))
	if mhlmHoloLen3(n) < 1e-11 {
		n = mhlmHoloCross3(mhlmHoloSub3(wc, wa), mhlmHoloSub3(wd, wa))
	}
	if mhlmHoloLen3(n) < 1e-11 {
		return
	}
	n = mhlmHoloNorm3(n)
	ia := sub.addVertex(wa[0], wa[1], wa[2], n[0], n[1], n[2], 0, 0)
	ib := sub.addVertex(wb[0], wb[1], wb[2], n[0], n[1], n[2], 1, 0)
	ic := sub.addVertex(wc[0], wc[1], wc[2], n[0], n[1], n[2], 1, 1)
	id := sub.addVertex(wd[0], wd[1], wd[2], n[0], n[1], n[2], 0, 1)
	if !mhlmHoloDegenerateTri(wa, wb, wc) {
		sub.addTri(ia, ib, ic)
	}
	if !mhlmHoloDegenerateTri(wa, wc, wd) {
		sub.addTri(ia, ic, id)
	}
}

func mhlmHoloAddBox(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	cx, cy, cz := center[0], center[1], center[2]
	v := [8][3]float64{
		{cx - hx, cy - hy, cz - hz},
		{cx + hx, cy - hy, cz - hz},
		{cx + hx, cy + hy, cz - hz},
		{cx - hx, cy + hy, cz - hz},
		{cx - hx, cy - hy, cz + hz},
		{cx + hx, cy - hy, cz + hz},
		{cx + hx, cy + hy, cz + hz},
		{cx - hx, cy + hy, cz + hz},
	}
	mhlmHoloAddQuadLocal(sub, xf, v[4], v[5], v[6], v[7]) // +Z
	mhlmHoloAddQuadLocal(sub, xf, v[1], v[0], v[3], v[2]) // -Z
	mhlmHoloAddQuadLocal(sub, xf, v[5], v[1], v[2], v[6]) // +X
	mhlmHoloAddQuadLocal(sub, xf, v[0], v[4], v[7], v[3]) // -X
	mhlmHoloAddQuadLocal(sub, xf, v[7], v[6], v[2], v[3]) // +Y
	mhlmHoloAddQuadLocal(sub, xf, v[0], v[1], v[5], v[4]) // -Y
}

func mhlmHoloAddFrustum(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || math.Abs(y1-y0) < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	baseIdx := uint32(len(sub.positions))
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i <= segs; i++ {
		ang := float64(i%segs) / float64(segs) * 2.0 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{c * r0, y0, s * r0}
		p1 := [3]float64{c * r1, y1, s * r1}
		if i < segs {
			ring0[i] = p0
			ring1[i] = p1
		}
		wn := mhlmHoloNorm3(xf.applyDir([3]float64{c * nr, ny, s * nr}))
		w0 := xf.applyPoint(p0)
		w1 := xf.applyPoint(p1)
		u := float64(i) / float64(segs)
		sub.addVertex(w0[0], w0[1], w0[2], wn[0], wn[1], wn[2], u, 0)
		sub.addVertex(w1[0], w1[1], w1[2], wn[0], wn[1], wn[2], u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := baseIdx + uint32((i+1)*2)
		d := c + 1
		sub.addTri(a, b, d)
		sub.addTri(a, d, c)
	}
	if capBot && r0 > 1e-7 {
		mhlmHoloAddCapLocal(sub, xf, ring0, [3]float64{0, y0, 0}, false)
	}
	if capTop && r1 > 1e-7 {
		mhlmHoloAddCapLocal(sub, xf, ring1, [3]float64{0, y1, 0}, true)
	}
}

func mhlmHoloAddHollowRing(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, y0, y1, rIn, rOut float64, segs int) {
	if segs < 3 || y1 <= y0+1e-7 || rOut <= rIn+1e-7 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64((i+1)%segs) / float64(segs) * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0b := [3]float64{c0 * rOut, y0, s0 * rOut}
		o1b := [3]float64{c1 * rOut, y0, s1 * rOut}
		o0t := [3]float64{c0 * rOut, y1, s0 * rOut}
		o1t := [3]float64{c1 * rOut, y1, s1 * rOut}

		i0b := [3]float64{c0 * rIn, y0, s0 * rIn}
		i1b := [3]float64{c1 * rIn, y0, s1 * rIn}
		i0t := [3]float64{c0 * rIn, y1, s0 * rIn}
		i1t := [3]float64{c1 * rIn, y1, s1 * rIn}

		// Outer wall, inner wall, top face, bottom face.
		mhlmHoloAddQuadLocal(sub, xf, o0b, o0t, o1t, o1b)
		mhlmHoloAddQuadLocal(sub, xf, i0b, i1b, i1t, i0t)
		mhlmHoloAddQuadLocal(sub, xf, o0t, i0t, i1t, o1t)
		mhlmHoloAddQuadLocal(sub, xf, o0b, o1b, i1b, i0b)
	}
}

func mhlmHoloAddTorus(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 1e-7 || minorR <= 1e-7 {
		return
	}
	baseIdx := uint32(len(sub.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := float64(i%majorSegs) / float64(majorSegs) * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := float64(j%minorSegs) / float64(minorSegs) * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{ct * r, minorR * sp, st * r}
			ln := [3]float64{ct * cp, sp, st * cp}
			wp := xf.applyPoint(lp)
			wn := mhlmHoloNorm3(xf.applyDir(ln))
			sub.addVertex(wp[0], wp[1], wp[2], wn[0], wn[1], wn[2], u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addTri(a, d, c)
			sub.addTri(a, c, b)
		}
	}
}

// mhlmHoloAddSphere adds a UV sphere (hemisphereFrac in (0, 1]; 0.5 builds an upper dome).
func mhlmHoloAddSphere(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, radius float64, slices, stacks int, hemisphereFrac float64) {
	if slices < 6 || stacks < 3 || radius <= 1e-7 {
		return
	}
	maxPhi := math.Pi * mhlmHoloClamp(hemisphereFrac, 0.1, 1.0)
	baseIdx := uint32(len(sub.positions))
	stride := uint32(slices + 1)
	for iy := 0; iy <= stacks; iy++ {
		v := float64(iy) / float64(stacks)
		phi := v * maxPhi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for ix := 0; ix <= slices; ix++ {
			u := float64(ix) / float64(slices)
			theta := float64(ix%slices) / float64(slices) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			ln := [3]float64{sp * ct, cp, sp * st}
			lp := [3]float64{ln[0] * radius, ln[1] * radius, ln[2] * radius}
			wp := xf.applyPoint(lp)
			wn := mhlmHoloNorm3(xf.applyDir(ln))
			sub.addVertex(wp[0], wp[1], wp[2], wn[0], wn[1], wn[2], u, v)
		}
	}
	for iy := 0; iy < stacks; iy++ {
		for ix := 0; ix < slices; ix++ {
			a := baseIdx + uint32(iy)*stride + uint32(ix)
			b := a + stride
			c := b + 1
			d := a + 1
			if iy > 0 {
				sub.addTri(a, d, c)
			}
			if iy < stacks-1 || hemisphereFrac < 0.999 {
				sub.addTri(a, c, b)
			}
		}
	}
}

func mhlmHoloAddTube(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := mhlmHoloSub3(p1, p0)
	length := mhlmHoloLen3(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mhlmHoloNorm3(mhlmHoloCross3(ref, dir))
	vAxis := mhlmHoloNorm3(mhlmHoloCross3(dir, uAxis))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		rn := [3]float64{
			uAxis[0]*c + vAxis[0]*s,
			uAxis[1]*c + vAxis[1]*s,
			uAxis[2]*c + vAxis[2]*s,
		}
		norms[i] = rn
		ring0[i] = [3]float64{p0[0] + rn[0]*r0, p0[1] + rn[1]*r0, p0[2] + rn[2]*r0}
		ring1[i] = [3]float64{p1[0] + rn[0]*r1, p1[1] + rn[1]*r1, p1[2] + rn[2]*r1}
	}

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ii := i % segs
		uCoord := float64(i) / float64(segs)
		w0 := xf.applyPoint(ring0[ii])
		w1 := xf.applyPoint(ring1[ii])
		wn := mhlmHoloNorm3(xf.applyDir(norms[ii]))
		sub.addVertex(w0[0], w0[1], w0[2], wn[0], wn[1], wn[2], uCoord, 0)
		sub.addVertex(w1[0], w1[1], w1[2], wn[0], wn[1], wn[2], uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := baseIdx + uint32((i+1)*2)
		d := c + 1
		sub.addTri(a, c, d)
		sub.addTri(a, d, b)
	}
	mhlmHoloAddCapLocal(sub, xf, ring0, p0, true)
	mhlmHoloAddCapLocal(sub, xf, ring1, p1, false)
}

func mhlmHoloAddCapLocal(sub *mhlmHoloSubmesh, xf mhlmHoloTransform, ring [][3]float64, center [3]float64, flip bool) {
	n := len(ring)
	for i := 0; i < n; i++ {
		in := (i + 1) % n
		if flip {
			mhlmHoloAddTriLocal(sub, xf, center, ring[in], ring[i])
		} else {
			mhlmHoloAddTriLocal(sub, xf, center, ring[i], ring[in])
		}
	}
}

// --- Math & Utilities ---

func mhlmHoloSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mhlmHoloCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mhlmHoloLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mhlmHoloNorm3(v [3]float64) [3]float64 {
	l := mhlmHoloLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mhlmHoloDegenerateTri(a, b, c [3]float64) bool {
	return mhlmHoloLen3(mhlmHoloCross3(mhlmHoloSub3(b, a), mhlmHoloSub3(c, a))) < 1e-11
}

func mhlmHoloClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mhlmHoloSign(i int) float64 {
	if i%2 == 0 {
		return 1.0
	}
	return -1.0
}

func mhlmHoloCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mhlmHoloCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhlmHoloCleanZero(v[0]), mhlmHoloCleanZero(v[1]), mhlmHoloCleanZero(v[2])}
}

type mhlmHoloRNG struct {
	state uint64
}

func mhlmHoloNewRNG(seed int64) *mhlmHoloRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mhlmHoloRNG{state: s}
}

func (r *mhlmHoloRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhlmHoloRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mhlmHoloWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhologram-*.tmp")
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
