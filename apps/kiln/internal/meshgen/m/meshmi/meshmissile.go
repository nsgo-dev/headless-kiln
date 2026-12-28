package meshmi

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmslDefaultPreset = "airtoair"
	mmslDefaultScale  = 1.0
	mmslDefaultFins   = 4
	mmslDefaultDolly  = true
	mmslDefaultBands  = true
	mmslDefaultSeed   = int64(1)
)

var MeshmissileCommand = &clikit.Command{
	Name:    "meshmissile",
	Summary: "Generate procedural guided missile, SAM launcher, cruise missile, silo ballistic missile, rocket pod, and sci-fi torpedo GLBs",
	Define:  mmslMissileDefine,
}

type mmslOptions struct {
	Preset string
	Scale  float64
	Fins   int
	Dolly  bool
	Bands  bool
	Finish string
	Seed   int64
}

type mmslReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Fins      int        `json:"fins"`
	Dolly     bool       `json:"dolly"`
	Bands     bool       `json:"bands"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmslMissileResult struct {
	clikit.Result
	mmslReport
}

func mmslMissileDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		fins    int
		dolly   bool
		bands   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmslDefaultPreset, "ordnance `style`: airtoair, sam, cruise, silo, pod, or scifi; kiln gen mesh missilepod is the full version of pod, with sam launchers too")
	fs.Float64Var(&scale, "scale", mmslDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&fins, "fins", mmslDefaultFins, "stabilizer `fins` count: 4 or 6")
	fs.BoolVar(&dolly, "dolly", mmslDefaultDolly, "include wheeled munitions dolly, launcher base, or stand")
	fs.BoolVar(&bands, "bands", mmslDefaultBands, "include yellow and red ordnance identification bands")
	fs.StringVar(&finish, "finish", "", "fuselage `finish`: white, olive, stealth, arctic, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmslDefaultSeed, "deterministic PRNG `seed` for subtle layout variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh missile takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh missile needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "airtoair", "sam", "cruise", "silo", "pod", "scifi":
		default:
			return clikit.Usagef("-style must be airtoair, sam, cruise, silo, pod, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if fins != 4 && fins != 6 {
			return clikit.Usagef("-fins must be 4 or 6, got %d", fins)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mmslDefaultFinishForPreset(preset)
		}
		switch finish {
		case "white", "olive", "stealth", "arctic", "scifi":
		default:
			return clikit.Usagef("-finish must be white, olive, stealth, arctic, or scifi, got %q", finish)
		}

		opts := mmslOptions{
			Preset: preset,
			Scale:  scale,
			Fins:   fins,
			Dolly:  dolly,
			Bands:  bands,
			Finish: finish,
			Seed:   seed,
		}

		built, rep, err := mmslBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh missile: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh missile: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh missile: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mmslMissileResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmissile"},
			mmslReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, fins=%d, dolly=%t, bands=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Fins, rep.Dolly, rep.Bands, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmslDefaultFinishForPreset(preset string) string {
	switch preset {
	case "airtoair":
		return "white"
	case "sam", "pod":
		return "olive"
	case "cruise":
		return "stealth"
	case "silo":
		return "arctic"
	case "scifi":
		return "scifi"
	default:
		return "white"
	}
}

type mmslSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmslMaterials struct {
	fuselage   *mmslSubmesh
	seeker     *mmslSubmesh
	bandYellow *mmslSubmesh
	bandRed    *mmslSubmesh
	steel      *mmslSubmesh
	dolly      *mmslSubmesh
	glow       *mmslSubmesh
}

func mmslNewMaterials() *mmslMaterials {
	return &mmslMaterials{
		fuselage:   &mmslSubmesh{},
		seeker:     &mmslSubmesh{},
		bandYellow: &mmslSubmesh{},
		bandRed:    &mmslSubmesh{},
		steel:      &mmslSubmesh{},
		dolly:      &mmslSubmesh{},
		glow:       &mmslSubmesh{},
	}
}

func (m *mmslMaterials) all() []*mmslSubmesh {
	return []*mmslSubmesh{
		m.fuselage,
		m.seeker,
		m.bandYellow,
		m.bandRed,
		m.steel,
		m.dolly,
		m.glow,
	}
}

func mmslFinishSpec(finish string) (base [3]float32, rough, metal float32) {
	switch finish {
	case "olive":
		return [3]float32{0.28, 0.33, 0.22}, 0.62, 0.15
	case "stealth":
		return [3]float32{0.16, 0.18, 0.21}, 0.52, 0.25
	case "arctic":
		return [3]float32{0.84, 0.89, 0.94}, 0.46, 0.12
	case "scifi":
		return [3]float32{0.20, 0.24, 0.30}, 0.30, 0.68
	default: // white
		return [3]float32{0.88, 0.89, 0.90}, 0.42, 0.12
	}
}

func mmslBuild(opts mmslOptions) (*scenemodel.Built, mmslReport, error) {
	mats := mmslNewMaterials()
	rng := rand.New(rand.NewSource(opts.Seed))

	switch opts.Preset {
	case "airtoair":
		mmslBuildAirToAir(mats, opts, rng)
	case "sam":
		mmslBuildSAM(mats, opts, rng)
	case "cruise":
		mmslBuildCruise(mats, opts, rng)
	case "silo":
		mmslBuildSilo(mats, opts, rng)
	case "pod":
		mmslBuildPod(mats, opts, rng)
	case "scifi":
		mmslBuildSciFi(mats, opts, rng)
	default:
		return nil, mmslReport{}, fmt.Errorf("gen mesh missile: unsupported style %q", opts.Preset)
	}

	// Scale uniformly and ground cleanly on y = 0.
	scale := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scale
			sub.positions[i].Y *= scale
			sub.positions[i].Z *= scale
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	fuseRGB, fuseRough, fuseMetal := mmslFinishSpec(opts.Finish)
	seekerColor := math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.14, W: 1.0}
	if opts.Preset == "scifi" {
		seekerColor = math3d.Vec4{X: 0.10, Y: 0.22, Z: 0.30, W: 1.0}
	}

	type matDef struct {
		sub *mmslSubmesh
		mat scenemodel.Material
	}
	defs := []matDef{
		{
			sub: mats.fuselage,
			mat: scenemodel.Material{
				Name:      "missile_fuselage",
				BaseColor: math3d.Vec4{X: fuseRGB[0], Y: fuseRGB[1], Z: fuseRGB[2], W: 1.0},
				Roughness: fuseRough,
				Metallic:  fuseMetal,
			},
		},
		{
			sub: mats.seeker,
			mat: scenemodel.Material{
				Name:      "missile_seeker",
				BaseColor: seekerColor,
				Roughness: 0.10,
				Metallic:  0.25,
			},
		},
		{
			sub: mats.bandYellow,
			mat: scenemodel.Material{
				Name:      "missile_band_yellow",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.10, W: 1.0},
				Roughness: 0.45,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.bandRed,
			mat: scenemodel.Material{
				Name:      "missile_band_red",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.18, Z: 0.12, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.10,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "missile_steel",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.57, Z: 0.61, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.85,
			},
		},
		{
			sub: mats.dolly,
			mat: scenemodel.Material{
				Name:      "missile_dolly",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.30, W: 1.0},
				Roughness: 0.55,
				Metallic:  0.65,
			},
		},
		{
			sub: mats.glow,
			mat: scenemodel.Material{
				Name:      "missile_glow",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.78, Z: 1.00, W: 1.0},
				Emissive:  math3d.Vec3{X: 0.35, Y: 1.45, Z: 2.10},
				Roughness: 0.15,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 || len(d.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   authorwinding.FaceOutward(d.sub.positions, d.sub.normals, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("missile")
	if err := root.AddChild(node); err != nil {
		return nil, mmslReport{}, fmt.Errorf("gen mesh missile: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"missile": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "missile",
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

	rep := mmslReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Fins:      opts.Fins,
		Dolly:     opts.Dolly,
		Bands:     opts.Bands,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmslCleanVec3(bMin),
		BoundsMax: mmslCleanVec3(bMax),
	}
	return built, rep, nil
}

// --- Preset builders ---

// mmslBuildAirToAir builds a slender tactical air-to-air missile with IR glass seeker dome,
// forward canard fins, optional warhead/motor bands, swept tail fins, rocket nozzle, and optional wheeled trolley.
func mmslBuildAirToAir(m *mmslMaterials, opts mmslOptions, rng *rand.Rand) {
	const (
		segs    = 20
		rBody   = 0.075
		cy      = 0.62
		zNose   = 1.50
		zSeeker = 1.38
		zTail   = -1.36
		zNozzle = -1.50
	)
	rollOffset := math.Pi / float64(opts.Fins) // X-configuration by default
	seamJitter := (rng.Float64() - 0.5) * 0.02

	// Glass infrared seeker hemisphere at nose (+Z).
	seekerProf := make([][2]float64, 0, 8)
	for i := 0; i <= 7; i++ {
		t := float64(i) / 7.0
		ang := t * (math.Pi * 0.5)
		z := zSeeker + math.Cos(ang)*(zNose-zSeeker)
		r := math.Sin(ang) * (rBody * 0.94)
		seekerProf = append(seekerProf, [2]float64{z, r})
	}
	m.seeker.addLatheZ(seekerProf, 0, cy, segs, false, true)

	// Metallic seeker collar ring.
	m.steel.addLatheZ([][2]float64{
		{zSeeker, rBody * 0.94},
		{zSeeker - 0.03, rBody * 1.02},
		{zSeeker - 0.08, rBody * 1.02},
		{zSeeker - 0.09, rBody},
	}, 0, cy, segs, true, true)

	// Main cylindrical fuselage with subtle section seam collars.
	m.fuselage.addLatheZ([][2]float64{
		{zSeeker - 0.09, rBody},
		{0.55 + seamJitter, rBody},
		{0.53 + seamJitter, rBody * 1.03},
		{0.51 + seamJitter, rBody},
		{-0.45 + seamJitter, rBody},
		{-0.47 + seamJitter, rBody * 1.03},
		{-0.49 + seamJitter, rBody},
		{zTail, rBody},
	}, 0, cy, segs, true, true)

	// Forward triangular canard fins.
	for i := 0; i < opts.Fins; i++ {
		ang := rollOffset + 2*math.Pi*float64(i)/float64(opts.Fins)
		m.steel.addSweptFinZ(1.18, 0.92, 0.95, 0.91, rBody*0.95, 0.14, 0.009, ang, cy)
	}

	// Swept tail stabilizer fins with tip rollerons.
	for i := 0; i < opts.Fins; i++ {
		ang := rollOffset + 2*math.Pi*float64(i)/float64(opts.Fins)
		m.steel.addSweptFinZ(-0.92, -1.32, -1.16, -1.34, rBody*0.95, 0.23, 0.011, ang, cy)
		// Tip rolleron pod.
		rTip := rBody + 0.22
		tx := math.Cos(ang) * rTip
		ty := cy + math.Sin(ang)*rTip
		m.dolly.addCylinderBetween([3]float64{tx, ty, -1.17}, [3]float64{tx, ty, -1.33}, 0.012, 0.012, 8, true, true)
	}

	// Optional ordnance bands: yellow high-explosive warhead band + red/brown rocket motor band.
	if opts.Bands {
		m.bandYellow.addLatheZ([][2]float64{
			{0.82, rBody * 1.018},
			{0.71, rBody * 1.018},
		}, 0, cy, segs, true, true)
		m.bandRed.addLatheZ([][2]float64{
			{0.18, rBody * 1.018},
			{0.07, rBody * 1.018},
		}, 0, cy, segs, true, true)
	}

	// Convergent-divergent rocket exhaust nozzle at tail (-Z).
	m.steel.addLatheZ([][2]float64{
		{zTail, rBody * 0.96},
		{zTail - 0.04, rBody * 0.62},
		{zNozzle, rBody * 0.84},
		{zNozzle + 0.01, rBody * 0.72},
		{zTail - 0.03, rBody * 0.52},
	}, 0, cy, segs, true, true)

	// Launch rail mounting lugs on top.
	m.steel.addBox(0, cy+rBody+0.016, 0.35, 0.028, 0.032, 0.06)
	m.steel.addBox(0, cy+rBody+0.016, -0.55, 0.028, 0.032, 0.06)

	// Optional wheeled munitions dolly.
	if opts.Dolly {
		mmslAddWheeledDolly(m, cy, rBody, 0.70, -0.70, 0.64)
	}
}

// mmslBuildSAM builds an elevated quad-canister surface-to-air missile launcher turret on an armored steel turntable.
func mmslBuildSAM(m *mmslMaterials, opts mmslOptions, rng *rand.Rand) {
	const segs = 20
	elevDeg := 34.0 + (rng.Float64()-0.5)*8.0
	elev := elevDeg * math.Pi / 180.0

	// Armored cylindrical turntable base on y=0.
	m.dolly.addLatheY([][2]float64{
		{0.00, 1.15},
		{0.18, 1.12},
		{0.24, 0.96},
		{0.52, 0.92},
		{0.58, 0.84},
		{0.76, 0.84},
	}, 0, 0, segs, true, true)

	// Turret deck housing.
	m.dolly.addBox(0, 0.92, -0.10, 1.25, 0.32, 1.35)

	// Optional outrigger stabilizer jacks when dolly/base is enabled.
	if opts.Dolly {
		for i := 0; i < 4; i++ {
			ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
			dx := math.Cos(ang)
			dz := math.Sin(ang)
			p0 := [3]float64{dx * 0.95, 0.26, dz * 0.95}
			p1 := [3]float64{dx * 1.55, 0.14, dz * 1.55}
			m.dolly.addCylinderBetween(p0, p1, 0.07, 0.06, 10, true, true)
			m.steel.addCylinderBetween([3]float64{p1[0], 0.18, p1[2]}, [3]float64{p1[0], 0.04, p1[2]}, 0.045, 0.045, 10, true, true)
			m.dolly.addBox(p1[0], 0.02, p1[2], 0.26, 0.04, 0.26)
		}
	}

	// Twin armored trunnion uprights.
	pivotY := 1.48
	pivotZ := -0.15
	m.dolly.addBox(-0.74, 1.24, pivotZ, 0.18, 0.72, 0.42)
	m.dolly.addBox(0.74, 1.24, pivotZ, 0.18, 0.72, 0.42)
	m.steel.addCylinderBetween([3]float64{-0.86, pivotY, pivotZ}, [3]float64{0.86, pivotY, pivotZ}, 0.08, 0.08, 12, true, true)

	// Local frame for elevated quad-canister rack (axisZ points forward+up along elevation).
	axX := [3]float64{1, 0, 0}
	axY := [3]float64{0, math.Cos(elev), -math.Sin(elev)}
	axZ := [3]float64{0, math.Sin(elev), math.Cos(elev)}
	toWorld := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			lx*axX[0] + ly*axY[0] + lz*axZ[0],
			pivotY + lx*axX[1] + ly*axY[1] + lz*axZ[1],
			pivotZ + lx*axX[2] + ly*axY[2] + lz*axZ[2],
		}
	}

	// Central rack cradle frame.
	rackCenter := toWorld(0, 0.12, 0.10)
	m.dolly.addOrientedBox(rackCenter, axX, axY, axZ, 1.28, 0.12, 1.80)

	// Dual hydraulic elevation pistons from turret deck to rack underside.
	for _, sx := range []float64{-0.46, 0.46} {
		baseP := [3]float64{sx, 1.05, 0.42}
		topP := toWorld(sx, 0.06, 0.65)
		midP := [3]float64{(baseP[0] + topP[0]) * 0.5, (baseP[1] + topP[1]) * 0.5, (baseP[2] + topP[2]) * 0.5}
		m.dolly.addCylinderBetween(baseP, midP, 0.055, 0.055, 10, true, true)
		m.steel.addCylinderBetween(midP, topP, 0.036, 0.036, 10, true, true)
	}

	// 2x2 quad array of launch canisters.
	offsets := [][2]float64{
		{-0.30, 0.34},
		{0.30, 0.34},
		{-0.30, 0.78},
		{0.30, 0.78},
	}
	const canLen = 2.90
	const canR = 0.175
	for _, off := range offsets {
		cx, cy := off[0], off[1]
		pRear := toWorld(cx, cy, -1.20)
		pFront := toWorld(cx, cy, -1.20+canLen)
		// Main canister tube.
		m.fuselage.addCylinderBetween(pRear, pFront, canR, canR, 14, true, true)
		// Structural reinforcement collars.
		for _, zRib := range []float64{-0.95, 0.0, 0.95, 1.55} {
			r0 := toWorld(cx, cy, zRib-0.05)
			r1 := toWorld(cx, cy, zRib+0.05)
			m.dolly.addCylinderBetween(r0, r1, canR*1.12, canR*1.12, 14, true, true)
		}
		// Rear blast cap ring.
		m.steel.addCylinderBetween(toWorld(cx, cy, -1.26), pRear, canR*1.06, canR*1.06, 14, true, true)
		// Protruding missile seeker tip at front.
		m.seeker.addCylinderBetween(pFront, toWorld(cx, cy, -1.20+canLen+0.18), canR*0.62, 0.015, 12, false, true)
		// Optional yellow/red ordnance bands on canisters.
		if opts.Bands {
			m.bandYellow.addCylinderBetween(toWorld(cx, cy, 1.18), toWorld(cx, cy, 1.32), canR*1.04, canR*1.04, 14, true, true)
			m.bandRed.addCylinderBetween(toWorld(cx, cy, 0.55), toWorld(cx, cy, 0.65), canR*1.04, canR*1.04, 14, true, true)
		}
	}

	// Side target-acquisition radar / electro-optical pod.
	m.dolly.addBox(0.92, 1.48, -0.05, 0.24, 0.36, 0.44)
	m.seeker.addBox(0.92, 1.52, 0.18, 0.18, 0.22, 0.04)
	// Vertical radar mast with small parabolic dish.
	m.steel.addCylinderBetween([3]float64{-0.90, 1.20, -0.42}, [3]float64{-0.90, 2.05, -0.42}, 0.04, 0.035, 10, true, true)
	m.dolly.addBox(-0.90, 2.16, -0.42, 0.46, 0.26, 0.08)
	m.seeker.addBox(-0.90, 2.16, -0.37, 0.38, 0.20, 0.03)
}

// mmslBuildCruise builds a sleek stealth-faceted cruise missile with folding mid-body wings,
// dorsal air intake, and tail fins.
func mmslBuildCruise(m *mmslMaterials, opts mmslOptions, rng *rand.Rand) {
	const (
		cy   = 0.68
		segs = 6 // Faceted hexagonal stealth cross-section.
	)
	wingSweepJitter := (rng.Float64() - 0.5) * 0.05

	// Chined stealth fuselage (6-sided faceted lathe along Z).
	m.fuselage.addLatheZ([][2]float64{
		{2.25, 0.015},
		{1.90, 0.14},
		{1.45, 0.22},
		{-1.45, 0.22},
		{-1.95, 0.16},
		{-2.20, 0.11},
	}, 0, cy, segs, true, true)

	// Faceted stealth chine side strakes along fuselage.
	m.fuselage.addBox(0, cy-0.02, 0.10, 0.50, 0.07, 3.10)

	// Recessed optical/terrain-matching sensor window under nose.
	m.seeker.addBox(0, cy-0.15, 1.65, 0.14, 0.06, 0.34)
	// Nosecone stealth tip cap.
	m.seeker.addLatheZ([][2]float64{
		{2.30, 0.008},
		{2.22, 0.045},
	}, 0, cy, segs, true, true)

	// High-aspect swept mid-body wings (port and starboard).
	m.fuselage.addSweptFinZ(0.45, -0.18, -0.15+wingSweepJitter, -0.48+wingSweepJitter, 0.20, 1.25, 0.028, 0.0, cy-0.02)
	m.fuselage.addSweptFinZ(0.45, -0.18, -0.15+wingSweepJitter, -0.48+wingSweepJitter, 0.20, 1.25, 0.028, math.Pi, cy-0.02)
	// Wingtip metallic fairings.
	m.steel.addBox(1.45, cy-0.02, -0.32+wingSweepJitter, 0.03, 0.04, 0.36)
	m.steel.addBox(-1.45, cy-0.02, -0.32+wingSweepJitter, 0.03, 0.04, 0.36)

	// Dorsal flush-mounted turbofan air intake scoop.
	m.fuselage.addBox(0, cy+0.24, -0.85, 0.24, 0.14, 0.72)
	m.seeker.addBox(0, cy+0.24, -0.48, 0.18, 0.10, 0.04)

	// Tail stabilizer fins (4 or 6).
	rollOffset := math.Pi / float64(opts.Fins)
	for i := 0; i < opts.Fins; i++ {
		ang := rollOffset + 2*math.Pi*float64(i)/float64(opts.Fins)
		m.steel.addSweptFinZ(-1.62, -2.10, -1.90, -2.14, 0.14, 0.34, 0.016, ang, cy)
	}

	// Recessed turbofan exhaust nozzle.
	m.steel.addLatheZ([][2]float64{
		{-2.18, 0.115},
		{-2.32, 0.095},
		{-2.31, 0.075},
		{-2.18, 0.085},
	}, 0, cy, 16, true, true)

	// Optional ordnance bands.
	if opts.Bands {
		m.bandYellow.addLatheZ([][2]float64{
			{1.22, 0.226},
			{1.06, 0.226},
		}, 0, cy, segs, true, true)
		m.bandRed.addLatheZ([][2]float64{
			{-1.18, 0.226},
			{-1.30, 0.226},
		}, 0, cy, segs, true, true)
	}

	// Optional wheeled munitions dolly.
	if opts.Dolly {
		mmslAddWheeledDolly(m, cy, 0.22, 1.05, -1.05, 0.92)
	}
}

// mmslBuildSilo builds a tall multi-stage vertical ballistic missile with nosecone shroud,
// stage separation rings, nozzle cluster, and optional launch ring base.
func mmslBuildSilo(m *mmslMaterials, opts mmslOptions, rng *rand.Rand) {
	const segs = 24
	baseY := 0.55
	if !opts.Dolly {
		baseY = 0.0
	}
	cableAngle := rng.Float64() * 2 * math.Pi

	// Stage 1 booster.
	m.fuselage.addLatheY([][2]float64{
		{baseY + 0.30, 0.56},
		{baseY + 0.45, 0.52},
		{baseY + 3.20, 0.52},
		{baseY + 3.30, 0.48},
	}, 0, 0, segs, true, true)

	// Interstage 1-2 ring.
	m.steel.addLatheY([][2]float64{
		{baseY + 3.28, 0.49},
		{baseY + 3.55, 0.46},
	}, 0, 0, segs, true, true)

	// Stage 2 sustainer.
	m.fuselage.addLatheY([][2]float64{
		{baseY + 3.55, 0.45},
		{baseY + 5.20, 0.45},
		{baseY + 5.32, 0.40},
	}, 0, 0, segs, true, true)

	// Interstage 2-3 collar.
	m.steel.addLatheY([][2]float64{
		{baseY + 5.30, 0.41},
		{baseY + 5.46, 0.40},
	}, 0, 0, segs, true, true)

	// Payload fairing / ogive nosecone shroud.
	shroudProf := make([][2]float64, 0, 10)
	for i := 0; i <= 8; i++ {
		t := float64(i) / 8.0
		y := baseY + 5.46 + t*1.55
		r := 0.40 * math.Cos(t*math.Pi*0.44)
		shroudProf = append(shroudProf, [2]float64{y, r})
	}
	m.fuselage.addLatheY(shroudProf, 0, 0, segs, true, false)

	// Ceramic ablative nosecone tip.
	m.seeker.addLatheY([][2]float64{
		{baseY + 7.01, 0.075},
		{baseY + 7.22, 0.035},
		{baseY + 7.30, 0.008},
	}, 0, 0, segs, false, true)

	// External avionics raceway conduit running up the side of stages 1 and 2.
	rx := math.Cos(cableAngle) * 0.52
	rz := math.Sin(cableAngle) * 0.52
	m.steel.addCylinderBetween([3]float64{rx, baseY + 0.60, rz}, [3]float64{rx * 0.88, baseY + 5.15, rz * 0.88}, 0.04, 0.035, 8, true, true)

	// Rocket engine bell cluster at base of Stage 1.
	m.steel.addLatheY([][2]float64{
		{baseY + 0.00, 0.22},
		{baseY + 0.18, 0.14},
		{baseY + 0.32, 0.20},
	}, 0, 0, 16, true, true)
	for i := 0; i < opts.Fins; i++ {
		ang := 2 * math.Pi * float64(i) / float64(opts.Fins)
		nx := math.Cos(ang) * 0.34
		nz := math.Sin(ang) * 0.34
		m.steel.addLatheY([][2]float64{
			{baseY + 0.02, 0.13},
			{baseY + 0.18, 0.08},
			{baseY + 0.32, 0.11},
		}, nx, nz, 12, true, true)
	}

	// Base stabilizer fins (4 or 6).
	for i := 0; i < opts.Fins; i++ {
		ang := math.Pi/float64(opts.Fins) + 2*math.Pi*float64(i)/float64(opts.Fins)
		m.steel.addSweptFinY(baseY+1.35, baseY+0.36, baseY+0.78, baseY+0.32, 0.50, 0.36, 0.032, ang)
	}

	// Optional telemetry/ordnance bands.
	if opts.Bands {
		m.bandYellow.addLatheY([][2]float64{
			{baseY + 2.75, 0.528},
			{baseY + 2.95, 0.528},
		}, 0, 0, segs, true, true)
		m.bandRed.addLatheY([][2]float64{
			{baseY + 4.72, 0.458},
			{baseY + 4.88, 0.458},
		}, 0, 0, segs, true, true)
	}

	// Optional circular silo launch ring base with 4 hold-down clamp arms.
	if opts.Dolly {
		m.dolly.addLatheY([][2]float64{
			{0.00, 1.25},
			{0.20, 1.20},
			{0.24, 0.98},
			{0.46, 0.95},
		}, 0, 0, segs, true, true)
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			dx := math.Cos(ang)
			dz := math.Sin(ang)
			m.dolly.addCylinderBetween([3]float64{dx * 1.02, 0.22, dz * 1.02}, [3]float64{dx * 0.64, 0.72, dz * 0.64}, 0.09, 0.07, 10, true, true)
			m.steel.addBox(dx*0.58, 0.74, dz*0.58, 0.14, 0.12, 0.14)
		}
	}
}

// mmslBuildPod builds a helicopter/fighter cylindrical 19-tube unguided rocket launcher pod on a pylon.
func mmslBuildPod(m *mmslMaterials, opts mmslOptions, rng *rand.Rand) {
	const (
		segs  = 24
		rPod  = 0.225
		cy    = 0.58
		zFace = 0.72
		zRear = -0.82
	)

	// Main cylindrical pod housing with tapered aerodynamic front nose collar and rear blast shroud.
	m.fuselage.addLatheZ([][2]float64{
		{zFace + 0.16, rPod * 0.86},
		{zFace + 0.02, rPod},
		{zRear + 0.08, rPod},
		{zRear - 0.12, rPod * 0.88},
	}, 0, cy, segs, true, true)

	// Front armored tube faceplate recess.
	m.dolly.addLatheZ([][2]float64{
		{zFace + 0.02, rPod * 0.92},
		{zFace - 0.01, rPod * 0.92},
	}, 0, cy, segs, true, true)

	// 19-tube hexagonal rocket array (1 center + 6 inner ring + 12 outer ring).
	tubeCenters := make([][2]float64, 0, 19)
	tubeCenters = append(tubeCenters, [2]float64{0, 0})
	const rStep = 0.076
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		tubeCenters = append(tubeCenters, [2]float64{math.Cos(ang) * rStep, math.Sin(ang) * rStep})
	}
	for i := 0; i < 12; i++ {
		ang := float64(i) * math.Pi / 6.0
		r := rStep * 2.0
		if i%2 == 1 {
			r = rStep * math.Sqrt(3.0)
		}
		tubeCenters = append(tubeCenters, [2]float64{math.Cos(ang) * r, math.Sin(ang) * r})
	}
	for idx, tc := range tubeCenters {
		tx := tc[0]
		ty := cy + tc[1]
		// Steel rocket launch tube lip protruding at front and rear.
		m.steel.addCylinderBetween([3]float64{tx, ty, zFace + 0.14}, [3]float64{tx, ty, zFace - 0.02}, 0.031, 0.031, 10, true, true)
		m.steel.addCylinderBetween([3]float64{tx, ty, zRear + 0.02}, [3]float64{tx, ty, zRear - 0.15}, 0.030, 0.030, 10, true, true)
		// Deterministic loaded rocket warheads peeking from most tubes.
		if idx == 0 || rng.Float64() < 0.78 {
			m.seeker.addCylinderBetween([3]float64{tx, ty, zFace + 0.12}, [3]float64{tx, ty, zFace + 0.22}, 0.024, 0.006, 8, false, true)
		}
	}

	// Radial stabilizer strakes / reinforcement rails around pod body (4 or 6).
	for i := 0; i < opts.Fins; i++ {
		ang := math.Pi/float64(opts.Fins) + 2*math.Pi*float64(i)/float64(opts.Fins)
		m.steel.addSweptFinZ(0.45, -0.58, 0.36, -0.56, rPod*0.97, 0.042, 0.014, ang, cy)
	}

	// Dorsal aerodynamic aircraft weapons pylon + sway braces.
	m.dolly.addBox(0, cy+rPod+0.15, -0.02, 0.09, 0.28, 0.92)
	m.steel.addBox(0, cy+rPod+0.30, -0.02, 0.16, 0.04, 0.72)
	for _, zBrace := range []float64{0.26, -0.30} {
		m.steel.addCylinderBetween([3]float64{-0.14, cy + rPod*0.86, zBrace}, [3]float64{-0.04, cy + rPod + 0.08, zBrace}, 0.018, 0.018, 8, true, true)
		m.steel.addCylinderBetween([3]float64{0.14, cy + rPod*0.86, zBrace}, [3]float64{0.04, cy + rPod + 0.08, zBrace}, 0.018, 0.018, 8, true, true)
	}

	// Optional ordnance bands.
	if opts.Bands {
		m.bandYellow.addLatheZ([][2]float64{
			{0.52, rPod * 1.015},
			{0.40, rPod * 1.015},
		}, 0, cy, segs, true, true)
		m.bandRed.addLatheZ([][2]float64{
			{-0.46, rPod * 1.015},
			{-0.56, rPod * 1.015},
		}, 0, cy, segs, true, true)
	}

	// Optional wheeled munitions cart underneath.
	if opts.Dolly {
		mmslAddWheeledDolly(m, cy, rPod, 0.48, -0.52, 0.72)
	}
}

// mmslBuildSciFi builds an angular sci-fi starfighter plasma torpedo/missile with glowing
// thruster core, containment rings, and swept plasma vanes.
func mmslBuildSciFi(m *mmslMaterials, opts mmslOptions, rng *rand.Rand) {
	const (
		segs = 6 // Angular hexagonal sci-fi fuselage.
		cy   = 0.66
	)
	ringShift := (rng.Float64() - 0.5) * 0.04

	// Angular hexagonal armored hull.
	m.fuselage.addLatheZ([][2]float64{
		{1.58, 0.07},
		{1.22, 0.17},
		{0.55, 0.19},
		{-0.95, 0.18},
		{-1.42, 0.13},
	}, 0, cy, segs, true, true)

	// Glowing plasma seeker core at nose.
	m.glow.addLatheZ([][2]float64{
		{1.70, 0.015},
		{1.62, 0.068},
		{1.54, 0.068},
	}, 0, cy, 12, true, true)

	// Forward armored sensor mandibles flanking the seeker core.
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		dx := math.Cos(ang) * 0.115
		dy := math.Sin(ang) * 0.115
		m.steel.addCylinderBetween(
			[3]float64{dx, cy + dy, 1.32},
			[3]float64{dx * 0.75, cy + dy*0.75, 1.72},
			0.022, 0.010, 6, true, true,
		)
	}

	// Glowing plasma containment rings along fuselage.
	for _, zRing := range []float64{0.82 + ringShift, 0.10 + ringShift, -0.62 + ringShift} {
		m.glow.addLatheZ([][2]float64{
			{zRing + 0.04, 0.204},
			{zRing - 0.04, 0.204},
		}, 0, cy, segs, true, true)
		m.steel.addLatheZ([][2]float64{
			{zRing + 0.07, 0.198},
			{zRing + 0.04, 0.198},
		}, 0, cy, segs, true, true)
		m.steel.addLatheZ([][2]float64{
			{zRing - 0.04, 0.198},
			{zRing - 0.07, 0.198},
		}, 0, cy, segs, true, true)
	}

	// Swept plasma vanes (4 or 6) with glowing outer edge conduits.
	rollOffset := math.Pi / float64(opts.Fins)
	for i := 0; i < opts.Fins; i++ {
		ang := rollOffset + 2*math.Pi*float64(i)/float64(opts.Fins)
		m.fuselage.addSweptFinZ(-0.55, -1.32, -1.08, -1.52, 0.16, 0.34, 0.020, ang, cy)
		// Glowing plasma edge strip along vane tip.
		rTip := 0.16 + 0.34
		tx := math.Cos(ang) * rTip
		ty := cy + math.Sin(ang)*rTip
		m.glow.addCylinderBetween([3]float64{tx, ty, -1.08}, [3]float64{tx, ty, -1.52}, 0.014, 0.012, 6, true, true)
		// Forward small stabilizer blades.
		m.steel.addSweptFinZ(1.02, 0.68, 0.78, 0.64, 0.17, 0.12, 0.012, ang, cy)
	}

	// Glowing ion thruster nozzle core + brushed steel shroud.
	m.steel.addLatheZ([][2]float64{
		{-1.40, 0.145},
		{-1.60, 0.165},
		{-1.60, 0.130},
		{-1.42, 0.115},
	}, 0, cy, 12, true, true)
	m.glow.addLatheZ([][2]float64{
		{-1.44, 0.110},
		{-1.64, 0.085},
		{-1.68, 0.030},
	}, 0, cy, 12, true, true)

	// Optional hazard bands.
	if opts.Bands {
		m.bandYellow.addLatheZ([][2]float64{
			{0.46, 0.198},
			{0.34, 0.198},
		}, 0, cy, segs, true, true)
		m.bandRed.addLatheZ([][2]float64{
			{-0.26, 0.194},
			{-0.36, 0.194},
		}, 0, cy, segs, true, true)
	}

	// Optional wheeled ordnance cradle.
	if opts.Dolly {
		mmslAddWheeledDolly(m, cy, 0.19, 0.78, -0.78, 0.76)
	}
}

// mmslAddWheeledDolly builds a ground munitions transport trolley supporting a horizontal missile.
func mmslAddWheeledDolly(m *mmslMaterials, missileY, missileR, zFront, zRear, trackW float64) {
	halfW := trackW * 0.5
	wheelR := 0.11
	axleY := wheelR
	frameY := 0.26
	cradleY := missileY - missileR - 0.02
	if cradleY < frameY+0.08 {
		cradleY = frameY + 0.08
	}

	// Longitudinal steel side rails.
	railLen := (zFront - zRear) + 0.30
	railZ := (zFront + zRear) * 0.5
	m.dolly.addBox(-halfW*0.72, frameY, railZ, 0.055, 0.055, railLen)
	m.dolly.addBox(halfW*0.72, frameY, railZ, 0.055, 0.055, railLen)

	// Front and rear cross-members + U-cradle upright supports hugging the missile.
	for _, zPos := range []float64{zFront, zRear} {
		m.dolly.addBox(0, frameY, zPos, trackW*0.78, 0.05, 0.06)
		// Angled A-frame legs from side rails to cradle saddle.
		m.dolly.addCylinderBetween([3]float64{-halfW * 0.68, frameY, zPos}, [3]float64{-missileR * 0.85, cradleY, zPos}, 0.026, 0.024, 8, true, true)
		m.dolly.addCylinderBetween([3]float64{halfW * 0.68, frameY, zPos}, [3]float64{missileR * 0.85, cradleY, zPos}, 0.026, 0.024, 8, true, true)
		// Curved/V-shaped steel cradle pads.
		m.steel.addBox(0, cradleY-0.01, zPos, missileR*1.65, 0.032, 0.09)
		m.steel.addBox(-missileR*0.92, cradleY+missileR*0.32, zPos, 0.03, missileR*0.65, 0.09)
		m.steel.addBox(missileR*0.92, cradleY+missileR*0.32, zPos, 0.03, missileR*0.65, 0.09)

		// Wheel axle + vertical axle brackets.
		m.steel.addCylinderBetween([3]float64{-halfW, axleY, zPos}, [3]float64{halfW, axleY, zPos}, 0.022, 0.022, 10, true, true)
		m.dolly.addBox(-halfW*0.72, (frameY+axleY)*0.5, zPos, 0.04, frameY-axleY, 0.05)
		m.dolly.addBox(halfW*0.72, (frameY+axleY)*0.5, zPos, 0.04, frameY-axleY, 0.05)

		// Left and right wheels (tires + steel hubs).
		for _, sx := range []float64{-halfW, halfW} {
			m.dolly.addCylinderBetween([3]float64{sx - 0.035, axleY, zPos}, [3]float64{sx + 0.035, axleY, zPos}, wheelR, wheelR, 14, true, true)
			m.steel.addCylinderBetween([3]float64{sx - 0.042, axleY, zPos}, [3]float64{sx + 0.042, axleY, zPos}, wheelR*0.48, wheelR*0.48, 12, true, true)
		}
	}

	// Front tow bar + pull handle.
	towTipZ := zFront + 0.52
	m.steel.addCylinderBetween([3]float64{-halfW * 0.45, frameY, zFront + 0.10}, [3]float64{0, frameY - 0.02, towTipZ}, 0.020, 0.018, 8, true, true)
	m.steel.addCylinderBetween([3]float64{halfW * 0.45, frameY, zFront + 0.10}, [3]float64{0, frameY - 0.02, towTipZ}, 0.020, 0.018, 8, true, true)
	m.steel.addCylinderBetween([3]float64{-0.10, frameY - 0.02, towTipZ}, [3]float64{0.10, frameY - 0.02, towTipZ}, 0.022, 0.022, 8, true, true)
}

// --- Low-level procedural geometry helpers ---

func (m *mmslSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmslNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmslSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmslSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mmslSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	e1 := mmslSub3(p1, p0)
	e2 := mmslSub3(p3, p0)
	n := mmslCross3(e1, e2)
	v0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	v1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	v2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	v3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addQuad(v0, v1, v2, v3)
}

func (m *mmslSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mmslSubmesh) addOrientedBox(center, axX, axY, axZ [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) [3]float64 {
		return [3]float64{
			center[0] + x*axX[0] + y*axY[0] + z*axZ[0],
			center[1] + x*axX[1] + y*axY[1] + z*axZ[1],
			center[2] + x*axX[2] + y*axY[2] + z*axZ[2],
		}
	}
	// +Z
	m.addFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	// -Z
	m.addFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
	// +X
	m.addFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	// -X
	m.addFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	// +Y
	m.addFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	// -Y
	m.addFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
}

// addLatheZ revolves a profile of [z, radius] pairs around the Z axis centered at (cx, cy).
func (m *mmslSubmesh) addLatheZ(profile [][2]float64, cx, cy float64, segs int, capStart, capEnd bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for i, pr := range profile {
		z, r := pr[0], pr[1]
		var dz, dr float64
		if i == 0 {
			dz = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		} else if i == len(profile)-1 {
			dz = profile[i][0] - profile[i-1][0]
			dr = profile[i][1] - profile[i-1][1]
		} else {
			dz = profile[i+1][0] - profile[i-1][0]
			dr = profile[i+1][1] - profile[i-1][1]
		}
		// Outward radial normal in (z, r) plane.
		nr := -dz
		nz := dr
		if dz > 0 {
			nr = dz
			nz = -dr
		}
		vCoord := float64(i) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + ca*r
			py := cy + sa*r
			ring[s] = m.addVertex(px, py, z, ca*nr, sa*nr, nz, u, vCoord)
		}
		rings[i] = ring
	}

	flip := profile[len(profile)-1][0] > profile[0][0]
	for i := 0; i < len(profile)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for s := 0; s < segs; s++ {
			if flip {
				m.addQuad(r0[s], r0[s+1], r1[s+1], r1[s])
			} else {
				m.addQuad(r0[s], r1[s], r1[s+1], r0[s+1])
			}
		}
	}

	if capStart && profile[0][1] > 1e-5 {
		z, r := profile[0][0], profile[0][1]
		nz := 1.0
		if flip {
			nz = -1.0
		}
		cIdx := m.addVertex(cx, cy, z, 0, 0, nz, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+ca*r, cy+sa*r, z, 0, 0, nz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			if nz > 0 {
				m.addTri(cIdx, capRing[s], capRing[s+1])
			} else {
				m.addTri(cIdx, capRing[s+1], capRing[s])
			}
		}
	}

	if capEnd && profile[len(profile)-1][1] > 1e-5 {
		z, r := profile[len(profile)-1][0], profile[len(profile)-1][1]
		nz := -1.0
		if flip {
			nz = 1.0
		}
		cIdx := m.addVertex(cx, cy, z, 0, 0, nz, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+ca*r, cy+sa*r, z, 0, 0, nz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			if nz > 0 {
				m.addTri(cIdx, capRing[s], capRing[s+1])
			} else {
				m.addTri(cIdx, capRing[s+1], capRing[s])
			}
		}
	}
}

// addLatheY revolves a profile of [y, radius] pairs around the Y axis centered at (cx, cz).
func (m *mmslSubmesh) addLatheY(profile [][2]float64, cx, cz float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(profile))
	for i, pr := range profile {
		y, r := pr[0], pr[1]
		var dy, dr float64
		if i == 0 {
			dy = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		} else if i == len(profile)-1 {
			dy = profile[i][0] - profile[i-1][0]
			dr = profile[i][1] - profile[i-1][1]
		} else {
			dy = profile[i+1][0] - profile[i-1][0]
			dr = profile[i+1][1] - profile[i-1][1]
		}
		nr := dy
		ny := -dr
		if dy < 0 {
			nr = -dy
			ny = dr
		}
		vCoord := float64(i) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + ca*r
			pz := cz + sa*r
			ring[s] = m.addVertex(px, y, pz, ca*nr, ny, sa*nr, u, vCoord)
		}
		rings[i] = ring
	}

	for i := 0; i < len(profile)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for s := 0; s < segs; s++ {
			m.addQuad(r0[s], r1[s], r1[s+1], r0[s+1])
		}
	}

	if capBottom && profile[0][1] > 1e-5 {
		y, r := profile[0][0], profile[0][1]
		cIdx := m.addVertex(cx, y, cz, 0, -1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+ca*r, y, cz+sa*r, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capRing[s], capRing[s+1])
		}
	}

	if capTop && profile[len(profile)-1][1] > 1e-5 {
		y, r := profile[len(profile)-1][0], profile[len(profile)-1][1]
		cIdx := m.addVertex(cx, y, cz, 0, 1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+ca*r, y, cz+sa*r, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capRing[s+1], capRing[s])
		}
	}
}

// addCylinderBetween creates a tapered cylinder connecting p0 (radius r0) to p1 (radius r1).
func (m *mmslSubmesh) addCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mmslSub3(p1, p0)
	length := mmslLen3(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mmslNorm3(mmslCross3(ref, dir))
	vAxis := mmslCross3(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		n := [3]float64{
			rad[0] + dir[0]*slope,
			rad[1] + dir[1]*slope,
			rad[2] + dir[2]*slope,
		}
		ring0[s] = m.addVertex(
			p0[0]+rad[0]*r0, p0[1]+rad[1]*r0, p0[2]+rad[2]*r0,
			n[0], n[1], n[2], u, 0,
		)
		ring1[s] = m.addVertex(
			p1[0]+rad[0]*r1, p1[1]+rad[1]*r1, p1[2]+rad[2]*r1,
			n[0], n[1], n[2], u, 1,
		)
	}
	for s := 0; s < segs; s++ {
		m.addQuad(ring0[s], ring0[s+1], ring1[s+1], ring1[s])
	}

	if cap0 && r0 > 1e-5 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -dir[0], -dir[1], -dir[2], 0.5, 0.5)
		capR := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := [3]float64{
				ca*uAxis[0] + sa*vAxis[0],
				ca*uAxis[1] + sa*vAxis[1],
				ca*uAxis[2] + sa*vAxis[2],
			}
			capR[s] = m.addVertex(p0[0]+rad[0]*r0, p0[1]+rad[1]*r0, p0[2]+rad[2]*r0, -dir[0], -dir[1], -dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capR[s+1], capR[s])
		}
	}

	if cap1 && r1 > 1e-5 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], dir[0], dir[1], dir[2], 0.5, 0.5)
		capR := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := [3]float64{
				ca*uAxis[0] + sa*vAxis[0],
				ca*uAxis[1] + sa*vAxis[1],
				ca*uAxis[2] + sa*vAxis[2],
			}
			capR[s] = m.addVertex(p1[0]+rad[0]*r1, p1[1]+rad[1]*r1, p1[2]+rad[2]*r1, dir[0], dir[1], dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capR[s], capR[s+1])
		}
	}
}

// addSweptFinZ creates a swept trapezoidal fin radiating outward at angleRad from a horizontal Z-axis missile.
func (m *mmslSubmesh) addSweptFinZ(zRootStart, zRootEnd, zTipStart, zTipEnd, rRoot, span, thickness, angleRad, centerY float64) {
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	tx, ty := -sa, ca // Tangent perpendicular to fin plane.
	ht := thickness * 0.5
	rTip := rRoot + span

	pt := func(r, z, side float64) [3]float64 {
		return [3]float64{
			ca*r + tx*side,
			centerY + sa*r + ty*side,
			z,
		}
	}

	rLEPos, rTEPos := pt(rRoot, zRootStart, ht), pt(rRoot, zRootEnd, ht)
	tLEPos, tTEPos := pt(rTip, zTipStart, ht*0.55), pt(rTip, zTipEnd, ht*0.55)
	rLENeg, rTENeg := pt(rRoot, zRootStart, -ht), pt(rRoot, zRootEnd, -ht)
	tLENeg, tTENeg := pt(rTip, zTipStart, -ht*0.55), pt(rTip, zTipEnd, -ht*0.55)

	// Two broad faces.
	m.addFlatQuad(rLEPos, rTEPos, tTEPos, tLEPos)
	m.addFlatQuad(rTENeg, rLENeg, tLENeg, tTENeg)
	// Leading edge, trailing edge, tip edge, and root cap.
	m.addFlatQuad(rLENeg, tLENeg, tLEPos, rLEPos)
	m.addFlatQuad(rTEPos, tTEPos, tTENeg, rTENeg)
	m.addFlatQuad(tLEPos, tTEPos, tTENeg, tLENeg)
	m.addFlatQuad(rLENeg, rTENeg, rTEPos, rLEPos)
}

// addSweptFinY creates a swept trapezoidal fin radiating outward at angleRad from a vertical Y-axis missile.
func (m *mmslSubmesh) addSweptFinY(yRootStart, yRootEnd, yTipStart, yTipEnd, rRoot, span, thickness, angleRad float64) {
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	tx, tz := -sa, ca
	ht := thickness * 0.5
	rTip := rRoot + span

	pt := func(r, y, side float64) [3]float64 {
		return [3]float64{
			ca*r + tx*side,
			y,
			sa*r + tz*side,
		}
	}

	rLEPos, rTEPos := pt(rRoot, yRootStart, ht), pt(rRoot, yRootEnd, ht)
	tLEPos, tTEPos := pt(rTip, yTipStart, ht*0.55), pt(rTip, yTipEnd, ht*0.55)
	rLENeg, rTENeg := pt(rRoot, yRootStart, -ht), pt(rRoot, yRootEnd, -ht)
	tLENeg, tTENeg := pt(rTip, yTipStart, -ht*0.55), pt(rTip, yTipEnd, -ht*0.55)

	m.addFlatQuad(rLEPos, rTEPos, tTEPos, tLEPos)
	m.addFlatQuad(rTENeg, rLENeg, tLENeg, tTENeg)
	m.addFlatQuad(rLENeg, rLEPos, tLEPos, tLENeg)
	m.addFlatQuad(rTEPos, rTENeg, tTENeg, tTEPos)
	m.addFlatQuad(tLEPos, tTEPos, tTENeg, tLENeg)
	m.addFlatQuad(rLENeg, rTENeg, rTEPos, rLEPos)
}

func mmslSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmslCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mmslLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mmslNorm3(v [3]float64) [3]float64 {
	nx, ny, nz := mmslNormalize3(v[0], v[1], v[2])
	return [3]float64{nx, ny, nz}
}

func mmslNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-9 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mmslCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}
