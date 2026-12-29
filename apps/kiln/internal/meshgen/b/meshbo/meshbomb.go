package meshbo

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

const (
	mbmbDefaultPreset = "cartoon"
	mbmbDefaultScale  = 1.0
	mbmbDefaultSpark  = true
	mbmbDefaultStand  = true
	mbmbDefaultSticks = 7
	mbmbDefaultSeed   = int64(1)

	mbmbMinSticks = 3
	mbmbMaxSticks = 9
)

var MeshbombCommand = &clikit.Command{
	Name:    "meshbomb",
	Summary: "Generate procedural bomb and explosive objective prop GLBs (cartoon, aerial, c4, dynamite, depthcharge, scifi)",
	Define:  mbmbDefine,
}

type mbmbOptions struct {
	Preset string
	Scale  float64
	Spark  bool
	Stand  bool
	Sticks int
	Finish string
	Seed   int64
}

type mbmbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Spark     bool       `json:"spark"`
	Stand     bool       `json:"stand"`
	Sticks    int        `json:"sticks"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbmbResult struct {
	clikit.Result
	mbmbReport
}

func mbmbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		spark   bool
		stand   bool
		sticks  int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbmbDefaultPreset, "bomb `style`: cartoon, aerial, c4, dynamite, depthcharge, or scifi")
	fs.Float64Var(&scale, "scale", mbmbDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&spark, "spark", mbmbDefaultSpark, "include lit spark or emissive armed LED/countdown readout")
	fs.BoolVar(&stand, "stand", mbmbDefaultStand, "include ordnance cradle or wheeled dolly")
	fs.IntVar(&sticks, "sticks", mbmbDefaultSticks, "number of dynamite `sticks` for the dynamite style (3..9)")
	fs.StringVar(&finish, "finish", "", "casing material `finish`: iron, olive, tactical, red, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbmbDefaultSeed, "deterministic PRNG `seed` for fuse curl, spark rays, and wiring variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bomb takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bomb needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cartoon", "aerial", "c4", "dynamite", "depthcharge", "scifi":
		default:
			return clikit.Usagef("-style must be cartoon, aerial, c4, dynamite, depthcharge, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if sticks < mbmbMinSticks || sticks > mbmbMaxSticks {
			return clikit.Usagef("-sticks must be in [%d, %d], got %d", mbmbMinSticks, mbmbMaxSticks, sticks)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "iron", "olive", "tactical", "red", "scifi":
			default:
				return clikit.Usagef("-finish must be iron, olive, tactical, red, or scifi, got %q", finish)
			}
		}

		opts := mbmbOptions{
			Preset: preset,
			Scale:  scale,
			Spark:  spark,
			Stand:  stand,
			Sticks: sticks,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mbmbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbmbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbomb"},
			mbmbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, spark=%t, stand=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Spark, rep.Stand, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Palette, materials, and top-level builder
// -----------------------------------------------------------------------------

type mbmbMatSpec struct {
	name      string
	color     [3]float64 // linear RGB
	roughness float32
	metallic  float32
	emissive  [3]float64 // linear RGB
}

type mbmbBuckets struct {
	casing   *mbmbSubmesh
	hazard   *mbmbSubmesh
	accent   *mbmbSubmesh
	tactical *mbmbSubmesh
	emissive *mbmbSubmesh
	stand    *mbmbSubmesh
}

func mbmbNewBuckets() *mbmbBuckets {
	return &mbmbBuckets{
		casing:   &mbmbSubmesh{},
		hazard:   &mbmbSubmesh{},
		accent:   &mbmbSubmesh{},
		tactical: &mbmbSubmesh{},
		emissive: &mbmbSubmesh{},
		stand:    &mbmbSubmesh{},
	}
}

func mbmbDefaultFinishForPreset(preset string) string {
	switch preset {
	case "cartoon":
		return "iron"
	case "aerial", "depthcharge":
		return "olive"
	case "c4":
		return "tactical"
	case "dynamite":
		return "red"
	case "scifi":
		return "scifi"
	default:
		return "iron"
	}
}

func mbmbCasingMaterial(finish string) mbmbMatSpec {
	switch finish {
	case "olive":
		return mbmbMatSpec{
			name:      "bomb_casing_olive",
			color:     mbmbSRGBHex(0x46, 0x52, 0x38),
			roughness: 0.56,
			metallic:  0.34,
		}
	case "tactical":
		return mbmbMatSpec{
			name:      "bomb_casing_tactical",
			color:     mbmbSRGBHex(0x8e, 0x86, 0x6f),
			roughness: 0.78,
			metallic:  0.06,
		}
	case "red":
		return mbmbMatSpec{
			name:      "bomb_casing_red",
			color:     mbmbSRGBHex(0xb8, 0x26, 0x22),
			roughness: 0.64,
			metallic:  0.05,
		}
	case "scifi":
		return mbmbMatSpec{
			name:      "bomb_casing_scifi",
			color:     mbmbSRGBHex(0x2c, 0x35, 0x44),
			roughness: 0.34,
			metallic:  0.72,
		}
	default: // iron
		return mbmbMatSpec{
			name:      "bomb_casing_iron",
			color:     mbmbSRGBHex(0x25, 0x28, 0x2e),
			roughness: 0.50,
			metallic:  0.78,
		}
	}
}

func mbmbAccentMaterial(preset string) mbmbMatSpec {
	switch preset {
	case "cartoon":
		return mbmbMatSpec{
			name:      "bomb_fuse_rope",
			color:     mbmbSRGBHex(0xb8, 0x94, 0x5d),
			roughness: 0.90,
			metallic:  0.02,
		}
	case "dynamite":
		return mbmbMatSpec{
			name:      "bomb_dynamite_wrap",
			color:     mbmbSRGBHex(0xc8, 0x32, 0x28),
			roughness: 0.68,
			metallic:  0.04,
		}
	default:
		return mbmbMatSpec{
			name:      "bomb_metal_hardware",
			color:     mbmbSRGBHex(0x8f, 0x97, 0xa1),
			roughness: 0.36,
			metallic:  0.84,
		}
	}
}

func mbmbEmissiveMaterial(preset string) mbmbMatSpec {
	switch preset {
	case "cartoon":
		c := mbmbSRGBHex(0xff, 0x98, 0x22)
		return mbmbMatSpec{
			name:      "bomb_spark_emissive",
			color:     c,
			roughness: 0.20,
			metallic:  0.05,
			emissive:  [3]float64{c[0] * 2.6, c[1] * 2.6, c[2] * 2.6},
		}
	case "scifi":
		c := mbmbSRGBHex(0x22, 0xe4, 0xff)
		return mbmbMatSpec{
			name:      "bomb_core_emissive",
			color:     c,
			roughness: 0.16,
			metallic:  0.10,
			emissive:  [3]float64{c[0] * 2.4, c[1] * 2.4, c[2] * 2.4},
		}
	default:
		c := mbmbSRGBHex(0xff, 0x24, 0x1a)
		return mbmbMatSpec{
			name:      "bomb_led_emissive",
			color:     c,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  [3]float64{c[0] * 2.4, c[1] * 2.4, c[2] * 2.4},
		}
	}
}

func mbmbBuild(opts mbmbOptions) (*scenemodel.Built, mbmbReport, error) {
	finish := opts.Finish
	if finish == "" {
		finish = mbmbDefaultFinishForPreset(opts.Preset)
	}

	b := mbmbNewBuckets()
	rng := mbmbNewRNG(opts.Seed)

	switch opts.Preset {
	case "cartoon":
		mbmbBuildCartoon(opts, rng, b)
	case "aerial":
		mbmbBuildAerial(opts, rng, b)
	case "c4":
		mbmbBuildC4(opts, rng, b)
	case "dynamite":
		mbmbBuildDynamite(opts, rng, b)
	case "depthcharge":
		mbmbBuildDepthCharge(opts, rng, b)
	case "scifi":
		mbmbBuildSciFi(opts, rng, b)
	default:
		return nil, mbmbReport{}, fmt.Errorf("gen mesh bomb: unsupported style %q", opts.Preset)
	}

	allBuckets := []*mbmbSubmesh{b.casing, b.hazard, b.accent, b.tactical, b.emissive, b.stand}
	mbmbScaleAndGround(allBuckets, opts.Scale)

	specs := []struct {
		mesh *mbmbSubmesh
		spec mbmbMatSpec
	}{
		{mesh: b.casing, spec: mbmbCasingMaterial(finish)},
		{
			mesh: b.hazard,
			spec: mbmbMatSpec{
				name:      "bomb_hazard_band",
				color:     mbmbSRGBHex(0xe6, 0xb8, 0x22),
				roughness: 0.44,
				metallic:  0.22,
			},
		},
		{mesh: b.accent, spec: mbmbAccentMaterial(opts.Preset)},
		{
			mesh: b.tactical,
			spec: mbmbMatSpec{
				name:      "bomb_tactical_matte",
				color:     mbmbSRGBHex(0x1c, 0x20, 0x24),
				roughness: 0.78,
				metallic:  0.14,
			},
		},
		{mesh: b.emissive, spec: mbmbEmissiveMaterial(opts.Preset)},
		{
			mesh: b.stand,
			spec: mbmbMatSpec{
				name:      "bomb_steel_cradle",
				color:     mbmbSRGBHex(0x4b, 0x54, 0x5f),
				roughness: 0.42,
				metallic:  0.80,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(s.spec.color[0]),
				Y: float32(s.spec.color[1]),
				Z: float32(s.spec.color[2]),
				W: 1.0,
			},
			Roughness: s.spec.roughness,
			Metallic:  s.spec.metallic,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bomb")
	if err := root.AddChild(node); err != nil {
		return nil, mbmbReport{}, fmt.Errorf("gen mesh bomb: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bomb": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bomb",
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

	rep := mbmbReport{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Spark:     opts.Spark,
		Stand:     opts.Stand,
		Sticks:    opts.Sticks,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mbmbCleanVec3(bMin),
		BoundsMax: mbmbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbmbWriteGLB(outPath string, opts mbmbOptions) (mbmbReport, error) {
	built, rep, err := mbmbBuild(opts)
	if err != nil {
		return mbmbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbmbReport{}, fmt.Errorf("gen mesh bomb: export glb: %w", err)
	}
	if err := mbmbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbmbReport{}, fmt.Errorf("gen mesh bomb: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: Cartoon cast-iron round bomb
// -----------------------------------------------------------------------------

func mbmbBuildCartoon(opts mbmbOptions, rng *mbmbRNG, b *mbmbBuckets) {
	r := 0.24
	cy := r
	if opts.Stand {
		cy += 0.055
		// Steel ring cradle with 4 flared support feet.
		mbmbAddTorus(b.stand, 0, 0.065, 0, r*0.72, 0.022, 24, 10, 1)
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			ca, sa := math.Cos(ang), math.Sin(ang)
			p0 := [3]float64{ca * r * 0.68, 0.062, sa * r * 0.68}
			p1 := [3]float64{ca * r * 0.88, 0.0, sa * r * 0.88}
			mbmbAddCylinderAxis(b.stand, p0, p1, 0.020, 0.024, 8, true, true)
			mbmbAddCylinder(b.stand, p1[0], 0.0, p1[2], 0.032, 0.026, 0.014, 10, true, true)
		}
	}

	// Spherical cast-iron body and subtle equatorial casting seam.
	mbmbAddSphere(b.casing, 0, cy, 0, r, r*0.98, r, 28, 18)
	mbmbAddTorus(b.casing, 0, cy, 0, r*0.995, 0.006, 28, 6, 1)

	// Top flanged fuse collar with rivets and brass collar ring.
	collarBase := cy + r*0.90
	mbmbAddCylinder(b.casing, 0, collarBase, 0, 0.088, 0.078, 0.034, 20, true, true)
	mbmbAddCylinder(b.casing, 0, collarBase+0.034, 0, 0.064, 0.060, 0.044, 20, true, true)
	mbmbAddTorus(b.hazard, 0, collarBase+0.072, 0, 0.062, 0.011, 20, 8, 1)
	// Inner recessed bore.
	mbmbAddCylinder(b.tactical, 0, collarBase+0.070, 0, 0.042, 0.042, 0.012, 16, false, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		rx := math.Cos(ang) * 0.074
		rz := math.Sin(ang) * 0.074
		mbmbAddSphere(b.accent, rx, collarBase+0.036, rz, 0.008, 0.006, 0.008, 8, 6)
	}

	// Curved braided rope fuse rising out of the collar.
	curlYaw := (rng.float64() - 0.5) * 0.9
	cosY, sinY := math.Cos(curlYaw), math.Sin(curlYaw)
	const fuseSteps = 18
	pts := make([][3]float64, fuseSteps)
	radii := make([]float64, fuseSteps)
	startY := collarBase + 0.076
	for i := 0; i < fuseSteps; i++ {
		t := float64(i) / float64(fuseSteps-1)
		// Smooth S-arch curving outward and slightly dipping at the tip.
		lx := 0.16*math.Sin(t*math.Pi*0.82) + 0.04*t*t
		ly := startY + 0.21*t - 0.09*math.Pow(t, 2.6)
		lz := 0.045 * math.Sin(t*math.Pi*1.5)
		pts[i] = [3]float64{
			lx*cosY - lz*sinY,
			ly,
			lx*sinY + lz*cosY,
		}
		// Slight braided rope modulation along the length.
		radii[i] = 0.0165 + 0.0018*math.Sin(t*math.Pi*14.0)
	}
	mbmbAddTube(b.accent, pts, radii, 10, true, true)
	// Charred tip cuff.
	tip := pts[len(pts)-1]
	prev := pts[len(pts)-2]
	mbmbAddCylinderAxis(b.tactical, prev, tip, 0.017, 0.015, 10, false, true)

	if opts.Spark {
		// Glowing starburst spark at the fuse tip.
		mbmbAddSphere(b.emissive, tip[0], tip[1], tip[2], 0.030, 0.030, 0.030, 12, 8)
		const rays = 8
		for i := 0; i < rays; i++ {
			theta := float64(i)*(2*math.Pi/float64(rays)) + (rng.float64()-0.5)*0.25
			phi := (rng.float64() - 0.35) * 1.1
			rayLen := 0.055 + rng.float64()*0.045
			dx := math.Cos(theta) * math.Cos(phi)
			dy := math.Sin(phi)
			dz := math.Sin(theta) * math.Cos(phi)
			end := [3]float64{tip[0] + dx*rayLen, tip[1] + dy*rayLen, tip[2] + dz*rayLen}
			mbmbAddCylinderAxis(b.emissive, tip, end, 0.009, 0.0015, 6, false, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Aerial general-purpose finned aircraft bomb
// -----------------------------------------------------------------------------

func mbmbBuildAerial(opts mbmbOptions, rng *mbmbRNG, b *mbmbBuckets) {
	bodyR := 0.175
	cy := bodyR + 0.02
	if opts.Stand {
		cy = 0.34
	}

	// Teardrop aviation bomb profile along X: nose at +0.68, tail cone at -0.58.
	profile := [][2]float64{
		{-0.58, 0.0},
		{-0.56, 0.052},
		{-0.42, 0.095},
		{-0.22, 0.145},
		{-0.02, bodyR},
		{0.20, bodyR},
		{0.38, 0.155},
		{0.52, 0.110},
		{0.62, 0.055},
		{0.66, 0.026},
		{0.68, 0.0},
	}
	mbmbAddLatheX(b.casing, cy, 0, profile, 28)

	// Yellow nose hazard band around the forward ogive.
	bandProfile := [][2]float64{
		{0.34, 0.164},
		{0.35, 0.166},
		{0.44, 0.140},
		{0.45, 0.136},
	}
	mbmbAddLatheX(b.hazard, cy, 0, bandProfile, 28)

	// Nose fuze spinner hub and 4 arming vane propeller blades.
	mbmbAddCylinderAxis(b.accent, [3]float64{0.65, cy, 0}, [3]float64{0.74, cy, 0}, 0.030, 0.018, 14, true, true)
	mbmbAddCylinderAxis(b.hazard, [3]float64{0.66, cy, 0}, [3]float64{0.69, cy, 0}, 0.034, 0.032, 14, true, true)
	propSpin := rng.float64() * math.Pi * 0.5
	for i := 0; i < 4; i++ {
		ang := propSpin + float64(i)*math.Pi*0.5
		uy := math.Cos(ang)
		uz := math.Sin(ang)
		// Tangential vector for pitched blade.
		ty := -uz
		tz := uy
		center := [3]float64{0.725, cy + uy*0.044, uz * 0.044}
		mbmbAddOrientedBox(b.accent, center,
			[3]float64{0.92, ty * 0.39, tz * 0.39},
			[3]float64{0, uy, uz},
			[3]float64{-0.39, ty * 0.92, tz * 0.92},
			0.004, 0.032, 0.011)
	}

	if opts.Spark {
		// Armed nose fuze indicator ring and glowing tip cap.
		mbmbAddTorus(b.emissive, 0.695, cy, 0, 0.028, 0.007, 16, 8, 0)
		mbmbAddSphere(b.emissive, 0.748, cy, 0, 0.016, 0.016, 0.016, 10, 8)
	}

	// Twin top suspension lugs.
	for _, lx := range []float64{-0.04, 0.22} {
		mbmbAddBox(b.accent, lx, cy+bodyR+0.006, 0, 0.044, 0.018, 0.026)
		mbmbAddTorus(b.accent, lx, cy+bodyR+0.024, 0, 0.024, 0.007, 14, 6, 2)
	}

	// 4 cruciform tail fins + square box tail shroud.
	finX0, finX1 := -0.66, -0.34
	finCenter := (finX0 + finX1) * 0.5
	finLen := finX1 - finX0
	finHalfSpan := 0.215
	// Vertical fin (Y) and horizontal fin (Z).
	mbmbAddBox(b.casing, finCenter, cy, 0, finLen, finHalfSpan*2, 0.012)
	mbmbAddBox(b.casing, finCenter, cy, 0, finLen, 0.012, finHalfSpan*2)

	// Box shroud connecting the outer fin tips.
	shroudX := -0.60
	shroudLen := 0.14
	shroudThick := 0.012
	mbmbAddBox(b.casing, shroudX, cy+finHalfSpan, 0, shroudLen, shroudThick, finHalfSpan*2+shroudThick)
	mbmbAddBox(b.casing, shroudX, cy-finHalfSpan, 0, shroudLen, shroudThick, finHalfSpan*2+shroudThick)
	mbmbAddBox(b.casing, shroudX, cy, finHalfSpan, shroudLen, finHalfSpan*2+shroudThick, shroudThick)
	mbmbAddBox(b.casing, shroudX, cy, -finHalfSpan, shroudLen, finHalfSpan*2+shroudThick, shroudThick)
	// Hazard stripe around the tail shroud rear rim.
	mbmbAddBox(b.hazard, -0.662, cy+finHalfSpan, 0, 0.022, shroudThick+0.004, finHalfSpan*2+shroudThick+0.004)
	mbmbAddBox(b.hazard, -0.662, cy-finHalfSpan, 0, 0.022, shroudThick+0.004, finHalfSpan*2+shroudThick+0.004)
	mbmbAddBox(b.hazard, -0.662, cy, finHalfSpan, 0.022, finHalfSpan*2+shroudThick+0.004, shroudThick+0.004)
	mbmbAddBox(b.hazard, -0.662, cy, -finHalfSpan, 0.022, finHalfSpan*2+shroudThick+0.004, shroudThick+0.004)

	if opts.Stand {
		// Wheeled ordnance dolly frame, cradles, axles, wheels, and front tow handle.
		wheelR := 0.085
		frameY := 0.11
		halfW := 0.23
		// Side longitudinal rails.
		mbmbAddBox(b.stand, 0.04, frameY, halfW, 0.86, 0.036, 0.036)
		mbmbAddBox(b.stand, 0.04, frameY, -halfW, 0.86, 0.036, 0.036)
		// Cross beams.
		for _, cx := range []float64{-0.26, 0.34} {
			mbmbAddBox(b.stand, cx, frameY, 0, 0.05, 0.036, halfW*2)
			// Cradle posts supporting the bomb belly.
			mbmbAddCylinderAxis(b.stand, [3]float64{cx, frameY + 0.015, halfW * 0.72}, [3]float64{cx, cy - bodyR*0.60, bodyR * 0.78}, 0.018, 0.016, 8, true, true)
			mbmbAddCylinderAxis(b.stand, [3]float64{cx, frameY + 0.015, -halfW * 0.72}, [3]float64{cx, cy - bodyR*0.60, -bodyR * 0.78}, 0.018, 0.016, 8, true, true)
			mbmbAddBox(b.stand, cx, cy-bodyR-0.01, 0, 0.05, 0.022, bodyR*1.4)
			// Axle and two rubber-tired wheels.
			mbmbAddCylinderAxis(b.stand, [3]float64{cx, wheelR, -halfW - 0.06}, [3]float64{cx, wheelR, halfW + 0.06}, 0.016, 0.016, 10, true, true)
			for _, side := range []float64{-1, 1} {
				wz := side * (halfW + 0.042)
				mbmbAddCylinderAxis(b.tactical, [3]float64{cx, wheelR, wz - 0.024}, [3]float64{cx, wheelR, wz + 0.024}, wheelR, wheelR, 18, true, true)
				mbmbAddCylinderAxis(b.accent, [3]float64{cx, wheelR, wz - 0.028}, [3]float64{cx, wheelR, wz + 0.028}, wheelR*0.44, wheelR*0.44, 14, true, true)
			}
		}
		// Front angled tow handle.
		mbmbAddCylinderAxis(b.stand, [3]float64{0.46, frameY, 0.14}, [3]float64{0.78, 0.30, 0.08}, 0.013, 0.013, 8, true, true)
		mbmbAddCylinderAxis(b.stand, [3]float64{0.46, frameY, -0.14}, [3]float64{0.78, 0.30, -0.08}, 0.013, 0.013, 8, true, true)
		mbmbAddCylinderAxis(b.tactical, [3]float64{0.78, 0.30, -0.11}, [3]float64{0.78, 0.30, 0.11}, 0.017, 0.017, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Tactical FPS C4 defusal satchel
// -----------------------------------------------------------------------------

func mbmbBuildC4(opts mbmbOptions, rng *mbmbRNG, b *mbmbBuckets) {
	baseY := 0.0
	if opts.Stand {
		// Low tactical mounting tray with corner clamps.
		mbmbAddBox(b.stand, 0, 0.014, 0, 0.34, 0.028, 0.23)
		for _, sx := range []float64{-0.155, 0.155} {
			for _, sz := range []float64{-0.10, 0.10} {
				mbmbAddBox(b.stand, sx, 0.038, sz, 0.028, 0.024, 0.028)
			}
		}
		baseY = 0.028
	}

	// Main C4 plastic explosive brick (two stacked putty blocks wrapped with straps).
	brickW, brickH, brickD := 0.27, 0.095, 0.165
	mbmbAddBox(b.casing, 0, baseY+brickH*0.5, 0, brickW, brickH, brickD)
	// Slight molded side ribs to break up the silhouette.
	mbmbAddBox(b.casing, 0, baseY+brickH*0.5, 0, brickW+0.010, brickH*0.72, brickD-0.016)
	mbmbAddBox(b.casing, 0, baseY+brickH*0.5, 0, brickW-0.016, brickH*0.72, brickD+0.010)

	// Two transverse black retention straps.
	for _, sx := range []float64{-0.088, 0.088} {
		mbmbAddBox(b.tactical, sx, baseY+brickH*0.5, 0, 0.026, brickH+0.008, brickD+0.014)
		// Buckle clasp on front face.
		mbmbAddBox(b.accent, sx, baseY+brickH*0.5, brickD*0.5+0.009, 0.032, 0.030, 0.010)
	}

	// Top tactical detonator chassis.
	detY := baseY + brickH
	detW, detH, detD := 0.175, 0.032, 0.128
	mbmbAddBox(b.tactical, -0.015, detY+detH*0.5, 0.004, detW, detH, detD)

	// 3x4 tactile keypad buttons on the left-front portion.
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			kx := -0.082 + float64(col)*0.022
			kz := -0.028 + float64(row)*0.021
			mbmbAddBox(b.accent, kx, detY+detH+0.005, kz, 0.015, 0.010, 0.014)
		}
	}

	// Recessed digital timer screen bezel on the right side.
	scrX, scrZ := 0.025, -0.010
	mbmbAddBox(b.tactical, scrX, detY+detH+0.003, scrZ, 0.072, 0.008, 0.044)
	readoutBucket := b.tactical
	if opts.Spark {
		readoutBucket = b.emissive
	}
	// Four stylized LED digit bars + colon dots.
	for d := 0; d < 4; d++ {
		dx := scrX - 0.024 + float64(d)*0.016
		if d >= 2 {
			dx += 0.004
		}
		mbmbAddBox(readoutBucket, dx, detY+detH+0.008, scrZ-0.007, 0.009, 0.004, 0.004)
		mbmbAddBox(readoutBucket, dx, detY+detH+0.008, scrZ+0.007, 0.009, 0.004, 0.004)
		mbmbAddBox(readoutBucket, dx+0.003, detY+detH+0.008, scrZ, 0.003, 0.004, 0.016)
	}
	// Armed status LED dome beside the screen.
	mbmbAddSphere(readoutBucket, scrX+0.022, detY+detH+0.009, scrZ+0.032, 0.008, 0.007, 0.008, 10, 6)

	// Corner whip antenna.
	antX, antZ := -0.088, -0.046
	mbmbAddCylinder(b.accent, antX, detY+detH, antZ, 0.010, 0.008, 0.016, 10, true, true)
	mbmbAddCylinder(b.tactical, antX, detY+detH+0.016, antZ, 0.0045, 0.0022, 0.145, 8, false, true)
	mbmbAddSphere(b.tactical, antX, detY+detH+0.162, antZ, 0.005, 0.005, 0.005, 8, 6)

	// Blasting cap plugs embedded in the right side of the C4 brick + curved wiring harness.
	plug1 := [3]float64{0.105, detY + 0.008, -0.032}
	plug2 := [3]float64{0.105, detY + 0.008, 0.032}
	mbmbAddCylinder(b.accent, plug1[0], detY-0.012, plug1[2], 0.009, 0.009, 0.024, 10, true, true)
	mbmbAddCylinder(b.accent, plug2[0], detY-0.012, plug2[2], 0.009, 0.009, 0.024, 10, true, true)

	archLift := 0.028 + rng.float64()*0.016
	wire1 := [][3]float64{
		{0.070, detY + 0.018, -0.020},
		{0.086, detY + 0.026 + archLift*0.6, -0.034},
		{0.102, detY + 0.024 + archLift*0.4, -0.038},
		plug1,
	}
	wire2 := [][3]float64{
		{0.070, detY + 0.018, 0.020},
		{0.088, detY + 0.024 + archLift*0.8, 0.038},
		{0.104, detY + 0.022 + archLift*0.3, 0.036},
		plug2,
	}
	wire3 := [][3]float64{
		{0.068, detY + 0.018, 0.00},
		{0.092, detY + 0.036 + archLift, 0.008},
		{0.112, detY + 0.020, 0.024},
		plug2,
	}
	mbmbAddTube(b.hazard, wire1, []float64{0.0042, 0.0042, 0.0042, 0.0042}, 8, true, true)
	mbmbAddTube(b.tactical, wire2, []float64{0.0042, 0.0042, 0.0042, 0.0042}, 8, true, true)
	mbmbAddTube(b.accent, wire3, []float64{0.0038, 0.0038, 0.0038, 0.0038}, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 4: Bundled TNT dynamite pack
// -----------------------------------------------------------------------------

func mbmbDynamiteOffsets(sticks int, r float64) [][2]float64 {
	pitch := r * 2.06
	switch sticks {
	case 3:
		h := pitch * math.Sqrt(3) / 2.0
		return [][2]float64{
			{0, h * 0.66},
			{-pitch * 0.5, -h * 0.34},
			{pitch * 0.5, -h * 0.34},
		}
	case 4:
		d := pitch * 0.5
		return [][2]float64{
			{-d, -d}, {d, -d}, {-d, d}, {d, d},
		}
	case 5:
		out := [][2]float64{{0, 0}}
		for i := 0; i < 4; i++ {
			a := float64(i)*math.Pi*0.5 + math.Pi*0.25
			out = append(out, [2]float64{math.Cos(a) * pitch, math.Sin(a) * pitch})
		}
		return out
	case 6:
		out := make([][2]float64, 0, 6)
		for i := 0; i < 6; i++ {
			a := float64(i) * math.Pi / 3.0
			out = append(out, [2]float64{math.Cos(a) * pitch, math.Sin(a) * pitch})
		}
		return out
	case 8:
		out := [][2]float64{{0, 0}}
		ringR := pitch * 1.15
		for i := 0; i < 7; i++ {
			a := float64(i) * 2 * math.Pi / 7.0
			out = append(out, [2]float64{math.Cos(a) * ringR, math.Sin(a) * ringR})
		}
		return out
	case 9:
		out := make([][2]float64, 0, 9)
		for ix := -1; ix <= 1; ix++ {
			for iz := -1; iz <= 1; iz++ {
				out = append(out, [2]float64{float64(ix) * pitch, float64(iz) * pitch})
			}
		}
		return out
	default: // 7 (classic 1 center + 6 hexagonal ring)
		out := [][2]float64{{0, 0}}
		for i := 0; i < 6; i++ {
			a := float64(i) * math.Pi / 3.0
			out = append(out, [2]float64{math.Cos(a) * pitch, math.Sin(a) * pitch})
		}
		return out
	}
}

func mbmbBuildDynamite(opts mbmbOptions, rng *mbmbRNG, b *mbmbBuckets) {
	stickR := 0.024
	stickLen := 0.30
	offsets := mbmbDynamiteOffsets(opts.Sticks, stickR)

	// Compute bundle outer radius for tape wraps and timer placement.
	maxDist := 0.0
	for _, off := range offsets {
		d := math.Hypot(off[0], off[1])
		if d > maxDist {
			maxDist = d
		}
	}
	bundleR := maxDist + stickR
	baseY := 0.0
	if opts.Stand {
		// Low steel ordnance cradle plate with side retainers.
		mbmbAddBox(b.stand, 0, 0.012, 0, bundleR*2.5, 0.024, bundleR*2.5)
		for i := 0; i < 4; i++ {
			a := float64(i)*math.Pi*0.5 + math.Pi*0.25
			mbmbAddBox(b.stand, math.Cos(a)*bundleR*1.12, 0.040, math.Sin(a)*bundleR*1.12, 0.018, 0.042, 0.018)
		}
		baseY = 0.024
	}

	// Build each dynamite stick with pinched top/bottom paper crimps.
	for i, off := range offsets {
		sx, sz := off[0], off[1]
		// Alternate slightly between casing and accent for subtle paper wrap contrast.
		target := b.casing
		if i%2 == 1 {
			target = b.accent
		}
		mbmbAddCylinder(target, sx, baseY+0.008, sz, stickR, stickR, stickLen-0.016, 14, false, false)
		mbmbAddCylinder(target, sx, baseY, sz, stickR*0.76, stickR, 0.008, 14, true, false)
		mbmbAddCylinder(target, sx, baseY+stickLen-0.008, sz, stickR, stickR*0.76, 0.008, 14, false, true)
		// Central blasting cap socket on top.
		mbmbAddCylinder(b.tactical, sx, baseY+stickLen-0.002, sz, 0.006, 0.005, 0.010, 8, false, true)
	}

	// Two black electrical tape bands wrapping around the bundle.
	for _, ty := range []float64{baseY + stickLen*0.24, baseY + stickLen*0.74} {
		mbmbAddCylinder(b.tactical, 0, ty-0.018, 0, bundleR+0.005, bundleR+0.005, 0.036, 24, true, true)
	}

	// Side-mounted classic clock timer module on the +Z face.
	clockR := 0.048
	clockY := baseY + stickLen*0.50
	clockZ := bundleR + 0.022
	mbmbAddCylinderAxis(b.tactical, [3]float64{0, clockY, clockZ - 0.016}, [3]float64{0, clockY, clockZ + 0.014}, clockR, clockR, 20, true, true)
	mbmbAddTorus(b.hazard, 0, clockY, clockZ+0.014, clockR*0.95, 0.006, 20, 8, 2)
	// Clock face and hands.
	mbmbAddCylinderAxis(b.accent, [3]float64{0, clockY, clockZ + 0.012}, [3]float64{0, clockY, clockZ + 0.016}, clockR*0.84, clockR*0.84, 20, false, true)
	mbmbAddBox(b.tactical, 0.009, clockY+0.010, clockZ+0.019, 0.022, 0.004, 0.004)
	mbmbAddBox(b.tactical, -0.006, clockY-0.012, clockZ+0.019, 0.004, 0.024, 0.004)
	// Top twin alarm bells on the timer clock.
	for _, bx := range []float64{-0.030, 0.030} {
		mbmbAddSphere(b.hazard, bx, clockY+clockR+0.010, clockZ, 0.016, 0.014, 0.014, 10, 6)
	}
	if opts.Spark {
		// Glowing armed LED indicator on the timer bezel.
		mbmbAddSphere(b.emissive, 0, clockY+clockR*0.52, clockZ+0.020, 0.009, 0.009, 0.009, 10, 6)
	}

	// Coiled wires routing from the timer into the top of the dynamite sticks.
	wireCount := len(offsets)
	if wireCount > 4 {
		wireCount = 4
	}
	for i := 0; i < wireCount; i++ {
		off := offsets[i]
		lift := 0.040 + rng.float64()*0.028
		pts := [][3]float64{
			{off[0] * 0.3, clockY + clockR*0.75, clockZ},
			{off[0] * 0.8, baseY + stickLen + lift*0.65, clockZ * 0.72},
			{off[0] * 1.05, baseY + stickLen + lift, off[1]*0.6 + 0.015},
			{off[0], baseY + stickLen + 0.004, off[1]},
		}
		target := b.tactical
		if i%2 == 0 {
			target = b.hazard
		}
		mbmbAddTube(target, pts, []float64{0.0038, 0.0038, 0.0038, 0.0038}, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Naval steel depth charge drum
// -----------------------------------------------------------------------------

func mbmbBuildDepthCharge(opts mbmbOptions, rng *mbmbRNG, b *mbmbBuckets) {
	drumR := 0.22
	drumLen := 0.72
	halfL := drumLen * 0.5
	cy := drumR
	if opts.Stand {
		cy = drumR + 0.085
	}

	// Main horizontal heavy steel drum along X.
	mbmbAddCylinderAxis(b.casing, [3]float64{-halfL, cy, 0}, [3]float64{halfL, cy, 0}, drumR, drumR, 28, true, true)

	// End rim flanges and twin raised rolling hoops.
	for _, rx := range []float64{-halfL + 0.018, -0.14, 0.14, halfL - 0.018} {
		mbmbAddTorus(b.casing, rx, cy, 0, drumR+0.008, 0.016, 28, 8, 0)
	}
	// Central yellow stencil hazard band.
	mbmbAddCylinderAxis(b.hazard, [3]float64{-0.065, cy, 0}, [3]float64{0.065, cy, 0}, drumR+0.004, drumR+0.004, 28, false, false)

	// Perimeter rivets on both end caps.
	for _, side := range []float64{-1, 1} {
		ex := side * (halfL + 0.004)
		for i := 0; i < 12; i++ {
			a := float64(i) * 2 * math.Pi / 12.0
			mbmbAddSphere(b.accent, ex, cy+math.Cos(a)*(drumR-0.028), math.Sin(a)*(drumR-0.028), 0.008, 0.008, 0.008, 6, 4)
		}
	}

	// Front (+X) hydrostatic depth-setting dial and central detonator pistol cap.
	mbmbAddCylinderAxis(b.hazard, [3]float64{halfL, cy, 0}, [3]float64{halfL + 0.032, cy, 0}, 0.095, 0.090, 20, true, true)
	mbmbAddCylinderAxis(b.accent, [3]float64{halfL + 0.030, cy, 0}, [3]float64{halfL + 0.056, cy, 0}, 0.042, 0.036, 16, true, true)
	// Hydrostatic pointer arm rotated deterministically by seed.
	dialAng := rng.float64() * 2 * math.Pi
	mbmbAddOrientedBox(b.tactical,
		[3]float64{halfL + 0.036, cy + math.Cos(dialAng)*0.036, math.Sin(dialAng) * 0.036},
		[3]float64{1, 0, 0},
		[3]float64{0, math.Cos(dialAng), math.Sin(dialAng)},
		[3]float64{0, -math.Sin(dialAng), math.Cos(dialAng)},
		0.006, 0.038, 0.008)

	// Rear (-X) priming plug and twin lifting eye handles.
	mbmbAddCylinderAxis(b.accent, [3]float64{-halfL - 0.028, cy, 0}, [3]float64{-halfL, cy, 0}, 0.052, 0.056, 16, true, true)
	for _, side := range []float64{-1, 1} {
		mbmbAddTorus(b.accent, -halfL-0.012, cy, side*0.135, 0.026, 0.008, 12, 6, 1)
	}

	if opts.Spark {
		// Armed hydrostatic indicator ring around the dial.
		mbmbAddTorus(b.emissive, halfL+0.034, cy, 0, 0.072, 0.008, 20, 8, 0)
	}

	if opts.Stand {
		// Naval deck roller cradle with side rails and curved support chocks.
		railZ := drumR * 0.86
		mbmbAddBox(b.stand, 0, 0.024, railZ, drumLen*0.92, 0.048, 0.045)
		mbmbAddBox(b.stand, 0, 0.024, -railZ, drumLen*0.92, 0.048, 0.045)
		for _, cx := range []float64{-0.22, 0.22} {
			mbmbAddBox(b.stand, cx, 0.024, 0, 0.055, 0.044, railZ*2)
			// Slanted saddle cheeks cradling the drum sides.
			mbmbAddCylinderAxis(b.stand, [3]float64{cx, 0.040, railZ}, [3]float64{cx, cy - drumR*0.42, drumR * 0.92}, 0.022, 0.020, 8, true, true)
			mbmbAddCylinderAxis(b.stand, [3]float64{cx, 0.040, -railZ}, [3]float64{cx, cy - drumR*0.42, -drumR * 0.92}, 0.022, 0.020, 8, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 6: Sci-fi antimatter / fusion core canister bomb
// -----------------------------------------------------------------------------

func mbmbBuildSciFi(opts mbmbOptions, rng *mbmbRNG, b *mbmbBuckets) {
	baseY := 0.0
	if opts.Stand {
		// Hexagonal magnetic containment pedestal with 3 angled stabilizer legs.
		mbmbAddCylinder(b.stand, 0, 0.0, 0, 0.23, 0.19, 0.048, 6, true, true)
		for i := 0; i < 3; i++ {
			a := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
			ca, sa := math.Cos(a), math.Sin(a)
			mbmbAddCylinderAxis(b.stand,
				[3]float64{ca * 0.16, 0.042, sa * 0.16},
				[3]float64{ca * 0.27, 0.0, sa * 0.27},
				0.022, 0.026, 8, true, true)
			mbmbAddCylinder(b.stand, ca*0.27, 0.0, sa*0.27, 0.036, 0.030, 0.014, 8, true, true)
		}
		baseY = 0.048
	}

	// Bottom and top armored hexagonal/octagonal end caps.
	mbmbAddCylinder(b.casing, 0, baseY, 0, 0.175, 0.162, 0.095, 8, true, true)
	mbmbAddCylinder(b.hazard, 0, baseY+0.095, 0, 0.158, 0.150, 0.026, 8, true, true)

	coreBot := baseY + 0.121
	coreH := 0.34
	coreTop := coreBot + coreH

	// Central plasma containment column.
	coreBucket := b.tactical
	if opts.Spark {
		coreBucket = b.emissive
	}
	mbmbAddCylinder(coreBucket, 0, coreBot, 0, 0.072, 0.072, coreH, 20, true, true)

	// Concentric digital countdown / emitter rings around the core.
	for i := 0; i < 3; i++ {
		ry := coreBot + coreH*(0.22+0.28*float64(i))
		mbmbAddTorus(coreBucket, 0, ry, 0, 0.118, 0.011, 24, 8, 1)
	}

	// Top armored cap and hazard collar.
	mbmbAddCylinder(b.hazard, 0, coreTop, 0, 0.150, 0.158, 0.026, 8, true, true)
	mbmbAddCylinder(b.casing, 0, coreTop+0.026, 0, 0.162, 0.145, 0.092, 8, true, true)

	// 4 heavy vertical containment ribs bridging bottom and top caps.
	ribTwist := rng.float64() * 0.08
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25 + ribTwist
		ca, sa := math.Cos(a), math.Sin(a)
		// Outer rib beam.
		mbmbAddCylinderAxis(b.casing,
			[3]float64{ca * 0.168, baseY + 0.055, sa * 0.168},
			[3]float64{ca * 0.168, coreTop + 0.068, sa * 0.168},
			0.024, 0.024, 8, true, true)
		// Machined silver mid-collar clamp.
		mbmbAddSphere(b.accent, ca*0.168, coreBot+coreH*0.5, sa*0.168, 0.030, 0.022, 0.030, 10, 6)
	}

	// Top arming twist-lock spire and twin handles.
	topY := coreTop + 0.118
	mbmbAddCylinder(b.accent, 0, topY, 0, 0.076, 0.064, 0.032, 16, true, true)
	mbmbAddCylinder(b.tactical, 0, topY+0.032, 0, 0.038, 0.028, 0.038, 14, true, true)
	mbmbAddTorus(b.accent, 0, topY+0.024, 0, 0.105, 0.010, 20, 8, 1)
	if opts.Spark {
		mbmbAddSphere(b.emissive, 0, topY+0.078, 0, 0.022, 0.018, 0.022, 12, 8)
	}
}

// -----------------------------------------------------------------------------
// Procedural mesh builder primitives (mbmbSubmesh)
// -----------------------------------------------------------------------------

type mbmbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbmbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	id := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mbmbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbmbSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64) {
	v0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	v1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	v2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	v3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func mbmbScaleAndGround(buckets []*mbmbSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, m := range buckets {
		for i := range m.positions {
			m.positions[i].X = float32(float64(m.positions[i].X) * scale)
			m.positions[i].Y = float32(float64(m.positions[i].Y) * scale)
			m.positions[i].Z = float32(float64(m.positions[i].Z) * scale)
			if float64(m.positions[i].Y) < minY {
				minY = float64(m.positions[i].Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	for _, m := range buckets {
		for i := range m.positions {
			m.positions[i].Y = float32(float64(m.positions[i].Y) - minY)
		}
	}
}

func mbmbAddBox(m *mbmbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mbmbAddOrientedBox(m, [3]float64{cx, cy, cz},
		[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5)
}

func mbmbAddOrientedBox(m *mbmbSubmesh, c, ux, uy, uz [3]float64, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			c[0] + ux[0]*sx*hx + uy[0]*sy*hy + uz[0]*sz*hz,
			c[1] + ux[1]*sx*hx + uy[1]*sy*hy + uz[1]*sz*hz,
			c[2] + ux[2]*sx*hx + uy[2]*sy*hy + uz[2]*sz*hz,
		}
	}
	// +X
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux)
	// -X
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), [3]float64{-ux[0], -ux[1], -ux[2]})
	// +Y
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy)
	// -Y
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), [3]float64{-uy[0], -uy[1], -uy[2]})
	// +Z
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz)
	// -Z
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), [3]float64{-uz[0], -uz[1], -uz[2]})
}

func mbmbAddCylinder(m *mbmbSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	mbmbAddCylinderAxis(m, [3]float64{cx, y0, cz}, [3]float64{cx, y0 + h, cz}, rBot, rTop, segs, capBot, capTop)
}

func mbmbAddCylinderAxis(m *mbmbSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	ax, ay, az := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	h := math.Sqrt(ax*ax + ay*ay + az*az)
	if h <= 1e-9 {
		return
	}
	dir := [3]float64{ax / h, ay / h, az / h}
	uAxis, vAxis := mbmbOrthoBasis(dir)

	slope := (r0 - r1) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		nx, ny, nz := mbmbNormalize3(rx+dir[0]*slope, ry+dir[1]*slope, rz+dir[2]*slope)
		ring0[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, t, 0)
		ring1[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -dir[0], -dir[1], -dir[2], 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capRing[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -dir[0], -dir[1], -dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], dir[0], dir[1], dir[2], 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capRing[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, dir[0], dir[1], dir[2], 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func mbmbAddSphere(m *mbmbSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := mbmbNormalize3(dx/rx, dy/ry, dz/rz)
			grid[r][s] = m.addVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a, b, c, d := grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1]
			if r > 0 {
				m.addTri(a, d, b)
			}
			if r < rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func mbmbAddLatheX(m *mbmbSubmesh, cy, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nPts := len(profile)
	rings := make([][]uint32, nPts)
	for p := 0; p < nPts; p++ {
		px, pr := profile[p][0], profile[p][1]
		var tx, tr float64
		if p == 0 {
			tx = profile[1][0] - px
			tr = profile[1][1] - pr
		} else if p == nPts-1 {
			tx = px - profile[p-1][0]
			tr = pr - profile[p-1][1]
		} else {
			tx = profile[p+1][0] - profile[p-1][0]
			tr = profile[p+1][1] - profile[p-1][1]
		}
		// Outward normal in (x, r) plane is (-tr, tx).
		nx2d, nr2d := -tr, tx
		nl := math.Hypot(nx2d, nr2d)
		if nl > 1e-9 {
			nx2d /= nl
			nr2d /= nl
		} else {
			nx2d, nr2d = 0, 1
		}
		v := float64(p) / float64(nPts-1)
		rings[p] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rings[p][s] = m.addVertex(
				px, cy+ca*pr, cz+sa*pr,
				nx2d, ca*nr2d, sa*nr2d,
				u, v,
			)
		}
	}
	for p := 0; p < nPts-1; p++ {
		for s := 0; s < segs; s++ {
			a, b := rings[p][s], rings[p][s+1]
			c, d := rings[p+1][s+1], rings[p+1][s]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// mbmbAddTorus adds a torus centered at (cx,cy,cz). axis: 0=X, 1=Y, 2=Z.
func mbmbAddTorus(m *mbmbSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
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
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			// Default in XZ plane (axis=1 / Y).
			lx, ly, lz := rr*ct, minorR*sp, rr*st
			nx, ny, nz := cp*ct, sp, cp*st
			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // Around X axis (torus in YZ plane)
				px, py, pz = ly, lx, lz
				rnx, rny, rnz = ny, nx, nz
			case 2: // Around Z axis (torus in XY plane)
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default: // Around Y axis (torus in XZ plane)
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			grid[i][j] = m.addVertex(cx+px, cy+py, cz+pz, rnx, rny, rnz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func mbmbAddTube(m *mbmbSubmesh, pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	n := len(pts)
	// Compute initial tangent and orthogonal frame.
	t0 := mbmbSub3(pts[1], pts[0])
	t0x, t0y, t0z := mbmbNormalize3(t0[0], t0[1], t0[2])
	tangent := [3]float64{t0x, t0y, t0z}
	uAxis, vAxis := mbmbOrthoBasis(tangent)

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		var curT [3]float64
		if i == 0 {
			curT = mbmbSub3(pts[1], pts[0])
		} else if i == n-1 {
			curT = mbmbSub3(pts[n-1], pts[n-2])
		} else {
			curT = mbmbSub3(pts[i+1], pts[i-1])
		}
		tx, ty, tz := mbmbNormalize3(curT[0], curT[1], curT[2])
		newT := [3]float64{tx, ty, tz}

		if i > 0 {
			// Parallel-transport uAxis to stay orthogonal to newT.
			dot := uAxis[0]*newT[0] + uAxis[1]*newT[1] + uAxis[2]*newT[2]
			ux, uy, uz := mbmbNormalize3(uAxis[0]-newT[0]*dot, uAxis[1]-newT[1]*dot, uAxis[2]-newT[2]*dot)
			uAxis = [3]float64{ux, uy, uz}
			vx, vy, vz := mbmbCross3(newT[0], newT[1], newT[2], uAxis[0], uAxis[1], uAxis[2])
			vx, vy, vz = mbmbNormalize3(vx, vy, vz)
			vAxis = [3]float64{vx, vy, vz}
		}
		tangent = newT

		p := pts[i]
		r := radii[i]
		vCoord := float64(i) / float64(n-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := uAxis[0]*ca + vAxis[0]*sa
			ny := uAxis[1]*ca + vAxis[1]*sa
			nz := uAxis[2]*ca + vAxis[2]*sa
			rings[i][s] = m.addVertex(p[0]+nx*r, p[1]+ny*r, p[2]+nz*r, nx, ny, nz, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a, b := rings[i][s], rings[i][s+1]
			c, d := rings[i+1][s+1], rings[i+1][s]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
	if capStart && radii[0] > 1e-6 {
		p := pts[0]
		cIdx := m.addVertex(p[0], p[1], p[2], -t0x, -t0y, -t0z, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, rings[0][s+1], rings[0][s])
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		p := pts[n-1]
		cIdx := m.addVertex(p[0], p[1], p[2], tangent[0], tangent[1], tangent[2], 0.5, 0.5)
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, rings[n-1][s], rings[n-1][s+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func mbmbSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbmbCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mbmbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbmbOrthoBasis(dir [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mbmbCross3(ref[0], ref[1], ref[2], dir[0], dir[1], dir[2])
	ux, uy, uz = mbmbNormalize3(ux, uy, uz)
	vx, vy, vz := mbmbCross3(dir[0], dir[1], dir[2], ux, uy, uz)
	vx, vy, vz = mbmbNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

type mbmbRNG struct {
	state uint64
}

func mbmbNewRNG(seed int64) *mbmbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbmbRNG{state: s}
}

func (r *mbmbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbmbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mbmbSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbmbSRGBToLinear(float64(r) / 255.0),
		mbmbSRGBToLinear(float64(g) / 255.0),
		mbmbSRGBToLinear(float64(b) / 255.0),
	}
}

func mbmbSRGBToLinear(c float64) float64 {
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

func mbmbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbmbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbmbCleanZero(v[0]), mbmbCleanZero(v[1]), mbmbCleanZero(v[2])}
}

func mbmbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbomb-*.tmp")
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
