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
	mcrcDefaultPreset     = "bigtop"
	mcrcDefaultRadius     = 6.0
	mcrcDefaultWallHeight = 3.2
	mcrcDefaultPeakHeight = 8.5
	mcrcDefaultStripes    = 16
	mcrcDefaultPoles      = 12
	mcrcDefaultGuyRopes   = true
	mcrcDefaultSegments   = 32
	mcrcDefaultSeed       = int64(1)

	mcrcMinStripes  = 4
	mcrcMaxStripes  = 64
	mcrcMinPoles    = 4
	mcrcMaxPoles    = 32
	mcrcMinSegments = 8
	mcrcMaxSegments = 64
)

// MeshCircusOptions configures BuildMeshCircus and WriteMeshCircusGLB.
type MeshCircusOptions struct {
	Preset       string
	Radius       float64
	WallHeight   float64
	PeakHeight   float64
	Stripes      int
	Poles        int
	GuyRopes     bool
	Segments     int
	Seed         int64
	StripeAColor string
	StripeBColor string
	PoleColor    string
	RopeColor    string
	LightColor   string
}

// DefaultMeshCircusOptions returns the default procedural circus tent and pavilion options.
func DefaultMeshCircusOptions() MeshCircusOptions {
	return MeshCircusOptions{
		Preset:     mcrcDefaultPreset,
		Radius:     mcrcDefaultRadius,
		WallHeight: mcrcDefaultWallHeight,
		PeakHeight: mcrcDefaultPeakHeight,
		Stripes:    mcrcDefaultStripes,
		Poles:      mcrcDefaultPoles,
		GuyRopes:   mcrcDefaultGuyRopes,
		Segments:   mcrcDefaultSegments,
		Seed:       mcrcDefaultSeed,
	}
}

