package meshsi

import (
	"errors"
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

const (
	msloDefaultPreset = "grain"
	msloDefaultScale  = 1.0
	msloDefaultTowers = 1
	msloDefaultLadder = true
	msloDefaultAuger  = true
	msloDefaultSeed   = int64(1)

	msloMinTowers = 1
	msloMaxTowers = 3
)

var MeshsiloCommand = &clikit.Command{
	Name:    "meshsilo",
	Summary: "Generate procedural farm grain silo, concrete elevator, hopper bin, chemical tank, and missile silo GLBs (grain, concrete, hopper, chemical, missile, weathered)",
	Define:  msloDefine,
}

type msloOptions struct {
	preset string
	scale  float64
	towers int
	ladder bool
	auger  bool
	finish string
	seed   int64
}

type msloReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Towers    int        `json:"towers"`
	Ladder    bool       `json:"ladder"`
	Auger     bool       `json:"auger"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msloResult struct {
	clikit.Result
	msloReport
}

func msloDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		towers  int
		ladder  bool
		auger   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msloDefaultPreset, "silo `style`: grain, concrete, hopper, chemical, missile, or weathered; kiln gen mesh silobunker is the full version of missile")
	fs.Float64Var(&scale, "scale", msloDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&towers, "towers", msloDefaultTowers, "number of linked silo `towers` (1..3; concrete defaults to 2 unless set)")
	fs.BoolVar(&ladder, "ladder", msloDefaultLadder, "include caged side access ladder, stairs, and roof rails")
	fs.BoolVar(&auger, "auger", msloDefaultAuger, "include external grain auger, discharge chute, or pipe manifold")
	fs.StringVar(&finish, "finish", "", "wall surface `finish`: galvanized, concrete, rusted, white, or industrial (empty uses style default)")
	fs.Int64Var(&seed, "seed", msloDefaultSeed, "deterministic PRNG `seed` for weathering and structural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh silo takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh silo needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "grain", "concrete", "hopper", "chemical", "missile", "weathered":
		default:
			return clikit.Usagef("-style must be grain, concrete, hopper, chemical, missile, or weathered, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		towersSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "towers" {
				towersSet = true
			}
		})
		if !towersSet && preset == "concrete" {
			towers = 2
		}
		if towers < msloMinTowers || towers > msloMaxTowers {
			return clikit.Usagef("-towers must be in [%d, %d], got %d", msloMinTowers, msloMaxTowers, towers)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = msloDefaultFinishForPreset(preset)
		}
		switch finish {
		case "galvanized", "concrete", "rusted", "white", "industrial":
		default:
			return clikit.Usagef("-finish must be galvanized, concrete, rusted, white, or industrial, got %q", finish)
		}

		opts := msloOptions{
			preset: preset,
			scale:  scale,
			towers: towers,
			ladder: ladder,
			auger:  auger,
			finish: finish,
			seed:   seed,
		}

		rep, err := msloWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msloResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsilo"},
			msloReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, towers=%d, scale=%.2f, ladder=%t, auger=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Towers, rep.Scale, rep.Ladder, rep.Auger, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msloDefaultFinishForPreset(preset string) string {
	switch preset {
	case "concrete", "missile":
		return "concrete"
	case "hopper":
		return "industrial"
	case "chemical":
		return "white"
	case "weathered":
		return "rusted"
	default:
		return "galvanized"
	}
}

// ---------------------------------------------------------------------------
// Material Palette & Submesh Containers
// ---------------------------------------------------------------------------

type msloPalette struct {
	wallColor     math3d.Vec4
	wallRough     float32
	wallMetal     float32
	roofColor     math3d.Vec4
	roofRough     float32
	roofMetal     float32
	steelColor    math3d.Vec4
	steelRough    float32
	steelMetal    float32
	concreteColor math3d.Vec4
	concreteRough float32
	hazardColor   math3d.Vec4
	hazardEmis    math3d.Vec3
	pipeColor     math3d.Vec4
	pipeRough     float32
	pipeMetal     float32
}

func msloBuildPalette(preset, finish string) msloPalette {
	p := msloPalette{
		roofColor:     msloSRGBVec4(0.72, 0.75, 0.78),
		roofRough:     0.36,
		roofMetal:     0.82,
		steelColor:    msloSRGBVec4(0.32, 0.35, 0.38),
		steelRough:    0.45,
		steelMetal:    0.78,
		concreteColor: msloSRGBVec4(0.56, 0.55, 0.52),
		concreteRough: 0.88,
		hazardColor:   msloSRGBVec4(0.92, 0.72, 0.10),
		hazardEmis:    math3d.Vec3{},
		pipeColor:     msloSRGBVec4(0.54, 0.57, 0.60),
		pipeRough:     0.38,
		pipeMetal:     0.80,
	}

	switch finish {
	case "galvanized":
		p.wallColor = msloSRGBVec4(0.70, 0.73, 0.76)
		p.wallRough = 0.34
		p.wallMetal = 0.85
	case "concrete":
		p.wallColor = msloSRGBVec4(0.62, 0.61, 0.58)
		p.wallRough = 0.86
		p.wallMetal = 0.02
	case "rusted":
		p.wallColor = msloSRGBVec4(0.46, 0.27, 0.17)
		p.wallRough = 0.80
		p.wallMetal = 0.45
	case "white":
		p.wallColor = msloSRGBVec4(0.88, 0.89, 0.87)
		p.wallRough = 0.32
		p.wallMetal = 0.25
	case "industrial":
		p.wallColor = msloSRGBVec4(0.36, 0.43, 0.41)
		p.wallRough = 0.46
		p.wallMetal = 0.62
	}

	switch preset {
	case "weathered":
		p.roofColor = msloSRGBVec4(0.44, 0.24, 0.15)
		p.roofRough = 0.82
		p.roofMetal = 0.48
		p.steelColor = msloSRGBVec4(0.34, 0.22, 0.16)
		p.steelRough = 0.78
		p.steelMetal = 0.52
		p.concreteColor = msloSRGBVec4(0.48, 0.47, 0.43)
		p.pipeColor = msloSRGBVec4(0.42, 0.28, 0.20)
		p.pipeRough = 0.74
		p.pipeMetal = 0.50
	case "missile":
		p.roofColor = msloSRGBVec4(0.28, 0.31, 0.29)
		p.roofRough = 0.52
		p.roofMetal = 0.74
		p.concreteColor = msloSRGBVec4(0.50, 0.50, 0.48)
		p.hazardColor = msloSRGBVec4(0.95, 0.66, 0.08)
		p.hazardEmis = math3d.Vec3{X: 0.35, Y: 0.18, Z: 0.02}
	case "chemical":
		p.roofColor = msloSRGBVec4(0.84, 0.85, 0.84)
		p.roofRough = 0.34
		p.roofMetal = 0.30
		p.steelColor = msloSRGBVec4(0.24, 0.28, 0.32)
		p.pipeColor = msloSRGBVec4(0.22, 0.42, 0.56)
		p.pipeRough = 0.36
		p.pipeMetal = 0.65
	case "concrete":
		p.roofColor = msloSRGBVec4(0.44, 0.46, 0.48)
		p.roofRough = 0.55
		p.roofMetal = 0.60
	}

	return p
}

type msloMats struct {
	wall     *msloSubmesh
	roof     *msloSubmesh
	steel    *msloSubmesh
	concrete *msloSubmesh
	hazard   *msloSubmesh
	pipe     *msloSubmesh
}

func msloNewMats() *msloMats {
	return &msloMats{
		wall:     &msloSubmesh{},
		roof:     &msloSubmesh{},
		steel:    &msloSubmesh{},
		concrete: &msloSubmesh{},
		hazard:   &msloSubmesh{},
		pipe:     &msloSubmesh{},
	}
}

func (m *msloMats) all() []*msloSubmesh {
	return []*msloSubmesh{m.wall, m.roof, m.steel, m.concrete, m.hazard, m.pipe}
}

// ---------------------------------------------------------------------------
// Top-level Builder & GLB Writer
// ---------------------------------------------------------------------------

func msloBuildModel(opts msloOptions) (*scenemodel.Built, msloReport, error) {
	if opts.scale <= 0 || math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) {
		return nil, msloReport{}, fmt.Errorf("gen mesh silo: invalid scale %v", opts.scale)
	}
	if opts.towers < msloMinTowers || opts.towers > msloMaxTowers {
		return nil, msloReport{}, fmt.Errorf("gen mesh silo: invalid towers %d", opts.towers)
	}

	m := msloNewMats()
	rng := msloNewRNG(opts.seed)

	switch opts.preset {
	case "grain":
		msloBuildGrain(opts, rng, m)
	case "concrete":
		msloBuildConcrete(opts, rng, m)
	case "hopper":
		msloBuildHopper(opts, rng, m)
	case "chemical":
		msloBuildChemical(opts, rng, m)
	case "missile":
		msloBuildMissile(opts, rng, m)
	case "weathered":
		msloBuildWeathered(opts, rng, m)
	default:
		return nil, msloReport{}, fmt.Errorf("gen mesh silo: unsupported style %q", opts.preset)
	}

	// Apply uniform scale and ensure clean grounding at y=0.
	msloScaleAndGround(m.all(), opts.scale)

	pal := msloBuildPalette(opts.preset, opts.finish)
	matDefs := []struct {
		sub *msloSubmesh
		mat scenemodel.Material
	}{
		{
			sub: m.wall,
			mat: scenemodel.Material{
				Name:      "silo_wall",
				BaseColor: pal.wallColor,
				Roughness: pal.wallRough,
				Metallic:  pal.wallMetal,
			},
		},
		{
			sub: m.roof,
			mat: scenemodel.Material{
				Name:      "silo_roof",
				BaseColor: pal.roofColor,
				Roughness: pal.roofRough,
				Metallic:  pal.roofMetal,
			},
		},
		{
			sub: m.steel,
			mat: scenemodel.Material{
				Name:      "silo_steel",
				BaseColor: pal.steelColor,
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: m.concrete,
			mat: scenemodel.Material{
				Name:      "silo_concrete",
				BaseColor: pal.concreteColor,
				Roughness: pal.concreteRough,
				Metallic:  0.02,
			},
		},
		{
			sub: m.hazard,
			mat: scenemodel.Material{
				Name:      "silo_hazard",
				BaseColor: pal.hazardColor,
				Roughness: 0.42,
				Metallic:  0.15,
				Emissive:  pal.hazardEmis,
			},
		},
		{
			sub: m.pipe,
			mat: scenemodel.Material{
				Name:      "silo_pipe",
				BaseColor: pal.pipeColor,
				Roughness: pal.pipeRough,
				Metallic:  pal.pipeMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   authorwinding.WithArea(md.sub.positions, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("silo_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, msloReport{}, fmt.Errorf("gen mesh silo: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"silo_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "silo_" + opts.preset,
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

	rep := msloReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Towers:    opts.towers,
		Ladder:    opts.ladder,
		Auger:     opts.auger,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msloCleanVec3(bMin),
		BoundsMax: msloCleanVec3(bMax),
	}
	return built, rep, nil
}

func msloWriteGLB(outPath string, opts msloOptions) (msloReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msloReport{}, errors.New("gen mesh silo: output path is required")
	}
	built, rep, err := msloBuildModel(opts)
	if err != nil {
		return msloReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msloReport{}, fmt.Errorf("gen mesh silo: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msloReport{}, fmt.Errorf("gen mesh silo: mkdir: %w", err)
	}
	if err := msloWriteFileAtomic(outPath, glbBytes); err != nil {
		return msloReport{}, fmt.Errorf("gen mesh silo: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: grain — Corrugated Galvanized Steel Farm Grain Silo
// ---------------------------------------------------------------------------

func msloBuildGrain(opts msloOptions, rng *msloRNG, m *msloMats) {
	radius := 3.0
	baseH := 0.45
	wallH := 8.8
	eaveY := baseH + wallH
	domeH := 2.15
	spacing := 7.4
	segs := 28

	xs := msloTowerOffsets(opts.towers, spacing)

	for i, cx := range xs {
		hVar := rng.rangeF(-0.12, 0.12)
		topY := eaveY + hVar

		// Concrete foundation ring and beveled apron.
		m.concrete.addCylinder(cx, 0, baseH, 0, radius+0.42, radius+0.32, segs, true, true)
		m.concrete.addCylinder(cx, 0, 0.14, 0, radius+0.55, radius+0.48, segs, true, true)

		// Corrugated galvanized steel drum.
		m.wall.addCorrugatedCylinder(cx, baseH, topY, 0, radius, segs, 18, 0.055)

		// Vertical bolted seam stiffener ribs around the cylinder.
		for k := 0; k < 8; k++ {
			ang := float64(k) * 2 * math.Pi / 8.0
			rx := cx + (radius+0.05)*math.Cos(ang)
			rz := (radius + 0.05) * math.Sin(ang)
			m.steel.addOrientedBox(
				msloV3(rx, baseH, rz),
				msloV3(rx, topY, rz),
				0.07, 0.07,
			)
		}

		// Eave tension ring.
		m.steel.addTorusRing(cx, topY, 0, radius+0.07, 0.05, segs, 6)

		// Hemispherical / conical ribbed dome roof.
		m.roof.addDome(cx, topY, 0, radius+0.12, domeH, segs, 8, true)

		// Ventilation cupola and rain cap at peak.
		cupolaBase := topY + domeH - 0.08
		m.pipe.addCylinder(cx, cupolaBase, cupolaBase+0.55, 0, 0.52, 0.48, 16, true, true)
		m.roof.addCylinder(cx, cupolaBase+0.55, cupolaBase+0.88, 0, 0.72, 0.08, 16, true, true)

		// Base inspection hatch and yellow hazard kickplate frame.
		hatchZ := radius + 0.08
		m.steel.addBox(cx, baseH+0.78, hatchZ, 0.82, 1.25, 0.14)
		m.hazard.addBox(cx, baseH+0.12, hatchZ+0.03, 0.96, 0.16, 0.12)
		m.hazard.addBox(cx, baseH+1.45, hatchZ+0.03, 0.96, 0.12, 0.12)

		// Caged side access ladder and roof safety rail (outermost or first tower).
		if opts.ladder && (i == 0 || opts.towers == 1) {
			msloAddCagedLadder(m.steel, cx+radius+0.26, baseH, topY+0.35, 0, 0, false, rng)
			msloAddRoofRail(m.steel, cx, topY+0.08, 0, radius+0.02, 16)
		} else if opts.ladder {
			msloAddRoofRail(m.steel, cx, topY+0.08, 0, radius+0.02, 16)
		}

		// External angled grain auger / fill chute pipe.
		if opts.auger && (i == len(xs)-1 || opts.towers == 1) {
			intake := msloV3(cx-radius-2.2, 0.35, 1.15)
			peakIn := msloV3(cx-0.45, cupolaBase+0.25, 0.25)
			m.pipe.addTube(intake, peakIn, 0.16, 0.15, 12, true, true)
			// Intake hopper box at ground.
			m.hazard.addBox(float64(intake.X), 0.28, float64(intake.Z), 0.85, 0.56, 0.85)
			// Support A-frame leg under auger midpoint.
			mid := msloLerpV3(intake, peakIn, 0.48)
			m.steel.addTube(msloV3(float64(mid.X)-0.45, 0, float64(mid.Z)+0.35), mid, 0.05, 0.05, 8, true, true)
			m.steel.addTube(msloV3(float64(mid.X)+0.45, 0, float64(mid.Z)-0.35), mid, 0.05, 0.05, 8, true, true)
			// Side vertical unloading spout near base.
			m.pipe.addTube(msloV3(cx-radius+0.1, baseH+0.9, -0.5), msloV3(cx-radius-0.95, baseH+0.35, -0.5), 0.13, 0.12, 10, true, true)
		}
	}

	// Overhead steel catwalk and distribution auger linking multiple towers.
	if opts.towers > 1 {
		for i := 0; i < len(xs)-1; i++ {
			x0 := xs[i] + radius*0.65
			x1 := xs[i+1] - radius*0.65
			msloAddCatwalkBridge(m.steel, m.hazard, x0, x1, eaveY+0.25, 0, 1.05)
			if opts.auger {
				m.pipe.addTube(
					msloV3(xs[i], eaveY+domeH+0.2, 0),
					msloV3(xs[i+1], eaveY+domeH+0.2, 0),
					0.16, 0.16, 10, true, true,
				)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 2: concrete — Tall Poured-Concrete Grain Elevator Battery
// ---------------------------------------------------------------------------

func msloBuildConcrete(opts msloOptions, rng *msloRNG, m *msloMats) {
	radius := 2.55
	baseH := 0.60
	wallH := 12.8
	topY := baseH + wallH
	spacing := 5.75
	segs := 24

	xs := msloTowerOffsets(opts.towers, spacing)
	spanX := (xs[len(xs)-1] - xs[0]) + radius*2 + 1.4

	// Shared heavy poured-concrete foundation slab.
	m.concrete.addBox(0, baseH*0.5, 0, spanX, baseH, radius*2+1.6)

	for i, cx := range xs {
		hOff := rng.rangeF(-0.08, 0.08)
		tY := topY + hOff

		// Tall slip-formed poured concrete cylinder.
		m.wall.addCylinder(cx, baseH, tY, 0, radius, radius, segs, false, true)

		// Horizontal slip-form pour joint rings.
		for k := 1; k <= 5; k++ {
			ry := baseH + wallH*float64(k)/6.0
			m.concrete.addTorusRing(cx, ry, 0, radius+0.03, 0.045, segs, 6)
		}

		// Concrete crown parapet rim.
		m.concrete.addCylinder(cx, tY-0.25, tY+0.35, 0, radius+0.12, radius+0.12, segs, true, true)

		// Base truck/rail loading bay collar and hazard bumper.
		m.concrete.addBox(cx, baseH+1.1, radius+0.25, 1.5, 2.2, 0.65)
		m.hazard.addBox(cx, baseH+0.15, radius+0.62, 1.65, 0.24, 0.14)

		if opts.ladder && i == 0 {
			msloAddCagedLadder(m.steel, cx-radius-0.26, baseH, tY+0.35, math.Pi, 0, false, rng)
		}
	}

	// Headhouse machinery enclosure spanning the top of the battery.
	headW := (xs[len(xs)-1] - xs[0]) + radius*1.35
	headH := 2.75
	headD := 2.85
	m.roof.addBox(0, topY+0.35+headH*0.5, 0, headW, headH, headD)
	// Pitched corrugated steel roof cap on headhouse.
	m.roof.addBox(0, topY+0.35+headH+0.18, 0, headW+0.35, 0.36, headD+0.35)
	// Roof vents and hazard warning trim on headhouse.
	m.pipe.addCylinder(-headW*0.28, topY+0.35+headH+0.36, topY+0.35+headH+1.05, 0, 0.32, 0.28, 12, true, true)
	m.pipe.addCylinder(headW*0.28, topY+0.35+headH+0.36, topY+0.35+headH+1.05, 0, 0.32, 0.28, 12, true, true)
	m.hazard.addBox(0, topY+0.35+headH-0.18, headD*0.5+0.04, headW*0.92, 0.18, 0.08)

	// Overhead steel skybridge catwalk along front of the tower crowns.
	if opts.towers > 1 {
		for i := 0; i < len(xs)-1; i++ {
			msloAddCatwalkBridge(m.steel, m.hazard, xs[i]+radius*0.4, xs[i+1]-radius*0.4, topY+0.42, radius*0.68, 1.15)
		}
	} else if opts.ladder {
		msloAddRoofRail(m.steel, 0, topY+0.38, 0, radius+0.05, 16)
	}

	// External vertical bucket-elevator leg and angled discharge chute.
	if opts.auger {
		ex := xs[len(xs)-1] + radius + 0.65
		m.pipe.addBox(ex, baseH+wallH*0.5+1.1, 0, 0.58, wallH+2.6, 0.58)
		m.steel.addBox(ex-0.35, topY*0.5, 0, 0.72, 0.18, 0.65)
		m.steel.addBox(ex-0.35, topY*0.82, 0, 0.72, 0.18, 0.65)
		// Angled grain distributor spout from headhouse to loading chute.
		m.pipe.addTube(msloV3(ex, topY+2.2, 0.2), msloV3(ex+1.65, baseH+2.4, 1.25), 0.17, 0.15, 10, true, true)
		m.hazard.addBox(ex+1.65, baseH+2.35, 1.25, 0.55, 0.32, 0.55)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: hopper — Elevated Conical-Bottom Bulk Storage Hopper Silo
// ---------------------------------------------------------------------------

func msloBuildHopper(opts msloOptions, rng *msloRNG, m *msloMats) {
	radius := 2.35
	footH := 0.35
	skirtY := 3.85
	coneBotY := 1.55
	binH := 5.1
	eaveY := skirtY + binH
	roofH := 1.45
	spacing := 6.4
	segs := 24

	xs := msloTowerOffsets(opts.towers, spacing)

	for i, cx := range xs {
		hJitter := rng.rangeF(-0.08, 0.08)
		topY := eaveY + hJitter

		// 4 steel support legs with concrete pier footings and diagonal X-bracing.
		legR := radius + 0.08
		legAngles := [4]float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
		legPts := [4][2]float64{}
		for k, ang := range legAngles {
			lx := cx + legR*math.Cos(ang)
			lz := legR * math.Sin(ang)
			legPts[k] = [2]float64{lx, lz}
			// Concrete footing pier.
			m.concrete.addBox(lx, footH*0.5, lz, 0.72, footH, 0.72)
			// Vertical steel column.
			m.steel.addBox(lx, footH+(skirtY+0.3-footH)*0.5, lz, 0.22, skirtY+0.3-footH, 0.22)
		}
		// Horizontal tie beams and diagonal X-braces between adjacent legs.
		for k := 0; k < 4; k++ {
			next := (k + 1) % 4
			p0Bot := msloV3(legPts[k][0], footH+0.35, legPts[k][1])
			p0Top := msloV3(legPts[k][0], skirtY-0.15, legPts[k][1])
			p1Bot := msloV3(legPts[next][0], footH+0.35, legPts[next][1])
			p1Top := msloV3(legPts[next][0], skirtY-0.15, legPts[next][1])
			m.steel.addOrientedBox(p0Top, p1Top, 0.14, 0.18)
			m.steel.addOrientedBox(p0Bot, p1Top, 0.08, 0.08)
			m.steel.addOrientedBox(p1Bot, p0Top, 0.08, 0.08)
		}

		// Ring girder supporting hopper transition.
		m.steel.addTorusRing(cx, skirtY, 0, radius+0.12, 0.10, segs, 8)

		// Conical hopper bottom tapering down to discharge gate.
		m.wall.addCylinder(cx, coneBotY, skirtY, 0, 0.48, radius, segs, true, false)

		// Bottom discharge slide gate and hazard collar.
		m.pipe.addCylinder(cx, coneBotY-0.42, coneBotY, 0, 0.34, 0.42, 16, true, true)
		m.hazard.addBox(cx, coneBotY-0.15, 0, 1.05, 0.20, 1.05)

		// Upper cylindrical bulk storage bin with stiffening bands.
		m.wall.addCorrugatedCylinder(cx, skirtY, topY, 0, radius, segs, 10, 0.035)
		m.steel.addTorusRing(cx, skirtY+binH*0.5, 0, radius+0.05, 0.045, segs, 6)
		m.steel.addTorusRing(cx, topY, 0, radius+0.06, 0.05, segs, 6)

		// Conical ribbed roof and top fill hatch.
		m.roof.addDome(cx, topY, 0, radius+0.10, roofH, segs, 6, true)
		m.pipe.addCylinder(cx, topY+roofH-0.06, topY+roofH+0.42, 0, 0.38, 0.36, 14, true, true)

		if opts.ladder && (i == 0 || opts.towers == 1) {
			msloAddCagedLadder(m.steel, cx+radius+0.28, footH, topY+0.3, 0, 0, false, rng)
			msloAddRoofRail(m.steel, cx, topY+0.06, 0, radius+0.02, 16)
		} else if opts.ladder {
			msloAddRoofRail(m.steel, cx, topY+0.06, 0, radius+0.02, 16)
		}

		// Pneumatic fill riser pipe up the side and discharge auger chute.
		if opts.auger {
			m.pipe.addTube(msloV3(cx-radius-0.38, 0.25, 0), msloV3(cx-radius-0.38, topY+0.35, 0), 0.11, 0.11, 10, true, true)
			m.pipe.addTube(msloV3(cx-radius-0.38, topY+0.35, 0), msloV3(cx-0.35, topY+roofH+0.18, 0), 0.11, 0.11, 10, true, true)
			// Bottom angled discharge auger from cone outlet.
			if i == len(xs)-1 || opts.towers == 1 {
				m.pipe.addTube(msloV3(cx, coneBotY-0.25, 0.2), msloV3(cx-1.95, 2.25, 1.95), 0.13, 0.12, 10, true, true)
			}
		}
	}

	if opts.towers > 1 {
		for i := 0; i < len(xs)-1; i++ {
			msloAddCatwalkBridge(m.steel, m.hazard, xs[i]+radius*0.6, xs[i+1]-radius*0.6, eaveY+0.20, 0, 0.95)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 4: chemical — Painted Industrial Steel Liquid/Chemical Storage Tank
// ---------------------------------------------------------------------------

func msloBuildChemical(opts msloOptions, rng *msloRNG, m *msloMats) {
	radius := 3.2
	padH := 0.42
	wallH := 7.8
	eaveY := padH + wallH
	domeH := 1.15
	spacing := 8.2
	segs := 30

	xs := msloTowerOffsets(opts.towers, spacing)

	for i, cx := range xs {
		hOff := rng.rangeF(-0.06, 0.06)
		topY := eaveY + hOff

		// Bunded concrete containment pad with low perimeter curb ring.
		m.concrete.addCylinder(cx, 0, padH, 0, radius+0.78, radius+0.75, segs, true, true)
		m.concrete.addTorusRing(cx, padH+0.14, 0, radius+0.68, 0.14, segs, 6)

		// Smooth welded steel tank cylinder with horizontal weld rings.
		m.wall.addCylinder(cx, padH, topY, 0, radius, radius, segs, false, true)
		for k := 1; k <= 4; k++ {
			ry := padH + wallH*float64(k)/5.0
			m.steel.addTorusRing(cx, ry, 0, radius+0.025, 0.032, segs, 6)
		}

		// Hazard identification band near top of tank.
		m.hazard.addCylinder(cx, topY-0.65, topY-0.25, 0, radius+0.025, radius+0.025, segs, false, false)

		// Low-profile domed steel tank roof + pressure relief valves.
		m.roof.addDome(cx, topY, 0, radius+0.08, domeH, segs, 6, false)
		m.pipe.addCylinder(cx, topY+domeH-0.05, topY+domeH+0.55, 0, 0.28, 0.24, 12, true, true)
		m.pipe.addCylinder(cx+0.95, topY+domeH*0.72, topY+domeH*0.72+0.52, 0.35, 0.16, 0.14, 10, true, true)
		m.hazard.addCylinder(cx+0.95, topY+domeH*0.72+0.42, topY+domeH*0.72+0.58, 0.35, 0.20, 0.20, 10, true, true)

		// Wrap-around spiral outer steel staircase & roof safety handrails.
		if opts.ladder {
			msloAddSpiralStairs(m.steel, m.hazard, cx, padH, topY, radius+0.06, 0.72, 26, 0.65*math.Pi)
			msloAddRoofRail(m.steel, cx, topY+0.06, 0, radius+0.02, 20)
		}

		// Industrial base pipe manifold with vertical riser and valve collars.
		if opts.auger {
			mz := radius + 0.45
			// Horizontal manifold header.
			m.pipe.addTube(msloV3(cx-1.35, padH+0.55, mz), msloV3(cx+1.35, padH+0.55, mz), 0.14, 0.14, 12, true, true)
			// Two tank-wall nozzles into manifold.
			m.pipe.addTube(msloV3(cx-0.75, padH+0.55, radius-0.05), msloV3(cx-0.75, padH+0.55, mz), 0.13, 0.13, 10, true, true)
			m.pipe.addTube(msloV3(cx+0.75, padH+0.55, radius-0.05), msloV3(cx+0.75, padH+0.55, mz), 0.13, 0.13, 10, true, true)
			// Valve handwheel collars in hazard yellow.
			m.hazard.addTorusRing(cx-0.75, padH+0.88, mz, 0.18, 0.035, 10, 6)
			m.hazard.addTorusRing(cx+0.75, padH+0.88, mz, 0.18, 0.035, 10, 6)
			// Vertical riser pipe to tank roof.
			m.pipe.addTube(msloV3(cx+1.35, padH+0.55, mz), msloV3(cx+1.35, topY+0.25, mz), 0.12, 0.12, 10, true, true)
			m.pipe.addTube(msloV3(cx+1.35, topY+0.25, mz), msloV3(cx+0.65, topY+domeH*0.8, radius*0.25), 0.12, 0.12, 10, true, true)
		}

		// Overhead pipe bridge between linked chemical tanks.
		if opts.towers > 1 && i < len(xs)-1 {
			msloAddCatwalkBridge(m.steel, m.hazard, xs[i]+radius*0.6, xs[i+1]-radius*0.6, eaveY+0.22, 0, 1.0)
			if opts.auger {
				m.pipe.addTube(msloV3(xs[i], topY+0.55, -0.85), msloV3(xs[i+1], topY+0.55, -0.85), 0.14, 0.14, 10, true, true)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 5: missile — Flush Cold-War Subterranean Missile Silo Hatch Pad
// ---------------------------------------------------------------------------

func msloBuildMissile(opts msloOptions, rng *msloRNG, m *msloMats) {
	padW := 9.8
	padD := 9.2
	padH := 0.55
	spacing := 10.6

	xs := msloTowerOffsets(opts.towers, spacing)
	totalW := (xs[len(xs)-1] - xs[0]) + padW + 0.8

	// Continuous flush reinforced-concrete bunker apron grounded at y=0.
	m.concrete.addBox(0, padH*0.5, 0, totalW, padH, padD)
	// Sloped blast-deflector perimeter bevels.
	m.concrete.addBox(0, 0.16, padD*0.5+0.45, totalW+0.9, 0.32, 0.9)
	m.concrete.addBox(0, 0.16, -padD*0.5-0.45, totalW+0.9, 0.32, 0.9)

	for _, cx := range xs {
		doorGap := 0.22 + rng.rangeF(0.0, 0.18)

		// Raised reinforced concrete launch-tube collar.
		m.wall.addCylinder(cx, padH, padH+0.42, 0, 3.55, 3.35, 28, true, true)
		// Recessed inner shaft rim.
		m.steel.addCylinder(cx, padH+0.42, padH+0.52, 0, 2.75, 2.75, 24, true, true)

		// Twin heavy armored sliding steel blast doors seated on rail tracks.
		doorW := 3.15
		doorD := 5.8
		doorH := 0.52
		doorY := padH + 0.42 + doorH*0.5
		leftX := cx - doorW*0.5 - doorGap*0.5
		rightX := cx + doorW*0.5 + doorGap*0.5
		m.roof.addBox(leftX, doorY, 0, doorW, doorH, doorD)
		m.roof.addBox(rightX, doorY, 0, doorW, doorH, doorD)

		// Armor stiffening ribs across blast doors.
		for r := -2; r <= 2; r++ {
			rz := float64(r) * 1.1
			m.steel.addBox(leftX, doorY+doorH*0.5+0.05, rz, doorW-0.25, 0.10, 0.16)
			m.steel.addBox(rightX, doorY+doorH*0.5+0.05, rz, doorW-0.25, 0.10, 0.16)
		}

		// Heavy sliding rail tracks and hydraulic actuator rams.
		m.steel.addBox(cx, padH+0.12, doorD*0.44, padW-1.0, 0.22, 0.26)
		m.steel.addBox(cx, padH+0.12, -doorD*0.44, padW-1.0, 0.22, 0.26)
		m.pipe.addTube(msloV3(cx-padW*0.45, padH+0.58, 0), msloV3(leftX-doorW*0.48, padH+0.58, 0), 0.16, 0.14, 10, true, true)
		m.pipe.addTube(msloV3(cx+padW*0.45, padH+0.58, 0), msloV3(rightX+doorW*0.48, padH+0.58, 0), 0.16, 0.14, 10, true, true)

		// Perimeter hazard stripes and 4 corner warning beacon stanchions.
		for _, sx := range [2]float64{-1, 1} {
			for _, sz := range [2]float64{-1, 1} {
				bx := cx + sx*(padW*0.44)
				bz := sz * (padD * 0.42)
				m.steel.addCylinder(bx, padH, padH+1.25, bz, 0.10, 0.08, 10, true, true)
				m.hazard.addCylinder(bx, padH+1.25, padH+1.52, bz, 0.15, 0.13, 10, true, true)
			}
		}
		m.hazard.addBox(cx, padH+0.04, doorD*0.5+0.52, 6.8, 0.08, 0.30)
		m.hazard.addBox(cx, padH+0.04, -doorD*0.5-0.52, 6.8, 0.08, 0.30)

		// Service personnel hatch & safety guardrail.
		if opts.ladder {
			hx := cx + padW*0.34
			hz := -padD * 0.32
			m.steel.addBox(hx, padH+0.25, hz, 1.35, 0.50, 1.35)
			msloAddBoxRail(m.steel, hx, padH+0.50, hz, 1.65, 1.65, 0.95)
		}

		// Armored blast-ventilation exhaust duct stack.
		if opts.auger {
			vx := cx - padW*0.34
			vz := -padD * 0.32
			m.pipe.addCylinder(vx, padH, padH+1.85, vz, 0.42, 0.42, 14, true, true)
			m.roof.addCylinder(vx, padH+1.85, padH+2.15, vz, 0.62, 0.25, 14, true, true)
			m.pipe.addTube(msloV3(vx, padH+0.6, vz+0.35), msloV3(vx+1.2, padH+0.6, vz+0.35), 0.14, 0.14, 10, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 6: weathered — Rustic Abandoned Rural Stave Silo
// ---------------------------------------------------------------------------

func msloBuildWeathered(opts msloOptions, rng *msloRNG, m *msloMats) {
	radius := 2.45
	baseH := 0.45
	wallH := 8.6
	eaveY := baseH + wallH
	domeH := 1.95
	spacing := 6.6
	segs := 22

	xs := msloTowerOffsets(opts.towers, spacing)

	for i, cx := range xs {
		hVar := rng.rangeF(-0.18, 0.15)
		topY := eaveY + hVar

		// Weathered concrete foundation ring.
		m.concrete.addCylinder(cx, 0, baseH, 0, radius+0.36, radius+0.28, segs, true, true)

		// Concrete stave drum (vertical stave facets).
		m.wall.addCylinder(cx, baseH, topY, 0, radius, radius, segs, false, true)

		// External rusted iron tension hoops spaced closer at the bottom.
		hoopYs := []float64{0.9, 1.45, 2.05, 2.75, 3.55, 4.45, 5.45, 6.55, 7.75, 8.75}
		for _, hy := range hoopYs {
			if hy < topY-0.15 {
				m.steel.addTorusRing(cx, hy, 0, radius+0.045, 0.036, segs, 6)
			}
		}

		// Recessed vertical silage chute enclosure with small door bays.
		chuteZ := radius + 0.28
		m.concrete.addBox(cx, baseH+wallH*0.46, chuteZ, 0.95, wallH*0.92, 0.65)
		m.hazard.addBox(cx, baseH+0.65, chuteZ+0.35, 0.62, 0.16, 0.08)

		// Rusted hemispherical dome roof with weathered standing seams.
		m.roof.addDome(cx, topY, 0, radius+0.08, domeH, segs, 7, true)

		// Slightly off-center aged ventilation cupola.
		tiltX := rng.rangeF(-0.08, 0.08)
		m.pipe.addCylinder(cx+tiltX, topY+domeH-0.1, topY+domeH+0.42, 0, 0.42, 0.36, 12, true, true)
		m.roof.addCylinder(cx+tiltX, topY+domeH+0.42, topY+domeH+0.70, 0, 0.56, 0.08, 12, true, true)

		// Partially broken weathered side ladder.
		if opts.ladder && (i == 0 || opts.towers == 1) {
			msloAddCagedLadder(m.steel, cx+radius+0.24, baseH, topY+0.25, 0, 0, true, rng)
		}

		// Aged rusted unloading pipe / auger along the side.
		if opts.auger && (i == len(xs)-1 || opts.towers == 1) {
			m.pipe.addTube(
				msloV3(cx-radius-0.35, 0.3, 0.25),
				msloV3(cx-radius-0.35, topY-0.2, 0.25),
				0.13, 0.13, 10, true, true,
			)
			m.pipe.addTube(
				msloV3(cx-radius-0.35, topY-0.2, 0.25),
				msloV3(cx-0.65, topY+domeH*0.68, 0.25),
				0.13, 0.12, 10, true, true,
			)
		}
	}

	if opts.towers > 1 {
		for i := 0; i < len(xs)-1; i++ {
			msloAddCatwalkBridge(m.steel, m.hazard, xs[i]+radius*0.65, xs[i+1]-radius*0.65, eaveY+0.15, 0, 0.90)
		}
	}
}

// ---------------------------------------------------------------------------
// Architectural Sub-components (Ladders, Catwalks, Stairs, Rails)
// ---------------------------------------------------------------------------

func msloTowerOffsets(towers int, spacing float64) []float64 {
	xs := make([]float64, towers)
	half := float64(towers-1) * 0.5
	for i := 0; i < towers; i++ {
		xs[i] = (float64(i) - half) * spacing
	}
	return xs
}

func msloAddCagedLadder(sub *msloSubmesh, x, y0, y1, z, yaw float64, broken bool, rng *msloRNG) {
	railW := 0.44
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	local := func(lx, ly, lz float64) math3d.Vec3 {
		return msloV3(x+lx*cosY-lz*sinY, ly, z+lx*sinY+lz*cosY)
	}

	// Two vertical side rails.
	sub.addTube(local(0, y0, -railW*0.5), local(0, y1, -railW*0.5), 0.032, 0.032, 6, true, true)
	sub.addTube(local(0, y0, railW*0.5), local(0, y1, railW*0.5), 0.032, 0.032, 6, true, true)

	// Rungs every ~0.36m; weathered/broken skips a couple of deterministic rungs.
	steps := int(math.Floor((y1 - y0) / 0.36))
	for i := 1; i <= steps; i++ {
		if broken && rng.nextF() < 0.16 {
			continue
		}
		ry := y0 + float64(i)*0.36
		if ry > y1-0.12 {
			break
		}
		sub.addTube(local(0, ry, -railW*0.5), local(0, ry, railW*0.5), 0.02, 0.02, 6, true, true)
	}

	// Standoff brackets back toward the silo wall.
	for ry := y0 + 1.2; ry < y1; ry += 2.2 {
		sub.addOrientedBox(local(-0.28, ry, -railW*0.5), local(0, ry, -railW*0.5), 0.04, 0.04)
		sub.addOrientedBox(local(-0.28, ry, railW*0.5), local(0, ry, railW*0.5), 0.04, 0.04)
	}

	// Safety cage hoops starting 2.2m above base.
	cageStart := y0 + 2.2
	if cageStart < y1-0.4 {
		cageR := 0.42
		cageCenter := local(0.36, 0, 0)
		ccX, ccZ := float64(cageCenter.X), float64(cageCenter.Z)
		for ry := cageStart; ry <= y1-0.1; ry += 1.05 {
			if broken && rng.nextF() < 0.22 {
				continue
			}
			sub.addTorusRing(ccX, ry, ccZ, cageR, 0.022, 12, 5)
		}
		// 3 vertical cage bars along the outer arc.
		for _, a := range [3]float64{-0.75, 0, 0.75} {
			bx := ccX + cageR*math.Cos(yaw+a)
			bz := ccZ + cageR*math.Sin(yaw+a)
			sub.addTube(msloV3(bx, cageStart, bz), msloV3(bx, y1, bz), 0.018, 0.018, 5, true, true)
		}
	}
}

func msloAddRoofRail(sub *msloSubmesh, cx, y, cz, radius float64, posts int) {
	railH := 0.95
	for i := 0; i < posts; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(posts)
		a1 := float64(i+1) * 2 * math.Pi / float64(posts)
		x0, z0 := cx+radius*math.Cos(a0), cz+radius*math.Sin(a0)
		x1, z1 := cx+radius*math.Cos(a1), cz+radius*math.Sin(a1)
		sub.addTube(msloV3(x0, y, z0), msloV3(x0, y+railH, z0), 0.026, 0.026, 6, true, true)
		sub.addTube(msloV3(x0, y+railH, z0), msloV3(x1, y+railH, z1), 0.024, 0.024, 6, true, true)
		sub.addTube(msloV3(x0, y+railH*0.5, z0), msloV3(x1, y+railH*0.5, z1), 0.018, 0.018, 6, true, true)
	}
}

func msloAddBoxRail(sub *msloSubmesh, cx, y, cz, w, d, h float64) {
	corners := [4][2]float64{
		{cx - w*0.5, cz - d*0.5},
		{cx + w*0.5, cz - d*0.5},
		{cx + w*0.5, cz + d*0.5},
		{cx - w*0.5, cz + d*0.5},
	}
	for i := 0; i < 4; i++ {
		n := (i + 1) % 4
		sub.addTube(msloV3(corners[i][0], y, corners[i][1]), msloV3(corners[i][0], y+h, corners[i][1]), 0.028, 0.028, 6, true, true)
		sub.addTube(msloV3(corners[i][0], y+h, corners[i][1]), msloV3(corners[n][0], y+h, corners[n][1]), 0.024, 0.024, 6, true, true)
		sub.addTube(msloV3(corners[i][0], y+h*0.5, corners[i][1]), msloV3(corners[n][0], y+h*0.5, corners[n][1]), 0.018, 0.018, 6, true, true)
	}
}

func msloAddCatwalkBridge(steel, hazard *msloSubmesh, x0, x1, y, z, width float64) {
	if x1 <= x0+0.1 {
		return
	}
	cx := (x0 + x1) * 0.5
	length := x1 - x0
	halfW := width * 0.5
	railH := 1.0

	// Catwalk grating deck and side toe-boards.
	steel.addBox(cx, y, z, length, 0.12, width)
	hazard.addBox(cx, y+0.12, z+halfW, length, 0.14, 0.05)
	hazard.addBox(cx, y+0.12, z-halfW, length, 0.14, 0.05)

	// Guardrail posts and top/mid rails on both sides.
	posts := int(math.Max(2, math.Round(length/1.2))) + 1
	for _, side := range [2]float64{-halfW, halfW} {
		steel.addTube(msloV3(x0, y+railH, z+side), msloV3(x1, y+railH, z+side), 0.03, 0.03, 6, true, true)
		steel.addTube(msloV3(x0, y+railH*0.55, z+side), msloV3(x1, y+railH*0.55, z+side), 0.022, 0.022, 6, true, true)
		for p := 0; p < posts; p++ {
			px := x0 + length*float64(p)/float64(posts-1)
			steel.addTube(msloV3(px, y+0.06, z+side), msloV3(px, y+railH, z+side), 0.028, 0.028, 6, true, true)
		}
	}
}

func msloAddSpiralStairs(steel, hazard *msloSubmesh, cx, y0, y1, innerR, stairW float64, steps int, totalAngle float64) {
	outerR := innerR + stairW
	railH := 0.95
	var prevPostTop math3d.Vec3
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		ang := t * totalAngle
		y := y0 + t*(y1-y0)
		midR := innerR + stairW*0.5
		sx := cx + midR*math.Cos(ang)
		sz := midR * math.Sin(ang)

		// Step tread oriented radially.
		pIn := msloV3(cx+innerR*math.Cos(ang), y, innerR*math.Sin(ang))
		pOut := msloV3(cx+outerR*math.Cos(ang), y, outerR*math.Sin(ang))
		steel.addOrientedBox(pIn, pOut, 0.26, 0.06)

		// Outer handrail post and continuous handrail segment.
		postBot := msloV3(cx+outerR*math.Cos(ang), y, outerR*math.Sin(ang))
		postTop := msloV3(cx+outerR*math.Cos(ang), y+railH, outerR*math.Sin(ang))
		if i%2 == 0 || i == steps-1 {
			steel.addTube(postBot, postTop, 0.024, 0.024, 6, true, true)
		}
		if i > 0 {
			hazard.addTube(prevPostTop, postTop, 0.026, 0.026, 6, true, true)
		}
		prevPostTop = postTop
		_ = sx
		_ = sz
	}
}

// ---------------------------------------------------------------------------
// Submesh Primitives
// ---------------------------------------------------------------------------

type msloSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msloSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *msloSubmesh) addQuad(a, b, c, d math3d.Vec3, uvA, uvB, uvC, uvD math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := msloNormalize3(msloCross3(ab, ac))
	ia := s.addVertex(a, n, uvA)
	ib := s.addVertex(b, n, uvB)
	ic := s.addVertex(c, n, uvC)
	id := s.addVertex(d, n, uvD)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *msloSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	u0, u1 := math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}
	u2, u3 := math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1}

	// +Z
	s.addQuad(msloV3(x0, y0, z1), msloV3(x1, y0, z1), msloV3(x1, y1, z1), msloV3(x0, y1, z1), u0, u1, u2, u3)
	// -Z
	s.addQuad(msloV3(x1, y0, z0), msloV3(x0, y0, z0), msloV3(x0, y1, z0), msloV3(x1, y1, z0), u0, u1, u2, u3)
	// +X
	s.addQuad(msloV3(x1, y0, z1), msloV3(x1, y0, z0), msloV3(x1, y1, z0), msloV3(x1, y1, z1), u0, u1, u2, u3)
	// -X
	s.addQuad(msloV3(x0, y0, z0), msloV3(x0, y0, z1), msloV3(x0, y1, z1), msloV3(x0, y1, z0), u0, u1, u2, u3)
	// +Y
	s.addQuad(msloV3(x0, y1, z1), msloV3(x1, y1, z1), msloV3(x1, y1, z0), msloV3(x0, y1, z0), u0, u1, u2, u3)
	// -Y
	s.addQuad(msloV3(x0, y0, z0), msloV3(x1, y0, z0), msloV3(x1, y0, z1), msloV3(x0, y0, z1), u0, u1, u2, u3)
}

func (s *msloSubmesh) addOrientedBox(p0, p1 math3d.Vec3, w, h float64) {
	dir := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	if msloLen3(dir) < 1e-6 {
		return
	}
	fwd := msloNormalize3(dir)
	upRef := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		upRef = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := msloNormalize3(msloCross3(fwd, upRef))
	up := msloNormalize3(msloCross3(right, fwd))

	hw, hh := float32(w*0.5), float32(h*0.5)
	corner := func(base math3d.Vec3, sx, sy float32) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + right.X*sx*hw + up.X*sy*hh,
			Y: base.Y + right.Y*sx*hw + up.Y*sy*hh,
			Z: base.Z + right.Z*sx*hw + up.Z*sy*hh,
		}
	}

	a0, b0, c0, d0 := corner(p0, -1, -1), corner(p0, 1, -1), corner(p0, 1, 1), corner(p0, -1, 1)
	a1, b1, c1, d1 := corner(p1, -1, -1), corner(p1, 1, -1), corner(p1, 1, 1), corner(p1, -1, 1)
	u0, u1 := math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}
	u2, u3 := math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1}

	s.addQuad(a0, a1, b1, b0, u0, u1, u2, u3)
	s.addQuad(b0, b1, c1, c0, u0, u1, u2, u3)
	s.addQuad(c0, c1, d1, d0, u0, u1, u2, u3)
	s.addQuad(d0, d1, a1, a0, u0, u1, u2, u3)
	s.addQuad(a0, b0, c0, d0, u0, u1, u2, u3)
	s.addQuad(d1, c1, b1, a1, u0, u1, u2, u3)
}

func (s *msloSubmesh) addCylinder(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	baseIdx := uint32(len(s.positions))
	dy := y1 - y0
	dr := rBot - rTop
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
		s.addVertex(msloV3(cx+rBot*ca, y0, cz+rBot*sa), n, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(msloV3(cx+rTop*ca, y1, cz+rTop*sa), n, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		center := s.addVertex(msloV3(cx, y1, cz), math3d.Vec3{X: 0, Y: 1, Z: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(msloV3(cx+rTop*ca, y1, cz+rTop*sa), math3d.Vec3{X: 0, Y: 1, Z: 0}, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		center := s.addVertex(msloV3(cx, y0, cz), math3d.Vec3{X: 0, Y: -1, Z: 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex(msloV3(cx+rBot*ca, y0, cz+rBot*sa), math3d.Vec3{X: 0, Y: -1, Z: 0}, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (s *msloSubmesh) addCorrugatedCylinder(cx, y0, y1, cz, radius float64, segs, waves int, amp float64) {
	rings := waves * 2
	if rings < 4 {
		rings = 4
	}
	baseIdx := uint32(len(s.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		y := y0 + v*(y1-y0)
		rad := radius + amp*math.Sin(v*float64(waves)*2*math.Pi)
		drdv := amp * float64(waves) * 2 * math.Pi * math.Cos(v*float64(waves)*2*math.Pi) / (y1 - y0)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := msloNormalize3(math3d.Vec3{X: float32(ca), Y: float32(-drdv), Z: float32(sa)})
			s.addVertex(msloV3(cx+rad*ca, y, cz+rad*sa), n, math3d.Vec2{X: float32(u * 4.0), Y: float32(v * 4.0)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			i0 := baseIdx + uint32(r)*stride + uint32(i)
			i1 := i0 + stride
			i2 := i0 + 1
			i3 := i1 + 1
			s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
		}
	}
}

func (s *msloSubmesh) addDome(cx, baseY, cz, radius, height float64, segs, rings int, ribbed bool) {
	if segs < 4 || rings < 2 {
		return
	}
	baseIdx := uint32(len(s.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5)
		ringR := radius * math.Cos(phi)
		ringY := baseY + height*math.Sin(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ribBump := 0.0
			if ribbed && r < rings {
				ribBump = 0.03 * math.Abs(math.Sin(ang*float64(segs)*0.25))
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := msloV3(cx+(ringR+ribBump)*ca, ringY, cz+(ringR+ribBump)*sa)
			n := msloNormalize3(math3d.Vec3{
				X: float32(ca * math.Cos(phi) / math.Max(radius, 1e-4)),
				Y: float32(math.Sin(phi) / math.Max(height, 1e-4)),
				Z: float32(sa * math.Cos(phi) / math.Max(radius, 1e-4)),
			})
			s.addVertex(p, n, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			i0 := baseIdx + uint32(r)*stride + uint32(i)
			i1 := i0 + stride
			i2 := i0 + 1
			i3 := i1 + 1
			s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
		}
	}
}

func (s *msloSubmesh) addTorusRing(cx, cy, cz, majorR, tubeR float64, majorSegs, tubeSegs int) {
	if majorSegs < 4 || tubeSegs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + tubeR*cp
			p := msloV3(cx+r*ct, cy+tubeR*sp, cz+r*st)
			n := msloNormalize3(math3d.Vec3{X: float32(cp * ct), Y: float32(sp), Z: float32(cp * st)})
			s.addVertex(p, n, math3d.Vec2{X: float32(u * 4.0), Y: float32(v)})
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := baseIdx + uint32(i)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i0 + 1
			i3 := i1 + 1
			s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
		}
	}
}

func (s *msloSubmesh) addTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	dir := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	if msloLen3(dir) < 1e-6 {
		return
	}
	axis := msloNormalize3(dir)
	upRef := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.95 {
		upRef = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := msloNormalize3(msloCross3(axis, upRef))
	vAxis := msloNormalize3(msloCross3(axis, uAxis))

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := math3d.Vec3{
			X: uAxis.X*ca + vAxis.X*sa,
			Y: uAxis.Y*ca + vAxis.Y*sa,
			Z: uAxis.Z*ca + vAxis.Z*sa,
		}
		v0 := math3d.Vec3{
			X: p0.X + radDir.X*float32(r0),
			Y: p0.Y + radDir.Y*float32(r0),
			Z: p0.Z + radDir.Z*float32(r0),
		}
		v1 := math3d.Vec3{
			X: p1.X + radDir.X*float32(r1),
			Y: p1.Y + radDir.Y*float32(r1),
			Z: p1.Z + radDir.Z*float32(r1),
		}
		s.addVertex(v0, radDir, math3d.Vec2{X: float32(u), Y: 0})
		s.addVertex(v1, radDir, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}
	if cap0 && r0 > 1e-6 {
		n := math3d.Vec3{X: -axis.X, Y: -axis.Y, Z: -axis.Z}
		cIdx := s.addVertex(p0, n, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			v := math3d.Vec3{
				X: p0.X + (uAxis.X*ca+vAxis.X*sa)*float32(r0),
				Y: p0.Y + (uAxis.Y*ca+vAxis.Y*sa)*float32(r0),
				Z: p0.Z + (uAxis.Z*ca+vAxis.Z*sa)*float32(r0),
			}
			s.addVertex(v, n, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ring+uint32(i+1), ring+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVertex(p1, axis, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			v := math3d.Vec3{
				X: p1.X + (uAxis.X*ca+vAxis.X*sa)*float32(r1),
				Y: p1.Y + (uAxis.Y*ca+vAxis.Y*sa)*float32(r1),
				Z: p1.Z + (uAxis.Z*ca+vAxis.Z*sa)*float32(r1),
			}
			s.addVertex(v, axis, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ring+uint32(i), ring+uint32(i+1))
		}
	}
}

// ---------------------------------------------------------------------------
// Scaling, Grounding, Math, RNG & Atomic File Helpers
// ---------------------------------------------------------------------------

func msloScaleAndGround(subs []*msloSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sc := float32(scale)
	offY := float32(minY)
	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * sc,
				Y: (p.Y - offY) * sc,
				Z: p.Z * sc,
			}
		}
	}
}

type msloRNG struct {
	state uint64
}

func msloNewRNG(seed int64) *msloRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msloRNG{state: s}
}

func (r *msloRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *msloRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msloRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func msloV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msloLerpV3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	tf := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*tf,
		Y: a.Y + (b.Y-a.Y)*tf,
		Z: a.Z + (b.Z-a.Z)*tf,
	}
}

func msloCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msloLen3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func msloNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := msloLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func msloSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func msloSRGBVec4(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: msloSRGBToLinear(r),
		Y: msloSRGBToLinear(g),
		Z: msloSRGBToLinear(b),
		W: 1.0,
	}
}

func msloCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func msloWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsilo-*.tmp")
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
