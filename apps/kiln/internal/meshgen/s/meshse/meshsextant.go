package meshse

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshsextantCommand = &clikit.Command{
	Name:    "meshsextant",
	Summary: "Generate procedural nautical sextant, octant, cased, stand, steampunk, and modern survey sextant GLBs",
	Define:  msxtDefine,
}

const (
	msxtDefaultPreset = "brass"
	msxtDefaultScale  = 1.0
	msxtDefaultAngle  = 25.0
	msxtDefaultShades = true
	msxtDefaultSeed   = int64(1)

	msxtMinAngle = 0.0
	msxtMaxAngle = 60.0
)

type msxtOptions struct {
	Preset string
	Scale  float64
	Angle  float64
	Shades bool
	Finish string
	Seed   int64
}

type msxtReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Angle     float64    `json:"angle"`
	Shades    bool       `json:"shades"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msxtResult struct {
	clikit.Result
	msxtReport
}

func msxtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		angle   float64
		shades  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msxtDefaultPreset, "sextant `style`: brass, octant, cased, stand, steampunk, or modern")
	fs.Float64Var(&scale, "scale", msxtDefaultScale, "uniform `scale` factor (> 0)")
	fs.Float64Var(&angle, "angle", msxtDefaultAngle, "index arm reading `angle` in degrees (0..60)")
	fs.BoolVar(&shades, "shades", msxtDefaultShades, "include hinged colored sun-filter shades")
	fs.StringVar(&finish, "finish", "", "material `finish`: brass, aged, ebony, black, or gold (default: style finish)")
	fs.Int64Var(&seed, "seed", msxtDefaultSeed, "deterministic PRNG `seed` for micro-detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sextant takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sextant needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if preset == "" {
			preset = msxtDefaultPreset
		}
		switch preset {
		case "brass", "octant", "cased", "stand", "steampunk", "modern":
		default:
			return clikit.Usagef("-style must be brass, octant, cased, stand, steampunk, or modern, got %q", preset)
		}

		if !msxtIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !msxtIsFinite(angle) || angle < msxtMinAngle || angle > msxtMaxAngle {
			return clikit.Usagef("-angle must be in [0, 60], got %v", angle)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "brass", "aged", "ebony", "black", "gold":
			default:
				return clikit.Usagef("-finish must be brass, aged, ebony, black, or gold, got %q", finish)
			}
		}

		opts := msxtOptions{
			Preset: preset,
			Scale:  scale,
			Angle:  angle,
			Shades: shades,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := msxtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msxtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsextant"},
			msxtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, angle=%.1f, shades=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Angle, rep.Shades, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msxtNormalizedOpts struct {
	preset string
	finish string
	scale  float64
	angle  float64
	shades bool
	seed   int64
}

func msxtNormalizeOptions(opts msxtOptions) (msxtNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msxtDefaultPreset
	}
	switch preset {
	case "brass", "octant", "cased", "stand", "steampunk", "modern":
	default:
		return msxtNormalizedOpts{}, fmt.Errorf("gen mesh sextant: unsupported style %q", opts.Preset)
	}

	if !msxtIsFinite(opts.Scale) || opts.Scale <= 0 {
		return msxtNormalizedOpts{}, fmt.Errorf("gen mesh sextant: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !msxtIsFinite(opts.Angle) || opts.Angle < msxtMinAngle || opts.Angle > msxtMaxAngle {
		return msxtNormalizedOpts{}, fmt.Errorf("gen mesh sextant: angle must be in [0, 60], got %v", opts.Angle)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		switch preset {
		case "octant":
			finish = "ebony"
		case "modern":
			finish = "black"
		case "steampunk":
			finish = "aged"
		default:
			finish = "brass"
		}
	}
	switch finish {
	case "brass", "aged", "ebony", "black", "gold":
	default:
		return msxtNormalizedOpts{}, fmt.Errorf("gen mesh sextant: unsupported finish %q", opts.Finish)
	}

	return msxtNormalizedOpts{
		preset: preset,
		finish: finish,
		scale:  opts.Scale,
		angle:  opts.Angle,
		shades: opts.Shades,
		seed:   opts.Seed,
	}, nil
}

// msxtBuckets groups submeshes by material slot.
type msxtBuckets struct {
	frame      *msxtSubmesh
	arc        *msxtSubmesh
	mirror     *msxtSubmesh
	shadeRed   *msxtSubmesh
	shadeGreen *msxtSubmesh
	optics     *msxtSubmesh
	wood       *msxtSubmesh
	velvet     *msxtSubmesh
	glow       *msxtSubmesh
}

func msxtNewBuckets() *msxtBuckets {
	return &msxtBuckets{
		frame:      &msxtSubmesh{},
		arc:        &msxtSubmesh{},
		mirror:     &msxtSubmesh{},
		shadeRed:   &msxtSubmesh{},
		shadeGreen: &msxtSubmesh{},
		optics:     &msxtSubmesh{},
		wood:       &msxtSubmesh{},
		velvet:     &msxtSubmesh{},
		glow:       &msxtSubmesh{},
	}
}

func (b *msxtBuckets) all() []*msxtSubmesh {
	return []*msxtSubmesh{
		b.frame, b.arc, b.mirror, b.shadeRed, b.shadeGreen,
		b.optics, b.wood, b.velvet, b.glow,
	}
}

func msxtBuild(opts msxtOptions) (*scenemodel.Built, msxtReport, error) {
	cfg, err := msxtNormalizeOptions(opts)
	if err != nil {
		return nil, msxtReport{}, err
	}

	b := msxtNewBuckets()
	rng := msxtNewRNG(cfg.seed)

	switch cfg.preset {
	case "brass":
		msxtBuildInstrument(b, cfg, rng, msxtIdentityXform(), false)
	case "octant":
		msxtBuildInstrument(b, cfg, rng, msxtIdentityXform(), false)
	case "steampunk":
		msxtBuildInstrument(b, cfg, rng, msxtIdentityXform(), false)
	case "modern":
		msxtBuildInstrument(b, cfg, rng, msxtIdentityXform(), false)
	case "cased":
		msxtBuildCased(b, cfg, rng)
	case "stand":
		msxtBuildStand(b, cfg, rng)
	}

	// Scale uniformly and ground cleanly on y = 0.
	msxtScaleAndGround(b, cfg.scale)

	matEntries := msxtMaterials(cfg, b)
	parts := make([]scenemodel.Part, 0, len(matEntries))
	matNames := make([]string, 0, len(matEntries))
	for _, entry := range matEntries {
		if len(entry.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: entry.mesh.positions,
				Normals:   entry.mesh.normals,
				UVs:       entry.mesh.uvs,
				Indices:   authorwinding.FaceOutward(entry.mesh.positions, entry.mesh.normals, entry.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   entry.mat,
		})
		matNames = append(matNames, entry.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sextant")
	if err := root.AddChild(node); err != nil {
		return nil, msxtReport{}, fmt.Errorf("gen mesh sextant: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sextant": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sextant",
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

	rep := msxtReport{
		Preset:    cfg.preset,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		Angle:     cfg.angle,
		Shades:    cfg.shades,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msxtCleanVec3(bMin),
		BoundsMax: msxtCleanVec3(bMax),
	}
	return built, rep, nil
}

func msxtWriteGLB(outPath string, opts msxtOptions) (msxtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msxtReport{}, fmt.Errorf("gen mesh sextant: output path is required")
	}

	built, rep, err := msxtBuild(opts)
	if err != nil {
		return msxtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msxtReport{}, fmt.Errorf("gen mesh sextant: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msxtReport{}, fmt.Errorf("gen mesh sextant: mkdir: %w", err)
	}
	if err := msxtWriteFileAtomic(outPath, glbBytes); err != nil {
		return msxtReport{}, fmt.Errorf("gen mesh sextant: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type msxtMatEntry struct {
	mesh *msxtSubmesh
	mat  scenemodel.Material
}

func msxtMaterials(cfg msxtNormalizedOpts, b *msxtBuckets) []msxtMatEntry {
	// Frame finish palette.
	var frameColor math3d.Vec4
	var frameRough, frameMetal float32
	switch cfg.finish {
	case "aged":
		frameColor = msxtHexVec4(0x7c6131)
		frameRough = 0.44
		frameMetal = 0.82
	case "ebony":
		frameColor = msxtHexVec4(0x1f1916)
		frameRough = 0.48
		frameMetal = 0.08
	case "black":
		frameColor = msxtHexVec4(0x1e2126)
		frameRough = 0.36
		frameMetal = 0.78
	case "gold":
		frameColor = msxtHexVec4(0xdcb448)
		frameRough = 0.22
		frameMetal = 0.96
	default: // brass
		frameColor = msxtHexVec4(0xc59b43)
		frameRough = 0.28
		frameMetal = 0.90
	}

	// Graduated arc material: warm ivory for octant, silver for others.
	arcColor := msxtHexVec4(0xdce0e5)
	arcRough := float32(0.24)
	arcMetal := float32(0.86)
	if cfg.preset == "octant" {
		arcColor = msxtHexVec4(0xebe2cc)
		arcRough = 0.38
		arcMetal = 0.04
	}

	// Sighting optics / brass fittings material.
	opticsColor := msxtHexVec4(0xd2a94c)
	opticsRough := float32(0.24)
	opticsMetal := float32(0.92)
	switch cfg.finish {
	case "aged":
		opticsColor = msxtHexVec4(0x9a7a3c)
		opticsRough = 0.34
	case "black":
		opticsColor = msxtHexVec4(0x2c3037)
		opticsRough = 0.30
		opticsMetal = 0.84
	case "gold":
		opticsColor = msxtHexVec4(0xe5c158)
		opticsRough = 0.18
		opticsMetal = 0.96
	}

	// Hardwood handle / case / stand material.
	woodColor := msxtHexVec4(0x522818)
	woodRough := float32(0.46)
	if cfg.preset == "octant" || cfg.finish == "ebony" {
		woodColor = msxtHexVec4(0x221a16)
		woodRough = 0.42
	} else if cfg.preset == "modern" || cfg.finish == "black" {
		woodColor = msxtHexVec4(0x25282d)
		woodRough = 0.62
	}

	// Sun-filter red glass shade.
	redShadeMat := scenemodel.Material{
		Name:      "sextant_shade_red",
		BaseColor: msxtHexVec4Alpha(0xa81822, 0.85),
		Roughness: 0.08,
		Metallic:  0.08,
	}
	if cfg.preset == "steampunk" {
		redShadeMat.BaseColor = msxtHexVec4Alpha(0xc61a2c, 0.90)
		redShadeMat.Emissive = math3d.Vec3{X: 0.35, Y: 0.03, Z: 0.05}
	}

	// Sun-filter green glass shade.
	greenShadeMat := scenemodel.Material{
		Name:      "sextant_shade_green",
		BaseColor: msxtHexVec4Alpha(0x187c44, 0.85),
		Roughness: 0.08,
		Metallic:  0.08,
	}

	// Illuminated micrometer / ruby accent.
	glowMat := scenemodel.Material{
		Name:      "sextant_glow",
		BaseColor: msxtHexVec4(0x40e0b8),
		Roughness: 0.20,
		Metallic:  0.10,
		Emissive:  math3d.Vec3{X: 0.20, Y: 0.95, Z: 0.72},
	}
	if cfg.preset == "steampunk" {
		glowMat.BaseColor = msxtHexVec4(0xe02838)
		glowMat.Emissive = math3d.Vec3{X: 0.95, Y: 0.14, Z: 0.18}
	}

	return []msxtMatEntry{
		{
			mesh: b.frame,
			mat: scenemodel.Material{
				Name:      "sextant_frame",
				BaseColor: frameColor,
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			mesh: b.arc,
			mat: scenemodel.Material{
				Name:      "sextant_arc",
				BaseColor: arcColor,
				Roughness: arcRough,
				Metallic:  arcMetal,
			},
		},
		{
			mesh: b.mirror,
			mat: scenemodel.Material{
				Name:      "sextant_mirror",
				BaseColor: msxtHexVec4(0xeef2f6),
				Roughness: 0.04,
				Metallic:  0.98,
			},
		},
		{
			mesh: b.shadeRed,
			mat:  redShadeMat,
		},
		{
			mesh: b.shadeGreen,
			mat:  greenShadeMat,
		},
		{
			mesh: b.optics,
			mat: scenemodel.Material{
				Name:      "sextant_optics",
				BaseColor: opticsColor,
				Roughness: opticsRough,
				Metallic:  opticsMetal,
			},
		},
		{
			mesh: b.wood,
			mat: scenemodel.Material{
				Name:      "sextant_wood",
				BaseColor: woodColor,
				Roughness: woodRough,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.velvet,
			mat: scenemodel.Material{
				Name:      "sextant_velvet",
				BaseColor: msxtHexVec4(0x1c2f4a),
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.glow,
			mat:  glowMat,
		},
	}
}

// ---------------------------------------------------------------------------
// Core Sextant / Octant Instrument Builder
// ---------------------------------------------------------------------------

// msxtBuildInstrument constructs the sextant/octant in local coordinates:
//   - Pivot hub at (0, 0, 0)
//   - Arc limb fans along +Z from -halfArc to +halfArc in the XZ plane
//   - Optical instruments sit on +Y; handle & resting feet sit on -Y
//
// Every vertex is transformed by xf. If omitFeet is true (e.g. stand mount),
// the three resting feet are shortened into decorative bosses.
func msxtBuildInstrument(b *msxtBuckets, cfg msxtNormalizedOpts, rng *msxtRNG, xf msxtXform, omitFeet bool) {
	isOctant := cfg.preset == "octant"
	isSteampunk := cfg.preset == "steampunk"
	isModern := cfg.preset == "modern"

	// Core geometric dimensions (meters at scale 1.0).
	arcR := 0.205
	halfArcDeg := 30.0 // 60-degree sextant limb
	frameThick := 0.0085
	limbWidth := 0.024
	if isOctant {
		arcR = 0.270
		halfArcDeg = 22.5 // 45-degree octant limb
		frameThick = 0.011
		limbWidth = 0.030
	} else if isModern {
		arcR = 0.195
		frameThick = 0.0095
		limbWidth = 0.026
	}

	halfArc := halfArcDeg * math.Pi / 180.0
	limbSpan := (halfArcDeg + 4.5) * math.Pi / 180.0
	arcInnerR := arcR - limbWidth*0.5
	arcOuterR := arcR + limbWidth*0.5

	// 1. Pivot hub boss at (0, 0, 0).
	msxtAddCylinderX(b.frame, xf, 0, 0, 0, 0.022, 0.024, frameThick*1.6, 20)
	msxtAddCylinderX(b.optics, xf, 0, frameThick*0.95, 0, 0.015, 0.016, 0.007, 18)

	// 2. Main A-frame radial legs from pivot to outer arc corners.
	legW := 0.013
	if isOctant {
		legW = 0.017
	}
	for _, sign := range []float64{-1, 1} {
		ang := sign * (halfArc + 0.04)
		x1 := arcR * math.Sin(ang)
		z1 := arcR * math.Cos(ang)
		msxtAddStrutXZ(b.frame, xf, 0, 0, x1, z1, 0, legW, frameThick)
		// Decorative end-cap rivet at arc junction.
		msxtAddCylinderX(b.optics, xf, x1, frameThick*0.52, z1, 0.0055, 0.0055, 0.004, 12)
	}

	// 3. Curved outer arc limb (main brass/ebony/aluminum body).
	arcSegs := 32
	msxtAddArcBandX(b.frame, xf, arcInnerR, arcOuterR, -limbSpan, limbSpan, -frameThick*0.5, frameThick*0.5, arcSegs)
	// Underside stiffening flange along arc.
	msxtAddArcBandX(b.frame, xf, arcInnerR+0.003, arcInnerR+0.008, -limbSpan*0.96, limbSpan*0.96, -frameThick*1.15, -frameThick*0.5, arcSegs)

	// 4. Internal A-frame lattice struts.
	if isOctant {
		// Octant: classic twin curved ebony cross-braces + central vertical bar + ivory nameplate.
		msxtAddArcBandX(b.frame, xf, arcR*0.44, arcR*0.51, -halfArc*0.98, halfArc*0.98, -frameThick*0.45, frameThick*0.45, 20)
		msxtAddArcBandX(b.frame, xf, arcR*0.74, arcR*0.80, -halfArc*0.98, halfArc*0.98, -frameThick*0.45, frameThick*0.45, 22)
		msxtAddStrutXZ(b.frame, xf, 0, arcR*0.47, 0, arcR*0.98, 0, 0.013, frameThick*0.9)
		// Inlaid ivory maker's plaque on the middle cross-brace.
		msxtAddArcBandX(b.arc, xf, arcR*0.455, arcR*0.495, -halfArc*0.42, halfArc*0.42, frameThick*0.45, frameThick*0.58, 12)
	} else if isModern {
		// Modern: CNC-machined triangular truss with central rib and curved inner ring.
		msxtAddArcBandX(b.frame, xf, arcR*0.50, arcR*0.55, -halfArc*0.98, halfArc*0.98, -frameThick*0.5, frameThick*0.5, 24)
		msxtAddStrutXZ(b.frame, xf, 0, 0, 0, arcInnerR+0.004, 0, 0.011, frameThick)
		msxtAddStrutXZ(b.frame, xf, 0, arcR*0.52, -arcR*0.96*math.Sin(halfArc*0.55), arcR*0.96*math.Cos(halfArc*0.55), 0, 0.009, frameThick*0.85)
		msxtAddStrutXZ(b.frame, xf, 0, arcR*0.52, arcR*0.96*math.Sin(halfArc*0.55), arcR*0.96*math.Cos(halfArc*0.55), 0, 0.009, frameThick*0.85)
	} else {
		// Classic brass / cased / stand / steampunk: classic A-frame lattice with curved cross-ribs and diagonal struts.
		rMid1 := arcR * 0.48
		rMid2 := arcR * 0.76
		msxtAddArcBandX(b.frame, xf, rMid1-0.005, rMid1+0.005, -halfArc*0.98, halfArc*0.98, -frameThick*0.45, frameThick*0.45, 22)
		msxtAddArcBandX(b.frame, xf, rMid2-0.0045, rMid2+0.0045, -halfArc*0.98, halfArc*0.98, -frameThick*0.45, frameThick*0.45, 24)
		// Center spine strut.
		msxtAddStrutXZ(b.frame, xf, 0, 0, 0, arcInnerR+0.003, 0, 0.0095, frameThick*0.9)
		// Diagonal lattice struts forming triangular trusses.
		lx1, lz1 := rMid1*math.Sin(-halfArc), rMid1*math.Cos(-halfArc)
		rx1, rz1 := rMid1*math.Sin(halfArc), rMid1*math.Cos(halfArc)
		lx2, lz2 := rMid2*math.Sin(-halfArc*0.5), rMid2*math.Cos(-halfArc*0.5)
		rx2, rz2 := rMid2*math.Sin(halfArc*0.5), rMid2*math.Cos(halfArc*0.5)
		msxtAddStrutXZ(b.frame, xf, 0, rMid1, lx2, lz2, 0, 0.0075, frameThick*0.85)
		msxtAddStrutXZ(b.frame, xf, 0, rMid1, rx2, rz2, 0, 0.0075, frameThick*0.85)
		msxtAddStrutXZ(b.frame, xf, lx1, lz1, 0, rMid2, 0, 0.007, frameThick*0.8)
		msxtAddStrutXZ(b.frame, xf, rx1, rz1, 0, rMid2, 0, 0.007, frameThick*0.8)
		msxtAddStrutXZ(b.frame, xf, lx2, lz2, arcR*math.Sin(-halfArc*0.5), arcR*math.Cos(-halfArc*0.5), 0, 0.0075, frameThick*0.85)
		msxtAddStrutXZ(b.frame, xf, rx2, rz2, arcR*math.Sin(halfArc*0.5), arcR*math.Cos(halfArc*0.5), 0, 0.0075, frameThick*0.85)
	}

	// 5. Graduated silver / ivory degree scale inlaid on the arc limb.
	scaleIn := arcR - limbWidth*0.30
	scaleOut := arcR + limbWidth*0.30
	scaleY0 := frameThick * 0.5
	scaleY1 := frameThick*0.5 + 0.0018
	msxtAddArcBandX(b.arc, xf, scaleIn, scaleOut, -halfArc, halfArc, scaleY0, scaleY1, arcSegs)

	// Degree graduation tick marks along the arc (every 5 degrees, taller every 10 degrees).
	tickSteps := 12 // 0..60 in 5-degree increments
	for i := 0; i <= tickSteps; i++ {
		frac := float64(i) / float64(tickSteps)
		ang := -halfArc + frac*(2*halfArc)
		major := i%2 == 0
		tLen := limbWidth * 0.22
		tW := 0.0012
		if major {
			tLen = limbWidth * 0.36
			tW = 0.0018
		}
		r0 := scaleOut - tLen
		r1 := scaleOut - 0.001
		msxtAddStrutXZ(b.frame, xf,
			r0*math.Sin(ang), r0*math.Cos(ang),
			r1*math.Sin(ang), r1*math.Cos(ang),
			scaleY1+0.0005, tW, 0.0010)
	}

	// Steampunk dual toothed gear arcs + clockwork cogs.
	if isSteampunk {
		gearPhase := rng.Range(0, 0.4)
		// Outer brass gear teeth along the arc limb.
		msxtAddGearArcX(b.optics, xf, arcOuterR-0.001, arcOuterR+0.007, -limbSpan*0.95, limbSpan*0.95, -frameThick*0.35, frameThick*0.35, 28)
		// Inner brass gear teeth along the mid cross-brace.
		msxtAddGearArcX(b.optics, xf, arcR*0.48-0.010, arcR*0.48-0.003, -halfArc*0.88, halfArc*0.88, -frameThick*0.30, frameThick*0.30, 18)
		// Interlocking clockwork cogwheels near pivot and truss junctions.
		msxtAddCogWheelX(b.optics, xf, -0.028, frameThick*0.65, 0.058, 0.017, 0.005, 12, gearPhase)
		msxtAddCogWheelX(b.optics, xf, 0.030, frameThick*0.65, 0.064, 0.015, 0.005, 10, -gearPhase*1.2)
		msxtAddCogWheelX(b.optics, xf, 0.0, frameThick*0.65, arcR*0.62, 0.014, 0.0045, 10, gearPhase*0.7)
		// Ruby jewel bearings at cog centers.
		msxtAddCylinderX(b.glow, xf, -0.028, frameThick*0.95, 0.058, 0.0038, 0.0038, 0.0025, 10)
		msxtAddCylinderX(b.glow, xf, 0.030, frameThick*0.95, 0.064, 0.0035, 0.0035, 0.0025, 10)
		msxtAddCylinderX(b.glow, xf, 0.0, frameThick*0.95, arcR*0.62, 0.0032, 0.0032, 0.0025, 10)
	}

	// 6. Pivoted Index Arm + Vernier Window + Micrometer Drum.
	armFrac := cfg.angle / 60.0
	armAng := -halfArc + armFrac*(2*halfArc)
	armDirX := math.Sin(armAng)
	armDirZ := math.Cos(armAng)
	armPerpX := math.Cos(armAng)
	armPerpZ := -math.Sin(armAng)

	armY := frameThick*0.5 + 0.0065
	armLen := arcOuterR + 0.014
	// Tapered index bar (two segments: wide upper bar + narrower lower tip).
	msxtAddStrutXZ(b.frame, xf, 0, 0, armDirX*arcR*0.55, armDirZ*arcR*0.55, armY, 0.016, 0.0048)
	msxtAddStrutXZ(b.frame, xf, armDirX*arcR*0.52, armDirZ*arcR*0.52, armDirX*armLen, armDirZ*armLen, armY, 0.012, 0.0044)

	// Vernier reading head & clamp carriage at radius arcR.
	vx := armDirX * arcR
	vz := armDirZ * arcR
	msxtAddOrientedBoxX(b.frame, xf, vx, armY+0.001, vz, 0.030, 0.007, 0.024, armAng)
	// Silver/ivory vernier scale plate inside reading window.
	msxtAddOrientedBoxX(b.arc, xf, armDirX*(arcR-0.003), armY+0.0042, armDirZ*(arcR-0.003), 0.020, 0.0018, 0.010, armAng)

	// Micrometer drum + tangent screw extending tangentially from the index arm head.
	drumCX := armDirX*(arcOuterR+0.009) + armPerpX*0.014
	drumCZ := armDirZ*(arcOuterR+0.009) + armPerpZ*0.014
	drumAxisX, drumAxisZ := armPerpX, armPerpZ
	msxtAddCylinderAlongX(b.optics, xf,
		drumCX-drumAxisX*0.018, armY+0.002, drumCZ-drumAxisZ*0.018,
		drumCX+drumAxisX*0.016, armY+0.002, drumCZ+drumAxisZ*0.016,
		0.0085, 0.0085, 16)
	// Knurled thumb-wheel end of micrometer drum.
	msxtAddCylinderAlongX(b.optics, xf,
		drumCX+drumAxisX*0.016, armY+0.002, drumCZ+drumAxisZ*0.016,
		drumCX+drumAxisX*0.025, armY+0.002, drumCZ+drumAxisZ*0.025,
		0.0105, 0.0095, 16)
	// Illuminated micrometer collar on modern style.
	if isModern {
		msxtAddCylinderAlongX(b.glow, xf,
			drumCX-drumAxisX*0.003, armY+0.002, drumCZ-drumAxisZ*0.003,
			drumCX+drumAxisX*0.005, armY+0.002, drumCZ+drumAxisZ*0.005,
			0.0092, 0.0092, 16)
	}
	// Quick-release pinch levers behind the micrometer carriage.
	msxtAddOrientedBoxX(b.optics, xf,
		armDirX*(arcOuterR+0.015)-armPerpX*0.012, armY+0.003, armDirZ*(arcOuterR+0.015)-armPerpZ*0.012,
		0.014, 0.004, 0.018, armAng)

	// Steampunk magnifying vernier loupe on a hinged arm over the scale.
	if isSteampunk {
		lx := armDirX*(arcR-0.024) - armPerpX*0.018
		lz := armDirZ*(arcR-0.024) - armPerpZ*0.018
		msxtAddCylinderX(b.optics, xf, lx, armY+0.016, lz, 0.013, 0.013, 0.004, 16)
		msxtAddCylinderX(b.mirror, xf, lx, armY+0.016, lz, 0.010, 0.010, 0.002, 16)
		msxtAddStrutXZ(b.optics, xf, armDirX*(arcR-0.018), armDirZ*(arcR-0.018), lx, lz, armY+0.010, 0.0035, 0.0035)
	}

	// 7. Index Mirror mounted vertically on the pivot, rotating with the index arm.
	imY := armY + 0.020
	imW := 0.032
	imH := 0.028
	if isOctant {
		imW = 0.036
		imH = 0.032
	}
	// Brass mirror housing backing + side clips.
	msxtAddOrientedBoxX(b.frame, xf, -armDirX*0.002, imY, -armDirZ*0.002, imW, imH, 0.005, armAng)
	// Reflective silvered mirror surface facing forward.
	msxtAddOrientedBoxX(b.mirror, xf, armDirX*0.0012, imY, armDirZ*0.0012, imW-0.004, imH-0.004, 0.0018, armAng)
	// Rear adjustment thumbscrew on index mirror housing.
	msxtAddCylinderAlongX(b.optics, xf,
		-armDirX*0.004, imY, -armDirZ*0.004,
		-armDirX*0.014, imY, -armDirZ*0.014,
		0.0038, 0.0045, 12)

	// 8. Horizon Mirror mounted on the left radial arm.
	hmR := arcR * 0.40
	hmAng := -halfArc * 0.96
	hmX := hmR * math.Sin(hmAng)
	hmZ := hmR * math.Cos(hmAng)
	hmYaw := -halfArc * 0.55
	hmY := frameThick*0.5 + 0.022
	// Mounting post & base flange.
	msxtAddCylinderX(b.frame, xf, hmX, frameThick*0.5+0.005, hmZ, 0.008, 0.010, 0.010, 14)
	if isModern {
		// Modern circular horizon mirror housing.
		msxtAddCylinderAlongX(b.frame, xf,
			hmX-math.Sin(hmYaw)*0.004, hmY, hmZ-math.Cos(hmYaw)*0.004,
			hmX+math.Sin(hmYaw)*0.004, hmY, hmZ+math.Cos(hmYaw)*0.004,
			0.017, 0.017, 18)
		msxtAddCylinderAlongX(b.mirror, xf,
			hmX+math.Sin(hmYaw)*0.0035, hmY, hmZ+math.Cos(hmYaw)*0.0035,
			hmX+math.Sin(hmYaw)*0.0055, hmY, hmZ+math.Cos(hmYaw)*0.0055,
			0.014, 0.014, 18)
	} else {
		// Classic rectangular split horizon mirror housing.
		msxtAddOrientedBoxX(b.frame, xf, hmX, hmY, hmZ, 0.026, 0.026, 0.005, hmYaw)
		msxtAddOrientedBoxX(b.mirror, xf,
			hmX+math.Sin(hmYaw)*0.003, hmY, hmZ+math.Cos(hmYaw)*0.003,
			0.012, 0.021, 0.0018, hmYaw)
		// Half-clear sighting aperture frame side.
		msxtAddOrientedBoxX(b.optics, xf,
			hmX-math.Cos(hmYaw)*0.006+math.Sin(hmYaw)*0.0025, hmY, hmZ+math.Sin(hmYaw)*0.006+math.Cos(hmYaw)*0.0025,
			0.009, 0.020, 0.0012, hmYaw)
	}

	// 9. Hinged Colored Sun-Filter Shades (index shades + horizon shades).
	if cfg.shades {
		// Index shades: 3 hinged filter frames between index mirror and horizon mirror.
		for i := 0; i < 3; i++ {
			t := 0.24 + float64(i)*0.16
			sx := hmX * t
			sz := hmZ * t
			jitter := rng.Range(-0.08, 0.08)
			shadeYaw := hmYaw + 0.12*float64(i-1) + jitter
			shadeY := frameThick*0.5 + 0.020
			// Hinge post on frame.
			msxtAddCylinderX(b.optics, xf, sx, frameThick*0.5+0.004, sz, 0.0032, 0.0038, 0.008, 10)
			// Brass filter frame border (4 bars around glass or circular bezel for modern/steampunk).
			glassBucket := b.shadeRed
			if i%2 == 1 {
				glassBucket = b.shadeGreen
			}
			if isSteampunk {
				// Steampunk ruby filter lenses in ornate round brass bezels.
				glassBucket = b.shadeRed
				msxtAddCylinderAlongX(b.optics, xf,
					sx-math.Sin(shadeYaw)*0.0025, shadeY, sz-math.Cos(shadeYaw)*0.0025,
					sx+math.Sin(shadeYaw)*0.0025, shadeY, sz+math.Cos(shadeYaw)*0.0025,
					0.012, 0.012, 14)
				msxtAddCylinderAlongX(glassBucket, xf,
					sx-math.Sin(shadeYaw)*0.0015, shadeY, sz-math.Cos(shadeYaw)*0.0015,
					sx+math.Sin(shadeYaw)*0.0015, shadeY, sz+math.Cos(shadeYaw)*0.0015,
					0.0095, 0.0095, 14)
			} else if isModern {
				msxtAddCylinderAlongX(b.frame, xf,
					sx-math.Sin(shadeYaw)*0.0022, shadeY, sz-math.Cos(shadeYaw)*0.0022,
					sx+math.Sin(shadeYaw)*0.0022, shadeY, sz+math.Cos(shadeYaw)*0.0022,
					0.0115, 0.0115, 14)
				msxtAddCylinderAlongX(glassBucket, xf,
					sx-math.Sin(shadeYaw)*0.0012, shadeY, sz-math.Cos(shadeYaw)*0.0012,
					sx+math.Sin(shadeYaw)*0.0012, shadeY, sz+math.Cos(shadeYaw)*0.0012,
					0.009, 0.009, 14)
			} else {
				msxtAddOrientedBoxX(b.optics, xf, sx, shadeY, sz, 0.020, 0.018, 0.0032, shadeYaw)
				msxtAddOrientedBoxX(glassBucket, xf, sx, shadeY, sz, 0.015, 0.013, 0.0040, shadeYaw)
			}
		}

		// Horizon shades: 2 smaller hinged filters just ahead of the horizon mirror.
		for i := 0; i < 2; i++ {
			off := 0.022 + float64(i)*0.014
			hx := hmX + math.Sin(hmAng)*off
			hz := hmZ + math.Cos(hmAng)*off
			hYaw := hmYaw + rng.Range(-0.06, 0.06)
			hY := frameThick*0.5 + 0.018
			msxtAddCylinderX(b.optics, xf, hx, frameThick*0.5+0.0035, hz, 0.0028, 0.0032, 0.007, 10)
			glassBucket := b.shadeGreen
			if i == 1 || isSteampunk {
				glassBucket = b.shadeRed
			}
			msxtAddOrientedBoxX(b.optics, xf, hx, hY, hz, 0.016, 0.015, 0.0028, hYaw)
			msxtAddOrientedBoxX(glassBucket, xf, hx, hY, hz, 0.012, 0.011, 0.0036, hYaw)
		}
	}

	// 10. Brass Sighting Telescope mounted on the right radial arm, aimed toward the horizon mirror.
	telR := arcR * 0.44
	telAng := halfArc * 0.96
	telX := telR * math.Sin(telAng)
	telZ := telR * math.Cos(telAng)
	telY := frameThick*0.5 + 0.024

	// Aim vector from telescope collar toward horizon mirror.
	dx, dz := hmX-telX, hmZ-telZ
	dLen := math.Hypot(dx, dz)
	dirX, dirZ := dx/dLen, dz/dLen

	// Rising telescope collar bracket on right arm.
	msxtAddCylinderX(b.frame, xf, telX, frameThick*0.5+0.009, telZ, 0.006, 0.009, 0.018, 14)
	msxtAddCylinderAlongX(b.frame, xf,
		telX-dirX*0.009, telY, telZ-dirZ*0.009,
		telX+dirX*0.009, telY, telZ+dirZ*0.009,
		0.0155, 0.0155, 18)

	// Main telescope barrel, objective hood, and drawtube eyepiece.
	barrelFwd := 0.052
	barrelBack := 0.058
	objR := 0.0135
	if isOctant {
		barrelFwd = 0.036
		barrelBack = 0.042
		objR = 0.0105
	} else if isModern {
		barrelFwd = 0.056
		barrelBack = 0.050
		objR = 0.0175
	}
	// Forward barrel toward horizon mirror.
	msxtAddCylinderAlongX(b.optics, xf,
		telX, telY, telZ,
		telX+dirX*barrelFwd, telY, telZ+dirZ*barrelFwd,
		0.013, objR, 18)
	// Objective lens hood flange + glass objective lens.
	msxtAddCylinderAlongX(b.frame, xf,
		telX+dirX*(barrelFwd-0.004), telY, telZ+dirZ*(barrelFwd-0.004),
		telX+dirX*(barrelFwd+0.006), telY, telZ+dirZ*(barrelFwd+0.006),
		objR+0.0022, objR+0.0026, 18)
	msxtAddCylinderAlongX(b.mirror, xf,
		telX+dirX*(barrelFwd+0.002), telY, telZ+dirZ*(barrelFwd+0.002),
		telX+dirX*(barrelFwd+0.0045), telY, telZ+dirZ*(barrelFwd+0.0045),
		objR-0.001, objR-0.001, 16)
	// Rear barrel + narrower focusing drawtube + flared eyepiece cup.
	msxtAddCylinderAlongX(b.optics, xf,
		telX, telY, telZ,
		telX-dirX*(barrelBack*0.58), telY, telZ-dirZ*(barrelBack*0.58),
		0.013, 0.0105, 18)
	msxtAddCylinderAlongX(b.optics, xf,
		telX-dirX*(barrelBack*0.56), telY, telZ-dirZ*(barrelBack*0.56),
		telX-dirX*barrelBack, telY, telZ-dirZ*barrelBack,
		0.0088, 0.0082, 16)
	// Eyepiece cup & ocular glass.
	msxtAddCylinderAlongX(b.frame, xf,
		telX-dirX*barrelBack, telY, telZ-dirZ*barrelBack,
		telX-dirX*(barrelBack+0.010), telY, telZ-dirZ*(barrelBack+0.010),
		0.0092, 0.0115, 16)
	msxtAddCylinderAlongX(b.mirror, xf,
		telX-dirX*(barrelBack+0.006), telY, telZ-dirZ*(barrelBack+0.006),
		telX-dirX*(barrelBack+0.0085), telY, telZ-dirZ*(barrelBack+0.0085),
		0.0072, 0.0072, 14)

	// 11. Turned Hardwood Handle on the underside (-Y), mounted along the right/center truss.
	handleX := arcR * 0.16
	handleZ := arcR * 0.56
	handleY := -frameThick*0.5 - 0.022
	// Twin mounting posts from frame underside to handle ferrules.
	msxtAddCylinderX(b.frame, xf, handleX, -frameThick*0.5-0.011, handleZ-0.032, 0.0045, 0.0055, 0.022, 10)
	msxtAddCylinderX(b.frame, xf, handleX, -frameThick*0.5-0.011, handleZ+0.032, 0.0045, 0.0055, 0.022, 10)
	// Lathe-turned baluster grip along Z.
	handleProfile := [][2]float64{
		{-0.044, 0.007},
		{-0.038, 0.011},
		{-0.020, 0.0145},
		{0.000, 0.0155},
		{0.022, 0.0135},
		{0.038, 0.010},
		{0.044, 0.007},
	}
	msxtAddLatheAlongZX(b.wood, xf, handleX, handleY, handleZ, handleProfile, 16)
	// Brass end ferrules on handle.
	msxtAddCylinderAlongX(b.optics, xf,
		handleX, handleY, handleZ-0.048,
		handleX, handleY, handleZ-0.041,
		0.008, 0.0085, 12)
	msxtAddCylinderAlongX(b.optics, xf,
		handleX, handleY, handleZ+0.041,
		handleX, handleY, handleZ+0.048,
		0.0085, 0.008, 12)

	// 12. Three turned resting feet on the underside (-Y) clearing the handle.
	footH := 0.042
	if omitFeet {
		footH = 0.010
	}
	footPositions := [][2]float64{
		{0, 0},
		{arcR * 0.94 * math.Sin(-halfArc), arcR * 0.94 * math.Cos(-halfArc)},
		{arcR * 0.94 * math.Sin(halfArc), arcR * 0.94 * math.Cos(halfArc)},
	}
	for _, fp := range footPositions {
		msxtAddCylinderX(b.frame, xf, fp[0], -frameThick*0.5-footH*0.5, fp[1], 0.0045, 0.0075, footH, 12)
		msxtAddSphereX(b.optics, xf, fp[0], -frameThick*0.5-footH, fp[1], 0.0050, 10, 6)
	}
}

// ---------------------------------------------------------------------------
// Preset: cased (Mahogany Navigator's Box + Velvet Lining + Spare Eyepiece)
// ---------------------------------------------------------------------------

func msxtBuildCased(b *msxtBuckets, cfg msxtNormalizedOpts, rng *msxtRNG) {
	boxW := 0.300
	boxD := 0.290
	baseH := 0.082
	wallT := 0.014
	floorT := 0.012
	velvetY := floorT + 0.010

	id := msxtIdentityXform()

	// Box base: floor + 4 beveled mahogany walls.
	msxtAddBoxX(b.wood, id, 0, floorT*0.5, 0, boxW, floorT, boxD)
	// Front & back walls.
	msxtAddBoxX(b.wood, id, 0, baseH*0.5, boxD*0.5-wallT*0.5, boxW, baseH, wallT)
	msxtAddBoxX(b.wood, id, 0, baseH*0.5, -boxD*0.5+wallT*0.5, boxW, baseH, wallT)
	// Left & right walls.
	msxtAddBoxX(b.wood, id, -boxW*0.5+wallT*0.5, baseH*0.5, 0, wallT, baseH, boxD-wallT*2)
	msxtAddBoxX(b.wood, id, boxW*0.5-wallT*0.5, baseH*0.5, 0, wallT, baseH, boxD-wallT*2)

	// Interior velvet cushion bed + side compartment divider.
	innerW := boxW - wallT*2 - 0.002
	innerD := boxD - wallT*2 - 0.002
	msxtAddBoxX(b.velvet, id, 0, floorT+0.005, 0, innerW, 0.010, innerD)
	// Velvet interior wall liners.
	msxtAddBoxX(b.velvet, id, 0, baseH*0.48, innerD*0.5-0.002, innerW, baseH*0.72, 0.004)
	msxtAddBoxX(b.velvet, id, 0, baseH*0.48, -innerD*0.5+0.002, innerW, baseH*0.72, 0.004)
	msxtAddBoxX(b.velvet, id, -innerW*0.5+0.002, baseH*0.48, 0, 0.004, baseH*0.72, innerD)
	msxtAddBoxX(b.velvet, id, innerW*0.5-0.002, baseH*0.48, 0, 0.004, baseH*0.72, innerD)
	// Contoured wooden divider separating the spare eyepiece recess on the right.
	divX := innerW*0.5 - 0.052
	msxtAddBoxX(b.wood, id, divX, velvetY+0.016, -0.020, 0.008, 0.032, innerD*0.72)

	// Brass corner reinforcement brackets & front lock escutcheon.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (boxW*0.5 - 0.009)
			cz := sz * (boxD*0.5 - 0.009)
			msxtAddBoxX(b.optics, id, cx, 0.012, cz, 0.022, 0.024, 0.022)
		}
	}
	// Front keyhole escutcheon & clasp.
	msxtAddBoxX(b.optics, id, 0, baseH*0.58, boxD*0.5+0.002, 0.038, 0.024, 0.004)
	msxtAddCylinderAlongX(b.frame, id, 0, baseH*0.58, boxD*0.5+0.003, 0, baseH*0.58, boxD*0.5+0.006, 0.004, 0.004, 10)

	// Hinged mahogany lid propped open at ~102 degrees along the back edge (-Z).
	hingeZ := -boxD * 0.5
	hingeY := baseH
	lidOpenRad := -(102.0 + rng.Range(-3.0, 3.0)) * math.Pi / 180.0
	lidXform := msxtTranslateXform(0, hingeY, hingeZ).mul(msxtRotXXform(lidOpenRad))
	lidH := 0.034
	// Lid top panel + 4 rim walls (built in lid-local space where hinge is at z=0, lid extends to +boxD).
	msxtAddBoxX(b.wood, lidXform, 0, lidH-0.006, boxD*0.5, boxW, 0.012, boxD)
	msxtAddBoxX(b.wood, lidXform, 0, lidH*0.5, boxD-wallT*0.5, boxW, lidH, wallT)
	msxtAddBoxX(b.wood, lidXform, 0, lidH*0.5, wallT*0.5, boxW, lidH, wallT)
	msxtAddBoxX(b.wood, lidXform, -boxW*0.5+wallT*0.5, lidH*0.5, boxD*0.5, wallT, lidH, boxD-wallT*2)
	msxtAddBoxX(b.wood, lidXform, boxW*0.5-wallT*0.5, lidH*0.5, boxD*0.5, wallT, lidH, boxD-wallT*2)
	// Velvet lining inside the lid.
	msxtAddBoxX(b.velvet, lidXform, 0, lidH-0.014, boxD*0.5, innerW-0.004, 0.006, innerD-0.004)
	// Brass nameplate inlaid on top exterior of the lid.
	msxtAddBoxX(b.optics, lidXform, 0, lidH+0.001, boxD*0.5, 0.072, 0.002, 0.028)

	// Twin brass barrel hinges on the back edge.
	for _, hx := range []float64{-boxW * 0.30, boxW * 0.30} {
		msxtAddCylinderAlongX(b.optics, id, hx-0.016, hingeY, hingeZ-0.003, hx+0.016, hingeY, hingeZ-0.003, 0.0045, 0.0045, 12)
	}
	// Brass lid-stay support strut on the left side.
	msxtAddStrut3D(b.optics, id,
		-boxW*0.5+wallT+0.004, baseH-0.010, -boxD*0.20,
		-boxW*0.5+wallT+0.004, baseH+0.095, -boxD*0.5-0.018,
		0.004, 0.003)

	// Spare brass eyepiece telescope tube nestled in the right velvet compartment.
	epX := innerW*0.5 - 0.026
	epY := velvetY + 0.014
	epZ := -0.025 + rng.Range(-0.006, 0.006)
	msxtAddCylinderAlongX(b.optics, id, epX, epY, epZ-0.055, epX, epY, epZ+0.045, 0.012, 0.010, 16)
	msxtAddCylinderAlongX(b.frame, id, epX, epY, epZ-0.062, epX, epY, epZ-0.052, 0.014, 0.014, 16)
	msxtAddCylinderAlongX(b.mirror, id, epX, epY, epZ-0.060, epX, epY, epZ-0.058, 0.011, 0.011, 14)
	msxtAddCylinderAlongX(b.frame, id, epX, epY, epZ+0.044, epX, epY, epZ+0.054, 0.009, 0.011, 14)

	// Small brass adjusting key beside the eyepiece.
	msxtAddCylinderAlongX(b.optics, id, epX, velvetY+0.005, 0.068, epX, velvetY+0.005, 0.108, 0.0025, 0.0025, 10)
	msxtAddCylinderX(b.optics, id, epX, velvetY+0.005, 0.110, 0.007, 0.007, 0.003, 12)

	// Place the sextant flat inside the velvet tray, slightly shifted left of the divider.
	sextantXform := msxtTranslateXform(-0.024, velvetY+0.048, -0.095)
	msxtBuildInstrument(b, cfg, rng, sextantXform, false)
}

// ---------------------------------------------------------------------------
// Preset: stand (Turned Mahogany Pedestal + Brass Cradle Holding Upright Sextant)
// ---------------------------------------------------------------------------

func msxtBuildStand(b *msxtBuckets, cfg msxtNormalizedOpts, rng *msxtRNG) {
	id := msxtIdentityXform()

	// Turned mahogany stepped circular pedestal base (lathe around Y).
	baseProfile := [][2]float64{
		{0.000, 0.095},
		{0.008, 0.095},
		{0.014, 0.088},
		{0.022, 0.082},
		{0.028, 0.072},
		{0.034, 0.068},
		{0.040, 0.052},
		{0.044, 0.046},
	}
	msxtAddLatheAlongYX(b.wood, id, 0, 0, 0, baseProfile, 28)
	// Brass inlay trim ring around pedestal plinth.
	msxtAddCylinderX(b.optics, id, 0, 0.029, 0, 0.074, 0.074, 0.004, 28)
	// Felt pad underneath base.
	msxtAddCylinderX(b.velvet, id, 0, 0.001, 0, 0.092, 0.092, 0.002, 24)

	// Central turned brass riser column + crossbar yoke.
	msxtAddCylinderX(b.optics, id, 0, 0.062, 0, 0.014, 0.018, 0.036, 18)
	msxtAddSphereX(b.optics, id, 0, 0.080, 0, 0.018, 16, 10)
	// Horizontal brass cradle crossbar supporting twin U-yoke arms.
	msxtAddCylinderAlongX(b.optics, id, -0.072, 0.082, 0, 0.072, 0.082, 0, 0.0075, 0.0075, 14)

	// Twin upright brass cradle forks gripping the sextant's lower arc limb.
	for _, sx := range []float64{-0.068, 0.068} {
		msxtAddCylinderX(b.optics, id, sx, 0.102, 0, 0.006, 0.0075, 0.040, 14)
		// U-shaped saddle forks.
		msxtAddBoxX(b.optics, id, sx, 0.123, 0, 0.014, 0.005, 0.024)
		msxtAddBoxX(b.optics, id, sx, 0.133, -0.010, 0.014, 0.018, 0.005)
		msxtAddBoxX(b.optics, id, sx, 0.133, 0.010, 0.014, 0.018, 0.005)
		// Velvet cushion pads inside the cradle saddles.
		msxtAddBoxX(b.velvet, id, sx, 0.127, 0, 0.012, 0.003, 0.015)
	}

	// Mount the sextant upright (~78 degrees, pivot up, arc resting inside the cradle saddles).
	tiltRad := 78.0 * math.Pi / 180.0
	// In local coords, arc is at z ≈ +0.205, pivot at z = 0.
	// Rotating by +tiltRad around X moves +Z downward (-Y) and +Y forward (+Z).
	// So pivot sits high at y ≈ 0.325 and arc sits right inside the saddles at y ≈ 0.126!
	sextantXform := msxtTranslateXform(0, 0.328, -0.022).mul(msxtRotXXform(tiltRad))
	msxtBuildInstrument(b, cfg, rng, sextantXform, true)
}

// ---------------------------------------------------------------------------
// 3D Transform & Submesh Primitives
// ---------------------------------------------------------------------------

type msxtXform struct {
	m [3][3]float64
	t [3]float64
}

func msxtIdentityXform() msxtXform {
	return msxtXform{
		m: [3][3]float64{
			{1, 0, 0},
			{0, 1, 0},
			{0, 0, 1},
		},
	}
}

func msxtTranslateXform(tx, ty, tz float64) msxtXform {
	xf := msxtIdentityXform()
	xf.t = [3]float64{tx, ty, tz}
	return xf
}

func msxtRotXXform(rad float64) msxtXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msxtXform{
		m: [3][3]float64{
			{1, 0, 0},
			{0, c, -s},
			{0, s, c},
		},
	}
}

func (a msxtXform) mul(b msxtXform) msxtXform {
	var out msxtXform
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			out.m[r][c] = a.m[r][0]*b.m[0][c] + a.m[r][1]*b.m[1][c] + a.m[r][2]*b.m[2][c]
		}
		out.t[r] = a.m[r][0]*b.t[0] + a.m[r][1]*b.t[1] + a.m[r][2]*b.t[2] + a.t[r]
	}
	return out
}

func (a msxtXform) point(x, y, z float64) (float64, float64, float64) {
	return a.m[0][0]*x + a.m[0][1]*y + a.m[0][2]*z + a.t[0],
		a.m[1][0]*x + a.m[1][1]*y + a.m[1][2]*z + a.t[1],
		a.m[2][0]*x + a.m[2][1]*y + a.m[2][2]*z + a.t[2]
}

func (a msxtXform) dir(x, y, z float64) (float64, float64, float64) {
	nx := a.m[0][0]*x + a.m[0][1]*y + a.m[0][2]*z
	ny := a.m[1][0]*x + a.m[1][1]*y + a.m[1][2]*z
	nz := a.m[2][0]*x + a.m[2][1]*y + a.m[2][2]*z
	return msxtNormalize3(nx, ny, nz)
}

type msxtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msxtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msxtSubmesh) addQuadX(xf msxtXform, p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	a0, a1, a2 := xf.point(p0[0], p0[1], p0[2])
	b0, b1, b2 := xf.point(p1[0], p1[1], p1[2])
	c0, c1, c2 := xf.point(p2[0], p2[1], p2[2])
	d0, d1, d2 := xf.point(p3[0], p3[1], p3[2])
	nx, ny, nz := msxtTriNormal(a0, a1, a2, b0, b1, b2, c0, c1, c2)
	i0 := s.addVertex(a0, a1, a2, nx, ny, nz, u0, v0)
	i1 := s.addVertex(b0, b1, b2, nx, ny, nz, u1, v0)
	i2 := s.addVertex(c0, c1, c2, nx, ny, nz, u1, v1)
	i3 := s.addVertex(d0, d1, d2, nx, ny, nz, u0, v1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func msxtAddBoxX(s *msxtSubmesh, xf msxtXform, cx, cy, cz, sx, sy, sz float64) {
	msxtAddOrientedBoxX(s, xf, cx, cy, cz, sx, sy, sz, 0)
}

// msxtAddOrientedBoxX adds a box centered at (cx, cy, cz) rotated around Y by yawRad.
func msxtAddOrientedBoxX(s *msxtSubmesh, xf msxtXform, cx, cy, cz, sx, sy, sz, yawRad float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yawRad), math.Sin(yawRad)
	pt := func(lx, ly, lz float64) [3]float64 {
		rx := lx*cyaw + lz*syaw
		rz := -lx*syaw + lz*cyaw
		return [3]float64{cx + rx, cy + ly, cz + rz}
	}

	v000 := pt(-hx, -hy, -hz)
	v100 := pt(hx, -hy, -hz)
	v110 := pt(hx, hy, -hz)
	v010 := pt(-hx, hy, -hz)
	v001 := pt(-hx, -hy, hz)
	v101 := pt(hx, -hy, hz)
	v111 := pt(hx, hy, hz)
	v011 := pt(-hx, hy, hz)

	// +Z front
	s.addQuadX(xf, v001, v101, v111, v011, 0, 0, 1, 1)
	// -Z back
	s.addQuadX(xf, v100, v000, v010, v110, 0, 0, 1, 1)
	// +X right
	s.addQuadX(xf, v101, v100, v110, v111, 0, 0, 1, 1)
	// -X left
	s.addQuadX(xf, v000, v001, v011, v010, 0, 0, 1, 1)
	// +Y top
	s.addQuadX(xf, v011, v111, v110, v010, 0, 0, 1, 1)
	// -Y bottom
	s.addQuadX(xf, v000, v100, v101, v001, 0, 0, 1, 1)
}

// msxtAddStrutXZ adds a horizontal rectangular bar from (x0, y, z0) to (x1, y, z1).
func msxtAddStrutXZ(s *msxtSubmesh, xf msxtXform, x0, z0, x1, z1, y, width, height float64) {
	dx, dz := x1-x0, z1-z0
	length := math.Hypot(dx, dz)
	if length < 1e-6 {
		return
	}
	yaw := math.Atan2(dx, dz)
	msxtAddOrientedBoxX(s, xf, (x0+x1)*0.5, y, (z0+z1)*0.5, width, height, length, yaw)
}

// msxtAddStrut3D adds a 3D rectangular bar between arbitrary points p0 and p1.
func msxtAddStrut3D(s *msxtSubmesh, xf msxtXform, x0, y0, z0, x1, y1, z1, width, height float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	fx, fy, fz := dx/length, dy/length, dz/length
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(fy) > 0.95 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	// Right = normalize(cross(up, fwd))
	rx, ry, rz := msxtNormalize3(upY*fz-upZ*fy, upZ*fx-upX*fz, upX*fy-upY*fx)
	// True up = cross(fwd, right)
	ux, uy, uz := fy*rz-fz*ry, fz*rx-fx*rz, fx*ry-fy*rx

	hw, hh := width*0.5, height*0.5
	pt := func(along, r, u float64) [3]float64 {
		return [3]float64{
			x0 + fx*along + rx*r + ux*u,
			y0 + fy*along + ry*r + uy*u,
			z0 + fz*along + rz*r + uz*u,
		}
	}

	a00 := pt(0, -hw, -hh)
	a10 := pt(0, hw, -hh)
	a11 := pt(0, hw, hh)
	a01 := pt(0, -hw, hh)
	b00 := pt(length, -hw, -hh)
	b10 := pt(length, hw, -hh)
	b11 := pt(length, hw, hh)
	b01 := pt(length, -hw, hh)

	s.addQuadX(xf, a01, a11, b11, b01, 0, 0, 1, 1)
	s.addQuadX(xf, a10, a00, b00, b10, 0, 0, 1, 1)
	s.addQuadX(xf, a10, b10, b11, a11, 0, 0, 1, 1)
	s.addQuadX(xf, b00, a00, a01, b01, 0, 0, 1, 1)
	s.addQuadX(xf, a00, a10, a11, a01, 0, 0, 1, 1)
	s.addQuadX(xf, b10, b00, b01, b11, 0, 0, 1, 1)
}

// msxtAddArcBandX adds a curved annular sector band in the XZ plane from rIn to rOut,
// spanning [a0, a1] (radians measured from +Z toward +X) and vertical extent [y0, y1].
func msxtAddArcBandX(s *msxtSubmesh, xf msxtXform, rIn, rOut, a0, a1, y0, y1 float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		t0 := a0 + u0*(a1-a0)
		t1 := a0 + u1*(a1-a0)
		s0, c0 := math.Sin(t0), math.Cos(t0)
		s1, c1 := math.Sin(t1), math.Cos(t1)

		in0B := [3]float64{rIn * s0, y0, rIn * c0}
		in0T := [3]float64{rIn * s0, y1, rIn * c0}
		out0B := [3]float64{rOut * s0, y0, rOut * c0}
		out0T := [3]float64{rOut * s0, y1, rOut * c0}

		in1B := [3]float64{rIn * s1, y0, rIn * c1}
		in1T := [3]float64{rIn * s1, y1, rIn * c1}
		out1B := [3]float64{rOut * s1, y0, rOut * c1}
		out1T := [3]float64{rOut * s1, y1, rOut * c1}

		// Top (+Y)
		s.addQuadX(xf, in0T, out0T, out1T, in1T, u0, 0, u1, 1)
		// Bottom (-Y)
		s.addQuadX(xf, out0B, in0B, in1B, out1B, u0, 0, u1, 1)
		// Outer rim
		s.addQuadX(xf, out0B, out1B, out1T, out0T, u0, 0, u1, 1)
		// Inner rim
		s.addQuadX(xf, in1B, in0B, in0T, in1T, u0, 0, u1, 1)

		if i == 0 {
			s.addQuadX(xf, in0B, out0B, out0T, in0T, 0, 0, 1, 1)
		}
		if i == segs-1 {
			s.addQuadX(xf, out1B, in1B, in1T, out1T, 0, 0, 1, 1)
		}
	}
}

// msxtAddGearArcX adds a row of spur gear teeth along a curved arc segment.
func msxtAddGearArcX(s *msxtSubmesh, xf msxtXform, rBase, rTip, a0, a1, y0, y1 float64, teeth int) {
	if teeth < 2 {
		return
	}
	step := (a1 - a0) / float64(teeth)
	for i := 0; i < teeth; i++ {
		ta0 := a0 + (float64(i)+0.18)*step
		ta1 := a0 + (float64(i)+0.68)*step
		msxtAddArcBandX(s, xf, rBase, rTip, ta0, ta1, y0, y1, 2)
	}
}

// msxtAddCogWheelX adds a small decorative clockwork gear wheel centered at (cx, cy, cz).
func msxtAddCogWheelX(s *msxtSubmesh, xf msxtXform, cx, cy, cz, radius, thick float64, teeth int, phase float64) {
	msxtAddCylinderX(s, xf, cx, cy, cz, radius*0.84, radius*0.84, thick, teeth*2)
	step := 2 * math.Pi / float64(teeth)
	for i := 0; i < teeth; i++ {
		ang := phase + float64(i)*step
		tx := cx + radius*0.92*math.Sin(ang)
		tz := cz + radius*0.92*math.Cos(ang)
		msxtAddOrientedBoxX(s, xf, tx, cy, tz, radius*0.22, thick*0.92, radius*0.30, ang)
	}
}

// msxtAddCylinderX adds a vertical (Y-axis) frustum/cylinder centered at (cx, cy, cz).
func msxtAddCylinderX(s *msxtSubmesh, xf msxtXform, cx, cy, cz, rTop, rBot, height float64, segs int) {
	msxtAddCylinderAlongX(s, xf, cx, cy-height*0.5, cz, cx, cy+height*0.5, cz, rBot, rTop, segs)
}

// msxtAddCylinderAlongX adds a capped frustum/cylinder from (x0,y0,z0) to (x1,y1,z1).
func msxtAddCylinderAlongX(s *msxtSubmesh, xf msxtXform, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := msxtNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	ringPt := func(bx, by, bz, r, ang float64) (float64, float64, float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return bx + r*(ux*ca+vx*sa), by + r*(uy*ca+vy*sa), bz + r*(uz*ca+vz*sa)
	}

	// Side faces.
	baseStart := uint32(len(s.positions))
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		lnx, lny, lnz := msxtNormalize3(ux*ca+vx*sa+ax*slope, uy*ca+vy*sa+ay*slope, uz*ca+vz*sa+az*slope)
		wnx, wny, wnz := xf.dir(lnx, lny, lnz)

		p0x, p0y, p0z := ringPt(x0, y0, z0, r0, ang)
		wp0x, wp0y, wp0z := xf.point(p0x, p0y, p0z)
		s.addVertex(wp0x, wp0y, wp0z, wnx, wny, wnz, u, 0)

		p1x, p1y, p1z := ringPt(x1, y1, z1, r1, ang)
		wp1x, wp1y, wp1z := xf.point(p1x, p1y, p1z)
		s.addVertex(wp1x, wp1y, wp1z, wnx, wny, wnz, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseStart + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	// Bottom cap (normal = -axis).
	if r0 > 1e-6 {
		bnx, bny, bnz := xf.dir(-ax, -ay, -az)
		cx0, cy0, cz0 := xf.point(x0, y0, z0)
		center := s.addVertex(cx0, cy0, cz0, bnx, bny, bnz, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			px, py, pz := ringPt(x0, y0, z0, r0, ang)
			wpx, wpy, wpz := xf.point(px, py, pz)
			s.addVertex(wpx, wpy, wpz, bnx, bny, bnz, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	// Top cap (normal = +axis).
	if r1 > 1e-6 {
		tnx, tny, tnz := xf.dir(ax, ay, az)
		cx1, cy1, cz1 := xf.point(x1, y1, z1)
		center := s.addVertex(cx1, cy1, cz1, tnx, tny, tnz, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			px, py, pz := ringPt(x1, y1, z1, r1, ang)
			wpx, wpy, wpz := xf.point(px, py, pz)
			s.addVertex(wpx, wpy, wpz, tnx, tny, tnz, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// msxtAddLatheAlongYX revolves profile [yOffset, radius] around the Y axis.
func msxtAddLatheAlongYX(s *msxtSubmesh, xf msxtXform, cx, cy, cz float64, profile [][2]float64, segs int) {
	for i := 0; i+1 < len(profile); i++ {
		y0, r0 := profile[i][0], profile[i][1]
		y1, r1 := profile[i+1][0], profile[i+1][1]
		msxtAddCylinderAlongX(s, xf, cx, cy+y0, cz, cx, cy+y1, cz, r0, r1, segs)
	}
}

// msxtAddLatheAlongZX revolves profile [zOffset, radius] around the Z axis.
func msxtAddLatheAlongZX(s *msxtSubmesh, xf msxtXform, cx, cy, cz float64, profile [][2]float64, segs int) {
	for i := 0; i+1 < len(profile); i++ {
		z0, r0 := profile[i][0], profile[i][1]
		z1, r1 := profile[i+1][0], profile[i+1][1]
		msxtAddCylinderAlongX(s, xf, cx, cy, cz+z0, cx, cy, cz+z1, r0, r1, segs)
	}
}

// msxtAddSphereX adds a UV sphere centered at (cx, cy, cz).
func msxtAddSphereX(s *msxtSubmesh, xf msxtXform, cx, cy, cz, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	start := uint32(len(s.positions))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			wpx, wpy, wpz := xf.point(cx+radius*nx, cy+radius*ny, cz+radius*nz)
			wnx, wny, wnz := xf.dir(nx, ny, nz)
			s.addVertex(wpx, wpy, wpz, wnx, wny, wnz, u, v)
		}
	}
	stride := uint32(slices + 1)
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := start + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			if j > 0 {
				s.indices = append(s.indices, a, d, b)
			}
			if j < stacks-1 {
				s.indices = append(s.indices, d, c, b)
			}
		}
	}
}

// msxtScaleAndGround scales all vertices by scale and shifts Y so minY == 0.
func msxtScaleAndGround(b *msxtBuckets, scale float64) {
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * scale)
			sm.positions[i].Y = float32(float64(sm.positions[i].Y) * scale)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * scale)
			if y := float64(sm.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	shift := float32(-minY)
	for _, sm := range b.all() {
		for i := range sm.positions {
			sm.positions[i].Y += shift
		}
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Math Utilities
// ---------------------------------------------------------------------------

type msxtRNG struct {
	state uint64
}

func msxtNewRNG(seed int64) *msxtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msxtRNG{state: s}
}

func (r *msxtRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msxtRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *msxtRNG) Range(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func msxtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msxtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || !msxtIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msxtTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	return msxtNormalize3(nx, ny, nz)
}

func msxtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msxtSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func msxtHexVec4(hex uint32) math3d.Vec4 {
	return msxtHexVec4Alpha(hex, 1.0)
}

func msxtHexVec4Alpha(hex uint32, alpha float32) math3d.Vec4 {
	r := float64((hex>>16)&0xff) / 255.0
	g := float64((hex>>8)&0xff) / 255.0
	b := float64(hex&0xff) / 255.0
	return math3d.Vec4{
		X: msxtSRGBToLinear(r),
		Y: msxtSRGBToLinear(g),
		Z: msxtSRGBToLinear(b),
		W: alpha,
	}
}

func msxtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsextant-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