// MeshCircusReport summarizes a BuildMeshCircus or WriteMeshCircusGLB run.
type MeshCircusReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Radius     float64    `json:"radius"`
	WallHeight float64    `json:"wallHeight"`
	PeakHeight float64    `json:"peakHeight"`
	Stripes    int        `json:"stripes"`
	Poles      int        `json:"poles"`
	GuyRopes   bool       `json:"guyRopes"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mcrcPalette struct {
	stripeA    string
	stripeB    string
	pole       string
	rope       string
	light      string
	canvasARou float32
	canvasAMet float32
	canvasBRou float32
	canvasBMet float32
	poleRou    float32
	poleMet    float32
	ropeRou    float32
	ropeMet    float32
	lightEmis  float32
}

func mcrcPresetPalette(preset string) mcrcPalette {
	switch preset {
	case "twinpole":
		return mcrcPalette{
			stripeA: "#b81f2c", stripeB: "#f0e6d2",
			pole: "#5e3d24", rope: "#a88e64", light: "#ffd478",
			canvasARou: 0.86, canvasAMet: 0.0,
			canvasBRou: 0.86, canvasBMet: 0.0,
			poleRou: 0.68, poleMet: 0.06,
			ropeRou: 0.85, ropeMet: 0.04,
			lightEmis: 2.2,
		}
	case "royal":
		return mcrcPalette{
			stripeA: "#8f1822", stripeB: "#d4a838",
			pole: "#c9a24b", rope: "#6b1d24", light: "#ffe299",
			canvasARou: 0.78, canvasAMet: 0.04,
			canvasBRou: 0.56, canvasBMet: 0.24,
			poleRou: 0.34, poleMet: 0.66,
			ropeRou: 0.74, ropeMet: 0.14,
			lightEmis: 2.4,
		}
	case "haunted":
		return mcrcPalette{
			stripeA: "#4a2d54", stripeB: "#2b2a30",
			pole: "#3b302b", rope: "#595348", light: "#78e8a8",
			canvasARou: 0.92, canvasAMet: 0.0,
			canvasBRou: 0.94, canvasBMet: 0.0,
			poleRou: 0.82, poleMet: 0.04,
			ropeRou: 0.90, ropeMet: 0.02,
			lightEmis: 2.6,
		}
	case "bazaar":
		return mcrcPalette{
			stripeA: "#cc7a2b", stripeB: "#253c6e",
			pole: "#7c4f2b", rope: "#c49a45", light: "#ffaa44",
			canvasARou: 0.68, canvasAMet: 0.04,
			canvasBRou: 0.68, canvasBMet: 0.04,
			poleRou: 0.58, poleMet: 0.12,
			ropeRou: 0.42, ropeMet: 0.52,
			lightEmis: 2.4,
		}
	default: // bigtop
		return mcrcPalette{
			stripeA: "#c82222", stripeB: "#f2ede4",
			pole: "#6e472b", rope: "#b89c72", light: "#ffcf68",
			canvasARou: 0.84, canvasAMet: 0.0,
			canvasBRou: 0.84, canvasBMet: 0.0,
			poleRou: 0.66, poleMet: 0.08,
			ropeRou: 0.84, ropeMet: 0.04,
			lightEmis: 2.3,
		}
	}
}

type mcrcNormalizedOpts struct {
	preset     string
	radius     float64
	wallHeight float64
	peakHeight float64
	stripes    int
	poles      int
	guyRopes   bool
	segments   int
	seed       int64
	stripeA    [3]float64
	stripeB    [3]float64
	pole       [3]float64
	rope       [3]float64
	light      [3]float64
	palette    mcrcPalette
}

func mcrcNormalizeOptions(opts MeshCircusOptions) (mcrcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrcDefaultPreset
	}
	switch preset {
	case "bigtop", "twinpole", "royal", "haunted", "bazaar":
	default:
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: unsupported preset %q (want bigtop, twinpole, royal, haunted, or bazaar)", opts.Preset)
	}

	if !mcrcIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mcrcIsFinite(opts.WallHeight) || opts.WallHeight <= 0 {
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: wall-height must be finite and > 0, got %v", opts.WallHeight)
	}
	if !mcrcIsFinite(opts.PeakHeight) || opts.PeakHeight <= opts.WallHeight {
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: peak-height must be finite and > wall-height (%v), got %v", opts.WallHeight, opts.PeakHeight)
	}
	if opts.Stripes < mcrcMinStripes || opts.Stripes > mcrcMaxStripes {
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: stripes must be in [%d, %d], got %d", mcrcMinStripes, mcrcMaxStripes, opts.Stripes)
	}
	if opts.Poles < mcrcMinPoles || opts.Poles > mcrcMaxPoles {
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: poles must be in [%d, %d], got %d", mcrcMinPoles, mcrcMaxPoles, opts.Poles)
	}
	if opts.Segments < mcrcMinSegments || opts.Segments > mcrcMaxSegments {
		return mcrcNormalizedOpts{}, fmt.Errorf("gen mesh circus: segments must be in [%d, %d], got %d", mcrcMinSegments, mcrcMaxSegments, opts.Segments)
	}

	pal := mcrcPresetPalette(preset)

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcrcParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stripeA, err := parseColor(opts.StripeAColor, pal.stripeA, "stripe-a-color")
	if err != nil {
		return mcrcNormalizedOpts{}, err
	}
	stripeB, err := parseColor(opts.StripeBColor, pal.stripeB, "stripe-b-color")
	if err != nil {
		return mcrcNormalizedOpts{}, err
	}
	pole, err := parseColor(opts.PoleColor, pal.pole, "pole-color")
	if err != nil {
		return mcrcNormalizedOpts{}, err
	}
	rope, err := parseColor(opts.RopeColor, pal.rope, "rope-color")
	if err != nil {
		return mcrcNormalizedOpts{}, err
	}
	light, err := parseColor(opts.LightColor, pal.light, "light-color")
	if err != nil {
		return mcrcNormalizedOpts{}, err
	}

	return mcrcNormalizedOpts{
		preset:     preset,
		radius:     opts.Radius,
		wallHeight: opts.WallHeight,
		peakHeight: opts.PeakHeight,
		stripes:    opts.Stripes,
		poles:      opts.Poles,
		guyRopes:   opts.GuyRopes,
		segments:   opts.Segments,
		seed:       opts.Seed,
		stripeA:    stripeA,
		stripeB:    stripeB,
		pole:       pole,
		rope:       rope,
		light:      light,
		palette:    pal,
	}, nil
}

type mcrcMats struct {
	canvasA *mcrcSubmesh
	canvasB *mcrcSubmesh
	poles   *mcrcSubmesh
	ropes   *mcrcSubmesh
	lights  *mcrcSubmesh
}

func (m *mcrcMats) stripe(idx int) *mcrcSubmesh {
	if idx%2 == 0 {
		return m.canvasA
	}
	return m.canvasB
}

// BuildMeshCircus constructs a deterministic procedural circus tent or pavilion landmark model.
func BuildMeshCircus(opts MeshCircusOptions) (*scenemodel.Built, MeshCircusReport, error) {
	cfg, err := mcrcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCircusReport{}, err
	}

	mats := &mcrcMats{
		canvasA: &mcrcSubmesh{},
		canvasB: &mcrcSubmesh{},
		poles:   &mcrcSubmesh{},
		ropes:   &mcrcSubmesh{},
		lights:  &mcrcSubmesh{},
	}
	rng := mcrcNewRNG(cfg.seed)

	switch cfg.preset {
	case "bigtop":
		mcrcBuildBigTop(cfg, rng, mats)
	case "twinpole":
		mcrcBuildTwinPole(cfg, rng, mats)
	case "royal":
		mcrcBuildRoyal(cfg, rng, mats)
	case "haunted":
		mcrcBuildHaunted(cfg, rng, mats)
	case "bazaar":
		mcrcBuildBazaar(cfg, rng, mats)
	}

	pal := cfg.palette
	matDefs := []struct {
		sub *mcrcSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.canvasA,
			mat: scenemodel.Material{
				Name:        "circus_canvas_a",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.stripeA[0]), Y: float32(cfg.stripeA[1]), Z: float32(cfg.stripeA[2]), W: 1.0},
				Roughness:   pal.canvasARou,
				Metallic:    pal.canvasAMet,
			},
		},
		{
			sub: mats.canvasB,
			mat: scenemodel.Material{
				Name:        "circus_canvas_b",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.stripeB[0]), Y: float32(cfg.stripeB[1]), Z: float32(cfg.stripeB[2]), W: 1.0},
				Roughness:   pal.canvasBRou,
				Metallic:    pal.canvasBMet,
			},
		},
		{
			sub: mats.poles,
			mat: scenemodel.Material{
				Name:      "circus_poles",
				BaseColor: math3d.Vec4{X: float32(cfg.pole[0]), Y: float32(cfg.pole[1]), Z: float32(cfg.pole[2]), W: 1.0},
				Roughness: pal.poleRou,
				Metallic:  pal.poleMet,
			},
		},
		{
			sub: mats.ropes,
			mat: scenemodel.Material{
				Name:      "circus_ropes",
				BaseColor: math3d.Vec4{X: float32(cfg.rope[0]), Y: float32(cfg.rope[1]), Z: float32(cfg.rope[2]), W: 1.0},
				Roughness: pal.ropeRou,
				Metallic:  pal.ropeMet,
			},
		},
		{
			sub: mats.lights,
			mat: scenemodel.Material{
				Name:      "circus_lights",
				BaseColor: math3d.Vec4{X: float32(cfg.light[0]), Y: float32(cfg.light[1]), Z: float32(cfg.light[2]), W: 1.0},
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.light[0]) * pal.lightEmis,
					Y: float32(cfg.light[1]) * pal.lightEmis,
					Z: float32(cfg.light[2]) * pal.lightEmis,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   authorwinding.FaceOutward(md.sub.positions, md.sub.normals, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("circus_tent")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCircusReport{}, fmt.Errorf("gen mesh circus: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"circus_tent": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "circus_tent",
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

	rep := MeshCircusReport{
		Preset:     cfg.preset,
		Radius:     cfg.radius,
		WallHeight: cfg.wallHeight,
		PeakHeight: cfg.peakHeight,
		Stripes:    cfg.stripes,
		Poles:      cfg.poles,
		GuyRopes:   cfg.guyRopes,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mcrcCleanVec3(bMin),
		BoundsMax:  mcrcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCircusGLB generates a procedural circus tent or pavilion and writes it atomically to outPath.
func WriteMeshCircusGLB(outPath string, opts MeshCircusOptions) (MeshCircusReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCircusReport{}, errors.New("gen mesh circus: output path is required")
	}

	built, rep, err := BuildMeshCircus(opts)
	if err != nil {
		return MeshCircusReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCircusReport{}, fmt.Errorf("gen mesh circus: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCircusReport{}, fmt.Errorf("gen mesh circus: mkdir: %w", err)
	}
	if err := mcrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCircusReport{}, fmt.Errorf("gen mesh circus: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: bigtop — Classic Circular Big-Top Circus Tent
// ---------------------------------------------------------------------------

func mcrcBuildBigTop(cfg mcrcNormalizedOpts, rng *mcrcRNG, m *mcrcMats) {
	R := cfg.radius
	wh := cfg.wallHeight
	ph := cfg.peakHeight
	rise := ph - wh
	stripes := cfg.stripes
	poleSegs := mcrcClampInt(cfg.segments/3, 6, 16)
	subAng := mcrcMaxInt(2, (cfg.segments+stripes-1)/stripes)
	radialRings := mcrcClampInt(cfg.segments/3, 6, 16)

	// Central protruding king-pole, crown collar, finial orb, and waving pennant flag.
	poleTopY := ph + rise*0.24
	kingR := math.Max(0.08, R*0.024)
	m.poles.AddCylinder(mcrcVec3{0, 0, 0}, mcrcVec3{0, poleTopY, 0}, kingR*1.15, kingR*0.72, poleSegs, true, true)
	m.ropes.AddTorusRing(mcrcVec3{0, ph, 0}, kingR*2.2, kingR*0.48, poleSegs, 6)
	m.poles.AddSphere(mcrcVec3{0, poleTopY + kingR*0.85, 0}, kingR*1.15, 6, poleSegs)
	flagYaw := rng.RangeF(-0.35, 0.35)
	m.canvasA.addFlag(mcrcVec3{0, poleTopY - kingR*0.6, 0}, R*0.28, rise*0.14, R*0.025, rng.RangeF(0, 2*math.Pi), flagYaw, 8)
	m.ropes.AddCylinder(mcrcVec3{0, ph, 0}, mcrcVec3{0, poleTopY - kingR*0.6, 0}, kingR*0.18, kingR*0.16, 6, false, false)

	// Entrance opening centered at angle +pi/2 (+Z axis).
	entCenter := math.Pi * 0.5
	entHalf := 0.34 // ~19.5 degrees each side

	// Catenary sagging striped canvas roof.
	collarR := kingR * 2.1
	for s := 0; s < stripes; s++ {
		sub := m.stripe(s)
		a0 := float64(s) * 2 * math.Pi / float64(stripes)
		a1 := float64(s+1) * 2 * math.Pi / float64(stripes)
		for ia := 0; ia < subAng; ia++ {
			f0 := float64(ia) / float64(subAng)
			f1 := float64(ia+1) / float64(subAng)
			ang0 := a0 + (a1-a0)*f0
			ang1 := a0 + (a1-a0)*f1
			for ir := 0; ir < radialRings; ir++ {
				t0 := float64(ir) / float64(radialRings)
				t1 := float64(ir+1) / float64(radialRings)
				p00 := mcrcBigTopRoofPt(R, collarR, wh, ph, cfg.poles, t0, ang0)
				p10 := mcrcBigTopRoofPt(R, collarR, wh, ph, cfg.poles, t0, ang1)
				p11 := mcrcBigTopRoofPt(R, collarR, wh, ph, cfg.poles, t1, ang1)
				p01 := mcrcBigTopRoofPt(R, collarR, wh, ph, cfg.poles, t1, ang0)
				sub.addDoubleSidedQuad(p00, p01, p11, p10, f0, t0, f1, t1)
			}
		}

		// Scalloped valance hanging from the eave.
		valSub := mcrcMaxInt(4, subAng*2)
		valDropBase := wh * 0.14
		valScallop := wh * 0.06
		for iv := 0; iv < valSub; iv++ {
			f0 := float64(iv) / float64(valSub)
			f1 := float64(iv+1) / float64(valSub)
			ang0 := a0 + (a1-a0)*f0
			ang1 := a0 + (a1-a0)*f1
			rEave := R * 1.008
			d0 := valDropBase + valScallop*math.Sin(math.Pi*f0)
			d1 := valDropBase + valScallop*math.Sin(math.Pi*f1)
			top0 := mcrcVec3{rEave * math.Cos(ang0), wh, rEave * math.Sin(ang0)}
			top1 := mcrcVec3{rEave * math.Cos(ang1), wh, rEave * math.Sin(ang1)}
			bot1 := mcrcVec3{rEave * math.Cos(ang1), wh - d1, rEave * math.Sin(ang1)}
			bot0 := mcrcVec3{rEave * math.Cos(ang0), wh - d0, rEave * math.Sin(ang0)}
			sub.addDoubleSidedQuad(top0, bot0, bot1, top1, f0, 0, f1, 1)
		}

		// Side walls (skipping entrance opening).
		wallSub := subAng
		for iw := 0; iw < wallSub; iw++ {
			f0 := float64(iw) / float64(wallSub)
			f1 := float64(iw+1) / float64(wallSub)
			ang0 := a0 + (a1-a0)*f0
			ang1 := a0 + (a1-a0)*f1
			mid := 0.5 * (ang0 + ang1)
			if mcrcAngDist(mid, entCenter) < entHalf {
				continue
			}
			// Slight inward gather near ground for authentic fabric hang.
			rTop := R * 0.992
			rBot := R * 0.985
			top0 := mcrcVec3{rTop * math.Cos(ang0), wh, rTop * math.Sin(ang0)}
			top1 := mcrcVec3{rTop * math.Cos(ang1), wh, rTop * math.Sin(ang1)}
			bot1 := mcrcVec3{rBot * math.Cos(ang1), 0, rBot * math.Sin(ang1)}
			bot0 := mcrcVec3{rBot * math.Cos(ang0), 0, rBot * math.Sin(ang0)}
			sub.addDoubleSidedQuad(top0, bot0, bot1, top1, f0, 0, f1, 1)
		}
	}

	// Eave rope trim ring.
	mcrcAddPolyRopeLoop(m.ropes, R*1.01, wh, mcrcMaxInt(24, cfg.segments), math.Max(0.02, R*0.006))

	// Perimeter poles, guy-ropes, and wooden stakes.
	poleR := math.Max(0.045, R*0.013)
	for i := 0; i < cfg.poles; i++ {
		ang := float64(i) * 2 * math.Pi / float64(cfg.poles)
		if mcrcAngDist(ang, entCenter) < entHalf*0.92 {
			continue
		}
		px := R * 0.98 * math.Cos(ang)
		pz := R * 0.98 * math.Sin(ang)
		m.poles.AddCylinder(mcrcVec3{px, 0, pz}, mcrcVec3{px, wh + poleR*2.2, pz}, poleR, poleR*0.88, 8, true, true)
		if cfg.guyRopes {
			stakeR := R * 1.24
			sx := stakeR * math.Cos(ang)
			sz := stakeR * math.Sin(ang)
			mcrcAddGuyRopeAndStake(m.ropes, m.poles, mcrcVec3{px, wh * 0.96, pz}, mcrcVec3{sx, 0, sz}, R)
		}
	}

	// Draped entrance curtains pulled to the sides of the opening.
	for _, side := range []float64{-1, 1} {
		edgeAng := entCenter + side*entHalf
		innerAng := entCenter + side*(entHalf*0.58)
		pTopOut := mcrcVec3{R * 0.99 * math.Cos(edgeAng), wh, R * 0.99 * math.Sin(edgeAng)}
		pTopIn := mcrcVec3{R * 0.99 * math.Cos(innerAng), wh, R * 0.99 * math.Sin(innerAng)}
		pTieOut := mcrcVec3{R * 1.02 * math.Cos(edgeAng), wh * 0.42, R * 1.02 * math.Sin(edgeAng)}
		pTieIn := mcrcVec3{R * 1.01 * math.Cos(edgeAng-side*0.05), wh * 0.42, R * 1.01 * math.Sin(edgeAng-side*0.05)}
		pBotOut := mcrcVec3{R * 1.00 * math.Cos(edgeAng), 0, R * 1.00 * math.Sin(edgeAng)}
		pBotIn := mcrcVec3{R * 0.98 * math.Cos(edgeAng-side*0.10), 0, R * 0.98 * math.Sin(edgeAng-side*0.10)}
		sub := m.canvasA
		if side > 0 {
			sub = m.canvasB
		}
		sub.addDoubleSidedQuad(pTopOut, pTieOut, pTieIn, pTopIn, 0, 0, 1, 0.5)
		sub.addDoubleSidedQuad(pTieOut, pBotOut, pBotIn, pTieIn, 0, 0.5, 1, 1)
		m.ropes.AddTorusRing(pTieOut, poleR*1.8, poleR*0.35, 10, 6)
	}

	// Open draped entrance marquee projecting along +Z.
	marqW := R * math.Sin(entHalf) * 1.04
	marqZ0 := R * math.Cos(entHalf) * 0.98
	marqZ1 := R + R*0.34
	marqEaveY := wh * 0.88
	marqPeakY := wh * 1.16

	// Marquee front posts.
	for _, sx := range []float64{-marqW, marqW} {
		m.poles.AddCylinder(mcrcVec3{sx, 0, marqZ1}, mcrcVec3{sx, marqEaveY + poleR*2.0, marqZ1}, poleR*1.1, poleR*0.95, 8, true, true)
		m.poles.AddSphere(mcrcVec3{sx, marqEaveY + poleR*2.5, marqZ1}, poleR*1.3, 6, 8)
		if cfg.guyRopes {
			outX := sx * 1.24
			outZ := marqZ1 + R*0.18
			mcrcAddGuyRopeAndStake(m.ropes, m.poles, mcrcVec3{sx, marqEaveY, marqZ1}, mcrcVec3{outX, 0, outZ}, R)
		}
	}

	// Pitched striped marquee roof.
	marqStripes := 6
	for i := 0; i < marqStripes; i++ {
		f0 := float64(i) / float64(marqStripes)
		f1 := float64(i+1) / float64(marqStripes)
		x0 := -marqW + 2*marqW*f0
		x1 := -marqW + 2*marqW*f1
		y0 := marqEaveY + (marqPeakY-marqEaveY)*(1.0-math.Abs(2*f0-1))
		y1 := marqEaveY + (marqPeakY-marqEaveY)*(1.0-math.Abs(2*f1-1))
		sub := m.stripe(i)
		pBack0 := mcrcVec3{x0, y0 + wh*0.04, marqZ0}
		pBack1 := mcrcVec3{x1, y1 + wh*0.04, marqZ0}
		pFront1 := mcrcVec3{x1, y1, marqZ1}
		pFront0 := mcrcVec3{x0, y0, marqZ1}
		sub.addDoubleSidedQuad(pBack0, pFront0, pFront1, pBack1, f0, 0, f1, 1)
		// Front marquee valance fascia.
		valH := wh * 0.14
		sub.addDoubleSidedQuad(pFront0, mcrcVec3{x0, y0 - valH, marqZ1}, mcrcVec3{x1, y1 - valH, marqZ1}, pFront1, f0, 0, f1, 1)
	}

	// Glowing warm carnival string bulbs along marquee gable and flanking eaves.
	bulbR := math.Max(0.045, R*0.014)
	mcrcAddStringLights(mcrcVec3{-marqW, marqEaveY - wh*0.14, marqZ1 + 0.04}, mcrcVec3{0, marqPeakY - wh*0.14, marqZ1 + 0.04}, 0.02, 5, bulbR, m.ropes, m.lights)
	mcrcAddStringLights(mcrcVec3{0, marqPeakY - wh*0.14, marqZ1 + 0.04}, mcrcVec3{marqW, marqEaveY - wh*0.14, marqZ1 + 0.04}, 0.02, 5, bulbR, m.ropes, m.lights)
	// Festoon string lights from marquee corners back to the tent eaves.
	for _, side := range []float64{-1, 1} {
		ang := entCenter + side*(entHalf+0.36)
		eavePt := mcrcVec3{R * 1.01 * math.Cos(ang), wh * 0.94, R * 1.01 * math.Sin(ang)}
		marqPt := mcrcVec3{side * marqW, marqEaveY, marqZ1}
		mcrcAddStringLights(marqPt, eavePt, wh*0.12, 6, bulbR*0.9, m.ropes, m.lights)
	}

	// Ticket booth beside the marquee entrance.
	boothW := math.Max(1.0, R*0.24)
	boothD := math.Max(0.9, R*0.20)
	boothH := math.Max(1.9, wh*0.72)
	boothX := marqW + boothW*0.78
	boothZ := marqZ1 - boothD*0.15
	mcrcAddTicketBooth(mcrcVec3{boothX, 0, boothZ}, boothW, boothD, boothH, bulbR, m)
}

func mcrcBigTopRoofPt(R, collarR, wh, ph float64, poles int, t, ang float64) mcrcVec3 {
	r := collarR + (R-collarR)*t
	sag := math.Pow(1.0-t, 1.55)
	// Subtle radial tension ridges aligned with perimeter poles.
	ridge := 0.022 * (ph - wh) * math.Sin(math.Pi*t) * math.Abs(math.Cos(0.5*float64(poles)*ang))
	y := wh + (ph-wh)*sag + ridge
	return mcrcVec3{r * math.Cos(ang), y, r * math.Sin(ang)}
}

func mcrcAddTicketBooth(base mcrcVec3, w, d, h, bulbR float64, m *mcrcMats) {
	counterH := h * 0.44
	eaveH := h * 0.86
	peakH := h * 1.08

	// Striped lower kiosk panels (4 sides).
	panels := 4
	for i := 0; i < panels; i++ {
		f0 := float64(i) / float64(panels)
		f1 := float64(i+1) / float64(panels)
		sub := m.stripe(i)
		// Front (+Z) & Back (-Z)
		x0 := base.x - w*0.5 + w*f0
		x1 := base.x - w*0.5 + w*f1
		sub.AddFlatQuad(mcrcVec3{x0, 0, base.z + d*0.5}, mcrcVec3{x1, 0, base.z + d*0.5}, mcrcVec3{x1, counterH, base.z + d*0.5}, mcrcVec3{x0, counterH, base.z + d*0.5}, f0, 0, f1, 1)
		sub.AddFlatQuad(mcrcVec3{x1, 0, base.z - d*0.5}, mcrcVec3{x0, 0, base.z - d*0.5}, mcrcVec3{x0, eaveH, base.z - d*0.5}, mcrcVec3{x1, eaveH, base.z - d*0.5}, f0, 0, f1, 1)
		// Left (-X) & Right (+X)
		z0 := base.z - d*0.5 + d*f0
		z1 := base.z - d*0.5 + d*f1
		sub.AddFlatQuad(mcrcVec3{base.x - w*0.5, 0, z0}, mcrcVec3{base.x - w*0.5, 0, z1}, mcrcVec3{base.x - w*0.5, counterH, z1}, mcrcVec3{base.x - w*0.5, counterH, z0}, f0, 0, f1, 1)
		sub.AddFlatQuad(mcrcVec3{base.x + w*0.5, 0, z1}, mcrcVec3{base.x + w*0.5, 0, z0}, mcrcVec3{base.x + w*0.5, counterH, z0}, mcrcVec3{base.x + w*0.5, counterH, z1}, f0, 0, f1, 1)
	}

	// Timber counter ledge and 4 corner posts.
	m.poles.AddBox(base.x, counterH+0.03, base.z+d*0.08, w*1.08, 0.06, d*1.16)
	postT := math.Max(0.05, w*0.055)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.poles.AddBox(base.x+sx*(w*0.5-postT*0.5), eaveH*0.5, base.z+sz*(d*0.5-postT*0.5), postT, eaveH, postT)
		}
	}
	// Header beam above ticket window.
	m.poles.AddBox(base.x, eaveH-postT*0.5, base.z+d*0.5-postT*0.5, w, postT, postT)

	// Pyramid striped roof on ticket booth.
	apex := mcrcVec3{base.x, peakH, base.z}
	rw := w * 0.62
	rd := d * 0.62
	corners := [4]mcrcVec3{
		{base.x - rw, eaveH, base.z + rd},
		{base.x + rw, eaveH, base.z + rd},
		{base.x + rw, eaveH, base.z - rd},
		{base.x - rw, eaveH, base.z - rd},
	}
	for side := 0; side < 4; side++ {
		c0 := corners[side]
		c1 := corners[(side+1)%4]
		mid := mcrcLerp3(c0, c1, 0.5)
		m.canvasA.addDoubleSidedTri(c0, mid, apex)
		m.canvasB.addDoubleSidedTri(mid, c1, apex)
	}
	// Warm glowing bulb above the ticket window.
	m.lights.AddSphere(mcrcVec3{base.x, eaveH - bulbR*1.8, base.z + d*0.5 + bulbR*0.6}, bulbR*1.1, 6, 8)
}

// ---------------------------------------------------------------------------
// Preset 2: twinpole — Elongated Oval 2-Ring Travelling Circus Tent
// ---------------------------------------------------------------------------

func mcrcBuildTwinPole(cfg mcrcNormalizedOpts, rng *mcrcRNG, m *mcrcMats) {
	R := cfg.radius
	L := R * 0.65 // half-distance between the twin king-poles along X
	wh := cfg.wallHeight
	ph := cfg.peakHeight
	rise := ph - wh
	stripes := cfg.stripes
	poleSegs := mcrcClampInt(cfg.segments/3, 6, 16)
	subAng := mcrcMaxInt(2, (cfg.segments+stripes-1)/stripes)
	radialRings := mcrcClampInt(cfg.segments/3, 6, 16)

	// Twin king-poles with collars, finials, and twin waving banner flags.
	kingR := math.Max(0.08, R*0.023)
	poleTopY := ph + rise*0.24
	for idx, px := range []float64{-L, L} {
		m.poles.AddCylinder(mcrcVec3{px, 0, 0}, mcrcVec3{px, poleTopY, 0}, kingR*1.15, kingR*0.72, poleSegs, true, true)
		m.ropes.AddTorusRing(mcrcVec3{px, ph, 0}, kingR*2.1, kingR*0.45, poleSegs, 6)
		m.poles.AddSphere(mcrcVec3{px, poleTopY + kingR*0.8, 0}, kingR*1.1, 6, poleSegs)
		subFlag := m.canvasA
		if idx == 1 {
			subFlag = m.canvasB
		}
		subFlag.addFlag(mcrcVec3{px, poleTopY - kingR*0.5, 0}, R*0.30, rise*0.14, R*0.025, rng.RangeF(0, 2*math.Pi), rng.RangeF(-0.3, 0.3), 8)
	}

	// Stretched ridge cable between twin king-pole peaks.
	ridgeSegs := 10
	ridgeSag := rise * 0.08
	prevRidge := mcrcVec3{-L, ph, 0}
	for i := 1; i <= ridgeSegs; i++ {
		u := float64(i) / float64(ridgeSegs)
		x := -L + 2*L*u
		y := ph - ridgeSag*4*u*(1-u)
		cur := mcrcVec3{x, y, 0}
		m.ropes.AddCylinder(prevRidge, cur, kingR*0.28, kingR*0.28, 6, false, false)
		prevRidge = cur
	}

	// Stadium perimeter parameterization (arc-length uniform).
	entHalfArc := 0.065 // open front entrance centered on +Z side (u = 0.25)
	entCenterU := 0.25

	for s := 0; s < stripes; s++ {
		sub := m.stripe(s)
		u0 := float64(s) / float64(stripes)
		u1 := float64(s+1) / float64(stripes)
		for ia := 0; ia < subAng; ia++ {
			f0 := float64(ia) / float64(subAng)
			f1 := float64(ia+1) / float64(subAng)
			uu0 := u0 + (u1-u0)*f0
			uu1 := u0 + (u1-u0)*f1
			perim0, ridge0 := mcrcStadiumPoint(R, L, ph, ridgeSag, uu0)
			perim1, ridge1 := mcrcStadiumPoint(R, L, ph, ridgeSag, uu1)

			// Catenary sagging roof strip from ridge to eave.
			for ir := 0; ir < radialRings; ir++ {
				t0 := float64(ir) / float64(radialRings)
				t1 := float64(ir+1) / float64(radialRings)
				p00 := mcrcStadiumRoofPt(ridge0, perim0, wh, t0)
				p10 := mcrcStadiumRoofPt(ridge1, perim1, wh, t0)
				p11 := mcrcStadiumRoofPt(ridge1, perim1, wh, t1)
				p01 := mcrcStadiumRoofPt(ridge0, perim0, wh, t1)
				sub.addDoubleSidedQuad(p00, p01, p11, p10, f0, t0, f1, t1)
			}

			// Scalloped eave valance.
			valDrop := wh * 0.14
			valAmp := wh * 0.05
			d0 := valDrop + valAmp*math.Sin(math.Pi*f0)
			d1 := valDrop + valAmp*math.Sin(math.Pi*f1)
			sub.addDoubleSidedQuad(
				mcrcVec3{perim0.x, wh, perim0.z},
				mcrcVec3{perim0.x, wh - d0, perim0.z},
				mcrcVec3{perim1.x, wh - d1, perim1.z},
				mcrcVec3{perim1.x, wh, perim1.z},
				f0, 0, f1, 1,
			)

			// Striped side curtains (skip front entrance).
			midU := 0.5 * (uu0 + uu1)
			if mcrcWrapDist(midU, entCenterU) < entHalfArc {
				continue
			}
			sub.addDoubleSidedQuad(
				mcrcVec3{perim0.x, wh, perim0.z},
				mcrcVec3{perim0.x * 0.99, 0, perim0.z * 0.99},
				mcrcVec3{perim1.x * 0.99, 0, perim1.z * 0.99},
				mcrcVec3{perim1.x, wh, perim1.z},
				f0, 0, f1, 1,
			)
		}
	}

	// Perimeter poles, guy-ropes, stakes, and carnival entrance lights.
	poleR := math.Max(0.045, R*0.013)
	for i := 0; i < cfg.poles; i++ {
		u := float64(i) / float64(cfg.poles)
		if mcrcWrapDist(u, entCenterU) < entHalfArc*0.9 {
			continue
		}
		perim, ridge := mcrcStadiumPoint(R, L, ph, ridgeSag, u)
		m.poles.AddCylinder(mcrcVec3{perim.x, 0, perim.z}, mcrcVec3{perim.x, wh + poleR*2.0, perim.z}, poleR, poleR*0.88, 8, true, true)
		if cfg.guyRopes {
			dirX, dirZ := perim.x-ridge.x, perim.z-ridge.z
			dl := math.Hypot(dirX, dirZ)
			if dl > 1e-6 {
				dirX /= dl
				dirZ /= dl
			}
			stakePt := mcrcVec3{perim.x + dirX*R*0.26, 0, perim.z + dirZ*R*0.26}
			mcrcAddGuyRopeAndStake(m.ropes, m.poles, mcrcVec3{perim.x, wh * 0.96, perim.z}, stakePt, R)
		}
	}

	// Entrance posts, draped front awning, and string lights.
	entL, _ := mcrcStadiumPoint(R, L, ph, ridgeSag, entCenterU-entHalfArc)
	entR, _ := mcrcStadiumPoint(R, L, ph, ridgeSag, entCenterU+entHalfArc)
	bulbR := math.Max(0.045, R*0.014)
	for _, ep := range []mcrcVec3{entL, entR} {
		m.poles.AddCylinder(mcrcVec3{ep.x, 0, ep.z}, mcrcVec3{ep.x, wh + poleR*2.5, ep.z}, poleR*1.15, poleR, 8, true, true)
		m.poles.AddSphere(mcrcVec3{ep.x, wh + poleR*3.0, ep.z}, poleR*1.3, 6, 8)
	}
	mcrcAddStringLights(mcrcVec3{entL.x, wh * 0.94, entL.z + 0.06}, mcrcVec3{entR.x, wh * 0.94, entR.z + 0.06}, wh*0.10, 9, bulbR, m.ropes, m.lights)
	// Additional festive bulb string from entrance corners toward front flank poles.
	flankL, _ := mcrcStadiumPoint(R, L, ph, ridgeSag, entCenterU-entHalfArc*2.4)
	flankR, _ := mcrcStadiumPoint(R, L, ph, ridgeSag, entCenterU+entHalfArc*2.4)
	mcrcAddStringLights(mcrcVec3{entL.x, wh * 0.92, entL.z + 0.04}, mcrcVec3{flankL.x, wh * 0.92, flankL.z + 0.04}, wh*0.14, 6, bulbR*0.9, m.ropes, m.lights)
	mcrcAddStringLights(mcrcVec3{entR.x, wh * 0.92, entR.z + 0.04}, mcrcVec3{flankR.x, wh * 0.92, flankR.z + 0.04}, wh*0.14, 6, bulbR*0.9, m.ropes, m.lights)
}

func mcrcStadiumPoint(R, L, ph, ridgeSag, u float64) (perim mcrcVec3, ridge mcrcVec3) {
	// Perimeter length = 2*pi*R + 4*L.
	// Segments: right semicircle (-pi/2..pi/2), top straight (+L..-L at z=+R), left semicircle (pi/2..3pi/2), bottom straight (-L..+L at z=-R).
	u = u - math.Floor(u)
	semi := math.Pi * R
	str := 2 * L
	total := 2*semi + 2*str
	d := u * total

	switch {
	case d < semi:
		ang := -0.5*math.Pi + (d/semi)*math.Pi
		perim = mcrcVec3{L + R*math.Cos(ang), 0, R * math.Sin(ang)}
		ridge = mcrcVec3{L, ph, 0}
	case d < semi+str:
		t := (d - semi) / str
		x := L - 2*L*t
		perim = mcrcVec3{x, 0, R}
		ridge = mcrcVec3{x, ph - ridgeSag*4*t*(1-t), 0}
	case d < 2*semi+str:
		ang := 0.5*math.Pi + ((d-semi-str)/semi)*math.Pi
		perim = mcrcVec3{-L + R*math.Cos(ang), 0, R * math.Sin(ang)}
		ridge = mcrcVec3{-L, ph, 0}
	default:
		t := (d - 2*semi - str) / str
		x := -L + 2*L*t
		perim = mcrcVec3{x, 0, -R}
		ridge = mcrcVec3{x, ph - ridgeSag*4*t*(1-t), 0}
	}
	return perim, ridge
}

func mcrcStadiumRoofPt(ridge, perim mcrcVec3, wh, t float64) mcrcVec3 {
	x := ridge.x + (perim.x-ridge.x)*t
	z := ridge.z + (perim.z-ridge.z)*t
	y := wh + (ridge.y-wh)*math.Pow(1.0-t, 1.50)
	return mcrcVec3{x, y, z}
}

// ---------------------------------------------------------------------------
// Preset 3: royal — Medieval Octagonal Tournament Pavilion
// ---------------------------------------------------------------------------

func mcrcBuildRoyal(cfg mcrcNormalizedOpts, rng *mcrcRNG, m *mcrcMats) {
	R := cfg.radius
	wh := cfg.wallHeight
	ph := cfg.peakHeight
	rise := ph - wh
	sides := 8
	poleSegs := mcrcClampInt(cfg.segments/3, 6, 16)
	radialRings := mcrcClampInt(cfg.segments/4, 5, 12)
	stripesPerSide := mcrcMaxInt(2, (cfg.stripes+sides-1)/sides)

	// Gilded central king-pole with tiered spire finial and heraldic swallowtail pennant.
	kingR := math.Max(0.08, R*0.024)
	spireTop := ph + rise*0.30
	m.poles.AddCylinder(mcrcVec3{0, 0, 0}, mcrcVec3{0, ph + rise*0.16, 0}, kingR*1.1, kingR*0.65, poleSegs, true, true)
	m.poles.AddTorusRing(mcrcVec3{0, ph + rise*0.02, 0}, kingR*2.2, kingR*0.52, poleSegs, 6)
	m.poles.AddSphere(mcrcVec3{0, ph + rise*0.12, 0}, kingR*1.4, 8, poleSegs)
	m.poles.AddCylinder(mcrcVec3{0, ph + rise*0.14, 0}, mcrcVec3{0, spireTop, 0}, kingR*0.55, kingR*0.08, poleSegs, true, true)
	m.canvasB.addFlag(mcrcVec3{0, ph + rise*0.20, 0}, R*0.34, rise*0.13, R*0.02, rng.RangeF(0, 2*math.Pi), rng.RangeF(-0.25, 0.25), 8)

	// Octagonal corners oriented so side 2 faces +Z (entrance).
	// Offset by pi/8 so flat faces align with cardinal axes (+X, +Z, -X, -Z).
	corners := make([]mcrcVec3, sides)
	for i := 0; i < sides; i++ {
		ang := (float64(i)+0.5)*2*math.Pi/float64(sides) + math.Pi*0.25
		corners[i] = mcrcVec3{R * math.Cos(ang), 0, R * math.Sin(ang)}
	}
	// Find the face whose midpoint has maximum +Z for the royal entrance.
	entSide := 0
	bestZ := -math.Inf(1)
	for i := 0; i < sides; i++ {
		mid := mcrcLerp3(corners[i], corners[(i+1)%sides], 0.5)
		if mid.z > bestZ {
			bestZ = mid.z
			entSide = i
		}
	}

	collarR := kingR * 1.9
	stripeIdx := 0
	for i := 0; i < sides; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%sides]

		// Hip ridge rope trim from peak to corner.
		m.ropes.AddCylinder(mcrcVec3{0, ph, 0}, mcrcVec3{c0.x, wh, c0.z}, kingR*0.22, kingR*0.20, 6, false, false)

		// Faceted striped octagonal roof panel.
		for is := 0; is < stripesPerSide; is++ {
			f0 := float64(is) / float64(stripesPerSide)
			f1 := float64(is+1) / float64(stripesPerSide)
			e0 := mcrcLerp3(c0, c1, f0)
			e1 := mcrcLerp3(c0, c1, f1)
			sub := m.stripe(stripeIdx)
			stripeIdx++

			for ir := 0; ir < radialRings; ir++ {
				t0 := float64(ir) / float64(radialRings)
				t1 := float64(ir+1) / float64(radialRings)
				rScale0 := collarR/R + (1.0-collarR/R)*t0
				rScale1 := collarR/R + (1.0-collarR/R)*t1
				y0 := wh + rise*math.Pow(1.0-t0, 1.25)
				y1 := wh + rise*math.Pow(1.0-t1, 1.25)
				p00 := mcrcVec3{e0.x * rScale0, y0, e0.z * rScale0}
				p10 := mcrcVec3{e1.x * rScale0, y0, e1.z * rScale0}
				p11 := mcrcVec3{e1.x * rScale1, y1, e1.z * rScale1}
				p01 := mcrcVec3{e0.x * rScale1, y1, e0.z * rScale1}
				sub.addDoubleSidedQuad(p00, p01, p11, p10, f0, t0, f1, t1)
			}

			// Heraldic pointed/crenellated valance tab at the eave.
			midE := mcrcLerp3(e0, e1, 0.5)
			valH := wh * 0.16
			valTip := wh * 0.24
			sub.addDoubleSidedQuad(
				mcrcVec3{e0.x * 1.01, wh, e0.z * 1.01},
				mcrcVec3{e0.x * 1.01, wh - valH, e0.z * 1.01},
				mcrcVec3{e1.x * 1.01, wh - valH, e1.z * 1.01},
				mcrcVec3{e1.x * 1.01, wh, e1.z * 1.01},
				f0, 0, f1, 0.7,
			)
			sub.addDoubleSidedTri(
				mcrcVec3{e0.x * 1.01, wh - valH, e0.z * 1.01},
				mcrcVec3{midE.x * 1.01, wh - valTip, midE.z * 1.01},
				mcrcVec3{e1.x * 1.01, wh - valH, e1.z * 1.01},
			)

			// Side wall panel (leave royal entrance face open).
			if i != entSide {
				sub.addDoubleSidedQuad(
					mcrcVec3{e0.x * 0.99, wh, e0.z * 0.99},
					mcrcVec3{e0.x * 0.99, 0, e0.z * 0.99},
					mcrcVec3{e1.x * 0.99, 0, e1.z * 0.99},
					mcrcVec3{e1.x * 0.99, wh, e1.z * 0.99},
					f0, 0, f1, 1,
				)
			}
		}

		// Eave braid rope trim along this octagon edge.
		m.ropes.AddCylinder(mcrcVec3{c0.x * 1.015, wh, c0.z * 1.015}, mcrcVec3{c1.x * 1.015, wh, c1.z * 1.015}, math.Max(0.025, R*0.008), math.Max(0.025, R*0.008), 6, false, false)
	}

	// Octagonal corner timber posts with gilded caps, plus optional guy-ropes & stakes.
	postR := math.Max(0.06, R*0.017)
	for i := 0; i < sides; i++ {
		c := corners[i]
		m.poles.AddCylinder(mcrcVec3{c.x, 0, c.z}, mcrcVec3{c.x, wh + postR*2.4, c.z}, postR, postR*0.92, 8, true, true)
		m.poles.AddSphere(mcrcVec3{c.x, wh + postR*3.2, c.z}, postR*1.35, 6, 8)
		if cfg.guyRopes {
			stakePt := mcrcVec3{c.x * 1.24, 0, c.z * 1.24}
			mcrcAddGuyRopeAndStake(m.ropes, m.poles, mcrcVec3{c.x, wh * 0.96, c.z}, stakePt, R)
		}
	}

	// Royal timber entry posts & glowing heraldic lanterns flanking the open front face.
	ec0 := corners[entSide]
	ec1 := corners[(entSide+1)%sides]
	fwd := mcrcVec3{0, 0, R * 0.24}
	for _, base := range []mcrcVec3{ec0, ec1} {
		ep := mcrcAdd3(base, fwd)
		m.poles.AddCylinder(mcrcVec3{ep.x, 0, ep.z}, mcrcVec3{ep.x, wh * 0.96, ep.z}, postR*1.2, postR*1.05, 8, true, true)
		m.poles.AddSphere(mcrcVec3{ep.x, wh*0.96 + postR*1.4, ep.z}, postR*1.5, 6, 8)
		// Overhead timber beam connecting tent corner to entry post.
		m.poles.AddCylinder(mcrcVec3{base.x, wh * 0.90, base.z}, mcrcVec3{ep.x, wh * 0.90, ep.z}, postR*0.65, postR*0.65, 6, true, true)
		// Hanging glowing heraldic lantern.
		mcrcAddHangingLantern(mcrcVec3{ep.x, wh * 0.88, ep.z + postR*2.2}, wh*0.14, math.Max(0.09, R*0.025), math.Max(0.18, wh*0.08), m.poles, m.ropes, m.lights)
	}
	// Royal entrance canopy spanning between tent front face and entry posts.
	ep0 := mcrcAdd3(ec0, fwd)
	ep1 := mcrcAdd3(ec1, fwd)
	midBack := mcrcLerp3(ec0, ec1, 0.5)
	midFront := mcrcLerp3(ep0, ep1, 0.5)
	m.canvasA.addDoubleSidedQuad(mcrcVec3{ec0.x, wh, ec0.z}, mcrcVec3{ep0.x, wh * 0.94, ep0.z}, mcrcVec3{midFront.x, wh * 1.04, midFront.z}, mcrcVec3{midBack.x, wh * 1.06, midBack.z}, 0, 0, 1, 1)
	m.canvasB.addDoubleSidedQuad(mcrcVec3{midBack.x, wh * 1.06, midBack.z}, mcrcVec3{midFront.x, wh * 1.04, midFront.z}, mcrcVec3{ep1.x, wh * 0.94, ep1.z}, mcrcVec3{ec1.x, wh, ec1.z}, 0, 0, 1, 1)
}

// ---------------------------------------------------------------------------
// Preset 4: haunted — Faded Purple-and-Charcoal Tattered Gothic Carnival Tent
// ---------------------------------------------------------------------------

func mcrcBuildHaunted(cfg mcrcNormalizedOpts, rng *mcrcRNG, m *mcrcMats) {
	R := cfg.radius
	wh := cfg.wallHeight
	ph := cfg.peakHeight
	rise := ph - wh
	stripes := cfg.stripes
	poleSegs := mcrcClampInt(cfg.segments/3, 6, 14)
	subAng := mcrcMaxInt(2, (cfg.segments+stripes-1)/stripes)
	radialRings := mcrcClampInt(cfg.segments/3, 6, 14)

	// Crooked central king-pole leaning deterministically.
	leanX := rng.RangeF(-0.08, 0.08) * R
	leanZ := rng.RangeF(-0.08, 0.08) * R
	peakPt := mcrcVec3{leanX, ph, leanZ}
	poleTop := mcrcVec3{leanX * 1.28, ph + rise*0.24, leanZ * 1.28}
	kingR := math.Max(0.075, R*0.022)
	m.poles.AddCylinder(mcrcGroundedBase(mcrcVec3{0, 0, 0}, poleTop, kingR*1.15), poleTop, kingR*1.15, kingR*0.65, poleSegs, true, true)
	m.ropes.AddTorusRing(peakPt, kingR*2.0, kingR*0.42, poleSegs, 6)
	// Tattered drooping pennant at crooked top.
	m.canvasA.addFlag(mcrcAdd3(poleTop, mcrcVec3{0, -kingR * 1.2, 0}), R*0.30, rise*0.12, R*0.04, rng.RangeF(0, 2*math.Pi), rng.RangeF(-0.5, 0.5), 8)

	entCenter := math.Pi * 0.5
	entHalf := 0.36

	// Precompute subtle angular irregularity around eave so the tent looks aged and crooked.
	eaveOffset := func(ang float64) (dr, dy float64) {
		dr = R * 0.03 * math.Sin(3*ang+float64(cfg.seed)*0.7)
		dy = wh * 0.045 * math.Cos(2*ang-float64(cfg.seed)*0.4)
		return dr, dy
	}

	for s := 0; s < stripes; s++ {
		sub := m.stripe(s)
		a0 := float64(s) * 2 * math.Pi / float64(stripes)
		a1 := float64(s+1) * 2 * math.Pi / float64(stripes)
		for ia := 0; ia < subAng; ia++ {
			f0 := float64(ia) / float64(subAng)
			f1 := float64(ia+1) / float64(subAng)
			ang0 := a0 + (a1-a0)*f0
			ang1 := a0 + (a1-a0)*f1
			dr0, dy0 := eaveOffset(ang0)
			dr1, dy1 := eaveOffset(ang1)
			eave0 := mcrcVec3{(R + dr0) * math.Cos(ang0), wh + dy0, (R + dr0) * math.Sin(ang0)}
			eave1 := mcrcVec3{(R + dr1) * math.Cos(ang1), wh + dy1, (R + dr1) * math.Sin(ang1)}

			// Deep sagging gothic roof.
			for ir := 0; ir < radialRings; ir++ {
				t0 := float64(ir) / float64(radialRings)
				t1 := float64(ir+1) / float64(radialRings)
				p00 := mcrcHauntedRoofPt(peakPt, eave0, t0)
				p10 := mcrcHauntedRoofPt(peakPt, eave1, t0)
				p11 := mcrcHauntedRoofPt(peakPt, eave1, t1)
				p01 := mcrcHauntedRoofPt(peakPt, eave0, t1)
				sub.addDoubleSidedQuad(p00, p01, p11, p10, f0, t0, f1, t1)
			}

			// Torn jagged valance fringes.
			tearMid := mcrcLerp3(eave0, eave1, 0.5)
			drop0 := wh * rng.RangeF(0.08, 0.16)
			dropTip := wh * rng.RangeF(0.20, 0.34)
			drop1 := wh * rng.RangeF(0.08, 0.16)
			sub.addDoubleSidedQuad(
				eave0,
				mcrcVec3{eave0.x, eave0.y - drop0, eave0.z},
				mcrcVec3{eave1.x, eave1.y - drop1, eave1.z},
				eave1,
				f0, 0, f1, 0.5,
			)
			sub.addDoubleSidedTri(
				mcrcVec3{eave0.x, eave0.y - drop0, eave0.z},
				mcrcVec3{tearMid.x * 1.02, tearMid.y - dropTip, tearMid.z * 1.02},
				mcrcVec3{eave1.x, eave1.y - drop1, eave1.z},
			)

			// Tattered side walls (skip gaping entrance).
			mid := 0.5 * (ang0 + ang1)
			if mcrcAngDist(mid, entCenter) < entHalf {
				continue
			}
			sub.addDoubleSidedQuad(
				eave0,
				mcrcVec3{eave0.x * 0.98, 0, eave0.z * 0.98},
				mcrcVec3{eave1.x * 0.98, 0, eave1.z * 0.98},
				eave1,
				f0, 0, f1, 1,
			)
		}
	}

	// Crooked perimeter poles and frayed guy-ropes / tilted stakes.
	poleR := math.Max(0.045, R*0.013)
	for i := 0; i < cfg.poles; i++ {
		ang := float64(i) * 2 * math.Pi / float64(cfg.poles)
		if mcrcAngDist(ang, entCenter) < entHalf*0.92 {
			continue
		}
		dr, dy := eaveOffset(ang)
		bx := (R + dr) * 0.97 * math.Cos(ang)
		bz := (R + dr) * 0.97 * math.Sin(ang)
		tiltX := rng.RangeF(-0.14, 0.14) * R * 0.25
		tiltZ := rng.RangeF(-0.14, 0.14) * R * 0.25
		topPt := mcrcVec3{bx + tiltX, wh + dy + poleR*2.2, bz + tiltZ}
		m.poles.AddCylinder(mcrcGroundedBase(mcrcVec3{bx, 0, bz}, topPt, poleR), topPt, poleR, poleR*0.80, 7, true, true)
		if cfg.guyRopes {
			stakeR := R * rng.RangeF(1.18, 1.30)
			sx := stakeR * math.Cos(ang)
			sz := stakeR * math.Sin(ang)
			mcrcAddGuyRopeAndStake(m.ropes, m.poles, mcrcVec3{topPt.x, topPt.y * 0.92, topPt.z}, mcrcVec3{sx, 0, sz}, R)
		}
	}

	// Crooked gothic entrance posts with eerie hanging lanterns and sagging string bulbs.
	entW := R * math.Sin(entHalf)
	entZ := R * math.Cos(entHalf) * 1.12
	lanternR := math.Max(0.09, R*0.025)
	lanternH := math.Max(0.20, wh*0.09)
	postTops := make([]mcrcVec3, 0, 2)
	for _, side := range []float64{-1, 1} {
		px := side * entW
		topPt := mcrcVec3{px + side*R*0.04, wh * (0.94 + side*0.05), entZ + R*0.08}
		postTops = append(postTops, topPt)
		m.poles.AddCylinder(mcrcGroundedBase(mcrcVec3{px, 0, entZ}, topPt, poleR*1.2), topPt, poleR*1.2, poleR*0.85, 7, true, true)
		// Crooked lantern bracket arm.
		armTip := mcrcVec3{topPt.x - side*R*0.08, topPt.y - wh*0.04, topPt.z + R*0.08}
		m.poles.AddCylinder(mcrcVec3{topPt.x, topPt.y - wh*0.06, topPt.z}, armTip, poleR*0.45, poleR*0.35, 6, true, true)
		mcrcAddHangingLantern(armTip, wh*0.16, lanternR, lanternH, m.poles, m.ropes, m.lights)
	}
	mcrcAddStringLights(postTops[0], postTops[1], wh*0.20, 7, math.Max(0.045, R*0.015), m.ropes, m.lights)
}

func mcrcHauntedRoofPt(peak, eave mcrcVec3, t float64) mcrcVec3 {
	x := peak.x + (eave.x-peak.x)*t
	z := peak.z + (eave.z-peak.z)*t
	y := eave.y + (peak.y-eave.y)*math.Pow(1.0-t, 1.72)
	return mcrcVec3{x, y, z}
}

// ---------------------------------------------------------------------------
// Preset 5: bazaar — Grand Sunlit Desert Silk-Canopy Pavilion
// ---------------------------------------------------------------------------

func mcrcBuildBazaar(cfg mcrcNormalizedOpts, rng *mcrcRNG, m *mcrcMats) {
	R := cfg.radius
	wh := cfg.wallHeight
	ph := cfg.peakHeight
	rise := ph - wh
	stripes := cfg.stripes
	poleSegs := mcrcClampInt(cfg.segments/3, 6, 16)
	subAng := mcrcMaxInt(2, (cfg.segments+stripes-1)/stripes)
	radialRings := mcrcClampInt(cfg.segments/3, 6, 14)

	// Carved central cedar king-pole with decorative turned rings & finial.
	kingR := math.Max(0.09, R*0.026)
	poleTopY := ph + rise*0.22
	m.poles.AddCylinder(mcrcVec3{0, 0, 0}, mcrcVec3{0, poleTopY, 0}, kingR*1.15, kingR*0.75, poleSegs, true, true)
	for _, frac := range []float64{0.18, 0.52, 0.85} {
		m.ropes.AddTorusRing(mcrcVec3{0, wh * frac, 0}, kingR*1.25, kingR*0.26, poleSegs, 6)
	}
	m.ropes.AddTorusRing(mcrcVec3{0, ph, 0}, kingR*2.2, kingR*0.48, poleSegs, 6)
	m.ropes.AddSphere(mcrcVec3{0, poleTopY + kingR*0.9, 0}, kingR*1.25, 8, poleSegs)
	m.canvasA.addFlag(mcrcVec3{0, poleTopY - kingR*0.5, 0}, R*0.24, rise*0.11, R*0.02, rng.RangeF(0, 2*math.Pi), rng.RangeF(-0.3, 0.3), 8)

	// Grand billowing silk roof with scalloped arched eaves rising at corner poles.
	cornerCount := mcrcClampInt(cfg.poles, 4, 8)
	if cornerCount%2 != 0 {
		cornerCount++
	}
	collarR := kingR * 2.0

	eaveHeightAt := func(ang float64) float64 {
		// Lifts gracefully at each perimeter pole, drapes gently between poles.
		wave := math.Abs(math.Cos(0.5 * float64(cornerCount) * ang))
		return wh - wh*0.12*(1.0-wave)
	}

	for s := 0; s < stripes; s++ {
		sub := m.stripe(s)
		a0 := float64(s) * 2 * math.Pi / float64(stripes)
		a1 := float64(s+1) * 2 * math.Pi / float64(stripes)
		for ia := 0; ia < subAng; ia++ {
			f0 := float64(ia) / float64(subAng)
			f1 := float64(ia+1) / float64(subAng)
			ang0 := a0 + (a1-a0)*f0
			ang1 := a0 + (a1-a0)*f1
			eh0 := eaveHeightAt(ang0)
			eh1 := eaveHeightAt(ang1)

			for ir := 0; ir < radialRings; ir++ {
				t0 := float64(ir) / float64(radialRings)
				t1 := float64(ir+1) / float64(radialRings)
				r0 := collarR + (R-collarR)*t0
				r1 := collarR + (R-collarR)*t1
				y00 := eh0 + (ph-eh0)*math.Pow(1.0-t0, 1.48)
				y10 := eh1 + (ph-eh1)*math.Pow(1.0-t0, 1.48)
				y11 := eh1 + (ph-eh1)*math.Pow(1.0-t1, 1.48)
				y01 := eh0 + (ph-eh0)*math.Pow(1.0-t1, 1.48)
				p00 := mcrcVec3{r0 * math.Cos(ang0), y00, r0 * math.Sin(ang0)}
				p10 := mcrcVec3{r0 * math.Cos(ang1), y10, r0 * math.Sin(ang1)}
				p11 := mcrcVec3{r1 * math.Cos(ang1), y11, r1 * math.Sin(ang1)}
				p01 := mcrcVec3{r1 * math.Cos(ang0), y01, r1 * math.Sin(ang0)}
				sub.addDoubleSidedQuad(p00, p01, p11, p10, f0, t0, f1, t1)
			}

			// Silk fringed valance along the arched eave.
			valH := wh * 0.11
			sub.addDoubleSidedQuad(
				mcrcVec3{R * 1.005 * math.Cos(ang0), eh0, R * 1.005 * math.Sin(ang0)},
				mcrcVec3{R * 1.005 * math.Cos(ang0), eh0 - valH, R * 1.005 * math.Sin(ang0)},
				mcrcVec3{R * 1.005 * math.Cos(ang1), eh1 - valH, R * 1.005 * math.Sin(ang1)},
				mcrcVec3{R * 1.005 * math.Cos(ang1), eh1, R * 1.005 * math.Sin(ang1)},
				f0, 0, f1, 1,
			)
		}
	}

	// Carved wood perimeter poles, tied-back airy silk corner curtains, hanging brass lanterns, and optional guy-ropes.
	postR := math.Max(0.065, R*0.018)
	lanternR := math.Max(0.095, R*0.026)
	lanternH := math.Max(0.22, wh*0.09)
	for i := 0; i < cornerCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(cornerCount)
		px := R * 0.98 * math.Cos(ang)
		pz := R * 0.98 * math.Sin(ang)
		// Carved wood post with brass collar bands and finial cap.
		m.poles.AddCylinder(mcrcVec3{px, 0, pz}, mcrcVec3{px, wh + postR*2.4, pz}, postR*1.08, postR*0.92, 10, true, true)
		m.ropes.AddTorusRing(mcrcVec3{px, wh * 0.45, pz}, postR*1.35, postR*0.30, 10, 6)
		m.ropes.AddTorusRing(mcrcVec3{px, wh * 0.92, pz}, postR*1.30, postR*0.28, 10, 6)
		m.ropes.AddSphere(mcrcVec3{px, wh + postR*3.0, pz}, postR*1.35, 6, 8)

		// Tied-back silk curtain flanking each carved pole.
		span := 0.14
		sub := m.stripe(i)
		for _, side := range []float64{-1, 1} {
			aEdge := ang + side*span
			pTopPole := mcrcVec3{px, wh * 0.96, pz}
			pTopEdge := mcrcVec3{R * 0.98 * math.Cos(aEdge), eaveHeightAt(aEdge), R * 0.98 * math.Sin(aEdge)}
			pTie := mcrcVec3{px + 0.04*math.Cos(aEdge), wh * 0.45, pz + 0.04*math.Sin(aEdge)}
			pTieOuter := mcrcVec3{px + postR*2.2*math.Cos(aEdge), wh * 0.45, pz + postR*2.2*math.Sin(aEdge)}
			pBotPole := mcrcVec3{px, 0, pz}
			pBotEdge := mcrcVec3{R * 0.96 * math.Cos(ang+side*span*0.45), 0, R * 0.96 * math.Sin(ang+side*span*0.45)}
			sub.addDoubleSidedQuad(pTopPole, pTie, pTieOuter, pTopEdge, 0, 0, 1, 0.5)
			sub.addDoubleSidedQuad(pTie, pBotPole, pBotEdge, pTieOuter, 0, 0.5, 1, 1)
		}

		// Hanging brass lantern suspended inward from each pole top.
		inX := R * 0.86 * math.Cos(ang)
		inZ := R * 0.86 * math.Sin(ang)
		drop := wh * rng.RangeF(0.16, 0.24)
		mcrcAddHangingLantern(mcrcVec3{inX, wh * 0.96, inZ}, drop, lanternR, lanternH, m.poles, m.ropes, m.lights)

		// Guy-rope & sand peg.
		if cfg.guyRopes {
			stakePt := mcrcVec3{R * 1.24 * math.Cos(ang), 0, R * 1.24 * math.Sin(ang)}
			mcrcAddGuyRopeAndStake(m.ropes, m.poles, mcrcVec3{px, wh * 0.94, pz}, stakePt, R)
		}
	}

	// Festoon brass chain with warm amber lanterns between adjacent poles.
	for i := 0; i < cornerCount; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(cornerCount)
		a1 := float64(i+1) * 2 * math.Pi / float64(cornerCount)
		p0 := mcrcVec3{R * 0.98 * math.Cos(a0), wh * 0.94, R * 0.98 * math.Sin(a0)}
		p1 := mcrcVec3{R * 0.98 * math.Cos(a1), wh * 0.94, R * 0.98 * math.Sin(a1)}
		mcrcAddStringLights(p0, p1, wh*0.14, 3, math.Max(0.04, R*0.013), m.ropes, m.lights)
	}
}

// ---------------------------------------------------------------------------
// Shared Architectural Sub-Assembly Helpers
// ---------------------------------------------------------------------------

func mcrcGroundedBase(base, top mcrcVec3, r0 float64) mcrcVec3 {
	axis := mcrcSub3(top, base)
	_, ay, _ := mcrcNormalize3(axis.x, axis.y, axis.z)
	tiltSin := math.Sqrt(math.Max(0, 1-ay*ay))
	return mcrcVec3{base.x, base.y + r0*tiltSin*1.1, base.z}
}

func mcrcAddGuyRopeAndStake(ropeSub, poleSub *mcrcSubmesh, topPt, groundPt mcrcVec3, R float64) {
	ropeR := math.Max(0.014, R*0.004)
	stakeR := math.Max(0.028, R*0.008)
	stakeH := math.Max(0.28, R*0.06)

	// Stake angled outward slightly away from the tent center.
	dx, dz := groundPt.x-topPt.x, groundPt.z-topPt.z
	dl := math.Hypot(dx, dz)
	if dl > 1e-6 {
		dx /= dl
		dz /= dl
	}
	stakeTop := mcrcVec3{groundPt.x + dx*stakeH*0.28, stakeH, groundPt.z + dz*stakeH*0.28}
	// Lift the tilted stake base so its bottom rim rests cleanly at or above Y=0.
	stakeBase := mcrcGroundedBase(groundPt, stakeTop, stakeR)
	tiePt := mcrcVec3{groundPt.x + dx*stakeH*0.20, stakeH * 0.72, groundPt.z + dz*stakeH*0.20}

	poleSub.AddCylinder(stakeBase, stakeTop, stakeR, stakeR*0.85, 6, true, true)
	ropeSub.AddCylinder(topPt, tiePt, ropeR, ropeR, 6, false, false)
}

func mcrcAddPolyRopeLoop(ropeSub *mcrcSubmesh, radius, y float64, segs int, tubeR float64) {
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		p0 := mcrcVec3{radius * math.Cos(a0), y, radius * math.Sin(a0)}
		p1 := mcrcVec3{radius * math.Cos(a1), y, radius * math.Sin(a1)}
		ropeSub.AddCylinder(p0, p1, tubeR, tubeR, 6, false, false)
	}
}

func mcrcAddStringLights(p0, p1 mcrcVec3, sag float64, bulbCount int, bulbR float64, ropeSub, lightSub *mcrcSubmesh) {
	segs := mcrcMaxInt(bulbCount+1, 4)
	wireR := bulbR * 0.22
	prev := p0
	for i := 1; i <= segs; i++ {
		u := float64(i) / float64(segs)
		cur := mcrcLerp3(p0, p1, u)
		cur.y -= sag * 4 * u * (1 - u)
		ropeSub.AddCylinder(prev, cur, wireR, wireR, 5, false, false)
		prev = cur
	}
	for i := 1; i <= bulbCount; i++ {
		u := float64(i) / float64(bulbCount+1)
		pt := mcrcLerp3(p0, p1, u)
		pt.y -= sag * 4 * u * (1 - u)
		lightSub.AddSphere(mcrcVec3{pt.x, pt.y - bulbR*1.1, pt.z}, bulbR, 5, 8)
	}
}

func mcrcAddHangingLantern(hangPt mcrcVec3, dropLen, bodyR, bodyH float64, poleSub, ropeSub, lightSub *mcrcSubmesh) {
	cordR := math.Max(0.01, bodyR*0.14)
	capTop := mcrcVec3{hangPt.x, hangPt.y - dropLen, hangPt.z}
	capBot := mcrcVec3{hangPt.x, capTop.y - bodyH*0.24, hangPt.z}
	glowBot := mcrcVec3{hangPt.x, capBot.y - bodyH, hangPt.z}
	finialBot := mcrcVec3{hangPt.x, glowBot.y - bodyH*0.22, hangPt.z}

	// Suspension cord/chain.
	ropeSub.AddCylinder(hangPt, capTop, cordR, cordR, 6, false, false)
	// Conical cap.
	ropeSub.AddCylinder(capBot, capTop, bodyR*1.25, bodyR*0.22, 8, true, true)
	// Glowing lantern core.
	lightSub.AddCylinder(glowBot, capBot, bodyR*0.78, bodyR*0.92, 8, true, true)
	// Bottom finial & frame rings.
	poleSub.AddCylinder(finialBot, glowBot, bodyR*0.18, bodyR*0.90, 8, true, true)
	ropeSub.AddTorusRing(capBot, bodyR*0.98, cordR*1.3, 8, 5)
	ropeSub.AddTorusRing(glowBot, bodyR*0.85, cordR*1.3, 8, 5)
}

// ---------------------------------------------------------------------------
// Low-Level Indexed Mesh Builder & Primitives
// ---------------------------------------------------------------------------

type mcrcVec3 struct {
	x, y, z float64
}

func mcrcAdd3(a, b mcrcVec3) mcrcVec3 {
	return mcrcVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mcrcSub3(a, b mcrcVec3) mcrcVec3 {
	return mcrcVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mcrcScale3(a mcrcVec3, s float64) mcrcVec3 {
	return mcrcVec3{a.x * s, a.y * s, a.z * s}
}

func mcrcLerp3(a, b mcrcVec3, t float64) mcrcVec3 {
	return mcrcVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mcrcCross3(a, b mcrcVec3) mcrcVec3 {
	return mcrcVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcrcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrcTriNormal(a, b, c mcrcVec3) (float64, float64, float64) {
	e1 := mcrcSub3(b, a)
	e2 := mcrcSub3(c, a)
	cr := mcrcCross3(e1, e2)
	return mcrcNormalize3(cr.x, cr.y, cr.z)
}

type mcrcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrcSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrcSubmesh) AddFlatQuad(p0, p1, p2, p3 mcrcVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mcrcTriNormal(p0, p1, p2)
	i0 := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	i1 := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	i2 := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	i3 := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func (m *mcrcSubmesh) addDoubleSidedQuad(p0, p1, p2, p3 mcrcVec3, u0, v0, u1, v1 float64) {
	m.AddFlatQuad(p0, p1, p2, p3, u0, v0, u1, v1)
	m.AddFlatQuad(p0, p3, p2, p1, u0, v0, u1, v1)
}

func (m *mcrcSubmesh) addDoubleSidedTri(a, b, c mcrcVec3) {
	nx, ny, nz := mcrcTriNormal(a, b, c)
	i0 := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	i1 := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	i2 := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 0.5, 1)
	m.AddTri(i0, i1, i2)

	j0 := m.AddVertex(a.x, a.y, a.z, -nx, -ny, -nz, 0, 0)
	j1 := m.AddVertex(c.x, c.y, c.z, -nx, -ny, -nz, 0.5, 1)
	j2 := m.AddVertex(b.x, b.y, b.z, -nx, -ny, -nz, 1, 0)
	m.AddTri(j0, j1, j2)
}

func (m *mcrcSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	m.AddFlatQuad(mcrcVec3{x0, y0, z1}, mcrcVec3{x1, y0, z1}, mcrcVec3{x1, y1, z1}, mcrcVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z
	m.AddFlatQuad(mcrcVec3{x1, y0, z0}, mcrcVec3{x0, y0, z0}, mcrcVec3{x0, y1, z0}, mcrcVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X
	m.AddFlatQuad(mcrcVec3{x1, y0, z1}, mcrcVec3{x1, y0, z0}, mcrcVec3{x1, y1, z0}, mcrcVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X
	m.AddFlatQuad(mcrcVec3{x0, y0, z0}, mcrcVec3{x0, y0, z1}, mcrcVec3{x0, y1, z1}, mcrcVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y
	m.AddFlatQuad(mcrcVec3{x0, y1, z1}, mcrcVec3{x1, y1, z1}, mcrcVec3{x1, y1, z0}, mcrcVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y
	m.AddFlatQuad(mcrcVec3{x0, y0, z0}, mcrcVec3{x1, y0, z0}, mcrcVec3{x1, y0, z1}, mcrcVec3{x0, y0, z1}, 0, 0, 1, 1)
}

func (m *mcrcSubmesh) AddCylinder(p0, p1 mcrcVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mcrcSub3(p1, p0)
	ax, ay, az := mcrcNormalize3(axis.x, axis.y, axis.z)
	dir := mcrcVec3{ax, ay, az}

	ref := mcrcVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = mcrcVec3{1, 0, 0}
	}
	uAxis := mcrcCross3(ref, dir)
	ux, uy, uz := mcrcNormalize3(uAxis.x, uAxis.y, uAxis.z)
	uVec := mcrcVec3{ux, uy, uz}
	vVec := mcrcCross3(dir, uVec)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcrcAdd3(mcrcScale3(uVec, ca), mcrcScale3(vVec, sa))
		pt0 := mcrcAdd3(p0, mcrcScale3(radial, r0))
		pt1 := mcrcAdd3(p1, mcrcScale3(radial, r1))
		ring0[i] = m.AddVertex(pt0.x, pt0.y, pt0.z, radial.x, radial.y, radial.z, u, 0)
		ring1[i] = m.AddVertex(pt1.x, pt1.y, pt1.z, radial.x, radial.y, radial.z, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-6 {
		cIdx := m.AddVertex(p0.x, p0.y, p0.z, -dir.x, -dir.y, -dir.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcrcAdd3(mcrcScale3(uVec, ca), mcrcScale3(vVec, sa))
			pt := mcrcAdd3(p0, mcrcScale3(radial, r0))
			capRing[i] = m.AddVertex(pt.x, pt.y, pt.z, -dir.x, -dir.y, -dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := m.AddVertex(p1.x, p1.y, p1.z, dir.x, dir.y, dir.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcrcAdd3(mcrcScale3(uVec, ca), mcrcScale3(vVec, sa))
			pt := mcrcAdd3(p1, mcrcScale3(radial, r1))
			capRing[i] = m.AddVertex(pt.x, pt.y, pt.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (m *mcrcSubmesh) AddSphere(center mcrcVec3, radius float64, stacks, slices int) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 4 {
		slices = 4
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			row[j] = m.AddVertex(
				center.x+radius*nx, center.y+radius*ny, center.z+radius*nz,
				nx, ny, nz, u, v,
			)
		}
		grid[i] = row
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a, b := grid[i][j], grid[i][j+1]
			c, d := grid[i+1][j+1], grid[i+1][j]
			if i > 0 {
				m.AddTri(a, b, c)
			}
			if i < stacks-1 {
				m.AddTri(a, c, d)
			}
		}
	}
}

func (m *mcrcSubmesh) AddTorusRing(center mcrcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := center.x + r*ct
			py := center.y + minorR*sp
			pz := center.z + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			row[j] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			m.AddTri(a, c, b)
			m.AddTri(a, d, c)
		}
	}
}

func (m *mcrcSubmesh) addFlag(anchor mcrcVec3, length, height, waveAmp, wavePhase, yaw float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	fwd := mcrcVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	side := mcrcVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		w0 := waveAmp * u0 * math.Sin(u0*2*math.Pi+wavePhase)
		w1 := waveAmp * u1 * math.Sin(u1*2*math.Pi+wavePhase)
		h0 := height * (1.0 - 0.88*u0)
		h1 := height * (1.0 - 0.88*u1)
		droop0 := height * 0.14 * u0 * u0
		droop1 := height * 0.14 * u1 * u1

		top0 := mcrcAdd3(anchor, mcrcAdd3(mcrcScale3(fwd, u0*length), mcrcScale3(side, w0)))
		top0.y -= droop0
		bot0 := mcrcVec3{top0.x, top0.y - h0, top0.z}

		top1 := mcrcAdd3(anchor, mcrcAdd3(mcrcScale3(fwd, u1*length), mcrcScale3(side, w1)))
		top1.y -= droop1
		bot1 := mcrcVec3{top1.x, top1.y - h1, top1.z}

		m.addDoubleSidedQuad(top0, bot0, bot1, top1, u0, 0, u1, 1)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG, Color Parsing, and Utility Helpers
// ---------------------------------------------------------------------------

type mcrcRNG struct {
	state uint64
}

func mcrcNewRNG(seed int64) *mcrcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrcRNG{state: s}
}

func (r *mcrcRNG) NextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mcrcRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcrcRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func mcrcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrcClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcrcMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mcrcAngDist(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return math.Abs(d - math.Pi)
}

func mcrcWrapDist(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 0.5 {
		d = 1.0 - d
	}
	return d
}

func mcrcParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := mcrcSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mcrcSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mcrcSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mcrcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcrcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mcrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcircus-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
