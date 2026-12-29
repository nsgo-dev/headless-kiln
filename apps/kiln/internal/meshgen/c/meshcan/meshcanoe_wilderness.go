package meshcan

import (
	"errors"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcncrDefaultStyle   = "birchbark"
	mcncrDefaultWidth   = 0.90
	mcncrDefaultDepth   = 4.80
	mcncrDefaultHeight  = 0.58
	mcncrDefaultPaddles = true
	mcncrDefaultSeed    = int64(1)
)

type mcncrOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Paddles bool
	Seed    int64
}

type mcncrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Paddles   bool       `json:"paddles"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcncrResult struct {
	clikit.Result
	mcncrReport
}

// mcncrPresets are the -style values of gen mesh canoe that build the wilderness canoes kiln gen mesh canoecraft built before it was merged into canoe, each naming the canoecraft style it builds.
var mcncrPresets = map[string]string{
	"wilderness-birchbark": "birchbark",
	"wilderness-cedar":     "cedar",
	"wilderness-aluminum":  "aluminum",
}

// mcncrPresetNames lists mcncrPresets in help order.
var mcncrPresetNames = []string{"wilderness-birchbark", "wilderness-cedar", "wilderness-aluminum"}

// mcncrArgs are the canoe flags the wilderness presets read.
type mcncrArgs struct {
	preset              string
	beam, length, depth float64
	paddles             int
	seed                int64
	out                 string
	asJSON              bool
}

// mcncrRun builds a wilderness preset with canoecraft's builder: -beam is its width, -length its hull length and -hull-depth its side height, each taking canoecraft's default and range when unset, and -paddles is 2 (its default) or 0.
func mcncrRun(a *clikit.IO, set map[string]bool, v mcncrArgs) error {
	for _, name := range []string{"rocker", "seats", "sail", "segments", "hull-color", "gunwale-color", "rib-color", "seat-color", "paddle-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	pickFloat := func(name string, flagValue, rDefault float64) float64 {
		if set[name] {
			return flagValue
		}
		return rDefault
	}
	width := pickFloat("beam", v.beam, mcncrDefaultWidth)
	depth := pickFloat("length", v.length, mcncrDefaultDepth)
	height := pickFloat("hull-depth", v.depth, mcncrDefaultHeight)
	paddles := mcncrDefaultPaddles
	if set["paddles"] {
		switch v.paddles {
		case 0:
			paddles = false
		case 2:
			paddles = true
		default:
			return clikit.Usagef("-paddles must be 0 or 2 with -style %s, got %d", v.preset, v.paddles)
		}
	}
	seed := mcncrDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	if !mcncrIsFinite(width) || width < 0.55 || width > 1.8 {
		return clikit.Usagef("-beam must be finite and in [0.55, 1.8] with -style %s, got %v", v.preset, width)
	}
	if !mcncrIsFinite(depth) || depth < 2.4 || depth > 8.0 {
		return clikit.Usagef("-length must be finite and in [2.4, 8.0] with -style %s, got %v", v.preset, depth)
	}
	if !mcncrIsFinite(height) || height < 0.30 || height > 1.4 {
		return clikit.Usagef("-hull-depth must be finite and in [0.30, 1.4] with -style %s, got %v", v.preset, height)
	}

	opts := mcncrOptions{
		Style:   mcncrPresets[v.preset],
		Width:   width,
		Depth:   depth,
		Height:  height,
		Paddles: paddles,
		Seed:    seed,
	}

	rep, err := mcncrWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mcncrResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcanoe"},
		mcncrReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, paddles=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.preset, rep.Width, rep.Depth, rep.Height, rep.Paddles, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mcncrNormalizeOptions(opts mcncrOptions) (mcncrOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mcncrDefaultStyle
	}
	switch opts.Style {
	case "birchbark", "cedar", "aluminum":
	default:
		return mcncrOptions{}, fmt.Errorf("gen mesh canoecraft: unsupported style %q", opts.Style)
	}
	if opts.Width == 0 {
		opts.Width = mcncrDefaultWidth
	}
	if opts.Depth == 0 {
		opts.Depth = mcncrDefaultDepth
	}
	if opts.Height == 0 {
		opts.Height = mcncrDefaultHeight
	}
	if !mcncrIsFinite(opts.Width) || opts.Width < 0.55 || opts.Width > 1.8 {
		return mcncrOptions{}, fmt.Errorf("gen mesh canoecraft: width must be in [0.55, 1.8], got %v", opts.Width)
	}
	if !mcncrIsFinite(opts.Depth) || opts.Depth < 2.4 || opts.Depth > 8.0 {
		return mcncrOptions{}, fmt.Errorf("gen mesh canoecraft: depth must be in [2.4, 8.0], got %v", opts.Depth)
	}
	if !mcncrIsFinite(opts.Height) || opts.Height < 0.30 || opts.Height > 1.4 {
		return mcncrOptions{}, fmt.Errorf("gen mesh canoecraft: height must be in [0.30, 1.4], got %v", opts.Height)
	}
	return opts, nil
}

type mcncrVec3 struct {
	x, y, z float64
}

type mcncrSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mcncrNewSubmesh(mat scenemodel.Material) *mcncrSubmesh {
	return &mcncrSubmesh{material: mat}
}

type mcncrMaterials struct {
	hullOuter    *mcncrSubmesh
	hullInner    *mcncrSubmesh
	hullAccent   *mcncrSubmesh
	gunwale      *mcncrSubmesh
	ribs         *mcncrSubmesh
	seatWeave    *mcncrSubmesh
	hardware     *mcncrSubmesh
	paddleWood   *mcncrSubmesh
	paddleAccent *mcncrSubmesh
}

func (m mcncrMaterials) list() []*mcncrSubmesh {
	return []*mcncrSubmesh{
		m.hullOuter,
		m.hullInner,
		m.hullAccent,
		m.gunwale,
		m.ribs,
		m.seatWeave,
		m.hardware,
		m.paddleWood,
		m.paddleAccent,
	}
}

func mcncrNewMaterials(style string) mcncrMaterials {
	var (
		outerRGB   [3]float64
		outerRough float32
		outerMetal float32

		innerRGB   [3]float64
		innerRough float32
		innerMetal float32

		accentRGB   [3]float64
		accentRough float32
		accentMetal float32

		gunwaleRGB   [3]float64
		gunwaleRough float32
		gunwaleMetal float32

		ribsRGB   [3]float64
		ribsRough float32
		ribsMetal float32

		weaveRGB   [3]float64
		weaveRough float32
		weaveMetal float32

		hwRGB   [3]float64
		hwRough float32
		hwMetal float32

		padWoodRGB   [3]float64
		padWoodRough float32

		padAccRGB   [3]float64
		padAccRough float32
	)

	switch style {
	case "cedar":
		// Varnished warm red-cedar strip planking, mahogany gunwales, woven cane, polished brass stem bands.
		outerRGB, outerRough, outerMetal = mcncrHexLinear(0x9E, 0x4A, 0x24), 0.24, 0.0
		innerRGB, innerRough, innerMetal = mcncrHexLinear(0xBA, 0x72, 0x3A), 0.30, 0.0
		accentRGB, accentRough, accentMetal = mcncrHexLinear(0x5A, 0x2A, 0x16), 0.26, 0.0
		gunwaleRGB, gunwaleRough, gunwaleMetal = mcncrHexLinear(0x4E, 0x28, 0x15), 0.34, 0.0
		ribsRGB, ribsRough, ribsMetal = mcncrHexLinear(0xC9, 0x8F, 0x52), 0.42, 0.0
		weaveRGB, weaveRough, weaveMetal = mcncrHexLinear(0xD2, 0xB4, 0x7A), 0.78, 0.0
		hwRGB, hwRough, hwMetal = mcncrHexLinear(0xD4, 0xA8, 0x46), 0.24, 0.92
		padWoodRGB, padWoodRough = mcncrHexLinear(0xB8, 0x7D, 0x44), 0.34
		padAccRGB, padAccRough = mcncrHexLinear(0x4B, 0x26, 0x14), 0.36
	case "aluminum":
		// Brushed marine-grade aluminum alloy hull, anodized ribs, stainless rivets & grab handles.
		outerRGB, outerRough, outerMetal = mcncrHexLinear(0xB8, 0xC0, 0xC8), 0.32, 0.88
		innerRGB, innerRough, innerMetal = mcncrHexLinear(0x96, 0x9F, 0xA8), 0.42, 0.82
		accentRGB, accentRough, accentMetal = mcncrHexLinear(0x4A, 0x52, 0x5C), 0.46, 0.78
		gunwaleRGB, gunwaleRough, gunwaleMetal = mcncrHexLinear(0x74, 0x7E, 0x88), 0.36, 0.86
		ribsRGB, ribsRough, ribsMetal = mcncrHexLinear(0x88, 0x92, 0x9C), 0.40, 0.84
		weaveRGB, weaveRough, weaveMetal = mcncrHexLinear(0xA4, 0xAC, 0xB5), 0.44, 0.80
		hwRGB, hwRough, hwMetal = mcncrHexLinear(0xD8, 0xDE, 0xE4), 0.22, 0.95
		padWoodRGB, padWoodRough = mcncrHexLinear(0xC4, 0x92, 0x56), 0.46
		padAccRGB, padAccRough = mcncrHexLinear(0x2E, 0x35, 0x3C), 0.54
	default: // birchbark
		// Pale stitched birchbark exterior, warm white-cedar ribs, dark spruce-root lashings.
		outerRGB, outerRough, outerMetal = mcncrHexLinear(0xD9, 0xC4, 0x9B), 0.74, 0.0
		innerRGB, innerRough, innerMetal = mcncrHexLinear(0xA8, 0x7B, 0x4B), 0.68, 0.0
		accentRGB, accentRough, accentMetal = mcncrHexLinear(0x7A, 0x55, 0x35), 0.82, 0.0
		gunwaleRGB, gunwaleRough, gunwaleMetal = mcncrHexLinear(0x8F, 0x67, 0x3D), 0.64, 0.0
		ribsRGB, ribsRough, ribsMetal = mcncrHexLinear(0xBA, 0x8F, 0x5B), 0.66, 0.0
		weaveRGB, weaveRough, weaveMetal = mcncrHexLinear(0xC6, 0xA6, 0x6E), 0.84, 0.0
		hwRGB, hwRough, hwMetal = mcncrHexLinear(0x2F, 0x1F, 0x14), 0.86, 0.0
		padWoodRGB, padWoodRough = mcncrHexLinear(0xC2, 0x95, 0x5E), 0.56
		padAccRGB, padAccRough = mcncrHexLinear(0x3D, 0x26, 0x17), 0.72
	}

	return mcncrMaterials{
		hullOuter: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_hull_outer",
			BaseColor: mcncrVec4Color(outerRGB),
			Roughness: outerRough,
			Metallic:  outerMetal,
		}),
		hullInner: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_hull_inner",
			BaseColor: mcncrVec4Color(innerRGB),
			Roughness: innerRough,
			Metallic:  innerMetal,
		}),
		hullAccent: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_hull_accent",
			BaseColor: mcncrVec4Color(accentRGB),
			Roughness: accentRough,
			Metallic:  accentMetal,
		}),
		gunwale: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_gunwale",
			BaseColor: mcncrVec4Color(gunwaleRGB),
			Roughness: gunwaleRough,
			Metallic:  gunwaleMetal,
		}),
		ribs: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_ribs",
			BaseColor: mcncrVec4Color(ribsRGB),
			Roughness: ribsRough,
			Metallic:  ribsMetal,
		}),
		seatWeave: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_seat_weave",
			BaseColor: mcncrVec4Color(weaveRGB),
			Roughness: weaveRough,
			Metallic:  weaveMetal,
		}),
		hardware: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_hardware",
			BaseColor: mcncrVec4Color(hwRGB),
			Roughness: hwRough,
			Metallic:  hwMetal,
		}),
		paddleWood: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_paddle_wood",
			BaseColor: mcncrVec4Color(padWoodRGB),
			Roughness: padWoodRough,
			Metallic:  0.0,
		}),
		paddleAccent: mcncrNewSubmesh(scenemodel.Material{
			Name:      "canoe_paddle_accent",
			BaseColor: mcncrVec4Color(padAccRGB),
			Roughness: padAccRough,
			Metallic:  0.0,
		}),
	}
}

// mcncrHullProfile holds parametric shape constants for the canoe hull.
type mcncrHullProfile struct {
	style      string
	halfBeam   float64
	halfLen    float64
	midHeight  float64
	sheerRise  float64
	prowBoost  float64
	rocker     float64
	shellThick float64
	beamPow    float64
	bilgePow   float64
	sidePow    float64
}

func mcncrMakeProfile(cfg mcncrOptions) mcncrHullProfile {
	p := mcncrHullProfile{
		style:      cfg.Style,
		halfBeam:   cfg.Width * 0.5,
		halfLen:    cfg.Depth * 0.5,
		midHeight:  cfg.Height * 0.64,
		sheerRise:  cfg.Height * 0.34,
		prowBoost:  0.0,
		rocker:     cfg.Height * 0.14,
		shellThick: math.Max(0.014, cfg.Width*0.020),
		beamPow:    0.70,
		bilgePow:   0.82,
		sidePow:    1.32,
	}

	switch cfg.Style {
	case "birchbark":
		// High curved woodland prows, deeper rocker, fuller rounded bilge.
		p.midHeight = cfg.Height * 0.56
		p.sheerRise = cfg.Height * 0.28
		p.prowBoost = cfg.Height * 0.16
		p.rocker = cfg.Height * 0.18
		p.shellThick = math.Max(0.016, cfg.Width*0.022)
		p.beamPow = 0.66
		p.bilgePow = 0.78
		p.sidePow = 1.26
	case "cedar":
		// Sleek touring lines with refined upturned stems and smooth tumblehome.
		p.midHeight = cfg.Height * 0.62
		p.sheerRise = cfg.Height * 0.36
		p.prowBoost = cfg.Height * 0.04
		p.rocker = cfg.Height * 0.12
		p.shellThick = math.Max(0.015, cfg.Width*0.020)
		p.beamPow = 0.72
		p.bilgePow = 0.84
		p.sidePow = 1.35
	case "aluminum":
		// Broad stable outfitter hull with crisp sheer and modest rocker.
		p.midHeight = cfg.Height * 0.68
		p.sheerRise = cfg.Height * 0.28
		p.prowBoost = cfg.Height * 0.02
		p.rocker = cfg.Height * 0.09
		p.shellThick = math.Max(0.012, cfg.Width*0.015)
		p.beamPow = 0.64
		p.bilgePow = 0.80
		p.sidePow = 1.42
	}
	return p
}

// beamAt returns the half-width at normalized station u in [-1, 1].
func (p mcncrHullProfile) beamAt(u float64) float64 {
	au := math.Min(1.0, math.Abs(u))
	base := math.Max(0.0, 1.0-au*au)
	stemMin := math.Max(0.008, p.halfBeam*0.024)
	return stemMin + (p.halfBeam-stemMin)*math.Pow(base, p.beamPow)
}

// keelYAt returns the bottom keel height at normalized station u in [-1, 1].
func (p mcncrHullProfile) keelYAt(u float64) float64 {
	au := math.Min(1.0, math.Abs(u))
	// Smooth flat midship bottom rising toward upturned bow/stern stems.
	r := p.rocker * math.Pow(au, 3.6)
	if au > 0.88 {
		t := (au - 0.88) / 0.12
		r += p.midHeight * 0.38 * t * t
	}
	return r
}

// sheerYAt returns the gunwale elevation at normalized station u in [-1, 1].
func (p mcncrHullProfile) sheerYAt(u float64) float64 {
	au := math.Min(1.0, math.Abs(u))
	y := p.midHeight + p.sheerRise*math.Pow(au, 2.35)
	if p.prowBoost > 0 && au > 0.70 {
		t := (au - 0.70) / 0.30
		y += p.prowBoost * t * t * (3.0 - 2.0*t)
	}
	return y
}

// zAt maps normalized u in [-1, 1] to Z coordinate.
func (p mcncrHullProfile) zAt(u float64) float64 {
	return u * p.halfLen
}

// outerPoint evaluates a point on the outer hull surface for u in [-1, 1], v in [-1, 1].
func (p mcncrHullProfile) outerPoint(u, v float64) mcncrVec3 {
	b := p.beamAt(u)
	y0 := p.keelYAt(u)
	y1 := p.sheerYAt(u)
	if y1 < y0+0.02 {
		y1 = y0 + 0.02
	}
	s := math.Min(1.0, math.Abs(v))
	sign := 1.0
	if v < 0 {
		sign = -1.0
	}
	xMag := b * math.Pow(math.Sin(s*math.Pi*0.5), p.bilgePow)
	yFrac := math.Pow(1.0-math.Cos(s*math.Pi*0.5), p.sidePow)
	return mcncrVec3{
		x: sign * xMag,
		y: y0 + (y1-y0)*yFrac,
		z: p.zAt(u),
	}
}

// innerPoint evaluates a point on the inner hull surface inset by shellThick.
func (p mcncrHullProfile) innerPoint(u, v float64) mcncrVec3 {
	pt := p.outerPoint(u, v)
	// Compute approximate inward normal in the cross-section plane.
	eps := 0.015
	v0 := math.Max(-1.0, v-eps)
	v1 := math.Min(1.0, v+eps)
	p0 := p.outerPoint(u, v0)
	p1 := p.outerPoint(u, v1)
	tx := p1.x - p0.x
	ty := p1.y - p0.y
	// Tangent along increasing v goes from port gunwale (-x, high y) down to keel (0, low y) up to starboard (+x, high y).
	// Inward normal is (-ty, tx) normalized, which points (+x, +y) on port and (-x, +y) on starboard and (0, +1) at keel.
	nx, ny, _ := mcncrNormalize3(-ty, tx, 0)

	// Fade thickness slightly right at the narrowest stem tips to avoid self-intersection.
	au := math.Abs(u)
	taper := 1.0
	if au > 0.88 {
		taper = math.Max(0.28, 1.0-(au-0.88)/0.12*0.72)
	}
	thick := p.shellThick * taper

	inX := pt.x + nx*thick
	// Clamp inner X so port never crosses X=0 to starboard and vice versa.
	if v < 0 && inX > -0.002 {
		inX = -0.002
	} else if v > 0 && inX < 0.002 {
		inX = 0.002
	} else if math.Abs(v) < 1e-6 {
		inX = 0
	}

	inY := pt.y + ny*thick
	return mcncrVec3{x: inX, y: inY, z: pt.z}
}

func mcncrBuild(opts mcncrOptions) (*scenemodel.Built, mcncrReport, error) {
	cfg, err := mcncrNormalizeOptions(opts)
	if err != nil {
		return nil, mcncrReport{}, err
	}

	rng := mcncrNewRNG(cfg.Seed)
	mats := mcncrNewMaterials(cfg.Style)
	prof := mcncrMakeProfile(cfg)

	// 1. Lofted double-ended outer & inner hull shells + closed rim & stems.
	mcncrBuildHull(prof, mats)

	// 2. Curved port & starboard gunwale trim rails (inwale + outwale).
	mcncrBuildGunwales(prof, mats)

	// 3. Bow & stern triangular deck plates (+ grab handles / aluminum bulkheads).
	mcncrBuildDecks(prof, mats)

	// 4. Bent interior ribs hugging the inner hull cross-section.
	mcncrBuildInteriorRibs(prof, mats)

	// 5. Center portage yoke thwart + bow/stern stability thwarts.
	mcncrBuildThwarts(prof, mats)

	// 6. Woven cane (or ribbed aluminum) bow & stern bench seats with hangers.
	mcncrBuildSeats(prof, mats)

	// 7. Style-specific signature details.
	switch cfg.Style {
	case "birchbark":
		mcncrBuildBirchbarkDetails(prof, rng, mats)
	case "cedar":
		mcncrBuildCedarDetails(prof, mats)
	case "aluminum":
		mcncrBuildAluminumDetails(prof, mats)
	}

	// 8. Optional pair of carved T-grip wooden paddles resting inside the hull.
	if cfg.Paddles {
		mcncrBuildPaddles(prof, rng, mats)
	}

	submeshes := mats.list()

	// Ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for i := range sm.positions {
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mcncrReport{}, fmt.Errorf("gen mesh canoecraft: style %q produced no geometry", cfg.Style)
	}

	nodeName := "canoecraft_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcncrReport{}, fmt.Errorf("gen mesh canoecraft: build scene graph: %w", err)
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

	rep := mcncrReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Paddles:   cfg.Paddles,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcncrCleanVec3(bMin),
		BoundsMax: mcncrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcncrWriteGLB(outPath string, opts mcncrOptions) (mcncrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcncrReport{}, errors.New("gen mesh canoecraft: output path is required")
	}

	built, rep, err := mcncrBuild(opts)
	if err != nil {
		return mcncrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcncrReport{}, fmt.Errorf("gen mesh canoecraft: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcncrReport{}, fmt.Errorf("gen mesh canoecraft: mkdir: %w", err)
	}
	if err := mcncrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcncrReport{}, fmt.Errorf("gen mesh canoecraft: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// 1. Lofted Outer & Inner Canoe Hull
// ---------------------------------------------------------------------------

func mcncrBuildHull(prof mcncrHullProfile, mats mcncrMaterials) {
	const uSegs = 40
	const vSegs = 22

	outerGrid := make([][]mcncrVec3, uSegs+1)
	innerGrid := make([][]mcncrVec3, uSegs+1)
	for iu := 0; iu <= uSegs; iu++ {
		// Cosine-clustered longitudinal spacing concentrates resolution near the curved stems.
		t := float64(iu) / float64(uSegs)
		u := -math.Cos(t * math.Pi)
		outerGrid[iu] = make([]mcncrVec3, vSegs+1)
		innerGrid[iu] = make([]mcncrVec3, vSegs+1)
		for iv := 0; iv <= vSegs; iv++ {
			v := -1.0 + 2.0*float64(iv)/float64(vSegs)
			outerGrid[iu][iv] = prof.outerPoint(u, v)
			innerGrid[iu][iv] = prof.innerPoint(u, v)
		}
	}

	// Emit smooth lofted outer shell (outward-facing normals).
	mcncrAddSmoothGrid(mats.hullOuter, outerGrid, true, prof.halfLen*2.0, prof.halfBeam*2.0)

	// Emit smooth lofted inner shell (inward-facing normals).
	mcncrAddSmoothGrid(mats.hullInner, innerGrid, false, prof.halfLen*2.0, prof.halfBeam*2.0)

	// Close the top rim strip between outer and inner shells along port (iv=0) and starboard (iv=vSegs).
	for iu := 0; iu < uSegs; iu++ {
		// Port rim (iv=0): normal points +Y.
		mcncrAddQuad(mats.gunwale,
			outerGrid[iu][0],
			outerGrid[iu+1][0],
			innerGrid[iu+1][0],
			innerGrid[iu][0],
		)
		// Starboard rim (iv=vSegs): normal points +Y.
		mcncrAddQuad(mats.gunwale,
			innerGrid[iu][vSegs],
			innerGrid[iu+1][vSegs],
			outerGrid[iu+1][vSegs],
			outerGrid[iu][vSegs],
		)
	}

	// Close stern (iu=0) and bow (iu=uSegs) stem thickness caps.
	for iv := 0; iv < vSegs; iv++ {
		// Stern cap (normal roughly -Z).
		mcncrAddQuad(mats.hullAccent,
			outerGrid[0][iv],
			innerGrid[0][iv],
			innerGrid[0][iv+1],
			outerGrid[0][iv+1],
		)
		// Bow cap (normal roughly +Z).
		mcncrAddQuad(mats.hullAccent,
			outerGrid[uSegs][iv+1],
			innerGrid[uSegs][iv+1],
			innerGrid[uSegs][iv],
			outerGrid[uSegs][iv],
		)
	}
}

// mcncrAddSmoothGrid emits a regular quad grid with smooth per-vertex normals.
func mcncrAddSmoothGrid(sm *mcncrSubmesh, grid [][]mcncrVec3, flip bool, uScale, vScale float64) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}

	normals := make([][]mcncrVec3, rows)
	for r := 0; r < rows; r++ {
		normals[r] = make([]mcncrVec3, cols)
		rPrev := r - 1
		if rPrev < 0 {
			rPrev = 0
		}
		rNext := r + 1
		if rNext >= rows {
			rNext = rows - 1
		}
		for c := 0; c < cols; c++ {
			cPrev := c - 1
			if cPrev < 0 {
				cPrev = 0
			}
			cNext := c + 1
			if cNext >= cols {
				cNext = cols - 1
			}
			du := mcncrSub(grid[rNext][c], grid[rPrev][c])
			dv := mcncrSub(grid[r][cNext], grid[r][cPrev])
			// du is +Z, dv is port->keel->starboard (+X at keel, -Y on port, +Y on starboard).
			// du x dv points outward (down at keel, -X on port, +X on starboard).
			n := mcncrCross(du, dv)
			if flip {
				n = mcncrScale(n, -1.0)
			}
			normals[r][c] = mcncrNormalizeVec(n)
		}
	}

	base := uint32(len(sm.positions))
	for r := 0; r < rows; r++ {
		uf := float32(float64(r) / float64(rows-1) * uScale)
		for c := 0; c < cols; c++ {
			vf := float32(float64(c) / float64(cols-1) * vScale)
			pt := grid[r][c]
			nm := normals[r][c]
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(pt.x), Y: float32(pt.y), Z: float32(pt.z)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nm.x), Y: float32(nm.y), Z: float32(nm.z)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: uf, Y: vf})
		}
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			i00 := base + uint32(r*cols+c)
			i10 := base + uint32((r+1)*cols+c)
			i11 := base + uint32((r+1)*cols+c+1)
			i01 := base + uint32(r*cols+c+1)
			if flip {
				sm.indices = append(sm.indices, i00, i01, i11, i00, i11, i10)
			} else {
				sm.indices = append(sm.indices, i00, i10, i11, i00, i11, i01)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// 2. Curved Gunwale Trim Rails (Inwale + Outwale)
// ---------------------------------------------------------------------------

func mcncrBuildGunwales(prof mcncrHullProfile, mats mcncrMaterials) {
	const segs = 40
	railW := math.Max(0.022, prof.halfBeam*0.068)
	railH := math.Max(0.024, prof.midHeight*0.078)

	for _, side := range []float64{-1.0, 1.0} {
		path := make([]mcncrVec3, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			u := -math.Cos(t * math.Pi)
			outPt := prof.outerPoint(u, side)
			inPt := prof.innerPoint(u, side)
			mid := mcncrScale(mcncrAdd(outPt, inPt), 0.5)
			mid.y += railH * 0.25
			path[i] = mid
		}
		mcncrAddSweptRect(mats.gunwale, path, railW, railH)

		// Secondary lower rub-rail strip along the outside of the gunwale.
		rubPath := make([]mcncrVec3, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			u := -math.Cos(t * math.Pi)
			outPt := prof.outerPoint(u, side)
			rubPath[i] = mcncrVec3{
				x: outPt.x + side*railW*0.32,
				y: outPt.y - railH*0.20,
				z: outPt.z,
			}
		}
		mcncrAddSweptRect(mats.hullAccent, rubPath, railW*0.42, railH*0.48)
	}
}

// ---------------------------------------------------------------------------
// 3. Bow & Stern Triangular Deck Plates & Carry Handles
// ---------------------------------------------------------------------------

func mcncrBuildDecks(prof mcncrHullProfile, mats mcncrMaterials) {
	deckThick := math.Max(0.016, prof.midHeight*0.048)
	const deckSteps = 8

	for _, dir := range []float64{-1.0, 1.0} {
		uStart := 0.77 * dir
		uEnd := 0.985 * dir
		// Build layered deck plate spanning port to starboard inner gunwales.
		for i := 0; i < deckSteps; i++ {
			t0 := float64(i) / float64(deckSteps)
			t1 := float64(i+1) / float64(deckSteps)
			u0 := uStart + (uEnd-uStart)*t0
			u1 := uStart + (uEnd-uStart)*t1

			pL0 := prof.innerPoint(u0, -1.0)
			pR0 := prof.innerPoint(u0, 1.0)
			pL1 := prof.innerPoint(u1, -1.0)
			pR1 := prof.innerPoint(u1, 1.0)

			// Slight upward crown at centerline for water runoff.
			topY0 := pL0.y + deckThick*0.18
			topY1 := pL1.y + deckThick*0.18
			botY0 := topY0 - deckThick
			botY1 := topY1 - deckThick

			aT := mcncrVec3{pL0.x, topY0, pL0.z}
			bT := mcncrVec3{pR0.x, topY0, pR0.z}
			cT := mcncrVec3{pR1.x, topY1, pR1.z}
			dT := mcncrVec3{pL1.x, topY1, pL1.z}

			aB := mcncrVec3{pL0.x, botY0, pL0.z}
			bB := mcncrVec3{pR0.x, botY0, pR0.z}
			cB := mcncrVec3{pR1.x, botY1, pR1.z}
			dB := mcncrVec3{pL1.x, botY1, pL1.z}

			if dir > 0 {
				mcncrAddQuad(mats.gunwale, aT, dT, cT, bT)
				mcncrAddQuad(mats.gunwale, aB, bB, cB, dB)
			} else {
				mcncrAddQuad(mats.gunwale, dT, aT, bT, cT)
				mcncrAddQuad(mats.gunwale, dB, cB, bB, aB)
			}

			// Front coaming edge at uStart.
			if i == 0 {
				if dir > 0 {
					mcncrAddQuad(mats.hullAccent, aB, aT, bT, bB)
				} else {
					mcncrAddQuad(mats.hullAccent, bB, bT, aT, aB)
				}
			}
		}

		// Carry handle / grab thwart just inboard of the deck plate.
		uHandle := 0.75 * dir
		hL := prof.innerPoint(uHandle, -1.0)
		hR := prof.innerPoint(uHandle, 1.0)
		handleR := math.Max(0.011, prof.midHeight*0.032)
		hY := hL.y - deckThick*0.9
		mcncrAddCylinderSegment(mats.hardware,
			mcncrVec3{hL.x, hY, hL.z},
			mcncrVec3{hR.x, hY, hR.z},
			handleR, handleR, 10, true,
		)
	}
}

// ---------------------------------------------------------------------------
// 4. Bent Interior Ribs
// ---------------------------------------------------------------------------

func mcncrBuildInteriorRibs(prof mcncrHullProfile, mats mcncrMaterials) {
	ribCount := 13
	if prof.style == "birchbark" {
		ribCount = 15
	} else if prof.style == "aluminum" {
		ribCount = 11
	}

	ribW := math.Max(0.024, prof.halfLen*0.014)
	ribH := math.Max(0.012, prof.shellThick*0.85)
	if prof.style == "aluminum" {
		ribW *= 0.78
		ribH *= 1.15
	}

	const ribSegs = 16
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		u := -0.74 + 1.48*t
		path := make([]mcncrVec3, ribSegs+1)
		for iv := 0; iv <= ribSegs; iv++ {
			v := -0.96 + 1.92*float64(iv)/float64(ribSegs)
			pt := prof.innerPoint(u, v)
			// Lift slightly inward along Y/X so ribs sit cleanly proud of inner hull.
			pt.y += ribH * 0.45
			path[iv] = pt
		}
		mcncrAddSweptRect(mats.ribs, path, ribW, ribH)
	}
}

// ---------------------------------------------------------------------------
// 5. Center Portage Yoke Thwart & Stability Thwarts
// ---------------------------------------------------------------------------

func mcncrBuildThwarts(prof mcncrHullProfile, mats mcncrMaterials) {
	// Center contoured portage yoke at u = 0.
	yokeL := prof.innerPoint(0.0, -1.0)
	yokeR := prof.innerPoint(0.0, 1.0)
	yokeY := yokeL.y - prof.midHeight*0.09
	yokeThick := math.Max(0.022, prof.midHeight*0.062)
	yokeSpan := yokeR.x - yokeL.x
	const yokeSegs = 18

	// Build sculpted portage yoke with a central neck cutout curved toward -Z.
	prevTopA, prevTopB := mcncrVec3{}, mcncrVec3{}
	prevBotA, prevBotB := mcncrVec3{}, mcncrVec3{}
	for i := 0; i <= yokeSegs; i++ {
		f := float64(i) / float64(yokeSegs)
		x := yokeL.x + yokeSpan*f
		// Normalized distance from center in [-1, 1].
		c := (f - 0.5) * 2.0
		// Wider at center shoulders, narrower at gunwale ends, with neck relief notch.
		baseDepth := prof.halfBeam * (0.16 + 0.10*math.Exp(-c*c*4.0))
		neckCut := 0.0
		if math.Abs(c) < 0.34 {
			nc := 1.0 - (c/0.34)*(c/0.34)
			neckCut = prof.halfBeam * 0.11 * nc * nc
		}
		zFront := baseDepth * 0.5
		zBack := -baseDepth*0.5 + neckCut

		curTopA := mcncrVec3{x, yokeY + yokeThick*0.5, zBack}
		curTopB := mcncrVec3{x, yokeY + yokeThick*0.5, zFront}
		curBotA := mcncrVec3{x, yokeY - yokeThick*0.5, zBack}
		curBotB := mcncrVec3{x, yokeY - yokeThick*0.5, zFront}

		if i > 0 {
			// Top face (+Y)
			mcncrAddQuad(mats.gunwale, prevTopA, prevTopB, curTopB, curTopA)
			// Bottom face (-Y)
			mcncrAddQuad(mats.gunwale, prevBotB, prevBotA, curBotA, curBotB)
			// Front edge (+Z)
			mcncrAddQuad(mats.gunwale, prevBotB, curBotB, curTopB, prevTopB)
			// Back edge (-Z)
			mcncrAddQuad(mats.gunwale, curBotA, prevBotA, prevTopA, curTopA)
		}
		if i == 0 {
			mcncrAddQuad(mats.gunwale, curBotA, curBotB, curTopB, curTopA)
		}
		if i == yokeSegs {
			mcncrAddQuad(mats.gunwale, curBotB, curBotA, curTopA, curTopB)
		}
		prevTopA, prevTopB = curTopA, curTopB
		prevBotA, prevBotB = curBotA, curBotB
	}

	// Yoke end mounting bolts.
	boltR := math.Max(0.006, yokeThick*0.24)
	for _, xPos := range []float64{yokeL.x + 0.025, yokeR.x - 0.025} {
		mcncrAddCylinderSegment(mats.hardware,
			mcncrVec3{xPos, yokeY - yokeThick*0.65, 0},
			mcncrVec3{xPos, yokeL.y + 0.012, 0},
			boltR, boltR, 8, true,
		)
	}

	// Two secondary structural thwarts forward and aft of center.
	for _, u := range []float64{-0.26, 0.26} {
		tL := prof.innerPoint(u, -1.0)
		tR := prof.innerPoint(u, 1.0)
		tY := tL.y - prof.midHeight*0.10
		tW := tR.x - tL.x
		tD := math.Max(0.038, prof.halfBeam*0.095)
		tH := math.Max(0.018, prof.midHeight*0.048)
		mcncrAddBox(mats.gunwale, mcncrVec3{0, tY, tL.z}, tW, tH, tD)
		// Mounting bolts.
		for _, sx := range []float64{-1.0, 1.0} {
			bx := sx * (tW*0.5 - 0.022)
			mcncrAddCylinderSegment(mats.hardware,
				mcncrVec3{bx, tY - tH*0.6, tL.z},
				mcncrVec3{bx, tL.y + 0.01, tL.z},
				boltR*0.9, boltR*0.9, 8, true,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// 6. Woven Cane Bow & Stern Bench Seats
// ---------------------------------------------------------------------------

func mcncrBuildSeats(prof mcncrHullProfile, mats mcncrMaterials) {
	seatU := []float64{-0.48, 0.48}
	seatDepth := math.Max(0.20, prof.halfLen*0.115)
	frameBar := math.Max(0.024, seatDepth*0.11)
	frameH := math.Max(0.020, prof.midHeight*0.055)
	hangerR := math.Max(0.008, frameBar*0.30)

	for _, u := range seatU {
		pL := prof.innerPoint(u, -0.92)
		pR := prof.innerPoint(u, 0.92)
		gunL := prof.innerPoint(u, -1.0)
		gunR := prof.innerPoint(u, 1.0)

		seatY := gunL.y - prof.midHeight*0.24
		seatW := (pR.x - pL.x) * 0.94
		if seatW < 0.24 {
			seatW = 0.24
		}
		zCenter := pL.z

		// Outer hardwood/alloy seat frame rails (front, back, left, right).
		mcncrAddBox(mats.gunwale, mcncrVec3{0, seatY, zCenter - seatDepth*0.5 + frameBar*0.5}, seatW, frameH, frameBar)
		mcncrAddBox(mats.gunwale, mcncrVec3{0, seatY, zCenter + seatDepth*0.5 - frameBar*0.5}, seatW, frameH, frameBar)
		mcncrAddBox(mats.gunwale, mcncrVec3{-seatW*0.5 + frameBar*0.5, seatY, zCenter}, frameBar, frameH, seatDepth-frameBar*2)
		mcncrAddBox(mats.gunwale, mcncrVec3{seatW*0.5 - frameBar*0.5, seatY, zCenter}, frameBar, frameH, seatDepth-frameBar*2)

		// Inner woven cane lattice (or ribbed aluminum bench slats).
		innerW := math.Max(0.10, seatW-frameBar*2.0)
		innerD := math.Max(0.08, seatDepth-frameBar*2.0)
		if prof.style == "aluminum" {
			// Ribbed aluminum bench deck with drainage channels.
			slatCount := 5
			slatD := innerD / float64(slatCount) * 0.78
			for s := 0; s < slatCount; s++ {
				sz := zCenter - innerD*0.5 + (float64(s)+0.5)*innerD/float64(slatCount)
				mcncrAddBox(mats.seatWeave, mcncrVec3{0, seatY + frameH*0.10, sz}, innerW, frameH*0.42, slatD)
			}
		} else {
			// Base woven cane panel + crisscrossed rattan strips.
			mcncrAddBox(mats.seatWeave, mcncrVec3{0, seatY, zCenter}, innerW, frameH*0.28, innerD)
			stripThick := frameH * 0.16
			stripW := math.Max(0.010, innerW*0.045)
			xStrips := 9
			for ix := 0; ix < xStrips; ix++ {
				sx := -innerW*0.46 + innerW*0.92*float64(ix)/float64(xStrips-1)
				mcncrAddBox(mats.seatWeave, mcncrVec3{sx, seatY + frameH*0.18, zCenter}, stripW, stripThick, innerD*0.96)
			}
			zStrips := 5
			for iz := 0; iz < zStrips; iz++ {
				sz := zCenter - innerD*0.42 + innerD*0.84*float64(iz)/float64(zStrips-1)
				mcncrAddBox(mats.hullAccent, mcncrVec3{0, seatY + frameH*0.22, sz}, innerW*0.96, stripThick*0.7, stripW*0.85)
			}
		}

		// Four vertical suspension hanger dowels connecting seat corners to gunwales.
		for _, sx := range []float64{-1.0, 1.0} {
			gx := gunR.x
			if sx < 0 {
				gx = gunL.x
			}
			hx := sx * (seatW*0.5 - frameBar*0.6)
			// Blend slightly toward gunwale X.
			topX := hx*0.45 + gx*0.55
			for _, sz := range []float64{-1.0, 1.0} {
				hz := zCenter + sz*(seatDepth*0.5-frameBar*0.6)
				mcncrAddCylinderSegment(mats.hardware,
					mcncrVec3{hx, seatY - frameH*0.35, hz},
					mcncrVec3{topX, gunL.y - 0.005, hz},
					hangerR, hangerR, 8, true,
				)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// 7. Style-Specific Details
// ---------------------------------------------------------------------------

// Birchbark: dark spruce-root lashings along gunwales, vertical stitched bark panel seams, and prow wraps.
func mcncrBuildBirchbarkDetails(prof mcncrHullProfile, rng *mcncrRNG, mats mcncrMaterials) {
	// Gunwale spruce-root lashings wrapping around port & starboard rails.
	lashingCount := 26
	lashR := math.Max(0.006, prof.halfBeam*0.016)
	railH := math.Max(0.024, prof.midHeight*0.078)
	railW := math.Max(0.022, prof.halfBeam*0.068)

	for _, side := range []float64{-1.0, 1.0} {
		for i := 0; i < lashingCount; i++ {
			t := float64(i) / float64(lashingCount-1)
			u := -0.92 + 1.84*t + (rng.Float64()-0.5)*0.012
			u = math.Max(-0.95, math.Min(0.95, u))
			outPt := prof.outerPoint(u, side)
			inPt := prof.innerPoint(u, side)
			mid := mcncrScale(mcncrAdd(outPt, inPt), 0.5)
			// Draw a tight U-loop wrap over the gunwale.
			pOutBot := mcncrVec3{outPt.x + side*railW*0.42, outPt.y - railH*0.55, outPt.z}
			pOutTop := mcncrVec3{outPt.x + side*railW*0.38, mid.y + railH*0.78, outPt.z}
			pInTop := mcncrVec3{inPt.x - side*railW*0.38, mid.y + railH*0.78, inPt.z}
			pInBot := mcncrVec3{inPt.x - side*railW*0.42, inPt.y - railH*0.55, inPt.z}
			mcncrAddCylinderSegment(mats.hardware, pOutBot, pOutTop, lashR, lashR, 6, true)
			mcncrAddCylinderSegment(mats.hardware, pOutTop, pInTop, lashR, lashR, 6, true)
			mcncrAddCylinderSegment(mats.hardware, pInTop, pInBot, lashR, lashR, 6, true)
		}
	}

	// Vertical stitched bark panel seams on the outer hull.
	seamU := []float64{-0.62, -0.22, 0.22, 0.62}
	stitchR := math.Max(0.0045, prof.shellThick*0.26)
	const seamSteps = 12
	for _, u := range seamU {
		for _, side := range []float64{-1.0, 1.0} {
			path := make([]mcncrVec3, seamSteps+1)
			for k := 0; k <= seamSteps; k++ {
				v := side * (0.14 + 0.84*float64(k)/float64(seamSteps))
				pt := prof.outerPoint(u, v)
				pt.x += side * 0.004
				pt.y -= 0.002
				path[k] = pt
			}
			mcncrAddSweptRect(mats.hullAccent, path, stitchR*2.0, stitchR*1.4)
			// Cross-stitches along the bark seam.
			for k := 1; k < seamSteps; k += 2 {
				pt := path[k]
				mcncrAddCylinderSegment(mats.hardware,
					mcncrVec3{pt.x + side*0.003, pt.y, pt.z - 0.016},
					mcncrVec3{pt.x + side*0.003, pt.y, pt.z + 0.016},
					stitchR*0.85, stitchR*0.85, 6, true,
				)
			}
		}
	}

	// Decorative high-prow spruce-root end-seam lashings at bow & stern stems.
	for _, dir := range []float64{-1.0, 1.0} {
		for k := 0; k < 7; k++ {
			v := 0.20 + 0.78*float64(k)/6.0
			pL := prof.outerPoint(0.965*dir, -v)
			pR := prof.outerPoint(0.965*dir, v)
			mcncrAddCylinderSegment(mats.hardware,
				mcncrVec3{pL.x - 0.004, pL.y, pL.z + dir*0.004},
				mcncrVec3{pR.x + 0.004, pR.y, pR.z + dir*0.004},
				lashR*1.05, lashR*1.05, 6, true,
			)
		}
	}
}

// Cedar: varnished strip accent bands along the waterline/sheer + polished brass stem bands.
func mcncrBuildCedarDetails(prof mcncrHullProfile, mats mcncrMaterials) {
	// Contrasting dark cedar accent feature strips along port & starboard flanks.
	const segs = 36
	stripW := math.Max(0.010, prof.shellThick*0.55)
	stripH := math.Max(0.018, prof.midHeight*0.052)

	for _, side := range []float64{-1.0, 1.0} {
		for _, vFrac := range []float64{0.62, 0.80} {
			path := make([]mcncrVec3, segs+1)
			for i := 0; i <= segs; i++ {
				t := float64(i) / float64(segs)
				u := -0.94 + 1.88*t
				pt := prof.outerPoint(u, side*vFrac)
				pt.x += side * 0.0035
				path[i] = pt
			}
			mcncrAddSweptRect(mats.hullAccent, path, stripW, stripH)
		}
	}

	// Polished brass stem bands hugging bow & stern cutwaters from keel up to prow tip.
	bandW := math.Max(0.014, prof.halfBeam*0.032)
	bandH := math.Max(0.010, prof.shellThick*0.65)
	const stemSteps = 14
	for _, dir := range []float64{-1.0, 1.0} {
		path := make([]mcncrVec3, stemSteps+1)
		for i := 0; i <= stemSteps; i++ {
			f := float64(i) / float64(stemSteps)
			// Follow keel curve from u=0.80 out to stem tip u=1.0, then up the cutwater to sheer.
			if f < 0.45 {
				t := f / 0.45
				u := (0.78 + 0.22*t) * dir
				pt := prof.outerPoint(u, 0.0)
				pt.y -= bandH * 0.45
				path[i] = pt
			} else {
				t := (f - 0.45) / 0.55
				u := 0.995 * dir
				pKeel := prof.outerPoint(u, 0.0)
				pSheer := prof.outerPoint(u, 1.0)
				path[i] = mcncrVec3{
					x: 0,
					y: pKeel.y + (pSheer.y-pKeel.y)*t,
					z: pKeel.z + dir*bandH*0.55,
				}
			}
		}
		mcncrAddSweptRect(mats.hardware, path, bandW, bandH)
	}
}

// Aluminum: external keel fin, riveted seam ribs with dome rivets, and sealed flotation end bulkheads.
func mcncrBuildAluminumDetails(prof mcncrHullProfile, mats mcncrMaterials) {
	// 1. Full-length external extruded aluminum keel fin along bottom centerline (v = 0).
	const keelSegs = 36
	keelW := math.Max(0.022, prof.halfBeam*0.052)
	keelH := math.Max(0.028, prof.midHeight*0.085)
	keelPath := make([]mcncrVec3, keelSegs+1)
	for i := 0; i <= keelSegs; i++ {
		t := float64(i) / float64(keelSegs)
		u := -0.96 + 1.92*t
		pt := prof.outerPoint(u, 0.0)
		pt.y -= keelH * 0.48
		keelPath[i] = pt
	}
	mcncrAddSweptRect(mats.gunwale, keelPath, keelW, keelH)

	// 2. Riveted longitudinal side spray-rails / seam ribs + dome rivets.
	const seamSegs = 34
	ribW := math.Max(0.012, prof.shellThick*0.85)
	ribH := math.Max(0.016, prof.midHeight*0.044)
	rivetR := math.Max(0.0055, ribH*0.34)
	for _, side := range []float64{-1.0, 1.0} {
		path := make([]mcncrVec3, seamSegs+1)
		for i := 0; i <= seamSegs; i++ {
			t := float64(i) / float64(seamSegs)
			u := -0.93 + 1.86*t
			pt := prof.outerPoint(u, side*0.72)
			pt.x += side * (ribW * 0.35)
			path[i] = pt
		}
		mcncrAddSweptRect(mats.hullAccent, path, ribW, ribH)

		// Evenly spaced rivet studs along the side seam rib.
		for i := 1; i < seamSegs; i += 2 {
			pt := path[i]
			mcncrAddCylinderSegment(mats.hardware,
				mcncrVec3{pt.x, pt.y, pt.z},
				mcncrVec3{pt.x + side*rivetR*1.1, pt.y, pt.z},
				rivetR, rivetR*0.65, 6, true,
			)
		}
	}

	// 3. Sealed aluminum flotation end bulkheads at bow & stern (u = ±0.77).
	for _, dir := range []float64{-1.0, 1.0} {
		u := 0.77 * dir
		const bhSteps = 10
		topY := prof.innerPoint(u, -1.0).y - prof.midHeight*0.04
		// Vertical bulkhead plate closing off the flotation chamber.
		for i := 0; i < bhSteps; i++ {
			v0 := -0.98 + 1.96*float64(i)/float64(bhSteps)
			v1 := -0.98 + 1.96*float64(i+1)/float64(bhSteps)
			p0 := prof.innerPoint(u, v0)
			p1 := prof.innerPoint(u, v1)
			t0 := mcncrVec3{p0.x, topY, p0.z}
			t1 := mcncrVec3{p1.x, topY, p1.z}
			if dir > 0 {
				mcncrAddQuad(mats.hullInner, p1, p0, t0, t1)
			} else {
				mcncrAddQuad(mats.hullInner, p0, p1, t1, t0)
			}
		}
		// Inspection plug cap on the bulkhead face.
		keelPt := prof.innerPoint(u, 0.0)
		plugY := keelPt.y + (topY-keelPt.y)*0.55
		plugR := math.Max(0.024, prof.halfBeam*0.065)
		mcncrAddCylinderSegment(mats.hardware,
			mcncrVec3{0, plugY, keelPt.z},
			mcncrVec3{0, plugY, keelPt.z - dir*0.014},
			plugR, plugR*0.92, 12, true,
		)
	}
}

// ---------------------------------------------------------------------------
// 8. Carved T-Grip Wooden Paddles Resting Inside Hull
// ---------------------------------------------------------------------------

func mcncrBuildPaddles(prof mcncrHullProfile, rng *mcncrRNG, mats mcncrMaterials) {
	paddleLen := math.Min(prof.halfLen*0.92, math.Max(1.20, prof.halfLen*0.64))
	restY := prof.midHeight*0.78 + 0.022

	// Place two paddles resting lengthwise across the thwarts with slight deterministic variation.
	for idx, side := range []float64{-1.0, 1.0} {
		yawJitter := (rng.Float64() - 0.5) * 0.08
		zJitter := (rng.Float64() - 0.5) * 0.12 * prof.halfLen
		baseX := side * prof.halfBeam * 0.36
		dirZ := 1.0
		if idx == 1 {
			dirZ = -1.0 // Opposite orientation for natural stowed look.
		}

		// Start (T-grip) and end (blade tip) along local paddle axis.
		angle := side*0.07 + yawJitter
		axis := mcncrNormalizeVec(mcncrVec3{
			x: math.Sin(angle),
			y: 0.02 * dirZ,
			z: math.Cos(angle) * dirZ,
		})
		center := mcncrVec3{x: baseX, y: restY, z: zJitter}
		gripEnd := mcncrAdd(center, mcncrScale(axis, -paddleLen*0.5))
		bladeTip := mcncrAdd(center, mcncrScale(axis, paddleLen*0.5))

		mcncrAddOnePaddle(mats, gripEnd, bladeTip, paddleLen)
	}
}

func mcncrAddOnePaddle(mats mcncrMaterials, gripEnd, bladeTip mcncrVec3, length float64) {
	axis := mcncrNormalizeVec(mcncrSub(bladeTip, gripEnd))
	up := mcncrVec3{0, 1, 0}
	right := mcncrNormalizeVec(mcncrCross(up, axis))
	if mcncrLen(right) < 1e-6 {
		right = mcncrVec3{1, 0, 0}
	}
	localUp := mcncrNormalizeVec(mcncrCross(axis, right))

	shaftR := math.Max(0.013, length*0.0115)
	gripW := math.Max(0.10, length*0.082)
	gripR := shaftR * 1.18

	// 1. Carved T-grip cross-bar at gripEnd.
	gL := mcncrAdd(gripEnd, mcncrScale(right, -gripW*0.5))
	gR := mcncrAdd(gripEnd, mcncrScale(right, gripW*0.5))
	mcncrAddCylinderSegment(mats.paddleAccent, gL, gR, gripR, gripR, 10, true)

	// Neck collar joining T-grip to shaft.
	neckEnd := mcncrAdd(gripEnd, mcncrScale(axis, length*0.045))
	mcncrAddCylinderSegment(mats.paddleAccent, gripEnd, neckEnd, gripR*1.05, shaftR*1.02, 10, true)

	// 2. Tapered wooden shaft from neck to blade throat.
	throat := mcncrAdd(gripEnd, mcncrScale(axis, length*0.60))
	mcncrAddCylinderSegment(mats.paddleWood, neckEnd, throat, shaftR, shaftR*0.92, 12, true)

	// Decorative grip wrap band partway down the shaft.
	wrapA := mcncrAdd(gripEnd, mcncrScale(axis, length*0.44))
	wrapB := mcncrAdd(gripEnd, mcncrScale(axis, length*0.49))
	mcncrAddCylinderSegment(mats.paddleAccent, wrapA, wrapB, shaftR*1.08, shaftR*1.08, 12, true)

	// 3. Sculpted teardrop/beavertail paddle blade with central spine ridge.
	bladeLen := length * 0.40
	maxBladeHalfW := math.Max(0.072, length*0.056)
	const bladeSegs = 10

	type mcncrBladeStation struct {
		left, right, topSpine, botSpine mcncrVec3
	}
	stations := make([]mcncrBladeStation, bladeSegs+1)
	for i := 0; i <= bladeSegs; i++ {
		f := float64(i) / float64(bladeSegs)
		pos := mcncrAdd(throat, mcncrScale(axis, bladeLen*f))
		// Teardrop width envelope: narrow throat -> wide belly around f=0.68 -> rounded tip.
		wEnv := math.Sin(math.Pow(f, 0.72) * math.Pi)
		halfW := shaftR*0.95 + (maxBladeHalfW-shaftR*0.95)*math.Max(0.0, wEnv)
		// Thickness tapers from shaft radius down to thin blade edge.
		halfT := shaftR*0.85*(1.0-f*0.72) + 0.003
		stations[i] = mcncrBladeStation{
			left:     mcncrAdd(pos, mcncrScale(right, -halfW)),
			right:    mcncrAdd(pos, mcncrScale(right, halfW)),
			topSpine: mcncrAdd(pos, mcncrScale(localUp, halfT)),
			botSpine: mcncrAdd(pos, mcncrScale(localUp, -halfT)),
		}
	}

	for i := 0; i < bladeSegs; i++ {
		a := stations[i]
		b := stations[i+1]
		sm := mats.paddleWood
		if i == bladeSegs-1 {
			// Contrasting hardwood tip guard on blade end.
			sm = mats.paddleAccent
		}
		// Top-left facet
		mcncrAddQuad(sm, a.left, b.left, b.topSpine, a.topSpine)
		// Top-right facet
		mcncrAddQuad(sm, a.topSpine, b.topSpine, b.right, a.right)
		// Bottom-left facet
		mcncrAddQuad(sm, a.botSpine, b.botSpine, b.left, a.left)
		// Bottom-right facet
		mcncrAddQuad(sm, a.right, b.right, b.botSpine, a.botSpine)
	}
	// Close blade tip cap.
	last := stations[bladeSegs]
	mcncrAddQuad(mats.paddleAccent, last.left, last.botSpine, last.right, last.topSpine)
}

// ---------------------------------------------------------------------------
// Primitive Geometry Builders
// ---------------------------------------------------------------------------

// mcncrAddSweptRect sweeps a rectangular cross-section (width along side/horizontal, height along up) along path.
func mcncrAddSweptRect(sm *mcncrSubmesh, path []mcncrVec3, width, height float64) {
	n := len(path)
	if n < 2 {
		return
	}
	hw := width * 0.5
	hh := height * 0.5
	rings := make([][4]mcncrVec3, n)

	for i := 0; i < n; i++ {
		var tan mcncrVec3
		switch {
		case i == 0:
			tan = mcncrSub(path[1], path[0])
		case i == n-1:
			tan = mcncrSub(path[n-1], path[n-2])
		default:
			tan = mcncrSub(path[i+1], path[i-1])
		}
		tan = mcncrNormalizeVec(tan)
		refUp := mcncrVec3{0, 1, 0}
		if math.Abs(tan.y) > 0.92 {
			refUp = mcncrVec3{0, 0, 1}
		}
		right := mcncrNormalizeVec(mcncrCross(refUp, tan))
		up := mcncrNormalizeVec(mcncrCross(tan, right))

		p := path[i]
		rings[i][0] = mcncrAdd(p, mcncrAdd(mcncrScale(right, -hw), mcncrScale(up, -hh)))
		rings[i][1] = mcncrAdd(p, mcncrAdd(mcncrScale(right, hw), mcncrScale(up, -hh)))
		rings[i][2] = mcncrAdd(p, mcncrAdd(mcncrScale(right, hw), mcncrScale(up, hh)))
		rings[i][3] = mcncrAdd(p, mcncrAdd(mcncrScale(right, -hw), mcncrScale(up, hh)))
	}

	for i := 0; i < n-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		// Bottom, right, top, left quads with outward normals.
		mcncrAddQuad(sm, r0[1], r0[0], r1[0], r1[1])
		mcncrAddQuad(sm, r0[2], r0[1], r1[1], r1[2])
		mcncrAddQuad(sm, r0[3], r0[2], r1[2], r1[3])
		mcncrAddQuad(sm, r0[0], r0[3], r1[3], r1[0])
	}
	// End caps.
	mcncrAddQuad(sm, rings[0][0], rings[0][1], rings[0][2], rings[0][3])
	mcncrAddQuad(sm, rings[n-1][3], rings[n-1][2], rings[n-1][1], rings[n-1][0])
}

func mcncrAddBox(sm *mcncrSubmesh, center mcncrVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz

	p000 := mcncrVec3{x0, y0, z0}
	p100 := mcncrVec3{x1, y0, z0}
	p110 := mcncrVec3{x1, y1, z0}
	p010 := mcncrVec3{x0, y1, z0}
	p001 := mcncrVec3{x0, y0, z1}
	p101 := mcncrVec3{x1, y0, z1}
	p111 := mcncrVec3{x1, y1, z1}
	p011 := mcncrVec3{x0, y1, z1}

	mcncrAddQuad(sm, p001, p101, p111, p011) // +Z
	mcncrAddQuad(sm, p100, p000, p010, p110) // -Z
	mcncrAddQuad(sm, p101, p100, p110, p111) // +X
	mcncrAddQuad(sm, p000, p001, p011, p010) // -X
	mcncrAddQuad(sm, p011, p111, p110, p010) // +Y
	mcncrAddQuad(sm, p000, p100, p101, p001) // -Y
}

func mcncrAddCylinderSegment(sm *mcncrSubmesh, a, b mcncrVec3, rA, rB float64, segs int, capped bool) {
	diff := mcncrSub(b, a)
	length := mcncrLen(diff)
	if length < 1e-7 || segs < 3 {
		return
	}
	axis := mcncrScale(diff, 1.0/length)
	ref := mcncrVec3{0, 1, 0}
	if math.Abs(axis.y) > 0.92 {
		ref = mcncrVec3{1, 0, 0}
	}
	u := mcncrNormalizeVec(mcncrCross(ref, axis))
	v := mcncrNormalizeVec(mcncrCross(axis, u))

	ringA := make([]mcncrVec3, segs)
	ringB := make([]mcncrVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mcncrAdd(mcncrScale(u, ca), mcncrScale(v, sa))
		ringA[i] = mcncrAdd(a, mcncrScale(dir, rA))
		ringB[i] = mcncrAdd(b, mcncrScale(dir, rB))
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		mcncrAddQuad(sm, ringA[i], ringA[next], ringB[next], ringB[i])
	}
	if capped {
		for i := 1; i < segs-1; i++ {
			mcncrAddTri(sm, ringA[0], ringA[i+1], ringA[i])
			mcncrAddTri(sm, ringB[0], ringB[i], ringB[i+1])
		}
	}
}

func mcncrAddQuad(sm *mcncrSubmesh, a, b, c, d mcncrVec3) {
	nx, ny, nz := mcncrTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	uLen := float32(mcncrLen(mcncrSub(b, a)))
	vLen := float32(mcncrLen(mcncrSub(d, a)))
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uLen, Y: 0},
		math3d.Vec2{X: uLen, Y: vLen},
		math3d.Vec2{X: 0, Y: vLen},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mcncrAddTri(sm *mcncrSubmesh, a, b, c mcncrVec3) {
	nx, ny, nz := mcncrTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, Color, PRNG, and IO Helpers
// ---------------------------------------------------------------------------

func mcncrAdd(a, b mcncrVec3) mcncrVec3           { return mcncrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcncrSub(a, b mcncrVec3) mcncrVec3           { return mcncrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcncrScale(a mcncrVec3, s float64) mcncrVec3 { return mcncrVec3{a.x * s, a.y * s, a.z * s} }
func mcncrLen(a mcncrVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mcncrCross(a, b mcncrVec3) mcncrVec3 {
	return mcncrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcncrNormalizeVec(v mcncrVec3) mcncrVec3 {
	nx, ny, nz := mcncrNormalize3(v.x, v.y, v.z)
	return mcncrVec3{nx, ny, nz}
}

func mcncrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcncrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcncrNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mcncrHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mcncrSRGBToLinear(float64(r) / 255.0),
		mcncrSRGBToLinear(float64(g) / 255.0),
		mcncrSRGBToLinear(float64(b) / 255.0),
	}
}

func mcncrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcncrVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mcncrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcncrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mcncrRNG is a deterministic xorshift64* PRNG.
type mcncrRNG struct {
	state uint64
}

func mcncrNewRNG(seed int64) *mcncrRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mcncrRNG{state: s}
}

func (r *mcncrRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mcncrRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mcncrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcanoecraft-*.tmp")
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
