package meshlo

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

var MeshlockerCommand = &clikit.Command{
	Name:    "meshlocker",
	Summary: "Generate procedural school, gym, station, military, parcel, and horror locker bank GLBs",
	Define:  mlckrDefine,
}

const (
	mlckrDefaultPreset = "school"
	mlckrDefaultScale  = 1.0
	mlckrDefaultBays   = 4
	mlckrMinBays       = 2
	mlckrMaxBays       = 6
	mlckrDefaultSeed   = int64(1)
)

type mlckrOptions struct {
	preset  string
	scale   float64
	bays    int
	openBay int
	bench   bool
	color   string
	seed    int64
}

type mlckrReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Bays      int        `json:"bays"`
	OpenBay   int        `json:"openBay"`
	Bench     bool       `json:"bench"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlckrResult struct {
	clikit.Result
	mlckrReport
}

func mlckrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		bays    int
		openBay int
		bench   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mlckrDefaultPreset, "locker `style`: school, gym, station, military, parcel, or horror")
	fs.Float64Var(&scale, "scale", mlckrDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&bays, "bays", mlckrDefaultBays, "number of side-by-side locker `bays` (2..6)")
	fs.IntVar(&openBay, "open-bay", 0, "1-based index of locker door swung open (`0..6`, 0 = all closed)")
	fs.BoolVar(&bench, "bench", false, "include wooden locker-room bench in front")
	fs.StringVar(&color, "color", "", "locker finish `color`: blue, gray, red, green, olive, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mlckrDefaultSeed, "deterministic PRNG `seed` for hardware, prop, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh locker takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh locker needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mlckrValidPreset(preset) {
			return clikit.Usagef("-style must be school, gym, station, military, parcel, or horror, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if bays < mlckrMinBays || bays > mlckrMaxBays {
			return clikit.Usagef("-bays must be in [%d, %d], got %d", mlckrMinBays, mlckrMaxBays, bays)
		}
		if openBay < 0 || openBay > mlckrMaxBays {
			return clikit.Usagef("-open-bay must be in [0, %d], got %d", mlckrMaxBays, openBay)
		}
		if openBay > bays {
			return clikit.Usagef("-open-bay (%d) cannot exceed -bays (%d)", openBay, bays)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color == "" {
			color = mlckrDefaultColorForPreset(preset)
		} else if !mlckrValidColor(color) {
			return clikit.Usagef("-color must be blue, gray, red, green, olive, or rusted, got %q", color)
		}

		opts := mlckrOptions{
			preset:  preset,
			scale:   scale,
			bays:    bays,
			openBay: openBay,
			bench:   bench || preset == "gym",
			color:   color,
			seed:    seed,
		}

		rep, err := mlckrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlckrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlocker"},
			mlckrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, bays=%d, openBay=%d, bench=%t, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Bays, rep.OpenBay, rep.Bench, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlckrValidPreset(p string) bool {
	switch p {
	case "school", "gym", "station", "military", "parcel", "horror":
		return true
	default:
		return false
	}
}

func mlckrValidColor(c string) bool {
	switch c {
	case "blue", "gray", "red", "green", "olive", "rusted":
		return true
	default:
		return false
	}
}

func mlckrDefaultColorForPreset(preset string) string {
	switch preset {
	case "gym":
		return "gray"
	case "station":
		return "red"
	case "military":
		return "olive"
	case "parcel":
		return "green"
	case "horror":
		return "rusted"
	default:
		return "blue"
	}
}

type mlckrMaterialSpec struct {
	name      string
	baseColor math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

func mlckrBodyColorSpec(color string) (math3d.Vec4, float32, float32) {
	switch color {
	case "gray":
		return mlckrLinearRGBA(0x6d, 0x76, 0x80), 0.44, 0.56
	case "red":
		return mlckrLinearRGBA(0x9a, 0x2e, 0x32), 0.42, 0.48
	case "green":
		return mlckrLinearRGBA(0x2f, 0x6b, 0x54), 0.40, 0.46
	case "olive":
		return mlckrLinearRGBA(0x4c, 0x58, 0x3a), 0.56, 0.44
	case "rusted":
		return mlckrLinearRGBA(0x5b, 0x3b, 0x2c), 0.82, 0.34
	default: // blue
		return mlckrLinearRGBA(0x32, 0x55, 0x7a), 0.42, 0.52
	}
}

type mlckrParts struct {
	body      mlckrMeshBuf
	chrome    mlckrMeshBuf
	plate     mlckrMeshBuf
	interior  mlckrMeshBuf
	benchWood mlckrMeshBuf
	accent    mlckrMeshBuf
}

func mlckrBuild(opts mlckrOptions) (*scenemodel.Built, mlckrReport, error) {
	rng := mlckrNewRNG(opts.seed)
	var parts mlckrParts

	var totalW, totalD float64
	switch opts.preset {
	case "school":
		totalW, totalD = mlckrBuildSchool(opts, rng, &parts)
	case "gym":
		totalW, totalD = mlckrBuildGym(opts, rng, &parts)
	case "station":
		totalW, totalD = mlckrBuildStation(opts, rng, &parts)
	case "military":
		totalW, totalD = mlckrBuildMilitary(opts, rng, &parts)
	case "parcel":
		totalW, totalD = mlckrBuildParcel(opts, rng, &parts)
	case "horror":
		totalW, totalD = mlckrBuildHorror(opts, rng, &parts)
	default:
		return nil, mlckrReport{}, fmt.Errorf("gen mesh locker: unknown style %q", opts.preset)
	}

	if opts.bench {
		mlckrAddLockerBench(&parts, totalW, totalD, opts.preset == "horror", rng)
	}

	// Uniform scale and ground cleanly on y = 0.
	bufs := []*mlckrMeshBuf{
		&parts.body,
		&parts.chrome,
		&parts.plate,
		&parts.interior,
		&parts.benchWood,
		&parts.accent,
	}
	minY := math.Inf(1)
	for _, b := range bufs {
		for _, p := range b.positions {
			y := float64(p.Y) * opts.scale
			if y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	for _, b := range bufs {
		for i := range b.positions {
			p := b.positions[i]
			b.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) * opts.scale),
				Y: float32(float64(p.Y)*opts.scale - minY),
				Z: float32(float64(p.Z) * opts.scale),
			}
		}
	}

	bodyRGBA, bodyRough, bodyMetal := mlckrBodyColorSpec(opts.color)
	accentRGBA := mlckrLinearRGBA(0xd6, 0x3b, 0x36)
	accentEmissive := math3d.Vec3{}
	accentRough := float32(0.35)
	if opts.preset == "station" {
		accentRGBA = mlckrLinearRGBA(0x2e, 0xc4, 0x6a)
		accentEmissive = math3d.Vec3{X: 0.08, Y: 0.42, Z: 0.16}
		accentRough = 0.25
	} else if opts.preset == "parcel" {
		accentRGBA = mlckrLinearRGBA(0x3a, 0x9b, 0xd8)
		accentEmissive = math3d.Vec3{X: 0.12, Y: 0.44, Z: 0.68}
		accentRough = 0.20
	}

	chromeRough := float32(0.22)
	chromeMetal := float32(0.90)
	chromeRGBA := mlckrLinearRGBA(0xc6, 0xcc, 0xd2)
	if opts.preset == "horror" {
		chromeRough = 0.68
		chromeMetal = 0.62
		chromeRGBA = mlckrLinearRGBA(0x7c, 0x6d, 0x62)
	}

	slots := []struct {
		spec mlckrMaterialSpec
		buf  *mlckrMeshBuf
	}{
		{
			spec: mlckrMaterialSpec{
				name:      "locker_body",
				baseColor: bodyRGBA,
				roughness: bodyRough,
				metallic:  bodyMetal,
			},
			buf: &parts.body,
		},
		{
			spec: mlckrMaterialSpec{
				name:      "chrome_hardware",
				baseColor: chromeRGBA,
				roughness: chromeRough,
				metallic:  chromeMetal,
			},
			buf: &parts.chrome,
		},
		{
			spec: mlckrMaterialSpec{
				name:      "number_plate",
				baseColor: mlckrLinearRGBA(0xd4, 0xd8, 0xdc),
				roughness: 0.34,
				metallic:  0.78,
			},
			buf: &parts.plate,
		},
		{
			spec: mlckrMaterialSpec{
				name:      "interior_gear",
				baseColor: mlckrLinearRGBA(0x7a, 0x5c, 0x42),
				roughness: 0.78,
				metallic:  0.06,
			},
			buf: &parts.interior,
		},
		{
			spec: mlckrMaterialSpec{
				name:      "bench_wood",
				baseColor: mlckrLinearRGBA(0x9a, 0x6d, 0x43),
				roughness: 0.58,
				metallic:  0.02,
			},
			buf: &parts.benchWood,
		},
		{
			spec: mlckrMaterialSpec{
				name:      "indicator_accent",
				baseColor: accentRGBA,
				roughness: accentRough,
				metallic:  0.15,
				emissive:  accentEmissive,
			},
			buf: &parts.accent,
		},
	}

	modelParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.buf.positions) == 0 || len(sl.buf.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.buf.positions,
			Normals:   sl.buf.normals,
			UVs:       sl.buf.uvs,
			Indices:   authorwinding.WithArea(sl.buf.positions, sl.buf.indices),
		})
		for _, v := range mesh.Positions {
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
		idx := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.spec.name,
				BaseColor: sl.spec.baseColor,
				Roughness: sl.spec.roughness,
				Metallic:  sl.spec.metallic,
				Emissive:  sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	nodeName := "locker_" + opts.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mlckrReport{}, fmt.Errorf("gen mesh locker: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	rep := mlckrReport{
		Preset:    opts.preset,
		Scale:     opts.scale,
		Bays:      opts.bays,
		OpenBay:   opts.openBay,
		Bench:     opts.bench,
		Color:     opts.color,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(modelParts),
		Materials: matNames,
		BoundsMin: mlckrCleanVec3(bMin),
		BoundsMax: mlckrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlckrWriteGLB(outPath string, opts mlckrOptions) (mlckrReport, error) {
	built, rep, err := mlckrBuild(opts)
	if err != nil {
		return mlckrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlckrReport{}, fmt.Errorf("gen mesh locker: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlckrReport{}, fmt.Errorf("gen mesh locker: mkdir: %w", err)
	}
	if err := mlckrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlckrReport{}, fmt.Errorf("gen mesh locker: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Preset builders
// =============================================================================

func mlckrBuildSchool(opts mlckrOptions, rng *mlckrRNG, p *mlckrParts) (float64, float64) {
	bayW := 0.34
	depth := 0.42
	plinthH := 0.10
	bodyH := 1.74
	wallT := 0.016
	totalW := float64(opts.bays) * bayW

	// Recessed kick-base plinth.
	p.body.addBox(0, plinthH*0.5, -0.012, totalW-0.01, plinthH, depth-0.024)
	// Back panel, bottom floor, top ceiling, sloped dust hood.
	p.body.addBox(0, plinthH+bodyH*0.5, -depth*0.5+wallT*0.5, totalW, bodyH, wallT)
	p.body.addBox(0, plinthH+wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBox(0, plinthH+bodyH-wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBoxTiltedX(0, plinthH+bodyH+0.035, -0.01, totalW+0.01, 0.022, depth+0.02, 0.16)

	// Side & divider walls.
	for i := 0; i <= opts.bays; i++ {
		wx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			wx += wallT * 0.5
		} else if i == opts.bays {
			wx -= wallT * 0.5
		}
		p.body.addBox(wx, plinthH+bodyH*0.5, 0, wallT, bodyH, depth)
	}

	frontZ := depth * 0.5
	for i := 0; i < opts.bays; i++ {
		cx := -totalW*0.5 + (float64(i)+0.5)*bayW
		innerW := bayW - wallT*1.4

		// Interior upper textbook shelf and coat rod.
		shelfY := plinthH + bodyH*0.76
		p.interior.addBox(cx, shelfY, -0.01, innerW, 0.014, depth-wallT*2.2)
		p.chrome.addCylinderX(cx-innerW*0.46, shelfY-0.06, -0.02, 0.008, innerW*0.92, 8)

		// Stacked textbooks on shelf and backpack on locker floor.
		mlckrAddTextbooks(p, cx, shelfY+0.007, -0.02, innerW*0.72, rng)
		mlckrAddBackpack(p, cx, plinthH+wallT, -0.02, innerW*0.64, rng)

		// Door pivoted at left hinge.
		hingeX := cx - innerW*0.5 + 0.004
		hingeZ := frontZ - 0.008
		yaw := 0.0
		if opts.openBay == i+1 {
			yaw = -1.25 // ~72 deg open outward
		}
		mlckrAddSchoolDoor(p, hingeX, hingeZ, innerW, plinthH+wallT, bodyH-wallT*2, yaw, opts.openBay != i+1, false, rng)
	}

	return totalW, depth
}

func mlckrBuildGym(opts mlckrOptions, rng *mlckrRNG, p *mlckrParts) (float64, float64) {
	bayW := 0.42
	depth := 0.46
	plinthH := 0.12
	bodyH := 1.78
	wallT := 0.018
	totalW := float64(opts.bays) * bayW

	// Raised steel legs/plinth rails so air circulates under gym lockers.
	p.chrome.addBox(0, plinthH*0.5, depth*0.38, totalW-0.02, plinthH, 0.03)
	p.chrome.addBox(0, plinthH*0.5, -depth*0.38, totalW-0.02, plinthH, 0.03)
	for i := 0; i <= opts.bays; i++ {
		lx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			lx += 0.02
		} else if i == opts.bays {
			lx -= 0.02
		}
		p.chrome.addBox(lx, plinthH*0.5, 0, 0.028, plinthH, depth-0.04)
	}

	// Carcass.
	p.body.addBox(0, plinthH+bodyH*0.5, -depth*0.5+wallT*0.5, totalW, bodyH, wallT)
	p.body.addBox(0, plinthH+wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBox(0, plinthH+bodyH-wallT*0.5, 0, totalW, wallT, depth)

	for i := 0; i <= opts.bays; i++ {
		wx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			wx += wallT * 0.5
		} else if i == opts.bays {
			wx -= wallT * 0.5
		}
		p.body.addBox(wx, plinthH+bodyH*0.5, 0, wallT, bodyH, depth)
	}

	frontZ := depth * 0.5
	for i := 0; i < opts.bays; i++ {
		cx := -totalW*0.5 + (float64(i)+0.5)*bayW
		innerW := bayW - wallT*1.4

		// Upper shelf + coat rod + gym duffle bag on floor.
		shelfY := plinthH + bodyH*0.78
		p.interior.addBox(cx, shelfY, -0.01, innerW, 0.016, depth-wallT*2.2)
		p.chrome.addCylinderX(cx-innerW*0.46, shelfY-0.07, -0.02, 0.009, innerW*0.92, 8)
		mlckrAddGymDuffle(p, cx, plinthH+wallT, -0.02, innerW*0.76, rng)

		hingeX := cx - innerW*0.5 + 0.005
		hingeZ := frontZ - 0.008
		yaw := 0.0
		if opts.openBay == i+1 {
			yaw = -1.28
		}
		// Gym door has extra middle louvers for heavy athletic ventilation.
		mlckrAddGymDoor(p, hingeX, hingeZ, innerW, plinthH+wallT, bodyH-wallT*2, yaw, opts.openBay != i+1, rng)
	}

	return totalW, depth
}

func mlckrBuildStation(opts mlckrOptions, rng *mlckrRNG, p *mlckrParts) (float64, float64) {
	bayW := 0.44
	depth := 0.58
	plinthH := 0.09
	bodyH := 1.86
	wallT := 0.018
	totalW := float64(opts.bays) * bayW

	// Plinth, carcass, and overhead station header fascia.
	p.body.addBox(0, plinthH*0.5, -0.01, totalW, plinthH, depth-0.02)
	p.body.addBox(0, plinthH+bodyH*0.5, -depth*0.5+wallT*0.5, totalW, bodyH, wallT)
	p.body.addBox(0, plinthH+wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBox(0, plinthH+bodyH-wallT*0.5, 0, totalW, wallT, depth)
	p.plate.addBox(0, plinthH+bodyH+0.06, depth*0.04, totalW+0.02, 0.12, depth*0.96)

	for i := 0; i <= opts.bays; i++ {
		wx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			wx += wallT * 0.5
		} else if i == opts.bays {
			wx -= wallT * 0.5
		}
		p.body.addBox(wx, plinthH+bodyH*0.5, 0, wallT, bodyH, depth)
	}

	// 3-tier heights: large bottom suitcase tier (0.76m), medium mid tier (0.58m), compact top tier (0.48m).
	tierHeights := [3]float64{0.76, 0.58, bodyH - 0.76 - 0.58}
	frontZ := depth * 0.5

	for i := 0; i < opts.bays; i++ {
		cx := -totalW*0.5 + (float64(i)+0.5)*bayW
		innerW := bayW - wallT*1.4
		curY := plinthH + wallT

		for tier := 0; tier < 3; tier++ {
			th := tierHeights[tier]
			if tier > 0 {
				p.body.addBox(cx, curY-wallT*0.5, 0, innerW, wallT, depth-wallT)
			}
			doorH := th - wallT*1.2
			hingeX := cx - innerW*0.5 + 0.005
			hingeZ := frontZ - 0.008
			yaw := 0.0
			if opts.openBay == i+1 && tier == 1 {
				yaw = -1.20
			}

			// Stored travel suitcase inside compartment.
			if tier == 0 || (opts.openBay == i+1 && tier == 1) {
				mlckrAddSuitcase(p, cx, curY, -0.04, innerW*0.72, doorH*0.65)
			}

			occupied := rng.float64() > 0.45
			mlckrAddStationDoor(p, hingeX, hingeZ, innerW, curY, doorH, yaw, occupied)
			curY += th
		}
	}

	return totalW, depth
}

func mlckrBuildMilitary(opts mlckrOptions, rng *mlckrRNG, p *mlckrParts) (float64, float64) {
	bayW := 0.58
	depth := 0.54
	plinthH := 0.08
	bodyH := 1.90
	wallT := 0.022
	totalW := float64(opts.bays) * bayW

	// Heavy steel plinth and carcass with reinforced corner gussets.
	p.body.addBox(0, plinthH*0.5, 0, totalW, plinthH, depth)
	p.body.addBox(0, plinthH+bodyH*0.5, -depth*0.5+wallT*0.5, totalW, bodyH, wallT)
	p.body.addBox(0, plinthH+wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBox(0, plinthH+bodyH-wallT*0.5, 0, totalW, wallT, depth)

	// Corner reinforcement strips.
	for _, sx := range []float64{-totalW*0.5 + 0.015, totalW*0.5 - 0.015} {
		p.chrome.addBox(sx, plinthH+bodyH*0.5, depth*0.5-0.015, 0.028, bodyH, 0.028)
		p.chrome.addBox(sx, plinthH+bodyH*0.5, -depth*0.5+0.015, 0.028, bodyH, 0.028)
	}

	for i := 0; i <= opts.bays; i++ {
		wx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			wx += wallT * 0.5
		} else if i == opts.bays {
			wx -= wallT * 0.5
		}
		p.body.addBox(wx, plinthH+bodyH*0.5, 0, wallT, bodyH, depth)
	}

	frontZ := depth * 0.5
	for i := 0; i < opts.bays; i++ {
		cx := -totalW*0.5 + (float64(i)+0.5)*bayW
		innerW := bayW - wallT*1.4

		// Interior helmet shelf, steel combat helmet, hanging coat rod, and footlocker.
		shelfY := plinthH + bodyH*0.76
		p.interior.addBox(cx, shelfY, -0.01, innerW, 0.018, depth-wallT*2.2)
		p.interior.addHemisphere(cx-innerW*0.16, shelfY+0.01, -0.03, 0.125, 12)
		p.chrome.addCylinderX(cx-innerW*0.46, shelfY-0.08, -0.03, 0.011, innerW*0.92, 10)
		// Footlocker chest on interior floor.
		mlckrAddFootlocker(p, cx, plinthH+wallT, -0.03, innerW*0.80, 0.28, depth*0.64)

		// Double-leaf doors.
		leafW := innerW*0.5 - 0.004
		doorY := plinthH + wallT
		doorH := bodyH - wallT*2
		leftYaw := 0.0
		rightYaw := 0.0
		if opts.openBay == i+1 {
			leftYaw = -1.22
			rightYaw = 1.15
		}
		mlckrAddMilitaryLeaf(p, cx-innerW*0.5+0.004, frontZ-0.008, leafW, doorY, doorH, leftYaw, true, opts.openBay != i+1, rng)
		mlckrAddMilitaryLeaf(p, cx+innerW*0.5-0.004, frontZ-0.008, leafW, doorY, doorH, rightYaw, false, false, rng)
	}

	return totalW, depth
}

func mlckrBuildParcel(opts mlckrOptions, rng *mlckrRNG, p *mlckrParts) (float64, float64) {
	bayW := 0.44
	depth := 0.52
	plinthH := 0.10
	bodyH := 1.92
	wallT := 0.018
	totalW := float64(opts.bays) * bayW

	// Weather canopy hood and sleek modular body.
	p.body.addBox(0, plinthH*0.5, 0, totalW, plinthH, depth)
	p.body.addBox(0, plinthH+bodyH*0.5, -depth*0.5+wallT*0.5, totalW, bodyH, wallT)
	p.body.addBox(0, plinthH+wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBox(0, plinthH+bodyH-wallT*0.5, 0, totalW, wallT, depth)
	p.plate.addBox(0, plinthH+bodyH+0.035, 0.08, totalW+0.04, 0.06, depth+0.18)

	for i := 0; i <= opts.bays; i++ {
		wx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			wx += wallT * 0.5
		} else if i == opts.bays {
			wx -= wallT * 0.5
		}
		p.body.addBox(wx, plinthH+bodyH*0.5, 0, wallT, bodyH, depth)
	}

	// Kiosk bay is the center column (avoiding openBay if possible).
	kioskBay := opts.bays / 2
	if opts.openBay == kioskBay+1 {
		kioskBay = (kioskBay + 1) % opts.bays
	}

	frontZ := depth * 0.5
	for i := 0; i < opts.bays; i++ {
		cx := -totalW*0.5 + (float64(i)+0.5)*bayW
		innerW := bayW - wallT*1.4

		if i == kioskBay {
			// Full flush front panel with recessed illuminated touchscreen, barcode scanner, and card reader.
			p.body.addBox(cx, plinthH+bodyH*0.5, frontZ-0.01, innerW, bodyH-wallT*2, 0.02)
			screenY := plinthH + bodyH*0.64
			p.plate.addBox(cx, screenY, frontZ+0.004, innerW*0.76, 0.36, 0.018)
			p.accent.addBox(cx, screenY, frontZ+0.012, innerW*0.66, 0.28, 0.008)
			// Scanner window & payment pad below screen.
			p.chrome.addBox(cx-innerW*0.18, screenY-0.28, frontZ+0.008, innerW*0.28, 0.10, 0.016)
			p.plate.addBox(cx+innerW*0.18, screenY-0.28, frontZ+0.008, innerW*0.26, 0.14, 0.016)
			continue
		}

		// Varied compartment door heights: large bottom, two medium, two small top mail slots.
		compHeights := []float64{0.62, 0.42, 0.36, 0.26, bodyH - 0.62 - 0.42 - 0.36 - 0.26}
		curY := plinthH + wallT
		for c, ch := range compHeights {
			if c > 0 {
				p.body.addBox(cx, curY-wallT*0.5, 0, innerW, wallT, depth-wallT)
			}
			doorH := ch - wallT*1.2
			hingeX := cx - innerW*0.5 + 0.005
			hingeZ := frontZ - 0.008
			yaw := 0.0
			if opts.openBay == i+1 && c == 1 {
				yaw = -1.15
				// Cardboard parcel box inside open compartment.
				p.interior.addBox(cx, curY+0.11, -0.02, innerW*0.66, 0.22, depth*0.58)
			}
			mlckrAddParcelDoor(p, hingeX, hingeZ, innerW, curY, doorH, yaw, rng.float64() > 0.5)
			curY += ch
		}
	}

	return totalW, depth
}

func mlckrBuildHorror(opts mlckrOptions, rng *mlckrRNG, p *mlckrParts) (float64, float64) {
	bayW := 0.36
	depth := 0.44
	plinthH := 0.10
	bodyH := 1.80
	wallT := 0.016
	totalW := float64(opts.bays) * bayW

	// Weathered plinth & carcass.
	p.body.addBox(0, plinthH*0.5, -0.012, totalW-0.01, plinthH, depth-0.024)
	p.body.addBox(0, plinthH+bodyH*0.5, -depth*0.5+wallT*0.5, totalW, bodyH, wallT)
	p.body.addBox(0, plinthH+wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBox(0, plinthH+bodyH-wallT*0.5, 0, totalW, wallT, depth)
	p.body.addBoxTiltedX(0, plinthH+bodyH+0.032, -0.01, totalW+0.01, 0.020, depth+0.02, 0.14)

	for i := 0; i <= opts.bays; i++ {
		wx := -totalW*0.5 + float64(i)*bayW
		if i == 0 {
			wx += wallT * 0.5
		} else if i == opts.bays {
			wx -= wallT * 0.5
		}
		p.body.addBox(wx, plinthH+bodyH*0.5, 0, wallT, bodyH, depth)
	}

	// Default creaked-open stealth hiding door on bay 2 if openBay == 0.
	creakBay := 2
	if creakBay > opts.bays {
		creakBay = 1
	}

	frontZ := depth * 0.5
	for i := 0; i < opts.bays; i++ {
		cx := -totalW*0.5 + (float64(i)+0.5)*bayW
		innerW := bayW - wallT*1.4

		// Slightly tilted interior shelf and a battered crate/book.
		shelfY := plinthH + bodyH*0.78
		p.interior.addBoxTiltedX(cx, shelfY, -0.02, innerW*0.96, 0.014, depth-wallT*2.4, rng.rangeFloat(-0.04, 0.04))
		p.interior.addBox(cx+rng.rangeFloat(-0.03, 0.03), plinthH+wallT+0.04, -0.04, innerW*0.52, 0.08, 0.18)

		hingeX := cx - innerW*0.5 + 0.004
		hingeZ := frontZ - 0.008
		yaw := 0.0
		locked := true
		if opts.openBay == i+1 {
			yaw = -1.30
			locked = false
		} else if opts.openBay == 0 && i+1 == creakBay {
			yaw = -0.42 // creaked-open hiding door
			locked = false
		}
		mlckrAddSchoolDoor(p, hingeX, hingeZ, innerW, plinthH+wallT, bodyH-wallT*2, yaw, locked, true, rng)
	}

	return totalW, depth
}

// =============================================================================
// Door, hardware, prop, and bench builders
// =============================================================================

func mlckrAddSchoolDoor(p *mlckrParts, hingeX, hingeZ, doorW, baseY, doorH, yaw float64, hasPadlock, weathered bool, rng *mlckrRNG) {
	doorT := 0.018
	cx := doorW * 0.5
	cy := baseY + doorH*0.5

	// Main door panel & perimeter frame rim.
	p.body.addBoxPivotY(hingeX, hingeZ, cx, cy, 0, doorW-0.006, doorH-0.006, doorT, yaw, 0)
	// Hinge barrels on left edge.
	for _, hy := range []float64{baseY + doorH*0.18, baseY + doorH*0.82} {
		p.chrome.addBoxPivotY(hingeX, hingeZ, 0.002, hy, 0.010, 0.012, 0.048, 0.012, yaw, 0)
	}

	// Upper and lower ventilation louver slats.
	louverW := doorW * 0.68
	for _, groupY := range []float64{baseY + doorH*0.84, baseY + doorH*0.14} {
		for s := 0; s < 5; s++ {
			sy := groupY + float64(s-2)*0.024
			pitch := 0.42
			dx := 0.0
			if weathered {
				pitch += rng.rangeFloat(-0.22, 0.22)
				dx = rng.rangeFloat(-0.008, 0.008)
			}
			p.body.addBoxPivotY(hingeX, hingeZ, cx+dx, sy, doorT*0.5+0.005, louverW, 0.012, 0.012, yaw, pitch)
		}
	}

	// Brushed aluminum number plate near top.
	plateY := baseY + doorH*0.92
	plateDX := 0.0
	if weathered && rng.float64() < 0.35 {
		plateDX = rng.rangeFloat(-0.015, 0.015)
	}
	p.plate.addBoxPivotY(hingeX, hingeZ, cx+plateDX, plateY, doorT*0.5+0.004, 0.064, 0.032, 0.006, yaw, 0)

	// Recessed chrome lift handle pocket + handle lever on right side.
	handleX := doorW * 0.80
	handleY := baseY + doorH*0.54
	p.chrome.addBoxPivotY(hingeX, hingeZ, handleX, handleY, doorT*0.5+0.004, 0.046, 0.11, 0.010, yaw, 0)
	p.chrome.addBoxPivotY(hingeX, hingeZ, handleX, handleY-0.01, doorT*0.5+0.016, 0.016, 0.064, 0.018, yaw, 0)

	// Combination padlock hanging from hasp.
	if hasPadlock {
		lockX := handleX
		lockY := handleY - 0.072
		// Padlock body, dial face, and shackle uprights.
		p.chrome.addBoxPivotY(hingeX, hingeZ, lockX, lockY, doorT*0.5+0.018, 0.038, 0.044, 0.018, yaw, 0)
		p.accent.addBoxPivotY(hingeX, hingeZ, lockX, lockY, doorT*0.5+0.029, 0.024, 0.024, 0.006, yaw, 0)
		p.chrome.addBoxPivotY(hingeX, hingeZ, lockX-0.011, lockY+0.030, doorT*0.5+0.018, 0.006, 0.024, 0.006, yaw, 0)
		p.chrome.addBoxPivotY(hingeX, hingeZ, lockX+0.011, lockY+0.030, doorT*0.5+0.018, 0.006, 0.024, 0.006, yaw, 0)
		p.chrome.addBoxPivotY(hingeX, hingeZ, lockX, lockY+0.041, doorT*0.5+0.018, 0.028, 0.006, 0.006, yaw, 0)
	}
}

func mlckrAddGymDoor(p *mlckrParts, hingeX, hingeZ, doorW, baseY, doorH, yaw float64, hasPadlock bool, rng *mlckrRNG) {
	mlckrAddSchoolDoor(p, hingeX, hingeZ, doorW, baseY, doorH, yaw, hasPadlock, false, rng)
	// Extra middle athletic ventilation louver bank.
	cx := doorW * 0.5
	louverW := doorW * 0.72
	for s := 0; s < 6; s++ {
		sy := baseY + doorH*0.44 + float64(s-2)*0.026
		p.body.addBoxPivotY(hingeX, hingeZ, cx, sy, 0.014, louverW, 0.013, 0.012, yaw, 0.44)
	}
}

func mlckrAddStationDoor(p *mlckrParts, hingeX, hingeZ, doorW, baseY, doorH, yaw float64, occupied bool) {
	doorT := 0.018
	cx := doorW * 0.5
	cy := baseY + doorH*0.5

	p.body.addBoxPivotY(hingeX, hingeZ, cx, cy, 0, doorW-0.006, doorH-0.006, doorT, yaw, 0)
	// Brushed metal coin-op control escutcheon on right.
	ctrlX := doorW * 0.78
	p.plate.addBoxPivotY(hingeX, hingeZ, ctrlX, cy, doorT*0.5+0.005, 0.068, math.Min(doorH*0.55, 0.22), 0.010, yaw, 0)
	// Coin slot and key cylinder.
	p.chrome.addBoxPivotY(hingeX, hingeZ, ctrlX, cy+0.045, doorT*0.5+0.012, 0.028, 0.008, 0.008, yaw, 0)
	p.chrome.addBoxPivotY(hingeX, hingeZ, ctrlX, cy-0.025, doorT*0.5+0.015, 0.024, 0.024, 0.014, yaw, 0)
	// Number plate near top left.
	p.plate.addBoxPivotY(hingeX, hingeZ, doorW*0.28, baseY+doorH-0.05, doorT*0.5+0.004, 0.068, 0.032, 0.006, yaw, 0)
	// Red/green occupancy indicator window.
	if occupied {
		p.accent.addBoxPivotY(hingeX, hingeZ, ctrlX, cy+0.082, doorT*0.5+0.012, 0.032, 0.016, 0.006, yaw, 0)
	} else {
		p.chrome.addBoxPivotY(hingeX, hingeZ, ctrlX, cy+0.082, doorT*0.5+0.012, 0.032, 0.016, 0.006, yaw, 0)
	}
}

func mlckrAddMilitaryLeaf(p *mlckrParts, hingeX, hingeZ, leafW, baseY, doorH, yaw float64, isLeft, hasPadlock bool, rng *mlckrRNG) {
	doorT := 0.020
	dir := 1.0
	if !isLeft {
		dir = -1.0
	}
	cx := dir * leafW * 0.5
	cy := baseY + doorH*0.5

	p.body.addBoxPivotY(hingeX, hingeZ, cx, cy, 0, leafW-0.004, doorH-0.006, doorT, yaw, 0)

	// Stamped upper louver slots.
	for s := 0; s < 4; s++ {
		sy := baseY + doorH*0.84 + float64(s-1)*0.028
		p.body.addBoxPivotY(hingeX, hingeZ, cx, sy, doorT*0.5+0.006, leafW*0.66, 0.013, 0.012, yaw, 0.40)
	}

	// ID plate on left leaf.
	if isLeft {
		p.plate.addBoxPivotY(hingeX, hingeZ, cx, baseY+doorH*0.92, doorT*0.5+0.004, 0.084, 0.036, 0.006, yaw, 0)
		// Heavy vertical locking bar and handle near center seam.
		barX := leafW - 0.026
		p.chrome.addBoxPivotY(hingeX, hingeZ, barX, cy, doorT*0.5+0.012, 0.014, doorH*0.86, 0.014, yaw, 0)
		p.chrome.addBoxPivotY(hingeX, hingeZ, barX-0.018, baseY+doorH*0.50, doorT*0.5+0.022, 0.042, 0.020, 0.016, yaw, 0)
		if hasPadlock {
			p.chrome.addBoxPivotY(hingeX, hingeZ, barX-0.005, baseY+doorH*0.44, doorT*0.5+0.024, 0.038, 0.044, 0.018, yaw, 0)
			p.accent.addBoxPivotY(hingeX, hingeZ, barX-0.005, baseY+doorH*0.44, doorT*0.5+0.035, 0.022, 0.022, 0.005, yaw, 0)
		}
	} else {
		// Right leaf pull handle.
		p.chrome.addBoxPivotY(hingeX, hingeZ, -leafW+0.032, baseY+doorH*0.50, doorT*0.5+0.016, 0.016, 0.085, 0.018, yaw, 0)
	}
	_ = rng
}

func mlckrAddParcelDoor(p *mlckrParts, hingeX, hingeZ, doorW, baseY, doorH, yaw float64, hasLED bool) {
	doorT := 0.018
	cx := doorW * 0.5
	cy := baseY + doorH*0.5

	p.body.addBoxPivotY(hingeX, hingeZ, cx, cy, 0, doorW-0.008, doorH-0.008, doorT, yaw, 0)
	// Clean flush finger-pull trim on right side.
	p.plate.addBoxPivotY(hingeX, hingeZ, doorW*0.84, cy, doorT*0.5+0.004, 0.024, math.Min(doorH*0.45, 0.09), 0.006, yaw, 0)
	if hasLED {
		p.accent.addBoxPivotY(hingeX, hingeZ, doorW*0.18, baseY+doorH-0.032, doorT*0.5+0.005, 0.018, 0.010, 0.005, yaw, 0)
	}
}

func mlckrAddTextbooks(p *mlckrParts, cx, baseY, cz, maxW float64, rng *mlckrRNG) {
	y := baseY
	for i := 0; i < 3; i++ {
		bw := maxW * rng.rangeFloat(0.75, 0.96)
		bh := rng.rangeFloat(0.028, 0.042)
		bd := rng.rangeFloat(0.18, 0.24)
		p.interior.addBox(cx+rng.rangeFloat(-0.012, 0.012), y+bh*0.5, cz, bw, bh, bd)
		y += bh
	}
}

func mlckrAddBackpack(p *mlckrParts, cx, baseY, cz, w float64, rng *mlckrRNG) {
	h := 0.34
	d := 0.16
	p.interior.addBox(cx+rng.rangeFloat(-0.015, 0.015), baseY+h*0.5, cz, w, h, d)
	p.accent.addBox(cx, baseY+h*0.36, cz+d*0.5+0.016, w*0.74, h*0.42, 0.036)
}

func mlckrAddGymDuffle(p *mlckrParts, cx, baseY, cz, w float64, rng *mlckrRNG) {
	r := 0.115
	p.interior.addCylinderX(cx-w*0.48, baseY+r, cz, r, w*0.96, 10)
	p.accent.addBox(cx, baseY+r*1.85, cz, w*0.40, 0.028, 0.04)
	_ = rng
}

func mlckrAddSuitcase(p *mlckrParts, cx, baseY, cz, w, h float64) {
	d := 0.24
	p.interior.addBox(cx, baseY+h*0.5, cz, w, h, d)
	p.chrome.addBox(cx, baseY+h+0.022, cz, w*0.36, 0.016, 0.022)
}

func mlckrAddFootlocker(p *mlckrParts, cx, baseY, cz, w, h, d float64) {
	p.benchWood.addBox(cx, baseY+h*0.5, cz, w, h, d)
	// Steel corner bands & front clasp.
	p.chrome.addBox(cx, baseY+h*0.72, cz+d*0.5+0.006, 0.048, 0.042, 0.012)
	p.chrome.addBox(cx-w*0.48, baseY+h*0.5, cz, 0.016, h+0.008, d+0.008)
	p.chrome.addBox(cx+w*0.48, baseY+h*0.5, cz, 0.016, h+0.008, d+0.008)
}

func mlckrAddLockerBench(p *mlckrParts, totalW, lockerDepth float64, weathered bool, rng *mlckrRNG) {
	benchW := math.Max(totalW*0.92, 0.90)
	benchD := 0.34
	benchH := 0.45
	plankT := 0.042
	benchZ := lockerDepth*0.5 + 0.56

	// Three laminated hardwood seat planks.
	plankD := (benchD - 0.024) / 3.0
	for i := 0; i < 3; i++ {
		pz := benchZ + (float64(i)-1.0)*(plankD+0.012)
		pitch := 0.0
		if weathered {
			pitch = rng.rangeFloat(-0.02, 0.02)
		}
		p.benchWood.addBoxTiltedX(0, benchH-plankT*0.5, pz, benchW, plankT, plankD, pitch)
	}

	// Tubular steel H-frame legs with floor flanges and cross stretcher bar.
	legCount := 2
	if benchW > 1.8 {
		legCount = 3
	}
	legH := benchH - plankT
	for i := 0; i < legCount; i++ {
		t := 0.0
		if legCount > 1 {
			t = float64(i)/float64(legCount-1) - 0.5
		}
		lx := t * (benchW - 0.24)
		// Front & rear vertical posts.
		p.chrome.addBox(lx, legH*0.5, benchZ-benchD*0.36, 0.036, legH, 0.036)
		p.chrome.addBox(lx, legH*0.5, benchZ+benchD*0.36, 0.036, legH, 0.036)
		// Top support bracket & lower crossbar.
		p.chrome.addBox(lx, legH-0.018, benchZ, 0.040, 0.032, benchD*0.86)
		p.chrome.addBox(lx, legH*0.32, benchZ, 0.028, 0.028, benchD*0.74)
		// Grounded floor flange feet.
		p.chrome.addBox(lx, 0.008, benchZ-benchD*0.36, 0.068, 0.016, 0.068)
		p.chrome.addBox(lx, 0.008, benchZ+benchD*0.36, 0.068, 0.016, 0.068)
	}
	// Longitudinal stretcher rail connecting the legs.
	p.chrome.addBox(0, legH*0.32, benchZ, benchW-0.24, 0.026, 0.026)
}

// =============================================================================
// Geometry primitives
// =============================================================================

type mlckrMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlckrMeshBuf) addQuad(p0, p1, p2, p3, n math3d.Vec3) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mlckrMeshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxPivotY(0, 0, cx, cy, cz, sx, sy, sz, 0, 0)
}

func (m *mlckrMeshBuf) addBoxTiltedX(cx, cy, cz, sx, sy, sz, pitchX float64) {
	m.addBoxPivotY(0, 0, cx, cy, cz, sx, sy, sz, 0, pitchX)
}

// addBoxPivotY creates a box centered at local (lx, ly, lz) relative to pivot (pivotX, 0, pivotZ),
// pitches it around its local X axis by pitchX, and rotates it around the pivot Y axis by yawY.
func (m *mlckrMeshBuf) addBoxPivotY(pivotX, pivotZ, lx, ly, lz, sx, sy, sz, yawY, pitchX float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitchX), math.Sin(pitchX)
	cy, syaw := math.Cos(yawY), math.Sin(yawY)

	xformPt := func(dx, dy, dz float64) math3d.Vec3 {
		// Local pitch around X.
		ry := dy*cp - dz*sp
		rz := dy*sp + dz*cp
		// Translate to pivot-local coordinates.
		px := lx + dx
		py := ly + ry
		pz := lz + rz
		// Rotate around Y at pivot.
		wx := pivotX + px*cy + pz*syaw
		wz := pivotZ - px*syaw + pz*cy
		return math3d.Vec3{X: float32(wx), Y: float32(py), Z: float32(wz)}
	}

	xformNorm := func(nx, ny, nz float64) math3d.Vec3 {
		ry := ny*cp - nz*sp
		rz := ny*sp + nz*cp
		wx := nx*cy + rz*syaw
		wz := -nx*syaw + rz*cy
		return math3d.Vec3{X: float32(wx), Y: float32(ry), Z: float32(wz)}
	}

	// +Z front
	m.addQuad(
		xformPt(-hx, -hy, hz), xformPt(hx, -hy, hz), xformPt(hx, hy, hz), xformPt(-hx, hy, hz),
		xformNorm(0, 0, 1),
	)
	// -Z back
	m.addQuad(
		xformPt(hx, -hy, -hz), xformPt(-hx, -hy, -hz), xformPt(-hx, hy, -hz), xformPt(hx, hy, -hz),
		xformNorm(0, 0, -1),
	)
	// +X right
	m.addQuad(
		xformPt(hx, -hy, hz), xformPt(hx, -hy, -hz), xformPt(hx, hy, -hz), xformPt(hx, hy, hz),
		xformNorm(1, 0, 0),
	)
	// -X left
	m.addQuad(
		xformPt(-hx, -hy, -hz), xformPt(-hx, -hy, hz), xformPt(-hx, hy, hz), xformPt(-hx, hy, -hz),
		xformNorm(-1, 0, 0),
	)
	// +Y top
	m.addQuad(
		xformPt(-hx, hy, hz), xformPt(hx, hy, hz), xformPt(hx, hy, -hz), xformPt(-hx, hy, -hz),
		xformNorm(0, 1, 0),
	)
	// -Y bottom
	m.addQuad(
		xformPt(-hx, -hy, -hz), xformPt(hx, -hy, -hz), xformPt(hx, -hy, hz), xformPt(-hx, -hy, hz),
		xformNorm(0, -1, 0),
	)
}

func (m *mlckrMeshBuf) addCylinderX(x0, cy, cz, r, length float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	x1 := x0 + length
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		n := math3d.Vec3{X: 0, Y: float32(math.Cos((a0 + a1) * 0.5)), Z: float32(math.Sin((a0 + a1) * 0.5))}
		p0 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}
		p2 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		p3 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		m.addQuad(p0, p3, p2, p1, n)
	}
}

func (m *mlckrMeshBuf) addHemisphere(cx, cy, cz, r float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rings := segs / 2
	if rings < 3 {
		rings = 3
	}
	for rIdx := 0; rIdx < rings; rIdx++ {
		phi0 := (math.Pi * 0.5) * float64(rIdx) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(rIdx+1) / float64(rings)
		y0, rad0 := r*math.Sin(phi0), r*math.Cos(phi0)
		y1, rad1 := r*math.Sin(phi1), r*math.Cos(phi1)
		for s := 0; s < segs; s++ {
			th0 := 2 * math.Pi * float64(s) / float64(segs)
			th1 := 2 * math.Pi * float64(s+1) / float64(segs)
			p0 := math3d.Vec3{X: float32(cx + rad0*math.Cos(th0)), Y: float32(cy + y0), Z: float32(cz + rad0*math.Sin(th0))}
			p1 := math3d.Vec3{X: float32(cx + rad0*math.Cos(th1)), Y: float32(cy + y0), Z: float32(cz + rad0*math.Sin(th1))}
			p2 := math3d.Vec3{X: float32(cx + rad1*math.Cos(th1)), Y: float32(cy + y1), Z: float32(cz + rad1*math.Sin(th1))}
			p3 := math3d.Vec3{X: float32(cx + rad1*math.Cos(th0)), Y: float32(cy + y1), Z: float32(cz + rad1*math.Sin(th0))}
			pm := (phi0 + phi1) * 0.5
			tm := (th0 + th1) * 0.5
			n := math3d.Vec3{
				X: float32(math.Cos(pm) * math.Cos(tm)),
				Y: float32(math.Sin(pm)),
				Z: float32(math.Cos(pm) * math.Sin(tm)),
			}
			m.addQuad(p0, p3, p2, p1, n)
		}
	}
}

// =============================================================================
// Utilities
// =============================================================================

type mlckrRNG struct {
	state uint64
}

func mlckrNewRNG(seed int64) *mlckrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlckrRNG{state: s}
}

func (r *mlckrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlckrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mlckrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mlckrSRGBToLinear(c float64) float64 {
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

func mlckrLinearRGBA(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mlckrSRGBToLinear(float64(r) / 255.0)),
		Y: float32(mlckrSRGBToLinear(float64(g) / 255.0)),
		Z: float32(mlckrSRGBToLinear(float64(b) / 255.0)),
		W: 1,
	}
}

func mlckrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlckrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlckrCleanZero(v[0]), mlckrCleanZero(v[1]), mlckrCleanZero(v[2])}
}

func mlckrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlocker-*.tmp")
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
